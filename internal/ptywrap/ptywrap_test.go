package ptywrap

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/actions"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/dashboard"
	"github.com/redpeak5421/antigravity-hud/internal/media"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

func TestOutputTrackerHudMarkerOneByteChunksAndCursorTracking(t *testing.T) {
	tr := NewOutputTracker(24)
	tr.SetCursorRow(20)

	type markerRec struct {
		sid   string
		top   int
		lines int
	}
	var gotMarkers []markerRec
	tr.OnHudMarker = func(sessionID string, topRow, lineCount int) {
		gotMarkers = append(gotMarkers, markerRec{sid: sessionID, top: topRow, lines: lineCount})
	}

	// Stream normal OSC window title + SGR + UTF-8 Chinese + BEL-terminated HUD marker + ST-terminated HUD marker
	// 1 byte at a time across every boundary!
	stream := "\x1b]0;Ghostty Title\x07" +
		"你好世界🚀\n" + // row 20 -> 21
		"\x1b[1;36mLine2\x1b[0m\n" + // row 21 -> 22
		"\x1b]7777;hud;conv-1;2\x07" + // anchored at row 22
		"HUD-LINE-1\n" + // row 22 -> 23
		"HUD-LINE-2\n" + // row 23 -> 24
		"SCROLL-1\n" // row 24 stays 24, primary screen scrolls -> hudTopRow 22 -> 21

	var out bytes.Buffer
	for i := 0; i < len(stream); i++ {
		chunk := tr.Process([]byte{stream[i]})
		out.Write(chunk)
	}

	gotOut := out.String()
	if strings.Contains(gotOut, "7777;hud;") || strings.Contains(gotOut, "\x1b]7777;") {
		t.Fatalf("HUD marker leaked into cleaned stdout: %q", gotOut)
	}
	for _, want := range []string{"\x1b]0;Ghostty Title\x07", "你好世界🚀", "\x1b[1;36mLine2\x1b[0m", "HUD-LINE-1", "HUD-LINE-2"} {
		if !strings.Contains(gotOut, want) {
			t.Fatalf("cleaned output missing %q; got %q", want, gotOut)
		}
	}
	if len(gotMarkers) != 1 || gotMarkers[0] != (markerRec{sid: "conv-1", top: 22, lines: 2}) {
		t.Fatalf("unexpected markers: %+v", gotMarkers)
	}
	sid, topRow, lineCount := tr.HudAnchor()
	if sid != "conv-1" || topRow != 21 || lineCount != 2 {
		t.Fatalf("after 1 primary scroll expected anchor (conv-1, 21, 2), got (%q, %d, %d)", sid, topRow, lineCount)
	}
	if tr.CurRow() != 24 {
		t.Fatalf("expected CurRow=24, got %d", tr.CurRow())
	}

	// Test CSI A/B/H/d/s/u and ESC 7/8 and scroll clamping
	tr.Process([]byte("\x1b[5A")) // 24 -> 19
	if tr.CurRow() != 19 {
		t.Fatalf("after CSI 5A expected row 19, got %d", tr.CurRow())
	}
	tr.Process([]byte("\x1b[2B")) // 19 -> 21
	if tr.CurRow() != 21 {
		t.Fatalf("after CSI 2B expected row 21, got %d", tr.CurRow())
	}
	tr.Process([]byte("\x1b7\x1b[3;10H")) // save 21, jump to 3
	if tr.CurRow() != 3 {
		t.Fatalf("after CSI 3;10H expected row 3, got %d", tr.CurRow())
	}
	tr.Process([]byte("\x1b8")) // restore 21
	if tr.CurRow() != 21 {
		t.Fatalf("after ESC 8 expected row 21, got %d", tr.CurRow())
	}

	// Test ST-terminated HUD marker (\x1b\\) at row 10 inside alt-screen (scroll at bottom must NOT shift hudTopRow!)
	stOut := tr.Process([]byte("\x1b[?1049h\x1b[10;1H\x1b]7777;hud;conv-alt;3\x1b\\ALT-HUD\x1b[24;1H\n\n"))
	if strings.Contains(string(stOut), "7777;hud;") {
		t.Fatalf("ST-terminated HUD marker leaked: %q", string(stOut))
	}
	if !tr.AltScreen() {
		t.Fatalf("expected AltScreen=true")
	}
	sid, topRow, lineCount = tr.HudAnchor()
	if sid != "conv-alt" || topRow != 10 || lineCount != 3 {
		t.Fatalf("alt-screen anchor expected (conv-alt, 10, 3), got (%q, %d, %d)", sid, topRow, lineCount)
	}
	tr.Process([]byte("\x1b[?1049l"))
	if tr.AltScreen() || tr.CurRow() != 21 {
		t.Fatalf("after ?1049l expected AltScreen=false CurRow=21, got alt=%v row=%d", tr.AltScreen(), tr.CurRow())
	}
}

func TestOutputTrackerMouseModesAndReassert(t *testing.T) {
	tr := NewOutputTracker(24)

	// Child enables ?1002h -> AgyMouseActive becomes true, no re-assertion appended.
	out1 := string(tr.Process([]byte("\x1b[?1002h")))
	if !tr.AgyMouseActive() {
		t.Fatalf("expected AgyMouseActive=true after ?1002h")
	}
	if strings.Contains(out1, SeqEnableClickMouse) {
		t.Fatalf("should not re-assert click mouse while ?1002h is enabled: %q", out1)
	}

	// Child disables ?1002l -> AgyMouseActive becomes false, SeqEnableClickMouse appended!
	out2 := string(tr.Process([]byte("\x1b[?1002l")))
	if tr.AgyMouseActive() {
		t.Fatalf("expected AgyMouseActive=false after ?1002l")
	}
	if !strings.HasSuffix(out2, SeqEnableClickMouse) {
		t.Fatalf("expected %q re-asserted after ?1002l, got %q", SeqEnableClickMouse, out2)
	}

	// Stacked modes: ?1000h + ?1003h -> disabling only ?1003l keeps AgyMouseActive=true until ?1000l arrives.
	tr.Process([]byte("\x1b[?1000h\x1b[?1003h"))
	outMid := string(tr.Process([]byte("\x1b[?1003l")))
	if !tr.AgyMouseActive() || strings.Contains(outMid, SeqEnableClickMouse) {
		t.Fatalf("expected ?1000h still active after ?1003l, active=%v out=%q", tr.AgyMouseActive(), outMid)
	}
	outEnd := string(tr.Process([]byte("\x1b[?1000l")))
	if tr.AgyMouseActive() || !strings.HasSuffix(outEnd, SeqEnableClickMouse) {
		t.Fatalf("expected re-assert after final ?1000l, active=%v out=%q", tr.AgyMouseActive(), outEnd)
	}
}

func TestInputRouterParsingEscFlushAndHitTest(t *testing.T) {
	r := NewInputRouter()

	// 1. Instant UTF-8 Chinese + ASCII passthrough (zero pending).
	acts := r.Feed([]byte("hello 你好世界"))
	if r.HasPending() || len(acts) != 1 || acts[0].Kind != ActionPassThrough || string(acts[0].Data) != "hello 你好世界" {
		t.Fatalf("unexpected UTF-8 passthrough: pending=%v acts=%+v", r.HasPending(), acts)
	}

	// 2. Bracketed paste emits ActionBracketedPaste (Data + Payload); trailing Arrow + Shift+Tab pass through immediately.
	pasteRaw := "\x1b[200~line1\n中文\x1b[201~"
	paste := pasteRaw + "\x1b[A\x1b[Z"
	acts = r.Feed([]byte(paste))
	if r.HasPending() || len(acts) != 2 ||
		acts[0].Kind != ActionBracketedPaste || string(acts[0].Data) != pasteRaw || string(acts[0].Payload) != "line1\n中文" ||
		acts[1].Kind != ActionPassThrough || string(acts[1].Data) != "\x1b[A\x1b[Z" {
		t.Fatalf("unexpected paste/CSI routing: pending=%v acts=%+v", r.HasPending(), acts)
	}

	// 2b. Streaming 1-byte bracketed paste with mid-paste FlushPending() must NOT break active paste!
	splitPaste := "\x1b[200~chunked\x1b[201~"
	var collected []InputAction
	for i := 0; i < len(splitPaste); i++ {
		collected = append(collected, r.Feed([]byte{splitPaste[i]})...)
		if i >= len(bracketedPasteStart) && i < len(splitPaste)-1 {
			if fl := r.FlushPending(); len(fl) != 0 {
				t.Fatalf("FlushPending broke active bracketed paste at idx=%d: %+v", i, fl)
			}
		}
	}
	if len(collected) != 1 || collected[0].Kind != ActionBracketedPaste ||
		string(collected[0].Data) != splitPaste || string(collected[0].Payload) != "chunked" {
		t.Fatalf("1-byte chunked bracketed paste failed: %+v", collected)
	}

	// 2c. Giant paste > maxBracketedPasteBytes (64 KiB) overflows safely into streaming ActionPassThrough
	//     and exits paste mode cleanly on \x1b[201~ so trailing Alt+h still triggers ActionOpenModal!
	bigBody := bytes.Repeat([]byte("A"), maxBracketedPasteBytes+1024)
	bigStream := make([]byte, 0, len(bracketedPasteStart)+len(bigBody)+len(bracketedPasteEnd)+2)
	bigStream = append(bigStream, bracketedPasteStart...)
	bigStream = append(bigStream, bigBody...)
	bigStream = append(bigStream, bracketedPasteEnd...)
	bigStream = append(bigStream, 0x1b, 'h')
	var bigPass bytes.Buffer
	sawModalAfterBig := false
	for off := 0; off < len(bigStream); off += 4096 {
		end := off + 4096
		if end > len(bigStream) {
			end = len(bigStream)
		}
		for _, a := range r.Feed(bigStream[off:end]) {
			switch a.Kind {
			case ActionPassThrough:
				bigPass.Write(a.Data)
			case ActionOpenModal:
				sawModalAfterBig = true
			case ActionBracketedPaste:
				t.Fatalf("giant >64KiB paste should overflow to ActionPassThrough, not ActionBracketedPaste")
			}
		}
	}
	wantBigRaw := string(bracketedPasteStart) + string(bigBody) + string(bracketedPasteEnd)
	if bigPass.String() != wantBigRaw || !sawModalAfterBig {
		t.Fatalf("giant paste overflow mismatch: gotLen=%d wantLen=%d sawModal=%v", bigPass.Len(), len(wantBigRaw), sawModalAfterBig)
	}

	// 3. Lone bare ESC is held in pending and flushed verbatim by FlushPending().
	acts = r.Feed([]byte{0x1b})
	if len(acts) != 0 || !r.HasPending() {
		t.Fatalf("expected bare ESC buffered in pending, got acts=%+v pending=%v", acts, r.HasPending())
	}
	flushed := r.FlushPending()
	if r.HasPending() || len(flushed) != 1 || flushed[0].Kind != ActionPassThrough || !bytes.Equal(flushed[0].Data, []byte{0x1b}) {
		t.Fatalf("unexpected FlushPending result: %+v", flushed)
	}

	// 4. Alt+h (both atomic and split across chunks) triggers ActionOpenModal, Alt+i triggers ActionOpenMediaModal!
	acts = r.Feed([]byte("\x1bh"))
	if len(acts) != 1 || acts[0].Kind != ActionOpenModal {
		t.Fatalf("expected ActionOpenModal for \\x1bh, got %+v", acts)
	}
	_ = r.Feed([]byte{0x1b})
	acts = r.Feed([]byte{'h'})
	if len(acts) != 1 || acts[0].Kind != ActionOpenModal {
		t.Fatalf("expected ActionOpenModal for split \\x1b + h, got %+v", acts)
	}
	acts = r.Feed([]byte("\x1bi"))
	if len(acts) != 1 || acts[0].Kind != ActionOpenMediaModal {
		t.Fatalf("expected ActionOpenMediaModal for \\x1bi, got %+v", acts)
	}
	_ = r.Feed([]byte{0x1b})
	acts = r.Feed([]byte{'i'})
	if len(acts) != 1 || acts[0].Kind != ActionOpenMediaModal {
		t.Fatalf("expected ActionOpenMediaModal for split \\x1b + i, got %+v", acts)
	}
	if ok, sid, tab := parseDashboardOpenURI("agy-hud://dashboard/open/media?s=conv-m"); !ok || sid != "conv-m" || tab != 3 {
		t.Fatalf("parseDashboardOpenURI(media) = (%v, %q, %d), want (true, conv-m, 3)", ok, sid, tab)
	}
	if ok, sid, tab := parseDashboardOpenURI("agy-hud://dashboard/open?tab=studio&s=conv-s"); !ok || sid != "conv-s" || tab != 4 {
		t.Fatalf("parseDashboardOpenURI(?tab=studio) = (%v, %q, %d), want (true, conv-s, 4)", ok, sid, tab)
	}

	// 5. SGR mouse press/release (including chunk-split SGR).
	_ = r.Feed([]byte("\x1b[<0;1"))
	if !r.HasPending() {
		t.Fatalf("expected incomplete SGR held in pending")
	}
	acts = r.Feed([]byte("5;23M\x1b[<0;15;23m"))
	if r.HasPending() || len(acts) != 2 {
		t.Fatalf("expected 2 SGR mouse actions, got pending=%v acts=%+v", r.HasPending(), acts)
	}
	if acts[0].Kind != ActionMouse || !acts[0].Mouse.Press || acts[0].Mouse.Button != 0 || acts[0].Mouse.Col != 15 || acts[0].Mouse.Row != 23 {
		t.Fatalf("unexpected SGR press: %+v", acts[0])
	}
	if acts[1].Kind != ActionMouse || acts[1].Mouse.Press || acts[1].Mouse.Col != 15 || acts[1].Mouse.Row != 23 {
		t.Fatalf("unexpected SGR release: %+v", acts[1])
	}

	// 6. Classic 6-byte X10 mouse press & release (split across chunks).
	x10Press := []byte{0x1b, '[', 'M', 32 + 0, 32 + 15, 32 + 23}
	x10Rel := []byte{0x1b, '[', 'M', 32 + 3, 32 + 15, 32 + 23}
	_ = r.Feed(x10Press[:4])
	acts = r.Feed(append(x10Press[4:], x10Rel...))
	if r.HasPending() || len(acts) != 2 {
		t.Fatalf("expected 2 X10 mouse actions, got pending=%v acts=%+v", r.HasPending(), acts)
	}
	if !acts[0].Mouse.Press || acts[0].Mouse.Button != 0 || acts[0].Mouse.Col != 15 || acts[0].Mouse.Row != 23 {
		t.Fatalf("unexpected X10 press: %+v", acts[0].Mouse)
	}
	if acts[1].Mouse.Press || acts[1].Mouse.Button != 3 || acts[1].Mouse.Col != 15 || acts[1].Mouse.Row != 23 {
		t.Fatalf("unexpected X10 release: %+v", acts[1].Mouse)
	}

	// 7. HitTest against PtyHitmap with smallest-area rect preference and bottom-row fallback.
	hm := &core.PtyHitmap{
		SessionID: "conv-hit",
		Width:     120,
		LineCount: 2,
		Rects: []core.Rect{
			{X: 0, Y: 0, W: 20, H: 1, ID: "pill.quota", ActionURI: "agy-hud://drawer/toggle/quota?s=conv-hit"},
			{X: 12, Y: 0, W: 5, H: 1, ID: "ctrl.preset", ActionURI: "agy-hud://preset/next?s=conv-hit"},
			{X: 30, Y: 1, W: 4, H: 1, ID: "ctrl.dashboard", ActionURI: "agy-hud://dashboard/open?s=conv-hit"},
		},
	}

	// Click on overlapping smaller rect (col1=14 -> relX=13, row1=23 -> relY=0) picks ctrl.preset!
	inHud, hit := HitTest(hm, 23, 24, 14, 23)
	if !inHud || hit == nil || hit.ID != "ctrl.preset" {
		t.Fatalf("expected smallest-area hit ctrl.preset, got inHud=%v hit=%+v", inHud, hit)
	}
	// Click on row 24 col 31 -> relX=30, relY=1 -> ctrl.dashboard!
	inHud, hit = HitTest(hm, 0, 24, 31, 24) // topRow=0 falls back to 24-2+1=23
	if !inHud || hit == nil || hit.ID != "ctrl.dashboard" {
		t.Fatalf("expected fallback hit ctrl.dashboard, got inHud=%v hit=%+v", inHud, hit)
	}
	// Click on HUD row empty space -> inHud=true, hit=nil (swallowed)
	inHud, hit = HitTest(hm, 23, 24, 80, 23)
	if !inHud || hit != nil {
		t.Fatalf("expected inHud=true hit=nil on empty HUD cell, got inHud=%v hit=%+v", inHud, hit)
	}
	// Click above HUD -> inHud=false, hit=nil
	inHud, hit = HitTest(hm, 23, 24, 5, 10)
	if inHud || hit != nil {
		t.Fatalf("expected inHud=false above HUD, got inHud=%v hit=%+v", inHud, hit)
	}
}

