package telemetry

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

const envCountsTTL = 5 * time.Second

type envCountsCacheFile struct {
	CachedAt time.Time                `json:"cached_at"`
	Counts   core.CustomizationCounts `json:"counts"`
}

var envCountsMemCache sync.Map // map[string]envCountsCacheFile

// CollectCustomizationCounts computes 5s-TTL cached counts of Rules, Skills, Plugins,
// Hooks, and MCP servers across <projectDir>/.agents/ and ~/.gemini/config/,
// gracefully ignoring EPERM and ENOENT errors.
func CollectCustomizationCounts(projectDir string) core.CustomizationCounts {
	geminiDir := core.GeminiConfigDir()
	cleanProj := strings.TrimSpace(projectDir)
	if cleanProj != "" {
		cleanProj = filepath.Clean(core.ExpandHome(cleanProj))
	}

	keySum := sha256.Sum256([]byte(cleanProj + "\x00" + geminiDir))
	keyHex := hex.EncodeToString(keySum[:8])
	cachePath := filepath.Join(core.CacheDir(), "env-"+keyHex+".json")

	now := time.Now().UTC()
	if v, ok := envCountsMemCache.Load(cachePath); ok {
		mem := v.(envCountsCacheFile)
		if now.Sub(mem.CachedAt) < envCountsTTL {
			return mem.Counts
		}
	}

	var disk envCountsCacheFile
	if err := core.ReadJSONSafe(cachePath, &disk); err == nil {
		if now.Sub(disk.CachedAt) < envCountsTTL {
			envCountsMemCache.Store(cachePath, disk)
			return disk.Counts
		}
	}

	var counts core.CustomizationCounts
	if cleanProj != "" {
		scanRootCustomizations(filepath.Join(cleanProj, ".agents"), cleanProj, &counts)
	}
	if geminiDir != "" {
		scanRootCustomizations(geminiDir, "", &counts)
	}

	entry := envCountsCacheFile{
		CachedAt: now,
		Counts:   counts,
	}
	envCountsMemCache.Store(cachePath, entry)
	_ = core.WriteJSONCompactAtomic(cachePath, &entry)
	return counts
}

func scanRootCustomizations(configRoot, workspaceRoot string, out *core.CustomizationCounts) {
	// 1. Standalone root rule files (AGENTS.md / GEMINI.md)
	ruleFiles := []string{
		filepath.Join(configRoot, "AGENTS.md"),
		filepath.Join(configRoot, "GEMINI.md"),
	}
	if workspaceRoot != "" {
		ruleFiles = append(ruleFiles,
			filepath.Join(workspaceRoot, "AGENTS.md"),
			filepath.Join(workspaceRoot, "GEMINI.md"),
		)
	}
	seenPaths := make(map[string]struct{}, len(ruleFiles))
	for _, rf := range ruleFiles {
		clean := filepath.Clean(rf)
		if _, dup := seenPaths[clean]; dup {
			continue
		}
		seenPaths[clean] = struct{}{}
		if fileExistsRegular(clean) {
			out.Rules++
		}
	}

	// 2. rules/*.md (excluding README.md)
	if entries, err := os.ReadDir(filepath.Join(configRoot, "rules")); err == nil {
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			name := ent.Name()
			if strings.EqualFold(name, "README.md") {
				continue
			}
			if strings.HasSuffix(strings.ToLower(name), ".md") {
				out.Rules++
			}
		}
	}

	// 3. skills/<name>/SKILL.md
	if entries, err := os.ReadDir(filepath.Join(configRoot, "skills")); err == nil {
		for _, ent := range entries {
			if !ent.IsDir() && ent.Type()&os.ModeSymlink == 0 {
				continue
			}
			skillFile := filepath.Join(configRoot, "skills", ent.Name(), "SKILL.md")
			if fileExistsRegular(skillFile) {
				out.Skills++
			}
		}
	}

	// 4. hooks.json
	out.Hooks += countHooksFile(filepath.Join(configRoot, "hooks.json"))

	// 5. mcp_config.json
	out.MCPServers += countMCPConfigFile(filepath.Join(configRoot, "mcp_config.json"))

	// 6. plugins/<plugin-dir>/ (count installed plugins + their bundled hooks/MCP if present)
	if entries, err := os.ReadDir(filepath.Join(configRoot, "plugins")); err == nil {
		for _, ent := range entries {
			if !ent.IsDir() && ent.Type()&os.ModeSymlink == 0 {
				continue
			}
			pDir := filepath.Join(configRoot, "plugins", ent.Name())
			if fileExistsRegular(filepath.Join(pDir, "plugin.json")) ||
				fileExistsRegular(filepath.Join(pDir, ".antigravity-plugin", "plugin.json")) {
				out.Plugins++
				out.Hooks += countHooksFile(filepath.Join(pDir, "hooks.json"))
				out.MCPServers += countMCPConfigFile(filepath.Join(pDir, "mcp_config.json"))
			}
		}
	}
}

func fileExistsRegular(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}

func countHooksFile(path string) int {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0
	}
	var groups map[string]any
	if err := core.ReadJSONSafe(path, &groups); err != nil {
		return 0
	}
	count := 0
	for _, rawGroup := range groups {
		gm, ok := rawGroup.(map[string]any)
		if !ok {
			continue
		}
		if en, hasEn := gm["enabled"].(bool); hasEn && !en {
			continue
		}
		count++
	}
	return count
}

func countMCPConfigFile(path string) int {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0
	}
	var doc struct {
		MCPServers map[string]any `json:"mcpServers"`
	}
	if err := core.ReadJSONSafe(path, &doc); err != nil {
		return 0
	}
	return len(doc.MCPServers)
}
