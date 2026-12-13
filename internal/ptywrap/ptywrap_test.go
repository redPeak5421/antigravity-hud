package ptywrap

import (
	"bytes"; "context"; "fmt"; "io"; "os"; "os/signal"; "path/filepath"; "runtime"; "strings"; "sync"; "sync/atomic"; "testing"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/actions"; "github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/term"
)

func TestPTYChildHelper(t *testing.T) {
	if os.Getenv("AGY_PTYWRAP_HELPER") != "1" { return }
	if sigWINCH != nil {
		sigCh := make(chan os.Signal, 16); signal.Notify(sigCh, sigWINCH)
		go func() { for range sigCh { _, _ = io.WriteString(os.Stdout, "SIGWINCH\n") } }()
	}
	if os.Getenv("AGY_PTYWRAP_HELPER_ALTMOUSE") == "1" {
		_, _ = io.WriteString(os.Stdout, "\x1b[?1049h\x1b[?1002h\x1b[?1006h\x1b[?9001h\x1b[H\x1b[2J\x1b[10;1H\x1b[2K\x1b[38;2;56;189;248m✦ Gemini\x1b[0m │ [◈ Std ▾] │ [≡]\r\nREADY\n")
	} else {
		_, _ = io.WriteString(os.Stdout, "\x1b[H\x1b[2J\x1b[10;1H\x1b[2K\x1b]8;;http://agyhud.invalid/conv-live/0/1\x07\x1b]8;;\x07\x1b[38;2;56;189;248m✦ Gemini\x1b[0m │ [◈ Std ▾] │ [≡]\r\nREADY\n")
	}
	var buf [4096]byte
	for { n, err := os.Stdin.Read(buf[:]); if n > 0 { s := string(buf[:n]); _, _ = fmt.Fprintf(os.Stdout, "RX:%q\n", s); if strings.Contains(s, "EXIT") { os.Exit(0) } }; if err != nil { os.Exit(0) } }
}

func TestTrackerRouterAndSubmitRules(t *testing.T) {
	tr := NewOutputTracker(12); tr.SetTermSize(12, 100)
	out, reassert, _ := tr.ProcessWithMeta([]byte("\x1b[5;1H\x1b]8;;http://agyhud.invalid/conv-1/0/2\x07\x1b]8;;\x07\x1b]7777;hud;conv-1;2\x07✦ Gemini │ [◈ Std ▾]\r\n🔋 92%\x1b[?1006l"))
	if !reassert || bytes.Contains(out, []byte("agyhud.invalid")) || bytes.Contains(out, []byte("7777")) { t.Fatalf("reassert=%v out=%q", reassert, out) }
	if sid, top, lc := tr.HudAnchor(); sid != "conv-1" || top != 5 || lc != 2 { t.Fatalf("anchor=%s %d %d", sid, top, lc) }
	tr.Process([]byte("\x1b[?1049h\x1b[1;1HALT\x1b[?1049l"))
	if tr.AltScreen() || !strings.Contains(tr.ScreenRowString(5), "Gemini") { t.Fatalf("alt restore: %q", tr.ScreenRowString(5)) }
	hm := &core.PtyHitmap{SessionID: "conv-1", LineCount: 2, PlainLines: []string{"✦ Gemini │ [◈ Std ▾]", "🔋 92%"}, StyledLines: []string{"\x1b[38;2;56;189;248m✦ Gemini\x1b[0m │ [◈ Std ▾]", "🔋 92%"}, Rects: []core.Rect{{X: 11, Y: 0, W: 9, H: 1, ID: "pill.preset", ActionURI: "agy-hud://preset/next"}}}
	if inHud, hit := HitTestWithScreen(hm, 0, 12, tr, 13, 5); !inHud || hit == nil || hit.ID != "pill.preset" { t.Fatalf("hittest=%v %+v", inHud, hit) }
	tr.Process([]byte("\x1b[?1049h\x1b[8;1H  ✦ Gemini │ [◈ Std ▾]\x1b[?1003l"))
	if tr.RowColOffset(8, hm.PlainLines[0]) != 2 { t.Fatalf("colOff=%d", tr.RowColOffset(8, hm.PlainLines[0])) }
	if inHud, hit := HitTestWithScreen(hm, 0, 12, tr, 14, 8); !inHud || hit == nil || hit.ID != "pill.preset" { t.Fatalf("indented alt hittest=%v %+v", inHud, hit) }
	tr.Process([]byte("\x1b[?1049l"))
	if u := term.UnderlineCellSpan(hm.StyledLines[0], 11, 9); !strings.Contains(u, "\x1b[4m[◈ Std ▾]\x1b[24m") { t.Fatalf("hover=%q", u) }

	r := NewInputRouter()
	acts := r.Feed([]byte("\x1b[<0;14;5M\x1b[104;3u\x1b[105;3u\x1b[104;3:3u\x1b[27;3;104~\x1b[200~/tmp/a.png\x1b[201~ok"))
	if len(acts) != 6 || acts[0].Kind != ActionMouse || acts[1].Kind != ActionOpenModal || acts[2].Kind != ActionOpenMediaModal || acts[3].Kind != ActionOpenModal || acts[4].Kind != ActionBracketedPaste || string(acts[4].Payload) != "/tmp/a.png" || string(acts[5].Data) != "ok" { t.Fatalf("acts=%+v", acts) }
	if r.Feed([]byte("\x1b[200~" + strings.Repeat("a", maxBracketedPasteBytes+16) + "\x1b[201~"))[0].Kind != ActionPassThrough { t.Fatal("overflow should pass through") }
	for _, s := range []string{"\r", "\n", "\x1b[13u", "\x1b[13;1:1u", "hi\r"} { if findUnmodifiedEnterIndex([]byte(s)) < 0 { t.Fatalf("expected enter in %q", s) } }
	for _, s := range []string{"\x1b[13;2u", "\x1b[27;2;13~", "\x1b[13;3u", "\x1b[13;5u", "\x1b[13;9u", "\x1b[13;1:3u", "\x1b\r"} { if findUnmodifiedEnterIndex([]byte(s)) >= 0 { t.Fatalf("modifier/release must NOT trigger submit: %q", s) } }
	if isP, ctrlOnly, pressOnly, _, _ := matchClipboardPasteInput([]byte{0x16}); !isP || !ctrlOnly || !pressOnly { t.Fatal("ctrl-v paste detect") }
	if ok, sid, tab := parseDashboardOpenURI("agy-hud://dashboard/open/media?s=c1"); !ok || sid != "c1" || tab != 3 { t.Fatalf("dash uri=%v %s %d", ok, sid, tab) }
	if ok, sid, tid := parseMediaViewerOpenURI("agy-hud://media/view/att-1?s=c1"); !ok || sid != "c1" || tid != "att-1" { t.Fatalf("media uri=%v %s %s", ok, sid, tid) }
	ptmp := t.TempDir(); t.Setenv("PLUGIN_ROOT", ptmp); t.Setenv("PLUGIN_DATA", filepath.Join(ptmp, "data")); sv := &supervisor{startBin: resolveLiveBin("", "", "")}; if sv.isBinaryUpgraded() { t.Fatal("fresh upgraded") }
	pb := pluginLiveBinPath(); _ = os.MkdirAll(filepath.Dir(pb), 0o700); _ = os.WriteFile(pb, []byte("#!/bin/sh\necho x\n"), 0o755); if !sv.isBinaryUpgraded() { t.Fatal("plugin appear not detected") }
}

