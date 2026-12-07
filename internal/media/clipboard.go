package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

// ErrNoClipboardImage indicates that the OS clipboard does not currently hold an image.
var ErrNoClipboardImage = errors.New("media: no image found on clipboard")

const (
	clipboardProbeTimeout = 150 * time.Millisecond
	clipboardWriteTimeout = 600 * time.Millisecond
)

// MockClipboardState defines the JSON schema supported by $AGY_HUD_MOCK_CLIPBOARD
// for hermetic, deterministic unit tests without touching the host OS clipboard.
type MockClipboardState struct {
	ChangeCount int64  `json:"change_count"`
	Text        string `json:"text,omitempty"`
	FileURL     string `json:"file_url,omitempty"`
	ImagePath   string `json:"image_path,omitempty"`
	ImageBase64 string `json:"image_base64,omitempty"`
	Mime        string `json:"mime,omitempty"`
}

// ProbeClipboard inspects the OS clipboard for image/media content (with <0.2ms cache hit
// via core.ClipboardCachePath() and strict 150ms OS probe timeout).
func ProbeClipboard(force bool) (*core.ClipboardMedia, error) {
	if mockEnv := strings.TrimSpace(os.Getenv("AGY_HUD_MOCK_CLIPBOARD")); mockEnv != "" {
		return probeMockClipboard(mockEnv, force)
	}

	cachePath := core.ClipboardCachePath()
	var cached core.ClipboardMedia
	hasCached := core.ReadJSONSafe(cachePath, &cached) == nil

	if !force && hasCached && !cached.CreatedAt.IsZero() && time.Since(cached.CreatedAt) < 400*time.Millisecond {
		return &cached, nil
	}

	var (
		clip *core.ClipboardMedia
		err  error
	)
	switch runtime.GOOS {
	case "darwin":
		prevCC := int64(-1)
		if !force && hasCached && cached.ChangeCount > 0 {
			prevCC = cached.ChangeCount
		}
		clip, err = probeDarwinClipboard(prevCC, &cached, hasCached)
	case "linux":
		if !force && hasCached && !cached.CreatedAt.IsZero() && time.Since(cached.CreatedAt) < 2*time.Second {
			return &cached, nil
		}
		clip, err = probeLinuxClipboard()
	default:
		clip = &core.ClipboardMedia{CreatedAt: time.Now().UTC()}
	}

	if err != nil {
		if hasCached {
			return &cached, nil
		}
		empty := &core.ClipboardMedia{CreatedAt: time.Now().UTC()}
		return empty, err
	}

	_ = core.WriteJSONCompactAtomic(cachePath, clip)
	return clip, nil
}

// ClearClipboardImage removes image/rich media representations from the clipboard
// while preserving plain text if both text and image exist on the clipboard.
func ClearClipboardImage() error {
	if mockEnv := strings.TrimSpace(os.Getenv("AGY_HUD_MOCK_CLIPBOARD")); mockEnv != "" {
		return clearMockClipboardImage(mockEnv)
	}

	var hasText bool
	switch runtime.GOOS {
	case "darwin":
		var err error
		hasText, err = clearDarwinClipboardImage()
		if err != nil {
			return err
		}
	case "linux":
		var err error
		hasText, err = clearLinuxClipboardImage()
		if err != nil {
			return err
		}
	default:
		return nil
	}

	cleared := &core.ClipboardMedia{
		HasImage:  false,
		HasText:   hasText,
		CreatedAt: time.Now().UTC(),
	}
	_ = core.WriteJSONCompactAtomic(core.ClipboardCachePath(), cleared)
	return nil
}

// OptimizeClipboardImage downscales and compresses the current clipboard image in-place
// (default <=1280px max edge), preserving plain text if present, and updates ClipboardCachePath().
func OptimizeClipboardImage(maxEdge int) (*core.ClipboardMedia, error) {
	if maxEdge <= 0 {
		maxEdge = DefaultMaxImageEdge
	}

	if mockEnv := strings.TrimSpace(os.Getenv("AGY_HUD_MOCK_CLIPBOARD")); mockEnv != "" {
		return optimizeMockClipboard(mockEnv, maxEdge)
	}

	rawBytes, origMime, err := ReadClipboardImageBytes()
	if err != nil {
		return nil, err
	}
	plainText, _ := ReadClipboardText()

	targetFmt := "png"
	if origMime == "image/jpeg" {
		targetFmt = "jpeg"
	}
	optBytes, res, err := OptimizeImageBytes(rawBytes, maxEdge, targetFmt)
	if err != nil {
		return nil, err
	}

	if err := writeClipboardImageAndText(optBytes, res.Mime, plainText); err != nil {
		return nil, err
	}

	ext := ".png"
	if res.Mime == "image/jpeg" {
		ext = ".jpg"
	}
	clip := &core.ClipboardMedia{
		HasImage:  true,
		HasText:   plainText != "",
		ID:        "clip-" + shortHash(res.SHA256),
		Name:      "clipboard" + ext,
		Mime:      res.Mime,
		Width:     res.Width,
		Height:    res.Height,
		Bytes:     res.Bytes,
		EstTokens: res.EstTokens,
		SHA256:    res.SHA256,
		Source:    "clipboard",
		CreatedAt: time.Now().UTC(),
	}
	if runtime.GOOS == "darwin" {
		if probed, perr := ProbeClipboard(true); perr == nil && probed != nil && probed.HasImage {
			probed.SHA256 = res.SHA256
			probed.Width = res.Width
			probed.Height = res.Height
			probed.Bytes = res.Bytes
			probed.EstTokens = res.EstTokens
			_ = core.WriteJSONCompactAtomic(core.ClipboardCachePath(), probed)
			return probed, nil
		}
	}
	_ = core.WriteJSONCompactAtomic(core.ClipboardCachePath(), clip)
	return clip, nil
}

