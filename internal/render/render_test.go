package render

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/i18n"
	"github.com/redpeak5421/antigravity-hud/internal/theme"
	"github.com/redpeak5421/antigravity-hud/internal/width"
)

func makeRichSnapshot() *core.HudSnapshot {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	usedPct := 68.4
	remFrac := float32(0.82)
	resetSec := int64(8040) // 2h14m

	return &core.HudSnapshot{
		GeneratedAt:    now,
		SessionID:      "sess-001",
		ConversationID: "871432cd-1bef-42e7-9122-ba8e677c5680",
		TerminalWidth:  140,
		Status: &core.StatusLineData{
			CWD:               "/Users/dev/Development/Project/antigravity-hud",
			SessionID:         "sess-001",
			ConversationID:    "871432cd-1bef-42e7-9122-ba8e677c5680",
			ConversationTitle: "Build flagship mouse-interactive HUD",
			Model: &core.StatusLineModelInfo{
				ID:          "gemini-3.1-pro-high",
				DisplayName: "Gemini 3.1 Pro",
				Effort:      "high",
			},
			Workspace: &core.StatusLineWorkspace{
				CurrentDir: "/Users/dev/Development/Project/antigravity-hud/internal/render",
				ProjectDir: "/Users/dev/Development/Project/antigravity-hud",
			},
			ContextWindow: &core.StatusLineContext{
				TotalInputTokens:  42000,
				TotalOutputTokens: 8400,
				ContextWindowSize: 200000,
				UsedPercentage:    &usedPct,
				CurrentUsage: &core.StatusLineCurrentUsage{
					InputTokens:          42000,
					CacheReadInputTokens: 94000,
					OutputTokens:         8400,
				},
			},
			Quota: map[string]core.StatusLineQuotaBucket{
				"gemini-pro": {
					RemainingFraction: &remFrac,
					ResetInSeconds:    &resetSec,
				},
			},
			BankedResets: &core.StatusLineBankedResets{
				TotalRemaining: 3,
				ClaimableCount: 1,
			},
			AgentState: core.AgentStateToolUse,
			VCS: &core.StatusLineVCS{
				Type:   "git",
				Branch: "feat/hud",
				Dirty:  true,
			},
			CycleMode: core.CycleModeAuto,
			Sandbox:   &core.StatusLineSandbox{Enabled: true},
			Vim:       &core.StatusLineVim{Mode: "NORMAL"},
			Cost: &core.StatusLineCost{
				TotalUSD:  0.184,
				Estimated: true,
			},
		},
		Config: core.DefaultConfig(),
		Transcript: core.TranscriptSummary{
			StepCount:         18,
			DurationSeconds:   1080, // 18m
			TokPerSec:         86.4,
			TurnTokenHistory:  []int{2100, 3800, 5400, 7200, 9600, 11400},
			EstTurnsToCompact: 9,
			ActiveTools: []core.ToolActivity{
				{Name: "edit_file", Target: "/Users/dev/Development/Project/antigravity-hud/internal/render/render.go", Line: 88, Status: "running", DurationMs: 1400},
			},
			ToolCounts: map[string]int{"read_file": 6, "run_command": 2},
			ToolErrors: map[string]int{"run_command": 1},
			UpdateSteps: []core.StepItem{
				{Title: "Implement width engine", Status: "done"},
				{Title: "Wire spatial Rect hit-targets", Status: "in_progress"},
				{Title: "Benchmark <0.3ms render", Status: "pending"},
			},
			StepsDone:  1,
			StepsTotal: 3,
			TopTokenHogs: []core.TokenHogItem{
				{StepIndex: 12, Kind: "tool", Label: "read_file research.md", Path: "/tmp/research.md", Tokens: 14200},
				{StepIndex: 7, Kind: "media", Label: "ui-screenshot.png", Tokens: 6400},
			},
			DaemonPorts: []core.DaemonPort{
				{Port: 3000, URL: "http://localhost:3000", Command: "npm run dev"},
				{Port: 5173, URL: "http://localhost:5173", Command: "vite"},
			},
		},
		Swarm: core.SwarmSummary{
			Active:       true,
			Title:        "Antigravity HUD Build",
			WorkingCount: 2,
			WaitingCount: 1,
			DoneCount:    2,
			Workers: []core.SwarmWorkerStatus{
				{Name: "data-engine", Model: "Pro", State: "working", Task: "Incremental transcript tailer"},
				{Name: "render-engine", Model: "Pro", State: "working", Task: "Responsive 4-stage HUD renderer"},
				{Name: "media-ux", Model: "Pro", State: "done", Task: "Clipboard & staged media [×]"},
			},
		},
		Git: core.GitSummary{
			Available:    true,
			RepoRoot:     "/Users/dev/Development/Project/antigravity-hud",
			HeadSHA:      "aba9ca9487e1",
			Branch:       "feat/hud",
			Dirty:        true,
			Ahead:        2,
			Behind:       1,
			AddedLines:   148,
			DeletedLines: 23,
			ChangedFiles: 4,
			StashCount:   1,
			IsWorktree:   true,
			RemoteURL:    "https://github.com/redpeak5421/antigravity-hud",
			ModifiedPaths: []core.GitFileChange{
				{Path: "internal/render/render.go", Status: "M", Added: 120, Deleted: 10, FirstLine: 42},
				{Path: "internal/theme/theme.go", Status: "A", Added: 28, Deleted: 13, FirstLine: 1},
			},
		},
		EnvCounts: core.CustomizationCounts{
			Rules:      2,
			MCPServers: 3,
			Skills:     4,
			Hooks:      1,
		},
		Clipboard: &core.ClipboardMedia{
			HasImage:  true,
			Name:      "clipboard.png",
			Mime:      "image/png",
			Width:     3024,
			Height:    1964,
			Bytes:     4_404_019,
			EstTokens: 1540,
		},
		RecentScreenshot: &core.SessionMediaItem{
			ID:    "shot-1",
			Name:  "Screenshot 2026-12-04.png",
			Path:  "/Users/dev/Desktop/Screenshot 2026-12-04.png",
			Bytes: 820_000,
		},
		StagedMedia: []core.StagedMediaItem{
			{ID: "img-1", Index: 1, Name: "bug.png", Path: "/tmp/bug.png", Mime: "image/png", Width: 1440, Height: 900, Bytes: 194560, EstTokens: 920},
			{ID: "img-2", Index: 2, Name: "log.png", Path: "/tmp/log.png", Mime: "image/png", Width: 800, Height: 600, Bytes: 69632, EstTokens: 410},
		},
		Checkpoints: []core.CheckpointEntry{
			{Turn: 4, CommitSHA: "deadbeef1234", Timestamp: now, PromptPreview: "Add mouse interactive pills"},
		},
		Stashes: []core.StashEntry{
			{ID: "st-1", CreatedAt: now, Text: "Refactor drawer layout"},
		},
	}
}

// extractCellSlice extracts characters occupying cell columns [startCol, startCol+widthCols)
// from a plain (ANSI-stripped) line so tests can assert exact spatial Rect alignment.
func extractCellSlice(plainLine string, startCol, widthCols int) string {
	var b strings.Builder
	col := 0
	i := 0
	for i < len(plainLine) {
		// Use VisibleWidth per rune/grapheme via width package
		rem := plainLine[i:]
		g := width.FirstGrapheme(rem)
		if g == "" {
			break
		}
		gw := width.VisibleWidth(g)
		if col >= startCol+widthCols {
			break
		}
		if col+gw > startCol {
			b.WriteString(g)
		}
		col += gw
		i += len(g)
	}
	return b.String()
}

func assertOutputInvariants(t *testing.T, label string, out core.RenderOutput, maxW int) {
	t.Helper()
	if len(out.Lines) == 0 {
		t.Fatalf("[%s] expected non-empty Lines", label)
	}
	// Never emit SGR mouse-tracking enable/disable sequences in render/drawer output!
	for _, forbidden := range []string{"\x1b[?1000", "\x1b[?1002", "\x1b[?1003", "\x1b[?1006"} {
		if strings.Contains(out.Text, forbidden) {
			t.Fatalf("[%s] forbidden SGR mouse sequence %q found in output: %q", label, forbidden, out.Text)
		}
	}
	for li, line := range out.Lines {
		if !utf8.ValidString(line) {
			t.Fatalf("[%s] line %d invalid UTF-8: %q", label, li, line)
		}
		vw := width.VisibleWidth(line)
		if vw > maxW {
			t.Fatalf("[%s] line %d VisibleWidth=%d exceeds maxW=%d:\nplain=%q\nraw=%q",
				label, li, vw, maxW, width.StripANSI(line), line)
		}
		opens, closes := countOSC8Pairs(line)
		if opens != closes {
			t.Fatalf("[%s] line %d unbalanced OSC 8 hyperlinks (opens=%d, closes=%d): %q", label, li, opens, closes, line)
		}
	}
	// Verify every Rect is in-bounds, mutually non-overlapping, never phantom-slicing "…",
	// and uses canonical ARCHITECTURE.md agy-hud:// URIs.
	for i, r := range out.Rects {
		if r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.Y >= len(out.Lines) || r.X+r.W > maxW {
			t.Fatalf("[%s] Rect[%d] %+v out of bounds (lines=%d, maxW=%d)", label, i, r, len(out.Lines), maxW)
		}
		plainLine := width.StripANSI(out.Lines[r.Y])
		lineVisW := width.VisibleWidth(out.Lines[r.Y])
		if r.X+r.W > lineVisW {
			t.Fatalf("[%s] Rect[%d] %+v exceeds line[%d] visible width %d (%q)",
				label, i, r, r.Y, lineVisW, plainLine)
		}
		sliced := strings.TrimSpace(extractCellSlice(plainLine, r.X, r.W))
		if sliced == "…" {
			t.Fatalf("[%s] Rect[%d] %+v slices solely trailing ellipsis \"…\" on line %q", label, i, r, plainLine)
		}
		assertCanonicalURI(t, label, r.ID, r.ActionURI)
		assertCanonicalURI(t, label, r.ID, r.RightURI)
		for j := i + 1; j < len(out.Rects); j++ {
			r2 := out.Rects[j]
			if r.Y == r2.Y && r.X < r2.X+r2.W && r2.X < r.X+r.W {
				t.Fatalf("[%s] overlapping Rects on row %d: %+v vs %+v", label, r.Y, r, r2)
			}
		}
	}
}

