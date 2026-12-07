package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

func setupHermeticEnv(t testing.TB) (pluginData, appData, geminiCfg string) {
	t.Helper()
	pluginData = t.TempDir()
	appData = t.TempDir()
	geminiCfg = t.TempDir()

	t.Setenv("AGY_HUD_DATA_DIR", "")
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("PLUGIN_DATA", pluginData)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", appData)
	t.Setenv("AGY_GEMINI_CONFIG_DIR", geminiCfg)
	t.Setenv("AGY_CLI_AUTO_COMPACT_OVERRIDE", "")
	t.Setenv("ANTIGRAVITY_LS_ADDRESS", "localhost:59999")
	return pluginData, appData, geminiCfg
}

func TestTranscriptTailerIncrementalAndPartialLines(t *testing.T) {
	setupHermeticEnv(t)

	convID := "conv-tail-test"
	tPath := core.TranscriptPath(convID)
	if err := os.MkdirAll(filepath.Dir(tPath), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	t0 := time.Now().UTC().Add(-90 * time.Second).Truncate(time.Second)
	t1 := t0.Add(2 * time.Second)
	t2 := t0.Add(5 * time.Second)
	t3 := t0.Add(8 * time.Second)

	initialLines := []string{
		fmt.Sprintf(`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":%q,"content":"<USER_REQUEST>\nBuild HUD telemetry\n</USER_REQUEST>","media":[{"mime_type":"image/png","uri":"file:///tmp/mockup.png"}]}`, t0.Format(time.RFC3339)),
		fmt.Sprintf(`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":%q,"model":"gemini-4-carbon-medium","input_tokens":18000,"cache_read_tokens":2000,"output_tokens":600,"tool_calls":[{"name":"read_file","args":{"Path":"\"/repo/internal/core/models.go\"","StartLine":"42"}},{"name":"run_command","args":{"CommandLine":"\"npm run dev -- --port 5173\"","IsDaemon":"true","toolSummary":"\"Start Vite dev server\""}},{"name":"update_steps","args":{"steps":"[{\"title\":\"Parse transcript\",\"status\":\"done\"},{\"title\":\"Enrich git\",\"status\":\"in_progress\"},{\"title\":\"Write tests\",\"status\":\"pending\"}]"}}]}`, t1.Format(time.RFC3339)),
		fmt.Sprintf(`{"step_index":2,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":%q,"content":"package core\n..."}`, t2.Format(time.RFC3339)),
		fmt.Sprintf(`{"step_index":3,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":%q,"content":"Command exited with code 1.\nError: EADDRINUSE"}`, t2.Format(time.RFC3339)),
		fmt.Sprintf(`{"step_index":4,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":%q,"content":"OK"}`, t2.Format(time.RFC3339)),
		// Step 5 starts a new tool call that has NOT received its GENERIC result yet (so it's in ActiveTools!)
		fmt.Sprintf(`{"step_index":5,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":%q,"model":"gemini-4-carbon-medium","input_tokens":12000,"cache_read_tokens":20000,"output_tokens":900,"tool_calls":[{"name":"edit_file","args":{"Path":"/repo/internal/telemetry/transcript.go"}}]}`, t3.Format(time.RFC3339)),
	}

	rawInitial := strings.Join(initialLines, "\n") + "\n"
	if err := os.WriteFile(tPath, []byte(rawInitial), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Also drop a background task log exposing :3000 and excluded LS port :59999.
	tasksDir := filepath.Join(core.BrainDir(convID), ".system_generated", "tasks")
	if err := os.MkdirAll(tasksDir, 0o700); err != nil {
		t.Fatalf("MkdirAll tasks: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tasksDir, "task-web.log"), []byte("pid=4321\nListening on http://localhost:3000 and internal http://localhost:59999\n"), 0o600); err != nil {
		t.Fatalf("WriteFile task log: %v", err)
	}

	usedPct := 32.0
	status := &core.StatusLineData{
		ConversationID: convID,
		TranscriptPath: tPath,
		AgentState:     core.AgentStateToolUse,
		ContextWindow: &core.StatusLineContext{
			ContextWindowSize: 100000,
			UsedPercentage:    &usedPct,
		},
	}

	cfg := core.DefaultConfig()
	sum, err := TailTranscript(convID, tPath, status, cfg)
	if err != nil {
		t.Fatalf("TailTranscript cold start failed: %v", err)
	}

	if sum.StepCount != 6 {
		t.Fatalf("StepCount = %d, want 6", sum.StepCount)
	}
	if sum.SessionStart == nil || !sum.SessionStart.Equal(t0) {
		t.Fatalf("SessionStart = %v, want %v", sum.SessionStart, t0)
	}
	if sum.DurationSeconds < 80 {
		t.Fatalf("DurationSeconds = %d, expected >= 80", sum.DurationSeconds)
	}
	if len(sum.ActiveTools) != 1 || sum.ActiveTools[0].Name != "edit_file" || sum.ActiveTools[0].Target != "transcript.go" {
		t.Fatalf("unexpected ActiveTools: %+v", sum.ActiveTools)
	}
	if len(sum.RecentTools) != 3 {
		t.Fatalf("RecentTools len = %d, want 3: %+v", len(sum.RecentTools), sum.RecentTools)
	}
	if sum.RecentTools[0].Target != "models.go" || sum.RecentTools[0].Line != 42 {
		t.Fatalf("expected models.go:42 in RecentTools[0], got %+v", sum.RecentTools[0])
	}
	if sum.ToolCounts["read_file"] != 1 || sum.ToolCounts["run_command"] != 1 || sum.ToolCounts["edit_file"] != 1 {
		t.Fatalf("unexpected ToolCounts: %+v", sum.ToolCounts)
	}
	if sum.ToolErrors["run_command"] != 1 {
		t.Fatalf("expected run_command error count 1, got %+v", sum.ToolErrors)
	}
	if sum.StepsDone != 1 || sum.StepsTotal != 3 {
		t.Fatalf("StepsDone/Total = %d/%d, want 1/3", sum.StepsDone, sum.StepsTotal)
	}
	inProg := CurrentInProgressStep(sum)
	if inProg == nil || inProg.Title != "Enrich git" {
		t.Fatalf("expected CurrentInProgressStep='Enrich git', got %+v", inProg)
	}
	if len(sum.AttachedMediaURIs) != 1 || sum.AttachedMediaURIs[0].URI != "file:///tmp/mockup.png" {
		t.Fatalf("unexpected AttachedMediaURIs: %+v", sum.AttachedMediaURIs)
	}
	if sum.TokPerSec <= 0 {
		t.Fatalf("expected positive TokPerSec, got %f", sum.TokPerSec)
	}
	if len(sum.TurnTokenHistory) != 2 || sum.AvgTurnDelta <= 0 {
		t.Fatalf("unexpected TurnTokenHistory=%v AvgTurnDelta=%d", sum.TurnTokenHistory, sum.AvgTurnDelta)
	}
	if sum.AutoCompactThresholdPct != 80.0 || sum.EstTurnsToCompact <= 0 {
		t.Fatalf("unexpected AutoCompactThresholdPct=%f EstTurnsToCompact=%d", sum.AutoCompactThresholdPct, sum.EstTurnsToCompact)
	}
	if len(sum.TopTokenHogs) == 0 {
		t.Fatalf("expected TopTokenHogs to be populated")
	}

	// Verify ports :3000 and :5173 were detected, while excluded LS port :59999 was ignored.
	portSet := map[int]bool{}
	for _, dp := range sum.DaemonPorts {
		portSet[dp.Port] = true
	}
	if !portSet[3000] || !portSet[5173] || portSet[59999] {
		t.Fatalf("unexpected DaemonPorts: %+v", sum.DaemonPorts)
	}

	// Verify $AGY_CLI_AUTO_COMPACT_OVERRIDE changes threshold and forecast on fast-path hit!
	t.Setenv("AGY_CLI_AUTO_COMPACT_OVERRIDE", "0.70")
	sumFast, err := TailTranscript(convID, tPath, status, cfg)
	if err != nil {
		t.Fatalf("TailTranscript fast-path failed: %v", err)
	}
	if sumFast.AutoCompactThresholdPct != 70.0 {
		t.Fatalf("AutoCompactThresholdPct = %f, want 70.0", sumFast.AutoCompactThresholdPct)
	}

	// Append a PARTIAL trailing line without '\n' — must NOT advance CommittedOffset or corrupt state!
	partial := `{"step_index":6,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":"2026-12-04T04:00:00Z"`
	f, err := os.OpenFile(tPath, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatalf("OpenFile append: %v", err)
	}
	_, _ = f.WriteString(partial)
	_ = f.Close()

	sumPartial, err := TailTranscript(convID, tPath, status, cfg)
	if err != nil {
		t.Fatalf("TailTranscript partial failed: %v", err)
	}
	if sumPartial.StepCount != 6 || len(sumPartial.ActiveTools) != 1 {
		t.Fatalf("partial trailing bytes should be ignored until newline: StepCount=%d ActiveTools=%+v", sumPartial.StepCount, sumPartial.ActiveTools)
	}

	// Complete the partial line with `,"content":"Edited"}\n` -> ActiveTools should now clear to RecentTools!
	f, err = os.OpenFile(tPath, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatalf("OpenFile append #2: %v", err)
	}
	_, _ = f.WriteString(`,"content":"Edited"}` + "\n")
	_ = f.Close()

	sumCompleted, err := TailTranscript(convID, tPath, status, cfg)
	if err != nil {
		t.Fatalf("TailTranscript completed line failed: %v", err)
	}
	if sumCompleted.StepCount != 7 {
		t.Fatalf("StepCount = %d, want 7", sumCompleted.StepCount)
	}
	if len(sumCompleted.ActiveTools) != 0 {
		t.Fatalf("expected ActiveTools to clear after GENERIC completion, got %+v", sumCompleted.ActiveTools)
	}
	if len(sumCompleted.RecentTools) != 4 || sumCompleted.RecentTools[3].Name != "edit_file" {
		t.Fatalf("expected edit_file in RecentTools, got %+v", sumCompleted.RecentTools)
	}
}

func TestTranscriptTailerLargeFileColdStartWindow(t *testing.T) {
	setupHermeticEnv(t)

	convID := "conv-large-cold"
	tPath := core.TranscriptPath(convID)
	if err := os.MkdirAll(filepath.Dir(tPath), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	startTS := time.Date(2026, 12, 4, 1, 15, 0, 0, time.UTC)
	var b strings.Builder
	padding := strings.Repeat("x", 900)

	// Write 420 lines (~440 KiB > 256 KiB coldTailWindowBytes)
	for i := 0; i < 420; i++ {
		ts := startTS.Add(time.Duration(i) * time.Second).Format(time.RFC3339)
		if i == 0 {
			fmt.Fprintf(&b, `{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":%q,"content":"Initial prompt %s"}`+"\n", ts, padding)
		} else if i == 419 {
			fmt.Fprintf(&b, `{"step_index":419,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":%q,"input_tokens":5000,"cache_read_tokens":80000,"output_tokens":400,"tool_calls":[{"name":"update_steps","args":{"steps":[{"title":"Step A","status":"done"},{"title":"Step B","status":"done"}]}}]}`+"\n", ts)
		} else {
			fmt.Fprintf(&b, `{"step_index":%d,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":%q,"content":"%s"}`+"\n", i, ts, padding)
		}
	}

	data := []byte(b.String())
	if len(data) <= coldTailWindowBytes {
		t.Fatalf("expected test transcript > %d bytes, got %d", coldTailWindowBytes, len(data))
	}
	if err := os.WriteFile(tPath, data, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	sum, err := TailTranscript(convID, tPath, nil, core.DefaultConfig())
	if err != nil {
		t.Fatalf("TailTranscript large file failed: %v", err)
	}
	if sum.SessionStart == nil || !sum.SessionStart.Equal(startTS) {
		t.Fatalf("SessionStart from 4KiB head window = %v, want %v", sum.SessionStart, startTS)
	}
	if sum.StepCount != 420 {
		t.Fatalf("StepCount = %d, want 420", sum.StepCount)
	}
	if sum.StepsDone != 2 || sum.StepsTotal != 2 {
		t.Fatalf("StepsDone/Total = %d/%d, want 2/2", sum.StepsDone, sum.StepsTotal)
	}
}

func TestSwarmSummaryReader(t *testing.T) {
	setupHermeticEnv(t)

	convID := "conv-swarm"
	sDir := core.SwarmDir(convID)
	if err := os.MkdirAll(sDir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	roster := `{
	  "title": "Build Antigravity HUD",
	  "members": {
	    "coordinator": {"role": "coordinator", "desired_state": "waiting", "applied_model": "gemini-4-carbon"},
	    "data-engine": {"role": "worker", "desired_state": "working", "applied_model": "gemini-4-carbon", "workspace_mode": "inherit", "last_read_seq": 4},
	    "render-engine": {"role": "worker", "desired_state": "waiting", "applied_model": "gemini-4-carbon", "last_read_seq": 5}
	  }
	}`
	plan := `{
	  "goal": {"title": "Build fast HUD", "line": "Zero-latency passive statusline and interactive dock."},
	  "tasks": {"data-engine": "Telemetry & hooks", "render-engine": "ANSI layout & themes"}
	}`
	board := strings.Join([]string{
		`{"seq":1,"agent":"coordinator","text":"@data-engine implement telemetry","time":"2026-12-04 11:40:00","kind":"brief"}`,
		`{"seq":2,"agent":"coordinator","text":"@render-engine implement renderer","time":"2026-12-04 11:40:01","kind":"brief"}`,
		`{"seq":5,"agent":"render-engine","text":"@coordinator [done] Renderer & tests passing","time":"2026-12-04 11:45:00"}`,
	}, "\n") + "\n"

	_ = os.WriteFile(filepath.Join(sDir, "members.json"), []byte(roster), 0o600)
	_ = os.WriteFile(filepath.Join(sDir, "plan.json"), []byte(plan), 0o600)
	_ = os.WriteFile(filepath.Join(sDir, "board.jsonl"), []byte(board), 0o600)

	sum := ReadSwarmSummary(convID)
	if !sum.Active {
		t.Fatalf("expected SwarmSummary.Active=true")
	}
	if sum.Title != "Build Antigravity HUD" || !strings.Contains(sum.Goal, "Zero-latency") {
		t.Fatalf("unexpected Title=%q Goal=%q", sum.Title, sum.Goal)
	}
	if sum.RecentBoardSeq != 5 || len(sum.RecentMessages) != 3 {
		t.Fatalf("unexpected board seq=%d msgs=%+v", sum.RecentBoardSeq, sum.RecentMessages)
	}
	if sum.WorkingCount != 1 || sum.DoneCount != 1 || sum.WaitingCount != 1 {
		t.Fatalf("unexpected counts: working=%d waiting=%d done=%d (workers=%+v)", sum.WorkingCount, sum.WaitingCount, sum.DoneCount, sum.Workers)
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func TestGitEnrichmentAndWorktreeDetection(t *testing.T) {
	setupHermeticEnv(t)

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	// Test URL normalization variants first.
	urlCases := map[string]string{
		"git@github.com:redpeak5421/antigravity-hud.git":         "https://github.com/redpeak5421/antigravity-hud",
		"ssh://git@gitlab.com:2222/team/sub/project.git":             "https://gitlab.com/team/sub/project",
		"https://oauth2:supersecret@github.com/org/repo.git":         "https://github.com/org/repo",
		"https://gitlab.com/org/repo/":                               "https://gitlab.com/org/repo",
	}
	for raw, want := range urlCases {
		if got := NormalizeGitRemoteURL(raw); got != want {
			t.Fatalf("NormalizeGitRemoteURL(%q) = %q, want %q", raw, got, want)
		}
	}

	bareRemote := filepath.Join(t.TempDir(), "origin.git")
	if err := os.MkdirAll(bareRemote, 0o700); err != nil {
		t.Fatalf("MkdirAll bare: %v", err)
	}
	runGit(t, bareRemote, "init", "--bare", "-b", "main")

	repoDir := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repoDir, 0o700); err != nil {
		t.Fatalf("MkdirAll repo: %v", err)
	}
	runGit(t, repoDir, "init", "-b", "main")
	runGit(t, repoDir, "remote", "add", "origin", bareRemote)

	fileA := filepath.Join(repoDir, "alpha.txt")
	_ = os.WriteFile(fileA, []byte("line1\nline2\nline3\n"), 0o600)
	runGit(t, repoDir, "add", "alpha.txt")
	runGit(t, repoDir, "commit", "-m", "initial")
	runGit(t, repoDir, "push", "-u", "origin", "main")

	// Create 1 ahead commit
	_ = os.WriteFile(fileA, []byte("line1\nline2\nline3\nline4\n"), 0o600)
	runGit(t, repoDir, "commit", "-am", "ahead-1")

	// Create 1 stash entry while keeping working tree dirty afterwards
	_ = os.WriteFile(fileA, []byte("stashed-change\n"), 0o600)
	runGit(t, repoDir, "stash", "push", "-m", "wip-stash")

	// Add working tree modifications (+2 / -1) + 1 untracked file, and set GitHub SSH push/fetch URL on upstream or second remote
	runGit(t, repoDir, "remote", "set-url", "origin", "git@github.com:redpeak5421/antigravity-hud.git")
	_ = os.WriteFile(fileA, []byte("line1\nline2-mod\nline3\nline4\nline5-added\n"), 0o600)
	_ = os.WriteFile(filepath.Join(repoDir, "untracked.go"), []byte("package main\n"), 0o600)

	cfg := core.DefaultConfig()
	cfg.Git.ShowStash = true
	status := &core.StatusLineData{
		VCS: &core.StatusLineVCS{
			Type:   "git",
			Branch: "main",
			Dirty:  true,
		},
	}

	gs := CollectGitSummary(context.Background(), repoDir, status, cfg)
	if !gs.Available || gs.Branch != "main" || !gs.Dirty {
		t.Fatalf("unexpected GitSummary base: %+v", gs)
	}
	if gs.Ahead != 1 || gs.Behind != 0 {
		t.Fatalf("Ahead/Behind = +%d/-%d, want +1/-0", gs.Ahead, gs.Behind)
	}
	if gs.AddedLines != 2 || gs.DeletedLines != 1 {
		t.Fatalf("Added/Deleted = +%d/-%d, want +2/-1", gs.AddedLines, gs.DeletedLines)
	}
	if gs.ChangedFiles != 1 || gs.UntrackedFiles != 1 {
		t.Fatalf("Changed/Untracked = %d/%d, want 1/1", gs.ChangedFiles, gs.UntrackedFiles)
	}
	if gs.StashCount != 1 {
		t.Fatalf("StashCount = %d, want 1", gs.StashCount)
	}
	if gs.IsWorktree {
		t.Fatalf("expected main repo IsWorktree=false")
	}
	if gs.RemoteURL != "https://github.com/redpeak5421/antigravity-hud" {
		t.Fatalf("RemoteURL = %q", gs.RemoteURL)
	}

	// Create a linked git worktree where `.git` is a file (`gitdir: ...`)!
	wtDir := filepath.Join(t.TempDir(), "wt-feature")
	runGit(t, repoDir, "worktree", "add", wtDir, "-b", "feat/worktree")

	wtSummary := CollectGitSummary(context.Background(), wtDir, nil, cfg)
	if !wtSummary.Available || !wtSummary.IsWorktree || wtSummary.Branch != "feat/worktree" {
		t.Fatalf("expected linked worktree detection, got: %+v", wtSummary)
	}
	if wtSummary.RemoteURL != "https://github.com/redpeak5421/antigravity-hud" {
		t.Fatalf("worktree RemoteURL from commondir = %q", wtSummary.RemoteURL)
	}
}

func TestCustomizationCountsAndCollectSnapshot(t *testing.T) {
	_, _, geminiCfg := setupHermeticEnv(t)

	projDir := t.TempDir()
	// Populate workspace .agents/
	_ = os.MkdirAll(filepath.Join(projDir, ".agents", "rules"), 0o700)
	_ = os.MkdirAll(filepath.Join(projDir, ".agents", "skills", "my-skill"), 0o700)
	_ = os.WriteFile(filepath.Join(projDir, "AGENTS.md"), []byte("# Workspace rule\n"), 0o600)
	_ = os.WriteFile(filepath.Join(projDir, ".agents", "rules", "coding.md"), []byte("# Rule\n"), 0o600)
	_ = os.WriteFile(filepath.Join(projDir, ".agents", "skills", "my-skill", "SKILL.md"), []byte("# Skill\n"), 0o600)
	_ = os.WriteFile(filepath.Join(projDir, ".agents", "mcp_config.json"), []byte(`{"mcpServers":{"local-db":{},"search":{}}}`), 0o600)

	// Populate global ~/.gemini/config/
	_ = os.MkdirAll(filepath.Join(geminiCfg, "plugins", "antigravity-hud"), 0o700)
	_ = os.WriteFile(filepath.Join(geminiCfg, "plugins", "antigravity-hud", "plugin.json"), []byte(`{"name":"antigravity-hud"}`), 0o600)
	_ = os.WriteFile(filepath.Join(geminiCfg, "plugins", "antigravity-hud", "hooks.json"), []byte(`{"antigravity-hud":{"enabled":true}}`), 0o600)

	counts := CollectCustomizationCounts(projDir)
	if counts.Rules != 2 || counts.Skills != 1 || counts.Plugins != 1 || counts.Hooks != 1 || counts.MCPServers != 2 {
		t.Fatalf("unexpected CustomizationCounts: %+v", counts)
	}

	// Prepare UI state, clipboard, staged media, checkpoints, and stashes for CollectSnapshot.
	convID := "conv-snap-1"
	toastExp := time.Now().UTC().Add(30 * time.Second)
	_ = core.WriteJSONCompactAtomic(core.SessionStatePath(convID), core.SessionUIState{
		ConversationID: convID,
		ActivePreset:   core.PresetCompact,
		ActiveTheme:    "grok-neon",
		OpenDrawer:     core.DrawerGit,
		ToastMessage:   "Copied path",
		ToastExpiresAt: &toastExp,
		UpdatedAt:      time.Now().UTC(),
	})
	_ = core.WriteJSONCompactAtomic(core.ClipboardCachePath(), core.ClipboardMedia{
		HasImage:  true,
		Mime:      "image/png",
		Width:     3024,
		Height:    1964,
		Bytes:     4194304,
		EstTokens: 1540,
	})
	_ = core.WriteJSONCompactAtomic(core.StagedManifestPath(convID), map[string]any{
		"items": []core.StagedMediaItem{
			{ID: "stg-1", Index: 1, Name: "ui.png", Path: "/tmp/ui.png", Mime: "image/png", Bytes: 120000},
		},
	})
	_ = core.AppendJSONL(core.CheckpointsLogPath(convID), core.CheckpointEntry{
		Turn:      1,
		CommitSHA: "deadbeef1234",
		Timestamp: time.Now().UTC(),
	})
	_ = core.WriteJSONCompactAtomic(core.StashesIndexPath(), []core.StashEntry{
		{ID: "stash-1", Text: "Saved draft prompt", CreatedAt: time.Now().UTC()},
	})

	status := &core.StatusLineData{
		SessionID:      "sess-1",
		ConversationID: convID,
		TerminalWidth:  132,
		Workspace: &core.StatusLineWorkspace{
			ProjectDir: projDir,
			CurrentDir: projDir,
		},
		VCS: &core.StatusLineVCS{
			Type:   "citc",
			Branch: "my-citc-client",
			Dirty:  true,
		},
	}

	snap, err := CollectSnapshot(context.Background(), status, core.DefaultConfig())
	if err != nil || snap == nil {
		t.Fatalf("CollectSnapshot failed: snap=%+v err=%v", snap, err)
	}
	if snap.Config.Preset != core.PresetCompact || snap.Config.Theme != "grok-neon" {
		t.Fatalf("SessionUIState preset/theme did not merge into Config: preset=%q theme=%q", snap.Config.Preset, snap.Config.Theme)
	}
	if snap.UI.OpenDrawer != core.DrawerGit || snap.UI.ToastMessage != "Copied path" {
		t.Fatalf("unexpected UI state: %+v", snap.UI)
	}
	// By default ShowClipboard == false, so unpasted clipboard.json MUST be ignored completely!
	if snap.Clipboard != nil {
		t.Fatalf("expected Clipboard == nil when ShowClipboard == false, got %+v", snap.Clipboard)
	}
	if len(snap.StagedMedia) != 1 || snap.StagedMedia[0].Name != "ui.png" {
		t.Fatalf("unexpected StagedMedia: %+v", snap.StagedMedia)
	}
	if len(snap.Checkpoints) != 1 || snap.Checkpoints[0].CommitSHA != "deadbeef1234" {
		t.Fatalf("unexpected Checkpoints: %+v", snap.Checkpoints)
	}
	if len(snap.Stashes) != 1 || snap.Stashes[0].ID != "stash-1" {
		t.Fatalf("unexpected Stashes: %+v", snap.Stashes)
	}
	if !snap.Git.Available || snap.Git.VCSType != "citc" || snap.Git.Branch != "my-citc-client" {
		t.Fatalf("unexpected CitC passthrough GitSummary: %+v", snap.Git)
	}

	// Verify opting into ShowClipboard=true (without UI preset override resetting it) loads clipboard.json!
	_ = core.WriteJSONCompactAtomic(core.SessionStatePath(convID), core.SessionUIState{
		ConversationID: convID,
		OpenDrawer:     core.DrawerNone,
		UpdatedAt:      time.Now().UTC(),
	})
	optClipCfg := core.DefaultConfig()
	optClipCfg.Display.ShowClipboard = true
	snapClip, err := CollectSnapshot(context.Background(), status, optClipCfg)
	if err != nil || snapClip == nil || snapClip.Clipboard == nil || !snapClip.Clipboard.HasImage || snapClip.Clipboard.Width != 3024 {
		t.Fatalf("expected opt-in Clipboard loaded when ShowClipboard == true, got %+v (err=%v)", snapClip, err)
	}

	// Verify SnapshotCachePath and LatestSessionPointerPath were persisted cleanly.
	loaded, err := LoadCachedSnapshot("")
	if err != nil || loaded.ConversationID != convID {
		t.Fatalf("LoadCachedSnapshot via LatestSessionPointer failed: loaded=%+v err=%v", loaded, err)
	}

	// Nil status must never panic!
	nilSnap, err := CollectSnapshot(nil, nil, core.DefaultConfig())
	if err != nil || nilSnap == nil {
		t.Fatalf("CollectSnapshot(nil, nil) failed: %v", err)
	}
}

func TestUserUploadedMediaDeduplicationDeletedOmissionAndWrapPointer(t *testing.T) {
	setupHermeticEnv(t)

	convID := "conv-pasted-media"
	uploadedDir := filepath.Join(core.BrainDir(convID), ".user_uploaded")
	if err := os.MkdirAll(uploadedDir, 0o700); err != nil {
		t.Fatal(err)
	}

	writeTestPNG := func(path string, w, h int, mod time.Time) {
		t.Helper()
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		img.SetRGBA(0, 0, color.RGBA{R: 50, G: 150, B: 250, A: 255})
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(path, mod, mod)
	}

	tOld := time.Now().UTC().Add(-2 * time.Minute).Truncate(time.Second)
	tNew := time.Now().UTC().Add(-1 * time.Minute).Truncate(time.Second)
	firstPath := filepath.Join(uploadedDir, "uploaded_media_1.png")
	secondPath := filepath.Join(uploadedDir, "uploaded_media_2.png")
	writeTestPNG(firstPath, 320, 180, tOld)
	writeTestPNG(secondPath, 800, 600, tNew)
	// Non-media file inside .user_uploaded should be ignored.
	_ = os.WriteFile(filepath.Join(uploadedDir, "notes.txt"), []byte("ignore me"), 0o600)

	deletedBrainPath := filepath.Join(uploadedDir, "uploaded_media_deleted.png")
	tPath := core.TranscriptPath(convID)
	_ = os.MkdirAll(filepath.Dir(tPath), 0o700)
	transcriptLines := strings.Join([]string{
		// Duplicate reference to existing uploaded_media_1.png (must deduplicate!)
		fmt.Sprintf(`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-04T08:00:00Z","media":[{"mime_type":"image/png","uri":"file://%s"}]}`, firstPath),
		// Reference to deleted image inside BrainDir(convID) (must be omitted immediately!)
		fmt.Sprintf(`{"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-04T08:01:00Z","media":[{"mime_type":"image/png","uri":"file://%s"}]}`, deletedBrainPath),
	}, "\n") + "\n"
	if err := os.WriteFile(tPath, []byte(transcriptLines), 0o600); err != nil {
		t.Fatal(err)
	}

	// Stage a pre-submission image so CollectSnapshot exposes pre-send staged media
	// while omitting post-submission .user_uploaded/ and transcript.jsonl attachments.
	_ = core.WriteJSONCompactAtomic(core.StagedManifestPath(convID), []core.StagedMediaItem{
		{ID: "stg-pre-1", Index: 1, Name: "pre-send.png", Path: firstPath, Mime: "image/png", Width: 320, Height: 180, Bytes: 1234},
	})

	t.Setenv("AGY_HUD_WRAP_ID", "agy-hud-win-99")
	status := &core.StatusLineData{
		SessionID:      convID,
		ConversationID: convID,
		TranscriptPath: tPath,
		CWD:            t.TempDir(),
	}

	snap, err := CollectSnapshot(context.Background(), status, core.DefaultConfig())
	if err != nil || snap == nil {
		t.Fatalf("CollectSnapshot failed: %v", err)
	}
	if len(snap.SessionMedia) != 0 {
		t.Fatalf("CollectSnapshot must NOT populate post-submission SessionMedia, got %d: %+v", len(snap.SessionMedia), snap.SessionMedia)
	}
	if len(snap.StagedMedia) != 1 || snap.StagedMedia[0].ID != "stg-pre-1" {
		t.Fatalf("CollectSnapshot must preserve pre-submission StagedMedia, got: %+v", snap.StagedMedia)
	}

	// Low-level BuildSessionMedia helper stays intact for direct callers.
	builtMedia := BuildSessionMedia(convID, snap.Transcript.AttachedMediaURIs)
	if len(builtMedia) != 2 {
		t.Fatalf("BuildSessionMedia len = %d, want 2 (oldest-first pasted, deduplicated, deleted omitted): %+v", len(builtMedia), builtMedia)
	}
	if builtMedia[0].ID != "up-uploaded_media_1.png" || builtMedia[0].Width != 320 || builtMedia[0].Height != 180 || builtMedia[0].Source != "pasted" || builtMedia[0].EstTokens <= 0 {
		t.Fatalf("unexpected builtMedia[0]: %+v", builtMedia[0])
	}
	if builtMedia[1].ID != "up-uploaded_media_2.png" || builtMedia[1].Width != 800 || builtMedia[1].Height != 600 {
		t.Fatalf("unexpected builtMedia[1]: %+v", builtMedia[1])
	}

	// Verify AGY_HUD_WRAP_ID persisted per-window wrap pointer atomically!
	var wrapPtr core.LatestSessionPointer
	if err := core.ReadJSONSafe(core.WrapSessionPointerPath("agy-hud-win-99"), &wrapPtr); err != nil {
		t.Fatalf("expected WrapSessionPointerPath written: %v", err)
	}
	if wrapPtr.ConversationID != convID {
		t.Fatalf("wrapPtr.ConversationID = %q, want %q", wrapPtr.ConversationID, convID)
	}
}

func TestUnstartedSessionDoesNotLeakForeignLatestOrSwarm(t *testing.T) {
	setupHermeticEnv(t)
	t.Setenv("ANTIGRAVITY_CONVERSATION_ID", "")

	// Seed a foreign active conversation with an active swarm + uploaded image in LatestSessionPointerPath.
	foreignConv := "foreign-active-swarm-conv"
	sDir := core.SwarmDir(foreignConv)
	if err := os.MkdirAll(sDir, 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(sDir, "members.json"), []byte(`{
		"title": "Foreign Swarm",
		"members": {
			"coordinator": {"role": "coordinator", "desired_state": "waiting"},
			"worker-1": {"role": "worker", "desired_state": "working"}
		}
	}`), 0o600)
	_ = core.WriteJSONCompactAtomic(core.LatestSessionPointerPath(), core.LatestSessionPointer{
		ConversationID: foreignConv,
		SessionID:      foreignConv,
		UpdatedAt:      time.Now().UTC(),
	})

	// Brand-new unstarted agy window with AGY_HUD_WRAP_ID set: 0% (0/1M), empty IDs and TranscriptPath.
	zeroPct := 0.0
	freshStatus := &core.StatusLineData{
		CWD:        t.TempDir(),
		AgentState: core.AgentStateIdle,
		ContextWindow: &core.StatusLineContext{
			ContextWindowSize: 1000000,
			UsedPercentage:    &zeroPct,
		},
	}

	t.Setenv("AGY_HUD_WRAP_ID", "win-fresh-1")
	snapWrap, err := CollectSnapshot(context.Background(), freshStatus, core.DefaultConfig())
	if err != nil || snapWrap == nil {
		t.Fatalf("CollectSnapshot fresh wrap failed: %v", err)
	}
	if snapWrap.ConversationID != "pending-win-fresh-1" || snapWrap.SessionID != "pending-win-fresh-1" {
		t.Fatalf("expected pending-win-fresh-1, got conv=%q sess=%q", snapWrap.ConversationID, snapWrap.SessionID)
	}
	if snapWrap.Swarm.Active || len(snapWrap.Swarm.Workers) != 0 {
		t.Fatalf("unstarted session leaked foreign swarm: %+v", snapWrap.Swarm)
	}
	if len(snapWrap.SessionMedia) != 0 {
		t.Fatalf("expected empty SessionMedia, got %+v", snapWrap.SessionMedia)
	}

	// Verify SnapshotCachePath & WrapSessionPointerPath were written for pending-win-fresh-1,
	// while global LatestSessionPointerPath was NOT overwritten!
	if _, err := os.Stat(core.SnapshotCachePath("pending-win-fresh-1")); err != nil {
		t.Fatalf("expected SnapshotCachePath for ephemeral wrap session: %v", err)
	}
	var wrapPtr core.LatestSessionPointer
	if err := core.ReadJSONSafe(core.WrapSessionPointerPath("win-fresh-1"), &wrapPtr); err != nil || wrapPtr.ConversationID != "pending-win-fresh-1" {
		t.Fatalf("expected WrapSessionPointerPath -> pending-win-fresh-1, got %+v (err=%v)", wrapPtr, err)
	}
	var latestPtr core.LatestSessionPointer
	if err := core.ReadJSONSafe(core.LatestSessionPointerPath(), &latestPtr); err != nil || latestPtr.ConversationID != foreignConv {
		t.Fatalf("LatestSessionPointerPath must stay %q (never overwritten by ephemeral session), got %+v (err=%v)", foreignConv, latestPtr, err)
	}

	// Without AGY_HUD_WRAP_ID, brand-new unstarted session resolves to "default" and also never leaks.
	t.Setenv("AGY_HUD_WRAP_ID", "")
	snapDef, err := CollectSnapshot(context.Background(), freshStatus, core.DefaultConfig())
	if err != nil || snapDef == nil {
		t.Fatalf("CollectSnapshot fresh default failed: %v", err)
	}
	if snapDef.ConversationID != "default" || snapDef.Swarm.Active || len(snapDef.Swarm.Workers) != 0 {
		t.Fatalf("unexpected default unstarted snapshot: conv=%q swarm=%+v", snapDef.ConversationID, snapDef.Swarm)
	}
	if err := core.ReadJSONSafe(core.LatestSessionPointerPath(), &latestPtr); err != nil || latestPtr.ConversationID != foreignConv {
		t.Fatalf("LatestSessionPointerPath was overwritten by default session: %+v", latestPtr)
	}

	// TranscriptPath extraction fallback when ConversationID and SessionID are empty.
	tpStatus := &core.StatusLineData{
		TranscriptPath: filepath.Join(core.BrainDir("conv-from-transcript"), ".system_generated", "logs", "transcript.jsonl"),
	}
	gotConv, gotSess := resolveConversationAndSessionID(tpStatus)
	if gotConv != "conv-from-transcript" || gotSess != "conv-from-transcript" {
		t.Fatalf("TranscriptPath extraction failed: conv=%q sess=%q", gotConv, gotSess)
	}

	// ANTIGRAVITY_CONVERSATION_ID fallback when status fields are empty.
	t.Setenv("ANTIGRAVITY_CONVERSATION_ID", "conv-from-env")
	gotConv, gotSess = resolveConversationAndSessionID(&core.StatusLineData{})
	if gotConv != "conv-from-env" || gotSess != "conv-from-env" {
		t.Fatalf("ANTIGRAVITY_CONVERSATION_ID fallback failed: conv=%q sess=%q", gotConv, gotSess)
	}
}

func TestPendingWrapMigrationTurn0ToTurn1(t *testing.T) {
	setupHermeticEnv(t)
	t.Setenv("AGY_HUD_WRAP_ID", "win-migrate-7")
	t.Setenv("AGY_HUD_LANGUAGE", "")
	t.Setenv("AGY_HUD_LANG", "")

	pendingID := "pending-win-migrate-7"
	realConv := "conv-real-turn1"

	// Seed Turn-0 UI preferences on pending-<wrapID>.
	_ = core.WriteJSONCompactAtomic(core.SessionStatePath(pendingID), core.SessionUIState{
		ConversationID: pendingID,
		ActivePreset:   core.PresetFull,
		ActiveTheme:    "catppuccin",
		ActiveLanguage: "ja",
		UpdatedAt:      time.Now().UTC(),
	})

	// Seed Turn-0 staged media file & manifest on pending-<wrapID>.
	pendingDir := core.StagedMediaDir(pendingID)
	_ = os.MkdirAll(pendingDir, 0o700)
	pendingFile := filepath.Join(pendingDir, "abc12345-shot.png")
	_ = os.WriteFile(pendingFile, []byte("fake-png-bytes"), 0o600)
	_ = core.WriteJSONAtomic(core.StagedManifestPath(pendingID), []core.StagedMediaItem{
		{
			ID:     "img-abc12345",
			Index:  1,
			Name:   "shot.png",
			Path:   pendingFile,
			URI:    "file://" + pendingFile,
			Mime:   "image/png",
			Bytes:  14,
			SHA256: "abc12345",
		},
	})

	// 1. Mid-turn (IsActiveTurn == true): migrates UI preferences & removes pending state,
	//    but leaves pending staged manifest untouched for ConsumeForInvocation!
	activeSnap, err := CollectSnapshot(context.Background(), &core.StatusLineData{
		ConversationID: realConv,
		AgentState:     core.AgentStateWorking,
		CWD:            t.TempDir(),
	}, core.DefaultConfig())
	if err != nil || activeSnap == nil {
		t.Fatalf("CollectSnapshot active turn failed: %v", err)
	}
	if activeSnap.Config.Preset != core.PresetFull || activeSnap.Config.Theme != "catppuccin" || activeSnap.Config.Language != "ja" {
		t.Fatalf("Turn-0 UI preferences did not migrate: preset=%q theme=%q lang=%q",
			activeSnap.Config.Preset, activeSnap.Config.Theme, activeSnap.Config.Language)
	}
	if _, err := os.Stat(core.SessionStatePath(pendingID)); !os.IsNotExist(err) {
		t.Fatalf("expected pending session state removed after migration, err=%v", err)
	}
	if _, err := os.Stat(core.StagedManifestPath(pendingID)); err != nil {
		t.Fatalf("expected pending staged manifest preserved while IsActiveTurn()==true: %v", err)
	}

	// 2. Idle turn (IsActiveTurn == false): migrates pending staged manifest & files into realConv!
	idleSnap, err := CollectSnapshot(context.Background(), &core.StatusLineData{
		ConversationID: realConv,
		AgentState:     core.AgentStateIdle,
		CWD:            t.TempDir(),
	}, core.DefaultConfig())
	if err != nil || idleSnap == nil {
		t.Fatalf("CollectSnapshot idle turn failed: %v", err)
	}
	if len(idleSnap.StagedMedia) != 1 || idleSnap.StagedMedia[0].Name != "shot.png" {
		t.Fatalf("expected migrated staged media in idleSnap, got: %+v", idleSnap.StagedMedia)
	}
	if !strings.HasPrefix(idleSnap.StagedMedia[0].Path, core.StagedMediaDir(realConv)+string(filepath.Separator)) {
		t.Fatalf("expected migrated file inside StagedMediaDir(%s), got %q", realConv, idleSnap.StagedMedia[0].Path)
	}
	if _, err := os.Stat(idleSnap.StagedMedia[0].Path); err != nil {
		t.Fatalf("migrated staged file missing on disk: %v", err)
	}
	if _, err := os.Stat(core.StagedManifestPath(pendingID)); !os.IsNotExist(err) {
		t.Fatalf("expected pending staged manifest removed after idle migration")
	}
}

func TestReadSwarmSummaryEphemeralKilledFilteringAndSortOrder(t *testing.T) {
	setupHermeticEnv(t)

	// 1. Ephemeral IDs always return Active: false.
	for _, eph := range []string{"", "default", "pending-win-42"} {
		if sum := ReadSwarmSummary(eph); sum.Active || len(sum.Workers) != 0 {
			t.Fatalf("ReadSwarmSummary(%q) should be inactive, got %+v", eph, sum)
		}
	}

	// 2. Killed workers are excluded (even if they posted [done]) and active workers are sorted cleanly.
	convMixed := "conv-swarm-killed-filter"
	sDir := core.SwarmDir(convMixed)
	if err := os.MkdirAll(sDir, 0o700); err != nil {
		t.Fatal(err)
	}
	mixedRoster := `{
	  "title": "Filtered Swarm",
	  "members": {
	    "z-stopped":     {"role": "worker", "desired_state": "stopped"},
	    "w-done":        {"role": "worker", "desired_state": "waiting"},
	    "w-working-b":   {"role": "worker", "desired_state": "working"},
	    "w-killed-done": {"role": "worker", "desired_state": "killed"},
	    "coordinator":   {"role": "coordinator", "desired_state": "waiting"},
	    "w-waiting-a":   {"role": "worker", "desired_state": "waiting"},
	    "w-working-a":   {"role": "worker", "desired_state": "working"},
	    "w-killed-old":  {"role": "worker", "desired_state": "killed"}
	  }
	}`
	mixedBoard := strings.Join([]string{
		`{"seq":1,"agent":"w-killed-done","text":"@coordinator [done] finished before kill","time":"2026-12-07 10:00:00"}`,
		`{"seq":2,"agent":"w-done","text":"@coordinator [done] still on roster","time":"2026-12-07 10:01:00"}`,
	}, "\n") + "\n"
	_ = os.WriteFile(filepath.Join(sDir, "members.json"), []byte(mixedRoster), 0o600)
	_ = os.WriteFile(filepath.Join(sDir, "board.jsonl"), []byte(mixedBoard), 0o600)

	sum := ReadSwarmSummary(convMixed)
	if !sum.Active {
		t.Fatalf("expected mixed swarm Active=true")
	}
	wantOrder := []string{"coordinator", "w-working-a", "w-working-b", "w-waiting-a", "w-done", "z-stopped"}
	if len(sum.Workers) != len(wantOrder) {
		t.Fatalf("Workers len = %d, want %d: %+v", len(sum.Workers), len(wantOrder), sum.Workers)
	}
	for i, wantName := range wantOrder {
		if sum.Workers[i].Name != wantName {
			t.Fatalf("Workers[%d] = %q (%s), want %q (all=%+v)", i, sum.Workers[i].Name, sum.Workers[i].State, wantName, sum.Workers)
		}
		if sum.Workers[i].State == "killed" {
			t.Fatalf("killed worker leaked into Workers: %+v", sum.Workers[i])
		}
	}
	if sum.WorkingCount != 2 || sum.WaitingCount != 2 || sum.DoneCount != 1 {
		t.Fatalf("unexpected counts: working=%d waiting=%d done=%d", sum.WorkingCount, sum.WaitingCount, sum.DoneCount)
	}

	// 3. When ALL roster members are killed, ReadSwarmSummary returns Active: false!
	convAllKilled := "conv-swarm-all-killed"
	sDirDead := core.SwarmDir(convAllKilled)
	if err := os.MkdirAll(sDirDead, 0o700); err != nil {
		t.Fatal(err)
	}
	deadRoster := `{
	  "title": "Historical Dead Swarm",
	  "members": {
	    "old-worker-1": {"role": "worker", "desired_state": "killed"},
	    "old-worker-2": {"role": "worker", "desired_state": "killed"}
	  }
	}`
	_ = os.WriteFile(filepath.Join(sDirDead, "members.json"), []byte(deadRoster), 0o600)
	_ = os.WriteFile(filepath.Join(sDirDead, "board.jsonl"), []byte(`{"seq":1,"agent":"old-worker-1","text":"hi"}`+"\n"), 0o600)

	deadSum := ReadSwarmSummary(convAllKilled)
	if deadSum.Active || len(deadSum.Workers) != 0 {
		t.Fatalf("expected all-killed swarm to return Active=false & empty Workers, got: %+v", deadSum)
	}
}

func BenchmarkTranscriptTailer(b *testing.B) {
	setupHermeticEnv(b)

	convID := "bench-transcript"
	tPath := core.TranscriptPath(convID)
	_ = os.MkdirAll(filepath.Dir(tPath), 0o700)

	var sb strings.Builder
	baseTS := time.Date(2026, 12, 4, 3, 0, 0, 0, time.UTC)
	for i := 0; i < 60; i++ {
		ts := baseTS.Add(time.Duration(i) * time.Second).Format(time.RFC3339)
		fmt.Fprintf(&sb, `{"step_index":%d,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":%q,"input_tokens":%d,"cache_read_tokens":20000,"output_tokens":350,"tool_calls":[{"name":"read_file","args":{"Path":"/repo/file_%d.go"}}]}`+"\n", i*2, ts, 2000+i*400, i)
		fmt.Fprintf(&sb, `{"step_index":%d,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":%q,"content":"ok"}`+"\n", i*2+1, ts)
	}
	_ = os.WriteFile(tPath, []byte(sb.String()), 0o600)

	used := 42.0
	status := &core.StatusLineData{
		ConversationID: convID,
		TranscriptPath: tPath,
		ContextWindow: &core.StatusLineContext{
			ContextWindowSize: 200000,
			UsedPercentage:    &used,
		},
	}
	cfg := core.DefaultConfig()

	// Warm initial cache
	if _, err := TailTranscript(convID, tPath, status, cfg); err != nil {
		b.Fatalf("warmup TailTranscript: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = TailTranscript(convID, tPath, status, cfg)
	}
	nsPerOp := float64(b.Elapsed().Nanoseconds()) / float64(b.N)
	if b.N >= 50 && nsPerOp > float64(time.Millisecond) {
		b.Fatalf("BenchmarkTranscriptTailer exceeded 1ms budget: %.2f µs/op", nsPerOp/1000.0)
	}
}

func BenchmarkCollectSnapshot(b *testing.B) {
	setupHermeticEnv(b)

	convID := "bench-snapshot"
	projDir := b.TempDir()
	tPath := core.TranscriptPath(convID)
	_ = os.MkdirAll(filepath.Dir(tPath), 0o700)
	_ = os.WriteFile(tPath, []byte(`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-04T03:00:00Z","content":"hello"}`+"\n"), 0o600)

	// Pre-populate state files so CollectSnapshot exercises full merge + persistence path.
	_ = core.WriteJSONCompactAtomic(core.SessionStatePath(convID), core.SessionUIState{
		ConversationID: convID,
		ActivePreset:   core.PresetStandard,
		UpdatedAt:      time.Now().UTC(),
	})
	var dummy checkRaw
	_ = dummy

	status := &core.StatusLineData{
		SessionID:      convID,
		ConversationID: convID,
		TranscriptPath: tPath,
		TerminalWidth:  140,
		Workspace: &core.StatusLineWorkspace{
			ProjectDir: projDir,
			CurrentDir: projDir,
		},
		VCS: &core.StatusLineVCS{
			Type:   "git",
			Branch: "main",
			Dirty:  false,
		},
	}
	cfg := core.DefaultConfig()

	// Warm initial caches
	if _, err := CollectSnapshot(context.Background(), status, cfg); err != nil {
		b.Fatalf("warmup CollectSnapshot: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = CollectSnapshot(context.Background(), status, cfg)
	}
	nsPerOp := float64(b.Elapsed().Nanoseconds()) / float64(b.N)
	if b.N >= 50 && nsPerOp > float64(time.Millisecond) {
		b.Fatalf("BenchmarkCollectSnapshot exceeded 1ms budget: %.2f µs/op", nsPerOp/1000.0)
	}
}

type checkRaw json.RawMessage

func BenchmarkTranscriptTailerIncrementalAppend(b *testing.B) {
	setupHermeticEnv(b)

	convID := "bench-transcript-append"
	tPath := core.TranscriptPath(convID)
	_ = os.MkdirAll(filepath.Dir(tPath), 0o700)
	_ = os.WriteFile(tPath, []byte(`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-04T03:00:00Z","content":"hello"}`+"\n"), 0o600)

	cfg := core.DefaultConfig()
	_, _ = TailTranscript(convID, tPath, nil, cfg)

	f, err := os.OpenFile(tPath, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		b.Fatalf("OpenFile: %v", err)
	}
	defer f.Close()

	line := []byte(`{"step_index":1,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":"2026-12-04T03:00:05Z","content":"incremental delta"}` + "\n")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = f.Write(line)
		_, _ = TailTranscript(convID, tPath, nil, cfg)
	}
}

func TestTranscriptMalformedLinesTruncationAndInodeRotation(t *testing.T) {
	setupHermeticEnv(t)

	convID := "conv-resilience"
	tPath := core.TranscriptPath(convID)
	if err := os.MkdirAll(filepath.Dir(tPath), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	// (a) Mix valid JSON lines with malformed JSON and raw invalid UTF-8 bytes mid-file.
	rawCorruptMix := bytes.Join([][]byte{
		[]byte(`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-04T03:00:00Z","content":"First valid step"}`),
		[]byte(`{this is completely malformed JSON`),
		append([]byte(`{"step_index":1, invalid utf8: `), 0xff, 0xfe, 0xfd),
		[]byte(`{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-04T03:00:04Z","input_tokens":4000,"output_tokens":200,"tool_calls":[{"name":"read_file","args":{"Path":"/repo/ok.go"}}]}`),
		[]byte(`{"step_index":3,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":"2026-12-04T03:00:05Z","content":"ok"}`),
		nil,
	}, []byte("\n"))
	if err := os.WriteFile(tPath, rawCorruptMix, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	cfg := core.DefaultConfig()
	sum1, err := TailTranscript(convID, tPath, nil, cfg)
	if err != nil {
		t.Fatalf("TailTranscript on mixed corrupt lines failed: %v", err)
	}
	if sum1.StepCount != 4 || sum1.ToolCounts["read_file"] != 1 {
		t.Fatalf("expected valid lines after corrupt lines to parse cleanly: StepCount=%d ToolCounts=%+v", sum1.StepCount, sum1.ToolCounts)
	}

	// (b1) Truncate file to 0 bytes -> must purge stale cache and return clean 0-step summary!
	if err := os.Truncate(tPath, 0); err != nil {
		t.Fatalf("Truncate(0): %v", err)
	}
	sumZero, err := TailTranscript(convID, tPath, nil, cfg)
	if err != nil {
		t.Fatalf("TailTranscript after 0-byte truncate failed: %v", err)
	}
	if sumZero.StepCount != 0 || len(sumZero.ToolCounts) != 0 {
		t.Fatalf("expected 0-byte truncation to clear cached state, got: %+v", sumZero)
	}

	// Write 5 steps so cache advances, then (b2) replace via os.Rename (new inode, shorter content = 1 step).
	fiveSteps := strings.Join([]string{
		`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-04T03:10:00Z","content":"a"}`,
		`{"step_index":4,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-04T03:10:05Z","tool_calls":[{"name":"edit_file","args":{"Path":"/repo/a.go"}}]}`,
	}, "\n") + "\n"
	if err := os.WriteFile(tPath, []byte(fiveSteps), 0o600); err != nil {
		t.Fatalf("WriteFile 5 steps: %v", err)
	}
	sumFive, _ := TailTranscript(convID, tPath, nil, cfg)
	if sumFive.StepCount != 5 {
		t.Fatalf("expected StepCount=5 before rotation, got %d", sumFive.StepCount)
	}

	rotatedTmp := tPath + ".rotated"
	rotatedContent := `{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-04T04:00:00Z","content":"fresh rotated session"}` + "\n"
	if err := os.WriteFile(rotatedTmp, []byte(rotatedContent), 0o600); err != nil {
		t.Fatalf("WriteFile rotated: %v", err)
	}
	if err := os.Rename(rotatedTmp, tPath); err != nil {
		t.Fatalf("Rename rotation: %v", err)
	}

	sumRotated, err := TailTranscript(convID, tPath, nil, cfg)
	if err != nil {
		t.Fatalf("TailTranscript after inode rotation failed: %v", err)
	}
	if sumRotated.StepCount != 1 || len(sumRotated.ToolCounts) != 0 || len(sumRotated.ActiveTools) != 0 {
		t.Fatalf("expected inode rotation to reset state cleanly to 1 step, got: %+v", sumRotated)
	}
}

func TestCustomizationCountsEPERMAndENOENTResilience(t *testing.T) {
	setupHermeticEnv(t)

	// ENOENT: non-existent project directory must return zero counts cleanly without error/panic.
	missingCounts := CollectCustomizationCounts(filepath.Join(t.TempDir(), "does-not-exist"))
	if missingCounts != (core.CustomizationCounts{}) {
		t.Fatalf("expected zero counts for ENOENT dir, got %+v", missingCounts)
	}

	if os.Geteuid() == 0 {
		t.Skip("skipping chmod 0000 EPERM test when running as root")
	}

	projDir := t.TempDir()
	lockedAgents := filepath.Join(projDir, ".agents")
	if err := os.MkdirAll(filepath.Join(lockedAgents, "rules"), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	_ = os.WriteFile(filepath.Join(lockedAgents, "rules", "secret.md"), []byte("# secret\n"), 0o600)
	if err := os.Chmod(lockedAgents, 0o000); err != nil {
		t.Fatalf("Chmod 0000: %v", err)
	}
	defer func() { _ = os.Chmod(lockedAgents, 0o700) }()

	// Must gracefully ignore EPERM/EACCES and still count readable root AGENTS.md!
	_ = os.WriteFile(filepath.Join(projDir, "AGENTS.md"), []byte("# Root rule\n"), 0o600)
	counts := CollectCustomizationCounts(projDir)
	if counts.Rules != 1 {
		t.Fatalf("expected readable root AGENTS.md to count (1) while ignoring EPERM .agents/, got %+v", counts)
	}
}
