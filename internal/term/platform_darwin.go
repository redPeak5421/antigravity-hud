//go:build darwin

package term

import ("context"; "os"; "sync"; "syscall")

const ioctlGetTermios, ioctlSetTermios, kqWakeIdent = syscall.TIOCGETA, syscall.TIOCSETA, 1

func WatchPaths(ctx context.Context, paths ...string) (<-chan struct{}, error) {
	kq, err := syscall.Kqueue(); if err != nil { return nil, err }
	const vf = syscall.NOTE_WRITE | syscall.NOTE_EXTEND | syscall.NOTE_ATTRIB | syscall.NOTE_RENAME | syscall.NOTE_DELETE
	var fds []int; ch := []syscall.Kevent_t{{Ident: kqWakeIdent, Filter: syscall.EVFILT_USER, Flags: syscall.EV_ADD | syscall.EV_CLEAR}}
	add := func(p string) { if fd, e := syscall.Open(p, syscall.O_EVTONLY|syscall.O_CLOEXEC, 0); e == nil { fds = append(fds, fd); ch = append(ch, syscall.Kevent_t{Ident: uint64(fd), Filter: syscall.EVFILT_VNODE, Flags: syscall.EV_ADD | syscall.EV_ENABLE | syscall.EV_CLEAR, Fflags: vf}) } }
	for _, d := range uniqueWatchDirs(paths) { _ = os.MkdirAll(d, 0o700); add(d) }; for _, p := range paths { if info, e := os.Stat(p); e == nil && !info.IsDir() { add(p) } }
	if _, err = syscall.Kevent(kq, ch, nil, nil); err != nil { for _, fd := range fds { _ = syscall.Close(fd) }; _ = syscall.Close(kq); return nil, err }
	var mu sync.Mutex; closed, done, out := false, make(chan struct{}), make(chan struct{}, 1)
	go func() { select { case <-ctx.Done(): mu.Lock(); if !closed { _, _ = syscall.Kevent(kq, []syscall.Kevent_t{{Ident: kqWakeIdent, Filter: syscall.EVFILT_USER, Fflags: syscall.NOTE_TRIGGER}}, nil, nil) }; mu.Unlock(); case <-done: } }()
	go func() { defer func() { mu.Lock(); closed = true; _ = syscall.Close(kq); for _, fd := range fds { _ = syscall.Close(fd) }; mu.Unlock(); close(done); close(out) }(); var evs [8]syscall.Kevent_t; for ctx.Err() == nil { n, ke := syscall.Kevent(kq, nil, evs[:], nil); if ke == syscall.EINTR { continue }; if ke != nil || ctx.Err() != nil { return }; for i := range n { if evs[i].Filter == syscall.EVFILT_USER { return } }; if n > 0 { nonBlockSend(out) } } }()
	return out, nil
}
