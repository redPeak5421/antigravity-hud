package width

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestStripANSI(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "plain_ascii_zero_alloc",
			in:   "Gemini 3.1 Pro │ Ctx 68%",
			want: "Gemini 3.1 Pro │ Ctx 68%",
		},
		{
			name: "truecolor_fg_bg_and_sgr",
			in:   "\x1b[48;2;20;24;36m\x1b[38;2;56;189;248m ✦ Pro·High \x1b[0m",
			want: " ✦ Pro·High ",
		},
		{
			name: "osc8_bel_terminated",
			in:   "\x1b]8;id=pill-git;https://github.com/org/repo\x07\x1b[35m🌿 main*\x1b[0m\x1b]8;;\x07",
			want: "🌿 main*",
		},
		{
			name: "osc8_st_terminated",
			in:   "\x1b]8;id=file-1;cursor://file/Users/dev/main.go:42\x1b\\main.go:42\x1b]8;;\x1b\\",
			want: "main.go:42",
		},
		{
			name: "apc_kitty_and_dec_private_modes",
			in:   "\x1b[?2026h\x1b_Ga=T,f=100;AAAA\x1b\\hello\x1b[?2026l",
			want: "hello",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := StripANSI(tc.in); got != tc.want {
				t.Fatalf("StripANSI(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestVisibleWidthUnicodeAndANSI(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want int
	}{
		{"ascii", "hello world", 11},
		{"hud_box_and_bars", "│ ████░░░░ 68%", 14},
		{"braille_sparkline", "⣀⣄⣤⣦⣶⣷⣿", 7},
		{"cjk_ideographs", "中文测试", 8},
		{"japanese_kana", "こんにちは", 10},
		{"korean_hangul", "안녕하세요", 10},
		{"fullwidth_forms", "ＡＢＣ！", 8},
		{"emoji_single", "🧠🔋🌿🐝", 8},
		{"emoji_skin_tone", "👍🏽", 2},
		{"emoji_zwj_family", "👨‍👩‍👧‍👦", 2},
		{"emoji_zwj_technologist", "👩‍💻", 2},
		{"emoji_rainbow_flag", "🏳️‍🌈", 2},
		{"regional_indicator_flag", "🇺🇸🇯🇵", 4},
		{"combining_marks", "e\u0301a\u0308", 2},
		{"variation_selector_emoji_upgrade", "⚠\ufe0f", 2},
		{"variation_selector_text_default", "⚠", 1},
		{"styled_osc8_cjk_emoji", "\x1b]8;id=p1;vscode://file/tmp\x07\x1b[38;2;0;255;128m📁 项目-hud\x1b[0m\x1b]8;;\x07", 11},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := VisibleWidth(tc.in); got != tc.want {
				t.Fatalf("VisibleWidth(%q) = %d, want %d", tc.in, got, tc.want)
			}
		})
	}
}

