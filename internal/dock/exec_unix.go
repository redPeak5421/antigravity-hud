//go:build darwin || linux

package dock
import "syscall"
func execSelf(bin string, argv, envv []string) error { return syscall.Exec(bin, argv, envv) }
