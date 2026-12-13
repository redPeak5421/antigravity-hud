//go:build windows

package ptywrap

import (
	"context"; "errors"; "fmt"; "os"; "os/exec"; "path/filepath"; "runtime"; "strings"; "sync"; "sync/atomic"; "syscall"; "time"; "unsafe"
)

const (
	extStartupInfoPresent   = 0x00080000
	procThreadAttrPseudoCon = 0x00020016
	conPTYRefreshNudgeDelay = 15 * time.Millisecond
)

var (
	sigWINCH                              os.Signal
	kernel32DLL                           = syscall.NewLazyDLL("kernel32.dll")
	procCreatePseudoConsole               = kernel32DLL.NewProc("CreatePseudoConsole")
	procResizePseudoConsole               = kernel32DLL.NewProc("ResizePseudoConsole")
	procClosePseudoConsole                = kernel32DLL.NewProc("ClosePseudoConsole")
	procInitializeProcThreadAttributeList = kernel32DLL.NewProc("InitializeProcThreadAttributeList")
	procUpdateProcThreadAttribute         = kernel32DLL.NewProc("UpdateProcThreadAttribute")
	procDeleteProcThreadAttributeList     = kernel32DLL.NewProc("DeleteProcThreadAttributeList")
	procCreateProcessW                    = kernel32DLL.NewProc("CreateProcessW")
	procGetConsoleScreenBufferInfo        = kernel32DLL.NewProc("GetConsoleScreenBufferInfo")
)

type (
	winCoord                struct{ X, Y int16 }
	winSmallRect            struct{ Left, Top, Right, Bottom int16 }
	consoleScreenBufferInfo struct{ Size, CursorPosition winCoord; Attributes uint16; Window winSmallRect; MaximumWindowSize winCoord }
	startupInfoExW          struct{ StartupInfo syscall.StartupInfo; AttributeList unsafe.Pointer }
	exitCodeError           struct{ code int }
	winPTYSession           struct {
		hpMu sync.Mutex; hPC syscall.Handle; rows, cols uint16; resizeGen uint64
		inW, outR *os.File
		procMu sync.Mutex; procHandle syscall.Handle; waitDone chan struct{}; waitClosed, waiting bool
		pid atomic.Int64; closeOnce sync.Once
	}
)

func (e *exitCodeError) Error() string      { return fmt.Sprintf("exit status %d", e.code) }
func (e *exitCodeError) ExitCode() int      { return e.code }
func clampCoord(v, def uint16) uint16       { if v == 0 { v = def }; if v > 32767 { return 32767 }; return v }
func packCoord(cols, rows uint16) uintptr   { return uintptr(uint32(cols) | uint32(rows)<<16) }

func openPTYSession(rows, cols, _, _ uint16) (ptySession, error) {
	if err := procCreatePseudoConsole.Find(); err != nil { return nil, fmt.Errorf("%w: %v", ErrUnsupported, err) }
	rows, cols = clampCoord(rows, 24), clampCoord(cols, 120)
	var ptyInR, hostInW, hostOutR, ptyOutW, hPC syscall.Handle
	if err := syscall.CreatePipe(&ptyInR, &hostInW, nil, 0); err != nil { return nil, fmt.Errorf("ptywrap: CreatePipe(in): %w", err) }
	if err := syscall.CreatePipe(&hostOutR, &ptyOutW, nil, 0); err != nil { _ = syscall.CloseHandle(ptyInR); _ = syscall.CloseHandle(hostInW); return nil, fmt.Errorf("ptywrap: CreatePipe(out): %w", err) }
	r1, _, _ := procCreatePseudoConsole.Call(packCoord(cols, rows), uintptr(ptyInR), uintptr(ptyOutW), 0, uintptr(unsafe.Pointer(&hPC)))
	// ConPTY duplicates ptyInR/ptyOutW into conhost; closing our copies ensures ClosePseudoConsole delivers EOF on hostOutR.
	_ = syscall.CloseHandle(ptyInR); _ = syscall.CloseHandle(ptyOutW)
	if r1 != 0 || hPC == 0 { _ = syscall.CloseHandle(hostInW); _ = syscall.CloseHandle(hostOutR); return nil, fmt.Errorf("ptywrap: CreatePseudoConsole: HRESULT 0x%08x", uint32(r1)) }
	return &winPTYSession{hPC: hPC, rows: rows, cols: cols, inW: os.NewFile(uintptr(hostInW), "conpty-in"), outR: os.NewFile(uintptr(hostOutR), "conpty-out"), waitDone: make(chan struct{})}, nil
}

