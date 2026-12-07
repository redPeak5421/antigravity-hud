package telemetry

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

const (
	transcriptCacheVersion = 1
	coldHeadWindowBytes    = 4 * 1024        // 4 KiB head read for step_index: 0 created_at
	coldTailWindowBytes    = 256 * 1024      // 256 KiB tail window on cold start > 256 KiB
	maxAppendDeltaBytes    = 4 * 1024 * 1024 // 4 MiB safety cap before switching to tail window
	anchorWindowBytes      = 64              // head64 and tail64 byte anchors
	maxRecentTools         = 16
	maxTurnTokenHistory    = 16
	maxRecentTurnDeltas    = 8
	maxAttachedMediaRefs   = 64
	maxTopTokenHogs        = 5
)

var reExitCodeLine = regexp.MustCompile(`Command exited with code (-?\d+)`)

type hogCandidate struct {
	StepIndex int    `json:"step_index"`
	Kind      string `json:"kind"`
	Label     string `json:"label"`
	Path      string `json:"path,omitempty"`
}

type transcriptCacheState struct {
	Version              int                   `json:"version"`
	Inode                uint64                `json:"inode"`
	Size                 int64                 `json:"size"`
	MtimeNs              int64                 `json:"mtime_ns"`
	CommittedOffset      int64                 `json:"committed_offset"`
	Head64               string                `json:"head64"`
	Tail64               string                `json:"tail64"`
	MaxStepIndex         int                   `json:"max_step_index"`
	LinesParsed          int                   `json:"lines_parsed"`
	SessionStart         *time.Time            `json:"session_start,omitempty"`
	LastStepTime         *time.Time            `json:"last_step_time,omitempty"`
	PendingTools         []core.ToolActivity   `json:"pending_tools,omitempty"`
	PendingDaemonChecks  []pendingDaemonMeta   `json:"pending_daemon_checks,omitempty"`
	RecentTools          []core.ToolActivity   `json:"recent_tools,omitempty"`
	ToolCounts           map[string]int        `json:"tool_counts,omitempty"`
	ToolErrors           map[string]int        `json:"tool_errors,omitempty"`
	UpdateSteps          []core.StepItem       `json:"update_steps,omitempty"`
	StepsDone            int                   `json:"steps_done"`
	StepsTotal           int                   `json:"steps_total"`
	AttachedMediaURIs    []core.MediaRef       `json:"attached_media_uris,omitempty"`
	TokPerSec            float64               `json:"tok_per_sec"`
	TurnTokenHistory     []int                 `json:"turn_token_history,omitempty"`
	RecentPositiveDeltas []int                 `json:"recent_positive_deltas,omitempty"`
	PrevContextTokens    int                   `json:"prev_context_tokens"`
	LastHogCandidate     *hogCandidate         `json:"last_hog_candidate,omitempty"`
	TopTokenHogs         []core.TokenHogItem   `json:"top_token_hogs,omitempty"`
	DetectedPorts        []core.DaemonPort     `json:"detected_ports,omitempty"`
}

type pendingDaemonMeta struct {
	CommandSummary string `json:"cmd"`
	IsDaemon       bool   `json:"is_daemon"`
}

type transcriptMemEntry struct {
	cacheSig fileSig
	state    transcriptCacheState
}

var transcriptMemCache sync.Map // map[string]transcriptMemEntry

func newTranscriptCacheState() transcriptCacheState {
	return transcriptCacheState{
		Version:      transcriptCacheVersion,
		MaxStepIndex: -1,
		ToolCounts:   make(map[string]int),
		ToolErrors:   make(map[string]int),
	}
}

// ResolveAutoCompactThresholdPct returns the effective auto-compaction percentage,
// honoring $AGY_CLI_AUTO_COMPACT_OVERRIDE (e.g. "80", "80%", or "0.80") and
// falling back to cfg.Thresholds.ContextCompactSoon (default 80%).
func ResolveAutoCompactThresholdPct(cfg core.Config) float64 {
	if raw := strings.TrimSpace(os.Getenv("AGY_CLI_AUTO_COMPACT_OVERRIDE")); raw != "" {
		cleaned := strings.TrimSuffix(raw, "%")
		cleaned = strings.TrimSpace(cleaned)
		if val, err := strconv.ParseFloat(cleaned, 64); err == nil && !math.IsNaN(val) && !math.IsInf(val, 0) && val > 0 {
			if val <= 1.0 {
				val *= 100.0
			}
			if val >= 5.0 && val <= 100.0 {
				return val
			}
		}
	}
	if cfg.Thresholds.ContextCompactSoon > 0 && cfg.Thresholds.ContextCompactSoon <= 100 {
		return cfg.Thresholds.ContextCompactSoon
	}
	return 80.0
}

// CurrentInProgressStep returns the currently active in_progress step from UpdateSteps, if any.
func CurrentInProgressStep(summary core.TranscriptSummary) *core.StepItem {
	for i := range summary.UpdateSteps {
		if strings.EqualFold(summary.UpdateSteps[i].Status, "in_progress") {
			item := summary.UpdateSteps[i]
			return &item
		}
	}
	return nil
}

