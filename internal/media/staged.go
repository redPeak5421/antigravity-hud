package media

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

// ErrStagedItemNotFound indicates that no staged attachment matched the given ID or #index.
var ErrStagedItemNotFound = errors.New("media: staged item not found")

const submittedMediaArchiveTTL = 10 * time.Minute

// ListStaged loads all currently staged attachments for convID from StagedManifestPath(convID).
func ListStaged(convID string) ([]core.StagedMediaItem, error) {
	manifestPath := core.StagedManifestPath(convID)
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []core.StagedMediaItem{}, nil
		}
		return nil, err
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return []core.StagedMediaItem{}, nil
	}

	// Support both canonical JSON array `[]StagedMediaItem` and wrapper `{"items":[...]}`.
	if trimmed[0] == '[' {
		var items []core.StagedMediaItem
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, err
		}
		reindexStaged(items)
		return items, nil
	}

	var wrapper struct {
		Items []core.StagedMediaItem `json:"items"`
	}
	if err := json.Unmarshal(trimmed, &wrapper); err != nil {
		return nil, err
	}
	reindexStaged(wrapper.Items)
	return wrapper.Items, nil
}

func saveStaged(convID string, items []core.StagedMediaItem) error {
	reindexStaged(items)
	if items == nil {
		items = []core.StagedMediaItem{}
	}
	return core.WriteJSONAtomic(core.StagedManifestPath(convID), items)
}

func reindexStaged(items []core.StagedMediaItem) {
	for i := range items {
		items[i].Index = i + 1
	}
}

// StageFile copies path into the HUD staging tray for convID with SHA-256 deduplication.
func StageFile(convID, path, source string) (*core.StagedMediaItem, error) {
	cleanPath := filepath.Clean(core.ExpandHome(path))
	data, err := os.ReadFile(cleanPath)
	if err != nil {
		return nil, err
	}
	if source == "" {
		source = "file"
	}
	mime := DetectMediaMime(cleanPath, data)
	return StageBytes(convID, filepath.Base(cleanPath), mime, data, source)
}

// StageBytes writes raw attachment bytes into StagedMediaDir(convID) and registers it in
// StagedManifestPath(convID). Identical SHA-256 attachments are automatically deduplicated.
func StageBytes(convID, name, mime string, data []byte, source string) (*core.StagedMediaItem, error) {
	if len(data) == 0 {
		return nil, errors.New("media: cannot stage empty payload")
	}
	if strings.TrimSpace(source) == "" {
		source = "file"
	}

	items, err := ListStaged(convID)
	if err != nil {
		items = []core.StagedMediaItem{}
	}

	sum := SHA256Hex(data)
	for i := range items {
		if items[i].SHA256 == sum {
			if _, serr := os.Stat(items[i].Path); serr == nil {
				existing := items[i]
				return &existing, nil
			}
		}
	}

	var width, height, estTok int
	if hdr, herr := InspectImageBytes(data); herr == nil {
		mime = hdr.Mime
		width = hdr.Width
		height = hdr.Height
		estTok = hdr.EstTokens
	} else if strings.TrimSpace(mime) == "" {
		mime = DetectMediaMime(name, data)
	}

	cleanName := sanitizeAttachmentFilename(name, mime)
	id := "img-" + shortHash(sum)
	stageDir := core.StagedMediaDir(convID)
	if err := os.MkdirAll(stageDir, 0o700); err != nil {
		return nil, err
	}

	storedFilename := fmt.Sprintf("%s-%s", shortHash(sum), cleanName)
	storedPath := filepath.Join(stageDir, storedFilename)
	if err := core.WriteBytesAtomic(storedPath, data, 0o600); err != nil {
		return nil, err
	}

	item := core.StagedMediaItem{
		ID:        id,
		Index:     len(items) + 1,
		Name:      cleanName,
		Path:      storedPath,
		URI:       "file://" + storedPath,
		Mime:      mime,
		Width:     width,
		Height:    height,
		Bytes:     int64(len(data)),
		EstTokens: estTok,
		SHA256:    sum,
		Source:    source,
		Pinned:    false,
		CreatedAt: time.Now().UTC(),
	}

	items = append(items, item)
	if err := saveStaged(convID, items); err != nil {
		return nil, err
	}
	out := items[len(items)-1]
	return &out, nil
}

// StageClipboard reads the current OS clipboard image and stages it into StagedMediaDir(convID).
func StageClipboard(convID string) (*core.StagedMediaItem, error) {
	data, name, mime, err := ReadClipboardImageWithMeta()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" {
		name = "clipboard" + extForMime(mime)
	}
	return StageBytes(convID, name, mime, data, "clipboard")
}

