package render

import (
	"math"; "net/url"; "os"; "strconv"; "strings"; "sync"; "sync/atomic"; "time"; "unicode/utf8"; "unsafe"
	"github.com/redpeak5421/antigravity-hud/internal/config"; "github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/i18n"; "github.com/redpeak5421/antigravity-hud/internal/term"; "github.com/redpeak5421/antigravity-hud/internal/theme"; "github.com/redpeak5421/antigravity-hud/internal/width"
)

type IconSet struct {
	Model, Project, Git, Worktree, Context, Quota, Speed, Cost, Timer, Sandbox string
	ToolRunning, ToolDone, ToolError, Agent, Swarm, StepActive, StepDone       string
	Media, Clipboard, Screenshot, Checkpoint, Stash, Port                      string
	Preset, Theme, Dashboard, Warning, CompactBolt, CaretDown, CloseX, Eye     string
	Ahead, Behind, Reset, PaceSafe, PaceFast                                   string
	BoxTL, BoxTR, BoxBL, BoxBR, BoxH, BoxV                                     string
}
const win5h, winDay, winWk int64 = 18000, 86400, 604800
const repBoxH, repDsh, repSpc, hexDig = "────────────────────────────────────────────────────────────────", "----------------------------------------------------------------", "                                                                ", "0123456789ABCDEF"
const ( cModel = iota; cEffort; cProject; cGitBr; cGitDirty; cGitAdd; cGitDel; cOK; cWarn; cCompSoon; cCrit; cMuted; cAccent; cToolRun; cToolDone; cToolErr; cAgent; cMedia; cStash; cNone )
const ( uDrQuota = iota; uDrCtx; uDrMedia; uDrGit; uDrAgents; uDrTools; uDrChk; uDrTheme; uDrClose; uPresetNext; uThemeNext; uDashOpen; uDashStudio; uStageClr; uClipClr; uClipOpt; uClipPrev; uToastClear; uCount )
const ( elModel int32 = iota; elProject; elGit; elContext; elQuota; elSpeed; elEnv; elTools; elAgents; elTodos; elMedia; elStash; elPorts; elControls )
const (
	lPillModel = iota; lPillConfirm; lPillProject; lPillGit; lChkUndo; lPillCtx; lPillQuota; lPillSpeed; lPillTools; lPillAgents; lPillTodos; lPillClip; lClipPrev; lClipOpt; lClipClr; lPillShot; lStageShot; lStageMore; lStageClr; lStashPop; lCtrlPreset; lCtrlTheme; lCtrlDash
	lTipConfirm; lTipSpeed; lTipToolsAct; lTipToolsDone; lTipAgents; lTipTodos; lTipClip; lTipClipPrev; lTipClipOpt; lTipClipClr; lTipShot; lTipStageMore; lTipStageClr; lTipPreset; lTipDash
	lDrClose; lDrQuotaCopy; lDrCtxCopy; lDrStageClr; lDrClipPrev; lDrClipOpt; lDrClipClr; lDrGitCopy; lDrAgentsDash; lDrThemeStudio
	lStageItem1; lStageItem2; lStageItem3; lStageItem4; lStageItem5; lStageItem6; lStageItem7; lStageItem8; lStageItem9; lStagePrev1; lStagePrev2; lStagePrev3; lStagePrev4; lStagePrev5; lStagePrev6; lStagePrev7; lStagePrev8; lStagePrev9; lDrTab0; lDrTab1; lDrTab2; lDrTab3; lDrTab4; lDrTab5; lDrTab6; lDrTab7; lPillToast; lTipToast
)

type cachedPal struct { p theme.Palette; seq [cNone + 1]string; dim string }
type convURIs struct { escC string; u [uCount]string }
type strRef struct{ s, e int32 }
type lineRef struct{ s, e, w int32; barCont bool }
type spanRef struct { relX, w int32; id, act, right, tip strRef }
type barRef struct { relX, w, metaS, metaE int32; id, act, right, tip strRef }
type placedBar struct { absX, w, metaS, metaE int32; id, act, right, tip strRef }
type rectRef struct { x, y, w int32; id, act, right, tip strRef }
type segment struct{ el, prio, row, w, start, end, s0, s1, b0, b1 int32 }

var (
	iconSets = [3]IconSet{
		{"✦", "📁", "🌿", "⎇", "🧠", "🔋", "⚡", "$", "⏱", "🔒", "◐", "✓", "✗", "🐝", "🐝", "▸", "☑", "🖼", "📋", "📸", "🛡", "📌", "🌐", "◈", "🎨", "≡", "⚠", "⚡", "▾", "×", "👁", "↑", "↓", "↻", "▲safe", "▼fast", "┌", "┐", "└", "┘", "─", "│"},
		{"✦", "\uf07b", "\ue0a0", "\uf126", "\uf2db", "\uf240", "\uf0e7", "$", "\uf017", "\uf023", "◐", "✓", "✗", "◈", "◈", "▸", "✓", "\uf03e", "\uf0ea", "\uf030", "\uf132", "\uf08d", "\uf0ac", "◈", "\uf1fc", "≡", "⚠", "⚡", "▾", "×", "◉", "⇡", "⇣", "↻", "▲safe", "▼fast", "╭", "╮", "╰", "╯", "─", "│"},
		{"*", "dir:", "git:", "wt:", "Ctx", "Qta", "spd:", "$", "t:", "[sbx]", "*", "+", "x", "@", "@", ">", "+", "img:", "clip:", "shot:", "chk:", "stash:", "port:", "*", "Thm", "Dash", "!", "!", "v", "x", "v", "^", "v", "~", "+safe", "-fast", "+", "+", "+", "+", "-", "|"},
	}
	boxEdges, smoothSub, brailleLv, asciiSpk = [3][4]string{{"┌─ ", " ─┐", "┌ ", "┐"}, {"╭─ ", " ─╮", "╭ ", "╮"}, {"+- ", " -+", "+ ", "+"}}, [9]string{" ", "▏", "▎", "▍", "▌", "▋", "▊", "▉", "█"}, [8]string{"⣀", "⣄", "⣤", "⣦", "⣶", "⣷", "⣿", "⣿"}, [8]byte{'.', '_', '-', '=', '+', '*', '#', '#'}
	uriPaths = [uCount]string{"drawer/toggle/quota", "drawer/toggle/context", "drawer/toggle/media", "drawer/toggle/git", "drawer/toggle/agents", "drawer/toggle/tools", "drawer/toggle/checkpoints", "drawer/toggle/theme", "drawer/close", "preset/next", "theme/next", "dashboard/open", "dashboard/open/studio", "stage/clear", "clip/clear", "clip/optimize", "media/viewer/clipboard", "toast/clear"}
	litTab = [...]string{
		"pill.model", "pill.confirm", "pill.project", "pill.git", "checkpoint.undo", "pill.context", "pill.quota", "pill.speed", "pill.tools", "pill.agents", "pill.todos", "pill.clipboard", "clip.preview", "clip.optimize", "clip.clear", "pill.screenshot", "stage.screenshot", "stage.more", "stage.clear", "stash.pop", "ctrl.preset", "ctrl.theme", "ctrl.dashboard",
		"Awaiting user tool confirmation", "Token velocity & session cost", "Active tool execution", "Recent completed tools", "Toggle Subagents & Swarm Roster", "Toggle Steps Checklist", "Clipboard image guard", "Preview clipboard image", "Downscale/compress clipboard image <=1280px", "Clear clipboard image", "Stage recent screenshot", "Show all staged attachments", "Clear all unpinned staged media", "Cycle HUD preset (compact -> standard -> full)", "Open interactive HUD Dashboard",
		"drawer.close", "drawer.quota.copy", "drawer.ctx.copy", "drawer.stage.clear", "drawer.clip.preview", "drawer.clip.optimize", "drawer.clip.clear", "drawer.git.copy", "drawer.agents.dash", "drawer.theme.studio",
		"stage.item.1", "stage.item.2", "stage.item.3", "stage.item.4", "stage.item.5", "stage.item.6", "stage.item.7", "stage.item.8", "stage.item.9", "stage.preview.1", "stage.preview.2", "stage.preview.3", "stage.preview.4", "stage.preview.5", "stage.preview.6", "stage.preview.7", "stage.preview.8", "stage.preview.9", "drawer.tab.quota", "drawer.tab.context", "drawer.tab.media", "drawer.tab.git", "drawer.tab.agents", "drawer.tab.tools", "drawer.tab.checkpoints", "drawer.tab.theme", "pill.toast", "Click to dismiss status",
	}
	escTab [256]uint8; decTab [256]string; palCache [8][4]cachedPal; catCache [8]i18n.Catalog; tabLbls, tabTips [8][8]string; allLangs []i18n.LanguageInfo; lastURIs atomic.Pointer[convURIs]
	ctxPool = sync.Pool{New: func() any { return &renderCtx{buf: make([]byte, 0, 2048), lineBuf: make([]byte, 0, 3072), meta: make([]byte, 0, 1536), tmp: make([]byte, 0, 1024), spans: make([]spanRef, 0, 32), bars: make([]barRef, 0, 8), placedBars: make([]placedBar, 0, 8), segs: make([]segment, 0, 20), rects: make([]rectRef, 0, 32), lines: make([]lineRef, 0, 12)} }}
)

