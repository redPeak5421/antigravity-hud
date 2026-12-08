package updater

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

const (
	// DefaultRepo is the canonical GitHub repository slug for antigravity-hud.
	DefaultRepo = "redpeak5421/antigravity-hud"
	// DefaultGitHubAPIBase is the default GitHub REST API origin.
	DefaultGitHubAPIBase = "https://api.github.com"
	// DefaultGitHubWebBase is the default GitHub web origin for release downloads and redirects.
	DefaultGitHubWebBase = "https://github.com"
	// DefaultGitHubRawBase is the default raw.githubusercontent.com origin.
	DefaultGitHubRawBase = "https://raw.githubusercontent.com"
	// PluginArchiveName is the release asset containing plugin.json, hooks.json, skills/, assets/, docs/.
	PluginArchiveName = "antigravity-hud-plugin.zip"
	// ChecksumsFilename is the SHA-256 manifest attached to every GitHub release.
	ChecksumsFilename = "checksums.txt"

	maxAPIBodyBytes = 4 << 20 // 4 MiB
)

// Options configures online update checking and execution.
type Options struct {
	// Repo is the GitHub repository slug ("owner/repo"). Defaults to $AGY_HUD_REPO or DefaultRepo.
	Repo string
	// CheckOnly checks remote metadata and writes update-check.json without modifying installed files.
	CheckOnly bool
	// Version pins a specific release SemVer tag (with or without leading "v").
	Version string
	// Main updates directly from the repository's main branch instead of GitHub Releases.
	Main bool
	// Force reinstalls even when up to date, allows downgrades, or replaces a binary inside a git checkout.
	Force bool

	// Optional overrides (primarily for env wiring and offline/hermetic testing).
	GitHubAPIBase  string
	GitHubWebBase  string
	GitHubRawBase  string
	ReleaseBaseURL string
	MainTarballURL string
	GOOS           string
	GOARCH         string
	ExecutablePath string
	AgyPath        string
	DisableAgyCLI  bool
	HTTPTransport  http.RoundTripper
	CachePath      string
}

// Result is the structured outcome emitted by Run (and serialized by `update --json`).
type Result struct {
	Repo                 string `json:"repo"`
	Source               string `json:"source"` // "release" or "main"
	Method               string `json:"method"` // "check", "release", "agy-plugin", "main-tarball", "noop"
	CheckOnly            bool   `json:"check_only"`
	CurrentVersion       string `json:"current_version"`
	PluginVersion        string `json:"plugin_version,omitempty"`
	TargetVersion        string `json:"target_version,omitempty"`
	LatestVersion        string `json:"latest_version,omitempty"`
	Tag                  string `json:"tag,omitempty"`
	ReleaseURL           string `json:"release_url,omitempty"`
	UpdateAvailable      bool   `json:"update_available"`
	Updated              bool   `json:"updated"`
	UpToDate             bool   `json:"up_to_date"`
	NoReleasesYet        bool   `json:"no_releases_yet,omitempty"`
	FallbackToMain       bool   `json:"fallback_to_main,omitempty"`
	RateLimitFallback    bool   `json:"rate_limit_fallback,omitempty"`
	SHA256Verified       bool   `json:"sha256_verified,omitempty"`
	BinaryArchive        string `json:"binary_archive,omitempty"`
	BinarySHA256         string `json:"binary_sha256,omitempty"`
	PluginArchive        string `json:"plugin_archive,omitempty"`
	PluginSHA256         string `json:"plugin_sha256,omitempty"`
	PluginDir            string `json:"plugin_dir,omitempty"`
	PluginUpdated        bool   `json:"plugin_updated,omitempty"`
	BinaryPath           string `json:"binary_path,omitempty"`
	BinaryUpdated        bool   `json:"binary_updated,omitempty"`
	StandaloneBinaryPath string `json:"standalone_binary_path,omitempty"`
	CachedBinaryPath     string `json:"cached_binary_path,omitempty"`
	CachePath            string `json:"cache_path,omitempty"`
	CheckedAt            string `json:"checked_at"`
	Message              string `json:"message"`
}

