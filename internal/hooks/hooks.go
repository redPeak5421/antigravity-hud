package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/telemetry"
)

// HooksDeps provides optional subsystem callbacks wired by cmd/antigravity-hud/main.go
// so internal/hooks stays completely decoupled from sibling worker packages.
type HooksDeps struct {
	CreateCheckpoint   func(convID, projectDir, prompt string) (*core.CheckpointEntry, error)
	ConsumeStagedMedia func(convID string) ([]core.StagedMediaItem, error)
	Config             *core.Config
	ContextUsedPct     *float64
}

// ToolTimingRecord captures real-time PreToolUse -> PostToolUse timing and written file hints.
type ToolTimingRecord struct {
	ToolID     string    `json:"tool_id,omitempty"`
	ToolName   string    `json:"tool_name"`
	StepIdx    int       `json:"step_idx,omitempty"`
	TargetPath string    `json:"target_path,omitempty"`
	StartedAt  time.Time `json:"started_at"`
	EndedAt    time.Time `json:"ended_at,omitempty"`
	DurationMs int64     `json:"duration_ms,omitempty"`
	HasError   bool      `json:"has_error,omitempty"`
}

// TouchedFilesLog tracks workspace files written/created by agent tools during a conversation
// so git shadow checkpoints know which untracked files were created by the agent.
type TouchedFilesLog struct {
	ConversationID string            `json:"conversation_id"`
	Paths          []string          `json:"paths"`
	RecentTimings  []ToolTimingRecord `json:"recent_timings,omitempty"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

const defaultCompactionWarnPct = 75.0

// Dispatch handles Antigravity CLI lifecycle hooks (`session-start`, `pre-invocation`,
// `post-invocation`, `pre-tool`, `post-tool`, `stop`) with a hard zero-panic safety net.
func Dispatch(ctx context.Context, event string, in *core.HookInput, deps HooksDeps) (out core.HookOutput) {
	if in == nil {
		in = &core.HookInput{}
	}
	normEvent := normalizeHookEvent(event, in.HookEventName)

	defer func() {
		if r := recover(); r != nil {
			out = safeFallbackOutput(normEvent)
		}
	}()

	if ctx == nil {
		ctx = context.Background()
	}

	switch normEvent {
	case "session-start":
		return handleSessionStart(in)
	case "pre-invocation":
		return handlePreInvocation(ctx, in, deps)
	case "post-invocation":
		return handlePostInvocation(in)
	case "pre-tool":
		return handlePreTool(in)
	case "post-tool":
		return handlePostTool(in)
	case "stop":
		return handleStop(in)
	default:
		return core.NewEmptyHookOutput()
	}
}

// RunCLI parses HookInput from stdin r, dispatches event, and writes compact JSON HookOutput to w.
// Even if r or w panics, RunCLI recovers and writes safeFallbackOutput JSON without returning a fatal error.
func RunCLI(ctx context.Context, event string, r io.Reader, w io.Writer, deps HooksDeps) (err error) {
	normEvent := normalizeHookEvent(event, "")
	defer func() {
		if rec := recover(); rec != nil {
			if w != nil {
				func() {
					defer func() { _ = recover() }()
					_ = json.NewEncoder(w).Encode(safeFallbackOutput(normEvent))
				}()
			}
			err = nil
		}
	}()

	in, _ := core.ParseHookStdin(r)
	out := Dispatch(ctx, event, in, deps)
	if w == nil {
		return nil
	}
	enc := json.NewEncoder(w)
	return enc.Encode(out)
}

func normalizeHookEvent(cliEvent, payloadEvent string) string {
	raw := strings.TrimSpace(cliEvent)
	if raw == "" {
		raw = strings.TrimSpace(payloadEvent)
	}
	s := strings.ToLower(strings.ReplaceAll(raw, "_", "-"))
	switch s {
	case "session-start", "sessionstart":
		return "session-start"
	case "pre-invocation", "preinvocation", "user-prompt-submit", "userpromptsubmit":
		return "pre-invocation"
	case "post-invocation", "postinvocation":
		return "post-invocation"
	case "pre-tool", "pre-tool-use", "pretooluse":
		return "pre-tool"
	case "post-tool", "post-tool-use", "posttooluse":
		return "post-tool"
	case "stop":
		return "stop"
	default:
		return s
	}
}

func safeFallbackOutput(normEvent string) core.HookOutput {
	switch normEvent {
	case "pre-tool":
		return core.NewAllowHookOutput()
	case "stop":
		return core.NewStopHookOutput()
	default:
		return core.NewEmptyHookOutput()
	}
}

func resolveConvID(in *core.HookInput) string {
	if in != nil {
		if id := in.EffectiveConversationID(); id != "" {
			return id
		}
	}
	if env := strings.TrimSpace(os.Getenv("ANTIGRAVITY_CONVERSATION_ID")); env != "" {
		return env
	}
	if wrapID := strings.TrimSpace(os.Getenv("AGY_HUD_WRAP_ID")); wrapID != "" {
		return "pending-" + core.SanitizeID(wrapID)
	}
	return "default"
}

func resolveTranscriptPath(convID string, in *core.HookInput) string {
	if in != nil && strings.TrimSpace(in.TranscriptPath) != "" {
		return strings.TrimSpace(in.TranscriptPath)
	}
	if !core.IsEphemeralSessionID(convID) {
		return core.TranscriptPath(convID)
	}
	return ""
}

func touchLatestSession(convID string, in *core.HookInput, now time.Time) {
	if convID == "" {
		return
	}
	ptr := core.LatestSessionPointer{
		ConversationID: convID,
		SessionID:      convID,
		ProjectDir:     in.EffectiveProjectDir(),
		TranscriptPath: resolveTranscriptPath(convID, in),
		UpdatedAt:      now,
	}
	if !core.IsEphemeralSessionID(convID) {
		_ = core.WriteJSONCompactAtomic(core.LatestSessionPointerPath(), &ptr)
	}
	if wrapID := strings.TrimSpace(os.Getenv("AGY_HUD_WRAP_ID")); wrapID != "" {
		wrapPath := core.WrapSessionPointerPath(wrapID)
		if core.IsEphemeralSessionID(convID) {
			// Never downgrade an already-bound real conversation in WrapSessionPointerPath back to ephemeral
			// on a hook that lacked conversation_id; still initialize it when empty/ephemeral.
			var existing core.LatestSessionPointer
			if core.ReadJSONSafe(wrapPath, &existing) == nil &&
				!core.IsEphemeralSessionID(existing.ConversationID) {
				return
			}
		}
		_ = core.WriteJSONCompactAtomic(wrapPath, &ptr)
	}
}

func handleSessionStart(in *core.HookInput) core.HookOutput {
	now := time.Now().UTC()
	convID := resolveConvID(in)

	statePath := core.SessionStatePath(convID)
	var ui core.SessionUIState
	if err := core.ReadJSONSafe(statePath, &ui); err != nil {
		ui = core.SessionUIState{
			ConversationID: convID,
			OpenDrawer:     core.DrawerNone,
			UpdatedAt:      now,
		}
		_ = core.WriteJSONCompactAtomic(statePath, &ui)
	} else if ui.ConversationID == "" {
		ui.ConversationID = convID
		ui.UpdatedAt = now
		_ = core.WriteJSONCompactAtomic(statePath, &ui)
	}

	touchLatestSession(convID, in, now)
	return core.NewEmptyHookOutput()
}

func handlePreInvocation(ctx context.Context, in *core.HookInput, deps HooksDeps) core.HookOutput {
	_ = ctx
	now := time.Now().UTC()
	convID := resolveConvID(in)
	projectDir := in.EffectiveProjectDir()

	cfg := core.DefaultConfig()
	if deps.Config != nil {
		cfg = *deps.Config
	}

	touchLatestSession(convID, in, now)

	// 1. Trigger Git Shadow Checkpoint before the agent mutates any workspace files.
	if deps.CreateCheckpoint != nil && cfg.Checkpoints.AutoCheckpoint && projectDir != "" {
		_, _ = deps.CreateCheckpoint(convID, projectDir, in.LastUserInput)
	}

	var injectedSteps []core.HookInjectedStep

	// 2. Consume staged media attachments & inject prompt pointer + user_markdown confirmation.
	var staged []core.StagedMediaItem
	if deps.ConsumeStagedMedia != nil {
		items, err := deps.ConsumeStagedMedia(convID)
		if err == nil {
			staged = items
		}
	} else {
		staged = consumeStagedManifestFallback(convID)
	}

	if len(staged) > 0 {
		userMD, promptMsg := formatStagedMediaInjection(staged)
		mediaOut := core.NewUserMarkdownHookOutput(userMD, promptMsg)
		injectedSteps = append(injectedSteps, mediaOut.InjectSteps...)
	}

	// 3. Emit one-time zero-token user_markdown compaction warning when context crosses threshold
	//    (autoCompactPct - 5.0, e.g. 75% for default 80% auto-compact ceiling, clamped to [50, 95]).
	usedPct, estTurns, autoCompactPct := resolveContextUsageMetrics(convID, in, cfg, deps.ContextUsedPct)
	warnThreshold := defaultCompactionWarnPct
	if autoCompactPct > 0 {
		warnThreshold = autoCompactPct - 5.0
		if warnThreshold < 50.0 {
			warnThreshold = 50.0
		} else if warnThreshold > 95.0 {
			warnThreshold = 95.0
		}
	}
	if warnStep, ok := checkAndRecordCompactionWarning(convID, usedPct, warnThreshold, autoCompactPct, estTurns, now); ok {
		injectedSteps = append(injectedSteps, warnStep)
	}

	if len(injectedSteps) == 0 {
		return core.NewEmptyHookOutput()
	}
	return core.HookOutput{
		InjectSteps: injectedSteps,
	}
}

func handlePostInvocation(in *core.HookInput) core.HookOutput {
	now := time.Now().UTC()
	convID := resolveConvID(in)
	touchLatestSession(convID, in, now)
	return core.NewEmptyHookOutput()
}

func handlePreTool(in *core.HookInput) core.HookOutput {
	convID := resolveConvID(in)
	if in != nil && in.ToolCall != nil && in.ToolCall.Name != "" {
		rec := ToolTimingRecord{
			ToolID:     in.ToolCall.ID,
			ToolName:   in.ToolCall.Name,
			StepIdx:    in.StepIdx,
			TargetPath: extractHookToolPath(in.ToolCall.Args),
			StartedAt:  time.Now().UTC(),
		}
		_ = core.WriteJSONCompactAtomic(activeToolTimingPath(convID), &rec)
	}
	return core.NewAllowHookOutput()
}

func handlePostTool(in *core.HookInput) core.HookOutput {
	now := time.Now().UTC()
	convID := resolveConvID(in)
	if in == nil || in.ToolCall == nil || in.ToolCall.Name == "" {
		return core.NewEmptyHookOutput()
	}

	activePath := activeToolTimingPath(convID)
	var rec ToolTimingRecord
	if err := core.ReadJSONSafe(activePath, &rec); err != nil || rec.ToolName != in.ToolCall.Name {
		rec = ToolTimingRecord{
			ToolID:     in.ToolCall.ID,
			ToolName:   in.ToolCall.Name,
			StepIdx:    in.StepIdx,
			TargetPath: extractHookToolPath(in.ToolCall.Args),
			StartedAt:  now,
		}
	}
	_ = os.Remove(activePath)

	rec.EndedAt = now
	if d := now.Sub(rec.StartedAt).Milliseconds(); d >= 0 {
		rec.DurationMs = d
	}
	rec.HasError = strings.TrimSpace(in.Error) != ""
	if rec.TargetPath == "" {
		rec.TargetPath = extractHookToolPath(in.ToolCall.Args)
	}

	recordTouchedFileAndTiming(convID, rec, now)
	return core.NewEmptyHookOutput()
}

func handleStop(in *core.HookInput) core.HookOutput {
	now := time.Now().UTC()
	convID := resolveConvID(in)
	_ = os.Remove(activeToolTimingPath(convID))
	touchLatestSession(convID, in, now)
	return core.NewStopHookOutput()
}

func activeToolTimingPath(convID string) string {
	return filepath.Join(core.CacheDir(), "hook-active-tool-"+core.SanitizeID(convID)+".json")
}

// TouchedFilesPath returns the path where PostToolUse records written/edited file paths
// and recent tool timings for convID.
func TouchedFilesPath(convID string) string {
	return filepath.Join(core.CheckpointsDir(convID), "touched-files.json")
}

func recordTouchedFileAndTiming(convID string, rec ToolTimingRecord, now time.Time) {
	path := TouchedFilesPath(convID)
	var log TouchedFilesLog
	if err := core.ReadJSONSafe(path, &log); err != nil {
		log = TouchedFilesLog{
			ConversationID: convID,
		}
	}
	if log.ConversationID == "" {
		log.ConversationID = convID
	}

	if isWriteToolName(rec.ToolName) && rec.TargetPath != "" && !rec.HasError {
		clean := filepath.Clean(rec.TargetPath)
		exists := false
		for _, p := range log.Paths {
			if p == clean {
				exists = true
				break
			}
		}
		if !exists {
			log.Paths = append(log.Paths, clean)
			if len(log.Paths) > 200 {
				log.Paths = append([]string(nil), log.Paths[len(log.Paths)-200:]...)
			}
		}
	}

	log.RecentTimings = append(log.RecentTimings, rec)
	if len(log.RecentTimings) > 24 {
		log.RecentTimings = append([]ToolTimingRecord(nil), log.RecentTimings[len(log.RecentTimings)-24:]...)
	}
	log.UpdatedAt = now
	_ = core.WriteJSONCompactAtomic(path, &log)
}

func isWriteToolName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "write_file", "edit_file", "create_file", "multi_edit_file", "replace_file_content":
		return true
	default:
		return false
	}
}

func extractHookToolPath(args map[string]any) string {
	if len(args) == 0 {
		return ""
	}
	for _, k := range []string{"Path", "path", "TargetFile", "FilePath", "file_path"} {
		if raw, ok := args[k]; ok {
			if s, okStr := raw.(string); okStr && strings.TrimSpace(s) != "" {
				return strings.Trim(strings.TrimSpace(s), `"`)
			}
		}
	}
	return ""
}

