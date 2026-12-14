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
// would not fit, and the container keeps the block size its max-height allows
// (CSS Overflow 4 line-clamp, CSS Ruby 1 section 4; observed in browsers).
func TestLineClampCountsRubyUnderLastLine(t *testing.T) {
	const rows = "Line 1\nLine 2\nLine 3\nLine 4\n<ruby>Line 5<rt>X</rt></ruby>"
	css := `<!DOCTYPE html><style>.c{font:16px/32px Liberation Serif;white-space:pre;margin:0}.c rt{font:32px/32px Liberation Sans}ruby{ruby-position:under}</style><body style="margin:0">`
	p := newTestPage(t, css+`<div class=c id=a>`+rows+`</div><div class=c id=b style="line-clamp:auto;max-height:6lh">`+rows+"\nLine 6</div>", 400, 600)
	a, b := rectOf(t, p, "a"), rectOf(t, p, "b")
	if b.H != 192 {
		t.Errorf("clamped container is %v high, want its max-height 192", b.H)
	}
	if a.H > b.H {
		t.Errorf("the five lines alone are %v high, more than the clamped container's %v: they do not fit", a.H, b.H)
	}
}

// A line-clamp: auto container whose content fits keeps the height of its
// content, and one that cut lines keeps its max-height, even with a paragraph
// and no ruby.
func TestLineClampAutoKeepsMaxHeight(t *testing.T) {
	css := `<!DOCTYPE html><style>.c{font:16px/20px Liberation Sans;margin:0;width:200px}.c div{margin:0}</style><body style="margin:0">`
	text := "one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen"
	p := newTestPage(t, css+`<div class=c id=cut style="line-clamp:auto;max-height:50px">`+text+`</div><div class=c id=fit style="line-clamp:auto;max-height:200px">one two</div>`, 400, 600)
	if r := rectOf(t, p, "cut"); r.H != 50 {
		t.Errorf("a clamp that cut lines is %v high, want the max-height 50", r.H)
	}
	if r := rectOf(t, p, "fit"); r.H != 20 {
		t.Errorf("content that fits is %v high, want 20", r.H)
	}
}

// Annotations under the base hang from its content area by what their font
// holds above 0.8em, wherever the line's leading puts the base, and the last
// line grows to their bottom (observed in browsers, Liberation Sans 20px).
func TestRubyUnderAnnotationBoxes(t *testing.T) {
	sample := `.s{border:solid 1px green;font-family:Liberation Sans;font-size:20px;width:230px;margin:10px 0 0 10px}ruby{ruby-position:under}`
	cases := []struct {
		name, lh, rtSize string
		div, ruby, rt    float64 // heights of the div, and the tops of the ruby and rt below the div's top
		rubyH, rtH       float64
	}{
		{"line-height 24, 20px annotation", "24px", "20px", 45, 2, 22, 22, 22},
		{"line-height 30, 20px annotation", "30px", "20px", 48, 5, 25, 22, 22},
		{"line-height normal, 10px annotation", "normal", "10px", 34, 1, 22, 22, 11},
		{"line-height normal, 20px annotation", "normal", "20px", 44, 1, 21, 22, 22},
	}
	for _, c := range cases {
		p := newTestPage(t, `<!DOCTYPE html><style>body{margin:0}`+sample+`</style><div class=s id=d style="line-height:`+c.lh+`"><ruby id=r>xyz<rt id=t style="font-size:`+c.rtSize+`">XYZ</rt></ruby></div>`, 400, 300)
		d, r, rt := rectOf(t, p, "d"), rectOf(t, p, "r"), rectOf(t, p, "t")
		if d.H != c.div || r.Y-d.Y != c.ruby || rt.Y-d.Y != c.rt || r.H != c.rubyH || rt.H != c.rtH {
			t.Errorf("%s: div %v high, ruby at %v (%v high), rt at %v (%v high); want %v, %v (%v), %v (%v)", c.name, d.H, r.Y-d.Y, r.H, rt.Y-d.Y, rt.H, c.div, c.ruby, c.rubyH, c.rt, c.rtH)
		}
	}
	// A line shorter than the content area still ends at the annotation.
	for _, c := range []struct {
		rt   string
		want float64
	}{{"10px", 33}, {"20px", 43}} {
		p := newTestPage(t, `<!DOCTYPE html><style>body{margin:0}`+sample+`</style><div class=s id=d style="line-height:20px"><ruby>xyz<rt style="font-size:`+c.rt+`">XYZ</rt></ruby></div>`, 400, 300)
		if d := rectOf(t, p, "d"); d.H != c.want {
			t.Errorf("line-height 20 with a %s annotation: div %v high, want %v", c.rt, d.H, c.want)
		}
	}
	// A 32px annotation in a 32px line over 16px text reaches four pixels up.
	p := newTestPage(t, `<!DOCTYPE html><style>.c{font:16px/32px Liberation Serif;white-space:pre;padding:0 4px}.c rt{font:32px/32px Liberation Sans}ruby{ruby-position:under}</style><body style="margin:0"><div class=c id=d><ruby>Line 5<rt id=t>X</rt></ruby></div>`, 400, 300)
	if d, rt := rectOf(t, p, "d"), rectOf(t, p, "t"); d.H != 56 || rt.Y-d.Y != 20 {
		t.Errorf("32px annotation: line %v high with the annotation at %v, want 56 and 20", d.H, rt.Y-d.Y)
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
