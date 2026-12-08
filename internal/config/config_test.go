package config
import ("os"; "path/filepath"; "testing"; "github.com/redpeak5421/antigravity-hud/internal/core")
func TestConfigMergeSaveKeysAndLanguage(t *testing.T) {
	tmp, app, proj := t.TempDir(), t.TempDir(), t.TempDir()
	for _, k := range []string{"AGY_HUD_DATA_DIR", "AGY_HUD_CONFIG", "AGY_HUD_PRESET", "AGY_HUD_THEME", "AGY_HUD_LANG", "AGY_HUD_LANGUAGE", "NO_COLOR"} { t.Setenv(k, "") }
	t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", app)
	if Load(proj).Language != "en" { t.Fatalf("default lang") }
	_ = os.WriteFile(filepath.Join(tmp, "config.json"), []byte(`{"preset":"full","theme":"grok-neon","language":"zh_CN","display":{"showCost":false},"colors":{"warning":214,"accent":"#cba6f7"}}`), 0o600)
	_ = os.MkdirAll(filepath.Join(app, "hud"), 0o700); _ = os.WriteFile(filepath.Join(app, "hud", "config.json"), []byte("{broken!!!"), 0o600)
	_ = os.WriteFile(filepath.Join(proj, ".antigravity-hud.json"), []byte(`{"pathLevels":"full","language":"zh-Hant","git":{"showFileStats":false},"thresholds":{"contextWarning":95,"contextCompactSoon":80,"contextCritical":90}}`), 0o600)
	cfg := Load(proj)
	if cfg.Preset != core.PresetFull || !cfg.Display.ShowTokenBreakdown || cfg.Display.ShowCost || cfg.Git.ShowFileStats || !cfg.Git.ShowDirty || cfg.PathLevels != 0 || cfg.Colors.Warning != "214" || cfg.Language != "zh-TW" || cfg.Thresholds.ContextCompactSoon < 95 || cfg.Thresholds.ContextCritical < 95 { t.Fatalf("merge: %+v", cfg) }
	t.Setenv("AGY_HUD_PRESET", "zen"); t.Setenv("AGY_HUD_THEME", "nord"); t.Setenv("AGY_HUD_LANGUAGE", "ja-JP"); t.Setenv("NO_COLOR", "1")
	if ec := Load(proj); ec.Preset != core.PresetZen || ec.Theme != "nord" || ec.Language != "ja" || ec.OSC8Links || ec.OSC8Actions { t.Fatalf("env") }
	t.Setenv("AGY_HUD_LANG", "kr"); if Load(proj).Language != "ko" { t.Fatalf("lang env") }
	for _, k := range []string{"AGY_HUD_PRESET", "AGY_HUD_THEME", "AGY_HUD_LANG", "AGY_HUD_LANGUAGE", "NO_COLOR"} { t.Setenv(k, "") }
	c := core.DefaultConfig()
	if SetKey(&c, "theme", "tokyo-night") != nil || SetKey(&c, "display.barStyle", "braille") != nil || SetKey(&c, "git.showStash", "true") != nil || SetKey(&c, "lang", "de-DE") != nil || SetKey(&c, "preset", "bad") == nil || SetKey(&c, "language", "xx") == nil || SetKey(&c, "unknown.k", "1") == nil { t.Fatalf("SetKey") }
	if err := SaveUserConfig(c); err != nil { t.Fatal(err) }
	rl := Load(""); if rl.Theme != "tokyo-night" || rl.Display.BarStyle != core.BarStyleBraille || !rl.Git.ShowStash || rl.Language != "de" || len(ListKeys(rl)) < 40 { t.Fatalf("reload") }
	if v, ok := GetKey(rl, "display.barStyle"); !ok || v != "braille" { t.Fatalf("GetKey") }
	if v, ok := GetKey(rl, "lang"); !ok || v != "de" { t.Fatalf("GetKey lang") }
	bad := core.DefaultConfig(); bad.Language = "klingon"; if Validate(bad).Language != "en" { t.Fatalf("Validate") }
}
func BenchmarkLoad(b *testing.B)   { tmp := b.TempDir(); b.Setenv("PLUGIN_DATA", tmp); b.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); b.Setenv("AGY_HUD_DATA_DIR", ""); b.Setenv("AGY_HUD_CONFIG", ""); _ = SaveUserConfig(core.DefaultConfig()); b.ResetTimer(); for b.Loop() { _ = Load("") } }
func BenchmarkGetKey(b *testing.B) { cfg := core.DefaultConfig(); for b.Loop() { _, _ = GetKey(cfg, "display.barStyle") } }
