package dashboard

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/actions"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/i18n"
	"github.com/redpeak5421/antigravity-hud/internal/render"
	"github.com/redpeak5421/antigravity-hud/internal/term"
	"github.com/redpeak5421/antigravity-hud/internal/width"
)

type dashPalette struct {
	accent string
	muted  string
	ok     string
	warn   string
	orange string
	crit   string
	border string
	tabAct string
	hover  string
}

func themePalette(themeName string) dashPalette {
	switch strings.ToLower(strings.TrimSpace(themeName)) {
	case "grok-neon":
		return dashPalette{
			accent: "\x1b[38;2;0;245;212m",
			muted:  "\x1b[38;2;148;163;184m",
			ok:     "\x1b[38;2;52;211;153m",
			warn:   "\x1b[38;2;251;191;36m",
			orange: "\x1b[38;2;249;115;22m",
			crit:   "\x1b[38;2;244;63;94m",
			border: "\x1b[38;2;0;180;216m",
			tabAct: "\x1b[1;38;2;0;245;212m\x1b[4m",
			hover:  "\x1b[1;38;2;56;189;248m\x1b[4m",
		}
	case "catppuccin":
		return dashPalette{
			accent: "\x1b[38;2;203;166;247m",
			muted:  "\x1b[38;2;166;173;200m",
			ok:     "\x1b[38;2;166;227;161m",
			warn:   "\x1b[38;2;249;226;175m",
			orange: "\x1b[38;2;250;179;135m",
			crit:   "\x1b[38;2;243;139;168m",
			border: "\x1b[38;2;137;180;250m",
			tabAct: "\x1b[1;38;2;203;166;247m\x1b[4m",
			hover:  "\x1b[1;38;2;137;180;250m\x1b[4m",
		}
	case "tokyo-night":
		return dashPalette{
			accent: "\x1b[38;2;122;162;247m",
			muted:  "\x1b[38;2;169;177;214m",
			ok:     "\x1b[38;2;158;206;106m",
			warn:   "\x1b[38;2;224;175;104m",
			orange: "\x1b[38;2;255;158;100m",
			crit:   "\x1b[38;2;247;118;142m",
			border: "\x1b[38;2;86;95;137m",
			tabAct: "\x1b[1;38;2;122;162;247m\x1b[4m",
			hover:  "\x1b[1;38;2;125;207;255m\x1b[4m",
		}
	case "nord":
		return dashPalette{
			accent: "\x1b[38;2;136;192;208m",
			muted:  "\x1b[38;2;165;177;194m",
			ok:     "\x1b[38;2;163;190;140m",
			warn:   "\x1b[38;2;235;203;139m",
			orange: "\x1b[38;2;208;135;112m",
			crit:   "\x1b[38;2;191;97;106m",
			border: "\x1b[38;2;129;161;193m",
			tabAct: "\x1b[1;38;2;136;192;208m\x1b[4m",
			hover:  "\x1b[1;38;2;143;188;187m\x1b[4m",
		}
	case "gruvbox":
		return dashPalette{
			accent: "\x1b[38;2;250;189;47m",
			muted:  "\x1b[38;2;189;174;147m",
			ok:     "\x1b[38;2;184;187;38m",
			warn:   "\x1b[38;2;250;189;47m",
			orange: "\x1b[38;2;254;128;25m",
			crit:   "\x1b[38;2;251;73;52m",
			border: "\x1b[38;2;146;131;116m",
			tabAct: "\x1b[1;38;2;250;189;47m\x1b[4m",
			hover:  "\x1b[1;38;2;254;128;25m\x1b[4m",
		}
	case "light":
		return dashPalette{
			accent: "\x1b[38;2;2;132;199m",
			muted:  "\x1b[38;2;100;116;139m",
			ok:     "\x1b[38;2;5;150;105m",
			warn:   "\x1b[38;2;217;119;6m",
			orange: "\x1b[38;2;234;88;12m",
			crit:   "\x1b[38;2;225;29;72m",
			border: "\x1b[38;2;100;116;139m",
			tabAct: "\x1b[1;38;2;2;132;199m\x1b[4m",
			hover:  "\x1b[1;38;2;3;105;161m\x1b[4m",
		}
	case "zen-mono":
		return dashPalette{
			accent: "\x1b[1m",
			muted:  "\x1b[2m",
			ok:     "\x1b[37m",
			warn:   "\x1b[1m",
			orange: "\x1b[1m",
			crit:   "\x1b[1;31m",
			border: "\x1b[2m",
			tabAct: "\x1b[1m\x1b[4m",
			hover:  "\x1b[1m\x1b[4m",
		}
	default:
		return dashPalette{
			accent: "\x1b[38;2;56;189;248m",
			muted:  "\x1b[38;2;148;163;184m",
			ok:     "\x1b[38;2;52;211;153m",
			warn:   "\x1b[38;2;251;191;36m",
			orange: "\x1b[38;2;249;115;22m",
			crit:   "\x1b[38;2;244;63;94m",
			border: "\x1b[38;2;100;116;139m",
			tabAct: "\x1b[1;38;2;56;189;248m\x1b[4m",
			hover:  "\x1b[1;38;2;125;211;252m\x1b[4m",
		}
	}
}

func themeSwatchANSI(name string) string {
	switch name {
	case "antigravity":
		return "\x1b[38;2;56;189;248m█\x1b[38;2;52;211;153m█\x1b[38;2;251;191;36m█\x1b[0m"
	case "grok-neon":
		return "\x1b[38;2;0;245;212m█\x1b[38;2;249;115;22m█\x1b[38;2;244;63;94m█\x1b[0m"
	case "catppuccin":
		return "\x1b[38;2;203;166;247m█\x1b[38;2;166;227;161m█\x1b[38;2;249;226;175m█\x1b[0m"
	case "tokyo-night":
		return "\x1b[38;2;122;162;247m█\x1b[38;2;187;154;247m█\x1b[38;2;158;206;106m█\x1b[0m"
	case "nord":
		return "\x1b[38;2;136;192;208m█\x1b[38;2;129;161;193m█\x1b[38;2;163;190;140m█\x1b[0m"
	case "gruvbox":
		return "\x1b[38;2;250;189;47m█\x1b[38;2;184;187;38m█\x1b[38;2;254;128;25m█\x1b[0m"
	case "light":
		return "\x1b[38;2;2;132;199m█\x1b[38;2;5;150;105m█\x1b[38;2;217;119;6m█\x1b[0m"
	default:
		return "███"
	}
}

type rowWriter struct {
	col   int
	buf   strings.Builder
	rects []core.Rect
}

func (rw *rowWriter) text(s string) {
	rw.buf.WriteString(s)
	rw.col += term.VisibleWidth(s)
}

func (rw *rowWriter) button(id, styled, uri, rightURI, tip string) {
	w := term.VisibleWidth(styled)
	if uri != "" && w > 0 {
		rw.rects = append(rw.rects, core.Rect{
			X:         rw.col,
			Y:         0,
			W:         w,
			H:         1,
			ID:        id,
			ActionURI: uri,
			RightURI:  rightURI,
			Tooltip:   tip,
		})
	}
	rw.buf.WriteString(styled)
	rw.col += w
}

func padCell(s string, cols int) string {
	if cols <= 0 {
		return ""
	}
	return term.PadRightANSI(s, cols)
}

func truncCell(s string, cols int) string {
	if cols <= 0 {
		return ""
	}
	return width.Truncate(s, cols, "…")
}

func fitCell(s string, cols int) string {
	if cols <= 0 {
		return ""
	}
	return width.PadRight(width.Truncate(s, cols, "…"), cols)
}

func localizeAgentState(cat i18n.Catalog, raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "working", "running":
		return cat.StateWorking
	case "waiting":
		return cat.StateWaiting
	case "done", "completed":
		return cat.StateDone
	default:
		return strings.TrimSpace(raw)
	}
}

