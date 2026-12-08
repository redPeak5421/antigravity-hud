package installer

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/updater"
)

func setupHermeticEnv(t *testing.T) (appDir, geminiCfgDir, dataDir string) {
	t.Helper()
	base := t.TempDir()
	appDir = filepath.Join(base, "antigravity-cli")
	geminiCfgDir = filepath.Join(base, "gemini-config")
	dataDir = filepath.Join(base, "plugin-data")

	t.Setenv("HOME", base)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", appDir)
	t.Setenv("AGY_GEMINI_CONFIG_DIR", geminiCfgDir)
	t.Setenv("AGY_HUD_DATA_DIR", dataDir)
	t.Setenv("PLUGIN_DATA", dataDir)
	t.Setenv("PLUGIN_ROOT", "")
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("AGY_HUD_SKIP_OS_REGISTER", "1")
	return appDir, geminiCfgDir, dataDir
}

func TestInstallFreshSettingsAndDefaultConfig(t *testing.T) {
	_, geminiCfgDir, _ := setupHermeticEnv(t)

	// Simulate an installed plugin binary in ~/.gemini/config/plugins/antigravity-hud/bin/antigravity-hud
	pluginBin := filepath.Join(geminiCfgDir, "plugins", core.PluginName, "bin", binaryFilename())
	if err := os.MkdirAll(filepath.Dir(pluginBin), 0o755); err != nil {
		t.Fatalf("mkdir plugin bin: %v", err)
	}
	if err := os.WriteFile(pluginBin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write plugin bin: %v", err)
	}

	rep, err := Install(InstallOptions{
		Padding:          1,
		StackWithDefault: true,
		Preset:           core.PresetFull,
		Theme:            "grok-neon",
	})
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}

	if rep.BinaryPath != pluginBin {
		t.Errorf("expected BinaryPath %q, got %q", pluginBin, rep.BinaryPath)
	}
	if !rep.ConfigCreated {
		t.Errorf("expected ConfigCreated=true on first install")
	}
	if rep.AlreadyInstalled {
		t.Errorf("expected AlreadyInstalled=false on first install")
	}

	// Verify 0600 permissions on settings.json
	if runtime.GOOS != "windows" {
		info, err := os.Stat(rep.SettingsPath)
		if err != nil {
			t.Fatalf("stat settings.json: %v", err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Errorf("expected settings.json mode 0600, got %04o", got)
		}
	}

	// Verify settings.json contents
	var gotSettings map[string]any
	if err := core.ReadJSONSafe(rep.SettingsPath, &gotSettings); err != nil {
		t.Fatalf("read settings.json: %v", err)
	}
	if gotSettings["$schema"] != defaultSettingsSchema {
		t.Errorf("expected default $schema, got %v", gotSettings["$schema"])
	}
	sl, ok := gotSettings["statusLine"].(map[string]any)
	if !ok {
		t.Fatalf("expected statusLine object in settings.json")
	}
	if sl["type"] != "command" {
		t.Errorf("expected type=command, got %v", sl["type"])
	}
	if sl["enabled"] != true {
		t.Errorf("expected enabled=true, got %v", sl["enabled"])
	}
	if sl["stack_with_default"] != true {
		t.Errorf("expected stack_with_default=true, got %v", sl["stack_with_default"])
	}
	if sl["padding"] != float64(1) {
		t.Errorf("expected padding=1, got %v", sl["padding"])
	}

	// Verify initialized config.json
	var gotCfg core.Config
	if err := core.ReadJSONSafe(rep.ConfigPath, &gotCfg); err != nil {
		t.Fatalf("read config.json: %v", err)
	}
	if gotCfg.Preset != core.PresetFull {
		t.Errorf("expected initial preset full, got %q", gotCfg.Preset)
	}
	if gotCfg.Theme != "grok-neon" {
		t.Errorf("expected initial theme grok-neon, got %q", gotCfg.Theme)
	}
}

