package dock

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/actions"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

// RenderFunc renders the primary 1..3 line HUD bar for snap.
type RenderFunc func(*core.HudSnapshot) core.RenderOutput

// DrawerRenderFunc renders an expanded contextual drawer of width cells.
type DrawerRenderFunc func(*core.HudSnapshot, core.DrawerKind, int) core.RenderOutput

// Options configures `antigravity-hud dock`.
type Options struct {
	SessionID        string
	WrapID           string
	InitialCWD       string
	CallerPaneID     string
	DockPaneID       string
	Width            int
	Height           int
	CollapsedRows    int
	ExpandedRows     int
	Once             bool
	InitialDrawer    core.DrawerKind
	RenderFunc       RenderFunc
	DrawerRenderFunc DrawerRenderFunc
	SnapshotLoader   func(convID string, width int) (*core.HudSnapshot, error)
	ActionDeps       actions.ActionDeps
	PaneCtl          *term.PaneController
	In               io.Reader
	Out              io.Writer
}

// StepResult reports what changed after processing one input event in Controller.
type StepResult struct {
	Redraw        bool
	ActionURI     string
	ActionResult  actions.Result
	ResizedToRows int
	RefocusedPane string
	Quit          bool
}

// Controller manages the stateful spatial hit-testing, hover highlighting,
// dynamic drawer resize, and <2ms auto-refocus state machine for `dock`.
type Controller struct {
	opts          Options
	dispatcher    *actions.Dispatcher
	paneCtl       *term.PaneController
	sessionID     string
	wrapID        string
	initialCWD    string
	callerPaneID  string
	dockPaneID    string
	snap          *core.HudSnapshot
	lastOutput    core.RenderOutput
	hoveredID     string
	hoveredTip    string
	drawerScroll  int
	spinnerTick   int
	currentRows   int
	collapsedRows int
	expandedRows  int
}

// NewController initializes a dock Controller ready for live PTY execution or deterministic testing.
func NewController(opts Options) *Controller {
	paneCtl := opts.PaneCtl
	if paneCtl == nil {
		paneCtl = term.DefaultPaneController()
	}
	muxInfo := paneCtl.Detect()

	wrapID := firstNonEmpty(opts.WrapID, os.Getenv("AGY_HUD_WRAP_ID"))
	initialCWD := strings.TrimSpace(opts.InitialCWD)

	var sessionID string
	if strings.TrimSpace(opts.SessionID) != "" {
		sessionID = actions.ResolveSessionID(opts.SessionID)
	} else if wrapID != "" {
		if ptr, ok := readWrapPointer(wrapID); ok {
			sessionID = core.SanitizeID(firstNonEmpty(ptr.ConversationID, ptr.SessionID))
		} else {
			sessionID = core.SanitizeID("wrap-" + wrapID)
		}
	} else {
		sessionID = actions.ResolveSessionID("")
	}

	callerID := firstNonEmpty(opts.CallerPaneID, os.Getenv("AGY_PANE_ID"), muxInfo.CallerPaneID)
	dockID := firstNonEmpty(opts.DockPaneID, os.Getenv("HUD_DOCK_PANE_ID"), muxInfo.DockPaneID)

	collapsed := opts.CollapsedRows
	if collapsed <= 0 {
		collapsed = 1
	}
	collapsed = clampRows(collapsed, 1, 4)

	expanded := opts.ExpandedRows
	if expanded <= 0 {
		expanded = 12
	}
	expanded = clampRows(expanded, 5, 16)

	deps := opts.ActionDeps
	if deps.PaneCtl == nil {
		deps.PaneCtl = paneCtl
	}

	c := &Controller{
		opts:          opts,
		dispatcher:    actions.NewDispatcher(deps),
		paneCtl:       paneCtl,
		sessionID:     sessionID,
		wrapID:        wrapID,
		initialCWD:    initialCWD,
		callerPaneID:  callerID,
		dockPaneID:    dockID,
		collapsedRows: collapsed,
		expandedRows:  expanded,
		currentRows:   collapsed,
	}
	c.ReloadSnapshot(opts.Width)
	if opts.InitialDrawer != "" && opts.InitialDrawer.IsValid() && c.snap != nil {
		c.snap.UI.OpenDrawer = opts.InitialDrawer
	}
	return c
}

