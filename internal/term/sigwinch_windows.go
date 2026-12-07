//go:build windows

package term

import (
	"context"
	"os"
	"os/signal"
)

// WatchResize returns a channel that closes when ctx is canceled (no SIGWINCH on Windows).
func WatchResize(ctx context.Context) <-chan struct{} {
	out := make(chan struct{}, 1)
	go func() {
		<-ctx.Done()
		close(out)
	}()
	return out
}

// WatchTerminationSignals returns a channel notified on os.Interrupt.
func WatchTerminationSignals(ctx context.Context) <-chan os.Signal {
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, os.Interrupt)
	go func() {
		<-ctx.Done()
		signal.Stop(sigCh)
	}()
	return sigCh
}
