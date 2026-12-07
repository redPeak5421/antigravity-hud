//go:build linux

package term

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

// WatchPaths watches directories/files for atomic writes, modifications, or renames
// using Linux inotify blocking reads (0.0% CPU sleep while idle).
func WatchPaths(ctx context.Context, paths ...string) (<-chan struct{}, error) {
	ifd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]struct{}, len(paths))
	const mask = syscall.IN_MODIFY | syscall.IN_MOVED_TO | syscall.IN_CREATE | syscall.IN_ATTRIB | syscall.IN_CLOSE_WRITE | syscall.IN_DELETE
	for _, p := range paths {
		if p == "" {
			continue
		}
		clean := filepath.Clean(p)
		dir := clean
		if info, serr := os.Stat(clean); serr != nil || !info.IsDir() {
			dir = filepath.Dir(clean)
		}
		if _, ok := seen[dir]; ok {
			continue
		}
		seen[dir] = struct{}{}
		_ = os.MkdirAll(dir, 0o700)
		_, _ = syscall.InotifyAddWatch(ifd, dir, mask)
	}

	var closeOnce sync.Once
	closeFD := func() {
		closeOnce.Do(func() {
			_ = syscall.Close(ifd)
		})
	}

	out := make(chan struct{}, 1)
	go func() {
		<-ctx.Done()
		closeFD()
	}()

	go func() {
		defer closeFD()
		defer close(out)
		var buf [4096]byte
		for {
			if ctx.Err() != nil {
				return
			}
			n, rerr := syscall.Read(ifd, buf[:])
			if rerr != nil {
				if rerr == syscall.EINTR {
					continue
				}
				return
			}
			if n <= 0 || ctx.Err() != nil {
				return
			}
			select {
			case out <- struct{}{}:
			default:
			}
		}
	}()

	return out, nil
}
