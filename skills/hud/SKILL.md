---
name: hud
description: >-
  Configure, install, update, diagnose, and control the Antigravity HUD
  statusline, pure-Go PTY wrap, companion dock, and interactive dashboard. Use
  when the user invokes /hud or asks to install, update/upgrade, or disable
  Antigravity HUD, switch presets (zen, compact, standard, full), change color
  themes or secondary-menu language (en, zh-CN, zh-TW, ja, ko, ru, fr, de),
  toggle HUD widgets, launch the mouse-interactive wrap/dock/dashboard, or run
  HUD diagnostics.
---

# Antigravity HUD (`/hud`)

Manage the `antigravity-hud` real-time statusline, pure-Go direct-child PTY `wrap`, visual presets, 8 pure-foreground TrueColor themes, 8-language secondary menus, per-widget toggles, 4-tab `dashboard`, optional `dock`, and environment diagnostics.

> For the complete 96-field bilingual configuration reference (all `git`, `display`, `thresholds`, `checkpoints`, `colors` keys, merge precedence, and JSON templates), see `docs/CONFIGURATION.md`.

## Resolving the `antigravity-hud` Binary

- **Inside `agy` agent tool calls:** `agy` automatically prepends `~/.gemini/config/plugins/antigravity-hud/bin/` to `PATH`, so bare `antigravity-hud` works directly.
- **In the user's interactive shell:** `agy plugin install` does **not** create global `PATH` shims; invoke `~/.gemini/config/plugins/antigravity-hud/bin/antigravity-hud` (or add that `bin/` directory to `PATH`, or install via `go install`). In a local git checkout workspace, invoke `./bin/antigravity-hud`.
- **Automatic cross-platform hydration (`darwin`/`linux`, `arm64`/`amd64`):** `bin/antigravity-hud` ships as a portable POSIX launcher. On first run in an installed plugin, it downloads the SHA-256-verified prebuilt archive from GitHub Releases (falling back automatically to local `CGO_ENABLED=0 go build` if offline and Go 1.27+ is available), caches it in `<DataDir>/bin/`, and atomically self-replaces `bin/antigravity-hud` in place for zero steady-state wrapper overhead.

## Common Workflows

### 1. Install, Enable, or Remove the Statusline & PTY `wrap`

Install directly from GitHub with zero manual `git clone` (optional `/tree/<tag-or-branch>` to pin a version; re-run to upgrade in place):

```sh
# Primary zero-clone install from GitHub
agy plugin install https://github.com/redpeak5421/antigravity-hud

# Developer / from-source alternatives:
# git clone https://github.com/redpeak5421/antigravity-hud.git && agy plugin install ./antigravity-hud
# go install github.com/redpeak5421/antigravity-hud/cmd/antigravity-hud@latest
```

Antigravity CLI plugins do not auto-mutate `~/.gemini/antigravity-cli/settings.json` on install, so `antigravity-hud install` (run as `~/.gemini/config/plugins/antigravity-hud/bin/antigravity-hud install` in an interactive shell) hydrates the native binary if needed, performs an atomic `0600` merge into `settings.json` (preserving 100% of existing settings and backing up any previous custom `statusLine`), and wires the pure-Go direct-child PTY `agy()` wrapper (zero `tmux`, zero OSC 8 popups, DEC 2026 zero-flicker frame coalescing, and automatic native trackpad/wheel scrollback yield):

```sh
# Wire antigravity-hud render into settings.json + pure-Go PTY agy() shell wrapper
antigravity-hud install

# Passive statusLine only (skip shell wrapper)
antigravity-hud install --shell-hook=false

# Stack below Antigravity's built-in statusline instead of replacing it
antigravity-hud install --stack

# Cleanly remove antigravity-hud (or pass --restore to restore previous statusLine)
antigravity-hud uninstall
antigravity-hud uninstall --restore
```

> **Note:** Inside a sandboxed `run_command` tool session, `~/.gemini/antigravity-cli/settings.json` may be write-protected by the sandbox. If `antigravity-hud install` hits `permission denied` inside the sandbox, either re-run with `BypassSandbox: true` or instruct the user to run `/statusline ~/.gemini/config/plugins/antigravity-hud/bin/antigravity-hud render` directly in their `agy` prompt.

### 2. Check for Updates or Upgrade Online (GitHub)

