package raster_test

import (
	"image/color"
	"testing"

	"recursiveai.org/go/onerender/render"
)

// shot renders html at 200x200 with the page margin removed.
func shot(t *testing.T, html string) func(x, y int) color.NRGBA {
	t.Helper()
	img, err := render.HTML(`<body style="margin:0">`+html, "", render.Options{Width: 200, Height: 200})
	if err != nil {
		t.Fatal(err)
	}
	return func(x, y int) color.NRGBA { return px(img, x, y) }
}

var (
	white = color.NRGBA{255, 255, 255, 255}
	blueC = color.NRGBA{0, 0, 255, 255}
	cyan  = color.NRGBA{0, 255, 255, 255}
	lime  = color.NRGBA{0, 255, 0, 255}
)

// The bottom mask layer has nothing below it to compose with, so its
// composite operator does not matter (CSS Masking 1 section 6.2).
func TestMaskCompositeIgnoredOnBottomLayer(t *testing.T) {
	at := shot(t, `<div style="width:40px;height:40px;background:#00f;mask-image:linear-gradient(#000,#000),linear-gradient(#000,#000);mask-composite:intersect"></div>`)
	if got := at(20, 20); got != blueC {
		t.Fatalf("masked pixel = %v, want blue", got)
	}
}

// A backdrop filter inside a 3D transformed plane filters what is behind the
// plane's projected quad (Filter Effects 2 section 2).
func TestBackdropFilterUnderPerspective(t *testing.T) {
	at := shot(t, `<div style="width:150px;height:150px;background:#ff0"><div style="perspective:300px;padding:20px"><div style="width:100px;height:100px;backdrop-filter:invert(1);transform:rotateY(45deg)"></div></div></div>`)
	if got := at(70, 70); got != blueC {
		t.Fatalf("pixel behind the plane = %v, want the inverted yellow", got)
	}
	if got := at(5, 5); got != (color.NRGBA{255, 255, 0, 255}) {
		t.Fatalf("pixel outside the plane = %v, want yellow", got)
	}
}

// A stacking context holding a blended descendant is an isolated group, so
// the part of the blender outside it sees no backdrop (Compositing 1
// section 3.1).
func TestBlendIsolatedByStackingContext(t *testing.T) {
	at := shot(t, `<div style="position:absolute;width:200px;height:200px;background:#d3d3d3"></div><div style="position:absolute;z-index:1;width:100px;height:100px;background:#0f0"><div style="margin:50px;width:100px;height:100px;background:#0f0;mix-blend-mode:difference"></div></div>`)
	if got := at(130, 130); got != lime {
		t.Fatalf("blender outside its context = %v, want its own colour", got)
	}
	if got := at(70, 70); got != (color.NRGBA{0, 0, 0, 255}) {
		t.Fatalf("overlap = %v, want black", got)
	}
}

// will-change naming a property that forms a backdrop root makes the box
// one (Filter Effects 2 section 3.1): the backdrop of a filter inside it
// holds only what the box paints.
func TestWillChangeFormsBackdropRoot(t *testing.T) {
	at := shot(t, `<div style="width:150px;height:100px;background:#0ff"><div style="width:50px;height:50px;background:#080;position:relative;will-change:filter"><div style="position:absolute;left:50px;width:50px;height:50px;backdrop-filter:invert(1)"></div></div></div>`)
	if got := at(75, 25); got != cyan {
		t.Fatalf("pixel under the filter = %v, want the unfiltered cyan", got)
	}
}

// The root element has no backdrop image, so its backdrop-filter changes
// nothing (Filter Effects 2 section 2).
func TestRootBackdropFilterIgnored(t *testing.T) {
	img, err := render.HTML(`<html style="background:#0f0;backdrop-filter:invert(1)"><body>x`, "", render.Options{Width: 50, Height: 50})
	if err != nil {
		t.Fatal(err)
	}
	if got := px(img, 40, 10); got != lime {
		t.Fatalf("pixel = %v, want lime", got)
	}
}

// An SVG image with no size of its own fills the box it is drawn in (CSS
// Images 3 section 5.3).
func TestUnsizedSVGBackgroundFillsBox(t *testing.T) {
	svg := "url(data:image/svg+xml,%3Csvg%20xmlns=%27http://www.w3.org/2000/svg%27%3E%3Crect%20y=%2750%25%27%20width=%27100%25%27%20height=%2750%25%27%20fill=%27blue%27/%3E%3C/svg%3E)"
	at := shot(t, `<div style="width:100px;height:100px;background:`+svg+`"></div>`)
	if got := at(50, 60); got != blueC {
		t.Fatalf("lower half = %v, want blue", got)
	}
	if got := at(50, 20); got != white {
		t.Fatalf("upper half = %v, want white", got)
	}
}

