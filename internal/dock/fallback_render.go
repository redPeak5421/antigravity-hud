package dock

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/render"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// palette holds TrueColor ANSI escape helpers for the built-in fallback renderer.
type palette struct {
	accent   string
	muted    string
	ok       string
	warn     string
	orange   string
	crit     string
	border   string
	pillBg   string
	hoverSGR string
}

func resolvePalette(themeName string, noColor bool) palette {
	if noColor {
		return palette{}
	}
	switch strings.ToLower(strings.TrimSpace(themeName)) {
	case "grok-neon":
		return palette{
			accent:   "\x1b[38;2;0;245;212m",
			muted:    "\x1b[38;2;148;163;184m",
			ok:       "\x1b[38;2;52;211;153m",
			warn:     "\x1b[38;2;251;191;36m",
			orange:   "\x1b[38;2;249;115;22m",
			crit:     "\x1b[38;2;244;63;94m",
			border:   "\x1b[38;2;56;189;248m",
			pillBg:   "",
			hoverSGR: "\x1b[4m",
		}
	case "catppuccin":
		return palette{
			accent:   "\x1b[38;2;203;166;247m",
			muted:    "\x1b[38;2;166;173;200m",
			ok:       "\x1b[38;2;166;227;161m",
			warn:     "\x1b[38;2;249;226;175m",
			orange:   "\x1b[38;2;250;179;135m",
			crit:     "\x1b[38;2;243;139;168m",
			border:   "\x1b[38;2;137;180;250m",
			pillBg:   "",
			hoverSGR: "\x1b[4m",
		}
	case "zen-mono":
		return palette{
			accent:   "\x1b[1m",
			muted:    "\x1b[2m",
			ok:       "\x1b[37m",
			warn:     "\x1b[1m",
			orange:   "\x1b[1m",
			crit:     "\x1b[1;31m",
			border:   "\x1b[2m",
			pillBg:   "",
			hoverSGR: "\x1b[4m",
		}
	default: // antigravity & others
		return palette{
			accent:   "\x1b[38;2;56;189;248m",
			muted:    "\x1b[38;2;148;163;184m",
			ok:       "\x1b[38;2;52;211;153m",
			warn:     "\x1b[38;2;251;191;36m",
			orange:   "\x1b[38;2;249;115;22m",
			crit:     "\x1b[38;2;244;63;94m",
			border:   "\x1b[38;2;100;116;139m",
			pillBg:   "",
			hoverSGR: "\x1b[4m",
		}
	}
}

type lineBuilder struct {
	row   int
	col   int
	buf   strings.Builder
	rects []core.Rect
}

func (lb *lineBuilder) writeRaw(styled string) {
	lb.buf.WriteString(styled)
	lb.col += term.VisibleWidth(styled)
}

func (lb *lineBuilder) addPill(id, styledText, actionURI, rightURI, tooltip string) core.Rect {
	w := term.VisibleWidth(styledText)
	r := core.Rect{
		X:         lb.col,
		Y:         lb.row,
		W:         w,
		H:         1,
		ID:        id,
		ActionURI: actionURI,
		RightURI:  rightURI,
		Tooltip:   tooltip,
	}
	lb.buf.WriteString(styledText)
	lb.col += w
	lb.rects = append(lb.rects, r)
	return r
}

