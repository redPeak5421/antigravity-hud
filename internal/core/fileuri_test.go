package core

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFileURIRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "截图 #1+50%.png")
	uri := FileURI(p)
	if !strings.HasPrefix(uri, "file:///") || !strings.HasSuffix(uri, "/%E6%88%AA%E5%9B%BE%20%231+50%25.png") {
		t.Fatalf("unexpected file URL %q", uri)
	}
	for _, ref := range []string{p, uri, strings.Replace(uri, "file:///", "file://localhost/", 1)} {
		if got := LocalPathFromURI(ref); got != p {
			t.Errorf("%q decoded to %q, want %q", ref, got, p)
		}
	}
	for _, remote := range []string{"file://example.org/a.png", "https://example.org/a.png", "media://abc"} {
		if got := LocalPathFromURI(remote); got != "" {
			t.Errorf("remote reference resolved to %q", got)
		}
	}
	if runtime.GOOS == "windows" {
		if got := LocalPathFromURI("file://" + p); got != p {
			t.Errorf("legacy path decoded to %q, want %q", got, p)
		}
		if got := FileURI(`\\server\share\a b.png`); got != "file://server/share/a%20b.png" {
			t.Errorf("UNC URL %q", got)
		}
		if got := FileURI(`\\?\C:\dir\photo.png`); got != "file:///C:/dir/photo.png" {
			t.Errorf("extended-length URL %q", got)
		}
	}
}
