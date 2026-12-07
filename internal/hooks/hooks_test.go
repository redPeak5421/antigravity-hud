package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

func setupHooksTestEnv(t *testing.T) {
	t.Helper()
	t.Setenv("AGY_HUD_DATA_DIR", "")
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("PLUGIN_DATA", t.TempDir())
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", t.TempDir())
	t.Setenv("AGY_GEMINI_CONFIG_DIR", t.TempDir())
	t.Setenv("AGY_CLI_AUTO_COMPACT_OVERRIDE", "")
}

func TestDispatchSessionToolAndStopLifecycle(t *testing.T) {
	setupHooksTestEnv(t)

	convID := "conv-hooks-1"
	projDir := t.TempDir()

	// 1. session-start initializes SessionStatePath & LatestSessionPointerPath
	startOut := Dispatch(context.Background(), "session-start", &core.HookInput{
		ConversationID: convID,
		WorkspacePaths: []string{projDir},
	}, HooksDeps{})
	if startOut.Decision != "" || len(startOut.InjectSteps) != 0 {
		t.Fatalf("unexpected session-start output: %+v", startOut)
	}

	var ptr core.LatestSessionPointer
	if err := core.ReadJSONSafe(core.LatestSessionPointerPath(), &ptr); err != nil || ptr.ConversationID != convID {
		t.Fatalf("expected LatestSessionPointer for %q, got %+v (err=%v)", convID, ptr, err)
	}

	// 2. pre-tool returns {"decision":"allow"} and records start timing
	preToolOut := Dispatch(context.Background(), "pre-tool", &core.HookInput{
		ConversationID: convID,
		StepIdx:        3,
		ToolCall: &core.HookToolCall{
			ID:   "call-42",
			Name: "write_file",
			Args: map[string]any{"Path": filepath.Join(projDir, "new_feature.go")},
		},
	}, HooksDeps{})
	if preToolOut.Decision != "allow" {
		t.Fatalf("expected pre-tool decision=allow, got %+v", preToolOut)
	}

	// 3. post-tool records timing and touched file hint
	postToolOut := Dispatch(context.Background(), "post-tool", &core.HookInput{
		ConversationID: convID,
		StepIdx:        3,
		ToolCall: &core.HookToolCall{
			ID:   "call-42",
			Name: "write_file",
			Args: map[string]any{"Path": filepath.Join(projDir, "new_feature.go")},
		},
		Result: "Created file.",
	}, HooksDeps{})
	if postToolOut.Decision != "" {
		t.Fatalf("unexpected post-tool output: %+v", postToolOut)
	}

	var touched TouchedFilesLog
	if err := core.ReadJSONSafe(TouchedFilesPath(convID), &touched); err != nil {
		t.Fatalf("ReadJSONSafe TouchedFilesPath failed: %v", err)
	}
	if len(touched.Paths) != 1 || filepath.Base(touched.Paths[0]) != "new_feature.go" || len(touched.RecentTimings) != 1 {
		t.Fatalf("unexpected TouchedFilesLog: %+v", touched)
	}

	// 4. stop returns {"decision":"stop"} via RunCLI
	var stdout bytes.Buffer
	err := RunCLI(context.Background(), "stop", strings.NewReader(`{"conversationId":"conv-hooks-1","terminationReason":"NO_TOOL_CALL"}`), &stdout, HooksDeps{})
	if err != nil {
		t.Fatalf("RunCLI stop failed: %v", err)
	}
	if !strings.Contains(stdout.String(), `"decision":"stop"`) {
		t.Fatalf("expected decision=stop JSON, got %s", stdout.String())
	}
}

