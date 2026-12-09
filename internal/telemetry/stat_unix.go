//go:build unix

package telemetry

import ( "io"; "sync"; "syscall" )

type watchedFD struct { mu sync.RWMutex; fd int; mode uint32; isDir, closed bool }

var ( fdMu sync.Mutex; fdMap = map[string]*watchedFD{}; fdOrder []string )

func statSig(p string) (fileSig, error) { var st syscall.Stat_t; if err := syscall.Stat(p, &st); err != nil { return fileSig{}, err }; return fileSig{uint64(st.Ino), st.Size, statMtimeNs(&st)}, nil }
func statFileSig(p string) (fileSig, error) { s, w, err := statFile(p); w.release(); return s, err }
func statDirSig(p string) (fileSig, error) {
	fdMu.Lock(); e := fdMap[p]; if e != nil && e.isDir { e.mu.RLock() } else { e = nil }; fdMu.Unlock()
	if e != nil { var st syscall.Stat_t; if err := syscall.Fstat(e.fd, &st); err == nil && st.Nlink > 0 && st.Mode&syscall.S_IFMT == syscall.S_IFDIR { e.mu.RUnlock(); return fileSig{uint64(st.Ino), st.Size, statMtimeNs(&st)}, nil }; e.mu.RUnlock(); evictFD(p, e) }
	var lst syscall.Stat_t; if err := syscall.Lstat(p, &lst); err != nil { return fileSig{}, err }; if lst.Mode&syscall.S_IFMT != syscall.S_IFDIR { return statSig(p) }
	fd, err := syscall.Open(p, syscall.O_RDONLY|syscall.O_CLOEXEC, 0); if err != nil { return fileSig{uint64(lst.Ino), lst.Size, statMtimeNs(&lst)}, nil }
	var st syscall.Stat_t; if err := syscall.Fstat(fd, &st); err != nil || st.Mode&syscall.S_IFMT != syscall.S_IFDIR { _ = syscall.Close(fd); return fileSig{uint64(lst.Ino), lst.Size, statMtimeNs(&lst)}, nil }
	storeWatchedFD(p, &watchedFD{fd: fd, mode: uint32(st.Mode), isDir: true}, false)
	return fileSig{uint64(st.Ino), st.Size, statMtimeNs(&st)}, nil
}
func statFile(p string) (fileSig, *watchedFD, error) {
	fdMu.Lock(); e := fdMap[p]; if e != nil && !e.isDir { e.mu.RLock() } else { e = nil }; fdMu.Unlock()
	if e != nil { var st syscall.Stat_t; if err := syscall.Fstat(e.fd, &st); err == nil && st.Nlink == 1 && uint32(st.Mode) == e.mode && st.Mode&syscall.S_IFMT == syscall.S_IFREG { return fileSig{uint64(st.Ino), st.Size, statMtimeNs(&st)}, e, nil }; e.mu.RUnlock(); evictFD(p, e) }
	var lst syscall.Stat_t; if err := syscall.Lstat(p, &lst); err != nil { return fileSig{}, nil, err }; if lst.Mode&syscall.S_IFMT != syscall.S_IFREG || lst.Nlink != 1 { s, err := statSig(p); return s, nil, err }
	fd, err := syscall.Open(p, syscall.O_RDONLY|syscall.O_CLOEXEC, 0); if err != nil { return fileSig{}, nil, err }; var st syscall.Stat_t; if err := syscall.Fstat(fd, &st); err != nil { _ = syscall.Close(fd); return fileSig{}, nil, err }
	if st.Mode&syscall.S_IFMT != syscall.S_IFREG || st.Nlink != 1 { _ = syscall.Close(fd); return fileSig{uint64(st.Ino), st.Size, statMtimeNs(&st)}, nil, nil }
	w := &watchedFD{fd: fd, mode: uint32(st.Mode)}; storeWatchedFD(p, w, true)
	return fileSig{uint64(st.Ino), st.Size, statMtimeNs(&st)}, w, nil
}
func storeWatchedFD(p string, w *watchedFD, holdRLock bool) {
	if holdRLock { w.mu.RLock() }
	var victim *watchedFD; fdMu.Lock()
	if old := fdMap[p]; old != nil { victim = old } else { if len(fdOrder) >= 32 { k := fdOrder[0]; fdOrder = fdOrder[1:]; victim = fdMap[k]; delete(fdMap, k) }; fdOrder = append(fdOrder, p) }
	fdMap[p] = w; fdMu.Unlock(); if victim != nil { closeWatchedFD(victim) }
}
func (w *watchedFD) release() { if w != nil { w.mu.RUnlock() } }; func (w *watchedFD) readAt(p []byte, off int64) (int, error) { tot := 0; for tot < len(p) { n, err := syscall.Pread(w.fd, p[tot:], off+int64(tot)); if n > 0 { tot += n }; if err == syscall.EINTR { continue }; if err != nil { return tot, err }; if n == 0 { return tot, io.EOF } }; return tot, nil }
func evictFD(p string, t *watchedFD) { fdMu.Lock(); if fdMap[p] == t { delete(fdMap, p); for i, k := range fdOrder { if k == p { fdOrder = append(fdOrder[:i], fdOrder[i+1:]...); break } } }; fdMu.Unlock(); closeWatchedFD(t) }
func closeWatchedFD(w *watchedFD) { w.mu.Lock(); if !w.closed { w.closed = true; _ = syscall.Close(w.fd) }; w.mu.Unlock() }
