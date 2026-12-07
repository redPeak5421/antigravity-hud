package checkpoint

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

func setupHermeticCheckpointEnv(t *testing.T) string {
	t.Helper()
	pluginData := t.TempDir()
	appData := t.TempDir()
	t.Setenv("AGY_HUD_DATA_DIR", "")
	t.Setenv("PLUGIN_DATA", pluginData)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", appData)
	return pluginData
}

func initTempGitRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	gitExec(t, repo, "init", "-b", "main")
	gitExec(t, repo, "config", "user.name", "HUD Test")
	gitExec(t, repo, "config", "user.email", "hud@test.local")
	gitExec(t, repo, "config", "commit.gpgsign", "false")
	return repo
}

func gitExec(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{"-C", dir}, args...)
	cmd := exec.Command("git", full...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

type gitStateFingerprint struct {
	headSHA      string
	indexBytesSHA string
	indexModNano int64
	hasRefsStash bool
}

func snapshotGitInvariants(t *testing.T, repo string) gitStateFingerprint {
	t.Helper()
	head := gitExec(t, repo, "rev-parse", "HEAD")

	indexPath := filepath.Join(repo, ".git", "index")
	idxRaw, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("ReadFile .git/index: %v", err)
	}
	sum := sha256.Sum256(idxRaw)
	info, err := os.Stat(indexPath)
	if err != nil {
		t.Fatalf("Stat .git/index: %v", err)
	}

	stashCmd := exec.Command("git", "-C", repo, "--no-optional-locks", "rev-parse", "--verify", "--quiet", "refs/stash")
	hasStash := stashCmd.Run() == nil

	return gitStateFingerprint{
		headSHA:       head,
		indexBytesSHA: hex.EncodeToString(sum[:]),
		indexModNano:  info.ModTime().UnixNano(),
		hasRefsStash:  hasStash,
	}
}

func assertGitInvariantsUntouched(t *testing.T, before, after gitStateFingerprint, contextLabel string) {
	t.Helper()
	if before.headSHA != after.headSHA {
		t.Fatalf("[%s] HEAD mutated: %s -> %s", contextLabel, before.headSHA, after.headSHA)
	}
	if before.indexBytesSHA != after.indexBytesSHA {
		t.Fatalf("[%s] .git/index bytes mutated!", contextLabel)
	}
	if before.indexModNano != after.indexModNano {
		t.Fatalf("[%s] .git/index mtime mutated: %d -> %d", contextLabel, before.indexModNano, after.indexModNano)
	}
	if before.hasRefsStash != after.hasRefsStash {
		t.Fatalf("[%s] refs/stash mutated: %v -> %v", contextLabel, before.hasRefsStash, after.hasRefsStash)
	}
}

