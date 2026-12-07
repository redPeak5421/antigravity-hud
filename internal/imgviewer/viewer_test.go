package imgviewer

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/actions"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/i18n"
	"github.com/redpeak5421/antigravity-hud/internal/media"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

func setupHermeticEnv(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("AGY_HUD_DATA_DIR", filepath.Join(root, "hud-data"))
	t.Setenv("AGY_HUD_CONFIG", filepath.Join(root, "config.json"))
	t.Setenv("AGY_GEMINI_CONFIG_DIR", filepath.Join(root, "gemini-config"))
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(root, "app-data"))
	t.Setenv("AGY_HUD_LANGUAGE", "")
	t.Setenv("AGY_HUD_LANG", "")
	t.Setenv("AGY_HUD_IMAGE_PROTOCOL", "")
	t.Setenv("AGY_HUD_MOCK_CLIPBOARD", "")
	t.Setenv("NO_COLOR", "")
	t.Setenv("TMUX", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("KITTY_WINDOW_ID", "")
	t.Setenv("LC_TERMINAL", "")
	return root
}

func makeTestPNGBytes(t *testing.T, w, h int, c1, c2 color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		c := c1
		if y >= h/2 {
			c = c2
		}
		for x := 0; x < w; x++ {
			off := y*img.Stride + x*4
			img.Pix[off] = c.R
			img.Pix[off+1] = c.G
			img.Pix[off+2] = c.B
			img.Pix[off+3] = c.A
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		t.Fatalf("encode %dx%d png: %v", w, h, err)
	}
	return buf.Bytes()
}

func stageTestPNG(t *testing.T, sessionID, name string, w, h int, c1, c2 color.RGBA) (*core.StagedMediaItem, []byte) {
	t.Helper()
	raw := makeTestPNGBytes(t, w, h, c1, c2)
	item, err := media.StageBytes(sessionID, name, "image/png", raw, "file")
	if err != nil {
		t.Fatalf("StageBytes(%s): %v", name, err)
	}
	return item, raw
}

func assertPureForegroundChrome(t *testing.T, frame FrameResult, allowHalfBlockCanvas bool) {
	t.Helper()
	for row, line := range frame.Output.Lines {
		if strings.Contains(line, "\x1b]8;") {
			t.Fatalf("row %d contains forbidden OSC 8 hyperlink: %q", row, line)
		}
		if strings.Contains(line, "\x1b[7m") || strings.Contains(line, ";7m") {
			t.Fatalf("row %d contains forbidden reverse-video SGR: %q", row, line)
		}
		inCanvas := row >= frame.CanvasTopY && row <= frame.CanvasBotY
		if !inCanvas || !allowHalfBlockCanvas {
			if strings.Contains(line, "\x1b[48;") || strings.Contains(line, ";48;") {
				t.Fatalf("chrome row %d contains forbidden background SGR 48: %q", row, line)
			}
		} else {
			// On half-block canvas rows, 48;2 is allowed ONLY inside pixel cells, never on border chrome.
			if idx := strings.Index(line, "│ "); idx >= 0 {
				leftBorder := line[:idx+len("│ ")]
				if strings.Contains(leftBorder, "\x1b[48;") || strings.Contains(leftBorder, ";48;") {
					t.Fatalf("canvas row %d left border contains forbidden bg SGR: %q", row, leftBorder)
				}
			}
			if idx := strings.LastIndex(line, " │"); idx >= 0 {
				rightBorder := line[idx:]
				if strings.Contains(rightBorder, "\x1b[48;") || strings.Contains(rightBorder, ";48;") {
					t.Fatalf("canvas row %d right border contains forbidden bg SGR: %q", row, rightBorder)
				}
			}
		}
	}
}

func decodeKittyPayloadPNG(t *testing.T, payload string) []byte {
	t.Helper()
	var b64 strings.Builder
	rest := payload
	for len(rest) > 0 {
		start := strings.Index(rest, "\x1b_G")
		if start < 0 {
			break
		}
		rest = rest[start+3:]
		semi := strings.IndexByte(rest, ';')
		end := strings.Index(rest, "\x1b\\")
		if semi < 0 || end < 0 || semi > end {
			t.Fatalf("malformed Kitty APC chunk: %q", rest)
		}
		b64.WriteString(rest[semi+1 : end])
		rest = rest[end+2:]
	}
	raw, err := base64.StdEncoding.DecodeString(b64.String())
	if err != nil {
		t.Fatalf("base64 decode Kitty payload: %v", err)
	}
	return raw
}

