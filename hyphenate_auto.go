package onerender

import (
	"bytes"
	"unicode"
	"unicode/utf8"

	"recursiveai.org/go/onepdf/layout/hyphen"
)

// autoHyphens inserts a soft hyphen at every hyphenation point of the words
// of text, for hyphens: auto (CSS Text 4 section 5.1). The points come from
// the patterns of the text's language; a language with no patterns, or an
// empty one, leaves the text alone. A soft hyphen is a break opportunity that
// shows a hyphen only where a line ends, which is what an automatic
// hyphenation break does, so the line breaker needs no second kind of
// opportunity. When m is not nil it is extended, for each byte of the result,
// with the index in text of the byte it came from (an inserted hyphen maps to
// the byte that follows it). A word that goes on in neighbouring text of the
// paragraph (another text node or element) is given as pre, the letters
// before text, and post, the letters after it: its points are those of the
// whole word, and the text gets the ones that fall inside it.
func autoHyphens(dst []byte, text []byte, lang string, m *[]int32, pre, post []byte) []byte {
	h := hyphen.For(lang)
	if h == nil {
		for i := range text {
			dst = append(dst, text[i])
			if m != nil {
				*m = append(*m, int32(i))
			}
		}
		return dst
	}
	put := func(b []byte, from int) {
		dst = append(dst, b...)
		if m != nil {
			for i := range b {
				*m = append(*m, int32(from+i))
			}
		}
	}
	for i := 0; i < len(text); {
		r, n := utf8.DecodeRune(text[i:])
		if !unicode.IsLetter(r) {
			put(text[i:i+n], i)
			i += n
			continue
		}
		// A word is a run of letters with the marks that follow them.
		j := i + n
		for j < len(text) {
			r2, n2 := utf8.DecodeRune(text[j:])
			if !unicode.IsLetter(r2) && !unicode.IsMark(r2) && r2 != 0xAD {
				break
			}
			j += n2
		}
		word := text[i:j]
		full, lead := word, 0
		if i == 0 && len(pre) > 0 {
			full = append(append([]byte(nil), pre...), full...)
			lead = utf8.RuneCount(pre)
		}
		if j == len(text) && len(post) > 0 {
			full = append(append([]byte(nil), full...), post...)
		}
		var pts []int
		if !bytes.Contains(full, []byte{0xC2, 0xAD}) {
			// A word with a soft hyphen of its own has the author's break
			// points only (CSS Text 4 section 5.1).
			pts = h.Breaks(string(full))
		}
		k, at := 0, lead
		for k < len(pts) && pts[k] < lead {
			k++
		}
		for o := 0; o < len(word); {
			if k < len(pts) && pts[k] == at {
				dst = append(dst, 0xC2, 0xAD)
				if m != nil {
					*m = append(*m, int32(i+o), int32(i+o))
				}
				k++
			}
			_, w := utf8.DecodeRune(word[o:])
			put(word[o:o+w], i+o)
			o += w
			at++
		}
		i = j
	}
	return dst
}

// hyphensAuto reports whether a style asks for automatic hyphenation of text
// in a language there are patterns for.
func hyphensAuto(st *Style) bool {
	return st != nil && st.Hyphens == HyphensAuto && st.Lang != "" && hyphen.For(st.Lang) != nil
}

// wordBefore returns the letters at the end of the paragraph text so far that
// a word in the text after them goes on from (at most 64 bytes).
func wordBefore(ps []byte) []byte {
	i := len(ps)
	for i > 0 && len(ps)-i < 64 {
		r, n := utf8.DecodeLastRune(ps[:i])
		if !unicode.IsLetter(r) && !unicode.IsMark(r) {
			break
		}
		i -= n
	}
	return ps[i:]
}

// wordAfter collects the letters that follow the box being built in the
// paragraph: the rest of the open boxes' children, descending into inline
// boxes and stopping at anything else (at most 64 bytes).
func wordAfter(stack []inlineFrame) []byte {
	var out []byte
	var walk func(bx *Box, from, depth int) bool
	walk = func(bx *Box, from, depth int) bool {
		for k := from; k < len(bx.Children); k++ {
			c := bx.Children[k]
			switch {
			case c.OutOfFlow:
				continue
			case c.Kind == BoxText:
				for _, r := range c.Text {
					if !unicode.IsLetter(r) && !unicode.IsMark(r) {
						return false
					}
					out = utf8.AppendRune(out, r)
				}
			case c.Kind == BoxInline && !c.Atomic && depth < 8:
				if !walk(c, 0, depth+1) {
					return false
				}
			default:
				return false
			}
			if len(out) >= 64 {
				return false
			}
		}
		return true
	}
	for si := len(stack) - 1; si >= 0; si-- {
		if !walk(stack[si].box, stack[si].i, 0) {
			break
		}
	}
	return out
}

// inlineFrame is one open box of a paragraph walk and the index of its next child.
type inlineFrame struct {
	box *Box
	i   int
}

// HyphenationPoints returns the places in word where hyphens: auto may break
// it, for the language tag (such as "en-US"): each value i, increasing, means a
// hyphen may follow the first i letters (counted in code points). The points
// are those of the hyphenation patterns for the language, with the minimum
// letters before and after a break the patterns' language asks for (CSS Text
// 3 section 5.4). It returns nil for a language without patterns, for an
// empty tag and for words too short to break.
func HyphenationPoints(word, language string) []int {
	if language == "" {
		return nil
	}
	h := hyphen.For(language)
	if h == nil {
		return nil
	}
	return h.Breaks(word)
}
