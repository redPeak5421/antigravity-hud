package render

import ("crypto/sha256"; "encoding/json"; "fmt"; "strings"; "testing"; "time"; "unicode/utf8"; "github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/theme"; "github.com/redpeak5421/antigravity-hud/internal/width")

func makeRichSnapshot() *core.HudSnapshot {
	now, usedPct, remFrac, resetSec := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC), 68.4, float32(0.82), int64(8040)
	return &core.HudSnapshot{
		GeneratedAt: now, SessionID: "sess-001", ConversationID: "871432cd-1bef-42e7-9122-ba8e677c5680", TerminalWidth: 140, Config: core.DefaultConfig(),
		Status: &core.StatusLineData{CWD: "/Users/dev/Development/Project/antigravity-hud", SessionID: "sess-001", ConversationID: "871432cd-1bef-42e7-9122-ba8e677c5680", ConversationTitle: "Build flagship mouse-interactive HUD", Model: &core.StatusLineModelInfo{ID: "gemini-3.1-pro-high", DisplayName: "Gemini 3.1 Pro", Effort: "high"}, Workspace: &core.StatusLineWorkspace{CurrentDir: "/Users/dev/Development/Project/antigravity-hud/internal/render", ProjectDir: "/Users/dev/Development/Project/antigravity-hud"}, ContextWindow: &core.StatusLineContext{TotalInputTokens: 42000, TotalOutputTokens: 8400, ContextWindowSize: 200000, UsedPercentage: &usedPct, CurrentUsage: &core.StatusLineCurrentUsage{InputTokens: 42000, CacheReadInputTokens: 94000, OutputTokens: 8400}}, Quota: map[string]core.StatusLineQuotaBucket{"gemini-pro": {RemainingFraction: &remFrac, ResetInSeconds: &resetSec}}, BankedResets: &core.StatusLineBankedResets{TotalRemaining: 3, ClaimableCount: 1}, AgentState: core.AgentStateToolUse, VCS: &core.StatusLineVCS{Type: "git", Branch: "feat/hud", Dirty: true}, CycleMode: core.CycleModeAuto, Sandbox: &core.StatusLineSandbox{Enabled: true}, Vim: &core.StatusLineVim{Mode: "NORMAL"}, Cost: &core.StatusLineCost{TotalUSD: 0.184, Estimated: true}},
		Transcript: core.TranscriptSummary{StepCount: 18, DurationSeconds: 1080, TokPerSec: 86.4, TurnTokenHistory: []int{2100, 3800, 5400, 7200, 9600, 11400}, EstTurnsToCompact: 9, ActiveTools: []core.ToolActivity{{Name: "edit_file", Target: "/Users/dev/Development/Project/antigravity-hud/internal/render/render.go", Line: 88, Status: "running", DurationMs: 1400}}, ToolCounts: map[string]int{"read_file": 6, "run_command": 2}, ToolErrors: map[string]int{"run_command": 1}, StepsDone: 1, StepsTotal: 3, UpdateSteps: []core.StepItem{{Title: "Implement width engine", Status: "done"}, {Title: "Wire spatial Rect hit-targets", Status: "in_progress"}, {Title: "Benchmark <0.3ms render", Status: "pending"}}, TopTokenHogs: []core.TokenHogItem{{StepIndex: 12, Kind: "tool", Label: "read_file research.md", Path: "/tmp/research.md", Tokens: 14200}, {StepIndex: 7, Kind: "media", Label: "ui-screenshot.png", Tokens: 6400}}, DaemonPorts: []core.DaemonPort{{Port: 3000, URL: "http://localhost:3000", Command: "npm run dev"}, {Port: 5173, URL: "http://localhost:5173", Command: "vite"}}},
		Swarm: core.SwarmSummary{Active: true, Title: "Antigravity HUD Build", WorkingCount: 2, WaitingCount: 1, DoneCount: 2, Workers: []core.SwarmWorkerStatus{{Name: "data-engine", Model: "Pro", State: "working", Task: "Incremental transcript tailer"}, {Name: "render-engine", Model: "Pro", State: "working", Task: "Responsive 4-stage HUD renderer"}, {Name: "media-ux", Model: "Pro", State: "done", Task: "Clipboard & staged media [×]"}}},
		Git: core.GitSummary{Available: true, RepoRoot: "/Users/dev/Development/Project/antigravity-hud", HeadSHA: "aba9ca9487e1", Branch: "feat/hud", Dirty: true, Ahead: 2, Behind: 1, AddedLines: 148, DeletedLines: 23, ChangedFiles: 4, StashCount: 1, IsWorktree: true, RemoteURL: "https://github.com/redpeak5421/antigravity-hud", ModifiedPaths: []core.GitFileChange{{Path: "internal/render/render.go", Status: "M", Added: 120, Deleted: 10, FirstLine: 42}, {Path: "internal/theme/theme.go", Status: "A", Added: 28, Deleted: 13, FirstLine: 1}}},
		EnvCounts: core.CustomizationCounts{Rules: 2, MCPServers: 3, Skills: 4, Hooks: 1}, Clipboard: &core.ClipboardMedia{HasImage: true, Name: "clipboard.png", Mime: "image/png", Width: 3024, Height: 1964, Bytes: 4_404_019, EstTokens: 1540},
		RecentScreenshot: &core.SessionMediaItem{ID: "shot-1", Name: "Screenshot 2026-12-04.png", Path: "/Users/dev/Desktop/Screenshot 2026-12-04.png", Bytes: 820_000},
		StagedMedia: []core.StagedMediaItem{{ID: "img-1", Index: 1, Name: "bug.png", Path: "/tmp/bug.png", Mime: "image/png", Width: 1440, Height: 900, Bytes: 194560, EstTokens: 920}, {ID: "img-2", Index: 2, Name: "log.png", Path: "/tmp/log.png", Mime: "image/png", Width: 800, Height: 600, Bytes: 69632, EstTokens: 410}},
		Checkpoints: []core.CheckpointEntry{{Turn: 4, CommitSHA: "deadbeef1234", Timestamp: now, PromptPreview: "Add mouse interactive pills"}}, Stashes: []core.StashEntry{{ID: "st-1", CreatedAt: now, Text: "Refactor drawer layout"}},
	}
}

