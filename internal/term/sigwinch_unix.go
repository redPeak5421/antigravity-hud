//go:build !windows

package term

import ("context"; "os"; "os/signal"; "syscall")

func WatchResize(ctx context.Context) <-chan struct{} { out, sigCh := make(chan struct{}, 1), make(chan os.Signal, 1); signal.Notify(sigCh, syscall.SIGWINCH); go func() { defer func() { signal.Stop(sigCh); close(out) }(); for { select { case <-ctx.Done(): return; case <-sigCh: nonBlockSend(out) } } }(); return out }
func WatchTerminationSignals(ctx context.Context) <-chan os.Signal { sigCh := make(chan os.Signal, 2); signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP); go func() { <-ctx.Done(); signal.Stop(sigCh) }(); return sigCh }