func TestPreInvocationCheckpointStagedMediaAndOneTimeCompactionWarning(t *testing.T) {
	setupHooksTestEnv(t)

	convID := "conv-preinv"
	projDir := t.TempDir()

	checkpointCalls := 0
	var capturedPrompt string

	// Stage 2 items on disk (1 unpinned, 1 pinned) to test standalone fallback consumption too,
	// AND test explicit ConsumeStagedMedia callback!
	usedPctHigh := 78.5
	deps := HooksDeps{
		CreateCheckpoint: func(cID, pDir, prompt string) (*core.CheckpointEntry, error) {
			checkpointCalls++
			capturedPrompt = prompt
			return &core.CheckpointEntry{Turn: checkpointCalls, CommitSHA: "abc1234"}, nil
		},
		ConsumeStagedMedia: func(cID string) ([]core.StagedMediaItem, error) {
			if checkpointCalls == 1 {
				return []core.StagedMediaItem{
					{
						ID:     "img-1",
						Index:  1,
						Name:   "screenshot.png",
						Path:   "/tmp/screenshot.png",
						Mime:   "image/png",
						Width:  1440,
						Height: 900,
						Bytes:  184320,
					},
				}, nil
			}
			return nil, nil
		},
		ContextUsedPct: &usedPctHigh,
	}

	in := &core.HookInput{
		ConversationID: convID,
		WorkspacePaths: []string{projDir},
		LastUserInput:  "Fix the layout bug shown in screenshot",
	}

	// Turn 1: Both staged media AND one-time compaction warning should fire!
	out1 := Dispatch(context.Background(), "pre-invocation", in, deps)
	if checkpointCalls != 1 || capturedPrompt != in.LastUserInput {
		t.Fatalf("CreateCheckpoint not called as expected: calls=%d prompt=%q", checkpointCalls, capturedPrompt)
	}
	if len(out1.InjectSteps) != 2 {
		t.Fatalf("expected 2 injected steps (staged media + compaction warning), got %d: %+v", len(out1.InjectSteps), out1.InjectSteps)
	}

	// Verify Step 0 (staged media): has LLM prompt pointer + user_markdown confirmation
	stepMedia := out1.InjectSteps[0].SystemMessage
	if stepMedia == nil || !strings.Contains(stepMedia.SystemMessage, "/tmp/screenshot.png") || !strings.Contains(stepMedia.Metadata["user_markdown"], "screenshot.png") {
		t.Fatalf("unexpected staged media step: %+v", stepMedia)
	}

	// Verify Step 1 (compaction warning): 100% ZERO-TOKEN (`"systemMessage":""`) + user_markdown alert!
	stepWarn := out1.InjectSteps[1]
	rawWarnJSON, err := json.Marshal(stepWarn)
	if err != nil {
		t.Fatalf("Marshal stepWarn: %v", err)
	}
	if !strings.Contains(string(rawWarnJSON), `"systemMessage":""`) {
		t.Fatalf("compaction warning MUST be zero-token (empty systemMessage), got: %s", string(rawWarnJSON))
	}
	if !strings.Contains(stepWarn.SystemMessage.Metadata["user_markdown"], "78.5%") {
		t.Fatalf("expected 78.5%% in compaction warning markdown, got: %s", stepWarn.SystemMessage.Metadata["user_markdown"])
	}

	// Turn 2 at 81% context: Compaction warning MUST NOT fire a second time (`CompactWarned == true`)!
	usedPctHigher := 81.0
	deps.ContextUsedPct = &usedPctHigher
	out2 := Dispatch(context.Background(), "pre-invocation", in, deps)
	if len(out2.InjectSteps) != 0 {
		t.Fatalf("expected compaction warning to be one-time only, but got steps on Turn 2: %+v", out2.InjectSteps)
	}

	// Simulate user running `/compact` dropping context to 22% -> resets CompactWarned,
	// so if context later climbs back to 79%, it warns cleanly again!
	usedPctPostCompact := 22.0
	deps.ContextUsedPct = &usedPctPostCompact
	_ = Dispatch(context.Background(), "pre-invocation", in, deps)

	usedPctRefilled := 79.0
	deps.ContextUsedPct = &usedPctRefilled
	outRewarn := Dispatch(context.Background(), "pre-invocation", in, deps)
	if len(outRewarn.InjectSteps) != 1 || outRewarn.InjectSteps[0].SystemMessage.SystemMessage != "" {
		t.Fatalf("expected compaction warning to re-arm after /compact drop, got: %+v", outRewarn)
	}
}