func TestShadowCheckpointsSelectiveAndFullRestoreWithoutIndexMutation(t *testing.T) {
	setupHermeticCheckpointEnv(t)
	repo := initTempGitRepo(t)
	convID := "conv-undo-parity"

	// Commit initial baseline files.
	writeRepoFile(t, repo, "app.go", "package main\n// baseline v0\n")
	writeRepoFile(t, repo, "pkg/util.go", "package pkg\n// util v0\n")
	gitExec(t, repo, "add", ".")
	gitExec(t, repo, "commit", "-m", "initial commit")

	// Also stage an intentional user index modification on `staged.txt` to prove `.git/index` stays 100% untouched!
	writeRepoFile(t, repo, "staged.txt", "staged user work")
	gitExec(t, repo, "add", "staged.txt")

	// Turn 1 working tree state: modified `app.go` (v1) + untracked `draft-notes.md` (v1).
	writeRepoFile(t, repo, "app.go", "package main\n// turn 1 edit\n")
	writeRepoFile(t, repo, "draft-notes.md", "notes at turn 1\n")

	invariantsBefore := snapshotGitInvariants(t, repo)

	cfg := core.CheckpointsConfig{
		AutoCheckpoint:        true,
		MaxCheckpoints:        10,
		MaxUntrackedFileBytes: 1 << 20,
	}

	cp1, err := Create(convID, repo, "Refactor app.go for turn 1", cfg)
	if err != nil {
		t.Fatalf("Create turn 1 failed: %v", err)
	}
	if cp1.Turn != 1 || cp1.CleanTree || cp1.Branch != "main" {
		t.Fatalf("unexpected cp1: %+v", cp1)
	}
	assertGitInvariantsUntouched(t, invariantsBefore, snapshotGitInvariants(t, repo), "after Create turn 1")

	// Simulate rogue agent edits during Turn 2: overwrites `app.go`, edits `pkg/util.go`,
	// modifies untracked `draft-notes.md`, and creates rogue untracked `rogue-gen.tmp`.
	writeRepoFile(t, repo, "app.go", "package main\n// BROKEN TURN 2 EDIT\n")
	writeRepoFile(t, repo, "pkg/util.go", "package pkg\n// util turn 2 edit\n")
	writeRepoFile(t, repo, "draft-notes.md", "notes overwritten in turn 2\n")
	writeRepoFile(t, repo, "rogue-gen.tmp", "unwanted generated file\n")

	cp2, err := Create(convID, repo, "Turn 2 prompt", cfg)
	if err != nil {
		t.Fatalf("Create turn 2 failed: %v", err)
	}
	if cp2.Turn != 2 {
		t.Fatalf("expected Turn 2, got %d", cp2.Turn)
	}
	assertGitInvariantsUntouched(t, invariantsBefore, snapshotGitInvariants(t, repo), "after Create turn 2")

	// Verify Diff against Turn 1 shows the BROKEN TURN 2 EDIT delta without touching .git/index!
	diffStr, err := Diff(repo, cp1.CommitSHA)
	if err != nil {
		t.Fatalf("Diff failed: %v", err)
	}
	if !strings.Contains(diffStr, "BROKEN TURN 2 EDIT") {
		t.Fatalf("expected Diff to contain Turn 2 delta, got:\n%s", diffStr)
	}
	assertGitInvariantsUntouched(t, invariantsBefore, snapshotGitInvariants(t, repo), "after Diff")

	// 1. Selective Restore: restore ONLY `app.go` back to Turn 1, keeping `pkg/util.go` at Turn 2!
	if err := Restore(convID, repo, 1, []string{"app.go"}); err != nil {
		t.Fatalf("Selective Restore(app.go) failed: %v", err)
	}
	assertGitInvariantsUntouched(t, invariantsBefore, snapshotGitInvariants(t, repo), "after selective Restore")

	if got := readRepoFile(t, repo, "app.go"); got != "package main\n// turn 1 edit\n" {
		t.Fatalf("selective restore app.go mismatch: %q", got)
	}
	if got := readRepoFile(t, repo, "pkg/util.go"); got != "package pkg\n// util turn 2 edit\n" {
		t.Fatalf("expected pkg/util.go untouched by selective restore, got: %q", got)
	}

	// Verify safety pre-restore checkpoint (Turn 3) was automatically recorded!
	entries, err := List(convID)
	if err != nil || len(entries) != 3 {
		t.Fatalf("expected 3 checkpoints (including safety pre-restore), got %d (err=%v)", len(entries), err)
	}

	// 2. Full Working-Tree Restore back to Turn 1:
	// - `pkg/util.go` reverts to `util v0`
	// - `draft-notes.md` reverts to `notes at turn 1`
	// - `rogue-gen.tmp` (created after Turn 1) is removed!
	// - `.git/index` & `refs/stash` STILL remain 100% untouched!
	if err := Restore(convID, repo, 1, nil); err != nil {
		t.Fatalf("Full Restore(turn 1) failed: %v", err)
	}
	assertGitInvariantsUntouched(t, invariantsBefore, snapshotGitInvariants(t, repo), "after full Restore")

	if got := readRepoFile(t, repo, "pkg/util.go"); got != "package pkg\n// util v0\n" {
		t.Fatalf("full restore pkg/util.go = %q", got)
	}
	if got := readRepoFile(t, repo, "draft-notes.md"); got != "notes at turn 1\n" {
		t.Fatalf("full restore untracked draft-notes.md = %q", got)
	}
	if _, serr := os.Stat(filepath.Join(repo, "rogue-gen.tmp")); !os.IsNotExist(serr) {
		t.Fatalf("expected rogue-gen.tmp created after Turn 1 to be cleaned up on full restore")
	}
}

