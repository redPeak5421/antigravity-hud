package i18n

import "github.com/redpeak5421/antigravity-hud/internal/core"

// LanguageInfo describes one supported secondary-menu localization language.
type LanguageInfo struct {
	Code       string
	NativeName string
	ShortLabel string
}

var languages = []LanguageInfo{
	{Code: "en", NativeName: "English", ShortLabel: "EN"},
	{Code: "zh-CN", NativeName: "简体中文", ShortLabel: "简中"},
	{Code: "zh-TW", NativeName: "繁體中文", ShortLabel: "繁中"},
	{Code: "ja", NativeName: "日本語", ShortLabel: "日本語"},
	{Code: "ko", NativeName: "한국어", ShortLabel: "한국어"},
	{Code: "ru", NativeName: "Русский", ShortLabel: "Рус"},
	{Code: "fr", NativeName: "Français", ShortLabel: "FR"},
	{Code: "de", NativeName: "Deutsch", ShortLabel: "DE"},
}

// AllLanguages returns the 8 supported secondary-menu languages in canonical order.
func AllLanguages() []LanguageInfo {
	out := make([]LanguageInfo, len(languages))
	copy(out, languages)
	return out
}

// LanguageByCode returns the LanguageInfo for lang (normalizing aliases and falling back to English).
func LanguageByCode(lang string) LanguageInfo {
	code := core.NormalizeLanguage(lang)
	for _, info := range languages {
		if info.Code == code {
			return info
		}
	}
	return languages[0]
}

// Catalog holds all localized user-facing strings for secondary menus
// (RenderDrawer inspector drawers and the 4-Tab Dashboard / Studio + Image Lightbox).
// The primary inline HUD bar remains untouched in English.
type Catalog struct {
	// Language metadata
	Code       string
	NativeName string
	ShortLabel string

	// Common buttons & actions
	BtnClose           string
	BtnCopy            string
	BtnCopyBranch      string
	BtnCopyResume      string
	BtnCopyDiagnostics string
	BtnClear           string
	BtnClearAll        string
	BtnClearStaged     string
	BtnClearPasted     string
	BtnPreview         string
	BtnCompress        string
	BtnOptimizeClip    string
	BtnZoom            string
	BtnDelete          string
	BtnRemove          string
	BtnUndo            string
	BtnPop             string
	BtnOpen            string
	BtnOpenInIDE       string
	BtnInspect         string
	BtnStage           string
	BtnDashboard       string
	BtnStudio          string
	BtnRefresh         string
	BtnQuit            string
	BtnSave            string
	BtnReset           string
	BtnPrev            string
	BtnNext            string
	BtnBack            string

	// Drawer tab bar & shared drawer chrome (internal/render/drawers.go)
	DrawerTabQuota        string
	DrawerTabContext      string
	DrawerTabGit          string
	DrawerTabMedia        string
	DrawerTabAgents       string
	DrawerTabTools        string
	DrawerTabCheckpoints  string
	DrawerTabTheme        string
	DrawerCloseTip        string
	DrawerSwitchTipFmt    string
	DrawerOpenFullDashTip string
	DrawerOpenStudioTip   string

	// Quota drawer & Tab 2 quota section
	DrawerQuotaTitle   string
	DrawerQuotaCopyTip string
	QuotaEmpty         string
	QuotaActiveBadge   string
	QuotaWeekLimit     string
	QuotaFiveHourLimit string
	QuotaAvailable     string
	QuotaPaceSafe      string
	QuotaPaceFast      string
	QuotaCredits       string
	QuotaBankedResets  string
	QuotaClaimableFmt  string

	// Context drawer
	DrawerContextTitle       string
	DrawerContextCopyTip     string
	ContextAllocation        string
	ContextIn                string
	ContextCache             string
	ContextOut               string
	ContextTurnsToCompactFmt string
	ContextTopHeavy          string

	// Media drawer
	DrawerMediaTitle           string
	DrawerMediaClearPastedTip  string
	DrawerMediaClearStagedTip  string
	DrawerMediaClipPreviewTip  string
	DrawerMediaClipCompressTip string
	DrawerMediaClipClearTip    string
	DrawerMediaZoomTip         string
	DrawerMediaPreviewHintFmt  string
	DrawerMediaEmpty           string

	// Git drawer
	DrawerGitTitle         string
	DrawerGitCopyBranchTip string
	GitWorkingTreeDirty    string
	GitWorkingTreeClean    string
	GitNoBranch            string
	UnitFiles              string

	// Agents drawer
	DrawerAgentsTitle string
	DrawerAgentsEmpty string

	// Tools drawer
	DrawerToolsTitle string
	ToolsCompleted   string
	DrawerToolsEmpty string

	// Checkpoints drawer
	DrawerCheckpointsTitle  string
	CheckpointTurn          string
	CheckpointRestoreTipFmt string
	DrawerCheckpointsEmpty  string

	// Theme & language drawer / studio shared labels
	DrawerThemeTitle  string
	LabelPresets      string
	LabelThemes       string
	LabelLanguage     string
	LabelIconsBar     string
	LanguageScopeNote string

	// Dashboard chrome, tabs, footer & status banners
	DashTitle                  string
	DashTab1Full               string
	DashTab1Short              string
	DashTab2Full               string
	DashTab2Short              string
	DashTab3Full               string
	DashTab3Short              string
	DashTab4Full               string
	DashTab4Short              string
	DashRefreshTip             string
	DashQuitTip                string
	DashFooterHelp             string
	DashTab3FooterHelp         string
	DashLightboxFooterHelp     string
	BannerRefreshed            string
	BannerSavedConfigFmt       string
	BannerResetConfig          string
	BannerInspectingSessionFmt string
	BannerActionErrorFmt       string
	BannerLanguageChangedFmt   string

	// Dashboard Tab 1: Overview (Swarm & Sessions)
	Tab1SessionsHeader  string
	Tab1Discovered      string
	Tab1CopyResumeTip   string
	Tab1SwarmHeader     string
	Tab1LocalAgents     string
	Tab1GoalLabel       string
	Tab1NoSwarmWorkers  string
	Tab1BoardFeedHeader string
	Tab1HeadLabel       string
	LabelCtx            string
	LabelSteps          string
	StateWorking        string
	StateWaiting        string
	StateDone           string

	// Dashboard Tab 2: Context & Quota
	Tab2ContextHeader     string
	Tab2CopyReportTip     string
	Tab2Utilization       string
	Tab2FreshInput        string
	Tab2CacheRead         string
	Tab2CacheCreation     string
	Tab2ModelOutput       string
	Tab2Velocity          string
	Tab2CompactionHeader  string
	Tab2AutoCompactTarget string
	Tab2AvgDelta          string
	Tab2TurnsRemainingFmt string
	Tab2HeadroomOK        string
	Tab2TurnSparkline     string
	Tab2TopHogsHeader     string
	Tab2NoHogs            string
	Tab2QuotaHeader       string
	LabelStep             string
	UnitTokens            string
	UnitTokShort          string
	UnitTokPerSec         string
	UnitTokPerTurn        string

	// Dashboard Tab 3: Git, Media & Stash + Full-Viewport Image Lightbox
	Tab3GitHeader                    string
	Tab3CheckpointsHeader            string
	UnitSnapshots                    string
	Tab3NoCheckpoints                string
	CheckpointRestoreWorkspaceTipFmt string
	Tab3MediaHeader                  string
	MediaGallery                     string
	MediaPasted                      string
	MediaStaged                      string
	MediaClipboard                   string
	MediaRecentScreenshot            string
	MediaSession                     string
	Tab3PreviewHeader                string
	Tab3PreviewEmpty                 string
	Tab3MediaEmpty                   string
	Tab3NoStaged                     string
	MediaMetaDimensions              string
	MediaMetaSize                    string
	MediaMetaTokens                  string
	MediaMetaSource                  string
	MediaMetaFile                    string
	LightboxTitle                    string
	LightboxBackToGallery            string
	LightboxZoomHint                 string
	LightboxDecodeError              string
	ViewerTitle                      string
	ViewerModeHD                     string
	ViewerModeBlock                  string
	ViewerBtnZoomIn                  string
	ViewerBtnZoomOut                 string
	ViewerBtnFit                     string
	ViewerBtnPin                     string
	ViewerBtnPinned                  string
	ViewerFooterHelp                 string
	ViewerPanHelp                    string
	Tab3StashHeader                  string
	StashLabel                       string
	Tab3NoStashes                    string
	StashPopTip                      string
	StashDeleteTip                   string

	// Dashboard Tab 4: Global Settings, HUD Studio & Display Toggles
	Tab4GlobalAgentsHeader       string
	Tab4NoGlobalSessions         string
	Tab4LivePreviewHeader        string
	Tab4SavesAtomicallyFmt       string
	Tab4TogglesHeader            string
	ToggleShowModel              string
	ToggleShowEffort             string
	ToggleShowProject            string
	ToggleGitEnabled             string
	ToggleGitFileStats           string
	ToggleShowContextBar         string
	ToggleShowTokenBreakdown     string
	ToggleShowCompactionForecast string
	ToggleShowQuota              string
	ToggleShowResetTimer         string
	ToggleShowCost               string
	ToggleShowSpeed              string
	ToggleShowSparkline          string
	ToggleShowTools              string
	ToggleShowSwarm              string
	ToggleShowTodos              string
	ToggleShowMedia              string
	ToggleShowClipboard          string
	ToggleShowCheckpoints        string
	ToggleShowStash              string
	ToggleShowPorts              string
	ToggleShowPresetPill         string
	ToggleOSC8Links              string
	ToggleOSC8Actions            string
}

// DrawerTabLabel returns the concise localized drawer switcher tab label for kind.
func (c Catalog) DrawerTabLabel(kind core.DrawerKind) string {
	switch kind {
	case core.DrawerQuota:
		return c.DrawerTabQuota
	case core.DrawerContext:
		return c.DrawerTabContext
	case core.DrawerGit:
		return c.DrawerTabGit
	case core.DrawerMedia:
		return c.DrawerTabMedia
	case core.DrawerAgents:
		return c.DrawerTabAgents
	case core.DrawerTools:
		return c.DrawerTabTools
	case core.DrawerCheckpoints:
		return c.DrawerTabCheckpoints
	case core.DrawerTheme:
		return c.DrawerTabTheme
	default:
		return string(kind)
	}
}

// ToggleLabel returns the localized label for a Dashboard Tab 4 Studio toggle key.
// Unknown keys return an empty string so callers can fall back to the toggle's default label.
func (c Catalog) ToggleLabel(key string) string {
	switch key {
	case "showModel":
		return c.ToggleShowModel
	case "showEffort":
		return c.ToggleShowEffort
	case "showProject":
		return c.ToggleShowProject
	case "git.enabled":
		return c.ToggleGitEnabled
	case "git.showFileStats":
		return c.ToggleGitFileStats
	case "showContextBar":
		return c.ToggleShowContextBar
	case "showTokenBreakdown":
		return c.ToggleShowTokenBreakdown
	case "showCompactionForecast":
		return c.ToggleShowCompactionForecast
	case "showQuota":
		return c.ToggleShowQuota
	case "showResetTimer":
		return c.ToggleShowResetTimer
	case "showCost":
		return c.ToggleShowCost
	case "showSpeed":
		return c.ToggleShowSpeed
	case "showSparkline":
		return c.ToggleShowSparkline
	case "showTools":
		return c.ToggleShowTools
	case "showSwarm":
		return c.ToggleShowSwarm
	case "showTodos":
		return c.ToggleShowTodos
	case "showMedia":
		return c.ToggleShowMedia
	case "showClipboard":
		return c.ToggleShowClipboard
	case "showCheckpoints":
		return c.ToggleShowCheckpoints
	case "showStash":
		return c.ToggleShowStash
	case "showPorts":
		return c.ToggleShowPorts
	case "showPresetPill":
		return c.ToggleShowPresetPill
	case "osc8Links":
		return c.ToggleOSC8Links
	case "osc8Actions":
		return c.ToggleOSC8Actions
	default:
		return ""
	}
}

// Lookup returns the localized Catalog for lang after normalizing via core.NormalizeLanguage.
func Lookup(lang string) Catalog {
	code := core.NormalizeLanguage(lang)
	if cat, ok := catalogs[code]; ok {
		return cat
	}
	return catalogs["en"]
}

var catalogs = map[string]Catalog{
	"en":    catalogEN,
	"zh-CN": catalogZhCN,
	"zh-TW": catalogZhTW,
	"ja":    catalogJA,
	"ko":    catalogKO,
	"ru":    catalogRU,
	"fr":    catalogFR,
	"de":    catalogDE,
}

