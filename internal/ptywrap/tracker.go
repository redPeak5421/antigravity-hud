package ptywrap

import (
	"bytes"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/redpeak5421/antigravity-hud/internal/width"
)

const (
	// SeqEnableClickMouse enables SGR Any-Event mouse tracking (?1003h) with SGR 1006
	// extended coordinates (?1006h), enabling >223-col clicks and zero-flicker hover
	// underlines while supervisor dynamically yields wheel gestures to native scrollback.
	SeqEnableClickMouse = "\x1b[?1003h\x1b[?1006h"

	// SeqDisableClickMouse clears ALL mouse reporting modes so terminals like Ghostty
	// set flags.mouse_event = .none and handle trackpad/wheel scrollback natively at 120Hz.
	SeqDisableClickMouse = "\x1b[?9l\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l"

	hudOSCLead       = "\x1b]7777;hud;"
	hudOSC8Lead      = "\x1b]8;"
	hudMarkerPrefix  = "7777;hud;"
	sentinelHostPath = "agyhud.invalid/"
	maxTrackedOSCLen = 1024
	maxTrackedCSILen = 256
	defaultTermCols  = 220
)

type trackerState uint8

const (
	stNormal trackerState = iota
	stEsc
	stCSI
	stOSC
	stOSCEsc
	stOSCPassthrough
	stOSCPassthroughEsc
	stStringSeq
	stStringSeqEsc
	stCharset
)

type hudMarkerEvent struct {
	sessionID string
	topRow    int
	lineCount int
}

// OutputTracker streams PTY output bytes from the child process (`agy`), maintains a
// 2D virtual terminal screen rune buffer alongside 1-based cursor position, alternate-screen
// state, and child mouse reporting modes, detects and strips both ultraviolet-proof sentinel
// OSC 8 anchors (`http://agyhud.invalid/<convID>/<lineIdx>/<totalLines>`) and legacy
// `\x1b]7777;hud;<sessionID>;<lineCount>\x07` markers across arbitrary chunk boundaries,
// and re-asserts SGR 1000+1006 click reporting whenever the child disables mouse modes.
type OutputTracker struct {
	mu sync.Mutex

	termRows       int
	termCols       int
	curRow         int
	curCol         int
	savedRow       int
	savedCol       int
	altScreen      bool
	syncOutput     bool
	mouse1000      bool
	mouse1002      bool
	mouse1003      bool
	agyMouseActive bool
	mouseSuspended bool
	inSentinelLink bool

	screen      [][]rune
	savedScreen [][]rune
	lastRune    rune

	utf8Buf [4]byte
	utf8Len int

	hudTopRow    int
	hudSessionID string
	hudLineCount int

	OnHudMarker func(sessionID string, topRow, lineCount int)

	state  trackerState
	seqBuf []byte
}

// NewOutputTracker creates an OutputTracker initialized for a terminal of termRows height
// and defaultTermCols (220) columns.
func NewOutputTracker(termRows int) *OutputTracker {
	if termRows < 1 {
		termRows = 24
	}
	return &OutputTracker{
		termRows: termRows,
		termCols: defaultTermCols,
		curRow:   1,
		curCol:   1,
		savedRow: 1,
		savedCol: 1,
		screen:   makeScreen(termRows, defaultTermCols),
		seqBuf:   make([]byte, 0, 64),
	}
}

// SetTermRows updates the tracked terminal row height while preserving column width.
func (t *OutputTracker) SetTermRows(rows int) {
	t.mu.Lock()
	t.resizeLocked(rows, t.termCols)
	t.mu.Unlock()
}

// SetTermSize updates the tracked terminal dimensions (rows x cols), resizing the
// 2D virtual screen buffer cleanly while preserving existing cell contents.
func (t *OutputTracker) SetTermSize(rows, cols int) {
	t.mu.Lock()
	t.resizeLocked(rows, cols)
	t.mu.Unlock()
}

func (t *OutputTracker) resizeLocked(rows, cols int) {
	if rows < 1 {
		rows = 1
	}
	if cols < 1 {
		cols = defaultTermCols
	}
	t.termRows = rows
	t.termCols = cols
	t.screen = resizeScreen(t.screen, rows, cols)
	if t.savedScreen != nil {
		t.savedScreen = resizeScreen(t.savedScreen, rows, cols)
	}
	t.curRow = clampRow(t.curRow, rows)
	t.savedRow = clampRow(t.savedRow, rows)
	t.curCol = clampCol(t.curCol, cols)
	t.savedCol = clampCol(t.savedCol, cols)
	if t.hudTopRow > rows {
		t.hudTopRow = rows
	}
}

// SetCursorRow sets the initial or updated 1-based cursor row (e.g. from DSR \x1b[6n).
func (t *OutputTracker) SetCursorRow(row int) {
	t.mu.Lock()
	t.curRow = clampRow(row, t.termRows)
	t.mu.Unlock()
}

// CurRow returns the current 1-based cursor row.
func (t *OutputTracker) CurRow() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.curRow
}

