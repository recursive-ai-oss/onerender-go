package onerender

import (
	"math"
	"strings"
	"testing"
)

const shapeBoxes = `<div id=c style="width:300px;font-size:0">
<span id=b0 style="display:inline-block;width:150px;height:20px"></span>
<span id=b1 style="display:inline-block;width:150px;height:20px"></span>
<span id=b2 style="display:inline-block;width:150px;height:20px"></span>
<span id=b3 style="display:inline-block;width:150px;height:20px"></span>
<span id=b4 style="display:inline-block;width:150px;height:20px"></span>
<span id=b5 style="display:inline-block;width:150px;height:20px"></span></div>`

func shapeXs(t *testing.T, css string) [6]float64 {
	t.Helper()
	p := newTestPage(t, `<style>body{margin:0}`+css+`</style><div id=f></div>`+shapeBoxes, 800, 600)
	var xs [6]float64
	for i := range xs {
		xs[i] = rectOf(t, p, "b"+string(rune('0'+i))).X
	}
	return xs
}

func wantXs(t *testing.T, got, want [6]float64) {
	t.Helper()
	for i := range got {
		if math.Abs(got[i]-want[i]) > 0.02 {
			t.Errorf("line %d starts at %.3f, want %.3f (all: %.2f)", i, got[i], want[i], got)
			return
		}
	}
}

func TestShapeOutsideCircleWrapsLinesByTheShape(t *testing.T) {
	// CSS Shapes 1 section 6.1: a line box is shortened to the float area of
	// the shape, which for each 20px line is the widest the circle gets in it.
	got := shapeXs(t, `#f{float:left;width:100px;height:100px;shape-outside:circle(50px at 50px 50px)}`)
	r := func(dy float64) float64 { return 50 + math.Sqrt(2500-dy*dy) }
	wantXs(t, got, [6]float64{r(30), r(10), 100, r(10), r(30), 0})
}

func TestShapeOutsideNoneWrapsByMarginBox(t *testing.T) {
	got := shapeXs(t, `#f{float:left;width:100px;height:100px}`)
	wantXs(t, got, [6]float64{100, 100, 100, 100, 100, 0})
}

func TestShapeOutsideMarginGrowsTheShapeAndStaysInTheMarginBox(t *testing.T) {
	// CSS Shapes 1 section 6.3: shape-margin expands the shape, and the float
	// area never leaves the margin box.
	// The reference box is the margin box, 130px wide: the shape reaches 80.
	got := shapeXs(t, `#f{float:left;width:100px;height:100px;margin-right:30px;shape-outside:inset(0 50px 0 0);shape-margin:10px}`)
	wantXs(t, got, [6]float64{90, 90, 90, 90, 90, 0})
	got = shapeXs(t, `#f{float:left;width:100px;height:100px;shape-outside:inset(0 50px 0 0);shape-margin:80px}`)
	wantXs(t, got, [6]float64{100, 100, 100, 100, 100, 0})
}

func TestShapeOutsideRightFloatAndPolygon(t *testing.T) {
	// A right float is wrapped on its left edge: the leftmost x of the shape.
	p := newTestPage(t, `<style>body{margin:0;width:300px}#f{float:right;width:100px;height:100px;shape-outside:polygon(100px 0,100px 100px,0 100px)}</style><div id=f></div>`+strings.Replace(shapeBoxes, "width:300px", "width:300px;direction:rtl", 1), 800, 600)
	// The triangle's hypotenuse runs from (100,0) to (0,100) of the float at
	// x=200: for the band [y,y+20] the leftmost point is at its bottom.
	for i, want := range [...]float64{280, 260, 240, 220, 200, 0} {
		b := rectOf(t, p, "b"+string(rune('0'+i)))
		if i < 5 && math.Abs(b.X+b.W-want) > 0.02 {
			t.Errorf("line %d ends at %.3f, want %.3f", i, b.X+b.W, want)
		}
	}
}

func TestShapeOutsideBoxKeywordFollowsBorderRadius(t *testing.T) {
	// CSS Shapes 1 section 5: the float area of a box keyword is the box with
	// its rounded corners.
	got := shapeXs(t, `#f{float:left;width:100px;height:100px;border-radius:50%;shape-outside:border-box}`)
	r := func(dy float64) float64 { return 50 + math.Sqrt(2500-dy*dy) }
	wantXs(t, got, [6]float64{r(30), r(10), 100, r(10), r(30), 0})
}

