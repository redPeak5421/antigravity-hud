package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func httpResp(req *http.Request, code int, body []byte, headers map[string]string) *http.Response {
	h := make(http.Header)
	for k, v := range headers {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode:    code,
		Status:        fmt.Sprintf("%d %s", code, http.StatusText(code)),
		Header:        h,
		ContentLength: int64(len(body)),
		Body:          io.NopCloser(bytes.NewReader(body)),
		Request:       req,
	}
}

func sha256HexBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func setupHermeticUpdaterEnv(t *testing.T) (root, geminiCfgDir, pluginDir, dataDir string) {
	t.Helper()
	root = t.TempDir()
	homeDir := filepath.Join(root, "home")
	geminiCfgDir = filepath.Join(homeDir, ".gemini", "config")
	pluginDir = filepath.Join(geminiCfgDir, "plugins", core.PluginName)
	dataDir = filepath.Join(geminiCfgDir, "plugin_data", core.PluginName)

	for _, d := range []string{homeDir, geminiCfgDir, dataDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	t.Setenv("HOME", homeDir)
	t.Setenv("AGY_GEMINI_CONFIG_DIR", geminiCfgDir)
	t.Setenv("AGY_HUD_DATA_DIR", dataDir)
	t.Setenv("PLUGIN_DATA", dataDir)
	t.Setenv("PLUGIN_ROOT", "")
	t.Setenv("AGY_HUD_REPO", "")
	t.Setenv("AGY_HUD_GITHUB_API_URL", "")
	t.Setenv("AGY_HUD_RELEASE_BASE_URL", "")
	t.Setenv("AGY_HUD_MAIN_TARBALL_URL", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	return root, geminiCfgDir, pluginDir, dataDir
}

func makeFakeExecutableBytes(version string) []byte {
	return []byte(fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = \"--version\" ] || [ \"$1\" = \"version\" ]; then\n  echo \"antigravity-hud %s\"\n  exit 0\nfi\necho \"HUD_OK:%s\"\n", version, version))
}

func makeTarGzBytes(t *testing.T, files map[string]struct {
	data []byte
	mode int64
	typ  byte
	link string
}) []byte {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for name, f := range files {
		tf := f.typ
		if tf == 0 {
			tf = tar.TypeReg
		}
		mode := f.mode
		if mode == 0 {
			mode = 0o644
		}
		hdr := &tar.Header{
			Name:     name,
			Typeflag: tf,
			Mode:     mode,
			Size:     int64(len(f.data)),
			Linkname: f.link,
			ModTime:  time.Now().UTC().Truncate(time.Second),
		}
		if tf != tar.TypeReg && tf != tar.TypeRegA {
			hdr.Size = 0
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("tar write header %s: %v", name, err)
		}
		if (tf == tar.TypeReg || tf == tar.TypeRegA) && len(f.data) > 0 {
			if _, err := tw.Write(f.data); err != nil {
				t.Fatalf("tar write %s: %v", name, err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

func makeZipBytes(t *testing.T, files map[string]struct {
	data []byte
	mode os.FileMode
}) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, f := range files {
		hdr := &zip.FileHeader{
			Name:   name,
			Method: zip.Deflate,
		}
		mode := f.mode
		if mode == 0 {
			mode = 0o644
		}
		hdr.SetMode(mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if len(f.data) > 0 {
			if _, err := w.Write(f.data); err != nil {
				t.Fatalf("zip write %s: %v", name, err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func makePluginZipBytes(t *testing.T, version string) []byte {
	t.Helper()
	manifest := fmt.Sprintf(`{"name":"antigravity-hud","displayName":"Antigravity HUD","version":%q,"description":"HUD","logo":"assets/logo.svg"}`, version)
	return makeZipBytes(t, map[string]struct {
		data []byte
		mode os.FileMode
	}{
		"plugin.json":         {data: []byte(manifest), mode: 0o644},
		"hooks.json":          {data: []byte(`{"antigravity-hud":{}}`), mode: 0o644},
		"bin/antigravity-hud": {data: []byte("#!/bin/sh\necho bootstrap\n"), mode: 0o755},
		"assets/logo.svg":     {data: []byte("<svg/>"), mode: 0o644},
		"skills/hud/SKILL.md": {data: []byte("---\nname: hud\n---\n"), mode: 0o644},
	})
}

func seedInstalledPlugin(t *testing.T, pluginDir, version string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(pluginDir, "bin"), 0o755); err != nil {
		t.Fatalf("mkdir plugin bin: %v", err)
	}
	manifest := fmt.Sprintf(`{"name":"antigravity-hud","version":%q}`, version)
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin.json: %v", err)
	}
	binPath := filepath.Join(pluginDir, "bin", binaryFilenameFor(runtime.GOOS))
	if err := os.WriteFile(binPath, makeFakeExecutableBytes(version), 0o755); err != nil {
		t.Fatalf("write plugin bin: %v", err)
	}
}

func TestSemVerParsingComparisonAndDualSourceNeedsUpdate(t *testing.T) {
	ordered := []string{
		"0.1.0",
		"0.1.1",
		"0.2.0-alpha",
		"0.2.0-alpha.1",
		"0.2.0-alpha.beta",
		"0.2.0-beta",
		"0.2.0-beta.2",
		"0.2.0-beta.11",
		"0.2.0-rc.1",
		"0.2.0",
		"1.0.0",
		"1.2.3",
	}
	for i := 0; i < len(ordered)-1; i++ {
		cmp, err := CompareVersionStrings("v"+ordered[i], ordered[i+1])
		if err != nil {
			t.Fatalf("CompareVersionStrings(%q, %q) err: %v", ordered[i], ordered[i+1], err)
		}
		if cmp >= 0 {
			t.Errorf("expected %s < %s, got %d", ordered[i], ordered[i+1], cmp)
		}
		rev, err := CompareVersionStrings(ordered[i+1], ordered[i])
		if err != nil || rev <= 0 {
			t.Errorf("expected %s > %s, got %d (err=%v)", ordered[i+1], ordered[i], rev, err)
		}
	}

	// Build metadata must be ignored for precedence.
	if cmp, err := CompareVersionStrings("1.2.3+build.1", "v1.2.3+build.999"); err != nil || cmp != 0 {
		t.Fatalf("expected build metadata equality, got cmp=%d err=%v", cmp, err)
	}

	// Invalid versions rejected.
	for _, bad := range []string{"", "v", "1.2", "01.2.3", "1.2.3-", "1.2.3+", "1.2.3-01", "1.2.x"} {
		if _, err := ParseSemVer(bad); err == nil {
			t.Errorf("expected ParseSemVer(%q) to fail", bad)
		}
	}

	// Dual-source comparison: either binary OR plugin being outdated must trigger update.
	if needs, binOut, plugOut, err := NeedsUpdate("0.2.0", "0.1.0", "0.2.0"); err != nil || !needs || binOut || !plugOut {
		t.Fatalf("expected plugin-only drift to need update: needs=%v binOut=%v plugOut=%v err=%v", needs, binOut, plugOut, err)
	}
	if needs, binOut, plugOut, err := NeedsUpdate("0.1.0", "0.2.0", "0.2.0"); err != nil || !needs || !binOut || plugOut {
		t.Fatalf("expected binary-only drift to need update: needs=%v binOut=%v plugOut=%v err=%v", needs, binOut, plugOut, err)
	}
	if needs, _, _, err := NeedsUpdate("0.2.0", "0.2.0", "0.2.0"); err != nil || needs {
		t.Fatalf("expected matching binary+plugin to be up to date: needs=%v err=%v", needs, err)
	}
}

func TestArchiveChecksumsSecurityAndAtomicRollback(t *testing.T) {
	// 1. ParseChecksums handles GNU, BSD asterisk, ./ prefix, CRLF, uppercase, comments.
	h1 := strings.Repeat("a", 64)
	h2 := strings.Repeat("B", 64)
	rawCS := fmt.Sprintf("# release checksums\r\n%s  ./antigravity-hud_0.2.0_darwin_arm64.tar.gz\r\n%s *antigravity-hud-plugin.zip\r\n", h1, h2)
	parsed, err := ParseChecksums([]byte(rawCS))
	if err != nil {
		t.Fatalf("ParseChecksums failed: %v", err)
	}
	if parsed["antigravity-hud_0.2.0_darwin_arm64.tar.gz"] != h1 {
		t.Fatalf("unexpected digest for tar.gz: %+v", parsed)
	}
	if parsed["antigravity-hud-plugin.zip"] != strings.ToLower(h2) {
		t.Fatalf("unexpected digest for plugin zip: %+v", parsed)
	}

	// 2. Zip-slip, absolute path, Windows drive, and symlink rejection in ExtractZipStrict.
	tmp := t.TempDir()
	evilZips := map[string]struct {
		name string
		mode os.FileMode
	}{
		"traversal": {name: "../escape.txt", mode: 0o644},
		"absolute":  {name: "/tmp/escape.txt", mode: 0o644},
		"drive":     {name: "C:/escape.txt", mode: 0o644},
		"symlink":   {name: "bin/link", mode: os.ModeSymlink | 0o777},
	}
	for tc, spec := range evilZips {
		zBytes := makeZipBytes(t, map[string]struct {
			data []byte
			mode os.FileMode
		}{
			spec.name: {data: []byte("evil"), mode: spec.mode},
		})
		zPath := filepath.Join(tmp, tc+".zip")
		if err := os.WriteFile(zPath, zBytes, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := ExtractZipStrict(zPath, filepath.Join(tmp, "out-"+tc)); err == nil {
			t.Errorf("expected ExtractZipStrict to reject %s (%q)", tc, spec.name)
		}
	}

	// 3. Tar symlink & traversal rejection in ExtractBinaryFromTarGz and ExtractSourceTarGzStrict.
	evilTar := makeTarGzBytes(t, map[string]struct {
		data []byte
		mode int64
		typ  byte
		link string
	}{
		"antigravity-hud": {typ: tar.TypeSymlink, link: "/etc/passwd", mode: 0o777},
	})
	evilTarPath := filepath.Join(tmp, "evil.tar.gz")
	_ = os.WriteFile(evilTarPath, evilTar, 0o644)
	if err := ExtractBinaryFromTarGz(evilTarPath, filepath.Join(tmp, "bin"), "antigravity-hud"); err == nil {
		t.Errorf("expected ExtractBinaryFromTarGz to reject symlink")
	}
	if _, err := ExtractSourceTarGzStrict(evilTarPath, filepath.Join(tmp, "src")); err == nil {
		t.Errorf("expected ExtractSourceTarGzStrict to reject symlink")
	}

	// 4. AtomicSwapDir backup + rollback on second rename failure leaves original intact.
	parent := t.TempDir()
	targetDir := filepath.Join(parent, "antigravity-hud")
	stageDir := filepath.Join(parent, ".antigravity-hud.stage-test")
	_ = os.MkdirAll(targetDir, 0o755)
	_ = os.MkdirAll(stageDir, 0o755)
	_ = os.WriteFile(filepath.Join(targetDir, "plugin.json"), []byte(`{"version":"0.1.0"}`), 0o644)
	_ = os.WriteFile(filepath.Join(stageDir, "plugin.json"), []byte(`{"version":"0.2.0"}`), 0o644)

	origRename := renameDirFunc
	calls := 0
	renameDirFunc = func(oldpath, newpath string) error {
		calls++
		if calls == 2 {
			return errors.New("injected promotion failure")
		}
		return os.Rename(oldpath, newpath)
	}
	t.Cleanup(func() { renameDirFunc = origRename })

	if err := AtomicSwapDir(stageDir, targetDir); err == nil {
		t.Fatalf("expected AtomicSwapDir to fail on injected error")
	}
	got, err := os.ReadFile(filepath.Join(targetDir, "plugin.json"))
	if err != nil {
		t.Fatalf("targetDir missing after rollback: %v", err)
	}
	if !strings.Contains(string(got), "0.1.0") {
		t.Fatalf("expected rolled-back targetDir to preserve 0.1.0, got %q", string(got))
	}
}

func TestUpdaterReleaseCheckUpgradeRateLimitRollbackAndStandalone(t *testing.T) {
	root, _, pluginDir, dataDir := setupHermeticUpdaterEnv(t)
	origVersion := core.Version
	core.Version = "0.1.0"
	t.Cleanup(func() { core.Version = origVersion })

	seedInstalledPlugin(t, pluginDir, "0.1.0")

	binArchiveName := binaryArchiveNameFor("0.2.0", runtime.GOOS, runtime.GOARCH)
	binBytes := makeFakeExecutableBytes("0.2.0")
	var binArchiveBytes []byte
	if runtime.GOOS == "windows" {
		binArchiveBytes = makeZipBytes(t, map[string]struct {
			data []byte
			mode os.FileMode
		}{
			"antigravity-hud.exe": {data: binBytes, mode: 0o755},
		})
	} else {
		binArchiveBytes = makeTarGzBytes(t, map[string]struct {
			data []byte
			mode int64
			typ  byte
			link string
		}{
			"antigravity-hud": {data: binBytes, mode: 0o755},
		})
	}
	pluginZipBytes := makePluginZipBytes(t, "0.2.0")
	checksumsTxt := fmt.Sprintf("%s  %s\n%s  %s\n",
		sha256HexBytes(binArchiveBytes), binArchiveName,
		sha256HexBytes(pluginZipBytes), PluginArchiveName,
	)

	var seenAuthHeader string
	var rateLimitAPI bool
	var tamperPluginSHA bool
	var tamperBinSHA bool

	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "api.github.com" {
			seenAuthHeader = req.Header.Get("Authorization")
		}
		switch req.URL.String() {
		case "https://api.github.com/repos/redpeak5421/antigravity-hud/releases/latest":
			if rateLimitAPI {
				return httpResp(req, http.StatusForbidden, []byte(`{"message":"API rate limit exceeded"}`), nil), nil
			}
			body, _ := json.Marshal(githubRelease{
				TagName: "v0.2.0",
				HTMLURL: "https://github.com/redpeak5421/antigravity-hud/releases/tag/v0.2.0",
			})
			return httpResp(req, http.StatusOK, body, map[string]string{"Content-Type": "application/json"}), nil

		case "https://github.com/redpeak5421/antigravity-hud/releases/latest":
			return httpResp(req, http.StatusFound, nil, map[string]string{
				"Location": "https://github.com/redpeak5421/antigravity-hud/releases/tag/v0.2.0",
			}), nil

		case "https://api.github.com/repos/redpeak5421/antigravity-hud/releases/tags/v0.2.0":
			if rateLimitAPI {
				return httpResp(req, http.StatusTooManyRequests, []byte(`rate limit`), nil), nil
			}
			body, _ := json.Marshal(githubRelease{
				TagName: "v0.2.0",
				HTMLURL: "https://github.com/redpeak5421/antigravity-hud/releases/tag/v0.2.0",
			})
			return httpResp(req, http.StatusOK, body, map[string]string{"Content-Type": "application/json"}), nil

		case "https://github.com/redpeak5421/antigravity-hud/releases/download/v0.2.0/checksums.txt":
			cs := checksumsTxt
			if tamperBinSHA {
				cs = strings.Replace(cs, sha256HexBytes(binArchiveBytes), strings.Repeat("0", 64), 1)
			}
			if tamperPluginSHA {
				cs = strings.Replace(cs, sha256HexBytes(pluginZipBytes), strings.Repeat("f", 64), 1)
			}
			return httpResp(req, http.StatusOK, []byte(cs), nil), nil

		case "https://github.com/redpeak5421/antigravity-hud/releases/download/v0.2.0/" + binArchiveName:
			return httpResp(req, http.StatusOK, binArchiveBytes, nil), nil

		case "https://github.com/redpeak5421/antigravity-hud/releases/download/v0.2.0/" + PluginArchiveName:
			return httpResp(req, http.StatusOK, pluginZipBytes, nil), nil

		default:
			return httpResp(req, http.StatusNotFound, []byte("not found"), nil), nil
		}
	})

	// 1. `--check` honors GITHUB_TOKEN and writes update-check.json.
	t.Setenv("GITHUB_TOKEN", "ghp_test_token_123")
	chk, err := Run(context.Background(), Options{
		CheckOnly:     true,
		HTTPTransport: rt,
	})
	if err != nil {
		t.Fatalf("Run(--check) failed: %v", err)
	}
	if seenAuthHeader != "Bearer ghp_test_token_123" {
		t.Fatalf("expected Authorization Bearer header from GITHUB_TOKEN, got %q", seenAuthHeader)
	}
	if !chk.UpdateAvailable || chk.TargetVersion != "0.2.0" || chk.CurrentVersion != "0.1.0" || chk.PluginVersion != "0.1.0" {
		t.Fatalf("unexpected check result: %+v", chk)
	}
	cache, err := ReadUpdateCheckCache()
	if err != nil || !cache.UpdateAvailable || cache.LatestVersion != "0.2.0" {
		t.Fatalf("expected persisted update-check.json, got %+v err=%v", cache, err)
	}

	// 2. Rate-limit (403) fallback via /releases/latest redirect Location.
	rateLimitAPI = true
	chkRL, err := Run(context.Background(), Options{
		CheckOnly:     true,
		HTTPTransport: rt,
	})
	if err != nil {
		t.Fatalf("Run(--check with 403 rate limit) failed: %v", err)
	}
	if !chkRL.RateLimitFallback || chkRL.TargetVersion != "0.2.0" || !chkRL.UpdateAvailable {
		t.Fatalf("unexpected rate-limit fallback check result: %+v", chkRL)
	}

	// 3. Pinned --version with 429 rate-limit fallback also resolves cleanly.
	chkPinRL, err := Run(context.Background(), Options{
		CheckOnly:     true,
		Version:       "v0.2.0",
		HTTPTransport: rt,
	})
	if err != nil || !chkPinRL.RateLimitFallback || chkPinRL.TargetVersion != "0.2.0" {
		t.Fatalf("unexpected pinned rate-limit check result: %+v err=%v", chkPinRL, err)
	}
	rateLimitAPI = false

	// 4. Tampered binary SHA-256 fails BEFORE extraction, leaving 0.1.0 untouched.
	tamperBinSHA = true
	if _, err := Run(context.Background(), Options{HTTPTransport: rt}); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected SHA-256 mismatch on tampered binary archive, got: %v", err)
	}
	if got := readPluginManifestVersion(filepath.Join(pluginDir, "plugin.json")); got != "0.1.0" {
		t.Fatalf("expected plugin.json untouched at 0.1.0, got %q", got)
	}
	tamperBinSHA = false

	// 5. Tampered plugin.zip SHA-256 fails BEFORE swap, leaving 0.1.0 untouched.
	tamperPluginSHA = true
	if _, err := Run(context.Background(), Options{HTTPTransport: rt}); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected SHA-256 mismatch on tampered plugin zip, got: %v", err)
	}
	if got := readPluginManifestVersion(filepath.Join(pluginDir, "plugin.json")); got != "0.1.0" {
		t.Fatalf("expected plugin.json untouched at 0.1.0, got %q", got)
	}
	tamperPluginSHA = false

	// 6. Full verified atomic release upgrade updates plugin dir, cached binary, AND standalone executable!
	standaloneBin := filepath.Join(root, "standalone", binaryFilenameFor(runtime.GOOS))
	_ = os.MkdirAll(filepath.Dir(standaloneBin), 0o755)
	_ = os.WriteFile(standaloneBin, makeFakeExecutableBytes("0.1.0"), 0o755)

	upd, err := Run(context.Background(), Options{
		ExecutablePath: standaloneBin,
		HTTPTransport:  rt,
	})
	if err != nil {
		t.Fatalf("Run(update) failed: %v", err)
	}
	if !upd.Updated || !upd.SHA256Verified || !upd.PluginUpdated || !upd.BinaryUpdated {
		t.Fatalf("unexpected update result: %+v", upd)
	}
	if got := readPluginManifestVersion(filepath.Join(pluginDir, "plugin.json")); got != "0.2.0" {
		t.Fatalf("expected upgraded plugin.json 0.2.0, got %q", got)
	}
	if out, err := exec.Command(filepath.Join(pluginDir, "bin", binaryFilenameFor(runtime.GOOS)), "--version").CombinedOutput(); err != nil || !strings.Contains(string(out), "0.2.0") {
		t.Fatalf("upgraded plugin bin --version failed: err=%v out=%q", err, string(out))
	}
	if out, err := exec.Command(standaloneBin, "--version").CombinedOutput(); err != nil || !strings.Contains(string(out), "0.2.0") {
		t.Fatalf("upgraded standalone bin --version failed: err=%v out=%q", err, string(out))
	}
	cachedBin := filepath.Join(dataDir, "bin", fmt.Sprintf("antigravity-hud-v0.2.0-%s-%s", runtime.GOOS, runtime.GOARCH))
	if _, err := os.Stat(cachedBin); err != nil {
		t.Fatalf("expected cached binary at %s: %v", cachedBin, err)
	}

	// 7. Post-update check reports up to date when core.Version is 0.2.0.
	core.Version = "0.2.0"
	postChk, err := Run(context.Background(), Options{CheckOnly: true, HTTPTransport: rt})
	if err != nil {
		t.Fatalf("post-update check failed: %v", err)
	}
	if postChk.UpdateAvailable || !postChk.UpToDate {
		t.Fatalf("expected up to date after upgrade, got %+v", postChk)
	}

	// 8. Standalone binary inside a .git checkout is protected unless --force is passed.
	_ = os.RemoveAll(pluginDir) // standalone-only test
	gitCheckoutDir := filepath.Join(root, "dev-repo")
	_ = os.MkdirAll(filepath.Join(gitCheckoutDir, ".git"), 0o755)
	_ = os.MkdirAll(filepath.Join(gitCheckoutDir, "bin"), 0o755)
	devBin := filepath.Join(gitCheckoutDir, "bin", binaryFilenameFor(runtime.GOOS))
	_ = os.WriteFile(devBin, makeFakeExecutableBytes("0.1.0"), 0o755)
	core.Version = "0.1.0"

	if _, err := Run(context.Background(), Options{ExecutablePath: devBin, HTTPTransport: rt}); err == nil || !strings.Contains(err.Error(), "git checkout") {
		t.Fatalf("expected git checkout protection without --force, got: %v", err)
	}
	if forced, err := Run(context.Background(), Options{ExecutablePath: devBin, Force: true, HTTPTransport: rt}); err != nil || !forced.Updated {
		t.Fatalf("expected --force to allow replacing git checkout binary, res=%+v err=%v", forced, err)
	}
}

func TestUpdaterNoReleases404AndMainBranchFlows(t *testing.T) {
	root, _, pluginDir, _ := setupHermeticUpdaterEnv(t)
	origVersion := core.Version
	core.Version = "0.1.0"
	t.Cleanup(func() { core.Version = origVersion })
	seedInstalledPlugin(t, pluginDir, "0.1.0")

	// Build a minimal pure-Go main.tar.gz wrapped in GitHub's single top-level directory.
	mainStubSrc := `package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "version") {
		fmt.Println("antigravity-hud 0.3.0")
		return
	}
	fmt.Println("MAIN_OK")
}
`
	mainTarBytes := makeTarGzBytes(t, map[string]struct {
		data []byte
		mode int64
		typ  byte
		link string
	}{
		"antigravity-hud-main/go.mod":                   {data: []byte("module example.com/main-stub\n\ngo 1.21\n"), mode: 0o644},
		"antigravity-hud-main/plugin.json":              {data: []byte(`{"name":"antigravity-hud","version":"0.3.0"}`), mode: 0o644},
		"antigravity-hud-main/hooks.json":               {data: []byte(`{"antigravity-hud":{}}`), mode: 0o644},
		"antigravity-hud-main/cmd/antigravity-hud/main.go": {data: []byte(mainStubSrc), mode: 0o644},
	})

	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case "https://api.github.com/repos/redpeak5421/antigravity-hud/releases/latest":
			return httpResp(req, http.StatusNotFound, []byte(`{"message":"Not Found"}`), nil), nil
		case "https://raw.githubusercontent.com/redpeak5421/antigravity-hud/main/plugin.json":
			return httpResp(req, http.StatusOK, []byte(`{"name":"antigravity-hud","version":"0.3.0"}`), nil), nil
		case "https://github.com/redpeak5421/antigravity-hud/archive/refs/heads/main.tar.gz":
			return httpResp(req, http.StatusOK, mainTarBytes, nil), nil
		default:
			return httpResp(req, http.StatusNotFound, []byte("not found"), nil), nil
		}
	})

	// 1. 404 + --check reports no releases yet + main version and suggests --main.
	chk, err := Run(context.Background(), Options{CheckOnly: true, HTTPTransport: rt})
	if err != nil {
		t.Fatalf("404 --check failed: %v", err)
	}
	if !chk.NoReleasesYet || chk.LatestVersion != "0.3.0" || !strings.Contains(chk.Message, "--main") {
		t.Fatalf("unexpected 404 check result: %+v", chk)
	}

	// 2. 404 + update automatically falls back to --main tarball build & atomic swap!
	upd, err := Run(context.Background(), Options{HTTPTransport: rt})
	if err != nil {
		t.Fatalf("404 automatic main fallback failed: %v", err)
	}
	if !upd.NoReleasesYet || !upd.FallbackToMain || !upd.Updated || upd.Method != "main-tarball" || upd.TargetVersion != "0.3.0" {
		t.Fatalf("unexpected 404 main fallback result: %+v", upd)
	}
	if got := readPluginManifestVersion(filepath.Join(pluginDir, "plugin.json")); got != "0.3.0" {
		t.Fatalf("expected plugin.json updated to 0.3.0 from main tarball, got %q", got)
	}
	if out, err := exec.Command(filepath.Join(pluginDir, "bin", binaryFilenameFor(runtime.GOOS)), "--version").CombinedOutput(); err != nil || !strings.Contains(string(out), "0.3.0") {
		t.Fatalf("main-built plugin bin --version failed: err=%v out=%q", err, string(out))
	}

	// 3. Explicit --main with fake `agy plugin install` uses Path A (`agy-plugin`).
	if runtime.GOOS != "windows" {
		fakeAgy := filepath.Join(root, "fake-agy")
		fakeAgyScript := fmt.Sprintf(`#!/bin/sh
if [ "$1" = "plugin" ] && [ "$2" = "install" ]; then
  printf '{"name":"antigravity-hud","version":"0.4.0"}\n' > %q/plugin.json
  exit 0
fi
exit 1
`, pluginDir)
		if err := os.WriteFile(fakeAgy, []byte(fakeAgyScript), 0o755); err != nil {
			t.Fatal(err)
		}
		resAgy, err := Run(context.Background(), Options{
			Main:    true,
			AgyPath: fakeAgy,
		})
		if err != nil {
			t.Fatalf("--main via agy plugin install failed: %v", err)
		}
		if resAgy.Method != "agy-plugin" || !resAgy.Updated || resAgy.TargetVersion != "0.4.0" {
			t.Fatalf("unexpected agy-plugin update result: %+v", resAgy)
		}
	}
}

func TestUpdaterFileTransportOfflineEndToEnd(t *testing.T) {
	root, _, pluginDir, _ := setupHermeticUpdaterEnv(t)
	origVersion := core.Version
	core.Version = "0.1.0"
	t.Cleanup(func() { core.Version = origVersion })
	seedInstalledPlugin(t, pluginDir, "0.1.0")

	mockAPI := filepath.Join(root, "mock-api")
	mockRel := filepath.Join(root, "mock-rel")
	latestFile := filepath.Join(mockAPI, "repos", "redpeak5421", "antigravity-hud", "releases", "latest")
	if err := os.MkdirAll(filepath.Dir(latestFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(mockRel, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(latestFile, []byte(`{"tag_name":"v0.2.0","html_url":"https://github.com/redpeak5421/antigravity-hud/releases/tag/v0.2.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	binArchiveName := binaryArchiveNameFor("0.2.0", runtime.GOOS, runtime.GOARCH)
	binArchiveBytes := makeTarGzBytes(t, map[string]struct {
		data []byte
		mode int64
		typ  byte
		link string
	}{
		"antigravity-hud": {data: makeFakeExecutableBytes("0.2.0"), mode: 0o755},
	})
	pluginZipBytes := makePluginZipBytes(t, "0.2.0")
	checksumsTxt := fmt.Sprintf("%s  %s\n%s  %s\n",
		sha256HexBytes(binArchiveBytes), binArchiveName,
		sha256HexBytes(pluginZipBytes), PluginArchiveName,
	)

	_ = os.WriteFile(filepath.Join(mockRel, binArchiveName), binArchiveBytes, 0o644)
	_ = os.WriteFile(filepath.Join(mockRel, PluginArchiveName), pluginZipBytes, 0o644)
	_ = os.WriteFile(filepath.Join(mockRel, ChecksumsFilename), []byte(checksumsTxt), 0o644)

	t.Setenv("AGY_HUD_GITHUB_API_URL", "file://"+filepath.ToSlash(mockAPI))
	t.Setenv("AGY_HUD_RELEASE_BASE_URL", "file://"+filepath.ToSlash(mockRel))

	res, err := Run(context.Background(), Options{})
	if err != nil {
		t.Fatalf("offline file:// update failed: %v", err)
	}
	if !res.Updated || !res.SHA256Verified || res.TargetVersion != "0.2.0" {
		t.Fatalf("unexpected file:// update result: %+v", res)
	}
	if got := readPluginManifestVersion(filepath.Join(pluginDir, "plugin.json")); got != "0.2.0" {
		t.Fatalf("expected plugin.json upgraded to 0.2.0 via file://, got %q", got)
	}
}

func TestUpdaterWindowsZipCrossOriginTokenStripAndDowngradeGuard(t *testing.T) {
	root, _, pluginDir, dataDir := setupHermeticUpdaterEnv(t)
	origVersion := core.Version
	core.Version = "0.2.0"
	t.Cleanup(func() { core.Version = origVersion })
	seedInstalledPlugin(t, pluginDir, "0.2.0")

	// Prepare a Windows .zip binary archive for v0.1.0 (downgrade test) and v0.3.0 (upgrade test).
	winExeV3 := []byte("MZ-FAKE-WIN-EXE-0.3.0")
	winZipName := "antigravity-hud_0.3.0_windows_amd64.zip"
	winZipBytes := makeZipBytes(t, map[string]struct {
		data []byte
		mode os.FileMode
	}{
		"antigravity-hud.exe": {data: winExeV3, mode: 0o755},
	})
	plugZipV3 := makePluginZipBytes(t, "0.3.0")
	csV3 := fmt.Sprintf("%s  %s\n%s  %s\n",
		sha256HexBytes(winZipBytes), winZipName,
		sha256HexBytes(plugZipV3), PluginArchiveName,
	)

	var seenAPIAuth, seenCDNAuth string
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case "https://api.github.com/repos/redpeak5421/antigravity-hud/releases/tags/v0.1.0":
			body, _ := json.Marshal(githubRelease{TagName: "v0.1.0"})
			return httpResp(req, http.StatusOK, body, nil), nil
		case "https://api.github.com/repos/redpeak5421/antigravity-hud/releases/latest":
			seenAPIAuth = req.Header.Get("Authorization")
			body, _ := json.Marshal(githubRelease{TagName: "v0.3.0"})
			return httpResp(req, http.StatusOK, body, nil), nil
		case "https://github.com/redpeak5421/antigravity-hud/releases/download/v0.3.0/checksums.txt":
			return httpResp(req, http.StatusOK, []byte(csV3), nil), nil
		case "https://github.com/redpeak5421/antigravity-hud/releases/download/v0.3.0/" + winZipName:
			// Simulate GitHub redirecting asset download to an external CDN host.
			return httpResp(req, http.StatusFound, nil, map[string]string{
				"Location": "https://cdn.example.invalid/assets/" + winZipName,
			}), nil
		case "https://cdn.example.invalid/assets/" + winZipName:
			seenCDNAuth = req.Header.Get("Authorization")
			return httpResp(req, http.StatusOK, winZipBytes, nil), nil
		case "https://github.com/redpeak5421/antigravity-hud/releases/download/v0.3.0/" + PluginArchiveName:
			return httpResp(req, http.StatusOK, plugZipV3, nil), nil
		default:
			return httpResp(req, http.StatusNotFound, []byte("not found"), nil), nil
		}
	})

	// 1. Pinned older version without --force is a safe no-op advising --force.
	downRes, err := Run(context.Background(), Options{
		Version:       "0.1.0",
		HTTPTransport: rt,
	})
	if err != nil {
		t.Fatalf("downgrade check failed: %v", err)
	}
	if downRes.Updated || downRes.Method != "noop" || !strings.Contains(downRes.Message, "--force") {
		t.Fatalf("expected downgrade no-op advising --force, got %+v", downRes)
	}

	// 2. GH_TOKEN fallback sends Authorization to api.github.com, strips it on redirect to cdn.example.invalid,
	//    and extracts Windows .zip binary archive cleanly!
	t.Setenv("GH_TOKEN", "gho_fallback_token_999")
	winStandalone := filepath.Join(root, "winbin", "antigravity-hud.exe")
	_ = os.MkdirAll(filepath.Dir(winStandalone), 0o755)
	_ = os.WriteFile(winStandalone, []byte("MZ-OLD"), 0o755)

	winRes, err := Run(context.Background(), Options{
		GOOS:           "windows",
		GOARCH:         "amd64",
		ExecutablePath: winStandalone,
		HTTPTransport:  rt,
	})
	if err != nil {
		t.Fatalf("windows zip upgrade failed: %v", err)
	}
	if seenAPIAuth != "Bearer gho_fallback_token_999" {
		t.Fatalf("expected GH_TOKEN on api.github.com, got %q", seenAPIAuth)
	}
	if seenCDNAuth != "" {
		t.Fatalf("Authorization header leaked across redirect to external CDN: %q", seenCDNAuth)
	}
	if !winRes.Updated || !winRes.SHA256Verified || winRes.BinaryArchive != winZipName {
		t.Fatalf("unexpected windows upgrade result: %+v", winRes)
	}
	gotExe, err := os.ReadFile(filepath.Join(pluginDir, "bin", "antigravity-hud.exe"))
	if err != nil || !bytes.Equal(gotExe, winExeV3) {
		t.Fatalf("expected extracted windows exe in plugin dir, err=%v got=%q", err, string(gotExe))
	}
	gotCached, err := os.ReadFile(filepath.Join(dataDir, "bin", "antigravity-hud-v0.3.0-windows-amd64.exe"))
	if err != nil || !bytes.Equal(gotCached, winExeV3) {
		t.Fatalf("expected cached windows exe, err=%v got=%q", err, string(gotCached))
	}
}