// RenderFrame renders the complete 4-Tab Command Center (and Full-Viewport Image Lightbox)
// for state into (cols x height) cells, populating exact spatial core.Rect hit-targets for
// every clickable tab, button, session, media item, preview canvas, Lightbox control, and Studio widget.
func RenderFrame(state *State, cols, height int) core.RenderOutput {
	if state == nil {
		state = NewState(Options{})
	}
	if cols < 60 {
		cols = 100
	}
	if height < 14 {
		height = 28
	}
	if state.Snap == nil {
		state.Reload()
	}

	cat := state.catalog()
	pal := themePalette(state.Snap.Config.Theme)
	innerW := cols - 4

	var lines []string
	var rects []core.Rect

	addFramedRow := func(rw *rowWriter) {
		y := len(lines)
		line := pal.border + "│ " + term.SeqResetSGR +
			term.PadRightANSI(rw.buf.String(), innerW) +
			pal.border + " │" + term.SeqResetSGR
		lines = append(lines, line)
		for _, r := range rw.rects {
			if r.ActionURI == "" || r.X >= innerW {
				continue
			}
			if r.X+r.W > innerW {
				r.W = innerW - r.X
			}
			if r.W <= 0 {
				continue
			}
			r.X += 2
			r.Y = y
			rects = append(rects, r)
		}
	}

	// Row 0: Top Outer Border (exact cell width == cols across all 8 languages)
	title := " ✦ " + cat.DashTitle + " "
	if term.VisibleWidth(title) > cols-4 {
		title = " " + truncCell("✦ "+cat.DashTitle, cols-6) + " "
	}
	remTop := max(0, cols-2-term.VisibleWidth(title))
	lines = append(lines, pal.border+"┌"+pal.accent+title+pal.border+strings.Repeat("─", remTop)+"┐"+term.SeqResetSGR)

	// Row 1: Clickable 4-Tab Navigation Bar + [🔄 Refresh] + [✕ Quit] (responsive for 80..200+ cols)
	tabRow := &rowWriter{}
	tabDefs := []struct {
		num   int
		full  string
		short string
	}{
		{1, " " + cat.DashTab1Full + " ", cat.DashTab1Short},
		{2, " " + cat.DashTab2Full + " ", cat.DashTab2Short},
		{3, " " + cat.DashTab3Full + " ", cat.DashTab3Short},
		{4, " " + cat.DashTab4Full + " ", cat.DashTab4Short},
	}
	fullRefLbl := "[🔄 " + cat.BtnRefresh + "]"
	fullQuitLbl := "[✕ " + cat.BtnQuit + "]"
	fullTabsW := 0
	for _, td := range tabDefs {
		fullTabsW += term.VisibleWidth(td.full) + 1
	}
	fullRightW := term.VisibleWidth(fullRefLbl) + 1 + term.VisibleWidth(fullQuitLbl)
	compactTabs := fullTabsW+fullRightW > innerW

	for _, td := range tabDefs {
		st := pal.muted
		if state.ActiveTab == td.num {
			st = pal.tabAct
		}
		lbl := td.full
		if compactTabs {
			lbl = td.short
		}
		tabRow.button(
			fmt.Sprintf("tab:%d", td.num),
			st+lbl+term.SeqResetSGR,
			fmt.Sprintf("dash://tab/%d", td.num),
			"",
			fmt.Sprintf(cat.DrawerSwitchTipFmt, strings.TrimSpace(td.full)),
		)
		tabRow.text(" ")
	}
	refLbl, quitLbl := fullRefLbl, fullQuitLbl
	if compactTabs {
		refLbl, quitLbl = "[↻]", "[✕]"
	}
	rightW := term.VisibleWidth(refLbl) + 1 + term.VisibleWidth(quitLbl)
	spacer := innerW - tabRow.col - rightW
	if spacer > 0 {
		tabRow.text(strings.Repeat(" ", spacer))
	}
	tabRow.button("btn:refresh", pal.ok+refLbl+term.SeqResetSGR, "dash://refresh", "", cat.DashRefreshTip)
	tabRow.text(" ")
	tabRow.button("btn:quit", pal.crit+quitLbl+term.SeqResetSGR, "dash://quit", "", cat.DashQuitTip)
	addFramedRow(tabRow)

	// Row 2: Divider
	lines = append(lines, pal.border+"├"+strings.Repeat("─", cols-2)+"┤"+term.SeqResetSGR)

	// Body Rows budget: height - 5 (top border, tab bar, divider, footer help, bottom border)
	bodyMax := max(6, height-5)
	inLightbox := state.ActiveTab == TabGitMedia && state.MediaZoomOpen
	var bodyRows []*rowWriter
	if inLightbox {
		bodyRows = renderTabMediaLightbox(state, innerW, bodyMax, pal, cat)
	} else {
		switch state.ActiveTab {
		case TabSwarmSessions:
			bodyRows = renderTabSwarmSessions(state, innerW, pal, cat)
		case TabContextXRay:
			bodyRows = renderTabContextXRay(state, innerW, pal, cat)
		case TabGitMedia:
			bodyRows = renderTabGitMedia(state, innerW, pal, cat)
		case TabThemeStudio:
			bodyRows = renderTabThemeStudio(state, innerW, pal, cat)
		}
	}

	state.lastBodyRows = len(bodyRows)
	state.lastBodyMax = bodyMax
	off := state.ScrollOffset
	if inLightbox {
		off = 0
	} else {
		maxOff := max(0, len(bodyRows)-bodyMax)
		if off > maxOff {
			off = maxOff
			state.ScrollOffset = maxOff
		}
		if off < 0 {
			off = 0
			state.ScrollOffset = 0
		}
	}
	visibleBody := bodyRows[off:min(len(bodyRows), off+bodyMax)]
	for _, br := range visibleBody {
		addFramedRow(br)
	}
	for len(lines) < height-2 {
		addFramedRow(&rowWriter{})
	}

	// Row height-2: Status Banner + Context-Aware Keyboard Help Bar
	help := &rowWriter{}
	banner := state.StatusBanner
	if banner == "" && state.Snap.UI.ToastMessage != "" {
		banner = state.Snap.UI.ToastMessage
	}
	if banner != "" {
		help.text(pal.ok + "✓ " + banner + term.SeqResetSGR + "  │  ")
	}
	footerHelp := cat.DashFooterHelp
	switch {
	case inLightbox:
		footerHelp = cat.DashLightboxFooterHelp
	case state.ActiveTab == TabGitMedia:
		footerHelp = cat.DashTab3FooterHelp
	}
	help.text(pal.muted + footerHelp + term.SeqResetSGR)
	addFramedRow(help)

	// Row height-1: Bottom Border
	lines = append(lines, pal.border+"└"+strings.Repeat("─", cols-2)+"┘"+term.SeqResetSGR)

	// Apply pure-foreground + underline hover highlight across hovered clickable spatial Rect(s)
	if state.HoveredID != "" {
		for _, r := range rects {
			if r.ID != state.HoveredID || r.ActionURI == "" {
				continue
			}
			for dy := 0; dy < max(1, r.H); dy++ {
				ry := r.Y + dy
				if ry >= 0 && ry < len(lines) {
					hPrefix := pal.hover
					// On 24-bit half-block image rows, preserve pixel colors and add pure underline.
					if strings.Contains(lines[ry], "▀") && strings.Contains(lines[ry], "\x1b[38;2;") {
						hPrefix = "\x1b[4m"
					}
					lines[ry] = term.HighlightCellSpan(lines[ry], r.X, r.W, hPrefix)
				}
			}
		}
	}

	out := core.RenderOutput{
		Lines: lines,
		Text:  strings.Join(lines, "\n"),
		Rects: rects,
		Width: cols,
	}
	state.LastOutput = out
	return out
}

