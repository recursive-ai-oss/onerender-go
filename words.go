package onerender

import (
	"sort"
	"unicode"
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

// Words, for double click and for moving and deleting by word, are the
// segments of UAX 29 with one change observed in browsers: a full stop or a
// colon joins nothing but digits, so "name@example.com" ends in the word
// "com" while "3.14" stays whole.
//
// Text in scripts written without spaces is split as UAX 29 splits it, mostly
// character by character: browsers use dictionaries there, which this engine
// does not carry.

// wordBounds returns the word boundaries of s in UTF-16 offsets, from 0 to
// the length of s.
func wordBounds(s string) []int {
	out := []int{0}
	done, units := 0, 0 // s[:done] is units UTF-16 code units long
	add := func(b int) {
		if b <= done || b > len(s) {
			return
		}
		units += utf16Len(s[done:b])
		done = b
		out = append(out, units)
	}
	// dot is the byte offset just past a splitting full stop or colon that
	// still needs its boundary, or 0.
	dot, at := 0, 0
	cut := func(limit int) {
		for ; at < limit; at++ {
			r, n := utf8.DecodeRuneInString(s[at:])
			if isWordDot(r) && !(digitBefore(s, at) && digitAfter(s, at+n)) {
				if dot != 0 {
					add(dot)
				}
				add(at)
				dot = at + n
			}
			at += n - 1
		}
	}
	for b := range onefont.WordBreaks(s) {
		cut(b)
		if dot != 0 && dot <= b {
			add(dot)
			dot = 0
		}
		add(b)
	}
	cut(len(s))
	add(dot)
	add(len(s))
	return out
}

// isWordDot reports whether r is one of the full stops and colons that do not
// join letters: . ： ﹕ : and the fullwidth full stop.
func isWordDot(r rune) bool {
	switch r {
	case '.', ':', '\uFF0E', '\uFF1A', '\uFE55':
		return true
	}
	return false
}

// digitBefore and digitAfter look past the marks and format characters that
// belong to the character they follow.
func digitBefore(s string, i int) bool {
	for i > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:i])
		if !unicode.In(r, unicode.Mark, unicode.Cf) {
			return unicode.IsDigit(r)
		}
		i -= n
	}
	return false
}

func digitAfter(s string, i int) bool {
	for i < len(s) {
		r, n := utf8.DecodeRuneInString(s[i:])
		if !unicode.In(r, unicode.Mark, unicode.Cf) {
			return unicode.IsDigit(r)
		}
		i += n
	}
	return false
}

// wordAt returns the segment a double click at off selects: the word, run of
// spaces or single other character that starts at or contains off. At the end
// of s it is empty.
func wordAt(s string, off int) (int, int) {
	bs := wordBounds(s)
	n := bs[len(bs)-1]
	if off >= n {
		return n, n
	}
	i := 0
	for i+1 < len(bs) && bs[i+1] <= off {
		i++
	}
	return bs[i], bs[i+1]
}

// Moving and deleting by word (Control with an arrow, Backspace or Delete)
// stops at the ends of the same segments going forward and at their starts
// going back, as observed in browsers: white space is passed over, and a run
// of punctuation and symbols is one stop.

// wordRight returns the next such stop after off, or the length of s.
func wordRight(s string, off int) int {
	rs, bs := utf16Runes(s), wordBounds(s)
	for k := 1; k < len(bs); k++ {
		if bs[k] > off && !unicode.IsSpace(rs[rs.indexOf(bs[k-1])].r) && !rs.joinsPunct(bs[k]) {
			return bs[k]
		}
	}
	return bs[len(bs)-1]
}

// wordLeft returns the stop before off, or 0.
func wordLeft(s string, off int) int {
	rs, bs := utf16Runes(s), wordBounds(s)
	for k := len(bs) - 2; k >= 0; k-- {
		if bs[k] < off && !unicode.IsSpace(rs[rs.indexOf(bs[k])].r) && !rs.joinsPunct(bs[k]) {
			return bs[k]
		}
	}
	return 0
}

// indexOf is runeIndexAt by binary search.
func (l runeList) indexOf(off int) int {
	return sort.Search(len(l), func(i int) bool { return l[i].off >= off })
}

// joinsPunct reports whether punctuation or symbols stand on both sides of a
// boundary, looking past the marks of the one before it.
func (l runeList) joinsPunct(off int) bool {
	i := l.indexOf(off)
	if i <= 0 || i >= len(l) || !isPunct(l[i].r) {
		return false
	}
	for i--; i > 0 && unicode.In(l[i].r, unicode.Mark, unicode.Cf); i-- {
	}
	return isPunct(l[i].r)
}

func isPunct(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }
