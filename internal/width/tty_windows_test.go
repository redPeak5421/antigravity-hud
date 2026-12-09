//go:build windows

package width

import ("testing"; "unsafe")

func TestWindowsConsoleInfoABI(t *testing.T) {
	if got := unsafe.Sizeof(consoleScreenBufferInfo{}); got != 22 { t.Fatalf("CONSOLE_SCREEN_BUFFER_INFO size=%d want 22", got) }
	if consoleCols(0) != 0 { t.Fatal("zero handle must yield 0 cols") }
}
