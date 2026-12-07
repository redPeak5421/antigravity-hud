package telemetry

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

const (
	gitCacheVersion       = 1
	maxModifiedPathsCount = 50
)

type gitLayout struct {
	RepoRoot     string
	GitDir       string
	CommonDir    string
	IsWorktree   bool
	WorktreeName string
}

type gitCacheEntry struct {
	Version   int             `json:"version"`
	HeadSig   fileSig         `json:"head_sig"`
	IndexSig  fileSig         `json:"index_sig"`
	StashSig  fileSig         `json:"stash_sig"`
	ConfigSig fileSig         `json:"config_sig"`
	CachedAt  time.Time       `json:"cached_at"`
	Summary   core.GitSummary `json:"summary"`
}

type gitMemEntry struct {
	cacheFileSig fileSig
	entry        gitCacheEntry
}

var gitMemCache sync.Map // map[string]gitMemEntry

// CollectGitSummary fuses 0ms status.VCS telemetry with mtime-gated git porcelain v2
// and numstat enrichment cached at core.GitCachePath(repoKey).
func CollectGitSummary(ctx context.Context, projectDir string, status *core.StatusLineData, cfg core.Config) core.GitSummary {
	var base core.GitSummary
	if status != nil && status.VCS != nil {
		base.Available = true
		base.VCSType = strings.TrimSpace(status.VCS.Type)
		base.Branch = strings.TrimSpace(status.VCS.Branch)
		base.Dirty = status.VCS.Dirty

		// Non-git VCS systems (jj, hg, citc, p4): return 0ms stdin telemetry directly.
		if base.VCSType != "" && !strings.EqualFold(base.VCSType, "git") {
			return base
		}
	}

	if strings.TrimSpace(projectDir) == "" && status != nil {
		projectDir = status.EffectiveProjectDir()
	}
	if !cfg.Git.Enabled || strings.TrimSpace(projectDir) == "" {
		return base
	}

	layout, ok := resolveGitLayout(projectDir)
	if !ok {
		return base
	}

	base.Available = true
	if base.VCSType == "" {
		base.VCSType = "git"
	}
	base.RepoRoot = layout.RepoRoot
	base.IsWorktree = layout.IsWorktree
	base.WorktreeName = layout.WorktreeName

	repoKey := computeRepoKey(layout.RepoRoot, layout.GitDir)
	cachePath := core.GitCachePath(repoKey)

	headSig, _, _ := statFileSig(filepath.Join(layout.GitDir, "HEAD"))
	indexSig, _, _ := statFileSig(filepath.Join(layout.GitDir, "index"))
	stashSig, _, _ := statFileSig(filepath.Join(layout.CommonDir, "refs", "stash"))
	configSig, _, _ := statFileSig(filepath.Join(layout.CommonDir, "config"))

	ttlSec := cfg.Git.CacheTTLSeconds
	if ttlSec <= 0 {
		ttlSec = 2
	}
	ttl := time.Duration(ttlSec) * time.Second

	cached, haveCache := loadGitCache(cachePath)
	if haveCache &&
		cached.Version == gitCacheVersion &&
		cached.HeadSig == headSig &&
		cached.IndexSig == indexSig &&
		cached.StashSig == stashSig &&
		cached.ConfigSig == configSig &&
		time.Since(cached.CachedAt) < ttl {

		// Ensure cache also agrees with live 0ms status.VCS dirty/branch signals when provided!
		vcsConsistent := true
		if status != nil && status.VCS != nil {
			if status.VCS.Dirty != cached.Summary.Dirty {
				vcsConsistent = false
			}
			if status.VCS.Branch != "" && cached.Summary.Branch != "" && status.VCS.Branch != cached.Summary.Branch {
				vcsConsistent = false
			}
		}
		if vcsConsistent {
			return cloneGitSummary(cached.Summary)
		}
	}

	// Cache miss: run bounded git status --porcelain=v2 --branch & git diff --numstat.
	timeoutMs := cfg.Git.TimeoutMs
	if timeoutMs <= 0 {
		timeoutMs = 150
	}
	gitCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()

	enriched := base
	enriched.RemoteURL = readAndNormalizeGitRemote(filepath.Join(layout.CommonDir, "config"))

	statusCmd := exec.CommandContext(gitCtx, "git", "-C", layout.RepoRoot, "--no-optional-locks", "status", "--porcelain=v2", "--branch", "--show-stash")
	statusOut, err := statusCmd.Output()
	if err != nil {
		// Retry without --show-stash in case an older git binary rejected the flag.
		statusCmdFallback := exec.CommandContext(gitCtx, "git", "-C", layout.RepoRoot, "--no-optional-locks", "status", "--porcelain=v2", "--branch")
		statusOut, err = statusCmdFallback.Output()
	}
	if err != nil {
		if haveCache {
			fallback := cloneGitSummary(cached.Summary)
			if status != nil && status.VCS != nil {
				if status.VCS.Branch != "" {
					fallback.Branch = status.VCS.Branch
				}
				fallback.Dirty = status.VCS.Dirty
			}
			return fallback
		}
		if enriched.Branch == "" {
			enriched.Branch = readGitHEADBranchFallback(filepath.Join(layout.GitDir, "HEAD"))
		}
		return enriched
	}

	unbornHead := parsePorcelainV2(&enriched, statusOut)
	if enriched.StashCount == 0 {
		enriched.StashCount = countStashReflogLines(filepath.Join(layout.CommonDir, "logs", "refs", "stash"))
	}

	if cfg.Git.ShowFileStats && (enriched.Dirty || enriched.ChangedFiles > 0) && gitCtx.Err() == nil {
		populateGitNumstat(gitCtx, layout.RepoRoot, unbornHead, &enriched)
	}

	// Re-stat index/HEAD in case git refreshed stat cache cleanly, and persist cache.
	headSigAfter, _, _ := statFileSig(filepath.Join(layout.GitDir, "HEAD"))
	indexSigAfter, _, _ := statFileSig(filepath.Join(layout.GitDir, "index"))
	stashSigAfter, _, _ := statFileSig(filepath.Join(layout.CommonDir, "refs", "stash"))
	configSigAfter, _, _ := statFileSig(filepath.Join(layout.CommonDir, "config"))

	saveGitCache(cachePath, &gitCacheEntry{
		Version:   gitCacheVersion,
		HeadSig:   headSigAfter,
		IndexSig:  indexSigAfter,
		StashSig:  stashSigAfter,
		ConfigSig: configSigAfter,
		CachedAt:  time.Now().UTC(),
		Summary:   cloneGitSummary(enriched),
	})

	return enriched
}