func TestStandaloneStagedFallbackAndPanicSafety(t *testing.T) {
	setupHooksTestEnv(t)

	convID := "conv-fallback"
	_ = core.WriteJSONAtomic(core.StagedManifestPath(convID), []core.StagedMediaItem{
		{ID: "a", Index: 1, Name: "ephemeral.png", Path: "/tmp/ephemeral.png", Mime: "image/png", Bytes: 4096, Pinned: false},
		{ID: "b", Index: 2, Name: "pinned.png", Path: "/tmp/pinned.png", Mime: "image/png", Bytes: 8192, Pinned: true},
	})

	out := Dispatch(context.Background(), "pre-invocation", &core.HookInput{ConversationID: convID}, HooksDeps{})
	if len(out.InjectSteps) != 1 || !strings.Contains(out.InjectSteps[0].SystemMessage.SystemMessage, "ephemeral.png") {
		t.Fatalf("expected standalone staged.json consumption, got: %+v", out)
	}

	// Pinned item should remain in staged.json while unpinned item is removed!
	var remaining []core.StagedMediaItem
	if err := core.ReadJSONSafe(core.StagedManifestPath(convID), &remaining); err != nil {
		t.Fatalf("expected pinned item to remain in staged.json: %v", err)
	}
	if len(remaining) != 1 || remaining[0].Name != "pinned.png" {
		t.Fatalf("unexpected remaining staged items: %+v", remaining)
	}

	// Verify panic inside callback never escapes Dispatch!
	panicOut := Dispatch(context.Background(), "pre-invocation", &core.HookInput{
		ConversationID: convID,
		WorkspacePaths: []string{"/tmp/proj"},
	}, HooksDeps{
		CreateCheckpoint: func(convID, projectDir, prompt string) (*core.CheckpointEntry, error) {
			panic("simulated checkpoint boom")
		},
	})
	if panicOut.Decision != "" {
		t.Fatalf("expected clean fallback output after panic, got: %+v", panicOut)
	}
}

type panickingReader struct{}

func (panickingReader) Read([]byte) (int, error) {
	panic("simulated reader panic")
}

func TestDefaultConfigCompactionThresholdAndRunCLIPanicRecovery(t *testing.T) {
	setupHooksTestEnv(t)

	convID := "conv-cfg-threshold"
	cfg := core.DefaultConfig() // ContextWarning=60, ContextCompactSoon=80 -> compaction warning must fire at 75%, NOT 60%!
	in := &core.HookInput{
		ConversationID: convID,
		WorkspacePaths: []string{t.TempDir()},
	}

	// At 65% used, compaction warning MUST NOT fire even with DefaultConfig wired!
	pct65 := 65.0
	out65 := Dispatch(context.Background(), "pre-invocation", in, HooksDeps{
		Config:         &cfg,
		ContextUsedPct: &pct65,
	})
	if len(out65.InjectSteps) != 0 {
		t.Fatalf("expected NO compaction warning at 65%% with DefaultConfig (ContextWarning=60, CompactSoon=80), got: %+v", out65.InjectSteps)
	}

	// At 76% used (>= 75%), compaction warning MUST fire once with zero-token `"systemMessage":""`!
	pct76 := 76.0
	out76 := Dispatch(context.Background(), "pre-invocation", in, HooksDeps{
		Config:         &cfg,
		ContextUsedPct: &pct76,
	})
	if len(out76.InjectSteps) != 1 {
		t.Fatalf("expected 1 zero-token compaction warning at 76%%, got: %+v", out76.InjectSteps)
	}
	b, err := json.Marshal(out76)
	if err != nil {
		t.Fatalf("Marshal out76: %v", err)
	}
	if !strings.Contains(string(b), `"systemMessage":""`) || !strings.Contains(string(b), "76.0%") {
		t.Fatalf("unexpected compaction warning JSON: %s", string(b))
	}

	// Subsequent turn at 78% must NOT re-emit warning!
	pct78 := 78.0
	out78 := Dispatch(context.Background(), "pre-invocation", in, HooksDeps{
		Config:         &cfg,
		ContextUsedPct: &pct78,
	})
	if len(out78.InjectSteps) != 0 {
		t.Fatalf("expected compaction warning to fire only once, got: %+v", out78.InjectSteps)
	}

	// Verify RunCLI recovers from a panicking io.Reader and still emits valid fallback JSON!
	var preToolBuf bytes.Buffer
	if err := RunCLI(context.Background(), "pre-tool", panickingReader{}, &preToolBuf, HooksDeps{}); err != nil {
		t.Fatalf("expected RunCLI to swallow reader panic cleanly, got err=%v", err)
	}
	if !strings.Contains(preToolBuf.String(), `"decision":"allow"`) {
		t.Fatalf("expected pre-tool fallback JSON {\"decision\":\"allow\"}, got: %q", preToolBuf.String())
	}
}