// Snapshot returns the currently loaded HudSnapshot.
func (c *Controller) Snapshot() *core.HudSnapshot { return c.snap }

// HoveredID returns the ID of the spatial Rect currently under the mouse cursor.
func (c *Controller) HoveredID() string { return c.hoveredID }

// CurrentRows returns the active pane height tracked by the controller.
func (c *Controller) CurrentRows() int { return c.currentRows }

// ReloadSnapshot hydrates the latest HudSnapshot from disk (or SnapshotLoader) in <1ms.
func (c *Controller) ReloadSnapshot(width int) {
	if width <= 0 {
		width = c.opts.Width
	}
	if width <= 0 {
		width = 120
	}

	var snap *core.HudSnapshot
	if strings.TrimSpace(c.opts.SessionID) == "" && c.wrapID != "" {
		// Per-window wrap isolation: check WrapSessionPointerPath(wrapID) FIRST.
		// If it does not exist yet (millisecond 0), synthesize a clean snapshot anchored to InitialCWD
		// instead of bleeding another terminal window's latest.json session!
		if ptr, ok := readWrapPointer(c.wrapID); ok {
			c.sessionID = core.SanitizeID(firstNonEmpty(ptr.ConversationID, ptr.SessionID))
			if c.opts.SnapshotLoader != nil {
				if loaded, err := c.opts.SnapshotLoader(c.sessionID, width); err == nil && loaded != nil {
					snap = loaded
				}
			}
			if snap == nil {
				snap = hydrateSnapshotFromDisk(c.sessionID, width)
			}
		} else {
			c.sessionID = core.SanitizeID("wrap-" + c.wrapID)
			snap = synthesizeInitialWrapSnapshot(c.sessionID, c.initialCWD, width)
		}
	} else {
		// Re-resolve session if tracking dynamic latest pointer.
		if strings.TrimSpace(c.opts.SessionID) == "" {
			c.sessionID = actions.ResolveSessionID("")
		}
		if c.opts.SnapshotLoader != nil {
			if loaded, err := c.opts.SnapshotLoader(c.sessionID, width); err == nil && loaded != nil {
				snap = loaded
			}
		}
		if snap == nil {
			snap = hydrateSnapshotFromDisk(c.sessionID, width)
		}
	}

	snap.TerminalWidth = width
	if c.callerPaneID == "" && snap.UI.AgyPaneID != "" {
		c.callerPaneID = snap.UI.AgyPaneID
	}
	if c.dockPaneID == "" && snap.UI.DockPaneID != "" {
		c.dockPaneID = snap.UI.DockPaneID
	}
	c.snap = snap
}

// IsAnimating reports whether the 10 FPS (100ms) spinner/toast ticker should run.
// When false, `dock` blocks purely on kernel file-watcher + stdin mouse FD at 0.0% CPU!
func (c *Controller) IsAnimating() bool {
	if c.snap == nil {
		return false
	}
	if c.snap.Status != nil && c.snap.Status.IsActiveTurn() {
		return true
	}
	if len(c.snap.Transcript.ActiveTools) > 0 {
		return true
	}
	if activeToast(c.snap) != "" {
		return true
	}
	return false
}

// Tick advances the active-turn spinner frame (called at 10 FPS only while IsAnimating() is true).
func (c *Controller) Tick() {
	c.spinnerTick = (c.spinnerTick + 1) % len(spinnerFrames)
}

// DesiredPaneRows calculates the dynamic companion split height based on actual rendered lines:
//   - Collapsed (`OpenDrawer == none`): clamp(len(c.lastOutput.Lines), 1, 4)
//   - Drawer open: clamp(len(c.lastOutput.Lines), 5, 16)
func (c *Controller) DesiredPaneRows() int {
	drawerOpen := c.snap != nil && c.snap.UI.OpenDrawer != "" && c.snap.UI.OpenDrawer != core.DrawerNone
	rendered := len(c.lastOutput.Lines)
	if drawerOpen {
		if rendered > 0 {
			return clampRows(rendered, 5, 16)
		}
		return clampRows(c.expandedRows, 5, 16)
	}
	if rendered > 0 {
		return clampRows(rendered, 1, 4)
	}
	return clampRows(c.collapsedRows, 1, 4)
}

