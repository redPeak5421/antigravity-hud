package ptywrap

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/actions"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

const (
	// SeqSyncBegin / SeqSyncEnd delimit DEC private mode 2026 synchronized terminal output
	// so terminals like Ghostty swap an entire multi-chunk redraw in one atomic VSync frame.
	SeqSyncBegin = "\x1b[?2026h"
	SeqSyncEnd   = "\x1b[?2026l"

	escFlushTimeout     = 8 * time.Millisecond
	dsrQueryTimeout     = 25 * time.Millisecond
	maxModalBufBytes    = 4 << 20 // 4 MiB ring cap while modal is open
	nudgeCoalesceDelay  = 20 * time.Millisecond
	ptyDrainTimeout     = 250 * time.Millisecond
	ptyReadBufSize      = 65536
	frameCoalesceWindow     = 1200 * time.Microsecond // 1.2ms idle gap to coalesce split PTY reads
	frameMaxAge             = 6 * time.Millisecond    // hard cap so streaming stays 160+ FPS
	frameSyncSafetyCap      = 12 * time.Millisecond   // safety cap if child never closes ?2026l
	frameMaxBytes           = 256 * 1024              // 256 KiB safety cap
	defaultScrollSuspendTTL   = 1200 * time.Millisecond
	defaultHoverQuietGuard    = 40 * time.Millisecond
	defaultSubmitPasteSettle  = 18 * time.Millisecond
	defaultSubmitPasteTimeout = 180 * time.Millisecond
	maxPastedImagePaths       = 8
)

// Options configures the zero-daemon direct-child PTY supervisor.
type Options struct {
	AgyBin                   string
	Args                     []string
	WrapID                   string
	Stdin                    io.Reader
	Stdout                   io.Writer
	Stderr                   io.Writer
	ActionDeps               actions.ActionDeps
	RunDashboardModal        func(ctx context.Context, sessionID string, in io.Reader, out io.Writer) error
	RunDashboardModalWithTab func(ctx context.Context, sessionID string, initialTab int, in io.Reader, out io.Writer) error
	RunMediaViewerModal      func(ctx context.Context, sessionID string, targetID string, in io.Reader, out io.Writer) error
	StageClipboardPaste      func(convID string) (*core.StagedMediaItem, error)
	StageClipboardFilePaste  func(sessionID string, pastedText string) (*core.StagedMediaItem, error)
	StageFilePaste           func(convID, path string) (*core.StagedMediaItem, error)
	ConsumeStagedForSubmit   func(convID string) ([]string, error)
	SubmitPasteSettle        time.Duration
	SubmitPasteTimeout       time.Duration
	ScrollSuspendTTL         time.Duration
	HoverQuietGuard          time.Duration
	SkipRawMode              bool
	SkipDSR                  bool
	Rows                     uint16
	Cols                     uint16
}

type supervisor struct {
	opts       Options
	wrapID     string
	realStdin  io.Reader
	realStdout io.Writer
	master     *os.File
	tracker    *OutputTracker
	actionDeps actions.ActionDeps
	loopCtx    context.Context

	outMu             sync.Mutex // serializes all writes to realStdout and guards frame/scroll/hover state
	stdoutClosed      bool
	frameBuf          []byte
	writeBuf          []byte
	frameSawErase     bool
	frameInSync       bool
	frameStartedAt    time.Time
	frameTimer        *time.Timer
	frameTimerGen     uint64
	mouseSuspended    bool
	scrollResumeTimer *time.Timer
	scrollResumeGen   uint64
	hoveredID         string
	hoveredRelY       int
	hoveredTopRow     int
	lastChildOutputAt time.Time

	mu          sync.Mutex
	rows        uint16
	cols        uint16
	xpixel      uint16
	ypixel      uint16
	childPID    int
	childExited bool

	modalActive bool
	modalInCh   chan []byte
	modalBuf    []byte

	nudgeMu      sync.Mutex
	nudgePending bool
	nudgeDirty   bool

	ptyOutSeq           atomic.Uint64
	ptyOutNotify        chan struct{}
	swallowPasteRelease bool

	modalWG sync.WaitGroup
	nudgeWG sync.WaitGroup
}

// Run launches opts.AgyBin directly as a child attached to an in-process `/dev/ptmx` PTY,
// intercepts HUD mouse clicks and hover underlines via the zero-width row anchor + PtyHitmap
// without emitting OSC 8 hyperlinks, dynamically yields wheel gestures to native terminal
// scrollback, supports an in-process full-screen Dashboard modal (via `[≡]`, `Alt+h`, or `Alt+i`),
// and returns the child's exact exit code.
func Run(ctx context.Context, opts Options) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(opts.AgyBin) == "" {
		return 1, &OpenError{Err: errors.New("ptywrap: empty agy binary path")}
	}

	realStdin := opts.Stdin
	if realStdin == nil {
		realStdin = os.Stdin
	}
	realStdout := opts.Stdout
	if realStdout == nil {
		realStdout = os.Stdout
	}
	wrapID := strings.TrimSpace(opts.WrapID)
	if wrapID == "" {
		wrapID = fmt.Sprintf("agy-pty-%d", os.Getpid())
	}

	rows, cols, xpixel, ypixel := detectInitialTTYSize(realStdout, realStdin)
	if opts.Rows > 0 {
		rows = opts.Rows
	}
	if opts.Cols > 0 {
		cols = opts.Cols
	}

	// Enter raw mode on realStdin before opening PTY/DSR; deferred FIRST so it restores LAST.
	if !opts.SkipRawMode {
		if f, ok := realStdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
			if rawState, err := term.EnableRawMode(int(f.Fd())); err == nil {
				defer func() { _ = rawState.Restore() }()
			}
		}
	}

	// Open PTY pair before modifying terminal mouse modes so OpenError falls back cleanly.
	master, slave, err := openPTY(rows, cols, xpixel, ypixel)
	if err != nil {
		return 0, &OpenError{Err: err}
	}
	defer func() { _ = master.Close() }()

	loopCtx, cancelLoop := context.WithCancel(ctx)
	defer cancelLoop()

	// Single stdin reader goroutine shared across optional DSR probe, main loop, and modal.
	stdinCh := make(chan []byte, 32)
	go func() {
		defer close(stdinCh)
		var buf [4096]byte
		for {
			n, rerr := realStdin.Read(buf[:])
			if n > 0 {
				cp := make([]byte, n)
				copy(cp, buf[:n])
				select {
				case stdinCh <- cp:
				case <-loopCtx.Done():
					return
				}
			}
			if rerr != nil {
				return
			}
		}
	}()

	initialRow := 1
	var preStartBytes []byte
	if !opts.SkipDSR {
		initialRow, preStartBytes = queryInitialCursorRow(realStdout, stdinCh, dsrQueryTimeout)
	}

	// Start child process as direct child attached to slave PTY, inheriting full env (proxies, Keychain, etc.).
	cmd := exec.CommandContext(ctx, opts.AgyBin, opts.Args...)
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.SysProcAttr = childSysProcAttr()
	cmd.Env = append(cleanEnv(os.Environ()),
		"AGY_HUD_PTY_ACTIVE=1",
		"AGY_HUD_WRAP_ID="+wrapID,
	)

	if err := cmd.Start(); err != nil {
		_ = slave.Close()
		return 1, fmt.Errorf("ptywrap: start %s: %w", opts.AgyBin, err)
	}
	_ = slave.Close()

	// Remove ephemeral hitmap file when this supervisor exits.
	defer func() { _ = os.Remove(core.PtyHitmapPath(wrapID)) }()

	tracker := NewOutputTracker(int(rows))
	tracker.SetTermSize(int(rows), int(cols))
	tracker.SetCursorRow(initialRow)

	actionDeps := opts.ActionDeps
	actionDeps.DisableSIGWINCH = true
	if actionDeps.TTYOut == nil {
		actionDeps.TTYOut = realStdout
	}

	s := &supervisor{
		opts:         opts,
		wrapID:       wrapID,
		realStdin:    realStdin,
		realStdout:   realStdout,
		master:       master,
		tracker:      tracker,
		actionDeps:   actionDeps,
		loopCtx:      loopCtx,
		rows:         rows,
		cols:         cols,
		xpixel:       xpixel,
		ypixel:       ypixel,
		childPID:     cmd.Process.Pid,
		ptyOutNotify: make(chan struct{}, 1),
	}

	// Enable SGR 1003+1006 tracking on realStdout (hover underlines + clicks; dynamically yields on wheel).
	s.writeRealStdout([]byte(SeqEnableClickMouse))
	defer func() {
		// Ensure modal cleanup finishes before turning off mouse mode and restoring raw mode.
		s.modalWG.Wait()
		s.outMu.Lock()
		s.stopScrollResumeTimerLocked()
		s.mouseSuspended = false
		s.tracker.SetMouseSuspended(false)
		s.clearHoverStateLocked()
		if !s.stdoutClosed {
			s.flushFrameLocked(true)
			if s.tracker.InSyncOutput() {
				_, _ = s.realStdout.Write([]byte(SeqSyncEnd))
			}
			_, _ = s.realStdout.Write([]byte(SeqDisableClickMouse))
			s.stdoutClosed = true
		} else {
			s.stopFrameTimerLocked()
		}
		s.outMu.Unlock()
	}()

	// Forward any bytes typed by the user during the 25ms DSR probe straight into the child.
	if len(preStartBytes) > 0 {
		_, _ = master.Write(preStartBytes)
	}

	// Stream child PTY output -> OutputTracker -> DEC 2026 frame coalescer -> realStdout (or modalBuf while modal is open).
	ptyReaderDone := make(chan struct{})
	go func() {
		defer close(ptyReaderDone)
		defer s.flushPendingFrame()
		var buf [ptyReadBufSize]byte
		for {
			n, rerr := master.Read(buf[:])
			if n > 0 {
				s.handlePTYOutput(buf[:n])
			}
			if rerr != nil {
				return
			}
		}
	}()

	// Wait for child process exit in a goroutine.
	waitErrCh := make(chan error, 1)
	go func() {
		waitErrCh <- cmd.Wait()
	}()

	resizeCh := term.WatchResize(loopCtx)
	router := NewInputRouter()

	var escTimer *time.Timer
	var escTimerCh <-chan time.Time
	stopEscTimer := func() {
		if escTimer != nil {
			if !escTimer.Stop() {
				select {
				case <-escTimer.C:
				default:
				}
			}
			escTimerCh = nil
		}
	}
	defer stopEscTimer()

	var waitErr error
