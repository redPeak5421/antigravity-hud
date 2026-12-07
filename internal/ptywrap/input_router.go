package ptywrap

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

// InputActionKind classifies parsed chunks coming from realStdin.
type InputActionKind uint8

const (
	ActionPassThrough InputActionKind = iota + 1
	ActionMouse
	ActionOpenModal
	ActionOpenMediaModal
	ActionBracketedPaste
)

const (
	bracketedPasteStart    = "\x1b[200~"
	bracketedPasteEnd      = "\x1b[201~"
	maxBracketedPasteBytes = 64 << 10
)

var (
	bracketedPasteStartBytes = []byte(bracketedPasteStart)
	bracketedPasteEndBytes   = []byte(bracketedPasteEnd)
)

// MouseEvent holds a decoded SGR (\x1b[<btn;col;rowM/m) or classic X10 (\x1b[M<cb><cx><cy>) mouse event.
// Col and Row are 1-based terminal coordinates.
type MouseEvent struct {
	Button int
	Col    int
	Row    int
	Press  bool
	Raw    []byte
}

// InputAction represents one routed input item produced by InputRouter.
type InputAction struct {
	Kind    InputActionKind
	Data    []byte
	Payload []byte
	Mouse   MouseEvent
}

// InputRouter parses streaming raw bytes from realStdin into immediate pass-through
// chunks, SGR/X10 mouse events, bracketed pastes, and Alt+h/Alt+i modal triggers with
// zero buffering delay on normal ASCII, Chinese UTF-8, and standard escape keys.
type InputRouter struct {
	pending       []byte
	inPaste       bool
	pasteOverflow bool
	pasteBuf      []byte
	pasteRaw      []byte
}

// NewInputRouter creates a stateful InputRouter.
func NewInputRouter() *InputRouter {
	return &InputRouter{}
}

// HasPending reports whether an incomplete escape sequence is awaiting more bytes or flush timeout.
func (r *InputRouter) HasPending() bool {
	return len(r.pending) > 0
}

// ResetPending discards any buffered incomplete escape tail or paste state (e.g. when entering modal).
func (r *InputRouter) ResetPending() {
	r.pending = r.pending[:0]
	r.inPaste = false
	r.pasteOverflow = false
	r.pasteBuf = r.pasteBuf[:0]
	r.pasteRaw = r.pasteRaw[:0]
}

// FlushPending flushes any buffered incomplete escape tail verbatim as ActionPassThrough
// (called when the 8ms idle timer fires so bare Esc reaches `agy` immediately).
// Active bracketed pastes (\x1b[200~ ... \x1b[201~) are never interrupted by FlushPending.
func (r *InputRouter) FlushPending() []InputAction {
	if r.inPaste || len(r.pending) == 0 {
		return nil
	}
	out := []InputAction{{
		Kind: ActionPassThrough,
		Data: cloneBytes(r.pending),
	}}
	r.pending = r.pending[:0]
	return out
}

