package telemetry

import (
	"bytes"; "context"; "fmt"; "image"; "image/color"; "image/png"; "os"; "os/exec"; "path/filepath"; "strings"; "testing"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"
)

func setupHermeticEnv(t testing.TB) (pd, ad, gc string) {
	t.Helper(); pd, ad, gc = t.TempDir(), t.TempDir(), t.TempDir()
	for k, v := range map[string]string{"AGY_HUD_DATA_DIR": "", "AGY_HUD_CONFIG": "", "PLUGIN_DATA": pd, "ANTIGRAVITY_APP_DATA_DIR": ad, "AGY_GEMINI_CONFIG_DIR": gc, "AGY_CLI_AUTO_COMPACT_OVERRIDE": "", "ANTIGRAVITY_LS_ADDRESS": "localhost:59999", "ANTIGRAVITY_CONVERSATION_ID": "", "AGY_HUD_WRAP_ID": "", "AGY_HUD_LANGUAGE": "", "AGY_HUD_LANG": ""} { t.Setenv(k, v) }
	return pd, ad, gc
}
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper(); cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=t@e.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=t@e.com")
	out, err := cmd.CombinedOutput(); if err != nil { t.Fatalf("git %v: %v\n%s", args, err, out) }; return strings.TrimSpace(string(out))
}
func TestTranscriptTailerLargeMalformedTruncateAndRotate(t *testing.T) {
	setupHermeticEnv(t); req := func(ok bool, m string) { if !ok { t.Fatal(m) } }; cfg := core.DefaultConfig()
	conv := "conv-tail-test"; tPath := core.TranscriptPath(conv); _ = os.MkdirAll(filepath.Dir(tPath), 0o700)
	t0 := time.Now().UTC().Add(-90 * time.Second).Truncate(time.Second); t1, t2, t3 := t0.Add(2*time.Second), t0.Add(5*time.Second), t0.Add(8*time.Second)
	lines := []string{
		fmt.Sprintf(`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":%q,"content":"<USER_REQUEST>\nBuild HUD\n</USER_REQUEST>","media":[{"mime_type":"image/png","uri":"file:///tmp/mockup.png"}]}`, t0.Format(time.RFC3339)),
		fmt.Sprintf(`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":%q,"input_tokens":18000,"cache_read_tokens":2000,"output_tokens":600,"tool_calls":[{"name":"read_file","args":{"Path":"\"/repo/core/models.go\"","StartLine":"42"}},{"name":"run_command","args":{"CommandLine":"\"npm run dev -- --port 5173\"","IsDaemon":"true","toolSummary":"\"Vite\""}},{"name":"update_steps","args":{"steps":"[{\"title\":\"Parse\",\"status\":\"done\"},{\"title\":\"Enrich git\",\"status\":\"in_progress\"},{\"title\":\"Tests\",\"status\":\"pending\"}]"}}]}`, t1.Format(time.RFC3339)),
		fmt.Sprintf(`{"step_index":2,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":%q,"content":"ok"}`, t2.Format(time.RFC3339)),
		fmt.Sprintf(`{"step_index":3,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":%q,"content":"Command exited with code 1.\nError: EADDRINUSE"}`, t2.Format(time.RFC3339)),
		fmt.Sprintf(`{"step_index":4,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":%q,"content":"OK"}`, t2.Format(time.RFC3339)),
		fmt.Sprintf(`{"step_index":5,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":%q,"input_tokens":12000,"cache_read_tokens":20000,"output_tokens":900,"tool_calls":[{"name":"edit_file","args":{"Path":"/repo/telemetry/transcript.go"}}]}`, t3.Format(time.RFC3339)),
	}
	_ = os.WriteFile(tPath, []byte(strings.Join(lines, "\n")+"\n"), 0o600); tDir := filepath.Join(core.BrainDir(conv), ".system_generated", "tasks"); _ = os.MkdirAll(tDir, 0o700)
	_ = os.WriteFile(filepath.Join(tDir, "web.log"), []byte("pid=4321\nListening on http://localhost:3000 and http://localhost:59999\n"), 0o600)
	used := 32.0; st := &core.StatusLineData{ConversationID: conv, TranscriptPath: tPath, ContextWindow: &core.StatusLineContext{ContextWindowSize: 100000, UsedPercentage: &used}}
	sum, err := TailTranscript(conv, tPath, st, cfg); ip := CurrentInProgressStep(sum); ps := map[int]bool{}; for _, d := range sum.DaemonPorts { ps[d.Port] = true }
	req(err == nil && sum.StepCount == 6 && sum.SessionStart.Equal(t0) && sum.DurationSeconds >= 80 && len(sum.ActiveTools) == 1 && sum.ActiveTools[0].Target == "transcript.go" && len(sum.RecentTools) == 3 && sum.RecentTools[0].Line == 42 && sum.ToolCounts["edit_file"] == 1 && sum.ToolErrors["run_command"] == 1 && sum.StepsDone == 1 && sum.StepsTotal == 3 && ip != nil && ip.Title == "Enrich git" && len(sum.AttachedMediaURIs) == 1 && sum.TokPerSec > 0 && sum.AvgTurnDelta > 0 && sum.AutoCompactThresholdPct == 80 && sum.EstTurnsToCompact > 0 && len(sum.TopTokenHogs) > 0 && ps[3000] && ps[5173] && !ps[59999], "cold")
	t.Setenv("AGY_CLI_AUTO_COMPACT_OVERRIDE", "0.70"); sFast, _ := TailTranscript(conv, tPath, st, cfg); req(sFast.AutoCompactThresholdPct == 70, "override")
	f, _ := os.OpenFile(tPath, os.O_WRONLY|os.O_APPEND, 0o600); _, _ = f.WriteString(`{"step_index":6,"type":"GENERIC","status":"DONE","created_at":"2026-12-04T04:00:00Z"`); _ = f.Close()
	sPart, _ := TailTranscript(conv, tPath, st, cfg); f, _ = os.OpenFile(tPath, os.O_WRONLY|os.O_APPEND, 0o600); _, _ = f.WriteString(`,"content":"Edited"}`+"\n"); _ = f.Close()
	sComp, _ := TailTranscript(conv, tPath, st, cfg); req(sPart.StepCount == 6 && len(sPart.ActiveTools) == 1 && sComp.StepCount == 7 && len(sComp.ActiveTools) == 0 && len(sComp.RecentTools) == 4 && sComp.RecentTools[3].Name == "edit_file", "part/comp")
	lc := "conv-large"; lp := core.TranscriptPath(lc); _ = os.MkdirAll(filepath.Dir(lp), 0o700); var sb strings.Builder; startTS, pad := time.Date(2026, 12, 4, 1, 15, 0, 0, time.UTC), strings.Repeat("x", 900)
	for i := 0; i < 420; i++ { ts := startTS.Add(time.Duration(i) * time.Second).Format(time.RFC3339); if i == 0 { fmt.Fprintf(&sb, `{"step_index":0,"type":"USER_INPUT","status":"DONE","created_at":%q,"content":"%s"}`+"\n", ts, pad) } else if i == 419 { fmt.Fprintf(&sb, `{"step_index":419,"type":"PLANNER_RESPONSE","status":"DONE","created_at":%q,"tool_calls":[{"name":"update_steps","args":{"steps":[{"title":"A","status":"done"},{"title":"B","status":"done"}]}}]}`+"\n", ts) } else { fmt.Fprintf(&sb, `{"step_index":%d,"type":"GENERIC","status":"DONE","created_at":%q,"content":"%s"}`+"\n", i, ts, pad) } }
	_ = os.WriteFile(lp, []byte(sb.String()), 0o600); lSum, _ := TailTranscript(lc, lp, nil, cfg); req(lSum.SessionStart.Equal(startTS) && lSum.StepCount == 420 && lSum.StepsDone == 2 && lSum.StepsTotal == 2, "large")
	rc := "conv-res"; rp := core.TranscriptPath(rc); _ = os.MkdirAll(filepath.Dir(rp), 0o700)
	_ = os.WriteFile(rp, bytes.Join([][]byte{[]byte(`{"step_index":0,"type":"USER_INPUT","status":"DONE","created_at":"2026-12-04T03:00:00Z","content":"ok"}`), []byte(`{bad json`), append([]byte(`{"step_index":1,`), 0xff, 0xfe), []byte(`{"step_index":2,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-04T03:00:04Z","tool_calls":[{"name":"read_file","args":{"Path":"/repo/ok.go"}}]}`), []byte(`{"step_index":3,"type":"GENERIC","status":"DONE","created_at":"2026-12-04T03:00:05Z","content":"ok"}`), nil}, []byte("\n")), 0o600)
	r1, _ := TailTranscript(rc, rp, nil, cfg); _ = os.Truncate(rp, 0); r0, _ := TailTranscript(rc, rp, nil, cfg)
	_ = os.WriteFile(rp, []byte(`{"step_index":0,"type":"USER_INPUT","status":"DONE","created_at":"2026-12-04T03:10:00Z","content":"a"}`+"\n"+`{"step_index":4,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-04T03:10:05Z","tool_calls":[{"name":"edit_file","args":{"Path":"/a.go"}}]}`+"\n"), 0o600)
	r5, _ := TailTranscript(rc, rp, nil, cfg); _ = os.WriteFile(rp+".rot", []byte(`{"step_index":0,"type":"USER_INPUT","status":"DONE","created_at":"2026-12-04T04:00:00Z","content":"new"}`+"\n"), 0o600); _ = os.Rename(rp+".rot", rp); rRot, _ := TailTranscript(rc, rp, nil, cfg)
	req(r1.StepCount == 4 && r1.ToolCounts["read_file"] == 1 && r0.StepCount == 0 && r5.StepCount == 5 && rRot.StepCount == 1 && len(rRot.ToolCounts) == 0, "resilience")
}
func TestGitSwarmEnvMediaSnapshotIsolationAndMigration(t *testing.T) {
	_, _, gc := setupHermeticEnv(t); req := func(ok bool, m string) { if !ok { t.Fatal(m) } }
	for raw, want := range map[string]string{"git@github.com:redpeak5421/antigravity-hud.git": "https://github.com/redpeak5421/antigravity-hud", "ssh://git@gitlab.com:2222/team/sub/project.git": "https://gitlab.com/team/sub/project", "https://oauth2:sec@github.com/org/repo.git": "https://github.com/org/repo", "https://gitlab.com/org/repo/": "https://gitlab.com/org/repo"} { req(NormalizeGitRemoteURL(raw) == want, raw) }
	bare, repo := filepath.Join(t.TempDir(), "origin.git"), filepath.Join(t.TempDir(), "repo"); _ = os.MkdirAll(bare, 0o700); _ = os.MkdirAll(repo, 0o700)
	runGit(t, bare, "init", "--bare", "-b", "main"); runGit(t, repo, "init", "-b", "main"); runGit(t, repo, "remote", "add", "origin", bare)
	fa := filepath.Join(repo, "a.txt"); _ = os.WriteFile(fa, []byte("1\n2\n3\n"), 0o600); runGit(t, repo, "add", "."); runGit(t, repo, "commit", "-m", "init"); runGit(t, repo, "push", "-u", "origin", "main")
	_ = os.WriteFile(fa, []byte("1\n2\n3\n4\n"), 0o600); runGit(t, repo, "commit", "-am", "a1"); _ = os.WriteFile(fa, []byte("st\n"), 0o600); runGit(t, repo, "stash", "push", "-m", "s1")
	runGit(t, repo, "remote", "set-url", "origin", "git@github.com:redpeak5421/antigravity-hud.git"); _ = os.WriteFile(fa, []byte("1\n2m\n3\n4\n5\n"), 0o600); _ = os.WriteFile(filepath.Join(repo, "u.go"), []byte("package m\n"), 0o600)
	gCfg := core.DefaultConfig(); gCfg.Git.ShowStash = true; gs := CollectGitSummary(context.Background(), repo, &core.StatusLineData{VCS: &core.StatusLineVCS{Type: "git", Branch: "main", Dirty: true}}, gCfg)
	wt := filepath.Join(t.TempDir(), "wt-feat"); runGit(t, repo, "worktree", "add", wt, "-b", "feat/wt"); wts := CollectGitSummary(context.Background(), wt, nil, gCfg)
	req(gs.Available && gs.Branch == "main" && gs.Ahead == 1 && gs.AddedLines == 2 && gs.DeletedLines == 1 && gs.ChangedFiles == 1 && gs.UntrackedFiles == 1 && gs.StashCount == 1 && !gs.IsWorktree && gs.RemoteURL == "https://github.com/redpeak5421/antigravity-hud" && wts.IsWorktree && wts.Branch == "feat/wt" && wts.RemoteURL == gs.RemoteURL, "git/wt")
	for _, e := range []string{"", "default", "pending-w"} { req(!ReadSwarmSummary(e).Active, "eph-sw") }
	sDir := core.SwarmDir("conv-sw"); _ = os.MkdirAll(sDir, 0o700); _ = os.WriteFile(filepath.Join(sDir, "members.json"), []byte(`{"title":"HUD","members":{"z-stop":{"role":"worker","desired_state":"stopped"},"w-done":{"role":"worker","desired_state":"waiting"},"w-b":{"role":"worker","desired_state":"working"},"k1":{"role":"worker","desired_state":"killed"},"coordinator":{"role":"coordinator","desired_state":"waiting"},"w-wait":{"role":"worker","desired_state":"waiting"},"w-a":{"role":"worker","desired_state":"working"}}}`), 0o600)
	_ = os.WriteFile(filepath.Join(sDir, "plan.json"), []byte(`{"goal":{"line":"fast"},"tasks":{"w-a":"t"}}`), 0o600); _ = os.WriteFile(filepath.Join(sDir, "board.jsonl"), []byte(`{"seq":1,"agent":"k1","text":"[done]"}`+"\n"+`{"seq":2,"agent":"w-done","text":"[done]"}`+"\n"), 0o600)
	sw := ReadSwarmSummary("conv-sw"); wantW := []string{"coordinator", "w-a", "w-b", "w-wait", "w-done", "z-stop"}; req(sw.Active && sw.Title == "HUD" && sw.Goal == "fast" && sw.RecentBoardSeq == 2 && len(sw.Workers) == len(wantW) && sw.WorkingCount == 2 && sw.WaitingCount == 2 && sw.DoneCount == 1, "swarm")
	for i, w := range wantW { req(sw.Workers[i].Name == w, "sort") }; dDir := core.SwarmDir("conv-dead"); _ = os.MkdirAll(dDir, 0o700); _ = os.WriteFile(filepath.Join(dDir, "members.json"), []byte(`{"members":{"a":{"desired_state":"killed"}}}`), 0o600); req(!ReadSwarmSummary("conv-dead").Active, "dead-sw")
	req(CollectCustomizationCounts(filepath.Join(t.TempDir(), "nope")) == (core.CustomizationCounts{}), "enoent")
	proj := t.TempDir(); _ = os.MkdirAll(filepath.Join(proj, ".agents", "rules"), 0o700); _ = os.MkdirAll(filepath.Join(proj, ".agents", "skills", "s1"), 0o700); _ = os.WriteFile(filepath.Join(proj, "AGENTS.md"), []byte("#\n"), 0o600); _ = os.WriteFile(filepath.Join(proj, ".agents", "rules", "r.md"), []byte("#\n"), 0o600); _ = os.WriteFile(filepath.Join(proj, ".agents", "skills", "s1", "SKILL.md"), []byte("#\n"), 0o600); _ = os.WriteFile(filepath.Join(proj, ".agents", "mcp_config.json"), []byte(`{"mcpServers":{"a":{},"b":{}}}`), 0o600)
	_ = os.MkdirAll(filepath.Join(gc, "plugins", "hud"), 0o700); _ = os.WriteFile(filepath.Join(gc, "plugins", "hud", "plugin.json"), []byte(`{}`), 0o600); _ = os.WriteFile(filepath.Join(gc, "plugins", "hud", "hooks.json"), []byte(`{"h":{"enabled":true}}`), 0o600)
	ec := CollectCustomizationCounts(proj); req(ec.Rules == 2 && ec.Skills == 1 && ec.Plugins == 1 && ec.Hooks == 1 && ec.MCPServers == 2, "env")
	if os.Geteuid() != 0 { lp := t.TempDir(); la := filepath.Join(lp, ".agents"); _ = os.MkdirAll(filepath.Join(la, "rules"), 0o700); _ = os.WriteFile(filepath.Join(lp, "AGENTS.md"), []byte("#\n"), 0o600); _ = os.Chmod(la, 0o000); defer os.Chmod(la, 0o700); req(CollectCustomizationCounts(lp).Rules >= 1, "eperm") }
	cSnap := "conv-snap-1"; exp := time.Now().UTC().Add(30 * time.Second); _ = core.WriteJSONCompactAtomic(core.SessionStatePath(cSnap), core.SessionUIState{ConversationID: cSnap, ActivePreset: core.PresetCompact, ActiveTheme: "grok-neon", OpenDrawer: core.DrawerGit, ToastMessage: "ok", ToastExpiresAt: &exp, UpdatedAt: time.Now().UTC()})
	_ = core.WriteJSONCompactAtomic(core.ClipboardCachePath(), core.ClipboardMedia{HasImage: true, Width: 3024, Height: 1964}); _ = core.WriteJSONCompactAtomic(core.StagedManifestPath(cSnap), map[string]any{"items": []core.StagedMediaItem{{ID: "s1", Name: "ui.png"}}}); _ = core.AppendJSONL(core.CheckpointsLogPath(cSnap), core.CheckpointEntry{Turn: 1, CommitSHA: "deadbeef1234"}); _ = core.WriteJSONCompactAtomic(core.StashesIndexPath(), []core.StashEntry{{ID: "st1"}})
	stSnap := &core.StatusLineData{SessionID: "sess-1", ConversationID: cSnap, TerminalWidth: 132, Workspace: &core.StatusLineWorkspace{ProjectDir: proj, CurrentDir: proj}, VCS: &core.StatusLineVCS{Type: "citc", Branch: "cl", Dirty: true}}
	sn, err := CollectSnapshot(context.Background(), stSnap, core.DefaultConfig()); _ = core.WriteJSONCompactAtomic(core.SessionStatePath(cSnap), core.SessionUIState{ConversationID: cSnap, OpenDrawer: core.DrawerNone, UpdatedAt: time.Now().UTC()})
	cOpt := core.DefaultConfig(); cOpt.Display.ShowClipboard = true; snC, _ := CollectSnapshot(context.Background(), stSnap, cOpt); ld, lerr := LoadCachedSnapshot(""); nSn, nErr := CollectSnapshot(nil, nil, core.DefaultConfig())
	req(err == nil && sn.Config.Preset == core.PresetCompact && sn.Config.Theme == "grok-neon" && sn.Clipboard == nil && len(sn.StagedMedia) == 1 && len(sn.Checkpoints) == 1 && len(sn.Stashes) == 1 && sn.Git.VCSType == "citc" && snC.Clipboard != nil && snC.Clipboard.Width == 3024 && lerr == nil && ld.ConversationID == cSnap && nErr == nil && nSn != nil, "snap")
	upDir := filepath.Join(core.BrainDir("conv-med"), ".user_uploaded"); _ = os.MkdirAll(upDir, 0o700); mkPNG := func(p string, w, h int, mt time.Time) { img := image.NewRGBA(image.Rect(0, 0, w, h)); img.SetRGBA(0, 0, color.RGBA{R: 50, A: 255}); var b bytes.Buffer; _ = png.Encode(&b, img); _ = os.WriteFile(p, b.Bytes(), 0o600); _ = os.Chtimes(p, mt, mt) }
	p1, p2 := filepath.Join(upDir, "1.png"), filepath.Join(upDir, "2.png"); mkPNG(p1, 320, 180, time.Now().Add(-2*time.Minute)); mkPNG(p2, 800, 600, time.Now().Add(-time.Minute)); _ = os.WriteFile(filepath.Join(upDir, "n.txt"), []byte("x"), 0o600)
	bm := BuildSessionMedia("conv-med", []core.MediaRef{{URI: "file://" + p1}, {URI: "file://" + filepath.Join(upDir, "del.png")}}); req(len(bm) == 2 && bm[0].Width == 320 && bm[1].Width == 800 && bm[0].EstTokens > 0, "media")
	_ = core.WriteJSONCompactAtomic(core.LatestSessionPointerPath(), core.LatestSessionPointer{ConversationID: "conv-sw", SessionID: "conv-sw"}); t.Setenv("AGY_HUD_WRAP_ID", "win-1")
	fSn, _ := CollectSnapshot(context.Background(), &core.StatusLineData{CWD: t.TempDir()}, core.DefaultConfig()); var lpPtr, wpPtr core.LatestSessionPointer; _ = core.ReadJSONSafe(core.LatestSessionPointerPath(), &lpPtr); _ = core.ReadJSONSafe(core.WrapSessionPointerPath("win-1"), &wpPtr)
	req(fSn.ConversationID == "pending-win-1" && !fSn.Swarm.Active && lpPtr.ConversationID == "conv-sw" && wpPtr.ConversationID == "pending-win-1", "iso")
	pid := "pending-win-1"; _ = core.WriteJSONCompactAtomic(core.SessionStatePath(pid), core.SessionUIState{ConversationID: pid, ActivePreset: core.PresetFull, ActiveTheme: "catppuccin", ActiveLanguage: "ja", UpdatedAt: time.Now().UTC()})
	pDir := core.StagedMediaDir(pid); _ = os.MkdirAll(pDir, 0o700); pf := filepath.Join(pDir, "a.png"); _ = os.WriteFile(pf, []byte("png"), 0o600); _ = core.WriteJSONAtomic(core.StagedManifestPath(pid), []core.StagedMediaItem{{ID: "i1", Name: "a.png", Path: pf, URI: "file://" + pf}})
	aSn, _ := CollectSnapshot(context.Background(), &core.StatusLineData{ConversationID: "conv-mig", AgentState: core.AgentStateWorking, CWD: t.TempDir()}, core.DefaultConfig()); _, pStgE := os.Stat(core.StagedManifestPath(pid))
	iSn, _ := CollectSnapshot(context.Background(), &core.StatusLineData{ConversationID: "conv-mig", AgentState: core.AgentStateIdle, CWD: t.TempDir()}, core.DefaultConfig()); _, pStgE2 := os.Stat(core.StagedManifestPath(pid))
	req(aSn.Config.Preset == core.PresetFull && aSn.Config.Theme == "catppuccin" && aSn.Config.Language == "ja" && pStgE == nil && len(iSn.StagedMedia) == 1 && os.IsNotExist(pStgE2), "migrate")
}
func BenchmarkTranscriptTailer(b *testing.B) {
	setupHermeticEnv(b); conv := "bench-transcript"; tPath := core.TranscriptPath(conv); _ = os.MkdirAll(filepath.Dir(tPath), 0o700); var sb strings.Builder; base := time.Date(2026, 12, 4, 3, 0, 0, 0, time.UTC)
	for i := 0; i < 60; i++ { ts := base.Add(time.Duration(i) * time.Second).Format(time.RFC3339); fmt.Fprintf(&sb, `{"step_index":%d,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":%q,"input_tokens":%d,"cache_read_tokens":20000,"output_tokens":350,"tool_calls":[{"name":"read_file","args":{"Path":"/repo/file_%d.go"}}]}`+"\n", i*2, ts, 2000+i*400, i); fmt.Fprintf(&sb, `{"step_index":%d,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":%q,"content":"ok"}`+"\n", i*2+1, ts) }
	_ = os.WriteFile(tPath, []byte(sb.String()), 0o600); used := 42.0; st := &core.StatusLineData{ConversationID: conv, TranscriptPath: tPath, ContextWindow: &core.StatusLineContext{ContextWindowSize: 200000, UsedPercentage: &used}}; cfg := core.DefaultConfig()
	if _, err := TailTranscript(conv, tPath, st, cfg); err != nil { b.Fatal(err) }; b.ReportAllocs(); b.ResetTimer(); for i := 0; i < b.N; i++ { _, _ = TailTranscript(conv, tPath, st, cfg) }
}
func BenchmarkCollectSnapshot(b *testing.B) {
	setupHermeticEnv(b); conv, proj := "bench-snapshot", b.TempDir(); tPath := core.TranscriptPath(conv); _ = os.MkdirAll(filepath.Dir(tPath), 0o700); _ = os.WriteFile(tPath, []byte(`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-04T03:00:00Z","content":"hello"}`+"\n"), 0o600)
	_ = core.WriteJSONCompactAtomic(core.SessionStatePath(conv), core.SessionUIState{ConversationID: conv, ActivePreset: core.PresetStandard, UpdatedAt: time.Now().UTC()})
	st := &core.StatusLineData{SessionID: conv, ConversationID: conv, TranscriptPath: tPath, TerminalWidth: 140, Workspace: &core.StatusLineWorkspace{ProjectDir: proj, CurrentDir: proj}, VCS: &core.StatusLineVCS{Type: "git", Branch: "main"}}; cfg := core.DefaultConfig()
	if _, err := CollectSnapshot(context.Background(), st, cfg); err != nil { b.Fatal(err) }; b.ReportAllocs(); b.ResetTimer(); for i := 0; i < b.N; i++ { _, _ = CollectSnapshot(context.Background(), st, cfg) }
}
func BenchmarkTranscriptTailerIncrementalAppend(b *testing.B) {
	setupHermeticEnv(b); conv := "bench-transcript-append"; tPath := core.TranscriptPath(conv); _ = os.MkdirAll(filepath.Dir(tPath), 0o700); _ = os.WriteFile(tPath, []byte(`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-04T03:00:00Z","content":"hello"}`+"\n"), 0o600)
	cfg := core.DefaultConfig(); _, _ = TailTranscript(conv, tPath, nil, cfg); f, err := os.OpenFile(tPath, os.O_WRONLY|os.O_APPEND, 0o600); if err != nil { b.Fatal(err) }; defer f.Close(); line := []byte(`{"step_index":1,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":"2026-12-04T03:00:05Z","content":"incremental delta"}` + "\n")
	b.ReportAllocs(); b.ResetTimer(); for i := 0; i < b.N; i++ { _, _ = f.Write(line); _, _ = TailTranscript(conv, tPath, nil, cfg) }
}
