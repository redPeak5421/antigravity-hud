//go:build !darwin && !linux && !freebsd && !netbsd && !openbsd
package config
import "os"
func fstatMeta(f *os.File) (int64, int64, bool) { st, err := f.Stat(); if err != nil { return 0, 0, false }; return st.ModTime().UnixNano(), st.Size(), true }
