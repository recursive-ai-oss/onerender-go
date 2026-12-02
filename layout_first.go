package onerender

import (
	"unicode"
	"unicode/utf8"
)

// firstLetterLen returns the byte length of the first letter of a text: the
// punctuation before the first letter or digit, that character and the
// marks that combine with it (CSS Pseudo-Elements 4 section 3.2). It is
// zero when the text has no such character at its start.
func firstLetterLen(b []byte) int {
	i := 0
	for i < len(b) {
		r, n := utf8.DecodeRune(b[i:])
		if !isFirstLetterPunct(r) {
			break
		}
		i += n
	}
	if i >= len(b) {
		return 0
	}
	r, n := utf8.DecodeRune(b[i:])
	if unicode.IsSpace(r) || r == utf8.RuneError || r == '\u00a0' || r == 0xFFFC || isBidiControlRune(r) {
		return 0
	}
	i += n
	for i < len(b) {
		r, n := utf8.DecodeRune(b[i:])
		if !unicode.IsMark(r) {
			break
		}
		i += n
	}
	return i
}

func isBidiControlRune(r rune) bool {
	return r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069
}

func isFirstLetterPunct(r rune) bool {
	return unicode.In(r, unicode.Ps, unicode.Pe, unicode.Pi, unicode.Pf, unicode.Po, unicode.Pd, unicode.Pc)
}

// addFirstLetter splits the first letter off a text and adds it to the
// paragraph as an inline box of its own, or as a float when the
// ::first-letter style floats it. n bytes of the collapsed text starting at
// start are the letter.
func (c *layoutCtx) addFirstLetter(pa *para, ch *Box, st *Style, styleOf func(*Style) *Style, letter *Style, start, n int, collapsible, prevLetter, prevSpace bool, parent int) {
	ls := styleOf(letter)
	end := len(pa.ps)
	if ls.Float != FloatNone && ls.Position != PositionAbsolute && ls.Position != PositionFixed {
		txt := string(pa.ps[start : start+n])
		ts := *ls
		ts.Float, ts.Display = FloatNone, DisplayInline
		fs := *ls
		fs.Display = DisplayBlock
		tb := &Box{Kind: BoxText, Style: &ts, Text: txt}
		fb := &Box{Kind: BoxBlock, Style: &fs, OutOfFlow: true, Children: []*Box{tb}, built: true}
		tb.Parent = fb
		// The letter leaves the paragraph; the rest of the text keeps its
		// place in the node's data through skip.
		copy(pa.ps[start:], pa.ps[start+n:])
		pa.ps = pa.ps[:end-n]
		pa.items = append(pa.items, item{kind: itFloat, box: fb, st: &fs, parent: parent})
		if len(pa.ps) > start {
			pa.items = append(pa.items, item{kind: itText, box: ch, st: st, s: start, e: len(pa.ps), skip: n, collapsible: collapsible, prevLetter: prevLetter, prevSpace: prevSpace, parent: parent})
		}
		return
	}
	ib := &Box{Kind: BoxInline, Style: ls}
	pa.items = append(pa.items, item{kind: itOpen, box: ib, st: ls, startW: edgeStart(ls), parent: parent})
	open := len(pa.items) - 1
	pa.items = append(pa.items, item{kind: itText, box: ch, st: ls, s: start, e: start + n, collapsible: collapsible, prevLetter: prevLetter, prevSpace: prevSpace, parent: open})
	pa.items = append(pa.items, item{kind: itClose, box: ib, st: ls, endW: edgeEnd(ls), parent: parent})
	if end > start+n {
		pa.items = append(pa.items, item{kind: itText, box: ch, st: st, s: start + n, e: end, skip: n, collapsible: collapsible, prevLetter: prevLetter, prevSpace: prevSpace, parent: parent})
	}
}
