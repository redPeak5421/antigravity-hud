package telemetry

import (
	"fmt"
	"io"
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

var (
	reURLPort    = regexp.MustCompile(`(?i)https?://(?:localhost|127\.0\.0\.1|0\.0\.0\.0|\[::1\]):(\d{2,5})`)
	reHostPort   = regexp.MustCompile(`(?i)\b(?:localhost|127\.0\.0\.1|0\.0\.0\.0):(\d{2,5})\b`)
	reListenPort = regexp.MustCompile(`(?i)(?:listening\s+on|serving\s+(?:at|on)|bound\s+to|started\s+on|port)\s*(?:port\s*)?:?(\d{3,5})\b`)
	reFlagPort   = regexp.MustCompile(`(?i)(?:--port(?:=|\s+)|-p\s+|\bPORT=)(\d{2,5})\b`)
	reColonPort  = regexp.MustCompile(`(?:^|[\s"'(])(?::)(\d{4,5})\b`)
	reHTTPServer = regexp.MustCompile(`(?i)http\.server\s+(\d{3,5})\b`)
	reTaskID     = regexp.MustCompile(`(?i)\btask(?:_id|Id|\s+id)?[\s":=]+([a-zA-Z0-9_-]{4,64})`)
	rePID        = regexp.MustCompile(`(?i)\bpid[\s":=]+(\d{2,7})\b`)
)

type taskPortsCacheEntry struct {
	dirMtimeNs int64
	checkedAt  time.Time
	ports      []core.DaemonPort
}

var taskPortsMemCache sync.Map // map[string]taskPortsCacheEntry

func excludedLSPort() int {
	addr := strings.TrimSpace(os.Getenv("ANTIGRAVITY_LS_ADDRESS"))
	if addr == "" {
		return 0
	}
	idx := strings.LastIndexByte(addr, ':')
	if idx < 0 || idx+1 >= len(addr) {
		return 0
	}
	p, err := strconv.Atoi(addr[idx+1:])
	if err != nil {
		return 0
	}
	return p
}

func validPort(raw string, allowPrivileged bool, excludePort int) (int, bool) {
	p, err := strconv.Atoi(raw)
	if err != nil {
		return 0, false
	}
	minPort := 1024
	if allowPrivileged {
		minPort = 80
	}
	if p < minPort || p > 65535 || p == excludePort {
		return 0, false
	}
	return p, true
}

// extractPortsFromText extracts localhost dev-server ports from a command line or task output.
func extractPortsFromText(text, cmdSummary, defaultTaskID string, allowBareColon bool) []core.DaemonPort {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	exclude := excludedLSPort()
	found := make(map[int]core.DaemonPort)

	taskID := defaultTaskID
	if taskID == "" {
		if m := reTaskID.FindStringSubmatch(text); len(m) == 2 {
			taskID = m[1]
		}
	}
	pid := 0
	if m := rePID.FindStringSubmatch(text); len(m) == 2 {
		if v, err := strconv.Atoi(m[1]); err == nil {
			pid = v
		}
	}

	addPort := func(raw string, allowPriv bool) {
		p, ok := validPort(raw, allowPriv, exclude)
		if !ok {
			return
		}
		if _, exists := found[p]; exists {
			return
		}
		found[p] = core.DaemonPort{
			TaskID:  taskID,
			Port:    p,
			URL:     fmt.Sprintf("http://localhost:%d", p),
			Command: cmdSummary,
			PID:     pid,
		}
	}

	for _, m := range reURLPort.FindAllStringSubmatch(text, -1) {
		addPort(m[1], true)
	}
	for _, m := range reHostPort.FindAllStringSubmatch(text, -1) {
		addPort(m[1], true)
	}
	for _, m := range reListenPort.FindAllStringSubmatch(text, -1) {
		addPort(m[1], false)
	}
	for _, m := range reFlagPort.FindAllStringSubmatch(text, -1) {
		addPort(m[1], true)
	}
	for _, m := range reHTTPServer.FindAllStringSubmatch(text, -1) {
		addPort(m[1], false)
	}
	if allowBareColon {
		for _, m := range reColonPort.FindAllStringSubmatch(text, -1) {
			addPort(m[1], false)
		}
	}

	if len(found) == 0 {
		return nil
	}
	out := make([]core.DaemonPort, 0, len(found))
	for _, dp := range found {
		out = append(out, dp)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Port < out[j].Port
	})
	return out
}