func consumeStagedManifestFallback(convID string) []core.StagedMediaItem {
	manifestPath := core.StagedManifestPath(convID)
	var raw json.RawMessage
	if err := core.ReadJSONSafe(manifestPath, &raw); err != nil || len(raw) == 0 {
		return nil
	}

	trimmed := bytes.TrimSpace(raw)
	isArray := len(trimmed) > 0 && trimmed[0] == '['
	var all []core.StagedMediaItem

	if isArray {
		if err := json.Unmarshal(trimmed, &all); err != nil {
			return nil
		}
	} else {
		var wrapper struct {
			Items  []core.StagedMediaItem `json:"items"`
			Staged []core.StagedMediaItem `json:"staged"`
		}
		if err := json.Unmarshal(trimmed, &wrapper); err != nil {
			return nil
		}
		if len(wrapper.Items) > 0 {
			all = wrapper.Items
		} else {
			all = wrapper.Staged
		}
	}

	if len(all) == 0 {
		return nil
	}

	var remaining []core.StagedMediaItem
	for _, item := range all {
		if item.Pinned {
			item.Index = len(remaining) + 1
			remaining = append(remaining, item)
		}
	}

	if len(remaining) == 0 {
		_ = os.Remove(manifestPath)
	} else if isArray {
		_ = core.WriteJSONAtomic(manifestPath, remaining)
	} else {
		_ = core.WriteJSONAtomic(manifestPath, map[string]any{"items": remaining})
	}
	return all
}