// UpdateCheckCache is persisted at <CacheDir()>/update-check.json after `--check` or `update`
// so `antigravity-hud doctor` can passively surface update status with zero network calls.
type UpdateCheckCache struct {
	CheckedAt       time.Time `json:"checked_at"`
	Repo            string    `json:"repo"`
	Source          string    `json:"source"`
	CurrentVersion  string    `json:"current_version"`
	PluginVersion   string    `json:"plugin_version,omitempty"`
	LatestVersion   string    `json:"latest_version,omitempty"`
	ReleaseURL      string    `json:"release_url,omitempty"`
	UpdateAvailable bool      `json:"update_available"`
	NoReleasesYet   bool      `json:"no_releases_yet,omitempty"`
}

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	HTMLURL     string        `json:"html_url"`
	PublishedAt string        `json:"published_at"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	Assets      []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type pluginManifest struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type httpStatusError struct {
	URL        string
	StatusCode int
	Status     string
	Body       string
}

func (e *httpStatusError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("HTTP %d from %s: %s", e.StatusCode, e.URL, e.Body)
	}
	return fmt.Sprintf("HTTP %d (%s) from %s", e.StatusCode, e.Status, e.URL)
}

func isRateLimitStatus(code int) bool {
	return code == http.StatusForbidden || code == http.StatusTooManyRequests
}

// ReadUpdateCheckCache reads <CacheDir()>/update-check.json (or an explicit path) without network I/O.
func ReadUpdateCheckCache(paths ...string) (*UpdateCheckCache, error) {
	p := core.UpdateCheckCachePath()
	if len(paths) > 0 && strings.TrimSpace(paths[0]) != "" {
		p = paths[0]
	}
	var c UpdateCheckCache
	if err := core.ReadJSONSafe(p, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// WriteUpdateCheckCache atomically writes cache to path (or core.UpdateCheckCachePath() if empty).
func WriteUpdateCheckCache(path string, cache UpdateCheckCache) error {
	if strings.TrimSpace(path) == "" {
		path = core.UpdateCheckCachePath()
	}
	return core.WriteJSONAtomic(path, cache)
}

// ValidateRepo validates a GitHub "owner/repo" slug.
func ValidateRepo(repo string) (string, error) {
	r := strings.TrimSpace(repo)
	parts := strings.Split(r, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("invalid repository %q (expected owner/repo)", repo)
	}
	for _, part := range parts {
		if part == "." || part == ".." || strings.Contains(part, "..") {
			return "", fmt.Errorf("invalid repository %q", repo)
		}
		for i := 0; i < len(part); i++ {
			c := part[i]
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.') {
				return "", fmt.Errorf("invalid character %q in repository %q", c, repo)
			}
		}
	}
	return r, nil
}

// ResolveRepo resolves the target GitHub repository from explicit flag, $AGY_HUD_REPO, or DefaultRepo.
func ResolveRepo(explicit string) (string, error) {
	raw := strings.TrimSpace(explicit)
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("AGY_HUD_REPO"))
	}
	if raw == "" {
		raw = DefaultRepo
	}
	return ValidateRepo(raw)
}

// Run executes an update check or verified atomic update against GitHub Releases or the main branch.
func Run(ctx context.Context, opts Options) (*Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.Main && strings.TrimSpace(opts.Version) != "" {
		return nil, errors.New("cannot combine --main with --version")
	}

	repo, err := ResolveRepo(opts.Repo)
	if err != nil {
		return nil, err
	}

	env := newRuntimeEnv(opts, repo)
	now := time.Now().UTC()

	res := &Result{
		Repo:           repo,
		Source:         "release",
		CheckOnly:      opts.CheckOnly,
		CurrentVersion: env.currentVer,
		PluginVersion:  env.pluginVer,
		CheckedAt:      now.Format(time.RFC3339),
	}
	if env.pluginExists {
		res.PluginDir = env.pluginDir
	}

	// Explicit --main branch flow.
	if opts.Main {
		res.Source = "main"
		if opts.CheckOnly {
			return env.checkMain(ctx, res, now)
		}
		return env.runMainUpdate(ctx, opts, res, now)
	}

	// Release flow: latest or pinned --version.
	rel, rateFallback, noReleases, err := env.resolveRelease(ctx, opts)
	if err != nil {
		return nil, err
	}
	res.RateLimitFallback = rateFallback

	if noReleases {
		res.NoReleasesYet = true
		res.Source = "main"
		if opts.CheckOnly {
			return env.checkMainNoReleases(ctx, res, now)
		}
		res.FallbackToMain = true
		return env.runMainUpdate(ctx, opts, res, now)
	}

	targetVer := NormalizeVersion(rel.TagName)
	if _, err := ParseSemVer(targetVer); err != nil {
		return nil, fmt.Errorf("invalid release version %q from tag %q: %w", targetVer, rel.TagName, err)
	}

	res.Tag = rel.TagName
	if !strings.HasPrefix(res.Tag, "v") {
		res.Tag = "v" + targetVer
	}
	res.TargetVersion = targetVer
	res.LatestVersion = targetVer
	res.ReleaseURL = rel.HTMLURL
	if res.ReleaseURL == "" {
		res.ReleaseURL = fmt.Sprintf("%s/%s/releases/tag/%s", env.webBase, repo, res.Tag)
	}

	needsUpdate, binaryOutdated, pluginOutdated, err := NeedsUpdate(env.currentVer, env.pluginVer, targetVer)
	if err != nil {
		return nil, err
	}
	res.UpdateAvailable = needsUpdate
	res.UpToDate = !needsUpdate

	if opts.CheckOnly {
		res.Method = "check"
		res.Message = formatCheckMessage(res, binaryOutdated, pluginOutdated)
		env.persistCache(res, now, env.currentVer, env.pluginVer)
		return res, nil
	}

	if !needsUpdate && !opts.Force {
		res.Method = "noop"
		eff := EffectiveInstalledVersion(env.currentVer, env.pluginVer)
		if cmp, cErr := CompareVersionStrings(eff, targetVer); cErr == nil && cmp > 0 {
			res.Message = fmt.Sprintf("%s v%s is newer than target v%s (pass --force to downgrade)", core.PluginName, eff, targetVer)
		} else {
			res.Message = fmt.Sprintf("%s v%s is already up to date (pass --force to reinstall)", core.PluginName, targetVer)
		}
		env.persistCache(res, now, env.currentVer, env.pluginVer)
		return res, nil
	}

	return env.runReleaseUpdate(ctx, opts, rel, res, now)
}

type runtimeEnv struct {
	repo           string
	apiBase        string
	webBase        string
	rawBase        string
	releaseBaseURL string
	mainTarballURL string
	goos           string
	goarch         string
	pluginDir      string
	pluginExists   bool
	currentVer     string
	pluginVer      string
	cachePath      string
	token          string
	allowedAuth    map[string]struct{}
	client         *http.Client
	noRedirClient  *http.Client
	opts           Options
}

func newRuntimeEnv(opts Options, repo string) *runtimeEnv {
	apiBase := strings.TrimSpace(opts.GitHubAPIBase)
	if apiBase == "" {
		apiBase = strings.TrimSpace(os.Getenv("AGY_HUD_GITHUB_API_URL"))
	}
	if apiBase == "" {
		apiBase = DefaultGitHubAPIBase
	}
	apiBase = strings.TrimRight(apiBase, "/")

	webBase := strings.TrimSpace(opts.GitHubWebBase)
	if webBase == "" {
		webBase = DefaultGitHubWebBase
	}
	webBase = strings.TrimRight(webBase, "/")

	rawBase := strings.TrimSpace(opts.GitHubRawBase)
	if rawBase == "" {
		rawBase = DefaultGitHubRawBase
	}
	rawBase = strings.TrimRight(rawBase, "/")

	releaseBaseURL := strings.TrimSpace(opts.ReleaseBaseURL)
	if releaseBaseURL == "" {
		releaseBaseURL = strings.TrimSpace(os.Getenv("AGY_HUD_RELEASE_BASE_URL"))
	}
	releaseBaseURL = strings.TrimRight(releaseBaseURL, "/")

	mainTarballURL := strings.TrimSpace(opts.MainTarballURL)
	if mainTarballURL == "" {
		mainTarballURL = strings.TrimSpace(os.Getenv("AGY_HUD_MAIN_TARBALL_URL"))
	}

	goos := strings.TrimSpace(opts.GOOS)
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := strings.TrimSpace(opts.GOARCH)
	if goarch == "" {
		goarch = runtime.GOARCH
	}

	pluginDir := core.PluginInstallDir()
	pluginExists := false
	if info, err := os.Stat(pluginDir); err == nil && info.IsDir() {
		pluginExists = true
	}

	currentVer := NormalizeVersion(core.Version)
	pluginVer := ""
	if pluginExists {
		pluginVer = readPluginManifestVersion(filepath.Join(pluginDir, "plugin.json"))
	}

	cachePath := strings.TrimSpace(opts.CachePath)
	if cachePath == "" {
		cachePath = core.UpdateCheckCachePath()
	}

	token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
	if token == "" {
		token = strings.TrimSpace(os.Getenv("GH_TOKEN"))
	}

	allowedAuth := map[string]struct{}{
		"api.github.com":            {},
		"github.com":                {},
		"raw.githubusercontent.com": {},
		"uploads.github.com":        {},
		"objects.githubusercontent.com": {},
	}
	for _, raw := range []string{apiBase, webBase, rawBase, releaseBaseURL, mainTarballURL} {
		if u, err := url.Parse(raw); err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") {
			allowedAuth[strings.ToLower(u.Host)] = struct{}{}
		}
	}

	baseRT := opts.HTTPTransport
	if baseRT == nil {
		baseRT = &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			ForceAttemptHTTP2:   true,
			MaxIdleConns:        10,
			IdleConnTimeout:     30 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second,
		}
	}
	rt := &fileAwareTransport{base: baseRT}

	env := &runtimeEnv{
		repo:           repo,
		apiBase:        apiBase,
		webBase:        webBase,
		rawBase:        rawBase,
		releaseBaseURL: releaseBaseURL,
		mainTarballURL: mainTarballURL,
		goos:           goos,
		goarch:         goarch,
		pluginDir:      pluginDir,
		pluginExists:   pluginExists,
		currentVer:     currentVer,
		pluginVer:      pluginVer,
		cachePath:      cachePath,
		token:          token,
		allowedAuth:    allowedAuth,
		opts:           opts,
	}

	env.client = &http.Client{
		Transport: rt,
		Timeout:   120 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			// Never leak GitHub auth tokens to unrelated redirect hosts.
			if _, ok := env.allowedAuth[strings.ToLower(req.URL.Host)]; !ok {
				req.Header.Del("Authorization")
			}
			return nil
		},
	}

	env.noRedirClient = &http.Client{
		Transport: rt,
		Timeout:   20 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	return env
}

// fileAwareTransport dispatches file:// URLs to local disk and all other schemes to base.
type fileAwareTransport struct {
	base http.RoundTripper
}

func (t *fileAwareTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, errors.New("nil HTTP request or URL")
	}
	scheme := strings.ToLower(req.URL.Scheme)
	switch scheme {
	case "file":
		return roundTripFileURL(req)
	case "http", "https":
		return t.base.RoundTrip(req)
	default:
		return nil, fmt.Errorf("unsupported URL scheme %q in %s", req.URL.Scheme, req.URL.String())
	}
}

func roundTripFileURL(req *http.Request) (*http.Response, error) {
	localPath, err := fileURLToPath(req.URL)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(localPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Status:     "404 Not Found",
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("not found")),
				Request:    req,
			}, nil
		}
		if errors.Is(err, os.ErrPermission) {
			return &http.Response{
				StatusCode: http.StatusForbidden,
				Status:     "403 Forbidden",
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("permission denied")),
				Request:    req,
			}, nil
		}
		return nil, err
	}
	if info.IsDir() {
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Status:     "404 Not Found",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("is a directory")),
			Request:    req,
		}, nil
	}
	f, err := os.Open(localPath)
	if err != nil {
		return nil, err
	}
	hdr := make(http.Header)
	if strings.HasSuffix(strings.ToLower(localPath), ".json") {
		hdr.Set("Content-Type", "application/json")
	} else {
		hdr.Set("Content-Type", "application/octet-stream")
	}
	return &http.Response{
		StatusCode:    http.StatusOK,
		Status:        "200 OK",
		Header:        hdr,
		ContentLength: info.Size(),
		Body:          f,
		Request:       req,
	}, nil
}

func fileURLToPath(u *url.URL) (string, error) {
	if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		return "", fmt.Errorf("unsupported file URL host %q", u.Host)
	}
	p := u.Path
	if strings.ContainsRune(p, 0) {
		return "", errors.New("file URL contains NUL byte")
	}
	// On Windows, file:///C:/foo has leading slash before drive letter.
	if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p), nil
}

func isFileURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && strings.EqualFold(u.Scheme, "file")
}

func (e *runtimeEnv) newRequest(ctx context.Context, rawURL string, isAPI bool) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", fmt.Sprintf("%s/%s", core.PluginName, e.currentVer))
	if isAPI {
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	}
	if e.token != "" {
		if _, ok := e.allowedAuth[strings.ToLower(req.URL.Host)]; ok {
			req.Header.Set("Authorization", "Bearer "+e.token)
		}
	}
	return req, nil
}

func (e *runtimeEnv) getBytes(ctx context.Context, rawURL string, maxBytes int64, isAPI bool) ([]byte, int, error) {
	req, err := e.newRequest(ctx, rawURL, isAPI)
	if err != nil {
		return nil, 0, err
	}
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if int64(len(body)) > maxBytes {
		return nil, resp.StatusCode, fmt.Errorf("response from %s exceeds %d byte limit", rawURL, maxBytes)
	}
	if resp.StatusCode != http.StatusOK {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 256 {
			snippet = snippet[:256] + "..."
		}
		return body, resp.StatusCode, &httpStatusError{
			URL:        rawURL,
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			Body:       snippet,
		}
	}
	return body, resp.StatusCode, nil
}

func (e *runtimeEnv) downloadToFile(ctx context.Context, rawURL, destPath string, maxBytes int64) error {
	req, err := e.newRequest(ctx, rawURL, false)
	if err != nil {
		return err
	}
	resp, err := e.client.Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", rawURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return &httpStatusError{
			URL:        rawURL,
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			Body:       strings.TrimSpace(string(snippet)),
		}
	}
	if resp.ContentLength > maxBytes {
		return fmt.Errorf("download %s exceeds %d byte size limit (%d bytes)", rawURL, maxBytes, resp.ContentLength)
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		_ = f.Close()
		_ = os.Remove(destPath)
		return fmt.Errorf("read %s: %w", rawURL, err)
	}
	if n > maxBytes {
		_ = f.Close()
		_ = os.Remove(destPath)
		return fmt.Errorf("download %s exceeds %d byte size limit", rawURL, maxBytes)
	}
	if err := f.Close(); err != nil {
		return err
	}
	return nil
}

func (e *runtimeEnv) resolveRelease(ctx context.Context, opts Options) (*githubRelease, bool, bool, error) {
	// Pinned release mode: --version <ver>.
	if strings.TrimSpace(opts.Version) != "" {
		ver, err := ParseSemVer(opts.Version)
		if err != nil {
			return nil, false, false, fmt.Errorf("invalid --version %q: %w", opts.Version, err)
		}
		tag := "v" + ver.String()

		// Offline shortcut: if AGY_HUD_RELEASE_BASE_URL is a local file:// URL and no GitHub API mock was provided,
		// avoid hitting real api.github.com for a pinned local version.
		if isFileURL(e.releaseBaseURL) && !isFileURL(e.apiBase) && e.opts.HTTPTransport == nil &&
			strings.TrimSpace(e.opts.GitHubAPIBase) == "" && strings.TrimSpace(os.Getenv("AGY_HUD_GITHUB_API_URL")) == "" {
			return &githubRelease{
				TagName: tag,
				HTMLURL: fmt.Sprintf("%s/%s/releases/tag/%s", e.webBase, e.repo, tag),
			}, false, false, nil
		}

		rel, statusCode, err := e.fetchReleaseJSON(ctx, fmt.Sprintf("/repos/%s/releases/tags/%s", e.repo, tag))
		if err == nil {
			if strings.TrimSpace(rel.TagName) == "" {
				rel.TagName = tag
			}
			return rel, false, false, nil
		}
		if isRateLimitStatus(statusCode) {
			// API rate-limited: synthesize release metadata and download directly from release base URL.
			return &githubRelease{
				TagName: tag,
				HTMLURL: fmt.Sprintf("%s/%s/releases/tag/%s", e.webBase, e.repo, tag),
			}, true, false, nil
		}
		if statusCode == http.StatusNotFound {
			return nil, false, false, fmt.Errorf("release %s not found in %s", tag, e.repo)
		}
		return nil, false, false, fmt.Errorf("resolve release %s: %w", tag, err)
	}

	// Latest release mode.
	rel, statusCode, err := e.fetchReleaseJSON(ctx, fmt.Sprintf("/repos/%s/releases/latest", e.repo))
	if err == nil {
		if strings.TrimSpace(rel.TagName) == "" {
			return nil, false, false, errors.New("GitHub release metadata missing tag_name")
		}
		return rel, false, false, nil
	}
	if statusCode == http.StatusNotFound {
		return nil, false, true, nil
	}
	if isRateLimitStatus(statusCode) {
		tag, htmlURL, noRel, fbErr := e.resolveLatestViaRedirect(ctx)
		if fbErr != nil {
			return nil, true, false, fmt.Errorf("GitHub API rate-limited (HTTP %d) and redirect fallback failed: %w", statusCode, fbErr)
		}
		if noRel {
			return nil, true, true, nil
		}
		return &githubRelease{
			TagName: tag,
			HTMLURL: htmlURL,
		}, true, false, nil
	}
	return nil, false, false, fmt.Errorf("query latest release: %w", err)
}

func (e *runtimeEnv) fetchReleaseJSON(ctx context.Context, apiPath string) (*githubRelease, int, error) {
	candidates := []string{e.apiBase + apiPath}

	// Support file:// mocks pointing either at a directory mirroring GitHub API paths
	// (with or without .json extension) or directly at a single JSON file.
	if isFileURL(e.apiBase) {
		if u, err := url.Parse(e.apiBase); err == nil {
			if local, pErr := fileURLToPath(u); pErr == nil {
				if info, sErr := os.Stat(local); sErr == nil && info.Mode().IsRegular() {
					candidates = []string{e.apiBase}
				} else {
					candidates = append(candidates, e.apiBase+apiPath+".json")
				}
			}
		}
	}

	var lastStatus int
	var lastErr error
	for _, u := range candidates {
		body, code, err := e.getBytes(ctx, u, maxAPIBodyBytes, true)
		if err != nil {
			lastStatus = code
			lastErr = err
			if code == http.StatusNotFound {
				continue
			}
			return nil, code, err
		}
		var rel githubRelease
		if jErr := json.Unmarshal(body, &rel); jErr != nil {
			return nil, http.StatusOK, fmt.Errorf("parse release JSON from %s: %w", u, jErr)
		}
		return &rel, http.StatusOK, nil
	}
	return nil, lastStatus, lastErr
}

func (e *runtimeEnv) resolveLatestViaRedirect(ctx context.Context) (tag string, htmlURL string, noReleases bool, err error) {
	probeURL := fmt.Sprintf("%s/%s/releases/latest", e.webBase, e.repo)
	req, err := e.newRequest(ctx, probeURL, false)
	if err != nil {
		return "", "", false, err
	}
	resp, err := e.noRedirClient.Do(req)
	if err != nil {
		return "", "", false, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode == http.StatusNotFound {
		return "", "", true, nil
	}
	if resp.StatusCode < 300 || resp.StatusCode >= 400 {
		return "", "", false, fmt.Errorf("expected redirect from %s, got HTTP %d", probeURL, resp.StatusCode)
	}
	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if loc == "" {
		return "", "", false, fmt.Errorf("redirect response from %s missing Location header", probeURL)
	}

	parsedLoc, err := resp.Request.URL.Parse(loc)
	if err != nil {
		return "", "", false, fmt.Errorf("parse redirect Location %q: %w", loc, err)
	}
	const marker = "/releases/tag/"
	idx := strings.Index(parsedLoc.Path, marker)
	if idx < 0 {
		// GitHub redirects /releases/latest -> /releases when a repository has no releases yet.
		if strings.HasSuffix(strings.TrimRight(parsedLoc.Path, "/"), "/releases") {
			return "", "", true, nil
		}
		return "", "", false, fmt.Errorf("redirect Location %q does not contain %s", loc, marker)
	}
	rawTag := strings.Trim(parsedLoc.Path[idx+len(marker):], "/")
	if slash := strings.IndexByte(rawTag, '/'); slash >= 0 {
		rawTag = rawTag[:slash]
	}
	if unesc, uErr := url.PathUnescape(rawTag); uErr == nil {
		rawTag = unesc
	}
	if rawTag == "" {
		return "", "", false, fmt.Errorf("empty tag in redirect Location %q", loc)
	}
	return rawTag, parsedLoc.String(), false, nil
}

func (e *runtimeEnv) fetchMainPluginVersion(ctx context.Context) (string, error) {
	// 1. If a local file:// main tarball is configured, read plugin.json straight from it without network I/O.
	if isFileURL(e.mainTarballURL) {
		if u, err := url.Parse(e.mainTarballURL); err == nil {
			if localPath, pErr := fileURLToPath(u); pErr == nil {
				if raw, rErr := ReadPluginJSONFromTarGz(localPath); rErr == nil {
					if v := parsePluginManifestVersionBytes(raw); v != "" {
						return v, nil
					}
				}
			}
		}
	}

	// 2. If API base is a local file:// directory, check local raw plugin.json candidates before hitting network.
	if isFileURL(e.apiBase) && strings.TrimSpace(e.opts.GitHubRawBase) == "" {
		if u, err := url.Parse(e.apiBase); err == nil {
			if baseLocal, pErr := fileURLToPath(u); pErr == nil {
				if info, sErr := os.Stat(baseLocal); sErr == nil && info.IsDir() {
					for _, relPath := range []string{
						filepath.Join(baseLocal, "raw", filepath.FromSlash(e.repo), "main", "plugin.json"),
						filepath.Join(baseLocal, "plugin.json"),
					} {
						if v := readPluginManifestVersion(relPath); v != "" {
							return v, nil
						}
					}
					return "", os.ErrNotExist
				}
			}
		}
	}

	rawURL := fmt.Sprintf("%s/%s/main/plugin.json", e.rawBase, e.repo)
	body, _, err := e.getBytes(ctx, rawURL, maxAPIBodyBytes, false)
	if err != nil {
		return "", err
	}
	ver := parsePluginManifestVersionBytes(body)
	if ver == "" {
		return "", fmt.Errorf("plugin.json at %s missing version field", rawURL)
	}
	return ver, nil
}

func (e *runtimeEnv) checkMain(ctx context.Context, res *Result, now time.Time) (*Result, error) {
	res.Method = "check"
	mainVer, err := e.fetchMainPluginVersion(ctx)
	if err != nil {
		return nil, fmt.Errorf("check main branch plugin.json: %w", err)
	}
	res.TargetVersion = mainVer
	res.LatestVersion = mainVer
	res.ReleaseURL = fmt.Sprintf("%s/%s/tree/main", e.webBase, e.repo)

	needs, binOut, plugOut, nErr := NeedsUpdate(e.currentVer, e.pluginVer, mainVer)
	if nErr == nil {
		res.UpdateAvailable = needs
		res.UpToDate = !needs
	}
	if res.UpdateAvailable {
		res.Message = fmt.Sprintf("main branch has v%s (%s); run 'antigravity-hud update --main' to update", mainVer, formatDriftDetail(e.currentVer, e.pluginVer, binOut, plugOut))
	} else {
		res.Message = fmt.Sprintf("main branch is at v%s (installed v%s); run 'antigravity-hud update --main' to pull latest main commits", mainVer, e.currentVer)
	}
	e.persistCache(res, now, e.currentVer, e.pluginVer)
	return res, nil
}

func (e *runtimeEnv) checkMainNoReleases(ctx context.Context, res *Result, now time.Time) (*Result, error) {
	res.Method = "check"
	res.ReleaseURL = fmt.Sprintf("%s/%s/tree/main", e.webBase, e.repo)

	mainVer, err := e.fetchMainPluginVersion(ctx)
	if err == nil && mainVer != "" {
		res.TargetVersion = mainVer
		res.LatestVersion = mainVer
		if needs, _, _, nErr := NeedsUpdate(e.currentVer, e.pluginVer, mainVer); nErr == nil {
			res.UpdateAvailable = needs
			res.UpToDate = !needs
		}
		res.Message = fmt.Sprintf("no published GitHub releases yet for %s (main branch is v%s); run 'antigravity-hud update --main' to update from main", e.repo, mainVer)
	} else {
		res.UpToDate = false
		res.Message = fmt.Sprintf("no published GitHub releases yet for %s; run 'antigravity-hud update --main' to update from main", e.repo)
	}
	e.persistCache(res, now, e.currentVer, e.pluginVer)
	return res, nil
}

func (e *runtimeEnv) assetURL(rel *githubRelease, filename string) string {
	if e.releaseBaseURL != "" {
		return e.releaseBaseURL + "/" + filename
	}
	if rel != nil {
		for _, a := range rel.Assets {
			if a.Name == filename && strings.TrimSpace(a.BrowserDownloadURL) != "" {
				return strings.TrimSpace(a.BrowserDownloadURL)
			}
		}
	}
	tag := ""
	if rel != nil {
		tag = rel.TagName
	}
	if tag == "" {
		tag = "v" + e.currentVer
	}
	return fmt.Sprintf("%s/%s/releases/download/%s/%s", e.webBase, e.repo, tag, filename)
}

func (e *runtimeEnv) runReleaseUpdate(ctx context.Context, opts Options, rel *githubRelease, res *Result, now time.Time) (*Result, error) {
	targetVer := res.TargetVersion
	binName := binaryFilenameFor(e.goos)
	binArchive := binaryArchiveNameFor(targetVer, e.goos, e.goarch)
	res.Method = "release"
	res.BinaryArchive = binArchive

	// Check target installation locations up front before downloading large archives.
	standaloneExe, skipReason := e.resolveStandaloneTarget(opts)
	if !e.pluginExists && standaloneExe == "" {
		if skipReason != "" {
			return nil, fmt.Errorf("cannot update: no installed plugin at %s and %s", e.pluginDir, skipReason)
		}
		return nil, fmt.Errorf("cannot update: no installed plugin at %s and no replaceable executable found", e.pluginDir)
	}

	// 1. Download and parse checksums.txt.
	checksumsURL := e.assetURL(rel, ChecksumsFilename)
	checksumsRaw, _, err := e.getBytes(ctx, checksumsURL, MaxChecksumBytes, false)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", ChecksumsFilename, err)
	}
	checksums, err := ParseChecksums(checksumsRaw)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", ChecksumsFilename, err)
	}

	expectedBinSHA, ok := checksums[binArchive]
	if !ok {
		return nil, fmt.Errorf("%s does not contain SHA-256 checksum for %s", ChecksumsFilename, binArchive)
	}
	var expectedPluginSHA string
	if e.pluginExists {
		expectedPluginSHA, ok = checksums[PluginArchiveName]
		if !ok {
			return nil, fmt.Errorf("%s does not contain SHA-256 checksum for %s", ChecksumsFilename, PluginArchiveName)
		}
	}

	workDir, err := os.MkdirTemp("", "antigravity-hud-update-*")
	if err != nil {
		return nil, fmt.Errorf("create temp workspace: %w", err)
	}
	defer os.RemoveAll(workDir)

	// 2. Download binary archive & verify SHA-256 BEFORE extraction.
	binArchivePath := filepath.Join(workDir, binArchive)
	if err := e.downloadToFile(ctx, e.assetURL(rel, binArchive), binArchivePath, MaxArchiveBytes); err != nil {
		return nil, fmt.Errorf("download %s: %w", binArchive, err)
	}
	actualBinSHA, err := VerifyFileSHA256(binArchivePath, expectedBinSHA)
	if err != nil {
		return nil, fmt.Errorf("verify %s: %w", binArchive, err)
	}
	res.BinarySHA256 = actualBinSHA

	// 3. Extract binary (0755) & run `--version` sanity check on Unix.
	extractedBin := filepath.Join(workDir, "extracted", binName)
	if e.goos == "windows" {
		err = ExtractBinaryFromZip(binArchivePath, extractedBin, binName)
	} else {
		err = ExtractBinaryFromTarGz(binArchivePath, extractedBin, binName)
	}
	if err != nil {
		return nil, fmt.Errorf("extract %s: %w", binArchive, err)
	}
	if err := e.sanityCheckBinary(ctx, extractedBin); err != nil {
		return nil, err
	}

	cachedBinPath := cachedBinaryPathFor(targetVer, e.goos, e.goarch)

	// 4. If plugin directory exists, download & SHA-256-verify plugin zip, stage into sibling dir,
	//    install native binary into stageDir/bin/antigravity-hud + cached path, and atomically swap.
	if e.pluginExists {
		res.PluginArchive = PluginArchiveName
		pluginZipPath := filepath.Join(workDir, PluginArchiveName)
		if err := e.downloadToFile(ctx, e.assetURL(rel, PluginArchiveName), pluginZipPath, MaxArchiveBytes); err != nil {
			return nil, fmt.Errorf("download %s: %w", PluginArchiveName, err)
		}
		actualPluginSHA, err := VerifyFileSHA256(pluginZipPath, expectedPluginSHA)
		if err != nil {
			return nil, fmt.Errorf("verify %s: %w", PluginArchiveName, err)
		}
		res.PluginSHA256 = actualPluginSHA

		pluginsDir := filepath.Dir(e.pluginDir)
		stageDir := filepath.Join(pluginsDir, fmt.Sprintf(".%s.stage-%d", core.PluginName, os.Getpid()))
		_ = os.RemoveAll(stageDir)
		defer os.RemoveAll(stageDir)

		if err := ExtractZipStrict(pluginZipPath, stageDir); err != nil {
			return nil, fmt.Errorf("extract %s: %w", PluginArchiveName, err)
		}
		if err := validateStagedPluginDir(stageDir); err != nil {
			return nil, err
		}

		stageBin := filepath.Join(stageDir, "bin", binName)
		if err := AtomicReplaceFile(extractedBin, stageBin, 0o755); err != nil {
			return nil, fmt.Errorf("install native binary into staged plugin: %w", err)
		}
		if err := AtomicReplaceFile(extractedBin, cachedBinPath, 0o755); err != nil {
			return nil, fmt.Errorf("cache native binary at %s: %w", cachedBinPath, err)
		}
		res.CachedBinaryPath = cachedBinPath

		if err := AtomicSwapDir(stageDir, e.pluginDir); err != nil {
			return nil, fmt.Errorf("atomic plugin directory swap failed: %w", err)
		}
		res.PluginUpdated = true
		res.BinaryPath = filepath.Join(e.pluginDir, "bin", binName)
		res.BinaryUpdated = true
	}

	// 5. Atomically replace standalone executable if applicable.
	if standaloneExe != "" {
		if res.CachedBinaryPath == "" {
			if err := AtomicReplaceFile(extractedBin, cachedBinPath, 0o755); err != nil {
				return nil, fmt.Errorf("cache native binary at %s: %w", cachedBinPath, err)
			}
			res.CachedBinaryPath = cachedBinPath
		}
		if err := AtomicReplaceFile(extractedBin, standaloneExe, 0o755); err != nil {
			return nil, fmt.Errorf("replace standalone binary %s: %w", standaloneExe, err)
		}
		res.StandaloneBinaryPath = standaloneExe
		res.BinaryUpdated = true
		if res.BinaryPath == "" {
			res.BinaryPath = standaloneExe
		}
	}

	res.SHA256Verified = true
	res.Updated = true
	res.UpToDate = false
	effFrom := EffectiveInstalledVersion(e.currentVer, e.pluginVer)
	if effFrom == targetVer {
		res.Message = fmt.Sprintf("Reinstalled %s v%s (SHA-256 verified)", core.PluginName, targetVer)
	} else {
		res.Message = fmt.Sprintf("Updated %s from v%s to v%s (SHA-256 verified)", core.PluginName, effFrom, targetVer)
	}

	newPluginVer := e.pluginVer
	if res.PluginUpdated {
		newPluginVer = targetVer
	}
	e.persistCache(res, now, targetVer, newPluginVer)
	return res, nil
}

func (e *runtimeEnv) runMainUpdate(ctx context.Context, opts Options, res *Result, now time.Time) (*Result, error) {
	res.Source = "main"
	res.ReleaseURL = fmt.Sprintf("%s/%s/tree/main", e.webBase, e.repo)

	standaloneExe, skipReason := e.resolveStandaloneTarget(opts)
	if !e.pluginExists && standaloneExe == "" {
		if skipReason != "" {
			return nil, fmt.Errorf("cannot update from main: no installed plugin at %s and %s", e.pluginDir, skipReason)
		}
		return nil, fmt.Errorf("cannot update from main: no installed plugin at %s and no replaceable executable found", e.pluginDir)
	}

	// Path A: Use `agy plugin install https://github.com/<repo>` when updating installed plugin,
	// `agy` is available, and no custom main tarball URL is configured.
	// Auto-discovered host `agy` is skipped during injected-transport or file:// mock runs
	// unless opts.AgyPath is explicitly supplied by the caller/test.
	canUseAgy := e.pluginExists &&
		e.mainTarballURL == "" &&
		!opts.DisableAgyCLI &&
		(strings.TrimSpace(opts.AgyPath) != "" || (opts.HTTPTransport == nil && !isFileURL(e.apiBase)))
	if canUseAgy {
		if agyBin := e.findAgyBinary(); agyBin != "" {
			if ok, err := e.tryUpdateViaAgyPluginInstall(ctx, agyBin, standaloneExe, res, now); ok && err == nil {
				return res, nil
			}
			// If `agy plugin install` fails (e.g., already installed / network quirk),
			// fall through to the pure-Go main tarball build + atomic swap flow.
		}
	}

	// Path B: Download main.tar.gz, compile pure-Go binary with -ldflags Version injection,
	// and atomically swap plugin dir / standalone binary + cached binary.
	return e.runMainTarballUpdate(ctx, standaloneExe, res, now)
}

