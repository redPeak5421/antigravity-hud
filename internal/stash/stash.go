package stash

import (
	"cmp"; "encoding/base64"; "encoding/json"; "fmt"; "io"; "os"; "path/filepath"; "slices"; "strconv"; "strings"; "sync/atomic"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/media"
)

var (
	ErrEmptyStashPush = fmt.Errorf("stash: cannot push empty text with zero media items"); ErrStashNotFound = fmt.Errorf("stash: entry not found")
	osc52Sink atomic.Pointer[io.Writer]; idSeq atomic.Uint64
)

func SetOSC52Writer(w io.Writer) { osc52Sink.Store(&w) }
func FormatOSC52(text string) string { s := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"; if os.Getenv("TMUX") != "" { return "\x1bPtmux;\x1b" + s + "\x1b\\" }; return s }
func List() ([]core.StashEntry, error) {
	var raw json.RawMessage; if err := core.ReadJSONSafe(core.StashesIndexPath(), &raw); os.IsNotExist(err) || err == io.EOF { return []core.StashEntry{}, nil } else if err != nil { return nil, err }
	var w struct{ Stashes, Items []core.StashEntry }; if raw[0] == '[' { err := json.Unmarshal(raw, &w.Items); return w.Items, err }
	err := json.Unmarshal(raw, &w); return append(append([]core.StashEntry{}, w.Stashes...), w.Items...), err
}
func Push(convID, projectDir, text string, staged []core.StagedMediaItem) (*core.StashEntry, error) {
	if strings.TrimSpace(text) == "" && len(staged) == 0 { return nil, ErrEmptyStashPush }
	now := time.Now().UTC(); id := fmt.Sprintf("st-%s-%06x", strconv.FormatInt(now.UnixMilli(), 36), (uint64(now.UnixNano())^idSeq.Add(1)*0x9e3779b9)&0xffffff); var stored []core.StagedMediaItem
	for i, it := range staged {
		if data, err := os.ReadFile(it.Path); err == nil {
			name := core.SanitizeID(filepath.Base(it.Name)); if name == "default" { name = filepath.Base(it.Path) }
			dst := filepath.Join(core.StashesDir(), id, "media", fmt.Sprintf("%02d-%s", i+1, name)); if err := core.WriteBytesAtomic(dst, data, 0o600); err != nil { return nil, err }
			it.Index, it.Path, it.URI, it.Bytes, it.SHA256 = len(stored)+1, dst, core.FileURI(dst), int64(len(data)), cmp.Or(it.SHA256, media.SHA256Hex(data)); stored = append(stored, it)
		}
	}
	title, _, _ := strings.Cut(strings.TrimLeft(text, " \t\r\n"), "\n")
	if title = strings.TrimSpace(title); len([]rune(title)) > 72 { title = string([]rune(title)[:71]) + "…" } else if title == "" { if len(stored) == 1 { title = "Media attachment (1 item)" } else { title = fmt.Sprintf("Media bundle (%d items)", len(stored)) } }
	e := core.StashEntry{ID: id, Title: title, ConversationID: strings.TrimSpace(convID), ProjectDir: strings.TrimSpace(projectDir), CreatedAt: now, Text: text, MediaItems: stored}
	prev, _ := List(); return &e, core.WriteJSONAtomic(core.StashesIndexPath(), append([]core.StashEntry{e}, prev...))
}
func Pop(id, targetConvID string) (*core.StashEntry, error) { if p := osc52Sink.Load(); p != nil { return PopWithOSC52(id, targetConvID, *p) }; return PopWithOSC52(id, targetConvID, nil) }
func PopWithOSC52(id, targetConvID string, oscOut io.Writer) (*core.StashEntry, error) {
	return takeEntry(id, true, func(e *core.StashEntry) {
		dest, restored := cmp.Or(strings.TrimSpace(targetConvID), e.ConversationID, "default"), make([]core.StagedMediaItem, 0, len(e.MediaItems))
		for _, m := range e.MediaItems { if data, err := os.ReadFile(m.Path); err == nil { if st, err := media.StageBytes(dest, m.Name, m.Mime, data, "stash"); err == nil { if m.Pinned && !st.Pinned { if p, err := media.TogglePin(dest, st.ID); err == nil { st = p } }; restored = append(restored, *st) } } }
		if e.MediaItems = restored; e.Text != "" { _ = media.WriteClipboardText(e.Text); if oscOut == nil && os.Getenv("AGY_HUD_OSC52_TTY") == "1" { if f, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0); err == nil { defer f.Close(); oscOut = f } }; if oscOut != nil { _, _ = io.WriteString(oscOut, FormatOSC52(e.Text)) } }
	})
}
func Remove(id string) error { _, err := takeEntry(id, false, nil); return err }
func takeEntry(id string, allowEmpty bool, onFound func(*core.StashEntry)) (*core.StashEntry, error) {
	entries, err := List(); if err != nil { return nil, err }; q := strings.TrimSpace(id); if !allowEmpty && q == "" { return nil, fmt.Errorf("%w: empty stash id", ErrStashNotFound) }
	idx := slices.IndexFunc(entries, func(e core.StashEntry) bool { return e.ID == q })
	if idx < 0 && len(entries) > 0 && (q == "" || strings.EqualFold(q, "latest")) { idx = 0 } else if n, e := strconv.Atoi(strings.TrimPrefix(q, "#")); idx < 0 && e == nil && n >= 1 && n <= len(entries) { idx = n - 1 }
	if idx < 0 { return nil, fmt.Errorf("%w: %q", ErrStashNotFound, id) }; e := entries[idx]; if onFound != nil { onFound(&e) }
	if err := core.WriteJSONAtomic(core.StashesIndexPath(), append(append([]core.StashEntry{}, entries[:idx]...), entries[idx+1:]...)); err != nil { return &e, err }
	if cid := core.SanitizeID(e.ID); cid != "default" { _ = os.RemoveAll(filepath.Join(core.StashesDir(), cid)) }; return &e, nil
}