// SyncPaneHeight resizes the companion pane if DesiredPaneRows() differs from c.currentRows.
func (c *Controller) SyncPaneHeight() int {
	want := c.DesiredPaneRows()
	if want == c.currentRows {
		return 0
	}
	delta := want - c.currentRows
	c.currentRows = want
	_ = c.paneCtl.ResizePaneDelta(c.dockPaneID, want, delta)
	return want
}

// RenderFrame composes the HUD bar + optional open drawer, shifts drawer Rect Y-coordinates,
// and applies grokbuild hover highlighting & tooltip affordance.
func (c *Controller) RenderFrame(width, height int) core.RenderOutput {
	if width <= 0 {
		width = 120
	}
	if c.snap == nil {
		c.ReloadSnapshot(width)
	}
	c.snap.TerminalWidth = width
	c.snap.UI.HoveredID = c.hoveredID
	c.snap.UI.DockActive = true

	var barOut core.RenderOutput
	if c.opts.RenderFunc != nil {
		barOut = c.opts.RenderFunc(c.snap)
	} else {
		barOut = DefaultRenderBar(c.snap, c.spinnerTick)
	}
	if len(barOut.Lines) == 0 {
		barOut = DefaultRenderBar(c.snap, c.spinnerTick)
	}

	lines := append([]string(nil), barOut.Lines...)
	rects := append([]core.Rect(nil), barOut.Rects...)
	barRows := len(lines)

	drawer := c.snap.UI.OpenDrawer
	if drawer != "" && drawer != core.DrawerNone && drawer.IsValid() {
		var drOut core.RenderOutput
		if c.opts.DrawerRenderFunc != nil && c.drawerScroll == 0 {
			drOut = c.opts.DrawerRenderFunc(c.snap, drawer, width)
		}
		if len(drOut.Lines) == 0 {
			drOut = DefaultRenderDrawer(c.snap, drawer, width, c.drawerScroll)
		}
		for _, r := range drOut.Rects {
			r.Y += barRows
			rects = append(rects, r)
		}
		lines = append(lines, drOut.Lines...)
	}

	// Apply spatial hover highlight to any pill matching c.hoveredID!
	if c.hoveredID != "" {
		themeName := firstNonEmpty(c.snap.UI.ActiveTheme, c.snap.Config.Theme, "antigravity")
		pal := resolvePalette(themeName, false)
		for _, r := range rects {
			if r.ID == c.hoveredID && r.Y >= 0 && r.Y < len(lines) {
				lines[r.Y] = term.HighlightCellSpan(lines[r.Y], r.X, r.W, pal.hoverSGR)
			}
		}
		// Render subtle right-aligned hover tooltip on bottom bar line if space permits.
		if c.hoveredTip != "" && len(lines) > 0 {
			tipBadge := " ℹ " + c.hoveredTip + " "
			targetLineIdx := min(barRows-1, len(lines)-1)
			curW := term.VisibleWidth(lines[targetLineIdx])
			tipW := term.VisibleWidth(tipBadge)
			if curW+tipW+2 <= width {
				pad := strings.Repeat(" ", width-curW-tipW)
				lines[targetLineIdx] = lines[targetLineIdx] + pad + pal.muted + tipBadge + term.SeqResetSGR
			}
		}
	}

	if height > 0 && len(lines) > height {
		lines = lines[:height]
		filtered := rects[:0]
		for _, r := range rects {
			if r.Y < len(lines) {
				filtered = append(filtered, r)
			}
		}
		rects = filtered
	}

	out := core.RenderOutput{
		Lines: lines,
		Text:  strings.Join(lines, "\n"),
		Rects: rects,
		Width: width,
	}
	c.lastOutput = out
	return out
}

// HitTest locates the most specific (smallest area / topmost) spatial Rect containing (x, y).
func (c *Controller) HitTest(x, y int) *core.Rect {
	var best *core.Rect
	bestArea := int(^uint(0) >> 1)
	for i := len(c.lastOutput.Rects) - 1; i >= 0; i-- {
		r := c.lastOutput.Rects[i]
		if !r.Contains(x, y) {
			continue
		}
		area := r.W * r.H
		if best == nil || area < bestArea {
			cp := r
			best = &cp
			bestArea = area
		}
	}
	return best
}

