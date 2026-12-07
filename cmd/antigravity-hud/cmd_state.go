package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/redpeak5421/antigravity-hud/internal/actions"
	"github.com/redpeak5421/antigravity-hud/internal/checkpoint"
	"github.com/redpeak5421/antigravity-hud/internal/config"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/media"
	"github.com/redpeak5421/antigravity-hud/internal/stash"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

func runUndo(invokedAs string, args []string, stdout, stderr io.Writer) int {
	sessionOverride, dirOverride, jsonOut, rest := extractSessionDirJSONFlags(args)
	convID := resolveActiveSessionID(sessionOverride)
	projectDir := resolveActiveProjectDir(convID, dirOverride)

	sub := "list"
	var subArgs []string
	if len(rest) > 0 {
		sub = strings.TrimSpace(rest[0])
		subArgs = rest[1:]
	}
	_ = invokedAs

	lowerSub := strings.ToLower(sub)
	// Support `<turn>` or `#<turn>` shorthand (`antigravity-hud undo 2` / `antigravity-hud checkpoint #2 [files...]`)
	if turnNum, ok := parseTurnNumber(sub); ok {
		return undoRestoreExec(convID, projectDir, turnNum, subArgs, jsonOut, stdout, stderr)
	}

	switch lowerSub {
	case "ls", "list":
		entries, err := checkpoint.List(convID)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud checkpoint list: %v\n", err)
			return 1
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(entries)
			return 0
		}
		if len(entries) == 0 {
			_, _ = fmt.Fprintf(stdout, "No Git Shadow Checkpoints recorded for session %s.\n", convID)
			return 0
		}
		_, _ = fmt.Fprintf(stdout, "Git Shadow Checkpoints (%d — session %s):\n", len(entries), convID)
		for _, e := range entries {
			sha := e.CommitSHA
			if len(sha) > 7 {
				sha = sha[:7]
			}
			ts := e.Timestamp.Local().Format("15:04:05")
			preview := e.PromptPreview
			if preview == "" {
				preview = "(turn snapshot)"
			}
			_, _ = fmt.Fprintf(stdout, "  #%d  %s  %s  (%d changed files)  %s\n",
				e.Turn, sha, ts, len(e.FilesChanged), preview)
		}
		return 0

	case "create", "save":
		label := strings.TrimSpace(strings.Join(subArgs, " "))
		if label == "" {
			label = "Manual checkpoint"
		}
		cfg := config.Load(projectDir)
		entry, err := checkpoint.Create(convID, projectDir, label, cfg.Checkpoints)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud checkpoint create: %v\n", err)
			return 1
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(entry)
		} else {
			sha := entry.CommitSHA
			if len(sha) > 7 {
				sha = sha[:7]
			}
			_, _ = fmt.Fprintf(stdout, "Created checkpoint #%d (%s) — %s\n", entry.Turn, sha, entry.PromptPreview)
		}
		return 0

	case "diff", "show":
		target := ""
		if len(subArgs) > 0 {
			target = strings.TrimSpace(subArgs[0])
		} else {
			entries, _ := checkpoint.List(convID)
			if len(entries) == 0 {
				_, _ = fmt.Fprintln(stderr, "antigravity-hud checkpoint diff: no checkpoints recorded")
				return 1
			}
			target = strconv.Itoa(entries[len(entries)-1].Turn)
		}
		diffText, err := checkpoint.DiffTurn(convID, projectDir, target)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud checkpoint diff: %v\n", err)
			return 1
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(map[string]any{"target": target, "diff": diffText})
			return 0
		}
		if strings.TrimSpace(diffText) == "" {
			_, _ = fmt.Fprintf(stdout, "(No tracked differences vs checkpoint %s)\n", target)
			return 0
		}
		_, _ = fmt.Fprint(stdout, diffText)
		if !strings.HasSuffix(diffText, "\n") {
			_, _ = fmt.Fprintln(stdout)
		}
		return 0

	case "restore", "apply", "checkout", "latest":
		turnNum := 0 // 0 = latest checkpoint
		var files []string
		if lowerSub != "latest" && len(subArgs) > 0 {
			if n, ok := parseTurnNumber(subArgs[0]); ok {
				turnNum = n
				files = subArgs[1:]
			} else if strings.EqualFold(subArgs[0], "latest") {
				turnNum = 0
				files = subArgs[1:]
			} else {
				// First argument is a file path -> restore latest checkpoint for specified file(s).
				turnNum = 0
				files = subArgs
			}
		} else if lowerSub == "latest" && len(subArgs) > 0 {
			files = subArgs
		}
		return undoRestoreExec(convID, projectDir, turnNum, files, jsonOut, stdout, stderr)

	default:
		_, _ = fmt.Fprintf(stderr, "antigravity-hud checkpoint: unknown subcommand %q (want ls|create|diff|restore|<turn>)\n", sub)
		return 1
	}
}

