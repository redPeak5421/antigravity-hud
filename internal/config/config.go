package config
import ("bytes"; "encoding/json"; "errors"; "fmt"; "os"; "path/filepath"; "reflect"; "runtime"; "slices"; "strconv"; "strings"; "sync"; "unsafe"; "github.com/redpeak5421/antigravity-hud/internal/core")
type KeyEntry struct { Key string `json:"key"`; Value string `json:"value"` }
func (k KeyEntry) String() string { return k.Key + " = " + k.Value }
type fieldMeta struct { key, norm string; off uintptr; kind reflect.Kind; inList bool }
type watchFD struct { f *os.File; path string; mtime, size int64 }
type loadSnap struct { proj string; env [11]string; watches []watchFD; cfg core.Config }
var (
	cfgType, displayType, colorsType, iconsType = reflect.TypeOf(core.Config{}), reflect.TypeOf(core.DisplayConfig{}), reflect.TypeOf(core.ColorsConfig{}), reflect.TypeOf(core.IconsConfig{})
	listMeta                                    []fieldMeta; byNorm, setAlias = map[string]*fieldMeta{}, map[string]*fieldMeta{}; validElements = map[string]struct{}{}
	enumAllowed                                 = map[string][]string{"linelayout": {"expanded", "compact"}, "linewrap": {"fold", "shed", "hybrid"}, "iconmode": {"unicode", "nerdfont", "ascii"}, "display.modelformat": {"full", "compact", "short"}, "display.barstyle": {"smooth", "block", "shaded", "shade", "parallelogram", "slant", "pill", "capsule", "pipe", "vertical", "segmented", "segment", "diamond", "dot", "dots", "star", "spark", "thin", "slim", "braille", "ascii"}, "display.quotabarstyle": {"", "inherit", "default", "smooth", "block", "shaded", "shade", "parallelogram", "slant", "pill", "capsule", "pipe", "vertical", "segmented", "segment", "diamond", "dot", "dots", "star", "spark", "thin", "slim", "braille", "ascii"}, "display.quotadisplay": {"summary", "bar", "bar-only", "bar-percent", "percent", "text", "default"}, "display.toaststyle": {"bubble", "line", "inline", "off"}, "display.contextvalue": {"percent", "tokens", "remaining", "both"}}
	intBounds                                   = map[string][2]int{"git.timeoutms": {20, 5000}, "git.cachettlseconds": {0, 300}, "display.barwidth": {0, 40}, "display.barheight": {1, 3}, "display.quotabarwidth": {1, 40}, "checkpoints.maxcheckpoints": {1, 500}}
	cacheMu                                     sync.RWMutex; cachedLoad *loadSnap
)
func init() {
	for _, el := range core.DefaultElementOrder() { validElements[el] = struct{}{} }
	for _, el := range []string{"model_name", "effort", "provider", "mode", "cycle_mode", "vim", "dir", "cwd", "session", "title", "git_branch", "git_ahead_behind", "git_diff", "git_stats", "git_files", "git_stash", "undo", "checkpoint", "context_bar", "context_pct", "context_tokens", "context_remaining", "token_breakdown", "cache", "forecast", "compact_eta", "usage", "plan", "plan_tier", "quota_bar", "usage_bar", "quota_gem", "gemini_quota", "quota_3p", "claude_quota", "credits", "pace", "quota_pace", "banked_resets", "tok_rate", "tps", "sparkline", "cost", "env", "sandbox", "config_counts", "customizations", "duration", "timer", "active_tool", "tool_counts", "swarm", "steps", "clipboard", "screenshot", "staged", "attachments", "toast", "preset", "theme", "dashboard"} { validElements[el] = struct{}{} }
	var all, tail []fieldMeta; var walk func(t reflect.Type, pfx string, base uintptr)
	walk = func(t reflect.Type, pfx string, base uintptr) {
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i); tag := strings.Split(f.Tag.Get("json"), ",")[0]; if tag == "" || tag == "-" { continue }
			key := tag; if pfx != "" { key = pfx + "." + tag }; if f.Type.Kind() == reflect.Struct { walk(f.Type, key, base+f.Offset); continue }
			all = append(all, fieldMeta{key, normalizeKey(key), base + f.Offset, f.Type.Kind(), !strings.HasPrefix(key, "colors.") && !strings.HasPrefix(key, "icons.") && key != "thresholds.usageWarning" && key != "thresholds.usageCritical"})
		}
	}
	walk(cfgType, "", 0); byKey := map[string]fieldMeta{}
	for i := range all { byKey[all[i].key] = all[i]; if all[i].inList && all[i].key != "preset" && all[i].key != "theme" && all[i].key != "language" { tail = append(tail, all[i]) } }
	listMeta = append([]fieldMeta{byKey["preset"], byKey["theme"], byKey["language"]}, tail...)
	for i := range all { m := &all[i]; byNorm[m.norm] = m; if strings.HasPrefix(m.norm, "display.") { setAlias[strings.TrimPrefix(m.norm, "display.")] = m } }
	setAlias["lang"] = byNorm["language"]
	setAlias["icons.brain"] = byNorm["icons.context"]
	setAlias["icons.battery"] = byNorm["icons.quota"]
	setAlias["icons.usage"] = byNorm["icons.quota"]
	setAlias["icons.folder"] = byNorm["icons.project"]
	setAlias["usagedisplay"] = byNorm["display.quotadisplay"]
	setAlias["display.usagedisplay"] = byNorm["display.quotadisplay"]
	setAlias["usagebarwidth"] = byNorm["display.quotabarwidth"]
	setAlias["display.usagebarwidth"] = byNorm["display.quotabarwidth"]
	setAlias["usagebarstyle"] = byNorm["display.quotabarstyle"]
	setAlias["display.usagebarstyle"] = byNorm["display.quotabarstyle"]
	setAlias["showplan"] = byNorm["display.showplantier"]
	setAlias["display.showplan"] = byNorm["display.showplantier"]
}
func sanitizeIconVal(s string) string {
	s = strings.Map(func(r rune) rune { if r == 0 || r == '\r' || r == '\n' || r == 0x1b { return -1 }; return r }, s)
	t := strings.TrimSpace(s); if t == "" || strings.EqualFold(t, "default") || strings.EqualFold(t, "reset") { return "" }
	if strings.EqualFold(t, "none") { return "none" }
	return t
}
func parseLinesString(s string) []string {
	t := strings.TrimSpace(s); if t == "" || strings.EqualFold(t, "none") || strings.EqualFold(t, "default") || strings.EqualFold(t, "reset") { return nil }
	sep := "\n"; if !strings.Contains(s, "\n") { sep = ";" }
	raw := strings.Split(s, sep); out := make([]string, 0, len(raw))
	for _, ln := range raw {
		ln = strings.TrimSpace(strings.Map(func(r rune) rune { if r == 0 || r == '\r' { return -1 }; return r }, ln))
		if ln != "" { out = append(out, ln); if len(out) >= 8 { break } }
	}
	return out
}
func normalizeToastStyle(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "default", "bubble", "float", "floating", "popup", "popover": return "bubble", true
	case "line", "row", "bottom": return "line", true
	case "inline", "tail": return "inline", true
	case "off", "none", "false", "disabled": return "off", true
	}
	return "", false
}
func normalizeQuotaDisplay(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "default", "summary": return "summary", true
	case "bar": return "bar", true
	case "bar-only", "baronly": return "bar-only", true
	case "bar-percent", "barpercent", "both": return "bar-percent", true
	case "percent", "text": return "percent", true
	}
	return "", false
}
func (s *loadSnap) close() { for _, w := range s.watches { if w.f != nil { _ = w.f.Close() } } }
func (s *loadSnap) fresh() bool {
	for _, w := range s.watches {
		var mt, sz int64; var ok bool
		if w.f != nil { mt, sz, ok = fstatMeta(w.f) } else if st, err := os.Stat(w.path); err == nil { mt, sz, ok = st.ModTime().UnixNano(), st.Size(), true }
		if !ok || mt != w.mtime || sz != w.size { return false }
	}
	return len(s.watches) > 0
}
func Load(projectDir string) core.Config {
	env := [11]string{os.Getenv("HOME"), os.Getenv("ANTIGRAVITY_APP_DATA_DIR"), os.Getenv("AGY_GEMINI_CONFIG_DIR"), os.Getenv("AGY_HUD_DATA_DIR"), os.Getenv("PLUGIN_DATA"), os.Getenv("AGY_HUD_CONFIG"), os.Getenv("AGY_HUD_PRESET"), os.Getenv("AGY_HUD_THEME"), os.Getenv("AGY_HUD_LANGUAGE"), os.Getenv("AGY_HUD_LANG"), os.Getenv("NO_COLOR")}
	cacheMu.RLock(); if cachedLoad != nil && cachedLoad.proj == projectDir && cachedLoad.env == env && cachedLoad.fresh() { c := cachedLoad.cfg; cacheMu.RUnlock(); c.ElementOrder = slices.Clone(c.ElementOrder); c.Lines = slices.Clone(c.Lines); return c }; cacheMu.RUnlock()
	var watches []watchFD; var seen, existing []string
	addWatch := func(p string) bool {
		if slices.Contains(seen, p) { return true }
		if runtime.GOOS == "windows" {
			st, err := os.Stat(p); if err != nil { return false }
			seen = append(seen, p); watches = append(watches, watchFD{nil, p, st.ModTime().UnixNano(), st.Size()}); return true
		}
		f, err := os.Open(p); if err != nil { return false }; mt, sz, ok := fstatMeta(f); if !ok { _ = f.Close(); return false }
		seen = append(seen, p); watches = append(watches, watchFD{f, p, mt, sz}); return true
	}
	for _, p := range core.ConfigPaths(projectDir) {
		if addWatch(p) { existing = append(existing, p) }
		for d := filepath.Dir(p); d != ""; { if addWatch(d) { break }; if par := filepath.Dir(d); par == d { break } else { d = par } }
	}
	cfg := core.DefaultConfig()
	for _, p := range existing { var raw map[string]json.RawMessage; if core.ReadJSONSafe(p, &raw) == nil { mergeObject(&cfg, reflect.ValueOf(&cfg).Elem(), raw) } }
	if p := strings.TrimSpace(env[6]); p != "" { cfg = core.ApplyPreset(cfg, core.NormalizePreset(p)) }
	if t := strings.TrimSpace(env[7]); t != "" { cfg.Theme = strings.ToLower(t) }
	if l := strings.TrimSpace(env[8]); l != "" { cfg.Language = core.NormalizeLanguage(l) }
	if l := strings.TrimSpace(env[9]); l != "" { cfg.Language = core.NormalizeLanguage(l) }
	if strings.TrimSpace(env[10]) != "" { cfg.OSC8Links, cfg.OSC8Actions = false, false }
	cfg = Validate(cfg); stored := cfg; stored.ElementOrder = slices.Clone(cfg.ElementOrder); stored.Lines = slices.Clone(cfg.Lines)
	cacheMu.Lock(); if cachedLoad != nil { cachedLoad.close() }; cachedLoad = &loadSnap{projectDir, env, watches, stored}; cacheMu.Unlock(); return cfg
}
func mergeObject(root *core.Config, dst reflect.Value, raw map[string]json.RawMessage) {
	t := dst.Type()
	if t == cfgType {
		if b, ok := raw["preset"]; ok { var s string; if json.Unmarshal(b, &s) == nil && strings.TrimSpace(s) != "" { *root = core.ApplyPreset(*root, core.NormalizePreset(s)) } }
		if b, ok := raw["gitStatus"]; ok { var sub map[string]json.RawMessage; if json.Unmarshal(b, &sub) == nil { mergeObject(root, dst.FieldByName("Git"), sub) } }
	} else if t == displayType {
		if b, ok := raw["showUsage"]; ok { var v bool; if json.Unmarshal(b, &v) == nil { root.Display.ShowQuota = v } }
		if b, ok := raw["usageBarEnabled"]; ok { var v bool; if json.Unmarshal(b, &v) == nil { root.Display.QuotaBarEnabled = v } }
		if b, ok := raw["usageDisplay"]; ok { var s string; if json.Unmarshal(b, &s) == nil { root.Display.QuotaDisplay = strings.ToLower(strings.TrimSpace(s)) } }
		if b, ok := raw["usageBarWidth"]; ok { var n int; if json.Unmarshal(b, &n) == nil { root.Display.QuotaBarWidth = n } }
		if b, ok := raw["usageBarStyle"]; ok { var s string; if json.Unmarshal(b, &s) == nil { root.Display.QuotaBarStyle = core.BarStyle(strings.ToLower(strings.TrimSpace(s))) } }
		if b, ok := raw["showPlan"]; ok { var v bool; if json.Unmarshal(b, &v) == nil { root.Display.ShowPlanTier = v } }
	} else if t == iconsType {
		for alias, dstF := range map[string]*string{"brain": &root.Icons.Context, "battery": &root.Icons.Quota, "usage": &root.Icons.Quota, "folder": &root.Icons.Project} {
			if b, ok := raw[alias]; ok { var s string; if json.Unmarshal(b, &s) == nil { *dstF = sanitizeIconVal(s) } }
		}
	}
	for i := 0; i < t.NumField(); i++ {
		tag := strings.Split(t.Field(i).Tag.Get("json"), ",")[0]; if tag == "" || tag == "preset" { continue }
		b, ok := raw[tag]; if !ok { continue }; b = bytes.TrimSpace(b); if len(b) == 0 || bytes.Equal(b, []byte("null")) { continue }
		fv := dst.Field(i)
		switch {
		case fv.Kind() == reflect.Struct: var sub map[string]json.RawMessage; if json.Unmarshal(b, &sub) == nil { mergeObject(root, fv, sub) }
		case t == cfgType && tag == "pathLevels": var n int; var s string; if json.Unmarshal(b, &n) == nil { fv.SetInt(int64(n)) } else if json.Unmarshal(b, &s) == nil { if ls := strings.ToLower(strings.TrimSpace(s)); ls == "full" || ls == "all" { fv.SetInt(0) } else if n2, err := strconv.Atoi(ls); err == nil { fv.SetInt(int64(n2)) } }
		case t == cfgType && tag == "lines":
			var arr []string; var s string
			if json.Unmarshal(b, &arr) == nil { root.Lines = arr } else if json.Unmarshal(b, &s) == nil { root.Lines = parseLinesString(s) }
		case t == colorsType: var s string; var n int; if json.Unmarshal(b, &s) == nil { fv.SetString(strings.TrimSpace(s)) } else if json.Unmarshal(b, &n) == nil { fv.SetString(strconv.Itoa(n)) }
		case t == iconsType: var s string; if json.Unmarshal(b, &s) == nil { fv.SetString(sanitizeIconVal(s)) }
		case fv.Kind() == reflect.String:
			var s string; if json.Unmarshal(b, &s) != nil { continue }
			if t == cfgType && tag == "separator" { fv.SetString(s) } else if t == cfgType && tag == "theme" { if ts := strings.TrimSpace(s); ts != "" { fv.SetString(strings.ToLower(ts)) } } else if t == cfgType && tag == "language" { if ts := strings.TrimSpace(s); ts != "" { fv.SetString(core.NormalizeLanguage(ts)) } } else { fv.SetString(strings.ToLower(strings.TrimSpace(s))) }
		default: tmp := reflect.New(fv.Type()); if json.Unmarshal(b, tmp.Interface()) == nil { fv.Set(tmp.Elem()) }
		}
	}
}
func Validate(cfg core.Config) core.Config {
	def := core.DefaultConfig(); cfg.Preset, cfg.Language = core.NormalizePreset(string(cfg.Preset)), core.NormalizeLanguage(cfg.Language)
	if !slices.Contains(enumAllowed["linelayout"], string(cfg.LineLayout)) { cfg.LineLayout = def.LineLayout }; if !slices.Contains(enumAllowed["linewrap"], string(cfg.LineWrap)) { cfg.LineWrap = def.LineWrap }; if !slices.Contains(enumAllowed["iconmode"], string(cfg.IconMode)) { cfg.IconMode = def.IconMode }
	if bs, ok := core.NormalizeBarStyle(string(cfg.Display.BarStyle)); ok { cfg.Display.BarStyle = bs } else { cfg.Display.BarStyle = def.Display.BarStyle }
	if qs := strings.ToLower(strings.TrimSpace(string(cfg.Display.QuotaBarStyle))); qs == "" || qs == "inherit" || qs == "default" { cfg.Display.QuotaBarStyle = "" } else if bs, ok := core.NormalizeBarStyle(qs); ok { cfg.Display.QuotaBarStyle = bs } else { cfg.Display.QuotaBarStyle = "" }
	if qd, ok := normalizeQuotaDisplay(cfg.Display.QuotaDisplay); ok { cfg.Display.QuotaDisplay = qd } else { cfg.Display.QuotaDisplay = "summary" }
	if ts, ok := normalizeToastStyle(cfg.Display.ToastStyle); ok { cfg.Display.ToastStyle = ts } else { cfg.Display.ToastStyle = "bubble" }
	if !slices.Contains(enumAllowed["display.modelformat"], cfg.Display.ModelFormat) { cfg.Display.ModelFormat = def.Display.ModelFormat }; if !slices.Contains(enumAllowed["display.contextvalue"], cfg.Display.ContextValue) { cfg.Display.ContextValue = def.Display.ContextValue }
	if cfg.PreferredEditor == "code" { cfg.PreferredEditor = "vscode" } else if !slices.Contains([]string{"auto", "cursor", "vscode", "zed", "idea", "file"}, cfg.PreferredEditor) { cfg.PreferredEditor = def.PreferredEditor }
	nt := strings.ToLower(strings.TrimSpace(cfg.Theme)); if nt == "" || nt == "default" || !slices.Contains(core.BuiltInThemes, nt) { nt = "antigravity" }; cfg.Theme = nt
	if cfg.Separator == "" { cfg.Separator = def.Separator }; cfg.PathLevels, cfg.Display.BarWidth = min(max(cfg.PathLevels, 0), 6), min(max(cfg.Display.BarWidth, 0), 40)
	if cfg.Display.BarHeight < 1 { cfg.Display.BarHeight = 1 } else if cfg.Display.BarHeight > 3 { cfg.Display.BarHeight = 3 }
	if cfg.Display.QuotaBarWidth <= 0 { cfg.Display.QuotaBarWidth = 5 } else if cfg.Display.QuotaBarWidth > 40 { cfg.Display.QuotaBarWidth = 40 }
	if cfg.Git.TimeoutMs < 20 || cfg.Git.TimeoutMs > 5000 { cfg.Git.TimeoutMs = def.Git.TimeoutMs }; if cfg.Git.CacheTTLSeconds < 0 || cfg.Git.CacheTTLSeconds > 300 { cfg.Git.CacheTTLSeconds = def.Git.CacheTTLSeconds }
	th, dth := &cfg.Thresholds, def.Thresholds
	if th.ContextWarning <= 0 || th.ContextWarning >= 100 { th.ContextWarning = dth.ContextWarning }; if th.ContextCompactSoon <= 0 || th.ContextCompactSoon >= 100 { th.ContextCompactSoon = dth.ContextCompactSoon }; if th.ContextCritical <= 0 || th.ContextCritical > 100 { th.ContextCritical = dth.ContextCritical }
	th.ContextCompactSoon, th.ContextCritical = max(th.ContextCompactSoon, th.ContextWarning), max(th.ContextCritical, max(th.ContextCompactSoon, th.ContextWarning))
	if th.QuotaLowWarning <= 0 || th.QuotaLowWarning >= 100 { th.QuotaLowWarning = dth.QuotaLowWarning }; if th.QuotaLowCritical <= 0 || th.QuotaLowCritical >= 100 { th.QuotaLowCritical = dth.QuotaLowCritical }; th.QuotaLowCritical = min(th.QuotaLowCritical, th.QuotaLowWarning)
	if th.UsageWarning <= 0 || th.UsageWarning >= 100 { th.UsageWarning = dth.UsageWarning }; if th.UsageCritical <= 0 || th.UsageCritical > 100 { th.UsageCritical = dth.UsageCritical }
	if th.MediaLargeBytes <= 0 { th.MediaLargeBytes = dth.MediaLargeBytes }; if th.CostMinUSD < 0 { th.CostMinUSD = dth.CostMinUSD }
	if cfg.Checkpoints.MaxCheckpoints <= 0 || cfg.Checkpoints.MaxCheckpoints > 500 { cfg.Checkpoints.MaxCheckpoints = def.Checkpoints.MaxCheckpoints }; if cfg.Checkpoints.MaxUntrackedFileBytes <= 0 { cfg.Checkpoints.MaxUntrackedFileBytes = def.Checkpoints.MaxUntrackedFileBytes }
	iv := reflect.ValueOf(&cfg.Icons).Elem(); for i := 0; i < iv.NumField(); i++ { if s := iv.Field(i).String(); s != "" { iv.Field(i).SetString(sanitizeIconVal(s)) } }
	if len(cfg.Lines) > 0 {
		cl := make([]string, 0, min(8, len(cfg.Lines)))
		for _, ln := range cfg.Lines {
			ln = strings.TrimSpace(strings.Map(func(r rune) rune { if r == 0 || r == '\r' { return -1 }; return r }, ln))
			if ln != "" { cl = append(cl, ln); if len(cl) >= 8 { break } }
		}
		cfg.Lines = cl
	}
	cleaned := make([]string, 0, len(cfg.ElementOrder))
	for _, rawEl := range cfg.ElementOrder { el := strings.ReplaceAll(strings.ToLower(strings.Trim(strings.TrimSpace(rawEl), "{}")), "-", "_"); if el == "usage" { el = core.ElementQuota }; if _, ok := validElements[el]; ok && !slices.Contains(cleaned, el) { cleaned = append(cleaned, el) } }
	if len(cleaned) == 0 { cleaned = core.DefaultElementOrder() }; cfg.ElementOrder = cleaned; return cfg
}
func InvalidateCache()                     { cacheMu.Lock(); if cachedLoad != nil { cachedLoad.close(); cachedLoad = nil }; cacheMu.Unlock() }
func SaveUserConfig(cfg core.Config) error { InvalidateCache(); err := core.WriteJSONAtomic(core.PrimaryUserConfigPath(), Validate(cfg)); InvalidateCache(); return err }
func UpdateUserAppearance(kind, val string) error {
	InvalidateCache(); p, raw := core.PrimaryUserConfigPath(), map[string]any{}; if core.ReadJSONSafe(p, &raw) != nil || raw == nil { raw = map[string]any{} }
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "preset": pr := core.NormalizePreset(val); raw["preset"] = string(pr); _, hd := raw["display"]; _, hl := raw["lineLayout"]; _, hp := raw["pathLevels"]; _, hg := raw["git"]; _, hgs := raw["gitStatus"]; if hd || hl || hp || hg || hgs { base := core.DefaultConfig(); var rj map[string]json.RawMessage; if core.ReadJSONSafe(p, &rj) == nil { mergeObject(&base, reflect.ValueOf(&base).Elem(), rj) }; ap := Validate(core.ApplyPreset(base, pr)); if hl { raw["lineLayout"] = ap.LineLayout }; if hp { raw["pathLevels"] = ap.PathLevels }; if hd { raw["display"] = ap.Display }; if hg || hgs { delete(raw, "gitStatus"); raw["git"] = ap.Git } }
	case "theme": nt := strings.ToLower(strings.TrimSpace(val)); if nt == "" || nt == "default" || !slices.Contains(core.BuiltInThemes, nt) { nt = core.BuiltInThemes[0] }; raw["theme"] = nt
	case "lang", "language": raw["language"] = core.NormalizeLanguage(val)
	default: return nil
	}; err := core.WriteJSONAtomic(p, raw); InvalidateCache(); return err
}
func SetKey(cfg *core.Config, key, val string) error {
	if cfg == nil { return errors.New("config: nil Config pointer") }
	var buf [48]byte; kb, v := normalizeKeyBuf(key, &buf), strings.TrimSpace(val)
	m := byNorm[string(kb)]; if m == nil { m = setAlias[string(kb)] }; if m == nil { return fmt.Errorf("config: unknown configuration key %q", key) }
	p := unsafe.Add(unsafe.Pointer(cfg), m.off)
	switch m.norm {
	case "preset": lv := strings.ToLower(v); if !slices.Contains([]string{"zen", "minimal", "compact", "standard", "essential", "full"}, lv) { return fmt.Errorf("config: invalid preset %q", val) }; *cfg = core.ApplyPreset(*cfg, core.NormalizePreset(lv)); return nil
	case "theme": lv := strings.ToLower(v); if lv == "default" { lv = "antigravity" }; if !slices.Contains(core.BuiltInThemes, lv) { return fmt.Errorf("config: unknown theme %q", val) }; cfg.Theme = lv; return nil
	case "language":
		s := strings.ToLower(v); if s == "" { return fmt.Errorf("config: unknown language %q", val) }; if norm := core.NormalizeLanguage(s); norm != "en" { cfg.Language = norm; return nil }
		c := strings.ReplaceAll(s, "_", "-"); if base, suf, ok := strings.Cut(c, "."); ok && (suf == "utf-8" || suf == "utf8") { c = base }
		if !slices.Contains([]string{"en", "en-us", "en-gb", "english", "default"}, c) { return fmt.Errorf("config: unknown language %q", val) }; cfg.Language = "en"; return nil
	case "separator": if val == "" { return errors.New("config: separator cannot be empty") }; cfg.Separator = val; return nil
	case "pathlevels": if strings.EqualFold(v, "full") { cfg.PathLevels = 0; return nil }; n, err := strconv.Atoi(v); if err != nil || n < 0 || n > 6 { return fmt.Errorf("config: invalid pathLevels %q", val) }; cfg.PathLevels = n; return nil
	case "elementorder": cfg.ElementOrder = strings.Split(v, ","); *cfg = Validate(*cfg); return nil
	case "lines": cfg.Lines = parseLinesString(val); *cfg = Validate(*cfg); return nil
	case "preferrededitor": lv := strings.ToLower(v); if lv == "code" { lv = "vscode" }; if !slices.Contains([]string{"auto", "cursor", "vscode", "zed", "idea", "file"}, lv) { return fmt.Errorf("config: invalid preferredEditor %q", val) }; cfg.PreferredEditor = lv; return nil
	case "display.barstyle": bs, ok := core.NormalizeBarStyle(v); if !ok { return fmt.Errorf("config: invalid %s %q", m.key, val) }; cfg.Display.BarStyle = bs; return nil
	case "display.quotabarstyle":
		if lv := strings.ToLower(v); lv == "" || lv == "inherit" || lv == "default" || lv == "reset" { cfg.Display.QuotaBarStyle = ""; return nil }
		bs, ok := core.NormalizeBarStyle(v); if !ok { return fmt.Errorf("config: invalid %s %q", m.key, val) }; cfg.Display.QuotaBarStyle = bs; return nil
	case "display.quotadisplay": qd, ok := normalizeQuotaDisplay(v); if !ok { return fmt.Errorf("config: invalid %s %q", m.key, val) }; cfg.Display.QuotaDisplay = qd; return nil
	case "display.toaststyle": ts, ok := normalizeToastStyle(v); if !ok { return fmt.Errorf("config: invalid %s %q", m.key, val) }; cfg.Display.ToastStyle = ts; return nil
	}
	if strings.HasPrefix(m.norm, "colors.") { *(*string)(p) = v; return nil }
	if strings.HasPrefix(m.norm, "icons.") { *(*string)(p) = sanitizeIconVal(val); return nil }
	switch m.kind {
	case reflect.Bool: switch strings.ToLower(v) { case "true", "1", "yes", "on", "enable", "enabled": *(*bool)(p) = true; return nil; case "false", "0", "no", "off", "disable", "disabled": *(*bool)(p) = false; return nil; default: return fmt.Errorf("config: %s: invalid boolean %q", key, v) }
	case reflect.String: lv := strings.ToLower(v); if !slices.Contains(enumAllowed[m.norm], lv) { return fmt.Errorf("config: invalid %s %q", m.key, val) }; *(*string)(p) = lv; return nil
	case reflect.Int: b := intBounds[m.norm]; n, err := strconv.Atoi(v); if err != nil || n < b[0] || n > b[1] { return fmt.Errorf("config: invalid %s %q", m.key, val) }; *(*int)(p) = n; return nil
	case reflect.Int64: n, err := strconv.ParseInt(v, 10, 64); if err != nil || n <= 0 { return fmt.Errorf("config: invalid %s %q", m.key, val) }; *(*int64)(p) = n; return nil
	case reflect.Float64:
		f, err := strconv.ParseFloat(v, 64); if m.norm == "thresholds.costminusd" { if err != nil || f < 0 { return fmt.Errorf("config: invalid %s %q", m.key, val) }; *(*float64)(p) = f; return nil }
		if err != nil || f <= 0 || f > 100 { return fmt.Errorf("config: invalid percentage for %s: %q", key, v) }; *(*float64)(p) = f; if m.norm != "thresholds.usagewarning" && m.norm != "thresholds.usagecritical" { *cfg = Validate(*cfg) }; return nil
	}
	return fmt.Errorf("config: unknown configuration key %q", key)
}
func formatField(base unsafe.Pointer, m fieldMeta) string { p := unsafe.Add(base, m.off); switch m.kind { case reflect.Bool: return strconv.FormatBool(*(*bool)(p)); case reflect.Int: return strconv.Itoa(*(*int)(p)); case reflect.Int64: return strconv.FormatInt(*(*int64)(p), 10); case reflect.Float64: return strconv.FormatFloat(*(*float64)(p), 'f', -1, 64); case reflect.Slice: if m.norm == "lines" { return strings.Join(*(*[]string)(p), " ; ") }; return strings.Join(*(*[]string)(p), ","); default: return *(*string)(p) } }
func ListKeys(cfg core.Config) []KeyEntry { base, out := unsafe.Pointer(&cfg), make([]KeyEntry, len(listMeta)); for i, m := range listMeta { out[i] = KeyEntry{Key: m.key, Value: formatField(base, m)} }; return out }
func GetKey(cfg core.Config, key string) (string, bool) { var buf [48]byte; b := normalizeKeyBuf(key, &buf); m := byNorm[string(b)]; if m == nil { m = setAlias[string(b)] }; if m == nil { return "", false }; return formatField(unsafe.Pointer(&cfg), *m), true }
func normalizeKey(k string) string { var buf [48]byte; return string(normalizeKeyBuf(k, &buf)) }
func normalizeKeyBuf(k string, buf *[48]byte) []byte {
	for len(k) > 0 && k[0] <= ' ' { k = k[1:] }; for len(k) > 0 && k[len(k)-1] <= ' ' { k = k[:len(k)-1] }
	if len(k) <= len(buf) { n := 0; for i := 0; i < len(k); i++ { c := k[i]; if c == '-' || c == '_' { continue }; if c >= 'A' && c <= 'Z' { c += 'a' - 'A' }; buf[n] = c; n++ }; return buf[:n] }
	return []byte(strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(strings.TrimSpace(k)), "-", ""), "_", ""))
}
