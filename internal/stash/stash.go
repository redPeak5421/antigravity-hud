package stash

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/media"
)

// ErrEmptyStashPush indicates neither prompt text nor staged media items were provided.
var ErrEmptyStashPush = errors.New("stash: cannot push empty text with zero media items")

// ErrStashNotFound indicates no stash entry matched the requested ID or index.
var ErrStashNotFound = errors.New("stash: entry not found")

var (
	osc52Mu     sync.Mutex
	osc52Writer io.Writer
)

// SetOSC52Writer configures an optional sink receiving OSC 52 clipboard escape sequences on Pop.
func SetOSC52Writer(w io.Writer) {
	osc52Mu.Lock()
	osc52Writer = w
	osc52Mu.Unlock()
}

// FormatOSC52 builds an ANSI OSC 52 clipboard copy sequence (`\x1b]52;c;<base64>\x07`),
// wrapping in DCS tmux passthrough when $TMUX is active.
func FormatOSC52(text string) string {
	b64 := base64.StdEncoding.EncodeToString([]byte(text))
	seq := "\x1b]52;c;" + b64 + "\x07"
	if os.Getenv("TMUX") != "" {
		return "\x1bPtmux;\x1b" + seq + "\x1b\\"
	}
	return seq
}

// List loads all stashed prompt+media bundles from StashesIndexPath() (newest first).
func List() ([]core.StashEntry, error) {
	idxPath := core.StashesIndexPath()
	raw, err := os.ReadFile(idxPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []core.StashEntry{}, nil
		}
		return nil, err
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return []core.StashEntry{}, nil
	}

	if trimmed[0] == '[' {
		var entries []core.StashEntry
		if err := json.Unmarshal(trimmed, &entries); err != nil {
			return nil, err
		}
		return entries, nil
	}

	var wrapper struct {
		Stashes []core.StashEntry `json:"stashes"`
		Items   []core.StashEntry `json:"items"`
	}
	if err := json.Unmarshal(trimmed, &wrapper); err != nil {
		return nil, err
	}
	if len(wrapper.Stashes) > 0 {
		return wrapper.Stashes, nil
	}
	if wrapper.Items != nil {
		return wrapper.Items, nil
	}
	return []core.StashEntry{}, nil
}

func saveList(entries []core.StashEntry) error {
	if entries == nil {
		entries = []core.StashEntry{}
	}
	return core.WriteJSONAtomic(core.StashesIndexPath(), entries)
}

// Push parks a prompt draft and optional staged media items into a durable vault entry
// under StashesDir(), persisting the index atomically to StashesIndexPath().
func Push(convID, projectDir, text string, staged []core.StagedMediaItem) (*core.StashEntry, error) {
	if strings.TrimSpace(text) == "" && len(staged) == 0 {
		return nil, ErrEmptyStashPush
	}

	id := newStashID()
	vaultDir := filepath.Join(core.StashesDir(), id, "media")
	var storedMedia []core.StagedMediaItem

	if len(staged) > 0 {
		if err := os.MkdirAll(vaultDir, 0o700); err != nil {
			return nil, err
		}
		for i, item := range staged {
			if item.Path == "" {
				continue
			}
			data, rerr := os.ReadFile(item.Path)
			if rerr != nil {
				continue
			}
			safeName := core.SanitizeID(filepath.Base(item.Name))
			if safeName == "" || safeName == "default" {
				safeName = filepath.Base(item.Path)
			}
			dstPath := filepath.Join(vaultDir, fmt.Sprintf("%02d-%s", i+1, safeName))
			if werr := core.WriteBytesAtomic(dstPath, data, 0o600); werr != nil {
				return nil, werr
			}
			cloned := item
			cloned.Index = len(storedMedia) + 1
			cloned.Path = dstPath
			cloned.URI = "file://" + dstPath
			cloned.Bytes = int64(len(data))
			if cloned.SHA256 == "" {
				cloned.SHA256 = media.SHA256Hex(data)
			}
			storedMedia = append(storedMedia, cloned)
		}
	}

	entry := core.StashEntry{
		ID:             id,
		Title:          deriveStashTitle(text, len(storedMedia)),
		ConversationID: strings.TrimSpace(convID),
		ProjectDir:     strings.TrimSpace(projectDir),
		CreatedAt:      time.Now().UTC(),
		Text:           text,
		MediaItems:     storedMedia,
	}

	existing, err := List()
	if err != nil {
		existing = []core.StashEntry{}
	}
	updated := make([]core.StashEntry, 0, len(existing)+1)
	updated = append(updated, entry)
	updated = append(updated, existing...)

	if err := saveList(updated); err != nil {
		return nil, err
	}
	return &entry, nil
}

