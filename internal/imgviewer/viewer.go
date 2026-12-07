package imgviewer

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/redpeak5421/antigravity-hud/internal/actions"
	"github.com/redpeak5421/antigravity-hud/internal/config"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/i18n"
	"github.com/redpeak5421/antigravity-hud/internal/media"
	"github.com/redpeak5421/antigravity-hud/internal/telemetry"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

// Options configures the dedicated high-clarity TUI Image Preview Sub-Window.
type Options struct {
	SessionID       string
	InitialTargetID string // matches "#1", "1", item ID, filename, or "clipboard"
	Protocol        string // "" / "auto" | "kitty" | "iterm2" | "halfblock"
	Dump            bool
	Width           int
	Height          int
	ActionDeps      actions.ActionDeps
	In              io.Reader
	Out             io.Writer
}

// ViewerItem represents one staged or clipboard image displayed in the preview sub-window.
type ViewerItem struct {
	Kind      string // "staged" | "clipboard"
	ID        string
	Index     int
	Name      string
	Path      string
	Mime      string
	Source    string
	Width     int
	Height    int
	Bytes     int64
	EstTokens int
	Pinned    bool
}

// GraphicsOverlay describes a terminal-native pixel placement overlaid on the canvas.
type GraphicsOverlay struct {
	Protocol      string // "" | "kitty" | "iterm2" | "halfblock"
	TopRow        int    // 1-based terminal row
	LeftCol       int    // 1-based terminal col
	PlacementKey  string
	EscapePayload string
}

// FrameResult holds the rendered UI chrome lines/rects alongside any native pixel overlay.
type FrameResult struct {
	Output     core.RenderOutput
	Overlay    GraphicsOverlay
	WindowRect core.Rect
	CanvasTopY int // 0-based inclusive terminal row of canvas start
	CanvasBotY int // 0-based inclusive terminal row of canvas end
}

type placementCacheKey struct {
	path          string
	mtimeUnixNano int64
	size          int64
	protocol      string
	canvasCols    int
	canvasRows    int
	cellPxW10     int
	cellPxH10     int
	zoom100       int
	panX100       int
	panY100       int
}

const (
	panStep          = 0.25
	maxPlacementCache = 64
)

var zoomSteps = []float64{1.0, 1.5, 2.0, 3.0, 4.0}

// State holds the interactive model and placement cache of the image preview sub-window.
type State struct {
	Opts          Options
	SessionID     string
	Config        core.Config
	UI            core.SessionUIState
	Items         []ViewerItem
	Selected      int
	Zoom          float64
	PanX          float64
	PanY          float64
	ProtocolMode  string // "auto" | "kitty" | "iterm2" | "halfblock"
	HoveredID     string
	StatusMsg     string
	LastOutput    core.RenderOutput
	LastWinRect   core.Rect
	QuitRequested bool

	nativeProtocol string
	cache          map[placementCacheKey]*media.HiResPlacement
	clipTempPath   string
	initialized    bool
}

// NewState constructs and hydrates an interactive image viewer State from opts.
func NewState(opts Options) *State {
	var sid string
	if explicit := strings.TrimSpace(opts.SessionID); explicit != "" {
		sid = core.SanitizeID(explicit)
	} else {
		sid = actions.ResolveSessionID("")
	}

	protoMode := normalizeProtocolMode(opts.Protocol)
	nativeProto := ""
	if protoMode == "kitty" || protoMode == "iterm2" {
		nativeProto = protoMode
	}

	st := &State{
		Opts:           opts,
		SessionID:      sid,
		Zoom:           1.0,
		ProtocolMode:   protoMode,
		nativeProtocol: nativeProto,
		cache:          make(map[placementCacheKey]*media.HiResPlacement),
	}
	st.Reload()
	return st
}

// Close releases any temporary clipboard preview file created by this State.
func (s *State) Close() {
	s.removeClipTemp()
}

func (s *State) removeClipTemp() {
	if s == nil || s.clipTempPath == "" {
		return
	}
	oldPath := s.clipTempPath
	_ = os.Remove(oldPath)
	s.clipTempPath = ""
	for k := range s.cache {
		if k.path == oldPath {
			delete(s.cache, k)
		}
	}
}

