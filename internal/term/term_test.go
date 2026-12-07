package term

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

func TestParseSGRMouseEvents(t *testing.T) {
	tests := []struct {
		name       string
		raw        string
		wantBtn    MouseButton
		wantAction MouseAction
		wantX      int
		wantY      int
		wantShift  bool
		wantAlt    bool
		wantCtrl   bool
	}{
		{
			name:       "left press top-left 1,1 -> 0,0",
			raw:        "\x1b[<0;1;1M",
			wantBtn:    MouseButtonLeft,
			wantAction: MouseActionPress,
			wantX:      0,
			wantY:      0,
		},
		{
			name:       "left release at 24,2 -> 23,1",
			raw:        "\x1b[<0;24;2m",
			wantBtn:    MouseButtonLeft,
			wantAction: MouseActionRelease,
			wantX:      23,
			wantY:      1,
		},
		{
			name:       "middle press",
			raw:        "\x1b[<1;10;5M",
			wantBtn:    MouseButtonMiddle,
			wantAction: MouseActionPress,
			wantX:      9,
			wantY:      4,
		},
		{
			name:       "right press with Shift+Ctrl",
			raw:        "\x1b[<22;40;2M", // 2 (right) + 4 (shift) + 16 (ctrl) = 22
			wantBtn:    MouseButtonRight,
			wantAction: MouseActionPress,
			wantX:      39,
			wantY:      1,
			wantShift:  true,
			wantCtrl:   true,
		},
		{
			name:       "left drag motion",
			raw:        "\x1b[<32;15;3M", // 0 (left) + 32 (motion)
			wantBtn:    MouseButtonLeft,
			wantAction: MouseActionDrag,
			wantX:      14,
			wantY:      2,
		},
		{
			name:       "hover motion (?1003h + ?1006h no button pressed)",
			raw:        "\x1b[<35;52;1M", // 3 (none) + 32 (motion) = 35
			wantBtn:    MouseButtonNone,
			wantAction: MouseActionMotion,
			wantX:      51,
			wantY:      0,
		},
		{
			name:       "wheel up",
			raw:        "\x1b[<64;12;8M",
			wantBtn:    MouseButtonWheelUp,
			wantAction: MouseActionWheelUp,
			wantX:      11,
			wantY:      7,
		},
		{
			name:       "wheel down with Alt",
			raw:        "\x1b[<73;12;8M", // 65 (wheel down) + 8 (alt) = 73
			wantBtn:    MouseButtonWheelDown,
			wantAction: MouseActionWheelDown,
			wantX:      11,
			wantY:      7,
			wantAlt:    true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			evs := ParseAll([]byte(tc.raw))
			if len(evs) != 1 {
				t.Fatalf("got %d events, want 1: %+v", len(evs), evs)
			}
			ev := evs[0]
			if ev.Kind != EventMouse {
				t.Fatalf("got kind %v, want EventMouse", ev.Kind)
			}
			m := ev.Mouse
			if m.Button != tc.wantBtn || m.Action != tc.wantAction {
				t.Errorf("got button=%v action=%v, want button=%v action=%v", m.Button, m.Action, tc.wantBtn, tc.wantAction)
			}
			if m.X != tc.wantX || m.Y != tc.wantY {
				t.Errorf("got coords (%d,%d), want (%d,%d)", m.X, m.Y, tc.wantX, tc.wantY)
			}
			if m.Shift != tc.wantShift || m.Alt != tc.wantAlt || m.Ctrl != tc.wantCtrl {
				t.Errorf("got mods shift=%v alt=%v ctrl=%v, want shift=%v alt=%v ctrl=%v",
					m.Shift, m.Alt, m.Ctrl, tc.wantShift, tc.wantAlt, tc.wantCtrl)
			}
		})
	}
}

