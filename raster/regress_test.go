package raster_test

import (
	"image/color"
	"testing"

	"recursiveai.org/go/onerender/render"
)

// renderPage draws html (with css) on a w by h viewport at scale 1.
func renderPage(t *testing.T, html string, w, h float64, o render.Options) func(x, y int) color.NRGBA {
	t.Helper()
	o.Width, o.Height = w, h
	img, err := render.HTML(html, "", o)
	if err != nil {
		t.Fatal(err)
	}
	return func(x, y int) color.NRGBA { return px(img, x, y) }
}

func want(t *testing.T, what string, got, w color.NRGBA) {
	t.Helper()
	if got != w {
		t.Errorf("%s: pixel is %v, want %v", what, got, w)
	}
}

// An isolated group blends its contents against a transparent backdrop, not
// against what the page painted before it.
func TestIsolationGivesTransparentBackdrop(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><div style="position:absolute;left:0;top:0;width:60px;height:60px;background:#f00"></div>
<div style="isolation:isolate;position:absolute;left:0;top:0;width:60px;height:60px">
<div style="width:40px;height:40px;background:#0f0;mix-blend-mode:screen"></div></div>`, 80, 80, render.Options{})
	// Screen over the red square outside the group would give yellow; inside
	// the isolated group the green is drawn as is and covers the red.
	want(t, "inside isolated group", at(10, 10), color.NRGBA{0, 255, 0, 255})
}

// The root group is isolated too: a blend mode sees a transparent backdrop,
// not the white the surface was cleared to.
func TestRootGroupBlendSeesTransparentBackdrop(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><div style="width:20px;height:20px;background:rgba(0,160,0,.5);mix-blend-mode:soft-light"></div>`, 40, 40, render.Options{})
	want(t, "soft-light over nothing", at(5, 5), color.NRGBA{127, 207, 127, 255})
}

func TestBackgroundClipCutsColourWithoutImage(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><div style="width:20px;height:20px;padding:10px;border:10px solid transparent;background:#00f;background-clip:content-box"></div>`, 60, 60, render.Options{})
	want(t, "border area", at(5, 5), color.NRGBA{255, 255, 255, 255})
	want(t, "padding area", at(15, 15), color.NRGBA{255, 255, 255, 255})
	want(t, "content area", at(30, 30), color.NRGBA{0, 0, 255, 255})
}

func TestFourValueObjectPosition(t *testing.T) {
	// A 2x1 image (red, blue) shown at its own size in a 3x1 box, placed 1px
	// in from the right edge: it covers the first two pixels.
	const dot = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAIAAAABCAYAAAD0In+KAAAAEUlEQVR4nGP4z8Dwn4Hh/38AD/kD/Wj/froAAAAASUVORK5CYII="
	at := renderPage(t, `<body style="margin:0"><img src="`+dot+`" style="display:block;width:3px;height:1px;object-fit:none;object-position:top 0 right 1px">`, 10, 4, render.Options{})
	want(t, "first pixel", at(0, 0), color.NRGBA{255, 0, 0, 255})
	want(t, "second pixel", at(1, 0), color.NRGBA{0, 0, 255, 255})
	want(t, "past the image", at(2, 0), color.NRGBA{255, 255, 255, 255})
}

func TestMixedCaseTransformFunctions(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><div style="width:10px;height:10px;background:#f00;transform:translatey(20px)"></div>`, 40, 40, render.Options{})
	want(t, "moved down", at(5, 25), color.NRGBA{255, 0, 0, 255})
	want(t, "left behind", at(5, 5), color.NRGBA{255, 255, 255, 255})
	at = renderPage(t, `<body style="margin:0"><div style="width:10px;height:10px;background:#f00;transform:translatez(5px) translatey(20px)"></div>`, 40, 40, render.Options{})
	want(t, "moved down with translatez", at(5, 25), color.NRGBA{255, 0, 0, 255})
}

