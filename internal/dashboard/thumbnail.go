package dashboard

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"

	"github.com/redpeak5421/antigravity-hud/internal/term"
)

// RenderHalfBlockPreview decodes a local PNG/JPEG/GIF file using pure Go stdlib and
// renders a 24-bit TrueColor Unicode half-block (`▀`) thumbnail fitting (maxCols x maxRows).
// Each terminal row packs 2 vertical image pixels (foreground = top pixel, background = bottom pixel).
func RenderHalfBlockPreview(path string, maxCols, maxRows int) ([]string, error) {
	if maxCols < 4 {
		maxCols = 16
	}
	if maxRows < 2 {
		maxRows = 6
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	srcW := b.Dx()
	srcH := b.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, fmt.Errorf("dashboard: empty image bounds")
	}

	// Preserve aspect ratio accounting for ~1:2 cell width:height ratio (2 vertical pixels per cell).
	targetCols := maxCols
	targetPixH := maxRows * 2

	scaleX := float64(targetCols) / float64(srcW)
	scaleY := float64(targetPixH) / float64(srcH)
	scale := scaleX
	if scaleY < scale {
		scale = scaleY
	}
	cols := max(2, min(maxCols, int(float64(srcW)*scale)))
	pixH := max(2, min(maxRows*2, int(float64(srcH)*scale)))
	if pixH%2 != 0 {
		pixH++
	}
	rows := pixH / 2

	lines := make([]string, 0, rows)
	for ry := 0; ry < rows; ry++ {
		var sb strings.Builder
		sb.Grow(cols * 38)
		pyTop := b.Min.Y + (ry*2)*srcH/pixH
		pyBot := b.Min.Y + min(srcH-1, (ry*2+1)*srcH/pixH)

		for cx := 0; cx < cols; cx++ {
			px := b.Min.X + cx*srcW/cols
			tr, tg, tb := sampleRGB8(img, px, pyTop)
			br, bg, bb := sampleRGB8(img, px, pyBot)
			fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀", tr, tg, tb, br, bg, bb)
		}
		sb.WriteString(term.SeqResetSGR)
		lines = append(lines, sb.String())
	}
	return lines, nil
}

func sampleRGB8(img image.Image, x, y int) (uint8, uint8, uint8) {
	r, g, b, a := img.At(x, y).RGBA()
	if a == 0 {
		return 30, 41, 59 // dark slate checkerboard backdrop for transparent pixels
	}
	return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
}