// Reload refreshes configuration, localization/theme UI state, and staged/clipboard items.
func (s *State) Reload() {
	if s == nil {
		return
	}
	prevSelectedID := ""
	if s.initialized && s.Selected >= 0 && s.Selected < len(s.Items) {
		prevSelectedID = s.Items[s.Selected].ID
	}

	// Resolve projectDir from cached snapshot when available so project-local config applies.
	projDir := ""
	var snap core.HudSnapshot
	hasSnap := core.ReadJSONSafe(core.SnapshotCachePath(s.SessionID), &snap) == nil
	if hasSnap {
		if snap.Status != nil {
			projDir = strings.TrimSpace(snap.Status.EffectiveProjectDir())
		}
		if projDir == "" {
			projDir = strings.TrimSpace(snap.Git.RepoRoot)
		}
	}

	cfg := config.Load(projDir)

	var ui core.SessionUIState
	hasUI := core.ReadJSONSafe(core.SessionStatePath(s.SessionID), &ui) == nil
	if !hasUI && hasSnap {
		ui = snap.UI
	}
	if strings.TrimSpace(ui.ActiveTheme) != "" {
		cfg.Theme = strings.TrimSpace(ui.ActiveTheme)
	}
	cfg.Language = telemetry.ResolveEffectiveLanguage(cfg.Language, ui)

	s.Config = cfg
	s.UI = ui

	staged, _ := media.ListStaged(s.SessionID)
	items := make([]ViewerItem, 0, len(staged)+1)
	seenPaths := make(map[string]struct{}, len(staged)+1)

	for i, it := range staged {
		idx := it.Index
		if idx <= 0 {
			idx = i + 1
		}
		name := strings.TrimSpace(it.Name)
		if name == "" && it.Path != "" {
			name = filepath.Base(it.Path)
		}
		id := strings.TrimSpace(it.ID)
		if id == "" {
			id = strconv.Itoa(idx)
		}
		w, h, estTok := it.Width, it.Height, it.EstTokens
		sz := it.Bytes
		if it.Path != "" && (w <= 0 || h <= 0 || sz <= 0) {
			if info, serr := os.Stat(it.Path); serr == nil {
				if sz <= 0 {
					sz = info.Size()
				}
			}
			if w <= 0 || h <= 0 {
				if hdr, herr := media.InspectImageFile(it.Path); herr == nil {
					w, h = hdr.Width, hdr.Height
					if estTok <= 0 {
						estTok = hdr.EstTokens
					}
				}
			}
		}
		if norm := canonicalPath(it.Path); norm != "" {
			seenPaths[norm] = struct{}{}
		}
		items = append(items, ViewerItem{
			Kind:      "staged",
			ID:        id,
			Index:     idx,
			Name:      name,
			Path:      it.Path,
			Mime:      it.Mime,
			Source:    it.Source,
			Width:     w,
			Height:    h,
			Bytes:     sz,
			EstTokens: estTok,
			Pinned:    it.Pinned,
		})
	}

	s.removeClipTemp()
	if isClipboardTarget(s.Opts.InitialTargetID) {
		if clipItem, ok := s.loadClipboardItem(seenPaths); ok {
			clipItem.Index = len(items) + 1
			items = append(items, clipItem)
		}
	}

	s.Items = items

	if !s.initialized {
		s.initialized = true
		if len(s.Items) == 0 {
			s.Selected = 0
		} else if idx := matchTargetIndex(s.Items, s.Opts.InitialTargetID); idx >= 0 {
			s.Selected = idx
		} else {
			s.Selected = 0
		}
		return
	}

	if len(s.Items) == 0 {
		s.Selected = 0
		return
	}
	if prevSelectedID != "" {
		if idx := matchTargetIndex(s.Items, prevSelectedID); idx >= 0 {
			s.Selected = idx
			return
		}
	}
	if s.Selected < 0 {
		s.Selected = 0
	}
	if s.Selected >= len(s.Items) {
		s.Selected = len(s.Items) - 1
	}
}

