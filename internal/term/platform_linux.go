//go:build linux

package term

import ("context"; "os"; "sync"; "syscall")

const ioctlGetTermios, ioctlSetTermios = syscall.TCGETS, syscall.TCSETS

func WatchPaths(ctx context.Context, paths ...string) (<-chan struct{}, error) {
	ifd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC); if err != nil { return nil, err }
	const mask = syscall.IN_MODIFY | syscall.IN_MOVED_TO | syscall.IN_CREATE | syscall.IN_ATTRIB | syscall.IN_CLOSE_WRITE | syscall.IN_DELETE
	for _, d := range uniqueWatchDirs(paths) { _ = os.MkdirAll(d, 0o700); _, _ = syscall.InotifyAddWatch(ifd, d, mask) }
	var once sync.Once; closeFD := func() { once.Do(func() { _ = syscall.Close(ifd) }) }; out := make(chan struct{}, 1); go func() { <-ctx.Done(); closeFD() }()
	go func() { defer func() { closeFD(); close(out) }(); var buf [4096]byte; for ctx.Err() == nil { n, re := syscall.Read(ifd, buf[:]); if re == syscall.EINTR { continue }; if re != nil || n <= 0 || ctx.Err() != nil { return }; nonBlockSend(out) } }()
	return out, nil
}
