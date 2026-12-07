//go:build linux

package ptywrap

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	ioctlTIOCSPTLCK = 0x40045431
	ioctlTIOCGPTN   = 0x80045430
)

func openPTY(rows, cols, xpixel, ypixel uint16) (master *os.File, slave *os.File, err error) {
	master, err = os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("ptywrap: open /dev/ptmx: %w", err)
	}
	cleanupMaster := true
	defer func() {
		if cleanupMaster && master != nil {
			_ = master.Close()
		}
	}()

	var unlock int32
	if err := ioctlPtr(master.Fd(), ioctlTIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); err != nil {
		return nil, nil, fmt.Errorf("ptywrap: TIOCSPTLCK: %w", err)
	}

	var ptn uint32
	if err := ioctlPtr(master.Fd(), ioctlTIOCGPTN, uintptr(unsafe.Pointer(&ptn))); err != nil {
		return nil, nil, fmt.Errorf("ptywrap: TIOCGPTN: %w", err)
	}
	slaveName := fmt.Sprintf("/dev/pts/%d", ptn)

	slave, err = os.OpenFile(slaveName, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("ptywrap: open slave %s: %w", slaveName, err)
	}

	if rows > 0 && cols > 0 {
		if err := setPTYSize(slave.Fd(), rows, cols, xpixel, ypixel); err != nil {
			_ = slave.Close()
			return nil, nil, fmt.Errorf("ptywrap: set initial winsize: %w", err)
		}
	}

	cleanupMaster = false
	return master, slave, nil
}

func setPTYSize(fd uintptr, rows, cols, xpixel, ypixel uint16) error {
	ws := winSize{
		Row:    rows,
		Col:    cols,
		Xpixel: xpixel,
		Ypixel: ypixel,
	}
	return ioctlPtr(fd, uintptr(syscall.TIOCSWINSZ), uintptr(unsafe.Pointer(&ws)))
}

func getTTYSize(fd uintptr) (rows, cols, xpixel, ypixel uint16, err error) {
	var ws winSize
	if err := ioctlPtr(fd, uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws))); err != nil {
		return 0, 0, 0, 0, err
	}
	return ws.Row, ws.Col, ws.Xpixel, ws.Ypixel, nil
}

func childSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
		Ctty:    0,
	}
}

var sigWINCH os.Signal = syscall.SIGWINCH

func signalChildWinch(pid int) {
	if pid > 1 {
		_ = syscall.Kill(-pid, syscall.SIGWINCH)
		_ = syscall.Kill(pid, syscall.SIGWINCH)
	}
}

func ioctlPtr(fd, req, arg uintptr) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, arg)
	if errno != 0 {
		return errno
	}
	return nil
}
