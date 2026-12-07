package imgviewer

import (
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/i18n"
	"github.com/redpeak5421/antigravity-hud/internal/term"
	"github.com/redpeak5421/antigravity-hud/internal/width"
)

type viewerPalette struct {
	noColor bool
	accent  string
	muted   string
	ok      string
	warn    string
	crit    string
	border  string
	bold    string
	reset   string
}

func resolvePalette(themeName string) viewerPalette {
	if strings.TrimSpace(os.Getenv("NO_COLOR")) != "" ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") {
		return viewerPalette{noColor: true}
	}

	switch strings.ToLower(strings.TrimSpace(themeName)) {
	case "grok-neon":
		return viewerPalette{
			accent: "\x1b[38;2;0;245;212m",
			muted:  "\x1b[38;2;148;163;184m",
			ok:     "\x1b[38;2;52;211;153m",
			warn:   "\x1b[38;2;251;191;36m",
			crit:   "\x1b[38;2;244;63;94m",
			border: "\x1b[38;2;0;180;216m",
			bold:   "\x1b[1;38;2;0;245;212m",
			reset:  term.SeqResetSGR,
		}
	case "catppuccin":
		return viewerPalette{
			accent: "\x1b[38;2;203;166;247m",
			muted:  "\x1b[38;2;166;173;200m",
			ok:     "\x1b[38;2;166;227;161m",
			warn:   "\x1b[38;2;249;226;175m",
			crit:   "\x1b[38;2;243;139;168m",
			border: "\x1b[38;2;137;180;250m",
			bold:   "\x1b[1;38;2;203;166;247m",
			reset:  term.SeqResetSGR,
		}
	case "tokyo-night":
		return viewerPalette{
			accent: "\x1b[38;2;122;162;247m",
			muted:  "\x1b[38;2;169;177;214m",
			ok:     "\x1b[38;2;158;206;106m",
			warn:   "\x1b[38;2;224;175;104m",
			crit:   "\x1b[38;2;247;118;142m",
			border: "\x1b[38;2;86;95;137m",
			bold:   "\x1b[1;38;2;125;207;255m",
			reset:  term.SeqResetSGR,
		}
	case "nord":
		return viewerPalette{
			accent: "\x1b[38;2;136;192;208m",
			muted:  "\x1b[38;2;165;177;194m",
			ok:     "\x1b[38;2;163;190;140m",
			warn:   "\x1b[38;2;235;203;139m",
			crit:   "\x1b[38;2;191;97;106m",
			border: "\x1b[38;2;129;161;193m",
			bold:   "\x1b[1;38;2;136;192;208m",
			reset:  term.SeqResetSGR,
		}
	case "gruvbox":
		return viewerPalette{
			accent: "\x1b[38;2;250;189;47m",
			muted:  "\x1b[38;2;189;174;147m",
			ok:     "\x1b[38;2;184;187;38m",
			warn:   "\x1b[38;2;254;128;25m",
			crit:   "\x1b[38;2;251;73;52m",
			border: "\x1b[38;2;146;131;116m",
			bold:   "\x1b[1;38;2;250;189;47m",
			reset:  term.SeqResetSGR,
		}
	case "light":
		return viewerPalette{
			accent: "\x1b[38;2;2;132;199m",
			muted:  "\x1b[38;2;100;116;139m",
			ok:     "\x1b[38;2;5;150;105m",
			warn:   "\x1b[38;2;217;119;6m",
			crit:   "\x1b[38;2;225;29;72m",
			border: "\x1b[38;2;100;116;139m",
			bold:   "\x1b[1;38;2;2;132;199m",
			reset:  term.SeqResetSGR,
		}
	case "zen-mono":
		return viewerPalette{
			accent: "\x1b[1m",
			muted:  "\x1b[2m",
			ok:     "\x1b[37m",
			warn:   "\x1b[1m",
			crit:   "\x1b[1;31m",
			border: "\x1b[2m",
			bold:   "\x1b[1m",
			reset:  term.SeqResetSGR,
		}
	default: // "antigravity"
		return viewerPalette{
			accent: "\x1b[38;2;56;189;248m",
			muted:  "\x1b[38;2;148;163;184m",
			ok:     "\x1b[38;2;52;211;153m",
			warn:   "\x1b[38;2;251;191;36m",
			crit:   "\x1b[38;2;244;63;94m",
			border: "\x1b[38;2;100;116;139m",
			bold:   "\x1b[1;38;2;56;189;248m",
			reset:  term.SeqResetSGR,
		}
	}
}