func (s *State) loadClipboardItem(seenPaths map[string]struct{}) (ViewerItem, bool) {
	var clip *core.ClipboardMedia

	// Fast-path: honor clipboard cache directly when no mock override is active and the path exists.
	if strings.TrimSpace(os.Getenv("AGY_HUD_MOCK_CLIPBOARD")) == "" {
		var cached core.ClipboardMedia
		if core.ReadJSONSafe(core.ClipboardCachePath(), &cached) == nil && cached.HasImage && cached.Path != "" {
			if _, serr := os.Stat(cached.Path); serr == nil {
				clip = &cached
			}
		}
	}
	if clip == nil {
		if probed, err := media.ProbeClipboard(false); err == nil && probed != nil && probed.HasImage {
			clip = probed
		}
	}
	if clip == nil || !clip.HasImage {
		return ViewerItem{}, false
	}

	imgPath := strings.TrimSpace(clip.Path)
	if imgPath != "" {
		if _, err := os.Stat(imgPath); err != nil {
			imgPath = ""
		}
	}
	w, h, estTok, sz := clip.Width, clip.Height, clip.EstTokens, clip.Bytes
	mime := clip.Mime
	name := strings.TrimSpace(clip.Name)

	if imgPath == "" {
		if s.clipTempPath != "" {
			if _, err := os.Stat(s.clipTempPath); err == nil {
				imgPath = s.clipTempPath
			}
		}
		if imgPath == "" {
			raw, rawName, rawMime, err := media.ReadClipboardImageWithMeta()
			if err != nil || len(raw) == 0 {
				return ViewerItem{}, false
			}
			if rawName != "" && name == "" {
				name = rawName
			}
			if rawMime != "" && mime == "" {
				mime = rawMime
			}
			if hdr, herr := media.InspectImageBytes(raw); herr == nil {
				if w <= 0 || h <= 0 {
					w, h = hdr.Width, hdr.Height
				}
				if estTok <= 0 {
					estTok = hdr.EstTokens
				}
				if mime == "" {
					mime = hdr.Mime
				}
			}
			sz = int64(len(raw))
			ext := ".png"
			if mime == "image/jpeg" {
				ext = ".jpg"
			} else if mime == "image/gif" {
				ext = ".gif"
			}
			tf, terr := os.CreateTemp("", "agy-hud-clip-*"+ext)
			if terr != nil {
				return ViewerItem{}, false
			}
			_, werr := tf.Write(raw)
			cerr := tf.Close()
			if werr != nil || cerr != nil {
				_ = os.Remove(tf.Name())
				return ViewerItem{}, false
			}
			s.clipTempPath = tf.Name()
			imgPath = tf.Name()
		}
	}

	if norm := canonicalPath(imgPath); norm != "" {
		if _, dup := seenPaths[norm]; dup {
			if imgPath == s.clipTempPath {
				s.removeClipTemp()
			}
			return ViewerItem{}, false
		}
		seenPaths[norm] = struct{}{}
	}
	if name == "" {
		name = filepath.Base(imgPath)
	}
	if name == "" || name == "." {
		name = "clipboard.png"
	}
	if (w <= 0 || h <= 0) && imgPath != "" {
		if hdr, herr := media.InspectImageFile(imgPath); herr == nil {
			w, h = hdr.Width, hdr.Height
			if estTok <= 0 {
				estTok = hdr.EstTokens
			}
			if mime == "" {
				mime = hdr.Mime
			}
		}
	}
	if sz <= 0 && imgPath != "" {
		if info, serr := os.Stat(imgPath); serr == nil {
			sz = info.Size()
		}
	}

	return ViewerItem{
		Kind:      "clipboard",
		ID:        "clipboard",
		Name:      name,
		Path:      imgPath,
		Mime:      mime,
		Source:    "clipboard",
		Width:     w,
		Height:    h,
		Bytes:     sz,
		EstTokens: estTok,
	}, true
}

func (s *State) catalog() i18n.Catalog {
	return i18n.Lookup(s.Config.Language)
}

// EffectiveProtocol resolves the active rendering protocol ("kitty", "iterm2", or "halfblock").
func (s *State) EffectiveProtocol() string {
	if s == nil {
		return media.ResolvePreviewMode("auto")
	}
	return media.ResolvePreviewMode(s.ProtocolMode)
}

// HitTest returns the topmost clickable core.Rect containing 0-indexed cell (x, y).
func (s *State) HitTest(x, y int) (core.Rect, bool) {
	if s == nil {
		return core.Rect{}, false
	}
	for i := len(s.LastOutput.Rects) - 1; i >= 0; i-- {
		r := s.LastOutput.Rects[i]
		if r.ActionURI != "" && r.Contains(x, y) {
			return r, true
		}
	}
	return core.Rect{}, false
}

// StepEvent applies a keyboard or mouse InputEvent and reports whether a redraw is needed.
func (s *State) StepEvent(ev term.InputEvent) bool {
	if s == nil {
		return false
	}
	switch ev.Kind {
	case term.EventMouse:
		return s.handleMouse(ev.Mouse)
	case term.EventKey:
		return s.handleKey(ev.Key)
	default:
		return false
	}
}