func TestGoldenParityAndInvariants(t *testing.T) {
	t.Setenv("NO_COLOR", ""); t.Setenv("AGY_HUD_COLOR_TIER", "truecolor"); t.Setenv("COLORTERM", "truecolor"); t.Setenv("AGY_HUD_OSC8", ""); t.Setenv("AGY_HUD_DOCK_ACTIVE", ""); t.Setenv("AGY_HUD_PTY_ACTIVE", "")
	h := sha256.New()
	rec := func(key string, out core.RenderOutput, maxW int, tc bool) {
		t.Helper(); b, _ := json.Marshal(out); sum := sha256.Sum256(b); fmt.Fprintf(h, "%s=%x\n", key, sum[:8])
		if len(out.Lines) == 0 || strings.Contains(out.Text, "\x1b[?1000") || strings.Contains(out.Text, "\x1b[?1006") { t.Fatalf("[%s] bad output/mouse seq", key) }
		if tc && (strings.Contains(out.Text, "\x1b[48;") || strings.Contains(out.Text, "\x1b[7") || strings.Contains(out.Text, "\x1b[2m")) { t.Fatalf("[%s] forbidden bg/reverse/dim SGR", key) }
		for i, l := range out.Lines { if !utf8.ValidString(l) || width.VisibleWidth(l) > maxW { t.Fatalf("[%s] line %d invalid/overflow w=%d>%d", key, i, width.VisibleWidth(l), maxW) } }
		for i, r := range out.Rects {
			if r.Y < 0 || r.Y >= len(out.Lines) || r.X < 0 || r.W <= 0 || r.X+r.W > maxW { t.Fatalf("[%s] rect %q out of bounds: %+v", key, r.ID, r) }
			for j := i + 1; j < len(out.Rects); j++ { if o := out.Rects[j]; o.Y == r.Y && r.X < o.X+o.W && o.X < r.X+r.W { t.Fatalf("[%s] overlapping rects %q & %q", key, r.ID, o.ID) } }
		}
	}
	chk := func(name, want string) { t.Helper(); got := fmt.Sprintf("%x", h.Sum(nil))[:16]; h.Reset(); if got != want { t.Fatalf("golden group %s = %s, want HEAD %s", name, got, want) } }
	for _, p := range []core.Preset{core.PresetZen, core.PresetCompact, core.PresetStandard, core.PresetFull} { for _, w := range []int{160, 100, 72, 42} { s := makeRichSnapshot(); s.TerminalWidth, s.Config = w, core.PresetConfig(p); s.Config.Display.ShowClipboard, s.Config.Display.ShowRecentScreenshots = true, true; rec(fmt.Sprintf("p=%s/w=%d", p, w), Render(s), w, true) } }
	for _, wr := range []core.LineWrap{core.LineWrapFold, core.LineWrapShed} { s := makeRichSnapshot(); s.TerminalWidth, s.Config = 72, core.PresetConfig(core.PresetFull); s.Config.LineWrap = wr; rec(fmt.Sprintf("wrap=%s/w=72", wr), Render(s), 72, true) }
	chk("presets", "6216b1ebaeee0513")
	for _, ic := range []core.IconMode{core.IconModeUnicode, core.IconModeNerdFont, core.IconModeASCII} { for _, bs := range []core.BarStyle{core.BarStyleSmooth, core.BarStyleBlock, core.BarStyleDot, core.BarStyleBraille, core.BarStyleASCII} { s := makeRichSnapshot(); s.TerminalWidth, s.Config = 140, core.PresetConfig(core.PresetFull); s.Config.IconMode, s.Config.Display.BarStyle = ic, bs; rec(fmt.Sprintf("ic=%s/bar=%s", ic, bs), Render(s), 140, true) } }
	chk("styles", "34dc71517a9e80d4")
	f32, i64, now, used24 := func(v float32) *float32 { return &v }, func(v int64) *int64 { return &v }, time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC), 24.0
	mkU := func(mid, mn string, p core.Preset, w int) *core.HudSnapshot { return &core.HudSnapshot{GeneratedAt: now, ConversationID: "conv-q", TerminalWidth: w, Config: core.PresetConfig(p), Status: &core.StatusLineData{ConversationID: "conv-q", PlanTier: "Google AI Ultra", Model: &core.StatusLineModelInfo{ID: mid, DisplayName: mn, Effort: "high"}, ContextWindow: &core.StatusLineContext{ContextWindowSize: 1_000_000, UsedPercentage: &used24}, Quota: map[string]core.StatusLineQuotaBucket{"gemini-5h": {RemainingFraction: f32(0.9241), ResetInSeconds: i64(9420)}, "gemini-weekly": {RemainingFraction: f32(0.6836), ResetInSeconds: i64(459780)}, "3p-5h": {RemainingFraction: f32(1.0)}, "3p-weekly": {RemainingFraction: f32(0.6156), ResetInSeconds: i64(248220)}, "gemini-argon-weekly": {RemainingFraction: f32(0.45), ResetInSeconds: i64(200000)}, "credits": {RemainingAmount: i64(420)}}, BankedResets: &core.StatusLineBankedResets{TotalRemaining: 2, ClaimableCount: 1}}} }
	rec("quota-ultra-gem-std-160", Render(mkU("gemini-4-neon", "Gemini 4 Neon", core.PresetStandard, 160)), 160, true); rec("quota-ultra-gem-full-160", Render(mkU("gemini-4-neon", "Gemini 4 Neon", core.PresetFull, 160)), 160, true); rec("quota-ultra-gem-med-100", Render(mkU("gemini-4-neon", "Gemini 4 Neon", core.PresetStandard, 100)), 100, true); rec("quota-ultra-gem-narrow-72", Render(mkU("gemini-4-neon", "Gemini 4 Neon", core.PresetStandard, 72)), 72, true); rec("quota-ultra-claude-160", Render(mkU("claude-sonnet-5-5", "Claude Sonnet 5.5", core.PresetStandard, 160)), 160, true)
	sH, exp := makeRichSnapshot(), now.Add(3*time.Second); sH.TerminalWidth, sH.Config = 160, core.PresetConfig(core.PresetFull); sH.Config.Display.ShowClipboard, sH.UI.HoveredID, sH.UI.ToastMessage, sH.UI.ToastExpiresAt = true, "clip.clear", "Copied!", &exp; rec("hover-toast", Render(sH), 160, true)
	sC := makeRichSnapshot(); sC.TerminalWidth, sC.Config = 72, core.PresetConfig(core.PresetFull); sC.Status.Workspace.ProjectDir, sC.Status.Workspace.CurrentDir, sC.Git.Branch, sC.StagedMedia[0].Name = "/Users/dev/🚀量子引擎项目", "/Users/dev/🚀量子引擎项目/👩‍💻核心渲染器/子包", "feat/中文分支👨‍👩‍👧‍👦测试", "👨‍👩‍👧‍👦界面截图.png"; rec("cjk-72", Render(sC), 72, true)
	chk("quota_misc", "d2250aab3f67125f")
	for _, k := range core.AllDrawerKinds { for _, w := range []int{120, 72, 35} { s := makeRichSnapshot(); s.Config = core.PresetConfig(core.PresetFull); s.Config.Display.ShowClipboard = true; rec(fmt.Sprintf("drawer=%s/w=%d", k, w), RenderDrawer(s, k, w), w, true) }; sZ := makeRichSnapshot(); sZ.Config = core.PresetConfig(core.PresetFull); sZ.Config.Language, sZ.Config.Display.ShowClipboard = "zh-CN", true; rec(fmt.Sprintf("drawer=%s/zh-CN", k), RenderDrawer(sZ, k, 100), 100, true) }
	rec("drawer-quota-ultra-120", RenderDrawer(mkU("gemini-4-neon", "Gemini 4 Neon", core.PresetFull, 120), core.DrawerQuota, 120), 120, true)
	sA := makeRichSnapshot(); sA.Config = core.PresetConfig(core.PresetFull); sA.Config.IconMode = core.IconModeASCII; rec("drawer-media-ascii-120", RenderDrawer(sA, core.DrawerMedia, 120), 120, true)
	chk("drawers", "06ceac7582f24d14")
	t.Setenv("AGY_HUD_OSC8", "1"); sO := makeRichSnapshot(); sO.TerminalWidth, sO.Config = 140, core.PresetConfig(core.PresetFull); sO.Config.OSC8Links, sO.Config.OSC8Actions = true, true; rec("osc8-full-140", Render(sO), 140, true); t.Setenv("AGY_HUD_OSC8", "")
	for _, tier := range []string{"none", "ansi16", "ansi256"} { t.Setenv("AGY_HUD_COLOR_TIER", tier); s := makeRichSnapshot(); s.TerminalWidth, s.Config = 120, core.PresetConfig(core.PresetStandard); out := Render(s); if tier == "none" && strings.Contains(out.Text, "\x1b[") { t.Fatalf("tier=none leaked ANSI") }; rec("tier-"+tier, out, 120, false) }
	chk("osc8_tiers", "640eeffdd24dad84")
}

