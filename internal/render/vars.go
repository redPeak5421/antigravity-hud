package render

import (
	"strconv"; "strings"; "sync"; "sync/atomic"
	"github.com/redpeak5421/antigravity-hud/internal/core"
)

type varID uint8

const (
	vUnknown varID = iota
	vModel; vProject; vGit; vContext; vQuota; vSpeed; vEnv; vTools; vAgents; vTodos; vMedia; vStash; vPorts; vControls
	vModelName; vEffort; vProvider; vMode; vVim; vSession; vGitBranch; vGitAheadBehind; vGitDiff; vGitFiles; vGitStash; vUndo
	vContextBar; vContextPct; vContextTokens; vContextRemaining; vTokenBreakdown; vForecast
	vPlan; vQuotaBar; vQuotaGem; vQuota3P; vCredits; vPace; vBankedResets
	vTokRate; vSparkline; vCost; vSandbox; vConfigCounts; vDuration
	vActiveTool; vToolCounts; vClipboard; vScreenshot; vStaged; vToast; vPreset; vTheme; vDashboard; vCount
)

type (
	tmplTok      struct { vid varID; isVar, leadSp, trailSp bool; lit string }
	tmplClause   struct { hasVar bool; raw string; toks []tmplTok }
	compiledLine struct { clauses []tmplClause }
)

var (
	varMap = map[string]varID{
		"model": vModel, "project": vProject, "dir": vProject, "cwd": vProject, "git": vGit, "context": vContext, "quota": vQuota, "usage": vQuota,
		"speed": vSpeed, "environment": vEnv, "env": vEnv, "tools": vTools, "agents": vAgents, "swarm": vAgents, "todos": vTodos, "steps": vTodos,
		"media": vMedia, "stash": vStash, "ports": vPorts, "controls": vControls, "model_name": vModelName, "effort": vEffort, "provider": vProvider, "mode": vMode, "cycle_mode": vMode, "vim": vVim,
		"session": vSession, "title": vSession, "git_branch": vGitBranch, "git_ahead_behind": vGitAheadBehind, "git_diff": vGitDiff, "git_stats": vGitDiff, "git_files": vGitFiles, "git_stash": vGitStash, "undo": vUndo, "checkpoint": vUndo,
		"context_bar": vContextBar, "context_pct": vContextPct, "context_tokens": vContextTokens, "context_remaining": vContextRemaining, "token_breakdown": vTokenBreakdown, "cache": vTokenBreakdown, "forecast": vForecast, "compact_eta": vForecast,
		"plan": vPlan, "plan_tier": vPlan, "quota_bar": vQuotaBar, "usage_bar": vQuotaBar, "quota_gem": vQuotaGem, "gemini_quota": vQuotaGem, "quota_3p": vQuota3P, "claude_quota": vQuota3P, "credits": vCredits, "pace": vPace, "quota_pace": vPace, "banked_resets": vBankedResets,
		"tok_rate": vTokRate, "tps": vTokRate, "sparkline": vSparkline, "cost": vCost, "sandbox": vSandbox, "config_counts": vConfigCounts, "customizations": vConfigCounts, "duration": vDuration, "timer": vDuration,
		"active_tool": vActiveTool, "tool_counts": vToolCounts, "clipboard": vClipboard, "screenshot": vScreenshot, "staged": vStaged, "attachments": vStaged, "toast": vToast, "preset": vPreset, "theme": vTheme, "dashboard": vDashboard,
	}
	varElKind = [vCount]int32{
		vUnknown: elEnv, vModel: elModel, vProject: elProject, vGit: elGit, vContext: elContext, vQuota: elQuota, vSpeed: elSpeed, vEnv: elEnv, vTools: elTools, vAgents: elAgents, vTodos: elTodos, vMedia: elMedia, vStash: elStash, vPorts: elPorts, vControls: elControls,
		vModelName: elModel, vEffort: elModel, vProvider: elModel, vMode: elModel, vVim: elModel, vSession: elProject, vGitBranch: elGit, vGitAheadBehind: elGit, vGitDiff: elGit, vGitFiles: elGit, vGitStash: elGit, vUndo: elGit,
		vContextBar: elContext, vContextPct: elContext, vContextTokens: elContext, vContextRemaining: elContext, vTokenBreakdown: elContext, vForecast: elContext,
		vPlan: elQuota, vQuotaBar: elQuota, vQuotaGem: elQuota, vQuota3P: elQuota, vCredits: elQuota, vPace: elQuota, vBankedResets: elQuota,
		vTokRate: elSpeed, vSparkline: elSpeed, vCost: elSpeed, vSandbox: elEnv, vConfigCounts: elEnv, vDuration: elEnv,
		vActiveTool: elTools, vToolCounts: elTools, vClipboard: elMedia, vScreenshot: elMedia, vStaged: elMedia, vToast: elControls, vPreset: elControls, vTheme: elControls, vDashboard: elControls,
	}
	compFns = [vControls - vModel + 1]func(*renderCtx){
		(*renderCtx).wModel, (*renderCtx).wProject, (*renderCtx).wGit, (*renderCtx).wContext, (*renderCtx).wQuota, (*renderCtx).wSpeed, (*renderCtx).wEnv,
		(*renderCtx).wTools, (*renderCtx).wAgents, (*renderCtx).wTodos, (*renderCtx).wMedia, (*renderCtx).wStash, (*renderCtx).wPorts, (*renderCtx).wControls,
	}
	tmplCache  sync.Map
	tmplCacheN atomic.Int32
)

