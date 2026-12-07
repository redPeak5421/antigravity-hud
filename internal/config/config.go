package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

// KeyEntry represents a flattened dot-notation configuration key and its current string value.
type KeyEntry struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func (k KeyEntry) String() string {
	return k.Key + " = " + k.Value
}

// flexString accepts either a JSON string ("#ff5555", "cyan") or a JSON number (214)
// so 256-color integer tokens in user config.json files unmarshal cleanly.
type flexString struct {
	Set   bool
	Value string
}

func (fs *flexString) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err == nil {
		fs.Set = true
		fs.Value = s
		return nil
	}
	var num int
	if err := json.Unmarshal(trimmed, &num); err == nil {
		fs.Set = true
		fs.Value = strconv.Itoa(num)
		return nil
	}
	return errors.New("expected string or integer")
}

// flexPathLevels accepts integer 0..6 or "full" (mapped to 0).
type flexPathLevels struct {
	Set   bool
	Value int
}

func (fp *flexPathLevels) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var n int
	if err := json.Unmarshal(trimmed, &n); err == nil {
		fp.Set = true
		fp.Value = n
		return nil
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err == nil {
		ls := strings.ToLower(strings.TrimSpace(s))
		if ls == "full" || ls == "all" {
			fp.Set = true
			fp.Value = 0
			return nil
		}
		if parsed, err2 := strconv.Atoi(ls); err2 == nil {
			fp.Set = true
			fp.Value = parsed
			return nil
		}
	}
	return errors.New("expected integer or \"full\"")
}

type partialConfig struct {
	Preset          *string             `json:"preset"`
	LineLayout      *string             `json:"lineLayout"`
	LineWrap        *string             `json:"lineWrap"`
	ElementOrder    *[]string           `json:"elementOrder"`
	Separator       *string             `json:"separator"`
	PathLevels      flexPathLevels      `json:"pathLevels"`
	IconMode        *string             `json:"iconMode"`
	OSC8Links       *bool               `json:"osc8Links"`
	OSC8Actions     *bool               `json:"osc8Actions"`
	PreferredEditor *string             `json:"preferredEditor"`
	Git             *partialGit         `json:"git"`
	GitStatusLegacy *partialGit         `json:"gitStatus"` // claude-hud compatibility alias
	Display         *partialDisplay     `json:"display"`
	Thresholds      *partialThresholds  `json:"thresholds"`
	Checkpoints     *partialCheckpoints `json:"checkpoints"`
	Theme           *string             `json:"theme"`
	Language        *string             `json:"language"`
	Colors          *partialColors      `json:"colors"`
}

type partialGit struct {
	Enabled         *bool `json:"enabled"`
	ShowDirty       *bool `json:"showDirty"`
	ShowAheadBehind *bool `json:"showAheadBehind"`
	ShowFileStats   *bool `json:"showFileStats"`
	ShowStash       *bool `json:"showStash"`
	ShowWorktree    *bool `json:"showWorktree"`
	ShowCheckpoints *bool `json:"showCheckpoints"`
	UseIcon         *bool `json:"useIcon"`
	TimeoutMs       *int  `json:"timeoutMs"`
	CacheTTLSeconds *int  `json:"cacheTtlSeconds"`
}

type partialDisplay struct {
	ShowModel              *bool   `json:"showModel"`
	ModelFormat            *string `json:"modelFormat"`
	ShowProvider           *bool   `json:"showProvider"`
	ShowEffort             *bool   `json:"showEffort"`
	ShowProject            *bool   `json:"showProject"`
	ShowSessionName        *bool   `json:"showSessionName"`
	ShowLaunchDir          *bool   `json:"showLaunchDir"`
	ShowContextBar         *bool   `json:"showContextBar"`
	BarWidth               *int    `json:"barWidth"`
	BarStyle               *string `json:"barStyle"`
	ContextValue           *string `json:"contextValue"`
	ShowTokenBreakdown     *bool   `json:"showTokenBreakdown"`
	ShowCompactionForecast *bool   `json:"showCompactionForecast"`
	ShowQuota              *bool   `json:"showQuota"`
	ShowUsageLegacy        *bool   `json:"showUsage"`
	QuotaBarEnabled        *bool   `json:"quotaBarEnabled"`
	UsageBarLegacy         *bool   `json:"usageBarEnabled"`
	ShowResetTimer         *bool   `json:"showResetTimer"`
	ShowQuotaPace          *bool   `json:"showQuotaPace"`
	ShowBankedResets       *bool   `json:"showBankedResets"`
	ShowCost               *bool   `json:"showCost"`
	ShowSpeed              *bool   `json:"showSpeed"`
	ShowSparkline          *bool   `json:"showSparkline"`
	ShowDuration           *bool   `json:"showDuration"`
	ShowConfigCounts       *bool   `json:"showConfigCounts"`
	ShowSandbox            *bool   `json:"showSandbox"`
	ShowCycleMode          *bool   `json:"showCycleMode"`
	ShowVimMode            *bool   `json:"showVimMode"`
	ShowTools              *bool   `json:"showTools"`
	ShowAgents             *bool   `json:"showAgents"`
	ShowSwarm              *bool   `json:"showSwarm"`
	ShowTodos              *bool   `json:"showTodos"`
	ShowMedia              *bool   `json:"showMedia"`
	ShowClipboard          *bool   `json:"showClipboard"`
	ShowRecentScreenshots  *bool   `json:"showRecentScreenshots"`
	ShowCheckpoints        *bool   `json:"showCheckpoints"`
	ShowStash              *bool   `json:"showStash"`
	ShowPorts              *bool   `json:"showPorts"`
	ShowPresetPill         *bool   `json:"showPresetPill"`
	ShowThemePill          *bool   `json:"showThemePill"`
}

type partialThresholds struct {
	ContextWarning     *float64 `json:"contextWarning"`
	ContextCompactSoon *float64 `json:"contextCompactSoon"`
	ContextCritical    *float64 `json:"contextCritical"`
	QuotaLowWarning    *float64 `json:"quotaLowWarning"`
	QuotaLowCritical   *float64 `json:"quotaLowCritical"`
	UsageWarning       *float64 `json:"usageWarning"`
	UsageCritical      *float64 `json:"usageCritical"`
	MediaLargeBytes    *int64   `json:"mediaLargeBytes"`
	CostMinUSD         *float64 `json:"costMinUsd"`
}

type partialCheckpoints struct {
	AutoCheckpoint        *bool  `json:"autoCheckpoint"`
	MaxCheckpoints        *int   `json:"maxCheckpoints"`
	MaxUntrackedFileBytes *int64 `json:"maxUntrackedFileBytes"`
}

