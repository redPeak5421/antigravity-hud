//go:build !windows

package term

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// WatchResize returns a buffered channel notified on every SIGWINCH signal until ctx is canceled.
func WatchResize(ctx context.Context) <-chan struct{} {
	out := make(chan struct{}, 1)
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGWINCH)

	go func() {
		defer signal.Stop(sigCh)
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case <-sigCh:
				select {
				case out <- struct{}{}:
				default:
				}
			}
		}
	}()
	return out
}

// WatchTerminationSignals returns a channel notified on SIGINT, SIGTERM, or SIGHUP.
func WatchTerminationSignals(ctx context.Context) <-chan os.Signal {
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-ctx.Done()
		signal.Stop(sigCh)
	}()
	return sigCh
}
