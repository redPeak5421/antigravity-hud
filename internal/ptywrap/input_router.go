package ptywrap

import ("bytes"; "github.com/redpeak5421/antigravity-hud/internal/core")

type (
	InputActionKind    uint8
	MouseEvent         struct { Button, Col, Row int; Press bool; Raw []byte }
	InputAction        struct { Kind InputActionKind; Data, Payload []byte; Mouse MouseEvent }
	InputRouter        struct { pending, pasteBuf, pasteRaw, workBuf []byte; actsBuf []InputAction; inPaste, pasteOverflow bool }
	decodedEnhancedKey struct { codepoint, shiftedCodepoint, baseCodepoint, modBits, eventType int }
)

const (
	ActionPassThrough, ActionMouse, ActionOpenModal, ActionOpenMediaModal, ActionBracketedPaste InputActionKind = 1, 2, 3, 4, 5
	bracketedPasteStart, bracketedPasteEnd, maxBracketedPasteBytes                                              = "\x1b[200~", "\x1b[201~", 64 << 10
)

var bracketedPasteStartBytes, bracketedPasteEndBytes = []byte(bracketedPasteStart), []byte(bracketedPasteEnd)

func NewInputRouter() *InputRouter      { return &InputRouter{} }
func (r *InputRouter) HasPending() bool { return len(r.pending) > 0 }
func (r *InputRouter) ResetPending()    { r.pending, r.pasteBuf, r.pasteRaw, r.inPaste, r.pasteOverflow = r.pending[:0], r.pasteBuf[:0], r.pasteRaw[:0], false, false }
func (r *InputRouter) FlushPending() []InputAction { if r.inPaste || len(r.pending) == 0 { return nil }; r.workBuf = append(r.workBuf[:0], r.pending...); r.pending = r.pending[:0]; r.actsBuf = append(r.actsBuf[:0], InputAction{Kind: ActionPassThrough, Data: r.workBuf}); return r.actsBuf }
func matchBoundaryPasteEnd(tail, next []byte) int { tl := len(tail); if tl == 0 { return -1 }; hl := min(len(bracketedPasteEndBytes)-1, len(next)); var win [12]byte; copy(win[:tl], tail); copy(win[tl:tl+hl], next[:hl]); return bytes.Index(win[:tl+hl], bracketedPasteEndBytes) }

