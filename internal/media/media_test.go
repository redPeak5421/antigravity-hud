package media

import (
	"bufio"; "bytes"; "encoding/base64"; "encoding/binary"; "encoding/json"; "fmt"; "image"; "image/color"
	"image/gif"; "image/jpeg"; "image/png"; "net"; "os"; "path/filepath"; "strings"; "testing"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"
)

func mkTestPNG(w, h int, noisy bool) ([]byte, *image.NRGBA) {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := uint8(255); if !noisy && x < w/4 && y < h/4 { a = 0 }
			r, g, b := uint8((x*255)/max(1, w)), uint8((y*255)/max(1, h)), uint8(((x+y)*127)/max(1, w+h))
			if noisy { r ^= uint8((x*7 + y*13) & 0x1F); g ^= uint8((x*11 + y*5) & 0x1F) }
			img.SetNRGBA(x, y, color.NRGBA{r, g, b, a})
		}
	}
	var buf bytes.Buffer; _ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); return buf.Bytes(), img
}
func setupEnv(tb testing.TB) string {
	tb.Helper(); d := tb.TempDir(); tb.Setenv("HOME", d); tb.Setenv("PLUGIN_DATA", filepath.Join(d, "pdata"))
	tb.Setenv("AGY_HUD_DATA_DIR", filepath.Join(d, "pdata")); tb.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(d, "appdata")); return d
}

func TestInspectAndTokens(t *testing.T) {
	d := setupEnv(t); pb, img := mkTestPNG(320, 180, false)
	var jb, gb bytes.Buffer; _ = jpeg.Encode(&jb, img, nil); _ = gif.Encode(&gb, img, nil)
	vp8x := make([]byte, 30); copy(vp8x, "RIFF"); binary.LittleEndian.PutUint32(vp8x[4:], 22); copy(vp8x[8:], "WEBPVP8X"); binary.LittleEndian.PutUint32(vp8x[16:], 10); vp8x[24], vp8x[25], vp8x[27], vp8x[28] = 0x3F, 0x01, 0xB3, 0x00 // 320x180
	vp8l := make([]byte, 25); copy(vp8l, "RIFF"); binary.LittleEndian.PutUint32(vp8l[4:], 17); copy(vp8l[8:], "WEBPVP8L"); binary.LittleEndian.PutUint32(vp8l[16:], 5); vp8l[20] = 0x2F; binary.LittleEndian.PutUint32(vp8l[21:], uint32(319)|(uint32(179)<<14))
	vp8 := make([]byte, 30); copy(vp8, "RIFF"); binary.LittleEndian.PutUint32(vp8[4:], 22); copy(vp8[8:], "WEBPVP8 "); binary.LittleEndian.PutUint32(vp8[16:], 10); vp8[23], vp8[24], vp8[25] = 0x9D, 0x01, 0x2A; binary.LittleEndian.PutUint16(vp8[26:], 320); binary.LittleEndian.PutUint16(vp8[28:], 180)
	for _, tc := range []struct{ name, mime string; b []byte }{{"png", "image/png", pb}, {"jpg", "image/jpeg", jb.Bytes()}, {"gif", "image/gif", gb.Bytes()}, {"vp8x", "image/webp", vp8x}, {"vp8l", "image/webp", vp8l}, {"vp8", "image/webp", vp8}} {
		h, err := InspectImageBytes(tc.b); if err != nil || h.Width != 320 || h.Height != 180 || h.Mime != tc.mime || h.EstTokens < 85 { t.Fatalf("%s: got %+v err=%v", tc.name, h, err) }
	}
	if _, err := InspectImageBytes([]byte("not an image")); err == nil { t.Fatal("expected error on corrupt bytes") }
	if EstImageTokens(0, 10) != 0 || EstImageTokens(4000, 3000) <= 85 { t.Fatal("EstImageTokens mismatch") }
	fp := filepath.Join(d, "a.png"); _ = os.WriteFile(fp, pb, 0o600)
	if h, err := InspectImageFile(fp); err != nil || h.Width != 320 { t.Fatalf("InspectImageFile: %+v %v", h, err) }
	if h, err := InspectImageHeader(bytes.NewReader(pb)); err != nil || h.Height != 180 { t.Fatalf("InspectImageHeader: %+v %v", h, err) }
	if DetectMediaMime("x.pdf", []byte("%PDF-1.7")) != "application/pdf" || DetectMediaMime("x.svg", nil) != "image/svg+xml" { t.Fatal("DetectMediaMime mismatch") }
	if sum, n, err := SHA256File(fp); err != nil || n != int64(len(pb)) || sum != SHA256Hex(pb) { t.Fatalf("SHA256 mismatch") }
}

