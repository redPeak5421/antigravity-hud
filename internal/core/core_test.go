package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseStatusLineStdinFullPayload(t *testing.T) {
	raw := `{
	  "cwd": "/Users/dev/antigravity-hud",
	  "session_id": "sess-123",
	  "conversation_id": "871432cd-1bef-42e7-9122-ba8e677c5680",
	  "conversation_title": "Build antigravity-hud plugin",
	  "transcript_path": "/tmp/brain/871432cd/.system_generated/logs/transcript.jsonl",
	  "model": {
	    "id": "gemini-4-carbon-medium",
	    "display_name": "Gemini 4 Carbon (Medium)",
	    "effort": "medium"
	  },
	  "workspace": {
	    "current_dir": "/Users/dev/antigravity-hud/internal",
	    "project_dir": "/Users/dev/antigravity-hud"
	  },
	  "version": "1.5.23",
	  "context_window": {
	    "total_input_tokens": 58420,
	    "total_output_tokens": 8190,
	    "context_window_size": 1048576,
	    "used_percentage": 6.4,
	    "remaining_percentage": 93.6,
	    "current_usage": {
	      "input_tokens": 2473,
	      "output_tokens": 1800,
	      "cache_creation_input_tokens": 0,
	      "cache_read_input_tokens": 25635
	    }
	  },
	  "exceeds_200k_tokens": false,
	  "agent": { "name": "architect" },
	  "product": "antigravity",
	  "quota": {
	    "gemini-pro": {
	      "remaining_fraction": 0.82,
	      "remaining_amount": 500,
	      "reset_time": "2026-12-04T07:00:00Z",
	      "reset_in_seconds": 13200,
	      "disabled": false
	    }
	  },
	  "banked_resets": {
	    "total_remaining": 3,
	    "claimable_count": 1,
	    "soonest_expire_time": "2026-12-10T00:00:00Z"
	  },
	  "agent_state": "tool_use",
	  "vcs": {
	    "type": "git",
	    "branch": "main",
	    "client": "",
	    "dirty": true
	  },
	  "cycle_mode": "auto",
	  "sandbox": {
	    "enabled": true,
	    "allow_network": false
	  },
	  "subagents": [
	    {
	      "name": "agy-researcher",
	      "role": "worker",
	      "model": "Gemini 4 Carbon (Medium)",
	      "status": "running"
	    }
	  ],
	  "artifact_count": 2,
	  "plan_tier": "Google AI Pro",
	  "email": "user@example.com",
	  "pending_input_count": 1,
	  "tool_confirmation_pending": true,
	  "task_count": 3,
	  "terminal_width": 142,
	  "battle": {
	    "status": "active",
	    "focused_arm": 1
	  },
	  "vim": {
	    "mode": "INSERT"
	  },
	  "cost": {
	    "total_usd": 0.0842,
	    "subagent_usd": 0.0315,
	    "estimated": true
	  }
	}`

	data, err := ParseStatusLineStdin(strings.NewReader("\xef\xbb\xbf" + raw))
	if err != nil {
		t.Fatalf("ParseStatusLineStdin failed: %v", err)
	}
	if got := data.EffectiveSessionID(); got != "871432cd-1bef-42e7-9122-ba8e677c5680" {
		t.Fatalf("EffectiveSessionID = %q", got)
	}
	if got := data.EffectiveProjectDir(); got != "/Users/dev/antigravity-hud" {
		t.Fatalf("EffectiveProjectDir = %q", got)
	}
	if got := data.EffectiveCurrentDir(); got != "/Users/dev/antigravity-hud/internal" {
		t.Fatalf("EffectiveCurrentDir = %q", got)
	}
	if !data.IsActiveTurn() {
		t.Fatalf("expected IsActiveTurn=true for agent_state=%q", data.AgentState)
	}
	if data.TerminalWidth != 142 || data.TaskCount != 3 || !data.ToolConfirmationPending {
		t.Fatalf("unexpected scalar fields: width=%d tasks=%d confirm=%v", data.TerminalWidth, data.TaskCount, data.ToolConfirmationPending)
	}
	if data.Model == nil || data.Model.Effort != "medium" {
		t.Fatalf("unexpected model: %+v", data.Model)
	}
	if data.ContextWindow == nil || data.ContextWindow.CurrentUsage == nil || data.ContextWindow.CurrentUsage.CacheReadInputTokens != 25635 {
		t.Fatalf("unexpected context_window: %+v", data.ContextWindow)
	}
	bucket, ok := data.Quota["gemini-pro"]
	if !ok || bucket.RemainingFraction == nil || *bucket.RemainingFraction < 0.81 || bucket.ResetInSeconds == nil || *bucket.ResetInSeconds != 13200 {
		t.Fatalf("unexpected quota bucket: %+v", bucket)
	}
	if data.BankedResets == nil || data.BankedResets.TotalRemaining != 3 {
		t.Fatalf("unexpected banked_resets: %+v", data.BankedResets)
	}
	if data.Vim == nil || data.Vim.Mode != "INSERT" {
		t.Fatalf("unexpected vim: %+v", data.Vim)
	}
	if data.Cost == nil || data.Cost.TotalUSD != 0.0842 {
		t.Fatalf("unexpected cost: %+v", data.Cost)
	}

	// Empty stdin should return non-nil zero struct without error.
	empty, err := ParseStatusLineStdin(strings.NewReader("   \n"))
	if err != nil || empty == nil {
		t.Fatalf("expected clean empty parse, got %+v, err=%v", empty, err)
	}
}