func TestParseKeySequences(t *testing.T) {
	stream := strings.Join([]string{
		"\x1b[A",  // Up
		"\x1b[B",  // Down
		"\x1b[C",  // Right
		"\x1b[D",  // Left
		"\x1bOA",  // SS3 Up
		"\t",      // Tab
		"\x1b[Z",  // Shift+Tab
		"\r\n",    // Enter (coalesced)
		" ",       // Space
		"hjkl",    // vim nav
		"1234",    // tabs
		"xdcuptq", // action keys
		"\x03",    // Ctrl+C
		"\x1b",    // Trailing standalone Esc
	}, "")

	evs := ParseAll([]byte(stream))
	wantCodes := []KeyCode{
		KeyUp, KeyDown, KeyRight, KeyLeft, KeyUp,
		KeyTab, KeyShiftTab, KeyEnter, KeySpace,
		KeyRune, KeyRune, KeyRune, KeyRune,
		KeyRune, KeyRune, KeyRune, KeyRune,
		KeyRune, KeyRune, KeyRune, KeyRune, KeyRune, KeyRune, KeyRune,
		KeyCtrlC, KeyEsc,
	}

	if len(evs) != len(wantCodes) {
		t.Fatalf("got %d events, want %d", len(evs), len(wantCodes))
	}
	for i, wc := range wantCodes {
		if evs[i].Kind != EventKey {
			t.Fatalf("event[%d] kind=%v, want EventKey", i, evs[i].Kind)
		}
		if evs[i].Key.Code != wc {
			t.Errorf("event[%d] code=%v (rune=%q), want %v", i, evs[i].Key.Code, evs[i].Key.Rune, wc)
		}
	}
}

func TestStartInputReaderSplitSequencesAndEscTimeout(t *testing.T) {
	pr, pw := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch := StartInputReader(ctx, pr)

	go func() {
		// Send SGR mouse sequence split across 3 writes
		_, _ = pw.Write([]byte("\x1b[<"))
		time.Sleep(5 * time.Millisecond)
		_, _ = pw.Write([]byte("0;18;"))
		time.Sleep(5 * time.Millisecond)
		_, _ = pw.Write([]byte("2M"))
		// Send lone ESC and pause > 30ms so timer flushes KeyEsc
		_, _ = pw.Write([]byte("\x1b"))
		time.Sleep(45 * time.Millisecond)
		_, _ = pw.Write([]byte("q"))
		_ = pw.Close()
	}()

	var got []InputEvent
	for ev := range ch {
		got = append(got, ev)
	}
	if len(got) != 3 {
		t.Fatalf("got %d events, want 3: %+v", len(got), got)
	}
	if got[0].Kind != EventMouse || got[0].Mouse.X != 17 || got[0].Mouse.Y != 1 {
		t.Errorf("event[0] = %+v, want mouse at (17,1)", got[0])
	}
	if got[1].Kind != EventKey || got[1].Key.Code != KeyEsc {
		t.Errorf("event[1] = %+v, want KeyEsc", got[1])
	}
	if got[2].Kind != EventKey || got[2].Key.Rune != 'q' {
		t.Errorf("event[2] = %+v, want rune 'q'", got[2])
	}
}

func TestScreenSyncOutputAndCleanup(t *testing.T) {
	var buf bytes.Buffer
	scr := NewScreen(&buf)

	if err := scr.Enter(true, true, true); err != nil {
		t.Fatalf("Enter: %v", err)
	}
	enterOut := buf.String()
	for _, seq := range []string{SeqAltScreenEnter, SeqCursorHide, SeqMouseEnableAll} {
		if !strings.Contains(enterOut, seq) {
			t.Errorf("Enter output missing %q", seq)
		}
	}

	buf.Reset()
	if err := scr.RenderLinesSync([]string{"\x1b[32m✦ Pro\x1b[0m", "Line 2"}, 20, 2); err != nil {
		t.Fatalf("RenderLinesSync: %v", err)
	}
	frameOut := buf.String()
	if !strings.HasPrefix(frameOut, SeqSyncBegin) || !strings.HasSuffix(frameOut, SeqSyncEnd) {
		t.Errorf("frame not wrapped in DEC 2026 sync markers: %q", frameOut)
	}
	if !strings.Contains(frameOut, "\x1b[1;1H") || !strings.Contains(frameOut, "\x1b[2;1H") {
		t.Errorf("frame missing explicit 1-based row cursor positioning: %q", frameOut)
	}

	buf.Reset()
	if err := scr.Cleanup(); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	cleanOut := buf.String()
	for _, seq := range []string{SeqMouseDisableAll, SeqCursorShow, SeqAltScreenLeave} {
		if !strings.Contains(cleanOut, seq) {
			t.Errorf("Cleanup output missing %q", seq)
		}
	}

	// Idempotent second Cleanup writes nothing.
	buf.Reset()
	_ = scr.Cleanup()
	if buf.Len() != 0 {
		t.Errorf("second Cleanup wrote %d bytes, want 0", buf.Len())
	}
}