type partialColors struct {
	Model       flexString `json:"model"`
	Effort      flexString `json:"effort"`
	Project     flexString `json:"project"`
	GitBranch   flexString `json:"gitBranch"`
	GitDirty    flexString `json:"gitDirty"`
	GitAdded    flexString `json:"gitAdded"`
	GitDeleted  flexString `json:"gitDeleted"`
	OK          flexString `json:"ok"`
	Warning     flexString `json:"warning"`
	CompactSoon flexString `json:"compactSoon"`
	Critical    flexString `json:"critical"`
	Muted       flexString `json:"muted"`
	Border      flexString `json:"border"`
	Accent      flexString `json:"accent"`
	PillBg      flexString `json:"pillBg"`
	PillFg      flexString `json:"pillFg"`
	HoverBg     flexString `json:"hoverBg"`
	HoverFg     flexString `json:"hoverFg"`
	ToolRunning flexString `json:"toolRunning"`
	ToolDone    flexString `json:"toolDone"`
	ToolError   flexString `json:"toolError"`
	Agent       flexString `json:"agent"`
	Media       flexString `json:"media"`
	Stash       flexString `json:"stash"`
}

// Load deep-merges DefaultConfig() across all existing JSON files in core.ConfigPaths(projectDir)
// (preserving unspecified booleans!), applies AGY_HUD_PRESET / AGY_HUD_THEME / AGY_HUD_LANG /
// AGY_HUD_LANGUAGE / NO_COLOR env overrides, and fail-safely validates all enums and numeric ranges
// so corrupt JSON never crashes.
func Load(projectDir string) core.Config {
	cfg := core.DefaultConfig()
	for _, path := range core.ConfigPaths(projectDir) {
		mergeFile(&cfg, path)
	}
	applyEnvOverrides(&cfg)
	return Validate(cfg)
}

func mergeFile(cfg *core.Config, path string) {
	var raw map[string]json.RawMessage
	if err := core.ReadJSONSafe(path, &raw); err != nil {
		return
	}

	var p partialConfig
	// Decode each top-level section independently so a type error in one field
	// never discards valid settings in sibling sections of the same file.
	decodeField := func(key string, dst any) {
		if b, ok := raw[key]; ok {
			_ = json.Unmarshal(b, dst)
		}
	}
	decodeField("preset", &p.Preset)
	decodeField("lineLayout", &p.LineLayout)
	decodeField("lineWrap", &p.LineWrap)
	decodeField("elementOrder", &p.ElementOrder)
	decodeField("separator", &p.Separator)
	decodeField("pathLevels", &p.PathLevels)
	decodeField("iconMode", &p.IconMode)
	decodeField("osc8Links", &p.OSC8Links)
	decodeField("osc8Actions", &p.OSC8Actions)
	decodeField("preferredEditor", &p.PreferredEditor)
	decodeField("git", &p.Git)
	decodeField("gitStatus", &p.GitStatusLegacy)
	decodeField("display", &p.Display)
	decodeField("thresholds", &p.Thresholds)
	decodeField("checkpoints", &p.Checkpoints)
	decodeField("theme", &p.Theme)
	decodeField("language", &p.Language)
	decodeField("colors", &p.Colors)

	applyPartial(cfg, &p)
}

func applyPartial(cfg *core.Config, p *partialConfig) {
	if p == nil {
		return
	}
	// Apply preset base first if specified in this layer, so explicit toggles in the
	// same file override the preset cleanly without wiping unspecified preset defaults.
	if p.Preset != nil && strings.TrimSpace(*p.Preset) != "" {
		*cfg = core.ApplyPreset(*cfg, core.NormalizePreset(*p.Preset))
	}
	if p.LineLayout != nil {
		cfg.LineLayout = core.LineLayout(strings.ToLower(strings.TrimSpace(*p.LineLayout)))
	}
	if p.LineWrap != nil {
		cfg.LineWrap = core.LineWrap(strings.ToLower(strings.TrimSpace(*p.LineWrap)))
	}
	if p.ElementOrder != nil {
		cfg.ElementOrder = append([]string(nil), (*p.ElementOrder)...)
	}
	if p.Separator != nil {
		cfg.Separator = *p.Separator
	}
	if p.PathLevels.Set {
		cfg.PathLevels = p.PathLevels.Value
	}
	if p.IconMode != nil {
		cfg.IconMode = core.IconMode(strings.ToLower(strings.TrimSpace(*p.IconMode)))
	}
	if p.OSC8Links != nil {
		cfg.OSC8Links = *p.OSC8Links
	}
	if p.OSC8Actions != nil {
		cfg.OSC8Actions = *p.OSC8Actions
	}
	if p.PreferredEditor != nil {
		cfg.PreferredEditor = strings.ToLower(strings.TrimSpace(*p.PreferredEditor))
	}
	if p.Theme != nil && strings.TrimSpace(*p.Theme) != "" {
		cfg.Theme = strings.ToLower(strings.TrimSpace(*p.Theme))
	}
	if p.Language != nil && strings.TrimSpace(*p.Language) != "" {
		cfg.Language = core.NormalizeLanguage(*p.Language)
	}

	applyGitPartial(&cfg.Git, p.GitStatusLegacy)
	applyGitPartial(&cfg.Git, p.Git)
	applyDisplayPartial(&cfg.Display, p.Display)
	applyThresholdsPartial(&cfg.Thresholds, p.Thresholds)
	applyCheckpointsPartial(&cfg.Checkpoints, p.Checkpoints)
	applyColorsPartial(&cfg.Colors, p.Colors)
}

func applyGitPartial(dst *core.GitConfig, src *partialGit) {
	if src == nil {
		return
	}
	if src.Enabled != nil {
		dst.Enabled = *src.Enabled
	}
	if src.ShowDirty != nil {
		dst.ShowDirty = *src.ShowDirty
	}
	if src.ShowAheadBehind != nil {
		dst.ShowAheadBehind = *src.ShowAheadBehind
	}
	if src.ShowFileStats != nil {
		dst.ShowFileStats = *src.ShowFileStats
	}
	if src.ShowStash != nil {
		dst.ShowStash = *src.ShowStash
	}
	if src.ShowWorktree != nil {
		dst.ShowWorktree = *src.ShowWorktree
	}
	if src.ShowCheckpoints != nil {
		dst.ShowCheckpoints = *src.ShowCheckpoints
	}
	if src.UseIcon != nil {
		dst.UseIcon = *src.UseIcon
	}
	if src.TimeoutMs != nil {
		dst.TimeoutMs = *src.TimeoutMs
	}
	if src.CacheTTLSeconds != nil {
		dst.CacheTTLSeconds = *src.CacheTTLSeconds
	}
}