func renderTabSwarmSessions(state *State, innerW int, pal dashPalette, cat i18n.Catalog) []*rowWriter {
	var rows []*rowWriter
	newRow := func() *rowWriter {
		r := &rowWriter{}
		rows = append(rows, r)
		return r
	}

	snap := state.Snap
	sw := snap.Swarm
	compact := innerW < 96

	// Compute active/working/waiting/done counts strictly from THIS conversation's swarm/subagents.
	workingCnt, waitingCnt, doneCnt := sw.WorkingCount, sw.WaitingCount, sw.DoneCount
	if len(sw.Workers) == 0 && snap.Status != nil && len(snap.Status.Subagents) > 0 {
		for _, sa := range snap.Status.Subagents {
			switch strings.ToLower(strings.TrimSpace(sa.Status)) {
			case "working", "running":
				workingCnt++
			case "done", "completed":
				doneCnt++
			default:
				waitingCnt++
			}
		}
	}

	// Section 1: Compact Current Conversation Identity Header (strictly scoped to current session)
	var idParts []string
	idParts = append(idParts, shortID(firstStr(state.SessionID, snap.ConversationID, "default")))
	if snap.Status != nil {
		if t := strings.TrimSpace(snap.Status.ConversationTitle); t != "" {
			idParts = append(idParts, t)
		}
		if snap.Status.Model != nil && strings.TrimSpace(snap.Status.Model.DisplayName) != "" {
			idParts = append(idParts, strings.TrimSpace(snap.Status.Model.DisplayName))
		}
		if st := strings.TrimSpace(snap.Status.AgentState); st != "" {
			idParts = append(idParts, localizeAgentState(cat, st))
		}
		if snap.Status.ContextWindow != nil && snap.Status.ContextWindow.UsedPercentage != nil {
			idParts = append(idParts, fmt.Sprintf("%s %.0f%%", cat.LabelCtx, *snap.Status.ContextWindow.UsedPercentage))
		}
	}
	if snap.Transcript.StepCount > 0 {
		idParts = append(idParts, fmt.Sprintf("%s %d", cat.LabelSteps, snap.Transcript.StepCount))
	}
	h1 := newRow()
	h1Text := fmt.Sprintf("▸ %s: %s", cat.Tab1LocalAgents, strings.Join(idParts, " · "))
	h1.text(pal.accent + truncCell(h1Text, innerW) + term.SeqResetSGR)

	newRow() // spacer

	// Section 2: Current Conversation Swarm Roster & Subagents ONLY
	h2 := newRow()
	rosterHdr := fmt.Sprintf("▸ %s: %s (%d %s · %d %s · %d %s)",
		cat.Tab1SwarmHeader, firstStr(sw.Title, cat.Tab1LocalAgents),
		workingCnt, cat.StateWorking, waitingCnt, cat.StateWaiting, doneCnt, cat.StateDone)
	h2.text(pal.accent + truncCell(rosterHdr, innerW) + term.SeqResetSGR)
	if sw.Goal != "" {
		g := newRow()
		g.text(pal.muted + "  " + truncCell(cat.Tab1GoalLabel+": "+sw.Goal, max(12, innerW-2)) + term.SeqResetSGR)
	}

	if len(sw.Workers) == 0 && snap.Status != nil && len(snap.Status.Subagents) > 0 {
		saNameW := 18
		saStateW := 10
		if compact {
			saNameW = 14
			saStateW = 8
		}
		for i, sa := range snap.Status.Subagents {
			rw := newRow()
			cursorMark := "  "
			if i == state.Cursor {
				cursorMark = pal.accent + "▶ " + term.SeqResetSGR
			}
			icon := pal.ok + "●"
			switch strings.ToLower(strings.TrimSpace(sa.Status)) {
			case "working", "running":
				icon = pal.warn + "⟳"
			case "waiting":
				icon = pal.muted + "◌"
			}
			prefix := cursorMark + icon + term.SeqResetSGR + " " +
				fitCell(sa.Name, saNameW) + "  " +
				fitCell(localizeAgentState(cat, sa.Status), saStateW) + "  "
			modelBudget := max(8, innerW-term.VisibleWidth(prefix))
			rw.text(prefix + truncCell(sa.Model, modelBudget))
		}
	} else if len(sw.Workers) == 0 {
		re := newRow()
		re.text(pal.muted + "  " + truncCell(cat.Tab1NoSwarmWorkers, max(12, innerW-2)) + term.SeqResetSGR)
	} else {
		inspectLbl := "[" + cat.BtnInspect + "]"
		inspectW := term.VisibleWidth(inspectLbl)
		wNameW := 18
		wStateW := 9
		wModelW := 16
		if compact {
			wNameW = 14
			wStateW = 8
			wModelW = 12
		}
		for i, w := range sw.Workers {
			rw := newRow()
			cursorMark := "  "
			if i == state.Cursor {
				cursorMark = pal.accent + "▶ " + term.SeqResetSGR
			}
			icon := pal.ok + "●"
			switch strings.ToLower(strings.TrimSpace(w.State)) {
			case "working":
				icon = pal.warn + "⟳"
			case "waiting":
				icon = pal.muted + "◌"
			}
			wPrefix := cursorMark + icon + term.SeqResetSGR + " " +
				fitCell(w.Name, wNameW) + "  " +
				fitCell(localizeAgentState(cat, w.State), wStateW) + "  " +
				fitCell(w.Model, wModelW) + "  "
			taskBudget := innerW - term.VisibleWidth(wPrefix) - 1
			if w.ConversationID != "" {
				taskBudget -= inspectW + 1
			}
			if w.ConversationID != "" {
				if taskBudget > 4 {
					rw.text(wPrefix + fitCell(w.Task, taskBudget) + " ")
				} else {
					rw.text(term.TruncateANSI(wPrefix, max(12, innerW-inspectW-2)) + " ")
				}
				rw.button(fmt.Sprintf("swarm:worker:%d", i), pal.accent+inspectLbl+term.SeqResetSGR,
					"dash://session/select/"+w.ConversationID, "", cat.BtnInspect+" "+w.Name)
			} else if taskBudget > 4 {
				rw.text(wPrefix + fitCell(w.Task, taskBudget))
			} else {
				rw.text(term.TruncateANSI(wPrefix, innerW))
			}
		}
	}

	if len(sw.RecentMessages) > 0 {
		newRow()
		hb := newRow()
		boardHdr := fmt.Sprintf("▸ %s (%s #%d)", cat.Tab1BoardFeedHeader, cat.Tab1HeadLabel, sw.RecentBoardSeq)
		hb.text(pal.accent + truncCell(boardHdr, innerW) + term.SeqResetSGR)
		agentW := 16
		if compact {
			agentW = 12
		}
		for _, msg := range sw.RecentMessages {
			rm := newRow()
			cleanTxt := strings.ReplaceAll(msg.Text, "\n", " ")
			seqTxt := fmt.Sprintf("#%d", msg.Seq)
			msgPrefix := "  " + pal.muted + seqTxt + term.SeqResetSGR + " @" + fitCell(msg.Agent, agentW) + " "
			rm.text(msgPrefix + truncCell(cleanTxt, max(12, innerW-term.VisibleWidth(msgPrefix))))
		}
	}

	return rows
}

