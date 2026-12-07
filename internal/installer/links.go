package installer

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

// LinksSetupOptions controls optional OS-level URL handler registration alongside snippet generation.
type LinksSetupOptions struct {
	BinPath        string `json:"bin_path,omitempty"`
	OutputDir      string `json:"output_dir,omitempty"`       // Defaults to <DataDir()>/integrations
	TargetOS       string `json:"target_os,omitempty"`        // Defaults to runtime.GOOS ("darwin" | "linux")
	RegisterWithOS bool   `json:"register_with_os,omitempty"` // When true, runs LaunchServices / xdg-mime registration
}

// LinksSetupReport lists all generated integration files and OS registration status.
type LinksSetupReport struct {
	BinaryPath           string   `json:"binary_path"`
	IntegrationsDir      string   `json:"integrations_dir"`
	WezTermLuaPath       string   `json:"wezterm_lua_path"`
	TmuxConfPath         string   `json:"tmux_conf_path"`
	TmuxToggleScriptPath string   `json:"tmux_toggle_script_path"`
	MacOSHandlerSrcPath  string   `json:"macos_handler_src_path,omitempty"`
	MacOSAppBundleDir    string   `json:"macos_app_bundle_dir,omitempty"`
	MacOSRegisterPath    string   `json:"macos_register_script_path,omitempty"`
	LinuxDesktopPath     string   `json:"linux_desktop_path,omitempty"`
	LinuxRegisterPath    string   `json:"linux_register_script_path,omitempty"`
	OSRegistered         bool     `json:"os_registered"`
	OSRegisterError      string   `json:"os_register_error,omitempty"`
	GeneratedFiles       []string `json:"generated_files"`
	Instructions         []string `json:"instructions"`
}

// SetupOSLinks generates ready-to-use optional silent `agy-hud://` URI handlers and
// terminal multiplexer integration snippets inside `<DataDir()>/integrations/`:
//   - `integrations/wezterm-hud.lua`: WezTerm `open-uri` background dispatcher + `Alt+d` / `Alt+h` keybindings
//   - `integrations/tmux-hud.conf` + `tmux-dock-toggle.sh`: tmux mouse/OSC-8 config + `Alt+h` popup dashboard & `Alt+d` dock toggle
//   - macOS minimal `LSUIElement` `.app` bundle (`AntigravityHUDHandler.app`) + registration script
//   - Linux `xdg-mime` `.desktop` handler (`antigravity-hud-handler.desktop`) + registration script
func SetupOSLinks(binPath string) (*LinksSetupReport, error) {
	return SetupOSLinksWithOptions(LinksSetupOptions{
		BinPath: binPath,
	})
}

