package installer

import (
	"os"; "os/exec"; "path/filepath"; "runtime"; "strings"; "testing"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/updater"
)

// A temporary HOME alone does not redirect the Windows Known Folder API.
func isolateInstallerProfiles(t *testing.T) {
	t.Helper()
	for _, name := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial", "ZDOTDIR", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "AGY_HUD_BIN_LINK_DIR"} {
		t.Setenv(name, "")
	}
	original := winDocsDirsFn
	winDocsDirsFn = func(home string) []string { return collectWindowsDocumentsDirs(home, "", false) }
	t.Cleanup(func() { winDocsDirsFn = original })
}

func checkNativeShellHook(t *testing.T, home, bin string) {
	t.Helper()
	profile := filepath.Join(home, ".zshrc")
	block := zshHookBlock
	if runtime.GOOS == "windows" {
		profile = filepath.Join(home, "Documents", "PowerShell", "Microsoft.PowerShell_profile.ps1")
		block = psHookBlock
	}
	raw, err := os.ReadFile(profile)
	if err != nil { t.Fatal(err) }
	s := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.Contains(s, block) || !strings.Contains(s, "uninstalled.marker") || strings.Contains(s, bin) || strings.Contains(s, installedBinaryPath()) {
		t.Fatalf("invalid dynamic hook in %s: %s", profile, s)
	}
	if runtime.GOOS == "windows" {
		if !strings.Contains(s, "& $hudBin wrap @args") || !strings.Contains(s, "& $orig.Source @args") {
			t.Fatalf("missing wrapper or fallback: %s", s)
		}
		return
	}
	if !strings.Contains(s, "_hud_bin") || !strings.Contains(s, "_AGY_HUD_ORIG_FN") { t.Fatalf("zshrc not dynamic: %s", s) }
	if zb, err := exec.LookPath("zsh"); err == nil {
		if out, e := exec.Command(zb, "-n", profile).CombinedOutput(); e != nil { t.Fatalf("zsh -n: %v %s", e, out) }
	}
}

