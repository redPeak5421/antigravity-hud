//go:build !darwin && !linux && !freebsd && !openbsd && !netbsd && !windows

package term

import ("context"; "errors"; "time")

type platformTermios struct{}

var errUnsupportedRawTTY = errors.New("term: raw termios unsupported on this platform")

func getTermios(int) (*platformTermios, error)        { return nil, errUnsupportedRawTTY }
func setTermios(int, *platformTermios) error          { return errUnsupportedRawTTY }
func ioctlGetWinSize(int) (WinSize, error)            { return WinSize{}, errUnsupportedRawTTY }
func makeRawTermios(*platformTermios) platformTermios { return platformTermios{} }
func WatchPaths(ctx context.Context, paths ...string) (<-chan struct{}, error) {
	return watchPathsPoll(ctx, paths, 500*time.Millisecond)
}