var catalogEN = Catalog{
	Code:       "en",
	NativeName: "English",
	ShortLabel: "EN",

	BtnClose:           "Close",
	BtnCopy:            "Copy",
	BtnCopyBranch:      "Copy Branch",
	BtnCopyResume:      "Copy /resume",
	BtnCopyDiagnostics: "Copy Diagnostics",
	BtnClear:           "Clear",
	BtnClearAll:        "Clear All",
	BtnClearStaged:     "Clear Staged",
	BtnClearPasted:     "Clear Pasted",
	BtnPreview:         "Preview",
	BtnCompress:        "Compress",
	BtnOptimizeClip:    "Optimize ≤1280px",
	BtnZoom:            "Zoom",
	BtnDelete:          "Delete",
	BtnRemove:          "Remove",
	BtnUndo:            "Undo",
	BtnPop:             "Pop",
	BtnOpen:            "Open",
	BtnOpenInIDE:       "Open in IDE",
	BtnInspect:         "Inspect",
	BtnStage:           "Stage",
	BtnDashboard:       "Dashboard",
	BtnStudio:          "Studio",
	BtnRefresh:         "Refresh",
	BtnQuit:            "Quit",
	BtnSave:            "Save",
	BtnReset:           "Reset",
	BtnPrev:            "Prev",
	BtnNext:            "Next",
	BtnBack:            "Back",

	DrawerTabQuota:        "Quota",
	DrawerTabContext:      "Ctx",
	DrawerTabGit:          "Git",
	DrawerTabMedia:        "Img",
	DrawerTabAgents:       "Agents",
	DrawerTabTools:        "Tools",
	DrawerTabCheckpoints:  "Undo",
	DrawerTabTheme:        "Theme",
	DrawerCloseTip:        "Close drawer",
	DrawerSwitchTipFmt:    "Switch to %s inspector",
	DrawerOpenFullDashTip: "Open full dashboard",
	DrawerOpenStudioTip:   "Open Theme Studio",

	DrawerQuotaTitle:   "Usage & Model Quota",
	DrawerQuotaCopyTip: "Copy usage quota summary",
	QuotaEmpty:         "No model quota telemetry reported in this session yet.",
	QuotaActiveBadge:   "ACTIVE",
	QuotaWeekLimit:     "Week Limit",
	QuotaFiveHourLimit: "5h Limit",
	QuotaAvailable:     "Quota available",
	QuotaPaceSafe:      "safe",
	QuotaPaceFast:      "fast",
	QuotaCredits:       "Credits",
	QuotaBankedResets:  "Banked Resets",
	QuotaClaimableFmt:  "(%d claimable)",

	DrawerContextTitle:       "Context",
	DrawerContextCopyTip:     "Copy context summary",
	ContextAllocation:        "Allocation",
	ContextIn:                "In",
	ContextCache:             "Cache",
	ContextOut:               "Out",
	ContextTurnsToCompactFmt: "~%d turns to /compact",
	ContextTopHeavy:          "Top Heavy",

	DrawerMediaTitle:           "Pre-Send Media",
	DrawerMediaClearPastedTip:  "Clear all pasted session media",
	DrawerMediaClearStagedTip:  "Clear staged media",
	DrawerMediaClipPreviewTip:  "Preview clipboard",
	DrawerMediaClipCompressTip: "Compress ≤1280px",
	DrawerMediaClipClearTip:    "Clear clipboard image",
	DrawerMediaZoomTip:         "Open image in full-viewport lightbox",
	DrawerMediaPreviewHintFmt:  "Click %s switch · %s delete",
	DrawerMediaEmpty:           "No pre-send images (paste or stage before sending to preview/delete).",

	DrawerGitTitle:         "Git",
	DrawerGitCopyBranchTip: "Copy branch name",
	GitWorkingTreeDirty:    "Working tree has uncommitted modifications.",
	GitWorkingTreeClean:    "Working tree clean.",
	GitNoBranch:            "no-branch",
	UnitFiles:              "files",

	DrawerAgentsTitle: "Subagents & Swarm Roster",
	DrawerAgentsEmpty: "No active subagents or swarm workers.",

	DrawerToolsTitle: "Tool Execution & Checklist Inspector",
	ToolsCompleted:   "Completed",
	DrawerToolsEmpty: "No tool calls or steps recorded yet.",

	DrawerCheckpointsTitle:  "Git Shadow Checkpoints (/undo) & Stashes",
	CheckpointTurn:          "Turn",
	CheckpointRestoreTipFmt: "Restore turn #%d",
	DrawerCheckpointsEmpty:  "No shadow checkpoints or stashes recorded in this session yet.",

	DrawerThemeTitle:  "Live Preset, Theme & Language",
	LabelPresets:      "Presets",
	LabelThemes:       "Themes",
	LabelLanguage:     "Language",
	LabelIconsBar:     "Icons/Bar",
	LanguageScopeNote: "Applies to drawers & dashboard only (HUD bar stays English)",

	DashTitle:                  "ANTIGRAVITY HUD COMMAND CENTER",
	DashTab1Full:               "1: Current Agents",
	DashTab1Short:              "[1:Agents]",
	DashTab2Full:               "2: Context & Quota",
	DashTab2Short:              "[2:Quota]",
	DashTab3Full:               "3: Git, Media & Stash",
	DashTab3Short:              "[3:Media]",
	DashTab4Full:               "4: Global Settings",
	DashTab4Short:              "[4:Global]",
	DashRefreshTip:             "Refresh live state",
	DashQuitTip:                "Close dashboard (q / Esc)",
	DashFooterHelp:             "[1-4/Tab] Tabs · [j/k/↑↓] Move · [Space/Enter] Select · [x] Delete · [u] Undo · [p/t/g] Preset/Theme/Lang · [q/Esc] Quit",
	DashTab3FooterHelp:         "[j/k/↑↓] Select · [Enter/z] Lightbox · [x/d] Delete · [X] Clear · [u] Undo · [q/Esc] Quit",
	DashLightboxFooterHelp:     "[←/→/h/l] Prev/Next · [x/d] Delete · [Esc/q/Enter/z] Back",
	BannerRefreshed:            "Refreshed live telemetry",
	BannerSavedConfigFmt:       "Saved config to %s",
	BannerResetConfig:          "Reset HUD configuration to defaults",
	BannerInspectingSessionFmt: "Inspecting session %s",
	BannerActionErrorFmt:       "Action error: %s",
	BannerLanguageChangedFmt:   "Language: %s",

	Tab1SessionsHeader:  "Active & Recent Antigravity Sessions",
	Tab1Discovered:      "discovered",
	Tab1CopyResumeTip:   "Copy /resume command to clipboard",
	Tab1SwarmHeader:     "Swarm Roster",
	Tab1LocalAgents:     "Local Session Agents",
	Tab1GoalLabel:       "Goal",
	Tab1NoSwarmWorkers:  "No active /swarm workers in this conversation.",
	Tab1BoardFeedHeader: "Recent Swarm Board Feed",
	Tab1HeadLabel:       "head",
	LabelCtx:            "Ctx",
	LabelSteps:          "Steps",
	StateWorking:        "working",
	StateWaiting:        "waiting",
	StateDone:           "done",

	Tab2ContextHeader:     "Context Window Allocation & Cache Health",
	Tab2CopyReportTip:     "Copy context report",
	Tab2Utilization:       "Utilization",
	Tab2FreshInput:        "Fresh Input",
	Tab2CacheRead:         "Cache Read",
	Tab2CacheCreation:     "Creation",
	Tab2ModelOutput:       "Model Output",
	Tab2Velocity:          "Velocity",
	Tab2CompactionHeader:  "Compaction Forecaster & Turn Velocity",
	Tab2AutoCompactTarget: "Auto-Compaction Target",
	Tab2AvgDelta:          "Avg Delta",
	Tab2TurnsRemainingFmt: "~%d turns remaining",
	Tab2HeadroomOK:        "Plenty of context headroom available",
	Tab2TurnSparkline:     "Turn Sparkline",
	Tab2TopHogsHeader:     "Top Token-Heavy Steps",
	Tab2NoHogs:            "No heavy token spikes recorded in transcript.jsonl yet.",
	Tab2QuotaHeader:       "Plan & Model Usage Quota",
	LabelStep:             "step",
	UnitTokens:            "tokens",
	UnitTokShort:          "tok",
	UnitTokPerSec:         "tok/s",
	UnitTokPerTurn:        "tok/turn",

	Tab3GitHeader:                    "Git Diff & Workspace",
	Tab3CheckpointsHeader:            "Git Shadow Checkpoints",
	UnitSnapshots:                    "snapshots",
	Tab3NoCheckpoints:                "No turn checkpoints created yet.",
	CheckpointRestoreWorkspaceTipFmt: "Restore workspace to turn #%d",
	Tab3MediaHeader:                  "Pre-Send Media Gallery",
	MediaGallery:                     "Gallery",
	MediaPasted:                      "Pasted",
	MediaStaged:                      "Staged",
	MediaClipboard:                   "Clipboard",
	MediaRecentScreenshot:            "Recent Screenshot",
	MediaSession:                     "Session",
	Tab3PreviewHeader:                "Thumbnail Preview",
	Tab3PreviewEmpty:                 "Select an image to preview in 24-bit ANSI",
	Tab3MediaEmpty:                   "No pre-send images (paste or stage before sending to preview/delete).",
	Tab3NoStaged:                     "(No staged attachments in tray)",
	MediaMetaDimensions:              "Dimensions",
	MediaMetaSize:                    "Size",
	MediaMetaTokens:                  "Tokens",
	MediaMetaSource:                  "Source",
	MediaMetaFile:                    "File",
	LightboxTitle:                    "Image Lightbox",
	LightboxBackToGallery:            "Back to Gallery",
	LightboxZoomHint:                 "Press Enter/z to zoom full-screen",
	LightboxDecodeError:              "Unable to render image preview",
	ViewerTitle:                      "Image Preview",
	ViewerModeHD:                     "HD Pixel",
	ViewerModeBlock:                  "Half-Block",
	ViewerBtnZoomIn:                  "Zoom +",
	ViewerBtnZoomOut:                 "Zoom -",
	ViewerBtnFit:                     "Fit",
	ViewerBtnPin:                     "Pin",
	ViewerBtnPinned:                  "Pinned",
	ViewerFooterHelp:                 "[←/→/h/l] Prev/Next · [+/-] Zoom · [0] Fit · [m] Mode · [p] Pin · [x] Delete · [q/Esc] Close",
	ViewerPanHelp:                    "[WASD/↑↓←→] Pan · [+/-] Zoom · [0] Fit · [m] Mode · [q/Esc] Close",
	Tab3StashHeader:                  "Prompt Stashes",
	StashLabel:                       "Stash",
	Tab3NoStashes:                    "No parked stashes.",
	StashPopTip:                      "Pop stash",
	StashDeleteTip:                   "Delete stash",

	Tab4GlobalAgentsHeader:       "Global Sessions & Running Agents",
	Tab4NoGlobalSessions:         "No global sessions or running agents discovered.",
	Tab4LivePreviewHeader:        "Live HUD Preview",
	Tab4SavesAtomicallyFmt:       "saves atomically to %s",
	Tab4TogglesHeader:            "Clickable Widget & Telemetry Toggles",
	ToggleShowModel:              "Model & Provider Badge",
	ToggleShowEffort:             "Reasoning Effort Level",
	ToggleShowProject:            "Workspace Project Path",
	ToggleGitEnabled:             "Git Branch & Porcelain Status",
	ToggleGitFileStats:           "Git Line Diff (+Added/-Deleted)",
	ToggleShowContextBar:         "Context Window Progress Meter",
	ToggleShowTokenBreakdown:     "Input / Cache / Output Breakdown",
	ToggleShowCompactionForecast: "Auto-Compaction Turn Forecaster",
	ToggleShowQuota:              "Account Quota Meter",
	ToggleShowResetTimer:         "Quota Reset Countdown",
	ToggleShowCost:               "Session USD Cost",
	ToggleShowSpeed:              "Token/s Velocity",
	ToggleShowSparkline:          "Braille Velocity Sparkline",
	ToggleShowTools:              "Active Tool Execution Pill",
	ToggleShowSwarm:              "Swarm & Subagent Roster Pill",
	ToggleShowTodos:              "UpdateSteps Checklist Pill",
	ToggleShowMedia:              "Pre-Send Media [×] Tray",
	ToggleShowClipboard:          "OS Clipboard Image Detector",
	ToggleShowCheckpoints:        "Git Shadow Checkpoints (/undo)",
	ToggleShowStash:              "Parked Draft Stashes (/stash)",
	ToggleShowPorts:              "Listening Localhost Ports",
	ToggleShowPresetPill:         "Interactive [◈ Preset ▾] Control",
	ToggleOSC8Links:              "OSC 8 IDE & Repo Hyperlinks",
	ToggleOSC8Actions:            "In-TUI agy-hud:// OSC 8 Actions",
}

