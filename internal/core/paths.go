package core

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	PluginName   = "antigravity-hud"
	ActionScheme = "agy-hud"
)

// Version is the semantic version of the antigravity-hud binary.
// Release builds override this at link time via:
//
//	-ldflags "-X github.com/redpeak5421/antigravity-hud/internal/core.Version=X.Y.Z"
var Version = "0.1.0"

// HomeDir resolves the current user's home directory safely.
func HomeDir() string {
	if h := strings.TrimSpace(os.Getenv("HOME")); h != "" {
		return filepath.Clean(h)
	}
	if h, err := os.UserHomeDir(); err == nil && strings.TrimSpace(h) != "" {
		return filepath.Clean(h)
	}
	return "."
}

// AppDataDir resolves the Antigravity CLI app data directory
// ($ANTIGRAVITY_APP_DATA_DIR -> ~/.gemini/antigravity-cli).
func AppDataDir() string {
	if env := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR")); env != "" {
		return filepath.Clean(ExpandHome(env))
	}
	return filepath.Join(HomeDir(), ".gemini", "antigravity-cli")
}

// GeminiConfigDir resolves ~/.gemini/config (or $AGY_GEMINI_CONFIG_DIR override for tests).
func GeminiConfigDir() string {
	if env := strings.TrimSpace(os.Getenv("AGY_GEMINI_CONFIG_DIR")); env != "" {
		return filepath.Clean(ExpandHome(env))
	}
	return filepath.Join(HomeDir(), ".gemini", "config")
}

// SettingsJSONPath returns the path to ~/.gemini/antigravity-cli/settings.json.
func SettingsJSONPath() string {
	return filepath.Join(AppDataDir(), "settings.json")
}

// PluginInstallDir resolves the installed plugin root ($PLUGIN_ROOT -> ~/.gemini/config/plugins/antigravity-hud).
func PluginInstallDir() string {
	if env := strings.TrimSpace(os.Getenv("PLUGIN_ROOT")); env != "" {
		return filepath.Clean(ExpandHome(env))
	}
	return filepath.Join(GeminiConfigDir(), "plugins", PluginName)
}

// DataDir resolves the persistent plugin data directory:
// $AGY_HUD_DATA_DIR -> $PLUGIN_DATA -> ~/.gemini/config/plugin_data/antigravity-hud.
func DataDir() string {
	if env := strings.TrimSpace(os.Getenv("AGY_HUD_DATA_DIR")); env != "" {
		return filepath.Clean(ExpandHome(env))
	}
	if env := strings.TrimSpace(os.Getenv("PLUGIN_DATA")); env != "" {
		return filepath.Clean(ExpandHome(env))
	}
	return filepath.Join(GeminiConfigDir(), "plugin_data", PluginName)
}

// PrimaryUserConfigPath returns the canonical global user config file written by
// `antigravity-hud config`, `dashboard`, and `/hud` skills.
func PrimaryUserConfigPath() string {
	if env := strings.TrimSpace(os.Getenv("AGY_HUD_CONFIG")); env != "" {
		return filepath.Clean(ExpandHome(env))
	}
	return filepath.Join(DataDir(), "config.json")
}

// ConfigPaths returns ordered configuration file candidates from lowest to highest
// precedence so callers can layer overrides cleanly onto DefaultConfig():
//  1. <DataDir()>/config.json (~/.gemini/config/plugin_data/antigravity-hud/config.json)
//  2. <AppDataDir()>/hud/config.json (~/.gemini/antigravity-cli/hud/config.json)
//  3. <projectDir>/.agents/antigravity-hud.json (when projectDir is provided)
//  4. <projectDir>/.antigravity-hud.json (when projectDir is provided)
//  5. $AGY_HUD_CONFIG (explicit env override, highest priority)
func ConfigPaths(projectDir ...string) []string {
	paths := []string{
		filepath.Join(DataDir(), "config.json"),
		filepath.Join(AppDataDir(), "hud", "config.json"),
	}
	if len(projectDir) > 0 {
		if proj := strings.TrimSpace(projectDir[0]); proj != "" {
			cleanProj := filepath.Clean(ExpandHome(proj))
			paths = append(paths,
				filepath.Join(cleanProj, ".agents", "antigravity-hud.json"),
				filepath.Join(cleanProj, ".antigravity-hud.json"),
			)
		}
	}
	if env := strings.TrimSpace(os.Getenv("AGY_HUD_CONFIG")); env != "" {
		paths = append(paths, filepath.Clean(ExpandHome(env)))
	}
	return dedupPaths(paths)
}

// BrainRootDir returns ~/.gemini/antigravity-cli/brain.
func BrainRootDir() string {
	return filepath.Join(AppDataDir(), "brain")
}

// BrainDir returns ~/.gemini/antigravity-cli/brain/<convID> with traversal-safe sanitization.
func BrainDir(convID string) string {
	return filepath.Join(BrainRootDir(), SanitizeID(convID))
}

// TranscriptPath returns the default compact transcript.jsonl path for convID.
func TranscriptPath(convID string) string {
	return filepath.Join(BrainDir(convID), ".system_generated", "logs", "transcript.jsonl")
}

// SwarmDir returns the native /swarm directory for a coordinator conversation.
func SwarmDir(convID string) string {
	return filepath.Join(BrainDir(convID), ".system_generated", "swarm")
}

