package width

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

const (
	// DefaultColumns is the fallback terminal width when headless or unprobed.
	DefaultColumns = 120
	// DefaultSafetyMargin prevents right-edge scrollbar/wide-glyph soft-wrapping.
	DefaultSafetyMargin = 2
	// MinColumns is the minimum clamped width returned by ResolveWidth.
	MinColumns = 20
)

// StripANSI removes all ANSI CSI, OSC (including OSC 8 hyperlinks terminated by BEL \x07
// or ST \x1b\\), DCS/APC/PM/SOS sequences, and 2-byte ESC sequences in O(n) time.
// Returns s with zero allocations if no ESC byte is present.
func StripANSI(s string) string {
	if strings.IndexByte(s, '\x1b') == -1 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		if s[i] == '\x1b' {
			next, _ := consumeEscape(s, i)
			i = next
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// consumeEscape advances past an ANSI escape sequence starting at s[i] == '\x1b'.
// It returns the next index after the escape sequence and an optional OSC8 state change:
// +1 when opening an OSC 8 hyperlink, -1 when closing an OSC 8 hyperlink, 0 otherwise.
func consumeEscape(s string, i int) (next int, osc8Delta int) {
	n := len(s)
	if i+1 >= n {
		return n, 0
	}
	switch s[i+1] {
	case '[': // CSI: \x1b[ ... final byte in 0x40..0x7E
		j := i + 2
		for j < n {
			c := s[j]
			if c >= 0x40 && c <= 0x7E {
				return j + 1, 0
			}
			// Guard malformed CSI: abort on control byte like another ESC or newline.
			if c < 0x20 || c > 0x7E {
				return j, 0
			}
			j++
		}
		return n, 0

	case ']', 'P', '_', '^', 'X': // OSC (]), DCS (P), APC (_), PM (^), SOS (X)
		isOSC := s[i+1] == ']'
		j := i + 2
		contentStart := j
		for j < n {
			if s[j] == '\x07' { // BEL terminator
				if isOSC {
					osc8Delta = classifyOSC8(s[contentStart:j])
				}
				return j + 1, osc8Delta
			}
			if s[j] == '\x1b' && j+1 < n && s[j+1] == '\\' { // ST (\x1b\\) terminator
				if isOSC {
					osc8Delta = classifyOSC8(s[contentStart:j])
				}
				return j + 2, osc8Delta
			}
			j++
		}
		return n, 0

	case '(', ')', '*', '+', '-', '.', '/': // 3-byte charset designation e.g. \x1b(B
		if i+2 < n {
			return i + 3, 0
		}
		return n, 0

	default:
		// 2-byte ESC sequence (e.g. \x1b7, \x1b8, \x1b=, \x1b>)
		return i + 2, 0
	}
}

// classifyOSC8 inspects the payload between `\x1b]` and terminator (`8;params;uri`).
func classifyOSC8(payload string) int {
	if !strings.HasPrefix(payload, "8;") {
		return 0
	}
	rest := payload[2:]
	semi := strings.IndexByte(rest, ';')
	if semi < 0 {
		return 0
	}
	uri := rest[semi+1:]
	if uri == "" {
		return -1
	}
	return 1
}

// VisibleWidth calculates the display column width of s in a modern terminal,
// ignoring ANSI/OSC-8 escape sequences and handling CJK/Fullwidth (2 cells),
// Wide Emoji & Regional Indicator / ZWJ grapheme sequences (2 cells),
// combining marks / variation selectors (0 cells), and ASCII (1 cell).
func VisibleWidth(s string) int {
	total := 0
	i := 0
	n := len(s)
	for i < n {
		if s[i] == '\x1b' {
			i, _ = consumeEscape(s, i)
			continue
		}
		// Fast ASCII path for non-ANSI segments without trailing combining/variation runes.
		if s[i] >= 0x20 && s[i] <= 0x7E {
			if i+1 >= n || (s[i+1] >= 0x20 && s[i+1] <= 0x7E && s[i+1] != '\x1b') {
				total++
				i++
				continue
			}
		}
		_, w, adv := nextGrapheme(s[i:])
		total += w
		i += adv
	}
	return total
}

// nextGrapheme consumes a single extended grapheme cluster from the start of s
// (assumed NOT to start with '\x1b') and returns (cluster, cellWidth, bytesConsumed).
// Stops before any '\x1b' escape sequence.
func nextGrapheme(s string) (string, int, int) {
	if len(s) == 0 {
		return "", 0, 0
	}
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError && size <= 1 {
		// Invalid UTF-8 byte: consume 1 byte, width 1 replacement glyph.
		return s[:1], 1, 1
	}

	// Control characters
	if r < 0x20 || (r >= 0x7F && r < 0xA0) {
		if r == '\t' {
			return s[:size], 4, size
		}
		return s[:size], 0, size
	}

	if isZeroWidthRune(r) {
		return s[:size], 0, size
	}

	pos := size
	cellW := runeBaseWidth(r)

	// Regional indicator flag pair: two consecutive U+1F1E6..U+1F1FF form ONE 2-cell flag.
	if isRegionalIndicator(r) && pos < len(s) && s[pos] != '\x1b' {
		r2, sz2 := utf8.DecodeRuneInString(s[pos:])
		if isRegionalIndicator(r2) {
			pos += sz2
			cellW = 2
		}
	}

	// Absorb trailing grapheme cluster extenders:
	// - Combining marks / zero-width formatters
	// - Variation selectors (FE0F upgrades narrow emoji-capable symbols to 2 cells; FE0E forces 1 cell)
	// - Emoji skin-tone modifiers (U+1F3FB..U+1F3FF)
	// - ZWJ (U+200D) + joined emoji rune (and its modifiers)
	for pos < len(s) && s[pos] != '\x1b' {
		nr, nsz := utf8.DecodeRuneInString(s[pos:])
		if nr == utf8.RuneError && nsz <= 1 {
			break
		}

		if nr == 0xFE0F { // Emoji presentation selector
			cellW = 2
			pos += nsz
			continue
		}
		if nr == 0xFE0E { // Text presentation selector
			if cellW > 1 && canTextPresent(r) {
				cellW = 1
			}
			pos += nsz
			continue
		}
		if nr == 0x20E3 { // Combining Enclosing Keycap (e.g. 1️⃣)
			cellW = 2
			pos += nsz
			continue
		}
		if isSkinToneModifier(nr) {
			cellW = 2
			pos += nsz
			continue
		}
		if nr == 0x200D { // Zero Width Joiner
			// Consume ZWJ and the joined rune if present (not starting an ESC sequence).
			if pos+nsz < len(s) && s[pos+nsz] != '\x1b' {
				jr, jsz := utf8.DecodeRuneInString(s[pos+nsz:])
				if jr != utf8.RuneError || jsz > 1 {
					pos += nsz + jsz
					cellW = 2
					continue
				}
			}
			pos += nsz
			continue
		}
		if isZeroWidthRune(nr) {
			pos += nsz
			continue
		}
		break
	}

	return s[:pos], cellW, pos
}

func isRegionalIndicator(r rune) bool {
	return r >= 0x1F1E6 && r <= 0x1F1FF
}

func isSkinToneModifier(r rune) bool {
	return r >= 0x1F3FB && r <= 0x1F3FF
}

func canTextPresent(r rune) bool {
	return r < 0x1F000
}

func isZeroWidthRune(r rune) bool {
	if r == 0x200B || r == 0x200C || r == 0x200D || r == 0xFEFF || r == 0x00AD {
		return true
	}
	if (r >= 0xFE00 && r <= 0xFE0F) || (r >= 0xE0100 && r <= 0xE01EF) {
		return true
	}
	if r >= 0xE0000 && r <= 0xE007F { // Unicode Tags (subdivision flags like 🏴󠁧󠁢󠁥󠁮󠁧󠁿)
		return true
	}
	if (r >= 0x1160 && r <= 0x11FF) || (r >= 0xD7B0 && r <= 0xD7FF) { // Conjoining Hangul Jungseong/Jongseong
		return true
	}
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r)
}

// RuneWidth returns the display cell width of a single Unicode rune (0, 1, or 2).
func RuneWidth(r rune) int {
	if r < 0x20 || (r >= 0x7F && r < 0xA0) {
		return 0
	}
	if isZeroWidthRune(r) {
		return 0
	}
	return runeBaseWidth(r)
}

func runeBaseWidth(r rune) int {
	if r < 0x1100 {
		return 1
	}
	switch {
	// Hangul Choseong
	case r >= 0x1100 && r <= 0x115F:
		return 2
	case r == 0x2329 || r == 0x232A:
		return 2
	// Default Emoji_Presentation=Yes in U+2300..U+2BFF
	case r == 0x231A || r == 0x231B || (r >= 0x23E9 && r <= 0x23EC) || r == 0x23F0 || r == 0x23F3:
		return 2
	case r == 0x25FD || r == 0x25FE:
		return 2
	case r == 0x2614 || r == 0x2615 || (r >= 0x2648 && r <= 0x2653) || r == 0x267F || r == 0x2693 ||
		r == 0x26A1 || r == 0x26AA || r == 0x26AB || r == 0x26BD || r == 0x26BE ||
		r == 0x26C4 || r == 0x26C5 || r == 0x26CE || r == 0x26D4 || r == 0x26EA ||
		r == 0x26F2 || r == 0x26F3 || r == 0x26F5 || r == 0x26FA || r == 0x26FD:
		return 2
	case r == 0x2705 || r == 0x270A || r == 0x270B || r == 0x2728 || r == 0x274C ||
		r == 0x274E || (r >= 0x2753 && r <= 0x2755) || r == 0x2757 ||
		(r >= 0x2795 && r <= 0x2797) || r == 0x27B0 || r == 0x27BF:
		return 2
	case r == 0x2B1B || r == 0x2B1C || r == 0x2B50 || r == 0x2B55:
		return 2

	// CJK Radicals, Symbols, Kana, Bopomofo, Unified Ideographs, Yi
	case r >= 0x2E80 && r <= 0x303E:
		return 2
	case r >= 0x3040 && r <= 0x33BF:
		return 2
	case r >= 0x3400 && r <= 0x4DBF:
		return 2
	case r >= 0x4E00 && r <= 0xA4CF:
		return 2
	case r >= 0xA960 && r <= 0xA97C:
		return 2
	// Hangul Syllables
	case r >= 0xAC00 && r <= 0xD7A3:
		return 2
	// CJK Compatibility Ideographs
	case r >= 0xF900 && r <= 0xFAFF:
		return 2
	// Vertical & CJK Compatibility Forms
	case r >= 0xFE10 && r <= 0xFE19:
		return 2
	case r >= 0xFE30 && r <= 0xFE6F:
		return 2
	// Fullwidth Forms & Fullwidth Currency/Symbols
	case (r >= 0xFF01 && r <= 0xFF60) || (r >= 0xFFE0 && r <= 0xFFE6):
		return 2
	// Kana Supplement & Extended
	case r >= 0x1B000 && r <= 0x1B16F:
		return 2
	// Mahjong/Playing card & Enclosed Alphanumeric/Ideographic Emoji
	case r == 0x1F004 || r == 0x1F0CF || r == 0x1F18E || (r >= 0x1F191 && r <= 0x1F19A):
		return 2
	case r >= 0x1F1E6 && r <= 0x1F2FF:
		return 2
	// Pictographs, Emoticons, Transport, Supplemental Symbols & Emoji
	case r >= 0x1F300 && r <= 0x1F64F:
		return 2
	case r >= 0x1F680 && r <= 0x1F6FF:
		return 2
	case (r >= 0x1F7E0 && r <= 0x1F7EB) || r == 0x1F7F0:
		return 2
	case r >= 0x1F900 && r <= 0x1F9FF:
		return 2
	case r >= 0x1FA70 && r <= 0x1FAFF:
		return 2
	// Supplementary Ideographic Planes (SIP & TIP)
	case r >= 0x20000 && r <= 0x2FFFD:
		return 2
	case r >= 0x30000 && r <= 0x3FFFD:
		return 2
	default:
		return 1
	}
}

// FirstGrapheme returns the first extended grapheme cluster of s (stripping ANSI first)
// without ever splitting multi-byte UTF-8 runes or ZWJ emoji sequences.
func FirstGrapheme(s string) string {
	clean := StripANSI(s)
	if clean == "" {
		return ""
	}
	cluster, _, _ := nextGrapheme(clean)
	return cluster
}

// Truncate shortens s to at most maxCells display columns, preserving ANSI CSI/OSC
// escape sequences for visible clusters up to the cut point, never splitting UTF-8 or ZWJ
// grapheme clusters, never emitting dangling opening escapes from cut-off trailing segments,
// closing any open OSC 8 hyperlink, resetting SGR before ellipsis so pill backgrounds do not
// bleed onto the ellipsis, and appending `\x1b[0m` reset whenever styled text is truncated.
func Truncate(s string, maxCells int, ellipsis string) string {
	if maxCells <= 0 || s == "" {
		return ""
	}
	if VisibleWidth(s) <= maxCells {
		return s
	}

	ellW := VisibleWidth(ellipsis)
	if ellW > maxCells {
		// Even the ellipsis doesn't fit; truncate without ellipsis to fit strictly inside maxCells.
		ellipsis = ""
		ellW = 0
	}
	budget := maxCells - ellW
	sourceHadANSI := strings.IndexByte(s, '\x1b') != -1

	var b strings.Builder
	b.Grow(len(s) + 16)

	var pendingEsc strings.Builder
	pendingOSC8 := 0

	used := 0
	flushedANSI := false
	osc8Open := false
	i := 0
	n := len(s)

	for i < n && used < budget {
		if s[i] == '\x1b' {
			next, oscDelta := consumeEscape(s, i)
			pendingEsc.WriteString(s[i:next])
			if oscDelta > 0 {
				pendingOSC8 = 1
			} else if oscDelta < 0 {
				if pendingOSC8 > 0 {
					pendingOSC8 = 0
				} else {
					pendingOSC8 = -1
				}
			}
			i = next
			continue
		}

		cluster, w, adv := nextGrapheme(s[i:])
		if used+w > budget {
			break
		}
		if pendingEsc.Len() > 0 {
			b.WriteString(pendingEsc.String())
			pendingEsc.Reset()
			flushedANSI = true
			if pendingOSC8 > 0 {
				osc8Open = true
			} else if pendingOSC8 < 0 {
				osc8Open = false
			}
			pendingOSC8 = 0
		}
		b.WriteString(cluster)
		used += w
		i += adv
	}

	if osc8Open {
		b.WriteString("\x1b]8;;\x07")
	}
	if ellipsis != "" {
		if flushedANSI {
			b.WriteString("\x1b[0m")
		}
		b.WriteString(ellipsis)
	}
	if sourceHadANSI {
		b.WriteString("\x1b[0m")
	}
	return b.String()
}

// PadRight pads s on the right with spaces to reach targetCells display columns
// (or returns s unchanged if VisibleWidth(s) >= targetCells).
func PadRight(s string, targetCells int) string {
	w := VisibleWidth(s)
	if w >= targetCells {
		return s
	}
	return s + strings.Repeat(" ", targetCells-w)
}

// FormatPath formats cwd relative to projectDir (or HomeDir) with fish-style parent
// abbreviation that never splits UTF-8 or ZWJ grapheme clusters.
//
//   - levels <= 0: full path with `~` home contraction (e.g. `~/Development/Project/antigravity-hud`)
//   - levels == 1: basename (`antigravity-hud`), or `repo/a/b/leaf` when cwd is inside projectDir
//   - levels >= 2: keeps trailing `levels` full segments and fish-abbreviates earlier segments (`~/D/Project/antigravity-hud`)
func FormatPath(cwd, projectDir string, levels int) string {
	cwd = strings.TrimSpace(cwd)
	projectDir = strings.TrimSpace(projectDir)
	if cwd == "" && projectDir == "" {
		return ""
	}
	if cwd == "" {
		cwd = projectDir
	}

	cleanCWD := filepath.ToSlash(filepath.Clean(cwd))
	cleanProj := ""
	if projectDir != "" {
		cleanProj = filepath.ToSlash(filepath.Clean(projectDir))
	}

	// Subdirectory inside workspace root: anchor to project basename (`repo/sub/dir`).
	if cleanProj != "" && cleanProj != "/" && cleanCWD != cleanProj && strings.HasPrefix(cleanCWD, cleanProj+"/") {
		repoBase := pathBase(cleanProj)
		rel := strings.TrimPrefix(cleanCWD, cleanProj+"/")
		relParts := splitNonEmpty(rel)
		if levels <= 0 {
			return repoBase + "/" + strings.Join(relParts, "/")
		}
		keepTail := levels - 1
		if keepTail < 1 {
			keepTail = 1
		}
		if len(relParts) <= keepTail {
			return repoBase + "/" + strings.Join(relParts, "/")
		}
		var out []string
		out = append(out, repoBase)
		cutoff := len(relParts) - keepTail
		for idx, seg := range relParts {
			if idx < cutoff {
				out = append(out, abbreviateSegmentFish(seg))
			} else {
				out = append(out, seg)
			}
		}
		return strings.Join(out, "/")
	}

	// Contract home directory prefix to `~`.
	home := filepath.ToSlash(filepath.Clean(core.HomeDir()))
	display := cleanCWD
	hasTilde := false
	if home != "" && home != "." && home != "/" {
		if display == home {
			return "~"
		}
		if strings.HasPrefix(display, home+"/") {
			display = "~/" + strings.TrimPrefix(display, home+"/")
			hasTilde = true
		}
	}

	if display == "/" || display == "." || display == "~" {
		return display
	}

	if levels <= 0 {
		return display
	}

	isAbs := strings.HasPrefix(display, "/")
	trimmed := strings.TrimPrefix(display, "/")
	if hasTilde {
		trimmed = strings.TrimPrefix(display, "~/")
	}
	parts := splitNonEmpty(trimmed)
	if len(parts) == 0 {
		if hasTilde {
			return "~"
		}
		if isAbs {
			return "/"
		}
		return display
	}

	if levels == 1 {
		return parts[len(parts)-1]
	}

	// levels >= 2: keep trailing `levels` segments intact, fish-abbreviate earlier segments.
	if len(parts) <= levels {
		joined := strings.Join(parts, "/")
		if hasTilde {
			return "~/" + joined
		}
		if isAbs {
			return "/" + joined
		}
		return joined
	}

	cutoff := len(parts) - levels
	abbr := make([]string, len(parts))
	for idx, seg := range parts {
		if idx < cutoff {
			abbr[idx] = abbreviateSegmentFish(seg)
		} else {
			abbr[idx] = seg
		}
	}
	joined := strings.Join(abbr, "/")
	if hasTilde {
		return "~/" + joined
	}
	if isAbs {
		return "/" + joined
	}
	return joined
}

// AbbreviateFish abbreviates all parent segments to 1 grapheme cluster while keeping
// the final segment intact (e.g. `~/Development/Project/antigravity-hud` -> `~/D/P/antigravity-hud`).
func AbbreviateFish(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	clean := filepath.ToSlash(filepath.Clean(path))
	home := filepath.ToSlash(filepath.Clean(core.HomeDir()))
	hasTilde := false
	if home != "" && home != "." && home != "/" {
		if clean == home {
			return "~"
		}
		if strings.HasPrefix(clean, home+"/") {
			clean = strings.TrimPrefix(clean, home+"/")
			hasTilde = true
		}
	}
	isAbs := !hasTilde && strings.HasPrefix(clean, "/")
	parts := splitNonEmpty(strings.TrimPrefix(clean, "/"))
	if len(parts) == 0 {
		if hasTilde {
			return "~"
		}
		return "/"
	}
	for i := 0; i < len(parts)-1; i++ {
		parts[i] = abbreviateSegmentFish(parts[i])
	}
	joined := strings.Join(parts, "/")
	if hasTilde {
		return "~/" + joined
	}
	if isAbs {
		return "/" + joined
	}
	return joined
}

// abbreviateSegmentFish shortens a directory name to its first grapheme cluster
// (or `.` + first grapheme cluster for hidden dot-directories like `.gemini` -> `.g`).
func abbreviateSegmentFish(seg string) string {
	if seg == "" || seg == "." || seg == ".." {
		return seg
	}
	if strings.HasPrefix(seg, ".") && len(seg) > 1 {
		first := FirstGrapheme(seg[1:])
		if first != "" {
			return "." + first
		}
		return seg
	}
	first := FirstGrapheme(seg)
	if first == "" {
		return seg
	}
	return first
}

func pathBase(p string) string {
	p = strings.TrimRight(p, "/")
	if p == "" {
		return "/"
	}
	idx := strings.LastIndexByte(p, '/')
	if idx < 0 {
		return p
	}
	return p[idx+1:]
}

func splitNonEmpty(s string) []string {
	raw := strings.Split(s, "/")
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		if p != "" && p != "." {
			out = append(out, p)
		}
	}
	return out
}

