package installer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/updater"
)

// CheckStatus represents the severity of a single diagnostic check in DoctorReport.
type CheckStatus string

const (
	CheckOK   CheckStatus = "ok"
	CheckWarn CheckStatus = "warn"
	CheckFail CheckStatus = "fail"
	CheckInfo CheckStatus = "info"
)

// DoctorCheck holds the outcome and remediation hint for one environment check.
type DoctorCheck struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Status      CheckStatus `json:"status"`
	Summary     string      `json:"summary"`
	Detail      string      `json:"detail,omitempty"`
	Remediation string      `json:"remediation,omitempty"`
}

// DoctorReport contains complete environment, installation, and terminal capability diagnostics.
type DoctorReport struct {
	Healthy           bool          `json:"healthy"`
	Version           string        `json:"version"`
	OS                string        `json:"os"`
	Arch              string        `json:"arch"`
	AgyPath           string        `json:"agy_path,omitempty"`
	AgyVersion        string        `json:"agy_version,omitempty"`
	SettingsPath      string        `json:"settings_path"`
	StatusLineWired   bool          `json:"status_line_wired"`
	StatusLineEnabled bool          `json:"status_line_enabled"`
	StatusLineCmd     string        `json:"status_line_command,omitempty"`
	PluginDir          string        `json:"plugin_dir"`
	PluginInstalled    bool          `json:"plugin_installed"`
	PluginBinaryMode   string        `json:"plugin_binary_mode,omitempty"`
	DataDir            string        `json:"data_dir"`
	DataDirWritable   bool          `json:"data_dir_writable"`
	ConfigPath        string        `json:"config_path"`
	ColorTier         string        `json:"color_tier"`
	OSC8Supported     bool          `json:"osc8_supported"`
	Multiplexer       string        `json:"multiplexer"`
	AvailableMuxes    []string      `json:"available_multiplexers,omitempty"`
	DockSupported     bool          `json:"dock_supported"`
	GitAvailable      bool          `json:"git_available"`
	GitVersion        string        `json:"git_version,omitempty"`
	LatestVersion     string        `json:"latest_version,omitempty"`
	UpdateAvailable   bool          `json:"update_available,omitempty"`
	UpdateCheckedAt   string        `json:"update_checked_at,omitempty"`
	Checks            []DoctorCheck `json:"checks"`
}

// Doctor runs a comprehensive suite of non-destructive checks across Antigravity CLI,
// settings.json statusLine wiring, plugin bundle paths, DataDir permissions,
// terminal color/OSC 8 capabilities, multiplexer dock support, and git availability.
func Doctor() (*DoctorReport, error) {
	rep := &DoctorReport{
		Healthy:      true,
		Version:      core.Version,
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		SettingsPath: core.SettingsJSONPath(),
		PluginDir:    core.PluginInstallDir(),
		DataDir:      core.DataDir(),
		ConfigPath:   core.PrimaryUserConfigPath(),
	}

	rep.Checks = append(rep.Checks,
		checkAgyBinary(rep),
		checkSettingsStatusLine(rep),
		checkPluginInstallPath(rep),
		checkDataDirPermissions(rep),
		checkTerminalColorTier(rep),
		checkOSC8Capability(rep),
		checkMultiplexerSupport(rep),
		checkGitAvailability(rep),
		checkCachedUpdateStatus(rep),
	)

	for _, c := range rep.Checks {
		if c.Status == CheckFail {
			rep.Healthy = false
			break
		}
	}

	return rep, nil
}

