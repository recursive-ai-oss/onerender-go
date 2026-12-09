package raster_test

import (
	"image"
	"testing"

	"recursiveai.org/go/onerender/render"
)

func renderMask(t *testing.T, html string, w, h int, files map[string]string) *image.NRGBA {
	t.Helper()
	opts := render.Options{Width: float64(w), Height: float64(h)}
	if files != nil {
		opts.Resources = func(u string) ([]byte, bool) {
			for k, v := range files {
				if len(u) >= len(k) && u[len(u)-len(k):] == k {
					return []byte(v), true
				}
			}
			return nil, false
		}
	}
	img, err := render.HTML(`<body style="margin:0">`+html, "", opts)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// sameImage fails when the two pages draw different pixels.
func sameImage(t *testing.T, name, got, want string, w, h int, files map[string]string) {
	t.Helper()
	a, b := renderMask(t, got, w, h, files), renderMask(t, want, w, h, files)
	n := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if px(a, x, y) != px(b, x, y) {
				n++
			}
		}
	}
	if n != 0 {
		t.Errorf("%s: %d pixels differ from the reference", name, n)
	}
}

const blueSquare = `<?xml version="1.0"?><svg width="50" height="50" xmlns="http://www.w3.org/2000/svg"><rect width="50" height="50" fill="blue"/></svg>`

// A mask shorthand followed by longhands keeps the longhands: no-repeat stops
// the 50 by 50 tile from filling the box (CSS Masking 1 section 7.1).
func TestMaskShorthandTakesLaterLonghands(t *testing.T) {
	files := map[string]string{"b.svg": blueSquare}
	sameImage(t, "mask shorthand then mask-repeat",
		`<div style="width:100px;height:100px;background:purple;mask:url(b.svg);mask-repeat:no-repeat"></div>`,
		`<div style="width:100px;height:100px;background:purple;mask-image:url(b.svg);mask-repeat:no-repeat"></div>`, 120, 120, files)
	img := renderMask(t, `<div style="width:100px;height:100px;background:purple;mask:url(b.svg);mask-repeat:no-repeat"></div>`, 120, 120, files)
	if c := px(img, 10, 10); c.R != 128 || c.B != 128 {
		t.Errorf("masked corner = %v, want purple", c)
	}
	if c := px(img, 90, 10); c.R != 255 || c.G != 255 {
		t.Errorf("pixel outside the tile = %v, want the page", c)
	}
}

// mask-clip: no-clip leaves the tiles uncut, so a mask that repeats reaches
// past the border box and shows an overflowing child (CSS Masking 1 section
// 7.4).
func TestMaskNoClipShowsOverflow(t *testing.T) {
	const inner = `<div style="position:absolute;left:0;top:0;width:100px;height:50px;background:purple"></div>`
	clipped := renderMask(t, `<div style="position:absolute;width:60px;height:50px;mask-image:url(b.svg);mask-size:100% 100%;mask-clip:border-box">`+inner+`</div>`, 120, 60, map[string]string{"b.svg": blueSquare})
	free := renderMask(t, `<div style="position:absolute;width:60px;height:50px;mask-image:url(b.svg);mask-size:100% 100%;mask-clip:no-clip">`+inner+`</div>`, 120, 60, map[string]string{"b.svg": blueSquare})
	if c := px(clipped, 80, 10); c.G != 255 {
		t.Errorf("border-box clip draws %v at 80,10, want nothing", c)
	}
	if c := px(free, 80, 10); c.R != 128 || c.B != 128 {
		t.Errorf("no-clip draws %v at 80,10, want purple", c)
	}
}

// An SVG mask element is not cut to the mask-clip box: its own region
// decides, so it masks a box-shadow outside the border box too.
func TestSVGMaskRegionReachesBoxShadow(t *testing.T) {
	const defs = `<svg height="0"><mask id="m" x="-100" y="-100" width="300" height="300" maskUnits="userSpaceOnUse"><rect x="-100" y="-100" width="50" height="50" fill="#fff"/></mask></svg>`
	img := renderMask(t, defs+`<div style="margin:100px;width:100px;height:100px;background:red;box-shadow:0 0 0 100px purple;mask-image:url(#m)"></div>`, 320, 320, nil)
	// The shadow's corner square at (0,0)-(50,50) shows; the element's own area does not.
	if c := px(img, 20, 20); c.R != 128 || c.B != 128 {
		t.Errorf("shadow corner = %v, want purple", c)
	}
	if c := px(img, 150, 150); c.R != 255 || c.G != 255 {
		t.Errorf("element area = %v, want masked out", c)
	}
}

