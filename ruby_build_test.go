package onerender

import (
	"math"
	"testing"
)

const rubyTestCSS = `<style>body{margin:0;font:20px/24px Liberation Sans}</style>`

// Bases and annotations pair in order: each annotation sits over its own
// base, centred when the base is the narrower of the two (CSS Ruby 1
// section 2.5).
func TestRubyPairsBasesWithAnnotations(t *testing.T) {
	p := newTestPage(t, rubyTestCSS+`<div><ruby><rb id=b1>aa</rb><rb id=b2>b</rb><rt id=t1>x</rt><rt id=t2>yyyyyy</rt></ruby></div>`, 600, 200)
	b1, b2, t1, t2 := rectOf(t, p, "b1"), rectOf(t, p, "b2"), rectOf(t, p, "t1"), rectOf(t, p, "t2")
	if t2.X < t1.X+t1.W-0.01 {
		t.Errorf("annotations %v and %v overlap, want a column each", t1, t2)
	}
	if mid := t1.X + t1.W/2; math.Abs(mid-(b1.X+b1.W/2)) > 0.5 {
		t.Errorf("first annotation centre %v, base centre %v", mid, b1.X+b1.W/2)
	}
	if mid := t2.X + t2.W/2; math.Abs(mid-(b2.X+b2.W/2)) > 0.5 {
		t.Errorf("second annotation centre %v, base centre %v; the narrow base should be centred under it", mid, b2.X+b2.W/2)
	}
}

// Annotation containers are levels: the first is next to the base, each
// later one further out.
func TestRubyAnnotationLevels(t *testing.T) {
	p := newTestPage(t, rubyTestCSS+`<div><ruby><rb id=b>ab</rb><rtc><rt id=t1>x</rt></rtc><rtc><rt id=t2>y</rt></rtc></ruby></div>`, 600, 200)
	t1, t2 := rectOf(t, p, "t1"), rectOf(t, p, "t2")
	if !(t2.Y+t2.H <= t1.Y+0.01) {
		t.Errorf("level 1 at %v, level 2 at %v; want level 2 above level 1", t1, t2)
	}
}

// Text in an annotation container with no annotation element is one
// annotation over all the bases (section 2.4).
func TestRubyTextContainerSpansBases(t *testing.T) {
	p := newTestPage(t, rubyTestCSS+`<div><ruby><rb id=b1>aa</rb><rb id=b2>bb</rb><rtc id=c>xyz</rtc></ruby></div>`, 600, 200)
	b1, b2, c := rectOf(t, p, "b1"), rectOf(t, p, "b2"), rectOf(t, p, "c")
	if c.X > b1.X+0.01 || c.X+c.W < b2.X+b2.W-0.01 {
		t.Errorf("annotation %v does not span the bases %v and %v", c, b1, b2)
	}
}

// An annotation equal to its base's text is hidden, so it adds no line
// height (section 4.1, ruby-merge auto-hide as browsers do for repeated text).
func TestRubyAutoHidesRepeatedText(t *testing.T) {
	h := func(rt string) float64 {
		p := newTestPage(t, rubyTestCSS+`<div id=d><ruby>abc<rt>`+rt+`</rt></ruby></div>`, 600, 200)
		return rectOf(t, p, "d").H
	}
	if same, other := h("abc"), h("xyz"); same >= other {
		t.Errorf("height with repeated annotation %v, with different %v; want the repeated one hidden", same, other)
	}
}

// A level whose annotations are all empty takes no room.
func TestRubyEmptyAnnotationTakesNoRoom(t *testing.T) {
	h := func(body string) float64 {
		p := newTestPage(t, rubyTestCSS+`<div id=d>`+body+`</div>`, 600, 200)
		return rectOf(t, p, "d").H
	}
	if a, b := h(`<ruby>x<rt></rt></ruby>`), h(`<ruby>x</ruby>`); a != b {
		t.Errorf("height with an empty annotation %v, without %v", a, b)
	}
}

