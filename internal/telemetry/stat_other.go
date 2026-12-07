//go:build !unix

package telemetry

import "os"

type fileSig struct {
	Inode   uint64 `json:"inode"`
	Size    int64  `json:"size"`
	MtimeNs int64  `json:"mtime_ns"`
}

func fileSigFromInfo(info os.FileInfo) fileSig {
	if info == nil {
		return fileSig{}
	}
	return fileSig{
		Inode:   0,
		Size:    info.Size(),
		MtimeNs: info.ModTime().UnixNano(),
	}
}

func statFileSig(path string) (fileSig, os.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return fileSig{}, nil, err
	}
	return fileSigFromInfo(info), info, nil
}