func TestExtractDSRRowPreservesTypedBytes(t *testing.T) {
	row, cleaned, found := extractDSRRow([]byte("ab\x1b[17;42Rcd"))
	if !found || row != 17 || string(cleaned) != "abcd" {
		t.Fatalf("extractDSRRow = (%d, %q, %v), want (17, \"abcd\", true)", row, string(cleaned), found)
	}
	row, cleaned, found = extractDSRRow([]byte("hello"))
	if found || row != 0 || string(cleaned) != "hello" {
		t.Fatalf("extractDSRRow without DSR = (%d, %q, %v)", row, string(cleaned), found)
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func waitForCondition(t *testing.T, timeout time.Duration, desc string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestRealPTYSupervisorE2E(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("real PTY E2E requires darwin or linux")
	}

	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	t.Setenv("AGY_HUD_DATA_DIR", dataDir)
	t.Setenv("PLUGIN_DATA", dataDir)
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:7890")
	t.Setenv("SECURITYSESSIONID", "186a4")

	convID := "conv-pty-e2e"
	wrapID := "wrap-e2e-test"

	// Seed PtyHitmap with clickable preset, quota drawer, and dashboard modal rects on row 0 (mapped to row 23).
	hmPath := core.PtyHitmapPath(wrapID)
	hm := core.PtyHitmap{
		SessionID: convID,
		WrapID:    wrapID,
		Width:     120,
		LineCount: 2,
		Rects: []core.Rect{
			{X: 0, Y: 0, W: 10, H: 1, ID: "ctrl.preset", ActionURI: "agy-hud://preset/next?s=" + convID},
			{X: 12, Y: 0, W: 12, H: 1, ID: "pill.quota", ActionURI: "agy-hud://drawer/toggle/quota?s=" + convID},
			{X: 26, Y: 0, W: 6, H: 1, ID: "ctrl.dashboard", ActionURI: "agy-hud://dashboard/open?s=" + convID},
		},
		UpdatedAt: time.Now().UTC(),
	}
	if err := core.WriteJSONCompactAtomic(hmPath, hm); err != nil {
		t.Fatalf("write hitmap: %v", err)
	}

	// Build a deterministic child script that acts like `agy` inside the real PTY.
	triggerFile := filepath.Join(tmpDir, "emit-during-modal")
	childScript := filepath.Join(tmpDir, "fake-agy.sh")
	scriptBody := fmt.Sprintf(`#!/bin/sh
stty -echo raw 2>/dev/null || true
printf 'ENV_CHECK:%%s:%%s:%%s:%%s\r\n' "$HTTP_PROXY" "$SECURITYSESSIONID" "$AGY_HUD_PTY_ACTIVE" "$AGY_HUD_WRAP_ID"
printf '\033[23;1H\033]7777;hud;%s;2\007[Std]       Quota 82%%%%     [dash]\r\nREADY_FOR_INPUT'
(
  while [ ! -f %q ]; do
    sleep 0.02
  done
  printf 'BUFFERED_WHILE_MODAL\r\n'
) &
while IFS= read -r line; do
  clean=$(printf '%%s' "$line" | tr -d '\r')
  case "$clean" in
    EXIT42)
      exit 42
      ;;
    *)
      printf 'CHILD_RX:%%s\r\n' "$clean"
      ;;
  esac
done
`, convID, triggerFile)
	if err := os.WriteFile(childScript, []byte(scriptBody), 0o755); err != nil {
		t.Fatalf("write fake-agy.sh: %v", err)
	}

	inR, inW := io.Pipe()
	defer func() {
		_ = inW.Close()
		_ = inR.Close()
	}()
	outBuf := &syncBuffer{}

	var modalMu sync.Mutex
	modalSessions := []string{}
	modalOpenedCh := make(chan struct{}, 4)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	type runResult struct {
		code int
		err  error
	}
	resCh := make(chan runResult, 1)
	go func() {
		code, err := Run(ctx, Options{
			AgyBin:      "/bin/sh",
			Args:        []string{childScript},
			WrapID:      wrapID,
			Stdin:       inR,
			Stdout:      outBuf,
			Stderr:      io.Discard,
			ActionDeps:  actions.ActionDeps{DisableSIGWINCH: true},
			SkipRawMode: true,
			SkipDSR:     true,
			RunDashboardModal: func(mctx context.Context, sessionID string, in io.Reader, out io.Writer) error {
				modalMu.Lock()
				modalSessions = append(modalSessions, sessionID)
				modalMu.Unlock()
				_, _ = io.WriteString(out, "\x1b[?1049hMODAL_OPEN:"+sessionID)
				select {
				case modalOpenedCh <- struct{}{}:
				default:
				}
				var b [16]byte
				for {
					n, err := in.Read(b[:])
					if n > 0 && bytes.Contains(b[:n], []byte("q")) {
						_, _ = io.WriteString(out, "MODAL_CLOSED\x1b[?1049l")
						return nil
					}
					if err != nil {
						return nil
					}
				}
			},
		})
		resCh <- runResult{code: code, err: err}
	}()

	// 1. Wait for child banner & HUD marker; verify env preserved and marker stripped!
	waitDeadline := time.Now().Add(4 * time.Second)
	for {
		if strings.Contains(outBuf.String(), "READY_FOR_INPUT") {
			break
		}
		select {
		case res := <-resCh:
			t.Fatalf("Run exited early before READY_FOR_INPUT: code=%d err=%v out=%q", res.code, res.err, outBuf.String())
		default:
		}
		if time.Now().After(waitDeadline) {
			t.Fatalf("timed out waiting for READY_FOR_INPUT; out=%q", outBuf.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	initialOut := outBuf.String()
	wantEnv := fmt.Sprintf("ENV_CHECK:http://127.0.0.1:7890:186a4:1:%s", wrapID)
	if !strings.Contains(initialOut, wantEnv) {
		t.Fatalf("child env check failed; missing %q in:\n%q", wantEnv, initialOut)
	}
	if strings.Contains(initialOut, "7777;hud;") {
		t.Fatalf("HUD anchor marker leaked into stdout: %q", initialOut)
	}
	if !strings.Contains(initialOut, SeqEnableClickMouse) {
		t.Fatalf("expected SeqEnableClickMouse in stdout")
	}

	// 2. Simulate SGR click on ctrl.preset (col=3, row=23) -> ActivePreset advances from standard -> full!
	_, _ = io.WriteString(inW, "\x1b[<0;3;23M")
	waitForCondition(t, 3*time.Second, "preset/next state update", func() bool {
		ui, ok := core.ReadJSONOptional(core.SessionStatePath(convID), core.SessionUIState{})
		return ok && ui.ActivePreset == core.PresetFull
	})

	// 3. Simulate SGR click on pill.quota (col=15, row=23) -> OpenDrawer toggles to quota!
	_, _ = io.WriteString(inW, "\x1b[<0;15;23M")
	waitForCondition(t, 3*time.Second, "drawer/toggle/quota state update", func() bool {
		ui, ok := core.ReadJSONOptional(core.SessionStatePath(convID), core.SessionUIState{})
		return ok && ui.OpenDrawer == core.DrawerQuota
	})

	// 4. Outside click while !agyMouseActive must be swallowed; normal UTF-8 Chinese text reaches child!
	_, _ = io.WriteString(inW, "\x1b[<0;5;5M你好世界\n")
	waitForCondition(t, 3*time.Second, "CHILD_RX:你好世界", func() bool {
		return strings.Contains(outBuf.String(), "CHILD_RX:你好世界")
	})
	if strings.Contains(outBuf.String(), "CHILD_RX:\x1b[<") {
		t.Fatalf("mouse escape sequence leaked to child while !agyMouseActive:\n%q", outBuf.String())
	}

	// 5. Bare Esc flushes to child after 8ms!
	_, _ = inW.Write([]byte{0x1b})
	time.Sleep(25 * time.Millisecond)
	_, _ = io.WriteString(inW, "AFTER_ESC\n")
	waitForCondition(t, 3*time.Second, "CHILD_RX with bare ESC", func() bool {
		return strings.Contains(outBuf.String(), "CHILD_RX:\x1bAFTER_ESC")
	})

	// 6. Two lines of child output at bottom row 24 scrolled the HUD bar from row 23 -> 21!
	//    Clicking ctrl.dashboard at its live scrolled row (col=28, row=21) opens the in-process modal
	//    & buffers child output until modal closes!
	_, _ = io.WriteString(inW, "\x1b[<0;28;21M")
	select {
	case <-modalOpenedCh:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for modal to open on dashboard click")
	}

	// Trigger child to emit output while modal is open.
	if err := os.WriteFile(triggerFile, []byte("go"), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(80 * time.Millisecond)
	if strings.Contains(outBuf.String(), "BUFFERED_WHILE_MODAL") {
		t.Fatalf("child output leaked to realStdout while modal was active!")
	}

	// Close modal with 'q' -> buffered output flushes cleanly right after MODAL_CLOSED!
	_, _ = io.WriteString(inW, "q")
	waitForCondition(t, 3*time.Second, "BUFFERED_WHILE_MODAL flush after modal close", func() bool {
		s := outBuf.String()
		idxClosed := strings.Index(s, "MODAL_CLOSED")
		idxBuf := strings.Index(s, "BUFFERED_WHILE_MODAL")
		return idxClosed >= 0 && idxBuf > idxClosed
	})

	// 7. Alt+h also opens the modal directly and closes cleanly on 'q'!
	_, _ = io.WriteString(inW, "\x1bh")
	select {
	case <-modalOpenedCh:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for modal to open on Alt+h")
	}
	_, _ = io.WriteString(inW, "q")
	waitForCondition(t, 3*time.Second, "second modal close", func() bool {
		return strings.Count(outBuf.String(), "MODAL_CLOSED") >= 2
	})

	// 8. Tell child to exit with code 42 -> verify exact exit code propagation & cleanup!
	_, _ = io.WriteString(inW, "EXIT42\n")
	select {
	case res := <-resCh:
		if res.err != nil {
			t.Fatalf("Run returned unexpected error: %v", res.err)
		}
		if res.code != 42 {
			t.Fatalf("expected child exit code 42, got %d", res.code)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for Run to exit")
	}

	if !strings.HasSuffix(outBuf.String(), SeqDisableClickMouse) {
		t.Fatalf("expected stdout to end with SeqDisableClickMouse, tail=%q", outBuf.String()[max(0, len(outBuf.String())-32):])
	}
	if _, statErr := os.Stat(hmPath); !os.IsNotExist(statErr) {
		t.Fatalf("expected temporary PtyHitmapPath %s removed on exit, err=%v", hmPath, statErr)
	}
	modalMu.Lock()
	defer modalMu.Unlock()
	if len(modalSessions) != 2 || modalSessions[0] != convID || modalSessions[1] != convID {
		t.Fatalf("expected 2 modal sessions for %q, got %v", convID, modalSessions)
	}
}

func TestRealPTYOutsideMouseForwardingAndRealDashboardModal(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("real PTY E2E requires darwin or linux")
	}

	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	t.Setenv("AGY_HUD_DATA_DIR", dataDir)
	t.Setenv("PLUGIN_DATA", dataDir)
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("AGY_HUD_COLOR_TIER", "truecolor")
	t.Setenv("NO_COLOR", "")

	convID := "conv-dash-modal"
	wrapID := "wrap-dash-modal"
	hm := core.PtyHitmap{
		SessionID: convID,
		WrapID:    wrapID,
		Width:     100,
		LineCount: 1,
		Rects: []core.Rect{
			{X: 0, Y: 0, W: 8, H: 1, ID: "ctrl.dashboard", ActionURI: "agy-hud://dashboard/open?s=" + convID},
		},
		UpdatedAt: time.Now().UTC(),
	}
	if err := core.WriteJSONCompactAtomic(core.PtyHitmapPath(wrapID), hm); err != nil {
		t.Fatalf("write hitmap: %v", err)
	}

	// Child enables ?1002h so outside mouse events MUST forward verbatim, then disables ?1002l
	// triggering click-mode re-assertion, then waits for EXIT.
	childScript := filepath.Join(tmpDir, "mouse-child.sh")
	scriptBody := fmt.Sprintf(`#!/bin/sh
stty -echo raw 2>/dev/null || true
printf '\033[24;1H\033]7777;hud;%s;1\007[dash]\033[?1002hREADY_MOUSE\r\n'
while IFS= read -r line; do
  clean=$(printf '%%s' "$line" | tr -d '\r')
  case "$clean" in
    DISABLE_MOUSE)
      printf '\033[?1002lMOUSE_OFF_OK\r\n'
      ;;
    EXIT0)
      exit 0
      ;;
    *)
      printf 'RX:%%s\r\n' "$clean"
      ;;
  esac
done
`, convID)
	if err := os.WriteFile(childScript, []byte(scriptBody), 0o755); err != nil {
		t.Fatal(err)
	}

	inR, inW := io.Pipe()
	defer func() {
		_ = inW.Close()
		_ = inR.Close()
	}()
	outBuf := &syncBuffer{}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resCh := make(chan int, 1)
	errCh := make(chan error, 1)
	go func() {
		code, err := Run(ctx, Options{
			AgyBin:      "/bin/sh",
			Args:        []string{childScript},
			WrapID:      wrapID,
			Stdin:       inR,
			Stdout:      outBuf,
			Stderr:      io.Discard,
			ActionDeps:  actions.ActionDeps{DisableSIGWINCH: true},
			SkipRawMode: true,
			SkipDSR:     true,
			RunDashboardModal: func(mctx context.Context, sessionID string, in io.Reader, out io.Writer) error {
				return dashboard.Run(mctx, dashboard.Options{
					SessionID:  sessionID,
					Width:      100,
					Height:     24,
					ActionDeps: actions.ActionDeps{DisableSIGWINCH: true},
					In:         in,
					Out:        out,
				})
			},
		})
		resCh <- code
		errCh <- err
	}()

	waitForCondition(t, 4*time.Second, "READY_MOUSE", func() bool {
		return strings.Contains(outBuf.String(), "READY_MOUSE")
	})

	// 1. Outside click while child enabled ?1002h MUST forward raw SGR sequence to child!
	_, _ = io.WriteString(inW, "\x1b[<0;8;5M\n")
	waitForCondition(t, 3*time.Second, "forwarded outside click", func() bool {
		return strings.Contains(outBuf.String(), "RX:\x1b[<0;8;5M")
	})

	// 2. Ask child to emit ?1002l -> OutputTracker MUST re-assert SeqEnableClickMouse!
	_, _ = io.WriteString(inW, "DISABLE_MOUSE\n")
	waitForCondition(t, 3*time.Second, "MOUSE_OFF_OK with re-asserted click mouse", func() bool {
		s := outBuf.String()
		idx := strings.Index(s, "\x1b[?1002l")
		return idx >= 0 && strings.Contains(s[idx:], SeqEnableClickMouse) && strings.Contains(s, "MOUSE_OFF_OK")
	})

	// 3. Press Alt+h -> launches REAL dashboard.Run in-process on alt-screen with ZERO background SGR!
	_, _ = io.WriteString(inW, "\x1bh")
	waitForCondition(t, 3*time.Second, "real dashboard alt-screen render", func() bool {
		s := outBuf.String()
		return strings.Contains(s, "\x1b[?1049h") && strings.Contains(s, "ANTIGRAVITY HUD COMMAND CENTER")
	})
	// Close real dashboard with 'q' -> exits alt-screen cleanly!
	_, _ = io.WriteString(inW, "q")
	waitForCondition(t, 3*time.Second, "real dashboard alt-screen leave", func() bool {
		return strings.Contains(outBuf.String(), "\x1b[?1049l")
	})

	// Assert ZERO UI background or reverse-video SGR across entire real dashboard modal session!
	gotAll := outBuf.String()
	if strings.Contains(gotAll, "\x1b[48;") || strings.Contains(gotAll, "\x1b[7m") {
		t.Fatalf("real dashboard modal emitted forbidden background/reverse SGR")
	}

	// Exit cleanly.
	_, _ = io.WriteString(inW, "EXIT0\n")
	select {
	case code := <-resCh:
		if err := <-errCh; err != nil || code != 0 {
			t.Fatalf("expected clean exit 0, got code=%d err=%v", code, err)
		}
	case <-time.After(4 * time.Second):
		t.Fatalf("timed out waiting for clean exit")
	}
}

func TestOutputTrackerSentinelOSC8StrippingVirtualScreenAndSGR1006Reassert(t *testing.T) {
	tr := NewOutputTracker(40)
	tr.SetTermSize(40, 150)

	type markerRec struct {
		sid   string
		top   int
		lines int
	}
	var markers []markerRec
	tr.OnHudMarker = func(sessionID string, topRow, lineCount int) {
		markers = append(markers, markerRec{sid: sessionID, top: topRow, lines: lineCount})
	}

	// Stream ultraviolet-style ST-terminated sentinel OSC 8 (both with id=__agyhud and stripped id),
	// real non-sentinel OSC 8 hyperlink, multi-byte UTF-8, cursor moves, erase, and mouse disables
	// 1 byte at a time across every boundary!
	stream := "" +
		"\x1b[2;1H\x1b]8;id=doc;https://example.com/docs\x1b\\Docs中文\x1b]8;;\x1b\\" +
		"\x1b[6;1H\x1b[38;2;56;189;248m\x1b]8;id=__agyhud;http://agyhud.invalid/conv-uv/0/2\x1b\\✦\x1b]8;;\x1b\\ Gemini 4 │ 🔋 82% 3h12m\x1b[6;115H[◈ Std ▾]\x1b[6;125H[≡]" +
		"\x1b[7;1H\x1b]8;;http://agyhud.invalid/conv-uv/1/2\x07$\x1b]8;;\x070.19" +
		"\x1b[?1002l\x1b[?1003l\x1b[?1006l"

	var out bytes.Buffer
	for i := 0; i < len(stream); i++ {
		out.Write(tr.Process([]byte{stream[i]}))
	}

	cleaned := out.String()
	// 1. ZERO sentinel OSC 8 or agyhud.invalid bytes may leak!
	if strings.Contains(cleaned, "agyhud.invalid") || strings.Contains(cleaned, "__agyhud") {
		t.Fatalf("sentinel OSC 8 leaked into realStdout: %q", cleaned)
	}
	// Real non-sentinel OSC 8 hyperlink MUST survive untouched!
	if !strings.Contains(cleaned, "\x1b]8;id=doc;https://example.com/docs\x1b\\Docs中文\x1b]8;;\x1b\\") {
		t.Fatalf("real non-sentinel OSC 8 hyperlink was corrupted: %q", cleaned)
	}
	// After removing the single real OSC 8 link, ZERO \x1b]8; should remain anywhere!
	withoutRealLink := strings.ReplaceAll(cleaned, "\x1b]8;id=doc;https://example.com/docs\x1b\\Docs中文\x1b]8;;\x1b\\", "")
	if strings.Contains(withoutRealLink, "\x1b]8;") {
		t.Fatalf("sentinel OSC 8 open or close leaked into realStdout: %q", withoutRealLink)
	}

	// 2. Both line 0 (at row 6 -> top=6) and line 1 (at row 7 -> 7-1=6) anchor hudTopRow=6!
	if len(markers) != 2 || markers[0] != (markerRec{sid: "conv-uv", top: 6, lines: 2}) || markers[1] != (markerRec{sid: "conv-uv", top: 6, lines: 2}) {
		t.Fatalf("unexpected sentinel markers: %+v", markers)
	}
	sid, topRow, lineCount := tr.HudAnchor()
	if sid != "conv-uv" || topRow != 6 || lineCount != 2 {
		t.Fatalf("HudAnchor = (%q, %d, %d), want (conv-uv, 6, 2)", sid, topRow, lineCount)
	}

	// 3. SeqEnableClickMouse (\x1b[?1003h\x1b[?1006h) MUST be re-asserted AFTER \x1b[?1006l!
	if SeqEnableClickMouse != "\x1b[?1003h\x1b[?1006h" || SeqDisableClickMouse != "\x1b[?9l\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l" {
		t.Fatalf("unexpected click mouse sequences: enable=%q disable=%q", SeqEnableClickMouse, SeqDisableClickMouse)
	}
	idx1006l := strings.LastIndex(cleaned, "\x1b[?1006l")
	if idx1006l < 0 || !strings.Contains(cleaned[idx1006l:], SeqEnableClickMouse) {
		t.Fatalf("expected %q re-asserted after \\x1b[?1006l, got tail=%q", SeqEnableClickMouse, cleaned[max(0, idx1006l):])
	}

	// Also verify ?9l and combined ?1000;1002;1003;1006l re-assert SeqEnableClickMouse.
	if out9 := string(tr.Process([]byte("\x1b[?9l"))); !strings.HasSuffix(out9, SeqEnableClickMouse) {
		t.Fatalf("expected re-assert after ?9l, got %q", out9)
	}
	if outCombo := string(tr.Process([]byte("\x1b[?1000;1002;1003;1006l"))); !strings.HasSuffix(outCombo, SeqEnableClickMouse) {
		t.Fatalf("expected re-assert after combined disable, got %q", outCombo)
	}

	// 4. Verify 2D virtual screen captured multi-byte UTF-8 glyphs & column positions accurately!
	row2 := tr.ScreenRowString(2)
	if row2 != "Docs中文" {
		t.Fatalf("ScreenRowString(2) = %q, want %q", row2, "Docs中文")
	}
	row6 := tr.ScreenRowString(6)
	for _, want := range []string{"✦ Gemini 4", "🔋 82% 3h12m", "[◈ Std ▾]", "[≡]"} {
		if !strings.Contains(row6, want) {
			t.Fatalf("ScreenRowString(6) missing %q: %q", want, row6)
		}
	}
	row7 := tr.ScreenRowString(7)
	if row7 != "$0.19" {
		t.Fatalf("ScreenRowString(7) = %q, want %q", row7, "$0.19")
	}

	// 5. Verify ?1049h / ?1049l saves & restores screen buffer and CSI erase (EL/ED/ECH) work cleanly.
	tr.Process([]byte("\x1b[?1049h\x1b[1;1HALT_SCREEN_TEXT"))
	if tr.ScreenRowString(6) != "" || tr.ScreenRowString(1) != "ALT_SCREEN_TEXT" {
		t.Fatalf("alt screen isolation failed: row1=%q row6=%q", tr.ScreenRowString(1), tr.ScreenRowString(6))
	}
	tr.Process([]byte("\x1b[?1049l"))
	if !strings.Contains(tr.ScreenRowString(6), "[◈ Std ▾]") {
		t.Fatalf("primary screen not restored on ?1049l: row6=%q", tr.ScreenRowString(6))
	}
	tr.Process([]byte("\x1b[2;5H\x1b[0K")) // Erase from col 5 to EOL on row 2 ("Docs中文" -> "Docs")
	if got := tr.ScreenRowString(2); got != "Docs" {
		t.Fatalf("after EL 0 expected %q, got %q", "Docs", got)
	}
}

func TestLayer2OnlyHitTestWithScreenNoOSC8Anchor(t *testing.T) {
	tr := NewOutputTracker(40)
	tr.SetTermSize(40, 150)

	// Draw a stale older HUD in scrollback at Row 2, and the live plain HUD at Row 6
	// with ZERO OSC 8 anchors and ZERO 7777 markers!
	plainHUD := "✦ Gemini 4 Carbon·High │ 📁 antigravity-hud │ 🌿 main* │ 🧠 ████░░░░ 42% │ 🔋 82% 3h12m"
	// Place [◈ Std ▾] at 1-based col 115 (0-based X=114, W=9) and [≡] at 1-based col 125 (0-based X=124, W=3).
	stream := "\x1b[2;1H" + plainHUD + "\x1b[2;115H[◈ Std ▾]\x1b[2;125H[≡]" +
		"\x1b[6;1H" + plainHUD + "\x1b[6;115H[◈ Std ▾]\x1b[6;125H[≡]" +
		"\x1b[20;1HNormal conversation response text"
	cleaned := string(tr.Process([]byte(stream)))
	if strings.Contains(cleaned, "\x1b]8;") || strings.Contains(cleaned, "agyhud.invalid") {
		t.Fatalf("unexpected OSC 8 in plain stream: %q", cleaned)
	}

	// Confirm Layer 1 has NO anchor at all.
	if _, anchorRow, _ := tr.HudAnchor(); anchorRow != 0 {
		t.Fatalf("expected anchorTopRow == 0 for Layer-2-only test, got %d", anchorRow)
	}

	fullPlainLine := tr.ScreenRowString(6)
	hm := &core.PtyHitmap{
		SessionID:  "conv-layer2",
		Width:      150,
		LineCount:  1,
		PlainLines: []string{fullPlainLine},
		Rects: []core.Rect{
			{X: 114, Y: 0, W: 9, H: 1, ID: "ctrl.preset", ActionURI: "agy-hud://preset/next?s=conv-layer2"},
			{X: 124, Y: 0, W: 3, H: 1, ID: "ctrl.dashboard", ActionURI: "agy-hud://dashboard/open?s=conv-layer2"},
		},
	}

	// Bottom-up FindPlainLineTopRow MUST prefer live Row 6 over stale scrollback Row 2!
	if gotTop := tr.FindPlainLineTopRow(hm.PlainLines); gotTop != 6 {
		t.Fatalf("FindPlainLineTopRow = %d, want 6", gotTop)
	}

	// Clicking (col=115, row=6) resolves topRow=6 via Layer 2 and hits ctrl.preset!
	inHud, hit := HitTestWithScreen(hm, 0, 40, tr, 115, 6)
	if !inHud || hit == nil || hit.ID != "ctrl.preset" {
		t.Fatalf("Layer-2 click (115,6) = (inHud=%v, hit=%+v), want ctrl.preset", inHud, hit)
	}

	// Clicking (col=125, row=6) resolves topRow=6 via Layer 2 and hits ctrl.dashboard!
	inHud, hit = HitTestWithScreen(hm, 0, 40, tr, 125, 6)
	if !inHud || hit == nil || hit.ID != "ctrl.dashboard" {
		t.Fatalf("Layer-2 click (125,6) = (inHud=%v, hit=%+v), want ctrl.dashboard", inHud, hit)
	}

	// Clicking non-HUD Row 20 returns inHud=false!
	inHud, hit = HitTestWithScreen(hm, 0, 40, tr, 115, 20)
	if inHud || hit != nil {
		t.Fatalf("Layer-2 click outside HUD (115,20) = (inHud=%v, hit=%+v), want (false, nil)", inHud, hit)
	}
}

func TestRealPTYUltravioletSimulationRow6ClickCycleAndWheelForward(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("real PTY E2E requires darwin or linux")
	}

	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	t.Setenv("AGY_HUD_DATA_DIR", dataDir)
	t.Setenv("PLUGIN_DATA", dataDir)
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("AGY_HUD_COLOR_TIER", "truecolor")
	t.Setenv("NO_COLOR", "")

	convID := "conv-uv"
	wrapID := "wrap-uv-sim"

	plainRow := "✦ Gemini 4 Carbon·High │ 📁 antigravity-hud │ 🔋 82% 3h12m │ [◈ Std ▾] [≡]"
	hm := core.PtyHitmap{
		SessionID:  convID,
		WrapID:     wrapID,
		Width:      150,
		LineCount:  1,
		PlainLines: []string{plainRow},
		Rects: []core.Rect{
			{X: 114, Y: 0, W: 9, H: 1, ID: "ctrl.preset", ActionURI: "agy-hud://preset/next?s=" + convID},
			{X: 124, Y: 0, W: 3, H: 1, ID: "ctrl.dashboard", ActionURI: "agy-hud://dashboard/open?s=" + convID},
		},
		UpdatedAt: time.Now().UTC(),
	}
	if err := core.WriteJSONCompactAtomic(core.PtyHitmapPath(wrapID), hm); err != nil {
		t.Fatalf("write hitmap: %v", err)
	}

	// Child simulates charmbracelet/ultraviolet inside a 40x150 terminal:
	// - Strips \x1b]7777 (never emits 7777!)
	// - Emits ST-terminated sentinel OSC 8 on first visible glyph at Row 6
	// - Emits \x1b[?1002l\x1b[?1003l\x1b[?1006l (just like agy's ultraviolet reset!)
	// - Draws [◈ Std ▾] at col 115 and [≡] at col 125 of Row 6
	childScript := filepath.Join(tmpDir, "fake-ultraviolet-agy.sh")
	scriptBody := fmt.Sprintf(`#!/bin/sh
stty -echo raw 2>/dev/null || true
printf '\033[?1002l\033[?1003l\033[?1006l'
printf '\033[6;1H\033[38;2;56;189;248m\033]8;id=__agyhud;http://agyhud.invalid/%s/0/1\033\\✦\033]8;;\033\\ Gemini 4 Carbon·High │ 📁 antigravity-hud │ 🔋 82%%%% 3h12m\033[0m'
printf '\033[6;115H[◈ Std ▾]\033[6;125H[≡]'
printf '\033[20;1HUV_READY\r\n'
while IFS= read -r line; do
  clean=$(printf '%%s' "$line" | tr -d '\r')
  case "$clean" in
    EXIT0)
      exit 0
      ;;
    *)
      printf 'UV_RX:%%s\r\n' "$clean"
      ;;
  esac
done
`, convID)
	if err := os.WriteFile(childScript, []byte(scriptBody), 0o755); err != nil {
		t.Fatal(err)
	}

	inR, inW := io.Pipe()
	defer func() {
		_ = inW.Close()
		_ = inR.Close()
	}()
	outBuf := &syncBuffer{}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resCh := make(chan int, 1)
	errCh := make(chan error, 1)
	go func() {
		code, err := Run(ctx, Options{
			AgyBin:      "/bin/sh",
			Args:        []string{childScript},
			WrapID:      wrapID,
			Stdin:       inR,
			Stdout:      outBuf,
			Stderr:      io.Discard,
			ActionDeps:  actions.ActionDeps{DisableSIGWINCH: true},
			SkipRawMode: true,
			SkipDSR:     true,
			Rows:        40,
			Cols:        150,
			RunDashboardModal: func(mctx context.Context, sessionID string, in io.Reader, out io.Writer) error {
				return dashboard.Run(mctx, dashboard.Options{
					SessionID:  sessionID,
					Width:      120,
					Height:     30,
					ActionDeps: actions.ActionDeps{DisableSIGWINCH: true},
					In:         in,
					Out:        out,
				})
			},
		})
		resCh <- code
		errCh <- err
	}()

	waitForCondition(t, 4*time.Second, "UV_READY", func() bool {
		return strings.Contains(outBuf.String(), "UV_READY")
	})

	initialOut := outBuf.String()
	// 1. ZERO \x1b]8; or agyhud.invalid bytes in realStdout!
	if strings.Contains(initialOut, "\x1b]8;") || strings.Contains(initialOut, "agyhud.invalid") {
		t.Fatalf("sentinel OSC 8 leaked to realStdout: %q", initialOut)
	}
	// 2. SeqEnableClickMouse (\x1b[?1003h\x1b[?1006h) MUST be re-asserted AFTER \x1b[?1006l!
	idx1006l := strings.LastIndex(initialOut, "\x1b[?1006l")
	if idx1006l < 0 || !strings.Contains(initialOut[idx1006l:], SeqEnableClickMouse) {
		t.Fatalf("expected %q re-asserted after \\x1b[?1006l, out=%q", SeqEnableClickMouse, initialOut)
	}

	// 3. Click (col=115, row=6) 3 times -> cycles Std -> Full -> Compact -> Std (NEVER Zen)!
	wantCycle := []core.Preset{core.PresetFull, core.PresetCompact, core.PresetStandard}
	for i, wantPreset := range wantCycle {
		_, _ = io.WriteString(inW, "\x1b[<0;115;6M\x1b[<0;115;6m")
		waitForCondition(t, 3*time.Second, fmt.Sprintf("preset cycle #%d -> %s", i+1, wantPreset), func() bool {
			ui, ok := core.ReadJSONOptional(core.SessionStatePath(convID), core.SessionUIState{})
			return ok && ui.ActivePreset == wantPreset
		})
	}

	// 4. Inline normal-screen mouse wheel MUST yield to native terminal scrollback (SeqDisableClickMouse)
	//    without forwarding wheel escapes to inline child, and a subsequent keystroke MUST re-arm immediately!
	beforeWheelLen := len(outBuf.String())
	_, _ = io.WriteString(inW, "\x1b[<64;20;20M")
	waitForCondition(t, 3*time.Second, "SeqDisableClickMouse on inline wheel", func() bool {
		return strings.Contains(outBuf.String()[beforeWheelLen:], SeqDisableClickMouse)
	})
	_, _ = io.WriteString(inW, "PING_AFTER_WHEEL\n")
	waitForCondition(t, 3*time.Second, "keystroke resumes mouse and reaches child", func() bool {
		after := outBuf.String()[beforeWheelLen:]
		idxDis := strings.Index(after, SeqDisableClickMouse)
		return idxDis >= 0 && strings.Contains(after[idxDis:], SeqEnableClickMouse) && strings.Contains(after, "UV_RX:PING_AFTER_WHEEL")
	})
	if strings.Contains(outBuf.String(), "UV_RX:\x1b[<64;") {
		t.Fatalf("inline wheel event leaked to child PTY instead of yielding to native scrollback")
	}

	// 5. Click (col=125, row=6) hits [≡] -> opens in-process dashboard.Run modal!
	_, _ = io.WriteString(inW, "\x1b[<0;125;6M\x1b[<0;125;6m")
	waitForCondition(t, 3*time.Second, "in-process dashboard modal opened from Row 6 col 125", func() bool {
		s := outBuf.String()
		return strings.Contains(s, "\x1b[?1049h") && strings.Contains(s, "ANTIGRAVITY HUD COMMAND CENTER")
	})
	_, _ = io.WriteString(inW, "q")
	waitForCondition(t, 3*time.Second, "dashboard modal closed cleanly", func() bool {
		return strings.Contains(outBuf.String(), "\x1b[?1049l")
	})

	// Final invariant check across the entire realStdout stream:
	// ZERO \x1b]8;, ZERO agyhud.invalid, ZERO UI background \x1b[48; or reverse \x1b[7m!
	allOut := outBuf.String()
	if strings.Contains(allOut, "\x1b]8;") || strings.Contains(allOut, "agyhud.invalid") {
		t.Fatalf("sentinel OSC 8 leaked anywhere in realStdout!")
	}
	if strings.Contains(allOut, "\x1b[48;") || strings.Contains(allOut, "\x1b[7m") {
		t.Fatalf("forbidden background or reverse-video SGR emitted in realStdout!")
	}

	_, _ = io.WriteString(inW, "EXIT0\n")
	select {
	case code := <-resCh:
		if err := <-errCh; err != nil || code != 0 {
			t.Fatalf("expected clean exit 0, got code=%d err=%v", code, err)
		}
	case <-time.After(4 * time.Second):
		t.Fatalf("timed out waiting for ultraviolet sim exit")
	}
}

type recordedWrite struct {
	data string
	at   time.Time
}

type recordingWriter struct {
	mu     sync.Mutex
	writes []recordedWrite
}

func (w *recordingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.writes = append(w.writes, recordedWrite{
		data: string(p),
		at:   time.Now(),
	})
	w.mu.Unlock()
	return len(p), nil
}

func (w *recordingWriter) Snapshot() []recordedWrite {
	w.mu.Lock()
	defer w.mu.Unlock()
	cp := make([]recordedWrite, len(w.writes))
	copy(cp, w.writes)
	return cp
}

func (w *recordingWriter) Reset() {
	w.mu.Lock()
	w.writes = nil
	w.mu.Unlock()
}

// TestHelperWinchChild is invoked as a real child process attached to /dev/ptmx by
// TestNudgePTYRefreshPreservesColsAndDeliversSIGWINCH. When GO_WANT_HELPER_PROCESS != "1"
// it returns immediately.
func TestHelperWinchChild(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	if sigWINCH == nil {
		os.Exit(0)
	}

	r0, c0, _, _, err := getTTYSize(os.Stdin.Fd())
	if err != nil {
		fmt.Fprintf(os.Stdout, "ERR_SIZE:%v\r\n", err)
		os.Exit(2)
	}
	fmt.Fprintf(os.Stdout, "\x1b[6;1H✦ Gemini 4 │ [◈ Std ▾] [≡]\r\nINIT_SIZE:%dx%d\r\n", r0, c0)

	sigCh := make(chan os.Signal, 32)
	signal.Notify(sigCh, sigWINCH)
	defer signal.Stop(sigCh)

	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "EXIT" {
				return
			}
		}
	}()

	ticker := time.NewTicker(1 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-doneCh:
			os.Exit(0)
		case <-sigCh:
			r, c, _, _, gerr := getTTYSize(os.Stdin.Fd())
			if gerr != nil {
				fmt.Fprintf(os.Stdout, "WINCH_ERR:%v\r\n", gerr)
			} else {
				fmt.Fprintf(os.Stdout, "WINCH_SIZE:%dx%d\r\n", r, c)
			}
		case <-ticker.C:
			r, c, _, _, gerr := getTTYSize(os.Stdin.Fd())
			if gerr == nil && (r != r0 || c != c0) {
				fmt.Fprintf(os.Stdout, "BAD_SIZE:%dx%d\r\n", r, c)
			}
		}
	}
}

func TestNudgePTYRefreshPreservesColsAndDeliversSIGWINCH(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("real PTY SIGWINCH test requires darwin or linux")
	}

	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	t.Setenv("AGY_HUD_DATA_DIR", dataDir)
	t.Setenv("PLUGIN_DATA", dataDir)
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")

	convID := "conv-winch-150"
	wrapID := "wrap-winch-150"

	hm := core.PtyHitmap{
		SessionID:  convID,
		WrapID:     wrapID,
		Width:      150,
		LineCount:  1,
		PlainLines: []string{"✦ Gemini 4 │ [◈ Std ▾] [≡]"},
		Rects: []core.Rect{
			{X: 13, Y: 0, W: 9, H: 1, ID: "ctrl.preset", ActionURI: "agy-hud://preset/next?s=" + convID},
		},
		UpdatedAt: time.Now().UTC(),
	}
	if err := core.WriteJSONCompactAtomic(core.PtyHitmapPath(wrapID), hm); err != nil {
		t.Fatalf("write hitmap: %v", err)
	}

	inR, inW := io.Pipe()
	defer func() {
		_ = inW.Close()
		_ = inR.Close()
	}()
	outBuf := &syncBuffer{}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resCh := make(chan int, 1)
	errCh := make(chan error, 1)
	go func() {
		code, err := Run(ctx, Options{
			AgyBin:      os.Args[0],
			Args:        []string{"-test.run=^TestHelperWinchChild$"},
			WrapID:      wrapID,
			Stdin:       inR,
			Stdout:      outBuf,
			Stderr:      io.Discard,
			ActionDeps:  actions.ActionDeps{DisableSIGWINCH: true},
			SkipRawMode: true,
			SkipDSR:     true,
			Rows:        40,
			Cols:        150,
		})
		resCh <- code
		errCh <- err
	}()

	waitForCondition(t, 4*time.Second, "INIT_SIZE:40x150", func() bool {
		return strings.Contains(outBuf.String(), "INIT_SIZE:40x150")
	})

	// Click 1 -> Std -> Full, delivers SIGWINCH with cols strictly 150.
	_, _ = io.WriteString(inW, "\x1b[<0;15;6M\x1b[<0;15;6m")
	waitForCondition(t, 3*time.Second, "preset Full and first SIGWINCH", func() bool {
		ui, ok := core.ReadJSONOptional(core.SessionStatePath(convID), core.SessionUIState{})
		return ok && ui.ActivePreset == core.PresetFull && strings.Contains(outBuf.String(), "WINCH_SIZE:40x150")
	})

	// Wait past the 20ms debounce window, then send 2 rapid back-to-back clicks (Full -> Compact -> Std).
	time.Sleep(35 * time.Millisecond)
	_, _ = io.WriteString(inW, "\x1b[<0;15;6M\x1b[<0;15;6m\x1b[<0;15;6M\x1b[<0;15;6m")
	waitForCondition(t, 3*time.Second, "preset Standard and subsequent SIGWINCH", func() bool {
		ui, ok := core.ReadJSONOptional(core.SessionStatePath(convID), core.SessionUIState{})
		return ok && ui.ActivePreset == core.PresetStandard && strings.Count(outBuf.String(), "WINCH_SIZE:40x150") >= 2
	})

	// Let the 1ms TIOCGWINSZ sampler run for another 35ms after the click burst.
	time.Sleep(35 * time.Millisecond)

	_, _ = io.WriteString(inW, "EXIT\n")
	select {
	case code := <-resCh:
		if err := <-errCh; err != nil || code != 0 {
			t.Fatalf("expected clean exit 0, got code=%d err=%v out=%q", code, err, outBuf.String())
		}
	case <-time.After(4 * time.Second):
		t.Fatalf("timed out waiting for winch child exit")
	}

	allOut := outBuf.String()
	if strings.Contains(allOut, "BAD_SIZE:") {
		t.Fatalf("slave PTY winsize changed during HUD clicks (cols-1 regression!): %q", allOut)
	}
	if strings.Contains(allOut, "x149") {
		t.Fatalf("slave PTY cols dipped to 149 during HUD clicks: %q", allOut)
	}
	if got := strings.Count(allOut, "WINCH_SIZE:40x150"); got < 2 {
		t.Fatalf("expected >= 2 WINCH_SIZE:40x150 deliveries, got %d; out=%q", got, allOut)
	}
}

func TestDEC2026FrameCoalescerThinkingRedraw12KB(t *testing.T) {
	t.Setenv("TERM", "xterm-ghostty")
	t.Setenv("NO_COLOR", "")

	rec := &recordingWriter{}
	tr := NewOutputTracker(40)
	tr.SetTermSize(40, 150)

	s := &supervisor{
		realStdout: rec,
		tracker:    tr,
		loopCtx:    context.Background(),
	}

	// Build a 12 KB thinking redraw frame (\x1b[18A\x1b[J + 12x 1KB reads) mimicking macOS /dev/ptmx splits.
	const numChunks = 12
	chunks := make([][]byte, numChunks)
	var fullFrame bytes.Buffer

	first := append([]byte("\x1b[18A\x1b[J"), bytes.Repeat([]byte("A"), 1024-len("\x1b[18A\x1b[J"))...)
	chunks[0] = first
	fullFrame.Write(first)
	for i := 1; i < numChunks; i++ {
		ch := bytes.Repeat([]byte{byte('A' + i)}, 1024)
		chunks[i] = ch
		fullFrame.Write(ch)
	}

	for _, ch := range chunks {
		s.handlePTYOutput(ch)
	}

	waitForCondition(t, 500*time.Millisecond, "12KB coalesced DEC 2026 frame write", func() bool {
		return len(rec.Snapshot()) >= 1
	})
	time.Sleep(5 * time.Millisecond)

	writes := rec.Snapshot()
	if len(writes) != 1 {
		t.Fatalf("expected 12x 1KB thinking redraw chunks coalesced into 1 atomic Write, got %d writes", len(writes))
	}
	got := writes[0].data
	if !strings.HasPrefix(got, SeqSyncBegin) || !strings.HasSuffix(got, SeqSyncEnd) {
		t.Fatalf("expected atomic write wrapped in %q ... %q, prefix=%q suffix=%q",
			SeqSyncBegin, SeqSyncEnd, got[:min(16, len(got))], got[max(0, len(got)-16):])
	}
	inner := got[len(SeqSyncBegin) : len(got)-len(SeqSyncEnd)]
	if inner != fullFrame.String() {
		t.Fatalf("coalesced payload mismatch: got %d bytes, want %d bytes", len(inner), fullFrame.Len())
	}

	// Verify TERM=dumb and NO_COLOR=1 coalesce cleanly WITHOUT emitting \x1b[?2026h / \x1b[?2026l.
	for _, tc := range []struct {
		name    string
		termVal string
		noColor string
	}{
		{name: "TERM=dumb", termVal: "dumb", noColor: ""},
		{name: "NO_COLOR=1", termVal: "xterm-ghostty", noColor: "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TERM", tc.termVal)
			t.Setenv("NO_COLOR", tc.noColor)
			rec.Reset()
			for _, ch := range chunks {
				s.handlePTYOutput(ch)
			}
			waitForCondition(t, 500*time.Millisecond, "coalesced write without DEC 2026", func() bool {
				return len(rec.Snapshot()) >= 1
			})
			ws := rec.Snapshot()
			if len(ws) != 1 {
				t.Fatalf("expected 1 atomic write under %s, got %d", tc.name, len(ws))
			}
			if strings.Contains(ws[0].data, SeqSyncBegin) || strings.Contains(ws[0].data, SeqSyncEnd) {
				t.Fatalf("must not emit DEC 2026 wrapper under %s", tc.name)
			}
			if ws[0].data != fullFrame.String() {
				t.Fatalf("payload mismatch under %s: got %d bytes, want %d", tc.name, len(ws[0].data), fullFrame.Len())
			}
		})
	}
}

