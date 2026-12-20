package installer

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

type PluginLogsInfo struct {
	Dir        string   `json:"dir"`
	Files      []string `json:"files,omitempty"`
	TotalBytes int64    `json:"total_bytes"`
}

type CleanUninstallOptions struct {
	RestorePrevious  bool
	DeleteLogs       bool
	SkipAgyPluginCLI bool
	ExecutablePath   string
}

type CleanUninstallReport struct {
	SettingsPath         string   `json:"settings_path"`
	WasInstalled         bool     `json:"was_installed"`
	RemovedCommand       string   `json:"removed_command,omitempty"`
	RestoredPrevious     bool     `json:"restored_previous"`
	RestoredCommand      string   `json:"restored_command,omitempty"`
	PreservedKeysCount   int      `json:"preserved_keys_count"`
	AgyPluginUninstalled bool     `json:"agy_plugin_uninstalled"`
	PluginDir            string   `json:"plugin_dir"`
	PluginDirRemoved     bool     `json:"plugin_dir_removed"`
	DataDir              string   `json:"data_dir"`
	DataDirRemoved       bool     `json:"data_dir_removed"`
	ShellHooksRemoved    []string `json:"shell_hooks_removed,omitempty"`
	BinLinksRemoved      []string `json:"bin_links_removed,omitempty"`
	OSHandlersRemoved    []string `json:"os_handlers_removed,omitempty"`
	RemovedPaths         []string `json:"removed_paths,omitempty"`
	LogFiles             []string `json:"log_files,omitempty"`
	LogBytes             int64    `json:"log_bytes"`
	LogsDeleted          bool     `json:"logs_deleted"`
	LogsKept             bool     `json:"logs_kept"`
	PreservedLogDir      string   `json:"preserved_log_dir,omitempty"`
	DeferredCleanup      bool     `json:"deferred_cleanup,omitempty"`
}

var deferredTmpSeq atomic.Uint64

func IsChineseLocale(cfgLang string) bool {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfgLang)), "zh") {
		return true
	}
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANGUAGE", "LANG"} {
		if strings.Contains(strings.ToLower(strings.TrimSpace(os.Getenv(k))), "zh") {
			return true
		}
	}
	return windowsSystemIsChinese()
}

func isPluginLogFileName(name string) bool {
	lo := strings.ToLower(strings.TrimSpace(name))
	return strings.HasSuffix(lo, ".log") || strings.HasSuffix(lo, ".jsonl")
}

func DiscoverPluginLogs() PluginLogsInfo {
	info := PluginLogsInfo{Dir: core.LogsDir()}
	seen := map[string]struct{}{}
	isWin := runtime.GOOS == "windows"
	addFile := func(p string, sz int64) {
		c := filepath.Clean(p)
		k := pathMapKey(c, isWin)
		if _, ok := seen[k]; ok {
			return
		}
		seen[k] = struct{}{}
		info.Files = append(info.Files, c)
		info.TotalBytes += max(sz, 0)
	}
	if isDirPath(info.Dir) {
		_ = filepath.WalkDir(info.Dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if fi, se := d.Info(); se == nil && fi.Mode().IsRegular() {
				addFile(p, fi.Size())
			}
			return nil
		})
	}
	for _, dir := range []string{core.DataDir(), filepath.Dir(core.SecondaryUserConfigPath())} {
		es, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range es {
			if e.IsDir() || !isPluginLogFileName(e.Name()) {
				continue
			}
			if fi, se := e.Info(); se == nil && fi.Mode().IsRegular() {
				addFile(filepath.Join(dir, e.Name()), fi.Size())
			}
		}
	}
	slices.Sort(info.Files)
	if len(info.Files) > 0 && !isDirPath(info.Dir) {
		info.Dir = filepath.Dir(info.Files[0])
	}
	return info
}

func isSafePluginInstallDir(plugDir string) bool {
	plugDir = strings.TrimSpace(plugDir)
	if plugDir == "" {
		return false
	}
	clean := filepath.Clean(plugDir)
	if clean == "." || clean == string(filepath.Separator) || clean == filepath.Clean(core.HomeDir()) {
		return false
	}
	norm := strings.ToLower(filepath.ToSlash(clean))
	if isDirPath(filepath.Join(clean, ".git")) && isRegularFile(filepath.Join(clean, "go.mod")) && !strings.Contains(norm, "/plugins/") {
		return false
	}
	return true
}