// SetupOSLinksWithOptions generates integration snippets and optionally registers the OS URL handler.
func SetupOSLinksWithOptions(opts LinksSetupOptions) (*LinksSetupReport, error) {
	resolvedBin := ResolveBinaryPath(opts.BinPath)
	outDir := strings.TrimSpace(opts.OutputDir)
	if outDir == "" {
		outDir = filepath.Join(core.DataDir(), "integrations")
	} else {
		outDir = filepath.Clean(core.ExpandHome(outDir))
	}

	targetOS := strings.ToLower(strings.TrimSpace(opts.TargetOS))
	if targetOS == "" {
		targetOS = runtime.GOOS
	}

	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return nil, fmt.Errorf("installer: create integrations dir %s: %w", outDir, err)
	}

	rep := &LinksSetupReport{
		BinaryPath:      resolvedBin,
		IntegrationsDir: outDir,
	}

	// 1. WezTerm Lua snippet (`integrations/wezterm-hud.lua`)
	wezPath := filepath.Join(outDir, "wezterm-hud.lua")
	if err := core.WriteBytesAtomic(wezPath, []byte(buildWezTermLua(resolvedBin, wezPath)), 0o644); err != nil {
		return nil, fmt.Errorf("installer: write wezterm snippet: %w", err)
	}
	rep.WezTermLuaPath = wezPath
	rep.GeneratedFiles = append(rep.GeneratedFiles, wezPath)

	// 2. tmux dock toggle helper script + keybinding snippet (`integrations/tmux-dock-toggle.sh` & `tmux-hud.conf`)
	tmuxTogglePath := filepath.Join(outDir, "tmux-dock-toggle.sh")
	if err := core.WriteBytesAtomic(tmuxTogglePath, []byte(buildTmuxDockToggleScript(resolvedBin)), 0o755); err != nil {
		return nil, fmt.Errorf("installer: write tmux dock toggle script: %w", err)
	}
	rep.TmuxToggleScriptPath = tmuxTogglePath

	tmuxPath := filepath.Join(outDir, "tmux-hud.conf")
	if err := core.WriteBytesAtomic(tmuxPath, []byte(buildTmuxConf(resolvedBin, tmuxPath, tmuxTogglePath)), 0o644); err != nil {
		return nil, fmt.Errorf("installer: write tmux snippet: %w", err)
	}
	rep.TmuxConfPath = tmuxPath
	rep.GeneratedFiles = append(rep.GeneratedFiles, tmuxTogglePath, tmuxPath)

	// 3. Platform URL handlers (`agy-hud://`)
	if targetOS == "darwin" || targetOS == "all" {
		appDir, srcPath, regScript, files, err := writeMacOSAppBundle(outDir, resolvedBin)
		if err != nil {
			return nil, err
		}
		rep.MacOSAppBundleDir = appDir
		rep.MacOSHandlerSrcPath = srcPath
		rep.MacOSRegisterPath = regScript
		rep.GeneratedFiles = append(rep.GeneratedFiles, files...)
	}

	if targetOS == "linux" || targetOS == "all" || (targetOS != "darwin") {
		desktopPath, regScript, files, err := writeLinuxDesktopHandler(outDir, resolvedBin)
		if err != nil {
			return nil, err
		}
		rep.LinuxDesktopPath = desktopPath
		rep.LinuxRegisterPath = regScript
		rep.GeneratedFiles = append(rep.GeneratedFiles, files...)
	}

	// Optional live OS registration when requested explicitly (skippable in hermetic tests).
	if opts.RegisterWithOS && os.Getenv("AGY_HUD_SKIP_OS_REGISTER") != "1" {
		regOS := targetOS
		if regOS == "all" {
			regOS = runtime.GOOS
		}
		var scriptPath string
		switch regOS {
		case "darwin":
			scriptPath = rep.MacOSRegisterPath
		case "linux":
			scriptPath = rep.LinuxRegisterPath
		}
		if scriptPath != "" {
			if out, err := runScriptWithTimeout(scriptPath); err != nil {
				msg := strings.TrimSpace(out)
				if msg != "" {
					rep.OSRegisterError = fmt.Sprintf("%v (%s)", err, msg)
				} else {
					rep.OSRegisterError = err.Error()
				}
			} else {
				rep.OSRegistered = true
			}
		}
	}

	rep.Instructions = buildSetupInstructions(rep, targetOS)
	return rep, nil
}

func buildWezTermLua(binPath, wezPath string) string {
	escapedBin := escapeLuaString(binPath)
	escapedWezPath := escapeLuaString(wezPath)
	return fmt.Sprintf(`-- Antigravity HUD — WezTerm Silent Action URI & Companion Dock Integration
-- Generated by antigravity-hud v%s
--
-- Usage in ~/.wezterm.lua:
--   local agy_hud = dofile("%s")
--   agy_hud.apply_to_config(config)

local wezterm = require("wezterm")
local M = {}

M.bin_path = "%s"

-- Intercept clickable OSC 8 agy-hud:// links silently without stealing window focus
wezterm.on("open-uri", function(window, pane, uri)
  if type(uri) == "string" and uri:find("^agy%%-hud://") then
    wezterm.background_child_process({ M.bin_path, "action", uri })
    return false
  end
end)

function M.apply_to_config(config)
  config.hyperlink_rules = config.hyperlink_rules or wezterm.default_hyperlink_rules()
  config.keys = config.keys or {}

  -- Alt+d: Toggle 2-row grokbuild-style mouse-interactive HUD dock below active pane
  table.insert(config.keys, {
    key = "d",
    mods = "ALT",
    action = wezterm.action_callback(function(window, pane)
      local caller_id = tostring(pane:pane_id())
      pane:split({
        direction = "Bottom",
        size = 2,
        args = { M.bin_path, "dock" },
        set_environment_variables = {
          AGY_PANE_ID = caller_id,
        },
      })
      pane:activate()
    end),
  })

  -- Alt+h: Open interactive 4-tab Antigravity HUD Command Center
  table.insert(config.keys, {
    key = "h",
    mods = "ALT",
    action = wezterm.action.SpawnCommandInNewTab({
      args = { M.bin_path, "dashboard" },
    }),
  })
end

return M
`, core.Version, escapedWezPath, escapedBin)
}

