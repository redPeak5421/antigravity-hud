package term

import (
	"os"
	"syscall"
	"testing"
)

func TestMSYSPipeIdentification(t *testing.T) {
	for _, name := range []string{"\\msys-1234-pty0-from-master", "\\cygwin-1234-pty12-to-master-nat"} {
		if !isMSYSPipeName(name) {
			t.Errorf("missed %q", name)
		}
	}
	for _, name := range []string{"", "\\msys-1234-pty-to-master", "\\other-1234-pty1-to-master", "\\msys-1234-pty0-to-child"} {
		if isMSYSPipeName(name) {
			t.Errorf("unexpected PTY %q", name)
		}
	}
	t.Setenv("TERM_PROGRAM", "mintty")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if IsTerminal(int(r.Fd())) || IsTerminal(int(w.Fd())) {
		t.Fatal("redirected pipe reported as a terminal")
	}
}

func TestMSYSSize(t *testing.T) {
	if ws, err := parseMSYSSize("32  124\r\n"); err != nil || ws.Rows != 32 || ws.Cols != 124 {
		t.Fatalf("size %v, %v", ws, err)
	}
	for _, value := range []string{"", "0 90", "24 -1", "25 65536", "not a tty"} {
		if _, err := parseMSYSSize(value); err == nil {
			t.Errorf("invalid size %q", value)
		}
	}
}

func TestConsoleRawRoundTrip(t *testing.T) {
	input, output := syscall.Handle(os.Stdin.Fd()), syscall.Handle(os.Stdout.Fd())
	in, err := getConsoleMode(input)
	if err != nil {
		t.Skip("requires an interactive Windows console")
	}
	out, err := getConsoleMode(output)
	if err != nil {
		t.Skip("requires a Windows console output handle")
	}
	raw, err := EnableRawMode(int(input))
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Restore()
	if mode, err := getConsoleMode(input); err != nil || mode&enableVirtualTerminalInput == 0 || mode&(enableLineInput|enableEchoInput|enableQuickEditMode) != 0 {
		t.Errorf("raw input %#x, %v", mode, err)
	}
	if mode, err := getConsoleMode(output); err != nil || mode&enableVirtualTerminalProcessing == 0 {
		t.Errorf("raw output %#x, %v", mode, err)
	}
	if err := raw.Restore(); err != nil {
		t.Fatal(err)
	}
	if mode, err := getConsoleMode(input); err != nil || mode != in {
		t.Errorf("input %#x, expected %#x, %v", mode, in, err)
	}
	if mode, err := getConsoleMode(output); err != nil || mode != out {
		t.Errorf("output %#x, expected %#x, %v", mode, out, err)
	}
}
