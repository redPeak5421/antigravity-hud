package dashboard

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/actions"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/i18n"
	"github.com/redpeak5421/antigravity-hud/internal/term"
	"github.com/redpeak5421/antigravity-hud/internal/width"
)

func createSolidPNG(t *testing.T, path string, w, h int, c color.RGBA) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func createTinyPNG(t *testing.T, dir string) string {
	t.Helper()
	return createSolidPNG(t, filepath.Join(dir, "thumb.png"), 8, 8, color.RGBA{R: 56, G: 189, B: 248, A: 255})
}

func findRectByID(t *testing.T, out core.RenderOutput, id string) core.Rect {
	t.Helper()
	for _, r := range out.Rects {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("rect %q not found in rendered output (%d rects)", id, len(out.Rects))
	return core.Rect{}
}

func clickRect(st *State, r core.Rect) {
	st.StepEvent(term.InputEvent{
		Kind: term.EventMouse,
		Mouse: term.MouseEvent{
			X:      r.X + min(1, max(0, r.W-1)),
			Y:      r.Y,
			Button: term.MouseButtonLeft,
			Action: term.MouseActionPress,
		},
	})
}

func hoverRect(st *State, r core.Rect) bool {
	return st.StepEvent(term.InputEvent{
		Kind: term.EventMouse,
		Mouse: term.MouseEvent{
			X:      r.X + min(1, max(0, r.W-1)),
			Y:      r.Y,
			Button: term.MouseButtonNone,
			Action: term.MouseActionMotion,
		},
	})
}

func pressKey(st *State, code term.KeyCode, r rune) bool {
	return st.StepEvent(term.InputEvent{
		Kind: term.EventKey,
		Key:  term.KeyEvent{Code: code, Rune: r},
	})
}

func TestDashboardAllFourTabsMouseHitTestingThumbnailAndStudioPersistence(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_LANGUAGE", "")
	t.Setenv("AGY_HUD_LANG", "")

	const convID = "conv-dash-test"
	pngPath := createTinyPNG(t, tmp)
	usedPct := 68.4
	f32 := func(v float32) *float32 { return &v }
	i64 := func(v int64) *int64 { return &v }

	seed := core.HudSnapshot{
		GeneratedAt:    time.Now().UTC(),
		ConversationID: convID,
		SessionID:      convID,
		Config:         core.DefaultConfig(),
		Clipboard:      &core.ClipboardMedia{HasImage: true, Width: 2560, Height: 1440, Bytes: 1500000, EstTokens: 1100},
		Status: &core.StatusLineData{
			ConversationID:    convID,
			ConversationTitle: "Build Interactive HUD",
			AgentState:        core.AgentStateWorking,
			PlanTier:          "Google AI Ultra",
			Model:             &core.StatusLineModelInfo{ID: "gemini-4-neon", DisplayName: "Gemini 4 Neon", Effort: "high"},
			ContextWindow: &core.StatusLineContext{
				TotalInputTokens:  92000,
				TotalOutputTokens: 12000,
				ContextWindowSize: 200000,
				UsedPercentage:    &usedPct,
				CurrentUsage:      &core.StatusLineCurrentUsage{CacheReadInputTokens: 78000, CacheCreationInputTokens: 4000},
			},
			Quota: map[string]core.StatusLineQuotaBucket{
				"gemini-5h":     {RemainingFraction: f32(0.9241), ResetInSeconds: i64(9420)},
				"gemini-weekly": {RemainingFraction: f32(0.6836), ResetInSeconds: i64(459780)},
				"3p-5h":         {RemainingFraction: f32(1.0)},
				"3p-weekly":     {RemainingFraction: f32(0.6156), ResetInSeconds: i64(248220)},
			},
			BankedResets: &core.StatusLineBankedResets{TotalRemaining: 2, ClaimableCount: 1},
		},
		Transcript: core.TranscriptSummary{
			StepCount:         18,
			TokPerSec:         88.5,
			TurnTokenHistory:  []int{4000, 9000, 14000, 21000},
			EstTurnsToCompact: 11,
			AvgTurnDelta:      4200,
			TopTokenHogs: []core.TokenHogItem{
				{StepIndex: 5, Kind: "tool", Label: "read_file ARCHITECTURE.md", Path: "/tmp/ARCHITECTURE.md", Tokens: 8900},
			},
		},
		Swarm: core.SwarmSummary{
			Active:         true,
			Title:          "antigravity-hud swarm",
			WorkingCount:   2,
			DoneCount:      3,
			RecentBoardSeq: 15,
			Workers: []core.SwarmWorkerStatus{
				{Name: "interactive-tui", State: "working", Model: "Gemini 3.1 Pro", Task: "Build dock & dashboard", ConversationID: "worker-4"},
			},
			RecentMessages: []core.SwarmBoardPreview{
				{Seq: 15, Agent: "coordinator", Text: "@interactive-tui Build dock and dashboard"},
			},
		},
		Git: core.GitSummary{
			Available:  true,
			Branch:     "feat/dashboard",
			AddedLines: 320,
			ModifiedPaths: []core.GitFileChange{
				{Path: "internal/dashboard/render.go", Status: "A", Added: 320},
			},
		},
		StagedMedia: []core.StagedMediaItem{
			{ID: "img-1", Index: 1, Name: "thumb.png", Path: pngPath, Width: 8, Height: 8, Bytes: 512, EstTokens: 258},
		},
		Checkpoints: []core.CheckpointEntry{
			{Turn: 4, CommitSHA: "deadbeef", Timestamp: time.Now().UTC(), PromptPreview: "Implement 4-tab studio"},
		},
	}

	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(convID), seed); err != nil {
		t.Fatal(err)
	}
	if err := core.WriteJSONAtomic(core.StagedManifestPath(convID), seed.StagedMedia); err != nil {
		t.Fatal(err)
	}

	var undoneTurn int
	var copied string
	st := NewState(Options{
		SessionID: convID,
		ActionDeps: actions.ActionDeps{
			RestoreCheckpoint: func(_, _ string, turn int) error { undoneTurn = turn; return nil },
			CopyText:          func(txt string) error { copied = txt; return nil },
		},
	})

	// Tab 1: Current Conversation Agents ONLY (no global session discovery cards!)
	out1 := RenderFrame(st, 128, 30)
	if !strings.Contains(out1.Text, "interactive-tui") || !strings.Contains(out1.Text, "Recent Swarm Board Feed") {
		t.Fatalf("Tab 1 missing swarm roster/board:\n%s", out1.Text)
	}
	for _, r := range out1.Rects {
		if strings.HasPrefix(r.ID, "sess:resume:") || strings.HasPrefix(r.ID, "sess:select:") {
			t.Fatalf("Tab 1 must NOT emit global session card rect %q", r.ID)
		}
	}
	if r := findRectByID(t, out1, "swarm:worker:0"); r.ActionURI != "dash://session/select/worker-4" {
		t.Errorf("Tab 1 swarm:worker:0 URI = %q, want dash://session/select/worker-4", r.ActionURI)
	}

	// Click Tab 2: Context & Quota
	clickRect(st, findRectByID(t, out1, "tab:2"))
	if st.ActiveTab != TabContextXRay {
		t.Fatalf("ActiveTab = %d, want 2", st.ActiveTab)
	}
	out2 := RenderFrame(st, 128, 30)
	for _, want := range []string{
		"2: Context & Quota",
		"Compaction Forecaster",
		"read_file ARCHITECTURE.md",
		"Plan & Model Usage Quota",
		"Google AI Ultra",
		"GEMINI MODELS",
		"CLAUDE & GPT MODELS",
		"92.41%",
		"68.36%",
		"100.00%",
		"61.56%",
		"Quota available",
	} {
		if !strings.Contains(out2.Text, want) {
			t.Fatalf("Tab 2 missing %q:\n%s", want, out2.Text)
		}
	}

	// Click Tab 3: Git, Media & Stash (with inline half-block thumbnail!)
	clickRect(st, findRectByID(t, out2, "tab:3"))
	out3 := RenderFrame(st, 128, 32)
	if !strings.Contains(out3.Text, "Thumbnail Preview") || !strings.Contains(out3.Text, "▀") {
		t.Fatalf("Tab 3 missing inline half-block thumbnail preview:\n%s", out3.Text)
	}
	clickRect(st, findRectByID(t, out3, "chk:undo:4"))
	if undoneTurn != 4 {
		t.Errorf("undoneTurn = %d, want 4", undoneTurn)
	}
	clickRect(st, findRectByID(t, out3, "media:rm:img-1"))
	if len(st.Snap.StagedMedia) != 0 {
		t.Errorf("expected staged media empty after clicking [×], got %+v", st.Snap.StagedMedia)
	}

	// Click Tab 4: Global Settings & HUD Studio -> displays Global Sessions + saves straight to PrimaryUserConfigPath()!
	out3b := RenderFrame(st, 128, 32)
	clickRect(st, findRectByID(t, out3b, "tab:4"))
	out4 := RenderFrame(st, 128, 34)
	if !strings.Contains(out4.Text, i18n.Lookup("en").Tab4GlobalAgentsHeader) {
		t.Fatalf("Tab 4 missing Tab4GlobalAgentsHeader:\n%s", out4.Text)
	}
	clickRect(st, findRectByID(t, out4, "sess:resume:"+convID))
	if copied != "/resume "+convID {
		t.Errorf("Tab 4 copied = %q, want %q", copied, "/resume "+convID)
	}
	out4 = RenderFrame(st, 128, 34)

	clickRect(st, findRectByID(t, out4, "studio:theme:grok-neon"))
	out4 = RenderFrame(st, 128, 34)
	clickRect(st, findRectByID(t, out4, "studio:preset:full"))
	out4 = RenderFrame(st, 128, 34)

	// Toggle `osc8Actions` checkbox from default false -> true
	clickRect(st, findRectByID(t, out4, "studio:toggle:osc8Actions"))

	savedCfg, ok := core.ReadJSONOptional(core.PrimaryUserConfigPath(), core.Config{})
	if !ok {
		t.Fatalf("expected PrimaryUserConfigPath() %s to be written", core.PrimaryUserConfigPath())
	}
	if savedCfg.Theme != "grok-neon" || savedCfg.Preset != core.PresetFull || !savedCfg.OSC8Actions {
		t.Errorf("savedCfg mismatch: theme=%q preset=%q osc8Actions=%v",
			savedCfg.Theme, savedCfg.Preset, savedCfg.OSC8Actions)
	}

	// Verify deterministic `--dump-tab 1..4` CLI snapshot mode
	for tab := 1; tab <= 4; tab++ {
		var dumpBuf bytes.Buffer
		err := RunCLI(context.Background(), []string{
			"--dump-tab", string(rune('0' + tab)),
			"--session", convID,
			"--width", "120",
			"--height", "28",
		}, Options{Out: &dumpBuf})
		if err != nil {
			t.Fatalf("RunCLI --dump-tab %d: %v", tab, err)
		}
		if !strings.Contains(dumpBuf.String(), "ANTIGRAVITY HUD COMMAND CENTER") {
			t.Errorf("--dump-tab %d missing header", tab)
		}
	}

	// Verify exact visible width alignment (including ⚡ emoji on Tab 3) & cursor clamping
	for tab := 1; tab <= 4; tab++ {
		dOut, err := DumpTab(Options{SessionID: convID}, tab, 128, 30)
		if err != nil {
			t.Fatal(err)
		}
		for rowIdx, ln := range dOut.Lines {
			if gotW := term.VisibleWidth(ln); gotW != 128 {
				t.Errorf("tab %d line %d VisibleWidth = %d, want 128: %q", tab, rowIdx, gotW, term.StripANSI(ln))
			}
		}
	}
	for i := 0; i < 100; i++ {
		pressKey(st, term.KeyDown, 0)
	}
	if st.Cursor >= len(StudioToggles) {
		t.Errorf("unbounded Cursor = %d, want < %d", st.Cursor, len(StudioToggles))
	}
}