func renderTabContextXRay(state *State, innerW int, pal dashPalette, cat i18n.Catalog) []*rowWriter {
	var rows []*rowWriter
	newRow := func() *rowWriter {
		r := &rowWriter{}
		rows = append(rows, r)
		return r
	}

	snap := state.Snap
	inTok, outTok, cacheRead, cacheCreate, maxTok := 0, 0, 0, 0, 200000
	pct := 0.0
	if snap.Status != nil && snap.Status.ContextWindow != nil {
		cw := snap.Status.ContextWindow
		inTok = cw.TotalInputTokens
		outTok = cw.TotalOutputTokens
		if cw.ContextWindowSize > 0 {
			maxTok = cw.ContextWindowSize
		}
		if cw.UsedPercentage != nil {
			pct = *cw.UsedPercentage
		} else if maxTok > 0 {
			pct = float64(inTok+outTok) * 100.0 / float64(maxTok)
		}
		if cw.CurrentUsage != nil {
			cacheRead = cw.CurrentUsage.CacheReadInputTokens
			cacheCreate = cw.CurrentUsage.CacheCreationInputTokens
		}
	}

	h1 := newRow()
	h1.text(pal.accent + "▸ " + cat.Tab2ContextHeader + " " + term.SeqResetSGR)
	h1.button("xray:copy", pal.ok+"[📋 "+cat.BtnCopyDiagnostics+"]"+term.SeqResetSGR,
		dashActionURI(state.SessionID, fmt.Sprintf("copy?text=Context+%.1f%%25+(%d/%d+tokens)", pct, inTok+outTok, maxTok)),
		"", cat.Tab2CopyReportTip)

	pctCol := pal.ok
	switch {
	case pct >= 90:
		pctCol = pal.crit
	case pct >= 80:
		pctCol = pal.orange
	case pct >= 60:
		pctCol = pal.warn
	}

	labelColW := max(
		term.VisibleWidth(cat.Tab2Utilization+":"),
		term.VisibleWidth(cat.Tab2FreshInput+":"),
		term.VisibleWidth(cat.Tab2CacheRead+":"),
		term.VisibleWidth(cat.Tab2ModelOutput+":"),
	)
	utilBarW := 28
	barW := 20
	if innerW < 96 {
		utilBarW = 18
		barW = 14
	}

	rBar := newRow()
	rBar.text("  " + padCell(cat.Tab2Utilization+":", labelColW) + "  " +
		pctCol + asciiMeter(pct, utilBarW) + fmt.Sprintf("  %5.1f%%", pct) + term.SeqResetSGR +
		fmt.Sprintf("  (%d / %d %s)", inTok+outTok, maxTok, cat.UnitTokens))

	totalBreak := max(1, inTok+cacheRead+cacheCreate+outTok)
	inPct := float64(inTok) * 100 / float64(totalBreak)
	cachePct := float64(cacheRead) * 100 / float64(totalBreak)
	outPct := float64(outTok) * 100 / float64(totalBreak)

	rIn := newRow()
	rIn.text("  " + padCell(cat.Tab2FreshInput+":", labelColW) + "  " +
		pal.accent + asciiMeter(inPct, barW) + term.SeqResetSGR +
		fmt.Sprintf("  %8d %s (%4.1f%%)", inTok, cat.UnitTokShort, inPct))

	rCache := newRow()
	rCache.text("  " + padCell(cat.Tab2CacheRead+":", labelColW) + "  " +
		pal.ok + asciiMeter(cachePct, barW) + term.SeqResetSGR +
		fmt.Sprintf("  %8d %s (%4.1f%%) · %s: %d %s", cacheRead, cat.UnitTokShort, cachePct, cat.Tab2CacheCreation, cacheCreate, cat.UnitTokShort))

	rOut := newRow()
	rOut.text("  " + padCell(cat.Tab2ModelOutput+":", labelColW) + "  " +
		pal.warn + asciiMeter(outPct, barW) + term.SeqResetSGR +
		fmt.Sprintf("  %8d %s (%4.1f%%) · %s: %.1f %s", outTok, cat.UnitTokShort, outPct, cat.Tab2Velocity, snap.Transcript.TokPerSec, cat.UnitTokPerSec))

	newRow()
	h2 := newRow()
	h2.text(pal.accent + "▸ " + cat.Tab2CompactionHeader + term.SeqResetSGR)

	thresh := snap.Transcript.AutoCompactThresholdPct
	if thresh <= 0 {
		thresh = 80
	}
	rf := newRow()
	if snap.Transcript.EstTurnsToCompact > 0 {
		rf.text(fmt.Sprintf("  %s: %.0f%%  ·  %s: +%d %s  ·  %s%s%s",
			cat.Tab2AutoCompactTarget, thresh,
			cat.Tab2AvgDelta, snap.Transcript.AvgTurnDelta, cat.UnitTokPerTurn,
			pal.warn, fmt.Sprintf(cat.Tab2TurnsRemainingFmt, snap.Transcript.EstTurnsToCompact), term.SeqResetSGR))
	} else {
		rf.text(fmt.Sprintf("  %s: %.0f%%  ·  %s", cat.Tab2AutoCompactTarget, thresh, cat.Tab2HeadroomOK))
	}

	if len(snap.Transcript.TurnTokenHistory) > 0 {
		rs := newRow()
		rs.text("  " + cat.Tab2TurnSparkline + ": " + pal.accent + brailleSparkline(snap.Transcript.TurnTokenHistory) + term.SeqResetSGR)
	}

	newRow()
	h3 := newRow()
	h3.text(pal.accent + "▸ " + cat.Tab2TopHogsHeader + term.SeqResetSGR)
	if len(snap.Transcript.TopTokenHogs) == 0 {
		re := newRow()
		re.text(pal.muted + "  " + cat.Tab2NoHogs + term.SeqResetSGR)
	} else {
		openLbl := "[" + cat.BtnOpenInIDE + "]"
		openW := term.VisibleWidth(openLbl)
		for i, hog := range snap.Transcript.TopTokenHogs {
			rh := newRow()
			prefix := fmt.Sprintf("  #%d [%s %-3d · %s]  +%7d %s  ",
				i+1, cat.LabelStep, hog.StepIndex, fitCell(hog.Kind, 6), hog.Tokens, cat.UnitTokShort)
			lblBudget := innerW - term.VisibleWidth(prefix) - 1
			if hog.Path != "" {
				lblBudget -= openW + 1
			}
			rh.text(prefix + fitCell(hog.Label, max(10, lblBudget)) + " ")
			if hog.Path != "" {
				edURI := actions.BuildEditorURI(snap.Config.PreferredEditor, hog.Path, 0)
				rh.button(fmt.Sprintf("hog:open:%d", i), pal.accent+openLbl+term.SeqResetSGR, edURI, "", cat.BtnOpen+" "+hog.Path)
			}
		}
	}

	// Section 4: Plan & Model Usage Quota (5h + Weekly across model groups)
	newRow()
	qa := render.AnalyzeQuota(snap.Status, time.Now())
	hq := newRow()
	qTitle := "▸ " + cat.Tab2QuotaHeader
	if qa.RawPlanTier != "" {
		qTitle += " (" + qa.RawPlanTier + ")"
	}
	hq.text(pal.accent + qTitle + term.SeqResetSGR)

	if !qa.HasData() {
		rq := newRow()
		rq.text(pal.muted + "  " + cat.QuotaEmpty + term.SeqResetSGR)
	} else {
		quotaColor := func(pct float64) string {
			switch {
			case pct <= 10:
				return pal.crit
			case pct <= 30:
				return pal.warn
			default:
				return pal.ok
			}
		}
		qLabelW := max(11, term.VisibleWidth(cat.QuotaWeekLimit), term.VisibleWidth(cat.QuotaFiveHourLimit))
		for _, g := range qa.Groups {
			for _, ex := range g.ExtraBuckets {
				qLabelW = max(qLabelW, term.VisibleWidth(ex.Label))
			}
		}
		qBarW := 20
		if innerW < 92 {
			qBarW = 14
		}
		addQuotaWindowRow := func(label string, w *render.QuotaWindow) {
			if w == nil {
				return
			}
			rw := newRow()
			qCol := quotaColor(w.Pct)
			statusTxt := ""
			if w.UnusedFull {
				statusTxt = pal.muted + cat.QuotaAvailable + term.SeqResetSGR
			} else if w.ResetSec > 0 {
				statusTxt = pal.muted + "↻ " + render.FormatDurationSpaced(w.ResetSec) + term.SeqResetSGR
			}
			paceTxt := pal.ok + "▲" + cat.QuotaPaceSafe + term.SeqResetSGR
			if !w.PaceSafe {
				paceTxt = pal.warn + "▼" + cat.QuotaPaceFast + term.SeqResetSGR
			}
			rw.text("    " + padCell(label, qLabelW) + " " +
				qCol + asciiMeter(w.Pct, qBarW) + fmt.Sprintf("  %6.2f%%", w.Pct) + term.SeqResetSGR +
				"  " + statusTxt + "  " + paceTxt)
		}

		for _, g := range qa.Groups {
			rg := newRow()
			tag := ""
			if g.Active {
				tag = " " + pal.ok + "▸ " + cat.QuotaActiveBadge + term.SeqResetSGR
			}
			prefix := "  " + pal.accent + g.Title + term.SeqResetSGR + tag + "  "
			descW := max(12, innerW-term.VisibleWidth(prefix)-2)
			rg.text(prefix + pal.muted + "(" + truncCell(g.ModelsDesc, descW) + ")" + term.SeqResetSGR)
			addQuotaWindowRow(cat.QuotaWeekLimit, g.Weekly)
			addQuotaWindowRow(cat.QuotaFiveHourLimit, g.FiveHour)
			for i := range g.ExtraBuckets {
				ex := g.ExtraBuckets[i]
				addQuotaWindowRow(ex.Label, &ex)
			}
		}
		if qa.CreditsRemaining != nil || qa.BankedResets > 0 {
			rf := newRow()
			var extra []string
			if qa.CreditsRemaining != nil {
				extra = append(extra, fmt.Sprintf("%s: %s%d%s", cat.QuotaCredits, pal.accent, *qa.CreditsRemaining, term.SeqResetSGR))
			}
			if qa.BankedResets > 0 {
				claim := ""
				if qa.BankedClaimable > 0 {
					claim = " " + fmt.Sprintf(cat.QuotaClaimableFmt, qa.BankedClaimable)
				}
				extra = append(extra, fmt.Sprintf("%s: %s%d%s%s", cat.QuotaBankedResets, pal.ok, qa.BankedResets, term.SeqResetSGR, claim))
			}
			rf.text("  " + strings.Join(extra, "  ·  "))
		}
	}

	return rows
}