// TailTranscript incrementally tails transcriptPath using O(delta) byte-offset caching
// persisted at core.TranscriptCachePath(convID). When the file is unchanged, it completes
// via a fast-path stat() check in well under 0.1ms.
func TailTranscript(convID, transcriptPath string, status *core.StatusLineData, cfg core.Config) (core.TranscriptSummary, error) {
	thresholdPct := ResolveAutoCompactThresholdPct(cfg)
	empty := core.TranscriptSummary{
		AutoCompactThresholdPct: thresholdPct,
		EstTurnsToCompact:       -1,
	}

	if strings.TrimSpace(transcriptPath) == "" {
		if strings.TrimSpace(convID) != "" && convID != "default" {
			transcriptPath = core.TranscriptPath(convID)
		} else {
			return empty, nil
		}
	}

	cacheKeyID := convID
	if strings.TrimSpace(cacheKeyID) == "" || cacheKeyID == "default" {
		cacheKeyID = filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(transcriptPath))))
	}
	cachePath := core.TranscriptCachePath(cacheKeyID)

	sig, _, err := statFileSig(transcriptPath)
	if err != nil {
		if os.IsNotExist(err) {
			transcriptMemCache.Delete(cachePath)
			_ = os.Remove(cachePath)
		}
		if os.IsNotExist(err) || os.IsPermission(err) {
			empty.DaemonPorts = scanTaskLogsPorts(convID)
			return empty, nil
		}
		return empty, nil
	}
	if sig.Size == 0 {
		transcriptMemCache.Delete(cachePath)
		_ = os.Remove(cachePath)
		empty.DaemonPorts = scanTaskLogsPorts(convID)
		return empty, nil
	}

	cached, haveCache := loadTranscriptCache(cachePath)

	// 1. Ultra-fast <0.1ms stat() hit when transcript file is unchanged.
	if haveCache &&
		cached.Version == transcriptCacheVersion &&
		cached.Inode == sig.Inode &&
		cached.Size == sig.Size &&
		cached.MtimeNs == sig.MtimeNs &&
		cached.CommittedOffset <= sig.Size {
		return buildTranscriptSummary(&cached, convID, status, thresholdPct), nil
	}

	f, err := os.Open(transcriptPath)
	if err != nil {
		if haveCache {
			return buildTranscriptSummary(&cached, convID, status, thresholdPct), nil
		}
		return empty, nil
	}
	defer f.Close()

	// 2. Incremental append fast-path when file grew (or mtime bumped) with matching head64 & tail64 anchors.
	if haveCache &&
		cached.Version == transcriptCacheVersion &&
		cached.Inode == sig.Inode &&
		sig.Size >= cached.CommittedOffset &&
		cached.CommittedOffset > 0 &&
		(sig.Size-cached.CommittedOffset) <= maxAppendDeltaBytes {

		headNow := readHexAnchor(f, 0, minInt64(anchorWindowBytes, cached.CommittedOffset))
		tailStart := cached.CommittedOffset - anchorWindowBytes
		if tailStart < 0 {
			tailStart = 0
		}
		tailNow := readHexAnchor(f, tailStart, cached.CommittedOffset-tailStart)

		if headNow == cached.Head64 && tailNow == cached.Tail64 {
			deltaBytes := sig.Size - cached.CommittedOffset
			if deltaBytes == 0 {
				cached.Size = sig.Size
				cached.MtimeNs = sig.MtimeNs
				saveTranscriptCache(cachePath, &cached)
				return buildTranscriptSummary(&cached, convID, status, thresholdPct), nil
			}

			buf := make([]byte, deltaBytes)
			n, rerr := f.ReadAt(buf, cached.CommittedOffset)
			if rerr == nil || rerr == io.EOF {
				buf = buf[:n]
				lastNL := bytes.LastIndexByte(buf, '\n')
				if lastNL < 0 {
					// Only partial trailing bytes without newline so far: keep CommittedOffset unchanged!
					cached.Size = sig.Size
					cached.MtimeNs = sig.MtimeNs
					saveTranscriptCache(cachePath, &cached)
					return buildTranscriptSummary(&cached, convID, status, thresholdPct), nil
				}

				completeChunk := buf[:lastNL+1]
				parseTranscriptLines(&cached, completeChunk, false)
				cached.CommittedOffset += int64(lastNL + 1)
				cached.Size = sig.Size
				cached.MtimeNs = sig.MtimeNs
				cached.Head64 = readHexAnchor(f, 0, minInt64(anchorWindowBytes, cached.CommittedOffset))
				newTailStart := cached.CommittedOffset - anchorWindowBytes
				if newTailStart < 0 {
					newTailStart = 0
				}
				cached.Tail64 = readHexAnchor(f, newTailStart, cached.CommittedOffset-newTailStart)

				saveTranscriptCache(cachePath, &cached)
				return buildTranscriptSummary(&cached, convID, status, thresholdPct), nil
			}
		}
	}

	// 3. Cold start (or truncated/rotated transcript):
	//    If <= 256 KiB, parse from offset 0.
	//    If > 256 KiB, read first 4 KiB (for step_index: 0 created_at) + last 256 KiB tail window.
	fresh := newTranscriptCacheState()
	fresh.Inode = sig.Inode
	fresh.Size = sig.Size
	fresh.MtimeNs = sig.MtimeNs

	if sig.Size <= coldTailWindowBytes {
		buf := make([]byte, sig.Size)
		n, rerr := f.ReadAt(buf, 0)
		if rerr != nil && rerr != io.EOF {
			return empty, nil
		}
		buf = buf[:n]
		lastNL := bytes.LastIndexByte(buf, '\n')
		if lastNL >= 0 {
			parseTranscriptLines(&fresh, buf[:lastNL+1], false)
			fresh.CommittedOffset = int64(lastNL + 1)
		}
	} else {
		// Read first 4 KiB solely to grab step_index: 0 created_at (SessionStart).
		headBuf := make([]byte, coldHeadWindowBytes)
		hn, _ := f.ReadAt(headBuf, 0)
		headBuf = headBuf[:hn]
		if nl := bytes.LastIndexByte(headBuf, '\n'); nl >= 0 {
			parseSessionStartOnly(&fresh, headBuf[:nl+1])
		} else if len(headBuf) > 0 {
			// Even if step 0's content exceeded 4 KiB, extract created_at via lightweight scan!
			extractCreatedAtFallback(&fresh, headBuf)
		}

		// Seek to EOF - 256 KiB tail window.
		tailOffset := sig.Size - coldTailWindowBytes
		// Check byte right before tailOffset to know if tailOffset starts cleanly on a line boundary.
		startsCleanLine := false
		if tailOffset == 0 {
			startsCleanLine = true
		} else {
			var prev [1]byte
			if pn, _ := f.ReadAt(prev[:], tailOffset-1); pn == 1 && prev[0] == '\n' {
				startsCleanLine = true
			}
		}

		tailBuf := make([]byte, coldTailWindowBytes)
		tn, rerr := f.ReadAt(tailBuf, tailOffset)
		if rerr != nil && rerr != io.EOF {
			return empty, nil
		}
		tailBuf = tailBuf[:tn]

		lastNL := bytes.LastIndexByte(tailBuf, '\n')
		if lastNL >= 0 {
			validSlice := tailBuf[:lastNL+1]
			if !startsCleanLine {
				// Discard torn leading partial line up to first '\n'.
				if firstNL := bytes.IndexByte(validSlice, '\n'); firstNL >= 0 && firstNL+1 <= len(validSlice) {
					validSlice = validSlice[firstNL+1:]
				} else {
					validSlice = nil
				}
			}
			if len(validSlice) > 0 {
				parseTranscriptLines(&fresh, validSlice, true)
			}
			fresh.CommittedOffset = tailOffset + int64(lastNL+1)
		} else {
			fresh.CommittedOffset = tailOffset
		}
	}

	if fresh.CommittedOffset > 0 {
		fresh.Head64 = readHexAnchor(f, 0, minInt64(anchorWindowBytes, fresh.CommittedOffset))
		tailStart := fresh.CommittedOffset - anchorWindowBytes
		if tailStart < 0 {
			tailStart = 0
		}
		fresh.Tail64 = readHexAnchor(f, tailStart, fresh.CommittedOffset-tailStart)
	}

	saveTranscriptCache(cachePath, &fresh)
	return buildTranscriptSummary(&fresh, convID, status, thresholdPct), nil
}