func (s *State) handleMouse(m term.MouseEvent) bool {
	switch m.Action {
	case term.MouseActionMotion, term.MouseActionDrag:
		nextHover := ""
		if r, ok := s.HitTest(m.X, m.Y); ok {
			nextHover = r.ID
		}
		if nextHover != s.HoveredID {
			s.HoveredID = nextHover
			return true
		}
		return false

	case term.MouseActionWheelUp:
		if s.Zoom > 1.001 {
			if m.Shift {
				return s.panBy(-panStep, 0)
			}
			return s.panBy(0, -panStep)
		}
		return s.prevItem()

	case term.MouseActionWheelDown:
		if s.Zoom > 1.001 {
			if m.Shift {
				return s.panBy(panStep, 0)
			}
			return s.panBy(0, panStep)
		}
		return s.nextItem()

	case term.MouseActionWheelLeft:
		if s.Zoom > 1.001 {
			return s.panBy(-panStep, 0)
		}
		return s.prevItem()

	case term.MouseActionWheelRight:
		if s.Zoom > 1.001 {
			return s.panBy(panStep, 0)
		}
		return s.nextItem()

	case term.MouseActionPress:
		if m.Button != term.MouseButtonLeft {
			return false
		}
		if r, ok := s.HitTest(m.X, m.Y); ok && r.ActionURI != "" {
			return s.dispatchAction(r.ActionURI)
		}
		if s.LastWinRect.W > 0 && s.LastWinRect.H > 0 && !s.LastWinRect.Contains(m.X, m.Y) {
			s.QuitRequested = true
			return true
		}
		return false

	default:
		return false
	}
}

func (s *State) handleKey(k term.KeyEvent) bool {
	zoomed := s.Zoom > 1.001

	switch k.Code {
	case term.KeyEsc, term.KeyCtrlC, term.KeyEnter:
		s.QuitRequested = true
		return true
	case term.KeyDelete, term.KeyBackspace:
		return s.deleteSelected()
	case term.KeyTab:
		return s.nextItem()
	case term.KeyShiftTab:
		return s.prevItem()
	case term.KeyLeft:
		if zoomed {
			return s.panBy(-panStep, 0)
		}
		return s.prevItem()
	case term.KeyRight:
		if zoomed {
			return s.panBy(panStep, 0)
		}
		return s.nextItem()
	case term.KeyUp:
		if zoomed {
			return s.panBy(0, -panStep)
		}
		return s.prevItem()
	case term.KeyDown:
		if zoomed {
			return s.panBy(0, panStep)
		}
		return s.nextItem()
	case term.KeyRune:
		if k.Ctrl || k.Alt {
			return false
		}
		switch k.Rune {
		case 'q', 'Q':
			s.QuitRequested = true
			return true
		case '+', '=':
			return s.zoomIn()
		case '-', '_':
			return s.zoomOut()
		case '0', 'f', 'F':
			return s.zoomFit()
		case 'm', 'M':
			return s.toggleProtocolMode()
		case 'p', 'P':
			return s.togglePinSelected()
		case 'x', 'X':
			return s.deleteSelected()
		case '[':
			return s.prevItem()
		case ']':
			return s.nextItem()
		case 'w', 'W':
			if zoomed {
				return s.panBy(0, -panStep)
			}
			return false
		case 's', 'S':
			if zoomed {
				return s.panBy(0, panStep)
			}
			return false
		case 'a', 'A':
			if zoomed {
				return s.panBy(-panStep, 0)
			}
			return false
		case 'd', 'D':
			if zoomed {
				return s.panBy(panStep, 0)
			}
			return s.deleteSelected()
		case 'h', 'H':
			if zoomed {
				return s.panBy(-panStep, 0)
			}
			return s.prevItem()
		case 'l', 'L':
			if zoomed {
				return s.panBy(panStep, 0)
			}
			return s.nextItem()
		case 'k', 'K':
			if zoomed {
				return s.panBy(0, -panStep)
			}
			return s.prevItem()
		case 'j', 'J':
			if zoomed {
				return s.panBy(0, panStep)
			}
			return s.nextItem()
		case 'n', 'N':
			return s.nextItem()
		default:
			if k.Rune >= '1' && k.Rune <= '9' {
				return s.selectItem(int(k.Rune - '1'))
			}
		}
	}
	return false
}

func (s *State) dispatchAction(uri string) bool {
	switch {
	case uri == "viewer://close":
		s.QuitRequested = true
		return true
	case uri == "viewer://mode/toggle":
		return s.toggleProtocolMode()
	case uri == "viewer://nav/prev":
		return s.prevItem()
	case uri == "viewer://nav/next":
		return s.nextItem()
	case strings.HasPrefix(uri, "viewer://nav/select/"):
		raw := strings.TrimPrefix(uri, "viewer://nav/select/")
		if idx, err := strconv.Atoi(raw); err == nil {
			return s.selectItem(idx)
		}
		return false
	case uri == "viewer://zoom/in":
		return s.zoomIn()
	case uri == "viewer://zoom/out":
		return s.zoomOut()
	case uri == "viewer://zoom/fit":
		return s.zoomFit()
	case uri == "viewer://pan/left":
		return s.panBy(-panStep, 0)
	case uri == "viewer://pan/right":
		return s.panBy(panStep, 0)
	case uri == "viewer://pan/up":
		return s.panBy(0, -panStep)
	case uri == "viewer://pan/down":
		return s.panBy(0, panStep)
	case uri == "viewer://item/pin":
		return s.togglePinSelected()
	case uri == "viewer://item/delete":
		return s.deleteSelected()
	default:
		return false
	}
}

