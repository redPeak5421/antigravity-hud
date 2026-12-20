package term

import (
	"bytes"; "context"; "encoding/base64"; "errors"; "fmt"; "io"; "os"; "os/exec"; "path/filepath"
	"runtime"; "strconv"; "strings"; "sync"; "time"; "unicode"; "unicode/utf8"
	"github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/width"
)

const (
	SeqSyncBegin, SeqSyncEnd, SeqAltScreenEnter, SeqAltScreenLeave = "\x1b[?2026h", "\x1b[?2026l", "\x1b[?1049h", "\x1b[?1049l"
	SeqCursorHide, SeqCursorShow, SeqClearScreen, SeqResetSGR      = "\x1b[?25l", "\x1b[?25h", "\x1b[2J\x1b[H", "\x1b[0m"
	SeqMouseEnableAll, SeqMouseDisableAll, SeqOSC8Close            = "\x1b[?1000h\x1b[?1002h\x1b[?1003h\x1b[?1006h", "\x1b[?1006l\x1b[?1003l\x1b[?1002l\x1b[?1000l", "\x1b]8;;\x07"
	fReset, fU, fB, fR, fUnU, fUnB, fUnR, fOther                   = uint8(1), uint8(2), uint8(4), uint8(8), uint8(16), uint8(32), uint8(64), uint8(128)
	EventKey, EventMouse                                           = EventKind(1), EventKind(2)
	KeyUnknown, KeyRune, KeyUp, KeyDown, KeyLeft, KeyRight         = KeyCode(0), KeyCode(1), KeyCode(2), KeyCode(3), KeyCode(4), KeyCode(5)
	KeyHome, KeyEnd, KeyPageUp, KeyPageDown, KeyTab, KeyShiftTab   = KeyCode(6), KeyCode(7), KeyCode(8), KeyCode(9), KeyCode(10), KeyCode(11)
	KeyEnter, KeyEsc, KeySpace, KeyBackspace, KeyDelete, KeyCtrlC  = KeyCode(12), KeyCode(13), KeyCode(14), KeyCode(15), KeyCode(16), KeyCode(17)
	MouseButtonNone, MouseButtonLeft, MouseButtonMiddle, MouseButtonRight                 = MouseButton(0), MouseButton(1), MouseButton(2), MouseButton(3)
	MouseButtonWheelUp, MouseButtonWheelDown, MouseButtonWheelLeft, MouseButtonWheelRight = MouseButton(4), MouseButton(5), MouseButton(6), MouseButton(7)
	MouseActionPress, MouseActionRelease, MouseActionDrag, MouseActionMotion              = MouseAction(1), MouseAction(2), MouseAction(3), MouseAction(4)
	MouseActionWheelUp, MouseActionWheelDown, MouseActionWheelLeft, MouseActionWheelRight = MouseAction(5), MouseAction(6), MouseAction(7), MouseAction(8)
	MuxNone, MuxTmux, MuxWezTerm, MuxKitty, MuxZellij                                     = Multiplexer("none"), Multiplexer("tmux"), Multiplexer("wezterm"), Multiplexer("kitty"), Multiplexer("zellij")
)

type (
	EventKind uint8; KeyCode uint16; MouseButton uint8; MouseAction uint8; Multiplexer string
	WinSize struct{ Cols, Rows, XPixel, YPixel int }; RawState struct { fd int; orig platformTermios; mu sync.Mutex; restored bool }
	Screen struct { w io.Writer; mu sync.Mutex; altScreen, keepAlt, mouse, cursorHid, done bool }
	keepAltCtxKey struct{}
	KeyEvent struct { Code KeyCode; Rune rune; Shift, Alt, Ctrl bool }; MouseEvent struct { X, Y, RawX, RawY int; Button MouseButton; Action MouseAction; Shift, Alt, Ctrl bool }
	InputEvent struct { Kind EventKind; Key KeyEvent; Mouse MouseEvent }; CommandRunner func(ctx context.Context, name string, args ...string) (string, error)
	PaneController struct { EnvLookup func(string) string; Runner CommandRunner; Timeout time.Duration }
	MuxInfo struct {
		Kind         Multiplexer `json:"kind"`
		CallerPaneID string      `json:"caller_pane_id,omitempty"`
		DockPaneID   string      `json:"dock_pane_id,omitempty"`
		Socket       string      `json:"socket,omitempty"`
	}
	DockSpawnResult struct {
		Action       string      `json:"action"`
		Multiplexer  Multiplexer `json:"multiplexer"`
		CallerPaneID string      `json:"caller_pane_id,omitempty"`
		DockPaneID   string      `json:"dock_pane_id,omitempty"`
		Rows         int         `json:"rows,omitempty"`
	}
)

var (
	arrowMap, tildeMap           = [4]KeyCode{KeyUp, KeyDown, KeyRight, KeyLeft}, [9]KeyCode{1: KeyHome, 3: KeyDelete, 4: KeyEnd, 5: KeyPageUp, 6: KeyPageDown, 7: KeyHome, 8: KeyEnd}
	wheelBtn, wheelAct, clickBtn = [4]MouseButton{MouseButtonWheelUp, MouseButtonWheelDown, MouseButtonWheelLeft, MouseButtonWheelRight}, [4]MouseAction{MouseActionWheelUp, MouseActionWheelDown, MouseActionWheelLeft, MouseActionWheelRight}, [4]MouseButton{MouseButtonLeft, MouseButtonMiddle, MouseButtonRight, MouseButtonNone}
)

