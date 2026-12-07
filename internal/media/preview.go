package media

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"strings"
)

const (
	kittyMaxChunkBytes = 4096

	// KittyDeleteAllSeq clears all visible Kitty Graphics Protocol image placements cleanly.
	KittyDeleteAllSeq = "\x1b_Ga=d,d=A,q=2\x1b\\"
)

// HiResPlacementSpec configures a high-clarity pixel or half-block placement inside a TUI canvas.
type HiResPlacementSpec struct {
	Path       string
	Protocol   string  // "auto" | "kitty" | "iterm2" | "halfblock"
	CanvasCols int
	CanvasRows int
	CellPxW    float64 // >0 from TIOCGWINSZ XPixel/Cols, else 20.0
	CellPxH    float64 // >0 from TIOCGWINSZ YPixel/Rows, else 40.0
	Zoom       float64 // <=1.0 = Fit, >1.0 = zoomed crop (clamped 1.0..4.0)
	PanX       float64 // -1.0 .. +1.0
	PanY       float64 // -1.0 .. +1.0
}

// HiResPlacement holds the computed placement geometry and terminal escape payload (or half-block rows).
type HiResPlacement struct {
	Protocol      string   // resolved: "kitty" | "iterm2" | "halfblock"
	CellW         int      // rendered width in terminal cells (1..CanvasCols)
	CellH         int      // rendered height in terminal cells (1..CanvasRows)
	OffsetCol     int      // 0-based horizontal centering offset inside CanvasCols
	OffsetRow     int      // 0-based vertical centering offset inside CanvasRows
	PixelW        int      // transmitted pixel width
	PixelH        int      // transmitted pixel height
	OrigW         int      // original source image width
	OrigH         int      // original source image height
	EscapePayload string   // raw Kitty APC (C=1,q=2) or iTerm2 OSC 1337 (doNotMoveCursor=1)
	HalfBlockRows []string // populated when Protocol == "halfblock"
}

