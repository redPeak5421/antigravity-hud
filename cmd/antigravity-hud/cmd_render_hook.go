package main

import (
	"context"; "encoding/json"; "flag"; "fmt"; "io"; "os"; "os/exec"; "path/filepath"; "runtime"; "slices"; "strings"; "sync"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/checkpoint"; "github.com/redpeak5421/antigravity-hud/internal/config"; "github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/hooks"; "github.com/redpeak5421/antigravity-hud/internal/installer"; "github.com/redpeak5421/antigravity-hud/internal/media"; "github.com/redpeak5421/antigravity-hud/internal/render"
	"github.com/redpeak5421/antigravity-hud/internal/stash"; "github.com/redpeak5421/antigravity-hud/internal/telemetry"; "github.com/redpeak5421/antigravity-hud/internal/width"
)

const clipboardCacheTTL, bgRefreshLockTTL = 3 * time.Second, 5 * time.Second

type shotCacheRec struct { ConvID string `json:"conv_id"`; Dirs []string `json:"dirs"`; Mtimes []int64 `json:"mtimes"`; StagedMtime int64 `json:"staged_mtime"`; Shot *core.SessionMediaItem `json:"shot,omitempty"` }

var ( shotMu sync.Mutex; shotMemo = map[string]shotCacheRec{} )

