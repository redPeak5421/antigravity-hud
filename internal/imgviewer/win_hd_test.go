package imgviewer

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestHDViewportZoomPanAndCursorAnchor(t *testing.T) {
	vp := newHDViewport()
	const imgW, imgH, cw, ch = 3540, 2180, 2800, 1600

	fit := vp.FitScale(imgW, imgH, cw, ch)
	wantFit := float64(ch) / float64(imgH) // ~0.73394
	if math.Abs(fit-wantFit) > 1e-6 || fit >= 1.0 {
		t.Fatalf("FitScale(3540x2180 in 2800x1600) = %v, want %v", fit, wantFit)
	}
	if smallFit := vp.FitScale(320, 200, cw, ch); smallFit != 1.0 {
		t.Fatalf("FitScale for small image must clamp to 1.0, got %v", smallFit)
	}
	if vp.IsPannable(imgW, imgH, cw, ch) {
		t.Fatal("Fit mode should not be pannable")
	}

	// Stepping zoom up from Fit (~0.73) must land directly on 1.0 (100% 1:1 original pixels)
	if !vp.StepZoom(1, imgW, imgH, cw, ch) {
		t.Fatal("StepZoom(1) returned false")
	}
	if eff := vp.EffectiveScale(imgW, imgH, cw, ch); vp.FitMode || math.Abs(eff-1.0) > 1e-6 {
		t.Fatalf("StepZoom(1) from Fit: fit=%v eff=%v, want 1.0", vp.FitMode, eff)
	}
	if !vp.IsPannable(imgW, imgH, cw, ch) {
		t.Fatal("1:1 3540x2180 inside 2800x1600 must be pannable")
	}

	// Cursor-anchored ZoomByFactorAt keeps exact image coord under cursor stationary
	vp.SetFit()
	cx, cy := 2100, 420
	oldScale := vp.EffectiveScale(imgW, imgH, cw, ch)
	oldDrawX := float64(cw)/2 - float64(imgW)*oldScale/2 + vp.PanX
	oldDrawY := float64(ch)/2 - float64(imgH)*oldScale/2 + vp.PanY
	ixBefore := (float64(cx) - oldDrawX) / oldScale
	iyBefore := (float64(cy) - oldDrawY) / oldScale

	vp.ZoomByFactorAt(2.0, cx, cy, imgW, imgH, cw, ch)
	newScale := vp.EffectiveScale(imgW, imgH, cw, ch)
	newDrawX := float64(cw)/2 - float64(imgW)*newScale/2 + vp.PanX
	newDrawY := float64(ch)/2 - float64(imgH)*newScale/2 + vp.PanY
	ixAfter := (float64(cx) - newDrawX) / newScale
	iyAfter := (float64(cy) - newDrawY) / newScale
	if math.Abs(ixAfter-ixBefore) > 1.0 || math.Abs(iyAfter-iyBefore) > 1.0 {
		t.Fatalf("cursor anchor drifted: before=(%.2f,%.2f) after=(%.2f,%.2f)", ixBefore, iyBefore, ixAfter, iyAfter)
	}

	// Wheel snap onto exact 1.0 when crossing/approaching 100%
	vp.FitMode, vp.Scale, vp.PanX, vp.PanY = false, 0.90, 0, 0
	vp.ZoomByFactorAt(1.12, cw/2, ch/2, imgW, imgH, cw, ch) // 1.008 -> snaps to 1.0
	if eff := vp.EffectiveScale(imgW, imgH, cw, ch); math.Abs(eff-1.0) > 1e-9 {
		t.Fatalf("expected snap to 1.0, got %v", eff)
	}

	// ToggleFitOrActualAt switches Fit <-> 1:1 on large image, and Fit <-> 2:1 on small image
	vp.SetFit()
	vp.ToggleFitOrActualAt(cw/2, ch/2, imgW, imgH, cw, ch)
	if vp.FitMode || math.Abs(vp.EffectiveScale(imgW, imgH, cw, ch)-1.0) > 1e-6 {
		t.Fatalf("ToggleFitOrActualAt -> 1:1 failed: %+v", vp)
	}
	vp.ToggleFitOrActualAt(cw/2, ch/2, imgW, imgH, cw, ch)
	if !vp.FitMode {
		t.Fatalf("second ToggleFitOrActualAt should return to Fit: %+v", vp)
	}
	vp.ToggleFitOrActualAt(cw/2, ch/2, 320, 200, cw, ch)
	if vp.FitMode || math.Abs(vp.EffectiveScale(320, 200, cw, ch)-2.0) > 1e-6 {
		t.Fatalf("small-image ToggleFitOrActualAt should zoom to 2.0, got %+v", vp)
	}

	// Pan clamping stays within exact half-overflow bounds
	vp.FitMode, vp.Scale, vp.PanX, vp.PanY = false, 1.0, 0, 0
	if !vp.PanByPixels(99999, -99999, imgW, imgH, cw, ch) {
		t.Fatal("PanByPixels should move when pannable")
	}
	wantLimX, wantLimY := float64(imgW-cw)/2, float64(imgH-ch)/2
	if math.Abs(vp.PanX-wantLimX) > 1e-6 || math.Abs(vp.PanY+wantLimY) > 1e-6 {
		t.Fatalf("Pan clamp mismatch: got (%.2f,%.2f) want (%.2f,%.2f)", vp.PanX, vp.PanY, wantLimX, -wantLimY)
	}
	if vp.PanByPixels(100, 0, imgW, imgH, cw, ch) {
		t.Fatal("PanByPixels beyond clamp limit must report unchanged")
	}
}