func applyDisplayPartial(dst *core.DisplayConfig, src *partialDisplay) {
	if src == nil {
		return
	}
	if src.ShowModel != nil {
		dst.ShowModel = *src.ShowModel
	}
	if src.ModelFormat != nil {
		dst.ModelFormat = strings.ToLower(strings.TrimSpace(*src.ModelFormat))
	}
	if src.ShowProvider != nil {
		dst.ShowProvider = *src.ShowProvider
	}
	if src.ShowEffort != nil {
		dst.ShowEffort = *src.ShowEffort
	}
	if src.ShowProject != nil {
		dst.ShowProject = *src.ShowProject
	}
	if src.ShowSessionName != nil {
		dst.ShowSessionName = *src.ShowSessionName
	}
	if src.ShowLaunchDir != nil {
		dst.ShowLaunchDir = *src.ShowLaunchDir
	}
	if src.ShowContextBar != nil {
		dst.ShowContextBar = *src.ShowContextBar
	}
	if src.BarWidth != nil {
		dst.BarWidth = *src.BarWidth
	}
	if src.BarStyle != nil {
		dst.BarStyle = core.BarStyle(strings.ToLower(strings.TrimSpace(*src.BarStyle)))
	}
	if src.ContextValue != nil {
		dst.ContextValue = strings.ToLower(strings.TrimSpace(*src.ContextValue))
	}
	if src.ShowTokenBreakdown != nil {
		dst.ShowTokenBreakdown = *src.ShowTokenBreakdown
	}
	if src.ShowCompactionForecast != nil {
		dst.ShowCompactionForecast = *src.ShowCompactionForecast
	}
	if src.ShowUsageLegacy != nil {
		dst.ShowQuota = *src.ShowUsageLegacy
	}
	if src.ShowQuota != nil {
		dst.ShowQuota = *src.ShowQuota
	}
	if src.UsageBarLegacy != nil {
		dst.QuotaBarEnabled = *src.UsageBarLegacy
	}
	if src.QuotaBarEnabled != nil {
		dst.QuotaBarEnabled = *src.QuotaBarEnabled
	}
	if src.ShowResetTimer != nil {
		dst.ShowResetTimer = *src.ShowResetTimer
	}
	if src.ShowQuotaPace != nil {
		dst.ShowQuotaPace = *src.ShowQuotaPace
	}
	if src.ShowBankedResets != nil {
		dst.ShowBankedResets = *src.ShowBankedResets
	}
	if src.ShowCost != nil {
		dst.ShowCost = *src.ShowCost
	}
	if src.ShowSpeed != nil {
		dst.ShowSpeed = *src.ShowSpeed
	}
	if src.ShowSparkline != nil {
		dst.ShowSparkline = *src.ShowSparkline
	}
	if src.ShowDuration != nil {
		dst.ShowDuration = *src.ShowDuration
	}
	if src.ShowConfigCounts != nil {
		dst.ShowConfigCounts = *src.ShowConfigCounts
	}
	if src.ShowSandbox != nil {
		dst.ShowSandbox = *src.ShowSandbox
	}
	if src.ShowCycleMode != nil {
		dst.ShowCycleMode = *src.ShowCycleMode
	}
	if src.ShowVimMode != nil {
		dst.ShowVimMode = *src.ShowVimMode
	}
	if src.ShowTools != nil {
		dst.ShowTools = *src.ShowTools
	}
	if src.ShowAgents != nil {
		dst.ShowAgents = *src.ShowAgents
	}
	if src.ShowSwarm != nil {
		dst.ShowSwarm = *src.ShowSwarm
	}
	if src.ShowTodos != nil {
		dst.ShowTodos = *src.ShowTodos
	}
	if src.ShowMedia != nil {
		dst.ShowMedia = *src.ShowMedia
	}
	if src.ShowClipboard != nil {
		dst.ShowClipboard = *src.ShowClipboard
	}
	if src.ShowRecentScreenshots != nil {
		dst.ShowRecentScreenshots = *src.ShowRecentScreenshots
	}
	if src.ShowCheckpoints != nil {
		dst.ShowCheckpoints = *src.ShowCheckpoints
	}
	if src.ShowStash != nil {
		dst.ShowStash = *src.ShowStash
	}
	if src.ShowPorts != nil {
		dst.ShowPorts = *src.ShowPorts
	}
	if src.ShowPresetPill != nil {
		dst.ShowPresetPill = *src.ShowPresetPill
	}
	if src.ShowThemePill != nil {
		dst.ShowThemePill = *src.ShowThemePill
	}
}

func applyThresholdsPartial(dst *core.ThresholdsConfig, src *partialThresholds) {
	if src == nil {
		return
	}
	if src.ContextWarning != nil {
		dst.ContextWarning = *src.ContextWarning
	}
	if src.ContextCompactSoon != nil {
		dst.ContextCompactSoon = *src.ContextCompactSoon
	}
	if src.ContextCritical != nil {
		dst.ContextCritical = *src.ContextCritical
	}
	if src.QuotaLowWarning != nil {
		dst.QuotaLowWarning = *src.QuotaLowWarning
	}
	if src.QuotaLowCritical != nil {
		dst.QuotaLowCritical = *src.QuotaLowCritical
	}
	if src.UsageWarning != nil {
		dst.UsageWarning = *src.UsageWarning
	}
	if src.UsageCritical != nil {
		dst.UsageCritical = *src.UsageCritical
	}
	if src.MediaLargeBytes != nil {
		dst.MediaLargeBytes = *src.MediaLargeBytes
	}
	if src.CostMinUSD != nil {
		dst.CostMinUSD = *src.CostMinUSD
	}
}

func applyCheckpointsPartial(dst *core.CheckpointsConfig, src *partialCheckpoints) {
	if src == nil {
		return
	}
	if src.AutoCheckpoint != nil {
		dst.AutoCheckpoint = *src.AutoCheckpoint
	}
	if src.MaxCheckpoints != nil {
		dst.MaxCheckpoints = *src.MaxCheckpoints
	}
	if src.MaxUntrackedFileBytes != nil {
		dst.MaxUntrackedFileBytes = *src.MaxUntrackedFileBytes
	}
}

