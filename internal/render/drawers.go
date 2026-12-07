package render

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/i18n"
	"github.com/redpeak5421/antigravity-hud/internal/theme"
	"github.com/redpeak5421/antigravity-hud/internal/width"
)

// RenderDrawer renders any of the 8 expandable grokbuild-style contextual inspector drawers
// (`quota`, `context`, `media`, `git`, `agents`, `tools`, `checkpoints`, `theme`) bounded strictly
// to `targetWidth` columns with pixel-accurate `core.Rect` mouse hit-targets.
func RenderDrawer(snap *core.HudSnapshot, drawer core.DrawerKind, targetWidth int) core.RenderOutput {
	if snap == nil {
		snap = &core.HudSnapshot{Config: core.DefaultConfig()}
	}
	effW := targetWidth
	if effW <= 0 {
		effW = resolveEffectiveWidth(snap)
	}
	if effW < 20 {
		effW = 20
	}

	if drawer == "" || drawer == core.DrawerNone || !drawer.IsValid() {
		return core.RenderOutput{Width: effW}
	}

	cfg := resolveEffectiveConfig(snap)
	pal := theme.ResolveForSnapshot(&core.HudSnapshot{Config: cfg, UI: snap.UI})
	icons := IconsFor(cfg.IconMode)

	convID := strings.TrimSpace(snap.ConversationID)
	if convID == "" && snap.Status != nil {
		convID = snap.Status.EffectiveSessionID()
	}
	if convID == "" {
		convID = strings.TrimSpace(snap.SessionID)
	}
	now := snap.GeneratedAt
	if now.IsZero() {
		now = time.Now()
	}

	rc := &renderCtx{
		snap:     snap,
		cfg:      cfg,
		preset:   cfg.Preset,
		pal:      pal,
		icons:    icons,
		stage:    classifyStage(effW),
		effWidth: effW,
		convID:   convID,
		hovered:  strings.TrimSpace(snap.UI.HoveredID),
		now:      now,
	}

	lang := cfg.Language
	if strings.TrimSpace(snap.Config.Language) == "" && strings.TrimSpace(snap.UI.ActiveLanguage) != "" {
		lang = core.NormalizeLanguage(snap.UI.ActiveLanguage)
	}
	cat := i18n.Lookup(lang)

	db := newDrawerBuilder(rc, effW, drawer, cat)
	switch drawer {
	case core.DrawerQuota:
		db.buildQuotaDrawer()
	case core.DrawerContext:
		db.buildContextDrawer()
	case core.DrawerMedia:
		db.buildMediaDrawer()
	case core.DrawerGit:
		db.buildGitDrawer()
	case core.DrawerAgents:
		db.buildAgentsDrawer()
	case core.DrawerTools:
		db.buildToolsDrawer()
	case core.DrawerCheckpoints:
		db.buildCheckpointsDrawer()
	case core.DrawerTheme:
		db.buildThemeDrawer()
	}

	return db.finish()
}

type drawerBuilder struct {
	rc           *renderCtx
	cat          i18n.Catalog
	width        int
	activeDrawer core.DrawerKind
	lines        []string
	rects        []core.Rect
}

func newDrawerBuilder(rc *renderCtx, w int, active core.DrawerKind, cat i18n.Catalog) *drawerBuilder {
	return &drawerBuilder{rc: rc, cat: cat, width: w, activeDrawer: active}
}

func padCell(s string, cols int) string {
	return width.PadRight(width.Truncate(s, cols, "…"), cols)
}