// resolveGitLayout walks upward from startDir to find `.git` (handling both normal
// `.git` directories and linked worktree `.git` pointer files + `commondir`).
func resolveGitLayout(startDir string) (gitLayout, bool) {
	cur := filepath.Clean(core.ExpandHome(startDir))
	if abs, err := filepath.Abs(cur); err == nil {
		cur = abs
	}

	for {
		dotGit := filepath.Join(cur, ".git")
		info, err := os.Stat(dotGit)
		if err == nil {
			if info.IsDir() {
				commonDir := resolveCommonDir(dotGit)
				isWT := filepath.Clean(commonDir) != filepath.Clean(dotGit)
				wtName := ""
				if isWT {
					wtName = filepath.Base(cur)
				}
				return gitLayout{
					RepoRoot:     cur,
					GitDir:       dotGit,
					CommonDir:    commonDir,
					IsWorktree:   isWT,
					WorktreeName: wtName,
				}, true
			}

			// `.git` is a regular file (git worktree or submodule pointer: `gitdir: <path>`).
			raw, rerr := os.ReadFile(dotGit)
			if rerr == nil && len(raw) < 4096 {
				line := strings.TrimSpace(string(raw))
				if strings.HasPrefix(strings.ToLower(line), "gitdir:") {
					target := strings.TrimSpace(line[len("gitdir:"):])
					if target != "" {
						if !filepath.IsAbs(target) {
							target = filepath.Join(cur, target)
						}
						target = filepath.Clean(target)
						commonDir := resolveCommonDir(target)
						wtName := filepath.Base(cur)
						if filepath.Base(filepath.Dir(target)) == "worktrees" {
							wtName = filepath.Base(target)
						}
						return gitLayout{
							RepoRoot:     cur,
							GitDir:       target,
							CommonDir:    commonDir,
							IsWorktree:   true,
							WorktreeName: wtName,
						}, true
					}
				}
			}
		}

		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return gitLayout{}, false
}

func resolveCommonDir(gitDir string) string {
	commonFile := filepath.Join(gitDir, "commondir")
	raw, err := os.ReadFile(commonFile)
	if err != nil {
		return gitDir
	}
	rel := strings.TrimSpace(string(raw))
	if rel == "" {
		return gitDir
	}
	if !filepath.IsAbs(rel) {
		rel = filepath.Join(gitDir, rel)
	}
	return filepath.Clean(rel)
}

func computeRepoKey(repoRoot, gitDir string) string {
	sum := sha256.Sum256([]byte(repoRoot + "\x00" + gitDir))
	return hex.EncodeToString(sum[:8])
}

func parsePorcelainV2(out *core.GitSummary, data []byte) (unbornHead bool) {
	out.ChangedFiles = 0
	out.UntrackedFiles = 0
	out.ModifiedPaths = nil

	hasModifications := false

	lines := bytes.Split(data, []byte{'\n'})
	for _, rawLine := range lines {
		line := strings.TrimRight(string(rawLine), "\r")
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "# ") {
			switch {
			case strings.HasPrefix(line, "# branch.oid "):
				oid := strings.TrimSpace(strings.TrimPrefix(line, "# branch.oid "))
				if oid == "(initial)" {
					unbornHead = true
				} else if oid != "" {
					out.HeadSHA = oid
				}
			case strings.HasPrefix(line, "# branch.head "):
				head := strings.TrimSpace(strings.TrimPrefix(line, "# branch.head "))
				if head == "(detached)" {
					if len(out.HeadSHA) >= 7 {
						out.Branch = "HEAD@" + out.HeadSHA[:7]
					} else if out.Branch == "" {
						out.Branch = "HEAD"
					}
				} else if head != "" {
					out.Branch = head
				}
			case strings.HasPrefix(line, "# branch.ab "):
				ab := strings.Fields(strings.TrimPrefix(line, "# branch.ab "))
				for _, tok := range ab {
					if strings.HasPrefix(tok, "+") {
						if n, err := strconv.Atoi(tok[1:]); err == nil {
							out.Ahead = n
						}
					} else if strings.HasPrefix(tok, "-") {
						if n, err := strconv.Atoi(tok[1:]); err == nil {
							out.Behind = n
						}
					}
				}
			case strings.HasPrefix(line, "# stash "):
				if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "# stash "))); err == nil {
					out.StashCount = n
				}
			}
			continue
		}

		switch {
		case strings.HasPrefix(line, "1 "):
			// 1 <XY> <sub> <mH> <mI> <mW> <hH> <hI> <path>
			hasModifications = true
			out.ChangedFiles++
			xy, p := parsePorcelainTracked1(line)
			if p != "" && len(out.ModifiedPaths) < maxModifiedPathsCount {
				out.ModifiedPaths = append(out.ModifiedPaths, core.GitFileChange{
					Path:   p,
					Status: mapXYStatus(xy),
				})
			}
		case strings.HasPrefix(line, "2 "):
			// 2 <XY> <sub> <mH> <mI> <mW> <hH> <hI> <X><score> <path>\t<origPath>
			hasModifications = true
			out.ChangedFiles++
			xy, p := parsePorcelainTracked2(line)
			if p != "" && len(out.ModifiedPaths) < maxModifiedPathsCount {
				out.ModifiedPaths = append(out.ModifiedPaths, core.GitFileChange{
					Path:   p,
					Status: mapXYStatus(xy),
				})
			}
		case strings.HasPrefix(line, "u "):
			// u <XY> <sub> <m1> <m2> <m3> <mW> <h1> <h2> <h3> <path>
			hasModifications = true
			out.ChangedFiles++
			p := parseNthFieldRest(line, 10)
			if p != "" && len(out.ModifiedPaths) < maxModifiedPathsCount {
				out.ModifiedPaths = append(out.ModifiedPaths, core.GitFileChange{
					Path:   p,
					Status: "M",
				})
			}
		case strings.HasPrefix(line, "? "):
			hasModifications = true
			out.UntrackedFiles++
			p := strings.TrimSpace(line[2:])
			if p != "" && len(out.ModifiedPaths) < maxModifiedPathsCount {
				out.ModifiedPaths = append(out.ModifiedPaths, core.GitFileChange{
					Path:   p,
					Status: "?",
				})
			}
		}
	}

	out.Dirty = hasModifications
	return unbornHead
}