// A box taken out of flow inside a dropped empty annotation still lays out
// against its containing block.
func TestRubyDroppedAnnotationKeepsAbsoluteChildren(t *testing.T) {
	p := newTestPage(t, rubyTestCSS+`<div id=d style="position:relative;width:100px;height:100px;padding:25px;box-sizing:border-box"><ruby><rt><span id=a style="position:absolute;top:0;left:0;width:30px;height:30px"></span></rt></ruby></div>`, 600, 300)
	if r := rectOf(t, p, "a"); r.W != 30 || r.H != 30 || r.X != 0 || r.Y != 0 {
		t.Errorf("absolute child at %v, want 30x30 at the container's corner", r)
	}
}

// ruby-overhang: spaces lets an annotation reach over the spaces beside the
// ruby, which the default keeps clear (section 4.3).
func TestRubyOverhangSpaces(t *testing.T) {
	x := func(css string) float64 {
		p := newTestPage(t, rubyTestCSS+`<div style="white-space:pre">aa  <ruby style="`+css+`">b<rt>XXXXXXXX</rt></ruby>  <span id=c>cc</span></div>`, 600, 200)
		return rectOf(t, p, "c").X
	}
	if sp, def := x("ruby-overhang:spaces"), x("ruby-overhang:auto"); !(sp < def-1) {
		t.Errorf("text after the ruby at %v with spaces overhang, %v by default; want it pulled in further", sp, def)
	}
}

// A ruby is an atom for line breaking, but an opening bracket stays with
// what follows it and a closing one with what precedes it (UAX #14).
func TestRubyBracketsStayWithRuby(t *testing.T) {
	p := newTestPage(t, rubyTestCSS+`<div style="width:90px">ab <span id=o>(</span><ruby id=r>XXXX<rt>x</rt></ruby><span id=e>)</span> cd</div>`, 600, 200)
	o, r, e := rectOf(t, p, "o"), rectOf(t, p, "r"), rectOf(t, p, "e")
	if o.Y+o.H < r.Y || o.Y > r.Y+r.H || e.Y+e.H < r.Y || e.Y > r.Y+r.H {
		t.Errorf("open bracket %v, ruby %v, close bracket %v: want them on one line", o, r, e)
	}
}

// A trailing soft hyphen is invisible unless the line breaks there, so it
// adds nothing to the content widths.
func TestSoftHyphenAtEndAddsNoIntrinsicWidth(t *testing.T) {
	p := newTestPage(t, rubyTestCSS+`<div><span id=a style="display:inline-block">abc&shy;</span> <span id=b style="display:inline-block">abc</span></div>`, 600, 200)
	if a, b := rectOf(t, p, "a"), rectOf(t, p, "b"); math.Abs(a.W-b.W) > 0.01 {
		t.Errorf("widths with and without a trailing soft hyphen: %v and %v", a.W, b.W)
	}
}

// Inside a real base, blocks stay blocks; the base is itself a block
// container (observed in browsers).
func TestRubyBaseKeepsBlockChildren(t *testing.T) {
	p := newTestPage(t, rubyTestCSS+`<div><ruby><rb><div id=d>b</div><span id=c>c</span></rb></ruby></div>`, 600, 200)
	if d, c := rectOf(t, p, "d"), rectOf(t, p, "c"); c.Y < d.Y+d.H-0.01 {
		t.Errorf("block %v and the text after it %v: want the text below the block", d, c)
	}
}

// The hyphen of a soft hyphen shows only where a line breaks, not at the end
// of the last line (CSS Text 3 section 6.1).
func TestSoftHyphenAtEndOfBlockIsNotPainted(t *testing.T) {
	p := newTestPage(t, rubyTestCSS+`<div>abc&shy;</div><div style="width:50px">abcdef&shy;ghi</div>`, 600, 200)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	shy := 0
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind == ItemGlyphRun && l.RunOf(i).Text == "\u00ad" {
			shy++
		}
	}
	if shy > 1 {
		t.Errorf("%d soft hyphens painted, want at most the one at the break", shy)
	}
}