// BuildHiResPlacement constructs a Retina-clarity Kitty/iTerm2 pixel placement or 24-bit TrueColor
// half-block grid for spec, supporting lossless original PNG pass-through at 1.0x and interactive Zoom & Pan.
func BuildHiResPlacement(spec HiResPlacementSpec) (*HiResPlacement, error) {
	if strings.TrimSpace(spec.Path) == "" {
		return nil, errors.New("media: empty image path")
	}
	raw, err := os.ReadFile(spec.Path)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, errors.New("media: empty image data")
	}

	canvasCols := spec.CanvasCols
	if canvasCols < 2 {
		canvasCols = 2
	}
	canvasRows := spec.CanvasRows
	if canvasRows < 2 {
		canvasRows = 2
	}
	cellPxW := spec.CellPxW
	if cellPxW <= 0 || math.IsNaN(cellPxW) || math.IsInf(cellPxW, 0) {
		cellPxW = 20.0
	}
	cellPxH := spec.CellPxH
	if cellPxH <= 0 || math.IsNaN(cellPxH) || math.IsInf(cellPxH, 0) {
		cellPxH = 40.0
	}
	zoom := spec.Zoom
	if math.IsNaN(zoom) || math.IsInf(zoom, 0) || zoom < 1.0 {
		zoom = 1.0
	} else if zoom > 4.0 {
		zoom = 4.0
	}
	panX := spec.PanX
	if math.IsNaN(panX) || math.IsInf(panX, 0) {
		panX = 0
	} else if panX < -1.0 {
		panX = -1.0
	} else if panX > 1.0 {
		panX = 1.0
	}
	panY := spec.PanY
	if math.IsNaN(panY) || math.IsInf(panY, 0) {
		panY = 0
	} else if panY < -1.0 {
		panY = -1.0
	} else if panY > 1.0 {
		panY = 1.0
	}

	proto := ResolvePreviewMode(spec.Protocol)

	// Lossless Native PNG Fast-Path at fit zoom (<=1.001): skip pixel decode/re-encode when
	// the original PNG fits within the Retina pixel budget.
	if (proto == "kitty" || proto == "iterm2") && zoom <= 1.001 {
		if hdr, herr := InspectImageBytes(raw); herr == nil && hdr.Mime == "image/png" && hdr.Width > 0 && hdr.Height > 0 {
			origW, origH := hdr.Width, hdr.Height
			cellW, cellH := fitHiResCells(origW, origH, canvasCols, canvasRows, cellPxW, cellPxH)
			maxPxW, maxPxH := retinaPixelBudget(cellW, cellH, cellPxW, cellPxH)
			if origW <= maxPxW && origH <= maxPxH {
				return &HiResPlacement{
					Protocol:      proto,
					CellW:         cellW,
					CellH:         cellH,
					OffsetCol:     max(0, (canvasCols-cellW)/2),
					OffsetRow:     max(0, (canvasRows-cellH)/2),
					PixelW:        origW,
					PixelH:        origH,
					OrigW:         origW,
					OrigH:         origH,
					EscapePayload: formatHiResEscape(proto, raw, cellW, cellH),
				}, nil
			}
		}
	}

	srcImg, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("media: decode preview image failed: %w", err)
	}
	b := srcImg.Bounds()
	origW := b.Dx()
	origH := b.Dy()
	if origW <= 0 || origH <= 0 {
		return nil, errors.New("media: image has zero dimensions")
	}

	cropRect := b
	cropW, cropH := origW, origH
	if zoom > 1.001 {
		cropW = max(1, int(math.Round(float64(origW)/zoom)))
		cropH = max(1, int(math.Round(float64(origH)/zoom)))
		maxOffX := origW - cropW
		maxOffY := origH - cropH
		offX := int(math.Round(float64(maxOffX) * (panX + 1.0) / 2.0))
		offX = min(maxOffX, max(0, offX))
		offY := int(math.Round(float64(maxOffY) * (panY + 1.0) / 2.0))
		offY = min(maxOffY, max(0, offY))
		cropRect = image.Rect(b.Min.X+offX, b.Min.Y+offY, b.Min.X+offX+cropW, b.Min.Y+offY+cropH)
	}

	cellW, cellH := fitHiResCells(cropW, cropH, canvasCols, canvasRows, cellPxW, cellPxH)
	offsetCol := max(0, (canvasCols-cellW)/2)
	offsetRow := max(0, (canvasRows-cellH)/2)

	if proto == "halfblock" {
		cropped := srcImg
		if zoom > 1.001 {
			cropped = cropImage(srcImg, cropRect)
		}
		rendered := renderHalfBlockTrueColor(cropped, cellW, cellH)
		var rows []string
		if rendered != "" {
			rows = strings.Split(rendered, "\n")
		}
		actualH := len(rows)
		actualW := cellW
		if actualH > 0 {
			if cnt := strings.Count(rows[0], "▀"); cnt > 0 {
				actualW = cnt
			}
		}
		actualW = min(canvasCols, max(1, actualW))
		actualH = min(canvasRows, max(1, actualH))
		return &HiResPlacement{
			Protocol:      "halfblock",
			CellW:         actualW,
			CellH:         actualH,
			OffsetCol:     max(0, (canvasCols-actualW)/2),
			OffsetRow:     max(0, (canvasRows-actualH)/2),
			PixelW:        actualW,
			PixelH:        len(rows) * 2,
			OrigW:         origW,
			OrigH:         origH,
			HalfBlockRows: rows,
		}, nil
	}

	maxPxW, maxPxH := retinaPixelBudget(cellW, cellH, cellPxW, cellPxH)

	// Re-check lossless fast-path (e.g. if zoom was clamped to 1.0) before re-encoding.
	if zoom <= 1.001 {
		if hdr, herr := InspectImageBytes(raw); herr == nil && hdr.Mime == "image/png" && origW <= maxPxW && origH <= maxPxH {
			return &HiResPlacement{
				Protocol:      proto,
				CellW:         cellW,
				CellH:         cellH,
				OffsetCol:     offsetCol,
				OffsetRow:     offsetRow,
				PixelW:        origW,
				PixelH:        origH,
				OrigW:         origW,
				OrigH:         origH,
				EscapePayload: formatHiResEscape(proto, raw, cellW, cellH),
			}, nil
		}
	}

	outImg := srcImg
	if cropRect != b {
		outImg = cropImage(srcImg, cropRect)
	}
	pixelW, pixelH := cropW, cropH
	if cropW > maxPxW || cropH > maxPxH {
		scale := math.Min(float64(maxPxW)/float64(cropW), float64(maxPxH)/float64(cropH))
		pixelW = min(maxPxW, max(1, int(math.Round(float64(cropW)*scale))))
		pixelH = min(maxPxH, max(1, int(math.Round(float64(cropH)*scale))))
		outImg = ScaleImage(outImg, pixelW, pixelH)
	}

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, outImg); err != nil {
		return nil, err
	}
	pngBytes := buf.Bytes()

	return &HiResPlacement{
		Protocol:      proto,
		CellW:         cellW,
		CellH:         cellH,
		OffsetCol:     offsetCol,
		OffsetRow:     offsetRow,
		PixelW:        pixelW,
		PixelH:        pixelH,
		OrigW:         origW,
		OrigH:         origH,
		EscapePayload: formatHiResEscape(proto, pngBytes, cellW, cellH),
	}, nil
}

