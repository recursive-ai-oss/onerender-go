package onerender_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// An upright glyph of a face other than the line's primary one is centred by
// its own face's ascent and descent: its em box lies on the line's central
// baseline, not the primary face's.
func TestVerticalUprightFallbackFaceIsCentred(t *testing.T) {
	fonts := &onerender.Fonts{}
	for _, n := range []string{"LiberationSans-Regular.ttf", "NotoSansCJKjp-Regular-subset.otf"} {
		b, err := os.ReadFile(filepath.Join("testdata", "fonts", n))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fonts.Add(b); err != nil {
			t.Fatal(err)
		}
	}
	ink := func(family string) float64 {
		p := onerender.NewPage(onerender.Options{Width: 60, Height: 60, Fonts: fonts})
		doc := `<!DOCTYPE html><meta charset=utf-8><body style="margin:0" lang=ja><div style="position:absolute;left:20px;top:10px;width:20px;font:20px/1 ` + family + `;writing-mode:vertical-rl">&#x4e16;</div>`
		d, err := onehtml.ParseBytes([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		if err := p.LoadDocument(d); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		l := onerender.NewDisplayList()
		if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		img, err := raster.Render(l, 60, 60, raster.Options{})
		if err != nil {
			t.Fatal(err)
		}
		var sum, sx float64
		for y := 0; y < 60; y++ {
			for x := 0; x < 60; x++ {
				c := img.NRGBAAt(x, y)
				w := 255 - float64(c.R)
				sum += w
				sx += w * float64(x)
			}
		}
		if sum == 0 {
			t.Fatalf("%s: nothing drawn", family)
		}
		return sx / sum
	}
	// Centred by the primary face's metrics alone the ink centre is 29.55;
	// the Noto face's own ascent and descent (23 and 6 against 18 and 4 at
	// 20px) move it by half the difference of their centres, 1.5.
	if got := ink("Liberation Sans"); math.Abs(got-31.05) > 0.05 {
		t.Errorf("ink centre %.2f, want 31.05", got)
	}
}