func iff[T any](c bool, a, b T) T    { if c { return a }; return b }
func nonBlockSend(ch chan struct{})  { select { case ch <- struct{}{}: default: } }
func firstStr(vals ...string) string { for _, v := range vals { if t := strings.TrimSpace(v); t != "" { return t } }; return "" }
func envInt(k string, def int) int   { if n, e := strconv.Atoi(strings.TrimSpace(os.Getenv(k))); e == nil && n > 0 { return n }; return def }
func EnableRawMode(fd int) (*RawState, error) { orig, err := getTermios(fd); if err != nil { return nil, err }; raw := makeRawTermios(orig); if err = setTermios(fd, &raw); err != nil { return nil, err }; return &RawState{fd: fd, orig: *orig}, nil }
func (s *RawState) Restore() error   { if s == nil { return nil }; return Restore(s.fd, s) }
func Restore(fd int, s *RawState) error { if s == nil { return nil }; s.mu.Lock(); defer s.mu.Unlock(); if s.restored { return nil }; s.restored = true; return setTermios(fd, &s.orig) }
func IsTerminal(fd int) bool         { _, err := getTermios(fd); return err == nil }
func GetWinSize(fd int) (int, int, error) { if fd >= 0 { if ws, err := ioctlGetWinSize(fd); err == nil && ws.Cols > 0 && ws.Rows > 0 { return ws.Cols, ws.Rows, nil } else { return envInt("AGY_HUD_WIDTH", envInt("COLUMNS", 120)), envInt("AGY_HUD_HEIGHT", envInt("LINES", 24)), err } }; return envInt("AGY_HUD_WIDTH", envInt("COLUMNS", 120)), envInt("AGY_HUD_HEIGHT", envInt("LINES", 24)), errors.New("term: invalid fd") }
func GetTerminalSize(fd int) WinSize { if fd >= 0 { if ws, err := ioctlGetWinSize(fd); err == nil && ws.Cols > 0 && ws.Rows > 0 { return ws } }; c, r, _ := GetWinSize(fd); return WinSize{Cols: max(1, c), Rows: max(1, r)} }
func uniqueWatchDirs(paths []string) []string { seen, out := make(map[string]struct{}, len(paths)), make([]string, 0, len(paths)); for _, p := range paths { if p == "" { continue }; d := filepath.Clean(p); if info, e := os.Stat(d); e != nil || !info.IsDir() { d = filepath.Dir(d) }; if _, ok := seen[d]; !ok { seen[d] = struct{}{}; out = append(out, d) } }; return out }
func watchPathsPoll(ctx context.Context, paths []string, interval time.Duration) (<-chan struct{}, error) {
	snap := func() uint64 {
		h := uint64(14695981039346656037)
		mix := func(v uint64) { h ^= v; h *= 1099511628211 }
		mixStr := func(s string) { for i := range len(s) { mix(uint64(s[i])) } }
		for _, p := range paths {
			if ctx.Err() != nil { return h }
			mixStr(p); info, err := os.Stat(p); if err != nil { mix(0); continue }
			mix(uint64(info.ModTime().UnixNano())); mix(uint64(info.Size()))
			if info.IsDir() { if es, err := os.ReadDir(p); err == nil { mix(uint64(len(es))); for _, e := range es { mixStr(e.Name()); if fi, err := e.Info(); err == nil { mix(uint64(fi.ModTime().UnixNano())); mix(uint64(fi.Size())) } } } }
		}
		return h
	}
	prev, out := snap(), make(chan struct{}, 1)
	go func() { defer close(out); tk := time.NewTicker(interval); defer tk.Stop(); for { select { case <-ctx.Done(): return; case <-tk.C: if cur := snap(); cur != prev { prev = cur; nonBlockSend(out) } } } }()
	return out, nil
}

func WithKeepAltScreen(ctx context.Context, keep bool) context.Context {
	if ctx == nil { ctx = context.Background() }
	return context.WithValue(ctx, keepAltCtxKey{}, keep)
}
func KeepAltScreenFromContext(ctx context.Context) bool {
	if ctx != nil { if v, ok := ctx.Value(keepAltCtxKey{}).(bool); ok && v { return true } }
	return os.Getenv("AGY_HUD_HOST_ALTSCREEN") == "1"
}
func NewScreen(w io.Writer) *Screen { return &Screen{w: iff[io.Writer](w != nil, w, io.Discard)} }
func (s *Screen) SetKeepAltScreen(keep bool) { if s == nil { return }; s.mu.Lock(); s.keepAlt = keep; s.mu.Unlock() }
func (s *Screen) Enter(alt, mouse, hide bool) error { s.mu.Lock(); defer s.mu.Unlock(); var b strings.Builder; if alt { b.WriteString(SeqAltScreenEnter + SeqClearScreen); s.altScreen = true }; if hide { b.WriteString(SeqCursorHide); s.cursorHid = true }; if mouse { b.WriteString(SeqMouseEnableAll); s.mouse = true }; s.done = false; if b.Len() == 0 { return nil }; _, err := io.WriteString(s.w, b.String()); return err }
func (s *Screen) Cleanup() error { if s == nil { return nil }; s.mu.Lock(); defer s.mu.Unlock(); if s.done { return nil }; s.done = true; var b strings.Builder; b.WriteString(SeqResetSGR); if s.mouse { b.WriteString(SeqMouseDisableAll); s.mouse = false }; if s.cursorHid { b.WriteString(SeqCursorShow); s.cursorHid = false }; if s.altScreen { if s.keepAlt { b.WriteString(SeqClearScreen) } else { b.WriteString(SeqAltScreenLeave) }; s.altScreen = false }; _, err := io.WriteString(s.w, b.String()); return err }
func (s *Screen) WriteSyncFrame(raw string) error { s.mu.Lock(); defer s.mu.Unlock(); buf := make([]byte, 0, len(SeqSyncBegin)+len(raw)+len(SeqSyncEnd)); _, err := s.w.Write(append(append(append(buf, SeqSyncBegin...), raw...), SeqSyncEnd...)); return err }
func (s *Screen) RenderLinesSync(lines []string, cols, rows int) error { return s.WriteSyncFrame(BuildSyncLinesFrame(lines, cols, rows)) }
func BuildSyncLinesFrame(lines []string, cols, rows int) string { cols, rows = iff(cols > 0, cols, 120), iff(rows > 0, rows, max(1, len(lines))); var b strings.Builder; b.Grow(rows * (cols + 24)); var num [16]byte; for r := range rows { b.WriteString("\x1b["); b.Write(strconv.AppendInt(num[:0], int64(r+1), 10)); b.WriteString(";1H"); if r < len(lines) { b.WriteString(TruncateANSI(lines[r], cols)); b.WriteString(SeqResetSGR) }; b.WriteString("\x1b[K") }; return b.String() }
func EncodeOSC52(text string) string {
	osc := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
	if os.Getenv("TMUX") != "" { return "\x1bPtmux;\x1b" + osc + "\x1b\\" }
	if os.Getenv("STY") != "" || strings.HasPrefix(strings.ToLower(strings.TrimSpace(os.Getenv("TERM"))), "screen") {
		if len(osc) <= 76 { return "\x1bP" + osc + "\x1b\\" }
		var b strings.Builder; b.Grow(len(osc) + (len(osc)/76+1)*4)
		for i := 0; i < len(osc); i += 76 { b.WriteString("\x1bP"); b.WriteString(osc[i:min(i+76, len(osc))]); b.WriteString("\x1b\\") }
		return b.String()
	}
	return osc
}
func clipboardCmds(goos string, getenv func(string) string) [][]string {
	switch goos {
	case "darwin": return [][]string{{"pbcopy"}}
	case "windows": return [][]string{{"clip.exe"}}
	default:
		var cmds [][]string
		if getenv("WAYLAND_DISPLAY") != "" { cmds = append(cmds, []string{"wl-copy"}) }
		cmds = append(cmds, []string{"xclip", "-selection", "clipboard"}, []string{"xsel", "--clipboard", "--input"})
		if getenv("WSL_DISTRO_NAME") != "" || getenv("WSL_INTEROP") != "" { cmds = append(cmds, []string{"clip.exe"}, []string{"/mnt/c/Windows/System32/clip.exe"}) }
		return append(cmds, []string{"pbcopy"})
	}
}
func CopyToClipboard(text string, ttyOut io.Writer) error {
	oscOK := ttyOut != nil && func() bool { _, e := io.WriteString(ttyOut, EncodeOSC52(text)); return e == nil }()
	if copyClipboardNative(text) == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond); defer cancel()
	for _, c := range clipboardCmds(runtime.GOOS, os.Getenv) { if bin, err := exec.LookPath(c[0]); err == nil { cmd := exec.CommandContext(ctx, bin, c[1:]...); core.ConfigureBackgroundCmd(cmd); cmd.Stdin = strings.NewReader(text); if cmd.Run() == nil { return nil } } }
	return iff[error](oscOK, nil, errors.New("term: no clipboard utility available"))
}
func StripANSI(s string) string                 { return width.StripANSI(s) }
func VisibleWidth(s string) int                 { return width.VisibleWidth(s) }
func RuneCellWidth(r rune) int                  { return width.RuneWidth(r) }
func TruncateANSI(s string, maxCols int) string { if maxCols <= 0 { return "" }; if len(s) <= maxCols && strings.IndexByte(s, '\t') < 0 { return s }; return width.Truncate(s, maxCols, "") }
func PadRightANSI(s string, n int) string       { if n <= 0 { return "" }; v := width.VisibleWidth(s); if v > n { s = TruncateANSI(s, n); v = width.VisibleWidth(s) }; return iff(v < n, s+strings.Repeat(" ", n-v), s) }
func UnderlineCellSpan(line string, startCol, spanW int) string { return HighlightCellSpan(line, startCol, spanW, "\x1b[4m") }