func TestDEC2026FrameCoalescerExplicitSyncSplitAcrossChunks(t *testing.T) {
	t.Setenv("TERM", "xterm-ghostty")
	t.Setenv("NO_COLOR", "")

	rec := &recordingWriter{}
	tr := NewOutputTracker(40)
	tr.SetTermSize(40, 150)

	s := &supervisor{
		realStdout: rec,
		tracker:    tr,
		loopCtx:    context.Background(),
	}

	part1 := "\x1b[?202"
	part2 := "6h\x1b[18A\x1b[JThinking frame line 1\r\n"
	part3 := strings.Repeat("body-chunk-", 120) + "\r\n"
	part4 := "✦ HUD Line\x1b[?2026l"
	wantFull := part1 + part2 + part3 + part4

	s.handlePTYOutput([]byte(part1))
	s.handlePTYOutput([]byte(part2))
	if !tr.InSyncOutput() {
		t.Fatalf("expected tracker.InSyncOutput() == true after \\x1b[?2026h")
	}
	// Wait past the 1.2ms Case B window to prove Case A holds until \x1b[?2026l arrives!
	time.Sleep(3 * time.Millisecond)
	if ws := rec.Snapshot(); len(ws) != 0 {
		t.Fatalf("explicit sync frame flushed prematurely before \\x1b[?2026l: got %d writes", len(ws))
	}

	s.handlePTYOutput([]byte(part3))
	if ws := rec.Snapshot(); len(ws) != 0 {
		t.Fatalf("explicit sync frame flushed prematurely on middle chunk: got %d writes", len(ws))
	}

	// Closing chunk with \x1b[?2026l MUST flush synchronously in ONE single write!
	s.handlePTYOutput([]byte(part4))
	if tr.InSyncOutput() {
		t.Fatalf("expected tracker.InSyncOutput() == false after \\x1b[?2026l")
	}
	writes := rec.Snapshot()
	if len(writes) != 1 {
		t.Fatalf("expected explicit sync frame emitted in ONE single write on ?2026l, got %d writes", len(writes))
	}
	if writes[0].data != wantFull {
		t.Fatalf("explicit sync write mismatch:\ngot  %q\nwant %q", writes[0].data, wantFull)
	}
	if strings.Count(writes[0].data, SeqSyncBegin) != 1 || strings.Count(writes[0].data, SeqSyncEnd) != 1 {
		t.Fatalf("explicit sync frame was double-wrapped: begin=%d end=%d",
			strings.Count(writes[0].data, SeqSyncBegin), strings.Count(writes[0].data, SeqSyncEnd))
	}

	// Verify 12ms safety cap flushes an unclosed ?2026h without injecting a premature ?2026l.
	rec.Reset()
	s.handlePTYOutput([]byte("\x1b[?2026h\x1b[2Jstill-open"))
	if len(rec.Snapshot()) != 0 {
		t.Fatalf("expected unclosed ?2026h held initially")
	}
	waitForCondition(t, 200*time.Millisecond, "12ms sync safety cap flush", func() bool {
		return len(rec.Snapshot()) >= 1
	})
	capWrites := rec.Snapshot()
	if len(capWrites) != 1 || capWrites[0].data != "\x1b[?2026h\x1b[2Jstill-open" {
		t.Fatalf("unexpected safety-cap write: %+v", capWrites)
	}
	if !tr.InSyncOutput() {
		t.Fatalf("expected tracker.InSyncOutput() == true after safety-cap flush")
	}

	// Regression (2a): post-safety-cap closing chunk containing an erase (`tail\x1b[K\x1b[?2026l`)
	// MUST flush immediately (synchronously, 0ms delay) and verbatim without a fresh ?2026h...?2026l wrapper!
	rec.Reset()
	const postCapTail = "tail\x1b[K\x1b[?2026l"
	s.handlePTYOutput([]byte(postCapTail))
	if tr.InSyncOutput() {
		t.Fatalf("expected tracker.InSyncOutput() == false after post-safety-cap ?2026l")
	}
	tailWrites := rec.Snapshot()
	if len(tailWrites) != 1 {
		t.Fatalf("expected immediate synchronous flush for post-safety-cap tail, got %d writes", len(tailWrites))
	}
	if tailWrites[0].data != postCapTail {
		t.Fatalf("post-safety-cap closing chunk was wrapped/altered:\ngot  %q\nwant %q", tailWrites[0].data, postCapTail)
	}
	if strings.Contains(tailWrites[0].data, SeqSyncBegin) || strings.Count(tailWrites[0].data, SeqSyncEnd) != 1 {
		t.Fatalf("post-safety-cap closing chunk got spurious DEC 2026 wrapper: %q", tailWrites[0].data)
	}

	// Regression (2b): explicit sync preceded/followed by cursor hide/show CSI
	// (`\x1b[?25l\x1b[?2026h\x1b[18A\x1b[J...` + `...\x1b[?2026l\x1b[?25h`) MUST NOT double-wrap!
	rec.Reset()
	leadChunk := "\x1b[?25l\x1b[?2026h\x1b[18A\x1b[Jcursor-hidden-body\r\n"
	endChunk := "done\x1b[?2026l\x1b[?25h"
	s.handlePTYOutput([]byte(leadChunk))
	if !tr.InSyncOutput() || len(rec.Snapshot()) != 0 {
		t.Fatalf("expected leading-CSI explicit sync held until ?2026l")
	}
	s.handlePTYOutput([]byte(endChunk))
	if tr.InSyncOutput() {
		t.Fatalf("expected tracker.InSyncOutput() == false after ?2026l?25h")
	}
	leadWrites := rec.Snapshot()
	if len(leadWrites) != 1 || leadWrites[0].data != leadChunk+endChunk {
		t.Fatalf("leading-CSI explicit sync write mismatch: %+v", leadWrites)
	}
	if strings.Count(leadWrites[0].data, SeqSyncBegin) != 1 || strings.Count(leadWrites[0].data, SeqSyncEnd) != 1 {
		t.Fatalf("leading-CSI explicit sync was double-wrapped: %q", leadWrites[0].data)
	}

	// Single-chunk variant of (2b): unsplit `\x1b[?25l\x1b[?2026h...\x1b[?2026l\x1b[?25h` must not double-wrap either.
	rec.Reset()
	singleChunk := leadChunk + endChunk
	s.handlePTYOutput([]byte(singleChunk))
	waitForCondition(t, 200*time.Millisecond, "single-chunk leading-CSI explicit sync flush", func() bool {
		return len(rec.Snapshot()) >= 1
	})
	singleWrites := rec.Snapshot()
	if len(singleWrites) != 1 || singleWrites[0].data != singleChunk {
		t.Fatalf("single-chunk leading-CSI explicit sync write mismatch: %+v", singleWrites)
	}
	if strings.Count(singleWrites[0].data, SeqSyncBegin) != 1 || strings.Count(singleWrites[0].data, SeqSyncEnd) != 1 {
		t.Fatalf("single-chunk leading-CSI explicit sync was double-wrapped: %q", singleWrites[0].data)
	}
	s.flushPendingFrame()
}