func TestDashboardPureForegroundNoBackgroundOrReverseSGR(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("NO_COLOR", "")
	t.Setenv("AGY_HUD_COLOR_TIER", "")
	t.Setenv("AGY_HUD_LANGUAGE", "")
	t.Setenv("AGY_HUD_LANG", "")
	t.Setenv("COLORTERM", "truecolor")

	const convID = "conv-dash-pure-fg"
	usedPct := 93.0
	for _, themeName := range core.BuiltInThemes {
		cfg := core.DefaultConfig()
		cfg.Theme = themeName
		seed := core.HudSnapshot{
			GeneratedAt:    time.Now().UTC(),
			ConversationID: convID,
			SessionID:      convID,
			Config:         cfg,
			Status: &core.StatusLineData{
				ConversationID: convID,
				AgentState:     core.AgentStateWorking,
				Model:          &core.StatusLineModelInfo{DisplayName: "Gemini 3.1 Pro", Effort: "high"},
				ContextWindow: &core.StatusLineContext{
					TotalInputTokens:  175000,
					TotalOutputTokens: 11000,
					ContextWindowSize: 200000,
					UsedPercentage:    &usedPct,
				},
			},
			Swarm: core.SwarmSummary{
				Active:       true,
				Title:        "pure-fg swarm",
				WorkingCount: 1,
				Workers: []core.SwarmWorkerStatus{
					{Name: "theme-refiner", State: "working", Model: "Pro", Task: "Pure foreground HUD"},
				},
			},
		}
		if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(convID), seed); err != nil {
			t.Fatal(err)
		}

		st := NewState(Options{SessionID: convID})
		for _, tab := range []int{TabSwarmSessions, TabContextXRay, TabThemeStudio} {
			st.ActiveTab = tab
			for _, hoveredID := range []string{"", "tab:2", "btn:quit"} {
				st.HoveredID = hoveredID
				out := RenderFrame(st, 128, 30)
				if strings.Contains(out.Text, "\x1b[48;") || strings.Contains(out.Text, "\x1b[7") {
					t.Fatalf("dashboard tab=%d theme=%q hover=%q emitted background/reverse SGR:\n%q",
						tab, themeName, hoveredID, out.Text)
				}
				if strings.Contains(out.Text, "\x1b]8;") {
					t.Fatalf("dashboard tab=%d theme=%q emitted forbidden OSC 8 link", tab, themeName)
				}
				if hoveredID != "" && !strings.Contains(out.Text, "\x1b[4m") {
					t.Fatalf("dashboard tab=%d theme=%q hover=%q missing \\x1b[4m underline", tab, themeName, hoveredID)
				}
			}
		}
	}
}

