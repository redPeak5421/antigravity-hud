package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/dashboard"
	"github.com/redpeak5421/antigravity-hud/internal/imgviewer"
	"github.com/redpeak5421/antigravity-hud/internal/media"
	"github.com/redpeak5421/antigravity-hud/internal/render"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

func runMedia(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	sessionOverride, jsonOut, rest := extractSharedFlags(args)
	convID := resolveActiveSessionID(sessionOverride)

	// When run interactively on a real TTY with zero arguments, open Dashboard Tab 3 (Media [×] Manager)!
	if len(rest) == 0 {
		if !jsonOut && isInteractiveTTY(stdin, stdout) {
			return runDashboard(ctx, []string{"--tab", "3", "--session", convID}, stdin, stdout, stderr)
		}
		return mediaStatusCmd(convID, jsonOut, stdout, stderr)
	}

	sub := strings.ToLower(strings.TrimSpace(rest[0]))
	subArgs := rest[1:]

	switch sub {
	case "status", "summary":
		return mediaStatusCmd(convID, jsonOut, stdout, stderr)

	case "ls", "list", "staged":
		return mediaListStagedCmd(convID, jsonOut, stdout, stderr)

	case "clip", "clipboard":
		return mediaClipboardCmd(jsonOut, stdout, stderr)

	case "clear-clip", "clear-clipboard":
		if err := media.ClearClipboardImage(); err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud media clear-clip: %v\n", err)
			return 1
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(map[string]any{"cleared": true})
		} else {
			_, _ = fmt.Fprintln(stdout, "Cleared clipboard image data (plain text preserved).")
		}
		return 0

	case "compress", "optimize", "opt":
		return mediaOptimizeCmd(subArgs, jsonOut, stdout, stderr)

	case "screenshots", "shots":
		return mediaScreenshotsCmd(convID, subArgs, jsonOut, stdout, stderr)

	case "stage", "add":
		return mediaStageCmd(convID, subArgs, jsonOut, stdout, stderr)

	case "stage-clipboard", "stage-clip":
		return mediaStageCmd(convID, []string{"clip"}, jsonOut, stdout, stderr)

	case "rm", "remove", "del", "delete":
		return mediaRemoveCmd(convID, subArgs, jsonOut, stdout, stderr)

	case "clear", "clean":
		if err := media.ClearStaged(convID); err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud media clear: %v\n", err)
			return 1
		}
		rem, _ := media.ListStaged(convID)
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(map[string]any{"cleared": true, "remaining_pinned": len(rem)})
		} else {
			_, _ = fmt.Fprintf(stdout, "Cleared unpinned staged attachments (%d pinned remaining).\n", len(rem))
		}
		return 0

	case "pin", "unpin":
		if len(subArgs) == 0 {
			_, _ = fmt.Fprintln(stderr, "usage: antigravity-hud media pin <id|#n>")
			return 1
		}
		item, err := media.TogglePin(convID, subArgs[0])
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud media pin: %v\n", err)
			return 1
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(item)
		} else {
			state := "unpinned"
			if item.Pinned {
				state = "pinned"
			}
			_, _ = fmt.Fprintf(stdout, "Attachment #%d %s (%s) is now %s.\n", item.Index, item.Name, item.ID, state)
		}
		return 0

	case "preview":
		return mediaPreviewCmd(convID, subArgs, stdout, stderr)

	case "view", "viewer", "open":
		return mediaViewCmd(ctx, convID, subArgs, stdin, stdout, stderr)

	case "session", "history", "brain":
		items, err := media.ListSessionMedia(convID)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud media session: %v\n", err)
			return 1
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(items)
			return 0
		}
		if len(items) == 0 {
			_, _ = fmt.Fprintf(stdout, "No session/brain media found for conversation %s.\n", convID)
			return 0
		}
		_, _ = fmt.Fprintf(stdout, "Session & Brain Media (%d items — %s):\n", len(items), convID)
		for i, it := range items {
			dims := ""
			if it.Width > 0 && it.Height > 0 {
				dims = fmt.Sprintf(" %dx%d", it.Width, it.Height)
			}
			_, _ = fmt.Fprintf(stdout, "  %2d. [%s] %-24s %-10s%s %s (~%d tok)\n",
				i+1, it.ID, it.Name, it.Source, dims, render.FormatBytes(it.Bytes), it.EstTokens)
		}
		return 0

	case "prune":
		if len(subArgs) == 0 {
			_, _ = fmt.Fprintln(stderr, "usage: antigravity-hud media prune <id-or-uri>")
			return 1
		}
		if err := media.DeleteSessionMedia(convID, subArgs[0]); err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud media prune: %v\n", err)
			return 1
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(map[string]any{"pruned": subArgs[0]})
		} else {
			_, _ = fmt.Fprintf(stdout, "Pruned session media %s.\n", subArgs[0])
		}
		return 0

	case "refresh-cache":
		return mediaRefreshCacheCmd(convID, subArgs, jsonOut, stdout)

	case "ui", "dashboard":
		return runDashboard(ctx, []string{"--tab", "3", "--session", convID}, stdin, stdout, stderr)

	default:
		_, _ = fmt.Fprintf(stderr, "antigravity-hud media: unknown subcommand %q (want status|ls|clip|clear-clip|optimize|screenshots|stage|rm|clear|pin|preview|view|session|prune)\n", sub)
		return 1
	}
}