func TestScaleOptimizeAndPreview(t *testing.T) {
	d := setupEnv(t); pb, img := mkTestPNG(2560, 1440, true); src := filepath.Join(d, "big.png"); dst := filepath.Join(d, "opt.png"); _ = os.WriteFile(src, pb, 0o600)
	if sc := ScaleImage(img, 1280, 720); sc.Bounds().Dx() != 1280 || sc.Bounds().Dy() != 720 { t.Fatalf("scale dims: %v", sc.Bounds()) }
	if ScaleImage(nil, 4, 4).Bounds().Dx() != 4 { t.Fatal("nil scale") }
	res, err := OptimizeImageFile(src, dst, 1280); if err != nil || res.Width != 1280 || res.SavedPct < 70 { t.Fatalf("optimize failed: %+v err=%v", res, err) }
	t.Setenv("AGY_HUD_IMAGE_PROTOCOL", ""); t.Setenv("TMUX", ""); t.Setenv("KITTY_WINDOW_ID", "1"); if ResolvePreviewMode("auto") != "kitty" { t.Fatal("expected kitty") }
	t.Setenv("TMUX", "/tmp/t"); if ResolvePreviewMode("auto") != "halfblock" { t.Fatal("tmux should force halfblock") }
	t.Setenv("TMUX", ""); t.Setenv("KITTY_WINDOW_ID", ""); t.Setenv("TERM", "xterm-256color"); t.Setenv("TERM_PROGRAM", "iTerm.app"); if ResolvePreviewMode("auto") != "iterm2" { t.Fatal("expected iterm2") }
	sp, _ := mkTestPNG(640, 360, true); spPath := filepath.Join(d, "small.png"); _ = os.WriteFile(spPath, sp, 0o600)
	pk, err := BuildHiResPlacement(HiResPlacementSpec{Path: spPath, Protocol: "kitty", CanvasCols: 80, CanvasRows: 24, Zoom: 1}); if err != nil || !strings.Contains(pk.EscapePayload, "i=1,") || !strings.Contains(pk.EscapePayload, ",C=1,q=2") || pk.PixelW != 640 || !strings.HasSuffix(pk.EscapePayload, "\x1b\\") { t.Fatalf("kitty lossless failed: %+v %v", pk, err) }
	var kb strings.Builder; for _, ch := range strings.Split(strings.TrimSuffix(pk.EscapePayload, "\x1b\\"), "\x1b\\") { if !strings.HasPrefix(ch, "\x1b_G") { t.Fatalf("bad kitty chunk: %q", ch[:min(16, len(ch))]) }; idx := strings.IndexByte(ch, ';'); if idx < 0 || len(ch[idx+1:]) > 4096 { t.Fatalf("kitty chunk len: %d", len(ch)) }; kb.WriteString(ch[idx+1:]) }
	if dec, err := base64.StdEncoding.DecodeString(kb.String()); err != nil || !bytes.Equal(dec, sp) { t.Fatalf("kitty roundtrip mismatch: err=%v len=%d/%d", err, len(dec), len(sp)) }
	pi, err := BuildHiResPlacement(HiResPlacementSpec{Path: spPath, Protocol: "iterm2", CanvasCols: 80, CanvasRows: 24, Zoom: 1}); if err != nil || !strings.Contains(pi.EscapePayload, "doNotMoveCursor=1") || !strings.HasSuffix(pi.EscapePayload, "\x07") { t.Fatalf("iterm2 failed: %v", err) }
	if col := strings.IndexByte(pi.EscapePayload, ':'); col < 0 { t.Fatal("iterm2 colon") } else if dec, err := base64.StdEncoding.DecodeString(pi.EscapePayload[col+1 : len(pi.EscapePayload)-1]); err != nil || !bytes.Equal(dec, sp) { t.Fatalf("iterm2 roundtrip mismatch: %v", err) }
	if piz, err := BuildHiResPlacement(HiResPlacementSpec{Path: spPath, Protocol: "iterm2", CanvasCols: 80, CanvasRows: 24, Zoom: 2, PanX: 0.5, PanY: -0.5}); err != nil || !strings.Contains(piz.EscapePayload, "doNotMoveCursor=1") { t.Fatalf("iterm2 zoom failed: %v", err) }
	ph, err := BuildHiResPlacement(HiResPlacementSpec{Path: spPath, Protocol: "halfblock", CanvasCols: 60, CanvasRows: 20, Zoom: 1}); if err != nil || len(ph.HalfBlockRows) == 0 || !strings.Contains(ph.HalfBlockRows[0], "▀") { t.Fatalf("halfblock failed: %+v %v", ph, err) }
	if s, err := RenderImagePreview(spPath, 40, 12, "halfblock"); err != nil || !strings.Contains(s, "▀") { t.Fatalf("RenderImagePreview: %v", err) }
	if s, err := RenderThumbnailANSI(spPath, 40, 12); err != nil || s == "" { t.Fatalf("RenderThumbnailANSI: %v", err) }
}