func applyColorsPartial(dst *core.ColorsConfig, src *partialColors) {
	if src == nil {
		return
	}
	set := func(d *string, f flexString) {
		if f.Set {
			*d = strings.TrimSpace(f.Value)
		}
	}
	set(&dst.Model, src.Model)
	set(&dst.Effort, src.Effort)
	set(&dst.Project, src.Project)
	set(&dst.GitBranch, src.GitBranch)
	set(&dst.GitDirty, src.GitDirty)
	set(&dst.GitAdded, src.GitAdded)
	set(&dst.GitDeleted, src.GitDeleted)
	set(&dst.OK, src.OK)
	set(&dst.Warning, src.Warning)
	set(&dst.CompactSoon, src.CompactSoon)
	set(&dst.Critical, src.Critical)
	set(&dst.Muted, src.Muted)
	set(&dst.Border, src.Border)
	set(&dst.Accent, src.Accent)
	set(&dst.PillBg, src.PillBg)
	set(&dst.PillFg, src.PillFg)
	set(&dst.HoverBg, src.HoverBg)
	set(&dst.HoverFg, src.HoverFg)
	set(&dst.ToolRunning, src.ToolRunning)
	set(&dst.ToolDone, src.ToolDone)
	set(&dst.ToolError, src.ToolError)
	set(&dst.Agent, src.Agent)
	set(&dst.Media, src.Media)
	set(&dst.Stash, src.Stash)
}

func applyEnvOverrides(cfg *core.Config) {
	if presetEnv := strings.TrimSpace(os.Getenv("AGY_HUD_PRESET")); presetEnv != "" {
		*cfg = core.ApplyPreset(*cfg, core.NormalizePreset(presetEnv))
	}
	if themeEnv := strings.TrimSpace(os.Getenv("AGY_HUD_THEME")); themeEnv != "" {
		cfg.Theme = strings.ToLower(themeEnv)
	}
	if langEnv := strings.TrimSpace(os.Getenv("AGY_HUD_LANGUAGE")); langEnv != "" {
		cfg.Language = core.NormalizeLanguage(langEnv)
	}
	if langEnv := strings.TrimSpace(os.Getenv("AGY_HUD_LANG")); langEnv != "" {
		cfg.Language = core.NormalizeLanguage(langEnv)
	}
	if strings.TrimSpace(os.Getenv("NO_COLOR")) != "" {
		cfg.OSC8Links = false
		cfg.OSC8Actions = false
	}
}

var validElementSet = map[string]struct{}{
	core.ElementModel:       {},
	core.ElementProject:     {},
	core.ElementGit:         {},
	core.ElementContext:     {},
	core.ElementQuota:       {},
	core.ElementSpeed:       {},
	core.ElementEnvironment: {},
	core.ElementTools:       {},
	core.ElementAgents:      {},
	core.ElementTodos:       {},
	core.ElementMedia:       {},
	core.ElementStash:       {},
	core.ElementPorts:       {},
	core.ElementControls:    {},
}

// Validate clamps all numeric fields and normalizes all enum strings to safe values.
func Validate(cfg core.Config) core.Config {
	def := core.DefaultConfig()
	cfg.Preset = core.NormalizePreset(string(cfg.Preset))

	switch cfg.LineLayout {
	case core.LineLayoutExpanded, core.LineLayoutCompact:
	default:
		cfg.LineLayout = def.LineLayout
	}

	switch cfg.LineWrap {
	case core.LineWrapFold, core.LineWrapShed, core.LineWrapHybrid:
	default:
		cfg.LineWrap = def.LineWrap
	}

	switch cfg.IconMode {
	case core.IconModeUnicode, core.IconModeNerdFont, core.IconModeASCII:
	default:
		cfg.IconMode = def.IconMode
	}

	switch cfg.Display.BarStyle {
	case core.BarStyleSmooth, core.BarStyleBlock, core.BarStyleDot, core.BarStyleBraille, core.BarStyleASCII:
	default:
		cfg.Display.BarStyle = def.Display.BarStyle
	}

	switch cfg.Display.ModelFormat {
	case "full", "compact", "short":
	default:
		cfg.Display.ModelFormat = def.Display.ModelFormat
	}

	switch cfg.Display.ContextValue {
	case "percent", "tokens", "remaining", "both":
	default:
		cfg.Display.ContextValue = def.Display.ContextValue
	}

	switch cfg.PreferredEditor {
	case "auto", "cursor", "vscode", "zed", "idea", "file":
	case "code":
		cfg.PreferredEditor = "vscode"
	default:
		cfg.PreferredEditor = def.PreferredEditor
	}

	// Normalize Theme
	normTheme := strings.ToLower(strings.TrimSpace(cfg.Theme))
	if normTheme == "" || normTheme == "default" {
		normTheme = "antigravity"
	}
	foundTheme := false
	for _, bt := range core.BuiltInThemes {
		if bt == normTheme {
			foundTheme = true
			break
		}
	}
	if !foundTheme {
		normTheme = "antigravity"
	}
	cfg.Theme = normTheme
	cfg.Language = core.NormalizeLanguage(cfg.Language)

	if cfg.Separator == "" {
		cfg.Separator = def.Separator
	}
	if cfg.PathLevels < 0 {
		cfg.PathLevels = 0
	} else if cfg.PathLevels > 6 {
		cfg.PathLevels = 6
	}
	if cfg.Display.BarWidth < 0 {
		cfg.Display.BarWidth = 0
	} else if cfg.Display.BarWidth > 30 {
		cfg.Display.BarWidth = 30
	}

	if cfg.Git.TimeoutMs < 20 || cfg.Git.TimeoutMs > 5000 {
		cfg.Git.TimeoutMs = def.Git.TimeoutMs
	}
	if cfg.Git.CacheTTLSeconds < 0 || cfg.Git.CacheTTLSeconds > 300 {
		cfg.Git.CacheTTLSeconds = def.Git.CacheTTLSeconds
	}

	// Validate thresholds monotonically
	if cfg.Thresholds.ContextWarning <= 0 || cfg.Thresholds.ContextWarning >= 100 {
		cfg.Thresholds.ContextWarning = def.Thresholds.ContextWarning
	}
	if cfg.Thresholds.ContextCompactSoon <= 0 || cfg.Thresholds.ContextCompactSoon >= 100 {
		cfg.Thresholds.ContextCompactSoon = def.Thresholds.ContextCompactSoon
	}
	if cfg.Thresholds.ContextCritical <= 0 || cfg.Thresholds.ContextCritical > 100 {
		cfg.Thresholds.ContextCritical = def.Thresholds.ContextCritical
	}
	if cfg.Thresholds.ContextCompactSoon < cfg.Thresholds.ContextWarning {
		cfg.Thresholds.ContextCompactSoon = cfg.Thresholds.ContextWarning
	}
	if cfg.Thresholds.ContextCritical < cfg.Thresholds.ContextCompactSoon {
		cfg.Thresholds.ContextCritical = cfg.Thresholds.ContextCompactSoon
	}
	if cfg.Thresholds.QuotaLowWarning <= 0 || cfg.Thresholds.QuotaLowWarning >= 100 {
		cfg.Thresholds.QuotaLowWarning = def.Thresholds.QuotaLowWarning
	}
	if cfg.Thresholds.QuotaLowCritical <= 0 || cfg.Thresholds.QuotaLowCritical >= 100 {
		cfg.Thresholds.QuotaLowCritical = def.Thresholds.QuotaLowCritical
	}
	if cfg.Thresholds.QuotaLowCritical > cfg.Thresholds.QuotaLowWarning {
		cfg.Thresholds.QuotaLowCritical = cfg.Thresholds.QuotaLowWarning
	}
	if cfg.Thresholds.UsageWarning <= 0 || cfg.Thresholds.UsageWarning >= 100 {
		cfg.Thresholds.UsageWarning = def.Thresholds.UsageWarning
	}
	if cfg.Thresholds.UsageCritical <= 0 || cfg.Thresholds.UsageCritical > 100 {
		cfg.Thresholds.UsageCritical = def.Thresholds.UsageCritical
	}
	if cfg.Thresholds.MediaLargeBytes <= 0 {
		cfg.Thresholds.MediaLargeBytes = def.Thresholds.MediaLargeBytes
	}
	if cfg.Thresholds.CostMinUSD < 0 {
		cfg.Thresholds.CostMinUSD = def.Thresholds.CostMinUSD
	}

	if cfg.Checkpoints.MaxCheckpoints <= 0 || cfg.Checkpoints.MaxCheckpoints > 500 {
		cfg.Checkpoints.MaxCheckpoints = def.Checkpoints.MaxCheckpoints
	}
	if cfg.Checkpoints.MaxUntrackedFileBytes <= 0 {
		cfg.Checkpoints.MaxUntrackedFileBytes = def.Checkpoints.MaxUntrackedFileBytes
	}

	// Filter & deduplicate ElementOrder
	seen := make(map[string]struct{}, len(cfg.ElementOrder))
	cleaned := make([]string, 0, len(cfg.ElementOrder))
	for _, rawEl := range cfg.ElementOrder {
		el := strings.ToLower(strings.TrimSpace(rawEl))
		if el == "usage" {
			el = core.ElementQuota
		}
		if _, ok := validElementSet[el]; !ok {
			continue
		}
		if _, dup := seen[el]; dup {
			continue
		}
		seen[el] = struct{}{}
		cleaned = append(cleaned, el)
	}
	if len(cleaned) == 0 {
		cleaned = core.DefaultElementOrder()
	}
	cfg.ElementOrder = cleaned

	return cfg
}

