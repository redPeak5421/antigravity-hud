//go:build !darwin && !linux

package updater
var sendSessionSIGWINCH = func(int) error { return nil }
func isProcessGone(error) bool { return false }