func TestDashboardAllEightLanguagesAlignmentHoverAndPureFG(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_LANGUAGE", "")
	t.Setenv("AGY_HUD_LANG", "")

	const convID = "conv-i18n-matrix"
	const foreignConvID = "conv-global-peer"
	postSendUploadedPNG := createSolidPNG(t, filepath.Join(core.BrainDir(convID), ".user_uploaded", "already-sent-history.png"), 12, 8, color.RGBA{R: 120, G: 120, B: 120, A: 255})
	pastedPreSendPNG := createSolidPNG(t, filepath.Join(tmp, "paste-中文-テスト.png"), 12, 8, color.RGBA{R: 244, G: 63, B: 94, A: 255})
	stagedPNG := createSolidPNG(t, filepath.Join(tmp, "staged-sample.png"), 10, 10, color.RGBA{R: 52, G: 211, B: 153, A: 255})

	// Seed a foreign global session on disk so Tab 4 renders multiple global sessions (incl. 🐝 swarm badge)
	// while Tab 1 strictly excludes it!
	foreignPct := 41.0
	foreignSnap := core.HudSnapshot{
		GeneratedAt:    time.Now().UTC().Add(-1 * time.Minute),
		ConversationID: foreignConvID,
		SessionID:      foreignConvID,
		Config:         core.DefaultConfig(),
		Status: &core.StatusLineData{
			ConversationID:    foreignConvID,
			ConversationTitle: "Foreign Global Session",
			AgentState:        core.AgentStateWorking,
			Model:             &core.StatusLineModelInfo{DisplayName: "Gemini 3.1 Pro"},
			ContextWindow:     &core.StatusLineContext{UsedPercentage: &foreignPct},
		},
		Transcript: core.TranscriptSummary{StepCount: 9},
		Swarm: core.SwarmSummary{
			Active:       true,
			WorkingCount: 2,
			Workers: []core.SwarmWorkerStatus{
				{Name: "foreign-worker-1", State: "working"},
				{Name: "foreign-worker-2", State: "waiting"},
			},
		},
	}
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(foreignConvID), foreignSnap); err != nil {
		t.Fatal(err)
	}

	usedPct := 72.5
	f32 := func(v float32) *float32 { return &v }
	i64 := func(v int64) *int64 { return &v }

	baseSnap := core.HudSnapshot{
		GeneratedAt:    time.Now().UTC(),
		ConversationID: convID,
		SessionID:      convID,
		Config:         core.DefaultConfig(),
		Clipboard:      &core.ClipboardMedia{HasImage: true, Width: 1920, Height: 1080, Bytes: 840000, EstTokens: 780},
		Status: &core.StatusLineData{
			ConversationID:    convID,
			ConversationTitle: "Multilingual HUD Check",
			AgentState:        core.AgentStateWorking,
			PlanTier:          "Google AI Ultra",
			Model:             &core.StatusLineModelInfo{ID: "gemini-4-neon", DisplayName: "Gemini 4 Neon", Effort: "high"},
			ContextWindow: &core.StatusLineContext{
				TotalInputTokens:  110000,
				TotalOutputTokens: 15000,
				ContextWindowSize: 200000,
				UsedPercentage:    &usedPct,
				CurrentUsage:      &core.StatusLineCurrentUsage{CacheReadInputTokens: 82000, CacheCreationInputTokens: 6000},
			},
			Quota: map[string]core.StatusLineQuotaBucket{
				"gemini-5h":     {RemainingFraction: f32(0.85), ResetInSeconds: i64(7200)},
				"gemini-weekly": {RemainingFraction: f32(0.55), ResetInSeconds: i64(180000)},
			},
			BankedResets: &core.StatusLineBankedResets{TotalRemaining: 2, ClaimableCount: 1},
		},
		Transcript: core.TranscriptSummary{
			StepCount:         14,
			TokPerSec:         74.2,
			TurnTokenHistory:  []int{3000, 6000, 9500, 15000},
			EstTurnsToCompact: 9,
			AvgTurnDelta:      3800,
			TopTokenHogs: []core.TokenHogItem{
				{StepIndex: 3, Kind: "tool", Label: "read_file internal/i18n/i18n.go", Path: "/tmp/i18n.go", Tokens: 6400},
			},
		},
		Swarm: core.SwarmSummary{
			Active:         true,
			Title:          "i18n swarm",
			Goal:           "8-language localization",
			WorkingCount:   1,
			WaitingCount:   1,
			DoneCount:      2,
			RecentBoardSeq: 80,
			Workers: []core.SwarmWorkerStatus{
				{Name: "dashboard-media-tui", State: "working", Model: "Gemini 3.1 Pro", Task: "Localize tabs & Lightbox", ConversationID: "worker-dash"},
			},
			RecentMessages: []core.SwarmBoardPreview{
				{Seq: 80, Agent: "coordinator", Text: "Stage 2 localization & media lightbox"},
			},
		},
		Git: core.GitSummary{
			Available:    true,
			Branch:       "feat/i18n-lightbox",
			AddedLines:   420,
			DeletedLines: 38,
			ModifiedPaths: []core.GitFileChange{
				{Path: "internal/dashboard/render.go", Status: "M", Added: 210, Deleted: 38},
			},
		},
		// Post-submission SessionMedia MUST be ignored by Tab 3 & Lightbox!
		SessionMedia: []core.SessionMediaItem{
			{ID: "up-already-sent-history.png", Name: "already-sent-history.png", Path: postSendUploadedPNG, Mime: "image/png", Width: 12, Height: 8, Bytes: 240, EstTokens: 85, Source: "pasted"},
		},
		// Pre-submission StagedMedia ONLY (pasted + staged sources)
		StagedMedia: []core.StagedMediaItem{
			{ID: "stg-pasted", Index: 1, Name: "paste-中文-テスト.png", Path: pastedPreSendPNG, Mime: "image/png", Width: 12, Height: 8, Bytes: 240, EstTokens: 85, Source: "pasted"},
			{ID: "stg-1", Index: 2, Name: "staged-sample.png", Path: stagedPNG, Mime: "image/png", Width: 10, Height: 10, Bytes: 320, EstTokens: 85, Source: "screenshot"},
		},
		Checkpoints: []core.CheckpointEntry{
			{Turn: 2, CommitSHA: "cafebabe", Timestamp: time.Now().UTC(), PromptPreview: "Add 8-language dashboard", FilesChanged: []string{"render.go"}},
		},
		Stashes: []core.StashEntry{
			{ID: "stash-1", Text: "Draft prompt with CJK 中文日本語"},
		},
	}

	widths := []int{80, 100, 120, 160}
	const height = 34

	for _, langInfo := range i18n.AllLanguages() {
		cat := i18n.Lookup(langInfo.Code)
		t.Run(langInfo.Code, func(t *testing.T) {
			for _, cols := range widths {
				snap := baseSnap
				snap.Config.Language = langInfo.Code
				st := NewState(Options{
					SessionID: convID,
					Snapshot:  &snap,
				})

				// Verify Tabs 1..4 + Lightbox mode
				modes := []struct {
					name     string
					tab      int
					lightbox bool
				}{
					{"tab1", TabSwarmSessions, false},
					{"tab2", TabContextXRay, false},
					{"tab3", TabGitMedia, false},
					{"lightbox", TabGitMedia, true},
					{"tab4", TabThemeStudio, false},
				}

				for _, m := range modes {
					st.ActiveTab = m.tab
					st.MediaZoomOpen = m.lightbox
					st.HoveredID = ""
					out := RenderFrame(st, cols, height)

					if len(out.Lines) != height {
						t.Fatalf("lang=%s cols=%d mode=%s: len(Lines)=%d, want %d", langInfo.Code, cols, m.name, len(out.Lines), height)
					}

					// Every single line must match exact display cell width under BOTH term.VisibleWidth and width.VisibleWidth!
					for rowIdx, ln := range out.Lines {
						if got := term.VisibleWidth(ln); got != cols {
							t.Errorf("lang=%s cols=%d mode=%s row=%d term.VisibleWidth=%d, want %d: %q",
								langInfo.Code, cols, m.name, rowIdx, got, cols, term.StripANSI(ln))
						}
						if got := width.VisibleWidth(ln); got != cols {
							t.Errorf("lang=%s cols=%d mode=%s row=%d width.VisibleWidth=%d, want %d: %q",
								langInfo.Code, cols, m.name, rowIdx, got, cols, term.StripANSI(ln))
						}
						// Zero OSC 8 anywhere
						if strings.Contains(ln, "\x1b]8;") {
							t.Errorf("lang=%s cols=%d mode=%s row=%d emitted OSC 8 link", langInfo.Code, cols, m.name, rowIdx)
						}
						// Zero bg/reverse SGR on non-image lines (only half-block ▀ pixels may contain 48;2;)
						if !strings.Contains(ln, "▀") {
							if strings.Contains(ln, "\x1b[48;") || strings.Contains(ln, "\x1b[7m") || strings.Contains(ln, "\x1b[7;") {
								t.Errorf("lang=%s cols=%d mode=%s row=%d emitted background/reverse SGR on non-image line: %q",
									langInfo.Code, cols, m.name, rowIdx, ln)
							}
						}
					}

					// Localized title must appear
					if !strings.Contains(out.Text, cat.DashTitle) {
						t.Errorf("lang=%s cols=%d mode=%s missing localized DashTitle %q", langInfo.Code, cols, m.name, cat.DashTitle)
					}

					// Every emitted Rect must have non-empty ActionURI and valid bounds
					if len(out.Rects) == 0 {
						t.Fatalf("lang=%s cols=%d mode=%s emitted zero clickable rects", langInfo.Code, cols, m.name)
					}
					for _, r := range out.Rects {
						if r.ActionURI == "" {
							t.Errorf("lang=%s mode=%s rect %q has empty ActionURI", langInfo.Code, m.name, r.ID)
						}
						if r.X < 0 || r.Y < 0 || r.W <= 0 || r.H <= 0 || r.X+r.W > cols || r.Y+r.H > height {
							t.Errorf("lang=%s cols=%d mode=%s rect %q out of bounds: %+v", langInfo.Code, cols, m.name, r.ID, r)
						}
					}

					// Hovering a clickable rect emits \x1b[4m underline without \x1b[48; or \x1b[7m
					targetRect := out.Rects[len(out.Rects)-1]
					if m.lightbox {
						targetRect = findRectByID(t, out, "lightbox:next")
					}
					if !hoverRect(st, targetRect) {
						t.Errorf("lang=%s mode=%s hover on rect %q did not trigger redraw", langInfo.Code, m.name, targetRect.ID)
					}
					hoveredOut := RenderFrame(st, cols, height)
					hovLine := hoveredOut.Lines[targetRect.Y]
					if !strings.Contains(hovLine, "\x1b[4m") {
						t.Errorf("lang=%s mode=%s hovered rect %q row missing \\x1b[4m underline: %q", langInfo.Code, m.name, targetRect.ID, hovLine)
					}
					if !strings.Contains(hovLine, "▀") && (strings.Contains(hovLine, "\x1b[48;") || strings.Contains(hovLine, "\x1b[7m")) {
						t.Errorf("lang=%s mode=%s hovered rect %q emitted bg/reverse SGR: %q", langInfo.Code, m.name, targetRect.ID, hovLine)
					}
					if got := term.VisibleWidth(hovLine); got != cols {
						t.Errorf("lang=%s cols=%d mode=%s hovered row VisibleWidth=%d, want %d", langInfo.Code, cols, m.name, got, cols)
					}

					// Hovering non-clickable top border (0,0) clears HoveredID
					st.StepEvent(term.InputEvent{
						Kind:  term.EventMouse,
						Mouse: term.MouseEvent{X: 0, Y: 0, Action: term.MouseActionMotion},
					})
					if st.HoveredID != "" {
						t.Errorf("lang=%s mode=%s hovering non-clickable (0,0) left HoveredID=%q", langInfo.Code, m.name, st.HoveredID)
					}

					// Mode-specific localized content checks
					switch m.name {
					case "tab1":
						if strings.Contains(out.Text, shortID(foreignConvID)) {
							t.Errorf("lang=%s cols=%d tab1 leaked foreign global session %q", langInfo.Code, cols, foreignConvID)
						}
					case "tab3":
						if strings.Contains(out.Text, "already-sent-history.png") {
							t.Errorf("lang=%s cols=%d tab3 leaked post-submission SessionMedia", langInfo.Code, cols)
						}
						if !strings.Contains(out.Text, "["+cat.MediaPasted+"]") || !strings.Contains(out.Text, "["+cat.MediaStaged+"]") {
							t.Errorf("lang=%s cols=%d tab3 missing localized Pasted/Staged badges", langInfo.Code, cols)
						}
					case "tab4":
						if !strings.Contains(out.Text, cat.LabelLanguage) {
							t.Errorf("lang=%s tab4 missing LabelLanguage %q", langInfo.Code, cat.LabelLanguage)
						}
						if !strings.Contains(out.Text, cat.Tab4GlobalAgentsHeader) {
							t.Errorf("lang=%s cols=%d tab4 missing Tab4GlobalAgentsHeader %q", langInfo.Code, cols, cat.Tab4GlobalAgentsHeader)
						}
						if cols >= 120 && !strings.Contains(out.Text, cat.LanguageScopeNote) {
							t.Errorf("lang=%s tab4 missing LanguageScopeNote %q", langInfo.Code, cat.LanguageScopeNote)
						}
						// All 8 language pills present as clickable rects
						for _, li := range i18n.AllLanguages() {
							r := findRectByID(t, out, "studio:lang:"+li.Code)
							if r.ActionURI != "dash://studio/lang/"+li.Code {
								t.Errorf("studio:lang:%s URI=%q", li.Code, r.ActionURI)
							}
						}
						// Global session inspect & resume rects present and clickable
						_ = findRectByID(t, out, "sess:select:"+foreignConvID)
						_ = findRectByID(t, out, "sess:resume:"+foreignConvID)
						if !strings.Contains(out.Text, "🐝") {
							t.Errorf("lang=%s cols=%d tab4 missing 🐝 swarm worker badge for global session", langInfo.Code, cols)
						}
					case "lightbox":
						if !strings.Contains(out.Text, cat.LightboxTitle) {
							t.Errorf("lang=%s lightbox missing LightboxTitle %q", langInfo.Code, cat.LightboxTitle)
						}
						if !strings.Contains(out.Text, "▀") {
							t.Errorf("lang=%s lightbox missing 24-bit half-block image", langInfo.Code)
						}
						for _, id := range []string{"lightbox:prev", "lightbox:next", "lightbox:delete", "lightbox:back"} {
							_ = findRectByID(t, out, id)
						}
					}
				}
			}
		})
	}
}

