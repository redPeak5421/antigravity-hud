package actions

import (
	"context"; "encoding/json"; "fmt"; "io"; "net/url"; "os"; "os/exec"; "path/filepath"; "runtime"; "strconv"; "strings"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/config"; "github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/term"
)

const DefaultToastTTL, extSchemes = 2 * time.Second, ",cursor,vscode,vscode-insiders,zed,idea,jetbrains,file,http,https,"

type ActionDeps struct {
	Now                                                                                   func() time.Time
	BinPath                                                                               string
	TTYOut                                                                                io.Writer
	PaneCtl                                                                               *term.PaneController
	ClearClipboard, PreviewClipboard                                                      func() error
	OpenMediaViewer                                                                       func(convID, targetID string) (bool, error)
	OptimizeClipboard                                                                     func(maxEdge int) error
	StageScreenshot, TogglePinStaged                                                      func(convID, path string) (*core.StagedMediaItem, error)
	RemoveStaged, DeleteSessionMedia                                                      func(convID, idOrIndex string) error
	ClearStaged, ClearSessionMedia, RemoveStash, OpenDashboard, CopyText, OpenExternalURI, OpenDirectory func(string) error
	RestoreCheckpoint                                                                     func(convID, projectDir string, turn int) error
	PopStash                                                                              func(id, targetConvID string) (*core.StashEntry, error)
	DisableSIGWINCH                                                                       bool
}
type ActionHooks = ActionDeps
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
	NoHUDRedraw    bool            `json:"no_hud_redraw,omitempty"`
}
type Dispatcher struct{ Deps ActionDeps }

var drawerMap, tabMap, errNotifySkipped = map[string]core.DrawerKind{"": core.DrawerNone}, map[string]struct{ t int; d core.DrawerKind }{}, fmt.Errorf("actions: notify skipped")

func init() {
	for _, r := range []struct{ d core.DrawerKind; ks string }{{core.DrawerNone, "none close"}, {core.DrawerQuota, "quota usage limits"}, {core.DrawerContext, "context cost model tokens"}, {core.DrawerMedia, "media img images attachments"}, {core.DrawerGit, "git diff files"}, {core.DrawerAgents, "agents swarm subagents"}, {core.DrawerTools, "tools steps todos"}, {core.DrawerTheme, "theme themes preset presets"}, {core.DrawerCheckpoints, "checkpoints checkpoint undo rewind"}} { for _, k := range strings.Fields(r.ks) { drawerMap[k] = r.d } }
	for _, r := range []struct{ t int; d core.DrawerKind; ks string }{{1, core.DrawerAgents, "1 swarm sessions overview agents"}, {2, core.DrawerQuota, "2 quota usage"}, {2, core.DrawerContext, "context xray"}, {3, core.DrawerMedia, "3 media img images gallery"}, {3, core.DrawerGit, "git"}, {3, core.DrawerCheckpoints, "stash checkpoints undo"}, {4, core.DrawerTheme, "4 studio theme themes settings lang language"}} { for _, k := range strings.Fields(r.ks) { tabMap[k] = struct{ t int; d core.DrawerKind }{r.t, r.d} } }
}