// SaveUserConfig validates cfg and writes it atomically to core.PrimaryUserConfigPath() (0600).
func SaveUserConfig(cfg core.Config) error {
	validated := Validate(cfg)
	return core.WriteJSONAtomic(core.PrimaryUserConfigPath(), validated)
}

// SetKey mutates a dot-notation configuration key on cfg (e.g. "preset", "theme",
// "display.showCost", "display.barStyle", "git.showFileStats", "thresholds.contextWarning",
// "colors.accent") and re-validates ranges/enums.
func SetKey(cfg *core.Config, key, val string) error {
	if cfg == nil {
		return errors.New("config: nil Config pointer")
	}
	k := normalizeKey(key)
	v := strings.TrimSpace(val)

	switch k {
	case "preset":
		p, err := parsePresetStrict(v)
		if err != nil {
			return err
		}
		*cfg = core.ApplyPreset(*cfg, p)
		return nil

	case "theme":
		tName, err := parseThemeStrict(v)
		if err != nil {
			return err
		}
		cfg.Theme = tName
		return nil

	case "language", "lang":
		langCode, err := parseLanguageStrict(v)
		if err != nil {
			return err
		}
		cfg.Language = langCode
		return nil

	case "linelayout":
		lv := strings.ToLower(v)
		if lv != string(core.LineLayoutExpanded) && lv != string(core.LineLayoutCompact) {
			return fmt.Errorf("config: invalid lineLayout %q (want expanded|compact)", val)
		}
		cfg.LineLayout = core.LineLayout(lv)
		return nil

	case "linewrap":
		lv := strings.ToLower(v)
		if lv != string(core.LineWrapFold) && lv != string(core.LineWrapShed) && lv != string(core.LineWrapHybrid) {
			return fmt.Errorf("config: invalid lineWrap %q (want fold|shed|hybrid)", val)
		}
		cfg.LineWrap = core.LineWrap(lv)
		return nil

	case "separator":
		if val == "" {
			return errors.New("config: separator cannot be empty")
		}
		cfg.Separator = val
		return nil

	case "pathlevels":
		if strings.EqualFold(v, "full") {
			cfg.PathLevels = 0
			return nil
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 6 {
			return fmt.Errorf("config: invalid pathLevels %q (want 0..6 or full)", val)
		}
		cfg.PathLevels = n
		return nil

	case "iconmode":
		lv := strings.ToLower(v)
		if lv != string(core.IconModeUnicode) && lv != string(core.IconModeNerdFont) && lv != string(core.IconModeASCII) {
			return fmt.Errorf("config: invalid iconMode %q (want unicode|nerdfont|ascii)", val)
		}
		cfg.IconMode = core.IconMode(lv)
		return nil

	case "osc8links":
		b, err := parseBool(v)
		if err != nil {
			return fmt.Errorf("config: %s: %w", key, err)
		}
		cfg.OSC8Links = b
		return nil

	case "osc8actions":
		b, err := parseBool(v)
		if err != nil {
			return fmt.Errorf("config: %s: %w", key, err)
		}
		cfg.OSC8Actions = b
		return nil

	case "preferrededitor":
		lv := strings.ToLower(v)
		switch lv {
		case "auto", "cursor", "vscode", "zed", "idea", "file":
			cfg.PreferredEditor = lv
			return nil
		case "code":
			cfg.PreferredEditor = "vscode"
			return nil
		default:
			return fmt.Errorf("config: invalid preferredEditor %q (want auto|cursor|vscode|zed|idea|file)", val)
		}

	case "elementorder":
		parts := strings.Split(v, ",")
		cfg.ElementOrder = parts
		*cfg = Validate(*cfg)
		return nil

	// Git section
	case "git.enabled":
		return setBool(&cfg.Git.Enabled, key, v)
	case "git.showdirty":
		return setBool(&cfg.Git.ShowDirty, key, v)
	case "git.showaheadbehind":
		return setBool(&cfg.Git.ShowAheadBehind, key, v)
	case "git.showfilestats":
		return setBool(&cfg.Git.ShowFileStats, key, v)
	case "git.showstash":
		return setBool(&cfg.Git.ShowStash, key, v)
	case "git.showworktree":
		return setBool(&cfg.Git.ShowWorktree, key, v)
	case "git.showcheckpoints":
		return setBool(&cfg.Git.ShowCheckpoints, key, v)
	case "git.useicon":
		return setBool(&cfg.Git.UseIcon, key, v)
	case "git.timeoutms":
		n, err := strconv.Atoi(v)
		if err != nil || n < 20 || n > 5000 {
			return fmt.Errorf("config: invalid git.timeoutMs %q (want 20..5000)", val)
		}
		cfg.Git.TimeoutMs = n
		return nil
	case "git.cachettlseconds":
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 300 {
			return fmt.Errorf("config: invalid git.cacheTtlSeconds %q (want 0..300)", val)
		}
		cfg.Git.CacheTTLSeconds = n
		return nil

	// Display section (plus convenient top-level aliases)
	case "display.showmodel", "showmodel":
		return setBool(&cfg.Display.ShowModel, key, v)
	case "display.modelformat", "modelformat":
		lv := strings.ToLower(v)
		if lv != "full" && lv != "compact" && lv != "short" {
			return fmt.Errorf("config: invalid display.modelFormat %q (want full|compact|short)", val)
		}
		cfg.Display.ModelFormat = lv
		return nil
	case "display.showprovider", "showprovider":
		return setBool(&cfg.Display.ShowProvider, key, v)
	case "display.showeffort", "showeffort":
		return setBool(&cfg.Display.ShowEffort, key, v)
	case "display.showproject", "showproject":
		return setBool(&cfg.Display.ShowProject, key, v)
	case "display.showsessionname", "showsessionname":
		return setBool(&cfg.Display.ShowSessionName, key, v)
	case "display.showlaunchdir", "showlaunchdir":
		return setBool(&cfg.Display.ShowLaunchDir, key, v)
	case "display.showcontextbar", "showcontextbar":
		return setBool(&cfg.Display.ShowContextBar, key, v)
	case "display.barwidth", "barwidth":
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 30 {
			return fmt.Errorf("config: invalid display.barWidth %q (want 0..30)", val)
		}
		cfg.Display.BarWidth = n
		return nil
	case "display.barstyle", "barstyle":
		lv := core.BarStyle(strings.ToLower(v))
		switch lv {
		case core.BarStyleSmooth, core.BarStyleBlock, core.BarStyleDot, core.BarStyleBraille, core.BarStyleASCII:
			cfg.Display.BarStyle = lv
			return nil
		default:
			return fmt.Errorf("config: invalid display.barStyle %q (want smooth|block|dot|braille|ascii)", val)
		}
	case "display.contextvalue", "contextvalue":
		lv := strings.ToLower(v)
		switch lv {
		case "percent", "tokens", "remaining", "both":
			cfg.Display.ContextValue = lv
			return nil
		default:
			return fmt.Errorf("config: invalid display.contextValue %q (want percent|tokens|remaining|both)", val)
		}
	case "display.showtokenbreakdown", "showtokenbreakdown":
		return setBool(&cfg.Display.ShowTokenBreakdown, key, v)
	case "display.showcompactionforecast", "showcompactionforecast":
		return setBool(&cfg.Display.ShowCompactionForecast, key, v)
	case "display.showquota", "showquota":
		return setBool(&cfg.Display.ShowQuota, key, v)
	case "display.quotabarenabled", "quotabarenabled":
		return setBool(&cfg.Display.QuotaBarEnabled, key, v)
	case "display.showresettimer", "showresettimer":
		return setBool(&cfg.Display.ShowResetTimer, key, v)
	case "display.showquotapace", "showquotapace":
		return setBool(&cfg.Display.ShowQuotaPace, key, v)
	case "display.showbankedresets", "showbankedresets":
		return setBool(&cfg.Display.ShowBankedResets, key, v)
	case "display.showcost", "showcost":
		return setBool(&cfg.Display.ShowCost, key, v)
	case "display.showspeed", "showspeed":
		return setBool(&cfg.Display.ShowSpeed, key, v)
	case "display.showsparkline", "showsparkline":
		return setBool(&cfg.Display.ShowSparkline, key, v)
	case "display.showduration", "showduration":
		return setBool(&cfg.Display.ShowDuration, key, v)
	case "display.showconfigcounts", "showconfigcounts":
		return setBool(&cfg.Display.ShowConfigCounts, key, v)
	case "display.showsandbox", "showsandbox":
		return setBool(&cfg.Display.ShowSandbox, key, v)
	case "display.showcyclemode", "showcyclemode":
		return setBool(&cfg.Display.ShowCycleMode, key, v)
	case "display.showvimmode", "showvimmode":
		return setBool(&cfg.Display.ShowVimMode, key, v)
	case "display.showtools", "showtools":
		return setBool(&cfg.Display.ShowTools, key, v)
	case "display.showagents", "showagents":
		return setBool(&cfg.Display.ShowAgents, key, v)
	case "display.showswarm", "showswarm":
		return setBool(&cfg.Display.ShowSwarm, key, v)
	case "display.showtodos", "showtodos":
		return setBool(&cfg.Display.ShowTodos, key, v)
	case "display.showmedia", "showmedia":
		return setBool(&cfg.Display.ShowMedia, key, v)
	case "display.showclipboard", "showclipboard":
		return setBool(&cfg.Display.ShowClipboard, key, v)
	case "display.showrecentscreenshots", "showrecentscreenshots":
		return setBool(&cfg.Display.ShowRecentScreenshots, key, v)
	case "display.showcheckpoints", "showcheckpoints":
		return setBool(&cfg.Display.ShowCheckpoints, key, v)
	case "display.showstash", "showstash":
		return setBool(&cfg.Display.ShowStash, key, v)
	case "display.showports", "showports":
		return setBool(&cfg.Display.ShowPorts, key, v)
	case "display.showpresetpill", "showpresetpill":
		return setBool(&cfg.Display.ShowPresetPill, key, v)
	case "display.showthemepill", "showthemepill":
		return setBool(&cfg.Display.ShowThemePill, key, v)

	// Thresholds section
	case "thresholds.contextwarning":
		if err := setPct(&cfg.Thresholds.ContextWarning, key, v); err != nil {
			return err
		}
		*cfg = Validate(*cfg)
		return nil
	case "thresholds.contextcompactsoon":
		if err := setPct(&cfg.Thresholds.ContextCompactSoon, key, v); err != nil {
			return err
		}
		*cfg = Validate(*cfg)
		return nil
	case "thresholds.contextcritical":
		if err := setPct(&cfg.Thresholds.ContextCritical, key, v); err != nil {
			return err
		}
		*cfg = Validate(*cfg)
		return nil
	case "thresholds.quotalowwarning":
		if err := setPct(&cfg.Thresholds.QuotaLowWarning, key, v); err != nil {
			return err
		}
		*cfg = Validate(*cfg)
		return nil
	case "thresholds.quotalowcritical":
		if err := setPct(&cfg.Thresholds.QuotaLowCritical, key, v); err != nil {
			return err
		}
		*cfg = Validate(*cfg)
		return nil
	case "thresholds.usagewarning":
		return setPct(&cfg.Thresholds.UsageWarning, key, v)
	case "thresholds.usagecritical":
		return setPct(&cfg.Thresholds.UsageCritical, key, v)
	case "thresholds.medialargebytes":
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return fmt.Errorf("config: invalid thresholds.mediaLargeBytes %q", val)
		}
		cfg.Thresholds.MediaLargeBytes = n
		return nil
	case "thresholds.costminusd":
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < 0 {
			return fmt.Errorf("config: invalid thresholds.costMinUsd %q", val)
		}
		cfg.Thresholds.CostMinUSD = f
		return nil

	// Checkpoints section
	case "checkpoints.autocheckpoint":
		return setBool(&cfg.Checkpoints.AutoCheckpoint, key, v)
	case "checkpoints.maxcheckpoints":
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 500 {
			return fmt.Errorf("config: invalid checkpoints.maxCheckpoints %q (want 1..500)", val)
		}
		cfg.Checkpoints.MaxCheckpoints = n
		return nil
	case "checkpoints.maxuntrackedfilebytes":
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return fmt.Errorf("config: invalid checkpoints.maxUntrackedFileBytes %q", val)
		}
		cfg.Checkpoints.MaxUntrackedFileBytes = n
		return nil

	// Colors section
	case "colors.model":
		cfg.Colors.Model = v
		return nil
	case "colors.effort":
		cfg.Colors.Effort = v
		return nil
	case "colors.project":
		cfg.Colors.Project = v
		return nil
	case "colors.gitbranch":
		cfg.Colors.GitBranch = v
		return nil
	case "colors.gitdirty":
		cfg.Colors.GitDirty = v
		return nil
	case "colors.gitadded":
		cfg.Colors.GitAdded = v
		return nil
	case "colors.gitdeleted":
		cfg.Colors.GitDeleted = v
		return nil
	case "colors.ok":
		cfg.Colors.OK = v
		return nil
	case "colors.warning":
		cfg.Colors.Warning = v
		return nil
	case "colors.compactsoon":
		cfg.Colors.CompactSoon = v
		return nil
	case "colors.critical":
		cfg.Colors.Critical = v
		return nil
	case "colors.muted":
		cfg.Colors.Muted = v
		return nil
	case "colors.border":
		cfg.Colors.Border = v
		return nil
	case "colors.accent":
		cfg.Colors.Accent = v
		return nil
	case "colors.pillbg":
		cfg.Colors.PillBg = v
		return nil
	case "colors.pillfg":
		cfg.Colors.PillFg = v
		return nil
	case "colors.hoverbg":
		cfg.Colors.HoverBg = v
		return nil
	case "colors.hoverfg":
		cfg.Colors.HoverFg = v
		return nil
	case "colors.toolrunning":
		cfg.Colors.ToolRunning = v
		return nil
	case "colors.tooldone":
		cfg.Colors.ToolDone = v
		return nil
	case "colors.toolerror":
		cfg.Colors.ToolError = v
		return nil
	case "colors.agent":
		cfg.Colors.Agent = v
		return nil
	case "colors.media":
		cfg.Colors.Media = v
		return nil
	case "colors.stash":
		cfg.Colors.Stash = v
		return nil
	}

	return fmt.Errorf("config: unknown configuration key %q", key)
}