func (r *InputRouter) Feed(chunk []byte) []InputAction {
	if len(chunk) == 0 { return nil }
	if cap(r.workBuf) > maxBracketedPasteBytes { r.workBuf = nil }
	if len(r.pending) == 0 && !r.inPaste && bytes.IndexByte(chunk, 0x1b) < 0 { r.workBuf = append(r.workBuf[:0], chunk...); r.actsBuf = append(r.actsBuf[:0], InputAction{Kind: ActionPassThrough, Data: r.workBuf}); return r.actsBuf }
	r.workBuf = append(append(r.workBuf[:0], r.pending...), chunk...); r.pending = r.pending[:0]
	buf, acts, endLen, passStart, passEnd := r.workBuf, r.actsBuf[:0], len(bracketedPasteEndBytes), -1, -1
	passSpan := func(s, e int) { if s >= e { return }; if n := len(acts); n > 0 && acts[n-1].Kind == ActionPassThrough { if passStart >= 0 && s == passEnd { passEnd = e; acts[n-1].Data = buf[passStart:passEnd]; return }; acts[n-1].Data = append(acts[n-1].Data, buf[s:e]...); passStart = -1; return }; acts = append(acts, InputAction{Kind: ActionPassThrough, Data: buf[s:e:e]}); passStart, passEnd = s, e }
	passBytes := func(d []byte) { if len(d) == 0 { return }; passStart = -1; if n := len(acts); n > 0 && acts[n-1].Kind == ActionPassThrough { acts[n-1].Data = append(acts[n-1].Data, d...); return }; acts = append(acts, InputAction{Kind: ActionPassThrough, Data: d[:len(d):len(d)]}) }
	for i, n := 0, len(buf); i < n; {
		if r.inPaste {
			if r.pasteOverflow {
				if idx := matchBoundaryPasteEnd(r.pasteBuf, buf[i:]); idx >= 0 { if cons := idx + endLen - len(r.pasteBuf); cons > 0 { passSpan(i, i+cons); i += cons }; r.inPaste, r.pasteOverflow, r.pasteBuf, r.pasteRaw = false, false, nil, nil; continue }
				if rel := bytes.Index(buf[i:], bracketedPasteEndBytes); rel >= 0 { ep := i + rel + endLen; passSpan(i, ep); i = ep; r.inPaste, r.pasteOverflow, r.pasteBuf, r.pasteRaw = false, false, nil, nil; continue }
				passSpan(i, n); r.pasteBuf = keepTail(r.pasteBuf, buf[i:], endLen-1); break
			}
			prevL := len(r.pasteBuf)
			if prevL > 0 { ts := max(0, prevL-(endLen-1)); if idx := matchBoundaryPasteEnd(r.pasteBuf[ts:], buf[i:]); idx >= 0 { cons := idx + endLen - (prevL - ts); acts = append(acts, InputAction{Kind: ActionBracketedPaste, Data: append(cloneBytes(r.pasteRaw), buf[i:i+cons]...), Payload: cloneBytes(r.pasteBuf[:ts+idx])}); i += cons; r.inPaste, r.pasteBuf, r.pasteRaw, passStart = false, r.pasteBuf[:0], r.pasteRaw[:0], -1; continue } }
			if rel := bytes.Index(buf[i:], bracketedPasteEndBytes); rel >= 0 {
				ep := i + rel + endLen
				if prevL+rel <= maxBracketedPasteBytes {
					var dataB, payB []byte
					if prevL == 0 && len(r.pasteRaw) == len(bracketedPasteStartBytes) && i >= len(bracketedPasteStartBytes) && bytes.Equal(buf[i-len(bracketedPasteStartBytes):i], bracketedPasteStartBytes) { dataB, payB = buf[i-len(bracketedPasteStartBytes):ep:ep], buf[i:i+rel:i+rel] } else { dataB, payB = append(cloneBytes(r.pasteRaw), buf[i:ep]...), append(cloneBytes(r.pasteBuf), buf[i:i+rel]...) }
					acts = append(acts, InputAction{Kind: ActionBracketedPaste, Data: dataB, Payload: payB}); passStart = -1
				} else { passBytes(cloneBytes(r.pasteRaw)); passSpan(i, ep) }
				i = ep; r.inPaste, r.pasteBuf, r.pasteRaw = false, r.pasteBuf[:0], r.pasteRaw[:0]; continue
			}
			if prevL+(n-i) > maxBracketedPasteBytes { passBytes(cloneBytes(r.pasteRaw)); r.pasteBuf, r.pasteRaw, r.pasteOverflow = keepTail(nil, r.pasteBuf, endLen-1), nil, true; continue }
			r.pasteBuf, r.pasteRaw = append(r.pasteBuf, buf[i:]...), append(r.pasteRaw, buf[i:]...); break
		}
		if buf[i] != 0x1b { if rel := bytes.IndexByte(buf[i:], 0x1b); rel < 0 { passSpan(i, n); break } else { passSpan(i, i+rel); i += rel; continue } }
		if i+1 >= n { r.pending = append(r.pending[:0], buf[i:]...); break }
		switch buf[i+1] {
		case 'h': acts = append(acts, InputAction{Kind: ActionOpenModal}); passStart = -1; i += 2
		case 'i': acts = append(acts, InputAction{Kind: ActionOpenMediaModal}); passStart = -1; i += 2
		case '[':
			if i+2 >= n { r.pending = append(r.pending[:0], buf[i:]...); r.actsBuf = acts; return acts }
			switch buf[i+2] {
			case '<': cons, mev, inc, ok := parseSGRMouseB(buf[i:]); if inc { r.pending = append(r.pending[:0], buf[i:]...); r.actsBuf = acts; return acts }; if ok { acts = append(acts, InputAction{Kind: ActionMouse, Mouse: mev}); passStart = -1 } else { passSpan(i, i+cons) }; i += cons
			case 'M': if i+6 > n { r.pending = append(r.pending[:0], buf[i:]...); r.actsBuf = acts; return acts }; cb, cx, cy := int(buf[i+3])-32, int(buf[i+4])-32, int(buf[i+5])-32; if cb >= 0 && cx >= 1 && cy >= 1 { acts = append(acts, InputAction{Kind: ActionMouse, Mouse: MouseEvent{cb, cx, cy, cb&3 != 3, buf[i : i+6 : i+6]}}); passStart = -1 } else { passSpan(i, i+6) }; i += 6
			default:
				cons, inc := scanGenericCSI(buf[i:]); if inc { r.pending = append(r.pending[:0], buf[i:]...); r.actsBuf = acts; return acts }; seq := buf[i : i+cons]
				if bytes.Equal(seq, bracketedPasteStartBytes) { r.inPaste, r.pasteOverflow, r.pasteBuf, r.pasteRaw = true, false, r.pasteBuf[:0], append(r.pasteRaw[:0], seq...); i += cons; continue }
				if k, ok := decodeEnhancedKeySeq(seq); ok && k.modBits == 2 { if k.matchesASCII('h') { if k.eventType != 3 { acts = append(acts, InputAction{Kind: ActionOpenModal}); passStart = -1 }; i += cons; continue }; if k.matchesASCII('i') { if k.eventType != 3 { acts = append(acts, InputAction{Kind: ActionOpenMediaModal}); passStart = -1 }; i += cons; continue } }
				passSpan(i, i+cons); i += cons
			}
		case 'O': if i+2 >= n { r.pending = append(r.pending[:0], buf[i:]...); r.actsBuf = acts; return acts }; passSpan(i, i+3); i += 3
		case 0x1b: passSpan(i, i+1); i++
		default: passSpan(i, i+2); i += 2
		}
	}
	r.actsBuf = acts; return acts
}

