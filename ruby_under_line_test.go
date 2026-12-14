package onerender

import (
	"math"
	"testing"
)

// A line whose ruby has an annotation under it is only as tall as the base's
// em box and the annotation's font size need from the top of the line when
// another line follows: the annotation overflows into the next line, whatever
// the line height. Only a last line grows to hold the annotation (CSS Ruby 1
// section 4; sizes observed in browsers for 20px text on a 24px line).
func TestRubyUnderLineHeights(t *testing.T) {
	for _, fam := range []string{"Liberation Sans", "Ahem"} {
		p := newTestPage(t, `<style>div{font:20px/24px `+fam+`;margin:0;width:300px}ruby{ruby-position:under}</style><body style="margin:0"><div id=a><ruby>xyz<rt>XYZ</rt></ruby><br><span id=n>def</span></div><div id=b><ruby>xyz<rt>XYZ</rt></ruby></div>`, 400, 300)
		if r := rectOf(t, p, "a"); r.H != 54 {
			t.Errorf("%s: lines of 30 and 24 make %v high, want 54", fam, r.H)
		}
		if fam == "Liberation Sans" {
			if r := rectOf(t, p, "b"); math.Abs(r.H-33) > 1 {
				t.Errorf("%s: a last line holding its annotation is %v high, want 33 within a pixel", fam, r.H)
			}
		}
	}
}

// The font shorthand on an annotation sets its size and line height, so the
// annotation is not given the default half size, and a last line grows to hold
// it (CSS Ruby 1 section 3.1; observed in browsers: 56px for a 16px/32px line
// with a 32px annotation under it).
func TestRubyAnnotationFontShorthand(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><style>.c{font:16px/32px Liberation Serif;white-space:pre}.c rt{font:32px/32px Liberation Sans}ruby{ruby-position:under}</style><body style="margin:0"><div class=c id=a><ruby>Line<rt id=t>X</rt></ruby></div>`, 400, 300)
	if r := rectOf(t, p, "t"); r.H < 35 {
		t.Errorf("annotation with font: 32px is %v high, want about 36", r.H)
	}
	if r := rectOf(t, p, "a"); math.Abs(r.H-56) > 1 {
		t.Errorf("line holding it is %v high, want 56 within a pixel", r.H)
	}
}
