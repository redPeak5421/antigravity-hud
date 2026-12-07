package core

import "strings"

// Preset controls high-level density and widget visibility.
type Preset string

const (
	PresetZen      Preset = "zen"
	PresetCompact  Preset = "compact"
	PresetStandard Preset = "standard"
	PresetFull     Preset = "full"
)

// PresetCycleOrder defines the click-to-cycle preset order in the HUD.
// Zen stays explicitly selectable from DrawerTheme and Dashboard Tab 4 so
// single-clicking the preset pill never accidentally strips HUD telemetry.
var PresetCycleOrder = []Preset{
	PresetCompact,
	PresetStandard,
	PresetFull,
}

// NormalizePreset normalizes user or legacy preset names ("minimal" -> "zen", "essential" -> "standard").
func NormalizePreset(raw string) Preset {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "zen", "minimal":
		return PresetZen
	case "compact":
		return PresetCompact
	case "standard", "essential", "":
		return PresetStandard
	case "full":
		return PresetFull
	default:
		return PresetStandard
	}
}

// NextPreset returns the next preset in PresetCycleOrder.
// When currently in PresetZen, it returns PresetStandard so clicking the preset
// pill always restores full telemetry without cycling back into Zen.
func NextPreset(current Preset) Preset {
	norm := NormalizePreset(string(current))
	if norm == PresetZen {
		return PresetStandard
	}
	for i, p := range PresetCycleOrder {
		if p == norm {
			return PresetCycleOrder[(i+1)%len(PresetCycleOrder)]
		}
	}
	return PresetStandard
}

// LineLayout controls multi-row vs condensed row packing.
type LineLayout string

const (
	LineLayoutExpanded LineLayout = "expanded"
	LineLayoutCompact  LineLayout = "compact"
)

// LineWrap controls narrow-terminal overflow handling.
type LineWrap string

const (
	LineWrapFold   LineWrap = "fold"
	LineWrapShed   LineWrap = "shed"
	LineWrapHybrid LineWrap = "hybrid"
)

// IconMode selects glyph compatibility across terminal fonts.
type IconMode string

const (
	IconModeUnicode  IconMode = "unicode"
	IconModeNerdFont IconMode = "nerdfont"
	IconModeASCII    IconMode = "ascii"
)

// BarStyle selects progress meter glyph rendering.
type BarStyle string

const (
	BarStyleSmooth  BarStyle = "smooth"  // 1/8th sub-cell blocks: ▏▎▍▌▋▊▉█
	BarStyleBlock   BarStyle = "block"   // Full/shaded blocks: █░
	BarStyleDot     BarStyle = "dot"     // Dots: ●·
	BarStyleBraille BarStyle = "braille" // Braille ramp: ⣀⣄⣤⣦⣶⣷⣿
	BarStyleASCII   BarStyle = "ascii"   // Pure ASCII: #-
)

// Canonical element identifiers for Config.ElementOrder.
const (
	ElementModel       = "model"
	ElementProject     = "project"
	ElementGit         = "git"
	ElementContext     = "context"
	ElementQuota       = "quota"
	ElementSpeed       = "speed"
	ElementEnvironment = "environment"
	ElementTools       = "tools"
	ElementAgents      = "agents"
	ElementTodos       = "todos"
	ElementMedia       = "media"
	ElementStash       = "stash"
	ElementPorts       = "ports"
	ElementControls    = "controls"
)

// BuiltInThemes lists curated built-in TrueColor / 256 / ANSI-16 themes.
var BuiltInThemes = []string{
	"antigravity",
	"grok-neon",
	"catppuccin",
	"tokyo-night",
	"nord",
	"gruvbox",
	"zen-mono",
	"light",
}

// NextTheme cycles through BuiltInThemes.
func NextTheme(current string) string {
	cur := strings.ToLower(strings.TrimSpace(current))
	for i, t := range BuiltInThemes {
		if t == cur {
			return BuiltInThemes[(i+1)%len(BuiltInThemes)]
		}
	}
	return BuiltInThemes[0]
}

// BuiltInLanguages lists curated built-in secondary-menu localization codes in cycle order.
var BuiltInLanguages = []string{
	"en",
	"zh-CN",
	"zh-TW",
	"ja",
	"ko",
	"ru",
	"fr",
	"de",
}

