package installer

import (
	"bytes"; "context"; "encoding/json"; "errors"; "fmt"; "io"; "os"; "os/exec"; "path/filepath"; "runtime"; "strconv"; "strings"; "sync/atomic"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/updater"
)

type autoInstallMemo struct { key string; stampMtime, settingsMtime int64 }
type CheckStatus string
type shellHookSpec struct { shell, path, block string; removeIfEmpty bool }

var (
	autoInstallCache   atomic.Pointer[autoInstallMemo]
	symlinkFn          = os.Symlink
	ps5PolicyAllowedFn = windowsPS5ScriptAllowed
	winDocsDirsFn      = windowsDocumentsDirs
)
func init() { updater.PostUpdateSync = syncAfterUpdate }

const (
	defaultSettingsSchema, shellHookStartMarker, shellHookEndMarker, cmdShimMarker, freedesktopReservedChars, winCmdNeedQuoteChars = "https://antigravity.google/schemas/v1/settings.json", "# >>> antigravity-hud >>>", "# <<< antigravity-hud <<<", "rem antigravity-hud PATH shim", " \t\n\"'\\><~|&;$*?=#()`", " \t\"&|<>()^%!;=,"
	CheckOK, CheckWarn, CheckFail, CheckInfo CheckStatus                                                     = "ok", "warn", "fail", "info"
	zshHookBlock  = shellHookStartMarker + "\nif (( $+functions[agy] )) && [[ \"${functions[agy]}\" != *\"_hud_bin\"* ]]; then\n  typeset -g _AGY_HUD_ORIG_FN=\"${functions[agy]}\"\nfi\nunalias agy 2>/dev/null || true\nagy() {\n  local _run_orig='command agy \"$@\"'\n  [[ -n \"${_AGY_HUD_ORIG_FN:-}\" ]] && _run_orig=\"${_AGY_HUD_ORIG_FN}\"\n  if [[ -n \"${AGY_HUD_NO_WRAP:-}\" || -n \"${AGY_HUD_PTY_ACTIVE:-}\" || -n \"${AGY_HUD_DOCK_ACTIVE:-}\" || ! -t 0 || ! -t 1 ]]; then\n    eval \"$_run_orig\"\n    return $?\n  fi\n  local arg\n  for arg in \"$@\"; do\n    case \"$arg\" in\n      -p|--print|--print=*|-p=*|-h|--help|-v|--version)\n        eval \"$_run_orig\"\n        return $?\n        ;;\n    esac\n  done\n  case \"${1:-}\" in\n    plugin|plugins|conversations|usage|acp|auth|login|logout|doctor|version|help|agent|agents|changelog|install|mcp|mic-serve|models|remote-control|update)\n      eval \"$_run_orig\"\n      return $?\n      ;;\n  esac\n  local _hud_cfg=\"${AGY_GEMINI_CONFIG_DIR:-$HOME/.gemini/config}\"\n  local _hud_app=\"${ANTIGRAVITY_APP_DATA_DIR:-$HOME/.gemini/antigravity-cli}\"\n  local _hud_data=\"${AGY_HUD_DATA_DIR:-${PLUGIN_DATA:-}}\"\n  if [[ -z \"$_hud_data\" ]]; then\n    if [[ ( -z \"${AGY_GEMINI_CONFIG_DIR:-}\" || -n \"${ANTIGRAVITY_APP_DATA_DIR:-}\" ) && -d \"$_hud_app/plugin_data/antigravity-hud\" ]]; then\n      _hud_data=\"$_hud_app/plugin_data/antigravity-hud\"\n    else\n      _hud_data=\"$_hud_cfg/plugin_data/antigravity-hud\"\n    fi\n  fi\n  local _hud_bin=\"$_hud_cfg/plugins/antigravity-hud/bin/antigravity-hud\"\n  if [[ ! -e \"$_hud_data/state/uninstalled.marker\" && -x \"$_hud_bin\" ]]; then\n    if [[ -n \"${_AGY_HUD_ORIG_FN:-}\" && \"${_AGY_HUD_ORIG_FN}\" == *\"command agy\"* ]]; then\n      _agy_hud_exec() { \"$_hud_bin\" wrap \"$@\"; }\n      eval \"${_AGY_HUD_ORIG_FN//command agy/_agy_hud_exec}\"\n    else\n      \"$_hud_bin\" wrap \"$@\"\n    fi\n  else\n    eval \"$_run_orig\"\n  fi\n}\n" + shellHookEndMarker
	bashHookBlock = shellHookStartMarker + "\nunalias agy 2>/dev/null || true\nagy() {\n  if [ -n \"${AGY_HUD_NO_WRAP:-}\" ] || [ -n \"${AGY_HUD_PTY_ACTIVE:-}\" ] || [ -n \"${AGY_HUD_DOCK_ACTIVE:-}\" ] || [ ! -t 0 ] || [ ! -t 1 ]; then\n    command agy \"$@\"\n    return $?\n  fi\n  local arg\n  for arg in \"$@\"; do\n    case \"$arg\" in\n      -p|--print|--print=*|-p=*|-h|--help|-v|--version)\n        command agy \"$@\"\n        return $?\n        ;;\n    esac\n  done\n  case \"${1:-}\" in\n    plugin|plugins|conversations|usage|acp|auth|login|logout|doctor|version|help|agent|agents|changelog|install|mcp|mic-serve|models|remote-control|update)\n      command agy \"$@\"\n      return $?\n      ;;\n  esac\n  local _hud_cfg=\"${AGY_GEMINI_CONFIG_DIR:-$HOME/.gemini/config}\"\n  local _hud_app=\"${ANTIGRAVITY_APP_DATA_DIR:-$HOME/.gemini/antigravity-cli}\"\n  local _hud_data=\"${AGY_HUD_DATA_DIR:-${PLUGIN_DATA:-}}\"\n  if [ -z \"$_hud_data\" ]; then\n    if { [ -z \"${AGY_GEMINI_CONFIG_DIR:-}\" ] || [ -n \"${ANTIGRAVITY_APP_DATA_DIR:-}\" ]; } && [ -d \"$_hud_app/plugin_data/antigravity-hud\" ]; then\n      _hud_data=\"$_hud_app/plugin_data/antigravity-hud\"\n    else\n      _hud_data=\"$_hud_cfg/plugin_data/antigravity-hud\"\n    fi\n  fi\n  local _hud_bin=\"$_hud_cfg/plugins/antigravity-hud/bin/antigravity-hud\"\n  if [ -f \"$_hud_cfg/plugins/antigravity-hud/plugin.json\" ] && [ -x \"$_hud_data/bin/antigravity-hud.exe\" ]; then\n    _hud_bin=\"$_hud_data/bin/antigravity-hud.exe\"\n  fi\n  if [ ! -e \"$_hud_data/state/uninstalled.marker\" ] && [ -x \"$_hud_bin\" ]; then\n    \"$_hud_bin\" wrap \"$@\"\n  else\n    command agy \"$@\"\n  fi\n}\n" + shellHookEndMarker
	fishHookBlock = shellHookStartMarker + "\nfunction agy --wraps=agy --description \"Antigravity CLI with HUD PTY wrapper\"\n  if test -n \"$AGY_HUD_NO_WRAP\"; or test -n \"$AGY_HUD_PTY_ACTIVE\"; or test -n \"$AGY_HUD_DOCK_ACTIVE\"; or not isatty stdin; or not isatty stdout\n    command agy $argv\n    return $status\n  end\n  for arg in $argv\n    switch $arg\n      case -- -p --print '--print=*' '-p=*' -h --help -v --version\n        command agy $argv\n        return $status\n    end\n  end\n  if test (count $argv) -gt 0\n    switch $argv[1]\n      case plugin plugins conversations usage acp auth login logout doctor version help agent agents changelog install mcp mic-serve models remote-control update\n        command agy $argv\n        return $status\n    end\n  end\n  set -l _hud_cfg \"$HOME/.gemini/config\"\n  if test -n \"$AGY_GEMINI_CONFIG_DIR\"\n    set _hud_cfg \"$AGY_GEMINI_CONFIG_DIR\"\n  end\n  set -l _hud_app \"$HOME/.gemini/antigravity-cli\"\n  if test -n \"$ANTIGRAVITY_APP_DATA_DIR\"\n    set _hud_app \"$ANTIGRAVITY_APP_DATA_DIR\"\n  end\n  set -l _hud_data \"$_hud_cfg/plugin_data/antigravity-hud\"\n  if test -n \"$AGY_HUD_DATA_DIR\"\n    set _hud_data \"$AGY_HUD_DATA_DIR\"\n  else if test -n \"$PLUGIN_DATA\"\n    set _hud_data \"$PLUGIN_DATA\"\n  else if test -d \"$_hud_app/plugin_data/antigravity-hud\"; and begin; test -z \"$AGY_GEMINI_CONFIG_DIR\"; or test -n \"$ANTIGRAVITY_APP_DATA_DIR\"; end\n    set _hud_data \"$_hud_app/plugin_data/antigravity-hud\"\n  end\n  set -l _hud_bin \"$_hud_cfg/plugins/antigravity-hud/bin/antigravity-hud\"\n  if not test -e \"$_hud_data/state/uninstalled.marker\"; and test -x \"$_hud_bin\"\n    \"$_hud_bin\" wrap $argv\n  else\n    command agy $argv\n  end\nend\n" + shellHookEndMarker
	psHookBlock   = shellHookStartMarker + "\nfunction agy {\n  $orig = Get-Command agy -CommandType Application,ExternalScript -ErrorAction SilentlyContinue | Select-Object -First 1\n  if ($env:AGY_HUD_NO_WRAP -or $env:AGY_HUD_PTY_ACTIVE -or $env:AGY_HUD_DOCK_ACTIVE -or [Console]::IsInputRedirected -or [Console]::IsOutputRedirected) {\n    if ($orig) { & $orig.Source @args }; return\n  }\n  foreach ($arg in $args) {\n    if ($arg -in @('-p','--print','-h','--help','-v','--version') -or $arg -like '--print=*' -or $arg -like '-p=*') {\n      if ($orig) { & $orig.Source @args }; return\n    }\n  }\n  if ($args.Count -gt 0 -and $args[0] -in @('plugin','plugins','conversations','usage','acp','auth','login','logout','doctor','version','help','agent','agents','changelog','install','mcp','mic-serve','models','remote-control','update')) {\n    if ($orig) { & $orig.Source @args }; return\n  }\n  $cfg = if ($env:AGY_GEMINI_CONFIG_DIR) { $env:AGY_GEMINI_CONFIG_DIR } else { Join-Path $HOME '.gemini\\config' }\n  $appData = if ($env:ANTIGRAVITY_APP_DATA_DIR) { $env:ANTIGRAVITY_APP_DATA_DIR } else { Join-Path $HOME '.gemini\\antigravity-cli' }\n  $appPlug = Join-Path $appData 'plugin_data\\antigravity-hud'\n  $data = if ($env:AGY_HUD_DATA_DIR) { $env:AGY_HUD_DATA_DIR } elseif ($env:PLUGIN_DATA) { $env:PLUGIN_DATA } elseif ((-not $env:AGY_GEMINI_CONFIG_DIR -or $env:ANTIGRAVITY_APP_DATA_DIR) -and (Test-Path -LiteralPath $appPlug -PathType Container)) { $appPlug } else { Join-Path $cfg 'plugin_data\\antigravity-hud' }\n  $plugJson = Join-Path $cfg 'plugins\\antigravity-hud\\plugin.json'\n  $hudBin = Join-Path $data 'bin\\antigravity-hud.exe'\n  if (-not (Test-Path -LiteralPath $hudBin)) { $hudBin = Join-Path $cfg 'plugins\\antigravity-hud\\bin\\antigravity-hud.cmd' }\n  $marker = Join-Path $data 'state\\uninstalled.marker'\n  if (-not (Test-Path -LiteralPath $marker) -and (Test-Path -LiteralPath $plugJson) -and (Test-Path -LiteralPath $hudBin)) {\n    & $hudBin wrap @args\n  } elseif ($orig) {\n    & $orig.Source @args\n  }\n}\n" + shellHookEndMarker
)

