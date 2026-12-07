package telemetry

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

const swarmBoardTailBytes = 32 * 1024 // 32 KiB tail read on board.jsonl

type swarmMemCacheEntry struct {
	membersSig fileSig
	planSig    fileSig
	boardSig   fileSig
	summary    core.SwarmSummary
}

var swarmMemCache sync.Map // map[string]swarmMemCacheEntry

// ReadSwarmSummary passively inspects <BrainDir(convID)>/.system_generated/swarm/
// (`members.json`, `plan.json`, and the tail of `board.jsonl`) into core.SwarmSummary.
// Missing or permission-denied directories gracefully return SwarmSummary{Active: false}.
func ReadSwarmSummary(convID string) core.SwarmSummary {
	if core.IsEphemeralSessionID(convID) {
		return core.SwarmSummary{}
	}

	swarmDir := core.SwarmDir(convID)
	membersPath := filepath.Join(swarmDir, "members.json")
	planPath := filepath.Join(swarmDir, "plan.json")
	boardPath := filepath.Join(swarmDir, "board.jsonl")

	membersSig, _, mErr := statFileSig(membersPath)
	planSig, _, pErr := statFileSig(planPath)
	boardSig, _, bErr := statFileSig(boardPath)

	if mErr != nil && pErr != nil && bErr != nil {
		return core.SwarmSummary{}
	}

	if v, ok := swarmMemCache.Load(swarmDir); ok {
		cached := v.(swarmMemCacheEntry)
		if cached.membersSig == membersSig && cached.planSig == planSig && cached.boardSig == boardSig {
			return cloneSwarmSummary(cached.summary)
		}
	}

	var roster core.SwarmRosterFile
	hasRoster := mErr == nil && core.ReadJSONSafe(membersPath, &roster) == nil

	var plan core.SwarmPlanFile
	hasPlan := pErr == nil && core.ReadJSONSafe(planPath, &plan) == nil

	boardMessages, maxSeq, doneAgents, briefTimes := readSwarmBoardTail(boardPath, boardSig.Size)

	if !hasRoster && !hasPlan && maxSeq == 0 {
		return core.SwarmSummary{}
	}

	out := core.SwarmSummary{
		Active:         true,
		Title:          strings.TrimSpace(roster.Title),
		RecentBoardSeq: maxSeq,
		RecentMessages: boardMessages,
	}

	if hasPlan {
		if out.Title == "" {
			out.Title = strings.TrimSpace(plan.Goal.Title)
		}
		if strings.TrimSpace(plan.Goal.Line) != "" {
			out.Goal = strings.TrimSpace(plan.Goal.Line)
		} else {
			out.Goal = strings.TrimSpace(plan.Goal.Title)
		}
	}

	now := time.Now()
	if hasRoster && len(roster.Members) > 0 {
		workers := make([]core.SwarmWorkerStatus, 0, len(roster.Members))
		for name, m := range roster.Members {
			model := strings.TrimSpace(m.AppliedModel)
			if model == "" {
				model = strings.TrimSpace(m.DesiredModel)
			}
			state := normalizeSwarmState(m.DesiredState, doneAgents[name])
			if state == "killed" {
				continue
			}

			switch state {
			case "working":
				out.WorkingCount++
			case "waiting":
				out.WaitingCount++
			case "done":
				out.DoneCount++
			}

			var elapsed int64
			if bt, ok := briefTimes[name]; ok {
				if d := int64(now.Sub(bt).Seconds()); d > 0 {
					elapsed = d
				}
			}

			task := ""
			if hasPlan && plan.Tasks != nil {
				task = strings.TrimSpace(plan.Tasks[name])
			}

			workers = append(workers, core.SwarmWorkerStatus{
				Name:           name,
				Role:           m.Role,
				Model:          model,
				State:          state,
				WorkspaceMode:  m.WorkspaceMode,
				ConversationID: m.ConversationID,
				LastReadSeq:    m.LastReadSeq,
				Task:           task,
				ElapsedSeconds: elapsed,
			})
		}
		if len(workers) == 0 {
			empty := core.SwarmSummary{}
			swarmMemCache.Store(swarmDir, swarmMemCacheEntry{
				membersSig: membersSig,
				planSig:    planSig,
				boardSig:   boardSig,
				summary:    empty,
			})
			return empty
		}
		sort.Slice(workers, func(i, j int) bool {
			ri := swarmWorkerSortRank(workers[i])
			rj := swarmWorkerSortRank(workers[j])
			if ri != rj {
				return ri < rj
			}
			return workers[i].Name < workers[j].Name
		})
		out.Workers = workers
	}

	swarmMemCache.Store(swarmDir, swarmMemCacheEntry{
		membersSig: membersSig,
		planSig:    planSig,
		boardSig:   boardSig,
		summary:    cloneSwarmSummary(out),
	})

	return out
}

