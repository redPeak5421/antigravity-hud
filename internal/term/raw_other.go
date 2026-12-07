//go:build !darwin && !linux

package term

import "errors"

type platformTermios struct{}

var errUnsupportedRawTTY = errors.New("term: raw termios unsupported on this platform")

func getTermios(_ int) (*platformTermios, error) {
	return nil, errUnsupportedRawTTY
}

func setTermios(_ int, _ *platformTermios) error {
	return errUnsupportedRawTTY
}

func makeRawTermios(orig *platformTermios) platformTermios {
	if orig == nil {
		return platformTermios{}
	}
	return *orig
}

func ioctlGetWinSize(_ int) (WinSize, error) {
	return WinSize{}, errUnsupportedRawTTY
}
