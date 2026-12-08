package raster_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	_ "recursiveai.org/go/onerender/defaultfonts"
	"recursiveai.org/go/onerender/raster"
	"recursiveai.org/go/onerender/render"
)

func px(img *image.NRGBA, x, y int) color.NRGBA { return img.NRGBAAt(x, y) }

func red() onerender.Paint   { return onerender.SolidPaint(onerender.Color{R: 1, A: 1}) }
func blue() onerender.Paint  { return onerender.SolidPaint(onerender.Color{B: 1, A: 1}) }
func black() onerender.Color { return onerender.Color{A: 1} }

func TestFillRectIsExact(t *testing.T) {
	l := onerender.NewDisplayList()
	if err := l.FillRect(1, onerender.Rect{X: 2, Y: 3, W: 4, H: 5}, red()); err != nil {
		t.Fatal(err)
	}
	img, err := raster.Render(l, 10, 10, raster.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 10; y++ {
		for x := 0; x < 10; x++ {
			want := color.NRGBA{255, 255, 255, 255}
			if x >= 2 && x < 6 && y >= 3 && y < 8 {
				want = color.NRGBA{255, 0, 0, 255}
			}
			if got := px(img, x, y); got != want {
				t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestDevicePixelRatioScales(t *testing.T) {
	l := onerender.NewDisplayList()
	l.FillRect(1, onerender.Rect{X: 1, Y: 1, W: 2, H: 2}, red())
	img, err := raster.Render(l, 8, 8, raster.Options{DevicePixelRatio: 2})
	if err != nil {
		t.Fatal(err)
	}
	if px(img, 2, 2) != (color.NRGBA{255, 0, 0, 255}) || px(img, 5, 5) != (color.NRGBA{255, 0, 0, 255}) || px(img, 6, 6) != (color.NRGBA{255, 255, 255, 255}) {
		t.Fatalf("scaled rectangle is wrong: %v %v %v", px(img, 2, 2), px(img, 5, 5), px(img, 6, 6))
	}
}

func TestGroupOpacity(t *testing.T) {
	l := onerender.NewDisplayList()
	l.PushGroup(1, 0.5, onerender.BlendNormal)
	l.FillRect(2, onerender.Rect{W: 4, H: 4}, blue())
	l.PopGroup()
	img, _ := raster.Render(l, 4, 4, raster.Options{})
	got := px(img, 1, 1)
	if got.R < 127 || got.R > 129 || got.B != 255 {
		t.Fatalf("half-transparent blue over white = %v", got)
	}
}

func TestClipRectCutsContent(t *testing.T) {
	l := onerender.NewDisplayList()
	l.PushClipRect(1, onerender.Rect{X: 2, Y: 2, W: 2, H: 2})
	l.FillRect(2, onerender.Rect{W: 8, H: 8}, red())
	l.PopClip()
	img, _ := raster.Render(l, 8, 8, raster.Options{})
	if px(img, 1, 1) != (color.NRGBA{255, 255, 255, 255}) || px(img, 2, 2) != (color.NRGBA{255, 0, 0, 255}) || px(img, 4, 4) != (color.NRGBA{255, 255, 255, 255}) {
		t.Fatal("clip did not cut the fill to its rectangle")
	}
}

func TestTransparentBackground(t *testing.T) {
	l := onerender.NewDisplayList()
	img, _ := raster.Render(l, 2, 2, raster.Options{Background: color.Transparent})
	if px(img, 0, 0).A != 0 {
		t.Fatal("surface is not transparent")
	}
}

func TestOpenScopeAndLimits(t *testing.T) {
	l := onerender.NewDisplayList()
	l.PushGroup(1, 0.5, onerender.BlendNormal)
	if _, err := raster.Render(l, 4, 4, raster.Options{}); !errors.Is(err, raster.ErrList) {
		t.Fatalf("open scope: %v", err)
	}
	for _, sz := range [][2]int{{0, 5}, {raster.MaxDimension + 1, 1}, {raster.MaxDimension, raster.MaxDimension}} {
		if _, err := raster.Render(onerender.NewDisplayList(), sz[0], sz[1], raster.Options{}); !errors.Is(err, raster.ErrLimit) {
			t.Fatalf("size %v: %v", sz, err)
		}
	}
}

func TestLinearGradient(t *testing.T) {
	l := onerender.NewDisplayList()
	p, err := l.AddGradient(onerender.Gradient{Kind: onerender.PaintLinear, From: [2]float64{0, 0}, To: [2]float64{10, 0}},
		[]onerender.GradientStop{{Offset: 0, Color: onerender.Color{A: 1}}, {Offset: 1, Color: onerender.Color{R: 1, G: 1, B: 1, A: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	l.FillRect(1, onerender.Rect{W: 10, H: 2}, p)
	img, _ := raster.Render(l, 10, 2, raster.Options{})
	if g := px(img, 0, 0).R; g > 20 {
		t.Fatalf("left end %d", g)
	}
	if g := px(img, 9, 0).R; g < 235 {
		t.Fatalf("right end %d", g)
	}
	if m := px(img, 4, 0).R; m < 90 || m > 130 {
		t.Fatalf("middle %d", m)
	}
}

func TestBorderRingKeepsInside(t *testing.T) {
	l := onerender.NewDisplayList()
	s := onerender.BorderSide{Style: onerender.BorderSolid, Width: 2, Color: black()}
	l.DrawBorder(1, onerender.Rect{X: 1, Y: 1, W: 8, H: 8}, onerender.Radii{}, [4]onerender.BorderSide{s, s, s, s})
	img, _ := raster.Render(l, 10, 10, raster.Options{})
	if px(img, 5, 5) != (color.NRGBA{255, 255, 255, 255}) || px(img, 1, 5) != (color.NRGBA{0, 0, 0, 255}) || px(img, 2, 5) != (color.NRGBA{0, 0, 0, 255}) || px(img, 3, 5) != (color.NRGBA{255, 255, 255, 255}) {
		t.Fatal("border ring is wrong")
	}
	// A seamless ring: the diagonal corner pixels are solid.
	if px(img, 1, 1) != (color.NRGBA{0, 0, 0, 255}) || px(img, 2, 2) != (color.NRGBA{0, 0, 0, 255}) {
		t.Fatalf("corner shows a seam: %v %v", px(img, 1, 1), px(img, 2, 2))
	}
}

func complexList() *onerender.DisplayList {
	l := onerender.NewDisplayList()
	l.FillRoundedRect(1, onerender.Rect{X: 3, Y: 3, W: 40, H: 30}, onerender.Radii{6, 6, 6, 6, 6, 6, 6, 6}, red())
	l.DrawShadow(2, onerender.Rect{X: 3, Y: 3, W: 40, H: 30}, onerender.Radii{6, 6, 6, 6, 6, 6, 6, 6}, onerender.ShadowData{Color: onerender.Color{A: 0.5}, Offset: [2]float64{2, 3}, Blur: 6})
	l.PushGroup(3, 0.6, onerender.BlendMultiply)
	l.PushClipRoundedRect(4, onerender.Rect{X: 20, Y: 10, W: 40, H: 40}, onerender.Radii{20, 20, 20, 20, 20, 20, 20, 20})
	l.FillRect(5, onerender.Rect{X: 10, Y: 10, W: 60, H: 60}, blue())
	l.PopClip()
	l.PopGroup()
	l.PushFilter(6, []onerender.FilterOp{{Kind: onerender.FilterBlur, A: 2}, {Kind: onerender.FilterSepia, A: 1}})
	l.FillRect(7, onerender.Rect{X: 40, Y: 40, W: 10, H: 10}, red())
	l.PopFilter()
	return l
}

func TestRegionEqualsFullRender(t *testing.T) {
	l := complexList()
	full, err := raster.Render(l, 80, 80, raster.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, rg := range []image.Rectangle{image.Rect(0, 0, 80, 80), image.Rect(10, 5, 50, 45), image.Rect(35, 35, 70, 70), image.Rect(-5, -5, 3, 3)} {
		img := image.NewNRGBA(image.Rect(0, 0, 80, 80))
		for i := range img.Pix {
			img.Pix[i] = 0x7f
		}
		if err := raster.DrawRegion(img, rg, l, raster.Options{}); err != nil {
			t.Fatal(err)
		}
		rg = rg.Intersect(img.Bounds())
		for y := 0; y < 80; y++ {
			for x := 0; x < 80; x++ {
				got := px(img, x, y)
				if image.Pt(x, y).In(rg) {
					if got != px(full, x, y) {
						t.Fatalf("region %v pixel (%d,%d) = %v, full render has %v", rg, x, y, got, px(full, x, y))
					}
				} else if got != (color.NRGBA{0x7f, 0x7f, 0x7f, 0x7f}) {
					t.Fatalf("region %v touched (%d,%d)", rg, x, y)
				}
			}
		}
	}
}

func TestDeterministic(t *testing.T) {
	a, _ := raster.Render(complexList(), 80, 80, raster.Options{})
	b, _ := raster.Render(complexList(), 80, 80, raster.Options{})
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("two renders of one list differ")
	}
}

func TestHTMLHappyPath(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0;background:#f00"><div style="width:5px;height:5px;background:#00f"></div>`, "", render.Options{Width: 10, Height: 10})
	if err != nil {
		t.Fatal(err)
	}
	if px(img, 2, 2) != (color.NRGBA{0, 0, 255, 255}) || px(img, 8, 8) != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatalf("page pixels: %v %v", px(img, 2, 2), px(img, 8, 8))
	}
	var buf bytes.Buffer
	if err := render.PNG(&buf, "<p>hi</p>", "p{color:red}", render.Options{Width: 20, Height: 20}); err != nil || buf.Len() < 50 || string(buf.Bytes()[1:4]) != "PNG" {
		t.Fatalf("png: %v, %d bytes", err, buf.Len())
	}
}

func TestDeepNestingDoesNotRecurse(t *testing.T) {
	l := onerender.NewDisplayList()
	n := 0
	for i := 0; i < onerender.ListMaxScopeDepth-1; i++ {
		if l.PushClipRect(onerender.ItemID(i+1), onerender.Rect{W: 100, H: 100}) != nil {
			break
		}
		n++
	}
	l.FillRect(onerender.ItemID(n+10), onerender.Rect{W: 5, H: 5}, red())
	for i := 0; i < n; i++ {
		l.PopClip()
	}
	if _, err := raster.Render(l, 10, 10, raster.Options{}); err != nil {
		t.Fatal(err)
	}
}

func pageFor(tb testing.TB, html string) *onerender.Page {
	tb.Helper()
	doc, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		tb.Fatal(err)
	}
	p := onerender.NewPage(onerender.Options{Width: 1280, Height: 800, Fonts: onerender.NewRegisteredFonts()})
	if err := p.LoadDocument(doc); err != nil {
		tb.Fatal(err)
	}
	p.Layout()
	return p
}

// A translucent element with a backdrop filter shows the filtered backdrop at
// its opacity: inverting white at one half over green gives the mean of the
// two.
func TestBackdropFilterUnderGroupOpacity(t *testing.T) {
	l := onerender.NewDisplayList()
	l.FillRect(1, onerender.Rect{W: 20, H: 20}, onerender.SolidPaint(onerender.Color{G: 0.5, A: 1}))
	l.SetNode(7)
	l.PushGroup(2, 0.5, onerender.BlendNormal)
	if err := l.DrawBackdropFilter(3, onerender.Rect{X: 5, Y: 5, W: 10, H: 10}, onerender.Radii{}, []onerender.FilterOp{{Kind: onerender.FilterInvert, A: 1}}); err != nil {
		t.Fatal(err)
	}
	l.PopGroup()
	img, err := raster.Render(l, 20, 20, raster.Options{})
	if err != nil {
		t.Fatal(err)
	}
	// inverted green (255,127,255) at half over green (0,127,0)
	in, out := px(img, 10, 10), px(img, 2, 2)
	if in.R < 120 || in.R > 135 || in.B < 120 || in.B > 135 || in.G < 120 || in.G > 135 {
		t.Errorf("inside = %v, want about (128,128,128)", in)
	}
	if out != (color.NRGBA{0, 127, 0, 255}) && (out.G < 126 || out.G > 128 || out.R != 0 || out.B != 0) {
		t.Errorf("outside = %v, want the green kept", out)
	}
}

// A filter element reached through url() on an HTML element runs over the
// element's pixels: a colour matrix turns red into blue, and a flood fills
// the region even where the box paints nothing.
func TestSVGFilterOnHTMLElement(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0"><svg width="0" height="0"><filter id="m" color-interpolation-filters="sRGB"><feColorMatrix values="0 0 0 0 0, 0 0 0 0 0, 1 0 0 0 0, 0 0 0 1 0"/></filter>
<filter id="f" x="0" y="0" width="1" height="1" color-interpolation-filters="sRGB"><feFlood flood-color="green"/></filter></svg>
<div style="position:absolute;left:0;top:0;width:20px;height:20px;background:red;filter:url(#m)"></div>
<div style="position:absolute;left:40px;top:0;width:20px;height:20px;visibility:hidden;filter:url(#f)"></div>`, "", render.Options{Width: 80, Height: 30})
	if err != nil {
		t.Fatal(err)
	}
	if c := px(img, 10, 10); c.R != 0 || c.G != 0 || c.B != 255 || c.A != 255 {
		t.Errorf("matrix filter pixel = %v, want blue", c)
	}
	if c := px(img, 50, 10); c.R != 0 || c.G != 128 || c.B != 0 || c.A != 255 {
		t.Errorf("flood pixel = %v, want green", c)
	}
	if c := px(img, 70, 10); c != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("pixel outside = %v, want the white page", c)
	}
}

// cross-fade() mixes its images by their shares: equal shares of red and blue
// make purple, an unnamed share takes what is left, and shares that leave
// room let the page show through.
func TestCrossFadeBackground(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0"><div style="width:10px;height:10px;background-image:cross-fade(50% #f00, 50% #00f)"></div>
<div style="width:10px;height:10px;background-image:cross-fade(50% #f00, #00f)"></div>
<div style="width:10px;height:10px;background-image:cross-fade(30% #f00, 30% #f00)"></div>`, "", render.Options{Width: 10, Height: 30})
	if err != nil {
		t.Fatal(err)
	}
	near := func(c color.NRGBA, r, g, b uint8) bool {
		d := func(a, b uint8) int {
			if a > b {
				return int(a - b)
			}
			return int(b - a)
		}
		return d(c.R, r) <= 2 && d(c.G, g) <= 2 && d(c.B, b) <= 2
	}
	if c := px(img, 5, 5); !near(c, 128, 0, 128) {
		t.Errorf("equal shares: %v, want purple", c)
	}
	if c := px(img, 5, 15); !near(c, 128, 0, 128) {
		t.Errorf("unnamed share: %v, want purple", c)
	}
	if c := px(img, 5, 25); !near(c, 255, 102, 102) {
		t.Errorf("partial shares: %v, want 60%% red over white", c)
	}
}

// A filtered element whose content lies outside its own (empty) box still
// filters that content, and the filter region is a share of the content's
// extent.
func TestSVGFilterOnContentOutsideBox(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0"><svg width="0" height="0"><filter id="f" x="0" y="0" width="50%" height="100%" color-interpolation-filters="sRGB"><feComponentTransfer><feFuncG type="linear" slope="0"/><feFuncB type="linear" slope="0"/></feComponentTransfer></filter></svg>
<div style="position:absolute;left:0;top:20px;filter:url(#f)"><div style="position:absolute;width:20px;height:20px;background:#808080"></div></div>`, "", render.Options{Width: 40, Height: 50})
	if err != nil {
		t.Fatal(err)
	}
	if c := px(img, 5, 25); c != (color.NRGBA{128, 0, 0, 255}) {
		t.Errorf("left half = %v, want the red channel kept", c)
	}
	if c := px(img, 15, 25); c != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("right half = %v, want outside the filter region", c)
	}
}

// The filter region of an element with a CSS box takes its numbers in
// objectBoundingBox units: a length or calc() adds its px value to the
// fraction, and a font unit counts as its px value (Filter Effects 1 section
// 4.3).
func TestSVGFilterRegionUnits(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0"><svg width="0" height="0"><filter id="c" x="0" y="0" width="calc(25% + 0.25px)" height="1" color-interpolation-filters="sRGB"><feFlood flood-color="green"/></filter>
<filter id="e" x="0" y="0" width="1em" height="1" font-size="10px" color-interpolation-filters="sRGB"><feFlood flood-color="green"/></filter></svg>
<div style="width:200px;height:10px;background:red;filter:url(#c)"></div>
<div style="width:10px;height:10px;background:red;filter:url(#e)"></div>`, "", render.Options{Width: 220, Height: 30})
	if err != nil {
		t.Fatal(err)
	}
	green := color.NRGBA{0, 128, 0, 255}
	if a, b := px(img, 99, 5), px(img, 101, 5); a != green || b == green {
		t.Errorf("calc region edge: %v then %v, want green up to x=100", a, b)
	}
	if a, b := px(img, 99, 15), px(img, 101, 15); a != green || b == green {
		t.Errorf("em region edge: %v then %v, want green up to x=100", a, b)
	}
}

// A backdrop filter is composited over the backdrop, so one that lowers alpha
// leaves the backdrop's colour; a blur so large that it mixes the whole box
// gives the box's mean colour and takes nothing from outside it; and an
// element's own filter runs over its backdrop filter's result.
func TestBackdropFilterRules(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0"><div style="position:absolute;left:0;top:0;width:10px;height:10px;background:#f00"></div>
<div style="position:absolute;left:10px;top:0;width:10px;height:10px;background:#0f0"></div>
<div style="position:absolute;left:0;top:0;width:20px;height:10px;backdrop-filter:blur(100000px)"></div>
<div style="position:absolute;left:0;top:20px;width:10px;height:10px;background:#00f"></div>
<div style="position:absolute;left:0;top:20px;width:10px;height:10px;backdrop-filter:opacity(50%)"></div>
<div style="position:absolute;left:0;top:40px;width:20px;height:10px;background:#008000"></div>
<div style="position:absolute;left:0;top:40px;width:20px;height:10px;filter:invert(1);backdrop-filter:blur(1px)"></div>`, "", render.Options{Width: 30, Height: 60})
	if err != nil {
		t.Fatal(err)
	}
	if c := px(img, 2, 5); c != (color.NRGBA{128, 128, 0, 255}) {
		t.Errorf("large blur = %v, want the mean of the box", c)
	}
	if c := px(img, 25, 5); c != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("outside the box = %v, want the page", c)
	}
	if c := px(img, 5, 25); c != (color.NRGBA{0, 0, 255, 255}) {
		t.Errorf("opacity backdrop filter = %v, want the backdrop kept", c)
	}
	if c := px(img, 10, 45); c != (color.NRGBA{255, 127, 255, 255}) {
		t.Errorf("filter over backdrop = %v, want the inverted backdrop", c)
	}
}

// An element with a backdrop filter is a backdrop root: a descendant's
// backdrop filter sees only what the root holds, not the page behind it.
func TestBackdropRootHidesPage(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0;background:#0ff"><div style="position:relative;width:10px;height:10px;background:green;backdrop-filter:invert(0)"><div style="position:relative;left:10px;width:10px;height:10px;backdrop-filter:invert(1)"></div></div>`, "", render.Options{Width: 30, Height: 20})
	if err != nil {
		t.Fatal(err)
	}
	if c := px(img, 15, 5); c != (color.NRGBA{0, 255, 255, 255}) {
		t.Errorf("pixel behind the child = %v, want the page colour unfiltered", c)
	}
}
