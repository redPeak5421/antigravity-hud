package render

import (
	"strconv"
	"strings"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/width"
)

func (rc *renderCtx) renderCustomLines(sepB []byte, sepW int) {
	for _, tmpl := range rc.cfg.Lines {
		clauses := splitTemplateClauses(tmpl)
		segStart := len(rc.segs)
		for _, cl := range clauses {
			rc.buildTemplateClause(cl)
		}
		if len(rc.segs) > segStart {
			rc.layoutRow(rc.segs[segStart:], sepB, sepW, false)
		}
	}
}

func splitTemplateClauses(tmpl string) []string {
	var out []string
	var cur strings.Builder
	inBrace := false
	for i := 0; i < len(tmpl); {
		ch := tmpl[i]
		if ch == '{' {
			inBrace = true
			cur.WriteByte(ch)
			i++
			continue
		}
		if ch == '}' {
			inBrace = false
			cur.WriteByte(ch)
			i++
			continue
		}
		if !inBrace && ch == '|' {
			out = append(out, cur.String())
			cur.Reset()
			i++
			continue
		}
		if !inBrace && strings.HasPrefix(tmpl[i:], "│") {
			out = append(out, cur.String())
			cur.Reset()
			i += len("│")
			continue
		}
		cur.WriteByte(ch)
		i++
	}
	out = append(out, cur.String())
	return out
}

type tmplTok struct {
	isVar bool
	text  string
}

func parseClauseTokens(clause string) ([]tmplTok, bool) {
	var toks []tmplTok
	hasVar := false
	for i := 0; i < len(clause); {
		open := strings.IndexByte(clause[i:], '{')
		if open < 0 {
			if rem := clause[i:]; rem != "" {
				toks = append(toks, tmplTok{isVar: false, text: rem})
			}
			break
		}
		if open > 0 {
			toks = append(toks, tmplTok{isVar: false, text: clause[i : i+open]})
		}
		closeIdx := strings.IndexByte(clause[i+open+1:], '}')
		if closeIdx < 0 {
			toks = append(toks, tmplTok{isVar: false, text: clause[i+open:]})
			break
		}
		name := normalizeVarName(clause[i+open+1 : i+open+1+closeIdx])
		if name != "" {
			toks = append(toks, tmplTok{isVar: true, text: name})
			hasVar = true
		}
		i += open + 1 + closeIdx + 1
	}
	return toks, hasVar
}

func normalizeVarName(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "-", "_")
}

func (rc *renderCtx) buildTemplateClause(clause string) {
	trimmed := strings.TrimSpace(clause)
	if trimmed == "" {
		return
	}
	toks, hasVar := parseClauseTokens(trimmed)
	if !hasVar {
		rc.begin()
		rc.dm(trimmed)
		rc.endSeg(elEnv, 4, 0)
		return
	}
	rc.begin()
	varProduced := false
	pendingSpace := false
	for _, tk := range toks {
		if !tk.isVar {
			lt := strings.TrimSpace(tk.text)
			if lt == "" {
				if rc.segW > 0 {
					pendingSpace = true
				}
				continue
			}
			if pendingSpace || (rc.segW > 0 && strings.HasPrefix(tk.text, " ")) {
				rc.spIf()
			}
			rc.dm(lt)
			pendingSpace = strings.HasSuffix(tk.text, " ")
			continue
		}
		b0, sp0, br0, w0 := len(rc.buf), len(rc.spans), len(rc.bars), rc.segW
		if pendingSpace && rc.segW > 0 {
			rc.sp()
		}
		wBefore := rc.segW
		ok := rc.emitVarInline(tk.text)
		if !ok || rc.segW == wBefore {
			rc.buf, rc.spans, rc.bars, rc.segW = rc.buf[:b0], rc.spans[:sp0], rc.bars[:br0], w0
			continue
		}
		varProduced = true
		pendingSpace = false
	}
	if !varProduced {
		rc.buf, rc.spans, rc.bars, rc.segW = rc.buf[:rc.seg0], rc.spans[:rc.sp0], rc.bars[:rc.bar0], 0
		return
	}
	rc.endSeg(elEnv, 1, 0)
}

func (rc *renderCtx) emitVarAsElement(el string) {
	name := normalizeVarName(strings.Trim(el, "{}"))
	if name == "" {
		return
	}
	rc.begin()
	if !rc.emitVarInline(name) || rc.segW == 0 {
		rc.buf, rc.spans, rc.bars, rc.segW = rc.buf[:rc.seg0], rc.spans[:rc.sp0], rc.bars[:rc.bar0], 0
		return
	}
	rc.endSeg(rc.varElementKind(name), 2, rc.rowFor(rc.varElementKind(name)))
}

