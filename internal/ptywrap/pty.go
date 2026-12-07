package ptywrap

import "errors"

// ErrUnsupported indicates that the pure-Go PTY supervisor is not available on this OS.
var ErrUnsupported = errors.New("ptywrap: PTY supervisor is not supported on this platform")

// OpenError wraps errors occurring before spawning the child process (such as PTY
// allocation failure or ErrUnsupported) so callers can seamlessly fall back to direct exec.
type OpenError struct {
	Err error
}

func (e *OpenError) Error() string {
	if e == nil || e.Err == nil {
		return "ptywrap: open error"
	}
	return e.Err.Error()
}

func (e *OpenError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

type winSize struct {
	Row    uint16
	Col    uint16
	Xpixel uint16
	Ypixel uint16
}