// An annotation written straight in a base container hangs over its text
// without growing the line (one pixel of overlap aside).
func TestRubyImproperAnnotationDoesNotGrowLine(t *testing.T) {
	h := func(body string) float64 {
		p := newTestPage(t, `<!DOCTYPE html><style>ruby{font-size:40px} rbc{display:ruby-base-container}</style><div id=d>`+body+`</div>`, 600, 200)
		return rectOf(t, p, "d").H
	}
	if a, b := h(`<ruby><rbc>B<rt>A</rt></rbc></ruby>`), h(`<ruby><rbc>B</rbc></ruby>`); a > b+2 {
		t.Errorf("improper: height with the annotation %v, without %v", a, b)
	}
	if a, b := h(`<ruby>B<rt>A</rt></ruby>`), h(`<ruby>B</ruby>`); a <= b {
		t.Errorf("a proper annotation: height %v with, %v without; want it to grow the line", a, b)
	}
}

// Bases and annotations written outside a ruby container are wrapped in an
// anonymous ruby box, so they lay out as the same markup inside a ruby
// element does (CSS Ruby 1 section 2.2).
func TestRubyMarkupOutsideRubyIsWrapped(t *testing.T) {
	const parts = `<rbc><rb id=b1>aa</rb><rb id=b2>b</rb></rbc><rtc><rt id=t1>x</rt><rt id=t2>yyyyyy</rt></rtc>`
	const rbc = `<style>rbc{display:ruby-base-container}</style>`
	in := newTestPage(t, rubyTestCSS+rbc+`<div><ruby>`+parts+`</ruby></div>`, 600, 200)
	out := newTestPage(t, rubyTestCSS+rbc+`<div>`+parts+`</div>`, 600, 200)
	for _, id := range []string{"b1", "b2", "t1", "t2"} {
		a, b := rectOf(t, in, id), rectOf(t, out, id)
		if a != b {
			t.Errorf("%s: %v outside a ruby element, %v inside one", id, b, a)
		}
	}
}

// White space between the bases and annotations of such a run, and at the
// edges of their containers, shows nothing.
func TestRubyMarkupOutsideRubyKeepsLeadingSpaceOut(t *testing.T) {
	p := newTestPage(t, rubyTestCSS+`<style>rbc{display:ruby-base-container}</style><div>abcd<rbc> <span id=s>BASE</span></rbc><rt>TEXT</rt></div>`, 600, 200)
	q := newTestPage(t, rubyTestCSS+`<div>abcd<ruby><rbc><rb> <span id=s>BASE</span></rb></rbc><rtc><rt>TEXT</rt></rtc></ruby></div>`, 600, 200)
	if a, b := rectOf(t, p, "s"), rectOf(t, q, "s"); a.X != b.X {
		t.Errorf("base at x=%v, want %v", a.X, b.X)
	}
}

// A block inside an annotation that an anonymous ruby box wraps is
// inline-level, like the markup around it (CSS Ruby 1 section 2.2).
func TestBlockInOrphanAnnotationIsInline(t *testing.T) {
	p := newTestPage(t, rubyTestCSS+`<div><rb>a</rb><rt id=t>x<div id=d style="width:10px;height:5px">y</div>z</rt></div>`, 600, 200)
	if rt, d := rectOf(t, p, "t"), rectOf(t, p, "d"); d.X <= rt.X {
		t.Errorf("block at x=%v in an annotation at x=%v, want it after the text before it", d.X, rt.X)
	}
}

// Each base container is a segment of its own: a text container annotates
// the base container before it, not the bases of earlier containers (CSS
// Ruby 1 section 4).
func TestRubyBaseContainersAreSegments(t *testing.T) {
	p := newTestPage(t, rubyTestCSS+`<p><rb id=s>Segment</rb> <rbc><rb> </rb> <rb id=b>Base</rb></rbc> <rtc><rt> </rt> <rt id=t>Text</rt></rtc></p>`, 600, 200)
	b, tt := rectOf(t, p, "b"), rectOf(t, p, "t")
	if tt.X != b.X || tt.Y >= b.Y {
		t.Errorf("annotation at %v, want above the base %v", tt, b)
	}
}