// ListKeys returns an ordered list of dot-notation configuration keys and their formatted values.
func ListKeys(cfg core.Config) []KeyEntry {
	entries := []KeyEntry{
		{"preset", string(cfg.Preset)},
		{"theme", cfg.Theme},
		{"language", cfg.Language},
		{"lineLayout", string(cfg.LineLayout)},
		{"lineWrap", string(cfg.LineWrap)},
		{"elementOrder", strings.Join(cfg.ElementOrder, ",")},
		{"separator", cfg.Separator},
		{"pathLevels", strconv.Itoa(cfg.PathLevels)},
		{"iconMode", string(cfg.IconMode)},
		{"osc8Links", strconv.FormatBool(cfg.OSC8Links)},
		{"osc8Actions", strconv.FormatBool(cfg.OSC8Actions)},
		{"preferredEditor", cfg.PreferredEditor},

		{"git.enabled", strconv.FormatBool(cfg.Git.Enabled)},
		{"git.showDirty", strconv.FormatBool(cfg.Git.ShowDirty)},
		{"git.showAheadBehind", strconv.FormatBool(cfg.Git.ShowAheadBehind)},
		{"git.showFileStats", strconv.FormatBool(cfg.Git.ShowFileStats)},
		{"git.showStash", strconv.FormatBool(cfg.Git.ShowStash)},
		{"git.showWorktree", strconv.FormatBool(cfg.Git.ShowWorktree)},
		{"git.showCheckpoints", strconv.FormatBool(cfg.Git.ShowCheckpoints)},
		{"git.useIcon", strconv.FormatBool(cfg.Git.UseIcon)},
		{"git.timeoutMs", strconv.Itoa(cfg.Git.TimeoutMs)},
		{"git.cacheTtlSeconds", strconv.Itoa(cfg.Git.CacheTTLSeconds)},

		{"display.showModel", strconv.FormatBool(cfg.Display.ShowModel)},
		{"display.modelFormat", cfg.Display.ModelFormat},
		{"display.showProvider", strconv.FormatBool(cfg.Display.ShowProvider)},
		{"display.showEffort", strconv.FormatBool(cfg.Display.ShowEffort)},
		{"display.showProject", strconv.FormatBool(cfg.Display.ShowProject)},
		{"display.showSessionName", strconv.FormatBool(cfg.Display.ShowSessionName)},
		{"display.showLaunchDir", strconv.FormatBool(cfg.Display.ShowLaunchDir)},
		{"display.showContextBar", strconv.FormatBool(cfg.Display.ShowContextBar)},
		{"display.barWidth", strconv.Itoa(cfg.Display.BarWidth)},
		{"display.barStyle", string(cfg.Display.BarStyle)},
		{"display.contextValue", cfg.Display.ContextValue},
		{"display.showTokenBreakdown", strconv.FormatBool(cfg.Display.ShowTokenBreakdown)},
		{"display.showCompactionForecast", strconv.FormatBool(cfg.Display.ShowCompactionForecast)},
		{"display.showQuota", strconv.FormatBool(cfg.Display.ShowQuota)},
		{"display.quotaBarEnabled", strconv.FormatBool(cfg.Display.QuotaBarEnabled)},
		{"display.showResetTimer", strconv.FormatBool(cfg.Display.ShowResetTimer)},
		{"display.showQuotaPace", strconv.FormatBool(cfg.Display.ShowQuotaPace)},
		{"display.showBankedResets", strconv.FormatBool(cfg.Display.ShowBankedResets)},
		{"display.showCost", strconv.FormatBool(cfg.Display.ShowCost)},
		{"display.showSpeed", strconv.FormatBool(cfg.Display.ShowSpeed)},
		{"display.showSparkline", strconv.FormatBool(cfg.Display.ShowSparkline)},
		{"display.showDuration", strconv.FormatBool(cfg.Display.ShowDuration)},
		{"display.showConfigCounts", strconv.FormatBool(cfg.Display.ShowConfigCounts)},
		{"display.showSandbox", strconv.FormatBool(cfg.Display.ShowSandbox)},
		{"display.showCycleMode", strconv.FormatBool(cfg.Display.ShowCycleMode)},
		{"display.showVimMode", strconv.FormatBool(cfg.Display.ShowVimMode)},
		{"display.showTools", strconv.FormatBool(cfg.Display.ShowTools)},
		{"display.showAgents", strconv.FormatBool(cfg.Display.ShowAgents)},
		{"display.showSwarm", strconv.FormatBool(cfg.Display.ShowSwarm)},
		{"display.showTodos", strconv.FormatBool(cfg.Display.ShowTodos)},
		{"display.showMedia", strconv.FormatBool(cfg.Display.ShowMedia)},
		{"display.showClipboard", strconv.FormatBool(cfg.Display.ShowClipboard)},
		{"display.showRecentScreenshots", strconv.FormatBool(cfg.Display.ShowRecentScreenshots)},
		{"display.showCheckpoints", strconv.FormatBool(cfg.Display.ShowCheckpoints)},
		{"display.showStash", strconv.FormatBool(cfg.Display.ShowStash)},
		{"display.showPorts", strconv.FormatBool(cfg.Display.ShowPorts)},
		{"display.showPresetPill", strconv.FormatBool(cfg.Display.ShowPresetPill)},
		{"display.showThemePill", strconv.FormatBool(cfg.Display.ShowThemePill)},

		{"thresholds.contextWarning", strconv.FormatFloat(cfg.Thresholds.ContextWarning, 'f', -1, 64)},
		{"thresholds.contextCompactSoon", strconv.FormatFloat(cfg.Thresholds.ContextCompactSoon, 'f', -1, 64)},
		{"thresholds.contextCritical", strconv.FormatFloat(cfg.Thresholds.ContextCritical, 'f', -1, 64)},
		{"thresholds.quotaLowWarning", strconv.FormatFloat(cfg.Thresholds.QuotaLowWarning, 'f', -1, 64)},
		{"thresholds.quotaLowCritical", strconv.FormatFloat(cfg.Thresholds.QuotaLowCritical, 'f', -1, 64)},
		{"thresholds.mediaLargeBytes", strconv.FormatInt(cfg.Thresholds.MediaLargeBytes, 10)},
		{"thresholds.costMinUsd", strconv.FormatFloat(cfg.Thresholds.CostMinUSD, 'f', -1, 64)},

		{"checkpoints.autoCheckpoint", strconv.FormatBool(cfg.Checkpoints.AutoCheckpoint)},
		{"checkpoints.maxCheckpoints", strconv.Itoa(cfg.Checkpoints.MaxCheckpoints)},
		{"checkpoints.maxUntrackedFileBytes", strconv.FormatInt(cfg.Checkpoints.MaxUntrackedFileBytes, 10)},
	}
	return entries
}

