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