// StageClipboardMatchingBasename stages the clipboard's Finder public.file-url image ONLY when
// pastedText is a bare filename matching filepath.Base(clip.Path) (case-insensitive) and the
// clipboard currently holds a verified raster image with Source == "file-url".
func StageClipboardMatchingBasename(convID, pastedText string) (*core.StagedMediaItem, error) {
	trimmed := strings.TrimSpace(pastedText)
	if trimmed == "" || strings.ContainsAny(trimmed, "/\\\n\r") {
		return nil, ErrNoClipboardImage
	}
	clip, err := ProbeClipboard(true)
	if err != nil || clip == nil || !clip.HasImage || clip.Source != "file-url" || strings.TrimSpace(clip.Path) == "" {
		return nil, ErrNoClipboardImage
	}
	if !strings.EqualFold(filepath.Base(clip.Path), trimmed) {
		return nil, ErrNoClipboardImage
	}
	return StageFile(convID, clip.Path, "pasted")
}

// RemoveStaged deletes a single staged attachment matching idOrIndex (supports "#1", "1",
// item ID like "img-deadbeef", or filename), leaving all other staged items & prompt drafts intact.
func RemoveStaged(convID, idOrIndex string) error {
	items, err := ListStaged(convID)
	if err != nil {
		return err
	}
	idx := findStagedMatchIndex(items, idOrIndex)
	if idx < 0 {
		return fmt.Errorf("%w: %q", ErrStagedItemNotFound, idOrIndex)
	}

	removed := items[idx]
	safeRemoveInsideDir(removed.Path, core.StagedMediaDir(convID))

	remaining := append([]core.StagedMediaItem(nil), items[:idx]...)
	remaining = append(remaining, items[idx+1:]...)
	return saveStaged(convID, remaining)
}

// ClearStaged removes all unpinned staged attachments for convID while preserving Pinned items.
func ClearStaged(convID string) error {
	items, err := ListStaged(convID)
	if err != nil {
		return err
	}
	stageDir := core.StagedMediaDir(convID)
	kept := make([]core.StagedMediaItem, 0, len(items))
	for _, it := range items {
		if it.Pinned {
			kept = append(kept, it)
			continue
		}
		safeRemoveInsideDir(it.Path, stageDir)
	}
	return saveStaged(convID, kept)
}

// TogglePin flips the Pinned flag on a staged attachment (matched by "#1", "1", or ID).
func TogglePin(convID, idOrIndex string) (*core.StagedMediaItem, error) {
	items, err := ListStaged(convID)
	if err != nil {
		return nil, err
	}
	idx := findStagedMatchIndex(items, idOrIndex)
	if idx < 0 {
		return nil, fmt.Errorf("%w: %q", ErrStagedItemNotFound, idOrIndex)
	}
	items[idx].Pinned = !items[idx].Pinned
	if err := saveStaged(convID, items); err != nil {
		return nil, err
	}
	updated := items[idx]
	return &updated, nil
}

type stagedEntryWithSource struct {
	item        core.StagedMediaItem
	sourceDir   string
	fromPending bool
}

func collectStagedWithPending(convID, explicitWrapID string) (entries []stagedEntryWithSource, pendingID string, hadPending bool, err error) {
	items, err := ListStaged(convID)
	if err != nil {
		return nil, "", false, err
	}
	convStageDir := core.StagedMediaDir(convID)
	seenSHA := make(map[string]struct{}, len(items))
	entries = make([]stagedEntryWithSource, 0, len(items))
	for _, it := range items {
		if it.SHA256 != "" {
			seenSHA[it.SHA256] = struct{}{}
		}
		entries = append(entries, stagedEntryWithSource{
			item:        it,
			sourceDir:   convStageDir,
			fromPending: false,
		})
	}

	if !core.IsEphemeralSessionID(convID) {
		wrapID := strings.TrimSpace(explicitWrapID)
		if wrapID == "" {
			wrapID = strings.TrimSpace(os.Getenv("AGY_HUD_WRAP_ID"))
		}
		if wrapID != "" {
			pendingID = "pending-" + core.SanitizeID(wrapID)
			pendingItems, perr := ListStaged(pendingID)
			if perr == nil && len(pendingItems) > 0 {
				hadPending = true
				pendingStageDir := core.StagedMediaDir(pendingID)
				for _, it := range pendingItems {
					if it.SHA256 != "" {
						if _, dup := seenSHA[it.SHA256]; dup {
							if !it.Pinned {
								safeRemoveInsideDir(it.Path, pendingStageDir)
							}
							continue
						}
						seenSHA[it.SHA256] = struct{}{}
					}
					entries = append(entries, stagedEntryWithSource{
						item:        it,
						sourceDir:   pendingStageDir,
						fromPending: true,
					})
				}
			}
		}
	}
	return entries, pendingID, hadPending, nil
}