func (s *State) prevItem() bool {
	if len(s.Items) <= 1 {
		return false
	}
	s.Selected = (s.Selected - 1 + len(s.Items)) % len(s.Items)
	s.Zoom = 1.0
	s.PanX = 0
	s.PanY = 0
	s.StatusMsg = ""
	return true
}

func (s *State) nextItem() bool {
	if len(s.Items) <= 1 {
		return false
	}
	s.Selected = (s.Selected + 1) % len(s.Items)
	s.Zoom = 1.0
	s.PanX = 0
	s.PanY = 0
	s.StatusMsg = ""
	return true
}

func (s *State) selectItem(idx int) bool {
	if idx < 0 || idx >= len(s.Items) || idx == s.Selected {
		return false
	}
	s.Selected = idx
	s.Zoom = 1.0
	s.PanX = 0
	s.PanY = 0
	s.StatusMsg = ""
	return true
}

func (s *State) zoomIn() bool {
	if len(s.Items) == 0 {
		return false
	}
	for _, step := range zoomSteps {
		if step > s.Zoom+0.01 {
			s.Zoom = step
			s.StatusMsg = fmt.Sprintf("%d%%", int(math.Round(s.Zoom*100)))
			return true
		}
	}
	return false
}

func (s *State) zoomOut() bool {
	if len(s.Items) == 0 {
		return false
	}
	for i := len(zoomSteps) - 1; i >= 0; i-- {
		step := zoomSteps[i]
		if step < s.Zoom-0.01 {
			s.Zoom = step
			if s.Zoom <= 1.001 {
				s.Zoom = 1.0
				s.PanX = 0
				s.PanY = 0
			}
			s.StatusMsg = fmt.Sprintf("%d%%", int(math.Round(s.Zoom*100)))
			return true
		}
	}
	return false
}

func (s *State) zoomFit() bool {
	if len(s.Items) == 0 {
		return false
	}
	changed := math.Abs(s.Zoom-1.0) > 0.001 || math.Abs(s.PanX) > 0.001 || math.Abs(s.PanY) > 0.001
	s.Zoom = 1.0
	s.PanX = 0
	s.PanY = 0
	if changed {
		s.StatusMsg = s.catalog().ViewerBtnFit
	}
	return changed
}

func (s *State) panBy(dx, dy float64) bool {
	if len(s.Items) == 0 || s.Zoom <= 1.001 {
		return false
	}
	nx := clampFloat(s.PanX+dx, -1.0, 1.0)
	ny := clampFloat(s.PanY+dy, -1.0, 1.0)
	if math.Abs(nx-s.PanX) < 0.001 && math.Abs(ny-s.PanY) < 0.001 {
		return false
	}
	s.PanX = nx
	s.PanY = ny
	return true
}

func (s *State) toggleProtocolMode() bool {
	cat := s.catalog()
	cur := s.EffectiveProtocol()
	if cur == "kitty" || cur == "iterm2" {
		s.nativeProtocol = cur
		s.ProtocolMode = "halfblock"
		s.StatusMsg = cat.ViewerModeBlock
		return true
	}

	autoNative := media.ResolvePreviewMode("auto")
	target := ""
	switch {
	case autoNative == "kitty" || autoNative == "iterm2":
		target = autoNative
	case s.nativeProtocol == "kitty" || s.nativeProtocol == "iterm2":
		target = s.nativeProtocol
	}
	if target != "" {
		s.ProtocolMode = target
		s.StatusMsg = cat.ViewerModeHD
		return true
	}

	// Auto resolved to halfblock (e.g. tmux or non-graphics terminal): stay cleanly in halfblock.
	s.ProtocolMode = "halfblock"
	s.StatusMsg = cat.ViewerModeBlock
	return true
}

func (s *State) togglePinSelected() bool {
	if len(s.Items) == 0 || s.Selected < 0 || s.Selected >= len(s.Items) {
		return false
	}
	item := s.Items[s.Selected]
	if item.Kind != "staged" {
		return false
	}
	updated, err := media.TogglePin(s.SessionID, item.ID)
	if err != nil || updated == nil {
		return false
	}
	s.Items[s.Selected].Pinned = updated.Pinned
	s.syncSnapshotStagedMedia()
	cat := s.catalog()
	if updated.Pinned {
		s.StatusMsg = cat.ViewerBtnPinned + " · " + item.Name
	} else {
		s.StatusMsg = cat.ViewerBtnPin + " · " + item.Name
	}
	return true
}