// GetKey looks up a key's formatted string value from cfg (case-insensitive).
func GetKey(cfg core.Config, key string) (string, bool) {
	target := normalizeKey(key)
	if target == "lang" {
		target = "language"
	}
	for _, e := range ListKeys(cfg) {
		if normalizeKey(e.Key) == target {
			return e.Value, true
		}
	}
	return "", false
}

func normalizeKey(k string) string {
	k = strings.ToLower(strings.TrimSpace(k))
	k = strings.ReplaceAll(k, "-", "")
	k = strings.ReplaceAll(k, "_", "")
	return k
}

func parsePresetStrict(raw string) (core.Preset, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "zen", "minimal":
		return core.PresetZen, nil
	case "compact":
		return core.PresetCompact, nil
	case "standard", "essential":
		return core.PresetStandard, nil
	case "full":
		return core.PresetFull, nil
	default:
		return "", fmt.Errorf("config: invalid preset %q (want zen|compact|standard|full)", raw)
	}
}

func parseThemeStrict(raw string) (string, error) {
	n := strings.ToLower(strings.TrimSpace(raw))
	if n == "default" {
		return "antigravity", nil
	}
	for _, bt := range core.BuiltInThemes {
		if bt == n {
			return bt, nil
		}
	}
	return "", fmt.Errorf("config: unknown theme %q (want one of %s)", raw, strings.Join(core.BuiltInThemes, "|"))
}

