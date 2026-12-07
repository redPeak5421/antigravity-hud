package dashboard

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/actions"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/i18n"
	"github.com/redpeak5421/antigravity-hud/internal/media"
	"github.com/redpeak5421/antigravity-hud/internal/telemetry"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

// Tab identifiers (1..4).
const (
	TabSwarmSessions = 1
	TabContextXRay   = 2
	TabGitMedia      = 3
	TabThemeStudio   = 4
)

// SessionEntry summarizes a local conversation discovered across BrainRootDir() and SessionStateDir().
type SessionEntry struct {
	ConversationID string
	Title          string
	Model          string
	AgentState     string
	ProjectDir     string
	ContextPct     float64
	StepCount      int
	SwarmWorkers   int
	UpdatedAt      time.Time
}

// ToggleItem describes a clickable widget/feature checkbox in Tab 4 Studio.
type ToggleItem struct {
	Key   string
	Label string
	Get   func(*core.Config) bool
	Set   func(*core.Config, bool)
}

// StudioToggles lists all interactive checkboxes in Tab 4 (Live Visual Theme, Preset & Widget Studio).
var StudioToggles = []ToggleItem{
	{"showModel", "Model & Provider Badge", func(c *core.Config) bool { return c.Display.ShowModel }, func(c *core.Config, v bool) { c.Display.ShowModel = v }},
	{"showEffort", "Reasoning Effort Level", func(c *core.Config) bool { return c.Display.ShowEffort }, func(c *core.Config, v bool) { c.Display.ShowEffort = v }},
	{"showProject", "Workspace Project Path", func(c *core.Config) bool { return c.Display.ShowProject }, func(c *core.Config, v bool) { c.Display.ShowProject = v }},
	{"git.enabled", "Git Branch & Porcelain Status", func(c *core.Config) bool { return c.Git.Enabled }, func(c *core.Config, v bool) { c.Git.Enabled = v }},
	{"git.showFileStats", "Git Line Diff (+Added/-Deleted)", func(c *core.Config) bool { return c.Git.ShowFileStats }, func(c *core.Config, v bool) { c.Git.ShowFileStats = v }},
	{"showContextBar", "Context Window Progress Meter", func(c *core.Config) bool { return c.Display.ShowContextBar }, func(c *core.Config, v bool) { c.Display.ShowContextBar = v }},
	{"showTokenBreakdown", "Input / Cache / Output Breakdown", func(c *core.Config) bool { return c.Display.ShowTokenBreakdown }, func(c *core.Config, v bool) { c.Display.ShowTokenBreakdown = v }},
	{"showCompactionForecast", "Auto-Compaction Turn Forecaster", func(c *core.Config) bool { return c.Display.ShowCompactionForecast }, func(c *core.Config, v bool) { c.Display.ShowCompactionForecast = v }},
	{"showQuota", "Account Quota Meter", func(c *core.Config) bool { return c.Display.ShowQuota }, func(c *core.Config, v bool) { c.Display.ShowQuota = v }},
	{"showResetTimer", "Quota Reset Countdown", func(c *core.Config) bool { return c.Display.ShowResetTimer }, func(c *core.Config, v bool) { c.Display.ShowResetTimer = v }},
	{"showCost", "Session USD Cost", func(c *core.Config) bool { return c.Display.ShowCost }, func(c *core.Config, v bool) { c.Display.ShowCost = v }},
	{"showSpeed", "Token/s Velocity", func(c *core.Config) bool { return c.Display.ShowSpeed }, func(c *core.Config, v bool) { c.Display.ShowSpeed = v }},
	{"showSparkline", "Braille Velocity Sparkline", func(c *core.Config) bool { return c.Display.ShowSparkline }, func(c *core.Config, v bool) { c.Display.ShowSparkline = v }},
	{"showTools", "Active Tool Execution Pill", func(c *core.Config) bool { return c.Display.ShowTools }, func(c *core.Config, v bool) { c.Display.ShowTools = v }},
	{"showSwarm", "Swarm & Subagent Roster Pill", func(c *core.Config) bool { return c.Display.ShowSwarm }, func(c *core.Config, v bool) { c.Display.ShowSwarm = v }},
	{"showTodos", "UpdateSteps Checklist Pill", func(c *core.Config) bool { return c.Display.ShowTodos }, func(c *core.Config, v bool) { c.Display.ShowTodos = v }},
	{"showMedia", "Pre-Send Media [×] Tray", func(c *core.Config) bool { return c.Display.ShowMedia }, func(c *core.Config, v bool) { c.Display.ShowMedia = v }},
	{"showClipboard", "OS Clipboard Image Detector", func(c *core.Config) bool { return c.Display.ShowClipboard }, func(c *core.Config, v bool) { c.Display.ShowClipboard = v }},
	{"showCheckpoints", "Git Shadow Checkpoints (/undo)", func(c *core.Config) bool { return c.Display.ShowCheckpoints }, func(c *core.Config, v bool) { c.Display.ShowCheckpoints = v }},
	{"showStash", "Parked Draft Stashes (/stash)", func(c *core.Config) bool { return c.Display.ShowStash }, func(c *core.Config, v bool) { c.Display.ShowStash = v }},
	{"showPorts", "Listening Localhost Ports", func(c *core.Config) bool { return c.Display.ShowPorts }, func(c *core.Config, v bool) { c.Display.ShowPorts = v }},
	{"showPresetPill", "Interactive [◈ Preset ▾] Control", func(c *core.Config) bool { return c.Display.ShowPresetPill }, func(c *core.Config, v bool) { c.Display.ShowPresetPill = v }},
	{"osc8Links", "OSC 8 IDE & Repo Hyperlinks", func(c *core.Config) bool { return c.OSC8Links }, func(c *core.Config, v bool) { c.OSC8Links = v }},
	{"osc8Actions", "In-TUI agy-hud:// OSC 8 Actions", func(c *core.Config) bool { return c.OSC8Actions }, func(c *core.Config, v bool) { c.OSC8Actions = v }},
}

