package term

import (
	"os"
	"strconv"
	"strings"
	"sync"
)

// WinSize holds terminal character cell and pixel dimensions.
type WinSize struct {
	Cols   int
	Rows   int
	XPixel int
	YPixel int
}

// RawState captures original terminal attributes so raw mode can be restored idempotently.
type RawState struct {
	fd       int
	orig     platformTermios
	mu       sync.Mutex
	restored bool
}

// EnableRawMode puts terminal file descriptor fd into raw mode and returns the saved RawState.
func EnableRawMode(fd int) (*RawState, error) {
	orig, err := getTermios(fd)
	if err != nil {
		return nil, err
	}
	raw := makeRawTermios(orig)
	if err := setTermios(fd, &raw); err != nil {
		return nil, err
	}
	return &RawState{
		fd:   fd,
		orig: *orig,
	}, nil
}

// Restore restores the terminal attributes captured by EnableRawMode. Safe to call multiple times.
func (s *RawState) Restore() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.restored {
		return nil
	}
	s.restored = true
	return setTermios(s.fd, &s.orig)
}

// Restore restores terminal attributes for fd using state.
func Restore(fd int, state *RawState) error {
	if state == nil {
		return nil
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.restored {
		return nil
	}
	state.restored = true
	return setTermios(fd, &state.orig)
}

// IsTerminal reports whether fd refers to an interactive terminal device.
func IsTerminal(fd int) bool {
	_, err := getTermios(fd)
	return err == nil
}

// GetWinSize queries TIOCGWINSZ on fd and falls back to environment variables
// ($AGY_HUD_WIDTH / $COLUMNS, $LINES) or sensible defaults (120x24) when fd is not a TTY.
func GetWinSize(fd int) (cols int, rows int, err error) {
	ws, ioctlErr := ioctlGetWinSize(fd)
	if ioctlErr == nil && ws.Cols > 0 && ws.Rows > 0 {
		return ws.Cols, ws.Rows, nil
	}
	cols = envPositiveInt("AGY_HUD_WIDTH", envPositiveInt("COLUMNS", 120))
	rows = envPositiveInt("AGY_HUD_HEIGHT", envPositiveInt("LINES", 24))
	return cols, rows, ioctlErr
}

// GetTerminalSize returns a WinSize with guaranteed positive Cols and Rows.
func GetTerminalSize(fd int) WinSize {
	ws, err := ioctlGetWinSize(fd)
	if err == nil && ws.Cols > 0 && ws.Rows > 0 {
		return ws
	}
	cols, rows, _ := GetWinSize(fd)
	if cols <= 0 {
		cols = 120
	}
	if rows <= 0 {
		rows = 24
	}
	return WinSize{Cols: cols, Rows: rows}
}

func envPositiveInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}
