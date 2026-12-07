package render

import "github.com/redpeak5421/antigravity-hud/internal/core"

// IconSet provides glyph tokens across Unicode, NerdFont, and pure ASCII modes.
type IconSet struct {
	Model       string
	Project     string
	Git         string
	Worktree    string
	Context     string
	Quota       string
	Speed       string
	Cost        string
	Timer       string
	Sandbox     string
	ToolRunning string
	ToolDone    string
	ToolError   string
	Agent       string
	Swarm       string
	StepActive  string
	StepDone    string
	Media       string
	Clipboard   string
	Screenshot  string
	Checkpoint  string
	Stash       string
	Port        string
	Preset      string
	Theme       string
	Dashboard   string
	Warning     string
	CompactBolt string
	CaretDown   string
	CloseX      string
	Eye         string
	Ahead       string
	Behind      string
	Reset       string
	PaceSafe    string
	PaceFast    string
	BoxTL       string
	BoxTR       string
	BoxBL       string
	BoxBR       string
	BoxH        string
	BoxV        string
}

// IconsFor returns the glyph set for mode (defaulting to universal Unicode).
func IconsFor(mode core.IconMode) IconSet {
	switch mode {
	case core.IconModeASCII:
		return IconSet{
			Model:       "*",
			Project:     "dir:",
			Git:         "git:",
			Worktree:    "wt:",
			Context:     "Ctx",
			Quota:       "Qta",
			Speed:       "spd:",
			Cost:        "$",
			Timer:       "t:",
			Sandbox:     "[sbx]",
			ToolRunning: "*",
			ToolDone:    "+",
			ToolError:   "x",
			Agent:       "@",
			Swarm:       "@",
			StepActive:  ">",
			StepDone:    "+",
			Media:       "img:",
			Clipboard:   "clip:",
			Screenshot:  "shot:",
			Checkpoint:  "chk:",
			Stash:       "stash:",
			Port:        "port:",
			Preset:      "*",
			Theme:       "Thm",
			Dashboard:   "Dash",
			Warning:     "!",
			CompactBolt: "!",
			CaretDown:   "v",
			CloseX:      "x",
			Eye:         "v",
			Ahead:       "^",
			Behind:      "v",
			Reset:       "~",
			PaceSafe:    "+safe",
			PaceFast:    "-fast",
			BoxTL:       "+",
			BoxTR:       "+",
			BoxBL:       "+",
			BoxBR:       "+",
			BoxH:        "-",
			BoxV:        "|",
		}

	case core.IconModeNerdFont:
		return IconSet{
			Model:       "✦",
			Project:     "\uf07b", // nf-fa-folder
			Git:         "\ue0a0", // Powerline branch
			Worktree:    "\uf126", // nf-fa-code_fork
			Context:     "\uf2db", // nf-fa-microchip
			Quota:       "\uf240", // nf-fa-battery_full
			Speed:       "\uf0e7", // nf-fa-bolt
			Cost:        "$",
			Timer:       "\uf017", // nf-fa-clock_o
			Sandbox:     "\uf023", // nf-fa-lock
			ToolRunning: "◐",
			ToolDone:    "✓",
			ToolError:   "✗",
			Agent:       "◈",
			Swarm:       "◈",
			StepActive:  "▸",
			StepDone:    "✓",
			Media:       "\uf03e", // nf-fa-image
			Clipboard:   "\uf0ea", // nf-fa-paste
			Screenshot:  "\uf030", // nf-fa-camera
			Checkpoint:  "\uf132", // nf-fa-shield
			Stash:       "\uf08d", // nf-fa-thumb_tack
			Port:        "\uf0ac", // nf-fa-globe
			Preset:      "◈",
			Theme:       "\uf1fc", // nf-fa-paint_brush
			Dashboard:   "≡",
			Warning:     "⚠",
			CompactBolt: "⚡",
			CaretDown:   "▾",
			CloseX:      "×",
			Eye:         "◉",
			Ahead:       "⇡",
			Behind:      "⇣",
			Reset:       "↻",
			PaceSafe:    "▲safe",
			PaceFast:    "▼fast",
			BoxTL:       "╭",
			BoxTR:       "╮",
			BoxBL:       "╰",
			BoxBR:       "╯",
			BoxH:        "─",
			BoxV:        "│",
		}

	default: // IconModeUnicode
		return IconSet{
			Model:       "✦",
			Project:     "📁",
			Git:         "🌿",
			Worktree:    "⎇",
			Context:     "🧠",
			Quota:       "🔋",
			Speed:       "⚡",
			Cost:        "$",
			Timer:       "⏱",
			Sandbox:     "🔒",
			ToolRunning: "◐",
			ToolDone:    "✓",
			ToolError:   "✗",
			Agent:       "🐝",
			Swarm:       "🐝",
			StepActive:  "▸",
			StepDone:    "☑",
			Media:       "🖼",
			Clipboard:   "📋",
			Screenshot:  "📸",
			Checkpoint:  "🛡",
			Stash:       "📌",
			Port:        "🌐",
			Preset:      "◈",
			Theme:       "🎨",
			Dashboard:   "≡",
			Warning:     "⚠",
			CompactBolt: "⚡",
			CaretDown:   "▾",
			CloseX:      "×",
			Eye:         "👁",
			Ahead:       "↑",
			Behind:      "↓",
			Reset:       "↻",
			PaceSafe:    "▲safe",
			PaceFast:    "▼fast",
			BoxTL:       "┌",
			BoxTR:       "┐",
			BoxBL:       "└",
			BoxBR:       "┘",
			BoxH:        "─",
			BoxV:        "│",
		}
	}
}
