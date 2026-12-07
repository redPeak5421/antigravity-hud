//go:build darwin || linux

package actions

import (
	"os"
	"syscall"
)

// sendHostSIGWINCH is overridden only in unit tests to verify SIGWINCH safety guards.
var sendHostSIGWINCH = func(pid int) error {
	return syscall.Kill(pid, syscall.SIGWINCH)
}

// notifyHostPID sends SIGWINCH to the hosting `agy` process so idle statusLine
// terminals immediately redraw after an out-of-band OSC 8 `agy-hud://` click action.
func notifyHostPID(pid int) {
	if pid <= 1 || pid == os.Getpid() {
		return
	}
	if os.Getenv("AGY_HUD_DISABLE_SIGWINCH") == "1" {
		return
	}
	_ = sendHostSIGWINCH(pid)
}
