package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/checkpoint"
	"github.com/redpeak5421/antigravity-hud/internal/config"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/dashboard"
	"github.com/redpeak5421/antigravity-hud/internal/dock"
	"github.com/redpeak5421/antigravity-hud/internal/imgviewer"
	"github.com/redpeak5421/antigravity-hud/internal/installer"
	"github.com/redpeak5421/antigravity-hud/internal/media"
	"github.com/redpeak5421/antigravity-hud/internal/ptywrap"
	"github.com/redpeak5421/antigravity-hud/internal/render"
	"github.com/redpeak5421/antigravity-hud/internal/stash"
	"github.com/redpeak5421/antigravity-hud/internal/telemetry"
)

func runDock(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// Support positional subcommands (`dock spawn`, `dock toggle`, `dock attach`, `dock once`)
	// alongside flag forms (`--spawn`, `--toggle`, `--once`).
	normArgs := normalizeDockSubcommandArgs(args)

	base := dock.Options{
		RenderFunc:       render.Render,
		DrawerRenderFunc: render.RenderDrawer,
		SnapshotLoader:   loadRichSnapshotForUI,
		ActionDeps:       buildActionDeps(stdout),
		In:               stdin,
		Out:              stdout,
	}
	if err := dock.RunCLI(ctx, normArgs, base); err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud dock: %v\n", err)
		return 1
	}
	return 0
}

func normalizeDockSubcommandArgs(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	out := make([]string, 0, len(args)+1)
	for i := 0; i < len(args); i++ {
		a := strings.TrimSpace(args[i])
		if i == 0 && !strings.HasPrefix(a, "-") {
			switch strings.ToLower(a) {
			case "spawn":
				out = append(out, "--spawn")
				continue
			case "toggle":
				out = append(out, "--toggle")
				continue
			case "once":
				out = append(out, "--once")
				continue
			case "attach", "run":
				continue
			}
		}
		out = append(out, args[i])
	}
	return out
}

func loadRichSnapshotForUI(convID string, w int) (*core.HudSnapshot, error) {
	var snap core.HudSnapshot
	if err := core.ReadJSONSafe(core.SnapshotCachePath(convID), &snap); err != nil {
		snap = core.HudSnapshot{
			GeneratedAt:    time.Now().UTC(),
			ConversationID: convID,
			SessionID:      convID,
		}
	}
	projDir := ""
	if snap.Status != nil {
		projDir = snap.Status.EffectiveProjectDir()
	}
	if projDir == "" {
		projDir = snap.Git.RepoRoot
	}
	snap.Config = config.Load(projDir)

	if ui, ok := core.ReadJSONOptional(core.SessionStatePath(convID), snap.UI); ok {
		snap.UI = ui
		if ui.ActivePreset != "" {
			snap.Config = core.ApplyPreset(snap.Config, ui.ActivePreset)
		}
		if ui.ActiveTheme != "" {
			snap.Config.Theme = ui.ActiveTheme
		}
	}
	snap.Config.Language = telemetry.ResolveEffectiveLanguage(snap.Config.Language, snap.UI)
	if staged, err := media.ListStaged(convID); err == nil {
		snap.StagedMedia = staged
	}
	if snap.Config.Display.ShowClipboard {
		if clip, ok := core.ReadJSONOptional(core.ClipboardCachePath(), core.ClipboardMedia{}); ok {
			snap.Clipboard = &clip
		}
	} else {
		snap.Clipboard = nil
	}
	if snap.Config.Display.ShowRecentScreenshots {
		if shot := fastLatestRecentScreenshot(convID); shot != nil {
			snap.RecentScreenshot = shot
		}
	} else {
		snap.RecentScreenshot = nil
	}
	snap.SessionMedia = nil
	if chk, err := checkpoint.List(convID); err == nil && len(chk) > 0 {
		snap.Checkpoints = chk
	}
	if stashes, err := stash.List(); err == nil {
		snap.Stashes = stashes
	}
	if w > 0 {
		snap.TerminalWidth = w
	}
	return &snap, nil
}