// scanTaskLogsPorts scans <BrainDir(convID)>/.system_generated/tasks/ with mtime/TTL caching.
func scanTaskLogsPorts(convID string) []core.DaemonPort {
	if strings.TrimSpace(convID) == "" || convID == "default" {
		return nil
	}
	tasksDir := filepath.Join(core.BrainDir(convID), ".system_generated", "tasks")
	sig, _, err := statFileSig(tasksDir)
	if err != nil {
		return nil
	}

	now := time.Now()
	if v, ok := taskPortsMemCache.Load(tasksDir); ok {
		cached := v.(taskPortsCacheEntry)
		if cached.dirMtimeNs == sig.MtimeNs && now.Sub(cached.checkedAt) < 2*time.Second {
			return cloneDaemonPorts(cached.ports)
		}
	}

	entries, err := os.ReadDir(tasksDir)
	if err != nil {
		return nil
	}

	byPort := make(map[int]core.DaemonPort)
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".log" && ext != ".txt" && ext != ".json" && ext != ".out" {
			continue
		}
		taskID := strings.TrimSuffix(name, filepath.Ext(name))
		fullPath := filepath.Join(tasksDir, name)
		tailText := readBoundedTailString(fullPath, 8192)
		if tailText == "" {
			continue
		}
		// Skip explicitly terminated task metadata if JSON indicates exited/killed.
		lower := strings.ToLower(tailText)
		if ext == ".json" && (strings.Contains(lower, `"status":"killed"`) || strings.Contains(lower, `"status": "killed"`)) {
			continue
		}
		for _, dp := range extractPortsFromText(tailText, "", taskID, true) {
			if existing, ok := byPort[dp.Port]; ok {
				if existing.TaskID == "" {
					existing.TaskID = dp.TaskID
				}
				if existing.PID == 0 {
					existing.PID = dp.PID
				}
				if existing.Command == "" {
					existing.Command = dp.Command
				}
				byPort[dp.Port] = existing
			} else {
				byPort[dp.Port] = dp
			}
		}
	}

	ports := make([]core.DaemonPort, 0, len(byPort))
	for _, dp := range byPort {
		ports = append(ports, dp)
	}
	sort.Slice(ports, func(i, j int) bool {
		return ports[i].Port < ports[j].Port
	})

	taskPortsMemCache.Store(tasksDir, taskPortsCacheEntry{
		dirMtimeNs: sig.MtimeNs,
		checkedAt:  now,
		ports:      cloneDaemonPorts(ports),
	})
	return ports
}

func readBoundedTailString(path string, maxBytes int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return ""
	}
	size := info.Size()
	start := int64(0)
	if size > maxBytes {
		start = size - maxBytes
	}
	buf := make([]byte, size-start)
	n, err := f.ReadAt(buf, start)
	if err != nil && err != io.EOF {
		return ""
	}
	return string(buf[:n])
}

func mergeDaemonPorts(a, b []core.DaemonPort) []core.DaemonPort {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	byPort := make(map[int]core.DaemonPort, len(a)+len(b))
	for _, p := range a {
		if p.Port > 0 {
			byPort[p.Port] = p
		}
	}
	for _, p := range b {
		if p.Port <= 0 {
			continue
		}
		if cur, ok := byPort[p.Port]; ok {
			if cur.TaskID == "" {
				cur.TaskID = p.TaskID
			}
			if cur.Command == "" {
				cur.Command = p.Command
			}
			if cur.PID == 0 {
				cur.PID = p.PID
			}
			if cur.URL == "" {
				cur.URL = p.URL
			}
			byPort[p.Port] = cur
		} else {
			byPort[p.Port] = p
		}
	}
	out := make([]core.DaemonPort, 0, len(byPort))
	for _, p := range byPort {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Port < out[j].Port
	})
	return out
}

func cloneDaemonPorts(in []core.DaemonPort) []core.DaemonPort {
	if len(in) == 0 {
		return nil
	}
	out := make([]core.DaemonPort, len(in))
	copy(out, in)
	return out
}