loop:
	for {
		select {
		case waitErr = <-waitErrCh:
			break loop

		case _, ok := <-resizeCh:
			if !ok {
				resizeCh = nil
				continue
			}
			s.handleResize()

		case chunk, ok := <-stdinCh:
			if !ok {
				stdinCh = nil
				stopEscTimer()
				if router.HasPending() {
					s.handleActions(router.FlushPending(), router, stopEscTimer)
				}
				continue
			}
			if s.forwardToModalIfActive(chunk) {
				continue
			}
			stopEscTimer()
			acts := router.Feed(chunk)
			s.handleActions(acts, router, stopEscTimer)
			if router.HasPending() && !s.isModalActive() {
				if escTimer == nil {
					escTimer = time.NewTimer(escFlushTimeout)
				} else {
					escTimer.Reset(escFlushTimeout)
				}
				escTimerCh = escTimer.C
			}

		case <-escTimerCh:
			escTimerCh = nil
			if !s.isModalActive() && router.HasPending() {
				s.handleActions(router.FlushPending(), router, stopEscTimer)
			}
		}
	}

	// Mark child exited, cancel modal/nudge/resize watchers, and wait for clean output drain.
	s.mu.Lock()
	s.childExited = true
	s.mu.Unlock()
	cancelLoop()

	// Wait briefly for remaining PTY bytes to drain after child exits.
	select {
	case <-ptyReaderDone:
	case <-time.After(ptyDrainTimeout):
	}

	// Wait for modal goroutines BEFORE nudgeWG because modal close may invoke nudgePTYRefresh().
	s.modalWG.Wait()
	s.nudgeWG.Wait()

	if waitErr == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		return exitErr.ExitCode(), nil
	}
	return 1, waitErr
}

func (s *supervisor) writeRealStdout(b []byte) {
	if len(b) == 0 {
		return
	}
	s.outMu.Lock()
	if !s.stdoutClosed {
		_, _ = s.realStdout.Write(b)
	}
	s.outMu.Unlock()
}

