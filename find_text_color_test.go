package onerender_test

import (
	"image"
	"os"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// findInk rasterizes a page after a search and counts, over the pixels of the
// given fill, the glyph pixels that are black, white and magenta.
func findInk(t *testing.T, style string, fill [3]byte, selectAll bool) (black, white, magenta int) {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(`<!DOCTYPE html><style>body{margin:0;font:40px sans-serif}` + style + `</style><p style="margin:0">alpha beta</p><p style="margin:0">alpha beta</p>`))
	if err != nil {
		t.Fatal(err)
	}
	face, err := os.ReadFile("testdata/fonts/LiberationSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	fonts := &onerender.Fonts{}
	if _, err := fonts.Add(face); err != nil {
		t.Fatal(err)
	}
	p := onerender.NewPage(onerender.Options{Width: 300, Height: 100, Fonts: fonts})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if n := p.FindText("alpha", onerender.FindOptions{}); n != 2 {
		t.Fatalf("%d matches", n)
	}
	if selectAll {
		p.SelectAllChildren(p.Tree().Root())
	}
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	img, err := raster.Render(l, 300, 100, raster.Options{})
	if err != nil {
		t.Fatal(err)
	}
	// The highlight's box, from the pixels of its own colour.
	box := image.Rectangle{}
	for y := range 100 {
		for x := range 300 {
			if c := img.NRGBAAt(x, y); [3]byte{c.R, c.G, c.B} == fill {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			switch c := img.NRGBAAt(x, y); [3]byte{c.R, c.G, c.B} {
			case [3]byte{0, 0, 0}:
				black++
			case [3]byte{255, 255, 255}:
				white++
			case [3]byte{255, 0, 255}:
				magenta++
			}
		}
	}
	return black, white, magenta
}

// The active match is the document selection too; its find highlight lies over
// the selection, so its text is black, or what ::search-text:current says.
func TestFindMatchTextColor(t *testing.T) {
	orange, yellow := [3]byte{255, 150, 50}, [3]byte{255, 255, 0}
	for _, c := range []struct {
		name, style string
		fill        [3]byte
		selectAll   bool
		magenta     bool
	}{
		{"light", "", orange, false, false},
		{"dark", ":root{color-scheme:dark}", orange, false, false},
		{"selection rule", "::selection{color:#fff;background:navy}", orange, false, false},
		{"current rule", "::search-text:current{color:#f0f;background-color:#ff9632}", orange, false, true},
		{"selected match", "", yellow, true, false},
	} {
		black, white, magenta := findInk(t, c.style, c.fill, c.selectAll)
		ink, other := black, magenta
		if c.magenta {
			ink, other = magenta, black
		}
		if ink < 100 || white != 0 || other != 0 {
			t.Errorf("%s: %d black, %d white, %d magenta pixels over the highlight", c.name, black, white, magenta)
		}
	}
}