func findRectByID(t *testing.T, rects []core.Rect, id string) core.Rect {
	t.Helper()
	for _, r := range rects {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("rect %q not found in %+v", id, rects)
	return core.Rect{}
}

func TestRenderInsetAllLanguagesThemesAndViewports(t *testing.T) {
	setupHermeticEnv(t)
	sessionID := "sess-lang-theme"
	stageTestPNG(t, sessionID, "Reel_2026-12-07_banner.png", 480, 120,
		color.RGBA{R: 56, G: 189, B: 248, A: 255}, color.RGBA{R: 15, G: 23, B: 42, A: 255})
	stageTestPNG(t, sessionID, "square_avatar.png", 189, 189,
		color.RGBA{R: 52, G: 211, B: 153, A: 255}, color.RGBA{R: 251, G: 191, B: 36, A: 255})

	viewports := []struct {
		name      string
		cols      int
		rows      int
		wantInset bool
	}{
		{name: "wide-inset", cols: 140, rows: 40, wantInset: true},
		{name: "medium-inset", cols: 100, rows: 28, wantInset: true},
		{name: "edge-inset", cols: 88, rows: 22, wantInset: true},
		{name: "narrow-full", cols: 70, rows: 20, wantInset: false},
		{name: "tiny-full", cols: 50, rows: 14, wantInset: false},
	}

	for _, lang := range i18n.AllLanguages() {
		t.Run("lang="+lang.Code, func(t *testing.T) {
			t.Setenv("AGY_HUD_LANGUAGE", lang.Code)
			cat := i18n.Lookup(lang.Code)

			for _, vp := range viewports {
				st := NewState(Options{
					SessionID: sessionID,
					Protocol:  "halfblock",
				})
				defer st.Close()

				frame := RenderFrame(st, vp.cols, vp.rows, 20.0, 40.0)
				if len(frame.Output.Lines) != vp.rows {
					t.Fatalf("%s: expected %d lines, got %d", vp.name, vp.rows, len(frame.Output.Lines))
				}

				if vp.wantInset {
					wantRect := core.Rect{X: 2, Y: 1, W: vp.cols - 4, H: vp.rows - 2, ID: "viewer:window"}
					if frame.WindowRect != wantRect {
						t.Fatalf("%s: WindowRect=%+v, want %+v", vp.name, frame.WindowRect, wantRect)
					}
					if frame.Output.Lines[0] != "" || frame.Output.Lines[vp.rows-1] != "" {
						t.Fatalf("%s: expected blank top/bottom inset margin rows", vp.name)
					}
				} else {
					wantRect := core.Rect{X: 0, Y: 0, W: vp.cols, H: vp.rows, ID: "viewer:window"}
					if frame.WindowRect != wantRect {
						t.Fatalf("%s: WindowRect=%+v, want %+v", vp.name, frame.WindowRect, wantRect)
					}
				}

				for i, ln := range frame.Output.Lines {
					if vw := term.VisibleWidth(ln); vw > vp.cols {
						t.Fatalf("lang=%s %s row %d VisibleWidth=%d > cols=%d: %q",
							lang.Code, vp.name, i, vw, vp.cols, term.StripANSI(ln))
					}
				}
				assertPureForegroundChrome(t, frame, true)

				if vp.cols >= 72 {
					plainTop := term.StripANSI(frame.Output.Lines[frame.WindowRect.Y])
					if !strings.Contains(plainTop, cat.ViewerTitle) {
						t.Fatalf("lang=%s %s top bar missing localized title %q: %q",
							lang.Code, vp.name, cat.ViewerTitle, plainTop)
					}
				}

				// Verify every clickable Rect lies within viewport bounds.
				for _, r := range frame.Output.Rects {
					if r.X < 0 || r.Y < 0 || r.X+r.W > vp.cols || r.Y+r.H > vp.rows {
						t.Fatalf("lang=%s %s rect %+v out of bounds (%dx%d)",
							lang.Code, vp.name, r, vp.cols, vp.rows)
					}
				}
			}
		})
	}

	themes := []string{
		"antigravity", "grok-neon", "catppuccin", "tokyo-night",
		"nord", "gruvbox", "zen-mono", "light",
	}
	for _, th := range themes {
		t.Run("theme="+th, func(t *testing.T) {
			t.Setenv("AGY_HUD_LANGUAGE", "en")
			st := NewState(Options{SessionID: sessionID, Protocol: "kitty"})
			defer st.Close()
			st.Config.Theme = th
			st.HoveredID = "viewer:close"
			frame := RenderFrame(st, 120, 28, 20.0, 40.0)
			assertPureForegroundChrome(t, frame, false)

			topRow := frame.Output.Lines[frame.WindowRect.Y]
			if !strings.Contains(topRow, "\x1b[4m") || !strings.Contains(topRow, "\x1b[24m") {
				t.Fatalf("theme=%s expected pure SGR underline on hovered close button, got %q", th, topRow)
			}
			if vw := term.VisibleWidth(topRow); vw > 120 {
				t.Fatalf("theme=%s hovered topRow VisibleWidth=%d > 120", th, vw)
			}
		})
	}

	t.Run("NO_COLOR", func(t *testing.T) {
		t.Setenv("NO_COLOR", "1")
		st := NewState(Options{SessionID: sessionID, Protocol: "kitty"})
		defer st.Close()
		frame := RenderFrame(st, 100, 24, 20.0, 40.0)
		for i, ln := range frame.Output.Lines {
			if strings.Contains(ln, "\x1b[") {
				t.Fatalf("NO_COLOR row %d unexpectedly contained SGR: %q", i, ln)
			}
		}
	})
}

func TestKittyHDLosslessHoverNoReuploadAndCleanup(t *testing.T) {
	setupHermeticEnv(t)
	sessionID := "sess-kitty-hd"

	_, png1 := stageTestPNG(t, sessionID, "wide_2322x444.png", 2322, 444,
		color.RGBA{R: 12, G: 74, B: 110, A: 255}, color.RGBA{R: 224, G: 242, B: 254, A: 255})
	stageTestPNG(t, sessionID, "thumb_189x189.png", 189, 189,
		color.RGBA{R: 244, G: 63, B: 94, A: 255}, color.RGBA{R: 251, G: 191, B: 36, A: 255})

	// 1. Direct RenderFrame lossless PNG verification & placement cache hit check.
	st := NewState(Options{
		SessionID: sessionID,
		Protocol:  "kitty",
	})
	defer st.Close()

	frame1 := RenderFrame(st, 120, 30, 20.0, 40.0)
	if frame1.Overlay.Protocol != "kitty" {
		t.Fatalf("Overlay.Protocol = %q, want kitty", frame1.Overlay.Protocol)
	}
	if !strings.HasPrefix(frame1.Overlay.EscapePayload, "\x1b_Ga=T,f=100,i=1,") {
		t.Fatalf("unexpected Kitty APC header: %.64q", frame1.Overlay.EscapePayload)
	}
	if !strings.Contains(frame1.Overlay.EscapePayload, "C=1,q=2") {
		t.Fatalf("Kitty APC missing C=1,q=2: %.80q", frame1.Overlay.EscapePayload)
	}
	decoded := decodeKittyPayloadPNG(t, frame1.Overlay.EscapePayload)
	if !bytes.Equal(decoded, png1) {
		t.Fatalf("Kitty 1.0x payload should be lossless original 2322x444 PNG (got %d bytes, want %d bytes)",
			len(decoded), len(png1))
	}
	if frame1.Overlay.TopRow < frame1.CanvasTopY+1 || frame1.Overlay.TopRow > frame1.CanvasBotY+1 {
		t.Fatalf("TopRow=%d outside 1-based canvas [%d..%d]",
			frame1.Overlay.TopRow, frame1.CanvasTopY+1, frame1.CanvasBotY+1)
	}
	if frame1.Overlay.LeftCol < frame1.WindowRect.X+3 || frame1.Overlay.LeftCol >= frame1.WindowRect.X+frame1.WindowRect.W-1 {
		t.Fatalf("LeftCol=%d outside canvas horizontal bounds", frame1.Overlay.LeftCol)
	}
	assertPureForegroundChrome(t, frame1, false)

	// Verify placement cache returns identical pointer on hover redraw.
	if len(st.cache) != 1 {
		t.Fatalf("expected 1 placement cache entry, got %d", len(st.cache))
	}
	var cachedPtr *media.HiResPlacement
	for _, v := range st.cache {
		cachedPtr = v
	}
	closeRect := findRectByID(t, frame1.Output.Rects, "viewer:close")
	st.HoveredID = closeRect.ID
	frameHover := RenderFrame(st, 120, 30, 20.0, 40.0)
	if frameHover.Overlay.PlacementKey != frame1.Overlay.PlacementKey {
		t.Fatalf("hover changed PlacementKey: %q != %q", frameHover.Overlay.PlacementKey, frame1.Overlay.PlacementKey)
	}
	if len(st.cache) != 1 {
		t.Fatalf("hover unexpectedly added cache entries: %d", len(st.cache))
	}
	for _, v := range st.cache {
		if v != cachedPtr {
			t.Fatalf("hover unexpectedly rebuilt HiResPlacement instead of hitting cache")
		}
	}

	// 2. End-to-end Run() lifecycle:
	//    initial upload -> mouse hover (ZERO re-upload!) -> next image (delete + upload) ->
	//    toggle halfblock (delete + ▀ pixels) -> toggle back to kitty -> Kitty CSI-u Esc (delete BEFORE ?1049l)
	inR, inW := io.Pipe()
	var outBuf syncBuffer

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	doneCh := make(chan error, 1)
	go func() {
		doneCh <- Run(ctx, Options{
			SessionID: sessionID,
			Protocol:  "kitty",
			Width:     120,
			Height:    30,
			In:        inR,
			Out:       &outBuf,
		})
	}()

	waitFor := func(desc string, pred func(string) bool) string {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			s := outBuf.String()
			if pred(s) {
				return s
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s; output len=%d", desc, len(outBuf.String()))
		return ""
	}

	// Initial frame uploaded Kitty texture once.
	s0 := waitFor("initial Kitty upload", func(s string) bool {
		return strings.Count(s, "\x1b_Ga=T,") == 1 && strings.Contains(s, term.SeqSyncEnd)
	})
	hoverStart := len(s0)

	// Send SGR mouse motion onto Close button (1-based coordinates).
	hoverSeq := fmt.Sprintf("\x1b[<35;%d;%dM", closeRect.X+1, closeRect.Y+1)
	_, _ = io.WriteString(inW, hoverSeq)

	sHover := waitFor("hover underline chrome-only redraw", func(s string) bool {
		delta := s[hoverStart:]
		return strings.Contains(delta, "\x1b[4m") && strings.Contains(delta, term.SeqSyncEnd)
	})
	hoverDelta := sHover[hoverStart:]
	if strings.Contains(hoverDelta, "\x1b_Ga=T,") {
		t.Fatalf("mouse hover must NOT re-upload Kitty GPU texture")
	}
	if strings.Contains(hoverDelta, media.KittyDeleteAllSeq) {
		t.Fatalf("mouse hover must NOT delete Kitty GPU texture")
	}
	canvasProbe := fmt.Sprintf("\x1b[%d;1H", frame1.CanvasTopY+1)
	if strings.Contains(hoverDelta, canvasProbe) {
		t.Fatalf("mouse hover must NOT repaint canvas row %d", frame1.CanvasTopY+1)
	}

	// Switch to image #2 via Right arrow -> emits KittyDeleteAllSeq + second upload.
	nextStart := len(sHover)
	_, _ = io.WriteString(inW, "\x1b[C")
	sNext := waitFor("next image Kitty re-upload", func(s string) bool {
		delta := s[nextStart:]
		return strings.Contains(delta, media.KittyDeleteAllSeq) &&
			strings.Contains(delta, "\x1b_Ga=T,") &&
			strings.Contains(delta, "thumb_189x189.png")
	})

	// Toggle mode with 'm' -> switches to halfblock (deletes Kitty texture, paints ▀ pixels).
	toggleStart := len(sNext)
	_, _ = io.WriteString(inW, "m")
	sHB := waitFor("toggle to halfblock", func(s string) bool {
		delta := s[toggleStart:]
		return strings.Contains(delta, media.KittyDeleteAllSeq) &&
			strings.Contains(delta, "▀") &&
			strings.Contains(delta, "48;2;")
	})

	// Toggle back to Kitty with 'm' -> uploads again.
	backStart := len(sHB)
	_, _ = io.WriteString(inW, "m")
	sBack := waitFor("toggle back to kitty", func(s string) bool {
		delta := s[backStart:]
		return strings.Contains(delta, "\x1b_Ga=T,")
	})

	// Close using Kitty CSI-u Escape (\x1b[27u) -> must emit KittyDeleteAllSeq BEFORE SeqAltScreenLeave!
	exitStart := len(sBack)
	_, _ = io.WriteString(inW, "\x1b[27u")
	_ = inW.Close()

	select {
	case err := <-doneCh:
		if err != nil {
			t.Fatalf("Run returned error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not exit on Kitty CSI-u Esc")
	}

	exitTail := outBuf.String()[exitStart:]
	delIdx := strings.Index(exitTail, media.KittyDeleteAllSeq)
	leaveIdx := strings.Index(exitTail, term.SeqAltScreenLeave)
	if delIdx < 0 {
		t.Fatalf("exit sequence missing KittyDeleteAllSeq")
	}
	if leaveIdx < 0 {
		t.Fatalf("exit sequence missing SeqAltScreenLeave")
	}
	if delIdx >= leaveIdx {
		t.Fatalf("KittyDeleteAllSeq (idx %d) MUST occur before SeqAltScreenLeave (idx %d)", delIdx, leaveIdx)
	}
	if !strings.Contains(exitTail, term.SeqMouseDisableAll) || !strings.Contains(exitTail, term.SeqCursorShow) {
		t.Fatalf("exit sequence missing mouse disable / cursor show cleanup")
	}
}

func TestITerm2AndHalfBlockModesAndToggle(t *testing.T) {
	setupHermeticEnv(t)
	sessionID := "sess-iterm2"
	stageTestPNG(t, sessionID, "chart.png", 320, 180,
		color.RGBA{R: 99, G: 102, B: 241, A: 255}, color.RGBA{R: 16, G: 185, B: 129, A: 255})

	// 1. iTerm2 OSC 1337 mode + toggle to halfblock and back.
	st := NewState(Options{
		SessionID: sessionID,
		Protocol:  "iterm2",
	})
	defer st.Close()

	frameITerm := RenderFrame(st, 100, 26, 20.0, 40.0)
	if frameITerm.Overlay.Protocol != "iterm2" {
		t.Fatalf("Overlay.Protocol = %q, want iterm2", frameITerm.Overlay.Protocol)
	}
	if !strings.HasPrefix(frameITerm.Overlay.EscapePayload, "\x1b]1337;File=inline=1;") {
		t.Fatalf("expected OSC 1337 payload, got %.64q", frameITerm.Overlay.EscapePayload)
	}
	if !strings.Contains(frameITerm.Overlay.EscapePayload, "doNotMoveCursor=1:") {
		t.Fatalf("iTerm2 payload missing doNotMoveCursor=1")
	}
	assertPureForegroundChrome(t, frameITerm, false)

	// Toggle 'm' -> halfblock
	if !st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'm'}}) {
		t.Fatal("expected 'm' to mark dirty")
	}
	frameHB := RenderFrame(st, 100, 26, 20.0, 40.0)
	if frameHB.Overlay.Protocol != "halfblock" || frameHB.Overlay.EscapePayload != "" {
		t.Fatalf("expected halfblock after toggle, got %+v", frameHB.Overlay)
	}
	if !strings.Contains(frameHB.Output.Text, "▀") {
		t.Fatal("expected halfblock ▀ pixels after toggle")
	}
	assertPureForegroundChrome(t, frameHB, true)

	// Toggle 'm' again -> back to iterm2
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'm'}})
	if st.EffectiveProtocol() != "iterm2" {
		t.Fatalf("expected protocol to toggle back to iterm2, got %q", st.EffectiveProtocol())
	}

	// 2. When auto resolves to halfblock (e.g. TMUX=1), 'm' stays cleanly in halfblock with status hint.
	t.Setenv("TMUX", "/tmp/tmux-1000/default,123,0")
	stAuto := NewState(Options{SessionID: sessionID, Protocol: "auto"})
	defer stAuto.Close()
	if stAuto.EffectiveProtocol() != "halfblock" {
		t.Fatalf("expected TMUX auto to resolve halfblock, got %q", stAuto.EffectiveProtocol())
	}
	stAuto.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'm'}})
	if stAuto.EffectiveProtocol() != "halfblock" {
		t.Fatalf("expected 'm' in tmux auto mode to stay halfblock, got %q", stAuto.EffectiveProtocol())
	}
	if stAuto.StatusMsg == "" {
		t.Fatal("expected status hint when toggling mode in halfblock-only terminal")
	}

	// 3. Dump() and Run(Dump:true) render self-contained halfblock snapshot.
	var dumpBuf bytes.Buffer
	if err := Run(context.Background(), Options{
		SessionID: sessionID,
		Dump:      true,
		Width:     96,
		Height:    24,
		Out:       &dumpBuf,
	}); err != nil {
		t.Fatalf("Run(Dump:true) error: %v", err)
	}
	if !strings.Contains(dumpBuf.String(), "▀") || !strings.Contains(dumpBuf.String(), "chart.png") {
		t.Fatalf("Dump output missing halfblock pixels or filename")
	}
	if strings.Contains(dumpBuf.String(), "\x1b]8;") {
		t.Fatalf("Dump output contains forbidden OSC 8")
	}
}