func TestShapeOutsideLaterFloatsStillUseMarginBoxes(t *testing.T) {
	// The shape only changes how line boxes wrap; floats are placed by their
	// margin boxes (CSS Shapes 1 section 6.1).
	p := newTestPage(t, `<style>body{margin:0}.s{float:left;width:100px;height:100px;shape-outside:circle(50px at 50px 50px)}</style><div class=s></div><div id=g class=s></div>`, 800, 600)
	wantRect(t, p, "g", 100, 0, 100, 100)
}

func TestShapeOutsideRetryPushesALineDownTheShape(t *testing.T) {
	// A line that does not fit beside the shape moves down until it does, not
	// all the way below the float: here at the first y where the circle's
	// extent over the line leaves 250px.
	p := newTestPage(t, `<style>body{margin:0;font-size:0}#f{float:left;width:100px;height:100px;shape-outside:circle(70.710678px at 0 0)}</style><div style="width:300px"><div id=f></div><span id=w style="display:inline-block;width:250px;height:20px"></span></div>`, 800, 600)
	if r := rectOf(t, p, "w"); math.Abs(r.Y-50) > 0.01 || math.Abs(r.X-50) > 0.01 {
		t.Errorf("box at (%.3f, %.3f), want (50, 50)", r.X, r.Y)
	}
}

func TestShapeOutsideImageAlphaWrapsLines(t *testing.T) {
	// CSS Shapes 1 section 4: the float area is where the image's alpha is
	// above the threshold, here the left half of a vector picture.
	got := shapeXs(t, `#f{float:left;width:100px;height:100px;shape-outside:url('data:image/svg+xml;utf8,<svg width="100px" height="100px" xmlns="http://www.w3.org/2000/svg"><rect width="50" height="100" fill="%23006400"/></svg>')}`)
	wantXs(t, got, [6]float64{50, 50, 50, 50, 50, 0})
	got = shapeXs(t, `#f{float:left;width:100px;height:100px;shape-image-threshold:0.5;shape-outside:url('data:image/svg+xml;utf8,<svg width="100px" height="100px" xmlns="http://www.w3.org/2000/svg"><rect width="50" height="100" fill="%23006400" fill-opacity="0.4"/></svg>')}`)
	// Nothing is above the threshold: an empty float area leaves the lines whole.
	wantXs(t, got, [6]float64{0, 150, 0, 150, 0, 150})
}

func TestPolygonRoundClampsTheRadius(t *testing.T) {
	// CSS Shapes 1 section 3.1.5: a radius larger than the edges allow is
	// clamped to tan(angle/2) * edge / 2, so on a square the rounding starts
	// at the middle of each edge and stays inside the square.
	c := parseClipPath("polygon(round 500px, 0 0, 100% 0, 100% 100%, 0 100%)")
	if c == nil || c.PolyRound.Px != 500 || len(c.Pts) != 8 {
		t.Fatalf("parsed %+v", c)
	}
	var pb PathBuilder
	clipShapePath(&pb, c, Rect{0, 0, 100, 100})
	co := pb.P.Coords
	if len(co) < 2 || co[0] != 0 || math.Abs(co[1]-50) > 1e-9 {
		t.Errorf("path starts at %v, want (0, 50)", co[:2])
	}
	for i := 0; i+1 < len(co); i += 2 {
		if co[i] < -1e-9 || co[i] > 100+1e-9 || co[i+1] < -1e-9 || co[i+1] > 100+1e-9 {
			t.Errorf("point (%v, %v) is outside the square", co[i], co[i+1])
		}
	}
}

// FuzzShapeOutside lays text out beside a float whose shape-outside,
// shape-margin and shape-image-threshold come from arbitrary text: nothing
// may panic or hang, and the same text gives the same lines.
func FuzzShapeOutside(f *testing.F) {
	for _, s := range []string{
		"circle(50% at 10px 20px)", "ellipse(closest-side farthest-side)", "inset(10px 20px round 5px/9px) content-box",
		"polygon(round 40px, 0 0, 100% 0, 50% 100%)", "path('M0 0 L50 0 L50 80 Z') padding-box", "margin-box",
		"shape(from 0 0, line to 50px 0, arc to 0 50px of 40px)", "linear-gradient(red, transparent)",
		"url(\"data:image/svg+xml;utf8,<svg width='9' height='9' xmlns='http://www.w3.org/2000/svg'><rect width='4' height='9'/></svg>\")",
		"polygon(1e308px 0, -1e308px 1e308px, 0 0)", "circle(1e9px)",
	} {
		f.Add(s, "10px", "0.3")
	}
	f.Fuzz(func(t *testing.T, shape, margin, thr string) {
		if len(shape) > 4096 {
			return
		}
		doc := `<style>body{margin:0;width:300px;font-size:10px}#f{float:left;width:100px;height:100px;shape-outside:` + shape + `;shape-margin:` + margin + `;shape-image-threshold:` + thr + `}</style><div id=f></div>x x x x x x x x x x x x x x x x x x x x x x x x x x x x x x x x x x x`
		a := newTestPage(t, doc, 400, 400)
		b := newTestPage(t, doc, 400, 400)
		if ra, rb := a.TextRects(a.Tree().LastChild(a.Tree().Root())), b.TextRects(b.Tree().LastChild(b.Tree().Root())); len(ra) != len(rb) {
			t.Fatalf("the same document gave %d and %d text boxes", len(ra), len(rb))
		}
	})
}