// StepEvent processes a single SGR mouse or keyboard event, mutating state, resizing the
// companion pane on drawer open/close, and auto-refocusing $AGY_PANE_ID on clicks.
func (c *Controller) StepEvent(ev term.InputEvent) StepResult {
	var res StepResult

	switch ev.Kind {
	case term.EventMouse:
		m := ev.Mouse
		switch m.Action {
		case term.MouseActionMotion:
			hit := c.HitTest(m.X, m.Y)
			newID, newTip := "", ""
			if hit != nil {
				newID = hit.ID
				newTip = hit.Tooltip
			}
			if newID != c.hoveredID {
				c.hoveredID = newID
				c.hoveredTip = newTip
				res.Redraw = true
			}
			return res

		case term.MouseActionPress:
			hit := c.HitTest(m.X, m.Y)
			if hit == nil {
				// Clicking empty background STILL returns focus to `agy` prompt!
				if c.callerPaneID != "" {
					_ = c.paneCtl.RefocusCallerPane(c.callerPaneID)
					res.RefocusedPane = c.callerPaneID
				}
				return res
			}
			uri := hit.ActionURI
			if m.Button == term.MouseButtonRight || m.Shift {
				uri = firstNonEmpty(hit.RightURI, hit.ActionURI)
			}
			if uri == "" {
				return res
			}
			return c.executeURI(uri)

		case term.MouseActionWheelUp:
			if c.snap != nil && c.snap.UI.OpenDrawer != "" && c.snap.UI.OpenDrawer != core.DrawerNone {
				if c.drawerScroll > 0 {
					c.drawerScroll--
					res.Redraw = true
				}
				return res
			}
			if hit := c.HitTest(m.X, m.Y); hit != nil && strings.Contains(hit.ID, "preset") {
				return c.executeURI(hudURI(c.sessionID, "preset/next"))
			}

		case term.MouseActionWheelDown:
			if c.snap != nil && c.snap.UI.OpenDrawer != "" && c.snap.UI.OpenDrawer != core.DrawerNone {
				c.drawerScroll++
				res.Redraw = true
				return res
			}
			if hit := c.HitTest(m.X, m.Y); hit != nil && strings.Contains(hit.ID, "theme") {
				return c.executeURI(hudURI(c.sessionID, "theme/next"))
			}
		}

	case term.EventKey:
		k := ev.Key
		handled := false
		switch k.Code {
		case term.KeyCtrlC:
			res.Quit = true
			return res
		case term.KeyEsc:
			if c.snap != nil && c.snap.UI.OpenDrawer != "" && c.snap.UI.OpenDrawer != core.DrawerNone {
				return c.executeURI(hudURI(c.sessionID, "drawer/close"))
			}
			if c.callerPaneID != "" {
				_ = c.paneCtl.RefocusCallerPane(c.callerPaneID)
				res.RefocusedPane = c.callerPaneID
			}
			return res
		case term.KeyUp:
			handled = true
			if c.drawerScroll > 0 {
				c.drawerScroll--
				res.Redraw = true
			}
		case term.KeyDown:
			handled = true
			c.drawerScroll++
			res.Redraw = true
		case term.KeyRune:
			switch k.Rune {
			case 'q':
				handled = true
				res.Quit = true
			case 'p':
				return c.executeURI(hudURI(c.sessionID, "preset/next"))
			case 't':
				return c.executeURI(hudURI(c.sessionID, "theme/next"))
			case 'd':
				return c.executeURI(hudURI(c.sessionID, "dashboard/open"))
			case 'c':
				return c.executeURI(hudURI(c.sessionID, "clip/clear"))
			case 'u':
				if c.snap != nil && len(c.snap.Checkpoints) > 0 {
					last := c.snap.Checkpoints[len(c.snap.Checkpoints)-1]
					return c.executeURI(hudURI(c.sessionID, fmt.Sprintf("checkpoint/undo/%d", last.Turn)))
				}
			case 'x':
				if c.snap != nil && len(c.snap.StagedMedia) > 0 {
					last := c.snap.StagedMedia[len(c.snap.StagedMedia)-1]
					return c.executeURI(hudURI(c.sessionID, "stage/rm/"+firstNonEmpty(last.ID, "1")))
				}
			case '1', '2', '3', '4', '5', '6', '7', '8':
				idx := int(k.Rune - '1')
				if idx >= 0 && idx < len(core.AllDrawerKinds) {
					return c.executeURI(hudURI(c.sessionID, "drawer/toggle/"+string(core.AllDrawerKinds[idx])))
				}
			}
		}
		if !handled && c.callerPaneID != "" {
			_ = c.paneCtl.RefocusCallerPane(c.callerPaneID)
			res.RefocusedPane = c.callerPaneID
		}
	}

	return res
}

