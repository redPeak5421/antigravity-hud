package i18n
import ("reflect"; "strings"; "testing"; "github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/width")
func TestI18nCatalogsAliasesTranslationsAndWidths(t *testing.T) {
	langs, wantCodes, wantShort := AllLanguages(), []string{"en", "zh-CN", "zh-TW", "ja", "ko", "ru", "fr", "de"}, []string{"EN", "简中", "繁中", "日本語", "한국어", "Рус", "FR", "DE"}
	if len(langs) != 8 || len(core.BuiltInLanguages) != 8 { t.Fatalf("count") }
	for i, l := range langs { if l.Code != wantCodes[i] || l.ShortLabel != wantShort[i] || l.NativeName == "" || LanguageByCode(l.Code) != l { t.Fatalf("lang %d", i) } }
	langs[0].Code = "mut"; if AllLanguages()[0].Code != "en" { t.Fatalf("copy") }
	enVal, enType := reflect.ValueOf(Lookup("en")), reflect.TypeOf(Catalog{})
	verbs := func(s string) string {
		var out []string
		for i := 0; i < len(s); i++ {
			if s[i] != '%' || i+1 >= len(s) { continue }; if s[i+1] == '%' { i++; continue }
			j := i + 1; for j < len(s) && (strings.ContainsRune("-+# .", rune(s[j])) || (s[j] >= '0' && s[j] <= '9')) { j++ }
			if j < len(s) { out = append(out, "%"+s[j:j+1]); i = j }
		}
		return strings.Join(out, ",")
	}
	for _, l := range AllLanguages() {
		cat := Lookup(l.Code); v := reflect.ValueOf(cat)
		if cat.Code != l.Code || cat.NativeName != l.NativeName || cat.ShortLabel != l.ShortLabel { t.Fatalf("meta %s", l.Code) }
		for i := 0; i < v.NumField(); i++ {
			got := v.Field(i).String(); if strings.TrimSpace(got) == "" { t.Fatalf("empty %s.%s", l.Code, enType.Field(i).Name) }
			if strings.HasSuffix(enType.Field(i).Name, "Fmt") && verbs(got) != verbs(enVal.Field(i).String()) { t.Fatalf("verbs %s.%s", l.Code, enType.Field(i).Name) }
		}
		if l.Code != "en" && (cat.DrawerQuotaTitle == Lookup("en").DrawerQuotaTitle || cat.DashTitle == Lookup("en").DashTitle || cat.ViewerTitle == Lookup("en").ViewerTitle) { t.Fatalf("untranslated %s", l.Code) }
		dw := 2; for i, k := range core.AllDrawerKinds { if i > 0 { dw++ }; dw += 2 + width.VisibleWidth(cat.DrawerTabLabel(k)) }
		if dw > 64 || width.VisibleWidth(cat.DashTab1Short)+width.VisibleWidth(cat.DashTab2Short)+width.VisibleWidth(cat.DashTab3Short)+width.VisibleWidth(cat.DashTab4Short)+11 > 76 { t.Fatalf("width %s", l.Code) }
		for _, k := range toggleKeys { if cat.ToggleLabel(k) == "" { t.Fatalf("toggle %s.%s", l.Code, k) } }
		if cat.ToggleLabel("unknown") != "" { t.Fatalf("unknown toggle") }
	}
	for in, want := range map[string]string{"": "en", "unknown": "en", "zh": "zh-CN", "ZH_cn.UTF-8": "zh-CN", "zh-Hant": "zh-TW", "hk": "zh-TW", "jp": "ja", "kr": "ko", "ru-RU": "ru", "fr-FR": "fr", "de-DE": "de"} { if Lookup(in) != Lookup(want) { t.Fatalf("alias %q", in) } }
}
func BenchmarkLookup(b *testing.B) { for b.Loop() { _ = Lookup("zh_CN.UTF-8") } }
