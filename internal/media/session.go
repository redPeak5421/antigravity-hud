package media

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

const deleteMediaArtifactEndpoint = "/exa.language_server_pb.LanguageServerService/DeleteMediaArtifact"

var rpcHTTPClient = &http.Client{Timeout: 1500 * time.Millisecond}

// ListSessionMedia scans BrainDir(convID) (.user_uploaded/, scratch/, and generated media
// artifacts) plus transcript.jsonl media references, returning deduplicated SessionMediaItems.
func ListSessionMedia(convID string) ([]core.SessionMediaItem, error) {
	brainRoot := core.BrainDir(convID)
	byKey := make(map[string]*core.SessionMediaItem)

	// 1. Walk BrainDir(convID), skipping internal .system_generated logs/swarm.
	if info, err := os.Stat(brainRoot); err == nil && info.IsDir() {
		_ = filepath.WalkDir(brainRoot, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if d.IsDir() {
				if d.Name() == ".system_generated" {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasPrefix(d.Name(), ".") {
				return nil
			}
			if !isMediaExtension(d.Name()) {
				return nil
			}

			finfo, ierr := d.Info()
			if ierr != nil || !finfo.Mode().IsRegular() {
				return nil
			}

			cleanPath := filepath.Clean(path)
			rel, _ := filepath.Rel(brainRoot, cleanPath)
			source := classifyBrainSubpath(rel)

			var width, height, estTok int
			mime := DetectMediaMime(cleanPath, nil)
			if isRasterImageExt(cleanPath) {
				if hdr, herr := InspectImageFile(cleanPath); herr == nil {
					mime = hdr.Mime
					width = hdr.Width
					height = hdr.Height
					estTok = hdr.EstTokens
				}
			}

			var sum string
			if finfo.Size() <= 16<<20 {
				sum, _, _ = SHA256File(cleanPath)
			}
			id := "med-" + shortHash(SHA256Hex([]byte(cleanPath)))
			if sum != "" {
				id = "med-" + shortHash(sum)
			}

			item := &core.SessionMediaItem{
				ID:        id,
				Name:      filepath.Base(cleanPath),
				Path:      cleanPath,
				URI:       "file://" + cleanPath,
				Mime:      mime,
				Width:     width,
				Height:    height,
				Bytes:     finfo.Size(),
				EstTokens: estTok,
				SHA256:    sum,
				Source:    source,
				CreatedAt: finfo.ModTime().UTC(),
			}
			byKey[cleanPath] = item
			return nil
		})
	}

	// 2. Scan transcript.jsonl for attached media URIs and image read_file references.
	transcriptPath := core.TranscriptPath(convID)
	if tf, err := os.Open(transcriptPath); err == nil {
		scanner := bufio.NewScanner(tf)
		scanner.Buffer(make([]byte, 64<<10), 2<<20)
		for scanner.Scan() {
			line := bytes.TrimSpace(scanner.Bytes())
			if len(line) == 0 {
				continue
			}
			var step core.TranscriptStepLine
			if err := json.Unmarshal(line, &step); err != nil {
				continue
			}
			stepIdx := 0
			if step.StepIndex != nil {
				stepIdx = int(*step.StepIndex)
			}
			stepTime := parseTimestampOrZero(step.CreatedAt)

			for _, m := range step.Media {
				uri := strings.TrimSpace(m.URI)
				if uri == "" {
					continue
				}
				localPath := localPathFromURI(uri)
				if localPath != "" {
					if existing, ok := byKey[localPath]; ok {
						if existing.StepIndex == 0 && stepIdx > 0 {
							existing.StepIndex = stepIdx
						}
						continue
					}
				}
				key := uri
				if localPath != "" {
					key = localPath
				}
				if _, exists := byKey[key]; exists {
					continue
				}

				item := buildSessionItemFromTranscriptURI(uri, localPath, m.MimeType, stepIdx, stepTime)
				byKey[key] = item
			}

			// Also surface read_file calls on images inside transcript.
			for _, tc := range step.ToolCalls {
				if tc.Name != "read_file" || tc.Args == nil {
					continue
				}
				rawP, _ := tc.Args["Path"].(string)
				if rawP == "" {
					rawP, _ = tc.Args["path"].(string)
				}
				if rawP == "" || !isRasterImageExt(rawP) {
					continue
				}
				cleanP := filepath.Clean(rawP)
				if existing, ok := byKey[cleanP]; ok {
					if existing.StepIndex == 0 && stepIdx > 0 {
						existing.StepIndex = stepIdx
					}
					continue
				}
				item := buildSessionItemFromTranscriptURI("file://"+cleanP, cleanP, "", stepIdx, stepTime)
				byKey[cleanP] = item
			}
		}
		_ = tf.Close()
	}

	out := make([]core.SessionMediaItem, 0, len(byKey))
	for _, v := range byKey {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].StepIndex > out[j].StepIndex
	})
	return out, nil
}

