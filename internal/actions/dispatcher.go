package actions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

// DefaultToastTTL is the confirmation toast duration written to SessionUIState.
const DefaultToastTTL = 3 * time.Second

// ActionDeps provides optional subsystem callbacks wired by cmd/antigravity-hud/main.go.
// When any callback is nil, Dispatcher falls back to direct atomic state/file operations
// so standalone tests, `dock`, and `dashboard` always function cleanly.
type ActionDeps struct {
	Now               func() time.Time
	BinPath           string
	TTYOut            io.Writer
	PaneCtl           *term.PaneController
	ClearClipboard    func() error
	OptimizeClipboard func(maxEdge int) error
	PreviewClipboard  func() error
	StageScreenshot    func(convID, path string) (*core.StagedMediaItem, error)
	RemoveStaged       func(convID, idOrIndex string) error
	ClearStaged        func(convID string) error
	TogglePinStaged    func(convID, idOrIndex string) (*core.StagedMediaItem, error)
	DeleteSessionMedia func(convID, idOrURI string) error
	ClearSessionMedia  func(convID string) error
	RestoreCheckpoint  func(convID, projectDir string, turn int) error
	PopStash          func(id, targetConvID string) (*core.StashEntry, error)
	RemoveStash       func(id string) error
	OpenDashboard     func(convID string) error
	CopyText          func(text string) error
	OpenExternalURI   func(uri string) error
	DisableSIGWINCH   bool
}

// ActionHooks is an alias for ActionDeps matching ARCHITECTURE.md.
type ActionHooks = ActionDeps

// Result describes the state transitions performed by executing an action URI.
type Result struct {
	URI            string          `json:"uri"`
	Handled        bool            `json:"handled"`
	SessionID      string          `json:"session_id,omitempty"`
	Toast          string          `json:"toast,omitempty"`
	ActivePreset   core.Preset     `json:"active_preset,omitempty"`
	ActiveTheme    string          `json:"active_theme,omitempty"`
	ActiveLanguage string          `json:"active_language,omitempty"`
	DashboardTab   int             `json:"dashboard_tab,omitempty"`
	DrawerChanged  bool            `json:"drawer_changed,omitempty"`
	OpenDrawer     core.DrawerKind `json:"open_drawer,omitempty"`
	RefocusNeeded  bool            `json:"refocus_needed,omitempty"`
}

// Dispatcher parses and executes `agy-hud://...` URIs and external IDE/browser deep links.
type Dispatcher struct {
	Deps ActionDeps
}

// NewDispatcher constructs an action URI Dispatcher with optional ActionDeps hooks.
func NewDispatcher(deps ActionDeps) *Dispatcher {
	return &Dispatcher{Deps: deps}
}

// Dispatch executes a URI using a temporary Dispatcher configured with deps.
func Dispatch(rawURI string, deps ActionDeps) (Result, error) {
	return NewDispatcher(deps).Dispatch(rawURI)
}

func (d *Dispatcher) now() time.Time {
	if d != nil && d.Deps.Now != nil {
		return d.Deps.Now().UTC()
	}
	return time.Now().UTC()
}

// ResolveSessionID resolves the active conversation/session ID from an explicit ID,
// $AGY_HUD_SESSION, WrapSessionPointerPath($AGY_HUD_WRAP_ID) (isolated to pending-<wrapID>
// when unset so wrapped windows never leak another session), or LatestSessionPointerPath()
// for standalone CLI calls without $AGY_HUD_WRAP_ID.
func ResolveSessionID(explicit string) string {
	if s := strings.TrimSpace(explicit); s != "" {
		return core.SanitizeID(s)
	}
	if env := strings.TrimSpace(os.Getenv("AGY_HUD_SESSION")); env != "" {
		return core.SanitizeID(env)
	}
	if wrapID := strings.TrimSpace(os.Getenv("AGY_HUD_WRAP_ID")); wrapID != "" {
		if ptr, ok := core.ReadJSONOptional(core.WrapSessionPointerPath(wrapID), core.LatestSessionPointer{}); ok {
			if id := strings.TrimSpace(ptr.ConversationID); id != "" {
				clean := core.SanitizeID(id)
				if !core.IsEphemeralSessionID(clean) {
					return clean
				}
			}
			if id := strings.TrimSpace(ptr.SessionID); id != "" {
				clean := core.SanitizeID(id)
				if !core.IsEphemeralSessionID(clean) {
					return clean
				}
			}
		}
		return "pending-" + core.SanitizeID(wrapID)
	}
	ptr, ok := core.ReadJSONOptional(core.LatestSessionPointerPath(), core.LatestSessionPointer{})
	if ok {
		if id := strings.TrimSpace(ptr.ConversationID); id != "" {
			return core.SanitizeID(id)
		}
		if id := strings.TrimSpace(ptr.SessionID); id != "" {
			return core.SanitizeID(id)
		}
	}
	return "default"
}

// Dispatch parses rawURI and executes the corresponding HUD mutation, callback, or IDE link.
func (d *Dispatcher) Dispatch(rawURI string) (Result, error) {
	rawURI = strings.TrimSpace(rawURI)
	if rawURI == "" {
		return Result{}, errors.New("actions: empty URI")
	}

	u, err := url.Parse(rawURI)
	if err != nil {
		return Result{URI: rawURI}, fmt.Errorf("actions: invalid URI %q: %w", rawURI, err)
	}

	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	switch scheme {
	case core.ActionScheme:
		return d.dispatchHUDURI(rawURI, u)
	case "cursor", "vscode", "vscode-insiders", "zed", "idea", "jetbrains", "file", "http", "https":
		if err := d.openExternal(rawURI); err != nil {
			return Result{URI: rawURI}, err
		}
		return Result{
			URI:           rawURI,
			Handled:       true,
			RefocusNeeded: false,
		}, nil
	default:
		return Result{URI: rawURI}, fmt.Errorf("actions: unsupported URI scheme %q", scheme)
	}
}

