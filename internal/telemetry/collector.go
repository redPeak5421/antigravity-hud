package telemetry

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

const (
	defaultSnapshotBudgetMs = 250
	checkpointsTailMaxBytes = 128 * 1024
)

type cachedJSONSig[T any] struct {
	sig fileSig
	val T
}

var (
	uiStateMemCache     sync.Map // map[string]cachedJSONSig[core.SessionUIState]
	clipboardMemCache   sync.Map // map[string]cachedJSONSig[*core.ClipboardMedia]
	stagedMemCache      sync.Map // map[string]cachedJSONSig[[]core.StagedMediaItem]
	checkpointsMemCache sync.Map // map[string]cachedJSONSig[[]core.CheckpointEntry]
	stashesMemCache     sync.Map // map[string]cachedJSONSig[[]core.StashEntry]
	latestPtrMemMu      sync.Mutex
	lastLatestPtr       core.LatestSessionPointer
	lastLatestPath      string
	lastWrapPtr         core.LatestSessionPointer
	lastWrapPath        string
)

// CollectSnapshot gathers all passive HUD telemetry concurrently within a strict internal
// latency budget, merges SessionUIState (ActivePreset, ActiveTheme, OpenDrawer, Toast),
// loads clipboard/staged/checkpoint/stash state, persists SnapshotCachePath(convID) and
// LatestSessionPointerPath(), and guarantees never to panic.
func CollectSnapshot(ctx context.Context, status *core.StatusLineData, cfg core.Config) (snap *core.HudSnapshot, err error) {
	now := time.Now().UTC()
	if status == nil {
		status = &core.StatusLineData{}
	}

	defer func() {
		if r := recover(); r != nil {
			if snap == nil {
				snap = &core.HudSnapshot{
					GeneratedAt:   now,
					TerminalWidth: resolveFallbackWidth(status),
					Status:        status,
					Config:        cfg,
					Transcript: core.TranscriptSummary{
						AutoCompactThresholdPct: ResolveAutoCompactThresholdPct(cfg),
						EstTurnsToCompact:       -1,
					},
					UI: core.SessionUIState{
						OpenDrawer: core.DrawerNone,
						UpdatedAt:  now,
					},
				}
			}
			err = nil
		}
	}()

	if ctx == nil {
		ctx = context.Background()
	}

	convID, sessionID := resolveConversationAndSessionID(status)
	projectDir := status.EffectiveProjectDir()
	transcriptPath := strings.TrimSpace(status.TranscriptPath)
	if transcriptPath == "" && !core.IsEphemeralSessionID(convID) {
		transcriptPath = core.TranscriptPath(convID)
	}

	// Migrate Turn-0 ephemeral UI preferences and staged media into the real conversation once.
	migratePendingWrapState(convID, status, now)

	// 1. Load & merge SessionUIState first so ActivePreset / ActiveTheme / ActiveLanguage affect collectors & snapshot config.
	ui := loadSessionUIState(convID, now)
	effectiveCfg := cfg
	if strings.TrimSpace(string(ui.ActivePreset)) != "" {
		effectiveCfg = core.ApplyPreset(effectiveCfg, ui.ActivePreset)
	}
	if strings.TrimSpace(ui.ActiveTheme) != "" {
		effectiveCfg.Theme = strings.TrimSpace(ui.ActiveTheme)
	}
	effectiveCfg.Language = ResolveEffectiveLanguage(effectiveCfg.Language, ui)

	// Compute strict internal latency budget.
	budgetMs := defaultSnapshotBudgetMs
	if effectiveCfg.Git.TimeoutMs > 0 && effectiveCfg.Git.TimeoutMs+75 > budgetMs {
		budgetMs = effectiveCfg.Git.TimeoutMs + 75
	}
	collectCtx, cancel := context.WithTimeout(ctx, time.Duration(budgetMs)*time.Millisecond)
	defer cancel()

	var (
		transcriptSummary core.TranscriptSummary
		swarmSummary      core.SwarmSummary
		gitSummary        core.GitSummary
		envCounts         core.CustomizationCounts
		clipMedia         *core.ClipboardMedia
		stagedItems       []core.StagedMediaItem
		checkpoints       []core.CheckpointEntry
		stashes           []core.StashEntry
		wg                sync.WaitGroup
	)

	wg.Add(5)

	// Goroutine 1: Incremental transcript.jsonl tailer
	go func() {
		defer wg.Done()
		defer recoverSilently()
		if transcriptPath == "" && core.IsEphemeralSessionID(convID) {
			transcriptSummary = core.TranscriptSummary{
				AutoCompactThresholdPct: ResolveAutoCompactThresholdPct(effectiveCfg),
				EstTurnsToCompact:       -1,
			}
			return
		}
		ts, _ := TailTranscript(convID, transcriptPath, status, effectiveCfg)
		transcriptSummary = ts
	}()

	// Goroutine 2: Passive /swarm directory reader
	go func() {
		defer wg.Done()
		defer recoverSilently()
		if effectiveCfg.Display.ShowSwarm || effectiveCfg.Display.ShowAgents {
			swarmSummary = ReadSwarmSummary(convID)
		}
	}()

	// Goroutine 3: Mtime-gated Git porcelain + numstat enrichment
	go func() {
		defer wg.Done()
		defer recoverSilently()
		gitSummary = CollectGitSummary(collectCtx, projectDir, status, effectiveCfg)
	}()

	// Goroutine 4: 5s-TTL cached workspace + global customization counters
	go func() {
		defer wg.Done()
		defer recoverSilently()
		envCounts = CollectCustomizationCounts(projectDir)
	}()

	// Goroutine 5: Passive state caches (clipboard only if enabled, staged tray, checkpoints, stashes)
	go func() {
		defer wg.Done()
		defer recoverSilently()
		if effectiveCfg.Display.ShowClipboard {
			clipMedia = loadClipboardCache()
		}
		stagedItems = loadStagedManifest(convID)
		checkpoints = loadCheckpointsLog(convID)
		stashes = loadStashesIndex()
	}()

	wg.Wait()

	// Pre-submission media only: StagedMedia holds pasted & staged images prior to send;
	// post-submission .user_uploaded/ and transcript.jsonl attachments are intentionally omitted.
	snap = &core.HudSnapshot{
		GeneratedAt:    now,
		SessionID:      sessionID,
		ConversationID: convID,
		TerminalWidth:  resolveFallbackWidth(status),
		Status:         status,
		Config:         effectiveCfg,
		Transcript:     transcriptSummary,
		Swarm:          swarmSummary,
		Git:            gitSummary,
		EnvCounts:      envCounts,
		Clipboard:      clipMedia,
		StagedMedia:    stagedItems,
		SessionMedia:   nil,
		Checkpoints:    checkpoints,
		Stashes:        stashes,
		UI:             ui,
	}

	// Persist snapshot cache & latest session pointer for <1ms dock/dashboard hydration.
	persistSnapshotAndLatest(snap, projectDir, transcriptPath, now)

	return snap, nil
}

