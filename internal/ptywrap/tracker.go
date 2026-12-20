package ptywrap

import ("bytes"; "encoding/binary"; "math/bits"; "strconv"; "strings"; "sync"; "unicode/utf8"; "github.com/redpeak5421/antigravity-hud/internal/width")

const ( SeqEnableClickMouse, SeqDisableClickMouse, SeqDisableWin32Input, maxTrackedOSCLen, maxTrackedCSILen, defaultTermCols = "\x1b[?1000h\x1b[?1002h\x1b[?1003h\x1b[?1006h", "\x1b[?9l\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l", "\x1b[?9001l", 1024, 256, 220 )

var (
	osc8PrefixB, hud7777PrefB, osc8LeadB, osc7777LeadB, sentinelHostB, sentinelPathB = []byte("8;"), []byte("7777;hud;"), []byte("\x1b]8;"), []byte("\x1b]7777;hud;"), []byte("agyhud.invalid"), []byte("agyhud.invalid/")
	markPresetB, markDashB, markHashB, markQuotaB                                    = []byte("[◈ "), []byte("[≡]"), []byte("[#]"), []byte("🔋 ")
	markStarB, mark5hB, markWeekB, markCtxB                                          = []byte("✦ "), []byte("5h:"), []byte("week:"), []byte("/1M)")
)

type (
	trackerState   uint8
	hudMarkerEvent struct { sessionID string; topRow, lineCount int }
	plainTarget    struct { trim, norm, pref, bmpPref, qTok []byte; valid, hasPre, hasDash, hasHsh, hasStar, has5h, hasWeek, hasCtx bool }
	OutputTracker  struct {
		mu sync.Mutex; termRows, termCols, curRow, curCol, savedRow, savedCol, scrollTop, scrollBot, savedScrollTop, savedScrollBot int; altScreen, syncOutput, mouse1000, mouse1002, mouse1003, agyMouse, suspended, inSentinelLink bool
		cells, savedCells []rune; rowLen, savedRowLen []int; rowHasWide, savedRowHasWide []bool; topIdx, savedTopIdx, savedRows, savedCols, utf8Len, hudTopRow, hudLineCount int
		lastRune rune; utf8Buf [4]byte; hudSessionID string; OnHudMarker func(sessionID string, topRow, lineCount int); state trackerState; seqBuf, tb, nb, pb, outBuf []byte
		gridVer, cacheVer uint64; cacheRow, cacheN, cacheTop int; cachePL [4]string
	}
)

const ( stNormal trackerState = iota; stEsc; stCSI; stOSC; stOSCEsc; stOSCPass; stOSCPassEsc; stStr; stStrEsc; stCharset )