// A clipPath named by an inline svg's clip-path but defined in another svg of
// the document clips like one written inside it.
func TestSVGClipPathReferenceAcrossSVGs(t *testing.T) {
	const clip = `<clipPath id="c"><rect x="50" width="50" height="100"/></clipPath>`
	shape := `<rect width="100" height="100" fill="green" clip-path="url(#c)"/>`
	sameImage(t, "clip defined elsewhere",
		`<svg width="0" height="0" style="position:absolute">`+clip+`</svg><svg width="100" height="100">`+shape+`</svg>`,
		`<svg width="100" height="100"><defs>`+clip+`</defs>`+shape+`</svg>`, 120, 120, nil)
	img := renderMask(t, `<svg width="0" height="0" style="position:absolute">`+clip+`</svg><svg width="100" height="100">`+shape+`</svg>`, 120, 120, nil)
	if c := px(img, 10, 10); c.G == 128 {
		t.Errorf("left half = %v, want clipped away", c)
	}
}

// The reference box of a container is the box of what it holds, in its own
// user space, so a clip on a rotated group trims before the rotation applies.
func TestSVGGroupClipUsesContainerBox(t *testing.T) {
	sameImage(t, "inset on a rotated group",
		`<svg width="300" height="300"><g transform="rotate(90 100 100)" style="clip-path: inset(0 100px 0 0)"><rect x="50" y="50" width="200" height="100" fill="green"/></g></svg>`,
		`<svg width="300" height="300"><g transform="rotate(90 100 100)"><rect x="50" y="50" width="100" height="100" fill="green"/></g></svg>`, 300, 300, nil)
}

// view-box names the nearest SVG viewport, placed at the shape's own origin,
// not the shape's box.
func TestSVGViewBoxReferenceBox(t *testing.T) {
	sameImage(t, "view-box on a scaled shape",
		`<svg width="400" height="400"><rect width="200" height="200" transform="scale(2)" style="clip-path: inset(0 300px 0 0) view-box" fill="green"/></svg>`,
		`<svg width="400" height="400"><rect width="100" height="200" transform="scale(2)" fill="green"/></svg>`, 400, 400, nil)
}

// Percentages in a clipPath's shapes are of the viewport for
// clipPathUnits="userSpaceOnUse" when an HTML element refers to it.
func TestClipPathPercentagesOfViewport(t *testing.T) {
	const defs = `<svg><clipPath id="c"><rect x="50%" y="0" width="50%" height="100%"/></clipPath></svg>`
	img := renderMask(t, `<div style="position:absolute;width:100%;height:100%;background:green;clip-path:url(#c)"></div>`+defs, 200, 100, nil)
	if c := px(img, 20, 50); c.G == 128 && c.R == 0 {
		t.Errorf("left half = %v, want clipped away", c)
	}
	if c := px(img, 150, 50); c.G != 128 || c.R != 0 {
		t.Errorf("right half = %v, want green", c)
	}
}

// The content-box of an inline box is its content area inside borders and
// padding, so clip-path against it clips to that area.
func TestClipPathContentBoxOfInline(t *testing.T) {
	img := renderMask(t, `<div style="font:16px/20px Liberation Sans;padding-top:20px"><span style="padding:30px;background:green;clip-path:circle(50%) content-box"><span style="display:inline-block;width:80px;height:10px"></span></span></div>`, 200, 100, nil)
	green := 0
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			if c := px(img, x, y); c.G == 128 && c.R == 0 {
				green++
			}
		}
	}
	if green == 0 {
		t.Fatal("an inline box with clip-path against its content box paints nothing")
	}
	// Left padding edge: outside the content box, so never painted.
	if c := px(img, 5, 40); c.G == 128 && c.R == 0 {
		t.Errorf("padding area painted %v", c)
	}
}