func (e *runtimeEnv) tryUpdateViaAgyPluginInstall(ctx context.Context, agyBin, standaloneExe string, res *Result, now time.Time) (bool, error) {
	repoURL := fmt.Sprintf("%s/%s", e.webBase, e.repo)
	cmd := exec.CommandContext(ctx, agyBin, "plugin", "install", repoURL)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false, fmt.Errorf("agy plugin install failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}

	targetVer := readPluginManifestVersion(filepath.Join(e.pluginDir, "plugin.json"))
	if targetVer == "" {
		targetVer = e.currentVer
	}

	res.Method = "agy-plugin"
	res.TargetVersion = targetVer
	res.LatestVersion = targetVer
	res.PluginUpdated = true
	res.PluginDir = e.pluginDir

	binName := binaryFilenameFor(e.goos)
	cachedBinPath := cachedBinaryPathFor(targetVer, e.goos, e.goarch)

	// Hydrate a native binary immediately if Go toolchain & Go sources are present in pluginDir.
	if goBin, gErr := exec.LookPath("go"); gErr == nil && fileExistsRegular(filepath.Join(e.pluginDir, "go.mod")) {
		workDir, wErr := os.MkdirTemp("", "antigravity-hud-main-build-*")
		if wErr == nil {
			defer os.RemoveAll(workDir)
			builtBin := filepath.Join(workDir, binName)
			if bErr := e.compileBinaryFromSource(ctx, goBin, e.pluginDir, builtBin, targetVer); bErr == nil {
				if sErr := e.sanityCheckBinary(ctx, builtBin); sErr == nil {
					if cErr := AtomicReplaceFile(builtBin, cachedBinPath, 0o755); cErr == nil {
						res.CachedBinaryPath = cachedBinPath
					}
					pluginBin := filepath.Join(e.pluginDir, "bin", binName)
					if pErr := AtomicReplaceFile(builtBin, pluginBin, 0o755); pErr == nil {
						res.BinaryPath = pluginBin
						res.BinaryUpdated = true
					}
					if standaloneExe != "" {
						if rErr := AtomicReplaceFile(builtBin, standaloneExe, 0o755); rErr == nil {
							res.StandaloneBinaryPath = standaloneExe
							res.BinaryUpdated = true
						}
					}
				}
			}
		}
	}

	res.Updated = true
	res.UpToDate = false
	res.Message = fmt.Sprintf("Updated %s from %s main branch via agy plugin install (v%s)", core.PluginName, e.repo, targetVer)
	e.persistCache(res, now, targetVer, targetVer)
	return true, nil
}

func (e *runtimeEnv) runMainTarballUpdate(ctx context.Context, standaloneExe string, res *Result, now time.Time) (*Result, error) {
	goBin, err := exec.LookPath("go")
	if err != nil || goBin == "" {
		return nil, errors.New("Go toolchain ('go') not found on PATH; required to build from main branch tarball")
	}

	tarballURL := e.mainTarballURL
	if tarballURL == "" {
		tarballURL = fmt.Sprintf("%s/%s/archive/refs/heads/main.tar.gz", e.webBase, e.repo)
	}

	workDir, err := os.MkdirTemp("", "antigravity-hud-main-*")
	if err != nil {
		return nil, fmt.Errorf("create temp workspace: %w", err)
	}
	defer os.RemoveAll(workDir)

	tarballPath := filepath.Join(workDir, "main.tar.gz")
	if err := e.downloadToFile(ctx, tarballURL, tarballPath, MaxArchiveBytes); err != nil {
		return nil, fmt.Errorf("download main tarball from %s: %w", tarballURL, err)
	}

	srcRoot, err := ExtractSourceTarGzStrict(tarballPath, filepath.Join(workDir, "src"))
	if err != nil {
		return nil, fmt.Errorf("extract main tarball: %w", err)
	}
	if !fileExistsRegular(filepath.Join(srcRoot, "go.mod")) {
		return nil, fmt.Errorf("main tarball missing go.mod at %s", srcRoot)
	}

	targetVer := readPluginManifestVersion(filepath.Join(srcRoot, "plugin.json"))
	if targetVer == "" {
		targetVer = e.currentVer
	}
	if targetVer == "" {
		targetVer = "0.1.0"
	}

	binName := binaryFilenameFor(e.goos)
	builtBin := filepath.Join(workDir, "built", binName)
	if err := os.MkdirAll(filepath.Dir(builtBin), 0o755); err != nil {
		return nil, err
	}
	if err := e.compileBinaryFromSource(ctx, goBin, srcRoot, builtBin, targetVer); err != nil {
		return nil, err
	}
	if err := e.sanityCheckBinary(ctx, builtBin); err != nil {
		return nil, err
	}

	cachedBinPath := cachedBinaryPathFor(targetVer, e.goos, e.goarch)
	if err := AtomicReplaceFile(builtBin, cachedBinPath, 0o755); err != nil {
		return nil, fmt.Errorf("cache compiled binary at %s: %w", cachedBinPath, err)
	}
	res.CachedBinaryPath = cachedBinPath

	if e.pluginExists {
		if !fileExistsRegular(filepath.Join(srcRoot, "plugin.json")) {
			return nil, fmt.Errorf("main tarball missing plugin.json")
		}
		pluginsDir := filepath.Dir(e.pluginDir)
		stageDir := filepath.Join(pluginsDir, fmt.Sprintf(".%s.stage-%d", core.PluginName, os.Getpid()))
		_ = os.RemoveAll(stageDir)
		defer os.RemoveAll(stageDir)

		if err := CopyDirTree(srcRoot, stageDir); err != nil {
			return nil, fmt.Errorf("stage plugin directory from main tarball: %w", err)
		}
		if err := validateStagedPluginDir(stageDir); err != nil {
			return nil, err
		}
		stageBin := filepath.Join(stageDir, "bin", binName)
		if err := AtomicReplaceFile(builtBin, stageBin, 0o755); err != nil {
			return nil, fmt.Errorf("install compiled binary into staged plugin: %w", err)
		}
		if err := AtomicSwapDir(stageDir, e.pluginDir); err != nil {
			return nil, fmt.Errorf("atomic plugin directory swap failed: %w", err)
		}
		res.PluginUpdated = true
		res.BinaryPath = filepath.Join(e.pluginDir, "bin", binName)
		res.BinaryUpdated = true
	}

	if standaloneExe != "" {
		if err := AtomicReplaceFile(builtBin, standaloneExe, 0o755); err != nil {
			return nil, fmt.Errorf("replace standalone binary %s: %w", standaloneExe, err)
		}
		res.StandaloneBinaryPath = standaloneExe
		res.BinaryUpdated = true
		if res.BinaryPath == "" {
			res.BinaryPath = standaloneExe
		}
	}

	res.Method = "main-tarball"
	res.TargetVersion = targetVer
	res.LatestVersion = targetVer
	res.Updated = true
	res.UpToDate = false
	if res.FallbackToMain {
		res.Message = fmt.Sprintf("No published releases yet; updated %s from main branch (v%s)", core.PluginName, targetVer)
	} else {
		res.Message = fmt.Sprintf("Updated %s from main branch tarball (v%s)", core.PluginName, targetVer)
	}

	newPluginVer := e.pluginVer
	if res.PluginUpdated {
		newPluginVer = targetVer
	}
	e.persistCache(res, now, targetVer, newPluginVer)
	return res, nil
}

func (e *runtimeEnv) compileBinaryFromSource(ctx context.Context, goBin, srcDir, outBin, version string) error {
	cleanVer := sanitizeLDFlagVersion(version)
	ldflags := fmt.Sprintf("-s -w -X github.com/redpeak5421/antigravity-hud/internal/core.Version=%s", cleanVer)
	cmd := exec.CommandContext(ctx, goBin,
		"build",
		"-buildvcs=false",
		"-trimpath",
		"-ldflags="+ldflags,
		"-o", outBin,
		"./cmd/antigravity-hud",
	)
	cmd.Dir = srcDir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+e.goos, "GOARCH="+e.goarch)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 512 {
			msg = msg[:512] + "..."
		}
		return fmt.Errorf("go build from main failed: %w (%s)", err, msg)
	}
	return os.Chmod(outBin, 0o755)
}