// ReadClipboardImageWithMeta fetches the raw image payload, optional source filename
// (e.g. from macOS Finder public.file-url), and MIME type from the clipboard.
func ReadClipboardImageWithMeta() (data []byte, name string, mime string, err error) {
	if mockEnv := strings.TrimSpace(os.Getenv("AGY_HUD_MOCK_CLIPBOARD")); mockEnv != "" {
		return readMockClipboardImageWithMeta(mockEnv)
	}
	switch runtime.GOOS {
	case "darwin":
		return readDarwinClipboardImageWithMeta()
	case "linux":
		data, mime, err = readLinuxClipboardImageBytes()
		return data, "", mime, err
	default:
		return nil, "", "", ErrNoClipboardImage
	}
}

// ReadClipboardImageBytes fetches the raw image payload and MIME type from the clipboard.
func ReadClipboardImageBytes() ([]byte, string, error) {
	data, _, mime, err := ReadClipboardImageWithMeta()
	return data, mime, err
}

// ReadClipboardText returns any plain-text string currently on the clipboard.
func ReadClipboardText() (string, error) {
	if mockEnv := strings.TrimSpace(os.Getenv("AGY_HUD_MOCK_CLIPBOARD")); mockEnv != "" {
		st, err := loadMockClipboard(mockEnv)
		if err != nil {
			return "", err
		}
		return st.Text, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), clipboardProbeTimeout)
	defer cancel()

	switch runtime.GOOS {
	case "darwin":
		out, err := exec.CommandContext(ctx, "pbpaste").Output()
		if err != nil {
			return "", err
		}
		return string(out), nil
	case "linux":
		if _, err := exec.LookPath("wl-paste"); err == nil {
			if out, werr := exec.CommandContext(ctx, "wl-paste", "--no-newline", "--type", "text/plain").Output(); werr == nil {
				return string(out), nil
			}
		}
		if _, err := exec.LookPath("xclip"); err == nil {
			if out, xerr := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-t", "UTF8_STRING", "-o").Output(); xerr == nil {
				return string(out), nil
			}
		}
	}
	return "", nil
}

// WriteClipboardText copies plain text onto the OS clipboard (or mock clipboard in tests).
func WriteClipboardText(text string) error {
	if mockEnv := strings.TrimSpace(os.Getenv("AGY_HUD_MOCK_CLIPBOARD")); mockEnv != "" {
		return writeMockClipboardText(mockEnv, text)
	}
	ctx, cancel := context.WithTimeout(context.Background(), clipboardWriteTimeout)
	defer cancel()

	switch runtime.GOOS {
	case "darwin":
		cmd := exec.CommandContext(ctx, "pbcopy")
		cmd.Stdin = strings.NewReader(text)
		return cmd.Run()
	case "linux":
		if _, err := exec.LookPath("wl-copy"); err == nil {
			cmd := exec.CommandContext(ctx, "wl-copy", "--type", "text/plain")
			cmd.Stdin = strings.NewReader(text)
			if err := cmd.Run(); err == nil {
				return nil
			}
		}
		if _, err := exec.LookPath("xclip"); err == nil {
			cmd := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-t", "UTF8_STRING", "-i")
			cmd.Stdin = strings.NewReader(text)
			return cmd.Run()
		}
		return errors.New("media: no clipboard utility found (wl-copy/xclip)")
	default:
		return nil
	}
}

// --- Hermetic Mock Clipboard Implementation ---