func TestHookInputAndZeroTokenUserMarkdownOutput(t *testing.T) {
	hookJSON := `{
	  "conversationId": "conv-abc",
	  "rootConversationId": "root-xyz",
	  "workspacePaths": ["/repo/project"],
	  "hookEventName": "PreToolUse",
	  "stepIdx": 7,
	  "toolCall": {
	    "id": "call-1",
	    "name": "edit_file",
	    "args": {"Path": "/repo/project/main.go"}
	  }
	}`
	in, err := ParseHookStdin(strings.NewReader(hookJSON))
	if err != nil {
		t.Fatalf("ParseHookStdin failed: %v", err)
	}
	if in.EffectiveConversationID() != "conv-abc" || in.EffectiveProjectDir() != "/repo/project" {
		t.Fatalf("unexpected helpers: conv=%q proj=%q", in.EffectiveConversationID(), in.EffectiveProjectDir())
	}
	if in.ToolCall == nil || in.ToolCall.Name != "edit_file" {
		t.Fatalf("unexpected toolCall: %+v", in.ToolCall)
	}

	// Verify zero-token user_markdown serialization keeps `"systemMessage":""`.
	out := NewUserMarkdownHookOutput("### HUD Alert\nContext at 82%", "")
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("json.Marshal(HookOutput) failed: %v", err)
	}
	serialized := string(b)
	if !strings.Contains(serialized, `"systemMessage":""`) {
		t.Fatalf("expected explicit empty systemMessage for zero-token injection, got: %s", serialized)
	}
	if !strings.Contains(serialized, `"user_markdown":"### HUD Alert\nContext at 82%"`) {
		t.Fatalf("expected user_markdown metadata, got: %s", serialized)
	}

	allowBytes, _ := json.Marshal(NewAllowHookOutput())
	if string(allowBytes) != `{"decision":"allow"}` {
		t.Fatalf("unexpected allow output: %s", string(allowBytes))
	}
}

