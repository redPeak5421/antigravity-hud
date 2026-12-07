package stash

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/media"
)

func setupHermeticStashEnv(t *testing.T) string {
	t.Helper()
	pluginData := t.TempDir()
	appData := t.TempDir()
	mockClip := filepath.Join(t.TempDir(), "mock-clip.json")
	t.Setenv("AGY_HUD_DATA_DIR", "")
	t.Setenv("PLUGIN_DATA", pluginData)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", appData)
	t.Setenv("AGY_HUD_MOCK_CLIPBOARD", mockClip)
	t.Setenv("TMUX", "")
	return mockClip
}

func makeMiniPNG(t *testing.T, rCol uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 24, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 24; x++ {
			img.SetRGBA(x, y, color.RGBA{R: rCol, G: 120, B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func TestStashPushListPopOSC52AndRemoveRoundtrip(t *testing.T) {
	setupHermeticStashEnv(t)

	origConv := "conv-origin"
	destConv := "conv-restored"

	// Stage 2 attachments in origConv (1 pinned, 1 unpinned).
	s1, err := media.StageBytes(origConv, "mockup-v1.png", "image/png", makeMiniPNG(t, 50), "file")
	if err != nil {
		t.Fatalf("StageBytes s1: %v", err)
	}
	if _, err := media.TogglePin(origConv, s1.ID); err != nil {
		t.Fatalf("TogglePin s1: %v", err)
	}
	_, err = media.StageBytes(origConv, "trace.png", "image/png", makeMiniPNG(t, 180), "screenshot")
	if err != nil {
		t.Fatalf("StageBytes s2: %v", err)
	}
	stagedList, err := media.ListStaged(origConv)
	if err != nil || len(stagedList) != 2 {
		t.Fatalf("expected 2 staged items, got %d", len(stagedList))
	}

	draftText := "Fix responsive layout fold on narrow 68-col pane\nInclude screenshot comparison"
	st1, err := Push(origConv, "/workspace/hud", draftText, stagedList)
	if err != nil {
		t.Fatalf("Push #1 failed: %v", err)
	}
	if st1.Title != "Fix responsive layout fold on narrow 68-col pane" || len(st1.MediaItems) != 2 {
		t.Fatalf("unexpected st1: %+v", st1)
	}

	// Push a second text-only stash so we also verify newest-first ordering and Remove("#1").
	st2, err := Push(origConv, "/workspace/hud", "Temporary urgent hotfix note", nil)
	if err != nil {
		t.Fatalf("Push #2 failed: %v", err)
	}

	entries, err := List()
	if err != nil || len(entries) != 2 || entries[0].ID != st2.ID || entries[1].ID != st1.ID {
		t.Fatalf("unexpected List ordering: %+v (err=%v)", entries, err)
	}

	// Remove newest stash (#1 == st2).
	if err := Remove("#1"); err != nil {
		t.Fatalf("Remove(#1) failed: %v", err)
	}
	entries, _ = List()
	if len(entries) != 1 || entries[0].ID != st1.ID {
		t.Fatalf("expected only st1 remaining after Remove(#1), got %+v", entries)
	}

	// Wipe origConv staged items completely to prove st1 holds durable copies in the vault!
	_, _ = media.TogglePin(origConv, s1.ID)
	_ = media.ClearStaged(origConv)

	// Pop st1 into destConv while capturing OSC 52 output!
	var oscBuf bytes.Buffer
	popped, err := PopWithOSC52(st1.ID, destConv, &oscBuf)
	if err != nil {
		t.Fatalf("PopWithOSC52 failed: %v", err)
	}
	if popped.Text != draftText || len(popped.MediaItems) != 2 {
		t.Fatalf("unexpected popped entry: %+v", popped)
	}

	// Verify OSC 52 sequence and OS/mock clipboard restoration.
	wantB64 := base64.StdEncoding.EncodeToString([]byte(draftText))
	wantOSC := "\x1b]52;c;" + wantB64 + "\x07"
	if oscBuf.String() != wantOSC {
		t.Fatalf("OSC 52 = %q, want %q", oscBuf.String(), wantOSC)
	}
	clipText, err := media.ReadClipboardText()
	if err != nil || clipText != draftText {
		t.Fatalf("clipboard text = %q, want %q (err=%v)", clipText, draftText, err)
	}

	// Verify tmux DCS passthrough formatting on FormatOSC52 when $TMUX is set.
	t.Setenv("TMUX", "/tmp/tmux-1000/default,1,0")
	tmuxOSC := FormatOSC52("hello")
	if !strings.HasPrefix(tmuxOSC, "\x1bPtmux;\x1b\x1b]52;c;") || !strings.HasSuffix(tmuxOSC, "\x1b\\") {
		t.Fatalf("unexpected tmux OSC 52 wrapper: %q", tmuxOSC)
	}

	// Verify both media items (and s1's Pinned flag) were restored into destConv's staging tray!
	restoredStaged, err := media.ListStaged(destConv)
	if err != nil || len(restoredStaged) != 2 {
		t.Fatalf("expected 2 restored staged items in destConv, got %d (err=%v)", len(restoredStaged), err)
	}
	if !restoredStaged[0].Pinned || restoredStaged[1].Pinned {
		t.Fatalf("expected Pinned state preserved on restored items: %+v", restoredStaged)
	}

	// Vault should now be empty and vault directory removed.
	afterPop, _ := List()
	if len(afterPop) != 0 {
		t.Fatalf("expected empty stash list after Pop, got %+v", afterPop)
	}
	if _, err := Push(origConv, "/workspace/hud", "   ", nil); err == nil {
		t.Fatalf("expected error pushing empty text with 0 media items")
	}
	// Verify core.ReadJSONOptional[[]core.StashEntry] compatibility directly on StashesIndexPath!
	jsonCheck, ok := core.ReadJSONOptional[[]core.StashEntry](core.StashesIndexPath(), nil)
	if !ok || len(jsonCheck) != 0 {
		t.Fatalf("expected StashesIndexPath to serialize as clean []core.StashEntry JSON array")
	}
}