func renderTabGitMedia(state *State, innerW int, pal dashPalette, cat i18n.Catalog) []*rowWriter {
	var rows []*rowWriter
	newRow := func() *rowWriter {
		r := &rowWriter{}
		rows = append(rows, r)
		return r
	}

	snap := state.Snap
	convID := state.SessionID
	entries := state.MediaEntries()
	pastedCount, stagedCount := 0, 0
	for _, e := range entries {
		if e.Kind == "pasted" {
			pastedCount++
		} else {
			stagedCount++
		}
	}

	// Section 1: Git Diff & Modified Files
	hg := newRow()
	hg.text(pal.accent + fmt.Sprintf("▸ %s (%s · +%d/-%d · %d %s) ",
		cat.Tab3GitHeader, firstStr(snap.Git.Branch, cat.GitNoBranch),
		snap.Git.AddedLines, snap.Git.DeletedLines, len(snap.Git.ModifiedPaths), cat.UnitFiles) + term.SeqResetSGR)
	if snap.Git.Branch != "" {
		hg.button("git:copy-branch", pal.ok+"[📋 "+cat.BtnCopyBranch+"]"+term.SeqResetSGR,
			dashActionURI(convID, "copy?text="+url.QueryEscape(snap.Git.Branch)), "", cat.DrawerGitCopyBranchTip)
	}

	filePathW := min(38, max(16, innerW-24))
	for i, fc := range snap.Git.ModifiedPaths {
		if i >= 3 {
			break
		}
		rf := newRow()
		full := fc.Path
		if snap.Git.RepoRoot != "" && !filepath.IsAbs(full) {
			full = filepath.Join(snap.Git.RepoRoot, fc.Path)
		}
		edURI := actions.BuildEditorURI(snap.Config.PreferredEditor, full, fc.FirstLine)
		rf.text("  ")
		rf.button(fmt.Sprintf("git:file:%d", i),
			pal.accent+"["+fc.Status+"] "+fitCell(fc.Path, filePathW)+term.SeqResetSGR,
			edURI, dashActionURI(convID, "copy?text="+url.QueryEscape(fc.Path)), cat.BtnOpenInIDE)
		rf.text(fmt.Sprintf("  %s+%d%s / %s-%d%s", pal.ok, fc.Added, term.SeqResetSGR, pal.crit, fc.Deleted, term.SeqResetSGR))
	}

	// Section 2: Checkpoints [Undo]
	hc := newRow()
	hc.text(pal.accent + fmt.Sprintf("▸ %s (/undo · %d %s)", cat.Tab3CheckpointsHeader, len(snap.Checkpoints), cat.UnitSnapshots) + term.SeqResetSGR)
	if len(snap.Checkpoints) == 0 {
		rc := newRow()
		rc.text(pal.muted + "  " + cat.Tab3NoCheckpoints + term.SeqResetSGR)
	} else {
		for i := len(snap.Checkpoints) - 1; i >= max(0, len(snap.Checkpoints)-3); i-- {
			cp := snap.Checkpoints[i]
			rc := newRow()
			rc.text("  ")
			undoLbl := fmt.Sprintf("[↶ %s #%d]", cat.BtnUndo, cp.Turn)
			rc.button(fmt.Sprintf("chk:undo:%d", cp.Turn), pal.warn+undoLbl+term.SeqResetSGR,
				dashActionURI(convID, fmt.Sprintf("checkpoint/undo/%d", cp.Turn)), "",
				fmt.Sprintf(cat.CheckpointRestoreWorkspaceTipFmt, cp.Turn))
			metaTxt := fmt.Sprintf("  %s  (%d %s)  ", cp.Timestamp.Format("15:04:05"), len(cp.FilesChanged), cat.UnitFiles)
			rc.text(metaTxt + truncCell(cp.PromptPreview, max(12, innerW-rc.col-term.VisibleWidth(metaTxt))))
		}
	}

	// Section 3: Pre-Send Media Gallery (Staged & Pasted Before Submit) & Right-Pane 24-bit Preview
	hm := newRow()
	clearBtnLbl := "[🗑 " + cat.BtnClearAll + "]"
	clearBtnW := 0
	if len(entries) > 0 {
		clearBtnW = term.VisibleWidth(clearBtnLbl) + 1
	}
	fullMediaHdr := fmt.Sprintf("▸ %s (%d · %d %s · %d %s)",
		cat.Tab3MediaHeader, len(entries), pastedCount, cat.MediaPasted, stagedCount, cat.MediaStaged)
	if len(entries) == 0 {
		fullMediaHdr = fmt.Sprintf("▸ %s (0)", cat.Tab3MediaHeader)
	}
	if term.VisibleWidth(fullMediaHdr)+clearBtnW > innerW {
		fullMediaHdr = fmt.Sprintf("▸ %s (%d)", cat.Tab3MediaHeader, len(entries))
	}
	hm.text(pal.accent + truncCell(fullMediaHdr, max(12, innerW-clearBtnW)) + " " + term.SeqResetSGR)
	if len(entries) > 0 {
		hm.button("media:clear-all", pal.crit+clearBtnLbl+term.SeqResetSGR,
			"dash://media/clear_all", "", cat.BtnClearAll)
	}

	if snap.Clipboard != nil && snap.Clipboard.HasImage {
		rcl := newRow()
		rcl.text(fmt.Sprintf("  📋 %s: %dx%d (%s · ~%d %s) ",
			cat.MediaClipboard, snap.Clipboard.Width, snap.Clipboard.Height,
			fmtBytes(snap.Clipboard.Bytes), snap.Clipboard.EstTokens, cat.UnitTokShort))
		rcl.button("clip:opt", pal.accent+"[⚡ "+cat.BtnOptimizeClip+"]"+term.SeqResetSGR,
			dashActionURI(convID, "clip/optimize"), "", cat.DrawerMediaClipCompressTip)
		rcl.text(" ")
		rcl.button("clip:clear", pal.crit+"[× "+cat.BtnClear+"]"+term.SeqResetSGR,
			dashActionURI(convID, "clip/clear"), "", cat.DrawerMediaClipClearTip)
	}
	if snap.RecentScreenshot != nil && snap.RecentScreenshot.Path != "" {
		rss := newRow()
		rss.text("  📸 " + cat.MediaRecentScreenshot + ": " + truncCell(snap.RecentScreenshot.Name, max(12, innerW-36)) + " ")
		rss.button("shot:stage", pal.ok+"[+ "+cat.BtnStage+"]"+term.SeqResetSGR,
			dashActionURI(convID, "stage/add-screenshot?path="+url.QueryEscape(snap.RecentScreenshot.Path)), "", cat.BtnStage)
	}

	// Left-Right Split: Unified Media List | Live 24-bit Thumbnail Preview Canvas
	previewCols := 30
	if innerW < 96 {
		previewCols = 22
	}
	leftW := max(36, innerW-previewCols-3)
	previewCols = max(14, innerW-leftW-3)

	previewLines, previewHasImage := buildThumbnailSlotLines(state, entries, previewCols, 6, pal, cat)
	canZoom := previewHasImage && len(entries) > 0

	maxSplitRows := max(len(entries), len(previewLines)+1)
	if maxSplitRows < 5 {
		maxSplitRows = 5
	}
	selIdx := min(max(0, state.SelectedMedia), max(0, len(entries)-1))

	for idx := 0; idx < maxSplitRows; idx++ {
		rs := newRow()
		var left rowWriter
		if idx < len(entries) {
			e := entries[idx]
			selMark := "  "
			nameStyle := pal.accent
			if idx == selIdx {
				selMark = pal.ok + "▶ " + term.SeqResetSGR
				nameStyle = pal.ok
			}
			left.text(selMark)
			left.button(
				fmt.Sprintf("media:view:%d", idx),
				pal.accent+"[👁]"+term.SeqResetSGR,
				fmt.Sprintf("dash://media/select/%d", idx),
				"",
				cat.BtnPreview+" "+e.Name,
			)
			left.text(" ")
			left.button(
				fmt.Sprintf("media:zoom:%d", idx),
				pal.ok+"[🔍]"+term.SeqResetSGR,
				fmt.Sprintf("dash://media/zoom/%d", idx),
				"",
				cat.DrawerMediaZoomTip,
			)
			left.text(" ")
			left.button(
				"media:rm:"+e.ID,
				pal.crit+"[×]"+term.SeqResetSGR,
				fmt.Sprintf("dash://media/delete/%d", idx),
				"",
				cat.BtnDelete+" "+e.Name,
			)
			left.text(" ")

			badge := "[" + cat.MediaStaged + "]"
			badgeCol := pal.ok
			if e.Kind == "pasted" {
				badge = "[" + cat.MediaPasted + "]"
				badgeCol = pal.warn
			}

			meta := ""
			if e.Width > 0 && e.Height > 0 && leftW >= 62 {
				meta = fmt.Sprintf(" %dx%d %s ~%d%s", e.Width, e.Height, fmtBytes(e.Bytes), e.EstTokens, cat.UnitTokShort)
			} else if e.EstTokens > 0 {
				meta = fmt.Sprintf(" %s ~%d%s", fmtBytes(e.Bytes), e.EstTokens, cat.UnitTokShort)
			} else if e.Bytes > 0 {
				meta = " " + fmtBytes(e.Bytes)
			}

			badgeW := term.VisibleWidth(badge)
			metaW := term.VisibleWidth(meta)
			availForName := leftW - left.col - badgeW - 1 - metaW
			if availForName < 8 && meta != "" {
				shortMeta := " " + fmtBytes(e.Bytes)
				if e.Bytes > 0 && leftW-left.col-badgeW-1-term.VisibleWidth(shortMeta) >= 8 {
					meta = shortMeta
					metaW = term.VisibleWidth(meta)
					availForName = leftW - left.col - badgeW - 1 - metaW
				} else {
					meta = ""
					metaW = 0
					availForName = leftW - left.col - badgeW - 1
				}
			}

			rowDisp := badgeCol + badge + term.SeqResetSGR + " " + nameStyle + truncCell(e.Name, max(6, availForName)) + term.SeqResetSGR
			left.button(
				fmt.Sprintf("media:sel:%d", idx),
				rowDisp,
				fmt.Sprintf("dash://media/select/%d", idx),
				"",
				cat.BtnPreview+" "+e.Name,
			)
			if meta != "" && left.col+metaW <= leftW {
				left.text(pal.muted + meta + term.SeqResetSGR)
			}
		} else if idx == 0 && len(entries) == 0 {
			left.text(pal.muted + "  " + truncCell(cat.Tab3MediaEmpty, max(12, leftW-2)) + term.SeqResetSGR)
		}

		// Clip left column rects strictly to leftW so they never bleed into divider/preview pane
		for _, lr := range left.rects {
			if lr.X >= leftW {
				continue
			}
			if lr.X+lr.W > leftW {
				lr.W = leftW - lr.X
			}
			if lr.W > 0 {
				rs.rects = append(rs.rects, lr)
			}
		}
		rs.buf.WriteString(term.PadRightANSI(left.buf.String(), leftW))
		rs.col = leftW
		rs.text(pal.border + " │ " + term.SeqResetSGR)

		if idx == 0 {
			zoomBtn := "[🔍]"
			hdrMax := previewCols - 3
			if canZoom {
				hdrMax -= term.VisibleWidth(zoomBtn) + 1
			}
			rs.text(pal.accent + "🖼 " + truncCell(cat.Tab3PreviewHeader, max(6, hdrMax)) + term.SeqResetSGR)
			if canZoom {
				rs.text(" ")
				rs.button("media:zoom-btn", pal.ok+zoomBtn+term.SeqResetSGR,
					"dash://media/zoom_selected", "", cat.DrawerMediaZoomTip)
			}
		} else if idx-1 < len(previewLines) {
			pLine := term.PadRightANSI(previewLines[idx-1], previewCols)
			if canZoom {
				rs.button("media:preview-canvas", pLine, "dash://media/zoom_selected", "", cat.DrawerMediaZoomTip)
			} else {
				rs.text(pLine)
			}
		}
	}

	// Section 4: Prompt Stashes (when present)
	if len(snap.Stashes) > 0 {
		for _, st := range snap.Stashes[:min(2, len(snap.Stashes))] {
			rst := newRow()
			popLbl := "[" + cat.BtnPop + "]"
			rmLbl := "[×]"
			stPrefix := "  📦 " + cat.StashLabel + " " + st.ID + " ("
			textBudget := max(10, innerW-term.VisibleWidth(stPrefix)-term.VisibleWidth(popLbl)-term.VisibleWidth(rmLbl)-6)
			rst.text(stPrefix + truncCell(st.Text, textBudget) + ") ")
			rst.button("stash:pop:"+st.ID, pal.ok+popLbl+term.SeqResetSGR,
				dashActionURI(convID, "stash/pop/"+st.ID), "", cat.StashPopTip)
			rst.text(" ")
			rst.button("stash:rm:"+st.ID, pal.crit+rmLbl+term.SeqResetSGR,
				dashActionURI(convID, "stash/rm/"+st.ID), "", cat.StashDeleteTip)
		}
	}

	return rows
}