func TestConfigPresetsAndCycling(t *testing.T) {
	def := DefaultConfig()
	if def.Preset != PresetStandard || def.Display.BarStyle != BarStyleSmooth ||
		def.OSC8Links || def.OSC8Actions ||
		def.Display.ShowClipboard || def.Display.ShowRecentScreenshots {
		t.Fatalf("unexpected DefaultConfig: %+v", def)
	}

	// All 4 presets must default to zero OSC 8 hyperlinks/actions and zero unpasted clipboard/screenshot probing.
	for _, p := range []Preset{PresetZen, PresetCompact, PresetStandard, PresetFull} {
		pc := PresetConfig(p)
		if pc.OSC8Links || pc.OSC8Actions || pc.Display.ShowClipboard || pc.Display.ShowRecentScreenshots {
			t.Fatalf("PresetConfig(%q) leaked OSC8 or unpasted probing defaults: osc8=%v/%v clip=%v shot=%v",
				p, pc.OSC8Links, pc.OSC8Actions, pc.Display.ShowClipboard, pc.Display.ShowRecentScreenshots)
		}
	}

	// Custom theme/colors should survive preset switching.
	def.Theme = "catppuccin"
	def.Colors.Accent = "#cba6f7"

	zen := ApplyPreset(def, PresetZen)
	if zen.Preset != PresetZen || zen.Display.ShowQuota || zen.Display.ShowCost || zen.Theme != "catppuccin" || zen.Colors.Accent != "#cba6f7" {
		t.Fatalf("unexpected zen preset overlay: %+v", zen)
	}

	full := ApplyPreset(zen, PresetFull)
	if full.Preset != PresetFull || !full.Display.ShowTokenBreakdown || !full.Display.ShowConfigCounts || !full.Display.ShowThemePill {
		t.Fatalf("unexpected full preset overlay: %+v", full)
	}

	std := ApplyPreset(full, PresetStandard)
	if std.Preset != PresetStandard || std.Display.ShowTokenBreakdown || std.Theme != "catppuccin" {
		t.Fatalf("unexpected standard preset reset: %+v", std)
	}

	if NormalizePreset("minimal") != PresetZen || NormalizePreset("essential") != PresetStandard {
		t.Fatalf("legacy preset aliases failed")
	}
	// Preset cycling must strictly rotate Compact -> Standard -> Full -> Compact (never Zen),
	// and clicking NextPreset from Zen must recover straight to Standard.
	if NextPreset(PresetCompact) != PresetStandard ||
		NextPreset(PresetStandard) != PresetFull ||
		NextPreset(PresetFull) != PresetCompact ||
		NextPreset(PresetZen) != PresetStandard {
		t.Fatalf("unexpected NextPreset cycle: compact->%s standard->%s full->%s zen->%s",
			NextPreset(PresetCompact), NextPreset(PresetStandard), NextPreset(PresetFull), NextPreset(PresetZen))
	}
	for _, p := range PresetCycleOrder {
		if p == PresetZen {
			t.Fatalf("PresetCycleOrder must not include PresetZen: %v", PresetCycleOrder)
		}
	}
	if NextTheme("antigravity") != "grok-neon" {
		t.Fatalf("unexpected NextTheme cycle")
	}
}