func formatStagedMediaInjection(items []core.StagedMediaItem) (userMarkdown, promptMessage string) {
	var mdBadges []string
	var promptLines []string
	promptLines = append(promptLines, "[Antigravity HUD Staged Attachments]")
	promptLines = append(promptLines, "The user staged the following media files for this turn (inspect them with read_file as needed):")

	for i, item := range items {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = filepath.Base(item.Path)
		}
		dim := ""
		if item.Width > 0 && item.Height > 0 {
			dim = fmt.Sprintf("%dx%d · ", item.Width, item.Height)
		}
		sizeLabel := formatBytesShort(item.Bytes)
		mdBadges = append(mdBadges, fmt.Sprintf("`%s` (%s%s)", name, dim, sizeLabel))

		loc := item.Path
		if loc == "" {
			loc = item.URI
		}
		mime := item.Mime
		if mime == "" {
			mime = "application/octet-stream"
		}
		promptLines = append(promptLines, fmt.Sprintf("%d. %s (%s, %s%s)", i+1, loc, mime, dim, sizeLabel))
	}

	userMarkdown = fmt.Sprintf("> **📎 HUD Attached (%d):** %s", len(items), strings.Join(mdBadges, " · "))
	promptMessage = strings.Join(promptLines, "\n")
	return userMarkdown, promptMessage
}

