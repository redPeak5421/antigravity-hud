//go:build darwin || linux

package actions
import ("os"; "syscall")
var sendHostSIGWINCH = func(pid int) error { return syscall.Kill(pid, syscall.SIGWINCH) }
func notifyHostPID(pid int) { if pid > 1 && pid != os.Getpid() && os.Getenv("AGY_HUD_DISABLE_SIGWINCH") != "1" { _ = sendHostSIGWINCH(pid) } }