func pruneSubmittedMediaArchive(archiveDir string, now time.Time, maxAge time.Duration) {
	entries, err := os.ReadDir(archiveDir)
	if err != nil {
		return
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		info, ierr := ent.Info()
		if ierr != nil || !info.Mode().IsRegular() {
			continue
		}
		if now.Sub(info.ModTime()) > maxAge {
			_ = os.Remove(filepath.Join(archiveDir, ent.Name()))
		}
	}
}

// ArchiveStagedForNativeSubmit copies all currently staged items for convID (merging any
// Turn-0 pending-<wrapID> staged items when AGY_HUD_WRAP_ID is set and convID is real) into
// space-free pure-ASCII paths inside core.SubmittedMediaArchiveDir(), prunes archived files
// older than 10 minutes, deletes unpinned source files from StagedMediaDir, and retains only
// Pinned items in StagedManifestPath(convID).
func ArchiveStagedForNativeSubmit(convID string) ([]string, error) {
	return ArchiveStagedForNativeSubmitWithWrap(convID, "")
}

// ArchiveStagedForNativeSubmitWithWrap is like ArchiveStagedForNativeSubmit, allowing
// callers (such as the parent ptywrap supervisor where AGY_HUD_WRAP_ID is set only on the
// child process) to pass wrapID explicitly so Turn-0 pending-<wrapID> items are merged,
// SHA-256 deduplicated, and pinned-migrated atomically into convID.
func ArchiveStagedForNativeSubmitWithWrap(convID, wrapID string) ([]string, error) {
	entries, pendingID, hadPending, err := collectStagedWithPending(convID, wrapID)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		if hadPending && pendingID != "" {
			_ = os.Remove(core.StagedManifestPath(pendingID))
			_ = os.Remove(core.StagedMediaDir(pendingID))
		}
		return nil, nil
	}

	now := time.Now().UTC()
	archiveDir := core.SubmittedMediaArchiveDir()
	if err := os.MkdirAll(archiveDir, 0o700); err != nil {
		return nil, err
	}
	pruneSubmittedMediaArchive(archiveDir, now, submittedMediaArchiveTTL)

	convStageDir := core.StagedMediaDir(convID)
	paths := make([]string, 0, len(entries))
	keptPinned := make([]core.StagedMediaItem, 0)
	tsNano := now.UnixNano()

	for i, entry := range entries {
		it := entry.item
		data, rerr := os.ReadFile(it.Path)
		if rerr != nil {
			if it.Pinned && !entry.fromPending {
				keptPinned = append(keptPinned, it)
			}
			continue
		}

		baseName := strings.TrimSpace(it.Name)
		if baseName == "" {
			baseName = filepath.Base(it.Path)
		}
		cleanBaseName := sanitizeAttachmentFilename(baseName, it.Mime)
		archiveName := fmt.Sprintf("%d-%d-%s", tsNano, i+1, cleanBaseName)
		archivePath := filepath.Join(archiveDir, archiveName)

		if werr := core.WriteBytesAtomic(archivePath, data, 0o600); werr != nil {
			return paths, werr
		}
		paths = append(paths, archivePath)

		if it.Pinned {
			if entry.fromPending {
				if mkErr := os.MkdirAll(convStageDir, 0o700); mkErr == nil {
					dstPinned := filepath.Join(convStageDir, filepath.Base(it.Path))
					if werr := core.WriteBytesAtomic(dstPinned, data, 0o600); werr == nil {
						safeRemoveInsideDir(it.Path, entry.sourceDir)
						it.Path = dstPinned
						it.URI = "file://" + dstPinned
					}
				}
			}
			keptPinned = append(keptPinned, it)
			continue
		}
		safeRemoveInsideDir(it.Path, entry.sourceDir)
	}

	if err := saveStaged(convID, keptPinned); err != nil {
		return paths, err
	}
	if hadPending && pendingID != "" {
		_ = os.Remove(core.StagedManifestPath(pendingID))
		_ = os.Remove(core.StagedMediaDir(pendingID))
	}
	if len(paths) == 0 {
		return nil, nil
	}
	return paths, nil
}