func isInsideGitCheckout(p string) bool {
	d := filepath.Dir(filepath.Clean(p))
	for i := 0; i < 64; i++ {
		if _, e := os.Stat(filepath.Join(d, ".git")); e == nil {
			return true
		}
		q := filepath.Dir(d)
		if q == d {
			break
		}
		d = q
	}
	return false
}

func stopActiveDockProcesses() {
	sd := core.SessionStateDir()
	es, err := os.ReadDir(sd)
	if err != nil {
		return
	}
	self := os.Getpid()
	for _, e := range es {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "dock-") || !strings.HasSuffix(e.Name(), ".pid") {
			continue
		}
		fp := filepath.Join(sd, e.Name())
		raw, _ := os.ReadFile(fp)
		pid, pe := strconv.Atoi(strings.TrimSpace(string(raw)))
		if pe != nil || pid <= 0 {
			pid, _ = strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(e.Name(), "dock-"), ".pid"))
		}
		if pid > 1 && pid != self {
			if proc, err := os.FindProcess(pid); err == nil && proc != nil {
				_ = proc.Kill()
			}
		}
		_ = os.Remove(fp)
	}
}

func findAgyForPluginCLI(selfExe string) string {
	isWin := runtime.GOOS == "windows"
	notSelf := func(p string) bool {
		if strings.TrimSpace(p) == "" {
			return false
		}
		if selfExe != "" && samePath(resolveExistingPath(p), resolveExistingPath(selfExe), isWin) {
			return false
		}
		return isRegularFile(p)
	}
	if e := strings.TrimSpace(os.Getenv("ANTIGRAVITY_AGENTAPI_EXE")); e != "" {
		if ex := core.ExpandHome(e); notSelf(ex) {
			return ex
		}
	}
	names := []string{"agy"}
	if isWin {
		names = []string{"agy.exe", "agy.cmd", "agy.bat", "agy"}
	}
	for _, nm := range names {
		if p, err := exec.LookPath(nm); err == nil && notSelf(p) {
			return p
		}
	}
	home := core.HomeDir()
	cands := []string{
		filepath.Join(home, ".local", "bin", "agy"),
		filepath.Join(home, ".local", "bin", "agy.exe"),
		"/opt/homebrew/bin/agy",
		"/usr/local/bin/agy",
	}
	if isWin {
		if la := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); la != "" {
			cands = append(cands, filepath.Join(la, "agy", "bin", "agy.exe"), filepath.Join(la, "Programs", "Antigravity", "agy.exe"), filepath.Join(la, "Programs", "agy", "agy.exe"))
		}
	}
	for _, c := range cands {
		if notSelf(c) {
			return c
		}
	}
	return ""
}

func removeAllPathLinks(goos string) []string {
	isWin, ov := goos == "windows", strings.TrimSpace(os.Getenv("AGY_HUD_BIN_LINK_DIR"))
	binName := core.PluginName
	if isWin {
		binName += ".exe"
	}
	home, lb := core.HomeDir(), filepath.Join(core.HomeDir(), ".local", "bin")
	homeR := resolveExistingPath(home)
	var cands []string
	seen := map[string]struct{}{}
	addDir := func(d string) {
		d = filepath.Clean(core.ExpandHome(d))
		if d == "" || !filepath.IsAbs(d) {
			return
		}
		r := pathMapKey(resolveExistingPath(d), isWin)
		if _, ok := seen[r]; !ok {
			seen[r] = struct{}{}
			cands = append(cands, d)
		}
	}
	if ov != "" {
		d := filepath.Clean(core.ExpandHome(ov))
		if !filepath.IsAbs(d) {
			if abs, e := filepath.Abs(d); e == nil {
				d = abs
			}
		}
		addDir(d)
	} else {
		addDir(lb)
		for _, p := range filepath.SplitList(os.Getenv("PATH")) {
			if d := filepath.Clean(core.ExpandHome(p)); d != "" && filepath.IsAbs(d) && pathWithinDir(d, home) && !samePath(resolveExistingPath(d), homeR, isWin) {
				addDir(d)
			}
		}
	}
	var removed []string
	for _, d := range cands {
		lp := filepath.Join(d, binName)
		if i, e := os.Lstat(lp); e == nil && i.Mode()&os.ModeSymlink != 0 {
			if t, re := os.Readlink(lp); re == nil && isHudSymlinkTarget(t) && os.Remove(lp) == nil {
				removed = append(removed, lp)
			}
		}
		if sp := cmdShimPath(d); isHudCmdShim(sp) && os.Remove(sp) == nil {
			removed = append(removed, sp)
		}
	}
	return removed
}