func parsePorcelainTracked1(line string) (xy, path string) {
	if len(line) > 4 {
		xy = line[2:4]
	}
	path = parseNthFieldRest(line, 8)
	return xy, path
}

func parsePorcelainTracked2(line string) (xy, path string) {
	if len(line) > 4 {
		xy = line[2:4]
	}
	rest := parseNthFieldRest(line, 9)
	if idx := strings.IndexByte(rest, '\t'); idx >= 0 {
		return xy, rest[:idx]
	}
	return xy, rest
}

func parseNthFieldRest(s string, skipFields int) string {
	i := 0
	n := len(s)
	for field := 0; field < skipFields && i < n; field++ {
		for i < n && s[i] == ' ' {
			i++
		}
		for i < n && s[i] != ' ' {
			i++
		}
	}
	for i < n && s[i] == ' ' {
		i++
	}
	return s[i:]
}

func mapXYStatus(xy string) string {
	if strings.Contains(xy, "R") {
		return "R"
	}
	if strings.Contains(xy, "A") {
		return "A"
	}
	if strings.Contains(xy, "D") {
		return "D"
	}
	return "M"
}

func populateGitNumstat(ctx context.Context, repoRoot string, unbornHead bool, summary *core.GitSummary) {
	pathIndex := make(map[string]int, len(summary.ModifiedPaths))
	for i, mp := range summary.ModifiedPaths {
		pathIndex[mp.Path] = i
	}

	applyNumstatOutput := func(raw []byte) {
		for _, rawLine := range bytes.Split(raw, []byte{'\n'}) {
			line := strings.TrimRight(string(rawLine), "\r")
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, "\t", 3)
			if len(parts) < 3 {
				continue
			}
			added, aErr := strconv.Atoi(parts[0])
			deleted, dErr := strconv.Atoi(parts[1])
			if aErr != nil || dErr != nil {
				continue // Binary file ("-\t-\tpath")
			}
			summary.AddedLines += added
			summary.DeletedLines += deleted

			p := normalizeNumstatPath(parts[2])
			if idx, ok := pathIndex[p]; ok {
				summary.ModifiedPaths[idx].Added += added
				summary.ModifiedPaths[idx].Deleted += deleted
			}
		}
	}

	if !unbornHead {
		cmd := exec.CommandContext(ctx, "git", "-C", repoRoot, "--no-optional-locks", "diff", "--numstat", "HEAD")
		if out, err := cmd.Output(); err == nil {
			applyNumstatOutput(out)
			return
		}
	}

	// Unborn HEAD fallback: sum unstaged + staged numstats.
	if out1, err := exec.CommandContext(ctx, "git", "-C", repoRoot, "--no-optional-locks", "diff", "--numstat").Output(); err == nil {
		applyNumstatOutput(out1)
	}
	if out2, err := exec.CommandContext(ctx, "git", "-C", repoRoot, "--no-optional-locks", "diff", "--cached", "--numstat").Output(); err == nil {
		applyNumstatOutput(out2)
	}
}

