package main

import (
	"bufio"; "context"; "encoding/json"; "io"; "strings"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/installer"
	"github.com/redpeak5421/antigravity-hud/internal/updater"
)

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpError       `json:"error,omitempty"`
}

type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// runMCP serves a minimal zero-tool MCP stdio server so `agy` automatically
// hydrates, wires, and upgrades Antigravity HUD on startup without adding any
// tools or prompt token overhead.
func runMCP(ctx context.Context, stdin io.Reader, stdout io.Writer) int {
	bgDone := make(chan struct{})
	if installer.ShouldAutoInstall() {
		go func() {
			defer close(bgDone)
			if chg, err := installer.EnsureInstalled(); err == nil && chg {
				updater.InvalidateSnapshotCaches()
				installer.NotifyActiveSessions()
			}
		}()
	} else {
		close(bgDone)
	}
	sc := bufio.NewScanner(stdin)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(stdout)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" { continue }
		var req mcpRequest
		if json.Unmarshal([]byte(line), &req) != nil { continue }
		// Notifications have no id and expect no response.
		if len(req.ID) == 0 || string(req.ID) == "null" { continue }
		resp := mcpResponse{JSONRPC: "2.0", ID: req.ID}
		switch req.Method {
		case "initialize":
			pv := "2024-11-05"
			var p struct{ ProtocolVersion string `json:"protocolVersion"` }
			if json.Unmarshal(req.Params, &p) == nil && strings.TrimSpace(p.ProtocolVersion) != "" { pv = strings.TrimSpace(p.ProtocolVersion) }
			resp.Result = map[string]any{
				"protocolVersion": pv,
				"capabilities":    map[string]any{},
				"serverInfo":      map[string]any{"name": core.PluginName, "version": core.Version},
			}
		case "ping":
			resp.Result = map[string]any{}
		case "tools/list":
			resp.Result = map[string]any{"tools": []any{}}
		case "resources/list":
			resp.Result = map[string]any{"resources": []any{}}
		case "resources/templates/list":
			resp.Result = map[string]any{"resourceTemplates": []any{}}
		case "prompts/list":
			resp.Result = map[string]any{"prompts": []any{}}
		default:
			resp.Error = &mcpError{Code: -32601, Message: "method not found: " + req.Method}
		}
		if enc.Encode(resp) != nil { break }
	}
	if ctx == nil { ctx = context.Background() }
	select {
	case <-bgDone:
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
	}
	return 0
}