func swarmWorkerSortRank(w core.SwarmWorkerStatus) int {
	if w.Name == "coordinator" || strings.EqualFold(strings.TrimSpace(w.Role), "coordinator") {
		return 0
	}
	switch w.State {
	case "working":
		return 1
	case "waiting":
		return 2
	case "done":
		return 3
	case "stopped":
		return 4
	default:
		return 5
	}
}

func normalizeSwarmState(desired string, reportedDone bool) string {
	s := strings.ToLower(strings.TrimSpace(desired))
	switch s {
	case "killed":
		return "killed"
	case "stopped":
		if reportedDone {
			return "done"
		}
		return "stopped"
	case "working":
		return "working"
	case "done":
		return "done"
	case "waiting", "":
		if reportedDone {
			return "done"
		}
		return "waiting"
	default:
		if reportedDone {
			return "done"
		}
		return s
	}
}

func readSwarmBoardTail(boardPath string, size int64) (recent []core.SwarmBoardPreview, maxSeq int, doneAgents map[string]bool, briefTimes map[string]time.Time) {
	doneAgents = make(map[string]bool)
	briefTimes = make(map[string]time.Time)
	if size <= 0 {
		return nil, 0, doneAgents, briefTimes
	}

	f, err := os.Open(boardPath)
	if err != nil {
		return nil, 0, doneAgents, briefTimes
	}
	defer f.Close()

	offset := int64(0)
	startsClean := true
	if size > swarmBoardTailBytes {
		offset = size - swarmBoardTailBytes
		startsClean = false
		var prev [1]byte
		if n, _ := f.ReadAt(prev[:], offset-1); n == 1 && prev[0] == '\n' {
			startsClean = true
		}
	}

	buf := make([]byte, size-offset)
	n, err := f.ReadAt(buf, offset)
	if err != nil && err != io.EOF {
		return nil, 0, doneAgents, briefTimes
	}
	buf = buf[:n]

	lastNL := bytes.LastIndexByte(buf, '\n')
	if lastNL < 0 {
		return nil, 0, doneAgents, briefTimes
	}
	valid := buf[:lastNL+1]
	if !startsClean {
		if firstNL := bytes.IndexByte(valid, '\n'); firstNL >= 0 && firstNL+1 <= len(valid) {
			valid = valid[firstNL+1:]
		} else {
			return nil, 0, doneAgents, briefTimes
		}
	}

	var previews []core.SwarmBoardPreview
	for len(valid) > 0 {
		nl := bytes.IndexByte(valid, '\n')
		if nl < 0 {
			break
		}
		rawLine := bytes.TrimSpace(valid[:nl])
		valid = valid[nl+1:]
		if len(rawLine) == 0 {
			continue
		}

		var msg core.SwarmBoardLine
		if err := json.Unmarshal(rawLine, &msg); err != nil {
			continue
		}
		if msg.Seq > maxSeq {
			maxSeq = msg.Seq
		}

		lowerText := strings.ToLower(msg.Text)
		isDone := strings.Contains(lowerText, "[done]")
		if isDone && msg.Agent != "" {
			doneAgents[msg.Agent] = true
		}

		// Extract brief target `@worker` timestamp for elapsed calculations.
		if msg.Kind == "brief" && strings.HasPrefix(strings.TrimSpace(msg.Text), "@") {
			fields := strings.Fields(msg.Text)
			if len(fields) > 0 {
				target := strings.TrimPrefix(fields[0], "@")
				if ts, ok := parseSwarmBoardTime(msg.Time); ok && target != "" {
					briefTimes[target] = ts
				}
			}
		}

		previews = append(previews, core.SwarmBoardPreview{
			Seq:    msg.Seq,
			Agent:  msg.Agent,
			Text:   truncateSingleLine(msg.Text, 120),
			Time:   msg.Time,
			IsDone: isDone,
		})
	}

	const maxBoardPreviews = 8
	if len(previews) > maxBoardPreviews {
		previews = append([]core.SwarmBoardPreview(nil), previews[len(previews)-maxBoardPreviews:]...)
	}
	return previews, maxSeq, doneAgents, briefTimes
}

func parseSwarmBoardTime(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	if ts, err := time.ParseInLocation("2006-01-02 15:04:05", raw, time.Local); err == nil {
		return ts, true
	}
	if ts, err := time.Parse(time.RFC3339, raw); err == nil {
		return ts, true
	}
	return time.Time{}, false
}

func cloneSwarmSummary(in core.SwarmSummary) core.SwarmSummary {
	out := in
	if len(in.Workers) > 0 {
		out.Workers = append([]core.SwarmWorkerStatus(nil), in.Workers...)
	}
	if len(in.RecentMessages) > 0 {
		out.RecentMessages = append([]core.SwarmBoardPreview(nil), in.RecentMessages...)
	}
	return out
}