func TestMediaDrawerNarrowPaneHitTargets(t *testing.T) {
	t.Setenv("AGY_HUD_PTY_ACTIVE", "1")
	t.Setenv("AGY_HUD_OSC8", "1")
	s := makeRichSnapshot()
	s.Config.Display.ShowClipboard, s.Config.OSC8Actions = true, true
	s.StagedMedia[0].Name = "屏幕截图 #1 + 50%.png"
	for _, lang := range core.BuiltInLanguages {
		s.Config.Language = lang
		for _, mode := range []core.IconMode{core.IconModeUnicode, core.IconModeNerdFont, core.IconModeASCII} {
			s.Config.IconMode = mode
			for _, cols := range []int{20, 21, 22, 28, 35, 42, 60, 72, 80, 120} {
				out := RenderDrawer(s, core.DrawerMedia, cols)
				if strings.Contains(out.Text, "\x1b]8;") {
					t.Fatal("wrapper must handle hits without OSC 8")
				}
				want := map[string]string{
					"drawer.clip.preview": "media/viewer/clipboard",
					"drawer.clip.optimize": "clip/optimize",
					"drawer.clip.clear": "clip/clear",
					"drawer.stage.preview.1": "media/viewer/img-1",
					"drawer.stage.pin.1": "stage/pin/img-1",
					"drawer.stage.rm.img-1": "stage/rm/img-1",
				}
				for _, r := range out.Rects {
					if act, ok := want[r.ID]; ok {
						if r.W < 3 || r.X+r.W > cols-2 || r.ActionURI != "agy-hud://"+act+"?s="+s.ConversationID {
							t.Fatalf("%s %s %d invalid target %+v", lang, mode, cols, r)
						}
						delete(want, r.ID)
					}
				}
				if len(want) > 0 {
					t.Fatalf("%s %s %d missing actions %v\n%s", lang, mode, cols, want, out.Text)
				}
			}
		}
	}
}

