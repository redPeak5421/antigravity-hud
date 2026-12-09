package hooks

import (
	"cmp"; "context"; "encoding/json"; "fmt"; "io"; "os"; "path/filepath"; "slices"; "strings"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/telemetry"
)

type HooksDeps struct { CreateCheckpoint func(convID, projectDir, prompt string) (*core.CheckpointEntry, error); ConsumeStagedMedia func(convID string) ([]core.StagedMediaItem, error); Config *core.Config; ContextUsedPct *float64 }
type ToolTimingRecord struct { ToolID string `json:"tool_id,omitempty"`; ToolName string `json:"tool_name"`; StepIdx int `json:"step_idx,omitempty"`; TargetPath string `json:"target_path,omitempty"`; StartedAt time.Time `json:"started_at"`; EndedAt time.Time `json:"ended_at,omitempty"`; DurationMs int64 `json:"duration_ms,omitempty"`; HasError bool `json:"has_error,omitempty"` }
type TouchedFilesLog struct { ConversationID string `json:"conversation_id"`; Paths []string `json:"paths"`; RecentTimings []ToolTimingRecord `json:"recent_timings,omitempty"`; UpdatedAt time.Time `json:"updated_at"` }

var (
	eventAliases = map[string]string{"session-start": "session-start", "sessionstart": "session-start", "pre-invocation": "pre-invocation", "preinvocation": "pre-invocation", "user-prompt-submit": "pre-invocation", "userpromptsubmit": "pre-invocation", "post-invocation": "post-invocation", "postinvocation": "post-invocation", "pre-tool": "pre-tool", "pre-tool-use": "pre-tool", "pretooluse": "pre-tool", "post-tool": "post-tool", "post-tool-use": "post-tool", "posttooluse": "post-tool", "stop": "stop"}
	writeTools   = []string{"write_file", "edit_file", "create_file", "multi_edit_file", "replace_file_content"}; pathArgKeys = []string{"Path", "path", "TargetFile", "FilePath", "file_path"}
)

