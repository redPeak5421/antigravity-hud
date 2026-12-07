//go:build darwin

package term

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

const kqWakeIdent = 1

// WatchPaths watches directories/files for atomic writes, modifications, or renames
// using macOS kqueue with a nil timeout (true 0.0% CPU sleep while idle) and race-free
// EVFILT_USER wakeup on context cancellation.
func WatchPaths(ctx context.Context, paths ...string) (<-chan struct{}, error) {
	kq, err := syscall.Kqueue()
	if err != nil {
		return nil, err
	}

	dirs := uniqueWatchDirs(paths)
	var fds []int
	changes := []syscall.Kevent_t{
		{
			Ident:  kqWakeIdent,
			Filter: syscall.EVFILT_USER,
			Flags:  syscall.EV_ADD | syscall.EV_CLEAR,
		},
	}

	for _, d := range dirs {
		_ = os.MkdirAll(d, 0o700)
		fd, oerr := syscall.Open(d, syscall.O_EVTONLY|syscall.O_CLOEXEC, 0)
		if oerr != nil {
			continue
		}
		fds = append(fds, fd)
		changes = append(changes, syscall.Kevent_t{
			Ident:  uint64(fd),
			Filter: syscall.EVFILT_VNODE,
			Flags:  syscall.EV_ADD | syscall.EV_ENABLE | syscall.EV_CLEAR,
			Fflags: syscall.NOTE_WRITE | syscall.NOTE_EXTEND | syscall.NOTE_ATTRIB | syscall.NOTE_RENAME | syscall.NOTE_DELETE,
		})
	}

	for _, p := range paths {
		info, serr := os.Stat(p)
		if serr != nil || info.IsDir() {
			continue
		}
		fd, oerr := syscall.Open(p, syscall.O_EVTONLY|syscall.O_CLOEXEC, 0)
		if oerr != nil {
			continue
		}
		fds = append(fds, fd)
		changes = append(changes, syscall.Kevent_t{
			Ident:  uint64(fd),
			Filter: syscall.EVFILT_VNODE,
			Flags:  syscall.EV_ADD | syscall.EV_ENABLE | syscall.EV_CLEAR,
			Fflags: syscall.NOTE_WRITE | syscall.NOTE_EXTEND | syscall.NOTE_ATTRIB | syscall.NOTE_RENAME | syscall.NOTE_DELETE,
		})
	}

	if _, rerr := syscall.Kevent(kq, changes, nil, nil); rerr != nil {
		for _, fd := range fds {
			_ = syscall.Close(fd)
		}
		_ = syscall.Close(kq)
		return nil, rerr
	}

	var mu sync.Mutex
	closed := false
	doneReader := make(chan struct{})

	// Wake reader goroutine via EVFILT_USER NOTE_TRIGGER without closing kq cross-goroutine.
	go func() {
		select {
		case <-ctx.Done():
			mu.Lock()
			if !closed {
				wake := []syscall.Kevent_t{{
					Ident:  kqWakeIdent,
					Filter: syscall.EVFILT_USER,
					Fflags: syscall.NOTE_TRIGGER,
				}}
				_, _ = syscall.Kevent(kq, wake, nil, nil)
			}
			mu.Unlock()
		case <-doneReader:
		}
	}()

	out := make(chan struct{}, 1)
	go func() {
		defer func() {
			mu.Lock()
			closed = true
			_ = syscall.Close(kq)
			for _, fd := range fds {
				_ = syscall.Close(fd)
			}
			mu.Unlock()
			close(doneReader)
			close(out)
		}()

		var events [8]syscall.Kevent_t
		for {
			if ctx.Err() != nil {
				return
			}
			n, kerr := syscall.Kevent(kq, nil, events[:], nil)
			if kerr != nil {
				if kerr == syscall.EINTR {
					continue
				}
				return
			}
			if ctx.Err() != nil {
				return
			}
			sawFS := false
			for i := 0; i < n; i++ {
				if events[i].Filter == syscall.EVFILT_USER {
					return
				}
				sawFS = true
			}
			if sawFS {
				select {
				case out <- struct{}{}:
				default:
				}
			}
		}
	}()

	return out, nil
}

func uniqueWatchDirs(paths []string) []string {
	seen := make(map[string]struct{}, len(paths))
	var out []string
	for _, p := range paths {
		if p == "" {
			continue
		}
		clean := filepath.Clean(p)
		dir := clean
		if info, err := os.Stat(clean); err != nil || !info.IsDir() {
			dir = filepath.Dir(clean)
		}
		if _, ok := seen[dir]; ok {
			continue
		}
		seen[dir] = struct{}{}
		out = append(out, dir)
	}
	return out
}