var catalogZhCN = Catalog{
	Code:       "zh-CN",
	NativeName: "简体中文",
	ShortLabel: "简中",

	BtnClose:           "关闭",
	BtnCopy:            "复制",
	BtnCopyBranch:      "复制分支",
	BtnCopyResume:      "复制 /resume",
	BtnCopyDiagnostics: "复制诊断",
	BtnClear:           "清空",
	BtnClearAll:        "全部清空",
	BtnClearStaged:     "清空暂存",
	BtnClearPasted:     "清空粘贴",
	BtnPreview:         "预览",
	BtnCompress:        "压缩",
	BtnOptimizeClip:    "压缩 ≤1280px",
	BtnZoom:            "放大",
	BtnDelete:          "删除",
	BtnRemove:          "移除",
	BtnUndo:            "撤销",
	BtnPop:             "取出",
	BtnOpen:            "打开",
	BtnOpenInIDE:       "在 IDE 打开",
	BtnInspect:         "查看",
	BtnStage:           "暂存",
	BtnDashboard:       "控制面板",
	BtnStudio:          "工作台",
	BtnRefresh:         "刷新",
	BtnQuit:            "退出",
	BtnSave:            "保存",
	BtnReset:           "重置",
	BtnPrev:            "上一张",
	BtnNext:            "下一张",
	BtnBack:            "返回",

	DrawerTabQuota:        "配额",
	DrawerTabContext:      "上下文",
	DrawerTabGit:          "Git",
	DrawerTabMedia:        "图片",
	DrawerTabAgents:       "代理",
	DrawerTabTools:        "工具",
	DrawerTabCheckpoints:  "撤销",
	DrawerTabTheme:        "主题",
	DrawerCloseTip:        "关闭面板",
	DrawerSwitchTipFmt:    "切换到%s面板",
	DrawerOpenFullDashTip: "打开完整控制面板",
	DrawerOpenStudioTip:   "打开主题工作台",

	DrawerQuotaTitle:   "用量与模型配额",
	DrawerQuotaCopyTip: "复制用量配额摘要",
	QuotaEmpty:         "当前会话尚未上报模型配额遥测数据。",
	QuotaActiveBadge:   "当前使用",
	QuotaWeekLimit:     "每周限额",
	QuotaFiveHourLimit: "5小时限额",
	QuotaAvailable:     "配额充足",
	QuotaPaceSafe:      "平稳",
	QuotaPaceFast:      "偏快",
	QuotaCredits:       "积分余额",
	QuotaBankedResets:  "储备重置次数",
	QuotaClaimableFmt:  "（可领取 %d）",

	DrawerContextTitle:       "上下文",
	DrawerContextCopyTip:     "复制上下文摘要",
	ContextAllocation:        "占用分布",
	ContextIn:                "输入",
	ContextCache:             "缓存",
	ContextOut:               "输出",
	ContextTurnsToCompactFmt: "预计约 %d 轮后触发 /compact",
	ContextTopHeavy:          "高耗步骤",

	DrawerMediaTitle:           "待发送图片",
	DrawerMediaClearPastedTip:  "清空所有已粘贴会话图片",
	DrawerMediaClearStagedTip:  "清空暂存图片",
	DrawerMediaClipPreviewTip:  "预览剪贴板图片",
	DrawerMediaClipCompressTip: "压缩至 ≤1280px",
	DrawerMediaClipClearTip:    "清空剪贴板图片",
	DrawerMediaZoomTip:         "在全屏灯箱中查看大图",
	DrawerMediaPreviewHintFmt:  "点击 %s 切换预览 · %s 删除",
	DrawerMediaEmpty:           "暂无待发送图片（提交前粘贴或暂存后可在此预览与删除）。",

	DrawerGitTitle:         "Git",
	DrawerGitCopyBranchTip: "复制分支名",
	GitWorkingTreeDirty:    "工作区存在未提交的更改。",
	GitWorkingTreeClean:    "工作区干净。",
	GitNoBranch:            "无分支",
	UnitFiles:              "个文件",

	DrawerAgentsTitle: "子代理与集群成员",
	DrawerAgentsEmpty: "当前无活跃子代理或集群成员。",

	DrawerToolsTitle: "工具调用与任务清单",
	ToolsCompleted:   "已完成",
	DrawerToolsEmpty: "尚未记录任何工具调用或步骤。",

	DrawerCheckpointsTitle:  "Git 影子检查点 (/undo) 与暂存草稿",
	CheckpointTurn:          "轮次",
	CheckpointRestoreTipFmt: "恢复到第 #%d 轮",
	DrawerCheckpointsEmpty:  "当前会话暂无影子检查点或草稿暂存。",

	DrawerThemeTitle:  "预设、主题与语言设置",
	LabelPresets:      "预设",
	LabelThemes:       "主题",
	LabelLanguage:     "语言",
	LabelIconsBar:     "图标/进度条",
	LanguageScopeNote: "仅作用于二级菜单与控制面板（主 HUD 状态栏保持英文）",

	DashTitle:                  "ANTIGRAVITY HUD 控制中心",
	DashTab1Full:               "1: 当前会话代理",
	DashTab1Short:              "[1:代理]",
	DashTab2Full:               "2: 上下文与配额",
	DashTab2Short:              "[2:配额]",
	DashTab3Full:               "3: Git、图片与暂存",
	DashTab3Short:              "[3:图片]",
	DashTab4Full:               "4: 全局设置",
	DashTab4Short:              "[4:全局]",
	DashRefreshTip:             "刷新实时状态",
	DashQuitTip:                "关闭控制面板 (q / Esc)",
	DashFooterHelp:             "[1-4/Tab] 切页 · [j/k/↑↓] 移动 · [Space/Enter] 选择 · [x] 删除 · [u] 撤销 · [p/t/g] 预设/主题/语言 · [q/Esc] 退出",
	DashTab3FooterHelp:         "[j/k/↑↓] 选择 · [Enter/z] 大图灯箱 · [x/d] 删除 · [X] 清空 · [u] 撤销 · [q/Esc] 退出",
	DashLightboxFooterHelp:     "[←/→/h/l] 上/下一张 · [x/d] 删除 · [Esc/q/Enter/z] 返回",
	BannerRefreshed:            "已刷新实时遥测数据",
	BannerSavedConfigFmt:       "配置已保存至 %s",
	BannerResetConfig:          "已重置为默认 HUD 配置",
	BannerInspectingSessionFmt: "正在查看会话 %s",
	BannerActionErrorFmt:       "操作失败：%s",
	BannerLanguageChangedFmt:   "语言已切换：%s",

	Tab1SessionsHeader:  "活跃与近期 Antigravity 会话",
	Tab1Discovered:      "已发现",
	Tab1CopyResumeTip:   "复制 /resume 命令到剪贴板",
	Tab1SwarmHeader:     "集群成员列表",
	Tab1LocalAgents:     "本地会话代理",
	Tab1GoalLabel:       "目标",
	Tab1NoSwarmWorkers:  "当前对话中无活跃的 /swarm 成员。",
	Tab1BoardFeedHeader: "近期集群留言板动态",
	Tab1HeadLabel:       "最新",
	LabelCtx:            "上下文",
	LabelSteps:          "步骤",
	StateWorking:        "运行中",
	StateWaiting:        "等待中",
	StateDone:           "已完成",

	Tab2ContextHeader:     "上下文窗口占用与缓存健康度",
	Tab2CopyReportTip:     "复制上下文诊断报告",
	Tab2Utilization:       "总体占用",
	Tab2FreshInput:        "新增输入",
	Tab2CacheRead:         "缓存读取",
	Tab2CacheCreation:     "缓存写入",
	Tab2ModelOutput:       "模型输出",
	Tab2Velocity:          "生成速率",
	Tab2CompactionHeader:  "自动压缩预测与轮次速率",
	Tab2AutoCompactTarget: "自动压缩阈值",
	Tab2AvgDelta:          "平均增量",
	Tab2TurnsRemainingFmt: "预计剩余约 %d 轮",
	Tab2HeadroomOK:        "当前上下文余量充足",
	Tab2TurnSparkline:     "轮次趋势图",
	Tab2TopHogsHeader:     "高 Token 消耗步骤排行",
	Tab2NoHogs:            "transcript.jsonl 中尚未记录高 Token 峰值。",
	Tab2QuotaHeader:       "套餐与模型用量配额",
	LabelStep:             "步骤",
	UnitTokens:            "tokens",
	UnitTokShort:          "tok",
	UnitTokPerSec:         "tok/秒",
	UnitTokPerTurn:        "tok/轮",

	Tab3GitHeader:                    "Git 变更与工作区",
	Tab3CheckpointsHeader:            "Git 影子检查点",
	UnitSnapshots:                    "个快照",
	Tab3NoCheckpoints:                "尚未创建轮次检查点。",
	CheckpointRestoreWorkspaceTipFmt: "将工作区恢复到第 #%d 轮",
	Tab3MediaHeader:                  "待发送图片画廊",
	MediaGallery:                     "画廊",
	MediaPasted:                      "已粘贴",
	MediaStaged:                      "已暂存",
	MediaClipboard:                   "剪贴板",
	MediaRecentScreenshot:            "最近截图",
	MediaSession:                     "会话",
	Tab3PreviewHeader:                "缩略图预览",
	Tab3PreviewEmpty:                 "选择图片以 24 位真彩 ANSI 预览",
	Tab3MediaEmpty:                   "暂无待发送图片（提交前粘贴或暂存后可在此预览与删除）。",
	Tab3NoStaged:                     "（暂存托盘为空）",
	MediaMetaDimensions:              "分辨率",
	MediaMetaSize:                    "大小",
	MediaMetaTokens:                  "预估 Token",
	MediaMetaSource:                  "来源",
	MediaMetaFile:                    "文件",
	LightboxTitle:                    "全屏图片灯箱",
	LightboxBackToGallery:            "返回画廊",
	LightboxZoomHint:                 "按 Enter/z 全屏查看大图",
	LightboxDecodeError:              "无法解码图片预览",
	ViewerTitle:                      "高清图片预览",
	ViewerModeHD:                     "高清像素",
	ViewerModeBlock:                  "半块彩图",
	ViewerBtnZoomIn:                  "放大 +",
	ViewerBtnZoomOut:                 "缩小 -",
	ViewerBtnFit:                     "适应窗口",
	ViewerBtnPin:                     "固定",
	ViewerBtnPinned:                  "已固定",
	ViewerFooterHelp:                 "[←/→/h/l] 上/下一张 · [+/-] 缩放 · [0] 适应 · [m] 模式 · [p] 固定 · [x] 删除 · [q/Esc] 关闭",
	ViewerPanHelp:                    "[WASD/↑↓←→] 平移 · [+/-] 缩放 · [0] 适应 · [m] 模式 · [q/Esc] 关闭",
	Tab3StashHeader:                  "草稿暂存箱",
	StashLabel:                       "暂存",
	Tab3NoStashes:                    "暂无已保存的草稿暂存。",
	StashPopTip:                      "取出暂存",
	StashDeleteTip:                   "删除暂存",

	Tab4GlobalAgentsHeader:       "全局会话与代理运行信息",
	Tab4NoGlobalSessions:         "暂未发现全局会话或运行中的代理。",
	Tab4LivePreviewHeader:        "HUD 实时预览",
	Tab4SavesAtomicallyFmt:       "原子写入至 %s",
	Tab4TogglesHeader:            "可点击组件与遥测开关",
	ToggleShowModel:              "模型与提供商徽章",
	ToggleShowEffort:             "推理强度级别",
	ToggleShowProject:            "工作区项目路径",
	ToggleGitEnabled:             "Git 分支与状态",
	ToggleGitFileStats:           "Git 行数增删统计",
	ToggleShowContextBar:         "上下文窗口进度条",
	ToggleShowTokenBreakdown:     "输入/缓存/输出明细",
	ToggleShowCompactionForecast: "自动压缩轮次预测",
	ToggleShowQuota:              "账号配额进度条",
	ToggleShowResetTimer:         "配额重置倒计时",
	ToggleShowCost:               "会话美元费用",
	ToggleShowSpeed:              "Token/秒 生成速度",
	ToggleShowSparkline:          "盲文速率折线图",
	ToggleShowTools:              "活跃工具调用徽章",
	ToggleShowSwarm:              "集群与子代理徽章",
	ToggleShowTodos:              "任务步骤清单徽章",
	ToggleShowMedia:              "待发送图片 [×] 托盘",
	ToggleShowClipboard:          "系统剪贴板图片检测",
	ToggleShowCheckpoints:        "Git 影子检查点 (/undo)",
	ToggleShowStash:              "暂存提示草稿 (/stash)",
	ToggleShowPorts:              "本地监听端口检测",
	ToggleShowPresetPill:         "交互式 [◈ 预设 ▾] 按钮",
	ToggleOSC8Links:              "OSC 8 IDE 与仓库超链接",
	ToggleOSC8Actions:            "终端内 agy-hud:// 动作链接",
}

var catalogZhTW = Catalog{
	Code:       "zh-TW",
	NativeName: "繁體中文",
	ShortLabel: "繁中",

	BtnClose:           "關閉",
	BtnCopy:            "複製",
	BtnCopyBranch:      "複製分支",
	BtnCopyResume:      "複製 /resume",
	BtnCopyDiagnostics: "複製診斷",
	BtnClear:           "清除",
	BtnClearAll:        "全部清除",
	BtnClearStaged:     "清除暫存",
	BtnClearPasted:     "清除貼上",
	BtnPreview:         "預覽",
	BtnCompress:        "壓縮",
	BtnOptimizeClip:    "壓縮 ≤1280px",
	BtnZoom:            "放大",
	BtnDelete:          "刪除",
	BtnRemove:          "移除",
	BtnUndo:            "復原",
	BtnPop:             "取出",
	BtnOpen:            "開啟",
	BtnOpenInIDE:       "在 IDE 開啟",
	BtnInspect:         "檢視",
	BtnStage:           "暫存",
	BtnDashboard:       "控制面板",
	BtnStudio:          "工作台",
	BtnRefresh:         "重新整理",
	BtnQuit:            "結束",
	BtnSave:            "儲存",
	BtnReset:           "重設",
	BtnPrev:            "上一張",
	BtnNext:            "下一張",
	BtnBack:            "返回",

	DrawerTabQuota:        "配額",
	DrawerTabContext:      "上下文",
	DrawerTabGit:          "Git",
	DrawerTabMedia:        "圖片",
	DrawerTabAgents:       "代理",
	DrawerTabTools:        "工具",
	DrawerTabCheckpoints:  "復原",
	DrawerTabTheme:        "主題",
	DrawerCloseTip:        "關閉面板",
	DrawerSwitchTipFmt:    "切換至%s面板",
	DrawerOpenFullDashTip: "開啟完整控制面板",
	DrawerOpenStudioTip:   "開啟主題工作台",

	DrawerQuotaTitle:   "用量與模型配額",
	DrawerQuotaCopyTip: "複製用量配額摘要",
	QuotaEmpty:         "目前工作階段尚未回報模型配額遙測資料。",
	QuotaActiveBadge:   "使用中",
	QuotaWeekLimit:     "每週上限",
	QuotaFiveHourLimit: "5小時上限",
	QuotaAvailable:     "配額充足",
	QuotaPaceSafe:      "平穩",
	QuotaPaceFast:      "偏快",
	QuotaCredits:       "點數餘額",
	QuotaBankedResets:  "儲備重設次數",
	QuotaClaimableFmt:  "（可領取 %d）",

	DrawerContextTitle:       "上下文",
	DrawerContextCopyTip:     "複製上下文摘要",
	ContextAllocation:        "佔用分佈",
	ContextIn:                "輸入",
	ContextCache:             "快取",
	ContextOut:               "輸出",
	ContextTurnsToCompactFmt: "約 %d 輪後觸發 /compact",
	ContextTopHeavy:          "高耗步驟",

	DrawerMediaTitle:           "待發送圖片",
	DrawerMediaClearPastedTip:  "清除所有已貼上工作階段圖片",
	DrawerMediaClearStagedTip:  "清除暫存圖片",
	DrawerMediaClipPreviewTip:  "預覽剪貼簿圖片",
	DrawerMediaClipCompressTip: "壓縮至 ≤1280px",
	DrawerMediaClipClearTip:    "清除剪貼簿圖片",
	DrawerMediaZoomTip:         "在全螢幕燈箱檢視大圖",
	DrawerMediaPreviewHintFmt:  "點擊 %s 切換預覽 · %s 刪除",
	DrawerMediaEmpty:           "目前沒有待發送圖片（送出前貼上或暫存即可在此預覽與刪除）。",

	DrawerGitTitle:         "Git",
	DrawerGitCopyBranchTip: "複製分支名稱",
	GitWorkingTreeDirty:    "工作目錄有尚未提交的變更。",
	GitWorkingTreeClean:    "工作目錄乾淨。",
	GitNoBranch:            "無分支",
	UnitFiles:              "個檔案",

	DrawerAgentsTitle: "子代理與叢集成員",
	DrawerAgentsEmpty: "目前沒有活躍的子代理或叢集成員。",

	DrawerToolsTitle: "工具執行與任務清單",
	ToolsCompleted:   "已完成",
	DrawerToolsEmpty: "尚未記錄任何工具呼叫或步驟。",

	DrawerCheckpointsTitle:  "Git 影子檢查點 (/undo) 與暫存草稿",
	CheckpointTurn:          "輪次",
	CheckpointRestoreTipFmt: "還原至第 #%d 輪",
	DrawerCheckpointsEmpty:  "目前工作階段尚無影子檢查點或暫存草稿。",

	DrawerThemeTitle:  "預設、主題與語言設定",
	LabelPresets:      "預設",
	LabelThemes:       "主題",
	LabelLanguage:     "語言",
	LabelIconsBar:     "圖示/進度條",
	LanguageScopeNote: "僅套用於次級選單與控制面板（主 HUD 狀態列維持英文）",

	DashTitle:                  "ANTIGRAVITY HUD 控制中心",
	DashTab1Full:               "1: 目前工作階段代理",
	DashTab1Short:              "[1:代理]",
	DashTab2Full:               "2: 上下文與配額",
	DashTab2Short:              "[2:配額]",
	DashTab3Full:               "3: Git、圖片與暫存",
	DashTab3Short:              "[3:圖片]",
	DashTab4Full:               "4: 全域設定",
	DashTab4Short:              "[4:全域]",
	DashRefreshTip:             "重新整理即時狀態",
	DashQuitTip:                "關閉控制面板 (q / Esc)",
	DashFooterHelp:             "[1-4/Tab] 切換分頁 · [j/k/↑↓] 移動 · [Space/Enter] 選取 · [x] 刪除 · [u] 復原 · [p/t/g] 預設/主題/語言 · [q/Esc] 結束",
	DashTab3FooterHelp:         "[j/k/↑↓] 選取 · [Enter/z] 大圖燈箱 · [x/d] 刪除 · [X] 清除 · [u] 復原 · [q/Esc] 結束",
	DashLightboxFooterHelp:     "[←/→/h/l] 上/下一張 · [x/d] 刪除 · [Esc/q/Enter/z] 返回",
	BannerRefreshed:            "已重新整理即時遙測資料",
	BannerSavedConfigFmt:       "設定已儲存至 %s",
	BannerResetConfig:          "已重設為預設 HUD 設定",
	BannerInspectingSessionFmt: "正在檢視工作階段 %s",
	BannerActionErrorFmt:       "操作錯誤：%s",
	BannerLanguageChangedFmt:   "語言已切換：%s",

	Tab1SessionsHeader:  "活躍與近期 Antigravity 工作階段",
	Tab1Discovered:      "已偵測",
	Tab1CopyResumeTip:   "複製 /resume 指令至剪貼簿",
	Tab1SwarmHeader:     "叢集成員清單",
	Tab1LocalAgents:     "本機工作階段代理",
	Tab1GoalLabel:       "目標",
	Tab1NoSwarmWorkers:  "目前對話中無活躍的 /swarm 成員。",
	Tab1BoardFeedHeader: "近期叢集留言板動態",
	Tab1HeadLabel:       "最新",
	LabelCtx:            "上下文",
	LabelSteps:          "步驟",
	StateWorking:        "執行中",
	StateWaiting:        "等待中",
	StateDone:           "已完成",

	Tab2ContextHeader:     "上下文視窗配置與快取健康度",
	Tab2CopyReportTip:     "複製上下文診斷報告",
	Tab2Utilization:       "整體使用率",
	Tab2FreshInput:        "新增輸入",
	Tab2CacheRead:         "快取讀取",
	Tab2CacheCreation:     "快取建立",
	Tab2ModelOutput:       "模型輸出",
	Tab2Velocity:          "產生速率",
	Tab2CompactionHeader:  "自動壓縮預測與輪次速率",
	Tab2AutoCompactTarget: "自動壓縮門檻",
	Tab2AvgDelta:          "平均增量",
	Tab2TurnsRemainingFmt: "預估剩餘約 %d 輪",
	Tab2HeadroomOK:        "目前上下文餘裕充足",
	Tab2TurnSparkline:     "輪次走勢圖",
	Tab2TopHogsHeader:     "高 Token 消耗步驟排行",
	Tab2NoHogs:            "transcript.jsonl 中尚未記錄高 Token 峰值。",
	Tab2QuotaHeader:       "方案與模型用量配額",
	LabelStep:             "步驟",
	UnitTokens:            "tokens",
	UnitTokShort:          "tok",
	UnitTokPerSec:         "tok/秒",
	UnitTokPerTurn:        "tok/輪",

	Tab3GitHeader:                    "Git 差異與工作區",
	Tab3CheckpointsHeader:            "Git 影子檢查點",
	UnitSnapshots:                    "個快照",
	Tab3NoCheckpoints:                "尚未建立輪次檢查點。",
	CheckpointRestoreWorkspaceTipFmt: "將工作區還原至第 #%d 輪",
	Tab3MediaHeader:                  "待發送圖片圖庫",
	MediaGallery:                     "圖庫",
	MediaPasted:                      "已貼上",
	MediaStaged:                      "已暫存",
	MediaClipboard:                   "剪貼簿",
	MediaRecentScreenshot:            "最近螢幕截圖",
	MediaSession:                     "工作階段",
	Tab3PreviewHeader:                "縮圖預覽",
	Tab3PreviewEmpty:                 "選取圖片以 24 位元 ANSI 預覽",
	Tab3MediaEmpty:                   "目前沒有待發送圖片（送出前貼上或暫存即可在此預覽與刪除）。",
	Tab3NoStaged:                     "（暫存托盤為空）",
	MediaMetaDimensions:              "解析度",
	MediaMetaSize:                    "大小",
	MediaMetaTokens:                  "預估 Token",
	MediaMetaSource:                  "來源",
	MediaMetaFile:                    "檔案",
	LightboxTitle:                    "全螢幕圖片燈箱",
	LightboxBackToGallery:            "返回圖庫",
	LightboxZoomHint:                 "按 Enter/z 全螢幕檢視大圖",
	LightboxDecodeError:              "無法解碼圖片預覽",
	ViewerTitle:                      "高畫質圖片預覽",
	ViewerModeHD:                     "高畫質像素",
	ViewerModeBlock:                  "半塊彩圖",
	ViewerBtnZoomIn:                  "放大 +",
	ViewerBtnZoomOut:                 "縮小 -",
	ViewerBtnFit:                     "符合視窗",
	ViewerBtnPin:                     "釘選",
	ViewerBtnPinned:                  "已釘選",
	ViewerFooterHelp:                 "[←/→/h/l] 上/下一張 · [+/-] 縮放 · [0] 符合 · [m] 模式 · [p] 釘選 · [x] 刪除 · [q/Esc] 關閉",
	ViewerPanHelp:                    "[WASD/↑↓←→] 平移 · [+/-] 縮放 · [0] 符合 · [m] 模式 · [q/Esc] 關閉",
	Tab3StashHeader:                  "草稿暫存箱",
	StashLabel:                       "暫存",
	Tab3NoStashes:                    "目前沒有已保存的草稿暫存。",
	StashPopTip:                      "取出暫存",
	StashDeleteTip:                   "刪除暫存",

	Tab4GlobalAgentsHeader:       "全域工作階段與代理運行資訊",
	Tab4NoGlobalSessions:         "尚未偵測到全域工作階段或執行中的代理。",
	Tab4LivePreviewHeader:        "HUD 即時預覽",
	Tab4SavesAtomicallyFmt:       "原子寫入至 %s",
	Tab4TogglesHeader:            "可點擊元件與遙測開關",
	ToggleShowModel:              "模型與供應商徽章",
	ToggleShowEffort:             "推理強度等級",
	ToggleShowProject:            "工作區專案路徑",
	ToggleGitEnabled:             "Git 分支與狀態",
	ToggleGitFileStats:           "Git 行數增減統計",
	ToggleShowContextBar:         "上下文視窗進度條",
	ToggleShowTokenBreakdown:     "輸入/快取/輸出明細",
	ToggleShowCompactionForecast: "自動壓縮輪次預測",
	ToggleShowQuota:              "帳號配額進度條",
	ToggleShowResetTimer:         "配額重設倒數",
	ToggleShowCost:               "工作階段美元費用",
	ToggleShowSpeed:              "Token/秒 產生速度",
	ToggleShowSparkline:          "點字速率走勢圖",
	ToggleShowTools:              "活躍工具執行徽章",
	ToggleShowSwarm:              "叢集與子代理徽章",
	ToggleShowTodos:              "任務步驟清單徽章",
	ToggleShowMedia:              "媒體圖片 [×] 托盤",
	ToggleShowClipboard:          "系統剪貼簿圖片偵測",
	ToggleShowCheckpoints:        "Git 影子檢查點 (/undo)",
	ToggleShowStash:              "暫存提示草稿 (/stash)",
	ToggleShowPorts:              "本機監聽連接埠偵測",
	ToggleShowPresetPill:         "互動式 [◈ 預設 ▾] 按鈕",
	ToggleOSC8Links:              "OSC 8 IDE 與倉庫超連結",
	ToggleOSC8Actions:            "終端機內 agy-hud:// 動作連結",
}

