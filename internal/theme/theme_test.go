package theme

import (
	"strings"
	"testing"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

func TestAllEightBuiltInPalettesAndOverrides(t *testing.T) {
	if len(core.BuiltInThemes) != 8 {
		t.Fatalf("expected 8 BuiltInThemes, got %d", len(core.BuiltInThemes))
	}
	for _, name := range core.BuiltInThemes {
		pal := ResolveWithTier(name, core.ColorsConfig{}, TierTrueColor)
		if pal.Name != name {
			t.Fatalf("ResolveWithTier(%q) name = %q", name, pal.Name)
		}
		if !pal.Model.Valid || !pal.OK.Valid || !pal.Warning.Valid || !pal.CompactSoon.Valid || !pal.Critical.Valid {
			t.Fatalf("palette %q missing required semantic colors", name)
		}
		if pal.UsePillTint {
			t.Fatalf("palette %q UsePillTint = true, want false by default", name)
		}
		if pal.PillBg.Valid || pal.HoverBg.Valid {
			t.Fatalf("palette %q should have empty PillBg/HoverBg by default, got PillBg=%+v HoverBg=%+v", name, pal.PillBg, pal.HoverBg)
		}

		// Pure foreground Pill (normal & hovered) and non-double-dimmed Dim in TrueColor & ANSI-256
		for _, tier := range []ColorTier{TierTrueColor, TierANSI256} {
			tp := ResolveWithTier(name, core.ColorsConfig{}, tier)
			normalPill := tp.Pill(tp.Model, "✦ Pro", false)
			hoveredPill := tp.Pill(tp.Model, "✦ Pro", true)
			dimTxt := tp.Dim("muted")

			for label, s := range map[string]string{"normalPill": normalPill, "hoveredPill": hoveredPill, "dim": dimTxt} {
				if strings.Contains(s, "\x1b[48;") || strings.Contains(s, "\x1b[7") {
					t.Fatalf("palette %q tier=%v %s emitted background/reverse SGR: %q", name, tier, label, s)
				}
			}
			if !strings.HasPrefix(hoveredPill, "\x1b[1;4m") {
				t.Fatalf("palette %q tier=%v hovered Pill should use pure foreground bold+underline, got %q", name, tier, hoveredPill)
			}
			if strings.Contains(dimTxt, "\x1b[2m") {
				t.Fatalf("palette %q tier=%v Dim emitted double-dim \\x1b[2m: %q", name, tier, dimTxt)
			}
			if wantDim := tp.FGSeq(tp.Muted) + "muted\x1b[0m"; dimTxt != wantDim {
				t.Fatalf("palette %q tier=%v Dim = %q, want %q", name, tier, dimTxt, wantDim)
			}
		}

		// ANSI-16 still falls back to \x1b[2m for Dim
		p16 := ResolveWithTier(name, core.ColorsConfig{}, TierANSI16)
		if got := p16.Dim("muted"); got != "\x1b[2mmuted\x1b[0m" {
			t.Fatalf("palette %q ANSI-16 Dim = %q, want %q", name, got, "\x1b[2mmuted\x1b[0m")
		}
	}

	// Opt-in PillBg still enables UsePillTint in TrueColor, and opt-in HoverBg enables hover background
	optIn := ResolveWithTier("grok-neon", core.ColorsConfig{PillBg: "#111822", HoverBg: "#1F2A3C"}, TierTrueColor)
	if !optIn.UsePillTint {
		t.Fatalf("expected UsePillTint == true when ColorsConfig.PillBg is explicitly set")
	}
	if got := optIn.Pill(optIn.Model, " ✦ Pro ", false); !strings.Contains(got, "\x1b[48;2;17;24;34m") {
		t.Fatalf("opt-in PillBg missing expected background tint: %q", got)
	}
	if got := optIn.Pill(optIn.Model, " ✦ Pro ", true); !strings.Contains(got, "\x1b[48;2;31;42;60m") {
		t.Fatalf("opt-in HoverBg missing expected hover background: %q", got)
	}

	// Verify per-token overrides (#RRGGBB, 0-255, ANSI-16 name)
	ovr := core.ColorsConfig{
		Model:   "#ff5555",
		Warning: "214",
		OK:      "brightgreen",
		Muted:   "dim",
	}
	palTC := ResolveWithTier("catppuccin", ovr, TierTrueColor)
	if got := palTC.FGSeq(palTC.Model); got != "\x1b[38;2;255;85;85m" {
		t.Fatalf("TrueColor hex override FGSeq = %q", got)
	}
	if got := palTC.Dim("muted"); got != "\x1b[2mmuted\x1b[0m" {
		t.Fatalf("explicit dim override Dim = %q, want %q", got, "\x1b[2mmuted\x1b[0m")
	}
	pal256 := ResolveWithTier("catppuccin", ovr, TierANSI256)
	if got := pal256.FGSeq(pal256.Warning); got != "\x1b[38;5;214m" {
		t.Fatalf("256-color override FGSeq = %q", got)
	}
	pal16 := ResolveWithTier("catppuccin", ovr, TierANSI16)
	if got := pal16.FGSeq(pal16.OK); got != "\x1b[92m" {
		t.Fatalf("ANSI-16 override FGSeq = %q", got)
	}
	if got := pal16.FGSeq(pal16.Muted); got != "\x1b[2m" {
		t.Fatalf("dim override FGSeq = %q", got)
	}
}

func TestColorTierDetectionAndDownsampling(t *testing.T) {
	t.Setenv("AGY_HUD_COLOR_TIER", "")
	t.Setenv("COLORTERM", "")
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("KITTY_WINDOW_ID", "")
	t.Setenv("WT_SESSION", "")
	t.Setenv("WEZTERM_PANE", "")
	t.Setenv("GHOSTTY_RESOURCES_DIR", "")

	// NO_COLOR -> TierNone
	t.Setenv("NO_COLOR", "1")
	t.Setenv("TERM", "xterm-256color")
	if tier := DetectColorTier(); tier != TierNone {
		t.Fatalf("expected TierNone for NO_COLOR=1, got %v", tier)
	}
	palNone := Resolve("antigravity", core.ColorsConfig{})
	if got := palNone.Pill(palNone.Model, "✦ Pro", false); got != "✦ Pro" {
		t.Fatalf("expected zero SGR in NO_COLOR mode, got %q", got)
	}

	// TERM=dumb -> TierNone
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "dumb")
	if tier := DetectColorTier(); tier != TierNone {
		t.Fatalf("expected TierNone for TERM=dumb, got %v", tier)
	}

	// Apple_Terminal -> TierANSI256
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "Apple_Terminal")
	if tier := DetectColorTier(); tier != TierANSI256 {
		t.Fatalf("expected TierANSI256 for Apple_Terminal, got %v", tier)
	}
	pal256 := Resolve("grok-neon", core.ColorsConfig{})
	styled256 := pal256.FG(pal256.Model, "Grok")
	if !strings.HasPrefix(styled256, "\x1b[38;5;") || !strings.HasSuffix(styled256, "\x1b[0m") {
		t.Fatalf("expected 256-color SGR sequence, got %q", styled256)
	}

	// TrueColor via COLORTERM=truecolor emits pure foreground by default in grok-neon
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("TERM_PROGRAM", "Ghostty")
	if tier := DetectColorTier(); tier != TierTrueColor {
		t.Fatalf("expected TierTrueColor, got %v", tier)
	}
	palTC := Resolve("grok-neon", core.ColorsConfig{})
	pill := palTC.Pill(palTC.Model, " ✦ Pro ", false)
	if strings.Contains(pill, "\x1b[48;") || !strings.Contains(pill, "\x1b[38;2;0;245;212m") {
		t.Fatalf("expected pure foreground TrueColor pill in grok-neon, got %q", pill)
	}
	palTCOptIn := Resolve("grok-neon", core.ColorsConfig{PillBg: "#111822"})
	pillOptIn := palTCOptIn.Pill(palTCOptIn.Model, " ✦ Pro ", false)
	if !strings.Contains(pillOptIn, "\x1b[48;2;17;24;34m") || !strings.Contains(pillOptIn, "\x1b[38;2;0;245;212m") {
		t.Fatalf("expected opt-in TrueColor pill bg+fg in grok-neon, got %q", pillOptIn)
	}

	// ANSI-16 baseline
	t.Setenv("COLORTERM", "")
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("TERM", "vt100")
	if tier := DetectColorTier(); tier != TierANSI16 {
		t.Fatalf("expected TierANSI16 for vt100, got %v", tier)
	}
}

