package term

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// ANSI / DEC private mode escape sequences used exclusively in isolated `dock` and `dashboard` PTYs.
const (
	SeqSyncBegin       = "\x1b[?2026h"
	SeqSyncEnd         = "\x1b[?2026l"
	SeqAltScreenEnter  = "\x1b[?1049h"
	SeqAltScreenLeave  = "\x1b[?1049l"
	SeqCursorHide      = "\x1b[?25l"
	SeqCursorShow      = "\x1b[?25h"
	SeqMouseEnableAll  = "\x1b[?1000h\x1b[?1002h\x1b[?1003h\x1b[?1006h"
	SeqMouseDisableAll = "\x1b[?1006l\x1b[?1003l\x1b[?1002l\x1b[?1000l"
	SeqClearScreen     = "\x1b[2J\x1b[H"
	SeqResetSGR        = "\x1b[0m"
	SeqOSC8Close       = "\x1b]8;;\x07"
)

// Screen manages synchronized frame rendering and idempotent terminal state cleanup
// for `dock` and `dashboard`.
type Screen struct {
	w         io.Writer
	mu        sync.Mutex
	altScreen bool
	mouse     bool
	cursorHid bool
	cleaned   bool
}

// NewScreen wraps w (typically os.Stdout or a test bytes.Buffer) in a tear-free Screen writer.
func NewScreen(w io.Writer) *Screen {
	if w == nil {
		w = io.Discard
	}
	return &Screen{w: w}
}

// Enter initializes the requested interactive terminal modes (alt-screen, hidden cursor, SGR mouse).
func (s *Screen) Enter(altScreen, enableMouse, hideCursor bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var b strings.Builder
	if altScreen {
		b.WriteString(SeqAltScreenEnter)
		b.WriteString(SeqClearScreen)
		s.altScreen = true
	}
	if hideCursor {
		b.WriteString(SeqCursorHide)
		s.cursorHid = true
	}
	if enableMouse {
		b.WriteString(SeqMouseEnableAll)
		s.mouse = true
	}
	s.cleaned = false
	if b.Len() == 0 {
		return nil
	}
	_, err := io.WriteString(s.w, b.String())
	return err
}

// Cleanup idempotently disables SGR mouse tracking, restores cursor visibility,
// and leaves alternate screen so exit or signal termination never leaves a broken TTY.
func (s *Screen) Cleanup() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cleaned {
		return nil
	}
	s.cleaned = true

	var b strings.Builder
	b.WriteString(SeqResetSGR)
	if s.mouse {
		b.WriteString(SeqMouseDisableAll)
		s.mouse = false
	}
	if s.cursorHid {
		b.WriteString(SeqCursorShow)
		s.cursorHid = false
	}
	if s.altScreen {
		b.WriteString(SeqAltScreenLeave)
		s.altScreen = false
	}
	_, err := io.WriteString(s.w, b.String())
	return err
}

// WriteSyncFrame wraps rawFrame in DEC Mode 2026 Synchronized Output markers
// (\x1b[?2026h ... \x1b[?2026l) in a single atomic write.
func (s *Screen) WriteSyncFrame(rawFrame string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var buf bytes.Buffer
	buf.Grow(len(SeqSyncBegin) + len(rawFrame) + len(SeqSyncEnd))
	buf.WriteString(SeqSyncBegin)
	buf.WriteString(rawFrame)
	buf.WriteString(SeqSyncEnd)
	_, err := s.w.Write(buf.Bytes())
	return err
}

// RenderLinesSync paints lines into a viewport of (cols x rows) inside a single
// DEC Mode 2026 synchronized frame using explicit 1-based row cursor addressing
// (\x1b[<row>;1H<truncated_line>\x1b[0m\x1b[K) so writing the bottom row never scrolls!
func (s *Screen) RenderLinesSync(lines []string, cols, rows int) error {
	frame := BuildSyncLinesFrame(lines, cols, rows)
	return s.WriteSyncFrame(frame)
}

// BuildSyncLinesFrame constructs the cursor-positioned viewport body (without 2026 outer tags).
func BuildSyncLinesFrame(lines []string, cols, rows int) string {
	if cols <= 0 {
		cols = 120
	}
	if rows <= 0 {
		rows = len(lines)
		if rows <= 0 {
			rows = 1
		}
	}
	var b strings.Builder
	b.Grow(rows * (cols + 24))
	for row := 0; row < rows; row++ {
		b.WriteString("\x1b[")
		b.WriteString(strconv.Itoa(row + 1))
		b.WriteString(";1H")
		if row < len(lines) {
			line := TruncateANSI(lines[row], cols)
			b.WriteString(line)
			b.WriteString(SeqResetSGR)
		}
		b.WriteString("\x1b[K")
	}
	return b.String()
}