func (d *Dispatcher) dispatchHUDURI(rawURI string, u *url.URL) (Result, error) {
	q := u.Query()
	convID := ResolveSessionID(firstNonEmpty(q.Get("s"), q.Get("session")))
	route := strings.Trim(u.Host+u.Path, "/")
	parts := splitNonEmpty(route)
	if len(parts) == 0 {
		return Result{URI: rawURI, SessionID: convID}, errors.New("actions: empty agy-hud route")
	}

	res := Result{
		URI:           rawURI,
		SessionID:     convID,
		RefocusNeeded: true,
	}

	switch parts[0] {
	case "preset":
		return d.handlePreset(res, convID, parts[1:])
	case "theme":
		return d.handleTheme(res, convID, parts[1:])
	case "lang", "language":
		return d.handleLanguage(res, convID, parts[1:])
	case "drawer":
		return d.handleDrawer(res, convID, parts[1:])
	case "clip":
		return d.handleClip(res, convID, parts[1:])
	case "stage", "img":
		return d.handleStage(res, convID, parts[1:], q)
	case "media":
		return d.handleMedia(res, convID, parts[1:], q)
	case "checkpoint":
		return d.handleCheckpoint(res, convID, parts[1:])
	case "stash":
		return d.handleStash(res, convID, parts[1:])
	case "dashboard":
		return d.handleDashboard(res, convID, parts[1:], q)
	case "copy":
		return d.handleCopy(res, convID, q)
	default:
		return res, fmt.Errorf("actions: unknown agy-hud route %q", route)
	}
}

func (d *Dispatcher) handlePreset(res Result, convID string, sub []string) (Result, error) {
	if len(sub) == 0 {
		return res, errors.New("actions: missing preset action")
	}
	var target core.Preset
	err := d.mutateSessionUI(convID, func(ui *core.SessionUIState, snap *core.HudSnapshot) {
		cur := ui.ActivePreset
		if cur == "" && snap != nil && snap.Config.Preset != "" {
			cur = snap.Config.Preset
		}
		if cur == "" {
			cur = core.PresetStandard
		}
		switch sub[0] {
		case "next":
			target = core.NextPreset(cur)
		case "set":
			name := ""
			if len(sub) > 1 {
				name = sub[1]
			}
			target = core.NormalizePreset(name)
		default:
			target = core.NormalizePreset(sub[0])
		}
		ui.ActivePreset = target
		d.setToast(ui, fmt.Sprintf("Preset: %s", target))
		if snap != nil {
			snap.Config = core.ApplyPreset(snap.Config, target)
		}
	})
	if err != nil {
		return res, err
	}
	res.Handled = true
	res.ActivePreset = target
	res.Toast = fmt.Sprintf("Preset: %s", target)
	return res, nil
}

func (d *Dispatcher) handleTheme(res Result, convID string, sub []string) (Result, error) {
	if len(sub) == 0 {
		return res, errors.New("actions: missing theme action")
	}
	var target string
	err := d.mutateSessionUI(convID, func(ui *core.SessionUIState, snap *core.HudSnapshot) {
		cur := ui.ActiveTheme
		if cur == "" && snap != nil && snap.Config.Theme != "" {
			cur = snap.Config.Theme
		}
		if cur == "" {
			cur = core.BuiltInThemes[0]
		}
		switch sub[0] {
		case "next":
			target = core.NextTheme(cur)
		case "set":
			if len(sub) > 1 {
				target = normalizeTheme(sub[1])
			} else {
				target = core.BuiltInThemes[0]
			}
		default:
			target = normalizeTheme(sub[0])
		}
		ui.ActiveTheme = target
		d.setToast(ui, fmt.Sprintf("Theme: %s", target))
		if snap != nil {
			snap.Config.Theme = target
		}
	})
	if err != nil {
		return res, err
	}
	res.Handled = true
	res.ActiveTheme = target
	res.Toast = fmt.Sprintf("Theme: %s", target)
	return res, nil
}

func (d *Dispatcher) handleLanguage(res Result, convID string, sub []string) (Result, error) {
	if len(sub) == 0 {
		return res, errors.New("actions: missing language action")
	}
	var target string
	var persistErr error
	err := d.mutateSessionUI(convID, func(ui *core.SessionUIState, snap *core.HudSnapshot) {
		cur := ui.ActiveLanguage
		if cur == "" && snap != nil && snap.Config.Language != "" {
			cur = snap.Config.Language
		}
		if cur == "" {
			cur = readPersistedUserLanguage()
		}
		cur = core.NormalizeLanguage(cur)

		switch strings.ToLower(strings.TrimSpace(sub[0])) {
		case "next":
			target = core.NextLanguage(cur)
		case "set":
			if len(sub) > 1 {
				target = core.NormalizeLanguage(sub[1])
			} else {
				target = "en"
			}
		default:
			target = core.NormalizeLanguage(sub[0])
		}
		ui.ActiveLanguage = target
		d.setToast(ui, fmt.Sprintf("Language: %s", target))
		if snap != nil {
			snap.Config.Language = target
		}
		persistErr = persistUserConfigLanguage(target)
	})
	if err != nil {
		return res, err
	}
	if persistErr != nil {
		return res, persistErr
	}
	res.Handled = true
	res.ActiveLanguage = target
	res.Toast = fmt.Sprintf("Language: %s", target)
	return res, nil
}

func readPersistedUserLanguage() string {
	var raw map[string]any
	if err := core.ReadJSONSafe(core.PrimaryUserConfigPath(), &raw); err == nil && raw != nil {
		if v, ok := raw["language"].(string); ok && strings.TrimSpace(v) != "" {
			return core.NormalizeLanguage(v)
		}
	}
	return "en"
}

func persistUserConfigLanguage(lang string) error {
	cfgPath := core.PrimaryUserConfigPath()
	raw := make(map[string]any)
	if err := core.ReadJSONSafe(cfgPath, &raw); err != nil || raw == nil {
		raw = make(map[string]any)
	}
	raw["language"] = core.NormalizeLanguage(lang)
	return core.WriteJSONAtomic(cfgPath, raw)
}

