package main

import (
	"bufio"; "bytes"; "cmp"; "context"; "encoding/json"; "errors"; "flag"; "fmt"; "io"; "net/url"; "os"; "os/exec"; "os/signal"; "path/filepath"; "runtime"; "slices"; "strconv"; "strings"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/actions"; "github.com/redpeak5421/antigravity-hud/internal/checkpoint"; "github.com/redpeak5421/antigravity-hud/internal/config"
	"github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/dashboard"; "github.com/redpeak5421/antigravity-hud/internal/dock"
	"github.com/redpeak5421/antigravity-hud/internal/imgviewer"; "github.com/redpeak5421/antigravity-hud/internal/installer"; "github.com/redpeak5421/antigravity-hud/internal/media"
	"github.com/redpeak5421/antigravity-hud/internal/ptywrap"; "github.com/redpeak5421/antigravity-hud/internal/render"; "github.com/redpeak5421/antigravity-hud/internal/stash"
	"github.com/redpeak5421/antigravity-hud/internal/telemetry"; "github.com/redpeak5421/antigravity-hud/internal/term"; "github.com/redpeak5421/antigravity-hud/internal/updater"
)

type BenchStats struct { Name string `json:"name"`; Runs int `json:"runs"`; MinMs float64 `json:"min_ms"`; MeanMs float64 `json:"mean_ms"`; P50Ms float64 `json:"p50_ms"`; P95Ms float64 `json:"p95_ms"`; P99Ms float64 `json:"p99_ms"`; MaxMs float64 `json:"max_ms"` }
type BenchReport struct { Preset string `json:"preset"`; BinaryPath string `json:"binary_path,omitempty"`; InProcess BenchStats `json:"in_process"`; DirectExec *BenchStats `json:"direct_exec,omitempty"`; Subprocess *BenchStats `json:"subprocess,omitempty"` }

