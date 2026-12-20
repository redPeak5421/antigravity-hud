package term

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// MSYS2 and Cygwin expose a PTY to native Windows programs as two named
// pipes. Environment variables alone cannot distinguish these from redirection.
var getPipeInfo = kernel32.NewProc("GetFileInformationByHandleEx")

func isMSYSHandle(h syscall.Handle) bool {
	typ, err := syscall.GetFileType(h)
	if err != nil || typ != syscall.FILE_TYPE_PIPE {
		return false
	}
	var info struct {
		length uint32
		name   [syscall.MAX_PATH]uint16
	}
	const fileNameInfo = 2
	ok, _, _ := getPipeInfo.Call(uintptr(h), fileNameInfo, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if ok == 0 || info.length > uint32(len(info.name)*2) || info.length%2 != 0 {
		return false
	}
	return isMSYSPipeName(syscall.UTF16ToString(info.name[:info.length/2]))
}

func isMSYSPipeName(name string) bool {
	parts := strings.Split(name, "-")
	if len(parts) < 5 || (parts[0] != "\\msys" && parts[0] != "\\cygwin") || parts[1] == "" ||
		(parts[3] != "from" && parts[3] != "to") || parts[4] != "master" {
		return false
	}
	number, ok := strings.CutPrefix(parts[2], "pty")
	_, err := strconv.ParseUint(number, 10, 32)
	return ok && err == nil
}

func stty(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "stty.exe", args...)
	cmd.Stdin = os.Stdin
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// The original and raw platformTermios copies share this state. Capture
// it only when enabling raw mode so IsTerminal never needs to run stty.
type msysPTY struct{ saved string }

func (p *msysPTY) setRaw(raw bool) error {
	if !raw {
		_, err := stty(p.saved)
		return err
	}
	saved, err := stty("-g")
	if err != nil {
		return err
	}
	if saved == "" {
		return errNoConsole
	}
	p.saved = saved
	if _, err = stty("raw", "-echo"); err != nil {
		_, _ = stty(saved)
	}
	return err
}

var ptySize struct {
	sync.Mutex
	checked time.Time
	size    WinSize
	err     error
}

func msysSize() (WinSize, error) {
	ptySize.Lock()
	defer ptySize.Unlock()
	if time.Since(ptySize.checked) >= 500*time.Millisecond {
		value, err := stty("size")
		ptySize.size, ptySize.err = parseMSYSSize(value)
		if err != nil {
			ptySize.err = err
		}
		ptySize.checked = time.Now()
	}
	return ptySize.size, ptySize.err
}

func parseMSYSSize(value string) (WinSize, error) {
	fields := strings.Fields(value)
	if len(fields) == 2 {
		rows, rerr := strconv.ParseUint(fields[0], 10, 16)
		cols, cerr := strconv.ParseUint(fields[1], 10, 16)
		if rerr == nil && cerr == nil && rows > 0 && cols > 0 {
			return WinSize{Cols: int(cols), Rows: int(rows)}, nil
		}
	}
	return WinSize{}, errNoConsole
}