func TestLivePTYHoverModalScrollbackAndSubmit(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" { t.Skip("PTY unsupported") }
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("TERM", "xterm-256color"); t.Setenv("NO_COLOR", "")
	imgPath := filepath.Join(tmp, "shot.png"); _ = os.WriteFile(imgPath, []byte("PNG"), 0o600)
	hm := core.PtyHitmap{SessionID: "conv-live", WrapID: "w-live", LineCount: 1, PlainLines: []string{"✦ Gemini │ [◈ Std ▾] │ [≡]"}, StyledLines: []string{"\x1b[38;2;56;189;248m✦ Gemini\x1b[0m │ [◈ Std ▾] │ [≡]"}, Rects: []core.Rect{{X: 11, Y: 0, W: 9, H: 1, ID: "pill.preset", ActionURI: "agy-hud://dashboard/open/media?s=conv-live"}}}
	_ = core.WriteJSONCompactAtomic(core.PtyHitmapPath("w-live"), hm)
	_ = core.WriteJSONCompactAtomic(core.WrapSessionPointerPath("w-live"), core.LatestSessionPointer{ConversationID: "conv-live", SessionID: "conv-live", UpdatedAt: time.Now().UTC()})
	inR, inW := io.Pipe(); var outMu sync.Mutex; var outBuf bytes.Buffer
	outW := &syncBufWriter{mu: &outMu, buf: &outBuf}
	waitOut := func(sub string) {
		t.Helper(); dl := time.Now().Add(4 * time.Second)
		for time.Now().Before(dl) { outMu.Lock(); ok := strings.Contains(outBuf.String(), sub); outMu.Unlock(); if ok { return }; time.Sleep(10 * time.Millisecond) }
		outMu.Lock(); s := outBuf.String(); outMu.Unlock(); t.Fatalf("timeout waiting for %q in %q", sub, s)
	}
	var modalTab atomic.Int32; var staged atomic.Bool
	exe, err := os.Executable(); if err != nil { t.Fatal(err) }
	t.Setenv("AGY_PTYWRAP_HELPER", "1")
	done := make(chan error, 1)
	go func() {
		_, e := Run(context.Background(), Options{
			AgyBin: exe, Args: []string{"-test.run=^TestPTYChildHelper$"}, WrapID: "w-live", Stdin: inR, Stdout: outW, Stderr: io.Discard,
			SkipRawMode: true, SkipDSR: true, Rows: 24, Cols: 100, HoverQuietGuard: 20 * time.Millisecond, ScrollSuspendTTL: 80 * time.Millisecond, SubmitPasteSettle: 10 * time.Millisecond, SubmitPasteTimeout: 80 * time.Millisecond,
			RunDashboardModalWithTab: func(_ context.Context, _ string, tab int, _ io.Reader, out io.Writer) error { modalTab.Store(int32(tab)); _, _ = io.WriteString(out, "MODAL_FRAME"); return nil },
			StageFilePaste:           func(_, p string) (*core.StagedMediaItem, error) { staged.Store(true); return &core.StagedMediaItem{ID: "m1", Path: p}, nil },
			ConsumeStagedForSubmit:   func(string) ([]string, error) { if staged.CompareAndSwap(true, false) { return []string{imgPath}, nil }; return nil, nil },
		}); done <- e
	}()
	waitOut("READY"); time.Sleep(35 * time.Millisecond)
	_, _ = io.WriteString(inW, "\x1b[<35;14;10M"); waitOut("\x1b[4m[◈ Std ▾]\x1b[24m")
	outMu.Lock(); sawWinch := strings.Contains(outBuf.String(), "SIGWINCH"); outMu.Unlock()
	if sawWinch { t.Fatal("hover must NOT send SIGWINCH") }
	_, _ = io.WriteString(inW, "\x1b[<0;14;10M"); waitOut("MODAL_FRAME")
	if modalTab.Load() != 3 { t.Fatalf("modalTab=%d", modalTab.Load()) }
	_, _ = io.WriteString(inW, "\x1b[<64;20;5M"); waitOut("\x1b[?1006l"); time.Sleep(110 * time.Millisecond)
	_, _ = io.WriteString(inW, "\x1b[200~"+imgPath+"\x1b[201~")
	dl := time.Now().Add(2 * time.Second); for time.Now().Before(dl) && !staged.Load() { time.Sleep(10 * time.Millisecond) }
	if !staged.Load() { t.Fatal("image paste not staged") }
	_, _ = io.WriteString(inW, "\x1b[13;2u"); time.Sleep(30 * time.Millisecond)
	if !staged.Load() { t.Fatal("Shift+Enter must not consume staged image") }
	_, _ = io.WriteString(inW, "prompt\r"); waitOut(filepath.Base(imgPath))
	_ = core.WriteJSONAtomic(core.SessionStatePath("conv-live"), core.SessionUIState{ConversationID: "conv-live", WrapID: "w-live", ActivePreset: core.PresetFull, OpenDrawer: core.DrawerQuota, PreviewMediaID: "m1"})
	_, _ = io.WriteString(inW, "EXIT\n"); _ = inW.Close()
	select { case e := <-done: if e != nil { t.Fatalf("Run err: %v", e) }; case <-time.After(5 * time.Second): t.Fatal("Run hang") }
	if ui, ok := core.ReadJSONOptional(core.SessionStatePath("conv-live"), core.SessionUIState{}); !ok || ui.OpenDrawer != core.DrawerNone || ui.PreviewMediaID != "" || ui.ActivePreset != core.PresetFull { t.Fatalf("exit collapse: %+v", ui) }
	outMu.Lock(); final := outBuf.String(); outMu.Unlock()
	if !strings.Contains(final, SeqSyncBegin) || !strings.Contains(final, SeqSyncEnd) { t.Fatal("missing DEC 2026 sync framing") }
}

func TestPTYHotBinarySwapDelegation(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" { t.Skip("PTY unsupported") }
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("TERM", "xterm-256color"); t.Setenv("NO_COLOR", "")
	liveBin, actLog := filepath.Join(tmp, "hud-live"), filepath.Join(tmp, "act.log"); _ = os.WriteFile(liveBin, []byte("#!/bin/sh\necho v1\n"), 0o755)
	hm := core.PtyHitmap{SessionID: "conv-live", WrapID: "w-hot", LineCount: 1, PlainLines: []string{"✦ Gemini │ [◈ Std ▾] │ [≡]"}, StyledLines: []string{"\x1b[38;2;56;189;248m✦ Gemini\x1b[0m │ [◈ Std ▾] │ [≡]"}, Rects: []core.Rect{{X: 11, Y: 0, W: 9, H: 1, ID: "pill.preset", ActionURI: "agy-hud://preset/next?s=conv-live"}, {X: 23, Y: 0, W: 3, H: 1, ID: "pill.dash", ActionURI: "agy-hud://dashboard/open/2?s=conv-live"}, {X: 0, Y: 0, W: 8, H: 1, ID: "pill.img", ActionURI: "agy-hud://media/view/img-7?s=conv-live"}}}
	_ = core.WriteJSONCompactAtomic(core.PtyHitmapPath("w-hot"), hm); _ = core.WriteJSONCompactAtomic(core.WrapSessionPointerPath("w-hot"), core.LatestSessionPointer{ConversationID: "conv-live", SessionID: "conv-live", UpdatedAt: time.Now().UTC()})
	inR, inW := io.Pipe(); var outMu sync.Mutex; var outBuf bytes.Buffer; outW := &syncBufWriter{mu: &outMu, buf: &outBuf}
	waitCnt := func(sub string, want int) { t.Helper(); for dl := time.Now().Add(4 * time.Second); time.Now().Before(dl); time.Sleep(10 * time.Millisecond) { outMu.Lock(); n := strings.Count(outBuf.String(), sub); outMu.Unlock(); if n >= want { return } }; outMu.Lock(); s := outBuf.String(); outMu.Unlock(); t.Fatalf("timeout %dx %q in %q", want, sub, s) }
	var fbHit atomic.Bool; exe, err := os.Executable(); if err != nil { t.Fatal(err) }; t.Setenv("AGY_PTYWRAP_HELPER", "1"); done := make(chan error, 1)
	go func() { _, e := Run(context.Background(), Options{AgyBin: exe, Args: []string{"-test.run=^TestPTYChildHelper$"}, WrapID: "w-hot", Stdin: inR, Stdout: outW, Stderr: io.Discard, SkipRawMode: true, SkipDSR: true, Rows: 24, Cols: 100, LiveBinaryPath: liveBin, BinaryWatchInterval: 20 * time.Millisecond, RunDashboardModalWithTab: func(context.Context, string, int, io.Reader, io.Writer) error { fbHit.Store(true); return nil }, RunMediaViewerModal: func(context.Context, string, string, io.Reader, io.Writer) error { fbHit.Store(true); return nil }}); done <- e }()
	waitCnt("READY", 1)
	script := fmt.Sprintf("#!/bin/sh\ncase \"$1\" in action) printf 'ACT:%%s:%%s\\n' \"$2\" \"$AGY_HUD_WRAP_ID\" > %q;; dashboard) printf 'LIVE_DASH:%%s:%%s:%%s:%%s\\n' \"$AGY_HUD_MODAL_CHILD\" \"$COLUMNS\" \"$LINES\" \"$*\"; read _k; printf 'DASH_END\\n';; media) printf 'LIVE_VIEW:%%s:%%s:%%s:%%s\\n' \"$AGY_HUD_MODAL_CHILD\" \"$COLUMNS\" \"$LINES\" \"$*\"; read _k; printf 'VIEW_END\\n';; esac\n", actLog)
	_ = os.WriteFile(liveBin, []byte(script), 0o755); fut := time.Now().Add(2 * time.Second); _ = os.Chtimes(liveBin, fut, fut); waitCnt("SIGWINCH", 1)
	_, _ = io.WriteString(inW, "\x1b[<0;14;10M"); for dl := time.Now().Add(3 * time.Second); time.Now().Before(dl); time.Sleep(10 * time.Millisecond) { if b, err := os.ReadFile(actLog); err == nil && strings.Contains(string(b), "ACT:agy-hud://preset/next?s=conv-live:w-hot") { break } }
	if b, _ := os.ReadFile(actLog); !strings.Contains(string(b), "ACT:agy-hud://preset/next?s=conv-live:w-hot") { t.Fatalf("action not delegated: %q", string(b)) }; waitCnt("SIGWINCH", 2)
	_, _ = io.WriteString(inW, "\x1b[<0;24;10M"); waitCnt("LIVE_DASH:1:100:24:dashboard --session conv-live --tab 2", 1); _, _ = io.WriteString(inW, "q\n"); waitCnt("DASH_END", 1); waitCnt("SIGWINCH", 3)
	_, _ = io.WriteString(inW, "\x1b[<0;3;10M"); waitCnt("LIVE_VIEW:1:100:24:media view --session conv-live --item img-7", 1); _, _ = io.WriteString(inW, "q\n"); waitCnt("VIEW_END", 1); waitCnt("SIGWINCH", 4)
	_, _ = io.WriteString(inW, "ALIVE\n"); waitCnt("RX:\"ALIVE\\n\"", 1); _, _ = io.WriteString(inW, "EXIT\n"); _ = inW.Close()
	select { case e := <-done: if e != nil { t.Fatalf("Run err: %v", e) }; case <-time.After(5 * time.Second): t.Fatal("Run hang") }
	outMu.Lock(); final := outBuf.String(); outMu.Unlock(); if strings.Count(final, "READY") != 1 || fbHit.Load() { t.Fatalf("restarted/fb: ready=%d fb=%v", strings.Count(final, "READY"), fbHit.Load()) }
}

