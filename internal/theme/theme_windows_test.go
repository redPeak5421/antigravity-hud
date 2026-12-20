package theme

import (
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"testing"
)

func TestWindowsFileLinkDelimiters(t *testing.T) {
	t.Setenv("AGY_HUD_OSC8", "1")
	uri := EditorFileURI("file", "C:\\my; project\\demo.txt", 0)
	got := WrapOSC8("p", uri, "demo", core.Config{OSC8Links: true})
	if got != "\x1b]8;id=p;file:///C:/my%3B%20project/demo.txt\x07demo\x1b]8;;\x07" {
		t.Errorf("file link %q", got)
	}
}

func TestWindowsTerminalColorsAndEditorURIs(t *testing.T) {
	for _, key := range trueColorEnv {
		t.Setenv(key, "")
	}
	for _, key := range []string{"AGY_HUD_COLOR_TIER", "COLORTERM", "NO_COLOR", "TERM", "ConEmuANSI", "TERMINAL_EMULATOR", "TERMINAL_NAME", "LC_TERMINAL"} {
		t.Setenv(key, "")
	}
	for _, program := range []string{"WindowsTerminal", "Windows Terminal", "Windows_Terminal", "mintty", "Warp"} {
		t.Setenv("TERM_PROGRAM", program)
		if tier := DetectColorTier(); tier != TierTrueColor {
			t.Errorf("%s detected as %s", program, tier)
		}
	}
	t.Setenv("NO_COLOR", "1")
	if tier := DetectColorTier(); tier != TierNone {
		t.Errorf("NO_COLOR ignored, got %s", tier)
	}
	for _, tc := range []struct{ editor, path, want string }{
		{"vscode", "C:\\src\\my #file.go", "vscode://file/C:/src/my%20%23file.go:2"},
		{"file", "D:\\my repo\\a.go", "file:///D:/my%20repo/a.go"},
		{"file", "\\\\server\\share\\my repo", "file://server/share/my%20repo"},
	} {
		if got := EditorFileURI(tc.editor, tc.path, 2); got != tc.want {
			t.Errorf("%q got %q, want %q", tc.path, got, tc.want)
		}
	}
}