func countOSC8Pairs(s string) (opens, closes int) {
	const prefix = "\x1b]8;"
	idx := 0
	for {
		pos := strings.Index(s[idx:], prefix)
		if pos < 0 {
			break
		}
		rest := s[idx+pos+len(prefix):]
		semi := strings.IndexByte(rest, ';')
		if semi < 0 {
			break
		}
		afterSemi := rest[semi+1:]
		end := strings.IndexByte(afterSemi, '\x07')
		stEnd := strings.Index(afterSemi, "\x1b\\")
		termIdx := end
		termLen := 1
		if stEnd >= 0 && (termIdx < 0 || stEnd < termIdx) {
			termIdx = stEnd
			termLen = 2
		}
		if termIdx < 0 {
			break
		}
		uri := afterSemi[:termIdx]
		if uri == "" {
			closes++
		} else {
			opens++
		}
		idx += pos + len(prefix) + semi + 1 + termIdx + termLen
	}
	return opens, closes
}

func assertCanonicalURI(t *testing.T, label, id, uri string) {
	t.Helper()
	if uri == "" || !strings.HasPrefix(uri, "agy-hud://") {
		return
	}
	rest := strings.TrimPrefix(uri, "agy-hud://")
	pathPart := rest
	queryPart := ""
	if qIdx := strings.IndexByte(rest, '?'); qIdx >= 0 {
		pathPart = rest[:qIdx]
		queryPart = rest[qIdx+1:]
	}
	switch {
	case pathPart == "preset/next",
		strings.HasPrefix(pathPart, "preset/set/"),
		pathPart == "theme/next",
		strings.HasPrefix(pathPart, "theme/set/"),
		pathPart == "lang/next",
		strings.HasPrefix(pathPart, "lang/set/"),
		strings.HasPrefix(pathPart, "drawer/toggle/"),
		pathPart == "drawer/close",
		pathPart == "clip/clear",
		pathPart == "clip/optimize",
		pathPart == "clip/preview",
		pathPart == "stage/add-screenshot" && strings.Contains(queryPart, "path="),
		strings.HasPrefix(pathPart, "stage/rm/"),
		strings.HasPrefix(pathPart, "stage/pin/"),
		pathPart == "stage/clear",
		pathPart == "media/viewer",
		strings.HasPrefix(pathPart, "media/viewer/"),
		strings.HasPrefix(pathPart, "media/preview/"),
		strings.HasPrefix(pathPart, "media/rm/"),
		pathPart == "media/clear",
		strings.HasPrefix(pathPart, "checkpoint/undo/"),
		strings.HasPrefix(pathPart, "stash/pop/"),
		strings.HasPrefix(pathPart, "stash/rm/"),
		pathPart == "dashboard/open",
		strings.HasPrefix(pathPart, "dashboard/open/"),
		pathPart == "copy" && strings.Contains(queryPart, "text="):
		return
	default:
		t.Fatalf("[%s] Rect %q emitted non-canonical agy-hud:// URI: %q", label, id, uri)
	}
}

func TestResponsiveWidthsPresetsLineWrapsIconsAndBars(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("AGY_HUD_COLOR_TIER", "truecolor")
	t.Setenv("AGY_HUD_OSC8", "1")

	widths := []int{25, 35, 45, 50, 72, 95, 100, 120, 160, 180}
	presets := []core.Preset{core.PresetZen, core.PresetCompact, core.PresetStandard, core.PresetFull}
	wraps := []core.LineWrap{core.LineWrapFold, core.LineWrapHybrid, core.LineWrapShed}
	icons := []core.IconMode{core.IconModeUnicode, core.IconModeNerdFont, core.IconModeASCII}
	bars := []core.BarStyle{core.BarStyleSmooth, core.BarStyleBlock, core.BarStyleDot, core.BarStyleBraille, core.BarStyleASCII}

	for _, w := range widths {
		for _, p := range presets {
			for _, wrap := range wraps {
				snap := makeRichSnapshot()
				snap.TerminalWidth = w
				snap.Config = core.PresetConfig(p)
				snap.Config.LineWrap = wrap
				snap.Config.OSC8Links = true
				snap.Config.OSC8Actions = true
				label := fmt.Sprintf("w=%d/preset=%s/wrap=%s", w, p, wrap)
				out := Render(snap)
				assertOutputInvariants(t, label, out, w)
			}
		}
	}

	// Test all IconModes & BarStyles across widths
	for _, ic := range icons {
		for _, bs := range bars {
			for _, w := range []int{35, 72, 120} {
				snap := makeRichSnapshot()
				snap.TerminalWidth = w
				snap.Config = core.PresetConfig(core.PresetFull)
				snap.Config.IconMode = ic
				snap.Config.Display.BarStyle = bs
				out := Render(snap)
				assertOutputInvariants(t, fmt.Sprintf("icon=%s/bar=%s/w=%d", ic, bs, w), out, w)
			}
		}
	}
}

func TestCJKEmojiPathsAndColorTiers(t *testing.T) {
	t.Setenv("AGY_HUD_OSC8", "1")
	snap := makeRichSnapshot()
	snap.Status.Workspace.ProjectDir = "/Users/dev/🚀量子引擎项目"
	snap.Status.Workspace.CurrentDir = "/Users/dev/🚀量子引擎项目/👩‍💻核心渲染器/子包"
	snap.Git.Branch = "feat/中文分支👨‍👩‍👧‍👦测试"
	snap.StagedMedia[0].Name = "👨‍👩‍👧‍👦界面截图.png"
	snap.Transcript.UpdateSteps[1].Title = "实现响应式终端宽度折叠与中文截断"
	snap.Checkpoints[0].PromptPreview = "修复窄终端中文截断和幽灵坐标边界测试"
	snap.Swarm.Workers[0].Name = "数据引擎-worker"

	tiers := []string{"none", "ansi16", "ansi256", "truecolor"}
	for _, tier := range tiers {
		t.Setenv("AGY_HUD_COLOR_TIER", tier)
		if tier == "none" {
			t.Setenv("NO_COLOR", "1")
		} else {
			t.Setenv("NO_COLOR", "")
		}
		for _, themeName := range core.BuiltInThemes {
			for _, w := range []int{25, 35, 45, 50, 72, 95, 100, 120, 160, 180} {
				snap.TerminalWidth = w
				snap.Config = core.PresetConfig(core.PresetFull)
				snap.Config.Theme = themeName
				snap.Config.OSC8Links = (tier != "none")
				snap.Config.OSC8Actions = (tier != "none")
				out := Render(snap)
				assertOutputInvariants(t, fmt.Sprintf("tier=%s/theme=%s/w=%d", tier, themeName, w), out, w)
				if tier == "none" && strings.Contains(out.Text, "\x1b[") {
					t.Fatalf("NO_COLOR emitted SGR escape sequences: %q", out.Text)
				}
			}
		}
		// Also test all 7 Drawers with CJK/ZWJ Emoji + OSC8 across extreme widths!
		for _, kind := range core.AllDrawerKinds {
			for _, w := range []int{25, 45, 72, 100, 160} {
				snap.Config = core.PresetConfig(core.PresetFull)
				snap.Config.OSC8Links = (tier != "none")
				snap.Config.OSC8Actions = (tier != "none")
				dOut := RenderDrawer(snap, kind, w)
				assertOutputInvariants(t, fmt.Sprintf("cjk-drawer=%s/tier=%s/w=%d", kind, tier, w), dOut, w)
			}
		}
	}
}