func loadTranscriptCache(cachePath string) (transcriptCacheState, bool) {
	if cachePath == "" {
		return transcriptCacheState{}, false
	}
	csig, _, err := statFileSig(cachePath)
	if err != nil {
		transcriptMemCache.Delete(cachePath)
		return transcriptCacheState{}, false
	}
	if v, ok := transcriptMemCache.Load(cachePath); ok {
		mem := v.(transcriptMemEntry)
		if mem.cacheSig == csig {
			return cloneTranscriptCacheState(mem.state), true
		}
	}
	var st transcriptCacheState
	if err := core.ReadJSONSafe(cachePath, &st); err != nil {
		return transcriptCacheState{}, false
	}
	if st.ToolCounts == nil {
		st.ToolCounts = make(map[string]int)
	}
	if st.ToolErrors == nil {
		st.ToolErrors = make(map[string]int)
	}
	transcriptMemCache.Store(cachePath, transcriptMemEntry{
		cacheSig: csig,
		state:    cloneTranscriptCacheState(st),
	})
	return st, true
}

func saveTranscriptCache(cachePath string, st *transcriptCacheState) {
	if cachePath == "" || st == nil {
		return
	}
	if err := core.WriteJSONCompactAtomic(cachePath, st); err == nil {
		if csig, _, serr := statFileSig(cachePath); serr == nil {
			transcriptMemCache.Store(cachePath, transcriptMemEntry{
				cacheSig: csig,
				state:    cloneTranscriptCacheState(*st),
			})
		}
	}
}

func cloneTranscriptCacheState(in transcriptCacheState) transcriptCacheState {
	out := in
	if in.SessionStart != nil {
		t := *in.SessionStart
		out.SessionStart = &t
	}
	if in.LastStepTime != nil {
		t := *in.LastStepTime
		out.LastStepTime = &t
	}
	if len(in.PendingTools) > 0 {
		out.PendingTools = append([]core.ToolActivity(nil), in.PendingTools...)
	}
	if len(in.PendingDaemonChecks) > 0 {
		out.PendingDaemonChecks = append([]pendingDaemonMeta(nil), in.PendingDaemonChecks...)
	}
	if len(in.RecentTools) > 0 {
		out.RecentTools = append([]core.ToolActivity(nil), in.RecentTools...)
	}
	out.ToolCounts = make(map[string]int, len(in.ToolCounts))
	for k, v := range in.ToolCounts {
		out.ToolCounts[k] = v
	}
	out.ToolErrors = make(map[string]int, len(in.ToolErrors))
	for k, v := range in.ToolErrors {
		out.ToolErrors[k] = v
	}
	if len(in.UpdateSteps) > 0 {
		out.UpdateSteps = append([]core.StepItem(nil), in.UpdateSteps...)
	}
	if len(in.AttachedMediaURIs) > 0 {
		out.AttachedMediaURIs = append([]core.MediaRef(nil), in.AttachedMediaURIs...)
	}
	if len(in.TurnTokenHistory) > 0 {
		out.TurnTokenHistory = append([]int(nil), in.TurnTokenHistory...)
	}
	if len(in.RecentPositiveDeltas) > 0 {
		out.RecentPositiveDeltas = append([]int(nil), in.RecentPositiveDeltas...)
	}
	if in.LastHogCandidate != nil {
		hc := *in.LastHogCandidate
		out.LastHogCandidate = &hc
	}
	if len(in.TopTokenHogs) > 0 {
		out.TopTokenHogs = append([]core.TokenHogItem(nil), in.TopTokenHogs...)
	}
	if len(in.DetectedPorts) > 0 {
		out.DetectedPorts = append([]core.DaemonPort(nil), in.DetectedPorts...)
	}
	return out
}

