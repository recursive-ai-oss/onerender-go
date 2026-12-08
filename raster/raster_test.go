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
