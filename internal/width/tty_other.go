//go:build !darwin && !linux && !freebsd && !netbsd && !openbsd && !windows
package width
func probeTTYColumns() int { return 0 }
