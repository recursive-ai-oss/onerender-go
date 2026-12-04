package onerender

import (
	"math"
	"testing"
)

func TestShapeContourBevel(t *testing.T) {
	// A bevel on a 100 px box with 25 px radii cuts each corner along the
	// chord: an octagon (CSS Borders 4 section 3.9.4.2).
	var pb PathBuilder
	shapeContour(&pb, Rect{0, 0, 100, 100}, uniformRadii(25), [4]float64{0, 0, 0, 0}, [4]float64{})
	b := pb.P.Bounds()
	if b.X != 0 || b.Y != 0 || b.W != 100 || b.H != 100 {
		t.Fatalf("bounds %v", b)
	}
	if n := len(pb.P.Coords) / 2; n != 8 {
		t.Errorf("%d points, want 8", n)
	}
	// The inner contour of a 5 px border sits 5 px inside the straight edges.
	var ib PathBuilder
	shapeContour(&ib, Rect{0, 0, 100, 100}, uniformRadii(25), [4]float64{}, [4]float64{5, 5, 5, 5})
	if math.Abs(ib.P.Bounds().X-5) > 1e-4 || math.Abs(ib.P.Bounds().W-90) > 1e-4 {
		t.Errorf("inner bounds %v", ib.P.Bounds())
	}
}

func TestParseCornerShapeValue(t *testing.T) {
	for s, want := range map[string]float64{"round": 1, "bevel": 0, "scoop": -1, "squircle": 2, "superellipse(3.5)": 3.5} {
		if k, ok := parseCornerShapeValue(s); !ok || k != want {
			t.Errorf("%s = %v, %v", s, k, ok)
		}
	}
	if _, ok := parseCornerShapeValue("blob"); ok {
		t.Error("blob parsed")
	}
}

func TestInitialLetterIndentsFirstLines(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0;font:20px/24px "Liberation Sans"}p{width:300px;margin:0}
p::first-letter{initial-letter:3}</style><p id=a>Abc def ghi jkl mno pqr stu vwx yz abc def ghi jkl mno pqr stu vwx yz abc def ghi jkl mno pqr</p>`, 800, 600)
	tr := p.TextRects(textChild(t, p, "a"))
	if len(tr) < 5 {
		t.Fatalf("rects %v", tr)
	}
	// the letter, then three lines beside it, then a line under it
	if tr[1].X < 10 || tr[2].X < 10 || tr[3].X < 10 {
		t.Errorf("lines beside the letter start at %v %v %v", tr[1].X, tr[2].X, tr[3].X)
	}
}

func TestFontVariantShorthandSmallCaps(t *testing.T) {
	a := newTestPage(t, `<style>body{margin:0;font:20px "Liberation Serif"}</style><p id=a style="font-variant:small-caps">Hello World</p>`, 800, 200)
	b := newTestPage(t, `<style>body{margin:0;font:20px "Liberation Serif"}</style><p id=a>Hello World</p>`, 800, 200)
	ra, rb := a.TextRects(textChild(t, a, "a")), b.TextRects(textChild(t, b, "a"))
	if len(ra) == 0 || len(rb) == 0 || !(ra[0].W > rb[0].W+1) {
		t.Errorf("small caps %v should be wider than plain (scaled capitals replace lowercase) %v", ra, rb)
	}
}
