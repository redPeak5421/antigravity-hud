package updater

import (
	"archive/tar"; "archive/zip"; "bytes"; "cmp"; "compress/gzip"; "context"; "crypto/sha256"; "crypto/subtle"; "encoding/hex"; "encoding/json"; "errors"; "fmt"; "io"; "net/url"; "os"; "os/exec"; "path"; "path/filepath"; "runtime"; "strconv"; "strings"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"
)

const (
	DefaultRepo, DefaultGitHubAPIBase, DefaultGitHubWebBase, DefaultGitHubRawBase                           = "redpeak5421/antigravity-hud", "https://api.github.com", "https://github.com", "https://raw.githubusercontent.com"
	PluginArchiveName, ChecksumsFilename                                                                    = "antigravity-hud-plugin.zip", "checksums.txt"
	MaxArchiveBytes, MaxExtractedFileBytes, MaxTotalExtractedBytes, MaxChecksumBytes, maxAPIBodyBytes int64 = 128 << 20, 128 << 20, 256 << 20, 1 << 20, 4 << 20
)

var renameDirFunc, PostUpdateSync, lookPathFn = os.Rename, func(string) {}, exec.LookPath

type SemVer struct{ Major, Minor, Patch int; Prerelease, Build string }
type FetchRequest struct{ URL, DestPath string; Headers map[string]string; FollowRedirects bool; MaxBytes int64 }
type FetchResponse struct{ StatusCode int; Location string; Body []byte }
type Fetcher func(ctx context.Context, req FetchRequest) (*FetchResponse, error)
type Options struct{ Repo, Version, GitHubAPIBase, GitHubWebBase, GitHubRawBase, ReleaseBaseURL, MainTarballURL, GOOS, GOARCH, ExecutablePath, AgyPath, CachePath string; CheckOnly, Main, Force, DisableAgyCLI bool; Fetcher Fetcher; OnUpdated func(*Result) }
type Result struct {
	Repo string `json:"repo"`; Source string `json:"source"`; Method string `json:"method"`; CheckOnly bool `json:"check_only"`
	CurrentVersion string `json:"current_version"`; PluginVersion string `json:"plugin_version,omitempty"`; TargetVersion string `json:"target_version,omitempty"`; LatestVersion string `json:"latest_version,omitempty"`
	Tag string `json:"tag,omitempty"`; ReleaseURL string `json:"release_url,omitempty"`; UpdateAvailable bool `json:"update_available"`; Updated bool `json:"updated"`; UpToDate bool `json:"up_to_date"`
	NoReleasesYet bool `json:"no_releases_yet,omitempty"`; FallbackToMain bool `json:"fallback_to_main,omitempty"`; RateLimitFallback bool `json:"rate_limit_fallback,omitempty"`; SHA256Verified bool `json:"sha256_verified,omitempty"`
	BinaryArchive string `json:"binary_archive,omitempty"`; BinarySHA256 string `json:"binary_sha256,omitempty"`; PluginArchive string `json:"plugin_archive,omitempty"`; PluginSHA256 string `json:"plugin_sha256,omitempty"`
	PluginDir string `json:"plugin_dir,omitempty"`; PluginUpdated bool `json:"plugin_updated,omitempty"`; BinaryPath string `json:"binary_path,omitempty"`; BinaryUpdated bool `json:"binary_updated,omitempty"`
	StandaloneBinaryPath string `json:"standalone_binary_path,omitempty"`; CachedBinaryPath string `json:"cached_binary_path,omitempty"`; CachePath string `json:"cache_path,omitempty"`; CheckedAt string `json:"checked_at"`; Message string `json:"message"`
}
type UpdateCheckCache struct {
	CheckedAt time.Time `json:"checked_at"`; Repo string `json:"repo"`; Source string `json:"source"`; CurrentVersion string `json:"current_version"`
	PluginVersion string `json:"plugin_version,omitempty"`; LatestVersion string `json:"latest_version,omitempty"`; ReleaseURL string `json:"release_url,omitempty"`
	UpdateAvailable bool `json:"update_available"`; NoReleasesYet bool `json:"no_releases_yet,omitempty"`
}
type githubRelease struct{ TagName string `json:"tag_name"`; HTMLURL string `json:"html_url"`; Assets []struct{ Name string `json:"name"`; BrowserDownloadURL string `json:"browser_download_url"` } `json:"assets"` }
type pluginManifest struct{ Name, Version string }

