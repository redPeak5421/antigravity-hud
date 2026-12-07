---
name: stash
description: >-
  Park, list, pop, and delete work-in-progress prompt drafts together with
  staged media attachments in the Antigravity HUD vault. Use when the user
  invokes /stash or asks to save a prompt draft and attached images for later,
  list saved prompt stashes across sessions, restore a stashed draft back to
  the clipboard and staging tray, or remove old stashes.
---

# Prompt Draft & Media Vault (`/stash`)

Park work-in-progress prompt drafts together with all currently staged media attachments (`📎 Staged`) so you can handle urgent side questions or switch conversations without losing context, then pop everything right back when ready.

## Core Commands & Procedures

### 1. List Saved Stashes (`/stash` or `/stash list`)

Show all parked prompt + media bundles stored in `~/.gemini/config/plugin_data/antigravity-hud/stashes/stashes.json`:

```sh
antigravity-hud stash list
```

Each entry displays its `ID`, creation timestamp, source project directory, text preview, and count of bundled media attachments.

### 2. Push a Draft + Staged Media (`/stash push`)

Save a prompt text draft along with any unpinned attachments currently in the conversation's HUD staging tray:

```sh
# Push an explicit draft string + current staged attachments
antigravity-hud stash push "Refactor the streaming parser after fixing the flaky CI test"
```

### 3. Pop a Stash Back to Active Session (`/stash pop`)

Restore a stashed entry by `ID` (or latest if omitted):
- Copies the saved prompt draft straight to your OS clipboard (`pbcopy` / `wl-copy` / `xclip` + terminal `OSC 52`) ready to `Cmd+V` / `Ctrl+V` into the `agy` composer.
- Restores all bundled media attachments back into the current conversation's HUD staging tray (`📎 Staged`).

```sh
antigravity-hud stash pop <id>
```

### 4. Delete a Stash Without Restoring (`/stash rm`)

Remove a specific stash entry cleanly:

```sh
antigravity-hud stash rm <id>
```

## Interpreting User Requests

- **`/stash` (no arguments)**: Run `antigravity-hud stash list` and display existing stashes clearly (or explain `/stash push "<text>"` if the vault is currently empty).
- **`/stash <draft text>` or `/stash push <draft text>`**: Run `antigravity-hud stash push "<draft text>"` and confirm the assigned stash ID and bundled media count.
- **`/stash pop [id]`**: Run `antigravity-hud stash pop [id]` and let the user know the prompt text is now on their clipboard and any bundled images have been re-staged in the HUD tray.
- **`/stash rm <id>` / `/stash drop <id>`**: Run `antigravity-hud stash rm <id>` and confirm deletion.