// DefaultRenderBar renders a clean grokbuild-style status strip with exact spatial Rects
// when no external RenderFunc from internal/render is supplied.
func DefaultRenderBar(snap *core.HudSnapshot, spinnerTick int) core.RenderOutput {
	if snap == nil {
		snap = &core.HudSnapshot{Config: core.DefaultConfig()}
	}
	width := snap.TerminalWidth
	if width <= 0 {
		width = 120
	}

	preset := snap.UI.ActivePreset
	if preset == "" {
		preset = snap.Config.Preset
	}
	preset = core.NormalizePreset(string(preset))

	themeName := snap.UI.ActiveTheme
	if themeName == "" {
		themeName = snap.Config.Theme
	}
	pal := resolvePalette(themeName, false)
	convID := firstNonEmpty(snap.ConversationID, snap.SessionID, "default")
	sep := pal.muted + " │ " + term.SeqResetSGR

	// Line 0: Model · Project/Git · Context Bar · Quota · Controls
	lb0 := &lineBuilder{row: 0}
	lb0.writeRaw(" ")

	spin := "✦"
	if snap.Status != nil && snap.Status.IsActiveTurn() {
		spin = spinnerFrames[spinnerTick%len(spinnerFrames)]
	}
	modelName := "Antigravity"
	effort := ""
	if snap.Status != nil && snap.Status.Model != nil {
		if snap.Status.Model.DisplayName != "" {
			modelName = snap.Status.Model.DisplayName
		} else if snap.Status.Model.ID != "" {
			modelName = snap.Status.Model.ID
		}
		effort = snap.Status.Model.Effort
	}
	modelLabel := fmt.Sprintf("%s %s", spin, shortModel(modelName, preset))
	if effort != "" && preset != core.PresetZen {
		modelLabel += "·" + capitalize(effort)
	}
	lb0.addPill(
		"pill:model",
		pal.accent+modelLabel+term.SeqResetSGR,
		hudURI(convID, "drawer/toggle/context"),
		hudURI(convID, "copy?text="+url.QueryEscape(modelName)),
		"Model: "+modelName+" (left: inspect, right: copy ID)",
	)

	// Project & Git pill
	projDir := ""
	if snap.Status != nil {
		projDir = snap.Status.EffectiveProjectDir()
	}
	if projDir == "" {
		projDir = snap.Git.RepoRoot
	}
	branch := snap.Git.Branch
	dirty := snap.Git.Dirty
	if branch == "" && snap.Status != nil && snap.Status.VCS != nil {
		branch = snap.Status.VCS.Branch
		dirty = snap.Status.VCS.Dirty
	}
	if projDir != "" || branch != "" {
		lb0.writeRaw(sep)
		var gParts []string
		if projDir != "" && preset != core.PresetZen {
			gParts = append(gParts, "📁 "+filepath.Base(projDir))
		}
		if branch != "" {
			bTxt := "🌿 " + branch
			if dirty {
				bTxt += "*"
			}
			if preset != core.PresetZen && (snap.Git.AddedLines > 0 || snap.Git.DeletedLines > 0) {
				bTxt += fmt.Sprintf(" +%d/-%d", snap.Git.AddedLines, snap.Git.DeletedLines)
			}
			gParts = append(gParts, bTxt)
		}
		rightURI := hudURI(convID, "copy?text="+url.QueryEscape(branch))
		if branch == "" && projDir != "" {
			rightURI = hudURI(convID, "copy?text="+url.QueryEscape(projDir))
		}
		lb0.addPill(
			"pill:git",
			pal.ok+strings.Join(gParts, " ")+term.SeqResetSGR,
			hudURI(convID, "drawer/toggle/git"),
			rightURI,
			"Workspace & Git changes (left: diff drawer, right: copy branch)",
		)
	}

	// Context bar pill
	ctxPct := contextPercent(snap)
	ctxColor := pal.ok
	switch {
	case ctxPct >= 90:
		ctxColor = pal.crit
	case ctxPct >= 80:
		ctxColor = pal.orange
	case ctxPct >= 60:
		ctxColor = pal.warn
	}
	lb0.writeRaw(sep)
	barW := 8
	if preset == core.PresetZen || preset == core.PresetCompact {
		barW = 6
	}
	ctxTxt := fmt.Sprintf("🧠 %.0f%% %s", ctxPct, smoothBar(ctxPct, barW))
	lb0.addPill(
		"pill:context",
		ctxColor+ctxTxt+term.SeqResetSGR,
		hudURI(convID, "drawer/toggle/context"),
		hudURI(convID, fmt.Sprintf("copy?text=Context+%.1f%%25", ctxPct)),
		fmt.Sprintf("Context %.1f%% used (click to toggle Context X-Ray drawer)", ctxPct),
	)

	// Controls on Line 0: Theme + Preset + Dashboard
	lb0.writeRaw(sep)
	lb0.addPill(
		"pill:theme",
		pal.accent+"[🎨]"+term.SeqResetSGR,
		hudURI(convID, "theme/next"),
		hudURI(convID, "drawer/toggle/theme"),
		"Theme: "+firstNonEmpty(themeName, "antigravity")+" (left: next, right: studio drawer)",
	)
	lb0.writeRaw(" ")
	lb0.addPill(
		"pill:preset",
		pal.pillBg+pal.accent+fmt.Sprintf("[◈ %s ▾]", capitalize(string(preset)))+term.SeqResetSGR,
		hudURI(convID, "preset/next"),
		hudURI(convID, "drawer/toggle/theme"),
		"Cycle preset: compact -> standard -> full",
	)
	lb0.writeRaw(" ")
	lb0.addPill(
		"pill:dashboard",
		pal.accent+"[≡]"+term.SeqResetSGR,
		hudURI(convID, "dashboard/open"),
		hudURI(convID, "dashboard/open"),
		"Open fullscreen 4-Tab HUD Command Center",
	)

	lines := []string{lb0.buf.String()}
	rects := append([]core.Rect(nil), lb0.rects...)

	// Line 1 (shown in standard/full presets OR whenever media, tools, swarm, checkpoints, or toast are active)
	hasMedia := len(snap.StagedMedia) > 0 || len(snap.SessionMedia) > 0 || (snap.Config.Display.ShowClipboard && snap.Clipboard != nil && snap.Clipboard.HasImage)
	hasToast := activeToast(snap) != ""
	if preset == core.PresetStandard || preset == core.PresetFull || hasMedia || hasToast {
		lb1 := &lineBuilder{row: 1}
		lb1.writeRaw(" ")
		wroteAny := false
		addSep1 := func() {
			if wroteAny {
				lb1.writeRaw(sep)
			}
			wroteAny = true
		}

		// Active / recent tool pill
		if len(snap.Transcript.ActiveTools) > 0 {
			addSep1()
			t := snap.Transcript.ActiveTools[0]
			lb1.addPill(
				"pill:tools",
				pal.warn+fmt.Sprintf("⚙ %s", t.Name)+term.SeqResetSGR,
				hudURI(convID, "drawer/toggle/tools"),
				hudURI(convID, "copy?text="+url.QueryEscape(t.Name)),
				"Active tool: "+t.Name+" (click for tool log)",
			)
		} else if snap.Transcript.StepsTotal > 0 {
			addSep1()
			lb1.addPill(
				"pill:steps",
				pal.ok+fmt.Sprintf("☑ %d/%d steps ▾", snap.Transcript.StepsDone, snap.Transcript.StepsTotal)+term.SeqResetSGR,
				hudURI(convID, "drawer/toggle/tools"),
				hudURI(convID, "drawer/toggle/tools"),
				"Checklist progress (click to inspect steps)",
			)
		}

		// Swarm / subagents pill
		agentCount := len(snap.Swarm.Workers)
		if agentCount == 0 && snap.Status != nil {
			agentCount = len(snap.Status.Subagents)
		}
		if snap.Swarm.Active || agentCount > 0 {
			addSep1()
			lb1.addPill(
				"pill:agents",
				pal.accent+fmt.Sprintf("🐝 %d agents ▾", max(1, agentCount))+term.SeqResetSGR,
				hudURI(convID, "drawer/toggle/agents"),
				hudURI(convID, "dashboard/open"),
				"Subagents & Swarm roster (left: drawer, right: dashboard)",
			)
		}

		// Checkpoints (/undo) pill
		if len(snap.Checkpoints) > 0 {
			addSep1()
			latest := snap.Checkpoints[len(snap.Checkpoints)-1]
			lb1.addPill(
				"pill:checkpoints",
				pal.muted+fmt.Sprintf("↶ %d chkpts", len(snap.Checkpoints))+term.SeqResetSGR,
				hudURI(convID, "drawer/toggle/checkpoints"),
				hudURI(convID, fmt.Sprintf("checkpoint/undo/%d", latest.Turn)),
				fmt.Sprintf("Checkpoints (left: browse, right: undo turn #%d)", latest.Turn),
			)
		}

		// Staged / Clipboard Media pill WITH nested [×] quick-delete hit-target!
		if len(snap.StagedMedia) > 0 {
			addSep1()
			lastItem := snap.StagedMedia[len(snap.StagedMedia)-1]
			rmID := firstNonEmpty(lastItem.ID, strconv.Itoa(lastItem.Index), "1")
			lb1.addPill(
				"pill:media",
				pal.warn+fmt.Sprintf("🖼 %d staged ", len(snap.StagedMedia))+term.SeqResetSGR,
				hudURI(convID, "drawer/toggle/media"),
				hudURI(convID, "stage/clear"),
				"Open Staged Media Drawer (right-click: clear all)",
			)
			lb1.addPill(
				"pill:media:rm-latest",
				pal.crit+"[×]"+term.SeqResetSGR,
				hudURI(convID, "stage/rm/"+rmID),
				hudURI(convID, "stage/clear"),
				"Remove latest staged image "+lastItem.Name+" without touching prompt",
			)
		} else if snap.Config.Display.ShowClipboard && snap.Clipboard != nil && snap.Clipboard.HasImage {
			addSep1()
			lb1.addPill(
				"pill:clipboard",
				pal.warn+fmt.Sprintf("📋 img %s ", formatBytes(snap.Clipboard.Bytes))+term.SeqResetSGR,
				hudURI(convID, "drawer/toggle/media"),
				hudURI(convID, "clip/optimize"),
				"Clipboard image detected (left: drawer, right: optimize ≤1280px)",
			)
			lb1.addPill(
				"pill:clipboard:clear",
				pal.crit+"[×]"+term.SeqResetSGR,
				hudURI(convID, "clip/clear"),
				hudURI(convID, "clip/clear"),
				"Clear image from OS clipboard",
			)
		}

		// Recent screenshot quick-stage pill
		if snap.RecentScreenshot != nil && snap.RecentScreenshot.Path != "" {
			addSep1()
			lb1.addPill(
				"pill:screenshot:add",
				pal.ok+"[+📸 Stage]"+term.SeqResetSGR,
				hudURI(convID, "stage/add-screenshot?path="+url.QueryEscape(snap.RecentScreenshot.Path)),
				hudURI(convID, "drawer/toggle/media"),
				"Stage recent screenshot: "+snap.RecentScreenshot.Name,
			)
		}

		// Toast or idle status hint
		if toast := activeToast(snap); toast != "" {
			addSep1()
			lb1.writeRaw(pal.ok + "✓ " + toast + term.SeqResetSGR)
		} else if !wroteAny {
			lb1.writeRaw(pal.muted + "Click any pill above to open drawers · Bare click auto-returns focus to agy" + term.SeqResetSGR)
		}

		lines = append(lines, lb1.buf.String())
		rects = append(rects, lb1.rects...)
	}

	// Clamp bar lines and spatial Rects to terminal width so narrow viewports never overflow.
	var clampedRects []core.Rect
	for y := range lines {
		if term.VisibleWidth(lines[y]) > width {
			lines[y] = term.TruncateANSI(lines[y], width)
		}
	}
	for _, r := range rects {
		if r.X >= width {
			continue
		}
		if r.X+r.W > width {
			r.W = width - r.X
		}
		if r.W > 0 {
			clampedRects = append(clampedRects, r)
		}
	}

	return core.RenderOutput{
		Lines: lines,
		Text:  strings.Join(lines, "\n"),
		Rects: clampedRects,
		Width: width,
	}
}