func TestInstallPreservesUnknownKeysBOMBackupAndIdempotency(t *testing.T) {
	appDir, _, _ := setupHermeticEnv(t)
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatalf("mkdir appDir: %v", err)
	}

	settingsPath := core.SettingsJSONPath()
	// Pre-populate settings.json with UTF-8 BOM, 0644 permissions, unknown nested keys,
	// high-precision integer IDs, and a pre-existing custom non-HUD statusLine!
	rawInitial := "\xEF\xBB\xBF" + `{
  "$schema": "https://antigravity.google/schemas/v1/settings.json",
  "altScreenMode": "always",
  "copyOnSelect": true,
  "largeSnowflakeId": 9007199254740993,
  "experimentalFlags": ["fast-diff", "osc8"],
  "customNested": {
    "vimKeymap": "jj",
    "maxConcurrency": 8
  },
  "statusLine": {
    "type": "command",
    "command": "/usr/local/bin/legacy-bar --minimal",
    "padding": 2,
    "enabled": true
  }
}`
	if err := os.WriteFile(settingsPath, []byte(rawInitial), 0o644); err != nil {
		t.Fatalf("write initial settings.json: %v", err)
	}

	binWithSpace := filepath.Join(t.TempDir(), "My Tools", "antigravity-hud")
	if err := os.MkdirAll(filepath.Dir(binWithSpace), 0o755); err != nil {
		t.Fatalf("mkdir custom bin: %v", err)
	}
	if err := os.WriteFile(binWithSpace, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write custom bin: %v", err)
	}

	rep1, err := Install(InstallOptions{
		BinPath: binWithSpace,
		Padding: 0,
	})
	if err != nil {
		t.Fatalf("first Install failed: %v", err)
	}

	if !rep1.BackedUpPrevious {
		t.Fatalf("expected BackedUpPrevious=true")
	}
	if rep1.PreviousCommand != "/usr/local/bin/legacy-bar --minimal" {
		t.Errorf("unexpected PreviousCommand: %q", rep1.PreviousCommand)
	}
	if rep1.PreservedKeysCount != 6 {
		t.Errorf("expected 6 preserved non-statusLine keys, got %d", rep1.PreservedKeysCount)
	}
	if !strings.Contains(rep1.Command, "render") || !strings.Contains(rep1.Command, "'") && runtime.GOOS != "windows" {
		t.Errorf("expected shell-quoted render command for path with space, got %q", rep1.Command)
	}

	// Verify permissions were tightened from 0644 -> 0600
	if runtime.GOOS != "windows" {
		info, err := os.Stat(settingsPath)
		if err != nil {
			t.Fatalf("stat settings.json: %v", err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Errorf("expected tightened mode 0600, got %04o", got)
		}
	}

	// Verify exact preservation of all unknown keys including 64-bit integer precision!
	afterBytes, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read written settings.json: %v", err)
	}
	if !strings.Contains(string(afterBytes), "9007199254740993") {
		t.Errorf("expected exact 64-bit integer 9007199254740993 preserved without float64 loss, got:\n%s", string(afterBytes))
	}

	var parsed map[string]any
	if err := json.Unmarshal(afterBytes, &parsed); err != nil {
		t.Fatalf("unmarshal written settings.json: %v", err)
	}
	if parsed["altScreenMode"] != "always" || parsed["copyOnSelect"] != true {
		t.Errorf("unknown top-level keys lost: %#v", parsed)
	}
	nested, ok := parsed["customNested"].(map[string]any)
	if !ok || nested["vimKeymap"] != "jj" {
		t.Errorf("unknown nested object lost: %#v", parsed["customNested"])
	}

	// Customize config.json and run Install a second time to verify idempotency:
	// 1. AlreadyInstalled=true
	// 2. Existing user config.json is NOT overwritten
	// 3. Original non-HUD backup is NOT overwritten!
	userCfg := core.DefaultConfig()
	userCfg.Theme = "catppuccin"
	if err := core.WriteJSONAtomic(rep1.ConfigPath, userCfg); err != nil {
		t.Fatalf("write custom config.json: %v", err)
	}

	rep2, err := Install(InstallOptions{
		BinPath: binWithSpace,
		Theme:   "nord", // Should NOT clobber existing user config.json
	})
	if err != nil {
		t.Fatalf("second Install failed: %v", err)
	}
	if !rep2.AlreadyInstalled {
		t.Errorf("expected AlreadyInstalled=true on idempotent re-run")
	}
	if rep2.ConfigCreated {
		t.Errorf("expected ConfigCreated=false when config.json already exists")
	}

	var checkCfg core.Config
	if err := core.ReadJSONSafe(rep2.ConfigPath, &checkCfg); err != nil {
		t.Fatalf("read config.json after second install: %v", err)
	}
	if checkCfg.Theme != "catppuccin" {
		t.Errorf("expected existing user theme 'catppuccin' preserved, got %q", checkCfg.Theme)
	}

	// Now test Uninstall(restorePrevious=true): must restore `/usr/local/bin/legacy-bar --minimal`
	// while keeping all 6 unknown keys intact!
	unRep, err := Uninstall(true)
	if err != nil {
		t.Fatalf("Uninstall(true) failed: %v", err)
	}
	if !unRep.WasInstalled || !unRep.RestoredPrevious {
		t.Fatalf("expected WasInstalled=true and RestoredPrevious=true, got %+v", unRep)
	}
	if unRep.RestoredCommand != "/usr/local/bin/legacy-bar --minimal" {
		t.Errorf("expected restored command '/usr/local/bin/legacy-bar --minimal', got %q", unRep.RestoredCommand)
	}

	var restoredMap map[string]any
	if err := core.ReadJSONSafe(settingsPath, &restoredMap); err != nil {
		t.Fatalf("read settings.json after restore: %v", err)
	}
	slMap, ok := restoredMap["statusLine"].(map[string]any)
	if !ok || slMap["command"] != "/usr/local/bin/legacy-bar --minimal" {
		t.Errorf("expected legacy statusLine restored in settings.json, got %#v", restoredMap["statusLine"])
	}
	if restoredMap["altScreenMode"] != "always" {
		t.Errorf("expected unknown keys preserved after Uninstall, got %#v", restoredMap)
	}
}

func TestUninstallCleanDeleteAndForeignStatusLineSafety(t *testing.T) {
	setupHermeticEnv(t)

	binPath := filepath.Join(t.TempDir(), "antigravity-hud")
	_ = os.WriteFile(binPath, []byte("#!/bin/sh\n"), 0o755)

	if _, err := Install(InstallOptions{BinPath: binPath}); err != nil {
		t.Fatalf("Install: %v", err)
	}

	// Uninstall with restorePrevious=false removes statusLine key completely.
	unRep, err := Uninstall(false)
	if err != nil {
		t.Fatalf("Uninstall(false): %v", err)
	}
	if !unRep.WasInstalled || unRep.RestoredPrevious {
		t.Errorf("unexpected Uninstall report: %+v", unRep)
	}

	var settings map[string]any
	if err := core.ReadJSONSafe(core.SettingsJSONPath(), &settings); err != nil {
		t.Fatalf("read settings.json: %v", err)
	}
	if _, exists := settings["statusLine"]; exists {
		t.Errorf("expected statusLine deleted on clean Uninstall(false), got %#v", settings["statusLine"])
	}

	// Write a foreign statusLine and verify Uninstall does NOT delete it!
	settings["statusLine"] = map[string]any{
		"type":    "command",
		"command": "other-custom-bar",
	}
	if err := core.WriteJSONAtomic(core.SettingsJSONPath(), settings); err != nil {
		t.Fatalf("write foreign statusLine: %v", err)
	}

	foreignRep, err := Uninstall(false)
	if err != nil {
		t.Fatalf("Uninstall on foreign statusLine: %v", err)
	}
	if foreignRep.WasInstalled {
		t.Errorf("expected WasInstalled=false when foreign statusLine is active")
	}

	var afterForeign map[string]any
	_ = core.ReadJSONSafe(core.SettingsJSONPath(), &afterForeign)
	if sl, ok := afterForeign["statusLine"].(map[string]any); !ok || sl["command"] != "other-custom-bar" {
		t.Errorf("foreign statusLine was modified! got %#v", afterForeign["statusLine"])
	}
}

func TestInstallRejectsMalformedSettingsJSONSafely(t *testing.T) {
	appDir, _, _ := setupHermeticEnv(t)
	_ = os.MkdirAll(appDir, 0o755)

	invalidCases := []struct {
		name string
		raw  string
	}{
		{name: "syntax_error", raw: `{"altScreenMode": "always", broken_json`},
		{name: "literal_null", raw: `null`},
		{name: "json_array", raw: `["not", "an", "object"]`},
		{name: "trailing_garbage", raw: `{"altScreenMode": "always"} <<<<<<< HEAD`},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(core.SettingsJSONPath(), []byte(tc.raw), 0o600); err != nil {
				t.Fatalf("write %s: %v", tc.name, err)
			}
			if _, err := Install(InstallOptions{}); err == nil {
				t.Fatalf("expected error on %s (%q), got nil", tc.name, tc.raw)
			}
			got, _ := os.ReadFile(core.SettingsJSONPath())
			if string(got) != tc.raw {
				t.Errorf("expected %s settings.json left untouched for user recovery", tc.name)
			}
		})
	}
}

