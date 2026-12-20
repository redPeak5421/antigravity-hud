package imgviewer

import (
	"bytes"; "context"; "encoding/base64"; "image"; "image/color"; "image/png"; "os"; "path/filepath"; "runtime"; "strings"; "testing"
	"github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/media"; "github.com/redpeak5421/antigravity-hud/internal/term"
)

func setupViewerEnv(tb testing.TB) string {
	tb.Helper(); root := tb.TempDir(); tb.Setenv("HOME", root); tb.Setenv("AGY_HUD_DATA_DIR", filepath.Join(root, "hud"))
	tb.Setenv("AGY_HUD_CONFIG", filepath.Join(root, "cfg.json")); tb.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(root, "app"))
	tb.Setenv("NO_COLOR", ""); tb.Setenv("TMUX", ""); return root
}
func mkPNG(w, h int, c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ { for x := 0; x < w; x++ { img.SetRGBA(x, y, c) } }
	var buf bytes.Buffer; _ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); return buf.Bytes()
}

func TestRenderFrameThemesLangsAndLayout(t *testing.T) {
	setupViewerEnv(t); _, _ = media.StageBytes("s1", "hero.png", "image/png", mkPNG(240, 120, color.RGBA{56, 189, 248, 255}), "file")
	_, _ = media.StageBytes("s1", "card.png", "image/png", mkPNG(160, 160, color.RGBA{244, 63, 94, 255}), "file")
	st := NewState(Options{SessionID: "s1", Protocol: "kitty"})
	defer st.Close()
	fi := RenderFrame(st, 100, 26, 20, 40); if fi.WindowRect.X != 2 || fi.WindowRect.Y != 1 || fi.WindowRect.W != 96 || fi.Overlay.Protocol != "kitty" || !strings.Contains(fi.Overlay.EscapePayload, ",C=1,q=2") { t.Fatalf("inset kitty frame mismatch: %+v", fi.WindowRect) }
	for _, l := range fi.Output.Lines { if strings.Contains(l, "48;2;") { t.Fatalf("chrome must use pure foreground SGR, found bg in %q", l) } }
	fb := RenderFrame(st, 70, 20, 20, 40); if fb.WindowRect.X != 0 || fb.WindowRect.Y != 0 || fb.WindowRect.W != 70 { t.Fatalf("full-bleed mismatch: %+v", fb.WindowRect) }
	for _, lang := range []string{"en", "zh-CN", "zh-TW", "ja", "ko", "es", "de", "fr"} {
		st.Config.Language = lang; f := RenderFrame(st, 100, 26, 20, 40); if len(f.Output.Lines) != 26 || len(f.Output.Rects) < 6 { t.Fatalf("lang %s bad frame", lang) }
	}
	for _, th := range []string{"antigravity", "grok-neon", "catppuccin", "tokyo-night", "nord", "gruvbox", "light", "zen-mono"} {
		st.Config.Theme = th; if f := RenderFrame(st, 100, 26, 20, 40); !strings.Contains(f.Output.Text, "╭─") { t.Fatalf("theme %s bad", th) }
	}
	t.Setenv("NO_COLOR", "1"); if f := RenderFrame(st, 100, 26, 20, 40); strings.Contains(f.Output.Text, "\x1b[") { t.Fatal("NO_COLOR leaked ANSI") }
	t.Setenv("NO_COLOR", "")
	_, _ = media.StageBytes("s-bad", "corrupt.png", "image/png", []byte("not-a-png"), "file")
	sb := NewState(Options{SessionID: "s-bad", Protocol: "halfblock"}); defer sb.Close()
	if f := RenderFrame(sb, 90, 24, 20, 40); !strings.Contains(f.Output.Text, "⚠") { t.Fatal("expected corrupt image fallback") }
	se := NewState(Options{SessionID: "s-empty", Protocol: "halfblock"}); defer se.Close()
	if f := RenderFrame(se, 90, 24, 20, 40); len(f.Output.Lines) != 24 { t.Fatal("empty frame mismatch") }
}

