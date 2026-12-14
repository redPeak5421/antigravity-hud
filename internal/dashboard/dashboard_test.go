package dashboard

import (
	"bytes"; "context"; "fmt"; "image"; "image/color"; "image/png"; "os"; "path/filepath"; "strings"; "testing"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/term"
)

func makePNG(t testing.TB, dir, name string, w, h int) string {
	t.Helper(); p := filepath.Join(dir, name); img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h { for x := range w { img.SetRGBA(x, y, color.RGBA{R: uint8(x * 2), G: uint8(y * 2), B: 180, A: 255}) } }
	f, err := os.Create(p); if err != nil { t.Fatal(err) }; if err := png.Encode(f, img); err != nil { t.Fatal(err) }; _ = f.Close(); return p
}

func benchSnap() core.HudSnapshot {
	used := 68.4; f32 := func(v float32) *float32 { return &v }; i64 := func(v int64) *int64 { return &v }
	return core.HudSnapshot{
		GeneratedAt: time.Now().UTC(), ConversationID: "conv-bench", SessionID: "conv-bench", Config: core.DefaultConfig(),
		Status: &core.StatusLineData{
			ConversationID: "conv-bench", AgentState: core.AgentStateWorking, PlanTier: "Google AI Ultra",
			Model:         &core.StatusLineModelInfo{ID: "gemini-3.1-pro", DisplayName: "Gemini 3.1 Pro", Effort: "high"},
			ContextWindow: &core.StatusLineContext{TotalInputTokens: 92000, TotalOutputTokens: 12000, ContextWindowSize: 200000, UsedPercentage: &used},
			Quota:         map[string]core.StatusLineQuotaBucket{"gemini-5h": {RemainingFraction: f32(0.92), ResetInSeconds: i64(9420)}, "gemini-weekly": {RemainingFraction: f32(0.68), ResetInSeconds: i64(459780)}},
		},
		Swarm: core.SwarmSummary{Active: true, Title: "bench-swarm", WorkingCount: 2, Workers: []core.SwarmWorkerStatus{{Name: "tui", State: "working", Model: "Gemini 3.1 Pro", Task: "Optimize TUI", ConversationID: "w1"}, {Name: "render", State: "working", Model: "Gemini 3.1 Pro", Task: "Optimize render", ConversationID: "w2"}}},
		Git:   core.GitSummary{Available: true, Branch: "swarm/tui", AddedLines: 200, ModifiedPaths: []core.GitFileChange{{Path: "internal/dashboard/render.go", Status: "M", Added: 100, Deleted: 50}}},
	}
}