func runDashboard(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	base := dashboard.Options{
		RenderPreviewFunc: render.Render,
		ThumbnailRenderFunc: func(path string, cols, rows int) string {
			// Use 24-bit TrueColor half-block (`▀`) inside dashboard's 2-column split frame
			// so every row maintains exact cell-width box alignment on all terminals.
			s, err := media.RenderImagePreview(path, cols, rows, "halfblock")
			if err != nil {
				return ""
			}
			return s
		},
		SaveConfigFunc: config.SaveUserConfig,
		ActionDeps:     buildActionDeps(stdout),
		In:             stdin,
		Out:            stdout,
	}
	if err := dashboard.RunCLI(ctx, args, base); err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud dashboard: %v\n", err)
		return 1
	}
	return 0
}

func runInstall(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(stderr)
	binPath := fs.String("bin", "", "Explicit path to antigravity-hud binary")
	padding := fs.Int("padding", 0, "Blank lines above statusLine")
	stack := fs.Bool("stack", false, "Stack below Antigravity CLI built-in statusline")
	preset := fs.String("preset", "", "Initial preset when creating config.json")
	themeName := fs.String("theme", "", "Initial theme when creating config.json")
	setupLinks := fs.Bool("setup-links", false, "Also generate tmux, WezTerm, and OS agy-hud:// handlers")
	shellHook := fs.Bool("shell-hook", true, "Install/update pure-Go PTY agy() wrapper in ~/.zshrc for direct mouse-interactive TUI")
	jsonOut := fs.Bool("json", false, "Output JSON report")
	if _, err := parseInterspersedFlags(fs, args); err != nil {
		return 1
	}

	opts := installer.InstallOptions{
		BinPath:          *binPath,
		Padding:          *padding,
		StackWithDefault: *stack,
		Theme:            *themeName,
		SetupLinks:       *setupLinks,
		ShellHook:        shellHook,
	}
	if strings.TrimSpace(*preset) != "" {
		opts.Preset = core.NormalizePreset(*preset)
	}

	rep, err := installer.Install(opts)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud install: %v\n", err)
		return 1
	}

	// Only warm clipboard/screenshot caches if explicitly enabled in user config.
	if loadedCfg := config.Load(""); loadedCfg.Display.ShowClipboard || loadedCfg.Display.ShowRecentScreenshots {
		maybeSpawnBgCacheRefresh()
	}

	if *jsonOut {
		_ = json.NewEncoder(stdout).Encode(rep)
		return 0
	}

	_, _ = fmt.Fprintf(stdout, "✓ Wired statusLine in %s\n", rep.SettingsPath)
	_, _ = fmt.Fprintf(stdout, "  Command: %s\n", rep.Command)
	_, _ = fmt.Fprintf(stdout, "  Config:  %s\n", rep.ConfigPath)
	if rep.ShellHookPath != "" {
		if rep.ShellHookRemoved || (!*shellHook && rep.ShellHookUpdated) {
			_, _ = fmt.Fprintf(stdout, "  Shell:   removed legacy agy() wrapper from %s (native agy restored)\n", rep.ShellHookPath)
		} else if rep.ShellHookUpdated {
			_, _ = fmt.Fprintf(stdout, "  Shell:   updated agy() wrapper in %s\n", rep.ShellHookPath)
		} else {
			_, _ = fmt.Fprintf(stdout, "  Shell:   agy() wrapper already up to date in %s\n", rep.ShellHookPath)
		}
	}
	if rep.BackedUpPrevious {
		_, _ = fmt.Fprintf(stdout, "  Backup:  saved previous command (%s)\n", rep.PreviousCommand)
	}
	if rep.LinksReport != nil {
		if rep.LinksReport.OSRegistered {
			_, _ = fmt.Fprintln(stdout, "  ✓ Registered OS agy-hud:// URL handler")
		} else if rep.LinksReport.OSRegisterError != "" {
			_, _ = fmt.Fprintf(stderr, "  ⚠ OS URL handler registration warning: %s\n", rep.LinksReport.OSRegisterError)
		}
		for _, inst := range rep.LinksReport.Instructions {
			_, _ = fmt.Fprintf(stdout, "  • %s\n", inst)
		}
	}
	return 0
}