func TestExactRectHitTestingForAllInteractivePillsAndSubActions(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("AGY_HUD_COLOR_TIER", "truecolor")

	snap := makeRichSnapshot()
	snap.TerminalWidth = 180
	snap.Config = core.PresetConfig(core.PresetFull)
	snap.Config.Display.ShowClipboard = true // opt-in clipboard widgets for hit-testing
	snap.SessionMedia = []core.SessionMediaItem{
		{ID: "up-pasted_1.png", Name: "pasted_1.png", Width: 640, Height: 400, Bytes: 48_000, Source: "pasted"},
	}
	snap.UI.HoveredID = "clip.clear"

	out := Render(snap)
	assertOutputInvariants(t, "hit-rects-180", out, 180)

	rectByID := make(map[string]core.Rect, len(out.Rects))
	for _, r := range out.Rects {
		rectByID[r.ID] = r
		// Verify 100% in-TUI ActionURIs — ZERO external file://, cursor://, vscode://, http://, https://!
		if r.ActionURI != "" && !strings.HasPrefix(r.ActionURI, "agy-hud://") {
			t.Fatalf("Rect %q emitted external ActionURI %q (must be 100%% in-TUI agy-hud://)", r.ID, r.ActionURI)
		}
		// Post-submission SessionMedia MUST NEVER render in HUD!
		if strings.HasPrefix(r.ID, "media.") {
			t.Fatalf("post-submission SessionMedia leaked into HUD Rects: %+v", r)
		}
	}

	expectedSubstrings := map[string]struct {
		glyph     string
		uriPrefix string
	}{
		"pill.model":      {"Gemini 3.1 Pro", "agy-hud://drawer/toggle/theme"},
		"pill.project":    {"render", "agy-hud://drawer/toggle/git"},
		"pill.git":        {"feat/hud*", "agy-hud://drawer/toggle/git"},
		"checkpoint.undo": {"Undo", "agy-hud://checkpoint/undo/4"},
		"ctrl.preset":     {"Full", "agy-hud://preset/next"},
		"ctrl.theme":      {"🎨", "agy-hud://theme/next"},
		"ctrl.dashboard":  {"≡", "agy-hud://dashboard/open"},
		"pill.context":    {"68%", "agy-hud://drawer/toggle/context"},
		"pill.quota":      {"82%", "agy-hud://drawer/toggle/quota"},
		"pill.tools":      {"edit_file", "agy-hud://drawer/toggle/tools"},
		"pill.agents":     {"Swarm", "agy-hud://drawer/toggle/agents"},
		"pill.todos":      {"1/3", "agy-hud://drawer/toggle/tools"},
		"pill.clipboard":  {"Clip", "agy-hud://drawer/toggle/media"},
		"clip.preview":    {"🔍", "agy-hud://media/viewer/clipboard"},
		"clip.optimize":   {"⚡", "agy-hud://clip/optimize"},
		"clip.clear":      {"×", "agy-hud://clip/clear"},
		"stage.item.1":    {"#1 bug.png 1440×900", "agy-hud://media/viewer/img-1"},
		"stage.preview.1": {"🔍", "agy-hud://media/viewer/img-1"},
		"stage.rm.img-1":  {"×", "agy-hud://stage/rm/img-1"},
		"stage.rm.img-2":  {"×", "agy-hud://stage/rm/img-2"},
		"stage.clear":     {"×All", "agy-hud://stage/clear"},
		"stash.pop":       {"Pop", "agy-hud://stash/pop/st-1"},
		"port.3000":       {":3000", "agy-hud://drawer/toggle/tools"},
	}

	for id, want := range expectedSubstrings {
		r, ok := rectByID[id]
		if !ok {
			t.Fatalf("missing expected interactive Rect ID %q; got IDs: %v", id, keysOf(rectByID))
		}
		if !strings.HasPrefix(r.ActionURI, want.uriPrefix) {
			t.Fatalf("Rect %q ActionURI = %q, want prefix %q", id, r.ActionURI, want.uriPrefix)
		}
		plainLine := width.StripANSI(out.Lines[r.Y])
		slice := extractCellSlice(plainLine, r.X, r.W)
		if !strings.Contains(slice, want.glyph) {
			t.Fatalf("Rect %q at (X=%d, Y=%d, W=%d) sliced %q from line %q, expected to contain %q",
				id, r.X, r.Y, r.W, slice, plainLine, want.glyph)
		}
		if !r.Contains(r.X, r.Y) || !r.Contains(r.X+r.W-1, r.Y) {
			t.Fatalf("Rect.Contains failed for %+v", r)
		}
	}

	// Verify [≡] (ctrl.dashboard) ALWAYS appears across ALL presets (including Compact and Zen)
	// whenever terminal width >= 85 cols (stage2Medium and stage1Full), and preset tooltip excludes Zen!
	for _, w := range []int{85, 100, 140} {
		for _, p := range []core.Preset{core.PresetZen, core.PresetCompact, core.PresetStandard, core.PresetFull} {
			pSnap := makeRichSnapshot()
			pSnap.TerminalWidth = w
			pSnap.Config = core.PresetConfig(p)
			pOut := Render(pSnap)
			foundDash := false
			foundPreset := false
			for _, r := range pOut.Rects {
				if r.ID == "ctrl.dashboard" && strings.HasPrefix(r.ActionURI, "agy-hud://dashboard/open") {
					foundDash = true
				}
				if r.ID == "ctrl.preset" {
					foundPreset = true
					if r.Tooltip != "Cycle HUD preset (compact -> standard -> full)" {
						t.Fatalf("preset=%s w=%d unexpected ctrl.preset tooltip %q", p, w, r.Tooltip)
					}
				}
			}
			if !foundDash {
				t.Fatalf("expected ctrl.dashboard [≡] in preset=%s at w=%d", p, w)
			}
			if !foundPreset {
				t.Fatalf("expected ctrl.preset in preset=%s at w=%d", p, w)
			}
		}
	}

	// Verify ZERO external ActionURIs across all 7 drawers as well.
	for _, kind := range core.AllDrawerKinds {
		dOut := RenderDrawer(snap, kind, 140)
		for _, r := range dOut.Rects {
			if r.ActionURI != "" && !strings.HasPrefix(r.ActionURI, "agy-hud://") {
				t.Fatalf("Drawer %q Rect %q emitted external ActionURI %q", kind, r.ID, r.ActionURI)
			}
		}
	}
}

func TestSignalToNoiseGatingThresholdsAndQuotaPace(t *testing.T) {
	t.Setenv("NO_COLOR", "1")

	// Idle minimal snapshot with $0.002 (< $0.005), 0 media, 0 agents, 0 steps, 0 stash, 0 ports
	used := 42.0
	idle := &core.HudSnapshot{
		ConversationID: "c-idle",
		TerminalWidth:  120,
		Config:         core.PresetConfig(core.PresetStandard),
		Status: &core.StatusLineData{
			Model:         &core.StatusLineModelInfo{DisplayName: "Gemini 3.1 Pro", Effort: "medium"},
			ContextWindow: &core.StatusLineContext{UsedPercentage: &used, ContextWindowSize: 200000},
			Cost:          &core.StatusLineCost{TotalUSD: 0.002},
		},
	}
	outIdle := Render(idle)
	if strings.Contains(outIdle.Text, "$0.00") || strings.Contains(outIdle.Text, "Swarm") || strings.Contains(outIdle.Text, "Clip") || strings.Contains(outIdle.Text, "Pop") {
		t.Fatalf("signal-to-noise gating leaked empty/zero widgets: %q", outIdle.Text)
	}

	// Compact-soon alert at 84% + fast quota burn pace (15% left with 4h30m remaining on 5h window)
	used84 := 84.0
	rem15 := float32(0.15)
	reset4h30 := int64(16200)
	idle.Status.ContextWindow.UsedPercentage = &used84
	idle.Status.Quota = map[string]core.StatusLineQuotaBucket{
		"pro": {RemainingFraction: &rem15, ResetInSeconds: &reset4h30},
	}
	out84 := Render(idle)
	if !strings.Contains(out84.Text, "compact soon") {
		t.Fatalf("expected compact-soon alert at 84%%, got %q", out84.Text)
	}
	if !strings.Contains(out84.Text, "▼fast") {
		t.Fatalf("expected ▼fast quota pace indicator, got %q", out84.Text)
	}

	// Critical alert at 93% + safe quota pace (85% left with 1h remaining)
	used93 := 93.0
	rem85 := float32(0.85)
	reset1h := int64(3600)
	idle.Status.ContextWindow.UsedPercentage = &used93
	idle.Status.Quota["pro"] = core.StatusLineQuotaBucket{RemainingFraction: &rem85, ResetInSeconds: &reset1h}
	out93 := Render(idle)
	if !strings.Contains(out93.Text, "/compact") {
		t.Fatalf("expected critical /compact alert at 93%%, got %q", out93.Text)
	}
	if !strings.Contains(out93.Text, "▲safe") {
		t.Fatalf("expected ▲safe quota pace indicator, got %q", out93.Text)
	}
}

func TestAllSevenDrawersAcrossWidths(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("AGY_HUD_COLOR_TIER", "truecolor")
	t.Setenv("AGY_HUD_OSC8", "1")

	snap := makeRichSnapshot()
	snap.Config.OSC8Links = true
	snap.Config.OSC8Actions = true
	widths := []int{25, 35, 45, 50, 72, 95, 100, 120, 160, 180}

	if noneOut := RenderDrawer(snap, core.DrawerNone, 120); len(noneOut.Lines) != 0 {
		t.Fatalf("expected empty RenderOutput for DrawerNone, got %d lines", len(noneOut.Lines))
	}

	for _, kind := range core.AllDrawerKinds {
		for _, w := range widths {
			out := RenderDrawer(snap, kind, w)
			label := fmt.Sprintf("drawer=%s/w=%d", kind, w)
			assertOutputInvariants(t, label, out, w)

			// Verify drawer close button `[×]` Rect exists and matches visible glyph
			foundClose := false
			for _, r := range out.Rects {
				if r.ID == "drawer.close" {
					foundClose = true
					plain := width.StripANSI(out.Lines[r.Y])
					gotSlice := extractCellSlice(plain, r.X, r.W)
					if !strings.Contains(gotSlice, "×") {
						t.Fatalf("[%s] drawer.close slice = %q, expected × in line %q", label, gotSlice, plain)
					}
				}
			}
			if !foundClose {
				t.Fatalf("[%s] missing drawer.close Rect", label)
			}
		}
	}

	// Nil snapshot safety
	nilOut := Render(nil)
	if len(nilOut.Lines) == 0 {
		t.Fatalf("Render(nil) returned empty lines")
	}
}

func TestPureForegroundNoBackgroundOrReverseSGR(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("AGY_HUD_COLOR_TIER", "")
	t.Setenv("COLORTERM", "truecolor")

	for _, themeName := range core.BuiltInThemes {
		for _, hoveredID := range []string{"", "pill.model", "pill.context", "clip.clear"} {
			snap := makeRichSnapshot()
			snap.TerminalWidth = 160
			snap.Config = core.PresetConfig(core.PresetFull)
			snap.Config.Theme = themeName
			snap.UI.HoveredID = hoveredID
			out := Render(snap)
			if strings.Contains(out.Text, "\x1b[48;") || strings.Contains(out.Text, "\x1b[7") {
				t.Fatalf("Render(theme=%q, hover=%q) emitted background/reverse SGR:\n%q", themeName, hoveredID, out.Text)
			}
			if strings.Contains(out.Text, "\x1b[2m") {
				t.Fatalf("Render(theme=%q, hover=%q) emitted double-dim \\x1b[2m in truecolor:\n%q", themeName, hoveredID, out.Text)
			}
		}

		for _, kind := range core.AllDrawerKinds {
			snap := makeRichSnapshot()
			snap.Config = core.PresetConfig(core.PresetFull)
			snap.Config.Theme = themeName
			dOut := RenderDrawer(snap, kind, 140)
			if strings.Contains(dOut.Text, "\x1b[48;") || strings.Contains(dOut.Text, "\x1b[7") {
				t.Fatalf("RenderDrawer(theme=%q, kind=%q) emitted background/reverse SGR:\n%q", themeName, kind, dOut.Text)
			}
			if strings.Contains(dOut.Text, "\x1b[2m") {
				t.Fatalf("RenderDrawer(theme=%q, kind=%q) emitted double-dim \\x1b[2m in truecolor:\n%q", themeName, kind, dOut.Text)
			}
		}
	}
}