func normalizeNumstatPath(p string) string {
	// Handle rename notation like "old/{a.go => b.go}" or "a.go => b.go"
	if idx := strings.Index(p, " => "); idx >= 0 {
		if lb := strings.IndexByte(p, '{'); lb >= 0 {
			if rb := strings.IndexByte(p, '}'); rb > idx {
				prefix := p[:lb]
				suffix := p[rb+1:]
				newMid := p[idx+4 : rb]
				return filepath.ToSlash(filepath.Clean(prefix + newMid + suffix))
			}
		}
		return strings.TrimSpace(p[idx+4:])
	}
	return p
}

func countStashReflogLines(stashLogPath string) int {
	raw, err := os.ReadFile(stashLogPath)
	if err != nil || len(raw) == 0 {
		return 0
	}
	count := 0
	for _, line := range bytes.Split(raw, []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) > 0 {
			count++
		}
	}
	return count
}

func readGitHEADBranchFallback(headPath string) string {
	raw, err := os.ReadFile(headPath)
	if err != nil {
		return ""
	}
	s := strings.TrimSpace(string(raw))
	if strings.HasPrefix(s, "ref: refs/heads/") {
		return strings.TrimSpace(strings.TrimPrefix(s, "ref: refs/heads/"))
	}
	if len(s) >= 7 {
		return "HEAD@" + s[:7]
	}
	return ""
}