func runUninstall(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	fs.SetOutput(stderr)
	restore := fs.Bool("restore", false, "Restore backed-up previous custom statusLine if available")
	jsonOut := fs.Bool("json", false, "Output JSON report")
	if _, err := parseInterspersedFlags(fs, args); err != nil {
		return 1
	}

	rep, err := installer.Uninstall(*restore)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud uninstall: %v\n", err)
		return 1
	}

	if *jsonOut {
		_ = json.NewEncoder(stdout).Encode(rep)
		return 0
	}
	if !rep.WasInstalled {
		_, _ = fmt.Fprintf(stdout, "antigravity-hud was not active in %s (no changes made).\n", rep.SettingsPath)
		return 0
	}
	if rep.RestoredPrevious {
		_, _ = fmt.Fprintf(stdout, "✓ Removed antigravity-hud and restored previous statusLine (%s) in %s\n",
			rep.RestoredCommand, rep.SettingsPath)
	} else {
		_, _ = fmt.Fprintf(stdout, "✓ Cleanly removed statusLine from %s (%d user settings preserved)\n",
			rep.SettingsPath, rep.PreservedKeysCount)
	}
	return 0
}

func runDoctor(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	jsonOut := fs.Bool("json", false, "Output JSON report")
	if _, err := parseInterspersedFlags(fs, args); err != nil {
		return 1
	}

	rep, err := installer.Doctor()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud doctor: %v\n", err)
		return 1
	}
	if *jsonOut {
		_ = json.NewEncoder(stdout).Encode(rep)
	} else {
		_, _ = fmt.Fprint(stdout, installer.FormatDoctorReport(rep))
	}
	if !rep.Healthy {
		return 1
	}
	return 0
}

func runSetupLinks(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("setup-links", flag.ContinueOnError)
	fs.SetOutput(stderr)
	binPath := fs.String("bin", "", "Explicit path to antigravity-hud binary")
	outDir := fs.String("out", "", "Output directory for integration snippets")
	targetOS := fs.String("os", "", "Target OS (darwin|linux|all)")
	register := fs.Bool("register", false, "Register URL handler with OS LaunchServices / xdg-mime")
	jsonOut := fs.Bool("json", false, "Output JSON report")
	if _, err := parseInterspersedFlags(fs, args); err != nil {
		return 1
	}

	rep, err := installer.SetupOSLinksWithOptions(installer.LinksSetupOptions{
		BinPath:        *binPath,
		OutputDir:      *outDir,
		TargetOS:       *targetOS,
		RegisterWithOS: *register,
	})
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud setup-links: %v\n", err)
		return 1
	}
	if *jsonOut {
		_ = json.NewEncoder(stdout).Encode(rep)
		return 0
	}

	_, _ = fmt.Fprintf(stdout, "✓ Generated integration handlers in %s\n", rep.IntegrationsDir)
	for _, f := range rep.GeneratedFiles {
		_, _ = fmt.Fprintf(stdout, "  • %s\n", f)
	}
	if rep.OSRegistered {
		_, _ = fmt.Fprintln(stdout, "✓ Registered OS agy-hud:// URL handler")
	} else if rep.OSRegisterError != "" {
		_, _ = fmt.Fprintf(stderr, "⚠ OS URL handler registration failed: %s\n", rep.OSRegisterError)
	}
	if len(rep.Instructions) > 0 {
		_, _ = fmt.Fprintln(stdout, "\nNext steps:")
		for _, inst := range rep.Instructions {
			_, _ = fmt.Fprintf(stdout, "  - %s\n", inst)
		}
	}
	return 0
}