func init() {
	for i := range 256 { decTab[i] = strconv.Itoa(i); c := byte(i); switch { case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~': escTab[i] = 0; case c == '$' || c == '&' || c == '+' || c == ',' || c == ':' || c == '=' || c == '@': escTab[i] = 1; case c == ' ': escTab[i] = 2; default: escTab[i] = 3 } }
	for ti, name := range core.BuiltInThemes { for tier := theme.TierNone; tier <= theme.TierTrueColor; tier++ { palCache[ti][tier] = buildCachedPal(theme.ResolveWithTier(name, core.ColorsConfig{}, tier)) } }
	allLangs = i18n.AllLanguages(); for li, code := range core.BuiltInLanguages { c := i18n.Lookup(code); catCache[li] = c; for di, dk := range core.AllDrawerKinds { lbl := c.DrawerTabLabel(dk); tabLbls[li][di], tabTips[li][di] = lbl, strings.Replace(c.DrawerSwitchTipFmt, "%s", lbl, 1) } }
}

func IconsFor(m core.IconMode) IconSet { return iconSets[iconIdx(m)] }
func IconsForConfig(cfg core.Config) IconSet { ic := iconSets[iconIdx(cfg.IconMode)]; applyIconOverrides(&ic, &cfg.Icons); return ic }
func applyIconOverrides(dst *IconSet, ov *core.IconsConfig) {
	if ov == nil || *ov == (core.IconsConfig{}) { return }
	set := func(t *string, v string) { if v == "" { return }; if strings.EqualFold(v, "none") { *t = "" } else { *t = v } }
	set(&dst.Model, ov.Model); set(&dst.Project, ov.Project); set(&dst.Git, ov.Git); set(&dst.Worktree, ov.Worktree); set(&dst.Context, ov.Context); set(&dst.Quota, ov.Quota); set(&dst.Speed, ov.Speed); set(&dst.Cost, ov.Cost); set(&dst.Timer, ov.Timer); set(&dst.Sandbox, ov.Sandbox)
	set(&dst.ToolRunning, ov.ToolRunning); set(&dst.ToolDone, ov.ToolDone); set(&dst.ToolError, ov.ToolError); set(&dst.Agent, ov.Agent); set(&dst.Swarm, ov.Swarm); set(&dst.StepActive, ov.StepActive); set(&dst.StepDone, ov.StepDone)
	set(&dst.Media, ov.Media); set(&dst.Clipboard, ov.Clipboard); set(&dst.Screenshot, ov.Screenshot); set(&dst.Checkpoint, ov.Checkpoint); set(&dst.Stash, ov.Stash); set(&dst.Port, ov.Port)
	set(&dst.Preset, ov.Preset); set(&dst.Theme, ov.Theme); set(&dst.Dashboard, ov.Dashboard); set(&dst.Warning, ov.Warning); set(&dst.CompactBolt, ov.CompactBolt); set(&dst.Ahead, ov.Ahead); set(&dst.Behind, ov.Behind); set(&dst.Reset, ov.Reset); set(&dst.PaceSafe, ov.PaceSafe); set(&dst.PaceFast, ov.PaceFast)
}
func iconIdx(m core.IconMode) int      { if m == core.IconModeASCII { return 2 }; if m == core.IconModeNerdFont { return 1 }; return 0 }
func pick[T any](c bool, a, b T) T     { if c { return a }; return b }
func b2s(b []byte) string              { return unsafe.String(unsafe.SliceData(b), len(b)) }
func uRef(i int) strRef                { return strRef{-int32(i + 1), -1} }
func lRef(i int) strRef                { return strRef{-int32(i + 1), -2} }
func (r strRef) nonEmpty() bool        { return r.e < 0 || r.e > r.s }
func themeIdx(s string) int            { switch s { case "antigravity": return 0; case "grok-neon": return 1; case "catppuccin": return 2; case "tokyo-night": return 3; case "nord": return 4; case "gruvbox": return 5; case "zen-mono": return 6; case "light": return 7 }; return -1 }
func langIdx(s string) int             { switch s { case "en": return 0; case "zh-CN": return 1; case "zh-TW": return 2; case "ja": return 3; case "ko": return 4; case "ru": return 5; case "fr": return 6; case "de": return 7 }; return -1 }
func buildCachedPal(p theme.Palette) cachedPal { cp := cachedPal{p: p, dim: computeDimSeq(p)}; var b [24]byte; for i := range cNone { if out, ok := appFGSeq(b[:0], p.Tier, cp.specOf(i)); ok { cp.seq[i] = string(out) } }; return cp }
func (cp *cachedPal) specOf(ci int) theme.ColorSpec { specs := [cNone]theme.ColorSpec{cp.p.Model, cp.p.Effort, cp.p.Project, cp.p.GitBranch, cp.p.GitDirty, cp.p.GitAdded, cp.p.GitDeleted, cp.p.OK, cp.p.Warning, cp.p.CompactSoon, cp.p.Critical, cp.p.Muted, cp.p.Accent, cp.p.ToolRunning, cp.p.ToolDone, cp.p.ToolError, cp.p.Agent, cp.p.Media, cp.p.Stash}; if ci >= 0 && ci < cNone { return specs[ci] }; return theme.ColorSpec{} }
func getConvURIs(escC string) *convURIs { if cur := lastURIs.Load(); cur != nil && cur.escC == escC { return cur }; cu := &convURIs{escC: escC}; suf := pick(escC != "", "?s="+escC, ""); for i, p := range uriPaths { cu.u[i] = "agy-hud://" + p + suf }; lastURIs.Store(cu); return cu }
func visW(s string) int { for i := 0; i < len(s); i++ { if s[i] < 0x20 || s[i] > 0x7E { return visWSlow(s, i) } }; return len(s) }
func visWSlow(s string, i int) int {
	w := i; for i < len(s) {
		if c := s[i]; c >= 0x20 && c <= 0x7E { w++; i++; continue }; if s[i] == '\x1b' { return width.VisibleWidth(s) }
		r, sz := utf8.DecodeRuneInString(s[i:]); if r == utf8.RuneError && sz <= 1 { return width.VisibleWidth(s) }
		switch { case (r >= 0x00A1 && r <= 0x02FF && r != 0x00AD) || (r >= 0x2010 && r <= 0x2027) || (r >= 0x2190 && r <= 0x2319) || r == 0x23F1 || (r >= 0x2500 && r <= 0x25FC) || r == 0x2611 || r == 0x26A0 || (r >= 0x2713 && r <= 0x2726) || (r >= 0x2800 && r <= 0x28FF) || (r >= 0xE000 && r <= 0xF8FF): w++; case r == 0x26A1 || (r >= 0x1F300 && r <= 0x1F64F && !(r >= 0x1F3FB && r <= 0x1F3FF)) || (r >= 0x1F680 && r <= 0x1F6FF) || (r >= 0x1F900 && r <= 0x1F9FF) || (r >= 0x1FA70 && r <= 0x1FAFF): w += 2; default: return width.VisibleWidth(s) }; i += sz
	}; return w
}
func truncTo(dst []byte, s string, maxW int) string { if maxW <= 0 || s == "" { return "" }; for i := 0; i < len(s); i++ { if s[i] < 0x20 || s[i] > 0x7E { if len(s) <= maxW && strings.IndexByte(s, '\t') < 0 { return s }; return width.Truncate(s, maxW, "…") } }; if len(s) <= maxW { return s }; if maxW == 1 { return "…" }; return b2s(append(append(dst, s[:maxW-1]...), "…"...)) }
func appQuote(dst []byte, s string) []byte { for i := 0; i < len(s); i++ { if c := s[i]; c < 0x20 || c > 0x7E || c == '"' || c == '\\' { return strconv.AppendQuote(dst, s) } }; return append(append(append(dst, '"'), s...), '"') }
func appRep(dst []byte, pat string, u, n int) []byte { for m := len(pat) / u; n > 0; { k := min(n, m); dst = append(dst, pat[:k*u]...); n -= k }; return dst }
func computeDimSeq(p theme.Palette) string { if p.Tier == theme.TierNone { return "" }; if p.Tier == theme.TierANSI16 || p.Muted.IsDim || !p.Muted.Valid { return "\x1b[2m" }; var b [24]byte; out, _ := appFGSeq(b[:0], p.Tier, p.Muted); return string(out) }
func appFGSeq(dst []byte, tier theme.ColorTier, c theme.ColorSpec) ([]byte, bool) { if !c.Valid || tier == theme.TierNone { return dst, false }; if tier == theme.TierTrueColor && c.HasRGB { return append(append(append(append(append(append(append(dst, "\x1b[38;2;"...), decTab[c.R]...), ';'), decTab[c.G]...), ';'), decTab[c.B]...), 'm'), true }; if tier == theme.TierANSI256 && c.Has256 { return append(append(append(dst, "\x1b[38;5;"...), decTab[c.Idx256]...), 'm'), true }; if c.IsDim { return append(dst, "\x1b[2m"...), true }; if c.ANSI16 > 0 { return append(append(append(dst, "\x1b["...), decTab[c.ANSI16]...), 'm'), true }; return dst, false }
func appSeqWrap(dst []byte, seq, s string) []byte { if s == "" || seq == "" { return append(dst, s...) }; if n := len(seq) + len(s) + 4; cap(dst)-len(dst) >= n { o := len(dst); dst = dst[:o+n]; o += copy(dst[o:], seq); o += copy(dst[o:], s); copy(dst[o:], "\x1b[0m"); return dst }; return append(append(append(dst, seq...), s...), "\x1b[0m"...) }
func appBoldWrap(dst []byte, tier theme.ColorTier, seq, s string) []byte { if s == "" || tier == theme.TierNone { return append(dst, s...) }; return append(append(append(append(dst, "\x1b[1m"...), seq...), s...), "\x1b[0m"...) }

func appBarSeq(dst []byte, pct float64, cells int, style core.BarStyle, mode core.IconMode, fSeq, dSeq string) []byte {
	if cells <= 0 { return dst }; pct = max(0.0, min(100.0, pct)); if mode == core.IconModeASCII { style = core.BarStyleASCII }
	var fb, eb [256]byte; f, e := fb[:0], eb[:0]; rep := func(b []byte, s string, n int) []byte { for range n { b = append(b, s...) }; return b }
	discrete := func(fg, eg string) {
		n := min(cells, int(math.Round(pct/100*float64(cells)))); if pct > 0 && n == 0 { n = 1 }
		f, e = rep(f, fg, n), rep(e, eg, cells-n)
	}
	switch style {
	case core.BarStyleASCII: discrete("#", "-")
	case core.BarStyleBlock: discrete("█", "░")
	case core.BarStyleDot: discrete("●", "·")
	case core.BarStyleParallelogram: discrete("▰", "▱")
	case core.BarStylePill: discrete("━", "─")
	case core.BarStylePipe: discrete("┃", "┆")
	case core.BarStyleSegmented: discrete("▪", "▫")
	case core.BarStyleDiamond: discrete("◆", "◇")
	case core.BarStyleStar: discrete("✦", "·")
	case core.BarStyleThin: discrete("▄", "─")
	case core.BarStyleShaded:
		tot := min(cells*3, int(math.Round(pct/100*float64(cells*3)))); if pct > 0 && tot == 0 { tot = 1 }
		full, rem, emp := tot/3, tot%3, cells-tot/3; f = rep(f, "█", full)
		if rem == 2 && emp > 0 { f = append(f, "▓"...); emp-- } else if rem == 1 && emp > 0 { f = append(f, "▒"...); emp-- }
		e = rep(e, "░", emp)
	case core.BarStyleBraille: e8 := int(math.Round(pct / 100 * float64(cells*7))); if pct > 0 && e8 == 0 { e8 = 1 }; for i := range cells { if r := e8 - i*7; r >= 7 { f = append(f, "⣿"...) } else if r > 0 { f = append(f, brailleLv[r]...) } else { e = append(e, "⣀"...) } }
	default: tot := min(cells*8, int(math.Round(pct/100*float64(cells*8)))); if pct > 0 && tot == 0 { tot = 1 }; full, rem, emp := tot/8, tot%8, cells-tot/8; f = rep(f, "█", full); if rem > 0 && emp > 0 { f = append(f, smoothSub[rem]...); emp-- }; e = rep(e, "░", emp)
	}; return appSeqWrap(appSeqWrap(dst, fSeq, b2s(f)), dSeq, b2s(e))
}
func RenderBar(pct float64, cells int, style core.BarStyle, iconMode core.IconMode, pal theme.Palette, fillColor theme.ColorSpec) string { var fs [24]byte; fSeq, _ := appFGSeq(fs[:0], pal.Tier, fillColor); return string(appBarSeq(make([]byte, 0, cells*3+48), pct, cells, style, iconMode, b2s(fSeq), computeDimSeq(pal))) }
func appSparkSeq(dst []byte, hist []int, maxPts int, mode core.IconMode, fSeq string) ([]byte, int) {
	if len(hist) == 0 || maxPts <= 0 { return dst, 0 }; sl := hist[max(0, len(hist)-maxPts):]; minV, maxV, pos := sl[0], sl[0], false; for _, v := range sl { pos, minV, maxV = pos || v > 0, min(minV, v), max(maxV, v) }; if !pos { return dst, 0 }
	if fSeq != "" { dst = append(dst, fSeq...) }; for _, v := range sl { lvl := pick(maxV > 0, 4, 3); if sp := maxV - minV; sp > 0 { lvl = max(0, min(6, ((v-minV)*6)/sp)) }; if mode == core.IconModeASCII { dst = append(dst, asciiSpk[lvl]) } else { dst = append(dst, brailleLv[lvl]...) } }; if fSeq != "" { dst = append(dst, "\x1b[0m"...) }; return dst, len(sl)
}
func RenderSparkline(history []int, maxPoints int, iconMode core.IconMode, pal theme.Palette, fg theme.ColorSpec) string { var fs [24]byte; fSeq, _ := appFGSeq(fs[:0], pal.Tier, fg); b, _ := appSparkSeq(make([]byte, 0, maxPoints*3+32), history, maxPoints, iconMode, b2s(fSeq)); return string(b) }
func trimDot0(b []byte) []byte { return pick(len(b) >= 2 && b[len(b)-2] == '.' && b[len(b)-1] == '0', b[:max(0, len(b)-2)], b) }
func appTok(dst []byte, n int) []byte { n = max(0, n); if n >= 1_000_000 { if v := float64(n) / 1e6; v >= 10 { return append(strconv.AppendFloat(dst, v, 'f', 0, 64), 'M') }; return append(trimDot0(strconv.AppendFloat(dst, float64(n)/1e6, 'f', 1, 64)), 'M') }; if n >= 100_000 { return append(strconv.AppendInt(dst, int64((n+500)/1000), 10), 'k') }; if n >= 1_000 { return append(trimDot0(strconv.AppendFloat(dst, float64(n)/1e3, 'f', 1, 64)), 'k') }; return strconv.AppendInt(dst, int64(n), 10) }
func appBytes(dst []byte, b int64) []byte { b = max(int64(0), b); if b >= 1<<20 { return append(strconv.AppendFloat(dst, float64(b)/(1<<20), 'f', 1, 64), "MB"...) }; if b >= 1<<10 { return append(strconv.AppendInt(dst, (b+512)/1024, 10), 'K') }; return append(strconv.AppendInt(dst, b, 10), 'B') }
func appDur(dst []byte, sec int64, sp string) []byte { if sec <= 0 { return append(dst, "0s"...) }; if sec < 60 { return append(strconv.AppendInt(dst, sec, 10), 's') }; if m := sec / 60; m < 60 { return append(strconv.AppendInt(dst, m, 10), 'm') } else if h, rm := m/60, m%60; h < 24 { dst = append(strconv.AppendInt(dst, h, 10), 'h'); if rm > 0 { dst = append(strconv.AppendInt(append(dst, sp...), rm, 10), 'm') }; return dst } else { d, rh := h/24, h%24; dst = append(strconv.AppendInt(dst, d, 10), 'd'); if rh > 0 { dst = append(strconv.AppendInt(append(dst, sp...), rh, 10), 'h') }; return dst } }
func appUSD(dst []byte, u float64) []byte { return strconv.AppendFloat(append(dst, '$'), u, 'f', pick(u < 0.01, 3, 2), 64) }
func appQPct(dst []byte, pct float64, prec bool) []byte { if pct >= 99.95 { return append(dst, "100%"...) }; if pct <= 0.04 { return append(dst, "0%"...) }; if prec { return append(trimDot0(strconv.AppendFloat(dst, pct, 'f', 1, 64)), '%') }; return append(strconv.AppendFloat(dst, pct, 'f', 0, 64), '%') }
func FormatTokens(n int) string             { var a [24]byte; return string(appTok(a[:0], n)) }
func FormatBytes(b int64) string            { var a [24]byte; return string(appBytes(a[:0], b)) }
func FormatDuration(sec int64) string       { var a [24]byte; return string(appDur(a[:0], sec, "")) }
func FormatDurationSpaced(sec int64) string { var a [24]byte; return string(appDur(a[:0], sec, " ")) }
func FormatUSD(usd float64) string          { var a [24]byte; return string(appUSD(a[:0], usd)) }

type QuotaWindow struct { Key, Label string; Pct float64; ResetSec, WindowSec int64; UnusedFull, PaceSafe bool }
type QuotaGroup struct { ID, ShortLabel, Title, ModelsDesc string; Active bool; FiveHour, Weekly *QuotaWindow; ExtraBuckets []QuotaWindow }
type QuotaAnalysis struct { PlanLabel, RawPlanTier, ActiveGroupKey string; Groups []QuotaGroup; CreditsRemaining *int64; BankedResets, BankedClaimable int }
func (g QuotaGroup) HasData() bool               { return g.FiveHour != nil || g.Weekly != nil || len(g.ExtraBuckets) > 0 }
func (g QuotaGroup) BindingWindow() *QuotaWindow { var best *QuotaWindow; for _, w := range [2]*QuotaWindow{g.FiveHour, g.Weekly} { if w != nil && (best == nil || w.Pct < best.Pct) { best = w } }; for i := range g.ExtraBuckets { if best == nil || g.ExtraBuckets[i].Pct < best.Pct { best = &g.ExtraBuckets[i] } }; return best }
func (qa QuotaAnalysis) HasData() bool           { return len(qa.Groups) > 0 || qa.CreditsRemaining != nil }
func (qa QuotaAnalysis) SummaryText() string     { var b [192]byte; return string(qa.appendSummary(b[:0])) }
func (qa QuotaAnalysis) appendSummary(b []byte) []byte { s0 := len(b); sep := func() { if len(b) > s0 { b = append(b, " | "...) } }; if qa.RawPlanTier != "" { b = append(b, qa.RawPlanTier...) }; addW := func(w *QuotaWindow) { if w != nil { b = append(strconv.AppendFloat(append(append(append(b, ' '), w.Label...), ':'), w.Pct, 'f', 2, 64), '%') } }; for _, g := range qa.Groups { if g.HasData() { sep(); b = append(b, g.ShortLabel...); addW(g.FiveHour); addW(g.Weekly); for i := range g.ExtraBuckets { addW(&g.ExtraBuckets[i]) } } }; if qa.CreditsRemaining != nil { sep(); b = strconv.AppendInt(append(b, "Credits:"...), *qa.CreditsRemaining, 10) }; if qa.BankedResets > 0 { sep(); b = strconv.AppendInt(append(b, "BankedResets:"...), int64(qa.BankedResets), 10) }; if len(b) == s0 { return append(b, "No quota telemetry"...) }; return b }
func hasAny(s string, subs ...string) bool       { for _, x := range subs { if strings.Contains(s, x) { return true } }; return false }
func lowerTo(dst []byte, s string) []byte        { for i := 0; i < len(s); i++ { c := s[i]; if c >= 'A' && c <= 'Z' { c += 32 }; dst = append(dst, c) }; return dst }
func sortStrs(ks []string)                       { for i := 1; i < len(ks); i++ { for j := i; j > 0 && ks[j] < ks[j-1]; j-- { ks[j], ks[j-1] = ks[j-1], ks[j] } } }
func mkWin(k, lbl string, pct float64, rSec, wSec int64) QuotaWindow { return QuotaWindow{k, lbl, pct, rSec, wSec, pct >= 99.95 && rSec <= 0, pick(rSec > 0, pct/100+0.05 >= float64(rSec)/float64(wSec), pct/100 >= 0.35)} }
func AnalyzeQuota(status *core.StatusLineData, now time.Time) QuotaAnalysis { var qa QuotaAnalysis; var lk [256]byte; analyzeQuotaInto(&qa, new([4]QuotaWindow), new([2]QuotaGroup), new(int64), &lk, status, now); return qa }
func analyzeQuotaInto(qa *QuotaAnalysis, wBuf *[4]QuotaWindow, gBuf *[2]QuotaGroup, cBuf *int64, lkBuf *[256]byte, status *core.StatusLineData, now time.Time) {
	*qa = QuotaAnalysis{ActiveGroupKey: "gemini"}; if status == nil { return }; if now.IsZero() { now = time.Now() }
	lb := lkBuf[:0]; putLow := func(s string) string { o := len(lb); lb = lowerTo(lb, s); return b2s(lb[o:]) }
	if qa.RawPlanTier = strings.TrimSpace(status.PlanTier); qa.RawPlanTier != "" { switch qa.RawPlanTier { case "Ultra", "Pro", "Free", "Team", "Enterprise": qa.PlanLabel = qa.RawPlanTier; default: p := putLow(qa.RawPlanTier); switch { case strings.Contains(p, "ultra"): qa.PlanLabel = "Ultra"; case strings.Contains(p, "pro"): qa.PlanLabel = "Pro"; case strings.Contains(p, "free"): qa.PlanLabel = "Free"; case strings.Contains(p, "team"): qa.PlanLabel = "Team"; case strings.Contains(p, "enterprise"): qa.PlanLabel = "Enterprise"; default: qa.PlanLabel = width.Truncate(qa.RawPlanTier, 12, "…") } } }
	if status.BankedResets != nil { qa.BankedResets, qa.BankedClaimable = status.BankedResets.TotalRemaining, status.BankedResets.ClaimableCount }
	if status.Model != nil { id, nm := status.Model.ID, status.Model.DisplayName; if !(strings.HasPrefix(id, "gemini") || strings.HasPrefix(id, "Gemini")) && (hasAny(putLow(id), "claude", "opus", "sonnet", "haiku", "gpt", "o1-", "o3-", "o4-", "3p") || hasAny(putLow(nm), "claude", "opus", "sonnet", "haiku", "gpt", "o1-", "o3-", "o4-", "3p")) { qa.ActiveGroupKey = "3p" } }
	if len(status.Quota) == 0 { return }
	var ka [16]string; keys := ka[:0]; if len(status.Quota) > 16 { keys = make([]string, 0, len(status.Quota)) }; for k := range status.Quota { keys = append(keys, k) }; sortStrs(keys)
	grps := [2]QuotaGroup{{ID: "gemini", ShortLabel: "Gem", Title: "GEMINI MODELS", ModelsDesc: "Gemini 4 Neon, Carbon, Hydrogen, Orchestrator"}, {ID: "3p", ShortLabel: "C/G", Title: "CLAUDE & GPT MODELS", ModelsDesc: "Claude Opus, Claude Sonnet, GPT"}}
	type ent struct { k, lk string; pct float64; rSec int64 }; var ea [8]ent; ents := ea[:0]
	for _, k := range keys { b := status.Quota[k]; if b.Disabled { continue }; lk := putLow(strings.TrimSpace(k)); if b.RemainingAmount != nil && (b.RemainingFraction == nil || hasAny(lk, "credit", "overage")) { *cBuf = *b.RemainingAmount; qa.CreditsRemaining = cBuf; if b.RemainingFraction == nil { continue } }; if b.RemainingFraction == nil { continue }; var rSec int64; if b.ResetInSeconds != nil && *b.ResetInSeconds > 0 { rSec = *b.ResetInSeconds } else if b.ResetTime != nil && b.ResetTime.After(now) { rSec = int64(b.ResetTime.Sub(now).Seconds()) }; ents = append(ents, ent{k, lk, max(0.0, min(100.0, float64(*b.RemainingFraction)*100)), rSec}) }
	is5h, isWk, isDed, is3p := func(s string) bool { return hasAny(s, "5h", "five", "hourly") }, func(s string) bool { return hasAny(s, "week", "7d") }, func(s string) bool { return hasAny(s, "neon", "carbon", "hydrogen", "argon", "orchestrator") }, func(s string) bool { return strings.HasPrefix(s, "3p") || hasAny(s, "claude", "gpt", "third") }
	mkEx := func(e ent) QuotaWindow { c := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(e.k), "gemini-"), "3p-"); return mkWin(e.k, width.Truncate(pick(c != "", c, e.k), 14, "…"), e.pct, e.rSec, pick(isWk(e.lk) || e.rSec > winDay, winWk, pick(!is5h(e.lk) && e.rSec > win5h, winDay, win5h))) }
	setW := func(gi, sl int, w QuotaWindow) *QuotaWindow { wBuf[gi*2+sl] = w; return &wBuf[gi*2+sl] }
	var pa [16]bool; placed := pa[:min(len(ents), 16)]; if len(ents) > 16 { placed = make([]bool, len(ents)) }; nPl := 0
	for i, e := range ents {
		switch e.lk {
		case "gemini-5h": grps[0].FiveHour, placed[i] = setW(0, 0, mkWin(e.k, "5h", e.pct, e.rSec, win5h)), true; nPl++
		case "gemini-weekly", "gemini-week", "gemini-7d": grps[0].Weekly, placed[i] = setW(0, 1, mkWin(e.k, "week", e.pct, e.rSec, winWk)), true; nPl++
		case "3p-5h": grps[1].FiveHour, placed[i] = setW(1, 0, mkWin(e.k, "5h", e.pct, e.rSec, win5h)), true; nPl++
		case "3p-weekly", "3p-week", "3p-7d": grps[1].Weekly, placed[i] = setW(1, 1, mkWin(e.k, "week", e.pct, e.rSec, winWk)), true; nPl++
		case "gemini-pro", "gemini-flash":
		default: gi := -1; if strings.HasPrefix(e.lk, "gemini") { if !isDed(e.lk) { gi = 0 } } else if is3p(e.lk) { gi = 1 }; if gi < 0 { continue }; pref := pick(gi == 0, "gemini", "3p"); if is5h(e.lk) && (grps[gi].FiveHour == nil || e.lk == pref+"-5h") { grps[gi].FiveHour, placed[i] = setW(gi, 0, mkWin(e.k, "5h", e.pct, e.rSec, win5h)), true; nPl++ } else if isWk(e.lk) && (grps[gi].Weekly == nil || e.lk == pref+"-weekly" || e.lk == pref+"-week" || e.lk == pref+"-7d") { grps[gi].Weekly, placed[i] = setW(gi, 1, mkWin(e.k, "week", e.pct, e.rSec, winWk)), true; nPl++ }
		}
	}
	act := pick(qa.ActiveGroupKey == "3p", 1, 0)
	if nPl < len(ents) {
		for i, e := range ents {
			if placed[i] { continue }
			if e.lk == "gemini-pro" || e.lk == "gemini-flash" { if e.rSec > 0 && e.rSec <= 21600 && grps[0].FiveHour == nil { grps[0].FiveHour = setW(0, 0, mkWin(e.k, "5h", e.pct, e.rSec, win5h)) } else if e.rSec > winDay && grps[0].Weekly == nil { grps[0].Weekly = setW(0, 1, mkWin(e.k, "week", e.pct, e.rSec, winWk)) } else { grps[0].ExtraBuckets = append(grps[0].ExtraBuckets, mkEx(e)) }; continue }
			if isDed(e.lk) { if grps[0].Weekly == nil && isWk(e.lk) { grps[0].Weekly = setW(0, 1, mkWin(e.k, "week", e.pct, e.rSec, winWk)) } else { grps[0].ExtraBuckets = append(grps[0].ExtraBuckets, mkEx(e)) }; continue }
			gi := pick(strings.HasPrefix(e.lk, "gemini"), 0, pick(is3p(e.lk), 1, act)); if (is5h(e.lk) || (!isWk(e.lk) && e.rSec > 0 && e.rSec <= 21600)) && grps[gi].FiveHour == nil { grps[gi].FiveHour = setW(gi, 0, mkWin(e.k, "5h", e.pct, e.rSec, win5h)) } else if (isWk(e.lk) || e.rSec > winDay) && grps[gi].Weekly == nil { grps[gi].Weekly = setW(gi, 1, mkWin(e.k, "week", e.pct, e.rSec, winWk)) } else { grps[gi].ExtraBuckets = append(grps[gi].ExtraBuckets, mkEx(e)) }
		}
	}
	for i := range grps { if grps[i].Weekly != nil && grps[i].FiveHour != nil && grps[i].Weekly.Pct <= 0 { w := mkWin(grps[i].FiveHour.Key, grps[i].FiveHour.Label, 0, grps[i].FiveHour.ResetSec, grps[i].FiveHour.WindowSec); w.UnusedFull = false; *grps[i].FiveHour = w } }
	grps[act].Active = true; n := 0; for _, gi := range [2]int{act, 1 - act} { if grps[gi].HasData() { gBuf[n] = grps[gi]; n++ } }; qa.Groups = gBuf[:n]
}