// DeleteSessionMedia calls LanguageServerService/DeleteMediaArtifact over Connect HTTP+JSON
// when $ANTIGRAVITY_LS_ADDRESS and $ANTIGRAVITY_CSRF_TOKEN are configured, and safely deletes
// local files inside BrainDir(convID) or StagedMediaDir(convID).
func DeleteSessionMedia(convID, idOrURI string) error {
	q := strings.TrimSpace(idOrURI)
	if q == "" {
		return errors.New("media: empty media ID or URI")
	}

	var matched *core.SessionMediaItem
	uploadedName := ""
	if strings.HasPrefix(q, "up-") {
		cand := strings.TrimPrefix(q, "up-")
		if cand != "" && cand != "." && cand != ".." && !strings.ContainsAny(cand, `/\`) && filepath.Base(cand) == cand {
			uploadedName = cand
		}
	}

	if items, err := ListSessionMedia(convID); err == nil {
		for i := range items {
			it := &items[i]
			if it.ID == q || it.URI == q || it.Path == q || it.Name == q ||
				(uploadedName != "" && it.Source == "uploaded" && it.Name == uploadedName) {
				matched = it
				break
			}
		}
	}

	targetURI := q
	targetPath := localPathFromURI(q)
	if matched != nil {
		if matched.URI != "" {
			targetURI = matched.URI
		}
		if matched.Path != "" {
			targetPath = matched.Path
		}
	} else if uploadedName != "" {
		uploadedPath := filepath.Join(core.BrainDir(convID), ".user_uploaded", uploadedName)
		targetPath = uploadedPath
		targetURI = "file://" + uploadedPath
	}

	lsAddr := strings.TrimSpace(os.Getenv("ANTIGRAVITY_LS_ADDRESS"))
	csrf := strings.TrimSpace(os.Getenv("ANTIGRAVITY_CSRF_TOKEN"))

	var rpcErr error
	didRPC := false
	if lsAddr != "" && csrf != "" && targetURI != "" {
		didRPC = true
		rpcErr = callDeleteMediaArtifactRPC(lsAddr, csrf, targetURI)
	}

	// Safely remove local file ONLY if canonical path lives inside BrainDir(convID) or StagedMediaDir(convID).
	didLocal := false
	if targetPath != "" {
		if safePath, ok := resolveConfinedPath(targetPath, core.BrainDir(convID)); ok {
			if err := os.Remove(safePath); err == nil {
				didLocal = true
			}
		} else if safePath, ok := resolveConfinedPath(targetPath, core.StagedMediaDir(convID)); ok {
			if err := os.Remove(safePath); err == nil {
				didLocal = true
			}
		}
	}

	// Also remove from staged tray if it matches a staged item.
	if err := RemoveStaged(convID, q); err == nil {
		didLocal = true
	}

	if didLocal {
		return nil
	}
	if rpcErr != nil {
		return rpcErr
	}
	if !didRPC {
		return fmt.Errorf("media: session media %q not found or outside managed directories", q)
	}
	return nil
}

func callDeleteMediaArtifactRPC(lsAddr, csrf, mediaURI string) error {
	baseURL := lsAddr
	if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
		baseURL = "http://" + baseURL
	}
	endpoint := strings.TrimRight(baseURL, "/") + deleteMediaArtifactEndpoint

	payload, err := json.Marshal(map[string]string{"uri": mediaURI})
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("x-codeium-csrf-token", csrf)

	resp, err := rpcHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("media: DeleteMediaArtifact RPC failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("media: DeleteMediaArtifact RPC returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func classifyBrainSubpath(rel string) string {
	slash := filepath.ToSlash(rel)
	switch {
	case strings.HasPrefix(slash, ".user_uploaded/") || slash == ".user_uploaded":
		return "uploaded"
	case strings.HasPrefix(slash, "scratch/") || slash == "scratch":
		return "scratch"
	default:
		return "artifact"
	}
}

func isMediaExtension(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico", ".pdf", ".mp4", ".webm", ".mov":
		return true
	default:
		return false
	}
}

func localPathFromURI(uri string) string {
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

func buildSessionItemFromTranscriptURI(uri, localPath, mime string, stepIdx int, createdAt time.Time) *core.SessionMediaItem {
	name := filepath.Base(uri)
	var width, height, estTok int
	var sizeBytes int64
	var sum string

	if localPath != "" {
		name = filepath.Base(localPath)
		if info, err := os.Stat(localPath); err == nil && info.Mode().IsRegular() {
			sizeBytes = info.Size()
			if createdAt.IsZero() {
				createdAt = info.ModTime().UTC()
			}
			if hdr, herr := InspectImageFile(localPath); herr == nil {
				if mime == "" {
					mime = hdr.Mime
				}
				width = hdr.Width
				height = hdr.Height
				estTok = hdr.EstTokens
			}
			if sizeBytes <= 16<<20 {
				sum, _, _ = SHA256File(localPath)
			}
		}
	}
	if mime == "" {
		mime = DetectMediaMime(name, nil)
	}
	id := "med-" + shortHash(SHA256Hex([]byte(uri)))
	if sum != "" {
		id = "med-" + shortHash(sum)
	}
	return &core.SessionMediaItem{
		ID:        id,
		Name:      name,
		Path:      localPath,
		URI:       uri,
		Mime:      mime,
		Width:     width,
		Height:    height,
		Bytes:     sizeBytes,
		EstTokens: estTok,
		SHA256:    sum,
		Source:    "transcript",
		StepIndex: stepIdx,
		CreatedAt: createdAt,
	}
}

func parseTimestampOrZero(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}
