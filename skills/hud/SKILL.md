---
name: hud
description: >-
  Configure, install, update, diagnose, and control Antigravity HUD statusline,
  PTY wrap, dock, and dashboard. Use for /hud, install/uninstall/update,
  presets (zen, compact, standard, full), themes, secondary-menu language
  (en, zh-CN, zh-TW, ja, ko, ru, fr, de), widget toggles, wrap/dock/dashboard,
  or doctor diagnostics.
---

# Antigravity HUD (`/hud`)

Binary: `antigravity-hud` is on `PATH` inside `agy` tool calls; in shells use `~/.gemini/config/plugins/antigravity-hud/bin/antigravity-hud` (or `./bin/antigravity-hud` in a git checkout).

## Install, Update & Diagnostics
```sh
agy plugin install https://github.com/redpeak5421/antigravity-hud
antigravity-hud install [--shell-hook=false] [--stack] [--setup-links]
antigravity-hud uninstall [--restore]
antigravity-hud update [--check|--main|--version vX.Y.Z|--force|--repo owner/repo] [--json]
antigravity-hud doctor [--json]
```
- Sandbox note: `install` mutates `~/.gemini/antigravity-cli/settings.json` and `update` accesses GitHub (use `BypassSandbox: true`, or `/statusline ~/.gemini/config/plugins/antigravity-hud/bin/antigravity-hud render`). `render`/`hook`/`doctor` make zero network calls.

## Presets, Themes, Language & Config
- **Presets:** `compact`, `standard` (default), `full`, `zen` (1-click cycles `compact→standard→full` only).
- **Themes (8):** `antigravity`, `grok-neon`, `catppuccin`, `tokyo-night`, `nord`, `gruvbox`, `zen-mono`, `light`.
- **Languages (`language`, drawers/Dashboard/viewer only):** `en`, `zh-CN`, `zh-TW`, `ja`, `ko`, `ru`, `fr`, `de`.
```sh
antigravity-hud preset [compact|standard|full|zen|next|list]
antigravity-hud theme [name|next|list]
antigravity-hud config [list|show|get <k>|set <k> <v>|reset|path]
antigravity-hud action "agy-hud://preset/set/compact"
```

## Interactive UI
- `antigravity-hud wrap`: pure-Go PTY mouse wrapper (`Alt+h` 4-Tab Dashboard, `Alt+i` HD Image Viewer, `[🔍]`/`[×]` pre-send media).
- Direct: `antigravity-hud dashboard [--tab 1..4]`, `antigravity-hud media view`, `antigravity-hud dock`. Verify with `antigravity-hud doctor`.
