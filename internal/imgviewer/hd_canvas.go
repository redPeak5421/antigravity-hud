package imgviewer

import (
	"encoding/binary"
	"image"
	"image/draw"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/redpeak5421/antigravity-hud/internal/media"
)

const (
	hdCanvasBgBGRA      uint32 = 0xFF12161F // #12161F dark slate canvas
	hdCheckerLightBGRA  uint32 = 0xFF262C3A // #262C3A alpha checker tile A
	hdCheckerDarkBGRA   uint32 = 0xFF1C202B // #1C202B alpha checker tile B
	hdMaxCachedScalePix        = 20_000_000
	hdMaxScale                 = 8.0
)

type (
	hdButton struct {
		ID, Label, ActionURI string
		Active, Danger       bool
		X, Y, W, H           int
	}
	hdImageBGRA struct {
		Path     string
		Mtime    int64
		Size     int64
		W, H     int
		Pix      []byte // top-down 32-bit premultiplied BGRA [B,G,R,A], stride = W*4
		RawImg   image.Image
		HasAlpha bool
	}
	hdScaledCache struct {
		Path     string
		Mtime    int64
		Size     int64
		W, H     int
		Pix      []byte
		HasAlpha bool
	}
	hdViewport struct {
		FitMode    bool
		Scale      float64
		PanX, PanY float64
	}
)

func (b hdButton) Contains(px, py int) bool {
	return b.W > 0 && b.H > 0 && px >= b.X && px < b.X+b.W && py >= b.Y && py < b.Y+b.H
}

func newHDViewport() hdViewport { return hdViewport{FitMode: true, Scale: 1.0} }

func hdParFor(n int, minWork bool, fn func(y0, y1 int)) {
	if w := min(runtime.GOMAXPROCS(0), 8); minWork && w > 1 && n > 1 {
		var wg sync.WaitGroup
		step := (n + w - 1) / w
		for i := range w {
			if a, b := i*step, min(n, (i+1)*step); a < b {
				wg.Add(1)
				go func(a, b int) { defer wg.Done(); fn(a, b) }(a, b)
			}
		}
		wg.Wait()
		return
	}
	fn(0, n)
}

func rgbaToBGRA(src image.Image) (pix []byte, w, h int, hasAlpha bool, raw image.Image) {
	if src == nil {
		return nil, 0, 0, false, nil
	}
	b := src.Bounds()
	w, h = b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, 0, 0, false, nil
	}
	var srcPix []byte
	var srcStride, ox, oy int
	var isNRGBA bool
	switch im := src.(type) {
	case *image.RGBA:
		srcPix, srcStride, ox, oy, raw = im.Pix, im.Stride, b.Min.X-im.Rect.Min.X, b.Min.Y-im.Rect.Min.Y, im
	case *image.NRGBA:
		srcPix, srcStride, ox, oy, isNRGBA, raw = im.Pix, im.Stride, b.Min.X-im.Rect.Min.X, b.Min.Y-im.Rect.Min.Y, true, im
	default:
		tmp := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(tmp, tmp.Bounds(), src, b.Min, draw.Src)
		srcPix, srcStride, raw = tmp.Pix, tmp.Stride, tmp
	}
	pix = make([]byte, w*h*4)
	var alphaMu sync.Mutex
	hdParFor(h, w*h >= 65536, func(y0, y1 int) {
		localAlpha := false
		for y := y0; y < y1; y++ {
			sr := srcPix[(oy+y)*srcStride+ox*4:]
			dr := pix[y*w*4:]
			if !isNRGBA {
				for x := range w {
					so, do := x*4, x*4
					a := sr[so+3]
					if a != 255 {
						localAlpha = true
					}
					dr[do] = sr[so+2]
					dr[do+1] = sr[so+1]
					dr[do+2] = sr[so]
					dr[do+3] = a
				}
			} else {
				for x := range w {
					so, do := x*4, x*4
					a := sr[so+3]
					if a == 255 {
						dr[do] = sr[so+2]
						dr[do+1] = sr[so+1]
						dr[do+2] = sr[so]
						dr[do+3] = 255
					} else {
						localAlpha = true
						if a == 0 {
							dr[do], dr[do+1], dr[do+2], dr[do+3] = 0, 0, 0, 0
						} else {
							au := uint32(a)
							dr[do] = uint8((uint32(sr[so+2])*au + 127) / 255)
							dr[do+1] = uint8((uint32(sr[so+1])*au + 127) / 255)
							dr[do+2] = uint8((uint32(sr[so])*au + 127) / 255)
							dr[do+3] = a
						}
					}
				}
			}
		}
		if localAlpha {
			alphaMu.Lock()
			hasAlpha = true
			alphaMu.Unlock()
		}
	})
	return pix, w, h, hasAlpha, raw
}