// NormalizeLanguage normalizes a language code or common locale alias to one of BuiltInLanguages.
// Unknown or empty values fall back safely to "en".
func NormalizeLanguage(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "en"
	}
	s = strings.ReplaceAll(s, "_", "-")
	if base, suffix, ok := strings.Cut(s, "."); ok {
		if suffix == "utf-8" || suffix == "utf8" {
			s = base
		}
	}
	switch s {
	case "en", "en-us", "en-gb", "english":
		return "en"
	case "zh", "zh-cn", "zh-hans", "zh-hans-cn", "cn", "zh-sg", "zh-hans-sg", "chs":
		return "zh-CN"
	case "zh-tw", "zh-hant", "zh-hant-tw", "tw", "hk", "zh-hk", "zh-hant-hk", "zh-mo", "cht":
		return "zh-TW"
	case "ja", "jp", "ja-jp", "japanese":
		return "ja"
	case "ko", "kr", "ko-kr", "korean":
		return "ko"
	case "ru", "ru-ru", "russian":
		return "ru"
	case "fr", "fr-fr", "fr-ca", "french":
		return "fr"
	case "de", "de-de", "de-at", "de-ch", "german":
		return "de"
	default:
		return "en"
	}
}

// NextLanguage cycles through BuiltInLanguages.
func NextLanguage(current string) string {
	cur := NormalizeLanguage(current)
	for i, lang := range BuiltInLanguages {
		if lang == cur {
			return BuiltInLanguages[(i+1)%len(BuiltInLanguages)]
		}
	}
	return BuiltInLanguages[0]
}

// Config is the complete user and workspace configuration schema for Antigravity HUD.
type Config struct {
	Preset          Preset            `json:"preset"`
	LineLayout      LineLayout        `json:"lineLayout"`
	LineWrap        LineWrap          `json:"lineWrap"`
	ElementOrder    []string          `json:"elementOrder"`
	Separator       string            `json:"separator"`
	PathLevels      int               `json:"pathLevels"`      // 0 = full path, 1..4 = trailing path segments
	IconMode        IconMode          `json:"iconMode"`        // "unicode" | "nerdfont" | "ascii"
	OSC8Links       bool              `json:"osc8Links"`       // file://, https://, cursor://, vscode://, zed:// (disabled by default)
	OSC8Actions     bool              `json:"osc8Actions"`     // agy-hud:// OSC 8 action links (disabled by default; pure-Go PTY mouse handles clicks)
	PreferredEditor string            `json:"preferredEditor"` // "auto" | "cursor" | "vscode" | "zed" | "idea" | "file"
	Git             GitConfig         `json:"git"`
	Display         DisplayConfig     `json:"display"`
	Thresholds      ThresholdsConfig  `json:"thresholds"`
	Checkpoints     CheckpointsConfig `json:"checkpoints"`
	Theme           string            `json:"theme"`
	Language        string            `json:"language"`
	Colors          ColorsConfig      `json:"colors"`
}

// GitConfig controls passive git repository telemetry enrichment.
type GitConfig struct {
	Enabled         bool `json:"enabled"`
	ShowDirty       bool `json:"showDirty"`
	ShowAheadBehind bool `json:"showAheadBehind"`
	ShowFileStats   bool `json:"showFileStats"`
	ShowStash       bool `json:"showStash"`
	ShowWorktree    bool `json:"showWorktree"`
	ShowCheckpoints bool `json:"showCheckpoints"`
	UseIcon         bool `json:"useIcon"`
	TimeoutMs       int  `json:"timeoutMs"`
	CacheTTLSeconds int  `json:"cacheTtlSeconds"`
}

