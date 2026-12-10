//go:build windows

package installer

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	csidlPersonal = 0x0005
	winMaxPath    = 260
)

var (
	kernel32WinPaths         = syscall.NewLazyDLL("kernel32.dll")
	procGetShortPathW        = kernel32WinPaths.NewProc("GetShortPathNameW")
	procGetUserDefaultUILang = kernel32WinPaths.NewProc("GetUserDefaultUILanguage")
	shell32WinPaths          = syscall.NewLazyDLL("shell32.dll")
	procSHGetFolderPath = shell32WinPaths.NewProc("SHGetFolderPathW")
)

func callGetShortPathW(p string) (string, bool) {
	in, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return "", false
	}
	buf := make([]uint16, max(len(p)+1, winMaxPath))
	r1, _, _ := procGetShortPathW.Call(uintptr(unsafe.Pointer(in)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r1 > uintptr(len(buf)) {
		buf = make([]uint16, r1)
		r1, _, _ = procGetShortPathW.Call(uintptr(unsafe.Pointer(in)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	}
	if r1 == 0 || r1 > uintptr(len(buf)) {
		return "", false
	}
	out := strings.TrimSpace(syscall.UTF16ToString(buf[:r1]))
	return out, out != ""
}

func windowsShortPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return p
	}
	dir, base := filepath.Dir(p), filepath.Base(p)
	if dir != "" && dir != p && base != "" && !strings.ContainsAny(base, winCmdNeedQuoteChars) {
		if sd, ok := callGetShortPathW(dir); ok && isDirPath(sd) {
			return filepath.Join(sd, base)
		}
	}
	if out, ok := callGetShortPathW(p); ok {
		if _, err := os.Stat(out); err == nil {
			return out
		}
	}
	return p
}

func osPersonalDocumentsDir() string {
	if err := procSHGetFolderPath.Find(); err != nil {
		return ""
	}
	var buf [winMaxPath]uint16
	r1, _, _ := procSHGetFolderPath.Call(0, csidlPersonal, 0, 0, uintptr(unsafe.Pointer(&buf[0])))
	if r1 != 0 {
		return ""
	}
	dir := strings.TrimSpace(syscall.UTF16ToString(buf[:]))
	if dir == "" {
		return ""
	}
	return filepath.Clean(dir)
}

func windowsDocumentsDirs(home string) []string {
	return collectWindowsDocumentsDirs(home, osPersonalDocumentsDir(), false)
}

func isPermissivePSPolicy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "remotesigned", "unrestricted", "bypass":
		return true
	default:
		return false
	}
}

func regQueryString(root syscall.Handle, subkey, valueName string) (string, bool) {
	sk, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return "", false
	}
	var h syscall.Handle
	if syscall.RegOpenKeyEx(root, sk, 0, syscall.KEY_READ, &h) != nil {
		return "", false
	}
	defer syscall.RegCloseKey(h)
	vn, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return "", false
	}
	var typ, sz uint32
	if syscall.RegQueryValueEx(h, vn, nil, &typ, nil, &sz) != nil || sz == 0 || (typ != syscall.REG_SZ && typ != syscall.REG_EXPAND_SZ) {
		return "", false
	}
	if sz > 4096 {
		return "", false
	}
	raw := make([]byte, sz)
	if syscall.RegQueryValueEx(h, vn, nil, &typ, &raw[0], &sz) != nil || sz < 2 {
		return "", false
	}
	u16 := make([]uint16, sz/2)
	for i := range u16 {
		u16[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	s := strings.TrimSpace(syscall.UTF16ToString(u16))
	return s, s != ""
}

func regQueryDWORD(root syscall.Handle, subkey, valueName string) (uint32, bool) {
	sk, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return 0, false
	}
	var h syscall.Handle
	if syscall.RegOpenKeyEx(root, sk, 0, syscall.KEY_READ, &h) != nil {
		return 0, false
	}
	defer syscall.RegCloseKey(h)
	vn, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return 0, false
	}
	var typ uint32
	var raw [4]byte
	sz := uint32(len(raw))
	if syscall.RegQueryValueEx(h, vn, nil, &typ, &raw[0], &sz) != nil || typ != syscall.REG_DWORD || sz != 4 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(raw[:]), true
}

func windowsPS5ScriptAllowed() bool {
	if env := strings.TrimSpace(os.Getenv("PSExecutionPolicyPreference")); env != "" {
		return isPermissivePSPolicy(env)
	}
	for _, root := range []syscall.Handle{syscall.HKEY_LOCAL_MACHINE, syscall.HKEY_CURRENT_USER} {
		const polKey = `Software\Policies\Microsoft\Windows\PowerShell`
		if enabled, ok := regQueryDWORD(root, polKey, "EnableScripts"); ok && enabled == 0 {
			return false
		}
		if pol, ok := regQueryString(root, polKey, "ExecutionPolicy"); ok {
			return isPermissivePSPolicy(pol)
		}
	}
	for _, root := range []syscall.Handle{syscall.HKEY_CURRENT_USER, syscall.HKEY_LOCAL_MACHINE} {
		if pol, ok := regQueryString(root, `Software\Microsoft\PowerShell\1\ShellIds\Microsoft.PowerShell`, "ExecutionPolicy"); ok {
			return isPermissivePSPolicy(pol)
		}
	}
	return false
}

func windowsSystemIsChinese() bool {
	if procGetUserDefaultUILang.Find() != nil {
		return false
	}
	r1, _, _ := procGetUserDefaultUILang.Call()
	return uint16(r1)&0x3ff == 0x04
}