func TestViewerInteractionsProtocolsAndRun(t *testing.T) {
	root := setupViewerEnv(t); _, _ = media.StageBytes("s2", "one.png", "image/png", mkPNG(200, 120, color.RGBA{10, 200, 90, 255}), "file")
	_, _ = media.StageBytes("s2", "two.png", "image/png", mkPNG(180, 100, color.RGBA{200, 80, 10, 255}), "file")
	st := NewState(Options{SessionID: "s2", Protocol: "kitty"}); defer st.Close(); RenderFrame(st, 100, 26, 20, 40)
	if !st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: '+'}}) || st.Zoom != 1.5 { t.Fatalf("zoom in failed: %v", st.Zoom) }
	if !st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'l'}}) || st.PanX <= 0 { t.Fatalf("pan right failed: %v", st.PanX) }
	if !st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: '0'}}) || st.Zoom != 1 { t.Fatal("fit failed") }
	if !st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyTab}}) || st.Selected != 1 { t.Fatalf("tab nav failed: %d", st.Selected) }
	if !st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: '1'}}) || st.Selected != 0 { t.Fatalf("digit nav failed: %d", st.Selected) }
	if !st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'm'}}) || st.EffectiveProtocol() != "halfblock" { t.Fatalf("mode toggle failed: %s", st.EffectiveProtocol()) }
	if !st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'm'}}) || st.EffectiveProtocol() != "kitty" { t.Fatalf("mode toggle back failed: %s", st.EffectiveProtocol()) }
	if !st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'p'}}) || !st.Items[0].Pinned { t.Fatal("pin toggle failed") }
	if st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'x', Ctrl: true}}) { t.Fatal("Ctrl+X should be ignored") }
	if !st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'x'}}) || len(st.Items) != 1 { t.Fatalf("delete failed: %d", len(st.Items)) }
	if !st.StepEvent(term.InputEvent{Kind: term.EventMouse, Mouse: term.MouseEvent{Action: term.MouseActionPress, Button: term.MouseButtonLeft, X: 0, Y: 0}}) || !st.QuitRequested { t.Fatal("margin click should close") }
	// Clipboard temp cleanup + Dump + Run Kitty cleanup ordering
	clipJSON := filepath.Join(root, "clip.json"); t.Setenv("AGY_HUD_MOCK_CLIPBOARD", clipJSON)
	_ = core.WriteJSONAtomic(clipJSON, &media.MockClipboardState{ChangeCount: 1, ImageBase64: base64.StdEncoding.EncodeToString(mkPNG(64, 64, color.RGBA{9, 9, 9, 255})), Mime: "image/png"})
	sc := NewState(Options{SessionID: "s-clip", InitialTargetID: "clipboard", Protocol: "halfblock"})
	tmpPath := sc.clipTempPath; if tmpPath == "" { t.Fatal("expected clipboard temp file") }; sc.Close()
	if _, err := os.Stat(tmpPath); !os.IsNotExist(err) { t.Fatal("Close did not remove clip temp file") }
	if out, err := Dump(Options{SessionID: "s2", Width: 90, Height: 22}); err != nil || !strings.Contains(out.Text, "▀") { t.Fatalf("Dump failed: %v", err) }
	var outBuf bytes.Buffer
	if err := Run(context.Background(), Options{SessionID: "s2", Protocol: "kitty", Width: 100, Height: 26, In: strings.NewReader("q"), Out: &outBuf}); err != nil { t.Fatalf("Run failed: %v", err) }
	raw := outBuf.String(); if di, ai := strings.LastIndex(raw, media.KittyDeleteAllSeq), strings.LastIndex(raw, term.SeqAltScreenLeave); di < 0 || ai < 0 || di > ai { t.Fatalf("KittyDeleteAllSeq (%d) must precede SeqAltScreenLeave (%d)", di, ai) }
	outBuf.Reset()
	if err := Run(term.WithKeepAltScreen(context.Background(), true), Options{SessionID: "s2", Protocol: "halfblock", Width: 100, Height: 26, In: strings.NewReader("q"), Out: &outBuf}); err != nil { t.Fatalf("Run KeepAltScreen failed: %v", err) }
	if strings.Contains(outBuf.String(), term.SeqAltScreenLeave) { t.Fatalf("KeepAltScreen must suppress SeqAltScreenLeave, got %q", outBuf.String()) }
	pr, pw, err := os.Pipe(); if err != nil { t.Fatal(err) }; defer pr.Close()
	t.Setenv("AGY_HUD_MODAL_CHILD", "1"); t.Setenv("COLUMNS", "84"); t.Setenv("LINES", "22"); outBuf.Reset()
	go func() { _, _ = pw.WriteString("+q"); _ = pw.Close() }()
	if err := Run(context.Background(), Options{SessionID: "s2", Protocol: "halfblock", In: pr, Out: &outBuf}); err != nil || !strings.Contains(outBuf.String(), "150%") || !strings.Contains(outBuf.String(), "\x1b[22;1H") || strings.Contains(outBuf.String(), "\x1b[23;1H") { o := outBuf.String(); t.Fatalf("modal child: err=%v has150=%v has22=%v has23=%v", err, strings.Contains(o, "150%"), strings.Contains(o, "\x1b[22;1H"), strings.Contains(o, "\x1b[23;1H")) }
}