func sanitizeLDFlagVersion(v string) string {
	v = NormalizeVersion(v)
	if v == "" {
		return "0.1.0"
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '.' || c == '-' || c == '+') {
			return "0.1.0"
		}
	}
	return v
}

func (e *runtimeEnv) sanityCheckBinary(ctx context.Context, binPath string) error {
	// Skip executing cross-compiled binaries or Windows executables on Unix.
	if e.goos == "windows" || e.goos != runtime.GOOS || e.goarch != runtime.GOARCH {
		return nil
	}
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(checkCtx, binPath, "--version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("extracted binary failed --version sanity check: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	if strings.TrimSpace(string(out)) == "" {
		return errors.New("extracted binary produced empty --version output")
	}
	return nil
}

func (e *runtimeEnv) resolveStandaloneTarget(opts Options) (target string, skipReason string) {
	exe := strings.TrimSpace(opts.ExecutablePath)
	if exe == "" {
		var err error
		exe, err = os.Executable()
		if err != nil || strings.TrimSpace(exe) == "" {
			return "", "unable to determine current executable path"
		}
	}
	clean := filepath.Clean(exe)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil && resolved != "" {
		clean = filepath.Clean(resolved)
	}
	if !fileExistsRegular(clean) {
		return "", fmt.Sprintf("executable %s does not exist", clean)
	}
	if isTestBinaryPath(clean) {
		return "", "current process is a go test binary"
	}
	if e.pluginExists && isPathWithinDir(clean, e.pluginDir) {
		// Covered atomically by the plugin directory swap.
		return "", ""
	}
	if isPathWithinDir(clean, filepath.Join(core.DataDir(), "bin")) {
		// Never overwrite a versioned cache binary like antigravity-hud-v0.1.0-darwin-arm64 in place.
		return "", ""
	}
	if !opts.Force && isInsideGitCheckout(clean) {
		return "", fmt.Sprintf("executable %s is inside a git checkout (pass --force to replace it)", clean)
	}
	return clean, ""
}

func (e *runtimeEnv) findAgyBinary() string {
	if p := strings.TrimSpace(e.opts.AgyPath); p != "" {
		if fileExistsRegular(p) {
			return p
		}
		return ""
	}
	if envExe := strings.TrimSpace(os.Getenv("ANTIGRAVITY_AGENTAPI_EXE")); envExe != "" {
		expanded := core.ExpandHome(envExe)
		if fileExistsRegular(expanded) {
			return expanded
		}
	}
	if p, err := exec.LookPath("agy"); err == nil && p != "" {
		return p
	}
	for _, cand := range []string{
		filepath.Join(core.HomeDir(), ".local", "bin", "agy"),
		"/opt/homebrew/bin/agy",
		"/usr/local/bin/agy",
	} {
		if fileExistsRegular(cand) {
			return cand
		}
	}
	return ""
}

func (e *runtimeEnv) persistCache(res *Result, checkedAt time.Time, currentVer, pluginVer string) {
	updateAvail := res.UpdateAvailable
	if res.Updated {
		updateAvail = false
	}
	cache := UpdateCheckCache{
		CheckedAt:       checkedAt,
		Repo:            res.Repo,
		Source:          res.Source,
		CurrentVersion:  currentVer,
		PluginVersion:   pluginVer,
		LatestVersion:   res.LatestVersion,
		ReleaseURL:      res.ReleaseURL,
		UpdateAvailable: updateAvail,
		NoReleasesYet:   res.NoReleasesYet,
	}
	if err := WriteUpdateCheckCache(e.cachePath, cache); err == nil {
		res.CachePath = e.cachePath
	}
}

func validateStagedPluginDir(stageDir string) error {
	manifestPath := filepath.Join(stageDir, "plugin.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("staged plugin bundle missing plugin.json: %w", err)
	}
	var m pluginManifest
	if err := json.Unmarshal(bytes.TrimPrefix(bytes.TrimSpace(raw), []byte{0xEF, 0xBB, 0xBF}), &m); err != nil {
		return fmt.Errorf("staged plugin.json is invalid JSON: %w", err)
	}
	if strings.TrimSpace(m.Name) == "" {
		return errors.New("staged plugin.json missing name field")
	}
	return nil
}

func readPluginManifestVersion(manifestPath string) string {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return ""
	}
	return parsePluginManifestVersionBytes(raw)
}

