//go:build windows

package width

import ("os"; "syscall"; "unsafe")

var procGetConsoleScreenBufferInfo = syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleScreenBufferInfo")

type consoleScreenBufferInfo struct {
	size, cursorPosition     [2]int16
	attributes               uint16
	left, top, right, bottom int16
	maxWindowSize            [2]int16
}

func consoleCols(h syscall.Handle) int {
	if h == 0 || h == syscall.InvalidHandle { return 0 }
	var info consoleScreenBufferInfo
	if r1, _, _ := procGetConsoleScreenBufferInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&info))); r1 == 0 { return 0 }
	if cols := int(info.right - info.left + 1); cols > 0 { return cols }
	return 0
}

func probeTTYColumns() int {
	for _, id := range [...]int{syscall.STD_OUTPUT_HANDLE, syscall.STD_ERROR_HANDLE} {
		if h, err := syscall.GetStdHandle(id); err == nil { if cols := consoleCols(h); cols > 0 { return cols } }
	}
	if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil { cols := consoleCols(syscall.Handle(f.Fd())); _ = f.Close(); if cols > 0 { return cols } }
	return 0
}