func TestLanguageConfigNormalizationCyclingAndPresetPreservation(t *testing.T) {
	def := DefaultConfig()
	if def.Language != "en" {
		t.Fatalf("DefaultConfig().Language = %q, want %q", def.Language, "en")
	}

	wantOrder := []string{"en", "zh-CN", "zh-TW", "ja", "ko", "ru", "fr", "de"}
	if len(BuiltInLanguages) != len(wantOrder) {
		t.Fatalf("BuiltInLanguages len = %d, want %d", len(BuiltInLanguages), len(wantOrder))
	}
	for i, w := range wantOrder {
		if BuiltInLanguages[i] != w {
			t.Fatalf("BuiltInLanguages[%d] = %q, want %q", i, BuiltInLanguages[i], w)
		}
	}

	aliases := map[string]string{
		"":            "en",
		"   ":         "en",
		"en":          "en",
		"EN":          "en",
		"en-US":       "en",
		"unknown":     "en",
		"es":          "en",
		"zh":          "zh-CN",
		"ZH":          "zh-CN",
		"zh-CN":       "zh-CN",
		"zh_CN":       "zh-CN",
		"zh_CN.UTF-8": "zh-CN",
		"zh-Hans":     "zh-CN",
		"cn":          "zh-CN",
		"zh-SG":       "zh-CN",
		"zh-TW":       "zh-TW",
		"zh_TW":       "zh-TW",
		"zh-Hant":     "zh-TW",
		"tw":          "zh-TW",
		"hk":          "zh-TW",
		"zh-HK":       "zh-TW",
		"ja":          "ja",
		"jp":          "ja",
		"JP":          "ja",
		"ja-JP":       "ja",
		"ko":          "ko",
		"kr":          "ko",
		"ko-KR":       "ko",
		"ru":          "ru",
		"ru-RU":       "ru",
		"fr":          "fr",
		"fr-FR":       "fr",
		"de":          "de",
		"de-DE":       "de",
	}
	for raw, want := range aliases {
		if got := NormalizeLanguage(raw); got != want {
			t.Errorf("NormalizeLanguage(%q) = %q, want %q", raw, got, want)
		}
	}

	// Verify NextLanguage cycles through all 8 BuiltInLanguages and wraps back to "en".
	cur := "en"
	for i := 0; i < len(wantOrder); i++ {
		next := NextLanguage(cur)
		wantNext := wantOrder[(i+1)%len(wantOrder)]
		if next != wantNext {
			t.Fatalf("NextLanguage(%q) = %q, want %q", cur, next, wantNext)
		}
		cur = next
	}
	if got := NextLanguage("zh_CN"); got != "zh-TW" {
		t.Fatalf("NextLanguage(zh_CN) = %q, want zh-TW", got)
	}

	// Verify ApplyPreset preserves Language across all 4 presets.
	custom := DefaultConfig()
	custom.Language = "ja"
	for _, p := range []Preset{PresetZen, PresetCompact, PresetStandard, PresetFull} {
		applied := ApplyPreset(custom, p)
		if applied.Language != "ja" {
			t.Fatalf("ApplyPreset(%q) dropped Language: got %q, want ja", p, applied.Language)
		}
	}
}