// CacheDir returns <DataDir()>/cache.
func CacheDir() string {
	return filepath.Join(DataDir(), "cache")
}

// TranscriptCachePath returns the incremental tail-reader cache path for convID.
func TranscriptCachePath(convID string) string {
	return filepath.Join(CacheDir(), "transcript-"+SanitizeID(convID)+".json")
}

// GitCachePath returns the git enrichment cache file path for a hashed/sanitized repo key.
func GitCachePath(repoKey string) string {
	return filepath.Join(CacheDir(), "git-"+SanitizeID(repoKey)+".json")
}

// ClipboardCachePath returns <DataDir()>/cache/clipboard.json.
func ClipboardCachePath() string {
	return filepath.Join(CacheDir(), "clipboard.json")
}

// UpdateCheckCachePath returns <CacheDir()>/update-check.json.
func UpdateCheckCachePath() string {
	return filepath.Join(CacheDir(), "update-check.json")
}

// PtyHitmapPath returns <CacheDir()>/pty-hitmap-<SanitizeID(wrapID)>.json for pure-Go PTY mouse hit-testing.
func PtyHitmapPath(wrapID string) string {
	if strings.TrimSpace(wrapID) == "" {
		wrapID = "default"
	}
	return filepath.Join(CacheDir(), "pty-hitmap-"+SanitizeID(wrapID)+".json")
}

// SessionStateDir returns <DataDir()>/state.
func SessionStateDir() string {
	return filepath.Join(DataDir(), "state")
}

// SessionStatePath returns <DataDir()>/state/<convID>.json for shared UI state.
func SessionStatePath(convID string) string {
	return filepath.Join(SessionStateDir(), SanitizeID(convID)+".json")
}

// SnapshotCachePath returns <DataDir()>/state/snapshot-<convID>.json written by
// `render` so `dock` and `dashboard` can hydrate immediately in <1ms.
func SnapshotCachePath(convID string) string {
	return filepath.Join(SessionStateDir(), "snapshot-"+SanitizeID(convID)+".json")
}

// LatestSessionPointerPath returns <DataDir()>/state/latest.json.
func LatestSessionPointerPath() string {
	return filepath.Join(SessionStateDir(), "latest.json")
}

// WrapSessionPointerPath returns <DataDir()>/state/wrap-<wrapID>.json for per-window wrap isolation.
func WrapSessionPointerPath(wrapID string) string {
	return filepath.Join(SessionStateDir(), "wrap-"+SanitizeID(wrapID)+".json")
}

// StagedMediaDir returns <DataDir()>/staged/<convID> for HUD staged attachments.
func StagedMediaDir(convID string) string {
	return filepath.Join(DataDir(), "staged", SanitizeID(convID))
}

// StagedManifestPath returns <DataDir()>/staged/<convID>/staged.json.
func StagedManifestPath(convID string) string {
	return filepath.Join(StagedMediaDir(convID), "staged.json")
}

// SubmittedMediaArchiveDir returns <CacheDir()>/submitted-media for short-lived,
// space-free archived copies of pre-send staged media handed off to native agy paste.
func SubmittedMediaArchiveDir() string {
	return filepath.Join(CacheDir(), "submitted-media")
}

// CheckpointsDir returns <DataDir()>/checkpoints/<convID>.
func CheckpointsDir(convID string) string {
	return filepath.Join(DataDir(), "checkpoints", SanitizeID(convID))
}

// CheckpointsLogPath returns <DataDir()>/checkpoints/<convID>/checkpoints.jsonl.
func CheckpointsLogPath(convID string) string {
	return filepath.Join(CheckpointsDir(convID), "checkpoints.jsonl")
}

// StashesDir returns <DataDir()>/stashes.
func StashesDir() string {
	return filepath.Join(DataDir(), "stashes")
}

// StashesIndexPath returns <DataDir()>/stashes/stashes.json.
func StashesIndexPath() string {
	return filepath.Join(StashesDir(), "stashes.json")
}

// ExpandHome expands a leading "~" or "~/" to HomeDir().
func ExpandHome(p string) string {
	p = strings.TrimSpace(p)
	if p == "~" {
		return HomeDir()
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(HomeDir(), p[2:])
	}
	return p
}

// SanitizeID strips path separators, traversal sequences, and unsafe characters
// from untrusted IDs (session_id, conversation_id, stash IDs) before path joining.
func SanitizeID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "default"
	}
	var b strings.Builder
	b.Grow(len(id))
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.':
			b.WriteByte(c)
		default:
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), ".")
	if out == "" || strings.Contains(out, "..") {
		out = strings.ReplaceAll(out, "..", "_")
		out = strings.Trim(out, "._")
	}
	if out == "" {
		return "default"
	}
	if len(out) > 128 {
		out = out[:128]
	}
	return out
}

// IsEphemeralSessionID reports whether id represents an unstarted or ephemeral
// session placeholder ("", "default", or "pending-<wrapID>") rather than a real
// Antigravity conversation ID.
func IsEphemeralSessionID(id string) bool {
	trimmed := strings.TrimSpace(id)
	return trimmed == "" || trimmed == "default" || strings.HasPrefix(trimmed, "pending-")
}

func dedupPaths(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, p := range in {
		if p == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}