func undoRestoreExec(convID, projectDir string, turn int, files []string, jsonOut bool, stdout, stderr io.Writer) int {
	if err := checkpoint.Restore(convID, projectDir, turn, files); err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud checkpoint restore: %v\n", err)
		return 1
	}
	turnLabel := "latest"
	if turn > 0 {
		turnLabel = fmt.Sprintf("#%d", turn)
	}
	if jsonOut {
		_ = json.NewEncoder(stdout).Encode(map[string]any{
			"restored_turn": turn,
			"files":         files,
		})
		return 0
	}
	if len(files) > 0 {
		_, _ = fmt.Fprintf(stdout, "Restored %d file(s) from checkpoint %s (pre-restore safety snapshot saved).\n", len(files), turnLabel)
	} else {
		_, _ = fmt.Fprintf(stdout, "Restored workspace to checkpoint %s (pre-restore safety snapshot saved).\n", turnLabel)
	}
	return 0
}

func parseTurnNumber(raw string) (int, bool) {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
	if s == "" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func runStash(args []string, stdout, stderr io.Writer) int {
	var keepStaged bool
	filtered := make([]string, 0, len(args))
	for _, a := range args {
		if a == "--keep-staged" {
			keepStaged = true
			continue
		}
		filtered = append(filtered, a)
	}

	sessionOverride, dirOverride, jsonOut, rest := extractSessionDirJSONFlags(filtered)
	convID := resolveActiveSessionID(sessionOverride)
	projectDir := resolveActiveProjectDir(convID, dirOverride)

	sub := "list"
	var subArgs []string
	if len(rest) > 0 {
		sub = strings.ToLower(strings.TrimSpace(rest[0]))
		subArgs = rest[1:]
	}

	switch sub {
	case "ls", "list":
		entries, err := stash.List()
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud stash list: %v\n", err)
			return 1
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(entries)
			return 0
		}
		if len(entries) == 0 {
			_, _ = fmt.Fprintln(stdout, "Prompt & Media Vault is empty.")
			return 0
		}
		_, _ = fmt.Fprintf(stdout, "Saved Prompt + Media Stashes (%d):\n", len(entries))
		for i, st := range entries {
			ts := st.CreatedAt.Local().Format("2006-01-02 15:04")
			_, _ = fmt.Fprintf(stdout, "  #%d [%s] %s (%d media) — %s\n",
				i+1, st.ID, ts, len(st.MediaItems), st.Title)
		}
		return 0

	case "push", "save":
		text := strings.Join(subArgs, " ")
		staged, _ := media.ListStaged(convID)
		entry, err := stash.Push(convID, projectDir, text, staged)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud stash push: %v\n", err)
			return 1
		}
		if !keepStaged && len(staged) > 0 {
			_ = media.ClearStaged(convID)
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(entry)
		} else {
			_, _ = fmt.Fprintf(stdout, "Stashed %s (%d media attachment(s) parked): %s\n",
				entry.ID, len(entry.MediaItems), entry.Title)
		}
		return 0

	case "pop", "apply":
		id := ""
		if len(subArgs) > 0 {
			id = strings.TrimSpace(subArgs[0])
		}
		var oscOut io.Writer
		if outFile, ok := stdout.(*os.File); ok && term.IsTerminal(int(outFile.Fd())) && !jsonOut {
			oscOut = outFile
		}
		entry, err := stash.PopWithOSC52(id, convID, oscOut)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud stash pop: %v\n", err)
			return 1
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(entry)
		} else {
			_, _ = fmt.Fprintf(stdout, "Popped stash %s: text copied to clipboard and %d media item(s) restored to staging tray.\n",
				entry.ID, len(entry.MediaItems))
		}
		return 0

	case "rm", "drop", "del", "delete":
		if len(subArgs) == 0 {
			_, _ = fmt.Fprintln(stderr, "usage: antigravity-hud stash rm <id|#n>")
			return 1
		}
		if err := stash.Remove(subArgs[0]); err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud stash rm: %v\n", err)
			return 1
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(map[string]any{"removed": subArgs[0]})
		} else {
			_, _ = fmt.Fprintf(stdout, "Removed stash %s.\n", subArgs[0])
		}
		return 0

	case "clear", "clean":
		entries, _ := stash.List()
		for _, e := range entries {
			_ = stash.Remove(e.ID)
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(map[string]any{"cleared": len(entries)})
		} else {
			_, _ = fmt.Fprintf(stdout, "Cleared %d stash(es).\n", len(entries))
		}
		return 0

	default:
		// Support `antigravity-hud stash "<draft text>"` shorthand per skills/stash/SKILL.md!
		text := strings.Join(rest, " ")
		staged, _ := media.ListStaged(convID)
		entry, err := stash.Push(convID, projectDir, text, staged)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud stash: %v\n", err)
			return 1
		}
		if !keepStaged && len(staged) > 0 {
			_ = media.ClearStaged(convID)
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(entry)
		} else {
			_, _ = fmt.Fprintf(stdout, "Stashed %s (%d media attachment(s) parked): %s\n",
				entry.ID, len(entry.MediaItems), entry.Title)
		}
		return 0
	}
}