func TestDoctorHandlesQuotedPathsWithSpacesAndApostrophes(t *testing.T) {
	setupHermeticEnv(t)

	trickyBin := filepath.Join(t.TempDir(), "O'Neil's Tools (1)", binaryFilename())
	if err := os.MkdirAll(filepath.Dir(trickyBin), 0o755); err != nil {
		t.Fatalf("mkdir trickyBin: %v", err)
	}
	if err := os.WriteFile(trickyBin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write trickyBin: %v", err)
	}

	if _, err := Install(InstallOptions{BinPath: trickyBin}); err != nil {
		t.Fatalf("Install trickyBin: %v", err)
	}

	rep, err := Doctor()
	if err != nil {
		t.Fatalf("Doctor trickyBin: %v", err)
	}
	if !rep.StatusLineWired || !rep.StatusLineEnabled {
		t.Fatalf("expected StatusLineWired & StatusLineEnabled true, got %+v", rep)
	}
	for _, c := range rep.Checks {
		if c.ID == "settings_statusline" && c.Status != CheckOK {
			t.Errorf("expected settings_statusline CheckOK for apostrophe+space binary path, got %+v", c)
		}
	}
}

func TestDoctorAndFormatReport(t *testing.T) {
	_, geminiCfgDir, _ := setupHermeticEnv(t)

	// Uninstalled state with NO_COLOR=1
	t.Setenv("NO_COLOR", "1")
	t.Setenv("TERM", "dumb")
	t.Setenv("TMUX", "")
	t.Setenv("WEZTERM_PANE", "")
	t.Setenv("KITTY_WINDOW_ID", "")

	rep1, err := Doctor()
	if err != nil {
		t.Fatalf("Doctor (uninstalled): %v", err)
	}
	if !rep1.Healthy {
		t.Errorf("expected Healthy=true (warnings only, zero hard failures) before install, got checks: %+v", rep1.Checks)
	}
	if rep1.StatusLineWired {
		t.Errorf("expected StatusLineWired=false before install")
	}
	if rep1.ColorTier != "none" {
		t.Errorf("expected ColorTier=none under NO_COLOR, got %q", rep1.ColorTier)
	}
	if rep1.OSC8Supported {
		t.Errorf("expected OSC8Supported=false under NO_COLOR/dumb")
	}

	// Now simulate TrueColor + tmux + installed plugin bundle + wired settings.json
	os.Unsetenv("NO_COLOR")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("TERM_PROGRAM", "WezTerm")
	t.Setenv("TMUX", "/tmp/tmux-501/default,1234,0")

	pluginDir := filepath.Join(geminiCfgDir, "plugins", core.PluginName)
	pluginBin := filepath.Join(pluginDir, "bin", binaryFilename())
	_ = os.MkdirAll(filepath.Dir(pluginBin), 0o755)
	_ = os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(`{"name":"antigravity-hud"}`), 0o644)
	_ = os.WriteFile(pluginBin, []byte("#!/bin/sh\nexit 0\n"), 0o755)

	if _, err := Install(InstallOptions{}); err != nil {
		t.Fatalf("Install before Doctor: %v", err)
	}

	rep2, err := Doctor()
	if err != nil {
		t.Fatalf("Doctor (installed): %v", err)
	}
	if !rep2.Healthy {
		t.Errorf("expected Healthy=true, got %+v", rep2.Checks)
	}
	if !rep2.StatusLineWired || !rep2.StatusLineEnabled {
		t.Errorf("expected StatusLineWired=true and StatusLineEnabled=true")
	}
	if !rep2.PluginInstalled {
		t.Errorf("expected PluginInstalled=true")
	}
	if !rep2.DataDirWritable {
		t.Errorf("expected DataDirWritable=true")
	}
	if rep2.ColorTier != "TrueColor" {
		t.Errorf("expected ColorTier=TrueColor, got %q", rep2.ColorTier)
	}
	if !rep2.OSC8Supported {
		t.Errorf("expected OSC8Supported=true")
	}
	if rep2.Multiplexer != "tmux" || !rep2.DockSupported {
		t.Errorf("expected Multiplexer=tmux and DockSupported=true, got mux=%q dock=%v", rep2.Multiplexer, rep2.DockSupported)
	}

	formatted := FormatDoctorReport(rep2)
	for _, needle := range []string{
		"Antigravity HUD v" + core.Version,
		"settings.json statusLine",
		"TrueColor",
		"Companion Dock Support",
	} {
		if !strings.Contains(formatted, needle) {
			t.Errorf("FormatDoctorReport missing %q:\n%s", needle, formatted)
		}
	}

	// Nil safety
	if out := FormatDoctorReport(nil); !strings.Contains(out, "no report") {
		t.Errorf("unexpected FormatDoctorReport(nil): %q", out)
	}
}

func TestCapabilityEdgeCases(t *testing.T) {
	setupHermeticEnv(t)
	os.Unsetenv("NO_COLOR")

	// Apple_Terminal over SSH disables OSC 8 and picks 256-color tier.
	t.Setenv("COLORTERM", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "Apple_Terminal")
	t.Setenv("SSH_CONNECTION", "10.0.0.1 55112 10.0.0.2 22")
	t.Setenv("KITTY_WINDOW_ID", "")
	t.Setenv("WT_SESSION", "")

	if tier := DetectColorTier(); tier != "256" {
		t.Errorf("expected 256 color tier for Apple_Terminal, got %q", tier)
	}
	if ok, _ := DetectOSC8Support(); ok {
		t.Errorf("expected OSC 8 disabled for Apple_Terminal over SSH")
	}

	// GNU screen without tmux disables OSC 8.
	t.Setenv("TERM", "screen-256color")
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("TMUX", "")
	if ok, _ := DetectOSC8Support(); ok {
		t.Errorf("expected OSC 8 disabled in plain GNU screen")
	}
}