func TestDashboardStudioLanguageSwitchingAndResolution(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_LANGUAGE", "")
	t.Setenv("AGY_HUD_LANG", "")

	const convID = "conv-lang-switch"
	seed := core.HudSnapshot{
		GeneratedAt:    time.Now().UTC(),
		ConversationID: convID,
		SessionID:      convID,
		Config:         core.DefaultConfig(),
	}
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(convID), seed); err != nil {
		t.Fatal(err)
	}

	var savedViaCallback core.Config
	saveCalled := false
	st := NewState(Options{
		SessionID:  convID,
		InitialTab: TabThemeStudio,
		SaveConfigFunc: func(cfg core.Config) error {
			saveCalled = true
			savedViaCallback = cfg
			return core.WriteJSONAtomic(core.PrimaryUserConfigPath(), cfg)
		},
	})

	// Render initial Studio in English and click Japanese pill (`dash://studio/lang/ja`)
	outEN := RenderFrame(st, 120, 34)
	if !strings.Contains(outEN.Text, "ANTIGRAVITY HUD COMMAND CENTER") {
		t.Fatalf("expected English title initially:\n%s", outEN.Text)
	}

	jaRect := findRectByID(t, outEN, "studio:lang:ja")
	if jaRect.ActionURI != "dash://studio/lang/ja" {
		t.Fatalf("jaRect.ActionURI = %q, want dash://studio/lang/ja", jaRect.ActionURI)
	}
	clickRect(st, jaRect)

	if !saveCalled {
		t.Fatal("expected SaveConfigFunc to be called when clicking studio:lang:ja")
	}
	if savedViaCallback.Language != "ja" {
		t.Errorf("savedViaCallback.Language = %q, want ja", savedViaCallback.Language)
	}
	if st.Snap.Config.Language != "ja" || st.Snap.UI.ActiveLanguage != "ja" {
		t.Errorf("in-memory state not updated: config=%q ui=%q", st.Snap.Config.Language, st.Snap.UI.ActiveLanguage)
	}

	// Verify persisted config.json and SessionUIState.ActiveLanguage
	diskCfg, ok := core.ReadJSONOptional(core.PrimaryUserConfigPath(), core.Config{})
	if !ok || diskCfg.Language != "ja" {
		t.Errorf("persisted config.json language = %q (ok=%v), want ja", diskCfg.Language, ok)
	}
	diskUI, ok := core.ReadJSONOptional(core.SessionStatePath(convID), core.SessionUIState{})
	if !ok || diskUI.ActiveLanguage != "ja" {
		t.Errorf("persisted SessionUIState.ActiveLanguage = %q (ok=%v), want ja", diskUI.ActiveLanguage, ok)
	}

	// Verify banner & immediate Japanese UI re-render
	jaCat := i18n.Lookup("ja")
	wantBanner := "言語: 日本語"
	if st.StatusBanner != wantBanner {
		t.Errorf("StatusBanner = %q, want %q", st.StatusBanner, wantBanner)
	}
	outJA := RenderFrame(st, 120, 34)
	if !strings.Contains(outJA.Text, jaCat.DashTitle) || !strings.Contains(outJA.Text, jaCat.DashTab4Full) {
		t.Fatalf("expected immediate Japanese UI after click:\n%s", outJA.Text)
	}

	// Keyboard shortcut 'g' cycles language ja -> ko
	pressKey(st, term.KeyRune, 'g')
	if st.effectiveLanguage() != "ko" {
		t.Errorf("after 'g' shortcut, effectiveLanguage() = %q, want ko", st.effectiveLanguage())
	}

	// Reset button resets config to default English
	outKO := RenderFrame(st, 120, 34)
	clickRect(st, findRectByID(t, outKO, "studio:reset"))
	if st.Snap.Config.Language != "en" || st.effectiveLanguage() != "en" {
		t.Errorf("after studio:reset, language = %q, want en", st.effectiveLanguage())
	}

	// Verify effectiveLanguage() mtime precedence: config.json newer than UI.UpdatedAt wins
	older := time.Now().UTC().Add(-2 * time.Minute)
	st.Snap.Config.Language = "de"
	st.Snap.UI.ActiveLanguage = "fr"
	st.Snap.UI.UpdatedAt = older
	if err := core.WriteJSONAtomic(core.PrimaryUserConfigPath(), st.Snap.Config); err != nil {
		t.Fatal(err)
	}
	if got := st.effectiveLanguage(); got != "de" {
		t.Errorf("config.json newer than UI.UpdatedAt: effectiveLanguage() = %q, want de", got)
	}

	// UI.UpdatedAt newer than config.json picks UI.ActiveLanguage
	st.Snap.UI.UpdatedAt = time.Now().UTC().Add(2 * time.Minute)
	if got := st.effectiveLanguage(); got != "fr" {
		t.Errorf("UI.UpdatedAt newer than config.json: effectiveLanguage() = %q, want fr", got)
	}

	// Env override wins over both, and AGY_HUD_LANG takes precedence over AGY_HUD_LANGUAGE
	t.Setenv("AGY_HUD_LANGUAGE", "zh-CN")
	if got := st.effectiveLanguage(); got != "zh-CN" {
		t.Errorf("AGY_HUD_LANGUAGE override: effectiveLanguage() = %q, want zh-CN", got)
	}
	t.Setenv("AGY_HUD_LANG", "ru")
	if got := st.effectiveLanguage(); got != "ru" {
		t.Errorf("AGY_HUD_LANG over AGY_HUD_LANGUAGE precedence: effectiveLanguage() = %q, want ru", got)
	}
}