func TestInstallerDoctorAndLinks(t *testing.T) {
	isolateInstallerProfiles(t)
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
	checkNativeShellHook(t, home, bin)
	if rep2, e2 := Install(InstallOptions{BinPath: bin}); e2 != nil || !rep2.AlreadyInstalled || rep2.ShellHookUpdated { t.Fatalf("idempotent install: %+v %v", rep2, e2) }
	noHook := false; if rep3, e3 := Install(InstallOptions{BinPath: bin, ShellHook: &noHook}); e3 != nil || !rep3.ShellHookRemoved { t.Fatalf("remove hook: %+v %v", rep3, e3) }

	plugDir := core.PluginInstallDir(); _ = os.MkdirAll(filepath.Join(plugDir, "bin"), 0o755); _ = os.WriteFile(filepath.Join(plugDir, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644); _ = os.WriteFile(filepath.Join(plugDir, "bin", binaryFilename()), []byte("ELF"), 0o755)
	_ = updater.WriteUpdateCheckCache("", updater.UpdateCheckCache{CheckedAt: time.Now().UTC(), Repo: updater.DefaultRepo, LatestVersion: "9.9.9", ReleaseURL: "https://example.invalid/v9.9.9"})
	doc, err := Doctor(); if err != nil || !doc.Healthy || !doc.StatusLineWired || !doc.PluginInstalled || doc.PluginBinaryMode != "native" || !doc.UpdateAvailable || doc.ColorTier != "TrueColor" || !doc.OSC8Supported { t.Fatalf("doctor: %+v %v", doc, err) }
	if f := FormatDoctorReport(doc); !strings.Contains(f, "Updates (cached)") || !strings.Contains(f, "9.9.9") { t.Fatalf("format doctor: %s", f) }
	if got := extractBinaryFromRenderCmd(formatRenderCommandForOS(bin, runtime.GOOS, nil)); got != bin {
		t.Fatalf("extract quoted cmd: got %q, want %q", got, bin)
	}
	// With short paths enabled the installed command may use an 8.3 alias.
	target, err := os.Stat(extractBinaryFromRenderCmd(rep.Command))
	original, statErr := os.Stat(bin)
	if err != nil || statErr != nil || !os.SameFile(target, original) {
		t.Fatalf("installed command %q does not resolve to %q: %v %v", rep.Command, bin, err, statErr)
	}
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
	isolateInstallerProfiles(t)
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
	if rawS, _ := os.ReadFile(AutoInstallStampPath()); !strings.Contains(string(rawS), "9.9.9-upgrade") || !strings.HasPrefix(string(rawS), "v6\n") { t.Fatalf("stamp not refreshed for version upgrade: %s", rawS) }
	// v4 -> v5 stamp upgrade preserves user osc8Links while rewriting a stale quoted statusLine command.
	core.Version = origVer
	_ = core.WriteJSONAtomic(core.PrimaryUserConfigPath(), map[string]any{"theme": "nord", "osc8Links": true, "osc8Actions": true})
	_ = core.WriteJSONAtomic(core.SettingsJSONPath(), map[string]any{"statusLine": map[string]any{"type": "command", "command": `"` + plugBin + `" render`, "enabled": true}})
	_ = core.WriteBytesAtomic(AutoInstallStampPath(), []byte("v4\n"+core.Version+"\n"+plugBin+"\n1\n\n\n\n"), 0o600); autoInstallCache.Store(nil)
	if chg, err := EnsureInstalled(); err != nil || !chg { t.Fatalf("v4->v5 upgrade: %v %v", chg, err) }
	if rawC, _ := os.ReadFile(core.PrimaryUserConfigPath()); !strings.Contains(string(rawC), `"osc8Links": true`) { t.Fatalf("v4->v5 must preserve user osc8Links: %s", rawC) }
	var settings struct{ StatusLine struct{ Command string } }
	if err := core.ReadJSONSafe(core.SettingsJSONPath(), &settings); err != nil {
		t.Fatal(err)
	}
	if want := formatRenderCommand(installedBinaryPath()); settings.StatusLine.Command != want {
		t.Fatalf("v4->v5 must rewrite stale statusLine command: got %q, want %q", settings.StatusLine.Command, want)
	}
	autoInstallCache.Store(nil)
	if !isRegularFile(core.PrimaryUserConfigPath()) { t.Fatal("missing config") }
	if runtime.GOOS != "windows" { if tgt, e := os.Readlink(nonHud); e != nil || tgt != plugBin { t.Fatalf("symlink: %q %v", tgt, e) } }
	checkNativeShellHook(t, home, plugBin)
	if un, err := Uninstall(false); err != nil || !un.WasInstalled || (runtime.GOOS != "windows" && !un.BinLinkRemoved) || !isRegularFile(UninstalledMarkerPath()) || !IsUninstalled() { t.Fatalf("uninstall: %+v %v", un, err) }
	if chg, err := EnsureInstalled(); err != nil || chg { t.Fatalf("must stay uninstalled: %v %v", chg, err) }
	fut := time.Now().Add(3 * time.Second); _ = os.Chtimes(plugJSON, fut, fut); if chg, err := EnsureInstalled(); err != nil || !chg || isRegularFile(UninstalledMarkerPath()) { t.Fatalf("re-install via newer plugin.json: %v %v", chg, err) }
	pathBin := filepath.Join(home, "my-path-bin"); _ = os.MkdirAll(pathBin, 0o755); t.Setenv("AGY_HUD_BIN_LINK_DIR", ""); t.Setenv("PATH", pathBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if runtime.GOOS != "windows" { if lp, chg, err := ManagePathSymlink(plugBin, false); err != nil || !chg || filepath.Dir(lp) != pathBin { t.Fatalf("PATH dir pick: %q %v %v", lp, chg, err) } }
}

func TestMultiShellHooksAndWindowsPathShim(t *testing.T) {
	isolateInstallerProfiles(t)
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

func TestWindowsRenderCmdOneDrivePS5AndCaseInsensitivePath(t *testing.T) {
	isolateInstallerProfiles(t)
	// 1. formatRenderCommandForOS & extractBinaryFromRenderCmd on Windows paths (extensionless PATHEXT for plugin bin, preserved .exe for custom bins).
	plainWin := `C:\Users\alice\.gemini\config\plugins\antigravity-hud\bin\antigravity-hud.exe`
	plainBase := `C:\Users\alice\.gemini\config\plugins\antigravity-hud\bin\antigravity-hud`
	if got := formatRenderCommandForOS(plainWin, "windows", nil); got != plainBase+" render" || strings.Contains(got, `"`) {
		t.Fatalf("plugin Windows path must be unquoted & extensionless for PATHEXT .exe/.cmd fallback: %q", got)
	} else if ex := extractBinaryFromRenderCmd(got); ex != plainBase {
		t.Fatalf("extract plain Windows path: got %q want %q", ex, plainBase)
	}

	spacedWin := `C:\Users\John Doe\.gemini\config\plugins\antigravity-hud\bin\antigravity-hud.exe`
	shortBase := `C:\Users\JOHNDO~1\.gemini\config\plugins\antigravity-hud\bin\antigravity-hud`
	if got := formatRenderCommandForOS(spacedWin, "windows", func(string) string { return shortBase }); got != shortBase+" render" || strings.Contains(got, `"`) {
		t.Fatalf("spaced Windows plugin path with 8.3 short path should use unquoted extensionless short path: %q", got)
	}

	customParenWin := `C:\Program Files (x86)\Hud\custom-hud.exe`
	wantParen := `cd . && "` + customParenWin + `" render`
	if got := formatRenderCommandForOS(customParenWin, "windows", func(p string) string { return p }); got != wantParen || strings.Contains(got, `\"`) {
		t.Fatalf("fallback spaced/paren custom Windows path: got %q want %q", got, wantParen)
	} else if ex := extractBinaryFromRenderCmd(got); ex != customParenWin {
		t.Fatalf("extract cd-prefixed Windows path: got %q want %q", ex, customParenWin)
	}

	uncPlain := `\\server\share\antigravity-hud.exe`
	if got := formatRenderCommandForOS(uncPlain, "windows", nil); got != uncPlain+" render" {
		t.Fatalf("UNC plain path: got %q", got)
	} else if ex := extractBinaryFromRenderCmd(got); ex != uncPlain {
		t.Fatalf("extract UNC plain path: got %q want %q", ex, uncPlain)
	}
	uncSpaced := `\\server\share\my hud\antigravity-hud.exe`
	if ex := extractBinaryFromRenderCmd(`"` + uncSpaced + `" render`); ex != uncSpaced {
		t.Fatalf("extract quoted UNC path must preserve leading \\\\: got %q want %q", ex, uncSpaced)
	}

	// Verify resolveWindowsExecTarget (.exe > .cmd > extensionless POSIX script), psHookBlock .cmd fallback, and formatCmdShim .cmd fallback.
	resDir := t.TempDir()
	resBase := filepath.Join(resDir, "antigravity-hud")
	_ = os.WriteFile(resBase, []byte("#!/bin/sh\n"), 0o755)
	_ = os.WriteFile(resBase+".cmd", []byte("@echo off\r\n"), 0o644)
	_ = os.WriteFile(resBase+".exe", []byte("MZ"), 0o755)
	if got := resolveWindowsExecTarget(resBase, "windows"); got != resBase+".exe" {
		t.Fatalf("resolveWindowsExecTarget must prefer .exe: got %q", got)
	}
	_ = os.Remove(resBase + ".exe")
	if got := resolveWindowsExecTarget(resBase, "windows"); got != resBase+".cmd" {
		t.Fatalf("resolveWindowsExecTarget must fall back to .cmd after reinstall deletes .exe: got %q", got)
	}
	if !strings.Contains(psHookBlock, `Join-Path $data 'bin\antigravity-hud.exe'`) || !strings.Contains(psHookBlock, `plugins\antigravity-hud\plugin.json`) || !strings.Contains(psHookBlock, `plugins\antigravity-hud\bin\antigravity-hud.cmd`) {
		t.Fatalf("psHookBlock missing zero-lock plugin_data exe + plugin.json guard + .cmd fallback: %s", psHookBlock)
	}
	if shim := formatCmdShim(plainWin); !strings.Contains(shim, `if exist "`+plainWin+`"`) || !strings.Contains(shim, `call "`+plainBase+`.cmd" %*`) {
		t.Fatalf("formatCmdShim missing .exe -> .cmd fallback: %s", shim)
	}
	dataWin := `C:\Users\alice\.gemini\config\plugin_data\antigravity-hud\bin\antigravity-hud.exe`
	if got := formatRenderCommandForOS(dataWin, "windows", nil); got != dataWin+" render" {
		t.Fatalf("plugin_data Windows exe should keep explicit .exe for direct render: %q", got)
	}
	if winPath := installedBinaryPathForOS("windows"); !pathWithinDir(winPath, filepath.Join(core.DataDir(), "bin")) || pathWithinDir(winPath, core.PluginInstallDir()) {
		t.Fatalf("installedBinaryPathForOS(windows) must live in plugin_data/bin outside plugins/: %q", winPath)
	}
	for _, ux := range []string{"darwin", "linux"} {
		if p := installedBinaryPathForOS(ux); !pathWithinDir(p, filepath.Join(core.PluginInstallDir(), "bin")) {
			t.Fatalf("installedBinaryPathForOS(%s) must live in plugins/bin: %q", ux, p)
		}
	}

	// 2. Windows OneDrive Documents redirection + PS5 Restricted policy gating.
	home := t.TempDir(); oneDrive := filepath.Join(home, "OneDrive"); odDocs := filepath.Join(oneDrive, "Documents")
	_ = os.MkdirAll(odDocs, 0o755)
	for _, kv := range [][2]string{{"HOME", home}, {"OneDrive", oneDrive}, {"OneDriveConsumer", ""}, {"OneDriveCommercial", ""}, {"AGY_HUD_SKIP_SHELL_RC", ""}} { t.Setenv(kv[0], kv[1]) }
	origPS5 := ps5PolicyAllowedFn; ps5PolicyAllowedFn = func() bool { return false }; t.Cleanup(func() { ps5PolicyAllowedFn = origPS5 })
	odPS7 := filepath.Join(odDocs, "PowerShell", "Microsoft.PowerShell_profile.ps1")
	odPS5 := filepath.Join(odDocs, "WindowsPowerShell", "Microsoft.PowerShell_profile.ps1")
	if _, chg, err := manageAllShellHooks(false, "windows"); err != nil || !chg { t.Fatalf("OneDrive windows hooks: %v %v", chg, err) }
	if raw, err := os.ReadFile(odPS7); err != nil || !strings.Contains(string(raw), shellHookStartMarker) { t.Fatalf("expected OneDrive PS7 profile wired: %v %q", err, raw) }
	if _, err := os.Stat(odPS5); !os.IsNotExist(err) { t.Fatalf("must not create brand-new PS5 profile when PS5 ExecutionPolicy is Restricted") }
	// Pre-existing PS5 profile MUST still be updated even when policy probe returns false.
	_ = os.MkdirAll(filepath.Dir(odPS5), 0o755); _ = os.WriteFile(odPS5, []byte("# existing ps5\n"), 0o644)
	if _, chg, err := manageAllShellHooks(false, "windows"); err != nil || !chg { t.Fatalf("update existing PS5 profile: %v %v", chg, err) }
	if raw, err := os.ReadFile(odPS5); err != nil || !strings.Contains(string(raw), shellHookStartMarker) { t.Fatalf("existing PS5 profile not updated: %v %q", err, raw) }
	if _, chg, err := manageAllShellHooks(true, "windows"); err != nil || !chg { t.Fatalf("remove OneDrive hooks: %v %v", chg, err) }
	if raw, _ := os.ReadFile(odPS5); strings.TrimSpace(string(raw)) != "# existing ps5" { t.Fatalf("OneDrive PS5 not restored: %q", raw) }
	if raw, _ := os.ReadFile(odPS7); strings.Contains(string(raw), shellHookStartMarker) { t.Fatalf("OneDrive PS7 marker left behind: %q", raw) }

	// 3. Case-insensitive path comparison helpers & Windows PATH deduplication.
	if !samePath(`C:\Users\Alice\.local\bin`, `c:\users\alice\.local\bin`, true) || samePath(`C:\Users\Alice`, `c:\users\alice`, false) {
		t.Fatal("samePath Windows case-insensitivity failed")
	}
	if pathMapKey(`C:\Users\Alice`, true) != `c:\users\alice` {
		t.Fatal("pathMapKey Windows lowercase failed")
	}
	lb := filepath.Join(home, ".local", "bin"); _ = os.MkdirAll(lb, 0o755)
	t.Setenv("AGY_HUD_BIN_LINK_DIR", "")
	t.Setenv("PATH", strings.ToUpper(lb)+string(os.PathListSeparator)+lb)
	origSym := symlinkFn; symlinkFn = func(string, string) error { return os.ErrPermission }; t.Cleanup(func() { symlinkFn = origSym })
	winBin := filepath.Join(home, ".gemini", "config", "plugins", core.PluginName, "bin", "antigravity-hud.exe")
	if lp, chg, err := managePathLink(winBin, false, "windows"); err != nil || !chg || !samePath(filepath.Dir(lp), lb, true) {
		t.Fatalf("case-insensitive Windows PATH shim: %q %v %v", lp, chg, err)
	}
	// 4. Git Bash hook prefers lock-free plugin_data/bin/antigravity-hud.exe guarded by plugin.json.
	if !strings.Contains(bashHookBlock, `plugins/antigravity-hud/plugin.json`) || !strings.Contains(bashHookBlock, `$_hud_data/bin/antigravity-hud.exe`) || strings.Contains(bashHookBlock, `plugins/antigravity-hud/bin/antigravity-hud.exe`) {
		t.Fatalf("bashHookBlock must prefer plugin_data/bin/antigravity-hud.exe guarded by plugin.json: %s", bashHookBlock)
	}
}

func TestCleanupIfPluginRemovedRespectsSwapAndRestoresCleanReinstall(t *testing.T) {
	isolateInstallerProfiles(t)
	home := t.TempDir()
	agyDir, cfgDir := filepath.Join(home, ".gemini", "antigravity-cli"), filepath.Join(home, ".gemini", "config")
	dataDir, plugDir := filepath.Join(cfgDir, "plugin_data", core.PluginName), filepath.Join(cfgDir, "plugins", core.PluginName)
	dataBinDir := filepath.Join(dataDir, "bin")
	for _, d := range []string{filepath.Join(plugDir, "bin"), dataBinDir} { _ = os.MkdirAll(d, 0o755) }
	for _, kv := range [][2]string{{"HOME", home}, {"ANTIGRAVITY_APP_DATA_DIR", agyDir}, {"AGY_GEMINI_CONFIG_DIR", cfgDir}, {"AGY_HUD_DATA_DIR", dataDir}, {"PLUGIN_DATA", dataDir}, {"PLUGIN_ROOT", ""}, {"AGY_HUD_AUTO_INSTALL", ""}, {"AGY_HUD_SKIP_SHELL_RC", ""}, {"AGY_HUD_SKIP_OS_REGISTER", "1"}} { t.Setenv(kv[0], kv[1]) }

	plugJSON := filepath.Join(plugDir, "plugin.json")
	dataExe := filepath.Join(dataBinDir, core.PluginName+".exe")
	_ = os.WriteFile(plugJSON, []byte(`{"name":"antigravity-hud","version":"0.7.11"}`), 0o644)
	_ = os.WriteFile(dataExe, []byte("MZ"), 0o755)
	_ = os.WriteFile(filepath.Join(plugDir, "bin", binaryFilename()), []byte("#!/bin/sh\necho ok\n"), 0o755)

	if _, err := Install(InstallOptions{BinPath: dataExe}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if !isRegularFile(AutoInstallStampPath()) {
		t.Fatal("expected auto-install stamp after Install")
	}

	// While plugin.json exists, never clean up.
	if cleanupIfPluginRemovedWithExe(dataExe, "") {
		t.Fatal("must not clean up while plugin.json exists")
	}

	// Simulate agy plugin install upgrade swap: plugin.json momentarily absent while .install-* exists.
	if err := os.Remove(plugJSON); err != nil { t.Fatal(err) }
	swapDir := filepath.Join(filepath.Dir(plugDir), ".install-99999")
	if err := os.MkdirAll(swapDir, 0o755); err != nil { t.Fatal(err) }
	if !IsPluginSwapInProgress() || cleanupIfPluginRemovedWithExe(dataExe, "") {
		t.Fatal("must not clean up while .install-* swap is in progress")
	}
	_ = os.RemoveAll(swapDir)

	// Also protect updater staging directories.
	stageDir := filepath.Join(filepath.Dir(plugDir), "."+core.PluginName+".stage-123")
	if err := os.MkdirAll(stageDir, 0o755); err != nil { t.Fatal(err) }
	if !IsPluginSwapInProgress() || cleanupIfPluginRemovedWithExe(dataExe, "") {
		t.Fatal("must not clean up while updater stage swap is in progress")
	}
	_ = os.RemoveAll(stageDir)

	// Guard: standalone binary outside plugin_data/bin or explicit PLUGIN_ROOT / AUTO_INSTALL=0 must not trigger cleanup.
	if cleanupIfPluginRemovedWithExe(filepath.Join(home, "standalone", "antigravity-hud"), "") {
		t.Fatal("standalone exe outside plugin_data/bin must not trigger cleanup")
	}
	if cleanupIfPluginRemovedWithExe(dataExe, plugDir) {
		t.Fatal("must not trigger cleanup when PLUGIN_ROOT is set")
	}
	t.Setenv("AGY_HUD_AUTO_INSTALL", "0")
	if cleanupIfPluginRemovedWithExe(dataExe, "") {
		t.Fatal("must not trigger cleanup when AGY_HUD_AUTO_INSTALL=0")
	}
	t.Setenv("AGY_HUD_AUTO_INSTALL", "")

	// Native agy plugin uninstall completed (plugin.json gone, no swap in progress) -> auto-cleans settings, hooks, stamp, and leaves no uninstalled.marker.
	if !cleanupIfPluginRemovedWithExe(dataExe, "") {
		t.Fatal("expected cleanupIfPluginRemovedWithExe to clean up after native plugin removal")
	}
	if raw, _ := os.ReadFile(core.SettingsJSONPath()); strings.Contains(string(raw), "antigravity-hud") {
		t.Fatalf("statusLine not removed from settings.json: %s", raw)
	}
	if zraw, _ := os.ReadFile(filepath.Join(home, ".zshrc")); strings.Contains(string(zraw), shellHookStartMarker) {
		t.Fatalf("shell hook not removed from .zshrc: %s", zraw)
	}
	if isRegularFile(AutoInstallStampPath()) {
		t.Fatal("auto-install stamp should be removed after cleanup")
	}
	if isRegularFile(UninstalledMarkerPath()) {
		t.Fatal("uninstalled.marker must NOT be left behind so future reinstall cleanly re-activates")
	}

	// Second call while still uninstalled stays silent (true) without recreating uninstalled.marker.
	if !cleanupIfPluginRemovedWithExe(dataExe, "") {
		t.Fatal("subsequent render polls after cleanup must stay silent")
	}
	if isRegularFile(UninstalledMarkerPath()) {
		t.Fatal("subsequent silent poll must not create uninstalled.marker")
	}
}

func TestCleanUninstallRemovesAllArtifactsAndRespectsLogChoice(t *testing.T) {
	isolateInstallerProfiles(t)
	setupFixture := func(t *testing.T) (home, agyDir, cfgDir, plugDir, dataDir, linkDir, xdgData, brainKeep, brainScratch, secCfg, deskFile, logFile string) {
		t.Helper()
		home = t.TempDir()
		agyDir, cfgDir = filepath.Join(home, ".gemini", "antigravity-cli"), filepath.Join(home, ".gemini", "config")
		plugDir, dataDir = filepath.Join(cfgDir, "plugins", core.PluginName), filepath.Join(cfgDir, "plugin_data", core.PluginName)
		linkDir, xdgData = filepath.Join(home, "custom-bin"), filepath.Join(home, ".local", "share")
		for _, kv := range [][2]string{
			{"HOME", home}, {"ANTIGRAVITY_APP_DATA_DIR", agyDir}, {"AGY_GEMINI_CONFIG_DIR", cfgDir},
			{"AGY_HUD_DATA_DIR", dataDir}, {"PLUGIN_DATA", dataDir}, {"PLUGIN_ROOT", ""},
			{"AGY_HUD_CONFIG", ""}, {"AGY_HUD_AUTO_INSTALL", ""}, {"AGY_HUD_BIN_LINK_DIR", linkDir},
			{"AGY_HUD_SKIP_SHELL_RC", ""}, {"AGY_HUD_SKIP_OS_REGISTER", "1"}, {"AGY_HUD_SKIP_AGY_UNINSTALL", "1"},
			{"XDG_DATA_HOME", xdgData}, {"ZDOTDIR", ""}, {"XDG_CONFIG_HOME", ""}, {"SHELL", "/bin/zsh"},
		} {
			t.Setenv(kv[0], kv[1])
		}
		for _, d := range []string{filepath.Join(plugDir, "bin"), linkDir, agyDir, filepath.Join(xdgData, "applications")} {
			_ = os.MkdirAll(d, 0o755)
		}
		_ = os.WriteFile(filepath.Join(plugDir, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.7.13"}`), 0o644)
		plugBin := filepath.Join(plugDir, "bin", binaryFilename())
		_ = os.WriteFile(plugBin, []byte("#!/bin/sh\necho ok\n"), 0o755)
		_ = os.WriteFile(core.SettingsJSONPath(), []byte(`{"bigInt":9007199254740993,"statusLine":{"type":"command","command":"/usr/local/bin/other-hud","padding":1}}`), 0o600)
		_ = os.WriteFile(filepath.Join(home, ".zshrc"), []byte("# user zshrc\n"), 0o644)

		if _, err := Install(InstallOptions{BinPath: plugBin, SetupLinks: true}); err != nil {
			t.Fatalf("Install fixture: %v", err)
		}
		// Seed secondary config, caches, staged media, stashes, checkpoints, OS desktop file, brain scratch, sibling staging dir, and logs.
		secCfg = core.SecondaryUserConfigPath()
		_ = core.WriteJSONAtomic(secCfg, map[string]any{"theme": "nord"})
		deskFile = filepath.Join(xdgData, "applications", "antigravity-hud-handler.desktop")
		_ = os.WriteFile(deskFile, []byte("[Desktop Entry]\n"), 0o644)
		_ = core.WriteBytesAtomic(filepath.Join(core.StagedMediaDir("c1"), "img.png"), []byte("png"), 0o600)
		_ = core.WriteJSONAtomic(core.StashesIndexPath(), []byte("[]"))
		_ = core.AppendJSONL(core.CheckpointsLogPath("c1"), core.CheckpointEntry{Turn: 1, CommitSHA: "abc1234"})
		brainKeep = filepath.Join(core.BrainDir("c1"), ".system_generated", "logs", "transcript.jsonl")
		_ = core.WriteBytesAtomic(brainKeep, []byte("{}\n"), 0o600)
		brainScratch = filepath.Join(core.BrainDir("c1"), "scratch", "hud-staged")
		_ = core.WriteBytesAtomic(filepath.Join(brainScratch, "a.png"), []byte("png"), 0o600)
		_ = os.MkdirAll(filepath.Join(filepath.Dir(plugDir), "."+core.PluginName+".stage-999"), 0o755)
		logFile = core.PluginLogPath()
		if !isRegularFile(logFile) {
			t.Fatalf("expected Install() to create lifecycle log at %s", logFile)
		}
		return
	}

	t.Run("keep logs", func(t *testing.T) {
		home, _, _, plugDir, dataDir, linkDir, _, brainKeep, brainScratch, secCfg, deskFile, logFile := setupFixture(t)
		logsInfo := DiscoverPluginLogs()
		if len(logsInfo.Files) == 0 || logsInfo.TotalBytes <= 0 {
			t.Fatalf("DiscoverPluginLogs failed: %+v", logsInfo)
		}
		rep, err := CleanUninstall(CleanUninstallOptions{RestorePrevious: true, DeleteLogs: false, SkipAgyPluginCLI: true})
		if err != nil {
			t.Fatalf("CleanUninstall(keep logs): %v", err)
		}
		if !rep.WasInstalled || !rep.PluginDirRemoved || !rep.RestoredPrevious || rep.RestoredCommand != "/usr/local/bin/other-hud" || !rep.LogsKept || rep.LogsDeleted || rep.DataDirRemoved {
			t.Fatalf("unexpected report: %+v", rep)
		}
		for _, gone := range []string{
			plugDir, secCfg, filepath.Dir(secCfg), deskFile, brainScratch,
			filepath.Join(dataDir, "config.json"), filepath.Join(dataDir, "cache"), filepath.Join(dataDir, "state"),
			filepath.Join(dataDir, "staged"), filepath.Join(dataDir, "stashes"), filepath.Join(dataDir, "checkpoints"),
			filepath.Join(dataDir, "integrations"), filepath.Join(linkDir, binaryFilename()),
			filepath.Join(filepath.Dir(plugDir), "."+core.PluginName+".stage-999"),
		} {
			if _, err := os.Lstat(gone); !os.IsNotExist(err) {
				t.Errorf("expected %s to be deleted during clean uninstall", gone)
			}
		}
		if !isRegularFile(logFile) {
			t.Fatalf("expected plugin log %s to be preserved when DeleteLogs=false", logFile)
		}
		if !isRegularFile(brainKeep) {
			t.Fatalf("non-HUD brain transcript %s must NEVER be deleted", brainKeep)
		}
		if raw, _ := os.ReadFile(core.SettingsJSONPath()); !strings.Contains(string(raw), "9007199254740993") || !strings.Contains(string(raw), "/usr/local/bin/other-hud") || strings.Contains(string(raw), "antigravity-hud") {
			t.Fatalf("settings.json not cleanly restored: %s", raw)
		}
		if zraw, _ := os.ReadFile(filepath.Join(home, ".zshrc")); strings.TrimSpace(string(zraw)) != "# user zshrc" {
			t.Fatalf(".zshrc not cleanly restored: %q", zraw)
		}
	})

	t.Run("delete logs", func(t *testing.T) {
		_, _, _, plugDir, dataDir, _, _, brainKeep, brainScratch, _, _, logFile := setupFixture(t)
		rep, err := CleanUninstall(CleanUninstallOptions{RestorePrevious: true, DeleteLogs: true, SkipAgyPluginCLI: true})
		if err != nil {
			t.Fatalf("CleanUninstall(delete logs): %v", err)
		}
		if !rep.PluginDirRemoved || !rep.DataDirRemoved || !rep.LogsDeleted || rep.LogsKept {
			t.Fatalf("unexpected report: %+v", rep)
		}
		for _, gone := range []string{plugDir, dataDir, logFile, brainScratch} {
			if _, err := os.Lstat(gone); !os.IsNotExist(err) {
				t.Errorf("expected %s to be completely removed when DeleteLogs=true", gone)
			}
		}
		if !isRegularFile(brainKeep) {
			t.Fatalf("non-HUD brain transcript %s must NEVER be deleted", brainKeep)
		}
	})
}

func TestPS5UndefinedFallthroughVSCodeGitBashAndColdPrewire(t *testing.T) {
	// 1. PS5 ExecutionPolicy Undefined / empty values must fall through to LocalMachine instead of returning false early.
	if !evalPS5ScriptAllowed("Undefined",
		func(i int) (bool, string) { return false, []string{"Undefined", ""}[i] },
		func(i int) string { return []string{"Undefined", "RemoteSigned"}[i] },
	) {
		t.Fatal("CurrentUser=Undefined must fall through to LocalMachine=RemoteSigned")
	}
	if !evalPS5ScriptAllowed("",
		func(int) (bool, string) { return false, "undefined" },
		func(i int) string { return []string{"", "Bypass"}[i] },
	) {
		t.Fatal("empty/undefined Policies and CurrentUser must fall through to LocalMachine=Bypass")
	}
	if evalPS5ScriptAllowed("",
		func(i int) (bool, string) { return i == 0, "" },
		func(int) string { return "RemoteSigned" },
	) {
		t.Fatal("GPO EnableScripts=0 must return false")
	}
	if evalPS5ScriptAllowed("",
		func(int) (bool, string) { return false, "" },
		func(i int) string { return []string{"Restricted", "RemoteSigned"}[i] },
	) {
		t.Fatal("explicit CurrentUser=Restricted must not fall through to LocalMachine")
	}
	if evalPS5ScriptAllowed("",
		func(int) (bool, string) { return false, "Undefined" },
		func(int) string { return "Undefined" },
	) {
		t.Fatal("all Undefined scopes must return false")
	}

	// 2. Windows VS Code PowerShell profile (gated by ~/.vscode or ~/.cursor) and Git Bash (.bashrc created, .bash_profile only when pre-existing).
	home := t.TempDir()
	for _, kv := range [][2]string{{"HOME", home}, {"OneDrive", ""}, {"OneDriveConsumer", ""}, {"OneDriveCommercial", ""}, {"MSYSTEM", ""}, {"SHELL", "/bin/zsh"}, {"AGY_HUD_SKIP_SHELL_RC", ""}} {
		t.Setenv(kv[0], kv[1])
	}
	origPS5 := ps5PolicyAllowedFn
	ps5PolicyAllowedFn = func() bool { return false }
	t.Cleanup(func() { ps5PolicyAllowedFn = origPS5 })
	origWinDocs := winDocsDirsFn
	winDocsDirsFn = func(h string) []string { return collectWindowsDocumentsDirs(h, "", false) }
	t.Cleanup(func() { winDocsDirsFn = origWinDocs })

	vscProf := filepath.Join(home, "Documents", "PowerShell", "Microsoft.VSCode_profile.ps1")
	if _, _, err := manageAllShellHooks(false, "windows"); err != nil {
		t.Fatalf("windows hooks without vscode: %v", err)
	}
	if _, err := os.Stat(vscProf); !os.IsNotExist(err) {
		t.Fatalf("VSCode profile must not be created when ~/.vscode and ~/.cursor are absent")
	}

	if err := os.MkdirAll(filepath.Join(home, ".vscode"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MSYSTEM", "MINGW64")
	bp := filepath.Join(home, ".bash_profile")
	rc := filepath.Join(home, ".bashrc")
	if _, chg, err := manageAllShellHooks(false, "windows"); err != nil || !chg {
		t.Fatalf("windows hooks with vscode+gitbash (no .bash_profile): chg=%v err=%v", chg, err)
	}
	if _, err := os.Stat(bp); !os.IsNotExist(err) {
		t.Fatalf(".bash_profile must NOT be created when it was absent")
	}
	for _, p := range []string{vscProf, rc} {
		raw, err := os.ReadFile(p)
		if err != nil || !strings.Contains(string(raw), shellHookStartMarker) {
			t.Fatalf("expected hook wired in %s: err=%v raw=%q", p, err, raw)
		}
	}
	// Pre-existing .bash_profile MUST be wired and cleanly restored on remove.
	if err := os.WriteFile(bp, []byte("# user git bash\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, chg, err := manageAllShellHooks(false, "windows"); err != nil || !chg {
		t.Fatalf("windows hooks with pre-existing .bash_profile: chg=%v err=%v", chg, err)
	}
	if raw, err := os.ReadFile(bp); err != nil || !strings.Contains(string(raw), shellHookStartMarker) {
		t.Fatalf("expected hook wired in pre-existing .bash_profile: err=%v raw=%q", err, raw)
	}
	if _, chg, err := manageAllShellHooks(false, "windows"); err != nil || chg {
		t.Fatalf("expected idempotent vscode+gitbash hooks: chg=%v err=%v", chg, err)
	}
	if _, chg, err := manageAllShellHooks(true, "windows"); err != nil || !chg {
		t.Fatalf("remove vscode+gitbash hooks: chg=%v err=%v", chg, err)
	}
	if _, err := os.Stat(vscProf); !os.IsNotExist(err) {
		t.Fatalf("HUD-only VSCode profile should be deleted on uninstall")
	}
	if _, err := os.Stat(rc); !os.IsNotExist(err) {
		t.Fatalf("HUD-only Git Bash .bashrc should be deleted on uninstall")
	}
	if raw, _ := os.ReadFile(bp); strings.TrimSpace(string(raw)) != "# user git bash" || strings.Contains(string(raw), shellHookStartMarker) {
		t.Fatalf("pre-existing .bash_profile not cleanly restored: %q", raw)
	}

	// 3. Windows %LOCALAPPDATA%\agy\bin\agy.exe discovery and bin/antigravity-hud.cmd cold pre-wiring.
	if runtime.GOOS == "windows" {
		t.Run("localappdata_agy_bin", func(t *testing.T) {
			la := t.TempDir()
			fakeAgy := filepath.Join(la, "agy", "bin", "agy.exe")
			_ = os.MkdirAll(filepath.Dir(fakeAgy), 0o755)
			_ = os.WriteFile(fakeAgy, []byte("MZ"), 0o755)
			t.Setenv("LOCALAPPDATA", la)
			t.Setenv("ANTIGRAVITY_AGENTAPI_EXE", "")
			t.Setenv("PATH", t.TempDir())
			if got := findAgyForPluginCLI(""); !samePath(got, fakeAgy, true) {
				t.Fatalf("findAgyForPluginCLI missed %%LOCALAPPDATA%%\\agy\\bin\\agy.exe: got %q want %q", got, fakeAgy)
			}
		})

		t.Run("cmd_cold_prewire", func(t *testing.T) {
			root, err := filepath.Abs(filepath.Join("..", ".."))
			if err != nil {
				t.Fatal(err)
			}
			cmdRaw, err := os.ReadFile(filepath.Join(root, "bin", "antigravity-hud.cmd"))
			if err != nil {
				t.Fatal(err)
			}
			coldHome := t.TempDir()
			coldAgy := filepath.Join(coldHome, ".gemini", "antigravity-cli")
			coldCfg := filepath.Join(coldHome, ".gemini", "config")
			coldPlug := filepath.Join(coldCfg, "plugins", core.PluginName)
			coldData := filepath.Join(coldCfg, "plugin_data", core.PluginName)
			for _, d := range []string{filepath.Join(coldPlug, "bin"), coldAgy, coldData} {
				_ = os.MkdirAll(d, 0o755)
			}
			cmdPath := filepath.Join(coldPlug, "bin", "antigravity-hud.cmd")
			_ = os.WriteFile(cmdPath, cmdRaw, 0o755)
			_ = os.WriteFile(filepath.Join(coldPlug, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.8.14"}`), 0o644)
			_ = os.WriteFile(filepath.Join(coldAgy, "settings.json"), []byte(`{"bigInt":9007199254740993,"statusLine":{"type":"command","command":"C:\\other\\hud.exe","padding":2}}`), 0o600)

			c := exec.Command("cmd.exe", "/d", "/c", cmdPath, "hook", "pre-invocation")
			c.Env = append(os.Environ(),
				"HOME="+coldHome, "USERPROFILE="+coldHome, "ANTIGRAVITY_APP_DATA_DIR="+coldAgy,
				"AGY_GEMINI_CONFIG_DIR="+coldCfg, "AGY_HUD_DATA_DIR="+coldData, "PLUGIN_DATA="+coldData,
				"AGY_HUD_RELEASE_BASE_URL=file:///nonexistent", "AGY_HUD_AUTO_INSTALL=", "AGY_HUD_SKIP_SHELL_RC=",
				"AGY_HUD_TEST_SKIP_OS_DOCS=1",
				"OneDrive=", "OneDriveConsumer=", "OneDriveCommercial=",
			)
			out, err := c.CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != "{}" {
				t.Fatalf("cold .cmd hook failed: err=%v out=%q", err, string(out))
			}
			if sRaw, _ := os.ReadFile(filepath.Join(coldAgy, "settings.json")); !strings.Contains(string(sRaw), "9007199254740993") || !strings.Contains(string(sRaw), "antigravity-hud render") {
				t.Fatalf("cold .cmd did not pre-wire settings.json: %s", sRaw)
			}
			if bRaw, _ := os.ReadFile(filepath.Join(coldData, "state", "previous-statusline.json")); !strings.Contains(string(bRaw), "other") {
				t.Fatalf("cold .cmd did not back up foreign statusLine: %s", bRaw)
			}
			if !isRegularFile(filepath.Join(coldData, "state", "fresh-wired.marker")) {
				t.Fatal("cold .cmd did not write fresh-wired.marker")
			}
			ps7Prof := filepath.Join(coldHome, "Documents", "PowerShell", "Microsoft.PowerShell_profile.ps1")
			if pRaw, _ := os.ReadFile(ps7Prof); !strings.Contains(string(pRaw), shellHookStartMarker) {
				t.Fatalf("cold .cmd did not pre-wire PS7 profile: %q", pRaw)
			}
		})
	}
}