func retinaPixelBudget(cellW, cellH int, cellPxW, cellPxH float64) (int, int) {
	maxPxW := min(2560, max(1280, int(math.Round(float64(cellW)*cellPxW*2.0))))
	maxPxH := min(1600, max(800, int(math.Round(float64(cellH)*cellPxH*2.0))))
	return maxPxW, maxPxH
}

func fitHiResCells(cropW, cropH, canvasCols, canvasRows int, cellPxW, cellPxH float64) (int, int) {
	cellAspect := cellPxW / cellPxH
	canvasVisualW := float64(canvasCols) * cellAspect
	canvasVisualH := float64(canvasRows)
	imgAspect := float64(cropW) / float64(cropH)

	var cellW, cellH int
	if imgAspect >= canvasVisualW/canvasVisualH {
		cellW = canvasCols
		cellH = int(math.Round(float64(cellW) * cellAspect / imgAspect))
	} else {
		cellH = canvasRows
		cellW = int(math.Round(float64(cellH) * imgAspect / cellAspect))
	}
	cellW = min(canvasCols, max(1, cellW))
	cellH = min(canvasRows, max(1, cellH))
	return cellW, cellH
}

func formatHiResEscape(proto string, pngBytes []byte, cellW, cellH int) string {
	b64 := base64.StdEncoding.EncodeToString(pngBytes)
	if proto == "iterm2" {
		return fmt.Sprintf(
			"\x1b]1337;File=inline=1;size=%d;width=%d;height=%d;preserveAspectRatio=1;doNotMoveCursor=1:%s\x07",
			len(pngBytes), cellW, cellH, b64,
		)
	}
	if len(b64) <= kittyMaxChunkBytes {
		return fmt.Sprintf("\x1b_Ga=T,f=100,i=1,c=%d,r=%d,C=1,q=2;%s\x1b\\", cellW, cellH, b64)
	}
	var sb strings.Builder
	sb.Grow(len(b64) + (len(b64)/kittyMaxChunkBytes+2)*40)
	for offset := 0; offset < len(b64); offset += kittyMaxChunkBytes {
		end := offset + kittyMaxChunkBytes
		more := 1
		if end >= len(b64) {
			end = len(b64)
			more = 0
		}
		chunk := b64[offset:end]
		if offset == 0 {
			fmt.Fprintf(&sb, "\x1b_Ga=T,f=100,i=1,c=%d,r=%d,C=1,q=2,m=1;%s\x1b\\", cellW, cellH, chunk)
		} else {
			fmt.Fprintf(&sb, "\x1b_Gm=%d;%s\x1b\\", more, chunk)
		}
	}
	return sb.String()
}

