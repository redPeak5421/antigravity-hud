//go:build darwin

package ptywrap

import ("bytes"; "fmt"; "unsafe")

func ptySlaveName(fd uintptr) (string, error) {
	if err := ioctlPtr(fd, 0x20007454, 0); err != nil { return "", fmt.Errorf("ptywrap: TIOCPTYGRANT: %w", err) }
	if err := ioctlPtr(fd, 0x20007452, 0); err != nil { return "", fmt.Errorf("ptywrap: TIOCPTYUNLK: %w", err) }
	var buf [128]byte; if err := ioctlPtr(fd, 0x40807453, uintptr(unsafe.Pointer(&buf[0]))); err != nil { return "", fmt.Errorf("ptywrap: TIOCPTYGNAME: %w", err) }
	if n := bytes.IndexByte(buf[:], 0); n > 0 { return string(buf[:n]), nil }; return "", fmt.Errorf("ptywrap: empty slave pty name")
}
