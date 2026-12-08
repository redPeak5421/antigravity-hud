//go:build darwin || linux || freebsd || netbsd || openbsd
package width
import ("os"; "syscall"; "unsafe")
func probeTTYColumns() int {
	ioctl := func(fd uintptr) int { var ws [4]uint16; if _, _, err := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws))); err == 0 { return int(ws[1]) }; return 0 }
	if f, err := os.OpenFile("/dev/tty", os.O_RDONLY|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0); err == nil { cols := ioctl(f.Fd()); _ = f.Close(); if cols > 0 { return cols } }
	return ioctl(os.Stderr.Fd())
}