func TestDefaultRenderZeroOSC8AndInlineMediaHalfBlockThumbnail(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("AGY_HUD_OSC8", "")
	t.Setenv("AGY_HUD_COLOR_TIER", "")
	t.Setenv("STY", "")
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("SSH_CLIENT", "")
	t.Setenv("SSH_TTY", "")
	t.Setenv("TERM_PROGRAM", "")

	// 1. Default render emits ZERO OSC 8 hyperlinks (neither external links nor agy-hud://,
	//    preventing Ghostty/terminal link popups; pure-Go PTY mouse handles clicks via spatial Rects),
	//    ignores unpasted Clipboard, and still populates canonical agy-hud:// Rects!
	for _, p := range []core.Preset{core.PresetZen, core.PresetCompact, core.PresetStandard, core.PresetFull} {
		snap := makeRichSnapshot()
		snap.TerminalWidth = 160
		snap.Config = core.PresetConfig(p)
		snap.StagedMedia = nil
		snap.SessionMedia = nil
		if snap.Config.OSC8Links || snap.Config.OSC8Actions {
			t.Fatalf("PresetConfig(%q) expected OSC8Links=false and OSC8Actions=false, got %v/%v", p, snap.Config.OSC8Links, snap.Config.OSC8Actions)
		}
		out := Render(snap)
		assertOutputInvariants(t, "default-zero-osc8-"+string(p), out, 160)
		if strings.Contains(out.Text, "\x1b]8;") || strings.Contains(out.Text, "agy-hud://") {
			t.Fatalf("default preset %q emitted unexpected OSC 8 hyperlink/action: %q", p, out.Text)
		}
		for _, extScheme := range []string{"file://", "https://", "http://", "cursor://", "vscode://", "zed://"} {
			if strings.Contains(out.Text, extScheme) {
				t.Fatalf("default preset %q leaked external link %q: %q", p, extScheme, out.Text)
			}
		}
		if len(out.Rects) == 0 {
			t.Fatalf("default preset %q missing spatial mouse Rects", p)
		}
		plain := width.StripANSI(out.Text)
		if strings.Contains(plain, "Clip") || strings.Contains(plain, "Shot") {
			t.Fatalf("preset %q leaked unpasted clipboard/screenshot pill by default: %q", p, plain)
		}

		// When DockActive == true, ALL OSC 8 hyperlinks remain off as well!
		dockSnap := *snap
		dockSnap.UI.DockActive = true
		dockOut := Render(&dockSnap)
		assertOutputInvariants(t, "dock-zero-osc8-"+string(p), dockOut, 160)
		if strings.Contains(dockOut.Text, "\x1b]8;") {
			t.Fatalf("dock preset %q emitted unexpected OSC 8 hyperlink when DockActive=true: %q", p, dockOut.Text)
		}
	}

	// 2. Post-submission SessionMedia NEVER renders in HUD Row 2 or DrawerMedia, while
	//    pre-submission StagedMedia renders `[#1 ... 64×32 👁 🔍 ×]` in ALL presets
	//    AND renders a 24-bit TrueColor half-block (`▀`) thumbnail INSIDE DrawerMedia!
	imgDir := t.TempDir()
	imgPath := filepath.Join(imgDir, "staged_media_1.png")
	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 3), G: uint8(y * 6), B: 220, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imgPath, pngBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	// 2a. SessionMedia-only snapshot must NOT render in HUD or DrawerMedia!
	postOnly := makeRichSnapshot()
	postOnly.TerminalWidth = 160
	postOnly.Config = core.PresetConfig(core.PresetStandard)
	postOnly.StagedMedia = nil
	postOnly.SessionMedia = []core.SessionMediaItem{
		{
			ID:        "up-sent_already.png",
			Name:      "sent_already.png",
			Path:      imgPath,
			URI:       "file://" + imgPath,
			Mime:      "image/png",
			Width:     64,
			Height:    32,
			Bytes:     int64(pngBuf.Len()),
			EstTokens: 85,
			Source:    "pasted",
		},
	}
	postHud := Render(postOnly)
	if strings.Contains(width.StripANSI(postHud.Text), "sent_already") || strings.Contains(width.StripANSI(postHud.Text), "64×32") {
		t.Fatalf("post-submission SessionMedia leaked into HUD bar:\n%s", width.StripANSI(postHud.Text))
	}
	postDrawer := RenderDrawer(postOnly, core.DrawerMedia, 100)
	if strings.Contains(width.StripANSI(postDrawer.Text), "sent_already") || strings.Contains(postDrawer.Text, "▀") {
		t.Fatalf("post-submission SessionMedia leaked into DrawerMedia:\n%s", width.StripANSI(postDrawer.Text))
	}
	if !strings.Contains(width.StripANSI(postDrawer.Text), i18n.Lookup("en").DrawerMediaEmpty) {
		t.Fatalf("expected DrawerMediaEmpty when only post-submission SessionMedia exists, got:\n%s", width.StripANSI(postDrawer.Text))
	}

	// 2b. Pre-submission StagedMedia renders `#1`, dims, `🔍`, `×` (single unambiguous preview button, NO `👁`) across all presets!
	for _, p := range []core.Preset{core.PresetZen, core.PresetCompact, core.PresetStandard, core.PresetFull} {
		snap := makeRichSnapshot()
		snap.TerminalWidth = 160
		snap.Config = core.PresetConfig(p)
		snap.SessionMedia = nil
		snap.StagedMedia = []core.StagedMediaItem{
			{
				ID:        "img-staged1",
				Index:     1,
				Name:      "staged_media_1.png",
				Path:      imgPath,
				URI:       "file://" + imgPath,
				Mime:      "image/png",
				Width:     64,
				Height:    32,
				Bytes:     int64(pngBuf.Len()),
				EstTokens: 85,
				Source:    "pasted",
			},
		}
		out := Render(snap)
		assertOutputInvariants(t, "staged-media-"+string(p), out, 160)
		plain := width.StripANSI(out.Text)
		if !strings.Contains(plain, "#1") || !strings.Contains(plain, "64×32") || !strings.Contains(plain, "🔍") || !strings.Contains(plain, "×") {
			t.Fatalf("preset %q missing staged #1 / dims / 🔍 / × in HUD: %q", p, plain)
		}
		if strings.Contains(plain, "👁") {
			t.Fatalf("preset %q leaked redundant ambiguous-width 👁 glyph in staged pill: %q", p, plain)
		}
		foundItem, foundPreview, foundRm := false, false, false
		for _, r := range out.Rects {
			if r.ID == "stage.item.1" && strings.HasPrefix(r.ActionURI, "agy-hud://media/viewer/img-staged1") {
				foundItem = true
			}
			if r.ID == "stage.preview.1" && strings.HasPrefix(r.ActionURI, "agy-hud://media/viewer/img-staged1") {
				foundPreview = true
			}
			if strings.HasPrefix(r.ID, "stage.zoom.") {
				t.Fatalf("preset %q emitted deprecated stage.zoom Rect: %+v", p, r)
			}
			if r.ID == "stage.rm.img-staged1" && strings.HasPrefix(r.ActionURI, "agy-hud://stage/rm/img-staged1") {
				foundRm = true
			}
		}
		if !foundItem || !foundPreview || !foundRm {
			t.Fatalf("preset %q missing inline staged media item/preview/rm rects: item=%v preview=%v rm=%v text=%q", p, foundItem, foundPreview, foundRm, plain)
		}
	}

	// Narrow stage renders compact `[#1 🔍 ×]` with exact hit-targets and zero `👁`.
	narrowStaged := makeRichSnapshot()
	narrowStaged.TerminalWidth = 65
	narrowStaged.Config = core.PresetConfig(core.PresetStandard)
	narrowStaged.StagedMedia = []core.StagedMediaItem{
		{ID: "img-narrow1", Index: 1, Name: "very_long_filename.png", Width: 2322, Height: 444, Bytes: 40960},
	}
	narrowOut := Render(narrowStaged)
	assertOutputInvariants(t, "staged-media-narrow-65", narrowOut, 65)
	if !strings.Contains(width.StripANSI(narrowOut.Text), "[#1 🔍 ×]") {
		t.Fatalf("expected narrow staged pill `[#1 🔍 ×]`, got:\n%s", width.StripANSI(narrowOut.Text))
	}

	// DrawerMedia renders clean, readable staged image rows with `[🔍 Preview] [📌] [×]` and NO blurry inline `▀` thumbnail smudge!
	snapDrawer := makeRichSnapshot()
	snapDrawer.Config = core.DefaultConfig()
	snapDrawer.SessionMedia = nil
	snapDrawer.StagedMedia = []core.StagedMediaItem{
		{
			ID:        "img-staged1",
			Index:     1,
			Name:      "staged_media_1.png",
			Path:      imgPath,
			URI:       "file://" + imgPath,
			Mime:      "image/png",
			Width:     64,
			Height:    32,
			Bytes:     int64(pngBuf.Len()),
			EstTokens: 85,
			Source:    "pasted",
			Pinned:    false,
		},
		{
			ID:        "img-staged2",
			Index:     2,
			Name:      "pinned_shot.png",
			Path:      imgPath,
			URI:       "file://" + imgPath,
			Mime:      "image/png",
			Width:     2322,
			Height:    444,
			Bytes:     128_000,
			EstTokens: 420,
			Source:    "pasted",
			Pinned:    true,
		},
	}
	snapDrawer.UI.PreviewMediaID = "img-staged1"

	for _, w := range []int{25, 45, 72, 100, 140} {
		dOut := RenderDrawer(snapDrawer, core.DrawerMedia, w)
		assertOutputInvariants(t, fmt.Sprintf("drawer-media-clean-w=%d", w), dOut, w)
		if strings.Contains(dOut.Text, "▀") {
			t.Fatalf("DrawerMedia(w=%d) still emitted blurry inline half-block ▀:\n%s", w, width.StripANSI(dOut.Text))
		}
		if strings.Contains(dOut.Text, "\x1b[48;") || strings.Contains(dOut.Text, "\x1b[7") {
			t.Fatalf("DrawerMedia(w=%d) emitted forbidden background/reverse SGR:\n%q", w, dOut.Text)
		}
		// Default DrawerMedia emits ZERO OSC 8 hyperlinks (neither external links nor agy-hud://)!
		if strings.Contains(dOut.Text, "\x1b]8;") || strings.Contains(dOut.Text, "agy-hud://") ||
			strings.Contains(dOut.Text, "file://") || strings.Contains(dOut.Text, "https://") {
			t.Fatalf("DrawerMedia(w=%d) emitted unexpected OSC 8 or external hyperlink", w)
		}
		if w >= 100 {
			plainD := width.StripANSI(dOut.Text)
			for _, want := range []string{"staged_media_1.png", "64×32", "pinned_shot.png", "2322×444", "Alt+i"} {
				if !strings.Contains(plainD, want) {
					t.Fatalf("DrawerMedia(w=%d) missing %q:\n%s", w, want, plainD)
				}
			}
			rectMap := make(map[string]core.Rect, len(dOut.Rects))
			for _, r := range dOut.Rects {
				rectMap[r.ID] = r
			}
			for id, wantPref := range map[string]string{
				"drawer.stage.item.1":      "agy-hud://media/viewer/img-staged1",
				"drawer.stage.preview.1":   "agy-hud://media/viewer/img-staged1",
				"drawer.stage.pin.1":       "agy-hud://stage/pin/img-staged1",
				"drawer.stage.rm.img-staged1": "agy-hud://stage/rm/img-staged1",
				"drawer.stage.item.2":      "agy-hud://media/viewer/img-staged2",
				"drawer.stage.preview.2":   "agy-hud://media/viewer/img-staged2",
				"drawer.stage.pin.2":       "agy-hud://stage/pin/img-staged2",
				"drawer.stage.rm.img-staged2": "agy-hud://stage/rm/img-staged2",
			} {
				r, ok := rectMap[id]
				if !ok || !strings.HasPrefix(r.ActionURI, wantPref) {
					t.Fatalf("DrawerMedia(w=%d) Rect %q = %+v (ok=%v), want ActionURI prefix %q", w, id, r, ok, wantPref)
				}
			}
		}
		dockSnap := *snapDrawer
		dockSnap.UI.DockActive = true
		dockDOut := RenderDrawer(&dockSnap, core.DrawerMedia, w)
		if strings.Contains(dockDOut.Text, "\x1b]8;") {
			t.Fatalf("DockActive DrawerMedia(w=%d) emitted unexpected OSC 8 hyperlink", w)
		}
	}

	// ASCII mode renders `[Z Preview]` and `[P]` cleanly in DrawerMedia and `[#1 ... Z x]` inline.
	asciiSnap := *snapDrawer
	asciiSnap.Config = core.DefaultConfig()
	asciiSnap.Config.IconMode = core.IconModeASCII
	asciiDrawer := RenderDrawer(&asciiSnap, core.DrawerMedia, 120)
	assertOutputInvariants(t, "drawer-media-ascii", asciiDrawer, 120)
	if !strings.Contains(width.StripANSI(asciiDrawer.Text), "[P]") || !strings.Contains(width.StripANSI(asciiDrawer.Text), "[Z Preview]") {
		t.Fatalf("expected ASCII DrawerMedia buttons [Z Preview] and [P], got:\n%s", width.StripANSI(asciiDrawer.Text))
	}

	// Under NO_COLOR / TierNone, DrawerMedia emits ZERO ANSI escapes.
	t.Setenv("NO_COLOR", "1")
	t.Setenv("AGY_HUD_COLOR_TIER", "none")
	noColorDrawer := RenderDrawer(snapDrawer, core.DrawerMedia, 80)
	assertOutputInvariants(t, "drawer-media-nocolor", noColorDrawer, 80)
	if strings.Contains(noColorDrawer.Text, "\x1b[") {
		t.Fatalf("DrawerMedia under NO_COLOR emitted ANSI SGR escapes: %q", noColorDrawer.Text)
	}
	if !strings.Contains(noColorDrawer.Text, "staged_media_1") {
		t.Fatalf("DrawerMedia under NO_COLOR missing image entry:\n%s", noColorDrawer.Text)
	}
}