func scanSGR(seq string) uint8 {
	if len(seq) < 3 || seq[0] != '\x1b' || seq[1] != '[' || seq[len(seq)-1] != 'm' { return fOther }
	p := seq[2 : len(seq)-1]; switch p { case "", "0": return fReset | fOther; case "24": return fUnU | fOther; case "22": return fUnB | fOther }
	var f uint8
	for i, n := 0, len(p); i <= n; {
		if i == n || p[i] == ';' { f |= fReset | fOther; i++; continue }
		val, ok, colon := 0, true, -1
		for i < n && p[i] != ';' { if c := p[i]; c == ':' && colon < 0 { colon = i } else if colon < 0 { if c >= '0' && c <= '9' { val = val*10 + int(c-'0') } else { ok = false } }; i++ }
		end := i; i++; if colon >= 0 { sub := p[colon+1 : end]; f |= iff(ok && val == 4, iff(sub == "0" || strings.HasPrefix(sub, "0:"), fUnU, fU), fOther); continue }; if !ok { return fOther }
		switch val { case 0: f |= fReset | fOther; case 1: f |= fB; case 4: f |= fU; case 7: f |= fR | fOther; case 22: f |= fUnB | fOther; case 24: f |= fUnU | fOther; case 27: f |= fUnR | fOther; case 38, 48, 58: f |= fOther; skip := iff(i < n && p[i] == '5' && (i+1 == n || p[i+1] == ';'), 2, iff(i < n && p[i] == '2' && (i+1 == n || p[i+1] == ';'), 4, 0)); for range skip { for i < n && p[i] != ';' { i++ }; i++ }; default: f |= fOther }
	}; return f
}
func HighlightCellSpan(line string, startCol, spanW int, hoverPrefix string) string {
	if spanW <= 0 || startCol < 0 { return line }; if hoverPrefix == "" { hoverPrefix = "\x1b[1;4m" }
	closeSeq, resetMask := SeqResetSGR, fReset
	switch hoverPrefix { case "\x1b[4m": closeSeq, resetMask = "\x1b[24m", fReset|fUnU; case "\x1b[1;4m", "\x1b[1m\x1b[4m": closeSeq, resetMask = "\x1b[22;24m", fReset|fUnU|fUnB; default: var flags uint8; saw := false; for i := 0; i < len(hoverPrefix); { if hoverPrefix[i] != '\x1b' { flags |= fOther; i++; continue }; end := skipESC(hoverPrefix, i); flags |= scanSGR(hoverPrefix[i:end]); saw, i = true, end }; if !saw { resetMask = fReset | fUnU | fUnB | fUnR } else { if flags&fU != 0 { resetMask |= fUnU }; if flags&fB != 0 { resetMask |= fUnB }; if flags&fR != 0 { resetMask |= fUnR }; if flags&fOther == 0 && flags&fU != 0 { closeSeq = iff(flags&fB != 0, "\x1b[22;24m", "\x1b[24m") } } }
	endCol, col, inHover := startCol+spanW, 0, false; var b strings.Builder; b.Grow(len(line) + 32)
	for i, n := 0, len(line); i < n; {
		if col >= endCol && !inHover { b.WriteString(line[i:]); break }
		if line[i] == '\x1b' { end := skipESC(line, i); seq := line[i:end]; b.WriteString(seq); if inHover && col < endCol && scanSGR(seq)&resetMask != 0 { b.WriteString(hoverPrefix) }; i = end; continue }
		if uint8(line[i]-0x20) < 0x5f && (i+1 == n || line[i+1] < 0x80) {
			if !inHover && col >= startCol { b.WriteString(hoverPrefix); inHover = true }
			run, stop := i, iff(inHover, endCol, startCol); for i < n && uint8(line[i]-0x20) < 0x5f && col < stop && (i+1 == n || line[i+1] < 0x80) { i++; col++ }
			if i > run { b.WriteString(line[run:i]); if inHover && col >= endCol { b.WriteString(closeSeq); inHover = false }; continue }
		}
		cw, sz := stepGrapheme(line[i:]); if !inHover && cw > 0 && col >= startCol && col < endCol { b.WriteString(hoverPrefix); inHover = true }
		b.WriteString(line[i : i+sz]); col += cw; if inHover && col >= endCol { b.WriteString(closeSeq); inHover = false }; i += sz
	}; if inHover { b.WriteString(closeSeq) }; return b.String()
}
func skipESC(s string, i int) int {
	n := len(s); if i+1 >= n { return n }
	switch s[i+1] { case '[': for j := i + 2; j < n; j++ { if uint8(s[j]-0x40) <= 0x3e { return j + 1 } }; return n; case ']', 'P', '_', '^', 'X': for j := i + 2; j < n; j++ { if s[j] == '\x07' { return j + 1 }; if s[j] == '\x1b' && j+1 < n && s[j+1] == '\\' { return j + 2 } }; return n; case '(', ')', '*', '+', '-', '.', '/': return min(n, i+3); default: return i + 2 }
}
func stepGrapheme(s string) (int, int) {
	r, pos := utf8.DecodeRuneInString(s); if r == utf8.RuneError && pos <= 1 { return 1, 1 }; if r < 0x20 || (r >= 0x7f && r < 0xa0) { return iff(r == '\t', 4, 0), pos }
	cw := iff(r >= 0x4E00 && r <= 0x9FFF, 2, iff(r >= 0x2500 && r <= 0x25FC, 1, width.RuneWidth(r))); if pos >= len(s) || s[pos] < 0x80 { return cw, pos }
	if r >= 0x1F1E6 && r <= 0x1F1FF { if r2, sz2 := utf8.DecodeRuneInString(s[pos:]); r2 >= 0x1F1E6 && r2 <= 0x1F1FF { pos, cw = pos+sz2, 2 } }
	for pos < len(s) && s[pos] >= 0x80 {
		nr, nsz := utf8.DecodeRuneInString(s[pos:])
		switch { case nr == 0xFE0F || nr == 0x20E3 || (nr >= 0x1F3FB && nr <= 0x1F3FF): cw, pos = 2, pos+nsz; case nr == 0xFE0E: if cw > 1 && r < 0x1F000 { cw = 1 }; pos += nsz; case nr == 0x200D: pos += nsz; if pos < len(s) && s[pos] != '\x1b' { if jr, jsz := utf8.DecodeRuneInString(s[pos:]); jr != utf8.RuneError || jsz > 1 { pos, cw = pos+jsz, 2 } } ; case nr == 0x200B || nr == 0x200C || nr == 0xFEFF || (nr >= 0xFE00 && nr <= 0xFE0F) || unicode.Is(unicode.Mn, nr) || unicode.Is(unicode.Me, nr): pos += nsz; default: return cw, pos }
	}
	return cw, pos
}