func TestCheckpointsPruningMaxEntries(t *testing.T) {
	setupHermeticCheckpointEnv(t)
	repo := initTempGitRepo(t)
	convID := "conv-prune"

	writeRepoFile(t, repo, "file.txt", "init\n")
	gitExec(t, repo, "add", ".")
	gitExec(t, repo, "commit", "-m", "init")

	cfg := core.CheckpointsConfig{
		AutoCheckpoint:        true,
		MaxCheckpoints:        3,
		MaxUntrackedFileBytes: 1 << 20,
	}

	for turn := 1; turn <= 5; turn++ {
		writeRepoFile(t, repo, "untracked.txt", strings.Repeat("x", turn))
		if _, err := Create(convID, repo, "prompt", cfg); err != nil {
			t.Fatalf("Create #%d failed: %v", turn, err)
		}
	}

	list, err := List(convID)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(list) != 3 || list[0].Turn != 3 || list[2].Turn != 5 {
		t.Fatalf("expected turns [3,4,5] after pruning to MaxCheckpoints=3, got: %+v", list)
	}

	// Verify pruned turn-1 and turn-2 backup directories were removed from disk.
	cpDir := core.CheckpointsDir(convID)
	if _, err := os.Stat(filepath.Join(cpDir, "turn-1")); !os.IsNotExist(err) {
		t.Fatalf("expected turn-1 directory to be pruned")
	}
	if _, err := os.Stat(filepath.Join(cpDir, "turn-2")); !os.IsNotExist(err) {
		t.Fatalf("expected turn-2 directory to be pruned")
	}
}

func TestRacyGitSameSecondEqualSizeEditPreserved(t *testing.T) {
	setupHermeticCheckpointEnv(t)
	repo := initTempGitRepo(t)
	convID := "conv-racy-git"

	// Exact 28-byte baseline vs 28-byte edit on the same inode!
	const v0 = "package main\n// v0_00000000\n"
	const v1 = "package main\n// v1_11111111\n"
	if len(v0) != len(v1) {
		t.Fatalf("test precondition: v0 and v1 must have equal length")
	}

	writeRepoFile(t, repo, "racy.go", v0)
	gitExec(t, repo, "add", "racy.go")
	gitExec(t, repo, "commit", "-m", "baseline")

	// Overwrite racy.go in-place (preserving inode & size) and force both racy.go and .git/index
	// to share the exact same past integer-second mtime while Create runs in a later second!
	racyPath := filepath.Join(repo, "racy.go")
	indexPath := filepath.Join(repo, ".git", "index")
	if err := os.WriteFile(racyPath, []byte(v1), 0o644); err != nil {
		t.Fatalf("WriteFile racy.go: %v", err)
	}
	sameSec := time.Now().Truncate(time.Second).Add(-5 * time.Second)
	if err := os.Chtimes(racyPath, sameSec, sameSec); err != nil {
		t.Fatalf("Chtimes racy.go: %v", err)
	}
	if err := os.Chtimes(indexPath, sameSec, sameSec); err != nil {
		t.Fatalf("Chtimes .git/index: %v", err)
	}

	before := snapshotGitInvariants(t, repo)
	cfg := core.DefaultConfig().Checkpoints
	cp1, err := Create(convID, repo, "Racy equal-size edit", cfg)
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	assertGitInvariantsUntouched(t, before, snapshotGitInvariants(t, repo), "after racy Create")

	if cp1.CleanTree || cp1.CommitSHA == cp1.HeadSHA {
		t.Fatalf("racy-git failure: git stash create missed same-second equal-size edit! cp1=%+v", cp1)
	}

	// Overwrite racy.go with v2 and restore Turn 1 -> must restore v1 (NOT v0)!
	writeRepoFile(t, repo, "racy.go", "package main\n// v2_broken_edit_longer\n")
	if err := Restore(convID, repo, 1, []string{"racy.go"}); err != nil {
		t.Fatalf("Restore failed: %v", err)
	}
	assertGitInvariantsUntouched(t, before, snapshotGitInvariants(t, repo), "after racy Restore")
	if got := readRepoFile(t, repo, "racy.go"); got != v1 {
		t.Fatalf("racy Restore got %q, want %q", got, v1)
	}
}

