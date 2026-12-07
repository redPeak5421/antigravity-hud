<div align="center">

<img src="assets/logo.svg" alt="Antigravity HUD Logo" width="96" height="96" />

# Antigravity HUD (`antigravity-hud`)

**Ultra-Fast, Zero-Flicker Mouse-Interactive Real-Time HUD & Native UX Suite for Google Antigravity CLI (`agy`)**  
**专为 Google Antigravity CLI (`agy`) 打造的极速、零闪烁、鼠标可交互实时终端 HUD 与原生体验增强套件**

[![Go 1.27 Pure Stdlib](https://img.shields.io/badge/Go_1.27-Zero_External_Deps-00ADD8?style=flat-square&logo=go)](#performance--engineering-benchmarks)
[![Render Latency](https://img.shields.io/badge/Render_p99-%3C_3ms-10B981?style=flat-square)](#performance--engineering-benchmarks)
[![Network Calls](https://img.shields.io/badge/Network_Calls-0_(100%25_Passive)-6366F1?style=flat-square)](#system-architecture)
[![Mouse Interactive](https://img.shields.io/badge/Interaction-Pure--Go_PTY_Wrap_%7C_HD_Image_Viewer_%7C_Dashboard-EC4899?style=flat-square)](#mouse-interactive-architecture--keyboard-shortcuts)
[![8-Language Menus](https://img.shields.io/badge/Secondary_Menus-8_Languages-8B5CF6?style=flat-square)](#configuration--theming-reference)
[![Strict Plugin Validator](https://img.shields.io/badge/agy_plugin_validate-strict_0_warnings-F59E0B?style=flat-square)](#30-second-quickstart)

[**English Guide**](#-why-antigravity-hud) · [**简体中文指南**](#-简体中文旗舰文档) · [**30s Quickstart**](#30-second-quickstart) · [**Mouse & PTY Wrap**](#mouse-interactive-architecture--keyboard-shortcuts) · [**HD Image Preview (`/img`)**](#smart-image--attachment-management-img) · [**Configuration (`docs/CONFIGURATION.md`)**](docs/CONFIGURATION.md)

</div>

---

## ✦ Why `antigravity-hud`?

`antigravity-hud` combines sub-3ms passive telemetry, pure-Go direct-child PTY mouse interactivity with **hover-underlined clickable pills** & expandable inspector drawers, **strict current-conversation agent scoping** (inline HUD, `Agents` drawer, and Dashboard Tab 1 `1: Current Agents` show only the active conversation, while global multi-session & global running agent info lives in Tab 4 `4: Global Settings`), **plan & model-group-aware multi-window quota (`5h` + `week`)**, and missing native CLI superpowers—a **Dedicated HD TUI Image Preview Sub-Window** (Kitty Graphics Protocol lossless native PNG / iTerm2 OSC 1337 / 24-bit `▀` fallback with `100%–400%` zoom, pan, filmstrip, pin, and selective pre-send `[×]` deletion), **turn-by-turn Git Shadow Checkpoints (`/undo`)**, and a **prompt + media `/stash` vault**—in a single pure-Go native binary with **zero external dependencies** and **zero network requests**.

- **Pure-Go Direct-Child PTY `wrap` (Zero `tmux`, Zero OSC 8 Popups):** `antigravity-hud wrap` launches `agy` directly on an in-process `/dev/ptmx` PTY with **DEC 2026 (`?2026h`/`?2026l`) synchronized frame coalescing** for zero-flicker rendering, bare single-click HUD hit-testing with zero OS/terminal link popups, and **automatic native trackpad/wheel scrollback yield** so long `agy` outputs scroll smoothly. *(Running `antigravity-hud render` standalone remains 100% passive stdin-to-stdout with zero PTY involvement.)*
- **Strict Current-Conversation Agent Scoping vs. Global Settings View:** The inline HUD bar, `Agents` drawer, and **Dashboard Tab 1 (`1: Current Agents`)** are strictly isolated to the current conversation's subagents and `/swarm` roster (brand-new `agy` windows stay isolated under `pending-<wrapID>` and never inherit foreign conversations' swarms). Global multi-session discovery and running agent overview across all workspaces live cleanly in **Dashboard Tab 4 (`4: Global Settings`)**.
- **Mouse Hover Underline & Pure-Foreground Themes:** Every clickable HUD pill, drawer button, image viewer control, and Dashboard control underlines in bold `hoverFg` on mouse hover (`\x1b[1;4m`), giving unmistakable visual separation between clickable and non-clickable regions across 8 pure-foreground themes with **zero background fill boxes**.
- **Plan & Model-Group-Aware Multi-Window Quota (`5h` + `week`):** Automatically classifies active model groups (`Gem` for Gemini models, `C/G` for Claude & GPT models), surfaces both rolling `5h` and `week` windows with reset countdowns, burn-pace badges (`▲safe` / `▼fast`), plan tier badges (`[Ultra]`/`[Pro]`/`[Plus]`), credits, and banked resets.
- **Dedicated HD TUI Image Preview Sub-Window & Selective Pre-Send `[×]` Deletion:** Pasted (`Cmd+V`/`Ctrl+V`/`Alt+V`/drag) and staged images appear in the pre-send tray with a single crisp `🔍` preview button (`[#1 ui.png 1440×900 🔍 ×]`). Click `[🔍]` (or the pill), press **`Alt+i`**, or run **`antigravity-hud media view`** to launch the floating **Dedicated HD TUI Image Preview Sub-Window** with **Kitty Graphics Protocol** (lossless native PNG pass-through at 100% fit), **iTerm2 OSC 1337**, and universal **24-bit TrueColor half-block (`▀`)** fallback—complete with `100%–400%` zoom, 2D pan, clickable filmstrip, pin toggle (`p`), and surgical `[×]` deletion before pressing `Enter` without disturbing your typed prompt draft. Pressing `Enter` automatically submits all remaining pre-send images natively with your prompt and clears unpinned items once sent; already-submitted conversation history images are never offered for deletion.
- **8-Language Secondary Menus:** Localize all 8 inspector drawers, the 4-Tab Dashboard (`1: Current Agents` … `4: Global Settings`), and the Dedicated HD Image Preview Sub-Window into **English, 简体中文, 繁體中文, 日本語, 한국어, Русский, Français, or Deutsch** while keeping the primary inline HUD bar crisp and compact in English/symbols.

---

## Visual Showcase: Presets, Inspector Drawers & HD Image Preview Sub-Window

### 1. Four Density Presets (`compact` · `standard` · `full` · `zen`)

Clicking `[◈ Std ▾]` cycles **`compact` → `standard` → `full`** (never accidentally dropping telemetry into `zen`; `zen` is explicitly selectable from the Theme drawer, Dashboard Tab 4, or CLI).

```text
┌─ zen (1 line · zero distraction) ──────────────────────────────────────────────────────────┐
│ ✦ Carbon·M │ 🌿 main* │ 🧠 ▰▰▰▱▱▱ 32% │ [◈ Zen ▾]                                          │
└────────────────────────────────────────────────────────────────────────────────────────────┘

┌─ compact (1 line · high-density daily driver) ─────────────────────────────────────────────┐
│ ✦ Gemini 4 Carbon · Med │ antigravity-hud │ 🌿 main* ↑2 +148/-19 │ 🧠 ▰▰▰▱▱▱ 32% │ 🔋 Gem 5h:92% │ $0.08 │ [◈ Compact ▾] [≡] │
└────────────────────────────────────────────────────────────────────────────────────────────┘

┌─ standard (default · 2-row signal-gated HUD + optional media row + interactive pills) ─────┐
│ ✦ Gemini 4 Carbon · Med │ ~/D/antigravity-hud │ 🌿 main* ↑2 +148/-19 [🛡 Undo] │ 🧠 ▰▰▰▍▱▱▱▱ 32% (335k/1.0M) ~14t │
│ 🔋 Gem 5h:92%(3h40m) week:84% · C/G 5h:100% week:96% ▲safe │ ⚡ 94 tok/s ⣀⣄⣤⣦⣶ │ $0.08 │ 🐝 Swarm 4/5 │ [◈ Std ▾] [≡] │
│ [#1 ui.png 1440×900 🔍 ×] [#2 trace.png 1280×720 🔍 ×] [×All]                              │
└────────────────────────────────────────────────────────────────────────────────────────────┘

┌─ full (3-row complete telemetry · token breakdown · plan badge · sparklines · studio) ─────┐
│ ✦ Google · Gemini 4 Carbon [Med] │ ~/Dev/Project/antigravity-hud ("Build HUD") │ 🌿 main* ↑2 +148/-19 {stash:1} │ [◈ Full ▾] [🎨] [≡] │
│ 🧠 ▰▰▰▍▱▱▱▱▱▱ 32% (335k/1.0M) In:28k·Cache:307k(91%)·Out:8.2k ~14 turns │ 🔋 [Pro] ▰▰▰▰▱ Gem 5h:92%(3h40m) week:84% ▲safe +2↻ │
│ ⚡ 94 tok/s ⣀⣄⣤⣦⣶⣷ │ ⏱ 12m40s │ $0.08 │ 🔒 Sandbox │ 3 skills · 1 hook │ 🌐 :5173 │ [#1 ui.png 1440×900 🔍 ×] │
└────────────────────────────────────────────────────────────────────────────────────────────┘
```

### 2. Dedicated HD TUI Image Preview Sub-Window & Expandable Inspector Drawers

Click **`[🔍]`** on any staged pill (`[#1 ui.png 1440×900 🔍 ×]`), press **`Alt+i`** inside `wrap`, or run `antigravity-hud media view` to open the floating **Dedicated HD TUI Image Preview Sub-Window** (native Kitty/iTerm2 pixel rendering or 24-bit `▀` fallback):

```text
  ╭─ 🖼 Image Preview [1/2] · ui-mockup.png ────────────────────────────────── [✕ Close Esc] ─╮
  │ 1440×900 · 186 KB · ~780 tok [✦ HD] 100%   [◀ Prev] [Next ▶] [+] [-] [Fit] [📌 Pin] [🗑 Delete ×] │
  ├───────────────────────────────────────────────────────────────────────────────────────────┤
  │                                                                                           │
  │            [ Retina-sharp Kitty Graphics / iTerm2 OSC 1337 / 24-bit ▀ Canvas ]            │
  │                                                                                           │
  │ [▶ #1 ui-mockup.png (1440×900)]  [#2 error-trace.png (1280×720)]                          │
  ╰─ +/- Zoom · 0/f Fit · Arrows/WASD Pan · m HD/24b · p Pin · x Delete · 1-9 Switch · Esc ──╯
```

Single-clicking any hover-underlined HUD pill opens its contextual inline inspector drawer right in-TUI:

```text
┌─ 🖼 Pre-Send Media ───────────────────────────────────────────────────── [Clear All] [×] ─┐
│  Quota  Ctx  Git  ● Img  Agents  Tools  Undo  Theme                                       │
│ #1 ui-mockup.png       1440×900 · 186 KB · ~780 tok         [🔍 Preview] [📌] [×]         │
│ #2 error-trace.png     1280×720 ·  64 KB · ~520 tok         [🔍 Preview] [📌] [×]         │
│ 🔍 / Alt+i → Image Preview · 📌 Pin · × Remove                                            │
└───────────────────────────────────────────────────────────────────────────────────────────┘
```

```text
┌─ 🔋 Usage & Model Quota ─────────────────────────────────────────────── [Copy] [≡] [×] ──┐
│  ● Quota  Ctx  Git  Img  Agents  Tools  Undo  Theme                                       │
│ GEMINI MODELS [ACTIVE]   5h Limit: 92.0% (↻3h40m ▲safe) │ Week Limit: 84.0% (↻4d12h)     │
│ CLAUDE & GPT MODELS      5h Limit: 100%  (available)    │ Week Limit: 96.0% (↻5d02h)     │
│ Banked Resets: 2 (1 claimable)                                                            │
└───────────────────────────────────────────────────────────────────────────────────────────┘
```

---

## System Architecture

```mermaid
flowchart LR
    subgraph AGY["Antigravity CLI (agy v1.5.23+)"]
        SL["StatusLineRunner\n(stdin JSON · 29+ live fields)"]
        HK["Lifecycle Hooks\n(SessionStart · Pre/PostInvocation · Tools)"]
        BRAIN["Passive Local State\ntranscript.jsonl · swarm/ · .git/"]
    end

    subgraph HUD["bin/antigravity-hud (Pure Go 1.27 · 0 External Deps · <3ms Render)"]
        COL["Telemetry Collector\nO(delta) JSONL Tailer + Mtime Git Cache"]
        RND["Responsive Renderer\n4 Presets · 8 Pure-FG Themes · 8-Lang i18n · Rect Hitmaps"]
        MED["Media / Undo / Stash\nKitty · iTerm2 · 24-bit ▀ · Native Enter Submit · git stash create"]
        STATE[("${PLUGIN_DATA}/state/\nsnapshot + ui + staged + pty-hitmap")]
    end

    subgraph UI["Zero-Flicker Interactive Surfaces"]
        WRAP["Primary: antigravity-hud wrap\nPure-Go Direct-Child PTY · DEC 2026 · Hover Underline · Native Scroll Yield"]
        VIEW["HD Sub-Window: antigravity-hud media view\nKitty / iTerm2 / 24-bit ▀ · 100%-400% Zoom · Pan · Filmstrip (Alt+i / [🔍])"]
        DASH["Modal: antigravity-hud dashboard\n4-Tab Command Center (Alt+h / [≡])"]
        DOCK["Optional: antigravity-hud dock\nIsolated 2-Row Mux Split · <2ms Auto-Refocus"]
    end

    SL -->|stdin JSON| COL
    BRAIN -->|pread delta| COL
    HK -->|Checkpoints & Staged Media| MED
    COL --> STATE
    COL --> RND
    RND --> WRAP
    STATE <--> WRAP
    STATE <--> VIEW
    STATE <--> DASH
    STATE <--> DOCK
```

For full details across all 19 Go packages, see [`ARCHITECTURE.md`](ARCHITECTURE.md).

---

## 30-Second Quickstart

### Step 1: Install the Plugin Bundle

```sh
# Clone from GitHub and install as an Antigravity CLI plugin
git clone https://github.com/redpeak5421/antigravity-hud.git
agy plugin install ./antigravity-hud
```

*(Or install the standalone Go binary directly with Go 1.27+:)*

```sh
go install github.com/redpeak5421/antigravity-hud/cmd/antigravity-hud@latest
```

Installing the plugin bundle places `plugin.json`, `hooks.json`, `bin/antigravity-hud` (automatically exposed on `PATH`), and slash skills (`/hud`, `/img`, `/undo`, `/stash`) into `~/.gemini/config/plugins/antigravity-hud/`.

### Step 2: Activate `statusLine` & Pure-Go PTY `agy()` Wrapper

Because Antigravity CLI plugins do not auto-modify `~/.gemini/antigravity-cli/settings.json`, activate the HUD with one command:

```sh
~/.gemini/config/plugins/antigravity-hud/bin/antigravity-hud install
```

`antigravity-hud install`:
- Atomically wires `"statusLine"` into `~/.gemini/antigravity-cli/settings.json` (`0600` permissions), **preserving 100% of existing keys & UTF-8 BOM** and backing up any prior `statusLine` for `--restore`.
- Installs the zero-`tmux` pure-Go PTY `agy()` wrapper hook in your shell profile (`--shell-hook=true` by default; pass `--shell-hook=false` for passive-only `statusLine`).
- Initializes `~/.gemini/config/plugin_data/antigravity-hud/config.json`.

*(Or run directly anytime without shell hooks via `antigravity-hud wrap`, or activate passive statusLine inside `agy` via `/statusline ~/.gemini/config/plugins/antigravity-hud/bin/antigravity-hud render`.)*

### Step 3 *(Optional)*: Verify Health with `doctor`

```sh
antigravity-hud doctor
```

---

## Mouse-Interactive Architecture & Keyboard Shortcuts

| Mode | How to Launch | Interactive Capabilities | Scrolling & Compatibility |
| :--- | :--- | :--- | :--- |
| **Pure-Go PTY `wrap`** *(Recommended)* | `agy` *(via shell hook)* or `antigravity-hud wrap` | Zero `tmux`, zero OSC 8 popups. Hover any clickable HUD pill or drawer button for **bold underline** feedback; single-click to open drawers, cycle presets (`[◈ Std ▾]`), open HD Image Preview (`[🔍]`), delete (`[×]`), or open Dashboard (`[≡]`). | **DEC 2026** synchronized frame coalescing (zero flicker) + **automatic native trackpad/wheel scrollback yield** so long `agy` conversations scroll smoothly. |
| **Dedicated HD TUI Image Preview Sub-Window** | Press **`Alt+i`**, click **`[🔍]`** or any staged pill `[#1 name W×H 🔍 ×]`, or run `antigravity-hud media view` | Floating inset TUI image viewer with **Kitty Graphics Protocol** (lossless native PNG), **iTerm2 OSC 1337**, and **24-bit `▀`** fallback (`m` toggle), `100%–400%` zoom, 2D pan, clickable filmstrip, pin (`p`), and pre-send `[×]` delete. | Runs in-process over `wrap` (restoring buffered PTY output on close), as a floating popup inside `tmux`/WezTerm/Kitty/Zellij, or standalone in any terminal. |
| **4-Tab Command Center (`dashboard`)** | Click **`[≡]`**, press **`Alt+h`**, or run `antigravity-hud dashboard` | Fullscreen mouse + keyboard modal across 4 tabs: **1. Current Agents** *(strictly current conversation's subagents & `/swarm`)*, **2. Context & Quota**, **3. Git, Media & Stash (+ 24-bit Gallery & Lightbox)**, **4. Global Settings** *(HUD Studio, 8-Language Selector, 24 Live Toggles & Global Sessions / Running Agents across all workspaces)*. | Every terminal; runs in-process over `wrap` with buffered PTY output restore on exit (`q` / `Esc`). |
| **Companion Strip (`dock`)** *(Optional)* | `antigravity-hud dock` *(inside `tmux` / WezTerm / Kitty / Zellij)* | Dedicated 2-row bottom split PTY with hover underline, auto-resizing drawers (`2 <-> 12 rows`), and `< 2ms` focus return to `agy`. | Runs in its own isolated multiplexer pane. |
| **Passive `render`** | Automatic via `settings.json` `statusLine` | `< 3ms` pure ANSI status line (`osc8Links` and `osc8Actions` are `false` by default; opt in via config if you want `Cmd+Click` IDE links outside `wrap`). | Zero PTY wrapping, exit `0` guaranteed. |

### Essential Keyboard Shortcuts

| Scope | Shortcut | Action |
| :--- | :--- | :--- |
| **Inside `wrap` (`agy`)** | **`Alt+i`** | Open the **Dedicated HD TUI Image Preview Sub-Window** (`Kitty` / `iTerm2` / `24-bit ▀`) |
| **Inside `wrap` (`agy`)** | **`Alt+h`** | Open / toggle the fullscreen 4-Tab Interactive Dashboard |
| **HD Image Preview Sub-Window** | `+` / `=` · `-` / `_` · `0` / `f` | Zoom in / out (`100%` → `150%` → `200%` → `300%` → `400%`) · Reset to Fit (`100%`) |
| **HD Image Preview Sub-Window** | `←`/`→`/`↑`/`↓` · `h`/`j`/`k`/`l` · `w`/`a`/`s`/`d` · Wheel | Pan zoomed image (`>100%`); switch previous/next image when at `100%` Fit |
| **HD Image Preview Sub-Window** | `1`–`9` · `[` / `]` · `Tab` / `Shift+Tab` | Jump directly to filmstrip image `#1..#9` or step prev/next |
| **HD Image Preview Sub-Window** | `m` · `p` | Toggle **`[✦ HD]`** (Kitty/iTerm2) ↔ **`[▀ 24b]`** (half-block) · Toggle **`[📌 Pin]`** |
| **HD Image Preview Sub-Window** | `x` / `d` *(unzoomed)* / `Delete` / `Backspace` · `[🗑 Delete ×]` | Delete selected pre-submission image immediately before pressing `Enter` |
| **HD Image Preview Sub-Window** | `Esc` / `q` / `Enter` · `[✕ Close Esc]` *(or click outside window)* | Close sub-window cleanly and return to `agy` prompt |
| **Dashboard (Global)** | `1`–`4` · `Tab` / `Shift+Tab` | Switch between Tabs 1–4 (`1: Current Agents` … `4: Global Settings`) |
| **Dashboard (Global)** | `↑`/`↓` or `j`/`k` | Move selection cursor / scroll |
| **Dashboard (Global)** | `p` · `t` · `g` | Cycle **Preset** · **Theme** · **Language** (8 languages) live |
| **Dashboard (Global)** | `u` · `q` / `Esc` | Quick undo latest checkpoint · Close Dashboard |
| **Dashboard Tab 3 Gallery** | `Enter` / `Space` / `v` · `x` / `d` / `X` | Open built-in 24-bit `▀` Lightbox (`←`/`→`, `x`, `Esc` back) · Delete item / clear tray |

---

## Native CLI UX Superpowers (`/img`, `/undo`, `/stash`, `/hud`)

### Smart Image & Attachment Management (`/img`)

1. **Dedicated HD TUI Image Preview Sub-Window & Native Submit on `Enter`:** Inside `antigravity-hud wrap`, images you paste (`Cmd+V`/`Ctrl+V`/`Alt+V`), drag onto the terminal, or stage via CLI enter the **pre-submission** media tray as crisp pills (`[#1 ui.png 1440×900 🔍 ×]`). Click **`[🔍]`** (or the pill), press **`Alt+i`**, or run `antigravity-hud media view` to inspect them in Retina clarity via **Kitty Graphics Protocol** (lossless native PNG fast-path at 100% fit), **iTerm2 OSC 1337**, or **24-bit TrueColor half-blocks (`▀`)**—with `100%–400%` zoom, 2D pan, clickable filmstrip, pin toggle (`p`), and surgical **`[×]`** deletion **before pressing `Enter`** without clearing your typed prompt draft. When you press `Enter`, all remaining pre-send images are automatically submitted natively with your prompt and unpinned items are cleared once sent; already-submitted conversation history images are **not** offered for deletion in the HUD, drawer, viewer, or Tab 3.
2. **Pre-Paste Retina Clipboard Guard *(Opt-In via `display.showClipboard: true`)*:** Inspects OS clipboard image dimensions & token estimates (`antigravity-hud media clipboard`), previews clipboard images in the HD sub-window (`antigravity-hud media view clipboard`), compresses Retina screenshots in-place (`<= 1280px`, saving **70–85%** tokens via `media optimize`), or clears clipboard images while **preserving plain text** (`media clear-clipboard`).
3. **Inline CLI Previews & Dashboard Tab 3 Gallery:** Run `antigravity-hud media preview <n>` for a one-shot inline terminal preview (Kitty / iTerm2 / 24-bit `▀`), or `antigravity-hud dashboard --tab 3` (`Alt+h` → `3`) to manage staged media alongside git diff, checkpoints, and stashes.
4. **Session Media Diagnostics (CLI Only):** `antigravity-hud media session` lists brain disk artifacts for manual CLI auditing outside the pre-send tray.

### Turn-by-Turn Git Shadow Checkpoints (`/undo`)

Antigravity CLI's built-in `Esc Esc -> r` rewinds chat history only. `antigravity-hud` automatically captures an off-branch commit snapshot on every turn via `git stash create` (`< 10ms`, **zero mutation** to `HEAD`, `.git/index`, or `refs/stash`) plus untracked file backups:

```sh
antigravity-hud checkpoint list                         # View turn snapshots & changed file counts
antigravity-hud checkpoint diff 3                       # Inspect exact diff vs Turn #3
antigravity-hud checkpoint restore 3                    # Roll back workspace (creates safety snapshot first!)
antigravity-hud checkpoint restore 3 internal/foo.go    # Roll back only specific file(s)
```

### Prompt Draft + Media Vault (`/stash`)

Need to pause a complex multi-image prompt to fix a quick bug? Park both text and staged media together:

```sh
antigravity-hud stash push "Finish streaming parser refactor"
antigravity-hud stash list
antigravity-hud stash pop <id>   # Copies text via clipboard + OSC 52 and restores staged images!
```

---

## Configuration & Theming Reference

> **Complete Key-by-Key Manual (All 96 Config Fields, Bilingual EN & 简体中文):**  
> 👉 **[`docs/CONFIGURATION.md`](docs/CONFIGURATION.md)**

Configuration merges across **4 precedence layers** (partial JSON files override only the fields you specify; unspecified booleans are preserved and invalid fields fall back safely):

1. **Built-in Defaults** (`core.DefaultConfig()`)
2. **User Config**: `~/.gemini/config/plugin_data/antigravity-hud/config.json` *(primary save target)* → `~/.gemini/antigravity-cli/hud/config.json`
3. **Project Override**: `<workspace>/.agents/antigravity-hud.json` → `<workspace>/.antigravity-hud.json`
4. **Explicit Path & Environment Overrides**: `$AGY_HUD_CONFIG`, `AGY_HUD_PRESET`, `AGY_HUD_THEME`, `AGY_HUD_LANG` / `AGY_HUD_LANGUAGE`, `NO_COLOR`, `AGY_HUD_WIDTH`

### Secondary-Menu Localization (`language`)

`antigravity-hud` supports **8 languages** (`en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `ru`, `fr`, `de`, plus common aliases like `zh`, `cn`, `tw`, `hk`, `jp`, `kr`):

- **Scope:** `language` applies **ONLY to secondary menus** (the 8 inline inspector drawers, the 4-Tab Dashboard `1: Current Agents` … `4: Global Settings`, and the Dedicated HD TUI Image Preview Sub-Window). **The primary inline TUI HUD bar always remains in its compact English/symbol layout** to preserve column alignment and scannability.
- **Switch anytime:** Run `antigravity-hud config set language zh-CN`, press **`g`** inside the Dashboard, click language buttons in **Tab 4 (`4: Global Settings`)** / Theme Drawer, or export `AGY_HUD_LANG=zh-CN`.

### Built-In Pure-Foreground Themes (`theme`)

All 8 built-in themes (`antigravity`, `grok-neon`, `catppuccin`, `tokyo-night`, `nord`, `gruvbox`, `zen-mono`, `light`) use **pure foreground colors with zero UI background fills** (`pillBg: ""`, `hoverBg: ""`), bold + **hover underline** on clickable controls, and automatic `TrueColor` → `256-Color` → `ANSI-16` → `NO_COLOR` downsampling.

### Quick CLI Configuration Examples

```sh
antigravity-hud config list                          # Inspect all active keys
antigravity-hud config get language                  # Check current secondary-menu language
antigravity-hud config set language zh-CN            # Localize drawers, dashboard & image viewer to 简体中文
antigravity-hud config set preset full               # Switch default preset (compact|standard|full|zen)
antigravity-hud config set theme tokyo-night         # Switch color theme
antigravity-hud config set display.barStyle braille  # smooth | block | dot | braille | ascii
antigravity-hud config set display.showClipboard true # Opt in to pre-paste clipboard guard
antigravity-hud config reset                         # Restore DefaultConfig()
```

### Minimal `config.json` Example

```json
{
  "preset": "standard",
  "theme": "antigravity",
  "language": "en",
  "osc8Links": false,
  "osc8Actions": false,
  "display": {
    "barStyle": "smooth",
    "showClipboard": false,
    "showRecentScreenshots": false
  }
}
```

For all **96 configurable keys** (`git`, 38 `display` toggles, 9 `thresholds`, 3 `checkpoints`, and 24 `colors` tokens) and a complete copy-pasteable JSON template, see **[`docs/CONFIGURATION.md`](docs/CONFIGURATION.md)**.

---

## Performance & Engineering Benchmarks

| Metric | Target | Measured (`darwin/arm64`) | How It Is Achieved |
| :--- | :--- | :--- | :--- |
| **Active Network / API Calls** | `0` | **`0`** | 100% passive `StatusLineData` stdin + local brain/git files |
| **External Go Dependencies** | `0` | **`0`** | Pure Go 1.27 stdlib (`go.mod` has zero `require` directives) |
| **Cold Render Latency (`render`)** | `< 5.0 ms` | **`~1.8 – 2.7 ms` p99** | Native Mach-O/ELF binary + parallel collectors + compact JSON cache |
| **Unchanged Transcript Tail Hit** | `< 0.2 ms` | **`< 0.05 ms`** | `(inode, size, mtime_ns, offset, head64, tail64)` stat fast-path |
| **Zero-Flicker Frame Coalescing** | 160+ FPS | **DEC 2026 atomic flush** | `1.2ms` coalesce / `6ms` hard cap (`?2026h`…`?2026l`) + 0ms typing echo |
| **Circuit-Breaker Immunity** | Never exit `!= 0` | **100% exit `0`** | Top-level `recover()` safety net guarantees `agy`'s 30-fail breaker never trips |

---

<a id="-简体中文旗舰文档"></a>

## 🇨🇳 简体中文旗舰文档

### 核心亮点：为什么选择 `antigravity-hud`？

`antigravity-hud` 专为 Google Antigravity CLI (`agy`) 打造，采用纯 Go 1.27 标准库编写，**零外部依赖、零网络请求、渲染延迟 `< 3ms`**，带来开箱即用的极速遥测与原生体验增强：

1. **纯 Go 直连子进程 PTY `wrap`（零 `tmux`、零 OSC 8 弹窗、零闪烁、丝滑滚动）**：
   - `antigravity-hud wrap` 直接通过进程内 `/dev/ptmx` 启动 `agy`，无需安装或配置 `tmux`，默认关闭 `osc8Links` / `osc8Actions` 以杜绝终端误触链接弹窗。
   - 内置 **DEC 2026 (`?2026h`/`?2026l`) 同步帧合并引擎**，彻底消除多行重绘闪烁；同时支持**原生触控板与滚轮回滚自动让渡**，长对话输出滚动如原生终端般顺滑。
   - **鼠标悬停下划线高亮**：所有可点击 HUD 胶囊、抽屉按钮、图片预览子窗按钮与控制面板控件在鼠标悬停时均呈现**加粗下划线**（纯前景色、无背景色块），可点击与不可点击区域一目了然。
2. **严格当前会话代理隔离与全局视图分离**：
   - 主 HUD 状态栏、`Agents` 代理抽屉与控制中心 **Tab 1（`1: 当前会话代理`）** 严格限定仅展示**当前对话**的子代理与 `/swarm` 集群状态，新建空白 `agy` 窗口通过 `pending-<wrapID>` 完全隔离，绝不串扰历史或其他窗口的集群信息。
   - 跨工作区的全局多会话列表与全局代理运行概览统一位于控制中心 **Tab 4（`4: 全局设置`）**，与预设、主题、8 语言切换及 24 项组件开关同屏管理。
3. **套餐与模型组感知的多窗口配额（`5h` + `week`）**：
   - 自动识别当前活跃模型家族（`Gem` = Gemini 模型组、`C/G` = Claude & GPT 模型组），将当前组置顶展示，同时呈现滚动 `5h` 与 `week` 双窗口余量、重置倒计时、消耗速率（`▲safe` / `▼fast`）、套餐标识（`[Ultra]`/`[Pro]`）、积分与储备重置次数。
4. **独立高清 TUI 图片预览子窗与发送前精准 `[×]` 删除（`/img`）**：
   - 专注管理**按 `Enter` 提交前**粘贴（`Cmd+V` / `Ctrl+V` / `Alt+V` / 拖拽图片）与暂存的**待发送图片**；状态栏胶囊精简为单一清晰的 `🔍` 预览图标（`[#1 ui.png 1440×900 🔍 ×]`）。
   - **一键唤起高清图片预览子窗**：在 `wrap` 中按下 **`Alt+i`**、点击胶囊上的 **`[🔍]`**（或胶囊本身）、或运行 **`antigravity-hud media view`**，即可弹出悬浮式 **独立高清 TUI 图片预览子窗**。
   - **多协议真像素渲染**：自动选用 **Kitty Graphics Protocol**（`100%` 适应缩放下直通无损原图 PNG）或 **iTerm2 OSC 1337**，并在任意终端/tmux 自动回退至 **24 位真彩半块字符（`▀`）**（按 `m` 或点击 `[✦ HD]`/`[▀ 24b]` 实时切换）。
   - **丰富交互与快捷键**：支持 `100%–400%` 无级步进缩放（`+`/`-`/`0`/`f`）、放大后 2D 拖拽平移（方向键/`hjkl`/`wasd`/滚轮）、底部胶片条快速切图（`1`–`9`/`[`/`]`/`Tab`）、固定多轮保留（`p` / `[📌 Pin]`）、以及发送前精准单张删除（`x`/`d`/`Delete`/`Backspace` 或点击 `[×]` / `[🗑 Delete ×]`），完全不影响已输入的 Prompt 草稿。
   - **原生自动提交与清空**：按下 `Enter` 时，待发送托盘中保留的图片会自动随 Prompt 以原生方式逐张提交，并在发送后自动清空未固定项；已提交进入历史对话的图片不会出现在 HUD、预览子窗或 Tab 3 中供删除。
5. **逐轮无感 Git 影子检查点（`/undo`）与草稿保险箱（`/stash`）**：
   - 每轮对话前通过 `git stash create`（`< 10ms`，**零触碰** `HEAD`、`.git/index` 与 `refs/stash`）创建影子快照并备份新增未跟踪文件，随时一键对比 Diff 或全量/按文件回滚（回滚前自动创建安全保护点）。
   - `/stash` 一键将写了一半的 Prompt 草稿连同待发图片打包存入保险箱，随时跨会话 `pop` 恢复。

### 30 秒极速上手

```sh
# 1. 从 GitHub 克隆并安装为 Antigravity CLI 插件
git clone https://github.com/redpeak5421/antigravity-hud.git
agy plugin install ./antigravity-hud

# 2. 原子写入 ~/.gemini/antigravity-cli/settings.json（0600 权限）并配置纯 Go PTY agy() 封装
~/.gemini/config/plugins/antigravity-hud/bin/antigravity-hud install

# 3. 运行环境与终端能力自检
antigravity-hud doctor
```

*(也可直接通过 Go 1.27+ 安装独立二进制：)*

```sh
go install github.com/redpeak5421/antigravity-hud/cmd/antigravity-hud@latest
```

> 也可以在 `agy` 对话框中直接使用内置斜杠技能：
> - `/hud` — 切换预设（`compact` / `standard` / `full` / `zen`）、8 款纯前景色主题、8 种二级菜单语言、开关组件或运行 `doctor` 诊断。
> - `/img` — 通过独立高清 TUI 图片预览子窗（`Alt+i` / 点击 `[🔍]` / `antigravity-hud media view`）预览、缩放（`100%–400%`）、平移、固定或删除提交前粘贴（`Cmd+V`/`Ctrl+V`/`Alt+V`/拖拽）与暂存的待发送图片（按 `Enter` 自动原生提交并清空）、压缩或清理剪贴板图片。
> - `/undo` — 浏览每轮对话的 Git 影子检查点、对比代码改动、全量或按文件回滚工作区。
> - `/stash` — 暂存、查看、恢复或删除 Prompt 草稿与待发图片组合。

### 配置说明（四层合并与 8 语言二级菜单）

> **完整 96 项配置键值手册（中英双语）：** 👉 **[`docs/CONFIGURATION.md`](docs/CONFIGURATION.md)**

配置按四层从低到高局部深度合并（未写明的布尔开关自动保留，非法字段安全回退，绝不崩溃）：

1. **内置默认值**（`core.DefaultConfig()`）
2. **用户级全局配置**：`~/.gemini/config/plugin_data/antigravity-hud/config.json`（默认保存位置）→ `~/.gemini/antigravity-cli/hud/config.json`
3. **项目与工作区覆盖**：`<workspace>/.agents/antigravity-hud.json` → `<workspace>/.antigravity-hud.json`
4. **显式路径与环境变量**：`$AGY_HUD_CONFIG`、`AGY_HUD_PRESET`、`AGY_HUD_THEME`、`AGY_HUD_LANG` / `AGY_HUD_LANGUAGE`、`NO_COLOR`、`AGY_HUD_WIDTH`

**关于 `language` 多语言选项（重要）：**
- 支持 **8 种语言**：`en`、`zh-CN`、`zh-TW`、`ja`、`ko`、`ru`、`fr`、`de`（自动识别 `zh`、`cn`、`tw`、`hk`、`jp`、`kr` 等常见别名）。
- **生效范围仅限二级菜单**（8 个内联检查抽屉 + 4 标签控制中心 `1: 当前会话代理` … `4: 全局设置` + 独立高清 TUI 图片预览子窗）；**主 TUI HUD 状态栏始终保持紧凑的英文与符号布局**，保证宽度紧凑、排版稳定。

**常用 CLI 配置命令：**

```sh
antigravity-hud config list                          # 查看全部生效配置项
antigravity-hud config get language                  # 查看当前二级菜单语言
antigravity-hud config set language zh-CN            # 将二级菜单切换为简体中文（也可在控制面板按 g 循环）
antigravity-hud config set preset full               # 切换默认预设（单击 [◈ Std ▾] 在 compact/standard/full 间循环）
antigravity-hud config set theme catppuccin          # 切换 8 款内置纯前景色主题
antigravity-hud config set display.showClipboard true # 按需开启粘贴前剪贴板大图检测（默认 false）
antigravity-hud config reset                         # 重置为出厂默认配置
```

完整字段表（12 项顶层配置 + 10 项 `git` + 38 项 `display` + 9 项 `thresholds` + 3 项 `checkpoints` + 24 项 `colors`）与可直接复制的完整 `config.json` 示例请查阅 **[`docs/CONFIGURATION.md`](docs/CONFIGURATION.md)**。

---

## CLI Subcommands Quick Reference

```text
antigravity-hud [render]                    Render statusLine HUD from stdin JSON (default, <3ms)
antigravity-hud wrap [agy args...]          Launch agy in pure-Go direct-child PTY supervisor (aliases: start, agy)
antigravity-hud media view [item]           Open Dedicated HD TUI Image Preview Sub-Window (Kitty / iTerm2 / 24-bit ▀)
antigravity-hud dashboard [--tab 1..4]      Open 4-tab fullscreen interactive command center ([≡] / Alt+h)
antigravity-hud dock [spawn|toggle|--once]  Launch optional 2-row mouse-interactive mux companion dock
antigravity-hud media | img <subcommand>    Inspect/view/preview/pin/delete pre-send pasted & staged images, clipboard guard
antigravity-hud checkpoint | undo <subcmd>  List, diff, create, or restore Git Shadow Checkpoints (/undo)
antigravity-hud stash <subcommand>          Push, list, pop, or remove prompt draft + media bundles (/stash)
antigravity-hud config [list|show|get|set|reset|path]  Inspect or atomically update HUD configuration
antigravity-hud preset [zen|compact|standard|full|next|list]
antigravity-hud theme [name|next|list]
antigravity-hud action <agy-hud://...>      Dispatch an interactive HUD action URI (<2ms)
antigravity-hud install [--stack]           Wire statusLine & pure-Go PTY agy() shell wrapper
antigravity-hud uninstall [--restore]       Remove statusLine cleanly (or restore previous command)
antigravity-hud setup-links                 Generate optional tmux, WezTerm & OS agy-hud:// handlers
antigravity-hud doctor                      Run full CLI, settings, color, OSC 8, mux & git diagnostics
antigravity-hud hook <event>                Lifecycle hook handler configured in hooks.json
antigravity-hud bench [--runs 50]           Run in-process & subprocess render latency benchmarks
```

---

## License

[MIT License](LICENSE) — Copyright (c) 2026 redpeak5421. Built with 100% Pure Go Standard Library for the Antigravity CLI community.