// Feed consumes chunk from realStdin and returns all ready InputActions.
func (r *InputRouter) Feed(chunk []byte) []InputAction {
	if len(chunk) == 0 {
		return nil
	}

	// Zero-delay fast-path when no incomplete escape sequence or bracketed paste is active and chunk contains no ESC.
	if len(r.pending) == 0 && !r.inPaste {
		if bytes.IndexByte(chunk, 0x1b) < 0 {
			return []InputAction{{
				Kind: ActionPassThrough,
				Data: cloneBytes(chunk),
			}}
		}
	}

	var buf []byte
	if len(r.pending) > 0 {
		buf = make([]byte, len(r.pending)+len(chunk))
		copy(buf, r.pending)
		copy(buf[len(r.pending):], chunk)
		r.pending = r.pending[:0]
	} else {
		buf = chunk
	}

	var acts []InputAction
	appendPass := func(data []byte) {
		if len(data) == 0 {
			return
		}
		if n := len(acts); n > 0 && acts[n-1].Kind == ActionPassThrough {
			acts[n-1].Data = append(acts[n-1].Data, data...)
			return
		}
		acts = append(acts, InputAction{
			Kind: ActionPassThrough,
			Data: cloneBytes(data),
		})
	}

	i := 0
	n := len(buf)
	for i < n {
		if r.inPaste {
			endLen := len(bracketedPasteEndBytes)
			if r.pasteOverflow {
				// Streaming overflow mode: emit bytes straight through until \x1b[201~ arrives,
				// keeping only a 5-byte sliding tail to detect cross-chunk end markers.
				if tailLen := len(r.pasteBuf); tailLen > 0 {
					headLen := endLen - 1
					if headLen > n-i {
						headLen = n - i
					}
					var win [12]byte
					copy(win[:tailLen], r.pasteBuf)
					copy(win[tailLen:tailLen+headLen], buf[i:i+headLen])
					if idx := bytes.Index(win[:tailLen+headLen], bracketedPasteEndBytes); idx >= 0 {
						consumed := (idx + endLen) - tailLen
						if consumed > 0 {
							appendPass(buf[i : i+consumed])
							i += consumed
						}
						r.inPaste = false
						r.pasteOverflow = false
						r.pasteBuf = nil
						r.pasteRaw = nil
						continue
					}
				}
				if relEnd := bytes.Index(buf[i:], bracketedPasteEndBytes); relEnd >= 0 {
					endPos := i + relEnd + endLen
					appendPass(buf[i:endPos])
					i = endPos
					r.inPaste = false
					r.pasteOverflow = false
					r.pasteBuf = nil
					r.pasteRaw = nil
					continue
				}
				appendPass(buf[i:])
				r.pasteBuf = updatePasteTail(r.pasteBuf, buf[i:], endLen-1)
				break
			}

			// Normal bracketed paste buffering (<= maxBracketedPasteBytes).
			prevLen := len(r.pasteBuf)
			if prevLen > 0 {
				tailStart := prevLen - (endLen - 1)
				if tailStart < 0 {
					tailStart = 0
				}
				tailLen := prevLen - tailStart
				headLen := endLen - 1
				if headLen > n-i {
					headLen = n - i
				}
				var win [12]byte
				copy(win[:tailLen], r.pasteBuf[tailStart:])
				copy(win[tailLen:tailLen+headLen], buf[i:i+headLen])
				if idx := bytes.Index(win[:tailLen+headLen], bracketedPasteEndBytes); idx >= 0 {
					payloadEnd := tailStart + idx
					consumed := (idx + endLen) - tailLen
					raw := make([]byte, len(r.pasteRaw)+consumed)
					copy(raw, r.pasteRaw)
					copy(raw[len(r.pasteRaw):], buf[i:i+consumed])
					acts = append(acts, InputAction{
						Kind:    ActionBracketedPaste,
						Data:    raw,
						Payload: cloneBytes(r.pasteBuf[:payloadEnd]),
					})
					i += consumed
					r.inPaste = false
					r.pasteOverflow = false
					r.pasteBuf = r.pasteBuf[:0]
					r.pasteRaw = r.pasteRaw[:0]
					continue
				}
			}

			if relEnd := bytes.Index(buf[i:], bracketedPasteEndBytes); relEnd >= 0 {
				totalPayload := prevLen + relEnd
				endPos := i + relEnd + endLen
				if totalPayload <= maxBracketedPasteBytes {
					payload := make([]byte, totalPayload)
					copy(payload, r.pasteBuf)
					copy(payload[prevLen:], buf[i:i+relEnd])
					raw := make([]byte, len(r.pasteRaw)+relEnd+endLen)
					copy(raw, r.pasteRaw)
					copy(raw[len(r.pasteRaw):], buf[i:endPos])
					acts = append(acts, InputAction{
						Kind:    ActionBracketedPaste,
						Data:    raw,
						Payload: payload,
					})
				} else {
					appendPass(r.pasteRaw)
					appendPass(buf[i:endPos])
				}
				i = endPos
				r.inPaste = false
				r.pasteOverflow = false
				r.pasteBuf = r.pasteBuf[:0]
				r.pasteRaw = r.pasteRaw[:0]
				continue
			}

			if prevLen+(n-i) > maxBracketedPasteBytes {
				tail := updatePasteTail(nil, r.pasteBuf, endLen-1)
				appendPass(r.pasteRaw)
				r.pasteBuf = tail
				r.pasteRaw = nil
				r.pasteOverflow = true
				continue
			}

			r.pasteBuf = append(r.pasteBuf, buf[i:]...)
			r.pasteRaw = append(r.pasteRaw, buf[i:]...)
			break
		}

		if buf[i] != 0x1b {
			rel := bytes.IndexByte(buf[i:], 0x1b)
			if rel < 0 {
				appendPass(buf[i:])
				break
			}
			appendPass(buf[i : i+rel])
			i += rel
			continue
		}

		// buf[i] == 0x1b
		if i+1 >= n {
			r.pending = append(r.pending[:0], buf[i:]...)
			break
		}

		next := buf[i+1]
		switch next {
		case 'h':
			// Alt+h opens the in-process interactive Dashboard modal!
			acts = append(acts, InputAction{Kind: ActionOpenModal})
			i += 2

		case 'i':
			// Alt+i opens the in-process interactive Dashboard modal directly on Tab 3 (Git, Media & Stash)!
			acts = append(acts, InputAction{Kind: ActionOpenMediaModal})
			i += 2

		case '[':
			if i+2 >= n {
				r.pending = append(r.pending[:0], buf[i:]...)
				return acts
			}
			third := buf[i+2]
			switch third {
			case '<':
				// SGR mouse: \x1b[<btn;col;rowM or \x1b[<btn;col;rowm
				consumed, mev, incomplete, validMouse := parseSGRMouse(buf[i:])
				if incomplete {
					r.pending = append(r.pending[:0], buf[i:]...)
					return acts
				}
				if validMouse {
					acts = append(acts, InputAction{
						Kind:  ActionMouse,
						Mouse: mev,
					})
				} else {
					appendPass(buf[i : i+consumed])
				}
				i += consumed

			case 'M':
				// Classic 6-byte X10 mouse: \x1b[M<cb><cx><cy>
				if i+6 > n {
					r.pending = append(r.pending[:0], buf[i:]...)
					return acts
				}
				cb := int(buf[i+3]) - 32
				cx := int(buf[i+4]) - 32
				cy := int(buf[i+5]) - 32
				if cb >= 0 && cx >= 1 && cy >= 1 {
					acts = append(acts, InputAction{
						Kind: ActionMouse,
						Mouse: MouseEvent{
							Button: cb,
							Col:    cx,
							Row:    cy,
							Press:  (cb & 3) != 3,
							Raw:    cloneBytes(buf[i : i+6]),
						},
					})
				} else {
					appendPass(buf[i : i+6])
				}
				i += 6

			default:
				// Any other CSI sequence (arrows, Shift+Tab, bracketed paste \x1b[200~, Fn keys, etc.)
				consumed, incomplete := scanGenericCSI(buf[i:])
				if incomplete {
					r.pending = append(r.pending[:0], buf[i:]...)
					return acts
				}
				seq := buf[i : i+consumed]
				if bytes.Equal(seq, bracketedPasteStartBytes) {
					r.inPaste = true
					r.pasteOverflow = false
					r.pasteBuf = r.pasteBuf[:0]
					r.pasteRaw = append(r.pasteRaw[:0], seq...)
					i += consumed
					continue
				}
				if k, ok := decodeEnhancedKeySeq(seq); ok && k.modBits == 2 {
					if k.matchesASCII('h') {
						if k.eventType != 3 {
							acts = append(acts, InputAction{Kind: ActionOpenModal})
						}
						i += consumed
						continue
					}
					if k.matchesASCII('i') {
						if k.eventType != 3 {
							acts = append(acts, InputAction{Kind: ActionOpenMediaModal})
						}
						i += consumed
						continue
					}
				}
				appendPass(seq)
				i += consumed
			}

		case 'O':
			// SS3 sequence (\x1bOA..\x1bOS)
			if i+2 >= n {
				r.pending = append(r.pending[:0], buf[i:]...)
				return acts
			}
			appendPass(buf[i : i+3])
			i += 3

		case 0x1b:
			// Double ESC: pass the first ESC immediately and parse the second normally.
			appendPass(buf[i : i+1])
			i++

		default:
			// Other Alt+<key> sequences pass through immediately.
			appendPass(buf[i : i+2])
			i += 2
		}
	}

	return acts
}

