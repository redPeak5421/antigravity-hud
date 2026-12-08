package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/actions"
	"github.com/redpeak5421/antigravity-hud/internal/checkpoint"
	"github.com/redpeak5421/antigravity-hud/internal/config"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/installer"
	"github.com/redpeak5421/antigravity-hud/internal/media"
	"github.com/redpeak5421/antigravity-hud/internal/stash"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

func main() {
	os.Exit(runWithIO(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string) int {
	return runWithIO(context.Background(), args, os.Stdin, os.Stdout, os.Stderr)
}

func runWithIO(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) (exitCode int) {
	if ctx == nil {
		ctx = context.Background()
	}
	if stdin == nil {
		stdin = strings.NewReader("")
	}
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}

	cmd := "render"
	var subArgs []string
	if len(args) > 0 {
		first := strings.TrimSpace(args[0])
		if strings.HasPrefix(first, "-") {
			switch strings.ToLower(first) {
			case "-v", "--version":
				cmd = "version"
			case "-h", "--help":
				cmd = "help"
			default:
				// Flags passed directly to default `render` command (e.g. `--preset zen`).
				cmd = "render"
				subArgs = args
			}
		} else {
			cmd = strings.ToLower(first)
			subArgs = args[1:]
		}
	}

	// Hard circuit-breaker safety net: `agy` disables custom statusLine after 30
	// consecutive non-zero exits, so `render` / `statusline` and `hook` MUST NEVER exit != 0.
	defer func() {
		if r := recover(); r != nil {
			if isProtectedCircuitBreakerCmd(cmd) {
				exitCode = 0
				return
			}
			_, _ = fmt.Fprintf(stderr, "antigravity-hud panic: %v\n", r)
			exitCode = 1
		}
		if isProtectedCircuitBreakerCmd(cmd) {
			exitCode = 0
		}
	}()

	switch cmd {
	case "render", "statusline":
		runRender(ctx, subArgs, stdin, stdout)
		return 0

	case "hook":
		runHook(ctx, subArgs, stdin, stdout)
		return 0

	case "dock":
		return runDock(ctx, subArgs, stdin, stdout, stderr)

	case "wrap", "start", "agy":
		return runWrap(ctx, subArgs, stdin, stdout, stderr)

	case "dashboard", "dash":
		return runDashboard(ctx, subArgs, stdin, stdout, stderr)

	case "media", "img", "image", "images":
		return runMedia(ctx, subArgs, stdin, stdout, stderr)

	case "undo", "checkpoint", "checkpoints", "rewind":
		return runUndo(cmd, subArgs, stdout, stderr)

	case "stash", "stashes":
		return runStash(subArgs, stdout, stderr)

	case "config", "cfg":
		return runConfig(subArgs, stdout, stderr)

	case "preset", "presets":
		return runPreset(subArgs, stdout, stderr)

	case "theme", "themes":
		return runTheme(subArgs, stdout, stderr)

	case "action", "act":
		return runAction(subArgs, stdout, stderr)

	case "install":
		return runInstall(subArgs, stdout, stderr)

	case "update", "upgrade", "self-update":
		return runUpdate(ctx, subArgs, stdout, stderr)

	case "uninstall":
		return runUninstall(subArgs, stdout, stderr)

	case "doctor", "diag":
		return runDoctor(subArgs, stdout, stderr)

	case "setup-links", "links":
		return runSetupLinks(subArgs, stdout, stderr)

	case "bench", "benchmark":
		return runBench(ctx, subArgs, stdout, stderr)

	case "version", "--version", "-v":
		_, _ = fmt.Fprintf(stdout, "%s %s\n", core.PluginName, core.Version)
		return 0

	case "help", "--help", "-h":
		printUsage(stdout)
		return 0

	default:
		_, _ = fmt.Fprintf(stderr, "antigravity-hud: unknown subcommand %q (run 'antigravity-hud help')\n", cmd)
		return 1
	}
}

func isProtectedCircuitBreakerCmd(cmd string) bool {
	switch cmd {
	case "render", "statusline", "hook":
		return true
	default:
		return false
	}
}

func buildActionDeps(ttyOut io.Writer) actions.ActionDeps {
	binPath := installer.ResolveBinaryPath("")
	paneCtl := term.DefaultPaneController()

	return actions.ActionDeps{
		BinPath: binPath,
		TTYOut:  ttyOut,
		PaneCtl: paneCtl,
		ClearClipboard: func() error {
			return media.ClearClipboardImage()
		},
		OptimizeClipboard: func(maxEdge int) error {
			_, err := media.OptimizeClipboardImage(maxEdge)
			return err
		},
		PreviewClipboard: func() error {
			return previewClipboardAction(binPath, paneCtl)
		},
		StageScreenshot: func(convID, path string) (*core.StagedMediaItem, error) {
			return media.StageFile(convID, path, "screenshot")
		},
		RemoveStaged: func(convID, idOrIndex string) error {
			return media.RemoveStaged(convID, idOrIndex)
		},
		ClearStaged: func(convID string) error {
			return media.ClearStaged(convID)
		},
		TogglePinStaged: media.TogglePin,
		DeleteSessionMedia: func(convID, idOrURI string) error {
			return media.DeleteSessionMedia(convID, idOrURI)
		},
		ClearSessionMedia: func(convID string) error {
			return clearUploadedSessionMedia(convID)
		},
		RestoreCheckpoint: func(convID, projectDir string, turn int) error {
			return checkpoint.Restore(convID, projectDir, turn, nil)
		},
		PopStash: func(id, targetConvID string) (*core.StashEntry, error) {
			return stash.PopWithOSC52(id, targetConvID, ttyOut)
		},
		RemoveStash: func(id string) error {
			return stash.Remove(id)
		},
		OpenDashboard: func(convID string) error {
			return paneCtl.OpenPopup(binPath, "dashboard", "--session", convID)
		},
	}
}

func previewClipboardAction(binPath string, paneCtl *term.PaneController) error {
	if paneCtl == nil {
		paneCtl = term.DefaultPaneController()
	}
	convID := actions.ResolveSessionID("")
	// Inside tmux/WezTerm/Kitty/Zellij, open the dedicated TUI image preview sub-window in a floating popup!
	if info := paneCtl.Detect(); info.Kind != term.MuxNone && binPath != "" {
		if err := paneCtl.OpenPopup(binPath, "media", "view", "--session", convID, "--item", "clipboard"); err == nil {
			return nil
		}
	}

	// 100% in-TUI fallback: open DrawerMedia with clipboard selected (NEVER launch external macOS Preview.app!).
	statePath := core.SessionStatePath(convID)
	ui, _ := core.ReadJSONOptional(statePath, core.SessionUIState{})
	ui.ConversationID = convID
	ui.OpenDrawer = core.DrawerMedia
	ui.PreviewMediaID = "clipboard"
	ui.UpdatedAt = time.Now().UTC()
	return core.WriteJSONAtomic(statePath, ui)
}

func clearUploadedSessionMedia(convID string) error {
	if items, err := media.ListSessionMedia(convID); err == nil {
		for _, it := range items {
			if it.Source == "uploaded" {
				_ = media.DeleteSessionMedia(convID, "up-"+it.Name)
			}
		}
	}
	uploadedDir := filepath.Join(core.BrainDir(convID), ".user_uploaded")
	entries, err := os.ReadDir(uploadedDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, ent := range entries {
		if ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
			continue
		}
		_ = media.DeleteSessionMedia(convID, "up-"+ent.Name())
	}
	return nil
}

func resolveActiveSessionID(explicit string) string {
	if s := strings.TrimSpace(explicit); s != "" {
		return core.SanitizeID(s)
	}
	if env := strings.TrimSpace(os.Getenv("ANTIGRAVITY_CONVERSATION_ID")); env != "" {
		return core.SanitizeID(env)
	}
	return actions.ResolveSessionID("")
}

func resolveActiveProjectDir(convID, explicit string) string {
	if d := strings.TrimSpace(explicit); d != "" {
		return filepath.Clean(core.ExpandHome(d))
	}
	var snap core.HudSnapshot
	if err := core.ReadJSONSafe(core.SnapshotCachePath(convID), &snap); err == nil {
		if snap.Status != nil && snap.Status.EffectiveProjectDir() != "" {
			return snap.Status.EffectiveProjectDir()
		}
		if snap.Git.RepoRoot != "" {
			return snap.Git.RepoRoot
		}
	}
	var ptr core.LatestSessionPointer
	if err := core.ReadJSONSafe(core.LatestSessionPointerPath(), &ptr); err == nil && strings.TrimSpace(ptr.ProjectDir) != "" {
		return ptr.ProjectDir
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		return wd
	}
	return "."
}

func loadMutableUserConfig() core.Config {
	// Load DefaultConfig layered ONLY with PrimaryUserConfigPath() so transient
	// env vars ($AGY_HUD_PRESET / $AGY_HUD_THEME) never leak into saved user config.json.
	prevPreset, hadPreset := os.LookupEnv("AGY_HUD_PRESET")
	prevTheme, hadTheme := os.LookupEnv("AGY_HUD_THEME")
	prevNoColor, hadNoColor := os.LookupEnv("NO_COLOR")
	_ = os.Unsetenv("AGY_HUD_PRESET")
	_ = os.Unsetenv("AGY_HUD_THEME")
	_ = os.Unsetenv("NO_COLOR")
	defer func() {
		if hadPreset {
			_ = os.Setenv("AGY_HUD_PRESET", prevPreset)
		}
		if hadTheme {
			_ = os.Setenv("AGY_HUD_THEME", prevTheme)
		}
		if hadNoColor {
			_ = os.Setenv("NO_COLOR", prevNoColor)
		}
	}()
	return config.Load("")
}

func printUsage(w io.Writer) {
	_, _ = fmt.Fprintf(w, `%s v%s — Ultra-Fast Mouse-Interactive HUD & Native UX Suite for Antigravity CLI

Usage:
  antigravity-hud [render]                    Render statusLine HUD from stdin JSON (default, <3ms)
  antigravity-hud wrap [agy args...]          Launch agy in pure-Go PTY mouse supervisor (aliases: start, agy)
  antigravity-hud dock [spawn|toggle|--once]  Launch grokbuild-style mouse-interactive companion dock
  antigravity-hud dashboard [--tab 1..4]      Open 4-tab fullscreen interactive command center
  antigravity-hud media | img <subcommand>    Smart clipboard guard, [×] staging tray, previews & pruner
  antigravity-hud checkpoint | undo <subcmd>  List, diff, create, or restore Git Shadow Checkpoints (/undo)
  antigravity-hud stash <subcommand>          Push, list, pop, or remove prompt + media bundles (/stash)
  antigravity-hud config [list|get|set|reset] Inspect or atomically update HUD configuration
  antigravity-hud preset [zen|compact|standard|full|next|list]
  antigravity-hud theme [name|next|list]
  antigravity-hud action <agy-hud://...>      Dispatch an OSC 8 or interactive HUD action URI (<2ms)
  antigravity-hud install [--stack]           Wire statusLine into ~/.gemini/antigravity-cli/settings.json
  antigravity-hud update [--check|--main|--version vX.Y.Z]
                                              Check or update from GitHub Releases/main (aliases: upgrade, self-update)
  antigravity-hud uninstall [--restore]       Remove statusLine cleanly (or restore previous command)
  antigravity-hud setup-links                 Generate tmux, WezTerm & macOS/Linux agy-hud:// handlers
  antigravity-hud doctor                      Run full CLI, settings, color, OSC 8, mux & git diagnostics
  antigravity-hud hook <event>                Lifecycle hook handler configured in hooks.json
  antigravity-hud bench [--runs 50]           Run in-process & cold subprocess render latency benchmarks
  antigravity-hud version                     Print version
`, core.PluginName, core.Version)
}
