package term

import (
	"bytes"; "context"; "os"; "path/filepath"; "strings"; "testing"; "time"
)

func TestTermCore(t *testing.T) {
	evs, rem := ParseEvents([]byte("\x1b[<0;12;3M\x1b[<35;12;3M\x1b[<64;5;2M\x1b[<0;12;3m\x1b[113;1:1u\x1b[113;1:3u\x1b[27;5;99~\x1b[1;5A\x1bOAh中\x1b[<0;1"), false)
	if len(evs) != 10 || string(rem) != "\x1b[<0;1" { t.Fatalf("evs=%d rem=%q", len(evs), rem) }
	if evs[0].Mouse.Action != MouseActionPress || evs[0].Mouse.X != 11 || evs[1].Mouse.Action != MouseActionMotion || evs[2].Mouse.Action != MouseActionWheelUp || evs[3].Mouse.Action != MouseActionRelease { t.Fatalf("mouse=%+v", evs[:4]) }
	if evs[4].Key.Rune != 'q' || evs[5].Key.Code != KeyCtrlC || evs[6].Key.Code != KeyUp || !evs[6].Key.Ctrl || evs[7].Key.Code != KeyUp || evs[8].Key.Rune != 'h' || evs[9].Key.Rune != '中' { t.Fatalf("keys=%+v", evs[4:]) }
	if all := ParseAll([]byte("中\x1b")); len(all) != 2 || all[0].Key.Rune != '中' || all[1].Key.Code != KeyEsc { t.Fatalf("flush=%+v", all) }
	ctx, cancel := context.WithCancel(context.Background()); defer cancel()
	if ev := <-StartInputReader(ctx, strings.NewReader("\x1b[<0;4;2M")); ev.Kind != EventMouse || ev.Mouse.X != 3 { t.Fatalf("reader=%+v", ev) }
	in := "\x1b[38;2;56;189;248m中文\x1b[0m\x1b[38;2;0;24;212mAB\x1b[24mC\x1b[0mD"
	u := UnderlineCellSpan(in, 0, 7)
	if u != "\x1b[38;2;56;189;248m\x1b[4m中文\x1b[0m\x1b[4m\x1b[38;2;0;24;212mAB\x1b[24m\x1b[4mC\x1b[24m\x1b[0mD" || strings.Contains(u, "\x1b[48;") || strings.Contains(u, "\x1b[7") || StripANSI(u) != "中文ABCD" { t.Fatalf("underline=%q", u) }
	if HighlightCellSpan("abc", 1, 2, "") != "a\x1b[1;4mbc\x1b[22;24m" || VisibleWidth(PadRightANSI("中文", 6)) != 6 { t.Fatal("highlight/pad") }
	var sb bytes.Buffer; scr := NewScreen(&sb)
	if err := scr.Enter(true, true, true); err != nil { t.Fatal(err) }; if err := scr.RenderLinesSync([]string{"hi"}, 10, 2); err != nil { t.Fatal(err) }
	_ = scr.Cleanup(); _ = scr.Cleanup()
	if s := sb.String(); !strings.Contains(s, SeqSyncBegin) || !strings.Contains(s, SeqSyncEnd) || !strings.Contains(s, SeqAltScreenLeave) { t.Fatalf("screen=%q", s) }
	t.Setenv("TMUX", ""); t.Setenv("STY", ""); t.Setenv("TERM", "xterm-256color")
	if o := EncodeOSC52("ok"); !strings.HasPrefix(o, "\x1b]52;c;") { t.Fatalf("osc52=%q", o) }
	t.Setenv("TMUX", "/tmp/tmux"); t.Setenv("TERM", "screen-256color")
	if o := EncodeOSC52("ok"); !strings.HasPrefix(o, "\x1bPtmux;\x1b\x1b]52;c;") { t.Fatalf("tmux osc52=%q", o) }
	t.Setenv("TMUX", ""); t.Setenv("STY", "1234.pts-0")
	if o := EncodeOSC52("ok"); !strings.HasPrefix(o, "\x1bP\x1b]52;c;") || !strings.HasSuffix(o, "\x07\x1b\\") { t.Fatalf("screen osc52=%q", o) }
	if o := EncodeOSC52(strings.Repeat("a", 120)); strings.Count(o, "\x1bP") < 2 || !strings.HasSuffix(o, "\x1b\\") { t.Fatalf("screen chunked osc52=%q", o) }
	t.Setenv("STY", ""); t.Setenv("TERM", "xterm-256color")
	wslCmds := clipboardCmds("linux", func(k string) string { return map[string]string{"WSL_DISTRO_NAME": "Ubuntu"}[k] })
	hasClip := false; for _, c := range wslCmds { if c[0] == "clip.exe" { hasClip = true } }
	if !hasClip { t.Fatalf("wsl clipboardCmds=%v", wslCmds) }
	if cmds := clipboardCmds("linux", func(string) string { return "" }); len(cmds) != 3 || cmds[0][0] != "xclip" { t.Fatalf("linux clipboardCmds=%v", cmds) }
	if cmds := clipboardCmds("linux", func(k string) string { return map[string]string{"WAYLAND_DISPLAY": "wayland-0", "WSL_INTEROP": "/run/WSL/1"}[k] }); cmds[0][0] != "wl-copy" || cmds[3][0] != "clip.exe" { t.Fatalf("wsl+wayland=%v", cmds) }
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp)
	if IsSafePaneID(MuxTmux, "-t") || !IsSafePaneID(MuxTmux, "%5") || IsSafePaneID(MuxKitty, "abc") || !IsSafePaneID(MuxWezTerm, "12") { t.Fatal("safe pane id") }
	pc := &PaneController{
		EnvLookup: func(k string) string { return map[string]string{"TMUX": "/tmp/tmux,1,0", "TMUX_PANE": "%1"}[k] },
		Runner:    func(_ context.Context, _ string, _ ...string) (string, error) { return "%9", nil },
	}
	if res, err := pc.SpawnOrToggleDock("/bin/hud", "s1", 2); err != nil || res.Action != "spawned" || res.DockPaneID != "%9" { t.Fatalf("spawn=%+v %v", res, err) }
	if res, err := pc.SpawnOrToggleDock("/bin/hud", "s1", 2); err != nil || res.Action != "closed" { t.Fatalf("toggle=%+v %v", res, err) }
	if pc.ResizePaneDelta("%9", 10, 8) != nil || pc.RefocusCallerPane("%1") != nil || pc.OpenPopup("/bin/hud", "dashboard") != nil || pc.RefocusCallerPane("-bad") == nil { t.Fatal("mux ops") }
	f := filepath.Join(tmp, "watch.json"); wCh, err := WatchPaths(ctx, f); if err != nil { t.Fatal(err) }
	go func() { time.Sleep(30 * time.Millisecond); _ = os.WriteFile(f, []byte("{}"), 0o600) }()
	select { case <-wCh: case <-time.After(2 * time.Second): t.Fatal("watch timeout") }
	idleCtx, idleCancel := context.WithCancel(ctx); idleCh, err := WatchPaths(idleCtx, filepath.Join(tmp, "idle", "x.json")); if err != nil { t.Fatal(err) }
	time.Sleep(25 * time.Millisecond); idleCancel()
	select { case _, ok := <-idleCh: if ok { for range idleCh {} }; case <-time.After(time.Second): t.Fatal("idle WatchPaths cancel hung") }
	pDir := filepath.Join(tmp, "poll"); _ = os.MkdirAll(pDir, 0o700); pCh, err := watchPathsPoll(ctx, []string{pDir}, 15*time.Millisecond); if err != nil { t.Fatal(err) }
	go func() { time.Sleep(25 * time.Millisecond); _ = os.WriteFile(filepath.Join(pDir, "s.json"), []byte("{}"), 0o600) }()
	select { case <-pCh: case <-time.After(2 * time.Second): t.Fatal("poll watch timeout") }
}