type renderCtx struct {
	snap *core.HudSnapshot; cfg *core.Config; cfgBuf core.Config; cp *cachedPal; cpBuf cachedPal; ic *IconSet; icBuf IconSet; cu *convURIs
	preset core.Preset; stage, eff, icIdx int; escC, hov string; oscOK bool; now time.Time
	buf, lineBuf, meta, tmp []byte; spans []spanRef; bars []barRef; placedBars []placedBar; segs []segment; rects []rectRef; lines []lineRef
	rows [3][16]segment; seg0, sp0, bar0, segW int; sb1, sb2 [512]byte; sb3, lkBuf [256]byte; qa QuotaAnalysis; qwBuf [4]QuotaWindow; qgBuf [2]QuotaGroup; qcBuf int64; qaReady, patchedLines bool
}

func (rc *renderCtx) refView(r strRef) string { if r.s >= 0 && r.e > r.s { return b2s(rc.meta[r.s:r.e]) }; if r.e == -1 { return rc.cu.u[-r.s-1] }; if r.e == -2 { return litTab[-r.s-1] }; return "" }
func (rc *renderCtx) initConfig(snap *core.HudSnapshot) {
	c := &snap.Config; empty := c.Preset == "" && len(c.ElementOrder) == 0 && len(c.Lines) == 0 && !c.Display.ShowModel && c.Theme == ""
	qdOK := c.Display.QuotaDisplay == "summary" || c.Display.QuotaDisplay == "bar" || c.Display.QuotaDisplay == "bar-only" || c.Display.QuotaDisplay == "bar-percent" || c.Display.QuotaDisplay == "percent"
	tsOK := c.Display.ToastStyle == "" || c.Display.ToastStyle == "bubble" || c.Display.ToastStyle == "line" || c.Display.ToastStyle == "inline" || c.Display.ToastStyle == "off"
	valid := !empty && (c.Preset == core.PresetZen || c.Preset == core.PresetCompact || c.Preset == core.PresetStandard || c.Preset == core.PresetFull) && (c.LineLayout == core.LineLayoutExpanded || c.LineLayout == core.LineLayoutCompact) && (c.LineWrap == core.LineWrapFold || c.LineWrap == core.LineWrapShed || c.LineWrap == core.LineWrapHybrid) && (c.IconMode == core.IconModeUnicode || c.IconMode == core.IconModeNerdFont || c.IconMode == core.IconModeASCII) && core.IsValidBarStyle(c.Display.BarStyle) && (c.Display.QuotaBarStyle == "" || core.IsValidBarStyle(c.Display.QuotaBarStyle)) && qdOK && tsOK && (c.Display.ModelFormat == "full" || c.Display.ModelFormat == "compact" || c.Display.ModelFormat == "short") && (c.Display.ContextValue == "percent" || c.Display.ContextValue == "tokens" || c.Display.ContextValue == "remaining" || c.Display.ContextValue == "both") && c.Separator != "" && c.PathLevels >= 0 && c.PathLevels <= 6 && c.Display.BarWidth >= 0 && c.Display.BarWidth <= 40 && c.Display.BarHeight >= 1 && c.Display.BarHeight <= 3 && c.Display.QuotaBarWidth >= 1 && c.Display.QuotaBarWidth <= 40 && themeIdx(c.Theme) >= 0 && langIdx(c.Language) >= 0 && len(c.ElementOrder) > 0 && c.Thresholds.ContextWarning > 0 && c.Thresholds.ContextWarning <= c.Thresholds.ContextCompactSoon && c.Thresholds.ContextCompactSoon <= c.Thresholds.ContextCritical && c.Thresholds.ContextCritical <= 100 && c.Thresholds.QuotaLowCritical > 0 && c.Thresholds.QuotaLowCritical <= c.Thresholds.QuotaLowWarning && c.Thresholds.QuotaLowWarning < 100 && c.Thresholds.CostMinUSD >= 0
	if valid && strings.TrimSpace(string(snap.UI.ActivePreset)) == "" && strings.TrimSpace(snap.UI.ActiveTheme) == "" && !((c.OSC8Actions || c.OSC8Links) && (snap.UI.DockActive || os.Getenv("AGY_HUD_DOCK_ACTIVE") == "1" || os.Getenv("AGY_HUD_PTY_ACTIVE") == "1")) { rc.cfg = c; return }
	if empty { rc.cfgBuf = core.DefaultConfig() } else { rc.cfgBuf = config.Validate(*c) }; if p := strings.TrimSpace(string(snap.UI.ActivePreset)); p != "" { rc.cfgBuf = core.ApplyPreset(rc.cfgBuf, core.NormalizePreset(p)) }; if t := strings.TrimSpace(snap.UI.ActiveTheme); t != "" { rc.cfgBuf.Theme = theme.NormalizeThemeName(t) }; if (rc.cfgBuf.OSC8Actions || rc.cfgBuf.OSC8Links) && (snap.UI.DockActive || os.Getenv("AGY_HUD_DOCK_ACTIVE") == "1" || os.Getenv("AGY_HUD_PTY_ACTIVE") == "1") { rc.cfgBuf.OSC8Actions, rc.cfgBuf.OSC8Links = false, false }; rc.cfg = &rc.cfgBuf
}
func detectTierFast() theme.ColorTier { switch os.Getenv("AGY_HUD_COLOR_TIER") { case "truecolor", "24bit": return theme.TierTrueColor; case "256", "ansi256": return theme.TierANSI256; case "16", "ansi16": return theme.TierANSI16; case "none", "0", "off": return theme.TierNone }; return theme.DetectColorTier() }
func resolveWidth(snap *core.HudSnapshot) int { if snap.TerminalWidth > 0 { return max(12, snap.TerminalWidth) }; sw := 0; if snap.Status != nil { sw = snap.Status.TerminalWidth }; return max(12, width.ResolveWidth(sw)) }
func appEsc(dst []byte, s string, isQuery bool) []byte { lim, m := uint8(1), 0; if isQuery { lim = 0 }; for i := 0; i < len(s); i++ { if t := escTab[s[i]]; t > lim { if i > m { dst = append(dst, s[m:i]...) }; if isQuery && t == 2 { dst = append(dst, '+') } else { dst = append(dst, '%', hexDig[s[i]>>4], hexDig[s[i]&15]) }; m = i + 1 } }; return append(dst, s[m:]...) }
func escFast(s string) string { for i := 0; i < len(s); i++ { if escTab[s[i]] != 0 { return url.QueryEscape(s) } }; return s }
func acquireCtx(snap *core.HudSnapshot, effW int) *renderCtx {
	rc := ctxPool.Get().(*renderCtx); rc.snap = snap; rc.initConfig(snap); tier := detectTierFast(); if rc.cfg.Colors == (core.ColorsConfig{}) { idx := themeIdx(rc.cfg.Theme); if idx < 0 { idx = max(0, themeIdx(theme.NormalizeThemeName(rc.cfg.Theme))) }; rc.cp = &palCache[idx][tier] } else { rc.cpBuf = buildCachedPal(theme.ResolveWithTier(rc.cfg.Theme, rc.cfg.Colors, tier)); rc.cp = &rc.cpBuf }
	rc.icIdx = iconIdx(rc.cfg.IconMode); if rc.cfg.Icons == (core.IconsConfig{}) { rc.ic = &iconSets[rc.icIdx] } else { rc.icBuf = iconSets[rc.icIdx]; applyIconOverrides(&rc.icBuf, &rc.cfg.Icons); rc.ic = &rc.icBuf }
	cid := strings.TrimSpace(snap.ConversationID); if cid == "" && snap.Status != nil { cid = snap.Status.EffectiveSessionID() }; if cid == "" { cid = strings.TrimSpace(snap.SessionID) }
	now := snap.GeneratedAt; if now.IsZero() { now = time.Now() }; rc.preset, rc.stage, rc.eff, rc.escC = rc.cfg.Preset, pick(effW >= 120, 0, pick(effW >= 85, 1, pick(effW >= 55, 2, 3))), effW, escFast(cid)
	rc.cu, rc.hov, rc.oscOK, rc.now, rc.qaReady, rc.patchedLines = getConvURIs(rc.escC), strings.TrimSpace(snap.UI.HoveredID), (rc.cfg.OSC8Actions || rc.cfg.OSC8Links) && theme.SupportsOSC8(), now, false, false
	rc.buf, rc.lineBuf, rc.meta, rc.tmp, rc.spans, rc.bars, rc.placedBars, rc.segs, rc.rects, rc.lines = rc.buf[:0], rc.lineBuf[:0], rc.meta[:0], rc.tmp[:0], rc.spans[:0], rc.bars[:0], rc.placedBars[:0], rc.segs[:0], rc.rects[:0], rc.lines[:0]; return rc
}
func (rc *renderCtx) release()                             { rc.snap, rc.cfg, rc.cp, rc.ic, rc.cu, rc.qa.Groups = nil, nil, nil, nil, nil, nil; ctxPool.Put(rc) }
func (rc *renderCtx) put(ss ...string) strRef              { s := int32(len(rc.meta)); for _, x := range ss { rc.meta = append(rc.meta, x...) }; return strRef{s, int32(len(rc.meta))} }
func (rc *renderCtx) putAct(ss ...string) strRef           { s, hq := int32(len(rc.meta)), false; rc.meta = append(rc.meta, "agy-hud://"...); for _, x := range ss { if !hq && strings.IndexByte(x, '?') >= 0 { hq = true }; rc.meta = append(rc.meta, x...) }; if rc.escC != "" { rc.meta = append(append(rc.meta, pick(hq, "&s=", "?s=")...), rc.escC...) }; return strRef{s, int32(len(rc.meta))} }
func (rc *renderCtx) putActEsc(p, v string, q bool) strRef { s := int32(len(rc.meta)); rc.meta = appEsc(append(append(rc.meta, "agy-hud://"...), p...), v, q); if rc.escC != "" { rc.meta = append(append(rc.meta, pick(q, "&s=", "?s=")...), rc.escC...) }; return strRef{s, int32(len(rc.meta))} }
func (rc *renderCtx) putCopy(text string) strRef           { s := int32(len(rc.meta)); rc.meta = append(rc.meta, "agy-hud://copy?"...); if rc.escC != "" { rc.meta = append(append(append(rc.meta, "s="...), rc.escC...), '&') }; rc.meta = appEsc(append(rc.meta, "text="...), text, true); return strRef{s, int32(len(rc.meta))} }
func (rc *renderCtx) ctxCol(pct float64) int               { th := rc.cfg.Thresholds; if pct >= pick(th.ContextCritical > 0, th.ContextCritical, 90.0) { return cCrit }; if pct >= pick(th.ContextCompactSoon > 0, th.ContextCompactSoon, 80.0) { return cCompSoon }; return pick(pct >= pick(th.ContextWarning > 0, th.ContextWarning, 60.0), cWarn, cOK) }
func (rc *renderCtx) quotaCol(pct float64) int             { th := rc.cfg.Thresholds; if pct <= pick(th.QuotaLowCritical > 0, th.QuotaLowCritical, 10.0) { return cCrit }; return pick(pct <= pick(th.QuotaLowWarning > 0, th.QuotaLowWarning, 30.0), cWarn, cOK) }
func (rc *renderCtx) begin()                               { rc.seg0, rc.sp0, rc.bar0, rc.segW = len(rc.buf), len(rc.spans), len(rc.bars), 0 }
func (rc *renderCtx) sp()                                  { rc.buf = append(rc.buf, ' '); rc.segW++ }
func (rc *renderCtx) spIf()                                { if rc.segW > 0 { rc.sp() } }
func (rc *renderCtx) fg(ci int, s string)                  { rc.buf = appSeqWrap(rc.buf, rc.cp.seq[ci], s); rc.segW += visW(s) }
func (rc *renderCtx) dm(s string)                          { rc.buf = appSeqWrap(rc.buf, rc.cp.dim, s); rc.segW += visW(s) }
func (rc *renderCtx) bd(ci int, s string)                  { rc.buf = appBoldWrap(rc.buf, rc.cp.p.Tier, rc.cp.seq[ci], s); rc.segW += visW(s) }
func (rc *renderCtx) emitBar(pct float64, cells int, style core.BarStyle, fSeq, dSeq string, id, act, right, tip strRef) {
	if cells <= 0 { return }
	bs := len(rc.buf); rc.buf = appBarSeq(rc.buf, pct, cells, style, rc.cfg.IconMode, fSeq, dSeq)
	if rc.cfg.Display.BarHeight > 1 {
		ms := int32(len(rc.meta)); rc.meta = append(rc.meta, rc.buf[bs:]...)
		rc.bars = append(rc.bars, barRef{int32(rc.segW), int32(cells), ms, int32(len(rc.meta)), id, act, right, tip})
	}
	rc.segW += cells
}
func (rc *renderCtx) endSeg(el, prio, row int32)           { if rc.segW > 0 { rc.segs = append(rc.segs, segment{el, prio, row, int32(rc.segW), int32(rc.seg0), int32(len(rc.buf)), int32(rc.sp0), int32(len(rc.spans)), int32(rc.bar0), int32(len(rc.bars))}) } }
func (rc *renderCtx) addHit(id strRef, styled string, w int, act, right, tip strRef) { if styled == "" || w <= 0 { return }; if rc.hov != "" && rc.refView(id) == rc.hov && rc.cp.p.Tier != theme.TierNone { styled = term.UnderlineCellSpan(styled, 0, w) }; if rc.oscOK && act.nonEmpty() { styled = theme.WrapOSC8(rc.refView(id), rc.refView(act), styled, *rc.cfg) }; if id.nonEmpty() && (act.nonEmpty() || right.nonEmpty()) { rc.spans = append(rc.spans, spanRef{int32(rc.segW), int32(w), id, act, right, tip}) }; rc.buf = append(rc.buf, styled...); rc.segW += w }
func (rc *renderCtx) pill(id strRef, plain string, ci int, act, right, tip strRef) { w := visW(plain); if w <= 0 { return }; if !rc.cp.p.UsePillTint && !rc.oscOK && (rc.hov == "" || rc.refView(id) != rc.hov) { if id.nonEmpty() && (act.nonEmpty() || right.nonEmpty()) { rc.spans = append(rc.spans, spanRef{int32(rc.segW), int32(w), id, act, right, tip}) }; rc.buf = appSeqWrap(rc.buf, rc.cp.seq[ci], plain); rc.segW += w; return }; rc.addHit(id, rc.cp.p.Pill(rc.cp.specOf(ci), plain, false), w, act, right, tip) }
func (rc *renderCtx) btn(id strRef, lbl string, ci int, act, right, tip strRef) { w := 2 + visW(lbl); if !rc.cp.p.UsePillTint && !rc.oscOK && (rc.hov == "" || rc.refView(id) != rc.hov) { if id.nonEmpty() && (act.nonEmpty() || right.nonEmpty()) { rc.spans = append(rc.spans, spanRef{int32(rc.segW), int32(w), id, act, right, tip}) }; rc.buf = appSeqWrap(appSeqWrap(appSeqWrap(rc.buf, rc.cp.dim, "["), rc.cp.seq[ci], lbl), rc.cp.dim, "]"); rc.segW += w; return }; var s string; if rc.cp.p.UsePillTint { s = rc.cp.p.Pill(rc.cp.specOf(ci), "["+lbl+"]", false) } else { s = string(appSeqWrap(appSeqWrap(appSeqWrap(rc.tmp[:0], rc.cp.dim, "["), rc.cp.seq[ci], lbl), rc.cp.dim, "]")) }; rc.addHit(id, s, w, act, right, tip) }
func (rc *renderCtx) finishHit(b0, w0 int, id strRef, ci int, act, right, tip strRef) { w := rc.segW - w0; if w <= 0 { return }; if !rc.cp.p.UsePillTint && !rc.oscOK && (rc.hov == "" || rc.refView(id) != rc.hov) { if id.nonEmpty() && (act.nonEmpty() || right.nonEmpty()) { rc.spans = append(rc.spans, spanRef{int32(w0), int32(w), id, act, right, tip}) }; return }; s := string(rc.buf[b0:]); rc.buf, rc.segW = rc.buf[:b0], w0; if rc.cp.p.UsePillTint { s = rc.cp.p.Pill(rc.cp.specOf(ci), s, false) }; rc.addHit(id, s, w, act, right, tip) }
func (rc *renderCtx) addSpanClamped(sp spanRef, baseX, lineY, limW, maxW int) { rx, sw := int(sp.relX), int(sp.w); x := baseX + rx; if sw <= 0 || rx >= limW || x >= maxW { return }; if w := min(sw, min(limW-rx, maxW-x)); w > 0 { rc.rects = append(rc.rects, rectRef{int32(x), int32(lineY), int32(w), sp.id, sp.act, sp.right, sp.tip}) } }
func (rc *renderCtx) addClamped(spans []spanRef, baseX, lineY, limW, maxW int) { for _, sp := range spans { rc.addSpanClamped(sp, baseX, lineY, limW, maxW) } }
func (rc *renderCtx) materialize() core.RenderOutput {
	tLen := len(rc.lineBuf); var ps0, pd0, ps1, pd1 strRef
	pack := func(r *strRef) { if r.s < 0 || r.e <= r.s { return }; if *r == ps0 { *r = pd0; return }; if *r == ps1 { *r = pd1; return }; s := int32(len(rc.lineBuf)); rc.lineBuf = append(rc.lineBuf, rc.meta[r.s:r.e]...); d := strRef{s, int32(len(rc.lineBuf))}; ps1, pd1, ps0, pd0, *r = ps0, pd0, *r, d, d }
	for i := range rc.rects { rr := &rc.rects[i]; pack(&rr.id); pack(&rr.act); pack(&rr.right); pack(&rr.tip) }
	blob := string(rc.lineBuf); lines := make([]string, len(rc.lines)); for i, lr := range rc.lines { lines[i] = blob[lr.s:lr.e] }; var rects []core.Rect
	if len(rc.rects) > 0 { rects = make([]core.Rect, len(rc.rects)); sl := func(r strRef) string { if r.s >= 0 && r.e > r.s { return blob[r.s:r.e] }; if r.e == -1 { return rc.cu.u[-r.s-1] }; if r.e == -2 { return litTab[-r.s-1] }; return "" }; for i, rr := range rc.rects { rects[i] = core.Rect{X: int(rr.x), Y: int(rr.y), W: int(rr.w), H: 1, ID: sl(rr.id), ActionURI: sl(rr.act), RightURI: sl(rr.right), Tooltip: sl(rr.tip)} } }
	outText := blob[:tLen]; if rc.patchedLines { outText = strings.Join(lines, "\n") }
	return core.RenderOutput{Lines: lines, Text: outText, Rects: rects, Width: rc.eff}
}
func linesHasToastVar(lines []string) bool {
	for _, ln := range lines {
		if strings.Contains(strings.ToLower(ln), "{toast}") { return true }
	}
	return false
}
func (rc *renderCtx) formatToastStyled(msg string, maxMsgW int) (string, int) {
	ic := rc.ic.ToolDone
	disp := truncTo(rc.sb3[:0], msg, maxMsgW)
	b := rc.sb1[:0]
	if ic != "" { b = append(append(b, ic...), ' ') }
	b = append(b, disp...)
	lbl := b2s(b)
	tw := visW(lbl)
	if tw <= 0 { return "", 0 }
	var styled string
	if rc.cp.p.UsePillTint {
		styled = rc.cp.p.Pill(rc.cp.specOf(cOK), lbl, false)
	} else {
		styled = string(appSeqWrap(rc.tmp[:0], rc.cp.seq[cOK], lbl))
	}
	if rc.hov == "pill.toast" && rc.cp.p.Tier != theme.TierNone { styled = term.UnderlineCellSpan(styled, 0, tw) }
	if rc.oscOK { styled = theme.WrapOSC8("pill.toast", rc.refView(uRef(uToastClear)), styled, *rc.cfg) }
	return styled, tw
}
func (rc *renderCtx) renderToast(sepB []byte, sepW int) {
	if !rc.cfg.Display.ShowToast || len(rc.lines) == 0 { return }
	style := rc.cfg.Display.ToastStyle
	if style == "" { style = "bubble" }
	if style == "off" { return }
	msg := strings.TrimSpace(rc.snap.UI.ToastMessage)
	if msg == "" || (rc.snap.UI.ToastExpiresAt != nil && !rc.snap.UI.ToastExpiresAt.After(rc.now)) { return }
	if style == "bubble" && os.Getenv("AGY_HUD_PTY_ACTIVE") == "1" { return }
	if style == "inline" { rc.appendTrailingToast(msg, sepB, sepW); return }
	rc.appendStandaloneToastLine(msg)
}
func (rc *renderCtx) appendStandaloneToastLine(msg string) {
	icW := 0; if rc.ic.ToolDone != "" { icW = visW(rc.ic.ToolDone) + 1 }
	maxMsgW := min(48, rc.eff-icW)
	if maxMsgW < 4 { return }
	styled, tw := rc.formatToastStyled(msg, maxMsgW)
	if tw <= 0 || tw > rc.eff { return }
	if len(rc.lines) > 0 { rc.lineBuf = append(rc.lineBuf, '\n') }
	s := int32(len(rc.lineBuf))
	rc.lineBuf = append(rc.lineBuf, styled...)
	lineIdx := len(rc.lines)
	rc.lines = append(rc.lines, lineRef{s, int32(len(rc.lineBuf)), int32(tw), false})
	rc.rects = append(rc.rects, rectRef{0, int32(lineIdx), int32(tw), lRef(lPillToast), uRef(uToastClear), strRef{}, lRef(lTipToast)})
}
func (rc *renderCtx) appendTrailingToast(msg string, sepB []byte, sepW int) {
	icW := 0; if rc.ic.ToolDone != "" { icW = visW(rc.ic.ToolDone) + 1 }
	for idx := len(rc.lines) - 1; idx >= 0; idx-- {
		lr := rc.lines[idx]
		if lr.barCont { continue }
		lw := int(lr.w)
		needSep := lw > 0
		rem := rc.eff - lw
		if needSep { rem -= sepW }
		maxMsgW := min(26, rem-icW)
		if maxMsgW < 6 { continue }
		styled, tw := rc.formatToastStyled(msg, maxMsgW)
		toastX := lw
		if needSep { toastX += sepW }
		if tw <= 0 || toastX+tw > rc.eff { continue }
		if idx == len(rc.lines)-1 {
			if needSep { rc.lineBuf = append(rc.lineBuf, sepB...) }
			rc.lineBuf = append(rc.lineBuf, styled...)
			rc.lines[idx].e = int32(len(rc.lineBuf))
			rc.lines[idx].w = int32(toastX + tw)
		} else {
			ns := int32(len(rc.lineBuf))
			rc.lineBuf = append(rc.lineBuf, rc.lineBuf[lr.s:lr.e]...)
			if needSep { rc.lineBuf = append(rc.lineBuf, sepB...) }
			rc.lineBuf = append(rc.lineBuf, styled...)
			rc.lines[idx] = lineRef{ns, int32(len(rc.lineBuf)), int32(toastX + tw), false}
			rc.patchedLines = true
		}
		rc.rects = append(rc.rects, rectRef{int32(toastX), int32(idx), int32(tw), lRef(lPillToast), uRef(uToastClear), strRef{}, lRef(lTipToast)})
		return
	}
}
func (rc *renderCtx) rowFor(el int32) int32 { if rc.cfg.LineLayout == core.LineLayoutCompact || rc.preset == core.PresetZen || rc.preset == core.PresetCompact { return pick(el == elMedia, int32(1), 0) }; if rc.preset == core.PresetFull { switch el { case elModel, elProject, elGit, elEnv, elControls: return 0; case elContext, elSpeed, elQuota: return 1 }; return 2 }; switch el { case elModel, elProject, elGit, elContext: return 0; case elMedia: return 2 }; return 1 }