func renderTabMediaLightbox(state *State, innerW, bodyMax int, pal dashPalette, cat i18n.Catalog) []*rowWriter {
	rows := make([]*rowWriter, 0, bodyMax)
	newRow := func() *rowWriter {
		r := &rowWriter{}
		rows = append(rows, r)
		return r
	}

	entries := state.MediaEntries()
	if len(entries) == 0 {
		h := newRow()
		h.text(pal.accent + "🖼 " + cat.LightboxTitle + term.SeqResetSGR)
		ctrl := newRow()
		ctrl.button("lightbox:back", pal.accent+"[✕ "+cat.BtnBack+"]"+term.SeqResetSGR,
			"dash://media/zoom_close", "", cat.LightboxBackToGallery)

		canvasRows := max(2, bodyMax-2)
		mid := canvasRows / 2
		for r := 0; r < canvasRows; r++ {
			rw := newRow()
			if r == mid {
				msg := truncCell(cat.Tab3MediaEmpty, innerW)
				pad := max(0, (innerW-term.VisibleWidth(msg))/2)
				rw.text(strings.Repeat(" ", pad) + pal.muted + msg + term.SeqResetSGR)
			}
		}
		return rows
	}

	idx := min(max(0, state.SelectedMedia), len(entries)-1)
	entry := entries[idx]

	// Lightbox Row 0: Header bar with title, [idx+1/total], badge, filename, and metadata
	badge := "[" + cat.MediaStaged + "]"
	badgeCol := pal.ok
	if entry.Kind == "pasted" {
		badge = "[" + cat.MediaPasted + "]"
		badgeCol = pal.warn
	}
	var metaParts []string
	if entry.Width > 0 && entry.Height > 0 {
		metaParts = append(metaParts, fmt.Sprintf("%dx%d", entry.Width, entry.Height))
	}
	if entry.Bytes > 0 {
		metaParts = append(metaParts, fmtBytes(entry.Bytes))
	}
	if entry.EstTokens > 0 {
		metaParts = append(metaParts, fmt.Sprintf("~%d %s", entry.EstTokens, cat.UnitTokShort))
	}
	metaStr := strings.Join(metaParts, " · ")

	hdr := newRow()
	hdrLeft := pal.accent + "🖼 " + cat.LightboxTitle + term.SeqResetSGR +
		fmt.Sprintf(" [%d/%d] ", idx+1, len(entries)) +
		badgeCol + badge + term.SeqResetSGR + " "
	hdrLeftW := term.VisibleWidth(hdrLeft)
	metaW := term.VisibleWidth(metaStr)
	nameBudget := innerW - hdrLeftW
	if metaW > 0 && nameBudget > metaW+12 {
		hdr.text(hdrLeft + truncCell(entry.Name, nameBudget-metaW-2) + "  " + pal.muted + metaStr + term.SeqResetSGR)
	} else {
		hdr.text(hdrLeft + truncCell(entry.Name, max(8, nameBudget)))
	}

	// Lightbox Row 1: Clickable Control Bar (all buttons emit spatial Rects with hover underline)
	ctrl := newRow()
	ctrl.text(" ")
	ctrl.button("lightbox:prev", pal.accent+"[◀ "+cat.BtnPrev+"]"+term.SeqResetSGR,
		"dash://media/prev", "", cat.BtnPrev)
	ctrl.text("  ")
	ctrl.button("lightbox:next", pal.accent+"["+cat.BtnNext+" ▶]"+term.SeqResetSGR,
		"dash://media/next", "", cat.BtnNext)
	ctrl.text("  ")
	ctrl.button("lightbox:delete", pal.crit+"[🗑 "+cat.BtnDelete+" ×]"+term.SeqResetSGR,
		"dash://media/delete_selected", "", cat.BtnDelete+" "+entry.Name)
	ctrl.text("  ")
	ctrl.button("lightbox:back", pal.ok+"[✕ "+cat.BtnBack+"]"+term.SeqResetSGR,
		"dash://media/zoom_close", "", cat.LightboxBackToGallery)

	// Lightbox Rows 2..bodyMax-1: Centered full-viewport 24-bit half-block (`▀`) image canvas
	previewCols := max(4, innerW)
	previewRows := max(2, bodyMax-2)

	var imgLines []string
	if entry.Path != "" {
		if state.Opts.ThumbnailRenderFunc != nil {
			if rendered := state.Opts.ThumbnailRenderFunc(entry.Path, previewCols, previewRows); rendered != "" {
				imgLines = strings.Split(strings.TrimRight(rendered, "\n"), "\n")
				for i, ln := range imgLines {
					if !strings.HasSuffix(ln, term.SeqResetSGR) {
						imgLines[i] = ln + term.SeqResetSGR
					}
				}
			}
		}
		if len(imgLines) == 0 {
			if _, err := os.Stat(entry.Path); err == nil {
				if thumb, err := RenderHalfBlockPreview(entry.Path, previewCols, previewRows); err == nil && len(thumb) > 0 {
					imgLines = thumb
				}
			}
		}
	}

	if len(imgLines) > 0 {
		if len(imgLines) > previewRows {
			imgLines = imgLines[:previewRows]
		}
		topPad := max(0, (previewRows-len(imgLines))/2)
		for r := 0; r < previewRows; r++ {
			rw := newRow()
			imgIdx := r - topPad
			if imgIdx >= 0 && imgIdx < len(imgLines) {
				ln := term.TruncateANSI(imgLines[imgIdx], previewCols)
				leftPad := max(0, (previewCols-term.VisibleWidth(ln))/2)
				rw.text(strings.Repeat(" ", leftPad) + ln)
			}
		}
		return rows
	}

	// Graceful fallback when image cannot be decoded or file is unreadable
	fallback := []string{
		pal.warn + "⚠ " + cat.LightboxDecodeError + term.SeqResetSGR,
		pal.muted + cat.MediaMetaFile + ": " + truncCell(entry.Name, max(12, previewCols-12)) + term.SeqResetSGR,
	}
	if metaStr != "" {
		fallback = append(fallback, pal.muted+cat.MediaMetaSource+": "+entry.Source+" · "+metaStr+term.SeqResetSGR)
	}
	topPad := max(0, (previewRows-len(fallback))/2)
	for r := 0; r < previewRows; r++ {
		rw := newRow()
		fIdx := r - topPad
		if fIdx >= 0 && fIdx < len(fallback) {
			ln := term.TruncateANSI(fallback[fIdx], previewCols)
			leftPad := max(0, (previewCols-term.VisibleWidth(ln))/2)
			rw.text(strings.Repeat(" ", leftPad) + ln)
		}
	}
	return rows
}