func buildTmuxDockToggleScript(binPath string) string {
	// Pre-encode the POSIX single-quoted binary token so passing "$HUD_QUOTED_BIN dock"
	// to `tmux split-window`'s subshell preserves spaces, apostrophes, $, and parentheses safely.
	hudQuotedToken := shellSingleQuote(shellSingleQuote(binPath))
	return fmt.Sprintf(`#!/bin/sh
# Antigravity HUD — Toggles the 2-row companion dock in tmux with <2ms auto-refocus.
set -eu

HUD_QUOTED_BIN=%s
DOCK_OPEN="$(tmux show-options -wqv @agy_hud_dock_open 2>/dev/null || true)"
DOCK_PANE="$(tmux show-options -wqv @agy_hud_dock_pane 2>/dev/null || true)"

if [ "$DOCK_OPEN" = "1" ] && [ -n "$DOCK_PANE" ] && tmux list-panes -F '#{pane_id}' 2>/dev/null | grep -Fxq "$DOCK_PANE"; then
  tmux kill-pane -t "$DOCK_PANE" 2>/dev/null || true
  tmux set-option -w @agy_hud_dock_open 0
  exit 0
fi

AGY_CALLER="$(tmux display-message -p '#{pane_id}')"
AGY_CWD="$(tmux display-message -p '#{pane_current_path}')"
NEW_PANE="$(tmux split-window -v -d -l 2 -P -F '#{pane_id}' -c "$AGY_CWD" "AGY_PANE_ID='$AGY_CALLER' $HUD_QUOTED_BIN dock")"
tmux set-option -w @agy_hud_dock_pane "$NEW_PANE"
tmux set-option -w @agy_hud_dock_open 1
`, hudQuotedToken)
}

func buildTmuxConf(binPath, tmuxPath, toggleScriptPath string) string {
	dashboardShCmd := shellSingleQuote(binPath) + " dashboard"
	toggleShCmd := shellSingleQuote(toggleScriptPath)

	return fmt.Sprintf(`# Antigravity HUD — tmux Keybindings, OSC 8 Hyperlinks & Auto-Dock Integration
# Generated by antigravity-hud v%s
#
# Add to ~/.tmux.conf:
#   source-file "%s"

# Enable SGR mouse events, OSC 8 hyperlinks, and Kitty/iTerm2 thumbnail passthrough
set -g mouse on
set -gq allow-passthrough on
set -ga terminal-features ",*:hyperlinks"

# Alt+h: Open floating Antigravity HUD 4-Tab Dashboard popup over active session
bind-key -n M-h display-popup -E -w 88%% -h 82%% -d "#{pane_current_path}" "%s"

# Alt+d: Toggle 2-row mouse-interactive companion HUD dock (passes AGY_PANE_ID for <2ms auto-refocus)
bind-key -n M-d run-shell "%s"
`,
		core.Version,
		escapeTmuxDoubleQuoted(tmuxPath),
		escapeTmuxDoubleQuoted(dashboardShCmd),
		escapeTmuxDoubleQuoted(toggleShCmd),
	)
}