func (d *Dispatcher) handleDrawer(res Result, convID string, sub []string) (Result, error) {
	if len(sub) == 0 {
		return res, errors.New("actions: missing drawer action")
	}

	var prevDrawer, nextDrawer core.DrawerKind
	err := d.mutateSessionUI(convID, func(ui *core.SessionUIState, _ *core.HudSnapshot) {
		prevDrawer = normalizeDrawer(string(ui.OpenDrawer))
		switch sub[0] {
		case "close", "none":
			nextDrawer = core.DrawerNone
		case "toggle":
			rawKind := "context"
			if len(sub) > 1 {
				rawKind = sub[1]
			}
			requested := normalizeDrawer(rawKind)
			if requested == core.DrawerNone || prevDrawer == requested {
				nextDrawer = core.DrawerNone
			} else {
				nextDrawer = requested
			}
		default:
			// Shorthand `agy-hud://drawer/<kind>` toggles `<kind>`.
			requested := normalizeDrawer(sub[0])
			if requested == core.DrawerNone || prevDrawer == requested {
				nextDrawer = core.DrawerNone
			} else {
				nextDrawer = requested
			}
		}
		ui.OpenDrawer = nextDrawer
	})
	if err != nil {
		return res, err
	}
	res.Handled = true
	res.OpenDrawer = nextDrawer
	res.DrawerChanged = prevDrawer != nextDrawer
	return res, nil
}

func (d *Dispatcher) handleClip(res Result, convID string, sub []string) (Result, error) {
	if len(sub) == 0 {
		return res, errors.New("actions: missing clip action")
	}

	var toast string
	switch sub[0] {
	case "clear":
		if d.Deps.ClearClipboard != nil {
			if err := d.Deps.ClearClipboard(); err != nil {
				return res, err
			}
		} else {
			// Fallback: update cached clipboard state & clear image from snapshot cache.
			clip, ok := core.ReadJSONOptional(core.ClipboardCachePath(), core.ClipboardMedia{})
			if ok {
				clip.HasImage = false
				clip.Bytes = 0
				clip.EstTokens = 0
				_ = core.WriteJSONAtomic(core.ClipboardCachePath(), clip)
			}
		}
		toast = "Cleared clipboard image [×]"
		_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, snap *core.HudSnapshot) {
			d.setToast(ui, toast)
			if snap != nil && snap.Clipboard != nil {
				snap.Clipboard.HasImage = false
			}
		})

	case "optimize":
		if d.Deps.OptimizeClipboard != nil {
			if err := d.Deps.OptimizeClipboard(1280); err != nil {
				return res, err
			}
		}
		toast = "Optimized clipboard image (≤1280px)"
		_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, _ *core.HudSnapshot) {
			d.setToast(ui, toast)
		})

	case "preview":
		if d.Deps.PreviewClipboard != nil {
			if err := d.Deps.PreviewClipboard(); err != nil {
				return res, err
			}
			toast = "Opened clipboard preview"
			res.RefocusNeeded = false
			_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, _ *core.HudSnapshot) {
				d.setToast(ui, toast)
			})
		} else {
			// 100% in-TUI fallback: open DrawerMedia with clipboard preview selected (NEVER external `open`).
			var prevDrawer, nextDrawer core.DrawerKind
			_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, _ *core.HudSnapshot) {
				prevDrawer = normalizeDrawer(string(ui.OpenDrawer))
				if prevDrawer == core.DrawerMedia && ui.PreviewMediaID == "clipboard" {
					nextDrawer = core.DrawerNone
					ui.PreviewMediaID = ""
				} else {
					nextDrawer = core.DrawerMedia
					ui.PreviewMediaID = "clipboard"
				}
				ui.OpenDrawer = nextDrawer
				d.setToast(ui, "Media preview in TUI")
			})
			toast = "Media preview in TUI"
			res.OpenDrawer = nextDrawer
			res.DrawerChanged = prevDrawer != nextDrawer
			res.RefocusNeeded = true
		}

	default:
		return res, fmt.Errorf("actions: unknown clip action %q", sub[0])
	}

	res.Handled = true
	res.Toast = toast
	return res, nil
}

func (d *Dispatcher) handleStage(res Result, convID string, sub []string, q url.Values) (Result, error) {
	if len(sub) == 0 {
		return res, errors.New("actions: missing stage action")
	}

	var toast string
	switch sub[0] {
	case "add-screenshot":
		rawPath := strings.TrimSpace(q.Get("path"))
		if rawPath == "" {
			return res, errors.New("actions: stage/add-screenshot missing path query parameter")
		}
		cleanShot, verr := validateRegularImagePath(rawPath)
		if verr != nil {
			return res, verr
		}
		if d.Deps.StageScreenshot != nil {
			if _, err := d.Deps.StageScreenshot(convID, cleanShot); err != nil {
				return res, err
			}
		} else {
			if err := fallbackStageScreenshot(convID, cleanShot, d.now()); err != nil {
				return res, err
			}
		}
		toast = fmt.Sprintf("Staged %s", filepath.Base(cleanShot))
		_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, snap *core.HudSnapshot) {
			d.setToast(ui, toast)
			if snap != nil {
				snap.StagedMedia = loadStagedItems(convID)
			}
		})

	case "rm":
		if len(sub) < 2 || strings.TrimSpace(sub[1]) == "" {
			return res, errors.New("actions: stage/rm missing attachment id")
		}
		targetID := strings.TrimSpace(sub[1])
		if d.Deps.RemoveStaged != nil {
			if err := d.Deps.RemoveStaged(convID, targetID); err != nil {
				return res, err
			}
		} else {
			if err := fallbackRemoveStaged(convID, targetID); err != nil {
				return res, err
			}
		}
		toast = fmt.Sprintf("Removed attachment %s [×]", targetID)
		_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, snap *core.HudSnapshot) {
			d.setToast(ui, toast)
			if snap != nil {
				snap.StagedMedia = loadStagedItems(convID)
			}
		})

	case "pin", "unpin":
		if len(sub) < 2 || strings.TrimSpace(sub[1]) == "" {
			return res, errors.New("actions: stage/pin missing attachment id")
		}
		targetID := strings.TrimSpace(sub[1])
		var (
			item *core.StagedMediaItem
			err  error
		)
		if d.Deps.TogglePinStaged != nil {
			item, err = d.Deps.TogglePinStaged(convID, targetID)
		} else {
			item, err = fallbackTogglePinStaged(convID, targetID)
		}
		if err != nil {
			return res, err
		}
		label := targetID
		if item != nil && strings.TrimSpace(item.Name) != "" {
			label = item.Name
		}
		if item != nil && item.Pinned {
			toast = fmt.Sprintf("Pinned %s", label)
		} else {
			toast = fmt.Sprintf("Unpinned %s", label)
		}
		_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, snap *core.HudSnapshot) {
			d.setToast(ui, toast)
			if snap != nil {
				snap.StagedMedia = loadStagedItems(convID)
			}
		})

	case "clear", "clean":
		if d.Deps.ClearStaged != nil {
			if err := d.Deps.ClearStaged(convID); err != nil {
				return res, err
			}
		} else {
			if err := fallbackClearStaged(convID); err != nil {
				return res, err
			}
		}
		toast = "Cleared staged attachments"
		_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, snap *core.HudSnapshot) {
			d.setToast(ui, toast)
			if snap != nil {
				snap.StagedMedia = loadStagedItems(convID)
			}
		})

	default:
		return res, fmt.Errorf("actions: unknown stage action %q", sub[0])
	}

	res.Handled = true
	res.Toast = toast
	return res, nil
}

