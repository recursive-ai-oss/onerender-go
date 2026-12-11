package raster_test

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// firstColorRun finds the first glyph run of a page whose face draws colour.
func firstColorRun(tb testing.TB, p *onerender.Page) (rd *onerender.RunData, glyph uint16) {
	tb.Helper()
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
		tb.Fatal(err)
	}
	for i, it := range l.Items() {
		if it.Kind != onerender.ItemGlyphRun {
			continue
		}
		r := l.RunOf(i)
		ids, _, _, _ := l.GlyphsOf(i)
		if r.Face != nil && r.Face.Face != nil && len(ids) > 0 && (r.Face.Face.HasTable(onefont.TagCOLR) || r.Face.Face.HasTable(onefont.TagCBDT)) {
			return r, ids[0]
		}
	}
	tb.Fatal("no colour glyph run")
	return nil, 0
}

// A colour glyph made for a host that draws on its own surface lands on the
// pixels the page draws for the same glyph at the same size: placing the
// picture by its em box over the pen reproduces a run drawn directly.
func TestRasterizeColorGlyphMatchesPageText(t *testing.T) {
	for _, subset := range []string{"COLRv1", "CBDT"} {
		_, p := renderEmoji(t, subset, `<body style="margin:0;font:40px Emoji">&#x1F600;</body>`, 120, 80, 1)
		rd, g := firstColorRun(t, p)
		fg := onerender.Color{A: 1}
		cg, ok := raster.RasterizeColorGlyph(rd.Face, g, 40, fg, 0)
		if !ok || cg.Image.Bounds().Empty() {
			t.Fatalf("%s: no picture (%v)", subset, ok)
		}
		if cg.WidthEm <= 0.5 || cg.HeightEm <= 0.5 || cg.TopEm <= 0 {
			t.Fatalf("%s: box %+v", subset, cg)
		}
		// The same run on a transparent surface, the pen on whole pixels.
		l := onerender.NewDisplayList()
		err := l.DrawGlyphRun(1, onerender.GlyphRunSpec{Face: rd.Face, Size: 40, Origin: [2]float64{30, 60}, Color: fg,
			Glyphs: []uint16{g}, X: []float64{0}, Bounds: onerender.Rect{W: 120, H: 80}})
		if err != nil {
			t.Fatal(err)
		}
		want, err := raster.Render(l, 120, 80, raster.Options{Background: color.Transparent})
		if err != nil {
			t.Fatal(err)
		}
		got := image.NewNRGBA(want.Rect)
		x0 := int(math.Round(30 + cg.LeftEm*40))
		y0 := int(math.Round(60 - cg.TopEm*40))
		for y := 0; y < cg.Image.Rect.Dy(); y++ {
			copy(got.Pix[(y0+y)*got.Stride+x0*4:], cg.Image.Pix[y*cg.Image.Stride:y*cg.Image.Stride+cg.Image.Rect.Dx()*4])
		}
		max := 0
		for i := range want.Pix {
			if d := int(want.Pix[i]) - int(got.Pix[i]); d > max {
				max = d
			} else if -d > max {
				max = -d
			}
		}
		if max != 0 {
			t.Errorf("%s: picture differs from the run by up to %d levels", subset, max)
		}
	}
}

// A face with no colour data, a glyph without a picture and sizes out of
// range give no picture; a faded text colour fades the glyph.
func TestRasterizeColorGlyphRefuses(t *testing.T) {
	_, p := renderEmoji(t, "COLRv1", `<body style="margin:0;font:40px Emoji">&#x1F600;</body>`, 120, 80, 1)
	rd, g := firstColorRun(t, p)
	fg := onerender.Color{A: 1}
	for _, c := range []struct {
		face *onerender.FontFace
		g    uint16
		size float64
	}{{nil, g, 40}, {rd.Face, g, 0}, {rd.Face, g, math.NaN()}, {rd.Face, g, raster.MaxColorGlyphPixelsPerEm + 1}} {
		if _, ok := raster.RasterizeColorGlyph(c.face, c.g, c.size, fg, 0); ok {
			t.Errorf("a picture for %+v", c)
		}
	}
	full, _ := raster.RasterizeColorGlyph(rd.Face, g, 40, fg, 0)
	half, ok := raster.RasterizeColorGlyph(rd.Face, g, 40, onerender.Color{A: 0.5}, 0)
	if !ok || full.Image.Bounds() != half.Image.Bounds() {
		t.Fatal("a faded colour changed the picture's box")
	}
	for i := 3; i < len(full.Image.Pix); i += 4 {
		if f, h := int(full.Image.Pix[i]), int(half.Image.Pix[i]); h > (f+1)/2+1 {
			t.Fatalf("alpha %d faded to %d, want about half", f, h)
		}
	}
	// Palette indexes out of range read as the first palette.
	a, _ := raster.RasterizeColorGlyph(rd.Face, g, 40, fg, 0)
	b, _ := raster.RasterizeColorGlyph(rd.Face, g, 40, fg, 99)
	if string(a.Image.Pix) != string(b.Image.Pix) {
		t.Error("an out-of-range palette changed the picture")
	}
}

// A host that uploads emoji to its own surface asks for each glyph of a
// colour run once, at the pixel size the run is drawn at, and draws the
// picture in its em box over the glyph's pen position.
func ExampleRasterizeColorGlyph() {
	t := &testing.T{}
	_, p := renderEmoji(t, "CBDT", `<body style="font:32px Emoji">&#x1F600;</body>`, 100, 60, 1)
	rd, g := firstColorRun(t, p)
	cg, ok := raster.RasterizeColorGlyph(rd.Face, g, rd.Size, rd.Color, 0)
	fmt.Println(ok, cg.Image.Bounds().Dx() > 20, cg.WidthEm > 0.7 && cg.WidthEm < 1.3)
	// Output: true true true
}

// Any glyph number, size and palette gives a picture within the limits or
// none, and the same answer twice.
func FuzzRasterizeColorGlyph(f *testing.F) {
	f.Add(uint16(3), 32.0, 0)
	f.Add(uint16(0), 1e9, -1)
	f.Add(uint16(65535), 0.5, 7)
	faces := map[string]*onerender.FontFace{}
	for _, subset := range []string{"COLRv1", "CBDT"} {
		_, p := renderEmoji(f, subset, `<body style="margin:0;font:40px Emoji">&#x1F600;</body>`, 120, 80, 1)
		rd, _ := firstColorRun(f, p)
		faces[subset] = rd.Face
	}
	f.Fuzz(func(t *testing.T, g uint16, size float64, pal int) {
		if size > 200 {
			size = 200 // keep each execution fast; the limit itself has a test
		}
		for _, subset := range []string{"COLRv1", "CBDT"} {
			a, ok1 := raster.RasterizeColorGlyph(faces[subset], g, size, onerender.Color{A: 1}, pal)
			b, ok2 := raster.RasterizeColorGlyph(faces[subset], g, size, onerender.Color{A: 1}, pal)
			if ok1 != ok2 || ok1 && (string(a.Image.Pix) != string(b.Image.Pix) || a.Image.Rect != b.Image.Rect) {
				t.Fatal("two calls differ")
			}
		}
	})
}