func (p viewerPalette) wrap(color, text string) string {
	if p.noColor || color == "" || text == "" {
		return text
	}
	return color + text + p.reset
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

func (rw *rowWriter) button(id, styled, uri, tip string) {
	w := term.VisibleWidth(styled)
	if uri != "" && w > 0 {
		rw.rects = append(rw.rects, core.Rect{
			X:         rw.col,
			Y:         0,
			W:         w,
			H:         1,
			ID:        id,
			ActionURI: uri,
			Tooltip:   tip,
		})
	}
	rw.buf.WriteString(styled)
	rw.col += w
}

type toolbarButton struct {
	id    string
	label string
	color string
	uri   string
	tip   string
}

// RenderFrame renders the floating/inset TUI Image Preview Sub-Window into (cols x rows)
// cells, returning UI lines, spatial hit-targets, inset window bounds, canvas row span,
// and any Kitty/iTerm2 pixel overlay payload.
func RenderFrame(state *State, cols, rows int, cellPxW, cellPxH float64) FrameResult {
	if state == nil {
		state = NewState(Options{})
	}
	if cols <= 0 {
		cols = 100
	}
	if rows <= 0 {
		rows = 28
	}
	if cols < 20 {
		cols = 20
	}
	if rows < 7 {
		rows = 7
	}
	if cellPxW <= 0 || math.IsNaN(cellPxW) || math.IsInf(cellPxW, 0) {
		cellPxW = 20.0
	}
	if cellPxH <= 0 || math.IsNaN(cellPxH) || math.IsInf(cellPxH, 0) {
		cellPxH = 40.0
	}

	cat := state.catalog()
	pal := resolvePalette(state.Config.Theme)

	// Inset Sub-Window Geometry: floating margin on >=88x22, full-bleed on smaller viewports.
	marginX, marginY := 0, 0
	if cols >= 88 && rows >= 22 {
		marginX = 2
		marginY = 1
	}
	winW := cols - marginX*2
	winH := rows - marginY*2
	innerW := max(2, winW-4)

	winRect := core.Rect{
		X:  marginX,
		Y:  marginY,
		W:  winW,
		H:  winH,
		ID: "viewer:window",
	}

	leftMargin := strings.Repeat(" ", marginX)

	hasFilmstrip := len(state.Items) > 1 && winH >= 7
	chromeRows := 4 // Top border, Toolbar, Divider, Bottom border
	if hasFilmstrip {
		chromeRows = 5
	}
	canvasRows := max(2, winH-chromeRows)
	canvasStartX := marginX + 2
	canvasStartY := marginY + 3
	canvasEndY := canvasStartY + canvasRows - 1

	var currentItem *ViewerItem
	if len(state.Items) > 0 {
		if state.Selected < 0 {
			state.Selected = 0
		}
		if state.Selected >= len(state.Items) {
			state.Selected = len(state.Items) - 1
		}
		currentItem = &state.Items[state.Selected]
	}

	lines := make([]string, 0, rows)
	var rects []core.Rect

	// Top inset margin rows
	for i := 0; i < marginY; i++ {
		lines = append(lines, "")
	}

	// Row 0: Top Border + Title Bar + clickable [✕ Close Esc]
	topLine, topRects := buildTopBorderRow(state, currentItem, marginX, marginY, winW, pal, cat)
	lines = append(lines, topLine)
	rects = append(rects, topRects...)

	// Row 1: Toolbar & Metadata Row
	toolbarRW := buildToolbarRow(state, currentItem, innerW, pal, cat)
	toolbarY := len(lines)
	lines = append(lines, frameInnerRow(leftMargin, toolbarRW.buf.String(), innerW, pal))
	for _, r := range toolbarRW.rects {
		if r.ActionURI == "" || r.X >= innerW {
			continue
		}
		if r.X+r.W > innerW {
			r.W = innerW - r.X
		}
		if r.W <= 0 {
			continue
		}
		r.X += canvasStartX
		r.Y = toolbarY
		rects = append(rects, r)
	}

	// Row 2: Horizontal Divider
	divLine := leftMargin + pal.wrap(pal.border, "├"+strings.Repeat("─", max(0, winW-2))+"┤")
	lines = append(lines, divLine)

	// Rows 3 .. 3+canvasRows-1: Dedicated Image Canvas
	canvasLines, overlay := buildCanvasRows(state, currentItem, leftMargin, cols, rows, canvasStartX, canvasStartY, innerW, canvasRows, cellPxW, cellPxH, pal, cat)
	lines = append(lines, canvasLines...)

	// Optional Filmstrip Row (when len(items) > 1)
	if hasFilmstrip {
		filmRW := buildFilmstripRow(state, innerW, pal, cat)
		filmY := len(lines)
		lines = append(lines, frameInnerRow(leftMargin, filmRW.buf.String(), innerW, pal))
		for _, r := range filmRW.rects {
			if r.ActionURI == "" || r.X >= innerW {
				continue
			}
			if r.X+r.W > innerW {
				r.W = innerW - r.X
			}
			if r.W <= 0 {
				continue
			}
			r.X += canvasStartX
			r.Y = filmY
			rects = append(rects, r)
		}
	}

	// Bottom Border + Shortcut Footer
	lines = append(lines, buildBottomBorderRow(state, leftMargin, winW, pal, cat))

	// Bottom inset margin rows
	for len(lines) < rows {
		lines = append(lines, "")
	}

	// Apply pure SGR underline (\x1b[4m) on hovered clickable Rect (zero bg/reverse SGR).
	if state.HoveredID != "" {
		for _, r := range rects {
			if r.ID != state.HoveredID || r.ActionURI == "" {
				continue
			}
			for dy := 0; dy < max(1, r.H); dy++ {
				ry := r.Y + dy
				if ry >= 0 && ry < len(lines) {
					lines[ry] = term.UnderlineCellSpan(lines[ry], r.X, r.W)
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
	state.LastWinRect = winRect

	return FrameResult{
		Output:     out,
		Overlay:    overlay,
		WindowRect: winRect,
		CanvasTopY: canvasStartY,
		CanvasBotY: canvasEndY,
	}
}

func frameInnerRow(leftMargin, content string, innerW int, pal viewerPalette) string {
	return leftMargin +
		pal.wrap(pal.border, "│ ") +
		term.PadRightANSI(content, innerW) +
		pal.wrap(pal.border, " │")
}

func buildTopBorderRow(state *State, item *ViewerItem, marginX, marginY, winW int, pal viewerPalette, cat i18n.Catalog) (string, []core.Rect) {
	closeLabel := "[✕ " + cat.BtnClose + " Esc]"
	if winW < 56 || term.VisibleWidth(closeLabel) > winW/2 {
		closeLabel = "[✕ Esc]"
	}
	if winW < 30 {
		closeLabel = "[✕]"
	}
	closeW := term.VisibleWidth(closeLabel)

	// Layout: "╭─ " (3) + title (titleW) + " " (1) + "─"*dash (dash>=1) + " " (1) + closeBtn (closeW) + " ─╮" (3)
	// Total = titleW + dash + closeW + 8 == winW
	maxTitleW := winW - closeW - 9
	var titleStyled string
	if maxTitleW > 0 {
		titleStyled = formatTopTitle(state, item, maxTitleW, pal, cat)
	}

	var rw rowWriter
	rw.text(pal.wrap(pal.border, "╭─ "))
	if titleStyled != "" {
		rw.text(titleStyled)
		rw.text(" ")
	}
	rightReserve := 1 + closeW + 3 // " " + closeLabel + " ─╮"
	dashCount := winW - rw.col - rightReserve
	if dashCount < 0 {
		dashCount = 0
	}
	if dashCount > 0 {
		rw.text(pal.wrap(pal.border, strings.Repeat("─", dashCount)))
	}
	if rw.col+1+closeW+3 <= winW {
		rw.text(" ")
	}
	rw.button("viewer:close", pal.wrap(pal.crit, closeLabel), "viewer://close", cat.BtnClose)
	rem := winW - rw.col
	switch {
	case rem >= 3:
		rw.text(pal.wrap(pal.border, " "+strings.Repeat("─", rem-2)+"╮"))
	case rem == 2:
		rw.text(pal.wrap(pal.border, "─╮"))
	case rem == 1:
		rw.text(pal.wrap(pal.border, "╮"))
	}

	line := strings.Repeat(" ", marginX) + term.TruncateANSI(rw.buf.String(), winW)
	var outRects []core.Rect
	for _, r := range rw.rects {
		if r.X >= winW {
			continue
		}
		if r.X+r.W > winW {
			r.W = winW - r.X
		}
		if r.W <= 0 {
			continue
		}
		r.X += marginX
		r.Y = marginY
		outRects = append(outRects, r)
	}
	return line, outRects
}

func formatTopTitle(state *State, item *ViewerItem, maxW int, pal viewerPalette, cat i18n.Catalog) string {
	base := "🖼 " + cat.ViewerTitle
	counter := ""
	if len(state.Items) > 0 {
		counter = fmt.Sprintf(" [%d/%d]", state.Selected+1, len(state.Items))
	}
	headPlain := base + counter
	headW := term.VisibleWidth(headPlain)

	if item == nil || headW >= maxW-4 {
		truncated := width.Truncate(headPlain, maxW, "…")
		return pal.wrap(pal.bold, truncated)
	}

	sep := " · "
	availName := maxW - headW - term.VisibleWidth(sep)
	if availName < 4 {
		return pal.wrap(pal.bold, width.Truncate(headPlain, maxW, "…"))
	}
	nameStr := width.Truncate(item.Name, availName, "…")
	return pal.wrap(pal.bold, base) +
		pal.wrap(pal.accent, counter) +
		pal.wrap(pal.muted, sep) +
		pal.wrap(pal.accent, nameStr)
}

func buildToolbarRow(state *State, item *ViewerItem, innerW int, pal viewerPalette, cat i18n.Catalog) *rowWriter {
	rw := &rowWriter{}

	proto := state.EffectiveProtocol()
	isHD := proto == "kitty" || proto == "iterm2"
	modeFull := "[▀ " + cat.ViewerModeBlock + "]"
	modeShort := "[▀ 24b]"
	modeTiny := "[▀]"
	modeColor := pal.warn
	if isHD {
		modeFull = "[✦ " + cat.ViewerModeHD + "]"
		modeShort = "[✦ HD]"
		modeTiny = "[✦]"
		modeColor = pal.ok
	}

	if item == nil {
		modeBtn := modeFull
		if term.VisibleWidth(modeBtn)+6 > innerW {
			modeBtn = modeShort
		}
		rw.button("viewer:mode", pal.wrap(modeColor, modeBtn), "viewer://mode/toggle", cat.ViewerModeHD)
		avail := innerW - rw.col - 2
		if avail > 4 {
			rw.text("  " + pal.wrap(pal.muted, width.Truncate(cat.Tab3MediaEmpty, avail, "…")))
		}
		return rw
	}

	// Build metadata strings at decreasing verbosity tiers.
	dims := ""
	if item.Width > 0 && item.Height > 0 {
		dims = fmt.Sprintf("%d×%d", item.Width, item.Height)
	}
	sizeStr := ""
	if item.Bytes > 0 {
		sizeStr = formatBytes(item.Bytes)
	}
	tokStr := ""
	if item.EstTokens > 0 {
		tokStr = fmt.Sprintf("~%d %s", item.EstTokens, cat.UnitTokShort)
	}

	metaFull := joinNonEmpty(" · ", dims, sizeStr, tokStr)
	metaMedium := joinNonEmpty(" · ", dims, sizeStr)
	metaTiny := dims
	if metaTiny == "" {
		metaTiny = sizeStr
	}

	zoomPct := fmt.Sprintf("%d%%", int(math.Round(state.Zoom*100)))
	zoomColor := pal.muted
	if state.Zoom > 1.001 {
		zoomColor = pal.accent
	}

	multi := len(state.Items) > 1
	zoomed := state.Zoom > 1.001
	isStaged := item.Kind == "staged"

	pinFull := "[📌 " + cat.ViewerBtnPin + "]"
	pinColor := pal.muted
	if item.Pinned {
		pinFull = "[📌 " + cat.ViewerBtnPinned + "]"
		pinColor = pal.ok
	}
	pinShort := "[📌]"

	makeButtons := func(compactNav, compactZoom, compactPinDel, includePan, includeFit, includeNav, includePin bool) []toolbarButton {
		var btns []toolbarButton
		if multi && includeNav {
			if compactNav {
				btns = append(btns,
					toolbarButton{id: "viewer:prev", label: "[◀]", color: pal.accent, uri: "viewer://nav/prev", tip: cat.BtnPrev},
					toolbarButton{id: "viewer:next", label: "[▶]", color: pal.accent, uri: "viewer://nav/next", tip: cat.BtnNext},
				)
			} else {
				btns = append(btns,
					toolbarButton{id: "viewer:prev", label: "[◀ " + cat.BtnPrev + "]", color: pal.accent, uri: "viewer://nav/prev", tip: cat.BtnPrev},
					toolbarButton{id: "viewer:next", label: "[" + cat.BtnNext + " ▶]", color: pal.accent, uri: "viewer://nav/next", tip: cat.BtnNext},
				)
			}
		}
		if compactZoom {
			btns = append(btns,
				toolbarButton{id: "viewer:zoom-in", label: "[+]", color: pal.accent, uri: "viewer://zoom/in", tip: cat.ViewerBtnZoomIn},
				toolbarButton{id: "viewer:zoom-out", label: "[-]", color: pal.accent, uri: "viewer://zoom/out", tip: cat.ViewerBtnZoomOut},
			)
			if includeFit {
				btns = append(btns, toolbarButton{id: "viewer:zoom-fit", label: "[0]", color: pal.muted, uri: "viewer://zoom/fit", tip: cat.ViewerBtnFit})
			}
		} else {
			btns = append(btns,
				toolbarButton{id: "viewer:zoom-in", label: "[" + cat.ViewerBtnZoomIn + "]", color: pal.accent, uri: "viewer://zoom/in", tip: cat.ViewerBtnZoomIn},
				toolbarButton{id: "viewer:zoom-out", label: "[" + cat.ViewerBtnZoomOut + "]", color: pal.accent, uri: "viewer://zoom/out", tip: cat.ViewerBtnZoomOut},
			)
			if includeFit {
				btns = append(btns, toolbarButton{id: "viewer:zoom-fit", label: "[" + cat.ViewerBtnFit + "]", color: pal.muted, uri: "viewer://zoom/fit", tip: cat.ViewerBtnFit})
			}
		}
		if zoomed && includePan {
			btns = append(btns,
				toolbarButton{id: "viewer:pan-left", label: "[◀]", color: pal.ok, uri: "viewer://pan/left", tip: cat.ViewerPanHelp},
				toolbarButton{id: "viewer:pan-up", label: "[▲]", color: pal.ok, uri: "viewer://pan/up", tip: cat.ViewerPanHelp},
				toolbarButton{id: "viewer:pan-down", label: "[▼]", color: pal.ok, uri: "viewer://pan/down", tip: cat.ViewerPanHelp},
				toolbarButton{id: "viewer:pan-right", label: "[▶]", color: pal.ok, uri: "viewer://pan/right", tip: cat.ViewerPanHelp},
			)
		}
		if isStaged && includePin {
			lbl := pinFull
			if compactPinDel {
				lbl = pinShort
			}
			btns = append(btns, toolbarButton{id: "viewer:pin", label: lbl, color: pinColor, uri: "viewer://item/pin", tip: cat.ViewerBtnPin})
		}
		delLbl := "[🗑 " + cat.BtnDelete + " ×]"
		if compactPinDel {
			delLbl = "[🗑 ×]"
		}
		btns = append(btns, toolbarButton{id: "viewer:delete", label: delLbl, color: pal.crit, uri: "viewer://item/delete", tip: cat.BtnDelete})
		return btns
	}

	buttonsWidth := func(btns []toolbarButton) int {
		w := 0
		for i, b := range btns {
			if i > 0 {
				w++
			}
			w += term.VisibleWidth(b.label)
		}
		return w
	}

	leftWidth := func(meta, modeLbl, zoomLbl string) int {
		w := 0
		if meta != "" {
			w += term.VisibleWidth(meta) + 1
		}
		if modeLbl != "" {
			w += term.VisibleWidth(modeLbl) + 1
		}
		w += term.VisibleWidth(zoomLbl)
		return w
	}

	type tier struct {
		meta    string
		modeLbl string
		btns    []toolbarButton
	}

	candidates := []tier{
		// Tier 0: full metadata + full mode + full buttons + pan arrows (when zoomed)
		{meta: metaFull, modeLbl: modeFull, btns: makeButtons(false, false, false, true, true, true, true)},
		// Tier 1: full metadata + full mode + full buttons (no pan)
		{meta: metaFull, modeLbl: modeFull, btns: makeButtons(false, false, false, false, true, true, true)},
		// Tier 2: medium metadata + full mode + full buttons (keeps all localized buttons at ~110-120 cols)
		{meta: metaMedium, modeLbl: modeFull, btns: makeButtons(false, false, false, false, true, true, true)},
		// Tier 3: full metadata + full mode + compact nav arrows + full zoom/pin/delete
		{meta: metaFull, modeLbl: modeFull, btns: makeButtons(true, false, false, false, true, true, true)},
		// Tier 4: medium metadata + full mode + compact nav/zoom + full pin/delete (with pan if zoomed)
		{meta: metaMedium, modeLbl: modeFull, btns: makeButtons(true, true, false, true, true, true, true)},
		// Tier 5: medium metadata + full mode + compact nav/zoom + full pin/delete
		{meta: metaMedium, modeLbl: modeFull, btns: makeButtons(true, true, false, false, true, true, true)},
		// Tier 6: full metadata + full mode + compact buttons (with pan if zoomed)
		{meta: metaFull, modeLbl: modeFull, btns: makeButtons(true, true, true, true, true, true, true)},
		// Tier 7: full metadata + full mode + compact buttons
		{meta: metaFull, modeLbl: modeFull, btns: makeButtons(true, true, true, false, true, true, true)},
		// Tier 8: medium metadata + short mode + compact buttons (with pan if zoomed)
		{meta: metaMedium, modeLbl: modeShort, btns: makeButtons(true, true, true, true, true, true, true)},
		// Tier 9: medium metadata + short mode + compact buttons
		{meta: metaMedium, modeLbl: modeShort, btns: makeButtons(true, true, true, false, true, true, true)},
		// Tier 10: tiny metadata + short mode + compact buttons
		{meta: metaTiny, modeLbl: modeShort, btns: makeButtons(true, true, true, false, true, true, true)},
		// Tier 11: tiny metadata + tiny mode + essential buttons
		{meta: metaTiny, modeLbl: modeTiny, btns: makeButtons(true, true, true, false, false, true, true)},
		// Tier 12: ultra-narrow fallback
		{meta: "", modeLbl: modeTiny, btns: makeButtons(true, true, true, false, false, false, false)},
	}

	chosen := candidates[len(candidates)-1]
	for _, cand := range candidates {
		lw := leftWidth(cand.meta, cand.modeLbl, zoomPct)
		bw := buttonsWidth(cand.btns)
		if lw+1+bw <= innerW {
			chosen = cand
			break
		}
	}

	// Render left metadata + clickable mode badge + zoom badge
	if chosen.meta != "" {
		rw.text(pal.wrap(pal.muted, chosen.meta))
		rw.text(" ")
	}
	if chosen.modeLbl != "" {
		rw.button("viewer:mode", pal.wrap(modeColor, chosen.modeLbl), "viewer://mode/toggle", chosen.modeLbl)
		rw.text(" ")
	}
	rw.text(pal.wrap(zoomColor, zoomPct))

	// Right-align interactive buttons cleanly, dropping trailing buttons only if ultra-narrow.
	btns := chosen.btns
	for len(btns) > 0 && rw.col+1+buttonsWidth(btns) > innerW {
		btns = btns[:len(btns)-1]
	}
	bw := buttonsWidth(btns)
	spacer := innerW - rw.col - bw
	if spacer > 0 {
		rw.text(strings.Repeat(" ", spacer))
	}
	for i, b := range btns {
		if i > 0 {
			rw.text(" ")
		}
		rw.button(b.id, pal.wrap(b.color, b.label), b.uri, b.tip)
	}
	return rw
}

func buildCanvasRows(
	state *State,
	item *ViewerItem,
	leftMargin string,
	cols, rows int,
	canvasStartX, canvasStartY int,
	innerW, canvasRows int,
	cellPxW, cellPxH float64,
	pal viewerPalette,
	cat i18n.Catalog,
) ([]string, GraphicsOverlay) {
	blankCanvasLine := frameInnerRow(leftMargin, "", innerW, pal)
	lines := make([]string, 0, canvasRows)

	renderCenteredMessages := func(msgs []string) []string {
		out := make([]string, 0, canvasRows)
		topPad := max(0, (canvasRows-len(msgs))/2)
		for r := 0; r < canvasRows; r++ {
			idx := r - topPad
			if idx >= 0 && idx < len(msgs) {
				msg := term.TruncateANSI(msgs[idx], innerW)
				padL := max(0, (innerW-term.VisibleWidth(msg))/2)
				out = append(out, frameInnerRow(leftMargin, strings.Repeat(" ", padL)+msg, innerW, pal))
			} else {
				out = append(out, blankCanvasLine)
			}
		}
		return out
	}

	if item == nil {
		return renderCenteredMessages([]string{
			pal.wrap(pal.muted, width.Truncate(cat.Tab3MediaEmpty, innerW, "…")),
		}), GraphicsOverlay{}
	}

	placement, key, err := state.getOrBuildPlacement(*item, innerW, canvasRows, cellPxW, cellPxH)
	if err != nil || placement == nil {
		fallback := []string{
			pal.wrap(pal.warn, "⚠ "+width.Truncate(cat.LightboxDecodeError, max(4, innerW-2), "…")),
			pal.wrap(pal.muted, width.Truncate(cat.MediaMetaFile+": "+item.Name, innerW, "…")),
		}
		if item.Width > 0 && item.Height > 0 {
			meta := fmt.Sprintf("%d×%d", item.Width, item.Height)
			if item.Bytes > 0 {
				meta += " · " + formatBytes(item.Bytes)
			}
			fallback = append(fallback, pal.wrap(pal.muted, width.Truncate(meta, innerW, "…")))
		}
		return renderCenteredMessages(fallback), GraphicsOverlay{}
	}

	if placement.Protocol == "halfblock" {
		hbRows := placement.HalfBlockRows
		if len(hbRows) > canvasRows {
			hbRows = hbRows[:canvasRows]
		}
		topPad := max(0, min(placement.OffsetRow, canvasRows-len(hbRows)))
		for r := 0; r < canvasRows; r++ {
			imgIdx := r - topPad
			if imgIdx >= 0 && imgIdx < len(hbRows) {
				rowStr := term.TruncateANSI(hbRows[imgIdx], innerW)
				rowW := term.VisibleWidth(rowStr)
				padL := max(0, (innerW-rowW)/2)
				padR := max(0, innerW-padL-rowW)
				line := leftMargin +
					pal.wrap(pal.border, "│ ") +
					strings.Repeat(" ", padL) +
					rowStr +
					term.SeqResetSGR +
					strings.Repeat(" ", padR) +
					pal.wrap(pal.border, " │")
				lines = append(lines, line)
			} else {
				lines = append(lines, blankCanvasLine)
			}
		}
		return lines, GraphicsOverlay{Protocol: "halfblock"}
	}

	// Native Kitty / iTerm2 pixel placement: keep canvas cells blank spaces so pixels render cleanly.
	for r := 0; r < canvasRows; r++ {
		lines = append(lines, blankCanvasLine)
	}
	topRow := canvasStartY + placement.OffsetRow + 1
	leftCol := canvasStartX + placement.OffsetCol + 1
	overlay := GraphicsOverlay{
		Protocol:      placement.Protocol,
		TopRow:        topRow,
		LeftCol:       leftCol,
		PlacementKey:  formatPlacementKey(key, cols, rows, topRow, leftCol, state.Config.Theme),
		EscapePayload: placement.EscapePayload,
	}
	return lines, overlay
}

func buildFilmstripRow(state *State, innerW int, pal viewerPalette, cat i18n.Catalog) *rowWriter {
	_ = cat
	rw := &rowWriter{}
	n := len(state.Items)
	if n == 0 {
		return rw
	}

	maxNameW := 16
	showDims := true
	if innerW < 84 {
		maxNameW = 10
		showDims = false
	}
	if innerW < 56 {
		maxNameW = 6
		showDims = false
	}

	formatPill := func(idx int) string {
		it := state.Items[idx]
		prefix := ""
		if idx == state.Selected {
			prefix = "▶ "
		}
		pinMark := ""
		if it.Pinned {
			pinMark = "📌"
		}
		name := width.Truncate(it.Name, maxNameW, "…")
		dims := ""
		if showDims && it.Width > 0 && it.Height > 0 {
			dims = fmt.Sprintf(" (%d×%d)", it.Width, it.Height)
		}
		return fmt.Sprintf("[%s#%d%s %s%s]", prefix, idx+1, pinMark, name, dims)
	}

	// Build pill labels and choose a contiguous slice centered around state.Selected that fits innerW.
	labels := make([]string, n)
	widths := make([]int, n)
	for i := 0; i < n; i++ {
		labels[i] = formatPill(i)
		widths[i] = term.VisibleWidth(labels[i])
	}

	overflowWidth := func(s, e int) (leftW, rightW int) {
		if s > 0 {
			leftW = 2
		}
		hidden := s + (n - 1 - e)
		if hidden > 0 {
			rightW = len(fmt.Sprintf(" +%d", hidden))
		}
		return leftW, rightW
	}

	start := state.Selected
	end := state.Selected
	leftW, rightW := overflowWidth(start, end)
	if innerW < 10 {
		leftW = 0
		rightW = 0
	}
	maxSelW := innerW - leftW - rightW
	if maxSelW < 4 {
		leftW = 0
		rightW = 0
		maxSelW = innerW
	}
	used := widths[state.Selected]
	if used > maxSelW {
		labels[state.Selected] = width.Truncate(labels[state.Selected], maxSelW, "…")
		widths[state.Selected] = term.VisibleWidth(labels[state.Selected])
		used = widths[state.Selected]
	}

	// Reserve exact space for left ("◀ ") and right (" +N") overflow indicators when not all items fit.
	for start > 0 || end < n-1 {
		grew := false
		if end+1 < n {
			extra := 2 + widths[end+1]
			lw, rwNeed := overflowWidth(start, end+1)
			if lw+used+extra+rwNeed <= innerW {
				end++
				used += extra
				grew = true
			}
		}
		if start > 0 {
			extra := 2 + widths[start-1]
			lw, rwNeed := overflowWidth(start-1, end)
			if lw+used+extra+rwNeed <= innerW {
				start--
				used += extra
				grew = true
			}
		}
		if !grew {
			break
		}
	}

	if start > 0 && rw.col+2+widths[start] <= innerW {
		rw.text(pal.wrap(pal.muted, "◀ "))
	}
	for i := start; i <= end; i++ {
		if i > start {
			if rw.col+2 >= innerW {
				break
			}
			rw.text("  ")
		}
		lbl := labels[i]
		if rw.col+term.VisibleWidth(lbl) > innerW {
			break
		}
		col := pal.muted
		if i == state.Selected {
			col = pal.bold
		}
		rw.button(
			fmt.Sprintf("viewer:film:%d", i),
			pal.wrap(col, lbl),
			fmt.Sprintf("viewer://nav/select/%d", i),
			state.Items[i].Name,
		)
	}
	hidden := start + (n - 1 - end)
	if hidden > 0 {
		more := fmt.Sprintf(" +%d", hidden)
		if rw.col+term.VisibleWidth(more) <= innerW {
			rw.text(pal.wrap(pal.muted, more))
		}
	}
	return rw
}

func buildBottomBorderRow(state *State, leftMargin string, winW int, pal viewerPalette, cat i18n.Catalog) string {
	help := cat.ViewerFooterHelp
	if state.Zoom > 1.001 {
		help = cat.ViewerPanHelp
	}

	// Layout: "╰─ " (3) + footer (fW) + " " (1) + "─"*dash (dash>=1) + "╯" (1)
	// Total = fW + dash + 5 == winW -> maxFooterW = winW - 6
	maxFooterW := winW - 6
	if maxFooterW <= 0 {
		return leftMargin + pal.wrap(pal.border, "╰"+strings.Repeat("─", max(0, winW-2))+"╯")
	}

	var footerStyled string
	if cleanStatus := strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(state.StatusMsg)); cleanStatus != "" {
		statusPrefix := "✓ " + cleanStatus
		statusW := term.VisibleWidth(statusPrefix)
		if statusW+3 < maxFooterW {
			remHelp := width.Truncate(help, maxFooterW-statusW-3, "…")
			footerStyled = pal.wrap(pal.ok, statusPrefix) +
				pal.wrap(pal.muted, " · "+remHelp)
		} else {
			footerStyled = pal.wrap(pal.ok, width.Truncate(statusPrefix, maxFooterW, "…"))
		}
	} else {
		footerStyled = pal.wrap(pal.muted, width.Truncate(help, maxFooterW, "…"))
	}

	fW := term.VisibleWidth(footerStyled)
	dashCount := max(1, winW-5-fW)
	return leftMargin +
		pal.wrap(pal.border, "╰─ ") +
		footerStyled +
		pal.wrap(pal.border, " "+strings.Repeat("─", dashCount)+"╯")
}

func formatPlacementKey(k placementCacheKey, cols, rows, topRow, leftCol int, theme string) string {
	return fmt.Sprintf(
		"%s|%d|%d|%s|%dx%d|%dx%d|%d:%d|%d|%d,%d|@%d,%d|%s",
		k.path, k.mtimeUnixNano, k.size, k.protocol,
		cols, rows, k.canvasCols, k.canvasRows, k.cellPxW10, k.cellPxH10,
		k.zoom100, k.panX100, k.panY100, topRow, leftCol,
		strings.ToLower(strings.TrimSpace(theme)),
	)
}

func formatBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	switch {
	case n >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	case n >= 1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func joinNonEmpty(sep string, parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}
