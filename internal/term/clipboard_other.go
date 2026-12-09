//go:build !windows

package term

import "errors"

var errNoNativeClipboard = errors.New("term: no native clipboard backend")

func copyClipboardNative(string) error { return errNoNativeClipboard }
