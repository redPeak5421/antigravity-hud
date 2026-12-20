package dock

import (
	"context"; "encoding/json"; "flag"; "fmt"; "io"; "net/url"; "os"; "path/filepath"; "runtime"; "strconv"; "strings"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/actions"; "github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/media"
	"github.com/redpeak5421/antigravity-hud/internal/render"; "github.com/redpeak5421/antigravity-hud/internal/telemetry"; "github.com/redpeak5421/antigravity-hud/internal/term"; "github.com/redpeak5421/antigravity-hud/internal/theme"
)

type (
	RenderFunc func(*core.HudSnapshot) core.RenderOutput; DrawerRenderFunc func(*core.HudSnapshot, core.DrawerKind, int) core.RenderOutput
	Options struct { SessionID, WrapID, InitialCWD, CallerPaneID, DockPaneID, LiveBinaryPath string; Width, Height, CollapsedRows, ExpandedRows int; Once bool; InitialDrawer core.DrawerKind; RenderFunc RenderFunc; DrawerRenderFunc DrawerRenderFunc; SnapshotLoader func(convID string, width int) (*core.HudSnapshot, error); ActionDeps actions.ActionDeps; PaneCtl *term.PaneController; In io.Reader; Out io.Writer; BinaryCheckInterval time.Duration; ExecSelf func(bin string, argv, envv []string) error }
	dockBinFP struct { path string; size, modNano int64; valid bool }
	StepResult struct { Redraw, Quit bool; ActionURI, RefocusedPane string; ActionResult actions.Result; ResizedToRows int }
	Controller struct { opts Options; dispatcher *actions.Dispatcher; paneCtl *term.PaneController; sessionID, wrapID, initialCWD, callerPaneID, dockPaneID string; snap *core.HudSnapshot; lastOutput core.RenderOutput; hoveredID, hoveredTip string; drawerScroll, spinnerTick, currentRows, collapsed, expand int; snapRev uint64; cacheKey dockFrameKey }
	dockFrameKey struct { rev uint64; w, h, scroll, tick int; hov, tip, theme, preset, lang, toast string; dr core.DrawerKind; gen time.Time }
)

var dockKeyURI = map[rune]string{'p': "preset/next", 't': "theme/next", 'd': "dashboard/open", 'c': "clip/clear"}