`antigravity-hud update` (aliases: `upgrade`, `self-update`) checks and installs updates directly from GitHub Releases or `main` (verifying SHA-256 digests against `checksums.txt` before extracting and atomically swapping the plugin directory and native binary with rollback on failure):

```sh
# Check latest release without installing (writes <CacheDir>/update-check.json)
antigravity-hud update --check
antigravity-hud update --check --json

# Upgrade to the latest verified GitHub Release (falls back to --main if no releases exist yet)
antigravity-hud update

# Pin a specific release version or track the main branch
antigravity-hud update --version v0.2.0
antigravity-hud update --main

# Force reinstall/downgrade or point at a fork/mirror
antigravity-hud update --force
antigravity-hud update --repo <owner/repo>
```

> **Note:** `render`, `hook`, and `doctor` never make network calls (`doctor` passively reads `<CacheDir>/update-check.json`). Inside a network-restricted sandbox, `antigravity-hud update` requires `BypassSandbox: true` to reach GitHub.

### 3. Switch Density Presets (`compact` | `standard` | `full` | `zen`)

- **`compact`**: Condensed single-line developer bar (model, project, git ahead/behind + diff stats, context %, quota, cost).
- **`standard`** *(default)*: Balanced 2-row signal-gated HUD (+ optional pre-send media row) with smooth sub-cell bars, compaction forecast, plan & model-group-aware multi-window quota (`5h` + `week`) + reset timer + pace, active tools, current-conversation subagents/swarm, pre-submission pasted/staged media pills (`[#1 ui.png 1440×900 🔍 ×]`), checkpoints, stashes, `[◈ Std ▾]`, and `[≡]`.
- **`full`**: 3-row complete telemetry HUD with full model/provider/effort badges, token breakdown (`In/Cache/Out`), quota bar + plan tier badge (`[Ultra]`/`[Pro]`), Braille velocity sparklines, session duration, sandbox/customization counts, and `[🎨]` theme switcher pill.
- **`zen`**: Ultra-minimal single-line bar (short model, 6-cell context meter, dirty git branch). Note: 1-clicking `[◈ Std ▾]` cycles **`compact` → `standard` → `full`** only (so users never accidentally enter `zen`); select `zen` explicitly via Theme drawer, Dashboard Tab 4 (`4: Global Settings`), or CLI.

Switch for the **active session immediately** or persist **globally**:

```sh
# Switch active session preset immediately
antigravity-hud action "agy-hud://preset/set/compact"
antigravity-hud action "agy-hud://preset/next"

# Persist default preset globally
antigravity-hud config set preset full
antigravity-hud preset full
```

### 4. Switch Color Themes & Secondary-Menu Language

**Built-in Pure-Foreground Themes** (zero UI background fill boxes; **bold + mouse hover underline** on all clickable pills, drawer buttons, and Dashboard controls; auto-downsampled `TrueColor` → `256-color` → `ANSI-16` → `NO_COLOR`):
- `antigravity` *(default dark palette)*
- `grok-neon` *(high-contrast cyber neon)*
- `catppuccin` *(Catppuccin Mocha pastel)*
- `tokyo-night` *(Tokyo Night storm blue/purple)*
- `nord` *(Arctic Nord frost)*
- `gruvbox` *(Warm retro Gruvbox dark)*
- `zen-mono` *(Distraction-free monochrome)*
- `light` *(High-legibility daylight terminal palette)*

**Secondary-Menu Localization (`language`)**:
- Supported codes: `en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `ru`, `fr`, `de` (also accepts common aliases like `zh`, `cn`, `tw`, `hk`, `jp`, `kr`).
- **Scope:** Applies **only to secondary menus** (the 8 inline inspector drawers, the 4-Tab Dashboard `1: Current Agents` … `4: Global Settings`, and the Dedicated HD TUI Image Preview Sub-Window). The primary inline TUI HUD bar always remains in its compact English/symbol layout.

```sh
# Persist theme or switch live
antigravity-hud config set theme catppuccin
antigravity-hud action "agy-hud://theme/next"