func writeMacOSAppBundle(outDir, binPath string) (string, string, string, []string, error) {
	appDir := filepath.Join(outDir, "AntigravityHUDHandler.app")
	contentsDir := filepath.Join(appDir, "Contents")
	macOSDir := filepath.Join(contentsDir, "MacOS")
	if err := os.MkdirAll(macOSDir, 0o755); err != nil {
		return "", "", "", nil, fmt.Errorf("installer: mkdir macOS app bundle: %w", err)
	}

	plistPath := filepath.Join(contentsDir, "Info.plist")
	plistXML := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>AntigravityHudBinaryPath</key>
	<string>` + xmlEscape(binPath) + `</string>
	<key>CFBundleDisplayName</key>
	<string>Antigravity HUD URI Handler</string>
	<key>CFBundleExecutable</key>
	<string>agy-hud-handler</string>
	<key>CFBundleIdentifier</key>
	<string>com.antigravity-hud.url-handler</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundleName</key>
	<string>AntigravityHUDHandler</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>` + xmlEscape(core.Version) + `</string>
	<key>CFBundleVersion</key>
	<string>1</string>
	<key>LSBackgroundOnly</key>
	<true/>
	<key>LSUIElement</key>
	<true/>
	<key>CFBundleURLTypes</key>
	<array>
		<dict>
			<key>CFBundleURLName</key>
			<string>Antigravity HUD Action URI</string>
			<key>CFBundleURLSchemes</key>
			<array>
				<string>agy-hud</string>
			</array>
		</dict>
	</array>
</dict>
</plist>
`
	if err := core.WriteBytesAtomic(plistPath, []byte(plistXML), 0o644); err != nil {
		return "", "", "", nil, fmt.Errorf("installer: write Info.plist: %w", err)
	}

	// Fallback POSIX shell wrapper when /usr/bin/clang is unavailable.
	execPath := filepath.Join(macOSDir, "agy-hud-handler")
	execScript := fmt.Sprintf(`#!/bin/sh
# Fallback background handler for agy-hud:// URIs (replaced by compiled Cocoa binary when clang is available)
set -eu
if [ "$#" -gt 0 ]; then
  exec %s action "$1" >/dev/null 2>&1
fi
exit 0
`, shellSingleQuote(binPath))
	if err := core.WriteBytesAtomic(execPath, []byte(execScript), 0o755); err != nil {
		return "", "", "", nil, fmt.Errorf("installer: write macOS handler executable: %w", err)
	}

	// Native Objective-C Cocoa URL handler (`agy-hud-handler.m`):
	//   - ActivationPolicyProhibited + LSUIElement + LSBackgroundOnly (zero Dock icon / focus steal)
	//   - Reads AntigravityHudBinaryPath from Info.plist
	//   - Executes `antigravity-hud action <url>` via NSTask on a background queue, waiting up to 3s
	//     before exiting so macOS App Coalitions never kill child osascript/open processes prematurely
	//   - Tracks inFlight so the 600ms idle fallback timer never terminates an active URL dispatch
	srcPath := filepath.Join(outDir, "agy-hud-handler.m")
	if err := core.WriteBytesAtomic(srcPath, []byte(buildMacOSHandlerObjC()), 0o644); err != nil {
		return "", "", "", nil, fmt.Errorf("installer: write macOS Objective-C handler source: %w", err)
	}

	regScriptPath := filepath.Join(outDir, "register-macos-handler.sh")
	regScript := fmt.Sprintf(`#!/bin/sh
# Compiles native Cocoa AntigravityHUDHandler.app (LSUIElement=true, LSBackgroundOnly=true)
# and registers it with macOS LaunchServices so Cmd+Click OSC 8 agy-hud:// links run
# silently with zero Dock icon, menu bar flash, or focus steal.
set -eu

APP_DIR=%s
SRC_OBJC=%s

CLANG_BIN=""
if [ -x /usr/bin/clang ]; then
  CLANG_BIN="/usr/bin/clang"
elif command -v clang >/dev/null 2>&1; then
  CLANG_BIN="$(command -v clang)"
fi

if [ -n "$CLANG_BIN" ] && [ -f "$SRC_OBJC" ]; then
  mkdir -p "$APP_DIR/Contents/MacOS"
  "$CLANG_BIN" -O2 -framework Cocoa -fobjc-arc "$SRC_OBJC" -o "$APP_DIR/Contents/MacOS/agy-hud-handler"
  chmod 0755 "$APP_DIR/Contents/MacOS/agy-hud-handler"
  if [ -x /usr/bin/codesign ]; then
    /usr/bin/codesign --force --sign - "$APP_DIR" >/dev/null 2>&1 || true
  fi
fi

LSREGISTER="/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"
if [ -x "$LSREGISTER" ]; then
  "$LSREGISTER" -f "$APP_DIR"
fi
`, shellSingleQuote(appDir), shellSingleQuote(srcPath))

	if err := core.WriteBytesAtomic(regScriptPath, []byte(regScript), 0o755); err != nil {
		return "", "", "", nil, fmt.Errorf("installer: write macOS register script: %w", err)
	}

	return appDir, srcPath, regScriptPath, []string{plistPath, execPath, srcPath, regScriptPath}, nil
}

func buildMacOSHandlerObjC() string {
	return `#import <Cocoa/Cocoa.h>

@interface HudAppDelegate : NSObject <NSApplicationDelegate>
@property (nonatomic, assign) NSInteger inFlight;
@end

@implementation HudAppDelegate

- (void)applicationWillFinishLaunching:(NSNotification *)notification {
  (void)notification;
  [NSApp setActivationPolicy:NSApplicationActivationPolicyProhibited];
}

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
  (void)notification;
  dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(600 * NSEC_PER_MSEC)),
                 dispatch_get_main_queue(), ^{
                   if (self.inFlight == 0) {
                     [NSApp terminate:nil];
                   }
                 });
}

