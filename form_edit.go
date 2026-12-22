package onerender

import (
	"unicode"
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

// editState is one entry of a control's undo history.
type editState struct {
	value      string
	selA, selF int
	// afterA and afterF are the selection the edit left, kept on an undo
	// entry so a redo can restore it; hasAfter is false until the edit ran.
	afterA, afterF int
	hasAfter       bool
}

// composition is the open input-method composition of a text control.
type composition struct {
	at    int // UTF-16 offset of the composition in the value
	text  string
	caret int // UTF-16 offset of the caret inside text
	// targetStart and targetEnd are the clause the input method is converting,
	// as UTF-16 offsets inside text; equal when it names none.
	targetStart, targetEnd int
}

const (
	maxUndoEntries = 2048
	maxUndoChars   = 1 << 20
)

// selRange returns the selection as start and end offsets.
func (c *ctl) selRange() (int, int) {
	if c.selA <= c.selF {
		return c.selA, c.selF
	}
	return c.selF, c.selA
}

func (c *ctl) setSel(a, f int) {
	n := utf16Len(c.value)
	if a < 0 {
		a = 0
	}
	if f < 0 {
		f = 0
	}
	if a > n {
		a = n
	}
	if f > n {
		f = n
	}
	c.selA, c.selF = a, f
}

// reported is the value a script reads: a number field reports "" while its
// text is not a valid number (HTML Standard section 4.10.5.1.12).
func (c *ctl) reported() string {
	if c.kind == ckText && c.typ == "number" {
		return sanitizeText("number", c.value)
	}
	return c.value
}

// pushUndo records the state before an edit; runs of one kind of edit share
// an entry.
func (c *ctl) pushUndo(kind string) {
	if kind != "" && c.lastEdit == kind {
		return
	}
	c.lastEdit = kind
	total := 0
	for _, e := range c.undo {
		total += len(e.value)
	}
	if len(c.undo) >= maxUndoEntries || total+len(c.value) > maxUndoChars {
		c.undo = c.undo[1:]
	}
	c.undo = append(c.undo, editState{value: c.value, selA: c.selA, selF: c.selF})
	c.redo = c.redo[:0]
}

// noteAfter records the selection an edit left on the newest undo entry.
func (c *ctl) noteAfter() {
	if n := len(c.undo); n > 0 {
		e := &c.undo[n-1]
		e.afterA, e.afterF, e.hasAfter = c.selA, c.selF, true
	}
}

// graphemeBefore and graphemeAfter return the offsets (UTF-16) of the
// grapheme cluster boundaries next to off.
func graphemeBounds(s string) []int {
	out, _ := graphemeBoundsScan(s)
	return out
}

// graphemeBoundsScan is graphemeBounds that also returns how many bytes it
// counted UTF-16 units over, which stays the length of s however many
// boundaries there are.
func graphemeBoundsScan(s string) ([]int, int) {
	var out []int
	scanned := 0
	// The breaks come in increasing order, so the UTF-16 count advances over
	// the bytes between two of them rather than from the start each time.
	prev, units := 0, 0
	for b := range onefont.GraphemeBreaks(s) {
		b = min(b, len(s))
		if b >= prev {
			units += utf16Len(s[prev:b])
			scanned += b - prev
			prev = b
		} else {
			units, prev = unitOffset(s, b), b
			scanned += b
		}
		out = append(out, units)
	}
	if len(out) == 0 || out[0] != 0 {
		out = append([]int{0}, out...)
	}
	return out, scanned
}

// graphemeNeighbours returns the grapheme cluster boundaries next to off (a
// UTF-16 offset in s whose length is end units): the greatest one before off
// (0 when none) and the smallest one after it (end when none). They are the
// answers of prevBound and nextBound over graphemeBounds(s), found by
// segmenting only the text around off: between two ASCII characters, other
// than a carriage return and a line feed, there is always a boundary, so the
// text between the nearest such places on each side holds all the context
// the boundaries next to off depend on.
func graphemeNeighbours(s string, off, end int) (prev, next int) {
	bo, us := unitToByte(s, off)
	mid := us != off
	joined := func(q int) bool { // no boundary is certain between s[q-1] and s[q]
		return !(s[q-1] < 0x80 && s[q] < 0x80) || s[q-1] == '\r' && s[q] == '\n'
	}
	q0 := bo
	for q0 > 0 {
		q0--
		if q0 == 0 || !joined(q0) {
			break
		}
	}
	q1 := bo + 1
	for q1 < len(s) && joined(q1) {
		q1++
	}
	q1 = min(q1, len(s))
	unit := func(b int) int {
		if b >= bo {
			return us + utf16Len(s[bo:b])
		}
		return us - utf16Len(s[b:bo])
	}
	prev, next = 0, end
	consider := func(b int) {
		switch {
		case b < bo || mid && b == bo:
			prev = unit(b)
		case b > bo:
			next = unit(b)
		}
	}
	consider(q0)
	done := false
	for b := range onefont.GraphemeBreaks(s[q0:q1]) {
		b = min(b, q1-q0) + q0
		consider(b)
		if b > bo {
			done = true
			break
		}
	}
	if !done && q1 > bo {
		next = unit(q1)
	}
	return prev, next
}

// unitToByte returns the byte offset of the character that holds the UTF-16
// offset off in s, and the offset of that character (off, or one less in the
// middle of a surrogate pair). An offset past the end gives len(s).
func unitToByte(s string, off int) (b, units int) {
	for b < len(s) && units < off {
		if c := s[b]; c < 0x80 {
			b++
			units++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[b:])
		w := 1
		if r >= 0x10000 {
			w = 2
		}
		if units+w > off {
			return b, units
		}
		b += n
		units += w
	}
	return b, units
}

func prevBound(bs []int, off int) int {
	r := 0
	for _, b := range bs {
		if b >= off {
			break
		}
		r = b
	}
	return r
}

func nextBound(bs []int, off, end int) int {
	for _, b := range bs {
		if b > off {
			return b
		}
	}
	return end
}

// wordBounds returns the word boundaries of s in UTF-16 offsets.
func wordBounds(s string) []int {
	out := []int{0}
	for b := range onefont.WordBreaks(s) {
		out = append(out, unitOffset(s, b))
	}
	return out
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || unicode.IsMark(r)
}

// wordStartBefore returns the start of the word before off (Control+Left).
func wordStartBefore(s string, off int) int {
	rs := utf16Runes(s)
	i := runeIndexAt(rs, off)
	for i > 0 && !isWordRune(rs[i-1].r) {
		i--
	}
	for i > 0 && isWordRune(rs[i-1].r) {
		i--
	}
	return rs.offsetOf(i)
}

// wordEndAfter returns the end of the word after off (Control+Right, as on
// Linux: the caret lands at the end of the word).
func wordEndAfter(s string, off int) int {
	rs := utf16Runes(s)
	i := runeIndexAt(rs, off)
	for i < len(rs) && !isWordRune(rs[i].r) {
		i++
	}
	for i < len(rs) && isWordRune(rs[i].r) {
		i++
	}
	return rs.offsetOf(i)
}

type runeAt struct {
	r   rune
	off int // UTF-16 offset of the rune
}

type runeList []runeAt

func utf16Runes(s string) runeList {
	var out runeList
	off := 0
	for _, r := range s {
		out = append(out, runeAt{r, off})
		if r >= 0x10000 {
			off += 2
		} else {
			off++
		}
	}
	return out
}

func (l runeList) offsetOf(i int) int {
	if i < len(l) {
		return l[i].off
	}
	if len(l) == 0 {
		return 0
	}
	last := l[len(l)-1]
	if last.r >= 0x10000 {
		return last.off + 2
	}
	return last.off + 1
}

func runeIndexAt(l runeList, off int) int {
	for i, r := range l {
		if r.off >= off {
			return i
		}
	}
	return len(l)
}

// wordAt returns the word (or the run of spaces, or the single other
// character) containing off (double click).
func wordAt(s string, off int) (int, int) {
	bs := wordBounds(s)
	n := utf16Len(s)
	if n == 0 {
		return 0, 0
	}
	start, end := 0, n
	for i, b := range bs {
		if b <= off {
			start = b
			if i+1 < len(bs) {
				end = bs[i+1]
			} else {
				end = n
			}
		}
	}
	if end <= start || off > end {
		return start, n
	}
	if off == end && end < n {
		// at a boundary the following word is chosen
		for i, b := range bs {
			if b == end && i+1 < len(bs) {
				return b, bs[i+1]
			}
		}
	}
	return start, end
}

// lineBounds returns the logical line of the value containing off, without
// its newline.
func lineBounds(s string, off int) (int, int) {
	rs := utf16Runes(s)
	i := runeIndexAt(rs, off)
	a := i
	for a > 0 && rs[a-1].r != '\n' {
		a--
	}
	b := i
	for b < len(rs) && rs[b].r != '\n' {
		b++
	}
	return rs.offsetOf(a), rs.offsetOf(b)
}

// truncateUnits shortens s to at most n UTF-16 units without splitting a
// surrogate pair.
func truncateUnits(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if utf16Len(s) <= n {
		return s
	}
	return s[:byteOffset(s, n)]
}

// numberChar reports whether a character may be typed into a number field
// (observed in browsers: digits, a point, signs and e).
func numberChar(r rune) bool {
	return r >= '0' && r <= '9' || r == '.' || r == '-' || r == '+' || r == 'e' || r == 'E'
}

// filterInsert shapes text for insertion into a control: newlines are
// dropped from a single-line field, a number field takes only its
// characters.
func (c *ctl) filterInsert(text string) string {
	text = normalizeNewlines(text)
	if c.kind == ckText {
		text = stripNewlines(text)
		if c.typ == "number" {
			out := make([]rune, 0, len(text))
			for _, r := range text {
				if numberChar(r) {
					out = append(out, r)
				}
			}
			text = string(out)
		}
	}
	return text
}

// numberPrefixValid reports whether s could grow into a number: an optional
// sign, digits with at most one point, then at most one exponent with its own
// optional sign. A typed character that would break this is dropped
// (observed in browsers).
func numberPrefixValid(s string) bool {
	i, n := 0, len(s)
	if i < n && (s[i] == '-' || s[i] == '+') {
		i++
	}
	for i < n && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i < n && s[i] == '.' {
		i++
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	if i < n && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < n && (s[i] == '-' || s[i] == '+') {
			i++
		}
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	return i == n
}

// IsComposing reports whether a text control has an input method composition in
// progress.
func (p *Page) IsComposing(id NodeID) bool {
	c := p.control(id)
	return c != nil && c.comp != nil
}

// PreeditRange returns where the composition string of a text control sits in its
// value, as an offset and a length in UTF-16 units. ok is false when nothing
// is being composed.
func (p *Page) PreeditRange(id NodeID) (start, length int, ok bool) {
	c := p.control(id)
	if c == nil || c.comp == nil {
		return 0, 0, false
	}
	return c.comp.at, utf16Len(c.comp.text), true
}

// CommittedValue returns the text of a control without the composition string
// that is being composed in it. [ElementState.Value] includes the composition,
// as the value of a text control in a browser does while composing.
func (p *Page) CommittedValue(id NodeID) string {
	p.refreshControls()
	c := p.control(id)
	if c == nil {
		return ""
	}
	return c.reported()
}