func TestSetupOSLinksGeneratesAllIntegrations(t *testing.T) {
	setupHermeticEnv(t)

	binPath := "/Users/example/.gemini/config/plugins/antigravity-hud/bin/antigravity-hud"

	// Test default SetupOSLinks(binPath)
	rep, err := SetupOSLinks(binPath)
	if err != nil {
		t.Fatalf("SetupOSLinks failed: %v", err)
	}
	if len(rep.GeneratedFiles) < 4 {
		t.Errorf("expected at least 4 generated integration files, got %d: %v", len(rep.GeneratedFiles), rep.GeneratedFiles)
	}

	// Verify WezTerm Lua snippet
	wezBytes, err := os.ReadFile(rep.WezTermLuaPath)
	if err != nil {
		t.Fatalf("read wezterm-hud.lua: %v", err)
	}
	wezStr := string(wezBytes)
	if !strings.Contains(wezStr, "open-uri") || !strings.Contains(wezStr, "agy%-hud://") || !strings.Contains(wezStr, binPath) {
		t.Errorf("wezterm-hud.lua missing expected URI handler content:\n%s", wezStr)
	}

	// Verify tmux snippet (Alt+h dashboard popup & Alt+d dock toggle helper script)
	tmuxBytes, err := os.ReadFile(rep.TmuxConfPath)
	if err != nil {
		t.Fatalf("read tmux-hud.conf: %v", err)
	}
	tmuxStr := string(tmuxBytes)
	for _, needle := range []string{"M-h", "display-popup", "dashboard", "M-d", "run-shell", "tmux-dock-toggle.sh"} {
		if !strings.Contains(tmuxStr, needle) {
			t.Errorf("tmux-hud.conf missing %q:\n%s", needle, tmuxStr)
		}
	}
	toggleBytes, err := os.ReadFile(rep.TmuxToggleScriptPath)
	if err != nil {
		t.Fatalf("read tmux-dock-toggle.sh: %v", err)
	}
	toggleStr := string(toggleBytes)
	for _, needle := range []string{"AGY_PANE_ID", "dock", "split-window"} {
		if !strings.Contains(toggleStr, needle) {
			t.Errorf("tmux-dock-toggle.sh missing %q:\n%s", needle, toggleStr)
		}
	}

	// Also verify cross-platform "all" mode with tricky characters (spaces, apostrophes,
	// parentheses, %, and $) in BOTH BinPath and OutputDir, plus `/bin/sh -n` syntax check!
	trickyOutDir := filepath.Join(t.TempDir(), "Out Dir '1' (100%)")
	trickyBinPath := filepath.Join(t.TempDir(), "O'Neil's $HOME Tools (100%)", "antigravity-hud")
	repAll, err := SetupOSLinksWithOptions(LinksSetupOptions{
		BinPath:   trickyBinPath,
		OutputDir: trickyOutDir,
		TargetOS:  "all",
	})
	if err != nil {
		t.Fatalf("SetupOSLinksWithOptions(all) failed: %v", err)
	}

	// Header comments must reflect custom OutputDir paths
	customWez, _ := os.ReadFile(repAll.WezTermLuaPath)
	if !strings.Contains(string(customWez), escapeLuaString(repAll.WezTermLuaPath)) {
		t.Errorf("wezterm-hud.lua header did not reference actual OutputDir path %q", repAll.WezTermLuaPath)
	}
	customTmux, _ := os.ReadFile(repAll.TmuxConfPath)
	if !strings.Contains(string(customTmux), escapeTmuxDoubleQuoted(repAll.TmuxConfPath)) {
		t.Errorf("tmux-hud.conf header did not reference actual OutputDir path %q", repAll.TmuxConfPath)
	}

	plistBytes, err := os.ReadFile(filepath.Join(repAll.MacOSAppBundleDir, "Contents", "Info.plist"))
	if err != nil {
		t.Fatalf("read macOS Info.plist: %v", err)
	}
	plistStr := string(plistBytes)
	for _, needle := range []string{
		"<key>AntigravityHudBinaryPath</key>",
		"<string>" + xmlEscape(trickyBinPath) + "</string>",
		"<key>LSUIElement</key>",
		"<key>LSBackgroundOnly</key>",
		"<string>com.antigravity-hud.url-handler</string>",
		"<string>agy-hud</string>",
	} {
		if !strings.Contains(plistStr, needle) {
			t.Errorf("macOS Info.plist missing %q:\n%s", needle, plistStr)
		}
	}

	if repAll.MacOSHandlerSrcPath == "" {
		t.Fatalf("expected MacOSHandlerSrcPath populated")
	}
	objcBytes, err := os.ReadFile(repAll.MacOSHandlerSrcPath)
	if err != nil {
		t.Fatalf("read agy-hud-handler.m: %v", err)
	}
	objcStr := string(objcBytes)
	for _, needle := range []string{
		"HudAppDelegate",
		"NSApplicationActivationPolicyProhibited",
		"AntigravityHudBinaryPath",
		"openURLs:",
		"inFlight",
		"NSTask",
		"QOS_CLASS_USER_INITIATED",
	} {
		if !strings.Contains(objcStr, needle) {
			t.Errorf("agy-hud-handler.m missing %q:\n%s", needle, objcStr)
		}
	}

	macRegBytes, err := os.ReadFile(repAll.MacOSRegisterPath)
	if err != nil {
		t.Fatalf("read register-macos-handler.sh: %v", err)
	}
	macRegStr := string(macRegBytes)
	for _, needle := range []string{
		"/usr/bin/clang",
		"-O2 -framework Cocoa -fobjc-arc",
		`"$APP_DIR/Contents/MacOS/agy-hud-handler"`,
		"codesign",
		`"$LSREGISTER" -f "$APP_DIR"`,
	} {
		if !strings.Contains(macRegStr, needle) {
			t.Errorf("register-macos-handler.sh missing %q:\n%s", needle, macRegStr)
		}
	}
	if strings.Contains(macRegStr, "osacompile") {
		t.Errorf("register-macos-handler.sh should not use AppleScript osacompile anymore:\n%s", macRegStr)
	}

	desktopBytes, err := os.ReadFile(repAll.LinuxDesktopPath)
	if err != nil {
		t.Fatalf("read Linux .desktop file: %v", err)
	}
	desktopStr := string(desktopBytes)
	for _, needle := range []string{
		"MimeType=x-scheme-handler/agy-hud;",
		"NoDisplay=true",
		`action "%u"`,
		"100%%",
		`\\$HOME`,
	} {
		if !strings.Contains(desktopStr, needle) {
			t.Errorf("Linux .desktop file missing %q:\n%s", needle, desktopStr)
		}
	}

	// Validate POSIX shell syntax (`sh -n`) on every generated shell script!
	if runtime.GOOS != "windows" {
		scripts := []string{
			repAll.TmuxToggleScriptPath,
			filepath.Join(repAll.MacOSAppBundleDir, "Contents", "MacOS", "agy-hud-handler"),
			repAll.MacOSRegisterPath,
			repAll.LinuxRegisterPath,
		}
		for _, sc := range scripts {
			if out, err := exec.Command("/bin/sh", "-n", sc).CombinedOutput(); err != nil {
				t.Errorf("/bin/sh -n failed on %s: %v\n%s", sc, err, string(out))
			}
		}
	}

	// On macOS with /usr/bin/clang installed, compile agy-hud-handler.m into a temp binary!
	if runtime.GOOS == "darwin" {
		if _, err := os.Stat("/usr/bin/clang"); err == nil {
			outBin := filepath.Join(t.TempDir(), "agy-hud-handler")
			cmd := exec.Command("/usr/bin/clang", "-O2", "-framework", "Cocoa", "-fobjc-arc", "-Wall", "-Wextra", repAll.MacOSHandlerSrcPath, "-o", outBin)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("clang compile of agy-hud-handler.m failed: %v\n%s", err, string(out))
			}
			if info, err := os.Stat(outBin); err != nil || info.Size() == 0 {
				t.Fatalf("expected compiled Cocoa handler binary at %s, err=%v", outBin, err)
			}
		}
	}
}