func buildWinCmdLine(bin string, args []string) string {
	var b strings.Builder; b.WriteString(syscall.EscapeArg(bin))
	for _, a := range args { b.WriteByte(' '); b.WriteString(syscall.EscapeArg(a)) }
	return b.String()
}
func buildWinCommand(bin string, args []string) (string, string) {
	resolved := bin; if p, err := exec.LookPath(bin); err == nil { resolved = p }
	if ext := strings.ToLower(filepath.Ext(resolved)); ext == ".cmd" || ext == ".bat" {
		comspec := strings.TrimSpace(os.Getenv("COMSPEC")); if comspec == "" { comspec = "cmd.exe" }
		if p, err := exec.LookPath(comspec); err == nil { comspec = p }
		return comspec, syscall.EscapeArg(comspec) + ` /s /c "` + buildWinCmdLine(resolved, args) + `"`
	}
	return resolved, buildWinCmdLine(resolved, args)
}
func createEnvBlockUTF16(env []string) ([]uint16, error) {
	if len(env) == 0 { return []uint16{0, 0}, nil }
	total := 1; for _, kv := range env { if strings.IndexByte(kv, 0) >= 0 { return nil, errors.New("ptywrap: NUL byte in environment variable") }; total += len(kv) + 1 }
	out := make([]uint16, 0, total)
	for _, kv := range env { u, err := syscall.UTF16FromString(kv); if err != nil { return nil, err }; out = append(out, u...) }
	return append(out, 0), nil
}

func (s *winPTYSession) Start(ctx context.Context, bin string, args, env []string) error {
	s.hpMu.Lock(); hPC := s.hPC; s.hpMu.Unlock(); if hPC == 0 { return errors.New("ptywrap: pseudoconsole closed") }
	appName, cmdLine := buildWinCommand(bin, args)
	appPtr, err := syscall.UTF16PtrFromString(appName); if err != nil { return err }
	cmdUTF16, err := syscall.UTF16FromString(cmdLine); if err != nil { return err }
	envUTF16, err := createEnvBlockUTF16(env); if err != nil { return err }

	var attrSize uintptr
	_, _, e1 := procInitializeProcThreadAttributeList.Call(0, 1, 0, uintptr(unsafe.Pointer(&attrSize)))
	if attrSize == 0 { return fmt.Errorf("InitializeProcThreadAttributeList size: %w", e1) }
	wordSz := unsafe.Sizeof(uintptr(0))
	attrBuf := make([]uintptr, (attrSize+wordSz-1)/wordSz); attrPtr := unsafe.Pointer(&attrBuf[0])
	if r1, _, e1 := procInitializeProcThreadAttributeList.Call(uintptr(attrPtr), 1, 0, uintptr(unsafe.Pointer(&attrSize))); r1 == 0 { return fmt.Errorf("InitializeProcThreadAttributeList: %w", e1) }
	defer func() { _, _, _ = procDeleteProcThreadAttributeList.Call(uintptr(attrPtr)); runtime.KeepAlive(attrBuf) }()

	// PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE takes HPCON directly as lpValue (not &hPC).
	if r1, _, e1 := procUpdateProcThreadAttribute.Call(uintptr(attrPtr), 0, procThreadAttrPseudoCon, uintptr(hPC), unsafe.Sizeof(hPC), 0, 0); r1 == 0 { return fmt.Errorf("UpdateProcThreadAttribute: %w", e1) }
	var si startupInfoExW; si.StartupInfo.Cb = uint32(unsafe.Sizeof(si)); si.StartupInfo.Flags = syscall.STARTF_USESTDHANDLES; si.AttributeList = attrPtr
	var pi syscall.ProcessInformation
	flags := uintptr(extStartupInfoPresent | syscall.CREATE_UNICODE_ENVIRONMENT)
	r1, _, e1 := procCreateProcessW.Call(uintptr(unsafe.Pointer(appPtr)), uintptr(unsafe.Pointer(&cmdUTF16[0])), 0, 0, 0, flags, uintptr(unsafe.Pointer(&envUTF16[0])), 0, uintptr(unsafe.Pointer(&si)), uintptr(unsafe.Pointer(&pi)))
	runtime.KeepAlive(appPtr); runtime.KeepAlive(cmdUTF16); runtime.KeepAlive(envUTF16); runtime.KeepAlive(&si)
	if r1 == 0 { return e1 }
	_ = syscall.CloseHandle(pi.Thread)
	s.procMu.Lock(); s.procHandle = pi.Process; s.procMu.Unlock(); s.pid.Store(int64(pi.ProcessId))
	if ctx != nil && ctx.Done() != nil {
		go func() { select { case <-ctx.Done(): s.procMu.Lock(); if s.procHandle != 0 { _ = syscall.TerminateProcess(s.procHandle, 1) }; s.procMu.Unlock(); case <-s.waitDone: } }()
	}
	return nil
}