func TestTrackerSelectionExtractionAndWordAt(t *testing.T) {
	tr := NewOutputTracker(10); tr.SetTermSize(10, 80)
	tr.Process([]byte("\x1b[1;1HHello world /Users/dev/app.go\r\n第二行 你好世界 end"))
	if got := tr.ExtractRangeText(1, 1, 1, 5); got != "Hello" { t.Fatalf("single-row=%q", got) }
	if got := tr.ExtractRangeText(1, 11, 1, 7); got != "world" { t.Fatalf("reverse-row=%q", got) }
	if got := tr.ExtractRangeText(1, 7, 2, 11); got != "world /Users/dev/app.go\n第二行 你好" { t.Fatalf("multi-row cjk=%q", got) }
	// Start mid-wide-rune (col 2 is continuation of '第')
	if sc, sp := tr.RowPlainSpan(2, 2, 6); sc != 1 || sp != "第二行" { t.Fatalf("RowPlainSpan wide=(%d, %q)", sc, sp) }
	if _, _, w := tr.WordAt(1, 18); w != "/Users/dev/app.go" { t.Fatalf("WordAt path=%q", w) }
	if _, _, w := tr.WordAt(2, 9); w != "你好世界" { t.Fatalf("WordAt cjk=%q", w) }
}

func TestLivePTYMouseDragSelectionAndDoubleClickCopy(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" { t.Skip("PTY unsupported") }
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("TERM", "xterm-256color"); t.Setenv("NO_COLOR", "")
	hm := core.PtyHitmap{SessionID: "conv-live", WrapID: "w-sel", LineCount: 1, PlainLines: []string{"✦ Gemini │ [◈ Std ▾] │ [≡]"}, StyledLines: []string{"\x1b[38;2;56;189;248m✦ Gemini\x1b[0m │ [◈ Std ▾] │ [≡]"}, Rects: []core.Rect{{X: 11, Y: 0, W: 9, H: 1, ID: "pill.preset", ActionURI: "agy-hud://dashboard/open/1?s=conv-live"}}}
	_ = core.WriteJSONCompactAtomic(core.PtyHitmapPath("w-sel"), hm)
	_ = core.WriteJSONCompactAtomic(core.WrapSessionPointerPath("w-sel"), core.LatestSessionPointer{ConversationID: "conv-live", SessionID: "conv-live", UpdatedAt: time.Now().UTC()})
	inR, inW := io.Pipe(); var outMu, cpMu sync.Mutex; var outBuf bytes.Buffer; var copied []string
	outW := &syncBufWriter{mu: &outMu, buf: &outBuf}
	waitOut := func(sub string) {
		t.Helper(); dl := time.Now().Add(4 * time.Second)
		for time.Now().Before(dl) { outMu.Lock(); ok := strings.Contains(outBuf.String(), sub); outMu.Unlock(); if ok { return }; time.Sleep(10 * time.Millisecond) }
		outMu.Lock(); s := outBuf.String(); outMu.Unlock(); t.Fatalf("timeout waiting for %q in %q", sub, s)
	}
	waitCopied := func(want int) []string {
		t.Helper(); dl := time.Now().Add(3 * time.Second)
		for time.Now().Before(dl) { cpMu.Lock(); n := len(copied); cpMu.Unlock(); if n >= want { break }; time.Sleep(10 * time.Millisecond) }
		cpMu.Lock(); defer cpMu.Unlock(); return append([]string(nil), copied...)
	}
	var modalHit atomic.Bool
	exe, err := os.Executable(); if err != nil { t.Fatal(err) }
	t.Setenv("AGY_PTYWRAP_HELPER", "1")
	done := make(chan error, 1)
	go func() {
		_, e := Run(context.Background(), Options{
			AgyBin: exe, Args: []string{"-test.run=^TestPTYChildHelper$"}, WrapID: "w-sel", Stdin: inR, Stdout: outW, Stderr: io.Discard,
			SkipRawMode: true, SkipDSR: true, Rows: 24, Cols: 100,
			CopySelection: func(text string) error { cpMu.Lock(); copied = append(copied, text); cpMu.Unlock(); return nil },
			RunDashboardModalWithTab: func(_ context.Context, _ string, _ int, _ io.Reader, out io.Writer) error { modalHit.Store(true); _, _ = io.WriteString(out, "SEL_MODAL"); return nil },
		}); done <- e
	}()
	waitOut("READY"); time.Sleep(30 * time.Millisecond)

	// 1. Left-drag across "READY" on row 11 (cols 1..5) -> reverse-video highlight + auto-copy on release
	_, _ = io.WriteString(inW, "\x1b[<0;1;11M\x1b[<32;5;11M\x1b[<0;5;11m")
	got := waitCopied(1)
	if len(got) != 1 || got[0] != "READY" { t.Fatalf("drag copy=%#v", got) }
	outMu.Lock(); sawRev := strings.Contains(outBuf.String(), "\x1b[7mREADY\x1b[27m"); outMu.Unlock()
	if !sawRev { t.Fatal("expected live reverse-video selection overlay during drag") }
	waitOut("SIGWINCH")

	// 2. Double-click on "READY" (row 11, col 3) -> word copy
	_, _ = io.WriteString(inW, "\x1b[<0;3;11M\x1b[<0;3;11m\x1b[<0;3;11M\x1b[<0;3;11m")
	got = waitCopied(2)
	if len(got) != 2 || got[1] != "READY" { t.Fatalf("double-click copy=%#v", got) }

	// 3. Single-click on HUD pill [◈ Std ▾] (row 10, col 14) still dispatches HUD modal and does NOT copy
	_, _ = io.WriteString(inW, "\x1b[<0;14;10M\x1b[<0;14;10m")
	waitOut("SEL_MODAL")
	if !modalHit.Load() { t.Fatal("HUD pill click did not open modal") }
	time.Sleep(40 * time.Millisecond)
	cpMu.Lock(); nCopied := len(copied); cpMu.Unlock()
	if nCopied != 2 { t.Fatalf("HUD pill click should not copy, copied=%#v", copied) }

	_, _ = io.WriteString(inW, "EXIT\n"); _ = inW.Close()
	select { case e := <-done: if e != nil { t.Fatalf("Run err: %v", e) }; case <-time.After(5 * time.Second): t.Fatal("Run hang") }
}