func TestParseSGRWindowsLowercaseMotionAndDrag(t *testing.T) {
	evs := ParseAll([]byte("\x1b[<35;14;10m\x1b[<32;14;10m\x1b[<39;14;10m\x1b[<0;14;10M\x1b[<0;14;10m"))
	if len(evs) != 5 { t.Fatalf("want 5 events, got %d: %+v", len(evs), evs) }
	// Windows Console / Windows Terminal / ConPTY hover motion: cb=35 with lowercase 'm'
	if evs[0].Kind != EventMouse || evs[0].Mouse.Button != MouseButtonNone || evs[0].Mouse.Action != MouseActionMotion || evs[0].Mouse.X != 13 || evs[0].Mouse.Y != 9 {
		t.Fatalf("win hover motion=%+v", evs[0])
	}
	// Motion bit + left button with lowercase 'm' => drag
	if evs[1].Kind != EventMouse || evs[1].Mouse.Button != MouseButtonLeft || evs[1].Mouse.Action != MouseActionDrag {
		t.Fatalf("win drag=%+v", evs[1])
	}
	// Shift + hover motion (35|4=39) with lowercase 'm' => motion with Shift=true
	if evs[2].Kind != EventMouse || evs[2].Mouse.Button != MouseButtonNone || evs[2].Mouse.Action != MouseActionMotion || !evs[2].Mouse.Shift {
		t.Fatalf("win shift hover=%+v", evs[2])
	}
	// Without motion bit: 'M' is press, 'm' is release
	if evs[3].Mouse.Button != MouseButtonLeft || evs[3].Mouse.Action != MouseActionPress {
		t.Fatalf("press=%+v", evs[3])
	}
	if evs[4].Mouse.Button != MouseButtonLeft || evs[4].Mouse.Action != MouseActionRelease {
		t.Fatalf("release=%+v", evs[4])
	}
}

func BenchmarkParseEvents(b *testing.B) {
	stream := []byte("\x1b[<35;52;39M\x1b[<0;52;39M\x1b[<0;52;39m\x1b[1;5:2C\x1b[113;1:1u\x1b[27;5;99~hello world\r\n")
	b.SetBytes(int64(len(stream))); b.ReportAllocs(); b.ResetTimer()
	for i := 0; i < b.N; i++ { if len(ParseAll(stream)) == 0 { b.Fatal("empty") } }
}
func BenchmarkUnderlineCellSpan(b *testing.B) {
	line := "\x1b[38;2;100;116;139m│ \x1b[38;2;148;163;184m[\x1b[0m\x1b[38;2;56;189;248m◈ \x1b[0;38;2;52;211;153mStd\x1b[m\x1b[38;2;0;24;212m \x1b[24m▾\x1b[38;2;148;163;184m]\x1b[38;2;100;116;139m │ 中文日本語\x1b[0m"
	b.ReportAllocs(); b.ResetTimer()
	for i := 0; i < b.N; i++ { if len(UnderlineCellSpan(line, 2, 9)) == 0 { b.Fatal("empty") } }
}
func BenchmarkBuildSyncLinesFrame(b *testing.B) {
	lines := make([]string, 30); for i := range lines { lines[i] = "\x1b[38;2;56;189;248m│ ✦ Antigravity HUD Command Center — Status Row with ANSI colors and metrics 68.4% │\x1b[0m" }
	b.ReportAllocs(); b.ResetTimer()
	for i := 0; i < b.N; i++ { if len(BuildSyncLinesFrame(lines, 120, 30)) == 0 { b.Fatal("empty") } }
}
