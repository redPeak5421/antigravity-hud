//go:build !darwin && !linux && !freebsd && !netbsd && !openbsd

package width

func probeTTYColumns() int {
	return 0
}
