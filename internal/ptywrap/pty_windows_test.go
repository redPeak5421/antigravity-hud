//go:build windows

package ptywrap

import (
	"errors"
	"strings"
	"testing"
)

func TestWindowsConPTYHelpers(t *testing.T) {
	if got := packCoord(120, 40); got != uintptr(uint32(120)|uint32(40)<<16) {
		t.Fatalf("packCoord(120,40)=0x%x", got)
	}
	if clampCoord(0, 24) != 24 || clampCoord(40000, 24) != 32767 || clampCoord(80, 120) != 80 {
		t.Fatal("clampCoord unexpected")
	}
	cmd := buildWinCmdLine(`C:\Program Files\agy.exe`, []string{"--flag", "hello world"})
	if !strings.Contains(cmd, `"C:\Program Files\agy.exe"`) || !strings.Contains(cmd, `"hello world"`) {
		t.Fatalf("buildWinCmdLine=%q", cmd)
	}
	app, cmd2 := buildWinCommand(`C:\tools\agy.cmd`, []string{"--version"})
	if !strings.HasSuffix(strings.ToLower(app), "cmd.exe") || !strings.Contains(cmd2, "/s /c") {
		t.Fatalf("buildWinCommand(.cmd)=(%q, %q)", app, cmd2)
	}
	envB, err := createEnvBlockUTF16([]string{"A=1", "B=two"})
	if err != nil || len(envB) < 2 || envB[len(envB)-1] != 0 || envB[len(envB)-2] != 0 {
		t.Fatalf("createEnvBlockUTF16 err=%v len=%d", err, len(envB))
	}
	var ec exitCoder
	if err := error(&exitCodeError{code: 42}); !errors.As(err, &ec) || ec.ExitCode() != 42 {
		t.Fatalf("exitCodeError not recognized: %v", err)
	}
	if SeqEnableClickMouse != "\x1b[?1000h\x1b[?1002h\x1b[?1003h\x1b[?1006h" {
		t.Fatalf("SeqEnableClickMouse=%q", SeqEnableClickMouse)
	}
	tr := NewOutputTracker(24)
	if out := tr.Process([]byte("\x1b[?9001h")); string(out) != SeqDisableWin32Input+SeqEnableClickMouse {
		t.Fatalf("windows ?9001h reset out=%q", out)
	}
	if out := tr.Process([]byte("ok\x1b[8;37;187t!")); string(out) != "ok!" {
		t.Fatalf("windows ConPTY XTWINOPS strip out=%q", out)
	}
}