// addHeader renders `┌─ Title ───────── [Action] [✕] ─┐` bounded strictly to db.width.
func (db *drawerBuilder) addHeader(title string, extraBtns ...segment) {
	ic := db.rc.icons
	pal := db.rc.pal
	closeSeg := db.makeBtn("drawer.close", ic.CloseX, pal.Critical, "", db.rc.actURI("drawer/close"), "", db.cat.DrawerCloseTip)

	btns := append([]segment{}, extraBtns...)
	btns = append(btns, closeSeg)

	calcBtnsW := func(list []segment) int {
		w := 0
		for i, b := range list {
			if i > 0 {
				w++
			}
			w += b.Width
		}
		return w
	}
	btnsW := calcBtnsW(btns)

	compactBorder := db.width < 36
	prefixStr := ic.BoxTL + ic.BoxH + " "
	suffixStr := " " + ic.BoxH + ic.BoxTR
	if compactBorder {
		prefixStr = ic.BoxTL + " "
		suffixStr = ic.BoxTR
	}
	prefixW := width.VisibleWidth(prefixStr)
	suffixW := width.VisibleWidth(suffixStr)

	availTitle := db.width - prefixW - 1 - btnsW - suffixW
	if availTitle < 4 {
		// Drop extra header buttons (preserving `[✕]`) and switch to compact borders if still tight.
		btns = []segment{closeSeg}
		btnsW = calcBtnsW(btns)
		availTitle = db.width - prefixW - 1 - btnsW - suffixW
		if availTitle < 4 {
			compactBorder = true
			prefixStr = ic.BoxTL + " "
			suffixStr = ic.BoxTR
			prefixW = width.VisibleWidth(prefixStr)
			suffixW = width.VisibleWidth(suffixStr)
			availTitle = db.width - prefixW - 1 - btnsW - suffixW
		}
		if availTitle < 1 {
			availTitle = 1
		}
	}

	cleanTitle := width.Truncate(title, availTitle, "…")
	titleW := width.VisibleWidth(cleanTitle)

	var lb strings.Builder
	curX := 0
	y := len(db.lines)

	lb.WriteString(pal.Dim(prefixStr))
	curX += prefixW

	styledTitle := pal.FGBold(pal.Accent, cleanTitle)
	lb.WriteString(styledTitle)
	curX += titleW

	gap := db.width - curX - btnsW - suffixW
	if gap >= 2 {
		lb.WriteByte(' ')
		curX++
		fillCount := gap - 2
		if fillCount > 0 {
			fill := strings.Repeat(ic.BoxH, fillCount)
			lb.WriteString(pal.Dim(fill))
			curX += width.VisibleWidth(fill)
		}
		lb.WriteByte(' ')
		curX++
	} else if gap == 1 {
		lb.WriteByte(' ')
		curX++
	}

	for i, b := range btns {
		if i > 0 && curX+1+b.Width+suffixW <= db.width {
			lb.WriteByte(' ')
			curX++
		}
		if curX+b.Width+suffixW > db.width {
			break
		}
		db.rects = appendClampedSpans(db.rects, b.Spans, curX, y, b.Width, db.width)
		lb.WriteString(b.Text)
		curX += b.Width
	}

	rem := db.width - curX - suffixW
	if rem > 0 {
		lb.WriteString(pal.Dim(strings.Repeat(ic.BoxH, rem)))
		curX += rem
	}
	if curX+suffixW <= db.width {
		lb.WriteString(pal.Dim(suffixStr))
	}

	line := lb.String()
	if width.VisibleWidth(line) > db.width {
		line = width.Truncate(line, db.width, "…")
	}
	db.lines = append(db.lines, line)
	if db.width >= 68 {
		db.addDrawerSwitcherRow()
	}
}

// addDrawerSwitcherRow renders a compact clickable in-TUI drawer navigation bar
// right below the header whenever db.width >= 68 (pure foreground, zero background SGR).
func (db *drawerBuilder) addDrawerSwitcherRow() {
	rc := db.rc
	pal := rc.pal
	r := db.newRow()
	activeDot := "● "
	if rc.cfg.IconMode == core.IconModeASCII {
		activeDot = "* "
	}
	for i, kind := range core.AllDrawerKinds {
		if i > 0 {
			r.space()
		}
		col := pal.Muted
		tabLbl := db.cat.DrawerTabLabel(kind)
		lbl := tabLbl
		if kind == db.activeDrawer {
			col = pal.OK
			lbl = activeDot + tabLbl
		}
		r.addButton(
			"drawer.tab."+string(kind),
			lbl,
			col,
			"",
			rc.actURI("drawer/toggle/"+string(kind)),
			rc.actURI("drawer/close"),
			fmt.Sprintf(db.cat.DrawerSwitchTipFmt, tabLbl),
		)
	}
	db.addRow(r)
}

// addRow renders `│ <content padded/truncated to innerWidth> │` and shifts span Rects to exact X/Y.
func (db *drawerBuilder) addRow(sb *segBuilder) {
	ic := db.rc.icons
	pal := db.rc.pal
	leftBorder := pal.Dim(ic.BoxV + " ")
	rightBorder := pal.Dim(" " + ic.BoxV)
	leftW := 2
	rightW := 2
	innerW := db.width - leftW - rightW
	if innerW < 6 {
		leftBorder = ""
		rightBorder = ""
		leftW = 0
		rightW = 0
		innerW = db.width
	}

	y := len(db.lines)
	rawContent := sb.buf.String()
	visW := width.VisibleWidth(rawContent)
	spanLimit := visW
	if visW > innerW {
		rawContent = width.Truncate(rawContent, innerW, "…")
		visW = width.VisibleWidth(rawContent)
		spanLimit = visW
		if spanLimit > 0 {
			spanLimit-- // exclude trailing 1-cell ellipsis `…`
		}
	}
	db.rects = appendClampedSpans(db.rects, sb.spans, leftW, y, spanLimit, db.width-rightW)

	paddedContent := width.PadRight(rawContent, innerW)
	line := leftBorder + paddedContent + rightBorder
	if width.VisibleWidth(line) > db.width {
		line = width.Truncate(line, db.width, "…")
	}
	db.lines = append(db.lines, line)
}

