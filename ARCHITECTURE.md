# `antigravity-hud` Systems Architecture / 系统架构说明

[English](#1-architectural-principles--runtime-invariants) · [简体中文](#简体中文架构说明)

> **Target Platform:** Google Antigravity CLI (`agy` v1.5.23+) on **Windows 10/11 (native ConPTY + Win32 Console), macOS, Linux, and WSL2**  
> **Toolchain:** Go `1.25+` — **100% Pure Go Standard Library (Zero external dependencies in `go.mod`, `CGO_ENABLED=0`, zero `net/http` or `crypto/tls`)**  
> **Module Path:** `github.com/redpeak5421/antigravity-hud`  
> **Binary Target:** `bin/antigravity-hud` (portable POSIX `sh` bootstrapper) + `bin/antigravity-hud.cmd` (zero-prerequisite Windows batch bootstrapper) — atomically hydrate native Mach-O / ELF / PE (`antigravity-hud.exe`) binaries in installed plugins for `< 3 ms` cold render latency and zero runtime network calls

---

## 1. Architectural Principles & Runtime Invariants

1. **Zero External Dependencies (`go 1.25+` Stdlib Only, Zero CGO, Zero `net/http`/`crypto/tls`):**
   - `go.mod` contains zero `require` directives and Release CI verifies zero `net/http` or `crypto/tls` imports in `./cmd/antigravity-hud` across all 6 targets (`darwin`/`linux`/`windows` × `amd64`/`arm64`). Everything—JSON/JSONL streaming, compiled cached custom-layout template ASTs, PNG/JPEG/GIF/WebP header parsing, pure-Go bilinear image scaling and PNG encoding, Kitty/iTerm2/24-bit `▀` image rendering, Unix `/dev/ptmx` PTY & raw `termios` ioctls, **Windows 10/11 ConPTY (`CreatePseudoConsole`) & Win32 Console / UTF-16 `CF_UNICODETEXT` clipboard APIs via `syscall.NewLazyDLL("kernel32.dll")` / `"user32.dll"`**, SGR/X10 mouse parsing, Kitty CSI-u / xterm `modifyOtherKeys` key decoding, and atomic file I/O—is implemented directly on the Go standard library.
2. **100% Passive Runtime Telemetry (Zero Runtime Network Calls):**
   - `antigravity-hud` never issues outbound HTTP/API requests during runtime (`render`, `statusline`, `wrap`, `dashboard`, `dock`, `media`, `hook`, `doctor`). Telemetry is gathered strictly from `agy`'s `statusLine` stdin JSON, incremental `pread` tailing of local `transcript.jsonl` files, passive `/swarm` JSON/JSONL reads, and mtime-gated `git --no-optional-locks` queries. Outbound network access is strictly confined to explicit `antigravity-hud update` invocations and one-time SHA-256-verified GitHub Release hydration in `bin/antigravity-hud`; an AST test enforces zero `net/http` or `internal/updater` imports across `internal/render`, `internal/hooks`, `internal/telemetry`, and `cmd/antigravity-hud/cmd_render_hook.go`.
3. **Circuit-Breaker Immunity:**
   - `agy` disables custom `statusLine` commands after consecutive non-zero exits. The `render`, `statusline`, and `hook` subcommands wrap execution in a top-level `recover()` safety net and unconditionally return exit code `0`.
   - `render` and `hook` paths never mutate `/dev/tty` raw mode or emit SGR mouse-capture sequences; interactive mouse tracking is strictly confined to `wrap`, `dock`, `dashboard`, and `media view`.
4. **Strict Current-Conversation & Per-Window Isolation (`pending-<wrapID>`):**
   - Each `antigravity-hud wrap` invocation generates a unique `AGY_HUD_WRAP_ID` and tracks its active conversation via `WrapSessionPointerPath(wrapID)` (`state/wrap-<wrapID>.json`).
   - Before a brand-new wrapped `agy` window receives its first conversation ID, session resolution stays isolated to `pending-<wrapID>` rather than falling back to `latest.json`. As a result, new windows never inherit another window's `/swarm` roster, active subagents, or pre-submission staged media tray.
   - The inline HUD bar, `Agents` drawer, and Dashboard Tab 1 (`1: Current Agents`) are strictly scoped to the active conversation; cross-workspace multi-session and running-agent discovery lives in Dashboard Tab 4 (`4: Global Settings`).
5. **Strict Plugin Validation Compliance:**
   - All slash commands live under `skills/<name>/SKILL.md` (no legacy `commands/` or `workflows/` directories), each with exact YAML frontmatter `name: <folder>`, a non-empty `description`, and size `<= 24,000` bytes.
   - All 20 packages ship hermetic `*_test.go` suites isolating state under `t.TempDir()` (`PLUGIN_DATA` / `AGY_HUD_DATA_DIR` / `ANTIGRAVITY_APP_DATA_DIR`).

---

## 2. Package Dependency Architecture (All 20 Packages)

```mermaid
flowchart TD
    CMD["cmd/antigravity-hud\nCLI Router · Wiring · Subcommands"]

    subgraph UI["Interactive TUI & PTY Layer"]
        PTY["internal/ptywrap\nDirect-Child /dev/ptmx & Windows ConPTY · DEC 2026\nCSI-u Paste/Enter · Zero-Alloc Overlays · Hot-Delegation"]
        VIEW["internal/imgviewer\nDedicated HD TUI Image Preview Sub-Window\nKitty · iTerm2 · 24-bit · Modal Child Pipe"]
        DASH["internal/dashboard\n4-Tab Fullscreen Command Center\nAgents · Context · Git/Media · Modal Child Pipe"]
        DOCK["internal/dock\nOptional 2-Row Mux Split Strip\nAuto-Resizing Drawers · syscall.Exec Hot-Reload"]
    end

    subgraph REND["Rendering, Localization & Config Layer"]
        RND["internal/render\n4 Presets · Compiled Template AST Cache · 13 Bar Styles\n8 Drawers · Multi-Window Quota · Rect Hitmaps"]
        I18N["internal/i18n\n8-Language Secondary Menus\nen · zh-CN · zh-TW · ja · ko · ru · fr · de"]
        THM["internal/theme\n8 Pure-FG Palettes · Universal Terminal Tier Detection\nTrueColor->256->16 · OSC 8 Guard · IDE Deep-Links"]
        CFG["internal/config\n4-Layer Partial JSON Merge\nEnv Overrides · Fault-Tolerant Validator"]
        WID["internal/width\nANSI Strip · ASCII Fast-Path · EastAsian/Emoji\nGrapheme Truncate · TIOCGWINSZ & Win32 Console"]
    end

    subgraph DATA["Telemetry, Hooks & Native UX Layer"]
        TEL["internal/telemetry\nO(delta) Transcript Tailer · Swarm Reader\nMtime Git Cache · Conditional Scans · Ports"]
        HK["internal/hooks\nSessionStart · Pre/PostInvocation\nPre/PostTool · Stop Lifecycle Handlers"]
        MED["internal/media\nImage Headers · Win/WSL/Unix Clipboard · Mtime Shots\nPre-Send Staged Tray · HiRes Placements"]
        CHK["internal/checkpoint\nOff-Branch git stash create (/undo)\nUntracked Backups · Diff & File Restore"]
        STS["internal/stash\nPrompt Draft + Media Vault (/stash)\nPush · Pop (Clipboard + OSC 52) · List"]
    end

    subgraph INFRA["Terminal, Actions, Installer, Updater & Core Foundation"]
        ACT["internal/actions\nagy-hud:// URI Router · External Links\nAtomic UI State · NotifyActiveSessions SIGWINCH"]
        TRM["internal/term\nUnix Termios & Win32 Console/Clipboard · Live Resize\nSGR/X10 Mouse · DEC 2026 · OSC 52 (tmux/screen)"]
        INS["internal/installer\nEnsureInstalled · Multi-Shell (zsh/bash/fish/PS)\nUnix Symlink & Win .cmd PATH Shim · Doctor"]
        UPD["internal/updater\nZero-net/http Fetcher (curl/wget/PowerShell/file)\nSHA-256 · Atomic Swap · Live Hot-Apply"]
        CORE["internal/core\nShared Types · Stdin/Hook Models · Config\nCanonical Paths · Atomic JSON/JSONL"]
    end

    CMD --> PTY
    CMD --> VIEW
    CMD --> DASH
    CMD --> DOCK
    CMD --> RND
    CMD --> TEL
    CMD --> HK
    CMD --> MED
    CMD --> CHK
    CMD --> STS
    CMD --> ACT
    CMD --> INS
    CMD --> UPD

    PTY --> ACT
    PTY --> TRM
    PTY --> CORE

    VIEW --> ACT
    VIEW --> CFG
    VIEW --> I18N
    VIEW --> MED
    VIEW --> TEL
    VIEW --> TRM
    VIEW --> WID
    VIEW --> CORE

    DASH --> ACT
    DASH --> CFG
    DASH --> I18N
    DASH --> MED
    DASH --> RND
    DASH --> TEL
    DASH --> TRM
    DASH --> CORE

    DOCK --> ACT
    DOCK --> RND
    DOCK --> TRM
    DOCK --> CORE

    RND --> CFG
    RND --> I18N
    RND --> THM
    RND --> TRM
    RND --> WID
    RND --> CORE

    HK --> TEL
    HK --> CORE
    STS --> MED
    STS --> CORE
    ACT --> TRM
    ACT --> CORE

    I18N --> CORE
    THM --> CORE
    CFG --> CORE
    WID --> CORE
    TEL --> CORE
    MED --> CORE
    CHK --> CORE
    TRM --> CORE
    INS --> CORE
    UPD --> CORE
```

---

## 3. Core Subsystems Deep Dive

### 3.1 Pure-Go Cross-Platform PTY & Native Windows ConPTY Supervisor (`internal/ptywrap` + `internal/term`)

`antigravity-hud wrap` launches `agy` directly as a child process attached to an in-process pseudo-terminal (no `tmux` or background daemon required) behind a clean cross-platform `ptySession` abstraction:

- **Native Windows 10/11 ConPTY & Win32 Console (`pty_windows.go`, `term/platform_windows.go`, `term/sigwinch_windows.go`):**
  - 100% pure-Go via `syscall.NewLazyDLL("kernel32.dll")` and `"user32.dll"` (zero CGO): creates anonymous pipes, calls `CreatePseudoConsole`, builds UTF-16 command lines (`syscall.EscapeArg`) and `CREATE_UNICODE_ENVIRONMENT` blocks, configures `STARTUPINFOEXW` (`InitializeProcThreadAttributeList` + `UpdateProcThreadAttribute` with `PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE`), spawns `agy` via `CreateProcessW` (`EXTENDED_STARTUPINFO_PRESENT`), waits via `WaitForSingleObject`/`GetExitCodeProcess`, resizes via `ResizePseudoConsole`, and triggers statusline repaints via brief vertical `ResizePseudoConsole` nudges (`rows+1 -> rows`).
  - `internal/term` implements Win32 Console raw/VT mode (`GetConsoleMode`/`SetConsoleMode` enabling `ENABLE_VIRTUAL_TERMINAL_INPUT`, `ENABLE_VIRTUAL_TERMINAL_PROCESSING`, and `DISABLE_NEWLINE_AUTO_RETURN` while saving/restoring both input and output handles), console dimensions via `GetConsoleScreenBufferInfo`, live `120 ms` `WatchResize(ctx)` polling for Windows Terminal / WezTerm / Alacritty / VS Code resize events, and native UTF-16 `CF_UNICODETEXT` clipboard copy before `clip.exe` fallback. `cmd/antigravity-hud` (`runWrap`) resolves `agy.exe`/`agy.cmd` across `%LOCALAPPDATA%`, `%USERPROFILE%\.local\bin`, `%APPDATA%\npm`, and `PATHEXT`.
- **Unix PTY & Signal Engine (`pty_unix.go`, `pty_darwin.go`, `pty_linux.go`):** Allocates `/dev/ptmx`, manages raw `termios` ioctls, `TIOCGWINSZ`, and live `SIGWINCH` forwarding across macOS, Linux, and WSL2 (with BSD build support in `internal/term`).
- **DEC 2026 Synchronized Frame Coalescing & Zero-Alloc Hot Path:** Buffers split child PTY redraws within a `1.2 ms` idle window (`6 ms` hard cap for 160+ FPS streaming, `12 ms` safety cap on explicit child `?2026h`…`?2026l` frames) and wraps erase/cursor-jump frames atomically in `\x1b[?2026h`…`\x1b[?2026l`, while flushing small typing-echo chunks with `0 ms` delay. `OutputTracker.ProcessWithMeta` uses a printable-ASCII bulk fast-scan loop, and `supervisor` reuses a preallocated `overlayBuf []byte` (under `outMu`) for hover underlines, drag-selection overlays, and floating fade-out bubbles—eliminating per-frame heap allocations.
- **Two-Layer Screen-Matched Hit-Testing & Hover Underline:** `render` writes spatial hit-target rectangles plus plain/styled row snapshots to `PtyHitmapPath(wrapID)`. `OutputTracker` maintains a live 2D virtual terminal screen to resolve exact HUD row positions even under dynamic prompt growth, applies pure SGR underline (`\x1b[4m`) on hovered clickable cells (protected by a `40 ms` quiet guard after child output), and routes bare left/right clicks directly to `internal/actions` with zero OSC 8 popups.
- **Native Scrollback Yield & Drag-Select Auto-Copy:** Wheel gestures outside interactive HUD areas immediately suspend SGR mouse capture (`SeqDisableClickMouse`) for a short idle window (`1200 ms`) so native terminal trackpad/wheel scrollback scrolls smoothly, and automatically re-enable mouse tracking on keyboard input or after scrolling settles. Dragging highlights terminal text live and copies on release (native Win32 UTF-16 / `pbcopy` / `wl-copy` / `xclip` / `xsel` / WSL2 `clip.exe` + OSC 52 with `tmux` and GNU `screen` DCS passthrough).
- **Kitty CSI-u / `modifyOtherKeys` Paste & Enter Interception:**
  - `InputRouter` decodes standard escape sequences, bracketed pastes (`\x1b[200~`…`\x1b[201~`), Kitty Keyboard Protocol (`CSI <cp>[:<shifted>[:<base>]][;<mods>[:<event>]][;<text>] u`), and xterm `modifyOtherKeys` (`CSI 27;<mods>;<cp> ~`).
  - Clipboard paste shortcuts (`Cmd+V`, `Ctrl+V`, `Alt+V`, `Ctrl+Shift+V`, empty bracketed paste) and dragged/pasted local raster image paths stage images into the conversation's pre-send media tray without disturbing the typed prompt (respecting Vim `NORMAL` mode for `Ctrl+V`).
  - Pressing unmodified `Enter` (`\r`, `\n`, or Kitty/modifyOtherKeys unmodified Enter / Keypad Enter — never `Shift`/`Alt`/`Ctrl`/`Super+Enter` or key-release `:3u`) consumes remaining pre-send images and injects each image path sequentially as its own native bracketed paste, waiting for child PTY acknowledgement before forwarding the exact `Enter` sequence.
- **In-Process & Hot-Delegated Modal Hosting (Zero Restart of `agy`):** `Alt+h` opens the 4-Tab Dashboard; `Alt+i` or clicking `[🔍]` / any staged image pill opens the Dedicated HD TUI Image Preview Sub-Window (`internal/imgviewer`). While a modal is active, child PTY output is captured in a bounded 4 MiB ring buffer and restored cleanly on exit.
- **Live Binary Upgrade Detection & Hot-Delegation:** At startup, `wrap` records the live binary fingerprint `(path, size, modTime)` and runs a lightweight `1s` background watcher (bounded to the session context). Whenever `antigravity-hud update` or `agy plugin install` replaces the binary on disk while `agy` stays open:
  1. `wrap` automatically triggers `nudgePTYRefresh()` so `agy` re-runs `statusLine` and repaints the upgraded HUD immediately.
  2. Subsequent `agy-hud://` action clicks delegate to `<liveBin> action <uri>` (3s timeout, falling back to in-process `internal/actions` on error) followed by `nudgePTYRefresh()`.
  3. Subsequent `Alt+h` Dashboard (`<liveBin> dashboard`) and `Alt+i` Image Viewer (`<liveBin> media view`) modals spawn the upgraded binary with `AGY_HUD_MODAL_CHILD=1`, `COLUMNS`/`LINES`, and pipe `Stdin` (while `wrap` holds TTY raw mode). Both `internal/dashboard` and `internal/imgviewer` detect `AGY_HUD_MODAL_CHILD=1`, skip `term.EnableRawMode` on pipe stdin, and read terminal dimensions from stdout `TIOCGWINSZ`/Win32 Console or `COLUMNS`/`LINES`.

### 3.2 Dedicated HD TUI Image Preview Sub-Window & Universal Media Engine (`internal/imgviewer` + `internal/media`)

Clicking `[🔍]` or any staged pill (`[#1 ui.png 1440×900 🔍 ×]`), pressing `Alt+i` inside `wrap`, or running `antigravity-hud media view` launches a dedicated floating/inset TUI image preview sub-window:

- **Adaptive Inset Geometry:** Renders with a clean floating margin on terminals `>= 88×22` (clicking outside the window frame closes it) and full-bleed on compact viewports.
- **Universal Modern Terminal Graphics Auto-Detection (`media.BuildHiResPlacement`):**
  1. **Kitty Graphics Protocol** (`\x1b_G...`, `C=1,q=2`, 4 KiB base64 chunks, cleaned up with `\x1b_Ga=d,d=A,q=2\x1b\\`): auto-selected on Kitty, Ghostty, WezTerm, and Konsole, featuring a **lossless native PNG pass-through fast-path** at `100%` fit zoom when the source PNG fits within the Retina pixel budget.
  2. **iTerm2 Inline Images (OSC 1337)** (`doNotMoveCursor=1`): auto-selected on iTerm2, WezTerm, Rio, Tabby, and Mintty.
  3. **24-bit TrueColor Half-Block (`▀`) Fallback:** universal pixel-accurate fallback on Windows Terminal, Alacritty, Warp, Foot, Hyper, VS Code, Cursor, Zed, JetBrains (`JediTerm`), macOS Terminal.app, `tmux`, and Zellij—switchable live with `m` or clicking `[✦ HD]` / `[▀ 24b]`.
- **Cross-Platform Clipboard & Mtime-Memoized Screenshots (`internal/media`):** Supports macOS (`pbpaste`/`osascript`), Linux (`wl-paste`/`xclip`/`xsel`), and native Windows + WSL2 fallback via built-in `powershell.exe` (`System.Windows.Forms.Clipboard` PNG `MemoryStream` base64). Screenshot discovery spans macOS Desktop/Screencapture, Windows (`%USERPROFILE%\Pictures\Screenshots`, `%OneDrive%\Pictures\Screenshots`, Desktop), and Linux XDG (`$XDG_PICTURES_DIR/Screenshots`, `~/.config/user-dirs.dirs`) with directory-mtime memoization so unchanged directories incur zero redundant reads.
- **Interactive Controls:**
  - **Zoom & Pan:** Discrete zoom steps (`100%`, `150%`, `200%`, `300%`, `400%` via `+`/`-`/`0`/`f`), 2D crop-and-pan (`←↑↓→`, `hjkl`, `wasd`, or mouse wheel / Shift+wheel when zoomed), cached by `(path, mtime, size, protocol, canvas, cellPx, zoom, pan)`.
  - **Filmstrip, Pin & Pre-Send Delete:** Clickable multi-image filmstrip (`1`–`9`, `[`/`]`, `Tab`/`Shift+Tab`), pin toggle (`p` / `[📌 Pin]`), and surgical pre-submission `[×]` deletion (`x`/`d`/`Delete`/`Backspace` / `[🗑 Delete ×]`) with full 8-language localization via `internal/i18n`.

### 3.3 Telemetry, Compiled-AST Rendering & 8-Language Localization

- **Incremental & Conditional Telemetry (`internal/telemetry`):**
  - `transcript.jsonl` tailer caches `(inode, size, mtime_ns, committed_offset, head64, tail64)` for `< 0.05 ms` unchanged hits, reading only appended `\n`-terminated lines and extracting active/recent tools, `update_steps` progress, `tok/s`, turn token deltas, compaction forecast (`$AGY_CLI_AUTO_COMPACT_OVERRIDE`, default `80%`), top token hogs, and detected localhost dev-server ports.
  - Passive `/swarm` reader parses `members.json`, `plan.json`, and `board.jsonl` for the current conversation only.
  - Mtime-gated Git collector checks `.git/HEAD` and `.git/index` before running bounded-timeout `git --no-optional-locks status --porcelain=v2 --branch` and `diff --numstat`, with linked worktree detection and HTTPS remote URL normalization.
  - `CollectSnapshot` skips `CollectCustomizationCounts` directory scans whenever neither `display.showConfigCounts`, `full` preset, nor `{config_counts}` in custom `lines` needs them—eliminating 6+ filesystem stats per default render.
- **Responsive Pure-Foreground Renderer & Compiled Template AST (`internal/render`, `internal/theme`, `internal/width`):**
  - Supports 4 presets (`compact`, `standard`, `full`, `zen`), **13 progress bar styles** (`smooth`, `block`, `shaded`, `parallelogram`, `pill`, `pipe`, `segmented`, `diamond`, `dot`, `star`, `thin`, `braille`, `ascii`) with customizable `barWidth` (`0..40`) & stacked multi-row `barHeight` (`1..3`), 3 icon modes + 33 custom `icons.*`, plan & model-group-aware multi-window quota (`5h` + `week`, burn pace `▲safe`/`▼fast`, banked resets, `quotaDisplay` bar modes), and 4-stage responsive width shedding/folding (`>=120`, `85-119`, `55-84`, `<55`).
  - **Compiled Cached Custom-Layout Template AST:** Custom `lines` templates (45+ composite & atomic `{variables}`) are compiled once into pre-split clauses and pre-parsed token enums/literals and cached in a lock-free `sync.Map`, paired with shared stack-buffer builders (`render.go` + `vars.go`) for near zero-allocation rendering.
  - **Universal Modern Terminal Color & Width Detection:** All 8 built-in themes (`antigravity`, `grok-neon`, `catppuccin`, `tokyo-night`, `nord`, `gruvbox`, `zen-mono`, `light`) use pure foreground colors (zero background fill boxes) with automatic `TrueColor` → `256-color` → `ANSI-16` → `NO_COLOR` downsampling across Windows Terminal (`WT_SESSION`), Ghostty, iTerm2, Kitty, WezTerm, Alacritty, Warp, Rio, Foot, Contour, Tabby, Hyper, Konsole (`KONSOLE_VERSION`), VTE/GNOME Terminal (`VTE_VERSION`), ConEmu/Cmder (`ConEmuANSI=ON`), macOS Terminal.app, VS Code, Cursor, Zed, and JetBrains (`TERMINAL_EMULATOR=JetBrains-JediTerm`). `internal/width` pairs an ASCII fast-path with Unix `TIOCGWINSZ` and native Windows `GetConsoleScreenBufferInfo` (`tty_windows.go`) width probes.
- **8-Language Secondary Menus (`internal/i18n`):**
  - Translates all 8 inspector drawers (`Quota`, `Context`, `Git`, `Media`, `Agents`, `Tools`, `Checkpoints`, `Theme`), the 4-Tab Dashboard, and the HD Image Preview Sub-Window into `en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `ru`, `fr`, and `de`, while preserving the primary inline HUD bar in compact English/symbol layout.

### 3.4 Universal Zero-Prerequisite Install, Multi-Shell Hooks & Non-Blocking Hydration (`bin/antigravity-hud*` + `internal/installer`)

To support single-command zero-touch installation (`agy plugin install https://github.com/redpeak5421/antigravity-hud` or `.../tree/<tag-or-branch>`) across **Windows (`amd64`/`arm64`), macOS (`arm64`/`amd64`), Linux (`amd64`/`arm64`), and WSL2** with zero external prerequisites, no manual install script, and no multi-megabyte platform binaries in Git, `bin/antigravity-hud`, `bin/antigravity-hud.cmd`, `mcp_config.json`, and `internal/installer.EnsureInstalled()` cooperate seamlessly:

- **Mode Detection (`installed` vs `git`):** Because `agy plugin install` copies `.git/` into `~/.gemini/config/plugins/<name>/`, mode detection treats any path under `*/.gemini/config/plugins/*` (or `$AGY_GEMINI_CONFIG_DIR/plugins/*`), or any directory lacking `.git`, as **installed-plugin mode** (unless `AGY_HUD_DEV_MODE=1` is set). Only non-installed `.git` repositories enter **developer git-checkout mode**.
- **Dual Cross-Platform Bootstrappers & Non-Blocking Upgrades (`AGY_HUD_BG_HYDRATE=1`):**
  1. `hooks.json` grants `SessionStart` a `25s` timeout (other hooks stay `5s`) so first-run cold hydration and auto-wiring succeed even on slow networks.
  2. **Unix / WSL2 / Git Bash (`bin/antigravity-hud`):** Portable POSIX `sh` launcher (also detecting `MINGW*`/`MSYS*`/`CYGWIN*`/`Windows_NT` → `OS=windows` `.zip`/`.exe`). On passive invocations during an upgrade over an existing native binary, immediately `exec`s the ready binary (`< 2 ms`, zero blank frames) while spawning detached background hydration (`AGY_HUD_BG_HYDRATE=1`). Downloads `antigravity-hud_<version>_<os>_<arch>.tar.gz` (or `.zip` on Windows) + `checksums.txt` from `${AGY_HUD_RELEASE_BASE_URL:-https://github.com/redpeak5421/antigravity-hud/releases/download/v<version>}`, verifies SHA-256 (`shasum`/`sha256sum`/`openssl`/`certutil`/PowerShell), atomically replaces `<PluginDir>/bin/antigravity-hud`, prunes non-runtime repo bloat (`.git`, `.github`, `.gitignore`, `cmd`, `internal`, `docs`, `AGENTS.md`, `ARCHITECTURE.md`, `README*.md`, `go.mod`, `go.sum`), and runs `antigravity-hud install --auto-silent`.
  3. **Windows Native PowerShell / CMD (`bin/antigravity-hud.cmd`):** Zero-prerequisite Windows batch bootstrapper so `PATHEXT` automatically resolves `antigravity-hud` (from `mcp_config.json` via Antigravity's plugin `<PLUGIN_ROOT>/bin` `PATH` entry) and `./bin/antigravity-hud` (from `hooks.json`) to `bin/antigravity-hud.cmd` on cold first run. Before detaching background hydration, cold passive invocations synchronously pre-wire `settings.json` `statusLine` and PowerShell profiles (`< 100 ms`, zero network) so HUD activation and reopened terminals take effect immediately. Downloads `antigravity-hud_<ver>_windows_<arch>.zip` + `checksums.txt` via stock Windows `curl.exe` (fallback PowerShell), verifies SHA-256 (`certutil -hashfile` / PowerShell `Get-FileHash`), extracts `antigravity-hud.exe` into `plugin_data/antigravity-hud/bin/` via stock `tar.exe -xf` (fallback `Expand-Archive`), and runs `antigravity-hud.exe install --auto-silent`. Cold passive hooks emit `{}` and detach hydration; cold `mcp` detaches hydration and serves an instant zero-tool JSON-RPC handshake.
- **Zero-Touch Cross-Platform Startup MCP Bootstrap (`mcp_config.json` + `installer.EnsureInstalled()`):**
  - `mcp_config.json` directly invokes `"command": "antigravity-hud"` with `"args": ["mcp"]` (no `/bin/sh` wrapper and no unsupported `"cwd"` field!), relying on Antigravity automatically appending `<PLUGIN_ROOT>/bin` to `PATH` (plus Windows `PATHEXT` → `.cmd`) so cold startup resolves reliably from any workspace working directory across Windows, macOS, Linux, and WSL2. Both cold bootstrappers synchronously pre-wire `settings.json` and shell hooks before returning `capabilities: {}` / `tools: []` with zero prompt tokens while running binary hydration and `EnsureInstalled()` asynchronously.
  - Fast-paths steady-state ticks via an in-process flag plus a two-level version-stamped `v6` stat stamp (`<SessionStateDir>/auto-install.stamp`) while automatically re-syncing once on every version upgrade.
  - Atomically wires `statusLine` in `~/.gemini/antigravity-cli/settings.json` (`0600`, preserving existing keys and backing up any previous non-HUD command) and creates default `config.json` (with `osc8Links`/`osc8Actions` off by default).
  - **Automatic Multi-Shell `agy` PTY Wrapper Hooks** (opt-out via `AGY_HUD_SKIP_SHELL_RC=1` or `--shell-hook=false`): idempotently installs and uninstalls dynamic path-free `agy` wrapper hooks across **`zsh`** (`~/.zshrc` & `$ZDOTDIR/.zshrc`), **`bash`** (`~/.bashrc` & existing `~/.bash_profile`, plus Windows Git Bash when detected), **`fish`** (`~/.config/fish/conf.d/antigravity-hud.fish` when `~/.config/fish` exists or `$SHELL` is `fish`), and **Windows `PowerShell`** (`Documents\PowerShell\Microsoft.PowerShell_profile.ps1`, `Microsoft.VSCode_profile.ps1` when VS Code/Cursor is present, and `Documents\WindowsPowerShell\Microsoft.PowerShell_profile.ps1` gated by policy/existence).
  - **CLI PATH Wiring & Windows No-Admin PATH Shim:** Maintains an atomic `antigravity-hud` symlink in `~/.local/bin` (or first user-writable `$PATH` dir / `$AGY_HUD_BIN_LINK_DIR`) on Unix; on Windows, when `os.Symlink` fails without Administrator privileges or Developer Mode, automatically falls back to atomically writing a lightweight `antigravity-hud.cmd` PATH shim forwarding to `antigravity-hud.exe` (and removes it cleanly on `uninstall`).
  - Explicit `antigravity-hud uninstall` removes the managed symlink / Windows `.cmd` PATH shim and all managed shell hooks, and writes `<SessionStateDir>/uninstalled.marker` so auto-install stays off until manual `install` or re-running `agy plugin install ...`.
- **Developer Git-Checkout Mode:** Never overwrites tracked `bin/antigravity-hud` and never prunes repository files (preserving a clean `git status`); caches native builds in gitignored `bin/.antigravity-hud-<os>-<arch>` and rebuilds automatically when `cmd/`, `internal/`, `go.mod`, or `go.sum` are newer (or `AGY_HUD_FORCE_REBUILD=1`).
- **Locking & Circuit-Breaker Safety:** Concurrent hydration is serialized with an atomic `mkdir` lock (reclaiming stale locks older than `60s`). Passive/hook invocations exit `0` quietly on lock contention or failure so `agy`'s 30-failure `statusLine` circuit breaker never trips; interactive commands wait up to `30s` and emit actionable diagnostics on `stderr`.
- **Release CI & Packaging (`.github/workflows/release.yml`):** Tagging `v*` runs native `go vet` + `go test -race`, then executes full cross-OS `CGO_ENABLED=0` `go vet ./...`, `go build -buildvcs=false ./...`, and zero `net/http`/`crypto/tls` dependency checks across all 6 release targets (`darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64`, `windows/amd64`, `windows/arm64`), builds `GZIP=-9` `.tar.gz` (Unix) and `zip -9` `.zip` (Windows) archives, packages and unpack-validates the lean runtime-only `antigravity-hud-plugin.zip` (staging both `bin/antigravity-hud` and `bin/antigravity-hud.cmd`, verifying POSIX `sh -n` and Windows batch launcher hygiene with zero platform binary or non-runtime bloat), and publishes `checksums.txt`.

### 3.5 Zero-`net/http` GitHub Online Updater & Zero-Restart Hot-Apply (`internal/updater` + `internal/actions` + `internal/dock`)

`antigravity-hud update` (aliases: `upgrade`, `self-update`) performs verified online updates directly from GitHub with **zero `net/http`, `crypto/tls`, or `crypto/x509` imports** (avoiding ~6 MB of static TLS/HTTP2 binary bloat), and every upgrade or configuration mutation hot-applies live across running sessions without restarting `agy` or reloading shell profiles:

- **Zero-Prerequisite Transport Fallback Chain & Auth:** Uses an injectable `Fetcher` backed by direct `os.ReadFile` for `file://` URLs and an automatic fallback chain **`curl` (`curl -sS -K -`, headers via stdin so tokens never appear in argv) → `wget` → `powershell.exe`/`pwsh` (`Invoke-WebRequest`)** with a Go-managed 10-hop redirect loop. Honors `GITHUB_TOKEN` / `GH_TOKEN` as Bearer auth strictly on GitHub and configured same-origin hosts (stripped on cross-origin redirects).
- **CLI Flags & Resolution:** Supports `--check`, `--version <ver>`, `--main`, `--force`, `--repo <owner/repo>`, and `--json`. Queries `${AGY_HUD_GITHUB_API_URL:-https://api.github.com}/repos/<repo>/releases/latest` (or `/releases/tags/v<ver>`), falls back to the HTML redirect `Location` on HTTP `403`/`429`, and falls back to `main` (`plugin.json` / `agy plugin install` / `main.tar.gz`) when no releases exist (`404`).
- **SemVer 2.0 & Verified Atomic Swap:** Compares target version against both compiled `core.Version` and `<PluginInstallDir>/plugin.json`, verifies `crypto/sha256` digests against `checksums.txt` before extracting, rejects zip-slip/symlinks/device nodes, validates `<bin> --version` on Unix, stages only runtime files (`plugin.json`, `hooks.json`, `mcp_config.json`, `LICENSE`, `skills`, `assets`, `bin` — preserving `bin/antigravity-hud.cmd` alongside `bin/antigravity-hud.exe` on Windows), swaps `<PluginInstallDir>` atomically with rollback on failure, and removes stale `<DataDir>/bin/` duplicate binaries after plugin swap.
- **Zero-Restart, Zero-Env-Reload Live Hot-Apply:**
  - **Live `SIGWINCH` Broadcast (`NotifyActiveSessions`):** After `updater.Run`, `install`, `config set`, `config reset`, `preset`, or `theme`, active `SessionUIState.HostPID`s and `<SessionStateDir>/dock-*.pid` processes receive `SIGWINCH` on Unix (deduplicated, stale dead pidfiles pruned) and stale snapshot caches are invalidated so open `agy` terminals immediately repaint with the new version/settings.
  - **Long-Running `wrap` Hot-Delegation:** Detects binary swaps on disk within `1s`, nudges `agy` to redraw, and delegates `agy-hud://` clicks, `Alt+h` Dashboard, and `Alt+i` Image Viewer modals (`AGY_HUD_MODAL_CHILD=1`) to the upgraded binary without restarting `agy`.
  - **Long-Running `dock` In-Place `syscall.Exec`:** Tracks `<SessionStateDir>/dock-<pid>.pid` and checks binary fingerprints on `1s` ticks and `SIGWINCH`, seamlessly hot-re-execing (`syscall.Exec`) in place inside the same multiplexer pane.
  - **Zero-Env-Reload Shell & PATH:** The dynamic path-free `agy` hooks (`zsh`, `bash`, `fish`, `PowerShell`) and PATH symlink / Windows `antigravity-hud.cmd` shim resolve updated binaries automatically with zero shell reload.
- **Passive `doctor` Integration:** Every `--check` or `update` writes `<CacheDir>/update-check.json` (`core.UpdateCheckCachePath()`), which `internal/installer.Doctor()` reads passively (`update_status`, zero network calls).

---

## 4. Canonical `agy-hud://` Action URI Contract

Shared across `internal/render` (`Rect.ActionURI` / `Rect.RightURI`), `internal/ptywrap`, `internal/dock`, `internal/dashboard`, and `internal/actions`:

| URI Pattern | Action Semantics |
| :--- | :--- |
| `agy-hud://preset/next?s=<convID>` | Cycle `ActivePreset` (`compact -> standard -> full`) in `SessionUIState` |
| `agy-hud://preset/set/<name>?s=<convID>` | Set `ActivePreset` explicitly (`zen\|compact\|standard\|full`) |
| `agy-hud://theme/next?s=<convID>` | Cycle `ActiveTheme` across `core.BuiltInThemes` |
| `agy-hud://theme/set/<name>?s=<convID>` | Set `ActiveTheme` explicitly |
| `agy-hud://lang/next?s=<convID>` | Cycle secondary-menu language across all 8 languages and persist to user config |
| `agy-hud://lang/set/<code>?s=<convID>` | Set secondary-menu language (`en\|zh-CN\|zh-TW\|ja\|ko\|ru\|fr\|de`) and persist |
| `agy-hud://drawer/toggle/<kind>?s=<convID>` | Toggle `OpenDrawer` (`quota\|context\|media\|git\|agents\|tools\|checkpoints\|theme`) or `none` |
| `agy-hud://drawer/close?s=<convID>` | Set `OpenDrawer = "none"` |
| `agy-hud://media/viewer/<id>?s=<convID>` | Open Dedicated HD TUI Image Preview Sub-Window focused on `<id>` (or `clipboard`) |
| `agy-hud://media/preview/<id>?s=<convID>` | Toggle inline Media drawer focused on `<id>` |
| `agy-hud://media/rm/<id>?s=<convID>` | Remove targeted media item `<id>` |
| `agy-hud://media/clear?s=<convID>` | Clear uploaded/pasted media items |
| `agy-hud://stage/add-screenshot?path=<enc>&s=<convID>` | Validate and stage a recent raster screenshot into `StagedMediaDir(convID)` |
| `agy-hud://stage/pin/<id>?s=<convID>` | Toggle pin state on staged attachment `<id>` (survives turn submit / clear) |
| `agy-hud://stage/rm/<id>?s=<convID>` | Selectively remove staged attachment `<id>` without touching the prompt draft |
| `agy-hud://stage/clear?s=<convID>` | Remove all unpinned staged attachments for `<convID>` |
| `agy-hud://clip/clear?s=<convID>` | Clear image payload from OS clipboard while preserving plain text |
| `agy-hud://clip/optimize?s=<convID>` | Downscale/compress clipboard image in-place (`<= 1280px`) |
| `agy-hud://clip/preview?s=<convID>` | Preview clipboard image inside TUI (`imgviewer` popup or Media drawer) |
| `agy-hud://checkpoint/undo/<turn>?s=<convID>` | Restore workspace files to Git Shadow Checkpoint `<turn>` (with safety snapshot) |
| `agy-hud://stash/pop/<id>?s=<convID>` | Pop stash `<id>` back to clipboard (OS + OSC 52) and staged media tray |
| `agy-hud://stash/rm/<id>?s=<convID>` | Delete stash `<id>` |
| `agy-hud://dashboard/open[?tab=1..4&s=<convID>]` | Open fullscreen 4-Tab Dashboard (in-process modal in `wrap`, or mux popup) |
| `agy-hud://copy?text=<url-encoded>&s=<convID>` | Copy text via OS clipboard + OSC 52 and display a 3s toast |

---

## 5. Complete Package Reference (20 Packages)

| Package | Responsibility |
| :--- | :--- |
| `cmd/antigravity-hud` | CLI entrypoint and subcommand wiring (`render`, `wrap` with Windows `agy.exe`/`agy.cmd` discovery, `dock`, `dashboard`, `media`, `checkpoint`/`undo`, `stash`, `config`, `preset`, `theme`, `action`, `install` including `--auto-silent`, `update`/`upgrade`/`self-update`, `uninstall`, `setup-links`, `doctor`, `hook`, `mcp`, `bench`, `version`), triggering `installer.EnsureInstalled()` in installed-plugin runtimes and `NotifyActiveSessions()` on live config/update mutations. |
| `internal/core` | Shared data models (`StatusLineData`, `HookInput`/`HookOutput`, `HudSnapshot`, `RenderOutput`, `Rect`, `PtyHitmap`, `Config`, `SessionUIState`), build-time `Version` variable, canonical path resolvers (`DataDir`, `UpdateCheckCachePath`, `WrapSessionPointerPath`, `PtyHitmapPath`, `StagedMediaDir`, etc.), and atomic JSON/JSONL persistence. |
| `internal/ptywrap` | Cross-platform direct-child PTY supervisor (`wrap`) supporting Unix `/dev/ptmx` and native pure-Go Windows 10/11 ConPTY (`CreatePseudoConsole`), DEC 2026 frame coalescer, ASCII fast-scan 2D virtual screen `OutputTracker`, Kitty CSI-u / `modifyOtherKeys` input router, zero-alloc `overlayBuf` hover/drag/bubble overlays, native scrollback yield, and live binary upgrade hot-delegation (`AGY_HUD_MODAL_CHILD=1`). |
| `internal/imgviewer` | Dedicated HD TUI Image Preview Sub-Window auto-detecting Kitty Graphics (Kitty/Ghostty/WezTerm/Konsole), iTerm2 OSC 1337 (iTerm2/WezTerm/Rio/Tabby/Mintty), and 24-bit `▀` half-blocks with `100%–400%` zoom, 2D pan, clickable filmstrip, pin toggle, pre-send `[×]` deletion, 8-language chrome, and `AGY_HUD_MODAL_CHILD=1` pipe-stdin modal mode. |
| `internal/dashboard` | Fullscreen 4-Tab interactive Command Center (`1: Current Agents`, `2: Context & Quota`, `3: Git, Media & Stash` + 24-bit Lightbox, `4: Global Settings` + HUD Studio & multi-session overview) with `AGY_HUD_MODAL_CHILD=1` pipe-stdin modal mode. |
| `internal/dock` | Optional 2-row bottom multiplexer companion strip (`tmux` / WezTerm / Kitty / Zellij) with hover/click hit-testing, auto-resizing inspector drawers, `< 2 ms` focus return to `agy`, `dock-<pid>.pid` tracking, and in-place `syscall.Exec` binary hot-reload. |
| `internal/render` | Responsive inline HUD renderer with compiled cached custom-layout template AST (`sync.Map`), shared stack-buffer builders, 4 presets, 4 width stages, 13 progress bar styles, multi-row `barHeight`, 45+ `{variables}`, 33 custom `icons.*`, multi-window quota formatter, 8 expandable inspector drawers, and exact spatial `[]core.Rect` hitmaps. |
| `internal/i18n` | Secondary-menu localization catalogs for all 8 languages (`en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `ru`, `fr`, `de`) with alias normalization. |
| `internal/media` | Fast PNG/JPEG/GIF/WebP header inspector & token estimator, cross-platform clipboard probe/optimizer/clearer (macOS, Linux `wl-paste`/`xclip`/`xsel`, Windows & WSL2 PowerShell), mtime-memoized cross-platform screenshot detector, SHA-256-deduplicated pre-send staged media tray, session brain artifact scanner, and Retina `BuildHiResPlacement` generator. |
| `internal/telemetry` | Parallel passive snapshot collector combining incremental `transcript.jsonl` tailing, passive `/swarm` state parsing, mtime-gated Git status/diff/worktree enrichment, conditional workspace customization-count scanning, and localhost port detection. |
| `internal/checkpoint` | Turn-by-turn off-branch Git Shadow Checkpoints (`/undo`) using `git stash create` (zero mutation to `HEAD`, `.git/index`, or `refs/stash`), bounded untracked file backups, diff preview, and full or per-file restore with pre-restore safety snapshots. |
| `internal/stash` | Cross-session prompt draft + staged media vault (`/stash`) with atomic JSON index persistence, push, pop (OS clipboard + OSC 52 + media re-staging), list, and delete. |
| `internal/actions` | Canonical `agy-hud://` URI dispatcher, external IDE/browser/file-manager opener, `pending-<wrapID>` session resolver, atomic UI state mutator, and cross-process `SIGWINCH` refresh broadcasting (`NotifyActiveSessions`). |
| `internal/term` | Pure-Go cross-platform raw terminal engine (`termios`/`TIOCGWINSZ`/`SIGWINCH` on Unix & BSD; Win32 Console `GetConsoleMode`/`SetConsoleMode`/`GetConsoleScreenBufferInfo`, `120 ms` `WatchResize`, and UTF-16 `CF_UNICODETEXT` clipboard on Windows), SGR/X10 mouse & keyboard event parsers, DEC 2026 synchronized screen writer, OSC 52 (`tmux` + GNU `screen` DCS), multiplexer pane controller, and filesystem watcher. |
| `internal/theme` | 8 pure-foreground color palettes, `Config.Colors` overrides, universal modern terminal color-tier detection (Windows Terminal, Ghostty, iTerm2, Kitty, WezTerm, Alacritty, Warp, Rio, Foot, Contour, Tabby, Hyper, Konsole, VTE, ConEmu, VS Code, Cursor, Zed, JetBrains), automatic `TrueColor` → `256` → `ANSI-16` → `NO_COLOR` downsampling, capability-gated OSC 8 wrapper, and IDE deep-link URI builder. |
| `internal/config` | 4-layer partial JSON configuration loader (defaults → user → project → explicit/env), dot-notation key getter/setter, and fault-tolerant clamping validator. |
| `internal/width` | Zero-dependency ANSI/OSC-8 stripper, ASCII fast-path, East Asian / CJK / Emoji display-width calculator, grapheme-safe ANSI-preserving truncation, fish-style path abbreviation, and 5-step terminal width waterfall (Unix `TIOCGWINSZ` + Windows `GetConsoleScreenBufferInfo`). |
| `internal/hooks` | Lifecycle hook dispatcher (`session-start`, `pre-invocation`, `post-invocation`, `pre-tool`, `post-tool`, `stop`) wiring automatic checkpoints, staged media consumption, and context compaction warnings. |
| `internal/installer` | Zero-touch `EnsureInstalled()` auto-wiring (`auto-install.stamp` fast path, `uninstalled.marker` opt-out, atomic `0600` `settings.json` `statusLine` merge/uninstall, Unix `$PATH` symlink & Windows no-admin `antigravity-hud.cmd` PATH shim, automatic multi-shell `agy` hooks for `zsh`/`bash`/`fish`/`PowerShell`, `NotifyActiveSessions` refresh), comprehensive zero-network `doctor` diagnostics, and optional OS/terminal `agy-hud://` link handler generators. |
| `internal/updater` | Zero-`net/http`/`crypto/tls` GitHub online updater (`update` / `upgrade` / `self-update`): version comparison, injectable `curl` → `wget` → `PowerShell` + `file://` `Fetcher`, GitHub Releases API + rate-limit redirect fallback + `--main` source flow, SHA-256 verification against `checksums.txt`, zip-slip-safe archive extraction, atomic runtime-only plugin/binary swap with rollback (preserving `bin/antigravity-hud.cmd` on Windows) & duplicate cleanup, live hot-apply signaling, and `update-check.json` cache persistence. |

---

## 简体中文架构说明

> **目标平台：** **Windows 10/11（原生 ConPTY + Win32 控制台）、macOS、Linux 与 WSL2** 上的 Google Antigravity CLI（`agy` v1.5.23+）  
> **工具链：** Go `1.25+` —— **100% 纯 Go 标准库（`go.mod` 零外部依赖、`CGO_ENABLED=0`、零 `net/http` / `crypto/tls`）**  
> **模块路径：** `github.com/redpeak5421/antigravity-hud`  
> **二进制目标：** `bin/antigravity-hud`（可移植 POSIX `sh` 自举启动器）+ `bin/antigravity-hud.cmd`（零前置依赖 Windows 批处理自举器），安装为插件后自动水合原生 Mach-O / ELF / PE（`antigravity-hud.exe`）二进制，实现 `< 3 ms` 冷渲染延迟与零运行期网络调用

### 1. 架构原则与运行期不变量

1. **零外部依赖（仅 Go 1.25+ 标准库、零 CGO、零 `net/http` / `crypto/tls`）：**
   - `go.mod` 不包含任何 `require` 外部依赖，且发布 CI 在全部 6 个目标平台（`darwin`/`linux`/`windows` × `amd64`/`arm64`）上强制校验 `./cmd/antigravity-hud` 不引入 `net/http` 或 `crypto/tls`。JSON/JSONL 流式解析、编译缓存自定义布局模板 AST、PNG/JPEG/GIF/WebP 图像头解析、纯 Go 双线性缩放与 PNG 编码、Kitty / iTerm2 / 24 位半块字符 `▀` 图像渲染、Unix `/dev/ptmx` PTY 与 `termios` ioctl、**Windows 10/11 原生 ConPTY（`CreatePseudoConsole`）与 Win32 控制台 / UTF-16 `CF_UNICODETEXT` 剪贴板 API（纯 Go `syscall.NewLazyDLL("kernel32.dll")` / `"user32.dll"`）**、SGR/X10 鼠标解析、Kitty CSI-u / xterm `modifyOtherKeys` 按键解码及原子文件读写全部直接基于 Go 标准库实现。
2. **100% 被动运行期遥测（零运行期网络请求）：**
   - `antigravity-hud` 在运行期（`render`、`statusline`、`wrap`、`dashboard`、`dock`、`media`、`hook`、`doctor`）绝不发起任何外网 HTTP/API 请求。所有遥测数据仅来自 `agy` 的 `statusLine` 标准输入 JSON、本地 `transcript.jsonl` 增量 `pread` 追踪、`/swarm` 本地 JSON/JSONL 读取以及带 mtime 缓存门控的 `git --no-optional-locks` 查询。出站网络仅限显式执行 `antigravity-hud update` 及 `bin/antigravity-hud` 首次经过 SHA-256 校验的 GitHub Release 水合；仓库内通过 AST 测试强制约束 `internal/render`、`internal/hooks`、`internal/telemetry` 与 `cmd/antigravity-hud/cmd_render_hook.go` 不得引入 `net/http` 或 `internal/updater`。
3. **熔断器免疫（Circuit-Breaker Immunity）：**
   - `agy` 会在自定义 `statusLine` 命令连续非零退出后自动禁用状态栏。`render`、`statusline` 与 `hook` 子命令均具备顶层 `recover()` 兜底，并无条件返回退出码 `0`。
   - `render` 与 `hook` 路径绝不修改 `/dev/tty` 原始模式，也不输出 SGR 鼠标捕获序列；交互式鼠标追踪严格限定在 `wrap`、`dock`、`dashboard` 与 `media view` 中。
4. **严格的当前会话与单窗口隔离（`pending-<wrapID>`）：**
   - 每次启动 `antigravity-hud wrap` 都会生成唯一的 `AGY_HUD_WRAP_ID`，并通过 `WrapSessionPointerPath(wrapID)`（`state/wrap-<wrapID>.json`）追踪当前会话。
   - 新启动的 `agy` 窗口在收到首个会话 ID 前，会话解析严格隔离在 `pending-<wrapID>`，不会回退读取 `latest.json`，避免串用其他窗口的 `/swarm` 成员表、活跃子代理或待发送图片托盘。
   - 内联 HUD 状态栏、`Agents` 抽屉与控制中心 Tab 1（`1: 当前会话代理`）严格限定为当前会话范围；跨工作区多会话与全局运行代理统一放在 Tab 4（`4: 全局设置`）。
5. **严格的插件校验合规：**
   - 所有斜杠命令均位于 `skills/<name>/SKILL.md`（无遗留 `commands/` 或 `workflows/` 目录），包含与目录名一致的 YAML frontmatter `name: <folder>`、非空 `description`，且单文件体积 `<= 24,000` 字节。
   - 全部 20 个 Go 包均配备基于 `t.TempDir()` 隔离状态（`PLUGIN_DATA` / `AGY_HUD_DATA_DIR` / `ANTIGRAVITY_APP_DATA_DIR`）的封闭式单测套件 `*_test.go`。

### 2. 核心子系统概览

- **纯 Go 跨平台 PTY 与 Windows 原生 ConPTY 封装（`internal/ptywrap` + `internal/term`）：**
  - 通过统一 `ptySession` 抽象在 Unix 上直连 `/dev/ptmx`，在 **Windows 10/11 上基于 `syscall.NewLazyDLL("kernel32.dll")` / `"user32.dll"` 原生驱动 ConPTY**（`CreatePseudoConsole`、`STARTUPINFOEXW` + `PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE`、`CreateProcessW`、`ResizePseudoConsole` 垂直轻推刷新）与 **Win32 控制台**（`GetConsoleMode`/`SetConsoleMode` 原始 VT 模式、`GetConsoleScreenBufferInfo`、`120 ms` `WatchResize` 窗口缩放实时监听及原生 UTF-16 `CF_UNICODETEXT` 剪贴板），全程无需 `tmux`、CGO 或守护进程。`runWrap` 自动解析 Windows 下的 `agy.exe`/`agy.cmd`。
  - **DEC 2026 同步帧合并与零分配热路径：** 在 `1.2 ms` 空闲窗口内合并分片重绘（流式输出硬上限 `6 ms`，子进程显式 `?2026h`…`?2026l` 帧安全上限 `12 ms`），普通打字回显保持 `0 ms` 零延迟直通；`OutputTracker.ProcessWithMeta` 采用可打印 ASCII 批量快扫循环，悬浮气泡、悬停下划线与拖选覆盖层复用预分配 `overlayBuf []byte`，消除逐帧堆分配。
  - **两层屏幕匹配命中测试、拖选复制与原生回滚让渡：** 悬停施加纯 SGR 下划线（`\x1b[4m`），左右键点击直通 `internal/actions`（零 OSC 8 弹窗）；拖选实时高亮并松手自动复制（Win32 UTF-16 / `pbcopy` / `wl-copy` / `xclip` / `xsel` / WSL2 `clip.exe` + 兼容 `tmux` 与 GNU `screen` DCS 透传的 OSC 52）；滚轮手势自动暂停鼠标捕获让渡原生滚动。
  - **Kitty CSI-u / `modifyOtherKeys` 粘贴与回车拦截 + 免重启热委派：** 拦截粘贴与拖拽图片暂存至待发送托盘，未修饰 `Enter` 提交时逐张以原生括号粘贴注入；磁盘二进制升级后 1 秒内热检测，自动刷新 HUD 并将点击及 `Alt+h`/`Alt+i` 弹窗（`AGY_HUD_MODAL_CHILD=1`）热委派给新版二进制。
- **独立高清 TUI 图片预览子窗与跨平台媒体引擎（`internal/imgviewer` + `internal/media`）：**
  - 终端尺寸 `>= 88×22` 时居中浮窗显示（点击窗外关闭），紧凑终端自动全屏。
  - **全现代终端图形协议自动识别：** **Kitty Graphics**（Kitty、Ghostty、WezTerm、Konsole，100% 适配走无损 PNG 直通快路径）、**iTerm2 OSC 1337**（iTerm2、WezTerm、Rio、Tabby、Mintty）与 **24 位真彩半块字符 `▀`**（Windows Terminal、Alacritty、Warp、Foot、Hyper、VS Code、Cursor、Zed、JetBrains、macOS Terminal.app、`tmux`、Zellij），支持按 `m` 实时切换、100%–400% 缩放平移、胶片条、固定（`p`）与发送前删除（`x`）。
  - 剪贴板与截图引擎支持 macOS、Linux（`wl-paste`/`xclip`/`xsel`）及 Windows / WSL2 内置 PowerShell（`System.Windows.Forms.Clipboard`），并对 Windows / Linux XDG / macOS 截图目录做 mtime 记忆缓存，避免重复扫描磁盘。
- **增量条件遥测、编译缓存 AST 渲染与 8 语言本地化（`internal/telemetry` + `internal/render` + `internal/theme` + `internal/width` + `internal/i18n`）：**
  - `transcript.jsonl` 按 `(inode, size, mtime_ns, committed_offset, head64, tail64)` 缓存（未变化命中 `< 0.05 ms`）；当预设与自定义 `lines` 均未启用 `config_counts` 时，`CollectSnapshot` 自动跳过工作区自定义项目录扫描，每次默认渲染省去 6 次以上文件系统 stat。
  - **编译缓存自定义模板 AST：** `internal/render` 将自定义 `lines` 模板（45+ `{变量}`）预拆分子句并编译为枚举/字面量 AST 缓存在无锁 `sync.Map` 中，搭配共享栈缓冲区格式化器实现近零分配渲染；提供 4 预设、**13 种进度条样式**、多行 `barHeight`（`1..3`）、33 项自定义 `icons.*`、8 套纯前景色主题与 4 档窄终端自适应折行裁剪。
  - `internal/theme` 自动识别 Windows Terminal（`WT_SESSION`）、Ghostty、iTerm2、Kitty、WezTerm、Alacritty、Warp、Rio、Foot、Contour、Tabby、Hyper、Konsole、VTE/GNOME Terminal、ConEmu/Cmder、VS Code、Cursor、Zed、JetBrains（`JediTerm`）等全现代终端色彩能力；`internal/width` 结合 ASCII 快路径、Unix `TIOCGWINSZ` 与 Windows `GetConsoleScreenBufferInfo` 实现跨平台宽度探测。
- **全平台零前置依赖自举、多 Shell 钩子与免管理员 PATH 接入（`bin/antigravity-hud*` + `internal/installer`）：**
  - **双启动器 + 无 `/bin/sh` 跨平台 `mcp_config.json` 与零网络即时预接线：** `mcp_config.json` 以 `"command": "antigravity-hud"`、`"args": ["mcp"]` 直接启动（不依赖不受支持的 `"cwd"` 字段），借助 Antigravity 自动追加 `<PLUGIN_ROOT>/bin` 到 `PATH`（配合 Windows `PATHEXT` → `.cmd`）从任意工作目录稳定冷启动；首次冷启动先同步零网络预写 `settings.json` `statusLine` 与 Shell 钩子，再后台水合原生二进制。Unix / WSL2 / Git Bash 由 `bin/antigravity-hud`（POSIX `sh`）完成零阻塞握手与后台水合，Windows PowerShell / CMD 由 `bin/antigravity-hud.cmd`（系统自带 `curl.exe`/`tar.exe` + PowerShell 回退、`certutil`/`Get-FileHash` SHA-256 校验）将原生 `antigravity-hud.exe` 水合至 `plugin_data/antigravity-hud/bin/` 并静默执行 `install --auto-silent`。
  - **多 Shell 自动 `agy` PTY 钩子与 Windows 免管理员 PATH 垫片：** `EnsureInstalled()` 带 `v6` 版本戳自动幂等管理 **`zsh`**（`~/.zshrc` & `$ZDOTDIR/.zshrc`）、**`bash`**（`~/.bashrc` & 已有 `~/.bash_profile`，Windows 检测到 Git Bash 时亦自动接入）、**`fish`**（`~/.config/fish/conf.d/antigravity-hud.fish`）与 **Windows `PowerShell`**（PowerShell 7、存在 VS Code/Cursor 时的 `Microsoft.VSCode_profile.ps1` 与按策略/存在门控的 Windows PowerShell 5.1 配置文件，支持 `AGY_HUD_SKIP_SHELL_RC=1` 跳过）；Unix 下维护 `~/.local/bin` 软链接，Windows 无管理员权限/开发者模式时自动降级写入轻量 `antigravity-hud.cmd` PATH 垫片。
  - **发布 CI 全目标门禁（`.github/workflows/release.yml`）：** 打包前在全部 6 个目标平台（`darwin`/`linux`/`windows` × `amd64`/`arm64`）上执行 `CGO_ENABLED=0` `go vet ./...`、`go build` 与零 `net/http`/`crypto/tls` 校验，并将 `bin/antigravity-hud` 与 `bin/antigravity-hud.cmd` 双启动器打入精简运行期 `antigravity-hud-plugin.zip` 并解包复核。
- **零 `net/http` 在线更新与免重启热生效（`internal/updater` + `internal/actions` + `internal/dock`）：**
  - 不引入 `net/http`、`crypto/tls`、`crypto/x509`，使用可注入 `Fetcher` 按 **`curl`（`-K -` 标准输入传头）→ `wget` → `powershell.exe`/`pwsh`（`Invoke-WebRequest`）** 及 `file://` 自动回退，校验 `checksums.txt` SHA-256 与安全解压后原子切换 `<PluginInstallDir>`（Windows 下同步保留 `bin/antigravity-hud.cmd` 与 `bin/antigravity-hud.exe`），失败自动回滚。
  - 更新或修改配置后自动通知活跃会话（Unix 广播 `SIGWINCH`）并清理过期缓存，配合 `wrap` 热委派、`dock` `syscall.Exec` 原地重拉起及动态多 Shell 钩子，全程无需重启 `agy` 或重载环境。

### 3. 规范动作 URI 契约（`agy-hud://`）

由 `internal/render`、`internal/ptywrap`、`internal/dock`、`internal/dashboard` 与 `internal/actions` 共同遵循（完整 URI 模式列表见上方英文第 4 节）：

- **预设/主题/语言**：`preset/next`、`preset/set/<name>`、`theme/next`、`theme/set/<name>`、`lang/next`、`lang/set/<code>`
- **抽屉与控制中心**：`drawer/toggle/<kind>`、`drawer/close`、`dashboard/open[?tab=1..4]`
- **媒体与剪贴板**：`media/viewer/<id>`、`media/preview/<id>`、`media/rm/<id>`、`media/clear`、`stage/add-screenshot`、`stage/pin/<id>`、`stage/rm/<id>`、`stage/clear`、`clip/clear`、`clip/optimize`、`clip/preview`
- **检查点、暂存与复制**：`checkpoint/undo/<turn>`、`stash/pop/<id>`、`stash/rm/<id>`、`copy?text=<enc>`

### 4. 全部 20 个包职责索引

| 包路径 | 核心职责 |
| :--- | :--- |
| `cmd/antigravity-hud` | CLI 入口与全部子命令路由（`render`、`wrap` 含 Windows `agy.exe`/`agy.cmd` 解析、`dock`、`dashboard`、`media`、`checkpoint`/`undo`、`stash`、`config`、`preset`、`theme`、`action`、`install`/`--auto-silent`、`update`、`uninstall`、`setup-links`、`doctor`、`hook`、`mcp`、`bench`、`version`），插件运行期自动触发 `EnsureInstalled()` 并在配置/更新变更后广播 `NotifyActiveSessions()`。 |
| `internal/core` | 共享数据模型、编译期 `Version` 变量、规范路径解析器与原子 JSON/JSONL 持久化。 |
| `internal/ptywrap` | 跨平台直连子进程 PTY 监管器（Unix `/dev/ptmx` + 纯 Go Windows 10/11 ConPTY）、DEC 2026 合并帧、ASCII 快扫 2D 虚拟屏幕 `OutputTracker`、CSI-u / `modifyOtherKeys` 粘贴与回车拦截、零分配 `overlayBuf` 悬停/拖选/气泡层、原生滚屏让渡及磁盘二进制升级热委派。 |
| `internal/imgviewer` | 独立高清 TUI 图片预览子窗（自动探测 Kitty / iTerm2 / 24 位 `▀`），支持缩放、平移、胶片条、固定、发送前删除、8 语言界面及 `AGY_HUD_MODAL_CHILD=1` 管道模式。 |
| `internal/dashboard` | 4 标签全屏交互控制中心（当前会话代理 / 上下文与配额 / Git·媒体·暂存 / 全局设置与 HUD Studio），支持管道模式热委派。 |
| `internal/dock` | 可选 2 行底部复用器伴随面板（`tmux` / WezTerm / Kitty / Zellij），`< 2 ms` 焦点归还 `agy` 与原地 `syscall.Exec` 热重载。 |
| `internal/render` | 响应式内联 HUD 渲染器：编译缓存自定义模板 AST（`sync.Map`）、共享栈缓冲构建器、4 预设、4 宽度档、13 种进度条样式、多行 `barHeight`、45+ `{变量}`、33 项 `icons.*`、多窗口配额、8 抽屉与精确 `[]core.Rect` 命中表。 |
| `internal/i18n` | 8 语言二级菜单本地化词典与语言别名归一化。 |
| `internal/media` | 图像头解析与 Token 估算、跨平台剪贴板引擎（macOS / Linux `wl-paste`/`xclip`/`xsel` / Windows & WSL2 PowerShell）、mtime 缓存多平台截图检测、SHA-256 去重待发送托盘与 Retina 高清渲染生成。 |
| `internal/telemetry` | 并行被动遥测采集：`transcript.jsonl` 增量尾读、`/swarm` 被动解析、mtime 门控 Git 统计、条件跳过工作区自定义项扫描与本地端口探测。 |
| `internal/checkpoint` | 基于 `git stash create` 的离分支影子检查点（`/undo`），不触碰 `HEAD`/暂存区/`refs/stash`，支持差异预览、单文件/整树恢复与恢复前安全快照。 |
| `internal/stash` | 跨会话 Prompt 草稿与暂存图片保险库（`/stash`），支持原子持久化与剪贴板/OSC 52 弹出恢复。 |
| `internal/actions` | 规范 `agy-hud://` URI 分发、IDE/浏览器/文件管理器打开、`pending-<wrapID>` 解析、UI 状态原子更新与跨进程 `SIGWINCH` 刷新广播。 |
| `internal/term` | 纯 Go 跨平台终端底层（Unix/BSD `termios`/`TIOCGWINSZ`/`SIGWINCH`；Windows Win32 控制台模式、`120 ms` `WatchResize` 监听与原生 UTF-16 `CF_UNICODETEXT` 剪贴板）、SGR/X10 鼠标与按键解析、DEC 2026 屏幕写入、OSC 52（含 `tmux` 与 GNU `screen` DCS）与复用器窗格控制。 |
| `internal/theme` | 8 套纯前景色调色板、`Config.Colors` 覆盖、全现代终端真彩/降级能力识别、能力门控 OSC 8 与 IDE 深链构造。 |
| `internal/config` | 4 层局部 JSON 配置深度合并、点号路径读写与分节容错校验器。 |
| `internal/width` | 零依赖 ANSI/OSC 8 剥离、ASCII 快路径、东亚宽字符与 Emoji 宽度计算、字素安全截断、fish 风格路径缩写与 5 级终端宽度回退（Unix `TIOCGWINSZ` + Windows `GetConsoleScreenBufferInfo`）。 |
| `internal/hooks` | 生命周期钩子分发（`SessionStart`、`Pre/PostInvocation`、`Pre/PostToolUse`、`Stop`），串联自动检查点、待发媒体消费与压缩预警。 |
| `internal/installer` | 零接触 `EnsureInstalled()` 自动接线、`uninstalled.marker` 退出机制、`settings.json` 原子合并与回滚、Unix `$PATH` 软链与 Windows 免管理员 `antigravity-hud.cmd` PATH 垫片、多 Shell（`zsh`/`bash`/`fish`/`PowerShell`）动态 `agy` 钩子、零网络 `doctor` 诊断与 OS 链接处理器生成。 |
| `internal/updater` | 零 `net/http`/`crypto/tls` GitHub 在线更新器：版本比较、`curl` → `wget` → `PowerShell` + `file://` 可注入 `Fetcher`、API/重定向/`--main` 回退、SHA-256 校验、安全解压、原子切换与回滚（Windows 下保留 `bin/antigravity-hud.cmd`）、热生效及缓存记录。 |
