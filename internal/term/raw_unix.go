//go:build darwin || linux || freebsd || openbsd || netbsd

package term

import ("syscall"; "unsafe")

type platformTermios = syscall.Termios

func ioctl(fd int, req uintptr, ptr unsafe.Pointer) error { if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(ptr)); e != 0 { return e }; return nil }
func getTermios(fd int) (*platformTermios, error)         { var t syscall.Termios; return &t, ioctl(fd, ioctlGetTermios, unsafe.Pointer(&t)) }
func setTermios(fd int, t *platformTermios) error         { if t == nil { return nil }; return ioctl(fd, ioctlSetTermios, unsafe.Pointer(t)) }
func makeRawTermios(orig *platformTermios) platformTermios { r := *orig; r.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON; r.Oflag &^= syscall.OPOST; r.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN; r.Cflag = (r.Cflag &^ (syscall.CSIZE | syscall.PARENB)) | syscall.CS8; r.Cc[syscall.VMIN], r.Cc[syscall.VTIME] = 1, 0; return r }
func ioctlGetWinSize(fd int) (WinSize, error)             { var ws [4]uint16; err := ioctl(fd, syscall.TIOCGWINSZ, unsafe.Pointer(&ws[0])); return WinSize{Rows: int(ws[0]), Cols: int(ws[1]), XPixel: int(ws[2]), YPixel: int(ws[3])}, err }
