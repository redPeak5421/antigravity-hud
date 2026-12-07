package theme

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

// ColorTier describes the terminal's SGR color rendering capability.
type ColorTier int

const (
	TierNone      ColorTier = iota // NO_COLOR or TERM=dumb (zero SGR codes)
	TierANSI16                     // Standard 16-color SGR (30..37, 90..97)
	TierANSI256                    // 256-color SGR (\x1b[38;5;Nm), e.g. macOS Terminal.app
	TierTrueColor                  // 24-bit RGB SGR (\x1b[38;2;R;G;Bm, pure foreground by default)
)

func (t ColorTier) String() string {
	switch t {
	case TierNone:
		return "none"
	case TierANSI16:
		return "ansi16"
	case TierANSI256:
		return "ansi256"
	case TierTrueColor:
		return "truecolor"
	default:
		return "unknown"
	}
}

// ColorSpec represents a parsed color token capable of rendering at any ColorTier.
type ColorSpec struct {
	Valid  bool
	IsDim  bool
	HasRGB bool
	R, G, B uint8
	Has256 bool
	Idx256 uint8
	ANSI16 uint8 // 30..37 or 90..97 foreground SGR code
}

// Palette holds resolved semantic ColorSpecs for rendering the HUD and Drawers.
type Palette struct {
	Name        string
	Tier        ColorTier
	UsePillTint bool

	Model       ColorSpec
	Effort      ColorSpec
	Project     ColorSpec
	GitBranch   ColorSpec
	GitDirty    ColorSpec
	GitAdded    ColorSpec
	GitDeleted  ColorSpec
	OK          ColorSpec
	Warning     ColorSpec
	CompactSoon ColorSpec
	Critical    ColorSpec
	Muted       ColorSpec
	Border      ColorSpec
	Accent      ColorSpec
	PillBg      ColorSpec
	PillFg      ColorSpec
	HoverBg     ColorSpec
	HoverFg     ColorSpec
	ToolRunning ColorSpec
	ToolDone    ColorSpec
	ToolError   ColorSpec
	Agent       ColorSpec
	Media       ColorSpec
	Stash       ColorSpec
}

type rawPalette struct {
	usePillTint bool
	colors      core.ColorsConfig
}

