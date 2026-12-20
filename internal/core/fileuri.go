package core

import (
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

// FileURI encodes an absolute native path, keeping a drive letter in the
// path component and a UNC server in the authority.
func FileURI(path string) string {
	if path == "" {
		return ""
	}
	p := filepath.ToSlash(path)
	if runtime.GOOS == "windows" {
		// The extended-length prefix is a Win32 filesystem detail, not a host.
		if strings.HasPrefix(p, "//?/UNC/") {
			p = "//" + p[len("//?/UNC/"):]
		} else {
			p = strings.TrimPrefix(p, "//?/")
		}
		if strings.HasPrefix(p, "//") {
			host, tail, ok := strings.Cut(p[2:], "/")
			if ok {
				return (&url.URL{Scheme: "file", Host: host, Path: "/" + tail}).String()
			}
		} else if len(p) >= 3 && p[1:3] == ":/" {
			p = "/" + p
		}
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// LocalFileURLPath decodes local file links from the clipboard and transcripts.
// Older Windows manifests stored raw paths immediately after "file://".
func LocalFileURLPath(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if runtime.GOOS == "windows" {
		if p, ok := strings.CutPrefix(raw, "file://"); ok && len(p) >= 3 && p[1] == ':' && filepath.IsAbs(p) {
			return filepath.FromSlash(p), true
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || u.Path == "" || u.User != nil ||
		(u.Host != "" && !strings.EqualFold(u.Host, "localhost")) {
		return "", false
	}
	p := u.Path
	if runtime.GOOS == "windows" {
		p = filepath.FromSlash(p)
		if strings.HasPrefix(p, `\\`) {
			return "", false
		}
		if len(p) >= 4 && p[0] == '\\' && p[2] == ':' && filepath.IsAbs(p[1:]) {
			p = p[1:]
		}
	}
	return p, true
}

// LocalPathFromURI accepts both absolute native paths and local file URLs
// as recorded by different transcript producers.
func LocalPathFromURI(uri string) string {
	if filepath.IsAbs(uri) {
		return filepath.Clean(uri)
	}
	if p, ok := LocalFileURLPath(uri); ok {
		return filepath.Clean(p)
	}
	return ""
}
