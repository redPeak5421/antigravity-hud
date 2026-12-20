---
name: img
description: >-
  Inspect, view in the HD Image Viewer (Kitty/iTerm2/Sixel/Windows native HiDPI 1:1/24-bit half-block),
  zoom, pan, pin, optimize, stage, and selectively delete pre-send pasted or
  staged images ([x]) and clipboard media before Enter without disturbing
  prompt drafts. Use for /img or image/clipboard/screenshot requests.
---

# Smart Pre-Send Image Manager (`/img`)

Manage pre-submission pasted (`Cmd+V`/`Ctrl+V`/`Alt+V`/drag) and staged images via `antigravity-hud media`. Pressing `Enter` in `wrap` submits remaining images natively and clears unpinned items; already-submitted history images are not offered for deletion.

## HD Image Viewer (`Alt+i` / `[🔍]` / `media view`)
- Protocols: Kitty Graphics → iTerm2 OSC 1337 → Sixel → Windows native HiDPI 1:1 HD window → 24-bit `▀` (`m` toggles).
- Keys: `+`/`-`/`0` zoom (`100%–400%`/Fit); arrows/`hjkl`/`wasd`/wheel pan or prev/next; `1`–`9`/`Tab` filmstrip; `p` pin; `x`/`Del` delete; `Esc`/`q` close.

## CLI Commands
```sh
antigravity-hud media [status|list]
antigravity-hud media view [n|clipboard] [--protocol auto|kitty|iterm2|sixel|window|halfblock] [--gui]
antigravity-hud media preview [n|clipboard]
antigravity-hud media stage [<path>|latest|clipboard] # or stage-clipboard
antigravity-hud media rm <id|#n> | pin <id|#n> | clear
antigravity-hud media clipboard | clear-clipboard
antigravity-hud media optimize [--max-edge 1280] [file]
antigravity-hud media screenshots [--within 90s] | session
```
- `/img`: run `media status` + `media list`, mention `Alt+i` / `media view`.
- `/img clear`: clarify staged tray (`media clear`) vs clipboard (`media clear-clipboard`) if ambiguous.
