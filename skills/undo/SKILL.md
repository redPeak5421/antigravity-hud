---
name: undo
description: >-
  Browse, diff, and restore turn-by-turn Git Shadow Checkpoints for workspace
  files. Use when the user invokes /undo or asks to list turn snapshots, inspect
  what files changed since an earlier turn, or roll back workspace files (all
  files or specific paths) to a previous conversation turn.
---

# Git Shadow Checkpoints (`/undo`)

Browse, diff, and restore zero-overhead Git Shadow Checkpoints created automatically on each conversation turn by `antigravity-hud`.

## How Shadow Checkpoints Complement Native `agy` Rewind

Antigravity CLI's native `Esc Esc -> r` rewinds **chat conversation history**, leaving workspace file edits intact. `antigravity-hud` bridges this gap with **Git Shadow Checkpoints**:
- On every `PreInvocation` turn start, `antigravity-hud` captures an off-branch commit object via `git stash create` in `< 10 ms`—**never mutating `HEAD`, `.git/index`, or `refs/stash`**—and backs up untracked files (`<= 1 MiB` by default) under `~/.gemini/config/plugin_data/antigravity-hud/checkpoints/<conversation-id>/`.
- Before applying any `/undo` restore, `antigravity-hud` automatically takes a **pre-restore safety checkpoint** so an undo itself is 100% reversible!

## Step-by-Step Workflow

### 1. List Available Turn Checkpoints

Always start by listing checkpoints for the current conversation so the user can see turn numbers, timestamps, prompt previews, and modified file counts:

```sh
antigravity-hud checkpoint list
```

### 2. Preview the Diff Before Restoring

Before overwriting workspace files, inspect the exact diff between the current working tree and the target checkpoint `<turn>` (or `<commit-sha>`):

```sh
antigravity-hud checkpoint diff <turn>
```

Summarize which tracked and untracked files will be reverted or restored. If the user has uncommitted manual edits they did not explicitly ask to discard, confirm before running `restore`.

### 3. Restore Full Workspace or Specific Files

Restore either the entire working tree to `<turn>` or only specific file paths:

```sh
# Restore the full workspace tree back to turn <N>
antigravity-hud checkpoint restore <turn>

# Restore ONLY specific files back to turn <N>, leaving all other files untouched
antigravity-hud checkpoint restore <turn> internal/foo/bar.go README.md
```

### 4. Create a Manual Named Checkpoint (Optional)

Before risky refactors or multi-file experiments, create an explicit checkpoint on demand:

```sh
antigravity-hud checkpoint create "Before refactoring auth middleware"
```

## Verification

After running `antigravity-hud checkpoint restore`, run `git status --short` (never `git reset --hard` or `git checkout`) to confirm the expected workspace state and remind the user that they can also press `Esc Esc -> r` in `agy` if they wish to rewind chat messages to match.
