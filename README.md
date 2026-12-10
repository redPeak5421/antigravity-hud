<div align="center">

<img src="assets/logo.svg" alt="Antigravity HUD Logo" width="80" height="80" />

# antigravity-hud

Statusline HUD, PTY mouse wrapper, in-terminal image viewer, and turn checkpoint tool for Google Antigravity CLI (`agy`).

[![Go 1.25+ Stdlib](https://img.shields.io/badge/Go_1.25+-0_External_Deps-00ADD8?style=flat-square&logo=go)](#install)
[![Platforms](https://img.shields.io/badge/OS-Windows_%7C_macOS_%7C_Linux_%7C_WSL2-3B82F6?style=flat-square)](#platforms--terminals)
[![Render Latency](https://img.shields.io/badge/Render_p99-%3C_3ms-10B981?style=flat-square)](#architecture)
[![License](https://img.shields.io/badge/License-MIT-64748B?style=flat-square)](LICENSE)

[Install](#install) · [Platforms & Terminals](#platforms--terminals) · [Update](#update) · [Usage](#usage) · [Configuration](#configuration) · [CLI Reference](#cli-reference) · [简体中文](#简体中文说明)

</div>

---

`antigravity-hud` reads `agy`'s `statusLine` JSON along with local `transcript.jsonl`, `/swarm`, and git state to render a terminal HUD in under 3 ms across **Windows (native ConPTY + Win32 Console), macOS, Linux, and WSL2**. It uses only the Go 1.25+ standard library (zero third-party dependencies, zero CGO, zero `net/http` or `crypto/tls` bloat), requires **zero external prerequisites**, makes zero network calls during normal operation, and always exits `0` in `render` and `hook` paths so `agy`'s statusline circuit breaker stays inactive.

When launched through its pure-Go PTY wrapper (`antigravity-hud wrap`, automatically wired into `zsh`, `bash`, `fish`, and Windows `PowerShell` as an `agy` function), you get first-class mouse interaction without `tmux` or OSC 8 link popups:

- Clickable HUD pills underline on mouse hover and open inline drawers for quota, context, git, media, agents, tools, checkpoints, and themes. Clicking the local directory pill (`📁 ...`) opens the folder directly in Finder (macOS), Explorer (Windows & WSL2), or `xdg-open` (Linux) — right-clicking copies the full path.
- Native drag-to-select & auto-copy works smoothly inside the PTY wrapper: dragging across terminal text highlights the selection live and copies it straight to your system clipboard on release (native Win32 UTF-16 `CF_UNICODETEXT` + `clip.exe`/PowerShell on Windows & WSL2, `pbcopy` on macOS, `wl-copy`/`xclip`/`xsel` on Linux, plus OSC 52 with `tmux` and GNU `screen` passthrough), double-clicking copies a word/path/URL, and trackpad/wheel scrolling yields to native terminal scrollback.
- DEC 2026 (`?2026h`/`?2026l`) frame coalescing prevents multi-line flicker, while compiled cached template ASTs keep custom `{variable}` `lines` layouts near zero-allocation.
- The inline bar, `Agents` drawer, and Dashboard Tab 1 (`1: Current Agents`) show only the active conversation's subagents and `/swarm` roster. Cross-workspace sessions and global running agents live in Dashboard Tab 4 (`4: Global Settings`).
- Quota readouts show your plan badge (`[Ultra]`/`[Pro]`) and green progress bar (`██▎░░`) by default in `standard` and `full` presets, separate active model groups (`Gem` for Gemini, `C/G` for Claude and GPT) with `5h` and `week` windows, reset timers, burn pace (`▲safe`/`▼fast`), and banked resets — and can optionally replace percentage readouts with pure progress bars (`display.quotaDisplay`).
- Fully customizable visuals & layout: 13 progress bar styles (`smooth`, `block`, `shaded`, `parallelogram`, `pill`, `pipe`, `segmented`, `diamond`, `dot`, `star`, `thin`, `braille`, `ascii`) with customizable width (`0..40`) and multi-row height (`1..3`), customizable emojis/icons (`icons.*`), and free-form `{variable}` multi-line layout templates (`lines`).
- Pasted (`Cmd+V`/`Ctrl+V`/`Alt+V`), dragged, or staged images appear as pre-send pills (`[#1 ui.png 1440×900 🔍 ×]`). You can inspect them in a floating image preview window (`Alt+i` or `[🔍]`, using Kitty Graphics, iTerm2 OSC 1337, or 24-bit `▀` fallback with zoom, pan, filmstrip, and pin) or remove individual images with `[×]` before pressing `Enter`. Pressing `Enter` submits the remaining images with your prompt and clears unpinned entries.
- Each turn creates an off-branch git shadow checkpoint (`git stash create`, touching neither `HEAD`, `.git/index`, nor `refs/stash`) for `/undo`, and `/stash` parks prompt drafts together with staged images.
- Secondary menus (drawers, dashboard, image viewer) support 8 languages while the primary statusline stays compact in English and symbols.

## Preview

Default `standard` preset (two rows plus an optional pre-send media row):

```text
│ ✦ Gemini 4 Carbon · Med │ 📁 ~/D/antigravity-hud │ 🌿 main* ↑2 +148/-19 [🛡 Undo] │ 🧠 ████▎░░░ 32% (335k/1.0M) ~14t │
│ 🔋 [Ultra] ██▎░░ Gem 5h:85.8%(3h40m) week:44.1%(3d14h) · C/G 5h:100% ▲safe │ ⚡ 94 tok/s ⣀⣄⣤⣦⣶ │ $0.08 │ [◈ Std ▾] [≡] │
│ [#1 ui.png 1440×900 🔍 ×] [#2 trace.png 1280×720 🔍 ×] [×All]                                                             │
```

Four presets are available: `compact` (1 row), `standard` (default, 2 rows), `full` (3 rows with token breakdown, plan badge, duration, and customization counts), and `zen` (minimal 1-row focus bar). Clicking `[◈ Std ▾]` cycles `compact -> standard -> full` without accidentally dropping into `zen`.

Floating image preview window (`Alt+i`, `[🔍]`, or `antigravity-hud media view`):

```text
╭─ 🖼 Image Preview [1/2] · ui-mockup.png ────────────────────────────────── [✕ Close Esc] ─╮
│ 1440×900 · 186 KB · ~780 tok [✦ HD] 100%   [◀ Prev] [Next ▶] [+] [-] [Fit] [📌 Pin] [🗑 Delete ×] │
├───────────────────────────────────────────────────────────────────────────────────────────┤
│                 [ Kitty Graphics / iTerm2 OSC 1337 / 24-bit ▀ Canvas ]                    │
│ [▶ #1 ui-mockup.png (1440×900)]  [#2 error-trace.png (1280×720)]                          │
╰─ +/- Zoom · 0/f Fit · Arrows/WASD Pan · m HD/24b · p Pin · x Delete · 1-9 Switch · Esc ──╯
```

## Platforms & Terminals

`antigravity-hud` delivers identical first-class features across every desktop OS, shell, and modern terminal with **zero external prerequisites** (no Go toolchain, no `tmux`, no WSL/Git Bash required on Windows, and no Administrator privileges needed):

| Platform | Native PTY & Console Engine | Shell Auto-Hooks & PATH | Clipboard, Screenshots & File Manager |
| :--- | :--- | :--- | :--- |
| **Windows 10/11** (`amd64`, `arm64`) | Pure-Go **ConPTY** (`CreatePseudoConsole`) + **Win32 Console** raw/VT mode & 120 ms live resize watcher (`kernel32.dll` / `user32.dll`, zero CGO) | Zero-touch **PowerShell 7 & Windows PowerShell 5.1** `agy` hook + `bin/antigravity-hud.cmd` bootstrapper (auto-resolves to `antigravity-hud.exe` via `PATHEXT`) + **no-admin `antigravity-hud.cmd` PATH shim** | Native Win32 UTF-16 `CF_UNICODETEXT` + PowerShell image clipboard, `%USERPROFILE%\Pictures\Screenshots` / OneDrive discovery, Explorer |
| **macOS** (`arm64`, `amd64`) | Pure-Go `/dev/ptmx` PTY, raw `termios`, `TIOCGWINSZ`, live `SIGWINCH` | Zero-touch **`zsh`**, **`bash`**, **`fish`** `agy` hooks + `~/.local/bin/antigravity-hud` symlink | `pbcopy`/`pbpaste` + OSC 52, macOS screenshot discovery, Finder |
| **Linux** (`amd64`, `arm64`) & **WSL2** | Pure-Go `/dev/ptmx` PTY, raw `termios`, `TIOCGWINSZ`, live `SIGWINCH` | Zero-touch **`zsh`**, **`bash`**, **`fish`** `agy` hooks + `~/.local/bin/antigravity-hud` symlink | `wl-copy`/`wl-paste`, `xclip`, `xsel` + automatic WSL2 `clip.exe`/`powershell.exe` fallback, XDG screenshot discovery, `xdg-open` / WSL2 Explorer |

Supported modern terminals (automatic TrueColor / color-tier detection, SGR mouse, DEC 2026 sync output, and optimal image protocol selection):

- **Kitty Graphics Protocol (Retina HD):** Kitty, Ghostty, WezTerm, Konsole
- **iTerm2 Inline Images (OSC 1337):** iTerm2, WezTerm, Rio, Tabby
- **24-bit TrueColor Half-Block (`▀`) & Universal Mode:** Windows Terminal, Alacritty, Warp, Foot, Hyper, macOS Terminal.app, VS Code, Cursor, Zed, JetBrains (`JediTerm`), VTE/GNOME Terminal, Contour, ConEmu/Cmder, `tmux`, GNU `screen`, and Zellij

## Install

One-click install directly from GitHub on **Windows (PowerShell / CMD / Git Bash), macOS, Linux, and WSL2** — zero external prerequisites and no manual `install` script needed:

```sh
agy plugin install https://github.com/redpeak5421/antigravity-hud
```

To pin a specific tag or branch, append `/tree/<ref>` (for example `.../antigravity-hud/tree/v0.1.0`). Re-running `agy plugin install` upgrades the installed plugin in place.

What happens automatically when you launch `agy` after `agy plugin install` (zero manual `install` required):
- **Cross-platform startup bootstrap (`mcp_config.json`):** Launches a zero-tool, zero-token-overhead stdio bootstrapper (`"command": "./bin/antigravity-hud"`, `"args": ["mcp"]`, `"cwd": "${PLUGIN_ROOT}"`, with no `/bin/sh` dependency) immediately at `agy` startup with non-blocking background hydration so `agy` startup is never delayed even on slow or offline networks:
  - **macOS, Linux, WSL2 & Git Bash:** `bin/antigravity-hud` downloads the SHA-256-verified prebuilt release binary (falling back to local `go build` if Go 1.25+ is present, or the latest verified GitHub Release), atomically replaces itself in place, and prunes non-runtime repo files (keeping only `plugin.json`, `hooks.json`, `mcp_config.json`, `bin/antigravity-hud`, `bin/antigravity-hud.cmd`, `skills/`, `assets/`, and `LICENSE`).
  - **Windows (PowerShell & CMD):** Windows `PATHEXT` automatically resolves `./bin/antigravity-hud` to `bin/antigravity-hud.cmd` on cold first run, downloads & SHA-256-verifies `antigravity-hud_<ver>_windows_<arch>.zip` via stock Windows `curl.exe` & `tar.exe` (with built-in PowerShell fallback), and extracts `bin/antigravity-hud.exe`. Thereafter `PATHEXT` (`.EXE` before `.CMD`) executes `antigravity-hud.exe` directly in `< 1 ms`.
- **Zero-touch multi-shell & PATH wiring (`installer.EnsureInstalled()`):** Version-stamped so future `agy plugin install` upgrades automatically sync too:
  - Wires `statusLine` in `~/.gemini/antigravity-cli/settings.json` (`%USERPROFILE%\.gemini\antigravity-cli\settings.json` on Windows, preserving existing keys and backing up any previous command for `uninstall --restore`).
  - Creates default `config.json` (with `osc8Links` and `osc8Actions` off by default so terminals never show link security popups — optional OS link handlers remain strictly opt-in via `antigravity-hud setup-links`).
  - Installs CLI access onto `PATH`: an atomic `antigravity-hud` symlink in `~/.local/bin` (or an active user-writable `$PATH` directory) on Unix, or a **no-admin `antigravity-hud.cmd` PATH shim** on Windows whenever symlink creation is unavailable.
  - Installs idempotent, dynamic path-free `agy` PTY wrapper hooks across **`zsh`** (`~/.zshrc` & `$ZDOTDIR/.zshrc`), **`bash`** (`~/.bashrc` & existing `~/.bash_profile`), **`fish`** (`~/.config/fish/conf.d/antigravity-hud.fish`), and **Windows `PowerShell`** (`Documents\PowerShell\Microsoft.PowerShell_profile.ps1` & `Documents\WindowsPowerShell\Microsoft.PowerShell_profile.ps1`; opt out with `AGY_HUD_SKIP_SHELL_RC=1` or `--shell-hook=false`), and notifies active sessions to repaint.
  - On the very first launch before `settings.json` ever had `statusLine`, `agy` loads `settings.json` at process startup — if the HUD bar isn't already visible in that initial session, run `/statusline on` or reopen `agy` once (and open a new terminal tab or reload your shell profile once to activate direct mouse-click drawers).
- **Pure / Clean Uninstall (`antigravity-hud uninstall` / `clean-uninstall` / `purge`):** Automatically unregisters and deletes the plugin bundle (`plugins/antigravity-hud`), removes `statusLine` (restoring any previously backed-up command by default), cleans all managed shell hooks (deleting HUD-created empty PowerShell/fish profile files), removes PATH symlinks / Windows `.cmd` shims, unregisters OS `agy-hud://` link handlers, and wipes all plugin configs, caches, session state, staged media, stashes, checkpoints, `brain/*/scratch/hud-staged`, and temp artifacts — while **prompting interactively to confirm whether to also delete plugin logs (`plugin_data/antigravity-hud/logs/`)** (scriptable via `--delete-logs`, `--keep-logs`, or `-y`). Pass `--soft` to only unwire hooks/`statusLine` without deleting data files.
- `antigravity-hud install [--stack] [--shell-hook=false]` remains available for custom flags (such as rendering below `agy`'s default bar or disabling the PTY wrapper) or manual repair, and `antigravity-hud doctor` runs zero-network diagnostics.

Alternative installs from source:

```sh
# Local git checkout (./bin/antigravity-hud caches builds in bin/.antigravity-hud-<os>-<arch>, keeping git status clean)
git clone https://github.com/redpeak5421/antigravity-hud.git
agy plugin install ./antigravity-hud

# Standalone Go binary (Go 1.25+, installs into $GOPATH/bin)
go install github.com/redpeak5421/antigravity-hud/cmd/antigravity-hud@latest
antigravity-hud install
```

## Update

`antigravity-hud update` (aliases: `upgrade`, `self-update`) checks and installs verified updates directly from GitHub:

```sh
antigravity-hud update --check              # check latest release without modifying files
antigravity-hud update                      # upgrade to the latest verified GitHub Release
antigravity-hud update --version v0.2.0     # pin a specific release version
antigravity-hud update --main               # update directly from the main branch
```

Useful flags: `--force` (reinstall, downgrade, or replace inside a git checkout), `--repo <owner/repo>` (override `$AGY_HUD_REPO`, default `redpeak5421/antigravity-hud`), and `--json` (structured status output).

All updates (`antigravity-hud update`, `agy plugin install`, `config set`, `preset`, `theme`) hot-apply immediately without restarting `agy` or reloading your shell profile:
- When upgrading over an existing binary, `bin/antigravity-hud` / `bin/antigravity-hud.cmd` runs non-blocking background hydration (`AGY_HUD_BG_HYDRATE=1`) so passive `render`/`hook` calls serve immediately and never drop a frame or time out.
- Updates and config mutations notify active sessions (`SIGWINCH` on Unix via `NotifyActiveSessions`) so running `agy` windows immediately redraw with the new version and settings.
- Long-running `antigravity-hud wrap` detects upgraded binaries on disk and hot-delegates `agy-hud://` clicks, `Alt+h` Dashboard, and `Alt+i` Image Viewer modals (`AGY_HUD_MODAL_CHILD=1`) to the new binary without restarting `agy`.
- Long-running `antigravity-hud dock` hot-re-execs (`syscall.Exec`) in place inside the same multiplexer pane.
- The dynamic path-free `agy` shell hooks (`zsh`, `bash`, `fish`, `PowerShell`) and PATH symlink / Windows `antigravity-hud.cmd` shim resolve upgrades automatically with zero shell reload.

Release updates use a zero-`net/http` fetcher fallback chain (`curl` → `wget` → `powershell.exe`/`pwsh` `Invoke-WebRequest`), verify SHA-256 digests against `checksums.txt` before extracting, update both the installed plugin bundle (`antigravity-hud-plugin.zip`, preserving `bin/antigravity-hud.cmd` alongside `bin/antigravity-hud.exe` on Windows) and the native binary, and swap `~/.gemini/config/plugins/antigravity-hud` atomically with rollback on failure. If a repository has no published releases yet, `--check` reports that and `update` falls back to `--main`. Checking writes a small cache file (`update-check.json`) that `antigravity-hud doctor` reads passively without touching the network.

## Usage

| Surface | Launch | Purpose |
| :--- | :--- | :--- |
| `wrap` (default) | `agy` (via shell hook) or `antigravity-hud wrap` | Pure-Go PTY wrapper with hover underline, single-click drawers, native scrollback yield, and DEC 2026 frame coalescing. |
| `media view` | `Alt+i`, `[🔍]`, or `antigravity-hud media view` | Floating image viewer (Kitty, iTerm2, 24-bit `▀`), 100%-400% zoom, pan, filmstrip, pin, and pre-send delete. |
| `dashboard` | `Alt+h`, `[≡]`, or `antigravity-hud dashboard` | 4-tab fullscreen modal: `1: Current Agents`, `2: Context & Quota`, `3: Git, Media & Stash`, `4: Global Settings`. |
| `dock` | `antigravity-hud dock` | Optional 2-row bottom pane inside `tmux`, WezTerm, Kitty, or Zellij. |
| `render` | Automatic via `settings.json` `statusLine` | Passive stdin-to-stdout ANSI renderer, exit `0` guaranteed, zero PTY wrapping. |

Keyboard shortcuts:

| Context | Keys | Action |
| :--- | :--- | :--- |
| Inside `wrap` | `Alt+i` / `Alt+h` | Open image preview window / toggle 4-tab dashboard |
| Image preview | `+` `-` `0` `f` | Zoom 100%-400% / reset to fit |
| Image preview | Arrows, `hjkl`, `wasd`, wheel | Pan when zoomed; prev/next image at 100% |
| Image preview | `1`-`9`, `[` `]`, `Tab` | Switch filmstrip image |
| Image preview | `m` / `p` / `x` / `Esc` | Toggle HD vs 24-bit / pin / delete pre-send image / close |
| Dashboard | `1`-`4`, `Tab` / `j` `k` | Switch tabs / move selection |
| Dashboard | `p` / `t` / `g` / `u` / `q` | Cycle preset / theme / language / undo latest checkpoint / close |

Bundled slash skills inside `agy`:
- `/hud` switches presets, themes, secondary-menu language, widget toggles, updates, and `doctor`.
- `/img` inspects, optimizes (`media optimize`, downscales Retina clipboard shots to `<= 1280px`), clears clipboard images while keeping text, or previews pre-send attachments.
- `/undo` lists, diffs, and restores turn-by-turn git shadow checkpoints (`checkpoint list`, `checkpoint diff <n>`, `checkpoint restore <n> [file...]`).
- `/stash` parks and pops prompt text alongside staged images (`stash push "<msg>"`, `stash list`, `stash pop <id>`).

## Configuration

All **137 configuration fields**, **45+ layout `{variables}`**, **33 customizable emojis (`icons.*`)**, **13 progress bar styles**, environment variables, and a complete copy-pasteable `config.json` template are documented in **[docs/CONFIGURATION.md](docs/CONFIGURATION.md)**.

Settings deep-merge partial JSON across four layers (lowest to highest):
1. Built-in defaults (`core.DefaultConfig()`)
2. User config: `~/.gemini/config/plugin_data/antigravity-hud/config.json` (fallback: `~/.gemini/antigravity-cli/hud/config.json`)
3. Project config: `<workspace>/.agents/antigravity-hud.json` then `<workspace>/.antigravity-hud.json`
4. `$AGY_HUD_CONFIG` and environment variables (`AGY_HUD_PRESET`, `AGY_HUD_THEME`, `AGY_HUD_LANG`, `NO_COLOR`, `AGY_HUD_WIDTH`, etc.)

### Configuration Sections Overview

| Section | Fields | Key Options & Highlights | Full Details |
| :--- | :---: | :--- | :--- |
| **Top-level (`Config`)** | 13 | `preset` (`compact`/`standard`/`full`/`zen`), `theme` (8 built-in pure-foreground themes), `language` (8 secondary-menu languages), `lineLayout`, `lineWrap`, `elementOrder`, `lines` (`{variable}` layout templates), `separator`, `pathLevels` (`0..6`), `iconMode`, `osc8Links`, `osc8Actions`, `preferredEditor` | [§2 Top-Level](docs/CONFIGURATION.md#2-top-level-settings-config-13-fields--顶层配置项) |
| **Free Layout (`lines`)** | 45+ vars | Compose any line with composite (`{model}`, `{project}`, `{git}`, `{context}`, `{quota}`, `{speed}`, `{tools}`, `{agents}`, `{media}`, `{controls}`, ...) & atomic variables (`{model_name}`, `{effort}`, `{git_branch}`, `{context_bar}`, `{plan}`, `{quota_bar}`, `{quota_gem}`, `{cost}`, `{duration}`, ...). Empty clauses auto-collapse cleanly. | [§3 Variables](docs/CONFIGURATION.md#3-free-layout-composition--variable-reference-lines--全元素变量与自由组合布局) |
| **Display (`display`)** | 45 | All widget visibility switches (`showPlanTier`, `quotaBarEnabled`, `showToast`, `toastStyle`: `bubble`/`line`/`inline`/`off`, `showClipboard`, ...), **13 progress bar styles** (`barStyle`: `smooth`, `block`, `shaded`, `parallelogram`, `pill`, `pipe`, `segmented`, `diamond`, `dot`, `star`, `thin`, `braille`, `ascii`), bar size (`barWidth`: `0..40`, `barHeight`: `1..3`), and **usage/quota bar modes** (`quotaDisplay`: `summary`, `bar`, `bar-only`, `bar-percent`, `percent`; `quotaBarWidth`: `1..40`; `quotaBarStyle`) | [§5 Display & Bars](docs/CONFIGURATION.md#5-display-settings-display-45-fields--显示进度条与配额配置) |
| **Custom Emojis (`icons`)** | 33 | Customize or hide (`"none"`) any emoji/icon (`icons.context` / `brain`, `icons.quota` / `battery`, `icons.project` / `folder`, `icons.model`, `icons.git`, `icons.speed`, `icons.swarm`, `icons.checkpoint`, ...) | [§9 Icons](docs/CONFIGURATION.md#9-custom-emojis--icons-icons-33-fields--自定义-emoji-与图标) |
| **Git (`git`)** | 10 | `enabled`, `showDirty`, `showAheadBehind`, `showFileStats`, `showStash`, `showWorktree`, `showCheckpoints`, `useIcon`, `timeoutMs`, `cacheTtlSeconds` | [§4 Git](docs/CONFIGURATION.md#4-git-settings-git--gitstatus-10-fields--git-遥测配置) |
| **Thresholds & Checkpoints** | 9 + 3 | `contextWarning`/`contextCompactSoon`/`contextCritical`, `quotaLowWarning`/`quotaLowCritical`, `mediaLargeBytes`, `costMinUsd`; `autoCheckpoint`, `maxCheckpoints`, `maxUntrackedFileBytes` | [§6 & §7](docs/CONFIGURATION.md#6-thresholds-thresholds-9-fields--语义告警阈值) |
| **Colors (`colors`)** | 24 | Override any semantic color token (`#RRGGBB`, 256-color index, or ANSI-16 name) layered over the active theme | [§8 Colors](docs/CONFIGURATION.md#8-colors-colors-24-fields--自定义色彩令牌) |

```sh
antigravity-hud config list
antigravity-hud config set language zh-CN
antigravity-hud config set theme tokyo-night
antigravity-hud config set display.barStyle parallelogram     # 13 styles (default: smooth)
antigravity-hud config set display.barWidth 12                # width 0..40
antigravity-hud config set display.barHeight 2                # height 1..3 stacked rows
antigravity-hud config set display.quotaDisplay bar           # replace usage % with progress bars
antigravity-hud config set icons.context "🧬"                 # customize 🧠 (or "none" to hide)
antigravity-hud config set icons.quota "⚡"                   # customize 🔋
antigravity-hud config set lines "{model_name} {effort} | {project} | {git_branch} ;; {context_bar} {context_pct} | {plan} {quota_bar} {quota_gem} | {dashboard}"
antigravity-hud config reset
```

## CLI Reference

```text
antigravity-hud [render]                              Render statusLine HUD from stdin JSON (<3ms)
antigravity-hud wrap [agy args...]                    Run agy inside pure-Go PTY wrapper (aliases: start, agy)
antigravity-hud media | img <view|preview|clipboard|optimize|clear-clipboard|session>
antigravity-hud dashboard [--tab 1..4]                Open 4-tab command center
antigravity-hud dock [spawn|toggle|--once]            Launch optional 2-row mux dock
antigravity-hud checkpoint | undo <list|diff|create|restore>
antigravity-hud stash <push|list|pop|rm>              Manage prompt draft + media stashes
antigravity-hud config [list|show|get|set|reset|path] Inspect or update configuration
antigravity-hud preset [zen|compact|standard|full|next|list]
antigravity-hud theme [name|next|list]
antigravity-hud action <agy-hud://...>                Dispatch an interactive action URI
antigravity-hud install [--stack] [--shell-hook=false]  # optional custom flags or manual repair (auto-wired on first session)
antigravity-hud update [--check|--version vX.Y.Z|--main|--force|--repo owner/repo|--json]
antigravity-hud uninstall [--delete-logs|--keep-logs|-y|--soft] [--restore]   Clean uninstall (auto-removes all plugin files & hooks; prompts for logs)
antigravity-hud clean-uninstall [--delete-logs|--keep-logs|-y]                Alias for pure/clean uninstall (`purge`)
antigravity-hud setup-links                           Generate tmux, WezTerm, and OS agy-hud:// handlers
antigravity-hud doctor                                Run CLI, settings, binary, and cached-update checks
antigravity-hud hook <event>                          Lifecycle hook handler for hooks.json
antigravity-hud mcp                                   Zero-tool stdio auto-bootstrap MCP server for mcp_config.json
antigravity-hud bench [--runs 50]                     Measure render latency
antigravity-hud version                               Print version
```

## Architecture

Cold `render` latency runs around `1.8-2.7 ms` p99 (`< 0.05 ms` on unchanged transcript tails) with **0 external Go dependencies**, `CGO_ENABLED=0`, **zero `net/http`/`crypto/tls` binary bloat**, pure-Go ConPTY & Win32 Console APIs on Windows alongside `/dev/ptmx` on Unix, compiled cached custom-layout template ASTs (`sync.Map`), and 0 runtime network calls. Package layout across all 20 Go packages, PTY/ConPTY & DEC 2026 internals, zero-touch cross-platform auto-install, multi-shell hooks, non-blocking background hydration, zero-restart hot-apply, and `curl`/`wget`/`PowerShell`/`file://` updater rollback mechanics are documented in [ARCHITECTURE.md](ARCHITECTURE.md).

---

## 简体中文说明

`antigravity-hud` 是 Google Antigravity CLI (`agy`) 的状态栏 HUD 与终端辅助工具，仅使用 Go 1.25+ 标准库编写（零外部依赖、零 CGO、零 `net/http` 与 `crypto/tls` 体积膨胀），在 **Windows（原生 ConPTY + Win32 控制台 + PowerShell/CMD 零接触自举）、macOS、Linux 与 WSL2** 上提供完全一致的一等公民体验，运行期不发起网络请求，`render` 延迟在 3 ms 以内。

### 跨平台与全终端支持

无需预先安装 Go、Node、Python、`tmux`、WSL/Git Bash 或管理员权限，全平台开箱即用：

| 平台 | 原生 PTY 与控制台引擎 | 多 Shell 自动钩子与 PATH 接入 | 剪贴板、截图与文件管理器 |
| :--- | :--- | :--- | :--- |
| **Windows 10/11**（`amd64`、`arm64`） | 纯 Go **ConPTY**（`CreatePseudoConsole`）+ **Win32 控制台** 原始/VT 模式与 120 ms 窗口尺寸实时监听（`kernel32.dll` / `user32.dll`，零 CGO） | 零接触 **PowerShell 7 与 Windows PowerShell 5.1** `agy` 封装 + `bin/antigravity-hud.cmd` 零依赖自举（水合后 `PATHEXT` 直接拉起 `antigravity-hud.exe`）+ **免管理员权限 `antigravity-hud.cmd` PATH 垫片** | 原生 Win32 UTF-16 `CF_UNICODETEXT` + PowerShell 图片剪贴板、`Pictures\Screenshots` / OneDrive 截图发现、Explorer |
| **macOS**（`arm64`、`amd64`） | 纯 Go `/dev/ptmx` PTY、原始 `termios`、`TIOCGWINSZ`、实时 `SIGWINCH` | 零接触 **`zsh`**、**`bash`**、**`fish`** `agy` 封装 + `~/.local/bin/antigravity-hud` 软链接 | `pbcopy`/`pbpaste` + OSC 52、macOS 截图发现、Finder |
| **Linux**（`amd64`、`arm64`）与 **WSL2** | 纯 Go `/dev/ptmx` PTY、原始 `termios`、`TIOCGWINSZ`、实时 `SIGWINCH` | 零接触 **`zsh`**、**`bash`**、**`fish`** `agy` 封装 + `~/.local/bin/antigravity-hud` 软链接 | `wl-copy`/`wl-paste`、`xclip`、`xsel` + WSL2 自动回退 `clip.exe`/`powershell.exe`、XDG 截图发现、`xdg-open` / WSL2 Explorer |

全面适配所有现代终端（自动识别真彩/色彩降级、SGR 鼠标、DEC 2026 同步帧与最佳图片渲染协议）：
- **Kitty 图形协议（Retina 高清）：** Kitty、Ghostty、WezTerm、Konsole
- **iTerm2 内联图像（OSC 1337）：** iTerm2、WezTerm、Rio、Tabby
- **24 位真彩半块字符（`▀`）与通用模式：** Windows Terminal、Alacritty、Warp、Foot、Hyper、macOS Terminal.app、VS Code、Cursor、Zed、JetBrains（`JediTerm`）、VTE/GNOME Terminal、Contour、ConEmu/Cmder、`tmux`、GNU `screen`（含 OSC 52 DCS 透传）与 Zellij

### 主要功能

- 通过 `antigravity-hud wrap`（自动注入 `zsh`、`bash`、`fish` 与 Windows `PowerShell` 的 `agy` 函数）启动 `agy` 时自带纯 Go PTY/ConPTY 鼠标封装：不依赖 `tmux`，默认关闭 OSC 8 链接弹窗，鼠标悬停胶囊显示下划线、单击展开内联抽屉；**单击项目目录（`📁 ...`）可直接打开系统文件管理器（macOS Finder / Windows & WSL2 Explorer / Linux `xdg-open`），右键复制路径**；支持**鼠标拖选正文实时高亮并松手自动复制到系统剪贴板**（双击选词复制），使用 DEC 2026 合并帧减少闪烁，滚轮自动回退终端原生滚动。
- 默认 `standard` 预设即显示套餐徽章与绿色配额进度条（`🔋 [Ultra] ██▎░░`），配额按活跃模型组拆分（`Gem` 为 Gemini，`C/G` 为 Claude/GPT），同时显示 `5h` 与 `week` 窗口余量、重置倒计时和消耗速率，并支持通过 `display.quotaDisplay` 将用量读数替换为进度条。
- 高度可定制视觉与布局：保留默认绿色平滑进度条并提供 **13 种进度条样式**（支持宽度 `0..40`、多行高度 `1..3`）、**33 个可自定义 Emoji/图标（`icons.*`）**，以及经编译缓存 AST 加速的**全元素 `{变量}` 多行自由组合布局模板（`lines`）**。
- 主状态栏、`Agents` 抽屉和控制中心 Tab 1 仅显示当前会话的子代理和 `/swarm` 状态，跨工作区会话统一放在 Tab 4。
- 粘贴、拖拽或暂存的待发送图片会显示在状态栏托盘里。按 `Alt+i` 或点 `[🔍]` 可打开图片预览窗（优先 Kitty Graphics / iTerm2 OSC 1337，否则回退 24 位半块字符 `▀`），支持 100%-400% 缩放、平移、固定（`p`）和发送前单张删除（`[×]`）；按 `Enter` 提交剩余图片并清空未固定项。
- 每轮对话通过 `git stash create` 记录离分支检查点供 `/undo` 回滚（不改动 `HEAD`、暂存区或 `refs/stash`）；`/stash` 可将 Prompt 草稿和待发图片一起暂存。二级菜单（抽屉、控制中心、图片预览窗）支持 `zh-CN` 等 8 种语言，主状态栏保持紧凑英文和符号。

### 一键安装

在 **Windows（PowerShell / CMD / Git Bash）、macOS、Linux 与 WSL2** 上均零前置依赖、无需克隆仓库或手动运行安装脚本，单条命令即可完成安装：

```sh
agy plugin install https://github.com/redpeak5421/antigravity-hud
```

需要固定版本或分支时，在地址后追加 `/tree/v0.1.0` 即可；重复执行 `agy plugin install` 会原地更新。

执行 `agy plugin install` 后直接打开 `agy`，即自动完成全部安装与升级同步（全程无需手工执行 `install`）：
- **跨平台启动自举（`mcp_config.json`）：** 在 `agy` 启动时（早于首条对话）直接以 `"command": "./bin/antigravity-hud"`、`"args": ["mcp"]`、`"cwd": "${PLUGIN_ROOT}"` 拉起无 `/bin/sh` 依赖、零工具、零上下文 Token 占用的自举进程，采用零阻塞握手 + 后台水合（绝不拖慢 `agy` 启动）：
  - **macOS / Linux / WSL2 / Git Bash：** `bin/antigravity-hud` 自动下载并按 `checksums.txt` 校验 SHA-256 的预编译原生二进制（装有 Go 1.25+ 时可回退本地 `go build`，否则回退最新已验证 Release），原地原子替换自身并清理非运行期仓库文件（仅保留 `plugin.json`、`hooks.json`、`mcp_config.json`、`bin/antigravity-hud`、`bin/antigravity-hud.cmd`、`skills/`、`assets/` 与 `LICENSE`）。
  - **Windows（PowerShell / CMD）：** 首次冷启动时由 Windows `PATHEXT` 自动将 `./bin/antigravity-hud` 解析到零依赖批处理启动器 `bin/antigravity-hud.cmd`，通过系统自带 `curl.exe` 与 `tar.exe`（回退 PowerShell）下载并校验 SHA-256 后解压出 `bin/antigravity-hud.exe`；水合完成后 `PATHEXT`（`.EXE` 优先于 `.CMD`）将以 `< 1 ms` 直接运行原生 `antigravity-hud.exe`。
- **零接触多 Shell 钩子与免管理员 PATH 接入（`installer.EnsureInstalled()`）：** 带版本戳自动同步首次安装及后续每次升级：
  - 原子写入 `~/.gemini/antigravity-cli/settings.json`（Windows 为 `%USERPROFILE%\.gemini\antigravity-cli\settings.json`）的 `statusLine`（保留已有配置并备份原有命令）、生成默认 `config.json`（默认关闭 `osc8Links`/`osc8Actions` 彻底避免终端弹窗）。
  - Unix 平台在 `~/.local/bin`（或用户可写 `$PATH` 目录）维护 `antigravity-hud` 软链接；**Windows 平台在无管理员权限/未开启开发者模式时自动降级写入轻量 `antigravity-hud.cmd` PATH 垫片**。
  - 自动幂等写入无硬编码路径动态 `agy` PTY 封装钩子，全面覆盖 **`zsh`**（`~/.zshrc` 及 `$ZDOTDIR/.zshrc`）、**`bash`**（`~/.bashrc` 及已有 `~/.bash_profile`）、**`fish`**（`~/.config/fish/conf.d/antigravity-hud.fish`）与 **Windows `PowerShell`**（PowerShell 7 与 Windows PowerShell 5.1 配置文件，可通过 `AGY_HUD_SKIP_SHELL_RC=1` 或 `--shell-hook=false` 关闭）。
  - 若全新机器首次启动 `agy` 时 `settings.json` 原先尚无 `statusLine` 而未在当次立即显示，运行一次 `/statusline on` 或重开一次 `agy` 即可；新开终端标签页（或重载一次 Shell 配置）即可启用直连 PTY/ConPTY 鼠标单击抽屉。
- **纯净卸载（`antigravity-hud uninstall` / `clean-uninstall` / `purge`）：** 自动注销并删除插件目录（`plugins/antigravity-hud`）、移除 `settings.json` 中的 `statusLine`（默认自动恢复先前备份的原状态栏命令）、清理全部 Shell 钩子（并删除仅由插件创建的空 PowerShell/fish 配置文件）、移除 PATH 软链接 / Windows `.cmd` 垫片、反注册并删除系统 `agy-hud://` 协议处理器，同时彻底清理所有插件配置、缓存、会话状态、暂存图片、草稿箱、检查点、`brain/*/scratch/hud-staged` 与临时文件；对**插件日志文件（`plugin_data/antigravity-hud/logs/`）会交互式询问用户确认是否一并删除**（非交互场景可用 `--delete-logs`、`--keep-logs` 或 `-y` 指定）。若只想临时解绑保留文件，可附加 `--soft`。
- 如需自定义参数或手动修复，仍可运行 `antigravity-hud install [--stack] [--shell-hook=false]`；使用 `antigravity-hud doctor` 进行零网络诊断。源码安装方式见上方 [Install](#install)。

### 在线更新与免重启热生效

使用 `update`（别名 `upgrade`、`self-update`）从 GitHub 一键检查并安装已校验更新：

```sh
antigravity-hud update --check              # 仅检查最新版本，不改动本地文件
antigravity-hud update                      # 更新到最新 GitHub Release（SHA-256 校验，失败自动回滚）
antigravity-hud update --version v0.2.0     # 安装指定版本
antigravity-hud update --main               # 直接更新到 main 分支最新代码
```

支持 `--force`、`--repo <owner/repo>` 和 `--json`。更新器保持零 `net/http`/`crypto/tls` 依赖，自动按 `curl` → `wget` → `powershell.exe`/`pwsh`（`Invoke-WebRequest`）链式回退，校验 `checksums.txt` SHA-256 后原子切换插件与原生二进制（Windows 下同步保留 `bin/antigravity-hud.cmd` 与 `bin/antigravity-hud.exe`），失败自动回滚；若仓库尚未发布 Release，则自动回退到 `--main` 流程。`doctor` 只读取本地缓存的检查结果，诊断时不访问网络。

所有更新与配置修改（`antigravity-hud update`、`agy plugin install`、`config set`、`preset`、`theme`）均采用免重启、免重载环境的热生效机制，无需重启 `agy` 或重载 Shell 配置：
- 覆盖升级已有二进制时，`bin/antigravity-hud` / `bin/antigravity-hud.cmd` 执行非阻塞后台水合（`AGY_HUD_BG_HYDRATE=1`），被动 `render`/`hook` 调用立即返回，不掉帧、不超时。
- 更新与配置变更会自动通知活跃会话（Unix 下广播 `SIGWINCH`），运行中的 `agy` 窗口立即重绘新版本与新设置。
- 长驻 `antigravity-hud wrap` 会检测磁盘上的新版二进制，在不重启 `agy` 的情况下将 `agy-hud://` 点击、`Alt+h` 控制中心与 `Alt+i` 图片预览弹窗（`AGY_HUD_MODAL_CHILD=1`）热委派给新二进制。
- 长驻 `antigravity-hud dock` 会在同一复用器窗格内通过 `syscall.Exec` 原地热重启。
- 动态 `agy` Shell 钩子（`zsh` / `bash` / `fish` / `PowerShell`）与 PATH 软链接 / Windows `antigravity-hud.cmd` 垫片自动解析升级后的二进制，全程无需重新加载环境。

### 配置说明与明细

全部 **137 项配置字段**、**45+ 自由布局 `{变量}`**、**33 项自定义 Emoji（`icons.*`）**、**13 种进度条样式**、环境变量与完整 `config.json` 模板均详见双语手册 **[docs/CONFIGURATION.md](docs/CONFIGURATION.md)**：

| 配置模块 | 字段数 | 核心可配置项 | 详细文档 |
| :--- | :---: | :--- | :--- |
| **顶层配置** | 13 | `preset`（4 种预设）、`theme`（8 套纯前景色主题）、`language`（8 种二级菜单语言）、`lineLayout`、`lineWrap`、`elementOrder`、`lines`（`{变量}` 自由多行模板）、`separator`、`pathLevels`（`0..6`）、`iconMode`、`osc8Links`/`osc8Actions`、`preferredEditor` | [§2 顶层配置](docs/CONFIGURATION.md#2-top-level-settings-config-13-fields--顶层配置项) |
| **自由布局变量 (`lines`)** | 45+ 变量 | 自由组合 `{model}`、`{project}`、`{git}`、`{context}`、`{quota}` 等 14 个组合模块，以及 `{model_name}`、`{effort}`、`{git_branch}`、`{context_bar}`、`{plan}`、`{quota_bar}`、`{quota_gem}`、`{cost}`、`{duration}` 等 31 个原子变量，空子句与空行自动折叠 | [§3 全元素变量](docs/CONFIGURATION.md#3-free-layout-composition--variable-reference-lines--全元素变量与自由组合布局) |
| **显示与进度条 (`display`)** | 45 | 全部组件开关（`showPlanTier`、`quotaBarEnabled`、`showToast`、`toastStyle` 悬浮气泡/独立末行、`showClipboard` 等）、**13 种进度条样式**（`barStyle`：`smooth` / `block` / `shaded` / `parallelogram` / `pill` / `pipe` / `segmented` / `diamond` / `dot` / `star` / `thin` / `braille` / `ascii`）、宽高定制（`barWidth` `0..40`、`barHeight` `1..3`）、**用量配额进度条模式**（`quotaDisplay`：`summary` / `bar` / `bar-only` / `bar-percent` / `percent`、`quotaBarWidth`、`quotaBarStyle`） | [§5 显示与进度条](docs/CONFIGURATION.md#5-display-settings-display-45-fields--显示进度条与配额配置) |
| **自定义 Emoji (`icons`)** | 33 | 自定义或隐藏（`"none"`）全部图标与 Emoji，例如 `icons.context`（别名 `brain`）、`icons.quota`（别名 `battery`）、`icons.project`（别名 `folder`）、`icons.model`、`icons.git` 等 | [§9 自定义图标](docs/CONFIGURATION.md#9-custom-emojis--icons-icons-33-fields--自定义-emoji-与图标) |
| **Git / 阈值 / 检查点 / 色彩** | 10 + 9 + 3 + 24 | `git.*`、`thresholds.*`、`checkpoints.*` 与 `colors.*`（支持 `#RRGGBB`、256 色与 ANSI-16 名称） | [§4–§8 详解](docs/CONFIGURATION.md#4-git-settings-git--gitstatus-10-fields--git-遥测配置) |

常用操作与 CLI 配置示例：
- `wrap` 内按 `Alt+i` 打开图片预览窗，按 `Alt+h` 打开四标签控制中心；控制中心内按 `p` / `t` / `g` 切换预设、主题和二级菜单语言。
- 在 `agy` 中可直接使用 `/hud`、`/img`、`/undo`、`/stash` 四个斜杠命令。

```sh
antigravity-hud config set language zh-CN                       # 切换二级菜单中文
antigravity-hud config set display.barStyle parallelogram       # 切换进度条样式（共 13 种）
antigravity-hud config set display.barWidth 12                  # 自定义进度条宽度（0..40）
antigravity-hud config set display.barHeight 2                  # 多行加厚进度条（1..3 行）
antigravity-hud config set display.quotaDisplay bar             # 用量配额替换为进度条
antigravity-hud config set icons.context "🧬"                   # 自定义 🧠 Emoji（设为 none 隐藏）
antigravity-hud config set icons.quota "⚡"                     # 自定义 🔋 Emoji
antigravity-hud config set lines "{model_name} | {project} | {git_branch} ;; {context_bar} {context_pct} | {plan} {quota_bar} {quota_gem} | {dashboard}"
```

架构与更新机制见 [ARCHITECTURE.md](ARCHITECTURE.md)。

---

## License

[MIT](LICENSE) (c) 2026 redpeak5421.