var builtInRawPalettes = map[string]rawPalette{
	"antigravity": {
		usePillTint: false,
		colors: core.ColorsConfig{
			Model:       "#38BDF8",
			Effort:      "#A78BFA",
			Project:     "#60A5FA",
			GitBranch:   "#C084FC",
			GitDirty:    "#FBBF24",
			GitAdded:    "#34D399",
			GitDeleted:  "#F43F5E",
			OK:          "#34D399",
			Warning:     "#FBBF24",
			CompactSoon: "#F97316",
			Critical:    "#F43F5E",
			Muted:       "#94A3B8",
			Border:      "#64748B",
			Accent:      "#818CF8",
			PillBg:      "",
			PillFg:      "#E2E8F0",
			HoverBg:     "",
			HoverFg:     "#38BDF8",
			ToolRunning: "#38BDF8",
			ToolDone:    "#34D399",
			ToolError:   "#F43F5E",
			Agent:       "#A78BFA",
			Media:       "#2DD4BF",
			Stash:       "#F59E0B",
		},
	},
	"grok-neon": {
		usePillTint: false,
		colors: core.ColorsConfig{
			Model:       "#00F5D4",
			Effort:      "#F72585",
			Project:     "#4CC9F0",
			GitBranch:   "#B5179E",
			GitDirty:    "#FFBE0B",
			GitAdded:    "#2EC4B6",
			GitDeleted:  "#FF006E",
			OK:          "#00F5D4",
			Warning:     "#FFBE0B",
			CompactSoon: "#FB5607",
			Critical:    "#FF006E",
			Muted:       "#94A3B8",
			Border:      "#64748B",
			Accent:      "#00BBF9",
			PillBg:      "",
			PillFg:      "#EDF2F4",
			HoverBg:     "",
			HoverFg:     "#00F5D4",
			ToolRunning: "#00BBF9",
			ToolDone:    "#2EC4B6",
			ToolError:   "#FF006E",
			Agent:       "#9B5DE5",
			Media:       "#00F5D4",
			Stash:       "#FEE440",
		},
	},
	"catppuccin": {
		usePillTint: false,
		colors: core.ColorsConfig{
			Model:       "#89DCEB",
			Effort:      "#CBA6F7",
			Project:     "#89B4FA",
			GitBranch:   "#F5C2E7",
			GitDirty:    "#F9E2AF",
			GitAdded:    "#A6E3A1",
			GitDeleted:  "#F38BA8",
			OK:          "#A6E3A1",
			Warning:     "#F9E2AF",
			CompactSoon: "#FAB387",
			Critical:    "#F38BA8",
			Muted:       "#A6ADC8",
			Border:      "#7F849C",
			Accent:      "#CBA6F7",
			PillBg:      "",
			PillFg:      "#CDD6F4",
			HoverBg:     "",
			HoverFg:     "#CBA6F7",
			ToolRunning: "#89DCEB",
			ToolDone:    "#A6E3A1",
			ToolError:   "#F38BA8",
			Agent:       "#B4BEFE",
			Media:       "#94E2D5",
			Stash:       "#FAB387",
		},
	},
	"tokyo-night": {
		usePillTint: false,
		colors: core.ColorsConfig{
			Model:       "#7DCFFF",
			Effort:      "#BB9AF7",
			Project:     "#7AA2F7",
			GitBranch:   "#BB9AF7",
			GitDirty:    "#E0AF68",
			GitAdded:    "#9ECE6A",
			GitDeleted:  "#F7768E",
			OK:          "#9ECE6A",
			Warning:     "#E0AF68",
			CompactSoon: "#FF9E64",
			Critical:    "#F7768E",
			Muted:       "#9AA5CE",
			Border:      "#737AA2",
			Accent:      "#7AA2F7",
			PillBg:      "",
			PillFg:      "#C0CAF5",
			HoverBg:     "",
			HoverFg:     "#7DCFFF",
			ToolRunning: "#7DCFFF",
			ToolDone:    "#9ECE6A",
			ToolError:   "#F7768E",
			Agent:       "#BB9AF7",
			Media:       "#73DACA",
			Stash:       "#E0AF68",
		},
	},
	"nord": {
		usePillTint: false,
		colors: core.ColorsConfig{
			Model:       "#88C0D0",
			Effort:      "#B48EAD",
			Project:     "#81A1C1",
			GitBranch:   "#B48EAD",
			GitDirty:    "#EBCB8B",
			GitAdded:    "#A3BE8C",
			GitDeleted:  "#BF616A",
			OK:          "#A3BE8C",
			Warning:     "#EBCB8B",
			CompactSoon: "#D08770",
			Critical:    "#BF616A",
			Muted:       "#9099AB",
			Border:      "#7B88A1",
			Accent:      "#8FBCBB",
			PillBg:      "",
			PillFg:      "#ECEFF4",
			HoverBg:     "",
			HoverFg:     "#88C0D0",
			ToolRunning: "#88C0D0",
			ToolDone:    "#A3BE8C",
			ToolError:   "#BF616A",
			Agent:       "#81A1C1",
			Media:       "#8FBCBB",
			Stash:       "#EBCB8B",
		},
	},
	"gruvbox": {
		usePillTint: false,
		colors: core.ColorsConfig{
			Model:       "#83A598",
			Effort:      "#D3869B",
			Project:     "#8EC07C",
			GitBranch:   "#D3869B",
			GitDirty:    "#FABD2F",
			GitAdded:    "#B8BB26",
			GitDeleted:  "#FB4934",
			OK:          "#B8BB26",
			Warning:     "#FABD2F",
			CompactSoon: "#FE8019",
			Critical:    "#FB4934",
			Muted:       "#A89984",
			Border:      "#7C6F64",
			Accent:      "#FABD2F",
			PillBg:      "",
			PillFg:      "#EBDBB2",
			HoverBg:     "",
			HoverFg:     "#FABD2F",
			ToolRunning: "#83A598",
			ToolDone:    "#B8BB26",
			ToolError:   "#FB4934",
			Agent:       "#D3869B",
			Media:       "#8EC07C",
			Stash:       "#FE8019",
		},
	},
	"zen-mono": {
		usePillTint: false,
		colors: core.ColorsConfig{
			Model:       "#F3F4F6",
			Effort:      "#9CA3AF",
			Project:     "#D1D5DB",
			GitBranch:   "#9CA3AF",
			GitDirty:    "#E5E7EB",
			GitAdded:    "#D1D5DB",
			GitDeleted:  "#EF4444",
			OK:          "#D1D5DB",
			Warning:     "#FBBF24",
			CompactSoon: "#F97316",
			Critical:    "#EF4444",
			Muted:       "#9CA3AF",
			Border:      "#6B7280",
			Accent:      "#FFFFFF",
			PillBg:      "",
			PillFg:      "#E5E7EB",
			HoverBg:     "",
			HoverFg:     "#FFFFFF",
			ToolRunning: "#E5E7EB",
			ToolDone:    "#9CA3AF",
			ToolError:   "#EF4444",
			Agent:       "#D1D5DB",
			Media:       "#9CA3AF",
			Stash:       "#D1D5DB",
		},
	},
	"light": {
		usePillTint: false,
		colors: core.ColorsConfig{
			Model:       "#0284C7",
			Effort:      "#7C3AED",
			Project:     "#1D4ED8",
			GitBranch:   "#9333EA",
			GitDirty:    "#B45309",
			GitAdded:    "#15803D",
			GitDeleted:  "#BE123C",
			OK:          "#15803D",
			Warning:     "#B45309",
			CompactSoon: "#C2410C",
			Critical:    "#BE123C",
			Muted:       "#475569",
			Border:      "#64748B",
			Accent:      "#4F46E5",
			PillBg:      "",
			PillFg:      "#0F172A",
			HoverBg:     "",
			HoverFg:     "#0284C7",
			ToolRunning: "#0284C7",
			ToolDone:    "#15803D",
			ToolError:   "#BE123C",
			Agent:       "#7C3AED",
			Media:       "#0D9488",
			Stash:       "#D97706",
		},
	},
}

