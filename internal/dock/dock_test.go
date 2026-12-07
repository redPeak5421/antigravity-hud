package dock

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/render"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

func TestDockSpatialHoverClickDrawerResizeAndAutoRefocus(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)

	const convID = "conv-dock-test"
	used := 72.5
	seedSnap := core.HudSnapshot{
		GeneratedAt:    time.Now().UTC(),
		ConversationID: convID,
		SessionID:      convID,
		Config:         core.DefaultConfig(),
		Status: &core.StatusLineData{
			ConversationID: convID,
			AgentState:     core.AgentStateIdle,
			Model:          &core.StatusLineModelInfo{ID: "gemini-3.1-pro", DisplayName: "Gemini 3.1 Pro", Effort: "high"},
			ContextWindow:  &core.StatusLineContext{TotalInputTokens: 130000, TotalOutputTokens: 15000, ContextWindowSize: 200000, UsedPercentage: &used},
			Workspace:      &core.StatusLineWorkspace{ProjectDir: "/Users/dev/antigravity-hud"},
		},
		Git: core.GitSummary{
			Available:  true,
			Branch:     "feat/hud",
			Dirty:      true,
			AddedLines: 140,
			ModifiedPaths: []core.GitFileChange{
				{Path: "internal/dock/dock.go", Status: "M", Added: 90, Deleted: 4, FirstLine: 12},
			},
		},
		StagedMedia: []core.StagedMediaItem{
			{ID: "att-1", Index: 1, Name: "bug.png", Width: 1920, Height: 1080, Bytes: 409600, EstTokens: 765},
		},
		Checkpoints: []core.CheckpointEntry{
			{Turn: 3, CommitSHA: "abc1234", Timestamp: time.Now().UTC(), PromptPreview: "Add dock state machine"},
		},
	}
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(convID), seedSnap); err != nil {
		t.Fatal(err)
	}
	if err := core.WriteJSONAtomic(core.StagedManifestPath(convID), seedSnap.StagedMedia); err != nil {
		t.Fatal(err)
	}

	var muxCalls []string
	paneCtl := &term.PaneController{
		EnvLookup: func(k string) string {
			switch k {
			case "TMUX":
				return "/tmp/tmux-500/default,1,0"
			case "AGY_PANE_ID":
				return "%1"
			case "HUD_DOCK_PANE_ID":
				return "%8"
			default:
				return ""
			}
		},
		Runner: func(_ context.Context, name string, args ...string) (string, error) {
			muxCalls = append(muxCalls, name+" "+strings.Join(args, " "))
			return "", nil
		},
	}

	ctl := NewController(Options{
		SessionID:    convID,
		CallerPaneID: "%1",
		DockPaneID:   "%8",
		Width:        130,
		ExpandedRows: 12,
		PaneCtl:      paneCtl,
	})

	// Idle state -> 0% CPU (IsAnimating() == false)
	if ctl.IsAnimating() {
		t.Fatal("expected IsAnimating() == false when agent_state == idle and no active toast")
	}

	out := ctl.RenderFrame(130, 2)
	if len(out.Lines) != 2 {
		t.Fatalf("got %d bar lines, want 2", len(out.Lines))
	}

	findRect := func(id string) core.Rect {
		t.Helper()
		for _, r := range out.Rects {
			if r.ID == id {
				return r
			}
		}
		t.Fatalf("rect %q not found in %+v", id, out.Rects)
		return core.Rect{}
	}

	// 1. Hover over Context pill -> sets HoveredID and triggers redraw
	ctxRect := findRect("pill:context")
	sr := ctl.StepEvent(term.InputEvent{
		Kind: term.EventMouse,
		Mouse: term.MouseEvent{
			X:      ctxRect.X + 1,
			Y:      ctxRect.Y,
			Action: term.MouseActionMotion,
		},
	})
	if !sr.Redraw || ctl.HoveredID() != "pill:context" {
		t.Fatalf("hover failed: sr=%+v hovered=%q", sr, ctl.HoveredID())
	}
	hoverFrame := ctl.RenderFrame(130, 2)
	if !strings.Contains(hoverFrame.Text, "ℹ") {
		t.Errorf("expected hover tooltip badge in rendered frame, got:\n%s", hoverFrame.Text)
	}

	// 2. Left-click Context pill -> opens DrawerContext, resizes pane to 12 rows, AND refocuses %1!
	muxCalls = nil
	sr = ctl.StepEvent(term.InputEvent{
		Kind: term.EventMouse,
		Mouse: term.MouseEvent{
			X:      ctxRect.X + 1,
			Y:      ctxRect.Y,
			Button: term.MouseButtonLeft,
			Action: term.MouseActionPress,
		},
	})
	if sr.ResizedToRows != 12 || sr.RefocusedPane != "%1" {
		t.Fatalf("click context drawer: sr=%+v, want resize=12 refocus=%%1", sr)
	}
	joinedMux := strings.Join(muxCalls, "\n")
	if !strings.Contains(joinedMux, "tmux resize-pane -t %8 -y 12") {
		t.Errorf("missing pane expand command, got:\n%s", joinedMux)
	}
	if !strings.Contains(joinedMux, "tmux select-pane -t %1") {
		t.Errorf("missing <2ms auto-refocus command, got:\n%s", joinedMux)
	}

	// Render expanded drawer frame & click [✕] close button
	out = ctl.RenderFrame(130, 12)
	if len(out.Lines) < 10 {
		t.Fatalf("expanded frame lines = %d, want >= 10", len(out.Lines))
	}
	closeRect := findRect("drawer:close")
	muxCalls = nil
	sr = ctl.StepEvent(term.InputEvent{
		Kind: term.EventMouse,
		Mouse: term.MouseEvent{
			X:      closeRect.X + 1,
			Y:      closeRect.Y,
			Button: term.MouseButtonLeft,
			Action: term.MouseActionPress,
		},
	})
	if sr.ResizedToRows != 2 || sr.RefocusedPane != "%1" {
		t.Fatalf("close drawer: sr=%+v, want resize=2 refocus=%%1", sr)
	}

	// 3. Click nested [×] button on staged media pill -> deletes att-1 without opening drawer and refocuses %1!
	out = ctl.RenderFrame(130, 2)
	rmRect := findRect("pill:media:rm-latest")
	sr = ctl.StepEvent(term.InputEvent{
		Kind: term.EventMouse,
		Mouse: term.MouseEvent{
			X:      rmRect.X + 1,
			Y:      rmRect.Y,
			Button: term.MouseButtonLeft,
			Action: term.MouseActionPress,
		},
	})
	if sr.RefocusedPane != "%1" {
		t.Fatalf("expected refocus after [×] delete, got %+v", sr)
	}
	if len(ctl.Snapshot().StagedMedia) != 0 {
		t.Fatalf("expected staged media removed after clicking [×], got %+v", ctl.Snapshot().StagedMedia)
	}

	// 4. Verify non-interactive `--once` CLI mode
	var stdout bytes.Buffer
	if err := RunCLI(context.Background(), []string{"--once", "--session", convID, "--width", "120", "--drawer", "git"}, Options{Out: &stdout}); err != nil {
		t.Fatalf("RunCLI --once: %v", err)
	}
	if !strings.Contains(stdout.String(), "Workspace Git & Diff") {
		t.Errorf("--once --drawer git output missing Git drawer title:\n%s", stdout.String())
	}

	// 5. Verify WezTerm negative delta shrink on drawer close + clipped height Rect filtering
	var wezCalls []string
	wezCtl := NewController(Options{
		SessionID:     convID,
		CallerPaneID:  "1",
		DockPaneID:    "2",
		Width:         120,
		CollapsedRows: 2,
		ExpandedRows:  12,
		PaneCtl: &term.PaneController{
			EnvLookup: func(k string) string {
				if k == "WEZTERM_PANE" {
					return "1"
				}
				return ""
			},
			Runner: func(_ context.Context, name string, args ...string) (string, error) {
				wezCalls = append(wezCalls, name+" "+strings.Join(args, " "))
				return "", nil
			},
		},
	})
	wOut := wezCtl.RenderFrame(120, 2)
	var wCtx core.Rect
	for _, r := range wOut.Rects {
		if r.ID == "pill:context" {
			wCtx = r
		}
	}
	// Open drawer -> Up 10
	wezCtl.StepEvent(term.InputEvent{Kind: term.EventMouse, Mouse: term.MouseEvent{X: wCtx.X + 1, Y: wCtx.Y, Button: term.MouseButtonLeft, Action: term.MouseActionPress}})
	// Clipped height=2 must omit drawer Rects at Y >= 2
	clipped := wezCtl.RenderFrame(120, 2)
	for _, r := range clipped.Rects {
		if r.Y >= 2 {
			t.Fatalf("expected clipped RenderFrame(120,2) to filter Rect at Y=%d", r.Y)
		}
	}
	// Close drawer -> Down 10
	wezCtl.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyEsc}})
	joinedWez := strings.Join(wezCalls, "\n")
	if !strings.Contains(joinedWez, "--amount 10 --pane-id 2 Up") || !strings.Contains(joinedWez, "--amount 10 --pane-id 2 Down") {
		t.Fatalf("expected WezTerm Up 10 then Down 10, got:\n%s", joinedWez)
	}
}

