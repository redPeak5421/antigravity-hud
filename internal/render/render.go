package render

import (
	"os"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/config"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/theme"
	"github.com/redpeak5421/antigravity-hud/internal/width"
)

// Render renders a unified HudSnapshot into ANSI status lines + exact spatial core.Rect
// mouse hit-targets across all 4 presets and 4 responsive terminal width stages.
// Never panics and strictly guarantees `VisibleWidth(line) <= out.Width` on every line.
func Render(snap *core.HudSnapshot) core.RenderOutput {
	if snap == nil {
		snap = &core.HudSnapshot{Config: core.DefaultConfig()}
	}

	cfg := resolveEffectiveConfig(snap)
	effW := resolveEffectiveWidth(snap)
	pal := theme.ResolveForSnapshot(&core.HudSnapshot{
		Config: cfg,
		UI:     snap.UI,
	})
	icons := IconsFor(cfg.IconMode)
	stage := classifyStage(effW)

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
		stage:    stage,
		effWidth: effW,
		convID:   convID,
		hovered:  strings.TrimSpace(snap.UI.HoveredID),
		now:      now,
	}

	allSegs := rc.buildAllSegments()
	if len(allSegs) == 0 {
		fallback := width.Truncate(pal.FG(pal.Model, icons.Model+" Antigravity HUD"), effW, "…")
		return core.RenderOutput{
			Lines: []string{fallback},
			Text:  fallback,
			Width: effW,
		}
	}

	// Group segments by logical row (0, 1, 2).
	var rowGroups [3][]segment
	for _, seg := range allSegs {
		r := seg.Row
		if r < 0 {
			r = 0
		} else if r > 2 {
			r = 2
		}
		rowGroups[r] = append(rowGroups[r], seg)
	}

	rawSep := cfg.Separator
	if cfg.IconMode == core.IconModeASCII && strings.Contains(rawSep, "│") {
		rawSep = strings.ReplaceAll(rawSep, "│", "|")
	}
	if stage == stage4Ultra {
		rawSep = " · "
		if cfg.IconMode == core.IconModeASCII {
			rawSep = " | "
		}
	} else if stage == stage3Narrow && width.VisibleWidth(rawSep) > 3 {
		rawSep = " │ "
		if cfg.IconMode == core.IconModeASCII {
			rawSep = " | "
		}
	}
	sepStyled := pal.Dim(rawSep)
	sepW := width.VisibleWidth(rawSep)

	var outLines []string
	var outRects []core.Rect

	for rIdx := 0; rIdx < len(rowGroups); rIdx++ {
		segs := rowGroups[rIdx]
		if len(segs) == 0 {
			continue
		}

		lockSingleLine := shouldLockRowSingleLine(cfg, effW, rIdx)
		lines, rects := layoutRowResponsive(segs, effW, stage, cfg.LineWrap, sepStyled, sepW, len(outLines), lockSingleLine)
		outLines = append(outLines, lines...)
		outRects = append(outRects, rects...)
	}

	return core.RenderOutput{
		Lines: outLines,
		Text:  strings.Join(outLines, "\n"),
		Rects: outRects,
		Width: effW,
	}
}

func resolveEffectiveConfig(snap *core.HudSnapshot) core.Config {
	cfg := snap.Config
	// Handle zero-initialized Config in ad-hoc test snapshots gracefully.
	if cfg.Preset == "" && len(cfg.ElementOrder) == 0 && !cfg.Display.ShowModel && cfg.Theme == "" {
		cfg = core.DefaultConfig()
	}
	cfg = config.Validate(cfg)
	if activeP := strings.TrimSpace(string(snap.UI.ActivePreset)); activeP != "" {
		cfg = core.ApplyPreset(cfg, core.NormalizePreset(activeP))
	}
	if activeT := strings.TrimSpace(snap.UI.ActiveTheme); activeT != "" {
		cfg.Theme = theme.NormalizeThemeName(activeT)
	}
	if snap.UI.DockActive || os.Getenv("AGY_HUD_DOCK_ACTIVE") == "1" || os.Getenv("AGY_HUD_PTY_ACTIVE") == "1" {
		cfg.OSC8Actions = false
		cfg.OSC8Links = false
	}
	return cfg
}

