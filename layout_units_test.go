package onerender

import (
	"math"
	"testing"
)

// A length in ch keeps the font's whole advance, so twice a length is exactly
// the length of twice the number: the cascade's six-digit text must not be
// what layout reads.
func TestRelativeLengthsKeepFullPrecision(t *testing.T) {
	p := newTestPage(t, `<!doctype html><body style="margin:0;font:15px/1 monospace">`+
		`<div id=a style="height:4ch"></div><div id=b style="height:2ch"></div>`, 800, 600)
	a, b := rectOf(t, p, "a").H, rectOf(t, p, "b").H
	if a != 2*b {
		t.Errorf("4ch = %v, 2ch = %v: want exactly twice", a, b)
	}
}

// Layout units are 1/64 px and measured text widths round up to one: a box
// shrunk to its text is a whole number of them wide, so the tracks, lines and
// siblings built from the same widths add up.
func TestShrunkBoxWidthRoundsUpToLayoutUnit(t *testing.T) {
	p := newTestPage(t, `<!doctype html><body style="margin:0;font:12px/1 serif">`+
		`<span id=a style="display:inline-block">A</span>`+
		`<div style="display:grid;width:max-content"><span id=b>A</span></div>`, 800, 600)
	for _, id := range []string{"a", "b"} {
		w := rectOf(t, p, id).W
		if f := w * 64; math.Abs(f-math.Round(f)) > 1e-9 {
			t.Errorf("#%s is %v wide, not a whole number of 1/64 px", id, w)
		}
	}
}