func (c *Controller) executeURI(uri string) StepResult {
	var res StepResult
	res.ActionURI = uri
	actRes, err := c.dispatcher.Dispatch(uri)
	res.ActionResult = actRes
	if err == nil && actRes.Handled {
		if actRes.DrawerChanged {
			c.drawerScroll = 0
		}
		renderW := c.lastOutput.Width
		if renderW <= 0 {
			renderW = c.opts.Width
		}
		if renderW <= 0 {
			renderW = 120
		}
		c.ReloadSnapshot(renderW)
		// Render full unclipped frame first so DesiredPaneRows() adapts to exact line count!
		_ = c.RenderFrame(renderW, 0)
		res.ResizedToRows = c.SyncPaneHeight()
		res.Redraw = true
	}
	// Guarantee <2ms focus return to `agy`'s prompt pane on bare clicks!
	if (err != nil || actRes.RefocusNeeded) && c.callerPaneID != "" {
		_ = c.paneCtl.RefocusCallerPane(c.callerPaneID)
		res.RefocusedPane = c.callerPaneID
	}
	return res
}

// RenderOnce executes a deterministic single-frame render (used by `--once` and tests).
func RenderOnce(opts Options) (core.RenderOutput, error) {
	opts.Once = true
	ctl := NewController(opts)
	w := opts.Width
	if w <= 0 {
		w, _, _ = term.GetWinSize(int(os.Stdout.Fd()))
	}
	out := ctl.RenderFrame(w, opts.Height)
	return out, nil
}