// LoadCachedSnapshot reads the last persisted HudSnapshot for convID (or latest session when convID == "").
func LoadCachedSnapshot(convID string) (*core.HudSnapshot, error) {
	id := strings.TrimSpace(convID)
	if id == "" {
		var ptr core.LatestSessionPointer
		if err := core.ReadJSONSafe(core.LatestSessionPointerPath(), &ptr); err == nil && ptr.ConversationID != "" {
			id = ptr.ConversationID
		} else {
			id = "default"
		}
	}
	var snap core.HudSnapshot
	if err := core.ReadJSONSafe(core.SnapshotCachePath(id), &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

// ResolveEffectiveLanguage resolves the active secondary-menu language from config and
// per-session UI state: explicit AGY_HUD_LANGUAGE / AGY_HUD_LANG env vars always win;
// otherwise ui.ActiveLanguage wins unless PrimaryUserConfigPath() was modified more
// recently than ui.UpdatedAt; otherwise cfgLang is used.
func ResolveEffectiveLanguage(cfgLang string, ui core.SessionUIState) string {
	if strings.TrimSpace(os.Getenv("AGY_HUD_LANGUAGE")) != "" ||
		strings.TrimSpace(os.Getenv("AGY_HUD_LANG")) != "" {
		return core.NormalizeLanguage(cfgLang)
	}
	if strings.TrimSpace(ui.ActiveLanguage) != "" {
		useUI := true
		if !ui.UpdatedAt.IsZero() {
			if info, err := os.Stat(core.PrimaryUserConfigPath()); err == nil {
				if info.ModTime().After(ui.UpdatedAt) {
					useUI = false
				}
			}
		}
		if useUI {
			return core.NormalizeLanguage(ui.ActiveLanguage)
		}
	}
	return core.NormalizeLanguage(cfgLang)
}

func recoverSilently() {
	_ = recover()
}

func resolveConversationAndSessionID(status *core.StatusLineData) (convID, sessionID string) {
	if status != nil {
		sessionID = strings.TrimSpace(status.SessionID)
		convID = status.EffectiveSessionID()
		if convID == "" && strings.TrimSpace(status.TranscriptPath) != "" {
			convID = extractConvIDFromTranscriptPath(status.TranscriptPath)
		}
	}
	if convID == "" {
		convID = strings.TrimSpace(os.Getenv("ANTIGRAVITY_CONVERSATION_ID"))
	}
	if convID == "" {
		if wrapID := strings.TrimSpace(os.Getenv("AGY_HUD_WRAP_ID")); wrapID != "" {
			convID = "pending-" + core.SanitizeID(wrapID)
		} else {
			convID = "default"
		}
	}
	if sessionID == "" {
		sessionID = convID
	}
	return convID, sessionID
}

func extractConvIDFromTranscriptPath(tp string) string {
	tp = strings.TrimSpace(tp)
	if tp == "" {
		return ""
	}
	clean := filepath.Clean(tp)
	if !strings.Contains(clean, ".system_generated") {
		return ""
	}
	cand := strings.TrimSpace(filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(clean)))))
	if cand == "" || cand == "." || cand == ".." || cand == "/" || cand == string(filepath.Separator) || cand == ".system_generated" {
		return ""
	}
	return cand
}