func updatePasteTail(prev, chunk []byte, maxTail int) []byte {
	if maxTail <= 0 {
		return nil
	}
	if len(chunk) >= maxTail {
		out := make([]byte, maxTail)
		copy(out, chunk[len(chunk)-maxTail:])
		return out
	}
	keepPrev := maxTail - len(chunk)
	if keepPrev > len(prev) {
		keepPrev = len(prev)
	}
	out := make([]byte, keepPrev+len(chunk))
	copy(out, prev[len(prev)-keepPrev:])
	copy(out[keepPrev:], chunk)
	return out
}

func parseSGRMouse(seq []byte) (consumed int, mev MouseEvent, incomplete bool, validMouse bool) {
	// seq starts with "\x1b[<"
	const maxSGRLen = 48
	for j := 3; j < len(seq); j++ {
		ch := seq[j]
		if ch == 'M' || ch == 'm' {
			body := string(seq[3:j])
			parts := strings.Split(body, ";")
			if len(parts) == 3 {
				btn, e1 := strconv.Atoi(parts[0])
				col, e2 := strconv.Atoi(parts[1])
				row, e3 := strconv.Atoi(parts[2])
				if e1 == nil && e2 == nil && e3 == nil && btn >= 0 && col >= 1 && row >= 1 {
					return j + 1, MouseEvent{
						Button: btn,
						Col:    col,
						Row:    row,
						Press:  ch == 'M',
						Raw:    cloneBytes(seq[:j+1]),
					}, false, true
				}
			}
			return j + 1, MouseEvent{}, false, false
		}
		if (ch < '0' || ch > '9') && ch != ';' {
			return j + 1, MouseEvent{}, false, false
		}
		if j >= maxSGRLen {
			return j + 1, MouseEvent{}, false, false
		}
	}
	return 0, MouseEvent{}, true, false
}