type InstallOptions struct { BinPath string `json:"bin_path,omitempty"`; Padding int `json:"padding,omitempty"`; StackWithDefault bool `json:"stack_with_default,omitempty"`; Preset core.Preset `json:"preset,omitempty"`; Theme string `json:"theme,omitempty"`; SetupLinks bool `json:"setup_links,omitempty"`; ShellHook *bool `json:"shell_hook,omitempty"` }
type InstallReport struct {
	SettingsPath string `json:"settings_path"`; ConfigPath string `json:"config_path"`; ConfigCreated bool `json:"config_created"`; BinaryPath string `json:"binary_path"`; Command string `json:"command"`
	PreviousCommand string `json:"previous_command,omitempty"`; BackedUpPrevious bool `json:"backed_up_previous"`; BackupPath string `json:"backup_path,omitempty"`; AlreadyInstalled bool `json:"already_installed"`
	PreservedKeysCount int `json:"preserved_keys_count"`; ShellHookPath string `json:"shell_hook_path,omitempty"`; ShellHookUpdated bool `json:"shell_hook_updated"`; ShellHookRemoved bool `json:"shell_hook_removed,omitempty"`; BinLinkPath string `json:"bin_link_path,omitempty"`; BinLinkUpdated bool `json:"bin_link_updated,omitempty"`; LinksReport *LinksSetupReport `json:"links_report,omitempty"`
}
type UninstallReport struct {
	SettingsPath string `json:"settings_path"`; WasInstalled bool `json:"was_installed"`; RemovedCommand string `json:"removed_command,omitempty"`; RestoredPrevious bool `json:"restored_previous"`
	RestoredCommand string `json:"restored_command,omitempty"`; PreservedKeysCount int `json:"preserved_keys_count"`; DataDir string `json:"data_dir"`; ShellHookPath string `json:"shell_hook_path,omitempty"`; ShellHookRemoved bool `json:"shell_hook_removed"`; BinLinkPath string `json:"bin_link_path,omitempty"`; BinLinkRemoved bool `json:"bin_link_removed,omitempty"`
}
type PreviousStatusLineBackup struct { SavedAt time.Time `json:"saved_at"`; Command string `json:"command"`; StatusLine map[string]any `json:"status_line"` }
type DoctorCheck struct { ID string `json:"id"`; Name string `json:"name"`; Status CheckStatus `json:"status"`; Summary string `json:"summary"`; Detail string `json:"detail,omitempty"`; Remediation string `json:"remediation,omitempty"` }
type DoctorReport struct {
	Healthy bool `json:"healthy"`; Version string `json:"version"`; OS string `json:"os"`; Arch string `json:"arch"`; AgyPath string `json:"agy_path,omitempty"`; AgyVersion string `json:"agy_version,omitempty"`
	SettingsPath string `json:"settings_path"`; StatusLineWired bool `json:"status_line_wired"`; StatusLineEnabled bool `json:"status_line_enabled"`; StatusLineCmd string `json:"status_line_command,omitempty"`
	PluginDir string `json:"plugin_dir"`; PluginInstalled bool `json:"plugin_installed"`; PluginBinaryMode string `json:"plugin_binary_mode,omitempty"`; DataDir string `json:"data_dir"`; DataDirWritable bool `json:"data_dir_writable"`
	ConfigPath string `json:"config_path"`; ColorTier string `json:"color_tier"`; OSC8Supported bool `json:"osc8_supported"`; Multiplexer string `json:"multiplexer"`; AvailableMuxes []string `json:"available_multiplexers,omitempty"`
	DockSupported bool `json:"dock_supported"`; GitAvailable bool `json:"git_available"`; GitVersion string `json:"git_version,omitempty"`; LatestVersion string `json:"latest_version,omitempty"`; UpdateAvailable bool `json:"update_available,omitempty"`; UpdateCheckedAt string `json:"update_checked_at,omitempty"`; Checks []DoctorCheck `json:"checks"`
}
type LinksSetupOptions struct { BinPath string `json:"bin_path,omitempty"`; OutputDir string `json:"output_dir,omitempty"`; TargetOS string `json:"target_os,omitempty"`; RegisterWithOS bool `json:"register_with_os,omitempty"` }
type LinksSetupReport struct {
	BinaryPath string `json:"binary_path"`; IntegrationsDir string `json:"integrations_dir"`; WezTermLuaPath string `json:"wezterm_lua_path"`; TmuxConfPath string `json:"tmux_conf_path"`; TmuxToggleScriptPath string `json:"tmux_toggle_script_path"`
	MacOSHandlerSrcPath string `json:"macos_handler_src_path,omitempty"`; MacOSAppBundleDir string `json:"macos_app_bundle_dir,omitempty"`; MacOSRegisterPath string `json:"macos_register_script_path,omitempty"`
	LinuxDesktopPath string `json:"linux_desktop_path,omitempty"`; LinuxRegisterPath string `json:"linux_register_script_path,omitempty"`; OSRegistered bool `json:"os_registered"`; OSRegisterError string `json:"os_register_error,omitempty"`; GeneratedFiles []string `json:"generated_files"`; Instructions []string `json:"instructions"`
}

