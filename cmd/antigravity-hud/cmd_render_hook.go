package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/checkpoint"
	"github.com/redpeak5421/antigravity-hud/internal/config"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/hooks"
	"github.com/redpeak5421/antigravity-hud/internal/media"
	"github.com/redpeak5421/antigravity-hud/internal/render"
	"github.com/redpeak5421/antigravity-hud/internal/stash"
	"github.com/redpeak5421/antigravity-hud/internal/telemetry"
	"github.com/redpeak5421/antigravity-hud/internal/width"
)

const (
	clipboardCacheTTL = 3 * time.Second
	bgRefreshLockTTL  = 5 * time.Second
)

func runRender(ctx context.Context, args []string, r io.Reader, w io.Writer) {
	dockActive := os.Getenv("AGY_HUD_DOCK_ACTIVE") == "1"

	defer func() {
		if rec := recover(); rec != nil {
			if !dockActive {
				_, _ = fmt.Fprintln(w, "✦ Antigravity HUD")
			}
		}
	}()

	var presetOverride, themeOverride string
	var widthOverride int
	if len(args) > 0 {
		fs := flag.NewFlagSet("render", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.StringVar(&presetOverride, "preset", "", "Override preset")
		fs.StringVar(&themeOverride, "theme", "", "Override theme")
		fs.IntVar(&widthOverride, "width", 0, "Override width")
		_ = fs.Parse(args)
	}

	status, parseErr := core.ParseStatusLineStdin(r)
	if status == nil {
		status = &core.StatusLineData{}
	}

	projectDir := status.EffectiveProjectDir()
	cfg := config.Load(projectDir)
	if strings.TrimSpace(presetOverride) != "" {
		cfg = core.ApplyPreset(cfg, core.NormalizePreset(presetOverride))
	}
	if strings.TrimSpace(themeOverride) != "" {
		cfg.Theme = strings.ToLower(strings.TrimSpace(themeOverride))
		cfg = config.Validate(cfg)
	}

	stdinW := status.TerminalWidth
	if widthOverride > 0 {
		stdinW = widthOverride
	}
	termW := width.ResolveWidth(stdinW)
	if widthOverride > 0 {
		termW = widthOverride
	}

	// Fast circuit-breaker fallback on corrupt stdin JSON without touching session caches.
	if parseErr != nil {
		if dockActive {
			return
		}
		snap := &core.HudSnapshot{
			GeneratedAt:   time.Now().UTC(),
			TerminalWidth: termW,
			Status:        status,
			Config:        cfg,
		}
		out := render.Render(snap)
		if strings.TrimSpace(out.Text) == "" {
			_, _ = fmt.Fprintln(w, "✦ Antigravity HUD")
			return
		}
		_, _ = fmt.Fprintln(w, out.Text)
		return
	}

	// When companion dock owns HUD rendering, skip empty-stdin renders completely while
	// still letting real agy statusLine telemetry update the shared snapshot cache for `dock`.
	if dockActive && isEmptyStatusLineData(status) {
		return
	}

	snap, _ := telemetry.CollectSnapshot(ctx, status, cfg)
	if snap == nil {
		snap = &core.HudSnapshot{
			GeneratedAt:   time.Now().UTC(),
			TerminalWidth: termW,
			Status:        status,
			Config:        cfg,
		}
	}
	snap.TerminalWidth = termW

	snapshotUpdated := false

	// Record hosting `agy` PID once per session (0 writes in steady state) so out-of-band
	// OSC 8 `agy-hud://` actions can wake an idle `agy` statusLine immediately via SIGWINCH.
	if ppid := os.Getppid(); ppid > 1 && snap.ConversationID != "" && snap.UI.HostPID != ppid {
		statePath := core.SessionStatePath(snap.ConversationID)
		ui, _ := core.ReadJSONOptional(statePath, snap.UI)
		if ui.HostPID != ppid {
			ui.ConversationID = snap.ConversationID
			ui.HostPID = ppid
			if ui.OpenDrawer == "" {
				ui.OpenDrawer = core.DrawerNone
			}
			ui.UpdatedAt = time.Now().UTC()
			if err := core.WriteJSONAtomic(statePath, ui); err == nil {
				snap.UI = ui
				snapshotUpdated = true
			}
		}
	}

	// Hermetic test fast-path: $AGY_HUD_MOCK_CLIPBOARD reads local mock file in <0.05ms (zero osascript).
	if os.Getenv("AGY_HUD_MOCK_CLIPBOARD") != "" && snap.Config.Display.ShowClipboard {
		if clip, cerr := media.ProbeClipboard(false); cerr == nil && clip != nil {
			snap.Clipboard = clip
			snapshotUpdated = true
		}
	}

	// Pure <0.1ms os.ReadDir + mtime stat for recent un-staged screenshots (zero subprocess calls!).
	if snap.Config.Display.ShowRecentScreenshots && snap.Config.Preset != core.PresetZen {
		if shot := fastLatestRecentScreenshot(snap.ConversationID); shot != nil {
			snap.RecentScreenshot = shot
			snapshotUpdated = true
		}
	}

	if snapshotUpdated && snap.ConversationID != "" {
		_ = core.WriteJSONCompactAtomic(core.SnapshotCachePath(snap.ConversationID), snap)
	}

	// Non-blocking background cache refresh when clipboard or screenshot cache TTL > 3s.
	if snap.Config.Preset != core.PresetZen && (snap.Config.Display.ShowClipboard || snap.Config.Display.ShowRecentScreenshots) {
		maybeSpawnBgCacheRefresh()
	}

	// Hide duplicate internal statusLine output while `antigravity-hud wrap` displays the companion dock.
	if dockActive {
		return
	}

	out := render.Render(snap)
	combinedLines := append([]string(nil), out.Lines...)
	combinedRects := append([]core.Rect(nil), out.Rects...)
	if snap.UI.OpenDrawer != "" && snap.UI.OpenDrawer != core.DrawerNone && snap.UI.OpenDrawer.IsValid() {
		if snap.UI.OpenDrawer == core.DrawerCheckpoints {
			if len(snap.Checkpoints) == 0 {
				if chk, err := checkpoint.List(snap.ConversationID); err == nil && len(chk) > 0 {
					snap.Checkpoints = chk
				}
			}
			if len(snap.Stashes) == 0 {
				if stashes, err := stash.List(); err == nil && len(stashes) > 0 {
					snap.Stashes = stashes
				}
			}
		}
		drOut := render.RenderDrawer(snap, snap.UI.OpenDrawer, termW)
		if len(drOut.Lines) > 0 {
			baseY := len(combinedLines)
			for _, r := range drOut.Rects {
				r.Y += baseY
				combinedRects = append(combinedRects, r)
			}
			combinedLines = append(combinedLines, drOut.Lines...)
		}
	}
	if len(combinedLines) == 0 || strings.TrimSpace(strings.Join(combinedLines, "\n")) == "" {
		_, _ = fmt.Fprintln(w, "✦ Antigravity HUD")
		return
	}
	if os.Getenv("AGY_HUD_PTY_ACTIVE") == "1" {
		wrapID := os.Getenv("AGY_HUD_WRAP_ID")
		plainLines := make([]string, len(combinedLines))
		for i, ln := range combinedLines {
			plainLines[i] = width.StripANSI(ln)
		}
		_ = core.WriteJSONCompactAtomic(core.PtyHitmapPath(wrapID), core.PtyHitmap{
			SessionID:   snap.ConversationID,
			WrapID:      wrapID,
			Width:       termW,
			LineCount:   len(combinedLines),
			PlainLines:  plainLines,
			StyledLines: combinedLines,
			Rects:       combinedRects,
			UpdatedAt:   time.Now().UTC(),
		})
	}
	_, _ = fmt.Fprintln(w, strings.Join(combinedLines, "\n"))
}

func runHook(ctx context.Context, args []string, r io.Reader, w io.Writer) {
	event := ""
	if len(args) > 0 {
		event = strings.ToLower(strings.TrimSpace(args[0]))
	}

	defer func() {
		if rec := recover(); rec != nil {
			writeSafeHookFallback(w, event)
		}
	}()

	in, _ := core.ParseHookStdin(r)
	if in == nil {
		in = &core.HookInput{}
	}

	projectDir := in.EffectiveProjectDir()
	cfg := config.Load(projectDir)

	deps := hooks.HooksDeps{
		Config: &cfg,
		CreateCheckpoint: func(convID, projDir, prompt string) (*core.CheckpointEntry, error) {
			return checkpoint.Create(convID, projDir, prompt, cfg.Checkpoints)
		},
		ConsumeStagedMedia: func(convID string) ([]core.StagedMediaItem, error) {
			return media.ConsumeForInvocation(convID)
		},
	}

	out := hooks.Dispatch(ctx, event, in, deps)
	enc := json.NewEncoder(w)
	if err := enc.Encode(out); err != nil {
		writeSafeHookFallback(w, event)
	}

	// Refresh clipboard & screencapture caches asynchronously ONLY when explicitly enabled in config.
	switch strings.ReplaceAll(event, "_", "-") {
	case "session-start", "sessionstart", "post-invocation", "postinvocation":
		if cfg.Display.ShowClipboard || cfg.Display.ShowRecentScreenshots {
			if os.Getenv("AGY_HUD_MOCK_CLIPBOARD") != "" {
				if cfg.Display.ShowClipboard {
					_, _ = media.ProbeClipboard(false)
				}
			} else {
				maybeSpawnBgCacheRefresh()
			}
		}
	}
}

func writeSafeHookFallback(w io.Writer, event string) {
	if w == nil {
		return
	}
	norm := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(event), "_", "-"))
	var out core.HookOutput
	switch norm {
	case "pre-tool", "pre-tool-use", "pretooluse":
		out = core.NewAllowHookOutput()
	case "stop":
		out = core.NewStopHookOutput()
	default:
		out = core.NewEmptyHookOutput()
	}
	_ = json.NewEncoder(w).Encode(out)
}