func mediaStatusCmd(convID string, jsonOut bool, stdout, stderr io.Writer) int {
	_ = stderr
	clip, _ := media.ProbeClipboard(false)
	staged, _ := media.ListStaged(convID)
	shots, _ := media.DetectRecentScreenshots(media.DefaultScreenshotWindow, convID)

	if jsonOut {
		_ = json.NewEncoder(stdout).Encode(map[string]any{
			"conversation_id":    convID,
			"clipboard":          clip,
			"staged":             staged,
			"recent_screenshots": shots,
		})
		return 0
	}

	_, _ = fmt.Fprintf(stdout, "Media Status (session: %s)\n", convID)
	if clip != nil && clip.HasImage {
		_, _ = fmt.Fprintf(stdout, "  Clipboard:   %s %dx%d · %s (~%d tok)\n",
			clip.Mime, clip.Width, clip.Height, render.FormatBytes(clip.Bytes), clip.EstTokens)
	} else {
		_, _ = fmt.Fprintln(stdout, "  Clipboard:   no image")
	}

	if len(staged) == 0 {
		_, _ = fmt.Fprintln(stdout, "  Staged Tray: empty")
	} else {
		_, _ = fmt.Fprintf(stdout, "  Staged Tray: %d attachment(s)\n", len(staged))
		for _, it := range staged {
			pin := ""
			if it.Pinned {
				pin = " [pinned]"
			}
			_, _ = fmt.Fprintf(stdout, "    #%d [%s] %s (%dx%d · %s · ~%d tok)%s\n",
				it.Index, it.ID, it.Name, it.Width, it.Height, render.FormatBytes(it.Bytes), it.EstTokens, pin)
		}
	}

	if len(shots) == 0 {
		_, _ = fmt.Fprintln(stdout, "  Screenshots: none in last 90s")
	} else {
		_, _ = fmt.Fprintf(stdout, "  Screenshots: %d recent (latest: %s)\n", len(shots), shots[0].Path)
	}
	return 0
}

func mediaListStagedCmd(convID string, jsonOut bool, stdout, stderr io.Writer) int {
	items, err := media.ListStaged(convID)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud media list: %v\n", err)
		return 1
	}
	if jsonOut {
		_ = json.NewEncoder(stdout).Encode(items)
		return 0
	}
	if len(items) == 0 {
		_, _ = fmt.Fprintln(stdout, "No staged attachments in HUD tray.")
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "Staged Attachments (%d — session %s):\n", len(items), convID)
	for _, it := range items {
		pin := ""
		if it.Pinned {
			pin = " 📌"
		}
		dims := ""
		if it.Width > 0 && it.Height > 0 {
			dims = fmt.Sprintf("%dx%d · ", it.Width, it.Height)
		}
		_, _ = fmt.Fprintf(stdout, "  #%d [%s] %s (%s%s · ~%d tok)%s  [× rm %d]\n",
			it.Index, it.ID, it.Name, dims, render.FormatBytes(it.Bytes), it.EstTokens, pin, it.Index)
	}
	return 0
}