// FormatDoctorReport formats a DoctorReport into a clean, readable CLI diagnostic summary.
func FormatDoctorReport(r *DoctorReport) string {
	if r == nil {
		return "Antigravity HUD Doctor: no report available\n"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Antigravity HUD v%s — System & Terminal Diagnostics (%s/%s)\n", r.Version, r.OS, r.Arch)
	b.WriteString(strings.Repeat("─", 72) + "\n")

	var warnings, failures int
	for _, c := range r.Checks {
		icon := "✓"
		switch c.Status {
		case CheckOK:
			icon = "✓"
		case CheckWarn:
			icon = "⚠"
			warnings++
		case CheckFail:
			icon = "✗"
			failures++
		case CheckInfo:
			icon = "ℹ"
		}
		fmt.Fprintf(&b, "  %s %-24s %s\n", icon, c.Name+":", c.Summary)
		if c.Detail != "" {
			fmt.Fprintf(&b, "      %s\n", c.Detail)
		}
		if c.Remediation != "" && (c.Status == CheckWarn || c.Status == CheckFail) {
			fmt.Fprintf(&b, "      Fix: %s\n", c.Remediation)
		}
	}

	b.WriteString(strings.Repeat("─", 72) + "\n")
	switch {
	case failures > 0:
		fmt.Fprintf(&b, "Status: UNHEALTHY (%d failed, %d warning(s))\n", failures, warnings)
	case warnings > 0:
		fmt.Fprintf(&b, "Status: READY WITH WARNINGS (%d warning(s))\n", warnings)
	default:
		b.WriteString("Status: ALL CHECKS PASSED\n")
	}
	return b.String()
}

func checkAgyBinary(rep *DoctorReport) DoctorCheck {
	agyPath := findAgyExecutable()
	if agyPath == "" {
		return DoctorCheck{
			ID:          "agy_binary",
			Name:        "Antigravity CLI (agy)",
			Status:      CheckWarn,
			Summary:     "agy executable not found on PATH",
			Remediation: "Ensure ~/.local/bin is in your PATH or install Antigravity CLI.",
		}
	}
	rep.AgyPath = agyPath

	ver := strings.TrimSpace(os.Getenv("ANTIGRAVITY_LS_VERSION"))
	if out, err := runCmdQuick(agyPath, "--version"); err == nil && out != "" {
		ver = firstLine(out)
	}
	rep.AgyVersion = ver

	summary := agyPath
	if ver != "" {
		summary = fmt.Sprintf("%s (%s)", ver, agyPath)
	}
	return DoctorCheck{
		ID:      "agy_binary",
		Name:    "Antigravity CLI (agy)",
		Status:  CheckOK,
		Summary: summary,
	}
}

func checkSettingsStatusLine(rep *DoctorReport) DoctorCheck {
	settings, existed, err := readJSONMapPreserveNumbers(rep.SettingsPath)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return DoctorCheck{
				ID:      "settings_statusline",
				Name:    "settings.json statusLine",
				Status:  CheckWarn,
				Summary: "permission denied reading settings.json (sandboxed shell)",
				Detail:  rep.SettingsPath,
			}
		}
		return DoctorCheck{
			ID:          "settings_statusline",
			Name:        "settings.json statusLine",
			Status:      CheckFail,
			Summary:     fmt.Sprintf("invalid settings.json: %v", err),
			Detail:      rep.SettingsPath,
			Remediation: "Fix JSON syntax in ~/.gemini/antigravity-cli/settings.json, then run `antigravity-hud install`.",
		}
	}

	if !existed {
		return DoctorCheck{
			ID:          "settings_statusline",
			Name:        "settings.json statusLine",
			Status:      CheckWarn,
			Summary:     "settings.json not created yet",
			Detail:      rep.SettingsPath,
			Remediation: "Run `antigravity-hud install` to wire statusLine automatically.",
		}
	}

	rawSL, ok := settings["statusLine"]
	if !ok || rawSL == nil {
		return DoctorCheck{
			ID:          "settings_statusline",
			Name:        "settings.json statusLine",
			Status:      CheckWarn,
			Summary:     "statusLine not configured",
			Detail:      rep.SettingsPath,
			Remediation: "Run `antigravity-hud install` or `/statusline ~/.gemini/config/plugins/antigravity-hud/bin/antigravity-hud render`.",
		}
	}

	slMap, ok := rawSL.(map[string]any)
	if !ok {
		return DoctorCheck{
			ID:          "settings_statusline",
			Name:        "settings.json statusLine",
			Status:      CheckFail,
			Summary:     "statusLine field is not a JSON object",
			Remediation: "Run `antigravity-hud install` to repair statusLine.",
		}
	}

	cmd, _ := slMap["command"].(string)
	cmd = strings.TrimSpace(cmd)
	rep.StatusLineCmd = cmd

	enabled := true
	if enVal, hasEn := slMap["enabled"]; hasEn {
		if b, ok := enVal.(bool); ok {
			enabled = b
		}
	}
	rep.StatusLineEnabled = enabled

	if !isAntigravityHudCommand(cmd) {
		return DoctorCheck{
			ID:          "settings_statusline",
			Name:        "settings.json statusLine",
			Status:      CheckWarn,
			Summary:     "custom statusLine points to a different command",
			Detail:      cmd,
			Remediation: "Run `antigravity-hud install` (backs up your existing command automatically).",
		}
	}

	rep.StatusLineWired = true
	if !enabled {
		return DoctorCheck{
			ID:          "settings_statusline",
			Name:        "settings.json statusLine",
			Status:      CheckWarn,
			Summary:     "wired to antigravity-hud, but currently disabled (enabled: false)",
			Detail:      cmd,
			Remediation: "Run `/statusline on` inside agy or re-run `antigravity-hud install`.",
		}
	}

	if binCandidate := extractBinaryFromRenderCmd(cmd); binCandidate != "" {
		expanded := core.ExpandHome(binCandidate)
		if !isRegularFile(expanded) {
			return DoctorCheck{
				ID:          "settings_statusline",
				Name:        "settings.json statusLine",
				Status:      CheckWarn,
				Summary:     "wired in settings.json, but target binary does not exist on disk",
				Detail:      expanded,
				Remediation: "Reinstall via `agy plugin install https://github.com/redpeak5421/antigravity-hud` and run `~/.gemini/config/plugins/antigravity-hud/bin/antigravity-hud install`.",
			}
		}
		if !isExecutableFile(expanded) {
			return DoctorCheck{
				ID:          "settings_statusline",
				Name:        "settings.json statusLine",
				Status:      CheckWarn,
				Summary:     "wired in settings.json, but target executable is not marked executable (+x)",
				Detail:      expanded,
				Remediation: fmt.Sprintf("Run `chmod +x %s` or reinstall the plugin.", shellSingleQuote(expanded)),
			}
		}
		if isBootstrapLauncher(expanded) {
			return DoctorCheck{
				ID:      "settings_statusline",
				Name:    "settings.json statusLine",
				Status:  CheckOK,
				Summary: "active and wired to antigravity-hud (bootstrap launcher; hydrates native binary on first run)",
				Detail:  cmd,
			}
		}
	}

	return DoctorCheck{
		ID:      "settings_statusline",
		Name:    "settings.json statusLine",
		Status:  CheckOK,
		Summary: "active and wired to antigravity-hud",
		Detail:  cmd,
	}
}

