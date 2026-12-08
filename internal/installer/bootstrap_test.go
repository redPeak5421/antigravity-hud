package installer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func repoLauncherPath(t *testing.T) string {
	t.Helper()
	p := filepath.Clean(filepath.Join("..", "..", "bin", "antigravity-hud"))
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("expected repo launcher at %s: %v", p, err)
	}
	return p
}

func copyRepoLauncher(t *testing.T, dst string) []byte {
	t.Helper()
	raw, err := os.ReadFile(repoLauncherPath(t))
	if err != nil {
		t.Fatalf("read repo launcher: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatalf("mkdir launcher parent: %v", err)
	}
	if err := os.WriteFile(dst, raw, 0o755); err != nil {
		t.Fatalf("write launcher copy: %v", err)
	}
	return raw
}

func writeStubGoProject(t *testing.T, root, versionBanner string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/antigravity-hud-stub\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatalf("write stub go.mod: %v", err)
	}
	cmdDir := filepath.Join(root, "cmd", "antigravity-hud")
	if err := os.MkdirAll(cmdDir, 0o755); err != nil {
		t.Fatalf("mkdir stub cmd: %v", err)
	}
	src := fmt.Sprintf(`package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v", "version":
			fmt.Println(%q)
			return
		case "render", "statusline":
			fmt.Println("HUD_RENDER:" + %q)
			return
		case "hook":
			return
		}
	}
	fmt.Println("HUD_OK:" + %q)
}
`, versionBanner, versionBanner, versionBanner)
	if err := os.WriteFile(filepath.Join(cmdDir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatalf("write stub main.go: %v", err)
	}
}

func buildStubBinary(t *testing.T, versionBanner string) []byte {
	t.Helper()
	srcDir := t.TempDir()
	writeStubGoProject(t, srcDir, versionBanner)
	outBin := filepath.Join(t.TempDir(), "antigravity-hud")
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", outBin, "./cmd/antigravity-hud")
	cmd.Dir = srcDir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build stub binary failed: %v\n%s", err, string(out))
	}
	raw, err := os.ReadFile(outBin)
	if err != nil {
		t.Fatalf("read stub binary: %v", err)
	}
	return raw
}

func buildReleaseTarGz(t *testing.T, binBytes []byte) (tarGz []byte, shaHex string) {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	hdr := &tar.Header{
		Name:    "antigravity-hud",
		Mode:    0o755,
		Size:    int64(len(binBytes)),
		ModTime: time.Now().UTC().Truncate(time.Second),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatalf("tar WriteHeader: %v", err)
	}
	if _, err := tw.Write(binBytes); err != nil {
		t.Fatalf("tar Write: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar Close: %v", err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatalf("gzip Close: %v", err)
	}
	tarGz = buf.Bytes()
	sum := sha256.Sum256(tarGz)
	return tarGz, hex.EncodeToString(sum[:])
}

type mockReleaseFixture struct {
	baseURL   string
	mirrorDir string
	tarHits   *atomic.Int32
	sumHits   *atomic.Int32
	isHTTP    bool
	closed    *atomic.Bool
}

func (f mockReleaseFixture) disable() {
	f.closed.Store(true)
	if f.mirrorDir != "" {
		_ = os.RemoveAll(f.mirrorDir)
	}
}

func startMockReleaseFixture(t *testing.T, files map[string][]byte) mockReleaseFixture {
	t.Helper()
	var tarHits, sumHits atomic.Int32
	var closed atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "__ping" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
			return
		}
		if closed.Load() {
			http.NotFound(w, r)
			return
		}
		data, ok := files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		switch {
		case strings.HasSuffix(name, ".tar.gz"):
			tarHits.Add(1)
			w.Header().Set("Content-Type", "application/gzip")
		case name == "checksums.txt":
			sumHits.Add(1)
			w.Header().Set("Content-Type", "text/plain")
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)

	// Prefer real loopback HTTP (exercised on CI and standard developer shells).
	// If the OS sandbox blocks loopback TCP connect (EPERM), fall back seamlessly
	// to a `file://` mirror exercised through the launcher's exact `curl` download path.
	if curlBin, err := exec.LookPath("curl"); err == nil {
		probe := exec.Command(curlBin, "-fsSL", "--connect-timeout", "1", "--max-time", "2", srv.URL+"/__ping")
		probe.Env = cleanBootstrapEnv(t.TempDir())
		if out, err := probe.Output(); err == nil && strings.TrimSpace(string(out)) == "ok" {
			return mockReleaseFixture{
				baseURL: srv.URL,
				tarHits: &tarHits,
				sumHits: &sumHits,
				isHTTP:  true,
				closed:  &closed,
			}
		}
	}

	mirrorDir := t.TempDir()
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(mirrorDir, name), data, 0o644); err != nil {
			t.Fatalf("write mock release file %s: %v", name, err)
		}
	}
	return mockReleaseFixture{
		baseURL:   "file://" + mirrorDir,
		mirrorDir: mirrorDir,
		tarHits:   &tarHits,
		sumHits:   &sumHits,
		isHTTP:    false,
		closed:    &closed,
	}
}

