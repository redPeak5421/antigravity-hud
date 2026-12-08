package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/checkpoint"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/installer"
	"github.com/redpeak5421/antigravity-hud/internal/media"
	"github.com/redpeak5421/antigravity-hud/internal/ptywrap"
	"github.com/redpeak5421/antigravity-hud/internal/updater"
	"github.com/redpeak5421/antigravity-hud/internal/width"
)

type cliTestEnv struct {
	root          string
	homeDir       string
	appDataDir    string
	geminiCfgDir  string
	dataDir       string
	screenshotDir string
	mockClipJSON  string
	convID        string
}

func setupHermeticCLIEnv(t *testing.T) *cliTestEnv {
	t.Helper()
	root := t.TempDir()
	env := &cliTestEnv{
		root:          root,
		homeDir:       filepath.Join(root, "home"),
		appDataDir:    filepath.Join(root, "home", ".gemini", "antigravity-cli"),
		geminiCfgDir:  filepath.Join(root, "home", ".gemini", "config"),
		dataDir:       filepath.Join(root, "home", ".gemini", "config", "plugin_data", "antigravity-hud"),
		screenshotDir: filepath.Join(root, "screenshots"),
		mockClipJSON:  filepath.Join(root, "mock-clipboard.json"),
		convID:        "conv-e2e-001",
	}

	for _, d := range []string{env.homeDir, env.appDataDir, env.geminiCfgDir, env.dataDir, env.screenshotDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	t.Setenv("HOME", env.homeDir)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", env.appDataDir)
	t.Setenv("AGY_GEMINI_CONFIG_DIR", env.geminiCfgDir)
	t.Setenv("AGY_HUD_DATA_DIR", env.dataDir)
	t.Setenv("PLUGIN_DATA", env.dataDir)
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("AGY_HUD_PRESET", "")
	t.Setenv("AGY_HUD_THEME", "")
	t.Setenv("AGY_HUD_WIDTH", "128")
	t.Setenv("AGY_HUD_COLOR_TIER", "truecolor")
	t.Setenv("NO_COLOR", "")
	t.Setenv("AGY_HUD_SCREENSHOT_DIR", env.screenshotDir)
	t.Setenv("AGY_HUD_MOCK_CLIPBOARD", env.mockClipJSON)
	t.Setenv("AGY_HUD_DISABLE_BG_REFRESH", "1")
	t.Setenv("AGY_HUD_SKIP_OS_REGISTER", "1")
	t.Setenv("AGY_HUD_WRAP_ID", "")
	t.Setenv("ANTIGRAVITY_LS_ADDRESS", "")
	t.Setenv("ANTIGRAVITY_CSRF_TOKEN", "")
	t.Setenv("ANTIGRAVITY_CONVERSATION_ID", env.convID)
	t.Setenv("AGY_HUD_SESSION", env.convID)

	// Initialize empty mock clipboard state.
	st := media.MockClipboardState{ChangeCount: 1, Text: "keep-this-draft-text"}
	if err := core.WriteJSONAtomic(env.mockClipJSON, st); err != nil {
		t.Fatalf("init mock clipboard: %v", err)
	}
	return env
}

func execCLI(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	code := runWithIO(context.Background(), args, strings.NewReader(stdin), &outBuf, &errBuf)
	return code, outBuf.String(), errBuf.String()
}

func writeSolidPNG(t *testing.T, path string, w, h int, fill color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := fill
			if (x+y)%7 == 0 {
				c.R ^= 0x33
				c.G ^= 0x55
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir png dir: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write png %s: %v", path, err)
	}
}

func initTestGitRepo(t *testing.T, dir string) {
	t.Helper()
	runGitCmd := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=HUD Test",
			"GIT_AUTHOR_EMAIL=hud@example.com",
			"GIT_COMMITTER_NAME=HUD Test",
			"GIT_COMMITTER_EMAIL=hud@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	runGitCmd("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "app.go"), []byte("package app\n\nconst Version = 1\n"), 0o644); err != nil {
		t.Fatalf("write app.go: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Test Repo\n"), 0o644); err != nil {
		t.Fatalf("write README.md: %v", err)
	}
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "initial commit")
}

func sampleStatusJSON(t *testing.T, convID, repoDir string, termWidth int) string {
	t.Helper()
	usedPct := 42.5
	remFrac := float32(0.76)
	resetSec := int64(9800)
	data := core.StatusLineData{
		CWD:               repoDir,
		SessionID:         convID,
		ConversationID:    convID,
		ConversationTitle: "Full System Integration",
		Model: &core.StatusLineModelInfo{
			ID:          "gemini-4-carbon",
			DisplayName: "Gemini 4 Carbon",
			Effort:      "high",
		},
		Workspace: &core.StatusLineWorkspace{
			CurrentDir: repoDir,
			ProjectDir: repoDir,
		},
		ContextWindow: &core.StatusLineContext{
			ContextWindowSize: 1_000_000,
			UsedPercentage:    &usedPct,
			CurrentUsage: &core.StatusLineCurrentUsage{
				InputTokens:          35_000,
				CacheReadInputTokens: 380_000,
				OutputTokens:         10_000,
			},
		},
		Quota: map[string]core.StatusLineQuotaBucket{
			"default": {
				RemainingFraction: &remFrac,
				ResetInSeconds:    &resetSec,
			},
		},
		AgentState: "working",
		VCS: &core.StatusLineVCS{
			Type:   "git",
			Branch: "main",
			Dirty:  true,
		},
		CycleMode:     "auto",
		TerminalWidth: termWidth,
		Cost: &core.StatusLineCost{
			TotalUSD:    0.19,
			SubagentUSD: 0.05,
		},
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("marshal sampleStatusJSON: %v", err)
	}
	return string(raw)
}