func TestLivePTYIdleToastAutoExpiryRefresh(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" { t.Skip("PTY unsupported") }
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("TERM", "xterm-256color"); t.Setenv("NO_COLOR", "")
	// Explicit "line" toastStyle uses post-TTL SIGWINCH to auto-clear the standalone bottom toast line
	_ = os.WriteFile(filepath.Join(tmp, "config.json"), []byte(`{"display":{"toastStyle":"line"}}`), 0o600)
	hm := core.PtyHitmap{SessionID: "conv-live", WrapID: "w-toast", LineCount: 1, PlainLines: []string{"✦ Gemini │ [◈ Std ▾] │ [≡]"}, StyledLines: []string{"\x1b[38;2;56;189;248m✦ Gemini\x1b[0m │ [◈ Std ▾] │ [≡]"}, Rects: []core.Rect{{X: 11, Y: 0, W: 9, H: 1, ID: "pill.preset", ActionURI: "agy-hud://lang/set/zh-CN?s=conv-live"}}}
	_ = core.WriteJSONCompactAtomic(core.PtyHitmapPath("w-toast"), hm)
	_ = core.WriteJSONCompactAtomic(core.WrapSessionPointerPath("w-toast"), core.LatestSessionPointer{ConversationID: "conv-live", SessionID: "conv-live", UpdatedAt: time.Now().UTC()})
	inR, inW := io.Pipe(); var outMu sync.Mutex; var outBuf bytes.Buffer
	outW := &syncBufWriter{mu: &outMu, buf: &outBuf}
	waitCnt := func(sub string, want int) {
		t.Helper(); for dl := time.Now().Add(4 * time.Second); time.Now().Before(dl); time.Sleep(10 * time.Millisecond) {
			outMu.Lock(); n := strings.Count(outBuf.String(), sub); outMu.Unlock()
			if n >= want { return }
		}
		outMu.Lock(); s := outBuf.String(); outMu.Unlock(); t.Fatalf("timeout waiting %dx %q in %q", want, sub, s)
	}
	exe, err := os.Executable(); if err != nil { t.Fatal(err) }
	t.Setenv("AGY_PTYWRAP_HELPER", "1")
	done := make(chan error, 1)
	go func() {
		_, e := Run(context.Background(), Options{
			AgyBin: exe, Args: []string{"-test.run=^TestPTYChildHelper$"}, WrapID: "w-toast", Stdin: inR, Stdout: outW, Stderr: io.Discard,
			SkipRawMode: true, SkipDSR: true, Rows: 24, Cols: 100, ToastExpireDelay: 60 * time.Millisecond,
		}); done <- e
	}()
	waitCnt("READY", 1)
	// Click language action pill -> 1st SIGWINCH renders toast line, 2nd SIGWINCH auto-fires after ToastExpireDelay while idle and clears toast on disk
	_, _ = io.WriteString(inW, "\x1b[<0;14;10M\x1b[<0;14;10m")
	waitCnt("SIGWINCH", 2)
	if ui, ok := core.ReadJSONOptional(core.SessionStatePath("conv-live"), core.SessionUIState{}); !ok || ui.ToastMessage != "" || ui.ToastExpiresAt != nil {
		t.Fatalf("expected toast auto-cleared on disk after idle expiry, got: %+v", ui)
	}
	_, _ = io.WriteString(inW, "EXIT\n"); _ = inW.Close()
	select { case e := <-done: if e != nil { t.Fatalf("Run err: %v", e) }; case <-time.After(5 * time.Second): t.Fatal("Run hang") }
}

func TestLivePTYFloatingBubbleFadeOutZeroSigwinch(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" { t.Skip("PTY unsupported") }
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("TERM", "xterm-256color"); t.Setenv("COLORTERM", "truecolor"); t.Setenv("AGY_HUD_COLOR_TIER", "truecolor"); t.Setenv("NO_COLOR", "")
	hm := core.PtyHitmap{SessionID: "conv-live", WrapID: "w-bub", LineCount: 1, PlainLines: []string{"✦ Gemini │ [◈ Std ▾] │ [≡]"}, StyledLines: []string{"\x1b[38;2;56;189;248m✦ Gemini\x1b[0m │ [◈ Std ▾] │ [≡]"}, Rects: []core.Rect{{X: 11, Y: 0, W: 9, H: 1, ID: "pill.copy", ActionURI: "agy-hud://copy?text=hello&s=conv-live"}}}
	_ = core.WriteJSONCompactAtomic(core.PtyHitmapPath("w-bub"), hm)
	_ = core.WriteJSONCompactAtomic(core.WrapSessionPointerPath("w-bub"), core.LatestSessionPointer{ConversationID: "conv-live", SessionID: "conv-live", UpdatedAt: time.Now().UTC()})
	inR, inW := io.Pipe(); var outMu sync.Mutex; var outBuf bytes.Buffer
	outW := &syncBufWriter{mu: &outMu, buf: &outBuf}
	waitOut := func(sub string) {
		t.Helper(); for dl := time.Now().Add(4 * time.Second); time.Now().Before(dl); time.Sleep(10 * time.Millisecond) {
			outMu.Lock(); ok := strings.Contains(outBuf.String(), sub); outMu.Unlock()
			if ok { return }
		}
		outMu.Lock(); s := outBuf.String(); outMu.Unlock(); t.Fatalf("timeout waiting for %q in %q", sub, s)
	}
	exe, err := os.Executable(); if err != nil { t.Fatal(err) }
	t.Setenv("AGY_PTYWRAP_HELPER", "1")
	done := make(chan error, 1)
	go func() {
		_, e := Run(context.Background(), Options{
			AgyBin: exe, Args: []string{"-test.run=^TestPTYChildHelper$"}, WrapID: "w-bub", Stdin: inR, Stdout: outW, Stderr: io.Discard,
			SkipRawMode: true, SkipDSR: true, Rows: 24, Cols: 100, BubbleHoldDuration: 45 * time.Millisecond, BubbleFadeStep: 15 * time.Millisecond,
			ActionDeps: actions.ActionDeps{CopyText: func(string) error { return nil }},
		}); done <- e
	}()
	waitOut("READY")
	// Click copy pill -> default toastStyle="bubble" pops floating 3-row rounded bubble, fades out smoothly, and sends ZERO SIGWINCH!
	_, _ = io.WriteString(inW, "\x1b[<0;14;10M\x1b[<0;14;10m")
	waitOut("Copied: hello")
	waitOut("╭")
	waitOut("╰")
	// Wait for hold (45ms) + 5 fade steps (75ms) + clear
	time.Sleep(200 * time.Millisecond)
	outMu.Lock(); raw := outBuf.String(); outMu.Unlock()
	if strings.Contains(raw, "SIGWINCH") { t.Fatalf("floating bubble copy action must NOT send SIGWINCH, got output: %q", raw) }
	// Verify smooth fade-out emitted multiple distinct TrueColor steps + final blank erase
	if strings.Count(raw, "Copied: hello") < 5 { t.Fatalf("expected multi-step fade-out frames (>=5), got %d", strings.Count(raw, "Copied: hello")) }
	if !strings.Contains(raw, "\x1b[1;") || !strings.Contains(raw, "                ") { t.Fatalf("expected top-right floating bubble erase sequence in stdout") }
	// Verify floating bubble mode cleared transient toast on disk for undocked session
	if ui, ok := core.ReadJSONOptional(core.SessionStatePath("conv-live"), core.SessionUIState{}); !ok || ui.ToastMessage != "" || ui.ToastExpiresAt != nil {
		t.Fatalf("expected floating bubble mode to clear undocked disk toast, got ok=%v ui=%+v", ok, ui)
	}

	_, _ = io.WriteString(inW, "EXIT\n"); _ = inW.Close()
	select { case e := <-done: if e != nil { t.Fatalf("Run err: %v", e) }; case <-time.After(5 * time.Second): t.Fatal("Run hang") }
}

func TestWindowsConPTYAndCursedRendererTracking(t *testing.T) {
	tr := NewOutputTracker(24); tr.SetTermSize(24, 120)
	// Initial t=0.3s paint: 1-line HUD at row 10
	tr.Process([]byte("\x1b[10;1H✦ Gemini │ [◈ Std ▾] │ [≡]"))
	// Post-login t=4s ConPTY + BubbleTea cursedRenderer burst
	burst := "\x1b[?1049h\x1b[?1002h\x1b[?1006h\x1b[?9001h" +
		"\x1b[22;1HFOOTER_STAY_AT_22" +
		"\x1b[1;20r" + // DECSTBM homes cursor to (1,1)
		"\x1b[9B" + // relative down 9 -> row 10
		"✦ Gemini │ [◈ Std ▾] │ [≡]\r\n" +
		"? ░░░░░░ 42% (420k/1M) │ ? [Ultra] ██░░ Gem 5h:85.8% week:44.1%" +
		"\x1b[8;1H\x1b[4L" + // IL pushes rows 10..11 down to rows 14..15
		"\x1b[14;1H\x1b[2@\x1b[1P" + // ICH +2, DCH -1 -> net +1 col indent on row 14
		"\x1b[20;1H\n" + // LF at scrollBot=20 scrolls rows 1..20 up 1 -> HUD at rows 13..14, row 22 untouched
		"\x1b[!p" // DECSTR soft reset
	out, saw, _ := tr.ProcessWithMeta([]byte(burst))
	if !saw { t.Fatal("expected sawEraseOrJump") }
	strippedOut := bytes.ReplaceAll(out, []byte(SeqEnableClickMouse), nil)
	if bytes.Contains(strippedOut, []byte("\x1b[?9001h")) || bytes.Contains(strippedOut, []byte("\x1b[?1002h")) {
		t.Fatalf("must strip child ?9001h/?1002h from outer terminal: %q", out)
	}
	if !bytes.Contains(out, []byte(SeqDisableWin32Input)) || !bytes.Contains(out, []byte(SeqEnableClickMouse)) {
		t.Fatalf("expected ?9001l and SeqEnableClickMouse in %q", out)
	}
	if !tr.AltScreen() || !tr.AgyMouseActive() || !tr.Mouse1002Active() {
		t.Fatalf("tracker state alt=%v agy=%v m1002=%v", tr.AltScreen(), tr.AgyMouseActive(), tr.Mouse1002Active())
	}
	if got := tr.ScreenRowString(22); got != "FOOTER_STAY_AT_22" {
		t.Fatalf("footer below DECSTBM scroll region corrupted: %q", got)
	}
	hm := &core.PtyHitmap{
		SessionID: "conv-win", LineCount: 2,
		PlainLines: []string{
			"✦ Gemini │ [◈ Std ▾] │ [≡]",
			"🧠 ░░░░░░ 42% (420k/1M) │ 🔋 [Ultra] ██░░ Gem 5h:85.8% week:44.1%",
		},
		Rects: []core.Rect{
			{X: 11, Y: 0, W: 9, H: 1, ID: "pill.preset", ActionURI: "agy-hud://preset/next"},
			{X: 25, Y: 1, W: 20, H: 1, ID: "pill.quota", ActionURI: "agy-hud://drawer/toggle/quota"},
		},
	}
	if off := tr.RowColOffset(13, hm.PlainLines[0]); off != 1 { t.Fatalf("row 13 colOff=%d", off) }
	if inHud, hit := HitTestWithScreen(hm, 0, 24, tr, 15, 13); !inHud || hit == nil || hit.ID != "pill.preset" {
		t.Fatalf("row 13 preset hit=%v %+v (row13=%q)", inHud, hit, tr.ScreenRowString(13))
	}
	if inHud, hit := HitTestWithScreen(hm, 0, 24, tr, 30, 14); !inHud || hit == nil || hit.ID != "pill.quota" {
		t.Fatalf("row 14 quota hit=%v %+v (row14=%q)", inHud, hit, tr.ScreenRowString(14))
	}
	if inHud, _ := HitTestWithScreen(hm, 0, 24, tr, 13, 10); inHud {
		t.Fatalf("stale row 10 should not match HUD")
	}
	// Verify DL, CHT, CBT behavior
	tr.Process([]byte("\x1b[1;1Hline1\r\nline2\r\nline3\x1b[2;1H\x1b[1M\x1b[1;1H\x1b[2I\x1b[1Z"))
	if got := tr.ScreenRowString(2); got != "line3" { t.Fatalf("DL failed: row2=%q", got) }
	if tr.CurCol() != 9 { t.Fatalf("CHT(2)+CBT(1) curCol=%d want 9", tr.CurCol()) }
}