func TestOSC52AndANSIWidthHelpers(t *testing.T) {
	t.Setenv("TMUX", "")
	osc := EncodeOSC52("hello")
	if osc != "\x1b]52;c;aGVsbG8=\x07" {
		t.Errorf("got %q, want standard OSC 52", osc)
	}

	t.Setenv("TMUX", "/tmp/tmux-1000/default,123,0")
	tmuxOsc := EncodeOSC52("hello")
	if !strings.HasPrefix(tmuxOsc, "\x1bPtmux;") {
		t.Errorf("expected tmux passthrough wrapper, got %q", tmuxOsc)
	}

	styled := "\x1b[38;2;56;189;248m✦ 中文\x1b[0m"
	if got := StripANSI(styled); got != "✦ 中文" {
		t.Errorf("StripANSI = %q, want %q", got, "✦ 中文")
	}
	// '✦' (1) + ' ' (1) + '中' (2) + '文' (2) = 6 cells
	if w := VisibleWidth(styled); w != 6 {
		t.Errorf("VisibleWidth = %d, want 6", w)
	}
	trunc := TruncateANSI(styled, 4)
	if VisibleWidth(trunc) != 4 {
		t.Errorf("TruncateANSI width = %d, want 4 (%q)", VisibleWidth(trunc), trunc)
	}
	hl := HighlightCellSpan("  [◈ Std ▾]  ", 2, 9, "\x1b[7m")
	if !strings.Contains(hl, "\x1b[7m[◈ Std ▾]\x1b[0m") {
		t.Errorf("HighlightCellSpan explicit = %q", hl)
	}
	hlDefault := HighlightCellSpan("  [◈ Std ▾]  ", 2, 9, "")
	if !strings.Contains(hlDefault, "\x1b[1;4m[◈ Std ▾]\x1b[22;24m") || strings.Contains(hlDefault, "\x1b[7") || strings.Contains(hlDefault, "\x1b[48;") {
		t.Errorf("HighlightCellSpan default = %q, want bold+underline closing with \\x1b[22;24m without reverse/bg", hlDefault)
	}
}