func runWrap(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	agyBin := resolveAgyBinary()
	if agyBin == "" {
		_, _ = fmt.Fprintln(stderr, "antigravity-hud wrap: could not find 'agy' binary (set AGY_BIN or add ~/.local/bin to PATH)")
		return 1
	}

	// Bypass PTY supervisor cleanly for nested sessions, non-TTY pipes/scripts, or non-interactive subcommands/flags.
	if os.Getenv("AGY_HUD_PTY_ACTIVE") == "1" ||
		os.Getenv("AGY_HUD_DOCK_ACTIVE") == "1" ||
		!isInteractiveTTY(stdin, stdout) ||
		isNonInteractiveAgyArgs(args) {
		return execAgyDirect(ctx, agyBin, args, stdin, stdout, stderr, nil)
	}

	wrapID := fmt.Sprintf("agy-pty-%d", os.Getpid())
	actionDeps := buildActionDeps(stdout)
	actionDeps.DisableSIGWINCH = true
	actionDeps.PreviewClipboard = nil

	runModal := func(modalCtx context.Context, sessionID string, initialTab int, in io.Reader, out io.Writer) error {
		modalDeps := buildActionDeps(out)
		modalDeps.DisableSIGWINCH = true
		modalDeps.PreviewClipboard = nil
		return dashboard.Run(modalCtx, dashboard.Options{
			SessionID:         sessionID,
			InitialTab:        initialTab,
			RenderPreviewFunc: render.Render,
			ThumbnailRenderFunc: func(path string, cols, rows int) string {
				s, perr := media.RenderImagePreview(path, cols, rows, "halfblock")
				if perr != nil {
					return ""
				}
				return s
			},
			SaveConfigFunc: config.SaveUserConfig,
			ActionDeps:     modalDeps,
			In:             in,
			Out:            out,
		})
	}

	code, err := ptywrap.Run(ctx, ptywrap.Options{
		AgyBin:     agyBin,
		Args:       args,
		WrapID:     wrapID,
		Stdin:      stdin,
		Stdout:     stdout,
		Stderr:     stderr,
		ActionDeps: actionDeps,
		RunDashboardModal: func(modalCtx context.Context, sessionID string, in io.Reader, out io.Writer) error {
			return runModal(modalCtx, sessionID, 0, in, out)
		},
		RunDashboardModalWithTab: runModal,
		RunMediaViewerModal: func(modalCtx context.Context, sessionID, targetID string, in io.Reader, out io.Writer) error {
			modalDeps := buildActionDeps(out)
			modalDeps.DisableSIGWINCH = true
			modalDeps.PreviewClipboard = nil
			return imgviewer.Run(modalCtx, imgviewer.Options{
				SessionID:       sessionID,
				InitialTargetID: targetID,
				ActionDeps:      modalDeps,
				In:              in,
				Out:             out,
			})
		},
		StageClipboardPaste:      media.StageClipboard,
		StageClipboardFilePaste:  media.StageClipboardMatchingBasename,
		StageFilePaste: func(convID, path string) (*core.StagedMediaItem, error) {
			return media.StageFile(convID, path, "pasted")
		},
		ConsumeStagedForSubmit: func(convID string) ([]string, error) {
			return media.ArchiveStagedForNativeSubmitWithWrap(convID, wrapID)
		},
	})
	if err != nil {
		var openErr *ptywrap.OpenError
		if errors.As(err, &openErr) || errors.Is(err, ptywrap.ErrUnsupported) {
			return execAgyDirect(ctx, agyBin, args, stdin, stdout, stderr, nil)
		}
		_, _ = fmt.Fprintf(stderr, "antigravity-hud wrap: %v\n", err)
		return 1
	}
	return code
}