// NormalizeThemeName resolves a theme name (including "default" alias) to one of BuiltInThemes.
func NormalizeThemeName(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" || n == "default" {
		return "antigravity"
	}
	if _, ok := builtInRawPalettes[n]; ok {
		return n
	}
	return "antigravity"
}

// DetectColorTier detects the active terminal's color rendering tier from environment variables:
// NO_COLOR / TERM=dumb -> TierNone; TrueColor -> TierANSI256 (macOS Terminal.app) -> TierANSI16.
func DetectColorTier() ColorTier {
	if override := strings.ToLower(strings.TrimSpace(os.Getenv("AGY_HUD_COLOR_TIER"))); override != "" {
		switch override {
		case "none", "0", "off":
			return TierNone
		case "16", "ansi16":
			return TierANSI16
		case "256", "ansi256":
			return TierANSI256
		case "truecolor", "24bit":
			return TierTrueColor
		}
	}

	if strings.TrimSpace(os.Getenv("NO_COLOR")) != "" {
		return TierNone
	}
	term := strings.ToLower(strings.TrimSpace(os.Getenv("TERM")))
	if term == "dumb" {
		return TierNone
	}

	termProg := strings.TrimSpace(os.Getenv("TERM_PROGRAM"))
	// macOS default Terminal.app lacks 24-bit TrueColor; use 256-color nearest match unless COLORTERM explicitly overrides.
	colorTerm := strings.ToLower(strings.TrimSpace(os.Getenv("COLORTERM")))
	if strings.Contains(colorTerm, "truecolor") || strings.Contains(colorTerm, "24bit") {
		return TierTrueColor
	}

	if termProg == "Apple_Terminal" {
		return TierANSI256
	}

	switch strings.ToLower(termProg) {
	case "ghostty", "iterm.app", "wezterm", "vscode", "cursor", "zed", "warpterminal", "alacritty", "hyper", "rio":
		return TierTrueColor
	}
	if os.Getenv("KITTY_WINDOW_ID") != "" || os.Getenv("WT_SESSION") != "" || os.Getenv("WEZTERM_PANE") != "" || os.Getenv("GHOSTTY_RESOURCES_DIR") != "" {
		return TierTrueColor
	}

	if strings.Contains(term, "256color") || strings.Contains(term, "kitty") || strings.Contains(term, "ghostty") || strings.Contains(term, "wezterm") {
		if strings.Contains(term, "256color") {
			return TierANSI256
		}
		return TierTrueColor
	}

	return TierANSI16
}

// Resolve builds a Palette for themeName + per-token overrides at the detected ColorTier.
func Resolve(themeName string, overrides core.ColorsConfig) Palette {
	return ResolveWithTier(themeName, overrides, DetectColorTier())
}

// ResolveForSnapshot resolves the active Palette honoring SessionUIState.ActiveTheme overrides.
func ResolveForSnapshot(snap *core.HudSnapshot) Palette {
	if snap == nil {
		return Resolve("antigravity", core.ColorsConfig{})
	}
	tName := snap.Config.Theme
	if strings.TrimSpace(snap.UI.ActiveTheme) != "" {
		tName = snap.UI.ActiveTheme
	}
	return Resolve(tName, snap.Config.Colors)
}

