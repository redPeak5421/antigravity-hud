# `antigravity-hud` Systems Architecture / 系统架构说明

[English](#1-architectural-principles--runtime-invariants) · [简体中文](#简体中文架构说明)

> **Target Platform:** Google Antigravity CLI (`agy` v1.5.23+) on macOS, Linux, and Windows  
> **Toolchain:** Go `1.25+` — **100% Pure Go Standard Library (Zero external dependencies in `go.mod`)**  
> **Module Path:** `github.com/redpeak5421/antigravity-hud`  
> **Binary Target:** `bin/antigravity-hud` (portable POSIX self-bootstrapping launcher in Git; atomically self-replaces with a native Mach-O/ELF binary in installed plugins for `< 3 ms` cold render latency and zero runtime network calls)

---

## 1. Architectural Principles & Runtime Invariants

1. **Zero External Dependencies (`go 1.25+` Stdlib Only):**
   - `go.mod` contains zero `require` directives. Everything—JSON/JSONL streaming, PNG/JPEG/GIF/WebP header parsing, pure-Go bilinear image scaling and PNG encoding, Kitty/iTerm2/24-bit `▀` image rendering, `/dev/ptmx` PTY allocation, raw `termios` ioctls, SGR/X10 mouse parsing, Kitty CSI-u / xterm `modifyOtherKeys` key decoding, and atomic file I/O—is implemented directly on the Go standard library.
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
        PTY["internal/ptywrap\nDirect-Child /dev/ptmx PTY · DEC 2026\nCSI-u Paste/Enter · Hover · Binary Hot-Delegation"]
        VIEW["internal/imgviewer\nDedicated HD TUI Image Preview Sub-Window\nKitty · iTerm2 · 24-bit · Modal Child Pipe"]
        DASH["internal/dashboard\n4-Tab Fullscreen Command Center\nAgents · Context · Git/Media · Modal Child Pipe"]
        DOCK["internal/dock\nOptional 2-Row Mux Split Strip\nAuto-Resizing Drawers · syscall.Exec Hot-Reload"]
    end

    subgraph REND["Rendering, Localization & Config Layer"]
        RND["internal/render\n4 Presets · 4-Stage Responsive Layout\n8 Drawers · Multi-Window Quota · Rect Hitmaps"]
        I18N["internal/i18n\n8-Language Secondary Menus\nen · zh-CN · zh-TW · ja · ko · ru · fr · de"]
        THM["internal/theme\n8 Pure-FG Palettes · TrueColor->256->16\nOSC 8 Guard · IDE Deep-Links"]
        CFG["internal/config\n4-Layer Partial JSON Merge\nEnv Overrides · Fault-Tolerant Validator"]
        WID["internal/width\nANSI Strip · EastAsian/Emoji Width\nGrapheme Truncate · TIOCGWINSZ"]
    end

    subgraph DATA["Telemetry, Hooks & Native UX Layer"]
        TEL["internal/telemetry\nO(delta) Transcript Tailer · Swarm Reader\nMtime Git Cache · Ports · Snapshot Builder"]
        HK["internal/hooks\nSessionStart · Pre/PostInvocation\nPre/PostTool · Stop Lifecycle Handlers"]
        MED["internal/media\nImage Headers · Clipboard Guard · Optimizer\nPre-Send Staged Tray · HiRes Placements"]
        CHK["internal/checkpoint\nOff-Branch git stash create (/undo)\nUntracked Backups · Diff & File Restore"]
        STS["internal/stash\nPrompt Draft + Media Vault (/stash)\nPush · Pop (Clipboard + OSC 52) · List"]
    end

    subgraph INFRA["Terminal, Actions, Installer, Updater & Core Foundation"]
        ACT["internal/actions\nagy-hud:// URI Router · External Links\nAtomic UI State · NotifyActiveSessions SIGWINCH"]
        TRM["internal/term\nRaw Termios · SGR/X10 Mouse · Key Parser\nDEC 2026 Screen · Mux Panectl · FS Watcher"]
        INS["internal/installer\nEnsureInstalled Auto-Wire · PATH Symlink\nDynamic agy() · uninstalled.marker · Doctor"]
        UPD["internal/updater\nGitHub Releases & main Updater · SemVer 2.0\nSHA-256 · Atomic Swap · Live Hot-Apply"]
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

### 3.1 Pure-Go Direct-Child PTY Supervisor (`internal/ptywrap`)

`antigravity-hud wrap` launches `agy` directly as a child process attached to an in-process `/dev/ptmx` PTY (no `tmux` or background daemon required):

- **DEC 2026 Synchronized Frame Coalescing:** Buffers split child PTY redraws within a `1.2 ms` idle window (`6 ms` hard cap for 160+ FPS streaming, `12 ms` safety cap on explicit child `?2026h`…`?2026l` frames) and wraps erase/cursor-jump frames atomically in `\x1b[?2026h`…`\x1b[?2026l`, while flushing small typing-echo chunks with `0 ms` delay.
- **Two-Layer Screen-Matched Hit-Testing & Hover Underline:** `render` writes spatial hit-target rectangles plus plain/styled row snapshots to `PtyHitmapPath(wrapID)`. `OutputTracker` maintains a live 2D virtual terminal screen to resolve exact HUD row positions even under dynamic prompt growth, applies pure SGR underline (`\x1b[4m`) on hovered clickable cells (protected by a `40 ms` quiet guard after child output), and routes bare left/right clicks directly to `internal/actions` with zero OSC 8 popups.
- **Native Scrollback Yield:** Wheel gestures outside interactive HUD areas immediately suspend SGR mouse capture (`SeqDisableClickMouse`) for a short idle window (`1200 ms`) so native terminal trackpad/wheel scrollback scrolls smoothly, and automatically re-enable mouse tracking on keyboard input or after scrolling settles.
- **Kitty CSI-u / `modifyOtherKeys` Paste & Enter Interception:**
  - `InputRouter` decodes standard escape sequences, bracketed pastes (`\x1b[200~`…`\x1b[201~`), Kitty Keyboard Protocol (`CSI <cp>[:<shifted>[:<base>]][;<mods>[:<event>]][;<text>] u`), and xterm `modifyOtherKeys` (`CSI 27;<mods>;<cp> ~`).
  - Clipboard paste shortcuts (`Cmd+V`, `Ctrl+V`, `Alt+V`, `Ctrl+Shift+V`, empty bracketed paste) and dragged/pasted local raster image paths stage images into the conversation's pre-send media tray without disturbing the typed prompt (respecting Vim `NORMAL` mode for `Ctrl+V`).
  - Pressing unmodified `Enter` (`\r`, `\n`, or Kitty/modifyOtherKeys unmodified Enter / Keypad Enter — never `Shift`/`Alt`/`Ctrl`/`Super+Enter` or key-release `:3u`) consumes remaining pre-send images and injects each image path sequentially as its own native bracketed paste, waiting for child PTY acknowledgement before forwarding the exact `Enter` sequence.
- **In-Process & Hot-Delegated Modal Hosting (Zero Restart of `agy`):** `Alt+h` opens the 4-Tab Dashboard; `Alt+i` or clicking `[🔍]` / any staged image pill opens the Dedicated HD TUI Image Preview Sub-Window (`internal/imgviewer`). While a modal is active, child PTY output is captured in a bounded 4 MiB ring buffer and restored cleanly on exit.
- **Live Binary Upgrade Detection & Hot-Delegation:** At startup, `wrap` records the live binary fingerprint `(path, size, modTime)` and runs a lightweight `1s` background watcher (bounded to the session context). Whenever `antigravity-hud update` or `agy plugin install` replaces the binary on disk while `agy` stays open:
  1. `wrap` automatically triggers `nudgePTYRefresh()` so `agy` re-runs `statusLine` and repaints the upgraded HUD immediately.
  2. Subsequent `agy-hud://` action clicks delegate to `<liveBin> action <uri>` (3s timeout, falling back to in-process `internal/actions` on error) followed by `nudgePTYRefresh()`.
  3. Subsequent `Alt+h` Dashboard (`<liveBin> dashboard`) and `Alt+i` Image Viewer (`<liveBin> media view`) modals spawn the upgraded binary with `AGY_HUD_MODAL_CHILD=1`, `COLUMNS`/`LINES`, and pipe `Stdin` (while `wrap` holds TTY raw mode). Both `internal/dashboard` and `internal/imgviewer` detect `AGY_HUD_MODAL_CHILD=1`, skip `term.EnableRawMode` on pipe stdin, and read terminal dimensions from stdout `TIOCGWINSZ` or `COLUMNS`/`LINES`.

### 3.2 Dedicated HD TUI Image Preview Sub-Window (`internal/imgviewer` + `internal/media`)

Clicking `[🔍]` or any staged pill (`[#1 ui.png 1440×900 🔍 ×]`), pressing `Alt+i` inside `wrap`, or running `antigravity-hud media view` launches a dedicated floating/inset TUI image preview sub-window:

- **Adaptive Inset Geometry:** Renders with a clean floating margin on terminals `>= 88×22` (clicking outside the window frame closes it) and full-bleed on compact viewports.
- **Retina-Grade Multi-Protocol Graphics (`media.BuildHiResPlacement`):**
  1. **Kitty Graphics Protocol** (`\x1b_G...`, `C=1,q=2`, 4 KiB base64 chunks, cleaned up with `\x1b_Ga=d,d=A,q=2\x1b\\`): features a **lossless native PNG pass-through fast-path** at `100%` fit zoom when the source PNG fits within the Retina pixel budget (derived from `TIOCGWINSZ` cell pixel dimensions).
  2. **iTerm2 Inline Images (OSC 1337)** (`doNotMoveCursor=1`): automatic native pixel rendering in iTerm2 and compatible terminals.
  3. **24-bit TrueColor Half-Block (`▀`) Fallback:** universal pixel-accurate fallback on every terminal (and inside `tmux`), switchable live with `m` or clicking `[✦ HD]` / `[▀ 24b]`.
- **Interactive Controls:**
  - **Zoom & Pan:** Discrete zoom steps (`100%`, `150%`, `200%`, `300%`, `400%` via `+`/`-`/`0`/`f`), 2D crop-and-pan (`←↑↓→`, `hjkl`, `wasd`, or mouse wheel / Shift+wheel when zoomed), cached by `(path, mtime, size, protocol, canvas, cellPx, zoom, pan)`.
  - **Filmstrip, Pin & Pre-Send Delete:** Clickable multi-image filmstrip (`1`–`9`, `[`/`]`, `Tab`/`Shift+Tab`), pin toggle (`p` / `[📌 Pin]`), and surgical pre-submission `[×]` deletion (`x`/`d`/`Delete`/`Backspace` / `[🗑 Delete ×]`) with full 8-language localization via `internal/i18n`.

### 3.3 Telemetry, Rendering & 8-Language Localization

- **Incremental Telemetry (`internal/telemetry`):**
  - `transcript.jsonl` tailer caches `(inode, size, mtime_ns, committed_offset, head64, tail64)` for `< 0.05 ms` unchanged hits, reading only appended `\n`-terminated lines and extracting active/recent tools, `update_steps` progress, `tok/s`, turn token deltas, compaction forecast (`$AGY_CLI_AUTO_COMPACT_OVERRIDE`, default `80%`), top token hogs, and detected localhost dev-server ports.
  - Passive `/swarm` reader parses `members.json`, `plan.json`, and `board.jsonl` for the current conversation only.
  - Mtime-gated Git collector checks `.git/HEAD` and `.git/index` before running bounded-timeout `git --no-optional-locks status --porcelain=v2 --branch` and `diff --numstat`, with linked worktree detection and HTTPS remote URL normalization.
- **Responsive Pure-Foreground Renderer (`internal/render`, `internal/theme`, `internal/width`):**
  - Supports 4 presets (`compact`, `standard`, `full`, `zen`), 5 bar styles (`smooth`, `block`, `dot`, `braille`, `ascii`), 3 icon modes (`unicode`, `nerdfont`, `ascii`), plan & model-group-aware multi-window quota (`5h` + `week`, burn pace `▲safe`/`▼fast`, banked resets), and 4-stage responsive width shedding/folding (`>=120`, `85-119`, `55-84`, `<55`).
  - All 8 built-in themes (`antigravity`, `grok-neon`, `catppuccin`, `tokyo-night`, `nord`, `gruvbox`, `zen-mono`, `light`) use pure foreground colors (zero background fill boxes) and automatic `TrueColor` → `256-color` → `ANSI-16` → `NO_COLOR` downsampling.
- **8-Language Secondary Menus (`internal/i18n`):**
  - Translates all 8 inspector drawers (`Quota`, `Context`, `Git`, `Media`, `Agents`, `Tools`, `Checkpoints`, `Theme`), the 4-Tab Dashboard, and the HD Image Preview Sub-Window into `en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `ru`, `fr`, and `de`, while preserving the primary inline HUD bar in compact English/symbol layout.

### 3.4 Single-Command Zero-Touch Install & Non-Blocking Hydration (`bin/antigravity-hud` + `internal/installer`)

To support single-command zero-touch installation (`agy plugin install https://github.com/redpeak5421/antigravity-hud` or `.../tree/<tag-or-branch>`) across macOS (`arm64`/`amd64`) and Linux (`amd64`/`arm64`) with no manual install script and no multi-megabyte platform binaries in Git, `bin/antigravity-hud` and `internal/installer.EnsureInstalled()` cooperate across two modes:

- **Mode Detection (`installed` vs `git`):** Because `agy plugin install` copies `.git/` into `~/.gemini/config/plugins/<name>/`, mode detection treats any path under `*/.gemini/config/plugins/*` (or `$AGY_GEMINI_CONFIG_DIR/plugins/*`), or any directory lacking `.git`, as **installed-plugin mode** (unless `AGY_HUD_DEV_MODE=1` is set). Only non-installed `.git` repositories enter **developer git-checkout mode**.
- **Installed-Plugin Hydration & Non-Blocking Upgrades (`AGY_HUD_BG_HYDRATE=1`):**
  1. `hooks.json` grants `SessionStart` a `25s` timeout (other hooks stay `5s`) so first-run cold hydration and auto-wiring succeed even on slow networks.
  2. On passive invocations (`render`, `statusline`, `hook`, no args) during an upgrade over an existing native binary, `bin/antigravity-hud` immediately `exec`s the ready binary (`< 2 ms`, zero blank frames, zero hook timeout) while spawning detached background hydration (`AGY_HUD_BG_HYDRATE=1`).
  3. Hydration downloads `antigravity-hud_<version>_<os>_<arch>.tar.gz` and `checksums.txt` from `${AGY_HUD_RELEASE_BASE_URL:-https://github.com/redpeak5421/antigravity-hud/releases/download/v<version>}` (supporting `file://` directly as well as `curl`/`wget`), verifies SHA-256 (`shasum`/`sha256sum`/`openssl`), extracts `antigravity-hud`, and validates `--version` (falling back to local `CGO_ENABLED=0 go build -buildvcs=false -trimpath` if Go 1.25+ is present, or to the latest verified GitHub Release).
  4. On completion, hydration atomically swaps (`mv -f`) the native binary into `<PluginDir>/bin/antigravity-hud` (falling back to `<DataDir>/bin/` only when `<PluginDir>/bin` is read-only), deletes any temporary `.prev-*` or stale cached binaries under `<DataDir>/bin/`, prunes non-runtime repo bloat (`.git`, `.github`, `.gitignore`, `cmd`, `internal`, `docs`, `AGENTS.md`, `ARCHITECTURE.md`, `README.md`, `go.mod`, `go.sum`) for `0 B` steady-state bloat, and runs `antigravity-hud install --auto-silent` to sync wiring and broadcast `SIGWINCH`.
- **Zero-Touch Auto-Install & Startup MCP Bootstrap (`mcp_config.json` + `installer.EnsureInstalled()`):**
  - `mcp_config.json` registers a zero-tool, zero-prompt-token stdio server (`antigravity-hud mcp`, returning `capabilities: {}` and `tools: []`) launched automatically by `agy` at startup (before the first user message). Both the POSIX launcher (`sh_mcp`) and the native binary run hydration and `EnsureInstalled()` asynchronously so `agy` startup is never blocked, even on slow or offline networks.
  - Invoked automatically from `mcp` / `SessionStart` / `PreInvocation` / `render` only when running from `core.PluginInstallDir()` (or when `AGY_HUD_AUTO_INSTALL=1` is explicitly set, ensuring dev checkouts and `go test ./...` never touch real `~/.gemini`, `~/.zshrc`, or `~/.local/bin`).
  - Fast-paths steady-state ticks via an in-process flag plus a two-level version-stamped `v3` stat stamp (`<SessionStateDir>/auto-install.stamp` recording `core.Version` and `settings.json` mtime; Level 2 handles `agy` normalizing `settings.json` on startup with a single read-only check without probing `$PATH` or reading `.zshrc`) while automatically re-syncing once on every version upgrade.
  - Atomically wires `statusLine` in `~/.gemini/antigravity-cli/settings.json` (`0600`, preserving existing keys and backing up any previous non-HUD command), creates default `config.json` if absent (migrating legacy `osc8Links`/`osc8Actions` to `false` and removing legacy auto-installed OS link handlers once on `v3` upgrade so terminals never show `agy-hud://` link popups — OS link handlers remain strictly opt-in via `antigravity-hud setup-links`), maintains an atomic `antigravity-hud` symlink in `~/.local/bin` (or an active user-writable `$PATH` directory / `$AGY_HUD_BIN_LINK_DIR`, never overwriting an unrelated regular file), and installs a **dynamic path-free `agy()` function** in `~/.zshrc` (and `$ZDOTDIR/.zshrc`).
  - Explicit `antigravity-hud uninstall` removes the managed PATH symlink and writes `<SessionStateDir>/uninstalled.marker` so auto-install stays off until you either run `antigravity-hud install` manually or re-run `agy plugin install ...` (updating `plugin.json` newer than `uninstalled.marker`). Manual `antigravity-hud install [--stack] [--shell-hook=false]` remains available for custom flags or repair.
- **Developer Git-Checkout Mode:** Never overwrites tracked `bin/antigravity-hud` and never prunes repository files (preserving a clean `git status`); caches native builds in gitignored `bin/.antigravity-hud-<os>-<arch>` and rebuilds automatically when `cmd/`, `internal/`, `go.mod`, or `go.sum` are newer (or `AGY_HUD_FORCE_REBUILD=1`).
- **Locking & Circuit-Breaker Safety:** Concurrent hydration is serialized with an atomic `mkdir` lock (reclaiming stale locks older than `60s`). Passive/hook invocations exit `0` quietly on lock contention or failure so `agy`'s 30-failure `statusLine` circuit breaker never trips; interactive commands wait up to `30s` and emit actionable diagnostics on `stderr`.
- **Release Packaging (`.github/workflows/release.yml`):** Tagging `v*` cross-compiles all 6 `CGO_ENABLED=0` targets (`darwin`/`linux` `arm64`/`amd64` `GZIP=-9` `.tar.gz` + `windows` `amd64`/`arm64` `zip -9` `.zip`) with `-buildvcs=false -trimpath -ldflags="-s -w -X github.com/redpeak5421/antigravity-hud/internal/core.Version=${VERSION}"`, builds a lean runtime-only `antigravity-hud-plugin.zip` (`plugin.json`, `hooks.json`, `mcp_config.json`, `bin/antigravity-hud`, `skills`, `assets/logo.svg`, `LICENSE` — omitting `docs/` and `README.md`, compressed with `zip -9`), and publishes `checksums.txt`.

### 3.5 Zero-`net/http` GitHub Online Updater & Zero-Restart Hot-Apply (`internal/updater` + `internal/actions` + `internal/dock`)

`antigravity-hud update` (aliases: `upgrade`, `self-update`) performs verified online updates directly from GitHub with **zero `net/http`, `crypto/tls`, or `crypto/x509` imports** (avoiding ~6 MB of static TLS/HTTP2 binary bloat), and every upgrade or configuration mutation hot-applies live across running sessions without restarting `agy` or running `source ~/.zshrc`:

- **Transport & Auth:** Uses an injectable `Fetcher` backed by direct `os.ReadFile` for `file://` URLs and `curl -sS -K -` (headers passed via stdin so tokens never appear in argv) with a Go-managed 10-hop redirect loop. Honors `GITHUB_TOKEN` / `GH_TOKEN` as Bearer auth strictly on GitHub and configured same-origin hosts (stripped on cross-origin redirects).
- **CLI Flags & Resolution:** Supports `--check`, `--version <ver>`, `--main`, `--force`, `--repo <owner/repo>`, and `--json`. Queries `${AGY_HUD_GITHUB_API_URL:-https://api.github.com}/repos/<repo>/releases/latest` (or `/releases/tags/v<ver>`), falls back to the HTML redirect `Location` on HTTP `403`/`429`, and falls back to `main` (`plugin.json` / `agy plugin install` / `main.tar.gz`) when no releases exist (`404`).
- **SemVer 2.0 & Verified Atomic Swap:** Compares target SemVer against both compiled `core.Version` and `<PluginInstallDir>/plugin.json`, verifies `crypto/sha256` digests against `checksums.txt` before extracting, rejects zip-slip/symlinks/device nodes, validates `<bin> --version` on Unix, stages only runtime files (`plugin.json`, `hooks.json`, `LICENSE`, `skills`, `assets`, `bin`), swaps `<PluginInstallDir>` atomically with rollback on failure, and removes stale `<DataDir>/bin/` duplicate binaries after plugin swap.
- **Zero-Restart, Zero-Env-Reload Live Hot-Apply:**
  - **Live `SIGWINCH` Broadcast (`NotifyActiveSessions`):** After `updater.Run`, `install`, `config set`, `config reset`, `preset`, or `theme`, active `SessionUIState.HostPID`s and `<SessionStateDir>/dock-*.pid` processes receive `SIGWINCH` (deduplicated, stale dead pidfiles pruned) and stale snapshot caches are invalidated so open `agy` terminals immediately repaint with the new version/settings.
  - **Long-Running `wrap` Hot-Delegation:** Detects binary swaps on disk within `1s`, nudges `agy` to redraw, and delegates `agy-hud://` clicks, `Alt+h` Dashboard, and `Alt+i` Image Viewer modals (`AGY_HUD_MODAL_CHILD=1`) to the upgraded binary without restarting `agy`.
  - **Long-Running `dock` In-Place `syscall.Exec`:** Tracks `<SessionStateDir>/dock-<pid>.pid` and checks binary fingerprints on `1s` ticks and `SIGWINCH`, seamlessly hot-re-execing (`syscall.Exec`) in place inside the same multiplexer pane.
  - **Zero-Env-Reload Shell & PATH:** The dynamic path-free `agy()` function in `~/.zshrc` and the `~/.local/bin/antigravity-hud` symlink resolve updated binaries automatically with zero `source ~/.zshrc`.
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
| `cmd/antigravity-hud` | CLI entrypoint and subcommand wiring (`render`, `wrap`, `dock`, `dashboard`, `media`, `checkpoint`/`undo`, `stash`, `config`, `preset`, `theme`, `action`, `install` including `--auto-silent`, `update`/`upgrade`/`self-update`, `uninstall`, `setup-links`, `doctor`, `hook`, `bench`, `version`), triggering `installer.EnsureInstalled()` in installed-plugin runtimes and `NotifyActiveSessions()` on live config/update mutations. |
| `internal/core` | Shared data models (`StatusLineData`, `HookInput`/`HookOutput`, `HudSnapshot`, `RenderOutput`, `Rect`, `PtyHitmap`, `Config`, `SessionUIState`), build-time `Version` variable, canonical path resolvers (`DataDir`, `UpdateCheckCachePath`, `WrapSessionPointerPath`, `PtyHitmapPath`, `StagedMediaDir`, etc.), and atomic JSON/JSONL persistence. |
| `internal/ptywrap` | Direct-child `/dev/ptmx` PTY supervisor (`wrap`), DEC 2026 frame coalescer, 2D virtual screen `OutputTracker`, Kitty CSI-u / `modifyOtherKeys` input router, paste & unmodified-Enter interception, hover underline, native scrollback yield, and live binary upgrade watcher with hot-delegation of `agy-hud://` clicks and `AGY_HUD_MODAL_CHILD=1` Dashboard/Image Viewer modals. |
| `internal/imgviewer` | Dedicated HD TUI Image Preview Sub-Window supporting Kitty Graphics Protocol, iTerm2 OSC 1337, and 24-bit `▀` half-blocks with `100%–400%` zoom, 2D pan, clickable filmstrip, pin toggle, pre-send `[×]` deletion, 8-language chrome, and `AGY_HUD_MODAL_CHILD=1` pipe-stdin modal mode. |
| `internal/dashboard` | Fullscreen 4-Tab interactive Command Center (`1: Current Agents`, `2: Context & Quota`, `3: Git, Media & Stash` + 24-bit Lightbox, `4: Global Settings` + HUD Studio & multi-session overview) with `AGY_HUD_MODAL_CHILD=1` pipe-stdin modal mode. |
| `internal/dock` | Optional 2-row bottom multiplexer companion strip (`tmux` / WezTerm / Kitty / Zellij) with hover/click hit-testing, auto-resizing inspector drawers, `< 2 ms` focus return to `agy`, `dock-<pid>.pid` tracking, and in-place `syscall.Exec` binary hot-reload. |
| `internal/render` | Responsive inline HUD renderer (4 presets, 4 width stages, 5 bar styles, 3 icon modes, multi-window quota formatter, 8 expandable inspector drawers, and exact spatial `[]core.Rect` hitmaps). |
| `internal/i18n` | Secondary-menu localization catalogs for all 8 languages (`en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `ru`, `fr`, `de`) with alias normalization. |
| `internal/media` | Fast PNG/JPEG/GIF/WebP header inspector & token estimator, clipboard probe/optimizer/clearer, recent screenshot detector, SHA-256-deduplicated pre-send staged media tray, session brain artifact scanner, and Retina `BuildHiResPlacement` generator. |
| `internal/telemetry` | Parallel passive snapshot collector combining incremental `transcript.jsonl` tailing, passive `/swarm` state parsing, mtime-gated Git status/diff/worktree enrichment, localhost port detection, and workspace customization counts. |
| `internal/checkpoint` | Turn-by-turn off-branch Git Shadow Checkpoints (`/undo`) using `git stash create` (zero mutation to `HEAD`, `.git/index`, or `refs/stash`), bounded untracked file backups, diff preview, and full or per-file restore with pre-restore safety snapshots. |
| `internal/stash` | Cross-session prompt draft + staged media vault (`/stash`) with atomic JSON index persistence, push, pop (OS clipboard + OSC 52 + media re-staging), list, and delete. |
| `internal/actions` | Canonical `agy-hud://` URI dispatcher, external IDE/browser deep-link opener, `pending-<wrapID>` session resolver, atomic UI state mutator, and cross-process `SIGWINCH` refresh broadcasting (`NotifyActiveSessions`). |
| `internal/term` | Pure-Go cross-platform raw `termios` mode, `TIOCGWINSZ` / `SIGWINCH` handling, SGR/X10 mouse & keyboard event parsers, DEC 2026 synchronized screen writer, hover cell-span underliner, OSC 52 helper, multiplexer pane controller, and filesystem watcher. |
| `internal/theme` | 8 pure-foreground color palettes, `Config.Colors` overrides, automatic `TrueColor` → `256` → `ANSI-16` → `NO_COLOR` downsampling, capability-gated OSC 8 wrapper, and IDE deep-link URI builder. |
| `internal/config` | 4-layer partial JSON configuration loader (defaults → user → project → explicit/env), dot-notation key getter/setter, and fault-tolerant clamping validator. |
| `internal/width` | Zero-dependency ANSI/OSC-8 stripper, East Asian / CJK / Emoji display-width calculator, grapheme-safe ANSI-preserving truncation, fish-style path abbreviation, and 5-step terminal width waterfall. |
| `internal/hooks` | Lifecycle hook dispatcher (`session-start`, `pre-invocation`, `post-invocation`, `pre-tool`, `post-tool`, `stop`) wiring automatic checkpoints, staged media consumption, and context compaction warnings. |
| `internal/installer` | Zero-touch `EnsureInstalled()` auto-wiring (`auto-install.stamp` fast path, `uninstalled.marker` opt-out, atomic `0600` `settings.json` `statusLine` merge/uninstall, managed `$PATH` symlink, dynamic path-free `agy()` shell hook, `NotifyActiveSessions` refresh), comprehensive `doctor` diagnostics (zero network calls), and optional OS/terminal `agy-hud://` link handler generators. |
| `internal/updater` | Zero-`net/http` GitHub online updater (`update` / `upgrade` / `self-update`): SemVer 2.0 comparison, injectable `curl`+`file://` `Fetcher` (zero `net/http`/`crypto/tls` deps), GitHub Releases API + rate-limit redirect fallback + `--main` source flow, SHA-256 verification against `checksums.txt`, zip-slip-safe archive extraction, atomic runtime-only plugin/binary swap with rollback & duplicate cleanup, live `SIGWINCH` hot-apply signaling, and `update-check.json` cache persistence. |

---

## 简体中文架构说明

> **目标平台：** macOS、Linux 与 Windows 上的 Google Antigravity CLI（`agy` v1.5.23+）  
> **工具链：** Go `1.25+` —— **100% 纯 Go 标准库（`go.mod` 零外部依赖）**  
> **模块路径：** `github.com/redpeak5421/antigravity-hud`  
> **二进制目标：** `bin/antigravity-hud`（Git 仓库内为可移植 POSIX 自举启动器；安装为插件后原地原子替换为原生 Mach-O/ELF 二进制，实现 `< 3 ms` 冷渲染延迟与零运行期网络调用）

### 1. 架构原则与运行期不变量

1. **零外部依赖（仅使用 Go 1.25+ 标准库）：**
   - `go.mod` 不包含任何 `require` 外部依赖。JSON/JSONL 流式解析、PNG/JPEG/GIF/WebP 图像头解析、纯 Go 双线性缩放与 PNG 编码、Kitty / iTerm2 / 24 位半块字符 `▀` 图像渲染、`/dev/ptmx` PTY 分配、原始 `termios` ioctl、SGR/X10 鼠标解析、Kitty CSI-u / xterm `modifyOtherKeys` 按键解码以及原子文件读写均基于 Go 标准库实现。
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

- **纯 Go 直连子进程 PTY 封装（`internal/ptywrap`）：**
  - 直接通过 `/dev/ptmx` 启动 `agy` 子进程，无需 `tmux` 或常驻后台守护进程。
  - **DEC 2026 同步帧合并：** 在 `1.2 ms` 空闲窗口内合并分片重绘（流式输出硬上限 `6 ms`，子进程显式 `?2026h`…`?2026l` 帧安全上限 `12 ms`），对清屏/光标跳转帧自动包裹 `\x1b[?2026h`…`\x1b[?2026l`，普通打字回显保持 `0 ms` 零延迟直通。
  - **两层屏幕匹配命中测试与悬停下划线：** `render` 将可点击区域 `[]core.Rect` 与行快照写入 `PtyHitmapPath(wrapID)`；`OutputTracker` 维护 2D 虚拟终端屏幕，即使在输入区动态增高时也能精确定位 HUD 行，悬停仅施加纯 SGR 下划线（`\x1b[4m`），左右键点击直接路由至 `internal/actions`，零 OSC 8 弹窗。
  - **原生回滚自动让渡：** HUD 交互区外的滚轮/触控板手势会短暂暂停 SGR 鼠标捕获（`1200 ms`），确保终端原生滚屏顺滑，键盘输入或滚动结束后自动恢复。
  - **Kitty CSI-u / `modifyOtherKeys` 粘贴与回车拦截：** 拦截粘贴快捷键（`Cmd+V` / `Ctrl+V` / `Alt+V` / `Ctrl+Shift+V`、空括号粘贴）及拖拽图片路径并暂存到待发送媒体托盘（尊重 Vim `NORMAL` 下的 `Ctrl+V`）；仅在未修饰 `Enter` 提交时逐张以原生括号粘贴注入图片路径，等待子进程确认后再转发回车。
  - **免重启二进制升级热检测与热委派：** `wrap` 记录当前二进制指纹并每秒轻量巡检；磁盘二进制被 `update` 或 `agy plugin install` 替换后，自动触发 `nudgePTYRefresh()` 重绘，`agy-hud://` 点击热委派给新版二进制，弹窗（`Alt+h` 控制中心 / `Alt+i` 图片预览）以 `AGY_HUD_MODAL_CHILD=1` 管道 stdin 模式拉起新版二进制，无需重启 `agy`。
- **独立高清 TUI 图片预览子窗（`internal/imgviewer` + `internal/media`）：**
  - 终端尺寸 `>= 88×22` 时以居中浮窗显示（点击窗外关闭），紧凑终端自动全屏。
  - 支持 **Kitty Graphics Protocol**（`100%` 适配缩放且在 Retina 像素预算内时走无损原始 PNG 直通快路径）、**iTerm2 OSC 1337** 与 **24 位真彩半块字符 `▀`** 回退，可按 `m` 实时切换；支持 `100%–400%` 缩放、2D 平移、胶片条切换（`1`–`9`）、固定（`p`）与发送前单张删除（`x`），并支持 8 语言界面。
- **增量遥测、纯前景色渲染与 8 语言本地化（`internal/telemetry` + `internal/render` + `internal/theme` + `internal/i18n`）：**
  - `transcript.jsonl` 增量读取器按 `(inode, size, mtime_ns, committed_offset, head64, tail64)` 缓存，未变化命中 `< 0.05 ms`；被动解析当前会话 `/swarm` 状态与 mtime 门控的 Git 差异/工作树信息。
  - 4 套预设（`compact` / `standard` / `full` / `zen`）、5 种进度条样式、3 种图标集、8 套无背景色块纯前景色主题（自动降级 `TrueColor` → `256` → `ANSI-16` → `NO_COLOR`）与 4 档窄终端自适应裁剪/折行。
  - 8 语言二级菜单（`en`、`zh-CN`、`zh-TW`、`ja`、`ko`、`ru`、`fr`、`de`）覆盖全部 8 个抽屉、4 标签控制中心与图片预览子窗，主状态栏保持紧凑英文与符号。
- **单命令零接触安装与非阻塞后台水合（`bin/antigravity-hud` + `internal/installer`）：**
  - 自动区分已安装插件模式（`*/.gemini/config/plugins/*` 或无 `.git`）与开发者源码模式（源码模式不覆盖启动器、不清理仓库文件，缓存编译结果到 `bin/.antigravity-hud-<os>-<arch>`）。
  - 覆盖升级或首次冷启动时，被动 `render`/`statusline` 与短超时钩子不阻塞前台，立即派生脱离终端的 `AGY_HUD_BG_HYDRATE=1` 后台水合（完成后主动向父进程 `agy` 发送 `SIGWINCH` 立即重绘）；下载对应平台包并校验 `checksums.txt` SHA-256（装有 Go 1.25+ 时自动回退本地编译，否则回退最新已验证 Release），原子替换 `<PluginDir>/bin/antigravity-hud`，清理非运行期仓库文件（`.git`、`.github`、`.gitignore`、`cmd`、`internal`、`docs`、`AGENTS.md`、`ARCHITECTURE.md`、`README.md`、`go.mod`、`go.sum`）实现 `0 B` 膨胀，并执行 `antigravity-hud install --auto-silent`。
  - `mcp_config.json` 在 `agy` 启动时即自动拉起零工具、零上下文 Token 占用的 `antigravity-hud mcp` 自举进程（未水合时由纯 POSIX `sh_mcp` 零阻塞响应握手并后台水合，稳态二进制内异步执行自检，绝不拖慢 `agy` 启动）；`installer.EnsureInstalled()` 通过两级带版本号 `v3` `auto-install.stamp` 快路径（应对 `agy` 每次启动重写 `settings.json`，版本升级时自动重跑一次）自动完成 `settings.json` `statusLine` 接入（`0600`、备份原有命令）、默认 `config.json` 初始化（升级至 `v3` 时一次性将旧版 `osc8Links`/`osc8Actions` 复位为 `false` 并清理旧版自动注册的 OS 链接处理器，彻底消除终端链接弹窗；OS 链接处理器仅在显式执行 `setup-links` 时按需启用）、`~/.local/bin` 软链接与 `~/.zshrc`（及 `$ZDOTDIR/.zshrc`）动态 `agy()` 函数；显式 `uninstall` 写入 `uninstalled.marker` 停止自动安装，直至手动 `install` 或重新 `agy plugin install`。
- **零 `net/http` 在线更新与免重启热生效（`internal/updater` + `internal/actions` + `internal/dock`）：**
  - 不引入 `net/http`、`crypto/tls`、`crypto/x509`，使用可注入 `Fetcher`（`curl -sS -K -` + `file://`），支持 GitHub Releases API、403/429 HTML 重定向回退与 `--main` 源码回退，校验 SHA-256 与 zip-slip/符号链接防护后原子切换 `<PluginInstallDir>` 并在失败时自动回滚。
  - 更新或修改配置后广播 `SIGWINCH`（`NotifyActiveSessions`）并清理过期快照缓存，配合 `wrap` 热委派与 `dock` `syscall.Exec` 原地重拉起，全程无需重启 `agy` 或 `source ~/.zshrc`。

### 3. 规范动作 URI 契约（`agy-hud://`）

由 `internal/render`、`internal/ptywrap`、`internal/dock`、`internal/dashboard` 与 `internal/actions` 共同遵循（完整 URI 模式列表见上方英文第 4 节）：

- **预设/主题/语言**：`preset/next`、`preset/set/<name>`、`theme/next`、`theme/set/<name>`、`lang/next`、`lang/set/<code>`
- **抽屉与控制中心**：`drawer/toggle/<kind>`、`drawer/close`、`dashboard/open[?tab=1..4]`
- **媒体与剪贴板**：`media/viewer/<id>`、`media/preview/<id>`、`media/rm/<id>`、`media/clear`、`stage/add-screenshot`、`stage/pin/<id>`、`stage/rm/<id>`、`stage/clear`、`clip/clear`、`clip/optimize`、`clip/preview`
- **检查点、暂存与复制**：`checkpoint/undo/<turn>`、`stash/pop/<id>`、`stash/rm/<id>`、`copy?text=<enc>`

### 4. 全部 20 个包职责索引

| 包路径 | 核心职责 |
| :--- | :--- |
| `cmd/antigravity-hud` | CLI 入口与全部子命令路由（`render`、`wrap`、`dock`、`dashboard`、`media`、`checkpoint`/`undo`、`stash`、`config`、`preset`、`theme`、`action`、`install`/`--auto-silent`、`update`、`uninstall`、`setup-links`、`doctor`、`hook`、`bench`、`version`），插件运行期自动触发 `EnsureInstalled()` 并在配置/更新变更后广播 `NotifyActiveSessions()`。 |
| `internal/core` | 共享数据模型、编译期 `Version` 变量、规范路径解析器与原子 JSON/JSONL 持久化。 |
| `internal/ptywrap` | 直连 `/dev/ptmx` PTY 监管器、DEC 2026 合并帧、2D 虚拟屏幕 `OutputTracker`、CSI-u / `modifyOtherKeys` 粘贴与回车拦截、悬停下划线、原生滚屏让渡及磁盘二进制升级热委派。 |
| `internal/imgviewer` | 独立高清 TUI 图片预览子窗（Kitty / iTerm2 / 24 位 `▀`），支持缩放、平移、胶片条、固定、发送前删除、8 语言界面及 `AGY_HUD_MODAL_CHILD=1` 管道模式。 |
| `internal/dashboard` | 4 标签全屏交互控制中心（当前会话代理 / 上下文与配额 / Git·媒体·暂存 / 全局设置与 HUD Studio），支持管道模式热委派。 |
| `internal/dock` | 可选 2 行底部复用器伴随面板（`tmux` / WezTerm / Kitty / Zellij），`< 2 ms` 焦点归还 `agy` 与原地 `syscall.Exec` 热重载。 |
| `internal/render` | 响应式内联 HUD 渲染器（4 预设、4 宽度档、5 进度条、3 图标集、多窗口配额、8 抽屉与精确 `[]core.Rect` 命中表）。 |
| `internal/i18n` | 8 语言二级菜单本地化词典与语言别名归一化。 |
| `internal/media` | 图像头解析与 Token 估算、剪贴板保护/压缩/清除、近期截图检测、SHA-256 去重待发送托盘与 Retina 高清渲染生成。 |
| `internal/telemetry` | 并行被动遥测采集：`transcript.jsonl` 增量尾读、`/swarm` 被动解析、mtime 门控 Git 统计、本地端口探测与工作区自定义计数。 |
| `internal/checkpoint` | 基于 `git stash create` 的离分支影子检查点（`/undo`），不触碰 `HEAD`/暂存区/`refs/stash`，支持差异预览、单文件/整树恢复与恢复前安全快照。 |
| `internal/stash` | 跨会话 Prompt 草稿与暂存图片保险库（`/stash`），支持原子持久化与剪贴板/OSC 52 弹出恢复。 |
| `internal/actions` | 规范 `agy-hud://` URI 分发、IDE/浏览器深链打开、`pending-<wrapID>` 解析、UI 状态原子更新与跨进程 `SIGWINCH` 刷新广播。 |
| `internal/term` | 纯 Go 跨平台原始 `termios`、`TIOCGWINSZ`/`SIGWINCH`、SGR/X10 鼠标与按键解析、DEC 2026 屏幕写入、悬停下划线、OSC 52 与复用器窗格控制。 |
| `internal/theme` | 8 套纯前景色调色板、`Config.Colors` 覆盖、自动色彩降级、能力门控 OSC 8 与 IDE 深链构造。 |
| `internal/config` | 4 层局部 JSON 配置深度合并、点号路径读写与分节容错校验器。 |
| `internal/width` | 零依赖 ANSI/OSC 8 剥离、东亚宽字符与 Emoji 宽度计算、字素安全截断、fish 风格路径缩写与 5 级终端宽度回退。 |
| `internal/hooks` | 生命周期钩子分发（`SessionStart`、`Pre/PostInvocation`、`Pre/PostToolUse`、`Stop`），串联自动检查点、待发媒体消费与压缩预警。 |
| `internal/installer` | 零接触 `EnsureInstalled()` 自动接线、`uninstalled.marker` 退出机制、`settings.json` 原子合并与回滚、`$PATH` 软链、动态 `agy()` 钩子、零网络 `doctor` 诊断与 OS 链接处理器生成。 |
| `internal/updater` | 零 `net/http` GitHub 在线更新器：版本比较、`curl`+`file://` 可注入 `Fetcher`、API/重定向/`--main` 回退、SHA-256 校验、安全解压、原子切换与回滚、`SIGWINCH` 热生效及缓存记录。 |
