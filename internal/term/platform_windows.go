//go:build windows

package term

import (
	"context"
	"errors"
	"os"
	"runtime"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	enableProcessedInput            = 0x0001
	enableLineInput                 = 0x0002
	enableEchoInput                 = 0x0004
	enableWindowInput               = 0x0008
	enableMouseInput                = 0x0010
	enableQuickEditMode             = 0x0040
	enableExtendedFlags             = 0x0080
	enableVirtualTerminalInput      = 0x0200
	enableProcessedOutput           = 0x0001
	enableVirtualTerminalProcessing = 0x0004
	disableNewlineAutoReturn        = 0x0008
	cfUnicodeText                   = 13
	gmemMoveable                    = 0x0002
)

var (
	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	user32                         = syscall.NewLazyDLL("user32.dll")
	procGetConsoleMode             = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode             = kernel32.NewProc("SetConsoleMode")
	procGetConsoleScreenBufferInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")
	procGlobalAlloc                = kernel32.NewProc("GlobalAlloc")
	procGlobalLock                 = kernel32.NewProc("GlobalLock")
	procGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
	procGlobalFree                 = kernel32.NewProc("GlobalFree")
	procRtlMoveMemory              = kernel32.NewProc("RtlMoveMemory")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	errNoConsole                   = errors.New("term: handle is not a Windows console")
)

type (
	platformTermios struct {
		pty     *msysPTY
		inMode  uint32
		outFD   syscall.Handle
		outMode uint32
		hasOut  bool
		isRaw   bool
	}
	winConsoleScreenBufferInfo struct {
		size, cursorPosition     [2]int16
		attributes               uint16
		left, top, right, bottom int16
		maxWindowSize            [2]int16
	}
)

func winErr(err error) error {
	if errno, ok := err.(syscall.Errno); ok && errno != 0 { return errno }
	if err != nil && err != syscall.Errno(0) { return err }
	return syscall.EINVAL
}

func getConsoleMode(h syscall.Handle) (uint32, error) {
	if h == 0 || h == syscall.InvalidHandle { return 0, syscall.EINVAL }
	var mode uint32
	if r1, _, err := procGetConsoleMode.Call(uintptr(h), uintptr(unsafe.Pointer(&mode))); r1 == 0 { return 0, winErr(err) }
	return mode, nil
}

func setConsoleMode(h syscall.Handle, mode uint32) error {
	if h == 0 || h == syscall.InvalidHandle { return syscall.EINVAL }
	if r1, _, err := procSetConsoleMode.Call(uintptr(h), uintptr(mode)); r1 == 0 { return winErr(err) }
	return nil
}

func getTermios(fd int) (*platformTermios, error) {
	if fd < 0 { return nil, syscall.EINVAL }
	inH := syscall.Handle(fd)
	inMode, err := getConsoleMode(inH)
	if err != nil && isMSYSHandle(inH) { return &platformTermios{pty: &msysPTY{}}, nil }
	if err != nil { return nil, err }
	t := &platformTermios{inMode: inMode}
	outH, oerr := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE)
	if oerr != nil || outH == 0 || outH == syscall.InvalidHandle { outH = syscall.Handle(os.Stdout.Fd()) }
	if outH != 0 && outH != syscall.InvalidHandle && outH != inH {
		if outMode, err := getConsoleMode(outH); err == nil { t.outFD, t.outMode, t.hasOut = outH, outMode, true }
	}
	return t, nil
}

func makeRawTermios(orig *platformTermios) platformTermios {
	r := *orig
	r.isRaw = true
	r.inMode &^= enableLineInput | enableEchoInput | enableProcessedInput | enableQuickEditMode
	r.inMode |= enableVirtualTerminalInput | enableMouseInput | enableWindowInput | enableExtendedFlags
	if r.hasOut { r.outMode |= enableProcessedOutput | enableVirtualTerminalProcessing | disableNewlineAutoReturn }
	return r
}

