//go:build !darwin && !linux && !freebsd && !openbsd && !netbsd

package actions
func NotifyRefresh(_ int) bool { return false }; func notifyHostPID(_ int) {}
func isDeadProcErr(_ error) bool { return false }; func notifyRefreshErr(_ int) error { return errNotifySkipped }