func newHDImageBGRA(path string, mtime, size int64, img image.Image) *hdImageBGRA {
	pix, w, h, hasAlpha, raw := rgbaToBGRA(img)
	if w <= 0 || h <= 0 {
		return nil
	}
	return &hdImageBGRA{Path: path, Mtime: mtime, Size: size, W: w, H: h, Pix: pix, RawImg: raw, HasAlpha: hasAlpha}
}

func (vp *hdViewport) FitScale(imgW, imgH, canvasW, canvasH int) float64 {
	if imgW <= 0 || imgH <= 0 || canvasW <= 0 || canvasH <= 0 {
		return 1.0
	}
	s := min(float64(canvasW)/float64(imgW), float64(canvasH)/float64(imgH))
	if s > 1.0 {
		return 1.0
	}
	if s < 0.005 {
		return 0.005
	}
	return s
}

func (vp *hdViewport) minScale(imgW, imgH, canvasW, canvasH int) float64 {
	m := min(0.05, vp.FitScale(imgW, imgH, canvasW, canvasH)*0.5)
	if m < 0.005 {
		return 0.005
	}
	return m
}

func (vp *hdViewport) EffectiveScale(imgW, imgH, canvasW, canvasH int) float64 {
	if vp == nil {
		return 1.0
	}
	if vp.FitMode {
		return vp.FitScale(imgW, imgH, canvasW, canvasH)
	}
	lo := vp.minScale(imgW, imgH, canvasW, canvasH)
	if vp.Scale < lo {
		return lo
	}
	if vp.Scale > hdMaxScale {
		return hdMaxScale
	}
	return vp.Scale
}

func (vp *hdViewport) ClampPan(imgW, imgH, canvasW, canvasH int) {
	if vp == nil || imgW <= 0 || imgH <= 0 || canvasW <= 0 || canvasH <= 0 {
		if vp != nil {
			vp.PanX, vp.PanY = 0, 0
		}
		return
	}
	eff := vp.EffectiveScale(imgW, imgH, canvasW, canvasH)
	sw := math.Round(float64(imgW) * eff)
	sh := math.Round(float64(imgH) * eff)
	if sw <= float64(canvasW) {
		vp.PanX = 0
	} else {
		lim := (sw - float64(canvasW)) / 2
		vp.PanX = min(lim, max(-lim, vp.PanX))
	}
	if sh <= float64(canvasH) {
		vp.PanY = 0
	} else {
		lim := (sh - float64(canvasH)) / 2
		vp.PanY = min(lim, max(-lim, vp.PanY))
	}
}

func (vp *hdViewport) IsPannable(imgW, imgH, canvasW, canvasH int) bool {
	if vp == nil || imgW <= 0 || imgH <= 0 || canvasW <= 0 || canvasH <= 0 {
		return false
	}
	eff := vp.EffectiveScale(imgW, imgH, canvasW, canvasH)
	return int(math.Round(float64(imgW)*eff)) > canvasW || int(math.Round(float64(imgH)*eff)) > canvasH
}

func (vp *hdViewport) SetFit() {
	if vp == nil {
		return
	}
	vp.FitMode, vp.Scale, vp.PanX, vp.PanY = true, 1.0, 0, 0
}

func (vp *hdViewport) ZoomToAt(targetScale float64, cx, cy, imgW, imgH, canvasW, canvasH int) {
	if vp == nil || imgW <= 0 || imgH <= 0 || canvasW <= 0 || canvasH <= 0 {
		return
	}
	oldScale := vp.EffectiveScale(imgW, imgH, canvasW, canvasH)
	if oldScale <= 0 {
		oldScale = 1.0
	}
	oldW, oldH := float64(imgW)*oldScale, float64(imgH)*oldScale
	drawX := float64(canvasW)/2 - oldW/2 + vp.PanX
	drawY := float64(canvasH)/2 - oldH/2 + vp.PanY
	ix := (float64(cx) - drawX) / oldScale
	iy := (float64(cy) - drawY) / oldScale

	lo := vp.minScale(imgW, imgH, canvasW, canvasH)
	newScale := min(hdMaxScale, max(lo, targetScale))
	vp.FitMode = false
	vp.Scale = newScale

	newW, newH := float64(imgW)*newScale, float64(imgH)*newScale
	vp.PanX = (float64(cx) - ix*newScale) - (float64(canvasW)/2 - newW/2)
	vp.PanY = (float64(cy) - iy*newScale) - (float64(canvasH)/2 - newH/2)
	vp.ClampPan(imgW, imgH, canvasW, canvasH)
}

