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

// A line clamp that stops at a line with an annotation under its ruby finds
// room for the line as a last line would be, so five lines show where six
// would not fit, and the container is as tall as the same five lines are
// without a clamp (CSS Overflow 4 line-clamp, CSS Ruby 1 section 4).
func TestLineClampCountsRubyUnderLastLine(t *testing.T) {
	const rows = "Line 1\nLine 2\nLine 3\nLine 4\n<ruby>Line 5<rt>X</rt></ruby>"
	css := `<!DOCTYPE html><style>.c{font:16px/32px Liberation Serif;white-space:pre;margin:0}.c rt{font:32px/32px Liberation Sans}ruby{ruby-position:under}</style><body style="margin:0">`
	p := newTestPage(t, css+`<div class=c id=a>`+rows+`</div><div class=c id=b style="line-clamp:auto;max-height:6lh">`+rows+"\nLine 6</div>", 400, 600)
	a, b := rectOf(t, p, "a"), rectOf(t, p, "b")
	if math.Abs(a.H-b.H) > 0.5 {
		t.Errorf("clamped container is %v high, the five lines alone %v", b.H, a.H)
	}
}

// A clamp stopping at the third line, which holds a ruby whose annotation is
// itself ruby, leaves the container as tall as the three lines alone.
func TestLineClampStopsAtNestedRuby(t *testing.T) {
	css := `<!DOCTYPE html><style>.c{font:16px/32px Liberation Serif;white-space:pre-wrap;margin:0}ruby{ruby-position:under}.u{ruby-position:under}</style><body style="margin:0">`
	l1, l2 := "<ruby>A<rt>a</rt></ruby>\n", `<span class=u><ruby>B<rt>b</rt></ruby></span>`+"\n"
	l3 := "<ruby>C<rt><ruby>c<rt>cc</rt></ruby></rt></ruby>"
	p := newTestPage(t, css+`<div class=c id=a style="line-clamp:3">`+l1+l2+l3+"\nD\nE</div><div class=c id=b>"+l1+l2+l3+"</div>", 400, 600)
	if a, b := rectOf(t, p, "a"), rectOf(t, p, "b"); math.Abs(a.H-b.H) > 0.5 {
		t.Errorf("clamped container %v high, three lines alone %v", a.H, b.H)
	}
}
