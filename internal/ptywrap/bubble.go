package ptywrap

import (
	"math"; "os"; "strconv"; "strings"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/config"; "github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/theme"; "github.com/redpeak5421/antigravity-hud/internal/width"
)

const ( defaultBubbleHold, defaultBubbleStep = 1350 * time.Millisecond, 75 * time.Millisecond )

var (
	bubbleFadeAlphas   = [5]float64{0.82, 0.64, 0.46, 0.28, 0.14}
	bubblePalettes     = [2][4][3]uint8{{{24, 26, 32}, {56, 189, 248}, {52, 211, 153}, {226, 232, 240}}, {{245, 247, 250}, {2, 132, 199}, {5, 150, 105}, {30, 41, 59}}}
	bubbleFallbackSeqs = [2][3]string{{"\x1b[36m", "\x1b[32m", "\x1b[0m"}, {"\x1b[2;36m", "\x1b[2;32m", "\x1b[2m"}}
)

func (s *supervisor) effectiveToastMode() (show bool, style string, light, ascii bool, icon string) {
	cfg := config.Load(s.resolveCurrentProjectDir())
	if !cfg.Display.ShowToast { return false, "off", false, false, "" }
	if style = strings.ToLower(strings.TrimSpace(cfg.Display.ToastStyle)); style == "" { style = "bubble" }
	if style == "off" { return false, "off", false, false, "" }
	if style == "bubble" && (os.Getenv("NO_COLOR") != "" || strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb")) { return true, "line", false, true, "ok" }
	light, ascii, icon = strings.EqualFold(cfg.Theme, "light"), cfg.IconMode == core.IconModeASCII, strings.TrimSpace(cfg.Icons.ToolDone)
	if strings.EqualFold(icon, "none") { icon = "" } else if icon == "" { if ascii { icon = "ok" } else { icon = "✓" } }
	return true, style, light, ascii, icon
}

func (s *supervisor) showToastBubble(msg string, light, ascii bool, icon string) {
	if msg = strings.TrimSpace(msg); msg == "" { return }
	_, hudTop, hudLC := s.tracker.HudAnchor()
	if hudTop <= 0 { if hm := s.loadHitmap(); hm != nil { hudTop, hudLC = s.tracker.FindPlainLineTopRow(hm.PlainLines), hm.LineCount } }
	hold, stepDur := s.opts.BubbleHoldDuration, s.opts.BubbleFadeStep; if hold <= 0 { hold = defaultBubbleHold }; if stepDur <= 0 { stepDur = defaultBubbleStep }
	s.outMu.Lock(); if s.stdoutClosed || s.isModalOrExited() { s.outMu.Unlock(); return }
	s.stopBubbleTimerLocked()
	s.bubbleMsg, s.bubbleStep, s.bubbleLight, s.bubbleASCII, s.bubbleIcon, s.bubbleHudTop, s.bubbleHudLC = msg, 0, light, ascii, icon, hudTop, hudLC
	gen := s.bubbleGen; s.paintBubbleLocked(); s.scheduleBubbleTickLocked(gen, hold, stepDur); s.outMu.Unlock()
}

func (s *supervisor) scheduleBubbleTickLocked(gen uint64, wait, stepDur time.Duration) {
	s.bubbleTimer = time.AfterFunc(wait, func() {
		s.outMu.Lock(); defer s.outMu.Unlock()
		if gen != s.bubbleGen || s.stdoutClosed || s.isModalOrExited() || s.bubbleMsg == "" { return }
		if s.bubbleStep++; s.bubbleStep > len(bubbleFadeAlphas) { s.clearBubbleLocked(); return }
		s.paintBubbleLocked(); s.scheduleBubbleTickLocked(gen, stepDur, stepDur)
	})
}
func (s *supervisor) stopBubbleTimerLocked() { s.bubbleGen++; if s.bubbleTimer != nil { s.bubbleTimer.Stop(); s.bubbleTimer = nil } }
func (s *supervisor) dismissBubbleOverlay()  { s.outMu.Lock(); if s.bubbleMsg != "" || s.bubbleW > 0 { s.clearBubbleLocked() }; s.outMu.Unlock() }
func (s *supervisor) hitBubble(col1, row1 int) bool {
	s.outMu.Lock(); defer s.outMu.Unlock()
	return s.bubbleMsg != "" && s.bubbleW > 0 && s.bubbleH > 0 && col1 >= s.bubbleCol1 && col1 < s.bubbleCol1+s.bubbleW && row1 >= s.bubbleRow1 && row1 < s.bubbleRow1+s.bubbleH
}

func (s *supervisor) clearBubbleLocked() {
	s.stopBubbleTimerLocked(); s.bubbleMsg, s.bubbleStep = "", 0
	if s.bubbleW <= 0 || s.bubbleH <= 0 { s.bubbleRow1, s.bubbleCol1, s.bubbleW, s.bubbleH = 0, 0, 0, 0; return }
	r1, c1, w, h := s.bubbleRow1, s.bubbleCol1, s.bubbleW, s.bubbleH; s.bubbleRow1, s.bubbleCol1, s.bubbleW, s.bubbleH = 0, 0, 0, 0
	if s.stdoutClosed || s.isModalOrExited() { return }
	buf, syncOK := s.beginOverlayLocked(); buf = s.appendEraseBubbleRect(buf, r1, c1, w, h); s.flushOverlayLocked(buf, syncOK)
}

func (s *supervisor) appendEraseBubbleRect(buf []byte, r1, c1, w, h int) []byte {
	if w <= 0 || h <= 0 { return buf }; tRows, tCols := s.tracker.TermSize(); if tRows <= 0 || tCols <= 0 { return buf }
	for dy := range h {
		r := r1 + dy; if r < 1 || r > tRows { continue }
		buf = appendRepeat(append(appendCUP(buf, r, c1), "\x1b[0m"...), " ", w)
		buf = s.tracker.appendRowPlainSpanCSI(buf, r, c1, min(tCols, c1+w-1), "\x1b[0m", "")
	}
	return buf
}

func appendBubbleColor(dst []byte, tier theme.ColorTier, light bool, step, role int) []byte {
	if tier == theme.TierNone { return dst }
	if tier != theme.TierTrueColor { fade := 0; if step > 0 { fade = 1 }; return append(dst, bubbleFallbackSeqs[fade][role]...) }
	alpha, pal := 1.0, 0; if step > 0 { alpha = bubbleFadeAlphas[min(step-1, len(bubbleFadeAlphas)-1)] }; if light { pal = 1 }
	bg, fg := bubblePalettes[pal][0], bubblePalettes[pal][role+1]; dst = append(dst, "\x1b[38;2;"...)
	for i := range 3 { if i > 0 { dst = append(dst, ';') }; v := math.Round(float64(bg[i]) + alpha*(float64(fg[i])-float64(bg[i]))); dst = strconv.AppendInt(dst, int64(min(255, max(0, v))), 10) }
	return append(dst, 'm')
}

func (s *supervisor) paintBubbleLocked() {
	if s.bubbleMsg == "" || s.stdoutClosed || s.mouseSuspended || s.isModalOrExited() || s.tracker.AltScreen() || s.tracker.InSyncOutput() || len(s.frameBuf) > 0 { return }
	tRows, tCols := s.tracker.TermSize(); if tCols < 20 || tRows < 2 { return }
	disp := width.Truncate(s.bubbleMsg, min(34, max(8, tCols-10)), "…"); dispW, ic, icW := width.VisibleWidth(disp), s.bubbleIcon, width.VisibleWidth(s.bubbleIcon)
	innerW := 2 + dispW; if icW > 0 { innerW += icW + 1 }; boxW := innerW + 2; if boxW >= tCols { return }; boxH := 3; if tRows < 6 { boxH = 1 }
	// Leave a 1-column right margin (col1+boxW-1 <= tCols-1 < tCols) so auto-margin soft-wrap never fires.
	col1, row1 := max(1, tCols-boxW-1), 1; _, hudTop, hudLC := s.tracker.HudAnchor(); if hudTop <= 0 { hudTop, hudLC = s.bubbleHudTop, s.bubbleHudLC }
	if hudTop >= 1 && hudTop <= boxH+1 && hudTop+max(1, hudLC)+boxH <= tRows { row1 = hudTop + max(1, hudLC) + 1 }
	tier := theme.DetectColorTier(); var bArr, cArr, tArr [24]byte
	bSeq, cSeq, tSeq := appendBubbleColor(bArr[:0], tier, s.bubbleLight, s.bubbleStep, 0), appendBubbleColor(cArr[:0], tier, s.bubbleLight, s.bubbleStep, 1), appendBubbleColor(tArr[:0], tier, s.bubbleLight, s.bubbleStep, 2)
	tl, tr, bl, br, hz, vt := "╭", "╮", "╰", "╯", "─", "│"; if s.bubbleASCII { tl, tr, bl, br, hz, vt = "+", "+", "+", "+", "-", "|" }
	buf, syncOK := s.beginOverlayLocked()
	if s.bubbleW > 0 && (s.bubbleRow1 != row1 || s.bubbleCol1 != col1 || s.bubbleW != boxW || s.bubbleH != boxH) { buf = s.appendEraseBubbleRect(buf, s.bubbleRow1, s.bubbleCol1, s.bubbleW, s.bubbleH) }
	appendBorder := func(r int, lG, rG string) { buf = append(append(appendRepeat(append(append(append(appendCUP(buf, r, col1), "\x1b[0m"...), bSeq...), lG...), hz, innerW), rG...), "\x1b[0m"...) }
	appendBody := func(r int, lG, rG string) {
		buf = append(append(append(append(appendCUP(buf, r, col1), "\x1b[0m"...), bSeq...), lG...), "\x1b[0m "...)
		if icW > 0 { buf = append(append(append(buf, cSeq...), ic...), "\x1b[0m "...) }
		buf = append(append(append(append(append(append(buf, tSeq...), disp...), "\x1b[0m "...), bSeq...), rG...), "\x1b[0m"...)
	}
	if boxH == 3 { appendBorder(row1, tl, tr); appendBody(row1+1, vt, vt); appendBorder(row1+2, bl, br) } else { appendBody(row1, tl, tr) }
	s.flushOverlayLocked(buf, syncOK); s.bubbleRow1, s.bubbleCol1, s.bubbleW, s.bubbleH = row1, col1, boxW, boxH
}