// Options configures `antigravity-hud dashboard`.
type Options struct {
	SessionID           string
	InitialTab          int
	DumpTab             int
	Width               int
	Height              int
	Snapshot            *core.HudSnapshot
	RenderPreviewFunc   func(*core.HudSnapshot) core.RenderOutput
	ThumbnailRenderFunc func(path string, cols, rows int) string
	SaveConfigFunc      func(core.Config) error
	ActionDeps          actions.ActionDeps
	In                  io.Reader
	Out                 io.Writer
}

// MediaEntry represents a pre-submission staged or pasted image attachment
// rendered in Tab 3's Pre-Send Media Gallery and Full-Viewport Lightbox.
type MediaEntry struct {
	Kind      string // "pasted" | "staged"
	ID        string
	Name      string
	Path      string
	Mime      string
	Source    string
	Width     int
	Height    int
	Bytes     int64
	EstTokens int
}

// State holds the complete interactive model of the 4-Tab Command Center.
type State struct {
	Opts          Options
	Dispatcher    *actions.Dispatcher
	ActiveTab     int
	SessionID     string
	Snap          *core.HudSnapshot
	Sessions      []SessionEntry
	Cursor        int
	ScrollOffset  int
	SelectedMedia int
	MediaZoomOpen bool
	HoveredID     string
	StatusBanner  string
	LastOutput    core.RenderOutput
	QuitRequested bool

	lastBodyRows        int
	lastBodyMax         int
	lastTogglesStartRow int
}

// NewState initializes a dashboard State hydrated from Options or disk caches.
func NewState(opts Options) *State {
	tab := opts.InitialTab
	if opts.DumpTab >= 1 && opts.DumpTab <= 4 {
		tab = opts.DumpTab
	}
	if tab < 1 || tab > 4 {
		tab = TabSwarmSessions
	}
	var sid string
	if explicit := strings.TrimSpace(opts.SessionID); explicit != "" {
		sid = core.SanitizeID(explicit)
	} else {
		sid = actions.ResolveSessionID("")
	}
	s := &State{
		Opts:       opts,
		Dispatcher: actions.NewDispatcher(opts.ActionDeps),
		ActiveTab:  tab,
		SessionID:  sid,
	}
	s.Reload()
	return s
}

// Reload refreshes the active session snapshot, global session discovery list, and user config.
func (s *State) Reload() {
	if s.Opts.Snapshot != nil {
		cp := *s.Opts.Snapshot
		s.Snap = &cp
		if s.Snap.ConversationID != "" {
			s.SessionID = s.Snap.ConversationID
		}
		if core.IsEphemeralSessionID(s.SessionID) {
			s.Snap.Swarm = core.SwarmSummary{}
			s.Snap.SessionMedia = nil
		}
	} else {
		s.Snap = loadDashboardSnapshot(s.SessionID)
	}
	enrichSwarmFromDisk(s.SessionID, s.Snap)
	s.Sessions = discoverLocalSessions(s.SessionID, s.Snap)
	s.clampCursor()
}

// effectiveLanguage resolves the active secondary-menu language code:
// 1. $AGY_HUD_LANG (highest precedence) or $AGY_HUD_LANGUAGE env override when set.
// 2. When Opts.Snapshot != nil (unit tests), prefer Snap.UI.ActiveLanguage if set, else Snap.Config.Language.
// 3. Otherwise compare PrimaryUserConfigPath() mtime against Snap.UI.UpdatedAt to choose between
//    Snap.Config.Language and Snap.UI.ActiveLanguage cleanly.
func (s *State) effectiveLanguage() string {
	if env := strings.TrimSpace(os.Getenv("AGY_HUD_LANG")); env != "" {
		return core.NormalizeLanguage(env)
	}
	if env := strings.TrimSpace(os.Getenv("AGY_HUD_LANGUAGE")); env != "" {
		return core.NormalizeLanguage(env)
	}
	if s == nil || s.Snap == nil {
		return "en"
	}
	cfgLang := strings.TrimSpace(s.Snap.Config.Language)
	uiLang := strings.TrimSpace(s.Snap.UI.ActiveLanguage)

	if s.Opts.Snapshot != nil {
		if uiLang != "" {
			return core.NormalizeLanguage(uiLang)
		}
		return core.NormalizeLanguage(cfgLang)
	}

	if uiLang == "" {
		return core.NormalizeLanguage(cfgLang)
	}
	if cfgLang == "" {
		return core.NormalizeLanguage(uiLang)
	}
	if info, err := os.Stat(core.PrimaryUserConfigPath()); err == nil {
		if info.ModTime().After(s.Snap.UI.UpdatedAt) {
			return core.NormalizeLanguage(cfgLang)
		}
	}
	return core.NormalizeLanguage(uiLang)
}

func (s *State) catalog() i18n.Catalog {
	return i18n.Lookup(s.effectiveLanguage())
}