// CurCol returns the current 1-based cursor column.
func (t *OutputTracker) CurCol() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.curCol
}

// AltScreen reports whether the child process currently has alternate screen active.
func (t *OutputTracker) AltScreen() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.altScreen
}

// InSyncOutput reports whether the child process currently has DEC synchronized output
// mode (?2026h) open without a matching ?2026l yet.
func (t *OutputTracker) InSyncOutput() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.syncOutput
}

// AgyMouseActive reports whether the child process currently requested terminal mouse reporting
// (?1000h, ?1002h, or ?1003h).
func (t *OutputTracker) AgyMouseActive() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.agyMouseActive
}

// Mouse1003Active reports whether the child process currently requested any-event mouse motion (?1003h).
func (t *OutputTracker) Mouse1003Active() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.mouse1003
}

// SetMouseSuspended controls whether supervisor temporarily suspended mouse tracking
// so native terminal trackpad/wheel scrollback runs uninterrupted.
func (t *OutputTracker) SetMouseSuspended(v bool) {
	t.mu.Lock()
	t.mouseSuspended = v
	t.mu.Unlock()
}

// MouseSuspended reports whether mouse tracking is currently suspended for native scrollback.
func (t *OutputTracker) MouseSuspended() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.mouseSuspended
}

// RowMatchesPlainLine reports whether 1-based virtual screen row row1 currently matches plainLine.
func (t *OutputTracker) RowMatchesPlainLine(row1 int, plainLine string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if row1 < 1 || row1 > len(t.screen) {
		return false
	}
	return rowMatchesPlainLine(t.screenRowStringLocked(row1), plainLine)
}

// HudAnchor returns the latest tracked HUD anchor (sessionID, 1-based topRow, lineCount).
func (t *OutputTracker) HudAnchor() (sessionID string, topRow, lineCount int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.hudSessionID, t.hudTopRow, t.hudLineCount
}

// ScreenRowString returns the visible text currently rendered on 1-based terminal row row1,
// skipping wide-glyph continuation cells and trimming trailing spaces.
func (t *OutputTracker) ScreenRowString(row1 int) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.screenRowStringLocked(row1)
}

func (t *OutputTracker) screenRowStringLocked(row1 int) string {
	if row1 < 1 || row1 > len(t.screen) {
		return ""
	}
	row := t.screen[row1-1]
	var sb strings.Builder
	sb.Grow(len(row))
	for _, r := range row {
		if r == 0 {
			continue
		}
		sb.WriteRune(r)
	}
	return strings.TrimRight(sb.String(), " ")
}

