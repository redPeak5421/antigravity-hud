package installer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

const (
	defaultSettingsSchema = "https://antigravity.google/schemas/v1/settings.json"
	shellHookStartMarker  = "# >>> antigravity-hud >>>"
	shellHookEndMarker    = "# <<< antigravity-hud <<<"
)

// InstallOptions configures how `antigravity-hud` is wired into Antigravity CLI's settings.json.
type InstallOptions struct {
	// BinPath overrides automatic binary resolution when non-empty.
	BinPath string `json:"bin_path,omitempty"`
	// Padding sets blank lines prepended above custom statusLine output (default: 0).
	Padding int `json:"padding,omitempty"`
	// StackWithDefault stacks custom HUD below Antigravity CLI's built-in statusline when true.
	StackWithDefault bool `json:"stack_with_default,omitempty"`
	// Preset optionally initializes config.json with a specific preset when config.json does not exist yet.
	Preset core.Preset `json:"preset,omitempty"`
	// Theme optionally initializes config.json with a specific theme when config.json does not exist yet.
	Theme string `json:"theme,omitempty"`
	// SetupLinks optionally generates WezTerm, tmux, and OS `agy-hud://` link handlers during install.
	SetupLinks bool `json:"setup_links,omitempty"`
	// ShellHook controls installation of the pure-Go PTY `agy()` wrapper in ~/.zshrc (default: true when nil).
	ShellHook *bool `json:"shell_hook,omitempty"`
}

// InstallReport summarizes changes made by Install.
type InstallReport struct {
	SettingsPath       string            `json:"settings_path"`
	ConfigPath         string            `json:"config_path"`
	ConfigCreated      bool              `json:"config_created"`
	BinaryPath         string            `json:"binary_path"`
	Command            string            `json:"command"`
	PreviousCommand    string            `json:"previous_command,omitempty"`
	BackedUpPrevious   bool              `json:"backed_up_previous"`
	BackupPath         string            `json:"backup_path,omitempty"`
	AlreadyInstalled   bool              `json:"already_installed"`
	PreservedKeysCount int               `json:"preserved_keys_count"`
	ShellHookPath      string            `json:"shell_hook_path,omitempty"`
	ShellHookUpdated   bool              `json:"shell_hook_updated"`
	ShellHookRemoved   bool              `json:"shell_hook_removed,omitempty"`
	LinksReport        *LinksSetupReport `json:"links_report,omitempty"`
}

// UninstallReport summarizes changes made by Uninstall.
type UninstallReport struct {
	SettingsPath       string `json:"settings_path"`
	WasInstalled       bool   `json:"was_installed"`
	RemovedCommand     string `json:"removed_command,omitempty"`
	RestoredPrevious   bool   `json:"restored_previous"`
	RestoredCommand    string `json:"restored_command,omitempty"`
	PreservedKeysCount int    `json:"preserved_keys_count"`
	DataDir            string `json:"data_dir"`
	ShellHookPath      string `json:"shell_hook_path,omitempty"`
	ShellHookRemoved   bool   `json:"shell_hook_removed"`
}

// PreviousStatusLineBackup stores a user's pre-existing non-HUD statusLine configuration
// inside HUD state so `Uninstall(true)` can restore it cleanly.
type PreviousStatusLineBackup struct {
	SavedAt    time.Time      `json:"saved_at"`
	Command    string         `json:"command"`
	StatusLine map[string]any `json:"status_line"`
}

// PreviousStatusLineBackupPath returns <DataDir()>/state/previous-statusline.json.
func PreviousStatusLineBackupPath() string {
	return filepath.Join(core.SessionStateDir(), "previous-statusline.json")
}