func NormalizeVersion(raw string) string { s := strings.TrimSpace(raw); if len(s) > 1 && (s[0] == 'v' || s[0] == 'V') { return s[1:] }; return s }
func allDigits(s string) bool { for i := 0; i < len(s); i++ { if s[i] < '0' || s[i] > '9' { return false } }; return s != "" }
func validIDs(s string, noZ bool) bool {
	if s == "" { return false }; for _, p := range strings.Split(s, ".") {
		if p == "" || (noZ && allDigits(p) && len(p) > 1 && p[0] == '0') { return false }
		for i := 0; i < len(p); i++ { c := p[i]; if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '-') { return false } }
	}; return true
}
func ParseSemVer(raw string) (v SemVer, err error) {
	s := NormalizeVersion(raw); if s == "" { return v, errors.New("empty version") }; var has bool
	if s, v.Build, has = strings.Cut(s, "+"); has && !validIDs(v.Build, false) { return v, fmt.Errorf("invalid build %q", raw) }
	if s, v.Prerelease, has = strings.Cut(s, "-"); has && !validIDs(v.Prerelease, true) { return v, fmt.Errorf("invalid pre %q", raw) }
	ps := strings.Split(s, "."); if len(ps) != 3 { return v, fmt.Errorf("invalid semver %q", raw) }
	for i, ptr := range [3]*int{&v.Major, &v.Minor, &v.Patch} { n, e := strconv.Atoi(ps[i]); if ps[i] == "" || (len(ps[i]) > 1 && ps[i][0] == '0') || !allDigits(ps[i]) || e != nil || n < 0 { return v, fmt.Errorf("invalid semver %q", raw) }; *ptr = n }
	return v, nil
}
func (v SemVer) String() string { s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch); if v.Prerelease != "" { s += "-" + v.Prerelease }; if v.Build != "" { s += "+" + v.Build }; return s }
func CompareSemVer(a, b SemVer) int {
	if c := cmp.Or(cmp.Compare(a.Major, b.Major), cmp.Compare(a.Minor, b.Minor), cmp.Compare(a.Patch, b.Patch)); c != 0 { return c }
	if a.Prerelease == b.Prerelease { return 0 }; if a.Prerelease == "" { return 1 }; if b.Prerelease == "" { return -1 }
	ap, bp := strings.Split(a.Prerelease, "."), strings.Split(b.Prerelease, ".")
	for i := 0; i < min(len(ap), len(bp)); i++ {
		if ap[i] == bp[i] { continue }; an, bn := allDigits(ap[i]), allDigits(bp[i])
		if an && bn { if au, ea := strconv.ParseUint(ap[i], 10, 64); ea == nil { if bu, eb := strconv.ParseUint(bp[i], 10, 64); eb == nil { return cmp.Compare(au, bu) } }; return cmp.Or(cmp.Compare(len(ap[i]), len(bp[i])), strings.Compare(ap[i], bp[i])) }
		if an != bn { if an { return -1 }; return 1 }; return strings.Compare(ap[i], bp[i])
	}
	return cmp.Compare(len(ap), len(bp))
}
func CompareVersionStrings(a, b string) (int, error) { va, e := ParseSemVer(a); if e != nil { return 0, e }; vb, e := ParseSemVer(b); if e != nil { return 0, e }; return CompareSemVer(va, vb), nil }
func NeedsUpdate(binVer, plugVer, targetVer string) (needs, binOut, plugOut bool, err error) {
	tv, err := ParseSemVer(targetVer); if err != nil { return false, false, false, err }; bv, err := ParseSemVer(binVer); if err != nil { return false, false, false, err }
	binOut = CompareSemVer(bv, tv) < 0; if strings.TrimSpace(plugVer) != "" { if pv, e := ParseSemVer(plugVer); e != nil || CompareSemVer(pv, tv) < 0 { plugOut = true } }; return binOut || plugOut, binOut, plugOut, nil
}
func EffectiveInstalledVersion(binVer, plugVer string) string { nb, np := NormalizeVersion(binVer), NormalizeVersion(plugVer); if vb, ea := ParseSemVer(nb); ea == nil && np != "" { if vp, eb := ParseSemVer(np); eb == nil && CompareSemVer(vp, vb) < 0 { return vp.String() }; return vb.String() }; return nb }
func isHex64(s string) bool { if len(s) != 64 { return false }; for i := 0; i < 64; i++ { if !((s[i] >= '0' && s[i] <= '9') || (s[i] >= 'a' && s[i] <= 'f')) { return false } }; return true }
func ParseChecksums(raw []byte) (map[string]string, error) {
	if int64(len(raw)) > MaxChecksumBytes { return nil, errors.New("checksums too large") }; out := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if ln := strings.TrimSpace(strings.TrimSuffix(line, "\r")); ln != "" && ln[0] != '#' {
			if f := strings.Fields(ln); len(f) >= 2 && isHex64(strings.ToLower(f[0])) {
				if n := path.Clean(strings.ReplaceAll(strings.TrimPrefix(strings.TrimPrefix(f[1], "*"), "./"), "\\", "/")); n != "" && n != "." && !strings.HasPrefix(n, "../") { out[n] = strings.ToLower(f[0]) }
			}
		}
	}
	if len(out) == 0 { return nil, errors.New("checksums.txt has no valid SHA-256 entries") }; return out, nil
}
func ComputeFileSHA256(p string) (string, error) { f, e := os.Open(p); if e != nil { return "", e }; defer f.Close(); h := sha256.New(); if _, e = io.Copy(h, f); e != nil { return "", e }; return hex.EncodeToString(h.Sum(nil)), nil }
func VerifyFileSHA256(p, exp string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(exp)); if !isHex64(e) { return "", fmt.Errorf("invalid SHA-256 %q", exp) }
	a, err := ComputeFileSHA256(p); if err != nil { return "", err }; if subtle.ConstantTimeCompare([]byte(a), []byte(e)) != 1 { return a, fmt.Errorf("SHA-256 mismatch: expected %s, got %s", e, a) }; return a, nil
}
func safeArcPath(root, raw string) (string, string, error) {
	n := strings.ReplaceAll(raw, "\\", "/")
	if raw == "" || strings.ContainsRune(raw, 0) || strings.HasPrefix(n, "/") || (len(n) >= 2 && n[1] == ':' && ((n[0] >= 'a' && n[0] <= 'z') || (n[0] >= 'A' && n[0] <= 'Z'))) { return "", "", fmt.Errorf("invalid path %q", raw) }
	for _, seg := range strings.Split(n, "/") { if seg == ".." { return "", "", fmt.Errorf("traversal %q", raw) } }
	c := path.Clean(n); if c == "." || c == "" { return "", "", nil }; if c == ".." || strings.HasPrefix(c, "../") || strings.HasPrefix(c, "/") { return "", "", fmt.Errorf("escape %q", raw) }; if root == "" { return c, "", nil }
	cr := filepath.Clean(root); t := filepath.Join(cr, filepath.FromSlash(c)); rel, err := filepath.Rel(cr, t); if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) { return "", "", fmt.Errorf("escape dest %q", raw) }
	for cur, ps := cr, strings.Split(rel, string(os.PathSeparator)); len(ps) > 0; ps = ps[1:] { if ps[0] != "" && ps[0] != "." { cur = filepath.Join(cur, ps[0]); if info, e := os.Lstat(cur); e == nil && info.Mode()&os.ModeSymlink != 0 { return "", "", fmt.Errorf("symlink %s", cur) } } }
	return c, t, nil
}
func extractArchive(arcPath, dest, wantBin string, isZip, wantJSON bool) ([]byte, error) {
	var total int64; var found bool; var jsonOut []byte
	handle := func(name string, isDir bool, perm os.FileMode, size int64, open func() (io.ReadCloser, error)) (bool, error) {
		root := ""; if wantBin == "" && !wantJSON { root = dest }; c, t, err := safeArcPath(root, name); if err != nil || c == "" { return false, err }
		if wantJSON {
			if isDir || (c != "plugin.json" && !(strings.Count(c, "/") == 1 && path.Base(c) == "plugin.json")) { return false, nil }
			rc, err := open(); if err != nil { return true, err }; defer rc.Close(); raw, re := io.ReadAll(io.LimitReader(rc, MaxChecksumBytes+1)); if re != nil || int64(len(raw)) > MaxChecksumBytes { return true, cmp.Or(re, errors.New("too large")) }; jsonOut = raw; return true, nil
		}
		if wantBin != "" {
			if isDir || (c != wantBin && path.Base(c) != wantBin) { return false, nil }; if size > MaxExtractedFileBytes { return true, errors.New("too large") }
			rc, err := open(); if err != nil { return true, err }; defer rc.Close(); found = true; _, err = writeBounded(dest, rc, MaxExtractedFileBytes, 0o755, true); return true, err
		}
		if isDir { return false, os.MkdirAll(t, 0o755) }
		rc, err := open(); if err != nil { return true, err }; defer rc.Close(); n, err := writeBounded(t, rc, min(MaxExtractedFileBytes, MaxTotalExtractedBytes-total), perm, false); total += n; return false, err
	}
	if wantBin == "" && !wantJSON { if err := os.MkdirAll(dest, 0o755); err != nil { return nil, err } }
	if isZip {
		zr, err := zip.OpenReader(arcPath); if err != nil { return nil, err }; defer zr.Close()
		for _, e := range zr.File {
			m := e.Mode(); if m&(os.ModeSymlink|os.ModeDevice|os.ModeCharDevice|os.ModeNamedPipe|os.ModeSocket) != 0 { return nil, fmt.Errorf("disallowed zip entry %q", e.Name) }
			perm := os.FileMode(0o644); if m&0o111 != 0 { perm = 0o755 }; if stop, err := handle(e.Name, e.FileInfo().IsDir(), perm, int64(e.UncompressedSize64), e.Open); err != nil || stop { if err != nil { return nil, err }; break }
		}
	} else {
		f, err := os.Open(arcPath); if err != nil { return nil, err }; defer f.Close(); gz, err := gzip.NewReader(f); if err != nil { return nil, err }; defer gz.Close()
		for tr := tar.NewReader(gz); ; {
			h, err := tr.Next(); if errors.Is(err, io.EOF) { break }; if err != nil { return nil, err }
			switch h.Typeflag {
			case tar.TypeXHeader, tar.TypeXGlobalHeader, tar.TypeGNULongName, tar.TypeGNULongLink: continue
			case tar.TypeDir, tar.TypeReg, tar.TypeRegA:
				perm := os.FileMode(0o644); if h.Mode&0o111 != 0 { perm = 0o755 }
				if stop, err := handle(h.Name, h.Typeflag == tar.TypeDir, perm, h.Size, func() (io.ReadCloser, error) { return io.NopCloser(tr), nil }); err != nil { return nil, err } else if stop { goto done }
			default: return nil, fmt.Errorf("disallowed tar entry %q", h.Name)
			}
		}
	}
done:
	if wantBin != "" && !found { return nil, fmt.Errorf("binary %q not found", wantBin) }; if wantJSON && jsonOut == nil { return nil, os.ErrNotExist }; return jsonOut, nil
}
func ExtractBinaryFromTarGz(arc, dst, bin string) error { _, err := extractArchive(arc, dst, bin, false, false); return err }
func ExtractBinaryFromZip(arc, dst, bin string) error   { _, err := extractArchive(arc, dst, bin, true, false); return err }
func ExtractZipStrict(zp, destDir string) error         { _, err := extractArchive(zp, destDir, "", true, false); return err }
func ReadPluginJSONFromTarGz(tp string) ([]byte, error) { return extractArchive(tp, "", "", false, true) }
func ExtractSourceTarGzStrict(tp, destDir string) (string, error) {
	if _, err := extractArchive(tp, destDir, "", false, false); err != nil { return "", err }
	if isReg(filepath.Join(destDir, "plugin.json")) || isReg(filepath.Join(destDir, "go.mod")) { return destDir, nil }
	es, _ := os.ReadDir(destDir); var dirs []string; for _, e := range es { if e.IsDir() { dirs = append(dirs, filepath.Join(destDir, e.Name())) } }; if len(dirs) == 1 { return dirs[0], nil }; return destDir, nil
}
func AtomicReplaceFile(src, dst string, perm os.FileMode) error { if perm == 0 { perm = 0o755 }; f, e := os.Open(src); if e != nil { return e }; defer f.Close(); _, e = writeBounded(dst, f, MaxExtractedFileBytes, perm, true); return e }
func writeBounded(dst string, r io.Reader, lim int64, perm os.FileMode, atomic bool) (int64, error) {
	if lim <= 0 { return 0, errors.New("size limit exceeded") }; if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil { return 0, err }
	var f *os.File; var err error; tp := dst; if atomic { if f, err = os.CreateTemp(filepath.Dir(dst), ".agy-*"); err == nil { tp = f.Name() } } else { f, err = os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm) }
	if err != nil { return 0, err }; ok := false; defer func() { if !ok { _ = os.Remove(tp) } }(); n, err := io.Copy(f, io.LimitReader(r, lim+1))
	if err != nil || n > lim || f.Chmod(perm) != nil || (atomic && f.Sync() != nil) || f.Close() != nil { _ = f.Close(); return 0, cmp.Or(err, errors.New("write/limit error")) }
	if atomic { if err = os.Rename(tp, dst); err != nil { if runtime.GOOS != "windows" { return 0, err }; old := dst + ".old"; _ = os.Remove(old); if _, se := os.Stat(dst); se == nil { if err = os.Rename(dst, old); err != nil { return 0, err }; if err = os.Rename(tp, dst); err != nil { _ = os.Rename(old, dst); return 0, err }; _ = os.Remove(old) } else if err = os.Rename(tp, dst); err != nil { return 0, err } } }
	ok = true; return n, nil
}
func CopyDirTree(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil { return err }
	return filepath.WalkDir(src, func(p string, d os.DirEntry, we error) error {
		if we != nil { return we }; rel, err := filepath.Rel(src, p); if err != nil || rel == "." { return err }
		if b := d.Name(); b == ".git" || b == ".DS_Store" || strings.HasPrefix(b, ".antigravity-hud-") { if d.IsDir() { return filepath.SkipDir }; return nil }
		if d.Type()&os.ModeSymlink != 0 { return fmt.Errorf("disallowed symlink %q", rel) }; t := filepath.Join(dst, rel); if d.IsDir() { return os.MkdirAll(t, 0o755) }
		info, err := d.Info(); if err != nil || !info.Mode().IsRegular() { return err }; perm := os.FileMode(0o644); if info.Mode()&0o111 != 0 { perm = 0o755 }
		in, err := os.Open(p); if err != nil { return err }; defer in.Close(); _, err = writeBounded(t, in, MaxExtractedFileBytes, perm, false); return err
	})
}
func AtomicSwapDir(stage, target string) error {
	sc, tc := filepath.Clean(stage), filepath.Clean(target); if filepath.Dir(sc) != filepath.Dir(tc) { return errors.New("stage and target must share parent") }; if i, err := os.Stat(sc); err != nil || !i.IsDir() { return fmt.Errorf("invalid stage %s", sc) }
	bak := filepath.Join(filepath.Dir(tc), fmt.Sprintf(".%s.bak-%d-%d", filepath.Base(tc), os.Getpid(), time.Now().UnixNano())); had := false
	if _, err := os.Lstat(tc); err == nil { had = true; if err := renameDirFunc(tc, bak); err != nil { return err } } else if !errors.Is(err, os.ErrNotExist) { return err }
	if err := renameDirFunc(sc, tc); err != nil { if had { _ = renameDirFunc(bak, tc) }; return fmt.Errorf("promote failed (rolled back): %w", err) }; if had { _ = os.RemoveAll(bak) }; return nil
}
func syncDirInPlace(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil { return err }
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, we error) error {
		if we != nil { return we }; rel, err := filepath.Rel(src, p); if err != nil || rel == "." { return err }
		if d.Type()&os.ModeSymlink != 0 { return fmt.Errorf("disallowed symlink %q", rel) }
		t := filepath.Join(dst, rel); if d.IsDir() { return os.MkdirAll(t, 0o755) }
		info, err := d.Info(); if err != nil || !info.Mode().IsRegular() { return err }
		perm := os.FileMode(0o644); if info.Mode()&0o111 != 0 { perm = 0o755 }
		return AtomicReplaceFile(p, t, perm)
	})
	if err != nil { return err }
	if legacy := filepath.Join(dst, "bin", core.PluginName+".exe"); isReg(legacy) {
		if os.Remove(legacy) != nil {
			old := legacy + ".old"; _ = os.Remove(old); if os.Rename(legacy, old) == nil { _ = os.Remove(old) }
		}
	}
	return nil
}
func ReadUpdateCheckCache(paths ...string) (*UpdateCheckCache, error) { p := core.UpdateCheckCachePath(); if len(paths) > 0 && strings.TrimSpace(paths[0]) != "" { p = paths[0] }; var c UpdateCheckCache; if err := core.ReadJSONSafe(p, &c); err != nil { return nil, err }; return &c, nil }
func WriteUpdateCheckCache(p string, c UpdateCheckCache) error { if strings.TrimSpace(p) == "" { p = core.UpdateCheckCachePath() }; return core.WriteJSONAtomic(p, c) }
func ValidateRepo(repo string) (string, error) {
	r := strings.TrimSpace(repo); ps := strings.Split(r, "/"); if len(ps) != 2 || ps[0] == "" || ps[1] == "" { return "", fmt.Errorf("invalid repository %q", repo) }
	for _, p := range ps { if p == "." || p == ".." || strings.Contains(p, "..") { return "", fmt.Errorf("invalid repository %q", repo) }; for i := 0; i < len(p); i++ { c := p[i]; if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.') { return "", fmt.Errorf("invalid repository %q", repo) } } }
	return r, nil
}
func ResolveRepo(explicit string) (string, error) { return ValidateRepo(firstNE(explicit, os.Getenv("AGY_HUD_REPO"), DefaultRepo)) }
const psFetchScript = `$ProgressPreference='SilentlyContinue';try{[Net.ServicePointManager]::SecurityProtocol=[Net.SecurityProtocolType]::Tls12 -bor 3072}catch{};$h=@{};$ua='';if($env:AGY_FETCH_HDRS){$o=$env:AGY_FETCH_HDRS|ConvertFrom-Json;foreach($p in $o.PSObject.Properties){if($p.Name -ieq 'User-Agent'){$ua=[string]$p.Value}else{$h[$p.Name]=[string]$p.Value}}};$p=@{UseBasicParsing=$true;Uri=$env:AGY_FETCH_URL;Headers=$h;OutFile=$env:AGY_FETCH_OUT;PassThru=$true;MaximumRedirection=0;TimeoutSec=[int]$env:AGY_FETCH_TIMEOUT;ErrorAction='Stop'};if($ua){$p.UserAgent=$ua};$c=0;$l='';try{$r=Invoke-WebRequest @p;$c=[int]$r.StatusCode;try{$l=[string]$r.Headers['Location']}catch{};if(-not $l){try{$l=[string]$r.Headers.Location}catch{}}}catch{$e=$_.Exception.Response;if($null -ne $e){$c=[int]$e.StatusCode;if($e.Headers){try{$l=[string]$e.Headers['Location']}catch{};if(-not $l){try{$l=[string]$e.Headers.Location}catch{}}}}else{[Console]::Error.WriteLine($_.Exception.Message);exit 1}};[Console]::Out.WriteLine("$c` + "`n" + `$l")`
func parseWgetHeaders(raw string) (code int, loc string) {
	for _, ln := range strings.Split(raw, "\n") {
		s := strings.TrimSpace(strings.TrimSuffix(ln, "\r"))
		if strings.HasPrefix(s, "HTTP/") { if f := strings.Fields(s); len(f) >= 2 { if c, e := strconv.Atoi(f[1]); e == nil { code, loc = c, "" } } }
		if len(s) > 9 && strings.EqualFold(s[:9], "location:") { loc = strings.TrimSpace(s[9:]) }
	}; return code, loc
}
func defaultFetch(ctx context.Context, req FetchRequest) (*FetchResponse, error) {
	outP, tmp := req.DestPath, false
	if outP == "" { f, err := os.CreateTemp("", "agy-*"); if err != nil { return nil, err }; outP, tmp = f.Name(), true; _ = f.Close() } else if err := os.MkdirAll(filepath.Dir(outP), 0o755); err != nil { return nil, err }
	defer func() { if tmp { _ = os.Remove(outP) } }()
	mt, rep := "120", strings.NewReplacer("\r", "", "\n", ""); if req.DestPath == "" { mt = "30" }
	parseCL := func(s string) (int, string, error) { ls := strings.Split(strings.TrimRight(s, "\r\n"), "\n"); c, e := strconv.Atoi(strings.TrimSpace(ls[0])); if e != nil { return 0, "", e }; l := ""; if len(ls) > 1 { l = strings.TrimSpace(ls[1]) }; return c, l, nil }
	var code int; var loc string; var err error
	if cb, e := lookPathFn("curl"); e == nil {
		var cfg, out, eb bytes.Buffer; esc := strings.NewReplacer("\r", "", "\n", "", `\`, `\\`, `"`, `\"`)
		for k, v := range req.Headers { cfg.WriteString("header = \"" + esc.Replace(k+": "+v) + "\"\n") }
		cmd := exec.CommandContext(ctx, cb, "-sS", "--connect-timeout", "10", "--max-time", mt, "-K", "-", "-o", outP, "-w", "%{http_code}\n%{redirect_url}", "--", req.URL)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = &cfg, &out, &eb; if err = cmd.Run(); err != nil { return nil, fmt.Errorf("curl %s: %w (%s)", req.URL, err, strings.TrimSpace(eb.String())) }
		if code, loc, err = parseCL(out.String()); err != nil { return nil, err }
	} else if wb, e := lookPathFn("wget"); e == nil {
		args := []string{"-q", "-S", "--tries=1", "--max-redirect=0", "-T", mt, "-O", outP}; for k, v := range req.Headers { args = append(args, "--header="+rep.Replace(k+": "+v)) }; args = append(args, "--", req.URL)
		var eb bytes.Buffer; cmd := exec.CommandContext(ctx, wb, args...); cmd.Stderr = &eb; runErr := cmd.Run()
		if code, loc = parseWgetHeaders(eb.String()); code == 0 { return nil, fmt.Errorf("wget %s: %w (%s)", req.URL, cmp.Or(runErr, errors.New("no HTTP status")), strings.TrimSpace(eb.String())) }
	} else if psb := func() string { for _, n := range []string{"powershell.exe", "pwsh", "powershell"} { if p, e := lookPathFn(n); e == nil { return p } }; return "" }(); psb != "" {
		ch := make(map[string]string, len(req.Headers)); for k, v := range req.Headers { ch[rep.Replace(k)] = rep.Replace(v) }; hb, _ := json.Marshal(ch)
		var out, eb bytes.Buffer; cmd := exec.CommandContext(ctx, psb, "-NoProfile", "-NonInteractive", "-Command", psFetchScript)
		cmd.Env, cmd.Stdout, cmd.Stderr = append(os.Environ(), "AGY_FETCH_URL="+req.URL, "AGY_FETCH_OUT="+outP, "AGY_FETCH_TIMEOUT="+mt, "AGY_FETCH_HDRS="+string(hb)), &out, &eb
		if err = cmd.Run(); err != nil { return nil, fmt.Errorf("powershell fetch %s: %w (%s)", req.URL, err, strings.TrimSpace(eb.String())) }
		if code, loc, err = parseCL(out.String()); err != nil { return nil, err }
	} else { return nil, errors.New("no HTTP client found (need curl, wget, or PowerShell)") }
	if i, se := os.Stat(outP); se == nil && req.MaxBytes > 0 && i.Size() > req.MaxBytes { _ = os.Remove(outP); return nil, errors.New("response exceeds limit") }
	if req.DestPath != "" { if code != 200 { b, _ := os.ReadFile(outP); _ = os.Remove(outP); return &FetchResponse{StatusCode: code, Location: loc, Body: b[:min(len(b), 256)]}, nil }; return &FetchResponse{StatusCode: code, Location: loc}, nil }
	b, rerr := os.ReadFile(outP); if rerr != nil && code != 200 { return &FetchResponse{StatusCode: code, Location: loc}, nil }; return &FetchResponse{StatusCode: code, Location: loc, Body: b}, rerr
}

func Run(ctx context.Context, opts Options) (*Result, error) {
	if ctx == nil { ctx = context.Background() }; if opts.Main && strings.TrimSpace(opts.Version) != "" { return nil, errors.New("cannot combine --main with --version") }
	repo, err := ResolveRepo(opts.Repo); if err != nil { return nil, err }
	api, web, raw := strings.TrimRight(firstNE(opts.GitHubAPIBase, os.Getenv("AGY_HUD_GITHUB_API_URL"), DefaultGitHubAPIBase), "/"), strings.TrimRight(firstNE(opts.GitHubWebBase, DefaultGitHubWebBase), "/"), strings.TrimRight(firstNE(opts.GitHubRawBase, DefaultGitHubRawBase), "/")
	relBase, mainTB := strings.TrimRight(firstNE(opts.ReleaseBaseURL, os.Getenv("AGY_HUD_RELEASE_BASE_URL")), "/"), firstNE(opts.MainTarballURL, os.Getenv("AGY_HUD_MAIN_TARBALL_URL"))
	goos, goarch, plugDir, curVer, cachePath, tok := firstNE(opts.GOOS, runtime.GOOS), firstNE(opts.GOARCH, runtime.GOARCH), core.PluginInstallDir(), NormalizeVersion(core.Version), firstNE(opts.CachePath, core.UpdateCheckCachePath()), firstNE(os.Getenv("GITHUB_TOKEN"), os.Getenv("GH_TOKEN"))
	authHosts := map[string]struct{}{"api.github.com": {}, "github.com": {}, "raw.githubusercontent.com": {}, "uploads.github.com": {}, "objects.githubusercontent.com": {}}
	for _, r := range []string{api, web, raw, relBase, mainTB} { if u, e := url.Parse(r); e == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") { authHosts[strings.ToLower(u.Host)] = struct{}{} } }
	plugExists, plugVer := false, ""; if i, e := os.Stat(plugDir); e == nil && i.IsDir() { plugExists, plugVer = true, readManifestVer(filepath.Join(plugDir, "plugin.json")) }
	now := time.Now().UTC(); res := &Result{Repo: repo, Source: "release", CheckOnly: opts.CheckOnly, CurrentVersion: curVer, PluginVersion: plugVer, CheckedAt: now.Format(time.RFC3339)}; if plugExists { res.PluginDir = plugDir }
	fetch := func(rawURL string, isAPI, follow bool, maxB int64, dest string) (*FetchResponse, error) {
		for cur, hop := rawURL, 0; hop <= 10; hop++ {
			u, err := url.Parse(cur); if err != nil { return nil, err }
			if hop == 0 && strings.EqualFold(u.Scheme, "file") {
				p, err := fileURLToPath(u); if err != nil { return nil, err }; info, err := os.Stat(p); if err != nil { if errors.Is(err, os.ErrNotExist) { return &FetchResponse{StatusCode: 404}, nil }; if errors.Is(err, os.ErrPermission) { return &FetchResponse{StatusCode: 403}, nil }; return nil, err }
				if info.IsDir() { return &FetchResponse{StatusCode: 404}, nil }; if maxB > 0 && info.Size() > maxB { return nil, errors.New("file exceeds limit") }
				if dest != "" { in, err := os.Open(p); if err != nil { return nil, err }; defer in.Close(); _, err = writeBounded(dest, in, maxB, 0o600, false); return &FetchResponse{StatusCode: 200}, err }; b, err := os.ReadFile(p); return &FetchResponse{StatusCode: 200, Body: b}, err
			}
			if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") { return nil, fmt.Errorf("unsupported scheme %q", u.Scheme) }
			h := map[string]string{"User-Agent": core.PluginName + "/" + curVer}; if isAPI { h["Accept"], h["X-GitHub-Api-Version"] = "application/vnd.github+json", "2022-11-28" }; if tok != "" { if _, ok := authHosts[strings.ToLower(u.Host)]; ok { h["Authorization"] = "Bearer " + tok } }
			fn := opts.Fetcher; if fn == nil { fn = defaultFetch }; resp, err := fn(ctx, FetchRequest{URL: cur, Headers: h, MaxBytes: maxB, DestPath: dest}); if err != nil { return nil, err }
			if follow && resp.StatusCode >= 300 && resp.StatusCode < 400 && resp.Location != "" { if hop == 10 { return nil, errors.New("too many redirects") }; nxt, pe := u.Parse(resp.Location); if pe != nil { return nil, pe }; cur = nxt.String(); continue }; return resp, nil
		}
		return nil, errors.New("too many redirects")
	}
	fetchOK := func(u string, isAPI bool, maxB int64, dst string) ([]byte, int, error) {
		r, err := fetch(u, isAPI, true, maxB, dst); if err != nil { return nil, 0, err }; if r.StatusCode != 200 { return r.Body, r.StatusCode, fmt.Errorf("HTTP %d from %s", r.StatusCode, u) }
		if dst != "" && len(r.Body) > 0 && !isReg(dst) { _ = os.MkdirAll(filepath.Dir(dst), 0o755); return nil, 200, os.WriteFile(dst, r.Body, 0o600) }; return r.Body, 200, nil
	}
	saveCache := func(cv, pv string) { ua := res.UpdateAvailable; if res.Updated { ua = false }; if WriteUpdateCheckCache(cachePath, UpdateCheckCache{CheckedAt: now, Repo: res.Repo, Source: res.Source, CurrentVersion: cv, PluginVersion: pv, LatestVersion: res.LatestVersion, ReleaseURL: res.ReleaseURL, UpdateAvailable: ua, NoReleasesYet: res.NoReleasesYet}) == nil { res.CachePath = cachePath } }
	finishUpdate := func() { InvalidateSnapshotCaches(); _ = os.Remove(filepath.Join(core.DataDir(), "bin", ".prev-"+core.PluginName)); _ = os.Remove(filepath.Join(core.DataDir(), "bin", ".prev-"+core.PluginName+".exe")); if res.Updated { core.AppendPluginLog("update", res.Message) }; if PostUpdateSync != nil && (res.PluginUpdated || res.BinaryUpdated) { PostUpdateSync(res.BinaryPath) }; if opts.OnUpdated != nil { opts.OnUpdated(res) }; NotifyActiveSessions() }
	standaloneTarget := func() (string, string) {
		exe := strings.TrimSpace(opts.ExecutablePath); if exe == "" { var e error; if exe, e = os.Executable(); e != nil || exe == "" { return "", "no executable" } }
		c := filepath.Clean(exe); if r, e := filepath.EvalSymlinks(c); e == nil && r != "" { c = filepath.Clean(r) }; if !isReg(c) { return "", "missing executable" }
		b := strings.ToLower(filepath.Base(c)); if strings.HasSuffix(b, ".test") || strings.HasSuffix(b, ".test.exe") || strings.Contains(c, string(os.PathSeparator)+"go-build") { return "", "go test binary" }
		if (plugExists && isWithinDir(c, plugDir)) || isWithinDir(c, filepath.Join(core.DataDir(), "bin")) { return "", "" }; if !opts.Force && isInsideGit(c) { return "", fmt.Sprintf("%s is inside a git checkout (pass --force)", c) }; return c, ""
	}
	installArt := func(binPath, tv, bn, standalone string, stageFn func(string) error) error {
		if goos != "windows" && goos == runtime.GOOS && goarch == runtime.GOARCH { c, cancel := context.WithTimeout(ctx, 5*time.Second); defer cancel(); if out, e := exec.CommandContext(c, binPath, "--version").CombinedOutput(); e != nil || strings.TrimSpace(string(out)) == "" { return fmt.Errorf("--version failed: %v", e) } }
		if plugExists {
			stage := filepath.Join(filepath.Dir(plugDir), fmt.Sprintf(".%s.stage-%d", core.PluginName, os.Getpid())); _ = os.RemoveAll(stage); defer os.RemoveAll(stage); if err := stageFn(stage); err != nil { return err }
			raw, err := os.ReadFile(filepath.Join(stage, "plugin.json")); if err != nil { return fmt.Errorf("missing plugin.json: %w", err) }
			var m pluginManifest; if json.Unmarshal(bytes.TrimPrefix(bytes.TrimSpace(raw), []byte{0xEF, 0xBB, 0xBF}), &m) != nil || strings.TrimSpace(m.Name) == "" { return errors.New("invalid plugin.json") }
			if goos == "windows" {
				if dc := filepath.Join(stage, "bin", core.PluginName+".cmd"); !isReg(dc) { if pc := filepath.Join(plugDir, "bin", core.PluginName+".cmd"); isReg(pc) { if err = AtomicReplaceFile(pc, dc, 0o644); err != nil { return err } } }
				_ = os.Remove(filepath.Join(stage, "bin", bn))
				dataBinDir := filepath.Join(core.DataDir(), "bin")
				verBin, liveBin := filepath.Join(dataBinDir, fmt.Sprintf("%s-v%s-%s-%s.exe", core.PluginName, tv, goos, goarch)), filepath.Join(dataBinDir, bn)
				if err = AtomicReplaceFile(binPath, verBin, 0o755); err != nil { return err }
				if err = AtomicReplaceFile(binPath, liveBin, 0o755); err != nil { return err }
				if ms, _ := filepath.Glob(filepath.Join(dataBinDir, fmt.Sprintf("%s-v*-%s-%s*", core.PluginName, goos, goarch))); len(ms) > 0 { for _, x := range ms { if !strings.EqualFold(filepath.Clean(x), filepath.Clean(verBin)) { _ = os.Remove(x) } } }
				if ms, _ := filepath.Glob(filepath.Join(dataBinDir, "*.old*")); len(ms) > 0 { for _, x := range ms { _ = os.Remove(x) } }
				if err = AtomicSwapDir(stage, plugDir); err != nil {
					if runtime.GOOS == "windows" && errors.Is(err, os.ErrPermission) {
						if err = syncDirInPlace(stage, plugDir); err != nil { return err }
					} else { return err }
				}
				res.PluginUpdated, res.BinaryUpdated, res.BinaryPath = true, true, liveBin
			} else {
				if err = AtomicReplaceFile(binPath, filepath.Join(stage, "bin", bn), 0o755); err != nil { return err }
				if err = AtomicSwapDir(stage, plugDir); err != nil { return err }
				if ms, _ := filepath.Glob(filepath.Join(core.DataDir(), "bin", fmt.Sprintf("%s-v*-%s-%s*", core.PluginName, goos, goarch))); len(ms) > 0 { for _, x := range ms { _ = os.Remove(x) } }
				res.PluginUpdated, res.BinaryUpdated, res.BinaryPath = true, true, filepath.Join(plugDir, "bin", bn)
			}
		}
		if standalone != "" {
			if !plugExists { ext := ""; if goos == "windows" { ext = ".exe" }; cached := filepath.Join(core.DataDir(), "bin", fmt.Sprintf("%s-v%s-%s-%s%s", core.PluginName, tv, goos, goarch, ext)); if err := AtomicReplaceFile(binPath, cached, 0o755); err != nil { return err }; res.CachedBinaryPath = cached }
			if err := AtomicReplaceFile(binPath, standalone, 0o755); err != nil { return err }; res.StandaloneBinaryPath, res.BinaryUpdated = standalone, true; if res.BinaryPath == "" { res.BinaryPath = standalone }
		}
		return nil
	}
	doMain := func(noRel bool) (*Result, error) {
		res.Source, res.ReleaseURL = "main", fmt.Sprintf("%s/%s/tree/main", web, repo)
		if opts.CheckOnly {
			res.Method = "check"; mv := ""
			if p, ok := filePathFromURL(mainTB); ok { if b, e := ReadPluginJSONFromTarGz(p); e == nil { mv = parseManifestVer(b) } }
			if mv == "" { if p, ok := filePathFromURL(api); ok && opts.GitHubRawBase == "" { for _, r := range []string{filepath.Join(p, "raw", filepath.FromSlash(repo), "main", "plugin.json"), filepath.Join(p, "plugin.json")} { if mv = readManifestVer(r); mv != "" { break } } } else if b, _, e := fetchOK(fmt.Sprintf("%s/%s/main/plugin.json", raw, repo), false, maxAPIBodyBytes, ""); e == nil { mv = parseManifestVer(b) } else if !noRel { return nil, e } }
			if mv != "" { res.TargetVersion, res.LatestVersion = mv, mv; if n, _, _, ne := NeedsUpdate(curVer, plugVer, mv); ne == nil { res.UpdateAvailable, res.UpToDate = n, !n } }
			res.Message = fmt.Sprintf("main v%s (run 'antigravity-hud update --main')", mv); if noRel { res.Message = fmt.Sprintf("no published releases for %s; run 'antigravity-hud update --main'", repo) }; saveCache(curVer, plugVer); return res, nil
		}
		standalone, skip := standaloneTarget(); if !plugExists && standalone == "" { return nil, fmt.Errorf("cannot update: %s", skip) }; _, apiF := filePathFromURL(api)
		if plugExists && mainTB == "" && !opts.DisableAgyCLI && (opts.AgyPath != "" || (opts.Fetcher == nil && !apiF)) {
			agy := opts.AgyPath; if agy == "" { for _, c := range []string{core.ExpandHome(strings.TrimSpace(os.Getenv("ANTIGRAVITY_AGENTAPI_EXE"))), filepath.Join(core.HomeDir(), ".local", "bin", "agy"), "/opt/homebrew/bin/agy", "/usr/local/bin/agy"} { if c != "" && isReg(c) { agy = c; break } }; if agy == "" { agy, _ = exec.LookPath("agy") } }
			if agy != "" && isReg(agy) {
				pb, prevB := filepath.Join(plugDir, "bin", binName(goos)), filepath.Join(core.DataDir(), "bin", ".prev-"+binName(goos)); staged := isReg(pb) && !isLauncherFile(pb) && AtomicReplaceFile(pb, prevB, 0o755) == nil
				if exec.CommandContext(ctx, agy, "plugin", "install", fmt.Sprintf("%s/%s", web, repo)).Run() == nil {
					if isLauncherFile(pb) { hc, hcancel := context.WithTimeout(ctx, 30*time.Second); _ = exec.CommandContext(hc, pb, "--version").Run(); hcancel() } else if goos == "windows" && !isReg(pb) { if cl := filepath.Join(plugDir, "bin", core.PluginName+".cmd"); isReg(cl) { hc, hcancel := context.WithTimeout(ctx, 30*time.Second); _ = exec.CommandContext(hc, "cmd", "/c", cl, "--version").Run(); hcancel() } }
					tv := firstNE(readManifestVer(filepath.Join(plugDir, "plugin.json")), curVer, "0.10.15"); res.Method, res.TargetVersion, res.LatestVersion, res.PluginUpdated, res.PluginDir, res.Updated, res.Message = "agy-plugin", tv, tv, true, plugDir, true, fmt.Sprintf("Updated %s via agy plugin install (v%s)", core.PluginName, tv)
					if goos == "windows" { if lb := filepath.Join(core.DataDir(), "bin", binName(goos)); isReg(lb) { res.BinaryPath, res.BinaryUpdated = lb, true } else if isReg(pb) { res.BinaryPath, res.BinaryUpdated = pb, true } } else if isReg(pb) { res.BinaryPath, res.BinaryUpdated = pb, true }
					saveCache(tv, tv); finishUpdate(); return res, nil
				}
				if staged { _ = os.Remove(prevB) }
			}
		}
		goBin, gerr := exec.LookPath("go"); if gerr != nil { return nil, errors.New("go toolchain not found") }; wd, werr := os.MkdirTemp("", "agy-main-*"); if werr != nil { return nil, werr }; defer os.RemoveAll(wd)
		tbP := filepath.Join(wd, "main.tar.gz"); if _, _, err = fetchOK(firstNE(mainTB, fmt.Sprintf("%s/%s/archive/refs/heads/main.tar.gz", web, repo)), false, MaxArchiveBytes, tbP); err != nil { return nil, err }
		srcRoot, serr := ExtractSourceTarGzStrict(tbP, filepath.Join(wd, "src")); if serr != nil { return nil, serr }; if !isReg(filepath.Join(srcRoot, "go.mod")) { return nil, errors.New("main tarball missing go.mod") }
		tv, bn := firstNE(readManifestVer(filepath.Join(srcRoot, "plugin.json")), curVer, "0.10.15"), binName(goos); built := filepath.Join(wd, "built", bn); _ = os.MkdirAll(filepath.Dir(built), 0o755)
		vf := NormalizeVersion(tv); if vf == "" || strings.ContainsAny(vf, " \t\r\n'\"$`\\;") { vf = "0.10.15" }
		cmd := exec.CommandContext(ctx, goBin, "build", "-buildvcs=false", "-trimpath", "-ldflags=-s -w -X github.com/redpeak5421/antigravity-hud/internal/core.Version="+vf, "-o", built, "./cmd/antigravity-hud")
		cmd.Dir, cmd.Env = srcRoot, append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+goarch); if out, berr := cmd.CombinedOutput(); berr != nil { return nil, fmt.Errorf("go build: %w (%s)", berr, strings.TrimSpace(string(out))) }; _ = os.Chmod(built, 0o755)
		if err = installArt(built, tv, bn, standalone, func(stage string) error {
			if err := os.MkdirAll(stage, 0o755); err != nil { return err }
			for _, f := range []string{"plugin.json", "hooks.json", "mcp_config.json", "LICENSE"} { if sp := filepath.Join(srcRoot, f); isReg(sp) { if err := AtomicReplaceFile(sp, filepath.Join(stage, f), 0o644); err != nil { return err } } }
			for _, d := range []string{"skills", "assets", "bin"} { if i, e := os.Stat(filepath.Join(srcRoot, d)); e == nil && i.IsDir() { if err := CopyDirTree(filepath.Join(srcRoot, d), filepath.Join(stage, d)); err != nil { return err } } }; return nil
		}); err != nil { return nil, err }
		res.Method, res.TargetVersion, res.LatestVersion, res.Updated, res.Message = "main-tarball", tv, tv, true, fmt.Sprintf("Updated %s from main tarball (v%s)", core.PluginName, tv); npv := plugVer; if res.PluginUpdated { npv = tv }; saveCache(tv, npv); finishUpdate(); return res, nil
	}
	if opts.Main { return doMain(false) }
	fetchRel := func(apiPath string) (*githubRelease, int, error) {
		cs := []string{api + apiPath}; if p, ok := filePathFromURL(api); ok { if isReg(p) { cs = []string{api} } else { cs = append(cs, api+apiPath+".json") } }; var lc int; var le error
		for _, u := range cs { b, c, err := fetchOK(u, true, maxAPIBodyBytes, ""); if err != nil { lc, le = c, err; if c == 404 { continue }; return nil, c, err }; var rel githubRelease; if je := json.Unmarshal(b, &rel); je != nil { return nil, 200, je }; return &rel, 200, nil }; return nil, lc, le
	}
	var rel *githubRelease
	if strings.TrimSpace(opts.Version) != "" {
		ver, verr := ParseSemVer(opts.Version); if verr != nil { return nil, verr }; tag := "v" + ver.String()
		if _, isF := filePathFromURL(relBase); isF && opts.Fetcher == nil && opts.GitHubAPIBase == "" && os.Getenv("AGY_HUD_GITHUB_API_URL") == "" { rel = &githubRelease{TagName: tag, HTMLURL: fmt.Sprintf("%s/%s/releases/tag/%s", web, repo, tag)}
		} else if r, c, rerr := fetchRel(fmt.Sprintf("/repos/%s/releases/tags/%s", repo, tag)); rerr == nil { if r.TagName == "" { r.TagName = tag }; rel = r
		} else if c == 403 || c == 429 { res.RateLimitFallback, rel = true, &githubRelease{TagName: tag, HTMLURL: fmt.Sprintf("%s/%s/releases/tag/%s", web, repo, tag)}
		} else if c == 404 { return nil, fmt.Errorf("release %s not found", tag) } else { return nil, rerr }
	} else if r, c, rerr := fetchRel(fmt.Sprintf("/repos/%s/releases/latest", repo)); rerr == nil { if strings.TrimSpace(r.TagName) == "" { return nil, errors.New("missing tag_name") }; rel = r
	} else if c == 404 { res.NoReleasesYet, res.FallbackToMain = true, !opts.CheckOnly; return doMain(true)
	} else if c == 403 || c == 429 {
		res.RateLimitFallback = true; probe := fmt.Sprintf("%s/%s/releases/latest", web, repo); resp, re := fetch(probe, false, false, 4096, ""); if re != nil { return nil, re }; if resp.StatusCode == 404 { res.NoReleasesYet, res.FallbackToMain = true, !opts.CheckOnly; return doMain(true) }
		if resp.StatusCode < 300 || resp.StatusCode >= 400 || resp.Location == "" { return nil, fmt.Errorf("bad redirect %d", resp.StatusCode) }; base, _ := url.Parse(probe); loc, pe := base.Parse(resp.Location); if pe != nil { return nil, pe }
		if idx := strings.Index(loc.Path, "/releases/tag/"); idx >= 0 { if tag := strings.Split(strings.Trim(loc.Path[idx+14:], "/"), "/")[0]; tag != "" { if u, ue := url.PathUnescape(tag); ue == nil { tag = u }; rel = &githubRelease{TagName: tag, HTMLURL: loc.String()} } }
		if rel == nil { if strings.HasSuffix(strings.TrimRight(loc.Path, "/"), "/releases") { res.NoReleasesYet, res.FallbackToMain = true, !opts.CheckOnly; return doMain(true) }; return nil, fmt.Errorf("redirect missing tag: %s", resp.Location) }
	} else { return nil, rerr }
	tv := NormalizeVersion(rel.TagName); if _, err = ParseSemVer(tv); err != nil { return nil, err }; res.Tag = rel.TagName; if !strings.HasPrefix(res.Tag, "v") { res.Tag = "v" + tv }
	res.TargetVersion, res.LatestVersion, res.ReleaseURL = tv, tv, firstNE(rel.HTMLURL, fmt.Sprintf("%s/%s/releases/tag/%s", web, repo, res.Tag))
	needs, _, _, err := NeedsUpdate(curVer, plugVer, tv); if err != nil { return nil, err }; res.UpdateAvailable, res.UpToDate = needs, !needs
	if opts.CheckOnly { res.Method = "check"; if needs { res.Message = fmt.Sprintf("Update available: v%s -> v%s (run 'antigravity-hud update')", EffectiveInstalledVersion(curVer, plugVer), tv) } else { res.Message = fmt.Sprintf("%s v%s is already up to date", core.PluginName, curVer) }; saveCache(curVer, plugVer); return res, nil }
	if !needs && !opts.Force { res.Method, res.Message = "noop", fmt.Sprintf("%s v%s is up to date or newer than v%s (pass --force)", core.PluginName, EffectiveInstalledVersion(curVer, plugVer), tv); saveCache(curVer, plugVer); return res, nil }
	bn, binArc := binName(goos), arcName(tv, goos, goarch); res.Method, res.BinaryArchive = "release", binArc
	asset := func(name string) string { if relBase != "" { return relBase + "/" + name }; for _, a := range rel.Assets { if a.Name == name && a.BrowserDownloadURL != "" { return a.BrowserDownloadURL } }; return fmt.Sprintf("%s/%s/releases/download/%s/%s", web, repo, firstNE(rel.TagName, res.Tag), name) }
	standalone, skip := standaloneTarget(); if !plugExists && standalone == "" { return nil, fmt.Errorf("cannot update: %s", skip) }
	csRaw, _, err := fetchOK(asset(ChecksumsFilename), false, MaxChecksumBytes, ""); if err != nil { return nil, err }; cs, err := ParseChecksums(csRaw); if err != nil { return nil, err }
	expBin, ok := cs[binArc]; if !ok { return nil, fmt.Errorf("checksums missing %s", binArc) }; expPlug := ""; if plugExists { if expPlug, ok = cs[PluginArchiveName]; !ok { return nil, fmt.Errorf("checksums missing %s", PluginArchiveName) } }
	wd, err := os.MkdirTemp("", "agy-upd-*"); if err != nil { return nil, err }; defer os.RemoveAll(wd); arcP := filepath.Join(wd, binArc); if _, _, err = fetchOK(asset(binArc), false, MaxArchiveBytes, arcP); err != nil { return nil, err }
	if res.BinarySHA256, err = VerifyFileSHA256(arcP, expBin); err != nil { return nil, err }; extBin := filepath.Join(wd, "ext", bn); if _, err = extractArchive(arcP, extBin, bn, goos == "windows", false); err != nil { return nil, err }
	if err = installArt(extBin, tv, bn, standalone, func(stage string) error {
		res.PluginArchive = PluginArchiveName; pz := filepath.Join(wd, PluginArchiveName); if _, _, err := fetchOK(asset(PluginArchiveName), false, MaxArchiveBytes, pz); err != nil { return err }
		if res.PluginSHA256, err = VerifyFileSHA256(pz, expPlug); err != nil { return err }; return ExtractZipStrict(pz, stage)
	}); err != nil { return nil, err }
	res.SHA256Verified, res.Updated, res.UpToDate, res.Message = true, true, false, fmt.Sprintf("Updated %s to v%s (SHA-256 verified)", core.PluginName, tv); npv := plugVer; if res.PluginUpdated { npv = tv }; saveCache(tv, npv); finishUpdate(); return res, nil
}
func readManifestVer(p string) string { raw, err := os.ReadFile(p); if err != nil { return "" }; return parseManifestVer(raw) }
func parseManifestVer(raw []byte) string { var m pluginManifest; _ = json.Unmarshal(bytes.TrimPrefix(bytes.TrimSpace(raw), []byte{0xEF, 0xBB, 0xBF}), &m); return NormalizeVersion(m.Version) }
func binName(goos string) string { if goos == "windows" { return core.PluginName + ".exe" }; return core.PluginName }
func arcName(v, os, arch string) string { ext := ".tar.gz"; if os == "windows" { ext = ".zip" }; return fmt.Sprintf("%s_%s_%s_%s%s", core.PluginName, NormalizeVersion(v), os, arch, ext) }
func firstNE(vs ...string) string { for _, v := range vs { if s := strings.TrimSpace(v); s != "" { return s } }; return "" }
func isReg(p string) bool { i, e := os.Stat(p); return e == nil && i.Mode().IsRegular() }
func filePathFromURL(raw string) (string, bool) { u, e := url.Parse(strings.TrimSpace(raw)); if e != nil || !strings.EqualFold(u.Scheme, "file") { return "", false }; p, e := fileURLToPath(u); return p, e == nil }
func fileURLToPath(u *url.URL) (string, error) { if u.Host != "" && !strings.EqualFold(u.Host, "localhost") { return "", fmt.Errorf("bad file host %q", u.Host) }; p := u.Path; if strings.ContainsRune(p, 0) { return "", errors.New("NUL in file URL") }; if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == ':' { p = p[1:] }; return filepath.FromSlash(p), nil }
func isWithinDir(target, dir string) bool { cd := filepath.Clean(dir); if r, err := filepath.EvalSymlinks(cd); err == nil && r != "" { cd = filepath.Clean(r) }; rel, err := filepath.Rel(cd, filepath.Clean(target)); return err == nil && (rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)))) }
func isInsideGit(p string) bool { for d, i := filepath.Dir(filepath.Clean(p)), 0; i < 64; i++ { if _, e := os.Stat(filepath.Join(d, ".git")); e == nil { return true }; if q := filepath.Dir(d); q == d { break } else { d = q } }; return false }
func isLauncherFile(p string) bool { f, e := os.Open(p); if e != nil { return false }; defer f.Close(); var b [160]byte; n, _ := f.Read(b[:]); if n >= 2 && b[0] == '#' && b[1] == '!' && bytes.Contains(b[:n], []byte("Antigravity HUD")) { return true }; return strings.HasSuffix(strings.ToLower(p), ".cmd") && bytes.Contains(b[:n], []byte("Antigravity HUD")) }
func InvalidateSnapshotCaches() { sd := core.SessionStateDir(); es, err := os.ReadDir(sd); if err != nil { return }; for _, e := range es { if !e.IsDir() && strings.HasPrefix(e.Name(), "snapshot-") && strings.HasSuffix(e.Name(), ".json") { _ = os.Remove(filepath.Join(sd, e.Name())) } } }
func NotifyActiveSessions() int {
	if os.Getenv("AGY_HUD_DISABLE_SIGWINCH") == "1" { return 0 }; sd := core.SessionStateDir(); es, err := os.ReadDir(sd); if err != nil { return 0 }
	self, seen, n := os.Getpid(), map[int]bool{}, 0; sig := func(pid int) bool { if pid <= 1 || pid == self { return false }; if g, d := seen[pid]; d { return g }; e := sendSessionSIGWINCH(pid); g := e != nil && isProcessGone(e); seen[pid] = g; if e == nil { n++ }; return g }
	for _, e := range es {
		if e.IsDir() { continue }; nm, fp := e.Name(), filepath.Join(sd, e.Name())
		if strings.HasPrefix(nm, "dock-") && strings.HasSuffix(nm, ".pid") { raw, _ := os.ReadFile(fp); pid, pe := strconv.Atoi(strings.TrimSpace(string(raw))); if pe != nil || pid <= 0 { pid, _ = strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(nm, "dock-"), ".pid")) }; if pid <= 1 || sig(pid) { _ = os.Remove(fp) } } else if strings.HasSuffix(nm, ".json") && nm != "latest.json" && nm != "previous-statusline.json" && !strings.HasPrefix(nm, "wrap-") && !strings.HasPrefix(nm, "snapshot-") { var ui core.SessionUIState; if core.ReadJSONSafe(fp, &ui) == nil { sig(ui.HostPID); sig(ui.DockPID) } }
	}; return n
}