func TestInteractiveZoomPanNavigationPinDeleteAndMarginClose(t *testing.T) {
	setupHermeticEnv(t)
	sessionID := "sess-interact"

	it1, _ := stageTestPNG(t, sessionID, "alpha.png", 400, 300,
		color.RGBA{R: 255, G: 0, B: 0, A: 255}, color.RGBA{R: 0, G: 0, B: 255, A: 255})
	it2, _ := stageTestPNG(t, sessionID, "beta.png", 300, 200,
		color.RGBA{R: 0, G: 255, B: 0, A: 255}, color.RGBA{R: 255, G: 255, B: 0, A: 255})
	it3, _ := stageTestPNG(t, sessionID, "gamma.png", 200, 200,
		color.RGBA{R: 200, G: 100, B: 255, A: 255}, color.RGBA{R: 20, G: 20, B: 30, A: 255})

	// Write a SnapshotCachePath to verify pin/delete syncs snapshot.StagedMedia atomically.
	snap := core.HudSnapshot{
		SessionID:      sessionID,
		ConversationID: sessionID,
		StagedMedia:    []core.StagedMediaItem{*it1, *it2, *it3},
	}
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(sessionID), &snap); err != nil {
		t.Fatalf("write snapshot: %v", err)
	}

	// Verify InitialTargetID resolution (#2, ID, filename).
	for _, tc := range []struct {
		target string
		wantID string
	}{
		{"#2", it2.ID},
		{"2", it2.ID},
		{it3.ID, it3.ID},
		{"gamma.png", it3.ID},
	} {
		s := NewState(Options{SessionID: sessionID, InitialTargetID: tc.target, Protocol: "halfblock"})
		if len(s.Items) != 3 || s.Items[s.Selected].ID != tc.wantID {
			t.Fatalf("InitialTargetID=%q selected %+v, want ID=%q", tc.target, s.Items[s.Selected], tc.wantID)
		}
		s.Close()
	}

	st := NewState(Options{SessionID: sessionID, Protocol: "halfblock"})
	defer st.Close()
	RenderFrame(st, 120, 30, 20.0, 40.0)

	// Prev/Next navigation with arrows & number keys & filmstrip click.
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRight}})
	if st.Selected != 1 {
		t.Fatalf("after Right: Selected=%d, want 1", st.Selected)
	}
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: '3'}})
	if st.Selected != 2 {
		t.Fatalf("after '3': Selected=%d, want 2", st.Selected)
	}
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyLeft}})
	if st.Selected != 1 {
		t.Fatalf("after Left: Selected=%d, want 1", st.Selected)
	}
	frame := RenderFrame(st, 120, 30, 20.0, 40.0)
	film0 := findRectByID(t, frame.Output.Rects, "viewer:film:0")
	st.StepEvent(term.InputEvent{
		Kind: term.EventMouse,
		Mouse: term.MouseEvent{
			X: film0.X, Y: film0.Y,
			Button: term.MouseButtonLeft, Action: term.MouseActionPress,
		},
	})
	if st.Selected != 0 {
		t.Fatalf("after clicking filmstrip #1: Selected=%d, want 0", st.Selected)
	}

	// Zoom steps: 1.0 -> 1.5 -> 2.0 -> 3.0 -> 4.0 -> clamp 4.0 -> zoom out -> fit
	for _, wantZ := range []float64{1.5, 2.0, 3.0, 4.0} {
		st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: '+'}})
		if st.Zoom != wantZ {
			t.Fatalf("zoomIn got %.2f, want %.2f", st.Zoom, wantZ)
		}
	}
	if st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: '+'}}) {
		t.Fatal("zoomIn past 4.0 should not change")
	}

	// Pan with WASD & arrows while zoomed (clamped to [-1, 1]).
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'd'}})
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 's'}})
	if st.PanX != 0.25 || st.PanY != 0.25 {
		t.Fatalf("after d+s pan: (%v, %v), want (0.25, 0.25)", st.PanX, st.PanY)
	}
	for i := 0; i < 6; i++ {
		st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRight}})
	}
	if st.PanX != 1.0 {
		t.Fatalf("PanX did not clamp at 1.0: got %v", st.PanX)
	}
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'a'}})
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'w'}})
	if st.PanX != 0.75 || st.PanY != 0.0 {
		t.Fatalf("after a+w pan: (%v, %v), want (0.75, 0.0)", st.PanX, st.PanY)
	}

	// Verify footer switches to ViewerPanHelp while zoomed.
	zoomedFrame := RenderFrame(st, 140, 30, 20.0, 40.0)
	botLine := term.StripANSI(zoomedFrame.Output.Lines[zoomedFrame.WindowRect.Y+zoomedFrame.WindowRect.H-1])
	if !strings.Contains(botLine, "WASD") {
		t.Fatalf("zoomed footer missing pan help: %q", botLine)
	}

	// While zoomed, ']' switches images and resets zoom/pan cleanly.
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: ']'}})
	if st.Selected != 1 || st.Zoom != 1.0 || st.PanX != 0 || st.PanY != 0 {
		t.Fatalf("after ']' while zoomed: sel=%d zoom=%v pan=(%v,%v)", st.Selected, st.Zoom, st.PanX, st.PanY)
	}

	// Zoom + Fit reset via '0'
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: '='}})
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyDown}})
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: '0'}})
	if st.Zoom != 1.0 || st.PanX != 0 || st.PanY != 0 {
		t.Fatalf("after '0' fit: zoom=%v pan=(%v,%v)", st.Zoom, st.PanX, st.PanY)
	}

	// Pin via 'p' -> updates disk manifest AND SnapshotCachePath!
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'p'}})
	if !st.Items[st.Selected].Pinned {
		t.Fatal("expected selected item to be Pinned after 'p'")
	}
	stagedDisk, err := media.ListStaged(sessionID)
	if err != nil || len(stagedDisk) != 3 || !stagedDisk[1].Pinned {
		t.Fatalf("expected staged[1].Pinned=true on disk, got %+v (err=%v)", stagedDisk, err)
	}
	var cachedSnap core.HudSnapshot
	if err := core.ReadJSONSafe(core.SnapshotCachePath(sessionID), &cachedSnap); err != nil {
		t.Fatalf("read cached snapshot: %v", err)
	}
	if len(cachedSnap.StagedMedia) != 3 || !cachedSnap.StagedMedia[1].Pinned {
		t.Fatalf("expected SnapshotCachePath to reflect Pinned=true, got %+v", cachedSnap.StagedMedia)
	}

	// Click inside canvas (non-button) must NOT close; click outside inset margin MUST close!
	fInset := RenderFrame(st, 120, 30, 20.0, 40.0)
	st.StepEvent(term.InputEvent{
		Kind:  term.EventMouse,
		Mouse: term.MouseEvent{X: 60, Y: fInset.CanvasTopY + 1, Button: term.MouseButtonLeft, Action: term.MouseActionPress},
	})
	if st.QuitRequested {
		t.Fatal("clicking inside canvas must not close sub-window")
	}
	for _, pt := range [][2]int{{10, 0}, {0, 10}, {119, 10}, {10, 29}} {
		st.QuitRequested = false
		st.StepEvent(term.InputEvent{
			Kind:  term.EventMouse,
			Mouse: term.MouseEvent{X: pt[0], Y: pt[1], Button: term.MouseButtonLeft, Action: term.MouseActionPress},
		})
		if !st.QuitRequested {
			t.Fatalf("clicking outside inset margin at (%d,%d) should close sub-window", pt[0], pt[1])
		}
	}
	st.QuitRequested = false

	// Delete items with 'x', KeyDelete, and custom ActionDeps.RemoveStaged -> auto-close on last item!
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'x'}})
	if len(st.Items) != 2 || st.QuitRequested {
		t.Fatalf("after 1st delete: len=%d quit=%v", len(st.Items), st.QuitRequested)
	}
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyDelete}})
	if len(st.Items) != 1 || st.QuitRequested {
		t.Fatalf("after 2nd delete: len=%d quit=%v", len(st.Items), st.QuitRequested)
	}
	var removedID string
	st.Opts.ActionDeps = actions.ActionDeps{
		RemoveStaged: func(convID, idOrIndex string) error {
			removedID = idOrIndex
			return media.RemoveStaged(convID, idOrIndex)
		},
	}
	st.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'd'}})
	if removedID == "" {
		t.Fatal("expected ActionDeps.RemoveStaged to be invoked")
	}
	if len(st.Items) != 0 || !st.QuitRequested {
		t.Fatalf("deleting last image must auto-close sub-window: len=%d quit=%v", len(st.Items), st.QuitRequested)
	}
	var cachedSnapAfter core.HudSnapshot
	if err := core.ReadJSONSafe(core.SnapshotCachePath(sessionID), &cachedSnapAfter); err != nil {
		t.Fatalf("read cached snapshot after delete: %v", err)
	}
	if len(cachedSnapAfter.StagedMedia) != 0 {
		t.Fatalf("expected SnapshotCachePath StagedMedia empty after deleting all, got %d", len(cachedSnapAfter.StagedMedia))
	}
}