func TestDashboardPreSendMediaGalleryLightboxKeyboardAndMouseDeletion(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_LANGUAGE", "")
	t.Setenv("AGY_HUD_LANG", "")

	const convID = "conv-media-lightbox"
	uploadedDir := filepath.Join(core.BrainDir(convID), ".user_uploaded")
	stagedDir := core.StagedMediaDir(convID)

	// Already-submitted history image in .user_uploaded/ MUST NOT appear in Tab 3 or be deleted!
	submittedHist := createSolidPNG(t, filepath.Join(uploadedDir, "00-already-submitted.png"), 12, 8, color.RGBA{R: 180, G: 180, B: 180, A: 255})

	// Three pre-submission staged images (pasted, clipboard, screenshot)
	preRed := createSolidPNG(t, filepath.Join(stagedDir, "01-red.png"), 12, 8, color.RGBA{R: 244, G: 63, B: 94, A: 255})
	preBlue := createSolidPNG(t, filepath.Join(stagedDir, "02-blue.png"), 12, 8, color.RGBA{R: 56, G: 189, B: 248, A: 255})
	preGreen := createSolidPNG(t, filepath.Join(stagedDir, "03-green.png"), 12, 8, color.RGBA{R: 52, G: 211, B: 153, A: 255})

	now := time.Now().UTC()
	stagedItems := []core.StagedMediaItem{
		{ID: "stg-red", Index: 1, Name: "01-red.png", Path: preRed, Mime: "image/png", Width: 12, Height: 8, Bytes: 128, EstTokens: 85, Source: "pasted"},
		{ID: "stg-blue", Index: 2, Name: "02-blue.png", Path: preBlue, Mime: "image/png", Width: 12, Height: 8, Bytes: 128, EstTokens: 85, Source: "clipboard"},
		{ID: "stg-green", Index: 3, Name: "03-green.png", Path: preGreen, Mime: "image/png", Width: 12, Height: 8, Bytes: 128, EstTokens: 85, Source: "screenshot"},
	}
	if err := core.WriteJSONAtomic(core.StagedManifestPath(convID), stagedItems); err != nil {
		t.Fatal(err)
	}
	// Even if cached snapshot contains legacy SessionMedia, loadDashboardSnapshot MUST clear it!
	seed := core.HudSnapshot{
		GeneratedAt:    now,
		ConversationID: convID,
		SessionID:      convID,
		Config:         core.DefaultConfig(),
		SessionMedia: []core.SessionMediaItem{
			{ID: "up-00-already-submitted.png", Name: "00-already-submitted.png", Path: submittedHist, Source: "pasted"},
		},
	}
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(convID), seed); err != nil {
		t.Fatal(err)
	}

	st := NewState(Options{
		SessionID:  convID,
		InitialTab: TabGitMedia,
	})

	if len(st.Snap.SessionMedia) != 0 {
		t.Fatalf("expected loadDashboardSnapshot to clear SessionMedia, got %+v", st.Snap.SessionMedia)
	}
	entries := st.MediaEntries()
	if len(entries) != 3 {
		t.Fatalf("MediaEntries() len = %d, want 3 pre-send staged items only: %+v", len(entries), entries)
	}
	if entries[0].Kind != "pasted" || entries[0].Name != "01-red.png" ||
		entries[1].Kind != "pasted" || entries[1].Name != "02-blue.png" ||
		entries[2].Kind != "staged" || entries[2].Name != "03-green.png" {
		t.Fatalf("unexpected MediaEntries order/kinds: %+v", entries)
	}

	// Render Tab 3: index 0 (red) previewed; post-submission image MUST NOT appear!
	out3 := RenderFrame(st, 120, 32)
	if strings.Contains(out3.Text, "00-already-submitted.png") {
		t.Fatalf("Tab 3 must NOT render post-submission .user_uploaded image:\n%s", out3.Text)
	}
	if !strings.Contains(out3.Text, "01-red.png") || !strings.Contains(out3.Text, "02-blue.png") || !strings.Contains(out3.Text, "03-green.png") {
		t.Fatalf("Tab 3 missing pre-send media entries:\n%s", out3.Text)
	}
	if !strings.Contains(out3.Text, "244;63;94") {
		t.Fatalf("expected red RGB (244;63;94) in initial right-pane preview")
	}

	// Keyboard j / Down moves SelectedMedia 0 -> 1 and updates right-pane preview to blue!
	pressKey(st, term.KeyRune, 'j')
	if st.SelectedMedia != 1 {
		t.Fatalf("after j, SelectedMedia = %d, want 1", st.SelectedMedia)
	}
	out3Blue := RenderFrame(st, 120, 32)
	if !strings.Contains(out3Blue.Text, "56;189;248") {
		t.Fatalf("expected blue RGB (56;189;248) in right-pane preview after j")
	}

	// Keyboard k / Up moves SelectedMedia back 1 -> 0
	pressKey(st, term.KeyUp, 0)
	if st.SelectedMedia != 0 {
		t.Fatalf("after KeyUp, SelectedMedia = %d, want 0", st.SelectedMedia)
	}

	// Keyboard Enter opens Full-Viewport Lightbox!
	pressKey(st, term.KeyEnter, 0)
	if !st.MediaZoomOpen {
		t.Fatal("expected Enter on Tab 3 to open Full-Viewport Lightbox")
	}
	lb0 := RenderFrame(st, 120, 30)
	if !strings.Contains(lb0.Text, "Image Lightbox") || !strings.Contains(lb0.Text, "[1/3]") || !strings.Contains(lb0.Text, "244;63;94") {
		t.Fatalf("Lightbox [1/3] missing expected header or red image:\n%s", lb0.Text)
	}

	// Lightbox keyboard Right -> [2/3] (blue), ']' -> [3/3] (green), Left -> [2/3] (blue)
	pressKey(st, term.KeyRight, 0)
	if st.SelectedMedia != 1 {
		t.Fatalf("Lightbox KeyRight: SelectedMedia = %d, want 1", st.SelectedMedia)
	}
	lb1 := RenderFrame(st, 120, 30)
	if !strings.Contains(lb1.Text, "[2/3]") || !strings.Contains(lb1.Text, "56;189;248") {
		t.Fatalf("Lightbox [2/3] missing blue image")
	}
	pressKey(st, term.KeyRune, ']')
	if st.SelectedMedia != 2 {
		t.Fatalf("Lightbox ']': SelectedMedia = %d, want 2", st.SelectedMedia)
	}
	pressKey(st, term.KeyLeft, 0)
	if st.SelectedMedia != 1 {
		t.Fatalf("Lightbox KeyLeft: SelectedMedia = %d, want 1", st.SelectedMedia)
	}

	// Esc closes Lightbox WITHOUT quitting Dashboard!
	pressKey(st, term.KeyEsc, 0)
	if st.MediaZoomOpen || st.QuitRequested {
		t.Fatalf("after Esc in Lightbox: MediaZoomOpen=%v QuitRequested=%v, want false/false", st.MediaZoomOpen, st.QuitRequested)
	}

	// 'v' re-opens Lightbox, and 'q' closes Lightbox WITHOUT quitting Dashboard!
	pressKey(st, term.KeyRune, 'v')
	if !st.MediaZoomOpen {
		t.Fatal("expected 'v' to open Lightbox")
	}
	pressKey(st, term.KeyRune, 'q')
	if st.MediaZoomOpen || st.QuitRequested {
		t.Fatalf("after 'q' in Lightbox: MediaZoomOpen=%v QuitRequested=%v, want false/false", st.MediaZoomOpen, st.QuitRequested)
	}

	// Mouse click on [🔍] (`media:zoom:0`) opens Lightbox directly at index 0!
	outGallery := RenderFrame(st, 120, 32)
	clickRect(st, findRectByID(t, outGallery, "media:zoom:0"))
	if !st.MediaZoomOpen || st.SelectedMedia != 0 {
		t.Fatalf("click media:zoom:0: open=%v sel=%d, want true/0", st.MediaZoomOpen, st.SelectedMedia)
	}

	// Mouse click on [Next ▶] advances to index 1
	lb := RenderFrame(st, 120, 30)
	clickRect(st, findRectByID(t, lb, "lightbox:next"))
	if st.SelectedMedia != 1 {
		t.Fatalf("click lightbox:next: SelectedMedia=%d, want 1", st.SelectedMedia)
	}

	// Mouse click on [🗑 Delete ×] deletes pre-send 02-blue.png ON DISK and keeps Lightbox open on remaining image!
	lb = RenderFrame(st, 120, 30)
	clickRect(st, findRectByID(t, lb, "lightbox:delete"))
	if _, err := os.Stat(preBlue); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be deleted on disk, stat err=%v", preBlue, err)
	}
	if !st.MediaZoomOpen {
		t.Fatal("expected Lightbox to remain open with 2 images left")
	}
	if got := len(st.MediaEntries()); got != 2 {
		t.Fatalf("expected 2 remaining media entries, got %d", got)
	}
	// SelectedMedia=1 now points to staged 03-green.png; delete it with KeyDelete!
	pressKey(st, term.KeyDelete, 0)
	if _, err := os.Stat(preGreen); !os.IsNotExist(err) {
		t.Fatalf("expected staged %s to be deleted on disk, stat err=%v", preGreen, err)
	}
	if !st.MediaZoomOpen || len(st.MediaEntries()) != 1 || st.SelectedMedia != 0 {
		t.Fatalf("after deleting staged image: open=%v len=%d sel=%d", st.MediaZoomOpen, len(st.MediaEntries()), st.SelectedMedia)
	}

	// Click [✕ Back] returns to Tab 3 gallery
	lb = RenderFrame(st, 120, 30)
	clickRect(st, findRectByID(t, lb, "lightbox:back"))
	if st.MediaZoomOpen {
		t.Fatal("expected lightbox:back to close Lightbox")
	}

	// Clicking right-pane preview canvas opens Lightbox again!
	outGallery = RenderFrame(st, 120, 32)
	clickRect(st, findRectByID(t, outGallery, "media:preview-canvas"))
	if !st.MediaZoomOpen {
		t.Fatal("expected clicking right-pane preview canvas to open Lightbox")
	}

	// Deleting the LAST pre-send image (01-red.png) via 'x' deletes it on disk AND closes Lightbox cleanly!
	pressKey(st, term.KeyRune, 'x')
	if _, err := os.Stat(preRed); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be deleted on disk, stat err=%v", preRed, err)
	}
	if st.MediaZoomOpen {
		t.Fatal("expected deleting last image to close Lightbox cleanly")
	}
	if len(st.MediaEntries()) != 0 {
		t.Fatalf("expected 0 remaining media entries, got %d", len(st.MediaEntries()))
	}

	// Verify already-submitted .user_uploaded/ file remained 100% UNTOUCHED on disk!
	if _, err := os.Stat(submittedHist); err != nil {
		t.Fatalf("post-submission .user_uploaded/ file was unexpectedly modified/deleted: %v", err)
	}
}

