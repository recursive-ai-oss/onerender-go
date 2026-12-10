package onerender

import "unicode"

// Word boundaries of an editing host: a run of punctuation is a word of its
// own, so Control+Right stops before a comma and again after it.

func isHostSpace(r rune) bool { return unicode.IsSpace(r) }

// hostWordEnd returns the end of the word after off.
func hostWordEnd(s string, off int) int {
	rs := utf16Runes(s)
	i := runeIndexAt(rs, off)
	for i < len(rs) && isHostSpace(rs[i].r) {
		i++
	}
	if i < len(rs) {
		word := isWordRune(rs[i].r)
		for i < len(rs) && !isHostSpace(rs[i].r) && isWordRune(rs[i].r) == word {
			i++
		}
	}
	return rs.offsetOf(i)
}

// hostWordStart returns the start of the word before off.
func hostWordStart(s string, off int) int {
	rs := utf16Runes(s)
	i := runeIndexAt(rs, off)
	for i > 0 && isHostSpace(rs[i-1].r) {
		i--
	}
	if i > 0 {
		word := isWordRune(rs[i-1].r)
		for i > 0 && !isHostSpace(rs[i-1].r) && isWordRune(rs[i-1].r) == word {
			i--
		}
	}
	return rs.offsetOf(i)
}

// pastWrapSpace moves an End that stopped before the space a line wrapped at
// to the position after it, which browsers show at the start of the next line.
func (p *Page) pastWrapSpace(to TextPosition, cur Rect) TextPosition {
	t := p.tree
	if !t.valid(to.Node) || t.Kind(to.Node) != NodeText {
		return to
	}
	d := t.Text(to.Node)
	rs := utf16Runes(d)
	i := runeIndexAt(rs, to.Offset)
	if i >= len(rs) || rs[i].r != ' ' {
		return to
	}
	nx := TextPosition{to.Node, rs.offsetOf(i + 1)}
	if r, ok := p.caretRect(nx); ok && r.Y > cur.Y+cur.H/2 {
		return nx
	}
	return to
}