func TestClipboardInitialTargetAndCleanup(t *testing.T) {
	root := setupHermeticEnv(t)
	sessionID := "sess-clip"

	// Case 1: Mock clipboard backed by a file path.
	clipPath := filepath.Join(root, "clip-shot.png")
	pngBytes := makeTestPNGBytes(t, 240, 120,
		color.RGBA{R: 14, G: 165, B: 233, A: 255}, color.RGBA{R: 2, G: 132, B: 199, A: 255})
	if err := os.WriteFile(clipPath, pngBytes, 0o600); err != nil {
		t.Fatalf("write clip file: %v", err)
	}
	t.Setenv("AGY_HUD_MOCK_CLIPBOARD", clipPath)

	st := NewState(Options{
		SessionID:       sessionID,
		InitialTargetID: "clipboard",
		Protocol:        "halfblock",
	})
	defer st.Close()

	if len(st.Items) != 1 || st.Items[0].Kind != "clipboard" {
		t.Fatalf("expected clipboard item loaded, got %+v", st.Items)
	}
	frame := RenderFrame(st, 100, 24, 20.0, 40.0)
	if !strings.Contains(frame.Output.Text, "▀") {
		t.Fatal("expected clipboard halfblock preview rendered")
	}

	// Case 2: Mock clipboard backed purely by base64 (creates & cleans temp file).
	mockJSONPath := filepath.Join(root, "mock-clip.json")
	mockState := media.MockClipboardState{
		ChangeCount: 42,
		ImageBase64: base64.StdEncoding.EncodeToString(pngBytes),
		Mime:        "image/png",
	}
	rawJSON, _ := json.Marshal(mockState)
	if err := os.WriteFile(mockJSONPath, rawJSON, 0o600); err != nil {
		t.Fatalf("write mock clip json: %v", err)
	}
	t.Setenv("AGY_HUD_MOCK_CLIPBOARD", mockJSONPath)

	st2 := NewState(Options{
		SessionID:       sessionID,
		InitialTargetID: "clipboard",
		Protocol:        "halfblock",
	})
	if len(st2.Items) != 1 || st2.clipTempPath == "" {
		t.Fatalf("expected temp-backed clipboard item, got items=%+v temp=%q", st2.Items, st2.clipTempPath)
	}
	tempPath := st2.clipTempPath
	if _, err := os.Stat(tempPath); err != nil {
		t.Fatalf("temp clipboard file missing: %v", err)
	}
	st2.Close()
	if _, err := os.Stat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("expected Close() to remove temp clipboard file %q", tempPath)
	}
}