func TestDashboardLightboxCustomThumbnailDimsAndGracefulDecodeFallback(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_LANGUAGE", "")
	t.Setenv("AGY_HUD_LANG", "")

	// Corrupt/non-image file in pre-send StagedMedia to verify graceful LightboxDecodeError fallback
	badFile := filepath.Join(tmp, "corrupt.png")
	if err := os.WriteFile(badFile, []byte("not-a-valid-png"), 0o600); err != nil {
		t.Fatal(err)
	}

	var gotPath string
	var gotCols, gotRows int
	snap := core.HudSnapshot{
		ConversationID: "conv-lb-dims",
		SessionID:      "conv-lb-dims",
		Config:         core.DefaultConfig(),
		StagedMedia: []core.StagedMediaItem{
			{ID: "stg-corrupt", Index: 1, Name: "corrupt.png", Path: badFile, Bytes: 15, Source: "pasted"},
		},
	}

	st := NewState(Options{
		SessionID:  "conv-lb-dims",
		InitialTab: TabGitMedia,
		Snapshot:   &snap,
		ThumbnailRenderFunc: func(path string, cols, rows int) string {
			gotPath = path
			gotCols = cols
			gotRows = rows
			return "" // force fallback to RenderHalfBlockPreview -> decode error
		},
	})
	st.MediaZoomOpen = true

	out := RenderFrame(st, 100, 26)
	if gotPath != badFile || gotCols != 96 || gotRows != 19 {
		t.Errorf("ThumbnailRenderFunc args = (%q, %d, %d), want (%q, 96, 19)", gotPath, gotCols, gotRows, badFile)
	}
	if !strings.Contains(out.Text, i18n.Lookup("en").LightboxDecodeError) {
		t.Fatalf("expected graceful LightboxDecodeError fallback:\n%s", out.Text)
	}
	for i, ln := range out.Lines {
		if w := term.VisibleWidth(ln); w != 100 {
			t.Errorf("fallback lightbox line %d width = %d, want 100", i, w)
		}
	}
}

func TestDashboardMediaClearAllLightboxTabSwitchAndGalleryDeleteKeys(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_LANGUAGE", "")
	t.Setenv("AGY_HUD_LANG", "")

	const convID = "conv-media-clearall"
	uploadedDir := filepath.Join(core.BrainDir(convID), ".user_uploaded")
	stagedDir := core.StagedMediaDir(convID)

	// Already-submitted file on disk must NEVER be deleted by Clear All or Shift+X!
	uploadedKeep := createSolidPNG(t, filepath.Join(uploadedDir, "keep-history.png"), 8, 8, color.RGBA{R: 150, G: 150, B: 150, A: 255})

	s1 := createSolidPNG(t, filepath.Join(stagedDir, "a.png"), 8, 8, color.RGBA{R: 250, G: 100, B: 50, A: 255})
	s2 := createSolidPNG(t, filepath.Join(stagedDir, "b.png"), 8, 8, color.RGBA{R: 50, G: 150, B: 250, A: 255})
	s3 := createSolidPNG(t, filepath.Join(stagedDir, "c.png"), 8, 8, color.RGBA{R: 80, G: 220, B: 120, A: 255})

	now := time.Now().UTC()
	staged := []core.StagedMediaItem{
		{ID: "stg-a", Index: 1, Name: "a.png", Path: s1, Mime: "image/png", Width: 8, Height: 8, Bytes: 96, EstTokens: 85, Source: "pasted"},
		{ID: "stg-b", Index: 2, Name: "b.png", Path: s2, Mime: "image/png", Width: 8, Height: 8, Bytes: 96, EstTokens: 85, Source: "clipboard"},
		{ID: "stg-c", Index: 3, Name: "c.png", Path: s3, Mime: "image/png", Width: 8, Height: 8, Bytes: 96, EstTokens: 85, Source: "file"},
	}
	if err := core.WriteJSONAtomic(core.StagedManifestPath(convID), staged); err != nil {
		t.Fatal(err)
	}
	seed := core.HudSnapshot{
		GeneratedAt:    now,
		ConversationID: convID,
		SessionID:      convID,
		Config:         core.DefaultConfig(),
	}
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(convID), seed); err != nil {
		t.Fatal(err)
	}

	st := NewState(Options{
		SessionID:  convID,
		InitialTab: TabGitMedia,
	})
	if len(st.MediaEntries()) != 3 {
		t.Fatalf("initial MediaEntries len = %d, want 3", len(st.MediaEntries()))
	}

	// Open Lightbox, then press '1' -> closes Lightbox and switches to Tab 1!
	pressKey(st, term.KeySpace, ' ')
	if !st.MediaZoomOpen {
		t.Fatal("expected Space on Tab 3 to open Lightbox")
	}
	pressKey(st, term.KeyRune, '1')
	if st.MediaZoomOpen || st.ActiveTab != TabSwarmSessions {
		t.Fatalf("after '1' in Lightbox: open=%v tab=%d, want false/1", st.MediaZoomOpen, st.ActiveTab)
	}

	// Switch back to Tab 3, delete index 0 (pre-send a.png) using 'd' in gallery mode
	pressKey(st, term.KeyRune, '3')
	pressKey(st, term.KeyRune, 'd')
	if _, err := os.Stat(s1); !os.IsNotExist(err) {
		t.Fatalf("expected %s deleted by 'd' key, stat err=%v", s1, err)
	}
	if len(st.MediaEntries()) != 2 {
		t.Fatalf("expected 2 entries left after 'd', got %d", len(st.MediaEntries()))
	}

	// Click header [Clear All] button -> removes both remaining staged items ONLY!
	out3 := RenderFrame(st, 120, 32)
	clickRect(st, findRectByID(t, out3, "media:clear-all"))
	if _, err := os.Stat(s2); !os.IsNotExist(err) {
		t.Fatalf("expected %s deleted by Clear All, stat err=%v", s2, err)
	}
	if _, err := os.Stat(s3); !os.IsNotExist(err) {
		t.Fatalf("expected %s deleted by Clear All, stat err=%v", s3, err)
	}
	if len(st.MediaEntries()) != 0 {
		t.Fatalf("expected 0 entries after Clear All, got %d", len(st.MediaEntries()))
	}

	// Verify Shift+X clears recreated pre-send staged media too
	s4 := createSolidPNG(t, filepath.Join(stagedDir, "d.png"), 8, 8, color.RGBA{R: 200, G: 200, B: 50, A: 255})
	if err := core.WriteJSONAtomic(core.StagedManifestPath(convID), []core.StagedMediaItem{
		{ID: "stg-d", Index: 1, Name: "d.png", Path: s4, Mime: "image/png", Width: 8, Height: 8, Bytes: 96, EstTokens: 85, Source: "pasted"},
	}); err != nil {
		t.Fatal(err)
	}
	st.Reload()
	if len(st.MediaEntries()) != 1 {
		t.Fatalf("expected 1 reloaded pre-send entry, got %d", len(st.MediaEntries()))
	}
	pressKey(st, term.KeyRune, 'X')
	if _, err := os.Stat(s4); !os.IsNotExist(err) {
		t.Fatalf("expected %s deleted by Shift+X, stat err=%v", s4, err)
	}
	if len(st.MediaEntries()) != 0 {
		t.Fatalf("expected 0 entries after Shift+X, got %d", len(st.MediaEntries()))
	}

	// Verify already-submitted .user_uploaded/ image was NEVER deleted!
	if _, err := os.Stat(uploadedKeep); err != nil {
		t.Fatalf("already-submitted .user_uploaded/ file should never be deleted: %v", err)
	}
}