func (rc *renderCtx) varElementKind(name string) int32 {
	switch name {
	case "model", "model_name", "effort", "provider", "mode", "cycle_mode", "vim":
		return elModel
	case "project", "dir", "cwd", "session", "title":
		return elProject
	case "git", "git_branch", "git_ahead_behind", "git_diff", "git_stats", "git_files", "git_stash", "undo", "checkpoint":
		return elGit
	case "context", "context_bar", "context_pct", "context_tokens", "context_remaining", "token_breakdown", "cache", "forecast", "compact_eta":
		return elContext
	case "quota", "usage", "plan", "plan_tier", "quota_bar", "usage_bar", "quota_gem", "gemini_quota", "quota_3p", "claude_quota", "credits", "pace", "quota_pace", "banked_resets":
		return elQuota
	case "speed", "tok_rate", "tps", "sparkline", "cost":
		return elSpeed
	case "tools", "active_tool", "tool_counts":
		return elTools
	case "agents", "swarm":
		return elAgents
	case "todos", "steps":
		return elTodos
	case "media", "clipboard", "screenshot", "staged", "attachments":
		return elMedia
	case "stash":
		return elStash
	case "ports":
		return elPorts
	case "controls", "toast", "preset", "theme", "dashboard":
		return elControls
	default:
		return elEnv
	}
}

func (rc *renderCtx) appendCompositeSegment(fn func()) bool {
	sCount := len(rc.segs)
	saveSeg0, saveSp0, saveBar0, saveW := rc.seg0, rc.sp0, rc.bar0, rc.segW
	baseW := rc.segW
	fn()
	if len(rc.segs) <= sCount {
		rc.seg0, rc.sp0, rc.bar0, rc.segW = saveSeg0, saveSp0, saveBar0, saveW
		return false
	}
	// Multiple segments may be emitted (e.g., wMedia emits clip/shot/staged). Merge them into the current clause!
	newSegs := append([]segment(nil), rc.segs[sCount:]...)
	rc.segs = rc.segs[:sCount]
	// Because begin() reset rc.segW=0 while keeping rc.buf appending at the end, we only need to fix span/bar relX and splice spaces between sub-segments if multiple were produced.
	if len(newSegs) == 1 {
		sg := newSegs[0]
		for i := sg.s0; i < sg.s1; i++ {
			rc.spans[i].relX += int32(baseW)
		}
		for i := sg.b0; i < sg.b1; i++ {
			rc.bars[i].relX += int32(baseW)
		}
		rc.seg0, rc.sp0, rc.bar0, rc.segW = saveSeg0, saveSp0, saveBar0, baseW+int(sg.w)
		return sg.w > 0
	}
	// Re-pack multiple segments with spaces between them
	var tmpBuf []byte
	var tmpSpans []spanRef
	var tmpBars []barRef
	curRel := baseW
	bufBase := newSegs[0].start
	spBase := newSegs[0].s0
	barBase := newSegs[0].b0
	for idx, sg := range newSegs {
		if idx > 0 {
			tmpBuf = append(tmpBuf, ' ')
			curRel++
		}
		tmpBuf = append(tmpBuf, rc.buf[sg.start:sg.end]...)
		for i := sg.s0; i < sg.s1; i++ {
			sp := rc.spans[i]
			sp.relX += int32(curRel)
			tmpSpans = append(tmpSpans, sp)
		}
		for i := sg.b0; i < sg.b1; i++ {
			br := rc.bars[i]
			br.relX += int32(curRel)
			tmpBars = append(tmpBars, br)
		}
		curRel += int(sg.w)
	}
	rc.buf = append(rc.buf[:bufBase], tmpBuf...)
	rc.spans = append(rc.spans[:spBase], tmpSpans...)
	rc.bars = append(rc.bars[:barBase], tmpBars...)
	rc.seg0, rc.sp0, rc.bar0, rc.segW = saveSeg0, saveSp0, saveBar0, curRel
	return curRel > baseW
}

