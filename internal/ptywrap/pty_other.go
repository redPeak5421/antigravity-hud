//go:build !darwin && !linux

package ptywrap

import (
	"os"
	"syscall"
)

func openPTY(_, _, _, _ uint16) (*os.File, *os.File, error) {
	return nil, nil, ErrUnsupported
}

func setPTYSize(_ uintptr, _, _, _, _ uint16) error {
	return ErrUnsupported
}

func getTTYSize(_ uintptr) (rows, cols, xpixel, ypixel uint16, err error) {
	return 0, 0, 0, 0, ErrUnsupported
}

func childSysProcAttr() *syscall.SysProcAttr {
	return nil
}

var sigWINCH os.Signal

func signalChildWinch(_ int) {}