func NewOutputTracker(termRows int) *OutputTracker { if termRows < 1 { termRows = 24 }; return &OutputTracker{termRows: termRows, termCols: defaultTermCols, curRow: 1, curCol: 1, savedRow: 1, savedCol: 1, scrollTop: 1, scrollBot: termRows, savedScrollTop: 1, savedScrollBot: termRows, cells: make([]rune, termRows*defaultTermCols), rowLen: make([]int, termRows), rowHasWide: make([]bool, termRows), seqBuf: make([]byte, 0, 64), tb: make([]byte, 0, 512), nb: make([]byte, 0, 512), pb: make([]byte, 0, 1024), gridVer: 1} }
func (t *OutputTracker) SetTermRows(rows int)          { t.mu.Lock(); t.resizeLocked(rows, t.termCols); t.mu.Unlock() }
func (t *OutputTracker) SetTermSize(rows, cols int)    { t.mu.Lock(); t.resizeLocked(rows, cols); t.mu.Unlock() }
func (t *OutputTracker) TermSize() (int, int)          { t.mu.Lock(); defer t.mu.Unlock(); return t.termRows, t.termCols }
func (t *OutputTracker) SetCursorRow(row int)          { t.mu.Lock(); t.curRow = clamp1(row, t.termRows); t.mu.Unlock() }
func (t *OutputTracker) CurRow() int                   { t.mu.Lock(); defer t.mu.Unlock(); return t.curRow }
func (t *OutputTracker) CurCol() int                   { t.mu.Lock(); defer t.mu.Unlock(); return t.curCol }
func (t *OutputTracker) AltScreen() bool               { t.mu.Lock(); defer t.mu.Unlock(); return t.altScreen }
func (t *OutputTracker) InSyncOutput() bool            { t.mu.Lock(); defer t.mu.Unlock(); return t.syncOutput }
func (t *OutputTracker) AgyMouseActive() bool          { t.mu.Lock(); defer t.mu.Unlock(); return t.agyMouse }
func (t *OutputTracker) Mouse1002Active() bool         { t.mu.Lock(); defer t.mu.Unlock(); return t.mouse1002 }
func (t *OutputTracker) Mouse1003Active() bool         { t.mu.Lock(); defer t.mu.Unlock(); return t.mouse1003 }
func (t *OutputTracker) SetMouseSuspended(v bool)      { t.mu.Lock(); t.suspended = v; t.mu.Unlock() }
func (t *OutputTracker) MouseSuspended() bool          { t.mu.Lock(); defer t.mu.Unlock(); return t.suspended }
func (t *OutputTracker) HudAnchor() (string, int, int) { t.mu.Lock(); defer t.mu.Unlock(); return t.hudSessionID, t.hudTopRow, t.hudLineCount }
func (t *OutputTracker) Process(chunk []byte) []byte   { out, _, _ := t.ProcessWithMeta(chunk); return out }
func (t *OutputTracker) physRow(r0 int) int            { p := t.topIdx + r0; if p >= t.termRows { p -= t.termRows }; return p }
func resizeFlatGrid(src []rune, srcRL []int, srcHW []bool, srcTop, oldR, oldC, newR, newC int) ([]rune, []int, []bool) { dst, dstRL, dstHW := make([]rune, newR*newC), make([]int, newR), make([]bool, newR); for r := range min(oldR, newR) { sp := (srcTop + r) % oldR; rl := min(srcRL[sp], newC); if rl <= 0 { continue }; dOff, sOff := r*newC, sp*oldC; copy(dst[dOff:dOff+rl], src[sOff:sOff+rl]); if dst[dOff] == 0 { dst[dOff] = ' ' }; dstRL[r], dstHW[r] = rl, srcHW[sp] }; return dst, dstRL, dstHW }
func (t *OutputTracker) resizeLocked(rows, cols int) {
	oldRows := t.termRows
	rows, cols = max(1, rows), max(0, cols); if cols == 0 { cols = defaultTermCols }
	t.cells, t.rowLen, t.rowHasWide = resizeFlatGrid(t.cells, t.rowLen, t.rowHasWide, t.topIdx, t.termRows, t.termCols, rows, cols); t.topIdx = 0; t.gridVer++
	if t.savedCells != nil { t.savedCells, t.savedRowLen, t.savedRowHasWide = resizeFlatGrid(t.savedCells, t.savedRowLen, t.savedRowHasWide, t.savedTopIdx, t.savedRows, t.savedCols, rows, cols); t.savedTopIdx, t.savedRows, t.savedCols = 0, rows, cols }
	t.termRows, t.termCols, t.curRow, t.savedRow, t.curCol, t.savedCol = rows, cols, clamp1(t.curRow, rows), clamp1(t.savedRow, rows), clamp1(t.curCol, cols), clamp1(t.savedCol, cols); if t.hudTopRow > rows { t.hudTopRow = rows }
	if t.scrollTop <= 1 && (t.scrollBot == 0 || t.scrollBot >= oldRows) { t.scrollTop, t.scrollBot = 1, rows } else { t.scrollTop, t.scrollBot = clamp1(t.scrollTop, rows), clamp1(t.scrollBot, rows); if t.scrollTop >= t.scrollBot { t.scrollTop, t.scrollBot = 1, rows } }
}
func (t *OutputTracker) clearRowPhys(p int) { t.rowLen[p], t.rowHasWide[p] = 0, false }
func (t *OutputTracker) clearAllLocked()    { clear(t.rowLen); clear(t.rowHasWide); t.topIdx = 0 }
func (t *OutputTracker) effectiveScrollRegionLocked() (int, int) {
	if t.scrollTop >= 1 && t.scrollBot > t.scrollTop && t.scrollBot <= t.termRows { return t.scrollTop, t.scrollBot }
	return 1, t.termRows
}
func (t *OutputTracker) scrollLocked(n int, down bool) { if n <= 0 || t.termRows <= 0 { return }; if n >= t.termRows { t.clearAllLocked(); return }; if down { t.topIdx = (t.topIdx - n + t.termRows) % t.termRows; for k := range n { t.clearRowPhys(t.physRow(k)) } } else { for k := range n { t.clearRowPhys(t.physRow(k)) }; t.topIdx = (t.topIdx + n) % t.termRows } }
func (t *OutputTracker) scrollRegionLocked(top1, bot1, n int, down bool) {
	if n <= 0 || t.termRows <= 0 { return }
	top1, bot1 = clamp1(top1, t.termRows), clamp1(bot1, t.termRows); if top1 > bot1 { return }
	if t.hudTopRow >= top1 && t.hudTopRow <= bot1 {
		if down { if t.hudTopRow+n <= bot1 { t.hudTopRow += n } else { t.hudTopRow = 0 } } else { if t.hudTopRow-n >= top1 { t.hudTopRow -= n } else { t.hudTopRow = 0 } }
	}
	if top1 == 1 && bot1 == t.termRows { t.scrollLocked(n, down); return }
	span := bot1 - top1 + 1; if n >= span { for r0 := top1 - 1; r0 < bot1; r0++ { t.clearRowPhys(t.physRow(r0)) }; return }
	maxC := t.termCols
	copyRow := func(dstR0, srcR0 int) {
		dp, sp := t.physRow(dstR0), t.physRow(srcR0); rl := t.rowLen[sp]
		if rl > 0 { copy(t.cells[dp*maxC:dp*maxC+rl], t.cells[sp*maxC:sp*maxC+rl]) }
		t.rowLen[dp], t.rowHasWide[dp] = rl, t.rowHasWide[sp]
	}
	if !down {
		for r0 := top1 - 1; r0 <= bot1-1-n; r0++ { copyRow(r0, r0+n) }
		for r0 := bot1 - n; r0 < bot1; r0++ { t.clearRowPhys(t.physRow(r0)) }
	} else {
		for r0 := bot1 - 1; r0 >= top1-1+n; r0-- { copyRow(r0, r0-n) }
		for r0 := top1 - 1; r0 < top1-1+n; r0++ { t.clearRowPhys(t.physRow(r0)) }
	}
}
func (t *OutputTracker) insertCharsLocked(r0, c0, n int) {
	if r0 < 0 || r0 >= t.termRows || c0 < 0 || c0 >= t.termCols || n <= 0 { return }
	p := t.physRow(r0); rl := t.rowLen[p]; if rl <= c0 { return }
	off := p * t.termCols
	if t.rowHasWide[p] && c0 > 0 && c0 < rl && t.cells[off+c0] == 0 { t.cells[off+c0-1], t.cells[off+c0] = ' ', ' ' }
	n = min(n, t.termCols-c0); newRL := min(t.termCols, rl+n)
	if c0+n < newRL { copy(t.cells[off+c0+n:off+newRL], t.cells[off+c0:off+newRL-n]) }
	if t.rowHasWide[p] && newRL == t.termCols && n > 0 {
		if r := t.cells[off+t.termCols-1]; r >= 0x80 && runeWidthFast(r) >= 2 { t.cells[off+t.termCols-1] = ' ' }
	}
	for c := c0; c < c0+n; c++ { t.cells[off+c] = ' ' }
	t.rowLen[p] = newRL
}
func (t *OutputTracker) deleteCharsLocked(r0, c0, n int) {
	if r0 < 0 || r0 >= t.termRows || c0 < 0 || c0 >= t.termCols || n <= 0 { return }
	p := t.physRow(r0); rl := t.rowLen[p]; if rl <= c0 { return }
	off := p * t.termCols
	if t.rowHasWide[p] {
		if c0 > 0 && t.cells[off+c0] == 0 { t.cells[off+c0-1], t.cells[off+c0] = ' ', ' ' }
		if c0+n < rl && t.cells[off+c0+n] == 0 { t.cells[off+c0+n] = ' ' }
	}
	if c0+n >= rl { t.rowLen[p] = c0; return }
	copy(t.cells[off+c0:off+rl-n], t.cells[off+c0+n:off+rl])
	t.rowLen[p] = rl - n
}
func (t *OutputTracker) eraseLineLocked(r0, s, e int) {
	if r0 < 0 || r0 >= t.termRows { return }; p := t.physRow(r0); rl := t.rowLen[p]; if rl == 0 { return }
	s, e = max(0, s), min(t.termCols-1, e); if s > e { return }; if s == 0 && e+1 >= rl { t.rowLen[p], t.rowHasWide[p] = 0, false; return }
	off := p * t.termCols; if t.rowHasWide[p] { if s > 0 && s < rl && t.cells[off+s] == 0 { t.cells[off+s-1] = ' ' }; if e+1 < rl && t.cells[off+e+1] == 0 { t.cells[off+e+1] = ' ' } }
	if e+1 >= rl { t.rowLen[p] = min(rl, s); return }; for c := s; c <= e; c++ { t.cells[off+c] = ' ' }
}
func (t *OutputTracker) rowSpanBoundsLocked(row1, c1, c2 int) (int, int, int, bool) {
	if row1 < 1 || row1 > t.termRows || t.termCols <= 0 { return 0, 0, 0, false }
	c1, c2 = clamp1(c1, t.termCols), clamp1(c2, t.termCols); if c1 > c2 { c1, c2 = c2, c1 }
	p := t.physRow(row1 - 1); rl := t.rowLen[p]; if rl == 0 { return 0, 0, 0, false }
	sc0, ec0 := c1-1, min(rl-1, c2-1); if sc0 >= rl || sc0 > ec0 { return 0, 0, 0, false }
	off := p * t.termCols; if sc0 > 0 && t.cells[off+sc0] == 0 { sc0-- }; return off, sc0, ec0, true
}
func (t *OutputTracker) ScreenRowString(row1 int) string { t.mu.Lock(); defer t.mu.Unlock(); off, sc0, ec0, ok := t.rowSpanBoundsLocked(row1, 1, t.termCols); if !ok { return "" }; var sb strings.Builder; sb.Grow(ec0 - sc0 + 1); for c := sc0; c <= ec0; c++ { if r := t.cells[off+c]; r != 0 { sb.WriteRune(r) } }; return strings.TrimRight(sb.String(), " ") }
func (t *OutputTracker) RowPlainSpan(row1, c1, c2 int) (int, string) { t.mu.Lock(); defer t.mu.Unlock(); off, sc0, ec0, ok := t.rowSpanBoundsLocked(row1, c1, c2); if !ok { return 0, "" }; var sb strings.Builder; sb.Grow(ec0 - sc0 + 1); for c := sc0; c <= ec0; c++ { if r := t.cells[off+c]; r != 0 { sb.WriteRune(r) } }; return sc0 + 1, sb.String() }
func (t *OutputTracker) appendRowPlainSpanCSI(dst []byte, row1, c1, c2 int, prefix, suffix string) []byte {
	t.mu.Lock(); defer t.mu.Unlock(); off, sc0, ec0, ok := t.rowSpanBoundsLocked(row1, c1, c2); if !ok { return dst }
	cells, hasAny := t.cells[off+sc0:off+ec0+1], false; for _, r := range cells { if r != 0 { hasAny = true; break } }; if !hasAny { return dst }
	dst = append(dst, "\x1b["...); dst = strconv.AppendInt(dst, int64(row1), 10); dst = append(dst, ';'); dst = strconv.AppendInt(dst, int64(sc0+1), 10); dst = append(dst, 'H'); dst = append(dst, prefix...)
	for _, r := range cells { if r == 0 { continue }; if r < 0x80 { dst = append(dst, byte(r)) } else { dst = utf8.AppendRune(dst, r) } }
	return append(dst, suffix...)
}
func (t *OutputTracker) ExtractRangeText(r1, c1, r2, c2 int) string {
	t.mu.Lock(); defer t.mu.Unlock(); if t.termRows <= 0 || t.termCols <= 0 { return "" }
	r1, r2 = clamp1(r1, t.termRows), clamp1(r2, t.termRows); c1, c2 = clamp1(c1, t.termCols), clamp1(c2, t.termCols)
	if r1 > r2 || (r1 == r2 && c1 > c2) { r1, c1, r2, c2 = r2, c2, r1, c1 }; var sb strings.Builder
	for r := r1; r <= r2; r++ {
		if r > r1 { sb.WriteByte('\n') }; sc, ec := 1, t.termCols; if r == r1 { sc = c1 }; if r == r2 { ec = c2 }
		off, sc0, ec0, ok := t.rowSpanBoundsLocked(r, sc, ec); if !ok { continue }
		for ec0 >= sc0 && (t.cells[off+ec0] == ' ' || t.cells[off+ec0] == 0) { ec0-- }
		for c := sc0; c <= ec0; c++ { if rn := t.cells[off+c]; rn != 0 { sb.WriteRune(rn) } }
	}
	return sb.String()
}
func isSelWordRune(r rune) bool { if r <= ' ' { return false }; switch r { case '(', ')', '[', ']', '{', '}', '<', '>', '"', '\'', '`', ',', ';', '|', '│', '─', '━', '┌', '┐', '└', '┘', '├', '┤', '┬', '┴', '┼': return false }; return true }
func (t *OutputTracker) WordAt(row1, col1 int) (int, int, string) {
	t.mu.Lock(); defer t.mu.Unlock(); if row1 < 1 || row1 > t.termRows || col1 < 1 || col1 > t.termCols { return 0, 0, "" }
	p := t.physRow(row1 - 1); rl := t.rowLen[p]; c0 := col1 - 1; if c0 >= rl { return 0, 0, "" }
	off := p * t.termCols; if c0 > 0 && t.cells[off+c0] == 0 { c0-- }; if !isSelWordRune(t.cells[off+c0]) { return 0, 0, "" }; sc, ec := c0, c0
	for sc > 0 { prev := sc - 1; if t.cells[off+prev] == 0 && prev > 0 { prev-- }; if !isSelWordRune(t.cells[off+prev]) { break }; sc = prev }
	if ec+1 < rl && t.cells[off+ec+1] == 0 { ec++ }
	for ec+1 < rl { nxt := ec + 1; if !isSelWordRune(t.cells[off+nxt]) { break }; ec = nxt; if ec+1 < rl && t.cells[off+ec+1] == 0 { ec++ } }
	var sb strings.Builder; sb.Grow(ec - sc + 1); for c := sc; c <= ec; c++ { if rn := t.cells[off+c]; rn != 0 { sb.WriteRune(rn) } }; return sc + 1, ec + 1, sb.String()
}