# Set secondary-menu language (alias: lang)
antigravity-hud config set language zh-CN
antigravity-hud config get language
```

### 5. Toggle Individual Widgets & Layout Options

Configuration deep-merges partial JSON across 4 layers (unspecified booleans preserved; invalid values fall back safely):
1. Built-in `core.DefaultConfig()`
2. User config: `~/.gemini/config/plugin_data/antigravity-hud/config.json` → `~/.gemini/antigravity-cli/hud/config.json`
3. Project override: `<workspace>/.agents/antigravity-hud.json` → `<workspace>/.antigravity-hud.json`
4. Explicit `$AGY_HUD_CONFIG` + env vars (`AGY_HUD_PRESET`, `AGY_HUD_THEME`, `AGY_HUD_LANG` / `AGY_HUD_LANGUAGE`, `NO_COLOR`, `AGY_HUD_WIDTH`)

Use `antigravity-hud config` to inspect or update any of the 96 keys atomically (full reference in `docs/CONFIGURATION.md`):

```sh
antigravity-hud config list
antigravity-hud config show
antigravity-hud config get display.barStyle
antigravity-hud config set iconMode nerdfont            # unicode | nerdfont | ascii
antigravity-hud config set display.barStyle braille     # smooth | block | dot | braille | ascii
antigravity-hud config set lineWrap hybrid              # fold | shed | hybrid
antigravity-hud config set preferredEditor cursor       # auto | cursor | vscode | zed | idea | file
antigravity-hud config set display.showTokenBreakdown true
antigravity-hud config set display.showClipboard true   # opt-in (default false)
antigravity-hud config set git.showStash true
antigravity-hud config reset
```

### 6. Mouse Interaction, Hover Underline & Dashboard Shortcuts

- **Pure-Go PTY `wrap`** (`antigravity-hud wrap` or the `agy()` shell wrapper): Hover any clickable pill or drawer button to see the **mouse hover underline**; bare single-click pills to toggle inline drawers, cycle `[◈ Std ▾]`, click `[≡]` to open the 4-Tab Dashboard, or click `[🔍]`/`[×]` on **pre-submission** pasted (`Cmd+V`/`Ctrl+V`/`Alt+V`/drag) and staged image pills (`[#1 ui.png 1440×900 🔍 ×]`) before pressing `Enter` (remaining pre-send images auto-submit natively with your prompt on `Enter` and unpinned items clear once sent; already-submitted history images are not offered for deletion).
- **Current-Session Scoping vs. Global View:** The inline HUD, `Agents` drawer, and **Dashboard Tab 1 (`1: Current Agents`)** are strictly scoped to the **current conversation's** subagents and `/swarm` roster; global multi-session & global running agent info across all workspaces lives in **Tab 4 (`4: Global Settings`)**.
- **Keyboard Shortcuts inside `wrap`**:
  - **`Alt+h`**: Open / toggle the fullscreen 4-Tab Dashboard (**1: Current Agents**, **2: Context & Quota**, **3: Git, Media & Stash**, **4: Global Settings**).
  - **`Alt+i`**: Open the **Dedicated HD TUI Image Preview Sub-Window** (Kitty Graphics Protocol lossless native PNG / iTerm2 OSC 1337 / 24-bit `▀` fallback with `100%–400%` zoom, pan, filmstrip, pin, and pre-send `[×]` delete).
  - Inside Dashboard: `1`–`4` / `Tab` switch tabs, `p` cycles presets, `t` cycles themes, `g` cycles the 8 secondary-menu languages, `q` / `Esc` closes.
- **Standalone / Multiplexer Commands**:

```sh
# Launch agy under pure-Go PTY supervisor (zero tmux)
antigravity-hud wrap

# Open the Dedicated HD TUI Image Preview Sub-Window directly
antigravity-hud media view

# Open the 4-Tab Interactive Command Center directly (or Tab 3 Media & Git)
antigravity-hud dashboard
antigravity-hud dashboard --tab 3

# Optional: spawn the 2-row bottom companion dock in tmux / WezTerm / Kitty
antigravity-hud dock
```

### 7. Run Diagnostics (`doctor`)

Verify `agy` CLI version, `settings.json` wiring, plugin bundle health, `DataDir` permissions, terminal color tier, OSC 8 capability, multiplexer readiness, and `git` availability:

```sh
antigravity-hud doctor
```

## Verification

After applying any configuration or installation change, run `antigravity-hud doctor` (or pipe a sample JSON into `antigravity-hud render` with `AGY_HUD_WIDTH=120`) to confirm clean exit `0` and expected visual output.