// DisplayConfig controls per-widget visibility and formatting across 35+ toggles.
type DisplayConfig struct {
	ShowModel              bool     `json:"showModel"`
	ModelFormat            string   `json:"modelFormat"` // "full" | "compact" | "short"
	ShowProvider           bool     `json:"showProvider"`
	ShowEffort             bool     `json:"showEffort"`
	ShowProject            bool     `json:"showProject"`
	ShowSessionName        bool     `json:"showSessionName"`
	ShowLaunchDir          bool     `json:"showLaunchDir"`
	ShowContextBar         bool     `json:"showContextBar"`
	BarWidth               int      `json:"barWidth"`     // 0 = responsive auto (4..10), >0 = fixed cells
	BarStyle               BarStyle `json:"barStyle"`     // "smooth" | "block" | "dot" | "braille" | "ascii"
	ContextValue           string   `json:"contextValue"` // "percent" | "tokens" | "remaining" | "both"
	ShowTokenBreakdown     bool     `json:"showTokenBreakdown"`
	ShowCompactionForecast bool     `json:"showCompactionForecast"`
	ShowQuota              bool     `json:"showQuota"`
	QuotaBarEnabled        bool     `json:"quotaBarEnabled"`
	ShowResetTimer         bool     `json:"showResetTimer"`
	ShowQuotaPace          bool     `json:"showQuotaPace"`
	ShowBankedResets       bool     `json:"showBankedResets"`
	ShowCost               bool     `json:"showCost"`
	ShowSpeed              bool     `json:"showSpeed"`
	ShowSparkline          bool     `json:"showSparkline"`
	ShowDuration           bool     `json:"showDuration"`
	ShowConfigCounts       bool     `json:"showConfigCounts"`
	ShowSandbox            bool     `json:"showSandbox"`
	ShowCycleMode          bool     `json:"showCycleMode"`
	ShowVimMode            bool     `json:"showVimMode"`
	ShowTools              bool     `json:"showTools"`
	ShowAgents             bool     `json:"showAgents"`
	ShowSwarm              bool     `json:"showSwarm"`
	ShowTodos              bool     `json:"showTodos"`
	ShowMedia              bool     `json:"showMedia"`
	ShowClipboard          bool     `json:"showClipboard"`
	ShowRecentScreenshots  bool     `json:"showRecentScreenshots"`
	ShowCheckpoints        bool     `json:"showCheckpoints"`
	ShowStash              bool     `json:"showStash"`
	ShowPorts              bool     `json:"showPorts"`
	ShowPresetPill         bool     `json:"showPresetPill"`
	ShowThemePill          bool     `json:"showThemePill"`
}

// ThresholdsConfig defines percentage and size thresholds for semantic alerts.
type ThresholdsConfig struct {
	ContextWarning     float64 `json:"contextWarning"`     // Context used % for yellow/amber warning (default 60)
	ContextCompactSoon float64 `json:"contextCompactSoon"` // Context used % for compact-soon alert (default 80)
	ContextCritical    float64 `json:"contextCritical"`    // Context used % for red critical alert (default 90)
	QuotaLowWarning    float64 `json:"quotaLowWarning"`    // Remaining quota % for warning (default 30)
	QuotaLowCritical   float64 `json:"quotaLowCritical"`   // Remaining quota % for critical (default 10)
	UsageWarning       float64 `json:"usageWarning"`       // Used quota % alias (default 70)
	UsageCritical      float64 `json:"usageCritical"`      // Used quota % alias (default 90)
	MediaLargeBytes    int64   `json:"mediaLargeBytes"`    // Byte threshold for clipboard compression hint (default 1 MiB)
	CostMinUSD         float64 `json:"costMinUsd"`         // Signal-to-noise minimum cost to display (default 0.005)
}

// CheckpointsConfig configures Git Shadow Checkpoints (`git stash create` on turns).
type CheckpointsConfig struct {
	AutoCheckpoint        bool  `json:"autoCheckpoint"`
	MaxCheckpoints        int   `json:"maxCheckpoints"`
	MaxUntrackedFileBytes int64 `json:"maxUntrackedFileBytes"`
}

// ColorsConfig allows per-token color overrides (ANSI-16 name, "0".."255", or "#RRGGBB").
type ColorsConfig struct {
	Model       string `json:"model,omitempty"`
	Effort      string `json:"effort,omitempty"`
	Project     string `json:"project,omitempty"`
	GitBranch   string `json:"gitBranch,omitempty"`
	GitDirty    string `json:"gitDirty,omitempty"`
	GitAdded    string `json:"gitAdded,omitempty"`
	GitDeleted  string `json:"gitDeleted,omitempty"`
	OK          string `json:"ok,omitempty"`
	Warning     string `json:"warning,omitempty"`
	CompactSoon string `json:"compactSoon,omitempty"`
	Critical    string `json:"critical,omitempty"`
	Muted       string `json:"muted,omitempty"`
	Border      string `json:"border,omitempty"`
	Accent      string `json:"accent,omitempty"`
	PillBg      string `json:"pillBg,omitempty"`
	PillFg      string `json:"pillFg,omitempty"`
	HoverBg     string `json:"hoverBg,omitempty"`
	HoverFg     string `json:"hoverFg,omitempty"`
	ToolRunning string `json:"toolRunning,omitempty"`
	ToolDone    string `json:"toolDone,omitempty"`
	ToolError   string `json:"toolError,omitempty"`
	Agent       string `json:"agent,omitempty"`
	Media       string `json:"media,omitempty"`
	Stash       string `json:"stash,omitempty"`
}

