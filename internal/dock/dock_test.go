package dock

import (
	"bytes"; "context"; "fmt"; "io"; "os"; "path/filepath"; "strings"; "sync/atomic"; "testing"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/render"; "github.com/redpeak5421/antigravity-hud/internal/term"
)

func TestDockAll(t *testing.T) {
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("NO_COLOR", ""); t.Setenv("COLORTERM", "truecolor"); t.Setenv("AGY_HUD_WRAP_ID", "")
	const cid = "conv-dock"; used := 72.5
	seed := core.HudSnapshot{
		GeneratedAt: time.Now().UTC(), ConversationID: cid, SessionID: cid, Config: core.DefaultConfig(),
		Status:      &core.StatusLineData{ConversationID: cid, AgentState: core.AgentStateIdle, Model: &core.StatusLineModelInfo{ID: "gemini-3.1-pro", DisplayName: "Gemini 3.1 Pro", Effort: "high"}, ContextWindow: &core.StatusLineContext{TotalInputTokens: 130000, TotalOutputTokens: 15000, ContextWindowSize: 200000, UsedPercentage: &used}, Workspace: &core.StatusLineWorkspace{ProjectDir: "/Users/dev/antigravity-hud"}},
		Git:         core.GitSummary{Available: true, Branch: "feat/hud", Dirty: true, AddedLines: 140, ModifiedPaths: []core.GitFileChange{{Path: "internal/dock/dock.go", Status: "M", Added: 90, Deleted: 4}}},
		StagedMedia: []core.StagedMediaItem{{ID: "att-1", Index: 1, Name: "bug.png", Width: 1920, Height: 1080, Bytes: 409600, EstTokens: 765}},
	}
	_ = core.WriteJSONCompactAtomic(core.SnapshotCachePath(cid), seed); _ = core.WriteJSONAtomic(core.StagedManifestPath(cid), seed.StagedMedia)
	var muxCalls []string
	pc := &term.PaneController{
		EnvLookup: func(k string) string { return map[string]string{"TMUX": "/tmp/tmux,1,0", "AGY_PANE_ID": "%1", "HUD_DOCK_PANE_ID": "%8"}[k] },
		Runner:    func(_ context.Context, n string, a ...string) (string, error) { muxCalls = append(muxCalls, n+" "+strings.Join(a, " ")); return "", nil },
	}
	ctl := NewController(Options{SessionID: cid, CallerPaneID: "%1", DockPaneID: "%8", Width: 130, ExpandedRows: 12, PaneCtl: pc})
	if ctl.IsAnimating() { t.Fatal("idle should not animate") }
	out := ctl.RenderFrame(130, 0)
	findR := func(o core.RenderOutput, sub string) core.Rect { for _, r := range o.Rects { if strings.Contains(r.ID, sub) { return r } }; t.Fatalf("rect %q not found", sub); return core.Rect{} }
	ctxR := findR(out, "context")
	if sr := ctl.StepEvent(term.InputEvent{Kind: term.EventMouse, Mouse: term.MouseEvent{X: ctxR.X + 1, Y: ctxR.Y, Action: term.MouseActionMotion}}); !sr.Redraw || ctl.HoveredID() != ctxR.ID { t.Fatalf("hover: %+v", sr) }
	if hov := ctl.RenderFrame(130, 0); !strings.Contains(hov.Text, "ℹ") || strings.Contains(hov.Text, "\x1b[48;") || strings.Contains(hov.Text, "\x1b[7") || strings.Contains(hov.Text, "\x1b]8;") { t.Fatalf("hover pure-fg/osc8 fail: %q", hov.Text) }
	if sr := ctl.StepEvent(term.InputEvent{Kind: term.EventMouse, Mouse: term.MouseEvent{X: ctxR.X + 1, Y: ctxR.Y, Button: term.MouseButtonLeft, Action: term.MouseActionPress}}); sr.ResizedToRows < 5 || sr.RefocusedPane != "%1" { t.Fatalf("open drawer: %+v", sr) }
	closeR := findR(ctl.RenderFrame(130, 14), "drawer.close")
	if sr := ctl.StepEvent(term.InputEvent{Kind: term.EventMouse, Mouse: term.MouseEvent{X: closeR.X, Y: closeR.Y, Button: term.MouseButtonLeft, Action: term.MouseActionPress}}); sr.ResizedToRows > 4 || sr.RefocusedPane != "%1" { t.Fatalf("close drawer: %+v", sr) }
	if sr := ctl.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'a'}}); sr.RefocusedPane != "%1" { t.Fatalf("unhandled key: %+v", sr) }
	if sr := ctl.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'q'}}); !sr.Quit || sr.RefocusedPane != "" { t.Fatalf("quit: %+v", sr) }
	for _, th := range core.BuiltInThemes {
		s2 := seed; s2.Config.Theme, s2.Config.OSC8Actions, s2.UI.DockActive = th, true, true
		if b := DefaultRenderBar(&s2, 0); strings.Contains(b.Text, "\x1b[48;") || strings.Contains(b.Text, "\x1b[7") || strings.Contains(b.Text, "\x1b]8;") { t.Fatalf("bar theme %s", th) }
		for _, dk := range core.AllDrawerKinds { if d := DefaultRenderDrawer(&s2, dk, 130, 0); strings.Contains(d.Text, "\x1b[48;") || strings.Contains(d.Text, "\x1b[7") || strings.Contains(d.Text, "\x1b]8;") { t.Fatalf("drawer %s/%s", th, dk) } }
	}
	var buf bytes.Buffer
	if err := RunCLI(context.Background(), []string{"--once", "--session", cid, "--width", "120", "--drawer", "git"}, Options{Out: &buf, RenderFunc: render.Render, DrawerRenderFunc: render.RenderDrawer}); err != nil || !strings.Contains(buf.String(), "Git") { t.Fatalf("--once: %v %s", err, buf.String()) }
	wDir := filepath.Join(tmp, "repo"); _ = os.MkdirAll(filepath.Join(wDir, ".git"), 0o700); _ = os.WriteFile(filepath.Join(wDir, ".git", "HEAD"), []byte("ref: refs/heads/feat/w\n"), 0o600)
	if wc := NewController(Options{WrapID: "w1", InitialCWD: wDir, Width: 120}); wc.Snapshot().Git.Branch != "feat/w" { t.Fatalf("wrap branch=%q", wc.Snapshot().Git.Branch) }
	liveBin, pidF := filepath.Join(tmp, "hud-bin"), filepath.Join(core.SessionStateDir(), fmt.Sprintf("dock-%d.pid", os.Getpid()))
	_ = os.WriteFile(liveBin, []byte("#!/bin/sh\necho v1\n"), 0o755); inR, inW := io.Pipe(); defer inW.Close(); var execd atomic.Value; done := make(chan error, 1)
	go func() { done <- Run(context.Background(), Options{SessionID: cid, Width: 100, Height: 3, In: inR, Out: io.Discard, LiveBinaryPath: liveBin, BinaryCheckInterval: 15 * time.Millisecond, ExecSelf: func(bin string, argv, envv []string) error { if len(argv) > 0 && len(envv) > 0 { execd.Store(bin) }; return nil }}) }()
	for dl := time.Now().Add(2 * time.Second); time.Now().Before(dl); time.Sleep(10 * time.Millisecond) { if _, err := os.Stat(pidF); err == nil { break } }
	if _, err := os.Stat(pidF); err != nil { t.Fatalf("dock pidfile missing: %v", err) }
	_ = os.WriteFile(liveBin, []byte("not-a-bin"), 0o755); time.Sleep(45 * time.Millisecond); if execd.Load() != nil { t.Fatal("corrupt binary triggered ExecSelf") }
	_ = os.WriteFile(liveBin, []byte("#!/bin/sh\necho v2-upgraded\n"), 0o755); now := time.Now().Add(2 * time.Second); _ = os.Chtimes(liveBin, now, now)
	select { case err := <-done: if err != nil || execd.Load() != liveBin { t.Fatalf("hot-reload err=%v execd=%v", err, execd.Load()) }; case <-time.After(3 * time.Second): t.Fatal("dock hot-reload timeout") }
	if _, err := os.Stat(pidF); !os.IsNotExist(err) { t.Fatal("dock pidfile not removed on exit") }
}

