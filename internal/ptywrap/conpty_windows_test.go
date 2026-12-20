package ptywrap

import (
	"context"
	"errors"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/term"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise a real console at both ends. The outer ConPTY acts as the terminal,
// the inner one hosts a deterministic stand-in for the interactive CLI.
func TestWindowsNestedConPTYClick(t *testing.T) {
	const id = "nested"
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"-test.run=^TestWindowsNestedConPTYClick$"}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	switch os.Getenv("HUD_TEST_CONSOLE") {
	case "app":
		raw, err := term.EnableRawMode(int(os.Stdin.Fd()))
		if err != nil {
			t.Fatal(err)
		}
		defer raw.Restore()
		hm := core.PtyHitmap{LineCount: 1, PlainLines: []string{"PreviewImage"}, Rects: []core.Rect{{W: 12, H: 1, ID: "image", ActionURI: "agy-hud://media/viewer/photo?s=test"}}}
		if err := core.WriteJSONAtomic(core.PtyHitmapPath(id), hm); err != nil {
			t.Fatal(err)
		}
		io.WriteString(os.Stdout, "\x1b[?1049h\x1b[5;1HPreviewImage")
		var b [128]byte
		for {
			n, e := os.Stdin.Read(b[:])
			if e != nil || strings.Contains(string(b[:n]), "q") {
				return
			}
		}
	case "wrapper":
		t.Setenv("HUD_TEST_CONSOLE", "app")
		code, err := Run(ctx, Options{AgyBin: exe, Args: args, WrapID: id, SkipDSR: true, RunMediaViewerModal: func(_ context.Context, sid, tid string, in io.Reader, out io.Writer) error {
			_, err := io.WriteString(out, "\x1b[10;1HOpened-"+tid)
			var b [64]byte
			for err == nil {
				var n int
				n, err = in.Read(b[:])
				if strings.Contains(string(b[:n]), "x") {
					return nil
				}
			}
			return err
		}})
		if err != nil || code != 0 {
			t.Fatalf("wrapper: %d %v", code, err)
		}
		return
	}
	t.Setenv("AGY_HUD_DATA_DIR", t.TempDir())
	t.Setenv("HUD_TEST_CONSOLE", "wrapper")
	p, err := openPTYSession(24, 80, 0, 0)
	if errors.Is(err, ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Start(ctx, exe, args, os.Environ()); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- p.Wait() }()
	chunks := make(chan string, 128)
	go func() {
		defer close(chunks)
		var buf [4096]byte
		for {
			n, e := p.Read(buf[:])
			if n > 0 {
				select {
				case chunks <- string(buf[:n]):
				case <-ctx.Done():
					return
				}
			}
			if e != nil {
				return
			}
		}
	}()
	var output strings.Builder

	const click = "\x1b[<35;4;5M\x1b[<0;4;5M\x1b[<0;4;5m"
	steps := []struct{ wait, input string }{
		{"PreviewImage", click}, {"Opened-photo", "x"},
		{"PreviewImage", click}, {"Opened-photo", "x"},
		{"PreviewImage", "q"},
	}
	for chunk := range chunks {
		output.WriteString(chunk)
		if len(steps) > 0 && strings.Contains(output.String(), steps[0].wait) {
			if _, err := p.Write([]byte(steps[0].input)); err != nil {
				t.Fatal(err)
			}
			steps = steps[1:]
			output.Reset()
		}
	}
	if err := <-done; err != nil || len(steps) != 0 {
		t.Fatalf("remaining steps %d: %v, output=%.500q", len(steps), err, output.String())
	}
}

func TestWindowsImagePaste(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png")
	c := filepath.Join(dir, "预览 #1.png")
	for _, path := range []string{a, b, c} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for input, want := range map[string][]string{
		a + " " + b:        {a, b},
		core.FileURI(c):    {c},
		`"` + c + `"`:      {c},
		a + ` "` + c + `"`: {a, c},
		`"` + c + `" ` + b: {c, b},
	} {
		got := parsePastedImagePaths([]byte(input))
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("%q: got %q, want %q", input, got, want)
		}
	}
}