// Run launches the interactive companion dock in its own PTY with SGR mouse + hover tracking,
// DEC 2026 tear-free rendering, 0%-CPU idle kqueue/inotify sleep, and 10 FPS active spinner.
func Run(ctx context.Context, opts Options) error {
	if opts.Once {
		out, err := RenderOnce(opts)
		if err != nil {
			return err
		}
		w := opts.Out
		if w == nil {
			w = os.Stdout
		}
		_, err = fmt.Fprintln(w, out.Text)
		return err
	}

	in := opts.In
	if in == nil {
		in = os.Stdin
	}
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Register termination signals BEFORE enabling raw mode or alternate screen!
	sigCh := term.WatchTerminationSignals(ctx)

	var rawState *term.RawState
	var inFD = -1
	if f, ok := in.(*os.File); ok {
		inFD = int(f.Fd())
		if term.IsTerminal(inFD) {
			rs, err := term.EnableRawMode(inFD)
			if err == nil {
				rawState = rs
				defer func() { _ = rawState.Restore() }()
			}
		}
	}
	outFD := -1
	if f, ok := out.(*os.File); ok {
		outFD = int(f.Fd())
	}

	scr := term.NewScreen(out)
	// Note: dock runs in a 2..14 row split pane, so use altScreen=true for crisp clean redraws!
	if err := scr.Enter(true, true, true); err != nil {
		return err
	}
	defer func() { _ = scr.Cleanup() }()

	ctl := NewController(opts)
	activeMarkedSession := ctl.sessionID
	markDockLifecycle(activeMarkedSession, ctl.callerPaneID, ctl.dockPaneID, true)
	defer func() {
		markDockLifecycle(activeMarkedSession, ctl.callerPaneID, ctl.dockPaneID, false)
	}()

	getViewport := func() (int, int) {
		if opts.Width > 0 && opts.Height > 0 {
			return opts.Width, opts.Height
		}
		if outFD >= 0 {
			ws := term.GetTerminalSize(outFD)
			w, h := ws.Cols, ws.Rows
			if opts.Width > 0 {
				w = opts.Width
			}
			if opts.Height > 0 {
				h = opts.Height
			}
			return w, h
		}
		return max(80, opts.Width), max(ctl.DesiredPaneRows(), opts.Height)
	}

	cols, rows := getViewport()
	ctl.ReloadSnapshot(cols)
	frame := ctl.RenderFrame(cols, 0)
	if resized := ctl.SyncPaneHeight(); resized > 0 && opts.Height <= 0 {
		rows = resized
	}
	if rows > 0 && len(frame.Lines) > rows {
		frame = ctl.RenderFrame(cols, rows)
	}
	_ = scr.RenderLinesSync(frame.Lines, cols, rows)

	inputCh := term.StartInputReader(ctx, in)
	resizeCh := term.WatchResize(ctx)
	watchPaths := []string{
		core.SessionStateDir(),
		core.CacheDir(),
		core.StagedMediaDir(ctl.sessionID),
	}
	if ctl.wrapID != "" {
		watchPaths = append(watchPaths, core.WrapSessionPointerPath(ctl.wrapID))
	}
	watchCh, _ := term.WatchPaths(ctx, watchPaths...)

	var spinnerTicker *time.Ticker
	var tickCh <-chan time.Time
	syncTicker := func() {
		if ctl.IsAnimating() {
			if spinnerTicker == nil {
				spinnerTicker = time.NewTicker(100 * time.Millisecond) // 10 FPS
				tickCh = spinnerTicker.C
			}
		} else if spinnerTicker != nil {
			spinnerTicker.Stop()
			spinnerTicker = nil
			tickCh = nil // 0.0% CPU sleep!
		}
	}
	defer func() {
		if spinnerTicker != nil {
			spinnerTicker.Stop()
		}
	}()
	syncTicker()

	redraw := func() {
		cols, rows = getViewport()
		f := ctl.RenderFrame(cols, 0)
		if resized := ctl.SyncPaneHeight(); resized > 0 && opts.Height <= 0 {
			rows = resized
		}
		if rows > 0 && len(f.Lines) > rows {
			f = ctl.RenderFrame(cols, rows)
		}
		_ = scr.RenderLinesSync(f.Lines, cols, rows)
		syncTicker()
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-sigCh:
			return nil
		case <-resizeCh:
			redraw()
		case _, ok := <-watchCh:
			if !ok {
				watchCh = nil
				continue
			}
			cols, rows = getViewport()
			ctl.ReloadSnapshot(cols)
			if ctl.sessionID != "" && ctl.sessionID != activeMarkedSession {
				markDockLifecycle(activeMarkedSession, ctl.callerPaneID, ctl.dockPaneID, false)
				activeMarkedSession = ctl.sessionID
				markDockLifecycle(activeMarkedSession, ctl.callerPaneID, ctl.dockPaneID, true)
			}
			redraw()
		case <-tickCh:
			ctl.Tick()
			redraw()
		case ev, ok := <-inputCh:
			if !ok {
				return nil
			}
			sr := ctl.StepEvent(ev)
			if sr.Quit {
				return nil
			}
			if sr.Redraw {
				redraw()
			}
		}
	}
}

// RunCLI parses `antigravity-hud dock` flags (`--once`, `--spawn`, `--toggle`, `--session`, `--wrap-id`, `--cwd`, `--width`, `--drawer`)
// and runs or spawns the companion dock.
func RunCLI(ctx context.Context, args []string, base Options) error {
	fs := flag.NewFlagSet("dock", flag.ContinueOnError)
	once := fs.Bool("once", base.Once, "Render one dock frame to stdout and exit")
	spawn := fs.Bool("spawn", false, "Spawn companion dock split pane in tmux/WezTerm/Kitty/Zellij")
	toggle := fs.Bool("toggle", false, "Toggle companion dock split pane open/closed")
	session := fs.String("session", base.SessionID, "Conversation/session ID to attach")
	wrapID := fs.String("wrap-id", base.WrapID, "Per-window wrap session isolation ID")
	cwd := fs.String("cwd", base.InitialCWD, "Initial working directory for a newly wrapped window")
	callerPane := fs.String("caller-pane", base.CallerPaneID, "Caller agy pane ID for <2ms auto-refocus")
	width := fs.Int("width", base.Width, "Explicit viewport width override")
	rows := fs.Int("rows", base.CollapsedRows, "Initial collapsed dock height in rows")
	drawer := fs.String("drawer", string(base.InitialDrawer), "Initial open drawer kind")
	if err := fs.Parse(args); err != nil {
		return err
	}

	base.Once = *once
	base.SessionID = *session
	base.WrapID = firstNonEmpty(*wrapID, os.Getenv("AGY_HUD_WRAP_ID"))
	base.InitialCWD = strings.TrimSpace(*cwd)
	base.CallerPaneID = *callerPane
	base.Width = *width
	if *rows > 0 {
		base.CollapsedRows = *rows
	}
	if *drawer != "" {
		base.InitialDrawer = core.DrawerKind(*drawer)
	}

	if *spawn || *toggle {
		ctl := base.PaneCtl
		if ctl == nil {
			ctl = term.DefaultPaneController()
		}
		sid := actions.ResolveSessionID(base.SessionID)
		var res *term.DockSpawnResult
		var err error
		if *toggle {
			res, err = ctl.SpawnOrToggleDock(base.ActionDeps.BinPath, sid, max(1, base.CollapsedRows))
		} else {
			res, err = ctl.SpawnDockSplit(base.ActionDeps.BinPath, sid, max(1, base.CollapsedRows))
		}
		if err != nil {
			return err
		}
		out := base.Out
		if out == nil {
			out = os.Stdout
		}
		_, _ = fmt.Fprintf(out, "dock %s (%s pane %s)\n", res.Action, res.Multiplexer, res.DockPaneID)
		return nil
	}

	return Run(ctx, base)
}