func (d *Dispatcher) handleMedia(res Result, convID string, sub []string, q url.Values) (Result, error) {
	if len(sub) == 0 {
		return res, errors.New("actions: missing media action")
	}

	switch sub[0] {
	case "viewer", "view":
		targetID := strings.TrimSpace(strings.Join(sub[1:], "/"))
		if targetID == "" && q != nil {
			targetID = firstNonEmpty(q.Get("id"), q.Get("item"))
		}
		if d.Deps.PaneCtl != nil && strings.TrimSpace(d.Deps.BinPath) != "" && d.Deps.PaneCtl.Detect().Kind != term.MuxNone {
			args := []string{"media", "view", "--session", convID}
			if targetID != "" {
				args = append(args, "--item", targetID)
			}
			if err := d.Deps.PaneCtl.OpenPopup(d.Deps.BinPath, args...); err == nil {
				toast := "Opened image viewer"
				_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, _ *core.HudSnapshot) {
					d.setToast(ui, toast)
				})
				res.Handled = true
				res.RefocusNeeded = false
				res.Toast = toast
				return res, nil
			}
		}
		var prevDrawer core.DrawerKind
		err := d.mutateSessionUI(convID, func(ui *core.SessionUIState, _ *core.HudSnapshot) {
			prevDrawer = normalizeDrawer(string(ui.OpenDrawer))
			ui.OpenDrawer = core.DrawerMedia
			ui.PreviewMediaID = targetID
			d.setToast(ui, "Opened Media Inspector")
		})
		if err != nil {
			return res, err
		}
		res.Handled = true
		res.OpenDrawer = core.DrawerMedia
		res.DrawerChanged = prevDrawer != core.DrawerMedia
		res.RefocusNeeded = true
		res.Toast = "Opened Media Inspector"
		return res, nil

	case "preview":
		targetID := strings.TrimSpace(strings.Join(sub[1:], "/"))
		var prevDrawer, nextDrawer core.DrawerKind
		err := d.mutateSessionUI(convID, func(ui *core.SessionUIState, _ *core.HudSnapshot) {
			prevDrawer = normalizeDrawer(string(ui.OpenDrawer))
			if prevDrawer == core.DrawerMedia && targetID != "" && ui.PreviewMediaID == targetID {
				nextDrawer = core.DrawerNone
				ui.PreviewMediaID = ""
			} else {
				nextDrawer = core.DrawerMedia
				ui.PreviewMediaID = targetID
			}
			ui.OpenDrawer = nextDrawer
		})
		if err != nil {
			return res, err
		}
		res.Handled = true
		res.OpenDrawer = nextDrawer
		res.DrawerChanged = prevDrawer != nextDrawer
		res.RefocusNeeded = true
		return res, nil

	case "rm":
		targetID := strings.TrimSpace(strings.Join(sub[1:], "/"))
		if targetID == "" {
			return res, errors.New("actions: media/rm missing media id")
		}
		if d.Deps.DeleteSessionMedia != nil {
			if err := d.Deps.DeleteSessionMedia(convID, targetID); err != nil {
				return res, err
			}
		} else {
			if err := fallbackDeleteSessionMedia(convID, targetID); err != nil {
				return res, err
			}
		}
		toast := "Deleted image [×]"
		trimmedName := strings.TrimPrefix(targetID, "up-")
		_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, snap *core.HudSnapshot) {
			if ui.PreviewMediaID == targetID || ui.PreviewMediaID == trimmedName {
				ui.PreviewMediaID = ""
			}
			d.setToast(ui, toast)
			if snap != nil {
				kept := snap.SessionMedia[:0]
				for _, m := range snap.SessionMedia {
					if m.ID == targetID || m.Name == targetID || (trimmedName != "" && m.Name == trimmedName) || m.Path == targetID {
						continue
					}
					kept = append(kept, m)
				}
				snap.SessionMedia = kept
				snap.StagedMedia = loadStagedItems(convID)
			}
		})
		res.Handled = true
		res.Toast = toast
		return res, nil

	case "clear", "clean":
		if d.Deps.ClearSessionMedia != nil {
			if err := d.Deps.ClearSessionMedia(convID); err != nil {
				return res, err
			}
		} else {
			if err := fallbackClearSessionMedia(convID); err != nil {
				return res, err
			}
		}
		toast := "Cleared pasted images"
		_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, snap *core.HudSnapshot) {
			ui.PreviewMediaID = ""
			d.setToast(ui, toast)
			if snap != nil {
				kept := snap.SessionMedia[:0]
				for _, m := range snap.SessionMedia {
					if m.Source == "pasted" || m.Source == "uploaded" || strings.HasPrefix(m.ID, "up-") {
						continue
					}
					kept = append(kept, m)
				}
				snap.SessionMedia = kept
			}
		})
		res.Handled = true
		res.Toast = toast
		return res, nil

	default:
		return res, fmt.Errorf("actions: unknown media action %q", sub[0])
	}
}

