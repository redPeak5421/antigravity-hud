//go:build linux

package telemetry
import "syscall"; func statMtimeNs(st *syscall.Stat_t) int64 { return st.Mtim.Nano() }