func migratePendingWrapState(convID string, status *core.StatusLineData, now time.Time) {
	if core.IsEphemeralSessionID(convID) {
		return
	}
	wrapID := strings.TrimSpace(os.Getenv("AGY_HUD_WRAP_ID"))
	if wrapID == "" {
		return
	}
	pendingID := "pending-" + core.SanitizeID(wrapID)

	// 1. Migrate Turn-0 UI preferences (ActivePreset, ActiveTheme, ActiveLanguage) once into convID.
	pendingStatePath := core.SessionStatePath(pendingID)
	if _, err := os.Stat(pendingStatePath); err == nil {
		var pendingUI core.SessionUIState
		if rerr := core.ReadJSONSafe(pendingStatePath, &pendingUI); rerr == nil {
			realStatePath := core.SessionStatePath(convID)
			var realUI core.SessionUIState
			if core.ReadJSONSafe(realStatePath, &realUI) != nil {
				realUI = core.SessionUIState{
					ConversationID: convID,
					OpenDrawer:     core.DrawerNone,
				}
			}
			changed := false
			if strings.TrimSpace(string(realUI.ActivePreset)) == "" && strings.TrimSpace(string(pendingUI.ActivePreset)) != "" {
				realUI.ActivePreset = pendingUI.ActivePreset
				changed = true
			}
			if strings.TrimSpace(realUI.ActiveTheme) == "" && strings.TrimSpace(pendingUI.ActiveTheme) != "" {
				realUI.ActiveTheme = strings.TrimSpace(pendingUI.ActiveTheme)
				changed = true
			}
			if strings.TrimSpace(realUI.ActiveLanguage) == "" && strings.TrimSpace(pendingUI.ActiveLanguage) != "" {
				realUI.ActiveLanguage = strings.TrimSpace(pendingUI.ActiveLanguage)
				changed = true
			}
			if changed {
				if realUI.ConversationID == "" {
					realUI.ConversationID = convID
				}
				if !realUI.OpenDrawer.IsValid() || realUI.OpenDrawer == "" {
					realUI.OpenDrawer = core.DrawerNone
				}
				if !pendingUI.UpdatedAt.IsZero() && (realUI.UpdatedAt.IsZero() || pendingUI.UpdatedAt.After(realUI.UpdatedAt)) {
					realUI.UpdatedAt = pendingUI.UpdatedAt
				} else if realUI.UpdatedAt.IsZero() {
					realUI.UpdatedAt = now
				}
				if werr := core.WriteJSONCompactAtomic(realStatePath, &realUI); werr == nil {
					uiStateMemCache.Delete(realStatePath)
				}
			}
		}
		_ = os.Remove(pendingStatePath)
		uiStateMemCache.Delete(pendingStatePath)
	}

	// 2. Migrate Turn-0 staged media into convID when idle and convID has none yet.
	if status != nil && status.IsActiveTurn() {
		return
	}
	pendingManifestPath := core.StagedManifestPath(pendingID)
	if _, err := os.Stat(pendingManifestPath); err == nil {
		pendingItems := loadStagedManifest(pendingID)
		if len(pendingItems) == 0 {
			_ = os.Remove(pendingManifestPath)
			stagedMemCache.Delete(pendingManifestPath)
			_ = os.Remove(core.StagedMediaDir(pendingID))
			return
		}
		realItems := loadStagedManifest(convID)
		if len(realItems) == 0 {
			pendingStageDir := core.StagedMediaDir(pendingID)
			realStageDir := core.StagedMediaDir(convID)
			_ = os.MkdirAll(realStageDir, 0o700)
			migrated := make([]core.StagedMediaItem, 0, len(pendingItems))
			for i, it := range pendingItems {
				if strings.TrimSpace(it.Path) != "" {
					if data, rerr := os.ReadFile(it.Path); rerr == nil {
						dstPath := filepath.Join(realStageDir, filepath.Base(it.Path))
						if werr := core.WriteBytesAtomic(dstPath, data, 0o600); werr == nil {
							if isPathInsideDir(it.Path, pendingStageDir) {
								_ = os.Remove(it.Path)
							}
							it.Path = dstPath
							it.URI = "file://" + dstPath
						}
					}
				}
				it.Index = i + 1
				migrated = append(migrated, it)
			}
			realManifestPath := core.StagedManifestPath(convID)
			if werr := core.WriteJSONAtomic(realManifestPath, migrated); werr == nil {
				stagedMemCache.Delete(realManifestPath)
				_ = os.Remove(pendingManifestPath)
				stagedMemCache.Delete(pendingManifestPath)
				_ = os.Remove(pendingStageDir)
			}
		}
	}
}