func runConfig(args []string, stdout, stderr io.Writer) int {
	var showAllPaths bool
	filtered := make([]string, 0, len(args))
	for _, a := range args {
		if a == "--all" {
			showAllPaths = true
			continue
		}
		filtered = append(filtered, a)
	}
	sessionOverride, dirOverride, jsonOut, rest := extractSessionDirJSONFlags(filtered)
	convID := resolveActiveSessionID(sessionOverride)
	projectDir := resolveActiveProjectDir(convID, dirOverride)

	sub := "list"
	var subArgs []string
	if len(rest) > 0 {
		sub = strings.ToLower(strings.TrimSpace(rest[0]))
		subArgs = rest[1:]
	}

	switch sub {
	case "show":
		cfg := config.Load(projectDir)
		b, _ := json.MarshalIndent(cfg, "", "  ")
		_, _ = fmt.Fprintln(stdout, string(b))
		return 0

	case "list", "ls":
		cfg := config.Load(projectDir)
		entries := config.ListKeys(cfg)
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(entries)
			return 0
		}
		for _, e := range entries {
			_, _ = fmt.Fprintf(stdout, "%s = %s\n", e.Key, e.Value)
		}
		return 0

	case "get":
		if len(subArgs) == 0 {
			_, _ = fmt.Fprintln(stderr, "usage: antigravity-hud config get <key>")
			return 1
		}
		cfg := config.Load(projectDir)
		val, ok := config.GetKey(cfg, subArgs[0])
		if !ok {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud config get: unknown key %q\n", subArgs[0])
			return 1
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(map[string]string{"key": subArgs[0], "value": val})
		} else {
			_, _ = fmt.Fprintln(stdout, val)
		}
		return 0

	case "set":
		if len(subArgs) < 2 {
			_, _ = fmt.Fprintln(stderr, "usage: antigravity-hud config set <key> <value>")
			return 1
		}
		key := subArgs[0]
		val := strings.Join(subArgs[1:], " ")
		cfg := loadMutableUserConfig()
		if err := config.SetKey(&cfg, key, val); err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud config set: %v\n", err)
			return 1
		}
		if err := config.SaveUserConfig(cfg); err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud config set: %v\n", err)
			return 1
		}
		syncSessionPresetThemeOnGlobalConfig(convID, key, cfg)
		resolvedVal, _ := config.GetKey(cfg, key)
		if resolvedVal == "" {
			resolvedVal = val
		}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(map[string]string{
				"key":   key,
				"value": resolvedVal,
				"path":  core.PrimaryUserConfigPath(),
			})
		} else {
			_, _ = fmt.Fprintf(stdout, "Updated %s = %s (%s)\n", key, resolvedVal, core.PrimaryUserConfigPath())
		}
		return 0

	case "reset":
		def := core.DefaultConfig()
		if err := config.SaveUserConfig(def); err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud config reset: %v\n", err)
			return 1
		}
		syncSessionPresetThemeOnGlobalConfig(convID, "reset", def)
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(def)
		} else {
			_, _ = fmt.Fprintf(stdout, "Reset HUD configuration to defaults (%s)\n", core.PrimaryUserConfigPath())
		}
		return 0

	case "path", "paths":
		if showAllPaths {
			paths := core.ConfigPaths(projectDir)
			if jsonOut {
				_ = json.NewEncoder(stdout).Encode(paths)
			} else {
				for _, p := range paths {
					_, _ = fmt.Fprintln(stdout, p)
				}
			}
			return 0
		}
		p := core.PrimaryUserConfigPath()
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(map[string]string{"path": p})
		} else {
			_, _ = fmt.Fprintln(stdout, p)
		}
		return 0

	default:
		_, _ = fmt.Fprintf(stderr, "antigravity-hud config: unknown subcommand %q (want show|list|get|set|reset|path)\n", sub)
		return 1
	}
}