func checkPluginInstallPath(rep *DoctorReport) DoctorCheck {
	manifestPath := filepath.Join(rep.PluginDir, "plugin.json")
	binPath := filepath.Join(rep.PluginDir, "bin", binaryFilename())
	if isRegularFile(manifestPath) && isRegularFile(binPath) {
		rep.PluginInstalled = true
		if !isExecutableFile(binPath) {
			rep.PluginBinaryMode = "not_executable"
			return DoctorCheck{
				ID:          "plugin_install",
				Name:        "Plugin Bundle",
				Status:      CheckWarn,
				Summary:     fmt.Sprintf("installed at %s, but bin/%s is not executable (+x)", rep.PluginDir, binaryFilename()),
				Detail:      binPath,
				Remediation: fmt.Sprintf("Run `chmod +x %s` or reinstall via `agy plugin install https://github.com/redpeak5421/antigravity-hud`.", shellSingleQuote(binPath)),
			}
		}
		if isBootstrapLauncher(binPath) {
			rep.PluginBinaryMode = "bootstrap"
			detail := ""
			cachedBin := expectedHydratedBinaryPath(rep.PluginDir)
			if isExecutableFile(cachedBin) {
				detail = fmt.Sprintf("cached native binary ready at %s", cachedBin)
			}
			return DoctorCheck{
				ID:      "plugin_install",
				Name:    "Plugin Bundle",
				Status:  CheckOK,
				Summary: fmt.Sprintf("installed at %s (bootstrap launcher; hydrates native binary on first run)", rep.PluginDir),
				Detail:  detail,
			}
		}
		rep.PluginBinaryMode = "native"
		return DoctorCheck{
			ID:      "plugin_install",
			Name:    "Plugin Bundle",
			Status:  CheckOK,
			Summary: fmt.Sprintf("installed at %s (native binary)", rep.PluginDir),
		}
	}
	if isRegularFile(manifestPath) {
		rep.PluginInstalled = true
		rep.PluginBinaryMode = "missing"
		return DoctorCheck{
			ID:          "plugin_install",
			Name:        "Plugin Bundle",
			Status:      CheckWarn,
			Summary:     "plugin.json present, but bin/antigravity-hud launcher/binary is missing",
			Detail:      binPath,
			Remediation: "Reinstall via `agy plugin install https://github.com/redpeak5421/antigravity-hud`.",
		}
	}
	rep.PluginBinaryMode = "missing"
	return DoctorCheck{
		ID:          "plugin_install",
		Name:        "Plugin Bundle",
		Status:      CheckWarn,
		Summary:     "not installed in global plugins directory",
		Detail:      rep.PluginDir,
		Remediation: "Run `agy plugin install https://github.com/redpeak5421/antigravity-hud`.",
	}
}