func TestWin32InputModeRouterAndSubmitRules(t *testing.T) {
	r := NewInputRouter()
	acts := r.Feed([]byte("\x1b[72;35;104;1;2;1_\x1b[72;35;104;0;2;1_\x1b[73;23;105;1;1;1_"))
	if len(acts) != 2 || acts[0].Kind != ActionOpenModal || acts[1].Kind != ActionOpenMediaModal {
		t.Fatalf("win32 alt+h/i acts=%+v", acts)
	}
	if isP, ctrlOnly, pressOnly, relOnly, _ := matchClipboardPasteInput([]byte("\x1b[86;47;22;1;8;1_")); !isP || !ctrlOnly || !pressOnly || relOnly {
		t.Fatalf("win32 ctrl+v press: isP=%v ctrlOnly=%v pressOnly=%v relOnly=%v", isP, ctrlOnly, pressOnly, relOnly)
	}
	if isP, _, pressOnly, relOnly, _ := matchClipboardPasteInput([]byte("\x1b[86;47;22;0;8;1_")); !isP || pressOnly || !relOnly {
		t.Fatalf("win32 ctrl+v release: isP=%v pressOnly=%v relOnly=%v", isP, pressOnly, relOnly)
	}
	if idx := findUnmodifiedEnterIndex([]byte("\x1b[13;28;13;1;0;1_")); idx != 0 {
		t.Fatalf("win32 unmodified enter idx=%d", idx)
	}
	for _, s := range []string{"\x1b[13;28;13;1;16;1_", "\x1b[13;28;13;0;0;1_"} {
		if findUnmodifiedEnterIndex([]byte(s)) >= 0 {
			t.Fatalf("win32 shift+enter/release must not trigger submit: %q", s)
		}
	}
	// Verify modal term.ParseAll decodes win32-input-mode arrows/enter/escape and ignores releases
	evs := term.ParseAll([]byte("\x1b[38;72;0;1;0;1_\x1b[38;72;0;0;0;1_\x1b[13;28;13;1;0;1_\x1b[27;1;27;1;0;1_"))
	if len(evs) != 3 || evs[0].Key.Code != term.KeyUp || evs[1].Key.Code != term.KeyEnter || evs[2].Key.Code != term.KeyEsc {
		t.Fatalf("term win32 events=%+v", evs)
	}
}

func TestLivePTYAgyMouseActiveDragCopyAndClickForward(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" { t.Skip("PTY unsupported") }
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("TERM", "xterm-256color"); t.Setenv("NO_COLOR", "")
	hm := core.PtyHitmap{SessionID: "conv-live", WrapID: "w-altmouse", LineCount: 1, PlainLines: []string{"✦ Gemini │ [◈ Std ▾] │ [≡]"}, StyledLines: []string{"\x1b[38;2;56;189;248m✦ Gemini\x1b[0m │ [◈ Std ▾] │ [≡]"}, Rects: []core.Rect{{X: 11, Y: 0, W: 9, H: 1, ID: "pill.preset", ActionURI: "agy-hud://dashboard/open/1?s=conv-live"}}}
	_ = core.WriteJSONCompactAtomic(core.PtyHitmapPath("w-altmouse"), hm)
	_ = core.WriteJSONCompactAtomic(core.WrapSessionPointerPath("w-altmouse"), core.LatestSessionPointer{ConversationID: "conv-live", SessionID: "conv-live", UpdatedAt: time.Now().UTC()})
	inR, inW := io.Pipe(); var outMu, cpMu sync.Mutex; var outBuf bytes.Buffer; var copied []string
	outW := &syncBufWriter{mu: &outMu, buf: &outBuf}
	waitOut := func(sub string) {
		t.Helper(); dl := time.Now().Add(4 * time.Second)
		for time.Now().Before(dl) { outMu.Lock(); ok := strings.Contains(outBuf.String(), sub); outMu.Unlock(); if ok { return }; time.Sleep(10 * time.Millisecond) }
		outMu.Lock(); s := outBuf.String(); outMu.Unlock(); t.Fatalf("timeout waiting for %q in %q", sub, s)
	}
	waitCopied := func(want int) []string {
		t.Helper(); dl := time.Now().Add(3 * time.Second)
		for time.Now().Before(dl) { cpMu.Lock(); n := len(copied); cpMu.Unlock(); if n >= want { break }; time.Sleep(10 * time.Millisecond) }
		cpMu.Lock(); defer cpMu.Unlock(); return append([]string(nil), copied...)
	}
	var modalCnt atomic.Int32
	exe, err := os.Executable(); if err != nil { t.Fatal(err) }
	t.Setenv("AGY_PTYWRAP_HELPER", "1"); t.Setenv("AGY_PTYWRAP_HELPER_ALTMOUSE", "1")
	done := make(chan error, 1)
	go func() {
		_, e := Run(context.Background(), Options{
			AgyBin: exe, Args: []string{"-test.run=^TestPTYChildHelper$"}, WrapID: "w-altmouse", Stdin: inR, Stdout: outW, Stderr: io.Discard,
			SkipRawMode: true, SkipDSR: true, Rows: 24, Cols: 100,
			CopySelection: func(text string) error { cpMu.Lock(); copied = append(copied, text); cpMu.Unlock(); return nil },
			RunDashboardModalWithTab: func(_ context.Context, _ string, _ int, _ io.Reader, out io.Writer) error { modalCnt.Add(1); _, _ = io.WriteString(out, "ALTMOUSE_MODAL"); return nil },
		}); done <- e
	}()
	waitOut("READY"); time.Sleep(30 * time.Millisecond)

	// Verify ?9001h and ?1002h were neutralized before reaching outer terminal
	outMu.Lock(); initOut := outBuf.String(); outMu.Unlock()
	strippedInit := strings.ReplaceAll(initOut, SeqEnableClickMouse, "")
	if strings.Contains(strippedInit, "\x1b[?9001h") || strings.Contains(strippedInit, "\x1b[?1002h") {
		t.Fatalf("child ?9001h/?1002h leaked to outer stdout: %q", initOut)
	}
	if !strings.Contains(initOut, SeqDisableWin32Input) { t.Fatalf("expected ?9001l in %q", initOut) }

	// 1. Left-drag across "READY" while altScreen+AgyMouseActive are true -> highlights & copies, does NOT leak to child
	_, _ = io.WriteString(inW, "\x1b[<0;1;11M\x1b[<32;5;11M\x1b[<0;5;11m")
	got := waitCopied(1)
	if len(got) != 1 || got[0] != "READY" { t.Fatalf("drag copy with AgyMouseActive=%#v", got) }
	outMu.Lock(); afterDrag := outBuf.String(); outMu.Unlock()
	if !strings.Contains(afterDrag, "\x1b[7mREADY\x1b[27m") { t.Fatal("expected reverse-video highlight during drag") }
	if strings.Contains(afterDrag, `RX:"\x1b[<0;1;11M`) { t.Fatalf("drag selection must not forward stray clicks to child: %q", afterDrag) }

	// 2. Single left-click outside HUD (row 12, col 4) forwards press+release to child when AgyMouseActive
	// Flush child's canonical PTY stdin with '\n' so TestPTYChildHelper prints RX:...
	_, _ = io.WriteString(inW, "\x1b[<0;4;12M\x1b[<0;4;12m\n")
	waitOut(`RX:"\x1b[<0;4;12M\x1b[<0;4;12m\n"`)

	// 3. Single left-click on HUD pill opens modal AND re-enables SeqEnableClickMouse on close even while AgyMouseActive
	_, _ = io.WriteString(inW, "\x1b[<0;14;10M\x1b[<0;14;10m")
	waitOut("ALTMOUSE_MODAL")
	dl := time.Now().Add(2 * time.Second)
	for time.Now().Before(dl) {
		outMu.Lock(); s := outBuf.String(); outMu.Unlock()
		if idx := strings.LastIndex(s, "ALTMOUSE_MODAL"); idx >= 0 && strings.Contains(s[idx:], SeqEnableClickMouse) { break }
		time.Sleep(10 * time.Millisecond)
	}
	outMu.Lock(); afterModal := outBuf.String(); outMu.Unlock()
	if idx := strings.LastIndex(afterModal, "ALTMOUSE_MODAL"); idx < 0 || !strings.Contains(afterModal[idx:], SeqEnableClickMouse) {
		t.Fatalf("expected SeqEnableClickMouse restored after modal close while AgyMouseActive: %q", afterModal)
	}
	if modalCnt.Load() != 1 { t.Fatalf("modalCnt=%d", modalCnt.Load()) }

	_, _ = io.WriteString(inW, "EXIT\n"); _ = inW.Close()
	select { case e := <-done: if e != nil { t.Fatalf("Run err: %v", e) }; case <-time.After(5 * time.Second): t.Fatal("Run hang") }
}