func TestDockHoverExistingUnderlineDragAndRightURI(t *testing.T) {
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("NO_COLOR", ""); t.Setenv("COLORTERM", "truecolor")
	ctl := NewController(Options{
		SessionID: "conv-dock-hov", Width: 80,
		RenderFunc: func(*core.HudSnapshot) core.RenderOutput {
			// Line 0 already has \x1b[4m on "[Tab1]" while "[Btn2]" and "[Right]" are separate rects on the same line
			ln := "\x1b[4m[Tab1]\x1b[24m  [Btn2]  [Right]  [Static]"
			return core.RenderOutput{
				Lines: []string{ln}, Text: ln, Width: 80,
				Rects: []core.Rect{
					{X: 0, Y: 0, W: 6, H: 1, ID: "tab.1", ActionURI: "agy-hud://drawer/toggle/quota"},
					{X: 8, Y: 0, W: 6, H: 1, ID: "btn.2", ActionURI: "agy-hud://preset/next"},
					{X: 16, Y: 0, W: 7, H: 1, ID: "btn.right", RightURI: "agy-hud://copy?text=ok"},
					{X: 25, Y: 0, W: 8, H: 1, ID: "static.only"},
				},
			}
		},
	})
	_ = ctl.RenderFrame(80, 0)
	// HitTest ignores non-clickable rect and matches RightURI-only rect
	if h := ctl.HitTest(27, 0); h != nil { t.Fatalf("non-clickable rect matched HitTest: %+v", h) }
	if h := ctl.HitTest(18, 0); h == nil || h.ID != "btn.right" { t.Fatalf("RightURI-only rect missed HitTest: %+v", h) }

	// Windows SGR lowercase 'm' hover over btn.2 (X=9 -> col 10, Y=0 -> row 1) underlines [Btn2] even though [Tab1] already has \x1b[4m!
	evs := term.ParseAll([]byte("\x1b[<35;10;1m"))
	if len(evs) != 1 || evs[0].Mouse.Action != term.MouseActionMotion { t.Fatalf("win hover parse=%+v", evs) }
	if sr := ctl.StepEvent(evs[0]); !sr.Redraw || ctl.HoveredID() != "btn.2" { t.Fatalf("hover step=%+v id=%q", sr, ctl.HoveredID()) }
	out := ctl.RenderFrame(80, 0)
	if !strings.Contains(out.Lines[0], "\x1b[4m[Btn2]\x1b[24m") {
		t.Fatalf("expected [Btn2] underlined despite existing \\x1b[4m on line: %q", out.Lines[0])
	}

	// MouseActionDrag over RightURI-only rect updates hoveredID and underlines [Right]
	if sr := ctl.StepEvent(term.InputEvent{Kind: term.EventMouse, Mouse: term.MouseEvent{X: 18, Y: 0, Button: term.MouseButtonLeft, Action: term.MouseActionDrag}}); !sr.Redraw || ctl.HoveredID() != "btn.right" {
		t.Fatalf("drag step=%+v id=%q", sr, ctl.HoveredID())
	}
	out2 := ctl.RenderFrame(80, 0)
	if !strings.Contains(out2.Lines[0], "\x1b[4m[Right]\x1b[24m") {
		t.Fatalf("expected RightURI-only [Right] underlined: %q", out2.Lines[0])
	}
}

