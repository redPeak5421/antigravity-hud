---
name: undo
description: >-
  Browse, diff, and restore turn-by-turn Git Shadow Checkpoints for workspace
  files. Use for /undo, listing turn snapshots, diffing changes since an
  earlier turn, or rolling back all or specific workspace files.
---

# Git Shadow Checkpoints (`/undo`)

Automatic per-turn workspace checkpoints captured via `git stash create` on `PreInvocation` (never mutates `HEAD`, `.git/index`, or `refs/stash`). Every `restore` saves a pre-restore safety snapshot first.

```sh
antigravity-hud checkpoint list                      # 1. list turns & file counts
antigravity-hud checkpoint diff <turn>               # 2. preview diff before restore
antigravity-hud checkpoint restore <turn> [paths...] # 3. restore tree or specific files
antigravity-hud checkpoint create "<label>"          # optional manual checkpoint
```
- Run `list` and `diff <turn>` first; confirm before discarding unrequested edits. Verify with `git status --short` (never `git reset --hard`) and note `Esc Esc -> r` in `agy` rewinds chat separately.