func (vp *hdViewport) ZoomByFactorAt(factor float64, cx, cy, imgW, imgH, canvasW, canvasH int) {
	if vp == nil || factor <= 0 || imgW <= 0 || imgH <= 0 || canvasW <= 0 || canvasH <= 0 {
		return
	}
	old := vp.EffectiveScale(imgW, imgH, canvasW, canvasH)
	next := old * factor
	if (old < 1.0 && next > 0.97 && next < 1.18 && factor > 1) ||
		(old > 1.0 && next < 1.03 && next > 0.84 && factor < 1) ||
		math.Abs(next-1.0) <= 0.03 {
		next = 1.0
	}
	vp.ZoomToAt(next, cx, cy, imgW, imgH, canvasW, canvasH)
}

func (vp *hdViewport) ToggleFitOrActualAt(cx, cy, imgW, imgH, canvasW, canvasH int) {
	if vp == nil || imgW <= 0 || imgH <= 0 || canvasW <= 0 || canvasH <= 0 {
		return
	}
	fit := vp.FitScale(imgW, imgH, canvasW, canvasH)
	if vp.FitMode {
		target := 1.0
		if math.Abs(fit-1.0) <= 0.01 {
			target = 2.0
		}
		vp.ZoomToAt(target, cx, cy, imgW, imgH, canvasW, canvasH)
		return
	}
	vp.SetFit()
}

func (vp *hdViewport) StepZoom(dir int, imgW, imgH, canvasW, canvasH int) bool {
	if vp == nil || dir == 0 || imgW <= 0 || imgH <= 0 || canvasW <= 0 || canvasH <= 0 {
		return false
	}
	fit := vp.FitScale(imgW, imgH, canvasW, canvasH)
	eff := vp.EffectiveScale(imgW, imgH, canvasW, canvasH)
	presets := []float64{0.25, 0.33, 0.50, 0.67, 0.75, 1.0, 1.25, 1.5, 2.0, 3.0, 4.0, 6.0, 8.0}
	ladder := make([]float64, 0, len(presets)+2)
	ladder = append(ladder, fit)
	if math.Abs(1.0-fit) > 0.005 {
		ladder = append(ladder, 1.0)
	}
	for _, z := range presets {
		if z == 1.0 {
			continue
		}
		if math.Abs(z-fit)/max(fit, 0.01) >= 0.08 {
			ladder = append(ladder, z)
		}
	}
	slices.Sort(ladder)
	var target float64
	found := false
	if dir > 0 {
		for _, z := range ladder {
			if z > eff+0.01 {
				target, found = z, true
				break
			}
		}
	} else {
		for i := len(ladder) - 1; i >= 0; i-- {
			if z := ladder[i]; z < eff-0.01 {
				target, found = z, true
				break
			}
		}
	}
	if !found {
		return false
	}
	if math.Abs(target-fit) <= 0.005 {
		vp.SetFit()
		return true
	}
	vp.ZoomToAt(target, canvasW/2, canvasH/2, imgW, imgH, canvasW, canvasH)
	return true
}

func (vp *hdViewport) PanByPixels(dx, dy float64, imgW, imgH, canvasW, canvasH int) bool {
	if vp == nil || imgW <= 0 || imgH <= 0 || canvasW <= 0 || canvasH <= 0 {
		return false
	}
	ox, oy := vp.PanX, vp.PanY
	vp.PanX += dx
	vp.PanY += dy
	vp.ClampPan(imgW, imgH, canvasW, canvasH)
	return math.Abs(vp.PanX-ox) >= 0.5 || math.Abs(vp.PanY-oy) >= 0.5
}