func PreviousStatusLineBackupPath() string { return filepath.Join(core.SessionStateDir(), "previous-statusline.json") }
func UninstalledMarkerPath() string        { return filepath.Join(core.SessionStateDir(), "uninstalled.marker") }
func AutoInstallStampPath() string         { return filepath.Join(core.SessionStateDir(), "auto-install.stamp") }
func FreshWiredMarkerPath() string         { return filepath.Join(core.SessionStateDir(), "fresh-wired.marker") }
func NotifyActiveSessions() int            { return updater.NotifyActiveSessions() }
func IsUninstalled() bool                  { mi, err := os.Stat(UninstalledMarkerPath()); if err != nil { return false }; pi, pe := os.Stat(filepath.Join(core.PluginInstallDir(), "plugin.json")); return pe != nil || !pi.ModTime().After(mi.ModTime()) }
func IsOSLinkHandlerInstalled() bool       { d := filepath.Join(core.DataDir(), "integrations"); if runtime.GOOS == "darwin" { return isExecutableFile(filepath.Join(d, "AntigravityHUDHandler.app", "Contents", "MacOS", "agy-hud-handler")) }; if runtime.GOOS == "linux" { return isRegularFile(filepath.Join(d, "antigravity-hud-handler.desktop")) }; return false }
func installedBinaryPathForOS(goos string) string {
	if goos == "windows" { return filepath.Join(core.DataDir(), "bin", core.PluginName+".exe") }
	return filepath.Join(core.PluginInstallDir(), "bin", core.PluginName)
}
func installedBinaryPath() string { return installedBinaryPathForOS(runtime.GOOS) }
func ShouldAutoInstall() bool {
	if v := strings.TrimSpace(os.Getenv("AGY_HUD_AUTO_INSTALL")); v == "0" || strings.EqualFold(v, "false") { return false } else if v == "1" || strings.EqualFold(v, "true") { return true }
	if strings.TrimSpace(os.Getenv("PLUGIN_ROOT")) != "" { return true }
	exe, err := os.Executable(); if err != nil || strings.TrimSpace(exe) == "" { return false }
	if pathWithinDir(exe, core.PluginInstallDir()) { return true }
	return pathWithinDir(exe, filepath.Join(core.DataDir(), "bin")) && isRegularFile(filepath.Join(core.PluginInstallDir(), "plugin.json"))
}
func IsPluginSwapInProgress() bool {
	es, err := os.ReadDir(filepath.Dir(core.PluginInstallDir())); if err != nil { return false }
	for _, e := range es {
		n := strings.ToLower(e.Name())
		if strings.HasPrefix(n, ".install-") || strings.HasPrefix(n, "."+core.PluginName+".stage-") || strings.HasPrefix(n, "."+core.PluginName+".bak-") { return true }
	}
	return false
}
func CleanupIfPluginRemoved() bool { return cleanupIfPluginRemovedWithExe("", os.Getenv("PLUGIN_ROOT")) }
func cleanupIfPluginRemovedWithExe(exeOverride, pluginRootEnv string) bool {
	if v := strings.TrimSpace(os.Getenv("AGY_HUD_AUTO_INSTALL")); v == "0" || strings.EqualFold(v, "false") { return false }
	if strings.TrimSpace(pluginRootEnv) != "" || isRegularFile(filepath.Join(core.PluginInstallDir(), "plugin.json")) { return false }
	exe := strings.TrimSpace(exeOverride); if exe == "" { var err error; if exe, err = os.Executable(); err != nil || strings.TrimSpace(exe) == "" { return false } }
	if !pathWithinDir(exe, filepath.Join(core.DataDir(), "bin")) || IsPluginSwapInProgress() { return false }
	if isRegularFile(AutoInstallStampPath()) { _, _ = CleanUninstall(CleanUninstallOptions{RestorePrevious: true, DeleteLogs: false, SkipAgyPluginCLI: true, ExecutablePath: exe}) }
	return true
}
func resolveExistingPath(p string) string  { c := filepath.Clean(p); if r, e := filepath.EvalSymlinks(c); e == nil && r != "" { return filepath.Clean(r) }; for cur, tail := c, ""; ; { par := filepath.Dir(cur); if par == cur { return c }; if tail == "" { tail = filepath.Base(cur) } else { tail = filepath.Join(filepath.Base(cur), tail) }; if r, e := filepath.EvalSymlinks(par); e == nil && r != "" { return filepath.Join(filepath.Clean(r), tail) }; cur = par } }
func pathWithinDir(target, dir string) bool { if strings.TrimSpace(target) == "" || strings.TrimSpace(dir) == "" { return false }; rel, err := filepath.Rel(resolveExistingPath(dir), resolveExistingPath(target)); return err == nil && (rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)))) }
func isDirWritable(d string) bool           { f, e := os.CreateTemp(d, ".agy-w-*"); if e != nil { return false }; n := f.Name(); _ = f.Close(); _ = os.Remove(n); return true }
func isHudSymlinkTarget(t string) bool      { return strings.Contains(strings.ToLower(t), core.PluginName) }
func cmdShimPath(dir string) string         { return filepath.Join(dir, core.PluginName+".cmd") }
func formatCmdShim(tgt string) string {
	esc := strings.ReplaceAll(tgt, "%", "%%")
	if len(tgt) >= 4 && strings.EqualFold(tgt[len(tgt)-4:], ".exe") {
		cmdFB := tgt[:len(tgt)-4] + ".cmd"
		norm := strings.ToLower(strings.ReplaceAll(tgt, `\`, "/"))
		if !isRegularFile(cmdFB) && strings.Contains(norm, "/plugin_data/"+core.PluginName+"/bin/") { cmdFB = filepath.Join(core.PluginInstallDir(), "bin", core.PluginName+".cmd") }
		escCmd := strings.ReplaceAll(cmdFB, "%", "%%")
		return "@echo off\r\n" + cmdShimMarker + "\r\nif exist \"" + esc + "\" goto :run_exe\r\ncall \"" + escCmd + "\" %* & exit /b\r\n:run_exe\r\n\"" + esc + "\" %* & exit /b\r\n"
	}
	return "@echo off\r\n" + cmdShimMarker + "\r\n\"" + esc + "\" %* & exit /b\r\n"
}
func isHudCmdShim(p string) bool            { i, e := os.Lstat(p); if e != nil || !i.Mode().IsRegular() || i.Size() > 4096 { return false }; raw, re := os.ReadFile(p); return re == nil && bytes.Contains(raw, []byte(cmdShimMarker)) }
func samePath(a, b string, isWin bool) bool { if isWin { return strings.EqualFold(a, b) }; return a == b }
func pathMapKey(p string, isWin bool) string { if isWin { return strings.ToLower(p) }; return p }
func collectWindowsDocumentsDirs(home, osDocs string, remove bool) []string {
	var out []string; seen := map[string]struct{}{}
	add := func(d string) { d = strings.TrimSpace(d); if d == "" { return }; d = filepath.Clean(d); k := strings.ToLower(d); if _, ok := seen[k]; ok { return }; seen[k] = struct{}{}; out = append(out, d) }
	if strings.TrimSpace(osDocs) != "" { add(osDocs) }
	for _, envKey := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} { if od := strings.TrimSpace(os.Getenv(envKey)); od != "" { if d := filepath.Join(filepath.Clean(od), "Documents"); remove || isDirPath(d) { add(d) } } }
	if def := filepath.Join(filepath.Clean(home), "Documents"); remove || len(out) == 0 || isDirPath(def) { add(def) }
	return out
}
func ManagePathSymlink(binPath string, remove bool) (string, bool, error) { return managePathLink(binPath, remove, runtime.GOOS) }
func managePathLink(binPath string, remove bool, goos string) (string, bool, error) {
	isWin, ov := goos == "windows", strings.TrimSpace(os.Getenv("AGY_HUD_BIN_LINK_DIR")); binName := core.PluginName; if isWin { binName += ".exe" }
	home, lb := core.HomeDir(), filepath.Join(core.HomeDir(), ".local", "bin"); homeR, lbR := resolveExistingPath(home), resolveExistingPath(lb); var pDirs []string; seen := map[string]struct{}{}
	addDir := func(d string) { d = filepath.Clean(core.ExpandHome(d)); if d == "" || !filepath.IsAbs(d) { return }; r := pathMapKey(resolveExistingPath(d), isWin); if _, ok := seen[r]; !ok { seen[r] = struct{}{}; pDirs = append(pDirs, d) } }
	if ov != "" { d := filepath.Clean(core.ExpandHome(ov)); if !filepath.IsAbs(d) { if abs, e := filepath.Abs(d); e == nil { d = abs } }; addDir(d) } else { for _, p := range filepath.SplitList(os.Getenv("PATH")) { if d := filepath.Clean(core.ExpandHome(p)); d != "" && filepath.IsAbs(d) && pathWithinDir(d, home) && !samePath(resolveExistingPath(d), homeR, isWin) { addDir(d) } } }
	if remove {
		cands := pDirs; if ov == "" { if _, ok := seen[pathMapKey(lbR, isWin)]; !ok { cands = append([]string{lb}, cands...) } }; remP, chg := "", false
		for _, d := range cands {
			if lp := filepath.Join(d, binName); func() bool { i, e := os.Lstat(lp); if e != nil || i.Mode()&os.ModeSymlink == 0 { return false }; t, re := os.Readlink(lp); return re == nil && isHudSymlinkTarget(t) && os.Remove(lp) == nil }() { remP, chg = lp, true }
			if sp := cmdShimPath(d); isHudCmdShim(sp) && os.Remove(sp) == nil { remP, chg = sp, true }
		}; return remP, chg, nil
	}
	tgt := filepath.Clean(core.ExpandHome(strings.TrimSpace(binPath))); if tgt == "" || tgt == "." { return "", false, nil }
	canUse := func(d string, mk bool) bool { if mk { _ = os.MkdirAll(d, 0o755) }; return isDirWritable(d) }
	hasAgy := func(d string) bool { return isRegularFile(filepath.Join(d, "agy")) || (isWin && (isRegularFile(filepath.Join(d, "agy.exe")) || isRegularFile(filepath.Join(d, "agy.cmd")))) }
	dir := ""; if ov != "" && len(pDirs) > 0 { dir = pDirs[0] } else if _, inP := seen[pathMapKey(lbR, isWin)]; (inP || hasAgy(lb)) && canUse(lb, true) { dir = lb } else { for _, d := range pDirs { if hasAgy(d) && canUse(d, false) { dir = d; break } }; if dir == "" { for _, d := range pDirs { if canUse(d, false) { dir = d; break } } }; if dir == "" && canUse(lb, true) { dir = lb } }
	if dir == "" { return "", false, nil }; if err := os.MkdirAll(dir, 0o755); err != nil { return "", false, err }; lp := filepath.Join(dir, binName); if samePath(resolveExistingPath(lp), resolveExistingPath(tgt), isWin) { return lp, false, nil }
	if info, err := os.Lstat(lp); err == nil { if info.Mode()&os.ModeSymlink == 0 { return "", false, nil }; if cur, re := os.Readlink(lp); re == nil && samePath(filepath.Clean(cur), tgt, isWin) { return lp, false, nil } else if re != nil || !isHudSymlinkTarget(cur) { return "", false, nil } }
	tmp := filepath.Join(dir, fmt.Sprintf(".%s.lnk.%d.%d", core.PluginName, os.Getpid(), time.Now().UnixNano()))
	if err := symlinkFn(tgt, tmp); err != nil {
		if !isWin { return "", false, err }
		sp, want := cmdShimPath(dir), formatCmdShim(tgt); if _, se := os.Lstat(sp); se == nil && !isHudCmdShim(sp) { return "", false, nil }
		if cur, re := os.ReadFile(sp); re == nil && string(cur) == want { return sp, false, nil }
		if we := core.WriteBytesAtomic(sp, []byte(want), 0o755); we != nil { return "", false, we }; return sp, true, nil
	}
	if err := os.Rename(tmp, lp); err != nil { _ = os.Remove(tmp); return "", false, err }; if isWin && isHudCmdShim(cmdShimPath(dir)) { _ = os.Remove(cmdShimPath(dir)) }; return lp, true, nil
}
func removeLegacyOSLinkHandlers() { d := filepath.Join(core.DataDir(), "integrations"); _ = os.RemoveAll(filepath.Join(d, "AntigravityHUDHandler.app")); _ = os.Remove(filepath.Join(d, "antigravity-hud-handler.desktop")) }
func autoInstallKey() string { return core.Version + "\x00" + core.PluginInstallDir() + "\x00" + core.SettingsJSONPath() + "\x00" + core.SessionStateDir() + "\x00" + core.HomeDir() + "\x00" + os.Getenv("ZDOTDIR") + "\x00" + os.Getenv("SHELL") + "\x00" + os.Getenv("XDG_CONFIG_HOME") + "\x00" + os.Getenv("AGY_HUD_BIN_LINK_DIR") + "\x00" + os.Getenv("AGY_HUD_SKIP_SHELL_RC") + "\x00" + os.Getenv("PATH") }
func writeAutoInstallStamp(binPath, linkPath string) { sp, stampP := core.SettingsJSONPath(), AutoInstallStampPath(); var stM int64; if si, e := os.Stat(sp); e == nil { stM = si.ModTime().UnixNano() }; raw := "v6\n" + core.Version + "\n" + binPath + "\n" + strconv.FormatInt(stM, 10) + "\n" + linkPath + "\n" + os.Getenv("AGY_HUD_SKIP_SHELL_RC") + "\n" + os.Getenv("AGY_HUD_BIN_LINK_DIR") + "\n"; if core.WriteBytesAtomic(stampP, []byte(raw), 0o600) == nil { if mi, e := os.Stat(stampP); e == nil { autoInstallCache.Store(&autoInstallMemo{key: autoInstallKey(), stampMtime: mi.ModTime().UnixNano(), settingsMtime: stM}) } } }
func EnsureInstalled() (bool, error) {
	if v := strings.TrimSpace(os.Getenv("AGY_HUD_AUTO_INSTALL")); v == "0" || strings.EqualFold(v, "false") { return false, nil }
	sp, stampP, key := core.SettingsJSONPath(), AutoInstallStampPath(), autoInstallKey(); var stM int64; if si, e := os.Stat(sp); e == nil { stM = si.ModTime().UnixNano() }
	if c := autoInstallCache.Load(); c != nil && c.key == key && stM != 0 && c.settingsMtime == stM { if mi, e := os.Stat(stampP); e == nil && mi.ModTime().UnixNano() == c.stampMtime { return false, nil } }
	plugDir, markerP := core.PluginInstallDir(), UninstalledMarkerPath(); plugJSON := filepath.Join(plugDir, "plugin.json"); if mi, err := os.Stat(markerP); err == nil { if pi, pe := os.Stat(plugJSON); pe == nil && pi.ModTime().After(mi.ModTime()) { _ = os.Remove(markerP) } else { return false, nil } }
	pb := installedBinaryPath(); binPath := ResolveBinaryPath(""); if isRegularFile(pb) || isRegularFile(plugJSON) || strings.TrimSpace(os.Getenv("PLUGIN_ROOT")) != "" { binPath = pb }
	if runtime.GOOS == "windows" && samePath(binPath, pb, true) {
		if !isRegularFile(pb) { if exe, e := os.Executable(); e == nil && isRegularFile(exe) && !strings.HasSuffix(strings.ToLower(exe), ".test.exe") && !strings.Contains(filepath.ToSlash(exe), "/go-build") { _ = updater.AtomicReplaceFile(exe, pb, 0o755) } }
		_ = os.Remove(filepath.Join(plugDir, "bin", core.PluginName+".exe"))
	}
	if runtime.GOOS == "windows" && pathWithinDir(binPath, core.DataDir()) { _ = os.MkdirAll(filepath.Dir(binPath), 0o700) }
	skipRC, linkEnv, hudCmd := os.Getenv("AGY_HUD_SKIP_SHELL_RC"), os.Getenv("AGY_HUD_BIN_LINK_DIR"), formatRenderCommand(binPath)
	prevSchema, stampLink, stampMatch := "", "", false; var stampMtime int64
	if mi, e := os.Stat(stampP); e == nil {
		stampMtime = mi.ModTime().UnixNano()
		if raw, re := os.ReadFile(stampP); re == nil {
			if ls := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n"); len(ls) > 0 {
				prevSchema = ls[0]
				if len(ls) == 7 && ls[0] == "v6" && ls[1] == core.Version && samePath(ls[2], binPath, runtime.GOOS == "windows") && ls[5] == skipRC && ls[6] == linkEnv && (ls[4] == "" || func() bool { _, le := os.Lstat(ls[4]); return le == nil }()) {
					stampMatch, stampLink = true, ls[4]; if stM != 0 && ls[3] == strconv.FormatInt(stM, 10) { autoInstallCache.Store(&autoInstallMemo{key: key, stampMtime: stampMtime, settingsMtime: stM}); return false, nil }
				}
			}
		}
	}
	if stM != 0 && stampMatch && isRegularFile(core.PrimaryUserConfigPath()) { if st, ex, se := readJSONMapPreserveNumbers(sp); se == nil && ex { if sl, ok := st["statusLine"].(map[string]any); ok { if ec, _ := sl["command"].(string); strings.TrimSpace(ec) == hudCmd { writeAutoInstallStamp(binPath, stampLink); return false, nil } } } }
	for _, d := range []string{core.DataDir(), core.CacheDir(), core.SessionStateDir()} { if err := os.MkdirAll(d, 0o700); err != nil { return false, err } }
	settings, existed, err := readJSONMapPreserveNumbers(sp); if err != nil { return false, err }; if !existed { settings = map[string]any{"$schema": defaultSettingsSchema} }
	changed, freshWire := false, false; sl, _ := settings["statusLine"].(map[string]any); ec := ""; if sl != nil { ec, _ = sl["command"].(string); ec = strings.TrimSpace(ec) }
	if sl == nil || ec != hudCmd {
		if sl != nil && isAntigravityHudCommand(ec) { sl["type"], sl["command"] = "command", hudCmd; if _, ok := sl["padding"]; !ok { sl["padding"] = 0 }; if _, ok := sl["enabled"]; !ok { sl["enabled"] = true }; if _, ok := sl["stack_with_default"]; !ok { sl["stack_with_default"] = false } } else { freshWire = true; if sl != nil && ec != "" { cp := make(map[string]any, len(sl)); for k, v := range sl { cp[k] = v }; _ = core.WriteJSONAtomic(PreviousStatusLineBackupPath(), PreviousStatusLineBackup{SavedAt: time.Now().UTC(), Command: ec, StatusLine: cp}) }; settings["statusLine"] = map[string]any{"type": "command", "command": hudCmd, "padding": 0, "enabled": true, "stack_with_default": false} }
		if err := core.WriteJSONAtomic(sp, settings); err != nil { return false, err }; changed = true; if freshWire { _ = core.WriteBytesAtomic(FreshWiredMarkerPath(), []byte(core.Version+"\n"), 0o600) }
	}
	if cfgP := core.PrimaryUserConfigPath(); func() bool { _, se := os.Stat(cfgP); return errors.Is(se, os.ErrNotExist) }() {
		if err := core.WriteJSONAtomic(cfgP, core.DefaultConfig()); err != nil { return false, err }; changed = true
	} else if prevSchema != "v3" && prevSchema != "v4" && prevSchema != "v5" && prevSchema != "v6" {
		if cm, ex, re := readJSONMapPreserveNumbers(cfgP); re == nil && ex { mChg := false; for _, k := range []string{"osc8Links", "osc8Actions"} { if v, ok := cm[k].(bool); ok && v { cm[k], mChg = false, true } }; if mChg && core.WriteJSONAtomic(cfgP, cm) == nil { changed = true } }
	}
	if prevSchema != "v3" && prevSchema != "v4" && prevSchema != "v5" && prevSchema != "v6" { removeLegacyOSLinkHandlers(); resetStuckZenSessionStates() }
	lp, lchg, _ := ManagePathSymlink(binPath, false); if lchg { changed = true }
	if skipRC != "1" { if _, hchg, _ := manageAllShellHooks(false, runtime.GOOS); hchg { changed = true } }
	writeAutoInstallStamp(binPath, lp)
	if changed { core.AppendPluginLog("auto-install", binPath) }
	return changed, nil
}
func syncAfterUpdate(binPath string) { if IsUninstalled() { return }; inst := isRegularFile(filepath.Join(core.PluginInstallDir(), "plugin.json")); if !inst { if st, ex, e := readJSONMapPreserveNumbers(core.SettingsJSONPath()); e == nil && ex { if sl, ok := st["statusLine"].(map[string]any); ok { if ec, _ := sl["command"].(string); isAntigravityHudCommand(ec) { inst = true } } } }; if !inst { return }; autoInstallCache.Store(nil); _ = os.Remove(AutoInstallStampPath()); _, _ = EnsureInstalled(); if strings.TrimSpace(binPath) != "" && !pathWithinDir(binPath, core.PluginInstallDir()) { _, _, _ = ManagePathSymlink(binPath, false) } }
func binaryFilename() string { if runtime.GOOS == "windows" { return core.PluginName + ".exe" }; return core.PluginName }
func isRegularFile(p string) bool { i, e := os.Stat(p); return p != "" && e == nil && !i.IsDir() }
func isDirPath(p string) bool { i, e := os.Stat(p); return p != "" && e == nil && i.IsDir() }
func isExecutableFile(p string) bool { i, e := os.Stat(p); return p != "" && e == nil && !i.IsDir() && (runtime.GOOS == "windows" || i.Mode().Perm()&0o111 != 0) }
func isBootstrapLauncher(p string) bool { if p == "" { return false }; f, e := os.Open(p); if e != nil { return false }; defer f.Close(); var b [160]byte; n, _ := f.Read(b[:]); if n >= 2 && b[0] == '#' && b[1] == '!' { return true }; lo := strings.ToLower(p); return (strings.HasSuffix(lo, ".cmd") || strings.HasSuffix(lo, ".bat")) && (bytes.Contains(b[:n], []byte("Antigravity HUD")) || bytes.Contains(bytes.ToLower(b[:n]), []byte("@echo off"))) }
func isAntigravityHudCommand(cmd string) bool { return strings.Contains(strings.ToLower(strings.TrimSpace(cmd)), "antigravity-hud") }
func shellSingleQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
func windowsLauncherBase(binPath string) string {
	b := strings.TrimSpace(binPath)
	if len(b) >= 4 && strings.EqualFold(b[len(b)-4:], ".exe") {
		stem := b[:len(b)-4]
		norm := strings.ToLower(strings.ReplaceAll(stem, `\`, "/"))
		if isRegularFile(stem+".cmd") || strings.Contains(norm, "/plugins/"+core.PluginName+"/bin/") { return stem }
	}
	return b
}
func resolveWindowsExecTarget(p, goos string) string {
	if goos != "windows" || p == "" { return p }
	leaf := p; if i := strings.LastIndexAny(p, `/\`); i >= 0 { leaf = p[i+1:] }
	if strings.Contains(leaf, ".") { return p }
	for _, ext := range []string{".exe", ".cmd", ".bat"} { if isRegularFile(p + ext) { return p + ext } }
	return p
}
func formatRenderCommand(binPath string) string { return formatRenderCommandForOS(binPath, runtime.GOOS, windowsShortPath) }
func formatRenderCommandForOS(binPath, goos string, shortFn func(string) string) string {
	b := strings.TrimSpace(binPath)
	if goos == "windows" {
		b = windowsLauncherBase(b)
		if !strings.ContainsAny(b, winCmdNeedQuoteChars) { return b + " render" }
		if shortFn != nil { if sb := strings.TrimSpace(shortFn(b)); sb != "" && !strings.ContainsAny(sb, winCmdNeedQuoteChars) { return sb + " render" } }
		return `cd . && "` + strings.ReplaceAll(b, `"`, "") + `" render`
	}
	if !strings.ContainsAny(b, " \t\"'\\$") { return b + " render" }
	return shellSingleQuote(b) + " render"
}
func ResolveBinaryPath(explicit string) string {
	if s := strings.TrimSpace(explicit); s != "" { return filepath.Clean(core.ExpandHome(s)) }
	pb := installedBinaryPath(); if isRegularFile(pb) { return pb }
	if exe, err := os.Executable(); err == nil && strings.TrimSpace(exe) != "" { c := filepath.Clean(exe); b := strings.ToLower(filepath.Base(c)); if !strings.HasSuffix(b, ".test") && !strings.HasSuffix(b, ".test.exe") && !strings.Contains(filepath.ToSlash(c), "/go-build") && isRegularFile(c) { return c } }
	if runtime.GOOS == "windows" { if legacy := filepath.Join(core.PluginInstallDir(), "bin", binaryFilename()); isRegularFile(legacy) { return legacy } }
	if wd, err := os.Getwd(); err == nil && wd != "" { if lb := filepath.Join(wd, "bin", binaryFilename()); isRegularFile(lb) { return lb } }; return pb
}
func readJSONPreserve(p string, dst any) (bool, error) {
	if strings.TrimSpace(p) == "" { return false, nil }; f, err := os.Open(p); if err != nil { if errors.Is(err, os.ErrNotExist) { return false, nil }; return false, err }; defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, core.MaxJSONFileBytes+1)); if err != nil { return false, err }; if len(raw) > core.MaxJSONFileBytes { return true, errors.New("JSON file exceeds 16 MiB safety limit") }
	t := bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(raw), []byte{0xEF, 0xBB, 0xBF})); if len(t) == 0 { return false, nil }; if t[0] != '{' { return true, errors.New("JSON root must be an object") }
	dec := json.NewDecoder(bytes.NewReader(t)); dec.UseNumber(); if err := dec.Decode(dst); err != nil { return true, err }
	var extra any; if err := dec.Decode(&extra); err != io.EOF { if err == nil { return true, errors.New("unexpected trailing data after JSON object") }; return true, err }; return true, nil
}
func readJSONMapPreserveNumbers(p string) (map[string]any, bool, error) { var m map[string]any; ex, err := readJSONPreserve(p, &m); if err != nil { return nil, ex, err }; if !ex { return map[string]any{}, false, nil }; if m == nil { return nil, true, errors.New("JSON root must be a non-null object") }; return m, true, nil }