func parsePluginManifestVersionBytes(raw []byte) string {
	var m pluginManifest
	trimmed := bytes.TrimPrefix(bytes.TrimSpace(raw), []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(trimmed, &m); err != nil {
		return ""
	}
	return NormalizeVersion(m.Version)
}

func binaryFilenameFor(goos string) string {
	if goos == "windows" {
		return core.PluginName + ".exe"
	}
	return core.PluginName
}

func binaryArchiveNameFor(version, goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("%s_%s_%s_%s%s", core.PluginName, NormalizeVersion(version), goos, goarch, ext)
}

func cachedBinaryPathFor(version, goos, goarch string) string {
	ext := ""
	if goos == "windows" {
		ext = ".exe"
	}
	return filepath.Join(core.DataDir(), "bin", fmt.Sprintf("%s-v%s-%s-%s%s", core.PluginName, NormalizeVersion(version), goos, goarch, ext))
}

func isTestBinaryPath(p string) bool {
	base := strings.ToLower(filepath.Base(p))
	return strings.HasSuffix(base, ".test") ||
		strings.HasSuffix(base, ".test.exe") ||
		strings.Contains(p, string(os.PathSeparator)+"go-build")
}

func isPathWithinDir(target, dir string) bool {
	cleanTarget := filepath.Clean(target)
	cleanDir := filepath.Clean(dir)
	if resolved, err := filepath.EvalSymlinks(cleanDir); err == nil && resolved != "" {
		cleanDir = filepath.Clean(resolved)
	}
	rel, err := filepath.Rel(cleanDir, cleanTarget)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)))
}