func isNonBMPSep(r rune) bool { return r > 0xFFFF || r == '?' || r == '\uFFFD' || r == 0xFE0F || r == 0xFE0E || r == 0x200D }
func buildPlainTarget(buf []byte, pl string) (plainTarget, []byte) {
	tr := strings.TrimSpace(pl); if len(tr) < 4 { return plainTarget{}, buf }
	tStart := len(buf); buf = append(buf, tr...); trimB := buf[tStart:]; nStart, rc, prefEnd, inSp := len(buf), 0, -1, false
	for i := 0; i < len(tr); { if c := tr[i]; c < 0x80 { if c == ' ' || c == '\t' || c == '\n' || c == '\r' { if !inSp { buf = append(buf, ' '); rc++; inSp = true; if rc == 18 { prefEnd = len(buf) - nStart } } } else { buf = append(buf, c); rc++; inSp = false; if rc == 18 { prefEnd = len(buf) - nStart } }; i++ } else { _, sz := utf8.DecodeRuneInString(tr[i:]); buf = append(buf, tr[i:i+sz]...); rc++; inSp = false; if rc == 18 { prefEnd = len(buf) - nStart }; i += sz } }
	if rc < 4 { return plainTarget{}, buf }; normB := buf[nStart:]; if prefEnd < 0 { prefEnd = len(normB) }
	minRun := 4; if rc < 8 { minRun = 2 }
	bestS, bestE, bestNonSp, bestTotal := 0, 0, 0, 0
	curS, curNonSp, curTotal, curInSp := -1, 0, 0, false
	flushRun := func(end int) {
		if curS >= 0 && curNonSp >= minRun && (curNonSp > bestNonSp || (curNonSp == bestNonSp && curTotal > bestTotal)) {
			bestS, bestE, bestNonSp, bestTotal = curS, end, curNonSp, curTotal
		}
		curS, curNonSp, curTotal, curInSp = -1, 0, 0, false
	}
	for i := 0; i < len(tr); {
		r, sz := utf8.DecodeRuneInString(tr[i:])
		if isNonBMPSep(r) { flushRun(i); i += sz; continue }
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if curS >= 0 && !curInSp { curTotal++; curInSp = true }
			i += sz; continue
		}
		if curS < 0 { curS = i }
		curNonSp++; curTotal++; curInSp = false
		i += sz
	}
	flushRun(len(tr))
	var bmpPref []byte
	if bestNonSp >= minRun {
		bStart, brc, bInSp := len(buf), 0, false
		for i := bestS; i < bestE && brc < 24; {
			r, sz := utf8.DecodeRuneInString(tr[i:]); i += sz
			if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
				if !bInSp && len(buf) > bStart { buf = append(buf, ' '); brc++; bInSp = true }
			} else {
				buf = utf8.AppendRune(buf, r); brc++; bInSp = false
			}
		}
		bmpPref = bytes.TrimSpace(buf[bStart:])
		if len(bmpPref) == 0 { bmpPref = nil }
	}
	pt := plainTarget{trim: trimB, norm: normB, pref: normB[:prefEnd], bmpPref: bmpPref, valid: true, hasPre: bytes.Contains(normB, markPresetB), hasDash: bytes.Contains(normB, markDashB), hasHsh: bytes.Contains(normB, markHashB), hasStar: bytes.Contains(normB, markStarB), has5h: bytes.Contains(normB, mark5hB), hasWeek: bytes.Contains(normB, markWeekB), hasCtx: bytes.Contains(normB, markCtxB)}
	if qi := bytes.Index(normB, markQuotaB); qi >= 0 { rest := normB[qi+len(markQuotaB):]; if sp := bytes.IndexByte(rest, ' '); sp > 0 { rest = rest[:sp] }; pt.qTok = normB[qi : qi+len(markQuotaB)+len(rest)] }
	return pt, buf
}
func (t *OutputTracker) rowBytesLocked(row1 int) ([]byte, []byte, int) {
	if row1 < 1 || row1 > t.termRows { return nil, nil, 0 }; p := t.physRow(row1 - 1); rl := t.rowLen[p]; if rl == 0 { return nil, nil, 0 }
	cells := t.cells[p*t.termCols : p*t.termCols+rl]; s, e := 0, rl
	for s < e && (cells[s] == ' ' || cells[s] == '\t' || cells[s] == 0) { s++ }; for e > s && (cells[e-1] == ' ' || cells[e-1] == '\t' || cells[e-1] == 0) { e-- }; if s >= e { return nil, nil, 0 }
	tb, nb, rc, inSp := t.tb[:0], t.nb[:0], 0, false
	for i := s; i < e; i++ { r := cells[i]; if r == 0 { continue }; if r < 0x80 { tb = append(tb, byte(r)); if r == ' ' || r == '\t' { if !inSp { nb = append(nb, ' '); rc++; inSp = true } } else { nb = append(nb, byte(r)); rc++; inSp = false } } else { tb = utf8.AppendRune(tb, r); nb = utf8.AppendRune(nb, r); rc++; inSp = false } }
	t.tb, t.nb = tb, nb; return tb, nb, rc
}
func matchRowTarget(trim, norm []byte, rc int, pt *plainTarget) bool { return pt.valid && rc >= 4 && (bytes.Contains(trim, pt.trim) || bytes.Contains(norm, pt.norm) || bytes.Contains(norm, pt.pref) || (len(pt.bmpPref) > 0 && bytes.Contains(norm, pt.bmpPref)) || (pt.hasPre && bytes.Contains(norm, markPresetB)) || (pt.hasDash && bytes.Contains(norm, markDashB)) || (pt.hasHsh && bytes.Contains(norm, markHashB)) || (len(pt.qTok) > 0 && bytes.Contains(norm, pt.qTok)) || (pt.hasStar && bytes.Contains(norm, markStarB) && (pt.hasPre == bytes.Contains(norm, markPresetB))) || (pt.has5h && bytes.Contains(norm, mark5hB)) || (pt.hasWeek && bytes.Contains(norm, markWeekB)) || (pt.hasCtx && bytes.Contains(norm, markCtxB))) }
func (t *OutputTracker) RowMatchesPlainLine(row1 int, plainLine string) bool { t.mu.Lock(); defer t.mu.Unlock(); var pt plainTarget; pt, t.pb = buildPlainTarget(t.pb[:0], plainLine); if !pt.valid { return false }; tr, nm, rc := t.rowBytesLocked(row1); return matchRowTarget(tr, nm, rc, &pt) }
func (t *OutputTracker) RowColOffset(row1 int, plainLine string) int {
	t.mu.Lock(); defer t.mu.Unlock(); if row1 < 1 || row1 > t.termRows { return 0 }; p := t.physRow(row1 - 1); rl := t.rowLen[p]; if rl == 0 { return 0 }
	tr := strings.TrimSpace(plainLine); if tr == "" { return 0 }; cells := t.cells[p*t.termCols : p*t.termCols+rl]
	findPat := func(pat []rune) int {
		if len(pat) == 0 { return -1 }
		for c := 0; c < rl; c++ {
			if cells[c] != pat[0] { continue }
			ok, k, j := true, c, 0
			for j < len(pat) && k < rl { if cells[k] == 0 { k++; continue }; if cells[k] != pat[j] { ok = false; break }; k++; j++ }
			if ok && j == len(pat) { return c }
		}
		return -1
	}
	var pat [6]rune; pn := 0
	for _, r := range tr {
		if r >= 0x80 && runeWidthFast(r) <= 0 { continue }
		if pn < len(pat) { pat[pn] = r; pn++ } else { break }
	}
	if c := findPat(pat[:pn]); c >= 0 { return c }
	col, skipCols, bpn, runFailed := 0, 0, 0, false
	for _, r := range tr {
		w := 0
		if r >= 0x20 && !(r >= 0x7f && r < 0xa0) {
			if r < 0x80 { w = 1 } else { w = runeWidthFast(r) }
		}
		if r <= 0xFFFF && r != '?' && r != '\uFFFD' && r != ' ' && r != '\t' && r != '\n' && r != '\r' && w > 0 {
			if !runFailed {
				if bpn == 0 { skipCols = col }
				if bpn < len(pat) {
					pat[bpn] = r; bpn++
					if bpn == len(pat) {
						if c := findPat(pat[:bpn]); c >= 0 { return max(0, c-skipCols) }
						runFailed = true
					}
				}
			}
		} else {
			if !runFailed && bpn >= 3 {
				if c := findPat(pat[:bpn]); c >= 0 { return max(0, c-skipCols) }
			}
			bpn, runFailed = 0, false
		}
		col += w
	}
	if !runFailed && bpn >= 3 {
		if c := findPat(pat[:bpn]); c >= 0 { return max(0, c-skipCols) }
	}
	return 0
}
func (t *OutputTracker) countMatchedTargetsLocked(topRow int, pts []plainTarget) int { m := 0; for k := range pts { if rn := topRow + k; rn >= 1 && rn <= t.termRows && pts[k].valid { if tr, nm, rc := t.rowBytesLocked(rn); matchRowTarget(tr, nm, rc, &pts[k]) { m++ } } }; return m }
func (t *OutputTracker) FindPlainLineTopRow(plainLines []string) int {
	if len(plainLines) == 0 { return 0 }; t.mu.Lock(); defer t.mu.Unlock(); var ptArr [8]plainTarget; pb, pts, nonEmpty := t.pb[:0], ptArr[:0], 0
	for _, pl := range plainLines { var pt plainTarget; pt, pb = buildPlainTarget(pb, pl); if pt.valid { nonEmpty++ }; pts = append(pts, pt) }; t.pb = pb; if nonEmpty == 0 { return 0 }
	bestS, bestM, bestSc := 0, 0, 0
	for r := t.termRows; r >= 1; r-- { if t.rowLen[t.physRow(r-1)] == 0 { continue }; tr, nm, rc := t.rowBytesLocked(r); if rc < 4 { continue }; for idx := len(pts) - 1; idx >= 0; idx-- { if !matchRowTarget(tr, nm, rc, &pts[idx]) { continue }; cand := r - idx; if cand < 1 { continue }; if len(pts) == 1 { return cand }; sc := t.countMatchedTargetsLocked(cand, pts); if sc >= nonEmpty { return cand }; if sc >= 2 && sc > bestSc { bestSc, bestM = sc, cand }; if bestS == 0 { bestS = cand } } }
	if bestM > 0 { return bestM }; return bestS
}
func (t *OutputTracker) matchDirectRowTopRow(row1 int, plainLines []string) int {
	n := len(plainLines); if n == 0 { return 0 }; t.mu.Lock(); defer t.mu.Unlock(); if row1 < 1 || row1 > t.termRows || t.rowLen[t.physRow(row1-1)] == 0 { return 0 }
	if n <= len(t.cachePL) && t.cacheVer == t.gridVer && t.cacheRow == row1 && t.cacheN == n { eq := true; for i := range n { if t.cachePL[i] != plainLines[i] { eq = false; break } }; if eq { return t.cacheTop } }
	tr, nm, rc := t.rowBytesLocked(row1); if rc < 4 { return 0 }; var ptArr [8]plainTarget; pb, pts := t.pb[:0], ptArr[:0]
	for _, pl := range plainLines { var pt plainTarget; pt, pb = buildPlainTarget(pb, pl); pts = append(pts, pt) }; t.pb = pb; bestTop, bestSc := 0, 0
	for idx := range pts { if !matchRowTarget(tr, nm, rc, &pts[idx]) { continue }; if cand := row1 - idx; cand >= 1 { if sc := t.countMatchedTargetsLocked(cand, pts); sc > bestSc { bestSc, bestTop = sc, cand } } }
	if n <= len(t.cachePL) { t.cacheVer, t.cacheRow, t.cacheN, t.cacheTop = t.gridVer, row1, n, bestTop; for i := range n { t.cachePL[i] = plainLines[i] } }; return bestTop
}

