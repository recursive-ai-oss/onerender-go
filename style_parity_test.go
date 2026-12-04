package onerender

import (
	"os"
	"path/filepath"
	"testing"
)

// resolvedWant checks computed values read through ResolvedValue.
func resolvedWant(t *testing.T, p *Page, cases []struct{ id, prop, want string }) {
	t.Helper()
	for _, c := range cases {
		got, ok := p.ResolvedValue(byID(t, p, c.id), "", c.prop)
		if !ok || got != c.want {
			t.Errorf("%s %s = %q (%v), want %q", c.id, c.prop, got, ok, c.want)
		}
	}
}

// Longhands of the grid-template, border-image and mask shorthands resolve
// from the shorthand's own text, which the cascade keeps whole.
func TestResolvedValueLonghandsOfShorthands(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px 'Liberation Sans'">
<div id=g style="grid-template:'a b' 40px 'c d' 1fr / auto 1fr"></div>
<div id=b style="border-image:url(a.png) 30 / 10px / 5px round"></div>
<div id=c style="border-image:url(a.png) 10% 20% fill / 1 2 / 0 stretch"></div>
<div id=m style="mask:linear-gradient(black, transparent) center / 10px no-repeat"></div>`, 400, 300)
	resolvedWant(t, p, []struct{ id, prop, want string }{
		{"g", "grid-template-columns", "auto 1fr"},
		{"g", "grid-template-rows", "40px 1fr"},
		{"g", "grid-template-areas", `"a b" "c d"`},
		{"b", "border-image-slice", "30"},
		{"b", "border-image-width", "10px"},
		{"b", "border-image-outset", "5px"},
		{"b", "border-image-repeat", "round"},
		{"c", "border-image-slice", "10% 20% fill"},
		{"c", "border-image-width", "1 2"},
		{"m", "mask-repeat", "no-repeat"},
		{"m", "mask-position", "50% 50%"},
	})
}

// Declarations the cascade drops (percentages inside min(), max() and clamp()
// where it cannot resolve them) still reach the typed style.
func TestDroppedMathDeclarationsResolve(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:40px 'Liberation Sans'">
<div id=a style="width:200px;font-size:min(50%, 30px)"><span id=s style="font-size:clamp(10px, 25%, 100px)">x</span></div>`, 400, 300)
	resolvedWant(t, p, []struct{ id, prop, want string }{
		{"a", "font-size", "20px"},
		{"s", "font-size", "10px"},
	})
}

// A legacy colour function writes a missing component as zero and an alpha
// quantized to 8 bits (CSS Color 4 section 15.2).
func TestLegacyColourSerialization(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0">
<div id=a style="color:rgb(none 128 0 / 0.5)"></div><div id=b style="color:rgb(0 0 0 / 0.123)"></div>`, 400, 300)
	resolvedWant(t, p, []struct{ id, prop, want string }{
		{"a", "color", "rgba(0, 128, 0, 0.5)"},
		{"b", "color", "rgba(0, 0, 0, 0.12)"},
	})
}

// Lengths saturate at the range of layout units, and the prefixed alias of
// stretch resolves as the keyword.
func TestResolvedHugeLengthAndStretchAlias(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0">
<div id=a style="margin-left:1e10px"></div><div id=n style="display:none;width:-webkit-fill-available"></div>`, 400, 300)
	resolvedWant(t, p, []struct{ id, prop, want string }{
		{"a", "margin-left", "3.35544e+07px"},
		{"n", "width", "stretch"},
	})
}

// vi and vb follow the writing mode of the element they are used on.
func TestViewportInlineUnitFollowsElementWritingMode(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=a style="writing-mode:vertical-rl;margin-left:10vi"></div>`, 400, 300)
	resolvedWant(t, p, []struct{ id, prop, want string }{{"a", "margin-left", "30px"}})
}

// CSS Values 4 section 6.1.1: a face without "0" makes ch half an em.
func TestChFallsBackToHalfEm(t *testing.T) {
	fonts := &Fonts{}
	b, err := os.ReadFile(filepath.Join("fonts", "noto", "cherokee", "NotoSansCherokee-Regular.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fonts.Add(b); err != nil {
		t.Fatal(err)
	}
	p := NewPage(Options{Width: 400, Height: 300, Fonts: fonts})
	if err := p.LoadDocument(parseHTML(t, `<body style="margin:0;font:20px 'Noto Sans Cherokee'"><div id=a style="width:10ch"></div>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if r := rectOf(t, p, "a"); !near(r.W, 100) {
		t.Errorf("10ch = %v, want 100 (half an em of 20px each)", r.W)
	}
}

// CSS Images 4 section 2.3.1: image(<color>) is a solid image.
func TestImageColourFunction(t *testing.T) {
	img := parseImageValueDPR("image(rgb(255 0 0))", Color{}, 1)
	if img.Gradient == nil {
		t.Fatal("image(<color>) did not parse to a drawable image")
	}
	if img := parseImageValueDPR("image(\"a.png\")", Color{}, 1); img.Gradient != nil {
		t.Error("image() with a url taken for a colour")
	}
}

// Layout units are 1/64 px, cut toward zero before snapping: two widths that
// add to 60.5 in floating point end at 60.48 in layout units and snap to 60.
func TestPaintSnapUsesLayoutUnits(t *testing.T) {
	q := &painter{dpr: 1}
	if r := q.snapRect(40.2, 0, 20.3, 10); r.X != 40 || r.W != 20 {
		t.Errorf("snapRect(40.2, 0, 20.3) = %v, want x 40 width 20", r)
	}
	if r := q.snapRect(10, 0, 0.2, 5); r.W != 1 {
		t.Errorf("a sliver snapped to width %v, want one pixel", r.W)
	}
	if r := q.snapRect(10, 0, 0, 5); r.W != 0 {
		t.Errorf("an empty box snapped to width %v", r.W)
	}
	q2 := &painter{dpr: 2}
	if r := q2.snapRect(0.1, 0, 0.1, 5); r.W != 0.5 {
		t.Errorf("at dpr 2 a sliver is %v wide, want half a CSS px", r.W)
	}
}

// CSS 2.2 Appendix E: a positioned box with z-index auto paints as if it made
// a stacking context, so its outline comes before a later positioned sibling.
func TestOutlineOfPositionedAutoPaintsBeforeLaterSibling(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div id=a style="position:relative;width:50px;height:50px;outline:4px solid red"></div>
<div id=b style="position:relative;top:-50px;width:50px;height:50px;background:blue"></div>`)
	o := itemsOf(p, l, "a", ItemBorder)
	r := itemsOf(p, l, "b", ItemFillRect)
	if len(o) == 0 || len(r) == 0 {
		t.Fatalf("outline items %v, background items %v", o, r)
	}
	if o[0] > r[0] {
		t.Errorf("outline of a at item %d is after the background of b at %d", o[0], r[0])
	}
}

// The squircle corner is two cubic curves meeting on the diagonal.
func TestSquircleCornerIsCubic(t *testing.T) {
	pts := shapedCorner(40, 40, 0, 0, shapePt{0, 0}, shapePt{0, 1}, shapePt{1, 0}, 2, nil)
	if len(pts) < 4 {
		t.Fatalf("%d points", len(pts))
	}
	// The first cubic starts along the edge: its third point is 37.9258 px up the edge and almost no distance in.
	if q := pts[2]; q.x > 0.001 || q.y < 37.92 || q.y > 37.93 {
		t.Errorf("third point %v, want about (0.0001, 37.9258)", q)
	}
}
