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

// shapeDecls seeds the shape fuzz target and the crafted-input test.
var shapeDecls = []string{
	"corner-shape:bevel;border-radius:20px;border:4px solid red",
	"corner-shape:superellipse(-3) notch scoop squircle;border-radius:10px 30px;box-shadow:3px 3px 5px blue",
	"corner-shape:superellipse(1e308);border-radius:1e9px",
	"corner-shape:superellipse(nan);border-radius:5px",
	"border-shape:circle(40%) border-box;background:green",
	"border-shape:polygon(0 0,100% 0,50% 100%) padding-box circle(1e9px);border:3px double black",
	"border-shape:inset(5px round 1e9px) content-box;outline:2px solid;outline-offset:-1e9px",
	"position:absolute;clip:rect(1e9px, -1e9px, 3px, auto)",
	"position:fixed;clip:rect(auto auto auto auto)",
	"position:absolute;clip:rect(5px, 6px 7px, 8px)",
	"border-shape:xywh(0 0 1e9px 1e9px) rect(0 1e9px 5px 0) margin-box",
	"overflow:clip;overflow-clip-margin:10px;border-shape:ellipse(10px 1e9px)",
}

// FuzzShapes feeds hostile corner-shape, border-shape and initial-letter
// values to the parsers and to a page: no panic, a valid list, the same list
// twice.
func FuzzShapes(f *testing.F) {
	for _, d := range shapeDecls {
		f.Add(d, "")
	}
	f.Add("", "p::first-letter{initial-letter:3 2;float:left}")
	f.Add("", "p::first-letter{initial-letter:1e9 raise}")
	f.Add("", "p::first-letter{initial-letter:nan drop}")
	f.Add("", "p::first-letter{initial-letter:2.5 1e999}")
	f.Fuzz(func(t *testing.T, decl, css string) {
		if len(decl)+len(css) > 600 {
			return
		}
		// Parsers are total and deterministic on their own.
		if k1, ok1 := parseCornerShapeValue(decl); true {
			if k2, ok2 := parseCornerShapeValue(decl); ok1 != ok2 || (k1 != k2 && k1 == k1) {
				t.Fatal("parseCornerShapeValue is not deterministic")
			}
		}
		_ = parseBorderShape(decl)
		if c := parseClipProperty(decl); c != nil && len(c.Pts) != 8 {
			t.Fatalf("clip %q gave %d coordinates", decl, len(c.Pts))
		}
		var ps PaintStyle
		parseInitialLetter(&ps, func(string) string { return decl })
		if il := ps.InitialLetter; il != [2]float64{} && !(il[0] >= 1 && il[1] >= 1) {
			t.Fatalf("initial-letter %q gave %v", decl, il)
		}
		src := "<style>" + css + "</style><div style=\"width:80px;height:60px;" + decl + "\">Abc <b>def</b> ghi jkl</div><p>Initial text of a paragraph that wraps over several lines</p>"
		p := fuzzPage(t, src, 300, 200)
		if p == nil {
			return
		}
		l1, l2 := NewDisplayList(), NewDisplayList()
		e1 := p.Paint(l1, PaintOptions{Tags: true})
		e2 := p.Paint(l2, PaintOptions{Tags: true})
		if (e1 == nil) != (e2 == nil) {
			t.Fatalf("paint errors differ: %v and %v", e1, e2)
		}
		if err := l1.Validate(); err != nil {
			t.Fatal(err)
		}
		if l1.Len() > ListMaxItems {
			t.Fatalf("%d items", l1.Len())
		}
		checkGeometry(t, p)
		if !listsEqual(t, l1, l2) {
			t.Fatal("painting twice gives different lists")
		}
	})
}

// A polygon with a huge number of points takes the same limits as clip-path:
// it parses to nothing or to a bounded shape, and painting stays bounded.
func TestBorderShapeHugePolygon(t *testing.T) {
	var b []byte
	b = append(b, "polygon("...)
	for i := 0; i < 200000; i++ {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, "1px 2px"...)
	}
	b = append(b, ')')
	if s := parseBorderShape(string(b)); s != nil {
		t.Errorf("polygon with 200000 points accepted")
	}
	p := fuzzPage(t, `<div style="width:50px;height:50px;background:red;border:2px solid;border-shape:`+string(b)+`"></div>`, 200, 100)
	if p == nil {
		t.Skip("page refused")
	}
	l := NewDisplayList()
	_ = p.Paint(l, PaintOptions{})
	if l.Len() > ListMaxItems {
		t.Errorf("%d items", l.Len())
	}
}

// The cascade echoes an svg element's own transform attribute; one with units
// must stay an attribute (where skewY(45deg) is an error), and only a rule's
// transform is rewritten for the svg renderer.
func TestSVGCascadeKeepsTransformAttribute(t *testing.T) {
	p := newTestPage(t, `<style>#b{transform:rotate(10deg)}</style><svg width=50 height=50><rect id=a width=5 height=5 transform="skewY(45deg)"/><rect id=b width=5 height=5/></svg>`, 100, 100)
	_, xa := p.svgCascade(byID(t, p, "a"))
	if xa != "" {
		t.Errorf("attribute transform rewritten to %q", xa)
	}
	if _, xb := p.svgCascade(byID(t, p, "b")); xb != "rotate(10)" {
		t.Errorf("rule transform became %q", xb)
	}
}

// A rule's transform-origin and transform-box reach the svg renderer; the
// defaults of HTML elements do not.
func TestSVGCascadePassesTransformOrigin(t *testing.T) {
	p := newTestPage(t, `<style>#a{transform-box:fill-box;transform-origin:25% 75%;transform:scale(2)}</style><svg width=50 height=50><rect id=a width=5 height=5/><rect id=b width=5 height=5/></svg>`, 100, 100)
	if s, _ := p.svgCascade(byID(t, p, "a")); !containsFold(s, "transform-box:fill-box") || !containsFold(s, "transform-origin:25% 75%") {
		t.Errorf("rule values missing from %q", s)
	}
	if s, _ := p.svgCascade(byID(t, p, "b")); containsFold(s, "transform") {
		t.Errorf("defaults passed on in %q", s)
	}
}

// A squircle's inner contour for a 5 px border on a 100 px box with 25 px
// radii passes through (8.238, 8.238) on its diagonal, where browsers put it;
// an inset curve that kept its normal on the axis would pass 8.18.
func TestSquircleInsetCurve(t *testing.T) {
	var pb PathBuilder
	shapeContour(&pb, Rect{0, 0, 100, 100}, uniformRadii(25), [4]float64{2, 2, 2, 2}, [4]float64{5, 5, 5, 5})
	best := math.Inf(1)
	c := pb.P.Coords
	for i := 0; i+1 < len(c); i += 2 {
		if c[i] < 30 && c[i+1] < 30 {
			best = math.Min(best, math.Abs(c[i]-c[i+1])+math.Hypot(c[i]-8.238, c[i+1]-8.238))
		}
	}
	if best > 0.02 {
		t.Errorf("no contour point near the diagonal at 8.238 (closest %.3f)", best)
	}
}
