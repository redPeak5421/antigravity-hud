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

func TestConfigV066IconsLinesBarsAndQuota(t *testing.T) {
	tmp, app, proj := t.TempDir(), t.TempDir(), t.TempDir()
	for _, k := range []string{"AGY_HUD_DATA_DIR", "AGY_HUD_CONFIG", "AGY_HUD_PRESET", "AGY_HUD_THEME", "AGY_HUD_LANG", "AGY_HUD_LANGUAGE", "NO_COLOR"} { t.Setenv(k, "") }
	t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", app)

	_ = os.WriteFile(filepath.Join(tmp, "config.json"), []byte(`{
		"lines": ["{model_name} | {project}", "{context_bar} | {quota_bar}"],
		"elementOrder": ["model", "plan", "quota_bar", "context_bar", "cost"],
		"display": {"barStyle": "slant", "barWidth": 99, "barHeight": 2, "quotaDisplay": "bar", "quotaBarWidth": 10, "quotaBarStyle": "capsule", "showPlanTier": true},
		"icons": {"context": "🧬", "quota": "⚡", "git": "none"}
	}`), 0o600)

	cfg := Load(proj)
	if len(cfg.Lines) != 2 || cfg.Lines[0] != "{model_name} | {project}" { t.Fatalf("lines load: %#v", cfg.Lines) }
	if cfg.Display.BarStyle != core.BarStyleParallelogram || cfg.Display.BarWidth != 40 || cfg.Display.BarHeight != 2 || cfg.Display.QuotaDisplay != "bar" || cfg.Display.QuotaBarWidth != 10 || cfg.Display.QuotaBarStyle != core.BarStylePill || !cfg.Display.ShowPlanTier {
		t.Fatalf("display load: %+v", cfg.Display)
	}
	if cfg.Icons.Context != "🧬" || cfg.Icons.Quota != "⚡" || cfg.Icons.Git != "none" { t.Fatalf("icons load: %+v", cfg.Icons) }
	if len(cfg.ElementOrder) < 5 || cfg.ElementOrder[1] != "plan" || cfg.ElementOrder[2] != "quota_bar" { t.Fatalf("elementOrder atomic: %#v", cfg.ElementOrder) }

	c := core.DefaultConfig()
	for _, bs := range core.BuiltInBarStyles {
		if err := SetKey(&c, "display.barStyle", string(bs)); err != nil || c.Display.BarStyle != bs { t.Fatalf("barStyle %s: %v", bs, err) }
	}
	if SetKey(&c, "icons.brain", "🔮") != nil || c.Icons.Context != "🔮" { t.Fatalf("icons.brain alias: %+v", c.Icons) }
	if SetKey(&c, "icons.battery", "🔥") != nil || c.Icons.Quota != "🔥" { t.Fatalf("icons.battery alias: %+v", c.Icons) }
	if SetKey(&c, "icons.folder", "📂") != nil || c.Icons.Project != "📂" { t.Fatalf("icons.folder alias: %+v", c.Icons) }
	if SetKey(&c, "usageDisplay", "bar-percent") != nil || c.Display.QuotaDisplay != "bar-percent" { t.Fatalf("usageDisplay alias: %+v", c.Display) }
	if SetKey(&c, "showPlan", "false") != nil || c.Display.ShowPlanTier { t.Fatalf("showPlan alias: %+v", c.Display) }
	if SetKey(&c, "display.barHeight", "3") != nil || c.Display.BarHeight != 3 { t.Fatalf("barHeight=3") }
	if SetKey(&c, "display.barHeight", "4") == nil { t.Fatal("expected barHeight=4 rejection") }
	if SetKey(&c, "display.quotaDisplay", "bogus") == nil { t.Fatal("expected quotaDisplay=bogus rejection") }
	if SetKey(&c, "display.toastStyle", "float") != nil || c.Display.ToastStyle != "bubble" { t.Fatalf("toastStyle alias float: %+v", c.Display) }
	if SetKey(&c, "toastStyle", "line") != nil || c.Display.ToastStyle != "line" { t.Fatalf("toastStyle line: %+v", c.Display) }
	if SetKey(&c, "display.toastStyle", "inline") != nil || c.Display.ToastStyle != "inline" { t.Fatalf("toastStyle inline: %+v", c.Display) }
	if SetKey(&c, "display.toastStyle", "off") != nil || c.Display.ToastStyle != "off" { t.Fatalf("toastStyle off: %+v", c.Display) }
	if SetKey(&c, "display.toastStyle", "bogus") == nil { t.Fatal("expected toastStyle=bogus rejection") }
	if SetKey(&c, "lines", "{model_name} | {project} ;; {plan} {quota_bar}") != nil || len(c.Lines) != 2 { t.Fatalf("SetKey lines: %#v", c.Lines) }
	if v, ok := GetKey(c, "icons.context"); !ok || v != "🔮" { t.Fatalf("GetKey icons.context: %q %v", v, ok) }
	if v, ok := GetKey(c, "lines"); !ok || v == "" { t.Fatalf("GetKey lines: %q %v", v, ok) }
	if SetKey(&c, "lines", "") != nil || len(c.Lines) != 0 { t.Fatalf("clear lines: %#v", c.Lines) }
}
func BenchmarkLoad(b *testing.B)   { tmp := b.TempDir(); b.Setenv("PLUGIN_DATA", tmp); b.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); b.Setenv("AGY_HUD_DATA_DIR", ""); b.Setenv("AGY_HUD_CONFIG", ""); _ = SaveUserConfig(core.DefaultConfig()); b.ResetTimer(); for b.Loop() { _ = Load("") } }
func BenchmarkGetKey(b *testing.B) { cfg := core.DefaultConfig(); for b.Loop() { _, _ = GetKey(cfg, "display.barStyle") } }