func TestRunEmptyStateAndKittyCSIuClose(t *testing.T) {
	setupHermeticEnv(t)
	var out bytes.Buffer
	err := Run(context.Background(), Options{
		SessionID: "sess-empty",
		Protocol:  "halfblock",
		Width:     90,
		Height:    24,
		In:        bytes.NewReader([]byte("\x1b[27u")),
		Out:       &out,
	})
	if err != nil {
		t.Fatalf("Run empty error: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, term.SeqAltScreenEnter) || !strings.Contains(got, term.SeqAltScreenLeave) {
		t.Fatal("missing alt-screen enter/leave")
	}
	if !strings.Contains(got, term.SeqMouseEnableAll) || !strings.Contains(got, term.SeqMouseDisableAll) {
		t.Fatal("missing mouse enable/disable")
	}
	if !strings.Contains(term.StripANSI(got), i18n.Lookup("en").Tab3MediaEmpty) {
		t.Fatalf("empty state output missing empty message")
	}
}

func TestMouseWheelToolbarButtonsCorruptFallbackAndFilmstripOverflow(t *testing.T) {
	setupHermeticEnv(t)
	sessionID := "sess-extra"

	// Hydrate theme & language from SessionStatePath without env overrides.
	uiState := core.SessionUIState{
		ConversationID: sessionID,
		ActiveTheme:    "catppuccin",
		ActiveLanguage: "zh-CN",
		UpdatedAt:      time.Now().UTC(),
	}
	if err := core.WriteJSONCompactAtomic(core.SessionStatePath(sessionID), &uiState); err != nil {
		t.Fatalf("write session ui state: %v", err)
	}

	// Stage 8 distinct images to exercise filmstrip overflow + windowing around selected item.
	for i := 0; i < 8; i++ {
		stageTestPNG(t, sessionID, fmt.Sprintf("screenshot_%02d_longname.png", i+1), 160+i*10, 120,
			color.RGBA{R: uint8(30 * i), G: 120, B: 220, A: 255}, color.RGBA{R: 15, G: 20, B: 30, A: 255})
	}

	st := NewState(Options{
		SessionID: sessionID,
		Protocol:  "halfblock",
	})
	defer st.Close()

	if st.Config.Theme != "catppuccin" || st.Config.Language != "zh-CN" {
		t.Fatalf("expected hydrated theme=catppuccin lang=zh-CN, got theme=%q lang=%q",
			st.Config.Theme, st.Config.Language)
	}

	// Render filmstrip on moderate width (96 cols) with item #5 selected -> stays in bounds & shows overflow.
	st.Selected = 4
	frame := RenderFrame(st, 96, 24, 20.0, 40.0)
	for i, ln := range frame.Output.Lines {
		if vw := term.VisibleWidth(ln); vw > 96 {
			t.Fatalf("overflow filmstrip row %d VisibleWidth=%d > 96", i, vw)
		}
	}
	assertPureForegroundChrome(t, frame, true)
	filmRow := term.StripANSI(frame.Output.Lines[frame.CanvasBotY+1])
	if !strings.Contains(filmRow, "#5") || !strings.Contains(filmRow, "+") {
		t.Fatalf("expected selected #5 and overflow indicator in filmstrip row: %q", filmRow)
	}

	// Mouse wheel switches images at 1.0x.
	st.StepEvent(term.InputEvent{Kind: term.EventMouse, Mouse: term.MouseEvent{Action: term.MouseActionWheelDown}})
	if st.Selected != 5 {
		t.Fatalf("WheelDown at 1.0x: Selected=%d, want 5", st.Selected)
	}
	st.StepEvent(term.InputEvent{Kind: term.EventMouse, Mouse: term.MouseEvent{Action: term.MouseActionWheelUp}})
	if st.Selected != 4 {
		t.Fatalf("WheelUp at 1.0x: Selected=%d, want 4", st.Selected)
	}

	// Click toolbar buttons: zoom-in, pan-right, zoom-fit, mode toggle, close.
	clickRect := func(id string) {
		t.Helper()
		f := RenderFrame(st, 160, 30, 20.0, 40.0)
		r := findRectByID(t, f.Output.Rects, id)
		st.StepEvent(term.InputEvent{
			Kind:  term.EventMouse,
			Mouse: term.MouseEvent{X: r.X, Y: r.Y, Button: term.MouseButtonLeft, Action: term.MouseActionPress},
		})
	}
	clickRect("viewer:zoom-in")
	if st.Zoom != 1.5 {
		t.Fatalf("after clicking viewer:zoom-in: Zoom=%v, want 1.5", st.Zoom)
	}
	clickRect("viewer:pan-right")
	if st.PanX != 0.25 {
		t.Fatalf("after clicking viewer:pan-right: PanX=%v, want 0.25", st.PanX)
	}

	// Mouse wheel pans when zoomed (Shift pans horizontally).
	st.StepEvent(term.InputEvent{Kind: term.EventMouse, Mouse: term.MouseEvent{Action: term.MouseActionWheelDown}})
	if st.PanY != 0.25 {
		t.Fatalf("WheelDown while zoomed: PanY=%v, want 0.25", st.PanY)
	}
	st.StepEvent(term.InputEvent{Kind: term.EventMouse, Mouse: term.MouseEvent{Action: term.MouseActionWheelUp, Shift: true}})
	if st.PanX != 0.0 {
		t.Fatalf("Shift+WheelUp while zoomed: PanX=%v, want 0.0", st.PanX)
	}

	clickRect("viewer:zoom-fit")
	if st.Zoom != 1.0 || st.PanX != 0 || st.PanY != 0 {
		t.Fatalf("after clicking viewer:zoom-fit: zoom=%v pan=(%v,%v)", st.Zoom, st.PanX, st.PanY)
	}
	clickRect("viewer:close")
	if !st.QuitRequested {
		t.Fatal("clicking viewer:close must request quit")
	}

	// Corrupt image file renders graceful localized fallback without panicking or emitting bg SGR.
	badPath := filepath.Join(t.TempDir(), "corrupt.png")
	if err := os.WriteFile(badPath, []byte("not-a-valid-png"), 0o600); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}
	stBad := NewState(Options{SessionID: "sess-bad", Protocol: "halfblock"})
	defer stBad.Close()
	stBad.Config.Language = "en"
	stBad.Items = []ViewerItem{{Kind: "staged", ID: "bad-1", Index: 1, Name: "corrupt.png", Path: badPath, Bytes: 15}}
	badFrame := RenderFrame(stBad, 100, 24, 20.0, 40.0)
	assertPureForegroundChrome(t, badFrame, false)
	if !strings.Contains(term.StripANSI(badFrame.Output.Text), i18n.Lookup("en").LightboxDecodeError) {
		t.Fatalf("expected decode error fallback in corrupt frame")
	}
}