// ResolveWithTier resolves a Palette at an explicit ColorTier (ideal for deterministic tests).
func ResolveWithTier(themeName string, overrides core.ColorsConfig, tier ColorTier) Palette {
	norm := NormalizeThemeName(themeName)
	base := builtInRawPalettes[norm]
	c := base.colors
	useTint := base.usePillTint

	applyOverride := func(dst *string, src string) {
		if s := strings.TrimSpace(src); s != "" {
			*dst = s
		}
	}
	if strings.TrimSpace(overrides.PillBg) != "" {
		useTint = true
	}
	applyOverride(&c.Model, overrides.Model)
	applyOverride(&c.Effort, overrides.Effort)
	applyOverride(&c.Project, overrides.Project)
	applyOverride(&c.GitBranch, overrides.GitBranch)
	applyOverride(&c.GitDirty, overrides.GitDirty)
	applyOverride(&c.GitAdded, overrides.GitAdded)
	applyOverride(&c.GitDeleted, overrides.GitDeleted)
	applyOverride(&c.OK, overrides.OK)
	applyOverride(&c.Warning, overrides.Warning)
	applyOverride(&c.CompactSoon, overrides.CompactSoon)
	applyOverride(&c.Critical, overrides.Critical)
	applyOverride(&c.Muted, overrides.Muted)
	applyOverride(&c.Border, overrides.Border)
	applyOverride(&c.Accent, overrides.Accent)
	applyOverride(&c.PillBg, overrides.PillBg)
	applyOverride(&c.PillFg, overrides.PillFg)
	applyOverride(&c.HoverBg, overrides.HoverBg)
	applyOverride(&c.HoverFg, overrides.HoverFg)
	applyOverride(&c.ToolRunning, overrides.ToolRunning)
	applyOverride(&c.ToolDone, overrides.ToolDone)
	applyOverride(&c.ToolError, overrides.ToolError)
	applyOverride(&c.Agent, overrides.Agent)
	applyOverride(&c.Media, overrides.Media)
	applyOverride(&c.Stash, overrides.Stash)

	return Palette{
		Name:        norm,
		Tier:        tier,
		UsePillTint: useTint && tier == TierTrueColor,
		Model:       ParseColor(c.Model),
		Effort:      ParseColor(c.Effort),
		Project:     ParseColor(c.Project),
		GitBranch:   ParseColor(c.GitBranch),
		GitDirty:    ParseColor(c.GitDirty),
		GitAdded:    ParseColor(c.GitAdded),
		GitDeleted:  ParseColor(c.GitDeleted),
		OK:          ParseColor(c.OK),
		Warning:     ParseColor(c.Warning),
		CompactSoon: ParseColor(c.CompactSoon),
		Critical:    ParseColor(c.Critical),
		Muted:       ParseColor(c.Muted),
		Border:      ParseColor(c.Border),
		Accent:      ParseColor(c.Accent),
		PillBg:      ParseColor(c.PillBg),
		PillFg:      ParseColor(c.PillFg),
		HoverBg:     ParseColor(c.HoverBg),
		HoverFg:     ParseColor(c.HoverFg),
		ToolRunning: ParseColor(c.ToolRunning),
		ToolDone:    ParseColor(c.ToolDone),
		ToolError:   ParseColor(c.ToolError),
		Agent:       ParseColor(c.Agent),
		Media:       ParseColor(c.Media),
		Stash:       ParseColor(c.Stash),
	}
}