func markDockLifecycle(convID, callerPaneID, dockPaneID string, active bool) {
	p := core.SessionStatePath(convID)
	ui, _ := core.ReadJSONOptional(p, core.SessionUIState{})
	ui.ConversationID = convID
	ui.DockActive = active
	if active {
		ui.DockPID = os.Getpid()
		if callerPaneID != "" {
			ui.AgyPaneID = callerPaneID
		}
		if dockPaneID != "" {
			ui.DockPaneID = dockPaneID
		}
	} else {
		ui.DockPID = 0
	}
	ui.UpdatedAt = time.Now().UTC()
	_ = core.WriteJSONAtomic(p, ui)
}

func hydrateSnapshotFromDisk(convID string, width int) *core.HudSnapshot {
	var snap core.HudSnapshot
	if err := core.ReadJSONSafe(core.SnapshotCachePath(convID), &snap); err != nil {
		snap = core.HudSnapshot{
			GeneratedAt:    time.Now().UTC(),
			ConversationID: convID,
			SessionID:      convID,
			Config:         core.DefaultConfig(),
		}
	}
	if userCfg, ok := core.ReadJSONOptional(core.PrimaryUserConfigPath(), snap.Config); ok {
		snap.Config = userCfg
	}
	if ui, ok := core.ReadJSONOptional(core.SessionStatePath(convID), snap.UI); ok {
		snap.UI = ui
		if ui.ActivePreset != "" {
			snap.Config = core.ApplyPreset(snap.Config, ui.ActivePreset)
		}
		if ui.ActiveTheme != "" {
			snap.Config.Theme = ui.ActiveTheme
		}
	}
	if staged := readStagedManifest(convID); staged != nil {
		snap.StagedMedia = staged
	}
	if snap.Config.Display.ShowClipboard {
		if clip, ok := core.ReadJSONOptional(core.ClipboardCachePath(), core.ClipboardMedia{}); ok {
			snap.Clipboard = &clip
		}
	} else {
		snap.Clipboard = nil
	}
	if !snap.Config.Display.ShowRecentScreenshots {
		snap.RecentScreenshot = nil
	}
	if checkpoints := readCheckpointsLog(convID); len(checkpoints) > 0 {
		snap.Checkpoints = checkpoints
	}
	snap.TerminalWidth = width
	return &snap
}

func readWrapPointer(wrapID string) (core.LatestSessionPointer, bool) {
	ptr, ok := core.ReadJSONOptional(core.WrapSessionPointerPath(wrapID), core.LatestSessionPointer{})
	if !ok || (strings.TrimSpace(ptr.ConversationID) == "" && strings.TrimSpace(ptr.SessionID) == "") {
		return core.LatestSessionPointer{}, false
	}
	return ptr, true
}

