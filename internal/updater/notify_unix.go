//go:build darwin || linux

package updater
import ("errors"; "syscall")
var sendSessionSIGWINCH = func(pid int) error { return syscall.Kill(pid, syscall.SIGWINCH) }
func isProcessGone(err error) bool { return errors.Is(err, syscall.ESRCH) }