func Render(snap *core.HudSnapshot) core.RenderOutput {
	if snap == nil { snap = &core.HudSnapshot{Config: core.DefaultConfig()} }; effW := resolveWidth(snap); rc := acquireCtx(snap, effW); defer rc.release()
	rawSep := rc.cfg.Separator; if rc.cfg.IconMode == core.IconModeASCII && strings.Contains(rawSep, "│") { rawSep = strings.ReplaceAll(rawSep, "│", "|") }; if rc.stage == 3 { rawSep = pick(rc.cfg.IconMode == core.IconModeASCII, " | ", " · ") } else if rc.stage == 2 && visW(rawSep) > 3 { rawSep = pick(rc.cfg.IconMode == core.IconModeASCII, " | ", " │ ") }
	var sepArr [64]byte; sepB, sepW := appSeqWrap(sepArr[:0], rc.cp.dim, rawSep), visW(rawSep)
	if len(rc.cfg.Lines) > 0 {
		rc.renderCustomLines(sepB, sepW)
		if len(rc.lines) == 0 { fb := width.Truncate(rc.cp.p.FG(rc.cp.p.Model, strings.TrimSpace(rc.ic.Model+" Antigravity HUD")), effW, "…"); return core.RenderOutput{Lines: []string{fb}, Text: fb, Width: effW} }
		if !linesHasToastVar(rc.cfg.Lines) { rc.renderToast(sepB, sepW) }
		return rc.materialize()
	}
	rc.buildAll()
	if len(rc.segs) == 0 { fb := width.Truncate(rc.cp.p.FG(rc.cp.p.Model, strings.TrimSpace(rc.ic.Model+" Antigravity HUD")), effW, "…"); return core.RenderOutput{Lines: []string{fb}, Text: fb, Width: effW} }
	var rLen [3]int; for i := range rc.segs { r := max(0, min(2, int(rc.segs[i].row))); if rLen[r] < 16 { rc.rows[r][rLen[r]] = rc.segs[i]; rLen[r]++ } }
	for rIdx := range 3 { if rLen[rIdx] == 0 { continue }; lock := rc.cfg.LineWrap != core.LineWrapFold && (((rc.cfg.LineLayout == core.LineLayoutCompact || rc.preset == core.PresetZen || rc.preset == core.PresetCompact) && rIdx == 0 && effW >= 55) || (rc.preset == core.PresetStandard && rc.cfg.LineLayout == core.LineLayoutExpanded && rIdx <= 1 && effW >= 70)); rc.layoutRow(rc.rows[rIdx][:rLen[rIdx]], sepB, sepW, lock) }
	rc.renderToast(sepB, sepW)
	return rc.materialize()
}
func rowW(segs []segment, sepW int) int { if len(segs) == 0 { return 0 }; w := (len(segs) - 1) * sepW; for i := range segs { w += int(segs[i].w) }; return w }
func shedRow(segs []segment, effW, sepW int, minP int32) []segment { if len(segs) <= 1 || rowW(segs, sepW) <= effW { return segs }; for prio := int32(4); prio >= minP; prio-- { for len(segs) > 1 && rowW(segs, sepW) > effW { drop := -1; for pass := range 3 { for i := len(segs) - 1; i >= 0; i-- { if el := segs[i].el; segs[i].prio == prio && (pass == 2 || (el != elControls && (pass == 1 || el != elQuota))) { drop = i; break } }; if drop >= 0 { break } }; if drop < 0 { break }; segs = append(segs[:drop], segs[drop+1:]...) } }; return segs }
func (rc *renderCtx) layoutRow(segs []segment, sepB []byte, sepW int, lock bool) {
	if lock || rc.cfg.LineWrap == core.LineWrapShed { segs = shedRow(segs, rc.eff, sepW, 1) } else if rc.cfg.LineWrap == core.LineWrapHybrid && rc.stage >= 2 { segs = shedRow(segs, rc.eff, sepW, pick(rc.stage == 3, int32(2), pick(rc.eff < 70, int32(3), 4))) }
	allowFold, maxL, base, curX, l0 := !lock && (rc.cfg.LineWrap == core.LineWrapFold || rc.cfg.LineWrap == core.LineWrapHybrid), pick(lock, 1, pick(rc.cfg.LineWrap == core.LineWrapHybrid && rc.stage == 3, 3, 6)), len(rc.lines), 0, len(rc.lineBuf)
	addBars := func(bs []barRef, bx, limW int) {
		if rc.cfg.Display.BarHeight <= 1 || len(bs) == 0 { return }
		for _, b := range bs {
			if int(b.relX) < limW && int(b.relX)+int(b.w) <= limW && bx+int(b.relX)+int(b.w) <= rc.eff {
				rc.placedBars = append(rc.placedBars, placedBar{int32(bx) + b.relX, b.w, b.metaS, b.metaE, b.id, b.act, b.right, b.tip})
			}
		}
	}
	startL := func() { if len(rc.lines) > 0 { rc.lineBuf = append(rc.lineBuf, '\n') }; l0 = len(rc.lineBuf); rc.placedBars = rc.placedBars[:0] }
	flush := func() {
		lw := curX
		if curX > rc.eff { tr := width.Truncate(b2s(rc.lineBuf[l0:]), rc.eff, "…"); rc.lineBuf = append(rc.lineBuf[:l0], tr...); lw = width.VisibleWidth(tr) }
		rc.lines = append(rc.lines, lineRef{int32(l0), int32(len(rc.lineBuf)), int32(lw), false}); curX = 0
		if rc.cfg.Display.BarHeight > 1 && len(rc.placedBars) > 0 {
			for h := 1; h < rc.cfg.Display.BarHeight; h++ {
				rc.lineBuf = append(rc.lineBuf, '\n'); cl0, cy, cx := len(rc.lineBuf), len(rc.lines), 0
				for _, pb := range rc.placedBars {
					ax, pw := int(pb.absX), int(pb.w)
					if ax < cx || ax+pw > rc.eff { continue }
					if ax > cx { rc.lineBuf = appRep(rc.lineBuf, repSpc, 1, ax-cx) }
					rc.lineBuf = append(rc.lineBuf, rc.meta[pb.metaS:pb.metaE]...)
					if pb.id.nonEmpty() && (pb.act.nonEmpty() || pb.right.nonEmpty()) { rc.rects = append(rc.rects, rectRef{pb.absX, int32(cy), pb.w, pb.id, pb.act, pb.right, pb.tip}) }
					cx = ax + pw
				}
				rc.lines = append(rc.lines, lineRef{int32(cl0), int32(len(rc.lineBuf)), int32(cx), true})
			}
			rc.placedBars = rc.placedBars[:0]
		}
	}
	writeTr := func(seg segment, avail int) { tr := width.Truncate(b2s(rc.buf[seg.start:seg.end]), avail, "…"); vw := width.VisibleWidth(tr); lim := vw - pick(vw < int(seg.w) && vw > 0, 1, 0); rc.addClamped(rc.spans[seg.s0:seg.s1], curX, len(rc.lines), lim, rc.eff); addBars(rc.bars[seg.b0:seg.b1], curX, lim); rc.lineBuf = append(rc.lineBuf, tr...); curX += vw }; startL()
	for _, seg := range segs { sw := int(seg.w); if curX > 0 && curX+sw+sepW > rc.eff { if allowFold && len(rc.lines)-base+1 < maxL { flush(); startL() } else { if rem := rc.eff - curX - sepW; rem >= 8 { rc.lineBuf = append(rc.lineBuf, sepB...); curX += sepW; writeTr(seg, rem) }; break } }; if curX > 0 { rc.lineBuf = append(rc.lineBuf, sepB...); curX += sepW }; if sw <= rc.eff-curX { rc.addClamped(rc.spans[seg.s0:seg.s1], curX, len(rc.lines), sw, rc.eff); addBars(rc.bars[seg.b0:seg.b1], curX, sw); rc.lineBuf = append(rc.lineBuf, rc.buf[seg.start:seg.end]...); curX += sw } else { writeTr(seg, rc.eff-curX) } }
	if curX > 0 || len(rc.lines) == base { flush() }
}
func (rc *renderCtx) buildAll() {
	var seen uint16; run := func(el string) { var bit uint16; switch el { case core.ElementModel: bit = 1; case core.ElementProject: bit = 2; case core.ElementGit: bit = 4; case core.ElementContext: bit = 8; case core.ElementQuota, "usage": bit = 16; case core.ElementSpeed: bit = 32; case core.ElementEnvironment: bit = 64; case core.ElementTools: bit = 128; case core.ElementAgents: bit = 256; case core.ElementTodos: bit = 512; case core.ElementMedia: bit = 1024; case core.ElementStash: bit = 2048; case core.ElementPorts: bit = 4096; case core.ElementControls: bit = 8192; default: rc.emitVarAsElement(el); return }; if seen&bit != 0 { return }; seen |= bit; switch bit { case 1: rc.wModel(); case 2: rc.wProject(); case 4: rc.wGit(); case 8: rc.wContext(); case 16: rc.wQuota(); case 32: rc.wSpeed(); case 64: rc.wEnv(); case 128: rc.wTools(); case 256: rc.wAgents(); case 512: rc.wTodos(); case 1024: rc.wMedia(); case 2048: rc.wStash(); case 4096: rc.wPorts(); case 8192: rc.wControls() } }
	for _, el := range rc.cfg.ElementOrder { run(el) }; run(core.ElementMedia); run(core.ElementControls)
}