func TestGraphicsProtocolAutoDetection(t *testing.T) {
	allKeys := []string{"AGY_HUD_IMAGE_PROTOCOL", "TMUX", "ZELLIJ", "ZELLIJ_SESSION_NAME", "TERM", "TERM_PROGRAM", "TERMINAL_EMULATOR", "LC_TERMINAL", "WT_SESSION", "KITTY_WINDOW_ID", "GHOSTTY_RESOURCES_DIR", "KONSOLE_VERSION", "KONSOLE_DBUS_SESSION", "ITERM_SESSION_ID", "WEZTERM_PANE", "WEZTERM_EXECUTABLE", "TABBY_CONFIG_DIRECTORY", "WARP_IS_LOCAL_SHELL_SESSION"}
	clearEnv := func() { for _, k := range allKeys { t.Setenv(k, "") } }
	cases := []struct { name, mode, want string; env map[string]string }{
		{"kitty-win", "auto", "kitty", map[string]string{"KITTY_WINDOW_ID": "1", "TERM": "xterm-kitty"}},
		{"ghostty-tp", "auto", "kitty", map[string]string{"TERM_PROGRAM": "ghostty"}},
		{"ghostty-dir", "auto", "kitty", map[string]string{"GHOSTTY_RESOURCES_DIR": "/usr/share/ghostty"}},
		{"konsole-ver", "auto", "kitty", map[string]string{"KONSOLE_VERSION": "240202"}},
		{"iterm2-tp", "auto", "iterm2", map[string]string{"TERM_PROGRAM": "iTerm.app"}},
		{"iterm2-lc", "auto", "iterm2", map[string]string{"LC_TERMINAL": "iTerm2"}},
		{"wezterm-tp", "auto", "iterm2", map[string]string{"TERM_PROGRAM": "WezTerm"}},
		{"wezterm-kitty-override", "kitty", "kitty", map[string]string{"TERM_PROGRAM": "WezTerm"}},
		{"rio", "auto", "iterm2", map[string]string{"TERM_PROGRAM": "rio", "TERM": "rio"}},
		{"tabby", "auto", "iterm2", map[string]string{"TERM_PROGRAM": "Tabby"}},
		{"mintty", "auto", "iterm2", map[string]string{"TERM_PROGRAM": "mintty", "TERM": "mintty"}},
		{"windows-terminal", "auto", "halfblock", map[string]string{"WT_SESSION": "abc-123"}},
		{"alacritty", "auto", "halfblock", map[string]string{"TERM_PROGRAM": "Alacritty", "TERM": "alacritty"}},
		{"vscode-over-kitty", "auto", "halfblock", map[string]string{"TERM_PROGRAM": "vscode", "KITTY_WINDOW_ID": "1"}},
		{"cursor-over-iterm", "auto", "halfblock", map[string]string{"TERM_PROGRAM": "cursor", "ITERM_SESSION_ID": "w0"}},
		{"zed", "auto", "halfblock", map[string]string{"TERM_PROGRAM": "zed"}},
		{"jetbrains-over-kitty", "auto", "halfblock", map[string]string{"TERMINAL_EMULATOR": "JetBrains-JediTerm", "KITTY_WINDOW_ID": "1"}},
		{"apple-terminal", "auto", "halfblock", map[string]string{"TERM_PROGRAM": "Apple_Terminal"}},
		{"tmux-forces-halfblock", "auto", "halfblock", map[string]string{"TMUX": "/tmp/tmux-1000/default", "KITTY_WINDOW_ID": "1"}},
		{"zellij-forces-halfblock", "auto", "halfblock", map[string]string{"ZELLIJ_SESSION_NAME": "dev", "TERM_PROGRAM": "ghostty"}},
		{"env-override", "auto", "kitty", map[string]string{"AGY_HUD_IMAGE_PROTOCOL": "kitty", "WT_SESSION": "1"}},
		{"warp-term-program", "auto", "kitty", map[string]string{"TERM_PROGRAM": "WarpTerminal"}},
		{"warp-local-shell", "auto", "kitty", map[string]string{"WARP_IS_LOCAL_SHELL_SESSION": "1"}},
		{"konsole-tp", "auto", "kitty", map[string]string{"TERM_PROGRAM": "konsole"}},
		{"wezterm-pane", "auto", "iterm2", map[string]string{"WEZTERM_PANE": "0"}},
		{"wezterm-exe", "auto", "iterm2", map[string]string{"WEZTERM_EXECUTABLE": "/usr/bin/wezterm-gui"}},
		{"foot-sixel", "auto", "sixel", map[string]string{"TERM": "foot"}},
		{"explicit-sixel", "sixel", "sixel", map[string]string{"WT_SESSION": "1"}},
		{"env-sixel", "auto", "sixel", map[string]string{"AGY_HUD_IMAGE_PROTOCOL": "sixel"}},
		{"env-bogus", "auto", "halfblock", map[string]string{"AGY_HUD_IMAGE_PROTOCOL": "bogus", "KITTY_WINDOW_ID": "1"}},
	}
	for _, tc := range cases {
		envFn := func(k string) string { return tc.env[k] }
		if tc.mode == "auto" && tc.env["AGY_HUD_IMAGE_PROTOCOL"] == "" {
			if got := media.DetectGraphicsProtocolForOS("linux", envFn); got != tc.want { t.Fatalf("%s (linux): got %q, want %q", tc.name, got, tc.want) }
		}
		clearEnv(); for k, v := range tc.env { t.Setenv(k, v) }
		wantCur := tc.want
		if runtime.GOOS == "windows" && tc.mode == "auto" && tc.env["AGY_HUD_IMAGE_PROTOCOL"] == "" {
			wantCur = media.DetectGraphicsProtocolForOS("windows", envFn)
		}
		if got := resolveGraphicsProtocol(tc.mode); got != wantCur { t.Fatalf("%s (%s): got %q, want %q", tc.name, runtime.GOOS, got, wantCur) }
		if tc.mode == "auto" { if got := media.ResolvePreviewMode("auto"); got != wantCur { t.Fatalf("%s: media.ResolvePreviewMode diverged: %q vs %q", tc.name, got, wantCur) } }
	}
	if got := media.DetectGraphicsProtocolForOS("windows", func(k string) string { return map[string]string{"TERM_PROGRAM": "WarpTerminal"}[k] }); got != "halfblock" { t.Fatalf("windows warp got %q want halfblock", got) }
	if got := media.DetectGraphicsProtocolForOS("windows", func(k string) string { return map[string]string{"TERM_PROGRAM": "mintty"}[k] }); got != "iterm2" { t.Fatalf("windows mintty got %q want iterm2", got) }
}

