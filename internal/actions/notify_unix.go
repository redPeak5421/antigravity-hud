//go:build darwin || linux || freebsd || openbsd || netbsd

package actions
import ("errors"; "os"; "syscall")
var sendHostSIGWINCH = func(pid int) error { return syscall.Kill(pid, syscall.SIGWINCH) }
func NotifyRefresh(pid int) bool { return notifyRefreshErr(pid) == nil }; func notifyHostPID(pid int) { _ = NotifyRefresh(pid) }
func isDeadProcErr(err error) bool { return errors.Is(err, syscall.ESRCH) }
func notifyRefreshErr(pid int) error { if pid <= 1 || pid == os.Getpid() || os.Getenv("AGY_HUD_DISABLE_SIGWINCH") == "1" { return errNotifySkipped }; return sendHostSIGWINCH(pid) }