func ParseAll(data []byte) []InputEvent { evs, _ := ParseEvents(data, true); return evs }
func ParseEvents(buf []byte, flush bool) (events []InputEvent, rem []byte) {
	if len(buf) > 0 { events = make([]InputEvent, 0, max(4, len(buf)/3)) }
	for i, n := 0, len(buf); i < n; {
		b := buf[i]; if uint8(b-0x21) < 0x5e { events = append(events, InputEvent{Kind: EventKey, Key: KeyEvent{Code: KeyRune, Rune: rune(b)}}); i++; continue }
		if b == 0x1b {
			if i+1 >= n { if !flush { return events, buf[i:] }; events = append(events, InputEvent{Kind: EventKey, Key: KeyEvent{Code: KeyEsc}}); i++; continue }
			switch buf[i+1] {
			case '[': ev, cons, inc := parseCSI(buf[i:]); if inc && !flush { return events, buf[i:] }; if cons > 0 { if ev.Kind != 0 { events = append(events, ev) }; i += cons } else { events = append(events, InputEvent{Kind: EventKey, Key: KeyEvent{Code: KeyEsc}}); i++ }
			case 'O': if i+2 >= n { if !flush { return events, buf[i:] }; events = append(events, InputEvent{Kind: EventKey, Key: KeyEvent{Code: KeyEsc}}); i++ } else if c := buf[i+2]; c >= 'A' && c <= 'D' { events = append(events, InputEvent{Kind: EventKey, Key: KeyEvent{Code: arrowMap[c-'A']}}); i += 3 } else { events = append(events, InputEvent{Kind: EventKey, Key: KeyEvent{Code: KeyRune, Rune: 'O', Alt: true}}); i += 2 }
			case 0x1b: events = append(events, InputEvent{Kind: EventKey, Key: KeyEvent{Code: KeyEsc}}); i++
			default: r, rw := utf8.DecodeRune(buf[i+1:]); if r == utf8.RuneError && rw == 1 && !utf8.FullRune(buf[i+1:]) && !flush { return events, buf[i:] }; events = append(events, InputEvent{Kind: EventKey, Key: KeyEvent{Code: KeyRune, Rune: r, Alt: true}}); i += 1 + rw
			}
			continue
		}
		if b < 0x80 {
			k := KeyEvent{Code: KeyRune, Rune: rune(b)}
			switch { case b == ' ': k = KeyEvent{Code: KeySpace, Rune: ' '}; case b == 0x03: k = KeyEvent{Code: KeyCtrlC, Ctrl: true, Rune: 'c'}; case b == '\r' || b == '\n': if b == '\r' && i+1 < n && buf[i+1] == '\n' { i++ }; k = KeyEvent{Code: KeyEnter}; case b == '\t': k = KeyEvent{Code: KeyTab}; case b == 0x7f || b == 0x08: k = KeyEvent{Code: KeyBackspace}; case b >= 0x01 && b <= 0x1a: k = KeyEvent{Code: KeyRune, Rune: rune('a' + b - 1), Ctrl: true} }
			events = append(events, InputEvent{Kind: EventKey, Key: k}); i++; continue
		}
		if !utf8.FullRune(buf[i:]) && !flush { return events, buf[i:] }
		if r, rw := utf8.DecodeRune(buf[i:]); rw > 0 { events = append(events, InputEvent{Kind: EventKey, Key: KeyEvent{Code: KeyRune, Rune: r}}); i += rw } else { i++ }
	}
	return events, nil
}
func parseCSI(seq []byte) (InputEvent, int, bool) {
	if len(seq) < 3 { return InputEvent{}, 0, true }
	if seq[2] == '<' {
		var vals [3]int; part, cur, neg, dig := 0, 0, false, false
		for j := 3; j < len(seq) && j <= 48; j++ {
			switch ch := seq[j]; {
			case ch >= '0' && ch <= '9': cur, dig = cur*10+int(ch-'0'), true; case ch == '-' && !dig && !neg: neg = true
			case ch == ';': if !dig || part >= 2 { return InputEvent{}, j + 1, false }; vals[part], part, cur, neg, dig = iff(neg, -cur, cur), part+1, 0, false, false
			case ch == 'M' || ch == 'm':
				if !dig || part != 2 { return InputEvent{}, j + 1, false }; vals[2] = iff(neg, -cur, cur); if vals[0] < 0 { return InputEvent{}, j + 1, false }
				cb, low := vals[0], vals[0]&3; m := MouseEvent{X: max(0, vals[1]-1), Y: max(0, vals[2]-1), RawX: vals[1], RawY: vals[2], Shift: cb&4 != 0, Alt: cb&8 != 0, Ctrl: cb&16 != 0}
				if cb&64 != 0 { m.Button, m.Action = wheelBtn[low], wheelAct[low] } else { m.Button = clickBtn[low]; m.Action = iff(cb&32 != 0, iff(m.Button == MouseButtonNone, MouseActionMotion, MouseActionDrag), iff(ch == 'm', MouseActionRelease, MouseActionPress)) }
				return InputEvent{Kind: EventMouse, Mouse: m}, j + 1, false
			default: return InputEvent{}, j + 1, false
			}
		}
		return InputEvent{}, 0, len(seq) <= 49
	}
	for j := 2; j < len(seq); j++ { if ch := seq[j]; uint8(ch-0x40) <= 0x3e { if kev, ok := decodeCSIKey(seq[2:j], ch); ok { return InputEvent{Kind: EventKey, Key: kev}, j + 1, false }; return InputEvent{}, j + 1, false } else if ch < 0x20 || ch > 0x3f || j > 64 { return InputEvent{}, j, false } }
	return InputEvent{}, 0, true
}
func parseSubInts(b []byte, sep byte) (v [3]int, ok [3]bool) { for i, idx := 0, 0; i < len(b) && idx < 3; idx++ { s, val, valid := i, 0, true; for i < len(b) && b[i] != sep { if b[i] >= '0' && b[i] <= '9' { val = val*10 + int(b[i]-'0') } else { valid = false }; i++ }; if i > s && valid { v[idx], ok[idx] = val, true }; i++ }; return }
func decodeCSIKey(p []byte, final byte) (KeyEvent, bool) {
	var parts [3][]byte; cnt := 0; for i := 0; i <= len(p) && cnt < 3; cnt++ { s := i; for i < len(p) && p[i] != ';' { i++ }; parts[cnt] = p[s:i]; i++ }
	sh, al, ct, ev := false, false, false, 1
	if mv, mok := parseSubInts(parts[1], ':'); mok[0] || mok[1] { if mok[1] && mv[1] > 0 { ev = mv[1] }; if mok[0] && mv[0] > 1 { m := (mv[0] - 1) & 0x3F; sh, al, ct = m&1 != 0, m&2 != 0, m&4 != 0 } }
	if ev == 3 { return KeyEvent{}, false }; if final >= 'A' && final <= 'D' { return KeyEvent{Code: arrowMap[final-'A'], Shift: sh, Alt: al, Ctrl: ct}, true }
	switch final {
	case 'Z', 'H', 'F': return KeyEvent{Code: iff(final == 'F', KeyEnd, iff(final == 'Z', KeyShiftTab, KeyHome)), Shift: sh || final == 'Z', Alt: al, Ctrl: ct}, true
	case 'u': if kv, kok := parseSubInts(parts[0], ':'); kok[0] { return decodeKittyCP(kv[0], kv[1], kv[2], sh, al, ct) }
	case '~': kv, kok := parseSubInts(parts[0], ':'); if cnt == 3 && kok[0] && kv[0] == 27 { if cv, cok := parseSubInts(parts[2], ':'); cok[0] { return decodeKittyCP(cv[0], 0, 0, sh, al, ct) }; return KeyEvent{}, false }; if kok[0] && kv[0] > 0 && kv[0] < len(tildeMap) && tildeMap[kv[0]] != 0 { return KeyEvent{Code: tildeMap[kv[0]], Shift: sh, Alt: al, Ctrl: ct}, true }
	case '_': return decodeWin32CSIKey(p)
	}
	return KeyEvent{}, false
}
func decodeWin32CSIKey(p []byte) (KeyEvent, bool) {
	vals, fcnt := [6]int{0, 0, 0, 1, 0, 1}, 0
	for i := 0; i <= len(p); fcnt++ {
		if fcnt >= 6 { return KeyEvent{}, false }
		s := i; for i < len(p) && p[i] != ';' { i++ }
		if i > s {
			v := 0; for j := s; j < i; j++ { if p[j] < '0' || p[j] > '9' { return KeyEvent{}, false }; v = v*10 + int(p[j]-'0') }
			vals[fcnt] = v
		}
		i++
	}
	vk, uc, kd, cs := vals[0], vals[2], vals[3], vals[4]
	if kd == 0 || (vk <= 0 && uc <= 0) { return KeyEvent{}, false }
	sh, al, ct := cs&0x0010 != 0, cs&(0x0001|0x0002) != 0, cs&(0x0004|0x0008) != 0
	switch vk {
	case 0x1B: return KeyEvent{Code: KeyEsc, Shift: sh, Alt: al, Ctrl: ct}, true
	case 0x0D: return KeyEvent{Code: KeyEnter, Shift: sh, Alt: al, Ctrl: ct}, true
	case 0x09: return KeyEvent{Code: iff(sh, KeyShiftTab, KeyTab), Shift: sh, Alt: al, Ctrl: ct}, true
	case 0x08: return KeyEvent{Code: KeyBackspace, Shift: sh, Alt: al, Ctrl: ct}, true
	case 0x20: return KeyEvent{Code: KeySpace, Rune: ' ', Shift: sh, Alt: al, Ctrl: ct}, true
	case 0x21: return KeyEvent{Code: KeyPageUp, Shift: sh, Alt: al, Ctrl: ct}, true
	case 0x22: return KeyEvent{Code: KeyPageDown, Shift: sh, Alt: al, Ctrl: ct}, true
	case 0x23: return KeyEvent{Code: KeyEnd, Shift: sh, Alt: al, Ctrl: ct}, true
	case 0x24: return KeyEvent{Code: KeyHome, Shift: sh, Alt: al, Ctrl: ct}, true
	case 0x25: return KeyEvent{Code: KeyLeft, Shift: sh, Alt: al, Ctrl: ct}, true
	case 0x26: return KeyEvent{Code: KeyUp, Shift: sh, Alt: al, Ctrl: ct}, true
	case 0x27: return KeyEvent{Code: KeyRight, Shift: sh, Alt: al, Ctrl: ct}, true
	case 0x28: return KeyEvent{Code: KeyDown, Shift: sh, Alt: al, Ctrl: ct}, true
	case 0x2E: return KeyEvent{Code: KeyDelete, Shift: sh, Alt: al, Ctrl: ct}, true
	}
	if ct && !al && (uc == 0x03 || vk == 'C') { return KeyEvent{Code: KeyCtrlC, Ctrl: true, Rune: 'c'}, true }
	if ct && uc >= 1 && uc <= 26 { return KeyEvent{Code: KeyRune, Rune: rune('a' + uc - 1), Shift: sh, Alt: al, Ctrl: true}, true }
	if isPrintableCP(uc) { return KeyEvent{Code: KeyRune, Rune: rune(uc), Shift: sh, Alt: al, Ctrl: ct}, true }
	if (al || ct) && vk >= 'A' && vk <= 'Z' { return KeyEvent{Code: KeyRune, Rune: rune(vk - 'A' + 'a'), Shift: sh, Alt: al, Ctrl: ct}, true }
	return KeyEvent{}, false
}
func isPrintableCP(c int) bool { return c >= 32 && !(c >= 57344 && c <= 63743) && utf8.ValidRune(rune(c)) }
func decodeKittyCP(cp, shCP, base int, sh, al, ct bool) (KeyEvent, bool) {
	var code KeyCode; switch cp { case 27: code = KeyEsc; case 13, 10, 57414: code = KeyEnter; case 127, 8: code = KeyBackspace; case 57349: code = KeyDelete; case 57350: code = KeyLeft; case 57351: code = KeyRight; case 57352: code = KeyUp; case 57353: code = KeyDown; case 57354: code = KeyPageUp; case 57355: code = KeyPageDown; case 57356: code = KeyHome; case 57357: code = KeyEnd }
	if code != 0 { return KeyEvent{Code: code, Shift: sh, Alt: al, Ctrl: ct}, true }; if cp == 9 { return KeyEvent{Code: iff(sh, KeyShiftTab, KeyTab), Shift: sh, Alt: al, Ctrl: ct}, true }; if cp == 32 { return KeyEvent{Code: KeySpace, Rune: ' ', Shift: sh, Alt: al, Ctrl: ct}, true }
	if (cp == 'c' || cp == 'C' || base == 'c') && ct && !al { return KeyEvent{Code: KeyCtrlC, Ctrl: true, Rune: 'c'}, true }; if isPrintableCP(cp) { return KeyEvent{Code: KeyRune, Rune: rune(iff(sh && isPrintableCP(shCP), shCP, cp)), Shift: sh, Alt: al, Ctrl: ct}, true }; return KeyEvent{}, false
}
func StartInputReader(ctx context.Context, r io.Reader) <-chan InputEvent {
	out, chunkCh := make(chan InputEvent, 64), make(chan []byte, 32)
	go func() { defer close(chunkCh); var buf [512]byte; for { n, err := r.Read(buf[:]); if n > 0 { select { case chunkCh <- append([]byte(nil), buf[:n]...): case <-ctx.Done(): return } }; if err != nil { return } } }()
	go func() {
		defer close(out); var pend []byte; var tm *time.Timer; var tmCh <-chan time.Time
		stop := func() { if tm != nil { if !tm.Stop() { select { case <-tm.C: default: } }; tmCh = nil } }; defer stop()
		emit := func(evs []InputEvent) bool { for _, ev := range evs { select { case out <- ev: case <-ctx.Done(): return false } }; return true }
		for { select { case <-ctx.Done(): return; case chunk, ok := <-chunkCh: stop(); if !ok { if len(pend) > 0 { _ = emit(ParseAll(pend)) }; return }; evs, rem := ParseEvents(append(pend, chunk...), false); pend = append(pend[:0], rem...); if !emit(evs) { return }; if len(pend) > 0 { if tm == nil { tm = time.NewTimer(25 * time.Millisecond) } else { tm.Reset(25 * time.Millisecond) }; tmCh = tm.C }; case <-tmCh: tmCh = nil; if len(pend) > 0 { evs := ParseAll(pend); pend = pend[:0]; if !emit(evs) { return } } } }
	}()
	return out
}