func main() { os.Exit(runWithIO(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
func run(args []string) int { return runWithIO(context.Background(), args, os.Stdin, os.Stdout, os.Stderr) }
func runWithIO(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) (exitCode int) {
	if ctx == nil { ctx = context.Background() }; if stdin == nil { stdin = strings.NewReader("") }; if stdout == nil { stdout = io.Discard }; if stderr == nil { stderr = io.Discard }
	if len(args) == 0 { defer func() { recover(); exitCode = 0 }(); runRender(ctx, nil, stdin, stdout); return 0 }
	first := strings.ToLower(strings.TrimSpace(args[0]))
	if first == "render" || first == "statusline" || (strings.HasPrefix(first, "-") && first != "-v" && first != "--version" && first != "-h" && first != "--help") { sub := args[1:]; if strings.HasPrefix(first, "-") { sub = args }; defer func() { recover(); exitCode = 0 }(); runRender(ctx, sub, stdin, stdout); return 0 }
	if first == "hook" { defer func() { recover(); exitCode = 0 }(); runHook(ctx, args[1:], stdin, stdout); return 0 }
	defer func() { if r := recover(); r != nil { _, _ = fmt.Fprintf(stderr, "antigravity-hud panic: %v\n", r); exitCode = 1 } }()
	sa := args[1:]
	switch first {
	case "dock": return runDock(ctx, sa, stdin, stdout, stderr); case "wrap", "start", "agy": return runWrap(ctx, sa, stdin, stdout, stderr)
	case "dashboard", "dash": return runDashboard(ctx, sa, stdin, stdout, stderr); case "media", "img", "image", "images": return runMedia(ctx, sa, stdin, stdout, stderr)
	case "undo", "checkpoint", "checkpoints", "rewind": return runUndo(sa, stdout, stderr); case "stash", "stashes": return runStash(sa, stdout, stderr)
	case "config", "cfg": return runConfig(sa, stdout, stderr); case "preset", "presets": return runPresetOrTheme(true, sa, stdout, stderr)
	case "theme", "themes": return runPresetOrTheme(false, sa, stdout, stderr); case "action", "act": return runAction(sa, stdout, stderr)
	case "install": return runInstall(sa, stdout, stderr); case "update", "upgrade", "self-update": return runUpdate(ctx, sa, stdout, stderr)
	case "uninstall", "remove": return runUninstall(sa, stdin, stdout, stderr, false); case "clean-uninstall", "purge", "uninstall-clean": return runUninstall(sa, stdin, stdout, stderr, true); case "doctor", "diag": return runDoctor(sa, stdout, stderr)
	case "setup-links", "links": return runSetupLinks(sa, stdout, stderr); case "bench", "benchmark": return runBench(ctx, sa, stdout, stderr)
	case "mcp": return runMCP(ctx, stdin, stdout); case "version", "--version", "-v": _, _ = fmt.Fprintf(stdout, "%s %s\n", core.PluginName, core.Version); return 0
	case "help", "--help", "-h": _, _ = fmt.Fprintf(stdout, "%s v%s — Mouse-Interactive HUD for Antigravity CLI\nUsage: antigravity-hud [render|statusline|wrap|dock|dashboard|media|undo|stash|config|preset|theme|action|install|update|uninstall|clean-uninstall|setup-links|doctor|hook|mcp|bench|version]\n", core.PluginName, core.Version); return 0
	default: _, _ = fmt.Fprintf(stderr, "antigravity-hud: unknown subcommand %q (run 'antigravity-hud help')\n", first); return 1
	}
}
func spawnDetachedGUIViewer(bin, cid, tid string) bool {
	if os.Getenv("AGY_HUD_WRAP_ID") != "" || strings.TrimSpace(bin) == "" || !imgviewer.CanSpawnNativeHDViewer() { return false }
	args := []string{"media", "view", "--session", cid, "--gui"}
	if strings.TrimSpace(tid) != "" { args = append(args, "--item", tid) }
	c := exec.Command(bin, args...); core.ConfigureBackgroundCmd(c)
	if c.Start() == nil && c.Process != nil { _ = c.Process.Release(); return true }
	return false
}
func makeDashboardMediaOpener(ctx context.Context, out io.Writer) func(string, string) bool {
	return func(sid, tid string) bool {
		if !imgviewer.CanUseNativeHDWindow(out) { return false }
		deps := buildActionDeps(out); deps.DisableSIGWINCH, deps.PreviewClipboard, deps.OpenMediaViewer = true, nil, nil
		return imgviewer.Run(ctx, imgviewer.Options{SessionID: sid, InitialTargetID: tid, ForceGUI: true, ActionDeps: deps, Out: out}) == nil
	}
}
func buildActionDeps(ttyOut io.Writer) actions.ActionDeps {
	bin, pc := installer.ResolveBinaryPath(""), term.DefaultPaneController()
	return actions.ActionDeps{
		BinPath: bin, TTYOut: ttyOut, PaneCtl: pc, ClearClipboard: media.ClearClipboardImage, OptimizeClipboard: func(m int) error { _, e := media.OptimizeClipboardImage(m); return e },
		OpenMediaViewer: func(cid, tid string) (bool, error) {
			if pc != nil && pc.Detect().Kind != term.MuxNone && bin != "" {
				args := []string{"media", "view", "--session", cid}; if strings.TrimSpace(tid) != "" { args = append(args, "--item", tid) }
				if pc.OpenPopup(bin, args...) == nil { return true, nil }
			}
			return spawnDetachedGUIViewer(bin, cid, tid), nil
		},
		PreviewClipboard: func() error { cid := actions.ResolveSessionID(""); if pc != nil && pc.Detect().Kind != term.MuxNone && bin != "" { if pc.OpenPopup(bin, "media", "view", "--session", cid, "--item", "clipboard") == nil { return nil } }; if spawnDetachedGUIViewer(bin, cid, "clipboard") { return nil }; sp := core.SessionStatePath(cid); ui, _ := core.ReadJSONOptional(sp, core.SessionUIState{}); ui.ConversationID, ui.OpenDrawer, ui.PreviewMediaID, ui.UpdatedAt = cid, core.DrawerMedia, "clipboard", time.Now().UTC(); return core.WriteJSONAtomic(sp, ui) },
		StageScreenshot: func(cid, p string) (*core.StagedMediaItem, error) { return media.StageFile(cid, p, "screenshot") }, RemoveStaged: media.RemoveStaged, ClearStaged: media.ClearStaged, TogglePinStaged: media.TogglePin, DeleteSessionMedia: media.DeleteSessionMedia,
		ClearSessionMedia: func(cid string) error { if items, e := media.ListSessionMedia(cid); e == nil { for _, it := range items { if it.Source == "uploaded" { _ = media.DeleteSessionMedia(cid, "up-"+it.Name) } } }; es, err := os.ReadDir(filepath.Join(core.BrainDir(cid), ".user_uploaded")); if err != nil { if os.IsNotExist(err) { return nil }; return err }; for _, e := range es { if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") { _ = media.DeleteSessionMedia(cid, "up-"+e.Name()) } }; return nil },
		RestoreCheckpoint: func(cid, pd string, t int) error { return checkpoint.Restore(cid, pd, t, nil) }, PopStash: func(id, cid string) (*core.StashEntry, error) { return stash.PopWithOSC52(id, cid, ttyOut) }, RemoveStash: stash.Remove, OpenDashboard: func(cid string) error { return pc.OpenPopup(bin, "dashboard", "--session", cid) },
	}
}
func resolveActiveSessionID(exp string) string { if s := strings.TrimSpace(exp); s != "" { return core.SanitizeID(s) }; if e := strings.TrimSpace(os.Getenv("ANTIGRAVITY_CONVERSATION_ID")); e != "" { return core.SanitizeID(e) }; return actions.ResolveSessionID("") }
func resolveActiveProjectDir(cid, exp string) string {
	if d := strings.TrimSpace(exp); d != "" { return filepath.Clean(core.ExpandHome(d)) }
	var sn core.HudSnapshot; if core.ReadJSONSafe(core.SnapshotCachePath(cid), &sn) == nil { if sn.Status != nil && sn.Status.EffectiveProjectDir() != "" { return sn.Status.EffectiveProjectDir() }; if sn.Git.RepoRoot != "" { return sn.Git.RepoRoot } }
	var ptr core.LatestSessionPointer; if core.ReadJSONSafe(core.LatestSessionPointerPath(), &ptr) == nil && strings.TrimSpace(ptr.ProjectDir) != "" { return ptr.ProjectDir }
	if wd, e := os.Getwd(); e == nil && wd != "" { return wd }; return "."
}
func loadMutableUserConfig() core.Config { ks := []string{"AGY_HUD_PRESET", "AGY_HUD_THEME", "NO_COLOR"}; var sv [3]struct{ v string; ok bool }; for i, k := range ks { sv[i].v, sv[i].ok = os.LookupEnv(k); _ = os.Unsetenv(k) }; defer func() { for i, k := range ks { if sv[i].ok { _ = os.Setenv(k, sv[i].v) } } }(); return config.Load("") }
func extractFlags(args []string) (sess, dir string, js bool, rest []string) {
	for i := 0; i < len(args); i++ { switch a := args[i]; { case a == "--json": js = true; case a == "--session" || a == "-s": if i+1 < len(args) { sess = args[i+1]; i++ }; case strings.HasPrefix(a, "--session="): sess = strings.TrimPrefix(a, "--session="); case a == "--dir" || a == "--cwd": if i+1 < len(args) { dir = args[i+1]; i++ }; case strings.HasPrefix(a, "--dir="): dir = strings.TrimPrefix(a, "--dir="); case strings.HasPrefix(a, "--cwd="): dir = strings.TrimPrefix(a, "--cwd="); default: rest = append(rest, a) } }; return
}
func parseInterspersedFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var fa, pa []string; for i := 0; i < len(args); i++ { a := args[i]; if a == "--" { pa = append(pa, args[i+1:]...); break }; if strings.HasPrefix(a, "-") && a != "-" { name := strings.TrimLeft(a, "-"); fa = append(fa, a); if !strings.Contains(name, "=") { if f := fs.Lookup(name); f != nil { if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); (!ok || !bf.IsBoolFlag()) && i+1 < len(args) { fa = append(fa, args[i+1]); i++ } } }; continue }; pa = append(pa, a) }
	if err := fs.Parse(fa); err != nil { return nil, err }; return append(pa, fs.Args()...), nil
}
func encJSON(w io.Writer, v any) int { _ = json.NewEncoder(w).Encode(v); return 0 }
func failCmd(w io.Writer, name string, err error) int { _, _ = fmt.Fprintf(w, "antigravity-hud %s: %v\n", name, err); return 1 }
func isTTY(r io.Reader, w io.Writer) bool { fi, ok1 := r.(*os.File); fo, ok2 := w.(*os.File); return ok1 && ok2 && term.IsTerminal(int(fi.Fd())) && term.IsTerminal(int(fo.Fd())) }
func parseTurn(raw string) (int, bool) { n, e := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "#"))); return n, e == nil && n > 0 }
func runMedia(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	sess, _, js, rest := extractFlags(args); cid := resolveActiveSessionID(sess); if len(rest) == 0 { if !js && isTTY(stdin, stdout) { return runDashboard(ctx, []string{"--tab", "3", "--session", cid}, stdin, stdout, stderr) }; rest = []string{"status"} }
	sub, sa := strings.ToLower(strings.TrimSpace(rest[0])), rest[1:]
	switch sub {
	case "status", "summary": clip, _ := media.ProbeClipboard(false); st, _ := media.ListStaged(cid); sh, _ := media.DetectRecentScreenshots(media.DefaultScreenshotWindow, cid); if js { return encJSON(stdout, map[string]any{"conversation_id": cid, "clipboard": clip, "staged": st, "recent_screenshots": sh}) }; _, _ = fmt.Fprintf(stdout, "Media Status (session: %s) staged=%d screenshots=%d\n", cid, len(st), len(sh)); return 0
	case "ls", "list", "staged": items, err := media.ListStaged(cid); if err != nil { return failCmd(stderr, "media list", err) }; if js { return encJSON(stdout, items) }; for _, it := range items { _, _ = fmt.Fprintf(stdout, "  #%d [%s] %s (%s · ~%d tok)\n", it.Index, it.ID, it.Name, render.FormatBytes(it.Bytes), it.EstTokens) }; return 0
	case "clip", "clipboard": clip, err := media.ProbeClipboard(true); if err != nil && clip == nil { return failCmd(stderr, "media clipboard", err) }; if js { return encJSON(stdout, clip) }; if clip == nil || !clip.HasImage { _, _ = fmt.Fprintln(stdout, "Clipboard: no image"); return 0 }; _, _ = fmt.Fprintf(stdout, "Clipboard Image: %s (%s) %dx%d · %s\n", clip.Name, clip.Mime, clip.Width, clip.Height, render.FormatBytes(clip.Bytes)); return 0
	case "clear-clip", "clear-clipboard": if err := media.ClearClipboardImage(); err != nil { return failCmd(stderr, "media clear-clip", err) }; if js { return encJSON(stdout, map[string]any{"cleared": true}) }; _, _ = fmt.Fprintln(stdout, "Cleared clipboard image data."); return 0
	case "compress", "optimize", "opt":
		fs := flag.NewFlagSet("media optimize", flag.ContinueOnError); fs.SetOutput(stderr); me, op := fs.Int("max-edge", media.DefaultMaxImageEdge, ""), fs.String("out", "", ""); pos, err := parseInterspersedFlags(fs, sa); if err != nil { return 1 }
		if len(pos) > 0 && pos[0] != "clip" && pos[0] != "clipboard" { dst := *op; if dst == "" && len(pos) > 1 { dst = pos[1] }; res, e := media.OptimizeImageFile(pos[0], dst, *me); if e != nil { return failCmd(stderr, "media optimize", e) }; if js { return encJSON(stdout, res) }; _, _ = fmt.Fprintf(stdout, "Optimized %s: %dx%d -> %dx%d\n", filepath.Base(res.Path), res.OrigWidth, res.OrigHeight, res.Width, res.Height); return 0 }
		after, err := media.OptimizeClipboardImage(*me); if err != nil { return failCmd(stderr, "media optimize", err) }; if js { return encJSON(stdout, after) }; _, _ = fmt.Fprintf(stdout, "Optimized clipboard: %dx%d (%s)\n", after.Width, after.Height, render.FormatBytes(after.Bytes)); return 0
	case "screenshots", "shots": fs := flag.NewFlagSet("media screenshots", flag.ContinueOnError); fs.SetOutput(stderr); wi := fs.Duration("within", media.DefaultScreenshotWindow, ""); if _, e := parseInterspersedFlags(fs, sa); e != nil { return 1 }; sh, err := media.DetectRecentScreenshots(*wi, cid); if err != nil { return failCmd(stderr, "media screenshots", err) }; if js { return encJSON(stdout, sh) }; for i, s := range sh { _, _ = fmt.Fprintf(stdout, "  %d. %s (%dx%d · %s · ~%d tok)\n     %s\n", i+1, s.Name, s.Width, s.Height, render.FormatBytes(s.Bytes), s.EstTokens, s.Path) }; return 0
	case "stage", "add", "stage-clipboard", "stage-clip": if sub == "stage-clipboard" || sub == "stage-clip" { sa = []string{"clip"} }; if len(sa) == 0 { sa = []string{"latest"} }; var staged []*core.StagedMediaItem; for _, rt := range sa { t := strings.TrimSpace(rt); var it *core.StagedMediaItem; var err error; switch strings.ToLower(t) { case "clip", "clipboard": it, err = media.StageClipboard(cid); case "latest", "screenshot", "shot": if sh, se := media.LatestRecentScreenshot(media.DefaultScreenshotWindow, cid); se != nil { err = se } else if sh == nil { err = errors.New("no recent screenshot") } else { it, err = media.StageFile(cid, sh.Path, "screenshot") }; default: it, err = media.StageFile(cid, t, "file") }; if err != nil { return failCmd(stderr, "media stage", err) }; staged = append(staged, it) }; if js { if len(staged) == 1 { return encJSON(stdout, staged[0]) }; return encJSON(stdout, staged) }; for _, it := range staged { _, _ = fmt.Fprintf(stdout, "Staged #%d [%s] %s\n", it.Index, it.ID, it.Name) }; return 0
	case "rm", "remove", "del", "delete": if len(sa) == 0 { return failCmd(stderr, "media rm", errors.New("missing target")) }; for _, t := range sa { if err := media.RemoveStaged(cid, t); err != nil { return failCmd(stderr, "media rm", err) } }; rem, _ := media.ListStaged(cid); if js { return encJSON(stdout, map[string]any{"removed": sa, "remaining": rem}) }; _, _ = fmt.Fprintf(stdout, "Removed %s (%d remaining).\n", strings.Join(sa, ", "), len(rem)); return 0
	case "clear", "clean": if err := media.ClearStaged(cid); err != nil { return failCmd(stderr, "media clear", err) }; rem, _ := media.ListStaged(cid); if js { return encJSON(stdout, map[string]any{"cleared": true, "remaining_pinned": len(rem)}) }; _, _ = fmt.Fprintf(stdout, "Cleared staged (%d pinned).\n", len(rem)); return 0
	case "pin", "unpin": if len(sa) == 0 { return failCmd(stderr, "media pin", errors.New("missing target")) }; it, err := media.TogglePin(cid, sa[0]); if err != nil { return failCmd(stderr, "media pin", err) }; if js { return encJSON(stdout, it) }; _, _ = fmt.Fprintf(stdout, "Attachment #%d %s pinned=%v\n", it.Index, it.Name, it.Pinned); return 0
	case "preview":
		fs := flag.NewFlagSet("media preview", flag.ContinueOnError); fs.SetOutput(stderr); cols, rows, mode := fs.Int("cols", 40, ""), fs.Int("rows", 14, ""), fs.String("mode", "auto", ""); pos, err := parseInterspersedFlags(fs, sa); if err != nil { return 1 }
		t := ""; if len(pos) > 0 { t = strings.TrimSpace(pos[0]) }
		if strings.EqualFold(t, "clip") || strings.EqualFold(t, "clipboard") { raw, _, e := media.ReadClipboardImageBytes(); if e != nil { return failCmd(stderr, "media preview", e) }; r, e := media.RenderImageBytesPreview(raw, *cols, *rows, *mode); if e != nil { return failCmd(stderr, "media preview", e) }; _, _ = fmt.Fprintln(stdout, r); return 0 }
		if t == "" { if items, _ := media.ListStaged(cid); len(items) > 0 { t = items[0].Path } else if raw, _, e := media.ReadClipboardImageBytes(); e == nil && len(raw) > 0 { if r, re := media.RenderImageBytesPreview(raw, *cols, *rows, *mode); re == nil { _, _ = fmt.Fprintln(stdout, r); return 0 } }; if t == "" { return failCmd(stderr, "media preview", errors.New("no image to preview")) }
		} else if items, _ := media.ListStaged(cid); len(items) > 0 {
			for _, it := range items { if it.ID == t { t = it.Path; goto showP } }; if n, e := strconv.Atoi(strings.TrimPrefix(t, "#")); e == nil && n >= 1 { for _, it := range items { if it.Index == n { t = it.Path; goto showP } }; if n <= len(items) { t = items[n-1].Path; goto showP } }
			if _, e := os.Stat(core.ExpandHome(t)); e != nil { for _, it := range items { if it.Name == t { t = it.Path; break } } }
		}
	showP:
		r, err := media.RenderImagePreview(filepath.Clean(core.ExpandHome(t)), *cols, *rows, *mode); if err != nil { return failCmd(stderr, "media preview", err) }; _, _ = fmt.Fprintln(stdout, r); return 0
	case "view", "viewer", "open":
		fs := flag.NewFlagSet("media view", flag.ContinueOnError); fs.SetOutput(stderr); sf, itf, pr, du, gui, wi, hi := fs.String("session", "", ""), fs.String("item", "", ""), fs.String("protocol", "auto", ""), fs.Bool("dump", false, ""), fs.Bool("gui", false, ""), fs.Int("width", 0, ""), fs.Int("height", 0, "")
		pos, err := parseInterspersedFlags(fs, sa); if err != nil { return 1 }; sid := cid; if strings.TrimSpace(*sf) != "" { sid = resolveActiveSessionID(*sf) }; tid := strings.TrimSpace(*itf); if tid == "" && len(pos) > 0 { tid = strings.TrimSpace(pos[0]) }
		deps := buildActionDeps(stdout); deps.DisableSIGWINCH, deps.PreviewClipboard, deps.OpenMediaViewer = true, nil, nil; if err := imgviewer.Run(ctx, imgviewer.Options{SessionID: sid, InitialTargetID: tid, Protocol: *pr, Dump: *du, ForceGUI: *gui, Width: *wi, Height: *hi, ActionDeps: deps, In: stdin, Out: stdout}); err != nil { return failCmd(stderr, "media view", err) }; return 0
	case "session", "history", "brain": items, err := media.ListSessionMedia(cid); if err != nil { return failCmd(stderr, "media session", err) }; if js { return encJSON(stdout, items) }; for i, it := range items { _, _ = fmt.Fprintf(stdout, "  %2d. [%s] %s (%s)\n", i+1, it.ID, it.Name, render.FormatBytes(it.Bytes)) }; return 0
	case "prune": if len(sa) == 0 { return failCmd(stderr, "media prune", errors.New("missing target")) }; if err := media.DeleteSessionMedia(cid, sa[0]); err != nil { return failCmd(stderr, "media prune", err) }; if js { return encJSON(stdout, map[string]any{"pruned": sa[0]}) }; _, _ = fmt.Fprintf(stdout, "Pruned %s.\n", sa[0]); return 0
	case "refresh-cache": fs := flag.NewFlagSet("media refresh-cache", flag.ContinueOnError); fs.SetOutput(io.Discard); bg, force := fs.Bool("bg", false, ""), fs.Bool("force", false, ""); _, _ = parseInterspersedFlags(fs, sa); _ = os.MkdirAll(core.CacheDir(), 0o700); _ = os.WriteFile(filepath.Join(core.CacheDir(), "bg-refresh.lock"), []byte(strconv.FormatInt(time.Now().Unix(), 10)), 0o600); clip, _ := media.ProbeClipboard(*force); sh, _ := media.DetectRecentScreenshots(media.DefaultScreenshotWindow, cid); if *bg { return 0 }; if js { return encJSON(stdout, map[string]any{"clipboard": clip, "recent_screenshots": len(sh)}) }; _, _ = fmt.Fprintf(stdout, "Refreshed media cache (%d screenshots).\n", len(sh)); return 0
	case "ui", "dashboard": return runDashboard(ctx, []string{"--tab", "3", "--session", cid}, stdin, stdout, stderr)
	default: return failCmd(stderr, "media", fmt.Errorf("unknown subcommand %q", sub))
	}
}
func runUndo(args []string, stdout, stderr io.Writer) int {
	sess, dir, js, rest := extractFlags(args); cid := resolveActiveSessionID(sess); pd := resolveActiveProjectDir(cid, dir); sub, sa := "list", []string(nil); if len(rest) > 0 { sub, sa = strings.TrimSpace(rest[0]), rest[1:] }
	restore := func(turn int, files []string) int { if err := checkpoint.Restore(cid, pd, turn, files); err != nil { return failCmd(stderr, "checkpoint restore", err) }; if js { return encJSON(stdout, map[string]any{"restored_turn": turn, "files": files}) }; _, _ = fmt.Fprintf(stdout, "Restored checkpoint #%d.\n", turn); return 0 }
	if n, ok := parseTurn(sub); ok { return restore(n, sa) }
	switch strings.ToLower(sub) {
	case "ls", "list": es, err := checkpoint.List(cid); if err != nil { return failCmd(stderr, "checkpoint list", err) }; if js { return encJSON(stdout, es) }; for _, e := range es { _, _ = fmt.Fprintf(stdout, "  #%d  %.7s  (%d files)  %s\n", e.Turn, e.CommitSHA, len(e.FilesChanged), e.PromptPreview) }; return 0
	case "create", "save": lbl := strings.TrimSpace(strings.Join(sa, " ")); if lbl == "" { lbl = "Manual checkpoint" }; e, err := checkpoint.Create(cid, pd, lbl, config.Load(pd).Checkpoints); if err != nil { return failCmd(stderr, "checkpoint create", err) }; if js { return encJSON(stdout, e) }; _, _ = fmt.Fprintf(stdout, "Created checkpoint #%d (%.7s)\n", e.Turn, e.CommitSHA); return 0
	case "diff", "show": t := ""; if len(sa) > 0 { t = strings.TrimSpace(sa[0]) } else if es, _ := checkpoint.List(cid); len(es) > 0 { t = strconv.Itoa(es[len(es)-1].Turn) } else { return failCmd(stderr, "checkpoint diff", errors.New("no checkpoints")) }; dt, err := checkpoint.DiffTurn(cid, pd, t); if err != nil { return failCmd(stderr, "checkpoint diff", err) }; if js { return encJSON(stdout, map[string]any{"target": t, "diff": dt}) }; _, _ = fmt.Fprintln(stdout, dt); return 0
	case "restore", "apply", "checkout", "latest": t, fs := 0, sa; if strings.ToLower(sub) != "latest" && len(sa) > 0 { if n, ok := parseTurn(sa[0]); ok { t, fs = n, sa[1:] } else if strings.EqualFold(sa[0], "latest") { fs = sa[1:] } }; return restore(t, fs)
	default: return failCmd(stderr, "checkpoint", fmt.Errorf("unknown subcommand %q", sub))
	}
}
func runStash(args []string, stdout, stderr io.Writer) int {
	keep := false; flt := make([]string, 0, len(args)); for _, a := range args { if a == "--keep-staged" { keep = true } else { flt = append(flt, a) } }
	sess, dir, js, rest := extractFlags(flt); cid := resolveActiveSessionID(sess); pd := resolveActiveProjectDir(cid, dir); sub, sa := "list", []string(nil); if len(rest) > 0 { sub, sa = strings.ToLower(strings.TrimSpace(rest[0])), rest[1:] }
	push := func(text string) int { st, _ := media.ListStaged(cid); e, err := stash.Push(cid, pd, text, st); if err != nil { return failCmd(stderr, "stash push", err) }; if !keep && len(st) > 0 { _ = media.ClearStaged(cid) }; if js { return encJSON(stdout, e) }; _, _ = fmt.Fprintf(stdout, "Stashed %s (%d media): %s\n", e.ID, len(e.MediaItems), e.Title); return 0 }
	switch sub {
	case "ls", "list": es, err := stash.List(); if err != nil { return failCmd(stderr, "stash list", err) }; if js { return encJSON(stdout, es) }; for i, st := range es { _, _ = fmt.Fprintf(stdout, "  #%d [%s] (%d media) — %s\n", i+1, st.ID, len(st.MediaItems), st.Title) }; return 0
	case "push", "save": return push(strings.Join(sa, " "))
	case "pop", "apply": id := ""; if len(sa) > 0 { id = strings.TrimSpace(sa[0]) }; var osc io.Writer; if f, ok := stdout.(*os.File); ok && term.IsTerminal(int(f.Fd())) && !js { osc = f }; e, err := stash.PopWithOSC52(id, cid, osc); if err != nil { return failCmd(stderr, "stash pop", err) }; if js { return encJSON(stdout, e) }; _, _ = fmt.Fprintf(stdout, "Popped stash %s.\n", e.ID); return 0
	case "rm", "drop", "del", "delete": if len(sa) == 0 { return failCmd(stderr, "stash rm", errors.New("missing id")) }; if err := stash.Remove(sa[0]); err != nil { return failCmd(stderr, "stash rm", err) }; if js { return encJSON(stdout, map[string]any{"removed": sa[0]}) }; _, _ = fmt.Fprintf(stdout, "Removed stash %s.\n", sa[0]); return 0
	case "clear", "clean": es, _ := stash.List(); for _, e := range es { _ = stash.Remove(e.ID) }; if js { return encJSON(stdout, map[string]any{"cleared": len(es)}) }; _, _ = fmt.Fprintf(stdout, "Cleared %d stash(es).\n", len(es)); return 0
	default: return push(strings.Join(rest, " "))
	}
}
func runConfig(args []string, stdout, stderr io.Writer) int {
	all := false; flt := make([]string, 0, len(args)); for _, a := range args { if a == "--all" { all = true } else { flt = append(flt, a) } }
	sess, dir, js, rest := extractFlags(flt); cid := resolveActiveSessionID(sess); pd := resolveActiveProjectDir(cid, dir); sub, sa := "list", []string(nil); if len(rest) > 0 { sub, sa = strings.ToLower(strings.TrimSpace(rest[0])), rest[1:] }
	syncUI := func(k string, cfg core.Config) { var ui core.SessionUIState; sp := core.SessionStatePath(cid); if cid == "" || core.ReadJSONSafe(sp, &ui) != nil { return }; switch strings.ToLower(k) { case "preset": ui.ActivePreset = cfg.Preset; case "theme": ui.ActiveTheme = cfg.Theme; case "reset": ui.ActivePreset, ui.ActiveTheme = "", ""; default: return }; _ = core.WriteJSONAtomic(sp, ui) }
	switch sub {
	case "show": b, _ := json.MarshalIndent(config.Load(pd), "", "  "); _, _ = fmt.Fprintln(stdout, string(b)); return 0
	case "list", "ls": es := config.ListKeys(config.Load(pd)); if js { return encJSON(stdout, es) }; for _, e := range es { _, _ = fmt.Fprintf(stdout, "%s = %s\n", e.Key, e.Value) }; return 0
	case "get": if len(sa) == 0 { return failCmd(stderr, "config get", errors.New("missing key")) }; v, ok := config.GetKey(config.Load(pd), sa[0]); if !ok { return failCmd(stderr, "config get", fmt.Errorf("unknown key %q", sa[0])) }; if js { return encJSON(stdout, map[string]string{"key": sa[0], "value": v}) }; _, _ = fmt.Fprintln(stdout, v); return 0
	case "set": if len(sa) < 2 { return failCmd(stderr, "config set", errors.New("usage: config set <key> <val>")) }; cfg := loadMutableUserConfig(); if err := config.SetKey(&cfg, sa[0], strings.Join(sa[1:], " ")); err != nil { return failCmd(stderr, "config set", err) }; if err := config.SaveUserConfig(cfg); err != nil { return failCmd(stderr, "config set", err) }; syncUI(sa[0], cfg); installer.NotifyActiveSessions(); rv, _ := config.GetKey(cfg, sa[0]); if rv == "" { rv = strings.Join(sa[1:], " ") }; if js { return encJSON(stdout, map[string]string{"key": sa[0], "value": rv, "path": core.PrimaryUserConfigPath()}) }; _, _ = fmt.Fprintf(stdout, "Updated %s = %s\n", sa[0], rv); return 0
	case "reset": def := core.DefaultConfig(); if err := config.SaveUserConfig(def); err != nil { return failCmd(stderr, "config reset", err) }; syncUI("reset", def); installer.NotifyActiveSessions(); if js { return encJSON(stdout, def) }; _, _ = fmt.Fprintln(stdout, "Reset HUD configuration."); return 0
	case "path", "paths": if all { ps := core.ConfigPaths(pd); if js { return encJSON(stdout, ps) }; for _, p := range ps { _, _ = fmt.Fprintln(stdout, p) }; return 0 }; p := core.PrimaryUserConfigPath(); if js { return encJSON(stdout, map[string]string{"path": p}) }; _, _ = fmt.Fprintln(stdout, p); return 0
	default: return failCmd(stderr, "config", fmt.Errorf("unknown subcommand %q", sub))
	}
}
func runPresetOrTheme(isPreset bool, args []string, stdout, stderr io.Writer) int {
	sess, _, js, rest := extractFlags(args); cid := resolveActiveSessionID(sess); cfg := config.Load(resolveActiveProjectDir(cid, "")); var ui core.SessionUIState; _ = core.ReadJSONSafe(core.SessionStatePath(cid), &ui)
	kind, cur := "theme", cfg.Theme; if isPreset { kind, cur = "preset", string(cfg.Preset); if ui.ActivePreset != "" { cur = string(ui.ActivePreset) } } else if ui.ActiveTheme != "" { cur = ui.ActiveTheme }
	if len(rest) == 0 { if js { return encJSON(stdout, map[string]string{kind: cur}) }; _, _ = fmt.Fprintln(stdout, cur); return 0 }
	arg := strings.ToLower(strings.TrimSpace(rest[0]))
	if arg == "list" || arg == "ls" { mk := func(v string) string { if v == cur { return "* " }; return "  " }; if isPreset { ps := []core.Preset{core.PresetZen, core.PresetCompact, core.PresetStandard, core.PresetFull}; if js { return encJSON(stdout, ps) }; for _, p := range ps { _, _ = fmt.Fprintf(stdout, "%s%s\n", mk(string(p)), p) }; return 0 }; if js { return encJSON(stdout, core.BuiltInThemes) }; for _, t := range core.BuiltInThemes { _, _ = fmt.Fprintf(stdout, "%s%s\n", mk(t), t) }; return 0 }
	mut := loadMutableUserConfig(); tgt := ""; if arg == "next" { if isPreset { tgt = string(core.NextPreset(core.Preset(cur))) } else { tgt = core.NextTheme(cur) } } else { if err := config.SetKey(&mut, kind, arg); err != nil { return failCmd(stderr, kind, err) }; if isPreset { tgt = string(mut.Preset) } else { tgt = mut.Theme } }
	if isPreset { mut = core.ApplyPreset(mut, core.Preset(tgt)) } else { mut.Theme = tgt }; if err := config.SaveUserConfig(mut); err != nil { return failCmd(stderr, kind, err) }
	_, _ = actions.Dispatch(fmt.Sprintf("agy-hud://%s/set/%s?s=%s", kind, tgt, url.QueryEscape(cid)), buildActionDeps(nil)); installer.NotifyActiveSessions(); maybeSpawnToastExpiry(cid); if js { return encJSON(stdout, map[string]string{kind: tgt}) }; _, _ = fmt.Fprintf(stdout, "%s: %s\n", strings.ToUpper(kind[:1])+kind[1:], tgt); return 0
}
func runAction(args []string, stdout, stderr io.Writer) int {
	if len(args) >= 2 && args[0] == "--expire-toast" { time.Sleep(actions.DefaultToastTTL + 150*time.Millisecond); if actions.ExpireToastIfDue(actions.ResolveSessionID(args[1]), time.Now().UTC()) { actions.NotifyActiveSessions() }; return 0 }
	_, _, js, rest := extractFlags(args); if len(rest) == 0 { return failCmd(stderr, "action", errors.New("missing URI")) }
	var tty io.Writer; if f, ok := stdout.(*os.File); ok && term.IsTerminal(int(f.Fd())) { tty = f }
	res, err := actions.NewDispatcher(buildActionDeps(tty)).Dispatch(rest[0]); if err != nil { return failCmd(stderr, "action", err) }
	if res.Toast != "" { maybeSpawnToastExpiry(res.SessionID) }
	if js { return encJSON(stdout, res) }; if res.Toast != "" { _, _ = fmt.Fprintln(stdout, res.Toast) } else { _, _ = fmt.Fprintf(stdout, "Executed %s\n", res.URI) }; return 0
}
func maybeSpawnToastExpiry(cid string) {
	if cid = strings.TrimSpace(cid); cid == "" || os.Getenv("AGY_HUD_DISABLE_SIGWINCH") == "1" || os.Getenv("AGY_HUD_WRAP_ID") != "" { return }
	exe, err := os.Executable(); if err != nil || strings.TrimSpace(exe) == "" || isTestExecutable(exe) { return }
	c := exec.Command(exe, "action", "--expire-toast", cid); core.ConfigureBackgroundCmd(c); if c.Start() == nil && c.Process != nil { _ = c.Process.Release() }
}
func loadRichSnapshotForUI(cid string, w int) (*core.HudSnapshot, error) {
	var sn core.HudSnapshot; if core.ReadJSONSafe(core.SnapshotCachePath(cid), &sn) != nil { sn = core.HudSnapshot{GeneratedAt: time.Now().UTC(), ConversationID: cid, SessionID: cid} }
	pd := sn.Git.RepoRoot; if sn.Status != nil && sn.Status.EffectiveProjectDir() != "" { pd = sn.Status.EffectiveProjectDir() }; sn.Config = config.Load(pd)
	if sp := core.SessionStatePath(cid); func() bool { ui, ok := core.ReadJSONOptional(sp, sn.UI); if !ok { return false }; sn.UI, sn.Config = ui, telemetry.ResolveEffectiveAppearance(sn.Config, ui, sp); if telemetry.IsUserConfigNewer(ui, sp) { sn.UI.ActivePreset, sn.UI.ActiveTheme, sn.UI.ActiveLanguage = "", "", "" }; return true }() {}
	sn.Config.Language = telemetry.ResolveEffectiveLanguage(sn.Config.Language, sn.UI); if st, e := media.ListStaged(cid); e == nil { sn.StagedMedia = st }
	if sn.Config.Display.ShowClipboard { if c, ok := core.ReadJSONOptional(core.ClipboardCachePath(), core.ClipboardMedia{}); ok { sn.Clipboard = &c } } else { sn.Clipboard = nil }
	if sn.Config.Display.ShowRecentScreenshots { if sh := fastLatestRecentScreenshot(cid); sh != nil { sn.RecentScreenshot = sh } } else { sn.RecentScreenshot = nil }
	sn.SessionMedia = nil; if chk, e := checkpoint.List(cid); e == nil && len(chk) > 0 { sn.Checkpoints = chk }; if st, e := stash.List(); e == nil { sn.Stashes = st }; if w > 0 { sn.TerminalWidth = w }; return &sn, nil
}
func runDock(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int { na := append([]string(nil), args...); if len(na) > 0 && !strings.HasPrefix(na[0], "-") { switch strings.ToLower(na[0]) { case "spawn", "toggle", "once": na[0] = "--" + strings.ToLower(na[0]); case "attach", "run": na = na[1:] } }; if err := dock.RunCLI(ctx, na, dock.Options{RenderFunc: render.Render, DrawerRenderFunc: render.RenderDrawer, SnapshotLoader: loadRichSnapshotForUI, ActionDeps: buildActionDeps(stdout), In: stdin, Out: stdout}); err != nil { return failCmd(stderr, "dock", err) }; return 0 }
func thumbRender(p string, c, r int) string { s, e := media.RenderImagePreview(p, c, r, "halfblock"); if e != nil { return "" }; return s }
func runDashboard(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int { if err := dashboard.RunCLI(ctx, args, dashboard.Options{RenderPreviewFunc: render.Render, ThumbnailRenderFunc: thumbRender, OpenMediaViewerFunc: makeDashboardMediaOpener(ctx, stdout), SaveConfigFunc: config.SaveUserConfig, ActionDeps: buildActionDeps(stdout), In: stdin, Out: stdout}); err != nil { return failCmd(stderr, "dashboard", err) }; return 0 }
func runInstall(args []string, stdout, stderr io.Writer) int { fs := flag.NewFlagSet("install", flag.ContinueOnError); fs.SetOutput(stderr); bin, pad, stk, pr, th, sl, sh, as, js := fs.String("bin", "", ""), fs.Int("padding", 0, ""), fs.Bool("stack", false, ""), fs.String("preset", "", ""), fs.String("theme", "", ""), fs.Bool("setup-links", false, ""), fs.Bool("shell-hook", true, ""), fs.Bool("auto-silent", false, ""), fs.Bool("json", false, ""); if _, e := parseInterspersedFlags(fs, args); e != nil { return 1 }; if *as { if !installer.IsUninstalled() { _, _ = installer.EnsureInstalled(); updater.InvalidateSnapshotCaches(); installer.NotifyActiveSessions() }; return 0 }; opts := installer.InstallOptions{BinPath: *bin, Padding: *pad, StackWithDefault: *stk, Theme: *th, SetupLinks: *sl, ShellHook: sh}; if strings.TrimSpace(*pr) != "" { opts.Preset = core.NormalizePreset(*pr) }; rep, err := installer.Install(opts); if err != nil { return failCmd(stderr, "install", err) }; installer.NotifyActiveSessions(); if cfg := config.Load(""); cfg.Display.ShowClipboard || cfg.Display.ShowRecentScreenshots { maybeSpawnBgCacheRefresh() }; if *js { return encJSON(stdout, rep) }; _, _ = fmt.Fprintf(stdout, "✓ Wired statusLine in %s\n  Command: %s\n  Config:  %s\n", rep.SettingsPath, rep.Command, rep.ConfigPath); if rep.BinLinkPath != "" { _, _ = fmt.Fprintf(stdout, "  Link:    %s\n", rep.BinLinkPath) }; if rep.ShellHookPath != "" { if rep.ShellHookRemoved || (!*sh && rep.ShellHookUpdated) { _, _ = fmt.Fprintf(stdout, "  Shell:   removed legacy agy() wrapper from %s (native agy restored)\n", rep.ShellHookPath) } else if rep.ShellHookUpdated { _, _ = fmt.Fprintf(stdout, "  Shell:   updated agy() wrapper in %s\n", rep.ShellHookPath) } else { _, _ = fmt.Fprintf(stdout, "  Shell:   agy() wrapper already up to date in %s\n", rep.ShellHookPath) } }; return 0 }
func runUninstall(args []string, stdin io.Reader, stdout, stderr io.Writer, forceClean bool) int {
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError); fs.SetOutput(stderr)
	clean, purge, soft, keepData := fs.Bool("clean", false, ""), fs.Bool("purge", false, ""), fs.Bool("soft", false, ""), fs.Bool("keep-data", false, "")
	res, delLogs, purgeLogs, keepLogs := fs.Bool("restore", false, ""), fs.Bool("delete-logs", false, ""), fs.Bool("purge-logs", false, ""), fs.Bool("keep-logs", false, "")
	yesLong, yesShort, js := fs.Bool("yes", false, ""), fs.Bool("y", false, ""), fs.Bool("json", false, "")
	if _, e := parseInterspersedFlags(fs, args); e != nil { return 1 }
	restoreExplicit := false; fs.Visit(func(f *flag.Flag) { if f.Name == "restore" { restoreExplicit = true } })
	if (*soft || *keepData) && !forceClean && !*clean && !*purge {
		rep, err := installer.Uninstall(*res); if err != nil { return failCmd(stderr, "uninstall", err) }; if *js { return encJSON(stdout, rep) }
		if !rep.WasInstalled { _, _ = fmt.Fprintf(stdout, "antigravity-hud was not active in %s (no changes made).\n", rep.SettingsPath) } else if rep.RestoredPrevious { _, _ = fmt.Fprintf(stdout, "✓ Removed antigravity-hud and restored previous statusLine (%s) in %s\n", rep.RestoredCommand, rep.SettingsPath) } else { _, _ = fmt.Fprintf(stdout, "✓ Cleanly removed statusLine from %s (%d user settings preserved)\n", rep.SettingsPath, rep.PreservedKeysCount) }; return 0
	}
	wantDeleteLogs := *delLogs || *purgeLogs
	if wantDeleteLogs && *keepLogs { return failCmd(stderr, "uninstall", errors.New("cannot combine --delete-logs and --keep-logs")) }
	restoreVal := true; if restoreExplicit { restoreVal = *res }
	zh := installer.IsChineseLocale(config.Load("").Language)
	logsInfo := installer.DiscoverPluginLogs()
	deleteLogs := false
	switch {
	case wantDeleteLogs: deleteLogs = true
	case *keepLogs: deleteLogs = false
	case *yesLong || *yesShort: deleteLogs = true
	case len(logsInfo.Files) > 0 && !*js && (isTTY(stdin, stdout) || os.Getenv("AGY_HUD_FORCE_PROMPT") == "1"):
		logTarget := cmp.Or(logsInfo.Dir, core.DataDir())
		if zh {
			_, _ = fmt.Fprintf(stdout, "? 检测到插件日志文件 (%s, %d 个文件, %s)，是否一并删除？[y/N]: ", logTarget, len(logsInfo.Files), render.FormatBytes(logsInfo.TotalBytes))
		} else {
			_, _ = fmt.Fprintf(stdout, "? Found plugin log files (%s, %d file(s), %s). Delete logs as well? [y/N]: ", logTarget, len(logsInfo.Files), render.FormatBytes(logsInfo.TotalBytes))
		}
		ans, _ := bufio.NewReader(stdin).ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(ans)) {
		case "y", "yes", "是", "确认": deleteLogs = true
		}
	}
	rep, err := installer.CleanUninstall(installer.CleanUninstallOptions{RestorePrevious: restoreVal, DeleteLogs: deleteLogs})
	if err != nil { return failCmd(stderr, "uninstall", err) }
	if *js { return encJSON(stdout, rep) }
	if zh {
		if !rep.WasInstalled && len(rep.RemovedPaths) == 0 && !rep.LogsDeleted && !rep.LogsKept {
			_, _ = fmt.Fprintln(stdout, "未检测到已安装的 antigravity-hud 插件或落盘文件（无需清理）。"); return 0
		}
		_, _ = fmt.Fprintln(stdout, "✓ 已完成 Antigravity HUD 纯净卸载")
		if rep.PluginDirRemoved { _, _ = fmt.Fprintf(stdout, "  插件目录: 已删除 %s\n", rep.PluginDir) }
		if rep.RestoredPrevious { _, _ = fmt.Fprintf(stdout, "  状态栏:   已恢复原有 statusLine (%s)\n", rep.RestoredCommand) } else if rep.RemovedCommand != "" { _, _ = fmt.Fprintf(stdout, "  状态栏:   已移除 statusLine（保留其余 %d 项用户配置）\n", rep.PreservedKeysCount) }
		if len(rep.ShellHooksRemoved) > 0 { _, _ = fmt.Fprintf(stdout, "  Shell 钩子: 已清理 %d 处 (%s)\n", len(rep.ShellHooksRemoved), strings.Join(rep.ShellHooksRemoved, ", ")) }
		if len(rep.BinLinksRemoved) > 0 { _, _ = fmt.Fprintf(stdout, "  PATH 入口: 已删除 %s\n", strings.Join(rep.BinLinksRemoved, ", ")) }
		if len(rep.OSHandlersRemoved) > 0 { _, _ = fmt.Fprintf(stdout, "  系统协议: 已移除 %d 项\n", len(rep.OSHandlersRemoved)) }
		if rep.DataDirRemoved { _, _ = fmt.Fprintf(stdout, "  插件数据: 已彻底删除 %s\n", rep.DataDir) } else if rep.LogsKept { _, _ = fmt.Fprintf(stdout, "  插件数据: 已删除全部配置/缓存/状态，仅保留日志目录 %s\n", rep.PreservedLogDir) }
		if rep.LogsDeleted { _, _ = fmt.Fprintf(stdout, "  日志文件: 已按确认删除 (%d 个文件, %s)\n", len(rep.LogFiles), render.FormatBytes(rep.LogBytes)) } else if rep.LogsKept { _, _ = fmt.Fprintf(stdout, "  日志文件: 已保留 (%d 个文件, %s -> %s)\n", len(rep.LogFiles), render.FormatBytes(rep.LogBytes), rep.PreservedLogDir) } else { _, _ = fmt.Fprintln(stdout, "  日志文件: 无落盘日志") }
		return 0
	}
	if !rep.WasInstalled && len(rep.RemovedPaths) == 0 && !rep.LogsDeleted && !rep.LogsKept {
		_, _ = fmt.Fprintln(stdout, "antigravity-hud was not installed (no plugin files found)."); return 0
	}
	_, _ = fmt.Fprintln(stdout, "✓ Cleanly uninstalled Antigravity HUD")
	if rep.PluginDirRemoved { _, _ = fmt.Fprintf(stdout, "  Plugin:   removed %s\n", rep.PluginDir) }
	if rep.RestoredPrevious { _, _ = fmt.Fprintf(stdout, "  Settings: restored previous statusLine (%s) in %s\n", rep.RestoredCommand, rep.SettingsPath) } else if rep.RemovedCommand != "" { _, _ = fmt.Fprintf(stdout, "  Settings: removed statusLine from %s (%d user keys preserved)\n", rep.SettingsPath, rep.PreservedKeysCount) }
	if len(rep.ShellHooksRemoved) > 0 { _, _ = fmt.Fprintf(stdout, "  Hooks:    removed %d shell hook(s) (%s)\n", len(rep.ShellHooksRemoved), strings.Join(rep.ShellHooksRemoved, ", ")) }
	if len(rep.BinLinksRemoved) > 0 { _, _ = fmt.Fprintf(stdout, "  PATH:     removed %s\n", strings.Join(rep.BinLinksRemoved, ", ")) }
	if len(rep.OSHandlersRemoved) > 0 { _, _ = fmt.Fprintf(stdout, "  Handlers: removed %d OS link handler(s)\n", len(rep.OSHandlersRemoved)) }
	if rep.DataDirRemoved { _, _ = fmt.Fprintf(stdout, "  Data:     removed %s\n", rep.DataDir) } else if rep.LogsKept { _, _ = fmt.Fprintf(stdout, "  Data:     removed all configs/caches/state; kept logs in %s\n", rep.PreservedLogDir) }
	if rep.LogsDeleted { _, _ = fmt.Fprintf(stdout, "  Logs:     deleted (%d file(s), %s)\n", len(rep.LogFiles), render.FormatBytes(rep.LogBytes)) } else if rep.LogsKept { _, _ = fmt.Fprintf(stdout, "  Logs:     preserved (%d file(s), %s in %s)\n", len(rep.LogFiles), render.FormatBytes(rep.LogBytes), rep.PreservedLogDir) } else { _, _ = fmt.Fprintln(stdout, "  Logs:     none found") }
	return 0
}
func runDoctor(args []string, stdout, stderr io.Writer) int { fs := flag.NewFlagSet("doctor", flag.ContinueOnError); fs.SetOutput(stderr); js := fs.Bool("json", false, ""); if _, e := parseInterspersedFlags(fs, args); e != nil { return 1 }; rep, err := installer.Doctor(); if err != nil { return failCmd(stderr, "doctor", err) }; if *js { _ = encJSON(stdout, rep) } else { _, _ = fmt.Fprint(stdout, installer.FormatDoctorReport(rep)) }; if !rep.Healthy { return 1 }; return 0 }
func runSetupLinks(args []string, stdout, stderr io.Writer) int { fs := flag.NewFlagSet("setup-links", flag.ContinueOnError); fs.SetOutput(stderr); bin, out, tos, reg, js := fs.String("bin", "", ""), fs.String("out", "", ""), fs.String("os", "", ""), fs.Bool("register", false, ""), fs.Bool("json", false, ""); if _, e := parseInterspersedFlags(fs, args); e != nil { return 1 }; rep, err := installer.SetupOSLinksWithOptions(installer.LinksSetupOptions{BinPath: *bin, OutputDir: *out, TargetOS: *tos, RegisterWithOS: *reg}); if err != nil { return failCmd(stderr, "setup-links", err) }; if *js { return encJSON(stdout, rep) }; _, _ = fmt.Fprintf(stdout, "✓ Generated %d integration files in %s\n", len(rep.GeneratedFiles), rep.IntegrationsDir); return 0 }
func runUpdate(ctx context.Context, args []string, stdout, stderr io.Writer) int { fs := flag.NewFlagSet("update", flag.ContinueOnError); fs.SetOutput(stderr); chk, ver, mn, frc, repo, js := fs.Bool("check", false, ""), fs.String("version", "", ""), fs.Bool("main", false, ""), fs.Bool("force", false, ""), fs.String("repo", "", ""), fs.Bool("json", false, ""); pos, err := parseInterspersedFlags(fs, args); if err != nil { if errors.Is(err, flag.ErrHelp) { return 0 }; return 1 }; if len(pos) > 0 { return failCmd(stderr, "update", fmt.Errorf("unexpected args: %s", strings.Join(pos, " "))) }; res, err := updater.Run(ctx, updater.Options{Repo: strings.TrimSpace(*repo), CheckOnly: *chk, Version: strings.TrimSpace(*ver), Main: *mn, Force: *frc}); if err != nil { return failCmd(stderr, "update", err) }; if *js { enc := json.NewEncoder(stdout); enc.SetIndent("", "  "); _ = enc.Encode(res); return 0 }; _, _ = fmt.Fprintf(stdout, "✓ %s\n  Repo: %s (%s) Current: v%s Target: v%s\n", res.Message, res.Repo, res.Source, res.CurrentVersion, res.TargetVersion); return 0 }
func isNonInteractiveAgyArgs(args []string) bool { fp := ""; for _, r := range args { a := strings.TrimSpace(r); if a == "" { continue }; if a == "-p" || a == "--print" || a == "-h" || a == "--help" || a == "-v" || a == "--version" || strings.HasPrefix(a, "--print=") || strings.HasPrefix(a, "-p=") { return true }; if fp == "" && !strings.HasPrefix(a, "-") { fp = strings.ToLower(a) } }; switch fp { case "plugin", "plugins", "conversations", "usage", "acp", "auth", "login", "logout", "doctor", "version", "help", "agent", "agents", "changelog", "install", "mcp", "mic-serve", "models", "remote-control", "update": return true }; return false }
func injectAltScreenArgs(goos string, args []string, getenv func(string) string, settingsPath string) []string {
	if getenv == nil { getenv = os.Getenv }
	ov := strings.ToLower(strings.TrimSpace(getenv("AGY_HUD_ALTSCREEN")))
	if ov == "0" || ov == "false" || ov == "never" || ov == "off" { return args }
	force := ov == "1" || ov == "true" || ov == "always" || ov == "on"
	isWarp := strings.EqualFold(strings.TrimSpace(getenv("TERM_PROGRAM")), "WarpTerminal") || strings.TrimSpace(getenv("WARP_IS_LOCAL_SHELL_SESSION")) != "" || strings.TrimSpace(getenv("WARP_TERMINAL_SESSION_UUID")) != ""
	// ConPTY hosts can lose mouse reporting after main-buffer scrolling.
	if !force && !isWarp && goos != "windows" { return args }
	for _, a := range args { if t := strings.TrimSpace(a); t == "--settings" || strings.HasPrefix(t, "--settings=") { return args } }
	if !force && strings.TrimSpace(settingsPath) != "" {
		var m map[string]any
		if core.ReadJSONSafe(settingsPath, &m) == nil {
			if v, ok := m["altScreenMode"].(string); ok {
				switch strings.ToLower(strings.TrimSpace(v)) {
				case "never", "off", "false", "always": return args
				}
			}
		}
	}
	out := make([]string, 0, len(args)+2)
	out = append(out, "--settings", `{"altScreenMode":"always"}`)
	return append(out, args...)
}
func collectWrapForwardEnv() [][2]string { var out [][2]string; for _, e := range os.Environ() { k, v, ok := strings.Cut(e, "="); if !ok || v == "" || k == "" || k == "AGY_HUD_DOCK_ACTIVE" || k == "AGY_HUD_WRAP_ID" { continue }; switch k { case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "all_proxy", "no_proxy", "PATH", "COLORTERM", "TERM_PROGRAM", "SECURITYSESSIONID", "SSH_AUTH_SOCK": out = append(out, [2]string{k, v}); continue }; for _, p := range []string{"GEMINI_", "GOOGLE_", "ANTIGRAVITY_", "CLOUDSDK_"} { if strings.HasPrefix(k, p) { out = append(out, [2]string{k, v}); break } } }; slices.SortFunc(out, func(a, b [2]string) int { return strings.Compare(a[0], b[0]) }); return out }
func windowsAgyNames(pathext string) []string {
	out, seen := []string{"agy.exe", "agy.cmd", "agy.bat"}, map[string]struct{}{".exe": {}, ".cmd": {}, ".bat": {}}
	for _, raw := range strings.Split(pathext, ";") { if ext := strings.ToLower(strings.TrimSpace(raw)); len(ext) > 1 && ext[0] == '.' { if _, ok := seen[ext]; !ok { seen[ext] = struct{}{}; out = append(out, "agy"+ext) } } }; return append(out, "agy")
}
func resolveAgyBinary(self, goos string) string {
	same := func(a, b string) bool { if a == "" || b == "" { return false }; ca, cb := filepath.Clean(a), filepath.Clean(b); if ca == cb || (goos == "windows" && strings.EqualFold(ca, cb)) { return true }; ia, ea := os.Stat(a); ib, eb := os.Stat(b); return ea == nil && eb == nil && os.SameFile(ia, ib) }
	if eb := strings.TrimSpace(os.Getenv("AGY_BIN")); eb != "" { c := core.ExpandHome(eb); if !strings.ContainsAny(c, `/\`) { if p, e := exec.LookPath(c); e == nil { c = p } }; if !same(c, self) { return c } }
	names := []string{"agy"}; if goos == "windows" { names = windowsAgyNames(os.Getenv("PATHEXT")) }; for _, nm := range names { if p, e := exec.LookPath(nm); e == nil && !same(p, self) { return p } }
	dirs, home := filepath.SplitList(os.Getenv("PATH")), core.HomeDir()
	if goos == "windows" {
		if up := strings.TrimSpace(os.Getenv("USERPROFILE")); up != "" { dirs = append(dirs, filepath.Join(up, ".local", "bin"), filepath.Join(up, "scoop", "shims")) }
		dirs = append(dirs, filepath.Join(home, ".local", "bin"))
		if la := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); la != "" { dirs = append(dirs, filepath.Join(la, "agy", "bin"), filepath.Join(la, "Programs", "Antigravity"), filepath.Join(la, "Programs", "agy"), filepath.Join(la, "Antigravity"), filepath.Join(la, "Microsoft", "WinGet", "Links"), filepath.Join(la, "bin"), la) }
		if ad := strings.TrimSpace(os.Getenv("APPDATA")); ad != "" { dirs = append(dirs, filepath.Join(ad, "npm")) }
	} else { dirs = append(dirs, filepath.Join(home, ".local", "bin"), "/opt/homebrew/bin", "/usr/local/bin") }
	for _, d := range dirs { if d = strings.TrimSpace(d); d != "" { for _, nm := range names { if c := filepath.Join(d, nm); func() bool { i, e := os.Stat(c); return e == nil && !i.IsDir() && !same(c, self) }() { return c } } } }; return ""
}
func runWrap(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	self := installer.ResolveBinaryPath(""); if e, err := os.Executable(); err == nil && e != "" && !isTestExecutable(e) { self = filepath.Clean(e) }
	agy := resolveAgyBinary(self, runtime.GOOS); if agy == "" { return failCmd(stderr, "wrap", errors.New("could not find 'agy' binary")) }
	execDirect := func() int { c := exec.CommandContext(ctx, agy, args...); c.Stdin, c.Stdout, c.Stderr = stdin, stdout, stderr; sig := make(chan os.Signal, 1); signal.Notify(sig, os.Interrupt); defer signal.Stop(sig); if err := c.Run(); err != nil { var ee *exec.ExitError; if errors.As(err, &ee) { return ee.ExitCode() }; return failCmd(stderr, "wrap", err) }; return 0 }
	if os.Getenv("AGY_HUD_PTY_ACTIVE") == "1" || os.Getenv("AGY_HUD_DOCK_ACTIVE") == "1" || !isTTY(stdin, stdout) || isNonInteractiveAgyArgs(args) { return execDirect() }
	ptyArgs := injectAltScreenArgs(runtime.GOOS, args, os.Getenv, core.SettingsJSONPath())
	wid := fmt.Sprintf("agy-pty-%d", os.Getpid()); md := func(out io.Writer) actions.ActionDeps { d := buildActionDeps(out); d.DisableSIGWINCH, d.PreviewClipboard, d.OpenMediaViewer = true, nil, nil; return d }
	runModal := func(mc context.Context, sid string, tab int, in io.Reader, out io.Writer) error { return dashboard.Run(mc, dashboard.Options{SessionID: sid, InitialTab: tab, RenderPreviewFunc: render.Render, ThumbnailRenderFunc: thumbRender, OpenMediaViewerFunc: makeDashboardMediaOpener(mc, out), SaveConfigFunc: config.SaveUserConfig, ActionDeps: md(out), In: in, Out: out}) }
	code, err := ptywrap.Run(ctx, ptywrap.Options{AgyBin: agy, Args: ptyArgs, WrapID: wid, Stdin: stdin, Stdout: stdout, Stderr: stderr, ActionDeps: md(stdout), RunDashboardModal: func(mc context.Context, sid string, in io.Reader, out io.Writer) error { return runModal(mc, sid, 0, in, out) }, RunDashboardModalWithTab: runModal, RunMediaViewerModal: func(mc context.Context, sid, tid string, in io.Reader, out io.Writer) error { return imgviewer.Run(mc, imgviewer.Options{SessionID: sid, InitialTargetID: tid, ActionDeps: md(out), In: in, Out: out}) }, StageClipboardPaste: media.StageClipboard, StageClipboardFilePaste: media.StageClipboardMatchingBasename, StageFilePaste: func(cid, p string) (*core.StagedMediaItem, error) { return media.StageFile(cid, p, "pasted") }, ConsumeStagedForSubmit: func(cid string) ([]string, error) { return media.ArchiveStagedForNativeSubmitWithWrap(cid, wid) }})
	if err != nil { var oe *ptywrap.OpenError; if errors.As(err, &oe) || errors.Is(err, ptywrap.ErrUnsupported) { return execDirect() }; return failCmd(stderr, "wrap", err) }; return code
}
func runBench(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError); fs.SetOutput(stderr); runs, iters, warm, pr, bo, inOnly, js := fs.Int("runs", 50, ""), fs.Int("iterations", 0, ""), fs.Int("warmup", 3, ""), fs.String("preset", "standard", ""), fs.String("bin", "", ""), fs.Bool("in-process-only", false, ""), fs.Bool("json", false, "")
	if _, e := parseInterspersedFlags(fs, args); e != nil { return 1 }; if *iters > 0 { *runs = *iters }; n, w := max(*runs, 1), max(*warm, 0)
	if os.MkdirAll(core.CacheDir(), 0o700) != nil { if td, e := os.MkdirTemp("", "agy-bench-*"); e == nil { prev, had := os.LookupEnv("AGY_HUD_DATA_DIR"); _ = os.Setenv("AGY_HUD_DATA_DIR", td); defer func() { if had { _ = os.Setenv("AGY_HUD_DATA_DIR", prev) } else { _ = os.Unsetenv("AGY_HUD_DATA_DIR") }; _ = os.RemoveAll(td) }() } }
	wd, _ := os.Getwd(); if wd == "" { wd = "." }; cfg := core.ApplyPreset(config.Load(wd), core.NormalizePreset(*pr)); gp := telemetry.CollectGitSummary(ctx, wd, nil, cfg); br := gp.Branch; if br == "" { br = "main" }
	up, rp, rf, rs := 38.4, 61.6, float32(0.82), int64(13200); st := core.StatusLineData{CWD: wd, SessionID: "bench-session", ConversationID: "bench-conv", Model: &core.StatusLineModelInfo{ID: "gemini-3-1-pro", DisplayName: "Gemini 3.1 Pro", Effort: "high"}, Workspace: &core.StatusLineWorkspace{CurrentDir: wd, ProjectDir: wd}, ContextWindow: &core.StatusLineContext{ContextWindowSize: 1_000_000, UsedPercentage: &up, RemainingPercentage: &rp, CurrentUsage: &core.StatusLineCurrentUsage{InputTokens: 42_000, CacheReadInputTokens: 334_000, OutputTokens: 8_400}}, Quota: map[string]core.StatusLineQuotaBucket{"default": {RemainingFraction: &rf, ResetInSeconds: &rs}}, AgentState: "working", VCS: &core.StatusLineVCS{Type: "git", Branch: br, Dirty: gp.Dirty}, CycleMode: "auto", TerminalWidth: 128, Cost: &core.StatusLineCost{TotalUSD: 0.14, SubagentUSD: 0.04}}; pl, _ := json.Marshal(st)
	stats := func(name string, xs []float64) BenchStats { slices.Sort(xs); sum := 0.0; for _, x := range xs { sum += x }; pct := func(p float64) float64 { return xs[min(max(int(float64(len(xs)-1)*p), 0), len(xs)-1)] }; return BenchStats{Name: name, Runs: len(xs), MinMs: xs[0], MeanMs: sum / float64(len(xs)), P50Ms: pct(0.50), P95Ms: pct(0.95), P99Ms: pct(0.99), MaxMs: xs[len(xs)-1]} }
	for i := 0; i < w; i++ { sn, _ := telemetry.CollectSnapshot(ctx, &st, cfg); _ = render.Render(sn) }; xs := make([]float64, 0, n); for i := 0; i < n; i++ { t0 := time.Now(); sn, _ := telemetry.CollectSnapshot(ctx, &st, cfg); if len(render.Render(sn).Text) == 0 { return failCmd(stderr, "bench", errors.New("empty render")) }; xs = append(xs, float64(time.Since(t0).Nanoseconds())/1e6) }
	rep := BenchReport{Preset: string(cfg.Preset), InProcess: stats("in-process (CollectSnapshot + Render)", xs)}
	if !*inOnly {
		bc := strings.TrimSpace(*bo); if bc == "" { if e, err := os.Executable(); err == nil && !isTestExecutable(e) { bc = e } else { bc = installer.ResolveBinaryPath("") } }
		if i, e := os.Stat(bc); e == nil && !i.IsDir() { rep.BinaryPath = bc; env := append(os.Environ(), "AGY_HUD_PRESET="+string(cfg.Preset), "AGY_HUD_DISABLE_BG_REFRESH=1"); shCmd := "'" + strings.ReplaceAll(bc, "'", `'\''`) + "' render"; measure := func(name string, mk func() *exec.Cmd) (*BenchStats, bool) { for i := 0; i < w; i++ { c := mk(); c.Env, c.Stdin = env, bytes.NewReader(pl); _, _ = c.Output() }; ys := make([]float64, 0, n); for i := 0; i < n; i++ { t0 := time.Now(); c := mk(); c.Env, c.Stdin = env, bytes.NewReader(pl); o, err := c.Output(); if err != nil || len(bytes.TrimSpace(o)) == 0 { return nil, false }; ys = append(ys, float64(time.Since(t0).Nanoseconds())/1e6) }; s := stats(name, ys); return &s, true }; var ok bool; if rep.DirectExec, ok = measure("direct exec (antigravity-hud render)", func() *exec.Cmd { return exec.CommandContext(ctx, bc, "render") }); !ok { return failCmd(stderr, "bench", errors.New("direct exec failed")) }; if runtime.GOOS != "windows" { if rep.Subprocess, ok = measure("subprocess (sh -c 'antigravity-hud render')", func() *exec.Cmd { return exec.CommandContext(ctx, "/bin/sh", "-c", shCmd) }); !ok { return failCmd(stderr, "bench", errors.New("subprocess failed")) } } }
	}
	if *js { return encJSON(stdout, rep) }; _, _ = fmt.Fprintf(stdout, "Antigravity HUD v%s — Latency Benchmark (%d runs, preset=%s)\n%s\n", core.Version, n, rep.Preset, strings.Repeat("─", 78))
	prRow := func(s BenchStats) { _, _ = fmt.Fprintf(stdout, "  %-44s\n    min: %6.3f ms │ mean: %6.3f ms │ p50: %6.3f ms │ p95: %6.3f ms │ p99: %6.3f ms │ max: %6.3f ms\n", s.Name, s.MinMs, s.MeanMs, s.P50Ms, s.P95Ms, s.P99Ms, s.MaxMs) }
	prRow(rep.InProcess); if rep.DirectExec != nil { prRow(*rep.DirectExec) }; if rep.Subprocess != nil { prRow(*rep.Subprocess) }; return 0
}