// DefaultElementOrder returns a fresh slice of the default HUD element ordering.
func DefaultElementOrder() []string {
	return []string{
		ElementModel,
		ElementProject,
		ElementGit,
		ElementContext,
		ElementQuota,
		ElementSpeed,
		ElementEnvironment,
		ElementTools,
		ElementAgents,
		ElementTodos,
		ElementMedia,
		ElementStash,
		ElementPorts,
		ElementControls,
	}
}

// DefaultConfig returns the zero-config out-of-the-box Standard configuration.
func DefaultConfig() Config {
	return Config{
		Preset:          PresetStandard,
		LineLayout:      LineLayoutExpanded,
		LineWrap:        LineWrapHybrid,
		ElementOrder:    DefaultElementOrder(),
		Separator:       " │ ",
		PathLevels:      2,
		IconMode:        IconModeUnicode,
		OSC8Links:       false,
		OSC8Actions:     false,
		PreferredEditor: "auto",
		Git: GitConfig{
			Enabled:         true,
			ShowDirty:       true,
			ShowAheadBehind: true,
			ShowFileStats:   true,
			ShowStash:       false,
			ShowWorktree:    true,
			ShowCheckpoints: true,
			UseIcon:         true,
			TimeoutMs:       150,
			CacheTTLSeconds: 2,
		},
		Display: DisplayConfig{
			ShowModel:              true,
			ModelFormat:            "compact",
			ShowProvider:           false,
			ShowEffort:             true,
			ShowProject:            true,
			ShowSessionName:        false,
			ShowLaunchDir:          true,
			ShowContextBar:         true,
			BarWidth:               8,
			BarStyle:               BarStyleSmooth,
			ContextValue:           "both",
			ShowTokenBreakdown:     false,
			ShowCompactionForecast: true,
			ShowQuota:              true,
			QuotaBarEnabled:        false,
			ShowResetTimer:         true,
			ShowQuotaPace:          true,
			ShowBankedResets:       true,
			ShowCost:               true,
			ShowSpeed:              true,
			ShowSparkline:          true,
			ShowDuration:           true,
			ShowConfigCounts:       false,
			ShowSandbox:            false,
			ShowCycleMode:          true,
			ShowVimMode:            true,
			ShowTools:              true,
			ShowAgents:             true,
			ShowSwarm:              true,
			ShowTodos:              true,
			ShowMedia:              true,
			ShowClipboard:          false,
			ShowRecentScreenshots:  false,
			ShowCheckpoints:        true,
			ShowStash:              true,
			ShowPorts:              true,
			ShowPresetPill:         true,
			ShowThemePill:          false,
		},
		Thresholds: ThresholdsConfig{
			ContextWarning:     60,
			ContextCompactSoon: 80,
			ContextCritical:    90,
			QuotaLowWarning:    30,
			QuotaLowCritical:   10,
			UsageWarning:       70,
			UsageCritical:      90,
			MediaLargeBytes:    1 << 20, // 1 MiB
			CostMinUSD:         0.005,
		},
		Checkpoints: CheckpointsConfig{
			AutoCheckpoint:        true,
			MaxCheckpoints:        25,
			MaxUntrackedFileBytes: 1 << 20, // 1 MiB
		},
		Theme:    "antigravity",
		Language: "en",
		Colors:   ColorsConfig{},
	}
}

// PresetConfig returns a complete Config initialized to the given preset.
func PresetConfig(preset Preset) Config {
	return ApplyPreset(DefaultConfig(), preset)
}