func (s *supervisor) handlePTYOutput(chunk []byte) {
	if len(chunk) == 0 {
		return
	}
	s.ptyOutSeq.Add(1)
	if s.ptyOutNotify != nil {
		select {
		case s.ptyOutNotify <- struct{}{}:
		default:
		}
	}
	s.outMu.Lock()
	defer s.outMu.Unlock()

	if s.stdoutClosed {
		s.stopFrameTimerLocked()
		s.frameBuf = s.frameBuf[:0]
		s.frameSawErase = false
		s.frameInSync = false
		s.frameStartedAt = time.Time{}
		return
	}
	s.mu.Lock()
	if s.modalActive {
		s.appendModalBufLocked(chunk)
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()

	prevInSync := s.tracker.InSyncOutput()
	cleaned, sawEraseOrJump, inSync := s.tracker.ProcessWithMeta(chunk)
	s.lastChildOutputAt = time.Now()
	s.clearHoverStateLocked()
	if s.mouseSuspended && !s.tracker.MouseSuspended() {
		s.mouseSuspended = false
		s.stopScrollResumeTimerLocked()
	}
	if len(cleaned) == 0 {
		return
	}

	now := time.Now()
	wasInSync := s.frameInSync || prevInSync

	// Case A: Child opened DEC mode 2026 (?2026h) and /dev/ptmx split the frame before ?2026l arrived.
	// Accumulate into frameBuf until inSync becomes false (or safety cap triggers).
	if inSync {
		// If a prior non-sync Case B frame was buffered before this new explicit ?2026h frame,
		// flush the non-sync frame first so both frames remain cleanly isolated.
		if !wasInSync && len(s.frameBuf) > 0 {
			s.flushFrameLocked(true)
		}
		if len(s.frameBuf) == 0 {
			s.frameStartedAt = now
		}
		s.frameBuf = append(s.frameBuf, cleaned...)
		if sawEraseOrJump {
			s.frameSawErase = true
		}
		s.frameInSync = true

		elapsed := now.Sub(s.frameStartedAt)
		if len(s.frameBuf) >= frameMaxBytes || elapsed >= frameSyncSafetyCap {
			s.flushFrameLocked(false)
			return
		}
		if !wasInSync || s.frameTimer == nil {
			s.scheduleFrameFlushLocked(frameSyncSafetyCap - elapsed)
		}
		return
	}

	// Explicit ?2026h ... ?2026l frame (or post-safety-cap closing chunk) just completed ->
	// flush immediately in ONE atomic realStdout.Write without double-wrapping!
	if wasInSync {
		s.frameBuf = append(s.frameBuf, cleaned...)
		if sawEraseOrJump {
			s.frameSawErase = true
		}
		s.frameInSync = false
		s.flushFrameLocked(false)
		return
	}

	// Case C: Small non-erase chunk with no frame buffered -> flush immediately (0ms delay, no ?2026h wrapper)
	// so single-keystroke typing echo has zero latency.
	if !sawEraseOrJump && len(chunk) < 1024 && len(s.frameBuf) == 0 {
		_, _ = s.realStdout.Write(cleaned)
		return
	}

	// Case B: Coalesce back-to-back PTY chunks arriving within 1.2ms (hard 6ms max-age cap so
	// streaming stays 160+ FPS), wrapping erase/jump redraws atomically in DEC 2026 on flush.
	if len(s.frameBuf) == 0 {
		s.frameStartedAt = now
	}
	s.frameBuf = append(s.frameBuf, cleaned...)
	if sawEraseOrJump {
		s.frameSawErase = true
	}

	age := now.Sub(s.frameStartedAt)
	if len(s.frameBuf) >= frameMaxBytes || age >= frameMaxAge {
		s.flushFrameLocked(true)
		return
	}
	delay := frameCoalesceWindow
	if rem := frameMaxAge - age; rem < delay {
		delay = rem
	}
	s.scheduleFrameFlushLocked(delay)
}

func (s *supervisor) scheduleFrameFlushLocked(d time.Duration) {
	if s.frameTimer != nil {
		s.frameTimer.Stop()
		s.frameTimer = nil
	}
	s.frameTimerGen++
	gen := s.frameTimerGen
	if d < 0 {
		d = 0
	}
	s.frameTimer = time.AfterFunc(d, func() {
		s.flushFrameByTimer(gen)
	})
}

func (s *supervisor) stopFrameTimerLocked() {
	s.frameTimerGen++
	if s.frameTimer != nil {
		s.frameTimer.Stop()
		s.frameTimer = nil
	}
}

func (s *supervisor) flushFrameByTimer(gen uint64) {
	s.outMu.Lock()
	defer s.outMu.Unlock()
	if gen != s.frameTimerGen || s.stdoutClosed {
		return
	}
	s.mu.Lock()
	modalActive := s.modalActive
	s.mu.Unlock()
	if modalActive {
		s.stopFrameTimerLocked()
		return
	}
	s.flushFrameLocked(true)
}

func (s *supervisor) flushPendingFrame() {
	s.outMu.Lock()
	defer s.outMu.Unlock()
	s.mu.Lock()
	modalActive := s.modalActive
	s.mu.Unlock()
	if modalActive || s.stdoutClosed {
		s.stopFrameTimerLocked()
		return
	}
	s.flushFrameLocked(true)
}

func (s *supervisor) flushFrameLocked(allowWrap bool) {
	s.stopFrameTimerLocked()
	if len(s.frameBuf) == 0 {
		s.frameSawErase = false
		s.frameInSync = false
		s.frameStartedAt = time.Time{}
		return
	}

	if !s.stdoutClosed {
		shouldWrap := allowWrap &&
			s.frameSawErase &&
			!s.frameInSync &&
			!bytes.Contains(s.frameBuf, []byte(SeqSyncBegin)) &&
			!bytes.Contains(s.frameBuf, []byte(SeqSyncEnd)) &&
			syncOutputAllowed()
		if shouldWrap {
			s.writeBuf = append(s.writeBuf[:0], SeqSyncBegin...)
			s.writeBuf = append(s.writeBuf, s.frameBuf...)
			s.writeBuf = append(s.writeBuf, SeqSyncEnd...)
			_, _ = s.realStdout.Write(s.writeBuf)
		} else {
			_, _ = s.realStdout.Write(s.frameBuf)
		}
	}

	s.frameBuf = s.frameBuf[:0]
	if cap(s.frameBuf) > frameMaxBytes*2 {
		s.frameBuf = nil
	}
	if cap(s.writeBuf) > frameMaxBytes*2 {
		s.writeBuf = nil
	}
	s.frameSawErase = false
	s.frameInSync = false
	s.frameStartedAt = time.Time{}
}

func syncOutputAllowed() bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") {
		return false
	}
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	return true
}

func (s *supervisor) appendModalBufLocked(chunk []byte) {
	if len(chunk) >= maxModalBufBytes {
		s.modalBuf = append(s.modalBuf[:0], chunk[len(chunk)-maxModalBufBytes:]...)
		return
	}
	s.modalBuf = append(s.modalBuf, chunk...)
	if len(s.modalBuf) > maxModalBufBytes {
		excess := len(s.modalBuf) - maxModalBufBytes
		copy(s.modalBuf, s.modalBuf[excess:])
		s.modalBuf = s.modalBuf[:maxModalBufBytes]
	}
}

func (s *supervisor) handleResize() {
	rows, cols, xp, yp, ok := queryCurrentTTYSize(s.realStdout, s.realStdin)
	if !ok {
		return
	}
	s.mu.Lock()
	s.rows = rows
	s.cols = cols
	s.xpixel = xp
	s.ypixel = yp
	exited := s.childExited
	s.mu.Unlock()

	s.outMu.Lock()
	s.clearHoverStateLocked()
	s.outMu.Unlock()

	s.tracker.SetTermSize(int(rows), int(cols))
	if !exited {
		_ = setPTYSize(s.master.Fd(), rows, cols, xp, yp)
	}
}

func (s *supervisor) isModalActive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.modalActive
}

func (s *supervisor) forwardToModalIfActive(chunk []byte) bool {
	s.mu.Lock()
	if !s.modalActive || s.modalInCh == nil {
		s.mu.Unlock()
		return false
	}
	ch := s.modalInCh
	s.mu.Unlock()

	cp := cloneBytes(chunk)
	select {
	case ch <- cp:
	default:
		// Drop if modal consumer buffer is full so main event loop never deadlocks.
	}
	return true
}

func (s *supervisor) handleActions(acts []InputAction, router *InputRouter, stopEscTimer func()) {
	for i, act := range acts {
		// If an earlier action in this same read batch opened the modal, forward
		// remaining bytes straight into the modal input stream instead of the child PTY.
		if s.isModalActive() {
			var rem []byte
			for _, nextAct := range acts[i:] {
				switch nextAct.Kind {
				case ActionPassThrough:
					rem = append(rem, nextAct.Data...)
				case ActionBracketedPaste:
					rem = append(rem, nextAct.Data...)
				case ActionMouse:
					rem = append(rem, nextAct.Mouse.Raw...)
				case ActionOpenModal:
					rem = append(rem, 0x1b, 'h')
				case ActionOpenMediaModal:
					rem = append(rem, 0x1b, 'i')
				}
			}
			if len(rem) > 0 {
				s.forwardToModalIfActive(rem)
			}
			return
		}

		switch act.Kind {
		case ActionPassThrough:
			s.resumeMouseImmediate()
			if len(act.Data) == 0 {
				continue
			}
			if s.handlePassThroughIntercept(act.Data) {
				continue
			}
			_, _ = s.master.Write(act.Data)

		case ActionBracketedPaste:
			s.resumeMouseImmediate()
			if s.handleBracketedPaste(act) {
				continue
			}
			if len(act.Data) > 0 {
				_, _ = s.master.Write(act.Data)
			}

		case ActionOpenModal:
			s.resumeMouseImmediate()
			router.ResetPending()
			stopEscTimer()
			sessionID := s.resolveCurrentSessionID("")
			s.openModal(sessionID, 0)

		case ActionOpenMediaModal:
			s.resumeMouseImmediate()
			router.ResetPending()
			stopEscTimer()
			sessionID := s.resolveCurrentSessionID("")
			if s.opts.RunMediaViewerModal != nil {
				s.openMediaViewerModal(sessionID, "")
			} else {
				s.openModal(sessionID, 3)
			}

		case ActionMouse:
			s.handleMouseEvent(act.Mouse, router, stopEscTimer)
		}
	}
}

