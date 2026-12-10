//go:build !windows

package core

import "os/exec"

func ConfigureBackgroundCmd(*exec.Cmd) {}