func isInsideGitCheckout(targetPath string) bool {
	dir := filepath.Dir(filepath.Clean(targetPath))
	for i := 0; i < 64; i++ {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return false
}

func formatCheckMessage(res *Result, binaryOutdated, pluginOutdated bool) string {
	if res.UpdateAvailable {
		detail := formatDriftDetail(res.CurrentVersion, res.PluginVersion, binaryOutdated, pluginOutdated)
		return fmt.Sprintf("Update available: %s -> v%s (run 'antigravity-hud update' to install)", detail, res.TargetVersion)
	}
	return fmt.Sprintf("%s v%s is already up to date", core.PluginName, res.CurrentVersion)
}

func formatDriftDetail(binVer, plugVer string, binOut, plugOut bool) string {
	switch {
	case binOut && plugOut && plugVer != "" && plugVer != binVer:
		return fmt.Sprintf("binary v%s, plugin v%s", binVer, plugVer)
	case !binOut && plugOut && plugVer != "":
		return fmt.Sprintf("plugin v%s (binary v%s)", plugVer, binVer)
	case binOut && !plugOut && plugVer != "" && plugVer != binVer:
		return fmt.Sprintf("binary v%s (plugin v%s)", binVer, plugVer)
	default:
		return "v" + binVer
	}
}