// DefaultRenderDrawer renders an interactive grokbuild-style drawer panel for kind (Y-indexed from 0).
func DefaultRenderDrawer(snap *core.HudSnapshot, kind core.DrawerKind, width int, scrollOffset int) core.RenderOutput {
	if snap == nil || kind == "" || kind == core.DrawerNone {
		return core.RenderOutput{Width: width}
	}
	if width < 40 {
		width = 80
	}
	themeName := firstNonEmpty(snap.UI.ActiveTheme, snap.Config.Theme, "antigravity")
	pal := resolvePalette(themeName, false)
	convID := firstNonEmpty(snap.ConversationID, snap.SessionID, "default")

	var lines []string
	var rects []core.Rect

	// Header row (Y=0) with title, responsive quick drawer tabs, and [✕] close button guaranteed inside width.
	hdr := &lineBuilder{row: 0}
	hdr.writeRaw(pal.border + "┌─ " + term.SeqResetSGR)
	titleStr := term.TruncateANSI(drawerTitle(kind), max(12, width-12))
	hdr.writeRaw(pal.accent + titleStr + term.SeqResetSGR + " ")

	for _, dk := range core.AllDrawerKinds {
		lbl := "[" + shortDrawerTab(dk) + "]"
		if hdr.col+len(lbl)+7 > width {
			break
		}
		style := pal.muted
		if dk == kind {
			style = pal.hoverSGR
		}
		hdr.addPill(
			"drawer:tab:"+string(dk),
			style+lbl+term.SeqResetSGR,
			hudURI(convID, "drawer/toggle/"+string(dk)),
			hudURI(convID, "drawer/close"),
			"Switch to "+string(dk)+" drawer",
		)
		hdr.writeRaw(" ")
	}

	rem := width - hdr.col - 6
	if rem > 0 {
		hdr.writeRaw(pal.border + strings.Repeat("─", rem) + " " + term.SeqResetSGR)
	}
	hdr.addPill(
		"drawer:close",
		pal.crit+"[✕]"+term.SeqResetSGR,
		hudURI(convID, "drawer/close"),
		hudURI(convID, "drawer/close"),
		"Close drawer (Esc)",
	)
	hdr.writeRaw(pal.border + "─┐" + term.SeqResetSGR)
	lines = append(lines, hdr.buf.String())
	rects = append(rects, hdr.rects...)

	// Body rows (build logical content lines, then slice by scrollOffset up to 8 body rows)
	bodyBuilders := buildDrawerBody(snap, kind, width, convID, pal)
	maxBody := 8
	if scrollOffset < 0 {
		scrollOffset = 0
	}
	if scrollOffset > max(0, len(bodyBuilders)-maxBody) {
		scrollOffset = max(0, len(bodyBuilders)-maxBody)
	}
	end := min(len(bodyBuilders), scrollOffset+maxBody)
	visible := bodyBuilders[scrollOffset:end]

	contentW := max(10, width-4)
	for idx, bb := range visible {
		rowY := idx + 1
		framed := pal.border + "│ " + term.SeqResetSGR +
			term.PadRightANSI(bb.buf.String(), contentW) +
			pal.border + " │" + term.SeqResetSGR
		lines = append(lines, framed)
		for _, r := range bb.rects {
			if r.X >= contentW {
				continue
			}
			if r.X+r.W > contentW {
				r.W = contentW - r.X
			}
			if r.W <= 0 {
				continue
			}
			r.X += 2 // offset for "│ "
			r.Y = rowY
			rects = append(rects, r)
		}
	}

	// Pad to minimum 8 body rows so expanded dock height stays steady while switching drawers.
	for len(lines) < 9 {
		empty := pal.border + "│ " + term.SeqResetSGR +
			strings.Repeat(" ", max(10, width-4)) +
			pal.border + " │" + term.SeqResetSGR
		lines = append(lines, empty)
	}

	// Bottom border row
	bot := pal.border + "└" + strings.Repeat("─", max(10, width-2)) + "┘" + term.SeqResetSGR
	lines = append(lines, bot)

	// Clamp bar lines and spatial Rects to terminal width so narrow viewports never overflow.
	var clampedRects []core.Rect
	for y := range lines {
		if term.VisibleWidth(lines[y]) > width {
			lines[y] = term.TruncateANSI(lines[y], width)
		}
	}
	for _, r := range rects {
		if r.X >= width {
			continue
		}
		if r.X+r.W > width {
			r.W = width - r.X
		}
		if r.W > 0 {
			clampedRects = append(clampedRects, r)
		}
	}

	return core.RenderOutput{
		Lines: lines,
		Text:  strings.Join(lines, "\n"),
		Rects: clampedRects,
		Width: width,
	}
}