func readHexAnchor(f *os.File, offset, length int64) string {
	if length <= 0 {
		return ""
	}
	buf := make([]byte, length)
	n, err := f.ReadAt(buf, offset)
	if err != nil && err != io.EOF {
		return ""
	}
	return hex.EncodeToString(buf[:n])
}

func parseSessionStartOnly(st *transcriptCacheState, chunk []byte) {
	for len(chunk) > 0 {
		nl := bytes.IndexByte(chunk, '\n')
		var line []byte
		if nl >= 0 {
			line = chunk[:nl]
			chunk = chunk[nl+1:]
		} else {
			line = chunk
			chunk = nil
		}
		line = bytes.TrimSpace(line)
		line = bytes.TrimPrefix(line, []byte{0xEF, 0xBB, 0xBF})
		if len(line) == 0 {
			continue
		}
		var step core.TranscriptStepLine
		if err := json.Unmarshal(line, &step); err == nil {
			if ts, ok := parseStepTimestamp(step.CreatedAt); ok {
				if st.SessionStart == nil || (step.StepIndex != nil && *step.StepIndex == 0) {
					st.SessionStart = &ts
					if step.StepIndex != nil && *step.StepIndex == 0 {
						return
					}
				}
			}
		}
	}
}

var reCreatedAtAttr = regexp.MustCompile(`"created_at"\s*:\s*"([^"]+)"`)

func extractCreatedAtFallback(st *transcriptCacheState, raw []byte) {
	if st.SessionStart != nil {
		return
	}
	if m := reCreatedAtAttr.FindSubmatch(raw); len(m) == 2 {
		if ts, ok := parseStepTimestamp(string(m[1])); ok {
			st.SessionStart = &ts
		}
	}
}

func parseStepTimestamp(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	if ts, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return ts, true
	}
	if ts, err := time.Parse(time.RFC3339, raw); err == nil {
		return ts, true
	}
	return time.Time{}, false
}