func fallbackDeleteSessionMedia(convID, targetID string) error {
	uploadedDir := filepath.Clean(filepath.Join(core.BrainDir(convID), ".user_uploaded"))
	var candidates []string

	if strings.HasPrefix(targetID, "up-") {
		fname := strings.TrimPrefix(targetID, "up-")
		if fname != "" && fname != "." && fname != ".." && !strings.ContainsAny(fname, `/\`) && filepath.Base(fname) == fname {
			candidates = append(candidates, filepath.Join(uploadedDir, fname))
		}
	} else if !strings.ContainsAny(targetID, `/\`) && targetID != "." && targetID != ".." {
		candidates = append(candidates, filepath.Join(uploadedDir, targetID))
	}

	var snap core.HudSnapshot
	if err := core.ReadJSONSafe(core.SnapshotCachePath(convID), &snap); err == nil {
		for _, m := range snap.SessionMedia {
			if (m.ID == targetID || m.Name == targetID || m.Path == targetID) && m.Path != "" {
				candidates = append(candidates, m.Path)
			}
		}
	}

	for _, cand := range candidates {
		if safeRemoveInsideDirStrict(uploadedDir, cand) {
			return nil
		}
	}
	if err := fallbackRemoveStaged(convID, targetID); err == nil {
		return nil
	}
	return fmt.Errorf("actions: session media %q not found in %s", targetID, uploadedDir)
}

func fallbackClearSessionMedia(convID string) error {
	uploadedDir := filepath.Clean(filepath.Join(core.BrainDir(convID), ".user_uploaded"))
	entries, err := os.ReadDir(uploadedDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, ent := range entries {
		if ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
			continue
		}
		_ = safeRemoveInsideDirStrict(uploadedDir, filepath.Join(uploadedDir, ent.Name()))
	}
	return nil
}

func safeRemoveInsideDirStrict(rootDir, targetPath string) bool {
	if rootDir == "" || targetPath == "" {
		return false
	}
	evalRoot, err := filepath.EvalSymlinks(filepath.Clean(rootDir))
	if err != nil {
		return false
	}
	cleanTarget := filepath.Clean(targetPath)
	base := filepath.Base(cleanTarget)
	if base == "" || base == "." || base == ".." || base == string(filepath.Separator) {
		return false
	}
	evalParent, err := filepath.EvalSymlinks(filepath.Dir(cleanTarget))
	if err != nil {
		return false
	}
	candidate := filepath.Join(evalParent, base)
	rel, err := filepath.Rel(evalRoot, candidate)
	if err != nil || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	info, lerr := os.Lstat(candidate)
	if lerr != nil || info.IsDir() {
		return false
	}
	return os.Remove(candidate) == nil
}

func (d *Dispatcher) handleCheckpoint(res Result, convID string, sub []string) (Result, error) {
	if len(sub) < 2 || sub[0] != "undo" {
		return res, errors.New("actions: expected checkpoint/undo/<turn>")
	}
	turn, err := strconv.Atoi(strings.TrimSpace(sub[1]))
	if err != nil || turn < 0 {
		return res, fmt.Errorf("actions: invalid checkpoint turn %q", sub[1])
	}

	projectDir := resolveProjectDir(convID)
	if d.Deps.RestoreCheckpoint != nil {
		if err := d.Deps.RestoreCheckpoint(convID, projectDir, turn); err != nil {
			return res, err
		}
	}

	toast := fmt.Sprintf("Restored checkpoint #%d", turn)
	_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, _ *core.HudSnapshot) {
		d.setToast(ui, toast)
	})
	res.Handled = true
	res.Toast = toast
	return res, nil
}

func (d *Dispatcher) handleStash(res Result, convID string, sub []string) (Result, error) {
	if len(sub) < 2 {
		return res, errors.New("actions: expected stash/pop/<id> or stash/rm/<id>")
	}
	stashID := strings.TrimSpace(sub[1])
	if stashID == "" {
		return res, errors.New("actions: empty stash id")
	}

	var toast string
	switch sub[0] {
	case "pop":
		if d.Deps.PopStash != nil {
			if _, err := d.Deps.PopStash(stashID, convID); err != nil {
				return res, err
			}
		} else {
			entry, err := fallbackPopStash(stashID, convID)
			if err != nil {
				return res, err
			}
			if entry.Text != "" {
				_ = d.copyText(entry.Text)
			}
		}
		toast = fmt.Sprintf("Popped stash %s", stashID)

	case "rm":
		if d.Deps.RemoveStash != nil {
			if err := d.Deps.RemoveStash(stashID); err != nil {
				return res, err
			}
		} else {
			if err := fallbackRemoveStash(stashID); err != nil {
				return res, err
			}
		}
		toast = fmt.Sprintf("Deleted stash %s", stashID)

	default:
		return res, fmt.Errorf("actions: unknown stash action %q", sub[0])
	}

	_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, snap *core.HudSnapshot) {
		d.setToast(ui, toast)
		if snap != nil {
			snap.Stashes = loadStashes()
			snap.StagedMedia = loadStagedItems(convID)
		}
	})
	res.Handled = true
	res.Toast = toast
	return res, nil
}

// ParseDashboardTab maps a dashboard tab identifier ("1".."4", "swarm", "quota", "media", "studio", ...)
// to its 1-based tab number (1..4), returning 0 when unspecified or unrecognized.
func ParseDashboardTab(raw string) int {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "swarm", "sessions", "overview", "agents":
		return 1
	case "2", "context", "quota", "usage", "xray":
		return 2
	case "3", "media", "img", "images", "gallery", "git", "stash", "checkpoints", "undo":
		return 3
	case "4", "studio", "theme", "themes", "settings", "lang", "language":
		return 4
	default:
		return 0
	}
}

func dashboardTabFallbackDrawer(raw string) core.DrawerKind {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "swarm", "sessions", "overview", "agents":
		return core.DrawerAgents
	case "2", "quota", "usage":
		return core.DrawerQuota
	case "context", "xray":
		return core.DrawerContext
	case "3", "media", "img", "images", "gallery":
		return core.DrawerMedia
	case "git":
		return core.DrawerGit
	case "stash", "checkpoints", "undo":
		return core.DrawerCheckpoints
	case "4", "studio", "theme", "themes", "settings", "lang", "language":
		return core.DrawerTheme
	default:
		return core.DrawerNone
	}
}

func (d *Dispatcher) handleDashboard(res Result, convID string, sub []string, q url.Values) (Result, error) {
	if len(sub) > 0 && sub[0] != "open" {
		return res, fmt.Errorf("actions: unknown dashboard action %q", sub[0])
	}
	rawTab := ""
	if len(sub) > 1 {
		rawTab = strings.TrimSpace(sub[1])
	}
	if rawTab == "" && q != nil {
		rawTab = strings.TrimSpace(q.Get("tab"))
	}
	tabNum := ParseDashboardTab(rawTab)
	if tabNum > 0 {
		res.DashboardTab = tabNum
	}

	openedPopup := false
	if d.Deps.OpenDashboard != nil {
		if err := d.Deps.OpenDashboard(convID); err == nil {
			openedPopup = true
		}
	} else {
		ctl := d.Deps.PaneCtl
		if ctl == nil {
			ctl = term.DefaultPaneController()
		}
		if ctl.Detect().Kind != term.MuxNone {
			args := []string{"dashboard", "--session", convID}
			if tabNum >= 1 && tabNum <= 4 {
				args = append(args, "--tab", strconv.Itoa(tabNum))
			}
			if err := ctl.OpenPopup(d.Deps.BinPath, args...); err == nil {
				openedPopup = true
			}
		}
	}
	if openedPopup {
		res.RefocusNeeded = false
		toast := "Opened HUD Dashboard"
		_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, _ *core.HudSnapshot) {
			d.setToast(ui, toast)
		})
		res.Handled = true
		res.Toast = toast
		return res, nil
	}

	// Standalone unwrapped fallback (MuxNone or OpenPopup error):
	// cleanly toggle the matching in-TUI Inspector Drawer instead of failing.
	targetDrawer := dashboardTabFallbackDrawer(rawTab)
	var prevDrawer, nextDrawer core.DrawerKind
	var toast string
	err := d.mutateSessionUI(convID, func(ui *core.SessionUIState, _ *core.HudSnapshot) {
		prevDrawer = normalizeDrawer(string(ui.OpenDrawer))
		if targetDrawer != core.DrawerNone {
			if prevDrawer == targetDrawer {
				nextDrawer = core.DrawerNone
				toast = "Closed Inspector"
			} else {
				nextDrawer = targetDrawer
				if targetDrawer == core.DrawerMedia {
					toast = "Opened Media Inspector"
				} else if targetDrawer == core.DrawerQuota {
					toast = "Opened Usage Inspector"
				} else {
					toast = "Opened Inspector"
				}
			}
		} else if prevDrawer == core.DrawerNone {
			nextDrawer = core.DrawerQuota
			toast = "Opened Usage Inspector"
		} else {
			nextDrawer = core.DrawerNone
			toast = "Closed Inspector"
		}
		ui.OpenDrawer = nextDrawer
		d.setToast(ui, toast)
	})
	if err != nil {
		return res, err
	}
	res.Handled = true
	res.OpenDrawer = nextDrawer
	res.DrawerChanged = prevDrawer != nextDrawer
	res.RefocusNeeded = true
	res.Toast = toast
	return res, nil
}

func (d *Dispatcher) handleCopy(res Result, convID string, q url.Values) (Result, error) {
	text := q.Get("text")
	if err := d.copyText(text); err != nil {
		return res, err
	}
	preview := strings.TrimSpace(text)
	if len(preview) > 28 {
		preview = preview[:25] + "..."
	}
	toast := "Copied to clipboard"
	if preview != "" {
		toast = fmt.Sprintf("Copied: %s", preview)
	}
	_ = d.mutateSessionUI(convID, func(ui *core.SessionUIState, _ *core.HudSnapshot) {
		d.setToast(ui, toast)
	})
	res.Handled = true
	res.Toast = toast
	return res, nil
}

func (d *Dispatcher) copyText(text string) error {
	if d.Deps.CopyText != nil {
		return d.Deps.CopyText(text)
	}
	return term.CopyToClipboard(text, d.Deps.TTYOut)
}

func (d *Dispatcher) openExternal(uri string) error {
	if strings.ContainsAny(uri, "\x00\r\n") || strings.HasPrefix(uri, "-") {
		return errors.New("actions: unsafe external URI")
	}
	u, err := url.Parse(uri)
	if err != nil {
		return fmt.Errorf("actions: invalid external URI: %w", err)
	}
	switch strings.ToLower(strings.TrimSpace(u.Scheme)) {
	case "cursor", "vscode", "vscode-insiders", "zed", "idea", "jetbrains", "file", "http", "https":
	default:
		return fmt.Errorf("actions: disallowed external scheme %q", u.Scheme)
	}

	if d.Deps.OpenExternalURI != nil {
		return d.Deps.OpenExternalURI(uri)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "open", uri)
	case "windows":
		cmd = exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", uri)
	default:
		cmd = exec.CommandContext(ctx, "xdg-open", uri)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return err
	}
	// Reap child process asynchronously and keep context alive until completion or timeout.
	go func() {
		defer cancel()
		_ = cmd.Wait()
	}()
	return nil
}

func (d *Dispatcher) setToast(ui *core.SessionUIState, msg string) {
	now := d.now()
	exp := now.Add(DefaultToastTTL)
	ui.ToastMessage = msg
	ui.ToastExpiresAt = &exp
}

func (d *Dispatcher) mutateSessionUI(convID string, fn func(ui *core.SessionUIState, snap *core.HudSnapshot)) error {
	statePath := core.SessionStatePath(convID)
	ui, _ := core.ReadJSONOptional(statePath, core.SessionUIState{})
	ui.ConversationID = convID

	snapPath := core.SnapshotCachePath(convID)
	var snapPtr *core.HudSnapshot
	var snap core.HudSnapshot
	if err := core.ReadJSONSafe(snapPath, &snap); err == nil {
		snapPtr = &snap
	}

	fn(&ui, snapPtr)
	ui.UpdatedAt = d.now()

	if err := core.WriteJSONAtomic(statePath, ui); err != nil {
		return err
	}
	if snapPtr != nil {
		snapPtr.UI = ui
		_ = core.WriteJSONCompactAtomic(snapPath, snapPtr)
	}
	if !d.Deps.DisableSIGWINCH {
		notifyHostPID(ui.HostPID)
	}
	return nil
}

// BuildEditorURI constructs an IDE deep-link (`cursor://`, `vscode://`, `zed://`, `idea://`, `file://`)
// for opening filePath at an optional 1-based line number.
func BuildEditorURI(preferredEditor, filePath string, line int) string {
	filePath = strings.TrimSpace(filePath)
	if filePath == "" {
		return ""
	}
	abs, err := filepath.Abs(core.ExpandHome(filePath))
	if err == nil {
		filePath = abs
	}
	slashPath := filepath.ToSlash(filePath)
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}

	editor := strings.ToLower(strings.TrimSpace(preferredEditor))
	if editor == "" || editor == "auto" {
		editor = detectEditorFromEnv()
	}

	lineSuffix := ""
	if line > 0 {
		lineSuffix = ":" + strconv.Itoa(line)
	}

	switch editor {
	case "cursor":
		return (&url.URL{Scheme: "cursor", Host: "file", Path: slashPath + lineSuffix}).String()
	case "vscode", "code":
		return (&url.URL{Scheme: "vscode", Host: "file", Path: slashPath + lineSuffix}).String()
	case "zed":
		return (&url.URL{Scheme: "zed", Host: "file", Path: slashPath + lineSuffix}).String()
	case "idea", "jetbrains":
		if line > 0 {
			return fmt.Sprintf("idea://open?file=%s&line=%d", url.QueryEscape(filePath), line)
		}
		return "idea://open?file=" + url.QueryEscape(filePath)
	default:
		return (&url.URL{Scheme: "file", Path: slashPath}).String()
	}
}

func validateRegularImagePath(rawPath string) (string, error) {
	if strings.ContainsAny(rawPath, "\x00\r\n") {
		return "", errors.New("actions: invalid image path")
	}
	clean := filepath.Clean(core.ExpandHome(rawPath))
	switch strings.ToLower(filepath.Ext(clean)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
	default:
		return "", fmt.Errorf("actions: unsupported image extension %q", filepath.Ext(clean))
	}
	info, err := os.Lstat(clean)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("actions: %q is not a regular image file", filepath.Base(clean))
	}
	return clean, nil
}

func detectEditorFromEnv() string {
	tp := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	switch {
	case strings.Contains(tp, "cursor") || os.Getenv("CURSOR_TRACE_ID") != "":
		return "cursor"
	case strings.Contains(tp, "vscode") || os.Getenv("VSCODE_IPC_HOOK_CLI") != "":
		return "vscode"
	case strings.Contains(tp, "zed") || os.Getenv("ZED_TERM") != "":
		return "zed"
	default:
		return "file"
	}
}

func normalizeTheme(raw string) string {
	clean := strings.ToLower(strings.TrimSpace(raw))
	if slices.Contains(core.BuiltInThemes, clean) {
		return clean
	}
	if clean != "" {
		return clean
	}
	return core.BuiltInThemes[0]
}

func normalizeDrawer(raw string) core.DrawerKind {
	clean := strings.ToLower(strings.TrimSpace(raw))
	switch clean {
	case "", "none", "close":
		return core.DrawerNone
	case "quota", "usage", "limits":
		return core.DrawerQuota
	case "context", "cost", "model", "tokens":
		return core.DrawerContext
	case "media", "img", "images", "attachments":
		return core.DrawerMedia
	case "git", "diff", "files":
		return core.DrawerGit
	case "agents", "swarm", "subagents":
		return core.DrawerAgents
	case "tools", "steps", "todos":
		return core.DrawerTools
	case "theme", "themes", "preset", "presets":
		return core.DrawerTheme
	case "checkpoints", "checkpoint", "undo", "rewind":
		return core.DrawerCheckpoints
	default:
		dk := core.DrawerKind(clean)
		if dk.IsValid() {
			return dk
		}
		return core.DrawerContext
	}
}

func resolveProjectDir(convID string) string {
	var snap core.HudSnapshot
	if err := core.ReadJSONSafe(core.SnapshotCachePath(convID), &snap); err == nil {
		if snap.Status != nil && snap.Status.EffectiveProjectDir() != "" {
			return snap.Status.EffectiveProjectDir()
		}
		if snap.Git.RepoRoot != "" {
			return snap.Git.RepoRoot
		}
	}
	wrapID := strings.TrimSpace(os.Getenv("AGY_HUD_WRAP_ID"))
	if wrapID != "" {
		if ptr, ok := core.ReadJSONOptional(core.WrapSessionPointerPath(wrapID), core.LatestSessionPointer{}); ok && strings.TrimSpace(ptr.ProjectDir) != "" {
			return ptr.ProjectDir
		}
	} else if !core.IsEphemeralSessionID(convID) {
		if ptr, ok := core.ReadJSONOptional(core.LatestSessionPointerPath(), core.LatestSessionPointer{}); ok && strings.TrimSpace(ptr.ProjectDir) != "" {
			return ptr.ProjectDir
		}
	}
	cwd, _ := os.Getwd()
	return cwd
}

// Standalone JSON manifest helpers (compatible with both raw slice JSON and {"items":[...]} envelopes).

type stagedManifestEnvelope struct {
	Items []core.StagedMediaItem `json:"items"`
}

func loadStagedItems(convID string) []core.StagedMediaItem {
	p := core.StagedManifestPath(convID)
	var raw json.RawMessage
	if err := core.ReadJSONSafe(p, &raw); err != nil || len(raw) == 0 {
		return nil
	}
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "[") {
		var items []core.StagedMediaItem
		_ = json.Unmarshal(raw, &items)
		return items
	}
	var env stagedManifestEnvelope
	if err := json.Unmarshal(raw, &env); err == nil {
		return env.Items
	}
	return nil
}