func (s *supervisor) handleMouseEvent(ev MouseEvent, router *InputRouter, stopEscTimer func()) {
	hitmap := s.loadHitmap()
	_, topRow, _ := s.tracker.HudAnchor()

	s.mu.Lock()
	termRows := int(s.rows)
	s.mu.Unlock()

	inHud, hit, resolvedTopRow := hitTestWithScreenRow(hitmap, topRow, termRows, s.tracker, ev.Col, ev.Row)
	isWheel := (ev.Button & 64) != 0
	if isWheel {
		if s.tracker.AltScreen() || s.tracker.AgyMouseActive() {
			// Child's alt-screen / mouse-aware TUI (e.g. /swarm board) handles its own wheel events.
			if len(ev.Raw) > 0 {
				_, _ = s.master.Write(ev.Raw)
			}
		} else {
			// Inline normal-screen mode: dynamically yield mouse tracking so Ghostty / terminal
			// handles two-finger trackpad swipes & inertial momentum natively at 120Hz!
			s.suspendMouseForNativeScroll(hitmap)
		}
		return
	}

	isMotion := (ev.Button & 32) != 0
	if isMotion {
		s.handleHoverMotion(hitmap, inHud, hit, resolvedTopRow)
		if !inHud {
			if s.tracker.Mouse1003Active() && len(ev.Raw) > 0 {
				_, _ = s.master.Write(ev.Raw)
			}
		}
		return
	}

	if !inHud {
		// Outside HUD area: forward ONLY when child explicitly enabled mouse mode; otherwise swallow.
		if s.tracker.AgyMouseActive() && len(ev.Raw) > 0 {
			_, _ = s.master.Write(ev.Raw)
		}
		return
	}

	// Inside HUD area: always swallow mouse events from the child PTY.
	if !ev.Press || hit == nil {
		return
	}

	uri := hit.ActionURI
	if (ev.Button&3) == 2 && strings.TrimSpace(hit.RightURI) != "" {
		uri = hit.RightURI
	}
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return
	}

	if isDash, dashSession, dashTab := parseDashboardOpenURI(uri); isDash {
		if s.opts.RunDashboardModalWithTab != nil || s.opts.RunDashboardModal != nil {
			router.ResetPending()
			stopEscTimer()
			sessionID := s.resolveCurrentSessionID(dashSession)
			s.openModal(sessionID, dashTab)
			return
		}
	}

	if isViewer, viewSession, targetID := parseMediaViewerOpenURI(uri); isViewer && s.opts.RunMediaViewerModal != nil {
		router.ResetPending()
		stopEscTimer()
		sessionID := s.resolveCurrentSessionID(viewSession)
		s.openMediaViewerModal(sessionID, targetID)
		return
	}

	_, _ = actions.NewDispatcher(s.actionDeps).Dispatch(uri)
	s.nudgePTYRefresh()
}

func (s *supervisor) scrollSuspendTTL() time.Duration {
	if s.opts.ScrollSuspendTTL > 0 {
		return s.opts.ScrollSuspendTTL
	}
	return defaultScrollSuspendTTL
}

func (s *supervisor) hoverQuietGuard() time.Duration {
	if s.opts.HoverQuietGuard < 0 {
		return 0
	}
	if s.opts.HoverQuietGuard > 0 {
		return s.opts.HoverQuietGuard
	}
	return defaultHoverQuietGuard
}

func (s *supervisor) clearHoverStateLocked() {
	s.hoveredID = ""
	s.hoveredRelY = 0
	s.hoveredTopRow = 0
}

func (s *supervisor) clearActiveHoverLocked(hitmap *core.PtyHitmap) {
	if s.hoveredID == "" {
		return
	}
	oldRelY := s.hoveredRelY
	oldAbsRow := s.hoveredTopRow + oldRelY
	s.clearHoverStateLocked()

	if s.stdoutClosed || s.tracker.AltScreen() || s.tracker.InSyncOutput() {
		return
	}
	if hitmap == nil || len(hitmap.StyledLines) == 0 || len(hitmap.StyledLines) != len(hitmap.PlainLines) {
		return
	}
	if oldRelY < 0 || oldRelY >= len(hitmap.StyledLines) || oldAbsRow < 1 {
		return
	}
	if !s.tracker.RowMatchesPlainLine(oldAbsRow, hitmap.PlainLines[oldRelY]) {
		return
	}
	var frame strings.Builder
	if syncOutputAllowed() {
		frame.WriteString(SeqSyncBegin)
	}
	frame.WriteString("\x1b7")
	fmt.Fprintf(&frame, "\x1b[%d;1H\x1b[2K", oldAbsRow)
	frame.WriteString(hitmap.StyledLines[oldRelY])
	frame.WriteString("\x1b8")
	if syncOutputAllowed() {
		frame.WriteString(SeqSyncEnd)
	}
	_, _ = s.realStdout.Write([]byte(frame.String()))
}

func (s *supervisor) suspendMouseForNativeScroll(hitmap *core.PtyHitmap) {
	s.outMu.Lock()
	defer s.outMu.Unlock()
	if s.stdoutClosed {
		return
	}
	s.mu.Lock()
	blocked := s.modalActive || s.childExited
	s.mu.Unlock()
	if blocked {
		return
	}
	s.flushFrameLocked(true)
	s.clearActiveHoverLocked(hitmap)

	s.mouseSuspended = true
	s.tracker.SetMouseSuspended(true)
	_, _ = s.realStdout.Write([]byte(SeqDisableClickMouse))
	s.armScrollResumeTimerLocked()
}

func (s *supervisor) armScrollResumeTimerLocked() {
	if s.scrollResumeTimer != nil {
		s.scrollResumeTimer.Stop()
		s.scrollResumeTimer = nil
	}
	s.scrollResumeGen++
	gen := s.scrollResumeGen
	ttl := s.scrollSuspendTTL()
	s.scrollResumeTimer = time.AfterFunc(ttl, func() {
		s.resumeMouseByTimer(gen)
	})
}

func (s *supervisor) stopScrollResumeTimerLocked() {
	s.scrollResumeGen++
	if s.scrollResumeTimer != nil {
		s.scrollResumeTimer.Stop()
		s.scrollResumeTimer = nil
	}
}

func (s *supervisor) resumeMouseByTimer(gen uint64) {
	s.outMu.Lock()
	defer s.outMu.Unlock()
	if gen != s.scrollResumeGen || s.stdoutClosed || !s.mouseSuspended {
		return
	}
	s.mu.Lock()
	blocked := s.modalActive || s.childExited
	s.mu.Unlock()
	if blocked {
		s.stopScrollResumeTimerLocked()
		return
	}
	s.stopScrollResumeTimerLocked()
	s.mouseSuspended = false
	s.tracker.SetMouseSuspended(false)
	if !s.tracker.AgyMouseActive() {
		_, _ = s.realStdout.Write([]byte(SeqEnableClickMouse))
	}
}

func (s *supervisor) resumeMouseImmediate() {
	s.outMu.Lock()
	defer s.outMu.Unlock()
	if !s.mouseSuspended && s.scrollResumeTimer == nil {
		return
	}
	s.stopScrollResumeTimerLocked()
	wasSuspended := s.mouseSuspended
	s.mouseSuspended = false
	s.tracker.SetMouseSuspended(false)
	if !wasSuspended || s.stdoutClosed {
		return
	}
	s.mu.Lock()
	blocked := s.modalActive || s.childExited
	s.mu.Unlock()
	if !blocked && !s.tracker.AgyMouseActive() {
		_, _ = s.realStdout.Write([]byte(SeqEnableClickMouse))
	}
}