func parseTranscriptLines(st *transcriptCacheState, chunk []byte, isMidStreamWindow bool) {
	if st.ToolCounts == nil {
		st.ToolCounts = make(map[string]int)
	}
	if st.ToolErrors == nil {
		st.ToolErrors = make(map[string]int)
	}

	firstTokenSeen := st.PrevContextTokens > 0

	for len(chunk) > 0 {
		nl := bytes.IndexByte(chunk, '\n')
		if nl < 0 {
			break // Never parse partial trailing bytes.
		}
		line := bytes.TrimSpace(chunk[:nl])
		chunk = chunk[nl+1:]
		line = bytes.TrimPrefix(line, []byte{0xEF, 0xBB, 0xBF})
		if len(line) == 0 {
			continue
		}

		var step core.TranscriptStepLine
		if err := json.Unmarshal(line, &step); err != nil {
			continue
		}

		st.LinesParsed++
		stepIdx := st.LinesParsed - 1
		if step.StepIndex != nil {
			stepIdx = int(*step.StepIndex)
			if stepIdx > st.MaxStepIndex {
				st.MaxStepIndex = stepIdx
			}
		} else if stepIdx > st.MaxStepIndex {
			st.MaxStepIndex = stepIdx
		}

		stepTime, hasTime := parseStepTimestamp(step.CreatedAt)
		if hasTime {
			if st.SessionStart == nil || (step.StepIndex != nil && *step.StepIndex == 0) {
				tCopy := stepTime
				st.SessionStart = &tCopy
			}
		}

		// 1. Attached Media URIs
		for _, m := range step.Media {
			uri := strings.TrimSpace(m.URI)
			if uri == "" {
				continue
			}
			addMediaRef(st, core.MediaRef{
				StepIndex: stepIdx,
				MimeType:  m.MimeType,
				URI:       uri,
				CreatedAt: step.CreatedAt,
			})
			st.LastHogCandidate = &hogCandidate{
				StepIndex: stepIdx,
				Kind:      "media",
				Label:     filepath.Base(strings.TrimPrefix(uri, "file://")),
				Path:      strings.TrimPrefix(uri, "file://"),
			}
		}

		// Track prompt / system candidate for TopTokenHogs attribution.
		switch step.Type {
		case "USER_INPUT":
			flushPendingToolsAsDone(st)
			if len(step.Media) == 0 {
				preview := summarizePromptLabel(step.Content)
				st.LastHogCandidate = &hogCandidate{
					StepIndex: stepIdx,
					Kind:      "prompt",
					Label:     preview,
				}
			}
		case "SYSTEM_MESSAGE":
			if st.LastHogCandidate == nil {
				st.LastHogCandidate = &hogCandidate{
					StepIndex: stepIdx,
					Kind:      "system",
					Label:     "system message",
				}
			}
		}

		// 2. Token telemetry, TokPerSec, TurnTokenHistory, AvgTurnDelta, TopTokenHogs
		hasTokens := step.InputTokens != nil || step.CacheReadTokens != nil || step.OutputTokens != nil
		if hasTokens {
			inTok := uint64Val(step.InputTokens)
			cacheTok := uint64Val(step.CacheReadTokens)
			outTok := uint64Val(step.OutputTokens)
			ctxTok := inTok + cacheTok

			// Live TokPerSec from output generation duration.
			if outTok > 0 && hasTime && st.LastStepTime != nil {
				dt := stepTime.Sub(*st.LastStepTime).Seconds()
				if dt >= 0 && dt <= 300 {
					if dt < 0.5 {
						// RFC3339 timestamps in transcript.jsonl have 1-second resolution;
						// sub-second turns share the same second (dt == 0), so use 0.5s floor.
						dt = 0.5
					}
					instRate := float64(outTok) / dt
					if st.TokPerSec <= 0 {
						st.TokPerSec = math.Round(instRate*10) / 10
					} else {
						st.TokPerSec = math.Round((0.65*instRate+0.35*st.TokPerSec)*10) / 10
					}
				}
			}

			// Compute step-over-step context growth delta.
			delta := 0
			if !firstTokenSeen {
				firstTokenSeen = true
				if !isMidStreamWindow {
					delta = ctxTok
				}
			} else if ctxTok > st.PrevContextTokens {
				delta = ctxTok - st.PrevContextTokens
			}

			if ctxTok > 0 {
				st.PrevContextTokens = ctxTok
			}

			turnSparkVal := delta
			if outTok > turnSparkVal {
				turnSparkVal = outTok
			}
			if turnSparkVal > 0 {
				st.TurnTokenHistory = appendBoundedInt(st.TurnTokenHistory, turnSparkVal, maxTurnTokenHistory)
			}
			if delta > 0 {
				st.RecentPositiveDeltas = appendBoundedInt(st.RecentPositiveDeltas, delta, maxRecentTurnDeltas)
				recordTokenHog(st, stepIdx, delta+outTok)
			} else if outTok > 0 && !isMidStreamWindow {
				recordTokenHog(st, stepIdx, outTok)
			}
		}

		// 3. Tool calls on PLANNER_RESPONSE & tool completion on GENERIC
		if len(step.ToolCalls) > 0 {
			// Any previously unclosed pending tools from an earlier turn are superseded.
			flushPendingToolsAsDone(st)

			var startedPtr *time.Time
			if hasTime {
				tCopy := stepTime
				startedPtr = &tCopy
			}

			for idx, tc := range step.ToolCalls {
				name := strings.TrimSpace(tc.Name)
				if name == "" {
					continue
				}
				st.ToolCounts[name]++

				if name == "update_steps" {
					parseUpdateStepsToolCall(st, tc.Args)
				}
				if name == "manage_task" {
					handleManageTaskToolCall(st, tc.Args)
				}

				target, fullPath, lineNum := summarizeToolTarget(name, tc.Args)
				act := core.ToolActivity{
					ID:        fmt.Sprintf("%d-%d", stepIdx, idx),
					StepIndex: stepIdx,
					Name:      name,
					Target:    target,
					Line:      lineNum,
					Status:    "running",
					StartedAt: startedPtr,
				}
				if strings.EqualFold(step.Status, "ERROR") {
					act.Status = "error"
					act.Error = step.Error
					st.ToolErrors[name]++
				}
				st.PendingTools = append(st.PendingTools, act)

				// Track daemon / command ports from run_command arguments.
				isDaemon := false
				cmdSummary := target
				if name == "run_command" {
					isDaemon = extractArgBool(tc.Args, "IsDaemon", "isDaemon")
					cmdLine := extractArgString(tc.Args, "CommandLine", "command", "cmd")
					if isDaemon || looksLikeServerCommand(cmdLine) {
						ports := extractPortsFromText(cmdLine, cmdSummary, "", true)
						st.DetectedPorts = mergeDaemonPorts(st.DetectedPorts, ports)
					}
				}
				st.PendingDaemonChecks = append(st.PendingDaemonChecks, pendingDaemonMeta{
					CommandSummary: cmdSummary,
					IsDaemon:       isDaemon,
				})

				// Track image files read via read_file as attached media refs.
				if (name == "read_file" || name == "view_file") && fullPath != "" && isMediaExtension(fullPath) {
					addMediaRef(st, core.MediaRef{
						StepIndex: stepIdx,
						MimeType:  mimeFromExt(fullPath),
						URI:       "file://" + fullPath,
						CreatedAt: step.CreatedAt,
					})
				}

				// Update hog candidate to the richest tool call in this batch.
				label := name
				if target != "" {
					label = name + ": " + target
				}
				st.LastHogCandidate = &hogCandidate{
					StepIndex: stepIdx,
					Kind:      "tool",
					Label:     label,
					Path:      fullPath,
				}
			}
		} else if step.Type == "GENERIC" && len(st.PendingTools) > 0 {
			// Match FIFO with the oldest pending tool call from the preceding PLANNER_RESPONSE.
			act := st.PendingTools[0]
			st.PendingTools = st.PendingTools[1:]

			var dmeta pendingDaemonMeta
			if len(st.PendingDaemonChecks) > 0 {
				dmeta = st.PendingDaemonChecks[0]
				st.PendingDaemonChecks = st.PendingDaemonChecks[1:]
			}

			if strings.EqualFold(step.Status, "RUNNING") {
				// Still running; keep at head of PendingTools!
				st.PendingTools = append([]core.ToolActivity{act}, st.PendingTools...)
				st.PendingDaemonChecks = append([]pendingDaemonMeta{dmeta}, st.PendingDaemonChecks...)
			} else {
				act.Status = "done"
				if hasTime && act.StartedAt != nil {
					dur := stepTime.Sub(*act.StartedAt).Milliseconds()
					if dur >= 0 {
						act.DurationMs = dur
					}
				}

				exitCode, hasExit := resolveExitCode(&step, act.Name)
				if hasExit {
					act.ExitCode = &exitCode
				}
				if strings.EqualFold(step.Status, "ERROR") || step.Error != "" || (hasExit && exitCode != 0) {
					act.Status = "error"
					if step.Error != "" {
						act.Error = step.Error
					} else if hasExit && exitCode != 0 {
						act.Error = fmt.Sprintf("exit code %d", exitCode)
					}
					st.ToolErrors[act.Name]++
				}

				// Scan run_command output for bound localhost ports!
				if act.Name == "run_command" && step.Content != "" {
					ports := extractPortsFromText(step.Content, dmeta.CommandSummary, "", dmeta.IsDaemon)
					if len(ports) > 0 {
						st.DetectedPorts = mergeDaemonPorts(st.DetectedPorts, ports)
					}
				}

				appendRecentTool(st, act)
			}
		}

		if hasTime {
			tCopy := stepTime
			st.LastStepTime = &tCopy
		}
	}
}