func TestOSC8CapabilityAndGrouping(t *testing.T) {
	t.Setenv("AGY_HUD_OSC8", "")
	t.Setenv("NO_COLOR", "")
	t.Setenv("STY", "")
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("SSH_CLIENT", "")
	t.Setenv("SSH_TTY", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "Ghostty")

	cfg := core.DefaultConfig() // OSC8Links=false, OSC8Actions=false by default (pure-Go PTY handles clicks)
	if cfg.OSC8Links || cfg.OSC8Actions {
		t.Fatalf("expected DefaultConfig().OSC8Links=false and OSC8Actions=false, got %v/%v", cfg.OSC8Links, cfg.OSC8Actions)
	}
	// Default config keeps both external file/web links and agy-hud:// actions unwrapped (zero OSC 8 popups).
	if got := WrapOSC8("pill-proj", "cursor://file/Users/dev/app/main.go:12", "main.go", cfg); got != "main.go" {
		t.Fatalf("expected unwrapped link when OSC8Links=false by default, got %q", got)
	}
	if got := WrapOSC8("preset", "agy-hud://preset/next?s=c1", "[◈ Std]", cfg); got != "[◈ Std]" {
		t.Fatalf("expected unwrapped action link when OSC8Actions=false by default, got %q", got)
	}

	// Explicit opt-in for OSC8Actions wraps agy-hud:// actions cleanly.
	cfgAct := cfg
	cfgAct.OSC8Actions = true
	if got := WrapOSC8("preset", "agy-hud://preset/next?s=c1", "[◈ Std]", cfgAct); !strings.HasPrefix(got, "\x1b]8;id=preset;agy-hud://preset/next?s=c1\x07") {
		t.Fatalf("expected wrapped action link when OSC8Actions=true, got %q", got)
	}

	// Explicit opt-in for OSC8Links wraps file links with id-grouped OSC 8 hyperlinks.
	cfg.OSC8Links = true
	gotFile := WrapOSC8("pill-proj", "cursor://file/Users/dev/app/main.go:12", "main.go", cfg)
	wantFile := "\x1b]8;id=pill-proj;cursor://file/Users/dev/app/main.go:12\x07main.go\x1b]8;;\x07"
	if gotFile != wantFile {
		t.Fatalf("WrapOSC8 file link = %q, want %q", gotFile, wantFile)
	}

	// Auto-disabled in GNU screen
	t.Setenv("TERM", "screen-256color")
	if got := WrapOSC8("p", "https://github.com", "gh", cfg); got != "gh" {
		t.Fatalf("expected OSC8 disabled in GNU screen, got %q", got)
	}

	// Auto-disabled in Apple_Terminal over SSH
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "Apple_Terminal")
	t.Setenv("SSH_CONNECTION", "10.0.0.1 55112 10.0.0.2 22")
	if got := WrapOSC8("p", "https://github.com", "gh", cfg); got != "gh" {
		t.Fatalf("expected OSC8 disabled in Apple_Terminal over SSH, got %q", got)
	}
}

func TestEditorFileURISchemes(t *testing.T) {
	if got := EditorFileURI("cursor", "/Users/dev/my repo/main.go", 42); got != "cursor://file/Users/dev/my%20repo/main.go:42" {
		t.Fatalf("cursor URI = %q", got)
	}
	if got := EditorFileURI("vscode", "/Users/dev/app.go", 10); got != "vscode://file/Users/dev/app.go:10" {
		t.Fatalf("vscode URI = %q", got)
	}
	if got := EditorFileURI("zed", "/Users/dev/app.go", 7); got != "zed://file/Users/dev/app.go:7" {
		t.Fatalf("zed URI = %q", got)
	}
	if got := EditorFileURI("idea", "/Users/dev/app.go", 99); got != "idea://open?file=%2FUsers%2Fdev%2Fapp.go&line=99" {
		t.Fatalf("idea URI = %q", got)
	}
	if got := EditorFileURI("file", "/Users/dev/app.go", 0); got != "file:///Users/dev/app.go" {
		t.Fatalf("file URI = %q", got)
	}
}