func TestAuditEdgeCasesPlacementKeyCtrlGuardFilmstripAndTempCleanup(t *testing.T) {
	root := setupHermeticEnv(t)

	// 1. Kitty PlacementKey stability on hover/status vs invalidation on resize/cellPx/theme.
	const pendingSess = "pending-wrap-audit-7"
	it1, _ := stageTestPNG(t, pendingSess, "very_long_first_screenshot_name_2026.png", 640, 360,
		color.RGBA{R: 56, G: 189, B: 248, A: 255}, color.RGBA{R: 15, G: 23, B: 42, A: 255})
	stageTestPNG(t, pendingSess, "very_long_second_screenshot_name_2026.png", 320, 240,
		color.RGBA{R: 52, G: 211, B: 153, A: 255}, color.RGBA{R: 30, G: 41, B: 59, A: 255})
	stageTestPNG(t, pendingSess, "very_long_third_screenshot_name_2026.png", 320, 240,
		color.RGBA{R: 251, G: 191, B: 36, A: 255}, color.RGBA{R: 30, G: 41, B: 59, A: 255})

	st := NewState(Options{SessionID: pendingSess, Protocol: "kitty"})
	defer st.Close()
	if st.SessionID != pendingSess || len(st.Items) != 3 {
		t.Fatalf("expected pending session %q with 3 items, got %q len=%d", pendingSess, st.SessionID, len(st.Items))
	}

	fBase := RenderFrame(st, 120, 30, 20.0, 40.0)
	st.HoveredID = "viewer:close"
	fHov := RenderFrame(st, 120, 30, 20.0, 40.0)
	if fHov.Overlay.PlacementKey != fBase.Overlay.PlacementKey {
		t.Fatalf("hover changed PlacementKey: %q != %q", fHov.Overlay.PlacementKey, fBase.Overlay.PlacementKey)
	}
	fResized := RenderFrame(st, 118, 30, 20.0, 40.0)
	if fResized.Overlay.PlacementKey == fBase.Overlay.PlacementKey {
		t.Fatalf("cols resize did not change PlacementKey")
	}
	fCellPx := RenderFrame(st, 120, 30, 18.0, 36.0)
	if fCellPx.Overlay.PlacementKey == fBase.Overlay.PlacementKey {
		t.Fatalf("cellPx change did not change PlacementKey")
	}
	st.Config.Theme = "nord"
	fTheme := RenderFrame(st, 120, 30, 20.0, 40.0)
	if fTheme.Overlay.PlacementKey == fBase.Overlay.PlacementKey {
		t.Fatalf("theme change did not change PlacementKey")
	}

	// 2. Ctrl+D / Ctrl+X / Alt+d must NEVER accidentally delete staged images!
	for _, ev := range []term.InputEvent{
		{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'd', Ctrl: true}},
		{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'x', Ctrl: true}},
		{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'd', Alt: true}},
	} {
		if st.StepEvent(ev) {
			t.Fatalf("modified chord %+v should not trigger destructive action", ev.Key)
		}
		if len(st.Items) != 3 {
			t.Fatalf("modified chord %+v unexpectedly deleted staged item", ev.Key)
		}
	}

	// 3. Narrow & ultra-narrow filmstrip with Selected > 0 ALWAYS renders selected pill & clickable rect!
	st.Selected = 2
	for _, dims := range [][2]int{{50, 14}, {28, 12}} {
		fNarrow := RenderFrame(st, dims[0], dims[1], 20.0, 40.0)
		for i, ln := range fNarrow.Output.Lines {
			if vw := term.VisibleWidth(ln); vw > dims[0] {
				t.Fatalf("narrow %dx%d row %d VisibleWidth=%d > %d", dims[0], dims[1], i, vw, dims[0])
			}
		}
		selRect := findRectByID(t, fNarrow.Output.Rects, "viewer:film:2")
		if selRect.W <= 0 || selRect.X+selRect.W > dims[0] {
			t.Fatalf("narrow %dx%d invalid selected filmstrip rect: %+v", dims[0], dims[1], selRect)
		}
		filmRow := term.StripANSI(fNarrow.Output.Lines[fNarrow.CanvasBotY+1])
		if !strings.Contains(filmRow, "#3") {
			t.Fatalf("narrow %dx%d filmstrip dropped selected pill #3: %q", dims[0], dims[1], filmRow)
		}
	}

	// 4. Multiline error StatusMsg is sanitized to 1 clean row with exact viewport width.
	st.StatusMsg = "delete failed\nsecond line\rthird"
	fStatus := RenderFrame(st, 70, 20, 20.0, 40.0)
	if len(fStatus.Output.Lines) != 20 {
		t.Fatalf("multiline StatusMsg broke line count: got %d, want 20", len(fStatus.Output.Lines))
	}
	bot := fStatus.Output.Lines[len(fStatus.Output.Lines)-1]
	if strings.ContainsAny(bot, "\r\n") || term.VisibleWidth(bot) > 70 {
		t.Fatalf("multiline StatusMsg leaked newline or overflowed width: %q", term.StripANSI(bot))
	}

	// 5. Temp clipboard preview file is removed immediately on Reload() and on clipboard delete (zero leaks).
	pngBytes := makeTestPNGBytes(t, 120, 80,
		color.RGBA{R: 56, G: 189, B: 248, A: 255}, color.RGBA{R: 15, G: 23, B: 42, A: 255})
	mockJSONPath := filepath.Join(root, "mock-clip-reload.json")
	writeMockClip := func(b64 string, cc int64) {
		raw, _ := json.Marshal(media.MockClipboardState{
			ChangeCount: cc,
			ImageBase64: b64,
			Mime:        "image/png",
		})
		if err := os.WriteFile(mockJSONPath, raw, 0o600); err != nil {
			t.Fatalf("write mock clip: %v", err)
		}
	}
	writeMockClip(base64.StdEncoding.EncodeToString(pngBytes), 1)
	t.Setenv("AGY_HUD_MOCK_CLIPBOARD", mockJSONPath)

	stClip := NewState(Options{SessionID: "sess-clip-reload", InitialTargetID: "clipboard", Protocol: "halfblock"})
	defer stClip.Close()
	tmp1 := stClip.clipTempPath
	if tmp1 == "" {
		t.Fatal("expected initial temp clipboard file")
	}
	if _, err := os.Stat(tmp1); err != nil {
		t.Fatalf("expected temp file %q to exist: %v", tmp1, err)
	}
	// Clear clipboard and Reload -> old temp file MUST be removed immediately!
	writeMockClip("", 2)
	stClip.Reload()
	if stClip.clipTempPath != "" {
		t.Fatalf("expected clipTempPath cleared on empty reload, got %q", stClip.clipTempPath)
	}
	if _, err := os.Stat(tmp1); !os.IsNotExist(err) {
		t.Fatalf("Reload leaked old temp clipboard file %q", tmp1)
	}
	// Re-populate clipboard, Reload, then delete via 'x' -> temp file removed immediately & QuitRequested!
	writeMockClip(base64.StdEncoding.EncodeToString(pngBytes), 3)
	stClip.Reload()
	tmp2 := stClip.clipTempPath
	if tmp2 == "" {
		t.Fatal("expected second temp clipboard file after reload")
	}
	stClip.Opts.ActionDeps = actions.ActionDeps{ClearClipboard: func() error { return nil }}
	stClip.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'x'}})
	if !stClip.QuitRequested {
		t.Fatal("deleting sole clipboard item must request quit")
	}
	if _, err := os.Stat(tmp2); !os.IsNotExist(err) {
		t.Fatalf("deleting clipboard item leaked temp file %q", tmp2)
	}

	// 6. Deleting the LAST staged image inside Run() in Kitty mode deletes from pendingSess,
	//    auto-exits Run(), and emits KittyDeleteAllSeq BEFORE SeqAltScreenLeave!
	t.Setenv("AGY_HUD_MOCK_CLIPBOARD", "")
	const lastSess = "pending-wrap-last-del"
	stageTestPNG(t, lastSess, "only_one.png", 200, 100,
		color.RGBA{R: 14, G: 165, B: 233, A: 255}, color.RGBA{R: 30, G: 41, B: 59, A: 255})
	_ = it1
	var runOut bytes.Buffer
	if err := Run(context.Background(), Options{
		SessionID: lastSess,
		Protocol:  "kitty",
		Width:     100,
		Height:    26,
		In:        bytes.NewReader([]byte("x")),
		Out:       &runOut,
	}); err != nil {
		t.Fatalf("Run delete-last failed: %v", err)
	}
	remDisk, err := media.ListStaged(lastSess)
	if err != nil || len(remDisk) != 0 {
		t.Fatalf("expected %s manifest empty after deleting last image, got %+v (err=%v)", lastSess, remDisk, err)
	}
	rawOut := runOut.String()
	lastDel := strings.LastIndex(rawOut, media.KittyDeleteAllSeq)
	leaveIdx := strings.Index(rawOut, term.SeqAltScreenLeave)
	if lastDel < 0 || leaveIdx < 0 || lastDel >= leaveIdx {
		t.Fatalf("delete-last exit must emit KittyDeleteAllSeq (%d) before SeqAltScreenLeave (%d)", lastDel, leaveIdx)
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (sb *syncBuffer) Write(p []byte) (int, error) {
	sb.mu.Lock()
	defer sb.mu.Unlock()
	return sb.buf.Write(p)
}

func (sb *syncBuffer) String() string {
	sb.mu.Lock()
	defer sb.mu.Unlock()
	return sb.buf.String()
}