func TestHelpersEdgeCasesAndMediaIsolation(t *testing.T) {
	if len(Render(nil).Lines) == 0 || len(RenderDrawer(makeRichSnapshot(), core.DrawerNone, 120).Lines) != 0 { t.Fatal("nil/DrawerNone failed") }
	s := makeRichSnapshot(); s.Config.ElementOrder = []string{core.ElementModel, core.ElementContext, core.ElementControls}; s.SessionMedia = []core.SessionMediaItem{{ID: "s1", Name: "post_sent.png"}}
	if out := width.StripANSI(Render(s).Text); !strings.Contains(out, "[#1 bug.png 1440×900") || strings.Contains(out, "post_sent.png") { t.Fatalf("media isolation failed: %s", out) }
	s.Config.Display.ShowMedia = false; if strings.Contains(width.StripANSI(Render(s).Text), "bug.png") { t.Fatal("ShowMedia=false leaked staged media") }
	p := theme.Resolve("dark", core.ColorsConfig{}); p.Tier = theme.TierNone
	if IconsFor(core.IconModeASCII).CloseX != "x" || RenderBar(50, 8, core.BarStyleASCII, core.IconModeASCII, p, p.Accent) != "####----" || RenderSparkline([]int{1, 5, 10}, 3, core.IconModeASCII, p, p.Accent) == "" || FormatTokens(1500) != "1.5k" || FormatUSD(0.184) != "$0.18" || FormatDuration(3665) != "1h1m" || FormatDurationSpaced(3665) != "1h 1m" || FormatBytes(1536) != "2K" || AnalyzeQuota(s.Status, s.GeneratedAt).SummaryText() == "" { t.Fatal("helper API mismatch") }
}