func cropImage(src image.Image, rect image.Rectangle) image.Image {
	rect = rect.Intersect(src.Bounds())
	if rect.Empty() || rect == src.Bounds() {
		return src
	}
	w, h := rect.Dx(), rect.Dy()
	if nrgba, ok := src.(*image.NRGBA); ok {
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			srcOff := nrgba.PixOffset(rect.Min.X, rect.Min.Y+y)
			dstOff := y * dst.Stride
			copy(dst.Pix[dstOff:dstOff+w*4], nrgba.Pix[srcOff:srcOff+w*4])
		}
		return dst
	}
	if rgba, ok := src.(*image.RGBA); ok {
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			srcOff := rgba.PixOffset(rect.Min.X, rect.Min.Y+y)
			dstOff := y * dst.Stride
			copy(dst.Pix[dstOff:dstOff+w*4], rgba.Pix[srcOff:srcOff+w*4])
		}
		return dst
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, a := src.At(rect.Min.X+x, rect.Min.Y+y).RGBA()
			dOff := y*dst.Stride + x*4
			dst.Pix[dOff] = uint8(r >> 8)
			dst.Pix[dOff+1] = uint8(g >> 8)
			dst.Pix[dOff+2] = uint8(bl >> 8)
			dst.Pix[dOff+3] = uint8(a >> 8)
		}
	}
	return dst
}

// RenderImagePreview renders an image file at path into an ANSI terminal string bounded by
// (cols, rows) character cells using one of three protocols:
//   - "kitty":     Kitty Graphics Protocol (\x1b_Ga=T,f=100,... chunked <=4096B base64 PNG)
//   - "iterm2":    iTerm2 Inline Images Protocol (\x1b]1337;File=inline=1;...:\a)
//   - "halfblock": Universal 24-bit TrueColor Unicode upper-half-block (`▀`) pixel renderer
//   - "auto" / "": Auto-detects terminal capabilities (defaulting to universal "halfblock" in tmux)
func RenderImagePreview(path string, cols, rows int, mode string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("media: empty image path")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return RenderImageBytesPreview(raw, cols, rows, mode)
}

// RenderThumbnailANSI renders path using automatic terminal protocol detection ("auto").
func RenderThumbnailANSI(path string, cols, rows int) (string, error) {
	return RenderImagePreview(path, cols, rows, "auto")
}

// RenderImageBytesPreview decodes raw PNG/JPEG/GIF bytes and renders a terminal preview.
func RenderImageBytesPreview(data []byte, cols, rows int, mode string) (string, error) {
	if len(data) == 0 {
		return "", errors.New("media: empty image data")
	}
	if cols <= 0 {
		cols = 32
	}
	if rows <= 0 {
		rows = 12
	}

	resolvedMode := ResolvePreviewMode(mode)

	srcImg, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("media: decode preview image failed: %w", err)
	}
	bounds := srcImg.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return "", errors.New("media: image has zero dimensions")
	}

	switch resolvedMode {
	case "kitty":
		return renderKittyPNG(srcImg, cols, rows)
	case "iterm2":
		return renderITerm2PNG(srcImg, cols, rows)
	default:
		return renderHalfBlockTrueColor(srcImg, cols, rows), nil
	}
}

// ResolvePreviewMode resolves "auto" / "" into "kitty", "iterm2", or "halfblock".
func ResolvePreviewMode(mode string) string {
	m := strings.ToLower(strings.TrimSpace(mode))
	switch m {
	case "kitty":
		return "kitty"
	case "iterm2", "iterm", "osc1337":
		return "iterm2"
	case "halfblock", "unicode", "truecolor", "ansi", "block":
		return "halfblock"
	}

	if env := strings.ToLower(strings.TrimSpace(os.Getenv("AGY_HUD_IMAGE_PROTOCOL"))); env != "" && env != "auto" {
		return ResolvePreviewMode(env)
	}

	// Inside tmux, half-block TrueColor works universally without requiring allow-passthrough.
	if os.Getenv("TMUX") != "" {
		return "halfblock"
	}

	term := strings.ToLower(os.Getenv("TERM"))
	termProg := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	if os.Getenv("KITTY_WINDOW_ID") != "" || strings.Contains(term, "kitty") || strings.Contains(term, "ghostty") || termProg == "ghostty" {
		return "kitty"
	}
	if termProg == "iterm.app" || termProg == "wezterm" || strings.EqualFold(os.Getenv("LC_TERMINAL"), "iTerm2") {
		return "iterm2"
	}
	return "halfblock"
}