func expectedHydratedBinaryPath(pluginDir string) string {
	ver := core.Version
	var manifest struct {
		Version string `json:"version"`
	}
	if err := readJSONStructPreserveNumbers(filepath.Join(pluginDir, "plugin.json"), &manifest); err == nil {
		if v := strings.TrimPrefix(strings.TrimSpace(manifest.Version), "v"); v != "" {
			ver = v
		}
	}
	return filepath.Join(core.DataDir(), "bin", fmt.Sprintf("%s-v%s-%s-%s", core.PluginName, ver, runtime.GOOS, runtime.GOARCH))
}

func checkDataDirPermissions(rep *DoctorReport) DoctorCheck {
	if err := os.MkdirAll(rep.DataDir, 0o700); err != nil {
		return DoctorCheck{
			ID:          "data_dir",
			Name:        "Plugin Data Directory",
			Status:      CheckFail,
			Summary:     fmt.Sprintf("cannot create data directory: %v", err),
			Detail:      rep.DataDir,
			Remediation: "Check directory ownership and permissions on ~/.gemini/config/plugin_data.",
		}
	}

	probe, err := os.CreateTemp(rep.DataDir, ".hud-doctor-*")
	if err != nil {
		return DoctorCheck{
			ID:          "data_dir",
			Name:        "Plugin Data Directory",
			Status:      CheckFail,
			Summary:     fmt.Sprintf("data directory is not writable: %v", err),
			Detail:      rep.DataDir,
			Remediation: fmt.Sprintf("chmod 0700 %s", rep.DataDir),
		}
	}
	probeName := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probeName)

	rep.DataDirWritable = true
	cfgNote := "config.json will be created on install"
	if isRegularFile(rep.ConfigPath) {
		cfgNote = "config.json present"
	}

	return DoctorCheck{
		ID:      "data_dir",
		Name:    "Plugin Data Directory",
		Status:  CheckOK,
		Summary: fmt.Sprintf("writable (%s)", cfgNote),
		Detail:  rep.DataDir,
	}
}

func checkTerminalColorTier(rep *DoctorReport) DoctorCheck {
	tier := DetectColorTier()
	rep.ColorTier = tier

	if tier == "none" {
		return DoctorCheck{
			ID:      "color_tier",
			Name:    "Terminal Color Tier",
			Status:  CheckInfo,
			Summary: "monochrome (NO_COLOR or TERM=dumb active)",
		}
	}
	return DoctorCheck{
		ID:      "color_tier",
		Name:    "Terminal Color Tier",
		Status:  CheckOK,
		Summary: fmt.Sprintf("%s (TERM=%q, COLORTERM=%q)", tier, os.Getenv("TERM"), os.Getenv("COLORTERM")),
	}
}

func checkOSC8Capability(rep *DoctorReport) DoctorCheck {
	supported, reason := DetectOSC8Support()
	rep.OSC8Supported = supported
	if supported {
		return DoctorCheck{
			ID:      "osc8_links",
			Name:    "OSC 8 Hyperlinks",
			Status:  CheckOK,
			Summary: fmt.Sprintf("supported (%s)", reason),
		}
	}
	return DoctorCheck{
		ID:      "osc8_links",
		Name:    "OSC 8 Hyperlinks",
		Status:  CheckInfo,
		Summary: fmt.Sprintf("auto-disabled (%s)", reason),
	}
}