func (s *supervisor) handleHoverMotion(hitmap *core.PtyHitmap, inHud bool, hit *core.Rect, resolvedTopRow int) {
	newID := ""
	newRelY := 0
	newX := 0
	newW := 0
	if inHud && hit != nil && strings.TrimSpace(hit.ActionURI) != "" {
		newID = hit.ID
		newRelY = hit.Y
		newX = hit.X
		newW = hit.W
	}

	s.outMu.Lock()
	defer s.outMu.Unlock()

	if newID == s.hoveredID {
		return
	}
	if s.mouseSuspended || s.stdoutClosed || s.tracker.AltScreen() || s.tracker.InSyncOutput() || len(s.frameBuf) > 0 {
		return
	}
	s.mu.Lock()
	blocked := s.modalActive || s.childExited
	s.mu.Unlock()
	if blocked {
		return
	}
	quietGuard := s.hoverQuietGuard()
	if quietGuard > 0 && !s.lastChildOutputAt.IsZero() && time.Since(s.lastChildOutputAt) < quietGuard {
		return
	}
	if hitmap == nil || len(hitmap.StyledLines) == 0 || len(hitmap.StyledLines) != len(hitmap.PlainLines) {
		return
	}

	oldHadHover := s.hoveredID != ""
	oldRelY := s.hoveredRelY
	oldAbsRow := s.hoveredTopRow + oldRelY
	newAbsRow := resolvedTopRow + newRelY

	paintNew := false
	if newID != "" && newRelY >= 0 && newRelY < len(hitmap.StyledLines) && newAbsRow >= 1 {
		if s.tracker.RowMatchesPlainLine(newAbsRow, hitmap.PlainLines[newRelY]) {
			paintNew = true
		}
	}

	restoreOld := false
	if oldHadHover && (!paintNew || oldAbsRow != newAbsRow) && oldRelY >= 0 && oldRelY < len(hitmap.StyledLines) && oldAbsRow >= 1 {
		if s.tracker.RowMatchesPlainLine(oldAbsRow, hitmap.PlainLines[oldRelY]) {
			restoreOld = true
		}
	}

	if !restoreOld && !paintNew {
		if newID == "" {
			s.clearHoverStateLocked()
		}
		return
	}

	var frame strings.Builder
	if syncOutputAllowed() {
		frame.WriteString(SeqSyncBegin)
	}
	frame.WriteString("\x1b7")
	if restoreOld {
		fmt.Fprintf(&frame, "\x1b[%d;1H\x1b[2K", oldAbsRow)
		frame.WriteString(hitmap.StyledLines[oldRelY])
	}
	if paintNew {
		fmt.Fprintf(&frame, "\x1b[%d;1H\x1b[2K", newAbsRow)
		frame.WriteString(term.UnderlineCellSpan(hitmap.StyledLines[newRelY], newX, newW))
	}
	frame.WriteString("\x1b8")
	if syncOutputAllowed() {
		frame.WriteString(SeqSyncEnd)
	}
	_, _ = s.realStdout.Write([]byte(frame.String()))

	if paintNew {
		s.hoveredID = newID
		s.hoveredRelY = newRelY
		s.hoveredTopRow = resolvedTopRow
	} else {
		s.clearHoverStateLocked()
	}
}

func (s *supervisor) openModal(sessionID string, initialTab int) {
	if s.opts.RunDashboardModalWithTab == nil && s.opts.RunDashboardModal == nil {
		// Graceful fallback when no modal callback is wired: dispatch dashboard/open via actions.
		uri := "agy-hud://dashboard/open"
		if initialTab >= 1 && initialTab <= 4 {
			uri += "/" + strconv.Itoa(initialTab)
		}
		if sessionID != "" {
			uri += "?s=" + url.QueryEscape(sessionID)
		}
		_, _ = actions.NewDispatcher(s.actionDeps).Dispatch(uri)
		s.nudgePTYRefresh()
		return
	}

	s.openModalWithRunner(func(ctx context.Context, in io.Reader, out io.Writer) error {
		if s.opts.RunDashboardModalWithTab != nil {
			return s.opts.RunDashboardModalWithTab(ctx, sessionID, initialTab, in, out)
		}
		return s.opts.RunDashboardModal(ctx, sessionID, in, out)
	})
}

func (s *supervisor) openMediaViewerModal(sessionID string, targetID string) {
	if s.opts.RunMediaViewerModal == nil {
		s.openModal(sessionID, 3)
		return
	}
	s.openModalWithRunner(func(ctx context.Context, in io.Reader, out io.Writer) error {
		return s.opts.RunMediaViewerModal(ctx, sessionID, targetID, in, out)
	})
}

func (s *supervisor) openModalWithRunner(runFn func(ctx context.Context, in io.Reader, out io.Writer) error) {
	if runFn == nil {
		return
	}

	s.outMu.Lock()
	s.mu.Lock()
	if s.modalActive || s.childExited {
		s.mu.Unlock()
		s.outMu.Unlock()
		return
	}
	modalInCh := make(chan []byte, 64)
	s.modalActive = true
	s.modalInCh = modalInCh
	s.modalBuf = s.modalBuf[:0]
	s.mu.Unlock()
	s.stopScrollResumeTimerLocked()
	s.mouseSuspended = false
	s.tracker.SetMouseSuspended(false)
	s.clearHoverStateLocked()
	// Flush any pending coalesced PTY frame before yielding realStdout to the modal runner.
	if !s.stdoutClosed {
		s.flushFrameLocked(true)
		if s.tracker.InSyncOutput() {
			_, _ = s.realStdout.Write([]byte(SeqSyncEnd))
		}
	} else {
		s.stopFrameTimerLocked()
	}
	s.outMu.Unlock()

	modalInR, modalInW := io.Pipe()
	modalClosed := make(chan struct{})

	// Pump buffered stdin chunks into modalInW without ever blocking the main supervisor loop.
	go func() {
		defer func() { _ = modalInW.Close() }()
		for {
			select {
			case <-modalClosed:
				return
			case b := <-modalInCh:
				if _, err := modalInW.Write(b); err != nil {
					return
				}
			}
		}
	}()

	s.modalWG.Add(1)
	go func() {
		defer s.modalWG.Done()

		// Barrier: wait for any in-flight realStdout.Write from ptyReader to finish before modal paints.
		s.outMu.Lock()
		s.outMu.Unlock()

		_ = runFn(s.loopCtx, modalInR, s.realStdout)

		// Unblock pump goroutine and close pipe cleanly.
		_ = modalInR.Close()
		close(modalClosed)

		// Atomically drain buffered PTY output, exit modal mode, flush to realStdout,
		// and re-assert click reporting while holding outMu so no bytes reorder or interleave.
		s.outMu.Lock()
		s.stopScrollResumeTimerLocked()
		s.mouseSuspended = false
		s.tracker.SetMouseSuspended(false)
		s.clearHoverStateLocked()
		s.mu.Lock()
		buffered := append([]byte(nil), s.modalBuf...)
		s.modalBuf = s.modalBuf[:0]
		s.modalActive = false
		s.modalInCh = nil
		exited := s.childExited
		s.mu.Unlock()

		if !s.stdoutClosed {
			if len(buffered) > 0 {
				prevInSync := s.tracker.InSyncOutput()
				cleaned, sawErase, inSync := s.tracker.ProcessWithMeta(buffered)
				if len(cleaned) > 0 {
					if sawErase && !prevInSync && !inSync &&
						!bytes.Contains(cleaned, []byte(SeqSyncBegin)) &&
						!bytes.Contains(cleaned, []byte(SeqSyncEnd)) &&
						syncOutputAllowed() {
						s.writeBuf = append(s.writeBuf[:0], SeqSyncBegin...)
						s.writeBuf = append(s.writeBuf, cleaned...)
						s.writeBuf = append(s.writeBuf, SeqSyncEnd...)
						_, _ = s.realStdout.Write(s.writeBuf)
					} else {
						_, _ = s.realStdout.Write(cleaned)
					}
				}
			}
			if !exited && !s.tracker.AgyMouseActive() {
				_, _ = s.realStdout.Write([]byte(SeqEnableClickMouse))
			}
		}
		s.outMu.Unlock()

		if !exited {
			s.nudgePTYRefresh()
		}
	}()
}