func BenchmarkDockRenderFrame(b *testing.B) {
	used := 68.4
	snap := core.HudSnapshot{
		GeneratedAt: time.Now().UTC(), ConversationID: "conv-dock-bench", SessionID: "conv-dock-bench", Config: core.DefaultConfig(),
		Status: &core.StatusLineData{ConversationID: "conv-dock-bench", Model: &core.StatusLineModelInfo{ID: "gemini-3.1-pro", DisplayName: "Gemini 3.1 Pro", Effort: "high"}, ContextWindow: &core.StatusLineContext{TotalInputTokens: 92000, TotalOutputTokens: 12000, ContextWindowSize: 200000, UsedPercentage: &used}, Workspace: &core.StatusLineWorkspace{ProjectDir: "/Users/dev/antigravity-hud"}},
		Git:    core.GitSummary{Available: true, Branch: "swarm/tui", Dirty: true, AddedLines: 120}, UI: core.SessionUIState{OpenDrawer: core.DrawerContext},
	}
	ctl := NewController(Options{SessionID: "conv-dock-bench", Width: 130, SnapshotLoader: func(string, int) (*core.HudSnapshot, error) { cp := snap; return &cp, nil }})
	b.ReportAllocs(); b.ResetTimer()
	for i := 0; i < b.N; i++ { if len(ctl.RenderFrame(130, 12).Lines) == 0 { b.Fatal("empty") } }
}