func DefaultCommandRunner(ctx context.Context, name string, args ...string) (string, error) { cmd := exec.CommandContext(ctx, name, args...); var out, errB bytes.Buffer; cmd.Stdout, cmd.Stderr = &out, &errB; if err := cmd.Run(); err != nil { if msg := strings.TrimSpace(errB.String()); msg != "" { return "", fmt.Errorf("%s %v: %w (%s)", name, args, err, msg) }; return "", err }; return strings.TrimSpace(out.String()), nil }
func ResolveTmuxBinary() string { if p, err := exec.LookPath("tmux"); err == nil && strings.TrimSpace(p) != "" { return p }; for _, c := range []string{"/opt/homebrew/bin/tmux", "/usr/local/bin/tmux", "/usr/bin/tmux"} { if info, err := os.Stat(c); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 { return c } }; return "" }
func (p *PaneController) tmuxBinary() string { if p != nil && p.Runner != nil { return "tmux" }; return firstStr(ResolveTmuxBinary(), "tmux") }
func DefaultPaneController() *PaneController { return &PaneController{EnvLookup: os.Getenv, Timeout: 1500 * time.Millisecond} }
func (p *PaneController) env(k string) string { if p != nil && p.EnvLookup != nil { return strings.TrimSpace(p.EnvLookup(k)) }; return strings.TrimSpace(os.Getenv(k)) }
func (p *PaneController) run(to time.Duration, name string, args ...string) (string, error) { runner := iff(p != nil && p.Runner != nil, p.Runner, CommandRunner(DefaultCommandRunner)); if to <= 0 { to = iff(p != nil && p.Timeout > 0, p.Timeout, 1500*time.Millisecond) }; ctx, cancel := context.WithTimeout(context.Background(), to); defer cancel(); return runner(ctx, name, args...) }
func IsSafePaneID(kind Multiplexer, id string) bool { if id = strings.TrimSpace(id); id == "" || len(id) > 64 || id[0] == '-' { return false }; for i := range len(id) { c := id[i]; alnum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9'); if c <= 0x20 || c >= 0x7f || ((kind == MuxWezTerm || kind == MuxKitty) && (c < '0' || c > '9')) || (kind == MuxTmux && !alnum && strings.IndexByte("%@$:._-", c) < 0) || (kind != MuxWezTerm && kind != MuxKitty && kind != MuxTmux && !alnum && c != '_' && c != '-') { return false } }; return true }
func cleanPane(k Multiplexer, id string) string                            { return iff(IsSafePaneID(k, id), strings.TrimSpace(id), "") }
func DetectMultiplexer() MuxInfo                                           { return DefaultPaneController().Detect() }
func SpawnOrToggleDock(bin, sid string, rows int) (*DockSpawnResult, error) { return DefaultPaneController().SpawnOrToggleDock(bin, sid, rows) }
func SpawnDockSplit(bin, sid string, rows int) (*DockSpawnResult, error)    { return DefaultPaneController().SpawnDockSplit(bin, sid, rows) }
func ResizePane(rows int) error                                            { return DefaultPaneController().ResizePane("", rows) }
func ResizeDockPane(rows int) error                                        { return ResizePane(rows) }
func RefocusCallerPane(id string) error                                    { return DefaultPaneController().RefocusCallerPane(id) }
func RefocusAgyPane(id string) error                                       { return RefocusCallerPane(id) }
func OpenPopup(bin string, args ...string) error                           { return DefaultPaneController().OpenPopup(bin, args...) }
func OpenFloatingPopup(bin string, args ...string) error                   { return OpenPopup(bin, args...) }
func (p *PaneController) Detect() MuxInfo {
	mk := func(k Multiplexer, caller, sock string) MuxInfo { return MuxInfo{Kind: k, CallerPaneID: cleanPane(k, firstStr(p.env("AGY_PANE_ID"), caller)), DockPaneID: cleanPane(k, p.env("HUD_DOCK_PANE_ID")), Socket: sock} }
	switch { case p.env("TMUX") != "": return mk(MuxTmux, p.env("TMUX_PANE"), p.env("TMUX")); case p.env("WEZTERM_PANE") != "" || strings.EqualFold(p.env("TERM_PROGRAM"), "WezTerm"): return mk(MuxWezTerm, p.env("WEZTERM_PANE"), p.env("WEZTERM_UNIX_SOCKET")); case p.env("KITTY_WINDOW_ID") != "" && p.env("KITTY_LISTEN_ON") != "": return mk(MuxKitty, p.env("KITTY_WINDOW_ID"), p.env("KITTY_LISTEN_ON")); case p.env("ZELLIJ") != "" || p.env("ZELLIJ_SESSION_NAME") != "": return mk(MuxZellij, p.env("ZELLIJ_PANE_ID"), ""); default: return mk(MuxNone, "", "") }
}
func (p *PaneController) SpawnOrToggleDock(bin, sid string, rows int) (*DockSpawnResult, error) {
	sid = core.SanitizeID(sid); sp, info := core.SessionStatePath(sid), p.Detect()
	if ui, ok := core.ReadJSONOptional(sp, core.SessionUIState{}); ok && ui.DockActive && IsSafePaneID(info.Kind, ui.DockPaneID) {
		if cc := map[Multiplexer][]string{MuxTmux: {p.tmuxBinary(), "kill-pane", "-t", ui.DockPaneID}, MuxWezTerm: {"wezterm", "cli", "kill-pane", "--pane-id", ui.DockPaneID}, MuxKitty: {"kitten", "@", "close-window", "--match", "id:" + ui.DockPaneID}}[info.Kind]; len(cc) > 0 { if _, err := p.run(800*time.Millisecond, cc[0], cc[1:]...); err == nil { ui.DockActive, ui.DockPID, ui.DockPaneID, ui.UpdatedAt = false, 0, "", time.Now().UTC(); _ = core.WriteJSONAtomic(sp, ui); return &DockSpawnResult{Action: "closed", Multiplexer: info.Kind, CallerPaneID: ui.AgyPaneID}, nil } }
	}
	return p.SpawnDockSplit(bin, sid, rows)
}
func (p *PaneController) SpawnDockSplit(bin, sid string, rows int) (*DockSpawnResult, error) {
	rows, sid = iff(rows > 0, rows, 2), core.SanitizeID(sid); if bin == "" { var err error; if bin, err = os.Executable(); err != nil { return nil, err } }
	info := p.Detect(); callerID, dockID, out, err := info.CallerPaneID, "", "", error(nil); cmd := func() []string { return []string{bin, "dock", "--session", sid, "--caller-pane", callerID} }
	switch info.Kind {
	case MuxTmux: tb := p.tmuxBinary(); if callerID == "" { out, _ = p.run(500*time.Millisecond, tb, "display-message", "-p", "#{pane_id}"); callerID = cleanPane(MuxTmux, out) }; out, err = p.run(1500*time.Millisecond, tb, append([]string{"split-window", "-v", "-d", "-l", strconv.Itoa(rows), "-P", "-F", "#{pane_id}", "-e", "AGY_PANE_ID=" + callerID, "-e", "AGY_HUD_SESSION=" + sid, "--"}, cmd()...)...); if err == nil { if dockID = cleanPane(MuxTmux, out); dockID != "" { _, _ = p.run(400*time.Millisecond, tb, "setenv", "-g", "HUD_DOCK_PANE_ID", dockID) } }
	case MuxWezTerm: a := []string{"cli", "split-pane", "--bottom", "--percent", strconv.Itoa(min(35, max(6, rows*4)))}; if callerID != "" { a = append(a, "--pane-id", callerID) }; out, err = p.run(1500*time.Millisecond, "wezterm", append(append(a, "--"), cmd()...)...); if err == nil { dockID = cleanPane(MuxWezTerm, out); if callerID != "" { _ = p.RefocusCallerPane(callerID) } }
	case MuxKitty: out, err = p.run(1500*time.Millisecond, "kitten", append([]string{"@", "launch", "--location=hsplit", "--bias=12", "--dont-take-focus", "--env", "AGY_PANE_ID=" + callerID, "--env", "AGY_HUD_SESSION=" + sid, "--"}, cmd()...)...); dockID = cleanPane(MuxKitty, out)
	case MuxZellij: _, err = p.run(1500*time.Millisecond, "zellij", append([]string{"run", "--direction", "down", "--close-on-exit", "--"}, cmd()...)...); if err == nil { dockID = "zellij-dock"; _ = p.RefocusCallerPane(callerID) }
	default: return nil, errors.New("term: companion dock split requires tmux, WezTerm, Kitty, or Zellij")
	}
	if err != nil { return nil, err }; sp := core.SessionStatePath(sid); ui, _ := core.ReadJSONOptional(sp, core.SessionUIState{}); ui.ConversationID, ui.DockActive, ui.DockPaneID, ui.AgyPaneID, ui.UpdatedAt = sid, true, dockID, callerID, time.Now().UTC(); _ = core.WriteJSONAtomic(sp, ui)
	return &DockSpawnResult{Action: "spawned", Multiplexer: info.Kind, CallerPaneID: callerID, DockPaneID: dockID, Rows: rows}, nil
}
func (p *PaneController) ResizePane(id string, rows int) error { return p.ResizePaneDelta(id, rows, iff(rows <= 2, -10, rows-2)) }
func (p *PaneController) ResizePaneDelta(id string, targetRows, delta int) error {
	targetRows, info := min(30, max(1, targetRows)), p.Detect(); if id != "" && !IsSafePaneID(info.Kind, id) { return fmt.Errorf("term: unsafe dock pane ID %q", id) }; t := firstStr(cleanPane(info.Kind, id), info.DockPaneID)
	switch info.Kind {
	case MuxTmux: t = firstStr(t, cleanPane(MuxTmux, p.env("TMUX_PANE"))); a := iff(t != "", []string{"resize-pane", "-t", t}, []string{"resize-pane"}); _, err := p.run(500*time.Millisecond, p.tmuxBinary(), append(a, "-y", strconv.Itoa(targetRows))...); return err
	case MuxWezTerm: if delta == 0 { return nil }; a := []string{"cli", "adjust-pane-size", "--amount", strconv.Itoa(min(30, max(1, iff(delta < 0, -delta, delta))))}; if t != "" { a = append(a, "--pane-id", t) }; _, err := p.run(500*time.Millisecond, "wezterm", append(a, iff(delta < 0, "Down", "Up"))...); return err
	case MuxKitty: if delta == 0 { return nil }; a := []string{"@", "resize-window", "--axis=vertical", "--increment=" + strconv.Itoa(min(30, max(-30, delta)))}; if t != "" { a = append(a, "--match", "id:"+t) }; _, err := p.run(500*time.Millisecond, "kitten", a...); return err
	}; return nil
}
func (p *PaneController) RefocusCallerPane(id string) error {
	info := p.Detect(); if id != "" && !IsSafePaneID(info.Kind, id) { return fmt.Errorf("term: unsafe caller pane ID %q", id) }; t := firstStr(cleanPane(info.Kind, id), info.CallerPaneID); if t == "" && info.Kind != MuxZellij { return nil }
	cc := map[Multiplexer][]string{MuxTmux: {p.tmuxBinary(), "select-pane", "-t", t}, MuxWezTerm: {"wezterm", "cli", "activate-pane", "--pane-id", t}, MuxKitty: {"kitten", "@", "focus-window", "--match", "id:" + t}, MuxZellij: {"zellij", "action", "move-focus", "up"}}[info.Kind]; if len(cc) == 0 { return nil }
	_, err := p.run(iff(info.Kind == MuxTmux, 250*time.Millisecond, 300*time.Millisecond), cc[0], cc[1:]...); return err
}
func (p *PaneController) OpenPopup(bin string, args ...string) error {
	if bin == "" { var err error; if bin, err = os.Executable(); err != nil { return err } }; k := p.Detect().Kind
	if k == MuxTmux { tb := p.tmuxBinary(); ta := append([]string{"display-popup", "-E", "-w", "88%", "-h", "82%", "--", bin}, iff(len(args) == 0, []string{"dashboard"}, args)...); if p != nil && p.Runner != nil { _, err := p.run(5*time.Second, tb, ta...); return err }; cmd := exec.Command(tb, ta...); if err := cmd.Start(); err != nil { return err }; go func() { _ = cmd.Wait() }(); return nil }
	cc := map[Multiplexer][]string{MuxKitty: {"kitten", "@", "launch", "--type=overlay", "--", bin}, MuxWezTerm: {"wezterm", "cli", "spawn", "--", bin}, MuxZellij: {"zellij", "run", "--floating", "--close-on-exit", "--", bin}}[k]; if len(cc) == 0 { return errors.New("term: floating popup requires tmux, Kitty, WezTerm, or Zellij") }
	_, err := p.run(2*time.Second, cc[0], append(cc[1:], args...)...); return err
}