func (db *drawerBuilder) addFooter() {
	ic := db.rc.icons
	pal := db.rc.pal
	inner := db.width - 2
	if inner < 0 {
		inner = 0
	}
	line := pal.Dim(ic.BoxBL + strings.Repeat(ic.BoxH, inner) + ic.BoxBR)
	if width.VisibleWidth(line) > db.width {
		line = width.Truncate(line, db.width, "")
	}
	db.lines = append(db.lines, line)
}

func (db *drawerBuilder) makeBtn(id, label string, fg theme.ColorSpec, oscURI, actURI, rightURI, tip string) segment {
	sb := newSegBuilder(db.rc.pal, db.rc.cfg, db.rc.hovered)
	sb.addButton(id, label, fg, oscURI, actURI, rightURI, tip)
	seg, _ := sb.finish("btn", 0, 0)
	return seg
}

func (db *drawerBuilder) newRow() *segBuilder {
	return newSegBuilder(db.rc.pal, db.rc.cfg, db.rc.hovered)
}

func (db *drawerBuilder) finish() core.RenderOutput {
	return core.RenderOutput{
		Lines: db.lines,
		Text:  strings.Join(db.lines, "\n"),
		Rects: db.rects,
		Width: db.width,
	}
}

func (db *drawerBuilder) buildQuotaDrawer() {
	rc := db.rc
	pal := rc.pal
	cat := db.cat
	qa := AnalyzeQuota(rc.snap.Status, rc.now)

	title := rc.icons.Quota + " " + cat.DrawerQuotaTitle
	if qa.RawPlanTier != "" {
		title += " · " + qa.RawPlanTier
	}
	copyBtn := db.makeBtn("drawer.quota.copy", cat.BtnCopy, pal.Accent, "", rc.copyURI(qa.SummaryText()), "", cat.DrawerQuotaCopyTip)
	db.addHeader(title, copyBtn)

	if !qa.HasData() {
		r := db.newRow()
		r.writeRaw(pal.Dim(cat.QuotaEmpty))
		db.addRow(r)
		db.addFooter()
		return
	}

	barW := 10
	if db.width < 56 {
		barW = 6
	}
	caret := "▸"
	paceSafeLbl := "▲" + cat.QuotaPaceSafe
	paceFastLbl := "▼" + cat.QuotaPaceFast
	if rc.cfg.IconMode == core.IconModeASCII {
		caret = ">"
		paceSafeLbl = "+" + cat.QuotaPaceSafe
		paceFastLbl = "-" + cat.QuotaPaceFast
	}

	winLblW := max(12, max(width.VisibleWidth(cat.QuotaWeekLimit), width.VisibleWidth(cat.QuotaFiveHourLimit))+2)

	addWindowRow := func(label string, w *QuotaWindow) {
		if w == nil {
			return
		}
		r := db.newRow()
		wCol := pal.QuotaRemainingColor(w.Pct, rc.cfg.Thresholds)
		r.writeRaw(pal.Dim("  " + padCell(label, winLblW)))
		r.writeRaw(RenderBar(w.Pct, barW, rc.cfg.Display.BarStyle, rc.cfg.IconMode, pal, wCol))
		r.writeRaw(" " + pal.FG(wCol, fmt.Sprintf("%6.2f%%", w.Pct)) + "  ")
		if w.UnusedFull {
			r.writeRaw(pal.Dim(cat.QuotaAvailable))
		} else if w.ResetSec > 0 {
			r.writeRaw(pal.Dim(rc.icons.Reset + " " + FormatDurationSpaced(w.ResetSec)))
		}
		r.writeRaw("  ")
		if w.PaceSafe {
			r.writeRaw(pal.FG(pal.OK, paceSafeLbl))
		} else {
			r.writeRaw(pal.FG(pal.Warning, paceFastLbl))
		}
		db.addRow(r)
	}

	for _, g := range qa.Groups {
		rt := db.newRow()
		if g.Active {
			rt.writeRaw(pal.FGBold(pal.Accent, caret+" "+g.Title))
			rt.writeRaw(" " + pal.FG(pal.OK, caret+" "+cat.QuotaActiveBadge))
		} else {
			rt.writeRaw(pal.FGBold(pal.Muted, caret+" "+g.Title))
		}
		if g.ModelsDesc != "" {
			rt.writeRaw(pal.Dim("  (" + g.ModelsDesc + ")"))
		}
		db.addRow(rt)

		addWindowRow(cat.QuotaWeekLimit, g.Weekly)
		addWindowRow(cat.QuotaFiveHourLimit, g.FiveHour)
		for i := range g.ExtraBuckets {
			ex := g.ExtraBuckets[i]
			addWindowRow(ex.Label, &ex)
		}
	}

	if qa.CreditsRemaining != nil || qa.BankedResets > 0 {
		rf := db.newRow()
		var meta []string
		if qa.CreditsRemaining != nil {
			meta = append(meta, pal.Dim(cat.QuotaCredits+": ")+pal.FG(pal.Accent, fmt.Sprintf("%d", *qa.CreditsRemaining)))
		}
		if qa.BankedResets > 0 {
			brTxt := fmt.Sprintf("%d", qa.BankedResets)
			if qa.BankedClaimable > 0 {
				brTxt += " " + fmt.Sprintf(cat.QuotaClaimableFmt, qa.BankedClaimable)
			}
			meta = append(meta, pal.Dim(cat.QuotaBankedResets+": ")+pal.FG(pal.OK, brTxt))
		}
		rf.writeRaw(strings.Join(meta, pal.Dim("  ·  ")))
		db.addRow(rf)
	}

	db.addFooter()
}