func scanASCIIRun(b []byte, i int) int {
	for n := len(b); i+8 <= n; i += 8 { w := binary.LittleEndian.Uint64(b[i : i+8]); if m := (w | (w - 0x2020202020202020) | (w + 0x0101010101010101)) & 0x8080808080808080; m != 0 { return i + bits.TrailingZeros64(m)>>3 } }
	for i < len(b) && uint8(b[i]-0x20) < 0x5f { i++ }; return i
}
func scanCSIParamRun(b []byte, i, lim int) int {
	for i+8 <= lim { w := binary.LittleEndian.Uint64(b[i : i+8]); if m := (w | (w - 0x3030303030303030) | (0x3b3b3b3b3b3b3b3b - w)) & 0x8080808080808080; m != 0 { return i + bits.TrailingZeros64(m)>>3 }; i += 8 }
	for i < lim && uint8(b[i]-0x30) <= 0x0b { i++ }; return i
}
func runeWidthFast(r rune) int {
	if (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3040 && r <= 0x33BF) || (r >= 0xAC00 && r <= 0xD7A3) { return 2 }
	if (r >= 0x2500 && r <= 0x25FC) || (r >= 0x2010 && r <= 0x2319) || (r >= 0x2800 && r <= 0x28FF) || r == 0x2726 { return 1 }
	return width.RuneWidth(r)
}
func (t *OutputTracker) ensureOutBuf(out, chunk []byte, copyFrom, upto, n int) []byte {
	if out == nil { if cap(t.outBuf) < n+32 { t.outBuf = make([]byte, 0, max(n+32, 16384)) }; out = t.outBuf[:0] }
	if upto > copyFrom { out = append(out, chunk[copyFrom:upto]...) }
	return out
}