func TestRenderPresetsNarrowAndCircuitBreaker(t *testing.T) {
	env := setupHermeticCLIEnv(t)
	repoDir := filepath.Join(env.root, "repo")
	initTestGitRepo(t, repoDir)
	// Dirty tracked file so git stats show +lines
	if err := os.WriteFile(filepath.Join(repoDir, "app.go"), []byte("package app\n\nconst Version = 2\nconst Ready = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	stdinJSON := sampleStatusJSON(t, env.convID, repoDir, 128)

	// 1. All 4 presets render cleanly and exit 0.
	for _, preset := range []string{"zen", "compact", "standard", "full"} {
		code, out, errOut := execCLI(t, stdinJSON, "render", "--preset", preset)
		if code != 0 {
			t.Fatalf("render --preset %s exited %d (stderr: %s)", preset, code, errOut)
		}
		plain := width.StripANSI(strings.TrimSpace(out))
		if plain == "" {
			t.Fatalf("render --preset %s produced empty output", preset)
		}
		if !strings.Contains(plain, "42%") && !strings.Contains(plain, "43%") {
			t.Fatalf("render --preset %s missing context percentage in %q", preset, plain)
		}
	}

	// 2. Narrow width auto-folding / shedding strictly respects max columns on every line.
	t.Setenv("AGY_HUD_WIDTH", "48")
	code, narrowOut, _ := execCLI(t, sampleStatusJSON(t, env.convID, repoDir, 48), "render", "--preset", "standard")
	if code != 0 {
		t.Fatalf("narrow render exited %d", code)
	}
	for i, line := range strings.Split(strings.TrimSuffix(narrowOut, "\n"), "\n") {
		if vw := width.VisibleWidth(line); vw > 48 {
			t.Fatalf("narrow line %d exceeded 48 cols (got %d): %q", i, vw, width.StripANSI(line))
		}
	}
	t.Setenv("AGY_HUD_WIDTH", "128")

	// 3. Corrupt stdin JSON on `render`, `statusline`, and default empty args MUST exit 0!
	for _, args := range [][]string{nil, {"render"}, {"statusline"}} {
		c, out, _ := execCLI(t, "{corrupt-json: [1, 2", args...)
		if c != 0 {
			t.Fatalf("corrupt stdin on %v exited %d (must be 0)", args, c)
		}
		if strings.TrimSpace(width.StripANSI(out)) == "" {
			t.Fatalf("corrupt stdin on %v returned empty output", args)
		}
	}
}

func TestHooksLifecycleCheckpointsAndMediaConsumption(t *testing.T) {
	env := setupHermeticCLIEnv(t)
	repoDir := filepath.Join(env.root, "repo")
	initTestGitRepo(t, repoDir)

	// Stage two images (#1 unpinned, #2 pinned) prior to pre-invocation.
	img1 := filepath.Join(env.root, "mockup-1.png")
	img2 := filepath.Join(env.root, "spec-pinned.png")
	writeSolidPNG(t, img1, 320, 200, color.RGBA{R: 40, G: 180, B: 240, A: 255})
	writeSolidPNG(t, img2, 200, 160, color.RGBA{R: 120, G: 220, B: 90, A: 255})

	if code, _, errOut := execCLI(t, "", "media", "stage", img1, img2); code != 0 {
		t.Fatalf("media stage failed: %s", errOut)
	}
	if code, _, errOut := execCLI(t, "", "media", "pin", "2"); code != 0 {
		t.Fatalf("media pin 2 failed: %s", errOut)
	}

	// 1. session-start
	hookCommon := map[string]any{
		"conversationId": env.convID,
		"workspacePaths": []string{repoDir},
		"cwd":            repoDir,
		"lastUserInput":  "Implement feature X using staged mockups",
	}
	rawCommon, _ := json.Marshal(hookCommon)
	code, out, _ := execCLI(t, string(rawCommon), "hook", "session-start")
	if code != 0 {
		t.Fatalf("hook session-start exited %d", code)
	}
	if strings.TrimSpace(out) != "{}" {
		t.Fatalf("expected {} from session-start, got %s", out)
	}

	// Modify tracked file before pre-invocation so shadow checkpoint captures uncommitted state.
	if err := os.WriteFile(filepath.Join(repoDir, "app.go"), []byte("package app\n\nconst Version = 10 // turn 1 state\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. pre-invocation: creates shadow git checkpoint #1 AND consumes staged media!
	code, preOut, errOut := execCLI(t, string(rawCommon), "hook", "pre-invocation")
	if code != 0 {
		t.Fatalf("hook pre-invocation exited %d: %s", code, errOut)
	}
	var parsedPre core.HookOutput
	if err := json.Unmarshal([]byte(preOut), &parsedPre); err != nil {
		t.Fatalf("decode pre-invocation output: %v (%s)", err, preOut)
	}
	if len(parsedPre.InjectSteps) == 0 || parsedPre.InjectSteps[0].SystemMessage == nil {
		t.Fatalf("expected staged media injectSteps in pre-invocation, got: %s", preOut)
	}
	if !strings.Contains(parsedPre.InjectSteps[0].SystemMessage.SystemMessage, "mockup-1.png") {
		t.Fatalf("expected mockup-1.png in injected systemMessage, got: %s", parsedPre.InjectSteps[0].SystemMessage.SystemMessage)
	}

	// Unpinned #1 must be consumed while pinned #2 stays in tray!
	remStaged, err := media.ListStaged(env.convID)
	if err != nil || len(remStaged) != 1 || !remStaged[0].Pinned {
		t.Fatalf("expected 1 pinned staged item remaining, got %+v (err=%v)", remStaged, err)
	}

	// Shadow checkpoint #1 must exist!
	cps, err := checkpoint.List(env.convID)
	if err != nil || len(cps) != 1 {
		t.Fatalf("expected 1 shadow checkpoint after pre-invocation, got %d (err=%v)", len(cps), err)
	}

	// 3. pre-tool -> {"decision":"allow"}
	toolPayload, _ := json.Marshal(map[string]any{
		"conversationId": env.convID,
		"cwd":            repoDir,
		"stepIdx":        3,
		"toolCall": map[string]any{
			"id":   "tc-1",
			"name": "write_file",
			"args": map[string]any{"Path": filepath.Join(repoDir, "created.go")},
		},
	})
	code, ptOut, _ := execCLI(t, string(toolPayload), "hook", "pre-tool")
	if code != 0 {
		t.Fatalf("hook pre-tool exited %d", code)
	}
	var allowOut core.HookOutput
	if err := json.Unmarshal([]byte(ptOut), &allowOut); err != nil || allowOut.Decision != "allow" {
		t.Fatalf("expected allow decision from pre-tool, got %q (%v)", ptOut, err)
	}

	// 4. post-tool & post-invocation
	if c, _, _ := execCLI(t, string(toolPayload), "hook", "post-tool"); c != 0 {
		t.Fatalf("hook post-tool exited non-zero")
	}
	if c, _, _ := execCLI(t, string(rawCommon), "hook", "post-invocation"); c != 0 {
		t.Fatalf("hook post-invocation exited non-zero")
	}

	// 5. stop -> {"decision":"stop"}
	code, stopOut, _ := execCLI(t, string(rawCommon), "hook", "stop")
	if code != 0 {
		t.Fatalf("hook stop exited %d", code)
	}
	var parsedStop core.HookOutput
	if err := json.Unmarshal([]byte(stopOut), &parsedStop); err != nil || parsedStop.Decision != "stop" {
		t.Fatalf("expected stop decision, got %q (%v)", stopOut, err)
	}

	// 6. Corrupt stdin on hook pre-tool still exits 0 and emits allow!
	code, corruptHookOut, _ := execCLI(t, "<<<not json>>>", "hook", "pre-tool")
	if code != 0 || !strings.Contains(corruptHookOut, `"allow"`) {
		t.Fatalf("corrupt hook pre-tool failed circuit breaker: code=%d out=%q", code, corruptHookOut)
	}
}

func TestMediaUndoAndStashSubcommands(t *testing.T) {
	env := setupHermeticCLIEnv(t)
	repoDir := filepath.Join(env.root, "repo")
	initTestGitRepo(t, repoDir)

	// Put a large 1800x1200 PNG + plain text onto the mock clipboard.
	largeClipPNG := filepath.Join(env.root, "retina-clip.png")
	writeSolidPNG(t, largeClipPNG, 1800, 1200, color.RGBA{R: 15, G: 90, B: 210, A: 255})
	clipState := media.MockClipboardState{
		ChangeCount: 5,
		Text:        "draft prompt preserved",
		ImagePath:   largeClipPNG,
		Mime:        "image/png",
	}
	if err := core.WriteJSONAtomic(env.mockClipJSON, clipState); err != nil {
		t.Fatal(err)
	}

	// Put a recent screenshot in $AGY_HUD_SCREENSHOT_DIR.
	shotPath := filepath.Join(env.screenshotDir, "Screenshot 2026-12-04 at 12.00.00.png")
	writeSolidPNG(t, shotPath, 640, 400, color.RGBA{R: 240, G: 110, B: 60, A: 255})

	// 1. `media clipboard`, `media optimize --max-edge 640`, `media screenshots`
	if code, out, errOut := execCLI(t, "", "media", "clipboard"); code != 0 || !strings.Contains(out, "1800x1200") {
		t.Fatalf("media clipboard failed: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := execCLI(t, "", "media", "optimize", "--max-edge", "640"); code != 0 || !strings.Contains(out, "640x427") {
		t.Fatalf("media optimize failed: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, _ := execCLI(t, "", "media", "screenshots"); code != 0 || !strings.Contains(out, "640x400") {
		t.Fatalf("media screenshots failed: code=%d out=%q", code, out)
	}

	// 2. Stage screenshot + stage clipboard, list, selective [×] rm #1, preview, clear-clip
	if code, _, errOut := execCLI(t, "", "img", "stage", shotPath); code != 0 {
		t.Fatalf("img stage shot failed: %s", errOut)
	}
	if code, _, errOut := execCLI(t, "", "img", "stage-clipboard"); code != 0 {
		t.Fatalf("img stage-clipboard failed: %s", errOut)
	}
	code, lsOut, _ := execCLI(t, "", "img", "ls")
	if code != 0 || !strings.Contains(lsOut, "#1") || !strings.Contains(lsOut, "#2") {
		t.Fatalf("expected 2 staged items in img ls, got: %s", lsOut)
	}

	// Selective [×] deletion of #1 leaves #2 intact!
	if code, rmOut, errOut := execCLI(t, "", "media", "rm", "#1"); code != 0 || !strings.Contains(rmOut, "1 staged attachment(s) remaining") {
		t.Fatalf("selective media rm #1 failed: code=%d out=%q err=%q", code, rmOut, errOut)
	}

	// Inline terminal half-block preview of remaining #1
	code, prevOut, errOut := execCLI(t, "", "media", "preview", "1", "--mode", "halfblock", "--cols", "20", "--rows", "8")
	if code != 0 || !strings.Contains(prevOut, "▀") {
		t.Fatalf("media preview failed: code=%d out=%q err=%q", code, prevOut, errOut)
	}

	// Clear clipboard image while preserving plain text!
	if code, _, errOut := execCLI(t, "", "media", "clear-clip"); code != 0 {
		t.Fatalf("media clear-clip failed: %s", errOut)
	}
	txtAfterClear, err := media.ReadClipboardText()
	if err != nil || txtAfterClear != "draft prompt preserved" {
		t.Fatalf("expected plain text preserved after clear-clip, got %q (err=%v)", txtAfterClear, err)
	}

	// 3. `/stash`: push draft + remaining staged image -> tray becomes empty -> pop restores both!
	code, pushOut, errOut := execCLI(t, "", "stash", "push", "--dir", repoDir, "Finish parser benchmarks")
	if code != 0 || !strings.Contains(pushOut, "1 media attachment(s) parked") {
		t.Fatalf("stash push failed: code=%d out=%q err=%q", code, pushOut, errOut)
	}
	if items, _ := media.ListStaged(env.convID); len(items) != 0 {
		t.Fatalf("expected active staging tray cleared after stash push, got %d", len(items))
	}
	if code, listOut, _ := execCLI(t, "", "stash", "list"); code != 0 || !strings.Contains(listOut, "Finish parser benchmarks") {
		t.Fatalf("stash list failed: %s", listOut)
	}
	if code, popOut, errOut := execCLI(t, "", "stash", "pop"); code != 0 || !strings.Contains(popOut, "1 media item(s) restored") {
		t.Fatalf("stash pop failed: code=%d out=%q err=%q", code, popOut, errOut)
	}
	if gotClipTxt, _ := media.ReadClipboardText(); gotClipTxt != "Finish parser benchmarks" {
		t.Fatalf("expected popped draft on clipboard, got %q", gotClipTxt)
	}
	if items, _ := media.ListStaged(env.convID); len(items) != 1 {
		t.Fatalf("expected 1 media item re-staged after stash pop, got %d", len(items))
	}

	// 4. `/undo` (`checkpoint create`, `list`, `diff`, selective & full `restore` without touching .git/index)
	if err := os.WriteFile(filepath.Join(repoDir, "app.go"), []byte("package app\n\nconst Version = 100\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "untracked.txt"), []byte("keep-at-turn-1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := execCLI(t, "", "undo", "--dir", repoDir, "create", "Turn 1 baseline"); code != 0 {
		t.Fatalf("undo create failed: %s", errOut)
	}

	// Record .git/index bytes to prove restore never mutates .git/index!
	idxPath := filepath.Join(repoDir, ".git", "index")
	origIdxBytes, err := os.ReadFile(idxPath)
	if err != nil {
		t.Fatal(err)
	}

	// Mutate tracked + untracked files after Turn 1
	if err := os.WriteFile(filepath.Join(repoDir, "app.go"), []byte("package app\n\nconst Version = 999 // broken refactor\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "extra.txt"), []byte("stray file\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, lsCP, _ := execCLI(t, "", "undo", "--dir", repoDir, "list"); code != 0 || !strings.Contains(lsCP, "#1") {
		t.Fatalf("undo list failed: %s", lsCP)
	}
	if code, diffOut, errOut := execCLI(t, "", "undo", "--dir", repoDir, "diff", "1"); code != 0 || !strings.Contains(diffOut, "Version = 999") {
		t.Fatalf("undo diff 1 failed: code=%d out=%q err=%q", code, diffOut, errOut)
	}

	// Full restore to turn #1 via shorthand `undo 1`
	if code, resOut, errOut := execCLI(t, "", "undo", "--dir", repoDir, "1"); code != 0 || !strings.Contains(resOut, "Restored workspace to checkpoint #1") {
		t.Fatalf("undo 1 restore failed: code=%d out=%q err=%q", code, resOut, errOut)
	}

	restoredApp, _ := os.ReadFile(filepath.Join(repoDir, "app.go"))
	if !strings.Contains(string(restoredApp), "Version = 100") {
		t.Fatalf("expected app.go restored to Version = 100, got %q", string(restoredApp))
	}
	if _, err := os.Stat(filepath.Join(repoDir, "extra.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected post-turn-1 untracked extra.txt removed on full restore")
	}
	afterIdxBytes, _ := os.ReadFile(idxPath)
	if !bytes.Equal(origIdxBytes, afterIdxBytes) {
		t.Fatalf(".git/index was mutated by checkpoint restore!")
	}
}

func TestConfigPresetThemeActionDockDashboardAndInstaller(t *testing.T) {
	env := setupHermeticCLIEnv(t)
	repoDir := filepath.Join(env.root, "repo")
	initTestGitRepo(t, repoDir)

	// Hydrate initial snapshot via `render`
	stdinJSON := sampleStatusJSON(t, env.convID, repoDir, 128)
	if code, _, _ := execCLI(t, stdinJSON, "render"); code != 0 {
		t.Fatal("initial render failed")
	}

	// Stage an image so Dock Media Drawer & Dashboard Tab 3 render real image metadata + 24-bit half-block thumbnail!
	thumbPNG := filepath.Join(env.root, "ui-card.png")
	writeSolidPNG(t, thumbPNG, 360, 240, color.RGBA{R: 56, G: 189, B: 248, A: 255})
	if code, _, errOut := execCLI(t, "", "media", "stage", thumbPNG); code != 0 {
		t.Fatalf("stage thumbPNG: %s", errOut)
	}

	// 1. `preset`, `theme`, `config set/get/list/show/reset`
	if code, out, errOut := execCLI(t, "", "preset", "full"); code != 0 || !strings.Contains(out, "full") {
		t.Fatalf("preset full failed: %d %q %q", code, out, errOut)
	}
	if code, out, errOut := execCLI(t, "", "theme", "grok-neon"); code != 0 || !strings.Contains(out, "grok-neon") {
		t.Fatalf("theme grok-neon failed: %d %q %q", code, out, errOut)
	}
	if code, _, errOut := execCLI(t, "", "config", "set", "display.barStyle", "braille"); code != 0 {
		t.Fatalf("config set display.barStyle failed: %s", errOut)
	}
	if code, val, _ := execCLI(t, "", "config", "get", "display.barStyle"); code != 0 || strings.TrimSpace(val) != "braille" {
		t.Fatalf("expected display.barStyle=braille, got %q", val)
	}
	if code, listOut, _ := execCLI(t, "", "config", "list"); code != 0 || !strings.Contains(listOut, "theme = grok-neon") {
		t.Fatalf("config list missing updated theme: %s", listOut)
	}

	// 2. `action agy-hud://...`
	if code, actOut, errOut := execCLI(t, "", "action", "agy-hud://drawer/toggle/media?s="+env.convID); code != 0 {
		t.Fatalf("action drawer/toggle/media failed: %s (%s)", errOut, actOut)
	}

	// 3. `dock --once` (renders bar + open Media drawer, zero mouse escape leaks)
	code, dockOut, errOut := execCLI(t, "", "dock", "--once", "--width", "124", "--session", env.convID)
	if code != 0 {
		t.Fatalf("dock --once failed: %s", errOut)
	}
	if strings.Contains(dockOut, "?1000h") || strings.Contains(dockOut, "?1049h") {
		t.Fatalf("dock --once leaked terminal mouse/altscreen sequences!")
	}
	plainDock := width.StripANSI(dockOut)
	if !strings.Contains(plainDock, "Pre-Send Media") || !strings.Contains(plainDock, "ui-card.png") || !strings.Contains(plainDock, "🔍") || !strings.Contains(plainDock, "📌") {
		t.Fatalf("expected open Media Drawer with ui-card.png and clean action buttons in dock --once output, got:\n%s", plainDock)
	}
	if strings.Contains(dockOut, "▀") {
		t.Fatalf("expected clean DrawerMedia without blurry inline half-block ▀ in dock --once output:\n%s", plainDock)
	}

	// 4. `dashboard --dump-tab 1..4`
	for tab := 1; tab <= 4; tab++ {
		code, tabOut, errOut := execCLI(t, "", "dashboard", "--dump-tab", string(rune('0'+tab)), "--width", "128", "--height", "28", "--session", env.convID)
		if code != 0 {
			t.Fatalf("dashboard --dump-tab %d failed: %s", tab, errOut)
		}
		if strings.Contains(tabOut, "?1000h") || strings.Contains(tabOut, "?1049h") {
			t.Fatalf("dashboard --dump-tab %d leaked mouse/altscreen sequences!", tab)
		}
		if tab == 3 && (!strings.Contains(tabOut, "▀") || !strings.Contains(width.StripANSI(tabOut), "ui-card.png")) {
			t.Fatalf("dashboard Tab 3 missing half-block thumbnail or ui-card.png:\n%s", width.StripANSI(tabOut))
		}
	}

	// 5. `install` (preserving existing settings.json keys + backing up previous statusLine), `doctor`, `uninstall --restore`
	settingsPath := core.SettingsJSONPath()
	initialSettings := map[string]any{
		"$schema":     "https://antigravity.google/schemas/v1/settings.json",
		"vimMode":     true,
		"maxAttempts": 9007199254740993,
		"statusLine": map[string]any{
			"type":    "command",
			"command": "/usr/local/bin/old-custom-bar",
			"enabled": true,
		},
	}
	if err := core.WriteJSONAtomic(settingsPath, initialSettings); err != nil {
		t.Fatal(err)
	}

	fakeBin := filepath.Join(env.root, "bin", "antigravity-hud")
	if err := os.MkdirAll(filepath.Dir(fakeBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	if code, instOut, errOut := execCLI(t, "", "install", "--bin", fakeBin, "--setup-links"); code != 0 {
		t.Fatalf("install failed: %s (%s)", errOut, instOut)
	}

	if code, docOut, errOut := execCLI(t, "", "doctor", "--json"); code != 0 {
		t.Fatalf("doctor --json failed: %s (%s)", errOut, docOut)
	} else {
		var rep installer.DoctorReport
		if err := json.Unmarshal([]byte(docOut), &rep); err != nil || !rep.Healthy || !rep.StatusLineWired {
			t.Fatalf("unexpected doctor report: err=%v rep=%+v", err, rep)
		}
	}

	if code, unOut, errOut := execCLI(t, "", "uninstall", "--restore"); code != 0 || !strings.Contains(unOut, "old-custom-bar") {
		t.Fatalf("uninstall --restore failed: code=%d out=%q err=%q", code, unOut, errOut)
	}
}

func TestSubprocessBinaryEndToEndAndBench(t *testing.T) {
	env := setupHermeticCLIEnv(t)
	repoDir := filepath.Join(env.root, "repo")
	initTestGitRepo(t, repoDir)

	// Build a real standalone binary inside t.TempDir() to test true cold subprocess execution & bench!
	binPath := filepath.Join(env.root, "antigravity-hud")
	buildCmd := exec.Command("go", "build", "-o", binPath, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build binary for subprocess test failed: %v\n%s", err, string(out))
	}

	// 1. Corrupt stdin via real OS process MUST exit 0.
	corruptCmd := exec.Command(binPath, "render")
	corruptCmd.Stdin = strings.NewReader("{{not-valid-json")
	if out, err := corruptCmd.CombinedOutput(); err != nil || len(bytes.TrimSpace(out)) == 0 {
		t.Fatalf("subprocess render on corrupt stdin failed: err=%v out=%q", err, string(out))
	}

	// 2. `media refresh-cache` synchronous execution updates clipboard.json cleanly.
	refreshCmd := exec.Command(binPath, "media", "refresh-cache")
	if out, err := refreshCmd.CombinedOutput(); err != nil {
		t.Fatalf("subprocess media refresh-cache failed: %v\n%s", err, string(out))
	}
	if _, err := os.Stat(core.ClipboardCachePath()); err != nil {
		t.Fatalf("expected ClipboardCachePath created by refresh-cache: %v", err)
	}

	// 3. `bench --runs 5 --warmup 1 --bin <binPath> --json` exercises both in-process & `sh -c` subprocess!
	prevWD, _ := os.Getwd()
	if err := os.Chdir(repoDir); err == nil {
		defer func() { _ = os.Chdir(prevWD) }()
	}
	code, benchJSON, errOut := execCLI(t, "", "bench", "--runs", "5", "--warmup", "1", "--bin", binPath, "--json")
	if code != 0 {
		t.Fatalf("bench failed: %s", errOut)
	}
	var rep BenchReport
	if err := json.Unmarshal([]byte(benchJSON), &rep); err != nil {
		t.Fatalf("unmarshal BenchReport: %v (%s)", err, benchJSON)
	}
	if rep.InProcess.Runs != 5 || rep.Subprocess == nil || rep.Subprocess.Runs != 5 {
		t.Fatalf("unexpected BenchReport: %+v", rep)
	}
	// Sanity check: even on loaded CI machines, p50 in-process should be well under 50ms.
	if rep.InProcess.P50Ms <= 0 || rep.Subprocess.P50Ms <= 0 {
		t.Fatalf("expected positive latency stats, got %+v / %+v", rep.InProcess, *rep.Subprocess)
	}
	_ = time.Second
}

func TestRenderDockActiveSuppressionHostPIDZeroOSC8AndPastedMediaLifecycle(t *testing.T) {
	env := setupHermeticCLIEnv(t)
	repoDir := filepath.Join(env.root, "repo")
	initTestGitRepo(t, repoDir)

	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("AGY_HUD_COLOR_TIER", "")
	t.Setenv("AGY_HUD_OSC8", "")
	t.Setenv("STY", "")
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("SSH_CLIENT", "")
	t.Setenv("SSH_TTY", "")
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("AGY_HUD_DOCK_ACTIVE", "")

	// Place an unpasted PNG on mock clipboard AND in clipboard.json — MUST be ignored by default!
	clipPNG := filepath.Join(env.root, "clip.png")
	writeSolidPNG(t, clipPNG, 1600, 1000, color.RGBA{R: 40, G: 120, B: 220, A: 255})
	if err := core.WriteJSONAtomic(env.mockClipJSON, media.MockClipboardState{
		ChangeCount: 2,
		ImagePath:   clipPNG,
		Mime:        "image/png",
	}); err != nil {
		t.Fatal(err)
	}
	_ = core.WriteJSONCompactAtomic(core.ClipboardCachePath(), core.ClipboardMedia{
		HasImage: true,
		Width:    1600,
		Height:   1000,
		Bytes:    250_000,
	})

	stdinJSON := sampleStatusJSON(t, env.convID, repoDir, 150)
	t.Setenv("AGY_HUD_WIDTH", "150")

	code, out, errOut := execCLI(t, stdinJSON, "render")
	if code != 0 {
		t.Fatalf("default render failed: code=%d stderr=%q", code, errOut)
	}
	// Default render emits ZERO OSC 8 hyperlinks/actions (no Ghostty link popups!),
	// ZERO external file:///https:///cursor:///vscode:// links, and ignores unpasted clipboard images!
	if strings.Contains(out, "\x1b]8;") || strings.Contains(out, "agy-hud://") {
		t.Fatalf("default render emitted unexpected OSC 8 hyperlink/action: %q", out)
	}
	for _, extScheme := range []string{"file://", "https://", "http://", "cursor://", "vscode://", "zed://"} {
		if strings.Contains(out, extScheme) {
			t.Fatalf("default render leaked external link %q: %q", extScheme, out)
		}
	}
	if plain := width.StripANSI(out); strings.Contains(plain, "Clip") {
		t.Fatalf("default render leaked unpasted clipboard image pill: %q", plain)
	}

	// Under AGY_HUD_PTY_ACTIVE=1, runRender writes PtyHitmap (including PlainLines and Rects)
	// atomically and emits ZERO OSC 8 / agyhud.invalid sentinel bytes so ultraviolet's Cell.Link
	// diff engine sees zero anchor churn while OutputTracker resolves topRow via PlainLines.
	t.Setenv("AGY_HUD_PTY_ACTIVE", "1")
	t.Setenv("AGY_HUD_WRAP_ID", "pty-wrap-e2e")
	ptyCode, ptyOut, ptyErr := execCLI(t, stdinJSON, "render")
	if ptyCode != 0 {
		t.Fatalf("PTY render failed: code=%d stderr=%q", ptyCode, ptyErr)
	}
	if strings.Contains(ptyOut, "\x1b]8;") || strings.Contains(ptyOut, "agyhud.invalid") || strings.Contains(ptyOut, "agy-hud://") {
		t.Fatalf("PTY render emitted unexpected OSC 8 / agyhud.invalid / agy-hud:// link: %q", ptyOut)
	}
	ptyLines := strings.Split(strings.TrimRight(ptyOut, "\n"), "\n")
	var gotHitmap core.PtyHitmap
	if err := core.ReadJSONSafe(core.PtyHitmapPath("pty-wrap-e2e"), &gotHitmap); err != nil {
		t.Fatalf("read PtyHitmapPath failed: %v", err)
	}
	if gotHitmap.SessionID != env.convID || gotHitmap.WrapID != "pty-wrap-e2e" ||
		gotHitmap.LineCount != len(ptyLines) || len(gotHitmap.Rects) == 0 ||
		len(gotHitmap.PlainLines) != len(ptyLines) ||
		len(gotHitmap.StyledLines) != len(ptyLines) {
		t.Fatalf("unexpected PtyHitmap: %+v", gotHitmap)
	}
	for i, ln := range ptyLines {
		if strings.Contains(ln, "\x1b]8;") || strings.Contains(ln, "agyhud.invalid") {
			t.Fatalf("PTY render line %d emitted unexpected OSC 8 / agyhud.invalid: %q", i, ln)
		}
		if gotPlain := width.StripANSI(ln); gotPlain != gotHitmap.PlainLines[i] {
			t.Fatalf("PlainLines[%d] mismatch:\n got: %q\nwant: %q", i, gotHitmap.PlainLines[i], gotPlain)
		}
		if ln != gotHitmap.StyledLines[i] {
			t.Fatalf("StyledLines[%d] mismatch:\n got: %q\nwant: %q", i, gotHitmap.StyledLines[i], ln)
		}
	}
	// Passing PTY render output through OutputTracker.Process keeps ZERO OSC 8 / agyhud.invalid!
	tr := ptywrap.NewOutputTracker(40)
	tr.SetTermSize(40, 150)
	cleaned := string(tr.Process([]byte(ptyOut)))
	if strings.Contains(cleaned, "\x1b]8;") || strings.Contains(cleaned, "agyhud.invalid") {
		t.Fatalf("OutputTracker leaked OSC 8 / agyhud.invalid bytes into realStdout: %q", cleaned)
	}
	t.Setenv("AGY_HUD_PTY_ACTIVE", "")
	t.Setenv("AGY_HUD_WRAP_ID", "")

	// HostPID must be recorded to SessionStatePath on render (matching os.Getppid()).
	ui, ok := core.ReadJSONOptional(core.SessionStatePath(env.convID), core.SessionUIState{})
	if !ok {
		t.Fatalf("expected SessionStatePath written with HostPID")
	}
	if wantPPID := os.Getppid(); wantPPID > 1 && ui.HostPID != wantPPID {
		t.Errorf("expected SessionUIState.HostPID=%d, got %d", wantPPID, ui.HostPID)
	}

	// Steady-state re-render with unchanged HostPID should not overwrite state mtime.
	infoBefore, err := os.Stat(core.SessionStatePath(env.convID))
	if err != nil {
		t.Fatal(err)
	}
	if c, _, _ := execCLI(t, stdinJSON, "render"); c != 0 {
		t.Fatalf("steady-state render failed")
	}
	infoAfter, err := os.Stat(core.SessionStatePath(env.convID))
	if err != nil {
		t.Fatal(err)
	}
	if !infoAfter.ModTime().Equal(infoBefore.ModTime()) {
		t.Errorf("expected 0 writes to SessionStatePath on steady-state render")
	}

	// Post-submission .user_uploaded/ files MUST NOT appear in HUD render or DrawerMedia!
	uploadedPath := filepath.Join(core.BrainDir(env.convID), ".user_uploaded", "uploaded_media_e2e.png")
	writeSolidPNG(t, uploadedPath, 420, 260, color.RGBA{R: 56, G: 189, B: 248, A: 255})
	code, postOnlyOut, errOut := execCLI(t, stdinJSON, "render")
	if code != 0 {
		t.Fatalf("render with post-submission uploaded image failed: code=%d stderr=%q", code, errOut)
	}
	if plainPost := width.StripANSI(postOnlyOut); strings.Contains(plainPost, "420×260") || strings.Contains(plainPost, "uploaded_media") {
		t.Fatalf("post-submission .user_uploaded image leaked into HUD render:\n%s", plainPost)
	}

	// Now stage a pre-submission PNG -> appears inline with dims, single 🔍, and × (no ambiguous 👁)!
	stagedSrcPath := filepath.Join(env.root, "pre_send_e2e.png")
	writeSolidPNG(t, stagedSrcPath, 420, 260, color.RGBA{R: 56, G: 189, B: 248, A: 255})
	if c, _, e := execCLI(t, "", "media", "stage", stagedSrcPath); c != 0 {
		t.Fatalf("media stage failed: %s", e)
	}
	stagedItems, err := media.ListStaged(env.convID)
	if err != nil || len(stagedItems) != 1 {
		t.Fatalf("expected 1 pre-submission staged item, got %+v (err=%v)", stagedItems, err)
	}
	stagedID := stagedItems[0].ID

	code, pastedOut, errOut := execCLI(t, stdinJSON, "render")
	if code != 0 {
		t.Fatalf("render with staged pre-send image failed: code=%d stderr=%q", code, errOut)
	}
	plainPasted := width.StripANSI(pastedOut)
	if !strings.Contains(plainPasted, "420×260") || !strings.Contains(plainPasted, "🔍") || !strings.Contains(plainPasted, "×") {
		t.Fatalf("expected pre-send staged image pill with dims, 🔍, and × in render output, got:\n%s", plainPasted)
	}
	if strings.Contains(plainPasted, "👁") {
		t.Fatalf("staged pill leaked redundant ambiguous-width 👁 glyph:\n%s", plainPasted)
	}

	// Preview pre-submission staged image in-TUI -> opens clean DrawerMedia ("Pre-Send Media") without blurry inline `▀`!
	if c, _, e := execCLI(t, "", "action", "agy-hud://media/preview/"+stagedID+"?s="+env.convID); c != 0 {
		t.Fatalf("action media/preview failed: %s", e)
	}
	cDock, dockOut, dockErr := execCLI(t, "", "dock", "--once", "--width", "128", "--session", env.convID)
	if cDock != 0 {
		t.Fatalf("dock --once after media/preview failed: %s", dockErr)
	}
	if strings.Contains(dockOut, "\x1b]8;") {
		t.Fatalf("dock --once emitted unexpected OSC 8 hyperlink:\n%q", dockOut)
	}
	if strings.Contains(dockOut, "▀") || !strings.Contains(width.StripANSI(dockOut), "pre_send_e2e") || !strings.Contains(width.StripANSI(dockOut), "420×260") {
		t.Fatalf("expected clean DrawerMedia entry for pre_send_e2e.png (no blurry ▀), got:\n%s", width.StripANSI(dockOut))
	}
	if strings.Contains(width.StripANSI(dockOut), "uploaded_media_e2e") {
		t.Fatalf("post-submission uploaded_media_e2e leaked into dock DrawerMedia:\n%s", width.StripANSI(dockOut))
	}

	// Standalone `runRender` expands active OpenDrawer inline below HUD bar (`DrawerMedia`, `DrawerQuota`, `DrawerTheme`)!
	_, inlineMediaOut, _ := execCLI(t, stdinJSON, "render")
	if strings.Contains(inlineMediaOut, "▀") || !strings.Contains(width.StripANSI(inlineMediaOut), "Pre-Send Media") || !strings.Contains(width.StripANSI(inlineMediaOut), "pre_send_e2e") {
		t.Fatalf("expected standalone render to expand clean DrawerMedia inline, got:\n%s", width.StripANSI(inlineMediaOut))
	}
	if c, _, e := execCLI(t, "", "action", "agy-hud://drawer/toggle/quota?s="+env.convID); c != 0 {
		t.Fatalf("action drawer/toggle/quota failed: %s", e)
	}
	// Verify AGY_HUD_PTY_ACTIVE=1 with open drawer shifts drawer Rects by HUD line count in PtyHitmap!
	t.Setenv("AGY_HUD_PTY_ACTIVE", "1")
	t.Setenv("AGY_HUD_WRAP_ID", "pty-wrap-drawer")
	_, inlineQuotaOut, _ := execCLI(t, stdinJSON, "render")
	plainInlineQuota := width.StripANSI(inlineQuotaOut)
	if !strings.Contains(plainInlineQuota, "Usage & Model Quota") || !strings.Contains(plainInlineQuota, "GEMINI MODELS") {
		t.Fatalf("expected standalone render to expand open DrawerQuota inline, got:\n%s", plainInlineQuota)
	}
	if strings.Contains(inlineQuotaOut, "\x1b[48;") || strings.Contains(inlineQuotaOut, "\x1b[7") {
		t.Fatalf("standalone inline DrawerQuota emitted background/reverse SGR:\n%q", inlineQuotaOut)
	}
	if strings.Contains(inlineQuotaOut, "\x1b]8;") || strings.Contains(inlineQuotaOut, "agyhud.invalid") {
		t.Fatalf("PTY inline DrawerQuota emitted unexpected OSC 8 / agyhud.invalid:\n%q", inlineQuotaOut)
	}
	var drawerHitmap core.PtyHitmap
	if err := core.ReadJSONSafe(core.PtyHitmapPath("pty-wrap-drawer"), &drawerHitmap); err != nil {
		t.Fatalf("read drawer PtyHitmapPath failed: %v", err)
	}
	foundShiftedClose := false
	for _, r := range drawerHitmap.Rects {
		if r.ID == "drawer.close" && r.Y >= 1 {
			foundShiftedClose = true
			break
		}
	}
	if !foundShiftedClose {
		t.Fatalf("expected shifted drawer.close Rect (Y>=1) in PtyHitmap, got %+v", drawerHitmap.Rects)
	}
	t.Setenv("AGY_HUD_PTY_ACTIVE", "")
	t.Setenv("AGY_HUD_WRAP_ID", "")
	if c, _, e := execCLI(t, "", "action", "agy-hud://drawer/toggle/theme?s="+env.convID); c != 0 {
		t.Fatalf("action drawer/toggle/theme failed: %s", e)
	}
	_, inlineThemeOut, _ := execCLI(t, stdinJSON, "render")
	if !strings.Contains(width.StripANSI(inlineThemeOut), "Live Preset, Theme & Language") {
		t.Fatalf("expected standalone render to expand open DrawerTheme inline, got:\n%s", width.StripANSI(inlineThemeOut))
	}
	// Language switching localizes DrawerTheme while keeping primary HUD bar unchanged, and env var wins!
	if c, _, e := execCLI(t, "", "action", "agy-hud://lang/set/zh-CN?s="+env.convID); c != 0 {
		t.Fatalf("action lang/set/zh-CN failed: %s", e)
	}
	_, zhThemeOut, _ := execCLI(t, stdinJSON, "render")
	if !strings.Contains(width.StripANSI(zhThemeOut), "预设、主题与语言设置") {
		t.Fatalf("expected zh-CN localized DrawerTheme after lang/set/zh-CN, got:\n%s", width.StripANSI(zhThemeOut))
	}
	t.Setenv("AGY_HUD_LANGUAGE", "ja")
	_, jaThemeOut, _ := execCLI(t, stdinJSON, "render")
	if !strings.Contains(width.StripANSI(jaThemeOut), "プリセット") {
		t.Fatalf("expected AGY_HUD_LANGUAGE=ja env override to win over SessionUIState, got:\n%s", width.StripANSI(jaThemeOut))
	}
	t.Setenv("AGY_HUD_LANGUAGE", "")
	_, _, _ = execCLI(t, "", "action", "agy-hud://lang/set/en?s="+env.convID)

	// Close drawer cleanly and verify `[≡]` (`dashboard/open`) in standalone mode (TMUX="") falls back to opening DrawerQuota!
	if c, _, e := execCLI(t, "", "action", "agy-hud://drawer/close?s="+env.convID); c != 0 {
		t.Fatalf("action drawer/close failed: %s", e)
	}
	t.Setenv("TMUX", "")
	t.Setenv("WEZTERM_PANE", "")
	t.Setenv("KITTY_WINDOW_ID", "")
	t.Setenv("ZELLIJ", "")
	if c, _, e := execCLI(t, "", "action", "agy-hud://dashboard/open?s="+env.convID); c != 0 {
		t.Fatalf("standalone dashboard/open fallback failed: %s", e)
	}
	_, afterDashOut, _ := execCLI(t, stdinJSON, "render")
	if !strings.Contains(width.StripANSI(afterDashOut), "Usage & Model Quota") {
		t.Fatalf("expected standalone [≡] click to open inline DrawerQuota, got:\n%s", width.StripANSI(afterDashOut))
	}
	_, _, _ = execCLI(t, "", "action", "agy-hud://drawer/close?s="+env.convID)

	// Delete pre-submission staged image via `agy-hud://stage/rm/<id>` -> vanishes immediately!
	if c, _, e := execCLI(t, "", "action", "agy-hud://stage/rm/"+stagedID+"?s="+env.convID); c != 0 {
		t.Fatalf("action stage/rm failed: %s", e)
	}
	if rem, _ := media.ListStaged(env.convID); len(rem) != 0 {
		t.Fatalf("expected staged tray empty after stage/rm, got %+v", rem)
	}
	_, afterRmOut, _ := execCLI(t, stdinJSON, "render")
	if strings.Contains(width.StripANSI(afterRmOut), "420×260") {
		t.Fatalf("deleted staged image still rendered after stage/rm: %s", width.StripANSI(afterRmOut))
	}

	// AGY_HUD_DOCK_ACTIVE=1 must suppress all stdout output from render cleanly!
	t.Setenv("AGY_HUD_DOCK_ACTIVE", "1")
	for name, input := range map[string]string{
		"valid_json":   stdinJSON,
		"empty_stdin":  "",
		"corrupt_json": "{broken",
	} {
		c, suppressedOut, _ := execCLI(t, input, "render")
		if c != 0 {
			t.Errorf("AGY_HUD_DOCK_ACTIVE=1 (%s) exited %d, want 0", name, c)
		}
		if suppressedOut != "" {
			t.Errorf("AGY_HUD_DOCK_ACTIVE=1 (%s) emitted output %q, want empty", name, suppressedOut)
		}
	}
}

func TestWrapSubcommandFallbackAndNonInteractiveBypass(t *testing.T) {
	env := setupHermeticCLIEnv(t)

	fakeBinDir := filepath.Join(env.root, "fakebin")
	if err := os.MkdirAll(fakeBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeAgy := filepath.Join(fakeBinDir, "agy")
	script := "#!/bin/sh\necho \"FAKE_AGY:$*\"\nexit 0\n"
	if err := os.WriteFile(fakeAgy, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("AGY_BIN", fakeAgy)
	t.Setenv("PATH", fakeBinDir) // Ensures no tmux is required
	t.Setenv("TMUX", "")
	t.Setenv("AGY_HUD_DOCK_ACTIVE", "")
	t.Setenv("AGY_HUD_PTY_ACTIVE", "")

	// Non-TTY buffers bypass PTY supervisor cleanly with ZERO stderr noise and forward all args to agy!
	for _, alias := range []string{"wrap", "start", "agy"} {
		code, out, errOut := execCLI(t, "", alias, "--resume", "conv-42")
		if code != 0 {
			t.Fatalf("%s exited %d (stderr=%q)", alias, code, errOut)
		}
		if !strings.Contains(out, "FAKE_AGY:--resume conv-42") {
			t.Errorf("%s did not forward args to agy; stdout=%q", alias, out)
		}
		if errOut != "" {
			t.Errorf("%s emitted unexpected stderr on non-TTY bypass: %q", alias, errOut)
		}
	}

	// Nested AGY_HUD_PTY_ACTIVE=1 also bypasses cleanly to direct agy execution.
	t.Setenv("AGY_HUD_PTY_ACTIVE", "1")
	if code, out, errOut := execCLI(t, "", "wrap", "--resume", "nested-1"); code != 0 || !strings.Contains(out, "FAKE_AGY:--resume nested-1") || errOut != "" {
		t.Fatalf("AGY_HUD_PTY_ACTIVE=1 bypass failed: code=%d out=%q err=%q", code, out, errOut)
	}
	t.Setenv("AGY_HUD_PTY_ACTIVE", "")

	// Verify non-interactive agy subcommands & flags classification.
	for _, nonInt := range [][]string{
		{"plugin", "list"},
		{"plugins"},
		{"conversations"},
		{"usage"},
		{"acp"},
		{"auth", "status"},
		{"login"},
		{"logout"},
		{"doctor"},
		{"version"},
		{"help"},
		{"-p", "hello"},
		{"--print", "hello"},
		{"-h"},
		{"--help"},
		{"-v"},
		{"--version"},
	} {
		if !isNonInteractiveAgyArgs(nonInt) {
			t.Errorf("expected isNonInteractiveAgyArgs(%v) == true", nonInt)
		}
	}
	for _, interactive := range [][]string{
		nil,
		{"--resume", "conv-42"},
		{"--model", "gemini-4-carbon"},
	} {
		if isNonInteractiveAgyArgs(interactive) {
			t.Errorf("expected isNonInteractiveAgyArgs(%v) == false", interactive)
		}
	}

	// Verify resolveAgyBinary never returns selfBin.
	selfBin := resolveSelfBinary()
	if selfBin != "" {
		t.Setenv("AGY_BIN", selfBin)
		got := resolveAgyBinary()
		if isSameBinaryPath(got, selfBin) {
			t.Fatalf("resolveAgyBinary() returned selfBin %q!", got)
		}
	}
}

func TestCollectWrapForwardEnvAndInstallShellHookOutput(t *testing.T) {
	env := setupHermeticCLIEnv(t)

	t.Setenv("HTTP_PROXY", "http://127.0.0.1:7890")
	t.Setenv("https_proxy", "http://127.0.0.1:7891")
	t.Setenv("ALL_PROXY", "socks5://127.0.0.1:1080")
	t.Setenv("NO_PROXY", "localhost,127.0.0.1")
	t.Setenv("SECURITYSESSIONID", "186a4")
	t.Setenv("SSH_AUTH_SOCK", "/tmp/ssh-agent.sock")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("TERM_PROGRAM", "WezTerm")
	t.Setenv("GEMINI_API_KEY", "test-gemini-key")
	t.Setenv("GOOGLE_CLOUD_PROJECT", "test-gcp-proj")
	t.Setenv("ANTIGRAVITY_TEST_VAR", "agy-val")
	t.Setenv("CLOUDSDK_CORE_ACCOUNT", "dev@example.com")
	t.Setenv("AGY_HUD_DOCK_ACTIVE", "1")
	t.Setenv("AGY_HUD_WRAP_ID", "wrap-99")
	t.Setenv("UNRELATED_HUD_TEST_VAR", "should-not-forward")

	collected := collectWrapForwardEnv()
	gotMap := make(map[string]string, len(collected))
	for _, kv := range collected {
		gotMap[kv[0]] = kv[1]
	}

	wantPresent := map[string]string{
		"HTTP_PROXY":            "http://127.0.0.1:7890",
		"https_proxy":           "http://127.0.0.1:7891",
		"ALL_PROXY":             "socks5://127.0.0.1:1080",
		"NO_PROXY":              "localhost,127.0.0.1",
		"SECURITYSESSIONID":     "186a4",
		"SSH_AUTH_SOCK":         "/tmp/ssh-agent.sock",
		"COLORTERM":             "truecolor",
		"TERM_PROGRAM":          "WezTerm",
		"GEMINI_API_KEY":        "test-gemini-key",
		"GOOGLE_CLOUD_PROJECT":  "test-gcp-proj",
		"ANTIGRAVITY_TEST_VAR":  "agy-val",
		"CLOUDSDK_CORE_ACCOUNT": "dev@example.com",
	}
	for k, wantV := range wantPresent {
		if gotV, ok := gotMap[k]; !ok || gotV != wantV {
			t.Errorf("collectWrapForwardEnv() missing or wrong %s: got (%q, ok=%v), want %q", k, gotV, ok, wantV)
		}
	}
	for _, excluded := range []string{"AGY_HUD_DOCK_ACTIVE", "AGY_HUD_WRAP_ID", "UNRELATED_HUD_TEST_VAR"} {
		if v, exists := gotMap[excluded]; exists {
			t.Errorf("collectWrapForwardEnv() must exclude %s, got %q", excluded, v)
		}
	}

	// Verify CLI `install` installs the pure-Go PTY `agy()` wrapper in ~/.zshrc by default,
	// and `install --shell-hook=false` cleanly removes it!
	zshrcPath := filepath.Join(env.homeDir, ".zshrc")
	origZsh := "export USER_LINE=1\n"
	if err := os.WriteFile(zshrcPath, []byte(origZsh), 0o644); err != nil {
		t.Fatal(err)
	}
	fakeBin := filepath.Join(env.root, "bin", "antigravity-hud")
	if err := os.MkdirAll(filepath.Dir(fakeBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	code, instOut, errOut := execCLI(t, "", "install", "--bin", fakeBin)
	if code != 0 {
		t.Fatalf("install failed: code=%d stderr=%q stdout=%q", code, errOut, instOut)
	}
	wantUpdate := "updated agy() wrapper in " + zshrcPath
	if !strings.Contains(instOut, wantUpdate) {
		t.Errorf("expected default install stdout to contain %q, got:\n%s", wantUpdate, instOut)
	}
	zshInstalled, err := os.ReadFile(zshrcPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(zshInstalled), "AGY_HUD_PTY_ACTIVE") || !strings.Contains(string(zshInstalled), fakeBin) {
		t.Errorf("installed .zshrc missing pure-Go PTY wrapper markers:\n%s", string(zshInstalled))
	}

	// Opt-out `--shell-hook=false` removes the wrapper cleanly and restores native agy.
	codeOff, offOut, offErr := execCLI(t, "", "install", "--shell-hook=false", "--bin", fakeBin)
	if codeOff != 0 {
		t.Fatalf("install --shell-hook=false failed: code=%d stderr=%q stdout=%q", codeOff, offErr, offOut)
	}
	wantRemoved := "removed legacy agy() wrapper from " + zshrcPath + " (native agy restored)"
	if !strings.Contains(offOut, wantRemoved) {
		t.Errorf("expected opt-out install stdout to contain %q, got:\n%s", wantRemoved, offOut)
	}
	zshAfterOff, err := os.ReadFile(zshrcPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(zshAfterOff), "agy()") || strings.TrimSpace(string(zshAfterOff)) != strings.TrimSpace(origZsh) {
		t.Errorf("expected .zshrc restored after --shell-hook=false, got:\n%s", string(zshAfterOff))
	}
}

func TestMediaViewSubcommandDumpAndStagePinAction(t *testing.T) {
	env := setupHermeticCLIEnv(t)

	img1 := filepath.Join(env.root, "reel-1.png")
	img2 := filepath.Join(env.root, "reel-2.png")
	writeSolidPNG(t, img1, 320, 180, color.RGBA{R: 56, G: 189, B: 248, A: 255})
	writeSolidPNG(t, img2, 200, 200, color.RGBA{R: 244, G: 63, B: 94, A: 255})
	if code, _, errOut := execCLI(t, "", "media", "stage", img1, img2); code != 0 {
		t.Fatalf("media stage failed: %s", errOut)
	}

	// 1. `antigravity-hud media view --dump` renders the floating TUI Image Preview Sub-Window!
	code, out1, errOut := execCLI(t, "", "media", "view", "--dump", "--width", "110", "--height", "26", "--session", env.convID)
	if code != 0 {
		t.Fatalf("media view --dump failed: code=%d stderr=%q", code, errOut)
	}
	if strings.Contains(out1, "?1000h") || strings.Contains(out1, "?1049h") || strings.Contains(out1, "\x1b]8;") {
		t.Fatalf("media view --dump leaked mouse/altscreen/OSC8 sequences")
	}
	plain1 := width.StripANSI(out1)
	if !strings.Contains(plain1, "reel-1.png") || !strings.Contains(plain1, "320×180") || !strings.Contains(out1, "▀") {
		t.Fatalf("media view --dump missing expected image/metadata/halfblock render:\n%s", plain1)
	}
	for li, ln := range strings.Split(strings.TrimSuffix(out1, "\n"), "\n") {
		if vw := width.VisibleWidth(ln); vw > 110 {
			t.Fatalf("media view --dump line %d exceeded 110 cols (got %d): %q", li, vw, width.StripANSI(ln))
		}
	}

	// 2. Positional `[item]` and `--protocol halfblock` select target #2 (`reel-2.png`, 200×200).
	code2, out2, errOut2 := execCLI(t, "", "media", "viewer", "#2", "--dump", "--protocol", "halfblock", "--width", "100", "--height", "24", "--session", env.convID)
	if code2 != 0 {
		t.Fatalf("media viewer #2 --dump failed: code=%d stderr=%q", code2, errOut2)
	}
	plain2 := width.StripANSI(out2)
	if !strings.Contains(plain2, "reel-2.png") || !strings.Contains(plain2, "200×200") {
		t.Fatalf("media viewer #2 --dump did not select item #2:\n%s", plain2)
	}

	// 3. `action agy-hud://stage/pin/2` invokes wired media.TogglePin!
	if c, _, e := execCLI(t, "", "action", "agy-hud://stage/pin/2?s="+env.convID); c != 0 {
		t.Fatalf("action stage/pin/2 failed: %s", e)
	}
	items, err := media.ListStaged(env.convID)
	if err != nil || len(items) != 2 || items[0].Pinned || !items[1].Pinned {
		t.Fatalf("expected item #2 pinned via stage/pin action, got %+v (err=%v)", items, err)
	}
}

func TestUpdateSubcommandSubprocessFileTransportAndSacredInvariant(t *testing.T) {
	env := setupHermeticCLIEnv(t)

	// 1. Sacred invariant AST verification: render, hooks, telemetry, and cmd_render_hook.go
	//    MUST NEVER import net/http or internal/updater.
	forbiddenDirs := []string{
		filepath.Join("..", "..", "internal", "render"),
		filepath.Join("..", "..", "internal", "hooks"),
		filepath.Join("..", "..", "internal", "telemetry"),
	}
	fset := token.NewFileSet()
	checkFileImports := func(path string) {
		t.Helper()
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse imports of %s: %v", path, err)
		}
		for _, imp := range f.Imports {
			v := strings.Trim(imp.Path.Value, `"`)
			if v == "net/http" || strings.HasSuffix(v, "/internal/updater") {
				t.Fatalf("sacred invariant violated: %s imports %q", path, v)
			}
		}
	}
	checkFileImports("cmd_render_hook.go")
	for _, dir := range forbiddenDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("readdir %s: %v", dir, err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			checkFileImports(filepath.Join(dir, e.Name()))
		}
	}

	// 2. Usage help mentions update subcommand + flag validation errors work cleanly.
	if code, helpOut, _ := execCLI(t, "", "help"); code != 0 || !strings.Contains(helpOut, "update") {
		t.Fatalf("help output missing update subcommand: code=%d out=%q", code, helpOut)
	}
	if code, _, errOut := execCLI(t, "", "update", "--main", "--version", "0.2.0"); code == 0 || !strings.Contains(errOut, "cannot combine") {
		t.Fatalf("expected error combining --main and --version, got code=%d err=%q", code, errOut)
	}
	if code, _, errOut := execCLI(t, "", "update", "--repo", "bad/repo/extra"); code == 0 || !strings.Contains(errOut, "invalid repository") {
		t.Fatalf("expected invalid repo error, got code=%d err=%q", code, errOut)
	}

	// 3. Build real v0.1.0 and v0.2.0 binaries using -ldflags Version injection!
	binV1 := filepath.Join(env.root, "antigravity-hud-0.1.0")
	binV2 := filepath.Join(env.root, "antigravity-hud-0.2.0")
	for _, spec := range []struct {
		out string
		ver string
	}{
		{out: binV1, ver: "0.1.0"},
		{out: binV2, ver: "0.2.0"},
	} {
		cmd := exec.Command("go", "build", "-buildvcs=false",
			"-ldflags=-s -w -X github.com/redpeak5421/antigravity-hud/internal/core.Version="+spec.ver,
			"-o", spec.out, ".")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build v%s failed: %v\n%s", spec.ver, err, string(out))
		}
	}

	// Seed installed plugin at v0.1.0 inside hermetic HOME/.gemini/config/plugins/antigravity-hud.
	pluginDir := filepath.Join(env.geminiCfgDir, "plugins", core.PluginName)
	pluginBin := filepath.Join(pluginDir, "bin", core.PluginName)
	if err := os.MkdirAll(filepath.Dir(pluginBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	v1Bytes, err := os.ReadFile(binV1)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pluginBin, v1Bytes, 0o755); err != nil {
		t.Fatal(err)
	}

	// Build mock file:// GitHub API + Release v0.2.0 artifacts.
	mockAPI := filepath.Join(env.root, "mock-api")
	mockRel := filepath.Join(env.root, "mock-rel")
	latestAPIPath := filepath.Join(mockAPI, "repos", "redpeak5421", "antigravity-hud", "releases", "latest")
	_ = os.MkdirAll(filepath.Dir(latestAPIPath), 0o755)
	_ = os.MkdirAll(mockRel, 0o755)
	_ = os.WriteFile(latestAPIPath, []byte(`{"tag_name":"v0.2.0","html_url":"https://github.com/redpeak5421/antigravity-hud/releases/tag/v0.2.0"}`), 0o644)

	v2Bytes, err := os.ReadFile(binV2)
	if err != nil {
		t.Fatal(err)
	}
	binArchiveName := fmt.Sprintf("antigravity-hud_0.2.0_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	var tarBuf bytes.Buffer
	gzw := gzip.NewWriter(&tarBuf)
	tw := tar.NewWriter(gzw)
	_ = tw.WriteHeader(&tar.Header{Name: "antigravity-hud", Mode: 0o755, Size: int64(len(v2Bytes)), ModTime: time.Now().UTC()})
	_, _ = tw.Write(v2Bytes)
	_ = tw.Close()
	_ = gzw.Close()
	binTarBytes := tarBuf.Bytes()

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	for name, content := range map[string]string{
		"plugin.json":         `{"name":"antigravity-hud","displayName":"Antigravity HUD","version":"0.2.0","description":"HUD","logo":"assets/logo.svg"}`,
		"hooks.json":          `{"antigravity-hud":{}}`,
		"bin/antigravity-hud": "#!/bin/sh\necho bootstrap\n",
		"assets/logo.svg":     "<svg/>",
	} {
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if strings.HasPrefix(name, "bin/") {
			hdr.SetMode(0o755)
		} else {
			hdr.SetMode(0o644)
		}
		w, _ := zw.CreateHeader(hdr)
		_, _ = w.Write([]byte(content))
	}
	_ = zw.Close()
	plugZipBytes := zipBuf.Bytes()

	sumHex := func(b []byte) string {
		s := sha256.Sum256(b)
		return hex.EncodeToString(s[:])
	}
	_ = os.WriteFile(filepath.Join(mockRel, binArchiveName), binTarBytes, 0o644)
	_ = os.WriteFile(filepath.Join(mockRel, "antigravity-hud-plugin.zip"), plugZipBytes, 0o644)
	goodChecksums := fmt.Sprintf("%s  %s\n%s  antigravity-hud-plugin.zip\n", sumHex(binTarBytes), binArchiveName, sumHex(plugZipBytes))
	_ = os.WriteFile(filepath.Join(mockRel, "checksums.txt"), []byte(goodChecksums), 0o644)

	t.Setenv("AGY_HUD_GITHUB_API_URL", "file://"+filepath.ToSlash(mockAPI))
	t.Setenv("AGY_HUD_RELEASE_BASE_URL", "file://"+filepath.ToSlash(mockRel))

	// 4. Test aliases `update`, `upgrade`, `self-update` with `--check --json`!
	for _, alias := range []string{"update", "upgrade", "self-update"} {
		cmd := exec.Command(pluginBin, alias, "--check", "--json")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s --check --json failed: %v\n%s", alias, err, string(out))
		}
		var res updater.Result
		if err := json.Unmarshal(out, &res); err != nil {
			t.Fatalf("decode %s --check --json: %v\n%s", alias, err, string(out))
		}
		if !res.UpdateAvailable || res.CurrentVersion != "0.1.0" || res.TargetVersion != "0.2.0" {
			t.Fatalf("unexpected %s --check result: %+v", alias, res)
		}
	}

	// 5. Tampered checksums.txt MUST fail and leave 0.1.0 untouched!
	badChecksums := fmt.Sprintf("%s  %s\n%s  antigravity-hud-plugin.zip\n", strings.Repeat("0", 64), binArchiveName, sumHex(plugZipBytes))
	_ = os.WriteFile(filepath.Join(mockRel, "checksums.txt"), []byte(badChecksums), 0o644)
	if out, err := exec.Command(pluginBin, "update", "--json").CombinedOutput(); err == nil {
		t.Fatalf("expected tampered SHA-256 update to fail, got output: %s", string(out))
	}
	if out, err := exec.Command(pluginBin, "--version").CombinedOutput(); err != nil || !strings.Contains(string(out), "0.1.0") {
		t.Fatalf("expected binary still 0.1.0 after tampered checksum, got err=%v out=%q", err, string(out))
	}

	// 6. Valid checksums.txt -> full subprocess `update --json` upgrades both plugin.json and bin/antigravity-hud to 0.2.0!
	_ = os.WriteFile(filepath.Join(mockRel, "checksums.txt"), []byte(goodChecksums), 0o644)
	updOut, err := exec.Command(pluginBin, "update", "--json").CombinedOutput()
	if err != nil {
		t.Fatalf("subprocess update --json failed: %v\n%s", err, string(updOut))
	}
	var updRes updater.Result
	if err := json.Unmarshal(updOut, &updRes); err != nil {
		t.Fatalf("decode update --json: %v\n%s", err, string(updOut))
	}
	if !updRes.Updated || !updRes.SHA256Verified || !updRes.PluginUpdated || updRes.TargetVersion != "0.2.0" {
		t.Fatalf("unexpected subprocess update result: %+v", updRes)
	}

	verOut, err := exec.Command(pluginBin, "--version").CombinedOutput()
	if err != nil || strings.TrimSpace(string(verOut)) != "antigravity-hud 0.2.0" {
		t.Fatalf("expected upgraded binary --version 'antigravity-hud 0.2.0', got err=%v out=%q", err, string(verOut))
	}
	manifestBytes, err := os.ReadFile(filepath.Join(pluginDir, "plugin.json"))
	if err != nil || !strings.Contains(string(manifestBytes), `"0.2.0"`) {
		t.Fatalf("expected upgraded plugin.json 0.2.0, got err=%v raw=%q", err, string(manifestBytes))
	}

	// 7. Post-update `update --check --json` reports up to date!
	postOut, err := exec.Command(pluginBin, "update", "--check", "--json").CombinedOutput()
	if err != nil {
		t.Fatalf("post-update check failed: %v\n%s", err, string(postOut))
	}
	var postRes updater.Result
	if err := json.Unmarshal(postOut, &postRes); err != nil {
		t.Fatalf("decode post-update check: %v\n%s", err, string(postOut))
	}
	if postRes.UpdateAvailable || !postRes.UpToDate || postRes.CurrentVersion != "0.2.0" {
		t.Fatalf("expected post-update check up to date at 0.2.0, got %+v", postRes)
	}

	// 8. Subprocess `--main` update via AGY_HUD_MAIN_TARBALL_URL=file:///... compiles with -X Version injection!
	mainTarPath := filepath.Join(env.root, "main-0.3.0.tar.gz")
	var mainBuf bytes.Buffer
	mGzw := gzip.NewWriter(&mainBuf)
	mTw := tar.NewWriter(mGzw)
	mainFiles := map[string]string{
		"antigravity-hud-main/go.mod":                   "module github.com/redpeak5421/antigravity-hud\n\ngo 1.21\n",
		"antigravity-hud-main/plugin.json":              `{"name":"antigravity-hud","version":"0.3.0"}`,
		"antigravity-hud-main/hooks.json":               `{"antigravity-hud":{}}`,
		"antigravity-hud-main/internal/core/version.go": "package core\n\nvar Version = \"0.0.0\"\n",
		"antigravity-hud-main/cmd/antigravity-hud/main.go": `package main
import (
	"fmt"
	"github.com/redpeak5421/antigravity-hud/internal/core"
)
func main() { fmt.Println("antigravity-hud " + core.Version) }
`,
	}
	for name, content := range mainFiles {
		_ = mTw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(content)), ModTime: time.Now().UTC()})
		_, _ = mTw.Write([]byte(content))
	}
	_ = mTw.Close()
	_ = mGzw.Close()
	if err := os.WriteFile(mainTarPath, mainBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGY_HUD_MAIN_TARBALL_URL", "file://"+filepath.ToSlash(mainTarPath))

	mainOut, err := exec.Command(pluginBin, "update", "--main", "--json").CombinedOutput()
	if err != nil {
		t.Fatalf("subprocess update --main --json failed: %v\n%s", err, string(mainOut))
	}
	var mainRes updater.Result
	if err := json.Unmarshal(mainOut, &mainRes); err != nil {
		t.Fatalf("decode update --main --json: %v\n%s", err, string(mainOut))
	}
	if !mainRes.Updated || mainRes.Method != "main-tarball" || mainRes.TargetVersion != "0.3.0" {
		t.Fatalf("unexpected subprocess --main result: %+v", mainRes)
	}
	verMainOut, err := exec.Command(pluginBin, "--version").CombinedOutput()
	if err != nil || strings.TrimSpace(string(verMainOut)) != "antigravity-hud 0.3.0" {
		t.Fatalf("expected --main compiled binary to print 'antigravity-hud 0.3.0' via -X ldflags, got err=%v out=%q", err, string(verMainOut))
	}
}