var catalogJA = Catalog{
	Code:       "ja",
	NativeName: "日本語",
	ShortLabel: "日本語",

	BtnClose:           "閉じる",
	BtnCopy:            "コピー",
	BtnCopyBranch:      "ブランチコピー",
	BtnCopyResume:      "/resume コピー",
	BtnCopyDiagnostics: "診断コピー",
	BtnClear:           "クリア",
	BtnClearAll:        "すべて削除",
	BtnClearStaged:     "ステージ削除",
	BtnClearPasted:     "貼付削除",
	BtnPreview:         "プレビュー",
	BtnCompress:        "圧縮",
	BtnOptimizeClip:    "最適化 ≤1280px",
	BtnZoom:            "拡大",
	BtnDelete:          "削除",
	BtnRemove:          "削除",
	BtnUndo:            "元に戻す",
	BtnPop:             "復元",
	BtnOpen:            "開く",
	BtnOpenInIDE:       "IDE で開く",
	BtnInspect:         "確認",
	BtnStage:           "追加",
	BtnDashboard:       "ダッシュボード",
	BtnStudio:          "スタジオ",
	BtnRefresh:         "更新",
	BtnQuit:            "終了",
	BtnSave:            "保存",
	BtnReset:           "初期化",
	BtnPrev:            "前へ",
	BtnNext:            "次へ",
	BtnBack:            "戻る",

	DrawerTabQuota:        "残量",
	DrawerTabContext:      "文脈",
	DrawerTabGit:          "Git",
	DrawerTabMedia:        "画像",
	DrawerTabAgents:       "サブ",
	DrawerTabTools:        "ツール",
	DrawerTabCheckpoints:  "戻す",
	DrawerTabTheme:        "テーマ",
	DrawerCloseTip:        "ドロワーを閉じる",
	DrawerSwitchTipFmt:    "%sインスペクタへ切替",
	DrawerOpenFullDashTip: "ダッシュボードを開く",
	DrawerOpenStudioTip:   "テーマスタジオを開く",

	DrawerQuotaTitle:   "使用量とモデルクォータ",
	DrawerQuotaCopyTip: "クォータ要約をコピー",
	QuotaEmpty:         "このセッションではクォータ情報がまだ受信されていません。",
	QuotaActiveBadge:   "使用中",
	QuotaWeekLimit:     "週間上限",
	QuotaFiveHourLimit: "5時間上限",
	QuotaAvailable:     "残量あり",
	QuotaPaceSafe:      "安全",
	QuotaPaceFast:      "消費早",
	QuotaCredits:       "クレジット",
	QuotaBankedResets:  "保有リセット",
	QuotaClaimableFmt:  "（受取可 %d）",

	DrawerContextTitle:       "コンテキスト",
	DrawerContextCopyTip:     "コンテキスト要約をコピー",
	ContextAllocation:        "使用内訳",
	ContextIn:                "入力",
	ContextCache:             "キャッシュ",
	ContextOut:               "出力",
	ContextTurnsToCompactFmt: "約 %d ターンで /compact",
	ContextTopHeavy:          "高消費",

	DrawerMediaTitle:           "送信前画像",
	DrawerMediaClearPastedTip:  "貼り付け画像をすべて削除",
	DrawerMediaClearStagedTip:  "ステージ済み画像を削除",
	DrawerMediaClipPreviewTip:  "クリップボードをプレビュー",
	DrawerMediaClipCompressTip: "≤1280px に圧縮",
	DrawerMediaClipClearTip:    "クリップボード画像をクリア",
	DrawerMediaZoomTip:         "ライトボックスで全画面表示",
	DrawerMediaPreviewHintFmt:  "%s 切替 · %s 削除",
	DrawerMediaEmpty:           "送信前の画像はありません（送信前に貼り付けまたはステージしてプレビュー・削除できます）。",

	DrawerGitTitle:         "Git",
	DrawerGitCopyBranchTip: "ブランチ名をコピー",
	GitWorkingTreeDirty:    "未コミットの変更があります。",
	GitWorkingTreeClean:    "作業ツリーはクリーンです。",
	GitNoBranch:            "ブランチなし",
	UnitFiles:              "件",

	DrawerAgentsTitle: "サブエージェント & スウォーム",
	DrawerAgentsEmpty: "実行中のサブエージェントやワーカーはありません。",

	DrawerToolsTitle: "ツール実行とチェックリスト",
	ToolsCompleted:   "完了済み",
	DrawerToolsEmpty: "ツール呼び出しやステップはまだ記録されていません。",

	DrawerCheckpointsTitle:  "Git シャドウチェックポイント (/undo) & スタッシュ",
	CheckpointTurn:          "ターン",
	CheckpointRestoreTipFmt: "ターン #%d へ復元",
	DrawerCheckpointsEmpty:  "このセッションにはチェックポイントやスタッシュがありません。",

	DrawerThemeTitle:  "プリセット・テーマ・言語切替",
	LabelPresets:      "プリセット",
	LabelThemes:       "テーマ",
	LabelLanguage:     "言語",
	LabelIconsBar:     "アイコン/バー",
	LanguageScopeNote: "ドロワーとダッシュボードのみ適用（HUD バーは英語維持）",

	DashTitle:                  "ANTIGRAVITY HUD コマンドセンター",
	DashTab1Full:               "1: 現在のエージェント",
	DashTab1Short:              "[1:エージェント]",
	DashTab2Full:               "2: 文脈 & クォータ",
	DashTab2Short:              "[2:クォータ]",
	DashTab3Full:               "3: Git・画像・スタッシュ",
	DashTab3Short:              "[3:画像]",
	DashTab4Full:               "4: グローバル設定",
	DashTab4Short:              "[4:全体設定]",
	DashRefreshTip:             "最新状態に更新",
	DashQuitTip:                "ダッシュボードを閉じる (q / Esc)",
	DashFooterHelp:             "[1-4/Tab] タブ · [j/k/↑↓] 移動 · [Space/Enter] 選択 · [x] 削除 · [u] 戻す · [p/t/g] プリセット/テーマ/言語 · [q/Esc] 終了",
	DashTab3FooterHelp:         "[j/k/↑↓] 選択 · [Enter/z] 拡大表示 · [x/d] 削除 · [X] 全削除 · [u] 戻す · [q/Esc] 終了",
	DashLightboxFooterHelp:     "[←/→/h/l] 前/次 · [x/d] 削除 · [Esc/q/Enter/z] 戻る",
	BannerRefreshed:            "最新テレメトリを更新しました",
	BannerSavedConfigFmt:       "設定を %s に保存しました",
	BannerResetConfig:          "HUD 設定をデフォルトに初期化しました",
	BannerInspectingSessionFmt: "セッション %s を表示中",
	BannerActionErrorFmt:       "アクションエラー: %s",
	BannerLanguageChangedFmt:   "言語: %s",

	Tab1SessionsHeader:  "アクティブおよび最近のセッション",
	Tab1Discovered:      "件検出",
	Tab1CopyResumeTip:   "/resume コマンドをコピー",
	Tab1SwarmHeader:     "スウォーム一覧",
	Tab1LocalAgents:     "ローカルエージェント",
	Tab1GoalLabel:       "目標",
	Tab1NoSwarmWorkers:  "この会話にアクティブな /swarm ワーカーはありません。",
	Tab1BoardFeedHeader: "スウォーム掲示板ログ",
	Tab1HeadLabel:       "最新",
	LabelCtx:            "文脈",
	LabelSteps:          "手順",
	StateWorking:        "稼働中",
	StateWaiting:        "待機中",
	StateDone:           "完了",

	Tab2ContextHeader:     "コンテキスト割り当てとキャッシュ状態",
	Tab2CopyReportTip:     "コンテキスト診断をコピー",
	Tab2Utilization:       "使用率",
	Tab2FreshInput:        "新規入力",
	Tab2CacheRead:         "キャッシュ読込",
	Tab2CacheCreation:     "キャッシュ作成",
	Tab2ModelOutput:       "モデル出力",
	Tab2Velocity:          "生成速度",
	Tab2CompactionHeader:  "自動圧縮予測とターン速度",
	Tab2AutoCompactTarget: "自動圧縮しきい値",
	Tab2AvgDelta:          "平均増加",
	Tab2TurnsRemainingFmt: "残り約 %d ターン",
	Tab2HeadroomOK:        "コンテキストには十分な余裕があります",
	Tab2TurnSparkline:     "ターン推移",
	Tab2TopHogsHeader:     "トークン高消費ステップ",
	Tab2NoHogs:            "transcript.jsonl に高トークン消費はまだありません。",
	Tab2QuotaHeader:       "プランとモデル使用量クォータ",
	LabelStep:             "手順",
	UnitTokens:            "tokens",
	UnitTokShort:          "tok",
	UnitTokPerSec:         "tok/秒",
	UnitTokPerTurn:        "tok/回",

	Tab3GitHeader:                    "Git 差分とワークスペース",
	Tab3CheckpointsHeader:            "Git シャドウチェックポイント",
	UnitSnapshots:                    "件",
	Tab3NoCheckpoints:                "チェックポイントはまだ作成されていません。",
	CheckpointRestoreWorkspaceTipFmt: "ワークスペースをターン #%d へ復元",
	Tab3MediaHeader:                  "送信前画像ギャラリー",
	MediaGallery:                     "ギャラリー",
	MediaPasted:                      "貼付済み",
	MediaStaged:                      "ステージ済",
	MediaClipboard:                   "クリップボード",
	MediaRecentScreenshot:            "最新スクショ",
	MediaSession:                     "セッション",
	Tab3PreviewHeader:                "サムネイルプレビュー",
	Tab3PreviewEmpty:                 "画像を選択すると 24bit ANSI でプレビュー表示します",
	Tab3MediaEmpty:                   "送信前の画像はありません（送信前に貼り付けまたはステージしてプレビュー・削除できます）。",
	Tab3NoStaged:                     "（ステージ済み添付はありません）",
	MediaMetaDimensions:              "解像度",
	MediaMetaSize:                    "サイズ",
	MediaMetaTokens:                  "トークン",
	MediaMetaSource:                  "ソース",
	MediaMetaFile:                    "ファイル",
	LightboxTitle:                    "画像ライトボックス",
	LightboxBackToGallery:            "ギャラリーへ戻る",
	LightboxZoomHint:                 "Enter/z で全画面表示",
	LightboxDecodeError:              "画像をデコードできません",
	ViewerTitle:                      "高精細画像プレビュー",
	ViewerModeHD:                     "HDピクセル",
	ViewerModeBlock:                  "ハーフブロック",
	ViewerBtnZoomIn:                  "拡大 +",
	ViewerBtnZoomOut:                 "縮小 -",
	ViewerBtnFit:                     "全体表示",
	ViewerBtnPin:                     "ピン留め",
	ViewerBtnPinned:                  "固定中",
	ViewerFooterHelp:                 "[←/→/h/l] 前/次 · [+/-] ズーム · [0] 全体 · [m] モード · [p] 固定 · [x] 削除 · [q/Esc] 閉じる",
	ViewerPanHelp:                    "[WASD/↑↓←→] 移動 · [+/-] ズーム · [0] 全体 · [m] モード · [q/Esc] 閉じる",
	Tab3StashHeader:                  "プロンプトスタッシュ",
	StashLabel:                       "スタッシュ",
	Tab3NoStashes:                    "保存されたスタッシュはありません。",
	StashPopTip:                      "スタッシュを復元",
	StashDeleteTip:                   "スタッシュを削除",

	Tab4GlobalAgentsHeader:       "グローバルセッションと稼働中エージェント",
	Tab4NoGlobalSessions:         "グローバルセッションや稼働中のエージェントは見つかりませんでした。",
	Tab4LivePreviewHeader:        "HUD ライブプレビュー",
	Tab4SavesAtomicallyFmt:       "%s へアトミック保存",
	Tab4TogglesHeader:            "ウィジェット & テレメトリ表示設定",
	ToggleShowModel:              "モデル & プロバイダバッジ",
	ToggleShowEffort:             "推論レベル表示",
	ToggleShowProject:            "プロジェクトパス",
	ToggleGitEnabled:             "Git ブランチ & 状態",
	ToggleGitFileStats:           "Git 行差分 (+追加/-削除)",
	ToggleShowContextBar:         "コンテキスト使用率バー",
	ToggleShowTokenBreakdown:     "入力 / キャッシュ / 出力内訳",
	ToggleShowCompactionForecast: "自動圧縮ターン予測",
	ToggleShowQuota:              "アカウントクォータバー",
	ToggleShowResetTimer:         "クォータリセット残り時間",
	ToggleShowCost:               "セッション USD コスト",
	ToggleShowSpeed:              "Token/秒 生成速度",
	ToggleShowSparkline:          "点字スパークライン",
	ToggleShowTools:              "実行中ツール表示",
	ToggleShowSwarm:              "スウォーム & サブエージェント",
	ToggleShowTodos:              "ステップ進捗チェックリスト",
	ToggleShowMedia:              "メディア画像 [×] トレイ",
	ToggleShowClipboard:          "クリップボード画像検出",
	ToggleShowCheckpoints:        "Git チェックポイント (/undo)",
	ToggleShowStash:              "プロンプトスタッシュ (/stash)",
	ToggleShowPorts:              "ローカル待機ポート",
	ToggleShowPresetPill:         "プリセット切替 [◈ Preset ▾]",
	ToggleOSC8Links:              "OSC 8 IDE & リポジトリリンク",
	ToggleOSC8Actions:            "端末内 agy-hud:// アクション",
}

