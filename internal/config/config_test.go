package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

func TestLayeredPartialMergePreservesBooleansAndHandlesCorruptJSON(t *testing.T) {
	tmpPluginData := t.TempDir()
	tmpAppData := t.TempDir()
	tmpProject := t.TempDir()

	t.Setenv("AGY_HUD_DATA_DIR", "")
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("AGY_HUD_PRESET", "")
	t.Setenv("AGY_HUD_THEME", "")
	t.Setenv("AGY_HUD_LANG", "")
	t.Setenv("AGY_HUD_LANGUAGE", "")
	t.Setenv("NO_COLOR", "")
	t.Setenv("PLUGIN_DATA", tmpPluginData)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmpAppData)

	// Layer 1: Global user config sets preset="full" and overrides ONLY display.showCost=false
	// plus integer 256-color token in colors.warning.
	userCfgPath := filepath.Join(tmpPluginData, "config.json")
	userJSON := `{
	  "preset": "full",
	  "theme": "grok-neon",
	  "display": {
	    "showCost": false
	  },
	  "colors": {
	    "warning": 214,
	    "accent": "#cba6f7"
	  }
	}`
	if err := os.WriteFile(userCfgPath, []byte(userJSON), 0o600); err != nil {
		t.Fatalf("write userCfg failed: %v", err)
	}

	// Layer 2: Corrupt JSON in ~/.gemini/antigravity-cli/hud/config.json — MUST NOT crash or wipe Layer 1!
	corruptPath := filepath.Join(tmpAppData, "hud", "config.json")
	if err := os.MkdirAll(filepath.Dir(corruptPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(corruptPath, []byte("{broken json!!!"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Layer 3: Repo override `.antigravity-hud.json` sets git.showFileStats=false and pathLevels="full"
	// without specifying any other booleans!
	repoCfgPath := filepath.Join(tmpProject, ".antigravity-hud.json")
	repoJSON := `{
	  "pathLevels": "full",
	  "git": {
	    "showFileStats": false
	  },
	  "thresholds": {
	    "contextWarning": 95,
	    "contextCompactSoon": 80,
	    "contextCritical": 90
	  }
	}`
	if err := os.WriteFile(repoCfgPath, []byte(repoJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := Load(tmpProject)

	// Verify Layer 1 preset="full" booleans survived Layer 3's partial JSON!
	if cfg.Preset != core.PresetFull {
		t.Fatalf("Preset = %q, want full", cfg.Preset)
	}
	if !cfg.Display.ShowTokenBreakdown || !cfg.Display.ShowConfigCounts || !cfg.Display.ShowModel {
		t.Fatalf("unspecified booleans were clobbered: %+v", cfg.Display)
	}
	if cfg.Display.ShowCost {
		t.Fatalf("expected explicit showCost=false from Layer 1 to stick")
	}
	if cfg.Git.ShowFileStats {
		t.Fatalf("expected explicit git.showFileStats=false from Layer 3 to stick")
	}
	if !cfg.Git.ShowDirty || !cfg.Git.ShowAheadBehind {
		t.Fatalf("unspecified git booleans were clobbered: %+v", cfg.Git)
	}
	if cfg.PathLevels != 0 {
		t.Fatalf("expected pathLevels=\"full\" -> 0, got %d", cfg.PathLevels)
	}
	if cfg.Colors.Warning != "214" || cfg.Colors.Accent != "#cba6f7" {
		t.Fatalf("unexpected colors merge: %+v", cfg.Colors)
	}
	// Verify monotonic threshold clamping when warning(95) > compactSoon(80)
	if cfg.Thresholds.ContextCompactSoon < cfg.Thresholds.ContextWarning || cfg.Thresholds.ContextCritical < cfg.Thresholds.ContextCompactSoon {
		t.Fatalf("expected monotonic threshold repair, got %+v", cfg.Thresholds)
	}

	// Verify env overrides: AGY_HUD_PRESET, AGY_HUD_THEME, NO_COLOR
	t.Setenv("AGY_HUD_PRESET", "zen")
	t.Setenv("AGY_HUD_THEME", "nord")
	t.Setenv("NO_COLOR", "1")
	envCfg := Load(tmpProject)
	if envCfg.Preset != core.PresetZen || envCfg.Theme != "nord" || envCfg.OSC8Links || envCfg.OSC8Actions {
		t.Fatalf("unexpected env overrides: preset=%q theme=%q osc8=%v/%v", envCfg.Preset, envCfg.Theme, envCfg.OSC8Links, envCfg.OSC8Actions)
	}
}

func TestSaveSetKeyAndListKeys(t *testing.T) {
	tmpPluginData := t.TempDir()
	t.Setenv("AGY_HUD_DATA_DIR", "")
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("PLUGIN_DATA", tmpPluginData)

	cfg := core.DefaultConfig()
	if err := SetKey(&cfg, "theme", "tokyo-night"); err != nil {
		t.Fatalf("SetKey theme failed: %v", err)
	}
	if err := SetKey(&cfg, "display.barStyle", "braille"); err != nil {
		t.Fatalf("SetKey barStyle failed: %v", err)
	}
	if err := SetKey(&cfg, "git.showStash", "true"); err != nil {
		t.Fatalf("SetKey git.showStash failed: %v", err)
	}
	if err := SetKey(&cfg, "preset", "invalid-preset"); err == nil {
		t.Fatalf("expected error on invalid preset")
	}
	if err := SetKey(&cfg, "unknown.key", "123"); err == nil {
		t.Fatalf("expected error on unknown key")
	}

	if err := SaveUserConfig(cfg); err != nil {
		t.Fatalf("SaveUserConfig failed: %v", err)
	}

	reloaded := Load("")
	if reloaded.Theme != "tokyo-night" || reloaded.Display.BarStyle != core.BarStyleBraille || !reloaded.Git.ShowStash {
		t.Fatalf("reloaded config mismatch: %+v", reloaded)
	}

	keys := ListKeys(reloaded)
	if len(keys) < 40 {
		t.Fatalf("expected >=40 listed keys, got %d", len(keys))
	}
	if v, ok := GetKey(reloaded, "display.barStyle"); !ok || v != "braille" {
		t.Fatalf("GetKey(display.barStyle) = %q, %v", v, ok)
	}
}

func TestLanguageConfigLoadEnvOverridesAndKeys(t *testing.T) {
	tmpPluginData := t.TempDir()
	tmpAppData := t.TempDir()
	tmpProject := t.TempDir()

	t.Setenv("AGY_HUD_DATA_DIR", "")
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("AGY_HUD_PRESET", "")
	t.Setenv("AGY_HUD_THEME", "")
	t.Setenv("AGY_HUD_LANG", "")
	t.Setenv("AGY_HUD_LANGUAGE", "")
	t.Setenv("NO_COLOR", "")
	t.Setenv("PLUGIN_DATA", tmpPluginData)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmpAppData)

	// Default when no config files exist.
	defCfg := Load(tmpProject)
	if defCfg.Language != "en" {
		t.Fatalf("default Load().Language = %q, want en", defCfg.Language)
	}

	// File merge + alias normalization.
	userCfgPath := filepath.Join(tmpPluginData, "config.json")
	if err := os.WriteFile(userCfgPath, []byte(`{"language": "zh_CN", "preset": "compact"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	fileCfg := Load(tmpProject)
	if fileCfg.Language != "zh-CN" || fileCfg.Preset != core.PresetCompact {
		t.Fatalf("file Load() mismatch: lang=%q preset=%q", fileCfg.Language, fileCfg.Preset)
	}

	// Repo override with another alias.
	repoCfgPath := filepath.Join(tmpProject, ".antigravity-hud.json")
	if err := os.WriteFile(repoCfgPath, []byte(`{"language": "zh-Hant"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	repoCfg := Load(tmpProject)
	if repoCfg.Language != "zh-TW" {
		t.Fatalf("repo Load().Language = %q, want zh-TW", repoCfg.Language)
	}

	// Env override: AGY_HUD_LANGUAGE.
	t.Setenv("AGY_HUD_LANGUAGE", "ja-JP")
	envLangCfg := Load(tmpProject)
	if envLangCfg.Language != "ja" {
		t.Fatalf("AGY_HUD_LANGUAGE Load().Language = %q, want ja", envLangCfg.Language)
	}

	// Env override: AGY_HUD_LANG.
	t.Setenv("AGY_HUD_LANG", "kr")
	envShortCfg := Load(tmpProject)
	if envShortCfg.Language != "ko" {
		t.Fatalf("AGY_HUD_LANG Load().Language = %q, want ko", envShortCfg.Language)
	}

	// Validate falls back to "en" on unknown language.
	bad := core.DefaultConfig()
	bad.Language = "klingon"
	if validated := Validate(bad); validated.Language != "en" {
		t.Fatalf("Validate(unknown).Language = %q, want en", validated.Language)
	}

	// SetKey / GetKey / ListKeys for language (including aliases and error on unknown).
	cfg := core.DefaultConfig()
	if err := SetKey(&cfg, "language", "zh"); err != nil {
		t.Fatalf("SetKey(language, zh) failed: %v", err)
	}
	if cfg.Language != "zh-CN" {
		t.Fatalf("cfg.Language = %q, want zh-CN", cfg.Language)
	}
	if err := SetKey(&cfg, "lang", "de-DE"); err != nil {
		t.Fatalf("SetKey(lang, de-DE) failed: %v", err)
	}
	if v, ok := GetKey(cfg, "language"); !ok || v != "de" {
		t.Fatalf("GetKey(language) = %q, %v; want de, true", v, ok)
	}
	if v, ok := GetKey(cfg, "lang"); !ok || v != "de" {
		t.Fatalf("GetKey(lang) = %q, %v; want de, true", v, ok)
	}
	if err := SetKey(&cfg, "language", "xx-invalid"); err == nil {
		t.Fatalf("expected SetKey(language, xx-invalid) to fail")
	}

	foundLangKey := false
	for _, entry := range ListKeys(cfg) {
		if entry.Key == "language" && entry.Value == "de" {
			foundLangKey = true
			break
		}
	}
	if !foundLangKey {
		t.Fatalf("ListKeys did not contain language=de")
	}
}