// MediaEntries returns ONLY pre-submission staged/pasted media items for the
// Tab 3 Pre-Send Media Gallery and Full-Viewport Lightbox.
// Post-submission SessionMedia (.user_uploaded/ / transcript refs) are never returned.
func (s *State) MediaEntries() []MediaEntry {
	if s == nil || s.Snap == nil {
		return nil
	}
	out := make([]MediaEntry, 0, len(s.Snap.StagedMedia))
	seenPaths := make(map[string]struct{})
	seenIDs := make(map[string]struct{})

	normPath := func(p string) string {
		if p == "" {
			return ""
		}
		clean := filepath.Clean(p)
		if eval, err := filepath.EvalSymlinks(clean); err == nil && eval != "" {
			return filepath.Clean(eval)
		}
		return clean
	}

	for i, it := range s.Snap.StagedMedia {
		id := firstStr(it.ID, strconv.Itoa(it.Index), strconv.Itoa(i+1))
		name := firstStr(it.Name, filepath.Base(it.Path), id)
		pKey := normPath(it.Path)
		if pKey != "" {
			if _, dup := seenPaths[pKey]; dup {
				continue
			}
		}
		if _, dup := seenIDs[id]; dup {
			continue
		}
		if pKey != "" {
			seenPaths[pKey] = struct{}{}
		}
		seenIDs[id] = struct{}{}

		srcNorm := strings.ToLower(strings.TrimSpace(it.Source))
		kind := "staged"
		if srcNorm == "pasted" || srcNorm == "clipboard" {
			kind = "pasted"
		}
		out = append(out, MediaEntry{
			Kind:      kind,
			ID:        id,
			Name:      name,
			Path:      it.Path,
			Mime:      it.Mime,
			Source:    firstStr(it.Source, "staged"),
			Width:     it.Width,
			Height:    it.Height,
			Bytes:     it.Bytes,
			EstTokens: it.EstTokens,
		})
	}

	if len(out) == 0 {
		s.SelectedMedia = 0
	} else {
		if s.SelectedMedia < 0 {
			s.SelectedMedia = 0
		}
		if s.SelectedMedia >= len(out) {
			s.SelectedMedia = len(out) - 1
		}
	}
	return out
}

func (s *State) clampMediaSelection() {
	entries := s.MediaEntries()
	if len(entries) == 0 {
		s.SelectedMedia = 0
		s.MediaZoomOpen = false
		return
	}
	if s.SelectedMedia < 0 {
		s.SelectedMedia = 0
	}
	if s.SelectedMedia >= len(entries) {
		s.SelectedMedia = len(entries) - 1
	}
}

func (s *State) clampCursor() {
	maxItems := 1
	switch s.ActiveTab {
	case TabSwarmSessions:
		if s.Snap != nil {
			n := len(s.Snap.Swarm.Workers)
			if n == 0 && s.Snap.Status != nil {
				n = len(s.Snap.Status.Subagents)
			}
			maxItems = max(1, n)
		}
	case TabContextXRay:
		if s.Snap != nil {
			maxItems = max(1, len(s.Snap.Transcript.TopTokenHogs))
		}
	case TabGitMedia:
		if s.Snap != nil {
			entries := s.MediaEntries()
			maxItems = max(1, len(entries)+len(s.Snap.Checkpoints)+len(s.Snap.Git.ModifiedPaths))
		}
		s.clampMediaSelection()
	case TabThemeStudio:
		maxItems = max(1, len(StudioToggles))
	}
	if s.Cursor < 0 {
		s.Cursor = 0
	}
	if s.Cursor >= maxItems {
		s.Cursor = maxItems - 1
	}
	if s.ScrollOffset < 0 {
		s.ScrollOffset = 0
	}
	maxScroll := 64
	if s.lastBodyRows > 0 && s.lastBodyMax > 0 {
		maxScroll = max(0, s.lastBodyRows-s.lastBodyMax)
	}
	if s.ScrollOffset > maxScroll {
		s.ScrollOffset = maxScroll
	}
}

// persistStudioConfig writes s.Snap.Config atomically via SaveConfigFunc (or PrimaryUserConfigPath())
// and aligns SessionUIState (preset, theme, language) so inline drawers update immediately.
func (s *State) persistStudioConfig() error {
	if s.Snap == nil {
		return nil
	}
	s.Snap.Config.Language = core.NormalizeLanguage(s.Snap.Config.Language)
	cfg := s.Snap.Config
	var err error
	if s.Opts.SaveConfigFunc != nil {
		err = s.Opts.SaveConfigFunc(cfg)
	} else {
		err = core.WriteJSONAtomic(core.PrimaryUserConfigPath(), cfg)
	}
	if err != nil {
		return err
	}

	// Keep SessionUIState aligned so running `render` and `dock` update immediately!
	statePath := core.SessionStatePath(s.SessionID)
	ui := s.Snap.UI
	if s.Opts.Snapshot == nil {
		ui, _ = core.ReadJSONOptional(statePath, s.Snap.UI)
	}
	ui.ConversationID = s.SessionID
	ui.ActivePreset = cfg.Preset
	ui.ActiveTheme = cfg.Theme
	ui.ActiveLanguage = cfg.Language
	ui.UpdatedAt = time.Now().UTC()
	if s.Opts.Snapshot == nil {
		_ = core.WriteJSONAtomic(statePath, ui)
	}
	s.Snap.UI = ui
	return nil
}

// SaveConfig persists s.Snap.Config atomically straight to PrimaryUserConfigPath() (and SessionUIState).
func (s *State) SaveConfig() error {
	if err := s.persistStudioConfig(); err != nil {
		return err
	}
	cat := s.catalog()
	s.StatusBanner = fmt.Sprintf(cat.BannerSavedConfigFmt, filepath.Base(core.PrimaryUserConfigPath()))
	return nil
}

// HitTest finds the most specific spatial Rect containing (x, y) in s.LastOutput.
func (s *State) HitTest(x, y int) *core.Rect {
	var best *core.Rect
	bestArea := int(^uint(0) >> 1)
	for i := len(s.LastOutput.Rects) - 1; i >= 0; i-- {
		r := s.LastOutput.Rects[i]
		if !r.Contains(x, y) {
			continue
		}
		area := r.W * r.H
		if best == nil || area < bestArea {
			cp := r
			best = &cp
			bestArea = area
		}
	}
	return best
}

