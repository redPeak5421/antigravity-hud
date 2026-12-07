---
name: img
description: >-
  Inspect, preview in the Dedicated HD TUI Image Preview Sub-Window, zoom, pan,
  pin, compress, stage, and selectively delete pre-submission pasted
  (Cmd+V/Ctrl+V/Alt+V/drag) and staged images or clipboard media before pressing
  Enter without disturbing typed prompt drafts. Use when the user invokes /img
  or asks to view pre-send images (Kitty Graphics / iTerm2 OSC 1337 / 24-bit
  half-block), check clipboard images, downscale large Retina screenshots, stage
  recent screenshots, remove specific pre-send attachments ([x]), or preview
  thumbnails in the terminal.
---

# Smart Pre-Send Image & Attachment Manager (`/img`)

Manage **pre-submission pasted (`Cmd+V`/`Ctrl+V`/`Alt+V`/drag) and staged images (`[×]` selective removal)**, the **Dedicated HD TUI Image Preview Sub-Window** (`Kitty Graphics Protocol` lossless native PNG / `iTerm2 OSC 1337` / `24-bit ▀` half-block fallback), optional pre-paste clipboard optimization, and recent screenshot staging using `antigravity-hud media`.

## Why `/img` Exists

In terminal coding workflows, verifying which images you pasted or staged before pressing `Enter` shouldn't require leaving the terminal, accidental multi-megabyte Retina clipboard pastes silently consume thousands of multimodal tokens, and removing one mistyped screenshot shouldn't force you to clear your typed prompt draft. `/img` gives you Retina-grade in-terminal image viewing (`100%–400%` zoom, 2D pan, filmstrip, pin) and surgical pre-submission deletion; when you press `Enter`, all remaining pre-send images are automatically submitted natively with your prompt and unpinned items are cleared from the tray once sent. Already-submitted conversation history images are not offered for deletion in the HUD, Media drawer, image viewer, or Dashboard Tab 3.

## Dedicated HD TUI Image Preview Sub-Window (`Alt+i` / `[🔍]` / `media view`)

Inside `antigravity-hud wrap` (or any terminal via `antigravity-hud media view`), pre-submission staged pills display a single crisp `🔍` preview button (`[#1 ui.png 1440×900 🔍 ×]`). Clicking **`[🔍]`** (or the pill), pressing **`Alt+i`**, or running `antigravity-hud media view` launches the floating **Dedicated HD TUI Image Preview Sub-Window**:

- **Retina Multi-Protocol Rendering:** Automatically selects **Kitty Graphics Protocol** (with lossless native PNG pass-through at 100% fit zoom) or **iTerm2 OSC 1337** for native pixel clarity, and falls back seamlessly to **24-bit TrueColor half-blocks (`▀`)** on every terminal and inside `tmux`. Press **`m`** or click **`[✦ HD]` / `[▀ 24b]`** to toggle live.
- **Mouse Controls (with hover underline):**
  - Click **`[🔍]`** or any staged pill (`[#1 ui.png 1440×900 🔍 ×]`) in the HUD or `Pre-Send Media` drawer to open the HD Image Preview Sub-Window directly on that image.
  - Inside the Sub-Window: **`[◀ Prev]`**, **`[Next ▶]`**, **`[+]`**, **`[-]`**, **`[Fit]`**, pan arrows when zoomed, **`[📌 Pin]`**, **`[🗑 Delete ×]`**, clickable filmstrip pills (`[▶ #1 name (W×H)]`), **`[✕ Close Esc]`**, or click outside the floating sub-window border to close.
  - Click **`[×]`** on any HUD pill or drawer row to selectively delete that single pre-submission image before pressing `Enter` without touching your typed prompt.
- **Keyboard Controls inside the HD Image Preview Sub-Window:**
  - **`+` / `=` · `-` / `_` · `0` / `f`** — Zoom `100% → 150% → 200% → 300% → 400%` or reset to `100%` Fit.
  - **`←`/`→`/`↑`/`↓` · `h`/`j`/`k`/`l` · `w`/`a`/`s`/`d` · Wheel** — Pan 2D viewport when zoomed (`>100%`); switch previous/next image when at `100%` Fit.
  - **`1`–`9` · `[` / `]` · `Tab` / `Shift+Tab`** — Jump directly to filmstrip item `#1..#9` or step through staged images.
  - **`m`** — Toggle **`[✦ HD]`** (Kitty/iTerm2) ↔ **`[▀ 24b]`** (half-block) mode.
  - **`p`** — Toggle pin (`📌`) so the image remains staged across multiple turns.
  - **`x` / `d` *(unzoomed)* / `Delete` / `Backspace`** — Delete the currently selected pre-submission image immediately.
  - **`Esc` / `q` / `Enter`** — Close the preview sub-window and return cleanly to your `agy` prompt.
- **Automatic Native Submit on `Enter`:** Pressing `Enter` in `antigravity-hud wrap` automatically delivers all remaining pre-send images natively with your prompt and clears unpinned items from the tray once sent.

