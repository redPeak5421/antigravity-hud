package checkpoint

import (
	"archive/tar"; "bytes"; "crypto/sha256"; "encoding/hex"; "os"; "os/exec"; "path/filepath"; "strings"; "testing"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"
)

func TestCheckpointsShadowRestorePruneRacyAndSecurity(t *testing.T) {
	for k, v := range map[string]string{"AGY_HUD_DATA_DIR": "", "PLUGIN_DATA": t.TempDir(), "ANTIGRAVITY_APP_DATA_DIR": t.TempDir()} { t.Setenv(k, v) }
	req := func(ok bool, m string) { if !ok { t.Fatal(m) } }; git := func(dir string, args ...string) string { out, err := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); if err != nil { t.Fatalf("git %v: %v\n%s", args, err, out) }; return strings.TrimSpace(string(out)) }
	initRepo := func() string { r := t.TempDir(); git(r, "init", "-b", "main"); git(r, "config", "user.name", "T"); git(r, "config", "user.email", "t@t"); git(r, "config", "commit.gpgsign", "false"); return r }
	wf := func(r, rel, s string) { p := filepath.Join(r, filepath.FromSlash(rel)); _ = os.MkdirAll(filepath.Dir(p), 0o755); if err := os.WriteFile(p, []byte(s), 0o644); err != nil { t.Fatal(err) } }; rf := func(r, rel string) string { b, err := os.ReadFile(filepath.Join(r, filepath.FromSlash(rel))); if err != nil { t.Fatal(err) }; return string(b) }
	fp := func(r string) [4]string { idx := filepath.Join(r, ".git", "index"); b, _ := os.ReadFile(idx); sum := sha256.Sum256(b); st, _ := os.Stat(idx); sh := "0"; if exec.Command("git", "-C", r, "rev-parse", "--verify", "--quiet", "refs/stash").Run() == nil { sh = "1" }; return [4]string{git(r, "rev-parse", "HEAD"), hex.EncodeToString(sum[:]), st.ModTime().UTC().Format(time.RFC3339Nano), sh} }
	repo, conv := initRepo(), "conv-undo"; wf(repo, "app.go", "v0"); wf(repo, "pkg/u.go", "u0"); git(repo, "add", "."); git(repo, "commit", "-m", "init"); wf(repo, "staged.txt", "keep"); git(repo, "add", "staged.txt"); wf(repo, "app.go", "v1"); wf(repo, "notes.md", "n1"); before := fp(repo)
	cfg := core.CheckpointsConfig{AutoCheckpoint: true, MaxCheckpoints: 10, MaxUntrackedFileBytes: 1 << 20}; cp1, err := Create(conv, repo, "turn 1", cfg); req(err == nil && cp1.Turn == 1 && !cp1.CleanTree && cp1.Branch == "main" && fp(repo) == before, "cp1")
	wf(repo, "app.go", "BROKEN"); wf(repo, "pkg/u.go", "u2"); wf(repo, "notes.md", "n2"); wf(repo, "rogue.tmp", "x"); cp2, err := Create(conv, repo, "turn 2", cfg); d, derr := DiffTurn(conv, repo, "#1"); req(err == nil && cp2.Turn == 2 && derr == nil && strings.Contains(d, "BROKEN") && fp(repo) == before, "cp2/diff")
	req(Restore(conv, repo, 1, []string{"app.go"}) == nil && rf(repo, "app.go") == "v1" && rf(repo, "pkg/u.go") == "u2" && fp(repo) == before, "sel")
	ls, _ := List(conv); req(len(ls) == 3 && Restore(conv, repo, 1, nil) == nil && rf(repo, "pkg/u.go") == "u0" && rf(repo, "notes.md") == "n1" && fp(repo) == before, "full"); _, serr := os.Stat(filepath.Join(repo, "rogue.tmp")); req(os.IsNotExist(serr), "rogue")
	pr := initRepo(); wf(pr, "f.txt", "0"); git(pr, "add", "."); git(pr, "commit", "-m", "i"); pcfg := core.CheckpointsConfig{AutoCheckpoint: true, MaxCheckpoints: 3, MaxUntrackedFileBytes: 1 << 20}
	for i := 1; i <= 5; i++ { wf(pr, "u.txt", strings.Repeat("x", i)); _, err = Create("cp-prune", pr, "p", pcfg); req(err == nil, "pc") }; pls, _ := List("cp-prune"); _, e1 := os.Stat(filepath.Join(core.CheckpointsDir("cp-prune"), "turn-1")); req(len(pls) == 3 && pls[0].Turn == 3 && pls[2].Turn == 5 && os.IsNotExist(e1), "prune")
	// git archive applies checkout filters. Exercise both working-tree formats
	// with byte-for-byte assertions independent of the user's core.autocrlf.
	for _, tc := range []struct{ name, newline string }{{"lf", "\n"}, {"crlf", "\r\n"}} {
		t.Run("racy-"+tc.name, func(t *testing.T) {
			rr, id := initRepo(), "cp-racy-"+tc.name
			wf(rr, ".gitattributes", "racy.go text eol="+tc.name+"\n")
			rv0 := "package main"+tc.newline+"// v0_0000"+tc.newline
			rv1 := "package main"+tc.newline+"// v1_1111"+tc.newline
			wf(rr, "racy.go", rv0)
			ts := time.Now().Truncate(time.Second).Add(-5 * time.Second)
			setTime := func(f string) {
				if err := os.Chtimes(filepath.Join(rr, f), ts, ts); err != nil { t.Fatal(err) }
			}
			setTime("racy.go")
			git(rr, "add", ".")
			git(rr, "commit", "-m", "r")
			wf(rr, "racy.go", rv1)
			setTime("racy.go")
			setTime(".git/index")
			rb := fp(rr)
			rcp, err := Create(id, rr, "racy", cfg)
			if err != nil { t.Fatal(err) }
			if rcp.CleanTree || rcp.CommitSHA == rcp.HeadSHA { t.Fatalf("missed same-size edit: %+v", rcp) }
			wf(rr, "racy.go", "v2_longer")
			if err := Restore(id, rr, 1, []string{"racy.go"}); err != nil { t.Fatal(err) }
			if got := rf(rr, "racy.go"); got != rv1 { t.Fatalf("restored %q, want %q", got, rv1) }
			if got := fp(rr); got != rb { t.Fatalf("Git state changed: %v, want %v", got, rb) }
		})
	}
	sr, outDir := initRepo(), t.TempDir(); victim := filepath.Join(outDir, "victim.go"); _ = os.WriteFile(victim, []byte("SAFE"), 0o600); mkTar := func(name string) *bytes.Buffer { var b bytes.Buffer; tw := tar.NewWriter(&b); _ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: 4, Typeflag: tar.TypeReg}); _, _ = tw.Write([]byte("evil")); _ = tw.Close(); return &b }
	req(extractTarStream(sr, mkTar("../escape.txt")) != nil && extractTarStream(sr, mkTar(".git/config")) != nil, "tar"); wf(sr, "sub/victim.go", "ok"); git(sr, "add", "."); git(sr, "commit", "-m", "sub"); _, err = Create("cp-sym", sr, "s", cfg); req(err == nil, "sym-cp")
	_ = os.RemoveAll(filepath.Join(sr, "sub")); _ = os.Symlink(outDir, filepath.Join(sr, "sub")); req(Restore("cp-sym", sr, 1, []string{"sub/victim.go"}) != nil && Restore("cp-sym", sr, 1, nil) != nil, "sym"); gotV, _ := os.ReadFile(victim); req(string(gotV) == "SAFE", "victim")
}