func resolveFallbackWidth(status *core.StatusLineData) int {
	if envW := strings.TrimSpace(os.Getenv("AGY_HUD_WIDTH")); envW != "" {
		if w, err := strconv.Atoi(envW); err == nil && w > 0 {
			return w
		}
	}
	if status != nil && status.TerminalWidth > 0 {
		return status.TerminalWidth
	}
	if colW := strings.TrimSpace(os.Getenv("COLUMNS")); colW != "" {
		if w, err := strconv.Atoi(colW); err == nil && w > 0 {
			return w
		}
	}
	return 120
}

func loadSessionUIState(convID string, now time.Time) core.SessionUIState {
	statePath := core.SessionStatePath(convID)
	sig, _, err := statFileSig(statePath)
	if err != nil {
		uiStateMemCache.Delete(statePath)
		return core.SessionUIState{
			ConversationID: convID,
			OpenDrawer:     core.DrawerNone,
			UpdatedAt:      now,
		}
	}

	var ui core.SessionUIState
	loaded := false
	if v, ok := uiStateMemCache.Load(statePath); ok {
		cached := v.(cachedJSONSig[core.SessionUIState])
		if cached.sig == sig {
			ui = cached.val
			loaded = true
		}
	}
	if !loaded {
		if rerr := core.ReadJSONSafe(statePath, &ui); rerr != nil {
			return core.SessionUIState{
				ConversationID: convID,
				OpenDrawer:     core.DrawerNone,
				UpdatedAt:      now,
			}
		}
		uiStateMemCache.Store(statePath, cachedJSONSig[core.SessionUIState]{sig: sig, val: ui})
	}

	if ui.ConversationID == "" {
		ui.ConversationID = convID
	}
	if !ui.OpenDrawer.IsValid() || ui.OpenDrawer == "" {
		ui.OpenDrawer = core.DrawerNone
	}
	// Auto-expire transient toast messages.
	if ui.ToastExpiresAt != nil && now.After(*ui.ToastExpiresAt) {
		ui.ToastMessage = ""
		ui.ToastExpiresAt = nil
	}
	return ui
}

func loadClipboardCache() *core.ClipboardMedia {
	path := core.ClipboardCachePath()
	sig, _, err := statFileSig(path)
	if err != nil {
		clipboardMemCache.Delete(path)
		return nil
	}
	if v, ok := clipboardMemCache.Load(path); ok {
		cached := v.(cachedJSONSig[*core.ClipboardMedia])
		if cached.sig == sig {
			if cached.val == nil {
				return nil
			}
			cp := *cached.val
			return &cp
		}
	}

	var raw json.RawMessage
	if err := core.ReadJSONSafe(path, &raw); err != nil || len(raw) == 0 {
		return nil
	}

	// Support both direct ClipboardMedia JSON and wrapper {"media": {...}} / {"clipboard": {...}}.
	var wrapper struct {
		Media     *core.ClipboardMedia `json:"media"`
		Clipboard *core.ClipboardMedia `json:"clipboard"`
	}
	if err := json.Unmarshal(raw, &wrapper); err == nil {
		if wrapper.Media != nil {
			cp := *wrapper.Media
			clipboardMemCache.Store(path, cachedJSONSig[*core.ClipboardMedia]{sig: sig, val: &cp})
			out := cp
			return &out
		}
		if wrapper.Clipboard != nil {
			cp := *wrapper.Clipboard
			clipboardMemCache.Store(path, cachedJSONSig[*core.ClipboardMedia]{sig: sig, val: &cp})
			out := cp
			return &out
		}
	}

	var direct core.ClipboardMedia
	if err := json.Unmarshal(raw, &direct); err != nil {
		return nil
	}
	clipboardMemCache.Store(path, cachedJSONSig[*core.ClipboardMedia]{sig: sig, val: &direct})
	out := direct
	return &out
}