// StepEvent routes mouse clicks, hover motion, scroll wheel, and keyboard navigation.
func (s *State) StepEvent(ev term.InputEvent) (redraw bool) {
	switch ev.Kind {
	case term.EventMouse:
		m := ev.Mouse
		switch m.Action {
		case term.MouseActionMotion:
			hit := s.HitTest(m.X, m.Y)
			newID := ""
			if hit != nil {
				newID = hit.ID
			}
			if newID != s.HoveredID {
				s.HoveredID = newID
				return true
			}
			return false

		case term.MouseActionPress:
			hit := s.HitTest(m.X, m.Y)
			if hit == nil {
				return false
			}
			uri := hit.ActionURI
			if m.Button == term.MouseButtonRight || m.Shift {
				if hit.RightURI != "" {
					uri = hit.RightURI
				}
			}
			return s.executeDashboardURI(uri)

		case term.MouseActionWheelUp:
			if s.ActiveTab == TabGitMedia && s.MediaZoomOpen {
				return s.executeDashboardURI("dash://media/prev")
			}
			if s.ActiveTab == TabGitMedia && s.SelectedMedia > 0 {
				s.SelectedMedia--
			}
			if s.ScrollOffset > 0 {
				s.ScrollOffset--
			}
			if s.Cursor > 0 {
				s.Cursor--
			}
			return true

		case term.MouseActionWheelDown:
			if s.ActiveTab == TabGitMedia && s.MediaZoomOpen {
				return s.executeDashboardURI("dash://media/next")
			}
			if s.ActiveTab == TabGitMedia {
				if entries := s.MediaEntries(); len(entries) > 0 && s.SelectedMedia < len(entries)-1 {
					s.SelectedMedia++
				}
			}
			s.ScrollOffset++
			s.Cursor++
			s.clampCursor()
			return true
		}

	case term.EventKey:
		k := ev.Key

		// Dedicated Full-Viewport Image Lightbox keyboard handling
		if s.ActiveTab == TabGitMedia && s.MediaZoomOpen {
			switch k.Code {
			case term.KeyCtrlC:
				s.QuitRequested = true
				return false
			case term.KeyEsc, term.KeyEnter, term.KeySpace:
				s.MediaZoomOpen = false
				return true
			case term.KeyLeft, term.KeyUp:
				return s.executeDashboardURI("dash://media/prev")
			case term.KeyRight, term.KeyDown:
				return s.executeDashboardURI("dash://media/next")
			case term.KeyDelete, term.KeyBackspace:
				return s.deleteMediaAt(s.SelectedMedia)
			case term.KeyTab:
				s.setTab((s.ActiveTab % 4) + 1)
				return true
			case term.KeyShiftTab:
				s.setTab(((s.ActiveTab + 2) % 4) + 1)
				return true
			case term.KeyRune:
				switch k.Rune {
				case 'q', 'v', 'z':
					s.MediaZoomOpen = false
					return true
				case 'k', 'h', '[':
					return s.executeDashboardURI("dash://media/prev")
				case 'j', 'l', ']':
					return s.executeDashboardURI("dash://media/next")
				case 'x', 'd':
					return s.deleteMediaAt(s.SelectedMedia)
				case '1', '2', '3', '4':
					s.setTab(int(k.Rune - '0'))
					return true
				case 'g':
					next := core.NextLanguage(s.effectiveLanguage())
					return s.executeDashboardURI("dash://studio/lang/" + next)
				}
			}
			return false
		}

		switch k.Code {
		case term.KeyCtrlC, term.KeyEsc:
			s.QuitRequested = true
			return false
		case term.KeyTab:
			s.setTab((s.ActiveTab % 4) + 1)
			return true
		case term.KeyShiftTab:
			s.setTab(((s.ActiveTab + 2) % 4) + 1)
			return true
		case term.KeyUp:
			return s.stepVertical(-1)
		case term.KeyDown:
			return s.stepVertical(1)
		case term.KeyLeft:
			if s.ActiveTab > 1 {
				s.setTab(s.ActiveTab - 1)
				return true
			}
		case term.KeyRight:
			if s.ActiveTab < 4 {
				s.setTab(s.ActiveTab + 1)
				return true
			}
		case term.KeySpace, term.KeyEnter:
			return s.activateKeyboardSelection()
		case term.KeyDelete, term.KeyBackspace:
			if s.ActiveTab == TabGitMedia {
				return s.deleteMediaAt(s.SelectedMedia)
			}
		case term.KeyRune:
			switch k.Rune {
			case 'q':
				s.QuitRequested = true
				return false
			case '1', '2', '3', '4':
				s.setTab(int(k.Rune - '0'))
				return true
			case 'k':
				return s.stepVertical(-1)
			case 'j':
				return s.stepVertical(1)
			case 'h':
				if k.Alt {
					s.QuitRequested = true
					return false
				}
				if s.ActiveTab > 1 {
					s.setTab(s.ActiveTab - 1)
					return true
				}
			case 'l':
				if s.ActiveTab < 4 {
					s.setTab(s.ActiveTab + 1)
					return true
				}
			case 'v', 'z':
				if s.ActiveTab == TabGitMedia && len(s.MediaEntries()) > 0 {
					s.clampMediaSelection()
					s.MediaZoomOpen = true
					return true
				}
			case 'p':
				next := core.NextPreset(s.Snap.Config.Preset)
				s.Snap.Config = core.ApplyPreset(s.Snap.Config, next)
				_ = s.SaveConfig()
				return true
			case 't':
				s.Snap.Config.Theme = core.NextTheme(s.Snap.Config.Theme)
				_ = s.SaveConfig()
				return true
			case 'g':
				next := core.NextLanguage(s.effectiveLanguage())
				return s.executeDashboardURI("dash://studio/lang/" + next)
			case 'c':
				if s.ActiveTab == TabGitMedia {
					return s.executeDashboardURI("agy-hud://clip/clear?s=" + url.QueryEscape(s.SessionID))
				}
			case 'x', 'd':
				if s.ActiveTab == TabGitMedia {
					return s.deleteMediaAt(s.SelectedMedia)
				}
			case 'X':
				if s.ActiveTab == TabGitMedia {
					return s.clearAllMedia()
				}
			case 'u':
				if len(s.Snap.Checkpoints) > 0 {
					last := s.Snap.Checkpoints[len(s.Snap.Checkpoints)-1]
					return s.executeDashboardURI(fmt.Sprintf("agy-hud://checkpoint/undo/%d?s=%s", last.Turn, url.QueryEscape(s.SessionID)))
				}
			}
		}
	}
	return false
}