func TestPlanModelAwareMultiWindowQuotaAndDrawerQuota(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("AGY_HUD_COLOR_TIER", "truecolor")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("AGY_HUD_OSC8", "1")

	f32 := func(v float32) *float32 { return &v }
	i64 := func(v int64) *int64 { return &v }
	usedPct := 24.0
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	// 1. Screenshot #5 exact Google AI Ultra payload (`Gemini 4 Neon` active)
	makeUltraSnap := func(modelID, displayName string) *core.HudSnapshot {
		return &core.HudSnapshot{
			GeneratedAt:    now,
			ConversationID: "conv-quota-ultra",
			TerminalWidth:  160,
			Config:         core.PresetConfig(core.PresetStandard),
			Status: &core.StatusLineData{
				ConversationID: "conv-quota-ultra",
				PlanTier:       "Google AI Ultra",
				Model: &core.StatusLineModelInfo{
					ID:          modelID,
					DisplayName: displayName,
					Effort:      "high",
				},
				ContextWindow: &core.StatusLineContext{
					ContextWindowSize: 1_000_000,
					UsedPercentage:    &usedPct,
				},
				Quota: map[string]core.StatusLineQuotaBucket{
					"gemini-5h":     {RemainingFraction: f32(0.9241), ResetInSeconds: i64(9420)},
					"gemini-weekly": {RemainingFraction: f32(0.6836), ResetInSeconds: i64(459780)},
					"3p-5h":         {RemainingFraction: f32(1.0), ResetInSeconds: nil},
					"3p-weekly":     {RemainingFraction: f32(0.6156), ResetInSeconds: i64(248220)},
				},
				BankedResets: &core.StatusLineBankedResets{TotalRemaining: 2, ClaimableCount: 1},
			},
		}
	}

	snapGem := makeUltraSnap("gemini-4-neon", "Gemini 4 Neon")
	outGem := Render(snapGem)
	assertOutputInvariants(t, "ultra-gemini-160", outGem, 160)
	plainGem := width.StripANSI(outGem.Text)

	for _, want := range []string{
		"Gem 5h:92.4%(2h37m) week:68.4%(5d7h)",
		"C/G 5h:100% week:61.6%(2d20h)",
		"+2↻",
	} {
		if !strings.Contains(plainGem, want) {
			t.Fatalf("Ultra Gemini HUD missing %q in:\n%s", want, plainGem)
		}
	}
	if strings.Contains(plainGem, "100%(0") {
		t.Fatalf("UnusedFull 3p-5h leaked (0m)/(0s) countdown:\n%s", plainGem)
	}
	if strings.Index(plainGem, "Gem 5h:") > strings.Index(plainGem, "C/G 5h:") {
		t.Fatalf("expected active Gem group before secondary C/G group:\n%s", plainGem)
	}

	// PresetFull shows [Ultra] plan badge too!
	snapFull := makeUltraSnap("gemini-4-neon", "Gemini 4 Neon")
	snapFull.Config = core.PresetConfig(core.PresetFull)
	outFull := Render(snapFull)
	assertOutputInvariants(t, "ultra-gemini-full-160", outFull, 160)
	if !strings.Contains(width.StripANSI(outFull.Text), "[Ultra]") {
		t.Fatalf("expected [Ultra] badge in PresetFull:\n%s", width.StripANSI(outFull.Text))
	}

	// Responsive width stages: Medium (active + timers), Narrow (active no timers), Ultra/Zen (compact 5h/wk)
	snapMed := makeUltraSnap("gemini-4-neon", "Gemini 4 Neon")
	snapMed.TerminalWidth = 100
	outMed := Render(snapMed)
	assertOutputInvariants(t, "ultra-gemini-med-100", outMed, 100)
	plainMed := width.StripANSI(outMed.Text)
	if !strings.Contains(plainMed, "Gem 5h:92%(2h37m) week:68%(5d7h)") || strings.Contains(plainMed, "C/G") {
		t.Fatalf("stage2Medium expected active group with compact timers only, got:\n%s", plainMed)
	}

	snapNarrow := makeUltraSnap("gemini-4-neon", "Gemini 4 Neon")
	snapNarrow.TerminalWidth = 72
	outNarrow := Render(snapNarrow)
	assertOutputInvariants(t, "ultra-gemini-narrow-72", outNarrow, 72)
	plainNarrow := width.StripANSI(outNarrow.Text)
	if !strings.Contains(plainNarrow, "Gem 5h:92% week:68%") || strings.Contains(plainNarrow, "2h37m") {
		t.Fatalf("stage3Narrow expected active group without timers, got:\n%s", plainNarrow)
	}

	snapZen := makeUltraSnap("gemini-4-neon", "Gemini 4 Neon")
	snapZen.Config = core.PresetConfig(core.PresetZen)
	snapZen.Config.Display.ShowQuota = true
	outZen := Render(snapZen)
	assertOutputInvariants(t, "ultra-gemini-zen", outZen, 160)
	if !strings.Contains(width.StripANSI(outZen.Text), "5h:92% wk:68%") {
		t.Fatalf("PresetZen with ShowQuota=true expected compact 5h/wk, got:\n%s", width.StripANSI(outZen.Text))
	}

	// 2. Switching active model to `Claude Sonnet 5.5` puts `C/G` FIRST before `Gem`!
	snapClaude := makeUltraSnap("claude-sonnet-5-5", "Claude Sonnet 5.5")
	outClaude := Render(snapClaude)
	assertOutputInvariants(t, "ultra-claude-160", outClaude, 160)
	plainClaude := width.StripANSI(outClaude.Text)
	idxCG := strings.Index(plainClaude, "C/G 5h:100% week:61.6%(2d20h)")
	idxGem := strings.Index(plainClaude, "Gem 5h:92.4%(2h37m) week:68.4%(5d7h)")
	if idxCG < 0 || idxGem < 0 || idxCG > idxGem {
		t.Fatalf("expected C/G group FIRST when Claude model active, got:\n%s", plainClaude)
	}

	// 3. Weekly-only / Free plan: ONLY `week` shown, ZERO `5h` or `C/G`!
	snapFree := makeUltraSnap("gemini-4-hydrogen", "Gemini 4 Hydrogen")
	snapFree.Status.PlanTier = "Free"
	snapFree.Status.Quota = map[string]core.StatusLineQuotaBucket{
		"gemini-5h":     {RemainingFraction: f32(0.5), Disabled: true},
		"gemini-weekly": {RemainingFraction: f32(0.72), ResetInSeconds: i64(300000)},
		"3p-5h":         {RemainingFraction: f32(1.0), Disabled: true},
		"3p-weekly":     {RemainingFraction: f32(1.0), Disabled: true},
	}
	outFree := Render(snapFree)
	assertOutputInvariants(t, "free-weekly-only", outFree, 160)
	plainFree := width.StripANSI(outFree.Text)
	if !strings.Contains(plainFree, "Gem week:72%") {
		t.Fatalf("Free plan missing weekly window:\n%s", plainFree)
	}
	if strings.Contains(plainFree, "5h:") || strings.Contains(plainFree, "C/G") {
		t.Fatalf("Free weekly-only plan leaked 5h or disabled C/G group:\n%s", plainFree)
	}

	// 4. zeroFiveHourWhenWeeklyEmpty: gemini-weekly=0.0 clamps gemini-5h effective remaining to 0%!
	snapZero := makeUltraSnap("gemini-4-neon", "Gemini 4 Neon")
	snapZero.Status.Quota = map[string]core.StatusLineQuotaBucket{
		"gemini-5h":     {RemainingFraction: f32(0.88), ResetInSeconds: i64(5400)},
		"gemini-weekly": {RemainingFraction: f32(0.0), ResetInSeconds: i64(180000)},
	}
	qaZero := AnalyzeQuota(snapZero.Status, now)
	if len(qaZero.Groups) != 1 || qaZero.Groups[0].FiveHour == nil || qaZero.Groups[0].FiveHour.Pct != 0.0 {
		t.Fatalf("expected zeroFiveHourWhenWeeklyEmpty to clamp 5h to 0.0, got %+v", qaZero.Groups)
	}
	plainZero := width.StripANSI(Render(snapZero).Text)
	if !strings.Contains(plainZero, "5h:0%") || !strings.Contains(plainZero, "week:0%") {
		t.Fatalf("expected clamped 5h:0%% and week:0%%, got:\n%s", plainZero)
	}

	// 5. Dedicated sub-bucket (`gemini-argon-weekly`) stays in ExtraBuckets when primary `gemini-weekly` exists,
	//    plus credits balance (`Cr:420`) renders cleanly!
	snapSub := makeUltraSnap("gemini-4-neon", "Gemini 4 Neon")
	snapSub.Status.Quota["gemini-argon-weekly"] = core.StatusLineQuotaBucket{RemainingFraction: f32(0.45), ResetInSeconds: i64(200000)}
	snapSub.Status.Quota["credits"] = core.StatusLineQuotaBucket{RemainingAmount: i64(420)}
	qaSub := AnalyzeQuota(snapSub.Status, now)
	if qaSub.Groups[0].Weekly == nil || qaSub.Groups[0].Weekly.Key != "gemini-weekly" {
		t.Fatalf("dedicated sub-bucket shadowed primary gemini-weekly: %+v", qaSub.Groups[0].Weekly)
	}
	if len(qaSub.Groups[0].ExtraBuckets) != 1 || qaSub.Groups[0].ExtraBuckets[0].Key != "gemini-argon-weekly" {
		t.Fatalf("expected gemini-argon-weekly in ExtraBuckets, got %+v", qaSub.Groups[0].ExtraBuckets)
	}
	if qaSub.CreditsRemaining == nil || *qaSub.CreditsRemaining != 420 {
		t.Fatalf("expected CreditsRemaining=420, got %v", qaSub.CreditsRemaining)
	}
	if plainSub := width.StripANSI(Render(snapSub).Text); !strings.Contains(plainSub, "Cr:420") {
		t.Fatalf("expected Cr:420 in HUD output:\n%s", plainSub)
	}

	// 6. DrawerQuota rendering: exact 2-decimal percentages, Quota available, multi-tab switcher, ZERO background SGR!
	for _, w := range []int{25, 45, 68, 80, 120, 160} {
		dOut := RenderDrawer(snapGem, core.DrawerQuota, w)
		assertOutputInvariants(t, fmt.Sprintf("drawer-quota-w=%d", w), dOut, w)
		if strings.Contains(dOut.Text, "\x1b[48;") || strings.Contains(dOut.Text, "\x1b[7") || strings.Contains(dOut.Text, "\x1b[2m") {
			t.Fatalf("DrawerQuota(w=%d) emitted forbidden background/reverse/double-dim SGR:\n%q", w, dOut.Text)
		}
		if w >= 68 {
			plainD := width.StripANSI(dOut.Text)
			for _, want := range []string{
				"Usage & Model Quota",
				"Google AI Ultra",
				"GEMINI MODELS",
				"CLAUDE & GPT MODELS",
				"ACTIVE",
				"92.41%",
				"68.36%",
				"61.56%",
				"100.00%",
				"Quota available",
				"5d 7h",
				"2h 37m",
				"2d 20h",
			} {
				if !strings.Contains(plainD, want) {
					t.Fatalf("DrawerQuota(w=%d) missing %q:\n%s", w, want, plainD)
				}
			}
			// Verify clickable multi-tab switcher Rects exist
			rectIDs := make(map[string]core.Rect, len(dOut.Rects))
			for _, r := range dOut.Rects {
				rectIDs[r.ID] = r
			}
			for _, tabID := range []string{"drawer.tab.quota", "drawer.tab.context", "drawer.tab.git", "drawer.tab.media", "drawer.tab.checkpoints", "drawer.tab.theme"} {
				if _, ok := rectIDs[tabID]; !ok {
					t.Fatalf("DrawerQuota(w=%d) missing switcher tab Rect %q; got %v", w, tabID, keysOf(rectIDs))
				}
			}
		}
	}
}