// polygon(round ...) rounds the corners.
func TestClipPathPolygonRound(t *testing.T) {
	img := renderMask(t, `<div style="width:100px;height:100px;background:green;clip-path:polygon(round 30px, 0 0, 100% 0, 100% 100%, 0 100%)"></div>`, 120, 120, nil)
	if c := px(img, 1, 1); c.G == 128 && c.R == 0 {
		t.Errorf("rounded corner pixel = %v, want clipped", c)
	}
	if c := px(img, 50, 50); c.G != 128 {
		t.Errorf("centre = %v, want green", c)
	}
}

// The clip property is no stacking context: a descendant with a z-index above
// an earlier positioned sibling's still paints above it.
func TestClipPropertyMakesNoStackingContext(t *testing.T) {
	img := renderMask(t, `<style>div{position:absolute;width:50px;height:50px}</style><div style="background:red;z-index:1"></div><div style="clip:rect(0,50px,50px,0)"><div style="background:green;z-index:3"></div></div>`, 60, 60, nil)
	if c := px(img, 25, 25); c.G != 128 || c.R != 0 {
		t.Errorf("pixel = %v, want green over red", c)
	}
}

// The clip property cuts a fixed descendant too, although its box hangs from
// the viewport.
func TestClipPropertyClipsFixedDescendant(t *testing.T) {
	img := renderMask(t, `<style>#a{position:absolute;width:50px;height:50px;background:lime;clip:rect(0,auto,auto,0)}#f{position:fixed;top:0;left:0;width:50px;height:50px}#c{width:50px;height:50px;background:red;transform:translateY(50px)}</style><div id=a><div id=f><div id=c></div></div></div>`, 60, 120, nil)
	if c := px(img, 25, 75); c.R == 255 && c.G == 0 {
		t.Errorf("fixed descendant outside the clip painted %v", c)
	}
}

// The cascade serializes a string with its quotes escaped, so a single-quoted
// data: URL holding double quotes must still decode to its image.
func TestDataURLWithQuotesInStyleSheet(t *testing.T) {
	img := renderMask(t, `<style>div{width:50px;height:50px;background:url('data:image/svg+xml,%3Csvg xmlns="http://www.w3.org/2000/svg" width="50" height="50"%3E%3Crect width="50" height="50" fill="black"/%3E%3C/svg%3E')}</style><div></div>`, 60, 60, nil)
	if c := px(img, 10, 10); c.R != 0 || c.G != 0 || c.B != 0 {
		t.Errorf("pixel = %v, want black", c)
	}
}

// The collapsed borders of the cells in a positioned row still paint, over the
// row's backgrounds.
func TestCollapsedBordersInPositionedRow(t *testing.T) {
	img := renderMask(t, `<style>td{width:50px;height:50px;background:yellow;padding:0;border:1px solid blue}</style><table style="border-collapse:collapse;margin:0"><tr style="position:relative"><td></td><td></td></tr></table>`, 120, 60, nil)
	for _, p := range [][2]int{{25, 0}, {0, 25}} {
		if c := px(img, p[0], p[1]); c.B != 255 || c.R != 0 {
			t.Errorf("pixel %v = %v, want the blue border", p, c)
		}
	}
}

// A cell that spans rows takes the colour of the row it starts in over its
// whole box.
func TestRowColourFillsSpanningCell(t *testing.T) {
	img := renderMask(t, `<style>td{width:50px;height:50px;padding:0}</style><table style="border-spacing:10px"><tr style="background:lightgreen"><td></td><td rowspan=2></td></tr><tr><td></td></tr></table>`, 150, 150, nil)
	if c := px(img, 90, 100); c.R != 144 || c.G != 238 {
		t.Errorf("lower part of the spanning cell = %v, want light green", c)
	}
	if c := px(img, 35, 100); c.R != 255 || c.G != 255 {
		t.Errorf("cell of the second row = %v, want the page", c)
	}
}