func scanGenericCSI(seq []byte) (consumed int, incomplete bool) {
	// seq starts with "\x1b["
	const maxCSILen = 64
	for j := 2; j < len(seq); j++ {
		ch := seq[j]
		if ch >= 0x40 && ch <= 0x7e {
			return j + 1, false
		}
		if ch < 0x20 || ch > 0x3f || j >= maxCSILen {
			if j == 2 {
				return 3, false
			}
			return j, false
		}
	}
	return 0, true
}

// decodedEnhancedKey represents a key event decoded from either Kitty Keyboard Protocol
// (`CSI <cp>[:<shifted>[:<base>]][;<mods>[:<event>]][;<text>] u`) or xterm modifyOtherKeys
// (`CSI 27;<mods>;<cp> ~`).
type decodedEnhancedKey struct {
	codepoint        int
	shiftedCodepoint int
	baseCodepoint    int
	modBits          int // 1=Shift, 2=Alt, 4=Ctrl, 8=Super, 16=Hyper, 32=Meta (CapsLock/NumLock masked via & 0x3F)
	eventType        int // 1=press, 2=repeat, 3=release
}

func (k decodedEnhancedKey) matchesASCII(lower byte) bool {
	return asciiLowerMatches(k.codepoint, lower) ||
		asciiLowerMatches(k.shiftedCodepoint, lower) ||
		asciiLowerMatches(k.baseCodepoint, lower)
}

func asciiLowerMatches(cp int, lower byte) bool {
	if lower < 'a' || lower > 'z' {
		return false
	}
	if cp == int(lower) {
		return true
	}
	if cp >= 'A' && cp <= 'Z' && byte(cp-'A'+'a') == lower {
		return true
	}
	return false
}

func parseNonNegASCIIInt(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}

func decodeEnhancedKeySeq(seq []byte) (decodedEnhancedKey, bool) {
	if len(seq) < 4 || seq[0] != 0x1b || seq[1] != '[' {
		return decodedEnhancedKey{}, false
	}
	final := seq[len(seq)-1]
	body := string(seq[2 : len(seq)-1])
	if body == "" {
		return decodedEnhancedKey{}, false
	}

	switch final {
	case 'u':
		params := strings.Split(body, ";")
		if len(params) == 0 || len(params) > 3 {
			return decodedEnhancedKey{}, false
		}

		// Param 1: <codepoint>[:<shifted>[:<base>]]
		keyParts := strings.Split(params[0], ":")
		if len(keyParts) == 0 || len(keyParts) > 3 || keyParts[0] == "" {
			return decodedEnhancedKey{}, false
		}
		cp, ok := parseNonNegASCIIInt(keyParts[0])
		if !ok || cp <= 0 {
			return decodedEnhancedKey{}, false
		}
		shifted := 0
		if len(keyParts) >= 2 && keyParts[1] != "" {
			v, vok := parseNonNegASCIIInt(keyParts[1])
			if !vok {
				return decodedEnhancedKey{}, false
			}
			shifted = v
		}
		base := 0
		if len(keyParts) >= 3 && keyParts[2] != "" {
			v, vok := parseNonNegASCIIInt(keyParts[2])
			if !vok {
				return decodedEnhancedKey{}, false
			}
			base = v
		}

		// Param 2 (optional): <modifiers>[:<eventType>]
		modifiers := 1
		eventType := 1
		if len(params) >= 2 && params[1] != "" {
			modParts := strings.Split(params[1], ":")
			if len(modParts) > 2 {
				return decodedEnhancedKey{}, false
			}
			if modParts[0] != "" {
				m, mok := parseNonNegASCIIInt(modParts[0])
				if !mok || m < 1 {
					return decodedEnhancedKey{}, false
				}
				modifiers = m
			}
			if len(modParts) == 2 && modParts[1] != "" {
				ev, evok := parseNonNegASCIIInt(modParts[1])
				if !evok || ev < 1 || ev > 3 {
					return decodedEnhancedKey{}, false
				}
				eventType = ev
			}
		}

		// Param 3 (optional, Kitty flag 8): associated text codepoints (colon-separated digits) — ignore cleanly.
		if len(params) == 3 && params[2] != "" {
			for i := 0; i < len(params[2]); i++ {
				ch := params[2][i]
				if (ch < '0' || ch > '9') && ch != ':' {
					return decodedEnhancedKey{}, false
				}
			}
		}

		modBits := 0
		if modifiers > 1 {
			modBits = (modifiers - 1) & 0x3F
		}
		return decodedEnhancedKey{
			codepoint:        cp,
			shiftedCodepoint: shifted,
			baseCodepoint:    base,
			modBits:          modBits,
			eventType:        eventType,
		}, true

	case '~':
		// xterm modifyOtherKeys: \x1b[27;<modifiers>;<codepoint>~
		parts := strings.Split(body, ";")
		if len(parts) != 3 || parts[0] != "27" {
			return decodedEnhancedKey{}, false
		}
		modifiers, ok1 := parseNonNegASCIIInt(parts[1])
		if !ok1 || modifiers < 1 {
			return decodedEnhancedKey{}, false
		}
		cp, ok2 := parseNonNegASCIIInt(parts[2])
		if !ok2 || cp <= 0 {
			return decodedEnhancedKey{}, false
		}
		modBits := 0
		if modifiers > 1 {
			modBits = (modifiers - 1) & 0x3F
		}
		return decodedEnhancedKey{
			codepoint: cp,
			modBits:   modBits,
			eventType: 1,
		}, true

	default:
		return decodedEnhancedKey{}, false
	}
}