func (db *drawerBuilder) buildContextDrawer() {
	rc := db.rc
	pal := rc.pal
	cat := db.cat
	usedPct := 0.0
	inTok, cacheTok, outTok, maxTok := 0, 0, 0, 200_000
	if rc.snap.Status != nil && rc.snap.Status.ContextWindow != nil {
		cw := rc.snap.Status.ContextWindow
		if cw.ContextWindowSize > 0 {
			maxTok = cw.ContextWindowSize
		}
		if cw.UsedPercentage != nil {
			usedPct = *cw.UsedPercentage
		}
		if cw.CurrentUsage != nil {
			inTok = cw.CurrentUsage.InputTokens + cw.CurrentUsage.CacheCreationInputTokens
			cacheTok = cw.CurrentUsage.CacheReadInputTokens
			outTok = cw.CurrentUsage.OutputTokens
		} else {
			inTok = cw.TotalInputTokens
			outTok = cw.TotalOutputTokens
		}
	}
	summary := fmt.Sprintf("%s %.1f%% (%s/%s)", cat.DrawerContextTitle, usedPct, FormatTokens(inTok+cacheTok+outTok), FormatTokens(maxTok))
	copyBtn := db.makeBtn("drawer.ctx.copy", cat.BtnCopy, pal.Accent, "", rc.copyURI(summary), "", cat.DrawerContextCopyTip)
	db.addHeader(rc.icons.Context+" "+summary, copyBtn)

	ctxLblW := max(12, max(width.VisibleWidth(cat.ContextAllocation), width.VisibleWidth(cat.ContextTopHeavy))+2)

	// Row 1: Allocation bars
	r1 := db.newRow()
	barW := 8
	if db.width < 70 {
		barW = 4
	}
	r1.writeRaw(pal.Dim(padCell(cat.ContextAllocation, ctxLblW)))
	r1.writeRaw(RenderBar(usedPct, barW, rc.cfg.Display.BarStyle, rc.cfg.IconMode, pal, pal.ContextColor(usedPct, rc.cfg.Thresholds)))
	r1.writeRaw(" ")
	r1.writeRaw(pal.FG(pal.Model, fmt.Sprintf("%s:%s", cat.ContextIn, FormatTokens(inTok))))
	r1.writeRaw(pal.Dim(" · "))
	r1.writeRaw(pal.FG(pal.OK, fmt.Sprintf("%s:%s", cat.ContextCache, FormatTokens(cacheTok))))
	r1.writeRaw(pal.Dim(" · "))
	r1.writeRaw(pal.FG(pal.Effort, fmt.Sprintf("%s:%s", cat.ContextOut, FormatTokens(outTok))))
	if rc.snap.Transcript.EstTurnsToCompact > 0 {
		r1.writeRaw(pal.Dim(" · " + fmt.Sprintf(cat.ContextTurnsToCompactFmt, rc.snap.Transcript.EstTurnsToCompact)))
	}
	db.addRow(r1)

	// Row 2: Top token hogs
	if len(rc.snap.Transcript.TopTokenHogs) > 0 {
		r2 := db.newRow()
		r2.writeRaw(pal.Dim(padCell(cat.ContextTopHeavy, ctxLblW)))
		limit := len(rc.snap.Transcript.TopTokenHogs)
		if limit > 3 {
			limit = 3
		}
		for i := 0; i < limit; i++ {
			hog := rc.snap.Transcript.TopTokenHogs[i]
			if i > 0 {
				r2.writeRaw(pal.Dim(" · "))
			}
			lbl := fmt.Sprintf("#%d %s (+%s)", hog.StepIndex, width.Truncate(hog.Label, 14, "…"), FormatTokens(hog.Tokens))
			copyTarget := hog.Path
			if copyTarget == "" {
				copyTarget = hog.Label
			}
			r2.addPill(fmt.Sprintf("hog.%d", i), lbl, pal.Warning, "", rc.copyURI(copyTarget), rc.copyURI(copyTarget), hog.Label)
		}
		db.addRow(r2)
	}
	db.addFooter()
}