func (s *State) deleteSelected() bool {
	if len(s.Items) == 0 || s.Selected < 0 || s.Selected >= len(s.Items) {
		return false
	}
	prevIdx := s.Selected
	item := s.Items[prevIdx]
	cat := s.catalog()

	if item.Kind == "clipboard" {
		var err error
		if s.Opts.ActionDeps.ClearClipboard != nil {
			err = s.Opts.ActionDeps.ClearClipboard()
		} else {
			err = media.ClearClipboardImage()
		}
		if err != nil {
			s.StatusMsg = err.Error()
			return true
		}
		s.removeClipTemp()
		s.Items = append(s.Items[:prevIdx], s.Items[prevIdx+1:]...)
		s.Zoom = 1.0
		s.PanX = 0
		s.PanY = 0
		if len(s.Items) == 0 {
			s.QuitRequested = true
			return true
		}
		if s.Selected >= len(s.Items) {
			s.Selected = len(s.Items) - 1
		}
		s.StatusMsg = cat.BtnDelete + " · " + item.Name
		return true
	}

	var err error
	usedCustomRemove := false
	if s.Opts.ActionDeps.RemoveStaged != nil {
		usedCustomRemove = true
		err = s.Opts.ActionDeps.RemoveStaged(s.SessionID, item.ID)
	} else {
		err = media.RemoveStaged(s.SessionID, item.ID)
	}
	if err != nil {
		s.StatusMsg = err.Error()
		return true
	}

	s.syncSnapshotStagedMedia()
	clear(s.cache)
	s.Reload()
	if usedCustomRemove {
		// If a test injected a stub RemoveStaged that does not mutate disk manifest, remove in-memory too.
		if idx := matchTargetIndex(s.Items, item.ID); idx >= 0 {
			s.Items = append(s.Items[:idx], s.Items[idx+1:]...)
		}
	}
	s.Zoom = 1.0
	s.PanX = 0
	s.PanY = 0
	if len(s.Items) == 0 {
		s.QuitRequested = true
		return true
	}
	if prevIdx >= len(s.Items) {
		s.Selected = len(s.Items) - 1
	} else {
		s.Selected = prevIdx
	}
	s.StatusMsg = cat.BtnDelete + " · " + item.Name
	return true
}

func (s *State) syncSnapshotStagedMedia() {
	snapPath := core.SnapshotCachePath(s.SessionID)
	var snap core.HudSnapshot
	if err := core.ReadJSONSafe(snapPath, &snap); err != nil {
		return
	}
	if fresh, err := media.ListStaged(s.SessionID); err == nil {
		snap.StagedMedia = fresh
		_ = core.WriteJSONCompactAtomic(snapPath, &snap)
	}
}

func (s *State) getOrBuildPlacement(item ViewerItem, canvasCols, canvasRows int, cellPxW, cellPxH float64) (*media.HiResPlacement, placementCacheKey, error) {
	if item.Path == "" {
		return nil, placementCacheKey{}, fmt.Errorf("imgviewer: empty image path")
	}
	info, err := os.Stat(item.Path)
	if err != nil {
		return nil, placementCacheKey{}, err
	}
	if cellPxW <= 0 || math.IsNaN(cellPxW) || math.IsInf(cellPxW, 0) {
		cellPxW = 20.0
	}
	if cellPxH <= 0 || math.IsNaN(cellPxH) || math.IsInf(cellPxH, 0) {
		cellPxH = 40.0
	}
	proto := s.EffectiveProtocol()
	key := placementCacheKey{
		path:          item.Path,
		mtimeUnixNano: info.ModTime().UnixNano(),
		size:          info.Size(),
		protocol:      proto,
		canvasCols:    canvasCols,
		canvasRows:    canvasRows,
		cellPxW10:     int(math.Round(cellPxW * 10)),
		cellPxH10:     int(math.Round(cellPxH * 10)),
		zoom100:       int(math.Round(s.Zoom * 100)),
		panX100:       int(math.Round(s.PanX * 100)),
		panY100:       int(math.Round(s.PanY * 100)),
	}
	if s.cache == nil {
		s.cache = make(map[placementCacheKey]*media.HiResPlacement)
	}
	if cached, ok := s.cache[key]; ok && cached != nil {
		return cached, key, nil
	}
	placement, err := media.BuildHiResPlacement(media.HiResPlacementSpec{
		Path:       item.Path,
		Protocol:   proto,
		CanvasCols: canvasCols,
		CanvasRows: canvasRows,
		CellPxW:    cellPxW,
		CellPxH:    cellPxH,
		Zoom:       s.Zoom,
		PanX:       s.PanX,
		PanY:       s.PanY,
	})
	if err != nil {
		return nil, key, err
	}
	if len(s.cache) >= maxPlacementCache {
		clear(s.cache)
	}
	s.cache[key] = placement
	return placement, key, nil
}

