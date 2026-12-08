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