func (rc *renderCtx) fmtModel(name, mode string) string { c := name; if idx := strings.Index(c, " ("); idx > 0 && strings.HasSuffix(c, ")") { switch b2s(lowerTo(rc.sb2[:0], c[idx+2:len(c)-1])) { case "low", "medium", "med", "high", "xhigh", "max", "thinking": c = strings.TrimSpace(c[:idx]) } }; if mode == "full" { return c }; if mode != "short" { return truncTo(rc.sb3[:0], strings.TrimPrefix(c, "Google "), 18) }; low := b2s(lowerTo(rc.sb2[:0], c)); for _, k := range [7][2]string{{"carbon", "Carbon"}, {"pro", "Pro"}, {"flash", "Flash"}, {"ultra", "Ultra"}, {"opus", "Opus"}, {"sonnet", "Sonnet"}, {"haiku", "Haiku"}} { if strings.Contains(low, k[0]) { return k[1] } }; if f := strings.Fields(c); len(f) > 0 { return truncTo(rc.sb3[:0], f[len(f)-1], 10) }; return truncTo(rc.sb3[:0], c, 10) }
func (rc *renderCtx) wModel() {
	if !rc.cfg.Display.ShowModel { return }; raw, id, eff := "Antigravity", "antigravity", ""; if rc.snap.Status != nil && rc.snap.Status.Model != nil { m := rc.snap.Status.Model; if n := strings.TrimSpace(m.DisplayName); n != "" { raw = n } else if i := strings.TrimSpace(m.ID); i != "" { raw = i }; if i := strings.TrimSpace(m.ID); i != "" { id = i }; eff = strings.TrimSpace(m.Effort) }
	mode := pick(rc.stage >= 2, "short", pick(rc.stage == 1 && rc.cfg.Display.ModelFormat == "full", "compact", rc.cfg.Display.ModelFormat)); mIc := pick(rc.snap.Status != nil && rc.snap.Status.IsActiveTurn(), rc.ic.ToolRunning, rc.ic.Model); b := rc.sb1[:0]; if mIc != "" { b = append(append(b, mIc...), ' ') }; b = append(b, rc.fmtModel(raw, mode)...)
	if rc.cfg.Display.ShowEffort && eff != "" { var e string; sh := mode == "short"; switch b2s(lowerTo(rc.sb2[:0], eff)) { case "low": e = pick(sh, "L", "Low"); case "medium", "med": e = pick(sh, "M", "Med"); case "high": e = pick(sh, "H", "High"); case "xhigh": e = pick(sh, "XH", "XHigh"); case "max": e = "Max"; default: if sh { e = width.FirstGrapheme(eff) } else { e = eff } }; if mode == "full" { b = append(append(append(b, " ["...), e...), ']') } else { b = append(append(b, "·"...), e...) } }
	if rc.cfg.Display.ShowProvider && mode == "full" && rc.snap.Status != nil && rc.snap.Status.Product != "" { if p := strings.TrimSpace(rc.snap.Status.Product); !strings.EqualFold(p, "antigravity") { b = append(append(append(b, " ("...), p...), ')') } }
	rc.begin(); rc.pill(lRef(lPillModel), b2s(b), cModel, uRef(uDrTheme), rc.putCopy(id), rc.put("Model: ", raw, " (", id, ")"))
	if rc.snap.Status != nil && rc.snap.Status.ToolConfirmationPending { rc.sp(); rc.pill(lRef(lPillConfirm), rc.ic.Warning+" Confirm", cCrit, uRef(uDrTools), strRef{}, lRef(lTipConfirm)) } else if rc.stage <= 1 && rc.preset != core.PresetZen && rc.snap.Status != nil {
		if rc.cfg.Display.ShowCycleMode && rc.snap.Status.CycleMode != "" { var cm string; switch b2s(lowerTo(rc.sb2[:0], strings.TrimSpace(rc.snap.Status.CycleMode))) { case core.CycleModePlan: cm = "Plan"; case core.CycleModeAuto: cm = "Auto"; case core.CycleModeAcceptEdits: cm = "Accept" }; if cm != "" { rc.sp(); rc.fg(cEffort, b2s(append(append(append(rc.sb1[:0], '['), cm...), ']'))) } }
		if rc.cfg.Display.ShowVimMode && rc.snap.Status.Vim != nil && rc.snap.Status.Vim.Mode != "" { vm := strings.TrimSpace(rc.snap.Status.Vim.Mode); s := append(rc.sb1[:0], '['); for i := range pick(len(vm) > 3 && rc.stage >= 1, 1, len(vm)) { c := vm[i]; if c >= 'a' && c <= 'z' { c -= 32 }; s = append(s, c) }; rc.sp(); rc.dm(b2s(append(s, ']'))) }
	}; rc.endSeg(elModel, 0, rc.rowFor(elModel))
}
func fastRelPath(dst []byte, cwd, proj string, lv int) ([]byte, bool) {
	if proj == "" || proj == "/" || len(cwd) <= len(proj) || cwd[len(proj)] != '/' || cwd[:len(proj)] != proj || cwd[len(cwd)-1] == '/' { return nil, false }; seps, pLen := 0, len(proj)
	for i := 0; i < len(cwd); i++ { c := cwd[i]; if c >= 0x80 || c == '\\' { return nil, false }; if c == '/' { if i+1 < len(cwd) && (cwd[i+1] == '/' || cwd[i+1] == '.') { return nil, false }; if i > pLen { seps++ } } }
	dst = append(dst, proj[strings.LastIndexByte(proj, '/')+1:]...); rel := cwd[pLen+1:]; if lv <= 0 || seps < max(1, lv-1) { return append(append(dst, '/'), rel...), true }
	for cut, idx := seps+1-max(1, lv-1), 0; len(rel) > 0; idx++ { seg, rest, ok := strings.Cut(rel, "/"); dst = append(dst, '/'); if idx < cut { if len(seg) > 1 && seg[0] == '.' { dst = append(dst, '.', seg[1]) } else { dst = append(dst, seg[0]) } } else { dst = append(dst, seg...) }; if !ok { break }; rel = rest }; return dst, true
}
func (rc *renderCtx) wProject() {
	if !rc.cfg.Display.ShowProject { return }; var cwd, proj string; if rc.snap.Status != nil { cwd, proj = rc.snap.Status.EffectiveCurrentDir(), rc.snap.Status.EffectiveProjectDir() }; if cwd == "" && proj == "" { cwd, proj = rc.snap.Git.RepoRoot, rc.snap.Git.RepoRoot }; if cwd == "" && proj == "" { return }
	lv := rc.cfg.PathLevels; if rc.stage >= 1 && (lv == 0 || lv > 1) { lv = 1 }; useProj := pick(rc.cfg.Display.ShowLaunchDir, proj, ""); var f string; if b, ok := fastRelPath(rc.sb2[:0], cwd, useProj, lv); ok { f = b2s(b) } else { f = width.FormatPath(cwd, useProj, lv) }; if f == "" { return }
	f = truncTo(rc.sb3[:0], f, pick(rc.stage == 0, 32, pick(rc.stage == 1, 20, 14))); b := rc.sb1[:0]; if rc.ic.Project != "" { b = append(b, rc.ic.Project...); if rc.cfg.IconMode != core.IconModeASCII { b = append(b, ' ') } }; tgt := pick(cwd != "", cwd, proj)
	rc.begin(); rc.pill(lRef(lPillProject), b2s(append(b, f...)), cProject, rc.putActEsc("open-dir?path=", tgt, true), rc.putCopy(tgt), rc.put("Open folder: ", tgt)); if rc.cfg.Display.ShowSessionName && rc.stage == 0 && rc.snap.Status != nil { if t := strings.TrimSpace(rc.snap.Status.ConversationTitle); t != "" { rc.sp(); rc.dm(b2s(append(append(append(rc.sb2[:0], '"'), truncTo(rc.sb3[:0], t, 22)...), '"'))) } }; rc.endSeg(elProject, 2, rc.rowFor(elProject))
}
func (rc *renderCtx) wGit() {
	if !rc.cfg.Git.Enabled { return }; g := rc.snap.Git; br, dirty := strings.TrimSpace(g.Branch), g.Dirty; if br == "" && rc.snap.Status != nil && rc.snap.Status.VCS != nil { br, dirty = strings.TrimSpace(rc.snap.Status.VCS.Branch), dirty || rc.snap.Status.VCS.Dirty }
	hasChk := len(rc.snap.Checkpoints) > 0 && rc.cfg.Display.ShowCheckpoints && rc.cfg.Git.ShowCheckpoints && rc.preset != core.PresetZen; if br == "" && !g.Available && !hasChk { return }; rc.begin()
	if br != "" {
		disp := truncTo(rc.sb3[:0], br, pick(rc.stage == 0, 22, pick(rc.stage == 1, 16, 10))); t0 := int32(len(rc.meta)); rc.meta = append(strconv.AppendInt(append(strconv.AppendInt(append(strconv.AppendInt(append(append(append(rc.meta, "Branch "...), br...), " (+"...), int64(g.AddedLines), 10), "/-"...), int64(g.DeletedLines), 10), ", "...), int64(g.ChangedFiles), 10), " changed files)"...); tip := strRef{t0, int32(len(rc.meta))}; b0, w0 := len(rc.buf), rc.segW
		if rc.cfg.Git.UseIcon && rc.ic.Git != "" { rc.fg(cGitBr, rc.ic.Git); if rc.cfg.IconMode != core.IconModeASCII { rc.sp() } }; if g.IsWorktree && rc.cfg.Git.ShowWorktree && rc.stage <= 1 { rc.fg(cAccent, rc.ic.Worktree+" ") }; rc.fg(cGitBr, disp); if dirty && rc.cfg.Git.ShowDirty { rc.fg(cGitDirty, "*") }
		if rc.cfg.Git.ShowAheadBehind && rc.stage <= 1 { if g.Ahead > 0 { rc.sp(); s := strconv.AppendInt(append(rc.sb1[:0], rc.ic.Ahead...), int64(g.Ahead), 10); rc.buf = appSeqWrap(rc.buf, rc.cp.seq[cOK], b2s(s)); rc.segW += visW(rc.ic.Ahead) + len(s) - len(rc.ic.Ahead) }; if g.Behind > 0 { rc.sp(); s := strconv.AppendInt(append(rc.sb1[:0], rc.ic.Behind...), int64(g.Behind), 10); rc.buf = appSeqWrap(rc.buf, rc.cp.seq[cWarn], b2s(s)); rc.segW += visW(rc.ic.Behind) + len(s) - len(rc.ic.Behind) } }
		if rc.cfg.Git.ShowFileStats && rc.stage <= 1 && (g.AddedLines > 0 || g.DeletedLines > 0) { a, d := strconv.AppendInt(append(rc.sb1[:0], '+'), int64(g.AddedLines), 10), strconv.AppendInt(append(rc.sb2[:0], '-'), int64(g.DeletedLines), 10); rc.sp(); rc.buf = appSeqWrap(appSeqWrap(appSeqWrap(rc.buf, rc.cp.seq[cGitAdd], b2s(a)), rc.cp.dim, "/"), rc.cp.seq[cGitDel], b2s(d)); rc.segW += 1 + len(a) + len(d) }
		if rc.preset == core.PresetFull && rc.stage == 0 && g.ChangedFiles > 0 { rc.dm(b2s(append(append(append(strconv.AppendInt(append(rc.sb1[:0], " ("...), int64(g.ChangedFiles), 10), "f "...), rc.ic.CaretDown...), ')'))) }
		if rc.cfg.Git.ShowStash && rc.stage == 0 && g.StashCount > 0 { s := append(strconv.AppendInt(append(rc.sb1[:0], " {stash:"...), int64(g.StashCount), 10), '}'); rc.buf = appSeqWrap(rc.buf, rc.cp.dim, b2s(s)); rc.segW += len(s) }
		rc.finishHit(b0, w0, lRef(lPillGit), cGitBr, uRef(uDrGit), rc.putCopy(br), tip)
	}
	if hasChk { lt := rc.snap.Checkpoints[len(rc.snap.Checkpoints)-1]; rc.spIf(); ts := b2s(strconv.AppendInt(rc.sb1[:0], int64(lt.Turn), 10)); rc.btn(lRef(lChkUndo), pick(rc.cfg.IconMode == core.IconModeASCII, "Undo", pick(rc.stage >= 2, rc.ic.Checkpoint, rc.ic.Checkpoint+" Undo")), cAccent, rc.putAct("checkpoint/undo/", ts), uRef(uDrChk), rc.put("Undo to Checkpoint #", ts, " (", lt.CommitSHA, ")")) }; rc.endSeg(elGit, 1, rc.rowFor(elGit))
}
func (rc *renderCtx) wContext() {
	usedPct, usedTok, maxTok := 0.0, 0, 200_000; var cur *core.StatusLineCurrentUsage
	if rc.snap.Status != nil && rc.snap.Status.ContextWindow != nil { cw := rc.snap.Status.ContextWindow; if cw.ContextWindowSize > 0 { maxTok = cw.ContextWindowSize }; cur = cw.CurrentUsage; if cur != nil && cur.InputTokens+cur.CacheReadInputTokens+cur.CacheCreationInputTokens+cur.OutputTokens > 0 { usedTok = cur.InputTokens + cur.CacheReadInputTokens + cur.CacheCreationInputTokens + cur.OutputTokens } else { usedTok = cw.TotalInputTokens + cw.TotalOutputTokens }; if cw.UsedPercentage != nil { usedPct = *cw.UsedPercentage; if usedTok == 0 && maxTok > 0 && usedPct > 0 { usedTok = int((usedPct / 100) * float64(maxTok)) } } else if maxTok > 0 && usedTok > 0 { usedPct = float64(usedTok) / float64(maxTok) * 100 } }
	usedPct = max(0.0, min(100.0, usedPct)); ci, cells := rc.ctxCol(usedPct), 0; if rc.cfg.Display.ShowContextBar && rc.stage < 3 { bw := pick(rc.cfg.Display.BarWidth > 0, rc.cfg.Display.BarWidth, 8); cells = min(bw, pick(rc.stage == 1, 16, pick(rc.stage == 2, 8, 40))) }
	t0 := int32(len(rc.meta)); rc.meta = append(strconv.AppendInt(append(strconv.AppendInt(append(strconv.AppendFloat(append(rc.meta, "Context "...), usedPct, 'f', 1, 64), "% ("...), int64(usedTok), 10), " / "...), int64(maxTok), 10), " tokens)"...); tip := strRef{t0, int32(len(rc.meta))}; copyR := rc.putCopy(b2s(rc.meta[t0:tip.e]))
	rc.begin(); b0, w0, sq, dm := len(rc.buf), rc.segW, rc.cp.seq[ci], rc.cp.dim; if rc.ic.Context != "" { rc.fg(ci, rc.ic.Context) }; if cells > 0 { rc.spIf(); rc.emitBar(usedPct, cells, rc.cfg.Display.BarStyle, sq, dm, lRef(lPillCtx), uRef(uDrCtx), copyR, tip) }; rc.spIf()
	switch pick(rc.stage >= 1 && rc.cfg.Display.ContextValue == "both", "percent", rc.cfg.Display.ContextValue) {
	case "tokens": s := appTok(append(appTok(rc.sb1[:0], usedTok), '/'), maxTok); rc.buf = appSeqWrap(rc.buf, sq, b2s(s)); rc.segW += len(s)
	case "remaining": s := append(strconv.AppendFloat(rc.sb1[:0], max(0.0, 100-usedPct), 'f', 0, 64), "% left"...); rc.buf = appSeqWrap(rc.buf, sq, b2s(s)); rc.segW += len(s)
	case "both": p := append(strconv.AppendFloat(rc.sb1[:0], usedPct, 'f', 0, 64), '%'); rc.buf = appSeqWrap(rc.buf, sq, b2s(p)); rc.segW += len(p); d := append(appTok(append(appTok(append(rc.sb1[:0], " ("...), usedTok), '/'), maxTok), ')'); rc.buf = appSeqWrap(rc.buf, dm, b2s(d)); rc.segW += len(d)
	default: p := append(strconv.AppendFloat(rc.sb1[:0], usedPct, 'f', 0, 64), '%'); rc.buf = appSeqWrap(rc.buf, sq, b2s(p)); rc.segW += len(p)
	}
	if rc.cfg.Display.ShowTokenBreakdown && rc.stage == 0 && cur != nil { hit := 0; if den := cur.InputTokens + cur.CacheReadInputTokens + cur.CacheCreationInputTokens; den > 0 { hit = (cur.CacheReadInputTokens * 100) / den }; bd := appTok(append(strconv.AppendInt(append(appTok(append(appTok(append(rc.sb1[:0], "In:"...), cur.InputTokens), "·Cache:"...), cur.CacheReadInputTokens), '('), int64(hit), 10), "%)·Out:"...), cur.OutputTokens); rc.sp(); rc.buf = appSeqWrap(rc.buf, dm, b2s(bd)); rc.segW += len(bd) - 2 }
	crit, comp := pick(rc.cfg.Thresholds.ContextCritical > 0, rc.cfg.Thresholds.ContextCritical, 90.0), pick(rc.cfg.Thresholds.ContextCompactSoon > 0, rc.cfg.Thresholds.ContextCompactSoon, 80.0)
	switch { case usedPct >= crit: rc.sp(); rc.bd(cCrit, pick(rc.stage >= 2, rc.ic.Warning+"/compact", "["+rc.ic.Warning+" /compact]")); case usedPct >= comp: rc.sp(); rc.fg(cCompSoon, pick(rc.stage >= 2, rc.ic.CompactBolt+"soon", "["+rc.ic.CompactBolt+" compact soon]")); case rc.cfg.Display.ShowCompactionForecast && rc.snap.Transcript.EstTurnsToCompact > 0 && rc.stage <= 1: s := append(strconv.AppendInt(append(rc.sb1[:0], '~'), int64(rc.snap.Transcript.EstTurnsToCompact), 10), pick(rc.preset == core.PresetFull && rc.stage == 0, " turns", "t")...); rc.sp(); rc.buf = appSeqWrap(rc.buf, dm, b2s(s)); rc.segW += len(s) }
	rc.finishHit(b0, w0, lRef(lPillCtx), ci, uRef(uDrCtx), copyR, tip); rc.endSeg(elContext, 0, rc.rowFor(elContext))
}
func (rc *renderCtx) ensureQuota() bool {
	if !rc.qaReady { rc.qaReady = true; if rc.snap.Status != nil && len(rc.snap.Status.Quota) > 0 { analyzeQuotaInto(&rc.qa, &rc.qwBuf, &rc.qgBuf, &rc.qcBuf, &rc.lkBuf, rc.snap.Status, rc.now) } else { rc.qa = QuotaAnalysis{ActiveGroupKey: "gemini"} } }
	return rc.qa.HasData()
}
func (rc *renderCtx) quotaBarSpec() (int, core.BarStyle) {
	qbw := pick(rc.cfg.Display.QuotaBarWidth > 0, rc.cfg.Display.QuotaBarWidth, 5)
	cells := min(qbw, pick(rc.stage == 1, 12, pick(rc.stage == 2, 6, 40)))
	st := rc.cfg.Display.QuotaBarStyle; if st == "" { st = rc.cfg.Display.BarStyle }
	return cells, st
}
func (rc *renderCtx) writeQuotaWindow(lbl string, win *QuotaWindow, prec, timer bool, disp string, qCells int, qStyle core.BarStyle, copyR, tip strRef) {
	sq, dm := &rc.cp.seq, rc.cp.dim; wci := rc.quotaCol(win.Pct)
	rc.buf = appSeqWrap(rc.buf, dm, lbl+":"); rc.segW += visW(lbl) + 1
	switch disp {
	case "bar":
		rc.emitBar(win.Pct, qCells, qStyle, sq[wci], dm, lRef(lPillQuota), uRef(uDrQuota), copyR, tip)
	case "bar-percent":
		rc.emitBar(win.Pct, qCells, qStyle, sq[wci], dm, lRef(lPillQuota), uRef(uDrQuota), copyR, tip)
		rc.sp(); p := appQPct(rc.sb1[:0], win.Pct, prec); rc.buf = appSeqWrap(rc.buf, sq[wci], b2s(p)); rc.segW += len(p)
	default:
		p := appQPct(rc.sb1[:0], win.Pct, prec); rc.buf = appSeqWrap(rc.buf, sq[wci], b2s(p)); rc.segW += len(p)
	}
	if timer && !win.UnusedFull && win.ResetSec > 0 { t := append(appDur(append(rc.sb1[:0], '('), win.ResetSec, ""), ')'); rc.buf = appSeqWrap(rc.buf, dm, b2s(t)); rc.segW += len(t) }
}
func (rc *renderCtx) wQuota() {
	if !rc.cfg.Display.ShowQuota || !rc.ensureQuota() { return }
	var bw *QuotaWindow; bp := 100.0; if len(rc.qa.Groups) > 0 { if bw = rc.qa.Groups[0].BindingWindow(); bw != nil { bp = bw.Pct } }
	qci, zenU := rc.quotaCol(bp), rc.preset == core.PresetZen || rc.stage == 3; nar := !zenU && rc.stage == 2; medC := !zenU && !nar && (rc.stage == 1 || rc.preset == core.PresetCompact); fullS := !zenU && !nar && !medC
	qCells, qStyle := rc.quotaBarSpec(); disp := rc.cfg.Display.QuotaDisplay; if disp == "" { disp = "summary" }
	t0 := int32(len(rc.meta)); rc.meta = rc.qa.appendSummary(rc.meta); tip := strRef{t0, int32(len(rc.meta))}; copyR := rc.putCopy(b2s(rc.meta[t0:tip.e]))
	rc.begin(); b0, w0, sq, dm := len(rc.buf), rc.segW, &rc.cp.seq, rc.cp.dim; if rc.ic.Quota != "" { rc.fg(qci, rc.ic.Quota) }
	if (fullS || medC) && rc.cfg.Display.ShowPlanTier && rc.qa.PlanLabel != "" { rc.spIf(); rc.dm(b2s(append(append(append(rc.sb1[:0], '['), rc.qa.PlanLabel...), ']'))) }
	if disp == "bar-only" {
		if bw != nil {
			rc.spIf(); rc.emitBar(bw.Pct, qCells, qStyle, sq[qci], dm, lRef(lPillQuota), uRef(uDrQuota), copyR, tip)
			if rc.cfg.Display.ShowResetTimer && !bw.UnusedFull && bw.ResetSec > 0 { t := append(appDur(append(rc.sb1[:0], '('), bw.ResetSec, ""), ')'); rc.buf = appSeqWrap(rc.buf, dm, b2s(t)); rc.segW += len(t) }
		}
		if rc.qa.CreditsRemaining != nil && fullS { rc.dm(" · "); s := strconv.AppendInt(append(rc.sb1[:0], "Cr:"...), *rc.qa.CreditsRemaining, 10); rc.buf = appSeqWrap(rc.buf, sq[cAccent], b2s(s)); rc.segW += len(s) }
		if rc.cfg.Display.ShowQuotaPace && (medC || fullS) && bw != nil { rc.spIf(); rc.fg(pick(bw.PaceSafe, cOK, cWarn), pick(bw.PaceSafe, rc.ic.PaceSafe, rc.ic.PaceFast)) }
		if rc.cfg.Display.ShowBankedResets && fullS && rc.qa.BankedResets > 0 { rc.spIf(); s := append(strconv.AppendInt(append(rc.sb1[:0], '+'), int64(rc.qa.BankedResets), 10), rc.ic.Reset...); rc.buf = appSeqWrap(rc.buf, dm, b2s(s)); rc.segW += visW(rc.ic.Reset) + len(s) - len(rc.ic.Reset) }
		rc.finishHit(b0, w0, lRef(lPillQuota), qci, uRef(uDrQuota), copyR, tip); rc.endSeg(elQuota, 1, rc.rowFor(elQuota)); return
	}
	if disp == "summary" && fullS && rc.cfg.Display.QuotaBarEnabled && bw != nil { rc.spIf(); rc.emitBar(bw.Pct, qCells, qStyle, sq[qci], dm, lRef(lPillQuota), uRef(uDrQuota), copyR, tip) }
	wGrp := func(g QuotaGroup, pref, prec, timer, shW, ch bool) bool {
		if !g.HasData() { return false }; if ch { rc.dm(" · ") } else { rc.spIf() }
		if pref && g.ShortLabel != "" { rc.buf = append(appSeqWrap(rc.buf, pick(g.Active, sq[cModel], dm), g.ShortLabel), ' '); rc.segW += len(g.ShortLabel) + 1 }
		n := 0; if g.FiveHour != nil { rc.writeQuotaWindow("5h", g.FiveHour, prec, timer, disp, qCells, qStyle, copyR, tip); n++ }
		if g.Weekly != nil { if n > 0 { rc.sp() }; rc.writeQuotaWindow(pick(shW, "wk", "week"), g.Weekly, prec, timer, disp, qCells, qStyle, copyR, tip); n++ }
		if n == 0 { if eb := g.BindingWindow(); eb != nil { rc.writeQuotaWindow(eb.Label, eb, prec, timer, disp, qCells, qStyle, copyR, tip) } }; return true
	}
	ch := false; if len(rc.qa.Groups) > 0 { switch { case zenU: ch = wGrp(rc.qa.Groups[0], false, false, false, true, false); case nar: ch = wGrp(rc.qa.Groups[0], true, false, false, false, false); case medC: ch = wGrp(rc.qa.Groups[0], true, false, rc.cfg.Display.ShowResetTimer, false, false); default: ch = wGrp(rc.qa.Groups[0], true, true, rc.cfg.Display.ShowResetTimer, false, false); if len(rc.qa.Groups) > 1 { ch = wGrp(rc.qa.Groups[1], true, true, rc.cfg.Display.ShowResetTimer, false, ch) || ch } } }
	if rc.qa.CreditsRemaining != nil && (!ch || fullS) { if ch { rc.dm(" · ") } else { rc.spIf() }; s := strconv.AppendInt(append(rc.sb1[:0], "Cr:"...), *rc.qa.CreditsRemaining, 10); rc.buf = appSeqWrap(rc.buf, sq[cAccent], b2s(s)); rc.segW += len(s) }
	if rc.cfg.Display.ShowQuotaPace && (medC || fullS) && bw != nil { rc.spIf(); rc.fg(pick(bw.PaceSafe, cOK, cWarn), pick(bw.PaceSafe, rc.ic.PaceSafe, rc.ic.PaceFast)) }
	if rc.cfg.Display.ShowBankedResets && fullS && rc.qa.BankedResets > 0 { rc.spIf(); s := append(strconv.AppendInt(append(rc.sb1[:0], '+'), int64(rc.qa.BankedResets), 10), rc.ic.Reset...); rc.buf = appSeqWrap(rc.buf, dm, b2s(s)); rc.segW += visW(rc.ic.Reset) + len(s) - len(rc.ic.Reset) }
	rc.finishHit(b0, w0, lRef(lPillQuota), qci, uRef(uDrQuota), copyR, tip); rc.endSeg(elQuota, 1, rc.rowFor(elQuota))
}
func (rc *renderCtx) wSpeed() {
	showSpd, showSpk, showCost := rc.cfg.Display.ShowSpeed && rc.snap.Transcript.TokPerSec >= 0.5 && rc.stage <= 1, rc.cfg.Display.ShowSparkline && len(rc.snap.Transcript.TurnTokenHistory) >= 2 && rc.stage <= 1, rc.cfg.Display.ShowCost && rc.snap.Status != nil && rc.snap.Status.Cost != nil && rc.snap.Status.Cost.TotalUSD >= pick(rc.cfg.Thresholds.CostMinUSD > 0, rc.cfg.Thresholds.CostMinUSD, 0.005); if !showSpd && !showSpk && !showCost { return }
	rc.begin(); b0, w0 := len(rc.buf), rc.segW; if showSpd { b := rc.sb1[:0]; if rc.ic.Speed != "" { b = append(append(b, rc.ic.Speed...), ' ') }; s := append(strconv.AppendFloat(b, rc.snap.Transcript.TokPerSec, 'f', 0, 64), " tok/s"...); rc.buf = appSeqWrap(rc.buf, rc.cp.seq[cAccent], b2s(s)); rc.segW += visW(b2s(s)) }
	if showSpk { if sp, sw := appSparkSeq(rc.sb2[:0], rc.snap.Transcript.TurnTokenHistory, 6, rc.cfg.IconMode, rc.cp.seq[cAccent]); sw > 0 { rc.spIf(); rc.buf = append(rc.buf, sp...); rc.segW += sw } }; if showCost { rc.spIf(); s := appUSD(rc.sb1[:0], rc.snap.Status.Cost.TotalUSD); if rc.ic.Cost != "" && rc.ic.Cost != "$" { s = append(append(rc.sb2[:0], rc.ic.Cost...), s[1:]...) }; rc.buf = appSeqWrap(rc.buf, rc.cp.seq[cOK], b2s(s)); rc.segW += visW(b2s(s)) }
	rc.finishHit(b0, w0, lRef(lPillSpeed), cNone, uRef(uDrCtx), strRef{}, lRef(lTipSpeed)); rc.endSeg(elSpeed, pick(rc.preset == core.PresetFull, int32(3), 4), rc.rowFor(elSpeed))
}
func (rc *renderCtx) wEnv() {
	if rc.stage >= 2 { return }; rc.begin(); if rc.cfg.Display.ShowSandbox && rc.snap.Status != nil && rc.snap.Status.Sandbox != nil && rc.snap.Status.Sandbox.Enabled { rc.fg(cOK, rc.ic.Sandbox+" Sandbox") }
	if rc.cfg.Display.ShowConfigCounts && rc.stage == 0 { ec, cb, dots := rc.snap.EnvCounts, rc.sb1[:0], 0; add := func(n int, l string) { if n > 0 { if len(cb) > 0 { cb = append(cb, "·"...); dots++ }; cb = append(append(strconv.AppendInt(cb, int64(n), 10), ' '), l...) } }; add(ec.Rules, "rules"); add(ec.MCPServers, "MCPs"); add(ec.Skills, "skills"); add(ec.Hooks, "hooks"); if len(cb) > 0 { rc.spIf(); rc.buf = appSeqWrap(rc.buf, rc.cp.dim, b2s(cb)); rc.segW += len(cb) - dots } }
	if rc.cfg.Display.ShowDuration && rc.snap.Transcript.DurationSeconds >= 1 { rc.spIf(); b := rc.sb1[:0]; if rc.ic.Timer != "" { b = append(append(b, rc.ic.Timer...), ' ') }; s := appDur(b, rc.snap.Transcript.DurationSeconds, ""); rc.buf = appSeqWrap(rc.buf, rc.cp.dim, b2s(s)); rc.segW += visW(b2s(s)) }; rc.endSeg(elEnv, 4, rc.rowFor(elEnv))
}
func (rc *renderCtx) wTools() {
	tr := rc.snap.Transcript; if !rc.cfg.Display.ShowTools || (rc.preset == core.PresetZen && len(tr.ActiveTools) == 0) || (len(tr.ActiveTools) == 0 && len(tr.ToolCounts) == 0 && len(tr.ToolErrors) == 0) { return }; rc.begin(); prio := int32(3)
	if len(tr.ActiveTools) > 0 { prio = 2; t0 := tr.ActiveTools[0]; b := append(append(append(rc.sb1[:0], rc.ic.ToolRunning...), ' '), t0.Name...); if tgt := t0.Target; tgt != "" { if i := strings.LastIndexByte(tgt, '/'); i >= 0 && i+1 < len(tgt) { tgt = tgt[i+1:] }; b = append(append(b, ' '), truncTo(rc.sb3[:0], tgt, pick(rc.stage >= 2, 10, 18))...); if t0.Line > 0 { b = strconv.AppendInt(append(b, ':'), int64(t0.Line), 10) } }; if t0.DurationMs >= 1000 && rc.stage <= 1 { b = append(strconv.AppendFloat(append(b, " ("...), float64(t0.DurationMs)/1000, 'f', 1, 64), "s)"...) }; rc.pill(lRef(lPillTools), b2s(b), cToolRun, uRef(uDrTools), strRef{}, lRef(lTipToolsAct)) }
	if rc.preset != core.PresetZen && rc.stage <= 1 && (len(tr.ToolCounts) > 0 || len(tr.ToolErrors) > 0) {
		type kv struct { n string; c int }; var arr [16]kv; ls := arr[:0]; for k, v := range tr.ToolCounts { if v > 0 { ls = append(ls, kv{k, v}) } }; for i := 1; i < len(ls); i++ { for j := i; j > 0 && (ls[j].c > ls[j-1].c || (ls[j].c == ls[j-1].c && ls[j].n < ls[j-1].n)); j-- { ls[j], ls[j-1] = ls[j-1], ls[j] } }; ls = ls[:min(3, len(ls))]; errs := 0; for _, e := range tr.ToolErrors { errs += e }
		if len(ls) > 0 || errs > 0 { wrapHit := rc.segW == 0; if !wrapHit { rc.sp() }; b0, w0 := len(rc.buf), rc.segW; for i, it := range ls { if i > 0 { rc.sp() }; s := strconv.AppendInt(append(append(rc.sb1[:0], it.n...), "×"...), int64(it.c), 10); rc.buf = appSeqWrap(append(appSeqWrap(rc.buf, rc.cp.seq[cToolDone], rc.ic.ToolDone), ' '), rc.cp.dim, b2s(s)); rc.segW += visW(rc.ic.ToolDone) + 1 + visW(it.n) + len(s) - len(it.n) - 1 }; if errs > 0 { if rc.segW > w0 { rc.sp() }; s := strconv.AppendInt(append(append(rc.sb1[:0], rc.ic.ToolError...), " err×"...), int64(errs), 10); rc.buf = appSeqWrap(rc.buf, rc.cp.seq[cToolErr], b2s(s)); rc.segW += visW(rc.ic.ToolError) + len(s) - len(rc.ic.ToolError) - 1 }; if wrapHit { rc.finishHit(b0, w0, lRef(lPillTools), cNone, uRef(uDrTools), strRef{}, lRef(lTipToolsDone)) } }
	}; rc.endSeg(elTools, prio, rc.rowFor(elTools))
}
func (rc *renderCtx) wAgents() {
	if (!rc.cfg.Display.ShowAgents && !rc.cfg.Display.ShowSwarm) || rc.preset == core.PresetZen { return }; tot, wrk, isSw := 0, 0, false; if rc.cfg.Display.ShowSwarm && (rc.snap.Swarm.Active || len(rc.snap.Swarm.Workers) > 0) { isSw, tot, wrk = true, len(rc.snap.Swarm.Workers), rc.snap.Swarm.WorkingCount; if tot == 0 { tot = rc.snap.Swarm.WorkingCount + rc.snap.Swarm.WaitingCount + rc.snap.Swarm.DoneCount } } else if rc.cfg.Display.ShowAgents && rc.snap.Status != nil { tot = len(rc.snap.Status.Subagents); for _, sa := range rc.snap.Status.Subagents { if sa.Status == "running" || sa.Status == "working" { wrk++ } } }; if tot == 0 { return }
	b := rc.sb1[:0]; if rc.stage >= 2 || rc.preset == core.PresetCompact { if rc.ic.Swarm != "" { b = append(append(b, rc.ic.Swarm...), ' ') }; b = strconv.AppendInt(b, int64(tot), 10) } else if isSw { if rc.ic.Swarm != "" { b = append(append(b, rc.ic.Swarm...), ' ') }; b = append(append(strconv.AppendInt(append(strconv.AppendInt(append(b, "Swarm "...), int64(tot), 10), " ("...), int64(wrk), 10), " working) "...), rc.ic.CaretDown...) } else { if rc.ic.Agent != "" { b = append(append(b, rc.ic.Agent...), ' ') }; b = append(append(strconv.AppendInt(append(strconv.AppendInt(b, int64(tot), 10), " Agents ("...), int64(wrk), 10), " working) "...), rc.ic.CaretDown...) }
	rc.begin(); rc.pill(lRef(lPillAgents), b2s(b), cAgent, uRef(uDrAgents), uRef(uDashOpen), lRef(lTipAgents)); rc.endSeg(elAgents, 2, rc.rowFor(elAgents))
}
func (rc *renderCtx) wTodos() {
	tr := rc.snap.Transcript; if !rc.cfg.Display.ShowTodos || tr.StepsTotal <= 0 { return }; act := ""; for _, st := range tr.UpdateSteps { if st.Status == "in_progress" && strings.TrimSpace(st.Title) != "" { act = strings.TrimSpace(st.Title); break } }; b := rc.sb1[:0]
	if tr.StepsDone >= tr.StepsTotal || rc.preset == core.PresetCompact || rc.stage >= 2 || act == "" { if rc.ic.StepDone != "" { b = append(append(b, rc.ic.StepDone...), ' ') }; b = strconv.AppendInt(append(strconv.AppendInt(b, int64(tr.StepsDone), 10), '/'), int64(tr.StepsTotal), 10); if tr.StepsDone >= tr.StepsTotal && rc.stage == 0 && rc.preset == core.PresetFull { b = append(b, " done"...) } } else { if rc.ic.StepActive != "" { b = append(append(b, rc.ic.StepActive...), ' ') }; b = append(append(strconv.AppendInt(append(strconv.AppendInt(append(append(b, truncTo(rc.sb3[:0], act, pick(rc.stage == 1, 14, 22))...), " ("...), int64(tr.StepsDone), 10), '/'), int64(tr.StepsTotal), 10), ") "...), rc.ic.CaretDown...) }
	rc.begin(); rc.pill(lRef(lPillTodos), b2s(b), cOK, uRef(uDrTools), strRef{}, lRef(lTipTodos)); rc.endSeg(elTodos, 3, rc.rowFor(elTodos))
}
func (rc *renderCtx) wMedia() {
	if !rc.cfg.Display.ShowMedia && !rc.cfg.Display.ShowClipboard && !rc.cfg.Display.ShowRecentScreenshots { return }; row, prevIc := rc.rowFor(elMedia), pick(rc.cfg.IconMode == core.IconModeASCII, "Z", "🔍")
	if rc.cfg.Display.ShowClipboard && rc.snap.Clipboard != nil && rc.snap.Clipboard.HasImage { cb := rc.snap.Clipboard; b := append(append(rc.sb1[:0], rc.ic.Clipboard...), " Clip"...); if cb.Width > 0 && cb.Height > 0 && rc.stage == 0 { b = strconv.AppendInt(append(strconv.AppendInt(append(b, ' '), int64(cb.Width), 10), "×"...), int64(cb.Height), 10) }; if cb.Bytes > 0 && rc.stage <= 1 { b = appBytes(append(b, ' '), cb.Bytes) }; rc.begin(); rc.pill(lRef(lPillClip), b2s(b), cMedia, uRef(uDrMedia), strRef{}, lRef(lTipClip)); rc.sp(); rc.btn(lRef(lClipPrev), prevIc, cAccent, uRef(uClipPrev), strRef{}, lRef(lTipClipPrev)); rc.sp(); rc.btn(lRef(lClipOpt), rc.ic.CompactBolt, cWarn, uRef(uClipOpt), strRef{}, lRef(lTipClipOpt)); rc.sp(); rc.btn(lRef(lClipClr), rc.ic.CloseX, cCrit, uRef(uClipClr), strRef{}, lRef(lTipClipClr)); rc.endSeg(elMedia, 1, row) }
	if rc.cfg.Display.ShowRecentScreenshots && rc.snap.RecentScreenshot != nil && rc.stage <= 1 { rs := rc.snap.RecentScreenshot; rc.begin(); rc.pill(lRef(lPillShot), rc.ic.Screenshot+" Shot", cMedia, uRef(uDrMedia), strRef{}, rc.put(rs.Name)); rc.sp(); rc.btn(lRef(lStageShot), "+Stage", cOK, rc.putActEsc("stage/add-screenshot?path=", rs.Path, true), strRef{}, lRef(lTipShot)); rc.endSeg(elMedia, 2, row) }
	if rc.cfg.Display.ShowMedia && len(rc.snap.StagedMedia) > 0 {
		rc.begin(); maxIn := pick(rc.stage >= 2, 1, pick(rc.stage == 1, 2, 3))
		for i, it := range rc.snap.StagedMedia {
			if i >= maxIn { rc.sp(); rc.pill(lRef(lStageMore), b2s(strconv.AppendInt(append(rc.sb1[:0], '+'), int64(len(rc.snap.StagedMedia)-maxIn), 10)), cMuted, uRef(uDrMedia), strRef{}, lRef(lTipStageMore)); break }
			rc.spIf(); idx := pick(it.Index > 0, it.Index, i+1); idxS := b2s(strconv.AppendInt(rc.sb2[:0], int64(idx), 10)); itemID := pick(it.ID != "", it.ID, idxS); b := append(append(rc.sb1[:0], '#'), idxS...)
			if rc.stage == 1 { b = append(append(b, ' '), truncTo(rc.sb3[:0], it.Name, 10)...) } else if rc.stage == 0 { b = append(append(b, ' '), truncTo(rc.sb3[:0], it.Name, 12)...); if it.Width > 0 && it.Height > 0 { b = strconv.AppendInt(append(strconv.AppendInt(append(b, ' '), int64(it.Width), 10), "×"...), int64(it.Height), 10) } else if it.Bytes > 0 { b = appBytes(append(b, ' '), it.Bytes) } }
			t0 := int32(len(rc.meta)); rc.meta = append(rc.meta, it.Name...); if it.Width > 0 && it.Height > 0 && it.Bytes > 0 { rc.meta = append(appBytes(append(strconv.AppendInt(append(strconv.AppendInt(append(rc.meta, " ("...), int64(it.Width), 10), "×"...), int64(it.Height), 10), " · "...), it.Bytes), ')') } else if it.Bytes > 0 { rc.meta = append(appBytes(append(rc.meta, " ("...), it.Bytes), ')') }
			tip, vURI, rmURI := strRef{t0, int32(len(rc.meta))}, rc.putActEsc("media/viewer/", itemID, false), rc.putActEsc("stage/rm/", itemID, false); var itRef, pvRef strRef; if idx >= 1 && idx <= 9 { itRef, pvRef = lRef(lStageItem1+idx-1), lRef(lStagePrev1+idx-1) } else { itRef, pvRef = rc.put("stage.item.", idxS), rc.put("stage.preview.", idxS) }
			rc.dm("["); rc.pill(itRef, b2s(b), cMedia, vURI, strRef{}, tip); rc.sp(); rc.pill(pvRef, prevIc, cAccent, vURI, strRef{}, rc.put("Preview ", it.Name)); rc.sp(); rc.pill(rc.put("stage.rm.", itemID), rc.ic.CloseX, cCrit, rmURI, strRef{}, rc.put("Remove staged image ", it.Name)); rc.dm("]")
		}; if len(rc.snap.StagedMedia) > 1 && rc.stage <= 1 { rc.sp(); rc.btn(lRef(lStageClr), rc.ic.CloseX+"All", cCrit, uRef(uStageClr), strRef{}, lRef(lTipStageClr)) }; rc.endSeg(elMedia, 1, row)
	}
}
func (rc *renderCtx) wStash() { if !rc.cfg.Display.ShowStash || len(rc.snap.Stashes) == 0 { return }; lt := rc.snap.Stashes[0]; rc.begin(); if len(rc.snap.Stashes) > 1 && rc.stage <= 1 { s := append(strconv.AppendInt(rc.sb1[:0], int64(len(rc.snap.Stashes)), 10), ' '); rc.buf = appSeqWrap(rc.buf, rc.cp.seq[cStash], b2s(s)); rc.segW += len(s) }; t0 := int32(len(rc.meta)); rc.meta = appQuote(append(rc.meta, "Pop stashed draft "...), truncTo(rc.sb3[:0], lt.Text, 24)); tip := strRef{t0, int32(len(rc.meta))}; rc.btn(lRef(lStashPop), pick(rc.cfg.IconMode == core.IconModeASCII, "Pop", rc.ic.Stash+" Pop"), cStash, rc.putActEsc("stash/pop/", lt.ID, false), rc.putActEsc("stash/rm/", lt.ID, false), tip); rc.endSeg(elStash, 2, rc.rowFor(elStash)) }
func (rc *renderCtx) wPorts() { if !rc.cfg.Display.ShowPorts || len(rc.snap.Transcript.DaemonPorts) == 0 || rc.preset == core.PresetZen { return }; rc.begin(); for i := range min(3, len(rc.snap.Transcript.DaemonPorts)) { dp := rc.snap.Transcript.DaemonPorts[i]; if dp.Port <= 0 { continue }; rc.spIf(); ps := b2s(strconv.AppendInt(rc.sb2[:0], int64(dp.Port), 10)); u := dp.URL; if u == "" { u = b2s(append(append(rc.sb3[:0], "http://localhost:"...), ps...)) }; rc.pill(rc.put("port.", ps), b2s(append(append(append(rc.sb1[:0], pick(i == 0 && rc.ic.Port != "" && rc.stage <= 1, rc.ic.Port, "")...), ':'), ps...)), cOK, uRef(uDrTools), rc.putCopy(u), rc.put(u)) }; rc.endSeg(elPorts, 3, rc.rowFor(elPorts)) }
func (rc *renderCtx) wControls() {
	rc.begin()
	if rc.cfg.Display.ShowPresetPill { rc.spIf(); pl := "Std"; switch rc.preset { case core.PresetZen: pl = "Zen"; case core.PresetCompact: pl = "Compact"; case core.PresetFull: pl = "Full" }; lbl := rc.ic.Preset; if rc.stage < 2 { lbl = b2s(append(append(append(append(append(rc.sb1[:0], rc.ic.Preset...), ' '), pl...), ' '), rc.ic.CaretDown...)) }; rc.btn(lRef(lCtrlPreset), lbl, cAccent, uRef(uPresetNext), uRef(uDrTheme), lRef(lTipPreset)) }
	if (rc.cfg.Display.ShowThemePill || rc.preset == core.PresetFull || rc.snap.UI.DockActive) && rc.stage <= 1 { rc.spIf(); rc.btn(lRef(lCtrlTheme), rc.ic.Theme, cEffort, uRef(uThemeNext), uRef(uDrTheme), rc.put("Cycle color theme (", rc.cp.p.Name, ")")) }; if rc.stage <= 1 { rc.spIf(); rc.btn(lRef(lCtrlDash), rc.ic.Dashboard, cModel, uRef(uDashOpen), strRef{}, lRef(lTipDash)) }; rc.endSeg(elControls, 0, rc.rowFor(elControls))
}