func loadMockClipboard(mockEnv string) (*MockClipboardState, error) {
	if mockEnv == "empty" || mockEnv == "none" {
		return &MockClipboardState{ChangeCount: 1}, nil
	}
	ext := strings.ToLower(filepath.Ext(mockEnv))
	if ext == ".json" {
		var st MockClipboardState
		if err := core.ReadJSONSafe(mockEnv, &st); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return &MockClipboardState{ChangeCount: 1}, nil
			}
			return nil, err
		}
		if st.ChangeCount == 0 {
			st.ChangeCount = 1
		}
		return &st, nil
	}

	// Direct image file path mode (supports sidecar .cleared / .txt for hermetic tests).
	if _, err := os.Stat(mockEnv + ".cleared"); err == nil {
		txt, _ := os.ReadFile(mockEnv + ".txt")
		return &MockClipboardState{
			ChangeCount: 2,
			Text:        string(txt),
		}, nil
	}
	info, err := os.Stat(mockEnv)
	if err != nil {
		return &MockClipboardState{ChangeCount: 1}, nil
	}
	txt, _ := os.ReadFile(mockEnv + ".txt")
	return &MockClipboardState{
		ChangeCount: info.ModTime().UnixNano() ^ info.Size(),
		Text:        string(txt),
		ImagePath:   mockEnv,
	}, nil
}

func saveMockClipboard(mockEnv string, st *MockClipboardState) error {
	if mockEnv == "empty" || mockEnv == "none" {
		return nil
	}
	if strings.ToLower(filepath.Ext(mockEnv)) == ".json" {
		return core.WriteJSONAtomic(mockEnv, st)
	}
	// Direct image path mode.
	if st.Text != "" {
		_ = core.WriteBytesAtomic(mockEnv+".txt", []byte(st.Text), 0o600)
	} else {
		_ = os.Remove(mockEnv + ".txt")
	}
	if st.FileURL == "" && st.ImagePath == "" && st.ImageBase64 == "" {
		return core.WriteBytesAtomic(mockEnv+".cleared", []byte("1"), 0o600)
	}
	_ = os.Remove(mockEnv + ".cleared")
	if st.ImageBase64 != "" {
		raw, err := base64.StdEncoding.DecodeString(st.ImageBase64)
		if err != nil {
			return err
		}
		return core.WriteBytesAtomic(mockEnv, raw, 0o600)
	}
	return nil
}

func probeMockClipboard(mockEnv string, force bool) (*core.ClipboardMedia, error) {
	cachePath := core.ClipboardCachePath()
	var cached core.ClipboardMedia
	hasCached := core.ReadJSONSafe(cachePath, &cached) == nil

	st, err := loadMockClipboard(mockEnv)
	if err != nil {
		return nil, err
	}
	if !force && hasCached && cached.ChangeCount == st.ChangeCount && st.ChangeCount != 0 {
		return &cached, nil
	}

	clip := &core.ClipboardMedia{
		HasText:     st.Text != "",
		ChangeCount: st.ChangeCount,
		CreatedAt:   time.Now().UTC(),
	}

	if localPath, hdr, ok := resolveFileURLImagePath(st.FileURL); ok {
		info, _ := os.Stat(localPath)
		var sz int64
		if info != nil {
			sz = info.Size()
		}
		sum, _, _ := SHA256File(localPath)
		clip.HasImage = true
		clip.ID = "clip-" + shortHash(sum)
		clip.Name = filepath.Base(localPath)
		clip.Path = localPath
		clip.URI = strings.TrimSpace(st.FileURL)
		clip.Mime = hdr.Mime
		clip.Width = hdr.Width
		clip.Height = hdr.Height
		clip.Bytes = sz
		clip.EstTokens = hdr.EstTokens
		clip.SHA256 = sum
		clip.Source = "file-url"
		_ = core.WriteJSONCompactAtomic(cachePath, clip)
		return clip, nil
	}

	raw, mime, rerr := readMockClipboardImageBytesFromState(st)
	if rerr == nil && len(raw) > 0 {
		clip.HasImage = true
		clip.Bytes = int64(len(raw))
		clip.SHA256 = SHA256Hex(raw)
		clip.ID = "clip-" + shortHash(clip.SHA256)
		clip.Source = "clipboard"
		if st.ImagePath != "" {
			clip.Path = st.ImagePath
			clip.URI = "file://" + st.ImagePath
			clip.Name = filepath.Base(st.ImagePath)
		} else {
			clip.Name = "clipboard.png"
		}
		if hdr, herr := InspectImageBytes(raw); herr == nil {
			clip.Mime = hdr.Mime
			clip.Width = hdr.Width
			clip.Height = hdr.Height
			clip.EstTokens = hdr.EstTokens
		} else {
			clip.Mime = mime
			if clip.Mime == "" {
				clip.Mime = DetectMediaMime(clip.Name, raw)
			}
		}
	}

	_ = core.WriteJSONCompactAtomic(cachePath, clip)
	return clip, nil
}

func resolveLocalFileURLPath(rawURL string) (string, bool) {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || u.Path == "" {
		return "", false
	}
	if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		return "", false
	}
	return u.Path, true
}

