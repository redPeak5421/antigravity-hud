//go:build windows

package term

import ("context"; "os"; "os/signal"; "syscall"; "time")

func WatchResize(ctx context.Context) <-chan struct{} {
	out := make(chan struct{}, 1)
	go func() {
		defer close(out)
		probe := func() (int, int, bool) {
			ws, err := ioctlGetWinSize(int(os.Stdout.Fd()))
			if err != nil || ws.Cols <= 0 || ws.Rows <= 0 { return 0, 0, false }
			return ws.Cols, ws.Rows, true
		}
		lastC, lastR, have := probe()
		interval := 120 * time.Millisecond
		// Mintty's size probe launches stty instead of using a console API.
		if isMSYSHandle(syscall.Handle(os.Stdout.Fd())) { interval = time.Second }
		tk := time.NewTicker(interval)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done(): return
			case <-tk.C:
				c, r, ok := probe()
				if !ok { continue }
				if have && (c != lastC || r != lastR) { nonBlockSend(out) }
				lastC, lastR, have = c, r, true
			}
		}
	}()
	return out
}

func WatchTerminationSignals(ctx context.Context) <-chan os.Signal {
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() { <-ctx.Done(); signal.Stop(sigCh) }()
	return sigCh
}