func NewDispatcher(deps ActionDeps) *Dispatcher               { return &Dispatcher{Deps: deps} }
func Dispatch(rawURI string, deps ActionDeps) (Result, error) { return NewDispatcher(deps).Dispatch(rawURI) }
func ParseDashboardTab(raw string) int                        { return tabMap[strings.ToLower(strings.TrimSpace(raw))].t }
func (d *Dispatcher) now() time.Time                          { if d != nil && d.Deps.Now != nil { return d.Deps.Now().UTC() }; return time.Now().UTC() }
func firstNE(vs ...string) string                             { for _, v := range vs { if t := strings.TrimSpace(v); t != "" { return t } }; return "" }
func inCSV(csv, k string) bool                                { return k != "" && strings.Contains(csv, ","+k+",") }
func normDrawer(raw string) core.DrawerKind                   { c := strings.ToLower(strings.TrimSpace(raw)); if dk, ok := drawerMap[c]; ok { return dk }; if dk := core.DrawerKind(c); dk.IsValid() { return dk }; return core.DrawerContext }
func ResolveSessionID(explicit string) string { if s := firstNE(explicit, os.Getenv("AGY_HUD_SESSION")); s != "" { return core.SanitizeID(s) }; if wid := strings.TrimSpace(os.Getenv("AGY_HUD_WRAP_ID")); wid != "" { if p, ok := core.ReadJSONOptional(core.WrapSessionPointerPath(wid), core.LatestSessionPointer{}); ok { for _, id := range [2]string{p.ConversationID, p.SessionID} { if t := strings.TrimSpace(id); t != "" { if c := core.SanitizeID(t); !core.IsEphemeralSessionID(c) { return c } } } }; return "pending-" + core.SanitizeID(wid) }; if p, ok := core.ReadJSONOptional(core.LatestSessionPointerPath(), core.LatestSessionPointer{}); ok { if id := firstNE(p.ConversationID, p.SessionID); id != "" { return core.SanitizeID(id) } }; return "default" }
func resolveProjectDir(cid string) string { var snap core.HudSnapshot; if core.ReadJSONSafe(core.SnapshotCachePath(cid), &snap) == nil { if snap.Status != nil && snap.Status.EffectiveProjectDir() != "" { return snap.Status.EffectiveProjectDir() }; if snap.Git.RepoRoot != "" { return snap.Git.RepoRoot } }; if wid := strings.TrimSpace(os.Getenv("AGY_HUD_WRAP_ID")); wid != "" { if p, ok := core.ReadJSONOptional(core.WrapSessionPointerPath(wid), core.LatestSessionPointer{}); ok && strings.TrimSpace(p.ProjectDir) != "" { return p.ProjectDir } } else if !core.IsEphemeralSessionID(cid) { if p, ok := core.ReadJSONOptional(core.LatestSessionPointerPath(), core.LatestSessionPointer{}); ok && strings.TrimSpace(p.ProjectDir) != "" { return p.ProjectDir } }; cwd, _ := os.Getwd(); return cwd }
func (d *Dispatcher) Dispatch(rawURI string) (Result, error) { rawURI = strings.TrimSpace(rawURI); if rawURI == "" { return Result{}, fmt.Errorf("actions: empty URI") }; u, err := url.Parse(rawURI); if err != nil { return Result{URI: rawURI}, fmt.Errorf("actions: invalid URI %q: %w", rawURI, err) }; sc := strings.ToLower(strings.TrimSpace(u.Scheme)); if sc == core.ActionScheme { return d.dispatchHUD(rawURI, u) }; if inCSV(extSchemes, sc) { if err := d.openExternal(rawURI); err != nil { return Result{URI: rawURI}, err }; return Result{URI: rawURI, Handled: true, NoHUDRedraw: true}, nil }; return Result{URI: rawURI}, fmt.Errorf("actions: unsupported URI scheme %q", sc) }
func (d *Dispatcher) dispatchHUD(rawURI string, u *url.URL) (Result, error) {
	q := u.Query(); cid := ResolveSessionID(firstNE(q.Get("s"), q.Get("session")))
	route := strings.Trim(u.Host+u.Path, "/"); var parts []string; for _, p := range strings.Split(route, "/") { if p != "" { parts = append(parts, p) } }
	if len(parts) == 0 { return Result{URI: rawURI, SessionID: cid}, fmt.Errorf("actions: empty agy-hud route") }
	res, sub := Result{URI: rawURI, SessionID: cid, RefocusNeeded: true}, parts[1:]
	switch parts[0] {
	case "preset", "theme", "lang", "language":
		if len(sub) == 0 { return res, fmt.Errorf("actions: missing %s action", parts[0]) }; cmd, arg := strings.ToLower(strings.TrimSpace(sub[0])), ""; if len(sub) > 1 { arg = sub[1] }; var pErr error; var sHost, sDock int
		if err := d.mutateUI(cid, func(ui *core.SessionUIState, snap *core.HudSnapshot) {
			sHost, sDock = ui.HostPID, ui.DockPID
			switch parts[0] {
			case "preset": cur := ui.ActivePreset; if cur == "" && snap != nil { cur = snap.Config.Preset }; if cur == "" { cur = config.Load("").Preset }; t := core.NormalizePreset(sub[0]); if cmd == "next" { t = core.NextPreset(cur) } else if cmd == "set" { t = core.NormalizePreset(arg) }; ui.ActivePreset, res.ActivePreset, res.Toast = t, t, "Preset: "+string(t); if snap != nil { snap.Config = core.ApplyPreset(snap.Config, t) }; pErr = config.UpdateUserAppearance("preset", string(t))
			case "theme": cur := ui.ActiveTheme; if cur == "" && snap != nil { cur = snap.Config.Theme }; if cur == "" { cur = config.Load("").Theme }; t := firstNE(strings.ToLower(sub[0]), core.BuiltInThemes[0]); if cmd == "next" { t = core.NextTheme(cur) } else if cmd == "set" { t = firstNE(strings.ToLower(arg), core.BuiltInThemes[0]) }; ui.ActiveTheme, res.ActiveTheme, res.Toast = t, t, "Theme: "+t; if snap != nil { snap.Config.Theme = t }; pErr = config.UpdateUserAppearance("theme", t)
			default:
				cur := ui.ActiveLanguage; if cur == "" && snap != nil { cur = snap.Config.Language }; if cur == "" { cur = config.Load("").Language }
				t := core.NormalizeLanguage(sub[0]); if cmd == "next" { t = core.NextLanguage(core.NormalizeLanguage(cur)) } else if cmd == "set" { t = core.NormalizeLanguage(firstNE(arg, "en")) }; ui.ActiveLanguage, res.ActiveLanguage, res.Toast = t, t, "Language: "+t; if snap != nil { snap.Config.Language = t }; pErr = config.UpdateUserAppearance("language", t)
			}; d.setToast(ui, res.Toast)
		}); err != nil { return res, err }; if pErr != nil { return res, pErr }; if !d.Deps.DisableSIGWINCH { notifyActiveExcept(sHost, sDock) }; res.Handled = true; return res, nil
	case "drawer":
		if len(sub) == 0 { return res, fmt.Errorf("actions: missing drawer action") }
		if err := d.mutateUI(cid, func(ui *core.SessionUIState, _ *core.HudSnapshot) { prev, next := normDrawer(string(ui.OpenDrawer)), core.DrawerNone; if sub[0] != "close" && sub[0] != "none" { rk := sub[0]; if sub[0] == "toggle" { rk = "context"; if len(sub) > 1 { rk = sub[1] } }; if req := normDrawer(rk); req != core.DrawerNone && prev != req { next = req } }; ui.OpenDrawer, res.OpenDrawer, res.DrawerChanged = next, next, prev != next }); err != nil { return res, err }; res.Handled = true; return res, nil
	case "clip":
		if len(sub) == 0 { return res, fmt.Errorf("actions: missing clip action") }
		switch sub[0] {
		case "clear": if d.Deps.ClearClipboard != nil { if err := d.Deps.ClearClipboard(); err != nil { return res, err } } else if c, ok := core.ReadJSONOptional(core.ClipboardCachePath(), core.ClipboardMedia{}); ok { c.HasImage, c.Bytes, c.EstTokens = false, 0, 0; _ = core.WriteJSONAtomic(core.ClipboardCachePath(), c) }; return d.doneToast(&res, cid, "Cleared clipboard image [×]", func(_ *core.SessionUIState, s *core.HudSnapshot) { if s != nil && s.Clipboard != nil { s.Clipboard.HasImage = false } })
		case "optimize": if d.Deps.OptimizeClipboard != nil { if err := d.Deps.OptimizeClipboard(1280); err != nil { return res, err } }; return d.doneToast(&res, cid, "Optimized clipboard image (≤1280px)", nil)
		case "preview": if d.Deps.PreviewClipboard != nil { if err := d.Deps.PreviewClipboard(); err != nil { return res, err }; res.RefocusNeeded = false; return d.doneToast(&res, cid, "Opened clipboard preview", nil) }; return d.doneToast(&res, cid, "Media preview in TUI", func(ui *core.SessionUIState, _ *core.HudSnapshot) { prev := normDrawer(string(ui.OpenDrawer)); if prev == core.DrawerMedia && ui.PreviewMediaID == "clipboard" { ui.OpenDrawer, ui.PreviewMediaID = core.DrawerNone, "" } else { ui.OpenDrawer, ui.PreviewMediaID = core.DrawerMedia, "clipboard" }; res.OpenDrawer, res.DrawerChanged = ui.OpenDrawer, prev != ui.OpenDrawer })
		default: return res, fmt.Errorf("actions: unknown clip action %q", sub[0])
		}
	case "stage", "img":
		if len(sub) == 0 { return res, fmt.Errorf("actions: missing stage action") }; var msg string
		switch sub[0] {
		case "add-screenshot": raw := strings.TrimSpace(q.Get("path")); if raw == "" { return res, fmt.Errorf("actions: stage/add-screenshot missing path") }; shot, err := validateImage(raw); if err != nil { return res, err }; if d.Deps.StageScreenshot != nil { if _, err = d.Deps.StageScreenshot(cid, shot); err != nil { return res, err } } else if err = fbStageShot(cid, shot, d.now()); err != nil { return res, err }; msg = "Staged " + filepath.Base(shot)
		case "rm", "pin", "unpin":
			if len(sub) < 2 || strings.TrimSpace(sub[1]) == "" { return res, fmt.Errorf("actions: stage/%s missing id", sub[0]) }; id := strings.TrimSpace(sub[1])
			if sub[0] == "rm" { if d.Deps.RemoveStaged != nil { if err := d.Deps.RemoveStaged(cid, id); err != nil { return res, err } } else if err := fbRmStaged(cid, id); err != nil { return res, err }; msg = "Removed attachment " + id + " [×]" } else { var it *core.StagedMediaItem; var err error; if d.Deps.TogglePinStaged != nil { it, err = d.Deps.TogglePinStaged(cid, id) } else { it, err = fbPinStaged(cid, id) }; if err != nil { return res, err }; lbl := id; if it != nil && strings.TrimSpace(it.Name) != "" { lbl = it.Name }; msg = "Unpinned " + lbl; if it != nil && it.Pinned { msg = "Pinned " + lbl } }
		case "clear", "clean": if d.Deps.ClearStaged != nil { if err := d.Deps.ClearStaged(cid); err != nil { return res, err } } else if err := fbClearStaged(cid); err != nil { return res, err }; msg = "Cleared staged attachments"
		default: return res, fmt.Errorf("actions: unknown stage action %q", sub[0])
		}; return d.doneToast(&res, cid, msg, func(_ *core.SessionUIState, s *core.HudSnapshot) { if s != nil { s.StagedMedia = loadStagedItems(cid) } })
	case "media":
		if len(sub) == 0 { return res, fmt.Errorf("actions: missing media action") }; tid := strings.TrimSpace(strings.Join(sub[1:], "/"))
		switch sub[0] {
		case "viewer", "view":
			if tid == "" && q != nil { tid = firstNE(q.Get("id"), q.Get("item")) }
			if d.Deps.OpenMediaViewer != nil { if ok, err := d.Deps.OpenMediaViewer(cid, tid); err != nil { return res, err } else if ok { res.RefocusNeeded = false; return d.doneToast(&res, cid, "Opened HD image viewer", nil) } }
			if d.Deps.PaneCtl != nil && strings.TrimSpace(d.Deps.BinPath) != "" && d.Deps.PaneCtl.Detect().Kind != term.MuxNone { args := []string{"media", "view", "--session", cid}; if tid != "" { args = append(args, "--item", tid) }; if d.Deps.PaneCtl.OpenPopup(d.Deps.BinPath, args...) == nil { res.RefocusNeeded = false; return d.doneToast(&res, cid, "Opened image viewer", nil) } }
			return d.doneToast(&res, cid, "Opened Media Inspector", func(ui *core.SessionUIState, _ *core.HudSnapshot) { prev := normDrawer(string(ui.OpenDrawer)); ui.OpenDrawer, ui.PreviewMediaID = core.DrawerMedia, tid; res.OpenDrawer, res.DrawerChanged = core.DrawerMedia, prev != core.DrawerMedia })
		case "preview": if err := d.mutateUI(cid, func(ui *core.SessionUIState, _ *core.HudSnapshot) { prev := normDrawer(string(ui.OpenDrawer)); if prev == core.DrawerMedia && tid != "" && ui.PreviewMediaID == tid { ui.OpenDrawer, ui.PreviewMediaID = core.DrawerNone, "" } else { ui.OpenDrawer, ui.PreviewMediaID = core.DrawerMedia, tid }; res.OpenDrawer, res.DrawerChanged = ui.OpenDrawer, prev != ui.OpenDrawer }); err != nil { return res, err }; res.Handled = true; return res, nil
		case "rm": if tid == "" { return res, fmt.Errorf("actions: media/rm missing id") }; if d.Deps.DeleteSessionMedia != nil { if err := d.Deps.DeleteSessionMedia(cid, tid); err != nil { return res, err } } else if err := fbDelMedia(cid, tid); err != nil { return res, err }; tn := strings.TrimPrefix(tid, "up-"); return d.doneToast(&res, cid, "Deleted image [×]", func(ui *core.SessionUIState, s *core.HudSnapshot) { if ui.PreviewMediaID == tid || ui.PreviewMediaID == tn { ui.PreviewMediaID = "" }; if s != nil { kept := s.SessionMedia[:0]; for _, m := range s.SessionMedia { if m.ID != tid && m.Name != tid && (tn == "" || m.Name != tn) && m.Path != tid { kept = append(kept, m) } }; s.SessionMedia, s.StagedMedia = kept, loadStagedItems(cid) } })
		case "clear", "clean": if d.Deps.ClearSessionMedia != nil { if err := d.Deps.ClearSessionMedia(cid); err != nil { return res, err } } else if err := fbClearMedia(cid); err != nil { return res, err }; return d.doneToast(&res, cid, "Cleared pasted images", func(ui *core.SessionUIState, s *core.HudSnapshot) { ui.PreviewMediaID = ""; if s != nil { kept := s.SessionMedia[:0]; for _, m := range s.SessionMedia { if m.Source != "pasted" && m.Source != "uploaded" && !strings.HasPrefix(m.ID, "up-") { kept = append(kept, m) } }; s.SessionMedia = kept } })
		default: return res, fmt.Errorf("actions: unknown media action %q", sub[0])
		}
	case "checkpoint":
		if len(sub) < 2 || sub[0] != "undo" { return res, fmt.Errorf("actions: expected checkpoint/undo/<turn>") }; turn, err := strconv.Atoi(strings.TrimSpace(sub[1])); if err != nil || turn < 0 { return res, fmt.Errorf("actions: invalid checkpoint turn %q", sub[1]) }
		if d.Deps.RestoreCheckpoint != nil { if err := d.Deps.RestoreCheckpoint(cid, resolveProjectDir(cid), turn); err != nil { return res, err } }; return d.doneToast(&res, cid, fmt.Sprintf("Restored checkpoint #%d", turn), nil)
	case "stash":
		if len(sub) < 2 || strings.TrimSpace(sub[1]) == "" { return res, fmt.Errorf("actions: expected stash/pop/<id> or stash/rm/<id>") }; id, msg := strings.TrimSpace(sub[1]), ""
		switch sub[0] {
		case "pop": if d.Deps.PopStash != nil { if _, err := d.Deps.PopStash(id, cid); err != nil { return res, err } } else { e, err := fbPopStash(id, cid); if err != nil { return res, err }; if e.Text != "" { _ = d.copyText(e.Text) } }; msg = "Popped stash " + id
		case "rm": if d.Deps.RemoveStash != nil { if err := d.Deps.RemoveStash(id); err != nil { return res, err } } else if err := fbRmStash(id); err != nil { return res, err }; msg = "Deleted stash " + id
		default: return res, fmt.Errorf("actions: unknown stash action %q", sub[0])
		}; return d.doneToast(&res, cid, msg, func(_ *core.SessionUIState, s *core.HudSnapshot) { if s != nil { s.Stashes, s.StagedMedia = loadStashes(), loadStagedItems(cid) } })
	case "dashboard":
		if len(sub) > 0 && sub[0] != "open" { return res, fmt.Errorf("actions: unknown dashboard action %q", sub[0]) }; rawTab := ""; if len(sub) > 1 { rawTab = strings.TrimSpace(sub[1]) } else if q != nil { rawTab = strings.TrimSpace(q.Get("tab")) }; te := tabMap[strings.ToLower(rawTab)]; if te.t > 0 { res.DashboardTab = te.t }; opened := false
		if d.Deps.OpenDashboard != nil { opened = d.Deps.OpenDashboard(cid) == nil } else { ctl := d.Deps.PaneCtl; if ctl == nil { ctl = term.DefaultPaneController() }; if ctl.Detect().Kind != term.MuxNone { args := []string{"dashboard", "--session", cid}; if te.t > 0 { args = append(args, "--tab", strconv.Itoa(te.t)) }; opened = ctl.OpenPopup(d.Deps.BinPath, args...) == nil } }
		if opened { res.RefocusNeeded = false; return d.doneToast(&res, cid, "Opened HUD Dashboard", nil) }
		if err := d.mutateUI(cid, func(ui *core.SessionUIState, _ *core.HudSnapshot) { prev, next, toast := normDrawer(string(ui.OpenDrawer)), core.DrawerNone, "Closed Inspector"; if te.d != "" { if prev != te.d { next, toast = te.d, "Opened Inspector"; if te.d == core.DrawerMedia { toast = "Opened Media Inspector" } else if te.d == core.DrawerQuota { toast = "Opened Usage Inspector" } } } else if prev == core.DrawerNone { next, toast = core.DrawerQuota, "Opened Usage Inspector" }; ui.OpenDrawer, res.OpenDrawer, res.DrawerChanged, res.Toast = next, next, prev != next, toast; d.setToast(ui, toast) }); err != nil { return res, err }; res.Handled = true; return res, nil
	case "copy": txt := q.Get("text"); if err := d.copyText(txt); err != nil { return res, err }; pv := strings.TrimSpace(txt); if len(pv) > 28 { pv = pv[:25] + "..." }; msg := "Copied to clipboard"; if pv != "" { msg = "Copied: " + pv }; res.NoHUDRedraw = true; return d.doneToast(&res, cid, msg, nil)
	case "open-dir", "opendir", "folder", "project":
		if parts[0] == "project" && len(sub) > 0 && sub[0] != "open" { return res, fmt.Errorf("actions: unknown project action %q", sub[0]) }
		dir, err := d.openDirectory(firstNE(q.Get("path"), q.Get("dir")), cid); if err != nil { return res, err }
		res.RefocusNeeded, res.NoHUDRedraw = false, true; base := filepath.Base(dir); if base == "" || base == "." || base == string(filepath.Separator) { base = dir }
		lbl := "Opened folder: " + base; if runtime.GOOS == "darwin" { lbl = "Opened in Finder: " + base } else if runtime.GOOS == "windows" || os.Getenv("WSL_DISTRO_NAME") != "" || os.Getenv("WSL_INTEROP") != "" { lbl = "Opened in Explorer: " + base }
		return d.doneToast(&res, cid, lbl, nil)
	case "toast":
		if len(sub) > 0 && sub[0] != "clear" && sub[0] != "dismiss" && sub[0] != "close" { return res, fmt.Errorf("actions: unknown toast action %q", sub[0]) }
		if err := d.mutateUI(cid, func(ui *core.SessionUIState, _ *core.HudSnapshot) { ui.ToastMessage, ui.ToastExpiresAt = "", nil }); err != nil { return res, err }
		res.Handled = true; return res, nil
	default: return res, fmt.Errorf("actions: unknown agy-hud route %q", route)
	}
}
func (d *Dispatcher) doneToast(res *Result, cid, msg string, fn func(*core.SessionUIState, *core.HudSnapshot)) (Result, error) { res.Handled, res.Toast = true, msg; _ = d.mutateUI(cid, func(ui *core.SessionUIState, s *core.HudSnapshot) { if fn != nil { fn(ui, s) }; d.setToast(ui, msg) }); return *res, nil }
func (d *Dispatcher) copyText(t string) error { if d.Deps.CopyText != nil { return d.Deps.CopyText(t) }; return term.CopyToClipboard(t, d.Deps.TTYOut) }
func (d *Dispatcher) setToast(ui *core.SessionUIState, msg string) { exp := d.now().Add(DefaultToastTTL); ui.ToastMessage, ui.ToastExpiresAt = msg, &exp }
func (d *Dispatcher) mutateUI(cid string, fn func(*core.SessionUIState, *core.HudSnapshot)) error { sp, cp := core.SessionStatePath(cid), core.SnapshotCachePath(cid); ui, _ := core.ReadJSONOptional(sp, core.SessionUIState{}); ui.ConversationID = cid; if w := strings.TrimSpace(os.Getenv("AGY_HUD_WRAP_ID")); w != "" && ui.WrapID == "" { ui.WrapID = w }; var snap core.HudSnapshot; var spPtr *core.HudSnapshot; if core.ReadJSONSafe(cp, &snap) == nil { spPtr = &snap }; fn(&ui, spPtr); ui.UpdatedAt = d.now(); if err := core.WriteJSONAtomic(sp, ui); err != nil { return err }; if spPtr != nil { spPtr.UI = ui; _ = core.WriteJSONCompactAtomic(cp, spPtr) }; if !d.Deps.DisableSIGWINCH { notifyHostPID(ui.HostPID); if ui.DockPID > 1 && ui.DockPID != ui.HostPID { notifyHostPID(ui.DockPID) } }; return nil }
func NotifyActiveSessions() int { return notifyActiveExcept() }
func ExpireToastIfDue(cid string, now time.Time) bool {
	if cid = strings.TrimSpace(cid); cid == "" { return false }
	sp, cp := core.SessionStatePath(cid), core.SnapshotCachePath(cid)
	var ui core.SessionUIState
	if core.ReadJSONSafe(sp, &ui) != nil { return false }
	if strings.TrimSpace(ui.ToastMessage) == "" { return false }
	if ui.ToastExpiresAt != nil && ui.ToastExpiresAt.After(now) { return false }
	ui.ToastMessage, ui.ToastExpiresAt, ui.UpdatedAt = "", nil, now.UTC()
	_ = core.WriteJSONAtomic(sp, ui)
	var snap core.HudSnapshot
	if core.ReadJSONSafe(cp, &snap) == nil && strings.TrimSpace(snap.UI.ToastMessage) != "" {
		snap.UI.ToastMessage, snap.UI.ToastExpiresAt = "", nil
		_ = core.WriteJSONCompactAtomic(cp, &snap)
	}
	return true
}
func ClearToastIfUndocked(cid string) {
	if cid = strings.TrimSpace(cid); cid == "" { return }
	sp, cp := core.SessionStatePath(cid), core.SnapshotCachePath(cid)
	var ui core.SessionUIState
	if core.ReadJSONSafe(sp, &ui) != nil || ui.DockActive || strings.TrimSpace(ui.ToastMessage) == "" { return }
	ui.ToastMessage, ui.ToastExpiresAt = "", nil
	_ = core.WriteJSONAtomic(sp, ui)
	var snap core.HudSnapshot
	if core.ReadJSONSafe(cp, &snap) == nil && !snap.UI.DockActive && strings.TrimSpace(snap.UI.ToastMessage) != "" {
		snap.UI.ToastMessage, snap.UI.ToastExpiresAt = "", nil
		_ = core.WriteJSONCompactAtomic(cp, &snap)
	}
}
func notifyActiveExcept(skip ...int) int {
	if os.Getenv("AGY_HUD_DISABLE_SIGWINCH") == "1" { return 0 }
	dir := core.SessionStateDir(); ents, err := os.ReadDir(dir); if err != nil { return 0 }
	self, seen, dead, n := os.Getpid(), map[int]bool{}, map[int]bool{}, 0; for _, p := range skip { if p > 1 { seen[p] = true } }
	ping := func(pid int) bool { if pid <= 1 || pid == self { return false }; if seen[pid] { return !dead[pid] }; seen[pid] = true; if err := notifyRefreshErr(pid); err == nil { n++; return true } else if isDeadProcErr(err) { dead[pid] = true }; return false }
	for _, e := range ents {
		if e.IsDir() { continue }; name, full := e.Name(), filepath.Join(dir, e.Name())
		if strings.HasPrefix(name, "dock-") && strings.HasSuffix(name, ".pid") { raw, _ := os.ReadFile(full); pid, pe := strconv.Atoi(strings.TrimSpace(string(raw))); if pe != nil || pid <= 0 { pid, pe = strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, "dock-"), ".pid")) }; if pe != nil || pid <= 1 { _ = os.Remove(full) } else if pid != self && !ping(pid) && dead[pid] { _ = os.Remove(full) }; continue }
		if strings.HasSuffix(name, ".json") && name != "latest.json" && !strings.HasPrefix(name, "snapshot-") && !strings.HasPrefix(name, "wrap-") { var ui core.SessionUIState; if core.ReadJSONSafe(full, &ui) == nil { ping(ui.HostPID); ping(ui.DockPID) } }
	}; return n
}
func (d *Dispatcher) openDirectory(rawPath, cid string) (string, error) {
	if strings.ContainsAny(rawPath, "\x00\r\n") { return "", fmt.Errorf("actions: unsafe directory path") }
	p := strings.TrimSpace(rawPath); if p == "" { p = resolveProjectDir(cid) }
	if p == "" { return "", fmt.Errorf("actions: empty directory path") }
	abs := filepath.Clean(core.ExpandHome(p)); if a, err := filepath.Abs(abs); err == nil { abs = a }
	info, err := os.Stat(abs); if err != nil { return "", err }
	if !info.IsDir() { abs = filepath.Dir(abs); if pi, pe := os.Stat(abs); pe != nil || !pi.IsDir() { return "", fmt.Errorf("actions: %q is not a directory", p) } }
	if d.Deps.OpenDirectory != nil { return abs, d.Deps.OpenDirectory(abs) }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second); var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin": cmd = exec.CommandContext(ctx, "open", abs)
	case "windows": cmd = exec.CommandContext(ctx, "explorer.exe", filepath.FromSlash(abs))
	default:
		if (os.Getenv("WSL_DISTRO_NAME") != "" || os.Getenv("WSL_INTEROP") != "") && func() bool { _, e := exec.LookPath("explorer.exe"); return e == nil }() {
			winP := abs; if out, we := exec.CommandContext(ctx, "wslpath", "-w", abs).Output(); we == nil { if s := strings.TrimSpace(string(out)); s != "" { winP = s } }
			cmd = exec.CommandContext(ctx, "explorer.exe", winP)
		} else {
			cmd = exec.CommandContext(ctx, "xdg-open", abs)
		}
	}
	if err := cmd.Start(); err != nil { cancel(); return "", err }; go func() { defer cancel(); _ = cmd.Wait() }(); return abs, nil
}
func (d *Dispatcher) openExternal(uri string) error { if strings.ContainsAny(uri, "\x00\r\n") || strings.HasPrefix(uri, "-") { return fmt.Errorf("actions: unsafe external URI") }; u, err := url.Parse(uri); if err != nil || !inCSV(extSchemes, strings.ToLower(strings.TrimSpace(u.Scheme))) { return fmt.Errorf("actions: disallowed external URI %q", uri) }; if d.Deps.OpenExternalURI != nil { return d.Deps.OpenExternalURI(uri) }; ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second); var cmd *exec.Cmd; switch runtime.GOOS { case "darwin": cmd = exec.CommandContext(ctx, "open", uri); case "windows": cmd = exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", uri); default: cmd = exec.CommandContext(ctx, "xdg-open", uri) }; if err := cmd.Start(); err != nil { cancel(); return err }; go func() { defer cancel(); _ = cmd.Wait() }(); return nil }
func BuildEditorURI(preferredEditor, filePath string, line int) string { filePath = strings.TrimSpace(filePath); if filePath == "" { return "" }; if abs, err := filepath.Abs(core.ExpandHome(filePath)); err == nil { filePath = abs }; sp := filepath.ToSlash(filePath); if !strings.HasPrefix(sp, "/") { sp = "/" + sp }; ed := strings.ToLower(strings.TrimSpace(preferredEditor)); if ed == "" || ed == "auto" { tp := strings.ToLower(os.Getenv("TERM_PROGRAM")); switch { case strings.Contains(tp, "cursor") || os.Getenv("CURSOR_TRACE_ID") != "": ed = "cursor"; case strings.Contains(tp, "vscode") || os.Getenv("VSCODE_IPC_HOOK_CLI") != "": ed = "vscode"; case strings.Contains(tp, "zed") || os.Getenv("ZED_TERM") != "": ed = "zed"; default: ed = "file" } }; ls := ""; if line > 0 { ls = ":" + strconv.Itoa(line) }; switch ed { case "cursor", "zed": return (&url.URL{Scheme: ed, Host: "file", Path: sp + ls}).String(); case "vscode", "code": return (&url.URL{Scheme: "vscode", Host: "file", Path: sp + ls}).String(); case "idea", "jetbrains": if line > 0 { return fmt.Sprintf("idea://open?file=%s&line=%d", url.QueryEscape(filePath), line) }; return "idea://open?file=" + url.QueryEscape(filePath); default: return (&url.URL{Scheme: "file", Path: sp}).String() } }
func validateImage(raw string) (string, error) { if strings.ContainsAny(raw, "\x00\r\n") { return "", fmt.Errorf("actions: invalid image path") }; c := filepath.Clean(core.ExpandHome(raw)); if !inCSV(",.png,.jpg,.jpeg,.gif,.webp,", strings.ToLower(filepath.Ext(c))) { return "", fmt.Errorf("actions: unsupported image extension %q", filepath.Ext(c)) }; info, err := os.Lstat(c); if err != nil { return "", err }; if !info.Mode().IsRegular() { return "", fmt.Errorf("actions: %q is not a regular image file", filepath.Base(c)) }; return c, nil }
func safeRmInside(root, target string, strict bool) bool { if root == "" || target == "" { return false }; er, err := filepath.EvalSymlinks(filepath.Clean(root)); if err != nil { if strict { return false }; er = filepath.Clean(root) }; ct := filepath.Clean(target); base := filepath.Base(ct); if base == "" || base == "." || base == ".." || base == string(filepath.Separator) { return false }; ep, err := filepath.EvalSymlinks(filepath.Dir(ct)); if err != nil { return false }; cand := filepath.Join(ep, base); chk := ep; if strict { chk = cand }; rel, err := filepath.Rel(er, chk); if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || (strict && (rel == "." || filepath.IsAbs(rel))) { return false }; info, err := os.Lstat(cand); return err == nil && !info.IsDir() && os.Remove(cand) == nil }
func fbDelMedia(cid, tid string) error { dir := filepath.Clean(filepath.Join(core.BrainDir(cid), ".user_uploaded")); var cands []string; if fn := strings.TrimPrefix(tid, "up-"); fn != "" && fn != "." && fn != ".." && !strings.ContainsAny(fn, `/\`) && filepath.Base(fn) == fn { cands = append(cands, filepath.Join(dir, fn)) }; var snap core.HudSnapshot; if core.ReadJSONSafe(core.SnapshotCachePath(cid), &snap) == nil { for _, m := range snap.SessionMedia { if (m.ID == tid || m.Name == tid || m.Path == tid) && m.Path != "" { cands = append(cands, m.Path) } } }; for _, c := range cands { if safeRmInside(dir, c, true) { return nil } }; if fbRmStaged(cid, tid) == nil { return nil }; return fmt.Errorf("actions: session media %q not found", tid) }
func fbClearMedia(cid string) error { dir := filepath.Clean(filepath.Join(core.BrainDir(cid), ".user_uploaded")); ents, err := os.ReadDir(dir); if err != nil { if os.IsNotExist(err) { return nil }; return err }; for _, e := range ents { if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") { safeRmInside(dir, filepath.Join(dir, e.Name()), true) } }; return nil }
func loadList[T any](p, key string) []T { var raw json.RawMessage; if core.ReadJSONSafe(p, &raw) != nil || len(raw) == 0 { return nil }; if strings.HasPrefix(strings.TrimSpace(string(raw)), "[") { var out []T; _ = json.Unmarshal(raw, &out); return out }; var env map[string]json.RawMessage; if json.Unmarshal(raw, &env) == nil { var out []T; _ = json.Unmarshal(env[key], &out); return out }; return nil }
func saveList[T any](p, key string, list []T) error { var raw json.RawMessage; if core.ReadJSONSafe(p, &raw) == nil && strings.HasPrefix(strings.TrimSpace(string(raw)), "{") { return core.WriteJSONAtomic(p, map[string]any{key: list}) }; return core.WriteJSONAtomic(p, list) }
func loadStagedItems(cid string) []core.StagedMediaItem { return loadList[core.StagedMediaItem](core.StagedManifestPath(cid), "items") }
func saveStagedItems(cid string, items []core.StagedMediaItem) error { for i := range items { items[i].Index = i + 1 }; return saveList(core.StagedManifestPath(cid), "items", items) }
func loadStashes() []core.StashEntry { return loadList[core.StashEntry](core.StashesIndexPath(), "stashes") }
func matchStaged(it core.StagedMediaItem, idx int, key string) bool { ck := strings.TrimPrefix(strings.TrimSpace(key), "#"); if it.Index > 0 { idx = it.Index }; return it.ID == key || it.ID == ck || strconv.Itoa(idx) == ck || it.Name == key }
func fbStageShot(cid, src string, now time.Time) error { c := filepath.Clean(core.ExpandHome(src)); info, err := os.Stat(c); if err != nil { return err }; items := loadStagedItems(cid); mime := "image/png"; switch strings.ToLower(filepath.Ext(c)) { case ".jpg", ".jpeg": mime = "image/jpeg"; case ".gif": mime = "image/gif"; case ".webp": mime = "image/webp" }; return saveStagedItems(cid, append(items, core.StagedMediaItem{ID: fmt.Sprintf("img-%d", len(items)+1), Index: len(items) + 1, Name: filepath.Base(c), Path: c, Mime: mime, Bytes: info.Size(), EstTokens: max(258, int(info.Size()/750)), Source: "screenshot", CreatedAt: now})) }
func fbRmStaged(cid, key string) error { dir, rm := filepath.Clean(core.StagedMediaDir(cid)), false; var kept []core.StagedMediaItem; for i, it := range loadStagedItems(cid) { if !rm && matchStaged(it, i+1, key) { rm = true; safeRmInside(dir, it.Path, false); continue }; kept = append(kept, it) }; if !rm { return fmt.Errorf("actions: staged attachment %q not found", key) }; return saveStagedItems(cid, kept) }
func fbClearStaged(cid string) error { dir := filepath.Clean(core.StagedMediaDir(cid)); var kept []core.StagedMediaItem; for _, it := range loadStagedItems(cid) { if it.Pinned { kept = append(kept, it) } else { safeRmInside(dir, it.Path, false) } }; return saveStagedItems(cid, kept) }
func fbPinStaged(cid, key string) (*core.StagedMediaItem, error) { items := loadStagedItems(cid); for i := range items { if matchStaged(items[i], i+1, key) { items[i].Pinned = !items[i].Pinned; if err := saveStagedItems(cid, items); err != nil { return nil, err }; cp := items[i]; return &cp, nil } }; return nil, fmt.Errorf("actions: staged attachment %q not found", key) }
func fbPopStash(id, cid string) (*core.StashEntry, error) { var found *core.StashEntry; var kept []core.StashEntry; for _, s := range loadStashes() { if found == nil && s.ID == id { cp := s; found = &cp; continue }; kept = append(kept, s) }; if found == nil { return nil, fmt.Errorf("actions: stash %q not found", id) }; if len(found.MediaItems) > 0 { _ = saveStagedItems(cid, append(loadStagedItems(cid), found.MediaItems...)) }; if err := saveList(core.StashesIndexPath(), "stashes", kept); err != nil { return nil, err }; return found, nil }
func fbRmStash(id string) error { var kept []core.StashEntry; rm := false; for _, s := range loadStashes() { if !rm && s.ID == id { rm = true; continue }; kept = append(kept, s) }; if !rm { return fmt.Errorf("actions: stash %q not found", id) }; return saveList(core.StashesIndexPath(), "stashes", kept) }