func TestPresetStandardConstantTwoLineHeightAcrossThinkingAndTools(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("AGY_HUD_COLOR_TIER", "")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("AGY_HUD_OSC8", "")

	f32 := func(v float32) *float32 { return &v }
	i64 := func(v int64) *int64 { return &v }
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	makeBaseSnap := func(w int) *core.HudSnapshot {
		usedPct := 42.6
		return &core.HudSnapshot{
			GeneratedAt:    now,
			SessionID:      "sess-height",
			ConversationID: "conv-height-stable",
			TerminalWidth:  w,
			Config:         core.PresetConfig(core.PresetStandard),
			Status: &core.StatusLineData{
				CWD:            "/Users/dev/Development/Project/antigravity-hud",
				SessionID:      "sess-height",
				ConversationID: "conv-height-stable",
				PlanTier:       "Google AI Ultra",
				Model: &core.StatusLineModelInfo{
					ID:          "gemini-4-carbon",
					DisplayName: "Gemini 4 Carbon",
					Effort:      "high",
				},
				Workspace: &core.StatusLineWorkspace{
					CurrentDir: "/Users/dev/Development/Project/antigravity-hud",
					ProjectDir: "/Users/dev/Development/Project/antigravity-hud",
				},
				ContextWindow: &core.StatusLineContext{
					TotalInputTokens:  48000,
					TotalOutputTokens: 9200,
					ContextWindowSize: 200000,
					UsedPercentage:    &usedPct,
					CurrentUsage: &core.StatusLineCurrentUsage{
						InputTokens:          48000,
						CacheReadInputTokens: 32000,
						OutputTokens:         9200,
					},
				},
				Quota: map[string]core.StatusLineQuotaBucket{
					"gemini-5h":     {RemainingFraction: f32(0.971), ResetInSeconds: i64(7800)},
					"gemini-weekly": {RemainingFraction: f32(0.824), ResetInSeconds: i64(504000)},
					"3p-5h":         {RemainingFraction: f32(1.0), ResetInSeconds: nil},
					"3p-weekly":     {RemainingFraction: f32(0.615), ResetInSeconds: i64(248220)},
				},
				BankedResets: &core.StatusLineBankedResets{TotalRemaining: 2, ClaimableCount: 1},
				AgentState:   core.AgentStateIdle,
				VCS: &core.StatusLineVCS{
					Type:   "git",
					Branch: "feat/zero-flicker",
					Dirty:  true,
				},
				CycleMode: core.CycleModeAuto,
				Cost:      &core.StatusLineCost{TotalUSD: 0.14},
			},
			Git: core.GitSummary{
				Available:    true,
				RepoRoot:     "/Users/dev/Development/Project/antigravity-hud",
				Branch:       "feat/zero-flicker",
				Dirty:        true,
				Ahead:        2,
				AddedLines:   94,
				DeletedLines: 18,
				ChangedFiles: 3,
			},
		}
	}

	states := []struct {
		name  string
		apply func(s *core.HudSnapshot)
	}{
		{
			name: "idle",
			apply: func(s *core.HudSnapshot) {
				s.Status.AgentState = core.AgentStateIdle
				s.Transcript = core.TranscriptSummary{}
				s.Swarm = core.SwarmSummary{}
			},
		},
		{
			name: "working",
			apply: func(s *core.HudSnapshot) {
				s.Status.AgentState = core.AgentStateWorking
				s.Transcript = core.TranscriptSummary{
					DurationSeconds:   420,
					TokPerSec:         64,
					EstTurnsToCompact: 12,
				}
			},
		},
		{
			name: "tool_use",
			apply: func(s *core.HudSnapshot) {
				s.Status.AgentState = core.AgentStateToolUse
				s.Transcript = core.TranscriptSummary{
					StepCount:         18,
					DurationSeconds:   640,
					TokPerSec:         64,
					TurnTokenHistory:  []int{1800, 3200, 4900, 6100, 8400, 10200},
					EstTurnsToCompact: 8,
					ActiveTools: []core.ToolActivity{
						{Name: "edit_file", Target: "/Users/dev/Development/Project/antigravity-hud/internal/render/render.go", Line: 105, Status: "running", DurationMs: 1600},
					},
					ToolCounts: map[string]int{"read_file": 7, "run_command": 3, "edit_file": 2},
					ToolErrors: map[string]int{"run_command": 1},
					UpdateSteps: []core.StepItem{
						{Title: "Lock collapsed HUD height", Status: "done"},
						{Title: "Stabilize thinking redraws", Status: "in_progress"},
						{Title: "Verify zero flicker", Status: "pending"},
					},
					StepsDone:  1,
					StepsTotal: 3,
					DaemonPorts: []core.DaemonPort{
						{Port: 3000, URL: "http://localhost:3000", Command: "npm run dev"},
					},
				}
				s.Stashes = []core.StashEntry{
					{ID: "st-1", CreatedAt: now, Text: "Park WIP draft"},
				}
			},
		},
		{
			name: "subagents_and_swarm",
			apply: func(s *core.HudSnapshot) {
				s.Status.AgentState = core.AgentStateWorking
				s.Status.Subagents = []core.StatusLineSubagent{
					{Name: "pty-zero-flicker", Role: "author", Model: "Pro", Status: "running"},
					{Name: "flicker-verifier", Role: "verifier", Model: "Pro", Status: "running"},
				}
				s.Transcript = core.TranscriptSummary{
					DurationSeconds:  900,
					TokPerSec:        78,
					TurnTokenHistory: []int{2200, 4400, 6600, 8800, 11000},
					ActiveTools: []core.ToolActivity{
						{Name: "run_command", Target: "go test ./...", Status: "running", DurationMs: 2400},
					},
					ToolCounts: map[string]int{"read_file": 9, "edit_file": 4},
					UpdateSteps: []core.StepItem{
						{Title: "Run full test suite", Status: "in_progress"},
					},
					StepsDone:  0,
					StepsTotal: 1,
				}
				s.Swarm = core.SwarmSummary{
					Active:       true,
					Title:        "Zero-Flicker Fix",
					WorkingCount: 2,
					WaitingCount: 1,
					DoneCount:    1,
					Workers: []core.SwarmWorkerStatus{
						{Name: "pty-zero-flicker", Model: "Pro", State: "working"},
						{Name: "hud-height-stabilizer", Model: "Pro", State: "working"},
						{Name: "flicker-verifier", Model: "Pro", State: "waiting"},
					},
				}
			},
		},
	}

	widths := []int{85, 100, 120, 140, 165, 185, 220}
	for _, w := range widths {
		for _, st := range states {
			snap := makeBaseSnap(w)
			st.apply(snap)

			label := fmt.Sprintf("standard-const-2line/w=%d/state=%s", w, st.name)
			out := Render(snap)
			assertOutputInvariants(t, label, out, w)

			if len(out.Lines) != 2 {
				t.Fatalf("[%s] expected CONSTANT 2-line height, got %d lines:\n%s",
					label, len(out.Lines), width.StripANSI(out.Text))
			}
			for li, line := range out.Lines {
				if vw := width.VisibleWidth(line); vw > w {
					t.Fatalf("[%s] line %d VisibleWidth=%d > %d: %q", label, li, vw, w, width.StripANSI(line))
				}
			}
			if strings.Contains(out.Text, "\x1b[48;") || strings.Contains(out.Text, "\x1b[7") {
				t.Fatalf("[%s] emitted forbidden background/reverse SGR:\n%q", label, out.Text)
			}

			rectIDs := make(map[string]core.Rect, len(out.Rects))
			for _, r := range out.Rects {
				rectIDs[r.ID] = r
			}
			for _, reqID := range []string{"pill.quota", "ctrl.preset", "ctrl.dashboard"} {
				if _, ok := rectIDs[reqID]; !ok {
					t.Fatalf("[%s] missing required interactive Rect %q; got %v\nlines:\n%s",
						label, reqID, keysOf(rectIDs), width.StripANSI(out.Text))
				}
			}
			if st.name == "working" && !strings.Contains(width.StripANSI(out.Lines[0]), "◐") {
				t.Fatalf("[%s] expected thinking spinner ◐ on line 0: %q", label, width.StripANSI(out.Lines[0]))
			}
			if st.name == "idle" && !strings.Contains(width.StripANSI(out.Lines[0]), "✦") {
				t.Fatalf("[%s] expected idle icon ✦ on line 0: %q", label, width.StripANSI(out.Lines[0]))
			}
		}
	}

	// Post-submission SessionMedia NEVER expands Row 2; optional Row 2 appears ONLY for pre-submission StagedMedia!
	withPostOnly := makeBaseSnap(140)
	states[2].apply(withPostOnly)
	withPostOnly.SessionMedia = []core.SessionMediaItem{
		{ID: "up-shot.png", Name: "shot.png", Width: 800, Height: 600, Bytes: 64000, Source: "pasted"},
	}
	outPostOnly := Render(withPostOnly)
	assertOutputInvariants(t, "standard-post-session-media-ignored-140", outPostOnly, 140)
	if len(outPostOnly.Lines) != 2 {
		t.Fatalf("post-submission SessionMedia must NOT add Row 2 in PresetStandard, got %d lines:\n%s",
			len(outPostOnly.Lines), width.StripANSI(outPostOnly.Text))
	}

	withStaged := makeBaseSnap(140)
	states[2].apply(withStaged)
	withStaged.StagedMedia = []core.StagedMediaItem{
		{ID: "img-shot", Index: 1, Name: "shot.png", Width: 800, Height: 600, Bytes: 64000, Source: "pasted"},
	}
	outMedia := Render(withStaged)
	assertOutputInvariants(t, "standard-with-staged-media-140", outMedia, 140)
	if len(outMedia.Lines) != 3 {
		t.Fatalf("expected 3 lines when pre-submission StagedMedia is present in PresetStandard, got %d:\n%s",
			len(outMedia.Lines), width.StripANSI(outMedia.Text))
	}
	plainRow2 := width.StripANSI(outMedia.Lines[2])
	for _, want := range []string{"#1 shot.png 800×600", "🔍", "×"} {
		if !strings.Contains(plainRow2, want) {
			t.Fatalf("pre-submission StagedMedia Row 2 missing %q: %q", want, plainRow2)
		}
	}
	if strings.Contains(plainRow2, "👁") {
		t.Fatalf("pre-submission StagedMedia Row 2 leaked ambiguous 👁 glyph: %q", plainRow2)
	}

	// PresetCompact stays strictly 1 line across all 4 states at effW >= 55 (when no media).
	for _, w := range []int{55, 70, 85, 100, 120, 165, 220} {
		for _, st := range states {
			snap := makeBaseSnap(w)
			snap.Config = core.PresetConfig(core.PresetCompact)
			st.apply(snap)
			out := Render(snap)
			label := fmt.Sprintf("compact-const-1line/w=%d/state=%s", w, st.name)
			assertOutputInvariants(t, label, out, w)
			if len(out.Lines) != 1 {
				t.Fatalf("[%s] expected CONSTANT 1-line height in PresetCompact, got %d:\n%s",
					label, len(out.Lines), width.StripANSI(out.Text))
			}
		}
	}
}