// ApplyPreset overlays the density and widget toggles of preset onto cfg,
// preserving user preferences like Theme, Language, Colors, IconMode, OSC8Links, and Thresholds.
func ApplyPreset(cfg Config, preset Preset) Config {
	p := NormalizePreset(string(preset))
	cfg.Preset = p
	cfg.Language = NormalizeLanguage(cfg.Language)

	switch p {
	case PresetZen:
		cfg.LineLayout = LineLayoutCompact
		cfg.PathLevels = 1
		cfg.Git.ShowAheadBehind = false
		cfg.Git.ShowFileStats = false
		cfg.Git.ShowStash = false
		cfg.Git.ShowCheckpoints = false
		cfg.Display.ModelFormat = "short"
		cfg.Display.ShowProject = false
		cfg.Display.ShowSessionName = false
		cfg.Display.BarWidth = 6
		cfg.Display.ContextValue = "percent"
		cfg.Display.ShowTokenBreakdown = false
		cfg.Display.ShowCompactionForecast = false
		cfg.Display.ShowQuota = false
		cfg.Display.QuotaBarEnabled = false
		cfg.Display.ShowResetTimer = false
		cfg.Display.ShowQuotaPace = false
		cfg.Display.ShowBankedResets = false
		cfg.Display.ShowCost = false
		cfg.Display.ShowSpeed = false
		cfg.Display.ShowSparkline = false
		cfg.Display.ShowDuration = false
		cfg.Display.ShowConfigCounts = false
		cfg.Display.ShowSandbox = false
		cfg.Display.ShowTodos = false
		cfg.Display.ShowClipboard = false
		cfg.Display.ShowRecentScreenshots = false
		cfg.Display.ShowCheckpoints = false
		cfg.Display.ShowPorts = false
		cfg.Display.ShowThemePill = false

	case PresetCompact:
		cfg.LineLayout = LineLayoutCompact
		cfg.PathLevels = 1
		cfg.Git.ShowAheadBehind = true
		cfg.Git.ShowFileStats = true
		cfg.Git.ShowStash = false
		cfg.Display.ModelFormat = "compact"
		cfg.Display.ShowProject = true
		cfg.Display.BarWidth = 6
		cfg.Display.ContextValue = "percent"
		cfg.Display.ShowTokenBreakdown = false
		cfg.Display.ShowCompactionForecast = false
		cfg.Display.ShowQuota = true
		cfg.Display.QuotaBarEnabled = false
		cfg.Display.ShowResetTimer = false
		cfg.Display.ShowCost = true
		cfg.Display.ShowSpeed = false
		cfg.Display.ShowSparkline = false
		cfg.Display.ShowDuration = false
		cfg.Display.ShowConfigCounts = false
		cfg.Display.ShowSandbox = false
		cfg.Display.ShowClipboard = false
		cfg.Display.ShowRecentScreenshots = false
		cfg.Display.ShowThemePill = false

	case PresetStandard:
		std := DefaultConfig()
		std.Theme = cfg.Theme
		std.Language = cfg.Language
		std.Colors = cfg.Colors
		std.IconMode = cfg.IconMode
		std.OSC8Links = cfg.OSC8Links
		std.OSC8Actions = cfg.OSC8Actions
		std.PreferredEditor = cfg.PreferredEditor
		std.Thresholds = cfg.Thresholds
		std.Checkpoints = cfg.Checkpoints
		if len(cfg.ElementOrder) > 0 {
			std.ElementOrder = append([]string(nil), cfg.ElementOrder...)
		}
		return std

	case PresetFull:
		cfg.LineLayout = LineLayoutExpanded
		cfg.PathLevels = 3
		cfg.Git.ShowDirty = true
		cfg.Git.ShowAheadBehind = true
		cfg.Git.ShowFileStats = true
		cfg.Git.ShowStash = true
		cfg.Git.ShowWorktree = true
		cfg.Git.ShowCheckpoints = true
		cfg.Display.ShowModel = true
		cfg.Display.ModelFormat = "full"
		cfg.Display.ShowProvider = true
		cfg.Display.ShowEffort = true
		cfg.Display.ShowProject = true
		cfg.Display.ShowSessionName = true
		cfg.Display.ShowLaunchDir = true
		cfg.Display.ShowContextBar = true
		cfg.Display.BarWidth = 10
		cfg.Display.ContextValue = "both"
		cfg.Display.ShowTokenBreakdown = true
		cfg.Display.ShowCompactionForecast = true
		cfg.Display.ShowQuota = true
		cfg.Display.QuotaBarEnabled = true
		cfg.Display.ShowResetTimer = true
		cfg.Display.ShowQuotaPace = true
		cfg.Display.ShowBankedResets = true
		cfg.Display.ShowCost = true
		cfg.Display.ShowSpeed = true
		cfg.Display.ShowSparkline = true
		cfg.Display.ShowDuration = true
		cfg.Display.ShowConfigCounts = true
		cfg.Display.ShowSandbox = true
		cfg.Display.ShowCycleMode = true
		cfg.Display.ShowVimMode = true
		cfg.Display.ShowTools = true
		cfg.Display.ShowAgents = true
		cfg.Display.ShowSwarm = true
		cfg.Display.ShowTodos = true
		cfg.Display.ShowMedia = true
		cfg.Display.ShowClipboard = false
		cfg.Display.ShowRecentScreenshots = false
		cfg.Display.ShowCheckpoints = true
		cfg.Display.ShowStash = true
		cfg.Display.ShowPorts = true
		cfg.Display.ShowPresetPill = true
		cfg.Display.ShowThemePill = true
	}

	return cfg
}
