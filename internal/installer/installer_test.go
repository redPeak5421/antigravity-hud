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
	if zraw, _ := os.ReadFile(filepath.Join(home, ".zshrc")); !strings.Contains(string(zraw), shellHookStartMarker) || !strings.Contains(string(zraw), "wrap") { t.Fatalf("zshrc hook missing: %s", zraw) }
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
