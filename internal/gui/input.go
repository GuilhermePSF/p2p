package gui

import (
	"strings"
)

// textEditor tracks a single-line cursor and selection range using rune indices.
// When anchor == cursor, no text is selected.
type textEditor struct {
	cursor int
	anchor int
}

func (e *textEditor) clamp(n int) {
	if e.cursor < 0 {
		e.cursor = 0
	} else if e.cursor > n {
		e.cursor = n
	}
	if e.anchor < 0 {
		e.anchor = 0
	} else if e.anchor > n {
		e.anchor = n
	}
}

func (e *textEditor) hasSelection() bool {
	return e.anchor != e.cursor
}

func (e *textEditor) selRange(n int) (start, end int) {
	e.clamp(n)
	if e.anchor <= e.cursor {
		return e.anchor, e.cursor
	}
	return e.cursor, e.anchor
}

func (e *textEditor) selectAll(n int) {
	e.anchor = 0
	e.cursor = n
}

func (e *textEditor) setCaret(pos, n int) {
	e.cursor = pos
	e.anchor = pos
	e.clamp(n)
}

func (e *textEditor) moveTo(pos, n int, extend bool) {
	e.cursor = pos
	e.clamp(n)
	if !extend {
		e.anchor = e.cursor
	}
}

func (e *textEditor) moveLeft(n int, extend bool) {
	e.clamp(n)
	if !extend && e.hasSelection() {
		start, _ := e.selRange(n)
		e.setCaret(start, n)
		return
	}
	e.moveTo(e.cursor-1, n, extend)
}

func (e *textEditor) moveRight(n int, extend bool) {
	e.clamp(n)
	if !extend && e.hasSelection() {
		_, end := e.selRange(n)
		e.setCaret(end, n)
		return
	}
	e.moveTo(e.cursor+1, n, extend)
}

func isWordSep(r rune) bool {
	return r == '-' || r == '_' || r == ' '
}

func (e *textEditor) moveWordLeft(s string, extend bool) {
	r := []rune(s)
	n := len(r)
	e.clamp(n)
	pos := e.cursor
	for pos > 0 && isWordSep(r[pos-1]) {
		pos--
	}
	for pos > 0 && !isWordSep(r[pos-1]) {
		pos--
	}
	e.moveTo(pos, n, extend)
}

func (e *textEditor) moveWordRight(s string, extend bool) {
	r := []rune(s)
	n := len(r)
	e.clamp(n)
	pos := e.cursor
	for pos < n && !isWordSep(r[pos]) {
		pos++
	}
	for pos < n && isWordSep(r[pos]) {
		pos++
	}
	e.moveTo(pos, n, extend)
}

func (e *textEditor) selectedText(s string) string {
	r := []rune(s)
	if !e.hasSelection() {
		return s
	}
	start, end := e.selRange(len(r))
	return string(r[start:end])
}

func (e *textEditor) deleteSelection(s string) string {
	r := []rune(s)
	start, end := e.selRange(len(r))
	out := append(append([]rune{}, r[:start]...), r[end:]...)
	e.setCaret(start, len(out))
	return string(out)
}

func (e *textEditor) backspace(s string) string {
	r := []rune(s)
	e.clamp(len(r))
	if e.hasSelection() {
		return e.deleteSelection(s)
	}
	if e.cursor == 0 {
		return s
	}
	out := append(append([]rune{}, r[:e.cursor-1]...), r[e.cursor:]...)
	e.setCaret(e.cursor-1, len(out))
	return string(out)
}

func (e *textEditor) deleteForward(s string) string {
	r := []rune(s)
	e.clamp(len(r))
	if e.hasSelection() {
		return e.deleteSelection(s)
	}
	if e.cursor >= len(r) {
		return s
	}
	out := append(append([]rune{}, r[:e.cursor]...), r[e.cursor+1:]...)
	e.setCaret(e.cursor, len(out))
	return string(out)
}

func (e *textEditor) insertFiltered(s, raw string, maxLen int, allow func(rune) bool) string {
	r := []rune(s)
	start, end := e.selRange(len(r))
	room := maxLen - (len(r) - (end - start))
	if room < 0 {
		room = 0
	}
	var ins []rune
	for _, ch := range raw {
		if len(ins) >= room {
			break
		}
		if allow(ch) {
			ins = append(ins, ch)
		}
	}
	out := make([]rune, 0, len(r)-(end-start)+len(ins))
	out = append(out, r[:start]...)
	out = append(out, ins...)
	out = append(out, r[end:]...)
	e.setCaret(start+len(ins), len(out))
	return string(out)
}

func glyphAdvance(r rune) int {
	if g, ok := pixelFont[r]; ok {
		return len(g[0]) + 1
	}
	return 3
}

// runeOffsetX returns the pixel offset from the start of s to rune index idx.
func runeOffsetX(s string, idx int) int {
	runes := []rune(strings.ToUpper(s))
	if idx > len(runes) {
		idx = len(runes)
	}
	x := 0
	for i := 0; i < idx; i++ {
		x += glyphAdvance(runes[i])
	}
	return x
}

// hitTestRune returns the nearest rune boundary index for pixel x relative to the start of display.
func hitTestRune(display string, relX int) int {
	runes := []rune(strings.ToUpper(display))
	if relX <= 0 || len(runes) == 0 {
		return 0
	}
	x := 0
	for i, r := range runes {
		adv := glyphAdvance(r)
		if relX < x+adv/2 {
			return i
		}
		x += adv
	}
	return len(runes)
}

// visibleWindow returns the slice of display starting at startIdx that fits within maxW pixels
// while keeping cursorIdx visible inside the field.
func visibleWindow(display string, cursorIdx, maxW int) (sliced string, startIdx int) {
	runes := []rune(display)
	if len(runes) == 0 || textWidth(display) <= maxW {
		return display, 0
	}
	if cursorIdx > len(runes) {
		cursorIdx = len(runes)
	}
	if cursorIdx < 0 {
		cursorIdx = 0
	}
	// Grow left from cursorIdx until exceeding maxW, then fill right if space remains.
	start := cursorIdx
	for start > 0 && textWidth(string(runes[start-1:cursorIdx])) <= maxW {
		start--
	}
	end := cursorIdx
	for end < len(runes) && textWidth(string(runes[start:end+1])) <= maxW {
		end++
	}
	return string(runes[start:end]), start
}