func (db *drawerBuilder) buildMediaDrawer() {
	rc := db.rc
	pal := rc.pal
	cat := db.cat
	var extra []segment
	if len(rc.snap.StagedMedia) > 0 {
		extra = append(extra, db.makeBtn("drawer.stage.clear", rc.icons.CloseX+" "+cat.BtnClearAll, pal.Critical, "", rc.actURI("stage/clear"), "", cat.DrawerMediaClearStagedTip))
	}
	db.addHeader(rc.icons.Media+" "+cat.DrawerMediaTitle, extra...)

	tokUnit := cat.UnitTokShort
	if tokUnit == "" {
		tokUnit = "tok"
	}

	previewIcon := "🔍"
	pinIcon := "📌"
	arrowSep := "→"
	if rc.cfg.IconMode == core.IconModeASCII {
		previewIcon = "Z"
		pinIcon = "P"
		arrowSep = "->"
	}
	previewBtnLabel := previewIcon + " " + cat.BtnPreview

	innerW := db.width - 4
	if innerW < 6 {
		innerW = db.width
	}
	rightBtnsW := 1 + width.VisibleWidth("["+previewBtnLabel+"]") + 1 + width.VisibleWidth("["+pinIcon+"]") + 1 + width.VisibleWidth("["+rc.icons.CloseX+"]")

	hasAny := false
	if rc.cfg.Display.ShowClipboard && rc.snap.Clipboard != nil && rc.snap.Clipboard.HasImage {
		hasAny = true
		cb := rc.snap.Clipboard
		r := db.newRow()
		r.writeRaw(pal.FG(pal.Media, fmt.Sprintf("%s %s: %d×%d (%s · ~%s %s) ", rc.icons.Clipboard, cat.MediaClipboard, cb.Width, cb.Height, FormatBytes(cb.Bytes), FormatTokens(cb.EstTokens), tokUnit)))
		r.addButton("drawer.clip.preview", previewBtnLabel, pal.Accent, "", rc.actURI("media/viewer/clipboard"), "", cat.DrawerMediaClipPreviewTip)
		r.space()
		r.addButton("drawer.clip.optimize", rc.icons.CompactBolt+" "+cat.BtnCompress, pal.Warning, "", rc.actURI("clip/optimize"), "", cat.DrawerMediaClipCompressTip)
		r.space()
		r.addButton("drawer.clip.clear", rc.icons.CloseX+" "+cat.BtnClear, pal.Critical, "", rc.actURI("clip/clear"), "", cat.DrawerMediaClipClearTip)
		db.addRow(r)
	}

	limit := len(rc.snap.StagedMedia)
	if limit > 6 {
		limit = 6
	}
	for i := 0; i < limit; i++ {
		m := rc.snap.StagedMedia[i]
		hasAny = true
		idx := m.Index
		if idx <= 0 {
			idx = i + 1
		}
		id := m.ID
		if id == "" {
			id = fmt.Sprintf("%d", idx)
		}
		viewerURI := rc.actURI("media/viewer/" + url.PathEscape(id))

		var metaParts []string
		if m.Width > 0 && m.Height > 0 {
			metaParts = append(metaParts, fmt.Sprintf("%d×%d", m.Width, m.Height))
		}
		if m.Bytes > 0 {
			metaParts = append(metaParts, FormatBytes(m.Bytes))
		}
		if m.EstTokens > 0 {
			metaParts = append(metaParts, fmt.Sprintf("~%s %s", FormatTokens(m.EstTokens), tokUnit))
		}
		meta := strings.Join(metaParts, " · ")

		prefix := fmt.Sprintf("#%d ", idx)
		prefixW := width.VisibleWidth(prefix)
		availPill := innerW - rightBtnsW
		metaFullW := 0
		if meta != "" {
			metaFullW = 2 + width.VisibleWidth(meta)
		}
		availName := availPill - prefixW - metaFullW

		var pillLabel string
		switch {
		case availName >= 8:
			nameColW := availName
			if nameColW > 20 {
				nameColW = 20
			}
			if meta != "" {
				pillLabel = prefix + padCell(m.Name, nameColW) + "  " + meta
			} else {
				pillLabel = prefix + padCell(m.Name, nameColW)
			}
		case availPill-prefixW >= 6:
			pillLabel = prefix + width.Truncate(m.Name, availPill-prefixW, "…")
		default:
			pillLabel = prefix + width.Truncate(m.Name, 8, "…")
		}

		tip := m.Name
		if meta != "" {
			tip = fmt.Sprintf("%s (%s)", m.Name, meta)
		}

		r := db.newRow()
		r.addPill(fmt.Sprintf("drawer.stage.item.%d", idx), pillLabel, pal.Media, "", viewerURI, "", tip)
		r.space()
		r.addButton(fmt.Sprintf("drawer.stage.preview.%d", idx), previewBtnLabel, pal.Accent, "", viewerURI, "", cat.BtnPreview+" "+m.Name)
		r.space()
		pinCol := pal.Muted
		pinTip := cat.ViewerBtnPin + " " + m.Name
		if m.Pinned {
			pinCol = pal.OK
			pinTip = cat.ViewerBtnPinned + " " + m.Name
		}
		r.addButton(fmt.Sprintf("drawer.stage.pin.%d", idx), pinIcon, pinCol, "", rc.actURI("stage/pin/"+url.PathEscape(id)), "", pinTip)
		r.space()
		r.addButton(fmt.Sprintf("drawer.stage.rm.%s", id), rc.icons.CloseX, pal.Critical, "", rc.actURI("stage/rm/"+url.PathEscape(id)), "", cat.BtnRemove+" "+m.Name)
		db.addRow(r)
	}

	if hasAny {
		hint := fmt.Sprintf("%s / Alt+i %s %s  ·  %s %s  ·  %s %s",
			previewIcon, arrowSep, cat.ViewerTitle, pinIcon, cat.ViewerBtnPin, rc.icons.CloseX, cat.BtnRemove)
		if len(rc.snap.StagedMedia) > limit {
			hint = fmt.Sprintf("+%d  ·  %s", len(rc.snap.StagedMedia)-limit, hint)
		}
		hr := db.newRow()
		hr.writeRaw(pal.Dim(hint))
		db.addRow(hr)
	} else {
		r := db.newRow()
		r.writeRaw(pal.Dim(cat.DrawerMediaEmpty))
		db.addRow(r)
	}
	db.addFooter()
}