var catalogKO = Catalog{
	Code:       "ko",
	NativeName: "한국어",
	ShortLabel: "한국어",

	BtnClose:           "닫기",
	BtnCopy:            "복사",
	BtnCopyBranch:      "브랜치 복사",
	BtnCopyResume:      "/resume 복사",
	BtnCopyDiagnostics: "진단 복사",
	BtnClear:           "비우기",
	BtnClearAll:        "모두 삭제",
	BtnClearStaged:     "스테이지 비우기",
	BtnClearPasted:     "붙여넣기 비우기",
	BtnPreview:         "미리보기",
	BtnCompress:        "압축",
	BtnOptimizeClip:    "최적화 ≤1280px",
	BtnZoom:            "확대",
	BtnDelete:          "삭제",
	BtnRemove:          "제거",
	BtnUndo:            "복원",
	BtnPop:             "꺼내기",
	BtnOpen:            "열기",
	BtnOpenInIDE:       "IDE에서 열기",
	BtnInspect:         "살펴보기",
	BtnStage:           "추가",
	BtnDashboard:       "대시보드",
	BtnStudio:          "스튜디오",
	BtnRefresh:         "새로고침",
	BtnQuit:            "종료",
	BtnSave:            "저장",
	BtnReset:           "초기화",
	BtnPrev:            "이전",
	BtnNext:            "다음",
	BtnBack:            "뒤로",

	DrawerTabQuota:        "할당",
	DrawerTabContext:      "문맥",
	DrawerTabGit:          "Git",
	DrawerTabMedia:        "이미지",
	DrawerTabAgents:       "에이전트",
	DrawerTabTools:        "도구",
	DrawerTabCheckpoints:  "복원",
	DrawerTabTheme:        "테마",
	DrawerCloseTip:        "드로어 닫기",
	DrawerSwitchTipFmt:    "%s 인스펙터로 전환",
	DrawerOpenFullDashTip: "전체 대시보드 열기",
	DrawerOpenStudioTip:   "테마 스튜디오 열기",

	DrawerQuotaTitle:   "사용량 및 모델 할당량",
	DrawerQuotaCopyTip: "할당량 요약 복사",
	QuotaEmpty:         "이 세션에서 아직 모델 할당량 데이터가 수신되지 않았습니다.",
	QuotaActiveBadge:   "활성",
	QuotaWeekLimit:     "주간 한도",
	QuotaFiveHourLimit: "5시간 한도",
	QuotaAvailable:     "여유 있음",
	QuotaPaceSafe:      "안정",
	QuotaPaceFast:      "빠름",
	QuotaCredits:       "크레딧",
	QuotaBankedResets:  "보유 리셋",
	QuotaClaimableFmt:  "(수령 가능 %d)",

	DrawerContextTitle:       "컨텍스트",
	DrawerContextCopyTip:     "컨텍스트 요약 복사",
	ContextAllocation:        "할당 내역",
	ContextIn:                "입력",
	ContextCache:             "캐시",
	ContextOut:               "출력",
	ContextTurnsToCompactFmt: "/compact까지 약 %d턴",
	ContextTopHeavy:          "상위 소모",

	DrawerMediaTitle:           "전송 전 이미지",
	DrawerMediaClearPastedTip:  "붙여넣은 세션 이미지 모두 삭제",
	DrawerMediaClearStagedTip:  "스테이징된 이미지 비우기",
	DrawerMediaClipPreviewTip:  "클립보드 미리보기",
	DrawerMediaClipCompressTip: "≤1280px로 압축",
	DrawerMediaClipClearTip:    "클립보드 이미지 지우기",
	DrawerMediaZoomTip:         "전체 화면 라이트박스로 보기",
	DrawerMediaPreviewHintFmt:  "%s 전환 · %s 삭제",
	DrawerMediaEmpty:           "전송 전 이미지가 없습니다 (전송 전에 붙여넣거나 스테이징하면 여기서 미리보기 및 삭제 가능).",

	DrawerGitTitle:         "Git",
	DrawerGitCopyBranchTip: "브랜치 이름 복사",
	GitWorkingTreeDirty:    "커밋되지 않은 변경 사항이 있습니다.",
	GitWorkingTreeClean:    "작업 트리가 깨끗합니다.",
	GitNoBranch:            "브랜치 없음",
	UnitFiles:              "개 파일",

	DrawerAgentsTitle: "서브에이전트 및 스웜 목록",
	DrawerAgentsEmpty: "활성 서브에이전트 또는 스웜 워커가 없습니다.",

	DrawerToolsTitle: "도구 실행 및 체크리스트",
	ToolsCompleted:   "완료됨",
	DrawerToolsEmpty: "아직 기록된 도구 호출이나 단계가 없습니다.",

	DrawerCheckpointsTitle:  "Git 섀도우 체크포인트 (/undo) 및 스태시",
	CheckpointTurn:          "턴",
	CheckpointRestoreTipFmt: "턴 #%d로 복원",
	DrawerCheckpointsEmpty:  "이 세션에 저장된 체크포인트나 스태시가 없습니다.",

	DrawerThemeTitle:  "프리셋, 테마 및 언어 설정",
	LabelPresets:      "프리셋",
	LabelThemes:       "테마",
	LabelLanguage:     "언어",
	LabelIconsBar:     "아이콘/바",
	LanguageScopeNote: "보조 메뉴 및 대시보드에만 적용 (HUD 바는 영어 유지)",

	DashTitle:                  "ANTIGRAVITY HUD 커맨드 센터",
	DashTab1Full:               "1: 현재 세션 에이전트",
	DashTab1Short:              "[1:에이전트]",
	DashTab2Full:               "2: 문맥 & 할당량",
	DashTab2Short:              "[2:할당]",
	DashTab3Full:               "3: Git, 미디어 & 스태시",
	DashTab3Short:              "[3:미디어]",
	DashTab4Full:               "4: 전역 설정",
	DashTab4Short:              "[4:전역]",
	DashRefreshTip:             "실시간 상태 새로고침",
	DashQuitTip:                "대시보드 닫기 (q / Esc)",
	DashFooterHelp:             "[1-4/Tab] 탭 · [j/k/↑↓] 이동 · [Space/Enter] 선택 · [x] 삭제 · [u] 복원 · [p/t/g] 프리셋/테마/언어 · [q/Esc] 종료",
	DashTab3FooterHelp:         "[j/k/↑↓] 선택 · [Enter/z] 라이트박스 · [x/d] 삭제 · [X] 비우기 · [u] 복원 · [q/Esc] 종료",
	DashLightboxFooterHelp:     "[←/→/h/l] 이전/다음 · [x/d] 삭제 · [Esc/q/Enter/z] 뒤로",
	BannerRefreshed:            "실시간 텔레메트리를 새로고침했습니다",
	BannerSavedConfigFmt:       "설정을 %s에 저장했습니다",
	BannerResetConfig:          "HUD 설정을 기본값으로 초기화했습니다",
	BannerInspectingSessionFmt: "세션 %s 확인 중",
	BannerActionErrorFmt:       "작업 오류: %s",
	BannerLanguageChangedFmt:   "언어: %s",

	Tab1SessionsHeader:  "활성 및 최근 Antigravity 세션",
	Tab1Discovered:      "개 발견",
	Tab1CopyResumeTip:   "/resume 명령을 클립보드에 복사",
	Tab1SwarmHeader:     "스웜 명단",
	Tab1LocalAgents:     "로컬 세션 에이전트",
	Tab1GoalLabel:       "목표",
	Tab1NoSwarmWorkers:  "이 대화에 활성 /swarm 워커가 없습니다.",
	Tab1BoardFeedHeader: "최근 스웜 보드 피드",
	Tab1HeadLabel:       "최신",
	LabelCtx:            "문맥",
	LabelSteps:          "단계",
	StateWorking:        "작업중",
	StateWaiting:        "대기중",
	StateDone:           "완료",

	Tab2ContextHeader:     "컨텍스트 윈도우 할당 및 캐시 상태",
	Tab2CopyReportTip:     "컨텍스트 리포트 복사",
	Tab2Utilization:       "전체 사용률",
	Tab2FreshInput:        "신규 입력",
	Tab2CacheRead:         "캐시 읽기",
	Tab2CacheCreation:     "캐시 생성",
	Tab2ModelOutput:       "모델 출력",
	Tab2Velocity:          "생성 속도",
	Tab2CompactionHeader:  "자동 압축 예측 및 턴 속도",
	Tab2AutoCompactTarget: "자동 압축 임계치",
	Tab2AvgDelta:          "평균 증가량",
	Tab2TurnsRemainingFmt: "약 %d턴 남음",
	Tab2HeadroomOK:        "컨텍스트 여유 공간이 충분합니다",
	Tab2TurnSparkline:     "턴 추이 그래프",
	Tab2TopHogsHeader:     "토큰 상위 소모 단계",
	Tab2NoHogs:            "transcript.jsonl에 기록된 토큰 급증이 아직 없습니다.",
	Tab2QuotaHeader:       "플랜 및 모델 사용량 할당량",
	LabelStep:             "단계",
	UnitTokens:            "토큰",
	UnitTokShort:          "tok",
	UnitTokPerSec:         "tok/초",
	UnitTokPerTurn:        "tok/턴",

	Tab3GitHeader:                    "Git 변경 사항 및 작업공간",
	Tab3CheckpointsHeader:            "Git 섀도우 체크포인트",
	UnitSnapshots:                    "개 스냅샷",
	Tab3NoCheckpoints:                "아직 생성된 체크포인트가 없습니다.",
	CheckpointRestoreWorkspaceTipFmt: "작업공간을 턴 #%d로 복원",
	Tab3MediaHeader:                  "전송 전 이미지 갤러리",
	MediaGallery:                     "갤러리",
	MediaPasted:                      "붙여넣기",
	MediaStaged:                      "스테이지",
	MediaClipboard:                   "클립보드",
	MediaRecentScreenshot:            "최근 스크린샷",
	MediaSession:                     "세션",
	Tab3PreviewHeader:                "썸네일 미리보기",
	Tab3PreviewEmpty:                 "이미지를 선택하면 24비트 ANSI로 미리봅니다",
	Tab3MediaEmpty:                   "전송 전 이미지가 없습니다 (전송 전에 붙여넣거나 스테이징하면 여기서 미리보기 및 삭제 가능).",
	Tab3NoStaged:                     "(스테이징된 첨부 파일 없음)",
	MediaMetaDimensions:              "해상도",
	MediaMetaSize:                    "크기",
	MediaMetaTokens:                  "토큰",
	MediaMetaSource:                  "출처",
	MediaMetaFile:                    "파일",
	LightboxTitle:                    "이미지 라이트박스",
	LightboxBackToGallery:            "갤러리로 돌아가기",
	LightboxZoomHint:                 "Enter/z로 전체 화면 확대",
	LightboxDecodeError:              "이미지 미리보기를 렌더링할 수 없습니다",
	ViewerTitle:                      "고해상도 이미지 미리보기",
	ViewerModeHD:                     "HD 픽셀",
	ViewerModeBlock:                  "하프블록",
	ViewerBtnZoomIn:                  "확대 +",
	ViewerBtnZoomOut:                 "축소 -",
	ViewerBtnFit:                     "화면 맞춤",
	ViewerBtnPin:                     "고정",
	ViewerBtnPinned:                  "고정됨",
	ViewerFooterHelp:                 "[←/→/h/l] 이전/다음 · [+/-] 확대/축소 · [0] 맞춤 · [m] 모드 · [p] 고정 · [x] 삭제 · [q/Esc] 닫기",
	ViewerPanHelp:                    "[WASD/↑↓←→] 이동 · [+/-] 확대/축소 · [0] 맞춤 · [m] 모드 · [q/Esc] 닫기",
	Tab3StashHeader:                  "프롬프트 스태시",
	StashLabel:                       "스태시",
	Tab3NoStashes:                    "저장된 스태시가 없습니다.",
	StashPopTip:                      "스태시 꺼내기",
	StashDeleteTip:                   "스태시 삭제",

	Tab4GlobalAgentsHeader:       "전역 세션 및 실행 중인 에이전트",
	Tab4NoGlobalSessions:         "발견된 전역 세션이나 실행 중인 에이전트가 없습니다.",
	Tab4LivePreviewHeader:        "HUD 실시간 미리보기",
	Tab4SavesAtomicallyFmt:       "%s에 원자적으로 저장",
	Tab4TogglesHeader:            "위젯 및 텔레메트리 토글",
	ToggleShowModel:              "모델 및 제공자 배지",
	ToggleShowEffort:             "추론 강도 수준",
	ToggleShowProject:            "작업공간 프로젝트 경로",
	ToggleGitEnabled:             "Git 브랜치 및 상태",
	ToggleGitFileStats:           "Git 라인 변경량 (+추가/-삭제)",
	ToggleShowContextBar:         "컨텍스트 윈도우 진행 바",
	ToggleShowTokenBreakdown:     "입력 / 캐시 / 출력 세부 내역",
	ToggleShowCompactionForecast: "자동 압축 턴 예측기",
	ToggleShowQuota:              "계정 할당량 미터",
	ToggleShowResetTimer:         "할당량 리셋 카운트다운",
	ToggleShowCost:               "세션 USD 비용",
	ToggleShowSpeed:              "Token/초 생성 속도",
	ToggleShowSparkline:          "점자 속도 스파크라인",
	ToggleShowTools:              "활성 도구 실행 표시",
	ToggleShowSwarm:              "스웜 및 서브에이전트 표시",
	ToggleShowTodos:              "단계 체크리스트 표시",
	ToggleShowMedia:              "미디어 이미지 [×] 트레이",
	ToggleShowClipboard:          "OS 클립보드 이미지 감지",
	ToggleShowCheckpoints:        "Git 섀도우 체크포인트 (/undo)",
	ToggleShowStash:              "임시 프롬프트 스태시 (/stash)",
	ToggleShowPorts:              "로컬 리스닝 포트",
	ToggleShowPresetPill:         "대화형 [◈ 프리셋 ▾] 버튼",
	ToggleOSC8Links:              "OSC 8 IDE 및 저장소 링크",
	ToggleOSC8Actions:            "터미널 내 agy-hud:// 액션",
}

