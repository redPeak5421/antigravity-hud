package i18n

import (
	"reflect"
	"strings"
	"testing"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/width"
)

func TestAllLanguagesOrderAndShortLabels(t *testing.T) {
	langs := AllLanguages()
	wantCodes := []string{"en", "zh-CN", "zh-TW", "ja", "ko", "ru", "fr", "de"}
	wantShort := []string{"EN", "简中", "繁中", "日本語", "한국어", "Рус", "FR", "DE"}

	if len(langs) != len(wantCodes) {
		t.Fatalf("AllLanguages() len = %d, want %d", len(langs), len(wantCodes))
	}
	if len(core.BuiltInLanguages) != len(langs) {
		t.Fatalf("core.BuiltInLanguages len = %d != AllLanguages() len = %d", len(core.BuiltInLanguages), len(langs))
	}
	for i, info := range langs {
		if info.Code != wantCodes[i] || info.Code != core.BuiltInLanguages[i] {
			t.Errorf("langs[%d].Code = %q, want %q", i, info.Code, wantCodes[i])
		}
		if info.ShortLabel != wantShort[i] {
			t.Errorf("langs[%d].ShortLabel = %q, want %q", i, info.ShortLabel, wantShort[i])
		}
		if strings.TrimSpace(info.NativeName) == "" {
			t.Errorf("langs[%d].NativeName is empty", i)
		}
		byCode := LanguageByCode(info.Code)
		if byCode != info {
			t.Errorf("LanguageByCode(%q) = %+v, want %+v", info.Code, byCode, info)
		}
	}

	// Verify AllLanguages returns a defensive copy.
	langs[0].Code = "mutated"
	if AllLanguages()[0].Code != "en" {
		t.Fatalf("AllLanguages() did not return a defensive copy")
	}
}

func TestCatalogCompletenessAndFormatSpecifiersAcrossAllLanguages(t *testing.T) {
	enCat := Lookup("en")
	enVal := reflect.ValueOf(enCat)
	enType := enVal.Type()

	for _, lang := range AllLanguages() {
		cat := Lookup(lang.Code)
		if cat.Code != lang.Code {
			t.Errorf("Lookup(%q).Code = %q, want %q", lang.Code, cat.Code, lang.Code)
		}
		if cat.NativeName != lang.NativeName {
			t.Errorf("Lookup(%q).NativeName = %q, want %q", lang.Code, cat.NativeName, lang.NativeName)
		}
		if cat.ShortLabel != lang.ShortLabel {
			t.Errorf("Lookup(%q).ShortLabel = %q, want %q", lang.Code, cat.ShortLabel, lang.ShortLabel)
		}

		v := reflect.ValueOf(cat)
		for i := 0; i < v.NumField(); i++ {
			field := enType.Field(i)
			if field.Type.Kind() != reflect.String {
				continue
			}
			got := v.Field(i).String()
			if strings.TrimSpace(got) == "" {
				t.Errorf("Catalog[%s].%s is empty", lang.Code, field.Name)
			}
			if strings.HasSuffix(field.Name, "Fmt") {
				wantVerbs := extractFormatVerbs(enVal.Field(i).String())
				gotVerbs := extractFormatVerbs(got)
				if wantVerbs != gotVerbs {
					t.Errorf("Catalog[%s].%s format verbs = %q, want %q (en=%q, got=%q)",
						lang.Code, field.Name, gotVerbs, wantVerbs, enVal.Field(i).String(), got)
				}
			}
		}
	}
}

func TestLookupAliasesAndFallback(t *testing.T) {
	cases := map[string]string{
		"":            "en",
		"   ":         "en",
		"unknown":     "en",
		"klingon":     "en",
		"en":          "en",
		"EN-US":       "en",
		"zh":          "zh-CN",
		"zh_CN":       "zh-CN",
		"zh-Hans":     "zh-CN",
		"cn":          "zh-CN",
		"zh-SG":       "zh-CN",
		"zh_TW":       "zh-TW",
		"zh-Hant":     "zh-TW",
		"tw":          "zh-TW",
		"hk":          "zh-TW",
		"zh-HK":       "zh-TW",
		"jp":          "ja",
		"ja-JP":       "ja",
		"kr":          "ko",
		"ko-KR":       "ko",
		"ru-RU":       "ru",
		"fr-FR":       "fr",
		"de-DE":       "de",
		"ZH_cn.UTF-8": "zh-CN",
	}
	for input, wantCode := range cases {
		got := Lookup(input)
		if got.Code != wantCode {
			t.Errorf("Lookup(%q).Code = %q, want %q", input, got.Code, wantCode)
		}
		wantCat := Lookup(wantCode)
		if got != wantCat {
			t.Errorf("Lookup(%q) != Lookup(%q)", input, wantCode)
		}
	}
}

