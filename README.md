<div align="center">

<img src="assets/logo.svg" alt="Antigravity HUD Logo" width="80" height="80" />

# antigravity-hud

Statusline HUD, PTY mouse wrapper, in-terminal image viewer, and turn checkpoint tool for Google Antigravity CLI (`agy`).

[![Go 1.25+ Stdlib](https://img.shields.io/badge/Go_1.25+-0_External_Deps-00ADD8?style=flat-square&logo=go)](#install)
[![Platforms](https://img.shields.io/badge/OS-Windows_%7C_macOS_%7C_Linux_%7C_WSL2-3B82F6?style=flat-square)](#platforms--terminals)
[![Render Latency](https://img.shields.io/badge/Render_p99-%3C_3ms-10B981?style=flat-square)](#architecture)
[![License](https://img.shields.io/badge/License-MIT-64748B?style=flat-square)](LICENSE)

**English** · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Русский](README.ru.md) · [Français](README.fr.md) · [Deutsch](README.de.md)

[Platforms & Terminals](#platforms--terminals) · [Install](#install) · [Update](#update) · [Uninstall](#uninstall) · [Usage](#usage) · [Configuration](#configuration) · [CLI Reference](#cli-reference)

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

**Windows** — For single clicks in CMD or without the `agy` hook, run `antigravity-hud wrap`. Set `AGY_HUD_ALTSCREEN=0` to disable automatic alternate screen selection. Mintty requires `stty.exe` on PATH.

## Install

One-click install directly from GitHub on **Windows (PowerShell / CMD / Git Bash), macOS, Linux, and WSL2** — zero external prerequisites and no manual `install` script needed:

```sh
agy plugin install https://github.com/redpeak5421/antigravity-hud
```

To pin a specific tag or branch, append `/tree/<ref>` (for example `.../antigravity-hud/tree/v0.1.0`). Re-running `agy plugin install` upgrades the installed plugin in place.

What happens automatically when you launch `agy` after `agy plugin install` (zero manual `install` required):
- **Cross-platform startup bootstrap (`mcp_config.json`):** Launches a zero-tool, zero-token-overhead stdio bootstrapper (`"command": "./bin/antigravity-hud"`, `"args": ["mcp"]`, `"cwd": "${PLUGIN_ROOT}"`, with no `/bin/sh` dependency) immediately at `agy` startup with non-blocking background hydration so `agy` startup is never delayed even on slow or offline networks:
  - **macOS, Linux, WSL2 & Git Bash:** `bin/antigravity-hud` downloads the SHA-256-verified prebuilt release binary (falling back to local `go build` if Go 1.25+ is present, or the latest verified GitHub Release), atomically replaces itself in place, and prunes non-runtime repo files (keeping only `plugin.json`, `hooks.json`, `mcp_config.json`, `bin/antigravity-hud`, `bin/antigravity-hud.cmd`, `skills/`, `assets/`, and `LICENSE`).
  - **Windows (PowerShell & CMD):** Windows `PATHEXT` automatically resolves `./bin/antigravity-hud` to `bin/antigravity-hud.cmd` on cold first run, downloads & SHA-256-verifies `antigravity-hud_<ver>_windows_<arch>.zip` via stock Windows `curl.exe` & `tar.exe` (with built-in PowerShell fallback), and writes the runtime binary into `%USERPROFILE%\.gemini\config\plugin_data\antigravity-hud\bin\antigravity-hud.exe` (outside `plugins\antigravity-hud` so `agy plugin install` / `uninstall` never hits file locks on Windows).
- **Zero-touch multi-shell & PATH wiring (`installer.EnsureInstalled()`):** Version-stamped so future `agy plugin install` upgrades automatically sync too:
  - Wires `statusLine` in `~/.gemini/antigravity-cli/settings.json` (`%USERPROFILE%\.gemini\antigravity-cli\settings.json` on Windows, preserving existing keys and backing up any previous command for `uninstall --restore`).
  - Creates default `config.json` (with `osc8Links` and `osc8Actions` off by default so terminals never show link security popups — optional OS link handlers remain strictly opt-in via `antigravity-hud setup-links`).
  - Installs CLI access onto `PATH`: an atomic `antigravity-hud` symlink in `~/.local/bin` (or an active user-writable `$PATH` directory) on Unix, or a **no-admin `antigravity-hud.cmd` PATH shim** on Windows whenever symlink creation is unavailable.
  - Installs idempotent, dynamic path-free `agy` PTY wrapper hooks across **`zsh`** (`~/.zshrc` & `$ZDOTDIR/.zshrc`), **`bash`** (`~/.bashrc` & existing `~/.bash_profile`), **`fish`** (`~/.config/fish/conf.d/antigravity-hud.fish`), and **Windows `PowerShell`** (`Documents\PowerShell\Microsoft.PowerShell_profile.ps1` & `Documents\WindowsPowerShell\Microsoft.PowerShell_profile.ps1`; opt out with `AGY_HUD_SKIP_SHELL_RC=1` or `--shell-hook=false`), and notifies active sessions to repaint.
  - On the very first launch before `settings.json` ever had `statusLine`, `agy` loads `settings.json` at process startup — if the HUD bar isn't already visible in that initial session, run `/statusline on` or reopen `agy` once (and open a new terminal tab or reload your shell profile once to activate direct mouse-click drawers).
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

Useful flags: `--force` (reinstall, downgrade, or replace inside a git checkout), `--repo <owner/repo>` (override `$AGY_HUD_REPO`, default `redpeak5421/antigravity-hud`), and `--json`.

All updates (`antigravity-hud update`, `agy plugin install`, `config set`, `preset`, `theme`) hot-apply immediately without restarting `agy` or reloading your shell profile:
- When upgrading over an existing binary, `bin/antigravity-hud` / `bin/antigravity-hud.cmd` runs non-blocking background hydration (`AGY_HUD_BG_HYDRATE=1`) so passive `render`/`hook` calls serve immediately and never drop a frame or time out.
- Updates and config mutations notify active sessions (`SIGWINCH` on Unix via `NotifyActiveSessions`) so running `agy` windows immediately redraw with the new version and settings.
- Long-running `antigravity-hud wrap` detects upgraded binaries on disk and hot-delegates `agy-hud://` clicks, `Alt+h` Dashboard, and `Alt+i` Image Viewer modals (`AGY_HUD_MODAL_CHILD=1`) to the new binary without restarting `agy`.
- Long-running `antigravity-hud dock` hot-re-execs (`syscall.Exec`) in place inside the same multiplexer pane.
- The dynamic path-free `agy` shell hooks (`zsh`, `bash`, `fish`, `PowerShell`) and PATH symlink / Windows `antigravity-hud.cmd` shim resolve upgrades automatically with zero shell reload.

Release updates use a zero-`net/http` fetcher fallback chain (`curl` → `wget` → `powershell.exe`/`pwsh` `Invoke-WebRequest`), verify SHA-256 digests against `checksums.txt` before extracting, update both the installed plugin bundle (`antigravity-hud-plugin.zip`, preserving `bin/antigravity-hud.cmd` alongside `bin/antigravity-hud.exe` on Windows) and the native binary, and swap `~/.gemini/config/plugins/antigravity-hud` atomically with rollback on failure. If a repository has no published releases yet, `--check` reports that and `update` falls back to `--main`. Checking writes a small cache file (`update-check.json`) that `antigravity-hud doctor` reads passively without touching the network.

## Uninstall

`antigravity-hud uninstall` (aliases: `clean-uninstall`, `purge`, `remove`) performs a **Pure / Clean Uninstall** by default — removing the plugin bundle, hooks, PATH links, OS protocol handlers, and all files written to disk by the plugin — while **asking for confirmation before deleting plugin logs**.

```sh
antigravity-hud uninstall                   # interactive pure uninstall (prompts [y/N] before deleting logs)
antigravity-hud uninstall --keep-logs       # pure uninstall, keep plugin_data/antigravity-hud/logs/
antigravity-hud uninstall --delete-logs     # pure uninstall, also delete plugin logs without prompting
antigravity-hud uninstall --soft            # legacy soft unwire: remove hooks/statusLine only, keep plugin & data
```

| Flag | Default (Pure Uninstall) | Purpose |
| :--- | :---: | :--- |
| `--delete-logs`, `--purge-logs` | prompt `[y/N]` | Delete plugin logs (`plugin_data/antigravity-hud/logs/` and top-level `*.log`/`*.jsonl` in plugin data) without prompting |
| `--keep-logs` | — | Preserve plugin logs without prompting |
| `-y`, `--yes` | `false` | Non-interactive confirmation (`yes` to delete logs) |
| `--restore` | `true` (pure) / `false` (`--soft`) | Restore the pre-HUD `statusLine` backup in `settings.json` when available |
| `--soft`, `--keep-data` | `false` | Only remove `statusLine` and shell hooks; leave `plugins/antigravity-hud` and `plugin_data/antigravity-hud` intact |
| `--json` | `false` | Emit a structured JSON cleanup report (`CleanUninstallReport`) |

- **Uninstalling via `/hud` or `/plugins` inside `agy`:**
  - Asking `/hud` to uninstall first prompts you whether to keep or delete plugin logs, then invokes `--keep-logs` or `--delete-logs`.
  - Uninstalling from Antigravity's native `/plugins` UI or running `agy plugin uninstall antigravity-hud` automatically triggers clean-up on the next `settings.json` hook/statusLine check (preserving logs until explicitly deleted).
- **What gets removed automatically:**
  1. Unregisters via `agy plugin uninstall antigravity-hud` and deletes `~/.gemini/config/plugins/antigravity-hud` plus any leftover `.antigravity-hud.stage-*` / `.antigravity-hud.bak-*` directories.
  2. Stops active `dock-*.pid` background processes and removes/restores `statusLine` in `settings.json` (preserving all other user keys with lossless integer precision).
  3. Removes managed `agy` wrapper hooks from `zsh`, `bash`, `fish`, and Windows PowerShell 7 / 5.1 (including OneDrive `Documents`); deletes HUD-created PowerShell and `fish` profile files if empty after hook removal.
  4. Removes PATH symlinks (`~/.local/bin/antigravity-hud`, user `PATH` entries) and Windows `.cmd` shims.
  5. Unregisters (`lsregister -u` on macOS) and deletes OS `agy-hud://` protocol handlers (`.app`, Windows `HKCU` registry entries, Linux `.desktop` entry).
  6. Cleans `plugin_data/antigravity-hud/` (`config.json`, `bin/`, `cache/`, `state/`, `staged/`, `stashes/`, `checkpoints/`, `integrations/`, stamps), secondary `~/.gemini/antigravity-cli/hud/config.json`, custom `$AGY_HUD_CONFIG` (`*antigravity-hud*`), `brain/*/scratch/hud-staged`, and `/tmp` / `%TEMP%` HUD temp files.
  7. On Windows, renames any currently running `antigravity-hud.exe` into `%TEMP%` so `plugin_data\antigravity-hud` deletes synchronously, then cleans up the temp binary via a detached post-exit sweeper (`.cmd` shims use single-line `& exit /b` to avoid `batch file not found` errors).
- **Safety boundary:** Never modifies or deletes Antigravity CLI's own logs (`~/.gemini/antigravity-cli/log/`) or conversation transcripts/artifacts (`transcript*.jsonl`).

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
- `/hud` switches presets, themes, secondary-menu language, widget toggles, updates, pure uninstall, and `doctor`.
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

## License

[MIT](LICENSE) (c) 2026 redpeak5421.