func buildThumbnailSlotLines(state *State, entries []MediaEntry, cols, rows int, pal dashPalette, cat i18n.Catalog) ([]string, bool) {
	var targetPath, label string
	var w, h int
	var sz int64

	if len(entries) > 0 {
		idx := min(max(0, state.SelectedMedia), len(entries)-1)
		it := entries[idx]
		targetPath, label, w, h, sz = it.Path, it.Name, it.Width, it.Height, it.Bytes
	} else if state.Snap.Clipboard != nil && state.Snap.Clipboard.HasImage {
		c := state.Snap.Clipboard
		targetPath, label, w, h, sz = c.Path, firstStr(c.Name, "clipboard.png"), c.Width, c.Height, c.Bytes
	}

	if targetPath != "" {
		imgBudgetRows := max(2, rows-2)
		if state.Opts.ThumbnailRenderFunc != nil {
			if rendered := state.Opts.ThumbnailRenderFunc(targetPath, cols, imgBudgetRows); rendered != "" {
				imgLines := strings.Split(strings.TrimRight(rendered, "\n"), "\n")
				if len(imgLines) > imgBudgetRows {
					imgLines = imgLines[:imgBudgetRows]
				}
				for i, ln := range imgLines {
					if !strings.HasSuffix(ln, term.SeqResetSGR) {
						imgLines[i] = ln + term.SeqResetSGR
					}
				}
				imgLines = append(imgLines, pal.muted+truncCell(label, cols)+term.SeqResetSGR)
				imgLines = append(imgLines, pal.muted+truncCell(cat.LightboxZoomHint, cols)+term.SeqResetSGR)
				return imgLines, true
			}
		}
		if _, err := os.Stat(targetPath); err == nil {
			if thumb, err := RenderHalfBlockPreview(targetPath, cols, imgBudgetRows); err == nil && len(thumb) > 0 {
				thumb = append(thumb, pal.muted+truncCell(label, cols)+term.SeqResetSGR)
				thumb = append(thumb, pal.muted+truncCell(cat.LightboxZoomHint, cols)+term.SeqResetSGR)
				return thumb, true
			}
		}
	}

	if label != "" {
		return []string{
			pal.ok + "┌──────────┐" + term.SeqResetSGR,
			pal.ok + "│  🖼  IMG  │" + term.SeqResetSGR,
			pal.ok + "└──────────┘" + term.SeqResetSGR,
			truncCell(label, cols),
			pal.muted + truncCell(fmt.Sprintf("%dx%d · %s", w, h, fmtBytes(sz)), cols) + term.SeqResetSGR,
			pal.muted + truncCell(cat.LightboxZoomHint, cols) + term.SeqResetSGR,
		}, true
	}

	return wrapMutedPreview(cat.Tab3PreviewEmpty, cols, pal), false
}

func wrapMutedPreview(msg string, cols int, pal dashPalette) []string {
	if cols <= 4 {
		return []string{pal.muted + truncCell(msg, max(1, cols)) + term.SeqResetSGR}
	}
	words := strings.Fields(msg)
	if len(words) <= 1 {
		// CJK / spaceless strings: slice cleanly by cell budget
		var out []string
		rem := msg
		for rem != "" && len(out) < 4 {
			chunk := term.TruncateANSI(rem, cols)
			if chunk == "" {
				break
			}
			out = append(out, pal.muted+chunk+term.SeqResetSGR)
			rem = strings.TrimPrefix(rem, chunk)
		}
		return out
	}
	var out []string
	cur := ""
	for _, wd := range words {
		cand := wd
		if cur != "" {
			cand = cur + " " + wd
		}
		if term.VisibleWidth(cand) <= cols {
			cur = cand
		} else {
			if cur != "" {
				out = append(out, pal.muted+cur+term.SeqResetSGR)
			}
			cur = truncCell(wd, cols)
			if len(out) >= 3 {
				break
			}
		}
	}
	if cur != "" && len(out) < 4 {
		out = append(out, pal.muted+cur+term.SeqResetSGR)
	}
	return out
}