func resolveFileURLImagePath(rawURL string) (string, *ImageHeader, bool) {
	localPath, ok := resolveLocalFileURLPath(rawURL)
	if !ok {
		return "", nil, false
	}
	info, serr := os.Stat(localPath)
	if serr != nil || !info.Mode().IsRegular() {
		return "", nil, false
	}
	hdr, herr := InspectImageFile(localPath)
	if herr != nil {
		return "", nil, false
	}
	return localPath, hdr, true
}

// shouldSuppressFinderIconFallback returns true when public.file-url points to an existing local
// non-image file or directory and the only fallback image representation on the pasteboard is
// public.tiff or NSImage (e.g. com.apple.icns / PDF preview). macOS Finder attaches a 512x512
// file-type icon to non-image file copies; suppressing it prevents Cmd+V on copied .md/.go/folder
// entries from staging a bogus document icon.
func shouldSuppressFinderIconFallback(rawURL, imageKind string) bool {
	if imageKind == "png" || imageKind == "jpeg" {
		return false
	}
	localPath, ok := resolveLocalFileURLPath(rawURL)
	if !ok {
		return false
	}
	_, err := os.Stat(localPath)
	return err == nil
}

func readMockClipboardImageWithMeta(mockEnv string) (data []byte, name string, mime string, err error) {
	st, err := loadMockClipboard(mockEnv)
	if err != nil {
		return nil, "", "", err
	}
	return readMockClipboardImageWithMetaFromState(st)
}

func readMockClipboardImageWithMetaFromState(st *MockClipboardState) (data []byte, name string, mime string, err error) {
	if st == nil {
		return nil, "", "", ErrNoClipboardImage
	}
	if localPath, hdr, ok := resolveFileURLImagePath(st.FileURL); ok {
		raw, rerr := os.ReadFile(localPath)
		if rerr == nil && len(raw) > 0 {
			return raw, filepath.Base(localPath), hdr.Mime, nil
		}
	}
	raw, mime, err := readMockClipboardImageBytesFromState(st)
	if err != nil {
		return nil, "", "", err
	}
	return raw, "", mime, nil
}

func readMockClipboardImageBytesFromState(st *MockClipboardState) ([]byte, string, error) {
	if st == nil {
		return nil, "", ErrNoClipboardImage
	}
	if st.ImageBase64 != "" {
		raw, err := base64.StdEncoding.DecodeString(st.ImageBase64)
		if err != nil {
			return nil, "", err
		}
		mime := st.Mime
		if hdr, herr := InspectImageBytes(raw); herr == nil {
			mime = hdr.Mime
		}
		return raw, mime, nil
	}
	if st.ImagePath != "" {
		raw, err := os.ReadFile(st.ImagePath)
		if err != nil {
			return nil, "", ErrNoClipboardImage
		}
		mime := st.Mime
		if hdr, herr := InspectImageBytes(raw); herr == nil {
			mime = hdr.Mime
		} else if mime == "" {
			mime = DetectMediaMime(st.ImagePath, raw)
		}
		return raw, mime, nil
	}
	return nil, "", ErrNoClipboardImage
}

func clearMockClipboardImage(mockEnv string) error {
	st, err := loadMockClipboard(mockEnv)
	if err != nil {
		return err
	}
	st.ChangeCount++
	st.FileURL = ""
	st.ImagePath = ""
	st.ImageBase64 = ""
	st.Mime = ""
	if err := saveMockClipboard(mockEnv, st); err != nil {
		return err
	}
	cleared := &core.ClipboardMedia{
		HasImage:    false,
		HasText:     st.Text != "",
		ChangeCount: st.ChangeCount,
		CreatedAt:   time.Now().UTC(),
	}
	return core.WriteJSONCompactAtomic(core.ClipboardCachePath(), cleared)
}

func optimizeMockClipboard(mockEnv string, maxEdge int) (*core.ClipboardMedia, error) {
	st, err := loadMockClipboard(mockEnv)
	if err != nil {
		return nil, err
	}
	raw, _, origMime, err := readMockClipboardImageWithMetaFromState(st)
	if err != nil {
		return nil, err
	}
	targetFmt := "png"
	if origMime == "image/jpeg" {
		targetFmt = "jpeg"
	}
	optBytes, res, err := OptimizeImageBytes(raw, maxEdge, targetFmt)
	if err != nil {
		return nil, err
	}
	st.ChangeCount++
	st.Mime = res.Mime
	if st.ImagePath != "" && strings.ToLower(filepath.Ext(mockEnv)) != ".json" {
		if err := core.WriteBytesAtomic(st.ImagePath, optBytes, 0o600); err != nil {
			return nil, err
		}
	} else {
		st.FileURL = ""
		st.ImagePath = ""
		st.ImageBase64 = base64.StdEncoding.EncodeToString(optBytes)
	}
	if err := saveMockClipboard(mockEnv, st); err != nil {
		return nil, err
	}
	return probeMockClipboard(mockEnv, true)
}