// ProcessWithMeta parses terminal output, strips HUD markers, and tracks cell contents.
// Returned slice may alias chunk or an internal scratch buffer valid until the next Process call.
func (t *OutputTracker) ProcessWithMeta(chunk []byte) (cleaned []byte, sawEraseOrJump bool, inSync bool) {
	if len(chunk) == 0 { return nil, false, t.InSyncOutput() }; t.mu.Lock(); t.gridVer++
	var out []byte; var evBuf [4]hudMarkerEvent; evs, cb, copyFrom, n := evBuf[:0], t.OnHudMarker, 0, len(chunk)
	if t.state != stNormal { out = t.ensureOutBuf(nil, chunk, 0, 0, n) }
	maxC, p := t.termCols, t.physRow(t.curRow-1); row := t.cells[p*maxC : p*maxC+maxC]; rl, hasWide, c0, u8 := t.rowLen[p], t.rowHasWide[p], t.curCol-1, t.utf8Len
	for i := 0; i < n; {
		if t.state == stNormal {
		normal:
			for i < n {
				b := chunk[i]
				if uint8(b-0x20) < 0x5f {
					u8 = 0; end := scanASCIIRun(chunk, i+1)
					if c0 == maxC-1 { if hasWide && row[c0] == 0 && c0 > 0 { row[c0-1] = ' ' }; last := rune(chunk[end-1]); row[c0], rl, t.lastRune, i = last, maxC, last, end; continue }
					if c0 > rl { for g := rl; g < c0; g++ { row[g] = ' ' } }
					runLen, avail := end-i, maxC-1-c0; k := min(runLen, avail)
					if !hasWide {
						src, dst, j := chunk[i:i+k], row[c0:c0+k], 0
						if k > 0 { _, _ = src[k-1], dst[k-1] }
						for ; j+8 <= k; j += 8 { dst[j], dst[j+1], dst[j+2], dst[j+3], dst[j+4], dst[j+5], dst[j+6], dst[j+7] = rune(src[j]), rune(src[j+1]), rune(src[j+2]), rune(src[j+3]), rune(src[j+4]), rune(src[j+5]), rune(src[j+6]), rune(src[j+7]) }
						for ; j < k; j++ { dst[j] = rune(src[j]) }; c0 += k
					} else { for j := range k { if c0 < rl && row[c0] == 0 && c0 > 0 { row[c0-1] = ' ' }; row[c0] = rune(chunk[i+j]); if c0+1 < rl && row[c0+1] == 0 { row[c0+1] = ' ' }; c0++ } }
					if runLen > avail { if hasWide && maxC-1 < rl && row[maxC-1] == 0 && maxC > 1 { row[maxC-2] = ' ' }; row[maxC-1], rl, c0 = rune(chunk[end-1]), maxC, maxC-1 } else if c0 > rl { rl = c0 }
					t.lastRune, i = rune(chunk[end-1]), end; continue
				}
				if b == 0x1b {
					if i+1 < n {
						if nxt := chunk[i+1]; nxt == '[' {
							if i+3 < n && chunk[i+2] == '0' && chunk[i+3] == 'm' { u8 = 0; i += 4; continue }
							if i+3 < n && chunk[i+2] == '2' && chunk[i+3] == 'K' { u8, rl, hasWide, sawEraseOrJump = 0, 0, false, true; i += 4; continue }
							lim := min(n, i+maxTrackedCSILen); j := scanCSIParamRun(chunk, i+2, lim); if j < lim && chunk[j] == 'm' { u8 = 0; i = j + 1; continue }
							if j < lim && uint8(chunk[j]-0x40) > 0x3e { for j < lim && uint8(chunk[j]-0x40) > 0x3e && chunk[j] != 0x1b { j++ } }
							if j < lim && chunk[j] != 0x1b {
								u8 = 0
								if chunk[j] != 'm' {
									t.curCol, t.rowLen[p], t.rowHasWide[p], t.utf8Len = c0+1, rl, hasWide, 0
									inject, dropSeq := t.handleCSIBytesLocked(chunk[i+2:j], chunk[j], &sawEraseOrJump)
									if dropSeq {
										out = t.ensureOutBuf(out, chunk, copyFrom, i, n)
										if inject != "" { out = append(out, inject...) }
										copyFrom = j + 1
									} else if inject != "" {
										out = append(t.ensureOutBuf(out, chunk, copyFrom, j+1, n), inject...)
										copyFrom = j + 1
									}
									maxC, p = t.termCols, t.physRow(t.curRow-1); row = t.cells[p*maxC : p*maxC+maxC]; rl, hasWide, c0, u8 = t.rowLen[p], t.rowHasWide[p], t.curCol-1, t.utf8Len
								}
								i = j + 1; continue
							}
						} else if nxt == ']' && i+2 < n {
							if chunk[i+2] != '8' && chunk[i+2] != '7' { for j := i + 2; j < n; j++ { if chunk[j] == 0x07 { i = j + 1; continue normal }; if chunk[j] == 0x1b && j+1 < n && chunk[j+1] == '\\' { i = j + 2; continue normal } } } else { for j, lim := i+2, min(n, i+maxTrackedOSCLen); j < lim; j++ { if chunk[j] == 0x07 || (chunk[j] == 0x1b && j+1 < n && chunk[j+1] == '\\') { endPos := j + 1; if chunk[j] == 0x1b { endPos = j + 2 }; if ev, stripped := t.tryConsumeHudMarkerLocked(chunk[i+2 : j]); stripped { if cb != nil && ev.lineCount > 0 { evs = append(evs, ev) }; out = t.ensureOutBuf(out, chunk, copyFrom, i, n); copyFrom = endPos }; u8, i = 0, endPos; continue normal }; if chunk[j] == 0x1b { break } } }
						}
					}
					out = t.ensureOutBuf(out, chunk, copyFrom, i, n); copyFrom, u8 = n, 0; t.seqBuf = append(t.seqBuf[:0], b); t.state = stEsc; i++; break
				}
				if b == '\r' { u8, c0 = 0, 0; i++; continue }
				if b == '\n' { u8 = 0; t.curCol, t.rowLen[p], t.rowHasWide[p], t.utf8Len = c0+1, rl, hasWide, 0; t.lineFeedLocked(); p = t.physRow(t.curRow - 1); row = t.cells[p*maxC : p*maxC+maxC]; rl, hasWide = t.rowLen[p], t.rowHasWide[p]; i++; continue }
				if b >= 0xE1 && b <= 0xEF && b != 0xED && u8 == 0 && i+2 < n && (chunk[i+1]&0xC0) == 0x80 && (chunk[i+2]&0xC0) == 0x80 {
					for i+2 < n && chunk[i] >= 0xE1 && chunk[i] <= 0xEF && chunk[i] != 0xED && (chunk[i+1]&0xC0) == 0x80 && (chunk[i+2]&0xC0) == 0x80 {
						r := rune(chunk[i]&0x0F)<<12 | rune(chunk[i+1]&0x3F)<<6 | rune(chunk[i+2]&0x3F); w := runeWidthFast(r); if w <= 0 { i += 3; continue }
						t.lastRune = r; if c0 > rl { for g := rl; g < c0; g++ { row[g] = ' ' } }; if hasWide && c0 < rl && row[c0] == 0 && c0 > 0 { row[c0-1] = ' ' }; row[c0] = r
						if w >= 2 { hasWide = true; if c0+1 < maxC { if c0+2 < rl && row[c0+2] == 0 { row[c0+2] = ' ' }; row[c0+1] = 0; if c0+2 > rl { rl = c0 + 2 } } else if c0+1 > rl { rl = c0 + 1 }; c0 = min(maxC-1, c0+2) } else { if hasWide && c0+1 < rl && row[c0+1] == 0 { row[c0+1] = ' ' }; if c0+1 > rl { rl = c0 + 1 }; if c0+1 < maxC { c0++ } }
						i += 3
					}
					continue
				}
				if b >= 0x80 && u8 == 0 && utf8.FullRune(chunk[i:]) { r, sz := utf8.DecodeRune(chunk[i:]); if r != utf8.RuneError || sz > 1 { t.curCol, t.rowLen[p], t.rowHasWide[p], t.utf8Len = c0+1, rl, hasWide, 0; t.putRuneLocked(r); rl, hasWide, c0 = t.rowLen[p], t.rowHasWide[p], t.curCol-1 }; i += sz; continue }
				t.curCol, t.rowLen[p], t.rowHasWide[p], t.utf8Len = c0+1, rl, hasWide, u8; t.consumeNormalByteLocked(b); maxC, p = t.termCols, t.physRow(t.curRow-1); row = t.cells[p*maxC : p*maxC+maxC]; rl, hasWide, c0, u8 = t.rowLen[p], t.rowHasWide[p], t.curCol-1, t.utf8Len; i++
			}
			continue
		}
		b := chunk[i]; i++
		switch t.state {
		case stEsc: t.curCol, t.rowLen[p], t.rowHasWide[p], t.utf8Len = c0+1, rl, hasWide, u8; t.handleEscByteLocked(b, &out, &sawEraseOrJump); maxC, p = t.termCols, t.physRow(t.curRow-1); row = t.cells[p*maxC : p*maxC+maxC]; rl, hasWide, c0, u8 = t.rowLen[p], t.rowHasWide[p], t.curCol-1, t.utf8Len
		case stCharset: t.seqBuf = append(t.seqBuf, b); out = append(out, t.seqBuf...); t.seqBuf, t.state = t.seqBuf[:0], stNormal
		case stCSI:
			if b == 0x1b { out = append(out, t.seqBuf...); t.seqBuf, t.state = append(t.seqBuf[:0], b), stEsc; continue }
			t.seqBuf = append(t.seqBuf, b)
			if b >= 0x40 && b <= 0x7e {
				if b == 'm' {
					out = append(out, t.seqBuf...)
				} else {
					t.curCol, t.rowLen[p], t.rowHasWide[p], t.utf8Len = c0+1, rl, hasWide, u8
					inject, dropSeq := t.handleCSIBytesLocked(t.seqBuf[2:len(t.seqBuf)-1], b, &sawEraseOrJump)
					if !dropSeq { out = append(out, t.seqBuf...) }
					if inject != "" { out = append(out, inject...) }
					maxC, p = t.termCols, t.physRow(t.curRow-1); row = t.cells[p*maxC : p*maxC+maxC]; rl, hasWide, c0, u8 = t.rowLen[p], t.rowHasWide[p], t.curCol-1, t.utf8Len
				}
				t.seqBuf, t.state = t.seqBuf[:0], stNormal
			} else if len(t.seqBuf) >= maxTrackedCSILen {
				out = append(out, t.seqBuf...); t.seqBuf, t.state = t.seqBuf[:0], stNormal
			}
		case stOSC: if b == 0x07 { if ev, stripped := t.tryConsumeHudMarkerLocked(t.seqBuf[2:]); stripped { if cb != nil && ev.lineCount > 0 { evs = append(evs, ev) } } else { out = append(append(out, t.seqBuf...), b) }; t.seqBuf, t.state = t.seqBuf[:0], stNormal } else if b == 0x1b { t.state = stOSCEsc } else { t.seqBuf = append(t.seqBuf, b); if (!matchLead(t.seqBuf, osc8LeadB) && !matchLead(t.seqBuf, osc7777LeadB)) || len(t.seqBuf) >= maxTrackedOSCLen { out = append(out, t.seqBuf...); t.seqBuf, t.state = t.seqBuf[:0], stOSCPass } }
		case stOSCEsc: if b == '\\' { if ev, stripped := t.tryConsumeHudMarkerLocked(t.seqBuf[2:]); stripped { if cb != nil && ev.lineCount > 0 { evs = append(evs, ev) } } else { out = append(append(out, t.seqBuf...), 0x1b, '\\') }; t.seqBuf, t.state = t.seqBuf[:0], stNormal } else { out = append(out, t.seqBuf...); t.seqBuf, t.state = append(t.seqBuf[:0], 0x1b), stEsc; t.curCol, t.rowLen[p], t.rowHasWide[p], t.utf8Len = c0+1, rl, hasWide, u8; t.handleEscByteLocked(b, &out, &sawEraseOrJump); maxC, p = t.termCols, t.physRow(t.curRow-1); row = t.cells[p*maxC : p*maxC+maxC]; rl, hasWide, c0, u8 = t.rowLen[p], t.rowHasWide[p], t.curCol-1, t.utf8Len }
		case stOSCPass: out = append(out, b); if b == 0x07 { t.state = stNormal } else if b == 0x1b { t.state = stOSCPassEsc }; case stOSCPassEsc: out = append(out, b); if b == '\\' { t.state = stNormal } else if b != 0x1b { t.state = stOSCPass }; case stStr: out = append(out, b); if b == 0x1b { t.state = stStrEsc }; case stStrEsc: out = append(out, b); if b == '\\' { t.state = stNormal } else if b != 0x1b { t.state = stStr }
		}
		if t.state == stNormal { copyFrom = i }
	}
	t.curCol, t.rowLen[p], t.rowHasWide[p], t.utf8Len = c0+1, rl, hasWide, u8
	if out == nil { out = chunk } else { if t.state == stNormal && copyFrom < n { out = append(out, chunk[copyFrom:n]...) }; if cap(out) > frameMaxBytes*2 { t.outBuf = nil } else { t.outBuf = out } }
	inSync = t.syncOutput; t.mu.Unlock(); if cb != nil { for _, ev := range evs { cb(ev.sessionID, ev.topRow, ev.lineCount) } }; return out, sawEraseOrJump, inSync
}

