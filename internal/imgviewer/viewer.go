package imgviewer

import (
	"context"; "fmt"; "io"; "math"; "os"; "path/filepath"; "strconv"; "strings"
	"github.com/redpeak5421/antigravity-hud/internal/actions"; "github.com/redpeak5421/antigravity-hud/internal/config"; "github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/i18n"
	"github.com/redpeak5421/antigravity-hud/internal/media"; "github.com/redpeak5421/antigravity-hud/internal/telemetry"; "github.com/redpeak5421/antigravity-hud/internal/term"; "github.com/redpeak5421/antigravity-hud/internal/width"
)

const ( panStep, maxPlacementCache = 0.25, 64; fCNav, fCZoom, fCPinDel, fPan, fFit, fNav, fPin uint8 = 1, 2, 4, 8, 16, 32, 64 )

var (
	zoomSteps = []float64{1.0, 1.5, 2.0, 3.0, 4.0}; protoMap = map[string]string{"kitty": "kitty", "iterm2": "iterm2", "iterm": "iterm2", "osc1337": "iterm2", "halfblock": "halfblock", "unicode": "halfblock", "truecolor": "halfblock", "ansi": "halfblock", "block": "halfblock"}
	keyURI    = map[term.KeyCode]string{term.KeyEsc: "viewer://close", term.KeyCtrlC: "viewer://close", term.KeyEnter: "viewer://close", term.KeyDelete: "viewer://item/delete", term.KeyBackspace: "viewer://item/delete", term.KeyTab: "viewer://nav/next", term.KeyShiftTab: "viewer://nav/prev"}
	runeURI   = map[rune]string{'q': "viewer://close", '+': "viewer://zoom/in", '=': "viewer://zoom/in", '-': "viewer://zoom/out", '_': "viewer://zoom/out", '0': "viewer://zoom/fit", 'f': "viewer://zoom/fit", 'm': "viewer://mode/toggle", 'p': "viewer://item/pin", 'x': "viewer://item/delete", '[': "viewer://nav/prev", ']': "viewer://nav/next", 'n': "viewer://nav/next"}
	keyVec    = map[term.KeyCode][3]float64{term.KeyLeft: {-panStep, 0, -1}, term.KeyRight: {panStep, 0, 1}, term.KeyUp: {0, -panStep, -1}, term.KeyDown: {0, panStep, 1}}
	runeVec   = map[rune][3]float64{'h': {-panStep, 0, -1}, 'l': {panStep, 0, 1}, 'k': {0, -panStep, -1}, 'j': {0, panStep, 1}, 'w': {0, -panStep, 0}, 's': {0, panStep, 0}, 'a': {-panStep, 0, 0}}
	palettes  = map[string][7]string{
		"grok-neon": {"\x1b[38;2;0;245;212m", "\x1b[38;2;148;163;184m", "\x1b[38;2;52;211;153m", "\x1b[38;2;251;191;36m", "\x1b[38;2;244;63;94m", "\x1b[38;2;0;180;216m", "\x1b[1;38;2;0;245;212m"}, "catppuccin": {"\x1b[38;2;203;166;247m", "\x1b[38;2;166;173;200m", "\x1b[38;2;166;227;161m", "\x1b[38;2;249;226;175m", "\x1b[38;2;243;139;168m", "\x1b[38;2;137;180;250m", "\x1b[1;38;2;203;166;247m"},
		"tokyo-night": {"\x1b[38;2;122;162;247m", "\x1b[38;2;169;177;214m", "\x1b[38;2;158;206;106m", "\x1b[38;2;224;175;104m", "\x1b[38;2;247;118;142m", "\x1b[38;2;86;95;137m", "\x1b[1;38;2;125;207;255m"}, "nord": {"\x1b[38;2;136;192;208m", "\x1b[38;2;165;177;194m", "\x1b[38;2;163;190;140m", "\x1b[38;2;235;203;139m", "\x1b[38;2;191;97;106m", "\x1b[38;2;129;161;193m", "\x1b[1;38;2;136;192;208m"},
		"gruvbox": {"\x1b[38;2;250;189;47m", "\x1b[38;2;189;174;147m", "\x1b[38;2;184;187;38m", "\x1b[38;2;254;128;25m", "\x1b[38;2;251;73;52m", "\x1b[38;2;146;131;116m", "\x1b[1;38;2;250;189;47m"}, "light": {"\x1b[38;2;2;132;199m", "\x1b[38;2;100;116;139m", "\x1b[38;2;5;150;105m", "\x1b[38;2;217;119;6m", "\x1b[38;2;225;29;72m", "\x1b[38;2;100;116;139m", "\x1b[1;38;2;2;132;199m"},
		"zen-mono": {"\x1b[1m", "\x1b[2m", "\x1b[37m", "\x1b[1m", "\x1b[1;31m", "\x1b[2m", "\x1b[1m"}, "antigravity": {"\x1b[38;2;56;189;248m", "\x1b[38;2;148;163;184m", "\x1b[38;2;52;211;153m", "\x1b[38;2;251;191;36m", "\x1b[38;2;244;63;94m", "\x1b[38;2;100;116;139m", "\x1b[1;38;2;56;189;248m"},
	}
	tierSpecs = [13]struct{ meta, mode, flags uint8 }{{0, 0, fPan | fFit | fNav | fPin}, {0, 0, fFit | fNav | fPin}, {1, 0, fFit | fNav | fPin}, {0, 0, fCNav | fFit | fNav | fPin}, {1, 0, fCNav | fCZoom | fPan | fFit | fNav | fPin}, {1, 0, fCNav | fCZoom | fFit | fNav | fPin}, {0, 0, fCNav | fCZoom | fCPinDel | fPan | fFit | fNav | fPin}, {0, 0, fCNav | fCZoom | fCPinDel | fFit | fNav | fPin}, {1, 1, fCNav | fCZoom | fCPinDel | fPan | fFit | fNav | fPin}, {1, 1, fCNav | fCZoom | fCPinDel | fFit | fNav | fPin}, {2, 1, fCNav | fCZoom | fCPinDel | fFit | fNav | fPin}, {2, 2, fCNav | fCZoom | fCPinDel | fNav | fPin}, {3, 2, fCNav | fCZoom | fCPinDel}}
)

