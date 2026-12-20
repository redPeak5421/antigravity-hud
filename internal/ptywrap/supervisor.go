package ptywrap

import (
	"bytes"; "context"; "encoding/json"; "errors"; "fmt"; "io"; "net/url"; "os"; "os/exec"; "path/filepath"; "runtime"; "strconv"; "strings"; "sync"; "sync/atomic"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/actions"; "github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/term"
)

var (
	ErrUnsupported                             = errors.New("ptywrap: PTY supervisor is not supported on this platform")
	seqSyncBeginB, seqSyncEndB                 = []byte(SeqSyncBegin), []byte(SeqSyncEnd)
	seqEnableClickMouseB, seqDisableClickMouseB, seqDisableWin32InputB, seqAltScreenEnterB = []byte(SeqEnableClickMouse), []byte(SeqDisableClickMouse), []byte(SeqDisableWin32Input), []byte(term.SeqAltScreenEnter)
)

type (
	ptySession interface { Start(ctx context.Context, bin string, args, env []string) error; Read([]byte) (int, error); Write([]byte) (int, error); Close() error; Resize(rows, cols, xpixel, ypixel uint16) error; Wait() error; PID() int; SignalRefresh() }
	exitCoder  interface{ ExitCode() int }
	OpenError  struct{ Err error }
	Options   struct {
		AgyBin string; Args []string; WrapID string; Stdin io.Reader; Stdout, Stderr io.Writer; ActionDeps actions.ActionDeps
		RunDashboardModal        func(ctx context.Context, sessionID string, in io.Reader, out io.Writer) error
		RunDashboardModalWithTab func(ctx context.Context, sessionID string, initialTab int, in io.Reader, out io.Writer) error
		RunMediaViewerModal      func(ctx context.Context, sessionID string, targetID string, in io.Reader, out io.Writer) error
		StageClipboardPaste      func(convID string) (*core.StagedMediaItem, error)
		StageClipboardFilePaste  func(sessionID string, pastedText string) (*core.StagedMediaItem, error)
		StageFilePaste           func(convID, path string) (*core.StagedMediaItem, error)
		ConsumeStagedForSubmit   func(convID string) ([]string, error)
		CopySelection            func(text string) error
		SubmitPasteSettle, SubmitPasteTimeout, ScrollSuspendTTL, HoverQuietGuard, BinaryWatchInterval, ToastExpireDelay, BubbleHoldDuration, BubbleFadeStep time.Duration; SkipRawMode, SkipDSR bool; Rows, Cols uint16; LiveBinaryPath string
	}
	binFingerprint struct { path string; size, modNano int64; valid bool }
	hoverRowPaint  struct { row, col int; line string }
	supervisor     struct {
		opts Options; wrapID string; realStdin io.Reader; realStdout io.Writer; pty ptySession; tracker *OutputTracker; actionDeps actions.ActionDeps; loopCtx context.Context; startBin binFingerprint
		outMu, mu, nudgeMu sync.Mutex; stdoutClosed, frameSawErase, frameInSync, mouseSuspended, childExited, modalActive, nudgePending, nudgeDirty, swallowPasteRelease, hasHoverPos bool
		frameBuf, writeBuf, overlayBuf, modalBuf []byte; frameStartedAt, lastChildOutputAt time.Time; frameTimer, scrollResumeTimer, toastTimer, bubbleTimer, hoverTimer *time.Timer
		frameTimerGen, scrollResumeGen, toastTimerGen, bubbleGen, hoverTimerGen uint64; hoveredID string; hoveredRelY, hoveredTopRow, hoveredH, lastHoverCol, lastHoverRow, hoverRetry int; rows, cols, xpixel, ypixel uint16
		bubbleMsg, bubbleIcon string; bubbleStep, bubbleRow1, bubbleCol1, bubbleW, bubbleH, bubbleHudTop, bubbleHudLC int; bubbleLight, bubbleASCII bool
		selActive, selMoved bool; selR1, selC1, selR2, selC2, paintedMinR, paintedMaxR, lastClickRow, lastClickCol int; lastClickAt time.Time; selPressRaw []byte
		modalInCh, reinjectCh chan []byte; ptyOutSeq atomic.Uint64; ptyOutNotify chan struct{}; modalWG, nudgeWG sync.WaitGroup
		hitmapMu sync.Mutex; cachedHitmap *core.PtyHitmap; hitmapMtime, hitmapSize int64
	}
)

func (e *OpenError) Error() string { if e == nil || e.Err == nil { return "ptywrap: open error" }; return e.Err.Error() }
func (e *OpenError) Unwrap() error { if e == nil { return nil }; return e.Err }

const (
	SeqSyncBegin, SeqSyncEnd, maxModalBufBytes, ptyReadBufSize, frameMaxBytes, maxPastedImagePaths = "\x1b[?2026h", "\x1b[?2026l", 4 << 20, 65536, 256 * 1024, 8
	escFlushTimeout, dsrQueryTimeout, nudgeCoalesceDelay, ptyDrainTimeout                          = 8 * time.Millisecond, 25 * time.Millisecond, 20 * time.Millisecond, 250 * time.Millisecond
	frameCoalesceWindow, frameMaxAge, frameSyncSafetyCap, defaultScrollSuspendTTL                  = 1200 * time.Microsecond, 6 * time.Millisecond, 12 * time.Millisecond, 750 * time.Millisecond
	defaultHoverQuietGuard, defaultSubmitPasteSettle, defaultSubmitPasteTimeout                    = 12 * time.Millisecond, 18 * time.Millisecond, 180 * time.Millisecond
)