func TestDEC2026FrameCoalescerImmediateEchoZeroDelay(t *testing.T) {
	t.Setenv("TERM", "xterm-ghostty")
	t.Setenv("NO_COLOR", "")

	rec := &recordingWriter{}
	tr := NewOutputTracker(40)
	tr.SetTermSize(40, 150)

	s := &supervisor{
		realStdout: rec,
		tracker:    tr,
		loopCtx:    context.Background(),
	}

	for _, sample := range []string{"a", "你", "\x1b[32mok\x1b[0m"} {
		rec.Reset()
		start := time.Now()
		s.handlePTYOutput([]byte(sample))
		// Must be flushed synchronously (0ms delay) before handlePTYOutput even returns!
		writes := rec.Snapshot()
		if len(writes) != 1 {
			t.Fatalf("expected immediate 0ms flush for %q, got %d writes", sample, len(writes))
		}
		if writes[0].data != sample {
			t.Fatalf("immediate echo for %q was altered/wrapped: got %q", sample, writes[0].data)
		}
		if strings.Contains(writes[0].data, SeqSyncBegin) || strings.Contains(writes[0].data, SeqSyncEnd) {
			t.Fatalf("immediate echo %q must NOT be wrapped in DEC 2026", sample)
		}
		if delta := writes[0].at.Sub(start); delta > 5*time.Millisecond {
			t.Fatalf("immediate echo %q took too long: %v", sample, delta)
		}
	}
}

func TestOutputTrackerProcessWithMetaSyncAndMouseReassertNoRedundancy(t *testing.T) {
	tr := NewOutputTracker(40)
	tr.SetTermSize(40, 150)

	// 1. Verify sawEraseOrJump triggers on CSI J, K, A, H, f and ESC c (RIS).
	for _, seq := range []string{"\x1b[J", "\x1b[2J", "\x1b[K", "\x1b[0K", "\x1b[18A", "\x1b[1;1H", "\x1b[5;10f", "\x1bc"} {
		_, saw, _ := tr.ProcessWithMeta([]byte(seq))
		if !saw {
			t.Fatalf("ProcessWithMeta(%q) returned sawEraseOrJump=false, want true", seq)
		}
	}
	// Non-erase/jump chunks return sawEraseOrJump=false.
	for _, seq := range []string{"hello", "\x1b[38;2;56;189;248mhi\x1b[0m", "\x1b[3C", "\x1b[?2026h", "\x1b[?2026l"} {
		_, saw, _ := tr.ProcessWithMeta([]byte(seq))
		if saw {
			t.Fatalf("ProcessWithMeta(%q) returned sawEraseOrJump=true, want false", seq)
		}
	}

	// 2. Verify InSyncOutput across 1-byte splits and RIS reset.
	for i := 0; i < len(SeqSyncBegin); i++ {
		tr.ProcessWithMeta([]byte{SeqSyncBegin[i]})
	}
	if !tr.InSyncOutput() {
		t.Fatalf("expected InSyncOutput=true after byte-by-byte ?2026h")
	}
	_, sawRIS, inSyncAfterRIS := tr.ProcessWithMeta([]byte("\x1bc"))
	if !sawRIS || inSyncAfterRIS || tr.InSyncOutput() {
		t.Fatalf("ESC c (RIS) must set sawEraseOrJump=true and reset syncOutput=false, got saw=%v inSync=%v", sawRIS, inSyncAfterRIS)
	}

	// 3. Verify NO redundant SeqEnableClickMouse on ?1002l / ?1003l while !AgyMouseActive(),
	//    while still re-asserting once on ?1006l / ?1000l / active->inactive transition!
	if out := string(tr.Process([]byte("\x1b[?1002l\x1b[?1003l"))); strings.Contains(out, SeqEnableClickMouse) {
		t.Fatalf("must not emit redundant SeqEnableClickMouse on ?1002l/?1003l when !AgyMouseActive: %q", out)
	}
	outReset := string(tr.Process([]byte("\x1b[?1002l\x1b[?1003l\x1b[?1006l")))
	if got := strings.Count(outReset, SeqEnableClickMouse); got != 1 {
		t.Fatalf("expected exactly 1 SeqEnableClickMouse after ?1002l?1003l?1006l, got %d in %q", got, outReset)
	}
	out1000 := string(tr.Process([]byte("\x1b[?1000l")))
	if got := strings.Count(out1000, SeqEnableClickMouse); got != 1 {
		t.Fatalf("expected 1 SeqEnableClickMouse after ?1000l, got %d in %q", got, out1000)
	}
}

func TestDEC2026FrameCoalescerFlushOnModalAndShutdown(t *testing.T) {
	t.Setenv("TERM", "xterm-ghostty")
	t.Setenv("NO_COLOR", "")

	rec := &recordingWriter{}
	tr := NewOutputTracker(40)
	tr.SetTermSize(40, 150)

	s := &supervisor{
		realStdout: rec,
		tracker:    tr,
		loopCtx:    context.Background(),
	}

	// Buffer a Case B erase redraw frame, then flush explicitly (as ptyReader exit does).
	s.handlePTYOutput([]byte("\x1b[10A\x1b[Jpending-frame"))
	if len(rec.Snapshot()) != 0 {
		t.Fatalf("expected Case B frame buffered before explicit flush")
	}
	s.flushPendingFrame()

	writes := rec.Snapshot()
	if len(writes) != 1 || writes[0].data != SeqSyncBegin+"\x1b[10A\x1b[Jpending-frame"+SeqSyncEnd {
		t.Fatalf("unexpected flushPendingFrame output: %+v", writes)
	}

	// Ensure timer was cleanly cancelled (no duplicate writes after 5ms).
	time.Sleep(5 * time.Millisecond)
	if len(rec.Snapshot()) != 1 {
		t.Fatalf("spurious duplicate write after flushPendingFrame: %+v", rec.Snapshot())
	}
}