// Install atomically wires `antigravity-hud render` into `~/.gemini/antigravity-cli/settings.json`
// with 0600 permissions while preserving 100% of existing unknown CLI settings keys,
// backing up any previous non-HUD statusLine, and initializing default config.json if missing.
func Install(opts InstallOptions) (*InstallReport, error) {
	binPath := ResolveBinaryPath(opts.BinPath)
	hudCmd := formatRenderCommand(binPath)

	settingsPath := core.SettingsJSONPath()
	settings, existed, err := readJSONMapPreserveNumbers(settingsPath)
	if err != nil {
		return nil, fmt.Errorf("installer: read %s: %w", settingsPath, err)
	}
	if !existed {
		settings = map[string]any{
			"$schema": defaultSettingsSchema,
		}
	}

	// Ensure HUD persistent directories exist at 0700.
	for _, dir := range []string{core.DataDir(), core.CacheDir(), core.SessionStateDir()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("installer: mkdir %s: %w", dir, err)
		}
	}

	report := &InstallReport{
		SettingsPath: settingsPath,
		ConfigPath:   core.PrimaryUserConfigPath(),
		BinaryPath:   binPath,
		Command:      hudCmd,
	}

	// Inspect existing statusLine if present.
	if rawSL, ok := settings["statusLine"]; ok && rawSL != nil {
		if slMap, ok := rawSL.(map[string]any); ok {
			existingCmd, _ := slMap["command"].(string)
			existingCmd = strings.TrimSpace(existingCmd)
			if existingCmd != "" {
				if isAntigravityHudCommand(existingCmd) {
					report.AlreadyInstalled = true
				} else {
					report.PreviousCommand = existingCmd
					backup := PreviousStatusLineBackup{
						SavedAt:    time.Now().UTC(),
						Command:    existingCmd,
						StatusLine: cloneShallowMap(slMap),
					}
					backupPath := PreviousStatusLineBackupPath()
					if err := core.WriteJSONAtomic(backupPath, backup); err != nil {
						return nil, fmt.Errorf("installer: backup previous statusLine: %w", err)
					}
					report.BackedUpPrevious = true
					report.BackupPath = backupPath
				}
			}
		}
	}

	padding := opts.Padding
	if padding < 0 {
		padding = 0
	}

	// Count preserved non-statusLine top-level keys.
	for k := range settings {
		if k != "statusLine" {
			report.PreservedKeysCount++
		}
	}

	settings["statusLine"] = map[string]any{
		"type":               "command",
		"command":            hudCmd,
		"padding":            padding,
		"enabled":            true,
		"stack_with_default": opts.StackWithDefault,
	}

	if err := core.WriteJSONAtomic(settingsPath, settings); err != nil {
		return nil, fmt.Errorf("installer: write %s: %w", settingsPath, err)
	}

	// Initialize default user config.json if it does not exist yet, or upgrade existing config.json
	// to keep all OSC 8 links/actions disabled (pure-Go PTY mouse handles clicks without terminal link popups)
	// and disable unpasted clipboard/screenshot probing while preserving all other keys.
	if _, statErr := os.Stat(report.ConfigPath); errors.Is(statErr, os.ErrNotExist) {
		cfg := core.DefaultConfig()
		if strings.TrimSpace(string(opts.Preset)) != "" {
			cfg = core.ApplyPreset(cfg, opts.Preset)
		}
		if theme := strings.TrimSpace(opts.Theme); theme != "" {
			cfg.Theme = theme
		}
		if err := core.WriteJSONAtomic(report.ConfigPath, cfg); err != nil {
			return nil, fmt.Errorf("installer: initialize %s: %w", report.ConfigPath, err)
		}
		report.ConfigCreated = true
	} else if statErr == nil {
		if cfgMap, existed, rErr := readJSONMapPreserveNumbers(report.ConfigPath); rErr == nil && existed {
			changed := false
			if v, has := cfgMap["osc8Links"].(bool); !has || v {
				cfgMap["osc8Links"] = false
				changed = true
			}
			if v, has := cfgMap["osc8Actions"].(bool); !has || v {
				cfgMap["osc8Actions"] = false
				changed = true
			}
			dispMap, ok := cfgMap["display"].(map[string]any)
			if !ok || dispMap == nil {
				dispMap = map[string]any{}
				cfgMap["display"] = dispMap
				changed = true
			}
			if v, has := dispMap["showClipboard"].(bool); !has || v {
				dispMap["showClipboard"] = false
				changed = true
			}
			if v, has := dispMap["showRecentScreenshots"].(bool); !has || v {
				dispMap["showRecentScreenshots"] = false
				changed = true
			}
			if changed {
				if wErr := core.WriteJSONAtomic(report.ConfigPath, cfgMap); wErr != nil {
					return nil, fmt.Errorf("installer: upgrade defaults in %s: %w", report.ConfigPath, wErr)
				}
			}
		}
	}

	// Remove any stale clipboard cache file from prior versions.
	_ = os.Remove(core.ClipboardCachePath())

	// Reset any session UI states previously stuck in "zen" mode back to default ("")
	// so users who accidentally cycled into Zen recover full HUD telemetry on upgrade.
	resetStuckZenSessionStates()

	// Install/update the zero-daemon pure-Go PTY `agy()` wrapper in ~/.zshrc by default
	// (when opts.ShellHook == nil or *opts.ShellHook == true), or remove the marked block cleanly
	// when opts.ShellHook != nil && !*opts.ShellHook, unless AGY_HUD_SKIP_SHELL_RC=1.
	wantShellHook := true
	if opts.ShellHook != nil {
		wantShellHook = *opts.ShellHook
	}
	if os.Getenv("AGY_HUD_SKIP_SHELL_RC") != "1" {
		zshrcPath := filepath.Join(core.HomeDir(), ".zshrc")
		if wantShellHook {
			updated, shErr := upsertZshShellHook(zshrcPath, binPath)
			if shErr != nil {
				return report, fmt.Errorf("installer: update shell hook %s: %w", zshrcPath, shErr)
			}
			report.ShellHookPath = zshrcPath
			report.ShellHookUpdated = updated
		} else {
			removed, shErr := removeZshShellHook(zshrcPath)
			if shErr != nil {
				return report, fmt.Errorf("installer: remove legacy shell hook %s: %w", zshrcPath, shErr)
			}
			if removed {
				report.ShellHookPath = zshrcPath
				report.ShellHookRemoved = true
				report.ShellHookUpdated = true
			}
		}
	}

	if opts.SetupLinks {
		linksRep, err := SetupOSLinksWithOptions(LinksSetupOptions{
			BinPath:        binPath,
			RegisterWithOS: true,
		})
		if err != nil {
			return report, fmt.Errorf("installer: setup links: %w", err)
		}
		report.LinksReport = linksRep
	}

	return report, nil
}