func (s *supervisor) nudgePTYRefresh() {
	s.nudgeMu.Lock()
	if s.nudgePending {
		s.nudgeDirty = true
		s.nudgeMu.Unlock()
		return
	}
	s.nudgePending = true
	s.nudgeDirty = false
	s.nudgeMu.Unlock()

	s.nudgeWG.Add(1)
	go func() {
		defer s.nudgeWG.Done()
		for {
			s.mu.Lock()
			exited := s.childExited
			pid := s.childPID
			s.mu.Unlock()
			if exited || pid <= 1 {
				s.nudgeMu.Lock()
				s.nudgePending = false
				s.nudgeDirty = false
				s.nudgeMu.Unlock()
				return
			}

			// Signal SIGWINCH with PTY winsize 100% unchanged (never resize cols-1!).
			signalChildWinch(pid)

			timer := time.NewTimer(nudgeCoalesceDelay)
			select {
			case <-timer.C:
			case <-s.loopCtx.Done():
				timer.Stop()
				s.nudgeMu.Lock()
				s.nudgePending = false
				s.nudgeDirty = false
				s.nudgeMu.Unlock()
				return
			}

			s.nudgeMu.Lock()
			if !s.nudgeDirty {
				s.nudgePending = false
				s.nudgeMu.Unlock()
				return
			}
			s.nudgeDirty = false
			s.nudgeMu.Unlock()
		}
	}()
}

func (s *supervisor) loadHitmap() *core.PtyHitmap {
	var hm core.PtyHitmap
	if err := core.ReadJSONSafe(core.PtyHitmapPath(s.wrapID), &hm); err != nil {
		return nil
	}
	return &hm
}

func (s *supervisor) resolveCurrentSessionID(explicit string) string {
	if id := strings.TrimSpace(explicit); id != "" {
		return core.SanitizeID(id)
	}
	var ephemeralHitmapID string
	if hm := s.loadHitmap(); hm != nil {
		if id := strings.TrimSpace(hm.SessionID); id != "" {
			clean := core.SanitizeID(id)
			if !core.IsEphemeralSessionID(clean) {
				return clean
			}
			ephemeralHitmapID = clean
		}
	}
	if ptr, ok := core.ReadJSONOptional(core.WrapSessionPointerPath(s.wrapID), core.LatestSessionPointer{}); ok {
		if id := strings.TrimSpace(ptr.ConversationID); id != "" {
			clean := core.SanitizeID(id)
			if !core.IsEphemeralSessionID(clean) {
				return clean
			}
		}
		if id := strings.TrimSpace(ptr.SessionID); id != "" {
			clean := core.SanitizeID(id)
			if !core.IsEphemeralSessionID(clean) {
				return clean
			}
		}
	}
	if ephemeralHitmapID != "" && ephemeralHitmapID != "default" {
		return ephemeralHitmapID
	}
	return "pending-" + core.SanitizeID(s.wrapID)
}

func (s *supervisor) submitPasteSettle() time.Duration {
	if s.opts.SubmitPasteSettle > 0 {
		return s.opts.SubmitPasteSettle
	}
	return defaultSubmitPasteSettle
}

func (s *supervisor) submitPasteTimeout() time.Duration {
	if s.opts.SubmitPasteTimeout > 0 {
		return s.opts.SubmitPasteTimeout
	}
	return defaultSubmitPasteTimeout
}

func (s *supervisor) canInterceptPromptInput() bool {
	if s.isModalActive() {
		return false
	}
	if s.tracker != nil && s.tracker.AltScreen() {
		return false
	}
	return true
}

func (s *supervisor) isVimNormalMode(sessionID string) bool {
	if strings.TrimSpace(sessionID) == "" {
		return false
	}
	var snap core.HudSnapshot
	if err := core.ReadJSONSafe(core.SnapshotCachePath(sessionID), &snap); err != nil {
		return false
	}
	return snap.Status != nil && snap.Status.Vim != nil &&
		strings.EqualFold(strings.TrimSpace(snap.Status.Vim.Mode), "NORMAL")
}

func (s *supervisor) handleBracketedPaste(act InputAction) bool {
	if !s.canInterceptPromptInput() {
		return false
	}
	if len(bytes.TrimSpace(act.Payload)) == 0 {
		if s.opts.StageClipboardPaste == nil {
			return false
		}
		sessionID := s.resolveCurrentSessionID("")
		item, err := s.opts.StageClipboardPaste(sessionID)
		if err == nil && item != nil {
			s.nudgePTYRefresh()
			return true
		}
		return false
	}
	if s.opts.StageFilePaste != nil {
		if paths := parsePastedImagePaths(act.Payload); len(paths) > 0 {
			sessionID := s.resolveCurrentSessionID("")
			staged := 0
			for _, p := range paths {
				if item, err := s.opts.StageFilePaste(sessionID, p); err == nil && item != nil {
					staged++
				}
			}
			if staged > 0 {
				s.nudgePTYRefresh()
				return true
			}
		}
	}
	if s.opts.StageClipboardFilePaste != nil {
		trimmed := strings.TrimSpace(string(act.Payload))
		if trimmed != "" && !strings.ContainsAny(trimmed, "/\\\n\r") && isRasterImageExt(trimmed) {
			sessionID := s.resolveCurrentSessionID("")
			if item, err := s.opts.StageClipboardFilePaste(sessionID, trimmed); err == nil && item != nil {
				s.nudgePTYRefresh()
				return true
			}
		}
	}
	return false
}

func (s *supervisor) handlePassThroughIntercept(data []byte) bool {
	if !s.canInterceptPromptInput() {
		return false
	}

	// 1. Clipboard image paste shortcuts (legacy Ctrl+V / Alt+V and Kitty CSI u / modifyOtherKeys).
	if s.opts.StageClipboardPaste != nil {
		isPaste, isCtrlOnly, pressOnly, releaseOnly, pressAndRelease := matchClipboardPasteInput(data)
		if isPaste {
			if releaseOnly {
				if s.swallowPasteRelease {
					s.swallowPasteRelease = false
					return true
				}
				return false
			}
			if pressOnly || pressAndRelease {
				sessionID := s.resolveCurrentSessionID("")
				if isCtrlOnly && s.isVimNormalMode(sessionID) {
					s.swallowPasteRelease = false
					return false
				}
				item, err := s.opts.StageClipboardPaste(sessionID)
				if err == nil && item != nil {
					s.swallowPasteRelease = pressOnly
					s.nudgePTYRefresh()
					return true
				}
				s.swallowPasteRelease = false
				return false
			}
		}
	}

	// 2. Unmodified Enter (\r, \n, or Kitty/modifyOtherKeys unmodified Enter — never Shift/Alt/Ctrl/Super+Enter
	//    or key-release): archive pre-submission staged images and inject each path sequentially as its own
	//    native bracketed paste BEFORE forwarding the exact Enter sequence.
	if s.opts.ConsumeStagedForSubmit != nil {
		if enterStart, _, ok := findUnmodifiedEnterSpan(data); ok {
			sessionID := s.resolveCurrentSessionID("")
			paths, err := s.opts.ConsumeStagedForSubmit(sessionID)
			if err != nil || len(paths) == 0 {
				return false
			}
			if enterStart > 0 {
				_, _ = s.master.Write(data[:enterStart])
			}
			for _, p := range paths {
				if s.ptyOutNotify != nil {
					select {
					case <-s.ptyOutNotify:
					default:
					}
				}
				seqBefore := s.ptyOutSeq.Load()
				pasteSeq := bracketedPasteStart + p + bracketedPasteEnd
				_, _ = s.master.Write([]byte(pasteSeq))
				s.waitForPasteAttach(seqBefore)
			}
			_, _ = s.master.Write(data[enterStart:])
			s.nudgePTYRefresh()
			return true
		}
	}

	return false
}