func TestShapeOutsideAdversarialStaysBounded(t *testing.T) {
	// A shape with a huge outline, many floats and a huge margin cannot make
	// layout walk without a bound.
	var sb strings.Builder
	sb.WriteString(`<style>body{margin:0;width:300px;font-size:10px}.f{float:left;width:50px;height:50px;shape-margin:1e9px;shape-outside:circle(1e9px)}</style>`)
	for i := 0; i < 400; i++ {
		sb.WriteString(`<div class=f></div>`)
	}
	sb.WriteString(strings.Repeat("word ", 400))
	p := newTestPage(t, sb.String(), 400, 400)
	if p == nil {
		t.Fatal("no page")
	}
}

func TestShapeOutsideFollowsZoom(t *testing.T) {
	// A shape's lengths scale with the element's zoom: a circle of radius 25px
	// at 25px 25px under zoom 2 wraps the way radius 50px at 50px 50px does.
	plain := shapeXs(t, `#f{float:left;width:100px;height:100px;shape-outside:circle(50px at 50px 50px)}`)
	zoomed := shapeXs(t, `#f{float:left;width:100px;height:100px;zoom:2;shape-outside:circle(25px at 25px 25px)}`)
	wantXs(t, zoomed, plain)
	if plain == shapeXs(t, `#f{float:left;width:100px;height:100px;shape-outside:circle(25px at 25px 25px)}`) {
		t.Error("test would pass without zoom scaling")
	}
}

func TestScalePxLengths(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"circle(25px at 50% 10px)", "circle(50px at 50% 20px)"},
		{"polygon(0px 0px, 3.5px -2px)", "polygon(0px 0px, 7px -4px)"},
		{"inset(2em)", "inset(2em)"},
	} {
		if got := scalePxLengths(c.in, 2); got != c.want {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
}

func TestShapeOutsideLineWithFloatInsideInlineWrapper(t *testing.T) {
	// A float inside an inline box is placed while its line is being filled,
	// yet the line is still fitted to the shape over its own height, so the
	// boxes start where they do when the float is a direct child
	// (CSS Shapes 1 section 6.1).
	html := func(float string) string {
		return `<style>body{margin:8px;width:200px;line-height:0}.shape{float:left;shape-outside:margin-box;border-top-right-radius:50%;box-sizing:content-box;height:20px;width:20px;padding:20px;border:20px solid lightgreen;margin:10px}.box{display:inline-block;width:60px;background:blue}</style><body>` +
			float + `<div id=b0 class=box style="height:12px"></div> <div id=b1 class=box style="height:12px"></div>`
	}
	plain := newTestPage(t, html(`<div class=shape></div>`), 800, 600)
	wrapped := newTestPage(t, html(`<span style="unicode-bidi:bidi-override"><div class=shape></div></span>`), 800, 600)
	for _, id := range []string{"b0", "b1"} {
		if a, b := rectOf(t, plain, id), rectOf(t, wrapped, id); a != b {
			t.Errorf("%s: %v beside a wrapped float, want %v", id, b, a)
		}
	}
}

func TestPolygonRoundTakesACalcRadius(t *testing.T) {
	// CSS Shapes 1 section 3.1.5: the radius is a <length>, so a calc() with
	// no percentage is valid. 50px * sqrt(2) is the largest radius a 100px
	// diamond's corners allow (edge 100*sqrt(2)/2 at 90 degrees), so the four
	// arcs meet at the edge midpoints and the first point is one of them.
	c := parseClipPath("polygon(round calc(50px * sqrt(2)), 50% 0%, 100% 50%, 50% 100%, 0% 50%)")
	if c == nil || math.Abs(c.PolyRound.Resolve(0)-50*math.Sqrt2) > 1e-9 {
		t.Fatalf("parsed %+v", c)
	}
	var pb PathBuilder
	clipShapePath(&pb, c, Rect{0, 0, 100, 100})
	co := pb.P.Coords
	if len(co) < 2 || math.Abs(co[0]-25) > 1e-9 || math.Abs(co[1]-25) > 1e-9 {
		t.Errorf("path starts at %v, want the midpoint (25, 25)", co[:2])
	}
}