func TestCapabilityProbeReplyParsing(t *testing.T) {
	var r probeResult; user, pend, done := parseProbeReplies([]byte("a\x1b_Gi=31;OK\x1b\\\x1b[6;20;10t\x1b[?62;4;22cq"), &r)
	if string(user) != "aq" || pend != nil || !done || !r.Kitty || !r.Sixel || r.CellW != 10 || r.CellH != 20 { t.Fatalf("full reply: user=%q pend=%q done=%v r=%+v", user, pend, done, r) }
	r = probeResult{}; if _, _, done := parseProbeReplies([]byte("\x1b_Gi=31;ENOTSUPPORTED:no\x1b\\\x1b[?1;2c"), &r); !done || r.Kitty || r.Sixel { t.Fatalf("no-graphics reply: %+v done=%v", r, done) }
	r = probeResult{}; if _, _, done := parseProbeReplies([]byte("\x1b[?65;1;4;6;22c"), &r); !done || !r.Sixel || r.Kitty { t.Fatalf("windows terminal DA1: %+v", r) }
	r = probeResult{}; if user, pend, done := parseProbeReplies([]byte("x\x1b_Gi=31;O"), &r); string(user) != "x" || string(pend) != "\x1b_Gi=31;O" || done { t.Fatalf("partial APC: %q %q %v", user, pend, done) }
	if _, pend, _ := parseProbeReplies([]byte("\x1b[?62;"), &r); string(pend) != "\x1b[?62;" { t.Fatalf("partial DA1 not held: %q", pend) }
	keys := "\x1b[A\x1b[<35;3;4m\x1b[6~\x1bOBzz\x1b[1;5C\x1b"; if user, pend, done := parseProbeReplies([]byte(keys), &r); string(append(user, pend...)) != keys || done { t.Fatalf("user input must pass through untouched: %q %q", user, pend) }
}