func Run(ctx context.Context, opts Options) (int, error) {
	if ctx == nil { ctx = context.Background() }; if strings.TrimSpace(opts.AgyBin) == "" { return 1, &OpenError{Err: errors.New("ptywrap: empty agy binary path")} }
	in, out, wid := opts.Stdin, opts.Stdout, strings.TrimSpace(opts.WrapID); if in == nil { in = os.Stdin }; if out == nil { out = os.Stdout }; if wid == "" { wid = fmt.Sprintf("agy-pty-%d", os.Getpid()) }
	rows, cols, xp, yp := detectInitialTTYSize(out, in); if opts.Rows > 0 { rows = opts.Rows }; if opts.Cols > 0 { cols = opts.Cols }
	if f, ok := in.(*os.File); ok && !opts.SkipRawMode && term.IsTerminal(int(f.Fd())) {
		rs, err := term.EnableRawMode(int(f.Fd()))
		if err == nil {
			defer func() { _ = rs.Restore() }()
		} else if runtime.GOOS == "windows" {
			return 0, &OpenError{Err: err}
		}
	}
	sess, err := openPTYSession(rows, cols, xp, yp); if err != nil { return 0, &OpenError{Err: err} }; defer func() { _ = sess.Close() }()
	loopCtx, cancelLoop := context.WithCancel(ctx); defer cancelLoop(); stdinCh := make(chan []byte, 32)
	go func() { defer close(stdinCh); var buf [4096]byte; for { n, rerr := in.Read(buf[:]); if n > 0 { select { case stdinCh <- cloneBytes(buf[:n]): case <-loopCtx.Done(): return } }; if rerr != nil { return } } }()
	initRow, preBytes := 1, []byte(nil); if !opts.SkipDSR { initRow, preBytes = queryInitialCursorRow(out, stdinCh, dsrQueryTimeout) }
	env := append(cleanEnv(os.Environ()), "AGY_HUD_PTY_ACTIVE=1", "AGY_HUD_WRAP_ID="+wid)
	if strings.TrimSpace(os.Getenv("AGY_HUD_DATA_DIR")) == "" { if dd := strings.TrimSpace(core.DataDir()); dd != "" { env = append(env, "AGY_HUD_DATA_DIR="+dd) } }
	if err := sess.Start(ctx, opts.AgyBin, opts.Args, env); err != nil { return 1, fmt.Errorf("ptywrap: start %s: %w", opts.AgyBin, err) }; defer func() { _ = os.Remove(core.PtyHitmapPath(wid)) }()
	tr, deps := NewOutputTracker(int(rows)), opts.ActionDeps; tr.SetTermSize(int(rows), int(cols)); tr.SetCursorRow(initRow); deps.DisableSIGWINCH = true; if deps.TTYOut == nil { deps.TTYOut = out }
	s := &supervisor{opts: opts, wrapID: wid, realStdin: in, realStdout: out, pty: sess, tracker: tr, actionDeps: deps, loopCtx: loopCtx, startBin: resolveLiveBin(opts.LiveBinaryPath, deps.BinPath, ""), rows: rows, cols: cols, xpixel: xp, ypixel: yp, overlayBuf: make([]byte, 0, 512), ptyOutNotify: make(chan struct{}, 1), reinjectCh: make(chan []byte, 32)}; defer s.collapseDrawersOnExit()
	watchDone, watchInt := make(chan struct{}), opts.BinaryWatchInterval; if watchInt <= 0 { watchInt = time.Second }
	go func() { defer close(watchDone); tk := time.NewTicker(watchInt); defer tk.Stop(); last := s.startBin; for { select { case <-loopCtx.Done(): return; case <-tk.C: if cur := s.liveBin(); cur.valid && cur != last { last = cur; if !s.isModalOrExited() { s.nudgePTYRefresh() } } } } }()
	if runtime.GOOS == "windows" { s.writeRealStdout(append(append([]byte(nil), seqDisableWin32InputB...), seqEnableClickMouseB...)) } else { s.writeRealStdout(seqEnableClickMouseB) }
	defer func() { s.modalWG.Wait(); s.outMu.Lock(); s.stopScrollTimerLocked(); s.stopToastTimerLocked(); s.stopBubbleTimerLocked(); s.stopHoverTimerLocked(); s.mouseSuspended = false; s.tracker.SetMouseSuspended(false); s.hoveredID, s.hoveredH, s.hasHoverPos = "", 0, false; if !s.stdoutClosed { s.flushFrameLocked(true); if s.tracker.InSyncOutput() { _, _ = s.realStdout.Write(seqSyncEndB) }; _, _ = s.realStdout.Write(seqDisableClickMouseB); s.stdoutClosed = true } else { s.stopFrameTimerLocked() }; s.outMu.Unlock() }()
	if len(preBytes) > 0 { _, _ = sess.Write(preBytes) }
	ptyDone, waitCh := make(chan struct{}), make(chan error, 1)
	go func() { defer close(ptyDone); defer s.flushPendingFrame(); var buf [ptyReadBufSize]byte; for { n, rerr := sess.Read(buf[:]); if n > 0 { s.handlePTYOutput(buf[:n]) }; if rerr != nil { return } } }()
	go func() { waitCh <- sess.Wait() }(); resCh, router := term.WatchResize(loopCtx), NewInputRouter(); var escTm *time.Timer; var escCh <-chan time.Time
	stopEsc := func() { if escTm != nil { if !escTm.Stop() { select { case <-escTm.C: default: } }; escCh = nil } }; defer stopEsc()
	feed := func(ch []byte) { if s.forwardToModalIfActive(ch) { return }; stopEsc(); s.handleActions(router.Feed(ch), router, stopEsc); if router.HasPending() && !s.isModalActive() { if escTm == nil { escTm = time.NewTimer(escFlushTimeout) } else { escTm.Reset(escFlushTimeout) }; escCh = escTm.C } }
	var waitErr error
loop:
	for { select { case waitErr = <-waitCh: break loop; case _, ok := <-resCh: if !ok { resCh = nil } else { s.handleResize() }; case ch := <-s.reinjectCh: feed(ch); case ch, ok := <-stdinCh: if !ok { stdinCh = nil; stopEsc(); if router.HasPending() { s.handleActions(router.FlushPending(), router, stopEsc) }; continue }; feed(ch); case <-escCh: escCh = nil; if !s.isModalActive() && router.HasPending() { s.handleActions(router.FlushPending(), router, stopEsc) } } }
	s.mu.Lock(); s.childExited = true; s.mu.Unlock(); cancelLoop(); <-watchDone; select { case <-ptyDone: case <-time.After(ptyDrainTimeout): }; s.modalWG.Wait(); s.nudgeWG.Wait()
	if waitErr == nil { return 0, nil }; var ec exitCoder; if errors.As(waitErr, &ec) { return ec.ExitCode(), nil }; return 1, waitErr
}

func (s *supervisor) writeRealStdout(b []byte) { if len(b) > 0 { s.outMu.Lock(); if !s.stdoutClosed { _, _ = s.realStdout.Write(b) }; s.outMu.Unlock() } }
func (s *supervisor) writeSyncWrappedLocked(data []byte, wrap bool) {
	if wrap && !bytes.Contains(data, seqSyncBeginB) && !bytes.Contains(data, seqSyncEndB) && syncOutputAllowed() {
		s.writeBuf = append(append(append(s.writeBuf[:0], SeqSyncBegin...), data...), SeqSyncEnd...); _, _ = s.realStdout.Write(s.writeBuf); if cap(s.writeBuf) > frameMaxBytes*2 { s.writeBuf = nil }; return
	}
	_, _ = s.realStdout.Write(data)
}
func (s *supervisor) beginOverlayLocked() ([]byte, bool)      { buf, syncOK := s.overlayBuf[:0], syncOutputAllowed(); if syncOK { buf = append(buf, SeqSyncBegin...) }; return append(buf, "\x1b7"...), syncOK }
func (s *supervisor) flushOverlayLocked(buf []byte, syncOK bool) { buf = append(buf, "\x1b8"...); if syncOK { buf = append(buf, SeqSyncEnd...) }; _, _ = s.realStdout.Write(buf); if cap(buf) > 64*1024 { s.overlayBuf = nil } else { s.overlayBuf = buf[:0] } }
func appendCUP(dst []byte, row, col int) []byte { dst = append(dst, "\x1b["...); dst = strconv.AppendInt(dst, int64(row), 10); dst = append(dst, ';'); dst = strconv.AppendInt(dst, int64(col), 10); return append(dst, 'H') }
func appendRepeat(dst []byte, s string, count int) []byte { for range count { dst = append(dst, s...) }; return dst }