func TestBlitHDCanvasBGRAPixelExactAndResampling(t *testing.T) {
	// 1. Exact 1:1 pixel copy + alpha checkerboard compositing
	srcRGBA := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	srcRGBA.SetNRGBA(0, 0, color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 0xFF})
	srcRGBA.SetNRGBA(1, 0, color.NRGBA{R: 0xAB, G: 0xCD, B: 0xEF, A: 0xFF})
	srcRGBA.SetNRGBA(2, 0, color.NRGBA{R: 0xFF, G: 0x00, B: 0x00, A: 0x00}) // fully transparent -> checkerboard
	srcRGBA.SetNRGBA(3, 0, color.NRGBA{R: 0x00, G: 0xFF, B: 0x00, A: 0xFF})
	for x := range 4 {
		srcRGBA.SetNRGBA(x, 1, color.NRGBA{R: 0x20, G: 0x40, B: 0x60, A: 0xFF})
	}
	img := newHDImageBGRA("mem.png", 100, 32, srcRGBA)
	if img == nil || !img.HasAlpha || img.W != 4 || img.H != 2 {
		t.Fatalf("newHDImageBGRA mismatch: %+v", img)
	}

	const bufW, bufH = 8, 6
	dst := make([]byte, bufW*bufH*4)
	vp := newHDViewport() // FitScale=1.0 -> centered at drawX=2, drawY=2
	var cache hdScaledCache
	BlitHDCanvasBGRA(dst, bufW*4, bufW, bufH, 0, 0, bufW, bufH, img, &cache, &vp)

	pixAt := func(x, y int) (b, g, r, a uint8) {
		o := (y*bufW + x) * 4
		return dst[o], dst[o+1], dst[o+2], dst[o+3]
	}
	if b, g, r, _ := pixAt(2, 2); b != 0x56 || g != 0x34 || r != 0x12 {
		t.Fatalf("1:1 pixel (0,0) BGRA = (%02x,%02x,%02x), want (56,34,12)", b, g, r)
	}
	if b, g, r, _ := pixAt(3, 2); b != 0xEF || g != 0xCD || r != 0xAB {
		t.Fatalf("1:1 pixel (1,0) BGRA = (%02x,%02x,%02x), want (ef,cd,ab)", b, g, r)
	}
	cb, cg, cr := checkerBGRA(4, 2)
	if b, g, r, _ := pixAt(4, 2); uint32(b) != cb || uint32(g) != cg || uint32(r) != cr {
		t.Fatalf("transparent pixel did not composite over checkerboard: got (%02x,%02x,%02x) want (%02x,%02x,%02x)", b, g, r, cb, cg, cr)
	}

	// 2. Downscale (<1.0) populates and reuses hdScaledCache
	big := image.NewRGBA(image.Rect(0, 0, 100, 50))
	for y := range 50 {
		for x := range 100 {
			big.SetRGBA(x, y, color.RGBA{R: 56, G: 189, B: 248, A: 255})
		}
	}
	bigBGRA := newHDImageBGRA("big.png", 200, 1024, big)
	const dcW, dcH = 40, 30
	dst2 := make([]byte, dcW*dcH*4)
	vp2 := newHDViewport()
	var cache2 hdScaledCache
	BlitHDCanvasBGRA(dst2, dcW*4, dcW, dcH, 0, 0, dcW, dcH, bigBGRA, &cache2, &vp2)
	if cache2.Path != "big.png" || cache2.W != 40 || cache2.H != 20 || len(cache2.Pix) != 40*20*4 {
		t.Fatalf("downscale cache not populated: %+v", cache2)
	}
	firstPtr := &cache2.Pix[0]
	BlitHDCanvasBGRA(dst2, dcW*4, dcW, dcH, 0, 0, dcW, dcH, bigBGRA, &cache2, &vp2)
	if &cache2.Pix[0] != firstPtr {
		t.Fatal("downscale cache was not reused on second blit at identical dimensions")
	}

	// 3. Magnified 200% box-filtered crispness: 2x2 block of each source pixel is 100% exact source color
	tiny := image.NewRGBA(image.Rect(0, 0, 2, 2))
	tiny.SetRGBA(0, 0, color.RGBA{R: 250, G: 10, B: 20, A: 255})
	tiny.SetRGBA(1, 0, color.RGBA{R: 10, G: 240, B: 30, A: 255})
	tiny.SetRGBA(0, 1, color.RGBA{R: 20, G: 30, B: 230, A: 255})
	tiny.SetRGBA(1, 1, color.RGBA{R: 240, G: 220, B: 40, A: 255})
	tinyBGRA := newHDImageBGRA("tiny.png", 300, 16, tiny)
	dst3 := make([]byte, 4*4*4)
	vp3 := hdViewport{FitMode: false, Scale: 2.0}
	BlitHDCanvasBGRA(dst3, 4*4, 4, 4, 0, 0, 4, 4, tinyBGRA, nil, &vp3)
	checkBlock := func(x0, y0 int, want color.RGBA) {
		t.Helper()
		for dy := range 2 {
			for dx := range 2 {
				o := ((y0+dy)*4 + (x0 + dx)) * 4
				if dst3[o] != want.B || dst3[o+1] != want.G || dst3[o+2] != want.R {
					t.Fatalf("200%% pixel (%d,%d) got BGRA=(%d,%d,%d) want (%d,%d,%d)", x0+dx, y0+dy, dst3[o], dst3[o+1], dst3[o+2], want.B, want.G, want.R)
				}
			}
		}
	}
	checkBlock(0, 0, color.RGBA{250, 10, 20, 255})
	checkBlock(2, 0, color.RGBA{10, 240, 30, 255})
	checkBlock(0, 2, color.RGBA{20, 30, 230, 255})
	checkBlock(2, 2, color.RGBA{240, 220, 40, 255})
}

