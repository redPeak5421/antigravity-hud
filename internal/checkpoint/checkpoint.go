package checkpoint

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

const (
	defaultMaxCheckpoints    = 25
	defaultMaxUntrackedBytes = 1 << 20 // 1 MiB
	gitCmdTimeout            = 3 * time.Second
)

// ErrNotGitRepo indicates projectDir is not inside a Git working tree with at least one commit.
var ErrNotGitRepo = errors.New("checkpoint: directory is not a git repository with a valid HEAD")

// ErrCheckpointNotFound indicates no checkpoint entry matched the requested turn.
var ErrCheckpointNotFound = errors.New("checkpoint: turn snapshot not found")

type backupManifest struct {
	Turn           int               `json:"turn"`
	RepoRoot       string            `json:"repo_root"`
	UntrackedFiles []string          `json:"untracked_files,omitempty"`
	UntrackedModes map[string]uint32 `json:"untracked_modes,omitempty"`
}

// Create captures a zero-index-touch Git shadow checkpoint (`git --no-optional-locks stash create`)
// plus untracked file backups (<= cfg.MaxUntrackedFileBytes) under CheckpointsDir(convID),
// appending to CheckpointsLogPath(convID) and pruning oldest snapshots beyond cfg.MaxCheckpoints.
func Create(convID, projectDir, promptPreview string, cfg core.CheckpointsConfig) (*core.CheckpointEntry, error) {
	return createCheckpoint(convID, projectDir, promptPreview, cfg)
}

func createCheckpoint(convID, projectDir, promptPreview string, cfg core.CheckpointsConfig) (*core.CheckpointEntry, error) {
	if strings.TrimSpace(projectDir) == "" {
		return nil, errors.New("checkpoint: empty projectDir")
	}

	repoRoot, headSHA, branch, err := inspectGitRepo(projectDir)
	if err != nil {
		return nil, err
	}

	existing, _ := List(convID)
	nextTurn := 1
	for _, e := range existing {
		if e.Turn >= nextTurn {
			nextTurn = e.Turn + 1
		}
	}

	// Run `git --no-optional-locks stash create` against a temporary read-clone of `.git/index`
	// so even Git's internal racy-stat refresh NEVER mutates or locks `.git/index`, `HEAD`, or `refs/stash`!
	stashMsg := fmt.Sprintf("agy-hud-turn-%d", nextTurn)
	stashOut, err := runGitStashCreateShadow(repoRoot, stashMsg)
	if err != nil {
		return nil, fmt.Errorf("checkpoint: git stash create failed: %w", err)
	}
	stashSHA := strings.TrimSpace(string(stashOut))
	cleanTree := false
	commitSHA := stashSHA
	if commitSHA == "" {
		// When tracked files match HEAD, `git stash create` outputs "" and exits 0.
		commitSHA = headSHA
		cleanTree = true
	}

	changedFiles, untrackedRelPaths := collectStatusFiles(repoRoot)
	if len(untrackedRelPaths) > 0 {
		cleanTree = false
	}

	maxUntracked := cfg.MaxUntrackedFileBytes
	if maxUntracked <= 0 {
		maxUntracked = defaultMaxUntrackedBytes
	}

	turnDir := filepath.Join(core.CheckpointsDir(convID), fmt.Sprintf("turn-%d", nextTurn))
	untrackedDir := filepath.Join(turnDir, "untracked")
	var backedUpUntracked []string
	modes := make(map[string]uint32)

	for _, rel := range untrackedRelPaths {
		if !isSafeRelPath(rel) {
			continue
		}
		srcFile := filepath.Join(repoRoot, filepath.FromSlash(rel))
		info, lerr := os.Lstat(srcFile)
		if lerr != nil || !info.Mode().IsRegular() || info.Size() > maxUntracked {
			continue
		}
		data, rerr := os.ReadFile(srcFile)
		if rerr != nil {
			continue
		}
		dstFile := filepath.Join(untrackedDir, filepath.FromSlash(rel))
		perm := info.Mode().Perm()
		if perm == 0 {
			perm = 0o600
		}
		if werr := core.WriteBytesAtomic(dstFile, data, perm); werr == nil {
			backedUpUntracked = append(backedUpUntracked, rel)
			modes[rel] = uint32(perm)
		}
	}

	var backupDirRecorded string
	if err := os.MkdirAll(turnDir, 0o700); err == nil {
		mf := backupManifest{
			Turn:           nextTurn,
			RepoRoot:       repoRoot,
			UntrackedFiles: backedUpUntracked,
			UntrackedModes: modes,
		}
		_ = core.WriteJSONAtomic(filepath.Join(turnDir, "manifest.json"), mf)
		if len(backedUpUntracked) > 0 {
			backupDirRecorded = untrackedDir
		}
	}

	now := time.Now().UTC()
	entry := core.CheckpointEntry{
		ID:                 fmt.Sprintf("cp-%d-%s", nextTurn, shortSHA(commitSHA)),
		Turn:               nextTurn,
		CommitSHA:          commitSHA,
		HeadSHA:            headSHA,
		Branch:             branch,
		CleanTree:          cleanTree,
		Timestamp:          now,
		PromptPreview:      truncatePromptPreview(promptPreview, 120),
		FilesChanged:       changedFiles,
		UntrackedBackupDir: backupDirRecorded,
	}

	maxKeep := cfg.MaxCheckpoints
	if maxKeep <= 0 {
		maxKeep = defaultMaxCheckpoints
	}

	all := append(existing, entry)
	if len(all) > maxKeep {
		pruned := all[:len(all)-maxKeep]
		all = all[len(all)-maxKeep:]
		cpRoot := core.CheckpointsDir(convID)
		for _, old := range pruned {
			pruneTurnDir(cpRoot, old.Turn)
		}
		if err := writeCheckpointsLogAtomic(convID, all); err != nil {
			return nil, err
		}
	} else {
		if err := core.AppendJSONL(core.CheckpointsLogPath(convID), entry); err != nil {
			return nil, err
		}
	}

	return &entry, nil
}

