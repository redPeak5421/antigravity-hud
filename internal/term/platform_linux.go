//go:build linux

package term

import ("context"; "os"; "sync"; "syscall")

const ioctlGetTermios, ioctlSetTermios = syscall.TCGETS, syscall.TCSETS

func WatchPaths(ctx context.Context, paths ...string) (<-chan struct{}, error) {
	ifd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK); if err != nil { return nil, err }
	const mask = syscall.IN_MODIFY | syscall.IN_MOVED_TO | syscall.IN_CREATE | syscall.IN_ATTRIB | syscall.IN_CLOSE_WRITE | syscall.IN_DELETE
	for _, d := range uniqueWatchDirs(paths) { _ = os.MkdirAll(d, 0o700); _, _ = syscall.InotifyAddWatch(ifd, d, mask) }
	f := os.NewFile(uintptr(ifd), "inotify"); if f == nil { _ = syscall.Close(ifd); return nil, syscall.EBADF }
	var once sync.Once; closeF := func() { once.Do(func() { _ = f.Close() }) }; done, out := make(chan struct{}), make(chan struct{}, 1)
	go func() { select { case <-ctx.Done(): closeF(); case <-done: } }()
	go func() { defer func() { closeF(); close(done); close(out) }(); var buf [4096]byte; for ctx.Err() == nil { n, re := f.Read(buf[:]); if re != nil || n <= 0 || ctx.Err() != nil { return }; nonBlockSend(out) } }()
	return out, nil
}