// Uninstall cleanly removes `antigravity-hud` from `~/.gemini/antigravity-cli/settings.json`
// (or restores a backed-up previous non-HUD statusLine when restorePrevious is true)
// and removes the marked `~/.zshrc` shell hook block without modifying any other CLI settings.
func Uninstall(restorePrevious bool) (*UninstallReport, error) {
	settingsPath := core.SettingsJSONPath()
	report := &UninstallReport{
		SettingsPath: settingsPath,
		DataDir:      core.DataDir(),
	}

	if os.Getenv("AGY_HUD_SKIP_SHELL_RC") != "1" {
		zshrcPath := filepath.Join(core.HomeDir(), ".zshrc")
		if removed, shErr := removeZshShellHook(zshrcPath); shErr == nil && removed {
			report.ShellHookPath = zshrcPath
			report.ShellHookRemoved = true
		}
	}

	settings, existed, err := readJSONMapPreserveNumbers(settingsPath)
	if err != nil {
		return nil, fmt.Errorf("installer: read %s: %w", settingsPath, err)
	}
	if !existed {
		return report, nil
	}

	for k := range settings {
		if k != "statusLine" {
			report.PreservedKeysCount++
		}
	}

	rawSL, hasSL := settings["statusLine"]
	if !hasSL || rawSL == nil {
		return report, nil
	}

	slMap, ok := rawSL.(map[string]any)
	if !ok {
		return report, nil
	}

	existingCmd, _ := slMap["command"].(string)
	existingCmd = strings.TrimSpace(existingCmd)
	if !isAntigravityHudCommand(existingCmd) {
		// Never clobber another custom statusLine owned by the user.
		return report, nil
	}

	report.WasInstalled = true
	report.RemovedCommand = existingCmd

	restored := false
	if restorePrevious {
		backupPath := PreviousStatusLineBackupPath()
		var backup PreviousStatusLineBackup
		if bErr := readJSONStructPreserveNumbers(backupPath, &backup); bErr == nil &&
			len(backup.StatusLine) > 0 &&
			!isAntigravityHudCommand(backup.Command) {
			settings["statusLine"] = backup.StatusLine
			report.RestoredPrevious = true
			report.RestoredCommand = backup.Command
			restored = true
			_ = os.Remove(backupPath)
		}
	}

	if !restored {
		delete(settings, "statusLine")
	}

	if err := core.WriteJSONAtomic(settingsPath, settings); err != nil {
		return nil, fmt.Errorf("installer: write %s: %w", settingsPath, err)
	}

	return report, nil
}

