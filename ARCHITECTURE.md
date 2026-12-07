# `antigravity-hud` Systems Architecture

> **Target Platform:** Google Antigravity CLI (`agy` v1.5.23+) on macOS, Linux, and Windows  
> **Toolchain:** Go `1.27` — **100% Pure Go Standard Library (Zero external dependencies in `go.mod`)**  
> **Module Path:** `github.com/redpeak5421/antigravity-hud`  
> **Binary Target:** `bin/antigravity-hud` (`< 3 ms` cold render latency, zero network calls)

---

## 1. Architectural Principles & Runtime Invariants

1. **Zero External Dependencies (`go 1.27` Stdlib Only):**
   - `go.mod` contains zero `require` directives. Everything—JSON/JSONL streaming, PNG/JPEG/GIF/WebP header parsing, pure-Go bilinear image scaling and PNG encoding, Kitty/iTerm2/24-bit `▀` image rendering, `/dev/ptmx` PTY allocation, raw `termios` ioctls, SGR/X10 mouse parsing, Kitty CSI-u / xterm `modifyOtherKeys` key decoding, and atomic file I/O—is implemented directly on the Go standard library.
2. **100% Passive Telemetry (Zero Network Calls):**
   - `antigravity-hud` never issues outbound HTTP/API requests. Telemetry is gathered strictly from `agy`'s `statusLine` stdin JSON, incremental `pread` tailing of local `transcript.jsonl` files, passive `/swarm` JSON/JSONL reads, and mtime-gated `git --no-optional-locks` queries.
3. **Circuit-Breaker Immunity:**
   - `agy` disables custom `statusLine` commands after consecutive non-zero exits. The `render`, `statusline`, and `hook` subcommands wrap execution in a top-level `recover()` safety net and unconditionally return exit code `0`.
   - `render` and `hook` paths never mutate `/dev/tty` raw mode or emit SGR mouse-capture sequences; interactive mouse tracking is strictly confined to `wrap`, `dock`, `dashboard`, and `media view`.
4. **Strict Current-Conversation & Per-Window Isolation (`pending-<wrapID>`):**
   - Each `antigravity-hud wrap` invocation generates a unique `AGY_HUD_WRAP_ID` and tracks its active conversation via `WrapSessionPointerPath(wrapID)` (`state/wrap-<wrapID>.json`).
   - Before a brand-new wrapped `agy` window receives its first conversation ID, session resolution stays isolated to `pending-<wrapID>` rather than falling back to `latest.json`. As a result, new windows never inherit another window's `/swarm` roster, active subagents, or pre-submission staged media tray.
   - The inline HUD bar, `Agents` drawer, and Dashboard Tab 1 (`1: Current Agents`) are strictly scoped to the active conversation; cross-workspace multi-session and running-agent discovery lives in Dashboard Tab 4 (`4: Global Settings`).
5. **Strict Plugin Validation Compliance:**
   - All slash commands live under `skills/<name>/SKILL.md` (no legacy `commands/` or `workflows/` directories), each with exact YAML frontmatter `name: <folder>`, a non-empty `description`, and size `<= 24,000` bytes.
   - All 19 packages ship hermetic `*_test.go` suites isolating state under `t.TempDir()` (`PLUGIN_DATA` / `AGY_HUD_DATA_DIR` / `ANTIGRAVITY_APP_DATA_DIR`).

---

## 2. Package Dependency Architecture (All 19 Packages)