func saveStagedItems(convID string, items []core.StagedMediaItem) error {
	for i := range items {
		items[i].Index = i + 1
	}
	p := core.StagedManifestPath(convID)
	// Preserve envelope shape if an envelope was already used on disk.
	var raw json.RawMessage
	if err := core.ReadJSONSafe(p, &raw); err == nil {
		if strings.HasPrefix(strings.TrimSpace(string(raw)), "{") {
			return core.WriteJSONAtomic(p, stagedManifestEnvelope{Items: items})
		}
	}
	return core.WriteJSONAtomic(p, items)
}

func fallbackStageScreenshot(convID, srcPath string, now time.Time) error {
	cleanSrc := filepath.Clean(core.ExpandHome(srcPath))
	info, err := os.Stat(cleanSrc)
	if err != nil {
		return err
	}
	items := loadStagedItems(convID)
	id := fmt.Sprintf("img-%d", len(items)+1)
	items = append(items, core.StagedMediaItem{
		ID:        id,
		Index:     len(items) + 1,
		Name:      filepath.Base(cleanSrc),
		Path:      cleanSrc,
		Mime:      guessMime(cleanSrc),
		Bytes:     info.Size(),
		EstTokens: max(258, int(info.Size()/750)),
		Source:    "screenshot",
		CreatedAt: now,
	})
	return saveStagedItems(convID, items)
}

