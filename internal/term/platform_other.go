//go:build !darwin && !linux

package term

import ("context"; "errors"; "maps"; "os"; "time")

type platformTermios struct{}

var errUnsupportedRawTTY = errors.New("term: raw termios unsupported on this platform")

func getTermios(int) (*platformTermios, error)        { return nil, errUnsupportedRawTTY }
func setTermios(int, *platformTermios) error          { return errUnsupportedRawTTY }
func ioctlGetWinSize(int) (WinSize, error)            { return WinSize{}, errUnsupportedRawTTY }
func makeRawTermios(*platformTermios) platformTermios { return platformTermios{} }
func WatchPaths(ctx context.Context, paths ...string) (<-chan struct{}, error) {
	out, snap := make(chan struct{}, 1), func() map[string]int64 { m := make(map[string]int64, len(paths)); for _, p := range paths { if info, e := os.Stat(p); e == nil { m[p] = info.ModTime().UnixNano() ^ info.Size() } }; return m }
	go func() { defer close(out); prev, tk := snap(), time.NewTicker(500*time.Millisecond); defer tk.Stop(); for { select { case <-ctx.Done(): return; case <-tk.C: if cur := snap(); !maps.Equal(cur, prev) { prev = cur; nonBlockSend(out) } } } }()
	return out, nil
}
