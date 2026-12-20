package render

import (
	"strconv"; "strings"
	"github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/i18n"; "github.com/redpeak5421/antigravity-hud/internal/width"
)

type hdrBtn struct { id, act, tip strRef; lbl string; ci int }
type drawerCtx struct { rc *renderCtx; cat *i18n.Catalog; li, w int; active core.DrawerKind; closeU strRef }

func RenderDrawer(snap *core.HudSnapshot, drawer core.DrawerKind, targetWidth int) core.RenderOutput {
	if snap == nil { snap = &core.HudSnapshot{Config: core.DefaultConfig()} }; effW := max(20, pick(targetWidth > 0, targetWidth, resolveWidth(snap))); if drawer == "" || drawer == core.DrawerNone || !drawer.IsValid() { return core.RenderOutput{Width: effW} }
	rc := acquireCtx(snap, effW); defer rc.release(); lang := rc.cfg.Language; if strings.TrimSpace(snap.Config.Language) == "" && strings.TrimSpace(snap.UI.ActiveLanguage) != "" { lang = core.NormalizeLanguage(snap.UI.ActiveLanguage) }
	li := max(0, langIdx(core.NormalizeLanguage(lang))); db := drawerCtx{rc: rc, cat: &catCache[li], li: li, w: effW, active: drawer, closeU: uRef(uDrClose)}
	switch drawer { case core.DrawerQuota: db.dQuota(); case core.DrawerContext: db.dContext(); case core.DrawerMedia: db.dMedia(); case core.DrawerGit: db.dGit(); case core.DrawerAgents: db.dAgents(); case core.DrawerTools: db.dTools(); case core.DrawerCheckpoints: db.dCheckpoints(); case core.DrawerTheme: db.dTheme() }; return rc.materialize()
}
func (db *drawerCtx) appPadCell(dst []byte, s string, cols int) []byte { tr := truncTo(db.rc.sb3[:0], s, cols); dst = append(dst, tr...); if p := cols - visW(tr); p > 0 { dst = appRep(dst, repSpc, 1, p) }; return dst }
func (db *drawerCtx) pushLine(b []byte) { rc := db.rc; if len(rc.lines) > 0 { rc.lineBuf = append(rc.lineBuf, '\n') }; s := int32(len(rc.lineBuf)); rc.lineBuf = append(rc.lineBuf, b...); rc.lines = append(rc.lines, lineRef{s: s, e: int32(len(rc.lineBuf))}) }
func (db *drawerCtx) appBoxH(dst []byte, n int) []byte { if n <= 0 { return dst }; h := db.rc.sb2[:0]; if db.rc.ic.BoxH == "─" { h = appRep(h, repBoxH, 3, n) } else { h = appRep(h, repDsh, 1, n) }; return appSeqWrap(dst, db.rc.cp.dim, b2s(h)) }
func (db *drawerCtx) emptyRow(msg string) { db.row(func(rc *renderCtx) { rc.dm(msg) }) }
func (db *drawerCtx) footer() { ic := db.rc.ic; b := append(db.rc.sb1[:0], ic.BoxBL...); if inner := max(0, db.w-2); inner > 0 { if ic.BoxH == "─" { b = appRep(b, repBoxH, 3, inner) } else { b = appRep(b, repDsh, 1, inner) } }; out := appSeqWrap(db.rc.tmp[:0], db.rc.cp.dim, b2s(append(b, ic.BoxBR...))); if db.w < 2 { out = append(out[:0], width.Truncate(b2s(out), db.w, "")...) }; db.pushLine(out) }
func (db *drawerCtx) header(title string, extra *hdrBtn) {
	rc, ic, ed := db.rc, db.rc.ic, &boxEdges[db.rc.icIdx]; type rBtn struct { s, e, w int; sp spanRef; hasSp bool }
	mk := func(b hdrBtn) rBtn { s0, sp0 := len(rc.buf), len(rc.spans); rc.segW = 0; rc.btn(b.id, b.lbl, b.ci, b.act, strRef{}, b.tip); var sp spanRef; has := len(rc.spans) > sp0; if has { sp = rc.spans[sp0] }; return rBtn{s0, len(rc.buf), rc.segW, sp, has} }
	rc.buf, rc.spans = rc.buf[:0], rc.spans[:0]; closeB := mk(hdrBtn{lRef(lDrClose), db.closeU, rc.put(db.cat.DrawerCloseTip), ic.CloseX, cCrit}); var btns [2]rBtn; nB := 1; if extra != nil { btns[0], btns[1], nB = mk(*extra), closeB, 2 } else { btns[0] = closeB }
	btnsW, pref, suff := btns[0].w+pick(nB == 2, 1+btns[1].w, 0), ed[0], ed[1]; if db.w < 36 { pref, suff = ed[2], ed[3] }; pW, sW := visW(pref), visW(suff); avail := db.w - pW - 1 - btnsW - sW
	if avail < 4 { btns[0], nB, btnsW = closeB, 1, closeB.w; avail = db.w - pW - 1 - btnsW - sW; if avail < 4 { pref, suff = ed[2], ed[3]; pW, sW = visW(pref), visW(suff); avail = db.w - pW - 1 - btnsW - sW }; avail = max(1, avail) }
	cleanT := truncTo(rc.sb3[:0], title, avail); b := appBoldWrap(appSeqWrap(rc.tmp[:0], rc.cp.dim, pref), rc.cp.p.Tier, rc.cp.seq[cAccent], cleanT); curX, y := pW+visW(cleanT), len(rc.lines)
	if gap := db.w - curX - btnsW - sW; gap >= 2 { b = append(db.appBoxH(append(b, ' '), gap-2), ' '); curX += gap } else if gap == 1 { b = append(b, ' '); curX++ }
	for i := range nB { bt := btns[i]; if i > 0 && curX+1+bt.w+sW <= db.w { b = append(b, ' '); curX++ }; if curX+bt.w+sW > db.w { break }; if bt.hasSp { rc.addSpanClamped(bt.sp, curX, y, bt.w, db.w) }; b = append(b, rc.buf[bt.s:bt.e]...); curX += bt.w }
	if rem := db.w - curX - sW; rem > 0 { b = db.appBoxH(b, rem); curX += rem }; if curX+sW <= db.w { b = appSeqWrap(b, rc.cp.dim, suff); curX += sW }; if curX > db.w { b = append(b[:0], width.Truncate(b2s(b), db.w, "…")...) }; db.pushLine(b)
	if db.w >= 68 { dot := pick(rc.cfg.IconMode == core.IconModeASCII, "* ", "● "); db.row(func(rc *renderCtx) { for i, dk := range core.AllDrawerKinds { if i > 0 { rc.sp() }; lbl, ci := tabLbls[db.li][i], cMuted; if dk == db.active { lbl, ci = b2s(append(append(rc.sb1[:0], dot...), lbl...)), cOK }; rc.btn(lRef(lDrTab0+i), lbl, ci, uRef(i), db.closeU, rc.put(tabTips[db.li][i])) } }) }
}
func (db *drawerCtx) row(fn func(rc *renderCtx)) {
	rc, ic := db.rc, db.rc.ic; rc.buf, rc.spans = rc.buf[:0], rc.spans[:0]; rc.begin(); fn(rc); lW, rW, inW := 2, 2, db.w-4; if inW < 6 { lW, rW, inW = 0, 0, db.w }
	y, vis, raw := len(rc.lines), rc.segW, rc.buf; spLim := vis; if vis > inW { tr := width.Truncate(b2s(raw), inW, "…"); vis = width.VisibleWidth(tr); spLim = max(0, vis-1); raw = append(rc.tmp[:0], tr...) }
	rc.addClamped(rc.spans, lW, y, spLim, db.w-rW); if len(rc.lines) > 0 { rc.lineBuf = append(rc.lineBuf, '\n') }; s := len(rc.lineBuf); if lW > 0 { rc.lineBuf = appSeqWrap(rc.lineBuf, rc.cp.dim, ic.BoxV+" ") }; rc.lineBuf = append(rc.lineBuf, raw...); if pad := inW - vis; pad > 0 { rc.lineBuf = appRep(rc.lineBuf, repSpc, 1, pad) }; if rW > 0 { rc.lineBuf = appSeqWrap(rc.lineBuf, rc.cp.dim, " "+ic.BoxV) }
	if lW == 0 && width.VisibleWidth(b2s(rc.lineBuf[s:])) > db.w { tr := width.Truncate(b2s(rc.lineBuf[s:]), db.w, "…"); rc.lineBuf = append(rc.lineBuf[:s], tr...) }; rc.lines = append(rc.lines, lineRef{s: int32(s), e: int32(len(rc.lineBuf))})
}
func (db *drawerCtx) dQuota() {
	rc, cat := db.rc, db.cat; analyzeQuotaInto(&rc.qa, &rc.qwBuf, &rc.qgBuf, &rc.qcBuf, &rc.lkBuf, rc.snap.Status, rc.now); t0 := len(rc.meta); rc.meta = rc.qa.appendSummary(rc.meta)
	ttl := append(append(append(rc.sb1[:0], rc.ic.Quota...), ' '), cat.DrawerQuotaTitle...); if rc.qa.RawPlanTier != "" { ttl = append(append(ttl, " · "...), rc.qa.RawPlanTier...) }
	db.header(b2s(ttl), &hdrBtn{lRef(lDrQuotaCopy), rc.putCopy(b2s(rc.meta[t0:])), rc.put(cat.DrawerQuotaCopyTip), cat.BtnCopy, cAccent}); if !rc.qa.HasData() { db.emptyRow(cat.QuotaEmpty); db.footer(); return }
	barW, isAsc := pick(db.w < 56, 6, 10), rc.cfg.IconMode == core.IconModeASCII; caret, pSafe, pFast, wlW := pick(isAsc, ">", "▸"), pick(isAsc, "+", "▲")+cat.QuotaPaceSafe, pick(isAsc, "-", "▼")+cat.QuotaPaceFast, max(12, max(visW(cat.QuotaWeekLimit), visW(cat.QuotaFiveHourLimit))+2)
	addW := func(lbl string, w *QuotaWindow) {
		if w == nil { return }; db.row(func(rc *renderCtx) {
			wci, dm := rc.quotaCol(w.Pct), rc.cp.dim; rc.buf = appBarSeq(appSeqWrap(rc.buf, dm, b2s(db.appPadCell(append(rc.sb1[:0], "  "...), lbl, wlW))), w.Pct, barW, rc.cfg.Display.BarStyle, rc.cfg.IconMode, rc.cp.seq[wci], dm)
			pRaw := append(strconv.AppendFloat(rc.sb1[:0], w.Pct, 'f', 2, 64), '%'); pf := append(append(rc.sb2[:0], repSpc[:max(0, 7-len(pRaw))]...), pRaw...); rc.buf = append(appSeqWrap(append(rc.buf, ' '), rc.cp.seq[wci], b2s(pf)), "  "...); rc.segW += 2 + wlW + barW + 1 + len(pf) + 2
			if w.UnusedFull { rc.dm(cat.QuotaAvailable) } else if w.ResetSec > 0 { s := appDur(append(append(rc.sb1[:0], rc.ic.Reset...), ' '), w.ResetSec, " "); rc.buf = appSeqWrap(rc.buf, dm, b2s(s)); rc.segW += visW(rc.ic.Reset) + len(s) - len(rc.ic.Reset) }
			rc.buf = append(rc.buf, "  "...); rc.segW += 2; rc.fg(pick(w.PaceSafe, cOK, cWarn), pick(w.PaceSafe, pSafe, pFast))
		})
	}
	for _, g := range rc.qa.Groups { db.row(func(rc *renderCtx) { rc.bd(pick(g.Active, cAccent, cMuted), b2s(append(append(append(rc.sb1[:0], caret...), ' '), g.Title...))); if g.Active { rc.sp(); rc.fg(cOK, b2s(append(append(append(rc.sb1[:0], caret...), ' '), cat.QuotaActiveBadge...))) }; if g.ModelsDesc != "" { rc.dm(b2s(append(append(append(rc.sb1[:0], "  ("...), g.ModelsDesc...), ')'))) } }); addW(cat.QuotaWeekLimit, g.Weekly); addW(cat.QuotaFiveHourLimit, g.FiveHour); for i := range g.ExtraBuckets { addW(g.ExtraBuckets[i].Label, &g.ExtraBuckets[i]) } }
	if rc.qa.CreditsRemaining != nil || rc.qa.BankedResets > 0 { db.row(func(rc *renderCtx) { if rc.qa.CreditsRemaining != nil { rc.dm(b2s(append(append(rc.sb1[:0], cat.QuotaCredits...), ": "...))); rc.fg(cAccent, b2s(strconv.AppendInt(rc.sb2[:0], *rc.qa.CreditsRemaining, 10))) }; if rc.qa.BankedResets > 0 { if rc.qa.CreditsRemaining != nil { rc.dm("  ·  ") }; v := strconv.AppendInt(rc.sb2[:0], int64(rc.qa.BankedResets), 10); if rc.qa.BankedClaimable > 0 { pre, suf, _ := strings.Cut(cat.QuotaClaimableFmt, "%d"); v = append(strconv.AppendInt(append(append(v, ' '), pre...), int64(rc.qa.BankedClaimable), 10), suf...) }; rc.dm(b2s(append(append(rc.sb1[:0], cat.QuotaBankedResets...), ": "...))); rc.fg(cOK, b2s(v)) } }) }
	db.footer()
}
func (db *drawerCtx) dContext() {
	rc, cat := db.rc, db.cat; usedPct, inT, caT, outT, maxT := 0.0, 0, 0, 0, 200_000
	if rc.snap.Status != nil && rc.snap.Status.ContextWindow != nil { cw := rc.snap.Status.ContextWindow; if cw.ContextWindowSize > 0 { maxT = cw.ContextWindowSize }; if cw.UsedPercentage != nil { usedPct = *cw.UsedPercentage }; if cw.CurrentUsage != nil { inT, caT, outT = cw.CurrentUsage.InputTokens+cw.CurrentUsage.CacheCreationInputTokens, cw.CurrentUsage.CacheReadInputTokens, cw.CurrentUsage.OutputTokens } else { inT, outT = cw.TotalInputTokens, cw.TotalOutputTokens } }
	sum := append(appTok(append(appTok(append(strconv.AppendFloat(append(append(rc.sb1[:0], cat.DrawerContextTitle...), ' '), usedPct, 'f', 1, 64), "% ("...), inT+caT+outT), '/'), maxT), ')')
	db.header(b2s(append(append(append(rc.sb2[:0], rc.ic.Context...), ' '), sum...)), &hdrBtn{lRef(lDrCtxCopy), rc.putCopy(b2s(sum)), rc.put(cat.DrawerContextCopyTip), cat.BtnCopy, cAccent}); lblW := max(12, max(visW(cat.ContextAllocation), visW(cat.ContextTopHeavy))+2)
	db.row(func(rc *renderCtx) { bw, dm := pick(db.w < 70, 4, 8), rc.cp.dim; rc.buf = append(appBarSeq(appSeqWrap(rc.buf, dm, b2s(db.appPadCell(rc.sb1[:0], cat.ContextAllocation, lblW))), usedPct, bw, rc.cfg.Display.BarStyle, rc.cfg.IconMode, rc.cp.seq[rc.ctxCol(usedPct)], dm), ' '); rc.segW += lblW + bw + 1; kv := func(sep bool, ci int, k string, n int) { if sep { rc.dm(" · ") }; s := appTok(append(append(rc.sb1[:0], k...), ':'), n); rc.buf = appSeqWrap(rc.buf, rc.cp.seq[ci], b2s(s)); rc.segW += visW(k) + len(s) - len(k) }; kv(false, cModel, cat.ContextIn, inT); kv(true, cOK, cat.ContextCache, caT); kv(true, cEffort, cat.ContextOut, outT); if rc.snap.Transcript.EstTurnsToCompact > 0 { pre, suf, _ := strings.Cut(cat.ContextTurnsToCompactFmt, "%d"); rc.dm(b2s(append(strconv.AppendInt(append(append(rc.sb1[:0], " · "...), pre...), int64(rc.snap.Transcript.EstTurnsToCompact), 10), suf...))) } })
	if len(rc.snap.Transcript.TopTokenHogs) > 0 { db.row(func(rc *renderCtx) { rc.buf = appSeqWrap(rc.buf, rc.cp.dim, b2s(db.appPadCell(rc.sb1[:0], cat.ContextTopHeavy, lblW))); rc.segW += lblW; for i := range min(3, len(rc.snap.Transcript.TopTokenHogs)) { if i > 0 { rc.dm(" · ") }; h := rc.snap.Transcript.TopTokenHogs[i]; u := rc.putCopy(pick(h.Path != "", h.Path, h.Label)); rc.pill(rc.put("hog.", decTab[i]), b2s(append(appTok(append(append(append(strconv.AppendInt(append(rc.sb1[:0], '#'), int64(h.StepIndex), 10), ' '), truncTo(rc.sb3[:0], h.Label, 14)...), " (+"...), h.Tokens), ')')), cWarn, u, u, rc.put(h.Label)) } }) }
	db.footer()
}
func (db *drawerCtx) dMedia() {
	rc, cat := db.rc, db.cat; var ex *hdrBtn; if len(rc.snap.StagedMedia) > 0 { ex = &hdrBtn{lRef(lDrStageClr), uRef(uStageClr), rc.put(cat.DrawerMediaClearStagedTip), rc.ic.CloseX + " " + cat.BtnClearAll, cCrit} }
	db.header(rc.ic.Media+" "+cat.DrawerMediaTitle, ex); tokU, isAsc := pick(cat.UnitTokShort != "", cat.UnitTokShort, "tok"), rc.cfg.IconMode == core.IconModeASCII; prevIc, pinIc, arr := pick(isAsc, "Z", "🔍"), pick(isAsc, "P", "📌"), pick(isAsc, "->", "→"); prevL, inW := prevIc+" "+cat.BtnPreview, pick(db.w-4 < 6, db.w, db.w-4); rBtnsW, hasAny := 9+visW(prevL)+visW(pinIc)+visW(rc.ic.CloseX), false
	if inW-rBtnsW < 9 {
		rBtnsW -= visW(prevL) - visW(prevIc)
		prevL = prevIc
	}
	if inW-rBtnsW < 3 {
		prevL, pinIc, rBtnsW = "Z", "P", 11 + visW(rc.ic.CloseX)
	}
	if rc.cfg.Display.ShowClipboard && rc.snap.Clipboard != nil && rc.snap.Clipboard.HasImage {
		hasAny = true
		cb := rc.snap.Clipboard
		info := b2s(append(append(append(appTok(append(appBytes(append(strconv.AppendInt(append(strconv.AppendInt(append(append(append(append(rc.sb1[:0], rc.ic.Clipboard...), ' '), cat.MediaClipboard...), ": "...), int64(cb.Width), 10), "×"...), int64(cb.Height), 10), " ("...), cb.Bytes), " · ~"...), cb.EstTokens), ' '), tokU...), ") "...))
		preview, compress, clear := prevL, rc.ic.CompactBolt+" "+cat.BtnCompress, rc.ic.CloseX+" "+cat.BtnClear
		// Reserve the full button spans before clipping metadata on small panes.
		space := inW - 8 - visW(preview) - visW(compress) - visW(clear)
		if space < visW(info) {
			preview, compress, clear = prevIc, rc.ic.CompactBolt, rc.ic.CloseX
			space = inW - 8 - visW(preview) - visW(compress) - visW(clear)
		}
		db.row(func(rc *renderCtx) {
			if space >= visW(info) {
				rc.fg(cMedia, info)
			} else if space > 1 {
				rc.fg(cMedia, truncTo(rc.sb3[:0], strings.TrimSpace(info), space-1))
				rc.sp()
			}
			rc.btn(lRef(lDrClipPrev), preview, cAccent, uRef(uClipPrev), strRef{}, rc.put(cat.DrawerMediaClipPreviewTip))
			rc.sp()
			rc.btn(lRef(lDrClipOpt), compress, cWarn, uRef(uClipOpt), strRef{}, rc.put(cat.DrawerMediaClipCompressTip))
			rc.sp()
			rc.btn(lRef(lDrClipClr), clear, cCrit, uRef(uClipClr), strRef{}, rc.put(cat.DrawerMediaClipClearTip))
		})
	}
	lim := min(6, len(rc.snap.StagedMedia))
	for i := range lim {
		m := rc.snap.StagedMedia[i]; hasAny = true; idxS := b2s(strconv.AppendInt(rc.sb2[:0], int64(pick(m.Index > 0, m.Index, i+1)), 10)); id := pick(m.ID != "", m.ID, idxS); var mb [64]byte; mp := mb[:0]; addM := func(fn func([]byte) []byte) { if len(mp) > 0 { mp = append(mp, " · "...) }; mp = fn(mp) }
		if m.Width > 0 && m.Height > 0 { addM(func(b []byte) []byte { return strconv.AppendInt(append(strconv.AppendInt(b, int64(m.Width), 10), "×"...), int64(m.Height), 10) }) }; if m.Bytes > 0 { addM(func(b []byte) []byte { return appBytes(b, m.Bytes) }) }; if m.EstTokens > 0 { addM(func(b []byte) []byte { return append(append(appTok(append(b, '~'), m.EstTokens), ' '), tokU...) }) }
		meta, pref := b2s(mp), "#"+idxS+" "; availP := inW - rBtnsW; availN := availP - len(pref) - pick(meta != "", 2+visW(meta), 0); pl := append(rc.sb1[:0], pref...); if availN >= 8 { pl = db.appPadCell(pl, m.Name, min(20, availN)); if meta != "" { pl = append(append(pl, "  "...), meta...) } } else { pl = append(pl, truncTo(rc.sb3[:0], m.Name, availP-len(pref))...) }
		vURI := rc.putActEsc("media/viewer/", id, false); var tip strRef; if meta != "" { tip = rc.put(m.Name, " (", meta, ")") } else { tip = rc.put(m.Name) }
		db.row(func(rc *renderCtx) { rc.pill(rc.put("drawer.stage.item.", idxS), b2s(pl), cMedia, vURI, strRef{}, tip); rc.sp(); rc.btn(rc.put("drawer.stage.preview.", idxS), prevL, cAccent, vURI, strRef{}, rc.put(cat.BtnPreview, " ", m.Name)); rc.sp(); rc.btn(rc.put("drawer.stage.pin.", idxS), pinIc, pick(m.Pinned, cOK, cMuted), rc.putActEsc("stage/pin/", id, false), strRef{}, rc.put(pick(m.Pinned, cat.ViewerBtnPinned, cat.ViewerBtnPin), " ", m.Name)); rc.sp(); rc.btn(rc.put("drawer.stage.rm.", id), rc.ic.CloseX, cCrit, rc.putActEsc("stage/rm/", id, false), strRef{}, rc.put(cat.BtnRemove, " ", m.Name)) })
	}
	if hasAny { hint := prevIc + " / Alt+i " + arr + " " + cat.ViewerTitle + "  ·  " + pinIc + " " + cat.ViewerBtnPin + "  ·  " + rc.ic.CloseX + " " + cat.BtnRemove; if len(rc.snap.StagedMedia) > lim { hint = "+" + strconv.Itoa(len(rc.snap.StagedMedia)-lim) + "  ·  " + hint }; db.emptyRow(hint) } else { db.emptyRow(cat.DrawerMediaEmpty) }; db.footer()
}
func (db *drawerCtx) dGit() {
	rc, cat, g := db.rc, db.cat, db.rc.snap.Git; br := g.Branch; if br == "" && rc.snap.Status != nil && rc.snap.Status.VCS != nil { br = rc.snap.Status.VCS.Branch }; if br == "" { br = cat.GitNoBranch }
	ttl := append(append(append(strconv.AppendInt(append(strconv.AppendInt(append(strconv.AppendInt(append(append(append(append(append(append(rc.sb1[:0], rc.ic.Git...), ' '), cat.DrawerGitTitle...), ": "...), br...), " (+"...), int64(g.AddedLines), 10), "/-"...), int64(g.DeletedLines), 10), " · "...), int64(g.ChangedFiles), 10), ' '), cat.UnitFiles...), ')')
	db.header(b2s(ttl), &hdrBtn{lRef(lDrGitCopy), rc.putCopy(br), rc.put(cat.DrawerGitCopyBranchTip), cat.BtnCopyBranch, cGitBr})
	if len(g.ModifiedPaths) == 0 { db.row(func(rc *renderCtx) { rc.fg(pick(g.Dirty, cGitDirty, cOK), pick(g.Dirty, cat.GitWorkingTreeDirty, cat.GitWorkingTreeClean)) }) } else { for i := range min(5, len(g.ModifiedPaths)) { fc := g.ModifiedPaths[i]; full := pick(g.RepoRoot != "" && !strings.HasPrefix(fc.Path, "/"), g.RepoRoot+"/"+fc.Path, fc.Path); sc := pick(fc.Status == "A", cGitAdd, pick(fc.Status == "D", cGitDel, cGitDirty)); db.row(func(rc *renderCtx) { rc.buf = appSeqWrap(rc.buf, rc.cp.seq[sc], b2s(append(db.appPadCell(rc.sb1[:0], fc.Status, 2), ' '))); rc.segW += 3; rc.pill(rc.put("drawer.git.file.", decTab[i]), truncTo(rc.sb3[:0], fc.Path, 38), cProject, rc.putCopy(full), rc.putCopy(fc.Path), rc.put(full)); if fc.Added > 0 || fc.Deleted > 0 { a, d := strconv.AppendInt(append(rc.sb1[:0], '+'), int64(fc.Added), 10), strconv.AppendInt(append(rc.sb2[:0], '-'), int64(fc.Deleted), 10); rc.sp(); rc.buf = appSeqWrap(appSeqWrap(appSeqWrap(rc.buf, rc.cp.seq[cGitAdd], b2s(a)), rc.cp.dim, "/"), rc.cp.seq[cGitDel], b2s(d)); rc.segW += 1 + len(a) + len(d) } }) } }; db.footer()
}
func (db *drawerCtx) locState(s string) string { switch strings.ToLower(strings.TrimSpace(s)) { case "working", "running": return db.cat.StateWorking; case "waiting": return db.cat.StateWaiting; case "done", "completed": return db.cat.StateDone }; return s }
func (db *drawerCtx) dAgents() {
	rc, cat, rows := db.rc, db.cat, 0; db.header(rc.ic.Swarm+" "+cat.DrawerAgentsTitle+pick(rc.snap.Swarm.Title != "", ": "+rc.snap.Swarm.Title, ""), &hdrBtn{lRef(lDrAgentsDash), uRef(uDashOpen), rc.put(cat.DrawerOpenFullDashTip), rc.ic.Dashboard + " " + cat.BtnDashboard, cModel})
	for i := range min(5, len(rc.snap.Swarm.Workers)) { w := rc.snap.Swarm.Workers[i]; rows++; db.row(func(rc *renderCtx) { rc.buf = appSeqWrap(appSeqWrap(rc.buf, rc.cp.seq[pick(w.State == "working", cToolRun, pick(w.State == "done", cOK, cMuted))], b2s(append(db.appPadCell(append(rc.sb1[:0], "● "...), w.Name, 16), ' '))), rc.cp.seq[cAgent], b2s(append(db.appPadCell(rc.sb2[:0], db.locState(w.State), 10), ' '))); rc.segW += 30; if w.Task != "" { rc.dm(truncTo(rc.sb3[:0], w.Task, 36)) } }) }
	if rows == 0 && rc.snap.Status != nil { for i := range min(5, len(rc.snap.Status.Subagents)) { sa := rc.snap.Status.Subagents[i]; rows++; db.row(func(rc *renderCtx) { rc.buf = appSeqWrap(rc.buf, rc.cp.seq[cAgent], b2s(append(append(db.appPadCell(append(db.appPadCell(append(rc.sb1[:0], "● "...), sa.Name, 16), ' '), db.locState(sa.Status), 10), ' '), sa.Model...))); rc.segW += 30 + visW(sa.Model) }) } }
	if rows == 0 { db.emptyRow(cat.DrawerAgentsEmpty) }; db.footer()
}
func (db *drawerCtx) dTools() {
	rc, cat, tr := db.rc, db.cat, db.rc.snap.Transcript; db.header(rc.ic.ToolRunning+" "+cat.DrawerToolsTitle, nil); start := len(rc.lines)
	for i := range min(3, len(tr.ActiveTools)) { t := tr.ActiveTools[i]; db.row(func(rc *renderCtx) { rc.fg(cToolRun, b2s(append(append(db.appPadCell(append(append(rc.sb1[:0], rc.ic.ToolRunning...), ' '), t.Name, 14), ' '), truncTo(rc.sb3[:0], t.Target, 36)...))) }) }
	if len(tr.ToolCounts) > 0 { var ka [16]string; keys := ka[:0]; if len(tr.ToolCounts) > 16 { keys = make([]string, 0, len(tr.ToolCounts)) }; for k := range tr.ToolCounts { keys = append(keys, k) }; sortStrs(keys); db.row(func(rc *renderCtx) { rc.dm(cat.ToolsCompleted + ": "); for i, k := range keys { if i > 0 { rc.dm(" · ") }; s := strconv.AppendInt(append(append(rc.sb1[:0], k...), "×"...), int64(tr.ToolCounts[k]), 10); rc.buf = appSeqWrap(rc.buf, rc.cp.seq[cToolDone], b2s(s)); rc.segW += visW(k) + len(s) - len(k) - 1 } }) }
	for i := range min(4, len(tr.UpdateSteps)) { st := tr.UpdateSteps[i]; gl, ci := "○", cMuted; switch st.Status { case "done": gl, ci = rc.ic.ToolDone, cOK; case "in_progress": gl, ci = rc.ic.StepActive, cAccent; case "failed": gl, ci = rc.ic.ToolError, cCrit }; db.row(func(rc *renderCtx) { rc.fg(ci, b2s(append(append(append(rc.sb1[:0], gl...), ' '), truncTo(rc.sb3[:0], st.Title, 52)...))) }) }
	if len(rc.lines) == start { db.emptyRow(cat.DrawerToolsEmpty) }; db.footer()
}
func (db *drawerCtx) dCheckpoints() {
	rc, cat, shown := db.rc, db.cat, 0; db.header(rc.ic.Checkpoint+" "+cat.DrawerCheckpointsTitle, nil)
	for i := len(rc.snap.Checkpoints) - 1; i >= 0 && shown < 4; i-- { cp := rc.snap.Checkpoints[i]; shown++; db.row(func(rc *renderCtx) { sha := cp.CommitSHA; if len(sha) > 7 { sha = sha[:7] }; ts := b2s(strconv.AppendInt(rc.sb2[:0], int64(cp.Turn), 10)); tp := append(append(append(append(rc.sb1[:0], cat.CheckpointTurn...), " #"...), ts...), repSpc[:max(0, 3-len(ts))]...); rc.fg(cModel, b2s(append(tp, ' '))); rc.dm(sha + " "); rc.buf = appSeqWrap(rc.buf, rc.cp.dim, b2s(append(db.appPadCell(rc.sb1[:0], cp.PromptPreview, 24), ' '))); rc.segW += 25; pre, suf, _ := strings.Cut(cat.CheckpointRestoreTipFmt, "%d"); rc.btn(rc.put("drawer.checkpoint.undo.", ts), rc.ic.Checkpoint+" "+cat.BtnUndo, cAccent, rc.putAct("checkpoint/undo/", ts), strRef{}, rc.put(pre, ts, suf)) }) }
	for i := range min(2, len(rc.snap.Stashes)) { st := rc.snap.Stashes[i]; shown++; db.row(func(rc *renderCtx) { rc.fg(cStash, b2s(append(db.appPadCell(append(db.appPadCell(append(append(append(append(rc.sb1[:0], rc.ic.Stash...), ' '), cat.StashLabel...), ' '), st.ID, 8), ' '), st.Text, 20), ' '))); rc.btn(rc.put("drawer.stash.pop.", st.ID), cat.BtnPop, cOK, rc.putActEsc("stash/pop/", st.ID, false), strRef{}, rc.put(cat.StashPopTip)); rc.sp(); rc.btn(rc.put("drawer.stash.rm.", st.ID), rc.ic.CloseX, cCrit, rc.putActEsc("stash/rm/", st.ID, false), strRef{}, rc.put(cat.StashDeleteTip)) }) }
	if shown == 0 { db.emptyRow(cat.DrawerCheckpointsEmpty) }; db.footer()
}
func (db *drawerCtx) dTheme() {
	rc, cat := db.rc, db.cat; db.header(rc.ic.Theme+" "+cat.DrawerThemeTitle, &hdrBtn{lRef(lDrThemeStudio), uRef(uDashStudio), rc.put(cat.DrawerOpenStudioTip), rc.ic.Dashboard + " " + cat.BtnStudio, cModel})
	dot, pL, tL, lL := pick(rc.cfg.IconMode == core.IconModeASCII, "* ", "● "), cat.LabelPresets+":", cat.LabelThemes+":", cat.LabelLanguage+":"; lblW := max(visW(pL), max(visW(tL), visW(lL))) + 1
	chunk := func(head string, n, per int, emit func(*renderCtx, int)) { for s := 0; s < n; s += per { db.row(func(rc *renderCtx) { if s == 0 { rc.buf = appSeqWrap(rc.buf, rc.cp.dim, b2s(db.appPadCell(rc.sb1[:0], head, lblW))) } else { rc.buf = appRep(rc.buf, repSpc, 1, lblW) }; rc.segW += lblW; for i := s; i < min(n, s+per); i++ { if i > s { rc.sp() }; emit(rc, i) } }) } }
	ps := [4]core.Preset{core.PresetZen, core.PresetCompact, core.PresetStandard, core.PresetFull}
	chunk(pL, 4, 4, func(rc *renderCtx, i int) { p := ps[i]; act := p == rc.preset; rc.btn(rc.put("drawer.preset.", string(p)), pick(act, dot+string(p), string(p)), pick(act, cOK, cMuted), rc.putAct("preset/set/", string(p)), strRef{}, rc.put(string(p))) })
	chunk(tL, len(core.BuiltInThemes), 4, func(rc *renderCtx, i int) { tn := core.BuiltInThemes[i]; act := tn == rc.cp.p.Name; rc.btn(rc.put("drawer.theme.", tn), pick(act, dot+tn, tn), pick(act, cOK, cAccent), rc.putAct("theme/set/", tn), strRef{}, rc.put(tn)) })
	curL, totW, inW := core.NormalizeLanguage(cat.Code), 0, db.w-4; for i, li := range allLangs { totW += pick(i > 0, 1, 0) + visW(li.ShortLabel) + 2 + pick(li.Code == curL, visW(dot), 0) }
	chunk(lL, len(allLangs), pick(inW > 0 && lblW+totW > inW, 4, len(allLangs)), func(rc *renderCtx, i int) { li := allLangs[i]; act := li.Code == curL; rc.btn(rc.put("drawer.lang.", li.Code), pick(act, dot+li.ShortLabel, li.ShortLabel), pick(act, cOK, cAccent), rc.putAct("lang/set/", li.Code), strRef{}, rc.put(li.NativeName)) })
	if strings.TrimSpace(cat.LanguageScopeNote) != "" { db.row(func(rc *renderCtx) { if inW >= lblW+28 { rc.buf = appRep(rc.buf, repSpc, 1, lblW); rc.segW += lblW }; rc.dm(cat.LanguageScopeNote) }) }; db.footer()
}
