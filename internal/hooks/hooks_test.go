package hooks

import (
	"bytes"; "context"; "encoding/json"; "path/filepath"; "strings"; "testing"
	"github.com/redpeak5421/antigravity-hud/internal/core"
)

type panicReader struct{}
func (panicReader) Read([]byte) (int, error) { panic("boom") }

func TestHooksLifecycleCompactionFallbackAndWrapIsolation(t *testing.T) {
	for k, v := range map[string]string{"AGY_HUD_DATA_DIR": "", "AGY_HUD_CONFIG": "", "PLUGIN_DATA": t.TempDir(), "ANTIGRAVITY_APP_DATA_DIR": t.TempDir(), "AGY_GEMINI_CONFIG_DIR": t.TempDir(), "AGY_CLI_AUTO_COMPACT_OVERRIDE": "", "ANTIGRAVITY_CONVERSATION_ID": "", "AGY_HUD_WRAP_ID": ""} { t.Setenv(k, v) }
	req := func(ok bool, m string) { if !ok { t.Fatal(m) } }; ctx, convID, proj := context.Background(), "conv-hooks-1", t.TempDir()
	out := Dispatch(ctx, "session-start", &core.HookInput{ConversationID: convID, WorkspacePaths: []string{proj}}, HooksDeps{}); var ptr core.LatestSessionPointer
	tc := &core.HookToolCall{ID: "c1", Name: "write_file", Args: map[string]any{"Path": filepath.Join(proj, "f.go")}}; var touched TouchedFilesLog; var buf bytes.Buffer
	req(out.Decision == "" && core.ReadJSONSafe(core.LatestSessionPointerPath(), &ptr) == nil && ptr.ConversationID == convID && Dispatch(ctx, "pre-tool", &core.HookInput{ConversationID: convID, StepIdx: 3, ToolCall: tc}, HooksDeps{}).Decision == "allow" && Dispatch(ctx, "post-tool", &core.HookInput{ConversationID: convID, StepIdx: 3, ToolCall: tc}, HooksDeps{}).Decision == "" && core.ReadJSONSafe(TouchedFilesPath(convID), &touched) == nil && len(touched.Paths) == 1 && len(touched.RecentTimings) == 1 && RunCLI(ctx, "stop", strings.NewReader(`{"conversationId":"conv-hooks-1"}`), &buf, HooksDeps{}) == nil && strings.Contains(buf.String(), `"decision":"stop"`), "lifecycle")
	cfg, calls, p65, p78, p81, p22, p79 := core.DefaultConfig(), 0, 65.0, 78.5, 81.0, 22.0, 79.0; in := &core.HookInput{ConversationID: "conv-pi", WorkspacePaths: []string{proj}, LastUserInput: "fix"}
	deps := HooksDeps{Config: &cfg, ContextUsedPct: &p65, CreateCheckpoint: func(c, d, p string) (*core.CheckpointEntry, error) { calls++; return &core.CheckpointEntry{Turn: calls}, nil }, ConsumeStagedMedia: func(string) ([]core.StagedMediaItem, error) { if calls == 2 { return []core.StagedMediaItem{{ID: "1", Name: "s.png", Path: "/tmp/s.png", Mime: "image/png", Width: 1440, Height: 900, Bytes: 184320}}, nil }; return nil, nil }}
	req(len(Dispatch(ctx, "pre-invocation", in, deps).InjectSteps) == 0, "65%"); deps.ContextUsedPct = &p78; o1 := Dispatch(ctx, "pre-invocation", in, deps); rawW, _ := json.Marshal(o1.InjectSteps[1]); deps.ContextUsedPct = &p81
	req(calls == 2 && len(o1.InjectSteps) == 2 && strings.Contains(o1.InjectSteps[0].SystemMessage.SystemMessage, "/tmp/s.png") && strings.Contains(string(rawW), `"systemMessage":""`) && strings.Contains(string(rawW), "78.5%") && len(Dispatch(ctx, "pre-invocation", in, deps).InjectSteps) == 0, "t1/once")
	deps.ContextUsedPct = &p22; Dispatch(ctx, "pre-invocation", in, deps); deps.ContextUsedPct = &p79; req(len(Dispatch(ctx, "pre-invocation", in, deps).InjectSteps) == 1, "rearm")
	_ = core.WriteJSONAtomic(core.StagedManifestPath("conv-fb"), []core.StagedMediaItem{{ID: "a", Name: "e.png", Path: "/tmp/e.png", Bytes: 4096}, {ID: "b", Name: "p.png", Path: "/tmp/p.png", Bytes: 8192, Pinned: true}}); fbOut := Dispatch(ctx, "pre-invocation", &core.HookInput{ConversationID: "conv-fb"}, HooksDeps{}); var rem []core.StagedMediaItem; buf.Reset()
	req(len(fbOut.InjectSteps) == 1 && core.ReadJSONSafe(core.StagedManifestPath("conv-fb"), &rem) == nil && len(rem) == 1 && rem[0].Name == "p.png" && Dispatch(ctx, "pre-invocation", &core.HookInput{ConversationID: "conv-fb", WorkspacePaths: []string{proj}}, HooksDeps{CreateCheckpoint: func(string, string, string) (*core.CheckpointEntry, error) { panic("boom") }}).Decision == "" && RunCLI(ctx, "pre-tool", panicReader{}, &buf, HooksDeps{}) == nil && strings.Contains(buf.String(), `"decision":"allow"`), "fb/panic")
	t.Setenv("AGY_HUD_WRAP_ID", "win-eph"); Dispatch(ctx, "session-start", &core.HookInput{WorkspacePaths: []string{proj}}, HooksDeps{}); var latest, wp core.LatestSessionPointer; req(core.ReadJSONSafe(core.LatestSessionPointerPath(), &latest) == nil && latest.ConversationID == "conv-fb" && core.ReadJSONSafe(core.WrapSessionPointerPath("win-eph"), &wp) == nil && wp.ConversationID == "pending-win-eph", "eph")
	Dispatch(ctx, "post-invocation", &core.HookInput{ConversationID: "conv-bound"}, HooksDeps{}); Dispatch(ctx, "stop", &core.HookInput{}, HooksDeps{}); req(core.ReadJSONSafe(core.WrapSessionPointerPath("win-eph"), &wp) == nil && wp.ConversationID == "conv-bound", "nodown")
	_ = core.WriteJSONCompactAtomic(core.SessionStatePath("conv-bound"), core.SessionUIState{ConversationID: "conv-bound", WrapID: "old-win", ActivePreset: core.PresetFull, OpenDrawer: core.DrawerQuota, PreviewMediaID: "m1"}); Dispatch(ctx, "session-start", &core.HookInput{ConversationID: "conv-bound"}, HooksDeps{}); var rui core.SessionUIState; req(core.ReadJSONSafe(core.SessionStatePath("conv-bound"), &rui) == nil && rui.OpenDrawer == core.DrawerNone && rui.PreviewMediaID == "" && rui.ActivePreset == core.PresetFull, "session-start collapse")
}