func fillRectBGRA(dst []byte, stride, bufW, bufH, x, y, w, h int, bgra uint32) {
	if len(dst) == 0 || stride <= 0 || bufW <= 0 || bufH <= 0 || w <= 0 || h <= 0 {
		return
	}
	x0, y0 := max(0, x), max(0, y)
	x1, y1 := min(bufW, x+w), min(bufH, y+h)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	rw := x1 - x0
	rowBytes := rw * 4
	firstRowOff := y0*stride + x0*4
	if firstRowOff+rowBytes > len(dst) {
		return
	}
	first := dst[firstRowOff : firstRowOff+rowBytes]
	binary.LittleEndian.PutUint32(first[0:4], bgra)
	for filled := 4; filled < rowBytes; filled *= 2 {
		copy(first[filled:], first[:min(filled, rowBytes-filled)])
	}
	for yy := y0 + 1; yy < y1; yy++ {
		off := yy*stride + x0*4
		if off+rowBytes > len(dst) {
			break
		}
		copy(dst[off:off+rowBytes], first)
	}
}

func strokeRectBGRA(dst []byte, stride, bufW, bufH, x, y, w, h, thickness int, bgra uint32) {
	if thickness <= 0 || w <= 0 || h <= 0 {
		return
	}
	t := min(thickness, min(w, h))
	fillRectBGRA(dst, stride, bufW, bufH, x, y, w, t, bgra)
	fillRectBGRA(dst, stride, bufW, bufH, x, y+h-t, w, t, bgra)
	fillRectBGRA(dst, stride, bufW, bufH, x, y, t, h, bgra)
	fillRectBGRA(dst, stride, bufW, bufH, x+w-t, y, t, h, bgra)
}

func checkerBGRA(x, y int) (b, g, r uint32) {
	c := hdCheckerDarkBGRA
	if ((x >> 3) + (y >> 3))&1 == 1 {
		c = hdCheckerLightBGRA
	}
	return c & 0xFF, (c >> 8) & 0xFF, (c >> 16) & 0xFF
}

func compositePremulBGRA(dst []byte, pb, pg, pr, a uint8, sx, sy int) {
	if a == 255 {
		dst[0], dst[1], dst[2], dst[3] = pb, pg, pr, 255
		return
	}
	bgB, bgG, bgR := checkerBGRA(sx, sy)
	inv := 255 - uint32(a)
	dst[0] = uint8(min(255, uint32(pb)+(bgB*inv+127)/255))
	dst[1] = uint8(min(255, uint32(pg)+(bgG*inv+127)/255))
	dst[2] = uint8(min(255, uint32(pr)+(bgR*inv+127)/255))
	dst[3] = 255
}

func blitBGRABuffer(dst []byte, dstStride, cx0, cy0, vx0, vy0, vx1, vy1, drawX, drawY int, srcPix []byte, srcW int, hasAlpha bool) {
	visW := vx1 - vx0
	visH := vy1 - vy0
	if visW <= 0 || visH <= 0 {
		return
	}
	hdParFor(visH, visW*visH >= 65536, func(r0, r1 int) {
		for r := r0; r < r1; r++ {
			dy := vy0 + r
			sy := dy - drawY
			sx0 := vx0 - drawX
			dRow := dst[(cy0+dy)*dstStride+(cx0+vx0)*4:]
			sRow := srcPix[(sy*srcW+sx0)*4:]
			if !hasAlpha {
				copy(dRow[:visW*4], sRow[:visW*4])
			} else {
				for c := range visW {
					so, do := c*4, c*4
					compositePremulBGRA(dRow[do:do+4], sRow[so], sRow[so+1], sRow[so+2], sRow[so+3], vx0+c, dy)
				}
			}
		}
	})
}

func ensureScaledCache(src *hdImageBGRA, cache *hdScaledCache, sw, sh int) ([]byte, bool) {
	if cache != nil && cache.Path == src.Path && cache.Mtime == src.Mtime && cache.Size == src.Size &&
		cache.W == sw && cache.H == sh && len(cache.Pix) == sw*sh*4 {
		return cache.Pix, cache.HasAlpha
	}
	scaled := media.ScaleImage(src.RawImg, sw, sh)
	pix, _, _, hasAlpha, _ := rgbaToBGRA(scaled)
	if cache != nil {
		*cache = hdScaledCache{
			Path:     src.Path,
			Mtime:    src.Mtime,
			Size:     src.Size,
			W:        sw,
			H:        sh,
			Pix:      pix,
			HasAlpha: hasAlpha,
		}
	}
	return pix, hasAlpha
}

