//go:build windows

package term

import ("syscall"; "testing"; "unsafe")

func TestWindowsConsoleABIAndRawMode(t *testing.T) {
	if got := unsafe.Sizeof(winConsoleScreenBufferInfo{}); got != 22 { t.Fatalf("CONSOLE_SCREEN_BUFFER_INFO size=%d want 22", got) }
	orig := &platformTermios{inMode: enableProcessedInput | enableLineInput | enableEchoInput, outFD: syscall.Handle(7), outMode: enableProcessedOutput, hasOut: true}
	raw := makeRawTermios(orig)
	if !raw.isRaw || raw.inMode&(enableProcessedInput|enableLineInput|enableEchoInput) != 0 || raw.inMode&enableVirtualTerminalInput == 0 { t.Fatalf("bad raw inMode=%#x", raw.inMode) }
	if !raw.hasOut || raw.outMode&(enableProcessedOutput|enableVirtualTerminalProcessing|disableNewlineAutoReturn) != enableProcessedOutput|enableVirtualTerminalProcessing|disableNewlineAutoReturn { t.Fatalf("bad raw outMode=%#x", raw.outMode) }
	if orig.isRaw || orig.inMode&enableLineInput == 0 || orig.outMode&enableVirtualTerminalProcessing != 0 { t.Fatalf("orig mutated: %+v", orig) }
	if IsTerminal(-1) { t.Fatal("invalid fd reported as terminal") }
}