func removeAllShellHooks(goos string) ([]string, error) {
	var removed []string
	for _, spec := range shellHookTargets(true, goos) {
		upd, err := manageShellHook(spec, true)
		if err != nil {
			return removed, fmt.Errorf("installer: remove shell hook %s: %w", spec.path, err)
		}
		if upd {
			removed = append(removed, spec.path)
		}
	}
	return removed, nil
}

func removeTreeWithWinFallback(target string, deferred *[]string) bool {
	target = strings.TrimSpace(target)
	if target == "" {
		return false
	}
	if _, err := os.Lstat(target); os.IsNotExist(err) {
		return false
	}
	if os.RemoveAll(target) == nil {
		return true
	}
	if runtime.GOOS == "windows" {
		var files []string
		var dirs []string
		_ = filepath.WalkDir(target, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				dirs = append(dirs, p)
			} else {
				files = append(files, p)
			}
			return nil
		})
		for _, f := range files {
			if os.Remove(f) == nil {
				continue
			}
			tmp := filepath.Join(os.TempDir(), fmt.Sprintf(".agy-hud-del-%d-%d.tmp", os.Getpid(), deferredTmpSeq.Add(1)))
			if os.Rename(f, tmp) == nil {
				*deferred = append(*deferred, tmp)
			} else {
				*deferred = append(*deferred, f)
			}
		}
		for i := len(dirs) - 1; i >= 0; i-- {
			_ = os.Remove(dirs[i])
		}
		_ = os.RemoveAll(target)
		if _, err := os.Lstat(target); err == nil {
			*deferred = append(*deferred, target)
		}
	}
	_, err := os.Lstat(target)
	return os.IsNotExist(err)
}

func spawnWindowsDeferredCleanup(paths []string) bool {
	if runtime.GOOS != "windows" || len(paths) == 0 {
		return false
	}
	var cmds []string
	seen := map[string]struct{}{}
	for _, raw := range paths {
		p := filepath.Clean(strings.TrimSpace(raw))
		if p == "" || strings.ContainsAny(p, "\"\r\n&|<>^%") {
			continue
		}
		k := strings.ToLower(p)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		if info, err := os.Lstat(p); err == nil && info.IsDir() {
			cmds = append(cmds, `rmdir /s /q "`+p+`" >nul 2>&1`)
		} else {
			cmds = append(cmds, `del /f /q "`+p+`" >nul 2>&1`)
		}
	}
	if len(cmds) == 0 {
		return false
	}
	comspec := strings.TrimSpace(os.Getenv("ComSpec"))
	if comspec == "" {
		comspec = "cmd.exe"
	}
	line := "ping -n 2 127.0.0.1 >nul 2>&1 & " + strings.Join(cmds, " & ")
	c := exec.Command(comspec, "/d", "/c", line)
	c.Dir = os.TempDir()
	core.ConfigureBackgroundCmd(c)
	if c.Start() == nil && c.Process != nil {
		_ = c.Process.Release()
		return true
	}
	return false
}

func removeOSLinkHandlersForClean() []string {
	var removed []string
	macApp := filepath.Join(core.DataDir(), "integrations", "AntigravityHUDHandler.app")
	if isDirPath(macApp) {
		if runtime.GOOS == "darwin" && os.Getenv("AGY_HUD_SKIP_OS_REGISTER") != "1" {
			const lsReg = "/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"
			if isExecutableFile(lsReg) {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				_ = exec.CommandContext(ctx, lsReg, "-u", macApp).Run()
				cancel()
			}
		}
		if os.RemoveAll(macApp) == nil {
			removed = append(removed, macApp)
		}
	}
	xdgData := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
	if xdgData == "" {
		xdgData = filepath.Join(core.HomeDir(), ".local", "share")
	} else {
		xdgData = core.ExpandHome(xdgData)
	}
	deskCands := []string{
		filepath.Join(xdgData, "applications", "antigravity-hud-handler.desktop"),
		filepath.Join(core.HomeDir(), ".local", "share", "applications", "antigravity-hud-handler.desktop"),
		filepath.Join(core.DataDir(), "integrations", "antigravity-hud-handler.desktop"),
	}
	seen := map[string]struct{}{}
	for _, dp := range deskCands {
		c := filepath.Clean(dp)
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		if isRegularFile(c) && os.Remove(c) == nil {
			removed = append(removed, c)
		}
	}
	return removed
}