// ParseColor parses "#RRGGBB", "#RGB", "0".."255" 256-color index, or ANSI-16 color names.
func ParseColor(token string) ColorSpec {
	t := strings.ToLower(strings.TrimSpace(token))
	if t == "" || t == "none" || t == "default" {
		return ColorSpec{}
	}
	if t == "dim" {
		return ColorSpec{Valid: true, IsDim: true, ANSI16: 90, Has256: true, Idx256: 242, HasRGB: true, R: 108, G: 112, B: 134}
	}

	// Hex #RRGGBB or #RGB
	if strings.HasPrefix(t, "#") {
		hex := t[1:]
		if len(hex) == 3 {
			r, err1 := strconv.ParseUint(strings.Repeat(hex[0:1], 2), 16, 8)
			g, err2 := strconv.ParseUint(strings.Repeat(hex[1:2], 2), 16, 8)
			b, err3 := strconv.ParseUint(strings.Repeat(hex[2:3], 2), 16, 8)
			if err1 == nil && err2 == nil && err3 == nil {
				return colorFromRGB(uint8(r), uint8(g), uint8(b))
			}
		}
		if len(hex) == 6 {
			r, err1 := strconv.ParseUint(hex[0:2], 16, 8)
			g, err2 := strconv.ParseUint(hex[2:4], 16, 8)
			b, err3 := strconv.ParseUint(hex[4:6], 16, 8)
			if err1 == nil && err2 == nil && err3 == nil {
				return colorFromRGB(uint8(r), uint8(g), uint8(b))
			}
		}
		return ColorSpec{}
	}

	// 256-color integer "0".."255"
	if idx, err := strconv.Atoi(t); err == nil && idx >= 0 && idx <= 255 {
		r, g, b := ansi256ToRGB(uint8(idx))
		return ColorSpec{
			Valid:  true,
			HasRGB: true,
			R:      r,
			G:      g,
			B:      b,
			Has256: true,
			Idx256: uint8(idx),
			ANSI16: rgbToANSI16(r, g, b),
		}
	}

	// ANSI-16 named colors
	switch strings.ReplaceAll(strings.ReplaceAll(t, "-", ""), "_", "") {
	case "black":
		return namedANSI16(30, 0, 0, 0, 0)
	case "red":
		return namedANSI16(31, 1, 205, 49, 49)
	case "green":
		return namedANSI16(32, 2, 13, 188, 121)
	case "yellow", "amber", "orange":
		return namedANSI16(33, 3, 229, 229, 16)
	case "blue":
		return namedANSI16(34, 4, 36, 114, 200)
	case "magenta", "purple":
		return namedANSI16(35, 5, 188, 63, 188)
	case "cyan":
		return namedANSI16(36, 6, 17, 168, 205)
	case "white":
		return namedANSI16(37, 7, 229, 229, 229)
	case "brightblack", "gray", "grey":
		return namedANSI16(90, 8, 102, 102, 102)
	case "brightred":
		return namedANSI16(91, 9, 241, 76, 76)
	case "brightgreen":
		return namedANSI16(92, 10, 35, 209, 139)
	case "brightyellow":
		return namedANSI16(93, 11, 245, 245, 67)
	case "brightblue":
		return namedANSI16(94, 12, 59, 142, 234)
	case "brightmagenta":
		return namedANSI16(95, 13, 214, 112, 214)
	case "brightcyan":
		return namedANSI16(96, 14, 41, 184, 219)
	case "brightwhite":
		return namedANSI16(97, 15, 255, 255, 255)
	}

	return ColorSpec{}
}

func namedANSI16(sgr uint8, idx256 uint8, r, g, b uint8) ColorSpec {
	return ColorSpec{
		Valid:  true,
		HasRGB: true,
		R:      r,
		G:      g,
		B:      b,
		Has256: true,
		Idx256: idx256,
		ANSI16: sgr,
	}
}

func colorFromRGB(r, g, b uint8) ColorSpec {
	return ColorSpec{
		Valid:  true,
		HasRGB: true,
		R:      r,
		G:      g,
		B:      b,
		Has256: true,
		Idx256: RGBToANSI256(r, g, b),
		ANSI16: rgbToANSI16(r, g, b),
	}
}

var cubeLevels = [6]int{0, 95, 135, 175, 215, 255}

// RGBToANSI256 maps an 8-bit RGB color to the closest xterm 256-color index
// across the 6x6x6 color cube (16..231) and the 24-step grayscale ramp (232..255).
func RGBToANSI256(r, g, b uint8) uint8 {
	ri := nearestCubeIndex(int(r))
	gi := nearestCubeIndex(int(g))
	bi := nearestCubeIndex(int(b))
	cubeIdx := uint8(16 + 36*ri + 6*gi + bi)
	cr, cg, cb := cubeLevels[ri], cubeLevels[gi], cubeLevels[bi]
	cubeDist := sqDist(int(r), int(g), int(b), cr, cg, cb)

	// Grayscale ramp 232..255 -> gray = 8 + 10*k for k in 0..23
	avg := (int(r) + int(g) + int(b)) / 3
	k := (avg - 3) / 10
	if k < 0 {
		k = 0
	} else if k > 23 {
		k = 23
	}
	grayVal := 8 + 10*k
	grayDist := sqDist(int(r), int(g), int(b), grayVal, grayVal, grayVal)
	if grayDist < cubeDist {
		return uint8(232 + k)
	}
	return cubeIdx
}