- (void)application:(NSApplication *)application openURLs:(NSArray<NSURL *> *)urls {
  id rawBin = [[NSBundle mainBundle] objectForInfoDictionaryKey:@"AntigravityHudBinaryPath"];
  NSString *binPath = [rawBin isKindOfClass:[NSString class]] ? (NSString *)rawBin : nil;
  if (binPath.length == 0) {
    if (self.inFlight == 0) {
      [application terminate:nil];
    }
    return;
  }

  NSMutableArray<NSString *> *actionURLs = [NSMutableArray array];
  for (NSURL *u in urls) {
    NSString *abs = u.absoluteString;
    if ([abs hasPrefix:@"agy-hud://"]) {
      [actionURLs addObject:abs];
    }
  }

  if (actionURLs.count == 0) {
    if (self.inFlight == 0) {
      [application terminate:nil];
    }
    return;
  }

  self.inFlight += (NSInteger)actionURLs.count;
  dispatch_queue_t q = dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0);
  for (NSString *rawURL in actionURLs) {
    dispatch_async(q, ^{
      @autoreleasepool {
        [self runActionBinary:binPath withURL:rawURL];
      }
      dispatch_async(dispatch_get_main_queue(), ^{
        self.inFlight -= 1;
        if (self.inFlight <= 0) {
          self.inFlight = 0;
          dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(150 * NSEC_PER_MSEC)),
                         dispatch_get_main_queue(), ^{
                           if (self.inFlight == 0) {
                             [NSApp terminate:nil];
                           }
                         });
        }
      });
    });
  }
}

- (void)runActionBinary:(NSString *)binPath withURL:(NSString *)rawURL {
  NSTask *task = [[NSTask alloc] init];
  task.executableURL = [NSURL fileURLWithPath:binPath];
  task.arguments = @[ @"action", rawURL ];

  NSFileHandle *devNull = [NSFileHandle fileHandleWithNullDevice];
  if (devNull != nil) {
    task.standardInput = devNull;
    task.standardOutput = devNull;
    task.standardError = devNull;
  }

  dispatch_semaphore_t done = dispatch_semaphore_create(0);
  task.terminationHandler = ^(NSTask *t) {
    (void)t;
    dispatch_semaphore_signal(done);
  };

  NSError *err = nil;
  if (![task launchAndReturnError:&err]) {
    return;
  }

  dispatch_time_t deadline = dispatch_time(DISPATCH_TIME_NOW, (int64_t)(3 * NSEC_PER_SEC));
  if (dispatch_semaphore_wait(done, deadline) != 0) {
    if (task.isRunning) {
      [task terminate];
    }
  }
}

@end