*(You can also open **Dashboard Tab 3** via `Alt+h` → `3` or `antigravity-hud dashboard --tab 3` to manage staged media alongside git diff, checkpoints, and stashes.)*

## Core CLI Commands & Procedures

### 1. View, List, Preview, Pin, or Selectively Remove (`[×]`) Pre-Send Pasted & Staged Images

Pre-submission pasted and staged tray items (`[#1 ui.png 1440×900 🔍 ×]`) can be inspected, viewed in HD, pinned, or removed individually **before pressing `Enter` without touching your typed prompt text**:

```sh
# Open the Dedicated HD TUI Image Preview Sub-Window (Kitty / iTerm2 / 24-bit ▀)
antigravity-hud media view
antigravity-hud media view 1
antigravity-hud media view --item clipboard --protocol auto

# Open Dashboard Tab 3 on an interactive TTY (or print media status non-interactively)
antigravity-hud media
antigravity-hud media status

# List all pre-send pasted & staged attachments for the current conversation
antigravity-hud media list

# Print a one-shot inline color preview right in the terminal (Kitty, iTerm2 OSC 1337, or 24-bit ▀)
antigravity-hud media preview 1

# Selectively remove ONLY pre-send attachment #1 (leaves #2..#N and prompt draft untouched!)
antigravity-hud media rm 1

# Toggle pin on attachment #1 so it stays staged across multiple turns
antigravity-hud media pin 1

# Clear all unpinned pre-send attachments
antigravity-hud media clear
```

### 2. Inspect Brain Media Disk Artifacts (Read-Only CLI Audit)

Already-submitted conversation history images are intentionally excluded from the HUD, `Pre-Send Media` drawer, HD Image Preview Sub-Window, and Dashboard Tab 3 deletion controls. If you need a manual CLI inventory of local brain media files on disk:

```sh
# Read-only CLI listing of brain media artifacts for the current session
antigravity-hud media session
```

### 3. Inspect, Compress, or Clear Clipboard Image (`Clipboard Guard`)

Before pasting (`Cmd+V` / `Ctrl+V` / `Alt+V`) into Antigravity CLI, inspect dimensions, byte size, and estimated token cost—or shrink Retina screenshots by 70–85% in-place. *(Note: Inline HUD clipboard polling is opt-in via `antigravity-hud config set display.showClipboard true`, default `false`.)*

```sh
# Inspect current OS clipboard image dimensions, MIME type, size, and estimated tokens
antigravity-hud media clipboard

# Preview current clipboard image inside the Dedicated HD TUI Image Preview Sub-Window
antigravity-hud media view clipboard

# Downscale/compress clipboard image in-place (default max edge: 1280px)
antigravity-hud media optimize --max-edge 1280

# Clear image data from the OS clipboard while preserving any plain text on the clipboard!
antigravity-hud media clear-clipboard
```

### 4. Detect & Stage Recent Screenshots

Automatically locate fresh screenshots (`<= 90s` in `~/Desktop`, macOS `screencapture` folder, or `~/Pictures/Screenshots`) or stage specific image files into the current conversation's staging tray *(inline HUD auto-detector is opt-in via `display.showRecentScreenshots: true`, default `false`)*:

```sh
# List recent un-staged screenshots
antigravity-hud media screenshots

# Stage the latest screenshot or an explicit file path (SHA-256 deduplicated)
antigravity-hud media stage <path-to-image>

# Stage current clipboard image directly into the HUD tray
antigravity-hud media stage-clipboard
```

## Interpreting User Requests

- **`/img` (no arguments)**: Run `antigravity-hud media status` and `antigravity-hud media list` to summarize pre-submission pasted & staged images, clipboard image status, and recent screenshots, and remind the user they can press **`Alt+i`**, click **`[🔍]`**, or run `antigravity-hud media view` to open the Dedicated HD TUI Image Preview Sub-Window.
- **`/img view [n]`**: Run `antigravity-hud media view [n]` (or remind the user to press `Alt+i` / click `[🔍]` in `wrap`) to launch the Dedicated HD TUI Image Preview Sub-Window.
- **`/img rm <n>` / "delete image 2"**: Run `antigravity-hud media rm <n>` to remove that pre-submission attachment and confirm which item was removed and which remain (note that already-submitted conversation history images are not deleted via the pre-send tray).
- **`/img compress` / `/img optimize`**: Run `antigravity-hud media optimize` and report before/after dimensions, bytes saved, and token savings.
- **`/img clear`**: Ask whether the user wants to clear the **pre-send staged tray** (`antigravity-hud media clear`), the **clipboard image** (`antigravity-hud media clear-clipboard`), or both—unless clear from context.
- **`/img preview <n>`**: Run `antigravity-hud media preview <n>` to render a one-shot inline terminal preview, or suggest `Alt+i` / `antigravity-hud media view <n>` for the interactive HD sub-window with zoom (`100%–400%`), pan, filmstrip, and pin controls.