func TestDockPureForegroundNoBackgroundOrReverseSGR(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("NO_COLOR", "")
	t.Setenv("AGY_HUD_COLOR_TIER", "")
	t.Setenv("COLORTERM", "truecolor")

	const convID = "conv-dock-pure-fg"
	used := 92.0
	for _, themeName := range core.BuiltInThemes {
		cfg := core.DefaultConfig()
		cfg.Theme = themeName
		seedSnap := core.HudSnapshot{
			GeneratedAt:    time.Now().UTC(),
			ConversationID: convID,
			SessionID:      convID,
			TerminalWidth:  130,
			Config:         cfg,
			Status: &core.StatusLineData{
				ConversationID: convID,
				AgentState:     core.AgentStateIdle,
				Model:          &core.StatusLineModelInfo{ID: "gemini-3.1-pro", DisplayName: "Gemini 3.1 Pro", Effort: "high"},
				ContextWindow:  &core.StatusLineContext{TotalInputTokens: 170000, TotalOutputTokens: 14000, ContextWindowSize: 200000, UsedPercentage: &used},
				Workspace:      &core.StatusLineWorkspace{ProjectDir: "/Users/dev/antigravity-hud"},
			},
			Git: core.GitSummary{
				Available: true,
				Branch:    "feat/hud",
				Dirty:     true,
			},
			StagedMedia: []core.StagedMediaItem{
				{ID: "att-1", Index: 1, Name: "bug.png", Width: 1920, Height: 1080, Bytes: 409600, EstTokens: 765},
			},
		}

		barOut := DefaultRenderBar(&seedSnap, 0)
		if strings.Contains(barOut.Text, "\x1b[48;") || strings.Contains(barOut.Text, "\x1b[7") {
			t.Fatalf("DefaultRenderBar(theme=%q) emitted background/reverse SGR:\n%q", themeName, barOut.Text)
		}

		for _, kind := range core.AllDrawerKinds {
			drOut := DefaultRenderDrawer(&seedSnap, kind, 130, 0)
			if strings.Contains(drOut.Text, "\x1b[48;") || strings.Contains(drOut.Text, "\x1b[7") {
				t.Fatalf("DefaultRenderDrawer(theme=%q, kind=%q) emitted background/reverse SGR:\n%q", themeName, kind, drOut.Text)
			}
		}

		if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(convID), seedSnap); err != nil {
			t.Fatal(err)
		}
		ctl := NewController(Options{SessionID: convID, Width: 130, ExpandedRows: 12})
		frame := ctl.RenderFrame(130, 2)
		if strings.Contains(frame.Text, "\x1b[48;") || strings.Contains(frame.Text, "\x1b[7") {
			t.Fatalf("dock RenderFrame(theme=%q) emitted background/reverse SGR:\n%q", themeName, frame.Text)
		}
		// Hover a pill and verify hover highlight uses pure foreground
		for _, r := range frame.Rects {
			if r.ID == "pill:context" {
				ctl.StepEvent(term.InputEvent{
					Kind:  term.EventMouse,
					Mouse: term.MouseEvent{X: r.X + 1, Y: r.Y, Action: term.MouseActionMotion},
				})
				hovFrame := ctl.RenderFrame(130, 2)
				if strings.Contains(hovFrame.Text, "\x1b[48;") || strings.Contains(hovFrame.Text, "\x1b[7") {
					t.Fatalf("dock hovered RenderFrame(theme=%q) emitted background/reverse SGR:\n%q", themeName, hovFrame.Text)
				}
				break
			}
		}
	}
}

