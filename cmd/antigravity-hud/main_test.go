package main

import (
	"bytes"; "context"; "encoding/json"; "go/parser"; "go/token"; "image"; "image/color"; "image/png"; "os"; "os/exec"; "path/filepath"; "strings"; "testing"
	"github.com/redpeak5421/antigravity-hud/internal/core"
)

func TestCLIEndToEndFastPathAndZeroNetHTTP(t *testing.T) {
	home := t.TempDir(); agyDir, cfgDir := filepath.Join(home, ".gemini", "antigravity-cli"), filepath.Join(home, ".gemini", "config"); dataDir := filepath.Join(cfgDir, "plugin_data", core.PluginName)
	for _, kv := range [][2]string{{"HOME", home}, {"ANTIGRAVITY_APP_DATA_DIR", agyDir}, {"AGY_GEMINI_CONFIG_DIR", cfgDir}, {"AGY_HUD_DATA_DIR", dataDir}, {"PLUGIN_DATA", dataDir}, {"PLUGIN_ROOT", ""}, {"AGY_HUD_CONFIG", ""}, {"AGY_HUD_DISABLE_BG_REFRESH", "1"}, {"AGY_HUD_SKIP_SHELL_RC", "1"}, {"AGY_HUD_SKIP_OS_REGISTER", "1"}, {"AGY_HUD_SKIP_AGY_UNINSTALL", "1"}, {"AGY_HUD_PTY_ACTIVE", ""}, {"AGY_HUD_DOCK_ACTIVE", ""}} { t.Setenv(kv[0], kv[1]) }
	runCLI := func(in string, args ...string) (int, string, string) { var out, errB bytes.Buffer; code := runWithIO(context.Background(), args, strings.NewReader(in), &out, &errB); return code, out.String(), errB.String() }

	if c, o, _ := runCLI(`{"conversation_id":"s1","model":{"display_name":"Gemini 3.1 Pro"},"terminal_width":120}`, "render"); c != 0 || !strings.Contains(o, "Gemini") { t.Fatalf("render: %d %q", c, o) }
	// Pre-existing OS link handler on disk must NOT force OSC 8 hyperlinks, and welcome-screen empty conversation_id must NOT resolve to "brain".
	fakeApp := filepath.Join(dataDir, "integrations", "AntigravityHUDHandler.app", "Contents", "MacOS", "agy-hud-handler")
	_ = os.MkdirAll(filepath.Dir(fakeApp), 0o755); _ = os.WriteFile(fakeApp, []byte("#!/bin/sh\n"), 0o755)
	if c, o, _ := runCLI(`{"transcript_path":"`+filepath.ToSlash(filepath.Join(agyDir, "brain"))+"//.system_generated/logs/transcript.jsonl"+`","model":{"display_name":"Gemini 4 Neon"},"terminal_width":120}`, "render"); c != 0 || strings.Contains(o, "\x1b]8;") { t.Fatalf("unexpected OSC8 with link handler on disk: %d %q", c, o) }
	if _, e := os.Stat(core.SnapshotCachePath("brain")); e == nil { t.Fatal("welcome-screen transcript path must not resolve session ID to brain") }
	_ = os.RemoveAll(filepath.Join(dataDir, "integrations"))
	if c, o, _ := runCLI(`{corrupt json`, "render"); c != 0 || strings.TrimSpace(o) == "" { t.Fatalf("corrupt render: %d %q", c, o) }
	if c, o, _ := runCLI(`{"conversation_id":"s1"}`, "--preset", "zen", "--width", "72"); c != 0 || strings.TrimSpace(o) == "" { t.Fatalf("flag render: %d %q", c, o) }
	t.Setenv("AGY_HUD_PTY_ACTIVE", "1"); t.Setenv("AGY_HUD_WRAP_ID", "w1"); if c, _, _ := runCLI(`{"conversation_id":"s1","terminal_width":100}`); c != 0 { t.Fatal("pty render") }
	if _, e := os.Stat(core.PtyHitmapPath("w1")); e != nil { t.Errorf("missing hitmap: %v", e) }; t.Setenv("AGY_HUD_PTY_ACTIVE", "")
	t.Setenv("AGY_HUD_WRAP_ID", "w-r1"); _, _, _ = runCLI("", "action", "agy-hud://preset/set/full?s=s-re"); _, _, _ = runCLI("", "action", "agy-hud://drawer/toggle/quota?s=s-re"); if _, o1, _ := runCLI(`{"conversation_id":"s-re","model":{"display_name":"Gemini"},"terminal_width":120}`, "render"); !strings.Contains(o1, "Full") || len(strings.Split(strings.TrimSpace(o1), "\n")) <= 3 { t.Fatalf("w-r1 drawer: %q", o1) }
	t.Setenv("AGY_HUD_WRAP_ID", "w-r2"); _, o2, _ := runCLI(`{"conversation_id":"s-re","model":{"display_name":"Gemini"},"terminal_width":120}`, "render"); _, o3, _ := runCLI(`{"model":{"display_name":"Gemini"},"terminal_width":120}`, "render"); if !strings.Contains(o2, "Full") || len(strings.Split(strings.TrimSpace(o2), "\n")) > 3 || !strings.Contains(o3, "Full") || len(strings.Split(strings.TrimSpace(o3), "\n")) > 3 { t.Fatalf("reentry: o2=%q o3=%q", o2, o3) }; t.Setenv("AGY_HUD_WRAP_ID", "")
	t.Setenv("AGY_HUD_DOCK_ACTIVE", "1"); if c, o, _ := runCLI(`{"conversation_id":"s1"}`, "render"); c != 0 || o != "" { t.Fatalf("dock suppress: %d %q", c, o) }; t.Setenv("AGY_HUD_DOCK_ACTIVE", "")
	for _, ev := range []string{"session-start", "pre-tool-use", "post-invocation", "stop"} { c, o, _ := runCLI(`{"conversation_id":"s1"}`, "hook", ev); var m map[string]any; if c != 0 || json.Unmarshal([]byte(o), &m) != nil { t.Fatalf("hook %s: %d %q", ev, c, o) } }
	if _, e := os.Stat(core.SettingsJSONPath()); e == nil { t.Fatal("hermetic safety: hook/render must not auto-install") }
	plugDir, linkDir := core.PluginInstallDir(), filepath.Join(home, "bin-links"); _ = os.MkdirAll(filepath.Join(plugDir, "bin"), 0o755); _ = os.WriteFile(filepath.Join(plugDir, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644); _ = os.WriteFile(filepath.Join(plugDir, "bin", "antigravity-hud"), []byte("#!/bin/sh\necho ok\n"), 0o755)
	t.Setenv("PLUGIN_ROOT", plugDir); t.Setenv("AGY_HUD_BIN_LINK_DIR", linkDir)
	if c, o, e := runCLI(`{"conversationId":"s1"}`, "hook", "session-start"); c != 0 || !strings.HasPrefix(strings.TrimSpace(o), "{") || !strings.Contains(o, "auto-installed") || e != "" { t.Fatalf("auto-install hook: %d %q %q", c, o, e) }
	if c, o, e := runCLI(`{"conversationId":"s1"}`, "hook", "session-start"); c != 0 || strings.Contains(o, "auto-installed") || e != "" { t.Fatalf("second session-start should not repeat notice: %d %q %q", c, o, e) }
	mcpIn := "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{\"protocolVersion\":\"2025-03-26\"}}\n{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/list\"}\n{\"jsonrpc\":\"2.0\",\"id\":3,\"method\":\"ping\"}\n{\"jsonrpc\":\"2.0\",\"id\":4,\"method\":\"unknown/x\"}\n"
	if c, o, e := runCLI(mcpIn, "mcp"); c != 0 || e != "" || !strings.Contains(o, `"protocolVersion":"2025-03-26"`) || !strings.Contains(o, `"tools":[]`) || !strings.Contains(o, `-32601`) { t.Fatalf("mcp stdio: %d %q %q", c, o, e) }
	_ = core.WriteJSONCompactAtomic(core.SnapshotCachePath("s1"), core.HudSnapshot{ConversationID: "s1"})
	if raw, _ := os.ReadFile(core.SettingsJSONPath()); !strings.Contains(string(raw), "antigravity-hud") { t.Fatalf("settings not wired: %s", raw) }; if c, o, e := runCLI("", "install", "--auto-silent"); c != 0 || o != "" || e != "" { t.Fatalf("auto-silent: %d %q %q", c, o, e) }; if _, e := os.Stat(core.SnapshotCachePath("s1")); e == nil { t.Fatal("snapshot not invalidated") }; t.Setenv("PLUGIN_ROOT", "")

	imgP := filepath.Join(home, "t.png"); im := image.NewRGBA(image.Rect(0, 0, 16, 16)); im.Set(0, 0, color.RGBA{255, 0, 0, 255}); var pb bytes.Buffer; _ = png.Encode(&pb, im); _ = os.WriteFile(imgP, pb.Bytes(), 0o644)
	if c, _, e := runCLI("", "media", "stage", imgP, "--session", "s1", "--json"); c != 0 { t.Fatalf("stage: %s", e) }
	for _, argv := range [][]string{{"media", "ls", "--session", "s1", "--json"}, {"media", "pin", "#1", "--session", "s1", "--json"}, {"media", "preview", "#1", "--cols", "8", "--rows", "4", "--session", "s1"}, {"media", "view", "--dump", "--width", "60", "--height", "16", "--session", "s1"}, {"media", "optimize", imgP, "--out", filepath.Join(home, "o.png"), "--max-edge", "8", "--json"}, {"media", "status", "--session", "s1", "--json"}, {"media", "rm", "#1", "--session", "s1", "--json"}, {"media", "clear", "--session", "s1", "--json"}} { if c, _, e := runCLI("", argv...); c != 0 { t.Fatalf("%v: %s", argv, e) } }
	repo := filepath.Join(home, "repo"); _ = os.MkdirAll(repo, 0o755); _ = os.WriteFile(filepath.Join(repo, "a.txt"), []byte("v1\n"), 0o644)
	for _, ga := range [][]string{{"init", "-b", "main"}, {"config", "user.name", "T"}, {"config", "user.email", "t@e"}, {"config", "commit.gpgsign", "false"}, {"add", "."}, {"commit", "-m", "init"}} { cmd := exec.Command("git", ga...); cmd.Dir = repo; if o, e := cmd.CombinedOutput(); e != nil { t.Fatalf("git %v: %v %s", ga, e, o) } }
	_ = os.WriteFile(filepath.Join(repo, "a.txt"), []byte("v2\n"), 0o644); if c, _, e := runCLI("", "undo", "create", "c1", "--session", "s1", "--dir", repo, "--json"); c != 0 { t.Fatalf("undo create: %s", e) }
	_ = os.WriteFile(filepath.Join(repo, "a.txt"), []byte("v3\n"), 0o644)
	for _, argv := range [][]string{{"undo", "ls", "--session", "s1", "--dir", repo, "--json"}, {"undo", "diff", "1", "--session", "s1", "--dir", repo}, {"undo", "1", "--session", "s1", "--dir", repo, "--json"}, {"stash", "push", "draft", "--session", "s1", "--dir", repo, "--json"}, {"stash", "ls", "--json"}, {"stash", "pop", "--session", "s1", "--json"}, {"stash", "clear", "--json"}, {"config", "set", "theme", "nord", "--json"}, {"config", "get", "theme", "--json"}, {"config", "list", "--json"}, {"config", "path", "--all", "--json"}, {"config", "reset", "--json"}, {"preset", "compact", "--session", "s1", "--json"}, {"preset", "list", "--json"}, {"theme", "tokyo-night", "--session", "s1", "--json"}, {"theme", "list", "--json"}, {"action", "agy-hud://drawer/toggle/quota?s=s1", "--json"}, {"dock", "once", "--session", "s1", "--width", "100"}, {"dashboard", "--dump-tab", "1", "--session", "s1", "--width", "100", "--height", "30"}, {"install", "--bin", imgP, "--setup-links", "--json"}, {"doctor", "--json"}, {"setup-links", "--bin", imgP, "--json"}, {"uninstall", "--soft", "--json"}, {"bench", "--runs", "2", "--warmup", "0", "--in-process-only", "--json"}, {"--version"}, {"--help"}} {
		if c, _, e := runCLI("", argv...); c != 0 { t.Fatalf("%v: %s", argv, e) }
	}
	// Interactive clean uninstall log prompt: "n" preserves logs while deleting plugin files; "y" deletes logs & entire DataDir.
	t.Setenv("AGY_HUD_FORCE_PROMPT", "1")
	if c, _, e := runCLI("", "install", "--bin", imgP, "--json"); c != 0 { t.Fatalf("re-install before prompt test: %s", e) }
	if c, o, e := runCLI("n\n", "uninstall"); c != 0 || !strings.Contains(o, "[y/N]") || e != "" { t.Fatalf("prompt keep logs: %d %q %q", c, o, e) }
	if _, err := os.Stat(core.PluginLogPath()); err != nil { t.Fatalf("expected log preserved after 'n': %v", err) }
	if _, err := os.Stat(plugDir); !os.IsNotExist(err) { t.Fatalf("expected plugin dir removed after clean uninstall") }
	_ = os.MkdirAll(filepath.Join(plugDir, "bin"), 0o755); _ = os.WriteFile(filepath.Join(plugDir, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644)
	if c, _, e := runCLI("", "install", "--bin", imgP, "--json"); c != 0 { t.Fatalf("re-install before delete-logs prompt: %s", e) }
	if c, o, e := runCLI("y\n", "clean-uninstall"); c != 0 || !strings.Contains(o, "[y/N]") || e != "" { t.Fatalf("prompt delete logs: %d %q %q", c, o, e) }
	if _, err := os.Stat(dataDir); !os.IsNotExist(err) { t.Fatalf("expected entire dataDir removed after 'y', got err=%v", err) }
	t.Setenv("AGY_HUD_FORCE_PROMPT", "")
	if c, _, _ := runCLI("", "no-such-cmd"); c == 0 { t.Error("want non-zero for unknown subcommand") }
	apiDir := filepath.Join(home, "api"); _ = os.MkdirAll(filepath.Join(apiDir, "repos/redpeak5421/antigravity-hud/releases"), 0o755); _ = os.WriteFile(filepath.Join(apiDir, "repos/redpeak5421/antigravity-hud/releases/latest"), []byte(`{"tag_name":"v9.9.9"}`), 0o644)
	t.Setenv("AGY_HUD_GITHUB_API_URL", "file:///"+strings.TrimPrefix(filepath.ToSlash(apiDir), "/"))
	if c, o, e := runCLI("", "update", "--check", "--json"); c != 0 || !strings.Contains(o, "9.9.9") { t.Fatalf("update check: %d %s %s", c, o, e) }
	if !isNonInteractiveAgyArgs([]string{"--version"}) || isNonInteractiveAgyArgs([]string{"--model", "pro"}) { t.Error("isNonInteractiveAgyArgs") }
	t.Setenv("GEMINI_TEST_VAR", "1"); if len(collectWrapForwardEnv()) == 0 { t.Error("collectWrapForwardEnv") }

	// Windows agy.exe / agy.cmd resolution across %LOCALAPPDATA%, %USERPROFILE%\.local\bin, %APPDATA%\npm, PATHEXT
	winRoot := t.TempDir()
	localApp, appData, userProf := filepath.Join(winRoot, "LocalAppData"), filepath.Join(winRoot, "AppData"), filepath.Join(winRoot, "UserProf")
	t.Setenv("AGY_BIN", ""); t.Setenv("PATH", ""); t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD;.PS1")
	t.Setenv("LOCALAPPDATA", localApp); t.Setenv("APPDATA", appData); t.Setenv("USERPROFILE", userProf)
	npmCmd := filepath.Join(appData, "npm", "agy.cmd"); _ = os.MkdirAll(filepath.Dir(npmCmd), 0o755); _ = os.WriteFile(npmCmd, []byte("@echo off\r\n"), 0o755)
	if got := resolveAgyBinary("", "windows"); got != npmCmd { t.Fatalf("windows npm agy.cmd = %q, want %q", got, npmCmd) }
	laExe := filepath.Join(localApp, "Programs", "Antigravity", "agy.exe"); _ = os.MkdirAll(filepath.Dir(laExe), 0o755); _ = os.WriteFile(laExe, []byte("MZ"), 0o755)
	if got := resolveAgyBinary("", "windows"); got != laExe { t.Fatalf("windows localappdata agy.exe = %q, want %q", got, laExe) }
	upExe := filepath.Join(userProf, ".local", "bin", "agy.exe"); _ = os.MkdirAll(filepath.Dir(upExe), 0o755); _ = os.WriteFile(upExe, []byte("MZ"), 0o755)
	if got := resolveAgyBinary("", "windows"); got != upExe { t.Fatalf("windows userprofile agy.exe = %q, want %q", got, upExe) }
	if got := resolveAgyBinary(upExe, "windows"); got != laExe { t.Fatalf("windows skip-self = %q, want %q", got, laExe) }

	// Directory-mtime memoized screenshot detection (zero redundant ReadDir when unchanged, detects new screenshot)
	shotDir := filepath.Join(home, "Pictures", "Screenshots"); _ = os.MkdirAll(shotDir, 0o755)
	if s := fastLatestRecentScreenshot("s-shot"); s != nil { t.Fatalf("expected nil screenshot initially, got %+v", s) }
	if s := fastLatestRecentScreenshot("s-shot"); s != nil { t.Fatalf("expected cached nil screenshot, got %+v", s) }
	shotFile := filepath.Join(shotDir, "capture.png"); _ = os.WriteFile(shotFile, pb.Bytes(), 0o644)
	if s := fastLatestRecentScreenshot("s-shot"); s == nil || s.Name != "capture.png" { t.Fatalf("expected capture.png after dir mtime change, got %+v", s) }

	checkAST := func(path string, forbid ...string) {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly); if err != nil { t.Fatal(err) }
		for _, imp := range f.Imports { p := strings.Trim(imp.Path.Value, `"`); for _, fb := range forbid { if p == fb || strings.HasSuffix(p, "/"+fb) { t.Errorf("%s forbids import %q", path, p) } } }
	}
	checkAST("cmd_render_hook.go", "net/http", "internal/updater")
	for _, pkg := range []string{"../../internal/render", "../../internal/hooks", "../../internal/telemetry"} { es, _ := os.ReadDir(pkg); for _, e := range es { if strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go") { checkAST(filepath.Join(pkg, e.Name()), "net/http", "internal/updater") } } }
	es, _ := os.ReadDir("../../internal/updater"); for _, e := range es { if strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go") { checkAST(filepath.Join("../../internal/updater", e.Name()), "net/http", "crypto/tls") } }
}

func TestInjectAltScreenArgsAndSubcommands(t *testing.T) {
	for _, sub := range []string{"agent", "agents", "changelog", "install", "mcp", "mic-serve", "models", "remote-control", "update"} {
		if !isNonInteractiveAgyArgs([]string{sub}) { t.Fatalf("expected non-interactive subcommand %q", sub) }
	}
	if isNonInteractiveAgyArgs([]string{"-c"}) { t.Fatal("-c must remain interactive") }
	envOf := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }
	stPath := filepath.Join(t.TempDir(), "settings.json")
	_ = os.WriteFile(stPath, []byte(`{"model":"auto"}`), 0o600)

	// Windows uses ConPTY even without a terminal-specific environment marker.
	for _, env := range []map[string]string{{}, {"WT_SESSION": "id"}, {"TERM_PROGRAM": "vscode"}, {"TERM_PROGRAM": "WezTerm"}, {"ConEmuANSI": "ON"}} {
		got := injectAltScreenArgs("windows", []string{"-c"}, envOf(env), stPath)
		if len(got) != 3 || got[0] != "--settings" || got[1] != `{"altScreenMode":"always"}` || got[2] != "-c" {
			t.Fatalf("Windows %v: %q", env, got)
		}
	}
	// Other Unix terminals leave args untouched
	if got := injectAltScreenArgs("linux", []string{"-c"}, envOf(map[string]string{"TERM_PROGRAM": "WezTerm"}), stPath); len(got) != 1 || got[0] != "-c" {
		t.Fatalf("non-warp args=%v", got)
	}
	// Warp terminal injects --settings {"altScreenMode":"always"} before user args
	for _, wenv := range []map[string]string{{"TERM_PROGRAM": "WarpTerminal"}, {"WARP_IS_LOCAL_SHELL_SESSION": "1"}, {"WARP_TERMINAL_SESSION_UUID": "abc"}} {
		got := injectAltScreenArgs("linux", []string{"-c"}, envOf(wenv), stPath)
		if len(got) != 3 || got[0] != "--settings" || got[1] != `{"altScreenMode":"always"}` || got[2] != "-c" {
			t.Fatalf("warp %v args=%v", wenv, got)
		}
	}
	// Respects AGY_HUD_ALTSCREEN=0 opt-out
	if got := injectAltScreenArgs("linux", []string{"-c"}, envOf(map[string]string{"TERM_PROGRAM": "WarpTerminal", "AGY_HUD_ALTSCREEN": "0"}), stPath); len(got) != 1 {
		t.Fatalf("opt-out args=%v", got)
	}
	// Respects explicit CLI --settings
	if got := injectAltScreenArgs("linux", []string{"--settings", `{"altScreenMode":"never"}`}, envOf(map[string]string{"TERM_PROGRAM": "WarpTerminal"}), stPath); len(got) != 2 {
		t.Fatalf("explicit --settings args=%v", got)
	}
	if got := injectAltScreenArgs("linux", []string{"--settings=foo.json"}, envOf(map[string]string{"TERM_PROGRAM": "WarpTerminal"}), stPath); len(got) != 1 {
		t.Fatalf("explicit --settings= args=%v", got)
	}
	// settings.json "auto" still upgrades to "always" in Warp; explicit "never"/"always" is respected unless AGY_HUD_ALTSCREEN forces it
	_ = os.WriteFile(stPath, []byte(`{"altScreenMode":"auto"}`), 0o600)
	if got := injectAltScreenArgs("linux", []string{"-c"}, envOf(map[string]string{"TERM_PROGRAM": "WarpTerminal"}), stPath); len(got) != 3 || got[0] != "--settings" || got[1] != `{"altScreenMode":"always"}` {
		t.Fatalf("settings.json auto args=%v", got)
	}
	_ = os.WriteFile(stPath, []byte(`{"altScreenMode":"never"}`), 0o600)
	if got := injectAltScreenArgs("linux", []string{"-c"}, envOf(map[string]string{"TERM_PROGRAM": "WarpTerminal"}), stPath); len(got) != 1 {
		t.Fatalf("settings.json never args=%v", got)
	}
	if got := injectAltScreenArgs("linux", []string{"-c"}, envOf(map[string]string{"AGY_HUD_ALTSCREEN": "always"}), stPath); len(got) != 3 || got[0] != "--settings" {
		t.Fatalf("force env args=%v", got)
	}
}
