# `antigravity-hud` Systems Architecture

> **Target Platform:** Google Antigravity CLI (`agy` v1.5.23+) on macOS, Linux, and Windows  
> **Toolchain:** Go `1.27` — **100% Pure Go Standard Library (Zero external dependencies in `go.mod`)**  
> **Module Path:** `github.com/redpeak5421/antigravity-hud`  
> **Binary Target:** `bin/antigravity-hud` (portable POSIX self-bootstrapping launcher in Git; atomically self-replaces with a native Mach-O/ELF binary in installed plugins for `< 3 ms` cold render latency and zero runtime network calls)

---

## 1. Architectural Principles & Runtime Invariants

1. **Zero External Dependencies (`go 1.27` Stdlib Only):**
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
  3. Hydration downloads `antigravity-hud_<version>_<os>_<arch>.tar.gz` and `checksums.txt` from `${AGY_HUD_RELEASE_BASE_URL:-https://github.com/redpeak5421/antigravity-hud/releases/download/v<version>}` (supporting `file://` directly as well as `curl`/`wget`), verifies SHA-256 (`shasum`/`sha256sum`/`openssl`), extracts `antigravity-hud`, and validates `--version` (falling back to local `CGO_ENABLED=0 go build -buildvcs=false -trimpath` if offline and Go 1.27+ is present).
  4. On completion, hydration atomically swaps (`mv -f`) the native binary into `<PluginDir>/bin/antigravity-hud` (falling back to `<DataDir>/bin/` only when `<PluginDir>/bin` is read-only), deletes any temporary `.prev-*` or stale cached binaries under `<DataDir>/bin/`, prunes non-runtime repo bloat (`.git`, `.github`, `.gitignore`, `cmd`, `internal`, `docs`, `ARCHITECTURE.md`, `README.md`, `go.mod`, `go.sum`) for `0 B` steady-state bloat, and runs `antigravity-hud install --auto-silent` to sync wiring and broadcast `SIGWINCH`.
- **Zero-Touch Auto-Install (`installer.EnsureInstalled()`):**
  - Invoked automatically from `SessionStart` / `PreInvocation` / `render` only when running from `core.PluginInstallDir()` (or when `AGY_HUD_AUTO_INSTALL=1` is explicitly set, ensuring dev checkouts and `go test ./...` never touch real `~/.gemini`, `~/.zshrc`, or `~/.local/bin`).
  - Fast-paths steady-state ticks via an in-process flag plus a stat stamp (`<SessionStateDir>/auto-install.stamp` vs `settings.json` mtime) for `< 1 µs` overhead.
  - Atomically wires `statusLine` in `~/.gemini/antigravity-cli/settings.json` (`0600`, preserving existing keys and backing up any previous non-HUD command), creates default `config.json` if absent, maintains an atomic `antigravity-hud` symlink in `~/.local/bin` (or an active user-writable `$PATH` directory / `$AGY_HUD_BIN_LINK_DIR`, never overwriting an unrelated regular file), and installs a **dynamic path-free `agy()` function** in `~/.zshrc` that resolves plugin/data paths and `uninstalled.marker` at call time (zero `export PATH` or `source ~/.zshrc`).
  - Explicit `antigravity-hud uninstall` removes the managed PATH symlink and writes `<SessionStateDir>/uninstalled.marker` so auto-install stays off until you either run `antigravity-hud install` manually or re-run `agy plugin install ...` (updating `plugin.json` newer than `uninstalled.marker`). Manual `antigravity-hud install [--stack] [--shell-hook=false]` remains available for custom flags or repair.
- **Developer Git-Checkout Mode:** Never overwrites tracked `bin/antigravity-hud` and never prunes repository files (preserving a clean `git status`); caches native builds in gitignored `bin/.antigravity-hud-<os>-<arch>` and rebuilds automatically when `cmd/`, `internal/`, `go.mod`, or `go.sum` are newer (or `AGY_HUD_FORCE_REBUILD=1`).
- **Locking & Circuit-Breaker Safety:** Concurrent hydration is serialized with an atomic `mkdir` lock (reclaiming stale locks older than `60s`). Passive/hook invocations exit `0` quietly on lock contention or failure so `agy`'s 30-failure `statusLine` circuit breaker never trips; interactive commands wait up to `30s` and emit actionable diagnostics on `stderr`.
- **Release Packaging (`.github/workflows/release.yml`):** Tagging `v*` cross-compiles all 6 `CGO_ENABLED=0` targets (`darwin`/`linux` `arm64`/`amd64` `GZIP=-9` `.tar.gz` + `windows` `amd64`/`arm64` `zip -9` `.zip`) with `-buildvcs=false -trimpath -ldflags="-s -w -X github.com/redpeak5421/antigravity-hud/internal/core.Version=${VERSION}"`, builds a lean runtime-only `antigravity-hud-plugin.zip` (`plugin.json`, `hooks.json`, `bin/antigravity-hud`, `skills`, `assets/logo.svg`, `LICENSE` — omitting `docs/` and `README.md`, compressed with `zip -9`), and publishes `checksums.txt`.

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