func resolveExitCode(step *core.TranscriptStepLine, toolName string) (int, bool) {
	if step.ExitCode != nil {
		return int(*step.ExitCode), true
	}
	if toolName == "run_command" && step.Content != "" {
		if m := reExitCodeLine.FindStringSubmatch(step.Content); len(m) == 2 {
			if code, err := strconv.Atoi(m[1]); err == nil {
				return code, true
			}
		}
	}
	return 0, false
}

func flushPendingToolsAsDone(st *transcriptCacheState) {
	for _, act := range st.PendingTools {
		if act.Status == "running" {
			act.Status = "done"
		}
		appendRecentTool(st, act)
	}
	st.PendingTools = nil
	st.PendingDaemonChecks = nil
}

func appendRecentTool(st *transcriptCacheState, act core.ToolActivity) {
	st.RecentTools = append(st.RecentTools, act)
	if len(st.RecentTools) > maxRecentTools {
		st.RecentTools = append([]core.ToolActivity(nil), st.RecentTools[len(st.RecentTools)-maxRecentTools:]...)
	}
}

func addMediaRef(st *transcriptCacheState, ref core.MediaRef) {
	for _, existing := range st.AttachedMediaURIs {
		if existing.URI == ref.URI {
			return
		}
	}
	st.AttachedMediaURIs = append(st.AttachedMediaURIs, ref)
	if len(st.AttachedMediaURIs) > maxAttachedMediaRefs {
		st.AttachedMediaURIs = append([]core.MediaRef(nil), st.AttachedMediaURIs[len(st.AttachedMediaURIs)-maxAttachedMediaRefs:]...)
	}
}

func recordTokenHog(st *transcriptCacheState, fallbackStepIdx int, tokens int) {
	if tokens <= 0 {
		return
	}
	item := core.TokenHogItem{
		StepIndex: fallbackStepIdx,
		Kind:      "prompt",
		Label:     fmt.Sprintf("step #%d", fallbackStepIdx),
		Tokens:    tokens,
	}
	if st.LastHogCandidate != nil {
		item.StepIndex = st.LastHogCandidate.StepIndex
		item.Kind = st.LastHogCandidate.Kind
		item.Label = st.LastHogCandidate.Label
		item.Path = st.LastHogCandidate.Path
		st.LastHogCandidate = nil
	}

	// Update if same StepIndex+Label already recorded, else insert.
	updated := false
	for i := range st.TopTokenHogs {
		if st.TopTokenHogs[i].StepIndex == item.StepIndex && st.TopTokenHogs[i].Label == item.Label {
			if item.Tokens > st.TopTokenHogs[i].Tokens {
				st.TopTokenHogs[i].Tokens = item.Tokens
			}
			updated = true
			break
		}
	}
	if !updated {
		st.TopTokenHogs = append(st.TopTokenHogs, item)
	}
	sort.Slice(st.TopTokenHogs, func(i, j int) bool {
		if st.TopTokenHogs[i].Tokens != st.TopTokenHogs[j].Tokens {
			return st.TopTokenHogs[i].Tokens > st.TopTokenHogs[j].Tokens
		}
		return st.TopTokenHogs[i].StepIndex < st.TopTokenHogs[j].StepIndex
	})
	if len(st.TopTokenHogs) > maxTopTokenHogs {
		st.TopTokenHogs = append([]core.TokenHogItem(nil), st.TopTokenHogs[:maxTopTokenHogs]...)
	}
}

func parseUpdateStepsToolCall(st *transcriptCacheState, args map[string]any) {
	if len(args) == 0 {
		return
	}
	rawSteps, ok := args["steps"]
	if !ok || rawSteps == nil {
		return
	}

	var parsed []core.StepItem
	switch v := rawSteps.(type) {
	case string:
		// In compact transcript.jsonl, args values may be JSON-encoded strings!
		s := strings.TrimSpace(v)
		// Unwrap double-encoded string if needed.
		if strings.HasPrefix(s, `"`) {
			var inner string
			if err := json.Unmarshal([]byte(s), &inner); err == nil {
				s = strings.TrimSpace(inner)
			}
		}
		_ = json.Unmarshal([]byte(s), &parsed)
	default:
		if b, err := json.Marshal(v); err == nil {
			_ = json.Unmarshal(b, &parsed)
		}
	}

	if len(parsed) == 0 {
		return
	}

	done := 0
	for i := range parsed {
		parsed[i].Title = strings.TrimSpace(parsed[i].Title)
		parsed[i].Status = strings.ToLower(strings.TrimSpace(parsed[i].Status))
		if parsed[i].Status == "done" {
			done++
		}
	}
	st.UpdateSteps = parsed
	st.StepsDone = done
	st.StepsTotal = len(parsed)
}

