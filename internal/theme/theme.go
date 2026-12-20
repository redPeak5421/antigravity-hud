package theme
import ("net/url"; "os"; "path/filepath"; "strconv"; "strings"; "github.com/redpeak5421/antigravity-hud/internal/core")
type ColorTier int
const (TierNone ColorTier = iota; TierANSI16; TierANSI256; TierTrueColor)
func (t ColorTier) String() string { switch t { case TierNone: return "none"; case TierANSI16: return "ansi16"; case TierANSI256: return "ansi256"; case TierTrueColor: return "truecolor"; default: return "unknown" } }
type ColorSpec struct { Valid, IsDim, HasRGB bool; R, G, B uint8; Has256 bool; Idx256, ANSI16, tcID uint8 }
type Palette struct { Name string; Tier ColorTier; UsePillTint bool; Model, Effort, Project, GitBranch, GitDirty, GitAdded, GitDeleted, OK, Warning, CompactSoon, Critical, Muted, Border, Accent, PillBg, PillFg, HoverBg, HoverFg, ToolRunning, ToolDone, ToolError, Agent, Media, Stash ColorSpec }
var (
	rawRows = [8]string{
		"#38BDF8|#A78BFA|#60A5FA|#C084FC|#FBBF24|#34D399|#F43F5E|#34D399|#FBBF24|#F97316|#F43F5E|#94A3B8|#64748B|#818CF8||#E2E8F0||#38BDF8|#38BDF8|#34D399|#F43F5E|#A78BFA|#2DD4BF|#F59E0B",
		"#00F5D4|#F72585|#4CC9F0|#B5179E|#FFBE0B|#2EC4B6|#FF006E|#00F5D4|#FFBE0B|#FB5607|#FF006E|#94A3B8|#64748B|#00BBF9||#EDF2F4||#00F5D4|#00BBF9|#2EC4B6|#FF006E|#9B5DE5|#00F5D4|#FEE440",
		"#89DCEB|#CBA6F7|#89B4FA|#F5C2E7|#F9E2AF|#A6E3A1|#F38BA8|#A6E3A1|#F9E2AF|#FAB387|#F38BA8|#A6ADC8|#7F849C|#CBA6F7||#CDD6F4||#CBA6F7|#89DCEB|#A6E3A1|#F38BA8|#B4BEFE|#94E2D5|#FAB387",
		"#7DCFFF|#BB9AF7|#7AA2F7|#BB9AF7|#E0AF68|#9ECE6A|#F7768E|#9ECE6A|#E0AF68|#FF9E64|#F7768E|#9AA5CE|#737AA2|#7AA2F7||#C0CAF5||#7DCFFF|#7DCFFF|#9ECE6A|#F7768E|#BB9AF7|#73DACA|#E0AF68",
		"#88C0D0|#B48EAD|#81A1C1|#B48EAD|#EBCB8B|#A3BE8C|#BF616A|#A3BE8C|#EBCB8B|#D08770|#BF616A|#9099AB|#7B88A1|#8FBCBB||#ECEFF4||#88C0D0|#88C0D0|#A3BE8C|#BF616A|#81A1C1|#8FBCBB|#EBCB8B",
		"#83A598|#D3869B|#8EC07C|#D3869B|#FABD2F|#B8BB26|#FB4934|#B8BB26|#FABD2F|#FE8019|#FB4934|#A89984|#7C6F64|#FABD2F||#EBDBB2||#FABD2F|#83A598|#B8BB26|#FB4934|#D3869B|#8EC07C|#FE8019",
		"#F3F4F6|#9CA3AF|#D1D5DB|#9CA3AF|#E5E7EB|#D1D5DB|#EF4444|#D1D5DB|#FBBF24|#F97316|#EF4444|#9CA3AF|#6B7280|#FFFFFF||#E5E7EB||#FFFFFF|#E5E7EB|#9CA3AF|#EF4444|#D1D5DB|#9CA3AF|#D1D5DB",
		"#0284C7|#7C3AED|#1D4ED8|#9333EA|#B45309|#15803D|#BE123C|#15803D|#B45309|#C2410C|#BE123C|#475569|#64748B|#4F46E5||#0F172A||#0284C7|#0284C7|#15803D|#BE123C|#7C3AED|#0D9488|#D97706",
	}
	basePalettes [8][4]Palette; tcFG, tcBG [128]string; fg256, bg256 [256]string; fg16, bg16 [108]string; rgbToID = map[uint32]uint8{}
	cubeLevels   = [6]int{0, 95, 135, 175, 215, 255}
	ansi16RGB    = [16][3]uint8{{0, 0, 0}, {205, 49, 49}, {13, 188, 121}, {229, 229, 16}, {36, 114, 200}, {188, 63, 188}, {17, 168, 205}, {229, 229, 229}, {102, 102, 102}, {241, 76, 76}, {35, 209, 139}, {245, 245, 67}, {59, 142, 234}, {214, 112, 214}, {41, 184, 219}, {255, 255, 255}}
	ansi16Match  = [16][4]int{{30, 0, 0, 0}, {31, 190, 40, 40}, {32, 20, 180, 100}, {33, 215, 180, 30}, {34, 45, 110, 205}, {35, 185, 65, 190}, {36, 30, 175, 205}, {37, 210, 215, 220}, {90, 105, 112, 125}, {91, 245, 80, 90}, {92, 55, 220, 145}, {93, 250, 220, 80}, {94, 90, 160, 248}, {95, 215, 135, 245}, {96, 65, 215, 245}, {97, 250, 252, 255}}
	namedIdx     = map[string]uint8{"black": 0, "red": 1, "green": 2, "yellow": 3, "amber": 3, "orange": 3, "blue": 4, "magenta": 5, "purple": 5, "cyan": 6, "white": 7, "brightblack": 8, "gray": 8, "grey": 8, "brightred": 9, "brightgreen": 10, "brightyellow": 11, "brightblue": 12, "brightmagenta": 13, "brightcyan": 14, "brightwhite": 15}
	trueColorEnv = [...]string{"WT_SESSION", "KITTY_WINDOW_ID", "WEZTERM_PANE", "WEZTERM_EXECUTABLE", "GHOSTTY_RESOURCES_DIR", "ITERM_SESSION_ID", "ALACRITTY_WINDOW_ID", "ALACRITTY_SOCKET", "ALACRITTY_LOG", "WARP_IS_LOCAL_SHELL_SESSION", "KONSOLE_VERSION", "KONSOLE_DBUS_SESSION", "VTE_VERSION", "VSCODE_IPC_HOOK_CLI", "VSCODE_GIT_IPC_HANDLE", "CURSOR_TRACE_ID", "ZED_TERM"}
)
func init() {
	for i := 0; i < 256; i++ { s := strconv.Itoa(i); fg256[i], bg256[i] = "\x1b[38;5;"+s+"m", "\x1b[48;5;"+s+"m" }
	for _, b := range []int{30, 90} { for i := 0; i < 8; i++ { fg16[b+i], bg16[b+i] = "\x1b["+strconv.Itoa(b+i)+"m", "\x1b["+strconv.Itoa(b+i+10)+"m" } }
	nextID := uint8(1)
	reg := func(c ColorSpec) uint8 { if !c.Valid || !c.HasRGB { return 0 }; k := uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B); if id := rgbToID[k]; id != 0 { return id }; if int(nextID) < len(tcFG) { id := nextID; nextID++; rgbToID[k] = id; tcFG[id], tcBG[id] = buildTC(c.R, c.G, c.B, false), buildTC(c.R, c.G, c.B, true); return id }; return 0 }
	for i, name := range core.BuiltInThemes {
		cols, base := strings.Split(rawRows[i], "|"), Palette{Name: name}; slots := palSlots(&base)
		for j := 0; j < 24; j++ { c := ParseColor(cols[j]); c.tcID = reg(c); *slots[j] = c }
		for tier := TierNone; tier <= TierTrueColor; tier++ { p := base; p.Tier = tier; basePalettes[i][tier] = p }
	}
}
func palSlots(p *Palette) [24]*ColorSpec { return [24]*ColorSpec{&p.Model, &p.Effort, &p.Project, &p.GitBranch, &p.GitDirty, &p.GitAdded, &p.GitDeleted, &p.OK, &p.Warning, &p.CompactSoon, &p.Critical, &p.Muted, &p.Border, &p.Accent, &p.PillBg, &p.PillFg, &p.HoverBg, &p.HoverFg, &p.ToolRunning, &p.ToolDone, &p.ToolError, &p.Agent, &p.Media, &p.Stash} }
func themeIdx(name string) int { switch name { case "antigravity", "", "default": return 0; case "grok-neon": return 1; case "catppuccin": return 2; case "tokyo-night": return 3; case "nord": return 4; case "gruvbox": return 5; case "zen-mono": return 6; case "light": return 7 }; switch strings.ToLower(strings.TrimSpace(name)) { case "grok-neon": return 1; case "catppuccin": return 2; case "tokyo-night": return 3; case "nord": return 4; case "gruvbox": return 5; case "zen-mono": return 6; case "light": return 7; default: return 0 } }
func NormalizeThemeName(name string) string { return core.BuiltInThemes[themeIdx(name)] }
func envLow(k string) string { return strings.ToLower(strings.TrimSpace(os.Getenv(k))) }
func DetectColorTier() ColorTier {
	switch envLow("AGY_HUD_COLOR_TIER") { case "none", "0", "off": return TierNone; case "16", "ansi16": return TierANSI16; case "256", "ansi256": return TierANSI256; case "truecolor", "24bit": return TierTrueColor }
	term := envLow("TERM"); if strings.TrimSpace(os.Getenv("NO_COLOR")) != "" || term == "dumb" { return TierNone }
	if ct := envLow("COLORTERM"); strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit") { return TierTrueColor }
	switch tp := envLow("TERM_PROGRAM"); tp {
	case "apple_terminal": return TierANSI256
	case "ghostty", "iterm.app", "kitty", "wezterm", "alacritty", "warpterminal", "warp", "rio", "foot", "contour", "tabby", "hyper", "konsole", "vscode", "cursor", "zed", "mintty", "windowsterminal", "windows terminal", "windows_terminal": return TierTrueColor
	}
	for _, k := range trueColorEnv { if os.Getenv(k) != "" { return TierTrueColor } }
	if envLow("ConEmuANSI") == "on" || envLow("LC_TERMINAL") == "iterm2" || envLow("TERMINAL_NAME") == "contour" || strings.Contains(envLow("TERMINAL_EMULATOR"), "jetbrains") { return TierTrueColor }
	if term == "foot" || strings.HasPrefix(term, "foot-") || term == "rio" || strings.HasPrefix(term, "rio-") { return TierTrueColor }
	for _, tok := range [...]string{"direct", "kitty", "ghostty", "wezterm", "alacritty", "contour"} { if strings.Contains(term, tok) { return TierTrueColor } }
	if strings.Contains(term, "256color") { return TierANSI256 }; return TierANSI16
}
func Resolve(themeName string, overrides core.ColorsConfig) Palette { return ResolveWithTier(themeName, overrides, DetectColorTier()) }
func ResolveForSnapshot(snap *core.HudSnapshot) Palette { if snap == nil { return Resolve("antigravity", core.ColorsConfig{}) }; n := snap.Config.Theme; if strings.TrimSpace(snap.UI.ActiveTheme) != "" { n = snap.UI.ActiveTheme }; return Resolve(n, snap.Config.Colors) }
func ResolveWithTier(themeName string, overrides core.ColorsConfig, tier ColorTier) Palette {
	idx := themeIdx(themeName); var pal Palette; if tier >= TierNone && tier <= TierTrueColor { pal = basePalettes[idx][tier] } else { pal = basePalettes[idx][0]; pal.Tier = tier }
	if overrides == (core.ColorsConfig{}) { return pal }; if strings.TrimSpace(overrides.PillBg) != "" && tier == TierTrueColor { pal.UsePillTint = true }
	ovr, slots := [24]string{overrides.Model, overrides.Effort, overrides.Project, overrides.GitBranch, overrides.GitDirty, overrides.GitAdded, overrides.GitDeleted, overrides.OK, overrides.Warning, overrides.CompactSoon, overrides.Critical, overrides.Muted, overrides.Border, overrides.Accent, overrides.PillBg, overrides.PillFg, overrides.HoverBg, overrides.HoverFg, overrides.ToolRunning, overrides.ToolDone, overrides.ToolError, overrides.Agent, overrides.Media, overrides.Stash}, palSlots(&pal)
	for i, s := range ovr { if s = strings.TrimSpace(s); s != "" { *slots[i] = ParseColor(s) } }; return pal
}
func ParseColor(token string) ColorSpec {
	t := strings.ToLower(strings.TrimSpace(token)); if t == "" || t == "none" || t == "default" { return ColorSpec{} }
	if t == "dim" { return ColorSpec{Valid: true, IsDim: true, HasRGB: true, R: 108, G: 112, B: 134, Has256: true, Idx256: 242, ANSI16: 90} }
	if t[0] == '#' {
		h := t[1:]; if len(h) == 3 { if r, g, b := hexNib(h[0]), hexNib(h[1]), hexNib(h[2]); (r|g|b) >= 0 { return fromRGB(uint8(r*17), uint8(g*17), uint8(b*17)) } }
		if len(h) == 6 { r1, r2, g1, g2, b1, b2 := hexNib(h[0]), hexNib(h[1]), hexNib(h[2]), hexNib(h[3]), hexNib(h[4]), hexNib(h[5]); if (r1|r2|g1|g2|b1|b2) >= 0 { return fromRGB(uint8(r1<<4|r2), uint8(g1<<4|g2), uint8(b1<<4|b2)) } }; return ColorSpec{}
	}
	if idx, err := strconv.Atoi(t); err == nil && idx >= 0 && idx <= 255 { r, g, b := ansi256ToRGB(uint8(idx)); return ColorSpec{Valid: true, HasRGB: true, R: r, G: g, B: b, Has256: true, Idx256: uint8(idx), ANSI16: rgbToANSI16(r, g, b), tcID: rgbToID[uint32(r)<<16|uint32(g)<<8|uint32(b)]} }
	if idx, ok := namedIdx[strings.ReplaceAll(strings.ReplaceAll(t, "-", ""), "_", "")]; ok { c := ansi16RGB[idx]; sgr := uint8(30) + idx; if idx >= 8 { sgr = 90 + idx - 8 }; return ColorSpec{Valid: true, HasRGB: true, R: c[0], G: c[1], B: c[2], Has256: true, Idx256: idx, ANSI16: sgr, tcID: rgbToID[uint32(c[0])<<16|uint32(c[1])<<8|uint32(c[2])]} }
	return ColorSpec{}
}
func hexNib(c byte) int { if c >= '0' && c <= '9' { return int(c - '0') }; if c >= 'a' && c <= 'f' { return int(c - 'a' + 10) }; return -1 }
func fromRGB(r, g, b uint8) ColorSpec { return ColorSpec{Valid: true, HasRGB: true, R: r, G: g, B: b, Has256: true, Idx256: RGBToANSI256(r, g, b), ANSI16: rgbToANSI16(r, g, b), tcID: rgbToID[uint32(r)<<16|uint32(g)<<8|uint32(b)]} }
func buildTC(r, g, b uint8, bg bool) string { var buf [24]byte; out := append(buf[:0], "\x1b[38;2;"...); if bg { out[2] = '4' }; out = strconv.AppendUint(out, uint64(r), 10); out = append(out, ';'); out = strconv.AppendUint(out, uint64(g), 10); out = append(out, ';'); out = strconv.AppendUint(out, uint64(b), 10); return string(append(out, 'm')) }
func RGBToANSI256(r, g, b uint8) uint8 {
	ci := func(v int) int { best, bd := 0, 1000; for i, l := range cubeLevels { d := v - l; if d < 0 { d = -d }; if d < bd { bd, best = d, i } }; return best }
	ri, gi, bi := ci(int(r)), ci(int(g)), ci(int(b)); k := max(0, min(23, ((int(r)+int(g)+int(b))/3-3)/10)); gv := 8 + 10*k
	if sqDist(int(r), int(g), int(b), gv, gv, gv) < sqDist(int(r), int(g), int(b), cubeLevels[ri], cubeLevels[gi], cubeLevels[bi]) { return uint8(232 + k) }; return uint8(16 + 36*ri + 6*gi + bi)
}
func ansi256ToRGB(idx uint8) (uint8, uint8, uint8) { if idx < 16 { c := ansi16RGB[idx]; return c[0], c[1], c[2] }; if idx >= 232 { g := uint8(8 + 10*int(idx-232)); return g, g, g }; n := int(idx - 16); return uint8(cubeLevels[(n/36)%6]), uint8(cubeLevels[(n/6)%6]), uint8(cubeLevels[n%6]) }
func rgbToANSI16(r, g, b uint8) uint8 { best, bd := uint8(37), 1<<30; for _, e := range ansi16Match { if d := sqDist(int(r), int(g), int(b), e[1], e[2], e[3]); d < bd { bd, best = d, uint8(e[0]) } }; return best }
func sqDist(r1, g1, b1, r2, g2, b2 int) int { dr, dg, db := r1-r2, g1-g2, b1-b2; return dr*dr + dg*dg + db*db }
func (p Palette) FGSeq(c ColorSpec) string { if !c.Valid || p.Tier == TierNone { return "" }; if p.Tier == TierTrueColor && c.HasRGB { if c.tcID != 0 { return tcFG[c.tcID] }; return buildTC(c.R, c.G, c.B, false) }; if p.Tier == TierANSI256 && c.Has256 { return fg256[c.Idx256] }; if c.IsDim { return "\x1b[2m" }; if int(c.ANSI16) < len(fg16) && fg16[c.ANSI16] != "" { return fg16[c.ANSI16] }; if c.ANSI16 > 0 { return "\x1b[" + strconv.Itoa(int(c.ANSI16)) + "m" }; return "" }
func (p Palette) BGSeq(c ColorSpec) string { if !c.Valid || p.Tier == TierNone { return "" }; if p.Tier == TierTrueColor && c.HasRGB { if c.tcID != 0 { return tcBG[c.tcID] }; return buildTC(c.R, c.G, c.B, true) }; if p.Tier == TierANSI256 && c.Has256 { return bg256[c.Idx256] }; if p.Tier == TierANSI16 && int(c.ANSI16) < len(bg16) { return bg16[c.ANSI16] }; return "" }
func (p Palette) FG(c ColorSpec, text string) string { if text == "" || p.Tier == TierNone || !c.Valid { return text }; if seq := p.FGSeq(c); seq != "" { return seq + text + "\x1b[0m" }; return text }
func (p Palette) FGBold(c ColorSpec, text string) string { if text == "" || p.Tier == TierNone { return text }; return "\x1b[1m" + p.FGSeq(c) + text + "\x1b[0m" }
func (p Palette) Dim(text string) string { if text == "" || p.Tier == TierNone { return text }; if p.Tier == TierANSI16 || p.Muted.IsDim || !p.Muted.Valid { return "\x1b[2m" + text + "\x1b[0m" }; return p.FGSeq(p.Muted) + text + "\x1b[0m" }
func (p Palette) Pill(fg ColorSpec, text string, hovered bool) string {
	if text == "" || p.Tier == TierNone { return text }
	if hovered { hfg := p.FGSeq(p.HoverFg); if hfg == "" { hfg = p.FGSeq(fg) }; if !p.HoverBg.Valid { return "\x1b[1;4m" + hfg + text + "\x1b[0m" }; return "\x1b[1m" + p.BGSeq(p.HoverBg) + hfg + text + "\x1b[0m" }
	if p.UsePillTint && p.PillBg.Valid { bg := p.BGSeq(p.PillBg); return bg + p.FGSeq(fg) + strings.ReplaceAll(text, "\x1b[0m", "\x1b[0m"+bg) + "\x1b[0m" }
	if fg.Valid { return p.FGSeq(fg) + text + "\x1b[0m" }; return text
}
func (p Palette) ContextColor(usedPct float64, th core.ThresholdsConfig) ColorSpec { crit, comp, warn := th.ContextCritical, th.ContextCompactSoon, th.ContextWarning; if crit <= 0 { crit = 90 }; if comp <= 0 { comp = 80 }; if warn <= 0 { warn = 60 }; if usedPct >= crit { return p.Critical }; if usedPct >= comp { return p.CompactSoon }; if usedPct >= warn { return p.Warning }; return p.OK }
func (p Palette) QuotaRemainingColor(remPct float64, th core.ThresholdsConfig) ColorSpec { crit, warn := th.QuotaLowCritical, th.QuotaLowWarning; if crit <= 0 { crit = 10 }; if warn <= 0 { warn = 30 }; if remPct <= crit { return p.Critical }; if remPct <= warn { return p.Warning }; return p.OK }
func SupportsOSC8() bool {
	switch envLow("AGY_HUD_OSC8") { case "0", "false", "off", "no": return false; case "1", "true", "on", "yes": return true }
	term := envLow("TERM")
	if strings.TrimSpace(os.Getenv("NO_COLOR")) != "" || term == "dumb" || strings.HasPrefix(term, "screen") || strings.TrimSpace(os.Getenv("STY")) != "" { return false }
	return os.Getenv("TERM_PROGRAM") != "Apple_Terminal" || (strings.TrimSpace(os.Getenv("SSH_CONNECTION")) == "" && strings.TrimSpace(os.Getenv("SSH_CLIENT")) == "" && strings.TrimSpace(os.Getenv("SSH_TTY")) == "")
}
func WrapOSC8(id, uri, text string, cfg core.Config) string {
	u := strings.TrimSpace(uri); if text == "" || u == "" { return text }
	if strings.HasPrefix(strings.ToLower(u), core.ActionScheme+"://") { if !cfg.OSC8Actions { return text } } else if !cfg.OSC8Links { return text }
	if !SupportsOSC8() { return text }
	clean := func(s string) string { var b strings.Builder; b.Grow(len(s)); for i := 0; i < len(s); i++ { if c := s[i]; c >= 0x20 && c != 0x7F && c != ';' { b.WriteByte(c) } }; return b.String() }
	// Semicolons in a file name must survive the OSC parameter delimiter.
	safeID, safeURI := clean(id), clean(strings.ReplaceAll(u, ";", "%3B")); if safeURI == "" { return text }; if safeID != "" { return "\x1b]8;id=" + safeID + ";" + safeURI + "\x07" + text + "\x1b]8;;\x07" }; return "\x1b]8;;" + safeURI + "\x07" + text + "\x1b]8;;\x07"
}
func DetectEditor(preferred string) string {
	switch p := strings.ToLower(strings.TrimSpace(preferred)); p { case "cursor", "vscode", "zed", "idea", "file": return p; case "code": return "vscode"; case "jetbrains": return "idea" }
	tp := envLow("TERM_PROGRAM")
	switch { case os.Getenv("CURSOR_TRACE_ID") != "" || tp == "cursor": return "cursor"; case os.Getenv("VSCODE_IPC_HOOK_CLI") != "" || tp == "vscode": return "vscode"; case os.Getenv("ZED_TERM") != "" || tp == "zed": return "zed"; case strings.Contains(envLow("TERMINAL_EMULATOR"), "jetbrains"): return "idea"; default: return "file" }
}
func EditorFileURI(editor, path string, line int) string {
	abs := strings.TrimSpace(path); if abs == "" { return "" }; if !strings.HasPrefix(abs, "/") && !filepath.IsAbs(abs) { if r, err := filepath.Abs(abs); err == nil { abs = r } }
	ed := DetectEditor(editor)
	switch ed {
	case "cursor", "vscode", "zed":
		sl := filepath.ToSlash(abs)
		if !strings.HasPrefix(sl, "/") { sl = "/" + sl }
		parts := strings.Split(sl, "/")
		for i, p := range parts { parts[i] = url.PathEscape(p) }
		u := ed + "://file" + strings.Join(parts, "/")
		if line > 0 { u += ":" + strconv.Itoa(line) }
		return u
	case "idea":
		q := url.Values{"file": {abs}}
		if line > 0 { q.Set("line", strconv.Itoa(line)) }
		return "idea://open?" + q.Encode()
	default:
		return core.FileURI(abs)
	}
}
