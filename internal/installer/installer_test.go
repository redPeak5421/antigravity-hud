package installer

import (
	"os"; "os/exec"; "path/filepath"; "runtime"; "strings"; "testing"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/updater"
)

func TestInstallerDoctorAndLinks(t *testing.T) {
	home := t.TempDir(); agyDir := filepath.Join(home, ".gemini", "antigravity-cli"); cfgDir := filepath.Join(home, ".gemini", "config"); dataDir := filepath.Join(cfgDir, "plugin_data", core.PluginName)
	for _, kv := range [][2]string{{"HOME", home}, {"ANTIGRAVITY_APP_DATA_DIR", agyDir}, {"AGY_GEMINI_CONFIG_DIR", cfgDir}, {"AGY_HUD_DATA_DIR", dataDir}, {"PLUGIN_DATA", dataDir}, {"PLUGIN_ROOT", ""}, {"AGY_HUD_CONFIG", ""}, {"AGY_HUD_SKIP_SHELL_RC", ""}, {"AGY_HUD_SKIP_OS_REGISTER", "1"}, {"NO_COLOR", ""}, {"TERM", "xterm-256color"}, {"COLORTERM", "truecolor"}, {"TERM_PROGRAM", "WezTerm"}, {"TMUX", ""}} { t.Setenv(kv[0], kv[1]) }; _ = os.Unsetenv("NO_COLOR")
	bin := filepath.Join(home, "my's bin", "antigravity-hud"); _ = os.MkdirAll(filepath.Dir(bin), 0o755); _ = os.WriteFile(bin, []byte("#!/bin/sh\necho ok\n"), 0o755)
	_ = os.MkdirAll(agyDir, 0o700); sp := core.SettingsJSONPath()
	_ = os.WriteFile(sp, []byte("\xEF\xBB\xBF"+`{"bigInt":9007199254740993,"statusLine":{"type":"command","command":"/usr/local/bin/other-hud","padding":2}}`), 0o600)
	_ = os.MkdirAll(core.SessionStateDir(), 0o700); _ = os.WriteFile(core.ClipboardCachePath(), []byte("stale"), 0o600)
	_ = core.WriteJSONAtomic(core.PrimaryUserConfigPath(), map[string]any{"osc8Links": true, "osc8Actions": true, "display": map[string]any{"showClipboard": true, "showRecentScreenshots": true}})
	_ = core.WriteJSONAtomic(filepath.Join(core.SessionStateDir(), "s1.json"), core.SessionUIState{ConversationID: "s1", ActivePreset: core.PresetZen})
	_ = core.WriteJSONCompactAtomic(core.SnapshotCachePath("s1"), core.HudSnapshot{UI: core.SessionUIState{ConversationID: "s1", ActivePreset: core.PresetZen}, Config: core.ApplyPreset(core.DefaultConfig(), core.PresetZen)})

	rep, err := Install(InstallOptions{BinPath: bin, Padding: 1, SetupLinks: true})
	if err != nil || !rep.BackedUpPrevious || rep.PreservedKeysCount != 1 || !rep.ShellHookUpdated || rep.LinksReport == nil { t.Fatalf("install: %+v %v", rep, err) }
	if raw, _ := os.ReadFile(sp); !strings.Contains(string(raw), "9007199254740993") { t.Fatalf("lost int64 precision: %s", raw) }
	if _, err := os.Stat(core.ClipboardCachePath()); err == nil { t.Error("clipboard cache not removed") }
	var ui core.SessionUIState; _ = core.ReadJSONSafe(filepath.Join(core.SessionStateDir(), "s1.json"), &ui); if ui.ActivePreset == core.PresetZen { t.Error("zen state not reset") }
	var sn core.HudSnapshot; _ = core.ReadJSONSafe(core.SnapshotCachePath("s1"), &sn); if sn.UI.ActivePreset == core.PresetZen || sn.Config.Preset == core.PresetZen { t.Error("zen snapshot not reset") }
	if zraw, _ := os.ReadFile(filepath.Join(home, ".zshrc")); !strings.Contains(string(zraw), shellHookStartMarker) || !strings.Contains(string(zraw), "uninstalled.marker") || strings.Contains(string(zraw), bin) { t.Fatalf("dynamic zshrc hook invalid: %s", zraw) }
	if rep2, e2 := Install(InstallOptions{BinPath: bin}); e2 != nil || !rep2.AlreadyInstalled || rep2.ShellHookUpdated { t.Fatalf("idempotent install: %+v %v", rep2, e2) }
	noHook := false; if rep3, e3 := Install(InstallOptions{BinPath: bin, ShellHook: &noHook}); e3 != nil || !rep3.ShellHookRemoved { t.Fatalf("remove hook: %+v %v", rep3, e3) }

	plugDir := core.PluginInstallDir(); _ = os.MkdirAll(filepath.Join(plugDir, "bin"), 0o755); _ = os.WriteFile(filepath.Join(plugDir, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644); _ = os.WriteFile(filepath.Join(plugDir, "bin", binaryFilename()), []byte("ELF"), 0o755)
	_ = updater.WriteUpdateCheckCache("", updater.UpdateCheckCache{CheckedAt: time.Now().UTC(), Repo: updater.DefaultRepo, LatestVersion: "9.9.9", ReleaseURL: "https://example.invalid/v9.9.9"})
	doc, err := Doctor(); if err != nil || !doc.Healthy || !doc.StatusLineWired || !doc.PluginInstalled || doc.PluginBinaryMode != "native" || !doc.UpdateAvailable || doc.ColorTier != "TrueColor" || !doc.OSC8Supported { t.Fatalf("doctor: %+v %v", doc, err) }
	if f := FormatDoctorReport(doc); !strings.Contains(f, "Updates (cached)") || !strings.Contains(f, "9.9.9") { t.Fatalf("format doctor: %s", f) }
	if extractBinaryFromRenderCmd(formatRenderCommand(bin)) != bin { t.Fatalf("extract quoted cmd: %s", extractBinaryFromRenderCmd(formatRenderCommand(bin))) }
	if out, err := exec.Command("sh", "-n", rep.LinksReport.TmuxToggleScriptPath).CombinedOutput(); err != nil { t.Fatalf("tmux sh -n: %v %s", err, out) }
	if lr, err := SetupOSLinksWithOptions(LinksSetupOptions{BinPath: `/opt/my "app"$100%/hud`, TargetOS: "all"}); err != nil || !strings.Contains(escapeDesktopExecPath(`/opt/a "b"$1%`), `%%`) || lr.LinuxDesktopPath == "" { t.Fatalf("links all: %+v %v", lr, err) }
	if runtime.GOOS == "darwin" { if cb, err := exec.LookPath("clang"); err == nil && rep.LinksReport.MacOSHandlerSrcPath != "" { if out, err := exec.Command(cb, "-O2", "-framework", "Cocoa", "-fobjc-arc", "-Wall", "-Wextra", "-Werror", rep.LinksReport.MacOSHandlerSrcPath, "-o", filepath.Join(t.TempDir(), "h")).CombinedOutput(); err != nil { t.Fatalf("clang objc: %v %s", err, out) } } }

	if un, err := Uninstall(true); err != nil || !un.WasInstalled || !un.RestoredPrevious || un.RestoredCommand != "/usr/local/bin/other-hud" { t.Fatalf("uninstall restore: %+v %v", un, err) }
	if un2, err := Uninstall(false); err != nil || un2.WasInstalled { t.Fatalf("foreign statusLine clobbered: %+v %v", un2, err) }
	for _, bad := range []string{"[]", `{"a":1}{"b":2}`, "null", "{bad"} { _ = os.WriteFile(sp, []byte(bad), 0o600); if _, _, err := readJSONMapPreserveNumbers(sp); err == nil { t.Errorf("want JSON err for %q", bad) } }
	t.Setenv("NO_COLOR", "1"); if DetectColorTier() != "none" { t.Error("NO_COLOR tier") }; if ok, _ := DetectOSC8Support(); ok { t.Error("NO_COLOR osc8") }
	t.Setenv("TMUX", "/tmp/tmux-1"); if m, _ := DetectMultiplexer(); m != "tmux" { t.Fatalf("mux=%s", m) }
}

func TestZeroTouchAutoInstallSymlinkMarkerAndDynamicShell(t *testing.T) {
	home := t.TempDir(); agyDir, cfgDir := filepath.Join(home, ".gemini", "antigravity-cli"), filepath.Join(home, ".gemini", "config"); dataDir, plugDir, linkDir := filepath.Join(cfgDir, "plugin_data", core.PluginName), filepath.Join(cfgDir, "plugins", core.PluginName), filepath.Join(home, "custom-bin")
	for _, d := range []string{filepath.Join(plugDir, "bin"), linkDir} { _ = os.MkdirAll(d, 0o755) }
	for _, kv := range [][2]string{{"HOME", home}, {"ANTIGRAVITY_APP_DATA_DIR", agyDir}, {"AGY_GEMINI_CONFIG_DIR", cfgDir}, {"AGY_HUD_DATA_DIR", dataDir}, {"PLUGIN_DATA", dataDir}, {"PLUGIN_ROOT", ""}, {"AGY_HUD_AUTO_INSTALL", ""}, {"AGY_HUD_BIN_LINK_DIR", linkDir}, {"AGY_HUD_SKIP_SHELL_RC", ""}, {"AGY_HUD_SKIP_OS_REGISTER", "1"}} { t.Setenv(kv[0], kv[1]) }
	plugBin, plugJSON := filepath.Join(plugDir, "bin", binaryFilename()), filepath.Join(plugDir, "plugin.json"); _ = os.WriteFile(plugJSON, []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644); _ = os.WriteFile(plugBin, []byte("#!/bin/sh\necho ok\n"), 0o755)
	if ShouldAutoInstall() { t.Fatal("test bin must not auto-install") }; t.Setenv("AGY_HUD_AUTO_INSTALL", "1"); if !ShouldAutoInstall() { t.Fatal("AUTO_INSTALL=1") }; t.Setenv("AGY_HUD_AUTO_INSTALL", "0"); t.Setenv("PLUGIN_ROOT", plugDir); if ShouldAutoInstall() { t.Fatal("AUTO_INSTALL=0") }; t.Setenv("AGY_HUD_AUTO_INSTALL", ""); if !ShouldAutoInstall() { t.Fatal("PLUGIN_ROOT") }
	nonHud := filepath.Join(linkDir, binaryFilename()); _ = os.WriteFile(nonHud, []byte("keep-me"), 0o755)
	if lp, chg, err := ManagePathSymlink(plugBin, false); err != nil || chg || lp != "" { t.Fatalf("clobbered file: %q %v %v", lp, chg, err) }
	if _, chg, _ := ManagePathSymlink("", true); chg { t.Fatal("removed file") }; if raw, _ := os.ReadFile(nonHud); string(raw) != "keep-me" { t.Fatal("file altered") }; _ = os.Remove(nonHud)
	if chg, err := EnsureInstalled(); err != nil || !chg { t.Fatalf("first EnsureInstalled: %v %v", chg, err) }
	if chg, err := EnsureInstalled(); err != nil || chg { t.Fatalf("in-proc fast path: %v %v", chg, err) }; autoInstallCache.Store(nil); if chg, err := EnsureInstalled(); err != nil || chg { t.Fatalf("stamp fast path: %v %v", chg, err) }
	// Level-2 stamp fast-path when agy normalizes settings.json mtime without changing statusLine.command.
	if stTouch := time.Now().Add(2 * time.Second); os.Chtimes(core.SettingsJSONPath(), stTouch, stTouch) == nil {
		autoInstallCache.Store(nil)
		if chg, err := EnsureInstalled(); err != nil || chg { t.Fatalf("level-2 mtime fast path: %v %v", chg, err) }
	}
	// One-time v3 upgrade migration: disables legacy osc8Links/osc8Actions, removes legacy AntigravityHUDHandler.app, and never auto-creates it.
	legacyApp := filepath.Join(core.DataDir(), "integrations", "AntigravityHUDHandler.app", "Contents", "MacOS", "agy-hud-handler")
	_ = os.MkdirAll(filepath.Dir(legacyApp), 0o755); _ = os.WriteFile(legacyApp, []byte("#!/bin/sh\n"), 0o755)
	_ = core.WriteJSONAtomic(core.PrimaryUserConfigPath(), map[string]any{"theme": "nord", "osc8Links": true, "osc8Actions": true})
	_ = core.WriteBytesAtomic(AutoInstallStampPath(), []byte("v2\n0.5.4\n"+plugBin+"\n1\n\n\n\n"), 0o600); autoInstallCache.Store(nil)
	if chg, err := EnsureInstalled(); err != nil || !chg { t.Fatalf("v3 migration: %v %v", chg, err) }
	if rawC, _ := os.ReadFile(core.PrimaryUserConfigPath()); !strings.Contains(string(rawC), `"osc8Links": false`) || !strings.Contains(string(rawC), `"osc8Actions": false`) || !strings.Contains(string(rawC), `"theme": "nord"`) { t.Fatalf("v3 osc8 migration failed: %s", rawC) }
	if IsOSLinkHandlerInstalled() { t.Fatalf("v3 migration must remove legacy OS link handler and never auto-create it") }
	origVer := core.Version; core.Version = "9.9.9-upgrade"; t.Cleanup(func() { core.Version = origVer }); autoInstallCache.Store(nil)
	if _, err := EnsureInstalled(); err != nil { t.Fatalf("upgrade stamp refresh: %v", err) }
	if rawS, _ := os.ReadFile(AutoInstallStampPath()); !strings.Contains(string(rawS), "9.9.9-upgrade") || !strings.HasPrefix(string(rawS), "v3\n") { t.Fatalf("stamp not refreshed for version upgrade: %s", rawS) }
	core.Version = origVer; autoInstallCache.Store(nil)
	if raw, _ := os.ReadFile(core.SettingsJSONPath()); !strings.Contains(string(raw), plugBin) || !isRegularFile(core.PrimaryUserConfigPath()) { t.Fatalf("settings/config: %s", raw) }
	if runtime.GOOS != "windows" { if tgt, e := os.Readlink(nonHud); e != nil || tgt != plugBin { t.Fatalf("symlink: %q %v", tgt, e) } }
	if zraw, _ := os.ReadFile(filepath.Join(home, ".zshrc")); !strings.Contains(string(zraw), "_hud_bin") || !strings.Contains(string(zraw), "uninstalled.marker") || !strings.Contains(string(zraw), "_AGY_HUD_ORIG_FN") || strings.Contains(string(zraw), plugBin) { t.Fatalf("zshrc not dynamic: %s", zraw) }
	if zb, err := exec.LookPath("zsh"); err == nil { if out, e := exec.Command(zb, "-n", filepath.Join(home, ".zshrc")).CombinedOutput(); e != nil { t.Fatalf("zsh -n: %v %s", e, out) } }
	if un, err := Uninstall(false); err != nil || !un.WasInstalled || (runtime.GOOS != "windows" && !un.BinLinkRemoved) || !isRegularFile(UninstalledMarkerPath()) || !IsUninstalled() { t.Fatalf("uninstall: %+v %v", un, err) }
	if chg, err := EnsureInstalled(); err != nil || chg { t.Fatalf("must stay uninstalled: %v %v", chg, err) }
	fut := time.Now().Add(3 * time.Second); _ = os.Chtimes(plugJSON, fut, fut); if chg, err := EnsureInstalled(); err != nil || !chg || isRegularFile(UninstalledMarkerPath()) { t.Fatalf("re-install via newer plugin.json: %v %v", chg, err) }
	pathBin := filepath.Join(home, "my-path-bin"); _ = os.MkdirAll(pathBin, 0o755); t.Setenv("AGY_HUD_BIN_LINK_DIR", ""); t.Setenv("PATH", pathBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if runtime.GOOS != "windows" { if lp, chg, err := ManagePathSymlink(plugBin, false); err != nil || !chg || filepath.Dir(lp) != pathBin { t.Fatalf("PATH dir pick: %q %v %v", lp, chg, err) } }
}

func TestMultiShellHooksAndWindowsPathShim(t *testing.T) {
	home := t.TempDir(); cfgDir := filepath.Join(home, ".gemini", "config")
	for _, kv := range [][2]string{{"HOME", home}, {"AGY_GEMINI_CONFIG_DIR", cfgDir}, {"ZDOTDIR", ""}, {"XDG_CONFIG_HOME", ""}, {"SHELL", "/bin/zsh"}, {"AGY_HUD_SKIP_SHELL_RC", ""}} { t.Setenv(kv[0], kv[1]) }

	// 1. bash (~/.bashrc + existing ~/.bash_profile) & fish (only when ~/.config/fish exists or SHELL ends with /fish).
	bp := filepath.Join(home, ".bash_profile"); _ = os.WriteFile(bp, []byte("# user bash profile\n"), 0o644)
	fishFile := filepath.Join(home, ".config", "fish", "conf.d", core.PluginName+".fish")
	if _, chg, err := manageAllShellHooks(false, "linux"); err != nil || !chg { t.Fatalf("linux install hooks: %v %v", chg, err) }
	if _, err := os.Stat(fishFile); !os.IsNotExist(err) { t.Fatalf("fish hook must not be created when ~/.config/fish absent and SHELL!=fish") }
	for _, p := range []string{filepath.Join(home, ".bashrc"), bp} {
		raw, err := os.ReadFile(p); if err != nil { t.Fatalf("read %s: %v", p, err) }
		s := string(raw)
		if !strings.Contains(s, shellHookStartMarker) || !strings.Contains(s, "agy()") || strings.Contains(s, "$+functions[agy]") || strings.Contains(s, "typeset -g") { t.Fatalf("invalid bash hook in %s: %s", p, s) }
		if bb, err := exec.LookPath("bash"); err == nil { if out, e := exec.Command(bb, "-n", p).CombinedOutput(); e != nil { t.Fatalf("bash -n %s: %v %s", p, e, out) } }
	}
	// Idempotent re-apply must report no change.
	if _, chg, err := manageAllShellHooks(false, "linux"); err != nil || chg { t.Fatalf("expected idempotent bash/zsh hooks: %v %v", chg, err) }

	// Enable fish via SHELL=/usr/bin/fish (and test fish dir detection).
	t.Setenv("SHELL", "/usr/bin/fish")
	if _, chg, err := manageAllShellHooks(false, "linux"); err != nil || !chg { t.Fatalf("fish install hook: %v %v", chg, err) }
	fraw, err := os.ReadFile(fishFile); if err != nil || !strings.Contains(string(fraw), "function agy --wraps=agy") || !strings.Contains(string(fraw), "uninstalled.marker") { t.Fatalf("fish hook invalid: %v %s", err, fraw) }
	if fb, err := exec.LookPath("fish"); err == nil { if out, e := exec.Command(fb, "-n", fishFile).CombinedOutput(); e != nil { t.Fatalf("fish -n: %v %s", e, out) } }
	if _, chg, err := manageAllShellHooks(false, "linux"); err != nil || chg { t.Fatalf("expected idempotent fish hook: %v %v", chg, err) }

	// Clean removal restores user ~/.bash_profile content and removes standalone antigravity-hud.fish.
	if _, chg, err := manageAllShellHooks(true, "linux"); err != nil || !chg { t.Fatalf("remove unix hooks: %v %v", chg, err) }
	if raw, _ := os.ReadFile(bp); strings.TrimSpace(string(raw)) != "# user bash profile" || strings.Contains(string(raw), shellHookStartMarker) { t.Fatalf("bash_profile not cleanly restored: %q", raw) }
	if _, err := os.Stat(fishFile); !os.IsNotExist(err) { t.Fatalf("fish hook file should be deleted on uninstall") }

	// 2. Windows PowerShell profiles (PowerShell 7 + WindowsPowerShell 5.1).
	ps7 := filepath.Join(home, "Documents", "PowerShell", "Microsoft.PowerShell_profile.ps1")
	ps5 := filepath.Join(home, "Documents", "WindowsPowerShell", "Microsoft.PowerShell_profile.ps1")
	_ = os.MkdirAll(filepath.Dir(ps5), 0o755); _ = os.WriteFile(ps5, []byte("# existing ps5 profile\n"), 0o644)
	if _, chg, err := manageAllShellHooks(false, "windows"); err != nil || !chg { t.Fatalf("windows ps hooks: %v %v", chg, err) }
	for _, p := range []string{ps7, ps5} {
		raw, err := os.ReadFile(p); if err != nil { t.Fatalf("read %s: %v", p, err) }
		s := string(raw)
		if !strings.Contains(s, shellHookStartMarker) || !strings.Contains(s, "function agy {") || !strings.Contains(s, "antigravity-hud.exe") || !strings.Contains(s, "wrap @args") { t.Fatalf("invalid PowerShell hook in %s: %s", p, s) }
	}
	if _, chg, err := manageAllShellHooks(false, "windows"); err != nil || chg { t.Fatalf("expected idempotent windows ps hooks: %v %v", chg, err) }
	if _, chg, err := manageAllShellHooks(true, "windows"); err != nil || !chg { t.Fatalf("remove windows ps hooks: %v %v", chg, err) }
	if raw, _ := os.ReadFile(ps5); strings.TrimSpace(string(raw)) != "# existing ps5 profile" || strings.Contains(string(raw), shellHookStartMarker) { t.Fatalf("ps5 profile not restored: %q", raw) }
	if raw, _ := os.ReadFile(ps7); strings.Contains(string(raw), shellHookStartMarker) { t.Fatalf("ps7 marker left behind: %q", raw) }

	// 3. Windows no-admin PATH shim fallback when os.Symlink fails.
	shimDir := filepath.Join(home, "win-bin"); _ = os.MkdirAll(shimDir, 0o755); t.Setenv("AGY_HUD_BIN_LINK_DIR", shimDir)
	winBin := filepath.Join(home, ".gemini", "config", "plugins", core.PluginName, "bin", "antigravity-hud.exe")
	origSym := symlinkFn; symlinkFn = func(string, string) error { return os.ErrPermission }; t.Cleanup(func() { symlinkFn = origSym })
	// Must not clobber user-owned non-HUD antigravity-hud.cmd.
	customCmd := filepath.Join(shimDir, "antigravity-hud.cmd"); _ = os.WriteFile(customCmd, []byte("@echo custom\r\n"), 0o644)
	if lp, chg, err := managePathLink(winBin, false, "windows"); err != nil || chg || lp != "" { t.Fatalf("clobbered custom cmd: %q %v %v", lp, chg, err) }
	_ = os.Remove(customCmd)
	lp, chg, err := managePathLink(winBin, false, "windows")
	if err != nil || !chg || lp != customCmd { t.Fatalf("win shim create: %q %v %v", lp, chg, err) }
	if raw, _ := os.ReadFile(lp); !strings.Contains(string(raw), cmdShimMarker) || !strings.Contains(string(raw), winBin) || !strings.Contains(string(raw), "%*") { t.Fatalf("bad win shim: %q", raw) }
	if lp2, chg2, err2 := managePathLink(winBin, false, "windows"); err2 != nil || chg2 || lp2 != customCmd { t.Fatalf("win shim idempotent: %q %v %v", lp2, chg2, err2) }
	if remP, remChg, remErr := managePathLink("", true, "windows"); remErr != nil || !remChg || remP != customCmd { t.Fatalf("win shim remove: %q %v %v", remP, remChg, remErr) }
	if _, err := os.Stat(customCmd); !os.IsNotExist(err) { t.Fatal("win shim still exists after remove") }
	if !isBootstrapLauncher(filepath.Join("..", "..", "bin", "antigravity-hud.cmd")) { t.Fatal("expected bin/antigravity-hud.cmd recognized as bootstrap launcher") }
}