func loadStagedManifest(convID string) []core.StagedMediaItem {
	path := core.StagedManifestPath(convID)
	sig, _, err := statFileSig(path)
	if err != nil {
		stagedMemCache.Delete(path)
		return nil
	}
	if v, ok := stagedMemCache.Load(path); ok {
		cached := v.(cachedJSONSig[[]core.StagedMediaItem])
		if cached.sig == sig {
			return append([]core.StagedMediaItem(nil), cached.val...)
		}
	}

	var raw json.RawMessage
	if err := core.ReadJSONSafe(path, &raw); err != nil || len(raw) == 0 {
		return nil
	}

	trimmed := bytes.TrimSpace(raw)
	var items []core.StagedMediaItem
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil
		}
	} else {
		var wrapper struct {
			Items  []core.StagedMediaItem `json:"items"`
			Staged []core.StagedMediaItem `json:"staged"`
		}
		if err := json.Unmarshal(trimmed, &wrapper); err != nil {
			return nil
		}
		if len(wrapper.Items) > 0 {
			items = wrapper.Items
		} else {
			items = wrapper.Staged
		}
	}

	stagedMemCache.Store(path, cachedJSONSig[[]core.StagedMediaItem]{
		sig: sig,
		val: append([]core.StagedMediaItem(nil), items...),
	})
	return items
}

func loadCheckpointsLog(convID string) []core.CheckpointEntry {
	path := core.CheckpointsLogPath(convID)
	sig, _, err := statFileSig(path)
	if err != nil || sig.Size == 0 {
		checkpointsMemCache.Delete(path)
		return nil
	}
	if v, ok := checkpointsMemCache.Load(path); ok {
		cached := v.(cachedJSONSig[[]core.CheckpointEntry])
		if cached.sig == sig {
			return append([]core.CheckpointEntry(nil), cached.val...)
		}
	}

	tailStr := readBoundedTailString(path, checkpointsTailMaxBytes)
	trimmed := strings.TrimSpace(tailStr)
	if trimmed == "" {
		return nil
	}

	var entries []core.CheckpointEntry
	if strings.HasPrefix(trimmed, "[") {
		_ = json.Unmarshal([]byte(trimmed), &entries)
	} else {
		lines := strings.Split(tailStr, "\n")
		// If we seeked mid-file on >128KiB log, skip first potentially torn line if not valid JSON.
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var cp core.CheckpointEntry
			if err := json.Unmarshal([]byte(line), &cp); err == nil && (cp.CommitSHA != "" || cp.Turn > 0) {
				entries = append(entries, cp)
			}
		}
	}

	checkpointsMemCache.Store(path, cachedJSONSig[[]core.CheckpointEntry]{
		sig: sig,
		val: append([]core.CheckpointEntry(nil), entries...),
	})
	return entries
}

func loadStashesIndex() []core.StashEntry {
	path := core.StashesIndexPath()
	sig, _, err := statFileSig(path)
	if err != nil {
		stashesMemCache.Delete(path)
		return nil
	}
	if v, ok := stashesMemCache.Load(path); ok {
		cached := v.(cachedJSONSig[[]core.StashEntry])
		if cached.sig == sig {
			return append([]core.StashEntry(nil), cached.val...)
		}
	}

	var raw json.RawMessage
	if err := core.ReadJSONSafe(path, &raw); err != nil || len(raw) == 0 {
		return nil
	}

	trimmed := bytes.TrimSpace(raw)
	var stashes []core.StashEntry
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &stashes); err != nil {
			return nil
		}
	} else {
		var wrapper struct {
			Stashes []core.StashEntry `json:"stashes"`
			Items   []core.StashEntry `json:"items"`
			Entries []core.StashEntry `json:"entries"`
		}
		if err := json.Unmarshal(trimmed, &wrapper); err != nil {
			return nil
		}
		switch {
		case len(wrapper.Stashes) > 0:
			stashes = wrapper.Stashes
		case len(wrapper.Items) > 0:
			stashes = wrapper.Items
		default:
			stashes = wrapper.Entries
		}
	}

	stashesMemCache.Store(path, cachedJSONSig[[]core.StashEntry]{
		sig: sig,
		val: append([]core.StashEntry(nil), stashes...),
	})
	return stashes
}

// BuildSessionMedia scans BrainDir(convID)/.user_uploaded/ for pasted media files
// and merges non-deleted transcript media references without duplicates.
func BuildSessionMedia(convID string, refs []core.MediaRef) []core.SessionMediaItem {
	return buildSessionMediaFromRefs(convID, refs)
}