func (s *State) stepVertical(delta int) bool {
	if delta == 0 {
		return false
	}
	switch s.ActiveTab {
	case TabGitMedia:
		if delta < 0 {
			if s.SelectedMedia > 0 {
				s.SelectedMedia--
			}
			if s.Cursor > 0 {
				s.Cursor--
			}
		} else {
			if entries := s.MediaEntries(); len(entries) > 0 && s.SelectedMedia < len(entries)-1 {
				s.SelectedMedia++
			}
			s.Cursor++
		}
		s.clampCursor()
		return true

	case TabThemeStudio:
		maxScroll := 64
		if s.lastBodyRows > 0 && s.lastBodyMax > 0 {
			maxScroll = max(0, s.lastBodyRows-s.lastBodyMax)
		}
		lastIdx := max(0, len(StudioToggles)-1)
		togglesStartRow := s.lastTogglesStartRow
		if togglesStartRow <= 0 {
			togglesStartRow = 11
		}
		if delta > 0 {
			if s.Cursor < lastIdx {
				s.Cursor++
				if s.lastBodyMax > 0 {
					focusRow := togglesStartRow + s.Cursor/2
					if focusRow >= s.ScrollOffset+s.lastBodyMax {
						s.ScrollOffset = min(maxScroll, focusRow-s.lastBodyMax+1)
					}
				}
			} else if s.ScrollOffset < maxScroll {
				s.ScrollOffset++
			}
		} else {
			if s.Cursor == lastIdx && s.ScrollOffset > 0 && s.lastBodyMax > 0 {
				lastToggleRow := togglesStartRow + lastIdx/2
				minScrollForLastToggle := max(0, lastToggleRow-s.lastBodyMax+1)
				if s.ScrollOffset > minScrollForLastToggle {
					s.ScrollOffset--
					s.clampCursor()
					return true
				}
			}
			if s.Cursor > 0 {
				s.Cursor--
				if s.lastBodyMax > 0 {
					focusRow := togglesStartRow + s.Cursor/2
					if focusRow < s.ScrollOffset {
						s.ScrollOffset = focusRow
					}
				}
			} else if s.ScrollOffset > 0 {
				s.ScrollOffset--
			}
		}
		s.clampCursor()
		return true

	default:
		if delta < 0 {
			if s.Cursor > 0 {
				s.Cursor--
			} else if s.ScrollOffset > 0 {
				s.ScrollOffset--
			}
		} else {
			prev := s.Cursor
			s.Cursor++
			s.clampCursor()
			if s.Cursor == prev && s.lastBodyRows > s.lastBodyMax && s.lastBodyMax > 0 {
				s.ScrollOffset++
			}
		}
		s.clampCursor()
		return true
	}
}

func (s *State) setTab(t int) {
	if t < 1 {
		t = 1
	}
	if t > 4 {
		t = 4
	}
	s.ActiveTab = t
	s.MediaZoomOpen = false
	s.Cursor = 0
	s.ScrollOffset = 0
	s.lastBodyRows = 0
	s.lastBodyMax = 0
	s.lastTogglesStartRow = 0
	s.clampCursor()
}

func (s *State) activateKeyboardSelection() bool {
	switch s.ActiveTab {
	case TabSwarmSessions:
		if s.Snap != nil && s.Cursor >= 0 && s.Cursor < len(s.Snap.Swarm.Workers) {
			w := s.Snap.Swarm.Workers[s.Cursor]
			if w.ConversationID != "" {
				return s.executeDashboardURI("dash://session/select/" + w.ConversationID)
			}
		}
	case TabGitMedia:
		if len(s.MediaEntries()) > 0 {
			s.clampMediaSelection()
			s.MediaZoomOpen = true
			return true
		}
	case TabThemeStudio:
		if len(StudioToggles) > 0 {
			idx := s.Cursor % len(StudioToggles)
			item := StudioToggles[idx]
			return s.executeDashboardURI("dash://studio/toggle/" + item.Key)
		}
	}
	return false
}

