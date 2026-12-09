package onerender

import (
	"bytes"
	"unicode"
	"unicode/utf8"
)

// letterSpaced reports whether the cluster at paragraph offset cl takes
// letter-spacing after it. Cursive letters keep their connections, and a
// preserved line break or a bidi control ends a line or has no width.
func letterSpaced(ps []byte, cl int) bool {
	if cl < 0 || cl >= len(ps) {
		return false
	}
	r, _ := utf8.DecodeRune(ps[cl:])
	return !isCursive(r) && r != '\n' && !isBidiControlRune(r)
}

// spacingAtEdges makes letter-spacing apply only between characters that are
// both inside the element that specifies it (CSS Text 4 section 8.2): the
// space after the last character of a text run belongs to the nearest
// element holding that character and the next one, so a character that ends
// an element takes the spacing of the common ancestor instead of its own.
func (c *layoutCtx) spacingAtEdges(pa *para) {
	for i := range pa.items {
		it := &pa.items[i]
		if it.kind != itText || len(it.pieces) == 0 {
			continue
		}
		if combineActive(it.st) && it.st.TextCombine == TextCombineUprightAll {
			// Combined text is one cell and takes no letter-spacing.
			continue
		}
		if it.st.LetterSpacing != 0 {
			beforeBreaks(pa, it)
		}
		j := i + 1
		for j < len(pa.items) && (pa.items[j].kind == itOpen || pa.items[j].kind == itClose) {
			j++
		}
		if j >= len(pa.items) || pa.items[j].kind != itText && pa.items[j].kind != itBreak {
			continue
		}
		own, want := it.st.LetterSpacing, 0.0
		if nx := pa.items[j].s; pa.items[j].kind == itBreak || nx < len(pa.ps) && pa.ps[nx] == '\n' {
			// A preserved line break ends the line: nothing is added before it.
		} else if c.inMarker(it.box, nil) {
			// A marker is its own unit: no spacing separates it from the
			// content that follows, whether the marker sets the spacing or
			// inherits it from the list item.
		} else if pa.items[j].parent == it.parent {
			continue
		} else {
			x, y := it.parent, pa.items[j].parent
			for x != y {
				if x > y {
					x = pa.items[x].parent
				} else {
					y = pa.items[y].parent
				}
			}
			want = pa.rootLS
			if x >= 0 {
				want = pa.items[x].st.LetterSpacing
			}
		}
		if own == want {
			continue
		}
		// The last piece in logical order carries the last cluster.
		p := it.pieces[0]
		for _, q := range it.pieces {
			if q.e > p.e {
				p = q
			}
		}
		last, at := int32(-1), -1
		for g, cl := range p.cl {
			if cl > last {
				last, at = cl, g
			}
		}
		if at < 0 {
			continue
		}
		// Spacing sits on the first glyph of the cluster in visual order.
		for g, cl := range p.cl {
			if cl == last {
				at = g
				break
			}
		}
		if !letterSpaced(pa.ps, int(last)) {
			continue
		}
		p.adv[at] += want - own
		it.lsEnd, it.lsEndSet = want, true
		buildCuts(p)
	}
}

// spacingTrail records the letter-spacing after the last character of a text
// atom as trailing width: a line that ends there does not carry it (CSS Text
// 3 section 8.2: no spacing is added at the end of a line).
func (c *layoutCtx) spacingTrail(pa *para, it *item, a *atom) {
	if a.kind != aText || a.p == nil || a.e <= a.s || it.st == nil || a.allSpace || a.trail != 0 {
		return
	}
	ls := it.st.LetterSpacing
	if ls == 0 || combineActive(it.st) && it.st.TextCombine == TextCombineUprightAll {
		return
	}
	if a.e == it.e && it.lsEndSet {
		ls = it.lsEnd
	}
	_, n := utf8.DecodeLastRune(pa.ps[a.s:a.e])
	o := a.e - n
	if !letterSpaced(pa.ps, o) {
		return
	}
	a.trail = ls
}

// beforeBreaks takes the letter-spacing off every character of the text item
// that a preserved line break follows inside the item: the character ends its
// line, where nothing is added (CSS Text 3 section 8.2).
func beforeBreaks(pa *para, it *item) {
	if bytes.IndexByte(pa.ps[it.s:it.e], '\n') < 0 {
		return
	}
	for _, p := range it.pieces {
		changed := false
		for g, cl := range p.cl {
			if int(cl) < it.s || int(cl) >= it.e || g > 0 && p.cl[g-1] == cl {
				continue
			}
			_, n := utf8.DecodeRune(pa.ps[cl:])
			if nx := int(cl) + n; nx < it.e && pa.ps[nx] == '\n' && letterSpaced(pa.ps, int(cl)) {
				p.adv[g] -= it.st.LetterSpacing
				changed = true
			}
		}
		if changed {
			buildCuts(p)
		}
	}
}

// extendsCluster reports whether the text starts with a combining mark or a
// joiner or variation selector, which belong to the character before them.
func extendsCluster(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	r, _ := utf8.DecodeRune(b)
	return r >= 0x300 && (unicode.Is(unicode.M, r) || r == 0x200D || r >= 0xFE00 && r <= 0xFE0F)
}