func nearestCubeIndex(v int) int {
	bestIdx := 0
	bestDiff := 1000
	for i, lvl := range cubeLevels {
		d := v - lvl
		if d < 0 {
			d = -d
		}
		if d < bestDiff {
			bestDiff = d
			bestIdx = i
		}
	}
	return bestIdx
}

func ansi256ToRGB(idx uint8) (uint8, uint8, uint8) {
	if idx < 16 {
		base := [16][3]uint8{
			{0, 0, 0}, {205, 49, 49}, {13, 188, 121}, {229, 229, 16},
			{36, 114, 200}, {188, 63, 188}, {17, 168, 205}, {229, 229, 229},
			{102, 102, 102}, {241, 76, 76}, {35, 209, 139}, {245, 245, 67},
			{59, 142, 234}, {214, 112, 214}, {41, 184, 219}, {255, 255, 255},
		}
		c := base[idx]
		return c[0], c[1], c[2]
	}
	if idx >= 232 {
		g := uint8(8 + 10*int(idx-232))
		return g, g, g
	}
	n := int(idx - 16)
	r := uint8(cubeLevels[(n/36)%6])
	g := uint8(cubeLevels[(n/6)%6])
	b := uint8(cubeLevels[n%6])
	return r, g, b
}

func rgbToANSI16(r, g, b uint8) uint8 {
	type entry struct {
		code    uint8
		r, g, b int
	}
	ansiTable := [16]entry{
		{30, 0, 0, 0},
		{31, 190, 40, 40},
		{32, 20, 180, 100},
		{33, 215, 180, 30},
		{34, 45, 110, 205},
		{35, 185, 65, 190},
		{36, 30, 175, 205},
		{37, 210, 215, 220},
		{90, 105, 112, 125},
		{91, 245, 80, 90},
		{92, 55, 220, 145},
		{93, 250, 220, 80},
		{94, 90, 160, 248},
		{95, 215, 135, 245},
		{96, 65, 215, 245},
		{97, 250, 252, 255},
	}
	bestCode := uint8(37)
	bestDist := 1 << 30
	for _, e := range ansiTable {
		d := sqDist(int(r), int(g), int(b), e.r, e.g, e.b)
		if d < bestDist {
			bestDist = d
			bestCode = e.code
		}
	}
	return bestCode
}

func sqDist(r1, g1, b1, r2, g2, b2 int) int {
	dr := r1 - r2
	dg := g1 - g2
	db := b1 - b2
	return dr*dr + dg*dg + db*db
}

// FGSeq returns the SGR foreground escape sequence for c at tier (or "" if TierNone/invalid).
func (p Palette) FGSeq(c ColorSpec) string {
	if !c.Valid || p.Tier == TierNone {
		return ""
	}
	switch p.Tier {
	case TierTrueColor:
		if c.HasRGB {
			return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", c.R, c.G, c.B)
		}
	case TierANSI256:
		if c.Has256 {
			return fmt.Sprintf("\x1b[38;5;%dm", c.Idx256)
		}
	}
	if c.IsDim {
		return "\x1b[2m"
	}
	if c.ANSI16 > 0 {
		return fmt.Sprintf("\x1b[%dm", c.ANSI16)
	}
	return ""
}

// BGSeq returns the SGR background escape sequence for c at tier (or "" if TierNone/invalid).
func (p Palette) BGSeq(c ColorSpec) string {
	if !c.Valid || p.Tier == TierNone {
		return ""
	}
	switch p.Tier {
	case TierTrueColor:
		if c.HasRGB {
			return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", c.R, c.G, c.B)
		}
	case TierANSI256:
		if c.Has256 {
			return fmt.Sprintf("\x1b[48;5;%dm", c.Idx256)
		}
	case TierANSI16:
		if c.ANSI16 >= 30 && c.ANSI16 <= 37 {
			return fmt.Sprintf("\x1b[%dm", c.ANSI16+10)
		}
		if c.ANSI16 >= 90 && c.ANSI16 <= 97 {
			return fmt.Sprintf("\x1b[%dm", c.ANSI16+10)
		}
	}
	return ""
}