var catalogRU = Catalog{
	Code:       "ru",
	NativeName: "Русский",
	ShortLabel: "Рус",

	BtnClose:           "Закрыть",
	BtnCopy:            "Копир.",
	BtnCopyBranch:      "Копир. ветку",
	BtnCopyResume:      "Копир. /resume",
	BtnCopyDiagnostics: "Копир. отчёт",
	BtnClear:           "Очист.",
	BtnClearAll:        "Очистить всё",
	BtnClearStaged:     "Очист. буфер",
	BtnClearPasted:     "Очист. фото",
	BtnPreview:         "Просмотр",
	BtnCompress:        "Сжать",
	BtnOptimizeClip:    "Сжать ≤1280px",
	BtnZoom:            "Увелич.",
	BtnDelete:          "Удалить",
	BtnRemove:          "Убрать",
	BtnUndo:            "Откат",
	BtnPop:             "Извлечь",
	BtnOpen:            "Открыть",
	BtnOpenInIDE:       "Открыть в IDE",
	BtnInspect:         "Обзор",
	BtnStage:           "Добавить",
	BtnDashboard:       "Панель",
	BtnStudio:          "Студия",
	BtnRefresh:         "Обновить",
	BtnQuit:            "Выход",
	BtnSave:            "Сохранить",
	BtnReset:           "Сброс",
	BtnPrev:            "Пред.",
	BtnNext:            "След.",
	BtnBack:            "Назад",

	DrawerTabQuota:        "Квота",
	DrawerTabContext:      "Конт.",
	DrawerTabGit:          "Git",
	DrawerTabMedia:        "Медиа",
	DrawerTabAgents:       "Агент",
	DrawerTabTools:        "Инстр.",
	DrawerTabCheckpoints:  "Откат",
	DrawerTabTheme:        "Тема",
	DrawerCloseTip:        "Закрыть панель",
	DrawerSwitchTipFmt:    "Открыть инспектор: %s",
	DrawerOpenFullDashTip: "Открыть полную панель",
	DrawerOpenStudioTip:   "Открыть студию тем",

	DrawerQuotaTitle:   "Расход и квота моделей",
	DrawerQuotaCopyTip: "Скопировать сводку квот",
	QuotaEmpty:         "Телеметрия квот моделей в этой сессии ещё не получена.",
	QuotaActiveBadge:   "АКТИВНА",
	QuotaWeekLimit:     "Нед. лимит",
	QuotaFiveHourLimit: "Лимит 5ч",
	QuotaAvailable:     "Квота доступна",
	QuotaPaceSafe:      "норма",
	QuotaPaceFast:      "быстро",
	QuotaCredits:       "Кредиты",
	QuotaBankedResets:  "Запас сбросов",
	QuotaClaimableFmt:  "(доступно %d)",

	DrawerContextTitle:       "Контекст",
	DrawerContextCopyTip:     "Скопировать сводку контекста",
	ContextAllocation:        "Заполнение",
	ContextIn:                "Вход",
	ContextCache:             "Кэш",
	ContextOut:               "Выход",
	ContextTurnsToCompactFmt: "~%d шагов до /compact",
	ContextTopHeavy:          "Тяжёлые",

	DrawerMediaTitle:           "Изображения к отправке",
	DrawerMediaClearPastedTip:  "Удалить все вставленные изображения",
	DrawerMediaClearStagedTip:  "Очистить подготовленные вложения",
	DrawerMediaClipPreviewTip:  "Просмотр буфера обмена",
	DrawerMediaClipCompressTip: "Сжать ≤1280px",
	DrawerMediaClipClearTip:    "Очистить изображение из буфера",
	DrawerMediaZoomTip:         "Открыть во весь экран (лайтбокс)",
	DrawerMediaPreviewHintFmt:  "%s выбрать · %s удалить",
	DrawerMediaEmpty:           "Нет изображений к отправке (вставьте или добавьте до отправки для просмотра и удаления).",

	DrawerGitTitle:         "Git",
	DrawerGitCopyBranchTip: "Скопировать имя ветки",
	GitWorkingTreeDirty:    "В рабочем дереве есть незафиксированные изменения.",
	GitWorkingTreeClean:    "Рабочее дерево чистое.",
	GitNoBranch:            "нет ветки",
	UnitFiles:              "файлов",

	DrawerAgentsTitle: "Субагенты и рой",
	DrawerAgentsEmpty: "Нет активных субагентов или воркеров роя.",

	DrawerToolsTitle: "Инструменты и чек-лист",
	ToolsCompleted:   "Выполнено",
	DrawerToolsEmpty: "Вызовы инструментов и шаги ещё не записаны.",

	DrawerCheckpointsTitle:  "Теневые точки отката (/undo) и стеш",
	CheckpointTurn:          "Шаг",
	CheckpointRestoreTipFmt: "Откатить к шагу #%d",
	DrawerCheckpointsEmpty:  "В этой сессии ещё нет точек отката или стеша.",

	DrawerThemeTitle:  "Пресеты, темы и язык",
	LabelPresets:      "Пресеты",
	LabelThemes:       "Темы",
	LabelLanguage:     "Язык",
	LabelIconsBar:     "Иконки/Бар",
	LanguageScopeNote: "Только для меню и панели (основная строка HUD остаётся на английском)",

	DashTitle:                  "ЦЕНТР УПРАВЛЕНИЯ ANTIGRAVITY HUD",
	DashTab1Full:               "1: Агенты сессии",
	DashTab1Short:              "[1:Агенты]",
	DashTab2Full:               "2: Контекст и квота",
	DashTab2Short:              "[2:Квота]",
	DashTab3Full:               "3: Git, медиа и стеш",
	DashTab3Short:              "[3:Медиа]",
	DashTab4Full:               "4: Общие настройки",
	DashTab4Short:              "[4:Общие]",
	DashRefreshTip:             "Обновить данные",
	DashQuitTip:                "Закрыть панель (q / Esc)",
	DashFooterHelp:             "[1-4/Tab] Вкладки · [j/k/↑↓] Навигация · [Space/Enter] Выбор · [x] Удалить · [u] Откат · [p/t/g] Пресет/Тема/Язык · [q/Esc] Выход",
	DashTab3FooterHelp:         "[j/k/↑↓] Выбор · [Enter/z] Лайтбокс · [x/d] Удалить · [X] Очистить · [u] Откат · [q/Esc] Выход",
	DashLightboxFooterHelp:     "[←/→/h/l] Пред/След · [x/d] Удалить · [Esc/q/Enter/z] Назад",
	BannerRefreshed:            "Телеметрия обновлена",
	BannerSavedConfigFmt:       "Конфигурация сохранена в %s",
	BannerResetConfig:          "Настройки HUD сброшены по умолчанию",
	BannerInspectingSessionFmt: "Просмотр сессии %s",
	BannerActionErrorFmt:       "Ошибка действия: %s",
	BannerLanguageChangedFmt:   "Язык: %s",

	Tab1SessionsHeader:  "Активные и недавние сессии Antigravity",
	Tab1Discovered:      "найдено",
	Tab1CopyResumeTip:   "Скопировать команду /resume",
	Tab1SwarmHeader:     "Состав роя",
	Tab1LocalAgents:     "Локальные агенты",
	Tab1GoalLabel:       "Цель",
	Tab1NoSwarmWorkers:  "В этом диалоге нет активных воркеров /swarm.",
	Tab1BoardFeedHeader: "Лента доски роя",
	Tab1HeadLabel:       "посл.",
	LabelCtx:            "Конт.",
	LabelSteps:          "Шаги",
	StateWorking:        "в работе",
	StateWaiting:        "ожидает",
	StateDone:           "готово",

	Tab2ContextHeader:     "Окно контекста и состояние кэша",
	Tab2CopyReportTip:     "Скопировать отчёт контекста",
	Tab2Utilization:       "Загрузка",
	Tab2FreshInput:        "Новый ввод",
	Tab2CacheRead:         "Чтение кэша",
	Tab2CacheCreation:     "Запись кэша",
	Tab2ModelOutput:       "Вывод модели",
	Tab2Velocity:          "Скорость",
	Tab2CompactionHeader:  "Прогноз сжатия и темп ходов",
	Tab2AutoCompactTarget: "Порог автосжатия",
	Tab2AvgDelta:          "Сред. прирост",
	Tab2TurnsRemainingFmt: "осталось ~%d ходов",
	Tab2HeadroomOK:        "Достаточный запас окна контекста",
	Tab2TurnSparkline:     "График ходов",
	Tab2TopHogsHeader:     "Самые затратные шаги",
	Tab2NoHogs:            "В transcript.jsonl пока нет крупных пиков токенов.",
	Tab2QuotaHeader:       "Тариф и квота моделей",
	LabelStep:             "шаг",
	UnitTokens:            "токенов",
	UnitTokShort:          "ток",
	UnitTokPerSec:         "ток/с",
	UnitTokPerTurn:        "ток/ход",

	Tab3GitHeader:                    "Изменения Git и рабочая область",
	Tab3CheckpointsHeader:            "Теневые точки отката Git",
	UnitSnapshots:                    "снимков",
	Tab3NoCheckpoints:                "Точки отката ещё не созданы.",
	CheckpointRestoreWorkspaceTipFmt: "Откатить рабочую область к шагу #%d",
	Tab3MediaHeader:                  "Галерея изображений к отправке",
	MediaGallery:                     "Галерея",
	MediaPasted:                      "Вставлено",
	MediaStaged:                      "В буфере",
	MediaClipboard:                   "Буфер обмена",
	MediaRecentScreenshot:            "Последний скриншот",
	MediaSession:                     "Сессия",
	Tab3PreviewHeader:                "Миниатюра",
	Tab3PreviewEmpty:                 "Выберите изображение для просмотра в 24-bit ANSI",
	Tab3MediaEmpty:                   "Нет изображений к отправке (вставьте или добавьте до отправки для просмотра и удаления).",
	Tab3NoStaged:                     "(Нет подготовленных вложений)",
	MediaMetaDimensions:              "Разрешение",
	MediaMetaSize:                    "Размер",
	MediaMetaTokens:                  "Токены",
	MediaMetaSource:                  "Источник",
	MediaMetaFile:                    "Файл",
	LightboxTitle:                    "Просмотр изображения",
	LightboxBackToGallery:            "К галерее",
	LightboxZoomHint:                 "Enter/z — открыть во весь экран",
	LightboxDecodeError:              "Не удалось отрисовать превью",
	ViewerTitle:                      "Просмотр изображения HD",
	ViewerModeHD:                     "HD пиксели",
	ViewerModeBlock:                  "Полублоки",
	ViewerBtnZoomIn:                  "Зум +",
	ViewerBtnZoomOut:                 "Зум -",
	ViewerBtnFit:                     "По экрану",
	ViewerBtnPin:                     "Закрепить",
	ViewerBtnPinned:                  "Закреплено",
	ViewerFooterHelp:                 "[←/→/h/l] Пред/След · [+/-] Зум · [0] По экрану · [m] Режим · [p] Закрепить · [x] Удалить · [q/Esc] Закрыть",
	ViewerPanHelp:                    "[WASD/↑↓←→] Сдвиг · [+/-] Зум · [0] По экрану · [m] Режим · [q/Esc] Закрыть",
	Tab3StashHeader:                  "Отложенные черновики (стеш)",
	StashLabel:                       "Стеш",
	Tab3NoStashes:                    "Нет сохранённых черновиков.",
	StashPopTip:                      "Извлечь черновик",
	StashDeleteTip:                   "Удалить черновик",

	Tab4GlobalAgentsHeader:       "Глобальные сессии и агенты",
	Tab4NoGlobalSessions:         "Глобальные сессии и активные агенты не обнаружены.",
	Tab4LivePreviewHeader:        "Предпросмотр HUD",
	Tab4SavesAtomicallyFmt:       "атомарно сохраняется в %s",
	Tab4TogglesHeader:            "Переключатели виджетов и телеметрии",
	ToggleShowModel:              "Бейдж модели и провайдера",
	ToggleShowEffort:             "Уровень рассуждения",
	ToggleShowProject:            "Путь к проекту",
	ToggleGitEnabled:             "Ветка и статус Git",
	ToggleGitFileStats:           "Статистика строк Git (+/-)",
	ToggleShowContextBar:         "Индикатор окна контекста",
	ToggleShowTokenBreakdown:     "Разбивка Вход / Кэш / Выход",
	ToggleShowCompactionForecast: "Прогноз автосжатия",
	ToggleShowQuota:              "Индикатор квоты аккаунта",
	ToggleShowResetTimer:         "Таймер сброса квоты",
	ToggleShowCost:               "Стоимость сессии (USD)",
	ToggleShowSpeed:              "Скорость генерации (ток/с)",
	ToggleShowSparkline:          "График скорости Брайля",
	ToggleShowTools:              "Активный инструмент",
	ToggleShowSwarm:              "Рой и субагенты",
	ToggleShowTodos:              "Чек-лист шагов",
	ToggleShowMedia:              "Лоток медиа [×]",
	ToggleShowClipboard:          "Изображения в буфере обмена",
	ToggleShowCheckpoints:        "Точки отката Git (/undo)",
	ToggleShowStash:              "Отложенные черновики (/stash)",
	ToggleShowPorts:              "Локальные порты",
	ToggleShowPresetPill:         "Кнопка пресета [◈ Preset ▾]",
	ToggleOSC8Links:              "Ссылки OSC 8 для IDE и репо",
	ToggleOSC8Actions:            "Действия agy-hud:// OSC 8",
}

