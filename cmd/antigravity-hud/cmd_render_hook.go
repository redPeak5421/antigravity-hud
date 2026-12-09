package main

import (
	"context"; "encoding/json"; "flag"; "fmt"; "io"; "os"; "os/exec"; "path/filepath"; "runtime"; "sort"; "strings"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/checkpoint"; "github.com/redpeak5421/antigravity-hud/internal/config"; "github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/hooks"; "github.com/redpeak5421/antigravity-hud/internal/installer"; "github.com/redpeak5421/antigravity-hud/internal/media"; "github.com/redpeak5421/antigravity-hud/internal/render"
	"github.com/redpeak5421/antigravity-hud/internal/stash"; "github.com/redpeak5421/antigravity-hud/internal/telemetry"; "github.com/redpeak5421/antigravity-hud/internal/width"
)

const clipboardCacheTTL, bgRefreshLockTTL = 3 * time.Second, 5 * time.Second

func runRender(ctx context.Context, args []string, r io.Reader, w io.Writer) {
	dockActive := os.Getenv("AGY_HUD_DOCK_ACTIVE") == "1"; defer func() { if recover() != nil && !dockActive { _, _ = fmt.Fprintln(w, "✦ Antigravity HUD") } }()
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
		sp := core.SessionStatePath(snap.ConversationID); ui, hasF := core.ReadJSONOptional(sp, snap.UI); reentered := (wrapID != "" && ui.WrapID != wrapID) || (wrapID == "" && (ui.WrapID != "" || (runtime.GOOS != "windows" && ppid > 1 && ui.HostPID > 1 && ui.HostPID != ppid)))
		if reentered || (ppid > 1 && ui.HostPID != ppid) || ui.WrapID != wrapID { if hasF && telemetry.IsUserConfigNewer(ui, sp) { ui.ActivePreset, ui.ActiveTheme, ui.ActiveLanguage = "", "", "" }; if reentered { ui.OpenDrawer, ui.PreviewMediaID = core.DrawerNone, "" }; if ui.ToastExpiresAt != nil && !ui.ToastExpiresAt.After(time.Now()) { ui.ToastMessage, ui.ToastExpiresAt = "", nil }; ui.ConversationID, ui.WrapID, ui.UpdatedAt = snap.ConversationID, wrapID, time.Now().UTC(); if ppid > 1 { ui.HostPID = ppid }; if !ui.OpenDrawer.IsValid() || ui.OpenDrawer == "" { ui.OpenDrawer = core.DrawerNone }; if core.WriteJSONAtomic(sp, ui) == nil { telemetry.InvalidateUICache(snap.ConversationID); snap.UI, snap.Config, updated = ui, telemetry.ResolveEffectiveAppearance(cfg, ui, sp), true } }
	}
	if os.Getenv("AGY_HUD_MOCK_CLIPBOARD") != "" && snap.Config.Display.ShowClipboard { if clip, err := media.ProbeClipboard(false); err == nil && clip != nil { snap.Clipboard, updated = clip, true } }
	if snap.Config.Display.ShowRecentScreenshots && snap.Config.Preset != core.PresetZen { if shot := fastLatestRecentScreenshot(snap.ConversationID); shot != nil { snap.RecentScreenshot, updated = shot, true } }
	if updated && snap.ConversationID != "" { _ = core.WriteJSONCompactAtomic(core.SnapshotCachePath(snap.ConversationID), snap) }
	if snap.Config.Preset != core.PresetZen && (snap.Config.Display.ShowClipboard || snap.Config.Display.ShowRecentScreenshots) { maybeSpawnBgCacheRefresh() }
	if dockActive { return }
	if strings.TrimSpace(presetOv) != "" { snap.Config = core.ApplyPreset(snap.Config, core.NormalizePreset(presetOv)); snap.UI.ActivePreset = snap.Config.Preset }; if strings.TrimSpace(themeOv) != "" { snap.Config.Theme, snap.UI.ActiveTheme = cfg.Theme, cfg.Theme }
	out := render.Render(snap); lines, rects := out.Lines, out.Rects
	if d := snap.UI.OpenDrawer; d != "" && d != core.DrawerNone && d.IsValid() {
		if d == core.DrawerCheckpoints { if len(snap.Checkpoints) == 0 { if chk, e := checkpoint.List(snap.ConversationID); e == nil && len(chk) > 0 { snap.Checkpoints = chk } }; if len(snap.Stashes) == 0 { if st, e := stash.List(); e == nil && len(st) > 0 { snap.Stashes = st } } }
		if dr := render.RenderDrawer(snap, d, termW); len(dr.Lines) > 0 { baseY := len(lines); rects = append(append([]core.Rect(nil), rects...), dr.Rects...); for i := len(out.Rects); i < len(rects); i++ { rects[i].Y += baseY }; lines = append(append([]string(nil), lines...), dr.Lines...) }
	}
	joined := strings.Join(lines, "\n"); if len(lines) == 0 || strings.TrimSpace(joined) == "" { _, _ = fmt.Fprintln(w, "✦ Antigravity HUD"); return }
	if os.Getenv("AGY_HUD_PTY_ACTIVE") == "1" { wid := os.Getenv("AGY_HUD_WRAP_ID"); plain := make([]string, len(lines)); for i, ln := range lines { plain[i] = width.StripANSI(ln) }; _ = core.WriteJSONCompactAtomic(core.PtyHitmapPath(wid), core.PtyHitmap{SessionID: snap.ConversationID, WrapID: wid, Width: termW, LineCount: len(lines), PlainLines: plain, StyledLines: lines, Rects: rects, UpdatedAt: time.Now().UTC()}) }
	_, _ = fmt.Fprintln(w, joined)
}
func runHook(ctx context.Context, args []string, r io.Reader, w io.Writer) {
	ev := ""; if len(args) > 0 { ev = strings.ToLower(strings.TrimSpace(args[0])) }; defer func() { if recover() != nil { writeSafeHookFallback(w, ev) } }()
	if installer.ShouldAutoInstall() { _, _ = installer.EnsureInstalled() }
	in, _ := core.ParseHookStdin(r); if in == nil { in = &core.HookInput{} }; cfg := config.Load(in.EffectiveProjectDir())
	out := hooks.Dispatch(ctx, ev, in, hooks.HooksDeps{Config: &cfg, CreateCheckpoint: func(cid, pd, pr string) (*core.CheckpointEntry, error) { return checkpoint.Create(cid, pd, pr, cfg.Checkpoints) }, ConsumeStagedMedia: media.ConsumeForInvocation})
	if n := strings.ReplaceAll(ev, "_", "-"); n == "session-start" || n == "sessionstart" {
		if fp := installer.FreshWiredMarkerPath(); os.Remove(fp) == nil {
			msg := fmt.Sprintf("> **✦ Antigravity HUD v%s auto-installed!** Run `/statusline on` or reopen `agy` once if the HUD bar isn't visible yet.", core.Version)
			if os.Getenv("AGY_HUD_PTY_ACTIVE") != "1" {
				msg += " Open a new terminal tab (or `source ~/.zshrc`) once to activate direct mouse-click drawers."
			}
			out.InjectSteps = append(out.InjectSteps, core.NewUserMarkdownHookOutput(msg, "").InjectSteps...)
		}
	}
	if json.NewEncoder(w).Encode(out) != nil { writeSafeHookFallback(w, ev) }
	if n := strings.ReplaceAll(ev, "_", "-"); (n == "session-start" || n == "sessionstart" || n == "post-invocation" || n == "postinvocation") && (cfg.Display.ShowClipboard || cfg.Display.ShowRecentScreenshots) {
		if os.Getenv("AGY_HUD_MOCK_CLIPBOARD") != "" { if cfg.Display.ShowClipboard { _, _ = media.ProbeClipboard(false) } } else { maybeSpawnBgCacheRefresh() }
	}
}
func writeSafeHookFallback(w io.Writer, ev string) {
	if w == nil { return }; out := core.NewEmptyHookOutput()
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(ev), "_", "-")) { case "pre-tool", "pre-tool-use", "pretooluse": out = core.NewAllowHookOutput(); case "stop": out = core.NewStopHookOutput() }
	_ = json.NewEncoder(w).Encode(out)
}
func fastLatestRecentScreenshot(convID string) *core.SessionMediaItem {
	locP := filepath.Join(core.CacheDir(), "screencapture-loc.json")
	if strings.TrimSpace(os.Getenv("AGY_HUD_SCREENSHOT_DIR")) != "" { s, _ := media.LatestRecentScreenshot(media.DefaultScreenshotWindow, convID); return s }
	if i, e := os.Stat(locP); e == nil && time.Since(i.ModTime()) < 55*time.Second { s, _ := media.LatestRecentScreenshot(media.DefaultScreenshotWindow, convID); return s }
	cutoff, sp, sh, home := time.Now().Add(-media.DefaultScreenshotWindow), map[string]struct{}{}, map[string]struct{}{}, core.HomeDir()
	if st, err := media.ListStaged(convID); err == nil { for _, it := range st { if it.Path != "" { sp[filepath.Clean(it.Path)] = struct{}{} }; if it.SHA256 != "" { sh[it.SHA256] = struct{}{} } } }
	type ds struct{ p string; ded bool }; var dirs []ds
	if runtime.GOOS == "darwin" { var l struct{ Location string `json:"location"` }; if core.ReadJSONSafe(locP, &l) == nil && strings.TrimSpace(l.Location) != "" { c := filepath.Clean(core.ExpandHome(l.Location)); dirs = append(dirs, ds{c, c != filepath.Join(home, "Desktop")}) } }
	dirs = append(dirs, ds{filepath.Join(home, "Pictures", "Screenshots"), true}, ds{filepath.Join(home, "Desktop"), false}); var cands []core.SessionMediaItem; seen := map[string]struct{}{}
	for _, d := range dirs {
		es, err := os.ReadDir(d.p); if err != nil { continue }
		for _, e := range es {
			n := e.Name(); ext := strings.ToLower(filepath.Ext(n)); if e.IsDir() || strings.HasPrefix(n, ".") || (ext != ".png" && ext != ".jpg" && ext != ".jpeg" && ext != ".webp" && ext != ".gif") { continue }
			if !d.ded { ln := strings.ToLower(n); ok := false; for _, p := range []string{"screenshot", "screen shot", "screen_shot", "cleanshot", "flameshot", "captura", "bildschirmfoto", "截屏", "截图", "屏幕快照", "スクリーンショット", "화면"} { if strings.Contains(ln, p) { ok = true; break } }; if !ok { continue } }
			full := filepath.Clean(filepath.Join(d.p, n)); if _, dup := seen[full]; dup { continue }; seen[full] = struct{}{}; if _, ok := sp[full]; ok { continue }
			info, ie := e.Info(); if ie != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.ModTime().Before(cutoff) { continue }
			hdr, he := media.InspectImageFile(full); if he != nil { continue }; sum := ""; if info.Size() <= 16<<20 { sum, _, _ = media.SHA256File(full) }
			if sum != "" { if _, ok := sh[sum]; ok { continue } }; id := "shot-" + core.SanitizeID(n); if len(sum) >= 8 { id = "shot-" + sum[:8] }
			cands = append(cands, core.SessionMediaItem{ID: id, Name: n, Path: full, URI: "file://" + full, Mime: hdr.Mime, Width: hdr.Width, Height: hdr.Height, Bytes: info.Size(), EstTokens: hdr.EstTokens, SHA256: sum, Source: "screenshot", CreatedAt: info.ModTime().UTC()})
		}
	}
	if len(cands) == 0 { return nil }; sort.Slice(cands, func(i, j int) bool { return cands[i].CreatedAt.After(cands[j].CreatedAt) }); return &cands[0]
}
func maybeSpawnBgCacheRefresh() {
	if os.Getenv("AGY_HUD_DISABLE_BG_REFRESH") == "1" || os.Getenv("AGY_HUD_MOCK_CLIPBOARD") != "" { return }
	if i, e := os.Stat(core.ClipboardCachePath()); e == nil && time.Since(i.ModTime()) < clipboardCacheTTL { return }
	lp := filepath.Join(core.CacheDir(), "bg-refresh.lock"); if i, e := os.Stat(lp); e == nil && time.Since(i.ModTime()) < bgRefreshLockTTL { return }
	exe, err := os.Executable(); if err != nil || strings.TrimSpace(exe) == "" || isTestExecutable(exe) { return }
	_ = os.MkdirAll(core.CacheDir(), 0o700); _ = os.WriteFile(lp, []byte("1"), 0o600); if c := exec.Command(exe, "media", "refresh-cache", "--bg"); c.Start() == nil && c.Process != nil { _ = c.Process.Release() }
}
func isTestExecutable(p string) bool { b := strings.ToLower(filepath.Base(p)); return strings.HasSuffix(b, ".test") || strings.HasSuffix(b, ".test.exe") || strings.Contains(filepath.ToSlash(p), "/go-build") }