func resolveEffectiveWidth(snap *core.HudSnapshot) int {
	w := snap.TerminalWidth
	if w <= 0 {
		stdinW := 0
		if snap.Status != nil {
			stdinW = snap.Status.TerminalWidth
		}
		w = width.ResolveWidth(stdinW)
	}
	if w < 12 {
		w = 12
	}
	return w
}

// shouldLockRowSingleLine returns true when a logical HUD row must stay locked to a
// constant 1-line height so transient activity (tools, speed, agents, todos) never
// oscillates collapsed HUD line count and triggers full TUI viewport redraws.
// Explicit LineWrapFold mode, PresetFull, and ultra-narrow terminals continue to fold naturally.
func shouldLockRowSingleLine(cfg core.Config, effW, rowIdx int) bool {
	if cfg.LineWrap == core.LineWrapFold {
		return false
	}
	if cfg.LineLayout == core.LineLayoutCompact || cfg.Preset == core.PresetZen || cfg.Preset == core.PresetCompact {
		return rowIdx == 0 && effW >= 55
	}
	if cfg.Preset == core.PresetStandard && cfg.LineLayout == core.LineLayoutExpanded {
		return (rowIdx == 0 || rowIdx == 1) && effW >= 70
	}
	return false
}

// layoutRowResponsive runs the 4-stage priority shedding + separator-boundary line folding engine
// and computes exact (X, Y, W, H) non-overlapping Rects for every interactive span.
func layoutRowResponsive(
	segs []segment,
	effW int,
	stage responsiveStage,
	wrapMode core.LineWrap,
	sepStyled string,
	sepW int,
	baseY int,
	lockSingleLine bool,
) ([]string, []core.Rect) {
	working := make([]segment, len(segs))
	copy(working, segs)

	// Step 1: Priority-based widget shedding (`P4 -> P3 -> P2 -> P1`)
	if lockSingleLine {
		// Lock row to 1 line: shed P4 -> P3 -> P2 first, and only drop P1 (preferring
		// non-Quota widgets like Git) if P0+P1 still exceeds effW, preserving P0 widgets.
		working = shedSegmentsToWidth(working, effW, sepW, 1)
	} else {
		switch wrapMode {
		case core.LineWrapShed:
			// Shed until row fits on a single line (down to P1; P0 is preserved).
			working = shedSegmentsToWidth(working, effW, sepW, 1)

		case core.LineWrapHybrid:
			// In narrow/ultra-narrow terminals, shed low-priority noise first (P4 at <85, P3 at <70, P2 at <55)
			// and then fold remaining high-signal pills cleanly onto continuation lines!
			switch stage {
			case stage3Narrow:
				minShedPrio := 4
				if effW < 70 {
					minShedPrio = 3
				}
				working = shedSegmentsToWidth(working, effW, sepW, minShedPrio)
			case stage4Ultra:
				working = shedSegmentsToWidth(working, effW, sepW, 2)
			}

		case core.LineWrapFold:
			// Keep all segments and fold cleanly at separator boundaries!
		}
	}

	if len(working) == 0 && len(segs) > 0 {
		working = segs[:1]
	}

	allowFold := !lockSingleLine && (wrapMode == core.LineWrapFold || wrapMode == core.LineWrapHybrid)
	maxFoldedLines := 6
	if lockSingleLine {
		maxFoldedLines = 1
	} else if wrapMode == core.LineWrapHybrid && stage == stage4Ultra {
		maxFoldedLines = 3
	}

	// Step 2: Pack segments onto line(s) at separator boundaries and record exact Rects.
	var lines []string
	var rects []core.Rect

	var lineBuf strings.Builder
	curX := 0

	flushLine := func() {
		rawLine := lineBuf.String()
		if width.VisibleWidth(rawLine) > effW {
			rawLine = width.Truncate(rawLine, effW, "…")
		}
		lines = append(lines, rawLine)
		lineBuf.Reset()
		curX = 0
	}

	for idx, seg := range working {
		// Check if adding this segment overflows effW.
		needed := seg.Width
		if curX > 0 {
			needed += sepW
		}

		if curX > 0 && curX+needed > effW {
			if allowFold && len(lines)+1 < maxFoldedLines {
				flushLine()
			} else {
				// Cannot fold further (`LineWrapShed` or hit maxFoldedLines):
				// check if remaining space can fit at least a meaningful truncated segment (>= 8 cells),
				// otherwise drop remaining segments on this line cleanly.
				rem := effW - curX - sepW
				if rem < 8 {
					break
				}
				lineBuf.WriteString(sepStyled)
				curX += sepW
				truncSeg := width.Truncate(seg.Text, rem, "…")
				visTrunc := width.VisibleWidth(truncSeg)
				truncLimit := visTrunc
				if visTrunc < seg.Width && truncLimit > 0 {
					truncLimit-- // exclude trailing 1-cell ellipsis `…`
				}
				lineY := baseY + len(lines)
				rects = appendClampedSpans(rects, seg.Spans, curX, lineY, truncLimit, effW)
				lineBuf.WriteString(truncSeg)
				curX += visTrunc
				_ = idx
				break
			}
		}

		if curX > 0 {
			lineBuf.WriteString(sepStyled)
			curX += sepW
		}

		lineY := baseY + len(lines)
		if seg.Width <= effW-curX {
			rects = appendClampedSpans(rects, seg.Spans, curX, lineY, seg.Width, effW)
			lineBuf.WriteString(seg.Text)
			curX += seg.Width
		} else {
			// Single segment exceeds entire effW (e.g. width=35): grapheme-safe truncate!
			avail := effW - curX
			truncText := width.Truncate(seg.Text, avail, "…")
			visW := width.VisibleWidth(truncText)
			usableSpanLimit := visW
			if visW < seg.Width && usableSpanLimit > 0 {
				usableSpanLimit-- // account for trailing 1-cell ellipsis `…`
			}
			rects = appendClampedSpans(rects, seg.Spans, curX, lineY, usableSpanLimit, effW)
			lineBuf.WriteString(truncText)
			curX += visW
		}
	}

	if curX > 0 || len(lines) == 0 {
		flushLine()
	}

	return lines, rects
}

