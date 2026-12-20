package width
import ("math/bits"; "os"; "path/filepath"; "strconv"; "strings"; "unicode"; "unicode/utf8"; "unsafe"; "github.com/redpeak5421/antigravity-hud/internal/core")
const (DefaultColumns, DefaultSafetyMargin, MinColumns = 120, 2, 20; spaces128 = "                                                                                                                                "; m80, m20, m01 = 0x8080808080808080, 0x2020202020202020, 0x0101010101010101)
var wideTab = [...]uint32{
	0x1100<<15 | 0x5F, 0x231A<<15 | 1, 0x2329<<15 | 1, 0x23E9<<15 | 3, 0x23F0 << 15, 0x23F3 << 15, 0x25FD<<15 | 1, 0x2614<<15 | 1, 0x2648<<15 | 0xB, 0x267F << 15, 0x2693 << 15, 0x26A1 << 15, 0x26AA<<15 | 1, 0x26BD<<15 | 1, 0x26C4<<15 | 1, 0x26CE << 15, 0x26D4 << 15, 0x26EA << 15, 0x26F2<<15 | 1, 0x26F5 << 15, 0x26FA << 15, 0x26FD << 15, 0x2705 << 15, 0x270A<<15 | 1, 0x2728 << 15, 0x274C << 15, 0x274E << 15, 0x2753<<15 | 2, 0x2757 << 15,
	0x2795<<15 | 2, 0x27B0 << 15, 0x27BF << 15, 0x2B1B<<15 | 1, 0x2B50 << 15, 0x2B55 << 15, 0x2E80<<15 | 0x1BE, 0x3040<<15 | 0x37F, 0x3400<<15 | 0x19BF, 0x4E00<<15 | 0x56CF, 0xA960<<15 | 0x1C, 0xAC00<<15 | 0x2BA3, 0xF900<<15 | 0x1FF, 0xFE10<<15 | 9, 0xFE30<<15 | 0x3F, 0xFF01<<15 | 0x5F, 0xFFE0<<15 | 6, 0x1B000<<15 | 0x16F, 0x1F004 << 15, 0x1F0CF << 15, 0x1F18E << 15, 0x1F191<<15 | 9, 0x1F1E6<<15 | 0x119, 0x1F300<<15 | 0x34F, 0x1F680<<15 | 0x7F, 0x1F7E0<<15 | 0xB, 0x1F7F0 << 15, 0x1F900<<15 | 0xFF, 0x1FA70<<15 | 0x8F,
}
func skipEsc(s string, i int) (int, int) {
	n := len(s); if i+1 >= n { return n, 0 }
	switch s[i+1] {
	case '[': for j := i + 2; j < n; j++ { if c := s[j]; c >= 0x40 && c <= 0x7E { return j + 1, 0 } else if c < 0x20 || c > 0x7E { return j, 0 } }; return n, 0
	case ']', 'P', '_', '^', 'X':
		isOSC, cs := s[i+1] == ']', i+2
		for j := cs; j < n; j++ {
			if s[j] == '\x07' || (s[j] == '\x1b' && j+1 < n && s[j+1] == '\\') {
				d := 0; if isOSC && j-cs >= 2 && s[cs] == '8' && s[cs+1] == ';' { if semi := strings.IndexByte(s[cs+2:j], ';'); semi >= 0 { if cs+2+semi+1 == j { d = -1 } else { d = 1 } } }
				if s[j] == '\x07' { return j + 1, d }; return j + 2, d
			}
		}
		return n, 0
	case '(', ')', '*', '+', '-', '.', '/': if i+2 < n { return i + 3, 0 }; return n, 0
	}
	return i + 2, 0
}
func skipCSI(s string, i int) int {
	if n := len(s); i+1 < n && s[i+1] == '[' { j := i + 2; for j < n && s[j] >= 0x20 && s[j] < 0x40 { j++ }; if j < n && s[j] >= 0x40 && s[j] <= 0x7E { return j + 1 } }
	return 0
}
func scanASCII(s string, i int) int {
	n, ptr := len(s), unsafe.Pointer(unsafe.StringData(s))
	for i+8 <= n { v := *(*uint64)(unsafe.Add(ptr, i)); if m := (v | (v + m01) | (v - m20)) & m80; m != 0 { return i + bits.TrailingZeros64(m)>>3 }; i += 8 }
	for i < n && s[i] >= 0x20 && s[i] < 0x7F { i++ }
	return i
}
func StripANSI(s string) string {
	i := strings.IndexByte(s, '\x1b'); if i < 0 { return s }
	var b strings.Builder; b.Grow(len(s)); start := 0
	for { b.WriteString(s[start:i]); if k := skipCSI(s, i); k > 0 { i = k } else { i, _ = skipEsc(s, i) }; start = i; if j := strings.IndexByte(s[i:], '\x1b'); j < 0 { break } else { i += j } }
	b.WriteString(s[start:]); return b.String()
}
func VisibleWidth(s string) int {
	total, i, n := 0, 0, len(s)
	for i < n {
		c := s[i]
		if c >= 0x20 && c < 0x7F {
			j := scanASCII(s, i)
			if j < n && (s[j] == 0xEF || (s[j] == 0xE2 && j+1 < n && s[j+1] < 0x84) || (s[j] == 0xF0 && j+2 < n && s[j+1] == 0x9F && s[j+2] == 0x8F)) { total += j - i - 1; _, w, adv := nextGrapheme(s[j-1:]); total += w; i = j - 1 + adv } else { total += j - i; i = j }; continue
		}
		if c == '\x1b' { if k := skipCSI(s, i); k > 0 { i = k } else { i, _ = skipEsc(s, i) }; continue }
		if c >= 0xC2 && c <= 0xCB && i+1 < n && (s[i+1]&0xC0) == 0x80 && !(c == 0xC2 && (s[i+1] < 0xA0 || s[i+1] == 0xAD)) && (i+2 >= n || s[i+2] < 0xE2) { total++; i += 2; continue }
		if c == 0xE2 && i+2 < n && (s[i+2]&0xC0) == 0x80 && (s[i+1] == 0x94 || s[i+1] == 0x95 || (s[i+1] == 0x96 && s[i+2] < 0xA0) || (s[i+1] >= 0xA0 && s[i+1] <= 0xA3) || (s[i+1] == 0x9C && s[i+2] >= 0x8C && s[i+2] <= 0xA7)) && (i+3 >= n || s[i+3] < 0xE2 || (s[i+3] == 0xE2 && i+4 < n && s[i+4] >= 0x94)) { total++; i += 3; continue }
		if ((c >= 0xE5 && c <= 0xE9) || (c == 0xE4 && i+1 < n && s[i+1] >= 0xB8)) && i+2 < n && (s[i+1]&0xC0) == 0x80 && (s[i+2]&0xC0) == 0x80 && (i+3 >= n || s[i+3] < 0x80 || (s[i+3] >= 0xE4 && s[i+3] <= 0xE9)) { total += 2; i += 3; continue }
		_, w, adv := nextGrapheme(s[i:]); total += w; i += adv
	}
	return total
}
func nextGrapheme(s string) (string, int, int) {
	if len(s) == 0 { return "", 0, 0 }
	r, pos := utf8.DecodeRuneInString(s); if r == utf8.RuneError && pos <= 1 { return s[:1], 1, 1 }
	if r < 0x20 || (r >= 0x7F && r < 0xA0) { if r == '\t' { return s[:pos], 4, pos }; return s[:pos], 0, pos }; if isZeroWidthRune(r) { return s[:pos], 0, pos }
	w := runeBaseWidth(r)
	if r >= 0x1F1E6 && r <= 0x1F1FF && pos < len(s) && s[pos] >= 0xF0 { if r2, sz2 := utf8.DecodeRuneInString(s[pos:]); r2 >= 0x1F1E6 && r2 <= 0x1F1FF { pos += sz2; w = 2 } }
	for pos < len(s) {
		b := s[pos]; if b < 0x80 || (b >= 0xE4 && b <= 0xE9) { break }
		if b == 0xE2 && pos+2 < len(s) && s[pos+1] == 0x80 && s[pos+2] == 0x8D { pos += 3; if pos+3 < len(s) && s[pos] == 0xF0 && (s[pos+1]&0xC0) == 0x80 && (s[pos+2]&0xC0) == 0x80 && (s[pos+3]&0xC0) == 0x80 { pos += 4; w = 2; continue }; if pos < len(s) && s[pos] != '\x1b' { if jr, jsz := utf8.DecodeRuneInString(s[pos:]); jr != utf8.RuneError || jsz > 1 { pos += jsz; w = 2 } }; continue }
		nr, nsz := utf8.DecodeRuneInString(s[pos:]); if nr == utf8.RuneError && nsz <= 1 { break }
		if nr == 0xFE0F || nr == 0x20E3 || (nr >= 0x1F3FB && nr <= 0x1F3FF) { w = 2; pos += nsz } else if nr == 0xFE0E { if w > 1 && r < 0x1F000 { w = 1 }; pos += nsz } else if isZeroWidthRune(nr) { pos += nsz } else { break }
	}
	return s[:pos], w, pos
}
func isZeroWidthRune(r rune) bool {
	if r < 0x0300 { return r == 0x00AD }
	if (r >= 0x2500 && r <= 0x2BFF) || (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0xAC00 && r <= 0xD7A3) || (r >= 0x1F000 && r <= 0x1FFFF) { return false }
	if r == 0x200B || r == 0x200C || r == 0x200D || r == 0xFEFF || (r >= 0xFE00 && r <= 0xFE0F) || (r >= 0x1160 && r <= 0x11FF) || (r >= 0xD7B0 && r <= 0xD7FF) || (r >= 0xE0000 && r <= 0xE007F) || (r >= 0xE0100 && r <= 0xE01EF) { return true }
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r)
}
func RuneWidth(r rune) int { if r < 0x20 || (r >= 0x7F && r < 0xA0) || isZeroWidthRune(r) { return 0 }; return runeBaseWidth(r) }
func runeBaseWidth(r rune) int {
	if r < 0x1100 || (r >= 0x2500 && r <= 0x25FC) || (r >= 0x2800 && r <= 0x2B1A) { return 1 }
	if (r >= 0x4E00 && r <= 0xA4CF) || (r >= 0x1F300 && r <= 0x1F64F) { return 2 }
	if r >= 0x20000 { if r <= 0x2FFFD || (r >= 0x30000 && r <= 0x3FFFD) { return 2 }; return 1 }
	for lo, hi := 0, len(wideTab); lo < hi; { m := int(uint(lo+hi) >> 1); e := wideTab[m]; s := rune(e >> 15); if r < s { hi = m } else if r > s+rune(e&0x7FFF) { lo = m + 1 } else { return 2 } }
	return 1
}
func FirstGrapheme(s string) string { clean := StripANSI(s); if clean == "" { return "" }; c, _, _ := nextGrapheme(clean); return c }
func Truncate(s string, maxCells int, ellipsis string) string {
	if maxCells <= 0 || s == "" { return "" }
	ellW := 0; if ellipsis == "…" { ellW = 1 } else if ellipsis != "" { ellW = VisibleWidth(ellipsis) }; if ellW > maxCells { ellipsis, ellW = "", 0 }
	budget, used, i, n, cutPos, pOSC8 := maxCells-ellW, 0, 0, len(s), 0, 0
	hadANSI, pEsc, flushed, osc8, cutF, cutO, cutDone := false, false, false, false, false, false, budget <= 0
	flush := func() { if pEsc { flushed, pEsc = true, false; if pOSC8 > 0 { osc8 = true } else if pOSC8 < 0 { osc8 = false }; pOSC8 = 0 } }
	build := func(tail int) string {
		var b strings.Builder; b.Grow(cutPos + len(ellipsis) + 16); b.WriteString(s[:cutPos])
		if cutO { b.WriteString("\x1b]8;;\x07") }; if ellipsis != "" { if cutF { b.WriteString("\x1b[0m") }; b.WriteString(ellipsis) }
		if hadANSI || strings.IndexByte(s[tail:], '\x1b') != -1 { b.WriteString("\x1b[0m") }; return b.String()
	}
	for i < n {
		c := s[i]
		if c >= 0x20 && c < 0x7F {
			j := scanASCII(s, i); if j < n && s[j] >= 0x80 { j-- }
			if run := j - i; run > 0 {
				if !cutDone {
					if rem := budget - used; run <= rem { flush(); cutPos, cutF, cutO = j, flushed, osc8; if run == rem { cutDone = true } } else { if rem > 0 { flush(); cutPos, cutF, cutO = i+rem, flushed, osc8 }; cutDone = true }
				}
				if used += run; used > maxCells { return build(j) }
				i = j; continue
			}
		}
		if c == '\x1b' {
			hadANSI = true; next, d := skipCSI(s, i), 0; if next == 0 { next, d = skipEsc(s, i) }
			if !cutDone { pEsc = true; if d > 0 { pOSC8 = 1 } else if d < 0 { if pOSC8 > 0 { pOSC8 = 0 } else { pOSC8 = -1 } } }; i = next; continue
		}
		var w, adv int
		if c == 0xE2 && i+2 < n && (s[i+2]&0xC0) == 0x80 && (s[i+1] == 0x94 || s[i+1] == 0x95 || (s[i+1] == 0x96 && s[i+2] < 0xA0)) && (i+3 >= n || s[i+3] < 0x80) { w, adv = 1, 3 } else { _, w, adv = nextGrapheme(s[i:]) }
		if !cutDone { if used+w <= budget { flush(); cutPos, cutF, cutO = i+adv, flushed, osc8; if used+w == budget { cutDone = true } } else { cutDone = true } }
		used += w; i += adv
		if used > maxCells { return build(i) }
	}
	return s
}
func PadRight(s string, targetCells int) string { pad := targetCells - VisibleWidth(s); if pad <= 0 { return s }; if pad <= len(spaces128) { return s + spaces128[:pad] }; return s + strings.Repeat(" ", pad) }
func FormatPath(cwd, projectDir string, levels int) string {
	cwd, projectDir = strings.TrimSpace(cwd), strings.TrimSpace(projectDir); if cwd == "" { if projectDir == "" { return "" }; cwd = projectDir }
	cleanCWD := filepath.ToSlash(filepath.Clean(cwd))
	if projectDir != "" {
		cp := filepath.ToSlash(filepath.Clean(projectDir))
		if sub, ok := pathSuffix(cleanCWD, cp); ok && sub != "" {
			rel := splitNonEmpty(sub)
			if levels > 0 { for i := 0; i < len(rel)-max(levels-1, 1); i++ { rel[i] = abbrFish(rel[i]) } }
			return cp[strings.LastIndexByte(cp, '/')+1:] + "/" + strings.Join(rel, "/")
		}
	}
	return formatPath(cleanCWD, levels, false)
}
func pathSuffix(path, base string) (string, bool) {
	if len(path) < len(base) || strings.HasSuffix(base, "/") { return "", false }
	if prefix := path[:len(base)]; prefix != base && (filepath.Separator != '\\' || !strings.EqualFold(prefix, base)) { return "", false }
	if path = path[len(base):]; path == "" { return "", true }
	return strings.CutPrefix(path, "/")
}
func AbbreviateFish(path string) string { if path = strings.TrimSpace(path); path == "" { return "" }; return formatPath(filepath.ToSlash(filepath.Clean(path)), 1, true) }
func formatPath(clean string, levels int, allParents bool) string {
	home, tilde := filepath.ToSlash(filepath.Clean(core.HomeDir())), false
	if home != "" && home != "." {
		if sub, ok := pathSuffix(clean, home); ok {
			if sub == "" { return "~" }
			clean, tilde = sub, true
		}
	}
	if !allParents && (clean == "/" || clean == "." || clean == "~" || levels <= 0) { if tilde { return "~/" + clean }; return clean }
	// Drive letters and UNC roots are not directory names to abbreviate.
	volume := filepath.ToSlash(filepath.VolumeName(clean))
	if volume != "" {
		if clean == volume || clean == volume+"/" { return clean }
		clean = clean[len(volume):]
	}
	isAbs, parts := !tilde && strings.HasPrefix(clean, "/"), splitNonEmpty(strings.TrimPrefix(clean, "/"))
	if len(parts) == 0 { if tilde { return "~" }; if isAbs { return "/" }; return clean }; if !allParents && levels == 1 { return parts[len(parts)-1] }
	cutoff := len(parts) - levels; if allParents { cutoff = len(parts) - 1 }; for i := 0; i < cutoff; i++ { parts[i] = abbrFish(parts[i]) }
	joined := strings.Join(parts, "/"); if tilde { return "~/" + joined }; if isAbs { return volume + "/" + joined }; return volume + joined
}
func abbrFish(seg string) string { if seg == "" || seg == "." || seg == ".." { return seg }; if seg[0] == '.' && len(seg) > 1 { if f := FirstGrapheme(seg[1:]); f != "" { return "." + f }; return seg }; if f := FirstGrapheme(seg); f != "" { return f }; return seg }
func splitNonEmpty(s string) []string { var out []string; for _, p := range strings.Split(s, "/") { if p != "" && p != "." { out = append(out, p) } }; return out }
func ResolveWidth(stdinWidth int) int { margin, hasM := parseEnvInt("AGY_HUD_MARGIN", 0); if v, ok := parseEnvInt("AGY_HUD_WIDTH", 1); ok { if !hasM { margin = 0 }; return applyMargin(v, margin) }; if !hasM { margin = DefaultSafetyMargin }; return ResolveWidthWithMargin(stdinWidth, margin) }
func ResolveWidthWithMargin(stdinWidth, margin int) int { return applyMargin(ResolveRawWidth(stdinWidth), margin) }
func ResolveRawWidth(stdinWidth int) int { if v, ok := parseEnvInt("AGY_HUD_WIDTH", 1); ok { return v }; if stdinWidth > 0 { return stdinWidth }; if c := probeTTYColumns(); c > 0 { return c }; if v, ok := parseEnvInt("COLUMNS", 1); ok { return v }; return DefaultColumns }
func applyMargin(cols, margin int) int { if margin < 0 { margin = 0 }; if eff := cols - margin; eff < MinColumns { if cols > 0 && cols < MinColumns { return cols }; return MinColumns } else { return eff } }
func parseEnvInt(key string, minVal int) (int, bool) { if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key))); err == nil && v >= minVal { return v, true }; return 0, false }