func TestV066BarsIconsQuotaVarsAndOpenDir(t *testing.T) {
	t.Setenv("NO_COLOR", ""); t.Setenv("AGY_HUD_COLOR_TIER", "truecolor"); t.Setenv("COLORTERM", "truecolor"); t.Setenv("AGY_HUD_OSC8", "")
	checkOut := func(tag string, out core.RenderOutput, maxW int) {
		t.Helper()
		if len(out.Lines) == 0 { t.Fatalf("[%s] empty lines", tag) }
		if strings.Contains(out.Text, "\x1b[48;") || strings.Contains(out.Text, "\x1b[7") || strings.Contains(out.Text, "\x1b[2m") { t.Fatalf("[%s] forbidden bg/reverse/dim SGR", tag) }
		for i, l := range out.Lines {
			if !utf8.ValidString(l) || width.VisibleWidth(l) > maxW { t.Fatalf("[%s] line %d invalid/overflow w=%d>%d: %q", tag, i, width.VisibleWidth(l), maxW, width.StripANSI(l)) }
		}
		for i, r := range out.Rects {
			if r.Y < 0 || r.Y >= len(out.Lines) || r.X < 0 || r.W <= 0 || r.X+r.W > maxW { t.Fatalf("[%s] rect %q out of bounds: %+v", tag, r.ID, r) }
			for j := i + 1; j < len(out.Rects); j++ {
				if o := out.Rects[j]; o.Y == r.Y && r.X < o.X+o.W && o.X < r.X+r.W { t.Fatalf("[%s] overlapping rects %q & %q on row %d", tag, r.ID, o.ID, r.Y) }
			}
		}
	}

	// 1. All 13 bar styles + wide BarWidth up to 40
	for _, bs := range core.BuiltInBarStyles {
		for _, bw := range []int{8, 16, 40} {
			s := makeRichSnapshot(); s.TerminalWidth = 160; s.Config = core.PresetConfig(core.PresetStandard)
			s.Config.Display.BarStyle, s.Config.Display.BarWidth = bs, bw
			checkOut(fmt.Sprintf("bar=%s/w=%d", bs, bw), Render(s), 160)
		}
	}

	// 2. Multi-row BarHeight 2 and 3
	for _, bh := range []int{2, 3} {
		s := makeRichSnapshot(); s.TerminalWidth = 160; s.Config = core.PresetConfig(core.PresetStandard)
		s.Config.Display.BarHeight, s.Config.Display.BarWidth = bh, 10
		out := Render(s)
		checkOut(fmt.Sprintf("barHeight=%d", bh), out, 160)
		// Row 0 has context bar -> should emit bh-1 continuation lines directly below
		if len(out.Lines) < 2+2*(bh-1) { t.Fatalf("barHeight=%d expected continuation rows, got %d lines", bh, len(out.Lines)) }
		// Check continuation line directly below row 0 has bar glyphs at matching column
		cont := width.StripANSI(out.Lines[1])
		if strings.TrimSpace(cont) == "" { t.Fatalf("barHeight=%d empty continuation row 1", bh) }
	}

	// 3. Standard preset shows [Ultra] + green quota bar by default + all 5 QuotaDisplay modes
	f32, i64, now, used24 := func(v float32) *float32 { return &v }, func(v int64) *int64 { return &v }, time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC), 24.0
	mkUltra := func() *core.HudSnapshot {
		return &core.HudSnapshot{
			GeneratedAt: now, ConversationID: "conv-u", TerminalWidth: 160, Config: core.PresetConfig(core.PresetStandard),
			Status: &core.StatusLineData{
				ConversationID: "conv-u", PlanTier: "Google AI Ultra",
				Model: &core.StatusLineModelInfo{ID: "gemini-4-neon", DisplayName: "Gemini 4 Neon", Effort: "xhigh"},
				Workspace: &core.StatusLineWorkspace{CurrentDir: "/Users/dev/project", ProjectDir: "/Users/dev/project"},
				ContextWindow: &core.StatusLineContext{ContextWindowSize: 1_000_000, UsedPercentage: &used24},
				Quota: map[string]core.StatusLineQuotaBucket{
					"gemini-5h":     {RemainingFraction: f32(0.858), ResetInSeconds: i64(9420)},
					"gemini-weekly": {RemainingFraction: f32(0.441), ResetInSeconds: i64(309600)},
				},
			},
		}
	}
	stdOut := Render(mkUltra()); checkOut("ultra-std", stdOut, 160)
	stdPlain := width.StripANSI(stdOut.Text)
	if !strings.Contains(stdPlain, "[Ultra]") || !strings.Contains(stdPlain, "Gem 5h:85.8%") { t.Fatalf("standard preset missing [Ultra] or quota: %s", stdPlain) }
	if !strings.Contains(stdPlain, "█") { t.Fatalf("standard preset missing quota bar: %s", stdPlain) }

	// Check pill.project ActionURI -> open-dir and RightURI -> copy
	foundProj := false
	for _, r := range stdOut.Rects {
		if r.ID == "pill.project" {
			foundProj = true
			if !strings.HasPrefix(r.ActionURI, "agy-hud://open-dir?path=") || !strings.HasPrefix(r.RightURI, "agy-hud://copy?") || !strings.Contains(r.RightURI, "text=") || !strings.HasPrefix(r.Tooltip, "Open folder:") {
				t.Fatalf("pill.project rect mismatch: %+v", r)
			}
		}
	}
	if !foundProj { t.Fatal("pill.project rect not found") }

	for _, mode := range []string{"summary", "bar", "bar-only", "bar-percent", "percent"} {
		s := mkUltra(); s.Config.Display.QuotaDisplay = mode; s.Config.Display.QuotaBarWidth = 6; s.Config.Display.QuotaBarStyle = core.BarStylePill
		out := Render(s); checkOut("quotaDisplay="+mode, out, 160)
		pl := width.StripANSI(out.Text)
		switch mode {
		case "bar":
			if !strings.Contains(pl, "5h:━") || strings.Contains(pl, "85.8%") { t.Fatalf("quotaDisplay=bar expected bar without pct: %s", pl) }
		case "bar-only":
			if !strings.Contains(pl, "━") || strings.Contains(pl, "5h:") || strings.Contains(pl, "week:") { t.Fatalf("quotaDisplay=bar-only leaked window text: %s", pl) }
		case "bar-percent":
			if !strings.Contains(pl, "5h:━") || !strings.Contains(pl, "85.8%") { t.Fatalf("quotaDisplay=bar-percent missing bar or pct: %s", pl) }
		case "percent":
			if !strings.Contains(pl, "85.8%") || strings.Contains(pl, "━") { t.Fatalf("quotaDisplay=percent leaked quota bar: %s", pl) }
		}
	}

	// 4. Custom IconsConfig emojis & "none" hiding
	sIc := makeRichSnapshot(); sIc.TerminalWidth = 160; sIc.Config = core.PresetConfig(core.PresetStandard)
	sIc.Config.Icons = core.IconsConfig{Context: "🧬", Quota: "⚡", Project: "📂", Git: "none"}
	icOut := Render(sIc); checkOut("custom-icons", icOut, 160)
	icPlain := width.StripANSI(icOut.Text)
	if !strings.Contains(icPlain, "🧬") || !strings.Contains(icPlain, "📂") || strings.Contains(icPlain, "🌿") || strings.Contains(icPlain, "🧠") || strings.Contains(icPlain, "🔋") {
		t.Fatalf("custom icons failed: %s", icPlain)
	}

	// 5. Free-form Lines {variable} layout + empty-clause & empty-line collapsing
	sL := mkUltra()
	sL.Config.Lines = []string{
		"{model_name} {effort} | {project} | {stash} | {ports} | {plan}",
		"{stash} | {ports}",
		"{context_bar} {context_pct} | {quota_bar} {quota_gem} | {dashboard}",
	}
	lOut := Render(sL); checkOut("custom-lines", lOut, 160)
	if len(lOut.Lines) != 2 { t.Fatalf("expected 2 lines (middle empty line collapsed), got %d: %q", len(lOut.Lines), width.StripANSI(lOut.Text)) }
	l0, l1 := width.StripANSI(lOut.Lines[0]), width.StripANSI(lOut.Lines[1])
	if strings.Contains(l0, "│  │") || !strings.Contains(l0, "[Ultra]") || !strings.Contains(l0, "[XHigh]") || !strings.Contains(l1, "24%") || !strings.Contains(l1, "Gem 5h:85.8%") || !strings.Contains(l1, "[≡]") {
		t.Fatalf("custom lines output unexpected:\nL0: %s\nL1: %s", l0, l1)
	}

	// 6. All atomic & composite custom-line variables, aliases, literals & cache determinism
	sAll := makeRichSnapshot(); sAll.TerminalWidth, sAll.Config = 220, core.PresetConfig(core.PresetFull)
	sAll.Config.Display.ShowClipboard, sAll.Config.Display.ShowRecentScreenshots = true, true
	sAll.Status.Product = "GeminiCLI"
	sAll.Status.Quota["3p-5h"] = core.StatusLineQuotaBucket{RemainingFraction: f32(0.75)}
	sAll.Status.Quota["credits"] = core.StatusLineQuotaBucket{RemainingAmount: i64(250)}
	sAll.Config.Lines = []string{
		"HUD | {model-name} {effort} {provider} {mode} {vim} | {session} | {git_branch} {git_ahead_behind} {git_stats} {git_files} {git_stash} {undo}",
		"{context_bar} {context_pct} ({context_tokens}) {context_remaining} {cache} {compact_eta} | {plan_tier} {usage_bar} {gemini_quota} {claude_quota} {credits} {quota_pace} {banked_resets}",
		"{tps} {sparkline} {cost} {sandbox} {customizations} {timer} | {active_tool} {tool_counts} | {clipboard} {screenshot} {attachments} | {preset} {theme} {dashboard} | drop {nonexistent}",
		"{media} | {agents} | {todos} | {stash} | {ports}",
	}
	a1, a2 := Render(sAll), Render(sAll)
	checkOut("all-vars", a1, 220)
	if a1.Text != a2.Text || len(a1.Rects) != len(a2.Rects) { t.Fatal("cached custom lines render not deterministic") }
	ap := width.StripANSI(a1.Text)
	for _, want := range []string{"HUD", "[High]", "(GeminiCLI)", "[Auto]", "[NORMAL]", "+148/-23", "(4f", "{stash:1}", "Undo", "68%", "144k/200k", "32% left", "In:42k", "~9t", "Cr:250", "+3↻", "86 tok/s", "$0.18", "Sandbox", "2 rules", "18m", "edit_file", "read_file×6", "Clip", "Shot", "#1 bug.png"} {
		if !strings.Contains(ap, want) { t.Fatalf("all-vars missing %q in:\n%s", want, ap) }
	}
	if strings.Contains(ap, "drop") { t.Fatalf("unknown var clause should collapse: %s", ap) }
}