func checkMultiplexerSupport(rep *DoctorReport) DoctorCheck {
	activeMux, available := DetectMultiplexer()
	rep.Multiplexer = activeMux
	rep.AvailableMuxes = available
	rep.DockSupported = activeMux != "none" || len(available) > 0

	if activeMux != "none" {
		return DoctorCheck{
			ID:      "multiplexer_dock",
			Name:    "Companion Dock Support",
			Status:  CheckOK,
			Summary: fmt.Sprintf("active %s session detected (<2ms auto-refocus dock ready)", activeMux),
		}
	}
	if len(available) > 0 {
		return DoctorCheck{
			ID:      "multiplexer_dock",
			Name:    "Companion Dock Support",
			Status:  CheckInfo,
			Summary: fmt.Sprintf("not currently inside a multiplexer (installed: %s)", strings.Join(available, ", ")),
			Detail:  "Launch inside tmux, WezTerm, Kitty, or Zellij to use `antigravity-hud dock` split strip.",
		}
	}
	return DoctorCheck{
		ID:      "multiplexer_dock",
		Name:    "Companion Dock Support",
		Status:  CheckInfo,
		Summary: "standalone terminal (Tier 1 OSC 8 + Tier 3 `antigravity-hud dashboard` available)",
	}
}

func checkGitAvailability(rep *DoctorReport) DoctorCheck {
	gitPath, err := exec.LookPath("git")
	if err != nil || gitPath == "" {
		return DoctorCheck{
			ID:          "git_cli",
			Name:        "Git CLI (/undo & VCS)",
			Status:      CheckWarn,
			Summary:     "git binary not found on PATH",
			Remediation: "Install git to enable `/undo` shadow checkpoints and ahead/behind diff stats.",
		}
	}
	rep.GitAvailable = true
	ver := ""
	if out, vErr := runCmdQuick(gitPath, "--version"); vErr == nil {
		ver = firstLine(out)
	}
	rep.GitVersion = ver
	summary := gitPath
	if ver != "" {
		summary = fmt.Sprintf("%s (%s)", ver, gitPath)
	}
	return DoctorCheck{
		ID:      "git_cli",
		Name:    "Git CLI (/undo & VCS)",
		Status:  CheckOK,
		Summary: summary,
	}
}

func checkCachedUpdateStatus(rep *DoctorReport) DoctorCheck {
	// Strictly passive: read cached update-check.json only, NEVER make network calls.
	cache, err := updater.ReadUpdateCheckCache()
	if err != nil || cache == nil {
		return DoctorCheck{
			ID:      "update_status",
			Name:    "Updates (cached)",
			Status:  CheckInfo,
			Summary: "no cached update check yet (run 'antigravity-hud update --check' or 'antigravity-hud update')",
		}
	}

	if !cache.CheckedAt.IsZero() {
		rep.UpdateCheckedAt = cache.CheckedAt.UTC().Format(time.RFC3339)
	}
	age := formatCachedAge(cache.CheckedAt)

	if cache.NoReleasesYet {
		if v := updater.NormalizeVersion(cache.LatestVersion); v != "" {
			rep.LatestVersion = v
			return DoctorCheck{
				ID:      "update_status",
				Name:    "Updates (cached)",
				Status:  CheckInfo,
				Summary: fmt.Sprintf("no published GitHub releases yet (main v%s, checked %s)", v, age),
				Detail:  "Run 'antigravity-hud update --main' to update from main, or 'antigravity-hud update' once a release is published.",
			}
		}
		return DoctorCheck{
			ID:      "update_status",
			Name:    "Updates (cached)",
			Status:  CheckInfo,
			Summary: fmt.Sprintf("no published GitHub releases yet (checked %s)", age),
			Detail:  "Run 'antigravity-hud update --main' to update from main.",
		}
	}

	latest := updater.NormalizeVersion(cache.LatestVersion)
	if latest == "" {
		return DoctorCheck{
			ID:      "update_status",
			Name:    "Updates (cached)",
			Status:  CheckInfo,
			Summary: fmt.Sprintf("checked %s (run 'antigravity-hud update --check' to refresh)", age),
		}
	}
	rep.LatestVersion = latest

	// Re-evaluate against live binary + installed plugin.json versions so upgrading clears stale alerts.
	pluginVer := ""
	if rep.PluginInstalled {
		var manifest struct {
			Version string `json:"version"`
		}
		if err := readJSONStructPreserveNumbers(filepath.Join(rep.PluginDir, "plugin.json"), &manifest); err == nil {
			pluginVer = updater.NormalizeVersion(manifest.Version)
		}
	}

	needs, binOut, plugOut, nErr := updater.NeedsUpdate(core.Version, pluginVer, latest)
	if nErr == nil && needs {
		rep.UpdateAvailable = true
		from := "v" + updater.NormalizeVersion(core.Version)
		if !binOut && plugOut && pluginVer != "" {
			from = fmt.Sprintf("plugin v%s (binary v%s)", pluginVer, updater.NormalizeVersion(core.Version))
		}
		return DoctorCheck{
			ID:          "update_status",
			Name:        "Updates (cached)",
			Status:      CheckWarn,
			Summary:     fmt.Sprintf("update available: %s -> v%s (checked %s)", from, latest, age),
			Detail:      cache.ReleaseURL,
			Remediation: "Run `antigravity-hud update` to upgrade.",
		}
	}

	return DoctorCheck{
		ID:      "update_status",
		Name:    "Updates (cached)",
		Status:  CheckOK,
		Summary: fmt.Sprintf("up to date (v%s, checked %s)", updater.NormalizeVersion(core.Version), age),
		Detail:  "Run 'antigravity-hud update --check' to check for newer releases.",
	}
}