```mermaid
flowchart TD
    CMD["cmd/antigravity-hud\nCLI Router · Wiring · Subcommands"]

    subgraph UI["Interactive TUI & PTY Layer"]
        PTY["internal/ptywrap\nDirect-Child /dev/ptmx PTY · DEC 2026\nCSI-u Paste/Enter · Hover · Scroll Yield"]
        VIEW["internal/imgviewer\nDedicated HD TUI Image Preview Sub-Window\nKitty · iTerm2 · 24-bit Half-Block · Zoom/Pan"]
        DASH["internal/dashboard\n4-Tab Fullscreen Command Center\nAgents · Context · Git/Media · Global Settings"]
        DOCK["internal/dock\nOptional 2-Row Mux Split Strip\nAuto-Resizing Drawers · <2ms Refocus"]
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

    subgraph INFRA["Terminal, Actions, Installer & Core Foundation"]
        ACT["internal/actions\nagy-hud:// URI Router · External Links\nAtomic UI State Mutations · Signal Notify"]
        TRM["internal/term\nRaw Termios · SGR/X10 Mouse · Key Parser\nDEC 2026 Screen · Mux Panectl · FS Watcher"]
        INS["internal/installer\nAtomic settings.json Merge/Uninstall\nShell Hook · Doctor · OS Link Handlers"]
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
- **In-Process Modal Hosting:** `Alt+h` opens the 4-Tab Dashboard; `Alt+i` or clicking `[🔍]` / any staged image pill opens the Dedicated HD TUI Image Preview Sub-Window (`internal/imgviewer`). While a modal is active, child PTY output is captured in a bounded 4 MiB ring buffer and restored cleanly on exit.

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

## 5. Complete Package Reference (19 Packages)

| Package | Responsibility |
| :--- | :--- |
| `cmd/antigravity-hud` | CLI entrypoint and subcommand wiring (`render`, `wrap`, `dock`, `dashboard`, `media`, `checkpoint`/`undo`, `stash`, `config`, `preset`, `theme`, `action`, `install`, `uninstall`, `setup-links`, `doctor`, `hook`, `bench`, `version`). |
| `internal/core` | Shared data models (`StatusLineData`, `HookInput`/`HookOutput`, `HudSnapshot`, `RenderOutput`, `Rect`, `PtyHitmap`, `Config`, `SessionUIState`), canonical path resolvers (`DataDir`, `WrapSessionPointerPath`, `PtyHitmapPath`, `StagedMediaDir`, etc.), and atomic JSON/JSONL persistence. |
| `internal/ptywrap` | Direct-child `/dev/ptmx` PTY supervisor (`wrap`), DEC 2026 frame coalescer, 2D virtual screen `OutputTracker`, Kitty CSI-u / `modifyOtherKeys` input router, paste & unmodified-Enter interception, hover underline, native scrollback yield, and in-process modal runner. |
| `internal/imgviewer` | Dedicated HD TUI Image Preview Sub-Window supporting Kitty Graphics Protocol, iTerm2 OSC 1337, and 24-bit `▀` half-blocks with `100%–400%` zoom, 2D pan, clickable filmstrip, pin toggle, pre-send `[×]` deletion, and 8-language chrome. |
| `internal/dashboard` | Fullscreen 4-Tab interactive Command Center (`1: Current Agents`, `2: Context & Quota`, `3: Git, Media & Stash` + 24-bit Lightbox, `4: Global Settings` + HUD Studio & multi-session overview). |
| `internal/dock` | Optional 2-row bottom multiplexer companion strip (`tmux` / WezTerm / Kitty / Zellij) with hover/click hit-testing, auto-resizing inspector drawers, and `< 2 ms` focus return to `agy`. |
| `internal/render` | Responsive inline HUD renderer (4 presets, 4 width stages, 5 bar styles, 3 icon modes, multi-window quota formatter, 8 expandable inspector drawers, and exact spatial `[]core.Rect` hitmaps). |
| `internal/i18n` | Secondary-menu localization catalogs for all 8 languages (`en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `ru`, `fr`, `de`) with alias normalization. |
| `internal/media` | Fast PNG/JPEG/GIF/WebP header inspector & token estimator, clipboard probe/optimizer/clearer, recent screenshot detector, SHA-256-deduplicated pre-send staged media tray, session brain artifact scanner, and Retina `BuildHiResPlacement` generator. |
| `internal/telemetry` | Parallel passive snapshot collector combining incremental `transcript.jsonl` tailing, passive `/swarm` state parsing, mtime-gated Git status/diff/worktree enrichment, localhost port detection, and workspace customization counts. |
| `internal/checkpoint` | Turn-by-turn off-branch Git Shadow Checkpoints (`/undo`) using `git stash create` (zero mutation to `HEAD`, `.git/index`, or `refs/stash`), bounded untracked file backups, diff preview, and full or per-file restore with pre-restore safety snapshots. |
| `internal/stash` | Cross-session prompt draft + staged media vault (`/stash`) with atomic JSON index persistence, push, pop (OS clipboard + OSC 52 + media re-staging), list, and delete. |
| `internal/actions` | Canonical `agy-hud://` URI dispatcher, external IDE/browser deep-link opener, `pending-<wrapID>` session resolver, atomic UI state mutator, and cross-process refresh signaling. |
| `internal/term` | Pure-Go cross-platform raw `termios` mode, `TIOCGWINSZ` / `SIGWINCH` handling, SGR/X10 mouse & keyboard event parsers, DEC 2026 synchronized screen writer, hover cell-span underliner, OSC 52 helper, multiplexer pane controller, and filesystem watcher. |
| `internal/theme` | 8 pure-foreground color palettes, `Config.Colors` overrides, automatic `TrueColor` → `256` → `ANSI-16` → `NO_COLOR` downsampling, capability-gated OSC 8 wrapper, and IDE deep-link URI builder. |
| `internal/config` | 4-layer partial JSON configuration loader (defaults → user → project → explicit/env), dot-notation key getter/setter, and fault-tolerant clamping validator. |
| `internal/width` | Zero-dependency ANSI/OSC-8 stripper, East Asian / CJK / Emoji display-width calculator, grapheme-safe ANSI-preserving truncation, fish-style path abbreviation, and 5-step terminal width waterfall. |
| `internal/hooks` | Lifecycle hook dispatcher (`session-start`, `pre-invocation`, `post-invocation`, `pre-tool`, `post-tool`, `stop`) wiring automatic checkpoints, staged media consumption, and context compaction warnings. |
| `internal/installer` | Atomic `0600` `~/.gemini/antigravity-cli/settings.json` `statusLine` merge/uninstall (preserving existing keys & BOM), `agy()` shell wrapper hook management, comprehensive `doctor` diagnostics, and optional OS/terminal `agy-hud://` link handler generators. |