// List reads all recorded Git shadow checkpoints for convID in turn order.
func List(convID string) ([]core.CheckpointEntry, error) {
	logPath := core.CheckpointsLogPath(convID)
	f, err := os.Open(logPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []core.CheckpointEntry{}, nil
		}
		return nil, err
	}
	defer f.Close()

	var entries []core.CheckpointEntry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64<<10), 2<<20)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var e core.CheckpointEntry
		if err := json.Unmarshal(line, &e); err != nil {
			continue
		}
		entries = append(entries, e)
	}
	if err := scanner.Err(); err != nil {
		return entries, err
	}
	return entries, nil
}

// Diff returns the unified git diff between commitSHA and the current working tree
// (falling back to commitSHA^1..commitSHA when the working tree is identical to commitSHA),
// using `--no-optional-locks` so `.git/index` is never mutated.
func Diff(projectDir, commitSHA string) (string, error) {
	sha := strings.TrimSpace(commitSHA)
	if !isValidGitRevHex(sha) {
		return "", fmt.Errorf("checkpoint: invalid commit SHA %q", commitSHA)
	}
	repoRoot, _, _, err := inspectGitRepo(projectDir)
	if err != nil {
		return "", err
	}

	out, err := runGit(repoRoot, "diff", sha, "--")
	if err != nil {
		return "", fmt.Errorf("checkpoint: git diff failed: %w", err)
	}
	if len(bytes.TrimSpace(out)) > 0 {
		return string(out), nil
	}

	// If current working tree matches sha and sha is a stash commit, show sha^1..sha diff.
	if _, perr := runGit(repoRoot, "rev-parse", "--verify", "--quiet", sha+"^1"); perr == nil {
		if parentDiff, derr := runGit(repoRoot, "diff", sha+"^1", sha, "--"); derr == nil {
			return string(parentDiff), nil
		}
	}
	return "", nil
}

// DiffTurn resolves turnOrSHA (either a 1-based turn number like "2"/"#2" or a commit SHA)
// for convID and returns Diff(projectDir, commitSHA).
func DiffTurn(convID, projectDir, turnOrSHA string) (string, error) {
	q := strings.TrimSpace(strings.TrimPrefix(turnOrSHA, "#"))
	if n, err := strconv.Atoi(q); err == nil && n > 0 {
		entries, lerr := List(convID)
		if lerr != nil {
			return "", lerr
		}
		for i := len(entries) - 1; i >= 0; i-- {
			if entries[i].Turn == n {
				return Diff(projectDir, entries[i].CommitSHA)
			}
		}
		return "", fmt.Errorf("%w: turn %d", ErrCheckpointNotFound, n)
	}
	return Diff(projectDir, q)
}

