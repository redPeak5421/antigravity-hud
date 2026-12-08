package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/redpeak5421/antigravity-hud/internal/updater"
)

func runUpdate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(stderr)
	checkOnly := fs.Bool("check", false, "Check for updates without installing")
	version := fs.String("version", "", "Install or check a specific release version (e.g. 0.2.0 or v0.2.0)")
	fromMain := fs.Bool("main", false, "Update directly from the repository main branch")
	force := fs.Bool("force", false, "Reinstall even when up to date (or allow downgrades / git checkout replacement)")
	repo := fs.String("repo", "", "Override GitHub repository (owner/repo; default redpeak5421/antigravity-hud or $AGY_HUD_REPO)")
	jsonOut := fs.Bool("json", false, "Output structured JSON report")

	posArgs, err := parseInterspersedFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}
	if len(posArgs) > 0 {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud update: unexpected argument(s): %s\n", strings.Join(posArgs, " "))
		return 1
	}

	res, err := updater.Run(ctx, updater.Options{
		Repo:      strings.TrimSpace(*repo),
		CheckOnly: *checkOnly,
		Version:   strings.TrimSpace(*version),
		Main:      *fromMain,
		Force:     *force,
	})
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud update: %v\n", err)
		return 1
	}

	if *jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(res)
		return 0
	}

	printUpdateResult(stdout, res)
	return 0
}

func printUpdateResult(w io.Writer, res *updater.Result) {
	if res == nil {
		return
	}

	switch {
	case res.Updated:
		_, _ = fmt.Fprintf(w, "✓ %s\n", res.Message)
	case res.CheckOnly && res.UpdateAvailable:
		_, _ = fmt.Fprintf(w, "↑ %s\n", res.Message)
	case res.NoReleasesYet:
		_, _ = fmt.Fprintf(w, "ℹ %s\n", res.Message)
	default:
		_, _ = fmt.Fprintf(w, "✓ %s\n", res.Message)
	}

	_, _ = fmt.Fprintf(w, "  Repo:    %s (%s)\n", res.Repo, res.Source)
	if res.PluginVersion != "" && res.PluginVersion != res.CurrentVersion {
		_, _ = fmt.Fprintf(w, "  Current: binary v%s, plugin v%s\n", res.CurrentVersion, res.PluginVersion)
	} else {
		_, _ = fmt.Fprintf(w, "  Current: v%s\n", res.CurrentVersion)
	}
	if res.TargetVersion != "" {
		if res.Tag != "" {
			_, _ = fmt.Fprintf(w, "  Target:  v%s (%s)\n", res.TargetVersion, res.Tag)
		} else {
			_, _ = fmt.Fprintf(w, "  Target:  v%s\n", res.TargetVersion)
		}
	}
	if res.ReleaseURL != "" {
		_, _ = fmt.Fprintf(w, "  URL:     %s\n", res.ReleaseURL)
	}
	if res.RateLimitFallback {
		_, _ = fmt.Fprintln(w, "  Note:    GitHub API rate limit hit; resolved via release redirect fallback")
	}
	if res.SHA256Verified {
		_, _ = fmt.Fprintln(w, "  Verify:  SHA-256 checksums verified")
	}
	if res.PluginUpdated && res.PluginDir != "" {
		_, _ = fmt.Fprintf(w, "  Plugin:  %s\n", res.PluginDir)
	}
	if res.BinaryUpdated && res.BinaryPath != "" {
		_, _ = fmt.Fprintf(w, "  Binary:  %s\n", res.BinaryPath)
	}
	if res.StandaloneBinaryPath != "" && res.StandaloneBinaryPath != res.BinaryPath {
		_, _ = fmt.Fprintf(w, "  CLI:     %s\n", res.StandaloneBinaryPath)
	}
	if res.CachedBinaryPath != "" {
		_, _ = fmt.Fprintf(w, "  Cache:   %s\n", res.CachedBinaryPath)
	}
}