func shouldForwardWrapEnv(key string) bool {
	switch key {
	case "", "AGY_HUD_DOCK_ACTIVE", "AGY_HUD_WRAP_ID":
		return false
	case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY",
		"http_proxy", "https_proxy", "all_proxy", "no_proxy",
		"PATH", "COLORTERM", "TERM_PROGRAM", "SECURITYSESSIONID", "SSH_AUTH_SOCK":
		return true
	}
	return strings.HasPrefix(key, "GEMINI_") ||
		strings.HasPrefix(key, "GOOGLE_") ||
		strings.HasPrefix(key, "ANTIGRAVITY_") ||
		strings.HasPrefix(key, "CLOUDSDK_")
}

func collectWrapForwardEnv() [][2]string {
	var out [][2]string
	for _, entry := range os.Environ() {
		k, v, ok := strings.Cut(entry, "=")
		if !ok || v == "" || !shouldForwardWrapEnv(k) {
			continue
		}
		out = append(out, [2]string{k, v})
	}
	slices.SortFunc(out, func(a, b [2]string) int {
		return strings.Compare(a[0], b[0])
	})
	return out
}

func isNonInteractiveAgyArgs(args []string) bool {
	firstPositional := ""
	for _, raw := range args {
		a := strings.TrimSpace(raw)
		if a == "" {
			continue
		}
		switch a {
		case "-p", "--print", "-h", "--help", "-v", "--version":
			return true
		}
		if strings.HasPrefix(a, "--print=") || strings.HasPrefix(a, "-p=") {
			return true
		}
		if firstPositional == "" && !strings.HasPrefix(a, "-") {
			firstPositional = strings.ToLower(a)
		}
	}
	switch firstPositional {
	case "plugin", "plugins", "conversations", "usage", "acp", "auth", "login", "logout", "doctor", "version", "help":
		return true
	default:
		return false
	}
}

func isSameBinaryPath(a, b string) bool {
	if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
		return false
	}
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if ca == cb {
		return true
	}
	if ea, err := filepath.EvalSymlinks(ca); err == nil {
		if eb, err2 := filepath.EvalSymlinks(cb); err2 == nil && filepath.Clean(ea) == filepath.Clean(eb) {
			return true
		}
	}
	ia, errA := os.Stat(ca)
	ib, errB := os.Stat(cb)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

