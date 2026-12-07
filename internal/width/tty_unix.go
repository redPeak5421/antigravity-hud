//go:build darwin || linux || freebsd || netbsd || openbsd

package width

import (
	"os"
	"syscall"
	"unsafe"
)

type winsize struct {
	Row    uint16
	Col    uint16
	Xpixel uint16
	Ypixel uint16
}

func probeTTYColumns() int {
	// First try /dev/tty directly so piped stdin/stdout inside statusLine subprocesses
	// still detect the controlling terminal's real column count in microseconds.
	if f, err := os.OpenFile("/dev/tty", os.O_RDONLY|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0); err == nil {
		cols := ioctlWinsizeCols(f.Fd())
		_ = f.Close()
		if cols > 0 {
			return cols
		}
	}
	// Fallback to stderr fd in case /dev/tty is unavailable in a container/sandbox.
	if cols := ioctlWinsizeCols(os.Stderr.Fd()); cols > 0 {
		return cols
	}
	return 0
}

func ioctlWinsizeCols(fd uintptr) int {
	var ws winsize
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		fd,
		uintptr(syscall.TIOCGWINSZ),
		uintptr(unsafe.Pointer(&ws)),
	)
	if errno != 0 || ws.Col == 0 {
		return 0
	}
	return int(ws.Col)
}