var catalogFR = Catalog{
	Code:       "fr",
	NativeName: "Français",
	ShortLabel: "FR",

	BtnClose:           "Fermer",
	BtnCopy:            "Copier",
	BtnCopyBranch:      "Copier branche",
	BtnCopyResume:      "Copier /resume",
	BtnCopyDiagnostics: "Copier diag.",
	BtnClear:           "Vider",
	BtnClearAll:        "Tout vider",
	BtnClearStaged:     "Vider prêt",
	BtnClearPasted:     "Vider collés",
	BtnPreview:         "Aperçu",
	BtnCompress:        "Compresser",
	BtnOptimizeClip:    "Optimiser ≤1280px",
	BtnZoom:            "Zoom",
	BtnDelete:          "Suppr.",
	BtnRemove:          "Retirer",
	BtnUndo:            "Annuler",
	BtnPop:             "Restaurer",
	BtnOpen:            "Ouvrir",
	BtnOpenInIDE:       "Ouvrir dans IDE",
	BtnInspect:         "Inspecter",
	BtnStage:           "Préparer",
	BtnDashboard:       "Tableau",
	BtnStudio:          "Studio",
	BtnRefresh:         "Actualiser",
	BtnQuit:            "Quitter",
	BtnSave:            "Enreg.",
	BtnReset:           "Réinit.",
	BtnPrev:            "Préc.",
	BtnNext:            "Suiv.",
	BtnBack:            "Retour",

	DrawerTabQuota:        "Quota",
	DrawerTabContext:      "Ctx",
	DrawerTabGit:          "Git",
	DrawerTabMedia:        "Média",
	DrawerTabAgents:       "Agents",
	DrawerTabTools:        "Outils",
	DrawerTabCheckpoints:  "Annul.",
	DrawerTabTheme:        "Thème",
	DrawerCloseTip:        "Fermer le tiroir",
	DrawerSwitchTipFmt:    "Afficher l'inspecteur %s",
	DrawerOpenFullDashTip: "Ouvrir le tableau complet",
	DrawerOpenStudioTip:   "Ouvrir le studio de thèmes",

	DrawerQuotaTitle:   "Utilisation & quotas modèles",
	DrawerQuotaCopyTip: "Copier le résumé des quotas",
	QuotaEmpty:         "Aucune télémétrie de quota reçue pour cette session.",
	QuotaActiveBadge:   "ACTIF",
	QuotaWeekLimit:     "Limite hebdo",
	QuotaFiveHourLimit: "Limite 5h",
	QuotaAvailable:     "Quota disponible",
	QuotaPaceSafe:      "sûr",
	QuotaPaceFast:      "rapide",
	QuotaCredits:       "Crédits",
	QuotaBankedResets:  "Réinit. en réserve",
	QuotaClaimableFmt:  "(%d disponibles)",

	DrawerContextTitle:       "Contexte",
	DrawerContextCopyTip:     "Copier le résumé du contexte",
	ContextAllocation:        "Allocation",
	ContextIn:                "Entrée",
	ContextCache:             "Cache",
	ContextOut:               "Sortie",
	ContextTurnsToCompactFmt: "~%d tours avant /compact",
	ContextTopHeavy:          "Plus lourds",

	DrawerMediaTitle:           "Images avant envoi",
	DrawerMediaClearPastedTip:  "Effacer toutes les images collées",
	DrawerMediaClearStagedTip:  "Effacer les médias préparés",
	DrawerMediaClipPreviewTip:  "Aperçu du presse-papiers",
	DrawerMediaClipCompressTip: "Compresser ≤1280px",
	DrawerMediaClipClearTip:    "Vider l'image du presse-papiers",
	DrawerMediaZoomTip:         "Ouvrir l'image en plein écran",
	DrawerMediaPreviewHintFmt:  "Cliquer %s changer · %s supprimer",
	DrawerMediaEmpty:           "Aucune image en attente d'envoi (collez ou préparez avant d'envoyer pour prévisualiser/supprimer).",

	DrawerGitTitle:         "Git",
	DrawerGitCopyBranchTip: "Copier le nom de la branche",
	GitWorkingTreeDirty:    "L'espace de travail contient des modifications non validées.",
	GitWorkingTreeClean:    "Espace de travail propre.",
	GitNoBranch:            "sans-branche",
	UnitFiles:              "fichiers",

	DrawerAgentsTitle: "Sous-agents & essaim",
	DrawerAgentsEmpty: "Aucun sous-agent ni membre d'essaim actif.",

	DrawerToolsTitle: "Outils & liste d'étapes",
	ToolsCompleted:   "Terminés",
	DrawerToolsEmpty: "Aucun appel d'outil ni étape enregistré.",

	DrawerCheckpointsTitle:  "Points de contrôle Git (/undo) & remises",
	CheckpointTurn:          "Tour",
	CheckpointRestoreTipFmt: "Restaurer le tour #%d",
	DrawerCheckpointsEmpty:  "Aucun point de contrôle ni remise dans cette session.",

	DrawerThemeTitle:  "Préréglages, thèmes & langue",
	LabelPresets:      "Prérégl.",
	LabelThemes:       "Thèmes",
	LabelLanguage:     "Langue",
	LabelIconsBar:     "Icônes/Bar",
	LanguageScopeNote: "Menus secondaires et tableau uniquement (barre HUD inchangée)",

	DashTitle:                  "CENTRE DE COMMANDE ANTIGRAVITY HUD",
	DashTab1Full:               "1: Agents actuels",
	DashTab1Short:              "[1:Agents]",
	DashTab2Full:               "2: Contexte & quotas",
	DashTab2Short:              "[2:Quotas]",
	DashTab3Full:               "3: Git, médias & stash",
	DashTab3Short:              "[3:Médias]",
	DashTab4Full:               "4: Paramètres globaux",
	DashTab4Short:              "[4:Global]",
	DashRefreshTip:             "Actualiser l'état en direct",
	DashQuitTip:                "Fermer le tableau (q / Esc)",
	DashFooterHelp:             "[1-4/Tab] Onglets · [j/k/↑↓] Déplacer · [Space/Enter] Choisir · [x] Suppr. · [u] Annuler · [p/t/g] Prérégl./Thème/Langue · [q/Esc] Quitter",
	DashTab3FooterHelp:         "[j/k/↑↓] Choisir · [Enter/z] Visionneuse · [x/d] Suppr. · [X] Vider · [u] Annuler · [q/Esc] Quitter",
	DashLightboxFooterHelp:     "[←/→/h/l] Préc./Suiv. · [x/d] Suppr. · [Esc/q/Enter/z] Retour",
	BannerRefreshed:            "Télémétrie actualisée",
	BannerSavedConfigFmt:       "Configuration enregistrée dans %s",
	BannerResetConfig:          "Configuration HUD réinitialisée",
	BannerInspectingSessionFmt: "Inspection de la session %s",
	BannerActionErrorFmt:       "Erreur d'action : %s",
	BannerLanguageChangedFmt:   "Langue : %s",

	Tab1SessionsHeader:  "Sessions Antigravity actives et récentes",
	Tab1Discovered:      "détectées",
	Tab1CopyResumeTip:   "Copier la commande /resume",
	Tab1SwarmHeader:     "Membres de l'essaim",
	Tab1LocalAgents:     "Agents locaux",
	Tab1GoalLabel:       "Objectif",
	Tab1NoSwarmWorkers:  "Aucun membre /swarm actif dans cette conversation.",
	Tab1BoardFeedHeader: "Fil récent du tableau d'essaim",
	Tab1HeadLabel:       "dernier",
	LabelCtx:            "Ctx",
	LabelSteps:          "Étapes",
	StateWorking:        "en cours",
	StateWaiting:        "en attente",
	StateDone:           "terminé",

	Tab2ContextHeader:     "Allocation du contexte & état du cache",
	Tab2CopyReportTip:     "Copier le rapport de contexte",
	Tab2Utilization:       "Utilisation",
	Tab2FreshInput:        "Entrée brute",
	Tab2CacheRead:         "Lecture cache",
	Tab2CacheCreation:     "Création cache",
	Tab2ModelOutput:       "Sortie modèle",
	Tab2Velocity:          "Débit",
	Tab2CompactionHeader:  "Prévision de compactage & cadence",
	Tab2AutoCompactTarget: "Seuil auto-compactage",
	Tab2AvgDelta:          "Delta moyen",
	Tab2TurnsRemainingFmt: "~%d tours restants",
	Tab2HeadroomOK:        "Marge de contexte largement suffisante",
	Tab2TurnSparkline:     "Courbe par tour",
	Tab2TopHogsHeader:     "Étapes les plus coûteuses en jetons",
	Tab2NoHogs:            "Aucun pic important de jetons dans transcript.jsonl.",
	Tab2QuotaHeader:       "Forfait & quotas d'utilisation",
	LabelStep:             "étape",
	UnitTokens:            "jetons",
	UnitTokShort:          "tok",
	UnitTokPerSec:         "tok/s",
	UnitTokPerTurn:        "tok/tour",

	Tab3GitHeader:                    "Diff Git & espace de travail",
	Tab3CheckpointsHeader:            "Points de contrôle Git",
	UnitSnapshots:                    "instantanés",
	Tab3NoCheckpoints:                "Aucun point de contrôle créé pour l'instant.",
	CheckpointRestoreWorkspaceTipFmt: "Restaurer l'espace de travail au tour #%d",
	Tab3MediaHeader:                  "Galerie d'images avant envoi",
	MediaGallery:                     "Galerie",
	MediaPasted:                      "Collées",
	MediaStaged:                      "Préparées",
	MediaClipboard:                   "Presse-papiers",
	MediaRecentScreenshot:            "Capture récente",
	MediaSession:                     "Session",
	Tab3PreviewHeader:                "Aperçu miniature",
	Tab3PreviewEmpty:                 "Sélectionnez une image pour l'aperçu ANSI 24 bits",
	Tab3MediaEmpty:                   "Aucune image en attente d'envoi (collez ou préparez avant d'envoyer pour prévisualiser/supprimer).",
	Tab3NoStaged:                     "(Aucune pièce jointe préparée)",
	MediaMetaDimensions:              "Dimensions",
	MediaMetaSize:                    "Taille",
	MediaMetaTokens:                  "Jetons",
	MediaMetaSource:                  "Source",
	MediaMetaFile:                    "Fichier",
	LightboxTitle:                    "Visionneuse plein écran",
	LightboxBackToGallery:            "Retour galerie",
	LightboxZoomHint:                 "Entrée/z pour zoom plein écran",
	LightboxDecodeError:              "Impossible d'afficher l'aperçu",
	ViewerTitle:                      "Aperçu d'image HD",
	ViewerModeHD:                     "Pixels HD",
	ViewerModeBlock:                  "Demi-blocs",
	ViewerBtnZoomIn:                  "Zoom +",
	ViewerBtnZoomOut:                 "Zoom -",
	ViewerBtnFit:                     "Ajuster",
	ViewerBtnPin:                     "Épingler",
	ViewerBtnPinned:                  "Épinglé",
	ViewerFooterHelp:                 "[←/→/h/l] Préc./Suiv. · [+/-] Zoom · [0] Ajuster · [m] Mode · [p] Épingler · [x] Suppr. · [q/Esc] Fermer",
	ViewerPanHelp:                    "[WASD/↑↓←→] Déplacer · [+/-] Zoom · [0] Ajuster · [m] Mode · [q/Esc] Fermer",
	Tab3StashHeader:                  "Brouillons en réserve (stash)",
	StashLabel:                       "Stash",
	Tab3NoStashes:                    "Aucun brouillon en réserve.",
	StashPopTip:                      "Restaurer le stash",
	StashDeleteTip:                   "Supprimer le stash",

	Tab4GlobalAgentsHeader:       "Sessions globales et agents actifs",
	Tab4NoGlobalSessions:         "Aucune session globale ni agent actif détecté.",
	Tab4LivePreviewHeader:        "Aperçu HUD en direct",
	Tab4SavesAtomicallyFmt:       "sauvegarde atomique dans %s",
	Tab4TogglesHeader:            "Options des widgets et de télémétrie",
	ToggleShowModel:              "Badge modèle & fournisseur",
	ToggleShowEffort:             "Niveau d'effort de raisonnement",
	ToggleShowProject:            "Chemin du projet",
	ToggleGitEnabled:             "Branche & statut Git",
	ToggleGitFileStats:           "Diff lignes Git (+Ajout/-Suppr)",
	ToggleShowContextBar:         "Jauge de fenêtre de contexte",
	ToggleShowTokenBreakdown:     "Détail Entrée / Cache / Sortie",
	ToggleShowCompactionForecast: "Prévision d'auto-compactage",
	ToggleShowQuota:              "Jauge de quota du compte",
	ToggleShowResetTimer:         "Compte à rebours de réinit.",
	ToggleShowCost:               "Coût de session (USD)",
	ToggleShowSpeed:              "Débit en jetons/s",
	ToggleShowSparkline:          "Courbe Braille de vitesse",
	ToggleShowTools:              "Pastille d'outil actif",
	ToggleShowSwarm:              "Pastille essaim & sous-agents",
	ToggleShowTodos:              "Pastille liste d'étapes",
	ToggleShowMedia:              "Plateau médias [×]",
	ToggleShowClipboard:          "Détecteur image presse-papiers",
	ToggleShowCheckpoints:        "Points de contrôle Git (/undo)",
	ToggleShowStash:              "Brouillons en réserve (/stash)",
	ToggleShowPorts:              "Ports locaux à l'écoute",
	ToggleShowPresetPill:         "Bouton [◈ Préréglage ▾]",
	ToggleOSC8Links:              "Liens IDE & dépôt OSC 8",
	ToggleOSC8Actions:            "Actions agy-hud:// OSC 8",
}

