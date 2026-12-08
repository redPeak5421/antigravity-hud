//go:build darwin || freebsd || openbsd || netbsd

package telemetry
import "syscall"; func statMtimeNs(st *syscall.Stat_t) int64 { return st.Mtimespec.Nano() }