// Restore creates a safety pre-restore checkpoint first, then restores either specific
// workspace paths (`len(paths) > 0`) or the entire working tree (`len(paths) == 0`) to
// checkpoint `turn` (or the latest checkpoint when `turn <= 0`) WITHOUT mutating
// `.git/index`, `HEAD`, or `refs/stash`.
func Restore(convID, projectDir string, turn int, paths []string) error {
	entries, err := List(convID)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return ErrCheckpointNotFound
	}

	var target *core.CheckpointEntry
	if turn <= 0 {
		last := entries[len(entries)-1]
		target = &last
	} else {
		for i := len(entries) - 1; i >= 0; i-- {
			if entries[i].Turn == turn {
				e := entries[i]
				target = &e
				break
			}
		}
	}
	if target == nil {
		return fmt.Errorf("%w: turn %d", ErrCheckpointNotFound, turn)
	}
	if !isValidGitRevHex(target.CommitSHA) {
		return fmt.Errorf("checkpoint: invalid commit SHA %q on turn %d", target.CommitSHA, target.Turn)
	}

	repoRoot, headSHA, _, err := inspectGitRepo(projectDir)
	if err != nil {
		return err
	}

	// 1. Always create a safety pre-restore checkpoint before touching working tree files!
	safetyCfg := core.DefaultConfig().Checkpoints
	// Ensure safety checkpoint does not evict the target checkpoint we are about to restore.
	if len(entries)+1 > safetyCfg.MaxCheckpoints {
		safetyCfg.MaxCheckpoints = len(entries) + 2
	}
	_, _ = createCheckpoint(convID, repoRoot, fmt.Sprintf("[safety pre-restore before turn %d]", target.Turn), safetyCfg)

	// Load turn manifest & untracked backup info.
	turnDir := filepath.Join(core.CheckpointsDir(convID), fmt.Sprintf("turn-%d", target.Turn))
	var mf backupManifest
	_ = core.ReadJSONSafe(filepath.Join(turnDir, "manifest.json"), &mf)
	untrackedSet := make(map[string]struct{}, len(mf.UntrackedFiles))
	for _, u := range mf.UntrackedFiles {
		untrackedSet[u] = struct{}{}
	}
	backupRoot := target.UntrackedBackupDir
	if backupRoot == "" {
		backupRoot = filepath.Join(turnDir, "untracked")
	}

	treeFiles, err := listCommitTreeFiles(repoRoot, target.CommitSHA)
	if err != nil {
		return err
	}

	// 2. Selective file restoration when paths are specified.
	if len(paths) > 0 {
		normPaths := make([]string, 0, len(paths))
		for _, rawP := range paths {
			rel, nerr := normalizePathToRepoRel(repoRoot, rawP)
			if nerr != nil {
				return nerr
			}
			normPaths = append(normPaths, rel)
		}

		var archiveFetch []string
		for _, rel := range normPaths {
			if _, inTree := treeFiles[rel]; inTree {
				if _, serr := resolveSafeRepoTarget(repoRoot, rel, true); serr != nil {
					return serr
				}
				archiveFetch = append(archiveFetch, rel)
				continue
			}
			// Check untracked backup.
			backupFile := filepath.Join(backupRoot, filepath.FromSlash(rel))
			if data, rerr := os.ReadFile(backupFile); rerr == nil {
				dstPath, serr := resolveSafeRepoTarget(repoRoot, rel, true)
				if serr != nil {
					return serr
				}
				perm := os.FileMode(0o644)
				if m, ok := mf.UntrackedModes[rel]; ok && m != 0 {
					perm = os.FileMode(m)
				}
				if werr := core.WriteBytesAtomic(dstPath, data, perm); werr != nil {
					return werr
				}
				continue
			}
			// File existed neither in commit tree nor untracked backup at Turn T -> remove it safely!
			targetDiskPath, serr := resolveSafeRepoTarget(repoRoot, rel, false)
			if serr != nil {
				return serr
			}
			if targetDiskPath != "" {
				if err := os.Remove(targetDiskPath); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
		}

		if len(archiveFetch) > 0 {
			if err := extractGitArchivePaths(repoRoot, target.CommitSHA, archiveFetch); err != nil {
				return err
			}
		}
		return nil
	}

	// 3. Full working-tree restoration (`len(paths) == 0`).
	// Extract all tracked files from target.CommitSHA's root tree directly via `git archive`
	// (touches 0 bytes of `.git/index`, `HEAD`, or `refs/stash`!).
	if len(treeFiles) > 0 {
		if err := extractGitArchivePaths(repoRoot, target.CommitSHA, nil); err != nil {
			return err
		}
	}

	// Remove tracked files present in current HEAD (or index) that did NOT exist in target.CommitSHA's tree
	// (e.g., files deleted at Turn T or added after Turn T).
	headFiles, _ := listCommitTreeFiles(repoRoot, headSHA)
	for rel := range headFiles {
		if _, inTarget := treeFiles[rel]; !inTarget {
			if _, inUntracked := untrackedSet[rel]; !inUntracked {
				dstPath, serr := resolveSafeRepoTarget(repoRoot, rel, false)
				if serr != nil {
					return serr
				}
				if dstPath != "" {
					_ = os.Remove(dstPath)
				}
			}
		}
	}

	// Remove newly created untracked non-ignored files that were NOT present at Turn T.
	_, currentUntracked := collectStatusFiles(repoRoot)
	for _, rel := range currentUntracked {
		if !isSafeRelPath(rel) {
			continue
		}
		if _, inTargetTree := treeFiles[rel]; inTargetTree {
			continue
		}
		if _, inUntrackedBackup := untrackedSet[rel]; inUntrackedBackup {
			continue
		}
		dstPath, serr := resolveSafeRepoTarget(repoRoot, rel, false)
		if serr != nil {
			return serr
		}
		if dstPath != "" {
			_ = os.Remove(dstPath)
		}
	}

	// Restore all backed-up untracked files from Turn T.
	for _, rel := range mf.UntrackedFiles {
		if !isSafeRelPath(rel) {
			continue
		}
		backupFile := filepath.Join(backupRoot, filepath.FromSlash(rel))
		data, rerr := os.ReadFile(backupFile)
		if rerr != nil {
			continue
		}
		dstPath, serr := resolveSafeRepoTarget(repoRoot, rel, true)
		if serr != nil {
			return serr
		}
		perm := os.FileMode(0o644)
		if m, ok := mf.UntrackedModes[rel]; ok && m != 0 {
			perm = os.FileMode(m)
		}
		if werr := core.WriteBytesAtomic(dstPath, data, perm); werr != nil {
			return werr
		}
	}

	return nil
}