func (s *State) deleteMediaAt(idx int) bool {
	entries := s.MediaEntries()
	if len(entries) == 0 {
		s.MediaZoomOpen = false
		return false
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= len(entries) {
		idx = len(entries) - 1
	}
	entry := entries[idx]
	sid := url.QueryEscape(s.SessionID)

	// Pre-submission deletion ONLY — never touch post-submission .user_uploaded/ files.
	actionURI := "agy-hud://stage/rm/" + url.PathEscape(entry.ID) + "?s=" + sid

	res, err := s.Dispatcher.Dispatch(actionURI)
	if err != nil {
		cat := s.catalog()
		s.StatusBanner = fmt.Sprintf(cat.BannerActionErrorFmt, err.Error())
		return true
	}
	if res.Toast != "" {
		s.StatusBanner = res.Toast
	}
	if s.Opts.Snapshot == nil {
		s.Reload()
	} else {
		kept := make([]core.StagedMediaItem, 0, len(s.Snap.StagedMedia))
		for i, it := range s.Snap.StagedMedia {
			iid := firstStr(it.ID, strconv.Itoa(it.Index), strconv.Itoa(i+1))
			if iid == entry.ID || (entry.Path != "" && it.Path == entry.Path) {
				continue
			}
			kept = append(kept, it)
		}
		s.Snap.StagedMedia = kept
	}
	s.clampCursor()
	s.clampMediaSelection()
	return true
}

func (s *State) clearAllMedia() bool {
	entries := s.MediaEntries()
	if len(entries) == 0 {
		s.MediaZoomOpen = false
		return false
	}
	sid := url.QueryEscape(s.SessionID)

	// Pre-submission clear ONLY — never touch post-submission .user_uploaded/ files.
	res, err := s.Dispatcher.Dispatch("agy-hud://stage/clear?s=" + sid)
	cat := s.catalog()
	if err != nil {
		s.StatusBanner = fmt.Sprintf(cat.BannerActionErrorFmt, err.Error())
	} else if res.Toast != "" {
		s.StatusBanner = res.Toast
	} else {
		s.StatusBanner = cat.BtnClearAll
	}
	if s.Opts.Snapshot == nil {
		s.Reload()
	} else {
		kept := make([]core.StagedMediaItem, 0)
		for _, it := range s.Snap.StagedMedia {
			if it.Pinned {
				kept = append(kept, it)
			}
		}
		s.Snap.StagedMedia = kept
	}
	s.SelectedMedia = 0
	s.MediaZoomOpen = false
	s.clampCursor()
	s.clampMediaSelection()
	return true
}

func (s *State) executeDashboardURI(uri string) bool {
	if uri == "" {
		return false
	}

	// Internal dashboard UI control URIs (`dash://...`)
	if strings.HasPrefix(uri, "dash://") {
		rest := strings.TrimPrefix(uri, "dash://")
		parts := strings.Split(rest, "/")
		switch parts[0] {
		case "quit":
			s.QuitRequested = true
			return false
		case "refresh":
			s.Opts.Snapshot = nil
			s.Reload()
			s.StatusBanner = s.catalog().BannerRefreshed
			return true
		case "tab":
			if len(parts) > 1 {
				if n, err := strconv.Atoi(parts[1]); err == nil {
					s.setTab(n)
					return true
				}
			}
		case "session":
			if len(parts) >= 3 && parts[1] == "select" {
				s.SessionID = core.SanitizeID(parts[2])
				s.Opts.Snapshot = nil
				s.MediaZoomOpen = false
				s.Reload()
				s.StatusBanner = fmt.Sprintf(s.catalog().BannerInspectingSessionFmt, s.SessionID)
				return true
			}
		case "media":
			return s.handleMediaAction(parts[1:])
		case "studio":
			return s.handleStudioAction(parts[1:])
		}
		return false
	}

	// Standard `agy-hud://` or external IDE deep-links routed via actions.Dispatcher!
	res, err := s.Dispatcher.Dispatch(uri)
	if err != nil {
		s.StatusBanner = fmt.Sprintf(s.catalog().BannerActionErrorFmt, err.Error())
		return true
	}
	if res.Toast != "" {
		s.StatusBanner = res.Toast
	}
	// Sync local snapshot after action mutations
	if s.Opts.Snapshot == nil {
		s.Reload()
	} else {
		if res.ActivePreset != "" {
			s.Snap.Config = core.ApplyPreset(s.Snap.Config, res.ActivePreset)
		}
		if res.ActiveTheme != "" {
			s.Snap.Config.Theme = res.ActiveTheme
		}
		if res.ActiveLanguage != "" {
			s.Snap.Config.Language = res.ActiveLanguage
			s.Snap.UI.ActiveLanguage = res.ActiveLanguage
		}
		// Refresh pre-submission staged media if manifests changed
		if strings.Contains(uri, "stage/") {
			if staged, lerr := media.ListStaged(s.SessionID); lerr == nil {
				s.Snap.StagedMedia = staged
			}
		}
		s.clampCursor()
		s.clampMediaSelection()
	}
	return true
}

func (s *State) handleMediaAction(parts []string) bool {
	if len(parts) == 0 {
		return false
	}
	switch parts[0] {
	case "select":
		if len(parts) >= 2 {
			if idx, err := strconv.Atoi(parts[1]); err == nil {
				s.SelectedMedia = idx
				s.clampMediaSelection()
				return true
			}
		}
	case "zoom":
		if len(parts) >= 2 {
			if idx, err := strconv.Atoi(parts[1]); err == nil {
				entries := s.MediaEntries()
				if len(entries) > 0 {
					s.SelectedMedia = idx
					s.clampMediaSelection()
					s.MediaZoomOpen = true
					return true
				}
			}
		}
	case "zoom_selected":
		if len(s.MediaEntries()) > 0 {
			s.clampMediaSelection()
			s.MediaZoomOpen = true
			return true
		}
	case "zoom_close":
		s.MediaZoomOpen = false
		return true
	case "prev":
		entries := s.MediaEntries()
		if len(entries) > 0 {
			s.clampMediaSelection()
			s.SelectedMedia = (s.SelectedMedia - 1 + len(entries)) % len(entries)
			return true
		}
	case "next":
		entries := s.MediaEntries()
		if len(entries) > 0 {
			s.clampMediaSelection()
			s.SelectedMedia = (s.SelectedMedia + 1) % len(entries)
			return true
		}
	case "delete":
		if len(parts) >= 2 {
			if idx, err := strconv.Atoi(parts[1]); err == nil {
				return s.deleteMediaAt(idx)
			}
		}
	case "delete_selected":
		return s.deleteMediaAt(s.SelectedMedia)
	case "clear_all":
		return s.clearAllMedia()
	}
	return false
}

func (s *State) handleStudioAction(parts []string) bool {
	if len(parts) == 0 || s.Snap == nil {
		return false
	}
	if parts[0] == "reset" {
		s.Snap.Config = core.DefaultConfig()
		s.Snap.UI.ActiveLanguage = s.Snap.Config.Language
		if err := s.persistStudioConfig(); err != nil {
			s.StatusBanner = fmt.Sprintf(s.catalog().BannerActionErrorFmt, err.Error())
			return true
		}
		s.StatusBanner = s.catalog().BannerResetConfig
		return true
	}
	if len(parts) < 2 {
		return false
	}
	val := parts[1]
	switch parts[0] {
	case "preset":
		p := core.NormalizePreset(val)
		s.Snap.Config = core.ApplyPreset(s.Snap.Config, p)
		_ = s.SaveConfig()
		return true
	case "theme":
		s.Snap.Config.Theme = val
		_ = s.SaveConfig()
		return true
	case "lang", "language":
		code := core.NormalizeLanguage(val)
		s.Snap.Config.Language = code
		s.Snap.UI.ActiveLanguage = code
		if err := s.persistStudioConfig(); err != nil {
			cat := i18n.Lookup(code)
			s.StatusBanner = fmt.Sprintf(cat.BannerActionErrorFmt, err.Error())
			return true
		}
		info := i18n.LanguageByCode(code)
		cat := i18n.Lookup(code)
		s.StatusBanner = fmt.Sprintf(cat.BannerLanguageChangedFmt, info.NativeName)
		return true
	case "icon":
		s.Snap.Config.IconMode = core.IconMode(val)
		_ = s.SaveConfig()
		return true
	case "bar":
		s.Snap.Config.Display.BarStyle = core.BarStyle(val)
		_ = s.SaveConfig()
		return true
	case "toggle":
		for i, t := range StudioToggles {
			if t.Key == val {
				s.Cursor = i
				cur := t.Get(&s.Snap.Config)
				t.Set(&s.Snap.Config, !cur)
				_ = s.SaveConfig()
				return true
			}
		}
	}
	return false
}

func loadDashboardSnapshot(convID string) *core.HudSnapshot {
	var snap core.HudSnapshot
	if err := core.ReadJSONSafe(core.SnapshotCachePath(convID), &snap); err != nil {
		snap = core.HudSnapshot{
			GeneratedAt:    time.Now().UTC(),
			ConversationID: convID,
			SessionID:      convID,
			Config:         core.DefaultConfig(),
		}
	}
	if snap.ConversationID == "" {
		snap.ConversationID = convID
	}
	if snap.SessionID == "" {
		snap.SessionID = convID
	}
	if snap.Config.Preset == "" && snap.Config.Theme == "" {
		snap.Config = core.DefaultConfig()
	}
	userCfg := snap.Config
	if err := core.ReadJSONSafe(core.PrimaryUserConfigPath(), &userCfg); err == nil {
		snap.Config = userCfg
	}
	if ui, ok := core.ReadJSONOptional(core.SessionStatePath(convID), snap.UI); ok {
		snap.UI = ui
		if ui.ActivePreset != "" {
			snap.Config = core.ApplyPreset(snap.Config, ui.ActivePreset)
		}
		if ui.ActiveTheme != "" {
			snap.Config.Theme = ui.ActiveTheme
		}
	}
	// Pre-submission media ONLY: never populate post-submission .user_uploaded/ SessionMedia.
	snap.SessionMedia = nil
	if staged, err := media.ListStaged(convID); err == nil {
		snap.StagedMedia = staged
	} else {
		snap.StagedMedia = nil
	}
	if core.IsEphemeralSessionID(convID) {
		snap.ConversationID = convID
		snap.SessionID = convID
		snap.Swarm = core.SwarmSummary{}
		snap.SessionMedia = nil
	}
	if snap.Config.Display.ShowClipboard {
		if clip, ok := core.ReadJSONOptional(core.ClipboardCachePath(), core.ClipboardMedia{}); ok {
			snap.Clipboard = &clip
		}
	} else {
		snap.Clipboard = nil
	}
	if !snap.Config.Display.ShowRecentScreenshots {
		snap.RecentScreenshot = nil
	}
	if chk := loadCheckpointsDash(convID); len(chk) > 0 {
		snap.Checkpoints = chk
	}
	if stashes := loadStashesDash(); len(stashes) > 0 {
		snap.Stashes = stashes
	}
	return &snap
}

func enrichSwarmFromDisk(convID string, snap *core.HudSnapshot) {
	if snap == nil {
		return
	}
	if core.IsEphemeralSessionID(convID) {
		snap.Swarm = core.SwarmSummary{}
		return
	}
	if live := telemetry.ReadSwarmSummary(convID); live.Active {
		snap.Swarm = live
		return
	}
	// If a roster file exists on disk and ReadSwarmSummary returned inactive (e.g., all workers killed),
	// clear any stale cached swarm summary.
	if _, err := os.Stat(filepath.Join(core.SwarmDir(convID), "members.json")); err == nil {
		snap.Swarm = core.SwarmSummary{}
		return
	}
	// Filter any killed workers from snapshot-only seeds without disturbing active workers.
	if len(snap.Swarm.Workers) > 0 {
		filtered := make([]core.SwarmWorkerStatus, 0, len(snap.Swarm.Workers))
		for _, w := range snap.Swarm.Workers {
			if strings.EqualFold(strings.TrimSpace(w.State), "killed") {
				continue
			}
			filtered = append(filtered, w)
		}
		snap.Swarm.Workers = filtered
		if len(filtered) == 0 {
			snap.Swarm = core.SwarmSummary{}
		}
	}
}

func enrichSessionSwarmCount(id string, entry *SessionEntry) {
	if entry == nil {
		return
	}
	if core.IsEphemeralSessionID(id) {
		entry.SwarmWorkers = 0
		return
	}
	if sw := telemetry.ReadSwarmSummary(id); sw.Active {
		entry.SwarmWorkers = len(sw.Workers)
		if entry.AgentState == "" || entry.AgentState == "idle" {
			if sw.WorkingCount > 0 {
				entry.AgentState = "working"
			} else if sw.WaitingCount > 0 {
				entry.AgentState = "waiting"
			}
		}
		return
	}
	if _, err := os.Stat(filepath.Join(core.SwarmDir(id), "members.json")); err == nil {
		entry.SwarmWorkers = 0
	}
}

func discoverLocalSessions(activeID string, activeSnap *core.HudSnapshot) []SessionEntry {
	byID := make(map[string]SessionEntry)

	// 1. Scan snapshot-*.json in SessionStateDir() (skipping ephemeral pending-* / default noise)
	if entries, err := os.ReadDir(core.SessionStateDir()); err == nil {
		for _, e := range entries {
			name := e.Name()
			if !strings.HasPrefix(name, "snapshot-") || !strings.HasSuffix(name, ".json") {
				continue
			}
			var sn core.HudSnapshot
			if core.ReadJSONSafe(filepath.Join(core.SessionStateDir(), name), &sn) != nil {
				continue
			}
			id := firstStr(sn.ConversationID, sn.SessionID)
			if core.IsEphemeralSessionID(id) {
				continue
			}
			ent := snapshotToSessionEntry(id, &sn)
			enrichSessionSwarmCount(id, &ent)
			byID[id] = ent
		}
	}

	// 2. Scan BrainRootDir() for conversations (reading live non-killed swarm counts via telemetry.ReadSwarmSummary)
	if entries, err := os.ReadDir(core.BrainRootDir()); err == nil {
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			id := e.Name()
			if core.IsEphemeralSessionID(id) {
				continue
			}
			if _, exists := byID[id]; exists {
				continue
			}
			tp := core.TranscriptPath(id)
			info, serr := os.Stat(tp)
			if serr != nil {
				info, serr = e.Info()
				if serr != nil {
					continue
				}
			}
			sw := telemetry.ReadSwarmSummary(id)
			agentState := "idle"
			if sw.WorkingCount > 0 {
				agentState = "working"
			} else if sw.WaitingCount > 0 {
				agentState = "waiting"
			}
			byID[id] = SessionEntry{
				ConversationID: id,
				Title:          shortID(id),
				Model:          "Antigravity",
				AgentState:     agentState,
				SwarmWorkers:   len(sw.Workers),
				UpdatedAt:      info.ModTime(),
			}
		}
	}

	// 3. Include active session cleanly (excluding ephemeral pending-* / default noise unless it's the only active entry)
	if activeSnap != nil && activeID != "" {
		if !core.IsEphemeralSessionID(activeID) {
			ent := snapshotToSessionEntry(activeID, activeSnap)
			enrichSessionSwarmCount(activeID, &ent)
			byID[activeID] = ent
		} else if len(byID) == 0 && activeSnap.Status != nil {
			ent := snapshotToSessionEntry(activeID, activeSnap)
			ent.SwarmWorkers = 0
			byID[activeID] = ent
		}
	}

	out := make([]SessionEntry, 0, len(byID))
	for _, v := range byID {
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b SessionEntry) int {
		if a.ConversationID == activeID && b.ConversationID != activeID {
			return -1
		}
		if b.ConversationID == activeID && a.ConversationID != activeID {
			return 1
		}
		if c := cmp.Compare(b.UpdatedAt.UnixNano(), a.UpdatedAt.UnixNano()); c != 0 {
			return c
		}
		return cmp.Compare(a.ConversationID, b.ConversationID)
	})
	if len(out) > 16 {
		out = out[:16]
	}
	return out
}