// mask-image: url(#id) names a mask element of the document (CSS Masking 1
// section 6.1).
func TestMaskImageNamesMaskElement(t *testing.T) {
	at := shot(t, `<svg height="0" style="position:absolute"><mask id="m" x="0" y="0" width="1" height="1"><rect width="50" height="50" fill="#fff"/></mask></svg><div style="position:absolute;width:100px;height:100px;background:#00f;mask-image:url(#m)"></div>`)
	if got := at(25, 25); got != blueC {
		t.Fatalf("inside the mask = %v, want blue", got)
	}
	if got := at(75, 75); got != white {
		t.Fatalf("outside the mask = %v, want white", got)
	}
}

// A blender under an anti-aliased rotated clip leaves no seam: the clip's
// coverage on the source and on the backdrop inside the isolated group must
// not compound (Compositing 1 section 3.1, CSS Overflow 3 section 3).
func TestBlendUnderRotatedClipHasNoSeam(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0"><div style="width:100px;height:100px;background:lime;overflow:hidden"><div style="width:100px;height:100px;transform:rotate(45deg)"><div style="width:100px;height:100px;background:lime;overflow:hidden"><div style="width:100px;height:100px;background:red;transform:rotate(-45deg);mix-blend-mode:overlay;will-change:transform"></div></div></div></div>`, "", render.Options{Width: 100, Height: 100})
	if err != nil {
		t.Fatal(err)
	}
	bad := 0
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			if c := px(img, x, y); c.R > 1 || c.B > 1 || c.G < 254 {
				bad++
			}
		}
	}
	if bad > 0 {
		t.Fatalf("%d pixels differ from lime", bad)
	}
}

// Rows given as display:table-row divs inside an inline-table keep their own
// cells' backgrounds, and the table's height goes to the row without one.
func TestInlineTableRowsKeepCellBackgrounds(t *testing.T) {
	at := shot(t, `<div style="background:#000;display:inline-table;table-layout:fixed;height:224px;width:320px"><div style="display:table-row"><div style="display:table-cell;height:64px;width:64px"></div><div style="display:table-cell;background:#ff0"></div><div style="display:table-cell;height:64px;width:64px"></div></div><div style="display:table-row"><div style="display:table-cell;background:#00f"></div><div style="display:table-cell"></div><div style="display:table-cell;background:#00f"></div></div><div style="display:table-row"><div style="display:table-cell;height:64px;width:64px"></div><div style="display:table-cell;background:#ff0"></div><div style="display:table-cell;height:64px;width:64px"></div></div></div>`)
	if got := at(150, 110); got != (color.NRGBA{0, 0, 0, 255}) {
		t.Errorf("middle cell of the second row = %v, want black", got)
	}
	if got := at(30, 110); got != blueC {
		t.Errorf("first cell of the second row = %v, want blue", got)
	}
}

// background-clip: border-area paints the background only where the border
// is: nothing inside the padding box, and nothing in the gap of a double
// border (CSS Backgrounds 4 section 3.7).
func TestBackgroundClipBorderArea(t *testing.T) {
	at := shot(t, `<div style="box-sizing:border-box;width:120px;height:120px;border:30px double transparent;background:#00f;background-clip:border-area"></div>`)
	if got := at(5, 60); got != blueC {
		t.Errorf("outer line = %v, want blue", got)
	}
	if got := at(15, 60); got != white {
		t.Errorf("gap of the double border = %v, want white", got)
	}
	if got := at(25, 60); got != blueC {
		t.Errorf("inner line = %v, want blue", got)
	}
	if got := at(60, 60); got != white {
		t.Errorf("padding box = %v, want white", got)
	}
}

// Four equal double sides are two whole rings, with no seam along the corner
// diagonals.
func TestDoubleBorderCornersHaveNoSeam(t *testing.T) {
	at := shot(t, `<div style="box-sizing:border-box;width:120px;height:120px;border:30px double #00f"></div>`)
	for i := 0; i < 10; i++ {
		if got := at(i, i); got != blueC {
			t.Fatalf("outer corner pixel (%d,%d) = %v, want blue", i, i, got)
		}
	}
}

// A curved corner of the clip grows with overflow-clip-margin like a shadow
// spread, so a 10px radius with a 20px margin is 27.5px, not 30px (CSS
// Borders 4 section 3.9.4).
func TestOverflowClipMarginCornerRadius(t *testing.T) {
	at := shot(t, `<div style="margin:30px;width:100px;height:100px;display:flow-root;overflow:clip;overflow-clip-margin:20px;border-radius:10px"><div style="width:400px;height:400px;margin:-200px;background:#00f"></div></div>`)
	if got := at(18, 18); got.R > 40 {
		t.Fatalf("pixel just inside the clip corner = %v, want blue", got)
	}
}