// --- Internal Git & Archive Helpers ---

func inspectGitRepo(dir string) (repoRoot, headSHA, branch string, err error) {
	topOut, err := runGit(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", "", fmt.Errorf("%w: %v", ErrNotGitRepo, err)
	}
	repoRoot = filepath.Clean(strings.TrimSpace(string(topOut)))
	if repoRoot == "" {
		return "", "", "", ErrNotGitRepo
	}

	headOut, err := runGit(repoRoot, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", "", "", fmt.Errorf("%w: unborn or invalid HEAD", ErrNotGitRepo)
	}
	headSHA = strings.TrimSpace(string(headOut))

	if brOut, berr := runGit(repoRoot, "symbolic-ref", "--short", "-q", "HEAD"); berr == nil {
		branch = strings.TrimSpace(string(brOut))
	}
	return repoRoot, headSHA, branch, nil
}

func runGitStashCreateShadow(repoRoot, stashMsg string) ([]byte, error) {
	gitDirOut, err := runGit(repoRoot, "rev-parse", "--git-dir")
	if err != nil {
		return nil, err
	}
	gitDir := strings.TrimSpace(string(gitDirOut))
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(repoRoot, gitDir)
	}
	realIndex := filepath.Join(gitDir, "index")

	var extraEnv []string
	idxInfo, serr := os.Stat(realIndex)
	if serr != nil && !errors.Is(serr, os.ErrNotExist) {
		return nil, fmt.Errorf("checkpoint: stat git index failed: %w", serr)
	}
	if serr == nil {
		idxBytes, rerr := os.ReadFile(realIndex)
		if rerr != nil {
			return nil, fmt.Errorf("checkpoint: read git index failed: %w", rerr)
		}
		tmpDir := core.CacheDir()
		if mkErr := os.MkdirAll(tmpDir, 0o700); mkErr != nil {
			tmpDir = ""
		}
		tmpIdx, terr := os.CreateTemp(tmpDir, "agy-hud-git-index-*")
		if terr != nil && tmpDir != "" {
			tmpIdx, terr = os.CreateTemp("", "agy-hud-git-index-*")
		}
		if terr != nil {
			return nil, fmt.Errorf("checkpoint: create shadow git index failed: %w", terr)
		}
		tmpPath := tmpIdx.Name()
		defer func() {
			_ = os.Remove(tmpPath)
			_ = os.Remove(tmpPath + ".lock")
		}()
		if _, werr := tmpIdx.Write(idxBytes); werr != nil {
			_ = tmpIdx.Close()
			return nil, fmt.Errorf("checkpoint: write shadow git index failed: %w", werr)
		}
		if cerr := tmpIdx.Close(); cerr != nil {
			return nil, fmt.Errorf("checkpoint: close shadow git index failed: %w", cerr)
		}
		// CRITICAL: Preserve realIndex's exact mtime on tmpPath so Darwin's 1s-granularity
		// racy-git check (`index.mtime <= ce_mtime`) still hashes same-second equal-size edits!
		if chtErr := os.Chtimes(tmpPath, idxInfo.ModTime(), idxInfo.ModTime()); chtErr != nil {
			return nil, fmt.Errorf("checkpoint: preserve shadow index mtime failed: %w", chtErr)
		}
		extraEnv = append(os.Environ(), "GIT_INDEX_FILE="+tmpPath)
	}

	ctx, cancel := context.WithTimeout(context.Background(), gitCmdTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "-C", repoRoot, "--no-optional-locks", "stash", "create", stashMsg)
	if len(extraEnv) > 0 {
		cmd.Env = extraEnv
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return nil, fmt.Errorf("%w (%s)", err, msg)
		}
		return nil, err
	}
	return out, nil
}