// Pop restores stash `id` (supports exact ID, "", "latest", "#1", or "1"):
//  1. Re-stages all stashed media items into targetConvID (falling back to entry.ConversationID).
//  2. Copies entry.Text onto the OS clipboard and emits an OSC 52 sequence to any configured sink.
//  3. Removes the popped vault entry from StashesIndexPath() and StashesDir().
func Pop(id string, targetConvID string) (*core.StashEntry, error) {
	osc52Mu.Lock()
	sink := osc52Writer
	osc52Mu.Unlock()
	return PopWithOSC52(id, targetConvID, sink)
}

// PopWithOSC52 behaves identically to Pop while writing the OSC 52 sequence to oscOut when non-nil.
func PopWithOSC52(id string, targetConvID string, oscOut io.Writer) (*core.StashEntry, error) {
	entries, err := List()
	if err != nil {
		return nil, err
	}
	idx := findStashIndex(entries, id)
	if idx < 0 {
		return nil, fmt.Errorf("%w: %q", ErrStashNotFound, id)
	}

	entry := entries[idx]
	destConv := strings.TrimSpace(targetConvID)
	if destConv == "" {
		destConv = entry.ConversationID
	}
	if destConv == "" {
		destConv = "default"
	}

	// 1. Restore media items back into StagedMediaDir(destConv).
	restoredItems := make([]core.StagedMediaItem, 0, len(entry.MediaItems))
	for _, m := range entry.MediaItems {
		if m.Path == "" {
			continue
		}
		data, rerr := os.ReadFile(m.Path)
		if rerr != nil {
			continue
		}
		stagedItem, serr := media.StageBytes(destConv, m.Name, m.Mime, data, "stash")
		if serr != nil {
			continue
		}
		if m.Pinned && !stagedItem.Pinned {
			if pinnedItem, perr := media.TogglePin(destConv, stagedItem.ID); perr == nil {
				stagedItem = pinnedItem
			}
		}
		restoredItems = append(restoredItems, *stagedItem)
	}
	entry.MediaItems = restoredItems

	// 2. Copy prompt text to OS clipboard + OSC 52.
	if entry.Text != "" {
		_ = media.WriteClipboardText(entry.Text)
		seq := FormatOSC52(entry.Text)
		if oscOut != nil {
			_, _ = io.WriteString(oscOut, seq)
		} else if os.Getenv("AGY_HUD_OSC52_TTY") == "1" {
			if tty, terr := os.OpenFile("/dev/tty", os.O_WRONLY, 0); terr == nil {
				_, _ = io.WriteString(tty, seq)
				_ = tty.Close()
			}
		}
	}

	// 3. Remove from index and clean vault directory.
	remaining := append([]core.StashEntry(nil), entries[:idx]...)
	remaining = append(remaining, entries[idx+1:]...)
	if err := saveList(remaining); err != nil {
		return &entry, err
	}
	removeVaultDir(entry.ID)

	return &entry, nil
}

// Remove deletes stash `id` (exact ID or "#N"/"N" 1-based index) from the vault and index.
func Remove(id string) error {
	entries, err := List()
	if err != nil {
		return err
	}
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("%w: empty stash id", ErrStashNotFound)
	}
	idx := findStashIndex(entries, id)
	if idx < 0 {
		return fmt.Errorf("%w: %q", ErrStashNotFound, id)
	}

	targetID := entries[idx].ID
	remaining := append([]core.StashEntry(nil), entries[:idx]...)
	remaining = append(remaining, entries[idx+1:]...)
	if err := saveList(remaining); err != nil {
		return err
	}
	removeVaultDir(targetID)
	return nil
}

func findStashIndex(entries []core.StashEntry, query string) int {
	if len(entries) == 0 {
		return -1
	}
	q := strings.TrimSpace(query)
	if q == "" || strings.EqualFold(q, "latest") {
		return 0
	}
	for i := range entries {
		if entries[i].ID == q {
			return i
		}
	}
	numStr := strings.TrimPrefix(q, "#")
	if n, err := strconv.Atoi(numStr); err == nil && n >= 1 && n <= len(entries) {
		return n - 1
	}
	return -1
}

func newStashID() string {
	var rnd [3]byte
	_, _ = rand.Read(rnd[:])
	ts := strconv.FormatInt(time.Now().UTC().UnixMilli(), 36)
	return "st-" + ts + "-" + hex.EncodeToString(rnd[:])
}

func deriveStashTitle(text string, mediaCount int) string {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			if utf8.RuneCountInString(trimmed) > 72 {
				runes := []rune(trimmed)
				return string(runes[:71]) + "…"
			}
			return trimmed
		}
	}
	if mediaCount == 1 {
		return "Media attachment (1 item)"
	}
	return fmt.Sprintf("Media bundle (%d items)", mediaCount)
}

func removeVaultDir(id string) {
	cleanID := core.SanitizeID(id)
	if cleanID == "" || cleanID == "default" {
		return
	}
	stashesRoot := filepath.Clean(core.StashesDir())
	target := filepath.Clean(filepath.Join(stashesRoot, cleanID))
	rel, err := filepath.Rel(stashesRoot, target)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return
	}
	_ = os.RemoveAll(target)
}