func TestShouldUseNativeHDWindowGuards(t *testing.T) {
	// Default go test binary guard must prevent GUI popups during automated tests
	if shouldUseNativeHDWindow(Options{}, 1, "halfblock") {
		t.Fatal("shouldUseNativeHDWindow must return false inside go test")
	}
	if shouldUseNativeHDWindow(Options{ForceGUI: true}, 1, "halfblock") {
		t.Fatal("ForceGUI must still be blocked inside go test without AGY_HUD_ALLOW_TEST_GUI=1")
	}

	// Even when AGY_HUD_ALLOW_TEST_GUI=1, explicit guards must still block GUI window
	t.Setenv("AGY_HUD_ALLOW_TEST_GUI", "1")
	if shouldUseNativeHDWindow(Options{Dump: true, ForceGUI: true}, 1, "halfblock") {
		t.Fatal("Dump=true must disable native GUI window")
	}
	t.Setenv("AGY_HUD_NO_GUI_VIEWER", "1")
	if shouldUseNativeHDWindow(Options{ForceGUI: true}, 1, "halfblock") {
		t.Fatal("AGY_HUD_NO_GUI_VIEWER=1 must disable native GUI window")
	}
	t.Setenv("AGY_HUD_NO_GUI_VIEWER", "")
	for _, proto := range []string{"halfblock", "kitty", "iterm2", "sixel"} {
		if shouldUseNativeHDWindow(Options{Protocol: proto}, 1, proto) {
			t.Fatalf("explicit protocol %q must stay in TUI", proto)
		}
	}
	if shouldUseNativeHDWindow(Options{Protocol: "auto"}, -1, "halfblock") {
		t.Fatal("non-terminal outFD=-1 must not open native GUI window in auto mode")
	}
}