func buildSessionMediaFromRefs(convID string, refs []core.MediaRef) []core.SessionMediaItem {
	var items []core.SessionMediaItem
	seenPaths := make(map[string]struct{})
	seenURIs := make(map[string]struct{})

	markSeenPath := func(p string) {
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		seenPaths[clean] = struct{}{}
		if eval, err := filepath.EvalSymlinks(clean); err == nil && eval != "" {
			seenPaths[filepath.Clean(eval)] = struct{}{}
		}
	}
	isSeenPath := func(p string) bool {
		if p == "" {
			return false
		}
		clean := filepath.Clean(p)
		if _, ok := seenPaths[clean]; ok {
			return true
		}
		if eval, err := filepath.EvalSymlinks(clean); err == nil && eval != "" {
			if _, ok := seenPaths[filepath.Clean(eval)]; ok {
				return true
			}
		}
		return false
	}

	brainDir := ""
	if !core.IsEphemeralSessionID(convID) {
		brainDir = filepath.Clean(core.BrainDir(convID))
		uploadedDir := filepath.Join(brainDir, ".user_uploaded")
		if entries, err := os.ReadDir(uploadedDir); err == nil {
			var uploaded []core.SessionMediaItem
			for _, ent := range entries {
				if ent.IsDir() {
					continue
				}
				name := ent.Name()
				if strings.HasPrefix(name, ".") || !isUploadedMediaExt(name) {
					continue
				}
				info, ierr := ent.Info()
				if ierr != nil || !info.Mode().IsRegular() {
					continue
				}
				fullPath := filepath.Clean(filepath.Join(uploadedDir, name))
				mime, w, h, estTok := inspectImageHeaderFast(fullPath)
				if mime == "" {
					mime = mimeFromMediaExt(name)
				}
				uploaded = append(uploaded, core.SessionMediaItem{
					ID:        "up-" + name,
					Name:      name,
					Path:      fullPath,
					URI:       "file://" + fullPath,
					Mime:      mime,
					Width:     w,
					Height:    h,
					Bytes:     info.Size(),
					EstTokens: estTok,
					Source:    "pasted",
					CreatedAt: info.ModTime().UTC(),
				})
			}
			// Sort deterministically oldest-first so #1, #2 ordering stays stable as new images arrive.
			sort.Slice(uploaded, func(i, j int) bool {
				if !uploaded[i].CreatedAt.Equal(uploaded[j].CreatedAt) {
					return uploaded[i].CreatedAt.Before(uploaded[j].CreatedAt)
				}
				return uploaded[i].Name < uploaded[j].Name
			})
			for _, it := range uploaded {
				markSeenPath(it.Path)
				seenURIs[it.URI] = struct{}{}
				items = append(items, it)
			}
		}
	}

	for i, ref := range refs {
		uri := strings.TrimSpace(ref.URI)
		if uri == "" {
			continue
		}
		localPath := localMediaPathFromURI(uri)
		if localPath != "" {
			if isSeenPath(localPath) {
				continue
			}
		} else if _, dup := seenURIs[uri]; dup {
			continue
		}

		var sizeBytes int64
		var w, h, estTok int
		mime := strings.TrimSpace(ref.MimeType)

		if localPath != "" {
			info, err := os.Stat(localPath)
			if err != nil {
				// If a transcript reference points inside BrainDir(convID) and has been deleted
				// (e.g. via [×]), omit it immediately so deleted images vanish from the HUD.
				if errors.Is(err, os.ErrNotExist) && brainDir != "" && isPathInsideDir(localPath, brainDir) {
					continue
				}
			} else if !info.IsDir() {
				sizeBytes = info.Size()
				if hm, hw, hh, ht := inspectImageHeaderFast(localPath); hw > 0 && hh > 0 {
					if mime == "" {
						mime = hm
					}
					w, h, estTok = hw, hh, ht
				}
			}
		}

		name := filepath.Base(localPath)
		if name == "" || name == "." || name == "/" {
			name = filepath.Base(uri)
		}
		if mime == "" {
			mime = mimeFromMediaExt(name)
		}
		createdAt, _ := parseStepTimestamp(ref.CreatedAt)

		markSeenPath(localPath)
		seenURIs[uri] = struct{}{}
		items = append(items, core.SessionMediaItem{
			ID:        "media-" + strconv.Itoa(i+1),
			Name:      name,
			Path:      localPath,
			URI:       uri,
			Mime:      mime,
			Width:     w,
			Height:    h,
			Bytes:     sizeBytes,
			EstTokens: estTok,
			Source:    "transcript",
			StepIndex: ref.StepIndex,
			CreatedAt: createdAt,
		})
	}
	return items
}

func isUploadedMediaExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".pdf":
		return true
	default:
		return false
	}
}

func mimeFromMediaExt(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".pdf":
		return "application/pdf"
	default:
		return ""
	}
}

func localMediaPathFromURI(uri string) string {
	if strings.HasPrefix(uri, "file://") {
		if u, err := url.Parse(uri); err == nil && u.Path != "" {
			return filepath.Clean(u.Path)
		}
		return filepath.Clean(strings.TrimPrefix(uri, "file://"))
	}
	if filepath.IsAbs(uri) {
		return filepath.Clean(uri)
	}
	return ""
}