func TestRestoreAndExtractTarRejectPathTraversalAndSymlinkEscape(t *testing.T) {
	setupHermeticCheckpointEnv(t)
	repo := initTempGitRepo(t)
	outsideDir := t.TempDir()
	outsideVictim := filepath.Join(outsideDir, "victim.go")
	if err := os.WriteFile(outsideVictim, []byte("DO NOT TOUCH"), 0o600); err != nil {
		t.Fatalf("WriteFile outsideVictim: %v", err)
	}

	// 1. Lexical `../escape.txt` tar entry must be rejected.
	var badTar1 bytes.Buffer
	tw1 := tar.NewWriter(&badTar1)
	_ = tw1.WriteHeader(&tar.Header{Name: "../escape.txt", Mode: 0o600, Size: 4, Typeflag: tar.TypeReg})
	_, _ = tw1.Write([]byte("evil"))
	_ = tw1.Close()
	if err := extractTarStream(repo, &badTar1); err == nil {
		t.Fatalf("expected extractTarStream to reject ../escape.txt")
	}

	// 2. `.git/config` tar entry must be rejected.
	var badTar2 bytes.Buffer
	tw2 := tar.NewWriter(&badTar2)
	_ = tw2.WriteHeader(&tar.Header{Name: ".git/config", Mode: 0o600, Size: 4, Typeflag: tar.TypeReg})
	_, _ = tw2.Write([]byte("evil"))
	_ = tw2.Close()
	if err := extractTarStream(repo, &badTar2); err == nil {
		t.Fatalf("expected extractTarStream to reject .git/config")
	}

	// 3. Intermediate directory symlink escape (`<repo>/sub -> outsideDir`) during Restore & extractTarStream!
	convID := "conv-symlink-guard"
	writeRepoFile(t, repo, "sub/victim.go", "tracked safe version\n")
	gitExec(t, repo, "add", ".")
	gitExec(t, repo, "commit", "-m", "add sub/victim.go")

	cfg := core.DefaultConfig().Checkpoints
	if _, err := Create(convID, repo, "Turn 1", cfg); err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Replace `<repo>/sub` directory with a symlink pointing to `outsideDir`!
	if err := os.RemoveAll(filepath.Join(repo, "sub")); err != nil {
		t.Fatalf("RemoveAll sub: %v", err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(repo, "sub")); err != nil {
		t.Fatalf("Symlink sub -> outsideDir: %v", err)
	}

	// Selective restore must refuse to write through symlinked `sub`!
	if err := Restore(convID, repo, 1, []string{"sub/victim.go"}); err == nil {
		t.Fatalf("expected selective Restore to reject intermediate symlink directory escape")
	}
	// Full restore must also refuse to write through symlinked `sub`!
	if err := Restore(convID, repo, 1, nil); err == nil {
		t.Fatalf("expected full Restore to reject intermediate symlink directory escape")
	}

	// Verify outsideVictim was NOT overwritten or deleted!
	gotOutside, err := os.ReadFile(outsideVictim)
	if err != nil || string(gotOutside) != "DO NOT TOUCH" {
		t.Fatalf("outsideVictim corrupted! got %q, err=%v", string(gotOutside), err)
	}
}

func writeRepoFile(t *testing.T, repo, rel, content string) {
	t.Helper()
	full := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile %s: %v", rel, err)
	}
}

func readRepoFile(t *testing.T, repo, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("ReadFile %s: %v", rel, err)
	}
	return string(b)
}