func runPreset(args []string, stdout, stderr io.Writer) int {
	sessionOverride, jsonOut, rest := extractSharedFlags(args)
	convID := resolveActiveSessionID(sessionOverride)
	projectDir := resolveActiveProjectDir(convID, "")
	cfg := config.Load(projectDir)

	var ui core.SessionUIState
	_ = core.ReadJSONSafe(core.SessionStatePath(convID), &ui)
	cur := cfg.Preset
	if ui.ActivePreset != "" {
		cur = ui.ActivePreset
	}

	if len(rest) == 0 {
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(map[string]string{"preset": string(cur)})
		} else {
			_, _ = fmt.Fprintln(stdout, cur)
		}
		return 0
	}

	arg := strings.ToLower(strings.TrimSpace(rest[0]))
	if arg == "list" || arg == "ls" {
		presets := []core.Preset{core.PresetZen, core.PresetCompact, core.PresetStandard, core.PresetFull}
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(presets)
			return 0
		}
		for _, p := range presets {
			mark := "  "
			if p == cur {
				mark = "* "
			}
			_, _ = fmt.Fprintf(stdout, "%s%s\n", mark, p)
		}
		return 0
	}

	var target core.Preset
	if arg == "next" {
		target = core.NextPreset(cur)
	} else {
		mut := loadMutableUserConfig()
		if err := config.SetKey(&mut, "preset", arg); err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud preset: %v\n", err)
			return 1
		}
		target = mut.Preset
	}

	mut := loadMutableUserConfig()
	mut = core.ApplyPreset(mut, target)
	if err := config.SaveUserConfig(mut); err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud preset: %v\n", err)
		return 1
	}
	_, _ = actions.Dispatch(fmt.Sprintf("agy-hud://preset/set/%s?s=%s", target, url.QueryEscape(convID)), buildActionDeps(nil))

	if jsonOut {
		_ = json.NewEncoder(stdout).Encode(map[string]string{"preset": string(target)})
	} else {
		_, _ = fmt.Fprintf(stdout, "Preset: %s\n", target)
	}
	return 0
}