func runGit(dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitCmdTimeout)
	defer cancel()

	fullArgs := make([]string, 0, len(args)+3)
	fullArgs = append(fullArgs, "-C", dir, "--no-optional-locks")
	fullArgs = append(fullArgs, args...)

	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return nil, fmt.Errorf("%w (%s)", err, msg)
		}
		return nil, err
	}
	return out, nil
}

func collectStatusFiles(repoRoot string) (allChanged []string, untracked []string) {
	out, err := runGit(repoRoot, "status", "--porcelain=v1", "-z", "-uall")
	if err != nil || len(out) == 0 {
		return nil, nil
	}

	seen := make(map[string]struct{})
	entries := bytes.Split(out, []byte{0})
	for i := 0; i < len(entries); i++ {
		tok := entries[i]
		if len(tok) < 4 {
			continue
		}
		xy := string(tok[:2])
		relPath := filepath.ToSlash(string(tok[3:]))
		// In porcelain v1 -z, renames/copies have an extra NUL-terminated origPath token.
		if strings.ContainsRune(xy, 'R') || strings.ContainsRune(xy, 'C') {
			i++
		}
		if !isSafeRelPath(relPath) {
			continue
		}
		if _, dup := seen[relPath]; !dup {
			seen[relPath] = struct{}{}
			allChanged = append(allChanged, relPath)
		}
		if xy == "??" {
			untracked = append(untracked, relPath)
		}
	}
	return allChanged, untracked
}

func listCommitTreeFiles(repoRoot, commitSHA string) (map[string]struct{}, error) {
	out, err := runGit(repoRoot, "ls-tree", "-r", "-z", "--name-only", commitSHA)
	if err != nil {
		return nil, fmt.Errorf("checkpoint: git ls-tree %s failed: %w", shortSHA(commitSHA), err)
	}
	res := make(map[string]struct{})
	for _, entry := range bytes.Split(out, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		rel := filepath.ToSlash(string(entry))
		if isSafeRelPath(rel) {
			res[rel] = struct{}{}
		}
	}
	return res, nil
}

