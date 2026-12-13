package onerender

import (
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
// the byte that follows it).
func autoHyphens(dst []byte, text []byte, lang string, m *[]int32) []byte {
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
			if !unicode.IsLetter(r2) && !unicode.IsMark(r2) {
				break
			}
			j += n2
		}
		word := text[i:j]
		pts := h.Breaks(string(word))
		k, at := 0, 0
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