// FindPlainLineTopRow scans the 2D virtual screen from the bottom-most row upward
// (preferring the live bottom HUD over stale scrollback) and returns the 1-based
// top row of plainLines (or 0 if no row matches).
func (t *OutputTracker) FindPlainLineTopRow(plainLines []string) int {
	if len(plainLines) == 0 {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	nonEmpty := 0
	for _, pl := range plainLines {
		if len([]rune(collapseSpaces(pl))) >= 4 {
			nonEmpty++
		}
	}
	if nonEmpty == 0 {
		return 0
	}

	bestSingleTop := 0
	bestMultiTop := 0
	bestMultiScore := 0

	for r := len(t.screen); r >= 1; r-- {
		sRow := t.screenRowStringLocked(r)
		if sRow == "" {
			continue
		}
		for idx := len(plainLines) - 1; idx >= 0; idx-- {
			if !rowMatchesPlainLine(sRow, plainLines[idx]) {
				continue
			}
			candTop := r - idx
			if candTop < 1 {
				continue
			}
			if len(plainLines) == 1 {
				return candTop
			}
			score := t.countMatchedPlainLinesLocked(candTop, plainLines)
			if score >= nonEmpty {
				return candTop
			}
			if score >= 2 && score > bestMultiScore {
				bestMultiScore = score
				bestMultiTop = candTop
			}
			if bestSingleTop == 0 {
				bestSingleTop = candTop
			}
		}
	}
	if bestMultiTop > 0 {
		return bestMultiTop
	}
	return bestSingleTop
}

// matchDirectRowTopRow checks whether 1-based screen row row1 directly matches any
// entry in plainLines and returns the implied 1-based topRow (row1 - idx), preferring
// alignments corroborated by neighboring lines when len(plainLines) > 1.
func (t *OutputTracker) matchDirectRowTopRow(row1 int, plainLines []string) int {
	if len(plainLines) == 0 {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if row1 < 1 || row1 > len(t.screen) {
		return 0
	}
	sRow := t.screenRowStringLocked(row1)
	if sRow == "" {
		return 0
	}
	bestTop := 0
	bestScore := 0
	for idx, pl := range plainLines {
		if !rowMatchesPlainLine(sRow, pl) {
			continue
		}
		candTop := row1 - idx
		if candTop < 1 {
			continue
		}
		score := t.countMatchedPlainLinesLocked(candTop, plainLines)
		if score > bestScore {
			bestScore = score
			bestTop = candTop
		}
	}
	return bestTop
}

func (t *OutputTracker) countMatchedPlainLinesLocked(topRow int, plainLines []string) int {
	matched := 0
	for k, pl := range plainLines {
		rowNum := topRow + k
		if rowNum < 1 || rowNum > len(t.screen) {
			continue
		}
		if rowMatchesPlainLine(t.screenRowStringLocked(rowNum), pl) {
			matched++
		}
	}
	return matched
}

// rowMatchesPlainLine reports whether a rendered virtual screen row matches a
// plain (ANSI-stripped) HUD line via full match, leading 18-rune prefix match,
// or distinctive HUD pill markers (`[◈ `, `[≡]`, `[#]`, `🔋 <token>`).
func rowMatchesPlainLine(screenRow, plainLine string) bool {
	pTrim := strings.TrimSpace(plainLine)
	pNorm := collapseSpaces(pTrim)
	pRunes := []rune(pNorm)
	if len(pRunes) < 4 {
		return false
	}
	sTrim := strings.TrimSpace(screenRow)
	sNorm := collapseSpaces(sTrim)
	if len([]rune(sNorm)) < 4 {
		return false
	}
	if strings.Contains(sTrim, pTrim) || strings.Contains(sNorm, pNorm) {
		return true
	}
	prefLen := 18
	if len(pRunes) < prefLen {
		prefLen = len(pRunes)
	}
	prefix := string(pRunes[:prefLen])
	if strings.Contains(sNorm, prefix) {
		return true
	}
	if strings.Contains(pNorm, "[◈ ") && strings.Contains(sNorm, "[◈ ") {
		return true
	}
	if strings.Contains(pNorm, "[≡]") && strings.Contains(sNorm, "[≡]") {
		return true
	}
	if strings.Contains(pNorm, "[#]") && strings.Contains(sNorm, "[#]") {
		return true
	}
	if qIdx := strings.Index(pNorm, "🔋 "); qIdx >= 0 {
		qRest := pNorm[qIdx+len("🔋 "):]
		if sp := strings.IndexByte(qRest, ' '); sp > 0 {
			qRest = qRest[:sp]
		}
		qToken := "🔋 " + qRest
		if strings.Contains(sNorm, qToken) {
			return true
		}
	}
	return false
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// Process consumes a raw byte chunk from the child PTY master and returns the cleaned
// output bytes to write to the real terminal stdout. All sentinel OSC 8 anchors
// (`http://agyhud.invalid/...` open + matching close) and legacy `\x1b]7777;hud;...\x07`
// markers are stripped cleanly even when split across 1-byte chunks.
func (t *OutputTracker) Process(chunk []byte) []byte {
	cleaned, _, _ := t.ProcessWithMeta(chunk)
	return cleaned
}

// ProcessWithMeta consumes a raw byte chunk from the child PTY master and returns the
// cleaned output bytes, whether the chunk contained any screen/line erase or vertical
// cursor jump (CSI J, CSI K, CSI A, CSI H/f, or ESC c), and whether DEC synchronized
// output mode (?2026h) remains open at the end of the chunk.
func (t *OutputTracker) ProcessWithMeta(chunk []byte) (cleaned []byte, sawEraseOrJump bool, inSync bool) {
	if len(chunk) == 0 {
		return nil, false, t.InSyncOutput()
	}

	t.mu.Lock()
	out := make([]byte, 0, len(chunk)+32)
	var events []hudMarkerEvent
	cb := t.OnHudMarker

	for i := 0; i < len(chunk); i++ {
		b := chunk[i]
		switch t.state {
		case stNormal:
			if b == 0x1b {
				t.utf8Len = 0
				t.seqBuf = append(t.seqBuf[:0], b)
				t.state = stEsc
				continue
			}
			out = append(out, b)
			t.consumeNormalByteLocked(b)

		case stEsc:
			t.handleEscByteLocked(b, &out, &sawEraseOrJump)

		case stCharset:
			t.seqBuf = append(t.seqBuf, b)
			out = append(out, t.seqBuf...)
			t.seqBuf = t.seqBuf[:0]
			t.state = stNormal

		case stCSI:
			if b == 0x1b {
				// Aborted CSI followed by a new ESC.
				out = append(out, t.seqBuf...)
				t.seqBuf = append(t.seqBuf[:0], b)
				t.state = stEsc
				continue
			}
			t.seqBuf = append(t.seqBuf, b)
			if b >= 0x40 && b <= 0x7e {
				out = append(out, t.seqBuf...)
				params := string(t.seqBuf[2 : len(t.seqBuf)-1])
				t.handleCSILocked(params, b, &out, &sawEraseOrJump)
				t.seqBuf = t.seqBuf[:0]
				t.state = stNormal
			} else if len(t.seqBuf) >= maxTrackedCSILen {
				out = append(out, t.seqBuf...)
				t.seqBuf = t.seqBuf[:0]
				t.state = stNormal
			}

		case stOSC:
			if b == 0x07 {
				if ev, stripped := t.tryConsumeHudMarkerLocked(t.seqBuf[2:]); stripped {
					if ev.lineCount > 0 {
						events = append(events, ev)
					}
				} else {
					out = append(out, t.seqBuf...)
					out = append(out, b)
				}
				t.seqBuf = t.seqBuf[:0]
				t.state = stNormal
				continue
			}
			if b == 0x1b {
				t.state = stOSCEsc
				continue
			}
			t.seqBuf = append(t.seqBuf, b)
			if !couldBeHudMarker(t.seqBuf) {
				out = append(out, t.seqBuf...)
				t.seqBuf = t.seqBuf[:0]
				t.state = stOSCPassthrough
			} else if len(t.seqBuf) >= maxTrackedOSCLen {
				out = append(out, t.seqBuf...)
				t.seqBuf = t.seqBuf[:0]
				t.state = stOSCPassthrough
			}

		case stOSCEsc:
			if b == '\\' {
				if ev, stripped := t.tryConsumeHudMarkerLocked(t.seqBuf[2:]); stripped {
					if ev.lineCount > 0 {
						events = append(events, ev)
					}
				} else {
					out = append(out, t.seqBuf...)
					out = append(out, 0x1b, '\\')
				}
				t.seqBuf = t.seqBuf[:0]
				t.state = stNormal
				continue
			}
			// Not ST: flush buffered OSC bytes and treat the prior 0x1b + b as a fresh ESC sequence.
			out = append(out, t.seqBuf...)
			t.seqBuf = append(t.seqBuf[:0], 0x1b)
			t.state = stEsc
			t.handleEscByteLocked(b, &out, &sawEraseOrJump)

		case stOSCPassthrough:
			out = append(out, b)
			if b == 0x07 {
				t.state = stNormal
			} else if b == 0x1b {
				t.state = stOSCPassthroughEsc
			}

		case stOSCPassthroughEsc:
			out = append(out, b)
			if b == '\\' {
				t.state = stNormal
			} else if b != 0x1b {
				t.state = stOSCPassthrough
			}

		case stStringSeq:
			out = append(out, b)
			if b == 0x1b {
				t.state = stStringSeqEsc
			}

		case stStringSeqEsc:
			out = append(out, b)
			if b == '\\' {
				t.state = stNormal
			} else if b != 0x1b {
				t.state = stStringSeq
			}
		}
	}

	inSync = t.syncOutput
	t.mu.Unlock()

	if cb != nil {
		for _, ev := range events {
			cb(ev.sessionID, ev.topRow, ev.lineCount)
		}
	}

	return out, sawEraseOrJump, inSync
}

func (t *OutputTracker) consumeNormalByteLocked(b byte) {
	if b < 0x20 || b == 0x7f {
		t.utf8Len = 0
		switch b {
		case '\n', '\v', '\f':
			t.lineFeedLocked()
		case '\r':
			t.curCol = 1
		case '\b':
			if t.curCol > 1 {
				t.curCol--
			}
		case '\t':
			t.curCol = clampCol(((t.curCol-1)/8+1)*8+1, t.termCols)
		}
		return
	}
	if b < 0x80 {
		t.utf8Len = 0
		t.putRuneLocked(rune(b))
		return
	}
	// Multi-byte UTF-8 streaming decode across arbitrary chunk splits.
	if (b & 0xc0) != 0x80 {
		t.utf8Buf[0] = b
		t.utf8Len = 1
	} else if t.utf8Len > 0 && t.utf8Len < len(t.utf8Buf) {
		t.utf8Buf[t.utf8Len] = b
		t.utf8Len++
	} else {
		t.utf8Len = 0
		return
	}
	if utf8.FullRune(t.utf8Buf[:t.utf8Len]) {
		r, size := utf8.DecodeRune(t.utf8Buf[:t.utf8Len])
		t.utf8Len = 0
		if r != utf8.RuneError || size > 1 {
			t.putRuneLocked(r)
		}
	} else if t.utf8Len >= len(t.utf8Buf) {
		t.utf8Len = 0
	}
}

func (t *OutputTracker) putRuneLocked(r rune) {
	if r < 0x20 || (r >= 0x7f && r < 0xa0) {
		return
	}
	w := 1
	if r >= 0x80 {
		w = width.RuneWidth(r)
		if w <= 0 {
			return
		}
	}
	t.lastRune = r
	row0 := clampRow(t.curRow, t.termRows) - 1
	col0 := clampCol(t.curCol, t.termCols) - 1
	if row0 < 0 || row0 >= len(t.screen) {
		return
	}
	row := t.screen[row0]
	if col0 < 0 || col0 >= len(row) {
		return
	}
	if row[col0] == 0 && col0 > 0 {
		row[col0-1] = ' '
	}
	row[col0] = r
	if w >= 2 {
		if col0+1 < len(row) {
			if col0+2 < len(row) && row[col0+2] == 0 {
				row[col0+2] = ' '
			}
			row[col0+1] = 0
		}
		t.curCol = clampCol(t.curCol+2, t.termCols)
	} else {
		if col0+1 < len(row) && row[col0+1] == 0 {
			row[col0+1] = ' '
		}
		t.curCol = clampCol(t.curCol+1, t.termCols)
	}
}

func (t *OutputTracker) handleEscByteLocked(b byte, out *[]byte, sawEraseOrJump *bool) {
	switch b {
	case '[':
		t.seqBuf = append(t.seqBuf, b)
		t.state = stCSI
	case ']':
		t.seqBuf = append(t.seqBuf, b)
		t.state = stOSC
	case 'P', '_', '^', 'X':
		t.seqBuf = append(t.seqBuf, b)
		*out = append(*out, t.seqBuf...)
		t.seqBuf = t.seqBuf[:0]
		t.state = stStringSeq
	case '(', ')', '*', '+', '-', '.', '/':
		t.seqBuf = append(t.seqBuf, b)
		t.state = stCharset
	case '7': // DECSC: save cursor
		t.savedRow = t.curRow
		t.savedCol = t.curCol
		t.seqBuf = append(t.seqBuf, b)
		*out = append(*out, t.seqBuf...)
		t.seqBuf = t.seqBuf[:0]
		t.state = stNormal
	case '8': // DECRC: restore cursor
		t.curRow = clampRow(t.savedRow, t.termRows)
		t.curCol = clampCol(t.savedCol, t.termCols)
		t.seqBuf = append(t.seqBuf, b)
		*out = append(*out, t.seqBuf...)
		t.seqBuf = t.seqBuf[:0]
		t.state = stNormal
	case 'D': // IND
		t.lineFeedLocked()
		t.seqBuf = append(t.seqBuf, b)
		*out = append(*out, t.seqBuf...)
		t.seqBuf = t.seqBuf[:0]
		t.state = stNormal
	case 'E': // NEL
		t.curCol = 1
		t.lineFeedLocked()
		t.seqBuf = append(t.seqBuf, b)
		*out = append(*out, t.seqBuf...)
		t.seqBuf = t.seqBuf[:0]
		t.state = stNormal
	case 'M': // RI: reverse index
		if t.curRow > 1 {
			t.curRow--
		} else {
			t.scrollDownScreenLocked(1)
		}
		t.seqBuf = append(t.seqBuf, b)
		*out = append(*out, t.seqBuf...)
		t.seqBuf = t.seqBuf[:0]
		t.state = stNormal
	case 'c': // RIS: full terminal reset
		*sawEraseOrJump = true
		t.curRow = 1
		t.curCol = 1
		t.savedRow = 1
		t.savedCol = 1
		t.altScreen = false
		t.syncOutput = false
		t.savedScreen = nil
		clearScreen(t.screen)
		t.lastRune = 0
		t.utf8Len = 0
		t.inSentinelLink = false
		t.mouse1000 = false
		t.mouse1002 = false
		t.mouse1003 = false
		t.agyMouseActive = false
		t.mouseSuspended = false
		t.seqBuf = append(t.seqBuf, b)
		*out = append(*out, t.seqBuf...)
		t.seqBuf = t.seqBuf[:0]
		t.state = stNormal
	case 0x1b:
		// Repeated ESC: emit the earlier one and stay in stEsc.
		*out = append(*out, t.seqBuf...)
		t.seqBuf = append(t.seqBuf[:0], 0x1b)
		t.state = stEsc
	default:
		t.seqBuf = append(t.seqBuf, b)
		*out = append(*out, t.seqBuf...)
		t.seqBuf = t.seqBuf[:0]
		t.state = stNormal
	}
}

func (t *OutputTracker) lineFeedLocked() {
	if t.curRow < t.termRows {
		t.curRow++
	} else {
		t.scrollUpScreenLocked(1)
		if !t.altScreen && t.hudTopRow > 1 {
			t.hudTopRow--
		}
	}
}

func (t *OutputTracker) handleCSILocked(params string, final byte, out *[]byte, sawEraseOrJump *bool) {
	if strings.HasPrefix(params, "?") {
		if final != 'h' && final != 'l' {
			return
		}
		enabled := final == 'h'
		wasAgyMouseActive := t.agyMouseActive
		wasAltScreen := t.altScreen
		needReassert := false
		for _, part := range strings.Split(params[1:], ";") {
			mode, err := strconv.Atoi(part)
			if err != nil {
				continue
			}
			switch mode {
			case 2026:
				t.syncOutput = enabled
			case 1049:
				if enabled {
					if !t.altScreen {
						t.savedRow = t.curRow
						t.savedCol = t.curCol
						t.savedScreen = cloneScreen(t.screen)
					}
					t.altScreen = true
					clearScreen(t.screen)
					t.curRow = 1
					t.curCol = 1
				} else {
					t.altScreen = false
					if t.savedScreen != nil {
						t.screen = resizeScreen(t.savedScreen, t.termRows, t.termCols)
						t.savedScreen = nil
					}
					t.curRow = clampRow(t.savedRow, t.termRows)
					t.curCol = clampCol(t.savedCol, t.termCols)
				}
			case 1047, 47:
				if enabled {
					if !t.altScreen {
						t.savedScreen = cloneScreen(t.screen)
					}
					t.altScreen = true
					clearScreen(t.screen)
					t.curRow = 1
					t.curCol = 1
				} else {
					t.altScreen = false
					if t.savedScreen != nil {
						t.screen = resizeScreen(t.savedScreen, t.termRows, t.termCols)
						t.savedScreen = nil
					}
				}
			case 9:
				if !enabled {
					needReassert = true
				}
			case 1000:
				t.mouse1000 = enabled
				if !enabled {
					needReassert = true
				}
			case 1002:
				t.mouse1002 = enabled
			case 1003:
				t.mouse1003 = enabled
			case 1006:
				if !enabled {
					needReassert = true
				}
			}
		}
		t.agyMouseActive = t.mouse1000 || t.mouse1002 || t.mouse1003
		exitedAltScreen := wasAltScreen && !t.altScreen
		deactivatedAgyMouse := wasAgyMouseActive && !t.agyMouseActive
		if exitedAltScreen || deactivatedAgyMouse {
			t.mouseSuspended = false
			if !t.agyMouseActive {
				*out = append(*out, SeqEnableClickMouse...)
			}
		} else if !t.agyMouseActive && needReassert && !t.mouseSuspended {
			*out = append(*out, SeqEnableClickMouse...)
		}
		return
	}

	// Ignore non-standard private CSI prefixes (e.g. '>', '<', '=').
	if len(params) > 0 && (params[0] < '0' || params[0] > '9') && params[0] != ';' {
		return
	}

	switch final {
	case 'A': // CUU
		*sawEraseOrJump = true
		n := parseFirstCSIParam(params, 1)
		t.curRow = clampRow(t.curRow-n, t.termRows)
	case 'B': // CUD
		n := parseFirstCSIParam(params, 1)
		t.curRow = clampRow(t.curRow+n, t.termRows)
	case 'C': // CUF
		n := parseFirstCSIParam(params, 1)
		t.curCol = clampCol(t.curCol+n, t.termCols)
	case 'D': // CUB
		n := parseFirstCSIParam(params, 1)
		t.curCol = clampCol(t.curCol-n, t.termCols)
	case 'E': // CNL
		n := parseFirstCSIParam(params, 1)
		t.curRow = clampRow(t.curRow+n, t.termRows)
		t.curCol = 1
	case 'F': // CPL
		n := parseFirstCSIParam(params, 1)
		t.curRow = clampRow(t.curRow-n, t.termRows)
		t.curCol = 1
	case 'G', '`': // CHA / HPA
		col := parseFirstCSIParam(params, 1)
		t.curCol = clampCol(col, t.termCols)
	case 'H', 'f': // CUP / HVP
		*sawEraseOrJump = true
		row, col := parseTwoCSIParams(params, 1, 1)
		t.curRow = clampRow(row, t.termRows)
		t.curCol = clampCol(col, t.termCols)
	case 'd': // VPA
		row := parseFirstCSIParam(params, 1)
		t.curRow = clampRow(row, t.termRows)
	case 'K': // EL (Erase in Line)
		*sawEraseOrJump = true
		mode := parseFirstCSIParamNonNeg(params, 0)
		row0 := clampRow(t.curRow, t.termRows) - 1
		col0 := clampCol(t.curCol, t.termCols) - 1
		switch mode {
		case 0:
			t.eraseLineRangeLocked(row0, col0, t.termCols-1)
		case 1:
			t.eraseLineRangeLocked(row0, 0, col0)
		case 2:
			t.eraseLineRangeLocked(row0, 0, t.termCols-1)
		}
	case 'J': // ED (Erase in Display)
		*sawEraseOrJump = true
		mode := parseFirstCSIParamNonNeg(params, 0)
		row0 := clampRow(t.curRow, t.termRows) - 1
		col0 := clampCol(t.curCol, t.termCols) - 1
		switch mode {
		case 0:
			t.eraseLineRangeLocked(row0, col0, t.termCols-1)
			for r := row0 + 1; r < len(t.screen); r++ {
				clearRow(t.screen[r])
			}
		case 1:
			for r := 0; r < row0 && r < len(t.screen); r++ {
				clearRow(t.screen[r])
			}
			t.eraseLineRangeLocked(row0, 0, col0)
		case 2, 3:
			clearScreen(t.screen)
		}
	case 'X': // ECH (Erase Character)
		n := parseFirstCSIParam(params, 1)
		row0 := clampRow(t.curRow, t.termRows) - 1
		col0 := clampCol(t.curCol, t.termCols) - 1
		t.eraseLineRangeLocked(row0, col0, col0+n-1)
	case 'b': // REP (Repeat preceding graphic character)
		if t.lastRune != 0 {
			n := parseFirstCSIParam(params, 1)
			if n > t.termCols {
				n = t.termCols
			}
			for k := 0; k < n; k++ {
				t.putRuneLocked(t.lastRune)
			}
		}
	case 'S': // SU (scroll up)
		n := parseFirstCSIParam(params, 1)
		t.scrollUpScreenLocked(n)
		if !t.altScreen && t.hudTopRow > 1 {
			t.hudTopRow -= n
			if t.hudTopRow < 1 {
				t.hudTopRow = 1
			}
		}
	case 'T': // SD (scroll down)
		n := parseFirstCSIParam(params, 1)
		t.scrollDownScreenLocked(n)
		if !t.altScreen && t.hudTopRow > 0 {
			t.hudTopRow += n
			if t.hudTopRow > t.termRows {
				t.hudTopRow = t.termRows
			}
		}
	case 's': // SCOSC (only with no params so it doesn't collide with DECSLRM)
		if params == "" {
			t.savedRow = t.curRow
			t.savedCol = t.curCol
		}
	case 'u': // SCORC
		if params == "" {
			t.curRow = clampRow(t.savedRow, t.termRows)
			t.curCol = clampCol(t.savedCol, t.termCols)
		}
	}
}

func (t *OutputTracker) tryConsumeHudMarkerLocked(body []byte) (hudMarkerEvent, bool) {
	// Layer 1A: Sentinel OSC 8 anchor (survives charmbracelet/ultraviolet ScreenBuffer Cell.Link).
	if bytes.HasPrefix(body, []byte("8;")) {
		bodyStr := string(body)
		if strings.Contains(bodyStr, "agyhud.invalid") {
			t.inSentinelLink = true
			if idx := strings.Index(bodyStr, sentinelHostPath); idx >= 0 {
				rest := bodyStr[idx+len(sentinelHostPath):]
				if ev, ok := parseSentinelAnchorPath(rest, t.curRow, t.termRows); ok {
					t.hudTopRow = ev.topRow
					t.hudSessionID = ev.sessionID
					t.hudLineCount = ev.lineCount
					return ev, true
				}
			}
			return hudMarkerEvent{}, true
		}
		if isOSC8Close(bodyStr) {
			if t.inSentinelLink {
				t.inSentinelLink = false
				return hudMarkerEvent{}, true
			}
			return hudMarkerEvent{}, false
		}
		// Any non-sentinel OSC 8 open ends sentinel state and passes through untouched.
		t.inSentinelLink = false
		return hudMarkerEvent{}, false
	}

	// Layer 1B: Legacy `7777;hud;<sessionID>;<lineCount>` anchor (backward compatibility).
	if !bytes.HasPrefix(body, []byte(hudMarkerPrefix)) {
		return hudMarkerEvent{}, false
	}
	rest := string(body[len(hudMarkerPrefix):])
	sessionID, countStr, ok := strings.Cut(rest, ";")
	if !ok {
		return hudMarkerEvent{}, true
	}
	n, err := strconv.Atoi(strings.TrimSpace(countStr))
	if err != nil || n <= 0 {
		return hudMarkerEvent{}, true
	}
	t.hudTopRow = t.curRow
	t.hudSessionID = sessionID
	t.hudLineCount = n
	return hudMarkerEvent{
		sessionID: sessionID,
		topRow:    t.curRow,
		lineCount: n,
	}, true
}

func parseSentinelAnchorPath(rest string, curRow, termRows int) (hudMarkerEvent, bool) {
	if cut := strings.IndexAny(rest, "?#"); cut >= 0 {
		rest = rest[:cut]
	}
	parts := strings.Split(rest, "/")
	if len(parts) < 3 {
		return hudMarkerEvent{}, false
	}
	totalLines, err2 := strconv.Atoi(strings.TrimSpace(parts[len(parts)-1]))
	lineIdx, err1 := strconv.Atoi(strings.TrimSpace(parts[len(parts)-2]))
	if err1 != nil || err2 != nil || lineIdx < 0 || totalLines <= 0 {
		return hudMarkerEvent{}, false
	}
	convID := strings.Join(parts[:len(parts)-2], "/")
	topRow := clampRow(curRow-lineIdx, termRows)
	return hudMarkerEvent{
		sessionID: convID,
		topRow:    topRow,
		lineCount: totalLines,
	}, true
}

func isOSC8Close(body string) bool {
	if body == "8;;" {
		return true
	}
	if !strings.HasPrefix(body, "8;") {
		return false
	}
	rest := body[2:]
	semi := strings.IndexByte(rest, ';')
	return semi >= 0 && rest[semi+1:] == ""
}

func couldBeHudMarker(seq []byte) bool {
	return matchesLeadPrefix(seq, hudOSC8Lead) || matchesLeadPrefix(seq, hudOSCLead)
}

func matchesLeadPrefix(seq []byte, lead string) bool {
	if len(seq) <= len(lead) {
		return bytes.HasPrefix([]byte(lead), seq)
	}
	return bytes.HasPrefix(seq, []byte(lead))
}

func (t *OutputTracker) scrollUpScreenLocked(n int) {
	if n <= 0 || len(t.screen) == 0 {
		return
	}
	rows := len(t.screen)
	if n >= rows {
		clearScreen(t.screen)
		return
	}
	shifted := make([][]rune, n)
	copy(shifted, t.screen[:n])
	copy(t.screen, t.screen[n:])
	for i := 0; i < n; i++ {
		clearRow(shifted[i])
		t.screen[rows-n+i] = shifted[i]
	}
}

func (t *OutputTracker) scrollDownScreenLocked(n int) {
	if n <= 0 || len(t.screen) == 0 {
		return
	}
	rows := len(t.screen)
	if n >= rows {
		clearScreen(t.screen)
		return
	}
	shifted := make([][]rune, n)
	copy(shifted, t.screen[rows-n:])
	copy(t.screen[n:], t.screen[:rows-n])
	for i := 0; i < n; i++ {
		clearRow(shifted[i])
		t.screen[i] = shifted[i]
	}
}

func (t *OutputTracker) eraseLineRangeLocked(row0, startCol, endCol int) {
	if row0 < 0 || row0 >= len(t.screen) {
		return
	}
	row := t.screen[row0]
	if len(row) == 0 {
		return
	}
	if startCol < 0 {
		startCol = 0
	}
	if endCol >= len(row) {
		endCol = len(row) - 1
	}
	if startCol > endCol {
		return
	}
	if startCol > 0 && row[startCol] == 0 {
		row[startCol-1] = ' '
	}
	if endCol+1 < len(row) && row[endCol+1] == 0 {
		row[endCol+1] = ' '
	}
	for c := startCol; c <= endCol; c++ {
		row[c] = ' '
	}
}

func makeScreen(rows, cols int) [][]rune {
	if rows < 1 {
		rows = 1
	}
	if cols < 1 {
		cols = defaultTermCols
	}
	scr := make([][]rune, rows)
	for r := 0; r < rows; r++ {
		row := make([]rune, cols)
		clearRow(row)
		scr[r] = row
	}
	return scr
}

func cloneScreen(src [][]rune) [][]rune {
	if len(src) == 0 {
		return nil
	}
	dst := make([][]rune, len(src))
	for r := range src {
		row := make([]rune, len(src[r]))
		copy(row, src[r])
		dst[r] = row
	}
	return dst
}

func resizeScreen(src [][]rune, rows, cols int) [][]rune {
	dst := makeScreen(rows, cols)
	copyRows := len(src)
	if copyRows > rows {
		copyRows = rows
	}
	for r := 0; r < copyRows; r++ {
		copyCols := len(src[r])
		if copyCols > cols {
			copyCols = cols
		}
		copy(dst[r][:copyCols], src[r][:copyCols])
		// Avoid leaving an orphaned wide-char continuation cell at col 0 or cut wide glyph at right edge.
		if copyCols > 0 && dst[r][0] == 0 {
			dst[r][0] = ' '
		}
	}
	return dst
}

func clearScreen(scr [][]rune) {
	for r := range scr {
		clearRow(scr[r])
	}
}

func clearRow(row []rune) {
	for c := range row {
		row[c] = ' '
	}
}

func parseFirstCSIParam(params string, def int) int {
	if params == "" {
		return def
	}
	first := params
	if semi := strings.IndexByte(params, ';'); semi >= 0 {
		first = params[:semi]
	}
	return parsePositiveIntOrDefault(first, def)
}

func parseFirstCSIParamNonNeg(params string, def int) int {
	if params == "" {
		return def
	}
	first := params
	if semi := strings.IndexByte(params, ';'); semi >= 0 {
		first = params[:semi]
	}
	if first == "" {
		return def
	}
	v, err := strconv.Atoi(first)
	if err != nil || v < 0 {
		return def
	}
	return v
}

func parseTwoCSIParams(params string, def1, def2 int) (int, int) {
	if params == "" {
		return def1, def2
	}
	p1, p2, hasSemi := strings.Cut(params, ";")
	v1 := parsePositiveIntOrDefault(p1, def1)
	if !hasSemi {
		return v1, def2
	}
	if semi := strings.IndexByte(p2, ';'); semi >= 0 {
		p2 = p2[:semi]
	}
	v2 := parsePositiveIntOrDefault(p2, def2)
	return v1, v2
}

func parsePositiveIntOrDefault(s string, def int) int {
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil || v <= 0 {
		return def
	}
	return v
}

func clampRow(row, maxRows int) int {
	if maxRows < 1 {
		maxRows = 1
	}
	if row < 1 {
		return 1
	}
	if row > maxRows {
		return maxRows
	}
	return row
}

func clampCol(col, maxCols int) int {
	if maxCols < 1 {
		maxCols = 1
	}
	if col < 1 {
		return 1
	}
	if col > maxCols {
		return maxCols
	}
	return col
}
