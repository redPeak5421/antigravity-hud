package width
import ("strings"; "testing"; "unicode/utf8")
func TestWidthANSIUnicodeTruncatePathWaterfall(t *testing.T) {
	for _, tc := range [][2]string{{"Gemini 3.1 Pro", "Gemini 3.1 Pro"}, {"\x1b[48;2;20;24;36m ✦ Pro \x1b[0m", " ✦ Pro "}, {"\x1b]8;id=g;https://x\x07🌿 main*\x1b]8;;\x07", "🌿 main*"}, {"\x1b]8;id=f;file:///a\x1b\\a\x1b]8;;\x1b\\", "a"}, {"\x1b[?2026h\x1b_Ga=T;AA\x1b\\hi\x1b[?2026l", "hi"}} { if StripANSI(tc[0]) != tc[1] { t.Fatalf("StripANSI %q", tc[0]) } }
	for _, tc := range []struct{ s string; w int }{{"hello", 5}, {"│ ████░░░░ 68%", 14}, {"⣀⣄⣤⣦⣶⣷⣿", 7}, {"中文测试", 8}, {"こんにちは", 10}, {"안녕하세요", 10}, {"ＡＢＣ！", 8}, {"🧠🔋🌿🐝", 8}, {"👍🏽", 2}, {"👨‍👩‍👧‍👦", 2}, {"👩‍💻", 2}, {"🏳️‍🌈", 2}, {"🇺🇸🇯🇵", 4}, {"e\u0301a\u0308", 2}, {"⚠\ufe0f", 2}, {"⚠", 1}, {"\x1b]8;id=p;vscode://a\x07\x1b[38;2;0;255;128m📁 项目-hud\x1b[0m\x1b]8;;\x07", 11}} { if VisibleWidth(tc.s) != tc.w { t.Fatalf("VW %q", tc.s) } }
	styled := "\x1b]8;id=x;https://example.com\x07\x1b[38;2;255;100;0m👨‍👩‍👧‍👦中文🚀abcdef\x1b[0m\x1b]8;;\x07"
	for mw := 1; mw <= VisibleWidth(styled)+2; mw++ { if g := Truncate(styled, mw, "…"); !utf8.ValidString(g) || VisibleWidth(g) > mw || (strings.Contains(g, "id=x;") && !strings.Contains(g, "\x1b]8;;\x07")) { t.Fatalf("Truncate(%d): %q", mw, g) } }
	if StripANSI(Truncate("👨‍👩‍👧‍👦abcdef", 3, "…")) != "👨‍👩‍👧‍👦…" || StripANSI(Truncate("👨‍👩‍👧‍👦abcdef", 2, "…")) != "…" || Truncate("e\u0301ab", 2, "…") != "e\u0301…" || Truncate("│\u0301ab", 2, "…") != "│\u0301…" || VisibleWidth("\u0085x") != 1 || strings.Contains(Truncate("\x1b[48;2;20;24;36mabcd\x1b[0m\x1b]8;id=n;https://c\x07\x1b[48;2;255;0;0m🚀ef\x1b[0m\x1b]8;;\x07", 5, "…"), "id=n") || !strings.Contains(Truncate("\x1b[48;2;20;24;36mHelloWorld\x1b[0m", 6, "…"), "Hello\x1b[0m…\x1b[0m") { t.Fatalf("trunc edge") }
	t.Setenv("HOME", "/Users/dev")
	if FormatPath("/Users/dev/Dev/Proj/hud", "", 0) != "~/Dev/Proj/hud" || FormatPath("/Users/dev/Dev/Proj/hud", "", 1) != "hud" || FormatPath("/Users/dev/Dev/Proj/hud", "", 2) != "~/D/Proj/hud" || AbbreviateFish("/Users/dev/.gemini/cli/brain") != "~/.g/c/brain" || FormatPath("/Users/dev/项目根/👩‍💻模块/核心包/渲染器", "/Users/dev/项目根", 2) != "项目根/👩‍💻/核/渲染器" { t.Fatalf("paths") }
	t.Setenv("AGY_HUD_WIDTH", "95"); t.Setenv("AGY_HUD_MARGIN", ""); t.Setenv("COLUMNS", "140"); if ResolveWidth(120) != 95 { t.Fatalf("95") }
	t.Setenv("AGY_HUD_MARGIN", "3"); if ResolveWidth(120) != 92 { t.Fatalf("92") }
	t.Setenv("AGY_HUD_WIDTH", ""); t.Setenv("AGY_HUD_MARGIN", "2"); if ResolveWidth(130) != 128 || ResolveRawWidth(0) <= 0 { t.Fatalf("waterfall") }
}
func BenchmarkVisibleWidthASCII(b *testing.B) { s := "Gemini 3.1 Pro (High) | antigravity-hud | main* +12/-4 | Ctx 68% | $0.08 | 42 tok/s"; for b.Loop() { _ = VisibleWidth(s) } }
func BenchmarkVisibleWidthANSI(b *testing.B)  { s := "\x1b[38;2;56;189;248m✦ Pro·High\x1b[0m │ \x1b[38;2;96;165;250m~/D/antigravity-hud\x1b[0m │ \x1b[38;2;192;132;252mmain*\x1b[0m │ \x1b[38;2;52;211;153m████░░░░ 52%\x1b[0m"; for b.Loop() { _ = VisibleWidth(s) } }
func BenchmarkTruncate(b *testing.B)          { s := "\x1b[38;2;56;189;248m✦ Pro·High\x1b[0m │ \x1b[38;2;96;165;250m~/D/antigravity-hud\x1b[0m │ \x1b[38;2;192;132;252mmain*\x1b[0m │ \x1b[38;2;52;211;153m████░░░░ 52%\x1b[0m"; for b.Loop() { _ = Truncate(s, 40, "…") } }
