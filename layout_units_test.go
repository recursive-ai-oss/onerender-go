package onerender

import (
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