func DefaultRenderBar(snap *core.HudSnapshot, _ int) core.RenderOutput { return render.Render(snap) }
func DefaultRenderDrawer(snap *core.HudSnapshot, kind core.DrawerKind, width, scroll int) core.RenderOutput {
	out := render.RenderDrawer(snap, kind, width)
	if scroll > 0 && len(out.Lines) > 4 { off := min(scroll, max(0, len(out.Lines)-4)); lines, rects := append(append(append([]string(nil), out.Lines[:2]...), out.Lines[2+off:len(out.Lines)-1]...), out.Lines[len(out.Lines)-1]), out.Rects[:0]; for _, r := range out.Rects { if r.Y < 2 { rects = append(rects, r) } else if ny := r.Y - off; ny >= 2 && ny < len(lines)-1 { r.Y = ny; rects = append(rects, r) } }; out.Lines, out.Text, out.Rects = lines, strings.Join(lines, "\n"), rects }
	return out
}
func NewController(opts Options) *Controller {
	pc := opts.PaneCtl; if pc == nil { pc = term.DefaultPaneController() }; mi, wid, sid := pc.Detect(), firstStr(opts.WrapID, os.Getenv("AGY_HUD_WRAP_ID")), ""
	if strings.TrimSpace(opts.SessionID) != "" { sid = actions.ResolveSessionID(opts.SessionID) } else if wid != "" { if ptr, ok := readWrapPtr(wid); ok { sid = core.SanitizeID(firstStr(ptr.ConversationID, ptr.SessionID)) } else { sid = core.SanitizeID("wrap-" + wid) } } else { sid = actions.ResolveSessionID("") }
	col, exp := clamp(max(1, opts.CollapsedRows), 1, 4), clamp(max(12, opts.ExpandedRows), 5, 16); if opts.ExpandedRows > 0 { exp = clamp(opts.ExpandedRows, 5, 16) }; deps := opts.ActionDeps; if deps.PaneCtl == nil { deps.PaneCtl = pc }
	c := &Controller{opts: opts, dispatcher: actions.NewDispatcher(deps), paneCtl: pc, sessionID: sid, wrapID: wid, initialCWD: strings.TrimSpace(opts.InitialCWD), callerPaneID: firstStr(opts.CallerPaneID, os.Getenv("AGY_PANE_ID"), mi.CallerPaneID), dockPaneID: firstStr(opts.DockPaneID, os.Getenv("HUD_DOCK_PANE_ID"), mi.DockPaneID), collapsed: col, expand: exp, currentRows: col}
	c.ReloadSnapshot(opts.Width); if opts.InitialDrawer != "" && opts.InitialDrawer.IsValid() && c.snap != nil { c.snap.UI.OpenDrawer = opts.InitialDrawer }; return c
}
func (c *Controller) Snapshot() *core.HudSnapshot { return c.snap }
func (c *Controller) HoveredID() string           { return c.hoveredID }
func (c *Controller) CurrentRows() int            { return c.currentRows }
func (c *Controller) Tick()                       { c.spinnerTick = (c.spinnerTick + 1) % 10 }
func (c *Controller) IsAnimating() bool           { return c.snap != nil && ((c.snap.Status != nil && c.snap.Status.IsActiveTurn()) || len(c.snap.Transcript.ActiveTools) > 0 || (c.snap.UI.ToastMessage != "" && (c.snap.UI.ToastExpiresAt == nil || time.Now().Before(*c.snap.UI.ToastExpiresAt)))) }
func (c *Controller) ReloadSnapshot(width int) {
	if width <= 0 { width = c.opts.Width; if width <= 0 { width = 120 } }; load := func(id string) *core.HudSnapshot { if c.opts.SnapshotLoader != nil { if s, e := c.opts.SnapshotLoader(id, width); e == nil && s != nil { return s } }; return loadSnap(id, "", width, false) }; var snap *core.HudSnapshot
	if strings.TrimSpace(c.opts.SessionID) == "" && c.wrapID != "" { if ptr, ok := readWrapPtr(c.wrapID); ok { c.sessionID = core.SanitizeID(firstStr(ptr.ConversationID, ptr.SessionID)); snap = load(c.sessionID) } else { c.sessionID = core.SanitizeID("wrap-" + c.wrapID); snap = loadSnap(c.sessionID, c.initialCWD, width, true) } } else { if strings.TrimSpace(c.opts.SessionID) == "" { c.sessionID = actions.ResolveSessionID("") }; snap = load(c.sessionID) }
	snap.TerminalWidth = width; if c.callerPaneID == "" { c.callerPaneID = snap.UI.AgyPaneID }; if c.dockPaneID == "" { c.dockPaneID = snap.UI.DockPaneID }; c.snap = snap; c.snapRev++
}
func (c *Controller) DesiredPaneRows() int { n := len(c.lastOutput.Lines); if c.snap != nil && c.snap.UI.OpenDrawer != "" && c.snap.UI.OpenDrawer != core.DrawerNone { if n > 0 { return clamp(n, 5, 16) }; return clamp(c.expand, 5, 16) }; if n > 0 { return clamp(n, 1, 4) }; return clamp(c.collapsed, 1, 4) }
func (c *Controller) SyncPaneHeight() int  { if want := c.DesiredPaneRows(); want != c.currentRows { d := want - c.currentRows; c.currentRows = want; _ = c.paneCtl.ResizePaneDelta(c.dockPaneID, want, d); return want }; return 0 }
func (c *Controller) RenderFrame(width, height int) core.RenderOutput {
	if width <= 0 { width = 120 }; if c.snap == nil { c.ReloadSnapshot(width) }; c.snap.TerminalWidth, c.snap.UI.HoveredID, c.snap.UI.DockActive = width, "", true
	ck := dockFrameKey{c.snapRev, width, height, c.drawerScroll, c.spinnerTick, c.hoveredID, c.hoveredTip, c.snap.Config.Theme, string(c.snap.Config.Preset), c.snap.Config.Language, c.snap.UI.ToastMessage, c.snap.UI.OpenDrawer, c.snap.GeneratedAt}
	if c.opts.RenderFunc == nil && c.opts.DrawerRenderFunc == nil && len(c.lastOutput.Lines) > 0 && ck == c.cacheKey { c.snap.UI.HoveredID = c.hoveredID; return c.lastOutput }
	var bar core.RenderOutput; if c.opts.RenderFunc != nil { bar = c.opts.RenderFunc(c.snap) }; if len(bar.Lines) == 0 { bar = DefaultRenderBar(c.snap, c.spinnerTick) }
	lines, rects, barRows := append([]string(nil), bar.Lines...), append([]core.Rect(nil), bar.Rects...), len(bar.Lines)
	if d := c.snap.UI.OpenDrawer; d != "" && d != core.DrawerNone && d.IsValid() { var dr core.RenderOutput; if c.opts.DrawerRenderFunc != nil && c.drawerScroll == 0 { dr = c.opts.DrawerRenderFunc(c.snap, d, width) }; if len(dr.Lines) == 0 { dr = DefaultRenderDrawer(c.snap, d, width, c.drawerScroll) }; for _, r := range dr.Rects { r.Y += barRows; rects = append(rects, r) }; lines = append(lines, dr.Lines...) }
	c.snap.UI.HoveredID = c.hoveredID
	if c.hoveredID != "" { pal := theme.ResolveForSnapshot(c.snap); for _, r := range rects { if r.ID != c.hoveredID || (r.ActionURI == "" && r.RightURI == "") { continue }; for dy := range max(1, r.H) { if ry := r.Y + dy; ry >= 0 && ry < len(lines) { lines[ry] = term.UnderlineCellSpan(lines[ry], r.X, r.W) } } }; if c.hoveredTip != "" && len(lines) > 0 { if tip, idx := " ℹ "+c.hoveredTip+" ", min(barRows-1, len(lines)-1); term.VisibleWidth(lines[idx])+term.VisibleWidth(tip)+2 <= width { lines[idx] += strings.Repeat(" ", width-term.VisibleWidth(lines[idx])-term.VisibleWidth(tip)) + pal.Dim(tip) } } }
	if height > 0 && len(lines) > height { lines = lines[:height]; f := rects[:0]; for _, r := range rects { if r.Y < len(lines) { f = append(f, r) } }; rects = f }
	c.cacheKey, c.lastOutput = ck, core.RenderOutput{Lines: lines, Text: strings.Join(lines, "\n"), Rects: rects, Width: width}; return c.lastOutput
}
func (c *Controller) HitTest(x, y int) *core.Rect { var best *core.Rect; for i, bestA := len(c.lastOutput.Rects)-1, int(^uint(0)>>1); i >= 0; i-- { if r := c.lastOutput.Rects[i]; (r.ActionURI != "" || r.RightURI != "") && r.Contains(x, y) && (best == nil || r.W*r.H < bestA) { cp := r; best, bestA = &cp, r.W*r.H } }; return best }
func (c *Controller) StepEvent(ev term.InputEvent) (res StepResult) {
	refocus, uri, open := func() { if c.callerPaneID != "" { _ = c.paneCtl.RefocusCallerPane(c.callerPaneID); res.RefocusedPane = c.callerPaneID } }, func(p string) string { return "agy-hud://" + p + "?s=" + url.QueryEscape(c.sessionID) }, c.snap != nil && c.snap.UI.OpenDrawer != "" && c.snap.UI.OpenDrawer != core.DrawerNone
	if ev.Kind == term.EventMouse {
		switch m := ev.Mouse; m.Action {
		case term.MouseActionMotion, term.MouseActionDrag: id, tip := "", ""; if h := c.HitTest(m.X, m.Y); h != nil { id, tip = h.ID, h.Tooltip }; if id != c.hoveredID { c.hoveredID, c.hoveredTip, res.Redraw = id, tip, true }
		case term.MouseActionPress: h := c.HitTest(m.X, m.Y); if h == nil { refocus(); return res }; u := h.ActionURI; if m.Button == term.MouseButtonRight || m.Shift { u = firstStr(h.RightURI, h.ActionURI) }; if u != "" { return c.execURI(u) }
		case term.MouseActionWheelUp: if open { if c.drawerScroll > 0 { c.drawerScroll--; res.Redraw = true }; return res }; if h := c.HitTest(m.X, m.Y); h != nil && strings.Contains(h.ID, "preset") { return c.execURI(uri("preset/next")) }
		case term.MouseActionWheelDown: if open { c.drawerScroll++; res.Redraw = true; return res }; if h := c.HitTest(m.X, m.Y); h != nil && strings.Contains(h.ID, "theme") { return c.execURI(uri("theme/next")) }
		}
		return res
	}
	if ev.Kind == term.EventKey {
		k, handled := ev.Key, false
		switch k.Code {
		case term.KeyCtrlC: res.Quit = true; return res; case term.KeyEsc: if open { return c.execURI(uri("drawer/close")) }; refocus(); return res; case term.KeyUp: handled = true; if c.drawerScroll > 0 { c.drawerScroll--; res.Redraw = true }; case term.KeyDown: handled = true; c.drawerScroll++; res.Redraw = true
		case term.KeyRune: if p, ok := dockKeyURI[k.Rune]; ok { return c.execURI(uri(p)) }; switch { case k.Rune == 'q': handled, res.Quit = true, true; case k.Rune == 'u' && c.snap != nil && len(c.snap.Checkpoints) > 0: return c.execURI(uri(fmt.Sprintf("checkpoint/undo/%d", c.snap.Checkpoints[len(c.snap.Checkpoints)-1].Turn))); case k.Rune == 'x' && c.snap != nil && len(c.snap.StagedMedia) > 0: return c.execURI(uri("stage/rm/" + firstStr(c.snap.StagedMedia[len(c.snap.StagedMedia)-1].ID, "1"))); case k.Rune >= '1' && k.Rune <= '8': return c.execURI(uri("drawer/toggle/" + string(core.AllDrawerKinds[k.Rune-'1']))) }
		}
		if !handled { refocus() }
	}
	return res
}
func (c *Controller) execURI(u string) (res StepResult) { res.ActionURI = u; ar, err := c.dispatcher.Dispatch(u); res.ActionResult = ar; if err == nil && ar.Handled { if ar.DrawerChanged { c.drawerScroll = 0 }; w := c.lastOutput.Width; if w <= 0 { w = c.opts.Width }; if w <= 0 { w = 120 }; c.ReloadSnapshot(w); _ = c.RenderFrame(w, 0); res.ResizedToRows, res.Redraw = c.SyncPaneHeight(), true }; if (err != nil || ar.RefocusNeeded) && c.callerPaneID != "" { _ = c.paneCtl.RefocusCallerPane(c.callerPaneID); res.RefocusedPane = c.callerPaneID }; return res }
func RenderOnce(opts Options) (core.RenderOutput, error) { opts.Once = true; ctl, w := NewController(opts), opts.Width; if w <= 0 { w, _, _ = term.GetWinSize(int(os.Stdout.Fd())) }; return ctl.RenderFrame(w, opts.Height), nil }
func Run(ctx context.Context, opts Options) error {
	if opts.Once { out, err := RenderOnce(opts); if err != nil { return err }; w := opts.Out; if w == nil { w = os.Stdout }; _, err = fmt.Fprintln(w, out.Text); return err }
	in, out := opts.In, opts.Out; if in == nil { in = os.Stdin }; if out == nil { out = os.Stdout }; ctx, cancel := context.WithCancel(ctx); defer cancel(); sigCh := term.WatchTerminationSignals(ctx)
	pidFile := filepath.Join(core.SessionStateDir(), fmt.Sprintf("dock-%d.pid", os.Getpid())); _ = core.WriteBytesAtomic(pidFile, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600); defer func() { _ = os.Remove(pidFile) }()
	startBin, binInt := resolveDockBin(opts.LiveBinaryPath, opts.ActionDeps.BinPath, ""), opts.BinaryCheckInterval; if binInt <= 0 { binInt = time.Second }
	var rawSt *term.RawState; if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) { if rs, err := term.EnableRawMode(int(f.Fd())); err == nil { rawSt = rs; defer func() { _ = rawSt.Restore() }() } }
	outFD := -1; if f, ok := out.(*os.File); ok { outFD = int(f.Fd()) }; scr := term.NewScreen(out); if err := scr.Enter(true, true, true); err != nil { return err }; defer func() { _ = scr.Cleanup() }()
	ctl := NewController(opts); marked := ctl.sessionID; markLife(marked, ctl.callerPaneID, ctl.dockPaneID, true); defer func() { markLife(marked, ctl.callerPaneID, ctl.dockPaneID, false) }()
	vp := func() (int, int) { if opts.Width > 0 && opts.Height > 0 { return opts.Width, opts.Height }; if outFD >= 0 { ws := term.GetTerminalSize(outFD); w, h := ws.Cols, ws.Rows; if opts.Width > 0 { w = opts.Width }; if opts.Height > 0 { h = opts.Height }; return w, h }; return max(80, opts.Width), max(ctl.DesiredPaneRows(), opts.Height) }
	var tk *time.Ticker; var tkCh <-chan time.Time; defer func() { if tk != nil { tk.Stop() } }()
	redraw := func() { cols, rows := vp(); f := ctl.RenderFrame(cols, 0); if r := ctl.SyncPaneHeight(); r > 0 && opts.Height <= 0 { rows = r }; if rows > 0 && len(f.Lines) > rows { f = ctl.RenderFrame(cols, rows) }; _ = scr.RenderLinesSync(f.Lines, cols, rows); if ctl.IsAnimating() { if tk == nil { tk = time.NewTicker(100 * time.Millisecond); tkCh = tk.C } } else if tk != nil { tk.Stop(); tk, tkCh = nil, nil } }
	tryExec := func() bool { cur := resolveDockBin(opts.LiveBinaryPath, opts.ActionDeps.BinPath, startBin.path); if !cur.valid || (startBin.valid && cur == startBin) || !isValidExecFile(cur.path) { return false }; if rawSt != nil { _ = rawSt.Restore() }; execFn := opts.ExecSelf; if execFn == nil { execFn = execSelf }; argv := os.Args; if len(argv) == 0 { argv = []string{cur.path} }; if execFn(cur.path, argv, os.Environ()) == nil { return true }; if f, ok := in.(*os.File); ok && rawSt != nil { if rs, e := term.EnableRawMode(int(f.Fd())); e == nil { rawSt = rs } }; return false }
	cols, _ := vp(); ctl.ReloadSnapshot(cols); redraw(); inCh, resCh, wp := term.StartInputReader(ctx, in), term.WatchResize(ctx), []string{core.SessionStateDir(), core.CacheDir(), core.StagedMediaDir(ctl.sessionID)}
	if ctl.wrapID != "" { wp = append(wp, core.WrapSessionPointerPath(ctl.wrapID)) }; wCh, _ := term.WatchPaths(ctx, wp...); binTk := time.NewTicker(binInt); defer binTk.Stop()
	for { select { case <-ctx.Done(): return nil; case <-sigCh: return nil; case <-binTk.C: if tryExec() { return nil }; case <-resCh: if tryExec() { return nil }; redraw(); case _, ok := <-wCh: if !ok { wCh = nil; continue }; c, _ := vp(); ctl.ReloadSnapshot(c); if ctl.sessionID != "" && ctl.sessionID != marked { markLife(marked, ctl.callerPaneID, ctl.dockPaneID, false); marked = ctl.sessionID; markLife(marked, ctl.callerPaneID, ctl.dockPaneID, true) }; redraw(); case <-tkCh: ctl.Tick(); redraw(); case ev, ok := <-inCh: if !ok { return nil }; if sr := ctl.StepEvent(ev); sr.Quit { return nil } else if sr.Redraw { redraw() } } }
}
func RunCLI(ctx context.Context, args []string, base Options) error {
	fs := flag.NewFlagSet("dock", flag.ContinueOnError); once, spawn, toggle, sess, wid, cwd, cp, w, rows, dr := fs.Bool("once", base.Once, ""), fs.Bool("spawn", false, ""), fs.Bool("toggle", false, ""), fs.String("session", base.SessionID, ""), fs.String("wrap-id", base.WrapID, ""), fs.String("cwd", base.InitialCWD, ""), fs.String("caller-pane", base.CallerPaneID, ""), fs.Int("width", base.Width, ""), fs.Int("rows", base.CollapsedRows, ""), fs.String("drawer", string(base.InitialDrawer), "")
	if err := fs.Parse(args); err != nil { return err }; base.Once, base.SessionID, base.WrapID, base.InitialCWD, base.CallerPaneID, base.Width = *once, *sess, firstStr(*wid, os.Getenv("AGY_HUD_WRAP_ID")), strings.TrimSpace(*cwd), *cp, *w
	if *rows > 0 { base.CollapsedRows = *rows }; if *dr != "" { base.InitialDrawer = core.DrawerKind(*dr) }
	if *spawn || *toggle { pc := base.PaneCtl; if pc == nil { pc = term.DefaultPaneController() }; sid, fn := actions.ResolveSessionID(base.SessionID), pc.SpawnDockSplit; if *toggle { fn = pc.SpawnOrToggleDock }; res, err := fn(base.ActionDeps.BinPath, sid, max(1, base.CollapsedRows)); if err != nil { return err }; out := base.Out; if out == nil { out = os.Stdout }; _, _ = fmt.Fprintf(out, "dock %s (%s pane %s)\n", res.Action, res.Multiplexer, res.DockPaneID); return nil }
	return Run(ctx, base)
}
func markLife(cid, cp, dp string, active bool) { p := core.SessionStatePath(cid); ui, _ := core.ReadJSONOptional(p, core.SessionUIState{}); ui.ConversationID, ui.DockActive, ui.UpdatedAt = cid, active, time.Now().UTC(); if active { ui.DockPID = os.Getpid(); if cp != "" { ui.AgyPaneID = cp }; if dp != "" { ui.DockPaneID = dp } } else { ui.DockPID, ui.OpenDrawer, ui.PreviewMediaID = 0, core.DrawerNone, "" }; _ = core.WriteJSONAtomic(p, ui) }
func readWrapPtr(wid string) (core.LatestSessionPointer, bool) { p, ok := core.ReadJSONOptional(core.WrapSessionPointerPath(wid), core.LatestSessionPointer{}); return p, ok && (strings.TrimSpace(p.ConversationID) != "" || strings.TrimSpace(p.SessionID) != "") }
func loadSnap(cid, initCWD string, w int, synth bool) *core.HudSnapshot {
	snap := core.HudSnapshot{GeneratedAt: time.Now().UTC(), ConversationID: cid, SessionID: cid, Config: core.DefaultConfig(), TerminalWidth: w}; if !synth { _ = core.ReadJSONSafe(core.SnapshotCachePath(cid), &snap) }
	if uc, ok := core.ReadJSONOptional(core.PrimaryUserConfigPath(), snap.Config); ok { snap.Config = uc }; if sp := core.SessionStatePath(cid); func() bool { ui, ok := core.ReadJSONOptional(sp, snap.UI); if !ok { return false }; snap.UI, snap.Config = ui, telemetry.ResolveEffectiveAppearance(snap.Config, ui, sp); if telemetry.IsUserConfigNewer(ui, sp) { snap.UI.ActivePreset, snap.UI.ActiveTheme, snap.UI.ActiveLanguage = "", "", "" }; return true }() {}
	if synth { snap.UI.ConversationID, snap.UI.DockActive = cid, true; cwd := strings.TrimSpace(initCWD); if cwd == "" { cwd, _ = os.Getwd() }; snap.Status = &core.StatusLineData{CWD: cwd, SessionID: cid, ConversationID: cid, Model: &core.StatusLineModelInfo{DisplayName: "Antigravity"}, TerminalWidth: w}; if cwd != "" { snap.Status.Workspace = &core.StatusLineWorkspace{CurrentDir: cwd, ProjectDir: cwd} }; if g := telemetry.CollectGitSummary(context.Background(), cwd, snap.Status, snap.Config); g.Available { snap.Git = g; if g.Branch != "" { snap.Status.VCS = &core.StatusLineVCS{Type: g.VCSType, Branch: g.Branch} } }; return &snap }
	if st, err := media.ListStaged(cid); err == nil { snap.StagedMedia = st }; if snap.Config.Display.ShowClipboard { if clip, ok := core.ReadJSONOptional(core.ClipboardCachePath(), core.ClipboardMedia{}); ok { snap.Clipboard = &clip } } else { snap.Clipboard = nil }; if !snap.Config.Display.ShowRecentScreenshots { snap.RecentScreenshot = nil }
	if raw, err := os.ReadFile(core.CheckpointsLogPath(cid)); err == nil && len(raw) > 0 { for _, ln := range strings.Split(strings.TrimSpace(string(raw)), "\n") { var cp core.CheckpointEntry; if json.Unmarshal([]byte(strings.TrimSpace(ln)), &cp) == nil { snap.Checkpoints = append(snap.Checkpoints, cp) } } }
	snap.TerminalWidth = w; return &snap
}
func isValidExecFile(p string) bool { f, err := os.Open(p); if err != nil { return false }; var h [4]byte; n, _ := f.Read(h[:]); _ = f.Close(); if n < 2 { return false }; if (h[0] == '#' && h[1] == '!') || (h[0] == 'M' && h[1] == 'Z') { return true }; if n < 4 { return false }; return (h[0] == 0x7f && h[1] == 'E' && h[2] == 'L' && h[3] == 'F') || (h[0] == 0xcf && h[1] == 0xfa && h[2] == 0xed && h[3] == 0xfe) || (h[0] == 0xfe && h[1] == 0xed && h[2] == 0xfa && h[3] == 0xcf) || (h[0] == 0xce && h[1] == 0xfa && h[2] == 0xed && h[3] == 0xfe) || (h[0] == 0xfe && h[1] == 0xed && h[2] == 0xfa && h[3] == 0xce) || (h[0] == 0xca && h[1] == 0xfe && h[2] == 0xba && h[3] == 0xbe) || (h[0] == 0xbe && h[1] == 0xba && h[2] == 0xfe && h[3] == 0xca) }
func statDockBin(p string) dockBinFP { if p = strings.TrimSpace(p); p == "" { return dockBinFP{} }; info, err := os.Stat(p); if err != nil || info.IsDir() || info.Size() < 2 || (runtime.GOOS != "windows" && info.Mode()&0o111 == 0) { return dockBinFP{} }; return dockBinFP{filepath.Clean(p), info.Size(), info.ModTime().UnixNano(), true} }
func resolveDockBin(ov, dep, st string) dockBinFP { if strings.TrimSpace(ov) != "" { return statDockBin(ov) }; bn := core.PluginName; if runtime.GOOS == "windows" { bn += ".exe" }; if fp := statDockBin(filepath.Join(core.PluginInstallDir(), "bin", bn)); fp.valid { return fp }; if fp := statDockBin(dep); fp.valid { return fp }; if st != "" { return statDockBin(st) }; if e, err := os.Executable(); err == nil { return statDockBin(e) }; return dockBinFP{} }
func clamp(v, lo, hi int) int        { return min(hi, max(lo, v)) }
func firstStr(vals ...string) string { for _, v := range vals { if t := strings.TrimSpace(v); t != "" { return t } }; return "" }