func buildDrawerBody(snap *core.HudSnapshot, kind core.DrawerKind, width int, convID string, pal palette) []*lineBuilder {
	var rows []*lineBuilder
	newRow := func() *lineBuilder {
		lb := &lineBuilder{}
		rows = append(rows, lb)
		return lb
	}

	switch kind {
	case core.DrawerQuota:
		qa := render.AnalyzeQuota(snap.Status, time.Now())
		if !qa.HasData() {
			re := newRow()
			re.writeRaw(pal.muted + "No model quota telemetry reported in this session yet." + term.SeqResetSGR)
			break
		}
		for _, g := range qa.Groups {
			rg := newRow()
			tag := ""
			if g.Active {
				tag = " " + pal.ok + "▸ ACTIVE" + term.SeqResetSGR
			}
			rg.writeRaw(pal.accent + "▸ " + g.Title + term.SeqResetSGR + tag + pal.muted + "  (" + g.ModelsDesc + ")" + term.SeqResetSGR)
			addWin := func(lbl string, w *render.QuotaWindow) {
				if w == nil {
					return
				}
				rw := newRow()
				col := pal.ok
				if w.Pct <= 10 {
					col = pal.crit
				} else if w.Pct <= 30 {
					col = pal.warn
				}
				info := ""
				if w.UnusedFull {
					info = "Quota available"
				} else if w.ResetSec > 0 {
					info = "↻ " + render.FormatDurationSpaced(w.ResetSec)
				}
				rw.writeRaw(fmt.Sprintf("  %-11s %s%s %6.2f%%%s  %s%s%s",
					lbl, col, smoothBar(w.Pct, 10), w.Pct, term.SeqResetSGR, pal.muted, info, term.SeqResetSGR))
			}
			addWin("Week Limit", g.Weekly)
			addWin("5h Limit", g.FiveHour)
			for i := range g.ExtraBuckets {
				ex := g.ExtraBuckets[i]
				addWin(ex.Label, &ex)
			}
		}

	case core.DrawerContext:
		pct := contextPercent(snap)
		inTok, outTok, maxTok, cacheRead := 0, 0, 200000, 0
		if snap.Status != nil && snap.Status.ContextWindow != nil {
			cw := snap.Status.ContextWindow
			inTok = cw.TotalInputTokens
			outTok = cw.TotalOutputTokens
			if cw.ContextWindowSize > 0 {
				maxTok = cw.ContextWindowSize
			}
			if cw.CurrentUsage != nil {
				cacheRead = cw.CurrentUsage.CacheReadInputTokens
			}
		}
		r1 := newRow()
		r1.writeRaw(fmt.Sprintf("%sWindow:%s %s %.1f%% (%dk / %dk)   ",
			pal.accent, term.SeqResetSGR, smoothBar(pct, 16), pct, (inTok+outTok)/1000, maxTok/1000))
		r1.addPill("ctx:copy", pal.ok+"[📋 Copy Summary]"+term.SeqResetSGR,
			hudURI(convID, fmt.Sprintf("copy?text=Ctx+%.1f%%25+(%d/%d)", pct, inTok+outTok, maxTok)), "", "Copy context summary")

		r2 := newRow()
		cacheRatio := 0.0
		if inTok+cacheRead > 0 {
			cacheRatio = float64(cacheRead) * 100 / float64(inTok+cacheRead)
		}
		r2.writeRaw(fmt.Sprintf("%sBreakdown:%s Input %dk · Cache Read %dk (%.0f%% hit) · Output %dk · Speed %.0f tok/s",
			pal.muted, term.SeqResetSGR, inTok/1000, cacheRead/1000, cacheRatio, outTok/1000, snap.Transcript.TokPerSec))

		r3 := newRow()
		turnsMsg := "Idle / plenty of headroom"
		if snap.Transcript.EstTurnsToCompact > 0 {
			turnsMsg = fmt.Sprintf("~%d turns until auto-compaction (avg +%d tok/turn)", snap.Transcript.EstTurnsToCompact, snap.Transcript.AvgTurnDelta)
		}
		r3.writeRaw(pal.warn + "Forecast: " + term.SeqResetSGR + turnsMsg)

		for i, hog := range snap.Transcript.TopTokenHogs {
			rh := newRow()
			rh.writeRaw(fmt.Sprintf("%sTop #%d:%s [step %d] %s (+%d tok) ", pal.muted, i+1, term.SeqResetSGR, hog.StepIndex, hog.Label, hog.Tokens))
			if hog.Path != "" {
				rh.addPill(fmt.Sprintf("ctx:hog:%d", i), pal.accent+"[Copy]"+term.SeqResetSGR, hudURI(convID, "copy?text="+url.QueryEscape(hog.Path)), "", "Copy "+hog.Path)
			}
		}

	case core.DrawerMedia:
		if snap.Config.Display.ShowClipboard && snap.Clipboard != nil && snap.Clipboard.HasImage {
			rc := newRow()
			rc.writeRaw(fmt.Sprintf("📋 Clipboard Image: %dx%d · %s (~%d tok)  ",
				snap.Clipboard.Width, snap.Clipboard.Height, formatBytes(snap.Clipboard.Bytes), snap.Clipboard.EstTokens))
			rc.addPill("media:clip:opt", pal.accent+"[⚡ Optimize ≤1280px]"+term.SeqResetSGR,
				hudURI(convID, "clip/optimize"), "", "Downscale clipboard image in-place")
			rc.writeRaw(" ")
			rc.addPill("media:clip:clear", pal.crit+"[× Clear]"+term.SeqResetSGR,
				hudURI(convID, "clip/clear"), "", "Clear clipboard image")
		}
		if snap.RecentScreenshot != nil && snap.RecentScreenshot.Path != "" {
			rs := newRow()
			rs.writeRaw(fmt.Sprintf("📸 Recent Screenshot: %s (%s)  ", snap.RecentScreenshot.Name, formatBytes(snap.RecentScreenshot.Bytes)))
			rs.addPill("media:shot:stage", pal.ok+"[+ Stage]"+term.SeqResetSGR,
				hudURI(convID, "stage/add-screenshot?path="+url.QueryEscape(snap.RecentScreenshot.Path)), "", "Stage screenshot")
		}
		if len(snap.StagedMedia) == 0 {
			re := newRow()
			re.writeRaw(pal.muted + "Staged Tray: (empty — paste or stage screenshots to manage before sending)" + term.SeqResetSGR)
		} else {
			rh := newRow()
			rh.writeRaw(fmt.Sprintf("%sStaged Attachments (%d):%s  ", pal.accent, len(snap.StagedMedia), term.SeqResetSGR))
			rh.addPill("media:stage:clear", pal.crit+"[🗑 Clear All]"+term.SeqResetSGR,
				hudURI(convID, "stage/clear"), "", "Remove all unpinned staged attachments")

			for _, item := range snap.StagedMedia {
				ri := newRow()
				rmKey := firstNonEmpty(item.ID, strconv.Itoa(item.Index))
				ri.addPill("media:rm:"+rmKey, pal.crit+"[×]"+term.SeqResetSGR,
					hudURI(convID, "stage/rm/"+rmKey), "", "Remove "+item.Name)
				ri.writeRaw(fmt.Sprintf(" #%d %s (%dx%d · %s · ~%d tok)",
					item.Index, item.Name, item.Width, item.Height, formatBytes(item.Bytes), item.EstTokens))
			}
		}

	case core.DrawerGit:
		rg := newRow()
		rg.writeRaw(fmt.Sprintf("🌿 Branch: %s%s%s  ↑%d ↓%d  +%d/-%d  (%d changed, %d untracked)  ",
			pal.ok, firstNonEmpty(snap.Git.Branch, "(detached)"), term.SeqResetSGR,
			snap.Git.Ahead, snap.Git.Behind, snap.Git.AddedLines, snap.Git.DeletedLines,
			snap.Git.ChangedFiles, snap.Git.UntrackedFiles))
		if snap.Git.Branch != "" {
			rg.addPill("git:copy-branch", pal.accent+"[📋 Copy Branch]"+term.SeqResetSGR,
				hudURI(convID, "copy?text="+url.QueryEscape(snap.Git.Branch)), "", "Copy branch name")
		}
		for i, fc := range snap.Git.ModifiedPaths {
			rf := newRow()
			fullPath := fc.Path
			if snap.Git.RepoRoot != "" && !filepath.IsAbs(fullPath) {
				fullPath = filepath.Join(snap.Git.RepoRoot, fc.Path)
			}
			rf.addPill(fmt.Sprintf("git:file:%d", i),
				pal.accent+fmt.Sprintf("[%s] %s", fc.Status, fc.Path)+term.SeqResetSGR,
				hudURI(convID, "copy?text="+url.QueryEscape(fullPath)), hudURI(convID, "copy?text="+url.QueryEscape(fc.Path)),
				"Click to copy file path")
			rf.writeRaw(fmt.Sprintf("  %s+%d%s / %s-%d%s", pal.ok, fc.Added, term.SeqResetSGR, pal.crit, fc.Deleted, term.SeqResetSGR))
		}
		if len(snap.Git.ModifiedPaths) == 0 {
			rc := newRow()
			rc.writeRaw(pal.muted + "Working tree clean — no modified files." + term.SeqResetSGR)
		}

	case core.DrawerAgents:
		ra := newRow()
		ra.writeRaw(fmt.Sprintf("🐝 Swarm %q · %d working · %d waiting · %d done  ",
			firstNonEmpty(snap.Swarm.Title, "Session Agents"),
			snap.Swarm.WorkingCount, snap.Swarm.WaitingCount, snap.Swarm.DoneCount))
		ra.addPill("agents:open-dash", pal.accent+"[≡ Full Dashboard]"+term.SeqResetSGR,
			hudURI(convID, "dashboard/open"), "", "Open Swarm & Multi-Session Board")

		for i, w := range snap.Swarm.Workers {
			rw := newRow()
			badge := pal.ok + "●"
			if w.State == "working" {
				badge = pal.warn + "⟳"
			}
			rw.writeRaw(fmt.Sprintf("%s%s %-18s %-10s %s", badge, term.SeqResetSGR, w.Name, w.State, term.TruncateANSI(w.Task, max(20, width-42))))
			if w.ConversationID != "" {
				rw.writeRaw(" ")
				rw.addPill(fmt.Sprintf("agents:copy:%d", i), pal.accent+"[Copy ID]"+term.SeqResetSGR,
					hudURI(convID, "copy?text="+url.QueryEscape(w.ConversationID)), "", "Copy worker conversation ID")
			}
		}
		if len(snap.Swarm.Workers) == 0 && snap.Status != nil {
			for _, sa := range snap.Status.Subagents {
				rs := newRow()
				rs.writeRaw(fmt.Sprintf("● %-18s %-10s %s", sa.Name, sa.Status, sa.Model))
			}
		}

	case core.DrawerTools:
		for _, st := range snap.Transcript.UpdateSteps {
			rs := newRow()
			icon := "☐"
			col := pal.muted
			switch st.Status {
			case "done":
				icon, col = "☑", pal.ok
			case "in_progress":
				icon, col = "▶", pal.warn
			case "failed":
				icon, col = "✗", pal.crit
			}
			rs.writeRaw(fmt.Sprintf("%s%s %s%s", col, icon, st.Title, term.SeqResetSGR))
		}
		for _, tl := range append(snap.Transcript.ActiveTools, snap.Transcript.RecentTools...) {
			rt := newRow()
			rt.writeRaw(fmt.Sprintf("⚙ %-14s %-8s %s (%dms)", tl.Name, tl.Status, tl.Target, tl.DurationMs))
		}
		if len(rows) == 0 {
			re := newRow()
			re.writeRaw(pal.muted + "No recent tool invocations or checklist steps yet." + term.SeqResetSGR)
		}

	case core.DrawerCheckpoints:
		if len(snap.Checkpoints) == 0 {
			re := newRow()
			re.writeRaw(pal.muted + "No Git shadow checkpoints recorded in this session yet." + term.SeqResetSGR)
		}
		for i := len(snap.Checkpoints) - 1; i >= 0; i-- {
			cp := snap.Checkpoints[i]
			rc := newRow()
			rc.addPill(fmt.Sprintf("chk:undo:%d", cp.Turn), pal.warn+fmt.Sprintf("[↶ Undo #%d]", cp.Turn)+term.SeqResetSGR,
				hudURI(convID, fmt.Sprintf("checkpoint/undo/%d", cp.Turn)), "",
				fmt.Sprintf("Restore workspace files to turn #%d", cp.Turn))
			rc.writeRaw(fmt.Sprintf(" %s · %d files · %s",
				cp.Timestamp.Format("15:04:05"), len(cp.FilesChanged), cp.PromptPreview))
		}

	case core.DrawerTheme:
		rp := newRow()
		rp.writeRaw("Presets: ")
		curP := core.NormalizePreset(string(firstNonEmptyPreset(snap.UI.ActivePreset, snap.Config.Preset)))
		for _, p := range []core.Preset{core.PresetZen, core.PresetCompact, core.PresetStandard, core.PresetFull} {
			st := pal.muted
			if p == curP {
				st = pal.hoverSGR
			}
			rp.addPill("theme:preset:"+string(p), st+"["+capitalize(string(p))+"]"+term.SeqResetSGR,
				hudURI(convID, "preset/set/"+string(p)), "", "Switch to "+string(p)+" preset")
			rp.writeRaw(" ")
		}

		rt := newRow()
		rt.writeRaw("Themes:  ")
		curT := strings.ToLower(firstNonEmpty(snap.UI.ActiveTheme, snap.Config.Theme, "antigravity"))
		for _, th := range core.BuiltInThemes {
			st := pal.accent
			if th == curT {
				st = pal.hoverSGR
			}
			rt.addPill("theme:set:"+th, st+"["+th+"]"+term.SeqResetSGR,
				hudURI(convID, "theme/set/"+th), "", "Apply "+th+" theme")
			rt.writeRaw(" ")
		}
	}

	return rows
}

