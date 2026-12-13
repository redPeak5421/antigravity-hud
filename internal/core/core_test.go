package core

import ("encoding/json"; "errors"; "os"; "path/filepath"; "runtime"; "strings"; "testing"; "time")

func TestCoreStdinHooksPresetsLanguagesPathsIO(t *testing.T) {
	raw := "\xef\xbb\xbf" + `{"cwd":"/a","session_id":"s1","conversation_id":"c1","model":{"id":"m","display_name":"M","effort":"high"},"workspace":{"current_dir":"/a/sub","project_dir":"/a"},"context_window":{"context_window_size":1000,"current_usage":{"cache_read_input_tokens":42}},"quota":{"p":{"remaining_fraction":0.8,"reset_in_seconds":90}},"agent_state":"tool_use","terminal_width":120,"vim":{"mode":"INSERT"},"cost":{"total_usd":0.05}}`
	st, err := ParseStatusLineStdin(strings.NewReader(raw))
	if err != nil || st.EffectiveSessionID() != "c1" || st.EffectiveProjectDir() != "/a" || st.EffectiveCurrentDir() != "/a/sub" || !st.IsActiveTurn() || st.ContextWindow.CurrentUsage.CacheReadInputTokens != 42 { t.Fatalf("status: %+v %v", st, err) }
	if e, err := ParseStatusLineStdin(strings.NewReader(" \n")); err != nil || e == nil { t.Fatalf("empty stdin: %+v %v", e, err) }
	hk, err := ParseHookStdin(strings.NewReader(`{"conversationId":"c1","workspacePaths":["/repo"],"toolCall":{"name":"edit_file"}}`))
	if err != nil || hk.EffectiveConversationID() != "c1" || hk.EffectiveProjectDir() != "/repo" || hk.ToolCall.Name != "edit_file" { t.Fatalf("hook: %+v %v", hk, err) }
	if b, _ := json.Marshal(NewUserMarkdownHookOutput("md", "")); !strings.Contains(string(b), `"systemMessage":""`) || !strings.Contains(string(b), `"user_markdown":"md"`) { t.Fatalf("hook out: %s", b) }
	if b, _ := json.Marshal(NewAllowHookOutput()); string(b) != `{"decision":"allow"}` { t.Fatalf("allow: %s", b) }
	for _, p := range []Preset{PresetZen, PresetCompact, PresetStandard, PresetFull} { if pc := PresetConfig(p); pc.OSC8Links || pc.OSC8Actions || pc.Display.ShowClipboard || pc.Display.ShowRecentScreenshots { t.Fatalf("preset %s", p) } }
	if NextPreset(PresetCompact) != PresetStandard || NextPreset(PresetStandard) != PresetFull || NextPreset(PresetFull) != PresetCompact || NextPreset(PresetZen) != PresetStandard || NormalizePreset("minimal") != PresetZen || NextTheme("antigravity") != "grok-neon" || NextLanguage("zh_CN") != "zh-TW" { t.Fatalf("cycles") }
	for k, w := range map[string]string{"": "en", "zh_CN.UTF-8": "zh-CN", "zh-Hant": "zh-TW", "jp": "ja", "kr": "ko", "ru-RU": "ru", "fr-FR": "fr", "de-DE": "de", "unknown": "en"} { if NormalizeLanguage(k) != w { t.Fatalf("lang %q", k) } }
	if !DrawerQuota.IsValid() || DrawerKind("bad").IsValid() || !(Rect{X: 1, Y: 1, W: 2, H: 1}).Contains(2, 1) || (Rect{X: 1, Y: 1, W: 2, H: 1}).Contains(3, 1) || !IsEphemeralSessionID("pending-x") || IsEphemeralSessionID("conv-1") { t.Fatalf("helpers") }
	tmp, app, proj := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("AGY_HUD_DATA_DIR", ""); t.Setenv("AGY_HUD_CONFIG", ""); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", app)
	if len(ConfigPaths(proj)) != 4 || !strings.HasPrefix(BrainDir("../../etc/passwd"), filepath.Join(app, "brain")+string(filepath.Separator)) { t.Fatalf("paths") }
	sp := SessionStatePath("c1"); if err := WriteJSONAtomic(sp, SessionUIState{ConversationID: "c1", ActivePreset: PresetCompact, UpdatedAt: time.Now().UTC()}); err != nil { t.Fatal(err) }
	if info, err := os.Stat(sp); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) { t.Fatalf("perm") }
	var dec SessionUIState; if err := ReadJSONSafe(sp, &dec); err != nil || dec.ActivePreset != PresetCompact { t.Fatalf("read") }
	if !errors.Is(ReadJSONSafe(filepath.Join(tmp, "missing.json"), &dec), os.ErrNotExist) { t.Fatalf("missing") }
	if v, ok := ReadJSONOptional(filepath.Join(tmp, "missing.json"), PresetZen); ok || v != PresetZen { t.Fatalf("opt") }
	if err := AppendJSONL(CheckpointsLogPath("c1"), CheckpointEntry{Turn: 1, CommitSHA: "a"}); err != nil { t.Fatal(err) }
}

func TestDefaultDataDirPrefersAppDataPluginData(t *testing.T) {
	h2 := t.TempDir()
	t.Setenv("HOME", h2); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", ""); t.Setenv("AGY_GEMINI_CONFIG_DIR", ""); t.Setenv("AGY_HUD_DATA_DIR", ""); t.Setenv("PLUGIN_DATA", "")
	wantCfg := filepath.Join(h2, ".gemini", "config", "plugin_data", PluginName)
	if got := DataDir(); got != wantCfg { t.Fatalf("default DataDir without appData dir = %q, want %q", got, wantCfg) }
	wantApp := filepath.Join(h2, ".gemini", "antigravity-cli", "plugin_data", PluginName)
	if err := os.MkdirAll(wantApp, 0o755); err != nil { t.Fatal(err) }
	pathCache.Store(nil)
	if got := DataDir(); got != wantApp { t.Fatalf("default DataDir with existing appData plugin_data = %q, want %q", got, wantApp) }
	t.Setenv("AGY_GEMINI_CONFIG_DIR", filepath.Join(h2, "custom-cfg"))
	if got := DataDir(); got != filepath.Join(h2, "custom-cfg", "plugin_data", PluginName) { t.Fatalf("explicit AGY_GEMINI_CONFIG_DIR DataDir = %q", got) }
}
func BenchmarkSanitizeID(b *testing.B)  { for b.Loop() { _ = SanitizeID("871432cd-1bef-42e7-9122-ba8e677c5680") } }
func BenchmarkConfigPaths(b *testing.B) { for b.Loop() { _ = ConfigPaths("/Users/dev/project") } }
