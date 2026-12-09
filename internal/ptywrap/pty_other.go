//go:build !darwin && !linux && !windows

package ptywrap

import "os"

var sigWINCH os.Signal

func openPTYSession(_, _, _, _ uint16) (ptySession, error)         { return nil, ErrUnsupported }
func getTTYSize(_ uintptr) (uint16, uint16, uint16, uint16, error) { return 0, 0, 0, 0, ErrUnsupported }