func keepTail(prev, chunk []byte, maxT int) []byte { if len(chunk) >= maxT { return cloneBytes(chunk[len(chunk)-maxT:]) }; kp := min(len(prev), maxT-len(chunk)); return append(cloneBytes(prev[len(prev)-kp:]), chunk...) }
func parseSGRMouseB(seq []byte) (int, MouseEvent, bool, bool) {
	var v [3]int; part, cur, dig := 0, 0, false
	for j := 3; j < len(seq) && j <= 48; j++ {
		if ch := seq[j]; ch >= '0' && ch <= '9' { cur, dig = cur*10+int(ch-'0'), true } else if ch == ';' { if !dig || part >= 2 { return j + 1, MouseEvent{}, false, false }; v[part], part, cur, dig = cur, part+1, 0, false } else if ch == 'M' || ch == 'm' { if dig && part == 2 && v[0] >= 0 && v[1] >= 1 && cur >= 1 { return j + 1, MouseEvent{v[0], v[1], cur, ch == 'M', seq[:j+1 : j+1]}, false, true }; return j + 1, MouseEvent{}, false, false } else { return j + 1, MouseEvent{}, false, false }
	}
	return 0, MouseEvent{}, len(seq) <= 49, false
}
func scanGenericCSI(seq []byte) (int, bool) { for j := 2; j < len(seq); j++ { if ch := seq[j]; ch >= 0x40 && ch <= 0x7e { return j + 1, false } else if ch < 0x20 || ch > 0x3f || j >= 64 { return max(3, j), false } }; return 0, true }
func (k decodedEnhancedKey) matchesASCII(lo byte) bool { m := func(cp int) bool { return cp == int(lo) || (cp >= 'A' && cp <= 'Z' && byte(cp-'A'+'a') == lo) }; return m(k.codepoint) || m(k.shiftedCodepoint) || m(k.baseCodepoint) }
func parseASCIIIntB(b []byte) (int, bool) { if len(b) == 0 { return 0, false }; v := 0; for _, c := range b { if c < '0' || c > '9' { return 0, false }; v = v*10 + int(c-'0') }; return v, true }
func splitBytes3(b []byte, sep byte) ([3][]byte, int) { var p [3][]byte; cnt := 0; for i := 0; i <= len(b); cnt++ { s := i; for i < len(b) && b[i] != sep { i++ }; if cnt < 3 { p[cnt] = b[s:i] }; i++ }; return p, cnt }
func decodeEnhancedKeySeq(seq []byte) (decodedEnhancedKey, bool) {
	if len(seq) < 4 || seq[0] != 0x1b || seq[1] != '[' { return decodedEnhancedKey{}, false }; final, body := seq[len(seq)-1], seq[2:len(seq)-1]; if len(body) == 0 { return decodedEnhancedKey{}, false }
	parts, cnt := splitBytes3(body, ';')
	if final == 'u' {
		if cnt > 3 { return decodedEnhancedKey{}, false }; kp, kcnt := splitBytes3(parts[0], ':'); if kcnt > 3 { return decodedEnhancedKey{}, false }
		cp, ok := parseASCIIIntB(kp[0]); if !ok || cp <= 0 { return decodedEnhancedKey{}, false }; sh, base := 0, 0
		if len(kp[1]) > 0 { if sh, ok = parseASCIIIntB(kp[1]); !ok { return decodedEnhancedKey{}, false } }; if len(kp[2]) > 0 { if base, ok = parseASCIIIntB(kp[2]); !ok { return decodedEnhancedKey{}, false } }
		mod, ev := 1, 1; if cnt >= 2 && len(parts[1]) > 0 { mp, mcnt := splitBytes3(parts[1], ':'); if mcnt > 2 { return decodedEnhancedKey{}, false }; if len(mp[0]) > 0 { if mod, ok = parseASCIIIntB(mp[0]); !ok || mod < 1 { return decodedEnhancedKey{}, false } }; if mcnt == 2 && len(mp[1]) > 0 { if ev, ok = parseASCIIIntB(mp[1]); !ok || ev < 1 || ev > 3 { return decodedEnhancedKey{}, false } } }
		if cnt == 3 { for _, c := range parts[2] { if (c < '0' || c > '9') && c != ':' { return decodedEnhancedKey{}, false } } }
		return decodedEnhancedKey{cp, sh, base, max(0, mod-1) & 0x3F, ev}, true
	}
	if final == '~' && cnt == 3 && len(parts[0]) == 2 && parts[0][0] == '2' && parts[0][1] == '7' { if mod, ok1 := parseASCIIIntB(parts[1]); ok1 && mod >= 1 { if cp, ok2 := parseASCIIIntB(parts[2]); ok2 && cp > 0 { return decodedEnhancedKey{codepoint: cp, modBits: max(0, mod-1) & 0x3F, eventType: 1}, true } } }
	if final == '_' {
		vals, fcnt := [6]int{0, 0, 0, 1, 0, 1}, 0
		for i := 0; i <= len(body); fcnt++ {
			if fcnt >= 6 { return decodedEnhancedKey{}, false }
			s := i; for i < len(body) && body[i] != ';' { i++ }
			if i > s { v, ok := parseASCIIIntB(body[s:i]); if !ok { return decodedEnhancedKey{}, false }; vals[fcnt] = v }
			i++
		}
		vk, uc, kd, cs := vals[0], vals[2], vals[3], vals[4]
		if vk <= 0 && uc <= 0 { return decodedEnhancedKey{}, false }
		mod := 0; if cs&0x0010 != 0 { mod |= 1 }; if cs&(0x0001|0x0002) != 0 { mod |= 2 }; if cs&(0x0004|0x0008) != 0 { mod |= 4 }
		ev := 1; if kd == 0 { ev = 3 }
		cp := uc; if vk == 13 { cp = 13 } else if cp == 0 { cp = vk }
		return decodedEnhancedKey{codepoint: cp, baseCodepoint: vk, modBits: mod, eventType: ev}, true
	}
	return decodedEnhancedKey{}, false
}
func HitTest(hm *core.PtyHitmap, topRow, termRows, col1, row1 int) (bool, *core.Rect) {
	if hm == nil || hm.LineCount <= 0 { return false, nil }; top := topRow; if top <= 0 { top = max(1, termRows-hm.LineCount+1) }
	relY, relX := row1-top, col1-1; if relY < 0 || relY >= hm.LineCount { return false, nil }; if relX < 0 { return true, nil }
	bestIdx, bestA := -1, int(^uint(0)>>1); for i := range hm.Rects { if r := hm.Rects[i]; r.Contains(relX, relY) && (bestIdx < 0 || r.W*r.H < bestA) { bestIdx, bestA = i, r.W*r.H } }
	if bestIdx >= 0 { return true, &hm.Rects[bestIdx] }; return true, nil
}
func HitTestWithScreen(hm *core.PtyHitmap, anchorTopRow, termRows int, tracker *OutputTracker, col1, row1 int) (bool, *core.Rect) { in, hit, _ := hitTestWithScreenRow(hm, anchorTopRow, termRows, tracker, col1, row1); return in, hit }
func hitTestWithScreenRow(hm *core.PtyHitmap, anchorTopRow, termRows int, tracker *OutputTracker, col1, row1 int) (bool, *core.Rect, int) {
	if hm == nil || hm.LineCount <= 0 { return false, nil, 0 }; top := 0
	if tracker != nil && len(hm.PlainLines) > 0 { if top = tracker.matchDirectRowTopRow(row1, hm.PlainLines); top <= 0 { top = tracker.FindPlainLineTopRow(hm.PlainLines) } }
	if top <= 0 && anchorTopRow > 0 { top = anchorTopRow }; if top <= 0 { top = max(1, termRows-hm.LineCount+1) }
	colOff := 0; if relY := row1 - top; tracker != nil && relY >= 0 && relY < len(hm.PlainLines) { colOff = tracker.RowColOffset(row1, hm.PlainLines[relY]) }
	if colOff > 0 && col1-1 < colOff { return false, nil, top }
	in, rect := HitTest(hm, top, termRows, col1-colOff, row1); return in, rect, top
}
func cloneBytes(b []byte) []byte { cp := make([]byte, len(b)); copy(cp, b); return cp }