func (s *supervisor) waitForPasteAttach(seqBefore uint64) {
	timeout := s.submitPasteTimeout()
	settle := s.submitPasteSettle()
	if settle > timeout {
		settle = timeout
	}

	deadline := time.NewTimer(timeout)
	defer deadline.Stop()

	var ctxDone <-chan struct{}
	if s.loopCtx != nil {
		ctxDone = s.loopCtx.Done()
	}

	sawOutput := s.ptyOutSeq.Load() > seqBefore
	for !sawOutput {
		select {
		case <-ctxDone:
			return
		case <-deadline.C:
			return
		case <-s.ptyOutNotify:
			if s.ptyOutSeq.Load() > seqBefore {
				sawOutput = true
			}
		}
	}

	if settle <= 0 {
		return
	}
	settleTimer := time.NewTimer(settle)
	defer settleTimer.Stop()
	select {
	case <-ctxDone:
	case <-deadline.C:
	case <-settleTimer.C:
	}
}

func isClipboardPasteEnhancedKey(k decodedEnhancedKey) (isPaste bool, isCtrlOnly bool) {
	if !k.matchesASCII('v') {
		return false, false
	}
	switch k.modBits {
	case 4: // Ctrl+V
		return true, true
	case 5, 8, 9, 2, 3: // Ctrl+Shift+V, Super/Cmd+V, Super/Cmd+Shift+V, Alt+V, Alt+Shift+V
		return true, false
	default:
		return false, false
	}
}

func matchClipboardPasteInput(data []byte) (isPaste bool, isCtrlOnly bool, pressOnly bool, releaseOnly bool, pressAndRelease bool) {
	if len(data) == 1 && data[0] == 0x16 {
		return true, true, true, false, false
	}
	if len(data) == 2 && data[0] == 0x1b && (data[1] == 'v' || data[1] == 'V') {
		return true, false, true, false, false
	}
	if len(data) < 4 || data[0] != 0x1b || data[1] != '[' {
		return false, false, false, false, false
	}
	c1, inc1 := scanGenericCSI(data)
	if inc1 || c1 <= 0 {
		return false, false, false, false, false
	}
	k1, ok1 := decodeEnhancedKeySeq(data[:c1])
	if !ok1 {
		return false, false, false, false, false
	}
	paste1, ctrlOnly1 := isClipboardPasteEnhancedKey(k1)
	if !paste1 {
		return false, false, false, false, false
	}
	if c1 == len(data) {
		if k1.eventType == 3 {
			return true, ctrlOnly1, false, true, false
		}
		return true, ctrlOnly1, true, false, false
	}
	if k1.eventType == 3 {
		return false, false, false, false, false
	}
	rem := data[c1:]
	if len(rem) < 4 || rem[0] != 0x1b || rem[1] != '[' {
		return false, false, false, false, false
	}
	c2, inc2 := scanGenericCSI(rem)
	if inc2 || c2 != len(rem) {
		return false, false, false, false, false
	}
	k2, ok2 := decodeEnhancedKeySeq(rem)
	if !ok2 || k2.eventType != 3 {
		return false, false, false, false, false
	}
	if paste2, _ := isClipboardPasteEnhancedKey(k2); !paste2 {
		return false, false, false, false, false
	}
	return true, ctrlOnly1, false, false, true
}

// findUnmodifiedEnterSpan returns the [start, end) byte span of the first unmodified Enter
// (raw '\r'/'\n', Kitty CSI u unmodified Enter/Keypad Enter press/repeat, or modifyOtherKeys
// unmodified Enter) in data, skipping Alt+Enter (\x1b\r / \x1b\n), modified Enter CSI sequences
// (Shift/Alt/Ctrl/Super+Enter), and Enter key-release (:3u).
func findUnmodifiedEnterSpan(data []byte) (start, end int, ok bool) {
	for i := 0; i < len(data); {
		if data[i] == 0x1b {
			if i+1 < len(data) && (data[i+1] == '\r' || data[i+1] == '\n') {
				i += 2
				continue
			}
			if i+1 < len(data) && data[i+1] == '[' {
				consumed, incomplete := scanGenericCSI(data[i:])
				if !incomplete && consumed > 0 {
					seq := data[i : i+consumed]
					if k, decOK := decodeEnhancedKeySeq(seq); decOK &&
						(k.codepoint == 13 || k.codepoint == 10 || k.codepoint == 57414) &&
						k.modBits == 0 && k.eventType != 3 {
						return i, i + consumed, true
					}
					i += consumed
					continue
				}
			}
			i++
			continue
		}
		if data[i] == '\r' || data[i] == '\n' {
			return i, i + 1, true
		}
		i++
	}
	return -1, -1, false
}

// findUnmodifiedEnterIndex returns the start index of the first unmodified Enter in data,
// or -1 if none is present.
func findUnmodifiedEnterIndex(data []byte) int {
	start, _, ok := findUnmodifiedEnterSpan(data)
	if !ok {
		return -1
	}
	return start
}

// parsePastedImagePaths parses bracketed-paste text into local raster image file paths.
// Every token (max 8) must resolve via os.Stat to an existing regular raster image file
// (.png, .jpg, .jpeg, .gif, .webp); otherwise nil is returned so normal text/code pastes
// pass through untouched.
func parsePastedImagePaths(payload []byte) []string {
	trimmed := strings.TrimSpace(string(payload))
	if trimmed == "" {
		return nil
	}

	if toks, ok := splitShellPasteTokens(trimmed); ok && len(toks) > 0 && len(toks) <= maxPastedImagePaths {
		if resolved := resolveAllRasterImagePaths(toks); len(resolved) > 0 {
			return resolved
		}
	}

	rawLines := strings.Split(strings.ReplaceAll(trimmed, "\r\n", "\n"), "\n")
	lineToks := make([]string, 0, len(rawLines))
	for _, ln := range rawLines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if len(ln) >= 2 && ((ln[0] == '\'' && ln[len(ln)-1] == '\'') || (ln[0] == '"' && ln[len(ln)-1] == '"')) {
			ln = ln[1 : len(ln)-1]
		}
		lineToks = append(lineToks, ln)
		if len(lineToks) > maxPastedImagePaths {
			return nil
		}
	}
	if len(lineToks) > 0 {
		if resolved := resolveAllRasterImagePaths(lineToks); len(resolved) > 0 {
			return resolved
		}
	}
	return nil
}