func snapshotToSessionEntry(id string, sn *core.HudSnapshot) SessionEntry {
	title := shortID(id)
	model := "Antigravity"
	state := "idle"
	proj := sn.Git.RepoRoot
	pct := 0.0
	if sn.Status != nil {
		if sn.Status.ConversationTitle != "" {
			title = sn.Status.ConversationTitle
		}
		if sn.Status.Model != nil && sn.Status.Model.DisplayName != "" {
			model = sn.Status.Model.DisplayName
		}
		if sn.Status.AgentState != "" {
			state = sn.Status.AgentState
		}
		if sn.Status.EffectiveProjectDir() != "" {
			proj = sn.Status.EffectiveProjectDir()
		}
		if sn.Status.ContextWindow != nil && sn.Status.ContextWindow.UsedPercentage != nil {
			pct = *sn.Status.ContextWindow.UsedPercentage
		}
	}
	upd := sn.GeneratedAt
	if upd.IsZero() {
		upd = time.Now().UTC()
	}
	swWorkers := 0
	if !core.IsEphemeralSessionID(id) {
		for _, w := range sn.Swarm.Workers {
			if !strings.EqualFold(strings.TrimSpace(w.State), "killed") {
				swWorkers++
			}
		}
	}
	return SessionEntry{
		ConversationID: id,
		Title:          title,
		Model:          model,
		AgentState:     state,
		ProjectDir:     proj,
		ContextPct:     pct,
		StepCount:      sn.Transcript.StepCount,
		SwarmWorkers:   swWorkers,
		UpdatedAt:      upd,
	}
}

func loadCheckpointsDash(convID string) []core.CheckpointEntry {
	raw, err := os.ReadFile(core.CheckpointsLogPath(convID))
	if err != nil || len(raw) == 0 {
		return nil
	}
	var out []core.CheckpointEntry
	for _, ln := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var cp core.CheckpointEntry
		if json.Unmarshal([]byte(strings.TrimSpace(ln)), &cp) == nil {
			out = append(out, cp)
		}
	}
	return out
}

func loadStashesDash() []core.StashEntry {
	var raw json.RawMessage
	if err := core.ReadJSONSafe(core.StashesIndexPath(), &raw); err != nil || len(raw) == 0 {
		return nil
	}
	if strings.HasPrefix(strings.TrimSpace(string(raw)), "[") {
		var list []core.StashEntry
		_ = json.Unmarshal(raw, &list)
		return list
	}
	var env struct {
		Stashes []core.StashEntry `json:"stashes"`
	}
	_ = json.Unmarshal(raw, &env)
	return env.Stashes
}

func shortID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func firstStr(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}