// FG wraps text in foreground color c and resets (`\x1b[0m`). Returns text as-is in TierNone.
func (p Palette) FG(c ColorSpec, text string) string {
	if text == "" || p.Tier == TierNone || !c.Valid {
		return text
	}
	seq := p.FGSeq(c)
	if seq == "" {
		return text
	}
	return seq + text + "\x1b[0m"
}

// FGBold wraps text in bold + foreground color c and resets.
func (p Palette) FGBold(c ColorSpec, text string) string {
	if text == "" || p.Tier == TierNone {
		return text
	}
	seq := p.FGSeq(c)
	return "\x1b[1m" + seq + text + "\x1b[0m"
}

// Dim wraps text in muted foreground styling without `\x1b[2m` double-dimming on
// TrueColor/ANSI-256 terminals, falling back to `\x1b[2m` only for ANSI-16 or explicit "dim".
func (p Palette) Dim(text string) string {
	if text == "" || p.Tier == TierNone {
		return text
	}
	if p.Tier == TierANSI16 || p.Muted.IsDim || !p.Muted.Valid {
		return "\x1b[2m" + text + "\x1b[0m"
	}
	return p.FGSeq(p.Muted) + text + "\x1b[0m"
}

// Pill styles an interactive pill segment using pure foreground colors by default,
// applying background tints only when explicitly configured via colors.pillBg / colors.hoverBg.
func (p Palette) Pill(fg ColorSpec, text string, hovered bool) string {
	if text == "" || p.Tier == TierNone {
		return text
	}
	if hovered {
		hfg := p.FGSeq(p.HoverFg)
		if hfg == "" {
			hfg = p.FGSeq(fg)
		}
		if !p.HoverBg.Valid {
			return "\x1b[1;4m" + hfg + text + "\x1b[0m"
		}
		bg := p.BGSeq(p.HoverBg)
		return "\x1b[1m" + bg + hfg + text + "\x1b[0m"
	}
	if p.UsePillTint && p.PillBg.Valid {
		bg := p.BGSeq(p.PillBg)
		// Re-assert PillBg after any nested `\x1b[0m` inside text so the capsule tint stays contiguous.
		reasserted := strings.ReplaceAll(text, "\x1b[0m", "\x1b[0m"+bg)
		return bg + p.FGSeq(fg) + reasserted + "\x1b[0m"
	}
	if fg.Valid {
		return p.FGSeq(fg) + text + "\x1b[0m"
	}
	return text
}

// ContextColor selects the semantic color for a context usage percentage based on thresholds.
func (p Palette) ContextColor(usedPct float64, th core.ThresholdsConfig) ColorSpec {
	crit := th.ContextCritical
	if crit <= 0 {
		crit = 90
	}
	compact := th.ContextCompactSoon
	if compact <= 0 {
		compact = 80
	}
	warn := th.ContextWarning
	if warn <= 0 {
		warn = 60
	}
	switch {
	case usedPct >= crit:
		return p.Critical
	case usedPct >= compact:
		return p.CompactSoon
	case usedPct >= warn:
		return p.Warning
	default:
		return p.OK
	}
}

// QuotaRemainingColor selects the semantic color for remaining quota percentage (0..100).
func (p Palette) QuotaRemainingColor(remPct float64, th core.ThresholdsConfig) ColorSpec {
	crit := th.QuotaLowCritical
	if crit <= 0 {
		crit = 10
	}
	warn := th.QuotaLowWarning
	if warn <= 0 {
		warn = 30
	}
	switch {
	case remPct <= crit:
		return p.Critical
	case remPct <= warn:
		return p.Warning
	default:
		return p.OK
	}
}

// SupportsOSC8 reports whether the current terminal environment safely supports OSC 8 hyperlinks
// without rendering raw escape garbage.
// Auto-disabled in NO_COLOR, TERM=dumb, GNU screen, or Apple_Terminal over SSH.
func SupportsOSC8() bool {
	if override := strings.ToLower(strings.TrimSpace(os.Getenv("AGY_HUD_OSC8"))); override != "" {
		switch override {
		case "0", "false", "off", "no":
			return false
		case "1", "true", "on", "yes":
			return true
		}
	}
	if strings.TrimSpace(os.Getenv("NO_COLOR")) != "" {
		return false
	}
	term := strings.ToLower(strings.TrimSpace(os.Getenv("TERM")))
	if term == "dumb" {
		return false
	}
	// GNU screen corrupts or drops OSC 8 links unless bypassed.
	if strings.HasPrefix(term, "screen") || strings.TrimSpace(os.Getenv("STY")) != "" {
		return false
	}
	// Apple_Terminal over SSH lacks reliable OSC 8 support.
	if os.Getenv("TERM_PROGRAM") == "Apple_Terminal" && isSSH() {
		return false
	}
	return true
}