func TestV067ToastBubbleLineAndInlineModes(t *testing.T) {
	t.Setenv("NO_COLOR", ""); t.Setenv("AGY_HUD_COLOR_TIER", "truecolor"); t.Setenv("COLORTERM", "truecolor"); t.Setenv("AGY_HUD_OSC8", "")
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	exp := now.Add(2 * time.Second)
	for _, preset := range []core.Preset{core.PresetFull, core.PresetStandard} {
		for _, msg := range []string{"Language: zh-CN", "Opened in Finder: tal-fin-agent"} {
			baseSnap := makeRichSnapshot()
			baseSnap.GeneratedAt, baseSnap.TerminalWidth, baseSnap.Config = now, 160, core.PresetConfig(preset)
			baseSnap.Transcript.ActiveTools, baseSnap.Transcript.ToolCounts, baseSnap.Transcript.ToolErrors = nil, nil, nil
			baseSnap.Transcript.UpdateSteps, baseSnap.Transcript.StepsTotal = nil, 0
			baseSnap.Swarm = core.SwarmSummary{}
			baseSnap.StagedMedia, baseSnap.Stashes, baseSnap.Transcript.DaemonPorts = nil, nil, nil
			t.Setenv("AGY_HUD_PTY_ACTIVE", "")
			baseOut := Render(baseSnap)

			// 1. Default toastStyle="bubble" inside wrap (AGY_HUD_PTY_ACTIVE=1): 100% untouched statusline (ptywrap draws floating fade-out bubble!)
			t.Setenv("AGY_HUD_PTY_ACTIVE", "1")
			bubSnap := *baseSnap
			bubSnap.UI.ToastMessage, bubSnap.UI.ToastExpiresAt = msg, &exp
			bubOut := Render(&bubSnap)
			if bubOut.Text != baseOut.Text || len(bubOut.Lines) != len(baseOut.Lines) {
				t.Fatalf("[%s %q] bubble inside wrap must leave inline HUD identical", preset, msg)
			}

			// 2. toastStyle="line": dedicated standalone bottom line, zero change to any existing row/widget
			t.Setenv("AGY_HUD_PTY_ACTIVE", "")
			lineSnap := bubSnap
			lineSnap.Config.Display.ToastStyle = "line"
			lineOut := Render(&lineSnap)
			if len(lineOut.Lines) != len(baseOut.Lines)+1 {
				t.Fatalf("[%s %q] line toast expected %d lines, got %d", preset, msg, len(baseOut.Lines)+1, len(lineOut.Lines))
			}
			for i := range baseOut.Lines {
				if lineOut.Lines[i] != baseOut.Lines[i] { t.Fatalf("[%s %q] line toast mutated row %d", preset, msg, i) }
			}
			if !strings.Contains(width.StripANSI(lineOut.Lines[len(lineOut.Lines)-1]), "✓ ") {
				t.Fatalf("[%s %q] standalone toast line missing checkmark: %q", preset, msg, width.StripANSI(lineOut.Lines[len(lineOut.Lines)-1]))
			}

			// 3. toastStyle="inline": trailing end of row, zero line count change and zero widget shift
			inSnap := bubSnap
			inSnap.Config.Display.ToastStyle = "inline"
			inOut := Render(&inSnap)
			if len(inOut.Lines) != len(baseOut.Lines) {
				t.Fatalf("[%s %q] inline toast changed line count: got %d, want %d", preset, msg, len(inOut.Lines), len(baseOut.Lines))
			}
			baseRects := map[string]core.Rect{}
			for _, r := range baseOut.Rects { baseRects[r.ID] = r }
			var toastRect *core.Rect
			for _, r := range inOut.Rects {
				if r.ID == "pill.toast" { cp := r; toastRect = &cp; continue }
				br, ok := baseRects[r.ID]
				if !ok || br.X != r.X || br.Y != r.Y || br.W != r.W {
					t.Fatalf("[%s %q] inline toast shifted widget %q: before=%+v after=%+v", preset, msg, r.ID, br, r)
				}
			}
			if toastRect == nil || !strings.HasPrefix(toastRect.ActionURI, "agy-hud://toast/clear") {
				t.Fatalf("[%s %q] missing clickable pill.toast rect: %+v", preset, msg, toastRect)
			}

			// 4. Display.ShowToast=false and ToastStyle="off" suppress toast completely
			for _, suppress := range []func(*core.Config){
				func(c *core.Config) { c.Display.ShowToast = false },
				func(c *core.Config) { c.Display.ToastStyle = "off" },
			} {
				offSnap := lineSnap
				suppress(&offSnap.Config)
				if offOut := Render(&offSnap); offOut.Text != baseOut.Text {
					t.Fatalf("[%s %q] suppressed toast leaked: %s", preset, msg, width.StripANSI(offOut.Text))
				}
			}
		}
	}
	// Narrow terminal in inline mode must omit toast rather than wrapping
	t.Setenv("AGY_HUD_PTY_ACTIVE", "")
	narBase := makeRichSnapshot(); narBase.GeneratedAt, narBase.TerminalWidth, narBase.Config = now, 42, core.PresetConfig(core.PresetCompact)
	narBase.Config.Display.ToastStyle = "inline"
	narToast := *narBase; narToast.UI.ToastMessage, narToast.UI.ToastExpiresAt = "Opened in Finder: project", &exp
	if len(Render(&narToast).Lines) != len(Render(narBase).Lines) { t.Fatal("narrow inline toast caused extra row wrap") }

	// Regression: custom `lines` with `{toast}` and custom `elementOrder` with `"toast"` must obey ToastStyle
	// and NEVER leak inline toast or shift controls when floating bubble mode is active inside wrap.
	customLines := []string{"{model} | {project} | {toast} {preset} {theme} {dashboard}", "{context} | {quota}"}
	for _, tc := range []struct {
		name string
		cfg  func(*core.Config)
	}{
		{"custom-lines", func(c *core.Config) { c.Lines = append([]string(nil), customLines...) }},
		{"custom-element-order", func(c *core.Config) { c.ElementOrder = []string{core.ElementModel, core.ElementProject, "toast", core.ElementControls, core.ElementContext, core.ElementQuota} }},
	} {
		t.Setenv("AGY_HUD_PTY_ACTIVE", "1")
		cBase := makeRichSnapshot(); cBase.GeneratedAt, cBase.TerminalWidth, cBase.Config = now, 160, core.PresetConfig(core.PresetFull)
		tc.cfg(&cBase.Config)
		baseOut := Render(cBase)
		baseCtrl := map[string]core.Rect{}
		for _, r := range baseOut.Rects {
			if r.ID == "ctrl.preset" || r.ID == "ctrl.theme" || r.ID == "ctrl.dashboard" { baseCtrl[r.ID] = r }
		}
		if len(baseCtrl) != 3 { t.Fatalf("[%s] expected 3 control rects, got %+v", tc.name, baseCtrl) }

		// 1. Default ToastStyle="bubble" inside wrap: zero inline toast text & zero shift on controls
		cBub := *cBase; cBub.UI.ToastMessage, cBub.UI.ToastExpiresAt = "Preset: full", &exp
		bubOut := Render(&cBub)
		if strings.Contains(width.StripANSI(bubOut.Text), "Preset: full") {
			t.Fatalf("[%s] bubble mode leaked inline {toast}: %s", tc.name, width.StripANSI(bubOut.Text))
		}
		for _, r := range bubOut.Rects {
			if br, ok := baseCtrl[r.ID]; ok && (br.X != r.X || br.Y != r.Y || br.W != r.W) {
				t.Fatalf("[%s] bubble mode shifted %q: before=%+v after=%+v", tc.name, r.ID, br, r)
			}
		}

		// 2. ToastStyle="line" with {toast}: Row 0 & Row 1 unshifted, toast only on standalone bottom row
		t.Setenv("AGY_HUD_PTY_ACTIVE", "")
		cLine := cBub; cLine.Config.Display.ToastStyle = "line"
		lineOut := Render(&cLine)
		if len(lineOut.Lines) != len(baseOut.Lines)+1 {
			t.Fatalf("[%s] line mode expected %d lines, got %d", tc.name, len(baseOut.Lines)+1, len(lineOut.Lines))
		}
		for i := range baseOut.Lines {
			if lineOut.Lines[i] != baseOut.Lines[i] { t.Fatalf("[%s] line mode mutated row %d", tc.name, i) }
		}
		if !strings.Contains(width.StripANSI(lineOut.Lines[len(lineOut.Lines)-1]), "Preset: full") {
			t.Fatalf("[%s] line mode missing standalone bottom toast: %q", tc.name, width.StripANSI(lineOut.Lines[len(lineOut.Lines)-1]))
		}

		// 3. ToastStyle="inline" with {toast}: renders exactly once (no duplicate from renderToast)
		cIn := cBub; cIn.Config.Display.ToastStyle = "inline"
		inPlain := width.StripANSI(Render(&cIn).Text)
		if n := strings.Count(inPlain, "Preset: full"); n != 1 {
			t.Fatalf("[%s] inline mode expected toast count=1, got %d in %q", tc.name, n, inPlain)
		}

		// 4. ToastStyle="off" and ShowToast=false with {toast}: zero toast text renders
		for _, offFn := range []func(*core.Config){
			func(c *core.Config) { c.Display.ToastStyle = "off" },
			func(c *core.Config) { c.Display.ShowToast = false },
		} {
			cOff := cIn
			offFn(&cOff.Config)
			if txt := width.StripANSI(Render(&cOff).Text); strings.Contains(txt, "Preset: full") {
				t.Fatalf("[%s] suppressed {toast} leaked: %q", tc.name, txt)
			}
		}
	}
}

