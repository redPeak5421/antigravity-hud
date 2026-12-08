//go:build darwin || freebsd || netbsd || openbsd
package config
import ("os"; "syscall")
func fstatMeta(f *os.File) (int64, int64, bool) { var st syscall.Stat_t; if syscall.Fstat(int(f.Fd()), &st) != nil { return 0, 0, false }; return st.Mtimespec.Nano(), st.Size, true }