func isPathInsideDir(targetPath, dir string) bool {
	if targetPath == "" || dir == "" {
		return false
	}
	cleanTarget := filepath.Clean(targetPath)
	cleanDir := filepath.Clean(dir)
	if rel, err := filepath.Rel(cleanDir, cleanTarget); err == nil &&
		rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
		return true
	}
	evalDir, err := filepath.EvalSymlinks(cleanDir)
	if err != nil {
		return false
	}
	evalParent, err := filepath.EvalSymlinks(filepath.Dir(cleanTarget))
	if err != nil {
		return false
	}
	candidate := filepath.Join(evalParent, filepath.Base(cleanTarget))
	rel, err := filepath.Rel(evalDir, candidate)
	return err == nil && rel != "." && rel != ".." &&
		!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func estImageTokensFast(w, h int) int {
	if w <= 0 || h <= 0 {
		return 0
	}
	fw := float64(w)
	fh := float64(h)
	const maxEdge = 1568.0
	if longEdge := math.Max(fw, fh); longEdge > maxEdge {
		scale := maxEdge / longEdge
		fw *= scale
		fh *= scale
	}
	tok := int(math.Ceil((fw * fh) / 750.0))
	if tok < 85 {
		tok = 85
	}
	return tok
}

// inspectImageHeaderFast parses PNG, GIF, WebP, and JPEG dimensions from header bytes
// in pure Go stdlib without decoding pixels or importing internal/media.
func inspectImageHeaderFast(path string) (mime string, w, h, estTok int) {
	if strings.EqualFold(filepath.Ext(path), ".pdf") {
		return "application/pdf", 0, 0, 0
	}
	f, err := os.Open(path)
	if err != nil {
		return "", 0, 0, 0
	}
	defer f.Close()

	var small [512]byte
	n, rerr := io.ReadFull(f, small[:])
	if rerr != nil && !errors.Is(rerr, io.EOF) && !errors.Is(rerr, io.ErrUnexpectedEOF) {
		return "", 0, 0, 0
	}
	if n < 10 {
		return "", 0, 0, 0
	}
	if m, iw, ih := parseImageHeaderBytesFast(small[:n]); iw > 0 && ih > 0 {
		return m, iw, ih, estImageTokensFast(iw, ih)
	}
	// If JPEG with large EXIF/APP1 or WebP with leading chunks, read up to 64 KiB.
	isJPEG := small[0] == 0xFF && small[1] == 0xD8
	isWebP := n >= 12 && string(small[0:4]) == "RIFF" && string(small[8:12]) == "WEBP"
	if (isJPEG || isWebP) && n == len(small) {
		if _, serr := f.Seek(0, io.SeekStart); serr == nil {
			if bigBuf, berr := io.ReadAll(io.LimitReader(f, 64<<10)); berr == nil {
				if m, iw, ih := parseImageHeaderBytesFast(bigBuf); iw > 0 && ih > 0 {
					return m, iw, ih, estImageTokensFast(iw, ih)
				}
			}
		}
	}
	return "", 0, 0, 0
}

func parseImageHeaderBytesFast(data []byte) (mime string, w, h int) {
	if len(data) < 10 {
		return "", 0, 0
	}
	// PNG
	if len(data) >= 24 &&
		data[0] == 0x89 && data[1] == 'P' && data[2] == 'N' && data[3] == 'G' &&
		data[4] == 0x0D && data[5] == 0x0A && data[6] == 0x1A && data[7] == 0x0A &&
		string(data[12:16]) == "IHDR" {
		iw := int(binary.BigEndian.Uint32(data[16:20]))
		ih := int(binary.BigEndian.Uint32(data[20:24]))
		if iw > 0 && ih > 0 {
			return "image/png", iw, ih
		}
		return "", 0, 0
	}
	// GIF
	if data[0] == 'G' && data[1] == 'I' && data[2] == 'F' && data[3] == '8' &&
		(data[4] == '7' || data[4] == '9') && data[5] == 'a' {
		iw := int(binary.LittleEndian.Uint16(data[6:8]))
		ih := int(binary.LittleEndian.Uint16(data[8:10]))
		if iw > 0 && ih > 0 {
			return "image/gif", iw, ih
		}
		return "", 0, 0
	}
	// WebP
	if len(data) >= 20 &&
		data[0] == 'R' && data[1] == 'I' && data[2] == 'F' && data[3] == 'F' &&
		data[8] == 'W' && data[9] == 'E' && data[10] == 'B' && data[11] == 'P' {
		offset := 12
		for offset+8 <= len(data) {
			fourCC := string(data[offset : offset+4])
			chunkSize := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
			payload := offset + 8
			if chunkSize < 0 {
				break
			}
			switch fourCC {
			case "VP8X":
				if payload+10 <= len(data) && chunkSize >= 10 {
					p := data[payload : payload+10]
					iw := (int(p[4]) | int(p[5])<<8 | int(p[6])<<16) + 1
					ih := (int(p[7]) | int(p[8])<<8 | int(p[9])<<16) + 1
					if iw > 0 && ih > 0 {
						return "image/webp", iw, ih
					}
				}
				return "", 0, 0
			case "VP8L":
				if payload+5 <= len(data) && chunkSize >= 5 && data[payload] == 0x2F {
					bits := binary.LittleEndian.Uint32(data[payload+1 : payload+5])
					iw := int(bits&0x3FFF) + 1
					ih := int((bits>>14)&0x3FFF) + 1
					if iw > 0 && ih > 0 {
						return "image/webp", iw, ih
					}
				}
				return "", 0, 0
			case "VP8 ":
				if payload+10 <= len(data) && chunkSize >= 10 {
					p := data[payload : payload+10]
					if (p[0]&0x01) == 0 && p[3] == 0x9D && p[4] == 0x01 && p[5] == 0x2A {
						iw := int(binary.LittleEndian.Uint16(p[6:8]) & 0x3FFF)
						ih := int(binary.LittleEndian.Uint16(p[8:10]) & 0x3FFF)
						if iw > 0 && ih > 0 {
							return "image/webp", iw, ih
						}
					}
				}
				return "", 0, 0
			}
			next := payload + chunkSize + (chunkSize & 1)
			if next <= offset {
				break
			}
			offset = next
		}
		return "", 0, 0
	}
	// JPEG
	if data[0] == 0xFF && data[1] == 0xD8 {
		i := 2
		n := len(data)
		for i < n {
			for i < n && data[i] != 0xFF {
				i++
			}
			for i < n && data[i] == 0xFF {
				i++
			}
			if i >= n {
				break
			}
			marker := data[i]
			i++
			if marker == 0xD9 || marker == 0xDA {
				break
			}
			if marker == 0x00 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD8) {
				continue
			}
			if i+2 > n {
				break
			}
			segLen := int(binary.BigEndian.Uint16(data[i : i+2]))
			if segLen < 2 {
				break
			}
			switch marker {
			case 0xC0, 0xC1, 0xC2, 0xC3, 0xC5, 0xC6, 0xC7, 0xC9, 0xCA, 0xCB, 0xCD, 0xCE, 0xCF:
				if segLen >= 7 && i+7 <= n {
					ih := int(binary.BigEndian.Uint16(data[i+3 : i+5]))
					iw := int(binary.BigEndian.Uint16(data[i+5 : i+7]))
					if iw > 0 && ih > 0 {
						return "image/jpeg", iw, ih
					}
				}
				return "", 0, 0
			}
			i += segLen
		}
	}
	return "", 0, 0
}