// extractGitArchivePaths streams `git --no-optional-locks archive --format=tar <commitSHA>`
// and writes regular files atomically into repoRoot without touching `.git/index`.
func extractGitArchivePaths(repoRoot, commitSHA string, relPaths []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), gitCmdTimeout)
	defer cancel()

	args := []string{"-C", repoRoot, "--no-optional-locks", "archive", "--format=tar", commitSHA}
	if len(relPaths) > 0 {
		args = append(args, "--")
		args = append(args, relPaths...)
	}

	cmd := exec.CommandContext(ctx, "git", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	extractErr := extractTarStream(repoRoot, stdout)
	// Drain any remaining bytes if extraction aborted early so git exits cleanly.
	_, _ = io.Copy(io.Discard, stdout)

	waitErr := cmd.Wait()
	if extractErr != nil {
		return extractErr
	}
	if waitErr != nil {
		return fmt.Errorf("checkpoint: git archive failed: %w (%s)", waitErr, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func extractTarStream(repoRoot string, r io.Reader) error {
	tr := tar.NewReader(r)
	for {
		hdr, herr := tr.Next()
		if errors.Is(herr, io.EOF) {
			return nil
		}
		if herr != nil {
			return herr
		}
		if hdr.Typeflag == tar.TypeXGlobalHeader || hdr.Typeflag == tar.TypeXHeader || hdr.Typeflag == tar.TypeDir {
			continue
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			return fmt.Errorf("checkpoint: unsupported non-regular tar entry %q (type %v)", hdr.Name, hdr.Typeflag)
		}

		rel := filepath.ToSlash(strings.TrimPrefix(hdr.Name, "./"))
		if !isSafeRelPath(rel) {
			return fmt.Errorf("checkpoint: unsafe tar entry path %q", hdr.Name)
		}

		dstPath, serr := resolveSafeRepoTarget(repoRoot, rel, true)
		if serr != nil {
			return serr
		}

		data, rerr := io.ReadAll(tr)
		if rerr != nil {
			return rerr
		}

		perm := os.FileMode(hdr.Mode) & 0o777
		if perm == 0 {
			perm = 0o644
		}
		if werr := core.WriteBytesAtomic(dstPath, data, perm); werr != nil {
			return werr
		}
	}
}

// resolveSafeRepoTarget walks every component of slashRel beneath canonical repoRoot via os.Lstat,
// rejecting any intermediate symlink directory (preventing symlink escapes outside repoRoot) and
// unlinking leaf symlinks before writing regular files.
func resolveSafeRepoTarget(repoRoot, slashRel string, forWrite bool) (string, error) {
	if !isSafeRelPath(slashRel) {
		return "", fmt.Errorf("checkpoint: unsafe relative path %q", slashRel)
	}
	evalRoot, err := filepath.EvalSymlinks(filepath.Clean(repoRoot))
	if err != nil {
		return "", fmt.Errorf("checkpoint: resolve repo root failed: %w", err)
	}

	parts := strings.Split(slashRel, "/")
	cur := evalRoot
	for i := 0; i < len(parts)-1; i++ {
		seg := parts[i]
		cur = filepath.Join(cur, seg)
		info, lerr := os.Lstat(cur)
		if lerr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return "", fmt.Errorf("checkpoint: refused intermediate symlink directory %q", slashRel)
			}
			if !info.IsDir() {
				if !forWrite {
					return "", nil
				}
				return "", fmt.Errorf("checkpoint: non-directory parent component in %q", slashRel)
			}
			continue
		}
		if errors.Is(lerr, os.ErrNotExist) {
			if !forWrite {
				return "", nil
			}
			if mkErr := os.Mkdir(cur, 0o755); mkErr != nil {
				return "", mkErr
			}
			continue
		}
		return "", lerr
	}

	leaf := filepath.Join(cur, parts[len(parts)-1])
	if info, lerr := os.Lstat(leaf); lerr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			if forWrite {
				if rerr := os.Remove(leaf); rerr != nil {
					return "", rerr
				}
			}
		} else if info.IsDir() {
			return "", fmt.Errorf("checkpoint: target %q is a directory", slashRel)
		}
	} else if !errors.Is(lerr, os.ErrNotExist) {
		return "", lerr
	} else if !forWrite {
		return "", nil
	}

	evalParent, err := filepath.EvalSymlinks(cur)
	if err != nil {
		return "", err
	}
	finalPath := filepath.Join(evalParent, parts[len(parts)-1])
	relCheck, err := filepath.Rel(evalRoot, finalPath)
	if err != nil || relCheck == "." || relCheck == ".." ||
		strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) ||
		relCheck == ".git" || strings.HasPrefix(relCheck, ".git"+string(filepath.Separator)) {
		return "", fmt.Errorf("checkpoint: target %q escapes repository root", slashRel)
	}
	return finalPath, nil
}

