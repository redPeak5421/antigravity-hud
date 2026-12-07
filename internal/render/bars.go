package render

import (
	"fmt"
	"math"
	"strings"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/theme"
)

var (
	smoothSubBlocks = [9]rune{' ', '▏', '▎', '▍', '▌', '▋', '▊', '▉', '█'}
	brailleLevels   = [8]rune{'⣀', '⣄', '⣤', '⣦', '⣶', '⣷', '⣿', '⣿'}
	asciiSparkline  = [8]byte{'.', '_', '-', '=', '+', '*', '#', '#'}
)

// RenderBar renders a progress meter of exact `cells` terminal columns in the requested BarStyle.
// Supports smooth 1/8th sub-cell blocks, full blocks, dots, braille, and pure ASCII.
func RenderBar(pct float64, cells int, style core.BarStyle, iconMode core.IconMode, pal theme.Palette, fillColor theme.ColorSpec) string {
	if cells <= 0 {
		return ""
	}
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100
	}
	if iconMode == core.IconModeASCII {
		style = core.BarStyleASCII
	}

	switch style {
	case core.BarStyleASCII:
		filled := int(math.Round((pct / 100.0) * float64(cells)))
		if pct > 0 && filled == 0 {
			filled = 1
		}
		if filled > cells {
			filled = cells
		}
		fillStr := strings.Repeat("#", filled)
		emptyStr := strings.Repeat("-", cells-filled)
		return pal.FG(fillColor, fillStr) + pal.Dim(emptyStr)

	case core.BarStyleBlock:
		filled := int(math.Round((pct / 100.0) * float64(cells)))
		if pct > 0 && filled == 0 {
			filled = 1
		}
		if filled > cells {
			filled = cells
		}
		fillStr := strings.Repeat("█", filled)
		emptyStr := strings.Repeat("░", cells-filled)
		return pal.FG(fillColor, fillStr) + pal.Dim(emptyStr)

	case core.BarStyleDot:
		filled := int(math.Round((pct / 100.0) * float64(cells)))
		if pct > 0 && filled == 0 {
			filled = 1
		}
		if filled > cells {
			filled = cells
		}
		fillStr := strings.Repeat("●", filled)
		emptyStr := strings.Repeat("·", cells-filled)
		return pal.FG(fillColor, fillStr) + pal.Dim(emptyStr)

	case core.BarStyleBraille:
		eighths := int(math.Round((pct / 100.0) * float64(cells*7)))
		if pct > 0 && eighths == 0 {
			eighths = 1
		}
		var fillB, emptyB strings.Builder
		for i := 0; i < cells; i++ {
			rem := eighths - i*7
			switch {
			case rem >= 7:
				fillB.WriteRune('⣿')
			case rem > 0:
				fillB.WriteRune(brailleLevels[rem])
			default:
				emptyB.WriteRune('⣀')
			}
		}
		return pal.FG(fillColor, fillB.String()) + pal.Dim(emptyB.String())

	default: // BarStyleSmooth (1/8th sub-cell blocks ▏▎▍▌▋▊▉█)
		totalEighths := int(math.Round((pct / 100.0) * float64(cells*8)))
		if pct > 0 && totalEighths == 0 {
			totalEighths = 1
		}
		if totalEighths > cells*8 {
			totalEighths = cells * 8
		}
		fullCells := totalEighths / 8
		remEighth := totalEighths % 8
		emptyCells := cells - fullCells
		var fillB strings.Builder
		if fullCells > 0 {
			fillB.WriteString(strings.Repeat("█", fullCells))
		}
		if remEighth > 0 && emptyCells > 0 {
			fillB.WriteRune(smoothSubBlocks[remEighth])
			emptyCells--
		}
		emptyStr := ""
		if emptyCells > 0 {
			emptyStr = strings.Repeat("░", emptyCells)
		}
		return pal.FG(fillColor, fillB.String()) + pal.Dim(emptyStr)
	}
}