int main(int argc, const char *argv[]) {
  (void)argc;
  (void)argv;
  @autoreleasepool {
    NSApplication *app = [NSApplication sharedApplication];
    [app setActivationPolicy:NSApplicationActivationPolicyProhibited];
    static HudAppDelegate *sDelegate = nil;
    sDelegate = [[HudAppDelegate alloc] init];
    [app setDelegate:sDelegate];
    [app run];
  }
  return 0;
}
`
}

func writeLinuxDesktopHandler(outDir, binPath string) (string, string, []string, error) {
	desktopPath := filepath.Join(outDir, "antigravity-hud-handler.desktop")
	execLine := escapeDesktopExecPath(binPath) + ` action "%u"`
	desktop := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Antigravity HUD URI Handler
Comment=Silent handler for Antigravity HUD OSC 8 agy-hud:// action links
Exec=%s
Terminal=false
NoDisplay=true
StartupNotify=false
MimeType=x-scheme-handler/agy-hud;
`, execLine)

	if err := core.WriteBytesAtomic(desktopPath, []byte(desktop), 0o644); err != nil {
		return "", "", nil, fmt.Errorf("installer: write .desktop handler: %w", err)
	}

	regScriptPath := filepath.Join(outDir, "register-linux-handler.sh")
	regScript := fmt.Sprintf(`#!/bin/sh
# Installs and registers antigravity-hud-handler.desktop via xdg-mime for agy-hud:// links.
set -eu

SRC_DESKTOP=%s
APPS_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
mkdir -p "$APPS_DIR"
cp "$SRC_DESKTOP" "$APPS_DIR/antigravity-hud-handler.desktop"

if command -v xdg-mime >/dev/null 2>&1; then
  xdg-mime default antigravity-hud-handler.desktop x-scheme-handler/agy-hud
fi
if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database "$APPS_DIR" >/dev/null 2>&1 || true
fi
`, shellSingleQuote(desktopPath))

	if err := core.WriteBytesAtomic(regScriptPath, []byte(regScript), 0o755); err != nil {
		return "", "", nil, fmt.Errorf("installer: write Linux register script: %w", err)
	}

	return desktopPath, regScriptPath, []string{desktopPath, regScriptPath}, nil
}

func buildSetupInstructions(rep *LinksSetupReport, targetOS string) []string {
	steps := []string{
		fmt.Sprintf("tmux: add `source-file \"%s\"` to ~/.tmux.conf (Alt+d toggles dock, Alt+h opens popup dashboard)", escapeTmuxDoubleQuoted(rep.TmuxConfPath)),
		fmt.Sprintf("WezTerm: load `dofile(\"%s\").apply_to_config(config)` in ~/.wezterm.lua", escapeLuaString(rep.WezTermLuaPath)),
	}
	if targetOS == "darwin" && rep.MacOSRegisterPath != "" {
		if rep.OSRegistered {
			steps = append(steps, fmt.Sprintf("macOS OSC 8 agy-hud:// handler: compiled & registered (%s) — Cmd+Click HUD pills directly", rep.MacOSAppBundleDir))
		} else {
			steps = append(steps, fmt.Sprintf("macOS OSC 8 agy-hud:// handler: run `%s` to compile & register AntigravityHUDHandler.app", shellSingleQuote(rep.MacOSRegisterPath)))
		}
	} else if rep.LinuxRegisterPath != "" {
		if rep.OSRegistered {
			steps = append(steps, "Linux OSC 8 agy-hud:// handler: registered via xdg-mime — Ctrl+Click HUD pills directly")
		} else {
			steps = append(steps, fmt.Sprintf("Linux OSC 8 agy-hud:// handler: run `%s`", shellSingleQuote(rep.LinuxRegisterPath)))
		}
	}
	return steps
}

func runScriptWithTimeout(scriptPath string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", scriptPath)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func escapeTmuxDoubleQuoted(s string) string {
	r := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		`$`, `\$`,
	)
	return r.Replace(s)
}

func escapeLuaString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`)
	return r.Replace(s)
}

const freedesktopReservedChars = " \t\n\"'\\><~|&;$*?=#()`"

// escapeDesktopExecPath formats an executable path according to the Freedesktop
// Desktop Entry Specification (`Exec=` key): literal `%` is doubled (`%%`), and
// any argument containing reserved characters is double-quoted with two-stage
// Desktop Entry string + Exec unquoting escapes.
func escapeDesktopExecPath(p string) string {
	needsQuote := strings.ContainsAny(p, freedesktopReservedChars)
	escapedPct := strings.ReplaceAll(p, "%", "%%")
	if !needsQuote {
		return escapedPct
	}
	// Pass 2 (Exec double-quoted token rules): escape \, ", $, and `
	execQuoted := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		`$`, `\$`,
		"`", "\\`",
	).Replace(escapedPct)
	// Pass 1 (Desktop Entry general string rules): escape every \ as \\
	desktopEscaped := strings.ReplaceAll(execQuoted, `\`, `\\`)
	return `"` + desktopEscaped + `"`
}

func xmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
}