func renderKittyPNG(src image.Image, cols, rows int) (string, error) {
	pngBytes, cellW, cellH, err := encodeScaledPreviewPNG(src, cols, rows)
	if err != nil {
		return "", err
	}
	b64 := base64.StdEncoding.EncodeToString(pngBytes)
	if len(b64) <= kittyMaxChunkBytes {
		return fmt.Sprintf("\x1b_Ga=T,f=100,c=%d,r=%d,q=2;%s\x1b\\", cellW, cellH, b64), nil
	}

	var sb strings.Builder
	sb.Grow(len(b64) + (len(b64)/kittyMaxChunkBytes+2)*32)
	for offset := 0; offset < len(b64); offset += kittyMaxChunkBytes {
		end := offset + kittyMaxChunkBytes
		more := 1
		if end >= len(b64) {
			end = len(b64)
			more = 0
		}
		chunk := b64[offset:end]
		if offset == 0 {
			fmt.Fprintf(&sb, "\x1b_Ga=T,f=100,c=%d,r=%d,q=2,m=%d;%s\x1b\\", cellW, cellH, more, chunk)
		} else {
			fmt.Fprintf(&sb, "\x1b_Gm=%d;%s\x1b\\", more, chunk)
		}
	}
	return sb.String(), nil
}

func renderITerm2PNG(src image.Image, cols, rows int) (string, error) {
	pngBytes, cellW, cellH, err := encodeScaledPreviewPNG(src, cols, rows)
	if err != nil {
		return "", err
	}
	b64 := base64.StdEncoding.EncodeToString(pngBytes)
	return fmt.Sprintf(
		"\x1b]1337;File=inline=1;size=%d;width=%d;height=%d;preserveAspectRatio=1:%s\x07",
		len(pngBytes), cellW, cellH, b64,
	), nil
}

func encodeScaledPreviewPNG(src image.Image, cols, rows int) ([]byte, int, int, error) {
	srcW := src.Bounds().Dx()
	srcH := src.Bounds().Dy()

	// Fit image aspect ratio into (cols, rows) terminal cells (assuming ~1:2 cell W:H aspect).
	cellW, pxH := fitHalfBlockGrid(srcW, srcH, cols, rows*2)
	cellH := (pxH + 1) / 2
	if cellH < 1 {
		cellH = 1
	}

	// Scale pixel dimensions for crisp hi-res Kitty/iTerm2 thumbnails (approx 10x20 px per cell, max 640px).
	maxPxW := cellW * 10
	maxPxH := cellH * 20
	if maxPxW > 640 {
		scale := 640.0 / float64(maxPxW)
		maxPxW = 640
		maxPxH = int(math.Max(1, math.Round(float64(maxPxH)*scale)))
	}

	dstW, dstH := srcW, srcH
	if srcW > maxPxW || srcH > maxPxH {
		scale := math.Min(float64(maxPxW)/float64(srcW), float64(maxPxH)/float64(srcH))
		dstW = int(math.Max(1, math.Round(float64(srcW)*scale)))
		dstH = int(math.Max(1, math.Round(float64(srcH)*scale)))
	}

	scaled := ScaleImage(src, dstW, dstH)
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, scaled); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), cellW, cellH, nil
}