func (db *drawerBuilder) buildGitDrawer() {
	rc := db.rc
	pal := rc.pal
	cat := db.cat
	br := rc.snap.Git.Branch
	if br == "" && rc.snap.Status != nil && rc.snap.Status.VCS != nil {
		br = rc.snap.Status.VCS.Branch
	}
	if br == "" {
		br = cat.GitNoBranch
	}
	copyBtn := db.makeBtn("drawer.git.copy", cat.BtnCopyBranch, pal.GitBranch, "", rc.copyURI(br), "", cat.DrawerGitCopyBranchTip)
	title := fmt.Sprintf("%s %s: %s (+%d/-%d · %d %s)", rc.icons.Git, cat.DrawerGitTitle, br, rc.snap.Git.AddedLines, rc.snap.Git.DeletedLines, rc.snap.Git.ChangedFiles, cat.UnitFiles)
	db.addHeader(title, copyBtn)

	if len(rc.snap.Git.ModifiedPaths) == 0 {
		r := db.newRow()
		if rc.snap.Git.Dirty {
			r.writeRaw(pal.FG(pal.GitDirty, cat.GitWorkingTreeDirty))
		} else {
			r.writeRaw(pal.FG(pal.OK, cat.GitWorkingTreeClean))
		}
		db.addRow(r)
	} else {
		limit := len(rc.snap.Git.ModifiedPaths)
		if limit > 5 {
			limit = 5
		}
		for i := 0; i < limit; i++ {
			fc := rc.snap.Git.ModifiedPaths[i]
			r := db.newRow()
			fullPath := fc.Path
			if rc.snap.Git.RepoRoot != "" && !strings.HasPrefix(fullPath, "/") {
				fullPath = rc.snap.Git.RepoRoot + "/" + fc.Path
			}
			stColor := pal.GitDirty
			switch fc.Status {
			case "A":
				stColor = pal.GitAdded
			case "D":
				stColor = pal.GitDeleted
			}
			r.writeRaw(pal.FG(stColor, padCell(fc.Status, 2)+" "))
			r.addPill(fmt.Sprintf("drawer.git.file.%d", i), width.Truncate(fc.Path, 38, "…"), pal.Project, "", rc.copyURI(fullPath), rc.copyURI(fc.Path), fullPath)
			if fc.Added > 0 || fc.Deleted > 0 {
				r.space()
				r.writeRaw(pal.FG(pal.GitAdded, fmt.Sprintf("+%d", fc.Added)) + pal.Dim("/") + pal.FG(pal.GitDeleted, fmt.Sprintf("-%d", fc.Deleted)))
			}
			db.addRow(r)
		}
	}
	db.addFooter()
}

func localizedWorkerState(cat i18n.Catalog, state string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "working", "running":
		return cat.StateWorking
	case "waiting":
		return cat.StateWaiting
	case "done", "completed":
		return cat.StateDone
	default:
		return state
	}
}

func (db *drawerBuilder) buildAgentsDrawer() {
	rc := db.rc
	pal := rc.pal
	cat := db.cat
	dashBtn := db.makeBtn("drawer.agents.dash", rc.icons.Dashboard+" "+cat.BtnDashboard, pal.Model, "", rc.actURI("dashboard/open"), "", cat.DrawerOpenFullDashTip)
	title := rc.icons.Swarm + " " + cat.DrawerAgentsTitle
	if rc.snap.Swarm.Title != "" {
		title += ": " + rc.snap.Swarm.Title
	}
	db.addHeader(title, dashBtn)

	rows := 0
	for i, w := range rc.snap.Swarm.Workers {
		if i >= 5 {
			break
		}
		rows++
		r := db.newRow()
		stCol := pal.Muted
		if w.State == "working" {
			stCol = pal.ToolRunning
		} else if w.State == "done" {
			stCol = pal.OK
		}
		r.writeRaw(pal.FG(stCol, fmt.Sprintf("● %s ", padCell(w.Name, 16))))
		r.writeRaw(pal.FG(pal.Agent, padCell(localizedWorkerState(cat, w.State), 10)+" "))
		if w.Task != "" {
			r.writeRaw(pal.Dim(width.Truncate(w.Task, 36, "…")))
		}
		db.addRow(r)
	}
	if rows == 0 && rc.snap.Status != nil {
		for i, sa := range rc.snap.Status.Subagents {
			if i >= 5 {
				break
			}
			rows++
			r := db.newRow()
			r.writeRaw(pal.FG(pal.Agent, fmt.Sprintf("● %s %s %s", padCell(sa.Name, 16), padCell(localizedWorkerState(cat, sa.Status), 10), sa.Model)))
			db.addRow(r)
		}
	}
	if rows == 0 {
		r := db.newRow()
		r.writeRaw(pal.Dim(cat.DrawerAgentsEmpty))
		db.addRow(r)
	}
	db.addFooter()
}