func fallbackRemoveStaged(convID, idOrIdx string) error {
	cleanKey := strings.TrimPrefix(strings.TrimSpace(idOrIdx), "#")
	items := loadStagedItems(convID)
	var kept []core.StagedMediaItem
	removed := false
	stagedDir := filepath.Clean(core.StagedMediaDir(convID))

	for _, it := range items {
		if !removed && (it.ID == idOrIdx || it.ID == cleanKey || strconv.Itoa(it.Index) == cleanKey || it.Name == idOrIdx) {
			removed = true
			if it.Path != "" {
				safeRemoveInStagedDir(stagedDir, it.Path)
			}
			continue
		}
		kept = append(kept, it)
	}
	if !removed {
		return fmt.Errorf("actions: staged attachment %q not found", idOrIdx)
	}
	return saveStagedItems(convID, kept)
}

func fallbackClearStaged(convID string) error {
	items := loadStagedItems(convID)
	var kept []core.StagedMediaItem
	stagedDir := filepath.Clean(core.StagedMediaDir(convID))
	for _, it := range items {
		if it.Pinned {
			kept = append(kept, it)
			continue
		}
		if it.Path != "" {
			safeRemoveInStagedDir(stagedDir, it.Path)
		}
	}
	return saveStagedItems(convID, kept)
}