func writeMockClipboardText(mockEnv, text string) error {
	st, err := loadMockClipboard(mockEnv)
	if err != nil {
		st = &MockClipboardState{ChangeCount: 1}
	}
	st.ChangeCount++
	st.Text = text
	return saveMockClipboard(mockEnv, st)
}

// --- macOS NSPasteboard JXA Implementation ---

type darwinClipProbeJSON struct {
	Unchanged   bool   `json:"unchanged"`
	ChangeCount int64  `json:"change_count"`
	HasText     bool   `json:"has_text"`
	HasImage    bool   `json:"has_image"`
	Kind        string `json:"kind"`
	Source      string `json:"source"`
	FileURL     string `json:"file_url"`
	Mime        string `json:"mime"`
	Bytes       int64  `json:"bytes"`
	HeadB64     string `json:"head_b64"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
}

const darwinProbeJXAScript = `
ObjC.import('AppKit');
ObjC.import('Foundation');
var pb = $.NSPasteboard.generalPasteboard;
if (!pb || pb.isNil()) {
  JSON.stringify({unchanged: false, change_count: 0, has_text: false, has_image: false});
} else {
  var cc = Number(pb.changeCount);
  var env = $.NSProcessInfo.processInfo.environment;
  var prevObj = env.objectForKey('AGY_PREV_CC');
  var prev = prevObj && !prevObj.isNil() ? Number(ObjC.unwrap(prevObj)) : -1;
  if (prev >= 0 && cc === prev) {
    JSON.stringify({unchanged: true, change_count: cc});
  } else {
    var txt = pb.stringForType($.NSPasteboardTypeString);
    var hasText = !!(txt && !txt.isNil() && ObjC.unwrap(txt).length > 0);
    var out = {unchanged: false, change_count: cc, has_text: hasText, has_image: false};
    var furl = pb.stringForType('public.file-url');
    if (furl && !furl.isNil()) {
      var nsurl = $.NSURL.URLWithString(furl);
      if (nsurl && !nsurl.isNil() && Boolean(nsurl.isFileURL)) {
        var fpurl = nsurl.filePathURL;
        if (fpurl && !fpurl.isNil()) {
          furl = fpurl.absoluteString;
        }
      }
      out.file_url = ObjC.unwrap(furl);
    }
    var png = pb.dataForType('public.png');
    if (png && !png.isNil() && Number(png.length) > 0) {
      var total = Number(png.length);
      var sliceLen = total < 4096 ? total : 4096;
      var sub = png.subdataWithRange($.NSMakeRange(0, sliceLen));
      out.has_image = true;
      out.kind = 'png';
      out.source = 'clipboard';
      out.mime = 'image/png';
      out.bytes = total;
      out.head_b64 = ObjC.unwrap(sub.base64EncodedStringWithOptions(0));
    } else {
      var jpg = pb.dataForType('public.jpeg');
      if (jpg && !jpg.isNil() && Number(jpg.length) > 0) {
        var totalJ = Number(jpg.length);
        var sliceJ = totalJ < 65536 ? totalJ : 65536;
        var subJ = jpg.subdataWithRange($.NSMakeRange(0, sliceJ));
        out.has_image = true;
        out.kind = 'jpeg';
        out.source = 'clipboard';
        out.mime = 'image/jpeg';
        out.bytes = totalJ;
        out.head_b64 = ObjC.unwrap(subJ.base64EncodedStringWithOptions(0));
      } else {
        var tiff = pb.dataForType('public.tiff');
        if (tiff && !tiff.isNil() && Number(tiff.length) > 0) {
          var rep = $.NSBitmapImageRep.imageRepWithData(tiff);
          if (rep && !rep.isNil()) {
            out.has_image = true;
            out.kind = 'tiff';
            out.source = 'clipboard';
            out.mime = 'image/png';
            out.bytes = Number(tiff.length);
            out.width = Number(rep.pixelsWide);
            out.height = Number(rep.pixelsHigh);
          }
        }
        if (!out.has_image && Boolean($.NSImage.canInitWithPasteboard(pb))) {
          var nsimg = $.NSImage.alloc.initWithPasteboard(pb);
          if (nsimg && !nsimg.isNil()) {
            out.has_image = true;
            out.kind = 'nsimage';
            out.source = 'clipboard';
            out.mime = 'image/png';
            var sz = nsimg.size;
            if (sz && Number(sz.width) > 0 && Number(sz.height) > 0) {
              out.width = Math.round(Number(sz.width));
              out.height = Math.round(Number(sz.height));
            }
          }
        }
      }
    }
    JSON.stringify(out);
  }
}
`

func probeDarwinClipboard(prevCC int64, cached *core.ClipboardMedia, hasCached bool) (*core.ClipboardMedia, error) {
	ctx, cancel := context.WithTimeout(context.Background(), clipboardProbeTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "osascript", "-l", "JavaScript", "-e", darwinProbeJXAScript)
	cmd.Env = append(os.Environ(), "AGY_PREV_CC="+strconv.FormatInt(prevCC, 10))
	rawOut, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var parsed darwinClipProbeJSON
	if err := json.Unmarshal(bytes.TrimSpace(rawOut), &parsed); err != nil {
		return nil, err
	}
	if parsed.Unchanged && hasCached && cached != nil {
		cached.CreatedAt = time.Now().UTC()
		return cached, nil
	}

	now := time.Now().UTC()
	clip := &core.ClipboardMedia{
		HasText:     parsed.HasText,
		ChangeCount: parsed.ChangeCount,
		CreatedAt:   now,
	}

	// Check file-url pointing to a raster image on disk first.
	if localPath, hdr, ok := resolveFileURLImagePath(parsed.FileURL); ok {
		info, _ := os.Stat(localPath)
		var sz int64
		if info != nil {
			sz = info.Size()
		}
		sum, _, _ := SHA256File(localPath)
		clip.HasImage = true
		clip.ID = fmt.Sprintf("clip-%d", parsed.ChangeCount)
		clip.Name = filepath.Base(localPath)
		clip.Path = localPath
		clip.URI = strings.TrimSpace(parsed.FileURL)
		clip.Mime = hdr.Mime
		clip.Width = hdr.Width
		clip.Height = hdr.Height
		clip.Bytes = sz
		clip.EstTokens = hdr.EstTokens
		clip.SHA256 = sum
		clip.Source = "file-url"
		return clip, nil
	}

	if parsed.HasImage && !shouldSuppressFinderIconFallback(parsed.FileURL, parsed.Kind) {
		clip.HasImage = true
		clip.ID = fmt.Sprintf("clip-%d", parsed.ChangeCount)
		clip.Mime = parsed.Mime
		clip.Bytes = parsed.Bytes
		clip.Source = parsed.Source
		if clip.Mime == "image/jpeg" {
			clip.Name = "clipboard.jpg"
		} else {
			clip.Name = "clipboard.png"
		}
		if parsed.HeadB64 != "" {
			if headBytes, berr := base64.StdEncoding.DecodeString(parsed.HeadB64); berr == nil {
				if hdr, herr := InspectImageBytes(headBytes); herr == nil {
					clip.Width = hdr.Width
					clip.Height = hdr.Height
					clip.Mime = hdr.Mime
					clip.EstTokens = hdr.EstTokens
				}
			}
		} else if parsed.Width > 0 && parsed.Height > 0 {
			clip.Width = parsed.Width
			clip.Height = parsed.Height
			clip.EstTokens = EstImageTokens(parsed.Width, parsed.Height)
		}
	}

	return clip, nil
}

const darwinClearImageKeepTextJXA = `
ObjC.import('AppKit');
var pb = $.NSPasteboard.generalPasteboard;
var txt = pb.stringForType($.NSPasteboardTypeString);
var hasText = !!(txt && !txt.isNil() && ObjC.unwrap(txt).length > 0);
var saved = hasText ? ObjC.unwrap(txt) : '';
pb.clearContents;
if (hasText) {
  pb.setStringForType($(saved), $.NSPasteboardTypeString);
}
JSON.stringify({has_text: hasText});
`

func clearDarwinClipboardImage() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), clipboardWriteTimeout)
	defer cancel()

	out, err := exec.CommandContext(ctx, "osascript", "-l", "JavaScript", "-e", darwinClearImageKeepTextJXA).Output()
	if err != nil {
		return false, err
	}
	var res struct {
		HasText bool `json:"has_text"`
	}
	_ = json.Unmarshal(bytes.TrimSpace(out), &res)
	return res.HasText, nil
}

const darwinReadImageBytesJXA = `
ObjC.import('AppKit');
ObjC.import('Foundation');
var pb = $.NSPasteboard.generalPasteboard;
if (!pb || pb.isNil()) {
  JSON.stringify({ok: false});
} else {
  var out = {ok: false};
  var furl = pb.stringForType('public.file-url');
  if (furl && !furl.isNil()) {
    var nsurl = $.NSURL.URLWithString(furl);
    if (nsurl && !nsurl.isNil() && Boolean(nsurl.isFileURL)) {
      var fpurl = nsurl.filePathURL;
      if (fpurl && !fpurl.isNil()) {
        furl = fpurl.absoluteString;
      }
    }
    out.file_url = ObjC.unwrap(furl);
  }
  var png = pb.dataForType('public.png');
  if (png && !png.isNil() && Number(png.length) > 0) {
    out.ok = true;
    out.kind = 'png';
    out.mime = 'image/png';
    out.b64 = ObjC.unwrap(png.base64EncodedStringWithOptions(0));
  } else {
    var jpg = pb.dataForType('public.jpeg');
    if (jpg && !jpg.isNil() && Number(jpg.length) > 0) {
      out.ok = true;
      out.kind = 'jpeg';
      out.mime = 'image/jpeg';
      out.b64 = ObjC.unwrap(jpg.base64EncodedStringWithOptions(0));
    } else {
      var tiff = pb.dataForType('public.tiff');
      if (tiff && !tiff.isNil() && Number(tiff.length) > 0) {
        var rep = $.NSBitmapImageRep.imageRepWithData(tiff);
        if (rep && !rep.isNil()) {
          var pngData = rep.representationUsingTypeProperties($.NSBitmapImageFileTypePNG, $({}));
          if (pngData && !pngData.isNil()) {
            out.ok = true;
            out.kind = 'tiff';
            out.mime = 'image/png';
            out.b64 = ObjC.unwrap(pngData.base64EncodedStringWithOptions(0));
          }
        }
      }
      if (!out.ok && Boolean($.NSImage.canInitWithPasteboard(pb))) {
        var nsimg = $.NSImage.alloc.initWithPasteboard(pb);
        if (nsimg && !nsimg.isNil()) {
          var tiffRep = nsimg.TIFFRepresentation;
          if (tiffRep && !tiffRep.isNil() && Number(tiffRep.length) > 0) {
            var imgRep = $.NSBitmapImageRep.imageRepWithData(tiffRep);
            if (imgRep && !imgRep.isNil()) {
              var pngData2 = imgRep.representationUsingTypeProperties($.NSBitmapImageFileTypePNG, $({}));
              if (pngData2 && !pngData2.isNil() && Number(pngData2.length) > 0) {
                out.ok = true;
                out.kind = 'nsimage';
                out.mime = 'image/png';
                out.b64 = ObjC.unwrap(pngData2.base64EncodedStringWithOptions(0));
              }
            }
          }
        }
      }
    }
  }
  JSON.stringify(out);
}
`

func readDarwinClipboardImageWithMeta() ([]byte, string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	rawOut, err := exec.CommandContext(ctx, "osascript", "-l", "JavaScript", "-e", darwinReadImageBytesJXA).Output()
	if err != nil {
		return nil, "", "", err
	}
	var parsed struct {
		OK      bool   `json:"ok"`
		Kind    string `json:"kind"`
		FileURL string `json:"file_url"`
		Mime    string `json:"mime"`
		B64     string `json:"b64"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(rawOut), &parsed); err != nil {
		return nil, "", "", err
	}
	// Check public.file-url FIRST (before public.tiff / B64) so macOS Finder image file copies
	// read the actual raster image file on disk instead of Finder's 512x512 file-type icon TIFF!
	if localPath, hdr, ok := resolveFileURLImagePath(parsed.FileURL); ok {
		if b, rerr := os.ReadFile(localPath); rerr == nil && len(b) > 0 {
			return b, filepath.Base(localPath), hdr.Mime, nil
		}
	}
	if shouldSuppressFinderIconFallback(parsed.FileURL, parsed.Kind) {
		return nil, "", "", ErrNoClipboardImage
	}
	if parsed.OK && parsed.B64 != "" {
		b, err := base64.StdEncoding.DecodeString(parsed.B64)
		if err != nil {
			return nil, "", "", err
		}
		return b, "", parsed.Mime, nil
	}
	return nil, "", "", ErrNoClipboardImage
}