func TestDashboardAll(t *testing.T) {
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("NO_COLOR", ""); t.Setenv("COLORTERM", "truecolor")
	img1, img2 := makePNG(t, tmp, "a.png", 32, 32), makePNG(t, tmp, "b.png", 32, 32)
	snap := benchSnap()
	snap.StagedMedia = []core.StagedMediaItem{{ID: "m1", Index: 1, Name: "a.png", Path: img1, Width: 32, Height: 32, Bytes: 400, EstTokens: 85}, {ID: "m2", Index: 2, Name: "b.png", Path: img2, Width: 32, Height: 32, Bytes: 400, EstTokens: 85}}
	_ = core.WriteJSONCompactAtomic(core.SnapshotCachePath(snap.ConversationID), snap)
	other := core.HudSnapshot{GeneratedAt: time.Now().UTC(), ConversationID: "other-sess", SessionID: "other-sess", Status: &core.StatusLineData{ConversationID: "other-sess", Workspace: &core.StatusLineWorkspace{ProjectDir: "/tmp/other-proj"}}}
	_ = core.WriteJSONCompactAtomic(core.SnapshotCachePath("other-sess"), other)

	for _, lang := range []string{"en", "zh-CN", "zh-TW", "ja", "ko", "es", "fr", "de"} {
		s := snap; s.Config.Language = lang; st := NewState(Options{SessionID: s.ConversationID, Snapshot: &s})
		for tab := 1; tab <= 4; tab++ {
			st.ActiveTab = tab
			for _, w := range []int{76, 128} {
				out := RenderFrame(st, w, 30)
				if len(out.Lines) != 30 { t.Fatalf("lang=%s tab=%d w=%d lines=%d", lang, tab, w, len(out.Lines)) }
				if tab != 3 && (strings.Contains(out.Text, "\x1b[48;") || strings.Contains(out.Text, "\x1b[7")) { t.Fatalf("bg/rev SGR lang=%s tab=%d", lang, tab) }
				if tab == 1 && strings.Contains(out.Text, "other-sess") { t.Fatal("Tab 1 leaked other workspace session") }
				if tab == 4 && lang == "en" && w == 128 && !strings.Contains(RenderFrame(st, w, 52).Text, "other-sess") { t.Fatal("Tab 4 missing global session") }
			}
		}
	}

	st := NewState(Options{SessionID: snap.ConversationID, Snapshot: &snap}); st.ActiveTab = 3; _ = RenderFrame(st, 120, 32)
	if lines, err := RenderHalfBlockPreview(img1, 20, 10); err != nil || len(lines) == 0 || !strings.Contains(lines[0], "\x1b[38;2;") || !strings.ContainsAny(lines[0], "▀▄▌▐▘▝▖▗▞▚▛▜▙▟█") { t.Fatalf("preview: %v %d", err, len(lines)) }
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'v'}})
	if !st.MediaZoomOpen { t.Fatal("lightbox did not open") }
	if lb := RenderFrame(st, 120, 32); !strings.Contains(lb.Text, "\x1b[38;2;") || !strings.ContainsAny(lb.Text, "▀▄▌▐▘▝▖▗▞▚▛▜▙▟█") { t.Fatal("lightbox missing 24-bit block preview") }
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRight}}); if st.SelectedMedia != 1 { t.Fatalf("lightbox idx=%d", st.SelectedMedia) }
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyEsc}}); if st.MediaZoomOpen { t.Fatal("lightbox did not close") }

	origPreset, origTheme := st.Snap.Config.Preset, st.Snap.Config.Theme
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'p'}})
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 't'}})
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'g'}})
	if st.Snap.Config.Preset == origPreset || st.Snap.Config.Theme == origTheme { t.Fatalf("shortcuts failed: %v %v", st.Snap.Config.Preset, st.Snap.Config.Theme) }
	st.ActiveTab = 4; _ = RenderFrame(st, 120, 28)
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyDown}})
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'q'}}); if !st.QuitRequested { t.Fatal("q should quit") }
	var buf bytes.Buffer
	if err := RunCLI(context.Background(), []string{"--dump-tab", "2", "--session", snap.ConversationID, "--width", "110", "--height", "26"}, Options{Out: &buf}); err != nil || !strings.Contains(buf.String(), "68.4%") || !strings.Contains(buf.String(), "92.00%") { t.Fatalf("RunCLI --dump-tab: %v %q", err, buf.String()) }
	pr, pw, err := os.Pipe(); if err != nil { t.Fatal(err) }; defer pr.Close()
	t.Setenv("AGY_HUD_MODAL_CHILD", "1"); t.Setenv("COLUMNS", "88"); t.Setenv("LINES", "24"); buf.Reset()
	go func() { _, _ = pw.WriteString("2q"); _ = pw.Close() }()
	if err := Run(context.Background(), Options{SessionID: snap.ConversationID, In: pr, Out: &buf}); err != nil || !strings.Contains(buf.String(), "68.4%") || !strings.Contains(buf.String(), "\x1b[24;1H") || strings.Contains(buf.String(), "\x1b[25;1H") { t.Fatalf("modal child: %v", err) }
}