func TestPaneControllerMultiplexers(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)

	var recorded [][]string
	env := map[string]string{
		"TMUX":      "/tmp/tmux-501/default,42,0",
		"TMUX_PANE": "%1",
	}
	ctl := &PaneController{
		EnvLookup: func(k string) string { return env[k] },
		Runner: func(_ context.Context, name string, args ...string) (string, error) {
			cmd := append([]string{name}, args...)
			recorded = append(recorded, cmd)
			if len(args) > 0 && args[0] == "split-window" {
				return "%9", nil
			}
			return "", nil
		},
	}

	info := ctl.Detect()
	if info.Kind != MuxTmux || info.CallerPaneID != "%1" {
		t.Fatalf("Detect = %+v, want tmux %%1", info)
	}

	// 1. Spawn dock split
	res, err := ctl.SpawnOrToggleDock("/usr/local/bin/antigravity-hud", "conv-123", 2)
	if err != nil {
		t.Fatalf("SpawnOrToggleDock (spawn): %v", err)
	}
	if res.Action != "spawned" || res.DockPaneID != "%9" || res.CallerPaneID != "%1" {
		t.Fatalf("unexpected spawn result: %+v", res)
	}

	// 2. ResizePane -> 12 rows (drawer open)
	if err := ctl.ResizePane("%9", 12); err != nil {
		t.Fatalf("ResizePane: %v", err)
	}

	// 3. RefocusCallerPane -> <2ms select-pane -t %1
	if err := ctl.RefocusCallerPane("%1"); err != nil {
		t.Fatalf("RefocusCallerPane: %v", err)
	}

	// 4. OpenPopup -> display-popup -E -w 88% -h 82%
	if err := ctl.OpenPopup("/usr/local/bin/antigravity-hud", "dashboard"); err != nil {
		t.Fatalf("OpenPopup: %v", err)
	}

	// 5. Second SpawnOrToggleDock closes active dock pane %9
	res2, err := ctl.SpawnOrToggleDock("/usr/local/bin/antigravity-hud", "conv-123", 2)
	if err != nil {
		t.Fatalf("SpawnOrToggleDock (toggle close): %v", err)
	}
	if res2.Action != "closed" {
		t.Fatalf("got action %q, want closed", res2.Action)
	}

	joined := ""
	for _, c := range recorded {
		joined += strings.Join(c, " ") + "\n"
	}
	for _, expect := range []string{
		"tmux split-window -v -d -l 2",
		"tmux resize-pane -t %9 -y 12",
		"tmux select-pane -t %1",
		"tmux display-popup -E -w 88% -h 82% -- /usr/local/bin/antigravity-hud dashboard",
		"tmux kill-pane -t %9",
	} {
		if !strings.Contains(joined, expect) {
			t.Errorf("recorded commands missing %q;\ngot:\n%s", expect, joined)
		}
	}
}

func TestWezTermKittyNegativeResizeDeltaAndHostilePaneIDs(t *testing.T) {
	var wezCmds []string
	wezCtl := &PaneController{
		EnvLookup: func(k string) string {
			if k == "WEZTERM_PANE" {
				return "7"
			}
			return ""
		},
		Runner: func(_ context.Context, name string, args ...string) (string, error) {
			wezCmds = append(wezCmds, name+" "+strings.Join(args, " "))
			return "", nil
		},
	}
	if err := wezCtl.ResizePaneDelta("9", 12, 10); err != nil {
		t.Fatalf("WezTerm expand: %v", err)
	}
	if err := wezCtl.ResizePaneDelta("9", 2, -10); err != nil {
		t.Fatalf("WezTerm shrink: %v", err)
	}
	if len(wezCmds) != 2 ||
		wezCmds[0] != "wezterm cli adjust-pane-size --amount 10 --pane-id 9 Up" ||
		wezCmds[1] != "wezterm cli adjust-pane-size --amount 10 --pane-id 9 Down" {
		t.Fatalf("unexpected WezTerm resize commands: %+v", wezCmds)
	}

	var kittyCmds []string
	kittyCtl := &PaneController{
		EnvLookup: func(k string) string {
			switch k {
			case "KITTY_WINDOW_ID":
				return "3"
			case "KITTY_LISTEN_ON":
				return "unix:/tmp/kitty"
			default:
				return ""
			}
		},
		Runner: func(_ context.Context, name string, args ...string) (string, error) {
			kittyCmds = append(kittyCmds, name+" "+strings.Join(args, " "))
			return "", nil
		},
	}
	_ = kittyCtl.ResizePaneDelta("4", 12, 10)
	_ = kittyCtl.ResizePaneDelta("4", 2, -10)
	if len(kittyCmds) != 2 ||
		!strings.Contains(kittyCmds[0], "--increment=10") ||
		!strings.Contains(kittyCmds[1], "--increment=-10") {
		t.Fatalf("unexpected Kitty resize commands: %+v", kittyCmds)
	}

	// Hostile pane IDs must be rejected across multiplexers.
	for _, bad := range []string{"-h", "--help", "%1;rm", "pane space", "abc\ndef", ""} {
		if IsSafePaneID(MuxTmux, bad) {
			t.Errorf("expected MuxTmux to reject hostile pane ID %q", bad)
		}
		if IsSafePaneID(MuxWezTerm, bad) {
			t.Errorf("expected MuxWezTerm to reject hostile pane ID %q", bad)
		}
	}
	if IsSafePaneID(MuxWezTerm, "%1") {
		t.Error("expected MuxWezTerm to require numeric pane ID")
	}
	if err := wezCtl.RefocusCallerPane("--evil"); err == nil {
		t.Error("expected RefocusCallerPane to reject flag-like pane ID")
	}
}