func (s *winPTYSession) Read(p []byte) (int, error)  { return s.outR.Read(p) }
func (s *winPTYSession) Write(p []byte) (int, error) { return s.inW.Write(p) }
func (s *winPTYSession) PID() int                    { return int(s.pid.Load()) }
func (s *winPTYSession) Wait() error {
	s.procMu.Lock(); h := s.procHandle; if h == 0 { s.procMu.Unlock(); return errors.New("ptywrap: process not started") }; s.waiting = true; s.procMu.Unlock()
	ev, waitErr := syscall.WaitForSingleObject(h, syscall.INFINITE)
	var code uint32; var codeErr error
	if waitErr == nil && ev == syscall.WAIT_OBJECT_0 { codeErr = syscall.GetExitCodeProcess(h, &code) }
	s.procMu.Lock(); s.waiting = false; if !s.waitClosed { close(s.waitDone); s.waitClosed = true }; if s.procHandle != 0 { _ = syscall.CloseHandle(s.procHandle); s.procHandle = 0 }; s.procMu.Unlock()
	s.closePseudoConsole()
	if waitErr != nil { return waitErr }; if ev != syscall.WAIT_OBJECT_0 { return fmt.Errorf("ptywrap: WaitForSingleObject: 0x%x", ev) }; if codeErr != nil { return codeErr }
	if code != 0 { return &exitCodeError{code: int(code)} }; return nil
}
func (s *winPTYSession) Resize(rows, cols, _, _ uint16) error {
	rows, cols = clampCoord(rows, 24), clampCoord(cols, 120)
	s.hpMu.Lock(); defer s.hpMu.Unlock(); if s.hPC == 0 { return nil }
	s.rows, s.cols = rows, cols; s.resizeGen++
	if r1, _, _ := procResizePseudoConsole.Call(uintptr(s.hPC), packCoord(cols, rows)); r1 != 0 { return fmt.Errorf("ptywrap: ResizePseudoConsole: HRESULT 0x%08x", uint32(r1)) }
	return nil
}
func (s *winPTYSession) SignalRefresh() {
	s.hpMu.Lock(); if s.hPC == 0 || s.rows == 0 || s.cols == 0 { s.hpMu.Unlock(); return }
	rows, cols, gen := s.rows, s.cols, s.resizeGen; bump := cols - 1; if cols <= 2 { bump = cols + 1 }; if bump == 0 || bump > 32767 { s.hpMu.Unlock(); return }
	_, _, _ = procResizePseudoConsole.Call(uintptr(s.hPC), packCoord(bump, rows)); s.hpMu.Unlock()
	time.Sleep(conPTYRefreshNudgeDelay)
	s.hpMu.Lock(); if s.hPC != 0 && s.resizeGen == gen { _, _, _ = procResizePseudoConsole.Call(uintptr(s.hPC), packCoord(s.cols, s.rows)) }; s.hpMu.Unlock()
}
func (s *winPTYSession) closePseudoConsole() { s.hpMu.Lock(); h := s.hPC; s.hPC = 0; s.hpMu.Unlock(); if h != 0 { _, _, _ = procClosePseudoConsole.Call(uintptr(h)) } }
func (s *winPTYSession) Close() error {
	s.closeOnce.Do(func() {
		s.closePseudoConsole(); if s.inW != nil { _ = s.inW.Close() }; if s.outR != nil { _ = s.outR.Close() }
		s.procMu.Lock(); if !s.waiting { if !s.waitClosed { close(s.waitDone); s.waitClosed = true }; if s.procHandle != 0 { _ = syscall.CloseHandle(s.procHandle); s.procHandle = 0 } }; s.procMu.Unlock()
	})
	return nil
}
func getTTYSize(fd uintptr) (uint16, uint16, uint16, uint16, error) {
	var info consoleScreenBufferInfo
	if r1, _, e1 := procGetConsoleScreenBufferInfo.Call(fd, uintptr(unsafe.Pointer(&info))); r1 == 0 { return 0, 0, 0, 0, e1 }
	cols, rows := int(info.Window.Right)-int(info.Window.Left)+1, int(info.Window.Bottom)-int(info.Window.Top)+1
	if rows <= 0 || cols <= 0 { return 0, 0, 0, 0, ErrUnsupported }; return uint16(rows), uint16(cols), 0, 0, nil
}