type (
	Options           struct { SessionID, InitialTargetID, Protocol string; Dump bool; Width, Height int; ActionDeps actions.ActionDeps; In io.Reader; Out io.Writer }
	ViewerItem        struct { Kind, ID string; Index int; Name, Path, Mime, Source string; Width, Height int; Bytes int64; EstTokens int; Pinned bool }
	GraphicsOverlay   struct { Protocol string; TopRow, LeftCol int; PlacementKey, EscapePayload string }
	FrameResult       struct { Output core.RenderOutput; Overlay GraphicsOverlay; WindowRect core.Rect; CanvasTopY, CanvasBotY int }
	placementCacheKey struct { path string; mtimeUnixNano, size int64; protocol string; canvasCols, canvasRows, cellPxW10, cellPxH10, zoom100, panX100, panY100 int }
	State             struct { Opts Options; SessionID string; Config core.Config; UI core.SessionUIState; Items []ViewerItem; Selected int; Zoom, PanX, PanY float64; ProtocolMode, HoveredID, StatusMsg string; LastOutput core.RenderOutput; LastWinRect core.Rect; QuitRequested bool; nativeProtocol string; cache map[placementCacheKey]*media.HiResPlacement; clipTempPath string; initialized bool; hbKey string; hbFramed []string }
	vPal              struct { noColor bool; c [7]string; reset string }; rowBuf struct { col int; buf strings.Builder; rects []core.Rect }; tbBtn struct { id, label, color, uri, tip string }
)