// Children of a preserve-3d element are ordered by depth, not by tree order
// (CSS Transforms 2, 3D rendering contexts): the sibling that sits farther
// back paints first even though it comes later in the document.
func TestPreserve3DOrdersByDepth(t *testing.T) {
	at := shot(t, `<div style="position:relative;width:100px;height:100px;transform-style:preserve-3d"><div style="position:absolute;width:100px;height:100px;background:#00f;transform:translateZ(-20px)"></div><div style="position:absolute;width:100px;height:100px;background:#0f0;transform:translateZ(0)"></div></div>`)
	if got := at(50, 50); got != lime {
		t.Fatalf("pixel = %v, want the nearer green plane", got)
	}
	flat := shot(t, `<div style="position:relative;width:100px;height:100px"><div style="position:absolute;width:100px;height:100px;background:#00f;transform:translateZ(-20px)"></div><div style="position:absolute;width:100px;height:100px;background:#0f0;transform:translateZ(0)"></div></div>`)
	if got := flat(50, 50); got != lime {
		t.Fatalf("flat pixel = %v, want the later green plane", got)
	}
	// The first element is the nearer one: preserved, it stays on top.
	near := shot(t, `<div style="position:relative;width:100px;height:100px;transform-style:preserve-3d"><div style="position:absolute;width:100px;height:100px;background:#00f;transform:translateZ(10px)"></div><div style="position:absolute;width:100px;height:100px;background:#0f0;transform:translateZ(0)"></div></div>`)
	if got := near(50, 50); got != blueC {
		t.Fatalf("pixel = %v, want the nearer blue plane", got)
	}
}

// Planes that cross are cut along the line where they meet, so each shows
// in front where it is nearer.
func TestPreserve3DSplitsCrossingPlanes(t *testing.T) {
	at := shot(t, `<div style="position:relative;width:200px;height:200px;transform-style:preserve-3d"><div style="position:absolute;left:50px;top:50px;width:100px;height:100px;background:#f00;transform:rotateY(60deg)"></div><div style="position:absolute;width:200px;height:200px;background:#00f;transform:translateZ(0)"></div></div>`)
	if got := at(85, 100); got != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatalf("near half = %v, want red", got)
	}
	if got := at(115, 100); got != blueC {
		t.Fatalf("far half = %v, want blue", got)
	}
}

// A child of a flat element is flattened into it even when a preserve-3d
// element is above: only direct children join the context.
func TestPreserve3DFlattensGrandchildren(t *testing.T) {
	at := shot(t, `<div style="position:relative;width:100px;height:100px;transform-style:preserve-3d"><div style="position:absolute;width:100px;height:100px;background:#0f0;transform:translateZ(0)"><div style="position:absolute;width:100px;height:100px;background:#00f;transform:translateZ(-20px)"></div></div></div>`)
	if got := at(50, 50); got != blueC {
		t.Fatalf("pixel = %v, want the flattened child on top", got)
	}
}

// An opaque border hides the edge of the background, so the anti-aliased
// fringe of a rounded outline blends the border with the page and never
// shows the background (a red border over green on white: no green in the
// fringe).
func TestRoundedBorderEdgeShowsNoBackground(t *testing.T) {
	at := shot(t, `<div style="width:100px;height:100px;box-sizing:border-box;border:5px solid red;border-radius:25px;background:#0f0"></div>`)
	n := 0
	for y := 0; y < 25; y++ {
		for x := 0; x < 25; x++ {
			if dx, dy := float64(x)-24.5, float64(y)-24.5; dx*dx+dy*dy < 23*23 {
				continue // inside the border: its inner edge blends red with the background
			}
			c := at(x, y)
			if c != white && c != lime && c.G != c.B {
				n++
			}
		}
	}
	if n != 0 {
		t.Errorf("%d fringe pixels carry the background colour", n)
	}
}

// A zero-width border on a shaped box paints nothing: a black solid border
// of 0px leaves no dark sliver along the contour.
func TestZeroBorderOnShapedBoxPaintsNothing(t *testing.T) {
	at := shot(t, `<div style="width:100px;height:100px;border:0px solid black;border-radius:50px;corner-shape:bevel;background:green"></div>`)
	for y := 0; y < 110; y++ {
		for x := 0; x < 110; x++ {
			if c := at(x, y); c.R < 8 && c.G < 8 && c.B < 8 {
				t.Fatalf("dark pixel %v at (%d,%d)", c, x, y)
			}
		}
	}
}

// The overflow clip of an element in a 3D rendering context moves with the
// element's own transform: the child plane shows inside the translated box.
func TestOverflowClipFollowsTransformInPreserve3D(t *testing.T) {
	at := shot(t, `<div style="width:100px;height:100px;overflow:clip;transform:translate3d(30px,30px,0);transform-style:preserve-3d"><div style="width:200px;height:200px;background:green;transform:translate3d(10px,10px,0);transform-style:preserve-3d"></div></div>`)
	if got := at(120, 100); got.G != 128 || got.R != 0 {
		t.Errorf("inside the translated clip = %v, want green", got)
	}
	if got := at(135, 100); got != white {
		t.Errorf("past the translated clip = %v, want white", got)
	}
	if got := at(35, 100); got != white {
		t.Errorf("before the child plane = %v, want white", got)
	}
}
