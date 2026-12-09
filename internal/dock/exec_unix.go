//go:build darwin || linux || freebsd || openbsd || netbsd

package dock
import "syscall"
func execSelf(bin string, argv, envv []string) error { return syscall.Exec(bin, argv, envv) }