func CleanUninstall(opts CleanUninstallOptions) (*CleanUninstallReport, error) {
	plugDir, dataDir, sp := core.PluginInstallDir(), core.DataDir(), core.SettingsJSONPath()
	rep := &CleanUninstallReport{SettingsPath: sp, PluginDir: plugDir, DataDir: dataDir}
	autoInstallCache.Store(nil)

	// 1. Release CWD if inside plugin or data directory so NTFS never blocks removal.
	if wd, err := os.Getwd(); err == nil && wd != "" {
		if pathWithinDir(wd, plugDir) || pathWithinDir(wd, dataDir) {
			_ = os.Chdir(os.TempDir())
		}
	}

	// 2. Snapshot backup statusLine and logs metadata, stop active docks, and notify sessions before wiping state/.
	var prevBackup PreviousStatusLineBackup
	hasPrevBackup := false
	if opts.RestorePrevious {
		if ex, be := readJSONPreserve(PreviousStatusLineBackupPath(), &prevBackup); be == nil && ex && len(prevBackup.StatusLine) > 0 && !isAntigravityHudCommand(prevBackup.Command) {
			hasPrevBackup = true
		}
	}
	logsInfo := DiscoverPluginLogs()
	rep.LogFiles, rep.LogBytes = logsInfo.Files, logsInfo.TotalBytes
	stopActiveDockProcesses()
	NotifyActiveSessions()

	var deferred []string
	appendRemoved := func(p string) {
		p = filepath.Clean(strings.TrimSpace(p))
		if p != "" && !slices.Contains(rep.RemovedPaths, p) {
			rep.RemovedPaths = append(rep.RemovedPaths, p)
		}
	}

	// 3. Unregister plugin via `agy plugin uninstall` (with auto-install disabled) and remove plugin bundle + staging siblings.
	exe := strings.TrimSpace(opts.ExecutablePath)
	if exe == "" {
		if e, err := os.Executable(); err == nil {
			exe = strings.TrimSpace(e)
		}
	}
	plugExisted := isDirPath(plugDir)
	if plugExisted && isSafePluginInstallDir(plugDir) {
		rep.WasInstalled = true
		if !opts.SkipAgyPluginCLI && os.Getenv("AGY_HUD_SKIP_AGY_UNINSTALL") != "1" {
			if agyBin := findAgyForPluginCLI(exe); agyBin != "" {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				cmd := exec.CommandContext(ctx, agyBin, "plugin", "uninstall", core.PluginName)
				cmd.Env = append(os.Environ(), "AGY_HUD_AUTO_INSTALL=0", "AGY_HUD_NO_WRAP=1")
				core.ConfigureBackgroundCmd(cmd)
				if cmd.Run() == nil {
					rep.AgyPluginUninstalled = true
				}
				cancel()
			}
		}
		_ = removeTreeWithWinFallback(plugDir, &deferred)
		if !isDirPath(plugDir) {
			rep.PluginDirRemoved = true
		}
		if entries, err := os.ReadDir(filepath.Dir(plugDir)); err == nil {
			for _, e := range entries {
				lo := strings.ToLower(e.Name())
				if strings.HasPrefix(lo, "."+core.PluginName+".stage-") || strings.HasPrefix(lo, "."+core.PluginName+".bak-") {
					sib := filepath.Join(filepath.Dir(plugDir), e.Name())
					if removeTreeWithWinFallback(sib, &deferred) {
						appendRemoved(sib)
					}
				}
			}
		}
	}

	// 4. Clean statusLine in settings.json (restoring previous statusLine when available).
	settings, existed, err := readJSONMapPreserveNumbers(sp)
	if err != nil {
		return rep, fmt.Errorf("installer: read %s: %w", sp, err)
	}
	if existed {
		for k := range settings {
			if k != "statusLine" {
				rep.PreservedKeysCount++
			}
		}
		if sl, ok := settings["statusLine"].(map[string]any); ok {
			if ec, _ := sl["command"].(string); isAntigravityHudCommand(ec) {
				rep.WasInstalled, rep.RemovedCommand = true, strings.TrimSpace(ec)
				if hasPrevBackup {
					settings["statusLine"], rep.RestoredPrevious, rep.RestoredCommand = prevBackup.StatusLine, true, prevBackup.Command
				} else {
					delete(settings, "statusLine")
				}
				if err := core.WriteJSONAtomic(sp, settings); err != nil {
					return rep, fmt.Errorf("installer: write %s: %w", sp, err)
				}
			}
		}
	}

	// 5. Remove all managed shell hooks across zsh/bash/fish/PowerShell (including empty HUD-created profiles).
	if os.Getenv("AGY_HUD_SKIP_SHELL_RC") != "1" {
		if hooks, herr := removeAllShellHooks(runtime.GOOS); herr == nil && len(hooks) > 0 {
			rep.ShellHooksRemoved = hooks
			rep.WasInstalled = true
		}
	}

	// 6. Remove all PATH symlinks and Windows .cmd shims.
	if links := removeAllPathLinks(runtime.GOOS); len(links) > 0 {
		rep.BinLinksRemoved = links
		rep.WasInstalled = true
	}

	// 7. Unregister and remove OS agy-hud:// link handlers.
	if handlers := removeOSLinkHandlersForClean(); len(handlers) > 0 {
		rep.OSHandlersRemoved = handlers
		rep.WasInstalled = true
	}

	// 8. Remove secondary HUD config, custom AGY_HUD_CONFIG, brain scratch media, and HUD temp artifacts.
	secCfg := core.SecondaryUserConfigPath()
	secDir := filepath.Dir(secCfg)
	if isRegularFile(secCfg) && os.Remove(secCfg) == nil {
		appendRemoved(secCfg)
		rep.WasInstalled = true
	}
	if isDirPath(secDir) {
		if opts.DeleteLogs {
			if removeTreeWithWinFallback(secDir, &deferred) {
				appendRemoved(secDir)
			}
		} else {
			if es, re := os.ReadDir(secDir); re == nil {
				for _, e := range es {
					if !e.IsDir() && isPluginLogFileName(e.Name()) {
						continue
					}
					p := filepath.Join(secDir, e.Name())
					if removeTreeWithWinFallback(p, &deferred) {
						appendRemoved(p)
					}
				}
			}
			_ = os.Remove(secDir)
		}
	}
	if envCfg := strings.TrimSpace(os.Getenv("AGY_HUD_CONFIG")); envCfg != "" {
		ec := filepath.Clean(core.ExpandHome(envCfg))
		if strings.Contains(strings.ToLower(filepath.Base(ec)), core.PluginName) && isRegularFile(ec) && os.Remove(ec) == nil {
			appendRemoved(ec)
		}
	}
	if brainEntries, err := os.ReadDir(core.BrainRootDir()); err == nil {
		for _, e := range brainEntries {
			if !e.IsDir() {
				continue
			}
			hs := filepath.Join(core.BrainRootDir(), e.Name(), "scratch", "hud-staged")
			if isDirPath(hs) && os.RemoveAll(hs) == nil {
				appendRemoved(hs)
				_ = os.Remove(filepath.Dir(hs))
			}
		}
	}
	tmpRoot := os.TempDir()
	if tb := filepath.Join(tmpRoot, core.PluginName+"-bin"); isDirPath(tb) && removeTreeWithWinFallback(tb, &deferred) {
		appendRemoved(tb)
	}
	myDelPrefix := fmt.Sprintf(".agy-hud-del-%d-", os.Getpid())
	for _, pat := range []string{"agy-hud-clip-*", "agy-hud-git-index-*", ".agy-hud-del-*"} {
		if ms, err := filepath.Glob(filepath.Join(tmpRoot, pat)); err == nil {
			for _, m := range ms {
				if strings.HasPrefix(filepath.Base(m), myDelPrefix) {
					continue
				}
				if os.RemoveAll(m) == nil {
					appendRemoved(m)
				}
			}
		}
	}

	// 9. Clean plugin_data/antigravity-hud (deleting everything if DeleteLogs or no logs exist; otherwise preserving logs).
	dataExisted := isDirPath(dataDir)
	if dataExisted {
		rep.WasInstalled = true
		if opts.DeleteLogs || len(logsInfo.Files) == 0 {
			_ = removeTreeWithWinFallback(dataDir, &deferred)
			rep.DataDirRemoved = !isDirPath(dataDir)
			if len(logsInfo.Files) > 0 && opts.DeleteLogs {
				rep.LogsDeleted = true
			}
		} else {
			if es, re := os.ReadDir(dataDir); re == nil {
				for _, e := range es {
					if strings.EqualFold(e.Name(), "logs") && e.IsDir() {
						continue
					}
					if !e.IsDir() && isPluginLogFileName(e.Name()) {
						continue
					}
					p := filepath.Join(dataDir, e.Name())
					if removeTreeWithWinFallback(p, &deferred) {
						appendRemoved(p)
					}
				}
			}
			rep.LogsKept = true
			rep.PreservedLogDir = logsInfo.Dir
		}
	} else if len(logsInfo.Files) > 0 {
		if opts.DeleteLogs {
			for _, lf := range logsInfo.Files {
				_ = os.Remove(lf)
			}
			rep.LogsDeleted = true
		} else {
			rep.LogsKept = true
			rep.PreservedLogDir = logsInfo.Dir
		}
	}
	if strings.TrimSpace(os.Getenv("AGY_HUD_DATA_DIR")) == "" && strings.TrimSpace(os.Getenv("PLUGIN_DATA")) == "" {
		for _, sib := range []string{
			filepath.Join(core.GeminiConfigDir(), "plugin_data", core.PluginName),
			filepath.Join(core.AppDataDir(), "plugin_data", core.PluginName),
		} {
			if samePath(filepath.Clean(sib), filepath.Clean(dataDir), runtime.GOOS == "windows") || !isDirPath(sib) {
				continue
			}
			rep.WasInstalled = true
			if opts.DeleteLogs {
				if removeTreeWithWinFallback(sib, &deferred) {
					appendRemoved(sib)
				}
			} else {
				if es, re := os.ReadDir(sib); re == nil {
					for _, e := range es {
						if (strings.EqualFold(e.Name(), "logs") && e.IsDir()) || (!e.IsDir() && isPluginLogFileName(e.Name())) {
							continue
						}
						p := filepath.Join(sib, e.Name())
						if removeTreeWithWinFallback(p, &deferred) {
							appendRemoved(p)
						}
					}
				}
				_ = os.Remove(sib)
			}
		}
	}

	// Only write uninstalled.marker if plugins/antigravity-hud/plugin.json could not be deleted (e.g., read-only plugin dir).
	if isRegularFile(filepath.Join(plugDir, "plugin.json")) {
		_ = core.WriteBytesAtomic(UninstalledMarkerPath(), []byte(time.Now().UTC().Format(time.RFC3339Nano)+"\n"), 0o600)
	}

	// 10. Remove standalone binary outside plugins/ & plugin_data/ when safe (never touch test binaries or git checkouts).
	if exe != "" {
		c := filepath.Clean(exe)
		lb := strings.ToLower(filepath.Base(c))
		isHudExe := lb == core.PluginName || lb == core.PluginName+".exe"
		isTestExe := strings.HasSuffix(lb, ".test") || strings.HasSuffix(lb, ".test.exe") || strings.Contains(filepath.ToSlash(c), "/go-build")
		if isHudExe && !isTestExe && isRegularFile(c) && !pathWithinDir(c, plugDir) && !pathWithinDir(c, dataDir) && !isInsideGitCheckout(c) {
			if removeTreeWithWinFallback(c, &deferred) {
				appendRemoved(c)
			}
		}
	}

	// 11. On Windows, schedule a 1-second detached sweeper for any moved running .exe files in %TEMP%.
	if len(deferred) > 0 && spawnWindowsDeferredCleanup(deferred) {
		rep.DeferredCleanup = true
	}
	return rep, nil
}