func TestEmojiZWJAPCAndOSC8Truncation(t *testing.T) {
	// ⚡ (U+26A1) = 2 cells, 👩‍💻 (ZWJ) = 2 cells, ⚙ = 1 cell, ⚙️ = 2 cells
	if w := VisibleWidth("⚡"); w != 2 {
		t.Errorf("VisibleWidth(⚡) = %d, want 2", w)
	}
	if w := VisibleWidth("👩‍💻"); w != 2 {
		t.Errorf("VisibleWidth(👩‍💻) = %d, want 2", w)
	}
	if w := VisibleWidth("⚙"); w != 1 {
		t.Errorf("VisibleWidth(⚙) = %d, want 1", w)
	}
	if w := VisibleWidth("⚙️"); w != 2 {
		t.Errorf("VisibleWidth(⚙️) = %d, want 2", w)
	}

	// Kitty Graphics APC escape has 0 visible width
	apc := "\x1b_Ga=T,f=100;iVBORw0KGgo=\x1b\\OK"
	if got := StripANSI(apc); got != "OK" {
		t.Errorf("StripANSI(APC) = %q, want OK", got)
	}
	if w := VisibleWidth(apc); w != 2 {
		t.Errorf("VisibleWidth(APC) = %d, want 2", w)
	}

	// Mid-OSC8 truncation must emit closing \x1b]8;;\x07 so hyperlinks never bleed!
	osc8 := "\x1b]8;id=p1;https://example.com\x07HelloWorld\x1b]8;;\x07"
	cut := TruncateANSI(osc8, 5)
	if !strings.Contains(cut, "\x1b]8;;\x07") {
		t.Errorf("expected TruncateANSI to close open OSC 8 link, got %q", cut)
	}
	if StripANSI(cut) != "Hello" {
		t.Errorf("StripANSI(cut) = %q, want Hello", StripANSI(cut))
	}
}

func TestWatchPathsAtomicWrite(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "state.json")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch, err := WatchPaths(ctx, target)
	if err != nil {
		t.Fatalf("WatchPaths: %v", err)
	}

	if err := core.WriteJSONAtomic(target, map[string]string{"hello": "world"}); err != nil {
		t.Fatalf("WriteJSONAtomic: %v", err)
	}

	select {
	case <-ch:
		// Woke up immediately via kernel event!
	case <-time.After(1500 * time.Millisecond):
		t.Fatal("timed out waiting for WatchPaths notification on atomic write")
	}
}