func BenchmarkRenderStandard(b *testing.B) { b.Setenv("NO_COLOR", ""); b.Setenv("AGY_HUD_COLOR_TIER", "truecolor"); s := makeRichSnapshot(); s.TerminalWidth, s.Config = 120, core.PresetConfig(core.PresetStandard); b.ReportAllocs(); b.ResetTimer(); for range b.N { _ = Render(s) } }
func BenchmarkRenderFull180(b *testing.B) { b.Setenv("NO_COLOR", ""); b.Setenv("AGY_HUD_COLOR_TIER", "truecolor"); s := makeRichSnapshot(); s.TerminalWidth, s.Config = 180, core.PresetConfig(core.PresetFull); b.ReportAllocs(); b.ResetTimer(); for range b.N { _ = Render(s) } }
func BenchmarkRenderNarrowFold72(b *testing.B) { b.Setenv("NO_COLOR", ""); b.Setenv("AGY_HUD_COLOR_TIER", "truecolor"); s := makeRichSnapshot(); s.TerminalWidth, s.Config = 72, core.PresetConfig(core.PresetFull); s.Config.LineWrap = core.LineWrapHybrid; b.ReportAllocs(); b.ResetTimer(); for range b.N { _ = Render(s) } }
func BenchmarkRenderDrawerContext(b *testing.B) { b.Setenv("NO_COLOR", ""); b.Setenv("AGY_HUD_COLOR_TIER", "truecolor"); s := makeRichSnapshot(); b.ReportAllocs(); b.ResetTimer(); for range b.N { _ = RenderDrawer(s, core.DrawerContext, 120) } }
func BenchmarkRenderDrawerQuota(b *testing.B) { b.Setenv("NO_COLOR", ""); b.Setenv("AGY_HUD_COLOR_TIER", "truecolor"); s := makeRichSnapshot(); b.ReportAllocs(); b.ResetTimer(); for range b.N { _ = RenderDrawer(s, core.DrawerQuota, 120) } }
func BenchmarkRenderCustomLines(b *testing.B) {
	b.Setenv("NO_COLOR", ""); b.Setenv("AGY_HUD_COLOR_TIER", "truecolor")
	s := makeRichSnapshot(); s.TerminalWidth, s.Config = 160, core.PresetConfig(core.PresetFull)
	s.Config.Lines = []string{
		"{model_name} {effort} | {project} | {git_branch} {git_ahead_behind} {git_diff} | {preset} {theme} {dashboard}",
		"{context_bar} {context_pct} ({context_tokens}) | {quota_bar} {quota_gem} | {tok_rate} {sparkline} {cost} | {active_tool} {duration}",
	}
	b.ReportAllocs(); b.ResetTimer(); for range b.N { _ = Render(s) }
}
