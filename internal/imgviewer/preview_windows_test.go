package imgviewer

import (
	"context"
	"encoding/base64"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/media"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

func TestWindowsTerminalSplitProbe(t *testing.T) {
	env := map[string]string{"TERM_PROGRAM": "WindowsTerminal"}
	query := capProbeQueryForOS("windows", func(k string) string { return env[k] })
	if query != winSixelProbeQuery {
		t.Fatalf("unexpected query %q", query)
	}
	const release = "\x1b[<0;12;8m"
	input := "a\x1b[6;20;10t" + release + "\x1b[?65;4;22cq"
	pr := startCapProbe(context.Background(), iotest.OneByteReader(strings.NewReader(input)), io.Discard, query)
	user, err := io.ReadAll(pr)
	res := <-pr.res
	if err != nil || string(user) != "a"+release+"q" || !res.Sixel || res.CellW != 10 || res.CellH != 20 {
		t.Fatalf("input %q, probe %+v, error %v", user, res, err)
	}
}

func TestNativePreviewModalInput(t *testing.T) {
	for _, tc := range []struct {
		input string
		close bool
	}{
		{"\x1b[<0;12;8m\x1b[<35;12;9M\x1b[I", false},
		{"\x1bq", false},
		{"\x1b", true},
		{"q", true},
		{"Q", true},
		{"\x03", true},
	} {
		reader := iotest.OneByteReader(strings.NewReader(tc.input))
		closed := false
		for event := range term.StartInputReader(context.Background(), reader) {
			closed = closed || closesHDViewer(event)
		}
		if closed != tc.close {
			t.Errorf("input %q, close = %v, want %v", tc.input, closed, tc.close)
		}
	}
}

func TestWindowsBitmapPreviewWithoutTarget(t *testing.T) {
	clip := filepath.Join(setupViewerEnv(t), "clip.json")
	t.Setenv("AGY_HUD_MOCK_CLIPBOARD", clip)
	cacheBitmap := func(n int) {
		t.Helper()
		raw := mkPNG(64+n, 64, color.RGBA{R: 1, A: 255})
		mock := media.MockClipboardState{ImageBase64: base64.StdEncoding.EncodeToString(raw), Mime: "image/png"}
		if err := core.WriteJSONAtomic(clip, &mock); err != nil {
			t.Fatal(err)
		}
		if _, err := media.ProbeClipboard(true); err != nil {
			t.Fatal(err)
		}
	}
	cacheBitmap(0)
	st := NewState(Options{SessionID: "empty"})
	defer st.Close()
	path := st.clipTempPath
	if len(st.Items) != 1 || path == "" || st.Items[0].Path != path {
		t.Fatalf("missing clipboard bitmap: %+v", st.Items)
	}
	st.Reload()
	if st.clipTempPath != path {
		t.Fatal("unrelated reload replaced bitmap and reset zoom")
	}
	cacheBitmap(1)
	st.Reload()
	if len(st.Items) != 1 || st.Items[0].Width != 65 || st.clipTempPath == path {
		t.Fatal("updated bitmap not loaded")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("previous bitmap not removed")
	}
}