func setTermios(fd int, t *platformTermios) error {
	if t == nil { return nil }
	if t.pty != nil {
		if uintptr(fd) != os.Stdin.Fd() { return errNoConsole }
		return t.pty.setRaw(t.isRaw)
	}
	inH := syscall.Handle(fd)
	var err error
	if !t.isRaw {
		// QuickEdit can only be restored with EXTENDED_FLAGS set. Restore the
		// caller's original flag as a separate step when it was initially off.
		if t.inMode&enableExtendedFlags == 0 { _ = setConsoleMode(inH, t.inMode|enableExtendedFlags) }
		err = setConsoleMode(inH, t.inMode)
	} else {
		err = setConsoleMode(inH, t.inMode)
		if err != nil { err = setConsoleMode(inH, (t.inMode&^(enableMouseInput|enableWindowInput))|enableExtendedFlags) }
		if err != nil && t.inMode&enableVirtualTerminalInput != 0 { err = setConsoleMode(inH, t.inMode&^enableVirtualTerminalInput) }
	}
	if err != nil && t.isRaw { return err }
	if t.hasOut && t.outFD != 0 && t.outFD != syscall.InvalidHandle {
		oerr := setConsoleMode(t.outFD, t.outMode)
		if oerr != nil && t.isRaw && t.outMode&disableNewlineAutoReturn != 0 { oerr = setConsoleMode(t.outFD, t.outMode&^disableNewlineAutoReturn) }
		if err == nil && !t.isRaw { err = oerr }
	}
	return err
}

func consoleWinSize(h syscall.Handle) (WinSize, error) {
	if h == 0 || h == syscall.InvalidHandle { return WinSize{}, syscall.EINVAL }
	var info winConsoleScreenBufferInfo
	if r1, _, err := procGetConsoleScreenBufferInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&info))); r1 == 0 { return WinSize{}, winErr(err) }
	cols, rows := int(info.right-info.left+1), int(info.bottom-info.top+1)
	if cols <= 0 || rows <= 0 { return WinSize{}, errNoConsole }
	return WinSize{Cols: cols, Rows: rows}, nil
}

func ioctlGetWinSize(fd int) (WinSize, error) {
	if fd >= 0 {
		if ws, err := consoleWinSize(syscall.Handle(fd)); err == nil { return ws, nil }
		if isMSYSHandle(syscall.Handle(fd)) && isMSYSHandle(syscall.Handle(os.Stdin.Fd())) {
			return msysSize()
		}
	}
	for _, id := range [...]int{syscall.STD_OUTPUT_HANDLE, syscall.STD_ERROR_HANDLE} {
		if h, err := syscall.GetStdHandle(id); err == nil {
			if ws, err := consoleWinSize(h); err == nil { return ws, nil }
		}
	}
	if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		ws, werr := consoleWinSize(syscall.Handle(f.Fd()))
		_ = f.Close()
		if werr == nil { return ws, nil }
	}
	return WinSize{}, errNoConsole
}

func WatchPaths(ctx context.Context, paths ...string) (<-chan struct{}, error) {
	return watchPathsPoll(ctx, paths, 200*time.Millisecond)
}

func copyClipboardNative(text string) error {
	buf := append(utf16.Encode([]rune(text)), 0)
	nBytes := uintptr(len(buf) * 2)
	hMem, _, err := procGlobalAlloc.Call(gmemMoveable, nBytes)
	if hMem == 0 { return winErr(err) }
	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 { _, _, _ = procGlobalFree.Call(hMem); return winErr(err) }
	_, _, _ = procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&buf[0])), nBytes)
	runtime.KeepAlive(buf)
	_, _, _ = procGlobalUnlock.Call(hMem)

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var opened bool
	for i := range 5 {
		if r1, _, e := procOpenClipboard.Call(0); r1 != 0 { opened = true; break } else { err = e; if i < 4 { time.Sleep(10 * time.Millisecond) } }
	}
	if !opened { _, _, _ = procGlobalFree.Call(hMem); return winErr(err) }
	defer procCloseClipboard.Call()

	if r1, _, err := procEmptyClipboard.Call(); r1 == 0 { _, _, _ = procGlobalFree.Call(hMem); return winErr(err) }
	if r1, _, err := procSetClipboardData.Call(cfUnicodeText, hMem); r1 == 0 { _, _, _ = procGlobalFree.Call(hMem); return winErr(err) }
	return nil
}