// --- Linux wl-paste / xclip Fallback ---

func probeLinuxClipboard() (*core.ClipboardMedia, error) {
	ctx, cancel := context.WithTimeout(context.Background(), clipboardProbeTimeout)
	defer cancel()

	clip := &core.ClipboardMedia{CreatedAt: time.Now().UTC()}
	var typesOut []byte
	var useWayland bool

	if _, err := exec.LookPath("wl-paste"); err == nil {
		if out, werr := exec.CommandContext(ctx, "wl-paste", "--list-types").Output(); werr == nil {
			typesOut = out
			useWayland = true
		}
	}
	if len(typesOut) == 0 {
		if _, err := exec.LookPath("xclip"); err == nil {
			if out, xerr := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-t", "TARGETS", "-o").Output(); xerr == nil {
				typesOut = out
			}
		}
	}
	if len(typesOut) == 0 {
		return clip, nil
	}

	typesStr := string(typesOut)
	if strings.Contains(typesStr, "text/plain") || strings.Contains(typesStr, "UTF8_STRING") {
		clip.HasText = true
	}

	var imgMime string
	for _, candidate := range []string{"image/png", "image/jpeg", "image/webp", "image/gif"} {
		if strings.Contains(typesStr, candidate) {
			imgMime = candidate
			break
		}
	}
	if imgMime == "" {
		return clip, nil
	}

	var imgBytes []byte
	if useWayland {
		imgBytes, _ = exec.CommandContext(ctx, "wl-paste", "--type", imgMime).Output()
	} else {
		imgBytes, _ = exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-t", imgMime, "-o").Output()
	}
	if len(imgBytes) == 0 {
		return clip, nil
	}

	clip.HasImage = true
	clip.Mime = imgMime
	clip.Bytes = int64(len(imgBytes))
	clip.SHA256 = SHA256Hex(imgBytes)
	clip.ID = "clip-" + shortHash(clip.SHA256)
	clip.Name = "clipboard" + extForMime(imgMime)
	clip.Source = "clipboard"
	if hdr, herr := InspectImageBytes(imgBytes); herr == nil {
		clip.Width = hdr.Width
		clip.Height = hdr.Height
		clip.EstTokens = hdr.EstTokens
	}
	return clip, nil
}