func fallbackTogglePinStaged(convID, idOrIdx string) (*core.StagedMediaItem, error) {
	cleanKey := strings.TrimPrefix(strings.TrimSpace(idOrIdx), "#")
	items := loadStagedItems(convID)
	for i := range items {
		idx := items[i].Index
		if idx <= 0 {
			idx = i + 1
		}
		if items[i].ID == idOrIdx || items[i].ID == cleanKey || strconv.Itoa(idx) == cleanKey || items[i].Name == idOrIdx {
			items[i].Pinned = !items[i].Pinned
			if err := saveStagedItems(convID, items); err != nil {
				return nil, err
			}
			cp := items[i]
			return &cp, nil
		}
	}
	return nil, fmt.Errorf("actions: staged attachment %q not found", idOrIdx)
}

func safeRemoveInStagedDir(stagedDir, targetPath string) {
	if stagedDir == "" || targetPath == "" {
		return
	}
	evalRoot, err := filepath.EvalSymlinks(stagedDir)
	if err != nil {
		evalRoot = filepath.Clean(stagedDir)
	}
	cleanTarget := filepath.Clean(targetPath)
	evalParent, err := filepath.EvalSymlinks(filepath.Dir(cleanTarget))
	if err != nil {
		return
	}
	rel, err := filepath.Rel(evalRoot, evalParent)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return
	}
	safeLeaf := filepath.Join(evalParent, filepath.Base(cleanTarget))
	if info, lerr := os.Lstat(safeLeaf); lerr == nil && !info.IsDir() {
		_ = os.Remove(safeLeaf)
	}
}

type stashIndexEnvelope struct {
	Stashes []core.StashEntry `json:"stashes"`
}

func loadStashes() []core.StashEntry {
	p := core.StashesIndexPath()
	var raw json.RawMessage
	if err := core.ReadJSONSafe(p, &raw); err != nil || len(raw) == 0 {
		return nil
	}
	if strings.HasPrefix(strings.TrimSpace(string(raw)), "[") {
		var list []core.StashEntry
		_ = json.Unmarshal(raw, &list)
		return list
	}
	var env stashIndexEnvelope
	_ = json.Unmarshal(raw, &env)
	return env.Stashes
}

func saveStashes(list []core.StashEntry) error {
	p := core.StashesIndexPath()
	var raw json.RawMessage
	if err := core.ReadJSONSafe(p, &raw); err == nil {
		if strings.HasPrefix(strings.TrimSpace(string(raw)), "{") {
			return core.WriteJSONAtomic(p, stashIndexEnvelope{Stashes: list})
		}
	}
	return core.WriteJSONAtomic(p, list)
}

func fallbackPopStash(id, targetConvID string) (*core.StashEntry, error) {
	list := loadStashes()
	var found *core.StashEntry
	var kept []core.StashEntry
	for _, s := range list {
		if found == nil && s.ID == id {
			cp := s
			found = &cp
			continue
		}
		kept = append(kept, s)
	}
	if found == nil {
		return nil, fmt.Errorf("actions: stash %q not found", id)
	}
	if len(found.MediaItems) > 0 {
		staged := loadStagedItems(targetConvID)
		staged = append(staged, found.MediaItems...)
		_ = saveStagedItems(targetConvID, staged)
	}
	if err := saveStashes(kept); err != nil {
		return nil, err
	}
	return found, nil
}

func fallbackRemoveStash(id string) error {
	list := loadStashes()
	var kept []core.StashEntry
	removed := false
	for _, s := range list {
		if !removed && s.ID == id {
			removed = true
			continue
		}
		kept = append(kept, s)
	}
	if !removed {
		return fmt.Errorf("actions: stash %q not found", id)
	}
	return saveStashes(kept)
}

func guessMime(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	default:
		return "image/png"
	}
}

func splitNonEmpty(s string) []string {
	raw := strings.Split(s, "/")
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}