func keysOf(m map[string]core.Rect) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func BenchmarkRenderStandard(b *testing.B) {
	b.Setenv("NO_COLOR", "")
	b.Setenv("AGY_HUD_COLOR_TIER", "truecolor")
	snap := makeRichSnapshot()
	snap.TerminalWidth = 120
	snap.Config = core.PresetConfig(core.PresetStandard)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Render(snap)
	}
}

func BenchmarkRenderFull180(b *testing.B) {
	b.Setenv("NO_COLOR", "")
	b.Setenv("AGY_HUD_COLOR_TIER", "truecolor")
	snap := makeRichSnapshot()
	snap.TerminalWidth = 180
	snap.Config = core.PresetConfig(core.PresetFull)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Render(snap)
	}
}

func BenchmarkRenderNarrowFold72(b *testing.B) {
	b.Setenv("NO_COLOR", "")
	b.Setenv("AGY_HUD_COLOR_TIER", "truecolor")
	snap := makeRichSnapshot()
	snap.TerminalWidth = 72
	snap.Config = core.PresetConfig(core.PresetFull)
	snap.Config.LineWrap = core.LineWrapHybrid

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Render(snap)
	}
}

func BenchmarkRenderDrawerContext(b *testing.B) {
	b.Setenv("NO_COLOR", "")
	b.Setenv("AGY_HUD_COLOR_TIER", "truecolor")
	snap := makeRichSnapshot()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = RenderDrawer(snap, core.DrawerContext, 120)
	}
}

