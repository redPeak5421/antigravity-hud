//go:build darwin || linux || freebsd || openbsd || netbsd

package updater
import ("errors"; "syscall")
var sendSessionSIGWINCH = func(pid int) error { return syscall.Kill(pid, syscall.SIGWINCH) }
func isProcessGone(err error) bool { return errors.Is(err, syscall.ESRCH) }