// ResolveBinaryPath resolves the best executable path for `antigravity-hud`:
//  1. Explicit binPath override (if non-empty)
//  2. Installed plugin path: `<PluginInstallDir()>/bin/antigravity-hud` (when present)
//  3. Current running executable (`os.Executable()`), unless running inside `go test`
//  4. Local `./bin/antigravity-hud` (if present in working directory)
//  5. Canonical `<PluginInstallDir()>/bin/antigravity-hud` fallback
func ResolveBinaryPath(explicit string) string {
	if trimmed := strings.TrimSpace(explicit); trimmed != "" {
		return filepath.Clean(core.ExpandHome(trimmed))
	}

	pluginBin := filepath.Join(core.PluginInstallDir(), "bin", binaryFilename())
	if isRegularFile(pluginBin) {
		return pluginBin
	}

	if exe, err := os.Executable(); err == nil && strings.TrimSpace(exe) != "" {
		cleanExe := filepath.Clean(exe)
		if !isGoTestBinary(cleanExe) && isRegularFile(cleanExe) {
			return cleanExe
		}
	}

	if wd, err := os.Getwd(); err == nil && wd != "" {
		localBin := filepath.Join(wd, "bin", binaryFilename())
		if isRegularFile(localBin) {
			return localBin
		}
	}

	return pluginBin
}

func binaryFilename() string {
	if runtime.GOOS == "windows" {
		return core.PluginName + ".exe"
	}
	return core.PluginName
}

func isGoTestBinary(p string) bool {
	base := strings.ToLower(filepath.Base(p))
	if strings.HasSuffix(base, ".test") || strings.HasSuffix(base, ".test.exe") {
		return true
	}
	return strings.Contains(filepath.ToSlash(p), "/go-build")
}

func isRegularFile(p string) bool {
	if p == "" {
		return false
	}
	info, err := os.Stat(p)
	if err != nil {
		return false
	}
	return !info.IsDir()
}

func isExecutableFile(p string) bool {
	if p == "" {
		return false
	}
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode().Perm()&0o111 != 0
}

// isBootstrapLauncher reports whether p starts with a POSIX shebang (`#!`),
// identifying the portable self-bootstrapping `bin/antigravity-hud` launcher
// before it atomically replaces itself with a native binary.
func isBootstrapLauncher(p string) bool {
	if p == "" {
		return false
	}
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	var hdr [2]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return false
	}
	return hdr[0] == '#' && hdr[1] == '!'
}

func formatRenderCommand(binPath string) string {
	binPath = strings.TrimSpace(binPath)
	if strings.ContainsAny(binPath, " \t\"'\\$") {
		if runtime.GOOS == "windows" {
			return `"` + strings.ReplaceAll(binPath, `"`, `\"`) + `" render`
		}
		return "'" + strings.ReplaceAll(binPath, "'", `'\''`) + "' render"
	}
	return binPath + " render"
}

func isAntigravityHudCommand(cmd string) bool {
	lower := strings.ToLower(strings.TrimSpace(cmd))
	return strings.Contains(lower, "antigravity-hud")
}

func cloneShallowMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// resetStuckZenSessionStates scans SessionStateDir for per-session UI state files
// stuck in PresetZen (e.g. from accidental single-click cycling in prior versions)
// and clears their active_preset override back to "" (inheriting user/default Standard),
// plus updates any matching snapshot cache file. Non-zen states are left untouched.
func resetStuckZenSessionStates() {
	stateDir := core.SessionStateDir()
	entries, err := os.ReadDir(stateDir)
	if err != nil {
		return
	}
	now := time.Now().UTC()
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		if name == "latest.json" ||
			name == "previous-statusline.json" ||
			strings.HasPrefix(name, "wrap-") ||
			strings.HasPrefix(name, "snapshot-") {
			continue
		}
		fullPath := filepath.Join(stateDir, name)
		var ui core.SessionUIState
		if err := core.ReadJSONSafe(fullPath, &ui); err != nil {
			continue
		}
		if ui.ActivePreset != core.PresetZen {
			continue
		}
		ui.ActivePreset = ""
		ui.UpdatedAt = now
		_ = core.WriteJSONAtomic(fullPath, ui)

		convID := strings.TrimSpace(ui.ConversationID)
		if convID == "" {
			convID = strings.TrimSuffix(name, ".json")
		}
		if convID == "" {
			continue
		}
		snapPath := core.SnapshotCachePath(convID)
		var snap core.HudSnapshot
		if err := core.ReadJSONSafe(snapPath, &snap); err == nil && snap.UI.ActivePreset == core.PresetZen {
			snap.UI.ActivePreset = ""
			snap.UI.UpdatedAt = now
			if snap.Config.Preset == core.PresetZen {
				snap.Config = core.ApplyPreset(snap.Config, core.PresetStandard)
			}
			_ = core.WriteJSONCompactAtomic(snapPath, snap)
		}
	}
}

func renderZshShellHookBlock(binPath string) string {
	quoted := "'" + strings.ReplaceAll(strings.TrimSpace(binPath), "'", `'\''`) + "'"
	return strings.Join([]string{
		shellHookStartMarker,
		"unalias agy 2>/dev/null || true",
		"agy() {",
		`  if [[ -n "${AGY_HUD_NO_WRAP:-}" || -n "${AGY_HUD_PTY_ACTIVE:-}" || -n "${AGY_HUD_DOCK_ACTIVE:-}" || ! -t 0 || ! -t 1 ]]; then`,
		`    command agy "$@"`,
		`    return $?`,
		"  fi",
		"  local arg",
		`  for arg in "$@"; do`,
		`    case "$arg" in`,
		"      -p|--print|--print=*|-p=*|-h|--help|-v|--version)",
		`        command agy "$@"`,
		`        return $?`,
		"        ;;",
		"    esac",
		"  done",
		`  case "${1:-}" in`,
		"    plugin|plugins|conversations|usage|acp|auth|login|logout|doctor|version|help)",
		`      command agy "$@"`,
		`      return $?`,
		"      ;;",
		"  esac",
		"  if [[ -x " + quoted + " ]]; then",
		"    " + quoted + ` wrap "$@"`,
		"  else",
		`    command agy "$@"`,
		"  fi",
		"}",
		shellHookEndMarker,
	}, "\n")
}