func TestHoverWin9001NonBMPEmojiAndDeferredRepaint(t *testing.T) {
	// 1. SeqEnableClickMouse matches full ?1000h+?1002h+?1003h+?1006h and defaultScrollSuspendTTL is 750ms
	if SeqEnableClickMouse != "\x1b[?1000h\x1b[?1002h\x1b[?1003h\x1b[?1006h" {
		t.Fatalf("SeqEnableClickMouse=%q", SeqEnableClickMouse)
	}
	if defaultScrollSuspendTTL != 750*time.Millisecond {
		t.Fatalf("defaultScrollSuspendTTL=%v want 750ms", defaultScrollSuspendTTL)
	}

	// 2. Standalone ?9001h MUST reassert SeqDisableWin32Input + SeqEnableClickMouse when not suspended
	tr := NewOutputTracker(24); tr.SetTermSize(24, 120)
	out := tr.Process([]byte("\x1b[?9001h"))
	if string(out) != SeqDisableWin32Input+SeqEnableClickMouse {
		t.Fatalf("standalone ?9001h out=%q want %q", out, SeqDisableWin32Input+SeqEnableClickMouse)
	}
	tr.SetMouseSuspended(true)
	if outSusp := tr.Process([]byte("\x1b[?9001h")); string(outSusp) != SeqDisableWin32Input {
		t.Fatalf("suspended ?9001h out=%q want %q", outSusp, SeqDisableWin32Input)
	}
	tr.SetMouseSuspended(false)

	// 3. ConPTY mangled non-BMP emoji row matching & column offset
	cases := []struct {
		row     int
		screen  string
		plain   string
		wantOff int
	}{
		{2, "  [?? #1 clip.png 1440×900 ×]", "[🖼 #1 clip.png 1440×900 ×]", 2},
		{3, "  [? #1 clip.png 1440×900 ×]", "[🖼 #1 clip.png 1440×900 ×]", 1},
		{4, "  │ ?  Quota Details 92%", "│ 🔋 Quota Details 92%", 2},
		{5, "  │ ? Clipboard 1200x800", "│ 📋 Clipboard 1200x800", 1},
		{6, "  ✦ Pro │ ? repo", "✦ Pro │ 📁 repo", 2},
	}
	for _, tc := range cases {
		tr.Process([]byte(fmt.Sprintf("\x1b[%d;1H\x1b[2K%s", tc.row, tc.screen)))
		if !tr.RowMatchesPlainLine(tc.row, tc.plain) {
			t.Fatalf("row %d RowMatchesPlainLine failed: screen=%q plain=%q", tc.row, tc.screen, tc.plain)
		}
		if off := tr.RowColOffset(tc.row, tc.plain); off != tc.wantOff {
			t.Fatalf("row %d RowColOffset=%d want %d (screen=%q plain=%q)", tc.row, off, tc.wantOff, tc.screen, tc.plain)
		}
	}
	hmEmoji := &core.PtyHitmap{
		SessionID: "conv-emoji", LineCount: 1,
		PlainLines: []string{"[🖼 #1 clip.png 1440×900 ×]"},
		Rects:      []core.Rect{{X: 7, Y: 0, W: 8, H: 1, ID: "media.clip", ActionURI: "agy-hud://media/viewer/1"}},
	}
	// On row 3 ("  [? #1 clip.png ...]"), "clip.png" starts at 0-based col 8 (1-based col 9); offset=1 -> relX=7 -> hits media.clip!
	if inHud, hit := HitTestWithScreen(hmEmoji, 0, 24, tr, 9, 3); !inHud || hit == nil || hit.ID != "media.clip" {
		t.Fatalf("emoji row HitTestWithScreen=(%v, %+v)", inHud, hit)
	}

	// 4. Supervisor hover: no \x1b[2K on col 0, deferred repaint after quiet guard & PTY output, RightURI-only, multi-row rects
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("TERM", "xterm-256color"); t.Setenv("NO_COLOR", "")
	hm := core.PtyHitmap{
		SessionID: "conv-hov", WrapID: "w-hov", LineCount: 2,
		PlainLines:  []string{"✦ Gemini │ [◈ Std ▾] │ [RightOnly]", "│ BoxRow2   [MultiRow] │ tail"},
		StyledLines: []string{"\x1b[38;2;56;189;248m✦ Gemini\x1b[0m │ [◈ Std ▾] │ [RightOnly]", "│ BoxRow2   [MultiRow] │ tail"},
		Rects: []core.Rect{
			{X: 11, Y: 0, W: 9, H: 1, ID: "pill.preset", ActionURI: "agy-hud://preset/next"},
			{X: 23, Y: 0, W: 11, H: 1, ID: "pill.right", RightURI: "agy-hud://copy?text=ok"},
			{X: 12, Y: 0, W: 10, H: 2, ID: "pill.multi", ActionURI: "agy-hud://drawer/toggle/context"},
		},
	}
	_ = core.WriteJSONCompactAtomic(core.PtyHitmapPath("w-hov"), hm)
	var outMu sync.Mutex; var outBuf bytes.Buffer
	outW := &syncBufWriter{mu: &outMu, buf: &outBuf}
	tr2 := NewOutputTracker(24); tr2.SetTermSize(24, 120)
	s := &supervisor{
		opts: Options{HoverQuietGuard: 30 * time.Millisecond, ScrollSuspendTTL: 80 * time.Millisecond},
		wrapID: "w-hov", realStdout: outW, tracker: tr2, rows: 24, cols: 120,
		overlayBuf: make([]byte, 0, 512), ptyOutNotify: make(chan struct{}, 1),
	}
	defer func() {
		s.outMu.Lock()
		s.stopHoverTimerLocked(); s.stopScrollTimerLocked(); s.stopFrameTimerLocked()
		s.stdoutClosed = true
		s.outMu.Unlock()
	}()
	waitOut := func(sub string) {
		t.Helper()
		for dl := time.Now().Add(2 * time.Second); time.Now().Before(dl); time.Sleep(5 * time.Millisecond) {
			outMu.Lock(); ok := strings.Contains(outBuf.String(), sub); outMu.Unlock()
			if ok { return }
		}
		outMu.Lock(); got := outBuf.String(); outMu.Unlock()
		t.Fatalf("timeout waiting for %q in %q", sub, got)
	}

	// Render HUD at rows 10..11 via handlePTYOutput (sets lastChildOutputAt = now -> quiet guard active!)
	s.handlePTYOutput([]byte("\x1b[10;1H" + hm.StyledLines[0] + "\r\n" + hm.StyledLines[1]))
	outMu.Lock(); outBuf.Reset(); outMu.Unlock()

	// Feed Windows lowercase 'm' SGR hover motion over [◈ Std ▾] (col 14, row 10) while quiet guard is active
	router := NewInputRouter()
	acts := router.Feed([]byte("\x1b[<35;14;10m"))
	if len(acts) != 1 || acts[0].Kind != ActionMouse { t.Fatalf("router win hover=%+v", acts) }
	s.handleMouseEvent(acts[0].Mouse, router, func() {})

	// Immediately after quiet-guarded motion, nothing painted yet; hoverTimer repaints after quiet guard settles!
	outMu.Lock(); imm := outBuf.String(); outMu.Unlock()
	if strings.Contains(imm, "\x1b[4m[◈ Std ▾]\x1b[24m") {
		t.Fatalf("should have deferred during quiet guard, got immediate: %q", imm)
	}
	waitOut("\x1b[4m[◈ Std ▾]\x1b[24m")
	outMu.Lock(); painted := outBuf.String(); outMu.Unlock()
	if strings.Contains(painted, "\x1b[2K") {
		t.Fatalf("paintHoverLocked(c==0) must NOT emit \\x1b[2K: %q", painted)
	}
	if !strings.Contains(painted, "\x1b[10;1H") || !strings.Contains(painted, "\x1b[0m") {
		t.Fatalf("paintHoverLocked(c==0) expected CUP(10,1) + SGR reset: %q", painted)
	}

	// Periodic child output clears hoveredID -> hoverTimer automatically repaints underline while mouse stays put!
	outMu.Lock(); outBuf.Reset(); outMu.Unlock()
	s.handlePTYOutput([]byte("\x1b[10;1H" + hm.StyledLines[0] + "\r\n" + hm.StyledLines[1]))
	waitOut("\x1b[4m[◈ Std ▾]\x1b[24m")

	// RightURI-only rect (col 26, row 10) must be underlined on hover
	time.Sleep(40 * time.Millisecond)
	outMu.Lock(); outBuf.Reset(); outMu.Unlock()
	acts = router.Feed([]byte("\x1b[<35;26;10m"))
	s.handleMouseEvent(acts[0].Mouse, router, func() {})
	waitOut("\x1b[4m[RightOnly]\x1b[24m")

	// Multi-row rect (pill.multi at X=12, Y=0, W=10, H=2): hover row 11 col 15 underlines BOTH row 10 and row 11, then moving off restores BOTH!
	outMu.Lock(); outBuf.Reset(); outMu.Unlock()
	acts = router.Feed([]byte("\x1b[<35;15;11m"))
	s.handleMouseEvent(acts[0].Mouse, router, func() {})
	waitOut("\x1b[10;1H")
	waitOut("\x1b[11;1H")
	outMu.Lock(); multiOut := outBuf.String(); outMu.Unlock()
	if strings.Count(multiOut, "\x1b[4m") < 2 {
		t.Fatalf("expected multi-row hover underline on both rows, got %q", multiOut)
	}
	outMu.Lock(); outBuf.Reset(); outMu.Unlock()
	acts = router.Feed([]byte("\x1b[<35;1;1m"))
	s.handleMouseEvent(acts[0].Mouse, router, func() {})
	waitOut("\x1b[10;1H")
	waitOut("\x1b[11;1H")
	outMu.Lock(); restoreOut := outBuf.String(); outMu.Unlock()
	if strings.Contains(restoreOut, "\x1b[4m") {
		t.Fatalf("expected clean multi-row restore without underline, got %q", restoreOut)
	}

	// 5. Short non-BMP emoji line matching (< 8 runes) under ConPTY mangling
	tr.Process([]byte("\x1b[7;1H\x1b[2K  ? #66"))
	if !tr.RowMatchesPlainLine(7, "🛡 #66") {
		t.Fatalf("expected short non-BMP emoji line to match under ConPTY mangling")
	}

	// 6. Continuous high-frequency spinner output (every 15ms) must NOT starve hover underline repainting
	stopSpin := make(chan struct{})
	spinDone := make(chan struct{})
	go func() {
		defer close(spinDone)
		tk := time.NewTicker(15 * time.Millisecond); defer tk.Stop()
		for {
			select {
			case <-stopSpin: return
			case <-tk.C: s.handlePTYOutput([]byte("\x1b[1;1H◐"))
			}
		}
	}()
	outMu.Lock(); outBuf.Reset(); outMu.Unlock()
	acts = router.Feed([]byte("\x1b[<35;14;10m"))
	s.handleMouseEvent(acts[0].Mouse, router, func() {})
	waitOut("\x1b[4m[◈ Std ▾]\x1b[24m")
	close(stopSpin); <-spinDone
}