func formatCachedAge(t time.Time) string {
	if t.IsZero() {
		return "recently"
	}
	d := time.Since(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}

// DetectColorTier returns "TrueColor", "256", "16", or "none" based on standard terminal env vars.
func DetectColorTier() string {
	if _, noColor := os.LookupEnv("NO_COLOR"); noColor {
		return "none"
	}
	term := strings.ToLower(strings.TrimSpace(os.Getenv("TERM")))
	if term == "dumb" {
		return "none"
	}
	ct := strings.ToLower(strings.TrimSpace(os.Getenv("COLORTERM")))
	if strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit") {
		return "TrueColor"
	}
	tp := strings.ToLower(strings.TrimSpace(os.Getenv("TERM_PROGRAM")))
	switch {
	case strings.Contains(tp, "iterm"),
		strings.Contains(tp, "wezterm"),
		strings.Contains(tp, "ghostty"),
		strings.Contains(tp, "vscode"),
		strings.Contains(tp, "cursor"),
		strings.Contains(tp, "zed"),
		strings.Contains(tp, "alacritty"),
		strings.Contains(tp, "warp"),
		strings.Contains(tp, "rio"),
		strings.Contains(tp, "hyper"):
		return "TrueColor"
	}
	if os.Getenv("KITTY_WINDOW_ID") != "" || os.Getenv("WT_SESSION") != "" {
		return "TrueColor"
	}
	if strings.Contains(term, "256color") || tp == "apple_terminal" {
		return "256"
	}
	return "16"
}

// DetectOSC8Support reports whether OSC 8 clickable hyperlinks are safe to emit in the current terminal.
func DetectOSC8Support() (bool, string) {
	if _, noColor := os.LookupEnv("NO_COLOR"); noColor {
		return false, "NO_COLOR is set"
	}
	term := strings.ToLower(strings.TrimSpace(os.Getenv("TERM")))
	if term == "dumb" {
		return false, "TERM=dumb"
	}
	if strings.HasPrefix(term, "screen") && os.Getenv("TMUX") == "" {
		return false, "GNU screen without passthrough"
	}
	tp := strings.TrimSpace(os.Getenv("TERM_PROGRAM"))
	if strings.EqualFold(tp, "Apple_Terminal") && (os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "") {
		return false, "Apple_Terminal over SSH"
	}
	if tp != "" {
		return true, tp
	}
	if os.Getenv("KITTY_WINDOW_ID") != "" {
		return true, "kitty"
	}
	if os.Getenv("TMUX") != "" {
		return true, "tmux"
	}
	return true, "ANSI OSC 8 capable"
}