// Dump renders a single deterministic snapshot of the Image Preview Sub-Window without a TTY.
func Dump(opts Options) (core.RenderOutput, error) {
	if strings.TrimSpace(opts.Protocol) == "" || strings.EqualFold(strings.TrimSpace(opts.Protocol), "auto") {
		opts.Protocol = "halfblock"
	}
	w := opts.Width
	if w <= 0 {
		w = 120
	}
	h := opts.Height
	if h <= 0 {
		h = 30
	}
	st := NewState(opts)
	defer st.Close()
	frame := RenderFrame(st, w, h, 20.0, 40.0)
	return frame.Output, nil
}

// Run launches the interactive high-clarity TUI Image Preview Sub-Window (or prints a
// deterministic snapshot to opts.Out when opts.Dump is true).
func Run(ctx context.Context, opts Options) error {
	if opts.Dump {
		out, err := Dump(opts)
		if err != nil {
			return err
		}
		w := opts.Out
		if w == nil {
			w = os.Stdout
		}
		_, err = fmt.Fprintln(w, out.Text)
		return err
	}

	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	in := opts.In
	if in == nil {
		in = os.Stdin
	}
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}

	sigCh := term.WatchTerminationSignals(ctx)

	inFD := -1
	if f, ok := in.(*os.File); ok {
		inFD = int(f.Fd())
		if term.IsTerminal(inFD) {
			if raw, err := term.EnableRawMode(inFD); err == nil {
				defer func() { _ = raw.Restore() }()
			}
		}
	}

	outFD := -1
	if f, ok := out.(*os.File); ok {
		outFD = int(f.Fd())
	}

	scr := term.NewScreen(out)
	if err := scr.Enter(true, true, true); err != nil {
		return err
	}

	kittyActive := false
	lastKittyKey := ""

	// CRITICAL cleanup order: release Kitty GPU textures BEFORE leaving alternate screen (?1049l).
	defer func() {
		if kittyActive {
			_, _ = io.WriteString(out, media.KittyDeleteAllSeq)
		}
		_ = scr.Cleanup()
	}()

	st := NewState(opts)
	defer st.Close()

	getViewport := func() (cols, rows int, cellPxW, cellPxH float64) {
		cellPxW, cellPxH = 20.0, 40.0
		var ws term.WinSize
		if outFD >= 0 {
			ws = term.GetTerminalSize(outFD)
		}
		if (ws.XPixel <= 0 || ws.YPixel <= 0) && inFD >= 0 {
			inWS := term.GetTerminalSize(inFD)
			if inWS.XPixel > 0 && inWS.YPixel > 0 {
				ws.XPixel = inWS.XPixel
				ws.YPixel = inWS.YPixel
				if ws.Cols <= 0 {
					ws.Cols = inWS.Cols
				}
				if ws.Rows <= 0 {
					ws.Rows = inWS.Rows
				}
			}
		}
		if ws.Cols > 0 && ws.Rows > 0 && ws.XPixel > 0 && ws.YPixel > 0 {
			cellPxW = float64(ws.XPixel) / float64(ws.Cols)
			cellPxH = float64(ws.YPixel) / float64(ws.Rows)
		}

		cols = ws.Cols
		rows = ws.Rows
		if opts.Width > 0 {
			cols = opts.Width
		}
		if opts.Height > 0 {
			rows = opts.Height
		}
		if cols <= 0 {
			cols = 100
		}
		if rows <= 0 {
			rows = 28
		}
		return cols, rows, cellPxW, cellPxH
	}

	redraw := func(forceFull bool) {
		cols, rows, cellPxW, cellPxH := getViewport()
		frame := RenderFrame(st, cols, rows, cellPxW, cellPxH)

		switch {
		case frame.Overlay.Protocol == "kitty" && frame.Overlay.EscapePayload != "":
			if !forceFull && frame.Overlay.PlacementKey == lastKittyKey && kittyActive {
				chrome := buildChromeOnlySyncFrame(frame.Output.Lines, cols, rows, frame.CanvasTopY, frame.CanvasBotY)
				_ = scr.WriteSyncFrame(chrome)
			} else {
				var body strings.Builder
				body.WriteString(media.KittyDeleteAllSeq)
				body.WriteString(term.BuildSyncLinesFrame(frame.Output.Lines, cols, rows))
				fmt.Fprintf(&body, "\x1b[%d;%dH", frame.Overlay.TopRow, frame.Overlay.LeftCol)
				body.WriteString(frame.Overlay.EscapePayload)
				_ = scr.WriteSyncFrame(body.String())
				kittyActive = true
				lastKittyKey = frame.Overlay.PlacementKey
			}

		case frame.Overlay.Protocol == "iterm2" && frame.Overlay.EscapePayload != "":
			var body strings.Builder
			if kittyActive {
				body.WriteString(media.KittyDeleteAllSeq)
				kittyActive = false
				lastKittyKey = ""
			}
			body.WriteString(term.BuildSyncLinesFrame(frame.Output.Lines, cols, rows))
			fmt.Fprintf(&body, "\x1b[%d;%dH", frame.Overlay.TopRow, frame.Overlay.LeftCol)
			body.WriteString(frame.Overlay.EscapePayload)
			_ = scr.WriteSyncFrame(body.String())

		default:
			var body strings.Builder
			if kittyActive {
				body.WriteString(media.KittyDeleteAllSeq)
				kittyActive = false
				lastKittyKey = ""
			}
			body.WriteString(term.BuildSyncLinesFrame(frame.Output.Lines, cols, rows))
			_ = scr.WriteSyncFrame(body.String())
		}
	}

	redraw(true)

	inputCh := term.StartInputReader(ctx, in)
	resizeCh := term.WatchResize(ctx)
	watchCh, _ := term.WatchPaths(ctx,
		core.StagedMediaDir(st.SessionID),
		core.SessionStateDir(),
		core.PrimaryUserConfigPath(),
	)

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-sigCh:
			return nil
		case <-resizeCh:
			redraw(true)
		case _, ok := <-watchCh:
			if !ok {
				watchCh = nil
				continue
			}
			st.Reload()
			redraw(false)
		case ev, ok := <-inputCh:
			if !ok {
				return nil
			}
			dirty := st.StepEvent(ev)
			if st.QuitRequested {
				return nil
			}
			if dirty {
				redraw(false)
			}
		}
	}
}