func mediaClipboardCmd(jsonOut bool, stdout, stderr io.Writer) int {
	clip, err := media.ProbeClipboard(true)
	if err != nil && clip == nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud media clipboard: %v\n", err)
		return 1
	}
	if jsonOut {
		_ = json.NewEncoder(stdout).Encode(clip)
		return 0
	}
	if clip == nil || !clip.HasImage {
		txtNote := ""
		if clip != nil && clip.HasText {
			txtNote = " (plain text present)"
		}
		_, _ = fmt.Fprintf(stdout, "Clipboard: no image%s\n", txtNote)
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "Clipboard Image: %s (%s) %dx%d · %s · ~%d tokens\n",
		clip.Name, clip.Mime, clip.Width, clip.Height, render.FormatBytes(clip.Bytes), clip.EstTokens)
	return 0
}

func mediaOptimizeCmd(args []string, jsonOut bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("media optimize", flag.ContinueOnError)
	fs.SetOutput(stderr)
	maxEdge := fs.Int("max-edge", media.DefaultMaxImageEdge, "Maximum pixel dimension")
	outPath := fs.String("out", "", "Optional output file path when optimizing a file")
	posArgs, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 1
	}

	// File mode when positional file path is given (unless "clip" / "clipboard").
	if len(posArgs) > 0 && posArgs[0] != "clip" && posArgs[0] != "clipboard" {
		dst := *outPath
		if dst == "" && len(posArgs) > 1 {
			dst = posArgs[1]
		}
		res, oerr := media.OptimizeImageFile(posArgs[0], dst, *maxEdge)
		if oerr != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud media optimize: %v\n", oerr)
			return 1
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(res)
		} else {
			_, _ = fmt.Fprintf(stdout, "Optimized %s: %dx%d (%s) -> %dx%d (%s, saved %.1f%%, ~%d tok)\n",
				filepath.Base(res.Path), res.OrigWidth, res.OrigHeight, render.FormatBytes(res.OrigBytes),
				res.Width, res.Height, render.FormatBytes(res.Bytes), res.SavedPct, res.EstTokens)
		}
		return 0
	}

	before, _ := media.ProbeClipboard(true)
	after, err := media.OptimizeClipboardImage(*maxEdge)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud media optimize: %v\n", err)
		return 1
	}
	if jsonOut {
		_ = json.NewEncoder(stdout).Encode(after)
		return 0
	}
	if before != nil && before.HasImage && before.Bytes > 0 {
		savedPct := 0.0
		if after.Bytes < before.Bytes {
			savedPct = float64(before.Bytes-after.Bytes) * 100.0 / float64(before.Bytes)
		}
		_, _ = fmt.Fprintf(stdout, "Optimized clipboard image: %dx%d (%s) -> %dx%d (%s, saved %.1f%%, ~%d tok)\n",
			before.Width, before.Height, render.FormatBytes(before.Bytes),
			after.Width, after.Height, render.FormatBytes(after.Bytes), savedPct, after.EstTokens)
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "Optimized clipboard image: %dx%d (%s, ~%d tok)\n",
		after.Width, after.Height, render.FormatBytes(after.Bytes), after.EstTokens)
	return 0
}

func mediaScreenshotsCmd(convID string, args []string, jsonOut bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("media screenshots", flag.ContinueOnError)
	fs.SetOutput(stderr)
	within := fs.Duration("within", media.DefaultScreenshotWindow, "Lookback duration (e.g. 90s, 5m)")
	if _, err := parseInterspersedFlags(fs, args); err != nil {
		return 1
	}

	shots, err := media.DetectRecentScreenshots(*within, convID)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud media screenshots: %v\n", err)
		return 1
	}
	if jsonOut {
		_ = json.NewEncoder(stdout).Encode(shots)
		return 0
	}
	if len(shots) == 0 {
		_, _ = fmt.Fprintf(stdout, "No unstaged screenshots detected within %s.\n", within.String())
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "Recent Screenshots (%d):\n", len(shots))
	for i, s := range shots {
		_, _ = fmt.Fprintf(stdout, "  %d. %s (%dx%d · %s · ~%d tok)\n     %s\n",
			i+1, s.Name, s.Width, s.Height, render.FormatBytes(s.Bytes), s.EstTokens, s.Path)
	}
	return 0
}