// RenderSparkline renders a compact Braille (`⣀⣄⣤⣦⣶⣷⣿`) or ASCII velocity sparkline
// over the most recent `maxPoints` turn token deltas.
func RenderSparkline(history []int, maxPoints int, iconMode core.IconMode, pal theme.Palette, fg theme.ColorSpec) string {
	if len(history) == 0 || maxPoints <= 0 {
		return ""
	}
	slice := history
	if len(slice) > maxPoints {
		slice = slice[len(slice)-maxPoints:]
	}
	minV, maxV := slice[0], slice[0]
	hasPositive := false
	for _, v := range slice {
		if v > 0 {
			hasPositive = true
		}
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	if !hasPositive {
		return ""
	}
	span := maxV - minV
	var b strings.Builder
	for _, v := range slice {
		lvl := 3
		if span > 0 {
			lvl = ((v - minV) * 6) / span
		} else if maxV > 0 {
			lvl = 4
		}
		if lvl < 0 {
			lvl = 0
		} else if lvl > 6 {
			lvl = 6
		}
		if iconMode == core.IconModeASCII {
			b.WriteByte(asciiSparkline[lvl])
		} else {
			b.WriteRune(brailleLevels[lvl])
		}
	}
	return pal.FG(fg, b.String())
}

// FormatTokens formats token counts compactly (`940`, `12.4k`, `136k`, `1.0M`).
func FormatTokens(n int) string {
	if n < 0 {
		n = 0
	}
	switch {
	case n >= 1_000_000:
		v := float64(n) / 1_000_000.0
		if v >= 10 {
			return fmt.Sprintf("%.0fM", v)
		}
		return strings.Replace(fmt.Sprintf("%.1fM", v), ".0M", "M", 1)
	case n >= 100_000:
		return fmt.Sprintf("%dk", (n+500)/1000)
	case n >= 1_000:
		v := float64(n) / 1000.0
		s := fmt.Sprintf("%.1fk", v)
		return strings.Replace(s, ".0k", "k", 1)
	default:
		return fmt.Sprintf("%d", n)
	}
}

// FormatBytes formats byte sizes compactly (`512B`, `68K`, `4.2MB`).
func FormatBytes(b int64) string {
	if b < 0 {
		b = 0
	}
	const (
		kb = 1024
		mb = 1024 * 1024
	)
	switch {
	case b >= mb:
		return fmt.Sprintf("%.1fMB", float64(b)/float64(mb))
	case b >= kb:
		return fmt.Sprintf("%dK", (b+kb/2)/kb)
	default:
		return fmt.Sprintf("%dB", b)
	}
}

// FormatDuration formats elapsed or countdown seconds (`45s`, `14m`, `2h14m`, `1d4h`).
func FormatDuration(sec int64) string {
	if sec <= 0 {
		return "0s"
	}
	if sec < 60 {
		return fmt.Sprintf("%ds", sec)
	}
	mins := sec / 60
	if mins < 60 {
		return fmt.Sprintf("%dm", mins)
	}
	hours := mins / 60
	remMins := mins % 60
	if hours < 24 {
		if remMins == 0 {
			return fmt.Sprintf("%dh", hours)
		}
		return fmt.Sprintf("%dh%dm", hours, remMins)
	}
	days := hours / 24
	remHours := hours % 24
	if remHours == 0 {
		return fmt.Sprintf("%dd", days)
	}
	return fmt.Sprintf("%dd%dh", days, remHours)
}

// FormatDurationSpaced formats countdown seconds with a space between units (`5d 7h`, `2h 37m`, `45m`).
func FormatDurationSpaced(sec int64) string {
	if sec <= 0 {
		return "0s"
	}
	if sec < 60 {
		return fmt.Sprintf("%ds", sec)
	}
	mins := sec / 60
	if mins < 60 {
		return fmt.Sprintf("%dm", mins)
	}
	hours := mins / 60
	remMins := mins % 60
	if hours < 24 {
		if remMins == 0 {
			return fmt.Sprintf("%dh", hours)
		}
		return fmt.Sprintf("%dh %dm", hours, remMins)
	}
	days := hours / 24
	remHours := hours % 24
	if remHours == 0 {
		return fmt.Sprintf("%dd", days)
	}
	return fmt.Sprintf("%dd %dh", days, remHours)
}

// FormatUSD formats USD session spend (`$0.01`, `$0.18`, `$1.42`).
func FormatUSD(usd float64) string {
	if usd < 0.01 {
		return fmt.Sprintf("$%.3f", usd)
	}
	return fmt.Sprintf("$%.2f", usd)
}
