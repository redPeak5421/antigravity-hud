//go:build darwin || linux

package ptywrap

import ("fmt"; "os"; "syscall"; "unsafe")

var sigWINCH os.Signal = syscall.SIGWINCH

func openPTY(rows, cols, xp, yp uint16) (master, slave *os.File, err error) {
	if master, err = os.OpenFile("/dev/ptmx", os.O_RDWR, 0); err != nil { return nil, nil, fmt.Errorf("ptywrap: open /dev/ptmx: %w", err) }
	name, err := ptySlaveName(master.Fd()); if err != nil { _ = master.Close(); return nil, nil, err }
	if slave, err = os.OpenFile(name, os.O_RDWR|syscall.O_NOCTTY, 0); err != nil { _ = master.Close(); return nil, nil, fmt.Errorf("ptywrap: open slave %s: %w", name, err) }
	if rows > 0 && cols > 0 { if err = setPTYSize(slave.Fd(), rows, cols, xp, yp); err != nil { _ = slave.Close(); _ = master.Close(); return nil, nil, fmt.Errorf("ptywrap: set winsize: %w", err) } }
	return master, slave, nil
}
func setPTYSize(fd uintptr, rows, cols, xp, yp uint16) error { ws := [4]uint16{rows, cols, xp, yp}; return ioctlPtr(fd, uintptr(syscall.TIOCSWINSZ), uintptr(unsafe.Pointer(&ws[0]))) }
func getTTYSize(fd uintptr) (uint16, uint16, uint16, uint16, error) { var ws [4]uint16; if err := ioctlPtr(fd, uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws[0]))); err != nil { return 0, 0, 0, 0, err }; return ws[0], ws[1], ws[2], ws[3], nil }
func childSysProcAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0} }
func signalChildWinch(pid int) { if pid > 1 { _ = syscall.Kill(-pid, syscall.SIGWINCH); _ = syscall.Kill(pid, syscall.SIGWINCH) } }
func ioctlPtr(fd, req, arg uintptr) error { if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, arg); e != 0 { return e }; return nil }
