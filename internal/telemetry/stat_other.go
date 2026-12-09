//go:build !unix

package telemetry
import "os"; type watchedFD struct{}
func statSig(p string) (fileSig, error) { info, err := os.Stat(p); if err != nil { return fileSig{}, err }; return fileSig{0, info.Size(), info.ModTime().UnixNano()}, nil }
func statFileSig(p string) (fileSig, error) { return statSig(p) }; func statDirSig(p string) (fileSig, error) { return statSig(p) }; func statFile(p string) (fileSig, *watchedFD, error) { s, err := statSig(p); return s, nil, err }
func (*watchedFD) release() {}; func (*watchedFD) readAt([]byte, int64) (int, error) { return 0, os.ErrInvalid }