// HitTest resolves 1-based terminal mouse coordinates (col1, row1) against hitmap,
// using tracked 1-based topRow (falling back to bottom-anchored rows when topRow <= 0).
// Returns whether the click fell inside the HUD's vertical row band and the smallest-area
// matching core.Rect (if any).
func HitTest(hitmap *core.PtyHitmap, topRow, termRows, col1, row1 int) (inHudArea bool, hit *core.Rect) {
	if hitmap == nil || hitmap.LineCount <= 0 {
		return false, nil
	}
	top := topRow
	if top <= 0 {
		top = termRows - hitmap.LineCount + 1
		if top < 1 {
			top = 1
		}
	}
	relY := row1 - top
	relX := col1 - 1
	if relY < 0 || relY >= hitmap.LineCount {
		return false, nil
	}
	if relX < 0 {
		return true, nil
	}

	var best *core.Rect
	bestArea := int(^uint(0) >> 1)
	for i := range hitmap.Rects {
		r := hitmap.Rects[i]
		if !r.Contains(relX, relY) {
			continue
		}
		area := r.W * r.H
		if best == nil || area < bestArea {
			cp := r
			best = &cp
			bestArea = area
		}
	}
	return true, best
}

// HitTestWithScreen resolves 1-based terminal mouse coordinates (col1, row1) against hitmap
// using a two-layer ultraviolet-proof row resolution pipeline:
//  1. Live 2D virtual screen matching against hitmap.PlainLines (checking the clicked row directly
//     first, then scanning bottom-up via tracker.FindPlainLineTopRow).
//  2. Tracked sentinel OSC 8 / legacy 7777 anchorTopRow.
//  3. Bottom-anchored fallback (max(1, termRows - hitmap.LineCount + 1)).
func HitTestWithScreen(hitmap *core.PtyHitmap, anchorTopRow, termRows int, tracker *OutputTracker, col1, row1 int) (inHudArea bool, hit *core.Rect) {
	inHudArea, hit, _ = hitTestWithScreenRow(hitmap, anchorTopRow, termRows, tracker, col1, row1)
	return inHudArea, hit
}

func hitTestWithScreenRow(hitmap *core.PtyHitmap, anchorTopRow, termRows int, tracker *OutputTracker, col1, row1 int) (inHudArea bool, hit *core.Rect, resolvedTopRow int) {
	if hitmap == nil || hitmap.LineCount <= 0 {
		return false, nil, 0
	}
	topRow := 0
	if tracker != nil && len(hitmap.PlainLines) > 0 {
		if directTop := tracker.matchDirectRowTopRow(row1, hitmap.PlainLines); directTop > 0 {
			topRow = directTop
		} else if found := tracker.FindPlainLineTopRow(hitmap.PlainLines); found > 0 {
			topRow = found
		}
	}
	if topRow <= 0 && anchorTopRow > 0 {
		topRow = anchorTopRow
	}
	if topRow <= 0 {
		topRow = termRows - hitmap.LineCount + 1
		if topRow < 1 {
			topRow = 1
		}
	}
	inHud, rect := HitTest(hitmap, topRow, termRows, col1, row1)
	return inHud, rect, topRow
}

func cloneBytes(b []byte) []byte {
	cp := make([]byte, len(b))
	copy(cp, b)
	return cp
}
