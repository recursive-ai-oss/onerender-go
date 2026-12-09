package raster_test

import (
	"image"
	"testing"

	"recursiveai.org/go/onerender/render"
)

// renderMaskRoot draws a page whose root element carries the given style rules.
func renderMaskRoot(t *testing.T, css, body string, w, h int) *image.NRGBA {
	t.Helper()
	img, err := render.HTML(`<!doctype html><style>`+css+`body{margin:0}</style>`+body, "", render.Options{Width: float64(w), Height: float64(h)})
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// The transform of the root element moves the page's content, not the
// canvas colour behind it (CSS Transforms 1 section 2).
func TestRootElementTransformMovesContent(t *testing.T) {
	img := renderMask(t, `<div style="width:100px;height:100px;background:red"></div>`, 200, 200, nil)
	if c := px(img, 10, 10); c.R != 255 || c.G != 0 {
		t.Fatalf("untransformed box at the corner = %v, want red", c)
	}
	img = renderMaskRoot(t, `html{transform:scale(-1);width:200px;height:200px;background:white}`, `<div style="width:100px;height:100px;background:red"></div>`, 200, 200)
	if c := px(img, 10, 10); c.G != 255 {
		t.Errorf("corner after scale(-1) = %v, want white", c)
	}
	if c := px(img, 190, 190); c.R != 255 || c.G != 0 {
		t.Errorf("opposite corner after scale(-1) = %v, want red", c)
	}
}

// Planes of one 3D context that lie in the same plane draw the same pixels
// however their transforms are written, also under a transformed ancestor
// (CSS Transforms 2 section 3D Rendering Contexts).
func TestPlaneUnderTransformedAncestorIsNotCut(t *testing.T) {
	page := func(tr string) string {
		return `<style>#c{transform:translate(-100px,-100px);width:300px;height:300px;perspective:300px}` +
			`#c>div{width:100%;height:100%;transform-style:preserve-3d;transform:translateZ(-150px) rotateZ(45deg)}` +
			`#c>div>div{width:100%;height:100%;position:absolute;background:rgba(3,121,255,.3);box-sizing:border-box;border:3px solid black;transform:` + tr + `}</style>` +
			`<div id=c><div><div></div></div></div>`
	}
	a := renderMask(t, page("rotateY(90deg) translateZ(150px)"), 400, 300, nil)
	b := renderMask(t, page("rotateZ(90deg) rotateX(90deg) translateZ(150px)"), 400, 300, nil)
	n := 0
	for y := 0; y < 300; y++ {
		for x := 0; x < 400; x++ {
			ca, cb := px(a, x, y), px(b, x, y)
			if d := int(ca.R) - int(cb.R); d > 2 || d < -2 {
				n++
			} else if d := int(ca.B) - int(cb.B); d > 2 || d < -2 {
				n++
			}
		}
	}
	if n != 0 {
		t.Errorf("%d pixels differ between two writings of one plane", n)
	}
}

// The hole of an inset shadow follows the padding edge pulled in by the
// spread, keeping the size of notched corners (CSS Borders 4 section 3.9).
func TestInsetShadowSpreadKeepsNotchSize(t *testing.T) {
	img := renderMask(t, `<div style="width:200px;height:200px;box-sizing:border-box;corner-shape:bevel notch squircle scoop;border-radius:20%;background:green;border:20px solid purple;box-shadow:-5px 5px 0 10px blue inset"></div>`, 220, 220, nil)
	if c := px(img, 128, 62); c.B != 255 || c.G != 0 {
		t.Errorf("inside the notch of the hole = %v, want the shadow colour", c)
	}
	if c := px(img, 100, 100); c.G != 128 || c.R != 0 {
		t.Errorf("middle of the hole = %v, want green", c)
	}
}

// A gradient through a polar space follows the curve closely where it
// leaves the sRGB gamut (CSS Color 4 section 12).
func TestPolarGradientTracksGamutEdge(t *testing.T) {
	img := renderMask(t, `<div style="width:100px;height:40px;background:linear-gradient(to right in lch longer hue,red,blue)"></div>`, 100, 40, nil)
	// lch(54.29 106.84 40.86) to lch(29.57 131.2 301.36) at 28.5%, clipped.
	if c := px(img, 28, 20); c.R < 34 || c.R > 36 || c.G < 130 || c.G > 131 {
		t.Errorf("pixel = %v, want about (35, 130, 0)", c)
	}
}

// filter() applies its functions to the image after it is placed, in a mask
// as in any image position (Filter Effects 1 section 6).
func TestMaskImageFilterFunction(t *testing.T) {
	const png = `url(data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAMAAAADCAYAAABWKLW/AAAAEUlEQVR4nGP438HwH4YZcHIAvXcWt9YbiPwAAAAASUVORK5CYII=)`
	plain := renderMask(t, `<div style="width:60px;height:60px;background:blue;mask:`+png+` 0 0/60px 60px no-repeat"></div>`, 80, 80, nil)
	if c := px(plain, 30, 30); c.B != 255 || c.R != 0 {
		t.Fatalf("plain mask pixel = %v, want blue", c)
	}
	half := renderMask(t, `<div style="width:60px;height:60px;background:blue;mask:filter(`+png+`, opacity(0.5)) 0 0/60px 60px no-repeat"></div>`, 80, 80, nil)
	if c := px(half, 30, 30); c.R < 120 || c.R > 136 || c.B != 255 {
		t.Errorf("mask through opacity(0.5) pixel = %v, want blue at half strength", c)
	}
}

// background-attachment: fixed positions against the viewport, except inside
// a transformed box where it paints as scroll (CSS Transforms 1 section 2).
func TestFixedBackgroundInsideTransformPaintsAsScroll(t *testing.T) {
	page := func(extra string) string {
		return `<div style="margin-left:30px;width:100px;height:40px;` + extra + `background:linear-gradient(90deg,red 50%,blue 50%) fixed;background-size:40px 40px"></div>`
	}
	img := renderMask(t, page(""), 200, 100, nil)
	if c := px(img, 35, 10); c.B != 255 || c.R != 0 {
		t.Errorf("fixed background at x=35 = %v, want blue (viewport origin)", c)
	}
	img = renderMask(t, page("transform:translateX(0);"), 200, 100, nil)
	if c := px(img, 35, 10); c.R != 255 || c.B != 0 {
		t.Errorf("fixed background inside transform at x=35 = %v, want red (box origin)", c)
	}
}
