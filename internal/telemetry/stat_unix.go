//go:build unix

package telemetry

import (
	"os"
	"syscall"
)

type fileSig struct {
	Inode   uint64 `json:"inode"`
	Size    int64  `json:"size"`
	MtimeNs int64  `json:"mtime_ns"`
}

func fileSigFromInfo(info os.FileInfo) fileSig {
	if info == nil {
		return fileSig{}
	}
	sig := fileSig{
		Size:    info.Size(),
		MtimeNs: info.ModTime().UnixNano(),
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st != nil {
		sig.Inode = uint64(st.Ino)
	}
	return sig
}

func statFileSig(path string) (fileSig, os.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return fileSig{}, nil, err
	}
	return fileSigFromInfo(info), info, nil
}