func (t *OutputTracker) consumeNormalByteLocked(b byte) {
	if b < 0x20 || b == 0x7f { t.utf8Len = 0; switch b { case '\n', '\v', '\f': t.lineFeedLocked(); case '\r': t.curCol = 1; case '\b': if t.curCol > 1 { t.curCol-- }; case '\t': t.curCol = clamp1(((t.curCol-1)/8+1)*8+1, t.termCols) }; return }
	if b < 0x80 { t.utf8Len = 0; t.putRuneLocked(rune(b)); return }; if b&0xc0 != 0x80 { t.utf8Buf[0], t.utf8Len = b, 1 } else if t.utf8Len > 0 && t.utf8Len < 4 { t.utf8Buf[t.utf8Len] = b; t.utf8Len++ } else { t.utf8Len = 0; return }
	if utf8.FullRune(t.utf8Buf[:t.utf8Len]) { r, sz := utf8.DecodeRune(t.utf8Buf[:t.utf8Len]); t.utf8Len = 0; if r != utf8.RuneError || sz > 1 { t.putRuneLocked(r) } } else if t.utf8Len >= 4 { t.utf8Len = 0 }
}
func (t *OutputTracker) putRuneLocked(r rune) {
	if r < 0x20 || (r >= 0x7f && r < 0xa0) { return }; w := 1; if r >= 0x80 { if w = runeWidthFast(r); w <= 0 { return } }
	t.lastRune = r; p, c0, maxC := t.physRow(t.curRow-1), t.curCol-1, t.termCols; row, rl := t.cells[p*maxC:p*maxC+maxC], t.rowLen[p]
	if c0 > rl { for g := rl; g < c0; g++ { row[g] = ' ' } }; if t.rowHasWide[p] && c0 < rl && row[c0] == 0 && c0 > 0 { row[c0-1] = ' ' }; row[c0] = r
	if w >= 2 { t.rowHasWide[p] = true; if c0+1 < maxC { if c0+2 < rl && row[c0+2] == 0 { row[c0+2] = ' ' }; row[c0+1] = 0; if c0+2 > rl { t.rowLen[p] = c0 + 2 } } else if c0+1 > rl { t.rowLen[p] = c0 + 1 }; t.curCol = clamp1(t.curCol+2, maxC) } else { if t.rowHasWide[p] && c0+1 < rl && row[c0+1] == 0 { row[c0+1] = ' ' }; if c0+1 > rl { t.rowLen[p] = c0 + 1 }; t.curCol = clamp1(t.curCol+1, maxC) }
}
func (t *OutputTracker) lineFeedLocked() {
	top1, bot1 := t.effectiveScrollRegionLocked()
	if t.curRow == bot1 { t.scrollRegionLocked(top1, bot1, 1, false); return }
	if t.curRow < t.termRows { t.curRow++ }
}
func (t *OutputTracker) handleEscByteLocked(b byte, out *[]byte, saw *bool) {
	switch b {
	case '[': t.seqBuf = append(t.seqBuf, b); t.state = stCSI; return; case ']': t.seqBuf = append(t.seqBuf, b); t.state = stOSC; return; case 'P', '_', '^', 'X': t.seqBuf = append(t.seqBuf, b); *out = append(*out, t.seqBuf...); t.seqBuf, t.state = t.seqBuf[:0], stStr; return; case '(', ')', '*', '+', '-', '.', '/': t.seqBuf = append(t.seqBuf, b); t.state = stCharset; return; case 0x1b: *out = append(*out, t.seqBuf...); t.seqBuf, t.state = append(t.seqBuf[:0], 0x1b), stEsc; return
	case '7': t.savedRow, t.savedCol = t.curRow, t.curCol; case '8': t.curRow, t.curCol = clamp1(t.savedRow, t.termRows), clamp1(t.savedCol, t.termCols); case 'D': t.lineFeedLocked(); case 'E': t.curCol = 1; t.lineFeedLocked()
	case 'M':
		top1, bot1 := t.effectiveScrollRegionLocked()
		if t.curRow == top1 { t.scrollRegionLocked(top1, bot1, 1, true) } else if t.curRow > 1 { t.curRow-- }
	case 'c':
		*saw, t.curRow, t.curCol, t.savedRow, t.savedCol, t.scrollTop, t.scrollBot, t.savedScrollTop, t.savedScrollBot, t.altScreen, t.syncOutput, t.savedCells, t.savedRowLen, t.savedRowHasWide, t.lastRune, t.utf8Len, t.inSentinelLink, t.mouse1000, t.mouse1002, t.mouse1003, t.agyMouse, t.suspended = true, 1, 1, 1, 1, 1, t.termRows, 1, t.termRows, false, false, nil, nil, nil, 0, 0, false, false, false, false, false, false
		t.clearAllLocked()
		t.seqBuf = append(t.seqBuf, b); *out = append(append(*out, t.seqBuf...), SeqEnableClickMouse...); t.seqBuf, t.state = t.seqBuf[:0], stNormal; return
	}
	t.seqBuf = append(t.seqBuf, b); *out = append(*out, t.seqBuf...); t.seqBuf, t.state = t.seqBuf[:0], stNormal
}
func (t *OutputTracker) handleCSIBytesLocked(params []byte, final byte, saw *bool) (string, bool) {
	if len(params) == 1 && params[0] == '!' && final == 'p' {
		*saw = true; t.scrollTop, t.scrollBot, t.savedRow, t.savedCol = 1, t.termRows, 1, 1
		if !t.suspended { return SeqEnableClickMouse, false }
		return "", false
	}
	if len(params) > 0 && params[0] == '?' {
		if final != 'h' && final != 'l' { return "", false }
		en, wasMouse, wasAlt := final == 'h', t.agyMouse, t.altScreen
		reassertMouse, disable9001, sawAny, allIntercepted := false, false, false, true
		for i := 1; i <= len(params); {
			v, hasDig := 0, false; for i < len(params) && params[i] != ';' { if params[i] >= '0' && params[i] <= '9' { v, hasDig = v*10+int(params[i]-'0'), true } else { hasDig = false }; i++ }; i++
			if !hasDig { allIntercepted = false; continue }
			sawAny = true
			switch v {
			case 2026: t.syncOutput = en; allIntercepted = false
			case 9001: if en { disable9001 = true } else { allIntercepted = false }
			case 9, 1005, 1006, 1015: reassertMouse = true
			case 1000: t.mouse1000 = en; reassertMouse = true
			case 1002: t.mouse1002 = en; reassertMouse = true
			case 1003: t.mouse1003 = en; reassertMouse = true
			case 1049, 1047, 47:
				allIntercepted, *saw, reassertMouse = false, true, true
				if en {
					if !t.altScreen {
						if v == 1049 { t.savedRow, t.savedCol = t.curRow, t.curCol }
						t.savedScrollTop, t.savedScrollBot = t.scrollTop, t.scrollBot
						t.savedCells, t.savedRowLen, t.savedRowHasWide, t.savedTopIdx, t.savedRows, t.savedCols = append([]rune(nil), t.cells...), append([]int(nil), t.rowLen...), append([]bool(nil), t.rowHasWide...), t.topIdx, t.termRows, t.termCols
					}
					t.altScreen, t.curRow, t.curCol, t.scrollTop, t.scrollBot = true, 1, 1, 1, t.termRows; t.clearAllLocked()
				} else {
					t.altScreen = false
					if t.savedCells != nil { t.cells, t.rowLen, t.rowHasWide = resizeFlatGrid(t.savedCells, t.savedRowLen, t.savedRowHasWide, t.savedTopIdx, t.savedRows, t.savedCols, t.termRows, t.termCols); t.topIdx, t.savedCells, t.savedRowLen, t.savedRowHasWide = 0, nil, nil, nil }
					st, sb := clamp1(t.savedScrollTop, t.termRows), clamp1(t.savedScrollBot, t.termRows); if st < sb { t.scrollTop, t.scrollBot = st, sb } else { t.scrollTop, t.scrollBot = 1, t.termRows }
					if v == 1049 { t.curRow, t.curCol = clamp1(t.savedRow, t.termRows), clamp1(t.savedCol, t.termCols) }
				}
			default: allIntercepted = false
			}
		}
		t.agyMouse = t.mouse1000 || t.mouse1002 || t.mouse1003
		if wasAlt != t.altScreen || wasMouse != t.agyMouse { t.suspended = false; reassertMouse = true }
		dropSeq := sawAny && allIntercepted
		if disable9001 {
			if !t.suspended { return SeqDisableWin32Input + SeqEnableClickMouse, dropSeq }
			return SeqDisableWin32Input, dropSeq
		}
		if reassertMouse && !t.suspended { return SeqEnableClickMouse, dropSeq }
		return "", dropSeq
	}
	for _, c := range params { if (c < '0' || c > '9') && c != ';' { return "", false } }
	if final == 't' && len(params) >= 2 && params[0] == '8' && params[1] == ';' { return "", true }
	p1 := func(def int) int { return parseCSIParamB(params, def, true) }
	switch final {
	case 'A': *saw = true; t.curRow = clamp1(t.curRow-p1(1), t.termRows); case 'B': t.curRow = clamp1(t.curRow+p1(1), t.termRows); case 'C': t.curCol = clamp1(t.curCol+p1(1), t.termCols); case 'D': t.curCol = clamp1(t.curCol-p1(1), t.termCols); case 'E': t.curRow, t.curCol = clamp1(t.curRow+p1(1), t.termRows), 1; case 'F': t.curRow, t.curCol = clamp1(t.curRow-p1(1), t.termRows), 1; case 'G', '`': t.curCol = clamp1(p1(1), t.termCols); case 'd': t.curRow = clamp1(p1(1), t.termRows); case 'H', 'f': *saw = true; r, c := parseTwoCSIParamsB(params); t.curRow, t.curCol = clamp1(r, t.termRows), clamp1(c, t.termCols)
	case 'K': *saw = true; m, r0, c0 := parseCSIParamB(params, 0, false), t.curRow-1, t.curCol-1; if m == 0 { t.eraseLineLocked(r0, c0, t.termCols-1) } else if m == 1 { t.eraseLineLocked(r0, 0, c0) } else if m == 2 { t.eraseLineLocked(r0, 0, t.termCols-1) }
	case 'J': *saw = true; m, r0, c0 := parseCSIParamB(params, 0, false), t.curRow-1, t.curCol-1; if m == 0 { t.eraseLineLocked(r0, c0, t.termCols-1); for r := r0 + 1; r < t.termRows; r++ { t.clearRowPhys(t.physRow(r)) } } else if m == 1 { for r := range r0 { t.clearRowPhys(t.physRow(r)) }; t.eraseLineLocked(r0, 0, c0) } else if m == 2 || m == 3 { t.clearAllLocked() }
	case 'X': t.eraseLineLocked(t.curRow-1, t.curCol-1, t.curCol-1+p1(1)-1); case 'b': if t.lastRune != 0 { for range min(p1(1), t.termCols) { t.putRuneLocked(t.lastRune) } }
	case 'r':
		*saw = true; top, bot := 1, t.termRows
		if semi := bytes.IndexByte(params, ';'); semi >= 0 { top, bot = parseCSIParamB(params[:semi], 1, true), parseCSIParamB(params[semi+1:], t.termRows, true) } else if len(params) > 0 { top = parseCSIParamB(params, 1, true) }
		top, bot = clamp1(top, t.termRows), clamp1(bot, t.termRows); if top < bot { t.scrollTop, t.scrollBot = top, bot } else { t.scrollTop, t.scrollBot = 1, t.termRows }
		t.curRow, t.curCol = 1, 1
	case 'L': *saw = true; top1, bot1 := t.effectiveScrollRegionLocked(); if t.curRow >= top1 && t.curRow <= bot1 { t.scrollRegionLocked(t.curRow, bot1, p1(1), true) }
	case 'M': *saw = true; top1, bot1 := t.effectiveScrollRegionLocked(); if t.curRow >= top1 && t.curRow <= bot1 { t.scrollRegionLocked(t.curRow, bot1, p1(1), false) }
	case 'S': *saw = true; top1, bot1 := t.effectiveScrollRegionLocked(); t.scrollRegionLocked(top1, bot1, p1(1), false)
	case 'T': *saw = true; top1, bot1 := t.effectiveScrollRegionLocked(); t.scrollRegionLocked(top1, bot1, p1(1), true)
	case '@': *saw = true; t.insertCharsLocked(t.curRow-1, t.curCol-1, p1(1))
	case 'P': *saw = true; t.deleteCharsLocked(t.curRow-1, t.curCol-1, p1(1))
	case 'I': for range min(p1(1), t.termCols) { t.curCol = clamp1(((t.curCol-1)/8+1)*8+1, t.termCols) }
	case 'Z': for range min(p1(1), t.termCols) { if t.curCol <= 1 { t.curCol = 1; break }; t.curCol = max(1, ((t.curCol-2)/8)*8+1) }
	case 's': if len(params) == 0 { t.savedRow, t.savedCol = t.curRow, t.curCol }; case 'u': if len(params) == 0 { t.curRow, t.curCol = clamp1(t.savedRow, t.termRows), clamp1(t.savedCol, t.termCols) }
	}
	return "", false
}
func (t *OutputTracker) tryConsumeHudMarkerLocked(body []byte) (hudMarkerEvent, bool) {
	if bytes.HasPrefix(body, osc8PrefixB) {
		if bytes.Contains(body, sentinelHostB) {
			t.inSentinelLink = true; if idx := bytes.Index(body, sentinelPathB); idx >= 0 { rest := body[idx+len(sentinelPathB):]; if q := bytes.IndexAny(rest, "?#"); q >= 0 { rest = rest[:q] }; if l2 := bytes.LastIndexByte(rest, '/'); l2 > 0 { if l1 := bytes.LastIndexByte(rest[:l2], '/'); l1 > 0 { if li, ok1 := parseASCIIIntB(bytes.TrimSpace(rest[l1+1 : l2])); ok1 && li >= 0 { if tot, ok2 := parseASCIIIntB(bytes.TrimSpace(rest[l2+1:])); ok2 && tot > 0 { if sidB := rest[:l1]; string(sidB) != t.hudSessionID { t.hudSessionID = string(sidB) }; t.hudTopRow, t.hudLineCount = clamp1(t.curRow-li, t.termRows), tot; return hudMarkerEvent{t.hudSessionID, t.hudTopRow, tot}, true } } } } }; return hudMarkerEvent{}, true
		}
		if rest := body[2:]; len(rest) == 1 && rest[0] == ';' || bytes.IndexByte(rest, ';') == len(rest)-1 && len(rest) > 0 { if t.inSentinelLink { t.inSentinelLink = false; return hudMarkerEvent{}, true }; return hudMarkerEvent{}, false }; t.inSentinelLink = false; return hudMarkerEvent{}, false
	}
	if !bytes.HasPrefix(body, hud7777PrefB) { return hudMarkerEvent{}, false }; sid, cntB, ok := bytes.Cut(body[len(hud7777PrefB):], []byte{';'}); if !ok { return hudMarkerEvent{}, true }
	n, ok := parseASCIIIntB(bytes.TrimSpace(cntB)); if !ok || n <= 0 { return hudMarkerEvent{}, true }; if string(sid) != t.hudSessionID { t.hudSessionID = string(sid) }; t.hudTopRow, t.hudLineCount = t.curRow, n; return hudMarkerEvent{t.hudSessionID, t.curRow, n}, true
}
func matchLead(seq, lead []byte) bool { if len(seq) <= len(lead) { return bytes.HasPrefix(lead, seq) }; return bytes.HasPrefix(seq, lead) }
func parseCSIParamB(p []byte, def int, posOnly bool) int { if len(p) == 0 { return def }; v, has := 0, false; for i := 0; i < len(p) && p[i] != ';'; i++ { if p[i] < '0' || p[i] > '9' { return def }; v, has = v*10+int(p[i]-'0'), true }; if !has || (posOnly && v <= 0) { return def }; return v }
func parseTwoCSIParamsB(p []byte) (int, int) { if semi := bytes.IndexByte(p, ';'); semi >= 0 { return parseCSIParamB(p[:semi], 1, true), parseCSIParamB(p[semi+1:], 1, true) }; return parseCSIParamB(p, 1, true), 1 }
func clamp1(v, hi int) int { return min(max(1, hi), max(1, v)) }
