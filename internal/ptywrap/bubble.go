package ptywrap

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/config"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/theme"
	"github.com/redpeak5421/antigravity-hud/internal/width"
)

const (
	defaultBubbleHold = 1350 * time.Millisecond
	defaultBubbleStep = 75 * time.Millisecond
)

var bubbleFadeAlphas = [5]float64{0.82, 0.64, 0.46, 0.28, 0.14}

func (s *supervisor) effectiveToastMode() (show bool, style string, light, ascii bool, icon string) {
	cfg := config.Load("")
	if !cfg.Display.ShowToast {
		return false, "off", false, false, ""
	}
	style = strings.ToLower(strings.TrimSpace(cfg.Display.ToastStyle))
	if style == "" {
		style = "bubble"
	}
	if style == "off" {
		return false, "off", false, false, ""
	}
	if style == "bubble" && (os.Getenv("NO_COLOR") != "" || strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb")) {
		return true, "line", false, true, "ok"
	}
	light = strings.EqualFold(cfg.Theme, "light")
	ascii = cfg.IconMode == core.IconModeASCII
	icon = strings.TrimSpace(cfg.Icons.ToolDone)
	if strings.EqualFold(icon, "none") {
		icon = ""
	} else if icon == "" {
		if ascii {
			icon = "ok"
		} else {
			icon = "✓"
		}
	}
	return true, style, light, ascii, icon
}

func (s *supervisor) showToastBubble(msg string, light, ascii bool, icon string) {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return
	}
	_, hudTop, hudLC := s.tracker.HudAnchor()
	if hudTop <= 0 {
		if hm := s.loadHitmap(); hm != nil {
			hudTop = s.tracker.FindPlainLineTopRow(hm.PlainLines)
			hudLC = hm.LineCount
		}
	}
	hold := s.opts.BubbleHoldDuration
	if hold <= 0 {
		hold = defaultBubbleHold
	}
	stepDur := s.opts.BubbleFadeStep
	if stepDur <= 0 {
		stepDur = defaultBubbleStep
	}
	s.outMu.Lock()
	if s.stdoutClosed || s.isModalOrExited() {
		s.outMu.Unlock()
		return
	}
	s.stopBubbleTimerLocked()
	s.bubbleMsg, s.bubbleStep, s.bubbleLight, s.bubbleASCII, s.bubbleIcon = msg, 0, light, ascii, icon
	s.bubbleHudTop, s.bubbleHudLC = hudTop, hudLC
	gen := s.bubbleGen
	s.paintBubbleLocked()
	s.scheduleBubbleTickLocked(gen, hold, stepDur)
	s.outMu.Unlock()
}

func (s *supervisor) scheduleBubbleTickLocked(gen uint64, wait, stepDur time.Duration) {
	s.bubbleTimer = time.AfterFunc(wait, func() {
		s.outMu.Lock()
		defer s.outMu.Unlock()
		if gen != s.bubbleGen || s.stdoutClosed || s.isModalOrExited() || s.bubbleMsg == "" {
			return
		}
		s.bubbleStep++
		if s.bubbleStep > len(bubbleFadeAlphas) {
			s.clearBubbleLocked()
			return
		}
		s.paintBubbleLocked()
		s.scheduleBubbleTickLocked(gen, stepDur, stepDur)
	})
}

func (s *supervisor) stopBubbleTimerLocked() {
	s.bubbleGen++
	if s.bubbleTimer != nil {
		s.bubbleTimer.Stop()
		s.bubbleTimer = nil
	}
}

func (s *supervisor) clearBubbleLocked() {
	s.stopBubbleTimerLocked()
	s.bubbleMsg, s.bubbleStep = "", 0
	if s.bubbleW <= 0 || s.bubbleH <= 0 {
		s.bubbleRow1, s.bubbleCol1, s.bubbleW, s.bubbleH = 0, 0, 0, 0
		return
	}
	r1, c1, w, h := s.bubbleRow1, s.bubbleCol1, s.bubbleW, s.bubbleH
	s.bubbleRow1, s.bubbleCol1, s.bubbleW, s.bubbleH = 0, 0, 0, 0
	if s.stdoutClosed || s.isModalOrExited() {
		return
	}
	var b strings.Builder
	syncOK := syncOutputAllowed()
	if syncOK {
		b.WriteString(SeqSyncBegin)
	}
	b.WriteString("\x1b7")
	s.appendEraseBubbleRect(&b, r1, c1, w, h)
	b.WriteString("\x1b8")
	if syncOK {
		b.WriteString(SeqSyncEnd)
	}
	_, _ = s.realStdout.Write([]byte(b.String()))
}

func (s *supervisor) dismissBubbleOverlay() {
	s.outMu.Lock()
	if s.bubbleMsg != "" || s.bubbleW > 0 {
		s.clearBubbleLocked()
	}
	s.outMu.Unlock()
}

func (s *supervisor) hitBubble(col1, row1 int) bool {
	s.outMu.Lock()
	defer s.outMu.Unlock()
	return s.bubbleMsg != "" && s.bubbleW > 0 && s.bubbleH > 0 &&
		col1 >= s.bubbleCol1 && col1 < s.bubbleCol1+s.bubbleW &&
		row1 >= s.bubbleRow1 && row1 < s.bubbleRow1+s.bubbleH
}

func (s *supervisor) appendEraseBubbleRect(b *strings.Builder, r1, c1, w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	tRows, tCols := s.tracker.TermSize()
	if tRows <= 0 || tCols <= 0 {
		return
	}
	blank := strings.Repeat(" ", w)
	for dy := range h {
		r := r1 + dy
		if r < 1 || r > tRows {
			continue
		}
		fmt.Fprintf(b, "\x1b[%d;%dH\x1b[0m%s", r, c1, blank)
		if sc, txt := s.tracker.RowPlainSpan(r, c1, min(tCols, c1+w-1)); txt != "" {
			fmt.Fprintf(b, "\x1b[%d;%dH\x1b[0m%s", r, sc, txt)
		}
	}
}