func parseLanguageStrict(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", fmt.Errorf("config: unknown language %q (want one of %s)", raw, strings.Join(core.BuiltInLanguages, "|"))
	}
	norm := core.NormalizeLanguage(s)
	if norm != "en" {
		return norm, nil
	}
	clean := strings.ReplaceAll(s, "_", "-")
	if base, suffix, ok := strings.Cut(clean, "."); ok {
		if suffix == "utf-8" || suffix == "utf8" {
			clean = base
		}
	}
	switch clean {
	case "en", "en-us", "en-gb", "english", "default":
		return "en", nil
	default:
		return "", fmt.Errorf("config: unknown language %q (want one of %s)", raw, strings.Join(core.BuiltInLanguages, "|"))
	}
}

func parseBool(v string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "1", "yes", "on", "enable", "enabled":
		return true, nil
	case "false", "0", "no", "off", "disable", "disabled":
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean %q (want true|false)", v)
	}
}

func setBool(dst *bool, key, v string) error {
	b, err := parseBool(v)
	if err != nil {
		return fmt.Errorf("config: %s: %w", key, err)
	}
	*dst = b
	return nil
}

func setPct(dst *float64, key, v string) error {
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 || f > 100 {
		return fmt.Errorf("config: invalid percentage for %s: %q (want 1..100)", key, v)
	}
	*dst = f
	return nil
}