// DetectMultiplexer identifies both the active multiplexer session ("tmux"|"wezterm"|"kitty"|"zellij"|"none")
// and any multiplexer CLIs installed on PATH.
func DetectMultiplexer() (active string, installed []string) {
	active = "none"
	switch {
	case os.Getenv("TMUX") != "":
		active = "tmux"
	case os.Getenv("WEZTERM_PANE") != "" || strings.EqualFold(os.Getenv("TERM_PROGRAM"), "WezTerm"):
		active = "wezterm"
	case os.Getenv("KITTY_WINDOW_ID") != "":
		active = "kitty"
	case os.Getenv("ZELLIJ") != "" || os.Getenv("ZELLIJ_SESSION_NAME") != "":
		active = "zellij"
	}

	for _, candidate := range []string{"tmux", "wezterm", "kitty", "zellij"} {
		if p, err := exec.LookPath(candidate); err == nil && p != "" {
			installed = append(installed, candidate)
		}
	}
	return active, installed
}

func findAgyExecutable() string {
	if envExe := strings.TrimSpace(os.Getenv("ANTIGRAVITY_AGENTAPI_EXE")); envExe != "" {
		expanded := core.ExpandHome(envExe)
		if isRegularFile(expanded) {
			return expanded
		}
	}
	if p, err := exec.LookPath("agy"); err == nil && p != "" {
		return p
	}
	candidates := []string{
		filepath.Join(core.HomeDir(), ".local", "bin", "agy"),
		"/opt/homebrew/bin/agy",
		"/usr/local/bin/agy",
	}
	for _, c := range candidates {
		if isRegularFile(c) {
			return c
		}
	}
	return ""
}

func extractBinaryFromRenderCmd(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return ""
	}

	// Strip standard trailing subcommand (" render" or " statusline") if present.
	rawBin := cmd
	for _, suffix := range []string{" render", " statusline"} {
		if strings.HasSuffix(rawBin, suffix) {
			rawBin = strings.TrimSpace(strings.TrimSuffix(rawBin, suffix))
			break
		}
	}

	// Exact inverse for POSIX single-quoted paths including '\'' apostrophe escapes.
	if strings.HasPrefix(rawBin, "'") && strings.HasSuffix(rawBin, "'") && len(rawBin) >= 2 {
		inner := rawBin[1 : len(rawBin)-1]
		return strings.ReplaceAll(inner, `'\''`, `'`)
	}

	// Exact inverse for double-quoted paths including \" and \\ escapes.
	if strings.HasPrefix(rawBin, `"`) && strings.HasSuffix(rawBin, `"`) && len(rawBin) >= 2 {
		var b strings.Builder
		inner := rawBin[1 : len(rawBin)-1]
		for i := 0; i < len(inner); i++ {
			if inner[i] == '\\' && i+1 < len(inner) && (inner[i+1] == '"' || inner[i+1] == '\\') {
				b.WriteByte(inner[i+1])
				i++
				continue
			}
			b.WriteByte(inner[i])
		}
		return b.String()
	}

	// Fallback token parser when extra flags follow a quoted binary path.
	if strings.HasPrefix(cmd, "'") {
		var b strings.Builder
		for i := 1; i < len(cmd); {
			if cmd[i] == '\'' {
				if strings.HasPrefix(cmd[i:], `'\''`) {
					b.WriteByte('\'')
					i += 4
					continue
				}
				return b.String()
			}
			b.WriteByte(cmd[i])
			i++
		}
		return b.String()
	}
	if strings.HasPrefix(cmd, `"`) {
		var b strings.Builder
		for i := 1; i < len(cmd); i++ {
			if cmd[i] == '\\' && i+1 < len(cmd) && (cmd[i+1] == '"' || cmd[i+1] == '\\') {
				b.WriteByte(cmd[i+1])
				i++
				continue
			}
			if cmd[i] == '"' {
				return b.String()
			}
			b.WriteByte(cmd[i])
		}
		return b.String()
	}

	fields := strings.Fields(rawBin)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func runCmdQuick(bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if idx := strings.IndexAny(s, "\r\n"); idx >= 0 {
		return strings.TrimSpace(s[:idx])
	}
	return s
}