func renderTabThemeStudio(state *State, innerW int, pal dashPalette, cat i18n.Catalog) []*rowWriter {
	var rows []*rowWriter
	newRow := func() *rowWriter {
		r := &rowWriter{}
		rows = append(rows, r)
		return r
	}

	cfg := state.Snap.Config
	activeLang := state.effectiveLanguage()

	// Live Preview Strip at top of Studio!
	hp := newRow()
	hp.text(pal.accent + "▸ " + cat.Tab4LivePreviewHeader + " (" + fmt.Sprintf(cat.Tab4SavesAtomicallyFmt, filepath.Base(core.PrimaryUserConfigPath())) + ") " + term.SeqResetSGR)
	hp.button("studio:reset", pal.warn+"[↺ "+cat.BtnReset+"]"+term.SeqResetSGR,
		"dash://studio/reset", "", cat.BannerResetConfig)

	prev := newRow()
	if state.Opts.RenderPreviewFunc != nil {
		pOut := state.Opts.RenderPreviewFunc(state.Snap)
		if len(pOut.Lines) > 0 {
			prev.text("  " + term.TruncateANSI(pOut.Lines[0], innerW-4))
		}
	} else {
		prev.text(fmt.Sprintf("  %s✦ Gemini 3.1 Pro%s │ %s🌿 main*%s │ %s🧠 68%% %s%s │ %s[◈ %s ▾]%s  (%s %s)",
			pal.accent, term.SeqResetSGR, pal.ok, term.SeqResetSGR, pal.warn,
			studioBarSample(cfg.Display.BarStyle), term.SeqResetSGR,
			pal.tabAct, strings.ToUpper(string(cfg.Preset)), term.SeqResetSGR,
			cfg.Theme, themeSwatchANSI(cfg.Theme)))
	}

	newRow()

	studioLblW := max(
		term.VisibleWidth(cat.LabelPresets+":"),
		term.VisibleWidth(cat.LabelThemes+":"),
		term.VisibleWidth(cat.LabelLanguage+":"),
		term.VisibleWidth(cat.LabelIconsBar+":"),
	) + 1
	indent := strings.Repeat(" ", studioLblW)

	// Preset Selector Row
	rp := newRow()
	rp.text(pal.accent + padCell(cat.LabelPresets+":", studioLblW) + term.SeqResetSGR)
	for _, p := range []core.Preset{core.PresetZen, core.PresetCompact, core.PresetStandard, core.PresetFull} {
		st := pal.muted
		if core.NormalizePreset(string(cfg.Preset)) == p {
			st = pal.tabAct
		}
		rp.button("studio:preset:"+string(p), st+"["+strings.ToUpper(string(p))+"]"+term.SeqResetSGR,
			"dash://studio/preset/"+string(p), "", cat.LabelPresets+": "+string(p))
		rp.text(" ")
	}

	// Theme Selector Rows (4 themes per row with live color swatches!)
	compactThemeRow := innerW < 96
	for rowIdx := 0; rowIdx < 2; rowIdx++ {
		rt := newRow()
		if rowIdx == 0 {
			rt.text(pal.accent + padCell(cat.LabelThemes+":", studioLblW) + term.SeqResetSGR)
		} else {
			rt.text(indent)
		}
		sliceStart := rowIdx * 4
		sliceEnd := min(len(core.BuiltInThemes), sliceStart+4)
		for _, th := range core.BuiltInThemes[sliceStart:sliceEnd] {
			st := pal.muted
			if strings.EqualFold(cfg.Theme, th) {
				st = pal.tabAct
			}
			var lbl string
			if compactThemeRow {
				lbl = st + th + term.SeqResetSGR + " " + themeSwatchANSI(th)
			} else {
				lbl = st + " " + th + " " + term.SeqResetSGR + " " + themeSwatchANSI(th)
			}
			rt.button("studio:theme:"+th, lbl, "dash://studio/theme/"+th, "", cat.LabelThemes+": "+th)
			if compactThemeRow {
				rt.text(" ")
			} else {
				rt.text("  ")
			}
		}
	}

	// Language Selector Row (all 8 languages from i18n.AllLanguages() + scope note!)
	rl := newRow()
	rl.text(pal.accent + padCell(cat.LabelLanguage+":", studioLblW) + term.SeqResetSGR)
	for _, lang := range i18n.AllLanguages() {
		st := pal.muted
		lbl := "[" + lang.ShortLabel + "]"
		if activeLang == lang.Code {
			st = pal.tabAct
			lbl = "▸[" + lang.ShortLabel + "]"
		}
		rl.button(
			"studio:lang:"+lang.Code,
			st+lbl+term.SeqResetSGR,
			"dash://studio/lang/"+lang.Code,
			"",
			fmt.Sprintf(cat.BannerLanguageChangedFmt, lang.NativeName),
		)
		rl.text(" ")
	}
	rNote := newRow()
	rNote.text(indent + pal.muted + truncCell(cat.LanguageScopeNote, max(16, innerW-studioLblW)) + term.SeqResetSGR)

	// Icon Mode + Bar Style Row(s)
	rib := newRow()
	rib.text(pal.accent + padCell(cat.LabelIconsBar+":", studioLblW) + term.SeqResetSGR)
	for _, im := range []core.IconMode{core.IconModeUnicode, core.IconModeNerdFont, core.IconModeASCII} {
		st := pal.muted
		if cfg.IconMode == im {
			st = pal.tabAct
		}
		rib.button("studio:icon:"+string(im), st+"["+string(im)+"]"+term.SeqResetSGR,
			"dash://studio/icon/"+string(im), "", "iconMode="+string(im))
		rib.text(" ")
	}
	barStyles := []core.BarStyle{core.BarStyleSmooth, core.BarStyleBlock, core.BarStyleDot, core.BarStyleBraille, core.BarStyleASCII}
	barNeedW := 3
	for _, bs := range barStyles {
		barNeedW += len(string(bs)) + 3
	}
	barRow := rib
	if rib.col+barNeedW > innerW {
		barRow = newRow()
		barRow.text(indent)
	} else {
		rib.text("│ ")
	}
	for _, bs := range barStyles {
		st := pal.muted
		if cfg.Display.BarStyle == bs {
			st = pal.tabAct
		}
		barRow.button("studio:bar:"+string(bs), st+"["+string(bs)+"]"+term.SeqResetSGR,
			"dash://studio/bar/"+string(bs), "", "barStyle="+string(bs))
		barRow.text(" ")
	}

	newRow()
	hw := newRow()
	hw.text(pal.accent + "▸ " + cat.Tab4TogglesHeader + term.SeqResetSGR)

	state.lastTogglesStartRow = len(rows)
	colW := max(30, (innerW-2)/2)
	for i := 0; i < len(StudioToggles); i += 2 {
		rw := newRow()
		left := renderCheckboxButton(StudioToggles[i], cat, &cfg, i == state.Cursor%len(StudioToggles), colW, pal)
		for _, lr := range left.rects {
			if lr.X >= colW {
				continue
			}
			if lr.X+lr.W > colW {
				lr.W = colW - lr.X
			}
			if lr.W > 0 {
				rw.rects = append(rw.rects, lr)
			}
		}
		rw.buf.WriteString(term.PadRightANSI(left.buf.String(), colW))
		rw.col = colW
		rw.text("  ")

		if i+1 < len(StudioToggles) {
			rightBudget := max(16, innerW-rw.col)
			right := renderCheckboxButton(StudioToggles[i+1], cat, &cfg, (i+1) == state.Cursor%len(StudioToggles), rightBudget, pal)
			for _, rr := range right.rects {
				rr.X += rw.col
				rw.rects = append(rw.rects, rr)
			}
			rw.buf.WriteString(right.buf.String())
			rw.col += right.col
		}
	}

	// Global Sessions & Running Agents across all workspaces
	newRow()
	hg := newRow()
	globalHdr := fmt.Sprintf("▸ %s (%d %s)", cat.Tab4GlobalAgentsHeader, len(state.Sessions), cat.Tab1Discovered)
	hg.text(pal.accent + truncCell(globalHdr, innerW) + term.SeqResetSGR)

	if len(state.Sessions) == 0 {
		re := newRow()
		re.text(pal.muted + "  " + truncCell(cat.Tab4NoGlobalSessions, max(12, innerW-2)) + term.SeqResetSGR)
	} else {
		compactSess := innerW < 96
		idW := 14
		modelW := 16
		stateW := 10
		gap := "  "
		if compactSess {
			idW = 10
			modelW = 10
			stateW = 8
			gap = " "
		}
		resumeBtnLbl := "[📋 " + cat.BtnCopyResume + "]"
		resumeBtnW := term.VisibleWidth(resumeBtnLbl)

		for i, sess := range state.Sessions {
			if i >= 6 {
				break
			}
			rs := newRow()
			prefix := "  "
			if sess.ConversationID == state.SessionID {
				prefix = pal.ok + "▶ " + term.SeqResetSGR
			}
			rs.text(prefix)
			rs.button(
				fmt.Sprintf("sess:select:%s", sess.ConversationID),
				pal.accent+fitCell(shortID(sess.ConversationID), idW)+term.SeqResetSGR,
				"dash://session/select/"+sess.ConversationID,
				dashActionURI(state.SessionID, "copy?text="+url.QueryEscape("/resume "+sess.ConversationID)),
				fmt.Sprintf(cat.BannerInspectingSessionFmt, sess.ConversationID),
			)

			stLbl := localizeAgentState(cat, sess.AgentState)
			swarmPart := ""
			if sess.SwarmWorkers > 0 {
				if compactSess {
					swarmPart = pal.accent + fmt.Sprintf("🐝%d", sess.SwarmWorkers) + term.SeqResetSGR + gap
				} else {
					swarmPart = pal.accent + fmt.Sprintf("🐝 %d", sess.SwarmWorkers) + term.SeqResetSGR + gap
				}
			}
			statsTxt := fmt.Sprintf("%s %3.0f%%%s%s %-3d%s", cat.LabelCtx, sess.ContextPct, gap, cat.LabelSteps, sess.StepCount, gap)
			if compactSess {
				statsTxt = fmt.Sprintf("%s %.0f%%%s%s %d%s", cat.LabelCtx, sess.ContextPct, gap, cat.LabelSteps, sess.StepCount, gap)
			}

			gapW := len(gap)
			rightW := term.VisibleWidth(swarmPart) + term.VisibleWidth(statsTxt) + resumeBtnW
			availMid := innerW - rs.col - rightW - gapW*3
			if availMid < 12 {
				// Tighten stats label on ultra-narrow widths so [Copy /resume] never clips.
				statsTxt = fmt.Sprintf("%.0f%% %ds%s", sess.ContextPct, sess.StepCount, gap)
				rightW = term.VisibleWidth(swarmPart) + term.VisibleWidth(statsTxt) + resumeBtnW
				availMid = innerW - rs.col - rightW - gapW*3
			}

			effModelW := modelW
			effStateW := stateW
			if availMid < effModelW+effStateW {
				effStateW = min(effStateW, max(5, availMid/3))
				effModelW = max(5, availMid-effStateW)
			}

			midStr := gap + fitCell(sess.Model, effModelW) + gap + fitCell(stLbl, effStateW) + gap + swarmPart + statsTxt
			maxMidW := max(0, innerW-rs.col-resumeBtnW)
			if term.VisibleWidth(midStr) > maxMidW {
				midStr = term.PadRightANSI(term.TruncateANSI(midStr, maxMidW), maxMidW)
			}
			rs.text(midStr)
			rs.button(
				fmt.Sprintf("sess:resume:%s", sess.ConversationID),
				pal.ok+resumeBtnLbl+term.SeqResetSGR,
				dashActionURI(state.SessionID, "copy?text="+url.QueryEscape("/resume "+sess.ConversationID)),
				"",
				cat.Tab1CopyResumeTip,
			)
		}
	}

	return rows
}

func renderCheckboxButton(item ToggleItem, cat i18n.Catalog, cfg *core.Config, focused bool, colW int, pal dashPalette) rowWriter {
	var rw rowWriter
	checked := item.Get(cfg)
	box := pal.muted + "[☐]" + term.SeqResetSGR
	if checked {
		box = pal.ok + "[☑]" + term.SeqResetSGR
	}
	lblStyle := ""
	if focused {
		lblStyle = pal.accent
	}
	label := cat.ToggleLabel(item.Key)
	if label == "" {
		label = item.Label
	}
	label = truncCell(label, max(10, colW-6))
	rw.text("  ")
	rw.button(
		"studio:toggle:"+item.Key,
		fmt.Sprintf("%s %s%s%s", box, lblStyle, label, term.SeqResetSGR),
		"dash://studio/toggle/"+item.Key,
		"",
		label,
	)
	return rw
}

func studioBarSample(style core.BarStyle) string {
	switch style {
	case core.BarStyleBlock:
		return "█████░░░"
	case core.BarStyleDot:
		return "●●●●●···"
	case core.BarStyleBraille:
		return "⣿⣿⣿⣿⣿⣄░░"
	case core.BarStyleASCII:
		return "#####---"
	default:
		return "█████▋░░"
	}
}

func dashActionURI(convID, suffix string) string {
	sep := "?"
	if strings.Contains(suffix, "?") {
		sep = "&"
	}
	return "agy-hud://" + suffix + sep + "s=" + url.QueryEscape(convID)
}

func asciiMeter(pct float64, width int) string {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	fill := int((pct / 100.0) * float64(width))
	return strings.Repeat("█", fill) + strings.Repeat("░", max(0, width-fill))
}

func brailleSparkline(vals []int) string {
	glyphs := []rune{'⣀', '⣄', '⣤', '⣦', '⣶', '⣷', '⣿'}
	maxV := 1
	for _, v := range vals {
		if v > maxV {
			maxV = v
		}
	}
	var b strings.Builder
	for _, v := range vals {
		if v < 0 {
			v = 0
		}
		idx := (v * (len(glyphs) - 1)) / maxV
		b.WriteRune(glyphs[idx])
	}
	return b.String()
}

func fmtBytes(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1fMB", float64(b)/float64(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0fKB", float64(b)/float64(1<<10))
	default:
		return fmt.Sprintf("%dB", b)
	}
}