func TestModelsRectAndSnapshotSerialization(t *testing.T) {
	r := Rect{X: 10, Y: 1, W: 14, H: 1, ID: "pill.context", ActionURI: "agy-hud://drawer/context"}
	if !r.Contains(10, 1) || !r.Contains(23, 1) || r.Contains(24, 1) || r.Contains(10, 0) {
		t.Fatalf("Rect.Contains bounds check failed for %+v", r)
	}
	if !DrawerQuota.IsValid() {
		t.Fatalf("expected DrawerQuota to be valid")
	}
	foundQuota := false
	for _, d := range AllDrawerKinds {
		if d == DrawerQuota {
			foundQuota = true
		}
		if !d.IsValid() {
			t.Fatalf("expected DrawerKind %q to be valid", d)
		}
	}
	if !foundQuota {
		t.Fatalf("expected DrawerQuota in AllDrawerKinds: %v", AllDrawerKinds)
	}
	if DrawerKind("bogus").IsValid() {
		t.Fatalf("expected bogus DrawerKind to be invalid")
	}

	now := time.Now().UTC().Truncate(time.Second)
	snap := HudSnapshot{
		GeneratedAt:    now,
		SessionID:      "s1",
		ConversationID: "c1",
		TerminalWidth:  120,
		Config:         DefaultConfig(),
		Transcript: TranscriptSummary{
			EstTurnsToCompact: 8,
			TurnTokenHistory:  []int{4200, 5100, 6800},
		},
		Git: GitSummary{
			Available: true,
			Branch:    "main",
			Dirty:     true,
		},
		StagedMedia: []StagedMediaItem{
			{ID: "img-1", Index: 1, Name: "bug.png", Path: "/tmp/bug.png", Mime: "image/png", Width: 1440, Height: 900, Bytes: 184320, EstTokens: 920, SHA256: "deadbeef", CreatedAt: now},
		},
		Checkpoints: []CheckpointEntry{
			{Turn: 1, CommitSHA: "abc1234", Timestamp: now, PromptPreview: "Fix HUD width"},
		},
		Stashes: []StashEntry{
			{ID: "st-1", CreatedAt: now, Text: "Draft prompt"},
		},
		UI: SessionUIState{
			ActivePreset:   PresetStandard,
			ActiveLanguage: "zh-CN",
			OpenDrawer:     DrawerNone,
			PreviewMediaID: "up-shot.png",
			UpdatedAt:      now,
		},
	}

	b, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("HudSnapshot marshal failed: %v", err)
	}
	var roundtrip HudSnapshot
	if err := json.Unmarshal(b, &roundtrip); err != nil {
		t.Fatalf("HudSnapshot unmarshal failed: %v", err)
	}
	if len(roundtrip.StagedMedia) != 1 || roundtrip.StagedMedia[0].Width != 1440 ||
		roundtrip.Transcript.EstTurnsToCompact != 8 || roundtrip.UI.PreviewMediaID != "up-shot.png" ||
		roundtrip.UI.ActiveLanguage != "zh-CN" {
		t.Fatalf("HudSnapshot roundtrip mismatch: %+v", roundtrip)
	}

	hm := PtyHitmap{
		SessionID:   "s1",
		WrapID:      "wrap-1",
		Width:       120,
		LineCount:   2,
		PlainLines:  []string{"line1", "line2"},
		StyledLines: []string{"\x1b[36mline1\x1b[0m", "\x1b[32mline2\x1b[0m"},
		UpdatedAt:   now,
	}
	hb, err := json.Marshal(hm)
	if err != nil {
		t.Fatalf("PtyHitmap marshal failed: %v", err)
	}
	var hmRT PtyHitmap
	if err := json.Unmarshal(hb, &hmRT); err != nil {
		t.Fatalf("PtyHitmap unmarshal failed: %v", err)
	}
	if len(hmRT.StyledLines) != 2 || hmRT.StyledLines[0] != "\x1b[36mline1\x1b[0m" {
		t.Fatalf("PtyHitmap StyledLines roundtrip mismatch: %+v", hmRT)
	}
}