func cleanBootstrapEnv(homeDir string, extra ...string) []string {
	// Keep system PATH and Go cache for fast hermetic builds, while scrubbing any
	// ambient HUD / plugin / proxy variables so every subtest is completely isolated.
	dropPrefixes := []string{
		"HOME=",
		"PLUGIN_DATA=",
		"PLUGIN_ROOT=",
		"AGY_HUD_",
		"AGY_GEMINI_CONFIG_DIR=",
		"ANTIGRAVITY_APP_DATA_DIR=",
		"HTTP_PROXY=",
		"HTTPS_PROXY=",
		"ALL_PROXY=",
		"NO_PROXY=",
		"http_proxy=",
		"https_proxy=",
		"all_proxy=",
		"no_proxy=",
	}
	var env []string
	hasGoCache := false
	for _, kv := range os.Environ() {
		skip := false
		for _, pfx := range dropPrefixes {
			if strings.HasPrefix(kv, pfx) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		if strings.HasPrefix(kv, "GOCACHE=") {
			hasGoCache = true
		}
		env = append(env, kv)
	}
	if !hasGoCache {
		if out, err := exec.Command("go", "env", "GOCACHE").Output(); err == nil {
			if gc := strings.TrimSpace(string(out)); gc != "" {
				env = append(env, "GOCACHE="+gc)
			}
		}
	}
	env = append(env, "HOME="+homeDir)
	env = append(env, extra...)
	return env
}

func runLauncher(launcher string, env []string, stdin string, args ...string) (exitCode int, stdout, stderr string) {
	cmd := exec.Command(launcher, args...)
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
			errBuf.WriteString(err.Error())
		}
	}
	return exitCode, outBuf.String(), errBuf.String()
}

func TestBootstrapLauncherPOSIXSyntaxAndPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX launcher tests run on Unix")
	}

	launcher := repoLauncherPath(t)
	info, err := os.Stat(launcher)
	if err != nil {
		t.Fatalf("stat launcher: %v", err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("expected executable permissions on %s, got %04o", launcher, info.Mode().Perm())
	}
	if info.Size() > 64*1024 {
		t.Fatalf("expected lightweight POSIX launcher (<64 KB), got %d bytes", info.Size())
	}

	raw, err := os.ReadFile(launcher)
	if err != nil {
		t.Fatalf("read launcher: %v", err)
	}
	if !strings.HasPrefix(string(raw), "#!/bin/sh\n") {
		t.Fatalf("expected #!/bin/sh shebang, got %q", string(raw[:min(len(raw), 32)]))
	}

	if out, err := exec.Command("/bin/sh", "-n", launcher).CombinedOutput(); err != nil {
		t.Fatalf("/bin/sh -n failed on %s: %v\n%s", launcher, err, string(out))
	}
}