func runRender(ctx context.Context, args []string, r io.Reader, w io.Writer) {
	dockActive := os.Getenv("AGY_HUD_DOCK_ACTIVE") == "1"; defer func() { if recover() != nil && !dockActive { _, _ = fmt.Fprintln(w, "✦ Antigravity HUD") } }()
	if installer.CleanupIfPluginRemoved() { return }
	if installer.ShouldAutoInstall() { _, _ = installer.EnsureInstalled() }
	var presetOv, themeOv string; var widthOv int
	if len(args) > 0 { fs := flag.NewFlagSet("render", flag.ContinueOnError); fs.SetOutput(io.Discard); fs.StringVar(&presetOv, "preset", "", ""); fs.StringVar(&themeOv, "theme", "", ""); fs.IntVar(&widthOv, "width", 0, ""); _ = fs.Parse(args) }
	status, parseErr := core.ParseStatusLineStdin(r); if status == nil { status = &core.StatusLineData{} }; cfg := config.Load(status.EffectiveProjectDir())
	if strings.TrimSpace(presetOv) != "" { cfg = core.ApplyPreset(cfg, core.NormalizePreset(presetOv)) }
	if strings.TrimSpace(themeOv) != "" { cfg.Theme = strings.ToLower(strings.TrimSpace(themeOv)); cfg = config.Validate(cfg) }
	termW := widthOv; if termW <= 0 { termW = width.ResolveWidth(status.TerminalWidth) }
	if parseErr != nil { if dockActive { return }; out := render.Render(&core.HudSnapshot{GeneratedAt: time.Now().UTC(), TerminalWidth: termW, Status: status, Config: cfg}); if strings.TrimSpace(out.Text) == "" { _, _ = fmt.Fprintln(w, "✦ Antigravity HUD") } else { _, _ = fmt.Fprintln(w, out.Text) }; return }
	if dockActive && strings.TrimSpace(status.ConversationID) == "" && strings.TrimSpace(status.SessionID) == "" && strings.TrimSpace(status.CWD) == "" && status.Model == nil && status.ContextWindow == nil && status.Workspace == nil { return }
	snap, _ := telemetry.CollectSnapshot(ctx, status, cfg); if snap == nil { snap = &core.HudSnapshot{GeneratedAt: time.Now().UTC(), TerminalWidth: termW, Status: status, Config: cfg} }; snap.TerminalWidth = termW; updated := false
	if ppid, wrapID := os.Getppid(), strings.TrimSpace(os.Getenv("AGY_HUD_WRAP_ID")); !dockActive && snap.ConversationID != "" {
		needPPID := ppid > 1 && (runtime.GOOS != "windows" || wrapID == "" || snap.UI.HostPID <= 0)
		if snap.UI.WrapID != wrapID || (needPPID && snap.UI.HostPID != ppid) {
			sp := core.SessionStatePath(snap.ConversationID); ui, hasF := core.ReadJSONOptional(sp, snap.UI); reentered := (wrapID != "" && ui.WrapID != wrapID) || (wrapID == "" && (ui.WrapID != "" || (runtime.GOOS != "windows" && ppid > 1 && ui.HostPID > 1 && ui.HostPID != ppid)))
			uiNeedPPID := ppid > 1 && (runtime.GOOS != "windows" || wrapID == "" || ui.HostPID <= 0)
			if reentered || (uiNeedPPID && ui.HostPID != ppid) || ui.WrapID != wrapID { if hasF && telemetry.IsUserConfigNewer(ui, sp) { ui.ActivePreset, ui.ActiveTheme, ui.ActiveLanguage = "", "", "" }; if reentered { ui.OpenDrawer, ui.PreviewMediaID = core.DrawerNone, "" }; if ui.ToastExpiresAt != nil && !ui.ToastExpiresAt.After(time.Now()) { ui.ToastMessage, ui.ToastExpiresAt = "", nil }; ui.ConversationID, ui.WrapID, ui.UpdatedAt = snap.ConversationID, wrapID, time.Now().UTC(); if ppid > 1 { ui.HostPID = ppid }; if !ui.OpenDrawer.IsValid() || ui.OpenDrawer == "" { ui.OpenDrawer = core.DrawerNone }; if core.WriteJSONAtomic(sp, ui) == nil { telemetry.InvalidateUICache(snap.ConversationID); snap.UI, snap.Config, updated = ui, telemetry.ResolveEffectiveAppearance(cfg, ui, sp), true } }
		}
	}
	if os.Getenv("AGY_HUD_MOCK_CLIPBOARD") != "" && snap.Config.Display.ShowClipboard { if clip, err := media.ProbeClipboard(false); err == nil && clip != nil { snap.Clipboard, updated = clip, true } }
	if snap.Config.Display.ShowRecentScreenshots && snap.Config.Preset != core.PresetZen { if shot := fastLatestRecentScreenshot(snap.ConversationID); shot != nil { snap.RecentScreenshot, updated = shot, true } }
	if updated && snap.ConversationID != "" { _ = core.WriteJSONCompactAtomic(core.SnapshotCachePath(snap.ConversationID), snap) }
	if snap.Config.Preset != core.PresetZen && (snap.Config.Display.ShowClipboard || snap.Config.Display.ShowRecentScreenshots) { maybeSpawnBgCacheRefresh() }
	if dockActive { return }
	if strings.TrimSpace(presetOv) != "" { snap.Config = core.ApplyPreset(snap.Config, core.NormalizePreset(presetOv)); snap.UI.ActivePreset = snap.Config.Preset }; if strings.TrimSpace(themeOv) != "" { snap.Config.Theme, snap.UI.ActiveTheme = cfg.Theme, cfg.Theme }
	out := render.Render(snap); lines, rects, joined := out.Lines, out.Rects, out.Text
	if d := snap.UI.OpenDrawer; d != "" && d != core.DrawerNone && d.IsValid() {
		if d == core.DrawerCheckpoints { if len(snap.Checkpoints) == 0 { if chk, e := checkpoint.List(snap.ConversationID); e == nil && len(chk) > 0 { snap.Checkpoints = chk } }; if len(snap.Stashes) == 0 { if st, e := stash.List(); e == nil && len(st) > 0 { snap.Stashes = st } } }
		if dr := render.RenderDrawer(snap, d, termW); len(dr.Lines) > 0 { baseY := len(lines); rects = append(append([]core.Rect(nil), rects...), dr.Rects...); for i := len(out.Rects); i < len(rects); i++ { rects[i].Y += baseY }; lines = append(append([]string(nil), lines...), dr.Lines...); joined = strings.Join(lines, "\n") }
	}
	if len(lines) == 0 || strings.TrimSpace(joined) == "" { _, _ = fmt.Fprintln(w, "✦ Antigravity HUD"); return }
	if os.Getenv("AGY_HUD_PTY_ACTIVE") == "1" { wid := os.Getenv("AGY_HUD_WRAP_ID"); plain := make([]string, len(lines)); for i, ln := range lines { plain[i] = width.StripANSI(ln) }; _ = core.WriteJSONCompactAtomic(core.PtyHitmapPath(wid), core.PtyHitmap{SessionID: snap.ConversationID, WrapID: wid, Width: termW, LineCount: len(lines), PlainLines: plain, StyledLines: lines, Rects: rects, UpdatedAt: time.Now().UTC()}) }
	_, _ = fmt.Fprintln(w, joined)
}
func runHook(ctx context.Context, args []string, r io.Reader, w io.Writer) {
	ev := ""; if len(args) > 0 { ev = strings.ToLower(strings.TrimSpace(args[0])) }; defer func() { if recover() != nil { writeSafeHookFallback(w, ev) } }()
	if installer.ShouldAutoInstall() { _, _ = installer.EnsureInstalled() }
	in, _ := core.ParseHookStdin(r); if in == nil { in = &core.HookInput{} }; cfg := config.Load(in.EffectiveProjectDir())
	out := hooks.Dispatch(ctx, ev, in, hooks.HooksDeps{Config: &cfg, CreateCheckpoint: func(cid, pd, pr string) (*core.CheckpointEntry, error) { return checkpoint.Create(cid, pd, pr, cfg.Checkpoints) }, ConsumeStagedMedia: media.ConsumeForInvocation})
	norm := strings.ReplaceAll(ev, "_", "-")
	if (norm == "session-start" || norm == "sessionstart") && os.Remove(installer.FreshWiredMarkerPath()) == nil {
		msg := fmt.Sprintf("> **✦ Antigravity HUD v%s auto-installed!** Run `/statusline on` or reopen `agy` once if the HUD bar isn't visible yet.", core.Version)
		if os.Getenv("AGY_HUD_PTY_ACTIVE") != "1" {
			if runtime.GOOS == "windows" {
				msg += " Open a new terminal tab once to activate direct mouse-click drawers."
			} else {
				msg += " Open a new terminal tab (or `source ~/.zshrc`) once to activate direct mouse-click drawers."
			}
		}
		out.InjectSteps = append(out.InjectSteps, core.NewUserMarkdownHookOutput(msg, "").InjectSteps...)
	}
	if json.NewEncoder(w).Encode(out) != nil { writeSafeHookFallback(w, ev) }
	if (norm == "session-start" || norm == "sessionstart" || norm == "post-invocation" || norm == "postinvocation") && (cfg.Display.ShowClipboard || cfg.Display.ShowRecentScreenshots) {
		if os.Getenv("AGY_HUD_MOCK_CLIPBOARD") != "" { if cfg.Display.ShowClipboard { _, _ = media.ProbeClipboard(false) } } else { maybeSpawnBgCacheRefresh() }
	}
}
func writeSafeHookFallback(w io.Writer, ev string) {
	if w == nil { return }; out := core.NewEmptyHookOutput()
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(ev), "_", "-")) { case "pre-tool", "pre-tool-use", "pretooluse": out = core.NewAllowHookOutput(); case "stop": out = core.NewStopHookOutput() }
	_ = json.NewEncoder(w).Encode(out)
}
func statMtime(p string) int64 { if i, e := os.Stat(p); e == nil { return i.ModTime().UnixNano() }; return 0 }
func fastLatestRecentScreenshot(convID string) *core.SessionMediaItem {
	if strings.TrimSpace(os.Getenv("AGY_HUD_SCREENSHOT_DIR")) != "" { s, _ := media.LatestRecentScreenshot(media.DefaultScreenshotWindow, convID); return s }
	home := core.HomeDir(); var dirs []string; addDir := func(p string) { if p != "" && !slices.Contains(dirs, p) { dirs = append(dirs, p) } }
	if runtime.GOOS == "darwin" { var l struct{ Location string `json:"location"` }; if core.ReadJSONSafe(filepath.Join(core.CacheDir(), "screencapture-loc.json"), &l) == nil && strings.TrimSpace(l.Location) != "" { addDir(filepath.Clean(core.ExpandHome(l.Location))) } } else if runtime.GOOS == "windows" { if od := strings.TrimSpace(os.Getenv("OneDrive")); od != "" { addDir(filepath.Join(od, "Pictures", "Screenshots")) } } else if xd := strings.TrimSpace(os.Getenv("XDG_PICTURES_DIR")); xd != "" { addDir(filepath.Join(filepath.Clean(core.ExpandHome(xd)), "Screenshots")) }
	addDir(filepath.Join(home, "Pictures", "Screenshots")); addDir(filepath.Join(home, "Desktop"))
	mtimes, stMtime := make([]int64, len(dirs)), statMtime(core.StagedManifestPath(convID)); for i, d := range dirs { mtimes[i] = statMtime(d) }
	cacheP := filepath.Join(core.CacheDir(), "recent-shot-"+core.SanitizeID(convID)+".json")
	checkCache := func(rec shotCacheRec) (*core.SessionMediaItem, bool) { if rec.ConvID != convID || rec.StagedMtime != stMtime || !slices.Equal(rec.Dirs, dirs) || !slices.Equal(rec.Mtimes, mtimes) { return nil, false }; if rec.Shot == nil || time.Since(rec.Shot.CreatedAt) > media.DefaultScreenshotWindow { return nil, true }; if statMtime(rec.Shot.Path) == 0 { return nil, false }; cp := *rec.Shot; return &cp, true }
	shotMu.Lock(); if rec, ok := shotMemo[cacheP]; ok { if s, hit := checkCache(rec); hit { shotMu.Unlock(); return s } }; shotMu.Unlock()
	var disk shotCacheRec; if core.ReadJSONSafe(cacheP, &disk) == nil { if s, hit := checkCache(disk); hit { shotMu.Lock(); shotMemo[cacheP] = disk; shotMu.Unlock(); return s } }
	best, _ := media.LatestRecentScreenshot(media.DefaultScreenshotWindow, convID)
	rec := shotCacheRec{ConvID: convID, Dirs: dirs, Mtimes: mtimes, StagedMtime: stMtime, Shot: best}
	shotMu.Lock(); if len(shotMemo) >= 32 { clear(shotMemo) }; shotMemo[cacheP] = rec; shotMu.Unlock(); _ = core.WriteJSONCompactAtomic(cacheP, rec); return best
}
func maybeSpawnBgCacheRefresh() {
	if os.Getenv("AGY_HUD_DISABLE_BG_REFRESH") == "1" || os.Getenv("AGY_HUD_MOCK_CLIPBOARD") != "" { return }
	if i, e := os.Stat(core.ClipboardCachePath()); e == nil && time.Since(i.ModTime()) < clipboardCacheTTL { return }
	lp := filepath.Join(core.CacheDir(), "bg-refresh.lock"); if i, e := os.Stat(lp); e == nil && time.Since(i.ModTime()) < bgRefreshLockTTL { return }
	exe, err := os.Executable(); if err != nil || strings.TrimSpace(exe) == "" || isTestExecutable(exe) { return }
	_ = os.MkdirAll(core.CacheDir(), 0o700); _ = os.WriteFile(lp, []byte("1"), 0o600); c := exec.Command(exe, "media", "refresh-cache", "--bg"); core.ConfigureBackgroundCmd(c); if c.Start() == nil && c.Process != nil { _ = c.Process.Release() }
}
func isTestExecutable(p string) bool { b := strings.ToLower(filepath.Base(p)); return strings.HasSuffix(b, ".test") || strings.HasSuffix(b, ".test.exe") || strings.Contains(filepath.ToSlash(p), "/go-build") }
