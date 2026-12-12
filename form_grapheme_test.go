package onerender

import (
	"math/rand"
	"strings"
	"testing"
)

// TestGraphemeNeighboursEqualBounds compares the boundaries found around an
// offset with the ones the segmentation of the whole text gives, for text
// that mixes plain letters with combining marks, emoji sequences, flags,
// Hangul, line ends and surrogate pairs.
func TestGraphemeNeighboursEqualBounds(t *testing.T) {
	pieces := []string{"a", "b", " ", "\n", "\r\n", "\r", "e\u0301", "\u00e9", "\U0001F600", "\U0001F468\u200d\U0001F469\u200d\U0001F467", "\U0001F1E9\U0001F1EA", "\U0001F1EB\U0001F1F7\U0001F1EC",
		"\u1100\u1161\u11a8", "\uac00", "\u4e2d", "\u0915\u094d\u0937", "\u0627\u064e", "x\u200d", "\t", ".", "\u2028"}
	r := rand.New(rand.NewSource(3))
	for iter := 0; iter < 400; iter++ {
		var sb strings.Builder
		for n := r.Intn(40); n > 0; n-- {
			sb.WriteString(pieces[r.Intn(len(pieces))])
		}
		s := sb.String()
		bs := graphemeBounds(s)
		n := utf16Len(s)
		for off := 0; off <= n; off++ {
			wantPrev, wantNext := prevBound(bs, off), nextBound(bs, off, n)
			gotPrev, gotNext := graphemeNeighbours(s, off, n)
			if gotPrev != wantPrev || gotNext != wantNext {
				t.Fatalf("%q at %d: got (%d, %d), want (%d, %d)", s, off, gotPrev, gotNext, wantPrev, wantNext)
			}
		}
	}
}
