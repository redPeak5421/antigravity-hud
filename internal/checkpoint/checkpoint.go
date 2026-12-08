package checkpoint

import (
	"archive/tar"; "bufio"; "bytes"; "cmp"; "context"; "encoding/json"; "errors"; "fmt"; "io"; "os"; "os/exec"; "path"; "path/filepath"; "strconv"; "strings"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"
)

var ( ErrNotGitRepo = errors.New("checkpoint: directory is not a git repository with a valid HEAD"); ErrCheckpointNotFound = errors.New("checkpoint: turn snapshot not found") )

type backupManifest struct { Turn int `json:"turn"`; RepoRoot string `json:"repo_root"`; UntrackedFiles []string `json:"untracked_files,omitempty"`; UntrackedModes map[string]uint32 `json:"untracked_modes,omitempty"` }

func Create(convID, projectDir, promptPreview string, cfg core.CheckpointsConfig) (*core.CheckpointEntry, error) {
	if strings.TrimSpace(projectDir) == "" { return nil, errors.New("checkpoint: empty projectDir") }; repoRoot, gitDir, headSHA, branch, err := inspectRepo(projectDir); if err != nil { return nil, err }
	existing, _ := List(convID); nextTurn := 1; for _, e := range existing { nextTurn = max(nextTurn, e.Turn+1) }
	stashOut, err := stashCreateShadow(repoRoot, gitDir, fmt.Sprintf("agy-hud-turn-%d", nextTurn)); if err != nil { return nil, fmt.Errorf("checkpoint: git stash create failed: %w", err) }
	commitSHA := strings.TrimSpace(string(stashOut)); cleanTree := commitSHA == ""; commitSHA = cmp.Or(commitSHA, headSHA)
	changed, untracked := statusFiles(repoRoot); cleanTree = cleanTree && len(untracked) == 0; maxU := cmp.Or(cfg.MaxUntrackedFileBytes, int64(1<<20))
	turnDir := filepath.Join(core.CheckpointsDir(convID), fmt.Sprintf("turn-%d", nextTurn)); uDir := filepath.Join(turnDir, "untracked"); var backed []string; modes := map[string]uint32{}
	for _, rel := range untracked {
		if !isSafeRel(rel) { continue }; src := filepath.Join(repoRoot, filepath.FromSlash(rel)); info, err := os.Lstat(src); if err != nil || !info.Mode().IsRegular() || info.Size() > maxU { continue }
		if data, err := os.ReadFile(src); err == nil { perm := cmp.Or(info.Mode().Perm(), os.FileMode(0o600)); if core.WriteBytesAtomic(filepath.Join(uDir, filepath.FromSlash(rel)), data, perm) == nil { backed = append(backed, rel); modes[rel] = uint32(perm) } }
	}
	var recDir string; if os.MkdirAll(turnDir, 0o700) == nil { _ = core.WriteJSONAtomic(filepath.Join(turnDir, "manifest.json"), backupManifest{nextTurn, repoRoot, backed, modes}); if len(backed) > 0 { recDir = uDir } }
	prev := strings.Join(strings.Fields(promptPreview), " "); if r := []rune(prev); len(r) > 120 { prev = string(r[:119]) + "…" }
	entry := core.CheckpointEntry{ID: fmt.Sprintf("cp-%d-%s", nextTurn, commitSHA[:min(7, len(commitSHA))]), Turn: nextTurn, CommitSHA: commitSHA, HeadSHA: headSHA, Branch: branch, CleanTree: cleanTree, Timestamp: time.Now().UTC(), PromptPreview: prev, FilesChanged: changed, UntrackedBackupDir: recDir}
	if maxKeep, all := cmp.Or(cfg.MaxCheckpoints, 25), append(existing, entry); len(all) > maxKeep {
		for _, old := range all[:len(all)-maxKeep] { if old.Turn > 0 { _ = os.RemoveAll(filepath.Join(core.CheckpointsDir(convID), fmt.Sprintf("turn-%d", old.Turn))) } }
		var buf bytes.Buffer; for _, e := range all[len(all)-maxKeep:] { if b, err := json.Marshal(e); err == nil { buf.Write(append(b, '\n')) } }; return &entry, core.WriteBytesAtomic(core.CheckpointsLogPath(convID), buf.Bytes(), 0o600)
	}
	return &entry, core.AppendJSONL(core.CheckpointsLogPath(convID), entry)
}
func List(convID string) ([]core.CheckpointEntry, error) {
	f, err := os.Open(core.CheckpointsLogPath(convID)); if errors.Is(err, os.ErrNotExist) { return []core.CheckpointEntry{}, nil } else if err != nil { return nil, err }; defer f.Close()
	var out []core.CheckpointEntry; sc := bufio.NewScanner(f); sc.Buffer(make([]byte, 64<<10), 2<<20); for sc.Scan() { var e core.CheckpointEntry; if b := bytes.TrimSpace(sc.Bytes()); len(b) > 0 && json.Unmarshal(b, &e) == nil { out = append(out, e) } }; return out, sc.Err()
}
func Diff(projectDir, commitSHA string) (string, error) {
	sha := strings.TrimSpace(commitSHA); if !isHexRev(sha) { return "", fmt.Errorf("checkpoint: invalid commit SHA %q", commitSHA) }
	repoRoot, _, _, _, err := inspectRepo(projectDir); if err != nil { return "", err }; out, err := runGit(repoRoot, nil, "diff", sha, "--"); if err != nil { return "", fmt.Errorf("checkpoint: git diff failed: %w", err) }
	if len(bytes.TrimSpace(out)) > 0 { return string(out), nil }; if _, err := runGit(repoRoot, nil, "rev-parse", "--verify", "--quiet", sha+"^1"); err == nil { if pd, err := runGit(repoRoot, nil, "diff", sha+"^1", sha, "--"); err == nil { return string(pd), nil } }; return "", nil
}
func DiffTurn(convID, projectDir, turnOrSHA string) (string, error) {
	q := strings.TrimSpace(strings.TrimPrefix(turnOrSHA, "#")); if n, err := strconv.Atoi(q); err == nil && n > 0 { entries, err := List(convID); if err != nil { return "", err }; for i := len(entries) - 1; i >= 0; i-- { if entries[i].Turn == n { return Diff(projectDir, entries[i].CommitSHA) } }; return "", fmt.Errorf("%w: turn %d", ErrCheckpointNotFound, n) }; return Diff(projectDir, q)
}
func Restore(convID, projectDir string, turn int, paths []string) error {
	entries, err := List(convID); if err != nil { return err }; var target *core.CheckpointEntry; for i := len(entries) - 1; i >= 0; i-- { if turn <= 0 || entries[i].Turn == turn { target = &entries[i]; break } }
	if target == nil { return fmt.Errorf("%w: turn %d", ErrCheckpointNotFound, turn) }; if !isHexRev(target.CommitSHA) { return fmt.Errorf("checkpoint: invalid commit SHA %q", target.CommitSHA) }
	repoRoot, _, headSHA, _, err := inspectRepo(projectDir); if err != nil { return err }
	sCfg := core.DefaultConfig().Checkpoints; sCfg.MaxCheckpoints = max(sCfg.MaxCheckpoints, len(entries)+2); _, _ = Create(convID, repoRoot, fmt.Sprintf("[safety pre-restore before turn %d]", target.Turn), sCfg)
	turnDir := filepath.Join(core.CheckpointsDir(convID), fmt.Sprintf("turn-%d", target.Turn)); var mf backupManifest; _ = core.ReadJSONSafe(filepath.Join(turnDir, "manifest.json"), &mf)
	uSet := map[string]struct{}{}; for _, u := range mf.UntrackedFiles { uSet[u] = struct{}{} }; backupRoot := cmp.Or(target.UntrackedBackupDir, filepath.Join(turnDir, "untracked"))
	treeFiles, err := listTreeFiles(repoRoot, target.CommitSHA); if err != nil { return err }; root, err := os.OpenRoot(repoRoot); if err != nil { return err }; defer root.Close()
	if len(paths) > 0 {
		var arch []string
		for _, raw := range paths {
			rel, err := normRepoRel(repoRoot, raw); if err != nil { return err }
			if _, ok := treeFiles[rel]; ok { if err := checkSafeInRoot(root, rel, true); err != nil { return err }; arch = append(arch, rel) } else if data, rerr := os.ReadFile(filepath.Join(backupRoot, filepath.FromSlash(rel))); rerr == nil { if err := writeInRoot(root, rel, data, cmp.Or(os.FileMode(mf.UntrackedModes[rel]), os.FileMode(0o644))); err != nil { return err } } else if err := removeInRoot(root, rel); err != nil { return err }
		}
		if len(arch) > 0 { return extractArchive(repoRoot, root, target.CommitSHA, arch) }; return nil
	}
	if len(treeFiles) > 0 { if err := extractArchive(repoRoot, root, target.CommitSHA, nil); err != nil { return err } }
	headFiles, _ := listTreeFiles(repoRoot, headSHA); for rel := range headFiles { if _, inT := treeFiles[rel]; !inT { if _, inU := uSet[rel]; !inU { if err := removeInRoot(root, rel); err != nil { return err } } } }
	_, curU := statusFiles(repoRoot); for _, rel := range curU { _, inT := treeFiles[rel]; _, inU := uSet[rel]; if isSafeRel(rel) && !inT && !inU { if err := removeInRoot(root, rel); err != nil { return err } } }
	for _, rel := range mf.UntrackedFiles { if data, err := os.ReadFile(filepath.Join(backupRoot, filepath.FromSlash(rel))); isSafeRel(rel) && err == nil { if err := writeInRoot(root, rel, data, cmp.Or(os.FileMode(mf.UntrackedModes[rel]), os.FileMode(0o644))); err != nil { return err } } }; return nil
}
func inspectRepo(dir string) (root, gitDir, head, branch string, err error) {
	out, err := runGit(dir, nil, "rev-parse", "--show-toplevel", "--absolute-git-dir", "--verify", "HEAD"); if err != nil { return "", "", "", "", fmt.Errorf("%w: %v", ErrNotGitRepo, err) }
	lines := strings.Split(strings.TrimSpace(string(out)), "\n"); if len(lines) < 3 { return "", "", "", "", ErrNotGitRepo }; root, gitDir, head = filepath.Clean(lines[0]), filepath.Clean(lines[1]), strings.TrimSpace(lines[2])
	if b, err := os.ReadFile(filepath.Join(gitDir, "HEAD")); err == nil { if ref, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "ref: refs/heads/"); ok { branch = strings.TrimSpace(ref) } }; return root, gitDir, head, branch, nil
}
func stashCreateShadow(repoRoot, gitDir, msg string) ([]byte, error) {
	idxPath := filepath.Join(gitDir, "index"); var env []string
	if info, err := os.Stat(idxPath); err == nil {
		raw, err := os.ReadFile(idxPath); if err != nil { return nil, err }; tmpDir := core.CacheDir(); if os.MkdirAll(tmpDir, 0o700) != nil { tmpDir = "" }
		f, err := os.CreateTemp(tmpDir, "agy-hud-git-index-*"); if err != nil && tmpDir != "" { f, err = os.CreateTemp("", "agy-hud-git-index-*") }; if err != nil { return nil, err }; tmp := f.Name(); defer func() { _ = os.Remove(tmp); _ = os.Remove(tmp + ".lock") }()
		if _, err = f.Write(raw); err != nil { _ = f.Close(); return nil, err }; if err = f.Close(); err != nil { return nil, err }; if err = os.Chtimes(tmp, info.ModTime(), info.ModTime()); err != nil { return nil, err }; env = append(os.Environ(), "GIT_INDEX_FILE="+tmp)
	} else if !errors.Is(err, os.ErrNotExist) { return nil, err }
	return runGit(repoRoot, env, "stash", "create", msg)
}
func runGit(dir string, env []string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second); defer cancel(); cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "--no-optional-locks"}, args...)...); cmd.Env = env; var stderr bytes.Buffer; cmd.Stderr = &stderr
	out, err := cmd.Output(); if err != nil && strings.TrimSpace(stderr.String()) != "" { return nil, fmt.Errorf("%w (%s)", err, strings.TrimSpace(stderr.String())) }; return out, err
}
func statusFiles(repoRoot string) (all, untracked []string) {
	out, err := runGit(repoRoot, nil, "status", "--porcelain=v1", "-z", "-uall"); if err != nil || len(out) == 0 { return nil, nil }; seen, toks := map[string]struct{}{}, bytes.Split(out, []byte{0})
	for i := 0; i < len(toks); i++ { if len(toks[i]) < 4 { continue }; xy, rel := string(toks[i][:2]), filepath.ToSlash(string(toks[i][3:])); if strings.ContainsAny(xy, "RC") { i++ }; if !isSafeRel(rel) { continue }; if _, dup := seen[rel]; !dup { seen[rel] = struct{}{}; all = append(all, rel) }; if xy == "??" { untracked = append(untracked, rel) } }; return all, untracked
}
func listTreeFiles(repoRoot, sha string) (map[string]struct{}, error) { out, err := runGit(repoRoot, nil, "ls-tree", "-r", "-z", "--name-only", sha); if err != nil { return nil, err }; m := map[string]struct{}{}; for _, e := range bytes.Split(out, []byte{0}) { if rel := filepath.ToSlash(string(e)); isSafeRel(rel) { m[rel] = struct{}{} } }; return m, nil }
func extractArchive(repoRoot string, root *os.Root, sha string, rels []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second); defer cancel(); args := []string{"-C", repoRoot, "--no-optional-locks", "archive", "--format=tar", sha}; if len(rels) > 0 { args = append(append(args, "--"), rels...) }
	cmd := exec.CommandContext(ctx, "git", args...); var stderr bytes.Buffer; cmd.Stderr = &stderr; stdout, err := cmd.StdoutPipe(); if err != nil || cmd.Start() != nil { return cmp.Or(err, errors.New("checkpoint: start git archive failed")) }; eErr := extractTarToRoot(root, stdout); _, _ = io.Copy(io.Discard, stdout); return cmp.Or(eErr, cmd.Wait())
}
func extractTarStream(repoRoot string, r io.Reader) error { root, err := os.OpenRoot(repoRoot); if err != nil { return err }; defer root.Close(); return extractTarToRoot(root, r) }
func extractTarToRoot(root *os.Root, r io.Reader) error {
	for tr := tar.NewReader(r); ; {
		hdr, err := tr.Next(); if errors.Is(err, io.EOF) { return nil } else if err != nil { return err }; if hdr.Typeflag == tar.TypeXGlobalHeader || hdr.Typeflag == tar.TypeXHeader || hdr.Typeflag == tar.TypeDir { continue }
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA { return fmt.Errorf("checkpoint: unsupported tar entry %q", hdr.Name) }; data, err := io.ReadAll(tr); if err != nil { return err }
		if err := writeInRoot(root, filepath.ToSlash(strings.TrimPrefix(hdr.Name, "./")), data, cmp.Or(os.FileMode(hdr.Mode)&0o777, os.FileMode(0o644))); err != nil { return err }
	}
}
func checkSafeInRoot(root *os.Root, rel string, forWrite bool) error {
	if !isSafeRel(rel) { return fmt.Errorf("checkpoint: unsafe path %q", rel) }
	for p := path.Dir(rel); p != "." && p != "/"; p = path.Dir(p) { if info, err := root.Lstat(p); err == nil && info.Mode()&os.ModeSymlink != 0 { return fmt.Errorf("checkpoint: refused symlink dir %q", rel) } else if err == nil && !info.IsDir() && forWrite { return fmt.Errorf("checkpoint: non-dir parent %q", rel) } }
	if info, err := root.Lstat(rel); err == nil { if info.Mode()&os.ModeSymlink != 0 && forWrite { return root.Remove(rel) }; if info.IsDir() { return fmt.Errorf("checkpoint: target %q is dir", rel) } }; return nil
}
func writeInRoot(root *os.Root, rel string, data []byte, perm os.FileMode) error { if err := checkSafeInRoot(root, rel, true); err != nil { return err }; if dir := path.Dir(rel); dir != "." { if err := root.MkdirAll(dir, 0o755); err != nil { return err } }; return root.WriteFile(rel, data, perm) }
func removeInRoot(root *os.Root, rel string) error { if err := checkSafeInRoot(root, rel, false); err != nil { return err }; if err := root.Remove(rel); err != nil && !errors.Is(err, os.ErrNotExist) { return err }; return nil }
func normRepoRel(repoRoot, raw string) (string, error) {
	p := strings.TrimSpace(raw); if p == "" { return "", errors.New("checkpoint: empty path") }; abs := filepath.Clean(p); if !filepath.IsAbs(p) { abs = filepath.Clean(filepath.Join(repoRoot, p)) }
	rel, err := filepath.Rel(filepath.Clean(repoRoot), abs); if err != nil || strings.HasPrefix(rel, "..") || rel == "." { if er, e1 := filepath.EvalSymlinks(filepath.Clean(repoRoot)); e1 == nil { if ep, e2 := filepath.EvalSymlinks(filepath.Dir(abs)); e2 == nil { rel, err = filepath.Rel(er, filepath.Join(ep, filepath.Base(abs))) } } }
	if err != nil || !isSafeRel(filepath.ToSlash(rel)) { return "", fmt.Errorf("checkpoint: path %q escapes repo root", raw) }; return filepath.ToSlash(rel), nil
}
func isSafeRel(s string) bool { if s == "" || s == "." || strings.HasPrefix(s, "/") { return false }; for _, seg := range strings.Split(s, "/") { if seg == "" || seg == "." || seg == ".." || seg == ".git" { return false } }; return true }
func isHexRev(s string) bool { if len(s) < 7 || len(s) > 64 { return false }; for i := 0; i < len(s); i++ { if c := s[i]; !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) { return false } }; return true }