func TestLabColourIsConverted(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><div style="width:10px;height:10px;background:lab(70% -45 0)"></div>`, 20, 20, render.Options{})
	got := at(5, 5)
	if abs(int(got.R)-27) > 2 || abs(int(got.G)-193) > 2 || abs(int(got.B)-169) > 2 {
		t.Errorf("lab(70%% -45 0) painted %v, want about (27,193,169)", got)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestGradientHueMethodLonger(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><div style="width:100px;height:10px;background:linear-gradient(to right in hsl longer hue,red,blue)"></div>`, 120, 20, render.Options{})
	// Longer hue from red (0) to blue (240) goes through green; the shorter
	// way goes through magenta and has no green at all.
	if g := at(50, 5).G; g < 100 {
		t.Errorf("middle of the longer-hue gradient has green %d, want a green hue", g)
	}
}

func TestDarkRootPaintsCanvas(t *testing.T) {
	at := renderPage(t, `<html style="color-scheme:dark"><body style="margin:0"><p>x</p>`, 30, 30, render.Options{DarkScheme: true})
	want(t, "canvas", at(28, 28), color.NRGBA{18, 18, 18, 255})
	at = renderPage(t, `<html style="color-scheme:light dark"><body style="margin:0"><p>x</p>`, 30, 30, render.Options{})
	want(t, "light stays light", at(28, 28), color.NRGBA{255, 255, 255, 255})
}

func TestClassicScrollbarLook(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><div style="width:100px;height:60px;overflow:scroll"><div style="height:300px"></div></div>`, 120, 80, render.Options{ClassicScrollbars: true})
	// A 15px bar at the right edge of the box: light track, dark thumb, and
	// a stepped arrow in the first button.
	want(t, "track", at(98, 40), color.NRGBA{0xfc, 0xfc, 0xfc, 255})
	want(t, "thumb", at(92, 24), color.NRGBA{0x8b, 0x8b, 0x8b, 255})
	want(t, "arrow apex", at(92, 6), color.NRGBA{0x8b, 0x8b, 0x8b, 255})
}

func TestLinkedSheetFontAndImageResolveAgainstSheet(t *testing.T) {
	sheet := `.a{width:10px;height:10px;background-image:url("../img/dot.png")}`
	var asked []string
	o := render.Options{
		BaseURL: "http://host.test/site/pages/home.html",
		Resources: func(u string) ([]byte, bool) {
			asked = append(asked, u)
			if u == "http://host.test/site/css/site.css" {
				return []byte(sheet), true
			}
			return nil, false
		},
	}
	renderPage(t, `<link rel=stylesheet href="../css/site.css"><div class=a></div>`, 20, 20, o)
	found := false
	for _, u := range asked {
		if u == "http://host.test/site/img/dot.png" {
			found = true
		}
	}
	if !found {
		t.Errorf("the image was asked for as %v, want http://host.test/site/img/dot.png", asked)
	}
}

// A page with a blend mode somewhere draws the rest of the page exactly as
// it would without one: a half-covered pixel far from the blending box is not
// rounded through the 8-bit page group.
func TestBlendModeLeavesOtherPixelsUnrounded(t *testing.T) {
	const edge = `<div style="position:absolute;left:0;top:0;width:3px;height:3px;background:#000;transform:translateX(.5px)"></div>`
	plain := renderPage(t, `<body style="margin:0">`+edge, 40, 40, render.Options{})
	blended := renderPage(t, `<body style="margin:0">`+edge+`<div style="position:absolute;left:20px;top:20px;width:10px;height:10px;background:#f00;mix-blend-mode:difference"></div>`, 40, 40, render.Options{})
	want(t, "half covered pixel", blended(0, 1), plain(0, 1))
	if plain(0, 1).R != 128 {
		t.Fatalf("direct drawing gives %v, expected a half-covered pixel of 128", plain(0, 1))
	}
}

// A positioned box paints in the stacking context of its element's nearest
// stacking ancestor, though its containing block lies outside it (CSS 2.2
// section 9.9.1), in tree order with the other boxes of that context: the
// half-transparent blue box that follows it is drawn over it.
func TestPositionedBoxJoinsEnclosingStackingContext(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><div style="isolation:isolate;width:50px;height:50px">
<div style="position:absolute;left:0;top:0;width:20px;height:20px;background:#f00"></div>
<div style="opacity:.5;width:20px;height:20px;background:#00f"></div></div>`, 60, 60, render.Options{})
	got := at(5, 5)
	if got.G != 0 || got.R < 126 || got.R > 129 || got.B < 126 || got.B > 129 {
		t.Errorf("overlap pixel is %v, want blue at half opacity over red", got)
	}
}

