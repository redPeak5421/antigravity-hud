package updater

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	// MaxArchiveBytes caps downloaded release and source archive sizes at 128 MiB.
	MaxArchiveBytes int64 = 128 << 20
	// MaxExtractedFileBytes caps any single extracted file at 128 MiB.
	MaxExtractedFileBytes int64 = 128 << 20
	// MaxTotalExtractedBytes caps cumulative extracted bytes to defend against zip/tar bombs.
	MaxTotalExtractedBytes int64 = 256 << 20
	// MaxChecksumBytes caps checksums.txt size at 1 MiB.
	MaxChecksumBytes int64 = 1 << 20
)

// renameDirFunc is overridden only in unit tests to verify atomic swap rollback.
var renameDirFunc = os.Rename

// ParseChecksums parses a sha256sum / shasum -a 256 formatted checksums.txt file
// into a map of filename -> lowercase 64-character hex SHA-256 digest.
func ParseChecksums(raw []byte) (map[string]string, error) {
	if int64(len(raw)) > MaxChecksumBytes {
		return nil, fmt.Errorf("checksums file exceeds %d byte limit", MaxChecksumBytes)
	}
	out := make(map[string]string)
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimSuffix(scanner.Text(), "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		digest := strings.ToLower(fields[0])
		if !isValidSHA256Hex(digest) {
			continue
		}
		name := fields[1]
		name = strings.TrimPrefix(name, "*")
		name = strings.TrimPrefix(name, "./")
		name = path.Clean(strings.ReplaceAll(name, "\\", "/"))
		if name == "" || name == "." || strings.HasPrefix(name, "../") {
			continue
		}
		out[name] = digest
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan checksums: %w", err)
	}
	if len(out) == 0 {
		return nil, errors.New("checksums.txt contains no valid SHA-256 entries")
	}
	return out, nil
}

func isValidSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// ComputeFileSHA256 returns the lowercase hex SHA-256 digest of the file at path.
func ComputeFileSHA256(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// VerifyFileSHA256 verifies that filePath matches expectedHex using constant-time comparison.
func VerifyFileSHA256(filePath, expectedHex string) (string, error) {
	expected := strings.ToLower(strings.TrimSpace(expectedHex))
	if !isValidSHA256Hex(expected) {
		return "", fmt.Errorf("invalid expected SHA-256 digest %q", expectedHex)
	}
	actual, err := ComputeFileSHA256(filePath)
	if err != nil {
		return "", err
	}
	if subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) != 1 {
		return actual, fmt.Errorf("SHA-256 mismatch: expected %s, got %s", expected, actual)
	}
	return actual, nil
}

// sanitizeArchivePath validates an archive entry path against zip-slip / traversal attacks.
func sanitizeArchivePath(raw string) (string, error) {
	if raw == "" {
		return "", errors.New("empty archive entry path")
	}
	if strings.ContainsRune(raw, 0) {
		return "", fmt.Errorf("archive entry %q contains NUL byte", raw)
	}
	norm := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(norm, "/") {
		return "", fmt.Errorf("archive entry %q has absolute path", raw)
	}
	// Reject Windows drive letters like C:/... or C:...
	if len(norm) >= 2 && ((norm[0] >= 'a' && norm[0] <= 'z') || (norm[0] >= 'A' && norm[0] <= 'Z')) && norm[1] == ':' {
		return "", fmt.Errorf("archive entry %q has drive prefix", raw)
	}
	for _, seg := range strings.Split(norm, "/") {
		if seg == ".." {
			return "", fmt.Errorf("archive entry %q contains path traversal", raw)
		}
	}
	cleaned := path.Clean(norm)
	if cleaned == "." || cleaned == "" {
		return "", nil
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("archive entry %q escapes root", raw)
	}
	return cleaned, nil
}

func safeDestPath(destDir, relSlash string) (string, error) {
	cleanRoot := filepath.Clean(destDir)
	target := filepath.Join(cleanRoot, filepath.FromSlash(relSlash))
	rel, err := filepath.Rel(cleanRoot, target)
	if err != nil {
		return "", fmt.Errorf("resolve relative path for %q: %w", relSlash, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("archive entry %q escapes destination directory", relSlash)
	}
	return target, nil
}

func ensureNoSymlinkAncestors(root, target string) error {
	cleanRoot := filepath.Clean(root)
	rel, err := filepath.Rel(cleanRoot, target)
	if err != nil || rel == "." {
		return err
	}
	cur := cleanRoot
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		info, lErr := os.Lstat(cur)
		if lErr != nil {
			if errors.Is(lErr, os.ErrNotExist) {
				return nil
			}
			return lErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to traverse symlink %s", cur)
		}
	}
	return nil
}

