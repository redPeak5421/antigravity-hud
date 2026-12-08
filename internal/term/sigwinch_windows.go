//go:build windows

package term

import ("context"; "os"; "os/signal")

func WatchResize(ctx context.Context) <-chan struct{} { out := make(chan struct{}, 1); go func() { <-ctx.Done(); close(out) }(); return out }
func WatchTerminationSignals(ctx context.Context) <-chan os.Signal { sigCh := make(chan os.Signal, 2); signal.Notify(sigCh, os.Interrupt); go func() { <-ctx.Done(); signal.Stop(sigCh) }(); return sigCh }