// fastLatestRecentScreenshot performs a pure-Go <0.1ms directory scan without ever
// spawning `defaults read` synchronously on the hot `render` path.
func fastLatestRecentScreenshot(convID string) *core.SessionMediaItem {
	if strings.TrimSpace(os.Getenv("AGY_HUD_SCREENSHOT_DIR")) != "" {
		shot, _ := media.LatestRecentScreenshot(media.DefaultScreenshotWindow, convID)
		return shot
	}

	// If macOS screencapture-loc.json is warm (<55s), media.LatestRecentScreenshot will not spawn `defaults`.
	locCachePath := filepath.Join(core.CacheDir(), "screencapture-loc.json")
	if info, err := os.Stat(locCachePath); err == nil && time.Since(info.ModTime()) < 55*time.Second {
		shot, _ := media.LatestRecentScreenshot(media.DefaultScreenshotWindow, convID)
		return shot
	}

	// Otherwise scan cached custom location (if any) + ~/Pictures/Screenshots + ~/Desktop directly in pure Go!
	cutoff := time.Now().Add(-media.DefaultScreenshotWindow)
	stagedPaths := make(map[string]struct{})
	stagedHashes := make(map[string]struct{})
	if staged, err := media.ListStaged(convID); err == nil {
		for _, it := range staged {
			if it.Path != "" {
				stagedPaths[filepath.Clean(it.Path)] = struct{}{}
			}
			if it.SHA256 != "" {
				stagedHashes[it.SHA256] = struct{}{}
			}
		}
	}

	type dirEntrySpec struct {
		path      string
		dedicated bool
	}
	home := core.HomeDir()
	var dirs []dirEntrySpec
	if runtime.GOOS == "darwin" {
		var loc struct {
			Location string `json:"location"`
		}
		if err := core.ReadJSONSafe(locCachePath, &loc); err == nil && strings.TrimSpace(loc.Location) != "" {
			clean := filepath.Clean(core.ExpandHome(loc.Location))
			dirs = append(dirs, dirEntrySpec{
				path:      clean,
				dedicated: clean != filepath.Join(home, "Desktop"),
			})
		}
	}
	dirs = append(dirs,
		dirEntrySpec{path: filepath.Join(home, "Pictures", "Screenshots"), dedicated: true},
		dirEntrySpec{path: filepath.Join(home, "Desktop"), dedicated: false},
	)

	var candidates []core.SessionMediaItem
	seen := make(map[string]struct{})

	for _, d := range dirs {
		entries, err := os.ReadDir(d.path)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			name := ent.Name()
			if strings.HasPrefix(name, ".") || !isFastImageExt(name) {
				continue
			}
			if !d.dedicated && !looksLikeFastScreenshotName(name) {
				continue
			}
			full := filepath.Clean(filepath.Join(d.path, name))
			if _, dup := seen[full]; dup {
				continue
			}
			seen[full] = struct{}{}
			if _, st := stagedPaths[full]; st {
				continue
			}

			info, ierr := ent.Info()
			if ierr != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.ModTime().Before(cutoff) {
				continue
			}
			hdr, herr := media.InspectImageFile(full)
			if herr != nil {
				continue
			}
			var sum string
			if info.Size() <= 16<<20 {
				sum, _, _ = media.SHA256File(full)
			}
			if sum != "" {
				if _, st := stagedHashes[sum]; st {
					continue
				}
			}
			id := "shot-" + core.SanitizeID(name)
			if len(sum) >= 8 {
				id = "shot-" + sum[:8]
			}
			candidates = append(candidates, core.SessionMediaItem{
				ID:        id,
				Name:      name,
				Path:      full,
				URI:       "file://" + full,
				Mime:      hdr.Mime,
				Width:     hdr.Width,
				Height:    hdr.Height,
				Bytes:     info.Size(),
				EstTokens: hdr.EstTokens,
				SHA256:    sum,
				Source:    "screenshot",
				CreatedAt: info.ModTime().UTC(),
			})
		}
	}

	if len(candidates) == 0 {
		return nil
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].CreatedAt.After(candidates[j].CreatedAt)
	})
	newest := candidates[0]
	return &newest
}

func isFastImageExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		return true
	default:
		return false
	}
}

func looksLikeFastScreenshotName(name string) bool {
	lower := strings.ToLower(name)
	for _, pat := range []string{
		"screenshot", "screen shot", "screen_shot", "cleanshot", "flameshot",
		"captura", "bildschirmfoto", "截屏", "截图", "屏幕快照", "スクリーンショット", "화면",
	} {
		if strings.Contains(lower, pat) {
			return true
		}
	}
	return false
}

// maybeSpawnBgCacheRefresh checks cache & lockfile TTLs in <0.01ms (2 stat calls max)
// and spawns a non-blocking detached `antigravity-hud media refresh-cache --bg` helper
// only when the clipboard cache is older than 3s and no refresh has started in 5s.
func maybeSpawnBgCacheRefresh() {
	if os.Getenv("AGY_HUD_DISABLE_BG_REFRESH") == "1" || os.Getenv("AGY_HUD_MOCK_CLIPBOARD") != "" {
		return
	}
	if info, err := os.Stat(core.ClipboardCachePath()); err == nil && time.Since(info.ModTime()) < clipboardCacheTTL {
		return
	}
	lockPath := bgRefreshLockPath()
	if info, err := os.Stat(lockPath); err == nil && time.Since(info.ModTime()) < bgRefreshLockTTL {
		return
	}

	exe, err := os.Executable()
	if err != nil || strings.TrimSpace(exe) == "" || isTestExecutable(exe) {
		return
	}

	_ = os.MkdirAll(core.CacheDir(), 0o700)
	_ = os.WriteFile(lockPath, []byte("1"), 0o600)

	cmd := exec.Command(exe, "media", "refresh-cache", "--bg")
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err == nil && cmd.Process != nil {
		_ = cmd.Process.Release()
	}
}

func bgRefreshLockPath() string {
	return filepath.Join(core.CacheDir(), "bg-refresh.lock")
}

func isEmptyStatusLineData(s *core.StatusLineData) bool {
	if s == nil {
		return true
	}
	return strings.TrimSpace(s.ConversationID) == "" &&
		strings.TrimSpace(s.SessionID) == "" &&
		strings.TrimSpace(s.CWD) == "" &&
		s.Model == nil &&
		s.ContextWindow == nil &&
		s.Workspace == nil
}

func isTestExecutable(p string) bool {
	base := strings.ToLower(filepath.Base(p))
	if strings.HasSuffix(base, ".test") || strings.HasSuffix(base, ".test.exe") {
		return true
	}
	return strings.Contains(filepath.ToSlash(p), "/go-build")
}