func TestDashboardTab1IsolationPendingSessionAndTab4GlobalSessions(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_LANGUAGE", "")
	t.Setenv("AGY_HUD_LANG", "")

	// Seed a real global conversation on disk WITH an active swarm (2 live workers + 1 killed worker)
	const globalConvID = "conv-global-active"
	globalPct := 54.0
	globalSnap := core.HudSnapshot{
		GeneratedAt:    time.Now().UTC(),
		ConversationID: globalConvID,
		SessionID:      globalConvID,
		Config:         core.DefaultConfig(),
		Status: &core.StatusLineData{
			ConversationID:    globalConvID,
			ConversationTitle: "Global Active Feature",
			AgentState:        core.AgentStateWorking,
			Model:             &core.StatusLineModelInfo{DisplayName: "Gemini 4 Neon"},
			ContextWindow:     &core.StatusLineContext{UsedPercentage: &globalPct},
		},
		Transcript: core.TranscriptSummary{StepCount: 12},
	}
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(globalConvID), globalSnap); err != nil {
		t.Fatal(err)
	}
	if err := core.WriteJSONAtomic(core.LatestSessionPointerPath(), core.LatestSessionPointer{
		ConversationID: globalConvID,
		SessionID:      globalConvID,
		UpdatedAt:      time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	// Write a real swarm roster for globalConvID with 2 live workers + 1 killed worker!
	roster := core.SwarmRosterFile{
		Title: "global-swarm",
		Members: map[string]core.SwarmMemberEntry{
			"coordinator": {Role: "coordinator", DesiredState: "working", AppliedModel: "Gemini 4", ConversationID: "coord-1"},
			"builder":     {Role: "worker", DesiredState: "waiting", AppliedModel: "Gemini 4", ConversationID: "worker-b"},
			"dead-agent":  {Role: "worker", DesiredState: "killed", AppliedModel: "Gemini 4", ConversationID: "worker-dead"},
		},
	}
	if err := core.WriteJSONAtomic(filepath.Join(core.SwarmDir(globalConvID), "members.json"), roster); err != nil {
		t.Fatal(err)
	}

	// Now open a brand-new ephemeral `pending-<wrapID>` session with 1 pre-send staged image!
	const pendingID = "pending-wrap42"
	pendingPNG := createSolidPNG(t, filepath.Join(core.StagedMediaDir(pendingID), "draft-shot.png"), 8, 8, color.RGBA{R: 56, G: 189, B: 248, A: 255})
	if err := core.WriteJSONAtomic(core.StagedManifestPath(pendingID), []core.StagedMediaItem{
		{ID: "stg-pend-1", Index: 1, Name: "draft-shot.png", Path: pendingPNG, Mime: "image/png", Width: 8, Height: 8, Bytes: 120, EstTokens: 85, Source: "pasted"},
	}); err != nil {
		t.Fatal(err)
	}

	var copied string
	st := NewState(Options{
		SessionID:  pendingID,
		InitialTab: TabSwarmSessions,
		ActionDeps: actions.ActionDeps{
			CopyText: func(txt string) error { copied = txt; return nil },
		},
	})

	// 1. Ephemeral pending-<wrapID> session ID MUST be preserved (never hijacked by LatestSessionPointerPath!)
	if st.SessionID != pendingID {
		t.Fatalf("SessionID = %q, want %q", st.SessionID, pendingID)
	}
	if st.Snap.Swarm.Active || len(st.Snap.Swarm.Workers) != 0 {
		t.Fatalf("pending session leaked swarm: %+v", st.Snap.Swarm)
	}

	// 2. Tab 1 renders 0 agents & NEVER leaks foreign global sessions!
	out1 := RenderFrame(st, 120, 30)
	enCat := i18n.Lookup("en")
	if !strings.Contains(out1.Text, enCat.Tab1NoSwarmWorkers) {
		t.Fatalf("Tab 1 for pending session missing Tab1NoSwarmWorkers:\n%s", out1.Text)
	}
	if strings.Contains(out1.Text, shortID(globalConvID)) || strings.Contains(out1.Text, "global-swarm") {
		t.Fatalf("Tab 1 leaked foreign global session %q:\n%s", globalConvID, out1.Text)
	}

	// 3. Pending session loads its OWN pre-send StagedMedia on Tab 3
	if got := len(st.MediaEntries()); got != 1 || st.MediaEntries()[0].Name != "draft-shot.png" {
		t.Fatalf("pending session MediaEntries() = %+v, want [draft-shot.png]", st.MediaEntries())
	}

	// 4. Tab 4 (Global Settings) excludes ephemeral pending-* noise and lists globalConvID with live non-killed swarm count (2, NOT 3!)
	if len(st.Sessions) != 1 || st.Sessions[0].ConversationID != globalConvID {
		t.Fatalf("st.Sessions = %+v, want only [%s] (excluding pending-* noise)", st.Sessions, globalConvID)
	}
	if st.Sessions[0].SwarmWorkers != 2 {
		t.Fatalf("global session SwarmWorkers = %d, want 2 (killed worker excluded)", st.Sessions[0].SwarmWorkers)
	}

	// Test Tab 4 scrolling & exact Rect.Y alignment on a compact 24-row viewport at BOTH width 80 and width 120!
	for _, testW := range []int{80, 120} {
		st.setTab(TabThemeStudio)
		_ = RenderFrame(st, testW, 24)
		wantTogglesStart := 11
		if testW == 80 {
			wantTogglesStart = 12 // barStyles wraps onto an extra line at width 80
		}
		if st.lastTogglesStartRow != wantTogglesStart {
			t.Fatalf("width=%d lastTogglesStartRow = %d, want %d", testW, st.lastTogglesStartRow, wantTogglesStart)
		}
		for i := 0; i < len(StudioToggles)+10; i++ {
			pressKey(st, term.KeyRune, 'j')
			_ = RenderFrame(st, testW, 24)
		}
		if st.ScrollOffset == 0 {
			t.Fatalf("width=%d expected Tab 4 j-scrolling on 24-row viewport to advance ScrollOffset > 0", testW)
		}
		out4Scrolled := RenderFrame(st, testW, 24)
		if !strings.Contains(out4Scrolled.Text, enCat.Tab4GlobalAgentsHeader) {
			t.Fatalf("width=%d scrolled Tab 4 missing Global Agents header:\n%s", testW, out4Scrolled.Text)
		}
		if testW >= 120 && !strings.Contains(out4Scrolled.Text, "🐝 2") {
			t.Fatalf("width=%d scrolled Tab 4 missing 🐝 2 badge:\n%s", testW, out4Scrolled.Text)
		}
		if testW == 80 && !strings.Contains(out4Scrolled.Text, "🐝2") {
			t.Fatalf("width=%d scrolled Tab 4 missing compact 🐝2 badge:\n%s", testW, out4Scrolled.Text)
		}

		// Verify scrolled Rect.Y directly indexes out4Scrolled.Lines[r.Y] containing session ID & resume label!
		selRect := findRectByID(t, out4Scrolled, "sess:select:"+globalConvID)
		resRect := findRectByID(t, out4Scrolled, "sess:resume:"+globalConvID)
		if selRect.Y != resRect.Y || selRect.Y < 0 || selRect.Y >= len(out4Scrolled.Lines) {
			t.Fatalf("width=%d invalid scrolled session rect rows: sel=%+v res=%+v", testW, selRect, resRect)
		}
		plainRow := term.StripANSI(out4Scrolled.Lines[selRect.Y])
		wantIDPrefix := shortID(globalConvID)
		if testW == 80 {
			wantIDPrefix = wantIDPrefix[:9]
		}
		if !strings.Contains(plainRow, wantIDPrefix) {
			t.Fatalf("width=%d scrolled out.Lines[%d] missing session ID %q: %q", testW, selRect.Y, wantIDPrefix, plainRow)
		}
		if !strings.Contains(plainRow, enCat.BtnCopyResume) {
			t.Fatalf("width=%d scrolled out.Lines[%d] missing resume label %q: %q", testW, resRect.Y, enCat.BtnCopyResume, plainRow)
		}
		copied = ""
		clickRect(st, resRect)
		if copied != "/resume "+globalConvID {
			t.Errorf("width=%d Tab 4 Copy /resume = %q, want %q", testW, copied, "/resume "+globalConvID)
		}
	}

	// Verify dash://session/select/<id> sanitizes path-traversal characters cleanly
	st.executeDashboardURI("dash://session/select/..%2Fevil")
	if strings.Contains(st.SessionID, "..") || strings.Contains(st.SessionID, "/") {
		t.Fatalf("dash://session/select did not sanitize SessionID: %q", st.SessionID)
	}
	// Restore pendingID, re-scroll at width 120, and click global session short ID -> inspects globalConvID!
	st.SessionID = pendingID
	st.Reload()
	st.setTab(TabThemeStudio)
	_ = RenderFrame(st, 120, 24)
	for i := 0; i < len(StudioToggles)+10; i++ {
		pressKey(st, term.KeyRune, 'j')
		_ = RenderFrame(st, 120, 24)
	}
	out4Scrolled := RenderFrame(st, 120, 24)
	clickRect(st, findRectByID(t, out4Scrolled, "sess:select:"+globalConvID))
	if st.SessionID != globalConvID {
		t.Fatalf("after clicking sess:select on Tab 4, SessionID = %q, want %q", st.SessionID, globalConvID)
	}
	if len(st.Snap.Swarm.Workers) != 2 {
		t.Fatalf("inspected global session swarm workers = %d, want 2 (killed worker excluded)", len(st.Snap.Swarm.Workers))
	}

	// 5. Tab 1 keyboard navigation moves through current session's Swarm.Workers (not global Sessions)
	st.setTab(TabSwarmSessions)
	_ = RenderFrame(st, 120, 30)
	if st.Cursor != 0 {
		t.Fatalf("initial Tab 1 cursor = %d, want 0", st.Cursor)
	}
	pressKey(st, term.KeyRune, 'j')
	if st.Cursor != 1 {
		t.Fatalf("after 'j' on Tab 1 with 2 workers, Cursor = %d, want 1", st.Cursor)
	}
	// Enter activates selected worker's ConversationID ("worker-b")!
	pressKey(st, term.KeyEnter, 0)
	if st.SessionID != "worker-b" {
		t.Fatalf("after Enter on Tab 1 worker[1], SessionID = %q, want %q", st.SessionID, "worker-b")
	}

	// Test Tab 4 wheel up/down scrolling as well
	st.setTab(TabThemeStudio)
	_ = RenderFrame(st, 120, 24)
	for i := 0; i < 12; i++ {
		st.StepEvent(term.InputEvent{
			Kind:  term.EventMouse,
			Mouse: term.MouseEvent{Action: term.MouseActionWheelDown},
		})
		_ = RenderFrame(st, 120, 24)
	}
	if st.ScrollOffset == 0 {
		t.Fatalf("expected Tab 4 wheel down on 24-row viewport to advance ScrollOffset > 0")
	}
	prevOff := st.ScrollOffset
	st.StepEvent(term.InputEvent{
		Kind:  term.EventMouse,
		Mouse: term.MouseEvent{Action: term.MouseActionWheelUp},
	})
	if st.ScrollOffset >= prevOff {
		t.Fatalf("expected Tab 4 wheel up to decrement ScrollOffset (got %d, prev %d)", st.ScrollOffset, prevOff)
	}

	// Verify Tab 1 renders local Status.Subagents cleanly when Swarm is inactive
	subSnap := core.HudSnapshot{
		ConversationID: "conv-subagents-only",
		SessionID:      "conv-subagents-only",
		Config:         core.DefaultConfig(),
		Status: &core.StatusLineData{
			ConversationID: "conv-subagents-only",
			AgentState:     core.AgentStateWorking,
			Model:          &core.StatusLineModelInfo{DisplayName: "Gemini 4 Neon"},
			Subagents: []core.StatusLineSubagent{
				{Name: "code-reviewer", Model: "Gemini 3.1 Pro", Status: "running"},
				{Name: "test-runner", Model: "Gemini 3.1 Flash", Status: "completed"},
			},
		},
	}
	stSub := NewState(Options{
		SessionID:  "conv-subagents-only",
		InitialTab: TabSwarmSessions,
		Snapshot:   &subSnap,
	})
	outSub := RenderFrame(stSub, 100, 28)
	if !strings.Contains(outSub.Text, "code-reviewer") || !strings.Contains(outSub.Text, "test-runner") {
		t.Fatalf("Tab 1 missing local Subagents:\n%s", outSub.Text)
	}
	if !strings.Contains(outSub.Text, "1 working · 0 waiting · 1 done") {
		t.Fatalf("Tab 1 local Subagents count header mismatch:\n%s", outSub.Text)
	}
	if strings.Contains(outSub.Text, shortID(globalConvID)) {
		t.Fatalf("Tab 1 subagents view leaked foreign global session %q", globalConvID)
	}
	for i, ln := range outSub.Lines {
		if w := term.VisibleWidth(ln); w != 100 {
			t.Errorf("Tab 1 subagents line %d width = %d, want 100", i, w)
		}
	}
}

func TestDashboardTab4EmptyGlobalSessionsMessage(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_LANGUAGE", "")
	t.Setenv("AGY_HUD_LANG", "")

	st := NewState(Options{
		SessionID:  "pending-empty",
		InitialTab: TabThemeStudio,
	})
	if len(st.Sessions) != 0 {
		t.Fatalf("expected 0 discovered global sessions in clean temp dir, got %+v", st.Sessions)
	}
	out4 := RenderFrame(st, 120, 34)
	enCat := i18n.Lookup("en")
	if !strings.Contains(out4.Text, enCat.Tab4GlobalAgentsHeader) || !strings.Contains(out4.Text, enCat.Tab4NoGlobalSessions) {
		t.Fatalf("Tab 4 missing empty global sessions message:\n%s", out4.Text)
	}
	for i, ln := range out4.Lines {
		if w := term.VisibleWidth(ln); w != 120 {
			t.Errorf("Tab 4 empty global sessions line %d width = %d, want 120", i, w)
		}
	}
}
