package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// MaxJSONFileBytes caps ReadJSONSafe reads at 16 MiB so corrupt files cannot exhaust memory.
const MaxJSONFileBytes = 16 << 20

// WriteBytesAtomic writes data to path atomically via a temp file in the same
// directory followed by chmod + rename, guaranteeing readers never observe torn writes.
func WriteBytesAtomic(path string, data []byte, perm os.FileMode) error {
	if path == "" {
		return errors.New("core: empty target path")
	}
	if perm == 0 {
		perm = 0o600
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".agy-hud-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// WriteJSONAtomic marshals v as indented UTF-8 JSON (mode 0600) and writes it atomically to path.
func WriteJSONAtomic(path string, v any) error {
	buf, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	buf = append(buf, '\n')
	return WriteBytesAtomic(path, buf, 0o600)
}

// WriteJSONCompactAtomic marshals v as compact single-line JSON (mode 0600) and writes
// it atomically to path — ideal for hot-loop render/telemetry caches (<0.1ms).
func WriteJSONCompactAtomic(path string, v any) error {
	buf, err := json.Marshal(v)
	if err != nil {
		return err
	}
	buf = append(buf, '\n')
	return WriteBytesAtomic(path, buf, 0o600)
}

// AppendJSONL appends a single compact JSON line to path (creating parent dirs and file at 0600).
func AppendJSONL(path string, v any) error {
	if path == "" {
		return errors.New("core: empty target path")
	}
	line, err := json.Marshal(v)
	if err != nil {
		return err
	}
	line = append(line, '\n')

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(line)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

// ReadJSONSafe reads a JSON file bounded to MaxJSONFileBytes (stripping any UTF-8 BOM)
// and unmarshals it into dst. Callers may inspect errors.Is(err, os.ErrNotExist) or
// errors.Is(err, os.ErrPermission) for sandbox/first-run fallbacks.
func ReadJSONSafe(path string, dst any) error {
	if path == "" {
		return os.ErrNotExist
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, MaxJSONFileBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > MaxJSONFileBytes {
		return errors.New("core: JSON file exceeds 16 MiB safety limit")
	}
	trimmed := bytes.TrimSpace(raw)
	trimmed = bytes.TrimPrefix(trimmed, []byte{0xEF, 0xBB, 0xBF})
	if len(trimmed) == 0 {
		return io.EOF
	}
	return json.Unmarshal(trimmed, dst)
}

// ReadJSONOptional reads path into T, returning (fallback, false) on missing file,
// permission denial, or malformed JSON without ever panicking.
func ReadJSONOptional[T any](path string, fallback T) (T, bool) {
	var out T
	if err := ReadJSONSafe(path, &out); err != nil {
		return fallback, false
	}
	return out, true
}