func runTheme(args []string, stdout, stderr io.Writer) int {
	sessionOverride, jsonOut, rest := extractSharedFlags(args)
	convID := resolveActiveSessionID(sessionOverride)
	projectDir := resolveActiveProjectDir(convID, "")
	cfg := config.Load(projectDir)

	var ui core.SessionUIState
	_ = core.ReadJSONSafe(core.SessionStatePath(convID), &ui)
	cur := cfg.Theme
	if ui.ActiveTheme != "" {
		cur = ui.ActiveTheme
	}

	if len(rest) == 0 {
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(map[string]string{"theme": cur})
		} else {
			_, _ = fmt.Fprintln(stdout, cur)
		}
		return 0
	}

	arg := strings.ToLower(strings.TrimSpace(rest[0]))
	if arg == "list" || arg == "ls" {
		if jsonOut {
			_ = json.NewEncoder(stdout).Encode(core.BuiltInThemes)
			return 0
		}
		for _, t := range core.BuiltInThemes {
			mark := "  "
			if t == cur {
				mark = "* "
			}
			_, _ = fmt.Fprintf(stdout, "%s%s\n", mark, t)
		}
		return 0
	}

	var target string
	if arg == "next" {
		target = core.NextTheme(cur)
	} else {
		mut := loadMutableUserConfig()
		if err := config.SetKey(&mut, "theme", arg); err != nil {
			_, _ = fmt.Fprintf(stderr, "antigravity-hud theme: %v\n", err)
			return 1
		}
		target = mut.Theme
	}

	mut := loadMutableUserConfig()
	mut.Theme = target
	if err := config.SaveUserConfig(mut); err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud theme: %v\n", err)
		return 1
	}
	_, _ = actions.Dispatch(fmt.Sprintf("agy-hud://theme/set/%s?s=%s", target, url.QueryEscape(convID)), buildActionDeps(nil))

	if jsonOut {
		_ = json.NewEncoder(stdout).Encode(map[string]string{"theme": target})
	} else {
		_, _ = fmt.Fprintf(stdout, "Theme: %s\n", target)
	}
	return 0
}

func runAction(args []string, stdout, stderr io.Writer) int {
	_, jsonOut, rest := extractSharedFlags(args)
	if len(rest) == 0 {
		_, _ = fmt.Fprintln(stderr, "usage: antigravity-hud action <agy-hud://...>")
		return 1
	}

	var ttyOut io.Writer
	if f, ok := stdout.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		ttyOut = f
	}
	res, err := actions.NewDispatcher(buildActionDeps(ttyOut)).Dispatch(rest[0])
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "antigravity-hud action: %v\n", err)
		return 1
	}
	if jsonOut {
		_ = json.NewEncoder(stdout).Encode(res)
		return 0
	}
	if res.Toast != "" {
		_, _ = fmt.Fprintln(stdout, res.Toast)
	} else {
		_, _ = fmt.Fprintf(stdout, "Executed %s\n", res.URI)
	}
	return 0
}

func syncSessionPresetThemeOnGlobalConfig(convID, key string, cfg core.Config) {
	if convID == "" {
		return
	}
	statePath := core.SessionStatePath(convID)
	var ui core.SessionUIState
	if err := core.ReadJSONSafe(statePath, &ui); err != nil {
		return
	}
	k := strings.ToLower(strings.TrimSpace(key))
	changed := false
	switch k {
	case "preset":
		ui.ActivePreset = cfg.Preset
		changed = true
	case "theme":
		ui.ActiveTheme = cfg.Theme
		changed = true
	case "reset":
		ui.ActivePreset = ""
		ui.ActiveTheme = ""
		changed = true
	}
	if changed {
		_ = core.WriteJSONAtomic(statePath, ui)
	}
}

func extractSharedFlags(args []string) (session string, jsonOut bool, rest []string) {
	s, _, j, r := extractSessionDirJSONFlags(args)
	return s, j, r
}

func extractSessionDirJSONFlags(args []string) (session, dir string, jsonOut bool, rest []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--json":
			jsonOut = true
		case a == "--session" || a == "-s":
			if i+1 < len(args) {
				session = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "--session="):
			session = strings.TrimPrefix(a, "--session=")
		case a == "--dir" || a == "--cwd":
			if i+1 < len(args) {
				dir = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "--dir="):
			dir = strings.TrimPrefix(a, "--dir=")
		case strings.HasPrefix(a, "--cwd="):
			dir = strings.TrimPrefix(a, "--cwd=")
		default:
			rest = append(rest, a)
		}
	}
	return session, dir, jsonOut, rest
}

func parseInterspersedFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var flagArgs, posArgs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			posArgs = append(posArgs, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			name := strings.TrimLeft(a, "-")
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				flagArgs = append(flagArgs, a)
				continue
			}
			f := fs.Lookup(name)
			flagArgs = append(flagArgs, a)
			if f != nil {
				if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !bf.IsBoolFlag() {
					if i+1 < len(args) {
						flagArgs = append(flagArgs, args[i+1])
						i++
					}
				}
			}
			continue
		}
		posArgs = append(posArgs, a)
	}
	if err := fs.Parse(flagArgs); err != nil {
		return nil, err
	}
	posArgs = append(posArgs, fs.Args()...)
	return posArgs, nil
}