func lookupVar(s string) (varID, bool) {
	if s = strings.TrimSpace(s); s == "" { return vUnknown, false }
	var buf [32]byte
	if len(s) <= len(buf) {
		for i := 0; i < len(s); i++ { c := s[i]; if c >= 'A' && c <= 'Z' { c += 32 } else if c == '-' { c = '_' }; buf[i] = c }
		return varMap[string(buf[:len(s)])], true
	}
	return varMap[strings.ReplaceAll(strings.ToLower(s), "-", "_")], true
}
func getCompiledLine(tmpl string) *compiledLine {
	if v, ok := tmplCache.Load(tmpl); ok { return v.(*compiledLine) }
	cl := compileLine(tmpl); if tmplCacheN.Load() < 512 { if _, loaded := tmplCache.LoadOrStore(tmpl, cl); !loaded { tmplCacheN.Add(1) } }; return cl
}
func compileLine(tmpl string) *compiledLine {
	var clauses []tmplClause
	mkLit := func(s string) tmplTok { return tmplTok{lit: strings.TrimSpace(s), leadSp: len(s) > 0 && s[0] == ' ', trailSp: len(s) > 0 && s[len(s)-1] == ' '} }
	addClause := func(raw string) {
		tr := strings.TrimSpace(raw); if tr == "" { return }
		var toks []tmplTok; hasVar := false
		for i := 0; i < len(tr); {
			op := strings.IndexByte(tr[i:], '{')
			if op < 0 { if rem := tr[i:]; rem != "" { toks = append(toks, mkLit(rem)) }; break }
			if op > 0 { toks = append(toks, mkLit(tr[i:i+op])) }
			cl := strings.IndexByte(tr[i+op+1:], '}'); if cl < 0 { toks = append(toks, mkLit(tr[i+op:])); break }
			if vid, ok := lookupVar(tr[i+op+1 : i+op+1+cl]); ok { toks = append(toks, tmplTok{vid: vid, isVar: true}); hasVar = true }
			i += op + 1 + cl + 1
		}
		if !hasVar { clauses = append(clauses, tmplClause{raw: tr}) } else { clauses = append(clauses, tmplClause{hasVar: true, toks: toks}) }
	}
	start, inBrace := 0, false
	for i := 0; i < len(tmpl); {
		switch ch := tmpl[i]; {
		case ch == '{': inBrace = true; i++
		case ch == '}': inBrace = false; i++
		case !inBrace && ch == '|': addClause(tmpl[start:i]); i++; start = i
		case !inBrace && ch == 0xE2 && i+2 < len(tmpl) && tmpl[i+1] == 0x94 && tmpl[i+2] == 0x82: addClause(tmpl[start:i]); i += 3; start = i
		default: i++
		}
	}
	addClause(tmpl[start:]); return &compiledLine{clauses: clauses}
}
func (rc *renderCtx) renderCustomLines(sepB []byte, sepW int) {
	for _, tmpl := range rc.cfg.Lines {
		cl, seg0 := getCompiledLine(tmpl), len(rc.segs)
		for i := range cl.clauses { rc.buildClause(&cl.clauses[i]) }
		if len(rc.segs) > seg0 { rc.layoutRow(rc.segs[seg0:], sepB, sepW, false) }
	}
}
func (rc *renderCtx) buildClause(cl *tmplClause) {
	if !cl.hasVar { rc.begin(); rc.dm(cl.raw); rc.endSeg(elEnv, 4, 0); return }
	rc.begin(); varProd, pendSp := false, false
	for _, tk := range cl.toks {
		if !tk.isVar {
			if tk.lit == "" { if rc.segW > 0 { pendSp = true }; continue }
			if pendSp || (rc.segW > 0 && tk.leadSp) { rc.spIf() }; rc.dm(tk.lit); pendSp = tk.trailSp; continue
		}
		b0, sp0, br0, w0 := len(rc.buf), len(rc.spans), len(rc.bars), rc.segW
		if pendSp && rc.segW > 0 { rc.sp() }
		if wBef := rc.segW; !rc.emitVar(tk.vid) || rc.segW == wBef { rc.buf, rc.spans, rc.bars, rc.segW = rc.buf[:b0], rc.spans[:sp0], rc.bars[:br0], w0; continue }
		varProd, pendSp = true, false
	}
	if !varProd { rc.buf, rc.spans, rc.bars, rc.segW = rc.buf[:rc.seg0], rc.spans[:rc.sp0], rc.bars[:rc.bar0], 0; return }
	rc.endSeg(elEnv, 1, 0)
}
func (rc *renderCtx) emitVarAsElement(el string) {
	vid, ok := lookupVar(strings.Trim(el, "{}")); if !ok || vid == vUnknown { return }
	rc.begin(); if !rc.emitVar(vid) || rc.segW == 0 { rc.buf, rc.spans, rc.bars, rc.segW = rc.buf[:rc.seg0], rc.spans[:rc.sp0], rc.bars[:rc.bar0], 0; return }
	k := varElKind[vid]; rc.endSeg(k, 2, rc.rowFor(k))
}
func (rc *renderCtx) appendComposite(fn func(*renderCtx)) bool {
	s0, svSeg, svSp, svBar, baseW := len(rc.segs), rc.seg0, rc.sp0, rc.bar0, rc.segW; fn(rc); n := len(rc.segs) - s0
	if n <= 0 { rc.seg0, rc.sp0, rc.bar0, rc.segW = svSeg, svSp, svBar, baseW; return false }
	if n == 1 {
		sg := rc.segs[s0]; rc.segs = rc.segs[:s0]; for i := sg.s0; i < sg.s1; i++ { rc.spans[i].relX += int32(baseW) }; for i := sg.b0; i < sg.b1; i++ { rc.bars[i].relX += int32(baseW) }
		rc.seg0, rc.sp0, rc.bar0, rc.segW = svSeg, svSp, svBar, baseW+int(sg.w); return sg.w > 0
	}
	var sa [8]segment; segs := append(sa[:0], rc.segs[s0:]...); rc.segs = rc.segs[:s0]; tb, curRel, bufBase, spW, brW := rc.tmp[:0], baseW, segs[0].start, segs[0].s0, segs[0].b0
	for idx, sg := range segs {
		if idx > 0 { tb = append(tb, ' '); curRel++ }; tb = append(tb, rc.buf[sg.start:sg.end]...)
		for i := sg.s0; i < sg.s1; i++ { sp := rc.spans[i]; sp.relX += int32(curRel); rc.spans[spW] = sp; spW++ }
		for i := sg.b0; i < sg.b1; i++ { br := rc.bars[i]; br.relX += int32(curRel); rc.bars[brW] = br; brW++ }; curRel += int(sg.w)
	}
	rc.buf, rc.spans, rc.bars, rc.tmp = append(rc.buf[:bufBase], tb...), rc.spans[:spW], rc.bars[:brW], tb[:0]
	rc.seg0, rc.sp0, rc.bar0, rc.segW = svSeg, svSp, svBar, curRel; return curRel > baseW
}
func (rc *renderCtx) contextStats() (usedPct float64, usedTok, maxTok int, cur *core.StatusLineCurrentUsage) {
	maxTok = 200_000
	if rc.snap.Status != nil && rc.snap.Status.ContextWindow != nil {
		cw := rc.snap.Status.ContextWindow; if cw.ContextWindowSize > 0 { maxTok = cw.ContextWindowSize }; cur = cw.CurrentUsage
		if cur != nil && cur.InputTokens+cur.CacheReadInputTokens+cur.CacheCreationInputTokens+cur.OutputTokens > 0 { usedTok = cur.InputTokens + cur.CacheReadInputTokens + cur.CacheCreationInputTokens + cur.OutputTokens } else { usedTok = cw.TotalInputTokens + cw.TotalOutputTokens }
		if cw.UsedPercentage != nil { usedPct = *cw.UsedPercentage; if usedTok == 0 && maxTok > 0 && usedPct > 0 { usedTok = int((usedPct / 100) * float64(maxTok)) } } else if maxTok > 0 && usedTok > 0 { usedPct = float64(usedTok) / float64(maxTok) * 100 }
	}
	usedPct = max(0.0, min(100.0, usedPct)); return
}
func (rc *renderCtx) icPrefix(ic, txt string) []byte { b := rc.sb1[:0]; if ic != "" { b = append(append(b, ic...), ' ') }; return append(b, txt...) }
func (rc *renderCtx) wrapSB1(pre byte, s string, suf byte) string { return b2s(append(append(append(rc.sb1[:0], pre), s...), suf)) }
func (rc *renderCtx) ctxMeta(pct float64, u, m int) (strRef, strRef) { t0 := int32(len(rc.meta)); rc.meta = append(strconv.AppendInt(append(strconv.AppendInt(append(strconv.AppendFloat(append(rc.meta, "Context "...), pct, 'f', 1, 64), "% ("...), int64(u), 10), " / "...), int64(m), 10), " tokens)"...); tip := strRef{t0, int32(len(rc.meta))}; return tip, rc.putCopy(b2s(rc.meta[t0:tip.e])) }
func (rc *renderCtx) quotaMeta() (strRef, strRef) { t0 := int32(len(rc.meta)); rc.meta = rc.qa.appendSummary(rc.meta); tip := strRef{t0, int32(len(rc.meta))}; return tip, rc.putCopy(b2s(rc.meta[t0:tip.e])) }

