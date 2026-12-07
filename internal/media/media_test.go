package media

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

func setupHermeticMediaEnv(t *testing.T) (pluginData, appData string) {
	t.Helper()
	pluginData = t.TempDir()
	appData = t.TempDir()
	t.Setenv("AGY_HUD_DATA_DIR", "")
	t.Setenv("PLUGIN_DATA", pluginData)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", appData)
	return pluginData, appData
}

func makeSyntheticPNG(t *testing.T, w, h int, noisy bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewSource(42))
	var noiseLUT [256]uint8
	for i := range noiseLUT {
		noiseLUT[i] = uint8(rng.Intn(28))
	}
	for y := 0; y < h; y++ {
		rowOff := y * img.Stride
		gBase := uint8((y * 255) / max(1, h))
		for x := 0; x < w; x++ {
			r := uint8((x * 255) / max(1, w))
			g := gBase
			b := uint8(((x + y) * 127) / max(1, w+h))
			a := uint8(255)
			if noisy {
				idx := (x*7 + y*13) & 0xFF
				r ^= noiseLUT[idx]
				g ^= noiseLUT[(idx+53)&0xFF]
				b ^= noiseLUT[(idx+113)&0xFF]
			} else if x < w/4 && y < h/4 {
				a = 0 // transparent corner
			}
			off := rowOff + x*4
			img.Pix[off] = r
			img.Pix[off+1] = g
			img.Pix[off+2] = b
			img.Pix[off+3] = a
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode failed: %v", err)
	}
	return buf.Bytes()
}

func makeSyntheticJPEG(t *testing.T, w, h, quality int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 211) & 0xFF),
				G: uint8((y * 173) & 0xFF),
				B: uint8(((x ^ y) * 97) & 0xFF),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatalf("jpeg.Encode failed: %v", err)
	}
	return buf.Bytes()
}

func makeSyntheticGIF(t *testing.T, w, h int) []byte {
	t.Helper()
	pal := color.Palette{
		color.RGBA{20, 30, 40, 255},
		color.RGBA{240, 90, 70, 255},
		color.RGBA{80, 210, 140, 255},
		color.RGBA{90, 130, 250, 255},
	}
	img := image.NewPaletted(image.Rect(0, 0, w, h), pal)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetColorIndex(x, y, uint8((x/4+y/4)%len(pal)))
		}
	}
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatalf("gif.Encode failed: %v", err)
	}
	return buf.Bytes()
}

func makeWebPVP8LossyHeader(w, h int) []byte {
	payload := make([]byte, 10)
	// Frame tag: keyframe (bit 0 == 0)
	payload[0] = 0x10
	payload[1] = 0x00
	payload[2] = 0x00
	// VP8 start code
	payload[3] = 0x9D
	payload[4] = 0x01
	payload[5] = 0x2A
	binary.LittleEndian.PutUint16(payload[6:8], uint16(w&0x3FFF))
	binary.LittleEndian.PutUint16(payload[8:10], uint16(h&0x3FFF))
	return wrapRIFFWebP("VP8 ", payload)
}

func makeWebPVP8LLosslessHeader(w, h int) []byte {
	payload := make([]byte, 5)
	payload[0] = 0x2F // VP8L magic byte
	bits := uint32((w-1)&0x3FFF) | (uint32((h-1)&0x3FFF) << 14)
	binary.LittleEndian.PutUint32(payload[1:5], bits)
	return wrapRIFFWebP("VP8L", payload)
}

func makeWebPVP8XExtendedHeader(w, h int) []byte {
	payload := make([]byte, 10)
	payload[0] = 0x10 // alpha flag
	wm1 := w - 1
	hm1 := h - 1
	payload[4] = byte(wm1)
	payload[5] = byte(wm1 >> 8)
	payload[6] = byte(wm1 >> 16)
	payload[7] = byte(hm1)
	payload[8] = byte(hm1 >> 8)
	payload[9] = byte(hm1 >> 16)
	return wrapRIFFWebP("VP8X", payload)
}

func wrapRIFFWebP(fourCC string, chunkPayload []byte) []byte {
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	var sz [4]byte
	binary.LittleEndian.PutUint32(sz[:], uint32(4+8+len(chunkPayload)))
	buf.Write(sz[:])
	buf.WriteString("WEBP")
	buf.WriteString(fourCC)
	binary.LittleEndian.PutUint32(sz[:], uint32(len(chunkPayload)))
	buf.Write(sz[:])
	buf.Write(chunkPayload)
	return buf.Bytes()
}

func TestInspectImageHeadersAllFormats(t *testing.T) {
	setupHermeticMediaEnv(t)

	pngBuf := makeSyntheticPNG(t, 1440, 900, false)
	jpgBuf := makeSyntheticJPEG(t, 1920, 1080, 85)
	gifBuf := makeSyntheticGIF(t, 640, 480)
	vp8Buf := makeWebPVP8LossyHeader(1280, 720)
	vp8lBuf := makeWebPVP8LLosslessHeader(2560, 1440)
	vp8xBuf := makeWebPVP8XExtendedHeader(3024, 1964)

	// Also build a Progressive JPEG (SOF2 = 0xC2) preceded by a 4 KiB EXIF APP1 block!
	var progJPEG bytes.Buffer
	progJPEG.Write([]byte{0xFF, 0xD8})                         // SOI
	progJPEG.Write([]byte{0xFF, 0xE1, 0x10, 0x02})             // APP1 length = 4098
	progJPEG.Write(bytes.Repeat([]byte("E"), 4096))            // EXIF payload
	progJPEG.Write([]byte{0xFF, 0xFF, 0xC2, 0x00, 0x11, 0x08}) // fill 0xFF + SOF2 + len 17 + 8-bit
	var dim [4]byte
	binary.BigEndian.PutUint16(dim[0:2], 1337) // height
	binary.BigEndian.PutUint16(dim[2:4], 2048) // width
	progJPEG.Write(dim[:])
	progJPEG.Write(make([]byte, 10))

	cases := []struct {
		name   string
		data   []byte
		mime   string
		format string
		w, h   int
	}{
		{"PNG IHDR", pngBuf, "image/png", "png", 1440, 900},
		{"JPEG SOF0", jpgBuf, "image/jpeg", "jpeg", 1920, 1080},
		{"JPEG SOF2 + EXIF", progJPEG.Bytes(), "image/jpeg", "jpeg", 2048, 1337},
		{"GIF89a", gifBuf, "image/gif", "gif", 640, 480},
		{"WebP VP8 lossy", vp8Buf, "image/webp", "webp", 1280, 720},
		{"WebP VP8L lossless", vp8lBuf, "image/webp", "webp", 2560, 1440},
		{"WebP VP8X extended", vp8xBuf, "image/webp", "webp", 3024, 1964},
	}

	tmpDir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			hdr, err := InspectImageBytes(tc.data)
			elapsed := time.Since(start)
			if err != nil {
				t.Fatalf("InspectImageBytes failed: %v", err)
			}
			if hdr.Mime != tc.mime || hdr.Format != tc.format || hdr.Width != tc.w || hdr.Height != tc.h {
				t.Fatalf("got %+v, want %s %dx%d", hdr, tc.mime, tc.w, tc.h)
			}
			if hdr.EstTokens <= 0 {
				t.Fatalf("expected positive EstTokens, got %d", hdr.EstTokens)
			}
			if elapsed > 5*time.Millisecond {
				t.Fatalf("header inspection took too long: %v", elapsed)
			}

			// Verify InspectImageFile handles both small headers and >512B EXIF JPEGs.
			fpath := filepath.Join(tmpDir, strings.ReplaceAll(tc.name, " ", "_")+".img")
			if err := os.WriteFile(fpath, tc.data, 0o600); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}
			fhdr, ferr := InspectImageFile(fpath)
			if ferr != nil {
				t.Fatalf("InspectImageFile failed: %v", ferr)
			}
			if fhdr.Width != tc.w || fhdr.Height != tc.h || fhdr.Mime != tc.mime {
				t.Fatalf("InspectImageFile mismatch: %+v", fhdr)
			}
		})
	}

	if EstImageTokens(0, 100) != 0 {
		t.Fatalf("expected 0 tokens for invalid dimensions")
	}
	if EstImageTokens(16, 16) != 85 {
		t.Fatalf("expected 85-token floor for tiny icon, got %d", EstImageTokens(16, 16))
	}
	if _, err := InspectImageBytes([]byte("not an image at all")); err == nil {
		t.Fatalf("expected error on non-image bytes")
	}
}