func buildChromeOnlySyncFrame(lines []string, cols, rows, canvasTopY, canvasBotY int) string {
	var b strings.Builder
	b.Grow(rows * 32)
	for row := 0; row < rows; row++ {
		if row >= canvasTopY && row <= canvasBotY {
			continue
		}
		b.WriteString("\x1b[")
		b.WriteString(strconv.Itoa(row + 1))
		b.WriteString(";1H")
		if row < len(lines) {
			b.WriteString(term.TruncateANSI(lines[row], cols))
			b.WriteString(term.SeqResetSGR)
		}
		b.WriteString("\x1b[K")
	}
	return b.String()
}

func normalizeProtocolMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return "auto"
	case "kitty":
		return "kitty"
	case "iterm2", "iterm", "osc1337":
		return "iterm2"
	case "halfblock", "unicode", "truecolor", "ansi", "block":
		return "halfblock"
	default:
		return "auto"
	}
}

func isClipboardTarget(target string) bool {
	t := strings.ToLower(strings.TrimSpace(target))
	return t == "clipboard" || t == "clip"
}

func matchTargetIndex(items []ViewerItem, target string) int {
	q := strings.TrimSpace(target)
	if q == "" || len(items) == 0 {
		return -1
	}
	if isClipboardTarget(q) {
		for i, it := range items {
			if it.Kind == "clipboard" || strings.EqualFold(it.ID, "clipboard") {
				return i
			}
		}
	}
	for i, it := range items {
		if it.ID == q {
			return i
		}
	}
	numStr := strings.TrimPrefix(q, "#")
	if n, err := strconv.Atoi(numStr); err == nil && n >= 1 {
		for i, it := range items {
			if it.Index == n {
				return i
			}
		}
		if n <= len(items) {
			return n - 1
		}
	}
	for i, it := range items {
		if it.Name == q || filepath.Base(it.Path) == q {
			return i
		}
	}
	for i, it := range items {
		if strings.EqualFold(it.Name, q) || strings.EqualFold(filepath.Base(it.Path), q) {
			return i
		}
	}
	return -1
}

func canonicalPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	clean := filepath.Clean(p)
	if eval, err := filepath.EvalSymlinks(clean); err == nil && eval != "" {
		return filepath.Clean(eval)
	}
	return clean
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
