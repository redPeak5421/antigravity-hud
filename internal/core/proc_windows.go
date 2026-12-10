//go:build windows

package core

import (
	"os/exec"
	"syscall"
)

const winCreateNoWindow = 0x08000000

// ConfigureBackgroundCmd detaches short-lived helper subprocesses from the active
// console/ConPTY on Windows so child tools (e.g. powershell.exe, clip.exe) cannot
// mutate or reset the host console's input mode.
func ConfigureBackgroundCmd(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: winCreateNoWindow}
		return
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= winCreateNoWindow
}
