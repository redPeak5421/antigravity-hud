//go:build linux

package ptywrap

import ("fmt"; "unsafe")

func ptySlaveName(fd uintptr) (string, error) {
	var unlock int32; if err := ioctlPtr(fd, 0x40045431, uintptr(unsafe.Pointer(&unlock))); err != nil { return "", fmt.Errorf("ptywrap: TIOCSPTLCK: %w", err) }
	var ptn uint32; if err := ioctlPtr(fd, 0x80045430, uintptr(unsafe.Pointer(&ptn))); err != nil { return "", fmt.Errorf("ptywrap: TIOCGPTN: %w", err) }
	return fmt.Sprintf("/dev/pts/%d", ptn), nil
}