func (db *drawerBuilder) buildToolsDrawer() {
	rc := db.rc
	pal := rc.pal
	cat := db.cat
	db.addHeader(rc.icons.ToolRunning + " " + cat.DrawerToolsTitle)
	bodyStart := len(db.lines)

	for i, t := range rc.snap.Transcript.ActiveTools {
		if i >= 3 {
			break
		}
		r := db.newRow()
		r.writeRaw(pal.FG(pal.ToolRunning, fmt.Sprintf("%s %s %s", rc.icons.ToolRunning, padCell(t.Name, 14), width.Truncate(t.Target, 36, "…"))))
		db.addRow(r)
	}

	if len(rc.snap.Transcript.ToolCounts) > 0 {
		keys := make([]string, 0, len(rc.snap.Transcript.ToolCounts))
		for k := range rc.snap.Transcript.ToolCounts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		r := db.newRow()
		r.writeRaw(pal.Dim(cat.ToolsCompleted + ": "))
		for i, k := range keys {
			if i > 0 {
				r.writeRaw(pal.Dim(" · "))
			}
			r.writeRaw(pal.FG(pal.ToolDone, fmt.Sprintf("%s×%d", k, rc.snap.Transcript.ToolCounts[k])))
		}
		db.addRow(r)
	}

	for i, st := range rc.snap.Transcript.UpdateSteps {
		if i >= 4 {
			break
		}
		r := db.newRow()
		glyph := "○"
		col := pal.Muted
		switch st.Status {
		case "done":
			glyph = rc.icons.ToolDone
			col = pal.OK
		case "in_progress":
			glyph = rc.icons.StepActive
			col = pal.Accent
		case "failed":
			glyph = rc.icons.ToolError
			col = pal.Critical
		}
		r.writeRaw(pal.FG(col, glyph+" "+width.Truncate(st.Title, 52, "…")))
		db.addRow(r)
	}

	if len(db.lines) == bodyStart {
		r := db.newRow()
		r.writeRaw(pal.Dim(cat.DrawerToolsEmpty))
		db.addRow(r)
	}
	db.addFooter()
}

func (db *drawerBuilder) buildCheckpointsDrawer() {
	rc := db.rc
	pal := rc.pal
	cat := db.cat
	db.addHeader(rc.icons.Checkpoint + " " + cat.DrawerCheckpointsTitle)

	shown := 0
	for i := len(rc.snap.Checkpoints) - 1; i >= 0 && shown < 4; i-- {
		cp := rc.snap.Checkpoints[i]
		shown++
		r := db.newRow()
		sha := cp.CommitSHA
		if len(sha) > 7 {
			sha = sha[:7]
		}
		r.writeRaw(pal.FG(pal.Model, fmt.Sprintf("%s #%-3d ", cat.CheckpointTurn, cp.Turn)))
		r.writeRaw(pal.Dim(sha + " "))
		r.writeRaw(pal.Dim(padCell(cp.PromptPreview, 24) + " "))
		r.addButton(fmt.Sprintf("drawer.checkpoint.undo.%d", cp.Turn), rc.icons.Checkpoint+" "+cat.BtnUndo, pal.Accent, "", rc.actURI(fmt.Sprintf("checkpoint/undo/%d", cp.Turn)), "", fmt.Sprintf(cat.CheckpointRestoreTipFmt, cp.Turn))
		db.addRow(r)
	}

	for i, st := range rc.snap.Stashes {
		if i >= 2 {
			break
		}
		shown++
		r := db.newRow()
		r.writeRaw(pal.FG(pal.Stash, fmt.Sprintf("%s %s %s %s ", rc.icons.Stash, cat.StashLabel, padCell(st.ID, 8), padCell(st.Text, 20))))
		r.addButton("drawer.stash.pop."+st.ID, cat.BtnPop, pal.OK, "", rc.actURI("stash/pop/"+url.PathEscape(st.ID)), "", cat.StashPopTip)
		r.space()
		r.addButton("drawer.stash.rm."+st.ID, rc.icons.CloseX, pal.Critical, "", rc.actURI("stash/rm/"+url.PathEscape(st.ID)), "", cat.StashDeleteTip)
		db.addRow(r)
	}

	if shown == 0 {
		r := db.newRow()
		r.writeRaw(pal.Dim(cat.DrawerCheckpointsEmpty))
		db.addRow(r)
	}
	db.addFooter()
}