func TestRunLiveCapabilityProbeUpgrades(t *testing.T) {
	setupViewerEnv(t); _, _ = media.StageBytes("sp", "probe.png", "image/png", mkPNG(200, 120, color.RGBA{10, 200, 90, 255}), "file")
	envOf := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }
	if q := capProbeQueryForOS("linux", envOf(nil)); q != capProbeQuery { t.Fatalf("linux probe=%q", q) }
	if q := capProbeQueryForOS("windows", envOf(map[string]string{"TERM_PROGRAM": "WarpTerminal"})); q != "" { t.Fatalf("windows warp must skip probe, got %q", q) }
	if q := capProbeQueryForOS("windows", envOf(map[string]string{"WT_SESSION": "wt-1", "TERM_PROGRAM": "WarpTerminal"})); q != "" { t.Fatalf("windows wt+warp must skip probe, got %q", q) }
	if q := capProbeQueryForOS("windows", envOf(map[string]string{"WT_SESSION": "wt-1"})); q != winSixelProbeQuery || strings.Contains(q, "\x1b_G") { t.Fatalf("windows terminal probe=%q", q) }
	// Direct startCapProbe verification across all OSes
	{
		var qOut bytes.Buffer
		pr := startCapProbe(context.Background(), strings.NewReader("\x1b_Gi=31;OK\x1b\\\x1b[6;20;10t\x1b[?62;22cq"), &qOut, capProbeQuery)
		res := <-pr.res
		if qOut.String() != capProbeQuery || !res.Kitty || res.CellW != 10 || res.CellH != 20 { t.Fatalf("startCapProbe kitty: out=%q res=%+v", qOut.String(), res) }
	}
	for _, k := range []string{"AGY_HUD_IMAGE_PROTOCOL", "ZELLIJ", "ZELLIJ_SESSION_NAME", "TERM", "TERM_PROGRAM", "TERMINAL_EMULATOR", "LC_TERMINAL", "WT_SESSION", "KITTY_WINDOW_ID", "GHOSTTY_RESOURCES_DIR", "KONSOLE_VERSION", "KONSOLE_DBUS_SESSION", "ITERM_SESSION_ID", "WEZTERM_PANE", "WEZTERM_EXECUTABLE", "TABBY_CONFIG_DIRECTORY", "WARP_IS_LOCAL_SHELL_SESSION"} { t.Setenv(k, "") }
	t.Setenv("AGY_HUD_MODAL_CHILD", "1"); t.Setenv("COLUMNS", "100"); t.Setenv("LINES", "26")
	run := func(input string) string {
		t.Helper(); pr, pw, err := os.Pipe(); if err != nil { t.Fatal(err) }; defer pr.Close(); var out bytes.Buffer
		go func() { _, _ = pw.WriteString(input); _ = pw.Close() }()
		if err := Run(context.Background(), Options{SessionID: "sp", In: pr, Out: &out}); err != nil { t.Fatalf("Run: %v", err) }; return out.String()
	}
	if runtime.GOOS != "windows" {
		k := run("\x1b_Gi=31;OK\x1b\\\x1b[?62;22c+q")
		if !strings.Contains(k, capProbeQuery) || !strings.Contains(k, kittyProbeCleanup) || !strings.Contains(k, "\x1b_Ga=T,f=100") || !strings.Contains(k, "150%") || !strings.Contains(k, "✦") { t.Fatalf("kitty probe upgrade failed (len=%d)", len(k)) }
	} else {
		t.Setenv("TERM_PROGRAM", "WarpTerminal")
		w := run("q")
		if strings.Contains(w, "\x1b_G") || strings.Contains(w, "\x1bP0;1;8q") || !strings.Contains(w, "▀") { t.Fatalf("windows warp must emit zero Kitty APC/Sixel and render halfblock (len=%d)", len(w)) }
		t.Setenv("TERM_PROGRAM", ""); t.Setenv("WT_SESSION", "wt-probe-1")
	}
	s := run("\x1b[?65;4;22c+q")
	if !strings.Contains(s, "\x1bP0;1;8q\"1;1;") || strings.Contains(s, "\x1b_Ga=T") || !strings.Contains(s, "150%") { t.Fatalf("sixel probe upgrade failed (len=%d)", len(s)) }
	if runtime.GOOS == "windows" && strings.Contains(s, "\x1b_Gi=31") { t.Fatal("windows probe must never emit Kitty APC query") }
	if i := strings.Index(s, "\x1bP0;1;8q"); i < 0 || !strings.HasSuffix(s[:i], "H") || strings.LastIndex(s[:i], "\x1b[") < i-10 { t.Fatal("sixel payload must be preceded by an absolute CUP to the canvas origin") }
	h := run("\x1b[?1;2cq")
	if strings.Contains(h, "\x1bP0;1;8q") || strings.Contains(h, "\x1b_Ga=T") || !strings.Contains(h, "▀") { t.Fatalf("plain DA1 must keep quadrant fallback (len=%d)", len(h)) }
	t.Setenv("AGY_HUD_IMAGE_PROTOCOL", "halfblock"); if f := run("q"); strings.Contains(f, capProbeQuery) || strings.Contains(f, winSixelProbeQuery) { t.Fatal("explicit protocol must skip the probe") }
}

