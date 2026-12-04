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
