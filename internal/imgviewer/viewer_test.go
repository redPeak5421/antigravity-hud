package imgviewer

import (
	"bytes"; "context"; "encoding/base64"; "image"; "image/color"; "image/png"; "os"; "path/filepath"; "strings"; "testing"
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
	pr, pw, err := os.Pipe(); if err != nil { t.Fatal(err) }; defer pr.Close()
	t.Setenv("AGY_HUD_MODAL_CHILD", "1"); t.Setenv("COLUMNS", "84"); t.Setenv("LINES", "22"); outBuf.Reset()
	go func() { _, _ = pw.WriteString("+q"); _ = pw.Close() }()
	if err := Run(context.Background(), Options{SessionID: "s2", Protocol: "halfblock", In: pr, Out: &outBuf}); err != nil || !strings.Contains(outBuf.String(), "150%") || !strings.Contains(outBuf.String(), "\x1b[22;1H") || strings.Contains(outBuf.String(), "\x1b[23;1H") { t.Fatalf("modal child: %v", err) }
}

func BenchmarkRenderFrame(b *testing.B) {
	setupViewerEnv(b); _, _ = media.StageBytes("sb", "shot.png", "image/png", mkPNG(640, 480, color.RGBA{56, 189, 248, 255}), "file")
	st := NewState(Options{SessionID: "sb", Protocol: "halfblock"}); defer st.Close(); _ = RenderFrame(st, 120, 30, 20, 40)
	b.ResetTimer(); for i := 0; i < b.N; i++ { _ = RenderFrame(st, 120, 30, 20, 40) }
}