func TestClipboardStagedScreenshotsAndSession(t *testing.T) {
	d := setupEnv(t); pb, _ := mkTestPNG(400, 200, false); imgF := filepath.Join(d, "diagram.png"); _ = os.WriteFile(imgF, pb, 0o600)
	mockJSON := filepath.Join(d, "clip.json"); t.Setenv("AGY_HUD_MOCK_CLIPBOARD", mockJSON)
	_ = core.WriteJSONAtomic(mockJSON, &MockClipboardState{ChangeCount: 5, Text: "keep-me", FileURL: "file://" + imgF})
	clip, err := ProbeClipboard(true); if err != nil || !clip.HasImage || clip.Source != "file-url" || clip.Width != 400 { t.Fatalf("probe file-url: %+v %v", clip, err) }
	if st, err := StageClipboardMatchingBasename("c1", "diagram.png"); err != nil || st.Name != "diagram.png" { t.Fatalf("matching basename: %+v %v", st, err) }
	txtF := filepath.Join(d, "notes.txt"); _ = os.WriteFile(txtF, []byte("hi"), 0o600); if !shouldSuppressFinderIconFallback("file://"+txtF, "tiff") || shouldSuppressFinderIconFallback("file://"+txtF, "png") { t.Fatal("finder icon suppression mismatch") }
	_ = core.WriteJSONAtomic(mockJSON, &MockClipboardState{ChangeCount: 6, Text: "keep-me", ImageBase64: base64.StdEncoding.EncodeToString(pb), Mime: "image/png"})
	if opt, err := OptimizeClipboardImage(200); err != nil || opt.Width != 200 { t.Fatalf("opt clip: %+v %v", opt, err) }
	if err := ClearClipboardImage(); err != nil { t.Fatalf("clear clip: %v", err) }; if txt, _ := ReadClipboardText(); txt != "keep-me" { t.Fatalf("text lost: %q", txt) }
	if err := WriteClipboardText("updated"); err != nil { t.Fatalf("write text: %v", err) }; if txt, _ := ReadClipboardText(); txt != "updated" { t.Fatalf("read text: %q", txt) }
	// Staged tray + dedup + pin + wrap merge + archive prune + screenshots
	p2, _ := mkTestPNG(120, 90, false); it1, err := StageBytes("c2", "a.png", "image/png", pb, "file"); it1Dup, _ := StageBytes("c2", "dup.png", "image/png", pb, "file")
	if err != nil || it1.ID != it1Dup.ID { t.Fatalf("dedup failed: %+v vs %+v", it1, it1Dup) }
	it2, _ := StageBytes("c2", "b.png", "image/png", p2, "clipboard"); if _, err := TogglePin("c2", it2.ID); err != nil { t.Fatal(err) }
	t.Setenv("AGY_HUD_WRAP_ID", "w1"); _, _ = StageBytes("pending-w1", "p.png", "image/png", append(p2, 0), "pasted")
	oldArch := filepath.Join(core.SubmittedMediaArchiveDir(), "stale.png"); _ = core.WriteBytesAtomic(oldArch, []byte("x"), 0o600); oldT := time.Now().Add(-20 * time.Minute); _ = os.Chtimes(oldArch, oldT, oldT)
	paths, err := ArchiveStagedForNativeSubmitWithWrap("c2", "w1"); if err != nil || len(paths) != 3 { t.Fatalf("archive wrap: %v %v", paths, err) }
	if _, err := os.Stat(oldArch); !os.IsNotExist(err) { t.Fatal("expected stale archive pruned") }
	if rem, _ := ListStaged("c2"); len(rem) != 1 || !rem[0].Pinned { t.Fatalf("pinned not kept: %+v", rem) }
	if cons, err := ConsumeForInvocation("c2"); err != nil || len(cons) != 1 { t.Fatalf("consume: %+v %v", cons, err) }
	if err := ClearStaged("c2"); err != nil { t.Fatal(err) }; if rem, _ := ListStaged("c2"); len(rem) != 1 { t.Fatal("clear dropped pinned") }
	if err := RemoveStaged("c2", "#1"); err != nil { t.Fatal(err) }
	shotDir := filepath.Join(d, "shots"); _ = os.MkdirAll(shotDir, 0o700); shotF := filepath.Join(shotDir, "Screenshot 1.png"); _ = os.WriteFile(shotF, pb, 0o600); t.Setenv("AGY_HUD_SCREENSHOT_DIR", shotDir)
	if latest, err := LatestRecentScreenshot(time.Minute, "c2"); err != nil || latest == nil || latest.Name != "Screenshot 1.png" { t.Fatalf("screenshot: %+v %v", latest, err) }
	// Session media + confined delete + zero-net/http raw TCP Connect-RPC verification
	artF := filepath.Join(core.BrainDir("c3"), "scratch", "chart.png"); _ = core.WriteBytesAtomic(artF, pb, 0o600)
	upF := filepath.Join(core.BrainDir("c3"), ".user_uploaded", "pic.png"); _ = core.WriteBytesAtomic(upF, p2, 0o600)
	step := uint32(3); _ = core.AppendJSONL(core.TranscriptPath("c3"), core.TranscriptStepLine{StepIndex: &step, CreatedAt: time.Now().UTC().Format(time.RFC3339), Media: []core.TranscriptMedia{{URI: "media://r1", MimeType: "image/png"}}})
	sm, err := ListSessionMedia("c3"); if err != nil || len(sm) != 3 { t.Fatalf("session media: %d %v", len(sm), err) }
	if sm2, err := ListSessionMedia("c3"); err != nil || len(sm2) != 3 { t.Fatalf("memoized session media: %v", err) }
	var gotCSRF, gotURI string; origPost := rpcPostFunc; defer func() { rpcPostFunc = origPost }()
	rpcPostFunc = func(addr, csrf, ep string, p []byte) error { gotCSRF = csrf; var m map[string]string; _ = json.Unmarshal(p, &m); gotURI = m["uri"]; return nil }
	t.Setenv("ANTIGRAVITY_LS_ADDRESS", "127.0.0.1:9999"); t.Setenv("ANTIGRAVITY_CSRF_TOKEN", "tok-123")
	if err := DeleteSessionMedia("c3", "up-pic.png"); err != nil || gotCSRF != "tok-123" || !strings.HasSuffix(gotURI, "pic.png") { t.Fatalf("delete session media: %v csrf=%s uri=%s", err, gotCSRF, gotURI) }
	if _, err := os.Stat(upF); !os.IsNotExist(err) { t.Fatal("uploaded file not removed") }
	t.Setenv("ANTIGRAVITY_LS_ADDRESS", ""); if err := DeleteSessionMedia("c3", imgF); err == nil { t.Fatal("expected confinement rejection outside brain") }
	origDial, reqCh := rpcDial, make(chan string, 1); defer func() { rpcDial = origDial }()
	rpcDial = func(string, time.Duration) (net.Conn, error) {
		c1, c2 := net.Pipe()
		go func() { defer c2.Close(); r := bufio.NewReader(c2); var sb strings.Builder; for { l, e := r.ReadString('\n'); sb.WriteString(l); if e != nil || strings.TrimSpace(l) == "" { break } }; b := make([]byte, 19); _, _ = r.Read(b); sb.Write(b); reqCh <- sb.String(); _, _ = c2.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{}")) }()
		return c1, nil
	}
	if err := defaultRPCPost("127.0.0.1:42123", "csrf-hdr", deleteArtifactPath, []byte(`{"uri":"file:///x"}`)); err != nil { t.Fatalf("defaultRPCPost: %v", err) }
	if req := <-reqCh; !strings.Contains(req, "x-codeium-csrf-token: csrf-hdr") || !strings.Contains(req, "Connect-Protocol-Version: 1") || !strings.Contains(req, `{"uri":"file:///x"}`) { t.Fatalf("bad RPC req: %q", req) }
}

func TestWindowsWSLClipboardCrossPlatformScreenshotsAndMemo(t *testing.T) {
	d := setupEnv(t); pb, _ := mkTestPNG(240, 120, false); b64 := base64.StdEncoding.EncodeToString(pb)

	// 1. Windows/WSL2 PowerShell clipboard probe, read, write, and clear roundtrip via stubbed winPSRunFn.
	origRun := winPSRunFn; t.Cleanup(func() { winPSRunFn = origRun })
	var wroteB64, wroteTxt string; hasImg, hasTxt := true, true
	winPSRunFn = func(_ time.Duration, stdin []byte, env []string, script string) ([]byte, error) {
		switch script {
		case psClipRead:
			p := psClipPayload{HasText: hasTxt, HasImage: hasImg}
			if hasImg { p.Width, p.Height, p.Bytes, p.B64 = 240, 120, int64(len(pb)), b64 }
			return json.Marshal(p)
		case psClipWrite:
			wroteB64 = string(stdin)
			for _, kv := range env { if strings.HasPrefix(kv, "AGY_CLIP_TEXT=") { wroteTxt = strings.TrimPrefix(kv, "AGY_CLIP_TEXT=") } }
			return nil, nil
		case psClipClear:
			hasImg = false
			return json.Marshal(map[string]bool{"has_text": hasTxt})
		}
		return nil, fmt.Errorf("unexpected script")
	}
	clip, err := probePSClipboard()
	if err != nil || !clip.HasImage || !clip.HasText || clip.Width != 240 || clip.Height != 120 || clip.SHA256 != SHA256Hex(pb) { t.Fatalf("probePSClipboard: %+v %v", clip, err) }
	gotBytes, _, gotMime, err := readPSClipboardImage()
	if err != nil || gotMime != "image/png" || !bytes.Equal(gotBytes, pb) { t.Fatalf("readPSClipboardImage: mime=%s len=%d err=%v", gotMime, len(gotBytes), err) }
	if err := writePSClipboardImage(pb, "keep-text"); err != nil || wroteB64 != b64 || wroteTxt != "keep-text" { t.Fatalf("writePSClipboardImage: err=%v txt=%q", err, wroteTxt) }
	if keptTxt, err := clearPSClipboardImage(); err != nil || !keptTxt { t.Fatalf("clearPSClipboardImage: %v %v", keptTxt, err) }
	if clip2, err := probePSClipboard(); err != nil || clip2.HasImage || !clip2.HasText { t.Fatalf("post-clear probe: %+v %v", clip2, err) }

	// 2. Cross-platform screenshot discovery: Windows (USERPROFILE + OneDrive) & Linux XDG (env + user-dirs.dirs).
	t.Setenv("AGY_HUD_SCREENSHOT_DIR", "")
	od := filepath.Join(d, "OneDrive"); t.Setenv("OneDrive", od); t.Setenv("OneDriveConsumer", ""); t.Setenv("OneDriveCommercial", "")
	wDirs := screenshotDirsForOS("windows")
	hasPath := func(ds []shotDirSpec, want string) bool {
		cw := filepath.Clean(want)
		for _, x := range ds { if x.path == cw { return true } }
		return false
	}
	if !hasPath(wDirs, filepath.Join(d, "Pictures", "Screenshots")) || !hasPath(wDirs, filepath.Join(od, "Pictures", "Screenshots")) || !hasPath(wDirs, filepath.Join(d, "Desktop")) {
		t.Fatalf("windows screenshot dirs missing expected entries: %+v", wDirs)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(d, ".config")); t.Setenv("XDG_PICTURES_DIR", ""); t.Setenv("XDG_DESKTOP_DIR", "")
	_ = os.MkdirAll(filepath.Join(d, ".config"), 0o755)
	_ = os.WriteFile(filepath.Join(d, ".config", "user-dirs.dirs"), []byte("# comment\nXDG_PICTURES_DIR=\"$HOME/MyPhotos\"\nXDG_DESKTOP_DIR=\"$HOME/MyDesk\"\n"), 0o644)
	lDirs := screenshotDirsForOS("linux")
	if !hasPath(lDirs, filepath.Join(d, "MyPhotos", "Screenshots")) || !hasPath(lDirs, filepath.Join(d, "MyDesk")) || !hasPath(lDirs, filepath.Join(d, "Pictures", "Screenshots")) {
		t.Fatalf("linux user-dirs screenshot dirs mismatch: %+v", lDirs)
	}
	t.Setenv("XDG_PICTURES_DIR", filepath.Join(d, "EnvPics"))
	if !hasPath(screenshotDirsForOS("linux"), filepath.Join(d, "EnvPics", "Screenshots")) { t.Fatal("linux XDG_PICTURES_DIR env not picked up") }

	// 3. Directory-mtime memoization in DetectRecentScreenshots (zero redundant reads when dir mtime unchanged; invalidates on dir mtime change).
	shotDir := filepath.Join(d, "memo-shots"); _ = os.MkdirAll(shotDir, 0o700); t.Setenv("AGY_HUD_SCREENSHOT_DIR", shotDir)
	s1 := filepath.Join(shotDir, "Screenshot 1.png"); _ = os.WriteFile(s1, pb, 0o600)
	items1, err := DetectRecentScreenshots(time.Minute, "memo-c")
	if err != nil || len(items1) != 1 || items1[0].SHA256 != SHA256Hex(pb) { t.Fatalf("first shot scan: %+v %v", items1, err) }
	// Overwrite file contents in place (dir mtime unchanged) -> cache MUST hit without re-reading file.
	origDirInfo, _ := os.Stat(shotDir)
	_ = os.WriteFile(s1, []byte("not-a-png"), 0o600)
	_ = os.Chtimes(shotDir, origDirInfo.ModTime(), origDirInfo.ModTime())
	items2, err := DetectRecentScreenshots(time.Minute, "memo-c")
	if err != nil || len(items2) != 1 || items2[0].SHA256 != items1[0].SHA256 { t.Fatalf("expected dir-mtime cache hit: %+v %v", items2, err) }
	// Add a new screenshot (advancing dir mtime) -> cache MUST invalidate and discover Screenshot 2.png.
	pb2, _ := mkTestPNG(100, 80, false); s2 := filepath.Join(shotDir, "Screenshot 2.png"); _ = os.WriteFile(s2, pb2, 0o600)
	bumped := origDirInfo.ModTime().Add(2 * time.Second); _ = os.Chtimes(shotDir, bumped, bumped)
	items3, err := DetectRecentScreenshots(time.Minute, "memo-c")
	if err != nil || len(items3) != 1 || items3[0].Name != "Screenshot 2.png" { t.Fatalf("expected cache invalidation on dir mtime change: %+v %v", items3, err) }
	// Staging Screenshot 2 hides it even on cache hit.
	if _, err := StageFile("memo-c", s2, "screenshot"); err != nil { t.Fatal(err) }
	if items4, err := DetectRecentScreenshots(time.Minute, "memo-c"); err != nil || len(items4) != 0 { t.Fatalf("staged shot not filtered on memo hit: %+v %v", items4, err) }
}

func BenchmarkMediaHotPaths(b *testing.B) {
	d := setupEnv(b); pb2560, img2560 := mkTestPNG(2560, 1600, true); pb640, _ := mkTestPNG(640, 480, false); pbWide, _ := mkTestPNG(2322, 444, true)
	wideP, medP := filepath.Join(d, "wide.png"), filepath.Join(d, "med.png"); _ = os.WriteFile(wideP, pbWide, 0o600); _ = os.WriteFile(medP, pb640, 0o600)
	shotDir := filepath.Join(d, "bench-shots"); _ = os.MkdirAll(shotDir, 0o700); _ = os.WriteFile(filepath.Join(shotDir, "Screenshot 1.png"), pb640, 0o600); b.Setenv("AGY_HUD_SCREENSHOT_DIR", shotDir)
	for i := 0; i < 6; i++ { pb, _ := mkTestPNG(160+i*10, 120, false); _, _ = StageBytes("bc", fmt.Sprintf("s%d.png", i), "image/png", pb, "file"); _ = core.WriteBytesAtomic(filepath.Join(core.BrainDir("bc"), "scratch", fmt.Sprintf("a%d.png", i)), pb, 0o600) }
	b.Run("Scale_2560x1600_to_1280x800", func(b *testing.B) { for i := 0; i < b.N; i++ { _ = ScaleImage(img2560, 1280, 800) } })
	b.Run("Scale_2560x1600_to_100x60", func(b *testing.B) { for i := 0; i < b.N; i++ { _ = ScaleImage(img2560, 100, 60) } })
	b.Run("HiRes_KittyLossless", func(b *testing.B) { sp := HiResPlacementSpec{Path: wideP, Protocol: "kitty", CanvasCols: 100, CanvasRows: 30, Zoom: 1}; for i := 0; i < b.N; i++ { _, _ = BuildHiResPlacement(sp) } })
	b.Run("HiRes_HalfBlock", func(b *testing.B) { sp := HiResPlacementSpec{Path: medP, Protocol: "halfblock", CanvasCols: 100, CanvasRows: 30, Zoom: 1}; for i := 0; i < b.N; i++ { _, _ = BuildHiResPlacement(sp) } })
	b.Run("ListStaged", func(b *testing.B) { for i := 0; i < b.N; i++ { _, _ = ListStaged("bc") } })
	b.Run("ListSessionMedia", func(b *testing.B) { for i := 0; i < b.N; i++ { _, _ = ListSessionMedia("bc") } })
	b.Run("DetectRecentScreenshotsMemo", func(b *testing.B) { for i := 0; i < b.N; i++ { _, _ = DetectRecentScreenshots(time.Minute, "bc") } })
	b.Run("InspectPNG", func(b *testing.B) { for i := 0; i < b.N; i++ { _, _ = InspectImageBytes(pb2560) } })
}