func TestTouchLatestSessionSkipsEphemeralButUpdatesWrapPointer(t *testing.T) {
	setupHooksTestEnv(t)
	t.Setenv("ANTIGRAVITY_CONVERSATION_ID", "")
	t.Setenv("AGY_HUD_WRAP_ID", "win-hooks-ephemeral")

	// Seed a real active conversation in LatestSessionPointerPath.
	realConv := "conv-real-existing"
	if err := core.WriteJSONCompactAtomic(core.LatestSessionPointerPath(), core.LatestSessionPointer{
		ConversationID: realConv,
		SessionID:      realConv,
	}); err != nil {
		t.Fatalf("seed LatestSessionPointerPath: %v", err)
	}

	// 1. session-start with empty ConversationID under AGY_HUD_WRAP_ID resolves to pending-<wrapID>:
	//    must NOT overwrite LatestSessionPointerPath, MUST update WrapSessionPointerPath!
	Dispatch(context.Background(), "session-start", &core.HookInput{
		WorkspacePaths: []string{t.TempDir()},
	}, HooksDeps{})

	var latest core.LatestSessionPointer
	if err := core.ReadJSONSafe(core.LatestSessionPointerPath(), &latest); err != nil || latest.ConversationID != realConv {
		t.Fatalf("LatestSessionPointerPath was overwritten by ephemeral hook: %+v (err=%v)", latest, err)
	}
	var wrapPtr core.LatestSessionPointer
	if err := core.ReadJSONSafe(core.WrapSessionPointerPath("win-hooks-ephemeral"), &wrapPtr); err != nil || wrapPtr.ConversationID != "pending-win-hooks-ephemeral" {
		t.Fatalf("expected WrapSessionPointerPath updated to pending-win-hooks-ephemeral, got %+v (err=%v)", wrapPtr, err)
	}

	// 2. post-invocation with pending-<wrapID> must also leave LatestSessionPointerPath untouched.
	Dispatch(context.Background(), "post-invocation", &core.HookInput{
		ConversationID: "pending-win-hooks-ephemeral",
	}, HooksDeps{})

	if err := core.ReadJSONSafe(core.LatestSessionPointerPath(), &latest); err != nil || latest.ConversationID != realConv {
		t.Fatalf("LatestSessionPointerPath was overwritten by pending-* hook: %+v (err=%v)", latest, err)
	}
	if err := core.ReadJSONSafe(core.WrapSessionPointerPath("win-hooks-ephemeral"), &wrapPtr); err != nil || wrapPtr.ConversationID != "pending-win-hooks-ephemeral" {
		t.Fatalf("expected WrapSessionPointerPath updated to pending-win-hooks-ephemeral, got %+v (err=%v)", wrapPtr, err)
	}

	// 3. Once WrapSessionPointerPath holds a real conversation ID, an ephemeral hook must NOT downgrade it.
	Dispatch(context.Background(), "post-invocation", &core.HookInput{
		ConversationID: "conv-wrap-bound",
	}, HooksDeps{})
	if err := core.ReadJSONSafe(core.WrapSessionPointerPath("win-hooks-ephemeral"), &wrapPtr); err != nil || wrapPtr.ConversationID != "conv-wrap-bound" {
		t.Fatalf("expected WrapSessionPointerPath updated to conv-wrap-bound, got %+v (err=%v)", wrapPtr, err)
	}
	Dispatch(context.Background(), "stop", &core.HookInput{}, HooksDeps{})
	if err := core.ReadJSONSafe(core.WrapSessionPointerPath("win-hooks-ephemeral"), &wrapPtr); err != nil || wrapPtr.ConversationID != "conv-wrap-bound" {
		t.Fatalf("ephemeral hook downgraded real WrapSessionPointerPath: %+v (err=%v)", wrapPtr, err)
	}
}