func TestTruncatePreservesUTF8ZWJAndANSIReset(t *testing.T) {
	styled := "\x1b]8;id=x;https://example.com\x07\x1b[38;2;255;100;0m👨‍👩‍👧‍👦中文🚀abcdef\x1b[0m\x1b]8;;\x07"
	fullW := VisibleWidth(styled)
	for maxW := 1; maxW <= fullW+2; maxW++ {
		got := Truncate(styled, maxW, "…")
		if !utf8.ValidString(got) {
			t.Fatalf("Truncate produced invalid UTF-8 at maxW=%d: %q", maxW, got)
		}
		vw := VisibleWidth(got)
		if vw > maxW {
			t.Fatalf("Truncate visible width %d > maxW %d: %q", vw, maxW, got)
		}
		if maxW < fullW && strings.Contains(got, "\x1b[38;2;") && !strings.HasSuffix(got, "\x1b[0m") {
			t.Fatalf("expected trailing ANSI reset at maxW=%d, got %q", maxW, got)
		}
		// Ensure open OSC 8 link is properly closed.
		if strings.Contains(got, "\x1b]8;id=x;") && !strings.Contains(got, "\x1b]8;;\x07") && !strings.Contains(got, "\x1b]8;;\x1b\\") {
			t.Fatalf("expected unclosed OSC 8 link to be terminated at maxW=%d: %q", maxW, got)
		}
	}

	// Verify ZWJ family cluster (2 cells) is never cut in half when budget is 2 cells (maxW=3 with "…"):
	// budget = 3 - 1 = 2 -> entire family emoji fits!
	got3 := StripANSI(Truncate("👨‍👩‍👧‍👦abcdef", 3, "…"))
	if got3 != "👨‍👩‍👧‍👦…" {
		t.Fatalf("expected intact ZWJ cluster + ellipsis at maxW=3, got %q", got3)
	}
	// When maxW=2 with "…", budget = 1 -> 2-cell family emoji cannot fit in 1 cell, so only "…" is emitted (never half a ZWJ!).
	got2 := StripANSI(Truncate("👨‍👩‍👧‍👦abcdef", 2, "…"))
	if got2 != "…" {
		t.Fatalf("expected clean ellipsis without split ZWJ at maxW=2, got %q", got2)
	}

	// Verify Truncate never emits opening SGR/OSC8 from a cut-off next segment and resets SGR before ellipsis.
	twoSegs := "\x1b[48;2;20;24;36mabcd\x1b[0m\x1b]8;id=next;https://cut.example\x07\x1b[48;2;255;0;0m🚀efgh\x1b[0m\x1b]8;;\x07"
	trunc5 := Truncate(twoSegs, 5, "…")
	if strings.Contains(trunc5, "id=next") || strings.Contains(trunc5, "48;2;255;0;0") {
		t.Fatalf("Truncate leaked opening SGR/OSC8 from cut-off trailing segment: %q", trunc5)
	}
	pillBg := "\x1b[48;2;20;24;36mHelloWorld\x1b[0m"
	truncPill := Truncate(pillBg, 6, "…")
	if !strings.Contains(truncPill, "Hello\x1b[0m…\x1b[0m") {
		t.Fatalf("expected SGR reset before ellipsis so pill background never bleeds onto ellipsis, got %q", truncPill)
	}
}

func TestFormatPathFishAndCJK(t *testing.T) {
	t.Setenv("HOME", "/Users/dev")

	if got := FormatPath("/Users/dev/Development/Project/antigravity-hud", "", 0); got != "~/Development/Project/antigravity-hud" {
		t.Fatalf("levels=0 got %q", got)
	}
	if got := FormatPath("/Users/dev/Development/Project/antigravity-hud", "", 1); got != "antigravity-hud" {
		t.Fatalf("levels=1 got %q", got)
	}
	if got := FormatPath("/Users/dev/Development/Project/antigravity-hud", "", 2); got != "~/D/Project/antigravity-hud" {
		t.Fatalf("levels=2 got %q", got)
	}
	if got := AbbreviateFish("/Users/dev/.gemini/antigravity-cli/brain"); got != "~/.g/a/brain" {
		t.Fatalf("AbbreviateFish dotfile got %q", got)
	}

	// Subdirectory inside projectDir with CJK & ZWJ directory names.
	proj := "/Users/dev/项目根"
	cwd := "/Users/dev/项目根/👩‍💻模块/核心包/渲染器"
	gotSub := FormatPath(cwd, proj, 2)
	if !utf8.ValidString(gotSub) {
		t.Fatalf("invalid UTF-8 in FormatPath: %q", gotSub)
	}
	if gotSub != "项目根/👩‍💻/核/渲染器" {
		t.Fatalf("unexpected CJK+ZWJ subpath abbreviation: %q", gotSub)
	}
}

func TestResolveWidthWaterfall(t *testing.T) {
	t.Setenv("AGY_HUD_WIDTH", "95")
	t.Setenv("AGY_HUD_MARGIN", "")
	t.Setenv("COLUMNS", "140")

	// Step 1: AGY_HUD_WIDTH wins over stdinWidth & COLUMNS.
	if got := ResolveWidth(120); got != 95 {
		t.Fatalf("expected AGY_HUD_WIDTH=95, got %d", got)
	}

	// Step 1 with explicit margin.
	t.Setenv("AGY_HUD_MARGIN", "3")
	if got := ResolveWidth(120); got != 92 {
		t.Fatalf("expected 95-3=92, got %d", got)
	}

	// Step 2: stdinWidth wins when AGY_HUD_WIDTH is unset.
	t.Setenv("AGY_HUD_WIDTH", "")
	t.Setenv("AGY_HUD_MARGIN", "2")
	if got := ResolveWidth(130); got != 128 {
		t.Fatalf("expected stdinWidth 130-2=128, got %d", got)
	}

	// Step 4/5: Raw width uses COLUMNS when stdinWidth=0 and /dev/tty fails or succeeds.
	raw := ResolveRawWidth(0)
	if raw <= 0 {
		t.Fatalf("expected positive raw width, got %d", raw)
	}
}