func TestDashboardHoverDragAndRightURI(t *testing.T) {
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("NO_COLOR", ""); t.Setenv("COLORTERM", "truecolor")
	snap := benchSnap()
	st := NewState(Options{SessionID: snap.ConversationID, Snapshot: &snap})
	out := RenderFrame(st, 120, 30)
	var tab2 core.Rect
	for _, r := range out.Rects { if r.ID == "tab:2" { tab2 = r; break } }
	if tab2.W == 0 { t.Fatal("tab:2 rect not found") }

	// Windows SGR lowercase 'm' hover motion over tab:2 updates HoveredID and underlines
	winEvs := term.ParseAll([]byte(fmt.Sprintf("\x1b[<35;%d;%dm", tab2.X+1, tab2.Y+1)))
	if len(winEvs) != 1 || winEvs[0].Mouse.Action != term.MouseActionMotion {
		t.Fatalf("expected motion from Windows SGR 'm': %+v", winEvs)
	}
	if !st.StepEvent(winEvs[0]) || st.HoveredID != "tab:2" {
		t.Fatalf("hover motion did not update HoveredID=%q", st.HoveredID)
	}
	hovOut := RenderFrame(st, 120, 30)
	if strings.Count(hovOut.Lines[tab2.Y], "\x1b[4m") <= strings.Count(out.Lines[tab2.Y], "\x1b[4m") {
		t.Fatalf("expected extra hover underline on hovered tab:2 line: before=%q after=%q", out.Lines[tab2.Y], hovOut.Lines[tab2.Y])
	}

	// MouseActionDrag also updates HoveredID
	var refR core.Rect
	for _, r := range hovOut.Rects { if r.ID == "btn:refresh" { refR = r; break } }
	if refR.W == 0 { t.Fatal("btn:refresh rect not found") }
	if !st.StepEvent(term.InputEvent{Kind: term.EventMouse, Mouse: term.MouseEvent{X: refR.X + 1, Y: refR.Y, Button: term.MouseButtonLeft, Action: term.MouseActionDrag}}) || st.HoveredID != "btn:refresh" {
		t.Fatalf("drag did not update HoveredID=%q", st.HoveredID)
	}

	// HitTest ignores non-clickable rects (empty ActionURI & RightURI) and matches RightURI-only rects
	st.LastOutput.Rects = []core.Rect{
		{X: 2, Y: 5, W: 10, H: 1, ID: "label.only"},
		{X: 15, Y: 5, W: 10, H: 1, ID: "right.only", RightURI: "agy-hud://copy?text=hi"},
	}
	if h := st.HitTest(4, 5); h != nil { t.Fatalf("non-clickable rect should not match HitTest: %+v", h) }
	if h := st.HitTest(17, 5); h == nil || h.ID != "right.only" { t.Fatalf("RightURI-only rect should match HitTest: %+v", h) }
}

func TestDashboardOpenMediaViewerCallback(t *testing.T) {
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("NO_COLOR", ""); t.Setenv("COLORTERM", "truecolor")
	img1 := makePNG(t, tmp, "a.png", 32, 32)
	snap := benchSnap()
	snap.StagedMedia = []core.StagedMediaItem{{ID: "m1", Index: 1, Name: "a.png", Path: img1, Width: 32, Height: 32, Bytes: 400, EstTokens: 85}}
	snap.Clipboard = &core.ClipboardMedia{HasImage: true, Name: "clipboard.png", Path: img1, Width: 32, Height: 32, Bytes: 400, EstTokens: 85}
	var calls [][2]string
	st := NewState(Options{
		SessionID: snap.ConversationID,
		Snapshot:  &snap,
		OpenMediaViewerFunc: func(sid, tid string) bool {
			calls = append(calls, [2]string{sid, tid})
			return true
		},
	})
	st.ActiveTab = TabGitMedia
	out := RenderFrame(st, 120, 32)
	if !strings.Contains(out.Text, "🔍") { t.Fatal("expected zoom button on Tab 3") }
	if !st.executeDashboardURI("dash://media/zoom/0") || st.MediaZoomOpen {
		t.Fatalf("dash://media/zoom/0 should delegate to OpenMediaViewerFunc: zoomOpen=%v", st.MediaZoomOpen)
	}
	if !st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'z'}}) || st.MediaZoomOpen {
		t.Fatalf("'z' should delegate to OpenMediaViewerFunc: zoomOpen=%v", st.MediaZoomOpen)
	}
	if !st.executeDashboardURI("dash://media/zoom_clip") || st.MediaZoomOpen {
		t.Fatalf("dash://media/zoom_clip should delegate to OpenMediaViewerFunc: zoomOpen=%v", st.MediaZoomOpen)
	}
	want := [][2]string{{snap.ConversationID, "m1"}, {snap.ConversationID, "m1"}, {snap.ConversationID, "clipboard"}}
	if len(calls) != len(want) { t.Fatalf("calls=%v want=%v", calls, want) }
	for i := range want {
		if calls[i] != want[i] { t.Fatalf("call[%d]=%v want=%v", i, calls[i], want[i]) }
	}
}

func BenchmarkDashboardRenderFrame(b *testing.B) {
	snap := benchSnap(); st := NewState(Options{SessionID: "conv-bench", Snapshot: &snap})
	b.ReportAllocs(); b.ResetTimer()
	for i := 0; i < b.N; i++ { st.ActiveTab = (i % 4) + 1; if len(RenderFrame(st, 128, 34).Lines) != 34 { b.Fatal("bad lines") } }
}

func BenchmarkRenderHalfBlockPreview(b *testing.B) {
	p := makePNG(b, b.TempDir(), "sample.png", 128, 128)
	b.ReportAllocs(); b.ResetTimer()
	for i := 0; i < b.N; i++ { if lines, err := RenderHalfBlockPreview(p, 40, 20); err != nil || len(lines) == 0 { b.Fatal(err) } }
}