func (rc *renderCtx) contextStats() (usedPct float64, usedTok, maxTok int, cur *core.StatusLineCurrentUsage) {
	maxTok = 200_000
	if rc.snap.Status != nil && rc.snap.Status.ContextWindow != nil {
		cw := rc.snap.Status.ContextWindow
		if cw.ContextWindowSize > 0 {
			maxTok = cw.ContextWindowSize
		}
		cur = cw.CurrentUsage
		if cur != nil && cur.InputTokens+cur.CacheReadInputTokens+cur.CacheCreationInputTokens+cur.OutputTokens > 0 {
			usedTok = cur.InputTokens + cur.CacheReadInputTokens + cur.CacheCreationInputTokens + cur.OutputTokens
		} else {
			usedTok = cw.TotalInputTokens + cw.TotalOutputTokens
		}
		if cw.UsedPercentage != nil {
			usedPct = *cw.UsedPercentage
			if usedTok == 0 && maxTok > 0 && usedPct > 0 {
				usedTok = int((usedPct / 100) * float64(maxTok))
			}
		} else if maxTok > 0 && usedTok > 0 {
			usedPct = float64(usedTok) / float64(maxTok) * 100
		}
	}
	usedPct = max(0.0, min(100.0, usedPct))
	return
}

func (rc *renderCtx) emitVarInline(name string) bool {
	switch name {
	// Composite group variables
	case "model":
		return rc.appendCompositeSegment(rc.wModel)
	case "project", "dir", "cwd":
		return rc.appendCompositeSegment(rc.wProject)
	case "git":
		return rc.appendCompositeSegment(rc.wGit)
	case "context":
		return rc.appendCompositeSegment(rc.wContext)
	case "quota", "usage":
		return rc.appendCompositeSegment(rc.wQuota)
	case "speed":
		return rc.appendCompositeSegment(rc.wSpeed)
	case "environment", "env":
		return rc.appendCompositeSegment(rc.wEnv)
	case "tools":
		return rc.appendCompositeSegment(rc.wTools)
	case "agents", "swarm":
		return rc.appendCompositeSegment(rc.wAgents)
	case "todos", "steps":
		return rc.appendCompositeSegment(rc.wTodos)
	case "media":
		return rc.appendCompositeSegment(rc.wMedia)
	case "stash":
		return rc.appendCompositeSegment(rc.wStash)
	case "ports":
		return rc.appendCompositeSegment(rc.wPorts)
	case "controls":
		return rc.appendCompositeSegment(rc.wControls)

	// Atomic Model & Mode variables
	case "model_name":
		raw, id := "Antigravity", "antigravity"
		if rc.snap.Status != nil && rc.snap.Status.Model != nil {
			m := rc.snap.Status.Model
			if n := strings.TrimSpace(m.DisplayName); n != "" { raw = n } else if i := strings.TrimSpace(m.ID); i != "" { raw = i }
			if i := strings.TrimSpace(m.ID); i != "" { id = i }
		}
		mode := pick(rc.stage >= 2, "short", pick(rc.stage == 1 && rc.cfg.Display.ModelFormat == "full", "compact", rc.cfg.Display.ModelFormat))
		mIc := pick(rc.snap.Status != nil && rc.snap.Status.IsActiveTurn(), rc.ic.ToolRunning, rc.ic.Model)
		b := rc.sb1[:0]; if mIc != "" { b = append(append(b, mIc...), ' ') }; b = append(b, rc.fmtModel(raw, mode)...)
		rc.pill(lRef(lPillModel), b2s(b), cModel, uRef(uDrTheme), rc.putCopy(id), rc.put("Model: ", raw, " (", id, ")"))
		return true
	case "effort":
		if rc.snap.Status == nil || rc.snap.Status.Model == nil { return false }
		eff := strings.TrimSpace(rc.snap.Status.Model.Effort); if eff == "" { return false }
		var e string
		switch strings.ToLower(eff) {
		case "low": e = "Low"
		case "medium", "med": e = "Med"
		case "high": e = "High"
		case "xhigh": e = "XHigh"
		case "max": e = "Max"
		default: e = eff
		}
		rc.fg(cEffort, "["+e+"]")
		return true
	case "provider":
		if rc.snap.Status == nil { return false }
		p := strings.TrimSpace(rc.snap.Status.Product)
		if p == "" || strings.EqualFold(p, "antigravity") { return false }
		rc.dm("(" + p + ")")
		return true
	case "mode", "cycle_mode":
		if rc.snap.Status == nil { return false }
		if rc.snap.Status.ToolConfirmationPending {
			rc.pill(lRef(lPillConfirm), strings.TrimSpace(rc.ic.Warning+" Confirm"), cCrit, uRef(uDrTools), strRef{}, lRef(lTipConfirm))
			return true
		}
		var cm string
		switch strings.ToLower(strings.TrimSpace(rc.snap.Status.CycleMode)) {
		case core.CycleModePlan: cm = "Plan"
		case core.CycleModeAuto: cm = "Auto"
		case core.CycleModeAcceptEdits: cm = "Accept"
		}
		if cm == "" { return false }
		rc.fg(cEffort, "["+cm+"]")
		return true
	case "vim":
		if rc.snap.Status == nil || rc.snap.Status.Vim == nil || strings.TrimSpace(rc.snap.Status.Vim.Mode) == "" { return false }
		rc.dm("[" + strings.ToUpper(strings.TrimSpace(rc.snap.Status.Vim.Mode)) + "]")
		return true

	// Atomic Workspace & Git variables
	case "session", "title":
		if rc.snap.Status == nil { return false }
		t := strings.TrimSpace(rc.snap.Status.ConversationTitle); if t == "" { return false }
		rc.dm(`"` + truncTo(rc.sb3[:0], t, 24) + `"`)
		return true
	case "git_branch":
		g := rc.snap.Git; br, dirty := strings.TrimSpace(g.Branch), g.Dirty
		if br == "" && rc.snap.Status != nil && rc.snap.Status.VCS != nil { br, dirty = strings.TrimSpace(rc.snap.Status.VCS.Branch), dirty || rc.snap.Status.VCS.Dirty }
		if br == "" { return false }
		disp := truncTo(rc.sb3[:0], br, pick(rc.stage == 0, 22, pick(rc.stage == 1, 16, 10)))
		b0, w0 := len(rc.buf), rc.segW
		if rc.cfg.Git.UseIcon && rc.ic.Git != "" { rc.fg(cGitBr, rc.ic.Git); if rc.cfg.IconMode != core.IconModeASCII { rc.sp() } }
		if g.IsWorktree && rc.cfg.Git.ShowWorktree { rc.fg(cAccent, rc.ic.Worktree+" ") }
		rc.fg(cGitBr, disp); if dirty { rc.fg(cGitDirty, "*") }
		rc.finishHit(b0, w0, lRef(lPillGit), cGitBr, uRef(uDrGit), rc.putCopy(br), rc.put("Branch ", br))
		return true
	case "git_ahead_behind":
		g := rc.snap.Git; if g.Ahead <= 0 && g.Behind <= 0 { return false }
		if g.Ahead > 0 { rc.fg(cOK, rc.ic.Ahead+strconv.Itoa(g.Ahead)) }
		if g.Behind > 0 { if g.Ahead > 0 { rc.sp() }; rc.fg(cWarn, rc.ic.Behind+strconv.Itoa(g.Behind)) }
		return true
	case "git_diff", "git_stats":
		g := rc.snap.Git; if g.AddedLines <= 0 && g.DeletedLines <= 0 { return false }
		rc.fg(cGitAdd, "+"+strconv.Itoa(g.AddedLines)); rc.dm("/"); rc.fg(cGitDel, "-"+strconv.Itoa(g.DeletedLines))
		return true
	case "git_files":
		g := rc.snap.Git; if g.ChangedFiles <= 0 { return false }
		rc.dm("(" + strconv.Itoa(g.ChangedFiles) + "f " + rc.ic.CaretDown + ")")
		return true
	case "git_stash":
		if rc.snap.Git.StashCount <= 0 { return false }
		rc.dm("{stash:" + strconv.Itoa(rc.snap.Git.StashCount) + "}")
		return true
	case "undo", "checkpoint":
		if len(rc.snap.Checkpoints) == 0 { return false }
		lt := rc.snap.Checkpoints[len(rc.snap.Checkpoints)-1]; ts := strconv.Itoa(lt.Turn)
		lbl := pick(rc.cfg.IconMode == core.IconModeASCII || rc.ic.Checkpoint == "", "Undo", rc.ic.Checkpoint+" Undo")
		rc.btn(lRef(lChkUndo), lbl, cAccent, rc.putAct("checkpoint/undo/", ts), uRef(uDrChk), rc.put("Undo to Checkpoint #", ts, " (", lt.CommitSHA, ")"))
		return true

	// Atomic Context variables
	case "context_bar":
		usedPct, usedTok, maxTok, _ := rc.contextStats(); ci := rc.ctxCol(usedPct)
		bw := pick(rc.cfg.Display.BarWidth > 0, rc.cfg.Display.BarWidth, 8)
		cells := min(bw, pick(rc.stage == 1, 16, pick(rc.stage == 2, 8, 40)))
		t0 := int32(len(rc.meta)); rc.meta = append(strconv.AppendInt(append(strconv.AppendInt(append(strconv.AppendFloat(append(rc.meta, "Context "...), usedPct, 'f', 1, 64), "% ("...), int64(usedTok), 10), " / "...), int64(maxTok), 10), " tokens)"...); tip := strRef{t0, int32(len(rc.meta))}
		b0, w0 := len(rc.buf), rc.segW
		if rc.ic.Context != "" { rc.fg(ci, rc.ic.Context); rc.sp() }
		rc.emitBar(usedPct, cells, rc.cfg.Display.BarStyle, rc.cp.seq[ci], rc.cp.dim, lRef(lPillCtx), uRef(uDrCtx), rc.putCopy(b2s(rc.meta[t0:tip.e])), tip)
		rc.finishHit(b0, w0, lRef(lPillCtx), ci, uRef(uDrCtx), rc.putCopy(b2s(rc.meta[t0:tip.e])), tip)
		return true
	case "context_pct":
		usedPct, _, _, _ := rc.contextStats(); ci := rc.ctxCol(usedPct)
		rc.pill(lRef(lPillCtx), strconv.FormatFloat(usedPct, 'f', 0, 64)+"%", ci, uRef(uDrCtx), strRef{}, strRef{})
		return true
	case "context_tokens":
		_, usedTok, maxTok, _ := rc.contextStats()
		rc.dm(FormatTokens(usedTok) + "/" + FormatTokens(maxTok))
		return true
	case "context_remaining":
		usedPct, _, _, _ := rc.contextStats(); ci := rc.ctxCol(usedPct)
		rc.fg(ci, strconv.FormatFloat(max(0.0, 100-usedPct), 'f', 0, 64)+"% left")
		return true
	case "token_breakdown", "cache":
		_, _, _, cur := rc.contextStats(); if cur == nil { return false }
		hit := 0; if den := cur.InputTokens + cur.CacheReadInputTokens + cur.CacheCreationInputTokens; den > 0 { hit = (cur.CacheReadInputTokens * 100) / den }
		rc.dm("In:" + FormatTokens(cur.InputTokens) + "·Cache:" + FormatTokens(cur.CacheReadInputTokens) + "(" + strconv.Itoa(hit) + "%)·Out:" + FormatTokens(cur.OutputTokens))
		return true
	case "forecast", "compact_eta":
		usedPct, _, _, _ := rc.contextStats()
		crit, comp := pick(rc.cfg.Thresholds.ContextCritical > 0, rc.cfg.Thresholds.ContextCritical, 90.0), pick(rc.cfg.Thresholds.ContextCompactSoon > 0, rc.cfg.Thresholds.ContextCompactSoon, 80.0)
		switch {
		case usedPct >= crit: rc.bd(cCrit, "["+rc.ic.Warning+" /compact]"); return true
		case usedPct >= comp: rc.fg(cCompSoon, "["+rc.ic.CompactBolt+" compact soon]"); return true
		case rc.snap.Transcript.EstTurnsToCompact > 0: rc.dm("~" + strconv.Itoa(rc.snap.Transcript.EstTurnsToCompact) + "t"); return true
		default: return false
		}

	// Atomic Quota / Usage & Plan variables
	case "plan", "plan_tier":
		if !rc.ensureQuota() || rc.qa.PlanLabel == "" { return false }
		rc.dm("[" + rc.qa.PlanLabel + "]")
		return true
	case "quota_bar", "usage_bar":
		if !rc.ensureQuota() || len(rc.qa.Groups) == 0 { return false }
		bw := rc.qa.Groups[0].BindingWindow(); if bw == nil { return false }
		qci := rc.quotaCol(bw.Pct); qCells, qStyle := rc.quotaBarSpec()
		t0 := int32(len(rc.meta)); rc.meta = rc.qa.appendSummary(rc.meta); tip := strRef{t0, int32(len(rc.meta))}; copyR := rc.putCopy(b2s(rc.meta[t0:tip.e]))
		b0, w0 := len(rc.buf), rc.segW
		if rc.ic.Quota != "" { rc.fg(qci, rc.ic.Quota); rc.sp() }
		rc.emitBar(bw.Pct, qCells, qStyle, rc.cp.seq[qci], rc.cp.dim, lRef(lPillQuota), uRef(uDrQuota), copyR, tip)
		rc.finishHit(b0, w0, lRef(lPillQuota), qci, uRef(uDrQuota), copyR, tip)
		return true
	case "quota_gem", "gemini_quota", "quota_3p", "claude_quota":
		if !rc.ensureQuota() { return false }
		wantID := pick(name == "quota_3p" || name == "claude_quota", "3p", "gemini")
		var grp *QuotaGroup
		for i := range rc.qa.Groups { if rc.qa.Groups[i].ID == wantID && rc.qa.Groups[i].HasData() { grp = &rc.qa.Groups[i]; break } }
		if grp == nil { return false }
		bw := grp.BindingWindow(); bp := 100.0; if bw != nil { bp = bw.Pct }
		qci := rc.quotaCol(bp); qCells, qStyle := rc.quotaBarSpec(); disp := rc.cfg.Display.QuotaDisplay; if disp == "" || disp == "bar-only" { disp = "summary" }
		t0 := int32(len(rc.meta)); rc.meta = rc.qa.appendSummary(rc.meta); tip := strRef{t0, int32(len(rc.meta))}; copyR := rc.putCopy(b2s(rc.meta[t0:tip.e]))
		b0, w0 := len(rc.buf), rc.segW
		if grp.ShortLabel != "" { rc.buf = append(appSeqWrap(rc.buf, pick(grp.Active, rc.cp.seq[cModel], rc.cp.dim), grp.ShortLabel), ' '); rc.segW += len(grp.ShortLabel) + 1 }
		n := 0
		if grp.FiveHour != nil { rc.writeQuotaWindow("5h", grp.FiveHour, true, rc.cfg.Display.ShowResetTimer, disp, qCells, qStyle, copyR, tip); n++ }
		if grp.Weekly != nil { if n > 0 { rc.sp() }; rc.writeQuotaWindow("week", grp.Weekly, true, rc.cfg.Display.ShowResetTimer, disp, qCells, qStyle, copyR, tip); n++ }
		if n == 0 { if eb := grp.BindingWindow(); eb != nil { rc.writeQuotaWindow(eb.Label, eb, true, rc.cfg.Display.ShowResetTimer, disp, qCells, qStyle, copyR, tip) } }
		rc.finishHit(b0, w0, lRef(lPillQuota), qci, uRef(uDrQuota), copyR, tip)
		return true
	case "credits":
		if !rc.ensureQuota() || rc.qa.CreditsRemaining == nil { return false }
		rc.fg(cAccent, "Cr:"+strconv.FormatInt(*rc.qa.CreditsRemaining, 10))
		return true
	case "pace", "quota_pace":
		if !rc.ensureQuota() || len(rc.qa.Groups) == 0 { return false }
		bw := rc.qa.Groups[0].BindingWindow(); if bw == nil { return false }
		rc.fg(pick(bw.PaceSafe, cOK, cWarn), pick(bw.PaceSafe, rc.ic.PaceSafe, rc.ic.PaceFast))
		return true
	case "banked_resets":
		if !rc.ensureQuota() || rc.qa.BankedResets <= 0 { return false }
		rc.dm("+" + strconv.Itoa(rc.qa.BankedResets) + rc.ic.Reset)
		return true

	// Atomic Velocity, Cost & Env variables
	case "tok_rate", "tps":
		if rc.snap.Transcript.TokPerSec < 0.5 { return false }
		s := strconv.FormatFloat(rc.snap.Transcript.TokPerSec, 'f', 0, 64) + " tok/s"
		if rc.ic.Speed != "" { s = rc.ic.Speed + " " + s }
		rc.fg(cAccent, s)
		return true
	case "sparkline":
		if len(rc.snap.Transcript.TurnTokenHistory) < 2 { return false }
		sp, sw := appSparkSeq(rc.sb2[:0], rc.snap.Transcript.TurnTokenHistory, 6, rc.cfg.IconMode, rc.cp.seq[cAccent])
		if sw <= 0 { return false }
		rc.buf = append(rc.buf, sp...); rc.segW += sw
		return true
	case "cost":
		if rc.snap.Status == nil || rc.snap.Status.Cost == nil || rc.snap.Status.Cost.TotalUSD < pick(rc.cfg.Thresholds.CostMinUSD > 0, rc.cfg.Thresholds.CostMinUSD, 0.005) { return false }
		s := FormatUSD(rc.snap.Status.Cost.TotalUSD)
		if rc.ic.Cost != "" && rc.ic.Cost != "$" { s = rc.ic.Cost + s[1:] }
		rc.fg(cOK, s)
		return true
	case "sandbox":
		if rc.snap.Status == nil || rc.snap.Status.Sandbox == nil || !rc.snap.Status.Sandbox.Enabled { return false }
		rc.fg(cOK, strings.TrimSpace(rc.ic.Sandbox+" Sandbox"))
		return true
	case "config_counts", "customizations":
		ec := rc.snap.EnvCounts; var parts []string
		if ec.Rules > 0 { parts = append(parts, strconv.Itoa(ec.Rules)+" rules") }
		if ec.MCPServers > 0 { parts = append(parts, strconv.Itoa(ec.MCPServers)+" MCPs") }
		if ec.Skills > 0 { parts = append(parts, strconv.Itoa(ec.Skills)+" skills") }
		if ec.Hooks > 0 { parts = append(parts, strconv.Itoa(ec.Hooks)+" hooks") }
		if len(parts) == 0 { return false }
		rc.dm(strings.Join(parts, "·"))
		return true
	case "duration", "timer":
		if rc.snap.Transcript.DurationSeconds < 1 { return false }
		s := FormatDuration(rc.snap.Transcript.DurationSeconds)
		if rc.ic.Timer != "" { s = rc.ic.Timer + " " + s }
		rc.dm(s)
		return true

	// Atomic Tools, Media & Controls variables
	case "active_tool":
		tr := rc.snap.Transcript; if len(tr.ActiveTools) == 0 { return false }
		t0 := tr.ActiveTools[0]; s := t0.Name; if rc.ic.ToolRunning != "" { s = rc.ic.ToolRunning + " " + s }
		if tgt := t0.Target; tgt != "" { if i := strings.LastIndexByte(tgt, '/'); i >= 0 && i+1 < len(tgt) { tgt = tgt[i+1:] }; s += " " + truncTo(rc.sb3[:0], tgt, 18); if t0.Line > 0 { s += ":" + strconv.Itoa(t0.Line) } }
		rc.pill(lRef(lPillTools), s, cToolRun, uRef(uDrTools), strRef{}, lRef(lTipToolsAct))
		return true
	case "tool_counts":
		tr := rc.snap.Transcript; if len(tr.ToolCounts) == 0 && len(tr.ToolErrors) == 0 { return false }
		type kv struct { n string; c int }; var ls []kv
		for k, v := range tr.ToolCounts { if v > 0 { ls = append(ls, kv{k, v}) } }
		for i := 1; i < len(ls); i++ { for j := i; j > 0 && (ls[j].c > ls[j-1].c || (ls[j].c == ls[j-1].c && ls[j].n < ls[j-1].n)); j-- { ls[j], ls[j-1] = ls[j-1], ls[j] } }
		ls = ls[:min(3, len(ls))]; errs := 0; for _, e := range tr.ToolErrors { errs += e }
		if len(ls) == 0 && errs == 0 { return false }
		b0, w0 := len(rc.buf), rc.segW
		for i, it := range ls { if i > 0 { rc.sp() }; if rc.ic.ToolDone != "" { rc.fg(cToolDone, rc.ic.ToolDone); rc.sp() }; rc.dm(it.n + "×" + strconv.Itoa(it.c)) }
		if errs > 0 { if rc.segW > w0 { rc.sp() }; rc.fg(cToolErr, strings.TrimSpace(rc.ic.ToolError+" err×"+strconv.Itoa(errs))) }
		rc.finishHit(b0, w0, lRef(lPillTools), cNone, uRef(uDrTools), strRef{}, lRef(lTipToolsDone))
		return true
	case "clipboard":
		if rc.snap.Clipboard == nil || !rc.snap.Clipboard.HasImage { return false }
		cb := rc.snap.Clipboard; lbl := strings.TrimSpace(rc.ic.Clipboard + " Clip")
		if cb.Bytes > 0 { lbl += " " + FormatBytes(cb.Bytes) }
		prevIc := pick(rc.cfg.IconMode == core.IconModeASCII, "Z", "🔍")
		rc.pill(lRef(lPillClip), lbl, cMedia, uRef(uDrMedia), strRef{}, lRef(lTipClip)); rc.sp(); rc.btn(lRef(lClipPrev), prevIc, cAccent, uRef(uClipPrev), strRef{}, lRef(lTipClipPrev)); rc.sp(); rc.btn(lRef(lClipOpt), rc.ic.CompactBolt, cWarn, uRef(uClipOpt), strRef{}, lRef(lTipClipOpt)); rc.sp(); rc.btn(lRef(lClipClr), rc.ic.CloseX, cCrit, uRef(uClipClr), strRef{}, lRef(lTipClipClr))
		return true
	case "screenshot":
		if rc.snap.RecentScreenshot == nil { return false }
		rs := rc.snap.RecentScreenshot
		rc.pill(lRef(lPillShot), strings.TrimSpace(rc.ic.Screenshot+" Shot"), cMedia, uRef(uDrMedia), strRef{}, rc.put(rs.Name)); rc.sp(); rc.btn(lRef(lStageShot), "+Stage", cOK, rc.putActEsc("stage/add-screenshot?path=", rs.Path, true), strRef{}, lRef(lTipShot))
		return true
	case "staged", "attachments":
		if len(rc.snap.StagedMedia) == 0 { return false }
		prevIc := pick(rc.cfg.IconMode == core.IconModeASCII, "Z", "🔍"); maxIn := pick(rc.stage >= 2, 1, pick(rc.stage == 1, 2, 3))
		for i, it := range rc.snap.StagedMedia {
			if i >= maxIn { rc.sp(); rc.pill(lRef(lStageMore), "+"+strconv.Itoa(len(rc.snap.StagedMedia)-maxIn), cMuted, uRef(uDrMedia), strRef{}, lRef(lTipStageMore)); break }
			if i > 0 { rc.sp() }
			idx := pick(it.Index > 0, it.Index, i+1); idxS := strconv.Itoa(idx); itemID := pick(it.ID != "", it.ID, idxS)
			lbl := "#" + idxS + " " + width.Truncate(it.Name, 12, "…")
			vURI, rmURI := rc.putActEsc("media/viewer/", itemID, false), rc.putActEsc("stage/rm/", itemID, false)
			rc.dm("["); rc.pill(rc.put("stage.item.", idxS), lbl, cMedia, vURI, strRef{}, rc.put(it.Name)); rc.sp(); rc.pill(rc.put("stage.preview.", idxS), prevIc, cAccent, vURI, strRef{}, rc.put("Preview ", it.Name)); rc.sp(); rc.pill(rc.put("stage.rm.", itemID), rc.ic.CloseX, cCrit, rmURI, strRef{}, rc.put("Remove ", it.Name)); rc.dm("]")
		}
		if len(rc.snap.StagedMedia) > 1 { rc.sp(); rc.btn(lRef(lStageClr), rc.ic.CloseX+"All", cCrit, uRef(uStageClr), strRef{}, lRef(lTipStageClr)) }
		return true
	case "toast":
		if !rc.cfg.Display.ShowToast { return false }
		msg := strings.TrimSpace(rc.snap.UI.ToastMessage)
		if msg == "" || (rc.snap.UI.ToastExpiresAt != nil && !rc.snap.UI.ToastExpiresAt.After(rc.now)) { return false }
		lbl := strings.TrimSpace(rc.ic.ToolDone + " " + truncTo(rc.sb3[:0], msg, 24))
		rc.pill(lRef(lPillToast), lbl, cOK, uRef(uToastClear), strRef{}, lRef(lTipToast))
		return true
	case "preset":
		pl := "Std"; switch rc.preset { case core.PresetZen: pl = "Zen"; case core.PresetCompact: pl = "Compact"; case core.PresetFull: pl = "Full" }
		lbl := strings.TrimSpace(rc.ic.Preset + " " + pl + " " + rc.ic.CaretDown)
		rc.btn(lRef(lCtrlPreset), lbl, cAccent, uRef(uPresetNext), uRef(uDrTheme), lRef(lTipPreset))
		return true
	case "theme":
		lbl := pick(rc.ic.Theme != "", rc.ic.Theme, "Thm")
		rc.btn(lRef(lCtrlTheme), lbl, cEffort, uRef(uThemeNext), uRef(uDrTheme), rc.put("Cycle color theme (", rc.cp.p.Name, ")"))
		return true
	case "dashboard":
		lbl := pick(rc.ic.Dashboard != "", rc.ic.Dashboard, "≡")
		rc.btn(lRef(lCtrlDash), lbl, cModel, uRef(uDashOpen), strRef{}, lRef(lTipDash))
		return true
	}
	return false
}
