//go:build !darwin && !linux && !freebsd && !openbsd && !netbsd

package updater

import "errors"

var sendSessionSIGWINCH = func(int) error { return errors.ErrUnsupported }
func isProcessGone(error) bool            { return false }