func TestWheelScrollYieldsToNativeTerminalScrollback(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("real PTY scrollback test requires darwin or linux")
	}

	// 1. OutputTracker unit checks for mouseSuspended + alt-screen exit re-assertion.
	tr := NewOutputTracker(24)
	tr.SetMouseSuspended(true)
	if !tr.MouseSuspended() {
		t.Fatal("expected MouseSuspended() == true")
	}
	// While suspended and !wasAgyMouseActive, ?1006l/?1000l/?9l must NOT re-assert SeqEnableClickMouse!
	if out := string(tr.Process([]byte("\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[?1000l\x1b[?9l"))); strings.Contains(out, SeqEnableClickMouse) {
		t.Fatalf("must not re-assert SeqEnableClickMouse while suspended: %q", out)
	}
	// Exiting AltScreen (?1049l) clears mouseSuspended and re-asserts SeqEnableClickMouse.
	tr.Process([]byte("\x1b[?1049h"))
	tr.SetMouseSuspended(true)
	if out := string(tr.Process([]byte("\x1b[?1049l"))); !strings.HasSuffix(out, SeqEnableClickMouse) || tr.MouseSuspended() {
		t.Fatalf("exiting ?1049l must clear mouseSuspended and re-assert SeqEnableClickMouse: suspended=%v out=%q", tr.MouseSuspended(), out)
	}
	// Transitioning active child mouse (?1002h -> ?1002l) clears mouseSuspended and re-asserts SeqEnableClickMouse.
	tr.Process([]byte("\x1b[?1002h"))
	tr.SetMouseSuspended(true)
	if out := string(tr.Process([]byte("\x1b[?1002l"))); !strings.HasSuffix(out, SeqEnableClickMouse) || tr.MouseSuspended() {
		t.Fatalf("deactivating ?1002l must clear mouseSuspended and re-assert SeqEnableClickMouse: suspended=%v out=%q", tr.MouseSuspended(), out)
	}

	// 2. Real PTY E2E: inline wheel yields SeqDisableClickMouse, sends 0 bytes to child,
	//    suppresses ?1006l re-assert while suspended, re-arms on TTL & immediately on keystroke,
	//    while alt-screen and ?1002h forward wheel verbatim to child!
	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	t.Setenv("AGY_HUD_DATA_DIR", dataDir)
	t.Setenv("PLUGIN_DATA", dataDir)
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("TERM", "xterm-ghostty")
	t.Setenv("NO_COLOR", "")

	convID := "conv-scroll-yield"
	wrapID := "wrap-scroll-yield"
	plainLine := "✦ Gemini 4 │ [◈ Std ▾] [≡]"
	styledLine := "\x1b[38;2;56;189;248m✦ Gemini 4\x1b[0m │ \x1b[38;2;129;140;248m[◈ Std ▾]\x1b[0m \x1b[38;2;56;189;248m[≡]\x1b[0m"
	hm := core.PtyHitmap{
		SessionID:   convID,
		WrapID:      wrapID,
		Width:       120,
		LineCount:   1,
		PlainLines:  []string{plainLine},
		StyledLines: []string{styledLine},
		Rects: []core.Rect{
			{X: 13, Y: 0, W: 9, H: 1, ID: "ctrl.preset", ActionURI: "agy-hud://preset/next?s=" + convID},
		},
		UpdatedAt: time.Now().UTC(),
	}
	if err := core.WriteJSONCompactAtomic(core.PtyHitmapPath(wrapID), hm); err != nil {
		t.Fatalf("write hitmap: %v", err)
	}

	childScript := filepath.Join(tmpDir, "scroll-child.sh")
	emitResetFile := filepath.Join(tmpDir, "emit-reset")
	scriptBody := fmt.Sprintf(`#!/bin/sh
stty -echo raw 2>/dev/null || true
printf '\033[6;1H%s\r\nSCROLL_READY\r\n'
(
  while [ ! -f %q ]; do
    sleep 0.01
  done
  printf '\033[?1002l\033[?1003l\033[?1006lRESET_EMITTED\r\n'
) &
while IFS= read -r line; do
  clean=$(printf '%%s' "$line" | tr -d '\r')
  case "$clean" in
    ENTER_ALT)
      printf '\033[?1049hALT_ON\r\n'
      ;;
    LEAVE_ALT)
      printf '\033[?1049lALT_OFF\r\n'
      ;;
    MOUSE_ON)
      printf '\033[?1002hCHILD_MOUSE_ON\r\n'
      ;;
    MOUSE_OFF)
      printf '\033[?1002lCHILD_MOUSE_OFF\r\n'
      ;;
    EXIT0)
      exit 0
      ;;
    *)
      printf 'CHILD_GOT:%%s\r\n' "$clean"
      ;;
  esac
done
`, styledLine, emitResetFile)
	if err := os.WriteFile(childScript, []byte(scriptBody), 0o755); err != nil {
		t.Fatal(err)
	}

	inR, inW := io.Pipe()
	defer func() {
		_ = inW.Close()
		_ = inR.Close()
	}()
	outBuf := &syncBuffer{}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resCh := make(chan int, 1)
	errCh := make(chan error, 1)
	go func() {
		code, err := Run(ctx, Options{
			AgyBin:           "/bin/sh",
			Args:             []string{childScript},
			WrapID:           wrapID,
			Stdin:            inR,
			Stdout:           outBuf,
			Stderr:           io.Discard,
			ActionDeps:       actions.ActionDeps{DisableSIGWINCH: true},
			ScrollSuspendTTL: 140 * time.Millisecond,
			HoverQuietGuard:  -1,
			SkipRawMode:      true,
			SkipDSR:          true,
			Rows:             24,
			Cols:             120,
		})
		resCh <- code
		errCh <- err
	}()

	waitForCondition(t, 4*time.Second, "SCROLL_READY", func() bool {
		return strings.Contains(outBuf.String(), "SCROLL_READY")
	})

	// Hover pill first so we also verify wheel clears active hover underline cleanly!
	markHover := len(outBuf.String())
	_, _ = io.WriteString(inW, "\x1b[<35;15;6M")
	waitForCondition(t, 2*time.Second, "hover underline painted before wheel", func() bool {
		return strings.Contains(outBuf.String()[markHover:], "\x1b[4m[◈ Std ▾]\x1b[24m")
	})

	// Inline wheel up (64) & wheel down (65): MUST emit SeqDisableClickMouse, restore clean HUD row,
	// send 0 bytes to child PTY, and suppress child's ?1006l re-assertion while suspended!
	markWheel := len(outBuf.String())
	_, _ = io.WriteString(inW, "\x1b[<64;20;12M\x1b[<65;20;12M")
	waitForCondition(t, 2*time.Second, "SeqDisableClickMouse written", func() bool {
		return strings.Contains(outBuf.String()[markWheel:], SeqDisableClickMouse)
	})
	if err := os.WriteFile(emitResetFile, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, 2*time.Second, "RESET_EMITTED while suspended", func() bool {
		return strings.Contains(outBuf.String()[markWheel:], "RESET_EMITTED")
	})
	midSlice := outBuf.String()[markWheel:]
	idxReset := strings.Index(midSlice, "RESET_EMITTED")
	if strings.Contains(midSlice[:idxReset], SeqEnableClickMouse) {
		t.Fatalf("child ?1006l stole mouse back while suspended! slice=%q", midSlice[:idxReset])
	}
	// After ScrollSuspendTTL (140ms), supervisor MUST auto-rearm SeqEnableClickMouse!
	waitForCondition(t, 2*time.Second, "TTL auto-rearm SeqEnableClickMouse", func() bool {
		afterReset := outBuf.String()[markWheel+idxReset:]
		return strings.Contains(afterReset, SeqEnableClickMouse)
	})

	// Suspend again with wheel, then press key immediately -> re-arms BEFORE TTL!
	markKey := len(outBuf.String())
	_, _ = io.WriteString(inW, "\x1b[<64;20;12M")
	waitForCondition(t, 2*time.Second, "second wheel suspend", func() bool {
		return strings.Contains(outBuf.String()[markKey:], SeqDisableClickMouse)
	})
	tKey := time.Now()
	_, _ = io.WriteString(inW, "HELLO_KEY\n")
	waitForCondition(t, 2*time.Second, "immediate keystroke resume", func() bool {
		seg := outBuf.String()[markKey:]
		idxDis := strings.Index(seg, SeqDisableClickMouse)
		return idxDis >= 0 && strings.Contains(seg[idxDis:], SeqEnableClickMouse) && strings.Contains(seg, "CHILD_GOT:HELLO_KEY")
	})
	if elapsed := time.Since(tKey); elapsed > 110*time.Millisecond {
		t.Logf("note: keystroke resume took %v", elapsed)
	}
	if strings.Contains(outBuf.String(), "CHILD_GOT:\x1b[<64;") || strings.Contains(outBuf.String(), "CHILD_GOT:\x1b[<65;") {
		t.Fatalf("inline wheel bytes leaked to child PTY! out=%q", outBuf.String())
	}

	// Alt-screen (?1049h) MUST forward wheel verbatim to child!
	_, _ = io.WriteString(inW, "ENTER_ALT\n")
	waitForCondition(t, 2*time.Second, "ALT_ON", func() bool {
		return strings.Contains(outBuf.String(), "ALT_ON")
	})
	_, _ = io.WriteString(inW, "\x1b[<64;10;10M\n")
	waitForCondition(t, 2*time.Second, "alt-screen wheel forwarded to child", func() bool {
		return strings.Contains(outBuf.String(), "CHILD_GOT:\x1b[<64;10;10M")
	})
	_, _ = io.WriteString(inW, "LEAVE_ALT\n")
	waitForCondition(t, 2*time.Second, "ALT_OFF", func() bool {
		return strings.Contains(outBuf.String(), "ALT_OFF")
	})

	// Child mouse mode (?1002h) MUST also forward wheel verbatim to child!
	_, _ = io.WriteString(inW, "MOUSE_ON\n")
	waitForCondition(t, 2*time.Second, "CHILD_MOUSE_ON", func() bool {
		return strings.Contains(outBuf.String(), "CHILD_MOUSE_ON")
	})
	_, _ = io.WriteString(inW, "\x1b[<65;11;11M\n")
	waitForCondition(t, 2*time.Second, "?1002h wheel forwarded to child", func() bool {
		return strings.Contains(outBuf.String(), "CHILD_GOT:\x1b[<65;11;11M")
	})
	_, _ = io.WriteString(inW, "MOUSE_OFF\n")
	waitForCondition(t, 2*time.Second, "CHILD_MOUSE_OFF", func() bool {
		return strings.Contains(outBuf.String(), "CHILD_MOUSE_OFF")
	})

	_, _ = io.WriteString(inW, "EXIT0\n")
	select {
	case code := <-resCh:
		if err := <-errCh; err != nil || code != 0 {
			t.Fatalf("expected exit 0, got code=%d err=%v", code, err)
		}
	case <-time.After(4 * time.Second):
		t.Fatalf("timed out waiting for scroll-child exit")
	}
}

func TestHoverUnderlineInPlaceWithoutSIGWINCH(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("real PTY hover test requires darwin or linux")
	}

	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	t.Setenv("AGY_HUD_DATA_DIR", dataDir)
	t.Setenv("PLUGIN_DATA", dataDir)
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")
	t.Setenv("TERM", "xterm-ghostty")
	t.Setenv("NO_COLOR", "")

	convID := "conv-hover-zero-winch"
	wrapID := "wrap-hover-zero-winch"
	plainLine := "✦ Gemini 4 │ [◈ Std ▾] [≡]"
	styledLine := "\x1b[38;2;56;189;248m✦ Gemini 4\x1b[0m │ \x1b[38;2;129;140;248m[◈ Std ▾]\x1b[0m \x1b[38;2;56;189;248m[≡]\x1b[0m"
	hm := core.PtyHitmap{
		SessionID:   convID,
		WrapID:      wrapID,
		Width:       150,
		LineCount:   1,
		PlainLines:  []string{plainLine},
		StyledLines: []string{styledLine},
		Rects: []core.Rect{
			{X: 13, Y: 0, W: 9, H: 1, ID: "ctrl.preset", ActionURI: "agy-hud://preset/next?s=" + convID},
			{X: 23, Y: 0, W: 3, H: 1, ID: "ctrl.dashboard", ActionURI: "agy-hud://dashboard/open/media?s=" + convID},
		},
		UpdatedAt: time.Now().UTC(),
	}
	if err := core.WriteJSONCompactAtomic(core.PtyHitmapPath(wrapID), hm); err != nil {
		t.Fatalf("write hitmap: %v", err)
	}

	inR, inW := io.Pipe()
	defer func() {
		_ = inW.Close()
		_ = inR.Close()
	}()
	outBuf := &syncBuffer{}

	var modalMu sync.Mutex
	var modalTabs []int
	modalDoneCh := make(chan int, 4)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resCh := make(chan int, 1)
	errCh := make(chan error, 1)
	go func() {
		code, err := Run(ctx, Options{
			AgyBin:          os.Args[0],
			Args:            []string{"-test.run=^TestHelperWinchChild$"},
			WrapID:          wrapID,
			Stdin:           inR,
			Stdout:          outBuf,
			Stderr:          io.Discard,
			ActionDeps:      actions.ActionDeps{DisableSIGWINCH: true},
			HoverQuietGuard: -1,
			SkipRawMode:     true,
			SkipDSR:         true,
			Rows:            40,
			Cols:            150,
			RunDashboardModalWithTab: func(mctx context.Context, sessionID string, initialTab int, in io.Reader, out io.Writer) error {
				modalMu.Lock()
				modalTabs = append(modalTabs, initialTab)
				modalMu.Unlock()
				modalDoneCh <- initialTab
				return nil
			},
		})
		resCh <- code
		errCh <- err
	}()

	waitForCondition(t, 4*time.Second, "INIT_SIZE:40x150", func() bool {
		return strings.Contains(outBuf.String(), "INIT_SIZE:40x150")
	})

	// 1. Hover onto [◈ Std ▾] (col=15, row=6) -> atomic DEC 2026 + DECSC/DECRC + \x1b[4m...\x1b[24m, 0 SIGWINCH!
	m1 := len(outBuf.String())
	_, _ = io.WriteString(inW, "\x1b[<35;15;6M")
	waitForCondition(t, 2*time.Second, "hover underline on ctrl.preset", func() bool {
		seg := outBuf.String()[m1:]
		return strings.Contains(seg, SeqSyncBegin+"\x1b7\x1b[6;1H\x1b[2K") &&
			strings.Contains(seg, "\x1b[4m[◈ Std ▾]\x1b[24m") &&
			strings.Contains(seg, "\x1b8"+SeqSyncEnd)
	})

	// 2. Move onto second clickable pill [≡] (col=24, row=6) -> swaps underline cleanly!
	m2 := len(outBuf.String())
	_, _ = io.WriteString(inW, "\x1b[<35;24;6M")
	waitForCondition(t, 2*time.Second, "hover underline on ctrl.dashboard", func() bool {
		seg := outBuf.String()[m2:]
		return strings.Contains(seg, "\x1b[4m[≡]\x1b[24m") && !strings.Contains(seg, "\x1b[4m[◈ Std ▾]")
	})

	// 3. Move off pill to outside HUD (col=5, row=20) -> restores clean StyledLines without \x1b[4m and swallows outside motion!
	m3 := len(outBuf.String())
	_, _ = io.WriteString(inW, "\x1b[<35;5;20M")
	waitForCondition(t, 2*time.Second, "restore clean line on hover leave", func() bool {
		seg := outBuf.String()[m3:]
		return strings.Contains(seg, SeqSyncBegin+"\x1b7\x1b[6;1H\x1b[2K"+styledLine+"\x1b8"+SeqSyncEnd)
	})
	if strings.Contains(outBuf.String()[m3:], "\x1b[4m") {
		t.Fatalf("restore frame still contained underline \\x1b[4m: %q", outBuf.String()[m3:])
	}

	// Verify ZERO SIGWINCH delivered across all hover transitions, and ZERO bg/reverse SGR!
	time.Sleep(35 * time.Millisecond)
	allBeforeModal := outBuf.String()
	if strings.Contains(allBeforeModal, "WINCH_SIZE:") {
		t.Fatalf("hover emitted forbidden SIGWINCH! out=%q", allBeforeModal)
	}
	if strings.Contains(allBeforeModal, "\x1b[48;") || strings.Contains(allBeforeModal, "\x1b[7m") {
		t.Fatalf("hover emitted forbidden background/reverse SGR! out=%q", allBeforeModal)
	}

	// 4. Alt+i opens modal directly on Tab 3 (Media)!
	_, _ = io.WriteString(inW, "\x1bi")
	select {
	case tab := <-modalDoneCh:
		if tab != 3 {
			t.Fatalf("Alt+i opened tab %d, want 3", tab)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Alt+i modal callback")
	}

	// 5. Clicking [≡] with dashboard/open/media URI also opens Tab 3!
	_, _ = io.WriteString(inW, "\x1b[<0;24;6M\x1b[<0;24;6m")
	select {
	case tab := <-modalDoneCh:
		if tab != 3 {
			t.Fatalf("dashboard/open/media click opened tab %d, want 3", tab)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for dashboard/open/media modal callback")
	}

	_, _ = io.WriteString(inW, "EXIT\n")
	select {
	case code := <-resCh:
		if err := <-errCh; err != nil || code != 0 {
			t.Fatalf("expected clean exit 0, got code=%d err=%v", code, err)
		}
	case <-time.After(4 * time.Second):
		t.Fatalf("timed out waiting for hover winch child exit")
	}

	// 6. Verify outside motion forwarding strictly requires Mouse1003Active() (?1003h)
	//    and multi-row hover transitions restore old row + underline new row in ONE atomic frame.
	t.Run("OutsideMotionSwallowAndMultiRowAtomicHover", func(t *testing.T) {
		rPipe, wPipe, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			_ = rPipe.Close()
			_ = wPipe.Close()
		}()

		rec := &recordingWriter{}
		tr := NewOutputTracker(24)
		tr.SetTermSize(24, 120)
		row6Plain := "✦ Gemini 4 │ [◈ Std ▾]"
		row7Plain := "│ [Copy] [×] │"
		row6Styled := "\x1b[38;2;56;189;248m✦ Gemini 4\x1b[0m │ \x1b[38;2;129;140;248m[◈ Std ▾]\x1b[0m"
		row7Styled := "\x1b[38;2;148;163;184m│ \x1b[38;2;56;189;248m[Copy]\x1b[0m \x1b[38;2;244;63;94m[×]\x1b[38;2;148;163;184m │\x1b[0m"
		tr.Process([]byte("\x1b[6;1H" + row6Plain + "\x1b[7;1H" + row7Plain))

		hm2 := core.PtyHitmap{
			SessionID:   "conv-multi",
			WrapID:      "wrap-multi-hover",
			Width:       120,
			LineCount:   2,
			PlainLines:  []string{row6Plain, row7Plain},
			StyledLines: []string{row6Styled, row7Styled},
			Rects: []core.Rect{
				{X: 13, Y: 0, W: 9, H: 1, ID: "ctrl.preset", ActionURI: "agy-hud://preset/next?s=conv-multi"},
				{X: 2, Y: 1, W: 6, H: 1, ID: "drawer.copy", ActionURI: "agy-hud://copy?text=ok"},
			},
			UpdatedAt: time.Now().UTC(),
		}
		if err := core.WriteJSONCompactAtomic(core.PtyHitmapPath("wrap-multi-hover"), hm2); err != nil {
			t.Fatal(err)
		}

		sup := &supervisor{
			opts:       Options{HoverQuietGuard: -1},
			wrapID:     "wrap-multi-hover",
			realStdout: rec,
			master:     wPipe,
			tracker:    tr,
			loopCtx:    context.Background(),
			rows:       24,
			cols:       120,
		}
		router := NewInputRouter()

		// Hover row 6 pill, then move directly to row 7 pill -> ONE atomic write restoring row 6 + underlining row 7!
		sup.handleMouseEvent(MouseEvent{Button: 35, Col: 15, Row: 6, Press: true, Raw: []byte("\x1b[<35;15;6M")}, router, func() {})
		rec.Reset()
		sup.handleMouseEvent(MouseEvent{Button: 35, Col: 4, Row: 7, Press: true, Raw: []byte("\x1b[<35;4;7M")}, router, func() {})
		ws := rec.Snapshot()
		if len(ws) != 1 {
			t.Fatalf("expected 1 atomic multi-row hover write, got %d", len(ws))
		}
		if !strings.Contains(ws[0].data, "\x1b[6;1H\x1b[2K"+row6Styled) ||
			!strings.Contains(ws[0].data, "\x1b[7;1H\x1b[2K") ||
			!strings.Contains(ws[0].data, "\x1b[4m[Copy]\x1b[24m") {
			t.Fatalf("multi-row hover frame malformed: %q", ws[0].data)
		}

		// Outside motion while ?1002h (NOT ?1003h) active MUST be swallowed (0 bytes written to master)!
		tr.Process([]byte("\x1b[?1002h"))
		sup.handleMouseEvent(MouseEvent{Button: 35, Col: 5, Row: 20, Press: true, Raw: []byte("\x1b[<35;5;20M")}, router, func() {})

		// Outside motion while ?1003h active MUST be forwarded to master!
		tr.Process([]byte("\x1b[?1003h"))
		sup.handleMouseEvent(MouseEvent{Button: 35, Col: 7, Row: 21, Press: true, Raw: []byte("\x1b[<35;7;21M")}, router, func() {})
		_ = wPipe.Close()
		gotMaster, _ := io.ReadAll(rPipe)
		if string(gotMaster) != "\x1b[<35;7;21M" {
			t.Fatalf("master received %q, want only ?1003h outside motion %q", string(gotMaster), "\x1b[<35;7;21M")
		}
	})
}

func writeTestPNG(t *testing.T, path string, w, h int, c color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write png %s: %v", path, err)
	}
}