func TestSixelModeToolbarAndToggle(t *testing.T) {
	setupViewerEnv(t); _, _ = media.StageBytes("sx", "a.png", "image/png", mkPNG(320, 180, color.RGBA{200, 80, 10, 255}), "file")
	st := NewState(Options{SessionID: "sx", Protocol: "sixel"}); defer st.Close()
	f := RenderFrame(st, 100, 26, 10, 20); if f.Overlay.Protocol != "sixel" || !strings.HasPrefix(f.Overlay.EscapePayload, "\x1bP0;1;8q") || f.Overlay.TopRow <= 0 || !strings.Contains(f.Output.Text, "✦") { t.Fatalf("sixel frame: %+v", f.Overlay.Protocol) }
	if !st.toggleMode() || st.EffectiveProtocol() != "halfblock" || !st.toggleMode() || st.EffectiveProtocol() != "sixel" { t.Fatalf("sixel toggle: %s", st.EffectiveProtocol()) }
}

func BenchmarkRenderFrame(b *testing.B) {
	setupViewerEnv(b); _, _ = media.StageBytes("sb", "shot.png", "image/png", mkPNG(640, 480, color.RGBA{56, 189, 248, 255}), "file")
	st := NewState(Options{SessionID: "sb", Protocol: "halfblock"}); defer st.Close(); _ = RenderFrame(st, 120, 30, 20, 40)
	b.ResetTimer(); for i := 0; i < b.N; i++ { _ = RenderFrame(st, 120, 30, 20, 40) }
}