func TestDockWrapIsolationAndDynamicPaneRows(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_WRAP_ID", "")

	// Seed a stale other-window session in LatestSessionPointerPath() to prove wrap isolation!
	otherConv := "other-window-conv"
	if err := core.WriteJSONCompactAtomic(core.LatestSessionPointerPath(), core.LatestSessionPointer{
		ConversationID: otherConv,
		SessionID:      otherConv,
		ProjectDir:     "/tmp/unrelated-project",
		UpdatedAt:      time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(otherConv), core.HudSnapshot{
		ConversationID: otherConv,
		SessionID:      otherConv,
		Status: &core.StatusLineData{
			CWD: "/tmp/unrelated-project",
			Workspace: &core.StatusLineWorkspace{
				ProjectDir: "/tmp/unrelated-project",
				CurrentDir: "/tmp/unrelated-project",
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Create a fake git workspace dir with .git/HEAD pointing to feat/isolated-win
	winDir := filepath.Join(tmp, "my-isolated-repo")
	if err := os.MkdirAll(filepath.Join(winDir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(winDir, ".git", "HEAD"), []byte("ref: refs/heads/feat/isolated-win\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var resizeLog []string
	paneCtl := &term.PaneController{
		EnvLookup: func(k string) string {
			switch k {
			case "TMUX":
				return "/tmp/tmux-501/agy-hud,99,0"
			case "AGY_PANE_ID":
				return "%1"
			case "HUD_DOCK_PANE_ID":
				return "%2"
			default:
				return ""
			}
		},
		Runner: func(_ context.Context, name string, args ...string) (string, error) {
			resizeLog = append(resizeLog, name+" "+strings.Join(args, " "))
			return "", nil
		},
	}

	// Custom RenderFunc that returns 1 line collapsed and 6 lines for an open drawer
	ctl := NewController(Options{
		WrapID:       "agy-hud-win-1",
		InitialCWD:   winDir,
		CallerPaneID: "%1",
		DockPaneID:   "%2",
		Width:        120,
		PaneCtl:      paneCtl,
		RenderFunc: func(s *core.HudSnapshot) core.RenderOutput {
			conv := s.ConversationID
			return core.RenderOutput{
				Lines: []string{"✦ Antigravity │ 📁 " + filepath.Base(s.Status.EffectiveProjectDir()) + " │ 🌿 " + s.Git.Branch},
				Text:  "✦ Antigravity",
				Rects: []core.Rect{
					{X: 0, Y: 0, W: 14, H: 1, ID: "pill.git", ActionURI: "agy-hud://drawer/toggle/git?s=" + conv},
				},
				Width: s.TerminalWidth,
			}
		},
		DrawerRenderFunc: func(s *core.HudSnapshot, kind core.DrawerKind, w int) core.RenderOutput {
			return core.RenderOutput{
				Lines: []string{"┌─ Git ─┐", "│ row 1 │", "│ row 2 │", "│ row 3 │", "│ row 4 │", "└───────┘"},
				Text:  "drawer",
				Width: w,
			}
		},
	})

	// Millisecond 0: MUST NOT bleed other-window-conv; MUST anchor to winDir + git branch!
	snap0 := ctl.Snapshot()
	if snap0.ConversationID == otherConv {
		t.Fatalf("wrap dock bled unrelated latest.json session %q!", otherConv)
	}
	if snap0.Status == nil || snap0.Status.EffectiveProjectDir() != winDir {
		t.Fatalf("expected InitialCWD %q, got %+v", winDir, snap0.Status)
	}
	if snap0.Git.Branch != "feat/isolated-win" {
		t.Fatalf("expected git branch from .git/HEAD, got %q", snap0.Git.Branch)
	}

	// Idle 1-line HUD takes just 1 row!
	frame0 := ctl.RenderFrame(120, 0)
	if len(frame0.Lines) != 1 || ctl.DesiredPaneRows() != 1 {
		t.Fatalf("expected 1-row idle HUD, got lines=%d desired=%d", len(frame0.Lines), ctl.DesiredPaneRows())
	}

	// Click pill -> opens 6-line drawer (1 bar + 6 drawer = 7 total lines) -> resizes pane 1 -> 7!
	sr := ctl.StepEvent(term.InputEvent{
		Kind:  term.EventMouse,
		Mouse: term.MouseEvent{X: 2, Y: 0, Button: term.MouseButtonLeft, Action: term.MouseActionPress},
	})
	if sr.ResizedToRows != 7 {
		t.Fatalf("expected dynamic resize to 7 rows (1 bar + 6 drawer), got %d (log=%v)", sr.ResizedToRows, resizeLog)
	}

	// Esc closes drawer -> shrinks smoothly back to 1 row!
	srClose := ctl.StepEvent(term.InputEvent{
		Kind: term.EventKey,
		Key:  term.KeyEvent{Code: term.KeyEsc},
	})
	if srClose.ResizedToRows != 1 {
		t.Fatalf("expected dynamic shrink back to 1 row, got %d (log=%v)", srClose.ResizedToRows, resizeLog)
	}

	// Once WrapSessionPointerPath("agy-hud-win-1") appears, ReloadSnapshot attaches to that real conv!
	realConv := "real-conv-win-1"
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(realConv), core.HudSnapshot{
		ConversationID: realConv,
		SessionID:      realConv,
		Status:         &core.StatusLineData{CWD: winDir},
	}); err != nil {
		t.Fatal(err)
	}
	if err := core.WriteJSONCompactAtomic(core.WrapSessionPointerPath("agy-hud-win-1"), core.LatestSessionPointer{
		ConversationID: realConv,
		SessionID:      realConv,
		ProjectDir:     winDir,
		UpdatedAt:      time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	ctl.ReloadSnapshot(120)
	if ctl.Snapshot().ConversationID != realConv {
		t.Fatalf("expected dock to attach to %q once wrap pointer appeared, got %q", realConv, ctl.Snapshot().ConversationID)
	}
}

func TestDockForcesOSC8OffEvenWhenConfigEnablesOSC8Actions(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_OSC8", "1")
	t.Setenv("NO_COLOR", "")
	t.Setenv("COLORTERM", "truecolor")

	const convID = "conv-dock-no-osc8"
	cfg := core.DefaultConfig()
	cfg.OSC8Actions = true
	rem := float32(0.75)
	reset := int64(7200)
	seed := core.HudSnapshot{
		GeneratedAt:    time.Now().UTC(),
		ConversationID: convID,
		SessionID:      convID,
		Config:         cfg,
		Status: &core.StatusLineData{
			ConversationID: convID,
			PlanTier:       "Google AI Ultra",
			Model:          &core.StatusLineModelInfo{ID: "gemini-4-neon", DisplayName: "Gemini 4 Neon"},
			Quota: map[string]core.StatusLineQuotaBucket{
				"gemini-5h": {RemainingFraction: &rem, ResetInSeconds: &reset},
			},
		},
		UI: core.SessionUIState{
			ConversationID: convID,
			OpenDrawer:     core.DrawerQuota,
			DockActive:     false, // Even if disk state says false, RenderFrame MUST force DockActive=true!
		},
	}
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(convID), seed); err != nil {
		t.Fatal(err)
	}
	if err := core.WriteJSONAtomic(core.SessionStatePath(convID), seed.UI); err != nil {
		t.Fatal(err)
	}

	ctl := NewController(Options{
		SessionID:        convID,
		Width:            130,
		RenderFunc:       render.Render,
		DrawerRenderFunc: render.RenderDrawer,
	})
	frame := ctl.RenderFrame(130, 12)
	if strings.Contains(frame.Text, "\x1b]8;") {
		t.Fatalf("dock RenderFrame emitted OSC 8 hyperlink despite DockActive suppression:\n%q", frame.Text)
	}
	if !strings.Contains(term.StripANSI(frame.Text), "Usage & Model Quota") {
		t.Fatalf("expected DrawerQuota rendered inside dock frame, got:\n%s", term.StripANSI(frame.Text))
	}
}

func TestDockUnhandledKeyRefocusesCallerPane(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)

	const convID = "conv-dock-unhandled-key"
	var muxCalls []string
	paneCtl := &term.PaneController{
		EnvLookup: func(k string) string {
			switch k {
			case "TMUX":
				return "/tmp/tmux-501/agy-hud,42,0"
			case "AGY_PANE_ID":
				return "%1"
			case "HUD_DOCK_PANE_ID":
				return "%8"
			default:
				return ""
			}
		},
		Runner: func(_ context.Context, name string, args ...string) (string, error) {
			muxCalls = append(muxCalls, name+" "+strings.Join(args, " "))
			return "", nil
		},
	}

	ctl := NewController(Options{
		SessionID:    convID,
		CallerPaneID: "%1",
		DockPaneID:   "%8",
		Width:        120,
		PaneCtl:      paneCtl,
	})

	unhandled := []term.KeyEvent{
		{Code: term.KeyRune, Rune: '/'},
		{Code: term.KeyRune, Rune: 'a'},
		{Code: term.KeyRune, Rune: ' '},
		{Code: term.KeyEnter},
		{Code: term.KeyTab},
	}
	for _, ke := range unhandled {
		muxCalls = nil
		sr := ctl.StepEvent(term.InputEvent{Kind: term.EventKey, Key: ke})
		if sr.Quit {
			t.Errorf("unhandled key %+v unexpectedly set Quit=true", ke)
		}
		if sr.RefocusedPane != "%1" {
			t.Errorf("unhandled key %+v: RefocusedPane=%q, want %%1", ke, sr.RefocusedPane)
		}
		joined := strings.Join(muxCalls, "\n")
		if !strings.Contains(joined, "tmux select-pane -t %1") {
			t.Errorf("unhandled key %+v did not call tmux select-pane -t %%1; calls=%q", ke, joined)
		}
	}

	// Handled keys must NOT trigger the unhandled-key refocus branch.
	muxCalls = nil
	srDown := ctl.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyDown}})
	if !srDown.Redraw || srDown.RefocusedPane != "" || len(muxCalls) != 0 {
		t.Errorf("handled KeyDown unexpectedly refocused: sr=%+v calls=%v", srDown, muxCalls)
	}

	muxCalls = nil
	srQuit := ctl.StepEvent(term.InputEvent{Kind: term.EventKey, Key: term.KeyEvent{Code: term.KeyRune, Rune: 'q'}})
	if !srQuit.Quit || srQuit.RefocusedPane != "" || len(muxCalls) != 0 {
		t.Errorf("handled 'q' unexpectedly refocused: sr=%+v calls=%v", srQuit, muxCalls)
	}
}