func readLinuxClipboardImageBytes() ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	for _, candidate := range []string{"image/png", "image/jpeg", "image/webp", "image/gif"} {
		if _, err := exec.LookPath("wl-paste"); err == nil {
			if out, werr := exec.CommandContext(ctx, "wl-paste", "--type", candidate).Output(); werr == nil && len(out) > 0 {
				return out, candidate, nil
			}
		}
		if _, err := exec.LookPath("xclip"); err == nil {
			if out, xerr := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-t", candidate, "-o").Output(); xerr == nil && len(out) > 0 {
				return out, candidate, nil
			}
		}
	}
	return nil, "", ErrNoClipboardImage
}

func clearLinuxClipboardImage() (bool, error) {
	plain, _ := ReadClipboardText()
	ctx, cancel := context.WithTimeout(context.Background(), clipboardWriteTimeout)
	defer cancel()

	if _, err := exec.LookPath("wl-copy"); err == nil {
		_ = exec.CommandContext(ctx, "wl-copy", "--clear").Run()
		if plain != "" {
			_ = WriteClipboardText(plain)
			return true, nil
		}
		return false, nil
	}
	if _, err := exec.LookPath("xclip"); err == nil {
		cmd := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-i")
		cmd.Stdin = strings.NewReader(plain)
		if err := cmd.Run(); err != nil {
			return false, err
		}
		return plain != "", nil
	}
	return false, nil
}