// ResolveWidth executes the 5-step terminal width waterfall:
//  1. $AGY_HUD_WIDTH (explicit override)
//  2. stdinWidth (StatusLineData.TerminalWidth from `agy`)
//  3. /dev/tty TIOCGWINSZ ioctl (with stderr fallback)
//  4. $COLUMNS environment variable
//  5. DefaultColumns (120)
//
// Applies the configured safety margin ($AGY_HUD_MARGIN, defaulting to 0 when
// $AGY_HUD_WIDTH is explicitly set and DefaultSafetyMargin=2 otherwise) clamped to MinColumns.
func ResolveWidth(stdinWidth int) int {
	margin, hasMarginEnv := parseEnvNonNegInt("AGY_HUD_MARGIN")
	if v, ok := parseEnvPosInt("AGY_HUD_WIDTH"); ok {
		if !hasMarginEnv {
			margin = 0
		}
		return applyMargin(v, margin)
	}
	if !hasMarginEnv {
		margin = DefaultSafetyMargin
	}
	return ResolveWidthWithMargin(stdinWidth, margin)
}

// ResolveWidthWithMargin resolves terminal width via the 5-step waterfall and subtracts margin.
func ResolveWidthWithMargin(stdinWidth int, margin int) int {
	raw := ResolveRawWidth(stdinWidth)
	return applyMargin(raw, margin)
}

// ResolveRawWidth resolves the raw un-margined terminal column count via the 5-step waterfall:
// `AGY_HUD_WIDTH` -> `stdinWidth` -> `/dev/tty` `TIOCGWINSZ` -> `COLUMNS` -> `120`.
func ResolveRawWidth(stdinWidth int) int {
	if v, ok := parseEnvPosInt("AGY_HUD_WIDTH"); ok {
		return v
	}
	if stdinWidth > 0 {
		return stdinWidth
	}
	if ttyCols := probeTTYColumns(); ttyCols > 0 {
		return ttyCols
	}
	if v, ok := parseEnvPosInt("COLUMNS"); ok {
		return v
	}
	return DefaultColumns
}

func applyMargin(cols, margin int) int {
	if margin < 0 {
		margin = 0
	}
	eff := cols - margin
	if eff < MinColumns {
		if cols > 0 && cols < MinColumns {
			return cols
		}
		return MinColumns
	}
	return eff
}

func parseEnvPosInt(key string) (int, bool) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 0, false
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

func parseEnvNonNegInt(key string) (int, bool) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 0, false
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}
