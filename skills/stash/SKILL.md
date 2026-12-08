---
name: stash
description: >-
  Park, list, pop, and delete work-in-progress prompt drafts together with
  staged media attachments in the Antigravity HUD vault. Use for /stash or
  saving/restoring/removing prompt drafts and staged images across sessions.
---

# Prompt Draft & Media Vault (`/stash`)

Park prompt drafts + staged media in `~/.gemini/config/plugin_data/antigravity-hud/stashes/stashes.json`.

```sh
antigravity-hud stash list                 # list saved stashes
antigravity-hud stash push "<draft text>"  # save prompt + unpinned staged media
antigravity-hud stash pop [id]             # copy prompt to clipboard & re-stage media
antigravity-hud stash rm <id>              # delete stash without restoring
```
- `/stash`: run `stash list`. `/stash <text>`: run `stash push "<text>"`. `/stash pop [id]` / `rm <id>`: execute and confirm.