func TestBootstrapGitCheckoutModeBuildsCachesRebuildsAndStaysClean(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX launcher tests run on Unix")
	}

	homeDir := t.TempDir()
	repoDir := filepath.Join(t.TempDir(), "dev repo")
	if err := os.MkdirAll(filepath.Join(repoDir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	writeStubGoProject(t, repoDir, "antigravity-hud-git v1")
	launcher := filepath.Join(repoDir, "bin", "antigravity-hud")
	origScript := copyRepoLauncher(t, launcher)

	env := cleanBootstrapEnv(homeDir)

	// 1. Cold run compiles bin/.antigravity-hud-<os>-<arch> without modifying bin/antigravity-hud.
	code, stdout, stderr := runLauncher(launcher, env, "", "--version")
	if code != 0 || strings.TrimSpace(stdout) != "antigravity-hud-git v1" {
		t.Fatalf("cold git-mode run failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	afterScript, err := os.ReadFile(launcher)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(origScript, afterScript) {
		t.Fatalf("git checkout mode must NEVER overwrite tracked bin/antigravity-hud")
	}

	cachedBin := filepath.Join(repoDir, "bin", fmt.Sprintf(".antigravity-hud-%s-%s", runtime.GOOS, runtime.GOARCH))
	info1, err := os.Stat(cachedBin)
	if err != nil {
		t.Fatalf("expected cached git-mode binary at %s: %v", cachedBin, err)
	}
	if isBootstrapLauncher(cachedBin) {
		t.Fatalf("expected native binary at %s, found shell script", cachedBin)
	}

	// 2. Warm cache hit does not rebuild (mtime unchanged).
	code, stdout, stderr = runLauncher(launcher, env, "{}", "render")
	if code != 0 || strings.TrimSpace(stdout) != "HUD_RENDER:antigravity-hud-git v1" {
		t.Fatalf("warm git-mode render failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	info2, err := os.Stat(cachedBin)
	if err != nil {
		t.Fatal(err)
	}
	if !info1.ModTime().Equal(info2.ModTime()) {
		t.Errorf("expected warm git-mode run to reuse cache without rebuild; mtime changed %v -> %v", info1.ModTime(), info2.ModTime())
	}

	// 3. Updating a Go source file triggers automatic rebuild.
	writeStubGoProject(t, repoDir, "antigravity-hud-git v2")
	future := time.Now().Add(3 * time.Second)
	if err := os.Chtimes(filepath.Join(repoDir, "cmd", "antigravity-hud", "main.go"), future, future); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runLauncher(launcher, env, "", "--version")
	if code != 0 || strings.TrimSpace(stdout) != "antigravity-hud-git v2" {
		t.Fatalf("source-change git-mode rebuild failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// 4. AGY_HUD_FORCE_REBUILD=1 forces rebuild even when sources are older.
	past := time.Now().Add(-10 * time.Second)
	_ = os.Chtimes(filepath.Join(repoDir, "cmd", "antigravity-hud", "main.go"), past, past)
	_ = os.Chtimes(cachedBin, past, past)
	code, stdout, stderr = runLauncher(launcher, append(env, "AGY_HUD_FORCE_REBUILD=1"), "", "--version")
	if code != 0 || strings.TrimSpace(stdout) != "antigravity-hud-git v2" {
		t.Fatalf("AGY_HUD_FORCE_REBUILD=1 failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	infoAfterForce, err := os.Stat(cachedBin)
	if err != nil {
		t.Fatal(err)
	}
	if !infoAfterForce.ModTime().After(past) {
		t.Errorf("expected AGY_HUD_FORCE_REBUILD=1 to replace cached binary (mtime %v not > %v)", infoAfterForce.ModTime(), past)
	}

	// 5. Verify no leftover lock or temp files in bin/.
	entries, err := os.ReadDir(filepath.Join(repoDir, "bin"))
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range entries {
		name := ent.Name()
		if strings.Contains(name, ".tmp.") || strings.Contains(name, ".lock") || strings.Contains(name, ".err.") {
			t.Errorf("unexpected leftover artifact in bin/: %s", name)
		}
	}
}

func TestBootstrapInstalledModeMockReleaseSHA256AndSelfReplace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX launcher tests run on Unix")
	}

	releaseBin := buildStubBinary(t, "antigravity-hud-release 0.1.0")
	tarGz, shaHex := buildReleaseTarGz(t, releaseBin)
	archiveName := fmt.Sprintf("antigravity-hud_0.1.0_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	checksumsBody := fmt.Sprintf("%s  %s\n", shaHex, archiveName)

	cases := []struct {
		name     string
		makeRoot func(home string) string
		withGit  bool
	}{
		{
			name: "no_git_dir",
			makeRoot: func(home string) string {
				return filepath.Join(home, "standalone-plugin")
			},
			withGit: false,
		},
		{
			name: "agy_plugins_dir_with_copied_git",
			makeRoot: func(home string) string {
				// Mirrors `agy plugin install https://github.com/...` which copies `.git/` into
				// `~/.gemini/config/plugins/antigravity-hud/`.
				return filepath.Join(home, ".gemini", "config", "plugins", "antigravity-hud")
			},
			withGit: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := startMockReleaseFixture(t, map[string][]byte{
				archiveName:     tarGz,
				"checksums.txt": []byte(checksumsBody),
			})

			homeDir := t.TempDir()
			dataDir := filepath.Join(homeDir, "plugin-data")
			pluginRoot := tc.makeRoot(homeDir)
			if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
				t.Fatal(err)
			}
			if tc.withGit {
				if err := os.MkdirAll(filepath.Join(pluginRoot, ".git"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644); err != nil {
				t.Fatal(err)
			}
			launcher := filepath.Join(pluginRoot, "bin", "antigravity-hud")
			copyRepoLauncher(t, launcher)

			env := cleanBootstrapEnv(homeDir,
				"PLUGIN_DATA="+dataDir,
				"AGY_HUD_RELEASE_BASE_URL="+fx.baseURL,
			)

			// First run downloads tarball + checksums.txt, verifies SHA-256, caches, and self-replaces!
			code, stdout, stderr := runLauncher(launcher, env, "", "--version")
			if code != 0 || strings.TrimSpace(stdout) != "antigravity-hud-release 0.1.0" {
				t.Fatalf("installed hydration failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if fx.isHTTP && (fx.tarHits.Load() != 1 || fx.sumHits.Load() != 1) {
				t.Errorf("expected 1 tarball hit and 1 checksums.txt hit, got tar=%d sum=%d", fx.tarHits.Load(), fx.sumHits.Load())
			}

			// Verify persistent cache file exists and is native.
			cachedBin := filepath.Join(dataDir, "bin", fmt.Sprintf("antigravity-hud-v0.1.0-%s-%s", runtime.GOOS, runtime.GOARCH))
			if !isExecutableFile(cachedBin) || isBootstrapLauncher(cachedBin) {
				t.Fatalf("expected hydrated native cached binary at %s", cachedBin)
			}

			// Verify bin/antigravity-hud atomically replaced itself with the native binary!
			if !isExecutableFile(launcher) || isBootstrapLauncher(launcher) {
				t.Fatalf("expected %s to be atomically replaced by native binary", launcher)
			}

			// Disable mock server/mirror and verify steady-state invocation runs native directly!
			fx.disable()
			code, stdout, stderr = runLauncher(launcher, env, "{}", "render")
			if code != 0 || strings.TrimSpace(stdout) != "HUD_RENDER:antigravity-hud-release 0.1.0" {
				t.Fatalf("steady-state render failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if fx.isHTTP && (fx.tarHits.Load() != 1 || fx.sumHits.Load() != 1) {
				t.Errorf("expected zero extra HTTP hits after self-replacement, got tar=%d sum=%d", fx.tarHits.Load(), fx.sumHits.Load())
			}
		})
	}
}

func TestBootstrapInstalledModeRejectsBadSHA256AndFallsBackToGoBuild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX launcher tests run on Unix")
	}

	releaseBin := buildStubBinary(t, "antigravity-hud-tampered 0.1.0")
	tarGz, _ := buildReleaseTarGz(t, releaseBin)
	archiveName := fmt.Sprintf("antigravity-hud_0.1.0_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	wrongSHA := strings.Repeat("0", 64)

	fx := startMockReleaseFixture(t, map[string][]byte{
		archiveName:     tarGz,
		"checksums.txt": []byte(fmt.Sprintf("%s  %s\n", wrongSHA, archiveName)),
	})

	// Subtest 1: Tampered checksum WITHOUT Go source -> interactive MUST fail & never replace launcher.
	t.Run("tampered_checksum_without_source_fails", func(t *testing.T) {
		homeDir := t.TempDir()
		dataDir := filepath.Join(homeDir, "plugin-data")
		pluginRoot := filepath.Join(homeDir, "plugin-no-src")
		if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644)
		launcher := filepath.Join(pluginRoot, "bin", "antigravity-hud")
		copyRepoLauncher(t, launcher)

		env := cleanBootstrapEnv(homeDir,
			"PLUGIN_DATA="+dataDir,
			"AGY_HUD_RELEASE_BASE_URL="+fx.baseURL,
		)

		code, stdout, stderr := runLauncher(launcher, env, "", "--version")
		if code == 0 {
			t.Fatalf("expected non-zero exit on SHA-256 mismatch without Go fallback, got code=0 stdout=%q", stdout)
		}
		if !strings.Contains(stderr, "SHA-256 mismatch") {
			t.Errorf("expected SHA-256 mismatch reason on stderr, got %q", stderr)
		}
		if !isBootstrapLauncher(launcher) {
			t.Fatalf("launcher must NOT be overwritten when SHA-256 verification fails")
		}
	})

	// Subtest 2: Tampered checksum WITH Go source -> rejects release & falls back to local `go build`!
	t.Run("tampered_checksum_falls_back_to_go_build", func(t *testing.T) {
		homeDir := t.TempDir()
		dataDir := filepath.Join(homeDir, "plugin-data")
		pluginRoot := filepath.Join(homeDir, ".gemini", "config", "plugins", "antigravity-hud")
		if err := os.MkdirAll(filepath.Join(pluginRoot, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644)
		writeStubGoProject(t, pluginRoot, "antigravity-hud-localbuild 0.1.0")
		launcher := filepath.Join(pluginRoot, "bin", "antigravity-hud")
		copyRepoLauncher(t, launcher)

		env := cleanBootstrapEnv(homeDir,
			"PLUGIN_DATA="+dataDir,
			"AGY_HUD_RELEASE_BASE_URL="+fx.baseURL,
		)

		code, stdout, stderr := runLauncher(launcher, env, "", "--version")
		if code != 0 || strings.TrimSpace(stdout) != "antigravity-hud-localbuild 0.1.0" {
			t.Fatalf("expected Go build fallback after SHA-256 mismatch, got code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if isBootstrapLauncher(launcher) {
			t.Fatalf("expected self-replacement after Go build fallback")
		}
	})

	// Subtest 3: Unreachable release URL -> cleanly falls back to local `go build` and self-replaces!
	t.Run("unreachable_release_falls_back_to_go_build", func(t *testing.T) {
		homeDir := t.TempDir()
		dataDir := filepath.Join(homeDir, "plugin-data")
		pluginRoot := filepath.Join(homeDir, "installed-with-src")
		if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644)
		writeStubGoProject(t, pluginRoot, "antigravity-hud-offlinebuild 0.1.0")
		launcher := filepath.Join(pluginRoot, "bin", "antigravity-hud")
		copyRepoLauncher(t, launcher)

		env := cleanBootstrapEnv(homeDir,
			"PLUGIN_DATA="+dataDir,
			"AGY_HUD_RELEASE_BASE_URL=http://127.0.0.1:1",
		)

		code, stdout, stderr := runLauncher(launcher, env, "", "--version")
		if code != 0 || strings.TrimSpace(stdout) != "antigravity-hud-offlinebuild 0.1.0" {
			t.Fatalf("expected offline Go build fallback, got code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if isBootstrapLauncher(launcher) {
			t.Fatalf("expected self-replacement after offline Go build fallback")
		}
	})
}

func TestBootstrapInstalledModeReadOnlyBinDirUsesCachedBinary(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("read-only dir permission test requires non-root Unix")
	}

	releaseBin := buildStubBinary(t, "antigravity-hud-ro 0.1.0")
	tarGz, shaHex := buildReleaseTarGz(t, releaseBin)
	archiveName := fmt.Sprintf("antigravity-hud_0.1.0_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	fx := startMockReleaseFixture(t, map[string][]byte{
		archiveName:     tarGz,
		"checksums.txt": []byte(fmt.Sprintf("%s  %s\n", shaHex, archiveName)),
	})

	homeDir := t.TempDir()
	dataDir := filepath.Join(homeDir, "plugin-data")
	pluginRoot := filepath.Join(homeDir, "ro-plugin")
	binDir := filepath.Join(pluginRoot, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644)
	launcher := filepath.Join(binDir, "antigravity-hud")
	copyRepoLauncher(t, launcher)

	if err := os.Chmod(binDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(binDir, 0o755) })

	env := cleanBootstrapEnv(homeDir,
		"PLUGIN_DATA="+dataDir,
		"AGY_HUD_RELEASE_BASE_URL="+fx.baseURL,
	)

	// First run downloads to PLUGIN_DATA/bin and executes even though plugin bin/ is read-only.
	code, stdout, stderr := runLauncher(launcher, env, "", "--version")
	if code != 0 || strings.TrimSpace(stdout) != "antigravity-hud-ro 0.1.0" {
		t.Fatalf("read-only bin/ hydration failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !isBootstrapLauncher(launcher) {
		t.Errorf("expected launcher in read-only bin/ to remain shell script")
	}

	// Disable mirror/server; second run MUST hit cached binary with zero re-download!
	prevTar := fx.tarHits.Load()
	fx.disable()
	code, stdout, stderr = runLauncher(launcher, env, "{}", "render")
	if code != 0 || strings.TrimSpace(stdout) != "HUD_RENDER:antigravity-hud-ro 0.1.0" {
		t.Fatalf("read-only cached render failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if fx.isHTTP && fx.tarHits.Load() != prevTar {
		t.Errorf("expected cached run to avoid HTTP hits; before=%d after=%d", prevTar, fx.tarHits.Load())
	}
}

func TestBootstrapCircuitBreakerSafetyAndLocking(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX launcher tests run on Unix")
	}

	// 1. Passive invocations MUST exit 0 quietly when bootstrap fails (no circuit-breaker trip!).
	t.Run("passive_failure_exits_0_quietly", func(t *testing.T) {
		fx := startMockReleaseFixture(t, map[string][]byte{}) // empty -> 404 / file missing

		homeDir := t.TempDir()
		dataDir := filepath.Join(homeDir, "plugin-data")
		pluginRoot := filepath.Join(homeDir, "broken-plugin")
		if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644)
		launcher := filepath.Join(pluginRoot, "bin", "antigravity-hud")
		copyRepoLauncher(t, launcher)

		env := cleanBootstrapEnv(homeDir,
			"PLUGIN_DATA="+dataDir,
			"AGY_HUD_RELEASE_BASE_URL="+fx.baseURL,
		)

		passiveCalls := [][]string{
			{},
			{"render"},
			{"statusline"},
			{"hook", "pre-tool"},
			{"hook", "session-start"},
			{"--preset", "zen"},
		}
		for _, args := range passiveCalls {
			code, stdout, stderr := runLauncher(launcher, env, "{}", args...)
			if code != 0 || stdout != "" || stderr != "" {
				t.Errorf("passive call %v must exit 0 quietly on failure, got code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
			}
		}

		// Interactive invocations MUST exit non-zero with a clear diagnostic on stderr.
		for _, args := range [][]string{{"--version"}, {"-h"}, {"install"}, {"doctor"}} {
			code, _, stderr := runLauncher(launcher, env, "", args...)
			if code == 0 || strings.TrimSpace(stderr) == "" {
				t.Errorf("interactive call %v must fail loudly on bootstrap failure, got code=%d stderr=%q", args, code, stderr)
			}
		}
	})

	// 2. Active lock: passive exits 0 immediately; interactive waits and times out cleanly.
	t.Run("active_lock_passive_exits_0_interactive_times_out", func(t *testing.T) {
		homeDir := t.TempDir()
		dataDir := filepath.Join(homeDir, "plugin-data")
		pluginRoot := filepath.Join(homeDir, "locked-plugin")
		if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644)
		launcher := filepath.Join(pluginRoot, "bin", "antigravity-hud")
		copyRepoLauncher(t, launcher)

		lockDir := filepath.Join(dataDir, "bin", fmt.Sprintf(".bootstrap-v0.1.0-%s-%s.lock", runtime.GOOS, runtime.GOARCH))
		if err := os.MkdirAll(lockDir, 0o755); err != nil {
			t.Fatal(err)
		}

		env := cleanBootstrapEnv(homeDir,
			"PLUGIN_DATA="+dataDir,
			"AGY_HUD_RELEASE_BASE_URL=http://127.0.0.1:1",
			"AGY_HUD_LOCK_WAIT_SECONDS=1",
		)

		start := time.Now()
		code, stdout, stderr := runLauncher(launcher, env, "{}", "render")
		elapsed := time.Since(start)
		if code != 0 || stdout != "" || stderr != "" {
			t.Fatalf("passive render under active lock must exit 0 quietly, got code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if elapsed > 2*time.Second {
			t.Errorf("passive render under active lock should return immediately, took %v", elapsed)
		}

		code, stdout, stderr = runLauncher(launcher, env, "{}", "hook", "post-tool")
		if code != 0 || stdout != "" || stderr != "" {
			t.Fatalf("passive hook under active lock must exit 0 quietly, got code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}

		code, _, stderr = runLauncher(launcher, env, "", "--version")
		if code == 0 || !strings.Contains(stderr, "timed out waiting") {
			t.Fatalf("interactive --version under active lock should time out cleanly, got code=%d stderr=%q", code, stderr)
		}
	})

	// 3. Stale lock (>60s old) is automatically evicted so hydration succeeds.
	t.Run("stale_lock_over_60s_evicted", func(t *testing.T) {
		releaseBin := buildStubBinary(t, "antigravity-hud-staleok 0.1.0")
		tarGz, shaHex := buildReleaseTarGz(t, releaseBin)
		archiveName := fmt.Sprintf("antigravity-hud_0.1.0_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
		fx := startMockReleaseFixture(t, map[string][]byte{
			archiveName:     tarGz,
			"checksums.txt": []byte(fmt.Sprintf("%s  %s\n", shaHex, archiveName)),
		})

		homeDir := t.TempDir()
		dataDir := filepath.Join(homeDir, "plugin-data")
		pluginRoot := filepath.Join(homeDir, "stale-lock-plugin")
		if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644)
		launcher := filepath.Join(pluginRoot, "bin", "antigravity-hud")
		copyRepoLauncher(t, launcher)

		lockDir := filepath.Join(dataDir, "bin", fmt.Sprintf(".bootstrap-v0.1.0-%s-%s.lock", runtime.GOOS, runtime.GOARCH))
		if err := os.MkdirAll(lockDir, 0o755); err != nil {
			t.Fatal(err)
		}
		staleTime := time.Now().Add(-120 * time.Second)
		if err := os.Chtimes(lockDir, staleTime, staleTime); err != nil {
			t.Fatal(err)
		}

		env := cleanBootstrapEnv(homeDir,
			"PLUGIN_DATA="+dataDir,
			"AGY_HUD_RELEASE_BASE_URL="+fx.baseURL,
		)

		code, stdout, stderr := runLauncher(launcher, env, "", "--version")
		if code != 0 || strings.TrimSpace(stdout) != "antigravity-hud-staleok 0.1.0" {
			t.Fatalf("expected stale lock (>60s) to be evicted and hydrate cleanly, got code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if _, err := os.Stat(lockDir); !os.IsNotExist(err) {
			t.Errorf("expected lock directory removed after completion, stat err=%v", err)
		}
	})

	// 4. Interactive command waits for an active lock that releases mid-flight, then succeeds.
	t.Run("interactive_waits_for_released_lock_and_succeeds", func(t *testing.T) {
		releaseBin := buildStubBinary(t, "antigravity-hud-waitok 0.1.0")
		tarGz, shaHex := buildReleaseTarGz(t, releaseBin)
		archiveName := fmt.Sprintf("antigravity-hud_0.1.0_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
		fx := startMockReleaseFixture(t, map[string][]byte{
			archiveName:     tarGz,
			"checksums.txt": []byte(fmt.Sprintf("%s  %s\n", shaHex, archiveName)),
		})

		homeDir := t.TempDir()
		dataDir := filepath.Join(homeDir, "plugin-data")
		pluginRoot := filepath.Join(homeDir, "wait-lock-plugin")
		if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644)
		launcher := filepath.Join(pluginRoot, "bin", "antigravity-hud")
		copyRepoLauncher(t, launcher)

		lockDir := filepath.Join(dataDir, "bin", fmt.Sprintf(".bootstrap-v0.1.0-%s-%s.lock", runtime.GOOS, runtime.GOARCH))
		if err := os.MkdirAll(lockDir, 0o755); err != nil {
			t.Fatal(err)
		}

		go func() {
			time.Sleep(450 * time.Millisecond)
			_ = os.RemoveAll(lockDir)
		}()

		env := cleanBootstrapEnv(homeDir,
			"PLUGIN_DATA="+dataDir,
			"AGY_HUD_RELEASE_BASE_URL="+fx.baseURL,
			"AGY_HUD_LOCK_WAIT_SECONDS=5",
		)

		code, stdout, stderr := runLauncher(launcher, env, "", "--version")
		if code != 0 || strings.TrimSpace(stdout) != "antigravity-hud-waitok 0.1.0" {
			t.Fatalf("expected interactive command to succeed once lock released, got code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})
}