func TestPathsAndAtomicIO(t *testing.T) {
	tmpPluginData := t.TempDir()
	tmpAppData := t.TempDir()
	tmpProject := t.TempDir()

	t.Setenv("AGY_HUD_DATA_DIR", "")
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("PLUGIN_DATA", tmpPluginData)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmpAppData)

	if got := DataDir(); got != filepath.Clean(tmpPluginData) {
		t.Fatalf("DataDir() = %q, want %q", got, tmpPluginData)
	}

	cfgPaths := ConfigPaths(tmpProject)
	if len(cfgPaths) != 4 {
		t.Fatalf("expected 4 ConfigPaths, got %d: %v", len(cfgPaths), cfgPaths)
	}

	// Verify traversal sanitization in BrainDir and SessionStatePath.
	malicious := "../../etc/passwd"
	brain := BrainDir(malicious)
	if !strings.HasPrefix(brain, filepath.Join(tmpAppData, "brain")+string(filepath.Separator)) {
		t.Fatalf("BrainDir escaped root: %q", brain)
	}
	statePath := SessionStatePath("conv-001")
	if filepath.Dir(statePath) != filepath.Join(tmpPluginData, "state") {
		t.Fatalf("unexpected SessionStatePath: %q", statePath)
	}
	wrapPtrPath := WrapSessionPointerPath("agy-hud-4242")
	if want := filepath.Join(tmpPluginData, "state", "wrap-agy-hud-4242.json"); wrapPtrPath != want {
		t.Fatalf("WrapSessionPointerPath = %q, want %q", wrapPtrPath, want)
	}
	if safeWrap := WrapSessionPointerPath(malicious); !strings.HasPrefix(safeWrap, filepath.Join(tmpPluginData, "state")+string(filepath.Separator)) {
		t.Fatalf("WrapSessionPointerPath escaped state dir: %q", safeWrap)
	}
	if got := PtyHitmapPath("agy-pty-99"); got != filepath.Join(tmpPluginData, "cache", "pty-hitmap-agy-pty-99.json") {
		t.Fatalf("PtyHitmapPath(agy-pty-99) = %q", got)
	}
	if got := PtyHitmapPath("   "); got != filepath.Join(tmpPluginData, "cache", "pty-hitmap-default.json") {
		t.Fatalf("PtyHitmapPath(empty) = %q", got)
	}
	if safeHit := PtyHitmapPath(malicious); !strings.HasPrefix(safeHit, filepath.Join(tmpPluginData, "cache")+string(filepath.Separator)) {
		t.Fatalf("PtyHitmapPath escaped cache dir: %q", safeHit)
	}

	// Test WriteJSONAtomic & ReadJSONSafe.
	payload := SessionUIState{
		ConversationID: "conv-001",
		ActivePreset:   PresetCompact,
		OpenDrawer:     DrawerContext,
		UpdatedAt:      time.Now().UTC().Truncate(time.Second),
	}
	if err := WriteJSONAtomic(statePath, payload); err != nil {
		t.Fatalf("WriteJSONAtomic failed: %v", err)
	}
	info, err := os.Stat(statePath)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected 0600 permissions, got %04o", perm)
	}

	var decoded SessionUIState
	if err := ReadJSONSafe(statePath, &decoded); err != nil {
		t.Fatalf("ReadJSONSafe failed: %v", err)
	}
	if decoded.ActivePreset != PresetCompact || decoded.OpenDrawer != DrawerContext {
		t.Fatalf("decoded mismatch: %+v", decoded)
	}

	// Missing file returns ErrNotExist via ReadJSONSafe, fallback via ReadJSONOptional.
	missingPath := filepath.Join(tmpPluginData, "does-not-exist.json")
	if err := ReadJSONSafe(missingPath, &decoded); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist, got %v", err)
	}
	optVal, ok := ReadJSONOptional(missingPath, PresetZen)
	if ok || optVal != PresetZen {
		t.Fatalf("expected fallback PresetZen and ok=false, got %v, %v", optVal, ok)
	}

	// Test AppendJSONL.
	jsonlPath := CheckpointsLogPath("conv-001")
	if err := AppendJSONL(jsonlPath, CheckpointEntry{Turn: 1, CommitSHA: "111"}); err != nil {
		t.Fatalf("AppendJSONL #1 failed: %v", err)
	}
	if err := AppendJSONL(jsonlPath, CheckpointEntry{Turn: 2, CommitSHA: "222"}); err != nil {
		t.Fatalf("AppendJSONL #2 failed: %v", err)
	}
	rawLines, err := os.ReadFile(jsonlPath)
	if err != nil {
		t.Fatalf("ReadFile jsonl failed: %v", err)
	}
	if lines := strings.Split(strings.TrimSpace(string(rawLines)), "\n"); len(lines) != 2 {
		t.Fatalf("expected 2 JSONL lines, got %d", len(lines))
	}

	if got, want := SubmittedMediaArchiveDir(), filepath.Join(tmpPluginData, "cache", "submitted-media"); got != want {
		t.Fatalf("SubmittedMediaArchiveDir() = %q, want %q", got, want)
	}
}

func TestIsEphemeralSessionID(t *testing.T) {
	ephemeral := []string{
		"",
		"   ",
		"\t\n",
		"default",
		" default ",
		"pending-",
		"pending-wrap-1",
		" pending-agy-hud-42 ",
	}
	for _, id := range ephemeral {
		if !IsEphemeralSessionID(id) {
			t.Errorf("IsEphemeralSessionID(%q) = false, want true", id)
		}
	}

	realIDs := []string{
		"871432cd-1bef-42e7-9122-ba8e677c5680",
		"conv-001",
		"default-1",
		"my-pending-conv",
		"pending",
	}
	for _, id := range realIDs {
		if IsEphemeralSessionID(id) {
			t.Errorf("IsEphemeralSessionID(%q) = true, want false", id)
		}
	}
}