func synthesizeInitialWrapSnapshot(sessionID, initialCWD string, width int) *core.HudSnapshot {
	cfg := core.DefaultConfig()
	if userCfg, ok := core.ReadJSONOptional(core.PrimaryUserConfigPath(), cfg); ok {
		cfg = userCfg
	}
	ui := core.SessionUIState{
		ConversationID: sessionID,
		OpenDrawer:     core.DrawerNone,
		DockActive:     true,
		UpdatedAt:      time.Now().UTC(),
	}
	if persistedUI, ok := core.ReadJSONOptional(core.SessionStatePath(sessionID), ui); ok {
		ui = persistedUI
		ui.DockActive = true
		if ui.ActivePreset != "" {
			cfg = core.ApplyPreset(cfg, ui.ActivePreset)
		}
		if ui.ActiveTheme != "" {
			cfg.Theme = ui.ActiveTheme
		}
	}

	cwd := strings.TrimSpace(initialCWD)
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil {
			cwd = wd
		}
	}

	status := &core.StatusLineData{
		CWD:            cwd,
		SessionID:      sessionID,
		ConversationID: sessionID,
		Model: &core.StatusLineModelInfo{
			DisplayName: "Antigravity",
		},
		TerminalWidth: width,
	}
	if cwd != "" {
		status.Workspace = &core.StatusLineWorkspace{
			CurrentDir: cwd,
			ProjectDir: cwd,
		}
	}

	var gitSummary core.GitSummary
	if repoRoot, branch := readGitBranchFromDir(cwd); branch != "" {
		gitSummary = core.GitSummary{
			Available: true,
			VCSType:   "git",
			RepoRoot:  repoRoot,
			Branch:    branch,
		}
		status.VCS = &core.StatusLineVCS{
			Type:   "git",
			Branch: branch,
		}
	}

	return &core.HudSnapshot{
		GeneratedAt:    time.Now().UTC(),
		SessionID:      sessionID,
		ConversationID: sessionID,
		TerminalWidth:  width,
		Status:         status,
		Config:         cfg,
		Git:            gitSummary,
		UI:             ui,
	}
}

func readGitBranchFromDir(dir string) (repoRoot, branch string) {
	cur := strings.TrimSpace(dir)
	if cur == "" {
		return "", ""
	}
	cur = filepath.Clean(cur)
	for i := 0; i < 32; i++ {
		gitEntry := filepath.Join(cur, ".git")
		info, err := os.Stat(gitEntry)
		if err == nil {
			gitDir := gitEntry
			if !info.IsDir() {
				if raw, rerr := os.ReadFile(gitEntry); rerr == nil {
					line := strings.TrimSpace(string(raw))
					if strings.HasPrefix(line, "gitdir:") {
						target := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
						if !filepath.IsAbs(target) {
							target = filepath.Join(cur, target)
						}
						gitDir = filepath.Clean(target)
					}
				}
			}
			if headBytes, herr := os.ReadFile(filepath.Join(gitDir, "HEAD")); herr == nil {
				head := strings.TrimSpace(string(headBytes))
				if strings.HasPrefix(head, "ref: refs/heads/") {
					return cur, strings.TrimSpace(strings.TrimPrefix(head, "ref: refs/heads/"))
				}
				if strings.HasPrefix(head, "ref:") {
					ref := strings.TrimSpace(strings.TrimPrefix(head, "ref:"))
					return cur, filepath.Base(ref)
				}
				if len(head) >= 7 {
					return cur, head[:7]
				}
			}
			return cur, ""
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return "", ""
}

func clampRows(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func readStagedManifest(convID string) []core.StagedMediaItem {
	var raw json.RawMessage
	if err := core.ReadJSONSafe(core.StagedManifestPath(convID), &raw); err != nil || len(raw) == 0 {
		return nil
	}
	if strings.HasPrefix(strings.TrimSpace(string(raw)), "[") {
		var items []core.StagedMediaItem
		_ = json.Unmarshal(raw, &items)
		return items
	}
	var env struct {
		Items []core.StagedMediaItem `json:"items"`
	}
	if err := json.Unmarshal(raw, &env); err == nil {
		return env.Items
	}
	return nil
}

func readCheckpointsLog(convID string) []core.CheckpointEntry {
	raw, err := os.ReadFile(core.CheckpointsLogPath(convID))
	if err != nil || len(raw) == 0 {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	var out []core.CheckpointEntry
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		var cp core.CheckpointEntry
		if json.Unmarshal([]byte(ln), &cp) == nil {
			out = append(out, cp)
		}
	}
	return out
}