func normalizePathToRepoRel(repoRoot, rawPath string) (string, error) {
	p := strings.TrimSpace(rawPath)
	if p == "" {
		return "", errors.New("checkpoint: empty file path")
	}

	var absTarget string
	if filepath.IsAbs(p) {
		absTarget = filepath.Clean(p)
	} else {
		absTarget = filepath.Clean(filepath.Join(repoRoot, p))
	}

	// Resolve symlinks on repoRoot (e.g., macOS /var -> /private/var) so Rel succeeds either way.
	cleanRoot := filepath.Clean(repoRoot)
	rel, err := filepath.Rel(cleanRoot, absTarget)
	if err != nil || strings.HasPrefix(rel, "..") || rel == "." {
		if evalRoot, e1 := filepath.EvalSymlinks(cleanRoot); e1 == nil {
			evalParent, e2 := filepath.EvalSymlinks(filepath.Dir(absTarget))
			if e2 == nil {
				candidate := filepath.Join(evalParent, filepath.Base(absTarget))
				if r2, rerr := filepath.Rel(evalRoot, candidate); rerr == nil && !strings.HasPrefix(r2, "..") && r2 != "." {
					rel = r2
					err = nil
				}
			}
		}
	}
	if err != nil {
		return "", err
	}
	slashRel := filepath.ToSlash(rel)
	if !isSafeRelPath(slashRel) {
		return "", fmt.Errorf("checkpoint: path %q escapes repository root", rawPath)
	}
	return slashRel, nil
}

func isSafeRelPath(slashRel string) bool {
	if slashRel == "" || slashRel == "." || strings.HasPrefix(slashRel, "/") {
		return false
	}
	for _, seg := range strings.Split(slashRel, "/") {
		if seg == "" || seg == "." || seg == ".." || seg == ".git" {
			return false
		}
	}
	return true
}

func isValidGitRevHex(sha string) bool {
	if len(sha) < 7 || len(sha) > 64 || strings.HasPrefix(sha, "-") {
		return false
	}
	for i := 0; i < len(sha); i++ {
		c := sha[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func shortSHA(sha string) string {
	if len(sha) >= 7 {
		return sha[:7]
	}
	return sha
}

func truncatePromptPreview(s string, maxRunes int) string {
	collapsed := strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(collapsed) <= maxRunes {
		return collapsed
	}
	runes := []rune(collapsed)
	if maxRunes <= 1 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-1]) + "…"
}

func pruneTurnDir(cpRoot string, turn int) {
	if cpRoot == "" || turn <= 0 {
		return
	}
	turnDir := filepath.Join(cpRoot, fmt.Sprintf("turn-%d", turn))
	cleanRoot := filepath.Clean(cpRoot)
	cleanTurn := filepath.Clean(turnDir)
	rel, err := filepath.Rel(cleanRoot, cleanTurn)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return
	}
	_ = os.RemoveAll(cleanTurn)
}

func writeCheckpointsLogAtomic(convID string, entries []core.CheckpointEntry) error {
	var buf bytes.Buffer
	for _, e := range entries {
		line, err := json.Marshal(e)
		if err != nil {
			continue
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	return core.WriteBytesAtomic(core.CheckpointsLogPath(convID), buf.Bytes(), 0o600)
}