func resolveAllRasterImagePaths(tokens []string) []string {
	if len(tokens) == 0 || len(tokens) > maxPastedImagePaths {
		return nil
	}
	out := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			return nil
		}
		if strings.HasPrefix(strings.ToLower(tok), "file://") {
			if u, err := url.Parse(tok); err == nil && u.Scheme == "file" && u.Path != "" &&
				(u.Host == "" || strings.EqualFold(u.Host, "localhost")) {
				tok = u.Path
			}
		}
		clean := filepath.Clean(core.ExpandHome(tok))
		if !isRasterImageExt(clean) {
			return nil
		}
		info, err := os.Stat(clean)
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		out = append(out, clean)
	}
	return out
}

func isRasterImageExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	default:
		return false
	}
}

func splitShellPasteTokens(s string) ([]string, bool) {
	var tokens []string
	var cur strings.Builder
	inToken := false
	var quote byte

	for i := 0; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if quote == '\'' {
				if ch == '\'' {
					quote = 0
					continue
				}
				cur.WriteByte(ch)
				continue
			}
			if ch == '"' {
				quote = 0
				continue
			}
			if ch == '\\' && i+1 < len(s) {
				next := s[i+1]
				if next == '"' || next == '\\' || next == '$' || next == '`' {
					cur.WriteByte(next)
					i++
					continue
				}
			}
			cur.WriteByte(ch)
			continue
		}

		switch ch {
		case ' ', '\t', '\r', '\n':
			if inToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				inToken = false
				if len(tokens) > maxPastedImagePaths {
					return nil, false
				}
			}
		case '\'', '"':
			quote = ch
			inToken = true
		case '\\':
			if i+1 >= len(s) {
				return nil, false
			}
			i++
			cur.WriteByte(s[i])
			inToken = true
		default:
			cur.WriteByte(ch)
			inToken = true
		}
	}
	if quote != 0 {
		return nil, false
	}
	if inToken {
		tokens = append(tokens, cur.String())
		if len(tokens) > maxPastedImagePaths {
			return nil, false
		}
	}
	return tokens, true
}

func detectInitialTTYSize(stdout io.Writer, stdin io.Reader) (rows, cols, xpixel, ypixel uint16) {
	if r, c, xp, yp, ok := queryCurrentTTYSize(stdout, stdin); ok {
		return r, c, xp, yp
	}
	return 24, 120, 0, 0
}

func queryCurrentTTYSize(stdout io.Writer, stdin io.Reader) (rows, cols, xpixel, ypixel uint16, ok bool) {
	if f, isFile := stdout.(*os.File); isFile {
		if r, c, xp, yp, err := getTTYSize(f.Fd()); err == nil && r > 0 && c > 0 {
			return r, c, xp, yp, true
		}
	}
	if f, isFile := stdin.(*os.File); isFile {
		if r, c, xp, yp, err := getTTYSize(f.Fd()); err == nil && r > 0 && c > 0 {
			return r, c, xp, yp, true
		}
	}
	return 0, 0, 0, 0, false
}

func queryInitialCursorRow(stdout io.Writer, stdinCh <-chan []byte, timeout time.Duration) (row int, leftover []byte) {
	_, _ = io.WriteString(stdout, "\x1b[6n")

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	var buf []byte
	for {
		select {
		case chunk, ok := <-stdinCh:
			if !ok {
				return 1, buf
			}
			buf = append(buf, chunk...)
			if r, cleaned, found := extractDSRRow(buf); found {
				return r, cleaned
			}
			if len(buf) > 512 {
				return 1, buf
			}
		case <-timer.C:
			return 1, buf
		}
	}
}

// extractDSRRow searches buf for a Cursor Position Report (\x1b[<row>;<col>R),
// returning the 1-based row and buf with ONLY the DSR response removed.
func extractDSRRow(buf []byte) (row int, cleaned []byte, found bool) {
	for i := 0; i+4 < len(buf); i++ {
		if buf[i] != 0x1b || buf[i+1] != '[' {
			continue
		}
		j := i + 2
		for j < len(buf) && buf[j] >= '0' && buf[j] <= '9' {
			j++
		}
		if j == i+2 || j >= len(buf) || buf[j] != ';' {
			continue
		}
		rowStr := string(buf[i+2 : j])
		colStart := j + 1
		k := colStart
		for k < len(buf) && buf[k] >= '0' && buf[k] <= '9' {
			k++
		}
		if k == colStart || k >= len(buf) || buf[k] != 'R' {
			continue
		}
		r, err := strconv.Atoi(rowStr)
		if err != nil || r < 1 {
			continue
		}
		out := make([]byte, 0, len(buf)-(k+1-i))
		out = append(out, buf[:i]...)
		out = append(out, buf[k+1:]...)
		return r, out, true
	}
	return 0, buf, false
}

func parseMediaViewerOpenURI(rawURI string) (ok bool, sessionID string, targetID string) {
	u, err := url.Parse(strings.TrimSpace(rawURI))
	if err != nil || !strings.EqualFold(u.Scheme, core.ActionScheme) {
		return false, "", ""
	}
	q := u.Query()
	sid := strings.TrimSpace(q.Get("s"))
	if sid == "" {
		sid = strings.TrimSpace(q.Get("session"))
	}

	rawPath := u.RawPath
	useUnescape := rawPath != ""
	if !useUnescape {
		rawPath = u.Path
	}
	route := strings.Trim(u.Host+rawPath, "/")
	parts := strings.Split(route, "/")
	if len(parts) < 2 {
		return false, "", ""
	}
	decodeTarget := func(segs []string) string {
		if len(segs) == 0 {
			return ""
		}
		joined := strings.Join(segs, "/")
		if useUnescape {
			if unesc, uerr := url.PathUnescape(joined); uerr == nil {
				joined = unesc
			}
		}
		return strings.TrimSpace(joined)
	}

	switch parts[0] {
	case "media":
		switch parts[1] {
		case "viewer", "view", "preview":
			tid := decodeTarget(parts[2:])
			if tid == "" {
				tid = strings.TrimSpace(q.Get("id"))
				if tid == "" {
					tid = strings.TrimSpace(q.Get("item"))
				}
			}
			return true, sid, tid
		}
	case "clip":
		if parts[1] == "preview" {
			return true, sid, "clipboard"
		}
	}
	return false, "", ""
}

func parseDashboardOpenURI(rawURI string) (isDashboardOpen bool, sessionID string, initialTab int) {
	u, err := url.Parse(strings.TrimSpace(rawURI))
	if err != nil || !strings.EqualFold(u.Scheme, core.ActionScheme) {
		return false, "", 0
	}
	route := strings.Trim(u.Host+u.Path, "/")
	parts := strings.Split(route, "/")
	if len(parts) == 0 || parts[0] != "dashboard" {
		return false, "", 0
	}
	if len(parts) > 1 && parts[1] != "" && parts[1] != "open" {
		return false, "", 0
	}
	q := u.Query()
	sid := strings.TrimSpace(q.Get("s"))
	if sid == "" {
		sid = strings.TrimSpace(q.Get("session"))
	}
	rawTab := ""
	if len(parts) > 2 {
		rawTab = strings.TrimSpace(parts[2])
	}
	if rawTab == "" {
		rawTab = strings.TrimSpace(q.Get("tab"))
	}
	return true, sid, actions.ParseDashboardTab(rawTab)
}

func cleanEnv(environ []string) []string {
	out := make([]string, 0, len(environ)+2)
	for _, kv := range environ {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch k {
		case "AGY_HUD_PTY_ACTIVE", "AGY_HUD_WRAP_ID", "AGY_HUD_DOCK_ACTIVE":
			continue
		}
		out = append(out, kv)
	}
	return out
}