func resolveAgyBinary() string {
	selfBin := resolveSelfBinary()
	if envBin := strings.TrimSpace(os.Getenv("AGY_BIN")); envBin != "" {
		expanded := core.ExpandHome(envBin)
		cand := expanded
		if strings.ContainsAny(expanded, `/\`) {
			cand = filepath.Clean(expanded)
		} else if p, err := exec.LookPath(expanded); err == nil && p != "" {
			cand = p
		}
		if !isSameBinaryPath(cand, selfBin) {
			return cand
		}
	}
	if p, err := exec.LookPath("agy"); err == nil && p != "" && !isSameBinaryPath(p, selfBin) {
		return p
	}
	// Scan all PATH directories in case an earlier shim points to selfBin.
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		cand := filepath.Join(dir, "agy")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && (info.Mode()&0o111) != 0 && !isSameBinaryPath(cand, selfBin) {
			return cand
		}
	}
	candidates := []string{
		filepath.Join(core.HomeDir(), ".local", "bin", "agy"),
		"/opt/homebrew/bin/agy",
		"/usr/local/bin/agy",
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() && !isSameBinaryPath(c, selfBin) {
			return c
		}
	}
	return ""
}

func resolveSelfBinary() string {
	if exe, err := os.Executable(); err == nil && strings.TrimSpace(exe) != "" && !isTestExecutable(exe) {
		clean := filepath.Clean(exe)
		if info, serr := os.Stat(clean); serr == nil && !info.IsDir() {
			return clean
		}
	}
	return installer.ResolveBinaryPath("")
}

func execAgyDirect(ctx context.Context, agyBin string, args []string, stdin io.Reader, stdout, stderr io.Writer, extraEnv []string) int {
	cmd := exec.CommandContext(ctx, agyBin, args...)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	return runInteractiveCommand(cmd, stderr, agyBin)
}

func runInteractiveCommand(cmd *exec.Cmd, stderr io.Writer, label string) int {
	// Forward interactive Ctrl+C to the child foreground process group without prematurely killing the wrapper.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	defer signal.Stop(sigCh)

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode()
		}
		_, _ = fmt.Fprintf(stderr, "antigravity-hud wrap: %s failed: %v\n", label, err)
		return 1
	}
	return 0
}

// BenchStats holds latency distribution metrics in milliseconds.
type BenchStats struct {
	Name   string  `json:"name"`
	Runs   int     `json:"runs"`
	MinMs  float64 `json:"min_ms"`
	MeanMs float64 `json:"mean_ms"`
	P50Ms  float64 `json:"p50_ms"`
	P95Ms  float64 `json:"p95_ms"`
	P99Ms  float64 `json:"p99_ms"`
	MaxMs  float64 `json:"max_ms"`
}

// BenchReport summarizes in-process, direct exec, and cold `sh -c` subprocess latency benchmarks.
type BenchReport struct {
	Preset     string      `json:"preset"`
	BinaryPath string      `json:"binary_path,omitempty"`
	InProcess  BenchStats  `json:"in_process"`
	DirectExec *BenchStats `json:"direct_exec,omitempty"`
	Subprocess *BenchStats `json:"subprocess,omitempty"`
}

func ensureWritableBenchDataDir() (cleanup func()) {
	probeDir := core.CacheDir()
	if err := os.MkdirAll(probeDir, 0o700); err == nil {
		if f, cerr := os.CreateTemp(probeDir, ".bench-probe-*"); cerr == nil {
			name := f.Name()
			_ = f.Close()
			_ = os.Remove(name)
			return func() {}
		}
	}
	tmpData, err := os.MkdirTemp("", "agy-hud-bench-*")
	if err != nil {
		return func() {}
	}
	prevData, hadData := os.LookupEnv("AGY_HUD_DATA_DIR")
	_ = os.Setenv("AGY_HUD_DATA_DIR", tmpData)
	return func() {
		if hadData {
			_ = os.Setenv("AGY_HUD_DATA_DIR", prevData)
		} else {
			_ = os.Unsetenv("AGY_HUD_DATA_DIR")
		}
		_ = os.RemoveAll(tmpData)
	}
}

func runBench(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	fs.SetOutput(stderr)
	runs := fs.Int("runs", 50, "Number of timed iterations")
	iterations := fs.Int("iterations", 0, "Alias for --runs")
	warmup := fs.Int("warmup", 3, "Number of warmup iterations")
	preset := fs.String("preset", "standard", "HUD preset to benchmark")
	binOverride := fs.String("bin", "", "Explicit antigravity-hud binary for subprocess benchmark")
	skipSubproc := fs.Bool("in-process-only", false, "Skip sh -c subprocess benchmark")
	jsonOut := fs.Bool("json", false, "Output JSON benchmark report")
	if _, err := parseInterspersedFlags(fs, args); err != nil {
		return 1
	}
	if *iterations > 0 {
		*runs = *iterations
	}
	if *runs < 1 {
		*runs = 1
	}
	if *warmup < 0 {
		*warmup = 0
	}

	cleanupBenchDir := ensureWritableBenchDataDir()
	defer cleanupBenchDir()

	wd, _ := os.Getwd()
	if wd == "" {
		wd = "."
	}

	// Inspect current VCS branch/dirty state once so our realistic StatusLineData matches the live repo!
	cfg := core.ApplyPreset(config.Load(wd), core.NormalizePreset(*preset))
	gitProbe := telemetry.CollectGitSummary(ctx, wd, nil, cfg)
	branch := gitProbe.Branch
	if branch == "" {
		branch = "main"
	}

	usedPct := 38.4
	remPct := 61.6
	remFrac := float32(0.82)
	resetSec := int64(13200)
	sampleStatus := core.StatusLineData{
		CWD:               wd,
		SessionID:         "bench-session",
		ConversationID:    "bench-conv",
		ConversationTitle: "Benchmarking Antigravity HUD",
		Model: &core.StatusLineModelInfo{
			ID:          "gemini-3-1-pro",
			DisplayName: "Gemini 3.1 Pro",
			Effort:      "high",
		},
		Workspace: &core.StatusLineWorkspace{
			CurrentDir: wd,
			ProjectDir: wd,
		},
		ContextWindow: &core.StatusLineContext{
			ContextWindowSize:   1_000_000,
			UsedPercentage:      &usedPct,
			RemainingPercentage: &remPct,
			CurrentUsage: &core.StatusLineCurrentUsage{
				InputTokens:          42_000,
				CacheReadInputTokens: 334_000,
				OutputTokens:         8_400,
			},
		},
		Quota: map[string]core.StatusLineQuotaBucket{
			"default": {
				RemainingFraction: &remFrac,
				ResetInSeconds:    &resetSec,
			},
		},
		AgentState: "working",
		VCS: &core.StatusLineVCS{
			Type:   "git",
			Branch: branch,
			Dirty:  gitProbe.Dirty,
		},
		CycleMode:     "auto",
		TerminalWidth: 128,
		Cost: &core.StatusLineCost{
			TotalUSD:    0.14,
			SubagentUSD: 0.04,
		},
	}
	payloadBytes, _ := json.Marshal(sampleStatus)

	// 1. In-process benchmark (`CollectSnapshot` + `Render`)
	for i := 0; i < *warmup; i++ {
		snap, _ := telemetry.CollectSnapshot(ctx, &sampleStatus, cfg)
		_ = render.Render(snap)
	}
	inProcSamples := make([]float64, 0, *runs)
	for i := 0; i < *runs; i++ {
		t0 := time.Now()
		snap, _ := telemetry.CollectSnapshot(ctx, &sampleStatus, cfg)
		out := render.Render(snap)
		if len(out.Text) == 0 {
			_, _ = fmt.Fprintln(stderr, "bench: empty render output")
			return 1
		}
		inProcSamples = append(inProcSamples, float64(time.Since(t0).Nanoseconds())/1e6)
	}

	report := BenchReport{
		Preset:    string(cfg.Preset),
		InProcess: computeBenchStats("in-process (CollectSnapshot + Render)", inProcSamples),
	}

	// 2. Real cold subprocess `sh -c "<bin> render"` benchmark
	if !*skipSubproc {
		binCandidate := resolveBenchBinary(*binOverride)
		if binCandidate != "" {
			report.BinaryPath = binCandidate
			shCmdStr := shellQuoteBench(binCandidate) + " render"
			benchEnv := append(os.Environ(),
				"AGY_HUD_PRESET="+string(cfg.Preset),
				"AGY_HUD_DISABLE_BG_REFRESH=1",
			)

			for i := 0; i < *warmup; i++ {
				dc := exec.CommandContext(ctx, binCandidate, "render")
				dc.Env = benchEnv
				dc.Stdin = bytes.NewReader(payloadBytes)
				_, _ = dc.Output()

				c := exec.CommandContext(ctx, "/bin/sh", "-c", shCmdStr)
				c.Env = benchEnv
				c.Stdin = bytes.NewReader(payloadBytes)
				_, _ = c.Output()
			}

			directSamples := make([]float64, 0, *runs)
			for i := 0; i < *runs; i++ {
				t0 := time.Now()
				dc := exec.CommandContext(ctx, binCandidate, "render")
				dc.Env = benchEnv
				dc.Stdin = bytes.NewReader(payloadBytes)
				out, err := dc.Output()
				if err != nil || len(bytes.TrimSpace(out)) == 0 {
					_, _ = fmt.Fprintf(stderr, "antigravity-hud bench direct exec failed: %v\n", err)
					return 1
				}
				directSamples = append(directSamples, float64(time.Since(t0).Nanoseconds())/1e6)
			}
			directStats := computeBenchStats("direct exec (antigravity-hud render)", directSamples)
			report.DirectExec = &directStats

			subSamples := make([]float64, 0, *runs)
			for i := 0; i < *runs; i++ {
				t0 := time.Now()
				c := exec.CommandContext(ctx, "/bin/sh", "-c", shCmdStr)
				c.Env = benchEnv
				c.Stdin = bytes.NewReader(payloadBytes)
				out, err := c.Output()
				if err != nil || len(bytes.TrimSpace(out)) == 0 {
					_, _ = fmt.Fprintf(stderr, "antigravity-hud bench subprocess failed: %v\n", err)
					return 1
				}
				subSamples = append(subSamples, float64(time.Since(t0).Nanoseconds())/1e6)
			}
			subStats := computeBenchStats("subprocess (sh -c 'antigravity-hud render')", subSamples)
			report.Subprocess = &subStats
		}
	}

	if *jsonOut {
		_ = json.NewEncoder(stdout).Encode(report)
		return 0
	}

	_, _ = fmt.Fprintf(stdout, "Antigravity HUD v%s — Latency Benchmark (%d runs, preset=%s)\n",
		core.Version, *runs, report.Preset)
	_, _ = fmt.Fprintln(stdout, strings.Repeat("─", 78))
	printBenchRow(stdout, report.InProcess)
	if report.DirectExec != nil {
		printBenchRow(stdout, *report.DirectExec)
	}
	if report.Subprocess != nil {
		printBenchRow(stdout, *report.Subprocess)
	}
	_, _ = fmt.Fprintln(stdout, strings.Repeat("─", 78))
	return 0
}

func resolveBenchBinary(explicit string) string {
	if strings.TrimSpace(explicit) != "" {
		clean := filepath.Clean(core.ExpandHome(explicit))
		if info, err := os.Stat(clean); err == nil && !info.IsDir() {
			return clean
		}
	}
	if exe, err := os.Executable(); err == nil && exe != "" && !isTestExecutable(exe) {
		if info, serr := os.Stat(exe); serr == nil && !info.IsDir() {
			return exe
		}
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		for _, rel := range []string{"bin/antigravity-hud", "../../bin/antigravity-hud"} {
			cand := filepath.Clean(filepath.Join(wd, rel))
			if info, serr := os.Stat(cand); serr == nil && !info.IsDir() {
				return cand
			}
		}
	}
	resolved := installer.ResolveBinaryPath("")
	if info, err := os.Stat(resolved); err == nil && !info.IsDir() && !isTestExecutable(resolved) {
		return resolved
	}
	return ""
}

func shellQuoteBench(p string) string {
	if !strings.ContainsAny(p, " \t\"'\\$") {
		return p
	}
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}

func computeBenchStats(name string, samples []float64) BenchStats {
	if len(samples) == 0 {
		return BenchStats{Name: name}
	}
	sorted := append([]float64(nil), samples...)
	slices.Sort(sorted)
	var sum float64
	for _, v := range sorted {
		sum += v
	}
	return BenchStats{
		Name:   name,
		Runs:   len(sorted),
		MinMs:  sorted[0],
		MeanMs: sum / float64(len(sorted)),
		P50Ms:  percentileSorted(sorted, 0.50),
		P95Ms:  percentileSorted(sorted, 0.95),
		P99Ms:  percentileSorted(sorted, 0.99),
		MaxMs:  sorted[len(sorted)-1],
	}
}

func percentileSorted(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted)-1) * p)
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func printBenchRow(w io.Writer, s BenchStats) {
	_, _ = fmt.Fprintf(w, "  %-44s\n    min: %6.3f ms │ mean: %6.3f ms │ p50: %6.3f ms │ p95: %6.3f ms │ p99: %6.3f ms │ max: %6.3f ms\n",
		s.Name, s.MinMs, s.MeanMs, s.P50Ms, s.P95Ms, s.P99Ms, s.MaxMs)
}