func isSSH() bool {
	return strings.TrimSpace(os.Getenv("SSH_CONNECTION")) != "" ||
		strings.TrimSpace(os.Getenv("SSH_CLIENT")) != "" ||
		strings.TrimSpace(os.Getenv("SSH_TTY")) != ""
}

// WrapOSC8 wraps text in a grokbuild-style `id=`-grouped OSC 8 hyperlink
// (`\x1b]8;id=<id>;<uri>\x07<text>\x1b]8;;\x07`) so multi-cell pills highlight as one unit
// without merging adjacent links.
// Automatically returns text unwrapped if capability checks or Config toggles disallow the URI.
func WrapOSC8(id, uri, text string, cfg core.Config) string {
	if text == "" || strings.TrimSpace(uri) == "" {
		return text
	}
	isAction := strings.HasPrefix(strings.ToLower(strings.TrimSpace(uri)), core.ActionScheme+"://")
	if isAction {
		if !cfg.OSC8Actions {
			return text
		}
	} else {
		if !cfg.OSC8Links {
			return text
		}
	}
	if !SupportsOSC8() {
		return text
	}

	safeID := sanitizeOSCField(id)
	safeURI := sanitizeOSCField(uri)
	if safeURI == "" {
		return text
	}
	if safeID != "" {
		return "\x1b]8;id=" + safeID + ";" + safeURI + "\x07" + text + "\x1b]8;;\x07"
	}
	return "\x1b]8;;" + safeURI + "\x07" + text + "\x1b]8;;\x07"
}

func sanitizeOSCField(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c == 0x7F || c == ';' {
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// DetectEditor resolves `"auto"` to cursor, vscode, zed, idea, or file based on env signals.
func DetectEditor(preferred string) string {
	pref := strings.ToLower(strings.TrimSpace(preferred))
	switch pref {
	case "cursor", "vscode", "code", "zed", "idea", "jetbrains", "file":
		if pref == "code" {
			return "vscode"
		}
		if pref == "jetbrains" {
			return "idea"
		}
		return pref
	}

	tp := strings.ToLower(strings.TrimSpace(os.Getenv("TERM_PROGRAM")))
	switch {
	case os.Getenv("CURSOR_TRACE_ID") != "" || tp == "cursor":
		return "cursor"
	case os.Getenv("VSCODE_IPC_HOOK_CLI") != "" || tp == "vscode":
		return "vscode"
	case os.Getenv("ZED_TERM") != "" || tp == "zed":
		return "zed"
	case strings.Contains(strings.ToLower(os.Getenv("TERMINAL_EMULATOR")), "jetbrains"):
		return "idea"
	default:
		return "file"
	}
}

// EditorFileURI constructs an IDE deep-link (`cursor://`, `vscode://`, `zed://`, `idea://`, `file://`)
// for opening path (and optional 1-based line number) directly on Cmd+Click / Ctrl+Click.
func EditorFileURI(editor, path string, line int) string {
	clean := strings.TrimSpace(path)
	if clean == "" {
		return ""
	}
	absPath := clean
	if !filepath.IsAbs(absPath) {
		if resolved, err := filepath.Abs(absPath); err == nil {
			absPath = resolved
		}
	}
	slashPath := filepath.ToSlash(absPath)
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}

	ed := DetectEditor(editor)
	encodedSegments := encodePathSegments(slashPath)

	switch ed {
	case "cursor":
		if line > 0 {
			return fmt.Sprintf("cursor://file%s:%d", encodedSegments, line)
		}
		return "cursor://file" + encodedSegments
	case "vscode":
		if line > 0 {
			return fmt.Sprintf("vscode://file%s:%d", encodedSegments, line)
		}
		return "vscode://file" + encodedSegments
	case "zed":
		if line > 0 {
			return fmt.Sprintf("zed://file%s:%d", encodedSegments, line)
		}
		return "zed://file" + encodedSegments
	case "idea":
		q := url.Values{}
		q.Set("file", absPath)
		if line > 0 {
			q.Set("line", strconv.Itoa(line))
		}
		return "idea://open?" + q.Encode()
	default:
		return "file://" + encodedSegments
	}
}

func encodePathSegments(slashPath string) string {
	parts := strings.Split(slashPath, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}
