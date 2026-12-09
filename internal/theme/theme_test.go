package theme
import ("strings"; "testing"; "github.com/redpeak5421/antigravity-hud/internal/core")
func TestPalettesTiersOverridesOSC8AndEditorURIs(t *testing.T) {
	for _, name := range core.BuiltInThemes {
		for _, tier := range []ColorTier{TierTrueColor, TierANSI256} {
			tp := ResolveWithTier(name, core.ColorsConfig{}, tier)
			if tp.Name != name || !tp.Model.Valid || !tp.Critical.Valid || tp.UsePillTint || tp.PillBg.Valid || tp.HoverBg.Valid { t.Fatalf("bad %s/%v", name, tier) }
			if p, h, d := tp.Pill(tp.Model, "✦", false), tp.Pill(tp.Model, "✦", true), tp.Dim("m"); strings.Contains(p+h+d, "\x1b[48;") || !strings.HasPrefix(h, "\x1b[1;4m") || d != tp.FGSeq(tp.Muted)+"m\x1b[0m" { t.Fatalf("style %s/%v", name, tier) }
		}
		if ResolveWithTier(name, core.ColorsConfig{}, TierANSI16).Dim("m") != "\x1b[2mm\x1b[0m" { t.Fatalf("ansi16 %s", name) }
	}
	opt := ResolveWithTier("grok-neon", core.ColorsConfig{PillBg: "#111822", HoverBg: "#1F2A3C", Model: "#ff5555", Warning: "214", OK: "brightgreen", Muted: "dim"}, TierTrueColor)
	if !opt.UsePillTint || !strings.Contains(opt.Pill(opt.Model, "a", false), "\x1b[48;2;17;24;34m") || !strings.Contains(opt.Pill(opt.Model, "a", true), "\x1b[48;2;31;42;60m") || opt.FGSeq(opt.Model) != "\x1b[38;2;255;85;85m" || opt.Dim("m") != "\x1b[2mm\x1b[0m" { t.Fatalf("overrides") }
	if ResolveWithTier("catppuccin", core.ColorsConfig{Warning: "214"}, TierANSI256).FGSeq(ParseColor("214")) != "\x1b[38;5;214m" || ResolveWithTier("catppuccin", core.ColorsConfig{OK: "brightgreen"}, TierANSI16).FGSeq(ParseColor("brightgreen")) != "\x1b[92m" { t.Fatalf("tier overrides") }
	clearEnv := func() {
		for _, k := range append([]string{"AGY_HUD_COLOR_TIER", "COLORTERM", "TERM_PROGRAM", "NO_COLOR", "AGY_HUD_OSC8", "STY", "SSH_CONNECTION", "SSH_CLIENT", "SSH_TTY", "ConEmuANSI", "LC_TERMINAL", "TERMINAL_NAME", "TERMINAL_EMULATOR"}, trueColorEnv[:]...) { t.Setenv(k, "") }
	}
	clearEnv()
	t.Setenv("NO_COLOR", "1"); t.Setenv("TERM", "xterm-256color"); if DetectColorTier() != TierNone || Resolve("antigravity", core.ColorsConfig{}).Pill(ParseColor("#fff"), "x", false) != "x" { t.Fatalf("NO_COLOR") }
	t.Setenv("NO_COLOR", ""); t.Setenv("TERM", "dumb"); if DetectColorTier() != TierNone { t.Fatalf("dumb") }
	t.Setenv("TERM", "xterm-256color"); t.Setenv("TERM_PROGRAM", "Apple_Terminal"); if DetectColorTier() != TierANSI256 { t.Fatalf("256") }
	t.Setenv("COLORTERM", "truecolor"); t.Setenv("TERM_PROGRAM", "Ghostty"); if DetectColorTier() != TierTrueColor { t.Fatalf("tc") }
	t.Setenv("COLORTERM", ""); t.Setenv("TERM_PROGRAM", ""); t.Setenv("TERM", "vt100"); if DetectColorTier() != TierANSI16 { t.Fatalf("16") }
	for _, tc := range [][2]string{{"WT_SESSION", "1"}, {"TERM_PROGRAM", "Ghostty"}, {"TERM_PROGRAM", "iTerm.app"}, {"KITTY_WINDOW_ID", "1"}, {"WEZTERM_PANE", "0"}, {"ALACRITTY_WINDOW_ID", "1"}, {"TERM_PROGRAM", "WarpTerminal"}, {"TERM_PROGRAM", "rio"}, {"TERM", "foot"}, {"TERM", "contour"}, {"TERM_PROGRAM", "Tabby"}, {"TERM_PROGRAM", "Hyper"}, {"KONSOLE_VERSION", "230801"}, {"VTE_VERSION", "7400"}, {"ConEmuANSI", "ON"}, {"TERM_PROGRAM", "vscode"}, {"TERM_PROGRAM", "cursor"}, {"TERM_PROGRAM", "zed"}, {"TERMINAL_EMULATOR", "JetBrains-JediTerm"}, {"TERM", "xterm-direct"}} {
		clearEnv(); t.Setenv("TERM", "vt100"); t.Setenv(tc[0], tc[1])
		if DetectColorTier() != TierTrueColor { t.Fatalf("expected truecolor for %s=%s", tc[0], tc[1]) }
	}
	clearEnv(); t.Setenv("TERM", "xterm-256color"); cfg := core.DefaultConfig()
	if WrapOSC8("p", "cursor://file/a", "a", cfg) != "a" || WrapOSC8("p", "agy-hud://x", "a", cfg) != "a" { t.Fatalf("osc8 off") }
	cfg.OSC8Links, cfg.OSC8Actions = true, true
	if WrapOSC8("id", "cursor://file/a", "a", cfg) != "\x1b]8;id=id;cursor://file/a\x07a\x1b]8;;\x07" || !strings.HasPrefix(WrapOSC8("p", "agy-hud://x", "a", cfg), "\x1b]8;id=p;agy-hud://x\x07") { t.Fatalf("osc8 on") }
	t.Setenv("TERM", "screen-256color"); if WrapOSC8("p", "https://x", "a", cfg) != "a" { t.Fatalf("screen") }
	if EditorFileURI("cursor", "/Users/dev/my repo/a.go", 42) != "cursor://file/Users/dev/my%20repo/a.go:42" || EditorFileURI("vscode", "/a.go", 1) != "vscode://file/a.go:1" || EditorFileURI("zed", "/a.go", 2) != "zed://file/a.go:2" || EditorFileURI("idea", "/a.go", 3) != "idea://open?file=%2Fa.go&line=3" || EditorFileURI("file", "/a.go", 0) != "file:///a.go" { t.Fatalf("URIs") }
}
func BenchmarkResolveTrueColor(b *testing.B) { for b.Loop() { _ = ResolveWithTier("antigravity", core.ColorsConfig{}, TierTrueColor) } }
func BenchmarkFGSeq(b *testing.B)            { p := ResolveWithTier("antigravity", core.ColorsConfig{}, TierTrueColor); for b.Loop() { _ = p.FGSeq(p.Model) } }
func BenchmarkPill(b *testing.B)             { p := ResolveWithTier("antigravity", core.ColorsConfig{}, TierTrueColor); for b.Loop() { _ = p.Pill(p.Model, "✦ Pro·High", false) } }