// With empty-cells: hide an empty cell shows neither background nor border
// (CSS 2.2 section 17.6.1.1).
func TestEmptyCellsHideInSeparateBorders(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><table style="border-spacing:4px;empty-cells:hide"><tr><td style="background:#f00;padding:0;width:20px;height:20px"></td><td style="padding:0">x</td></tr></table>`, 80, 40, render.Options{})
	want(t, "inside the empty cell", at(10, 10), color.NRGBA{255, 255, 255, 255})
}

// A bullet sits beside the first line of its list item, not above it.
func TestListMarkerFollowsFirstLine(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><ul style="margin:16px 0;padding-left:40px"><li>Hello</li></ul>`, 100, 60, render.Options{})
	if c := at(26, 25); c.R > 64 {
		t.Errorf("no bullet at (26,25): %v", c)
	}
	if c := at(26, 12); c.R < 250 {
		t.Errorf("bullet drawn above its line at (26,12): %v", c)
	}
}

// An inline svg with overflow: visible draws what lies outside its viewport,
// and the viewBox mapping stays where it was.
func TestInlineSVGOverflowVisible(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><svg style="position:absolute;left:20px;top:20px;overflow:visible" width="50" height="50" viewBox="0 0 25 25"><rect x="-5" y="-5" width="10" height="10" fill="#000"/></svg><svg style="position:absolute;left:20px;top:80px" width="50" height="50"><rect x="-5" y="-5" width="10" height="10" fill="#000"/></svg>`, 120, 140, render.Options{})
	black := color.NRGBA{0, 0, 0, 255}
	white := color.NRGBA{255, 255, 255, 255}
	// viewBox scale 2: the square spans -10..10 around the svg origin.
	want(t, "spill above and left", at(15, 15), black)
	want(t, "inside", at(25, 25), black)
	want(t, "past the square", at(35, 35), white)
	want(t, "clipped by default", at(15, 75), white)
	want(t, "default keeps the inside", at(22, 82), black)
}

// An outline around a box with a stroked border-shape grows from the
// stroke's outer edge, which lies half a border width outside the path.
func TestOutlineFollowsBorderShape(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><div style="margin:20px;width:100px;height:40px;box-sizing:border-box;border:10px solid green;outline:solid 2px blue;border-shape:inset(0 round 10px)"></div>`, 160, 80, render.Options{})
	// The path is the half-border box, 5px in; the border's outer edge is
	// the border box at x=20, and the outline covers 18..20.
	want(t, "outline on the left edge", at(19, 40), color.NRGBA{0, 0, 255, 255})
	want(t, "outside the outline", at(17, 40), color.NRGBA{255, 255, 255, 255})
	want(t, "border inside", at(21, 40), color.NRGBA{0, 128, 0, 255})
}

// The picture of a replaced box with shaped corners stays inside the shape's
// padding edge and the border keeps the part of the ring the picture's box
// would cover.
func TestShapedCornersClipPicture(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><img style="display:block;width:200px;height:200px;box-sizing:border-box;border:20px solid blue;border-radius:50%;corner-shape:bevel scoop notch square" src="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAGQAAAAyAQMAAACQ++z9AAAAA1BMVEUA/wA0XsCoAAAAD0lEQVQoFWNgGAWjYGgCAAK8AAEb3eOQAAAAAElFTkSuQmCC">`, 220, 220, render.Options{})
	want(t, "inside the scoop", at(130, 45), color.NRGBA{255, 255, 255, 255})
	want(t, "picture", at(60, 100), color.NRGBA{0, 255, 0, 255})
	want(t, "ring along the bevel", at(104, 21), color.NRGBA{0, 0, 255, 255})
}