func persistSnapshotAndLatest(snap *core.HudSnapshot, projectDir, transcriptPath string, now time.Time) {
	if snap == nil {
		return
	}
	convID := snap.ConversationID
	if convID == "" {
		convID = "default"
	}
	_ = core.WriteJSONCompactAtomic(core.SnapshotCachePath(convID), snap)

	latestPath := core.LatestSessionPointerPath()
	ptr := core.LatestSessionPointer{
		ConversationID: convID,
		SessionID:      snap.SessionID,
		ProjectDir:     projectDir,
		TranscriptPath: transcriptPath,
		UpdatedAt:      now,
	}

	wrapID := strings.TrimSpace(os.Getenv("AGY_HUD_WRAP_ID"))
	wrapPath := ""
	if wrapID != "" {
		wrapPath = core.WrapSessionPointerPath(wrapID)
	}

	writeLatest := false
	writeWrap := false

	latestPtrMemMu.Lock()
	if !core.IsEphemeralSessionID(convID) {
		unchangedRecent := lastLatestPath == latestPath &&
			lastLatestPtr.ConversationID == ptr.ConversationID &&
			lastLatestPtr.SessionID == ptr.SessionID &&
			lastLatestPtr.ProjectDir == ptr.ProjectDir &&
			lastLatestPtr.TranscriptPath == ptr.TranscriptPath &&
			now.Sub(lastLatestPtr.UpdatedAt) < time.Second
		if unchangedRecent {
			if _, err := os.Stat(latestPath); err != nil {
				unchangedRecent = false
			}
		}
		if !unchangedRecent {
			lastLatestPath = latestPath
			lastLatestPtr = ptr
			writeLatest = true
		}
	}

	if wrapPath != "" {
		wrapUnchanged := lastWrapPath == wrapPath &&
			lastWrapPtr.ConversationID == ptr.ConversationID &&
			lastWrapPtr.SessionID == ptr.SessionID &&
			lastWrapPtr.ProjectDir == ptr.ProjectDir &&
			lastWrapPtr.TranscriptPath == ptr.TranscriptPath &&
			now.Sub(lastWrapPtr.UpdatedAt) < time.Second
		if wrapUnchanged {
			if _, err := os.Stat(wrapPath); err != nil {
				wrapUnchanged = false
			}
		}
		if !wrapUnchanged {
			lastWrapPath = wrapPath
			lastWrapPtr = ptr
			writeWrap = true
		}
	}
	latestPtrMemMu.Unlock()

	if writeLatest {
		_ = core.WriteJSONCompactAtomic(latestPath, &ptr)
	}
	if writeWrap {
		_ = core.WriteJSONCompactAtomic(wrapPath, &ptr)
	}
}
