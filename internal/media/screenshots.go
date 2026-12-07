package media

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

// DefaultScreenshotWindow is the default lookback window for recent OS screenshots.
const DefaultScreenshotWindow = 90 * time.Second

type screencaptureLocCache struct {
	Location  string    `json:"location"`
	CheckedAt time.Time `json:"checked_at"`
}

// DetectRecentScreenshots scans OS screenshot directories (macOS screencapture location,
// ~/Desktop, ~/Pictures/Screenshots, or hermetic $AGY_HUD_SCREENSHOT_DIR) for screenshots
// modified within `within` (default 90s) that have not yet been staged for convID.
func DetectRecentScreenshots(within time.Duration, convID string) ([]core.SessionMediaItem, error) {
	if within <= 0 {
		within = DefaultScreenshotWindow
	}
	cutoff := time.Now().Add(-within)

	// Build already-staged lookup sets (by path and SHA-256) so staged items are skipped.
	stagedPaths := make(map[string]struct{})
	stagedHashes := make(map[string]struct{})
	if strings.TrimSpace(convID) != "" {
		if staged, err := ListStaged(convID); err == nil {
			for _, item := range staged {
				if item.Path != "" {
					stagedPaths[filepath.Clean(item.Path)] = struct{}{}
				}
				if item.SHA256 != "" {
					stagedHashes[item.SHA256] = struct{}{}
				}
			}
		}
	}

	type candidateDir struct {
		path      string
		dedicated bool // true when directory is exclusively for screenshots
	}

	var dirs []candidateDir
	if override := strings.TrimSpace(os.Getenv("AGY_HUD_SCREENSHOT_DIR")); override != "" {
		for _, part := range filepath.SplitList(override) {
			if p := strings.TrimSpace(part); p != "" {
				dirs = append(dirs, candidateDir{path: filepath.Clean(core.ExpandHome(p)), dedicated: true})
			}
		}
	} else {
		home := core.HomeDir()
		if runtime.GOOS == "darwin" {
			if custom := resolveMacScreenshotLocation(); custom != "" {
				cleanCustom := filepath.Clean(core.ExpandHome(custom))
				isDesktop := cleanCustom == filepath.Join(home, "Desktop")
				dirs = append(dirs, candidateDir{path: cleanCustom, dedicated: !isDesktop})
			}
		}
		dirs = append(dirs,
			candidateDir{path: filepath.Join(home, "Pictures", "Screenshots"), dedicated: true},
			candidateDir{path: filepath.Join(home, "Desktop"), dedicated: false},
		)
	}

	seenPaths := make(map[string]struct{})
	var results []core.SessionMediaItem

	for _, d := range dirs {
		if d.path == "" {
			continue
		}
		entries, err := os.ReadDir(d.path)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			name := ent.Name()
			// Ignore macOS hidden dot-files (like temporary `.Screenshot...` while capturing).
			if strings.HasPrefix(name, ".") {
				continue
			}
			if !isRasterImageExt(name) {
				continue
			}
			if !d.dedicated && !looksLikeScreenshotFilename(name) {
				continue
			}

			fullPath := filepath.Clean(filepath.Join(d.path, name))
			if _, dup := seenPaths[fullPath]; dup {
				continue
			}
			seenPaths[fullPath] = struct{}{}

			if _, staged := stagedPaths[fullPath]; staged {
				continue
			}

			info, ierr := ent.Info()
			if ierr != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				continue
			}
			if info.ModTime().Before(cutoff) {
				continue
			}

			hdr, herr := InspectImageFile(fullPath)
			if herr != nil {
				continue
			}

			var sum string
			if info.Size() <= 32<<20 {
				sum, _, _ = SHA256File(fullPath)
			}
			if sum != "" {
				if _, staged := stagedHashes[sum]; staged {
					continue
				}
			}

			id := "shot-" + shortHash(sum)
			if sum == "" {
				id = "shot-" + core.SanitizeID(name)
			}
			results = append(results, core.SessionMediaItem{
				ID:        id,
				Name:      name,
				Path:      fullPath,
				URI:       "file://" + fullPath,
				Mime:      hdr.Mime,
				Width:     hdr.Width,
				Height:    hdr.Height,
				Bytes:     info.Size(),
				EstTokens: hdr.EstTokens,
				SHA256:    sum,
				Source:    "screenshot",
				CreatedAt: info.ModTime().UTC(),
			})
		}
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].CreatedAt.After(results[j].CreatedAt)
	})
	return results, nil
}

// LatestRecentScreenshot returns the newest un-staged screenshot within `within`, or nil if none.
func LatestRecentScreenshot(within time.Duration, convID string) (*core.SessionMediaItem, error) {
	items, err := DetectRecentScreenshots(within, convID)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	newest := items[0]
	return &newest, nil
}

func resolveMacScreenshotLocation() string {
	cacheFile := filepath.Join(core.CacheDir(), "screencapture-loc.json")
	var cached screencaptureLocCache
	if err := core.ReadJSONSafe(cacheFile, &cached); err == nil {
		if time.Since(cached.CheckedAt) < 60*time.Second {
			return cached.Location
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()

	out, err := exec.CommandContext(ctx, "defaults", "read", "com.apple.screencapture", "location").Output()
	loc := ""
	if err == nil {
		loc = strings.TrimSpace(string(out))
	}
	_ = core.WriteJSONCompactAtomic(cacheFile, screencaptureLocCache{
		Location:  loc,
		CheckedAt: time.Now().UTC(),
	})
	return loc
}

func isRasterImageExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		return true
	default:
		return false
	}
}

func looksLikeScreenshotFilename(name string) bool {
	lower := strings.ToLower(name)
	patterns := []string{
		"screenshot",
		"screen shot",
		"screen_shot",
		"cleanshot",
		"flameshot",
		"spectacle",
		"ksnip",
		"grim",
		"captura",
		"bildschirmfoto",
		"capture d’écran",
		"capture d'écran",
		"截屏",
		"截图",
		"屏幕快照",
		"スクリーンショット",
		"화면",
	}
	for _, p := range patterns {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}