// ExtractBinaryFromTarGz strictly extracts binaryName from a .tar.gz release archive to destPath (0755).
func ExtractBinaryFromTarGz(archivePath, destPath, binaryName string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("open gzip stream: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar entry: %w", err)
		}

		switch hdr.Typeflag {
		case tar.TypeXHeader, tar.TypeXGlobalHeader, tar.TypeGNULongName, tar.TypeGNULongLink:
			continue
		case tar.TypeSymlink, tar.TypeLink:
			return fmt.Errorf("archive contains disallowed link entry %q", hdr.Name)
		case tar.TypeChar, tar.TypeBlock, tar.TypeFifo:
			return fmt.Errorf("archive contains disallowed device/fifo entry %q", hdr.Name)
		case tar.TypeDir:
			if _, err := sanitizeArchivePath(hdr.Name); err != nil {
				return err
			}
			continue
		case tar.TypeReg, tar.TypeRegA:
			clean, err := sanitizeArchivePath(hdr.Name)
			if err != nil {
				return err
			}
			if clean == binaryName || path.Base(clean) == binaryName {
				if hdr.Size < 0 || hdr.Size > MaxExtractedFileBytes {
					return fmt.Errorf("binary %q exceeds %d byte limit", hdr.Name, MaxExtractedFileBytes)
				}
				return writeStreamAtomic(destPath, tr, MaxExtractedFileBytes, 0o755)
			}
		default:
			return fmt.Errorf("archive contains unsupported entry type %q for %q", hdr.Typeflag, hdr.Name)
		}
	}
	return fmt.Errorf("binary %q not found in archive %s", binaryName, filepath.Base(archivePath))
}

// ExtractBinaryFromZip strictly extracts binaryName from a .zip release archive to destPath (0755).
func ExtractBinaryFromZip(archivePath, destPath, binaryName string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("open zip archive: %w", err)
	}
	defer zr.Close()

	for _, entry := range zr.File {
		if entry.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("archive contains disallowed symlink %q", entry.Name)
		}
		if entry.FileInfo().IsDir() {
			if _, err := sanitizeArchivePath(entry.Name); err != nil {
				return err
			}
			continue
		}
		clean, err := sanitizeArchivePath(entry.Name)
		if err != nil {
			return err
		}
		if clean == binaryName || path.Base(clean) == binaryName {
			rc, err := entry.Open()
			if err != nil {
				return fmt.Errorf("open zip entry %q: %w", entry.Name, err)
			}
			writeErr := writeStreamAtomic(destPath, rc, MaxExtractedFileBytes, 0o755)
			_ = rc.Close()
			return writeErr
		}
	}
	return fmt.Errorf("binary %q not found in archive %s", binaryName, filepath.Base(archivePath))
}

// ExtractZipStrict extracts a zip archive into destDir with strict zip-slip, symlink,
// special-file, and cumulative size protection.
func ExtractZipStrict(zipPath, destDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open plugin zip: %w", err)
	}
	defer zr.Close()

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return fmt.Errorf("create stage directory: %w", err)
	}

	var totalWritten int64
	for _, entry := range zr.File {
		mode := entry.Mode()
		if mode&os.ModeSymlink != 0 {
			return fmt.Errorf("disallowed symlink in zip: %q", entry.Name)
		}
		if mode&(os.ModeDevice|os.ModeCharDevice|os.ModeNamedPipe|os.ModeSocket) != 0 {
			return fmt.Errorf("disallowed special file in zip: %q", entry.Name)
		}

		clean, err := sanitizeArchivePath(entry.Name)
		if err != nil {
			return err
		}
		if clean == "" {
			continue
		}

		target, err := safeDestPath(destDir, clean)
		if err != nil {
			return err
		}
		if err := ensureNoSymlinkAncestors(destDir, target); err != nil {
			return err
		}

		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("mkdir %s: %w", clean, err)
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("mkdir parent for %s: %w", clean, err)
		}

		perm := os.FileMode(0o644)
		if mode&0o111 != 0 {
			perm = 0o755
		}

		rc, err := entry.Open()
		if err != nil {
			return fmt.Errorf("open zip entry %q: %w", entry.Name, err)
		}
		written, copyErr := writeRegularFileBounded(target, rc, MaxExtractedFileBytes, MaxTotalExtractedBytes-totalWritten, perm)
		_ = rc.Close()
		if copyErr != nil {
			return fmt.Errorf("extract %q: %w", entry.Name, copyErr)
		}
		totalWritten += written
	}
	return nil
}

