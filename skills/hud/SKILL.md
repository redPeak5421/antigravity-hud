---
name: hud
description: >-
  Configure, install, update, diagnose, and control Antigravity HUD statusline,
  PTY wrap, dock, and dashboard. Use for /hud, zero-touch install, uninstall,
  hot-apply update, presets (zen, compact, standard, full), themes,
  secondary-menu language (en, zh-CN, zh-TW, ja, ko, ru, fr, de), widget
  toggles, wrap/dock/dashboard, or doctor diagnostics.
---

# Antigravity HUD (`/hud`)

Binary: auto-symlinked in `~/.local/bin` (or writable `$PATH` dir) and on `PATH` inside `agy` tool calls (plugin: `~/.gemini/config/plugins/antigravity-hud/bin/antigravity-hud`; git: `./bin/antigravity-hud`).

## Zero-Touch Install & Hot-Apply Update
```sh
agy plugin install https://github.com/redpeak5421/antigravity-hud
antigravity-hud update [--check|--main|--version vX.Y.Z|--force|--repo owner/repo] [--json]
antigravity-hud install [--stack] [--shell-hook=false] [--setup-links]
antigravity-hud uninstall [--delete-logs|--keep-logs|-y|--soft] [--restore] [--json]
antigravity-hud clean-uninstall [--delete-logs|--keep-logs|-y] [--json]
antigravity-hud doctor [--json]
```
- **Auto-install & Auto-update:** `mcp_config.json` (`antigravity-hud mcp`, 0 tools / 0 prompt tokens, non-blocking startup handshake + async hydration) runs automatically on `agy` startup (plus `SessionStart`/`render`), hydrating the native binary in place (`0 B` bloat) and running version-stamped `EnsureInstalled()` (wires `settings.json` `statusLine`, creates `config.json` with `osc8Links`/`osc8Actions` off, symlinks `$PATH`, installs dynamic `agy()` in `~/.zshrc`). OS link handlers are strictly opt-in via `setup-links`.
- **Clean / Pure Uninstall (`antigravity-hud uninstall` / `clean-uninstall` / `purge`):** Automatically removes the plugin bundle (`agy plugin uninstall` + `plugins/antigravity-hud`), `settings.json` `statusLine` (restoring any backed-up command by default), all shell hooks (and empty HUD-created PowerShell/fish profiles), PATH symlinks / Windows `.cmd` shims, OS `agy-hud://` handlers, configs, caches, session state, staged media, stashes, checkpoints, `brain/*/scratch/hud-staged`, and temp files. **Always asks the user to confirm whether to also delete plugin logs (`plugin_data/antigravity-hud/logs/`)** before deleting logs (when running via `/hud` in chat, explicitly ask the user first and then pass `--delete-logs` or `--keep-logs`). Pass `--soft` to only unwire hooks/`statusLine` and keep files on disk.
- **Hot-apply (zero restart, zero `source ~/.zshrc`):** `update`, `agy plugin install`, `config set`, `preset`, and `theme` apply live via background hydration (`AGY_HUD_BG_HYDRATE=1`), `SIGWINCH` (`NotifyActiveSessions`), `wrap` hot-delegation (`AGY_HUD_MODAL_CHILD=1`), and `dock` `syscall.Exec`.
- **Sandbox:** `install`/`uninstall` write `~/.gemini/antigravity-cli/settings.json`; `update` hits GitHub (`BypassSandbox: true`). `render`/`hook`/`doctor` are zero-network.

## Presets, Themes, Language & Config
- **Presets:** `compact`, `standard` (default, includes `[Ultra]`/`[Pro]` plan badge + green quota bar), `full`, `zen` (1-click cycles `compact→standard→full` only).
- **Themes (8):** `antigravity`, `grok-neon`, `catppuccin`, `tokyo-night`, `nord`, `gruvbox`, `zen-mono`, `light`.
- **Languages (`language`, drawers/Dashboard/viewer only):** `en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `ru`, `fr`, `de`.
- **Progress Bars & Quota Display:** 13 `display.barStyle` styles (`smooth`, `block`, `shaded`, `parallelogram`, `pill`, `pipe`, `segmented`, `diamond`, `dot`, `star`, `thin`, `braille`, `ascii`), `display.barWidth` (`0..40`), `display.barHeight` (`1..3` multi-row), `display.quotaDisplay` (`summary`, `bar`, `bar-only`, `bar-percent`, `percent`), `display.quotaBarWidth` (`1..40`), `display.quotaBarStyle`, `display.showPlanTier`.
- **Custom Emojis (`icons.*`, 33 keys) & Free `{variable}` Layouts (`lines`):** Override any emoji (`icons.context`/`brain`, `icons.quota`/`battery`, `icons.project`/`folder`, etc., or `"none"` to hide); set `lines` with `{model_name}`, `{project}`, `{git_branch}`, `{context_bar}`, `{plan}`, `{quota_bar}`, `{quota_gem}`, `{dashboard}`, etc. (`;;` separates rows via CLI; `""` resets). See `docs/CONFIGURATION.md`.
```sh
antigravity-hud preset [compact|standard|full|zen|next|list]
antigravity-hud theme [name|next|list]
antigravity-hud config [list|show|get <k>|set <k> <v>|reset|path]
antigravity-hud action "agy-hud://open-dir?path=/path/to/dir"
```

## Interactive UI
- `antigravity-hud wrap`: pure-Go PTY mouse wrapper (`Alt+h` 4-Tab Dashboard, `Alt+i` HD Image Viewer, `[🔍]`/`[×]` pre-send media, click `📁` folder pill to open Finder/Explorer/`xdg-open`, drag-select text to auto-copy to clipboard, double-click word copy).
- Direct: `antigravity-hud dashboard [--tab 1..4]`, `antigravity-hud media view`, `antigravity-hud dock`. Verify with `antigravity-hud doctor`.