// EncodeOSC52 returns an OSC 52 clipboard sequence (\x1b]52;c;<base64>\x07),
// wrapping in tmux DCS passthrough when $TMUX is active.
func EncodeOSC52(text string) string {
	b64 := base64.StdEncoding.EncodeToString([]byte(text))
	osc := "\x1b]52;c;" + b64 + "\x07"
	if os.Getenv("TMUX") != "" {
		return "\x1bPtmux;\x1b" + osc + "\x1b\\"
	}
	return osc
}

// CopyToClipboard writes text via OSC 52 to ttyOut (if non-nil) and attempts native OS
// clipboard utilities (pbcopy, wl-copy, xclip, xsel, clip.exe) with a strict 500ms timeout.
func CopyToClipboard(text string, ttyOut io.Writer) error {
	var oscWrote bool
	if ttyOut != nil {
		if _, err := io.WriteString(ttyOut, EncodeOSC52(text)); err == nil {
			oscWrote = true
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	for _, candidate := range clipboardCommands() {
		bin, err := exec.LookPath(candidate[0])
		if err != nil {
			continue
		}
		cmd := exec.CommandContext(ctx, bin, candidate[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err == nil {
			return nil
		}
	}

	if oscWrote {
		return nil
	}
	return fmt.Errorf("term: no clipboard utility available")
}

func clipboardCommands() [][]string {
	switch runtime.GOOS {
	case "darwin":
		return [][]string{{"pbcopy"}}
	case "windows":
		return [][]string{{"clip.exe"}}
	default:
		var cmds [][]string
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			cmds = append(cmds, []string{"wl-copy"})
		}
		cmds = append(cmds,
			[]string{"xclip", "-selection", "clipboard"},
			[]string{"xsel", "--clipboard", "--input"},
			[]string{"pbcopy"},
		)
		return cmds
	}
}

// StripANSI removes CSI, OSC (including OSC 8), DCS, APC (e.g. Kitty graphics), PM, SOS, and charset escapes.
func StripANSI(s string) string {
	if !strings.ContainsRune(s, '\x1b') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		if s[i] == '\x1b' {
			i = skipEscapeSeq(s, i)
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// VisibleWidth computes terminal cell display width (ignoring CSI/OSC/DCS/APC escapes and
// coalescing Emoji_Presentation=Yes, variation selectors, skin tones, Regional Indicators, and ZWJ sequences).
func VisibleWidth(s string) int {
	w := 0
	i := 0
	for i < len(s) {
		if s[i] == '\x1b' {
			i = skipEscapeSeq(s, i)
			continue
		}
		_, cw, sz := nextGrapheme(s[i:])
		if sz <= 0 {
			break
		}
		w += cw
		i += sz
	}
	return w
}

// TruncateANSI truncates s to at most maxCols visible terminal cells while preserving
// inline ANSI/OSC escapes, avoiding dangling trailing opening escapes, closing any open OSC 8
// hyperlink, and appending a reset if ANSI codes were present.
func TruncateANSI(s string, maxCols int) string {
	if maxCols <= 0 {
		return ""
	}
	if VisibleWidth(s) <= maxCols {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 16)
	var pendingEsc strings.Builder
	cols := 0
	sawESC := false
	osc8Open := false
	pendingOSC8 := osc8Open

	i := 0
	for i < len(s) {
		if s[i] == '\x1b' {
			end := skipEscapeSeq(s, i)
			seq := s[i:end]
			pendingEsc.WriteString(seq)
			if isOSC8Seq(seq) {
				pendingOSC8 = !isOSC8CloseSeq(seq)
			}
			i = end
			continue
		}
		cluster, cw, sz := nextGrapheme(s[i:])
		if sz <= 0 {
			break
		}
		if cols+cw > maxCols {
			break
		}
		if pendingEsc.Len() > 0 {
			sawESC = true
			b.WriteString(pendingEsc.String())
			pendingEsc.Reset()
			osc8Open = pendingOSC8
		}
		b.WriteString(cluster)
		cols += cw
		i += sz
	}

	if osc8Open {
		b.WriteString(SeqOSC8Close)
	}
	if sawESC {
		b.WriteString(SeqResetSGR)
	}
	return b.String()
}

// PadRightANSI pads or truncates s to exact visible width targetCols.
func PadRightANSI(s string, targetCols int) string {
	if targetCols <= 0 {
		return ""
	}
	vis := VisibleWidth(s)
	if vis > targetCols {
		s = TruncateANSI(s, targetCols)
		vis = VisibleWidth(s)
	}
	if vis < targetCols {
		return s + strings.Repeat(" ", targetCols-vis)
	}
	return s
}

// UnderlineCellSpan applies pure SGR underline (\x1b[4m) across cell range [startCol, startCol+spanW)
// on an ANSI-styled line using grapheme-accurate column tracking, re-asserting \x1b[4m after any
// interior SGR sequence that resets attributes or underline (\x1b[0m, \x1b[m, \x1b[24m, \x1b[0;38;2;...m),
// and closing with \x1b[24m so trailing foreground colors remain intact with zero background/reverse SGR.
func UnderlineCellSpan(line string, startCol, spanW int) string {
	return HighlightCellSpan(line, startCol, spanW, "\x1b[4m")
}

// HighlightCellSpan applies hover ANSI styling (bold+underline by default) across cell range [startCol, startCol+spanW)
// on an ANSI-styled line using grapheme-accurate column tracking so spatial Rect hover aligns with internal/render.
// Interior CSI m sequences that reset attributes or underline/bold re-assert hoverPrefix, and pure
// underline (\x1b[4m) or bold+underline (\x1b[1;4m) spans close with \x1b[24m / \x1b[22;24m to preserve trailing fg colors.
func HighlightCellSpan(line string, startCol, spanW int, hoverPrefix string) string {
	if spanW <= 0 || startCol < 0 {
		return line
	}
	if hoverPrefix == "" {
		hoverPrefix = "\x1b[1;4m"
	}
	closeSeq, needUnderline, needBold, needReverse := classifyHoverPrefix(hoverPrefix)
	endCol := startCol + spanW
	var b strings.Builder
	b.Grow(len(line) + 32)

	col := 0
	inHover := false
	i := 0
	for i < len(line) {
		if line[i] == '\x1b' {
			end := skipEscapeSeq(line, i)
			seq := line[i:end]
			b.WriteString(seq)
			if inHover && col < endCol && sgrSequenceResets(seq, needUnderline, needBold, needReverse) {
				b.WriteString(hoverPrefix)
			}
			i = end
			continue
		}
		cluster, cw, sz := nextGrapheme(line[i:])
		if sz <= 0 {
			break
		}
		if !inHover && cw > 0 && col >= startCol && col < endCol {
			b.WriteString(hoverPrefix)
			inHover = true
		} else if inHover && col >= endCol {
			b.WriteString(closeSeq)
			inHover = false
		}
		b.WriteString(cluster)
		col += cw
		if inHover && col >= endCol {
			b.WriteString(closeSeq)
			inHover = false
		}
		i += sz
	}
	if inHover {
		b.WriteString(closeSeq)
	}
	return b.String()
}

func classifyHoverPrefix(hoverPrefix string) (closeSeq string, needUnderline, needBold, needReverse bool) {
	if hoverPrefix == "" {
		return SeqResetSGR, true, true, true
	}
	sawCSI := false
	setsOther := false
	for i := 0; i < len(hoverPrefix); {
		if hoverPrefix[i] != '\x1b' {
			setsOther = true
			i++
			continue
		}
		end := skipEscapeSeq(hoverPrefix, i)
		seq := hoverPrefix[i:end]
		i = end
		if len(seq) < 3 || seq[1] != '[' || seq[len(seq)-1] != 'm' {
			setsOther = true
			continue
		}
		params := seq[2 : len(seq)-1]
		if params == "" {
			setsOther = true
			sawCSI = true
			continue
		}
		validSGR := true
		for k := 0; k < len(params); k++ {
			c := params[k]
			if (c < '0' || c > '9') && c != ';' && c != ':' {
				validSGR = false
				break
			}
		}
		if !validSGR {
			setsOther = true
			continue
		}
		sawCSI = true
		parts := strings.Split(params, ";")
		for idx := 0; idx < len(parts); idx++ {
			tok := parts[idx]
			if tok == "" {
				setsOther = true
				continue
			}
			if colon := strings.IndexByte(tok, ':'); colon >= 0 {
				lead := tok[:colon]
				sub := tok[colon+1:]
				if lead == "4" && sub != "0" && !strings.HasPrefix(sub, "0:") {
					needUnderline = true
				} else {
					setsOther = true
				}
				continue
			}
			code, err := strconv.Atoi(tok)
			if err != nil {
				setsOther = true
				continue
			}
			switch code {
			case 1:
				needBold = true
			case 4:
				needUnderline = true
			case 7:
				needReverse = true
				setsOther = true
			case 38, 48, 58:
				setsOther = true
				if idx+1 < len(parts) {
					if parts[idx+1] == "5" {
						idx += 2
					} else if parts[idx+1] == "2" {
						idx += 4
					}
				}
			default:
				setsOther = true
			}
		}
	}
	if !sawCSI {
		return SeqResetSGR, true, true, true
	}
	if !setsOther && needUnderline {
		if needBold {
			return "\x1b[22;24m", true, true, false
		}
		return "\x1b[24m", true, false, false
	}
	return SeqResetSGR, needUnderline, needBold, needReverse
}

func sgrSequenceResets(seq string, checkUnderline, checkBold, checkReverse bool) bool {
	if len(seq) < 3 || seq[0] != '\x1b' || seq[1] != '[' || seq[len(seq)-1] != 'm' {
		return false
	}
	params := seq[2 : len(seq)-1]
	if params == "" {
		return true
	}
	for k := 0; k < len(params); k++ {
		c := params[k]
		if (c < '0' || c > '9') && c != ';' && c != ':' {
			return false
		}
	}
	parts := strings.Split(params, ";")
	for idx := 0; idx < len(parts); idx++ {
		tok := parts[idx]
		if tok == "" {
			return true
		}
		if colon := strings.IndexByte(tok, ':'); colon >= 0 {
			lead := tok[:colon]
			sub := tok[colon+1:]
			if lead == "4" && (sub == "0" || strings.HasPrefix(sub, "0:")) && checkUnderline {
				return true
			}
			continue
		}
		code, err := strconv.Atoi(tok)
		if err != nil {
			continue
		}
		switch code {
		case 0:
			return true
		case 24:
			if checkUnderline {
				return true
			}
		case 22:
			if checkBold {
				return true
			}
		case 27:
			if checkReverse {
				return true
			}
		case 38, 48, 58:
			if idx+1 < len(parts) {
				if parts[idx+1] == "5" {
					idx += 2
				} else if parts[idx+1] == "2" {
					idx += 4
				}
			}
		}
	}
	return false
}

func skipEscapeSeq(s string, start int) int {
	n := len(s)
	if start+1 >= n {
		return n
	}
	switch s[start+1] {
	case '[': // CSI
		for j := start + 2; j < n; j++ {
			if s[j] >= 0x40 && s[j] <= 0x7e {
				return j + 1
			}
		}
		return n
	case ']', 'P', '_', '^', 'X': // OSC (]), DCS (P), APC (_ e.g. Kitty graphics), PM (^), SOS (X)
		for j := start + 2; j < n; j++ {
			if s[j] == '\x07' {
				return j + 1
			}
			if s[j] == '\x1b' && j+1 < n && s[j+1] == '\\' {
				return j + 2
			}
		}
		return n
	case '(', ')', '*', '+', '-', '.', '/': // 3-byte charset designation escapes
		if start+3 <= n {
			return start + 3
		}
		return n
	default:
		return start + 2
	}
}

func isOSC8Seq(seq string) bool {
	return strings.HasPrefix(seq, "\x1b]8;")
}

func isOSC8CloseSeq(seq string) bool {
	if !strings.HasPrefix(seq, "\x1b]8;") {
		return false
	}
	body := strings.TrimPrefix(seq, "\x1b]8;")
	body = strings.TrimSuffix(body, "\x07")
	body = strings.TrimSuffix(body, "\x1b\\")
	// Format is "<params>;<uri>". Empty URI closes the link.
	semi := strings.IndexByte(body, ';')
	if semi < 0 {
		return true
	}
	return body[semi+1:] == ""
}

func nextGrapheme(s string) (cluster string, cellW int, byteLen int) {
	if len(s) == 0 {
		return "", 0, 0
	}
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError && size <= 1 {
		return s[:1], 1, 1
	}
	if r < 0x20 || (r >= 0x7f && r < 0xa0) {
		if r == '\t' {
			return s[:size], 4, size
		}
		return s[:size], 0, size
	}
	if isZeroWidthRune(r) {
		return s[:size], 0, size
	}

	pos := size
	cellW = RuneCellWidth(r)

	// Regional indicator flag pair (U+1F1E6..U+1F1FF)
	if r >= 0x1F1E6 && r <= 0x1F1FF && pos < len(s) && s[pos] != '\x1b' {
		r2, sz2 := utf8.DecodeRuneInString(s[pos:])
		if r2 >= 0x1F1E6 && r2 <= 0x1F1FF {
			pos += sz2
			cellW = 2
		}
	}

	for pos < len(s) && s[pos] != '\x1b' {
		nr, nsz := utf8.DecodeRuneInString(s[pos:])
		if nr == utf8.RuneError && nsz <= 1 {
			break
		}
		if nr == 0xFE0F || nr == 0x20E3 || (nr >= 0x1F3FB && nr <= 0x1F3FF) {
			cellW = 2
			pos += nsz
			continue
		}
		if nr == 0xFE0E {
			if cellW > 1 && r < 0x1F000 {
				cellW = 1
			}
			pos += nsz
			continue
		}
		if nr == 0x200D {
			if pos+nsz < len(s) && s[pos+nsz] != '\x1b' {
				jr, jsz := utf8.DecodeRuneInString(s[pos+nsz:])
				if jr != utf8.RuneError || jsz > 1 {
					pos += nsz + jsz
					cellW = 2
					continue
				}
			}
			pos += nsz
			continue
		}
		if isZeroWidthRune(nr) {
			pos += nsz
			continue
		}
		break
	}
	return s[:pos], cellW, pos
}

func isZeroWidthRune(r rune) bool {
	if r == 0x200B || r == 0x200C || r == 0x200D || r == 0xFEFF || r == 0x00AD {
		return true
	}
	if (r >= 0xFE00 && r <= 0xFE0F) || (r >= 0xE0100 && r <= 0xE01EF) || (r >= 0xE0000 && r <= 0xE007F) {
		return true
	}
	if (r >= 0x1160 && r <= 0x11FF) || (r >= 0xD7B0 && r <= 0xD7FF) {
		return true
	}
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r)
}

// RuneCellWidth returns the base terminal column width (0, 1, or 2) for r,
// matching internal/width's Emoji_Presentation=Yes and East Asian Wide tables.
func RuneCellWidth(r rune) int {
	if r == 0 || r < 0x20 || (r >= 0x7f && r < 0xa0) || isZeroWidthRune(r) {
		return 0
	}
	if r < 0x1100 {
		return 1
	}
	switch {
	case r >= 0x1100 && r <= 0x115F:
		return 2
	case r == 0x2329 || r == 0x232A:
		return 2
	case r == 0x231A || r == 0x231B || (r >= 0x23E9 && r <= 0x23EC) || r == 0x23F0 || r == 0x23F3:
		return 2
	case r == 0x25FD || r == 0x25FE:
		return 2
	case r == 0x2614 || r == 0x2615 || (r >= 0x2648 && r <= 0x2653) || r == 0x267F || r == 0x2693 ||
		r == 0x26A1 || r == 0x26AA || r == 0x26AB || r == 0x26BD || r == 0x26BE ||
		r == 0x26C4 || r == 0x26C5 || r == 0x26CE || r == 0x26D4 || r == 0x26EA ||
		r == 0x26F2 || r == 0x26F3 || r == 0x26F5 || r == 0x26FA || r == 0x26FD:
		return 2
	case r == 0x2705 || r == 0x270A || r == 0x270B || r == 0x2728 || r == 0x274C ||
		r == 0x274E || (r >= 0x2753 && r <= 0x2755) || r == 0x2757 ||
		(r >= 0x2795 && r <= 0x2797) || r == 0x27B0 || r == 0x27BF:
		return 2
	case r == 0x2B1B || r == 0x2B1C || r == 0x2B50 || r == 0x2B55:
		return 2
	case (r >= 0x2E80 && r <= 0x303E) ||
		(r >= 0x3040 && r <= 0x33BF) ||
		(r >= 0x3400 && r <= 0x4DBF) ||
		(r >= 0x4E00 && r <= 0xA4CF) ||
		(r >= 0xA960 && r <= 0xA97C) ||
		(r >= 0xAC00 && r <= 0xD7A3) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0xFE10 && r <= 0xFE19) ||
		(r >= 0xFE30 && r <= 0xFE6F) ||
		(r >= 0xFF01 && r <= 0xFF60) ||
		(r >= 0xFFE0 && r <= 0xFFE6) ||
		(r >= 0x1B000 && r <= 0x1B16F):
		return 2
	case r == 0x1F004 || r == 0x1F0CF || r == 0x1F18E || (r >= 0x1F191 && r <= 0x1F19A) || (r >= 0x1F1E6 && r <= 0x1F2FF):
		return 2
	case (r >= 0x1F300 && r <= 0x1F64F) ||
		(r >= 0x1F680 && r <= 0x1F6FF) ||
		(r >= 0x1F7E0 && r <= 0x1F7EB) || r == 0x1F7F0 ||
		(r >= 0x1F900 && r <= 0x1F9FF) ||
		(r >= 0x1FA70 && r <= 0x1FAFF) ||
		(r >= 0x20000 && r <= 0x2FFFD) ||
		(r >= 0x30000 && r <= 0x3FFFD):
		return 2
	default:
		return 1
	}
}