// ConsumeForInvocation returns all currently staged media items for convID (also draining
// any Turn-0 pending-<wrapID> staged items when AGY_HUD_WRAP_ID is set and convID is real)
// so PreInvocation can attach them to the turn, moving unpinned items into
// `<BrainDir(convID)>/scratch/hud-staged/` while keeping Pinned items in the HUD tray for
// subsequent turns.
func ConsumeForInvocation(convID string) ([]core.StagedMediaItem, error) {
	entries, pendingID, hadPending, err := collectStagedWithPending(convID, "")
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		if hadPending && pendingID != "" {
			_ = os.Remove(core.StagedManifestPath(pendingID))
			_ = os.Remove(core.StagedMediaDir(pendingID))
		}
		return []core.StagedMediaItem{}, nil
	}

	archiveDir := filepath.Join(core.BrainDir(convID), "scratch", "hud-staged")
	if mkErr := os.MkdirAll(archiveDir, 0o700); mkErr != nil {
		archiveDir = filepath.Join(core.StagedMediaDir(convID), "archive")
		_ = os.MkdirAll(archiveDir, 0o700)
	}

	convStageDir := core.StagedMediaDir(convID)
	consumed := make([]core.StagedMediaItem, 0, len(entries))
	keptPinned := make([]core.StagedMediaItem, 0)

	for _, entry := range entries {
		it := entry.item
		if it.Pinned {
			if entry.fromPending {
				if data, rerr := os.ReadFile(it.Path); rerr == nil {
					if mkErr := os.MkdirAll(convStageDir, 0o700); mkErr == nil {
						dstPinned := filepath.Join(convStageDir, filepath.Base(it.Path))
						if werr := core.WriteBytesAtomic(dstPinned, data, 0o600); werr == nil {
							safeRemoveInsideDir(it.Path, entry.sourceDir)
							it.Path = dstPinned
							it.URI = "file://" + dstPinned
						}
					}
				}
			}
			consumed = append(consumed, it)
			keptPinned = append(keptPinned, it)
			continue
		}

		dstPath := filepath.Join(archiveDir, filepath.Base(it.Path))
		if data, rerr := os.ReadFile(it.Path); rerr == nil {
			if werr := core.WriteBytesAtomic(dstPath, data, 0o600); werr == nil {
				safeRemoveInsideDir(it.Path, entry.sourceDir)
				it.Path = dstPath
				it.URI = "file://" + dstPath
			}
		}
		consumed = append(consumed, it)
	}

	if err := saveStaged(convID, keptPinned); err != nil {
		return consumed, err
	}
	if hadPending && pendingID != "" {
		_ = os.Remove(core.StagedManifestPath(pendingID))
		_ = os.Remove(core.StagedMediaDir(pendingID))
	}
	reindexStaged(consumed)
	return consumed, nil
}

func findStagedMatchIndex(items []core.StagedMediaItem, idOrIndex string) int {
	q := strings.TrimSpace(idOrIndex)
	if q == "" {
		return -1
	}

	// 1. Exact ID match first.
	for i := range items {
		if items[i].ID == q {
			return i
		}
	}

	// 2. "#N" or "N" 1-based display index match.
	numStr := strings.TrimPrefix(q, "#")
	if n, err := strconv.Atoi(numStr); err == nil && n >= 1 {
		for i := range items {
			if items[i].Index == n {
				return i
			}
		}
		if n <= len(items) {
			return n - 1
		}
	}

	// 3. Filename / basename match.
	for i := range items {
		if items[i].Name == q || filepath.Base(items[i].Path) == q {
			return i
		}
	}
	return -1
}

func sanitizeAttachmentFilename(name, mime string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == "/" {
		base = "attachment" + extForMime(mime)
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	cleanStem := core.SanitizeID(stem)
	rawExt := strings.TrimPrefix(ext, ".")
	if rawExt == "" {
		ext = extForMime(mime)
	} else {
		ext = "." + core.SanitizeID(rawExt)
	}
	return cleanStem + strings.ToLower(ext)
}

func safeRemoveInsideDir(targetPath, rootDir string) {
	if safePath, ok := resolveConfinedPath(targetPath, rootDir); ok {
		_ = os.Remove(safePath)
	}
}

// resolveConfinedPath canonicalizes rootDir and targetPath's parent via filepath.EvalSymlinks
// (handling macOS /var <-> /private/var symlinks while blocking intermediate symlink directory
// escapes and `..` traversal) and inspects the leaf with os.Lstat so leaf symlinks are never followed.
func resolveConfinedPath(targetPath, rootDir string) (string, bool) {
	if strings.TrimSpace(targetPath) == "" || strings.TrimSpace(rootDir) == "" {
		return "", false
	}
	evalRoot, err := filepath.EvalSymlinks(filepath.Clean(rootDir))
	if err != nil {
		return "", false
	}
	cleanTarget := filepath.Clean(targetPath)
	base := filepath.Base(cleanTarget)
	if base == "" || base == "." || base == ".." || base == string(filepath.Separator) {
		return "", false
	}
	evalParent, err := filepath.EvalSymlinks(filepath.Dir(cleanTarget))
	if err != nil {
		return "", false
	}
	candidate := filepath.Join(evalParent, base)
	rel, err := filepath.Rel(evalRoot, candidate)
	if err != nil || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	info, lerr := os.Lstat(candidate)
	if lerr != nil {
		if errors.Is(lerr, os.ErrNotExist) {
			return candidate, true
		}
		return "", false
	}
	if info.IsDir() {
		return "", false
	}
	return candidate, true
}