func formatBytesShort(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1fMB", float64(b)/float64(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%dKB", b>>10)
	case b > 0:
		return fmt.Sprintf("%dB", b)
	default:
		return "0B"
	}
}

func resolveContextUsageMetrics(convID string, in *core.HookInput, cfg core.Config, explicitPct *float64) (usedPct float64, estTurns int, autoCompactPct float64) {
	autoCompactPct = telemetry.ResolveAutoCompactThresholdPct(cfg)
	estTurns = -1

	var cachedSnap core.HudSnapshot
	var snapStatus *core.StatusLineData
	if err := core.ReadJSONSafe(core.SnapshotCachePath(convID), &cachedSnap); err == nil {
		snapStatus = cachedSnap.Status
		if cachedSnap.Transcript.EstTurnsToCompact >= 0 {
			estTurns = cachedSnap.Transcript.EstTurnsToCompact
		}
	}

	if explicitPct != nil && *explicitPct > 0 {
		usedPct = *explicitPct
	} else if snapStatus != nil && snapStatus.ContextWindow != nil {
		cw := snapStatus.ContextWindow
		if cw.UsedPercentage != nil && *cw.UsedPercentage > 0 {
			usedPct = *cw.UsedPercentage
		} else if cw.ContextWindowSize > 0 && cw.CurrentUsage != nil {
			u := cw.CurrentUsage
			total := u.InputTokens + u.CacheReadInputTokens + u.CacheCreationInputTokens + u.OutputTokens
			usedPct = (float64(total) / float64(cw.ContextWindowSize)) * 100.0
		}
	}

	// Also tail transcript to get fresh EstTurnsToCompact (or fallback usedPct when snapshot wasn't written yet).
	tPath := resolveTranscriptPath(convID, in)
	if tPath != "" {
		ts, err := telemetry.TailTranscript(convID, tPath, snapStatus, cfg)
		if err == nil {
			if ts.EstTurnsToCompact >= 0 {
				estTurns = ts.EstTurnsToCompact
			}
			if ts.AutoCompactThresholdPct > 0 {
				autoCompactPct = ts.AutoCompactThresholdPct
			}
		}
	}

	return usedPct, estTurns, autoCompactPct
}