func appendClampedSpans(dst []core.Rect, spans []hitSpan, baseX, lineY, segLimitW, lineMaxW int) []core.Rect {
	for _, sp := range spans {
		if sp.W <= 0 || sp.RelX >= segLimitW {
			continue
		}
		x := baseX + sp.RelX
		if x >= lineMaxW {
			continue
		}
		w := sp.W
		if sp.RelX+w > segLimitW {
			w = segLimitW - sp.RelX
		}
		if x+w > lineMaxW {
			w = lineMaxW - x
		}
		if w <= 0 {
			continue
		}
		dst = append(dst, core.Rect{
			X:         x,
			Y:         lineY,
			W:         w,
			H:         1,
			ID:        sp.ID,
			ActionURI: sp.ActionURI,
			RightURI:  sp.RightURI,
			Tooltip:   sp.Tooltip,
		})
	}
	return dst
}

func totalRowWidth(segs []segment, sepW int) int {
	if len(segs) == 0 {
		return 0
	}
	sum := 0
	for i, s := range segs {
		if i > 0 {
			sum += sepW
		}
		sum += s.Width
	}
	return sum
}

// shedSegmentsToWidth drops lowest-importance segments (`P4 -> P3 -> ... -> minPriorityToDrop`)
// from right to left until totalRowWidth <= effW, always keeping at least 1 segment.
func shedSegmentsToWidth(segs []segment, effW, sepW, minPriorityToDrop int) []segment {
	out := make([]segment, len(segs))
	copy(out, segs)

	for prio := 4; prio >= minPriorityToDrop; prio-- {
		for len(out) > 1 && totalRowWidth(out, sepW) > effW {
			dropIdx := -1
			// Pass 1: Drop rightmost segment at this priority rank, preserving Controls
			// and Quota whenever another same-priority candidate exists.
			for i := len(out) - 1; i >= 0; i-- {
				if out[i].Priority == prio &&
					out[i].Element != core.ElementControls &&
					out[i].Element != core.ElementQuota {
					dropIdx = i
					break
				}
			}
			// Pass 2: Preserve Controls if Quota is the only other candidate at this priority.
			if dropIdx < 0 {
				for i := len(out) - 1; i >= 0; i-- {
					if out[i].Priority == prio && out[i].Element != core.ElementControls {
						dropIdx = i
						break
					}
				}
			}
			// Pass 3: Fallback if only Controls remains at this priority.
			if dropIdx < 0 {
				for i := len(out) - 1; i >= 0; i-- {
					if out[i].Priority == prio {
						dropIdx = i
						break
					}
				}
			}
			if dropIdx < 0 {
				break
			}
			out = append(out[:dropIdx], out[dropIdx+1:]...)
		}
	}
	return out
}