func handleManageTaskToolCall(st *transcriptCacheState, args map[string]any) {
	action := strings.ToLower(extractArgString(args, "Action", "action"))
	if action != "kill" {
		return
	}
	taskID := extractArgString(args, "TaskId", "taskId", "task_id")
	if taskID == "" || len(st.DetectedPorts) == 0 {
		return
	}
	filtered := st.DetectedPorts[:0]
	for _, dp := range st.DetectedPorts {
		if dp.TaskID != taskID {
			filtered = append(filtered, dp)
		}
	}
	st.DetectedPorts = filtered
}

func summarizeToolTarget(name string, args map[string]any) (target string, fullPath string, lineNum int) {
	if len(args) == 0 {
		return "", "", 0
	}
	switch name {
	case "read_file", "edit_file", "write_file", "view_file", "delete_file":
		p := extractArgString(args, "Path", "path", "TargetFile", "FilePath", "file_path")
		line := extractArgInt(args, "StartLine", "startLine", "line", "Line")
		if p != "" {
			return filepath.Base(p), p, line
		}
	case "run_command":
		summary := extractArgString(args, "toolSummary", "Description", "description")
		cmd := extractArgString(args, "CommandLine", "command", "cmd")
		if summary != "" {
			return truncateSingleLine(summary, 42), "", 0
		}
		if cmd != "" {
			return truncateSingleLine(cmd, 42), "", 0
		}
	case "grep_search", "find_by_name", "list_dir":
		q := extractArgString(args, "Query", "query", "Pattern", "pattern")
		p := extractArgString(args, "SearchPath", "DirectoryPath", "Path", "path")
		if q != "" && p != "" {
			return truncateSingleLine(q+" in "+filepath.Base(p), 42), p, 0
		}
		if q != "" {
			return truncateSingleLine(q, 42), "", 0
		}
		if p != "" {
			return filepath.Base(p), p, 0
		}
	case "search_web":
		q := extractArgString(args, "query", "Query")
		return truncateSingleLine(q, 40), "", 0
	case "swarm":
		act := extractArgString(args, "action")
		worker := extractArgString(args, "name")
		if act != "" && worker != "" {
			return act + " " + worker, "", 0
		}
		return act, "", 0
	case "invoke_subagent":
		sub := extractArgString(args, "name", "subagent_name", "agent")
		return sub, "", 0
	case "manage_task":
		act := extractArgString(args, "Action", "action")
		tid := extractArgString(args, "TaskId", "taskId")
		if tid != "" {
			return strings.TrimSpace(act + " " + tid), "", 0
		}
		return act, "", 0
	default:
		if p := extractArgString(args, "Path", "path", "file", "uri", "url"); p != "" {
			return filepath.Base(p), p, 0
		}
		if q := extractArgString(args, "query", "name", "title"); q != "" {
			return truncateSingleLine(q, 36), "", 0
		}
	}
	return "", "", 0
}

func extractArgString(args map[string]any, keys ...string) string {
	for _, k := range keys {
		raw, ok := args[k]
		if !ok || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case string:
			s := strings.TrimSpace(v)
			if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
				var unq string
				if err := json.Unmarshal([]byte(s), &unq); err == nil {
					return strings.TrimSpace(unq)
				}
				if unq2, err := strconv.Unquote(s); err == nil {
					return strings.TrimSpace(unq2)
				}
			}
			if s != "" {
				return s
			}
		case float64:
			return strconv.FormatInt(int64(v), 10)
		case bool:
			return strconv.FormatBool(v)
		}
	}
	return ""
}

func extractArgInt(args map[string]any, keys ...string) int {
	for _, k := range keys {
		raw, ok := args[k]
		if !ok || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case float64:
			return int(v)
		case int:
			return v
		case string:
			s := extractArgString(args, k)
			if n, err := strconv.Atoi(s); err == nil {
				return n
			}
		}
	}
	return 0
}

func extractArgBool(args map[string]any, keys ...string) bool {
	for _, k := range keys {
		raw, ok := args[k]
		if !ok || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case bool:
			return v
		case string:
			s := strings.ToLower(extractArgString(args, k))
			if s == "true" || s == "1" {
				return true
			}
		}
	}
	return false
}

func summarizePromptLabel(content string) string {
	s := content
	if idx := strings.Index(s, "<USER_REQUEST>"); idx >= 0 {
		s = s[idx+len("<USER_REQUEST>"):]
		if end := strings.Index(s, "</USER_REQUEST>"); end >= 0 {
			s = s[:end]
		}
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "user prompt"
	}
	firstLine := strings.SplitN(s, "\n", 2)[0]
	return "prompt: " + truncateSingleLine(firstLine, 36)
}

func truncateSingleLine(s string, maxRunes int) string {
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if len(runes) <= maxRunes || maxRunes <= 1 {
		return s
	}
	return string(runes[:maxRunes-1]) + "…"
}