type syncBufWriter struct { mu *sync.Mutex; buf *bytes.Buffer }
func (w *syncBufWriter) Write(p []byte) (int, error) { w.mu.Lock(); defer w.mu.Unlock(); return w.buf.Write(p) }

type fakePTYSession struct { mu sync.Mutex; written bytes.Buffer; refreshes atomic.Int32 }
func (f *fakePTYSession) Start(context.Context, string, []string, []string) error { return nil }
func (f *fakePTYSession) Read([]byte) (int, error)                                { return 0, io.EOF }
func (f *fakePTYSession) Write(p []byte) (int, error)                             { f.mu.Lock(); defer f.mu.Unlock(); return f.written.Write(p) }
func (f *fakePTYSession) Close() error                                            { return nil }
func (f *fakePTYSession) Resize(uint16, uint16, uint16, uint16) error             { return nil }
func (f *fakePTYSession) Wait() error                                             { return nil }
func (f *fakePTYSession) PID() int                                                { return 4242 }
func (f *fakePTYSession) SignalRefresh()                                          { f.refreshes.Add(1) }

func TestModalAltScreenXTWINOPSAndHitmapCache(t *testing.T) {
	tmp := t.TempDir(); t.Setenv("HOME", tmp); t.Setenv("AGY_GEMINI_CONFIG_DIR", filepath.Join(tmp, "cfg")); t.Setenv("AGY_HUD_DATA_DIR", tmp); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("TERM", "xterm-256color"); t.Setenv("NO_COLOR", "")

	// 1. OutputTracker strips ConPTY XTWINOPS CSI 8;<h>;<w>t without harming surrounding text/CSI
	tr := NewOutputTracker(36); tr.SetTermSize(36, 187)
	out := tr.Process([]byte("pre\x1b[8;37;187t\x1b[2;1Hpost"))
	if bytes.Contains(out, []byte("\x1b[8;37;187t")) || string(out) != "pre\x1b[2;1Hpost" {
		t.Fatalf("XTWINOPS CSI 8;h;wt not stripped cleanly: %q", out)
	}

	// 2. OutputTracker clears MouseSuspended() and emits SeqEnableClickMouse when entering ?1049h
	tr.SetMouseSuspended(true)
	if !tr.MouseSuspended() { t.Fatal("expected suspended") }
	enterOut := tr.Process([]byte("\x1b[?1049h\x1b[?1000h\x1b[?1006h"))
	if tr.MouseSuspended() || !tr.AltScreen() || !tr.AgyMouseActive() {
		t.Fatalf("entering ?1049h must clear suspend: susp=%v alt=%v mouse=%v", tr.MouseSuspended(), tr.AltScreen(), tr.AgyMouseActive())
	}
	if !bytes.Contains(enterOut, []byte(SeqEnableClickMouse)) {
		t.Fatalf("expected SeqEnableClickMouse after entering ?1049h while suspended, got %q", enterOut)
	}

	// 3. Supervisor modal open/close preserves host ?1049h, suppresses ?1049l, re-asserts mouse, and keeps HUD hover/click working
	hm := core.PtyHitmap{
		SessionID: "conv-alt", WrapID: "w-alt-modal", LineCount: 1,
		PlainLines:  []string{"✦ Gemini │ [◈ Std ▾] │ [≡]"},
		StyledLines: []string{"\x1b[38;2;56;189;248m✦ Gemini\x1b[0m │ [◈ Std ▾] │ [≡]"},
		Rects: []core.Rect{
			{X: 11, Y: 0, W: 9, H: 1, ID: "pill.preset", ActionURI: "agy-hud://preset/next?s=conv-alt"},
			{X: 23, Y: 0, W: 3, H: 1, ID: "ctrl.dashboard", ActionURI: "agy-hud://dashboard/open?s=conv-alt"},
		},
		UpdatedAt: time.Now().UTC(),
	}
	if err := core.WriteJSONCompactAtomic(core.PtyHitmapPath("w-alt-modal"), hm); err != nil { t.Fatal(err) }

	var outMu sync.Mutex; var outBuf bytes.Buffer
	outW := &syncBufWriter{mu: &outMu, buf: &outBuf}
	fpty := &fakePTYSession{}
	loopCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &supervisor{
		opts: Options{
			HoverQuietGuard: -1,
			RunDashboardModalWithTab: func(ctx context.Context, _ string, _ int, _ io.Reader, out io.Writer) error {
				scr := term.NewScreen(out)
				scr.SetKeepAltScreen(term.KeepAltScreenFromContext(ctx))
				if err := scr.Enter(true, true, true); err != nil { return err }
				defer func() { _ = scr.Cleanup() }()
				_, _ = io.WriteString(out, "MODAL_BODY")
				return nil
			},
		},
		wrapID: "w-alt-modal", realStdout: outW, pty: fpty, tracker: tr, loopCtx: loopCtx, startBin: resolveLiveBin("", "", ""),
		rows: 36, cols: 187, overlayBuf: make([]byte, 0, 512), ptyOutNotify: make(chan struct{}, 1), reinjectCh: make(chan []byte, 8),
	}
	defer func() {
		cancel(); s.modalWG.Wait(); s.nudgeWG.Wait()
		s.outMu.Lock(); s.stopHoverTimerLocked(); s.stopScrollTimerLocked(); s.stopToastTimerLocked(); s.stopFrameTimerLocked(); s.stdoutClosed = true; s.outMu.Unlock()
	}()

	// Render HUD at row 35 while in alt-screen
	s.handlePTYOutput([]byte("\x1b[35;1H" + hm.StyledLines[0]))
	outMu.Lock(); outBuf.Reset(); outMu.Unlock()

	// Click [≡] (col 24, row 35) to open modal -> closes immediately -> wait for modal goroutine
	router := NewInputRouter()
	clickDash := router.Feed([]byte("\x1b[<0;24;35M"))
	s.handleActions(clickDash, router, func() {})
	s.modalWG.Wait()
	outMu.Lock(); modalOut := outBuf.String(); outMu.Unlock()
	if !strings.Contains(modalOut, "MODAL_BODY") { t.Fatalf("modal did not run: %q", modalOut) }
	if strings.Contains(modalOut, term.SeqAltScreenLeave) {
		t.Fatalf("closing modal while host is in alt-screen must NOT emit SeqAltScreenLeave: %q", modalOut)
	}
	if !strings.Contains(modalOut, term.SeqAltScreenEnter) || !strings.Contains(modalOut, SeqEnableClickMouse) {
		t.Fatalf("post-modal output missing ?1049h or SeqEnableClickMouse: %q", modalOut)
	}

	// Verify subsequent HUD hover underline still works after modal close
	s.handlePTYOutput([]byte("\x1b[35;1H" + hm.StyledLines[0]))
	s.flushPendingFrame()
	outMu.Lock(); outBuf.Reset(); outMu.Unlock()
	s.handleActions(router.Feed([]byte("\x1b[<35;14;35m")), router, func() {})
	outMu.Lock(); hovOut := outBuf.String(); outMu.Unlock()
	if !strings.Contains(hovOut, "\x1b[4m[◈ Std ▾]\x1b[24m") {
		t.Fatalf("hover underline failed after modal close: %q", hovOut)
	}

	// 4. Focus-In (\x1b[I) re-asserts mouse tracking on realStdout and forwards \x1b[I to PTY
	outMu.Lock(); outBuf.Reset(); outMu.Unlock()
	s.handleActions(router.Feed([]byte("\x1b[I")), router, func() {})
	outMu.Lock(); focusOut := outBuf.String(); outMu.Unlock()
	if !strings.Contains(focusOut, SeqEnableClickMouse) {
		t.Fatalf("Focus-In must re-assert SeqEnableClickMouse, got %q", focusOut)
	}
	if runtime.GOOS == "windows" && !strings.Contains(focusOut, SeqDisableWin32Input) {
		t.Fatalf("Windows Focus-In must re-assert SeqDisableWin32Input, got %q", focusOut)
	}
	fpty.mu.Lock(); ptyRx := fpty.written.String(); fpty.mu.Unlock()
	if !strings.Contains(ptyRx, "\x1b[I") { t.Fatalf("Focus-In was not forwarded to PTY: %q", ptyRx) }

	// 5. loadHitmap() caches pointer by (mtime, size) and refreshes on file update or removal
	hm1 := s.loadHitmap()
	hm2 := s.loadHitmap()
	if hm1 == nil || hm1 != hm2 { t.Fatalf("expected cached hitmap pointer reuse, got %p vs %p", hm1, hm2) }
	hmUpdated := hm
	hmUpdated.SessionID = "conv-alt-v2"
	hmUpdated.PlainLines = []string{"✦ Gemini │ [◈ Full ▾] │ [≡]"}
	hmUpdated.UpdatedAt = time.Now().UTC().Add(time.Second)
	if err := core.WriteJSONCompactAtomic(core.PtyHitmapPath("w-alt-modal"), hmUpdated); err != nil { t.Fatal(err) }
	hm3 := s.loadHitmap()
	if hm3 == nil || hm3 == hm1 || hm3.SessionID != "conv-alt-v2" {
		t.Fatalf("expected updated hitmap after write, got %+v", hm3)
	}
	_ = os.Remove(core.PtyHitmapPath("w-alt-modal"))
	if hm4 := s.loadHitmap(); hm4 != nil { t.Fatalf("expected nil hitmap after removal, got %+v", hm4) }
}

