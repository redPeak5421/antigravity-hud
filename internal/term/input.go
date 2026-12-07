package term

import (
	"context"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// EventKind distinguishes keyboard events from SGR mouse events.
type EventKind uint8

const (
	EventKey EventKind = iota + 1
	EventMouse
)

// KeyCode identifies parsed terminal keys.
type KeyCode uint16

const (
	KeyUnknown KeyCode = iota
	KeyRune
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyTab
	KeyShiftTab
	KeyEnter
	KeyEsc
	KeySpace
	KeyBackspace
	KeyDelete
	KeyCtrlC
)

// MouseButton identifies mouse buttons reported via SGR 1006 sequences.
type MouseButton uint8

const (
	MouseButtonNone MouseButton = iota
	MouseButtonLeft
	MouseButtonMiddle
	MouseButtonRight
	MouseButtonWheelUp
	MouseButtonWheelDown
	MouseButtonWheelLeft
	MouseButtonWheelRight
)

// MouseAction identifies the type of mouse interaction.
type MouseAction uint8

const (
	MouseActionPress MouseAction = iota + 1
	MouseActionRelease
	MouseActionDrag
	MouseActionMotion
	MouseActionWheelUp
	MouseActionWheelDown
	MouseActionWheelLeft
	MouseActionWheelRight
)

// KeyEvent represents a decoded keyboard press.
type KeyEvent struct {
	Code  KeyCode
	Rune  rune
	Shift bool
	Alt   bool
	Ctrl  bool
}

// MouseEvent represents a decoded SGR (\x1b[<btn;x;yM / m) mouse event.
// X and Y are 0-indexed terminal cell coordinates matching core.Rect.Contains(X, Y).
// RawX and RawY preserve the 1-indexed SGR wire coordinates.
type MouseEvent struct {
	X      int
	Y      int
	RawX   int
	RawY   int
	Button MouseButton
	Action MouseAction
	Shift  bool
	Alt    bool
	Ctrl   bool
}

// InputEvent wraps either a KeyEvent or MouseEvent.
type InputEvent struct {
	Kind  EventKind
	Key   KeyEvent
	Mouse MouseEvent
}

// ParseEvents parses all complete Key and SGR Mouse events from buf.
// When flushIncompleteEsc is false (streaming mode), a trailing incomplete escape
// sequence is left unconsumed and returned in remainder so split reads reassemble cleanly.
// When flushIncompleteEsc is true (idle timeout expired or one-shot buffer), a lone
// trailing '\x1b' is emitted as KeyEsc.
func ParseEvents(buf []byte, flushIncompleteEsc bool) (events []InputEvent, remainder []byte) {
	i := 0
	n := len(buf)

	for i < n {
		b := buf[i]

		if b == 0x1b {
			// Standalone ESC at end of buffer.
			if i+1 >= n {
				if flushIncompleteEsc {
					events = append(events, InputEvent{
						Kind: EventKey,
						Key:  KeyEvent{Code: KeyEsc},
					})
					i++
					continue
				}
				return events, buf[i:]
			}

			next := buf[i+1]

			// CSI sequence: ESC [
			if next == '[' {
				ev, consumed, incomplete := parseCSI(buf[i:])
				if incomplete && !flushIncompleteEsc {
					return events, buf[i:]
				}
				if consumed > 0 {
					if ev.Kind != 0 {
						events = append(events, ev)
					}
					i += consumed
					continue
				}
				// Malformed CSI after timeout: emit ESC and advance 1 byte.
				events = append(events, InputEvent{
					Kind: EventKey,
					Key:  KeyEvent{Code: KeyEsc},
				})
				i++
				continue
			}

			// SS3 sequence: ESC O (application cursor keys)
			if next == 'O' {
				if i+2 >= n {
					if !flushIncompleteEsc {
						return events, buf[i:]
					}
					events = append(events, InputEvent{
						Kind: EventKey,
						Key:  KeyEvent{Code: KeyEsc},
					})
					i++
					continue
				}
				if code, ok := mapArrowFinal(buf[i+2]); ok {
					events = append(events, InputEvent{
						Kind: EventKey,
						Key:  KeyEvent{Code: code},
					})
					i += 3
					continue
				}
			}

			// Alt+Key (ESC followed by printable rune or another ESC)
			if next == 0x1b {
				events = append(events, InputEvent{
					Kind: EventKey,
					Key:  KeyEvent{Code: KeyEsc},
				})
				i++
				continue
			}
			r, rw := utf8.DecodeRune(buf[i+1:])
			if r == utf8.RuneError && rw == 1 && !utf8.FullRune(buf[i+1:]) && !flushIncompleteEsc {
				return events, buf[i:]
			}
			events = append(events, InputEvent{
				Kind: EventKey,
				Key: KeyEvent{
					Code: KeyRune,
					Rune: r,
					Alt:  true,
				},
			})
			i += 1 + rw
			continue
		}

		// Control characters & single-byte special keys
		switch b {
		case 0x03: // Ctrl+C
			events = append(events, InputEvent{
				Kind: EventKey,
				Key:  KeyEvent{Code: KeyCtrlC, Ctrl: true, Rune: 'c'},
			})
			i++
			continue
		case '\r', '\n':
			// Coalesce CRLF into a single Enter event.
			if b == '\r' && i+1 < n && buf[i+1] == '\n' {
				i += 2
			} else {
				i++
			}
			events = append(events, InputEvent{
				Kind: EventKey,
				Key:  KeyEvent{Code: KeyEnter},
			})
			continue
		case '\t':
			events = append(events, InputEvent{
				Kind: EventKey,
				Key:  KeyEvent{Code: KeyTab},
			})
			i++
			continue
		case 0x7f, 0x08:
			events = append(events, InputEvent{
				Kind: EventKey,
				Key:  KeyEvent{Code: KeyBackspace},
			})
			i++
			continue
		case ' ':
			events = append(events, InputEvent{
				Kind: EventKey,
				Key:  KeyEvent{Code: KeySpace, Rune: ' '},
			})
			i++
			continue
		}

		// Other Ctrl+A..Ctrl+Z bytes (0x01..0x1a)
		if b >= 0x01 && b <= 0x1a {
			events = append(events, InputEvent{
				Kind: EventKey,
				Key: KeyEvent{
					Code: KeyRune,
					Rune: rune('a' + (b - 1)),
					Ctrl: true,
				},
			})
			i++
			continue
		}

		// UTF-8 rune
		if !utf8.FullRune(buf[i:]) && !flushIncompleteEsc {
			return events, buf[i:]
		}
		r, rw := utf8.DecodeRune(buf[i:])
		if rw <= 0 {
			i++
			continue
		}
		events = append(events, InputEvent{
			Kind: EventKey,
			Key: KeyEvent{
				Code: KeyRune,
				Rune: r,
			},
		})
		i += rw
	}

	return events, nil
}

// ParseAll parses a complete in-memory byte slice (flushing any trailing lone ESC).
func ParseAll(data []byte) []InputEvent {
	evs, _ := ParseEvents(data, true)
	return evs
}

func parseCSI(seq []byte) (ev InputEvent, consumed int, incomplete bool) {
	// seq starts with "\x1b["
	if len(seq) < 3 {
		return InputEvent{}, 0, true
	}

	// SGR Mouse: \x1b[<btn;x;yM or \x1b[<btn;x;ym
	if seq[2] == '<' {
		for j := 3; j < len(seq); j++ {
			ch := seq[j]
			if ch == 'M' || ch == 'm' {
				body := string(seq[3:j])
				mev, ok := decodeSGRMouse(body, ch == 'm')
				if !ok {
					return InputEvent{}, j + 1, false
				}
				return InputEvent{
					Kind:  EventMouse,
					Mouse: mev,
				}, j + 1, false
			}
			if (ch < '0' || ch > '9') && ch != ';' && ch != '-' {
				// Invalid SGR sequence byte; consume through here and ignore.
				return InputEvent{}, j + 1, false
			}
			if j > 48 {
				return InputEvent{}, j + 1, false
			}
		}
		return InputEvent{}, 0, true
	}

	// Standard CSI sequence: parameter bytes (0x30..0x3f), intermediate (0x20..0x2f), final (0x40..0x7e)
	for j := 2; j < len(seq); j++ {
		ch := seq[j]
		if ch >= 0x40 && ch <= 0x7e {
			params := string(seq[2:j])
			kev, ok := decodeCSIKey(params, ch)
			if !ok {
				return InputEvent{}, j + 1, false
			}
			return InputEvent{
				Kind: EventKey,
				Key:  kev,
			}, j + 1, false
		}
		if ch < 0x20 || ch > 0x3f || j > 64 {
			return InputEvent{}, j, false
		}
	}
	return InputEvent{}, 0, true
}

func decodeSGRMouse(body string, isRelease bool) (MouseEvent, bool) {
	parts := strings.Split(body, ";")
	if len(parts) != 3 {
		return MouseEvent{}, false
	}
	cb, err1 := strconv.Atoi(parts[0])
	rx, err2 := strconv.Atoi(parts[1])
	ry, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil || cb < 0 {
		return MouseEvent{}, false
	}

	x0 := rx - 1
	if x0 < 0 {
		x0 = 0
	}
	y0 := ry - 1
	if y0 < 0 {
		y0 = 0
	}

	shift := (cb & 4) != 0
	alt := (cb & 8) != 0
	ctrl := (cb & 16) != 0
	isMotion := (cb & 32) != 0
	isWheel := (cb & 64) != 0
	low := cb & 3

	mev := MouseEvent{
		X:     x0,
		Y:     y0,
		RawX:  rx,
		RawY:  ry,
		Shift: shift,
		Alt:   alt,
		Ctrl:  ctrl,
	}

	if isWheel {
		switch low {
		case 0:
			mev.Button = MouseButtonWheelUp
			mev.Action = MouseActionWheelUp
		case 1:
			mev.Button = MouseButtonWheelDown
			mev.Action = MouseActionWheelDown
		case 2:
			mev.Button = MouseButtonWheelLeft
			mev.Action = MouseActionWheelLeft
		default:
			mev.Button = MouseButtonWheelRight
			mev.Action = MouseActionWheelRight
		}
		return mev, true
	}

	switch low {
	case 0:
		mev.Button = MouseButtonLeft
	case 1:
		mev.Button = MouseButtonMiddle
	case 2:
		mev.Button = MouseButtonRight
	default:
		mev.Button = MouseButtonNone
	}

	switch {
	case isRelease:
		mev.Action = MouseActionRelease
	case isMotion && mev.Button == MouseButtonNone:
		mev.Action = MouseActionMotion
	case isMotion:
		mev.Action = MouseActionDrag
	default:
		mev.Action = MouseActionPress
	}

	return mev, true
}

func decodeCSIKey(params string, final byte) (KeyEvent, bool) {
	if code, ok := mapArrowFinal(final); ok {
		shift, alt, ctrl, eventType := parseCSIModifiers(params)
		if eventType == 3 {
			return KeyEvent{}, false
		}
		return KeyEvent{
			Code:  code,
			Shift: shift,
			Alt:   alt,
			Ctrl:  ctrl,
		}, true
	}

	switch final {
	case 'Z':
		_, alt, ctrl, eventType := parseCSIModifiers(params)
		if eventType == 3 {
			return KeyEvent{}, false
		}
		return KeyEvent{Code: KeyShiftTab, Shift: true, Alt: alt, Ctrl: ctrl}, true
	case 'H':
		shift, alt, ctrl, eventType := parseCSIModifiers(params)
		if eventType == 3 {
			return KeyEvent{}, false
		}
		return KeyEvent{Code: KeyHome, Shift: shift, Alt: alt, Ctrl: ctrl}, true
	case 'F':
		shift, alt, ctrl, eventType := parseCSIModifiers(params)
		if eventType == 3 {
			return KeyEvent{}, false
		}
		return KeyEvent{Code: KeyEnd, Shift: shift, Alt: alt, Ctrl: ctrl}, true
	case 'u':
		return decodeKittyCSIu(params)
	case '~':
		parts := strings.Split(params, ";")
		// xterm modifyOtherKeys: \x1b[27;<mod>;<cp>~
		if len(parts) == 3 && parts[0] == "27" {
			shift, alt, ctrl, eventType := parseModifierField(parts[1])
			if eventType == 3 {
				return KeyEvent{}, false
			}
			cp, err := strconv.Atoi(parts[2])
			if err != nil || cp < 0 {
				return KeyEvent{}, false
			}
			return decodeKittyCodepoint(cp, 0, 0, shift, alt, ctrl)
		}

		numPart := parts[0]
		if colon := strings.IndexByte(numPart, ':'); colon >= 0 {
			numPart = numPart[:colon]
		}
		shift, alt, ctrl, eventType := parseCSIModifiers(params)
		if eventType == 3 {
			return KeyEvent{}, false
		}
		switch numPart {
		case "1", "7":
			return KeyEvent{Code: KeyHome, Shift: shift, Alt: alt, Ctrl: ctrl}, true
		case "3":
			return KeyEvent{Code: KeyDelete, Shift: shift, Alt: alt, Ctrl: ctrl}, true
		case "4", "8":
			return KeyEvent{Code: KeyEnd, Shift: shift, Alt: alt, Ctrl: ctrl}, true
		case "5":
			return KeyEvent{Code: KeyPageUp, Shift: shift, Alt: alt, Ctrl: ctrl}, true
		case "6":
			return KeyEvent{Code: KeyPageDown, Shift: shift, Alt: alt, Ctrl: ctrl}, true
		}
	}
	return KeyEvent{}, false
}

func decodeKittyCSIu(params string) (KeyEvent, bool) {
	if params == "" {
		return KeyEvent{}, false
	}
	parts := strings.Split(params, ";")
	cpParts := strings.Split(parts[0], ":")
	cp, err := strconv.Atoi(cpParts[0])
	if err != nil || cp < 0 {
		return KeyEvent{}, false
	}
	shifted := 0
	if len(cpParts) >= 2 && cpParts[1] != "" {
		if v, err := strconv.Atoi(cpParts[1]); err == nil && v >= 0 {
			shifted = v
		}
	}
	base := 0
	if len(cpParts) >= 3 && cpParts[2] != "" {
		if v, err := strconv.Atoi(cpParts[2]); err == nil && v >= 0 {
			base = v
		}
	}

	shift, alt, ctrl, eventType := false, false, false, 1
	if len(parts) >= 2 && parts[1] != "" {
		shift, alt, ctrl, eventType = parseModifierField(parts[1])
	}
	if eventType == 3 {
		return KeyEvent{}, false
	}

	return decodeKittyCodepoint(cp, shifted, base, shift, alt, ctrl)
}

func decodeKittyCodepoint(cp, shifted, base int, shift, alt, ctrl bool) (KeyEvent, bool) {
	switch cp {
	case 27:
		return KeyEvent{Code: KeyEsc, Shift: shift, Alt: alt, Ctrl: ctrl}, true
	case 13, 10, 57414:
		return KeyEvent{Code: KeyEnter, Shift: shift, Alt: alt, Ctrl: ctrl}, true
	case 9:
		if shift {
			return KeyEvent{Code: KeyShiftTab, Shift: true, Alt: alt, Ctrl: ctrl}, true
		}
		return KeyEvent{Code: KeyTab, Alt: alt, Ctrl: ctrl}, true
	case 127, 8:
		return KeyEvent{Code: KeyBackspace, Shift: shift, Alt: alt, Ctrl: ctrl}, true
	case 32:
		return KeyEvent{Code: KeySpace, Rune: ' ', Shift: shift, Alt: alt, Ctrl: ctrl}, true
	case 57349:
		return KeyEvent{Code: KeyDelete, Shift: shift, Alt: alt, Ctrl: ctrl}, true
	case 57350:
		return KeyEvent{Code: KeyLeft, Shift: shift, Alt: alt, Ctrl: ctrl}, true
	case 57351:
		return KeyEvent{Code: KeyRight, Shift: shift, Alt: alt, Ctrl: ctrl}, true
	case 57352:
		return KeyEvent{Code: KeyUp, Shift: shift, Alt: alt, Ctrl: ctrl}, true
	case 57353:
		return KeyEvent{Code: KeyDown, Shift: shift, Alt: alt, Ctrl: ctrl}, true
	case 57354:
		return KeyEvent{Code: KeyPageUp, Shift: shift, Alt: alt, Ctrl: ctrl}, true
	case 57355:
		return KeyEvent{Code: KeyPageDown, Shift: shift, Alt: alt, Ctrl: ctrl}, true
	case 57356:
		return KeyEvent{Code: KeyHome, Shift: shift, Alt: alt, Ctrl: ctrl}, true
	case 57357:
		return KeyEvent{Code: KeyEnd, Shift: shift, Alt: alt, Ctrl: ctrl}, true
	}

	if (cp == 'c' || cp == 'C' || base == 'c') && ctrl && !alt {
		return KeyEvent{Code: KeyCtrlC, Ctrl: true, Rune: 'c'}, true
	}

	if isPrintableKittyCodepoint(cp) {
		r := rune(cp)
		if shift && isPrintableKittyCodepoint(shifted) {
			r = rune(shifted)
		}
		return KeyEvent{
			Code:  KeyRune,
			Rune:  r,
			Shift: shift,
			Alt:   alt,
			Ctrl:  ctrl,
		}, true
	}

	return KeyEvent{}, false
}

func isPrintableKittyCodepoint(cp int) bool {
	return cp >= 32 && !(cp >= 57344 && cp <= 63743) && utf8.ValidRune(rune(cp))
}

func mapArrowFinal(final byte) (KeyCode, bool) {
	switch final {
	case 'A':
		return KeyUp, true
	case 'B':
		return KeyDown, true
	case 'C':
		return KeyRight, true
	case 'D':
		return KeyLeft, true
	default:
		return KeyUnknown, false
	}
}

func parseCSIModifiers(params string) (shift, alt, ctrl bool, eventType int) {
	idx := strings.IndexByte(params, ';')
	if idx < 0 {
		return false, false, false, 1
	}
	rest := params[idx+1:]
	if nextSemi := strings.IndexByte(rest, ';'); nextSemi >= 0 {
		rest = rest[:nextSemi]
	}
	return parseModifierField(rest)
}

func parseModifierField(field string) (shift, alt, ctrl bool, eventType int) {
	eventType = 1
	if field == "" {
		return false, false, false, eventType
	}
	modStr := field
	if colon := strings.IndexByte(field, ':'); colon >= 0 {
		modStr = field[:colon]
		evStr := field[colon+1:]
		if nextColon := strings.IndexByte(evStr, ':'); nextColon >= 0 {
			evStr = evStr[:nextColon]
		}
		if evStr != "" {
			if ev, err := strconv.Atoi(evStr); err == nil && ev > 0 {
				eventType = ev
			}
		}
	}
	if modStr == "" {
		return false, false, false, eventType
	}
	mod, err := strconv.Atoi(modStr)
	if err != nil || mod <= 1 {
		return false, false, false, eventType
	}
	// Mask off CapsLock (64) and NumLock (128) bits before extracting Shift/Alt/Ctrl.
	m := max(0, mod-1) & 0x3F
	return (m & 1) != 0, (m & 2) != 0, (m & 4) != 0, eventType
}

// StartInputReader reads raw terminal bytes from r and emits decoded InputEvents
// until ctx is canceled or r reaches EOF. Standalone ESC keys are flushed after 25ms.
func StartInputReader(ctx context.Context, r io.Reader) <-chan InputEvent {
	out := make(chan InputEvent, 64)
	chunkCh := make(chan []byte, 32)

	go func() {
		defer close(chunkCh)
		var buf [512]byte
		for {
			n, err := r.Read(buf[:])
			if n > 0 {
				cp := make([]byte, n)
				copy(cp, buf[:n])
				select {
				case chunkCh <- cp:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	go func() {
		defer close(out)
		var pending []byte
		var escTimer *time.Timer
		var escTimerCh <-chan time.Time

		stopTimer := func() {
			if escTimer != nil {
				if !escTimer.Stop() {
					select {
					case <-escTimer.C:
					default:
					}
				}
				escTimerCh = nil
			}
		}
		defer stopTimer()

		emitAll := func(evs []InputEvent) bool {
			for _, ev := range evs {
				select {
				case out <- ev:
				case <-ctx.Done():
					return false
				}
			}
			return true
		}

		for {
			select {
			case <-ctx.Done():
				return
			case chunk, ok := <-chunkCh:
				stopTimer()
				if !ok {
					if len(pending) > 0 {
						evs, _ := ParseEvents(pending, true)
						_ = emitAll(evs)
					}
					return
				}
				pending = append(pending, chunk...)
				evs, rem := ParseEvents(pending, false)
				pending = append(pending[:0], rem...)
				if !emitAll(evs) {
					return
				}
				if len(pending) > 0 {
					if escTimer == nil {
						escTimer = time.NewTimer(25 * time.Millisecond)
					} else {
						escTimer.Reset(25 * time.Millisecond)
					}
					escTimerCh = escTimer.C
				}
			case <-escTimerCh:
				escTimerCh = nil
				if len(pending) > 0 {
					evs, _ := ParseEvents(pending, true)
					pending = pending[:0]
					if !emitAll(evs) {
						return
					}
				}
			}
		}
	}()

	return out
}