func checkAndRecordCompactionWarning(convID string, usedPct, warnThreshold, autoCompactPct float64, estTurns int, now time.Time) (core.HookInjectedStep, bool) {
	if usedPct <= 0 || warnThreshold <= 0 {
		return core.HookInjectedStep{}, false
	}

	statePath := core.SessionStatePath(convID)
	var ui core.SessionUIState
	if err := core.ReadJSONSafe(statePath, &ui); err != nil {
		ui = core.SessionUIState{
			ConversationID: convID,
			OpenDrawer:     core.DrawerNone,
		}
	}

	// Reset CompactWarned if the user ran /compact and context dropped cleanly below hysteresis threshold.
	if ui.CompactWarned && usedPct < warnThreshold-10.0 {
		ui.CompactWarned = false
		ui.UpdatedAt = now
		_ = core.WriteJSONCompactAtomic(statePath, &ui)
		return core.HookInjectedStep{}, false
	}

	if usedPct < warnThreshold || ui.CompactWarned {
		return core.HookInjectedStep{}, false
	}

	ui.ConversationID = convID
	ui.CompactWarned = true
	ui.UpdatedAt = now
	_ = core.WriteJSONCompactAtomic(statePath, &ui)

	turnsHint := ""
	if estTurns > 0 {
		turnsHint = fmt.Sprintf(" (~%d turns until auto-compact at %.0f%%)", estTurns, autoCompactPct)
	} else if estTurns == 0 {
		turnsHint = fmt.Sprintf(" (at/above %.0f%% auto-compact threshold)", autoCompactPct)
	}

	md := fmt.Sprintf(
		"> **⚡ HUD Context Alert (%.1f%% used)%s:** Run `/compact` to summarize context cleanly or `/img` to prune large session media.",
		usedPct,
		turnsHint,
	)
	zeroTok := core.NewUserMarkdownHookOutput(md, "")
	if len(zeroTok.InjectSteps) > 0 {
		return zeroTok.InjectSteps[0], true
	}
	return core.HookInjectedStep{}, false
}