func readAndNormalizeGitRemote(configPath string) string {
	raw, err := os.ReadFile(configPath)
	if err != nil || len(raw) == 0 || len(raw) > 256*1024 {
		return ""
	}

	var originURL, firstRemoteURL string
	currentRemote := ""

	for _, rawLine := range strings.Split(string(raw), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			sec := strings.TrimSpace(line[1 : len(line)-1])
			lower := strings.ToLower(sec)
			if strings.HasPrefix(lower, "remote ") {
				name := strings.Trim(strings.TrimSpace(sec[len("remote "):]), `"`)
				currentRemote = name
			} else {
				currentRemote = ""
			}
			continue
		}
		if currentRemote != "" {
			if eq := strings.IndexByte(line, '='); eq > 0 {
				key := strings.ToLower(strings.TrimSpace(line[:eq]))
				val := strings.Trim(strings.TrimSpace(line[eq+1:]), `"`)
				if key == "url" && val != "" {
					if currentRemote == "origin" {
						originURL = val
						break
					}
					if firstRemoteURL == "" {
						firstRemoteURL = val
					}
				}
			}
		}
	}

	chosen := originURL
	if chosen == "" {
		chosen = firstRemoteURL
	}
	return NormalizeGitRemoteURL(chosen)
}

// NormalizeGitRemoteURL converts git SSH/protocol remote URLs (GitHub, GitLab, Bitbucket, etc.)
// into clean, credential-free HTTPS web URLs suitable for OSC 8 terminal links.
func NormalizeGitRemoteURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}

	// Handle SCP-style SSH URL: git@github.com:owner/repo.git
	if !strings.Contains(s, "://") {
		if at := strings.IndexByte(s, '@'); at >= 0 {
			rest := s[at+1:]
			if colon := strings.IndexByte(rest, ':'); colon > 0 {
				host := rest[:colon]
				repoPath := strings.TrimPrefix(rest[colon+1:], "/")
				repoPath = strings.TrimSuffix(repoPath, ".git")
				repoPath = strings.TrimSuffix(repoPath, "/")
				if host != "" && repoPath != "" {
					return "https://" + host + "/" + repoPath
				}
			}
		}
		return ""
	}

	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https", "ssh", "git", "git+ssh":
	default:
		return ""
	}

	host := u.Hostname()
	if host == "" {
		return ""
	}
	// Preserve custom HTTP(S) ports, but strip SSH custom ports (e.g. :22 or :2222 on ssh://git@gitlab...)
	if port := u.Port(); port != "" && (scheme == "http" || scheme == "https") && port != "80" && port != "443" {
		host = host + ":" + port
	}

	cleanScheme := "https"
	if scheme == "http" {
		cleanScheme = "http"
	}

	repoPath := strings.TrimSuffix(u.Path, ".git")
	repoPath = strings.TrimSuffix(repoPath, "/")
	if !strings.HasPrefix(repoPath, "/") {
		repoPath = "/" + repoPath
	}
	if repoPath == "/" {
		return ""
	}

	return cleanScheme + "://" + host + repoPath
}

func loadGitCache(cachePath string) (gitCacheEntry, bool) {
	csig, _, err := statFileSig(cachePath)
	if err != nil {
		gitMemCache.Delete(cachePath)
		return gitCacheEntry{}, false
	}
	if v, ok := gitMemCache.Load(cachePath); ok {
		mem := v.(gitMemEntry)
		if mem.cacheFileSig == csig {
			return mem.entry, true
		}
	}
	var entry gitCacheEntry
	if err := core.ReadJSONSafe(cachePath, &entry); err != nil {
		return gitCacheEntry{}, false
	}
	gitMemCache.Store(cachePath, gitMemEntry{
		cacheFileSig: csig,
		entry:        entry,
	})
	return entry, true
}

func saveGitCache(cachePath string, entry *gitCacheEntry) {
	if cachePath == "" || entry == nil {
		return
	}
	if err := core.WriteJSONCompactAtomic(cachePath, entry); err == nil {
		if csig, _, serr := statFileSig(cachePath); serr == nil {
			gitMemCache.Store(cachePath, gitMemEntry{
				cacheFileSig: csig,
				entry:        *entry,
			})
		}
	}
}

func cloneGitSummary(in core.GitSummary) core.GitSummary {
	out := in
	if len(in.ModifiedPaths) > 0 {
		out.ModifiedPaths = append([]core.GitFileChange(nil), in.ModifiedPaths...)
	}
	return out
}