func TestOptimizeImageFileDownscalesAndShrinks(t *testing.T) {
	setupHermeticMediaEnv(t)

	// Generate a large noisy 2560x1600 Retina PNG screenshot.
	retinaPNG := makeSyntheticPNG(t, 2560, 1600, true)
	imgPath := filepath.Join(t.TempDir(), "retina-shot.png")
	if err := os.WriteFile(imgPath, retinaPNG, 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	res, err := OptimizeImageFile(imgPath, "", 1280)
	if err != nil {
		t.Fatalf("OptimizeImageFile failed: %v", err)
	}
	if res.Width != 1280 || res.Height != 800 {
		t.Fatalf("expected 1280x800 downscale, got %dx%d", res.Width, res.Height)
	}
	if res.SavedPct < 70.0 {
		t.Fatalf("expected >=70%% byte reduction on noisy Retina screenshot, got %.1f%% (%d -> %d bytes)",
			res.SavedPct, res.OrigBytes, res.Bytes)
	}

	// Verify optimized file on disk has valid PNG header with 1280x800 dimensions.
	hdr, err := InspectImageFile(imgPath)
	if err != nil {
		t.Fatalf("InspectImageFile after optimize failed: %v", err)
	}
	if hdr.Width != 1280 || hdr.Height != 800 || hdr.Mime != "image/png" {
		t.Fatalf("unexpected header after optimize: %+v", hdr)
	}

	// Test JPEG optimization as well.
	bigJPG := makeSyntheticJPEG(t, 2400, 1800, 98)
	jpgPath := filepath.Join(t.TempDir(), "photo.jpg")
	if err := os.WriteFile(jpgPath, bigJPG, 0o600); err != nil {
		t.Fatalf("WriteFile jpg: %v", err)
	}
	jres, err := OptimizeImageFile(jpgPath, jpgPath, 1280)
	if err != nil {
		t.Fatalf("OptimizeImageFile JPEG failed: %v", err)
	}
	if jres.Width != 1280 || jres.Height != 960 || jres.Bytes >= jres.OrigBytes {
		t.Fatalf("unexpected JPEG optimize result: %+v", jres)
	}
}

func TestClipboardProbeOptimizeAndSafeClearPreservesText(t *testing.T) {
	setupHermeticMediaEnv(t)

	retinaPNG := makeSyntheticPNG(t, 2400, 1500, true)
	mockFile := filepath.Join(t.TempDir(), "mock-clipboard.json")
	initialState := MockClipboardState{
		ChangeCount: 10,
		Text:        "important prompt text from browser copy",
		ImageBase64: base64.StdEncoding.EncodeToString(retinaPNG),
		Mime:        "image/png",
	}
	if err := core.WriteJSONAtomic(mockFile, initialState); err != nil {
		t.Fatalf("WriteJSONAtomic mock clipboard: %v", err)
	}
	t.Setenv("AGY_HUD_MOCK_CLIPBOARD", mockFile)

	// 1. ProbeClipboard detects both image and text, and caches metadata.
	clip, err := ProbeClipboard(true)
	if err != nil {
		t.Fatalf("ProbeClipboard failed: %v", err)
	}
	if !clip.HasImage || !clip.HasText || clip.Width != 2400 || clip.Height != 1500 {
		t.Fatalf("unexpected ProbeClipboard output: %+v", clip)
	}

	// Cached probe with same ChangeCount should hit cache cleanly.
	clipCached, err := ProbeClipboard(false)
	if err != nil || clipCached.Width != 2400 {
		t.Fatalf("cached ProbeClipboard failed: %+v, %v", clipCached, err)
	}

	// 2. OptimizeClipboardImage shrinks image to <=1280px while preserving text!
	optClip, err := OptimizeClipboardImage(1280)
	if err != nil {
		t.Fatalf("OptimizeClipboardImage failed: %v", err)
	}
	if !optClip.HasImage || !optClip.HasText || optClip.Width != 1280 || optClip.Height != 800 {
		t.Fatalf("unexpected optimized clipboard: %+v", optClip)
	}
	if optClip.Bytes >= clip.Bytes {
		t.Fatalf("expected optimized clipboard bytes (%d) < original (%d)", optClip.Bytes, clip.Bytes)
	}

	// 3. StageClipboard stages the optimized clipboard image into HUD tray.
	staged, err := StageClipboard("conv-clip")
	if err != nil {
		t.Fatalf("StageClipboard failed: %v", err)
	}
	if staged.Width != 1280 || staged.Source != "clipboard" {
		t.Fatalf("unexpected staged clipboard item: %+v", staged)
	}

	// 4. ClearClipboardImage removes image data while PRESERVING plain text!
	if err := ClearClipboardImage(); err != nil {
		t.Fatalf("ClearClipboardImage failed: %v", err)
	}
	afterClear, err := ProbeClipboard(true)
	if err != nil {
		t.Fatalf("ProbeClipboard after clear failed: %v", err)
	}
	if afterClear.HasImage {
		t.Fatalf("expected HasImage=false after ClearClipboardImage, got %+v", afterClear)
	}
	if !afterClear.HasText {
		t.Fatalf("expected HasText=true preserved after ClearClipboardImage!")
	}
	gotText, err := ReadClipboardText()
	if err != nil || gotText != initialState.Text {
		t.Fatalf("preserved text = %q, want %q (err=%v)", gotText, initialState.Text, err)
	}
}

func TestClipboardFileURLPriorityAndBasenameMatching(t *testing.T) {
	setupHermeticMediaEnv(t)

	tmpDir := t.TempDir()
	realImgPath := filepath.Join(tmpDir, "architecture_diagram.png")
	realPNG := makeSyntheticPNG(t, 320, 200, false)
	if err := os.WriteFile(realImgPath, realPNG, 0o600); err != nil {
		t.Fatalf("write realImgPath: %v", err)
	}
	// Simulate macOS Finder also placing a small file-type icon image representation alongside public.file-url.
	fakeIconPNG := makeSyntheticPNG(t, 16, 16, false)
	fileURI := (&url.URL{Scheme: "file", Path: realImgPath}).String()

	mockFile := filepath.Join(tmpDir, "mock-clipboard.json")
	if err := core.WriteJSONAtomic(mockFile, MockClipboardState{
		ChangeCount: 1,
		Text:        "architecture_diagram.png",
		FileURL:     fileURI,
		ImageBase64: base64.StdEncoding.EncodeToString(fakeIconPNG),
		Mime:        "image/png",
	}); err != nil {
		t.Fatalf("write mock clipboard: %v", err)
	}
	t.Setenv("AGY_HUD_MOCK_CLIPBOARD", mockFile)

	// 1. ProbeClipboard prioritizes FileURL over fake icon bytes and reports Source="file-url".
	clip, err := ProbeClipboard(true)
	if err != nil {
		t.Fatalf("ProbeClipboard failed: %v", err)
	}
	if !clip.HasImage || clip.Source != "file-url" || clip.Path != realImgPath ||
		clip.Name != "architecture_diagram.png" || clip.Width != 320 || clip.Height != 200 {
		t.Fatalf("unexpected ProbeClipboard file-url result: %+v", clip)
	}

	// 2. ReadClipboardImageWithMeta & StageClipboard prioritize FileURL and preserve filename.
	data, name, mime, err := ReadClipboardImageWithMeta()
	if err != nil {
		t.Fatalf("ReadClipboardImageWithMeta failed: %v", err)
	}
	if name != "architecture_diagram.png" || mime != "image/png" || !bytes.Equal(data, realPNG) {
		t.Fatalf("ReadClipboardImageWithMeta got name=%q mime=%q len=%d, want realPNG len=%d",
			name, mime, len(data), len(realPNG))
	}
	stagedClip, err := StageClipboard("conv-fileurl-clip")
	if err != nil {
		t.Fatalf("StageClipboard failed: %v", err)
	}
	if stagedClip.Name != "architecture_diagram.png" || stagedClip.Width != 320 || stagedClip.Height != 200 {
		t.Fatalf("StageClipboard did not preserve Finder file-url image/name: %+v", stagedClip)
	}

	// 3. StageClipboardMatchingBasename matches exact & case-insensitive bare basename only.
	stagedMatch, err := StageClipboardMatchingBasename("conv-fileurl-match", "ARCHITECTURE_DIAGRAM.PNG")
	if err != nil {
		t.Fatalf("StageClipboardMatchingBasename failed: %v", err)
	}
	if stagedMatch.Name != "architecture_diagram.png" || stagedMatch.Source != "pasted" || stagedMatch.Width != 320 {
		t.Fatalf("unexpected StageClipboardMatchingBasename result: %+v", stagedMatch)
	}
	for _, badInput := range []string{"", "other.png", "/tmp/architecture_diagram.png", `dir\architecture_diagram.png`, "architecture_diagram.png\nextra"} {
		if item, berr := StageClipboardMatchingBasename("conv-fileurl-match", badInput); berr == nil || item != nil {
			t.Fatalf("expected ErrNoClipboardImage for %q, got item=%+v err=%v", badInput, item, berr)
		}
	}

	// 4. Normal ImageBase64 clipboard (Source="clipboard", no FileURL): keeps default "clipboard.png"
	//    and NEVER triggers StageClipboardMatchingBasename even when clipboard text equals "foo.png"!
	if err := core.WriteJSONAtomic(mockFile, MockClipboardState{
		ChangeCount: 2,
		Text:        "foo.png",
		ImageBase64: base64.StdEncoding.EncodeToString(fakeIconPNG),
		Mime:        "image/png",
	}); err != nil {
		t.Fatal(err)
	}
	stagedNorm, err := StageClipboard("conv-normal-clip")
	if err != nil {
		t.Fatalf("StageClipboard normal failed: %v", err)
	}
	if stagedNorm.Name != "clipboard.png" {
		t.Fatalf("expected default clipboard.png for normal mock clipboard, got %q", stagedNorm.Name)
	}
	if item, berr := StageClipboardMatchingBasename("conv-normal-clip", "foo.png"); berr == nil || item != nil {
		t.Fatalf("plain clipboard image must not match basename paste, got item=%+v err=%v", item, berr)
	}

	// 5. Plain text clipboard ("foo.png" copied from editor): StageClipboardMatchingBasename MUST reject!
	if err := core.WriteJSONAtomic(mockFile, MockClipboardState{
		ChangeCount: 3,
		Text:        "foo.png",
	}); err != nil {
		t.Fatal(err)
	}
	if item, berr := StageClipboardMatchingBasename("conv-plain-text", "foo.png"); berr == nil || item != nil {
		t.Fatalf("plain text clipboard foo.png must not be intercepted, got item=%+v err=%v", item, berr)
	}

	// 6. macOS Finder non-image file copies (.md / folder) carry a file-type icon as public.tiff or NSImage
	//    (com.apple.icns): verify shouldSuppressFinderIconFallback suppresses icon fallback while keeping
	//    explicit png/jpeg or empty/stale file URLs intact, and remote file:// hosts are rejected.
	nonImagePath := filepath.Join(tmpDir, "README.md")
	if err := os.WriteFile(nonImagePath, []byte("# notes\n"), 0o600); err != nil {
		t.Fatalf("write README.md: %v", err)
	}
	nonImageURI := (&url.URL{Scheme: "file", Path: nonImagePath}).String()
	dirURI := (&url.URL{Scheme: "file", Path: tmpDir}).String()
	missingURI := (&url.URL{Scheme: "file", Path: filepath.Join(tmpDir, "missing.md")}).String()
	remoteURI := "file://otherhost" + realImgPath

	if _, _, ok := resolveFileURLImagePath(remoteURI); ok {
		t.Fatalf("resolveFileURLImagePath must reject non-localhost file URI %q", remoteURI)
	}
	if !shouldSuppressFinderIconFallback(nonImageURI, "tiff") ||
		!shouldSuppressFinderIconFallback(nonImageURI, "nsimage") ||
		!shouldSuppressFinderIconFallback(dirURI, "tiff") {
		t.Fatalf("expected Finder icon fallback suppression for existing non-image file/dir URLs")
	}
	if shouldSuppressFinderIconFallback(nonImageURI, "png") ||
		shouldSuppressFinderIconFallback(nonImageURI, "jpeg") ||
		shouldSuppressFinderIconFallback("", "tiff") ||
		shouldSuppressFinderIconFallback(missingURI, "tiff") {
		t.Fatalf("unexpected Finder icon fallback suppression for png/jpeg or empty/missing file URL")
	}
}

func TestStagedMediaTrayDedupSelectiveRemovePinAndConsume(t *testing.T) {
	setupHermeticMediaEnv(t)
	convID := "conv-tray-test"

	img1 := makeSyntheticPNG(t, 800, 600, false)
	img2 := makeSyntheticJPEG(t, 1024, 768, 85)
	img3 := makeSyntheticGIF(t, 320, 240)

	s1, err := StageBytes(convID, "before-ui.png", "image/png", img1, "file")
	if err != nil {
		t.Fatalf("StageBytes #1: %v", err)
	}
	// Duplicate SHA-256 stage should return s1 without adding a second entry!
	s1Dup, err := StageBytes(convID, "duplicate-name.png", "image/png", img1, "file")
	if err != nil {
		t.Fatalf("StageBytes dup: %v", err)
	}
	if s1Dup.ID != s1.ID {
		t.Fatalf("SHA-256 dedup failed: got ID %q vs %q", s1Dup.ID, s1.ID)
	}

	s2, err := StageBytes(convID, "console-err.jpg", "image/jpeg", img2, "file")
	if err != nil {
		t.Fatalf("StageBytes #2: %v", err)
	}
	s3, err := StageBytes(convID, "anim.gif", "image/gif", img3, "file")
	if err != nil {
		t.Fatalf("StageBytes #3: %v", err)
	}

	list, err := ListStaged(convID)
	if err != nil || len(list) != 3 {
		t.Fatalf("expected 3 staged items, got %d (err=%v)", len(list), err)
	}

	// Selective [×] deletion via "#2" removes ONLY s2, leaving s1 and s3 intact with stable IDs!
	if err := RemoveStaged(convID, "#2"); err != nil {
		t.Fatalf("RemoveStaged(#2) failed: %v", err)
	}
	if _, serr := os.Stat(s2.Path); !os.IsNotExist(serr) {
		t.Fatalf("expected removed item #2 disk file to be deleted")
	}

	list, _ = ListStaged(convID)
	if len(list) != 2 || list[0].ID != s1.ID || list[0].Index != 1 || list[1].ID != s3.ID || list[1].Index != 2 {
		t.Fatalf("unexpected list after #2 removal: %+v", list)
	}

	// Pin item #1 (`s1`), then run ClearStaged — only unpinned `s3` should be cleared!
	pinned, err := TogglePin(convID, s1.ID)
	if err != nil || !pinned.Pinned {
		t.Fatalf("TogglePin failed: %+v, %v", pinned, err)
	}
	if err := ClearStaged(convID); err != nil {
		t.Fatalf("ClearStaged failed: %v", err)
	}
	list, _ = ListStaged(convID)
	if len(list) != 1 || list[0].ID != s1.ID || !list[0].Pinned {
		t.Fatalf("expected ClearStaged to preserve pinned item s1, got: %+v", list)
	}

	// Stage another unpinned item (`s2` again) and call ConsumeForInvocation:
	// both pinned + unpinned are returned for this turn, unpinned is archived into BrainDir/scratch/hud-staged/,
	// and only pinned remains in StagedManifestPath!
	_, _ = StageBytes(convID, "console-err.jpg", "image/jpeg", img2, "file")
	consumed, err := ConsumeForInvocation(convID)
	if err != nil || len(consumed) != 2 {
		t.Fatalf("ConsumeForInvocation expected 2 items, got %d (err=%v)", len(consumed), err)
	}
	for _, c := range consumed {
		if _, serr := os.Stat(c.Path); serr != nil {
			t.Fatalf("consumed item path %q must remain readable for agent turn: %v", c.Path, serr)
		}
	}

	afterConsume, _ := ListStaged(convID)
	if len(afterConsume) != 1 || afterConsume[0].ID != s1.ID {
		t.Fatalf("expected only pinned item to remain after ConsumeForInvocation, got %+v", afterConsume)
	}
}

func TestArchiveStagedForNativeSubmitPruneAndPendingMerge(t *testing.T) {
	setupHermeticMediaEnv(t)
	convID := "conv-native-archive"
	t.Setenv("AGY_HUD_WRAP_ID", "win-archive-5")
	pendingID := "pending-win-archive-5"

	// Empty staged returns nil, nil without error.
	emptyPaths, err := ArchiveStagedForNativeSubmit(convID)
	if err != nil || len(emptyPaths) != 0 {
		t.Fatalf("expected nil, nil on empty tray, got paths=%v err=%v", emptyPaths, err)
	}

	// Seed old (>10m) and recent (<10m) files inside SubmittedMediaArchiveDir to verify pruning.
	archiveDir := core.SubmittedMediaArchiveDir()
	if err := os.MkdirAll(archiveDir, 0o700); err != nil {
		t.Fatal(err)
	}
	oldArchive := filepath.Join(archiveDir, "1000-1-stale.png")
	recentArchive := filepath.Join(archiveDir, "2000-1-recent.png")
	_ = os.WriteFile(oldArchive, []byte("stale"), 0o600)
	_ = os.WriteFile(recentArchive, []byte("recent"), 0o600)
	oldTime := time.Now().Add(-15 * time.Minute)
	recentTime := time.Now().Add(-2 * time.Minute)
	_ = os.Chtimes(oldArchive, oldTime, oldTime)
	_ = os.Chtimes(recentArchive, recentTime, recentTime)

	// Stage 2 items on convID (1 unpinned with spaces + non-ASCII name, 1 pinned).
	imgUnpinned := makeSyntheticPNG(t, 320, 200, false)
	imgPinned := makeSyntheticJPEG(t, 400, 300, 85)
	sUnpinned, err := StageBytes(convID, "My Screenshot 截图 (1).png", "image/png", imgUnpinned, "clipboard")
	if err != nil {
		t.Fatalf("StageBytes unpinned: %v", err)
	}
	sPinned, err := StageBytes(convID, "design ref.jpg", "image/jpeg", imgPinned, "file")
	if err != nil {
		t.Fatalf("StageBytes pinned: %v", err)
	}
	if _, err := TogglePin(convID, sPinned.ID); err != nil {
		t.Fatalf("TogglePin conv: %v", err)
	}

	// Stage 2 Turn-0 items on pending-<wrapID> (1 unpinned, 1 pinned).
	imgPendingUnpinned := makeSyntheticGIF(t, 120, 90)
	imgPendingPinned := makeSyntheticPNG(t, 160, 120, true)
	pUnpinned, err := StageBytes(pendingID, "turn0 err shot.gif", "image/gif", imgPendingUnpinned, "clipboard")
	if err != nil {
		t.Fatalf("StageBytes pending unpinned: %v", err)
	}
	pPinned, err := StageBytes(pendingID, "turn0 spec.png", "image/png", imgPendingPinned, "file")
	if err != nil {
		t.Fatalf("StageBytes pending pinned: %v", err)
	}
	if _, err := TogglePin(pendingID, pPinned.ID); err != nil {
		t.Fatalf("TogglePin pending: %v", err)
	}

	paths, err := ArchiveStagedForNativeSubmit(convID)
	if err != nil {
		t.Fatalf("ArchiveStagedForNativeSubmit failed: %v", err)
	}
	if len(paths) != 4 {
		t.Fatalf("expected 4 archived paths (2 conv + 2 pending), got %d: %v", len(paths), paths)
	}

	for i, p := range paths {
		if filepath.Dir(p) != archiveDir {
			t.Fatalf("path[%d] %q not in archiveDir %q", i, p, archiveDir)
		}
		base := filepath.Base(p)
		if strings.ContainsAny(base, " \t\r\n") {
			t.Fatalf("archived filename %q contains whitespace", base)
		}
		for j := 0; j < len(base); j++ {
			if base[j] > 127 {
				t.Fatalf("archived filename %q contains non-ASCII byte 0x%x", base, base[j])
			}
		}
		info, serr := os.Stat(p)
		if serr != nil || info.Size() == 0 {
			t.Fatalf("archived file %q missing or empty: err=%v", p, serr)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("archived file %q mode = %04o, want 0600", p, info.Mode().Perm())
		}
	}

	// Verify archive pruning: stale (>10m) removed, recent (<10m) kept.
	if _, serr := os.Stat(oldArchive); !os.IsNotExist(serr) {
		t.Fatalf("expected >10m archive file pruned, err=%v", serr)
	}
	if _, serr := os.Stat(recentArchive); serr != nil {
		t.Fatalf("expected <10m archive file kept, err=%v", serr)
	}

	// Verify unpinned source files removed from both convID and pendingID.
	if _, serr := os.Stat(sUnpinned.Path); !os.IsNotExist(serr) {
		t.Fatalf("expected conv unpinned source deleted")
	}
	if _, serr := os.Stat(pUnpinned.Path); !os.IsNotExist(serr) {
		t.Fatalf("expected pending unpinned source deleted")
	}

	// Verify both pinned items remain in ListStaged(convID) and pending manifest is cleared.
	remaining, err := ListStaged(convID)
	if err != nil || len(remaining) != 2 {
		t.Fatalf("expected 2 pinned items remaining in convID, got %+v (err=%v)", remaining, err)
	}
	for _, it := range remaining {
		if !it.Pinned {
			t.Fatalf("unpinned item remained in manifest: %+v", it)
		}
		if _, serr := os.Stat(it.Path); serr != nil {
			t.Fatalf("pinned item file missing on disk: %q (%v)", it.Path, serr)
		}
	}
	if _, serr := os.Stat(core.StagedManifestPath(pendingID)); !os.IsNotExist(serr) {
		t.Fatalf("expected merged pending manifest removed")
	}

	// Verify ArchiveStagedForNativeSubmitWithWrap deduplicates SHA-256 & migrates pinned items
	// even when AGY_HUD_WRAP_ID is NOT set in the parent process environment!
	t.Setenv("AGY_HUD_WRAP_ID", "")
	convWrap := "conv-native-wrap-explicit"
	const explicitWrapID = "win-parent-no-env"
	explicitPendingID := "pending-" + explicitWrapID
	dupImg := makeSyntheticPNG(t, 100, 80, false)
	pinImg := makeSyntheticJPEG(t, 120, 90, 80)
	if _, err := StageBytes(convWrap, "dup.png", "image/png", dupImg, "pasted"); err != nil {
		t.Fatal(err)
	}
	if _, err := StageBytes(explicitPendingID, "dup-copy.png", "image/png", dupImg, "pasted"); err != nil {
		t.Fatal(err)
	}
	pOnly, err := StageBytes(explicitPendingID, "pinned-turn0.jpg", "image/jpeg", pinImg, "file")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TogglePin(explicitPendingID, pOnly.ID); err != nil {
		t.Fatal(err)
	}

	dedupPaths, err := ArchiveStagedForNativeSubmitWithWrap(convWrap, explicitWrapID)
	if err != nil {
		t.Fatalf("ArchiveStagedForNativeSubmitWithWrap failed: %v", err)
	}
	if len(dedupPaths) != 2 {
		t.Fatalf("expected 2 deduplicated archived paths (dup + pinned), got %d: %v", len(dedupPaths), dedupPaths)
	}
	if _, serr := os.Stat(core.StagedManifestPath(explicitPendingID)); !os.IsNotExist(serr) {
		t.Fatalf("expected explicit pending manifest removed after merge")
	}
	remWrap, err := ListStaged(convWrap)
	if err != nil || len(remWrap) != 1 || remWrap[0].ID != pOnly.ID || !remWrap[0].Pinned {
		t.Fatalf("expected pinned item migrated into %s, got %+v (err=%v)", convWrap, remWrap, err)
	}
}

func TestConsumeForInvocationDrainsPendingWrapItems(t *testing.T) {
	setupHermeticMediaEnv(t)
	convID := "conv-consume-pending"
	t.Setenv("AGY_HUD_WRAP_ID", "win-consume-9")
	pendingID := "pending-win-consume-9"

	img1 := makeSyntheticPNG(t, 200, 150, false)
	img2 := makeSyntheticJPEG(t, 240, 180, 80)

	p1, err := StageBytes(pendingID, "turn0-unpinned.png", "image/png", img1, "clipboard")
	if err != nil {
		t.Fatalf("StageBytes p1: %v", err)
	}
	p2, err := StageBytes(pendingID, "turn0-pinned.jpg", "image/jpeg", img2, "file")
	if err != nil {
		t.Fatalf("StageBytes p2: %v", err)
	}
	if _, err := TogglePin(pendingID, p2.ID); err != nil {
		t.Fatalf("TogglePin p2: %v", err)
	}

	consumed, err := ConsumeForInvocation(convID)
	if err != nil || len(consumed) != 2 {
		t.Fatalf("ConsumeForInvocation expected 2 drained items, got %d (err=%v)", len(consumed), err)
	}
	for _, c := range consumed {
		if _, serr := os.Stat(c.Path); serr != nil {
			t.Fatalf("consumed path %q missing: %v", c.Path, serr)
		}
	}
	if _, serr := os.Stat(p1.Path); !os.IsNotExist(serr) {
		t.Fatalf("expected pending unpinned source file removed after consume")
	}
	if _, serr := os.Stat(core.StagedManifestPath(pendingID)); !os.IsNotExist(serr) {
		t.Fatalf("expected pending manifest cleared after consume")
	}

	kept, err := ListStaged(convID)
	if err != nil || len(kept) != 1 || kept[0].ID != p2.ID || !kept[0].Pinned {
		t.Fatalf("expected pinned item migrated into convID after consume, got %+v (err=%v)", kept, err)
	}
}

func TestDetectRecentScreenshotsSkipsOldAndStaged(t *testing.T) {
	setupHermeticMediaEnv(t)
	shotDir := t.TempDir()
	t.Setenv("AGY_HUD_SCREENSHOT_DIR", shotDir)
	convID := "conv-shots"

	recentPath := filepath.Join(shotDir, "Screenshot 2026-12-04 at 11.40.00.png")
	oldPath := filepath.Join(shotDir, "Screenshot 2026-12-04 at 09.00.00.png")
	if err := os.WriteFile(recentPath, makeSyntheticPNG(t, 640, 400, false), 0o600); err != nil {
		t.Fatalf("write recent screenshot: %v", err)
	}
	if err := os.WriteFile(oldPath, makeSyntheticJPEG(t, 640, 400, 80), 0o600); err != nil {
		t.Fatalf("write old screenshot: %v", err)
	}
	past := time.Now().Add(-10 * time.Minute)
	_ = os.Chtimes(oldPath, past, past)

	shots, err := DetectRecentScreenshots(90*time.Second, convID)
	if err != nil {
		t.Fatalf("DetectRecentScreenshots failed: %v", err)
	}
	if len(shots) != 1 || shots[0].Path != filepath.Clean(recentPath) {
		t.Fatalf("expected 1 recent screenshot, got %+v", shots)
	}

	// Once staged in convID, DetectRecentScreenshots must skip it!
	if _, err := StageFile(convID, recentPath, "screenshot"); err != nil {
		t.Fatalf("StageFile screenshot failed: %v", err)
	}
	shotsAfterStage, err := DetectRecentScreenshots(90*time.Second, convID)
	if err != nil || len(shotsAfterStage) != 0 {
		t.Fatalf("expected 0 un-staged screenshots after staging, got %+v (err=%v)", shotsAfterStage, err)
	}
}

func TestSessionMediaManagerAndDeleteArtifactRPC(t *testing.T) {
	setupHermeticMediaEnv(t)
	convID := "conv-session-media"

	brainDir := core.BrainDir(convID)
	uploadedPath := filepath.Join(brainDir, ".user_uploaded", "wireframe.png")
	scratchPath := filepath.Join(brainDir, "scratch", "chart.png")
	if err := core.WriteBytesAtomic(uploadedPath, makeSyntheticPNG(t, 500, 300, false), 0o600); err != nil {
		t.Fatalf("write uploaded: %v", err)
	}
	if err := core.WriteBytesAtomic(scratchPath, makeSyntheticPNG(t, 400, 250, false), 0o600); err != nil {
		t.Fatalf("write scratch: %v", err)
	}

	// Write a transcript.jsonl referencing uploadedPath + a remote media:// artifact URI.
	stepIdx := uint32(3)
	tLine := core.TranscriptStepLine{
		StepIndex: &stepIdx,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Media: []core.TranscriptMedia{
			{MimeType: "image/png", URI: "file://" + uploadedPath},
			{MimeType: "image/webp", URI: "media://artifact-remote-99"},
		},
	}
	if err := core.AppendJSONL(core.TranscriptPath(convID), tLine); err != nil {
		t.Fatalf("AppendJSONL transcript: %v", err)
	}

	items, err := ListSessionMedia(convID)
	if err != nil {
		t.Fatalf("ListSessionMedia failed: %v", err)
	}
	// Should deduplicate uploadedPath + include scratchPath + include media://artifact-remote-99 = 3 items!
	if len(items) != 3 {
		t.Fatalf("expected 3 deduplicated session media items, got %d: %+v", len(items), items)
	}

	// Install hermetic in-memory RoundTripper (no TCP socket needed inside sandbox) to test
	// LanguageServerService/DeleteMediaArtifact Connect HTTP+JSON RPC contract.
	var gotHost, gotPath, gotCSRF, gotConnectVer, gotURI string
	origClient := rpcHTTPClient
	rpcHTTPClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotHost = r.URL.Host
			gotPath = r.URL.Path
			gotCSRF = r.Header.Get("x-codeium-csrf-token")
			gotConnectVer = r.Header.Get("Connect-Protocol-Version")
			body, _ := io.ReadAll(r.Body)
			var req map[string]string
			_ = json.Unmarshal(body, &req)
			gotURI = req["uri"]
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{}`)),
			}, nil
		}),
	}
	t.Cleanup(func() { rpcHTTPClient = origClient })

	t.Setenv("ANTIGRAVITY_LS_ADDRESS", "127.0.0.1:49200")
	t.Setenv("ANTIGRAVITY_CSRF_TOKEN", "secret-csrf-token-123")

	if err := DeleteSessionMedia(convID, scratchPath); err != nil {
		t.Fatalf("DeleteSessionMedia failed: %v", err)
	}
	if gotHost != "127.0.0.1:49200" {
		t.Fatalf("unexpected RPC host: %q", gotHost)
	}
	if gotPath != "/exa.language_server_pb.LanguageServerService/DeleteMediaArtifact" {
		t.Fatalf("unexpected RPC path: %q", gotPath)
	}
	if gotCSRF != "secret-csrf-token-123" || gotConnectVer != "1" {
		t.Fatalf("unexpected RPC headers: csrf=%q connect=%q", gotCSRF, gotConnectVer)
	}
	if gotURI != "file://"+filepath.Clean(scratchPath) {
		t.Fatalf("unexpected RPC uri: %q", gotURI)
	}
	if _, serr := os.Stat(scratchPath); !os.IsNotExist(serr) {
		t.Fatalf("expected local scratch file to be deleted")
	}
}

func TestDeleteSessionMediaConfinementSymlinkEscapeAndDotDotFilenames(t *testing.T) {
	setupHermeticMediaEnv(t)
	t.Setenv("ANTIGRAVITY_LS_ADDRESS", "")
	t.Setenv("ANTIGRAVITY_CSRF_TOKEN", "")

	convID := "conv-confinement"
	brainDir := core.BrainDir(convID)
	if err := os.MkdirAll(filepath.Join(brainDir, "scratch"), 0o700); err != nil {
		t.Fatalf("MkdirAll scratch: %v", err)
	}

	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.png")
	pngData := makeSyntheticPNG(t, 32, 32, false)
	if err := os.WriteFile(outsideFile, pngData, 0o600); err != nil {
		t.Fatalf("WriteFile outsideFile: %v", err)
	}

	// 1. Lexical `../` traversal outside BrainDir must be rejected and leave file intact.
	traversalTarget := filepath.Join(brainDir, "..", filepath.Base(outsideDir), "secret.png")
	if err := DeleteSessionMedia(convID, traversalTarget); err == nil {
		t.Fatalf("expected DeleteSessionMedia to reject ../ traversal")
	}

	// 2. Intermediate symlink inside BrainDir (`<brainDir>/escape -> outsideDir`) must be blocked!
	symlinkDir := filepath.Join(brainDir, "escape")
	if err := os.Symlink(outsideDir, symlinkDir); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	if err := DeleteSessionMedia(convID, filepath.Join(symlinkDir, "secret.png")); err == nil {
		t.Fatalf("expected DeleteSessionMedia to block intermediate symlink directory escape")
	}
	if _, serr := os.Stat(outsideFile); serr != nil {
		t.Fatalf("outsideFile was unexpectedly deleted via symlink escape: %v", serr)
	}

	// 3. External `transcript.jsonl` `read_file` reference outside BrainDir/StagedMediaDir with no LS RPC
	// MUST return an error (never false-success nil) and leave the external file intact!
	stepIdx := uint32(1)
	tLine := core.TranscriptStepLine{
		StepIndex: &stepIdx,
		ToolCalls: []core.TranscriptToolCall{
			{Name: "read_file", Args: map[string]any{"Path": outsideFile}},
		},
	}
	if err := core.AppendJSONL(core.TranscriptPath(convID), tLine); err != nil {
		t.Fatalf("AppendJSONL: %v", err)
	}
	if err := DeleteSessionMedia(convID, outsideFile); err == nil {
		t.Fatalf("expected error deleting external transcript read_file media when LS RPC is inactive")
	}
	if _, serr := os.Stat(outsideFile); serr != nil {
		t.Fatalf("external transcript read_file image must remain untouched: %v", serr)
	}

	// 4. Legitimate file named `..shot.png` inside `<brainDir>/scratch/` MUST succeed!
	dotDotInside := filepath.Join(brainDir, "scratch", "..shot.png")
	if err := os.WriteFile(dotDotInside, pngData, 0o600); err != nil {
		t.Fatalf("WriteFile ..shot.png: %v", err)
	}
	if err := DeleteSessionMedia(convID, dotDotInside); err != nil {
		t.Fatalf("expected legitimate ..shot.png inside BrainDir to delete cleanly, got: %v", err)
	}
	if _, serr := os.Stat(dotDotInside); !os.IsNotExist(serr) {
		t.Fatalf("expected ..shot.png to be deleted")
	}

	// 5. `up-<filename>` ID cleanly deletes `<BrainDir(convID)>/.user_uploaded/<filename>` and blocks traversal!
	uploadedDir := filepath.Join(brainDir, ".user_uploaded")
	if err := os.MkdirAll(uploadedDir, 0o700); err != nil {
		t.Fatalf("MkdirAll .user_uploaded: %v", err)
	}
	upFile := filepath.Join(uploadedDir, "uploaded_media_123.png")
	if err := os.WriteFile(upFile, pngData, 0o600); err != nil {
		t.Fatalf("WriteFile uploaded_media_123.png: %v", err)
	}
	if err := DeleteSessionMedia(convID, "up-uploaded_media_123.png"); err != nil {
		t.Fatalf("DeleteSessionMedia(up-uploaded_media_123.png) failed: %v", err)
	}
	if _, serr := os.Stat(upFile); !os.IsNotExist(serr) {
		t.Fatalf("expected %s deleted via up- ID", upFile)
	}
	if err := DeleteSessionMedia(convID, "up-../../etc/passwd"); err == nil {
		t.Fatalf("expected DeleteSessionMedia to reject traversal in up- ID")
	}
}

func TestRenderImagePreviewKittyITerm2AndHalfBlock(t *testing.T) {
	setupHermeticMediaEnv(t)

	// Noisy 240x180 PNG so base64 exceeds 4096 bytes and exercises multi-chunk Kitty framing!
	noisyPNG := makeSyntheticPNG(t, 240, 180, true)
	imgPath := filepath.Join(t.TempDir(), "preview.png")
	if err := os.WriteFile(imgPath, noisyPNG, 0o600); err != nil {
		t.Fatalf("WriteFile preview.png: %v", err)
	}

	// 1. Kitty Graphics Protocol (chunked)
	kittyOut, err := RenderImagePreview(imgPath, 24, 10, "kitty")
	if err != nil {
		t.Fatalf("RenderImagePreview(kitty) failed: %v", err)
	}
	if !strings.HasPrefix(kittyOut, "\x1b_Ga=T,f=100,") || !strings.HasSuffix(kittyOut, "\x1b\\") {
		t.Fatalf("invalid Kitty sequence framing")
	}
	if !strings.Contains(kittyOut, ",m=1;") || !strings.Contains(kittyOut, "\x1b_Gm=0;") {
		t.Fatalf("expected multi-chunk Kitty m=1 ... m=0 framing for >4KB PNG")
	}

	// 2. iTerm2 Inline Images (OSC 1337)
	itermOut, err := RenderImagePreview(imgPath, 24, 10, "iterm2")
	if err != nil {
		t.Fatalf("RenderImagePreview(iterm2) failed: %v", err)
	}
	if !strings.HasPrefix(itermOut, "\x1b]1337;File=inline=1;") || !strings.HasSuffix(itermOut, "\x07") {
		t.Fatalf("invalid iTerm2 OSC 1337 sequence")
	}

	// 3. Universal 24-bit TrueColor Unicode Half-Block (`▀`) including transparency!
	transPNG := makeSyntheticPNG(t, 32, 16, false)
	hbOut, err := RenderImageBytesPreview(transPNG, 16, 6, "halfblock")
	if err != nil {
		t.Fatalf("RenderImageBytesPreview(halfblock) failed: %v", err)
	}
	if !strings.Contains(hbOut, "▀") || !strings.Contains(hbOut, "\x1b[38;2;") || !strings.HasSuffix(hbOut, "\x1b[0m") {
		t.Fatalf("expected 24-bit TrueColor half-block output with reset")
	}
	rows := strings.Split(hbOut, "\n")
	if len(rows) > 6 {
		t.Fatalf("half-block output exceeded maxRows=6: got %d rows", len(rows))
	}

	// 4. Auto mode inside tmux always picks universal halfblock, and TERM=xterm-ghostty picks kitty even without TERM_PROGRAM.
	t.Setenv("TMUX", "")
	t.Setenv("KITTY_WINDOW_ID", "")
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("TERM", "xterm-ghostty")
	if got := ResolvePreviewMode("auto"); got != "kitty" {
		t.Fatalf("expected kitty for TERM=xterm-ghostty, got %q", got)
	}
	t.Setenv("TMUX", "/tmp/tmux-501/default,123,0")
	t.Setenv("KITTY_WINDOW_ID", "1")
	if got := ResolvePreviewMode("auto"); got != "halfblock" {
		t.Fatalf("expected halfblock inside tmux, got %q", got)
	}
}

func TestBuildHiResPlacementLosslessPNGAndZoomPan(t *testing.T) {
	setupHermeticMediaEnv(t)

	if KittyDeleteAllSeq != "\x1b_Ga=d,d=A,q=2\x1b\\" {
		t.Fatalf("unexpected KittyDeleteAllSeq: %q", KittyDeleteAllSeq)
	}

	// Wide 2322x444 synthetic Retina screenshot PNG.
	widePNG := makeSyntheticPNG(t, 2322, 444, true)
	tmpDir := t.TempDir()
	widePath := filepath.Join(tmpDir, "wide-retina.png")
	if err := os.WriteFile(widePath, widePNG, 0o600); err != nil {
		t.Fatalf("WriteFile wide-retina.png: %v", err)
	}

	const canvasCols = 100
	const canvasRows = 30

	// 1. Lossless Native PNG Fast-Path at Fit zoom (1.0): keeps full 2322x444 resolution!
	fitKitty, err := BuildHiResPlacement(HiResPlacementSpec{
		Path:       widePath,
		Protocol:   "kitty",
		CanvasCols: canvasCols,
		CanvasRows: canvasRows,
		CellPxW:    20.0,
		CellPxH:    40.0,
		Zoom:       1.0,
	})
	if err != nil {
		t.Fatalf("BuildHiResPlacement(kitty fit) failed: %v", err)
	}
	if fitKitty.Protocol != "kitty" {
		t.Fatalf("Protocol = %q, want kitty", fitKitty.Protocol)
	}
	if fitKitty.OrigW != 2322 || fitKitty.OrigH != 444 {
		t.Fatalf("Orig = %dx%d, want 2322x444", fitKitty.OrigW, fitKitty.OrigH)
	}
	if fitKitty.PixelW != 2322 || fitKitty.PixelH != 444 {
		t.Fatalf("Pixel = %dx%d, want exact lossless 2322x444 (not capped at 640)", fitKitty.PixelW, fitKitty.PixelH)
	}
	if fitKitty.CellW < 1 || fitKitty.CellW > canvasCols || fitKitty.CellH < 1 || fitKitty.CellH > canvasRows {
		t.Fatalf("Cell size %dx%d out of canvas bounds %dx%d", fitKitty.CellW, fitKitty.CellH, canvasCols, canvasRows)
	}
	if fitKitty.OffsetCol < 0 || fitKitty.OffsetCol+fitKitty.CellW > canvasCols ||
		fitKitty.OffsetRow < 0 || fitKitty.OffsetRow+fitKitty.CellH > canvasRows {
		t.Fatalf("Offsets (%d,%d) + size (%d,%d) overflow canvas (%d,%d)",
			fitKitty.OffsetCol, fitKitty.OffsetRow, fitKitty.CellW, fitKitty.CellH, canvasCols, canvasRows)
	}
	if !strings.HasPrefix(fitKitty.EscapePayload, "\x1b_Ga=T,f=100,i=1,") ||
		!strings.Contains(fitKitty.EscapePayload, ",C=1,q=2,m=1;") ||
		!strings.Contains(fitKitty.EscapePayload, "\x1b_Gm=0;") ||
		!strings.HasSuffix(fitKitty.EscapePayload, "\x1b\\") {
		t.Fatalf("invalid Kitty chunked APC payload framing")
	}

	// Verify every Kitty chunk is <=4096 base64 bytes and reassembles byte-identically to widePNG!
	var reassembled strings.Builder
	chunks := strings.Split(strings.TrimSuffix(fitKitty.EscapePayload, "\x1b\\"), "\x1b\\")
	if len(chunks) < 2 {
		t.Fatalf("expected multi-chunk Kitty APC for 2322x444 PNG, got %d chunk(s)", len(chunks))
	}
	for i, ch := range chunks {
		semi := strings.IndexByte(ch, ';')
		if semi < 0 {
			t.Fatalf("chunk %d missing ';': %q", i, ch)
		}
		b64Part := ch[semi+1:]
		if len(b64Part) > kittyMaxChunkBytes {
			t.Fatalf("chunk %d base64 len = %d > %d", i, len(b64Part), kittyMaxChunkBytes)
		}
		reassembled.WriteString(b64Part)
	}
	decodedLossless, err := base64.StdEncoding.DecodeString(reassembled.String())
	if err != nil {
		t.Fatalf("base64 decode Kitty payload: %v", err)
	}
	if !bytes.Equal(decodedLossless, widePNG) {
		t.Fatalf("Kitty fast-path payload did not preserve original PNG bytes losslessly (got %d bytes vs %d)",
			len(decodedLossless), len(widePNG))
	}

	// 2. Zoom 2.0 + Pan (-1, 0) vs (+1, 0) across Kitty, iTerm2, and halfblock.
	kittyLeft, err := BuildHiResPlacement(HiResPlacementSpec{
		Path:       widePath,
		Protocol:   "kitty",
		CanvasCols: canvasCols,
		CanvasRows: canvasRows,
		Zoom:       2.0,
		PanX:       -1.0,
		PanY:       0.0,
	})
	if err != nil {
		t.Fatalf("BuildHiResPlacement(kitty zoom left) failed: %v", err)
	}
	kittyRight, err := BuildHiResPlacement(HiResPlacementSpec{
		Path:       widePath,
		Protocol:   "kitty",
		CanvasCols: canvasCols,
		CanvasRows: canvasRows,
		Zoom:       2.0,
		PanX:       1.0,
		PanY:       0.0,
	})
	if err != nil {
		t.Fatalf("BuildHiResPlacement(kitty zoom right) failed: %v", err)
	}
	if kittyLeft.PixelW != 1161 || kittyLeft.PixelH != 222 || kittyRight.PixelW != 1161 || kittyRight.PixelH != 222 {
		t.Fatalf("zoom 2.0 cropped pixels = left %dx%d / right %dx%d, want 1161x222",
			kittyLeft.PixelW, kittyLeft.PixelH, kittyRight.PixelW, kittyRight.PixelH)
	}
	if kittyLeft.EscapePayload == kittyRight.EscapePayload {
		t.Fatalf("expected PanX -1.0 and +1.0 at Zoom 2.0 to crop distinct regions")
	}
	if !strings.Contains(kittyLeft.EscapePayload, "C=1,q=2") {
		t.Fatalf("zoomed Kitty payload missing C=1,q=2")
	}

	// iTerm2 OSC 1337 with doNotMoveCursor=1 and Zoom 2.0 + Pan
	itermLeft, err := BuildHiResPlacement(HiResPlacementSpec{
		Path:       widePath,
		Protocol:   "iterm2",
		CanvasCols: canvasCols,
		CanvasRows: canvasRows,
		Zoom:       2.0,
		PanX:       -1.0,
		PanY:       0.0,
	})
	if err != nil {
		t.Fatalf("BuildHiResPlacement(iterm2 zoom left) failed: %v", err)
	}
	if itermLeft.Protocol != "iterm2" || itermLeft.PixelW != 1161 || itermLeft.PixelH != 222 {
		t.Fatalf("unexpected iTerm2 placement: proto=%q px=%dx%d", itermLeft.Protocol, itermLeft.PixelW, itermLeft.PixelH)
	}
	if !strings.HasPrefix(itermLeft.EscapePayload, "\x1b]1337;File=inline=1;") ||
		!strings.Contains(itermLeft.EscapePayload, ";preserveAspectRatio=1;doNotMoveCursor=1:") ||
		!strings.HasSuffix(itermLeft.EscapePayload, "\x07") {
		t.Fatalf("invalid iTerm2 OSC 1337 framing with doNotMoveCursor=1")
	}
	colonIdx := strings.LastIndexByte(itermLeft.EscapePayload, ':')
	itermB64 := itermLeft.EscapePayload[colonIdx+1 : len(itermLeft.EscapePayload)-1]
	itermPNGBytes, err := base64.StdEncoding.DecodeString(itermB64)
	if err != nil {
		t.Fatalf("decode iTerm2 base64 PNG: %v", err)
	}
	itermHdr, err := InspectImageBytes(itermPNGBytes)
	if err != nil || itermHdr.Width != 1161 || itermHdr.Height != 222 {
		t.Fatalf("iTerm2 embedded PNG header = %+v (err=%v), want 1161x222", itermHdr, err)
	}

	// Halfblock 24-bit TrueColor with Zoom 2.0 + Pan (-1, 0) vs (+1, 0)
	hbLeft, err := BuildHiResPlacement(HiResPlacementSpec{
		Path:       widePath,
		Protocol:   "halfblock",
		CanvasCols: canvasCols,
		CanvasRows: canvasRows,
		Zoom:       2.0,
		PanX:       -1.0,
		PanY:       0.0,
	})
	if err != nil {
		t.Fatalf("BuildHiResPlacement(halfblock zoom left) failed: %v", err)
	}
	hbRight, err := BuildHiResPlacement(HiResPlacementSpec{
		Path:       widePath,
		Protocol:   "halfblock",
		CanvasCols: canvasCols,
		CanvasRows: canvasRows,
		Zoom:       2.0,
		PanX:       1.0,
		PanY:       0.0,
	})
	if err != nil {
		t.Fatalf("BuildHiResPlacement(halfblock zoom right) failed: %v", err)
	}
	if hbLeft.Protocol != "halfblock" || hbLeft.EscapePayload != "" {
		t.Fatalf("unexpected halfblock metadata: proto=%q payloadLen=%d", hbLeft.Protocol, len(hbLeft.EscapePayload))
	}
	if len(hbLeft.HalfBlockRows) == 0 || len(hbLeft.HalfBlockRows) > canvasRows {
		t.Fatalf("halfblock rows = %d, want 1..%d", len(hbLeft.HalfBlockRows), canvasRows)
	}
	if hbLeft.CellW < 1 || hbLeft.CellW > canvasCols || hbLeft.CellH != len(hbLeft.HalfBlockRows) {
		t.Fatalf("halfblock cell bounds %dx%d vs rows %d (canvas %dx%d)",
			hbLeft.CellW, hbLeft.CellH, len(hbLeft.HalfBlockRows), canvasCols, canvasRows)
	}
	if hbLeft.OffsetCol < 0 || hbLeft.OffsetCol+hbLeft.CellW > canvasCols ||
		hbLeft.OffsetRow < 0 || hbLeft.OffsetRow+hbLeft.CellH > canvasRows {
		t.Fatalf("halfblock centered rect overflows canvas: off=(%d,%d) size=(%d,%d) canvas=(%d,%d)",
			hbLeft.OffsetCol, hbLeft.OffsetRow, hbLeft.CellW, hbLeft.CellH, canvasCols, canvasRows)
	}
	if hbLeft.PixelW != hbLeft.CellW || hbLeft.PixelH != len(hbLeft.HalfBlockRows)*2 {
		t.Fatalf("halfblock Pixel=%dx%d, want %dx%d", hbLeft.PixelW, hbLeft.PixelH, hbLeft.CellW, len(hbLeft.HalfBlockRows)*2)
	}
	if !strings.Contains(hbLeft.HalfBlockRows[0], "▀") {
		t.Fatalf("expected halfblock row to contain '▀'")
	}
	if strings.Join(hbLeft.HalfBlockRows, "\n") == strings.Join(hbRight.HalfBlockRows, "\n") {
		t.Fatalf("expected halfblock PanX -1.0 and +1.0 to render distinct image regions")
	}

	// 3. Oversized >2560px PNG scales cleanly within Retina budget, and invalid paths error cleanly.
	hugePath := filepath.Join(tmpDir, "huge.png")
	if err := os.WriteFile(hugePath, makeSyntheticPNG(t, 3000, 1000, false), 0o600); err != nil {
		t.Fatalf("WriteFile huge.png: %v", err)
	}
	hugePlace, err := BuildHiResPlacement(HiResPlacementSpec{
		Path:       hugePath,
		Protocol:   "kitty",
		CanvasCols: 120,
		CanvasRows: 40,
		Zoom:       1.0,
	})
	if err != nil {
		t.Fatalf("BuildHiResPlacement(huge) failed: %v", err)
	}
	if hugePlace.OrigW != 3000 || hugePlace.OrigH != 1000 || hugePlace.PixelW > 2560 || hugePlace.PixelH > 1600 {
		t.Fatalf("unexpected huge downscale: orig=%dx%d px=%dx%d", hugePlace.OrigW, hugePlace.OrigH, hugePlace.PixelW, hugePlace.PixelH)
	}

	if _, err := BuildHiResPlacement(HiResPlacementSpec{Path: ""}); err == nil {
		t.Fatalf("expected error on empty path")
	}
	if _, err := BuildHiResPlacement(HiResPlacementSpec{Path: filepath.Join(tmpDir, "missing.png")}); err == nil {
		t.Fatalf("expected error on missing file")
	}
}

func BenchmarkInspectImageBytes(b *testing.B) {
	vp8x := makeWebPVP8XExtendedHeader(3024, 1964)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		hdr, err := InspectImageBytes(vp8x)
		if err != nil || hdr.Width != 3024 {
			b.Fatalf("unexpected: %v", err)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}