func TestInstallUpgradesLegacyConfigRemovesStaleClipboardAndManagesZshHook(t *testing.T) {
	setupHermeticEnv(t)

	binPath := filepath.Join(t.TempDir(), "My Tools", "antigravity-hud")
	if err := os.MkdirAll(filepath.Dir(binPath), 0o755); err != nil {
		t.Fatalf("mkdir fake bin: %v", err)
	}
	if err := os.WriteFile(binPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write fake bin: %v", err)
	}

	// Seed legacy config.json with OSC 8 + unpasted clipboard/screenshot probing enabled
	cfgPath := core.PrimaryUserConfigPath()
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	legacyCfg := `{
  "preset": "compact",
  "theme": "nord",
  "osc8Links": true,
  "osc8Actions": true,
  "display": {
    "showClipboard": true,
    "showRecentScreenshots": true,
    "showCost": false
  },
  "customBigInt": 9007199254740993
}`
	if err := os.WriteFile(cfgPath, []byte(legacyCfg), 0o600); err != nil {
		t.Fatalf("write legacy config.json: %v", err)
	}

	// Seed a stale clipboard.json cache file that Install MUST remove
	if err := os.MkdirAll(core.CacheDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(core.ClipboardCachePath(), []byte(`{"has_image":true}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// Pre-populate hermetic $HOME/.zshrc with existing user config (no HUD block yet).
	zshrcPath := filepath.Join(core.HomeDir(), ".zshrc")
	origZshrc := "export PATH=\"$HOME/.local/bin:$PATH\"\nalias ll='ls -la'\n"
	if err := os.WriteFile(zshrcPath, []byte(origZshrc), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Default Install(InstallOptions{}) installs pure-Go PTY agy() wrapper in ~/.zshrc
	//    and upgrades BOTH osc8Links and osc8Actions to false!
	rep, err := Install(InstallOptions{
		BinPath:    binPath,
		SetupLinks: true,
	})
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}
	if rep.ConfigCreated {
		t.Errorf("expected ConfigCreated=false when config.json already existed")
	}
	if rep.LinksReport == nil {
		t.Fatalf("expected non-nil LinksReport")
	}
	if rep.ShellHookPath != zshrcPath || !rep.ShellHookUpdated || rep.ShellHookRemoved {
		t.Fatalf("expected default Install to install agy() shell hook, got path=%q updated=%v removed=%v",
			rep.ShellHookPath, rep.ShellHookUpdated, rep.ShellHookRemoved)
	}

	// Stale clipboard.json must be removed on Install!
	if _, statErr := os.Stat(core.ClipboardCachePath()); !os.IsNotExist(statErr) {
		t.Fatalf("expected stale ClipboardCachePath removed on Install, statErr=%v", statErr)
	}

	rawAfter, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read upgraded config.json: %v", err)
	}
	if !strings.Contains(string(rawAfter), "9007199254740993") {
		t.Errorf("expected customBigInt preserved without precision loss, got:\n%s", string(rawAfter))
	}

	var parsed map[string]any
	if err := json.Unmarshal(rawAfter, &parsed); err != nil {
		t.Fatalf("unmarshal upgraded config.json: %v", err)
	}
	if parsed["osc8Links"] != false || parsed["osc8Actions"] != false {
		t.Errorf("expected osc8Links=false and osc8Actions=false after upgrade, got links=%#v actions=%#v", parsed["osc8Links"], parsed["osc8Actions"])
	}
	disp, ok := parsed["display"].(map[string]any)
	if !ok {
		t.Fatalf("expected display object preserved, got %#v", parsed["display"])
	}
	if disp["showClipboard"] != false || disp["showRecentScreenshots"] != false {
		t.Errorf("expected showClipboard/showRecentScreenshots upgraded to false, got %#v", disp)
	}
	if disp["showCost"] != false {
		t.Errorf("expected existing user display.showCost=false preserved, got %#v", disp["showCost"])
	}
	if parsed["preset"] != "compact" || parsed["theme"] != "nord" {
		t.Errorf("expected existing preset/theme preserved, got preset=%v theme=%v", parsed["preset"], parsed["theme"])
	}

	zshBytes, err := os.ReadFile(zshrcPath)
	if err != nil {
		t.Fatal(err)
	}
	zshStr := string(zshBytes)
	for _, needle := range []string{
		origZshrc,
		shellHookStartMarker,
		"unalias agy 2>/dev/null || true",
		"agy() {",
		"AGY_HUD_NO_WRAP",
		"AGY_HUD_PTY_ACTIVE",
		"AGY_HUD_DOCK_ACTIVE",
		"command agy",
		binPath,
		`wrap "$@"`,
		shellHookEndMarker,
	} {
		if !strings.Contains(zshStr, needle) {
			t.Errorf(".zshrc missing %q:\n%s", needle, zshStr)
		}
	}
	if runtime.GOOS != "windows" {
		if zshBin, zErr := exec.LookPath("zsh"); zErr == nil {
			if out, synErr := exec.Command(zshBin, "-n", zshrcPath).CombinedOutput(); synErr != nil {
				t.Fatalf("zsh -n syntax check failed on generated .zshrc hook: %v\n%s", synErr, string(out))
			}
		}
	}

	// Second default Install with same BinPath must be idempotent (ShellHookUpdated == false, 1 marker block).
	rep2, err := Install(InstallOptions{BinPath: binPath})
	if err != nil {
		t.Fatalf("second default Install failed: %v", err)
	}
	if rep2.ShellHookUpdated || rep2.ShellHookRemoved {
		t.Errorf("expected ShellHookUpdated=false ShellHookRemoved=false on idempotent re-install, got %+v", rep2)
	}
	zshAfter2, _ := os.ReadFile(zshrcPath)
	if strings.Count(string(zshAfter2), shellHookStartMarker) != 1 {
		t.Fatalf("expected exactly 1 shell hook block, got:\n%s", string(zshAfter2))
	}

	// Third default Install with new BinPath updates the block in place cleanly (still 1 marker block).
	binPath2 := filepath.Join(t.TempDir(), "antigravity-hud-v2")
	_ = os.WriteFile(binPath2, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	rep3, err := Install(InstallOptions{BinPath: binPath2})
	if err != nil || !rep3.ShellHookUpdated || rep3.ShellHookRemoved {
		t.Fatalf("expected ShellHookUpdated=true ShellHookRemoved=false when BinPath changes, rep=%+v err=%v", rep3, err)
	}
	zshAfter3, _ := os.ReadFile(zshrcPath)
	if strings.Count(string(zshAfter3), shellHookStartMarker) != 1 || !strings.Contains(string(zshAfter3), binPath2) {
		t.Fatalf("expected updated single block referencing %q, got:\n%s", binPath2, string(zshAfter3))
	}

	// 2. Explicit opt-out Install(ShellHook: &falseVal) strips the marked block cleanly
	//    while preserving surrounding user lines!
	beforeUser := "export PATH=\"$HOME/.local/bin:$PATH\"\nexport EDITOR=nvim\n"
	afterUser := "alias ll='ls -la'\nexport CUSTOM_FLAG=1\n"
	wrappedZshrc := beforeUser + "\n" + renderZshShellHookBlock(binPath) + "\n\n" + afterUser
	if err := os.WriteFile(zshrcPath, []byte(wrappedZshrc), 0o644); err != nil {
		t.Fatal(err)
	}

	falseVal := false
	repClean, err := Install(InstallOptions{BinPath: binPath, ShellHook: &falseVal})
	if err != nil {
		t.Fatalf("opt-out Install shell hook removal failed: %v", err)
	}
	if repClean.ShellHookPath != zshrcPath || !repClean.ShellHookRemoved || !repClean.ShellHookUpdated {
		t.Fatalf("expected ShellHookPath=%q ShellHookRemoved=true ShellHookUpdated=true, got %+v", zshrcPath, repClean)
	}
	cleanedBytes, err := os.ReadFile(zshrcPath)
	if err != nil {
		t.Fatal(err)
	}
	cleanedStr := string(cleanedBytes)
	if strings.Contains(cleanedStr, shellHookStartMarker) || strings.Contains(cleanedStr, shellHookEndMarker) || strings.Contains(cleanedStr, "agy()") {
		t.Fatalf("expected shell hook block completely removed, got:\n%s", cleanedStr)
	}
	for _, userLine := range []string{
		`export PATH="$HOME/.local/bin:$PATH"`,
		"export EDITOR=nvim",
		"alias ll='ls -la'",
		"export CUSTOM_FLAG=1",
	} {
		if !strings.Contains(cleanedStr, userLine) {
			t.Errorf("shell hook removal lost surrounding user line %q; got:\n%s", userLine, cleanedStr)
		}
	}

	// Subsequent opt-out Install after removal is a clean no-op for .zshrc.
	repClean2, err := Install(InstallOptions{BinPath: binPath, ShellHook: &falseVal})
	if err != nil {
		t.Fatalf("second opt-out Install failed: %v", err)
	}
	if repClean2.ShellHookPath != "" || repClean2.ShellHookRemoved || repClean2.ShellHookUpdated {
		t.Fatalf("expected no-op on already-clean .zshrc, got %+v", repClean2)
	}

	// 3. Re-install default shell hook and verify Uninstall removes it cleanly preserving origZshrc!
	if err := os.WriteFile(zshrcPath, []byte(origZshrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(InstallOptions{BinPath: binPath}); err != nil {
		t.Fatalf("re-install before Uninstall failed: %v", err)
	}
	unRep, err := Uninstall(false)
	if err != nil {
		t.Fatalf("Uninstall failed: %v", err)
	}
	if !unRep.ShellHookRemoved || unRep.ShellHookPath != zshrcPath {
		t.Fatalf("expected ShellHookRemoved=true path=%q, got %+v", zshrcPath, unRep)
	}
	zshFinal, _ := os.ReadFile(zshrcPath)
	if strings.Contains(string(zshFinal), shellHookStartMarker) || strings.Contains(string(zshFinal), "agy()") {
		t.Fatalf("expected shell hook removed from .zshrc, got:\n%s", string(zshFinal))
	}
	if strings.TrimSpace(string(zshFinal)) != strings.TrimSpace(origZshrc) {
		t.Fatalf("expected original .zshrc preserved after Uninstall:\ngot:  %q\nwant: %q", string(zshFinal), origZshrc)
	}

	// Respect AGY_HUD_SKIP_SHELL_RC=1.
	t.Setenv("AGY_HUD_SKIP_SHELL_RC", "1")
	repSkip, err := Install(InstallOptions{BinPath: binPath})
	if err != nil {
		t.Fatalf("Install with AGY_HUD_SKIP_SHELL_RC=1 failed: %v", err)
	}
	if repSkip.ShellHookPath != "" || repSkip.ShellHookUpdated || repSkip.ShellHookRemoved {
		t.Fatalf("expected shell hook skipped under AGY_HUD_SKIP_SHELL_RC=1, got %+v", repSkip)
	}
}

func TestInstallResetsStuckZenSessionStatesAndPreservesOthers(t *testing.T) {
	setupHermeticEnv(t)
	t.Setenv("AGY_HUD_SKIP_SHELL_RC", "1")

	binPath := filepath.Join(t.TempDir(), "antigravity-hud")
	if err := os.WriteFile(binPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(core.SessionStateDir(), 0o700); err != nil {
		t.Fatal(err)
	}

	// 1. Stuck "zen" session UI state + matching snapshot cache -> MUST reset ActivePreset to "".
	zenUI := core.SessionUIState{
		ConversationID: "conv-stuck-zen",
		ActivePreset:   core.PresetZen,
		ActiveTheme:    "nord",
		OpenDrawer:     core.DrawerQuota,
	}
	if err := core.WriteJSONAtomic(core.SessionStatePath("conv-stuck-zen"), zenUI); err != nil {
		t.Fatal(err)
	}
	zenSnap := core.HudSnapshot{
		ConversationID: "conv-stuck-zen",
		Config:         core.PresetConfig(core.PresetZen),
		UI:             zenUI,
	}
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath("conv-stuck-zen"), zenSnap); err != nil {
		t.Fatal(err)
	}

	// 2. Non-zen session states ("full", "compact") -> MUST remain untouched!
	if err := core.WriteJSONAtomic(core.SessionStatePath("conv-full"), core.SessionUIState{
		ConversationID: "conv-full",
		ActivePreset:   core.PresetFull,
	}); err != nil {
		t.Fatal(err)
	}
	if err := core.WriteJSONAtomic(core.SessionStatePath("conv-compact"), core.SessionUIState{
		ConversationID: "conv-compact",
		ActivePreset:   core.PresetCompact,
	}); err != nil {
		t.Fatal(err)
	}

	// 3. Auxiliary state files & corrupt JSON -> MUST be skipped cleanly without failing Install!
	if err := core.WriteJSONAtomic(core.LatestSessionPointerPath(), core.LatestSessionPointer{
		ConversationID: "conv-stuck-zen",
	}); err != nil {
		t.Fatal(err)
	}
	if err := core.WriteJSONAtomic(core.WrapSessionPointerPath("wrap-1"), core.LatestSessionPointer{
		ConversationID: "conv-stuck-zen",
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(core.SessionStateDir(), "corrupt.json"), []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Install(InstallOptions{BinPath: binPath}); err != nil {
		t.Fatalf("Install failed: %v", err)
	}

	var gotZenUI core.SessionUIState
	if err := core.ReadJSONSafe(core.SessionStatePath("conv-stuck-zen"), &gotZenUI); err != nil {
		t.Fatalf("read reset zen session state: %v", err)
	}
	if gotZenUI.ActivePreset != "" {
		t.Fatalf("expected stuck zen ActivePreset cleared to \"\", got %q", gotZenUI.ActivePreset)
	}
	if gotZenUI.ActiveTheme != "nord" || gotZenUI.OpenDrawer != core.DrawerQuota {
		t.Fatalf("expected non-preset UI fields preserved, got %+v", gotZenUI)
	}
	if gotZenUI.UpdatedAt.IsZero() {
		t.Fatalf("expected UpdatedAt stamped when resetting stuck zen session")
	}

	var gotZenSnap core.HudSnapshot
	if err := core.ReadJSONSafe(core.SnapshotCachePath("conv-stuck-zen"), &gotZenSnap); err != nil {
		t.Fatalf("read reset zen snapshot: %v", err)
	}
	if gotZenSnap.UI.ActivePreset != "" {
		t.Fatalf("expected snapshot UI.ActivePreset cleared to \"\", got %q", gotZenSnap.UI.ActivePreset)
	}
	if gotZenSnap.Config.Preset != core.PresetStandard {
		t.Fatalf("expected snapshot Config.Preset restored to standard, got %q", gotZenSnap.Config.Preset)
	}

	var gotFull core.SessionUIState
	if err := core.ReadJSONSafe(core.SessionStatePath("conv-full"), &gotFull); err != nil {
		t.Fatal(err)
	}
	if gotFull.ActivePreset != core.PresetFull {
		t.Fatalf("expected conv-full untouched (full), got %q", gotFull.ActivePreset)
	}

	var gotCompact core.SessionUIState
	if err := core.ReadJSONSafe(core.SessionStatePath("conv-compact"), &gotCompact); err != nil {
		t.Fatal(err)
	}
	if gotCompact.ActivePreset != core.PresetCompact {
		t.Fatalf("expected conv-compact untouched (compact), got %q", gotCompact.ActivePreset)
	}

	var gotLatest core.LatestSessionPointer
	if err := core.ReadJSONSafe(core.LatestSessionPointerPath(), &gotLatest); err != nil || gotLatest.ConversationID != "conv-stuck-zen" {
		t.Fatalf("expected latest.json untouched, got %+v err=%v", gotLatest, err)
	}
}

func TestDoctorHandlesBootstrapLauncherNativeAndNonExecutableBinary(t *testing.T) {
	_, geminiCfgDir, dataDir := setupHermeticEnv(t)
	t.Setenv("AGY_HUD_SKIP_SHELL_RC", "1")

	pluginDir := filepath.Join(geminiCfgDir, "plugins", core.PluginName)
	pluginBin := filepath.Join(pluginDir, "bin", binaryFilename())
	if err := os.MkdirAll(filepath.Dir(pluginBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Executable POSIX bootstrap launcher -> CheckOK + PluginBinaryMode=="bootstrap",
	//    and reports cached native binary detail when present.
	if err := os.WriteFile(pluginBin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(InstallOptions{}); err != nil {
		t.Fatalf("Install with bootstrap launcher failed: %v", err)
	}

	cachedBin := filepath.Join(dataDir, "bin", core.PluginName+"-v0.1.0-"+runtime.GOOS+"-"+runtime.GOARCH)
	if err := os.MkdirAll(filepath.Dir(cachedBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cachedBin, []byte{0xCF, 0xFA, 0xED, 0xFE, 0x00, 0x00}, 0o755); err != nil {
		t.Fatal(err)
	}

	repBoot, err := Doctor()
	if err != nil {
		t.Fatalf("Doctor (bootstrap): %v", err)
	}
	if !repBoot.Healthy || !repBoot.PluginInstalled || !repBoot.StatusLineWired {
		t.Fatalf("expected healthy installed bootstrap doctor report, got %+v", repBoot)
	}
	if repBoot.PluginBinaryMode != "bootstrap" {
		t.Errorf("expected PluginBinaryMode=bootstrap, got %q", repBoot.PluginBinaryMode)
	}
	foundPlugOK, foundSLOK := false, false
	for _, c := range repBoot.Checks {
		if c.ID == "plugin_install" {
			foundPlugOK = c.Status == CheckOK && strings.Contains(c.Summary, "bootstrap launcher") && strings.Contains(c.Detail, cachedBin)
		}
		if c.ID == "settings_statusline" {
			foundSLOK = c.Status == CheckOK && strings.Contains(c.Summary, "bootstrap launcher")
		}
	}
	if !foundPlugOK || !foundSLOK {
		t.Errorf("expected CheckOK bootstrap diagnostics, checks=%+v", repBoot.Checks)
	}

	// 2. Hydrated native binary (non-#! magic bytes) -> CheckOK + PluginBinaryMode=="native".
	if err := os.WriteFile(pluginBin, []byte{0x7F, 'E', 'L', 'F', 0x02, 0x01}, 0o755); err != nil {
		t.Fatal(err)
	}
	repNative, err := Doctor()
	if err != nil {
		t.Fatalf("Doctor (native): %v", err)
	}
	if repNative.PluginBinaryMode != "native" {
		t.Errorf("expected PluginBinaryMode=native, got %q", repNative.PluginBinaryMode)
	}
	for _, c := range repNative.Checks {
		if c.ID == "plugin_install" && (c.Status != CheckOK || !strings.Contains(c.Summary, "native binary")) {
			t.Errorf("expected CheckOK native plugin_install, got %+v", c)
		}
		if c.ID == "settings_statusline" && c.Status != CheckOK {
			t.Errorf("expected CheckOK native settings_statusline, got %+v", c)
		}
	}

	// 3. Non-executable file on Unix -> CheckWarn for both plugin_install and settings_statusline.
	if runtime.GOOS != "windows" {
		if err := os.Chmod(pluginBin, 0o644); err != nil {
			t.Fatal(err)
		}
		repNoExec, err := Doctor()
		if err != nil {
			t.Fatalf("Doctor (non-exec): %v", err)
		}
		if repNoExec.PluginBinaryMode != "not_executable" {
			t.Errorf("expected PluginBinaryMode=not_executable, got %q", repNoExec.PluginBinaryMode)
		}
		for _, c := range repNoExec.Checks {
			if (c.ID == "plugin_install" || c.ID == "settings_statusline") && c.Status != CheckWarn {
				t.Errorf("expected CheckWarn for non-executable %s, got %+v", c.ID, c)
			}
		}
	}
}

func TestDoctorPassivelySurfacesCachedUpdateStatus(t *testing.T) {
	_, geminiCfgDir, _ := setupHermeticEnv(t)
	origVer := core.Version
	core.Version = "0.1.0"
	t.Cleanup(func() { core.Version = origVer })

	pluginDir := filepath.Join(geminiCfgDir, "plugins", core.PluginName)
	pluginBin := filepath.Join(pluginDir, "bin", binaryFilename())
	_ = os.MkdirAll(filepath.Dir(pluginBin), 0o755)
	_ = os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644)
	_ = os.WriteFile(pluginBin, []byte("#!/bin/sh\nexit 0\n"), 0o755)

	findUpdateCheck := func(rep *DoctorReport) *DoctorCheck {
		for i := range rep.Checks {
			if rep.Checks[i].ID == "update_status" {
				return &rep.Checks[i]
			}
		}
		return nil
	}

	// 1. Missing update-check.json -> CheckInfo mentioning `antigravity-hud update`, zero network calls.
	repNone, err := Doctor()
	if err != nil {
		t.Fatalf("Doctor (no cache): %v", err)
	}
	cNone := findUpdateCheck(repNone)
	if cNone == nil || cNone.Status != CheckInfo || !strings.Contains(cNone.Summary, "antigravity-hud update") {
		t.Fatalf("expected CheckInfo update_status mentioning antigravity-hud update, got %+v", cNone)
	}
	if repNone.UpdateAvailable {
		t.Errorf("expected UpdateAvailable=false with no cache")
	}

	// 2. Cached newer release (0.2.0 > 0.1.0) -> CheckWarn + UpdateAvailable=true + Remediation mentions `antigravity-hud update`.
	if err := updater.WriteUpdateCheckCache("", updater.UpdateCheckCache{
		CheckedAt:       time.Now().UTC().Add(-5 * time.Minute),
		Repo:            updater.DefaultRepo,
		Source:          "release",
		CurrentVersion:  "0.1.0",
		PluginVersion:   "0.1.0",
		LatestVersion:   "0.2.0",
		ReleaseURL:      "https://github.com/redpeak5421/antigravity-hud/releases/tag/v0.2.0",
		UpdateAvailable: true,
	}); err != nil {
		t.Fatalf("write update cache: %v", err)
	}

	repAvail, err := Doctor()
	if err != nil {
		t.Fatalf("Doctor (update available): %v", err)
	}
	if !repAvail.Healthy || !repAvail.UpdateAvailable || repAvail.LatestVersion != "0.2.0" {
		t.Fatalf("expected Healthy=true UpdateAvailable=true LatestVersion=0.2.0, got %+v", repAvail)
	}
	cAvail := findUpdateCheck(repAvail)
	if cAvail == nil || cAvail.Status != CheckWarn || !strings.Contains(cAvail.Remediation, "antigravity-hud update") {
		t.Fatalf("expected CheckWarn with remediation mentioning antigravity-hud update, got %+v", cAvail)
	}
	if formatted := FormatDoctorReport(repAvail); !strings.Contains(formatted, "antigravity-hud update") || !strings.Contains(formatted, "0.2.0") {
		t.Fatalf("FormatDoctorReport missing cached update hint:\n%s", formatted)
	}

	// 3. Cached up-to-date release (0.1.0 == 0.1.0) -> CheckOK + UpdateAvailable=false.
	if err := updater.WriteUpdateCheckCache("", updater.UpdateCheckCache{
		CheckedAt:       time.Now().UTC(),
		Repo:            updater.DefaultRepo,
		Source:          "release",
		CurrentVersion:  "0.1.0",
		PluginVersion:   "0.1.0",
		LatestVersion:   "0.1.0",
		UpdateAvailable: false,
	}); err != nil {
		t.Fatalf("write up-to-date cache: %v", err)
	}
	repOK, err := Doctor()
	if err != nil {
		t.Fatalf("Doctor (up to date): %v", err)
	}
	cOK := findUpdateCheck(repOK)
	if cOK == nil || cOK.Status != CheckOK || repOK.UpdateAvailable {
		t.Fatalf("expected CheckOK up-to-date update_status, got check=%+v avail=%v", cOK, repOK.UpdateAvailable)
	}

	// 4. Cached no-releases-yet -> CheckInfo mentioning `antigravity-hud update --main`.
	if err := updater.WriteUpdateCheckCache("", updater.UpdateCheckCache{
		CheckedAt:     time.Now().UTC(),
		Repo:          updater.DefaultRepo,
		Source:        "main",
		LatestVersion: "0.1.0",
		NoReleasesYet: true,
	}); err != nil {
		t.Fatalf("write no-releases cache: %v", err)
	}
	repNoRel, err := Doctor()
	if err != nil {
		t.Fatalf("Doctor (no releases): %v", err)
	}
	cNoRel := findUpdateCheck(repNoRel)
	if cNoRel == nil || cNoRel.Status != CheckInfo || !strings.Contains(cNoRel.Detail, "antigravity-hud update --main") {
		t.Fatalf("expected CheckInfo no-releases update_status, got %+v", cNoRel)
	}
}