// ExtractSourceTarGzStrict extracts a GitHub repository tarball into destDir with strict
// traversal, symlink, and bomb protection. It returns the root directory containing the
// repository files (automatically unwrapping a single top-level directory like repo-main/).
func ExtractSourceTarGzStrict(tarGzPath, destDir string) (string, error) {
	f, err := os.Open(tarGzPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return "", fmt.Errorf("open gzip tarball: %w", err)
	}
	defer gzr.Close()

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", fmt.Errorf("create extract directory: %w", err)
	}

	var totalWritten int64
	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("read source tarball: %w", err)
		}

		switch hdr.Typeflag {
		case tar.TypeXHeader, tar.TypeXGlobalHeader, tar.TypeGNULongName, tar.TypeGNULongLink:
			continue
		case tar.TypeSymlink, tar.TypeLink:
			return "", fmt.Errorf("disallowed link in source tarball: %q", hdr.Name)
		case tar.TypeChar, tar.TypeBlock, tar.TypeFifo:
			return "", fmt.Errorf("disallowed device/fifo in source tarball: %q", hdr.Name)
		case tar.TypeDir:
			clean, err := sanitizeArchivePath(hdr.Name)
			if err != nil {
				return "", err
			}
			if clean == "" {
				continue
			}
			target, err := safeDestPath(destDir, clean)
			if err != nil {
				return "", err
			}
			if err := ensureNoSymlinkAncestors(destDir, target); err != nil {
				return "", err
			}
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "", err
			}
		case tar.TypeReg, tar.TypeRegA:
			clean, err := sanitizeArchivePath(hdr.Name)
			if err != nil {
				return "", err
			}
			if clean == "" {
				continue
			}
			target, err := safeDestPath(destDir, clean)
			if err != nil {
				return "", err
			}
			if err := ensureNoSymlinkAncestors(destDir, target); err != nil {
				return "", err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return "", err
			}
			perm := os.FileMode(0o644)
			if hdr.Mode&0o111 != 0 {
				perm = 0o755
			}
			written, copyErr := writeRegularFileBounded(target, tr, MaxExtractedFileBytes, MaxTotalExtractedBytes-totalWritten, perm)
			if copyErr != nil {
				return "", fmt.Errorf("extract %q: %w", hdr.Name, copyErr)
			}
			totalWritten += written
		default:
			return "", fmt.Errorf("unsupported tar entry type %q for %q", hdr.Typeflag, hdr.Name)
		}
	}

	// If plugin.json or go.mod is at destDir root, return destDir directly.
	if fileExistsRegular(filepath.Join(destDir, "plugin.json")) || fileExistsRegular(filepath.Join(destDir, "go.mod")) {
		return destDir, nil
	}

	// Otherwise unwrap GitHub's single top-level archive folder (e.g. antigravity-hud-main/).
	entries, err := os.ReadDir(destDir)
	if err != nil {
		return "", err
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(destDir, e.Name()))
		}
	}
	if len(dirs) == 1 {
		return dirs[0], nil
	}
	return destDir, nil
}

// ReadPluginJSONFromTarGz reads plugin.json from a source .tar.gz archive in memory without extracting to disk.
func ReadPluginJSONFromTarGz(tarGzPath string) ([]byte, error) {
	f, err := os.Open(tarGzPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		clean, err := sanitizeArchivePath(hdr.Name)
		if err != nil {
			continue
		}
		// Match root plugin.json or <topdir>/plugin.json.
		if clean == "plugin.json" || (strings.Count(clean, "/") == 1 && path.Base(clean) == "plugin.json") {
			raw, rErr := io.ReadAll(io.LimitReader(tr, MaxChecksumBytes+1))
			if rErr != nil {
				return nil, rErr
			}
			if int64(len(raw)) > MaxChecksumBytes {
				return nil, errors.New("plugin.json in tarball exceeds size limit")
			}
			return raw, nil
		}
	}
	return nil, os.ErrNotExist
}

// AtomicReplaceFile atomically copies srcPath to dstPath with the specified permissions.
func AtomicReplaceFile(srcPath, dstPath string, perm os.FileMode) error {
	if perm == 0 {
		perm = 0o755
	}
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()
	return writeStreamAtomic(dstPath, src, MaxExtractedFileBytes, perm)
}