func TouchedFilesPath(convID string) string { return filepath.Join(core.CheckpointsDir(convID), "touched-files.json") }
func activeToolPath(convID string) string   { return filepath.Join(core.CacheDir(), "hook-active-tool-"+core.SanitizeID(convID)+".json") }
func normEvent(a, b string) string { s := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(cmp.Or(strings.TrimSpace(a), b)), "_", "-")); return cmp.Or(eventAliases[s], s) }
func fallbackOut(ev string) core.HookOutput { if ev == "pre-tool" { return core.NewAllowHookOutput() }; if ev == "stop" { return core.NewStopHookOutput() }; return core.NewEmptyHookOutput() }
func RunCLI(ctx context.Context, event string, r io.Reader, w io.Writer, deps HooksDeps) (err error) {
	defer func() { if recover() != nil && w != nil { defer func() { _ = recover() }(); _ = json.NewEncoder(w).Encode(fallbackOut(normEvent(event, ""))); err = nil } }()
	in, _ := core.ParseHookStdin(r); if w != nil { return json.NewEncoder(w).Encode(Dispatch(ctx, event, in, deps)) }; Dispatch(ctx, event, in, deps); return nil
}
func Dispatch(ctx context.Context, event string, in *core.HookInput, deps HooksDeps) (out core.HookOutput) {
	if in == nil { in = &core.HookInput{} }; ev := normEvent(event, in.HookEventName); defer func() { if recover() != nil { out = fallbackOut(ev) } }()
	now, wrapID := time.Now().UTC(), strings.TrimSpace(os.Getenv("AGY_HUD_WRAP_ID"))
	convID := cmp.Or(in.EffectiveConversationID(), strings.TrimSpace(os.Getenv("ANTIGRAVITY_CONVERSATION_ID")))
	if convID == "" { if wrapID != "" { convID = "pending-" + core.SanitizeID(wrapID) } else { convID = "default" } }
	tPath := strings.TrimSpace(in.TranscriptPath); if tPath == "" && !core.IsEphemeralSessionID(convID) { tPath = core.TranscriptPath(convID) }
	touchLatest := func() {
		ptr := core.LatestSessionPointer{ConversationID: convID, SessionID: convID, ProjectDir: in.EffectiveProjectDir(), TranscriptPath: tPath, UpdatedAt: now}
		if !core.IsEphemeralSessionID(convID) { _ = core.WriteJSONCompactAtomic(core.LatestSessionPointerPath(), &ptr) }
		if wrapID != "" { var cur core.LatestSessionPointer; if wp := core.WrapSessionPointerPath(wrapID); !core.IsEphemeralSessionID(convID) || core.ReadJSONSafe(wp, &cur) != nil || core.IsEphemeralSessionID(cur.ConversationID) { _ = core.WriteJSONCompactAtomic(wp, &ptr) } }
	}
	switch ev {
	case "session-start":
		sp := core.SessionStatePath(convID); var ui core.SessionUIState; ex := core.ReadJSONSafe(sp, &ui) == nil; if ex && telemetry.IsUserConfigNewer(ui, sp) { ui.ActivePreset, ui.ActiveTheme, ui.ActiveLanguage = "", "", "" }
		if !ex || ui.ConversationID == "" || wrapID == "" || ui.WrapID != wrapID { ui.OpenDrawer, ui.PreviewMediaID = core.DrawerNone, "" }; ui.ConversationID, ui.WrapID, ui.UpdatedAt = convID, wrapID, now; _ = core.WriteJSONCompactAtomic(sp, &ui); telemetry.InvalidateUICache(convID)
		if ui.OpenDrawer == core.DrawerNone { var sn core.HudSnapshot; cp := core.SnapshotCachePath(convID); if core.ReadJSONSafe(cp, &sn) == nil && (sn.UI.OpenDrawer != core.DrawerNone || sn.UI.PreviewMediaID != "") { sn.UI.OpenDrawer, sn.UI.PreviewMediaID = core.DrawerNone, ""; _ = core.WriteJSONCompactAtomic(cp, &sn) } }; touchLatest()
	case "post-invocation": touchLatest()
	case "stop": _ = os.Remove(activeToolPath(convID)); touchLatest(); return core.NewStopHookOutput()
	case "pre-tool": if in.ToolCall != nil && in.ToolCall.Name != "" { _ = core.WriteJSONCompactAtomic(activeToolPath(convID), &ToolTimingRecord{ToolID: in.ToolCall.ID, ToolName: in.ToolCall.Name, StepIdx: in.StepIdx, TargetPath: toolPath(in.ToolCall.Args), StartedAt: now}) }; return core.NewAllowHookOutput()
	case "post-tool":
		if in.ToolCall != nil && in.ToolCall.Name != "" {
			ap := activeToolPath(convID); var rec ToolTimingRecord; if core.ReadJSONSafe(ap, &rec) != nil || rec.ToolName != in.ToolCall.Name { rec = ToolTimingRecord{ToolID: in.ToolCall.ID, ToolName: in.ToolCall.Name, StepIdx: in.StepIdx, StartedAt: now} }
			_ = os.Remove(ap); rec.EndedAt, rec.DurationMs, rec.HasError, rec.TargetPath = now, max(now.Sub(rec.StartedAt).Milliseconds(), 0), strings.TrimSpace(in.Error) != "", cmp.Or(rec.TargetPath, toolPath(in.ToolCall.Args))
			var log TouchedFilesLog; tp := TouchedFilesPath(convID); _ = core.ReadJSONSafe(tp, &log); log.ConversationID, log.UpdatedAt = cmp.Or(log.ConversationID, convID), now
			if !rec.HasError && rec.TargetPath != "" && slices.Contains(writeTools, strings.ToLower(strings.TrimSpace(rec.ToolName))) { if p := filepath.Clean(rec.TargetPath); !slices.Contains(log.Paths, p) { log.Paths = append(log.Paths, p); log.Paths = log.Paths[max(0, len(log.Paths)-200):] } }
			log.RecentTimings = append(log.RecentTimings, rec); log.RecentTimings = log.RecentTimings[max(0, len(log.RecentTimings)-24):]; _ = core.WriteJSONCompactAtomic(tp, &log)
		}
	case "pre-invocation":
		touchLatest(); cfg := core.DefaultConfig(); if deps.Config != nil { cfg = *deps.Config }
		if proj := in.EffectiveProjectDir(); deps.CreateCheckpoint != nil && cfg.Checkpoints.AutoCheckpoint && proj != "" { _, _ = deps.CreateCheckpoint(convID, proj, in.LastUserInput) }
		var steps []core.HookInjectedStep; if staged := consumeStaged(convID, deps.ConsumeStagedMedia); len(staged) > 0 { steps = append(steps, formatMediaStep(staged).InjectSteps...) }
		if s, ok := checkCompactWarn(convID, tPath, cfg, deps.ContextUsedPct, now); ok { steps = append(steps, s) }; return core.HookOutput{InjectSteps: steps}
	}
	return core.NewEmptyHookOutput()
}
func toolPath(args map[string]any) string { for _, k := range pathArgKeys { if s, ok := args[k].(string); ok && strings.TrimSpace(s) != "" { return strings.Trim(strings.TrimSpace(s), `"`) } }; return "" }
func consumeStaged(convID string, fn func(string) ([]core.StagedMediaItem, error)) []core.StagedMediaItem {
	if fn != nil { items, _ := fn(convID); return items }; mp := core.StagedManifestPath(convID); var raw json.RawMessage; if core.ReadJSONSafe(mp, &raw) != nil || len(raw) == 0 { return nil }
	var w struct{ Items, Staged []core.StagedMediaItem }; isArr := raw[0] == '['; if isArr { _ = json.Unmarshal(raw, &w.Items) } else { _ = json.Unmarshal(raw, &w) }
	all := append(w.Items, w.Staged...); var rem []core.StagedMediaItem; for _, it := range all { if it.Pinned { it.Index = len(rem) + 1; rem = append(rem, it) } }
	if len(rem) == 0 { _ = os.Remove(mp) } else if isArr { _ = core.WriteJSONAtomic(mp, rem) } else { _ = core.WriteJSONAtomic(mp, map[string]any{"items": rem}) }; return all
}
func formatMediaStep(items []core.StagedMediaItem) core.HookOutput {
	badges, lines := make([]string, 0, len(items)), []string{"[Antigravity HUD Staged Attachments]", "The user staged the following media files for this turn (inspect them with read_file as needed):"}
	for i, it := range items {
		sz := fmt.Sprintf("%dB", max(it.Bytes, 0)); if it.Bytes >= 1<<20 { sz = fmt.Sprintf("%.1fMB", float64(it.Bytes)/(1<<20)) } else if it.Bytes >= 1<<10 { sz = fmt.Sprintf("%dKB", it.Bytes>>10) }
		dim := ""; if it.Width > 0 && it.Height > 0 { dim = fmt.Sprintf("%dx%d · ", it.Width, it.Height) }
		badges = append(badges, fmt.Sprintf("`%s` (%s%s)", cmp.Or(strings.TrimSpace(it.Name), filepath.Base(it.Path)), dim, sz)); lines = append(lines, fmt.Sprintf("%d. %s (%s, %s%s)", i+1, cmp.Or(it.Path, it.URI), cmp.Or(it.Mime, "application/octet-stream"), dim, sz))
	}
	return core.NewUserMarkdownHookOutput(fmt.Sprintf("> **📎 HUD Attached (%d):** %s", len(items), strings.Join(badges, " · ")), strings.Join(lines, "\n"))
}
func checkCompactWarn(convID, tPath string, cfg core.Config, explicitPct *float64, now time.Time) (core.HookInjectedStep, bool) {
	autoPct, estTurns, usedPct := telemetry.ResolveAutoCompactThresholdPct(cfg), -1, 0.0; var snap core.HudSnapshot
	if core.ReadJSONSafe(core.SnapshotCachePath(convID), &snap) == nil && snap.Transcript.EstTurnsToCompact >= 0 { estTurns = snap.Transcript.EstTurnsToCompact }
	if explicitPct != nil && *explicitPct > 0 { usedPct = *explicitPct } else if snap.Status != nil && snap.Status.ContextWindow != nil { cw := snap.Status.ContextWindow; if cw.UsedPercentage != nil && *cw.UsedPercentage > 0 { usedPct = *cw.UsedPercentage } else if cw.ContextWindowSize > 0 && cw.CurrentUsage != nil { u := cw.CurrentUsage; usedPct = float64(u.InputTokens+u.CacheReadInputTokens+u.CacheCreationInputTokens+u.OutputTokens) / float64(cw.ContextWindowSize) * 100 } }
	if tPath != "" { if ts, err := telemetry.TailTranscript(convID, tPath, snap.Status, cfg); err == nil { if ts.EstTurnsToCompact >= 0 { estTurns = ts.EstTurnsToCompact }; if ts.AutoCompactThresholdPct > 0 { autoPct = ts.AutoCompactThresholdPct } } }
	warnPct := min(max(autoPct-5, 50), 95); if usedPct <= 0 { return core.HookInjectedStep{}, false }; sp := core.SessionStatePath(convID); ui, _ := core.ReadJSONOptional(sp, core.SessionUIState{ConversationID: convID, OpenDrawer: core.DrawerNone})
	if ui.CompactWarned && usedPct < warnPct-10 { ui.CompactWarned, ui.UpdatedAt = false, now; _ = core.WriteJSONCompactAtomic(sp, &ui); return core.HookInjectedStep{}, false }
	if usedPct < warnPct || ui.CompactWarned { return core.HookInjectedStep{}, false }; ui.ConversationID, ui.CompactWarned, ui.UpdatedAt = convID, true, now; _ = core.WriteJSONCompactAtomic(sp, &ui)
	hint := ""; if estTurns > 0 { hint = fmt.Sprintf(" (~%d turns until auto-compact at %.0f%%)", estTurns, autoPct) } else if estTurns == 0 { hint = fmt.Sprintf(" (at/above %.0f%% auto-compact threshold)", autoPct) }
	return core.NewUserMarkdownHookOutput(fmt.Sprintf("> **⚡ HUD Context Alert (%.1f%% used)%s:** Run `/compact` to summarize context cleanly or `/img` to prune large session media.", usedPct, hint), "").InjectSteps[0], true
}