// renderHalfBlockTrueColor renders src using 24-bit TrueColor ANSI escape sequences and
// the Unicode Upper Half Block `▀` (U+2580), packing 2 vertical pixels into each cell.
func renderHalfBlockTrueColor(src image.Image, maxCols, maxRows int) string {
	srcW := src.Bounds().Dx()
	srcH := src.Bounds().Dy()

	pxW, pxH := fitHalfBlockGrid(srcW, srcH, maxCols, maxRows*2)
	// Ensure even pixel height so every cell has a top + bottom pixel pair.
	if pxH%2 != 0 {
		if pxH+1 <= maxRows*2 {
			pxH++
		} else if pxH > 2 {
			pxH--
		} else {
			pxH = 2
		}
	}

	scaled := ScaleImage(src, pxW, pxH)
	cellRows := pxH / 2

	var sb strings.Builder
	sb.Grow(cellRows * pxW * 28)

	for row := 0; row < cellRows; row++ {
		yTop := row * 2
		yBot := yTop + 1

		prevTR, prevTG, prevTB := -1, -1, -1
		prevBR, prevBG, prevBB := -1, -1, -1

		for x := 0; x < pxW; x++ {
			tr, tg, tb := compositeOverChecker(scaled, x, yTop)
			br, bg, bb := compositeOverChecker(scaled, x, yBot)

			fgChanged := int(tr) != prevTR || int(tg) != prevTG || int(tb) != prevTB
			bgChanged := int(br) != prevBR || int(bg) != prevBG || int(bb) != prevBB

			switch {
			case fgChanged && bgChanged:
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm", tr, tg, tb, br, bg, bb)
			case fgChanged:
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm", tr, tg, tb)
			case bgChanged:
				fmt.Fprintf(&sb, "\x1b[48;2;%d;%d;%dm", br, bg, bb)
			}
			sb.WriteString("▀")

			prevTR, prevTG, prevTB = int(tr), int(tg), int(tb)
			prevBR, prevBG, prevBB = int(br), int(bg), int(bb)
		}
		sb.WriteString("\x1b[0m")
		if row < cellRows-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

func fitHalfBlockGrid(srcW, srcH, maxPxW, maxPxH int) (int, int) {
	if maxPxW < 1 {
		maxPxW = 1
	}
	if maxPxH < 2 {
		maxPxH = 2
	}
	scale := math.Min(float64(maxPxW)/float64(srcW), float64(maxPxH)/float64(srcH))
	if scale > 1.0 {
		scale = 1.0
	}
	w := int(math.Round(float64(srcW) * scale))
	h := int(math.Round(float64(srcH) * scale))
	if w < 1 {
		w = 1
	}
	if h < 2 {
		h = 2
	}
	return w, h
}

// compositeOverChecker blends premultiplied RGBA pixels in scaled over a subtle dark
// checkerboard (#1e1e2e / #2a2a3c) so transparent PNGs render cleanly on any terminal theme.
func compositeOverChecker(img *image.RGBA, x, y int) (uint8, uint8, uint8) {
	if y >= img.Bounds().Dy() {
		y = img.Bounds().Dy() - 1
	}
	off := y*img.Stride + x*4
	r := uint32(img.Pix[off])
	g := uint32(img.Pix[off+1])
	b := uint32(img.Pix[off+2])
	a := uint32(img.Pix[off+3])
	if a == 255 {
		return uint8(r), uint8(g), uint8(b)
	}
	var bgR, bgG, bgB uint32 = 0x1E, 0x1E, 0x2E
	if ((x/2)+(y/2))%2 == 1 {
		bgR, bgG, bgB = 0x2A, 0x2A, 0x3C
	}
	// img.RGBA stores alpha-premultiplied R, G, B.
	invA := 255 - a
	outR := r + (bgR*invA+127)/255
	outG := g + (bgG*invA+127)/255
	outB := b + (bgB*invA+127)/255
	if outR > 255 {
		outR = 255
	}
	if outG > 255 {
		outG = 255
	}
	if outB > 255 {
		outB = 255
	}
	return uint8(outR), uint8(outG), uint8(outB)
}