func (p vPal) w(i int, s string) string             { if p.noColor || p.c[i] == "" || s == "" { return s }; return p.c[i] + s + p.reset }
func (p vPal) ws(col, s string) string              { if p.noColor || col == "" || s == "" { return s }; return col + s + p.reset }
func (r *rowBuf) tx(s string, w int)                { r.buf.WriteString(s); r.col += w }
func (r *rowBuf) bt(id, st, u, t string, w int)     { if u != "" && w > 0 { r.rects = append(r.rects, core.Rect{X: r.col, W: w, H: 1, ID: id, ActionURI: u, Tooltip: t}) }; r.buf.WriteString(st); r.col += w }
func resolvePal(th string) vPal                     { if strings.TrimSpace(os.Getenv("NO_COLOR")) != "" || strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") { return vPal{noColor: true} }; c, ok := palettes[strings.ToLower(strings.TrimSpace(th))]; if !ok { c = palettes["antigravity"] }; return vPal{c: c, reset: term.SeqResetSGR} }
func NewState(opts Options) *State                  { sid := actions.ResolveSessionID(""); if ex := strings.TrimSpace(opts.SessionID); ex != "" { sid = core.SanitizeID(ex) }; pm := protoMap[strings.ToLower(strings.TrimSpace(opts.Protocol))]; if pm == "" { pm = "auto" }; np := ""; if pm == "kitty" || pm == "iterm2" { np = pm }; st := &State{Opts: opts, SessionID: sid, Zoom: 1, ProtocolMode: pm, nativeProtocol: np, cache: map[placementCacheKey]*media.HiResPlacement{}}; st.Reload(); return st }
func (s *State) Close()                             { s.removeClipTemp() }
func (s *State) EffectiveProtocol() string          { if s == nil { return media.ResolvePreviewMode("auto") }; return media.ResolvePreviewMode(s.ProtocolMode) }
func (s *State) removeClipTemp()                    { if s == nil || s.clipTempPath == "" { return }; old := s.clipTempPath; _ = os.Remove(old); s.clipTempPath = ""; for k := range s.cache { if k.path == old { delete(s.cache, k) } } }
func (s *State) HitTest(x, y int) (core.Rect, bool) { if s != nil { for i := len(s.LastOutput.Rects) - 1; i >= 0; i-- { if r := s.LastOutput.Rects[i]; r.ActionURI != "" && r.Contains(x, y) { return r, true } } }; return core.Rect{}, false }
func (s *State) Reload() {
	if s == nil { return }; prevID, projDir := "", ""; if s.initialized && s.Selected >= 0 && s.Selected < len(s.Items) { prevID = s.Items[s.Selected].ID }
	var snap core.HudSnapshot; hasSnap := core.ReadJSONSafe(core.SnapshotCachePath(s.SessionID), &snap) == nil
	if hasSnap { if snap.Status != nil { projDir = strings.TrimSpace(snap.Status.EffectiveProjectDir()) }; if projDir == "" { projDir = strings.TrimSpace(snap.Git.RepoRoot) } }
	cfg := config.Load(projDir); var ui core.SessionUIState; if core.ReadJSONSafe(core.SessionStatePath(s.SessionID), &ui) != nil && hasSnap { ui = snap.UI }
	if th := strings.TrimSpace(ui.ActiveTheme); th != "" { cfg.Theme = th }; cfg.Language = telemetry.ResolveEffectiveLanguage(cfg.Language, ui); s.Config, s.UI = cfg, ui
	staged, _ := media.ListStaged(s.SessionID); items, seen := make([]ViewerItem, 0, len(staged)+1), map[string]struct{}{}
	for i, it := range staged {
		idx, name, id := it.Index, strings.TrimSpace(it.Name), strings.TrimSpace(it.ID); if idx <= 0 { idx = i + 1 }; if name == "" && it.Path != "" { name = filepath.Base(it.Path) }; if id == "" { id = strconv.Itoa(idx) }; w, h, tok, sz := it.Width, it.Height, it.EstTokens, it.Bytes
		if it.Path != "" && (w <= 0 || h <= 0 || sz <= 0) { if info, e := os.Stat(it.Path); e == nil && sz <= 0 { sz = info.Size() }; if w <= 0 || h <= 0 { if hdr, e := media.InspectImageFile(it.Path); e == nil { w, h = hdr.Width, hdr.Height; if tok <= 0 { tok = hdr.EstTokens } } } }
		if norm := canonPath(it.Path); norm != "" { seen[norm] = struct{}{} }; items = append(items, ViewerItem{"staged", id, idx, name, it.Path, it.Mime, it.Source, w, h, sz, tok, it.Pinned})
	}
	s.removeClipTemp(); if isClipTarget(s.Opts.InitialTargetID) { if ci, ok := s.loadClipItem(seen); ok { ci.Index = len(items) + 1; items = append(items, ci) } }
	s.Items = items; if !s.initialized { s.initialized, s.Selected = true, max(0, matchTarget(s.Items, s.Opts.InitialTargetID)); return }
	if len(s.Items) == 0 { s.Selected = 0; return }; if prevID != "" { if idx := matchTarget(s.Items, prevID); idx >= 0 { s.Selected = idx; return } }; s.Selected = min(len(s.Items)-1, max(0, s.Selected))
}
func (s *State) loadClipItem(seen map[string]struct{}) (ViewerItem, bool) {
	var clip *core.ClipboardMedia; if strings.TrimSpace(os.Getenv("AGY_HUD_MOCK_CLIPBOARD")) == "" { var c core.ClipboardMedia; if core.ReadJSONSafe(core.ClipboardCachePath(), &c) == nil && c.HasImage && c.Path != "" { if _, e := os.Stat(c.Path); e == nil { clip = &c } } }
	if clip == nil { if p, e := media.ProbeClipboard(false); e == nil && p != nil && p.HasImage { clip = p } }; if clip == nil || !clip.HasImage { return ViewerItem{}, false }
	p, w, h, tok, sz, mime, name := strings.TrimSpace(clip.Path), clip.Width, clip.Height, clip.EstTokens, clip.Bytes, clip.Mime, strings.TrimSpace(clip.Name); if p != "" { if _, e := os.Stat(p); e != nil { p = "" } }
	if p == "" {
		if s.clipTempPath != "" { if _, e := os.Stat(s.clipTempPath); e == nil { p = s.clipTempPath } }
		if p == "" {
			raw, rn, rm, err := media.ReadClipboardImageWithMeta(); if err != nil || len(raw) == 0 { return ViewerItem{}, false }
			if rn != "" && name == "" { name = rn }; if rm != "" && mime == "" { mime = rm }; if hdr, e := media.InspectImageBytes(raw); e == nil { if w <= 0 || h <= 0 { w, h = hdr.Width, hdr.Height }; if tok <= 0 { tok = hdr.EstTokens }; if mime == "" { mime = hdr.Mime } }
			sz = int64(len(raw)); ext := ".png"; if mime == "image/jpeg" { ext = ".jpg" } else if mime == "image/gif" { ext = ".gif" }; tf, e := os.CreateTemp("", "agy-hud-clip-*"+ext); if e != nil { return ViewerItem{}, false }; if _, we := tf.Write(raw); we != nil || tf.Close() != nil { _ = os.Remove(tf.Name()); return ViewerItem{}, false }; s.clipTempPath, p = tf.Name(), tf.Name()
		}
	}
	if norm := canonPath(p); norm != "" { if _, dup := seen[norm]; dup { if p == s.clipTempPath { s.removeClipTemp() }; return ViewerItem{}, false }; seen[norm] = struct{}{} }
	if name == "" { name = filepath.Base(p) }; if name == "" || name == "." { name = "clipboard.png" }; if (w <= 0 || h <= 0) && p != "" { if hdr, e := media.InspectImageFile(p); e == nil { w, h = hdr.Width, hdr.Height; if tok <= 0 { tok = hdr.EstTokens }; if mime == "" { mime = hdr.Mime } } }; if sz <= 0 && p != "" { if info, e := os.Stat(p); e == nil { sz = info.Size() } }
	return ViewerItem{Kind: "clipboard", ID: "clipboard", Name: name, Path: p, Mime: mime, Source: "clipboard", Width: w, Height: h, Bytes: sz, EstTokens: tok}, true
}
func (s *State) StepEvent(ev term.InputEvent) bool {
	if s == nil { return false }
	if ev.Kind == term.EventMouse {
		switch m := ev.Mouse; m.Action {
		case term.MouseActionMotion, term.MouseActionDrag: nh := ""; if r, ok := s.HitTest(m.X, m.Y); ok { nh = r.ID }; if nh != s.HoveredID { s.HoveredID = nh; return true }
		case term.MouseActionWheelUp: if m.Shift && s.Zoom > 1.001 { return s.panBy(-panStep, 0) }; return s.panOrNav(0, -panStep, -1)
		case term.MouseActionWheelDown: if m.Shift && s.Zoom > 1.001 { return s.panBy(panStep, 0) }; return s.panOrNav(0, panStep, 1)
		case term.MouseActionWheelLeft: return s.panOrNav(-panStep, 0, -1)
		case term.MouseActionWheelRight: return s.panOrNav(panStep, 0, 1)
		case term.MouseActionPress: if m.Button == term.MouseButtonLeft { if r, ok := s.HitTest(m.X, m.Y); ok && r.ActionURI != "" { return s.dispatchURI(r.ActionURI) }; if s.LastWinRect.W > 0 && s.LastWinRect.H > 0 && !s.LastWinRect.Contains(m.X, m.Y) { s.QuitRequested = true; return true } }
		}
		return false
	}
	if ev.Kind != term.EventKey { return false }
	k := ev.Key; if u := keyURI[k.Code]; u != "" { return s.dispatchURI(u) }; if v, ok := keyVec[k.Code]; ok { return s.panOrNav(v[0], v[1], int(v[2])) }
	if k.Code != term.KeyRune || k.Ctrl || k.Alt { return false }
	r := k.Rune; if r >= 'A' && r <= 'Z' { r += 32 }; if u := runeURI[r]; u != "" { return s.dispatchURI(u) }
	if v, ok := runeVec[r]; ok { if v[2] == 0 { return s.Zoom > 1.001 && s.panBy(v[0], v[1]) }; return s.panOrNav(v[0], v[1], int(v[2])) }
	if r == 'd' { if s.Zoom > 1.001 { return s.panBy(panStep, 0) }; return s.deleteSelected() }; if r >= '1' && r <= '9' { return s.selectItem(int(r - '1')) }; return false
}
func (s *State) dispatchURI(u string) bool {
	if strings.HasPrefix(u, "viewer://nav/select/") { if idx, e := strconv.Atoi(strings.TrimPrefix(u, "viewer://nav/select/")); e == nil { return s.selectItem(idx) }; return false }
	if fn := map[string]func() bool{
		"viewer://close": func() bool { s.QuitRequested = true; return true }, "viewer://mode/toggle": s.toggleMode, "viewer://nav/prev": func() bool { return s.stepItem(-1) }, "viewer://nav/next": func() bool { return s.stepItem(1) },
		"viewer://zoom/in": func() bool { return s.stepZoom(1) }, "viewer://zoom/out": func() bool { return s.stepZoom(-1) }, "viewer://zoom/fit": s.zoomFit, "viewer://item/pin": s.togglePin, "viewer://item/delete": s.deleteSelected,
		"viewer://pan/left": func() bool { return s.panBy(-panStep, 0) }, "viewer://pan/right": func() bool { return s.panBy(panStep, 0) }, "viewer://pan/up": func() bool { return s.panBy(0, -panStep) }, "viewer://pan/down": func() bool { return s.panBy(0, panStep) },
	}[u]; fn != nil { return fn() }; return false
}
func (s *State) panOrNav(dx, dy float64, step int) bool { if s.Zoom > 1.001 { return s.panBy(dx, dy) }; return s.stepItem(step) }
func (s *State) stepItem(d int) bool                    { if len(s.Items) <= 1 { return false }; s.Selected, s.Zoom, s.PanX, s.PanY, s.StatusMsg = (s.Selected+d+len(s.Items))%len(s.Items), 1, 0, 0, ""; return true }
func (s *State) selectItem(i int) bool                  { if i < 0 || i >= len(s.Items) || i == s.Selected { return false }; s.Selected, s.Zoom, s.PanX, s.PanY, s.StatusMsg = i, 1, 0, 0, ""; return true }
func (s *State) stepZoom(dir int) bool {
	if len(s.Items) == 0 { return false }
	if dir > 0 { for _, z := range zoomSteps { if z > s.Zoom+0.01 { s.Zoom, s.StatusMsg = z, fmt.Sprintf("%d%%", int(math.Round(z*100))); return true } }; return false }
	for i := len(zoomSteps) - 1; i >= 0; i-- { if z := zoomSteps[i]; z < s.Zoom-0.01 { s.Zoom = z; if z <= 1.001 { s.Zoom, s.PanX, s.PanY = 1, 0, 0 }; s.StatusMsg = fmt.Sprintf("%d%%", int(math.Round(s.Zoom*100))); return true } }; return false
}
func (s *State) zoomFit() bool { if len(s.Items) == 0 { return false }; ch := math.Abs(s.Zoom-1) > 0.001 || math.Abs(s.PanX) > 0.001 || math.Abs(s.PanY) > 0.001; s.Zoom, s.PanX, s.PanY = 1, 0, 0; if ch { s.StatusMsg = i18n.Lookup(s.Config.Language).ViewerBtnFit }; return ch }
func (s *State) panBy(dx, dy float64) bool { if len(s.Items) == 0 || s.Zoom <= 1.001 { return false }; nx, ny := min(1.0, max(-1.0, s.PanX+dx)), min(1.0, max(-1.0, s.PanY+dy)); if math.Abs(nx-s.PanX) < 0.001 && math.Abs(ny-s.PanY) < 0.001 { return false }; s.PanX, s.PanY = nx, ny; return true }
func (s *State) toggleMode() bool { cat, cur := i18n.Lookup(s.Config.Language), s.EffectiveProtocol(); if cur == "kitty" || cur == "iterm2" { s.nativeProtocol, s.ProtocolMode, s.StatusMsg = cur, "halfblock", cat.ViewerModeBlock; return true }; if a := media.ResolvePreviewMode("auto"); a == "kitty" || a == "iterm2" { s.ProtocolMode, s.StatusMsg = a, cat.ViewerModeHD; return true }; if s.nativeProtocol == "kitty" || s.nativeProtocol == "iterm2" { s.ProtocolMode, s.StatusMsg = s.nativeProtocol, cat.ViewerModeHD; return true }; s.ProtocolMode, s.StatusMsg = "halfblock", cat.ViewerModeBlock; return true }
func (s *State) togglePin() bool { if len(s.Items) == 0 || s.Selected < 0 || s.Selected >= len(s.Items) || s.Items[s.Selected].Kind != "staged" { return false }; it := s.Items[s.Selected]; u, err := media.TogglePin(s.SessionID, it.ID); if err != nil || u == nil { return false }; s.Items[s.Selected].Pinned = u.Pinned; s.syncSnap(); cat := i18n.Lookup(s.Config.Language); if u.Pinned { s.StatusMsg = cat.ViewerBtnPinned + " · " + it.Name } else { s.StatusMsg = cat.ViewerBtnPin + " · " + it.Name }; return true }
func (s *State) deleteSelected() bool {
	if len(s.Items) == 0 || s.Selected < 0 || s.Selected >= len(s.Items) { return false }; pi, it, cat := s.Selected, s.Items[s.Selected], i18n.Lookup(s.Config.Language)
	if it.Kind == "clipboard" { var err error; if s.Opts.ActionDeps.ClearClipboard != nil { err = s.Opts.ActionDeps.ClearClipboard() } else { err = media.ClearClipboardImage() }; if err != nil { s.StatusMsg = err.Error(); return true }; s.removeClipTemp(); s.Items = append(s.Items[:pi], s.Items[pi+1:]...) } else { var err error; custom := s.Opts.ActionDeps.RemoveStaged != nil; if custom { err = s.Opts.ActionDeps.RemoveStaged(s.SessionID, it.ID) } else { err = media.RemoveStaged(s.SessionID, it.ID) }; if err != nil { s.StatusMsg = err.Error(); return true }; s.syncSnap(); clear(s.cache); s.hbKey = ""; s.Reload(); if custom { if idx := matchTarget(s.Items, it.ID); idx >= 0 { s.Items = append(s.Items[:idx], s.Items[idx+1:]...) } } }
	s.Zoom, s.PanX, s.PanY = 1, 0, 0; if len(s.Items) == 0 { s.QuitRequested = true; return true }; s.Selected, s.StatusMsg = min(pi, len(s.Items)-1), cat.BtnDelete+" · "+it.Name; return true
}
func (s *State) syncSnap() { sp := core.SnapshotCachePath(s.SessionID); var snap core.HudSnapshot; if core.ReadJSONSafe(sp, &snap) == nil { if f, e := media.ListStaged(s.SessionID); e == nil { snap.StagedMedia = f; _ = core.WriteJSONCompactAtomic(sp, &snap) } } }
func (s *State) getPlacement(it ViewerItem, cw, ch int, pxW, pxH float64) (*media.HiResPlacement, placementCacheKey, error) {
	if it.Path == "" { return nil, placementCacheKey{}, fmt.Errorf("imgviewer: empty image path") }
	info, err := os.Stat(it.Path); if err != nil { return nil, placementCacheKey{}, err }; pxW, pxH, proto := defPos(pxW, 20), defPos(pxH, 40), s.EffectiveProtocol()
	k := placementCacheKey{it.Path, info.ModTime().UnixNano(), info.Size(), proto, cw, ch, int(math.Round(pxW * 10)), int(math.Round(pxH * 10)), int(math.Round(s.Zoom * 100)), int(math.Round(s.PanX * 100)), int(math.Round(s.PanY * 100))}
	if s.cache == nil { s.cache = map[placementCacheKey]*media.HiResPlacement{} }; if c := s.cache[k]; c != nil { return c, k, nil }
	p, err := media.BuildHiResPlacement(media.HiResPlacementSpec{Path: it.Path, Protocol: proto, CanvasCols: cw, CanvasRows: ch, CellPxW: pxW, CellPxH: pxH, Zoom: s.Zoom, PanX: s.PanX, PanY: s.PanY})
	if err != nil { return nil, k, err }; if len(s.cache) >= maxPlacementCache { clear(s.cache) }; s.cache[k] = p; return p, k, nil
}
func RenderFrame(state *State, cols, rows int, cellPxW, cellPxH float64) FrameResult {
	if state == nil { state = NewState(Options{}) }; if cols <= 0 { cols = 100 }; if rows <= 0 { rows = 28 }; cols, rows = max(20, cols), max(7, rows); cellPxW, cellPxH = defPos(cellPxW, 20), defPos(cellPxH, 40)
	cat, pal := i18n.Lookup(state.Config.Language), resolvePal(state.Config.Theme)
	mx, my := 0, 0; if cols >= 88 && rows >= 22 { mx, my = 2, 1 }; winW, winH := cols-mx*2, rows-my*2; innerW := max(2, winW-4); winRect := core.Rect{X: mx, Y: my, W: winW, H: winH, ID: "viewer:window"}
	sp, ds := strings.Repeat(" ", max(innerW, mx)), strings.Repeat("─", winW); lm, bl, br := sp[:mx], pal.w(5, "│ "), pal.w(5, " │")
	frameRow := func(s string, vw int) string { if vw > innerW { s, vw = term.TruncateANSI(s, innerW), innerW }; return lm + bl + s + sp[:innerW-vw] + br }
	hasFilm := len(state.Items) > 1 && winH >= 7; chrome := 4; if hasFilm { chrome = 5 }; cRows, cX, cY := max(2, winH-chrome), mx+2, my+3; cEndY := cY + cRows - 1
	var cur *ViewerItem; if len(state.Items) > 0 { state.Selected = min(len(state.Items)-1, max(0, state.Selected)); cur = &state.Items[state.Selected] }
	lines, rects := make([]string, 0, rows), make([]core.Rect, 0, 16)
	addRects := func(src []core.Rect, ox, oy, mw int) { for _, r := range src { if r.ActionURI == "" || r.X >= mw { continue }; if r.X+r.W > mw { r.W = mw - r.X }; if r.W > 0 { r.X += ox; r.Y = oy; rects = append(rects, r) } } }
	for i := 0; i < my; i++ { lines = append(lines, "") }
	cl := "[✕ " + cat.BtnClose + " Esc]"; if winW < 56 || term.VisibleWidth(cl) > winW/2 { cl = "[✕ Esc]" }; if winW < 30 { cl = "[✕]" }
	clW := term.VisibleWidth(cl); var top rowBuf; top.tx(pal.w(5, "╭─ "), 3)
	if maxTW := winW - clW - 9; maxTW > 0 {
		base, cnt := "🖼 "+cat.ViewerTitle, ""; if len(state.Items) > 0 { cnt = fmt.Sprintf(" [%d/%d]", state.Selected+1, len(state.Items)) }
		hp := base + cnt; hw := term.VisibleWidth(hp); if cur == nil || hw >= maxTW-4 || maxTW-hw-3 < 4 { t := width.Truncate(hp, maxTW, "…"); top.tx(pal.w(6, t), term.VisibleWidth(t)) } else { ns := width.Truncate(cur.Name, maxTW-hw-3, "…"); top.tx(pal.w(6, base)+pal.w(0, cnt)+pal.w(1, " · ")+pal.w(0, ns), hw+3+term.VisibleWidth(ns)) }; top.tx(" ", 1)
	}
	if d := max(0, winW-top.col-(1+clW+3)); d > 0 { top.tx(pal.w(5, ds[:d*3]), d) }; if top.col+1+clW+3 <= winW { top.tx(" ", 1) }; top.bt("viewer:close", pal.w(4, cl), "viewer://close", cat.BtnClose, clW)
	if rem := winW - top.col; rem >= 3 { top.tx(pal.w(5, " "+ds[:(rem-2)*3]+"╮"), rem) } else if rem == 2 { top.tx(pal.w(5, "─╮"), 2) } else if rem == 1 { top.tx(pal.w(5, "╮"), 1) }
	lines = append(lines, lm+term.TruncateANSI(top.buf.String(), winW)); addRects(top.rects, mx, my, winW)
	tb := buildToolbar(state, cur, innerW, sp, pal, cat); lines = append(lines, frameRow(tb.buf.String(), tb.col), lm+pal.w(5, "├"+ds[:max(0, winW-2)*3]+"┤")); addRects(tb.rects, cX, len(lines)-2, innerW)
	blankLine := lm + bl + sp[:innerW] + br; var overlay GraphicsOverlay
	centerMsgs := func(msgs []string) { tp := max(0, (cRows-len(msgs))/2); for r := 0; r < cRows; r++ { if idx := r - tp; idx >= 0 && idx < len(msgs) { m := term.TruncateANSI(msgs[idx], innerW); mw := term.VisibleWidth(m); pl := max(0, (innerW-mw)/2); lines = append(lines, frameRow(sp[:pl]+m, pl+mw)) } else { lines = append(lines, blankLine) } } }
	if cur == nil { centerMsgs([]string{pal.w(1, width.Truncate(cat.Tab3MediaEmpty, innerW, "…"))}) } else if pl, key, err := state.getPlacement(*cur, innerW, cRows, cellPxW, cellPxH); err != nil || pl == nil {
		fb := []string{pal.w(3, "⚠ "+width.Truncate(cat.LightboxDecodeError, max(4, innerW-2), "…")), pal.w(1, width.Truncate(cat.MediaMetaFile+": "+cur.Name, innerW, "…"))}
		if cur.Width > 0 && cur.Height > 0 { m := fmt.Sprintf("%d×%d", cur.Width, cur.Height); if cur.Bytes > 0 { m += " · " + fmtBytes(cur.Bytes) }; fb = append(fb, pal.w(1, width.Truncate(m, innerW, "…"))) }; centerMsgs(fb)
	} else if pl.Protocol == "halfblock" {
		fk := fmt.Sprintf("%s|%d|%d|%dx%d|%d|%d,%d|%d|%s", key.path, key.mtimeUnixNano, key.size, cols, rows, key.zoom100, key.panX100, key.panY100, cRows, bl)
		if state.hbKey != fk || len(state.hbFramed) != cRows {
			hb := pl.HalfBlockRows; if len(hb) > cRows { hb = hb[:cRows] }; tp := max(0, min(pl.OffsetRow, cRows-len(hb))); fr := make([]string, cRows)
			for r := 0; r < cRows; r++ { if i := r - tp; i >= 0 && i < len(hb) { rs, rw := hb[i], pl.CellW; if rw <= 0 || rw > innerW { rs = term.TruncateANSI(rs, innerW); rw = term.VisibleWidth(rs) }; padL := max(0, (innerW-rw)/2); fr[r] = lm + bl + sp[:padL] + rs + term.SeqResetSGR + sp[:max(0, innerW-padL-rw)] + br } else { fr[r] = blankLine } }
			state.hbKey, state.hbFramed = fk, fr
		}
		lines = append(lines, state.hbFramed...); overlay = GraphicsOverlay{Protocol: "halfblock"}
	} else {
		for r := 0; r < cRows; r++ { lines = append(lines, blankLine) }; tr, lc := cY+pl.OffsetRow+1, cX+pl.OffsetCol+1
		overlay = GraphicsOverlay{pl.Protocol, tr, lc, fmt.Sprintf("%s|%d|%d|%s|%dx%d|%dx%d|%d:%d|%d|%d,%d|@%d,%d|%s", key.path, key.mtimeUnixNano, key.size, key.protocol, cols, rows, key.canvasCols, key.canvasRows, key.cellPxW10, key.cellPxH10, key.zoom100, key.panX100, key.panY100, tr, lc, strings.ToLower(strings.TrimSpace(state.Config.Theme))), pl.EscapePayload}
	}
	if hasFilm { fm := buildFilmstrip(state, innerW, pal); lines = append(lines, frameRow(fm.buf.String(), fm.col)); addRects(fm.rects, cX, len(lines)-1, innerW) }
	help := cat.ViewerFooterHelp; if state.Zoom > 1.001 { help = cat.ViewerPanHelp }
	if maxFW := winW - 6; maxFW <= 0 { lines = append(lines, lm+pal.w(5, "╰"+ds[:max(0, winW-2)*3]+"╯")) } else {
		var fs string; var fw int
		if st := strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(state.StatusMsg)); st != "" { sp0 := "✓ " + st; sw := term.VisibleWidth(sp0); if sw+3 < maxFW { rh := width.Truncate(help, maxFW-sw-3, "…"); fs, fw = pal.w(2, sp0)+pal.w(1, " · "+rh), sw+3+term.VisibleWidth(rh) } else { t := width.Truncate(sp0, maxFW, "…"); fs, fw = pal.w(2, t), term.VisibleWidth(t) } } else { t := width.Truncate(help, maxFW, "…"); fs, fw = pal.w(1, t), term.VisibleWidth(t) }
		lines = append(lines, lm+pal.w(5, "╰─ ")+fs+pal.w(5, " "+ds[:max(1, winW-5-fw)*3]+"╯"))
	}
	for len(lines) < rows { lines = append(lines, "") }
	if state.HoveredID != "" { for _, r := range rects { if r.ID == state.HoveredID && r.ActionURI != "" { for dy := 0; dy < max(1, r.H); dy++ { if ry := r.Y + dy; ry >= 0 && ry < len(lines) { lines[ry] = term.UnderlineCellSpan(lines[ry], r.X, r.W) } } } } }
	out := core.RenderOutput{Lines: lines, Text: strings.Join(lines, "\n"), Rects: rects, Width: cols}; state.LastOutput, state.LastWinRect = out, winRect; return FrameResult{out, overlay, winRect, cY, cEndY}
}
func buildToolbar(state *State, item *ViewerItem, innerW int, sp string, pal vPal, cat i18n.Catalog) *rowBuf {
	rw, proto := &rowBuf{}, state.EffectiveProtocol(); modes, mCol := [3]string{"[▀ " + cat.ViewerModeBlock + "]", "[▀ 24b]", "[▀]"}, pal.c[3]; if proto == "kitty" || proto == "iterm2" { modes, mCol = [3]string{"[✦ " + cat.ViewerModeHD + "]", "[✦ HD]", "[✦]"}, pal.c[2] }
	if item == nil { mb := modes[0]; if term.VisibleWidth(mb)+6 > innerW { mb = modes[1] }; rw.bt("viewer:mode", pal.ws(mCol, mb), "viewer://mode/toggle", cat.ViewerModeHD, term.VisibleWidth(mb)); if av := innerW - rw.col - 2; av > 4 { t := width.Truncate(cat.Tab3MediaEmpty, av, "…"); rw.tx("  "+pal.w(1, t), 2+term.VisibleWidth(t)) }; return rw }
	dims, sz, tok := "", "", ""; if item.Width > 0 && item.Height > 0 { dims = fmt.Sprintf("%d×%d", item.Width, item.Height) }; if item.Bytes > 0 { sz = fmtBytes(item.Bytes) }; if item.EstTokens > 0 { tok = fmt.Sprintf("~%d %s", item.EstTokens, cat.UnitTokShort) }
	tiny := dims; if tiny == "" { tiny = sz }; metas := [4]string{joinNonEmpty(" · ", dims, sz, tok), joinNonEmpty(" · ", dims, sz), tiny, ""}
	zPct, zCol := fmt.Sprintf("%d%%", int(math.Round(state.Zoom*100))), pal.c[1]; if state.Zoom > 1.001 { zCol = pal.c[0] }
	multi, zoomed, isStaged, pinFull, pinCol := len(state.Items) > 1, state.Zoom > 1.001, item.Kind == "staged", "[📌 "+cat.ViewerBtnPin+"]", pal.c[1]; if item.Pinned { pinFull, pinCol = "[📌 "+cat.ViewerBtnPinned+"]", pal.c[2] }
	mkBtns := func(fl uint8) ([]tbBtn, int) {
		var bs []tbBtn; add := func(id, lbl, col, uri, tip string) { bs = append(bs, tbBtn{id, lbl, col, uri, tip}) }
		if multi && fl&fNav != 0 { if fl&fCNav != 0 { add("viewer:prev", "[◀]", pal.c[0], "viewer://nav/prev", cat.BtnPrev); add("viewer:next", "[▶]", pal.c[0], "viewer://nav/next", cat.BtnNext) } else { add("viewer:prev", "[◀ "+cat.BtnPrev+"]", pal.c[0], "viewer://nav/prev", cat.BtnPrev); add("viewer:next", "["+cat.BtnNext+" ▶]", pal.c[0], "viewer://nav/next", cat.BtnNext) } }
		if fl&fCZoom != 0 { add("viewer:zoom-in", "[+]", pal.c[0], "viewer://zoom/in", cat.ViewerBtnZoomIn); add("viewer:zoom-out", "[-]", pal.c[0], "viewer://zoom/out", cat.ViewerBtnZoomOut); if fl&fFit != 0 { add("viewer:zoom-fit", "[0]", pal.c[1], "viewer://zoom/fit", cat.ViewerBtnFit) } } else { add("viewer:zoom-in", "["+cat.ViewerBtnZoomIn+"]", pal.c[0], "viewer://zoom/in", cat.ViewerBtnZoomIn); add("viewer:zoom-out", "["+cat.ViewerBtnZoomOut+"]", pal.c[0], "viewer://zoom/out", cat.ViewerBtnZoomOut); if fl&fFit != 0 { add("viewer:zoom-fit", "["+cat.ViewerBtnFit+"]", pal.c[1], "viewer://zoom/fit", cat.ViewerBtnFit) } }
		if zoomed && fl&fPan != 0 { add("viewer:pan-left", "[◀]", pal.c[2], "viewer://pan/left", cat.ViewerPanHelp); add("viewer:pan-up", "[▲]", pal.c[2], "viewer://pan/up", cat.ViewerPanHelp); add("viewer:pan-down", "[▼]", pal.c[2], "viewer://pan/down", cat.ViewerPanHelp); add("viewer:pan-right", "[▶]", pal.c[2], "viewer://pan/right", cat.ViewerPanHelp) }
		if isStaged && fl&fPin != 0 { lbl := pinFull; if fl&fCPinDel != 0 { lbl = "[📌]" }; add("viewer:pin", lbl, pinCol, "viewer://item/pin", cat.ViewerBtnPin) }
		dl := "[🗑 " + cat.BtnDelete + " ×]"; if fl&fCPinDel != 0 { dl = "[🗑 ×]" }; add("viewer:delete", dl, pal.c[4], "viewer://item/delete", cat.BtnDelete)
		w := 0; for i, b := range bs { if i > 0 { w++ }; w += term.VisibleWidth(b.label) }; return bs, w
	}
	var meta, modeLbl string; var btns []tbBtn; var bw int
	for _, ts := range tierSpecs { m, ml := metas[ts.meta], modes[ts.mode]; bs, w := mkBtns(ts.flags); lw := len(zPct); if m != "" { lw += term.VisibleWidth(m) + 1 }; if ml != "" { lw += term.VisibleWidth(ml) + 1 }; meta, modeLbl, btns, bw = m, ml, bs, w; if lw+1+w <= innerW { break } }
	if meta != "" { rw.tx(pal.w(1, meta), term.VisibleWidth(meta)); rw.tx(" ", 1) }; if modeLbl != "" { rw.bt("viewer:mode", pal.ws(mCol, modeLbl), "viewer://mode/toggle", modeLbl, term.VisibleWidth(modeLbl)); rw.tx(" ", 1) }; rw.tx(pal.ws(zCol, zPct), len(zPct))
	for len(btns) > 0 && rw.col+1+bw > innerW { bw -= term.VisibleWidth(btns[len(btns)-1].label); if len(btns) > 1 { bw-- }; btns = btns[:len(btns)-1] }
	if gap := innerW - rw.col - bw; gap > 0 { rw.tx(sp[:gap], gap) }; for i, b := range btns { if i > 0 { rw.tx(" ", 1) }; rw.bt(b.id, pal.ws(b.color, b.label), b.uri, b.tip, term.VisibleWidth(b.label)) }; return rw
}
func buildFilmstrip(state *State, innerW int, pal vPal) *rowBuf {
	rw, n := &rowBuf{}, len(state.Items); if n == 0 { return rw }; maxNW, showD := 16, true; if innerW < 84 { maxNW, showD = 10, false }; if innerW < 56 { maxNW = 6 }
	labels, ws := make([]string, n), make([]int, n)
	for i, it := range state.Items { pre, pin, d := "", "", ""; if i == state.Selected { pre = "▶ " }; if it.Pinned { pin = "📌" }; if showD && it.Width > 0 && it.Height > 0 { d = fmt.Sprintf(" (%d×%d)", it.Width, it.Height) }; labels[i] = fmt.Sprintf("[%s#%d%s %s%s]", pre, i+1, pin, width.Truncate(it.Name, maxNW, "…"), d); ws[i] = term.VisibleWidth(labels[i]) }
	ovW := func(s, e int) (int, int) { lw, r := 0, 0; if s > 0 { lw = 2 }; if h := s + (n - 1 - e); h > 0 { r = len(fmt.Sprintf(" +%d", h)) }; return lw, r }
	start, end := state.Selected, state.Selected; lw, rN := ovW(start, end); if innerW < 10 || innerW-lw-rN < 4 { lw, rN = 0, 0 }
	if maxSW := innerW - lw - rN; ws[start] > maxSW { labels[start] = width.Truncate(labels[start], maxSW, "…"); ws[start] = term.VisibleWidth(labels[start]) }
	for used := ws[start]; start > 0 || end < n-1; {
		grew := false; if end+1 < n { if ex := 2 + ws[end+1]; func() bool { l, r := ovW(start, end+1); return l+used+ex+r <= innerW }() { end++; used += ex; grew = true } }
		if start > 0 { if ex := 2 + ws[start-1]; func() bool { l, r := ovW(start-1, end); return l+used+ex+r <= innerW }() { start--; used += ex; grew = true } }; if !grew { break }
	}
	if start > 0 && rw.col+2+ws[start] <= innerW { rw.tx(pal.w(1, "◀ "), 2) }
	for i := start; i <= end; i++ { if i > start { if rw.col+2 >= innerW { break }; rw.tx("  ", 2) }; if rw.col+ws[i] > innerW { break }; ci := 1; if i == state.Selected { ci = 6 }; rw.bt(fmt.Sprintf("viewer:film:%d", i), pal.w(ci, labels[i]), fmt.Sprintf("viewer://nav/select/%d", i), state.Items[i].Name, ws[i]) }
	if h := start + (n - 1 - end); h > 0 { if m := fmt.Sprintf(" +%d", h); rw.col+len(m) <= innerW { rw.tx(pal.w(1, m), len(m)) } }; return rw
}
func Dump(opts Options) (core.RenderOutput, error) { if strings.TrimSpace(opts.Protocol) == "" || strings.EqualFold(strings.TrimSpace(opts.Protocol), "auto") { opts.Protocol = "halfblock" }; w, h := opts.Width, opts.Height; if w <= 0 { w = 120 }; if h <= 0 { h = 30 }; st := NewState(opts); defer st.Close(); return RenderFrame(st, w, h, 20, 40).Output, nil }
func Run(ctx context.Context, opts Options) error {
	if opts.Dump { out, err := Dump(opts); if err != nil { return err }; w := opts.Out; if w == nil { w = os.Stdout }; _, err = fmt.Fprintln(w, out.Text); return err }
	if ctx == nil { ctx = context.Background() }; ctx, cancel := context.WithCancel(ctx); defer cancel(); in, out := opts.In, opts.Out; if in == nil { in = os.Stdin }; if out == nil { out = os.Stdout }
	sigCh, modalChild, inFD, outFD := term.WatchTerminationSignals(ctx), os.Getenv("AGY_HUD_MODAL_CHILD") == "1", -1, -1; if f, ok := in.(*os.File); ok { inFD = int(f.Fd()); if !modalChild && term.IsTerminal(inFD) { if raw, err := term.EnableRawMode(inFD); err == nil { defer func() { _ = raw.Restore() }() } } }
	if f, ok := out.(*os.File); ok { outFD = int(f.Fd()) }; scr := term.NewScreen(out); if err := scr.Enter(true, true, true); err != nil { return err }
	kittyActive, lastKey := false, ""; defer func() { if kittyActive { _, _ = io.WriteString(out, media.KittyDeleteAllSeq) }; _ = scr.Cleanup() }(); st := NewState(opts); defer st.Close()
	redraw := func(forceFull bool) {
		pxW, pxH, ws := 20.0, 40.0, term.GetTerminalSize(outFD)
		if !modalChild && (ws.XPixel <= 0 || ws.YPixel <= 0) && inFD >= 0 { if iw := term.GetTerminalSize(inFD); iw.XPixel > 0 && iw.YPixel > 0 { ws.XPixel, ws.YPixel = iw.XPixel, iw.YPixel; if ws.Cols <= 0 { ws.Cols = iw.Cols }; if ws.Rows <= 0 { ws.Rows = iw.Rows } } }
		if ws.Cols > 0 && ws.Rows > 0 && ws.XPixel > 0 && ws.YPixel > 0 { pxW, pxH = float64(ws.XPixel)/float64(ws.Cols), float64(ws.YPixel)/float64(ws.Rows) }
		cols, rows := ws.Cols, ws.Rows; if opts.Width > 0 { cols = opts.Width }; if opts.Height > 0 { rows = opts.Height }; if cols <= 0 { cols = 100 }; if rows <= 0 { rows = 28 }; f := RenderFrame(st, cols, rows, pxW, pxH)
		if f.Overlay.Protocol == "kitty" && f.Overlay.EscapePayload != "" && !forceFull && f.Overlay.PlacementKey == lastKey && kittyActive {
			var b strings.Builder; b.Grow(rows * 32); for r := 0; r < rows; r++ { if r >= f.CanvasTopY && r <= f.CanvasBotY { continue }; b.WriteString("\x1b["); b.WriteString(strconv.Itoa(r + 1)); b.WriteString(";1H"); if r < len(f.Output.Lines) { b.WriteString(term.TruncateANSI(f.Output.Lines[r], cols)); b.WriteString(term.SeqResetSGR) }; b.WriteString("\x1b[K") }; _ = scr.WriteSyncFrame(b.String()); return
		}
		var b strings.Builder; isK := f.Overlay.Protocol == "kitty" && f.Overlay.EscapePayload != ""
		if isK || kittyActive { b.WriteString(media.KittyDeleteAllSeq); kittyActive, lastKey = false, "" }; b.WriteString(term.BuildSyncLinesFrame(f.Output.Lines, cols, rows))
		if (isK || f.Overlay.Protocol == "iterm2") && f.Overlay.EscapePayload != "" { fmt.Fprintf(&b, "\x1b[%d;%dH", f.Overlay.TopRow, f.Overlay.LeftCol); b.WriteString(f.Overlay.EscapePayload) }; _ = scr.WriteSyncFrame(b.String()); if isK { kittyActive, lastKey = true, f.Overlay.PlacementKey }
	}
	redraw(true); inCh, rsCh := term.StartInputReader(ctx, in), term.WatchResize(ctx); wCh, _ := term.WatchPaths(ctx, core.StagedMediaDir(st.SessionID), core.SessionStateDir(), core.PrimaryUserConfigPath())
	for { select { case <-ctx.Done(): return nil; case <-sigCh: return nil; case <-rsCh: redraw(true); case _, ok := <-wCh: if !ok { wCh = nil; continue }; st.Reload(); redraw(false); case ev, ok := <-inCh: if !ok { return nil }; if st.StepEvent(ev) { if st.QuitRequested { return nil }; redraw(false) } else if st.QuitRequested { return nil } } }
}
func isClipTarget(t string) bool { t = strings.ToLower(strings.TrimSpace(t)); return t == "clipboard" || t == "clip" }
func matchTarget(items []ViewerItem, target string) int {
	q := strings.TrimSpace(target); if q == "" || len(items) == 0 { return -1 }
	if isClipTarget(q) { for i, it := range items { if it.Kind == "clipboard" || strings.EqualFold(it.ID, "clipboard") { return i } } }
	for i, it := range items { if it.ID == q { return i } }; if n, err := strconv.Atoi(strings.TrimPrefix(q, "#")); err == nil && n >= 1 { for i, it := range items { if it.Index == n { return i } }; if n <= len(items) { return n - 1 } }
	for i, it := range items { if it.Name == q || filepath.Base(it.Path) == q { return i } }; for i, it := range items { if strings.EqualFold(it.Name, q) || strings.EqualFold(filepath.Base(it.Path), q) { return i } }; return -1
}
func canonPath(p string) string { if p = strings.TrimSpace(p); p == "" { return "" }; c := filepath.Clean(p); if e, err := filepath.EvalSymlinks(c); err == nil && e != "" { return filepath.Clean(e) }; return c }
func defPos(v, def float64) float64 { if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) { return def }; return v }
func fmtBytes(n int64) string { if n < 0 { n = 0 }; if n >= 1<<20 { return fmt.Sprintf("%.1f MB", float64(n)/(1<<20)) }; if n >= 1<<10 { return fmt.Sprintf("%.1f KB", float64(n)/(1<<10)) }; return fmt.Sprintf("%d B", n) }
func joinNonEmpty(sep string, parts ...string) string { out := make([]string, 0, len(parts)); for _, p := range parts { if strings.TrimSpace(p) != "" { out = append(out, p) } }; return strings.Join(out, sep) }