var catalogDE = Catalog{
	Code:       "de",
	NativeName: "Deutsch",
	ShortLabel: "DE",

	BtnClose:           "Schließen",
	BtnCopy:            "Kopieren",
	BtnCopyBranch:      "Branch kop.",
	BtnCopyResume:      "/resume kop.",
	BtnCopyDiagnostics: "Diagnose kop.",
	BtnClear:           "Leeren",
	BtnClearAll:        "Alle löschen",
	BtnClearStaged:     "Staged leeren",
	BtnClearPasted:     "Eingef. leeren",
	BtnPreview:         "Vorschau",
	BtnCompress:        "Komprim.",
	BtnOptimizeClip:    "Optim. ≤1280px",
	BtnZoom:            "Zoom",
	BtnDelete:          "Löschen",
	BtnRemove:          "Entfernen",
	BtnUndo:            "Zurück",
	BtnPop:             "Holen",
	BtnOpen:            "Öffnen",
	BtnOpenInIDE:       "In IDE öffnen",
	BtnInspect:         "Prüfen",
	BtnStage:           "Vormerken",
	BtnDashboard:       "Dashboard",
	BtnStudio:          "Studio",
	BtnRefresh:         "Aktualis.",
	BtnQuit:            "Beenden",
	BtnSave:            "Speichern",
	BtnReset:           "Zurücksetz.",
	BtnPrev:            "Zurück",
	BtnNext:            "Weiter",
	BtnBack:            "Zurück",

	DrawerTabQuota:        "Quote",
	DrawerTabContext:      "Ktx",
	DrawerTabGit:          "Git",
	DrawerTabMedia:        "Bild",
	DrawerTabAgents:       "Agent.",
	DrawerTabTools:        "Werkz.",
	DrawerTabCheckpoints:  "Zurück",
	DrawerTabTheme:        "Thema",
	DrawerCloseTip:        "Panel schließen",
	DrawerSwitchTipFmt:    "Zum %s-Inspektor wechseln",
	DrawerOpenFullDashTip: "Vollständiges Dashboard öffnen",
	DrawerOpenStudioTip:   "Design-Studio öffnen",

	DrawerQuotaTitle:   "Nutzung & Modellkontingent",
	DrawerQuotaCopyTip: "Kontingentübersicht kopieren",
	QuotaEmpty:         "In dieser Sitzung wurden noch keine Kontingentdaten gemeldet.",
	QuotaActiveBadge:   "AKTIV",
	QuotaWeekLimit:     "Wochenlimit",
	QuotaFiveHourLimit: "5h-Limit",
	QuotaAvailable:     "Kontingent frei",
	QuotaPaceSafe:      "ruhig",
	QuotaPaceFast:      "schnell",
	QuotaCredits:       "Guthaben",
	QuotaBankedResets:  "Resets im Depot",
	QuotaClaimableFmt:  "(%d abrufbar)",

	DrawerContextTitle:       "Kontext",
	DrawerContextCopyTip:     "Kontextübersicht kopieren",
	ContextAllocation:        "Belegung",
	ContextIn:                "Ein",
	ContextCache:             "Cache",
	ContextOut:               "Aus",
	ContextTurnsToCompactFmt: "~%d Züge bis /compact",
	ContextTopHeavy:          "Top-Verbr.",

	DrawerMediaTitle:           "Bilder vor Versand",
	DrawerMediaClearPastedTip:  "Alle eingefügten Sitzungsbilder löschen",
	DrawerMediaClearStagedTip:  "Vorgemerkte Medien leeren",
	DrawerMediaClipPreviewTip:  "Zwischenablage anzeigen",
	DrawerMediaClipCompressTip: "Auf ≤1280px komprimieren",
	DrawerMediaClipClearTip:    "Bild aus Zwischenablage löschen",
	DrawerMediaZoomTip:         "Bild im Vollbild-Leuchtkasten öffnen",
	DrawerMediaPreviewHintFmt:  "%s wechseln · %s löschen",
	DrawerMediaEmpty:           "Keine Bilder vor dem Versand (vor dem Senden einfügen oder vormerken für Vorschau/Löschen).",

	DrawerGitTitle:         "Git",
	DrawerGitCopyBranchTip: "Branch-Namen kopieren",
	GitWorkingTreeDirty:    "Arbeitsverzeichnis enthält ungespeicherte Änderungen.",
	GitWorkingTreeClean:    "Arbeitsverzeichnis ist sauber.",
	GitNoBranch:            "kein-Branch",
	UnitFiles:              "Dateien",

	DrawerAgentsTitle: "Subagenten & Schwarm-Übersicht",
	DrawerAgentsEmpty: "Keine aktiven Subagenten oder Schwarm-Worker.",

	DrawerToolsTitle: "Werkzeugausführung & Checkliste",
	ToolsCompleted:   "Erledigt",
	DrawerToolsEmpty: "Noch keine Werkzeugaufrufe oder Schritte erfasst.",

	DrawerCheckpointsTitle:  "Git-Prüfpunkte (/undo) & Stashes",
	CheckpointTurn:          "Zug",
	CheckpointRestoreTipFmt: "Zug #%d wiederherstellen",
	DrawerCheckpointsEmpty:  "In dieser Sitzung wurden noch keine Prüfpunkte oder Stashes erstellt.",

	DrawerThemeTitle:  "Vorlagen, Themen & Sprache",
	LabelPresets:      "Vorlagen",
	LabelThemes:       "Themen",
	LabelLanguage:     "Sprache",
	LabelIconsBar:     "Icons/Bar",
	LanguageScopeNote: "Nur für Menüs & Dashboard (HUD-Leiste bleibt Englisch)",

	DashTitle:                  "ANTIGRAVITY HUD STEUERZENTRALE",
	DashTab1Full:               "1: Aktuelle Agenten",
	DashTab1Short:              "[1:Agenten]",
	DashTab2Full:               "2: Kontext & Kontingent",
	DashTab2Short:              "[2:Quote]",
	DashTab3Full:               "3: Git, Medien & Stash",
	DashTab3Short:              "[3:Medien]",
	DashTab4Full:               "4: Globale Einstellungen",
	DashTab4Short:              "[4:Global]",
	DashRefreshTip:             "Live-Status aktualisieren",
	DashQuitTip:                "Dashboard schließen (q / Esc)",
	DashFooterHelp:             "[1-4/Tab] Tabs · [j/k/↑↓] Bewegen · [Space/Enter] Wählen · [x] Löschen · [u] Zurück · [p/t/g] Preset/Thema/Sprache · [q/Esc] Ende",
	DashTab3FooterHelp:         "[j/k/↑↓] Wählen · [Enter/z] Leuchtkasten · [x/d] Löschen · [X] Leeren · [u] Zurück · [q/Esc] Ende",
	DashLightboxFooterHelp:     "[←/→/h/l] Zurück/Weiter · [x/d] Löschen · [Esc/q/Enter/z] Galerie",
	BannerRefreshed:            "Live-Telemetrie aktualisiert",
	BannerSavedConfigFmt:       "Konfiguration in %s gespeichert",
	BannerResetConfig:          "HUD-Konfiguration auf Standard zurückgesetzt",
	BannerInspectingSessionFmt: "Prüfe Sitzung %s",
	BannerActionErrorFmt:       "Aktionsfehler: %s",
	BannerLanguageChangedFmt:   "Sprache: %s",

	Tab1SessionsHeader:  "Aktive & letzte Antigravity-Sitzungen",
	Tab1Discovered:      "gefunden",
	Tab1CopyResumeTip:   "/resume-Befehl in Zwischenablage kopieren",
	Tab1SwarmHeader:     "Schwarm-Besetzung",
	Tab1LocalAgents:     "Lokale Sitzungsagenten",
	Tab1GoalLabel:       "Ziel",
	Tab1NoSwarmWorkers:  "Keine aktiven /swarm-Worker in diesem Gespräch.",
	Tab1BoardFeedHeader: "Aktuelle Schwarm-Nachrichten",
	Tab1HeadLabel:       "Stand",
	LabelCtx:            "Ktx",
	LabelSteps:          "Schritte",
	StateWorking:        "arbeitet",
	StateWaiting:        "wartet",
	StateDone:           "fertig",

	Tab2ContextHeader:     "Kontextfenster-Belegung & Cache-Status",
	Tab2CopyReportTip:     "Kontextbericht kopieren",
	Tab2Utilization:       "Auslastung",
	Tab2FreshInput:        "Frische Eing.",
	Tab2CacheRead:         "Cache-Lesez.",
	Tab2CacheCreation:     "Erstellung",
	Tab2ModelOutput:       "Modellausgabe",
	Tab2Velocity:          "Tempo",
	Tab2CompactionHeader:  "Kompaktierungsprognose & Zugtempo",
	Tab2AutoCompactTarget: "Auto-Kompaktierungsziel",
	Tab2AvgDelta:          "Ø Zuwachs",
	Tab2TurnsRemainingFmt: "~%d Züge verbleibend",
	Tab2HeadroomOK:        "Ausreichend Kontext-Reserve vorhanden",
	Tab2TurnSparkline:     "Zug-Sparkline",
	Tab2TopHogsHeader:     "Token-intensivste Schritte",
	Tab2NoHogs:            "Noch keine hohen Token-Spitzen in transcript.jsonl erfasst.",
	Tab2QuotaHeader:       "Tarif & Modellkontingent",
	LabelStep:             "Schritt",
	UnitTokens:            "Tokens",
	UnitTokShort:          "Tok",
	UnitTokPerSec:         "Tok/s",
	UnitTokPerTurn:        "Tok/Zug",

	Tab3GitHeader:                    "Git-Diff & Arbeitsbereich",
	Tab3CheckpointsHeader:            "Git-Schattenprüfpunkte",
	UnitSnapshots:                    "Schnappschüsse",
	Tab3NoCheckpoints:                "Noch keine Zug-Prüfpunkte erstellt.",
	CheckpointRestoreWorkspaceTipFmt: "Arbeitsbereich auf Zug #%d zurücksetzen",
	Tab3MediaHeader:                  "Bildergalerie vor Versand",
	MediaGallery:                     "Galerie",
	MediaPasted:                      "Eingefügt",
	MediaStaged:                      "Vorgemerkt",
	MediaClipboard:                   "Zwischenablage",
	MediaRecentScreenshot:            "Letzter Screenshot",
	MediaSession:                     "Sitzung",
	Tab3PreviewHeader:                "Miniaturvorschau",
	Tab3PreviewEmpty:                 "Bild auswählen für 24-Bit-ANSI-Vorschau",
	Tab3MediaEmpty:                   "Keine Bilder vor dem Versand (vor dem Senden einfügen oder vormerken für Vorschau/Löschen).",
	Tab3NoStaged:                     "(Keine vorgemerkten Anhänge)",
	MediaMetaDimensions:              "Auflösung",
	MediaMetaSize:                    "Größe",
	MediaMetaTokens:                  "Tokens",
	MediaMetaSource:                  "Quelle",
	MediaMetaFile:                    "Datei",
	LightboxTitle:                    "Bild-Leuchtkasten",
	LightboxBackToGallery:            "Zur Galerie",
	LightboxZoomHint:                 "Enter/z für Vollbild-Zoom",
	LightboxDecodeError:              "Bildvorschau konnte nicht gerendert werden",
	ViewerTitle:                      "HD-Bildvorschau",
	ViewerModeHD:                     "HD-Pixel",
	ViewerModeBlock:                  "Halbblock",
	ViewerBtnZoomIn:                  "Zoom +",
	ViewerBtnZoomOut:                 "Zoom -",
	ViewerBtnFit:                     "Einpassen",
	ViewerBtnPin:                     "Anheften",
	ViewerBtnPinned:                  "Angeheftet",
	ViewerFooterHelp:                 "[←/→/h/l] Zurück/Weiter · [+/-] Zoom · [0] Einpassen · [m] Modus · [p] Anheften · [x] Löschen · [q/Esc] Schließen",
	ViewerPanHelp:                    "[WASD/↑↓←→] Schwenken · [+/-] Zoom · [0] Einpassen · [m] Modus · [q/Esc] Schließen",
	Tab3StashHeader:                  "Prompt-Stashes",
	StashLabel:                       "Stash",
	Tab3NoStashes:                    "Keine gespeicherten Stashes.",
	StashPopTip:                      "Stash wiederherstellen",
	StashDeleteTip:                   "Stash löschen",

	Tab4GlobalAgentsHeader:       "Globale Sitzungen & aktive Agenten",
	Tab4NoGlobalSessions:         "Keine globalen Sitzungen oder aktiven Agenten gefunden.",
	Tab4LivePreviewHeader:        "HUD-Livevorschau",
	Tab4SavesAtomicallyFmt:       "speichert atomar in %s",
	Tab4TogglesHeader:            "Anklickbare Widget- & Telemetrie-Schalter",
	ToggleShowModel:              "Modell- & Anbieter-Badge",
	ToggleShowEffort:             "Denkaufwand-Stufe",
	ToggleShowProject:            "Projektpfad",
	ToggleGitEnabled:             "Git-Branch & Status",
	ToggleGitFileStats:           "Git-Zeilen-Diff (+Hinzu/-Weg)",
	ToggleShowContextBar:         "Kontextfenster-Balken",
	ToggleShowTokenBreakdown:     "Eingabe / Cache / Ausgabe",
	ToggleShowCompactionForecast: "Auto-Kompaktierungsprognose",
	ToggleShowQuota:              "Konto-Kontingentanzeige",
	ToggleShowResetTimer:         "Kontingent-Reset-Countdown",
	ToggleShowCost:               "Sitzungskosten (USD)",
	ToggleShowSpeed:              "Token/s-Geschwindigkeit",
	ToggleShowSparkline:          "Braille-Tempo-Sparkline",
	ToggleShowTools:              "Aktive Werkzeug-Anzeige",
	ToggleShowSwarm:              "Schwarm- & Subagenten-Anzeige",
	ToggleShowTodos:              "Schritte-Checkliste",
	ToggleShowMedia:              "Medien-Ablage [×]",
	ToggleShowClipboard:          "Zwischenablage-Bilderkennung",
	ToggleShowCheckpoints:        "Git-Prüfpunkte (/undo)",
	ToggleShowStash:              "Geparkte Entwürfe (/stash)",
	ToggleShowPorts:              "Lokale offene Ports",
	ToggleShowPresetPill:         "Interaktive [◈ Vorlage ▾]-Taste",
	ToggleOSC8Links:              "OSC 8 IDE- & Repo-Links",
	ToggleOSC8Actions:            "In-TUI agy-hud:// Aktionen",
}