func mediaStageCmd(convID string, args []string, jsonOut bool, stdout, stderr io.Writer) int {
	targets := args
	if len(targets) == 0 {
		targets = []string{"latest"}
	}

	var staged []*core.StagedMediaItem
	for _, rawTarget := range targets {
		t := strings.TrimSpace(rawTarget)
		lower := strings.ToLower(t)
		var (
			item *core.StagedMediaItem
			err  error
		)
		switch lower {
		case "clip", "clipboard":
			item, err = media.StageClipboard(convID)
		case "latest", "screenshot", "shot":
			shot, serr := media.LatestRecentScreenshot(media.DefaultScreenshotWindow, convID)
			if serr != nil {
				err = serr
			} else if shot == nil {
				err = fmt.Errorf("no recent screenshot found within %s", media.DefaultScreenshotWindow)
			} else {
				item, err = media.StageFile(convID, shot.Path, "screenshot")
			}
		default:
			item, err = media.StageFile(convID, t, "file")
		}
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud media stage %q: %v\n", t, err)
			return 1
		}
		staged = append(staged, item)
	}

	if jsonOut {
		if len(staged) == 1 {
			_ = json.NewEncoder(stdout).Encode(staged[0])
		} else {
			_ = json.NewEncoder(stdout).Encode(staged)
		}
		return 0
	}

	for _, it := range staged {
		dims := ""
		if it.Width > 0 && it.Height > 0 {
			dims = fmt.Sprintf("%dx%d · ", it.Width, it.Height)
		}
		_, _ = fmt.Fprintf(stdout, "Staged #%d [%s] %s (%s%s · ~%d tok)\n",
			it.Index, it.ID, it.Name, dims, render.FormatBytes(it.Bytes), it.EstTokens)
	}
	return 0
}

func mediaRemoveCmd(convID string, args []string, jsonOut bool, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "usage: antigravity-hud media rm <id|#n>")
		return 1
	}
	for _, target := range args {
		if err := media.RemoveStaged(convID, target); err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud media rm %q: %v\n", target, err)
			return 1
		}
	}
	rem, _ := media.ListStaged(convID)
	if jsonOut {
		_ = json.NewEncoder(stdout).Encode(map[string]any{
			"removed":   args,
			"remaining": rem,
		})
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "Removed %s [×] (%d staged attachment(s) remaining; prompt draft untouched).\n",
		strings.Join(args, ", "), len(rem))
	return 0
}

func mediaPreviewCmd(convID string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("media preview", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cols := fs.Int("cols", 40, "Preview width in terminal columns")
	rows := fs.Int("rows", 14, "Preview height in terminal rows")
	mode := fs.String("mode", "auto", "Preview protocol: auto|halfblock|kitty|iterm2")
	posArgs, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 1
	}

	target := ""
	if len(posArgs) > 0 {
		target = strings.TrimSpace(posArgs[0])
	}

	// 1. Explicit clipboard preview
	if strings.EqualFold(target, "clip") || strings.EqualFold(target, "clipboard") {
		raw, _, cerr := media.ReadClipboardImageBytes()
		if cerr != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud media preview: %v\n", cerr)
			return 1
		}
		rendered, rerr := media.RenderImageBytesPreview(raw, *cols, *rows, *mode)
		if rerr != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud media preview: %v\n", rerr)
			return 1
		}
		_, _ = fmt.Fprintln(stdout, rendered)
		return 0
	}

	// 2. Default target when omitted: staged #1 -> clipboard -> error
	if target == "" {
		if items, _ := media.ListStaged(convID); len(items) > 0 {
			rendered, rerr := media.RenderImagePreview(items[0].Path, *cols, *rows, *mode)
			if rerr != nil {
				_, _ = fmt.Fprintf(stderr, "antigravity-hud media preview: %v\n", rerr)
				return 1
			}
			_, _ = fmt.Fprintln(stdout, rendered)
			return 0
		}
		if raw, _, cerr := media.ReadClipboardImageBytes(); cerr == nil && len(raw) > 0 {
			rendered, rerr := media.RenderImageBytesPreview(raw, *cols, *rows, *mode)
			if rerr == nil {
				_, _ = fmt.Fprintln(stdout, rendered)
				return 0
			}
		}
		_, _ = fmt.Fprintln(stderr, "antigravity-hud media preview: no staged or clipboard image to preview")
		return 1
	}

	// 3. Check if target resolves to a staged attachment (#1, 1, img-..., or staged name)
	if resolvedPath := resolveStagedTargetPath(convID, target); resolvedPath != "" {
		rendered, rerr := media.RenderImagePreview(resolvedPath, *cols, *rows, *mode)
		if rerr != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud media preview: %v\n", rerr)
			return 1
		}
		_, _ = fmt.Fprintln(stdout, rendered)
		return 0
	}

	// 4. Direct file path preview
	cleanPath := filepath.Clean(core.ExpandHome(target))
	rendered, rerr := media.RenderImagePreview(cleanPath, *cols, *rows, *mode)
	if rerr != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud media preview %q: %v\n", target, rerr)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, rendered)
	return 0
}