func hudURI(convID, suffix string) string {
	sep := "?"
	if strings.Contains(suffix, "?") {
		sep = "&"
	}
	return "agy-hud://" + suffix + sep + "s=" + url.QueryEscape(convID)
}

func smoothBar(pct float64, width int) string {
	if width <= 0 {
		width = 8
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	eighths := int((pct / 100.0) * float64(width*8))
	full := eighths / 8
	rem := eighths % 8
	partials := []string{"", "▏", "▎", "▍", "▌", "▋", "▊", "▉"}

	var b strings.Builder
	for i := 0; i < width; i++ {
		switch {
		case i < full:
			b.WriteRune('█')
		case i == full && rem > 0:
			b.WriteString(partials[rem])
		default:
			b.WriteRune('░')
		}
	}
	return b.String()
}

func contextPercent(snap *core.HudSnapshot) float64 {
	if snap == nil || snap.Status == nil || snap.Status.ContextWindow == nil {
		return 0
	}
	cw := snap.Status.ContextWindow
	if cw.UsedPercentage != nil {
		return *cw.UsedPercentage
	}
	if cw.ContextWindowSize > 0 {
		return float64(cw.TotalInputTokens+cw.TotalOutputTokens) * 100.0 / float64(cw.ContextWindowSize)
	}
	return 0
}

func activeToast(snap *core.HudSnapshot) string {
	if snap == nil || snap.UI.ToastMessage == "" {
		return ""
	}
	if snap.UI.ToastExpiresAt != nil && time.Now().After(*snap.UI.ToastExpiresAt) {
		return ""
	}
	return snap.UI.ToastMessage
}

func shortModel(name string, preset core.Preset) string {
	if preset == core.PresetFull {
		return name
	}
	s := strings.TrimPrefix(name, "Gemini ")
	if preset == core.PresetZen && len(s) > 12 {
		return s[:12]
	}
	return s
}

func capitalize(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func drawerTitle(k core.DrawerKind) string {
	switch k {
	case core.DrawerQuota:
		return "🔋 Usage & Model Quota"
	case core.DrawerContext:
		return "🧠 Context & Token X-Ray"
	case core.DrawerMedia:
		return "🖼 Attachments & Clipboard"
	case core.DrawerGit:
		return "🌿 Workspace Git & Diff"
	case core.DrawerAgents:
		return "🐝 Swarm & Subagents"
	case core.DrawerTools:
		return "⚙ Tools & Steps"
	case core.DrawerCheckpoints:
		return "↶ Git Shadow Checkpoints"
	case core.DrawerTheme:
		return "🎨 Theme & Preset Picker"
	default:
		return "HUD Inspector"
	}
}

func shortDrawerTab(k core.DrawerKind) string {
	switch k {
	case core.DrawerQuota:
		return "Quota"
	case core.DrawerContext:
		return "Ctx"
	case core.DrawerMedia:
		return "Img"
	case core.DrawerGit:
		return "Git"
	case core.DrawerAgents:
		return "Swarm"
	case core.DrawerTools:
		return "Tools"
	case core.DrawerCheckpoints:
		return "Undo"
	case core.DrawerTheme:
		return "Theme"
	default:
		return string(k)
	}
}

func formatBytes(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1fMB", float64(b)/float64(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0fKB", float64(b)/float64(1<<10))
	default:
		return fmt.Sprintf("%dB", b)
	}
}

func firstNonEmptyPreset(vals ...core.Preset) core.Preset {
	for _, v := range vals {
		if strings.TrimSpace(string(v)) != "" {
			return v
		}
	}
	return core.PresetStandard
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}