func TestSessionIsolationNeverLeaksGlobalLatestSession(t *testing.T) {
	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	t.Setenv("AGY_HUD_DATA_DIR", dataDir)
	t.Setenv("PLUGIN_DATA", dataDir)
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("AGY_HUD_SESSION", "")
	t.Setenv("AGY_HUD_WRAP_ID", "")

	// Seed a foreign conversation in global LatestSessionPointerPath() (simulating another terminal).
	if err := core.WriteJSONCompactAtomic(core.LatestSessionPointerPath(), core.LatestSessionPointer{
		ConversationID: "foreign-global-conv-999",
		SessionID:      "foreign-global-conv-999",
		UpdatedAt:      time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed latest.json: %v", err)
	}

	const wrapID = "wrap-fresh-isolated"
	sup := &supervisor{
		wrapID:  wrapID,
		tracker: NewOutputTracker(24),
	}

	// 1. Brand-new session (no hitmap, no wrap pointer) MUST resolve to pending-<wrapID>, NEVER foreign-global-conv-999!
	if got := sup.resolveCurrentSessionID(""); got != "pending-"+wrapID {
		t.Fatalf("brand-new resolveCurrentSessionID(\"\") = %q, want %q (leaked global latest!)", got, "pending-"+wrapID)
	}

	// 1b. Ephemeral/default IDs inside WrapSessionPointerPath must NOT downgrade isolation to "default"!
	if err := core.WriteJSONCompactAtomic(core.WrapSessionPointerPath(wrapID), core.LatestSessionPointer{
		ConversationID: "default",
		SessionID:      "default",
		UpdatedAt:      time.Now().UTC(),
	}); err != nil {
		t.Fatalf("write ephemeral wrap pointer: %v", err)
	}
	if got := sup.resolveCurrentSessionID(""); got != "pending-"+wrapID {
		t.Fatalf("resolveCurrentSessionID with default wrap pointer = %q, want %q", got, "pending-"+wrapID)
	}

	// 2. WrapSessionPointerPath(wrapID) resolves this window's session when hitmap is not yet present.
	if err := core.WriteJSONCompactAtomic(core.WrapSessionPointerPath(wrapID), core.LatestSessionPointer{
		ConversationID: "own-wrap-conv-1",
		SessionID:      "own-wrap-conv-1",
		UpdatedAt:      time.Now().UTC(),
	}); err != nil {
		t.Fatalf("write wrap pointer: %v", err)
	}
	if got := sup.resolveCurrentSessionID(""); got != "own-wrap-conv-1" {
		t.Fatalf("resolveCurrentSessionID with wrap pointer = %q, want own-wrap-conv-1", got)
	}

	// 3. PtyHitmap takes precedence over WrapSessionPointerPath once rendered.
	if err := core.WriteJSONCompactAtomic(core.PtyHitmapPath(wrapID), core.PtyHitmap{
		SessionID: "own-hitmap-conv-2",
		WrapID:    wrapID,
		Width:     120,
		LineCount: 2,
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("write hitmap: %v", err)
	}
	if got := sup.resolveCurrentSessionID(""); got != "own-hitmap-conv-2" {
		t.Fatalf("resolveCurrentSessionID with hitmap = %q, want own-hitmap-conv-2", got)
	}

	// 4. Explicit ID always wins.
	if got := sup.resolveCurrentSessionID("explicit-conv-3"); got != "explicit-conv-3" {
		t.Fatalf("resolveCurrentSessionID(explicit) = %q, want explicit-conv-3", got)
	}

	// 5. Real PTY supervisor E2E: Alt+h in a brand-new window opens modal with pending-<wrapID>, never foreign global session!
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		freshWrap := "wrap-e2e-brand-new"
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		inR, inW := io.Pipe()
		defer func() {
			_ = inW.Close()
			_ = inR.Close()
		}()
		outBuf := &syncBuffer{}
		modalSessionCh := make(chan string, 1)

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		doneCh := make(chan error, 1)
		go func() {
			_, err := Run(ctx, Options{
				AgyBin:      os.Args[0],
				Args:        []string{"-test.run=^TestHelperWinchChild$"},
				WrapID:      freshWrap,
				Stdin:       inR,
				Stdout:      outBuf,
				Stderr:      io.Discard,
				ActionDeps:  actions.ActionDeps{DisableSIGWINCH: true},
				SkipRawMode: true,
				SkipDSR:     true,
				Rows:        24,
				Cols:        120,
				RunDashboardModalWithTab: func(_ context.Context, sessionID string, _ int, _ io.Reader, out io.Writer) error {
					modalSessionCh <- sessionID
					_, _ = io.WriteString(out, "DASH_ISO_CLOSED")
					return nil
				},
			})
			doneCh <- err
		}()

		waitForCondition(t, 4*time.Second, "INIT_SIZE", func() bool {
			return strings.Contains(outBuf.String(), "INIT_SIZE:")
		})
		_, _ = io.WriteString(inW, "\x1bh")
		select {
		case gotSID := <-modalSessionCh:
			if gotSID != "pending-"+freshWrap {
				t.Fatalf("Alt+h modal received session %q, want %q (must never leak foreign global latest)", gotSID, "pending-"+freshWrap)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for modal session callback")
		}
		waitForCondition(t, 3*time.Second, "modal close mouse restore", func() bool {
			s := outBuf.String()
			idx := strings.LastIndex(s, "DASH_ISO_CLOSED")
			return idx >= 0 && strings.Contains(s[idx:], SeqEnableClickMouse)
		})
		_, _ = io.WriteString(inW, "EXIT\n")
		select {
		case err := <-doneCh:
			if err != nil {
				t.Fatalf("Run error: %v", err)
			}
		case <-time.After(4 * time.Second):
			t.Fatal("timed out waiting for supervisor exit")
		}
	}
}

// TestHelperPasteSubmitChild is a deterministic raw-stdin child process used by
// TestPreSubmissionPasteCaptureDeleteAndNativeSubmit. It appends every raw byte it reads
// from its slave PTY into $PASTE_HELPER_LOG and writes an immediate acknowledgement chunk
// to stdout so the supervisor's ptyOutSeq advances right after paste injection.
func TestHelperPasteSubmitChild(t *testing.T) {
	if os.Getenv("GO_WANT_PASTE_HELPER") != "1" {
		return
	}
	logPath := os.Getenv("PASTE_HELPER_LOG")
	logF, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		os.Exit(2)
	}
	defer func() { _ = logF.Close() }()

	if rawState, rerr := term.EnableRawMode(int(os.Stdin.Fd())); rerr == nil {
		defer func() { _ = rawState.Restore() }()
	}

	if winchLog := os.Getenv("PASTE_HELPER_WINCH_LOG"); winchLog != "" && sigWINCH != nil {
		winchCh := make(chan os.Signal, 16)
		signal.Notify(winchCh, sigWINCH)
		go func() {
			for range winchCh {
				if wf, werr := os.OpenFile(winchLog, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); werr == nil {
					_, _ = wf.WriteString("1\n")
					_ = wf.Close()
				}
			}
		}()
	}

	_, _ = io.WriteString(os.Stdout, "PASTE_HELPER_READY\r\n")

	var acc bytes.Buffer
	var buf [4096]byte
	for {
		n, rerr := os.Stdin.Read(buf[:])
		if n > 0 {
			chunk := buf[:n]
			_, _ = logF.Write(chunk)
			_ = logF.Sync()
			acc.Write(chunk)
			switch {
			case bytes.Contains(chunk, []byte("EMIT_MOUSE_1002H")):
				_, _ = io.WriteString(os.Stdout, "\x1b[?1002hMOUSE_1002H_ON\r\n")
			case bytes.Contains(chunk, []byte("EMIT_MOUSE_1003H")):
				_, _ = io.WriteString(os.Stdout, "\x1b[?1003hMOUSE_1003H_ON\r\n")
			case bytes.Contains(chunk, []byte("EMIT_MOUSE_OFF")):
				_, _ = io.WriteString(os.Stdout, "\x1b[?1002l\x1b[?1003lMOUSE_ALL_OFF\r\n")
			default:
				_, _ = io.WriteString(os.Stdout, "ACK_BYTES\r\n")
			}
			if bytes.Contains(acc.Bytes(), []byte("EXIT_PASTE_HELPER")) {
				os.Exit(0)
			}
		}
		if rerr != nil {
			os.Exit(0)
		}
	}
}

func TestPreSubmissionPasteCaptureDeleteAndNativeSubmit(t *testing.T) {
	// 1. Unit checks for parsePastedImagePaths & findUnmodifiedEnterIndex.
	tmpDir := t.TempDir()
	imgWithSpace := filepath.Join(tmpDir, "My Shot.png")
	imgJPG := filepath.Join(tmpDir, "diagram.JPG")
	nonImg := filepath.Join(tmpDir, "notes.txt")
	writeTestPNG(t, imgWithSpace, 64, 48, color.RGBA{R: 56, G: 189, B: 248, A: 255})
	writeTestPNG(t, imgJPG, 32, 32, color.RGBA{R: 16, G: 185, B: 129, A: 255})
	if err := os.WriteFile(nonImg, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	escapedSpace := strings.ReplaceAll(imgWithSpace, " ", `\ `)
	if got := parsePastedImagePaths([]byte(escapedSpace)); len(got) != 1 || got[0] != imgWithSpace {
		t.Fatalf("parsePastedImagePaths(escaped space) = %v, want [%s]", got, imgWithSpace)
	}
	if got := parsePastedImagePaths([]byte("'" + imgWithSpace + "' \"" + imgJPG + "\"")); len(got) != 2 || got[0] != imgWithSpace || got[1] != imgJPG {
		t.Fatalf("parsePastedImagePaths(quoted multi) = %v, want 2 images", got)
	}
	if got := parsePastedImagePaths([]byte(imgWithSpace + "\n" + imgJPG)); len(got) != 2 {
		t.Fatalf("parsePastedImagePaths(newline multi) = %v, want 2 images", got)
	}
	if got := parsePastedImagePaths([]byte(imgWithSpace + " " + nonImg)); got != nil {
		t.Fatalf("parsePastedImagePaths(mixed with .txt) = %v, want nil", got)
	}
	if got := parsePastedImagePaths([]byte(filepath.Join(tmpDir, "missing.png"))); got != nil {
		t.Fatalf("parsePastedImagePaths(nonexistent .png) = %v, want nil", got)
	}
	if got := parsePastedImagePaths([]byte("hello world\nfunc main() {}")); got != nil {
		t.Fatalf("parsePastedImagePaths(plain text) = %v, want nil", got)
	}

	if idx := findUnmodifiedEnterIndex([]byte("\r")); idx != 0 {
		t.Fatalf("findUnmodifiedEnterIndex(\\r) = %d, want 0", idx)
	}
	if idx := findUnmodifiedEnterIndex([]byte("hi\n")); idx != 2 {
		t.Fatalf("findUnmodifiedEnterIndex(hi\\n) = %d, want 2", idx)
	}
	if idx := findUnmodifiedEnterIndex([]byte("\x1b\r")); idx != -1 {
		t.Fatalf("Alt+Enter \\x1b\\r must not match unmodified Enter, got %d", idx)
	}
	if idx := findUnmodifiedEnterIndex([]byte("abc\x1b\r")); idx != -1 {
		t.Fatalf("abc+Alt+Enter must not match unmodified Enter, got %d", idx)
	}
	if idx := findUnmodifiedEnterIndex([]byte("\x1b[13;2u")); idx != -1 {
		t.Fatalf("Shift+Enter \\x1b[13;2u must not match unmodified Enter, got %d", idx)
	}

	// 2. Full real-PTY E2E for empty Cmd+V paste, dragged PNG path, pre-submit delete,
	//    Alt+Enter / Shift+Enter non-consume, unmodified Enter native paste injection,
	//    normal text paste passthrough, and Vim NORMAL Ctrl+V passthrough.
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("real PTY paste/submit E2E requires darwin or linux")
	}

	dataDir := filepath.Join(tmpDir, "data")
	mockClipJSON := filepath.Join(tmpDir, "mock-clipboard.json")
	clipPNG := filepath.Join(tmpDir, "clip-paste.png")
	writeTestPNG(t, clipPNG, 120, 80, color.RGBA{R: 244, G: 63, B: 94, A: 255})
	if err := core.WriteJSONAtomic(mockClipJSON, media.MockClipboardState{
		ChangeCount: 1,
		ImagePath:   clipPNG,
		Mime:        "image/png",
	}); err != nil {
		t.Fatal(err)
	}

	childLog := filepath.Join(tmpDir, "child-rx.log")
	readChildLog := func() string {
		b, _ := os.ReadFile(childLog)
		return string(b)
	}

	t.Setenv("AGY_HUD_DATA_DIR", dataDir)
	t.Setenv("PLUGIN_DATA", dataDir)
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("AGY_HUD_MOCK_CLIPBOARD", mockClipJSON)
	t.Setenv("GO_WANT_PASTE_HELPER", "1")
	t.Setenv("PASTE_HELPER_LOG", childLog)

	const wrapID = "wrap-paste-e2e"
	const expectedSession = "pending-" + wrapID

	inR, inW := io.Pipe()
	defer func() {
		_ = inW.Close()
		_ = inR.Close()
	}()
	outBuf := &syncBuffer{}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	resCh := make(chan int, 1)
	errCh := make(chan error, 1)
	go func() {
		code, err := Run(ctx, Options{
			AgyBin:      os.Args[0],
			Args:        []string{"-test.run=^TestHelperPasteSubmitChild$"},
			WrapID:      wrapID,
			Stdin:       inR,
			Stdout:      outBuf,
			Stderr:      io.Discard,
			ActionDeps:  actions.ActionDeps{DisableSIGWINCH: true},
			SkipRawMode: true,
			SkipDSR:     true,
			Rows:        24,
			Cols:        120,
			StageClipboardPaste: media.StageClipboard,
			StageFilePaste: func(convID, path string) (*core.StagedMediaItem, error) {
				return media.StageFile(convID, path, "pasted")
			},
			ConsumeStagedForSubmit: media.ArchiveStagedForNativeSubmit,
			SubmitPasteSettle:      12 * time.Millisecond,
			SubmitPasteTimeout:     150 * time.Millisecond,
		})
		resCh <- code
		errCh <- err
	}()

	waitForCondition(t, 4*time.Second, "PASTE_HELPER_READY", func() bool {
		return strings.Contains(outBuf.String(), "PASTE_HELPER_READY")
	})

	// Step A: Empty bracketed paste \x1b[200~\x1b[201~ (Cmd+V) and dragged PNG path
	//         stage into pre-send tray WITHOUT hitting child PTY!
	_, _ = io.WriteString(inW, "\x1b[200~\x1b[201~")
	waitForCondition(t, 2*time.Second, "clipboard image staged on empty bracketed paste", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 1
	})
	_, _ = io.WriteString(inW, "\x1b[200~"+escapedSpace+"\x1b[201~")
	waitForCondition(t, 2*time.Second, "dragged PNG staged on path bracketed paste", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 2
	})
	if got := readChildLog(); got != "" {
		t.Fatalf("staged image pastes leaked into child PTY before Enter: %q", got)
	}

	// Step B: Deleting staged images before Enter results in ZERO bracketed paste injected on Enter!
	if err := media.ClearStaged(expectedSession); err != nil {
		t.Fatalf("ClearStaged failed: %v", err)
	}
	_, _ = io.WriteString(inW, "ONLY_TEXT\r")
	waitForCondition(t, 2*time.Second, "ONLY_TEXT received by child", func() bool {
		return strings.Contains(readChildLog(), "ONLY_TEXT")
	})
	if logAfterDel := readChildLog(); strings.Contains(logAfterDel, "\x1b[200~") {
		t.Fatalf("deleted staged images still triggered bracketed paste injection: %q", logAfterDel)
	}

	// Step C: Stage via Alt+V (\x1bv), verify Alt+Enter (\x1b\r) and Shift+Enter (\x1b[13;2u) do NOT consume,
	//         then unmodified Enter (\r) injects \x1b[200~<archivedPath>\x1b[201~ BEFORE \r and clears tray!
	_, _ = io.WriteString(inW, "\x1bv")
	waitForCondition(t, 2*time.Second, "Alt+V staged clipboard image", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 1
	})

	markBeforeModEnter := len(readChildLog())
	_, _ = io.WriteString(inW, "\x1b\r\x1b[13;2u")
	waitForCondition(t, 2*time.Second, "Alt+Enter and Shift+Enter forwarded verbatim", func() bool {
		return strings.Contains(readChildLog()[markBeforeModEnter:], "\x1b[13;2u")
	})
	if items, _ := media.ListStaged(expectedSession); len(items) != 1 {
		t.Fatalf("Alt+Enter / Shift+Enter prematurely consumed staged media: %+v", items)
	}
	if strings.Contains(readChildLog()[markBeforeModEnter:], "\x1b[200~") {
		t.Fatalf("Alt+Enter / Shift+Enter injected bracketed paste: %q", readChildLog()[markBeforeModEnter:])
	}

	markBeforeSubmit := len(readChildLog())
	_, _ = io.WriteString(inW, "SUBMIT_PROMPT\r")
	waitForCondition(t, 2*time.Second, "staged tray cleared and native paste injected before Enter", func() bool {
		seg := readChildLog()[markBeforeSubmit:]
		return strings.Contains(seg, "SUBMIT_PROMPT") &&
			strings.Contains(seg, "\x1b[200~") &&
			strings.Contains(seg, "\x1b[201~") &&
			(strings.HasSuffix(seg, "\r") || strings.HasSuffix(seg, "\n"))
	})
	if items, _ := media.ListStaged(expectedSession); len(items) != 0 {
		t.Fatalf("expected staged tray cleared after Enter submit, got %+v", items)
	}
	submitSeg := readChildLog()[markBeforeSubmit:]
	idxPrompt := strings.Index(submitSeg, "SUBMIT_PROMPT")
	idxOpen := strings.Index(submitSeg, "\x1b[200~")
	idxClose := strings.Index(submitSeg, "\x1b[201~")
	if idxPrompt < 0 || idxOpen < idxPrompt || idxClose <= idxOpen {
		t.Fatalf("malformed submit injection order: %q", submitSeg)
	}
	archivedPath := submitSeg[idxOpen+len("\x1b[200~") : idxClose]
	if strings.ContainsAny(archivedPath, " \t\r\n") {
		t.Fatalf("archived submit path must be space-free, got %q", archivedPath)
	}
	if !strings.HasPrefix(archivedPath, core.SubmittedMediaArchiveDir()) {
		t.Fatalf("archived submit path %q not under %q", archivedPath, core.SubmittedMediaArchiveDir())
	}
	if info, err := os.Stat(archivedPath); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		t.Fatalf("archived submit path %q not readable on disk: err=%v", archivedPath, err)
	}
	afterClose := submitSeg[idxClose+len("\x1b[201~"):]
	if !strings.ContainsAny(afterClose, "\r\n") {
		t.Fatalf("expected Enter after \\x1b[201~, got tail %q", afterClose)
	}

	// Step D: Normal text bracketed paste \x1b[200~hello world\x1b[201~ passes straight through untouched!
	markBeforeTextPaste := len(readChildLog())
	_, _ = io.WriteString(inW, "\x1b[200~hello world\x1b[201~")
	waitForCondition(t, 2*time.Second, "normal text bracketed paste passed through verbatim", func() bool {
		return strings.Contains(readChildLog()[markBeforeTextPaste:], "\x1b[200~hello world\x1b[201~")
	})

	// Step E: Ctrl+V (0x16) in Vim NORMAL mode MUST NOT be intercepted!
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(expectedSession), core.HudSnapshot{
		ConversationID: expectedSession,
		Status:         &core.StatusLineData{Vim: &core.StatusLineVim{Mode: "NORMAL"}},
	}); err != nil {
		t.Fatal(err)
	}
	markBeforeVimCtrlV := len(readChildLog())
	_, _ = inW.Write([]byte{0x16})
	waitForCondition(t, 2*time.Second, "Ctrl+V forwarded in Vim NORMAL mode", func() bool {
		return strings.Contains(readChildLog()[markBeforeVimCtrlV:], "\x16")
	})
	if items, _ := media.ListStaged(expectedSession); len(items) != 0 {
		t.Fatalf("Ctrl+V in Vim NORMAL mode must not stage clipboard image: %+v", items)
	}

	_, _ = io.WriteString(inW, "EXIT_PASTE_HELPER\n")
	select {
	case code := <-resCh:
		if err := <-errCh; err != nil || code != 0 {
			t.Fatalf("expected clean exit 0, got code=%d err=%v", code, err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for paste helper exit")
	}
}

func TestDecodeEnhancedKeyRouterAndCanInterceptPromptInput(t *testing.T) {
	// 1. decodeEnhancedKeySeq + matchesASCII coverage (Kitty CSI u + modifyOtherKeys).
	type decCase struct {
		seq       string
		wantOK    bool
		cp        int
		shifted   int
		base      int
		modBits   int
		eventType int
		matchByte byte
		wantMatch bool
	}
	decCases := []decCase{
		{"\x1b[118;9u", true, 118, 0, 0, 8, 1, 'v', true},
		{"\x1b[118;9:1u", true, 118, 0, 0, 8, 1, 'v', true},
		{"\x1b[118;9:2u", true, 118, 0, 0, 8, 2, 'v', true},
		{"\x1b[118;9:3u", true, 118, 0, 0, 8, 3, 'v', true},
		{"\x1b[118;73u", true, 118, 0, 0, 8, 1, 'v', true},            // CapsLock (64) masked off
		{"\x1b[118;137u", true, 118, 0, 0, 8, 1, 'v', true},           // NumLock (128) masked off
		{"\x1b[118;201u", true, 118, 0, 0, 8, 1, 'v', true},           // CapsLock+NumLock masked off
		{"\x1b[1084:1052:118;9:1u", true, 1084, 1052, 118, 8, 1, 'v', true}, // Russian base layout 'v'
		{"\x1b[1084::118;9:1u", true, 1084, 0, 118, 8, 1, 'v', true},        // Omitted shifted, base 'v'
		{"\x1b[118:86;6:1;86u", true, 118, 86, 0, 5, 1, 'v', true},          // Flag 8 text param ignored
		{"\x1b[13u", true, 13, 0, 0, 0, 1, 'v', false},
		{"\x1b[13;1:1u", true, 13, 0, 0, 0, 1, 'v', false},
		{"\x1b[13;:3u", true, 13, 0, 0, 0, 3, 'v', false},
		{"\x1b[57414;1u", true, 57414, 0, 0, 0, 1, 'v', false},
		{"\x1b[27;5;118~", true, 118, 0, 0, 4, 1, 'v', true},
		{"\x1b[27;1;13~", true, 13, 0, 0, 0, 1, 'v', false},
		{"\x1b[27;2;13~", true, 13, 0, 0, 1, 1, 'v', false},
		{"\x1b[200~", false, 0, 0, 0, 0, 0, 'v', false},
		{"\x1b[A", false, 0, 0, 0, 0, 0, 'v', false},
		{"\x1b[u", false, 0, 0, 0, 0, 0, 'v', false},
		{"\x1b[118;0u", false, 0, 0, 0, 0, 0, 'v', false},
		{"\x1b[118;9:4u", false, 0, 0, 0, 0, 0, 'v', false},
	}
	for _, tc := range decCases {
		got, ok := decodeEnhancedKeySeq([]byte(tc.seq))
		if ok != tc.wantOK {
			t.Fatalf("decodeEnhancedKeySeq(%q) ok=%v, want %v (got=%+v)", tc.seq, ok, tc.wantOK, got)
		}
		if !tc.wantOK {
			continue
		}
		if got.codepoint != tc.cp || got.shiftedCodepoint != tc.shifted || got.baseCodepoint != tc.base ||
			got.modBits != tc.modBits || got.eventType != tc.eventType {
			t.Fatalf("decodeEnhancedKeySeq(%q) = %+v, want cp=%d shifted=%d base=%d mod=%d ev=%d",
				tc.seq, got, tc.cp, tc.shifted, tc.base, tc.modBits, tc.eventType)
		}
		if got.matchesASCII(tc.matchByte) != tc.wantMatch {
			t.Fatalf("decodeEnhancedKeySeq(%q).matchesASCII(%q) = %v, want %v",
				tc.seq, tc.matchByte, got.matchesASCII(tc.matchByte), tc.wantMatch)
		}
	}

	// 2. InputRouter Kitty Alt+h / Alt+i modal shortcuts + :3u release swallow (including byte-by-byte splits).
	router := NewInputRouter()
	var gotActs []InputAction
	stream := "\x1b[104;3:1u\x1b[104;3:3u\x1b[105;3:1u\x1b[105;3:3u\x1b[1088:1056:104;3:1u\x1b[1088:1056:104;3:3u\x1b[105;67u"
	for i := 0; i < len(stream); i++ {
		gotActs = append(gotActs, router.Feed([]byte{stream[i]})...)
	}
	wantKinds := []InputActionKind{
		ActionOpenModal,
		ActionOpenMediaModal,
		ActionOpenModal,
		ActionOpenMediaModal,
	}
	if len(gotActs) != len(wantKinds) {
		t.Fatalf("router Kitty Alt+h/Alt+i emitted %d actions (%+v), want %d (%v)", len(gotActs), gotActs, len(wantKinds), wantKinds)
	}
	for i, wk := range wantKinds {
		if gotActs[i].Kind != wk {
			t.Fatalf("action[%d].Kind = %v, want %v", i, gotActs[i].Kind, wk)
		}
	}

	// 3. matchClipboardPasteInput matrix.
	type pasteCase struct {
		in                                                string
		isPaste, isCtrlOnly, pressOnly, relOnly, pressRel bool
	}
	pasteCases := []pasteCase{
		{"\x16", true, true, true, false, false},
		{"\x1bv", true, false, true, false, false},
		{"\x1bV", true, false, true, false, false},
		{"\x1b[118;9u", true, false, true, false, false},
		{"\x1b[118;9:1u", true, false, true, false, false},
		{"\x1b[118;9:3u", true, false, false, true, false},
		{"\x1b[118;9:1u\x1b[118;9:3u", true, false, false, false, true},
		{"\x1b[118;73u", true, false, true, false, false},
		{"\x1b[1084:1052:118;9:1u", true, false, true, false, false},
		{"\x1b[118;5u", true, true, true, false, false},
		{"\x1b[27;5;118~", true, true, true, false, false},
		{"\x1b[118:86;6:1u", true, false, true, false, false},
		{"\x1b[118:86;10:1u", true, false, true, false, false},
		{"\x1b[118;3u", true, false, true, false, false},
		{"\x1b[118:86;4:1u", true, false, true, false, false},
		{"\x1b[118u", false, false, false, false, false},
		{"\x1b[118;2u", false, false, false, false, false},
		{"hello", false, false, false, false, false},
	}
	for _, tc := range pasteCases {
		p, ctrl, po, ro, pr := matchClipboardPasteInput([]byte(tc.in))
		if p != tc.isPaste || ctrl != tc.isCtrlOnly || po != tc.pressOnly || ro != tc.relOnly || pr != tc.pressRel {
			t.Fatalf("matchClipboardPasteInput(%q) = (%v,%v,%v,%v,%v), want (%v,%v,%v,%v,%v)",
				tc.in, p, ctrl, po, ro, pr, tc.isPaste, tc.isCtrlOnly, tc.pressOnly, tc.relOnly, tc.pressRel)
		}
	}

	// 4. findUnmodifiedEnterSpan matrix.
	type enterCase struct {
		in         string
		wantOK     bool
		wantStart  int
		wantEnd    int
	}
	enterCases := []enterCase{
		{"\r", true, 0, 1},
		{"hi\n", true, 2, 3},
		{"\x1b[13u", true, 0, 5},
		{"hi\x1b[13;1:1u", true, 2, 11},
		{"\x1b[13;65u", true, 0, 8},
		{"\x1b[57414;1u", true, 0, 10},
		{"\x1b[27;1;13~", true, 0, 10},
		{"\x1b[10u", true, 0, 5},
		{"\x1b[13;1:1;13u", true, 0, 12},
		{"\x1b\r", false, -1, -1},
		{"\x1b\n", false, -1, -1},
		{"\x1b[13;2u", false, -1, -1},
		{"\x1b[13;3u", false, -1, -1},
		{"\x1b[13;5u", false, -1, -1},
		{"\x1b[13;9u", false, -1, -1},
		{"\x1b[13;1:3u", false, -1, -1},
		{"\x1b[57414;2u", false, -1, -1},
		{"\x1b[27;2;13~", false, -1, -1},
	}
	for _, tc := range enterCases {
		st, en, ok := findUnmodifiedEnterSpan([]byte(tc.in))
		if ok != tc.wantOK || st != tc.wantStart || en != tc.wantEnd {
			t.Fatalf("findUnmodifiedEnterSpan(%q) = (%d,%d,%v), want (%d,%d,%v)",
				tc.in, st, en, ok, tc.wantStart, tc.wantEnd, tc.wantOK)
		}
	}

	// 5. canInterceptPromptInput: inline child mouse (?1002h / ?1003h) MUST NOT disable interception,
	//    while AltScreen (?1049h) and modalActive MUST disable interception.
	tr := NewOutputTracker(24)
	sup := &supervisor{tracker: tr}
	if !sup.canInterceptPromptInput() {
		t.Fatal("canInterceptPromptInput should be true initially")
	}
	tr.Process([]byte("\x1b[?1002h"))
	if !tr.AgyMouseActive() {
		t.Fatal("expected AgyMouseActive=true after ?1002h")
	}
	if !sup.canInterceptPromptInput() {
		t.Fatal("inline ?1002h must NOT block canInterceptPromptInput()")
	}
	tr.Process([]byte("\x1b[?1003h"))
	if !sup.canInterceptPromptInput() {
		t.Fatal("inline ?1003h must NOT block canInterceptPromptInput()")
	}
	tr.Process([]byte("\x1b[?1049h"))
	if sup.canInterceptPromptInput() {
		t.Fatal("AltScreen ?1049h must block canInterceptPromptInput()")
	}
	tr.Process([]byte("\x1b[?1049l"))
	if !sup.canInterceptPromptInput() {
		t.Fatal("leaving AltScreen must re-enable canInterceptPromptInput()")
	}
	sup.modalActive = true
	if sup.canInterceptPromptInput() {
		t.Fatal("modalActive must block canInterceptPromptInput()")
	}

	// 6. parsePastedImagePaths supports file:///... URIs (including percent-encoded spaces).
	tmpDir := t.TempDir()
	spacedPNG := filepath.Join(tmpDir, "My Shot.png")
	secondPNG := filepath.Join(tmpDir, "diagram.png")
	writeTestPNG(t, spacedPNG, 40, 30, color.RGBA{R: 56, G: 189, B: 248, A: 255})
	writeTestPNG(t, secondPNG, 40, 30, color.RGBA{R: 16, G: 185, B: 129, A: 255})
	fileURI1 := (&url.URL{Scheme: "file", Path: spacedPNG}).String()
	fileURI2 := (&url.URL{Scheme: "file", Path: secondPNG}).String()
	if got := parsePastedImagePaths([]byte(fileURI1)); len(got) != 1 || got[0] != spacedPNG {
		t.Fatalf("parsePastedImagePaths(%q) = %v, want [%s]", fileURI1, got, spacedPNG)
	}
	if got := parsePastedImagePaths([]byte(fileURI1 + "\n" + fileURI2)); len(got) != 2 || got[0] != spacedPNG || got[1] != secondPNG {
		t.Fatalf("parsePastedImagePaths(multi file://) = %v, want [%s %s]", got, spacedPNG, secondPNG)
	}
}

func TestKittyPasteModalEnterMouseAndFinderFileURLE2E(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("real PTY Kitty/Finder E2E requires darwin or linux")
	}

	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	mockClipJSON := filepath.Join(tmpDir, "mock-clipboard.json")
	childLog := filepath.Join(tmpDir, "child-rx.log")
	winchLog := filepath.Join(tmpDir, "child-winch.log")

	readChildLog := func() string {
		b, _ := os.ReadFile(childLog)
		return string(b)
	}
	countWinch := func() int {
		b, _ := os.ReadFile(winchLog)
		return bytes.Count(b, []byte("\n"))
	}

	// Prepare distinct test images so each staged paste creates a unique SHA-256 item.
	imgA := filepath.Join(tmpDir, "clip-a.png")
	imgB := filepath.Join(tmpDir, "clip-b.png")
	imgC := filepath.Join(tmpDir, "clip-c.png")
	imgD := filepath.Join(tmpDir, "clip-d.png")
	imgE := filepath.Join(tmpDir, "clip-e.png")
	imgF := filepath.Join(tmpDir, "clip-f.png")
	imgG := filepath.Join(tmpDir, "clip-g.png")
	imgH := filepath.Join(tmpDir, "clip-h.png")
	imgFileURI := filepath.Join(tmpDir, "My URI Shot.png")
	imgFinder := filepath.Join(tmpDir, "finder_photo.png")
	writeTestPNG(t, imgA, 80, 60, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	writeTestPNG(t, imgB, 80, 60, color.RGBA{R: 40, G: 50, B: 60, A: 255})
	writeTestPNG(t, imgC, 80, 60, color.RGBA{R: 70, G: 80, B: 90, A: 255})
	writeTestPNG(t, imgD, 80, 60, color.RGBA{R: 100, G: 110, B: 120, A: 255})
	writeTestPNG(t, imgE, 80, 60, color.RGBA{R: 130, G: 140, B: 150, A: 255})
	writeTestPNG(t, imgF, 80, 60, color.RGBA{R: 160, G: 170, B: 180, A: 255})
	writeTestPNG(t, imgG, 80, 60, color.RGBA{R: 190, G: 200, B: 210, A: 255})
	writeTestPNG(t, imgH, 80, 60, color.RGBA{R: 220, G: 230, B: 240, A: 255})
	writeTestPNG(t, imgFileURI, 96, 64, color.RGBA{R: 56, G: 189, B: 248, A: 255})
	writeTestPNG(t, imgFinder, 128, 96, color.RGBA{R: 16, G: 185, B: 129, A: 255})

	var clipSeq int64
	setMockClip := func(st media.MockClipboardState) {
		t.Helper()
		clipSeq++
		st.ChangeCount = clipSeq
		if err := core.WriteJSONAtomic(mockClipJSON, st); err != nil {
			t.Fatalf("write mock clipboard: %v", err)
		}
	}
	setMockClip(media.MockClipboardState{ImagePath: imgA, Mime: "image/png"})

	t.Setenv("AGY_HUD_DATA_DIR", dataDir)
	t.Setenv("PLUGIN_DATA", dataDir)
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("AGY_HUD_MOCK_CLIPBOARD", mockClipJSON)
	t.Setenv("GO_WANT_PASTE_HELPER", "1")
	t.Setenv("PASTE_HELPER_LOG", childLog)
	t.Setenv("PASTE_HELPER_WINCH_LOG", winchLog)

	const wrapID = "wrap-kitty-e2e"
	const expectedSession = "pending-" + wrapID

	inR, inW := io.Pipe()
	defer func() {
		_ = inW.Close()
		_ = inR.Close()
	}()
	outBuf := &syncBuffer{}
	modalTabCh := make(chan int, 8)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	resCh := make(chan int, 1)
	errCh := make(chan error, 1)
	go func() {
		code, err := Run(ctx, Options{
			AgyBin:                  os.Args[0],
			Args:                    []string{"-test.run=^TestHelperPasteSubmitChild$"},
			WrapID:                  wrapID,
			Stdin:                   inR,
			Stdout:                  outBuf,
			Stderr:                  io.Discard,
			ActionDeps:              actions.ActionDeps{DisableSIGWINCH: true},
			SkipRawMode:             true,
			SkipDSR:                 true,
			Rows:                    24,
			Cols:                    120,
			StageClipboardPaste:     media.StageClipboard,
			StageClipboardFilePaste: media.StageClipboardMatchingBasename,
			StageFilePaste: func(convID, path string) (*core.StagedMediaItem, error) {
				return media.StageFile(convID, path, "pasted")
			},
			ConsumeStagedForSubmit: func(convID string) ([]string, error) {
				return media.ArchiveStagedForNativeSubmitWithWrap(convID, wrapID)
			},
			RunDashboardModalWithTab: func(_ context.Context, _ string, initialTab int, _ io.Reader, _ io.Writer) error {
				modalTabCh <- initialTab
				return nil
			},
			SubmitPasteSettle:  10 * time.Millisecond,
			SubmitPasteTimeout: 150 * time.Millisecond,
		})
		resCh <- code
		errCh <- err
	}()

	waitForCondition(t, 4*time.Second, "PASTE_HELPER_READY", func() bool {
		return strings.Contains(outBuf.String(), "PASTE_HELPER_READY")
	})

	// 1. Kitty Cmd+V variants: \x1b[118;9u, separate press+release, combined press+release,
	//    CapsLock \x1b[118;73u, non-Latin base layout \x1b[1084:1052:118;9:1u + release.
	winchBefore := countWinch()
	_, _ = io.WriteString(inW, "\x1b[118;9u")
	waitForCondition(t, 2*time.Second, "Cmd+V (\\x1b[118;9u) staged", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 1
	})
	waitForCondition(t, 2*time.Second, "nudgePTYRefresh triggered SIGWINCH", func() bool {
		return countWinch() > winchBefore
	})

	// Separate press + release (\x1b[118;9:1u then \x1b[118;9:3u): stages AND swallows :3u!
	setMockClip(media.MockClipboardState{ImagePath: imgB, Mime: "image/png"})
	_, _ = io.WriteString(inW, "\x1b[118;9:1u")
	waitForCondition(t, 2*time.Second, "Cmd+V press staged", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 2
	})
	_, _ = io.WriteString(inW, "\x1b[118;9:3u")

	// Combined press+release in a single write (\x1b[118;9:1u\x1b[118;9:3u).
	setMockClip(media.MockClipboardState{ImagePath: imgC, Mime: "image/png"})
	_, _ = io.WriteString(inW, "\x1b[118;9:1u\x1b[118;9:3u")
	waitForCondition(t, 2*time.Second, "Cmd+V combined press+release staged", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 3
	})

	// CapsLock Cmd+V (\x1b[118;73u).
	setMockClip(media.MockClipboardState{ImagePath: imgD, Mime: "image/png"})
	_, _ = io.WriteString(inW, "\x1b[118;73u")
	waitForCondition(t, 2*time.Second, "Cmd+V CapsLock staged", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 4
	})

	// Non-Latin Russian layout Cmd+V (\x1b[1084:1052:118;9:1u) + separate release.
	setMockClip(media.MockClipboardState{ImagePath: imgE, Mime: "image/png"})
	_, _ = io.WriteString(inW, "\x1b[1084:1052:118;9:1u")
	waitForCondition(t, 2*time.Second, "Cmd+V non-Latin base layout staged", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 5
	})
	_, _ = io.WriteString(inW, "\x1b[1084:1052:118;9:3u")

	// Ctrl+V (\x1b[118;5u & \x1b[27;5;118~), Ctrl+Shift+V (\x1b[118:86;6:1u), Alt+V (\x1b[118;3u).
	setMockClip(media.MockClipboardState{ImagePath: imgF, Mime: "image/png"})
	_, _ = io.WriteString(inW, "\x1b[118;5u")
	waitForCondition(t, 2*time.Second, "Kitty Ctrl+V staged", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 6
	})

	setMockClip(media.MockClipboardState{ImagePath: imgG, Mime: "image/png"})
	_, _ = io.WriteString(inW, "\x1b[27;5;118~")
	waitForCondition(t, 2*time.Second, "modifyOtherKeys Ctrl+V staged", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 7
	})

	setMockClip(media.MockClipboardState{ImagePath: imgH, Mime: "image/png"})
	_, _ = io.WriteString(inW, "\x1b[118:86;6:1u")
	waitForCondition(t, 2*time.Second, "Kitty Ctrl+Shift+V staged", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 8
	})

	if err := media.ClearStaged(expectedSession); err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(inW, "\x1b[118;3u")
	waitForCondition(t, 2*time.Second, "Kitty Alt+V staged", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 1
	})

	// Flush a plain sentinel so any leaked bytes from above would appear before it.
	_, _ = io.WriteString(inW, "MARK_AFTER_KITTY_PASTES")
	waitForCondition(t, 2*time.Second, "MARK_AFTER_KITTY_PASTES received", func() bool {
		return strings.Contains(readChildLog(), "MARK_AFTER_KITTY_PASTES")
	})
	if got := readChildLog(); got != "MARK_AFTER_KITTY_PASTES" {
		t.Fatalf("Kitty paste shortcuts or :3u releases leaked into child PTY: %q", got)
	}
	if err := media.ClearStaged(expectedSession); err != nil {
		t.Fatal(err)
	}

	// 2. Empty clipboard: each Kitty & modifyOtherKeys paste shortcut individually passes raw bytes untouched to child!
	setMockClip(media.MockClipboardState{Text: "just text"})
	for _, seq := range []string{"\x1b[118;9:1u", "\x1b[118;9:3u", "\x1b[118;9:1u\x1b[118;9:3u", "\x1b[118;5u", "\x1b[27;5;118~", "\x1b[118:86;6:1u", "\x1b[118;3u"} {
		markNoImg := len(readChildLog())
		_, _ = io.WriteString(inW, seq)
		waitForCondition(t, 2*time.Second, "no-image paste sequence "+seq+" forwarded untouched", func() bool {
			return strings.Contains(readChildLog()[markNoImg:], seq)
		})
	}
	if items, _ := media.ListStaged(expectedSession); len(items) != 0 {
		t.Fatalf("expected 0 staged items when clipboard has no image, got %+v", items)
	}

	// 3. Vim NORMAL mode: Ctrl+V (\x1b[118;5u and 0x16) each individually pass through, while Cmd+V (\x1b[118;9u) STILL stages!
	setMockClip(media.MockClipboardState{ImagePath: imgA, Mime: "image/png"})
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(expectedSession), core.HudSnapshot{
		ConversationID: expectedSession,
		Status:         &core.StatusLineData{Vim: &core.StatusLineVim{Mode: "NORMAL"}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, ctrlVSeq := range []string{"\x1b[118;5u", "\x16"} {
		markVim := len(readChildLog())
		_, _ = io.WriteString(inW, ctrlVSeq)
		waitForCondition(t, 2*time.Second, "Vim NORMAL Ctrl+V forwarded", func() bool {
			return strings.Contains(readChildLog()[markVim:], ctrlVSeq)
		})
	}
	if items, _ := media.ListStaged(expectedSession); len(items) != 0 {
		t.Fatalf("Ctrl+V in Vim NORMAL mode must not stage, got %+v", items)
	}
	_, _ = io.WriteString(inW, "\x1b[118;9u")
	waitForCondition(t, 2*time.Second, "Cmd+V still stages in Vim NORMAL mode", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 1
	})
	// Restore INSERT mode for remaining checks.
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(expectedSession), core.HudSnapshot{
		ConversationID: expectedSession,
		Status:         &core.StatusLineData{Vim: &core.StatusLineVim{Mode: "INSERT"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := media.ClearStaged(expectedSession); err != nil {
		t.Fatal(err)
	}

	// 4. Kitty CSI u Alt+h (\x1b[104;3:1u + :3u) and Alt+i (\x1b[105;3:1u + :3u) open tabs 0 and 3 and swallow :3u!
	markModal := len(readChildLog())
	wBeforeH := countWinch()
	_, _ = io.WriteString(inW, "\x1b[104;3:1u\x1b[104;3:3u")
	select {
	case tab := <-modalTabCh:
		if tab != 0 {
			t.Fatalf("Kitty Alt+h opened tab %d, want 0", tab)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Kitty Alt+h modal callback")
	}
	waitForCondition(t, 2*time.Second, "Alt+h modal closed and nudged", func() bool {
		return countWinch() > wBeforeH
	})

	wBeforeI := countWinch()
	_, _ = io.WriteString(inW, "\x1b[105;3:1u\x1b[105;3:3u")
	select {
	case tab := <-modalTabCh:
		if tab != 3 {
			t.Fatalf("Kitty Alt+i opened tab %d, want 3", tab)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Kitty Alt+i modal callback")
	}
	waitForCondition(t, 2*time.Second, "Alt+i modal closed and nudged", func() bool {
		return countWinch() > wBeforeI
	})
	_, _ = io.WriteString(inW, "MARK_AFTER_MODALS")
	waitForCondition(t, 2*time.Second, "MARK_AFTER_MODALS received", func() bool {
		return strings.Contains(readChildLog()[markModal:], "MARK_AFTER_MODALS")
	})
	if seg := readChildLog()[markModal:]; strings.Contains(seg, "\x1b[104;") || strings.Contains(seg, "\x1b[105;") {
		t.Fatalf("Kitty Alt+h/Alt+i :3u leaked to child PTY: %q", seg)
	}

	// 5. Inline child mouse tracking (?1002h & ?1003h while !AltScreen) MUST NOT block paste or Enter!
	_, _ = io.WriteString(inW, "EMIT_MOUSE_1002H")
	waitForCondition(t, 2*time.Second, "MOUSE_1002H_ON", func() bool {
		return strings.Contains(outBuf.String(), "MOUSE_1002H_ON")
	})
	_, _ = io.WriteString(inW, "EMIT_MOUSE_1003H")
	waitForCondition(t, 2*time.Second, "MOUSE_1003H_ON", func() bool {
		return strings.Contains(outBuf.String(), "MOUSE_1003H_ON")
	})

	// 6. file:///... URI bracketed paste & Finder public.file-url basename bracketed paste!
	fileURI := (&url.URL{Scheme: "file", Path: imgFileURI}).String()
	markFilePaste := len(readChildLog())
	_, _ = io.WriteString(inW, "\x1b[200~"+fileURI+"\x1b[201~")
	waitForCondition(t, 2*time.Second, "file:/// URI bracketed paste staged under ?1003h", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 1
	})

	finderURI := (&url.URL{Scheme: "file", Path: imgFinder}).String()
	setMockClip(media.MockClipboardState{
		Text:    "finder_photo.png",
		FileURL: finderURI,
	})
	_, _ = io.WriteString(inW, "\x1b[200~finder_photo.png\x1b[201~")
	waitForCondition(t, 2*time.Second, "Finder basename bracketed paste staged", func() bool {
		items, _ := media.ListStaged(expectedSession)
		return len(items) == 2 && items[1].Name == "finder_photo.png"
	})

	// Plain text "foo.png" without matching file-url clipboard MUST pass through untouched!
	_, _ = io.WriteString(inW, "\x1b[200~foo.png\x1b[201~")
	waitForCondition(t, 2*time.Second, "non-matching foo.png passed through", func() bool {
		return strings.Contains(readChildLog()[markFilePaste:], "\x1b[200~foo.png\x1b[201~")
	})
	if seg := readChildLog()[markFilePaste:]; strings.Contains(seg, "My%20URI") || strings.Contains(seg, "finder_photo.png") {
		t.Fatalf("staged file URI / Finder paste leaked to child PTY: %q", seg)
	}

	// 7. Modified Enter & Enter release MUST NOT consume the 2 staged images;
	//    unmodified Kitty Enter (\x1b[13;1:1u) MUST inject BOTH paths sequentially in separate
	//    bracketed pastes before forwarding \x1b[13;1:1u!
	markModEnter := len(readChildLog())
	modEnters := "\x1b[13;2u\x1b[13;3u\x1b\r\x1b[13;5u\x1b[13;9u\x1b[13;1:3u"
	_, _ = io.WriteString(inW, modEnters)
	waitForCondition(t, 2*time.Second, "modified Enter & release forwarded verbatim", func() bool {
		return strings.Contains(readChildLog()[markModEnter:], modEnters)
	})
	if items, _ := media.ListStaged(expectedSession); len(items) != 2 {
		t.Fatalf("modified Enter / release consumed staged media! got %+v", items)
	}
	if strings.Contains(readChildLog()[markModEnter:], "\x1b[200~") {
		t.Fatalf("modified Enter injected bracketed paste: %q", readChildLog()[markModEnter:])
	}

	markKittyEnter := len(readChildLog())
	_, _ = io.WriteString(inW, "PROMPT_TWO\x1b[13;1:1u")
	waitForCondition(t, 2*time.Second, "Kitty Enter injected 2 sequential bracketed pastes", func() bool {
		seg := readChildLog()[markKittyEnter:]
		return strings.Count(seg, "\x1b[200~") == 2 &&
			strings.Count(seg, "\x1b[201~") == 2 &&
			strings.HasSuffix(seg, "\x1b[13;1:1u")
	})
	enterSeg := readChildLog()[markKittyEnter:]
	if !strings.HasPrefix(enterSeg, "PROMPT_TWO\x1b[200~") {
		t.Fatalf("expected PROMPT_TWO before first bracketed paste, got %q", enterSeg)
	}
	// Extract both bracketed paste payloads and verify they are separate valid archived files.
	p1Start := strings.Index(enterSeg, "\x1b[200~") + len("\x1b[200~")
	p1End := strings.Index(enterSeg, "\x1b[201~")
	restAfterP1 := enterSeg[p1End+len("\x1b[201~"):]
	p2Start := strings.Index(restAfterP1, "\x1b[200~") + len("\x1b[200~")
	p2End := strings.Index(restAfterP1, "\x1b[201~")
	path1 := enterSeg[p1Start:p1End]
	path2 := restAfterP1[p2Start:p2End]
	if path1 == path2 || strings.ContainsAny(path1, " \t") || strings.ContainsAny(path2, " \t") {
		t.Fatalf("expected 2 distinct space-free sequential paths, got path1=%q path2=%q", path1, path2)
	}
	for _, ap := range []string{path1, path2} {
		if info, serr := os.Stat(ap); serr != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			t.Fatalf("archived path %q not readable on disk: %v", ap, serr)
		}
	}
	if tail := restAfterP1[p2End+len("\x1b[201~"):]; tail != "\x1b[13;1:1u" {
		t.Fatalf("expected exact Kitty Enter tail \\x1b[13;1:1u, got %q", tail)
	}
	if items, _ := media.ListStaged(expectedSession); len(items) != 0 {
		t.Fatalf("staged tray not cleared after Kitty Enter, got %+v", items)
	}

	// 8. Verify remaining unmodified Enter encodings (\x1b[13u, keypad \x1b[57414;1u, modifyOtherKeys \x1b[27;1;13~).
	for _, enterSeq := range []string{"\x1b[13u", "\x1b[57414;1u", "\x1b[27;1;13~"} {
		setMockClip(media.MockClipboardState{ImagePath: imgA, Mime: "image/png"})
		_, _ = io.WriteString(inW, "\x1b[118;9u")
		waitForCondition(t, 2*time.Second, "re-stage before "+enterSeq, func() bool {
			items, _ := media.ListStaged(expectedSession)
			return len(items) == 1
		})
		mark := len(readChildLog())
		_, _ = io.WriteString(inW, enterSeq)
		waitForCondition(t, 2*time.Second, "enter "+enterSeq+" injected and forwarded", func() bool {
			seg := readChildLog()[mark:]
			return strings.Contains(seg, "\x1b[200~") &&
				strings.Contains(seg, "\x1b[201~") &&
				strings.HasSuffix(seg, enterSeq)
		})
		if items, _ := media.ListStaged(expectedSession); len(items) != 0 {
			t.Fatalf("tray not cleared after %q: %+v", enterSeq, items)
		}
	}

	_, _ = io.WriteString(inW, "EMIT_MOUSE_OFF")
	waitForCondition(t, 2*time.Second, "MOUSE_ALL_OFF", func() bool {
		return strings.Contains(outBuf.String(), "MOUSE_ALL_OFF")
	})
	_, _ = io.WriteString(inW, "EXIT_PASTE_HELPER\n")
	select {
	case code := <-resCh:
		if err := <-errCh; err != nil || code != 0 {
			t.Fatalf("expected clean exit 0, got code=%d err=%v", code, err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for Kitty E2E paste helper exit")
	}
}

func TestParseMediaViewerOpenURIAndMediaViewerModalE2E(t *testing.T) {
	// 1. Unit tests for parseMediaViewerOpenURI across viewer, view, legacy preview, clip/preview, and non-matching URIs.
	type uriCase struct {
		uri    string
		wantOK bool
		wantS  string
		wantID string
	}
	cases := []uriCase{
		{"agy-hud://media/viewer?s=conv-1", true, "conv-1", ""},
		{"agy-hud://media/viewer/img-42?s=conv-1", true, "conv-1", "img-42"},
		{"agy-hud://media/viewer/My%20Shot%231.png?s=conv-2", true, "conv-2", "My Shot#1.png"},
		{"agy-hud://media/view?item=img-7&session=conv-3", true, "conv-3", "img-7"},
		{"agy-hud://media/preview/img-legacy?s=conv-4", true, "conv-4", "img-legacy"},
		{"agy-hud://clip/preview?s=conv-5", true, "conv-5", "clipboard"},
		{"agy-hud://stage/rm/img-1?s=conv-1", false, "", ""},
		{"agy-hud://dashboard/open/media?s=conv-1", false, "", ""},
		{"https://example.com/media/viewer/1", false, "", ""},
	}
	for _, tc := range cases {
		ok, sid, tid := parseMediaViewerOpenURI(tc.uri)
		if ok != tc.wantOK || sid != tc.wantS || tid != tc.wantID {
			t.Fatalf("parseMediaViewerOpenURI(%q) = (%v, %q, %q), want (%v, %q, %q)",
				tc.uri, ok, sid, tid, tc.wantOK, tc.wantS, tc.wantID)
		}
	}

	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("real PTY viewer modal E2E requires darwin or linux")
	}

	// 2. Real-PTY E2E: clicking media/viewer/<id>, legacy media/preview/<id>, clip/preview,
	//    and pressing Alt+i (\x1bi & Kitty \x1b[105;3:1u) invoke RunMediaViewerModal with exact sessionID & targetID,
	//    while Alt+h still invokes RunDashboardModalWithTab!
	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	t.Setenv("AGY_HUD_DATA_DIR", dataDir)
	t.Setenv("PLUGIN_DATA", dataDir)
	t.Setenv("AGY_HUD_CONFIG", "")

	const convID = "conv-viewer-e2e"
	const wrapID = "wrap-viewer-e2e"
	hm := core.PtyHitmap{
		SessionID: convID,
		WrapID:    wrapID,
		Width:     120,
		LineCount: 1,
		Rects: []core.Rect{
			{X: 0, Y: 0, W: 14, H: 1, ID: "stage.preview.1", ActionURI: "agy-hud://media/viewer/Reel%20Shot.png?s=" + convID},
			{X: 16, Y: 0, W: 10, H: 1, ID: "legacy.preview", ActionURI: "agy-hud://media/preview/img-leg?s=" + convID},
			{X: 28, Y: 0, W: 8, H: 1, ID: "clip.preview", ActionURI: "agy-hud://clip/preview?s=" + convID},
		},
		UpdatedAt: time.Now().UTC(),
	}
	if err := core.WriteJSONCompactAtomic(core.PtyHitmapPath(wrapID), hm); err != nil {
		t.Fatalf("write hitmap: %v", err)
	}

	childScript := filepath.Join(tmpDir, "viewer-child.sh")
	scriptBody := fmt.Sprintf(`#!/bin/sh
stty -echo raw 2>/dev/null || true
printf '\033[24;1H\033]7777;hud;%s;1\007[#1 Shot 🔍 ×]  [legacy]    [clip]  READY_VIEWER\r\n'
while IFS= read -r line; do
  clean=$(printf '%%s' "$line" | tr -d '\r')
  case "$clean" in
    EXIT0)
      exit 0
      ;;
    *)
      printf 'RX:%%s\r\n' "$clean"
      ;;
  esac
done
`, convID)
	if err := os.WriteFile(childScript, []byte(scriptBody), 0o755); err != nil {
		t.Fatal(err)
	}

	inR, inW := io.Pipe()
	defer func() {
		_ = inW.Close()
		_ = inR.Close()
	}()
	outBuf := &syncBuffer{}

	type viewerCall struct {
		sessionID string
		targetID  string
	}
	viewerCh := make(chan viewerCall, 8)
	dashCh := make(chan int, 4)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resCh := make(chan int, 1)
	errCh := make(chan error, 1)
	go func() {
		code, err := Run(ctx, Options{
			AgyBin:      "/bin/sh",
			Args:        []string{childScript},
			WrapID:      wrapID,
			Stdin:       inR,
			Stdout:      outBuf,
			Stderr:      io.Discard,
			ActionDeps:  actions.ActionDeps{DisableSIGWINCH: true},
			SkipRawMode: true,
			SkipDSR:     true,
			Rows:        24,
			Cols:        120,
			RunDashboardModalWithTab: func(_ context.Context, _ string, tab int, _ io.Reader, out io.Writer) error {
				dashCh <- tab
				_, _ = io.WriteString(out, "DASH_VIEWER_CLOSED")
				return nil
			},
			RunMediaViewerModal: func(_ context.Context, sessionID, targetID string, in io.Reader, out io.Writer) error {
				_, _ = io.WriteString(out, "\x1b[?1049hVIEWER_OPEN:"+targetID)
				viewerCh <- viewerCall{sessionID: sessionID, targetID: targetID}
				var b [16]byte
				for {
					n, rerr := in.Read(b[:])
					if n > 0 && bytes.Contains(b[:n], []byte("q")) {
						_, _ = io.WriteString(out, "VIEWER_CLOSED\x1b[?1049l")
						return nil
					}
					if rerr != nil {
						return nil
					}
				}
			},
		})
		resCh <- code
		errCh <- err
	}()

	waitForCondition(t, 4*time.Second, "READY_VIEWER", func() bool {
		return strings.Contains(outBuf.String(), "READY_VIEWER")
	})

	expectViewerOpenClose := func(desc, seq, wantTarget string, wantCloses int) {
		t.Helper()
		_, _ = io.WriteString(inW, seq)
		select {
		case got := <-viewerCh:
			if got.sessionID != convID || got.targetID != wantTarget {
				t.Fatalf("%s: got (%q, %q), want (%q, %q)", desc, got.sessionID, got.targetID, convID, wantTarget)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%s: timed out waiting for RunMediaViewerModal", desc)
		}
		_, _ = io.WriteString(inW, "q")
		waitForCondition(t, 3*time.Second, desc+" close", func() bool {
			s := outBuf.String()
			if strings.Count(s, "VIEWER_CLOSED") < wantCloses {
				return false
			}
			idx := strings.LastIndex(s, "VIEWER_CLOSED")
			return idx >= 0 && strings.Contains(s[idx:], SeqEnableClickMouse)
		})
	}

	// HUD was emitted on row 24 followed by \r\n (1 primary scroll) -> live HUD row is 23!
	expectViewerOpenClose("click stage.preview.1", "\x1b[<0;5;23M", "Reel Shot.png", 1)
	expectViewerOpenClose("click legacy media/preview", "\x1b[<0;18;23M", "img-leg", 2)
	expectViewerOpenClose("click clip/preview", "\x1b[<0;30;23M", "clipboard", 3)
	expectViewerOpenClose("legacy Alt+i", "\x1bi", "", 4)
	expectViewerOpenClose("Kitty CSI-u Alt+i", "\x1b[105;3:1u\x1b[105;3:3u", "", 5)

	// Alt+h still opens Dashboard tab 0!
	_, _ = io.WriteString(inW, "\x1bh")
	select {
	case tab := <-dashCh:
		if tab != 0 {
			t.Fatalf("Alt+h opened dashboard tab %d, want 0", tab)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Alt+h dashboard modal")
	}
	waitForCondition(t, 3*time.Second, "Alt+h dashboard close mouse restore", func() bool {
		s := outBuf.String()
		idx := strings.LastIndex(s, "DASH_VIEWER_CLOSED")
		return idx >= 0 && strings.Contains(s[idx:], SeqEnableClickMouse)
	})

	_, _ = io.WriteString(inW, "EXIT0\n")
	select {
	case code := <-resCh:
		if err := <-errCh; err != nil || code != 0 {
			t.Fatalf("expected clean exit 0, got code=%d err=%v", code, err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for viewer child exit")
	}
}
