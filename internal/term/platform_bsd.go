//go:build freebsd || openbsd || netbsd

package term

import ("context"; "syscall"; "time")

const ioctlGetTermios, ioctlSetTermios = syscall.TIOCGETA, syscall.TIOCSETA

func WatchPaths(ctx context.Context, paths ...string) (<-chan struct{}, error) {
	return watchPathsPoll(ctx, paths, 250*time.Millisecond)
}