func mediaViewCmd(ctx context.Context, convID string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("media view", flag.ContinueOnError)
	fs.SetOutput(stderr)
	sessionFlag := fs.String("session", "", "Conversation or session ID")
	itemFlag := fs.String("item", "", "Initial staged image ID, #index, filename, or clipboard")
	protocol := fs.String("protocol", "auto", "Preview graphics protocol: auto|kitty|iterm2|halfblock")
	dump := fs.Bool("dump", false, "Render one deterministic frame without TTY")
	w := fs.Int("width", 0, "Viewport width in columns")
	h := fs.Int("height", 0, "Viewport height in rows")
	posArgs, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 1
	}

	sessionID := convID
	if s := strings.TrimSpace(*sessionFlag); s != "" {
		sessionID = resolveActiveSessionID(s)
	}
	targetID := strings.TrimSpace(*itemFlag)
	if targetID == "" && len(posArgs) > 0 {
		targetID = strings.TrimSpace(posArgs[0])
	}

	deps := buildActionDeps(stdout)
	deps.DisableSIGWINCH = true
	deps.PreviewClipboard = nil

	if err := imgviewer.Run(ctx, imgviewer.Options{
		SessionID:       sessionID,
		InitialTargetID: targetID,
		Protocol:        *protocol,
		Dump:            *dump,
		Width:           *w,
		Height:          *h,
		ActionDeps:      deps,
		In:              stdin,
		Out:             stdout,
	}); err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud media view: %v\n", err)
		return 1
	}
	return 0
}

func resolveStagedTargetPath(convID, q string) string {
	items, err := media.ListStaged(convID)
	if err != nil || len(items) == 0 {
		return ""
	}
	for _, it := range items {
		if it.ID == q {
			return it.Path
		}
	}
	numStr := strings.TrimPrefix(q, "#")
	if n, err := strconv.Atoi(numStr); err == nil && n >= 1 {
		for _, it := range items {
			if it.Index == n {
				return it.Path
			}
		}
		if n <= len(items) {
			return items[n-1].Path
		}
	}
	// Only match by basename if q is not an existing path on disk.
	if _, err := os.Stat(core.ExpandHome(q)); err != nil {
		for _, it := range items {
			if it.Name == q {
				return it.Path
			}
		}
	}
	return ""
}

func mediaRefreshCacheCmd(convID string, args []string, jsonOut bool, stdout io.Writer) int {
	fs := flag.NewFlagSet("media refresh-cache", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	bg := fs.Bool("bg", false, "Silent detached background refresh")
	force := fs.Bool("force", false, "Force OS clipboard re-probe")
	_, _ = parseInterspersedFlags(fs, args)

	_ = os.MkdirAll(core.CacheDir(), 0o700)
	_ = os.WriteFile(bgRefreshLockPath(), []byte(strconv.FormatInt(time.Now().Unix(), 10)), 0o600)

	clip, _ := media.ProbeClipboard(*force)
	shots, _ := media.DetectRecentScreenshots(media.DefaultScreenshotWindow, convID)

	if *bg {
		return 0
	}
	if jsonOut {
		_ = json.NewEncoder(stdout).Encode(map[string]any{
			"clipboard":          clip,
			"recent_screenshots": len(shots),
		})
		return 0
	}
	hasImg := clip != nil && clip.HasImage
	_, _ = fmt.Fprintf(stdout, "Refreshed media cache (clipboard_image=%v, recent_screenshots=%d).\n", hasImg, len(shots))
	return 0
}

func isInteractiveTTY(stdin io.Reader, stdout io.Writer) bool {
	inFile, okIn := stdin.(*os.File)
	outFile, okOut := stdout.(*os.File)
	if !okIn || !okOut {
		return false
	}
	return term.IsTerminal(int(inFile.Fd())) && term.IsTerminal(int(outFile.Fd()))
}

// Force compile-time reference to dashboard package import when needed.
var _ = dashboard.TabGitMedia