func writeStreamAtomic(dstPath string, r io.Reader, maxBytes int64, perm os.FileMode) error {
	dir := filepath.Dir(dstPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".antigravity-hud-tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	n, err := io.Copy(tmp, io.LimitReader(r, maxBytes+1))
	if err != nil {
		_ = tmp.Close()
		return err
	}
	if n > maxBytes {
		_ = tmp.Close()
		return fmt.Errorf("file exceeds %d byte limit", maxBytes)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	if err := renameFileAtomic(tmpPath, dstPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func renameFileAtomic(tmpPath, dstPath string) error {
	if err := os.Rename(tmpPath, dstPath); err == nil {
		return nil
	} else if runtime.GOOS != "windows" {
		return err
	}

	// Windows fallback when replacing a currently running executable.
	oldPath := dstPath + ".old"
	_ = os.Remove(oldPath)
	if _, statErr := os.Stat(dstPath); statErr == nil {
		if err := os.Rename(dstPath, oldPath); err != nil {
			return err
		}
		if err := os.Rename(tmpPath, dstPath); err != nil {
			_ = os.Rename(oldPath, dstPath)
			return err
		}
		_ = os.Remove(oldPath)
		return nil
	}
	return os.Rename(tmpPath, dstPath)
}

func writeRegularFileBounded(target string, r io.Reader, maxSingle, maxRemaining int64, perm os.FileMode) (int64, error) {
	if maxRemaining <= 0 {
		return 0, fmt.Errorf("extracted archive exceeds total %d byte safety limit", MaxTotalExtractedBytes)
	}
	limit := maxSingle
	if maxRemaining < limit {
		limit = maxRemaining
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, io.LimitReader(r, limit+1))
	if err != nil {
		_ = f.Close()
		return 0, err
	}
	if n > limit {
		_ = f.Close()
		_ = os.Remove(target)
		return 0, fmt.Errorf("extracted content exceeds safety size limit")
	}
	if err := f.Chmod(perm); err != nil {
		_ = f.Close()
		return 0, err
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	return n, nil
}

// CopyDirTree recursively copies regular files and directories from srcDir to dstDir,
// skipping .git and .DS_Store and rejecting symlinks.
func CopyDirTree(srcDir, dstDir string) error {
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	return filepath.WalkDir(srcDir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		base := d.Name()
		if base == ".git" || base == ".DS_Store" || strings.HasPrefix(base, ".antigravity-hud-") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("disallowed symlink while staging %q", rel)
		}

		target := filepath.Join(dstDir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		perm := os.FileMode(0o644)
		if info.Mode()&0o111 != 0 {
			perm = 0o755
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		_, copyErr := writeRegularFileBounded(target, in, MaxExtractedFileBytes, MaxTotalExtractedBytes, perm)
		_ = in.Close()
		return copyErr
	})
}

// AtomicSwapDir atomically replaces targetDir with sibling stageDir, keeping a sibling backup
// and rolling back if promoting stageDir into targetDir fails.
func AtomicSwapDir(stageDir, targetDir string) error {
	stageClean := filepath.Clean(stageDir)
	targetClean := filepath.Clean(targetDir)
	if filepath.Dir(stageClean) != filepath.Dir(targetClean) {
		return fmt.Errorf("stage directory %s and target %s must share parent directory", stageClean, targetClean)
	}
	if info, err := os.Stat(stageClean); err != nil || !info.IsDir() {
		return fmt.Errorf("stage directory %s is not a valid directory", stageClean)
	}

	parent := filepath.Dir(targetClean)
	backupDir := filepath.Join(parent, fmt.Sprintf(".%s.backup-%d-%d", filepath.Base(targetClean), os.Getpid(), time.Now().UnixNano()))

	hadTarget := false
	if _, err := os.Lstat(targetClean); err == nil {
		hadTarget = true
		if err := renameDirFunc(targetClean, backupDir); err != nil {
			return fmt.Errorf("backup existing directory %s: %w", targetClean, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect target directory %s: %w", targetClean, err)
	}

	if err := renameDirFunc(stageClean, targetClean); err != nil {
		if hadTarget {
			if rbErr := renameDirFunc(backupDir, targetClean); rbErr != nil {
				return fmt.Errorf("promote staged directory failed (%v) AND rollback failed (%v); backup remains at %s", err, rbErr, backupDir)
			}
			return fmt.Errorf("promote staged directory failed (rolled back cleanly): %w", err)
		}
		return fmt.Errorf("promote staged directory: %w", err)
	}

	if hadTarget {
		_ = os.RemoveAll(backupDir)
	}
	return nil
}

func fileExistsRegular(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}