func upsertZshShellHook(zshrcPath, binPath string) (bool, error) {
	var existing string
	perm := os.FileMode(0o644)
	if info, err := os.Stat(zshrcPath); err == nil {
		if info.IsDir() {
			return false, fmt.Errorf("%s is a directory", zshrcPath)
		}
		perm = info.Mode().Perm()
		raw, rerr := os.ReadFile(zshrcPath)
		if rerr != nil {
			return false, rerr
		}
		existing = string(raw)
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	block := renderZshShellHookBlock(binPath)
	updated := replaceOrAppendShellBlock(existing, block)
	if updated == existing {
		return false, nil
	}
	if err := core.WriteBytesAtomic(zshrcPath, []byte(updated), perm); err != nil {
		return false, err
	}
	return true, nil
}

func removeZshShellHook(zshrcPath string) (bool, error) {
	info, err := os.Stat(zshrcPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if info.IsDir() {
		return false, nil
	}
	raw, err := os.ReadFile(zshrcPath)
	if err != nil {
		return false, err
	}
	existing := string(raw)
	cleaned, changed := stripShellBlock(existing)
	if !changed {
		return false, nil
	}
	if err := core.WriteBytesAtomic(zshrcPath, []byte(cleaned), info.Mode().Perm()); err != nil {
		return false, err
	}
	return true, nil
}

func replaceOrAppendShellBlock(content, block string) string {
	startIdx := strings.Index(content, shellHookStartMarker)
	if startIdx >= 0 {
		endSearch := content[startIdx+len(shellHookStartMarker):]
		if relEnd := strings.Index(endSearch, shellHookEndMarker); relEnd >= 0 {
			endIdx := startIdx + len(shellHookStartMarker) + relEnd + len(shellHookEndMarker)
			return content[:startIdx] + block + content[endIdx:]
		}
	}
	if content == "" {
		return block + "\n"
	}
	sep := "\n"
	if !strings.HasSuffix(content, "\n") {
		sep = "\n\n"
	} else if !strings.HasSuffix(content, "\n\n") {
		sep = "\n"
	} else {
		sep = ""
	}
	return content + sep + block + "\n"
}

func stripShellBlock(content string) (string, bool) {
	startIdx := strings.Index(content, shellHookStartMarker)
	if startIdx < 0 {
		return content, false
	}
	endSearch := content[startIdx+len(shellHookStartMarker):]
	relEnd := strings.Index(endSearch, shellHookEndMarker)
	if relEnd < 0 {
		return content, false
	}
	endIdx := startIdx + len(shellHookStartMarker) + relEnd + len(shellHookEndMarker)
	// Consume trailing newline right after end marker.
	if endIdx < len(content) && content[endIdx] == '\n' {
		endIdx++
	}
	before := content[:startIdx]
	after := content[endIdx:]
	// Collapse redundant separator blank line left behind when block was appended.
	if strings.HasSuffix(before, "\n\n") && (after == "" || strings.HasPrefix(after, "\n")) {
		before = strings.TrimSuffix(before, "\n")
	}
	return before + after, true
}

// readJSONMapPreserveNumbers reads a JSON object file bounded to core.MaxJSONFileBytes,
// stripping optional UTF-8 BOM and using json.Decoder.UseNumber() so all unknown
// integer and float fields round-trip without float64 precision loss.
// Returns (nil, false, nil) when the file does not exist or is empty.
func readJSONMapPreserveNumbers(path string) (map[string]any, bool, error) {
	if strings.TrimSpace(path) == "" {
		return nil, false, nil
	}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, core.MaxJSONFileBytes+1))
	if err != nil {
		return nil, false, err
	}
	if len(raw) > core.MaxJSONFileBytes {
		return nil, true, errors.New("JSON file exceeds 16 MiB safety limit")
	}

	trimmed := bytes.TrimSpace(raw)
	trimmed = bytes.TrimPrefix(trimmed, []byte{0xEF, 0xBB, 0xBF})
	trimmed = bytes.TrimSpace(trimmed)
	if len(trimmed) == 0 {
		return map[string]any{}, false, nil
	}
	if trimmed[0] != '{' {
		return nil, true, errors.New("JSON root must be an object")
	}

	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()

	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, true, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, true, errors.New("unexpected trailing data after JSON object")
		}
		return nil, true, err
	}
	if m == nil {
		return nil, true, errors.New("JSON root must be a non-null object")
	}
	return m, true, nil
}

func readJSONStructPreserveNumbers(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, core.MaxJSONFileBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > core.MaxJSONFileBytes {
		return errors.New("JSON file exceeds 16 MiB safety limit")
	}
	trimmed := bytes.TrimSpace(raw)
	trimmed = bytes.TrimPrefix(trimmed, []byte{0xEF, 0xBB, 0xBF})
	trimmed = bytes.TrimSpace(trimmed)
	if len(trimmed) == 0 {
		return io.EOF
	}
	if trimmed[0] != '{' {
		return errors.New("JSON root must be an object")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("unexpected trailing data after JSON object")
		}
		return err
	}
	return nil
}
