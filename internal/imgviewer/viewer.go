package imgviewer

import (
	"bytes"; "context"; "fmt"; "image"; "io"; "math"; "os"; "path/filepath"; "runtime"; "strconv"; "strings"; "time"; "unsafe"
	"github.com/redpeak5421/antigravity-hud/internal/actions"; "github.com/redpeak5421/antigravity-hud/internal/config"; "github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/i18n"
	"github.com/redpeak5421/antigravity-hud/internal/media"; "github.com/redpeak5421/antigravity-hud/internal/telemetry"; "github.com/redpeak5421/antigravity-hud/internal/term"; "github.com/redpeak5421/antigravity-hud/internal/width"
)

const ( panStep, maxPlacementCache = 0.25, 64; fCNav, fCZoom, fCPinDel, fPan, fFit, fNav, fPin uint8 = 1, 2, 4, 8, 16, 32, 64 )

// Live capability probe: Kitty graphics query on scratch image id 31, XTWINOPS cell-size report (16t) and Primary DA. Terminals
// answer in order, so the DA1 reply ends the probe; replies arriving after probeWait still upgrade the viewer (within probeWindow).
const (
	capProbeQuery, winSixelProbeQuery, kittyProbeCleanup = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\\x1b[16t\x1b[c", "\x1b[16t\x1b[c", "\x1b_Ga=d,d=I,i=31,q=2\x1b\\"
	probeWait, probeWindow                               = 40 * time.Millisecond, 1500 * time.Millisecond
)

var (
	zoomSteps, spaces256, dashes256 = [5]float64{1.0, 1.5, 2.0, 3.0, 4.0}, strings.Repeat(" ", 256), strings.Repeat("─", 256)
	protoMap                        = map[string]string{"kitty": "kitty", "iterm2": "iterm2", "iterm": "iterm2", "osc1337": "iterm2", "sixel": "sixel", "halfblock": "halfblock", "unicode": "halfblock", "truecolor": "halfblock", "ansi": "halfblock", "block": "halfblock", "quadrant": "halfblock"}
	keyURI                          = map[term.KeyCode]string{term.KeyEsc: "viewer://close", term.KeyCtrlC: "viewer://close", term.KeyEnter: "viewer://close", term.KeyDelete: "viewer://item/delete", term.KeyBackspace: "viewer://item/delete", term.KeyTab: "viewer://nav/next", term.KeyShiftTab: "viewer://nav/prev"}
	runeURI                         = map[rune]string{'q': "viewer://close", '+': "viewer://zoom/in", '=': "viewer://zoom/in", '-': "viewer://zoom/out", '_': "viewer://zoom/out", '0': "viewer://zoom/fit", 'f': "viewer://zoom/fit", 'm': "viewer://mode/toggle", 'p': "viewer://item/pin", 'x': "viewer://item/delete", '[': "viewer://nav/prev", ']': "viewer://nav/next", 'n': "viewer://nav/next"}
	keyVec                          = map[term.KeyCode][3]float64{term.KeyLeft: {-panStep, 0, -1}, term.KeyRight: {panStep, 0, 1}, term.KeyUp: {0, -panStep, -1}, term.KeyDown: {0, panStep, 1}}
	runeVec                         = map[rune][3]float64{'h': {-panStep, 0, -1}, 'l': {panStep, 0, 1}, 'k': {0, -panStep, -1}, 'j': {0, panStep, 1}, 'w': {0, -panStep, 0}, 's': {0, panStep, 0}, 'a': {-panStep, 0, 0}}
	palettes                        = map[string][7]string{
		"grok-neon": {"\x1b[38;2;0;245;212m", "\x1b[38;2;148;163;184m", "\x1b[38;2;52;211;153m", "\x1b[38;2;251;191;36m", "\x1b[38;2;244;63;94m", "\x1b[38;2;0;180;216m", "\x1b[1;38;2;0;245;212m"}, "catppuccin": {"\x1b[38;2;203;166;247m", "\x1b[38;2;166;173;200m", "\x1b[38;2;166;227;161m", "\x1b[38;2;249;226;175m", "\x1b[38;2;243;139;168m", "\x1b[38;2;137;180;250m", "\x1b[1;38;2;203;166;247m"},
		"tokyo-night": {"\x1b[38;2;122;162;247m", "\x1b[38;2;169;177;214m", "\x1b[38;2;158;206;106m", "\x1b[38;2;224;175;104m", "\x1b[38;2;247;118;142m", "\x1b[38;2;86;95;137m", "\x1b[1;38;2;125;207;255m"}, "nord": {"\x1b[38;2;136;192;208m", "\x1b[38;2;165;177;194m", "\x1b[38;2;163;190;140m", "\x1b[38;2;235;203;139m", "\x1b[38;2;191;97;106m", "\x1b[38;2;129;161;193m", "\x1b[1;38;2;136;192;208m"},
		"gruvbox": {"\x1b[38;2;250;189;47m", "\x1b[38;2;189;174;147m", "\x1b[38;2;184;187;38m", "\x1b[38;2;254;128;25m", "\x1b[38;2;251;73;52m", "\x1b[38;2;146;131;116m", "\x1b[1;38;2;250;189;47m"}, "light": {"\x1b[38;2;2;132;199m", "\x1b[38;2;100;116;139m", "\x1b[38;2;5;150;105m", "\x1b[38;2;217;119;6m", "\x1b[38;2;225;29;72m", "\x1b[38;2;100;116;139m", "\x1b[1;38;2;2;132;199m"},
		"zen-mono": {"\x1b[1m", "\x1b[2m", "\x1b[37m", "\x1b[1m", "\x1b[1;31m", "\x1b[2m", "\x1b[1m"}, "antigravity": {"\x1b[38;2;56;189;248m", "\x1b[38;2;148;163;184m", "\x1b[38;2;52;211;153m", "\x1b[38;2;251;191;36m", "\x1b[38;2;244;63;94m", "\x1b[38;2;100;116;139m", "\x1b[1;38;2;56;189;248m"},
	}
	tierSpecs = [13]struct{ meta, mode, flags uint8 }{{0, 0, fPan | fFit | fNav | fPin}, {0, 0, fFit | fNav | fPin}, {1, 0, fFit | fNav | fPin}, {0, 0, fCNav | fFit | fNav | fPin}, {1, 0, fCNav | fCZoom | fPan | fFit | fNav | fPin}, {1, 0, fCNav | fCZoom | fFit | fNav | fPin}, {0, 0, fCNav | fCZoom | fCPinDel | fPan | fFit | fNav | fPin}, {0, 0, fCNav | fCZoom | fCPinDel | fFit | fNav | fPin}, {1, 1, fCNav | fCZoom | fCPinDel | fPan | fFit | fNav | fPin}, {1, 1, fCNav | fCZoom | fCPinDel | fFit | fNav | fPin}, {2, 1, fCNav | fCZoom | fCPinDel | fFit | fNav | fPin}, {2, 2, fCNav | fCZoom | fCPinDel | fNav | fPin}, {3, 2, fCNav | fCZoom | fCPinDel}}
)

type (
	Options           struct { SessionID, InitialTargetID, Protocol string; Dump, KeepAltScreen, ForceGUI bool; Width, Height int; ActionDeps actions.ActionDeps; In io.Reader; Out io.Writer }
	ViewerItem        struct { Kind, ID string; Index int; Name, Path, Mime, Source string; Width, Height int; Bytes int64; EstTokens int; Pinned bool }
	GraphicsOverlay   struct { Protocol string; TopRow, LeftCol int; PlacementKey, EscapePayload string }
	FrameResult       struct { Output core.RenderOutput; Overlay GraphicsOverlay; WindowRect core.Rect; CanvasTopY, CanvasBotY int }
	placementCacheKey struct { path string; mtimeUnixNano, size int64; protocol string; canvasCols, canvasRows, cellPxW10, cellPxH10, zoom100, panX100, panY100 int }
	hbFrameKey        struct { path string; mtime, size int64; cols, rows, z100, px100, py100, cRows int; bCol string }
	State             struct { Opts Options; SessionID string; Config core.Config; UI core.SessionUIState; Items []ViewerItem; Selected int; Zoom, PanX, PanY float64; ProtocolMode, HoveredID, StatusMsg string; LastOutput core.RenderOutput; LastWinRect core.Rect; QuitRequested bool; nativeProtocol string; cache map[placementCacheKey]*media.HiResPlacement; clipTempPath, clipTempHash string; initialized bool; hbKey hbFrameKey; hbFramed []string; outBuf, rBuf, tmp, lblBuf []byte; lineOff [][2]int; tbRects []core.Rect }
	vPal              struct { noColor bool; c [7]string; reset string }; rowBuf struct { col int; buf []byte; rects []core.Rect }; tbBtn struct { id, label, color, uri, tip string; w int }
	probeResult       struct { Kitty, Sixel bool; CellW, CellH int }
	probeReader       struct { ch chan []byte; res chan probeResult; cur []byte }
)

func b2s(b []byte) string { return unsafe.String(unsafe.SliceData(b), len(b)) }
func (p vPal) appC(b []byte, col, s string) []byte { if p.noColor || col == "" || s == "" { return append(b, s...) }; return append(append(append(b, col...), s...), p.reset...) }
func (p vPal) w(i int, s string) string            { if p.noColor || p.c[i] == "" || s == "" { return s }; return p.c[i] + s + p.reset }
func (r *rowBuf) tx(s string, w int)               { r.buf = append(r.buf, s...); r.col += w }
func (r *rowBuf) txC(p vPal, col, s string, w int) { r.buf = p.appC(r.buf, col, s); r.col += w }
func (r *rowBuf) bt(p vPal, id, col, lbl, u, t string, w int) { if u != "" && w > 0 { r.rects = append(r.rects, core.Rect{X: r.col, W: w, H: 1, ID: id, ActionURI: u, Tooltip: t}) }; r.buf = p.appC(r.buf, col, lbl); r.col += w }
func repSp(n int) string { if n <= 0 { return "" }; if n <= len(spaces256) { return spaces256[:n] }; return strings.Repeat(" ", n) }
func repDs(n int) string { if n <= 0 { return "" }; if n <= 256 { return dashes256[:n*3] }; return strings.Repeat("─", n) }
func resolvePal(th string) vPal { if strings.TrimSpace(os.Getenv("NO_COLOR")) != "" || strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") { return vPal{noColor: true} }; c, ok := palettes[strings.ToLower(strings.TrimSpace(th))]; if !ok { c = palettes["antigravity"] }; return vPal{c: c, reset: term.SeqResetSGR} }

// resolveGraphicsProtocol maps explicit modes, then defers to media.ResolvePreviewMode (AGY_HUD_IMAGE_PROTOCOL + the shared
// terminal table): Kitty Graphics (Kitty, Ghostty, Konsole, Warp), iTerm2 OSC 1337 (iTerm2, WezTerm, Rio, Tabby, Mintty), Sixel
// (Foot, mlterm; Windows Terminal/XTerm/Contour via the live DA1 probe in Run) and 24-bit quadrant-block fallback elsewhere.
func resolveGraphicsProtocol(mode string) string {
	if p := protoMap[strings.ToLower(strings.TrimSpace(mode))]; p != "" { return p }; return media.ResolvePreviewMode("auto")
}
func isHD(p string) bool { return p == "kitty" || p == "iterm2" || p == "sixel" }

// parseProbeReplies strips capability replies (Kitty APC "_G...", DA1 "[?...c", XTWINOPS "[6;H;Wt") out of buf into res and returns
// the remaining user bytes, an incomplete trailing reply prefix to retry with the next chunk, and whether DA1 (the end marker) arrived.
func parseProbeReplies(buf []byte, res *probeResult) (user, pending []byte, done bool) {
	for i := 0; i < len(buf); {
		if buf[i] != 0x1b { user = append(user, buf[i]); i++; continue }
		if i+1 >= len(buf) { return user, buf[i:], done }
		switch j := i + 1; buf[j] {
		case '_':
			end := bytes.Index(buf[j:], []byte("\x1b\\")); if end < 0 { return user, buf[i:], done }
			if body := buf[j+1 : j+end]; len(body) > 0 && body[0] == 'G' { if bytes.Contains(body, []byte("i=31")) && bytes.Contains(body, []byte(";OK")) { res.Kitty = true } } else { user = append(user, buf[i:j+end+2]...) }; i = j + end + 2
		case '[':
			k := j + 1; for k < len(buf) && buf[k] >= 0x30 && buf[k] <= 0x3F { k++ }
			if k >= len(buf) { if k == j+1 || buf[j+1] == '?' || buf[j+1] == '6' { return user, buf[i:], done }; return append(user, buf[i:]...), nil, done }
			params, fin := buf[j+1:k], buf[k]
			switch {
			case fin == 'c' && len(params) > 0 && params[0] == '?': for _, p := range bytes.Split(params[1:], []byte{';'}) { if string(p) == "4" { res.Sixel = true } }; done = true
			case fin == 't' && bytes.HasPrefix(params, []byte("6;")): if f := bytes.Split(params[2:], []byte{';'}); len(f) == 2 { if ch, e1 := strconv.Atoi(string(f[0])); e1 == nil { if cw, e2 := strconv.Atoi(string(f[1])); e2 == nil && ch > 0 && cw > 0 { res.CellW, res.CellH = cw, ch } } }
			default: user = append(user, buf[i:k+1]...)
			}; i = k + 1
		default: user = append(user, buf[i]); i++
		}
	}
	return user, nil, done
}

// capProbeQueryForOS returns the live terminal capability probe sequence safe for goos. On Windows, conhost.exe prints Kitty
// APC queries as raw ASCII text and System32\conhost.exe swallows DCS Sixel, so Kitty APC is never emitted and only native
// Windows Terminal (WT_SESSION without Warp) is probed for cell pixel size + DA1 Sixel support.
func capProbeQueryForOS(goos string, getenv func(string) string) string {
	if getenv == nil { getenv = os.Getenv }
	if goos != "windows" { return capProbeQuery }
	if strings.TrimSpace(getenv("WARP_IS_LOCAL_SHELL_SESSION")) != "" { return "" }
	switch strings.ToLower(strings.TrimSpace(getenv("TERM_PROGRAM"))) {
	case "windowsterminal", "windows terminal", "windows_terminal":
		return winSixelProbeQuery
	case "":
		if strings.TrimSpace(getenv("WT_SESSION")) != "" { return winSixelProbeQuery }
	}
	return ""
}

// startCapProbe writes query and tees in through a filter that swallows probe replies (even late ones, within probeWindow)
// while forwarding every user keystroke/mouse byte unchanged to the returned reader; the parsed result is delivered once on res.
func startCapProbe(ctx context.Context, in io.Reader, out io.Writer, query string) *probeReader {
	p := &probeReader{ch: make(chan []byte, 64), res: make(chan probeResult, 1)}
	_, _ = io.WriteString(out, query)
	chunks := make(chan []byte, 8)
	go func() {
		defer close(chunks)
		buf := make([]byte, 4096)
		for {
			n, err := in.Read(buf)
			if n > 0 {
				select { case chunks <- bytes.Clone(buf[:n]): case <-ctx.Done(): return }
			}
			if err != nil { return }
		}
	}()
	go func() {
		defer close(p.ch)
		var res probeResult
		var pending []byte
		timer := time.NewTimer(probeWindow)
		defer timer.Stop()
		deadline := timer.C
		var partial <-chan time.Time
		for {
			var data []byte
			eof := false
			select {
			case <-ctx.Done(): return
			case <-deadline:
				p.res <- res
				data, pending, deadline, partial = pending, nil, nil, nil
			case <-partial:
				// A standalone Esc must still reach the normal key decoder.
				data, pending, partial = pending, nil, nil
			case chunk, ok := <-chunks:
				data, eof = chunk, !ok
				if deadline != nil {
					var done bool
					data, pending, done = parseProbeReplies(append(pending, data...), &res)
					partial = nil
					if done || eof {
						p.res <- res
						data, pending, deadline = append(data, pending...), nil, nil
					} else if len(pending) != 0 {
						partial = time.After(probeWait)
					}
				}
			}
			if len(data) > 0 { select { case p.ch <- data: case <-ctx.Done(): return } }
			if eof { return }
		}
	}()
	return p
}
func (p *probeReader) Read(b []byte) (int, error) { for len(p.cur) == 0 { c, ok := <-p.ch; if !ok { return 0, io.EOF }; p.cur = c }; n := copy(b, p.cur); p.cur = p.cur[n:]; return n, nil }

func NewState(opts Options) *State { sid := actions.ResolveSessionID(""); if ex := strings.TrimSpace(opts.SessionID); ex != "" { sid = core.SanitizeID(ex) }; pm := protoMap[strings.ToLower(strings.TrimSpace(opts.Protocol))]; if pm == "" { pm = "auto" }; np := ""; if isHD(pm) { np = pm }; st := &State{Opts: opts, SessionID: sid, Zoom: 1, ProtocolMode: pm, nativeProtocol: np, cache: map[placementCacheKey]*media.HiResPlacement{}}; st.Reload(); return st }
func (s *State) Close() { s.removeClipTemp() }
func (s *State) EffectiveProtocol() string { if s == nil { return resolveGraphicsProtocol("auto") }; return resolveGraphicsProtocol(s.ProtocolMode) }
func (s *State) removeClipTemp() { if s == nil || s.clipTempPath == "" { return }; old := s.clipTempPath; _ = os.Remove(old); s.clipTempPath, s.clipTempHash = "", ""; for k := range s.cache { if k.path == old { delete(s.cache, k) } } }
func (s *State) HitTest(x, y int) (core.Rect, bool) { if s != nil { for i := len(s.LastOutput.Rects) - 1; i >= 0; i-- { if r := s.LastOutput.Rects[i]; r.ActionURI != "" && r.Contains(x, y) { return r, true } } }; return core.Rect{}, false }
func (s *State) Reload() {
	if s == nil { return }; prevID, projDir := "", ""; if s.initialized && s.Selected >= 0 && s.Selected < len(s.Items) { prevID = s.Items[s.Selected].ID }
	var snap core.HudSnapshot; hasSnap := core.ReadJSONSafe(core.SnapshotCachePath(s.SessionID), &snap) == nil; if hasSnap { if snap.Status != nil { projDir = strings.TrimSpace(snap.Status.EffectiveProjectDir()) }; if projDir == "" { projDir = strings.TrimSpace(snap.Git.RepoRoot) } }
	cfg := config.Load(projDir); var ui core.SessionUIState; if core.ReadJSONSafe(core.SessionStatePath(s.SessionID), &ui) != nil && hasSnap { ui = snap.UI }; if th := strings.TrimSpace(ui.ActiveTheme); th != "" { cfg.Theme = th }; cfg.Language = telemetry.ResolveEffectiveLanguage(cfg.Language, ui); s.Config, s.UI = cfg, ui
	staged, _ := media.ListStaged(s.SessionID); items, seen := make([]ViewerItem, 0, len(staged)+1), map[string]struct{}{}
	for i, it := range staged { idx, name, id := it.Index, strings.TrimSpace(it.Name), strings.TrimSpace(it.ID); if idx <= 0 { idx = i + 1 }; if name == "" && it.Path != "" { name = filepath.Base(it.Path) }; if id == "" { id = strconv.Itoa(idx) }; w, h, tok, sz := it.Width, it.Height, it.EstTokens, it.Bytes; if it.Path != "" && (w <= 0 || h <= 0 || sz <= 0) { if info, e := os.Stat(it.Path); e == nil && sz <= 0 { sz = info.Size() }; if w <= 0 || h <= 0 { if hdr, e := media.InspectImageFile(it.Path); e == nil { w, h = hdr.Width, hdr.Height; if tok <= 0 { tok = hdr.EstTokens } } } }; if norm := canonPath(it.Path); norm != "" { seen[norm] = struct{}{} }; items = append(items, ViewerItem{"staged", id, idx, name, it.Path, it.Mime, it.Source, w, h, sz, tok, it.Pinned}) }
	if isClipTarget(s.Opts.InitialTargetID) { if ci, ok := s.loadClipItem(seen); ok { ci.Index = len(items) + 1; items = append(items, ci) } } else if len(items) == 0 && strings.TrimSpace(s.Opts.InitialTargetID) == "" && !s.Opts.Dump { if ci, ok := s.loadCachedClipItem(seen); ok { ci.Index = 1; items = append(items, ci) } }
	if s.clipTempPath != "" && (len(items) == 0 || items[len(items)-1].Path != s.clipTempPath) { s.removeClipTemp() }
	s.Items = items; if !s.initialized { s.initialized, s.Selected = true, max(0, matchTarget(s.Items, s.Opts.InitialTargetID)); return }; if len(s.Items) == 0 { s.Selected = 0; return }; if prevID != "" { if idx := matchTarget(s.Items, prevID); idx >= 0 { s.Selected = idx; return } }; s.Selected = min(len(s.Items)-1, max(0, s.Selected))
}
func (s *State) loadClipItem(seen map[string]struct{}) (ViewerItem, bool) {
	var clip *core.ClipboardMedia; if strings.TrimSpace(os.Getenv("AGY_HUD_MOCK_CLIPBOARD")) == "" { var c core.ClipboardMedia; if core.ReadJSONSafe(core.ClipboardCachePath(), &c) == nil && c.HasImage && c.Path != "" { if _, e := os.Stat(c.Path); e == nil { clip = &c } } }; if clip == nil { if p, e := media.ProbeClipboard(false); e == nil && p != nil && p.HasImage { clip = p } }; if clip == nil || !clip.HasImage { return ViewerItem{}, false }
	p, w, h, tok, sz, mime, name := strings.TrimSpace(clip.Path), clip.Width, clip.Height, clip.EstTokens, clip.Bytes, clip.Mime, strings.TrimSpace(clip.Name); if p != "" { if _, e := os.Stat(p); e != nil { p = "" } }; if p == "" && s.clipTempPath != "" && clip.SHA256 != "" && clip.SHA256 == s.clipTempHash { if _, e := os.Stat(s.clipTempPath); e == nil { p = s.clipTempPath } }
	if p == "" { raw, rn, rm, err := media.ReadClipboardImageWithMeta(); if err != nil || len(raw) == 0 { return ViewerItem{}, false }; if rn != "" && name == "" { name = rn }; if rm != "" && mime == "" { mime = rm }; if hdr, e := media.InspectImageBytes(raw); e == nil { if w <= 0 || h <= 0 { w, h = hdr.Width, hdr.Height }; if tok <= 0 { tok = hdr.EstTokens }; if mime == "" { mime = hdr.Mime } }; sz = int64(len(raw)); ext := ".png"; if mime == "image/jpeg" { ext = ".jpg" } else if mime == "image/gif" { ext = ".gif" }; tf, e := os.CreateTemp("", "agy-hud-clip-*"+ext); if e != nil { return ViewerItem{}, false }; _, we := tf.Write(raw); if ce := tf.Close(); we != nil || ce != nil { _ = os.Remove(tf.Name()); return ViewerItem{}, false }; s.removeClipTemp(); s.clipTempPath, s.clipTempHash, p = tf.Name(), media.SHA256Hex(raw), tf.Name() }
	if norm := canonPath(p); norm != "" { if _, dup := seen[norm]; dup { if p == s.clipTempPath { s.removeClipTemp() }; return ViewerItem{}, false }; seen[norm] = struct{}{} }
	if name == "" { name = filepath.Base(p) }; if name == "" || name == "." { name = "clipboard.png" }; if (w <= 0 || h <= 0) && p != "" { if hdr, e := media.InspectImageFile(p); e == nil { w, h = hdr.Width, hdr.Height; if tok <= 0 { tok = hdr.EstTokens }; if mime == "" { mime = hdr.Mime } } }; if sz <= 0 && p != "" { if info, e := os.Stat(p); e == nil { sz = info.Size() } }
	return ViewerItem{"clipboard", "clipboard", 0, name, p, mime, "clipboard", w, h, sz, tok, false}, true
}
func (s *State) loadCachedClipItem(seen map[string]struct{}) (ViewerItem, bool) {
	var c core.ClipboardMedia
	if core.ReadJSONSafe(core.ClipboardCachePath(), &c) != nil || !c.HasImage { return ViewerItem{}, false }
	// Windows screenshots are bitmaps with no filesystem path. Alt+I opens
	// without a target, so a positive cache entry needs the same materialization
	// as an explicit clipboard click. Never probe an empty or unknown clipboard.
	if strings.TrimSpace(c.Path) == "" {
		if runtime.GOOS == "windows" { return s.loadClipItem(seen) }
		return ViewerItem{}, false
	}
	p := strings.TrimSpace(c.Path); info, err := os.Stat(p); if err != nil || info.IsDir() { return ViewerItem{}, false }
	if norm := canonPath(p); norm != "" { if _, dup := seen[norm]; dup { return ViewerItem{}, false }; seen[norm] = struct{}{} }
	name, w, h, tok, sz, mime := strings.TrimSpace(c.Name), c.Width, c.Height, c.EstTokens, c.Bytes, c.Mime
	if name == "" { name = filepath.Base(p) }; if name == "" || name == "." { name = "clipboard.png" }
	if w <= 0 || h <= 0 { if hdr, e := media.InspectImageFile(p); e == nil { w, h = hdr.Width, hdr.Height; if tok <= 0 { tok = hdr.EstTokens }; if mime == "" { mime = hdr.Mime } } }
	if sz <= 0 { sz = info.Size() }
	return ViewerItem{"clipboard", "clipboard", 0, name, p, mime, "clipboard", w, h, sz, tok, false}, true
}
func (s *State) loadDecodedImage(it ViewerItem) (image.Image, int64, int64, error) {
	if strings.TrimSpace(it.Path) == "" { return nil, 0, 0, fmt.Errorf("imgviewer: empty image path") }
	info, err := os.Stat(it.Path); if err != nil { return nil, 0, 0, err }
	raw, err := os.ReadFile(it.Path); if err != nil { return nil, 0, 0, err }
	if img, _, derr := image.Decode(bytes.NewReader(raw)); derr == nil && img != nil { return img, info.ModTime().UnixNano(), info.Size(), nil }
	if img, ferr := decodeImageOSFallback(it.Path); ferr == nil && img != nil { return img, info.ModTime().UnixNano(), info.Size(), nil }
	return nil, 0, 0, media.ErrUnsupportedImage
}
func (s *State) StepEvent(ev term.InputEvent) bool {
	if s == nil { return false }
	if ev.Kind == term.EventMouse {
		switch m := ev.Mouse; m.Action {
		case term.MouseActionMotion, term.MouseActionDrag: nh := ""; if r, ok := s.HitTest(m.X, m.Y); ok { nh = r.ID }; if nh != s.HoveredID { s.HoveredID = nh; return true }
		case term.MouseActionWheelUp: if m.Shift && s.Zoom > 1.001 { return s.panBy(-panStep, 0) }; return s.panOrNav(0, -panStep, -1)
		case term.MouseActionWheelDown: if m.Shift && s.Zoom > 1.001 { return s.panBy(panStep, 0) }; return s.panOrNav(0, panStep, 1)
		case term.MouseActionWheelLeft: return s.panOrNav(-panStep, 0, -1); case term.MouseActionWheelRight: return s.panOrNav(panStep, 0, 1)
		case term.MouseActionPress: if m.Button == term.MouseButtonLeft { if r, ok := s.HitTest(m.X, m.Y); ok && r.ActionURI != "" { return s.dispatchURI(r.ActionURI) }; if s.LastWinRect.W > 0 && s.LastWinRect.H > 0 && !s.LastWinRect.Contains(m.X, m.Y) { s.QuitRequested = true; return true } }
		}; return false
	}
	if ev.Kind != term.EventKey { return false }; k := ev.Key; if u := keyURI[k.Code]; u != "" { return s.dispatchURI(u) }; if v, ok := keyVec[k.Code]; ok { return s.panOrNav(v[0], v[1], int(v[2])) }
	if k.Code != term.KeyRune || k.Ctrl || k.Alt { return false }; r := k.Rune; if r >= 'A' && r <= 'Z' { r += 32 }
	if u := runeURI[r]; u != "" { return s.dispatchURI(u) }; if v, ok := runeVec[r]; ok { if v[2] == 0 { return s.Zoom > 1.001 && s.panBy(v[0], v[1]) }; return s.panOrNav(v[0], v[1], int(v[2])) }
	if r == 'd' { if s.Zoom > 1.001 { return s.panBy(panStep, 0) }; return s.deleteSelected() }; if r >= '1' && r <= '9' { return s.selectItem(int(r - '1')) }; return false
}
func (s *State) dispatchURI(u string) bool {
	if rest, ok := strings.CutPrefix(u, "viewer://nav/select/"); ok { if idx, e := strconv.Atoi(rest); e == nil { return s.selectItem(idx) }; return false }
	switch u { case "viewer://close": s.QuitRequested = true; return true; case "viewer://mode/toggle": return s.toggleMode(); case "viewer://nav/prev": return s.stepItem(-1); case "viewer://nav/next": return s.stepItem(1); case "viewer://zoom/in": return s.stepZoom(1); case "viewer://zoom/out": return s.stepZoom(-1); case "viewer://zoom/fit": return s.zoomFit(); case "viewer://item/pin": return s.togglePin(); case "viewer://item/delete": return s.deleteSelected(); case "viewer://pan/left": return s.panBy(-panStep, 0); case "viewer://pan/right": return s.panBy(panStep, 0); case "viewer://pan/up": return s.panBy(0, -panStep); case "viewer://pan/down": return s.panBy(0, panStep) }; return false
}
func (s *State) panOrNav(dx, dy float64, step int) bool { if s.Zoom > 1.001 { return s.panBy(dx, dy) }; return s.stepItem(step) }
func (s *State) stepItem(d int) bool                    { if len(s.Items) <= 1 { return false }; s.Selected, s.Zoom, s.PanX, s.PanY, s.StatusMsg = (s.Selected+d+len(s.Items))%len(s.Items), 1, 0, 0, ""; return true }
func (s *State) selectItem(i int) bool                  { if i < 0 || i >= len(s.Items) || i == s.Selected { return false }; s.Selected, s.Zoom, s.PanX, s.PanY, s.StatusMsg = i, 1, 0, 0, ""; return true }
func (s *State) stepZoom(dir int) bool {
	if len(s.Items) == 0 { return false }
	if dir > 0 { for _, z := range zoomSteps { if z > s.Zoom+0.01 { s.Zoom, s.StatusMsg = z, strconv.Itoa(int(math.Round(z*100)))+"%"; return true } }; return false }
	for i := len(zoomSteps) - 1; i >= 0; i-- { if z := zoomSteps[i]; z < s.Zoom-0.01 { s.Zoom = z; if z <= 1.001 { s.Zoom, s.PanX, s.PanY = 1, 0, 0 }; s.StatusMsg = strconv.Itoa(int(math.Round(s.Zoom*100))) + "%"; return true } }; return false
}
func (s *State) zoomFit() bool { if len(s.Items) == 0 { return false }; ch := math.Abs(s.Zoom-1) > 0.001 || math.Abs(s.PanX) > 0.001 || math.Abs(s.PanY) > 0.001; s.Zoom, s.PanX, s.PanY = 1, 0, 0; if ch { s.StatusMsg = i18n.Lookup(s.Config.Language).ViewerBtnFit }; return ch }
func (s *State) panBy(dx, dy float64) bool { if len(s.Items) == 0 || s.Zoom <= 1.001 { return false }; nx, ny := min(1.0, max(-1.0, s.PanX+dx)), min(1.0, max(-1.0, s.PanY+dy)); if math.Abs(nx-s.PanX) < 0.001 && math.Abs(ny-s.PanY) < 0.001 { return false }; s.PanX, s.PanY = nx, ny; return true }
func (s *State) toggleMode() bool { cat, cur := i18n.Lookup(s.Config.Language), s.EffectiveProtocol(); if isHD(cur) { s.nativeProtocol, s.ProtocolMode, s.StatusMsg = cur, "halfblock", cat.ViewerModeBlock; return true }; if isHD(s.nativeProtocol) { s.ProtocolMode, s.StatusMsg = s.nativeProtocol, cat.ViewerModeHD; return true }; if a := resolveGraphicsProtocol("auto"); isHD(a) { s.ProtocolMode, s.StatusMsg = a, cat.ViewerModeHD; return true }; s.ProtocolMode, s.StatusMsg = "halfblock", cat.ViewerModeBlock; return true }
func (s *State) togglePin() bool { if len(s.Items) == 0 || s.Selected < 0 || s.Selected >= len(s.Items) || s.Items[s.Selected].Kind != "staged" { return false }; it := s.Items[s.Selected]; u, err := media.TogglePin(s.SessionID, it.ID); if err != nil || u == nil { return false }; s.Items[s.Selected].Pinned = u.Pinned; s.syncSnap(); cat := i18n.Lookup(s.Config.Language); if u.Pinned { s.StatusMsg = cat.ViewerBtnPinned + " · " + it.Name } else { s.StatusMsg = cat.ViewerBtnPin + " · " + it.Name }; return true }
func (s *State) deleteSelected() bool {
	if len(s.Items) == 0 || s.Selected < 0 || s.Selected >= len(s.Items) { return false }; pi, it, cat := s.Selected, s.Items[s.Selected], i18n.Lookup(s.Config.Language)
	if it.Kind == "clipboard" { var err error; if s.Opts.ActionDeps.ClearClipboard != nil { err = s.Opts.ActionDeps.ClearClipboard() } else { err = media.ClearClipboardImage() }; if err != nil { s.StatusMsg = err.Error(); return true }; s.removeClipTemp(); s.Items = append(s.Items[:pi], s.Items[pi+1:]...) } else { var err error; custom := s.Opts.ActionDeps.RemoveStaged != nil; if custom { err = s.Opts.ActionDeps.RemoveStaged(s.SessionID, it.ID) } else { err = media.RemoveStaged(s.SessionID, it.ID) }; if err != nil { s.StatusMsg = err.Error(); return true }; s.syncSnap(); clear(s.cache); s.hbKey = hbFrameKey{}; s.Reload(); if custom { if idx := matchTarget(s.Items, it.ID); idx >= 0 { s.Items = append(s.Items[:idx], s.Items[idx+1:]...) } } }
	s.Zoom, s.PanX, s.PanY = 1, 0, 0; if len(s.Items) == 0 { s.QuitRequested = true; return true }; s.Selected, s.StatusMsg = min(pi, len(s.Items)-1), cat.BtnDelete+" · "+it.Name; return true
}
func (s *State) syncSnap() { sp := core.SnapshotCachePath(s.SessionID); var snap core.HudSnapshot; if core.ReadJSONSafe(sp, &snap) == nil { if f, e := media.ListStaged(s.SessionID); e == nil { snap.StagedMedia = f; _ = core.WriteJSONCompactAtomic(sp, &snap) } } }
func (s *State) getPlacement(it ViewerItem, cw, ch int, pxW, pxH float64) (*media.HiResPlacement, placementCacheKey, error) {
	if it.Path == "" { return nil, placementCacheKey{}, fmt.Errorf("imgviewer: empty image path") }
	info, err := os.Stat(it.Path); if err != nil { return nil, placementCacheKey{}, err }; pxW, pxH, proto := defPos(pxW, 24), defPos(pxH, 48), s.EffectiveProtocol()
	k := placementCacheKey{it.Path, info.ModTime().UnixNano(), info.Size(), proto, cw, ch, int(math.Round(pxW * 10)), int(math.Round(pxH * 10)), int(math.Round(s.Zoom * 100)), int(math.Round(s.PanX * 100)), int(math.Round(s.PanY * 100))}
	if s.cache == nil { s.cache = map[placementCacheKey]*media.HiResPlacement{} }; if c := s.cache[k]; c != nil { return c, k, nil }
	p, err := media.BuildHiResPlacement(media.HiResPlacementSpec{Path: it.Path, Protocol: proto, CanvasCols: cw, CanvasRows: ch, CellPxW: pxW, CellPxH: pxH, Zoom: s.Zoom, PanX: s.PanX, PanY: s.PanY})
	if err != nil { return nil, k, err }; if len(s.cache) >= maxPlacementCache { clear(s.cache) }; s.cache[k] = p; return p, k, nil
}
func (s *State) startLn() int { if len(s.lineOff) > 0 { s.outBuf = append(s.outBuf, '\n') }; return len(s.outBuf) }
func (s *State) endLn(st int) { s.lineOff = append(s.lineOff, [2]int{st, len(s.outBuf)}) }
func (s *State) mkLbl(pre, body, suf string) string { n0 := len(s.lblBuf); s.lblBuf = append(append(append(s.lblBuf, pre...), body...), suf...); return b2s(s.lblBuf[n0:]) }
func RenderFrame(state *State, cols, rows int, cellPxW, cellPxH float64) FrameResult {
	if state == nil { state = NewState(Options{}) }; if cols <= 0 { cols = 100 }; if rows <= 0 { rows = 28 }; cols, rows = max(20, cols), max(7, rows); cellPxW, cellPxH = defPos(cellPxW, 24), defPos(cellPxH, 48)
	cat, pal := i18n.Lookup(state.Config.Language), resolvePal(state.Config.Theme)
	mx, my := 0, 0; if cols >= 88 && rows >= 22 { mx, my = 2, 1 }; winW, winH := cols-mx*2, rows-my*2; innerW := max(2, winW-4); winRect := core.Rect{X: mx, Y: my, W: winW, H: winH, ID: "viewer:window"}
	lm, bCol := repSp(mx), pal.c[5]; if pal.noColor { bCol = "" }; hasFilm := len(state.Items) > 1 && winH >= 7; chrome := 4; if hasFilm { chrome = 5 }; cRows, cX, cY := max(2, winH-chrome), mx+2, my+3; cEndY := cY + cRows - 1
	var cur *ViewerItem; if len(state.Items) > 0 { state.Selected = min(len(state.Items)-1, max(0, state.Selected)); cur = &state.Items[state.Selected] }
	state.outBuf, state.lineOff, state.lblBuf = state.outBuf[:0], state.lineOff[:0], state.lblBuf[:0]; if cap(state.outBuf) < cols*rows*2 { state.outBuf = make([]byte, 0, cols*rows*2) }; rects := make([]core.Rect, 0, 16)
	emitFrame := func(b []byte, vw int) { st := state.startLn(); state.outBuf = pal.appC(append(state.outBuf, lm...), bCol, "│ "); if vw > innerW { state.outBuf = append(state.outBuf, term.TruncateANSI(string(b), innerW)...); vw = innerW } else { state.outBuf = append(state.outBuf, b...) }; state.outBuf = pal.appC(append(state.outBuf, repSp(innerW-vw)...), bCol, " │"); state.endLn(st) }
	addRects := func(src []core.Rect, ox, oy, mw int) { for _, r := range src { if r.ActionURI == "" || r.X >= mw { continue }; if r.X+r.W > mw { r.W = mw - r.X }; if r.W > 0 { r.X += ox; r.Y = oy; rects = append(rects, r) } } }
	for range my { state.endLn(state.startLn()) }
	cl := state.mkLbl("[✕ ", cat.BtnClose, " Esc]"); if winW < 56 || term.VisibleWidth(cl) > winW/2 { cl = "[✕ Esc]" }; if winW < 30 { cl = "[✕]" }
	clW := term.VisibleWidth(cl); top := rowBuf{buf: state.rBuf[:0], rects: state.tbRects[:0]}; top.txC(pal, bCol, "╭─ ", 3)
	if maxTW := winW - clW - 9; maxTW > 0 {
		tb0 := append(append(state.tmp[:0], "🖼 "...), cat.ViewerTitle...); baseLen := len(tb0); if len(state.Items) > 0 { tb0 = append(strconv.AppendInt(append(strconv.AppendInt(append(tb0, " ["...), int64(state.Selected+1), 10), '/'), int64(len(state.Items)), 10), ']') }
		hp := b2s(tb0); hw := term.VisibleWidth(hp); if cur == nil || hw >= maxTW-4 || maxTW-hw-3 < 4 { t := width.Truncate(hp, maxTW, "…"); top.txC(pal, pal.c[6], t, term.VisibleWidth(t)) } else { ns := width.Truncate(cur.Name, maxTW-hw-3, "…"); top.txC(pal, pal.c[6], hp[:baseLen], 0); top.txC(pal, pal.c[0], hp[baseLen:], hw); top.txC(pal, pal.c[1], " · ", 3); top.txC(pal, pal.c[0], ns, term.VisibleWidth(ns)) }; top.tx(" ", 1)
	}
	if d := max(0, winW-top.col-(1+clW+3)); d > 0 { top.txC(pal, bCol, repDs(d), d) }; if top.col+1+clW+3 <= winW { top.tx(" ", 1) }; top.bt(pal, "viewer:close", pal.c[4], cl, "viewer://close", cat.BtnClose, clW)
	if rem := winW - top.col; rem >= 3 { top.txC(pal, bCol, " ", 1); top.txC(pal, bCol, repDs(rem-2), rem-2); top.txC(pal, bCol, "╮", 1) } else if rem == 2 { top.txC(pal, bCol, "─╮", 2) } else if rem == 1 { top.txC(pal, bCol, "╮", 1) }
	sTop := state.startLn(); state.outBuf = append(state.outBuf, lm...); if top.col <= winW { state.outBuf = append(state.outBuf, top.buf...) } else { state.outBuf = append(state.outBuf, term.TruncateANSI(string(top.buf), winW)...) }; state.endLn(sTop); addRects(top.rects, mx, my, winW); state.rBuf, state.tbRects = top.buf[:0], top.rects[:0]
	tb := buildToolbar(state, cur, innerW, pal, cat); emitFrame(tb.buf, tb.col); addRects(tb.rects, cX, len(state.lineOff)-1, innerW); state.rBuf, state.tbRects = tb.buf[:0], tb.rects[:0]
	sDiv := state.startLn(); state.outBuf = pal.appC(pal.appC(pal.appC(append(state.outBuf, lm...), bCol, "├"), bCol, repDs(max(0, winW-2))), bCol, "┤"); state.endLn(sDiv); var overlay GraphicsOverlay
	centerMsgs := func(msgs []string) { tp := max(0, (cRows-len(msgs))/2); for r := range cRows { if idx := r - tp; idx >= 0 && idx < len(msgs) { m := term.TruncateANSI(msgs[idx], innerW); mw := term.VisibleWidth(m); pl := max(0, (innerW-mw)/2); b := append(append(state.rBuf[:0], repSp(pl)...), m...); emitFrame(b, pl+mw); state.rBuf = b[:0] } else { emitFrame(nil, 0) } } }
	if cur == nil { centerMsgs([]string{pal.w(1, width.Truncate(cat.Tab3MediaEmpty, innerW, "…"))}) } else if pl, key, err := state.getPlacement(*cur, innerW, cRows, cellPxW, cellPxH); err != nil || pl == nil {
		fb := []string{pal.w(3, "⚠ "+width.Truncate(cat.LightboxDecodeError, max(4, innerW-2), "…")), pal.w(1, width.Truncate(cat.MediaMetaFile+": "+cur.Name, innerW, "…"))}; if cur.Width > 0 && cur.Height > 0 { m := strconv.Itoa(cur.Width) + "×" + strconv.Itoa(cur.Height); if cur.Bytes > 0 { m += " · " + fmtBytes(cur.Bytes) }; fb = append(fb, pal.w(1, width.Truncate(m, innerW, "…"))) }; centerMsgs(fb)
	} else if pl.Protocol == "halfblock" {
		fk := hbFrameKey{key.path, key.mtimeUnixNano, key.size, cols, rows, key.zoom100, key.panX100, key.panY100, cRows, bCol}
		if state.hbKey != fk || len(state.hbFramed) != cRows {
			hb := pl.HalfBlockRows; if len(hb) > cRows { hb = hb[:cRows] }; tp, bl, br := max(0, min(pl.OffsetRow, cRows-len(hb))), pal.w(5, "│ "), pal.w(5, " │"); blk := lm + bl + repSp(innerW) + br; fr := make([]string, cRows)
			for r := range cRows { if i := r - tp; i >= 0 && i < len(hb) { rs, rw := hb[i], pl.CellW; if rw <= 0 || rw > innerW { rs = term.TruncateANSI(rs, innerW); rw = term.VisibleWidth(rs) }; padL := max(0, (innerW-rw)/2); fr[r] = lm + bl + repSp(padL) + rs + term.SeqResetSGR + repSp(max(0, innerW-padL-rw)) + br } else { fr[r] = blk } }
			state.hbKey, state.hbFramed = fk, fr
		}
		for _, ln := range state.hbFramed { st := state.startLn(); state.outBuf = append(state.outBuf, ln...); state.endLn(st) }; overlay = GraphicsOverlay{Protocol: "halfblock"}
	} else {
		for range cRows { emitFrame(nil, 0) }; tr, lc := cY+pl.OffsetRow+1, cX+pl.OffsetCol+1
		overlay = GraphicsOverlay{pl.Protocol, tr, lc, fmt.Sprintf("%s|%d|%d|%s|%dx%d|%dx%d|%d:%d|%d|%d,%d|@%d,%d|%s", key.path, key.mtimeUnixNano, key.size, key.protocol, cols, rows, key.canvasCols, key.canvasRows, key.cellPxW10, key.cellPxH10, key.zoom100, key.panX100, key.panY100, tr, lc, strings.ToLower(strings.TrimSpace(state.Config.Theme))), pl.EscapePayload}
	}
	if hasFilm { fm := buildFilmstrip(state, innerW, pal); emitFrame(fm.buf, fm.col); addRects(fm.rects, cX, len(state.lineOff)-1, innerW); state.rBuf, state.tbRects = fm.buf[:0], fm.rects[:0] }
	help := cat.ViewerFooterHelp; if state.Zoom > 1.001 { help = cat.ViewerPanHelp }; sBot := state.startLn(); state.outBuf = append(state.outBuf, lm...)
	if maxFW := winW - 6; maxFW <= 0 { state.outBuf = pal.appC(pal.appC(pal.appC(state.outBuf, bCol, "╰"), bCol, repDs(max(0, winW-2))), bCol, "╯") } else {
		state.outBuf = pal.appC(state.outBuf, bCol, "╰─ "); fw := 0
		if st := strings.TrimSpace(state.StatusMsg); st != "" { if strings.ContainsAny(st, "\r\n") { st = strings.NewReplacer("\r", " ", "\n", " ").Replace(st) }; sp0 := state.mkLbl("✓ ", st, ""); sw := term.VisibleWidth(sp0); if sw+3 < maxFW { rh := width.Truncate(help, maxFW-sw-3, "…"); state.outBuf = pal.appC(pal.appC(pal.appC(state.outBuf, pal.c[2], sp0), pal.c[1], " · "), pal.c[1], rh); fw = sw + 3 + term.VisibleWidth(rh) } else { t := width.Truncate(sp0, maxFW, "…"); state.outBuf = pal.appC(state.outBuf, pal.c[2], t); fw = term.VisibleWidth(t) } } else { t := width.Truncate(help, maxFW, "…"); state.outBuf = pal.appC(state.outBuf, pal.c[1], t); fw = term.VisibleWidth(t) }
		state.outBuf = pal.appC(pal.appC(pal.appC(state.outBuf, bCol, " "), bCol, repDs(max(1, winW-5-fw))), bCol, "╯")
	}
	state.endLn(sBot); for len(state.lineOff) < rows { state.endLn(state.startLn()) }; fullText := string(state.outBuf); lines := make([]string, len(state.lineOff)); for i, se := range state.lineOff { lines[i] = fullText[se[0]:se[1]] }
	if state.HoveredID != "" { mod := false; for _, r := range rects { if r.ID == state.HoveredID && r.ActionURI != "" { for dy := range max(1, r.H) { if ry := r.Y + dy; ry >= 0 && ry < len(lines) { lines[ry] = term.UnderlineCellSpan(lines[ry], r.X, r.W); mod = true } } } }; if mod { fullText = strings.Join(lines, "\n") } }
	out := core.RenderOutput{Lines: lines, Text: fullText, Rects: rects, Width: cols}; state.LastOutput, state.LastWinRect = out, winRect; return FrameResult{out, overlay, winRect, cY, cEndY}
}
func buildToolbar(state *State, item *ViewerItem, innerW int, pal vPal, cat i18n.Catalog) rowBuf {
	rw, proto := rowBuf{buf: state.rBuf[:0], rects: state.tbRects[:0]}, state.EffectiveProtocol(); modes, mCol, mTip := [3]string{state.mkLbl("[▀ ", cat.ViewerModeBlock, "]"), "[▀ 24b]", "[▀]"}, pal.c[3], cat.ViewerModeBlock; if isHD(proto) { modes, mCol, mTip = [3]string{state.mkLbl("[✦ ", cat.ViewerModeHD, "]"), "[✦ HD]", "[✦]"}, pal.c[2], cat.ViewerModeHD }
	if item == nil { mb := modes[0]; if term.VisibleWidth(mb)+6 > innerW { mb = modes[1] }; rw.bt(pal, "viewer:mode", mCol, mb, "viewer://mode/toggle", mTip, term.VisibleWidth(mb)); if av := innerW - rw.col - 2; av > 4 { t := width.Truncate(cat.Tab3MediaEmpty, av, "…"); rw.tx("  ", 2); rw.txC(pal, pal.c[1], t, term.VisibleWidth(t)) }; return rw }
	tb := state.tmp[:0]; d1, s1 := 0, 0; if item.Width > 0 && item.Height > 0 { tb = strconv.AppendInt(append(strconv.AppendInt(tb, int64(item.Width), 10), "×"...), int64(item.Height), 10); d1 = len(tb) }; if item.Bytes > 0 { if len(tb) > 0 { tb = append(tb, " · "...) }; tb = appendBytes(tb, item.Bytes); s1 = len(tb) } else { s1 = d1 }; if item.EstTokens > 0 { if len(tb) > 0 { tb = append(tb, " · "...) }; tb = append(append(strconv.AppendInt(append(tb, '~'), int64(item.EstTokens), 10), ' '), cat.UnitTokShort...) }
	tiny := b2s(tb[:d1]); if tiny == "" { tiny = b2s(tb[:s1]) }; metas := [4]string{b2s(tb), b2s(tb[:s1]), tiny, ""}; var zb [16]byte; zPct := b2s(append(strconv.AppendInt(zb[:0], int64(math.Round(state.Zoom*100)), 10), '%')); zCol := pal.c[1]; if state.Zoom > 1.001 { zCol = pal.c[0] }
	multi, zoomed, isStaged, pinCol := len(state.Items) > 1, state.Zoom > 1.001, item.Kind == "staged", pal.c[1]; if item.Pinned { pinCol = pal.c[2] }; prevF, nextF, ziF, zoF, zfF, dlF := state.mkLbl("[◀ ", cat.BtnPrev, "]"), state.mkLbl("[", cat.BtnNext, " ▶]"), state.mkLbl("[", cat.ViewerBtnZoomIn, "]"), state.mkLbl("[", cat.ViewerBtnZoomOut, "]"), state.mkLbl("[", cat.ViewerBtnFit, "]"), state.mkLbl("[🗑 ", cat.BtnDelete, " ×]")
	pinF := state.mkLbl("[📌 ", cat.ViewerBtnPin, "]"); if item.Pinned { pinF = state.mkLbl("[📌 ", cat.ViewerBtnPinned, "]") }; var bArr [12]tbBtn
	mkBtns := func(fl uint8) ([]tbBtn, int) {
		bs := bArr[:0]; add := func(id, lbl, col, uri, tip string) { bs = append(bs, tbBtn{id, lbl, col, uri, tip, term.VisibleWidth(lbl)}) }
		if multi && fl&fNav != 0 { pl, nl := prevF, nextF; if fl&fCNav != 0 { pl, nl = "[◀]", "[▶]" }; add("viewer:prev", pl, pal.c[0], "viewer://nav/prev", cat.BtnPrev); add("viewer:next", nl, pal.c[0], "viewer://nav/next", cat.BtnNext) }
		zi, zo, zf := ziF, zoF, zfF; if fl&fCZoom != 0 { zi, zo, zf = "[+]", "[-]", "[0]" }; add("viewer:zoom-in", zi, pal.c[0], "viewer://zoom/in", cat.ViewerBtnZoomIn); add("viewer:zoom-out", zo, pal.c[0], "viewer://zoom/out", cat.ViewerBtnZoomOut); if fl&fFit != 0 { add("viewer:zoom-fit", zf, pal.c[1], "viewer://zoom/fit", cat.ViewerBtnFit) }
		if zoomed && fl&fPan != 0 { add("viewer:pan-left", "[◀]", pal.c[2], "viewer://pan/left", cat.ViewerPanHelp); add("viewer:pan-up", "[▲]", pal.c[2], "viewer://pan/up", cat.ViewerPanHelp); add("viewer:pan-down", "[▼]", pal.c[2], "viewer://pan/down", cat.ViewerPanHelp); add("viewer:pan-right", "[▶]", pal.c[2], "viewer://pan/right", cat.ViewerPanHelp) }
		if isStaged && fl&fPin != 0 { lbl := pinF; if fl&fCPinDel != 0 { lbl = "[📌]" }; add("viewer:pin", lbl, pinCol, "viewer://item/pin", cat.ViewerBtnPin) }; dl := dlF; if fl&fCPinDel != 0 { dl = "[🗑 ×]" }; add("viewer:delete", dl, pal.c[4], "viewer://item/delete", cat.BtnDelete); w := 0; for i, b := range bs { if i > 0 { w++ }; w += b.w }; return bs, w
	}
	var meta, modeLbl string; var btns []tbBtn; var bw int; for _, ts := range tierSpecs { m, ml := metas[ts.meta], modes[ts.mode]; bs, w := mkBtns(ts.flags); lw := len(zPct); if m != "" { lw += term.VisibleWidth(m) + 1 }; if ml != "" { lw += term.VisibleWidth(ml) + 1 }; meta, modeLbl, btns, bw = m, ml, bs, w; if lw+1+w <= innerW { break } }
	if meta != "" { rw.txC(pal, pal.c[1], meta, term.VisibleWidth(meta)); rw.tx(" ", 1) }; if modeLbl != "" { rw.bt(pal, "viewer:mode", mCol, modeLbl, "viewer://mode/toggle", mTip, term.VisibleWidth(modeLbl)); rw.tx(" ", 1) }; rw.txC(pal, zCol, zPct, len(zPct))
	for len(btns) > 0 && rw.col+1+bw > innerW { bw -= btns[len(btns)-1].w; if len(btns) > 1 { bw-- }; btns = btns[:len(btns)-1] }; if gap := innerW - rw.col - bw; gap > 0 { rw.tx(repSp(gap), gap) }; for i, b := range btns { if i > 0 { rw.tx(" ", 1) }; rw.bt(pal, b.id, b.color, b.label, b.uri, b.tip, b.w) }; return rw
}
func buildFilmstrip(state *State, innerW int, pal vPal) rowBuf {
	rw, n := rowBuf{buf: state.rBuf[:0], rects: state.tbRects[:0]}, len(state.Items); if n == 0 { return rw }; maxNW, showD := 16, true; if innerW < 84 { maxNW, showD = 10, false }; if innerW < 56 { maxNW = 6 }; labels, ws := make([]string, n), make([]int, n)
	for i, it := range state.Items { pre, pin, d := "", "", ""; if i == state.Selected { pre = "▶ " }; if it.Pinned { pin = "📌" }; if showD && it.Width > 0 && it.Height > 0 { d = " (" + strconv.Itoa(it.Width) + "×" + strconv.Itoa(it.Height) + ")" }; labels[i] = "[" + pre + "#" + strconv.Itoa(i+1) + pin + " " + width.Truncate(it.Name, maxNW, "…") + d + "]"; ws[i] = term.VisibleWidth(labels[i]) }
	ovW := func(s, e int) (int, int) { lw, r := 0, 0; if s > 0 { lw = 2 }; if h := s + (n - 1 - e); h > 0 { r = 2 + len(strconv.Itoa(h)) }; return lw, r }; start, end := state.Selected, state.Selected; lw, rN := ovW(start, end); if innerW < 10 || innerW-lw-rN < 4 { lw, rN = 0, 0 }; if maxSW := innerW - lw - rN; ws[start] > maxSW { labels[start] = width.Truncate(labels[start], maxSW, "…"); ws[start] = term.VisibleWidth(labels[start]) }
	for used := ws[start]; start > 0 || end < n-1; { grew := false; if end+1 < n { if l, r := ovW(start, end+1); l+used+2+ws[end+1]+r <= innerW { end++; used += 2 + ws[end]; grew = true } }; if start > 0 { if l, r := ovW(start-1, end); l+used+2+ws[start-1]+r <= innerW { start--; used += 2 + ws[start]; grew = true } }; if !grew { break } }
	if start > 0 && rw.col+2+ws[start] <= innerW { rw.txC(pal, pal.c[1], "◀ ", 2) }; for i := start; i <= end; i++ { if i > start { if rw.col+2 >= innerW { break }; rw.tx("  ", 2) }; if rw.col+ws[i] > innerW { break }; ci := 1; if i == state.Selected { ci = 6 }; is := strconv.Itoa(i); rw.bt(pal, "viewer:film:"+is, pal.c[ci], labels[i], "viewer://nav/select/"+is, state.Items[i].Name, ws[i]) }; if h := start + (n - 1 - end); h > 0 { if m := " +" + strconv.Itoa(h); rw.col+len(m) <= innerW { rw.txC(pal, pal.c[1], m, len(m)) } }; return rw
}
func Dump(opts Options) (core.RenderOutput, error) { if strings.TrimSpace(opts.Protocol) == "" || strings.EqualFold(strings.TrimSpace(opts.Protocol), "auto") { opts.Protocol = "halfblock" }; w, h := opts.Width, opts.Height; if w <= 0 { w = 120 }; if h <= 0 { h = 30 }; st := NewState(opts); defer st.Close(); return RenderFrame(st, w, h, 20, 40).Output, nil }
func Run(ctx context.Context, opts Options) error {
	if opts.Dump { out, err := Dump(opts); if err != nil { return err }; w := opts.Out; if w == nil { w = os.Stdout }; _, err = fmt.Fprintln(w, out.Text); return err }
	if ctx == nil { ctx = context.Background() }; in, out := opts.In, opts.Out; if in == nil { in = os.Stdin }; if out == nil { out = os.Stdout }
	inFD, outFD := -1, -1; if f, ok := in.(*os.File); ok { inFD = int(f.Fd()) }; if f, ok := out.(*os.File); ok { outFD = int(f.Fd()) }
	st := NewState(opts); defer st.Close()
	if shouldUseNativeHDWindow(opts, outFD, st.EffectiveProtocol()) { if err := runNativeHDWindow(ctx, st, in); err == nil { return nil } }
	var wCh <-chan struct{}; ctx, cancel := context.WithCancel(ctx); defer func() { cancel(); if wCh != nil { for range wCh {} } }()
	sigCh, modalChild := term.WatchTerminationSignals(ctx), os.Getenv("AGY_HUD_MODAL_CHILD") == "1"; if !modalChild && inFD >= 0 && term.IsTerminal(inFD) { if raw, err := term.EnableRawMode(inFD); err == nil { defer func() { _ = raw.Restore() }() } }
	scr := term.NewScreen(out); scr.SetKeepAltScreen(opts.KeepAltScreen || term.KeepAltScreenFromContext(ctx)); if err := scr.Enter(true, true, true); err != nil { return err }
	gfxActive, lastKey := "", ""; defer func() { if gfxActive == "kitty" { _, _ = io.WriteString(out, media.KittyDeleteAllSeq) }; _ = scr.Cleanup() }()
	cellW, cellH := 0.0, 0.0; var probeCh <-chan probeResult
	applyProbe := func(r probeResult) bool {
		if r.CellW > 0 && r.CellH > 0 { cellW, cellH = float64(r.CellW), float64(r.CellH) }; if r.Kitty { _, _ = io.WriteString(out, kittyProbeCleanup) }; if st.ProtocolMode != "auto" { return false }
		if r.Kitty { st.nativeProtocol, st.ProtocolMode = "kitty", "kitty"; return true }; if r.Sixel { st.nativeProtocol, st.ProtocolMode = "sixel", "sixel"; return true }; return false
	}
	if probeQ := capProbeQueryForOS(runtime.GOOS, os.Getenv); probeQ != "" {
		if env := strings.ToLower(strings.TrimSpace(os.Getenv("AGY_HUD_IMAGE_PROTOCOL"))); st.ProtocolMode == "auto" && (env == "" || env == "auto") && os.Getenv("TMUX") == "" && os.Getenv("ZELLIJ") == "" && os.Getenv("ZELLIJ_SESSION_NAME") == "" && resolveGraphicsProtocol("auto") == "halfblock" && (modalChild || (outFD >= 0 && term.IsTerminal(outFD))) {
			pr := startCapProbe(ctx, in, out, probeQ); in = pr; tm := time.NewTimer(probeWait); select { case r := <-pr.res: applyProbe(r); case <-tm.C: probeCh = pr.res }; tm.Stop()
		}
	}
	redraw := func(forceFull bool) {
		pxW, pxH, ws := 24.0, 48.0, term.GetTerminalSize(outFD); if !modalChild && (ws.XPixel <= 0 || ws.YPixel <= 0) && inFD >= 0 { if iw := term.GetTerminalSize(inFD); iw.XPixel > 0 && iw.YPixel > 0 { ws.XPixel, ws.YPixel = iw.XPixel, iw.YPixel; if ws.Cols <= 0 { ws.Cols = iw.Cols }; if ws.Rows <= 0 { ws.Rows = iw.Rows } } }
		if ws.Cols > 0 && ws.Rows > 0 && ws.XPixel > 0 && ws.YPixel > 0 { pxW, pxH = float64(ws.XPixel)/float64(ws.Cols), float64(ws.YPixel)/float64(ws.Rows) } else if cellW > 0 && cellH > 0 { pxW, pxH = cellW, cellH } else if st.EffectiveProtocol() == "sixel" { pxW, pxH = 10, 20 }
		cols, rows := ws.Cols, ws.Rows; if opts.Width > 0 { cols = opts.Width }; if opts.Height > 0 { rows = opts.Height }; if cols <= 0 { cols = 100 }; if rows <= 0 { rows = 28 }; f := RenderFrame(st, cols, rows, pxW, pxH)
		proto, hasP := f.Overlay.Protocol, f.Overlay.EscapePayload != ""; persist := hasP && (proto == "kitty" || proto == "sixel")
		if persist && !forceFull && gfxActive == proto && f.Overlay.PlacementKey == lastKey { var b strings.Builder; b.Grow(rows * 32); for r := range rows { if r >= f.CanvasTopY && r <= f.CanvasBotY { continue }; b.WriteString("\x1b["); b.WriteString(strconv.Itoa(r + 1)); b.WriteString(";1H"); if r < len(f.Output.Lines) { b.WriteString(term.TruncateANSI(f.Output.Lines[r], cols)); b.WriteString(term.SeqResetSGR) }; b.WriteString("\x1b[K") }; _ = scr.WriteSyncFrame(b.String()); return }
		var b strings.Builder; if (proto == "kitty" && hasP) || gfxActive == "kitty" { b.WriteString(media.KittyDeleteAllSeq) }; gfxActive, lastKey = "", ""; b.WriteString(term.BuildSyncLinesFrame(f.Output.Lines, cols, rows))
		if hasP && isHD(proto) { fmt.Fprintf(&b, "\x1b[%d;%dH", f.Overlay.TopRow, f.Overlay.LeftCol); b.WriteString(f.Overlay.EscapePayload) }; _ = scr.WriteSyncFrame(b.String()); if persist { gfxActive, lastKey = proto, f.Overlay.PlacementKey }
	}
	redraw(true); inCh, rsCh := term.StartInputReader(ctx, in), term.WatchResize(ctx); wCh, _ = term.WatchPaths(ctx, core.StagedMediaDir(st.SessionID), core.SessionStateDir(), core.PrimaryUserConfigPath())
	for { select { case <-ctx.Done(): return nil; case <-sigCh: return nil; case <-rsCh: redraw(true); case r, ok := <-probeCh: probeCh = nil; if ok && applyProbe(r) { redraw(true) }; case _, ok := <-wCh: if !ok { wCh = nil; continue }; st.Reload(); redraw(false); case ev, ok := <-inCh: if !ok { return nil }; if st.StepEvent(ev) { if st.QuitRequested { return nil }; redraw(false) } else if st.QuitRequested { return nil } } }
}
func isClipTarget(t string) bool { t = strings.ToLower(strings.TrimSpace(t)); return t == "clipboard" || t == "clip" }
func matchTarget(items []ViewerItem, target string) int {
	q := strings.TrimSpace(target); if q == "" || len(items) == 0 { return -1 }; if isClipTarget(q) { for i, it := range items { if it.Kind == "clipboard" || strings.EqualFold(it.ID, "clipboard") { return i } } }
	for i, it := range items { if it.ID == q { return i } }; if n, err := strconv.Atoi(strings.TrimPrefix(q, "#")); err == nil && n >= 1 { for i, it := range items { if it.Index == n { return i } }; if n <= len(items) { return n - 1 } }
	for i, it := range items { if it.Name == q || filepath.Base(it.Path) == q { return i } }; for i, it := range items { if strings.EqualFold(it.Name, q) || strings.EqualFold(filepath.Base(it.Path), q) { return i } }; return -1
}
func canonPath(p string) string { if p = strings.TrimSpace(p); p == "" { return "" }; c := filepath.Clean(p); if e, err := filepath.EvalSymlinks(c); err == nil && e != "" { return filepath.Clean(e) }; return c }
func defPos(v, def float64) float64 { if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) { return def }; return v }
func appendBytes(b []byte, n int64) []byte { n = max(int64(0), n); if n >= 1<<20 { return append(strconv.AppendFloat(b, float64(n)/(1<<20), 'f', 1, 64), " MB"...) }; if n >= 1<<10 { return append(strconv.AppendFloat(b, float64(n)/(1<<10), 'f', 0, 64), " KB"...) }; return append(strconv.AppendInt(b, n, 10), " B"...) }
func fmtBytes(n int64) string { var b [24]byte; return string(appendBytes(b[:0], n)) }
