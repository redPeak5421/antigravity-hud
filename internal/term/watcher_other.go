//go:build !darwin && !linux

package term

import (
	"context"
	"os"
	"time"
)

// WatchPaths provides a portable mtime fallback watcher on non-Unix platforms.
func WatchPaths(ctx context.Context, paths ...string) (<-chan struct{}, error) {
	out := make(chan struct{}, 1)
	snapshot := func() map[string]int64 {
		m := make(map[string]int64, len(paths))
		for _, p := range paths {
			if info, err := os.Stat(p); err == nil {
				m[p] = info.ModTime().UnixNano() ^ info.Size()
			}
		}
		return m
	}

	go func() {
		defer close(out)
		prev := snapshot()
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cur := snapshot()
				changed := len(cur) != len(prev)
				if !changed {
					for k, v := range cur {
						if prev[k] != v {
							changed = true
							break
						}
					}
				}
				if changed {
					prev = cur
					select {
					case out <- struct{}{}:
					default:
					}
				}
			}
		}
	}()
	return out, nil
}