func (rc *renderCtx) emitVar(id varID) bool {
	if id >= vModel && id <= vControls { return rc.appendComposite(compFns[id-vModel]) }
	st := rc.snap.Status
	switch id {
	case vModelName:
		raw, mid := "Antigravity", "antigravity"; if st != nil && st.Model != nil { if n := strings.TrimSpace(st.Model.DisplayName); n != "" { raw = n } else if i := strings.TrimSpace(st.Model.ID); i != "" { raw = i }; if i := strings.TrimSpace(st.Model.ID); i != "" { mid = i } }
		mode := pick(rc.stage >= 2, "short", pick(rc.stage == 1 && rc.cfg.Display.ModelFormat == "full", "compact", rc.cfg.Display.ModelFormat))
		rc.pill(lRef(lPillModel), b2s(rc.icPrefix(pick(st != nil && st.IsActiveTurn(), rc.ic.ToolRunning, rc.ic.Model), rc.fmtModel(raw, mode))), cModel, uRef(uDrTheme), rc.putCopy(mid), rc.put("Model: ", raw, " (", mid, ")")); return true
	case vEffort:
		if st == nil || st.Model == nil { return false }; eff := strings.TrimSpace(st.Model.Effort); if eff == "" { return false }
		e := eff; switch b2s(lowerTo(rc.sb2[:0], eff)) { case "low": e = "Low"; case "medium", "med": e = "Med"; case "high": e = "High"; case "xhigh": e = "XHigh"; case "max": e = "Max" }; rc.fg(cEffort, rc.wrapSB1('[', e, ']')); return true
	case vProvider: if st == nil { return false }; if p := strings.TrimSpace(st.Product); p != "" && !strings.EqualFold(p, "antigravity") { rc.dm(rc.wrapSB1('(', p, ')')); return true }; return false
	case vMode:
		if st == nil { return false }; if st.ToolConfirmationPending { rc.pill(lRef(lPillConfirm), b2s(rc.icPrefix(rc.ic.Warning, "Confirm")), cCrit, uRef(uDrTools), strRef{}, lRef(lTipConfirm)); return true }
		cm := ""; switch b2s(lowerTo(rc.sb2[:0], strings.TrimSpace(st.CycleMode))) { case core.CycleModePlan: cm = "Plan"; case core.CycleModeAuto: cm = "Auto"; case core.CycleModeAcceptEdits: cm = "Accept" }; if cm == "" { return false }; rc.fg(cEffort, rc.wrapSB1('[', cm, ']')); return true
	case vVim: if st == nil || st.Vim == nil { return false }; vm := strings.TrimSpace(st.Vim.Mode); if vm == "" { return false }; b := append(rc.sb1[:0], '['); for i := 0; i < len(vm); i++ { c := vm[i]; if c >= 'a' && c <= 'z' { c -= 32 }; b = append(b, c) }; rc.dm(b2s(append(b, ']'))); return true
	case vSession: if st == nil { return false }; if t := strings.TrimSpace(st.ConversationTitle); t != "" { rc.dm(rc.wrapSB1('"', truncTo(rc.sb3[:0], t, 24), '"')); return true }; return false
	case vGitBranch:
		g := rc.snap.Git; br, dirty := strings.TrimSpace(g.Branch), g.Dirty; if br == "" && st != nil && st.VCS != nil { br, dirty = strings.TrimSpace(st.VCS.Branch), dirty || st.VCS.Dirty }; if br == "" { return false }
		disp, b0, w0 := truncTo(rc.sb3[:0], br, pick(rc.stage == 0, 22, pick(rc.stage == 1, 16, 10))), len(rc.buf), rc.segW
		if rc.cfg.Git.UseIcon && rc.ic.Git != "" { rc.fg(cGitBr, rc.ic.Git); if rc.cfg.IconMode != core.IconModeASCII { rc.sp() } }; if g.IsWorktree && rc.cfg.Git.ShowWorktree { rc.fg(cAccent, b2s(append(append(rc.sb1[:0], rc.ic.Worktree...), ' '))) }
		rc.fg(cGitBr, disp); if dirty { rc.fg(cGitDirty, "*") }; rc.finishHit(b0, w0, lRef(lPillGit), cGitBr, uRef(uDrGit), rc.putCopy(br), rc.put("Branch ", br)); return true
	case vGitAheadBehind: g := rc.snap.Git; if g.Ahead <= 0 && g.Behind <= 0 { return false }; if g.Ahead > 0 { rc.fg(cOK, b2s(strconv.AppendInt(append(rc.sb1[:0], rc.ic.Ahead...), int64(g.Ahead), 10))) }; if g.Behind > 0 { if g.Ahead > 0 { rc.sp() }; rc.fg(cWarn, b2s(strconv.AppendInt(append(rc.sb1[:0], rc.ic.Behind...), int64(g.Behind), 10))) }; return true
	case vGitDiff: g := rc.snap.Git; if g.AddedLines <= 0 && g.DeletedLines <= 0 { return false }; rc.fg(cGitAdd, b2s(strconv.AppendInt(append(rc.sb1[:0], '+'), int64(g.AddedLines), 10))); rc.dm("/"); rc.fg(cGitDel, b2s(strconv.AppendInt(append(rc.sb1[:0], '-'), int64(g.DeletedLines), 10))); return true
	case vGitFiles: if rc.snap.Git.ChangedFiles <= 0 { return false }; rc.dm(b2s(append(append(append(strconv.AppendInt(append(rc.sb1[:0], '('), int64(rc.snap.Git.ChangedFiles), 10), "f "...), rc.ic.CaretDown...), ')'))); return true
	case vGitStash: if rc.snap.Git.StashCount <= 0 { return false }; rc.dm(b2s(append(strconv.AppendInt(append(rc.sb1[:0], "{stash:"...), int64(rc.snap.Git.StashCount), 10), '}'))); return true
	case vUndo:
		if len(rc.snap.Checkpoints) == 0 { return false }; lt := rc.snap.Checkpoints[len(rc.snap.Checkpoints)-1]; ts := b2s(strconv.AppendInt(rc.sb2[:0], int64(lt.Turn), 10))
		lbl := "Undo"; if rc.cfg.IconMode != core.IconModeASCII && rc.ic.Checkpoint != "" { lbl = b2s(rc.icPrefix(rc.ic.Checkpoint, "Undo")) }; rc.btn(lRef(lChkUndo), lbl, cAccent, rc.putAct("checkpoint/undo/", ts), uRef(uDrChk), rc.put("Undo to Checkpoint #", ts, " (", lt.CommitSHA, ")")); return true
	case vContextBar:
		p, u, m, _ := rc.contextStats(); ci, cells := rc.ctxCol(p), min(pick(rc.cfg.Display.BarWidth > 0, rc.cfg.Display.BarWidth, 8), pick(rc.stage == 1, 16, pick(rc.stage == 2, 8, 40)))
		tip, copyR := rc.ctxMeta(p, u, m); b0, w0 := len(rc.buf), rc.segW; if rc.ic.Context != "" { rc.fg(ci, rc.ic.Context); rc.sp() }; rc.emitBar(p, cells, rc.cfg.Display.BarStyle, rc.cp.seq[ci], rc.cp.dim, lRef(lPillCtx), uRef(uDrCtx), copyR, tip); rc.finishHit(b0, w0, lRef(lPillCtx), ci, uRef(uDrCtx), copyR, tip); return true
	case vContextPct: p, _, _, _ := rc.contextStats(); rc.pill(lRef(lPillCtx), b2s(append(strconv.AppendFloat(rc.sb1[:0], p, 'f', 0, 64), '%')), rc.ctxCol(p), uRef(uDrCtx), strRef{}, strRef{}); return true
	case vContextTokens: _, u, m, _ := rc.contextStats(); rc.dm(b2s(appTok(append(appTok(rc.sb1[:0], u), '/'), m))); return true
	case vContextRemaining: p, _, _, _ := rc.contextStats(); rc.fg(rc.ctxCol(p), b2s(append(strconv.AppendFloat(rc.sb1[:0], max(0.0, 100-p), 'f', 0, 64), "% left"...))); return true
	case vTokenBreakdown: _, _, _, cur := rc.contextStats(); if cur == nil { return false }; hit := 0; if den := cur.InputTokens + cur.CacheReadInputTokens + cur.CacheCreationInputTokens; den > 0 { hit = (cur.CacheReadInputTokens * 100) / den }; rc.dm(b2s(appTok(append(strconv.AppendInt(append(appTok(append(appTok(append(rc.sb1[:0], "In:"...), cur.InputTokens), "·Cache:"...), cur.CacheReadInputTokens), '('), int64(hit), 10), "%)·Out:"...), cur.OutputTokens))); return true
	case vForecast:
		p, _, _, _ := rc.contextStats(); crit, comp := pick(rc.cfg.Thresholds.ContextCritical > 0, rc.cfg.Thresholds.ContextCritical, 90.0), pick(rc.cfg.Thresholds.ContextCompactSoon > 0, rc.cfg.Thresholds.ContextCompactSoon, 80.0)
		switch { case p >= crit: rc.bd(cCrit, b2s(append(append(append(rc.sb1[:0], '['), rc.ic.Warning...), " /compact]"...))); return true; case p >= comp: rc.fg(cCompSoon, b2s(append(append(append(rc.sb1[:0], '['), rc.ic.CompactBolt...), " compact soon]"...))); return true; case rc.snap.Transcript.EstTurnsToCompact > 0: rc.dm(b2s(append(strconv.AppendInt(append(rc.sb1[:0], '~'), int64(rc.snap.Transcript.EstTurnsToCompact), 10), 't'))); return true }; return false
	case vPlan: if !rc.ensureQuota() || rc.qa.PlanLabel == "" { return false }; rc.dm(rc.wrapSB1('[', rc.qa.PlanLabel, ']')); return true
	case vQuotaBar:
		if !rc.ensureQuota() || len(rc.qa.Groups) == 0 { return false }; bw := rc.qa.Groups[0].BindingWindow(); if bw == nil { return false }
		qci := rc.quotaCol(bw.Pct); qCells, qStyle := rc.quotaBarSpec(); tip, copyR := rc.quotaMeta(); b0, w0 := len(rc.buf), rc.segW
		if rc.ic.Quota != "" { rc.fg(qci, rc.ic.Quota); rc.sp() }; rc.emitBar(bw.Pct, qCells, qStyle, rc.cp.seq[qci], rc.cp.dim, lRef(lPillQuota), uRef(uDrQuota), copyR, tip); rc.finishHit(b0, w0, lRef(lPillQuota), qci, uRef(uDrQuota), copyR, tip); return true
	case vQuotaGem, vQuota3P:
		if !rc.ensureQuota() { return false }; want := pick(id == vQuota3P, "3p", "gemini"); var grp *QuotaGroup; for i := range rc.qa.Groups { if rc.qa.Groups[i].ID == want && rc.qa.Groups[i].HasData() { grp = &rc.qa.Groups[i]; break } }; if grp == nil { return false }
		bw := grp.BindingWindow(); bp := 100.0; if bw != nil { bp = bw.Pct }; qci := rc.quotaCol(bp); qCells, qStyle := rc.quotaBarSpec(); disp := rc.cfg.Display.QuotaDisplay; if disp == "" || disp == "bar-only" { disp = "summary" }
		tip, copyR := rc.quotaMeta(); b0, w0, n := len(rc.buf), rc.segW, 0; if grp.ShortLabel != "" { rc.buf = append(appSeqWrap(rc.buf, pick(grp.Active, rc.cp.seq[cModel], rc.cp.dim), grp.ShortLabel), ' '); rc.segW += len(grp.ShortLabel) + 1 }
		if grp.FiveHour != nil { rc.writeQuotaWindow("5h", grp.FiveHour, true, rc.cfg.Display.ShowResetTimer, disp, qCells, qStyle, copyR, tip); n++ }; if grp.Weekly != nil { if n > 0 { rc.sp() }; rc.writeQuotaWindow("week", grp.Weekly, true, rc.cfg.Display.ShowResetTimer, disp, qCells, qStyle, copyR, tip); n++ }; if n == 0 && bw != nil { rc.writeQuotaWindow(bw.Label, bw, true, rc.cfg.Display.ShowResetTimer, disp, qCells, qStyle, copyR, tip) }
		rc.finishHit(b0, w0, lRef(lPillQuota), qci, uRef(uDrQuota), copyR, tip); return true
	case vCredits: if !rc.ensureQuota() || rc.qa.CreditsRemaining == nil { return false }; rc.fg(cAccent, b2s(strconv.AppendInt(append(rc.sb1[:0], "Cr:"...), *rc.qa.CreditsRemaining, 10))); return true
	case vPace: if !rc.ensureQuota() || len(rc.qa.Groups) == 0 { return false }; if bw := rc.qa.Groups[0].BindingWindow(); bw != nil { rc.fg(pick(bw.PaceSafe, cOK, cWarn), pick(bw.PaceSafe, rc.ic.PaceSafe, rc.ic.PaceFast)); return true }; return false
	case vBankedResets: if !rc.ensureQuota() || rc.qa.BankedResets <= 0 { return false }; rc.dm(b2s(append(strconv.AppendInt(append(rc.sb1[:0], '+'), int64(rc.qa.BankedResets), 10), rc.ic.Reset...))); return true
	case vTokRate: if rc.snap.Transcript.TokPerSec < 0.5 { return false }; b := rc.sb1[:0]; if rc.ic.Speed != "" { b = append(append(b, rc.ic.Speed...), ' ') }; rc.fg(cAccent, b2s(append(strconv.AppendFloat(b, rc.snap.Transcript.TokPerSec, 'f', 0, 64), " tok/s"...))); return true
	case vSparkline: if len(rc.snap.Transcript.TurnTokenHistory) < 2 { return false }; sp, sw := appSparkSeq(rc.sb2[:0], rc.snap.Transcript.TurnTokenHistory, 6, rc.cfg.IconMode, rc.cp.seq[cAccent]); if sw <= 0 { return false }; rc.buf = append(rc.buf, sp...); rc.segW += sw; return true
	case vCost: if st == nil || st.Cost == nil || st.Cost.TotalUSD < pick(rc.cfg.Thresholds.CostMinUSD > 0, rc.cfg.Thresholds.CostMinUSD, 0.005) { return false }; s := appUSD(rc.sb1[:0], st.Cost.TotalUSD); if rc.ic.Cost != "" && rc.ic.Cost != "$" { s = append(append(rc.sb2[:0], rc.ic.Cost...), s[1:]...) }; rc.fg(cOK, b2s(s)); return true
	case vSandbox: if st == nil || st.Sandbox == nil || !st.Sandbox.Enabled { return false }; rc.fg(cOK, b2s(rc.icPrefix(rc.ic.Sandbox, "Sandbox"))); return true
	case vConfigCounts: ec, cb := rc.snap.EnvCounts, rc.sb1[:0]; add := func(n int, l string) { if n > 0 { if len(cb) > 0 { cb = append(cb, "·"...) }; cb = append(append(strconv.AppendInt(cb, int64(n), 10), ' '), l...) } }; add(ec.Rules, "rules"); add(ec.MCPServers, "MCPs"); add(ec.Skills, "skills"); add(ec.Hooks, "hooks"); if len(cb) == 0 { return false }; rc.dm(b2s(cb)); return true
	case vDuration: if rc.snap.Transcript.DurationSeconds < 1 { return false }; b := rc.sb1[:0]; if rc.ic.Timer != "" { b = append(append(b, rc.ic.Timer...), ' ') }; rc.dm(b2s(appDur(b, rc.snap.Transcript.DurationSeconds, ""))); return true
	case vActiveTool:
		if len(rc.snap.Transcript.ActiveTools) == 0 { return false }; t0 := rc.snap.Transcript.ActiveTools[0]; b := rc.icPrefix(rc.ic.ToolRunning, t0.Name)
		if tgt := t0.Target; tgt != "" { if i := strings.LastIndexByte(tgt, '/'); i >= 0 && i+1 < len(tgt) { tgt = tgt[i+1:] }; b = append(append(b, ' '), truncTo(rc.sb3[:0], tgt, 18)...); if t0.Line > 0 { b = strconv.AppendInt(append(b, ':'), int64(t0.Line), 10) } }
		rc.pill(lRef(lPillTools), b2s(b), cToolRun, uRef(uDrTools), strRef{}, lRef(lTipToolsAct)); return true
	case vToolCounts:
		tr := rc.snap.Transcript; if len(tr.ToolCounts) == 0 && len(tr.ToolErrors) == 0 { return false }; type kv struct { n string; c int }; var arr [16]kv; ls := arr[:0]; for k, v := range tr.ToolCounts { if v > 0 { ls = append(ls, kv{k, v}) } }
		for i := 1; i < len(ls); i++ { for j := i; j > 0 && (ls[j].c > ls[j-1].c || (ls[j].c == ls[j-1].c && ls[j].n < ls[j-1].n)); j-- { ls[j], ls[j-1] = ls[j-1], ls[j] } }
		ls = ls[:min(3, len(ls))]; errs := 0; for _, e := range tr.ToolErrors { errs += e }; if len(ls) == 0 && errs == 0 { return false }; b0, w0 := len(rc.buf), rc.segW
		for i, it := range ls { if i > 0 { rc.sp() }; if rc.ic.ToolDone != "" { rc.fg(cToolDone, rc.ic.ToolDone); rc.sp() }; rc.dm(b2s(strconv.AppendInt(append(append(rc.sb1[:0], it.n...), "×"...), int64(it.c), 10))) }
		if errs > 0 { if rc.segW > w0 { rc.sp() }; rc.fg(cToolErr, b2s(strconv.AppendInt(append(rc.icPrefix(rc.ic.ToolError, "err"), "×"...), int64(errs), 10))) }; rc.finishHit(b0, w0, lRef(lPillTools), cNone, uRef(uDrTools), strRef{}, lRef(lTipToolsDone)); return true
	case vClipboard:
		if rc.snap.Clipboard == nil || !rc.snap.Clipboard.HasImage { return false }; cb := rc.snap.Clipboard; b := rc.icPrefix(rc.ic.Clipboard, "Clip"); if cb.Bytes > 0 { b = appBytes(append(b, ' '), cb.Bytes) }
		rc.pill(lRef(lPillClip), b2s(b), cMedia, uRef(uDrMedia), strRef{}, lRef(lTipClip)); rc.sp(); rc.btn(lRef(lClipPrev), pick(rc.cfg.IconMode == core.IconModeASCII, "Z", "🔍"), cAccent, uRef(uClipPrev), strRef{}, lRef(lTipClipPrev)); rc.sp(); rc.btn(lRef(lClipOpt), rc.ic.CompactBolt, cWarn, uRef(uClipOpt), strRef{}, lRef(lTipClipOpt)); rc.sp(); rc.btn(lRef(lClipClr), rc.ic.CloseX, cCrit, uRef(uClipClr), strRef{}, lRef(lTipClipClr)); return true
	case vScreenshot: if rc.snap.RecentScreenshot == nil { return false }; rs := rc.snap.RecentScreenshot; rc.pill(lRef(lPillShot), b2s(rc.icPrefix(rc.ic.Screenshot, "Shot")), cMedia, uRef(uDrMedia), strRef{}, rc.put(rs.Name)); rc.sp(); rc.btn(lRef(lStageShot), "+Stage", cOK, rc.putActEsc("stage/add-screenshot?path=", rs.Path, true), strRef{}, lRef(lTipShot)); return true
	case vStaged:
		if len(rc.snap.StagedMedia) == 0 { return false }; prevIc, maxIn := pick(rc.cfg.IconMode == core.IconModeASCII, "Z", "🔍"), pick(rc.stage >= 2, 1, pick(rc.stage == 1, 2, 3))
		for i, it := range rc.snap.StagedMedia {
			if i >= maxIn { rc.sp(); rc.pill(lRef(lStageMore), b2s(strconv.AppendInt(append(rc.sb1[:0], '+'), int64(len(rc.snap.StagedMedia)-maxIn), 10)), cMuted, uRef(uDrMedia), strRef{}, lRef(lTipStageMore)); break }
			if i > 0 { rc.sp() }; idx := pick(it.Index > 0, it.Index, i+1); idxS := b2s(strconv.AppendInt(rc.sb2[:0], int64(idx), 10)); itemID := pick(it.ID != "", it.ID, idxS)
			lbl := append(append(append(append(rc.sb1[:0], '#'), idxS...), ' '), truncTo(rc.sb3[:0], it.Name, 12)...); vURI, rmURI := rc.putActEsc("media/viewer/", itemID, false), rc.putActEsc("stage/rm/", itemID, false)
			var itR, pvR strRef; if idx >= 1 && idx <= 9 { itR, pvR = lRef(lStageItem1+idx-1), lRef(lStagePrev1+idx-1) } else { itR, pvR = rc.put("stage.item.", idxS), rc.put("stage.preview.", idxS) }
			rc.dm("["); rc.pill(itR, b2s(lbl), cMedia, vURI, strRef{}, rc.put(it.Name)); rc.sp(); rc.pill(pvR, prevIc, cAccent, vURI, strRef{}, rc.put("Preview ", it.Name)); rc.sp(); rc.pill(rc.put("stage.rm.", itemID), rc.ic.CloseX, cCrit, rmURI, strRef{}, rc.put("Remove ", it.Name)); rc.dm("]")
		}
		if len(rc.snap.StagedMedia) > 1 { rc.sp(); rc.btn(lRef(lStageClr), b2s(append(append(rc.sb1[:0], rc.ic.CloseX...), "All"...)), cCrit, uRef(uStageClr), strRef{}, lRef(lTipStageClr)) }; return true
	case vToast:
		if rc.effectiveToastRenderMode() != "inline" { return false }; msg := strings.TrimSpace(rc.snap.UI.ToastMessage); if msg == "" || (rc.snap.UI.ToastExpiresAt != nil && !rc.snap.UI.ToastExpiresAt.After(rc.now)) { return false }
		rc.pill(lRef(lPillToast), b2s(rc.icPrefix(rc.ic.ToolDone, truncTo(rc.sb3[:0], msg, 24))), cOK, uRef(uToastClear), strRef{}, lRef(lTipToast)); rc.toastEmitted = true; return true
	case vPreset:
		pl := "Std"; switch rc.preset { case core.PresetZen: pl = "Zen"; case core.PresetCompact: pl = "Compact"; case core.PresetFull: pl = "Full" }
		b := rc.icPrefix(rc.ic.Preset, pl); if rc.ic.CaretDown != "" { b = append(append(b, ' '), rc.ic.CaretDown...) }; rc.btn(lRef(lCtrlPreset), b2s(b), cAccent, uRef(uPresetNext), uRef(uDrTheme), lRef(lTipPreset)); return true
	case vTheme: rc.btn(lRef(lCtrlTheme), pick(rc.ic.Theme != "", rc.ic.Theme, "Thm"), cEffort, uRef(uThemeNext), uRef(uDrTheme), rc.put("Cycle color theme (", rc.cp.p.Name, ")")); return true
	case vDashboard: rc.btn(lRef(lCtrlDash), pick(rc.ic.Dashboard != "", rc.ic.Dashboard, "≡"), cModel, uRef(uDashOpen), strRef{}, lRef(lTipDash)); return true
	}
	return false
}