func TestPrimaryHudUnchangedAndDrawersLocalizedAcrossAllEightLanguages(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("AGY_HUD_COLOR_TIER", "truecolor")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("AGY_HUD_OSC8", "")

	// 1. Primary inline HUD bar Render(snap) MUST be 100% byte-for-byte identical across all 8 languages!
	for _, preset := range []core.Preset{core.PresetCompact, core.PresetStandard, core.PresetFull} {
		baseSnap := makeRichSnapshot()
		baseSnap.TerminalWidth = 140
		baseSnap.Config = core.PresetConfig(preset)
		baseSnap.Config.Language = "en"
		baseOut := Render(baseSnap)

		for _, lang := range core.BuiltInLanguages {
			langSnap := makeRichSnapshot()
			langSnap.TerminalWidth = 140
			langSnap.Config = core.PresetConfig(preset)
			langSnap.Config.Language = lang
			langOut := Render(langSnap)

			if langOut.Text != baseOut.Text {
				t.Fatalf("primary HUD Render(preset=%s, lang=%s) diverged from English!\ngot:\n%q\nwant:\n%q",
					preset, lang, langOut.Text, baseOut.Text)
			}
			if len(langOut.Rects) != len(baseOut.Rects) {
				t.Fatalf("primary HUD Rect count diverged for preset=%s lang=%s: got %d want %d",
					preset, lang, len(langOut.Rects), len(baseOut.Rects))
			}
		}
	}

	// 2. Non-clickable spans emit zero Rects, and hovered buttons use pure \x1b[4m underline (no bg/reverse).
	sb := newSegBuilder(theme.ResolveWithTier("antigravity", core.ColorsConfig{}, theme.TierTrueColor), core.DefaultConfig(), "")
	sb.addHit("nonclickable", "plain", "", "", "", "tooltip-only")
	if len(sb.spans) != 0 {
		t.Fatalf("non-clickable span emitted unexpected Rect: %+v", sb.spans)
	}
	for _, hoveredID := range []string{"ctrl.preset", "stage.item.1", "stage.preview.1", "stage.rm.img-1"} {
		hovSnap := makeRichSnapshot()
		hovSnap.TerminalWidth = 160
		hovSnap.Config = core.PresetConfig(core.PresetFull)
		hovSnap.UI.HoveredID = hoveredID
		hovOut := Render(hovSnap)
		if !strings.Contains(hovOut.Text, "\x1b[4m") || !strings.Contains(hovOut.Text, "\x1b[24m") {
			t.Fatalf("hovered %s missing pure underline \\x1b[4m...\\x1b[24m: %q", hoveredID, hovOut.Text)
		}
		if strings.Contains(hovOut.Text, "\x1b[48;") || strings.Contains(hovOut.Text, "\x1b[7") {
			t.Fatalf("hovered %s emitted forbidden bg/reverse SGR: %q", hoveredID, hovOut.Text)
		}
	}
	// Completed-only pill.tools (len(ActiveTools) == 0) must also apply pure underline when hovered!
	toolsHovSnap := makeRichSnapshot()
	toolsHovSnap.TerminalWidth = 160
	toolsHovSnap.Config = core.PresetConfig(core.PresetFull)
	toolsHovSnap.Transcript.ActiveTools = nil
	toolsHovSnap.UI.HoveredID = "pill.tools"
	toolsHovOut := Render(toolsHovSnap)
	if !strings.Contains(toolsHovOut.Text, "\x1b[4m") || !strings.Contains(toolsHovOut.Text, "\x1b[24m") {
		t.Fatalf("hovered completed-only pill.tools missing pure underline: %q", toolsHovOut.Text)
	}
	if strings.Contains(toolsHovOut.Text, "\x1b[48;") || strings.Contains(toolsHovOut.Text, "\x1b[7") {
		t.Fatalf("hovered completed-only pill.tools emitted forbidden bg/reverse SGR: %q", toolsHovOut.Text)
	}

	// 3. RenderDrawer localizes every drawer and aligns box right borders to EXACT column w
	//    across all 8 languages at widths 80, 100, 120, 160!
	for _, lang := range core.BuiltInLanguages {
		cat := i18n.Lookup(lang)
		for _, w := range []int{80, 100, 120, 160} {
			for _, kind := range core.AllDrawerKinds {
				snap := makeRichSnapshot()
				snap.TerminalWidth = w
				snap.Config = core.PresetConfig(core.PresetFull)
				snap.Config.Language = lang
				snap.Config.Display.ShowClipboard = true
				snap.SessionMedia = []core.SessionMediaItem{
					{ID: "up-demo.png", Name: "demo.png", Width: 640, Height: 480, Bytes: 32_000, EstTokens: 200, Source: "pasted"},
				}

				dOut := RenderDrawer(snap, kind, w)
				label := fmt.Sprintf("lang=%s/drawer=%s/w=%d", lang, kind, w)
				assertOutputInvariants(t, label, dOut, w)

				// Exact box border alignment on EVERY row (header, body, footer)!
				for li, line := range dOut.Lines {
					if vw := width.VisibleWidth(line); vw != w {
						t.Fatalf("[%s] line %d VisibleWidth=%d, want exact %d:\n%q", label, li, vw, w, width.StripANSI(line))
					}
					plain := width.StripANSI(line)
					switch {
					case li == 0:
						if !strings.HasPrefix(plain, "┌") || !strings.HasSuffix(plain, "┐") {
							t.Fatalf("[%s] header border misaligned: %q", label, plain)
						}
					case li == len(dOut.Lines)-1:
						if !strings.HasPrefix(plain, "└") || !strings.HasSuffix(plain, "┘") {
							t.Fatalf("[%s] footer border misaligned: %q", label, plain)
						}
					default:
						if !strings.HasPrefix(plain, "│") || !strings.HasSuffix(plain, "│") {
							t.Fatalf("[%s] body line %d border misaligned: %q", label, li, plain)
						}
					}
				}

				plainAll := width.StripANSI(dOut.Text)
				var wantTitle string
				switch kind {
				case core.DrawerQuota:
					wantTitle = cat.DrawerQuotaTitle
				case core.DrawerContext:
					wantTitle = cat.DrawerContextTitle
				case core.DrawerMedia:
					wantTitle = cat.DrawerMediaTitle
				case core.DrawerGit:
					wantTitle = cat.DrawerGitTitle
				case core.DrawerAgents:
					wantTitle = cat.DrawerAgentsTitle
				case core.DrawerTools:
					wantTitle = cat.DrawerToolsTitle
				case core.DrawerCheckpoints:
					wantTitle = cat.DrawerCheckpointsTitle
				case core.DrawerTheme:
					wantTitle = cat.DrawerThemeTitle
				}
				if !strings.Contains(plainAll, wantTitle) {
					t.Fatalf("[%s] missing localized title %q:\n%s", label, wantTitle, plainAll)
				}

				rectByID := make(map[string]core.Rect, len(dOut.Rects))
				for _, r := range dOut.Rects {
					rectByID[r.ID] = r
				}

				// DrawerTheme MUST expose all 8 clickable language pills + scope note!
				if kind == core.DrawerTheme {
					if !strings.Contains(plainAll, cat.LabelLanguage+":") {
						t.Fatalf("[%s] DrawerTheme missing LabelLanguage %q:\n%s", label, cat.LabelLanguage, plainAll)
					}
					if !strings.Contains(plainAll, width.Truncate(cat.LanguageScopeNote, 24, "")) {
						t.Fatalf("[%s] DrawerTheme missing LanguageScopeNote %q:\n%s", label, cat.LanguageScopeNote, plainAll)
					}
					for _, li := range i18n.AllLanguages() {
						id := "drawer.lang." + li.Code
						r, ok := rectByID[id]
						if !ok {
							t.Fatalf("[%s] DrawerTheme missing language pill Rect %q; got %v", label, id, keysOf(rectByID))
						}
						wantPref := "agy-hud://lang/set/" + li.Code
						if !strings.HasPrefix(r.ActionURI, wantPref) {
							t.Fatalf("[%s] Rect %q ActionURI = %q, want prefix %q", label, id, r.ActionURI, wantPref)
						}
					}
				}

				// DrawerMedia MUST expose clickable item, `[🔍 <cat.BtnPreview>]`, `[📌]`, and `[×]`
				// for pre-submission StagedMedia, emit NO blurry `▀` smudge, and MUST NOT render
				// post-submission SessionMedia rows or buttons!
				if kind == core.DrawerMedia {
					if strings.Contains(dOut.Text, "▀") {
						t.Fatalf("[%s] DrawerMedia emitted deprecated half-block ▀ smudge", label)
					}
					rItem, okItem := rectByID["drawer.stage.item.1"]
					if !okItem || !strings.HasPrefix(rItem.ActionURI, "agy-hud://media/viewer/img-1") {
						t.Fatalf("[%s] DrawerMedia missing/wrong item Rect drawer.stage.item.1: %+v (ok=%v)", label, rItem, okItem)
					}
					rPrev, okPrev := rectByID["drawer.stage.preview.1"]
					if !okPrev {
						t.Fatalf("[%s] DrawerMedia missing preview Rect drawer.stage.preview.1; got %v", label, keysOf(rectByID))
					}
					if !strings.HasPrefix(rPrev.ActionURI, "agy-hud://media/viewer/img-1") {
						t.Fatalf("[%s] Rect drawer.stage.preview.1 ActionURI = %q, want agy-hud://media/viewer/img-1", label, rPrev.ActionURI)
					}
					slice := extractCellSlice(width.StripANSI(dOut.Lines[rPrev.Y]), rPrev.X, rPrev.W)
					if !strings.Contains(slice, cat.BtnPreview) {
						t.Fatalf("[%s] preview Rect drawer.stage.preview.1 slice %q missing BtnPreview %q", label, slice, cat.BtnPreview)
					}
					rPin, okPin := rectByID["drawer.stage.pin.1"]
					if !okPin || !strings.HasPrefix(rPin.ActionURI, "agy-hud://stage/pin/img-1") {
						t.Fatalf("[%s] DrawerMedia missing/wrong pin Rect drawer.stage.pin.1: %+v (ok=%v)", label, rPin, okPin)
					}
					rRm, okRm := rectByID["drawer.stage.rm.img-1"]
					if !okRm || !strings.HasPrefix(rRm.ActionURI, "agy-hud://stage/rm/img-1") {
						t.Fatalf("[%s] DrawerMedia missing/wrong rm Rect drawer.stage.rm.img-1: %+v (ok=%v)", label, rRm, okRm)
					}
					for _, forbiddenID := range []string{"drawer.media.zoom.1", "drawer.media.preview.1", "drawer.media.clear", "drawer.stage.zoom.1"} {
						if _, leaked := rectByID[forbiddenID]; leaked {
							t.Fatalf("[%s] DrawerMedia leaked forbidden Rect %q", label, forbiddenID)
						}
					}
				}
			}
		}
	}
}

func TestCustomElementOrderOmittingMediaStillRendersStagedPills(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("AGY_HUD_COLOR_TIER", "truecolor")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("AGY_HUD_OSC8", "")

	for _, preset := range []core.Preset{core.PresetStandard, core.PresetCompact} {
		snap := makeRichSnapshot()
		snap.TerminalWidth = 140
		snap.Config = core.PresetConfig(preset)
		// Custom/legacy config.json ElementOrder omitting core.ElementMedia!
		snap.Config.ElementOrder = []string{
			core.ElementModel,
			core.ElementProject,
			core.ElementGit,
			core.ElementContext,
			core.ElementQuota,
			core.ElementControls,
		}
		snap.Config.Display.ShowMedia = true
		snap.Config.Display.ShowClipboard = false
		snap.Config.Display.ShowRecentScreenshots = false
		snap.StagedMedia = []core.StagedMediaItem{
			{
				ID:     "img-custom-1",
				Index:  1,
				Name:   "bug.png",
				Width:  1280,
				Height: 720,
				Bytes:  92_000,
				Source: "clipboard",
			},
		}

		out := Render(snap)
		label := fmt.Sprintf("custom-order-no-media/%s", preset)
		assertOutputInvariants(t, label, out, 140)
		if strings.Contains(out.Text, "\x1b[48;") || strings.Contains(out.Text, "\x1b[7") {
			t.Fatalf("[%s] emitted forbidden background/reverse SGR: %q", label, out.Text)
		}

		plain := width.StripANSI(out.Text)
		for _, want := range []string{"[#1 bug.png 1280×720", "🔍", "×]"} {
			if !strings.Contains(plain, want) {
				t.Fatalf("[%s] missing staged media pill token %q in rendered HUD:\n%s", label, want, plain)
			}
		}
		if strings.Contains(plain, "👁") {
			t.Fatalf("[%s] leaked ambiguous 👁 glyph in staged pill:\n%s", label, plain)
		}

		rectIDs := make(map[string]core.Rect, len(out.Rects))
		for _, r := range out.Rects {
			rectIDs[r.ID] = r
		}
		for _, reqID := range []string{"stage.item.1", "stage.preview.1", "stage.rm.img-custom-1"} {
			if _, ok := rectIDs[reqID]; !ok {
				t.Fatalf("[%s] missing staged media interactive Rect %q; got %v", label, reqID, keysOf(rectIDs))
			}
		}

		// When ShowMedia is explicitly disabled, omitting "media" must still respect ShowMedia=false.
		snap.Config.Display.ShowMedia = false
		outOff := Render(snap)
		if strings.Contains(width.StripANSI(outOff.Text), "#1 bug.png") {
			t.Fatalf("[%s] rendered staged media despite Display.ShowMedia=false:\n%s", label, width.StripANSI(outOff.Text))
		}
	}
}
