//go:build darwin || linux

package ptywrap

import ("context"; "fmt"; "os"; "os/exec"; "sync"; "sync/atomic"; "syscall"; "unsafe")

var sigWINCH os.Signal = syscall.SIGWINCH

type unixPTYSession struct {
	master, slave *os.File; cmd *exec.Cmd; pid atomic.Int64; mu sync.Mutex; closed bool
}

func openPTYSession(rows, cols, xp, yp uint16) (ptySession, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0); if err != nil { return nil, fmt.Errorf("ptywrap: open /dev/ptmx: %w", err) }
	name, err := ptySlaveName(master.Fd()); if err != nil { _ = master.Close(); return nil, err }
	slave, err := os.OpenFile(name, os.O_RDWR|syscall.O_NOCTTY, 0); if err != nil { _ = master.Close(); return nil, fmt.Errorf("ptywrap: open slave %s: %w", name, err) }
	if rows > 0 && cols > 0 { if err = setPTYSize(slave.Fd(), rows, cols, xp, yp); err != nil { _ = slave.Close(); _ = master.Close(); return nil, fmt.Errorf("ptywrap: set winsize: %w", err) } }
	return &unixPTYSession{master: master, slave: slave}, nil
}
func (s *unixPTYSession) Start(ctx context.Context, bin string, args, env []string) error {
	s.mu.Lock(); slave := s.slave; s.slave = nil; s.mu.Unlock(); if slave == nil { return fmt.Errorf("ptywrap: slave pty already closed") }
	cmd := exec.CommandContext(ctx, bin, args...); cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.Env = slave, slave, slave, env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil { _ = slave.Close(); return err }
	_ = slave.Close(); s.cmd = cmd; s.pid.Store(int64(cmd.Process.Pid)); return nil
}
func (s *unixPTYSession) Read(p []byte) (int, error)             { return s.master.Read(p) }
func (s *unixPTYSession) Write(p []byte) (int, error)            { return s.master.Write(p) }
func (s *unixPTYSession) Wait() error                            { return s.cmd.Wait() }
func (s *unixPTYSession) PID() int                               { return int(s.pid.Load()) }
func (s *unixPTYSession) Resize(r, c, xp, yp uint16) error       { return setPTYSize(s.master.Fd(), r, c, xp, yp) }
func (s *unixPTYSession) SignalRefresh()                         { if pid := int(s.pid.Load()); pid > 1 { if syscall.Kill(-pid, syscall.SIGWINCH) != nil { _ = syscall.Kill(pid, syscall.SIGWINCH) } } }
func (s *unixPTYSession) Close() error                           { s.mu.Lock(); if s.closed { s.mu.Unlock(); return nil }; s.closed = true; sl := s.slave; s.slave = nil; s.mu.Unlock(); if sl != nil { _ = sl.Close() }; return s.master.Close() }
func setPTYSize(fd uintptr, rows, cols, xp, yp uint16) error     { ws := [4]uint16{rows, cols, xp, yp}; return ioctlPtr(fd, uintptr(syscall.TIOCSWINSZ), uintptr(unsafe.Pointer(&ws[0]))) }
func getTTYSize(fd uintptr) (uint16, uint16, uint16, uint16, error) { var ws [4]uint16; if err := ioctlPtr(fd, uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws[0]))); err != nil { return 0, 0, 0, 0, err }; return ws[0], ws[1], ws[2], ws[3], nil }
func ioctlPtr(fd, req, arg uintptr) error                        { if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, arg); e != 0 { return e }; return nil }