func lerpRGBSeq(bg, fg [3]uint8, alpha float64) string {
	lerp := func(a, b uint8) uint8 {
		v := math.Round(float64(a) + alpha*(float64(b)-float64(a)))
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v)
	}
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", lerp(bg[0], fg[0]), lerp(bg[1], fg[1]), lerp(bg[2], fg[2]))
}

func bubbleColors(tier theme.ColorTier, light bool, step int) (borderSeq, checkSeq, textSeq string) {
	if tier == theme.TierNone {
		return "", "", ""
	}
	alpha := 1.0
	if step > 0 {
		idx := min(step-1, len(bubbleFadeAlphas)-1)
		alpha = bubbleFadeAlphas[idx]
	}
	if tier == theme.TierTrueColor {
		if light {
			bg := [3]uint8{245, 247, 250}
			return lerpRGBSeq(bg, [3]uint8{2, 132, 199}, alpha), lerpRGBSeq(bg, [3]uint8{5, 150, 105}, alpha), lerpRGBSeq(bg, [3]uint8{30, 41, 59}, alpha)
		}
		bg := [3]uint8{24, 26, 32}
		return lerpRGBSeq(bg, [3]uint8{56, 189, 248}, alpha), lerpRGBSeq(bg, [3]uint8{52, 211, 153}, alpha), lerpRGBSeq(bg, [3]uint8{226, 232, 240}, alpha)
	}
	if step > 0 {
		return "\x1b[2;36m", "\x1b[2;32m", "\x1b[2m"
	}
	return "\x1b[36m", "\x1b[32m", "\x1b[0m"
}

func (s *supervisor) paintBubbleLocked() {
	if s.bubbleMsg == "" || s.stdoutClosed || s.mouseSuspended || s.isModalOrExited() || s.tracker.AltScreen() || s.tracker.InSyncOutput() || len(s.frameBuf) > 0 {
		return
	}
	tRows, tCols := s.tracker.TermSize()
	if tCols < 20 || tRows < 2 {
		return
	}
	maxMsg := min(34, max(8, tCols-10))
	disp := width.Truncate(s.bubbleMsg, maxMsg, "…")
	dispW := width.VisibleWidth(disp)
	ic := s.bubbleIcon
	icW := width.VisibleWidth(ic)
	innerW := 2 + dispW
	if icW > 0 {
		innerW += icW + 1
	}
	boxW := innerW + 2
	if boxW >= tCols {
		return
	}
	boxH := 3
	if tRows < 6 {
		boxH = 1
	}
	// Strictly leave a 1-column right margin (col1+boxW-1 <= tCols-1 < tCols) so auto-margin soft-wrap never fires.
	col1 := max(1, tCols-boxW-1)
	row1 := 1
	_, hudTop, hudLC := s.tracker.HudAnchor()
	if hudTop <= 0 {
		hudTop, hudLC = s.bubbleHudTop, s.bubbleHudLC
	}
	if hudTop >= 1 && hudTop <= boxH+1 && hudTop+max(1, hudLC)+boxH <= tRows {
		row1 = hudTop + max(1, hudLC) + 1
	}
	tier := theme.DetectColorTier()
	bSeq, cSeq, tSeq := bubbleColors(tier, s.bubbleLight, s.bubbleStep)
	tl, tr, bl, br, hz, vt := "╭", "╮", "╰", "╯", "─", "│"
	if s.bubbleASCII {
		tl, tr, bl, br, hz, vt = "+", "+", "+", "+", "-", "|"
	}
	hBar := strings.Repeat(hz, innerW)
	var b strings.Builder
	syncOK := syncOutputAllowed()
	if syncOK {
		b.WriteString(SeqSyncBegin)
	}
	b.WriteString("\x1b7")
	if s.bubbleW > 0 && (s.bubbleRow1 != row1 || s.bubbleCol1 != col1 || s.bubbleW != boxW || s.bubbleH != boxH) {
		s.appendEraseBubbleRect(&b, s.bubbleRow1, s.bubbleCol1, s.bubbleW, s.bubbleH)
	}
	writeBody := func(r int, leftG, rightG string) {
		fmt.Fprintf(&b, "\x1b[%d;%dH\x1b[0m%s%s\x1b[0m ", r, col1, bSeq, leftG)
		if icW > 0 {
			fmt.Fprintf(&b, "%s%s\x1b[0m ", cSeq, ic)
		}
		fmt.Fprintf(&b, "%s%s\x1b[0m %s%s\x1b[0m", tSeq, disp, bSeq, rightG)
	}
	if boxH == 3 {
		fmt.Fprintf(&b, "\x1b[%d;%dH\x1b[0m%s%s%s%s\x1b[0m", row1, col1, bSeq, tl, hBar, tr)
		writeBody(row1+1, vt, vt)
		fmt.Fprintf(&b, "\x1b[%d;%dH\x1b[0m%s%s%s%s\x1b[0m", row1+2, col1, bSeq, bl, hBar, br)
	} else {
		writeBody(row1, tl, tr)
	}
	b.WriteString("\x1b8")
	if syncOK {
		b.WriteString(SeqSyncEnd)
	}
	_, _ = s.realStdout.Write([]byte(b.String()))
	s.bubbleRow1, s.bubbleCol1, s.bubbleW, s.bubbleH = row1, col1, boxW, boxH
}