func looksLikeServerCommand(cmd string) bool {
	lower := strings.ToLower(cmd)
	keywords := []string{
		"npm run dev", "pnpm dev", "yarn dev", "bun dev",
		"vite", "next dev", "nuxt dev", "astro dev",
		"http.server", "uvicorn", "gunicorn", "flask run",
		"go run", "air", "webpack-dev-server", "localhost:", "127.0.0.1:", "--port",
	}
	for _, kw := range keywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func isMediaExtension(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".pdf", ".mp4", ".mov", ".mp3", ".wav":
		return true
	default:
		return false
	}
}

func mimeFromExt(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".pdf":
		return "application/pdf"
	case ".mp4":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	default:
		return "application/octet-stream"
	}
}

func buildTranscriptSummary(st *transcriptCacheState, convID string, status *core.StatusLineData, autoCompactPct float64) core.TranscriptSummary {
	now := time.Now().UTC()

	stepCount := st.LinesParsed
	if st.MaxStepIndex+1 > stepCount {
		stepCount = st.MaxStepIndex + 1
	}

	var sessionStart *time.Time
	var durSec int64
	if st.SessionStart != nil {
		t := *st.SessionStart
		sessionStart = &t
		if d := int64(now.Sub(t).Seconds()); d > 0 {
			durSec = d
		}
	}

	avgDelta := 0
	if len(st.RecentPositiveDeltas) > 0 {
		sum := 0
		for _, v := range st.RecentPositiveDeltas {
			sum += v
		}
		avgDelta = sum / len(st.RecentPositiveDeltas)
	}

	estTurns := estimateTurnsToCompact(st.PrevContextTokens, avgDelta, autoCompactPct, status)

	activeTools := make([]core.ToolActivity, len(st.PendingTools))
	copy(activeTools, st.PendingTools)
	// Update live DurationMs on active tools while running!
	for i := range activeTools {
		if activeTools[i].StartedAt != nil && activeTools[i].DurationMs == 0 {
			if d := now.Sub(*activeTools[i].StartedAt).Milliseconds(); d > 0 {
				activeTools[i].DurationMs = d
			}
		}
	}

	recentTools := make([]core.ToolActivity, len(st.RecentTools))
	copy(recentTools, st.RecentTools)

	toolCounts := make(map[string]int, len(st.ToolCounts))
	for k, v := range st.ToolCounts {
		toolCounts[k] = v
	}
	toolErrors := make(map[string]int, len(st.ToolErrors))
	for k, v := range st.ToolErrors {
		toolErrors[k] = v
	}

	updateSteps := make([]core.StepItem, len(st.UpdateSteps))
	copy(updateSteps, st.UpdateSteps)

	mediaURIs := make([]core.MediaRef, len(st.AttachedMediaURIs))
	copy(mediaURIs, st.AttachedMediaURIs)

	turnHist := make([]int, len(st.TurnTokenHistory))
	copy(turnHist, st.TurnTokenHistory)

	hogs := make([]core.TokenHogItem, len(st.TopTokenHogs))
	copy(hogs, st.TopTokenHogs)

	ports := mergeDaemonPorts(st.DetectedPorts, scanTaskLogsPorts(convID))

	return core.TranscriptSummary{
		StepCount:               stepCount,
		SessionStart:            sessionStart,
		DurationSeconds:         durSec,
		ActiveTools:             activeTools,
		RecentTools:             recentTools,
		ToolCounts:              toolCounts,
		ToolErrors:              toolErrors,
		UpdateSteps:             updateSteps,
		StepsDone:               st.StepsDone,
		StepsTotal:              st.StepsTotal,
		AttachedMediaURIs:       mediaURIs,
		TokPerSec:               st.TokPerSec,
		TurnTokenHistory:        turnHist,
		AvgTurnDelta:            avgDelta,
		AutoCompactThresholdPct: autoCompactPct,
		EstTurnsToCompact:       estTurns,
		TopTokenHogs:            hogs,
		DaemonPorts:             ports,
	}
}

func estimateTurnsToCompact(prevTranscriptTokens, avgDelta int, thresholdPct float64, status *core.StatusLineData) int {
	if avgDelta <= 0 || thresholdPct <= 0 {
		return -1
	}

	windowSize := 0
	usedTokens := prevTranscriptTokens

	if status != nil && status.ContextWindow != nil {
		cw := status.ContextWindow
		if cw.ContextWindowSize > 0 {
			windowSize = cw.ContextWindowSize
		}
		if cw.CurrentUsage != nil {
			u := cw.CurrentUsage
			live := u.InputTokens + u.CacheReadInputTokens + u.CacheCreationInputTokens + u.OutputTokens
			if live > 0 {
				usedTokens = live
			}
		} else if cw.UsedPercentage != nil && windowSize > 0 {
			usedTokens = int((*cw.UsedPercentage / 100.0) * float64(windowSize))
		}
		if windowSize == 0 && cw.UsedPercentage != nil && *cw.UsedPercentage > 0.1 && usedTokens > 0 {
			windowSize = int(float64(usedTokens) / (*cw.UsedPercentage / 100.0))
		}
	}

	if windowSize <= 0 {
		return -1
	}

	compactCeiling := int((thresholdPct / 100.0) * float64(windowSize))
	if usedTokens >= compactCeiling {
		return 0
	}
	remaining := compactCeiling - usedTokens
	return (remaining + avgDelta - 1) / avgDelta
}

func uint64Val(p *uint64) int {
	if p == nil {
		return 0
	}
	return int(*p)
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func appendBoundedInt(slice []int, val int, capMax int) []int {
	slice = append(slice, val)
	if len(slice) > capMax {
		slice = append([]int(nil), slice[len(slice)-capMax:]...)
	}
	return slice
}
