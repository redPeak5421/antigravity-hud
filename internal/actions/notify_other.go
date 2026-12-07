//go:build !darwin && !linux

package actions

func notifyHostPID(_ int) {}