func TestNonEnglishLanguagesGenuinelyTranslateCoreLabels(t *testing.T) {
	en := Lookup("en")
	for _, lang := range AllLanguages() {
		if lang.Code == "en" {
			continue
		}
		cat := Lookup(lang.Code)
		checks := []struct {
			name string
			en   string
			got  string
		}{
			{"DrawerQuotaTitle", en.DrawerQuotaTitle, cat.DrawerQuotaTitle},
			{"DrawerMediaTitle", en.DrawerMediaTitle, cat.DrawerMediaTitle},
			{"DrawerThemeTitle", en.DrawerThemeTitle, cat.DrawerThemeTitle},
			{"DashTitle", en.DashTitle, cat.DashTitle},
			{"DashTab1Full", en.DashTab1Full, cat.DashTab1Full},
			{"DashTab2Full", en.DashTab2Full, cat.DashTab2Full},
			{"DashTab3Full", en.DashTab3Full, cat.DashTab3Full},
			{"DashTab4Full", en.DashTab4Full, cat.DashTab4Full},
			{"Tab3MediaHeader", en.Tab3MediaHeader, cat.Tab3MediaHeader},
			{"Tab3MediaEmpty", en.Tab3MediaEmpty, cat.Tab3MediaEmpty},
			{"DrawerMediaEmpty", en.DrawerMediaEmpty, cat.DrawerMediaEmpty},
			{"Tab4GlobalAgentsHeader", en.Tab4GlobalAgentsHeader, cat.Tab4GlobalAgentsHeader},
			{"Tab4NoGlobalSessions", en.Tab4NoGlobalSessions, cat.Tab4NoGlobalSessions},
			{"LabelLanguage", en.LabelLanguage, cat.LabelLanguage},
			{"LanguageScopeNote", en.LanguageScopeNote, cat.LanguageScopeNote},
			{"LightboxTitle", en.LightboxTitle, cat.LightboxTitle},
			{"ViewerTitle", en.ViewerTitle, cat.ViewerTitle},
			{"ViewerModeBlock", en.ViewerModeBlock, cat.ViewerModeBlock},
			{"ViewerBtnFit", en.ViewerBtnFit, cat.ViewerBtnFit},
			{"ViewerBtnPin", en.ViewerBtnPin, cat.ViewerBtnPin},
			{"ViewerBtnPinned", en.ViewerBtnPinned, cat.ViewerBtnPinned},
			{"ViewerFooterHelp", en.ViewerFooterHelp, cat.ViewerFooterHelp},
			{"ViewerPanHelp", en.ViewerPanHelp, cat.ViewerPanHelp},
			{"MediaMetaSize", en.MediaMetaSize, cat.MediaMetaSize},
			{"BtnDelete", en.BtnDelete, cat.BtnDelete},
			{"BtnSave", en.BtnSave, cat.BtnSave},
			{"Tab4TogglesHeader", en.Tab4TogglesHeader, cat.Tab4TogglesHeader},
			{"ToggleShowModel", en.ToggleShowModel, cat.ToggleShowModel},
		}
		for _, c := range checks {
			if c.got == c.en {
				t.Errorf("Catalog[%s].%s was not translated (still equals English %q)", lang.Code, c.name, c.en)
			}
		}
	}
}

func TestHelpersAndCompactTabWidthBudgets(t *testing.T) {
	studioKeys := []string{
		"showModel", "showEffort", "showProject", "git.enabled", "git.showFileStats",
		"showContextBar", "showTokenBreakdown", "showCompactionForecast", "showQuota",
		"showResetTimer", "showCost", "showSpeed", "showSparkline", "showTools",
		"showSwarm", "showTodos", "showMedia", "showClipboard", "showCheckpoints",
		"showStash", "showPorts", "showPresetPill", "osc8Links", "osc8Actions",
	}

	for _, lang := range AllLanguages() {
		cat := Lookup(lang.Code)

		// All 8 drawer switcher tabs must fit cleanly inside 64 inner cells (68-col drawer).
		drawerTabsW := 2 // active dot "● "
		for i, kind := range core.AllDrawerKinds {
			lbl := cat.DrawerTabLabel(kind)
			if strings.TrimSpace(lbl) == "" {
				t.Errorf("Catalog[%s].DrawerTabLabel(%q) is empty", lang.Code, kind)
			}
			if i > 0 {
				drawerTabsW++ // space
			}
			drawerTabsW += 2 + width.VisibleWidth(lbl) // [label]
		}
		if drawerTabsW > 64 {
			t.Errorf("Catalog[%s] drawer switcher tabs visible width = %d > 64 (overflows 68-col drawer)", lang.Code, drawerTabsW)
		}

		// All 4 compact dashboard tabs + [↻] + [✕] must fit inside 76 inner cells (80-col terminal).
		dashCompactW := width.VisibleWidth(cat.DashTab1Short) + 1 +
			width.VisibleWidth(cat.DashTab2Short) + 1 +
			width.VisibleWidth(cat.DashTab3Short) + 1 +
			width.VisibleWidth(cat.DashTab4Short) + 1 +
			3 + 1 + 3 // [↻] [✕]
		if dashCompactW > 76 {
			t.Errorf("Catalog[%s] compact dashboard tab bar visible width = %d > 76 (overflows 80-col terminal)", lang.Code, dashCompactW)
		}

		// All 24 Studio toggle keys must resolve to non-empty localized labels.
		for _, k := range studioKeys {
			if lbl := cat.ToggleLabel(k); strings.TrimSpace(lbl) == "" {
				t.Errorf("Catalog[%s].ToggleLabel(%q) is empty", lang.Code, k)
			}
		}
		if got := cat.ToggleLabel("unknown.toggle"); got != "" {
			t.Errorf("Catalog[%s].ToggleLabel(unknown) = %q, want empty", lang.Code, got)
		}
	}
}

func extractFormatVerbs(s string) string {
	var verbs []string
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		if i+1 >= len(s) {
			break
		}
		if s[i+1] == '%' {
			i++
			continue
		}
		j := i + 1
		for j < len(s) && (s[j] == '-' || s[j] == '+' || s[j] == '#' || s[j] == ' ' || s[j] == '.' || (s[j] >= '0' && s[j] <= '9')) {
			j++
		}
		if j < len(s) {
			verbs = append(verbs, "%"+string(s[j]))
			i = j
		}
	}
	return strings.Join(verbs, ",")
}