func writeClipboardImageAndText(imgBytes []byte, mime string, plainText string) error {
	switch runtime.GOOS {
	case "darwin":
		tmpFile, err := os.CreateTemp("", "agy-hud-clip-*"+extForMime(mime))
		if err != nil {
			return err
		}
		tmpPath := tmpFile.Name()
		defer os.Remove(tmpPath)
		if _, err := tmpFile.Write(imgBytes); err != nil {
			_ = tmpFile.Close()
			return err
		}
		_ = tmpFile.Close()

		pasteType := "public.png"
		if mime == "image/jpeg" {
			pasteType = "public.jpeg"
		}
		jxa := `
ObjC.import('AppKit');
ObjC.import('Foundation');
var env = $.NSProcessInfo.processInfo.environment;
var imgPath = ObjC.unwrap(env.objectForKey('AGY_CLIP_IMG_PATH'));
var ptype = ObjC.unwrap(env.objectForKey('AGY_CLIP_TYPE'));
var txtObj = env.objectForKey('AGY_CLIP_TEXT');
var txt = txtObj && !txtObj.isNil() ? ObjC.unwrap(txtObj) : '';
var data = $.NSData.dataWithContentsOfFile($(imgPath));
if (!data || data.isNil()) { throw new Error('failed to read temp image'); }
var pb = $.NSPasteboard.generalPasteboard;
pb.clearContents;
var item = $.NSPasteboardItem.alloc.init;
item.setDataForType(data, $(ptype));
if (txt.length > 0) {
  item.setStringForType($(txt), $.NSPasteboardTypeString);
}
pb.writeObjects($.NSArray.arrayWithObject(item));
`
		ctx, cancel := context.WithTimeout(context.Background(), clipboardWriteTimeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, "osascript", "-l", "JavaScript", "-e", jxa)
		cmd.Env = append(os.Environ(),
			"AGY_CLIP_IMG_PATH="+tmpPath,
			"AGY_CLIP_TYPE="+pasteType,
			"AGY_CLIP_TEXT="+plainText,
		)
		return cmd.Run()

	case "linux":
		ctx, cancel := context.WithTimeout(context.Background(), clipboardWriteTimeout)
		defer cancel()
		if _, err := exec.LookPath("wl-copy"); err == nil {
			cmd := exec.CommandContext(ctx, "wl-copy", "--type", mime)
			cmd.Stdin = bytes.NewReader(imgBytes)
			return cmd.Run()
		}
		if _, err := exec.LookPath("xclip"); err == nil {
			cmd := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-t", mime, "-i")
			cmd.Stdin = bytes.NewReader(imgBytes)
			return cmd.Run()
		}
		return errors.New("media: no clipboard utility found (wl-copy/xclip)")
	default:
		return nil
	}
}

func extForMime(mime string) string {
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "application/pdf":
		return ".pdf"
	default:
		return ".bin"
	}
}

func shortHash(sha string) string {
	if len(sha) >= 8 {
		return sha[:8]
	}
	return sha
}
