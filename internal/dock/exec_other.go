//go:build !darwin && !linux && !freebsd && !openbsd && !netbsd

package dock
import "errors"
func execSelf(string, []string, []string) error { return errors.New("dock: re-exec unsupported") }