func TestResolveTmuxBinaryAndMockRunnerName(t *testing.T) {
	dir := t.TempDir()
	fakeTmux := filepath.Join(dir, "tmux")
	if err := os.WriteFile(fakeTmux, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if got := ResolveTmuxBinary(); got != fakeTmux {
		t.Fatalf("ResolveTmuxBinary() = %q, want %q", got, fakeTmux)
	}
	ctl := &PaneController{
		Runner: func(_ context.Context, _ string, _ ...string) (string, error) { return "", nil },
	}
	if got := ctl.tmuxBinary(); got != "tmux" {
		t.Fatalf("mocked Runner tmuxBinary() = %q, want \"tmux\"", got)
	}
}

func TestUnderlineCellSpanAndHighlightSGRPreservation(t *testing.T) {
	// 1. Multi-color RGB pill with interior \x1b[0m, \x1b[m, \x1b[24m, and combined \x1b[0;38;2;...m resets.
	// Plain text: "│ [◈ Std ▾] │" (cols: │=0, ' '=1, [=2, ◈=3, ' '=4, S=5, t=6, d=7, ' '=8, ▾=9, ]=10, ' '=11, │=12)
	multiColorLine := "\x1b[38;2;100;116;139m│ " +
		"\x1b[38;2;148;163;184m[\x1b[0m" +
		"\x1b[38;2;56;189;248m◈ \x1b[0;38;2;52;211;153mStd\x1b[m" +
		"\x1b[38;2;0;24;212m \x1b[24m▾" +
		"\x1b[38;2;148;163;184m]\x1b[38;2;100;116;139m │\x1b[0m"

	ul := UnderlineCellSpan(multiColorLine, 2, 9)
	if StripANSI(ul) != StripANSI(multiColorLine) {
		t.Fatalf("UnderlineCellSpan altered visible text: got %q, want %q", StripANSI(ul), StripANSI(multiColorLine))
	}
	if strings.Contains(ul, "\x1b[48;") || strings.Contains(ul, "\x1b[7m") {
		t.Fatalf("UnderlineCellSpan emitted forbidden bg/reverse SGR: %q", ul)
	}
	// Must re-assert \x1b[4m after interior \x1b[0m, \x1b[0;38;2;52;211;153m, \x1b[m, and \x1b[24m,
	// and MUST NOT falsely re-assert after \x1b[38;2;0;24;212m (0 and 24 are RGB channels, not SGR resets!).
	for _, want := range []string{
		"\x1b[4m[",
		"\x1b[0m\x1b[4m",
		"\x1b[0;38;2;52;211;153m\x1b[4m",
		"\x1b[m\x1b[4m",
		"\x1b[24m\x1b[4m▾",
		"]\x1b[24m\x1b[38;2;100;116;139m │",
	} {
		if !strings.Contains(ul, want) {
			t.Errorf("UnderlineCellSpan missing %q in:\n%q", want, ul)
		}
	}
	if strings.Contains(ul, "\x1b[38;2;0;24;212m\x1b[4m") {
		t.Errorf("UnderlineCellSpan falsely treated RGB 0/24 channels as SGR reset:\n%q", ul)
	}

	// 2. Trailing foreground preservation: continuous color across span closes with \x1b[24m (NOT \x1b[0m)
	// so trailing border keeps its foreground color!
	contLine := "\x1b[38;2;100;116;139m│ [Copy] │"
	ulCont := UnderlineCellSpan(contLine, 2, 6)
	wantCont := "\x1b[38;2;100;116;139m│ \x1b[4m[Copy]\x1b[24m │"
	if ulCont != wantCont {
		t.Fatalf("UnderlineCellSpan trailing fg:\ngot  %q\nwant %q", ulCont, wantCont)
	}
	if strings.Contains(ulCont, "\x1b[0m") {
		t.Fatalf("UnderlineCellSpan emitted \\x1b[0m instead of \\x1b[24m: %q", ulCont)
	}

	// Default HighlightCellSpan (\x1b[1;4m) also preserves trailing fg via \x1b[22;24m and re-asserts across \x1b[0;38;2;...m!
	hlCont := HighlightCellSpan(contLine, 2, 6, "")
	wantHLCont := "\x1b[38;2;100;116;139m│ \x1b[1;4m[Copy]\x1b[22;24m │"
	if hlCont != wantHLCont {
		t.Fatalf("HighlightCellSpan default trailing fg:\ngot  %q\nwant %q", hlCont, wantHLCont)
	}
	hlMulti := HighlightCellSpan("\x1b[38;2;56;189;248mA\x1b[0;38;2;52;211;153mB\x1b[38;2;100;116;139mC", 0, 2, "")
	if !strings.Contains(hlMulti, "\x1b[0;38;2;52;211;153m\x1b[1;4mB\x1b[22;24m") {
		t.Fatalf("HighlightCellSpan failed to re-assert across combined reset: %q", hlMulti)
	}

	// 3. CJK wide glyphs (2 cells each) + emoji:
	// "│ [简中] [日本語] │":
	// cols: │(0) ' '(1) [(2) 简(3..4) 中(5..6) ](7) ' '(8) [(9) 日(10..11) 本(12..13) 語(14..15) ](16) ' '(17) │(18)
	cjkLine := "\x1b[38;2;148;163;184m│ \x1b[38;2;52;211;153m[简中]\x1b[0m \x1b[38;2;56;189;248m[日本語]\x1b[38;2;148;163;184m │\x1b[0m"
	ulCJK := UnderlineCellSpan(cjkLine, 9, 8) // "[日本語]" = 1+2+2+2+1 = 8 cells at col 9
	if StripANSI(ulCJK) != StripANSI(cjkLine) {
		t.Fatalf("CJK UnderlineCellSpan altered text: %q", StripANSI(ulCJK))
	}
	if !strings.Contains(ulCJK, "\x1b[38;2;56;189;248m\x1b[4m[日本語]\x1b[24m\x1b[38;2;148;163;184m │") {
		t.Fatalf("CJK UnderlineCellSpan misaligned span:\ngot %q", ulCJK)
	}
	if strings.Contains(ulCJK, "\x1b[4m[简中]") {
		t.Fatalf("CJK UnderlineCellSpan accidentally underlined preceding pill: %q", ulCJK)
	}

	// 4. Concatenated multi-CSI hover prefixes (e.g. zen-mono "\x1b[1m\x1b[4m" and Dashboard "\x1b[1;38;2;125;211;252m\x1b[4m").
	zenPrefix := "\x1b[1m\x1b[4m"
	hlZen := HighlightCellSpan("\x1b[38;2;100;116;139m│ [A\x1b[24mB\x1b[22mC] │", 2, 5, zenPrefix)
	wantZen := "\x1b[38;2;100;116;139m│ " + zenPrefix + "[A\x1b[24m" + zenPrefix + "B\x1b[22m" + zenPrefix + "C]\x1b[22;24m │"
	if hlZen != wantZen {
		t.Fatalf("HighlightCellSpan concatenated zen-mono:\ngot  %q\nwant %q", hlZen, wantZen)
	}
	dashPrefix := "\x1b[1;38;2;125;211;252m\x1b[4m"
	hlDash := HighlightCellSpan("│ [X\x1b[24mY\x1b[0;38;2;52;211;153mZ] │", 2, 5, dashPrefix)
	wantDash := "│ " + dashPrefix + "[X\x1b[24m" + dashPrefix + "Y\x1b[0;38;2;52;211;153m" + dashPrefix + "Z]\x1b[0m │"
	if hlDash != wantDash {
		t.Fatalf("HighlightCellSpan concatenated dashboard prefix:\ngot  %q\nwant %q", hlDash, wantDash)
	}

	// 5. Out-of-bounds / empty spans are no-ops.
	if got := UnderlineCellSpan(contLine, -1, 4); got != contLine {
		t.Fatalf("negative startCol mutated line: %q", got)
	}
	if got := UnderlineCellSpan(contLine, 2, 0); got != contLine {
		t.Fatalf("zero spanW mutated line: %q", got)
	}
}

func TestParseKittyCSIuModifyOtherKeysAndReleaseSuppression(t *testing.T) {
	t.Run("single sequences", func(t *testing.T) {
		tests := []struct {
			name      string
			raw       string
			wantCount int
			wantKey   KeyEvent
		}{
			{
				name:      "Kitty CSI u Esc",
				raw:       "\x1b[27u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyEsc},
			},
			{
				name:      "Kitty CSI u Enter",
				raw:       "\x1b[13u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyEnter},
			},
			{
				name:      "Kitty CSI u KP_ENTER",
				raw:       "\x1b[57414u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyEnter},
			},
			{
				name:      "Kitty CSI u Tab",
				raw:       "\x1b[9u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyTab},
			},
			{
				name:      "Kitty CSI u Shift+Tab",
				raw:       "\x1b[9;2u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyShiftTab, Shift: true},
			},
			{
				name:      "Kitty CSI u Backspace",
				raw:       "\x1b[127u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyBackspace},
			},
			{
				name:      "Kitty CSI u Space",
				raw:       "\x1b[32u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeySpace, Rune: ' '},
			},
			{
				name:      "Kitty CSI u plus sign",
				raw:       "\x1b[43;1u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyRune, Rune: '+'},
			},
			{
				name:      "Kitty CSI u Shift+= resolves shifted +",
				raw:       "\x1b[61:43;2u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyRune, Rune: '+', Shift: true},
			},
			{
				name:      "Kitty CSI u Ctrl+C",
				raw:       "\x1b[99;5u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyCtrlC, Ctrl: true, Rune: 'c'},
			},
			{
				name:      "Kitty CSI u Ctrl+C via base layout key",
				raw:       "\x1b[1089::99;5u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyCtrlC, Ctrl: true, Rune: 'c'},
			},
			{
				name:      "Kitty CSI u CapsLock+NumLock masked off",
				raw:       "\x1b[113;193u", // 1 + 64 (CapsLock) + 128 (NumLock)
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyRune, Rune: 'q'},
			},
			{
				name:      "Kitty CSI u Ctrl+C with NumLock masked",
				raw:       "\x1b[99;133u", // 1 + 4 (Ctrl) + 128 (NumLock)
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyCtrlC, Ctrl: true, Rune: 'c'},
			},
			{
				name:      "Kitty CSI u with text param ignored",
				raw:       "\x1b[113;1:1;113u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyRune, Rune: 'q'},
			},
			{
				name:      "Kitty CSI u press + release suppresses release",
				raw:       "\x1b[113;1:1u\x1b[113;1:3u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyRune, Rune: 'q'},
			},
			{
				name:      "Kitty CSI u Esc release ignored",
				raw:       "\x1b[27;1:3u",
				wantCount: 0,
			},
			{
				name:      "Kitty arrow release ignored",
				raw:       "\x1b[1;1:3D",
				wantCount: 0,
			},
			{
				name:      "Kitty Delete release ignored",
				raw:       "\x1b[3;1:3~",
				wantCount: 0,
			},
			{
				name:      "Kitty Home/End release ignored",
				raw:       "\x1b[1;1:3H\x1b[1;1:3F",
				wantCount: 0,
			},
			{
				name:      "Kitty arrow repeat with Ctrl preserved",
				raw:       "\x1b[1;5:2C",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyRight, Ctrl: true},
			},
			{
				name:      "Kitty functional Delete",
				raw:       "\x1b[57349u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyDelete},
			},
			{
				name:      "Kitty functional Left/Right/Up/Down/PageUp/PageDown/Home/End",
				raw:       "\x1b[57350u",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyLeft},
			},
			{
				name:      "Kitty PUA modifier-only key ignored",
				raw:       "\x1b[57441u",
				wantCount: 0,
			},
			{
				name:      "xterm modifyOtherKeys Esc",
				raw:       "\x1b[27;1;27~",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyEsc},
			},
			{
				name:      "xterm modifyOtherKeys Ctrl+C",
				raw:       "\x1b[27;5;99~",
				wantCount: 1,
				wantKey:   KeyEvent{Code: KeyCtrlC, Ctrl: true, Rune: 'c'},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				evs := ParseAll([]byte(tc.raw))
				if len(evs) != tc.wantCount {
					t.Fatalf("ParseAll(%q) got %d events, want %d: %+v", tc.raw, len(evs), tc.wantCount, evs)
				}
				if tc.wantCount == 0 {
					return
				}
				if evs[0].Kind != EventKey {
					t.Fatalf("got kind %v, want EventKey", evs[0].Kind)
				}
				if evs[0].Key != tc.wantKey {
					t.Fatalf("got key %+v, want %+v", evs[0].Key, tc.wantKey)
				}
			})
		}
	})

	t.Run("functional navigation codepoints stream", func(t *testing.T) {
		stream := "\x1b[57350u\x1b[57351u\x1b[57352u\x1b[57353u\x1b[57354u\x1b[57355u\x1b[57356u\x1b[57357u"
		evs := ParseAll([]byte(stream))
		want := []KeyCode{KeyLeft, KeyRight, KeyUp, KeyDown, KeyPageUp, KeyPageDown, KeyHome, KeyEnd}
		if len(evs) != len(want) {
			t.Fatalf("got %d events, want %d: %+v", len(evs), len(want), evs)
		}
		for i, code := range want {
			if evs[i].Kind != EventKey || evs[i].Key.Code != code {
				t.Errorf("evs[%d] = %+v, want %v", i, evs[i], code)
			}
		}
	})
}