func (db *drawerBuilder) buildThemeDrawer() {
	rc := db.rc
	pal := rc.pal
	cat := db.cat
	studioBtn := db.makeBtn("drawer.theme.studio", rc.icons.Dashboard+" "+cat.BtnStudio, pal.Model, "", rc.actURI("dashboard/open/studio"), "", cat.DrawerOpenStudioTip)
	db.addHeader(rc.icons.Theme+" "+cat.DrawerThemeTitle, studioBtn)

	dot := "● "
	if rc.cfg.IconMode == core.IconModeASCII {
		dot = "* "
	}

	presetsLbl := cat.LabelPresets + ":"
	themesLbl := cat.LabelThemes + ":"
	langLbl := cat.LabelLanguage + ":"
	lblW := max(width.VisibleWidth(presetsLbl), max(width.VisibleWidth(themesLbl), width.VisibleWidth(langLbl))) + 1

	// Presets row
	rPreset := db.newRow()
	rPreset.writeRaw(pal.Dim(padCell(presetsLbl, lblW)))
	for i, p := range []core.Preset{core.PresetZen, core.PresetCompact, core.PresetStandard, core.PresetFull} {
		if i > 0 {
			rPreset.space()
		}
		col := pal.Muted
		lbl := string(p)
		if p == rc.preset {
			col = pal.OK
			lbl = dot + lbl
		}
		rPreset.addButton("drawer.preset."+string(p), lbl, col, "", rc.actURI("preset/set/"+string(p)), "", string(p))
	}
	db.addRow(rPreset)

	// Themes rows (4 per row so narrow drawers stay clean)
	for chunkStart := 0; chunkStart < len(core.BuiltInThemes); chunkStart += 4 {
		rTheme := db.newRow()
		if chunkStart == 0 {
			rTheme.writeRaw(pal.Dim(padCell(themesLbl, lblW)))
		} else {
			rTheme.writeRaw(strings.Repeat(" ", lblW))
		}
		end := chunkStart + 4
		if end > len(core.BuiltInThemes) {
			end = len(core.BuiltInThemes)
		}
		for i := chunkStart; i < end; i++ {
			tName := core.BuiltInThemes[i]
			if i > chunkStart {
				rTheme.space()
			}
			col := pal.Accent
			lbl := tName
			if tName == pal.Name {
				col = pal.OK
				lbl = dot + tName
			}
			rTheme.addButton("drawer.theme."+tName, lbl, col, "", rc.actURI("theme/set/"+tName), "", tName)
		}
		db.addRow(rTheme)
	}

	// Language row(s) with all 8 secondary-menu localization pills
	allLangs := i18n.AllLanguages()
	curLang := core.NormalizeLanguage(cat.Code)
	totalLangPillsW := 0
	for i, li := range allLangs {
		if i > 0 {
			totalLangPillsW++
		}
		pw := width.VisibleWidth(li.ShortLabel) + 2 // "[" + label + "]"
		if li.Code == curLang {
			pw += width.VisibleWidth(dot)
		}
		totalLangPillsW += pw
	}

	innerW := db.width - 4
	langsPerRow := len(allLangs)
	if innerW > 0 && lblW+totalLangPillsW > innerW {
		langsPerRow = 4
	}
	for chunkStart := 0; chunkStart < len(allLangs); chunkStart += langsPerRow {
		rLang := db.newRow()
		if chunkStart == 0 {
			rLang.writeRaw(pal.Dim(padCell(langLbl, lblW)))
		} else {
			rLang.writeRaw(strings.Repeat(" ", lblW))
		}
		end := chunkStart + langsPerRow
		if end > len(allLangs) {
			end = len(allLangs)
		}
		for i := chunkStart; i < end; i++ {
			li := allLangs[i]
			if i > chunkStart {
				rLang.space()
			}
			col := pal.Accent
			lbl := li.ShortLabel
			if li.Code == curLang {
				col = pal.OK
				lbl = dot + lbl
			}
			rLang.addButton("drawer.lang."+li.Code, lbl, col, "", rc.actURI("lang/set/"+li.Code), "", li.NativeName)
		}
		db.addRow(rLang)
	}

	// Scope note clarifying that localization applies strictly to drawers & dashboard
	if strings.TrimSpace(cat.LanguageScopeNote) != "" {
		rNote := db.newRow()
		if innerW >= lblW+28 {
			rNote.writeRaw(strings.Repeat(" ", lblW) + pal.Dim(cat.LanguageScopeNote))
		} else {
			rNote.writeRaw(pal.Dim(cat.LanguageScopeNote))
		}
		db.addRow(rNote)
	}

	db.addFooter()
}