func Install(opts InstallOptions) (*InstallReport, error) {
	_ = os.Remove(UninstalledMarkerPath()); autoInstallCache.Store(nil)
	if runtime.GOOS == "windows" && strings.TrimSpace(opts.BinPath) == "" && isRegularFile(filepath.Join(core.PluginInstallDir(), "plugin.json")) {
		pb := installedBinaryPath()
		if exe, e := os.Executable(); e == nil && isRegularFile(exe) && !strings.HasSuffix(strings.ToLower(exe), ".test.exe") && !strings.Contains(filepath.ToSlash(exe), "/go-build") && !samePath(exe, pb, true) { _ = updater.AtomicReplaceFile(exe, pb, 0o755) }
		_ = os.Remove(filepath.Join(core.PluginInstallDir(), "bin", core.PluginName+".exe"))
	}
	binPath, sp := ResolveBinaryPath(opts.BinPath), core.SettingsJSONPath()
	if runtime.GOOS == "windows" && pathWithinDir(binPath, core.DataDir()) { _ = os.MkdirAll(filepath.Dir(binPath), 0o700) }
	hudCmd := formatRenderCommand(binPath)
	settings, existed, err := readJSONMapPreserveNumbers(sp); if err != nil { return nil, fmt.Errorf("installer: read %s: %w", sp, err) }; if !existed { settings = map[string]any{"$schema": defaultSettingsSchema} }
	for _, d := range []string{core.DataDir(), core.CacheDir(), core.SessionStateDir()} { if err := os.MkdirAll(d, 0o700); err != nil { return nil, fmt.Errorf("installer: mkdir %s: %w", d, err) } }
	rep := &InstallReport{SettingsPath: sp, ConfigPath: core.PrimaryUserConfigPath(), BinaryPath: binPath, Command: hudCmd}
	if sl, ok := settings["statusLine"].(map[string]any); ok {
		if ec, _ := sl["command"].(string); strings.TrimSpace(ec) != "" {
			ec = strings.TrimSpace(ec); if isAntigravityHudCommand(ec) { rep.AlreadyInstalled = true } else { cp := make(map[string]any, len(sl)); for k, v := range sl { cp[k] = v }; bp := PreviousStatusLineBackupPath(); if err := core.WriteJSONAtomic(bp, PreviousStatusLineBackup{SavedAt: time.Now().UTC(), Command: ec, StatusLine: cp}); err != nil { return nil, fmt.Errorf("installer: backup previous statusLine: %w", err) }; rep.PreviousCommand, rep.BackedUpPrevious, rep.BackupPath = ec, true, bp }
		}
	}
	for k := range settings { if k != "statusLine" { rep.PreservedKeysCount++ } }
	settings["statusLine"] = map[string]any{"type": "command", "command": hudCmd, "padding": max(opts.Padding, 0), "enabled": true, "stack_with_default": opts.StackWithDefault}
	if err := core.WriteJSONAtomic(sp, settings); err != nil { return nil, fmt.Errorf("installer: write %s: %w", sp, err) }
	if _, se := os.Stat(rep.ConfigPath); errors.Is(se, os.ErrNotExist) {
		cfg := core.DefaultConfig(); if strings.TrimSpace(string(opts.Preset)) != "" { cfg = core.ApplyPreset(cfg, opts.Preset) }; if th := strings.TrimSpace(opts.Theme); th != "" { cfg.Theme = th }
		if err := core.WriteJSONAtomic(rep.ConfigPath, cfg); err != nil { return nil, fmt.Errorf("installer: initialize %s: %w", rep.ConfigPath, err) }; rep.ConfigCreated = true
	} else if se == nil {
		if cm, ex, re := readJSONMapPreserveNumbers(rep.ConfigPath); re == nil && ex {
			chg := false; setF := func(m map[string]any, k string) { if v, ok := m[k].(bool); !ok || v { m[k], chg = false, true } }; dm, ok := cm["display"].(map[string]any); if !ok || dm == nil { dm, chg = map[string]any{}, true; cm["display"] = dm }
			setF(cm, "osc8Links"); setF(cm, "osc8Actions"); setF(dm, "showClipboard"); setF(dm, "showRecentScreenshots"); if chg { if we := core.WriteJSONAtomic(rep.ConfigPath, cm); we != nil { return nil, fmt.Errorf("installer: upgrade defaults in %s: %w", rep.ConfigPath, we) } }
		}
	}
	_ = os.Remove(core.ClipboardCachePath()); resetStuckZenSessionStates()
	if lp, lchg, lerr := ManagePathSymlink(binPath, false); lerr == nil { rep.BinLinkPath, rep.BinLinkUpdated = lp, lchg }
	if os.Getenv("AGY_HUD_SKIP_SHELL_RC") != "1" { rem := opts.ShellHook != nil && !*opts.ShellHook; hp, chg, herr := manageAllShellHooks(rem, runtime.GOOS); if herr != nil { return rep, herr }; rep.ShellHookPath = hp; if chg { rep.ShellHookUpdated = true; rep.ShellHookRemoved = rem } }
	writeAutoInstallStamp(binPath, rep.BinLinkPath)
	if opts.SetupLinks { lr, err := SetupOSLinksWithOptions(LinksSetupOptions{BinPath: binPath, RegisterWithOS: true}); if err != nil { return rep, fmt.Errorf("installer: setup links: %w", err) }; rep.LinksReport = lr }
	core.AppendPluginLog("install", rep.Command); return rep, nil
}
func Uninstall(restorePrevious bool) (*UninstallReport, error) {
	sp := core.SettingsJSONPath(); rep := &UninstallReport{SettingsPath: sp, DataDir: core.DataDir()}
	autoInstallCache.Store(nil); _ = os.Remove(AutoInstallStampPath()); _ = os.Remove(FreshWiredMarkerPath()); removeLegacyOSLinkHandlers()
	_ = core.WriteBytesAtomic(UninstalledMarkerPath(), []byte(time.Now().UTC().Format(time.RFC3339Nano)+"\n"), 0o600)
	if runtime.GOOS == "windows" {
		_ = os.Remove(installedBinaryPath())
		if ms, _ := filepath.Glob(filepath.Join(core.DataDir(), "bin", core.PluginName+"-v*-windows-*.exe")); len(ms) > 0 { for _, m := range ms { _ = os.Remove(m) } }
	}
	if lp, lrem, err := ManagePathSymlink("", true); err == nil && lrem { rep.BinLinkPath, rep.BinLinkRemoved = lp, true }
	if os.Getenv("AGY_HUD_SKIP_SHELL_RC") != "1" { if hp, rem, _ := manageAllShellHooks(true, runtime.GOOS); rem { rep.ShellHookPath, rep.ShellHookRemoved = hp, true } }
	settings, existed, err := readJSONMapPreserveNumbers(sp); if err != nil { return nil, fmt.Errorf("installer: read %s: %w", sp, err) }; if !existed { return rep, nil }
	for k := range settings { if k != "statusLine" { rep.PreservedKeysCount++ } }
	sl, ok := settings["statusLine"].(map[string]any); if !ok { return rep, nil }; ec, _ := sl["command"].(string); ec = strings.TrimSpace(ec); if !isAntigravityHudCommand(ec) { return rep, nil }
	rep.WasInstalled, rep.RemovedCommand = true, ec
	if restorePrevious { bp := PreviousStatusLineBackupPath(); var bak PreviousStatusLineBackup; if ex, be := readJSONPreserve(bp, &bak); be == nil && ex && len(bak.StatusLine) > 0 && !isAntigravityHudCommand(bak.Command) { settings["statusLine"], rep.RestoredPrevious, rep.RestoredCommand = bak.StatusLine, true, bak.Command; _ = os.Remove(bp) } }
	if !rep.RestoredPrevious { delete(settings, "statusLine") }; if err := core.WriteJSONAtomic(sp, settings); err != nil { return nil, fmt.Errorf("installer: write %s: %w", sp, err) }; return rep, nil
}
func resetStuckZenSessionStates() {
	sd := core.SessionStateDir(); es, err := os.ReadDir(sd); if err != nil { return }; now := time.Now().UTC()
	for _, e := range es {
		n := e.Name(); if e.IsDir() || !strings.HasSuffix(n, ".json") || n == "latest.json" || n == "previous-statusline.json" || strings.HasPrefix(n, "wrap-") || strings.HasPrefix(n, "snapshot-") { continue }
		fp := filepath.Join(sd, n); var ui core.SessionUIState; if core.ReadJSONSafe(fp, &ui) != nil || ui.ActivePreset != core.PresetZen { continue }
		ui.ActivePreset, ui.UpdatedAt = "", now; _ = core.WriteJSONAtomic(fp, ui); cid := strings.TrimSpace(ui.ConversationID); if cid == "" { cid = strings.TrimSuffix(n, ".json") }; if cid == "" { continue }
		sp := core.SnapshotCachePath(cid); var sn core.HudSnapshot
		if core.ReadJSONSafe(sp, &sn) == nil && sn.UI.ActivePreset == core.PresetZen { sn.UI.ActivePreset, sn.UI.UpdatedAt = "", now; if sn.Config.Preset == core.PresetZen { sn.Config = core.ApplyPreset(sn.Config, core.PresetStandard) }; _ = core.WriteJSONCompactAtomic(sp, sn) }
	}
}
func isPermissivePSPolicy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "remotesigned", "unrestricted", "bypass":
		return true
	default:
		return false
	}
}
func isUndefinedPSPolicy(v string) bool { s := strings.ToLower(strings.TrimSpace(v)); return s == "" || s == "undefined" }
func evalPS5ScriptAllowed(envPol string, gpoProbe func(int) (bool, string), scopeProbe func(int) string) bool {
	if !isUndefinedPSPolicy(envPol) { return isPermissivePSPolicy(envPol) }
	if gpoProbe != nil {
		for i := 0; i < 2; i++ {
			disabled, pol := gpoProbe(i)
			if disabled { return false }
			if !isUndefinedPSPolicy(pol) { return isPermissivePSPolicy(pol) }
		}
	}
	if scopeProbe != nil {
		for i := 0; i < 2; i++ {
			if pol := scopeProbe(i); !isUndefinedPSPolicy(pol) { return isPermissivePSPolicy(pol) }
		}
	}
	return false
}
func isBashOrShEnv(sh string) bool {
	sh = strings.TrimSpace(sh); if sh == "" { return false }
	b := strings.TrimSuffix(strings.ToLower(filepath.Base(strings.ReplaceAll(sh, `\`, "/"))), ".exe")
	return b == "sh" || b == "bash" || strings.Contains(b, "bash")
}
func detectWindowsGitBash(sh string) bool {
	if strings.TrimSpace(os.Getenv("MSYSTEM")) != "" { return true }
	if runtime.GOOS != "windows" { return false }
	if isBashOrShEnv(sh) { return true }
	for _, bin := range []string{"bash.exe", "git.exe"} { if p, err := exec.LookPath(bin); err == nil && p != "" { return true } }
	for _, envKey := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
		if root := strings.TrimSpace(os.Getenv(envKey)); root != "" {
			if isDirPath(filepath.Join(root, "Git")) || isDirPath(filepath.Join(root, "Programs", "Git")) { return true }
		}
	}
	return false
}
func shellHookTargets(remove bool, goos string) []shellHookSpec {
	isWin, home, sh, seen := goos == "windows", filepath.Clean(core.HomeDir()), strings.TrimSpace(os.Getenv("SHELL")), map[string]struct{}{}; var out []shellHookSpec
	add := func(s shellHookSpec) { c := filepath.Clean(s.path); k := pathMapKey(c, isWin); if _, ok := seen[k]; !ok { seen[k] = struct{}{}; s.path = c; out = append(out, s) } }
	if isWin {
		docDirs := winDocsDirsFn(home)
		if remove { docDirs = append(docDirs, collectWindowsDocumentsDirs(home, "", true)...) }
		hasVSCode := remove || isDirPath(filepath.Join(home, ".vscode")) || isDirPath(filepath.Join(home, ".cursor"))
		for _, docDir := range docDirs {
			add(shellHookSpec{"powershell", filepath.Join(docDir, "PowerShell", "Microsoft.PowerShell_profile.ps1"), psHookBlock, true})
			vscPath := filepath.Join(docDir, "PowerShell", "Microsoft.VSCode_profile.ps1")
			if hasVSCode || isRegularFile(vscPath) { add(shellHookSpec{"powershell", vscPath, psHookBlock, true}) }
			ps5Path := filepath.Join(docDir, "WindowsPowerShell", "Microsoft.PowerShell_profile.ps1")
			if remove || isRegularFile(ps5Path) || ps5PolicyAllowedFn() { add(shellHookSpec{"powershell", ps5Path, psHookBlock, true}) }
		}
		if rc := filepath.Join(home, ".bashrc"); remove || detectWindowsGitBash(sh) || isRegularFile(rc) { add(shellHookSpec{"bash", rc, bashHookBlock, true}) }
		if bp := filepath.Join(home, ".bash_profile"); remove || isRegularFile(bp) { add(shellHookSpec{"bash", bp, bashHookBlock, true}) }
		return out
	}
	add(shellHookSpec{"zsh", filepath.Join(home, ".zshrc"), zshHookBlock, false})
	if zd := strings.TrimSpace(os.Getenv("ZDOTDIR")); zd != "" { if c := filepath.Clean(core.ExpandHome(zd)); c != "" && c != "." && c != home { add(shellHookSpec{"zsh", filepath.Join(c, ".zshrc"), zshHookBlock, false}) } }
	add(shellHookSpec{"bash", filepath.Join(home, ".bashrc"), bashHookBlock, false})
	if bp := filepath.Join(home, ".bash_profile"); remove || isRegularFile(bp) { add(shellHookSpec{"bash", bp, bashHookBlock, false}) }
	fishBase := filepath.Join(home, ".config", "fish"); fishDirs := []string{fishBase}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" { if c := filepath.Join(filepath.Clean(core.ExpandHome(xdg)), "fish"); c != fishBase { fishDirs = append([]string{c}, fishDirs...) } }
	for i, fd := range fishDirs { if remove || isDirPath(fd) || (i == 0 && (strings.HasSuffix(sh, "/fish") || sh == "fish")) { add(shellHookSpec{"fish", filepath.Join(fd, "conf.d", core.PluginName+".fish"), fishHookBlock, true}) } }
	return out
}
func manageShellHook(spec shellHookSpec, remove bool) (bool, error) {
	perm, ex := os.FileMode(0o644), ""
	if info, err := os.Stat(spec.path); err == nil { if info.IsDir() { if remove { return false, nil }; return false, fmt.Errorf("%s is a directory", spec.path) }; perm = info.Mode().Perm(); raw, re := os.ReadFile(spec.path); if re != nil { return false, re }; ex = string(raw) } else if errors.Is(err, os.ErrNotExist) { if remove { return false, nil } } else { return false, err }
	si, ei := strings.Index(ex, shellHookStartMarker), -1; if si >= 0 { if ri := strings.Index(ex[si+len(shellHookStartMarker):], shellHookEndMarker); ri >= 0 { ei = si + len(shellHookStartMarker) + ri + len(shellHookEndMarker) } }
	var out string
	if remove {
		if ei < 0 { return false, nil }; if ei < len(ex) && ex[ei] == '\r' { ei++ }; if ei < len(ex) && ex[ei] == '\n' { ei++ }; bef, aft := ex[:si], ex[ei:]
		if strings.HasSuffix(bef, "\n\n") && (aft == "" || strings.HasPrefix(aft, "\n")) { bef = strings.TrimSuffix(bef, "\n") }; out = bef + aft
		if spec.removeIfEmpty && strings.TrimSpace(out) == "" { err := os.Remove(spec.path); if err == nil && spec.shell == "powershell" { _ = os.Remove(filepath.Dir(spec.path)) }; return true, err }
	} else if ei >= 0 { out = ex[:si] + spec.block + ex[ei:] } else if ex == "" { out = spec.block + "\n" } else { sep := "\n"; if !strings.HasSuffix(ex, "\n") { sep = "\n\n" } else if strings.HasSuffix(ex, "\n\n") { sep = "" }; out = ex + sep + spec.block + "\n" }
	if out == ex { return false, nil }; _ = os.MkdirAll(filepath.Dir(spec.path), 0o755); return true, core.WriteBytesAtomic(spec.path, []byte(out), perm)
}
func manageAllShellHooks(remove bool, goos string) (string, bool, error) {
	first, changed := "", false
	for _, spec := range shellHookTargets(remove, goos) {
		upd, err := manageShellHook(spec, remove); if err != nil { act := "update"; if remove { act = "remove" }; return first, changed, fmt.Errorf("installer: %s shell hook %s: %w", act, spec.path, err) }
		if first == "" { first = spec.path }; if upd { changed = true; if remove { first = spec.path } }
	}; return first, changed, nil
}

func Doctor() (*DoctorReport, error) {
	r := &DoctorReport{Healthy: true, Version: core.Version, OS: runtime.GOOS, Arch: runtime.GOARCH, SettingsPath: core.SettingsJSONPath(), PluginDir: core.PluginInstallDir(), DataDir: core.DataDir(), ConfigPath: core.PrimaryUserConfigPath()}
	chk := func(id, name string, st CheckStatus, sum, det, rem string) DoctorCheck { return DoctorCheck{ID: id, Name: name, Status: st, Summary: sum, Detail: det, Remediation: rem} }
	runQ := func(b string, args ...string) string { c, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond); defer cancel(); o, e := exec.CommandContext(c, b, args...).Output(); if e != nil { return "" }; s := strings.TrimSpace(string(o)); if i := strings.IndexAny(s, "\r\n"); i >= 0 { s = strings.TrimSpace(s[:i]) }; return s }
	checks := []func() DoctorCheck{
		func() DoctorCheck {
			p := ""; if e := strings.TrimSpace(os.Getenv("ANTIGRAVITY_AGENTAPI_EXE")); e != "" { if ex := core.ExpandHome(e); isRegularFile(ex) { p = ex } }
			if p == "" { p, _ = exec.LookPath("agy") }
			if p == "" && runtime.GOOS == "windows" { p, _ = exec.LookPath("agy.exe") }
			if p == "" {
				cands := []string{filepath.Join(core.HomeDir(), ".local", "bin", "agy"), filepath.Join(core.HomeDir(), ".local", "bin", "agy.exe"), "/opt/homebrew/bin/agy", "/usr/local/bin/agy"}
				if runtime.GOOS == "windows" {
					if la := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); la != "" {
						cands = append(cands, filepath.Join(la, "agy", "bin", "agy.exe"), filepath.Join(la, "Programs", "Antigravity", "agy.exe"), filepath.Join(la, "Programs", "agy", "agy.exe"))
					}
				}
				for _, c := range cands { if isRegularFile(c) { p = c; break } }
			}
			if p == "" { return chk("agy_binary", "Antigravity CLI (agy)", CheckWarn, "agy executable not found on PATH", "", "Ensure ~/.local/bin is in your PATH or install Antigravity CLI.") }
			r.AgyPath, r.AgyVersion = p, strings.TrimSpace(os.Getenv("ANTIGRAVITY_LS_VERSION")); if v := runQ(p, "--version"); v != "" { r.AgyVersion = v }
			s := p; if r.AgyVersion != "" { s = fmt.Sprintf("%s (%s)", r.AgyVersion, p) }; return chk("agy_binary", "Antigravity CLI (agy)", CheckOK, s, "", "")
		},
		func() DoctorCheck {
			st, ex, err := readJSONMapPreserveNumbers(r.SettingsPath); if err != nil { if errors.Is(err, os.ErrPermission) { return chk("settings_statusline", "settings.json statusLine", CheckWarn, "permission denied reading settings.json (sandboxed shell)", r.SettingsPath, "") }; return chk("settings_statusline", "settings.json statusLine", CheckFail, fmt.Sprintf("invalid settings.json: %v", err), r.SettingsPath, "Fix JSON syntax in ~/.gemini/antigravity-cli/settings.json, then run `antigravity-hud install`.") }
			if !ex { return chk("settings_statusline", "settings.json statusLine", CheckWarn, "settings.json not created yet", r.SettingsPath, "Run `antigravity-hud install` to wire statusLine automatically.") }
			raw, ok := st["statusLine"]; if !ok || raw == nil { return chk("settings_statusline", "settings.json statusLine", CheckWarn, "statusLine not configured", r.SettingsPath, "Run `antigravity-hud install`.") }
			sl, ok := raw.(map[string]any); if !ok { return chk("settings_statusline", "settings.json statusLine", CheckFail, "statusLine field is not a JSON object", "", "Run `antigravity-hud install` to repair statusLine.") }
			cmd, _ := sl["command"].(string); cmd = strings.TrimSpace(cmd); r.StatusLineCmd = cmd; en := true; if b, ok := sl["enabled"].(bool); ok { en = b }; r.StatusLineEnabled = en
			if !isAntigravityHudCommand(cmd) { return chk("settings_statusline", "settings.json statusLine", CheckWarn, "custom statusLine points to a different command", cmd, "Run `antigravity-hud install` (backs up your existing command automatically).") }
			r.StatusLineWired = true; if !en { return chk("settings_statusline", "settings.json statusLine", CheckWarn, "wired to antigravity-hud, but currently disabled (enabled: false)", cmd, "Run `/statusline on` inside agy or re-run `antigravity-hud install`.") }
			if b := extractBinaryFromRenderCmd(cmd); b != "" {
				eb := resolveWindowsExecTarget(core.ExpandHome(b), runtime.GOOS); if !isRegularFile(eb) { return chk("settings_statusline", "settings.json statusLine", CheckWarn, "wired in settings.json, but target binary does not exist on disk", eb, "Reinstall via `agy plugin install https://github.com/redpeak5421/antigravity-hud`.") }
				if !isExecutableFile(eb) { return chk("settings_statusline", "settings.json statusLine", CheckWarn, "wired in settings.json, but target executable is not marked executable (+x)", eb, fmt.Sprintf("Run `chmod +x %s` or reinstall the plugin.", shellSingleQuote(eb))) }
				if isBootstrapLauncher(eb) { return chk("settings_statusline", "settings.json statusLine", CheckOK, "active and wired to antigravity-hud (bootstrap launcher; hydrates native binary on first run)", cmd, "") }
			}
			return chk("settings_statusline", "settings.json statusLine", CheckOK, "active and wired to antigravity-hud", cmd, "")
		},
		func() DoctorCheck {
			mp, bp := filepath.Join(r.PluginDir, "plugin.json"), filepath.Join(r.PluginDir, "bin", binaryFilename())
			if runtime.GOOS == "windows" { if cp := filepath.Join(r.PluginDir, "bin", core.PluginName+".cmd"); isRegularFile(cp) { bp = cp } }
			if isRegularFile(mp) && isRegularFile(bp) {
				r.PluginInstalled = true; if !isExecutableFile(bp) { r.PluginBinaryMode = "not_executable"; return chk("plugin_install", "Plugin Bundle", CheckWarn, fmt.Sprintf("installed at %s, but bin/%s is not executable (+x)", r.PluginDir, filepath.Base(bp)), bp, fmt.Sprintf("Run `chmod +x %s`.", shellSingleQuote(bp))) }
				if isBootstrapLauncher(bp) {
					r.PluginBinaryMode = "bootstrap"; v := core.Version; var m struct{ Version string `json:"version"` }; if ex, e := readJSONPreserve(mp, &m); e == nil && ex && strings.TrimPrefix(strings.TrimSpace(m.Version), "v") != "" { v = strings.TrimPrefix(strings.TrimSpace(m.Version), "v") }
					ext := ""; if runtime.GOOS == "windows" { ext = ".exe" }; cb, det := filepath.Join(core.DataDir(), "bin", fmt.Sprintf("%s-v%s-%s-%s%s", core.PluginName, v, runtime.GOOS, runtime.GOARCH, ext)), ""
					if runtime.GOOS == "windows" && isExecutableFile(installedBinaryPath()) { r.PluginBinaryMode = "native"; return chk("plugin_install", "Plugin Bundle", CheckOK, fmt.Sprintf("installed at %s (Windows lock-free launcher + native binary in plugin_data)", r.PluginDir), "hydrated native binary ready at "+installedBinaryPath(), "") }
					if isExecutableFile(cb) { det = "cached native binary ready at " + cb }
					return chk("plugin_install", "Plugin Bundle", CheckOK, fmt.Sprintf("installed at %s (bootstrap launcher; hydrates native binary on first run)", r.PluginDir), det, "")
				}
				r.PluginBinaryMode = "native"; return chk("plugin_install", "Plugin Bundle", CheckOK, fmt.Sprintf("installed at %s (native binary)", r.PluginDir), "", "")
			}
			r.PluginBinaryMode = "missing"; if isRegularFile(mp) { r.PluginInstalled = true; return chk("plugin_install", "Plugin Bundle", CheckWarn, "plugin.json present, but bin/antigravity-hud launcher/binary is missing", bp, "Reinstall via `agy plugin install https://github.com/redpeak5421/antigravity-hud`.") }
			return chk("plugin_install", "Plugin Bundle", CheckWarn, "not installed in global plugins directory", r.PluginDir, "Run `agy plugin install https://github.com/redpeak5421/antigravity-hud`.")
		},
		func() DoctorCheck {
			if os.Getenv("AGY_HUD_SKIP_SHELL_RC") == "1" { return chk("shell_hooks", "Shell Auto-Hooks", CheckInfo, "skipped (AGY_HUD_SKIP_SHELL_RC=1)", "", "") }
			var wired []string; seen := map[string]bool{}; for _, s := range shellHookTargets(false, runtime.GOOS) { if raw, e := os.ReadFile(s.path); e == nil && bytes.Contains(raw, []byte(shellHookStartMarker)) && !seen[s.shell] { seen[s.shell] = true; wired = append(wired, s.shell) } }
			if len(wired) > 0 { return chk("shell_hooks", "Shell Auto-Hooks", CheckOK, fmt.Sprintf("wired (%s)", strings.Join(wired, ", ")), "", "") }; return chk("shell_hooks", "Shell Auto-Hooks", CheckInfo, "not wired yet (run `antigravity-hud install` for automatic `agy` PTY hooks)", "", "")
		},
		func() DoctorCheck {
			if err := os.MkdirAll(r.DataDir, 0o700); err != nil { return chk("data_dir", "Plugin Data Directory", CheckFail, fmt.Sprintf("cannot create data directory: %v", err), r.DataDir, "Check permissions on ~/.gemini/config/plugin_data.") }
			f, err := os.CreateTemp(r.DataDir, ".hud-doctor-*"); if err != nil { return chk("data_dir", "Plugin Data Directory", CheckFail, fmt.Sprintf("data directory is not writable: %v", err), r.DataDir, fmt.Sprintf("chmod 0700 %s", r.DataDir)) }
			_ = f.Close(); _ = os.Remove(f.Name()); r.DataDirWritable = true; cn := "config.json will be created on install"; if isRegularFile(r.ConfigPath) { cn = "config.json present" }; return chk("data_dir", "Plugin Data Directory", CheckOK, fmt.Sprintf("writable (%s)", cn), r.DataDir, "")
		},
		func() DoctorCheck { r.ColorTier = DetectColorTier(); if r.ColorTier == "none" { return chk("color_tier", "Terminal Color Tier", CheckInfo, "monochrome (NO_COLOR or TERM=dumb active)", "", "") }; return chk("color_tier", "Terminal Color Tier", CheckOK, fmt.Sprintf("%s (TERM=%q, COLORTERM=%q)", r.ColorTier, os.Getenv("TERM"), os.Getenv("COLORTERM")), "", "") },
		func() DoctorCheck { ok, why := DetectOSC8Support(); r.OSC8Supported = ok; if ok { return chk("osc8_links", "OSC 8 Hyperlinks", CheckOK, fmt.Sprintf("supported (%s)", why), "", "") }; return chk("osc8_links", "OSC 8 Hyperlinks", CheckInfo, fmt.Sprintf("auto-disabled (%s)", why), "", "") },
		func() DoctorCheck {
			act, av := DetectMultiplexer(); r.Multiplexer, r.AvailableMuxes, r.DockSupported = act, av, act != "none" || len(av) > 0
			if act != "none" { return chk("multiplexer_dock", "Companion Dock Support", CheckOK, fmt.Sprintf("active %s session detected (<2ms auto-refocus dock ready)", act), "", "") }
			if len(av) > 0 { return chk("multiplexer_dock", "Companion Dock Support", CheckInfo, fmt.Sprintf("not currently inside a multiplexer (installed: %s)", strings.Join(av, ", ")), "Launch inside tmux, WezTerm, Kitty, or Zellij for `antigravity-hud dock`.", "") }
			return chk("multiplexer_dock", "Companion Dock Support", CheckInfo, "standalone terminal (Tier 1 OSC 8 + Tier 3 `antigravity-hud dashboard` available)", "", "")
		},
		func() DoctorCheck {
			gp, err := exec.LookPath("git"); if err != nil || gp == "" { return chk("git_cli", "Git CLI (/undo & VCS)", CheckWarn, "git binary not found on PATH", "", "Install git for `/undo` checkpoints and VCS stats.") }
			r.GitAvailable, r.GitVersion = true, runQ(gp, "--version"); s := gp; if r.GitVersion != "" { s = fmt.Sprintf("%s (%s)", r.GitVersion, gp) }; return chk("git_cli", "Git CLI (/undo & VCS)", CheckOK, s, "", "")
		},
		func() DoctorCheck {
			c, err := updater.ReadUpdateCheckCache(); if err != nil || c == nil { return chk("update_status", "Updates (cached)", CheckInfo, "no cached update check yet (run 'antigravity-hud update --check' or 'antigravity-hud update')", "", "") }
			age := "recently"; if !c.CheckedAt.IsZero() { r.UpdateCheckedAt = c.CheckedAt.UTC().Format(time.RFC3339); d := max(time.Since(c.CheckedAt), 0); switch { case d < time.Minute: age = "just now"; case d < time.Hour: age = fmt.Sprintf("%dm ago", int(d.Minutes())); case d < 24*time.Hour: age = fmt.Sprintf("%dh ago", int(d.Hours())); default: age = fmt.Sprintf("%dd ago", int(d.Hours()/24)) } }
			if c.NoReleasesYet { v := updater.NormalizeVersion(c.LatestVersion); r.LatestVersion = v; if v != "" { return chk("update_status", "Updates (cached)", CheckInfo, fmt.Sprintf("no published GitHub releases yet (main v%s, checked %s)", v, age), "Run 'antigravity-hud update --main'.", "") }; return chk("update_status", "Updates (cached)", CheckInfo, fmt.Sprintf("no published GitHub releases yet (checked %s)", age), "Run 'antigravity-hud update --main'.", "") }
			lat := updater.NormalizeVersion(c.LatestVersion); if lat == "" { return chk("update_status", "Updates (cached)", CheckInfo, fmt.Sprintf("checked %s (run 'antigravity-hud update --check' to refresh)", age), "", "") }; r.LatestVersion = lat
			pv := ""; if r.PluginInstalled { var m struct{ Version string `json:"version"` }; if ex, e := readJSONPreserve(filepath.Join(r.PluginDir, "plugin.json"), &m); e == nil && ex { pv = updater.NormalizeVersion(m.Version) } }
			if needs, bo, po, ne := updater.NeedsUpdate(core.Version, pv, lat); ne == nil && needs {
				r.UpdateAvailable = true; from := "v" + updater.NormalizeVersion(core.Version); if !bo && po && pv != "" { from = fmt.Sprintf("plugin v%s (binary v%s)", pv, updater.NormalizeVersion(core.Version)) }
				return chk("update_status", "Updates (cached)", CheckWarn, fmt.Sprintf("update available: %s -> v%s (checked %s)", from, lat, age), c.ReleaseURL, "Run `antigravity-hud update` to upgrade.")
			}
			return chk("update_status", "Updates (cached)", CheckOK, fmt.Sprintf("up to date (v%s, checked %s)", updater.NormalizeVersion(core.Version), age), "Run 'antigravity-hud update --check' to refresh.", "")
		},
	}
	for _, fn := range checks { c := fn(); r.Checks = append(r.Checks, c); if c.Status == CheckFail { r.Healthy = false } }; return r, nil
}
func FormatDoctorReport(r *DoctorReport) string {
	if r == nil { return "Antigravity HUD Doctor: no report available\n" }
	var b strings.Builder; fmt.Fprintf(&b, "Antigravity HUD v%s — System & Terminal Diagnostics (%s/%s)\n%s\n", r.Version, r.OS, r.Arch, strings.Repeat("─", 72))
	var w, f int; icons := map[CheckStatus]string{CheckOK: "✓", CheckWarn: "⚠", CheckFail: "✗", CheckInfo: "ℹ"}
	for _, c := range r.Checks { if c.Status == CheckWarn { w++ } else if c.Status == CheckFail { f++ }; fmt.Fprintf(&b, "  %s %-24s %s\n", icons[c.Status], c.Name+":", c.Summary); if c.Detail != "" { fmt.Fprintf(&b, "      %s\n", c.Detail) }; if c.Remediation != "" && (c.Status == CheckWarn || c.Status == CheckFail) { fmt.Fprintf(&b, "      Fix: %s\n", c.Remediation) } }
	b.WriteString(strings.Repeat("─", 72) + "\n"); if f > 0 { fmt.Fprintf(&b, "Status: UNHEALTHY (%d failed, %d warning(s))\n", f, w) } else if w > 0 { fmt.Fprintf(&b, "Status: READY WITH WARNINGS (%d warning(s))\n", w) } else { b.WriteString("Status: ALL CHECKS PASSED\n") }; return b.String()
}
func DetectColorTier() string {
	if _, nc := os.LookupEnv("NO_COLOR"); nc { return "none" }; t := strings.ToLower(strings.TrimSpace(os.Getenv("TERM"))); if t == "dumb" { return "none" }
	if ct := strings.ToLower(strings.TrimSpace(os.Getenv("COLORTERM"))); strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit") { return "TrueColor" }
	tp := strings.ToLower(strings.TrimSpace(os.Getenv("TERM_PROGRAM"))); for _, p := range []string{"iterm", "wezterm", "ghostty", "vscode", "cursor", "zed", "alacritty", "warp", "rio", "hyper", "foot", "contour", "tabby", "konsole"} { if strings.Contains(tp, p) || strings.Contains(t, p) { return "TrueColor" } }
	if os.Getenv("KITTY_WINDOW_ID") != "" || os.Getenv("WT_SESSION") != "" || os.Getenv("KONSOLE_VERSION") != "" || os.Getenv("VTE_VERSION") != "" || strings.EqualFold(os.Getenv("ConEmuANSI"), "ON") || strings.Contains(strings.ToLower(os.Getenv("TERMINAL_EMULATOR")), "jetbrains") { return "TrueColor" }
	if strings.Contains(t, "256color") || tp == "apple_terminal" { return "256" }; return "16"
}
func DetectOSC8Support() (bool, string) {
	if _, nc := os.LookupEnv("NO_COLOR"); nc { return false, "NO_COLOR is set" }; t := strings.ToLower(strings.TrimSpace(os.Getenv("TERM"))); if t == "dumb" { return false, "TERM=dumb" }
	if strings.HasPrefix(t, "screen") && os.Getenv("TMUX") == "" { return false, "GNU screen without passthrough" }; tp := strings.TrimSpace(os.Getenv("TERM_PROGRAM")); if strings.EqualFold(tp, "Apple_Terminal") && (os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "") { return false, "Apple_Terminal over SSH" }
	if tp != "" { return true, tp }; if os.Getenv("WT_SESSION") != "" { return true, "Windows Terminal" }; if os.Getenv("KITTY_WINDOW_ID") != "" { return true, "kitty" }; if os.Getenv("TMUX") != "" { return true, "tmux" }; return true, "ANSI OSC 8 capable"
}
func DetectMultiplexer() (act string, inst []string) {
	act = "none"; switch { case os.Getenv("TMUX") != "": act = "tmux"; case os.Getenv("WEZTERM_PANE") != "" || strings.EqualFold(os.Getenv("TERM_PROGRAM"), "WezTerm"): act = "wezterm"; case os.Getenv("KITTY_WINDOW_ID") != "": act = "kitty"; case os.Getenv("ZELLIJ") != "" || os.Getenv("ZELLIJ_SESSION_NAME") != "": act = "zellij" }
	for _, c := range []string{"tmux", "wezterm", "kitty", "zellij"} { if p, e := exec.LookPath(c); e == nil && p != "" { inst = append(inst, c) } }; return act, inst
}
func extractBinaryFromRenderCmd(cmd string) string {
	cmd = strings.TrimSpace(cmd); if cmd == "" { return "" }
	if strings.HasPrefix(cmd, "cd . &&") { cmd = strings.TrimSpace(strings.TrimPrefix(cmd, "cd . &&")) }
	rb := cmd; for _, s := range []string{" render", " statusline"} { if strings.HasSuffix(rb, s) { rb = strings.TrimSpace(strings.TrimSuffix(rb, s)); break } }
	if len(rb) >= 2 && rb[0] == '\'' && rb[len(rb)-1] == '\'' { return strings.ReplaceAll(rb[1:len(rb)-1], `'\''`, `'`) }
	unDQ := func(s string) string { var b strings.Builder; for i := 0; i < len(s); i++ { if s[i] == '\\' && i+1 < len(s) && s[i+1] == '"' { b.WriteByte('"'); i++; continue }; b.WriteByte(s[i]) }; return b.String() }
	if len(rb) >= 2 && rb[0] == '"' && rb[len(rb)-1] == '"' { return unDQ(rb[1 : len(rb)-1]) }
	if strings.HasPrefix(cmd, "'") { var b strings.Builder; for i := 1; i < len(cmd); { if cmd[i] == '\'' { if strings.HasPrefix(cmd[i:], `'\''`) { b.WriteByte('\''); i += 4; continue }; return b.String() }; b.WriteByte(cmd[i]); i++ }; return b.String() }
	if strings.HasPrefix(cmd, `"`) { var b strings.Builder; for i := 1; i < len(cmd); i++ { if cmd[i] == '\\' && i+1 < len(cmd) && cmd[i+1] == '"' { b.WriteByte('"'); i++; continue }; if cmd[i] == '"' { return b.String() }; b.WriteByte(cmd[i]) }; return b.String() }
	if f := strings.Fields(rb); len(f) > 0 { return f[0] }; return ""
}

func SetupOSLinks(binPath string) (*LinksSetupReport, error) { return SetupOSLinksWithOptions(LinksSetupOptions{BinPath: binPath}) }
func SetupOSLinksWithOptions(opts LinksSetupOptions) (*LinksSetupReport, error) {
	bin, out, tos := ResolveBinaryPath(opts.BinPath), strings.TrimSpace(opts.OutputDir), strings.ToLower(strings.TrimSpace(opts.TargetOS))
	if out == "" { out = filepath.Join(core.DataDir(), "integrations") } else { out = filepath.Clean(core.ExpandHome(out)) }; if tos == "" { tos = runtime.GOOS }; if err := os.MkdirAll(out, 0o700); err != nil { return nil, err }
	escLua, escTmux, escXML := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace, strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`).Replace, strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;").Replace
	rep := &LinksSetupReport{BinaryPath: bin, IntegrationsDir: out, WezTermLuaPath: filepath.Join(out, "wezterm-hud.lua"), TmuxToggleScriptPath: filepath.Join(out, "tmux-dock-toggle.sh"), TmuxConfPath: filepath.Join(out, "tmux-hud.conf")}
	wf := func(p, s string, m os.FileMode) error { if err := core.WriteBytesAtomic(p, []byte(s), m); err != nil { return err }; rep.GeneratedFiles = append(rep.GeneratedFiles, p); return nil }
	wez := fmt.Sprintf("-- Antigravity HUD v%s\n-- dofile(\"%s\").apply_to_config(config)\nlocal wezterm = require(\"wezterm\")\nlocal M = { bin_path = \"%s\" }\nwezterm.on(\"open-uri\", function(w, p, uri)\n  if type(uri) == \"string\" and uri:find(\"^agy%%-hud://\") then wezterm.background_child_process({ M.bin_path, \"action\", uri }); return false end\nend)\nfunction M.apply_to_config(config)\n  config.hyperlink_rules = config.hyperlink_rules or wezterm.default_hyperlink_rules()\n  config.keys = config.keys or {}\n  table.insert(config.keys, { key = \"d\", mods = \"ALT\", action = wezterm.action_callback(function(w, p) p:split({ direction = \"Bottom\", size = 2, args = { M.bin_path, \"dock\" }, set_environment_variables = { AGY_PANE_ID = tostring(p:pane_id()) } }); p:activate() end) })\n  table.insert(config.keys, { key = \"h\", mods = \"ALT\", action = wezterm.action.SpawnCommandInNewTab({ args = { M.bin_path, \"dashboard\" } }) })\nend\nreturn M\n", core.Version, escLua(rep.WezTermLuaPath), escLua(bin))
	tsh := fmt.Sprintf("#!/bin/sh\nset -eu\nHUD_QUOTED_BIN=%s\nDOCK_OPEN=\"$(tmux show-options -wqv @agy_hud_dock_open 2>/dev/null || true)\"\nDOCK_PANE=\"$(tmux show-options -wqv @agy_hud_dock_pane 2>/dev/null || true)\"\nif [ \"$DOCK_OPEN\" = \"1\" ] && [ -n \"$DOCK_PANE\" ] && tmux list-panes -F '#{pane_id}' 2>/dev/null | grep -Fxq \"$DOCK_PANE\"; then\n  tmux kill-pane -t \"$DOCK_PANE\" 2>/dev/null || true; tmux set-option -w @agy_hud_dock_open 0; exit 0\nfi\nAGY_CALLER=\"$(tmux display-message -p '#{pane_id}')\"; AGY_CWD=\"$(tmux display-message -p '#{pane_current_path}')\"\nNEW_PANE=\"$(tmux split-window -v -d -l 2 -P -F '#{pane_id}' -c \"$AGY_CWD\" \"AGY_PANE_ID='$AGY_CALLER' $HUD_QUOTED_BIN dock\")\"\ntmux set-option -w @agy_hud_dock_pane \"$NEW_PANE\"; tmux set-option -w @agy_hud_dock_open 1\n", shellSingleQuote(shellSingleQuote(bin)))
	tcf := fmt.Sprintf("# Antigravity HUD v%s\n# source-file \"%s\"\nset -g mouse on\nset -gq allow-passthrough on\nset -ga terminal-features \",*:hyperlinks\"\nbind-key -n M-h display-popup -E -w 88%% -h 82%% -d \"#{pane_current_path}\" \"%s\"\nbind-key -n M-d run-shell \"%s\"\n", core.Version, escTmux(rep.TmuxConfPath), escTmux(shellSingleQuote(bin)+" dashboard"), escTmux(shellSingleQuote(rep.TmuxToggleScriptPath)))
	for _, f := range []struct{ p, s string; m os.FileMode }{{rep.WezTermLuaPath, wez, 0o644}, {rep.TmuxToggleScriptPath, tsh, 0o755}, {rep.TmuxConfPath, tcf, 0o644}} { if err := wf(f.p, f.s, f.m); err != nil { return nil, err } }
	if tos == "darwin" || tos == "all" {
		app, srcP, regP := filepath.Join(out, "AntigravityHUDHandler.app"), filepath.Join(out, "agy-hud-handler.m"), filepath.Join(out, "register-macos-handler.sh"); if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil { return nil, err }
		plist := "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n<plist version=\"1.0\"><dict><key>AntigravityHudBinaryPath</key><string>" + escXML(bin) + "</string><key>CFBundleDisplayName</key><string>Antigravity HUD URI Handler</string><key>CFBundleExecutable</key><string>agy-hud-handler</string><key>CFBundleIdentifier</key><string>com.antigravity-hud.url-handler</string><key>CFBundleInfoDictionaryVersion</key><string>6.0</string><key>CFBundleName</key><string>AntigravityHUDHandler</string><key>CFBundlePackageType</key><string>APPL</string><key>CFBundleShortVersionString</key><string>" + escXML(core.Version) + "</string><key>CFBundleVersion</key><string>1</string><key>LSBackgroundOnly</key><true/><key>LSUIElement</key><true/><key>CFBundleURLTypes</key><array><dict><key>CFBundleURLName</key><string>Antigravity HUD Action URI</string><key>CFBundleURLSchemes</key><array><string>agy-hud</string></array></dict></array></dict></plist>\n"
		objc := "#import <Cocoa/Cocoa.h>\n@interface HudAppDelegate : NSObject <NSApplicationDelegate>\n@property (nonatomic, assign) NSInteger inFlight;\n@end\n@implementation HudAppDelegate\n- (void)applicationWillFinishLaunching:(NSNotification *)n { (void)n; [NSApp setActivationPolicy:NSApplicationActivationPolicyProhibited]; }\n- (void)applicationDidFinishLaunching:(NSNotification *)n { (void)n; dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(600 * NSEC_PER_MSEC)), dispatch_get_main_queue(), ^{ if (self.inFlight == 0) [NSApp terminate:nil]; }); }\n- (void)application:(NSApplication *)app openURLs:(NSArray<NSURL *> *)urls {\n  id raw = [[NSBundle mainBundle] objectForInfoDictionaryKey:@\"AntigravityHudBinaryPath\"]; NSString *bp = [raw isKindOfClass:[NSString class]] ? (NSString *)raw : nil;\n  NSMutableArray<NSString *> *list = [NSMutableArray array]; for (NSURL *u in urls) { if ([u.absoluteString hasPrefix:@\"agy-hud://\"]) [list addObject:u.absoluteString]; }\n  if (bp.length == 0 || list.count == 0) { if (self.inFlight == 0) [app terminate:nil]; return; }\n  self.inFlight += (NSInteger)list.count; dispatch_queue_t q = dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0);\n  for (NSString *u in list) { dispatch_async(q, ^{ @autoreleasepool { NSTask *t = [[NSTask alloc] init]; t.executableURL = [NSURL fileURLWithPath:bp]; t.arguments = @[ @\"action\", u ]; NSFileHandle *nl = [NSFileHandle fileHandleWithNullDevice]; if (nl) { t.standardInput = nl; t.standardOutput = nl; t.standardError = nl; } dispatch_semaphore_t d = dispatch_semaphore_create(0); t.terminationHandler = ^(NSTask *x){ (void)x; dispatch_semaphore_signal(d); }; NSError *e = nil; if ([t launchAndReturnError:&e]) { if (dispatch_semaphore_wait(d, dispatch_time(DISPATCH_TIME_NOW, (int64_t)(3 * NSEC_PER_SEC))) != 0 && t.isRunning) [t terminate]; } }\n    dispatch_async(dispatch_get_main_queue(), ^{ if (--self.inFlight <= 0) { self.inFlight = 0; dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(150 * NSEC_PER_MSEC)), dispatch_get_main_queue(), ^{ if (self.inFlight == 0) [NSApp terminate:nil]; }); } }); }); }\n}\n@end\nint main(int argc, const char *argv[]) { (void)argc; (void)argv; @autoreleasepool { NSApplication *a = [NSApplication sharedApplication]; [a setActivationPolicy:NSApplicationActivationPolicyProhibited]; static HudAppDelegate *d = nil; d = [[HudAppDelegate alloc] init]; [a setDelegate:d]; [a run]; } return 0; }\n"
		regS := fmt.Sprintf("#!/bin/sh\nset -eu\nAPP_DIR=%s\nSRC_OBJC=%s\nCLANG_BIN=\"\"\nif [ -x /usr/bin/clang ]; then CLANG_BIN=/usr/bin/clang; elif command -v clang >/dev/null 2>&1; then CLANG_BIN=\"$(command -v clang)\"; fi\nif [ -n \"$CLANG_BIN\" ] && [ -f \"$SRC_OBJC\" ]; then\n  mkdir -p \"$APP_DIR/Contents/MacOS\"; \"$CLANG_BIN\" -O2 -framework Cocoa -fobjc-arc \"$SRC_OBJC\" -o \"$APP_DIR/Contents/MacOS/agy-hud-handler\"; chmod 0755 \"$APP_DIR/Contents/MacOS/agy-hud-handler\"\n  [ -x /usr/bin/codesign ] && /usr/bin/codesign --force --sign - \"$APP_DIR\" >/dev/null 2>&1 || true\nfi\nLS=/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister\n[ -x \"$LS\" ] && \"$LS\" -f \"$APP_DIR\"\n", shellSingleQuote(app), shellSingleQuote(srcP))
		for _, f := range []struct{ p, s string; m os.FileMode }{{filepath.Join(app, "Contents", "Info.plist"), plist, 0o644}, {filepath.Join(app, "Contents", "MacOS", "agy-hud-handler"), fmt.Sprintf("#!/bin/sh\nset -eu\n[ \"$#\" -gt 0 ] && exec %s action \"$1\" >/dev/null 2>&1\nexit 0\n", shellSingleQuote(bin)), 0o755}, {srcP, objc, 0o644}, {regP, regS, 0o755}} { if err := wf(f.p, f.s, f.m); err != nil { return nil, err } }; rep.MacOSAppBundleDir, rep.MacOSHandlerSrcPath, rep.MacOSRegisterPath = app, srcP, regP
	}
	if tos != "darwin" || tos == "all" {
		dp, regP := filepath.Join(out, "antigravity-hud-handler.desktop"), filepath.Join(out, "register-linux-handler.sh")
		desk := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=Antigravity HUD URI Handler\nComment=Silent handler for Antigravity HUD OSC 8 agy-hud:// action links\nExec=%s action \"%%u\"\nTerminal=false\nNoDisplay=true\nStartupNotify=false\nMimeType=x-scheme-handler/agy-hud;\n", escapeDesktopExecPath(bin))
		regS := fmt.Sprintf("#!/bin/sh\nset -eu\nAPPS_DIR=\"${XDG_DATA_HOME:-$HOME/.local/share}/applications\"\nmkdir -p \"$APPS_DIR\"; cp %s \"$APPS_DIR/antigravity-hud-handler.desktop\"\ncommand -v xdg-mime >/dev/null 2>&1 && xdg-mime default antigravity-hud-handler.desktop x-scheme-handler/agy-hud\ncommand -v update-desktop-database >/dev/null 2>&1 && update-desktop-database \"$APPS_DIR\" >/dev/null 2>&1 || true\n", shellSingleQuote(dp))
		for _, f := range []struct{ p, s string; m os.FileMode }{{dp, desk, 0o644}, {regP, regS, 0o755}} { if err := wf(f.p, f.s, f.m); err != nil { return nil, err } }; rep.LinuxDesktopPath, rep.LinuxRegisterPath = dp, regP
	}
	if opts.RegisterWithOS && os.Getenv("AGY_HUD_SKIP_OS_REGISTER") != "1" {
		ros := tos; if ros == "all" { ros = runtime.GOOS }; sp := ""; if ros == "darwin" { sp = rep.MacOSRegisterPath } else if ros == "linux" { sp = rep.LinuxRegisterPath }
		if sp != "" { c, cancel := context.WithTimeout(context.Background(), 15*time.Second); defer cancel(); if o, err := exec.CommandContext(c, "/bin/sh", sp).CombinedOutput(); err != nil { if m := strings.TrimSpace(string(o)); m != "" { rep.OSRegisterError = fmt.Sprintf("%v (%s)", err, m) } else { rep.OSRegisterError = err.Error() } } else { rep.OSRegistered = true } }
	}
	rep.Instructions = []string{fmt.Sprintf("tmux: add `source-file \"%s\"` to ~/.tmux.conf (Alt+d toggles dock, Alt+h opens popup dashboard)", escTmux(rep.TmuxConfPath)), fmt.Sprintf("WezTerm: load `dofile(\"%s\").apply_to_config(config)` in ~/.wezterm.lua", escLua(rep.WezTermLuaPath))}
	if tos == "darwin" && rep.MacOSRegisterPath != "" { if rep.OSRegistered { rep.Instructions = append(rep.Instructions, fmt.Sprintf("macOS OSC 8 agy-hud:// handler: compiled & registered (%s)", rep.MacOSAppBundleDir)) } else { rep.Instructions = append(rep.Instructions, fmt.Sprintf("macOS OSC 8 agy-hud:// handler: run `%s`", shellSingleQuote(rep.MacOSRegisterPath))) } } else if rep.LinuxRegisterPath != "" { if rep.OSRegistered { rep.Instructions = append(rep.Instructions, "Linux OSC 8 agy-hud:// handler: registered via xdg-mime") } else { rep.Instructions = append(rep.Instructions, fmt.Sprintf("Linux OSC 8 agy-hud:// handler: run `%s`", shellSingleQuote(rep.LinuxRegisterPath))) } }
	return rep, nil
}
func escapeDesktopExecPath(p string) string { ep := strings.ReplaceAll(p, "%", "%%"); if !strings.ContainsAny(p, freedesktopReservedChars) { return ep }; return `"` + strings.ReplaceAll(strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`").Replace(ep), `\`, `\\`) + `"` }