func BlitHDCanvasBGRA(dst []byte, dstStride, bufW, bufH, cx0, cy0, cw, ch int, src *hdImageBGRA, cache *hdScaledCache, vp *hdViewport) {
	fillRectBGRA(dst, dstStride, bufW, bufH, cx0, cy0, cw, ch, hdCanvasBgBGRA)
	if src == nil || src.W <= 0 || src.H <= 0 || cw <= 0 || ch <= 0 || len(dst) == 0 {
		return
	}
	if vp == nil {
		def := newHDViewport()
		vp = &def
	}
	vp.ClampPan(src.W, src.H, cw, ch)
	eff := vp.EffectiveScale(src.W, src.H, cw, ch)
	sw := max(1, int(math.Round(float64(src.W)*eff)))
	sh := max(1, int(math.Round(float64(src.H)*eff)))
	drawX := int(math.Round(float64(cw)/2 - float64(sw)/2 + vp.PanX))
	drawY := int(math.Round(float64(ch)/2 - float64(sh)/2 + vp.PanY))

	vx0, vy0 := max(0, drawX), max(0, drawY)
	vx1, vy1 := min(cw, drawX+sw), min(ch, drawY+sh)
	if cx0+vx1 > bufW {
		vx1 = bufW - cx0
	}
	if cy0+vy1 > bufH {
		vy1 = bufH - cy0
	}
	if vx0 >= vx1 || vy0 >= vy1 {
		return
	}

	// Regime 1: exact 1:1 original hardware pixels (zero resampling blur)
	if sw == src.W && sh == src.H {
		blitBGRABuffer(dst, dstStride, cx0, cy0, vx0, vy0, vx1, vy1, drawX, drawY, src.Pix, src.W, src.HasAlpha)
		return
	}

	// Regime 2: downscaled (<100%) using parallel area-averaging + edge-preserving sharpen
	if eff < 1.0 {
		if int64(sw)*int64(sh) <= hdMaxCachedScalePix {
			pix, hasAlpha := ensureScaledCache(src, cache, sw, sh)
			blitBGRABuffer(dst, dstStride, cx0, cy0, vx0, vy0, vx1, vy1, drawX, drawY, pix, sw, hasAlpha)
			return
		}
		// Ultra-large panorama fallback: scale only the visible source sub-rectangle
		srcX0 := min(src.W-1, max(0, int(math.Floor(float64(vx0-drawX)/eff))))
		srcY0 := min(src.H-1, max(0, int(math.Floor(float64(vy0-drawY)/eff))))
		srcX1 := min(src.W, max(srcX0+1, int(math.Ceil(float64(vx1-drawX)/eff))))
		srcY1 := min(src.H, max(srcY0+1, int(math.Ceil(float64(vy1-drawY)/eff))))
		b := src.RawImg.Bounds()
		subRect := image.Rect(b.Min.X+srcX0, b.Min.Y+srcY0, b.Min.X+srcX1, b.Min.Y+srcY1)
		var sub image.Image
		if si, ok := src.RawImg.(interface{ SubImage(image.Rectangle) image.Image }); ok {
			sub = si.SubImage(subRect)
		} else {
			tmp := image.NewRGBA(image.Rect(0, 0, subRect.Dx(), subRect.Dy()))
			draw.Draw(tmp, tmp.Bounds(), src.RawImg, subRect.Min, draw.Src)
			sub = tmp
		}
		visW, visH := vx1-vx0, vy1-vy0
		sc := media.ScaleImage(sub, visW, visH)
		pix, _, _, hasAlpha, _ := rgbaToBGRA(sc)
		blitBGRABuffer(dst, dstStride, cx0, cy0, vx0, vy0, vx1, vy1, vx0, vy0, pix, visW, hasAlpha)
		return
	}

	// Regime 3: magnified (>100%) using box-filtered sharp-pixel magnification on the visible viewport only
	type axisMap struct {
		i0, i1 int
		w0, w1 int32 // sum to 256
	}
	visW, visH := vx1-vx0, vy1-vy0
	xMap := make([]axisMap, visW)
	for c := range visW {
		u0 := float64(vx0+c-drawX) / eff
		u1 := float64(vx0+c+1-drawX) / eff
		i0 := min(src.W-1, max(0, int(math.Floor(u0))))
		i1 := min(src.W-1, max(0, int(math.Floor(u1-1e-6))))
		if i0 == i1 {
			xMap[c] = axisMap{i0, i0, 256, 0}
		} else {
			frac := min(1.0, max(0.0, (float64(i1)-u0)/(u1-u0)))
			w0 := int32(math.Round(frac * 256))
			xMap[c] = axisMap{i0, i1, w0, 256 - w0}
		}
	}
	yMap := make([]axisMap, visH)
	for r := range visH {
		v0 := float64(vy0+r-drawY) / eff
		v1 := float64(vy0+r+1-drawY) / eff
		j0 := min(src.H-1, max(0, int(math.Floor(v0))))
		j1 := min(src.H-1, max(0, int(math.Floor(v1-1e-6))))
		if j0 == j1 {
			yMap[r] = axisMap{j0, j0, 256, 0}
		} else {
			frac := min(1.0, max(0.0, (float64(j1)-v0)/(v1-v0)))
			w0 := int32(math.Round(frac * 256))
			yMap[r] = axisMap{j0, j1, w0, 256 - w0}
		}
	}
	srcStride := src.W * 4
	hdParFor(visH, visW*visH >= 65536, func(r0, r1 int) {
		for r := r0; r < r1; r++ {
			dy := vy0 + r
			ym := yMap[r]
			sRow0 := src.Pix[ym.i0*srcStride:]
			sRow1 := src.Pix[ym.i1*srcStride:]
			dRow := dst[(cy0+dy)*dstStride+(cx0+vx0)*4:]
			if ym.w1 == 0 {
				for c, xm := range xMap {
					do := c * 4
					o0 := xm.i0 * 4
					if xm.w1 == 0 {
						pb, pg, pr, a := sRow0[o0], sRow0[o0+1], sRow0[o0+2], sRow0[o0+3]
						if !src.HasAlpha || a == 255 {
							dRow[do], dRow[do+1], dRow[do+2], dRow[do+3] = pb, pg, pr, 255
						} else {
							compositePremulBGRA(dRow[do:do+4], pb, pg, pr, a, vx0+c, dy)
						}
					} else {
						o1 := xm.i1 * 4
						pb := uint8((int32(sRow0[o0])*xm.w0 + int32(sRow0[o1])*xm.w1 + 128) >> 8)
						pg := uint8((int32(sRow0[o0+1])*xm.w0 + int32(sRow0[o1+1])*xm.w1 + 128) >> 8)
						pr := uint8((int32(sRow0[o0+2])*xm.w0 + int32(sRow0[o1+2])*xm.w1 + 128) >> 8)
						a := uint8((int32(sRow0[o0+3])*xm.w0 + int32(sRow0[o1+3])*xm.w1 + 128) >> 8)
						if !src.HasAlpha || a == 255 {
							dRow[do], dRow[do+1], dRow[do+2], dRow[do+3] = pb, pg, pr, 255
						} else {
							compositePremulBGRA(dRow[do:do+4], pb, pg, pr, a, vx0+c, dy)
						}
					}
				}
			} else {
				for c, xm := range xMap {
					do := c * 4
					o0, o1 := xm.i0*4, xm.i1*4
					w00 := xm.w0 * ym.w0
					w10 := xm.w1 * ym.w0
					w01 := xm.w0 * ym.w1
					w11 := xm.w1 * ym.w1
					pb := uint8((int32(sRow0[o0])*w00 + int32(sRow0[o1])*w10 + int32(sRow1[o0])*w01 + int32(sRow1[o1])*w11 + 32768) >> 16)
					pg := uint8((int32(sRow0[o0+1])*w00 + int32(sRow0[o1+1])*w10 + int32(sRow1[o0+1])*w01 + int32(sRow1[o1+1])*w11 + 32768) >> 16)
					pr := uint8((int32(sRow0[o0+2])*w00 + int32(sRow0[o1+2])*w10 + int32(sRow1[o0+2])*w01 + int32(sRow1[o1+2])*w11 + 32768) >> 16)
					a := uint8((int32(sRow0[o0+3])*w00 + int32(sRow0[o1+3])*w10 + int32(sRow1[o0+3])*w01 + int32(sRow1[o1+3])*w11 + 32768) >> 16)
					if !src.HasAlpha || a == 255 {
						dRow[do], dRow[do+1], dRow[do+2], dRow[do+3] = pb, pg, pr, 255
					} else {
						compositePremulBGRA(dRow[do:do+4], pb, pg, pr, a, vx0+c, dy)
					}
				}
			}
		}
	})
}