func buildBenchPTYChunk() []byte {
	var b bytes.Buffer; b.WriteString("\x1b[H\x1b[2J")
	for row := 1; row <= 38; row++ { fmt.Fprintf(&b, "\x1b[%d;1H\x1b[2K\x1b[38;2;56;189;248m│ \x1b[38;2;148;163;184mStep %02d: reading internal/ptywrap/tracker.go — 中文输出テスト\x1b[0m\r\n", row, row) }
	b.WriteString("\x1b[39;1H\x1b[2K\x1b]8;;http://agyhud.invalid/conv-bench/0/2\x07\x1b]8;;\x07\x1b[38;2;56;189;248m✦ Gemini 3.1 Pro\x1b[0m │ \x1b[38;2;52;211;153m🌿 main*\x1b[0m │ \x1b[38;2;251;191;36m🧠 68% ██████░░\x1b[0m │ [◈ Std ▾] │ [≡]\r\n")
	b.WriteString("\x1b[40;1H\x1b[2K\x1b]8;;http://agyhud.invalid/conv-bench/1/2\x07\x1b]8;;\x07\x1b[38;2;52;211;153m🔋 92% ↻2h14m\x1b[0m │ [#1 ui.png 1440x900 ×] │ ⏱ 14m\x1b[0m")
	for b.Len() < 12*1024 { b.WriteString("\x1b[38;2;148;163;184mstreaming token chunk output with ANSI colors and spacing... \x1b[0m") }
	return b.Bytes()
}
func BenchmarkOutputTrackerProcess12KB(b *testing.B) {
	chunk := buildBenchPTYChunk(); tr := NewOutputTracker(40); tr.SetTermSize(40, 220); b.SetBytes(int64(len(chunk))); b.ReportAllocs(); b.ResetTimer()
	for i := 0; i < b.N; i++ { if out, _, _ := tr.ProcessWithMeta(chunk); len(out) == 0 { b.Fatal("empty") } }
}
func BenchmarkOutputTrackerFindPlainLineTopRow(b *testing.B) {
	chunk := buildBenchPTYChunk(); tr := NewOutputTracker(40); tr.SetTermSize(40, 220); tr.Process(chunk)
	hm := &core.PtyHitmap{LineCount: 2, PlainLines: []string{"✦ Gemini 3.1 Pro │ 🌿 main* │ 🧠 68% ██████░░ │ [◈ Std ▾] │ [≡]", "🔋 92% ↻2h14m │ [#1 ui.png 1440x900 ×] │ ⏱ 14m"}, Rects: []core.Rect{{X: 48, Y: 0, W: 9, H: 1, ID: "pill.preset", ActionURI: "agy-hud://preset/next"}, {X: 60, Y: 0, W: 3, H: 1, ID: "pill.dash", ActionURI: "agy-hud://dashboard/open"}}}
	b.ReportAllocs(); b.ResetTimer()
	for i := 0; i < b.N; i++ { if inHud, hit := HitTestWithScreen(hm, 0, 40, tr, 50, 39); !inHud || hit == nil { b.Fatal("miss") } }
}
func BenchmarkInputRouterFeed(b *testing.B) {
	r := NewInputRouter(); stream := []byte("hello world\x1b[<35;52;39M\x1b[<0;52;39M\x1b[104;3u\x1b[200~/tmp/a.png\x1b[201~\x1b[A\r")
	b.SetBytes(int64(len(stream))); b.ReportAllocs(); b.ResetTimer()
	for i := 0; i < b.N; i++ { if len(r.Feed(stream)) == 0 { b.Fatal("empty") } }
}
func BenchmarkOverlayBubbleHoverAndSelection(b *testing.B) {
	tr := NewOutputTracker(24); tr.SetTermSize(24, 120)
	tr.Process([]byte("\x1b[1;1HHello world selection line\r\n\x1b[10;1H✦ Gemini │ [◈ Std ▾] │ [≡]"))
	s := &supervisor{realStdout: io.Discard, tracker: tr, overlayBuf: make([]byte, 0, 512), bubbleMsg: "Copied: hello", bubbleIcon: "✓", bubbleStep: 2}
	b.ReportAllocs(); b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.paintHoverLocked(10, 0, "✦ Gemini │ [◈ Std ▾] │ [≡]", 10, 0, "✦ Gemini │ \x1b[4m[◈ Std ▾]\x1b[24m │ [≡]")
		s.paintSelectionOverlay(1, 1, 1, 11)
		s.paintBubbleLocked()
	}
}