func (s *supervisor) handlePTYOutput(chunk []byte) {
	if len(chunk) == 0 { return }; s.ptyOutSeq.Add(1); select { case s.ptyOutNotify <- struct{}{}: default: }
	s.outMu.Lock(); defer s.outMu.Unlock(); if s.stdoutClosed { s.stopFrameTimerLocked(); s.frameBuf, s.frameSawErase, s.frameInSync, s.frameStartedAt = s.frameBuf[:0], false, false, time.Time{}; return }
	s.mu.Lock(); if s.modalActive { if len(chunk) >= maxModalBufBytes { s.modalBuf = append(s.modalBuf[:0], chunk[len(chunk)-maxModalBufBytes:]...) } else { s.modalBuf = append(s.modalBuf, chunk...); if ex := len(s.modalBuf) - maxModalBufBytes; ex > 0 { copy(s.modalBuf, s.modalBuf[ex:]); s.modalBuf = s.modalBuf[:maxModalBufBytes] } }; s.mu.Unlock(); return }; s.mu.Unlock()
	prevSync := s.tracker.InSyncOutput(); cleaned, sawErase, inSync := s.tracker.ProcessWithMeta(chunk)
	wasPaintedHover := s.hoveredID != ""
	hadHover := wasPaintedHover || s.hoverTimer != nil
	s.lastChildOutputAt, s.hoveredID, s.hoveredH, s.paintedMinR, s.paintedMaxR = time.Now(), "", 0, 0, 0
	if s.mouseSuspended && !s.tracker.MouseSuspended() { s.mouseSuspended = false; s.stopScrollTimerLocked() }
	if hadHover && s.hasHoverPos && !s.mouseSuspended && !s.stdoutClosed {
		if wasPaintedHover || s.hoverTimer == nil { s.hoverRetry = 0; s.scheduleHoverRepaintLocked(0) }
	}
	if len(cleaned) == 0 { return }; now, wasSync := time.Now(), s.frameInSync || prevSync
	if inSync { if !wasSync && len(s.frameBuf) > 0 { s.flushFrameLocked(true) }; if len(s.frameBuf) == 0 { s.frameStartedAt = now }; s.frameBuf = append(s.frameBuf, cleaned...); if sawErase { s.frameSawErase = true }; s.frameInSync = true; if el := now.Sub(s.frameStartedAt); len(s.frameBuf) >= frameMaxBytes || el >= frameSyncSafetyCap { s.flushFrameLocked(false) } else if !wasSync || s.frameTimer == nil { s.schedFrameLocked(frameSyncSafetyCap - el) }; return }
	if wasSync { s.frameBuf = append(s.frameBuf, cleaned...); if sawErase { s.frameSawErase = true }; s.frameInSync = false; s.flushFrameLocked(false); return }
	if !sawErase && len(chunk) < 1024 && len(s.frameBuf) == 0 { _, _ = s.realStdout.Write(cleaned); if s.bubbleMsg != "" { s.paintBubbleLocked() }; return }
	if len(s.frameBuf) == 0 { s.frameStartedAt = now }; s.frameBuf = append(s.frameBuf, cleaned...); if sawErase { s.frameSawErase = true }
	if age := now.Sub(s.frameStartedAt); len(s.frameBuf) >= frameMaxBytes || age >= frameMaxAge { s.flushFrameLocked(true) } else { s.schedFrameLocked(min(frameCoalesceWindow, frameMaxAge-age)) }
}
func (s *supervisor) schedFrameLocked(d time.Duration) { if s.frameTimer != nil { s.frameTimer.Stop(); s.frameTimer = nil }; s.frameTimerGen++; gen := s.frameTimerGen; s.frameTimer = time.AfterFunc(max(0, d), func() { s.outMu.Lock(); defer s.outMu.Unlock(); if gen != s.frameTimerGen || s.stdoutClosed { return }; if s.isModalActive() { s.stopFrameTimerLocked(); return }; s.flushFrameLocked(true) }) }
func (s *supervisor) stopFrameTimerLocked()            { s.frameTimerGen++; if s.frameTimer != nil { s.frameTimer.Stop(); s.frameTimer = nil } }
func (s *supervisor) flushPendingFrame()               { s.outMu.Lock(); defer s.outMu.Unlock(); if s.isModalActive() || s.stdoutClosed { s.stopFrameTimerLocked(); return }; s.flushFrameLocked(true) }
func (s *supervisor) flushFrameLocked(allowWrap bool) {
	s.stopFrameTimerLocked(); if len(s.frameBuf) == 0 { s.frameSawErase, s.frameInSync, s.frameStartedAt = false, false, time.Time{}; return }
	if !s.stdoutClosed { s.writeSyncWrappedLocked(s.frameBuf, allowWrap && s.frameSawErase && !s.frameInSync) }
	s.frameBuf = s.frameBuf[:0]; if cap(s.frameBuf) > frameMaxBytes*2 { s.frameBuf = nil }; s.frameSawErase, s.frameInSync, s.frameStartedAt = false, false, time.Time{}
	if s.bubbleMsg != "" { s.paintBubbleLocked() }
}
func syncOutputAllowed() bool                { return !strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") && os.Getenv("NO_COLOR") == "" }
func (s *supervisor) handleResize()          { rows, cols, xp, yp, ok := queryCurrentTTYSize(s.realStdout, s.realStdin); if !ok { return }; s.mu.Lock(); s.rows, s.cols, s.xpixel, s.ypixel = rows, cols, xp, yp; exited := s.childExited; s.mu.Unlock(); s.outMu.Lock(); s.stopHoverTimerLocked(); s.hoveredID, s.hoveredH, s.hasHoverPos, s.paintedMinR, s.paintedMaxR = "", 0, false, 0, 0; if s.bubbleMsg != "" || s.bubbleW > 0 { s.clearBubbleLocked() }; if runtime.GOOS == "windows" && !s.stdoutClosed && !s.mouseSuspended && !exited && !s.isModalActive() { _, _ = s.realStdout.Write(seqDisableWin32InputB); _, _ = s.realStdout.Write(seqEnableClickMouseB) }; s.outMu.Unlock(); s.tracker.SetTermSize(int(rows), int(cols)); if !exited { _ = s.pty.Resize(rows, cols, xp, yp) } }
func (s *supervisor) isModalActive() bool    { s.mu.Lock(); defer s.mu.Unlock(); return s.modalActive }
func (s *supervisor) isModalOrExited() bool  { s.mu.Lock(); defer s.mu.Unlock(); return s.modalActive || s.childExited }
func (s *supervisor) forwardToModalIfActive(ch []byte) bool { s.mu.Lock(); if !s.modalActive || s.modalInCh == nil { s.mu.Unlock(); return false }; dst := s.modalInCh; s.mu.Unlock(); select { case dst <- cloneBytes(ch): default: }; return true }
func (s *supervisor) stopScrollTimerLocked() { s.scrollResumeGen++; if s.scrollResumeTimer != nil { s.scrollResumeTimer.Stop(); s.scrollResumeTimer = nil } }
func (s *supervisor) stopToastTimerLocked()  { s.toastTimerGen++; if s.toastTimer != nil { s.toastTimer.Stop(); s.toastTimer = nil } }
func (s *supervisor) stopHoverTimerLocked()  { s.hoverTimerGen++; if s.hoverTimer != nil { s.hoverTimer.Stop(); s.hoverTimer = nil } }
func (s *supervisor) hoverQuietGuard() time.Duration {
	if s.opts.HoverQuietGuard < 0 { return 0 }
	if s.opts.HoverQuietGuard > 0 { return s.opts.HoverQuietGuard }
	return defaultHoverQuietGuard
}
func (s *supervisor) scheduleHoverRepaintLocked(d time.Duration) {
	if !s.hasHoverPos || s.stdoutClosed || s.mouseSuspended || s.isModalOrExited() { return }
	if d <= 0 { d = max(s.hoverQuietGuard()+4*time.Millisecond, 16*time.Millisecond) }
	s.stopHoverTimerLocked(); gen := s.hoverTimerGen
	s.hoverTimer = time.AfterFunc(d, func() { s.onHoverTimer(gen) })
}
func (s *supervisor) onHoverTimer(gen uint64) {
	s.outMu.Lock()
	if gen != s.hoverTimerGen || s.stdoutClosed || s.mouseSuspended || !s.hasHoverPos || s.isModalOrExited() { s.outMu.Unlock(); return }
	col, row := s.lastHoverCol, s.lastHoverRow; s.hoverTimer = nil
	s.outMu.Unlock()
	hm := s.loadHitmap(); _, topRow, _ := s.tracker.HudAnchor(); s.mu.Lock(); tRows := int(s.rows); s.mu.Unlock()
	inHud, hit, resTop := hitTestWithScreenRow(hm, topRow, tRows, s.tracker, col, row)
	s.applyHover(hm, inHud, hit, resTop, col, row, false, true, gen)
}
func (s *supervisor) scheduleToastExpiryRefresh() {
	cid, delay, forceExp := s.resolveCurrentSessionID(""), s.opts.ToastExpireDelay, s.opts.ToastExpireDelay > 0
	if delay <= 0 {
		var ui core.SessionUIState; if core.ReadJSONSafe(core.SessionStatePath(cid), &ui) != nil || strings.TrimSpace(ui.ToastMessage) == "" { return }
		if ui.ToastExpiresAt != nil { delay = max(60*time.Millisecond, time.Until(*ui.ToastExpiresAt)+120*time.Millisecond) } else { delay = actions.DefaultToastTTL + 120*time.Millisecond }
	}
	s.outMu.Lock(); defer s.outMu.Unlock(); if s.stdoutClosed || s.isModalOrExited() { return }
	s.stopToastTimerLocked(); gen := s.toastTimerGen
	s.toastTimer = time.AfterFunc(delay, func() {
		s.outMu.Lock(); if gen != s.toastTimerGen || s.stdoutClosed || s.isModalOrExited() { s.outMu.Unlock(); return }; s.toastTimer = nil; s.outMu.Unlock()
		now := time.Now().UTC(); if forceExp { now = now.Add(actions.DefaultToastTTL + time.Second) }
		_ = actions.ExpireToastIfDue(s.resolveCurrentSessionID(cid), now); s.nudgePTYRefresh()
	})
}

func (s *supervisor) handleActions(acts []InputAction, router *InputRouter, stopEsc func()) {
	for i, a := range acts {
		if s.isModalActive() { var rem []byte; for _, na := range acts[i:] { switch na.Kind { case ActionPassThrough, ActionBracketedPaste: rem = append(rem, na.Data...); case ActionMouse: rem = append(rem, na.Mouse.Raw...); case ActionOpenModal: rem = append(rem, 0x1b, 'h'); case ActionOpenMediaModal: rem = append(rem, 0x1b, 'i') } }; if len(rem) > 0 { s.forwardToModalIfActive(rem) }; return }
		switch a.Kind {
		case ActionPassThrough: s.cancelSelection(); s.resumeMouseImmediate(); if bytes.Contains(a.Data, []byte("\x1b[I")) { s.reassertMouseOnFocus() }; if len(a.Data) > 0 && !s.handlePassThroughIntercept(a.Data) { _, _ = s.pty.Write(a.Data) }
		case ActionBracketedPaste: s.cancelSelection(); s.resumeMouseImmediate(); if !s.handleBracketedPaste(a) && len(a.Data) > 0 { _, _ = s.pty.Write(a.Data) }
		case ActionOpenModal: s.cancelSelection(); s.resumeMouseImmediate(); router.ResetPending(); stopEsc(); s.openModal(s.resolveCurrentSessionID(""), 0)
		case ActionOpenMediaModal: s.cancelSelection(); s.resumeMouseImmediate(); router.ResetPending(); stopEsc(); sid := s.resolveCurrentSessionID(""); if s.opts.RunMediaViewerModal != nil || s.isBinaryUpgraded() { s.openMediaViewerModal(sid, "") } else { s.openModal(sid, 3) }
		case ActionMouse: s.handleMouseEvent(a.Mouse, router, stopEsc)
		}
	}
}
func (s *supervisor) handleMouseEvent(ev MouseEvent, router *InputRouter, stopEsc func()) {
	hm := s.loadHitmap(); _, topRow, _ := s.tracker.HudAnchor(); s.mu.Lock(); tRows := int(s.rows); s.mu.Unlock()
	inHud, hit, resTop := hitTestWithScreenRow(hm, topRow, tRows, s.tracker, ev.Col, ev.Row)
	if ev.Button&64 != 0 { s.cancelSelection(); s.dismissBubbleOverlay(); if s.tracker.AltScreen() || s.tracker.AgyMouseActive() { if len(ev.Raw) > 0 { _, _ = s.pty.Write(ev.Raw) } } else { s.suspendMouseForNativeScroll(hm) }; return }
	if ev.Button&32 != 0 {
		if s.selActive && ev.Button&3 == 0 {
			if ev.Row != s.selR1 || ev.Col != s.selC1 { s.selMoved = true }
			s.selR2, s.selC2 = ev.Row, ev.Col; if s.selMoved { s.paintSelectionOverlay(s.selR1, s.selC1, s.selR2, s.selC2) }; return
		}
		s.handleHoverMotion(hm, inHud, hit, resTop, ev.Col, ev.Row, ev.Button&3 == 3); if !inHud && (s.tracker.Mouse1003Active() || (s.tracker.Mouse1002Active() && ev.Button&3 != 3)) && len(ev.Raw) > 0 { _, _ = s.pty.Write(ev.Raw) }; return
	}
	if !ev.Press {
		if s.selActive {
			moved, r1, c1, r2, c2, pressRaw := s.selMoved, s.selR1, s.selC1, s.selR2, s.selC2, s.selPressRaw
			s.selActive, s.selMoved, s.selPressRaw = false, false, nil
			if moved {
				s.clearSelectionOverlay()
				if txt := s.tracker.ExtractRangeText(r1, c1, r2, c2); strings.TrimSpace(txt) != "" { s.copySelection(txt) }
				s.nudgePTYRefresh()
				s.lastClickAt = time.Time{}
			} else {
				s.lastClickAt, s.lastClickRow, s.lastClickCol = time.Now(), r1, c1
				if !inHud && s.tracker.AgyMouseActive() {
					if len(pressRaw) > 0 { _, _ = s.pty.Write(pressRaw) }
					if len(ev.Raw) > 0 { _, _ = s.pty.Write(ev.Raw) }
				}
			}
			return
		}
		if !inHud && s.tracker.AgyMouseActive() && len(ev.Raw) > 0 { _, _ = s.pty.Write(ev.Raw) }; return
	}
	s.cancelSelection(); if s.hitBubble(ev.Col, ev.Row) { s.dismissBubbleOverlay(); return }
	if inHud && hit != nil {
		uri := hit.ActionURI; if ev.Button&3 == 2 && strings.TrimSpace(hit.RightURI) != "" { uri = hit.RightURI }
		if uri = strings.TrimSpace(uri); uri != "" {
			if ok, dSid, dTab := parseDashboardOpenURI(uri); ok && (s.opts.RunDashboardModalWithTab != nil || s.opts.RunDashboardModal != nil || s.isBinaryUpgraded()) { router.ResetPending(); stopEsc(); s.openModal(s.resolveCurrentSessionID(dSid), dTab); return }
			if ok, vSid, tid := parseMediaViewerOpenURI(uri); ok && (s.opts.RunMediaViewerModal != nil || s.isBinaryUpgraded()) { router.ResetPending(); stopEsc(); s.openMediaViewerModal(s.resolveCurrentSessionID(vSid), tid); return }
			s.dispatchAction(uri); return
		}
	}
	if !inHud && s.tracker.AgyMouseActive() && ev.Button&3 != 0 { if len(ev.Raw) > 0 { _, _ = s.pty.Write(ev.Raw) }; return }
	if ev.Button&3 == 0 {
		if !s.lastClickAt.IsZero() && time.Since(s.lastClickAt) <= 350*time.Millisecond && ev.Row == s.lastClickRow && ev.Col-s.lastClickCol >= -1 && ev.Col-s.lastClickCol <= 1 {
			s.lastClickAt = time.Time{}; if _, _, w := s.tracker.WordAt(ev.Row, ev.Col); w != "" { s.copySelection(w) }; return
		}
		s.selActive, s.selMoved, s.selR1, s.selC1, s.selR2, s.selC2, s.selPressRaw = true, false, ev.Row, ev.Col, ev.Row, ev.Col, cloneBytes(ev.Raw)
	}
}
type lockedStdoutWriter struct{ s *supervisor }
func (w lockedStdoutWriter) Write(p []byte) (int, error) { w.s.writeRealStdout(p); return len(p), nil }
func (s *supervisor) copySelection(txt string) { if txt == "" { return }; if s.opts.CopySelection != nil { _ = s.opts.CopySelection(txt); return }; _ = term.CopyToClipboard(txt, lockedStdoutWriter{s}) }
func (s *supervisor) cancelSelection()         { s.selActive, s.selMoved, s.selPressRaw = false, false, nil; s.clearSelectionOverlay() }
func (s *supervisor) paintSelectionOverlay(r1, c1, r2, c2 int) {
	s.outMu.Lock(); defer s.outMu.Unlock(); if s.stdoutClosed || s.isModalOrExited() || s.tracker.InSyncOutput() || len(s.frameBuf) > 0 { return }
	tRows, tCols := s.tracker.TermSize(); if tRows <= 0 || tCols <= 0 { return }
	r1, r2, c1, c2 = clamp1(r1, tRows), clamp1(r2, tRows), clamp1(c1, tCols), clamp1(c2, tCols); if r1 > r2 || (r1 == r2 && c1 > c2) { r1, c1, r2, c2 = r2, c2, r1, c1 }
	buf, syncOK := s.beginOverlayLocked()
	if s.paintedMinR > 0 && s.paintedMaxR >= s.paintedMinR { for r := s.paintedMinR; r <= s.paintedMaxR; r++ { buf = s.tracker.appendRowPlainSpanCSI(buf, r, 1, tCols, "\x1b[0m", "") } }
	for r := r1; r <= r2; r++ { sc, ec := 1, tCols; if r == r1 { sc = c1 }; if r == r2 { ec = c2 }; buf = s.tracker.appendRowPlainSpanCSI(buf, r, sc, ec, "\x1b[7m", "\x1b[27m\x1b[0m") }
	s.flushOverlayLocked(buf, syncOK); s.paintedMinR, s.paintedMaxR = r1, r2
}
func (s *supervisor) clearSelectionOverlay() {
	s.outMu.Lock(); defer s.outMu.Unlock(); if s.paintedMinR <= 0 || s.paintedMaxR < s.paintedMinR { s.paintedMinR, s.paintedMaxR = 0, 0; return }
	minR, maxR := s.paintedMinR, s.paintedMaxR; s.paintedMinR, s.paintedMaxR = 0, 0; if s.stdoutClosed || s.isModalOrExited() { return }
	_, tCols := s.tracker.TermSize(); if tCols <= 0 { return }
	buf, syncOK := s.beginOverlayLocked(); for r := minR; r <= maxR; r++ { buf = s.tracker.appendRowPlainSpanCSI(buf, r, 1, tCols, "\x1b[0m", "") }; s.flushOverlayLocked(buf, syncOK)
}
func isClickableRect(hit *core.Rect) bool { return hit != nil && (strings.TrimSpace(hit.ActionURI) != "" || strings.TrimSpace(hit.RightURI) != "") }
func (s *supervisor) paintHoverRowsLocked(ops []hoverRowPaint) {
	if len(ops) == 0 { return }
	buf, syncOK := s.beginOverlayLocked()
	for _, op := range ops {
		if op.row <= 0 { continue }
		buf = appendCUP(buf, op.row, op.col+1)
		buf = append(buf, op.line...)
		buf = append(buf, "\x1b[0m"...)
	}
	s.flushOverlayLocked(buf, syncOK)
}
func (s *supervisor) paintHoverLocked(oldRow, oldCol int, oldLine string, newRow, newCol int, newLine string) {
	var ops [2]hoverRowPaint; n := 0
	if oldRow > 0 { ops[n] = hoverRowPaint{oldRow, oldCol, oldLine}; n++ }
	if newRow > 0 { ops[n] = hoverRowPaint{newRow, newCol, newLine}; n++ }
	s.paintHoverRowsLocked(ops[:n])
}
func (s *supervisor) suspendMouseForNativeScroll(hm *core.PtyHitmap) {
	s.outMu.Lock(); defer s.outMu.Unlock(); if s.stdoutClosed || s.isModalOrExited() { return }; s.flushFrameLocked(true)
	s.stopHoverTimerLocked(); s.hasHoverPos = false
	if s.hoveredID != "" {
		oY, oTop, oH := s.hoveredRelY, s.hoveredTopRow, max(1, s.hoveredH); s.hoveredID, s.hoveredH = "", 0
		if !s.tracker.InSyncOutput() && hm != nil && len(hm.StyledLines) == len(hm.PlainLines) {
			var opsBuf [8]hoverRowPaint; ops := opsBuf[:0]
			for dy := range oH {
				ory, oRow := oY+dy, oTop+oY+dy
				if ory >= 0 && ory < len(hm.StyledLines) && oRow >= 1 && s.tracker.RowMatchesPlainLine(oRow, hm.PlainLines[ory]) {
					ops = append(ops, hoverRowPaint{oRow, s.tracker.RowColOffset(oRow, hm.PlainLines[ory]), hm.StyledLines[ory]})
				}
			}
			s.paintHoverRowsLocked(ops)
		}
	}
	s.mouseSuspended = true; s.tracker.SetMouseSuspended(true); _, _ = s.realStdout.Write(seqDisableClickMouseB); s.stopScrollTimerLocked(); gen := s.scrollResumeGen; ttl := s.opts.ScrollSuspendTTL; if ttl <= 0 { ttl = defaultScrollSuspendTTL }
	s.scrollResumeTimer = time.AfterFunc(ttl, func() { s.outMu.Lock(); defer s.outMu.Unlock(); if gen != s.scrollResumeGen || s.stdoutClosed || !s.mouseSuspended { return }; s.stopScrollTimerLocked(); if s.isModalOrExited() { return }; s.mouseSuspended = false; s.tracker.SetMouseSuspended(false); _, _ = s.realStdout.Write(seqEnableClickMouseB) })
}
func (s *supervisor) resumeMouseImmediate() { s.outMu.Lock(); defer s.outMu.Unlock(); if !s.mouseSuspended && s.scrollResumeTimer == nil { return }; s.stopScrollTimerLocked(); was := s.mouseSuspended; s.mouseSuspended = false; s.tracker.SetMouseSuspended(false); if was && !s.stdoutClosed && !s.isModalOrExited() { _, _ = s.realStdout.Write(seqEnableClickMouseB) } }
func (s *supervisor) reassertMouseOnFocus() { s.outMu.Lock(); defer s.outMu.Unlock(); if s.stdoutClosed || s.mouseSuspended || s.isModalOrExited() { return }; if runtime.GOOS == "windows" { _, _ = s.realStdout.Write(seqDisableWin32InputB) }; _, _ = s.realStdout.Write(seqEnableClickMouseB) }
func (s *supervisor) handleHoverMotion(hm *core.PtyHitmap, inHud bool, hit *core.Rect, resTop, col, row int, trackPos bool) {
	s.applyHover(hm, inHud, hit, resTop, col, row, trackPos, false, 0)
}
func (s *supervisor) applyHover(hm *core.PtyHitmap, inHud bool, hit *core.Rect, resTop, col, row int, trackPos, fromTimer bool, timerGen uint64) {
	newID, newY, newX, newW, newH := "", 0, 0, 0, 0
	if inHud && isClickableRect(hit) { newID, newY, newX, newW, newH = hit.ID, hit.Y, hit.X, hit.W, max(1, hit.H) }
	s.outMu.Lock(); defer s.outMu.Unlock()
	if fromTimer {
		if timerGen != s.hoverTimerGen || !s.hasHoverPos { return }
	} else if trackPos {
		s.lastHoverCol, s.lastHoverRow, s.hasHoverPos, s.hoverRetry = col, row, true, 0
	}
	if s.mouseSuspended || s.stdoutClosed || s.isModalOrExited() { s.stopHoverTimerLocked(); return }
	if newID == s.hoveredID {
		if !fromTimer { s.stopHoverTimerLocked() }
		return
	}
	qg := s.hoverQuietGuard()
	inFrame := s.tracker.InSyncOutput() || len(s.frameBuf) > 0
	inQuiet := qg > 0 && !s.lastChildOutputAt.IsZero() && time.Since(s.lastChildOutputAt) < qg
	if inFrame || (inQuiet && !(fromTimer && s.hoverRetry >= 3)) {
		if (trackPos || fromTimer) && s.hasHoverPos && (!fromTimer || s.hoverRetry < 8) {
			if fromTimer { s.hoverRetry++ }
			s.scheduleHoverRepaintLocked(0)
		}
		return
	}
	s.stopHoverTimerLocked(); s.hoverRetry = 0
	if hm == nil || len(hm.StyledLines) == 0 || len(hm.StyledLines) != len(hm.PlainLines) { return }
	oHad, oY, oTop, oH := s.hoveredID != "", s.hoveredRelY, s.hoveredTopRow, max(1, s.hoveredH)
	var newOpsBuf [8]hoverRowPaint; newOps := newOpsBuf[:0]
	if newID != "" {
		for dy := range newH {
			ry, nRow := newY+dy, resTop+newY+dy
			if ry >= 0 && ry < len(hm.StyledLines) && nRow >= 1 && s.tracker.RowMatchesPlainLine(nRow, hm.PlainLines[ry]) {
				newOps = append(newOps, hoverRowPaint{nRow, s.tracker.RowColOffset(nRow, hm.PlainLines[ry]), term.UnderlineCellSpan(hm.StyledLines[ry], newX, newW)})
			}
		}
	}
	var opsBuf [16]hoverRowPaint; ops := opsBuf[:0]
	if oHad {
		for dy := range oH {
			ory, oRow := oY+dy, oTop+oY+dy
			covered := false
			for _, np := range newOps { if np.row == oRow { covered = true; break } }
			if !covered && ory >= 0 && ory < len(hm.StyledLines) && oRow >= 1 && s.tracker.RowMatchesPlainLine(oRow, hm.PlainLines[ory]) {
				ops = append(ops, hoverRowPaint{oRow, s.tracker.RowColOffset(oRow, hm.PlainLines[ory]), hm.StyledLines[ory]})
			}
		}
	}
	ops = append(ops, newOps...)
	if len(ops) == 0 {
		if newID == "" { s.hoveredID, s.hoveredH = "", 0 }
		return
	}
	s.paintHoverRowsLocked(ops)
	if len(newOps) > 0 { s.hoveredID, s.hoveredRelY, s.hoveredTopRow, s.hoveredH = newID, newY, resTop, newH } else { s.hoveredID, s.hoveredH = "", 0 }
}
func (s *supervisor) liveBin() binFingerprint     { return resolveLiveBin(s.opts.LiveBinaryPath, s.actionDeps.BinPath, s.startBin.path) }
func (s *supervisor) upgradedBin() (string, bool) { cur := s.liveBin(); if !cur.valid { return "", false }; return cur.path, !s.startBin.valid || cur != s.startBin }
func (s *supervisor) isBinaryUpgraded() bool      { _, up := s.upgradedBin(); return up }
func (s *supervisor) dispatchAction(uri string) {
	show, style, light, ascii, icon := s.effectiveToastMode(); var res actions.Result; ran := false
	if lb, up := s.upgradedBin(); up {
		ctx, cancel := context.WithTimeout(s.loopCtx, 3*time.Second); cmd := exec.CommandContext(ctx, lb, "action", uri, "--json"); core.ConfigureBackgroundCmd(cmd)
		cmd.Env, cmd.Stderr = append(cleanEnv(os.Environ()), "AGY_HUD_DISABLE_SIGWINCH=1", "AGY_HUD_WRAP_ID="+s.wrapID), io.Discard
		out, err := cmd.Output(); cancel(); if err == nil { ran = true; _ = json.Unmarshal(bytes.TrimSpace(out), &res) }
	}
	if !ran { res, _ = actions.NewDispatcher(s.actionDeps).Dispatch(uri) }
	if show && style == "bubble" { actions.ClearToastIfUndocked(s.resolveCurrentSessionID(res.SessionID)); if !res.NoHUDRedraw { s.nudgePTYRefresh() }; if strings.TrimSpace(res.Toast) != "" { s.showToastBubble(res.Toast, light, ascii, icon) }; return }
	s.nudgePTYRefresh(); if show && strings.TrimSpace(res.Toast) != "" { s.scheduleToastExpiryRefresh() }
}
func (s *supervisor) execLiveModal(ctx context.Context, lb string, args []string, hostAlt bool, in io.Reader, out io.Writer) error { s.mu.Lock(); cols, rows := int(s.cols), int(s.rows); s.mu.Unlock(); if cols <= 0 { cols = 120 }; if rows <= 0 { rows = 24 }; cmd := exec.CommandContext(ctx, lb, args...); cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, io.Discard; env := append(cleanEnv(os.Environ()), "AGY_HUD_MODAL_CHILD=1", "AGY_HUD_DISABLE_SIGWINCH=1", "AGY_HUD_WRAP_ID="+s.wrapID, "COLUMNS="+strconv.Itoa(cols), "LINES="+strconv.Itoa(rows)); if hostAlt { env = append(env, "AGY_HUD_HOST_ALTSCREEN=1") }; cmd.Env = env; return cmd.Run() }
func (s *supervisor) openModal(sid string, tab int) {
	var fb func(context.Context, io.Reader, io.Writer) error; if s.opts.RunDashboardModalWithTab != nil { fb = func(ctx context.Context, in io.Reader, out io.Writer) error { return s.opts.RunDashboardModalWithTab(ctx, sid, tab, in, out) } } else if s.opts.RunDashboardModal != nil { fb = func(ctx context.Context, in io.Reader, out io.Writer) error { return s.opts.RunDashboardModal(ctx, sid, in, out) } }
	if fb == nil && !s.isBinaryUpgraded() { u := "agy-hud://dashboard/open"; if tab >= 1 && tab <= 4 { u += "/" + strconv.Itoa(tab) }; if sid != "" { u += "?s=" + url.QueryEscape(sid) }; s.dispatchAction(u); return }
	s.openModalWithRunner([]string{"dashboard", "--session", sid, "--tab", strconv.Itoa(tab)}, fb)
}
func (s *supervisor) openMediaViewerModal(sid, tid string) { var fb func(context.Context, io.Reader, io.Writer) error; if s.opts.RunMediaViewerModal != nil { fb = func(ctx context.Context, in io.Reader, out io.Writer) error { return s.opts.RunMediaViewerModal(ctx, sid, tid, in, out) } }; if fb == nil && !s.isBinaryUpgraded() { s.openModal(sid, 3); return }; s.openModalWithRunner([]string{"media", "view", "--session", sid, "--item", tid}, fb) }
func (s *supervisor) openModalWithRunner(liveArgs []string, runFn func(context.Context, io.Reader, io.Writer) error) {
	if runFn == nil && len(liveArgs) == 0 { return }; s.outMu.Lock(); s.mu.Lock(); if s.modalActive || s.childExited { s.mu.Unlock(); s.outMu.Unlock(); return }
	hostAlt := s.tracker.AltScreen()
	inCh := make(chan []byte, 64); s.modalActive, s.modalInCh, s.modalBuf = true, inCh, s.modalBuf[:0]; s.mu.Unlock(); s.stopScrollTimerLocked(); s.stopToastTimerLocked(); s.stopBubbleTimerLocked(); s.stopHoverTimerLocked(); s.bubbleMsg, s.bubbleW, s.bubbleH = "", 0, 0; s.mouseSuspended = false; s.tracker.SetMouseSuspended(false); s.hoveredID, s.hoveredH, s.hasHoverPos, s.paintedMinR, s.paintedMaxR = "", 0, false, 0, 0
	if !s.stdoutClosed { s.flushFrameLocked(true); if s.tracker.InSyncOutput() { _, _ = s.realStdout.Write(seqSyncEndB) } } else { s.stopFrameTimerLocked() }; s.outMu.Unlock()
	var inR io.ReadCloser; var inW io.WriteCloser; if pr, pw, perr := os.Pipe(); perr == nil { inR, inW = pr, pw } else { inR, inW = io.Pipe() }
	closed, pumpDone := make(chan struct{}), make(chan []byte, 1)
	go func() { defer func() { _ = inW.Close(); close(pumpDone) }(); for { select { case <-closed: return; case b := <-inCh: if _, err := inW.Write(b); err != nil { pumpDone <- b; return } } } }()
	s.modalWG.Add(1)
	go func() {
		defer s.modalWG.Done(); s.outMu.Lock(); s.outMu.Unlock()
		modalCtx := term.WithKeepAltScreen(s.loopCtx, hostAlt)
		if liveBin, up := s.upgradedBin(); !up || len(liveArgs) == 0 || s.execLiveModal(modalCtx, liveBin, liveArgs, hostAlt, inR, s.realStdout) != nil { if runFn != nil && s.loopCtx.Err() == nil { _ = runFn(modalCtx, inR, s.realStdout) } }
		_ = inR.Close(); close(closed)
		s.outMu.Lock(); s.stopScrollTimerLocked(); s.stopHoverTimerLocked(); s.mouseSuspended = false; s.tracker.SetMouseSuspended(false); s.hoveredID, s.hoveredH, s.hasHoverPos = "", 0, false
		s.mu.Lock(); buf := cloneBytes(s.modalBuf); s.modalBuf, s.modalActive, s.modalInCh = s.modalBuf[:0], false, nil; exited := s.childExited; s.mu.Unlock()
		if !s.stdoutClosed { if hostAlt && !exited { _, _ = s.realStdout.Write(seqAltScreenEnterB) }; if len(buf) > 0 { prev := s.tracker.InSyncOutput(); if cleaned, saw, inSync := s.tracker.ProcessWithMeta(buf); len(cleaned) > 0 { s.writeSyncWrappedLocked(cleaned, saw && !prev && !inSync) } }; if !exited { if runtime.GOOS == "windows" { _, _ = s.realStdout.Write(seqDisableWin32InputB) }; _, _ = s.realStdout.Write(seqEnableClickMouseB) } }
		s.outMu.Unlock(); requeue := func(b []byte) { if len(b) > 0 && !exited { select { case s.reinjectCh <- b: default: } } }
		if b, ok := <-pumpDone; ok { requeue(b) }; for { select { case b := <-inCh: requeue(b); default: goto drained } }
	drained:
		if !exited { s.nudgePTYRefresh(); s.scheduleToastExpiryRefresh() }
	}()
}
func (s *supervisor) nudgePTYRefresh() {
	s.nudgeMu.Lock(); if s.nudgePending { s.nudgeDirty = true; s.nudgeMu.Unlock(); return }; s.nudgePending, s.nudgeDirty = true, false; s.nudgeMu.Unlock(); s.nudgeWG.Add(1)
	go func() {
		defer s.nudgeWG.Done()
		for {
			s.mu.Lock(); ex := s.childExited; s.mu.Unlock()
			if ex || s.pty == nil || s.pty.PID() <= 0 { s.nudgeMu.Lock(); s.nudgePending, s.nudgeDirty = false, false; s.nudgeMu.Unlock(); return }
			s.pty.SignalRefresh(); tm := time.NewTimer(nudgeCoalesceDelay)
			select { case <-tm.C: case <-s.loopCtx.Done(): tm.Stop(); s.nudgeMu.Lock(); s.nudgePending, s.nudgeDirty = false, false; s.nudgeMu.Unlock(); return }
			s.nudgeMu.Lock(); if !s.nudgeDirty { s.nudgePending = false; s.nudgeMu.Unlock(); return }; s.nudgeDirty = false; s.nudgeMu.Unlock()
		}
	}()
}

func (s *supervisor) loadHitmap() *core.PtyHitmap {
	p := core.PtyHitmapPath(s.wrapID)
	info, err := os.Stat(p)
	if err != nil {
		s.hitmapMu.Lock(); defer s.hitmapMu.Unlock()
		if os.IsNotExist(err) { s.cachedHitmap, s.hitmapMtime, s.hitmapSize = nil, 0, 0; return nil }
		return s.cachedHitmap
	}
	mt, sz := info.ModTime().UnixNano(), info.Size()
	s.hitmapMu.Lock()
	if s.cachedHitmap != nil && s.hitmapMtime == mt && s.hitmapSize == sz { hm := s.cachedHitmap; s.hitmapMu.Unlock(); return hm }
	prev := s.cachedHitmap
	s.hitmapMu.Unlock()
	var hm core.PtyHitmap
	if core.ReadJSONSafe(p, &hm) != nil { return prev }
	s.hitmapMu.Lock()
	s.cachedHitmap, s.hitmapMtime, s.hitmapSize = &hm, mt, sz
	s.hitmapMu.Unlock()
	return &hm
}
func (s *supervisor) resolveCurrentSessionID(explicit string) string {
	if id := strings.TrimSpace(explicit); id != "" { return core.SanitizeID(id) }; eph := ""
	if hm := s.loadHitmap(); hm != nil { if id := strings.TrimSpace(hm.SessionID); id != "" { if c := core.SanitizeID(id); !core.IsEphemeralSessionID(c) { return c } else { eph = c } } }
	if ptr, ok := core.ReadJSONOptional(core.WrapSessionPointerPath(s.wrapID), core.LatestSessionPointer{}); ok { for _, raw := range []string{ptr.ConversationID, ptr.SessionID} { if id := strings.TrimSpace(raw); id != "" { if c := core.SanitizeID(id); !core.IsEphemeralSessionID(c) { return c } } } }
	if eph != "" && eph != "default" { return eph }; return "pending-" + core.SanitizeID(s.wrapID)
}
func (s *supervisor) resolveCurrentProjectDir() string {
	if ptr, ok := core.ReadJSONOptional(core.WrapSessionPointerPath(s.wrapID), core.LatestSessionPointer{}); ok && strings.TrimSpace(ptr.ProjectDir) != "" { return ptr.ProjectDir }
	if cid := s.resolveCurrentSessionID(""); !core.IsEphemeralSessionID(cid) {
		if ptr, ok := core.ReadJSONOptional(core.LatestSessionPointerPath(), core.LatestSessionPointer{}); ok && strings.TrimSpace(ptr.ProjectDir) != "" && (core.SanitizeID(ptr.ConversationID) == cid || core.SanitizeID(ptr.SessionID) == cid) { return ptr.ProjectDir }
	}
	if wd, err := os.Getwd(); err == nil { return wd }; return ""
}
func (s *supervisor) collapseDrawersOnExit() {
	seen := map[string]struct{}{}; for _, cid := range []string{s.resolveCurrentSessionID(""), "pending-" + core.SanitizeID(s.wrapID), "default"} {
		if cid == "" { continue }; if _, dup := seen[cid]; dup { continue }; seen[cid] = struct{}{}
		sp := core.SessionStatePath(cid); var ui core.SessionUIState; if core.ReadJSONSafe(sp, &ui) == nil && (cid != "default" || ui.WrapID == "" || ui.WrapID == s.wrapID) && (ui.OpenDrawer != core.DrawerNone || ui.PreviewMediaID != "") { ui.OpenDrawer, ui.PreviewMediaID, ui.UpdatedAt = core.DrawerNone, "", time.Now().UTC(); _ = core.WriteJSONAtomic(sp, ui) }
		cp := core.SnapshotCachePath(cid); var sn core.HudSnapshot; if core.ReadJSONSafe(cp, &sn) == nil && (cid != "default" || sn.UI.WrapID == "" || sn.UI.WrapID == s.wrapID) && (sn.UI.OpenDrawer != core.DrawerNone || sn.UI.PreviewMediaID != "") { sn.UI.OpenDrawer, sn.UI.PreviewMediaID = core.DrawerNone, ""; _ = core.WriteJSONCompactAtomic(cp, &sn) }
	}
}
func (s *supervisor) canInterceptPromptInput() bool { if s.isModalActive() { return false }; if s.tracker == nil || !s.tracker.AltScreen() { return true }; hm := s.loadHitmap(); return hm != nil && len(hm.PlainLines) > 0 && s.tracker.FindPlainLineTopRow(hm.PlainLines) > 0 }
func (s *supervisor) isVimNormalMode(sid string) bool { if strings.TrimSpace(sid) == "" { return false }; var sn core.HudSnapshot; return core.ReadJSONSafe(core.SnapshotCachePath(sid), &sn) == nil && sn.Status != nil && sn.Status.Vim != nil && strings.EqualFold(strings.TrimSpace(sn.Status.Vim.Mode), "NORMAL") }
func (s *supervisor) handleBracketedPaste(a InputAction) bool {
	if !s.canInterceptPromptInput() { return false }
	if len(bytes.TrimSpace(a.Payload)) == 0 { if s.opts.StageClipboardPaste != nil { if it, err := s.opts.StageClipboardPaste(s.resolveCurrentSessionID("")); err == nil && it != nil { s.nudgePTYRefresh(); return true } }; return false }
	if s.opts.StageFilePaste != nil { if paths := parsePastedImagePaths(a.Payload); len(paths) > 0 { sid, n := s.resolveCurrentSessionID(""), 0; for _, p := range paths { if it, err := s.opts.StageFilePaste(sid, p); err == nil && it != nil { n++ } }; if n > 0 { s.nudgePTYRefresh(); return true } } }
	if s.opts.StageClipboardFilePaste != nil { if tr := strings.TrimSpace(string(a.Payload)); tr != "" && !strings.ContainsAny(tr, "/\\\n\r") && isRasterImageExt(tr) { if it, err := s.opts.StageClipboardFilePaste(s.resolveCurrentSessionID(""), tr); err == nil && it != nil { s.nudgePTYRefresh(); return true } } }; return false
}
func (s *supervisor) handlePassThroughIntercept(data []byte) bool {
	if !s.canInterceptPromptInput() { return false }
	if s.opts.StageClipboardPaste != nil { if isP, ctrlOnly, pressOnly, relOnly, pressRel := matchClipboardPasteInput(data); isP { if relOnly { if s.swallowPasteRelease { s.swallowPasteRelease = false; return true }; return false }; if pressOnly || pressRel { sid := s.resolveCurrentSessionID(""); if ctrlOnly && s.isVimNormalMode(sid) { s.swallowPasteRelease = false; return false }; if it, err := s.opts.StageClipboardPaste(sid); err == nil && it != nil { s.swallowPasteRelease = pressOnly; s.nudgePTYRefresh(); return true }; s.swallowPasteRelease = false; return false } } }
	if s.opts.ConsumeStagedForSubmit != nil { if enterStart, _, ok := findUnmodifiedEnterSpan(data); ok { paths, err := s.opts.ConsumeStagedForSubmit(s.resolveCurrentSessionID("")); if err != nil || len(paths) == 0 { return false }; if enterStart > 0 { _, _ = s.pty.Write(data[:enterStart]) }; for _, p := range paths { select { case <-s.ptyOutNotify: default: }; sb := s.ptyOutSeq.Load(); _, _ = s.pty.Write([]byte(bracketedPasteStart + p + bracketedPasteEnd)); s.waitForPasteAttach(sb) }; _, _ = s.pty.Write(data[enterStart:]); s.nudgePTYRefresh(); return true } }; return false
}
func (s *supervisor) waitForPasteAttach(seqBefore uint64) { to, set := s.opts.SubmitPasteTimeout, s.opts.SubmitPasteSettle; if to <= 0 { to = defaultSubmitPasteTimeout }; if set <= 0 { set = defaultSubmitPasteSettle }; set = min(set, to); dl := time.NewTimer(to); defer dl.Stop(); var ctxDone <-chan struct{}; if s.loopCtx != nil { ctxDone = s.loopCtx.Done() }; for s.ptyOutSeq.Load() <= seqBefore { select { case <-ctxDone: return; case <-dl.C: return; case <-s.ptyOutNotify: } }; if set > 0 { st := time.NewTimer(set); defer st.Stop(); select { case <-ctxDone: case <-dl.C: case <-st.C: } } }
func isClipPasteKey(k decodedEnhancedKey) (bool, bool) { if !k.matchesASCII('v') { return false, false }; switch k.modBits { case 4: return true, true; case 5, 8, 9, 2, 3: return true, false }; return false, false }
func matchClipboardPasteInput(data []byte) (isP, ctrlOnly, pressOnly, relOnly, pressRel bool) {
	if len(data) == 1 && data[0] == 0x16 { return true, true, true, false, false }; if len(data) == 2 && data[0] == 0x1b && (data[1] == 'v' || data[1] == 'V') { return true, false, true, false, false }
	if len(data) < 4 || data[0] != 0x1b || data[1] != '[' { return }; c1, inc1 := scanGenericCSI(data); if inc1 || c1 <= 0 { return }; k1, ok1 := decodeEnhancedKeySeq(data[:c1]); if !ok1 { return }; p1, co1 := isClipPasteKey(k1); if !p1 { return }
	if c1 == len(data) { return true, co1, k1.eventType != 3, k1.eventType == 3, false }; if k1.eventType == 3 { return }; rem := data[c1:]; if len(rem) < 4 || rem[0] != 0x1b || rem[1] != '[' { return }
	if c2, inc2 := scanGenericCSI(rem); !inc2 && c2 == len(rem) { if k2, ok2 := decodeEnhancedKeySeq(rem); ok2 && k2.eventType == 3 { if p2, _ := isClipPasteKey(k2); p2 { return true, co1, false, false, true } } }; return
}
func findUnmodifiedEnterSpan(data []byte) (int, int, bool) { for i := 0; i < len(data); { if data[i] == 0x1b { if i+1 < len(data) && (data[i+1] == '\r' || data[i+1] == '\n') { i += 2; continue }; if i+1 < len(data) && data[i+1] == '[' { if cons, inc := scanGenericCSI(data[i:]); !inc && cons > 0 { if k, ok := decodeEnhancedKeySeq(data[i : i+cons]); ok && (k.codepoint == 13 || k.codepoint == 10 || k.codepoint == 57414) && k.modBits == 0 && k.eventType != 3 { return i, i + cons, true }; i += cons; continue } }; i++; continue }; if data[i] == '\r' || data[i] == '\n' { return i, i + 1, true }; i++ }; return -1, -1, false }
func findUnmodifiedEnterIndex(data []byte) int { s, _, ok := findUnmodifiedEnterSpan(data); if !ok { return -1 }; return s }
func parsePastedImagePaths(payload []byte) []string {
	// Native Windows drop payloads use backslashes as path separators.
	// Try them literally before applying shell escape rules.
	if runtime.GOOS == "windows" && bytes.ContainsRune(payload, '\\') {
		// Explorer quotes only paths containing spaces in a multi-file drop.
		// Normalize separators before tokenization so unquoted paths survive.
		if !bytes.ContainsRune(payload, '"') {
			if paths := resolveAllRasterImagePaths(strings.Fields(string(payload))); len(paths) > 0 { return paths }
		} else if toks, ok := splitShellPasteTokens(filepath.ToSlash(string(payload))); ok {
			if paths := resolveAllRasterImagePaths(toks); len(paths) > 0 { return paths }
		}
	}
	tr := strings.TrimSpace(string(payload)); if tr == "" { return nil }; if toks, ok := splitShellPasteTokens(tr); ok && len(toks) > 0 && len(toks) <= maxPastedImagePaths { if r := resolveAllRasterImagePaths(toks); len(r) > 0 { return r } }
	var lt []string; for _, ln := range strings.Split(strings.ReplaceAll(tr, "\r\n", "\n"), "\n") { if ln = strings.TrimSpace(ln); ln == "" { continue }; if len(ln) >= 2 && ((ln[0] == '\'' && ln[len(ln)-1] == '\'') || (ln[0] == '"' && ln[len(ln)-1] == '"')) { ln = ln[1 : len(ln)-1] }; if lt = append(lt, ln); len(lt) > maxPastedImagePaths { return nil } }; return resolveAllRasterImagePaths(lt)
}
func resolveAllRasterImagePaths(toks []string) []string { if len(toks) == 0 || len(toks) > maxPastedImagePaths { return nil }; out := make([]string, 0, len(toks)); for _, t := range toks { if t = strings.TrimSpace(t); t == "" { return nil }; if strings.HasPrefix(strings.ToLower(t), "file://") { p, ok := core.LocalFileURLPath(t); if !ok { return nil }; t = p }; c := filepath.Clean(core.ExpandHome(t)); if !isRasterImageExt(c) { return nil }; if info, e := os.Stat(c); e != nil || !info.Mode().IsRegular() { return nil }; out = append(out, c) }; return out }
func isRasterImageExt(p string) bool { switch strings.ToLower(filepath.Ext(p)) { case ".png", ".jpg", ".jpeg", ".gif", ".webp": return true }; return false }
func splitShellPasteTokens(s string) ([]string, bool) {
	var toks []string; var cur strings.Builder; var q byte; inT := false
	for i := 0; i < len(s); i++ { ch := s[i]; if q != 0 { if q == '\'' { if ch == '\'' { q = 0 } else { cur.WriteByte(ch) }; continue }; if ch == '"' { q = 0; continue }; if ch == '\\' && i+1 < len(s) && strings.IndexByte("\"\\$`", s[i+1]) >= 0 { i++; cur.WriteByte(s[i]); continue }; cur.WriteByte(ch); continue }; switch ch { case ' ', '\t', '\r', '\n': if inT { toks = append(toks, cur.String()); cur.Reset(); inT = false; if len(toks) > maxPastedImagePaths { return nil, false } }; case '\'', '"': q, inT = ch, true; case '\\': if i+1 >= len(s) { return nil, false }; i++; cur.WriteByte(s[i]); inT = true; default: cur.WriteByte(ch); inT = true } }
	if q != 0 { return nil, false }; if inT { toks = append(toks, cur.String()); if len(toks) > maxPastedImagePaths { return nil, false } }; return toks, true
}
func detectInitialTTYSize(stdout io.Writer, stdin io.Reader) (uint16, uint16, uint16, uint16) { if r, c, xp, yp, ok := queryCurrentTTYSize(stdout, stdin); ok { return r, c, xp, yp }; return 24, 120, 0, 0 }
func queryCurrentTTYSize(stdout io.Writer, stdin io.Reader) (uint16, uint16, uint16, uint16, bool) { for _, fd := range []any{stdout, stdin} { if f, ok := fd.(*os.File); ok { if r, c, xp, yp, e := getTTYSize(f.Fd()); e == nil && r > 0 && c > 0 { return r, c, xp, yp, true } } }; return 0, 0, 0, 0, false }
func queryInitialCursorRow(stdout io.Writer, stdinCh <-chan []byte, to time.Duration) (int, []byte) { _, _ = io.WriteString(stdout, "\x1b[6n"); tm := time.NewTimer(to); defer tm.Stop(); var buf []byte; for { select { case ch, ok := <-stdinCh: if !ok { return 1, buf }; buf = append(buf, ch...); if r, cl, ok := extractDSRRow(buf); ok { return r, cl }; if len(buf) > 512 { return 1, buf }; case <-tm.C: return 1, buf } } }
func extractDSRRow(buf []byte) (int, []byte, bool) { for i := 0; i+4 < len(buf); i++ { if buf[i] != 0x1b || buf[i+1] != '[' { continue }; j := i + 2; for j < len(buf) && buf[j] >= '0' && buf[j] <= '9' { j++ }; if j == i+2 || j >= len(buf) || buf[j] != ';' { continue }; k := j + 1; for k < len(buf) && buf[k] >= '0' && buf[k] <= '9' { k++ }; if k == j+1 || k >= len(buf) || buf[k] != 'R' { continue }; if r, ok := parseASCIIIntB(buf[i+2 : j]); ok && r >= 1 { return r, append(append(make([]byte, 0, len(buf)-(k+1-i)), buf[:i]...), buf[k+1:]...), true } }; return 0, buf, false }
func parseMediaViewerOpenURI(rawURI string) (bool, string, string) { u, err := url.Parse(strings.TrimSpace(rawURI)); if err != nil || !strings.EqualFold(u.Scheme, core.ActionScheme) { return false, "", "" }; q := u.Query(); sid := firstNonEmpty(q.Get("s"), q.Get("session")); rp, unesc := u.RawPath, true; if rp == "" { rp, unesc = u.Path, false }; parts := strings.Split(strings.Trim(u.Host+rp, "/"), "/"); if len(parts) < 2 { return false, "", "" }; if parts[0] == "clip" && parts[1] == "preview" { return true, sid, "clipboard" }; if parts[0] == "media" && (parts[1] == "viewer" || parts[1] == "view" || parts[1] == "preview") { tid := strings.Join(parts[2:], "/"); if unesc { if d, e := url.PathUnescape(tid); e == nil { tid = d } }; return true, sid, firstNonEmpty(tid, q.Get("id"), q.Get("item")) }; return false, "", "" }
func parseDashboardOpenURI(rawURI string) (bool, string, int) { u, err := url.Parse(strings.TrimSpace(rawURI)); if err != nil || !strings.EqualFold(u.Scheme, core.ActionScheme) { return false, "", 0 }; parts := strings.Split(strings.Trim(u.Host+u.Path, "/"), "/"); if len(parts) == 0 || parts[0] != "dashboard" || (len(parts) > 1 && parts[1] != "" && parts[1] != "open") { return false, "", 0 }; q := u.Query(); rawTab := ""; if len(parts) > 2 { rawTab = parts[2] }; return true, firstNonEmpty(q.Get("s"), q.Get("session")), actions.ParseDashboardTab(firstNonEmpty(rawTab, q.Get("tab"))) }
func pluginLiveBinPath() string { if runtime.GOOS == "windows" { return filepath.Join(core.DataDir(), "bin", core.PluginName+".exe") }; return filepath.Join(core.PluginInstallDir(), "bin", core.PluginName) }
func statLiveBin(p string) binFingerprint { if p = strings.TrimSpace(p); p == "" { return binFingerprint{} }; i, err := os.Stat(p); if err != nil || i.IsDir() || i.Size() <= 0 || (runtime.GOOS != "windows" && i.Mode()&0o111 == 0) { return binFingerprint{} }; return binFingerprint{filepath.Clean(p), i.Size(), i.ModTime().UnixNano(), true} }
func resolveLiveBin(ov, dep, st string) binFingerprint { if strings.TrimSpace(ov) != "" { return statLiveBin(ov) }; if fp := statLiveBin(pluginLiveBinPath()); fp.valid { return fp }; if fp := statLiveBin(dep); fp.valid { return fp }; if st != "" { return statLiveBin(st) }; if e, err := os.Executable(); err == nil { return statLiveBin(e) }; return binFingerprint{} }
func cleanEnv(environ []string) []string { out := make([]string, 0, len(environ)+2); for _, kv := range environ { if k, _, ok := strings.Cut(kv, "="); ok && !strings.EqualFold(k, "AGY_HUD_PTY_ACTIVE") && !strings.EqualFold(k, "AGY_HUD_WRAP_ID") && !strings.EqualFold(k, "AGY_HUD_DOCK_ACTIVE") && !strings.EqualFold(k, "AGY_HUD_MODAL_CHILD") { out = append(out, kv) } }; return out }
func firstNonEmpty(vals ...string) string { for _, v := range vals { if t := strings.TrimSpace(v); t != "" { return t } }; return "" }
