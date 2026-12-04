package render

import (
	"image"
	"net/url"
	"testing"
)

func renderPx(t *testing.T, html string, w, h int) *image.NRGBA {
	t.Helper()
	img, err := HTML(html, "", Options{Width: float64(w), Height: float64(h)})
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func isWhite(img *image.NRGBA, x, y int) bool {
	c := img.NRGBAAt(x, y)
	return c.R == 255 && c.G == 255 && c.B == 255
}

func TestCollapsedBorderCrossesAnEmptyRow(t *testing.T) {
	// A collapsed border is painted across the height of an empty row between
	// the rows it separates (observed in browsers).
	const cell = `<td style="border:10px solid #000;padding:0;line-height:0"><span style="display:inline-block;width:10px;height:10px;background:#888"></span></td>`
	img := renderPx(t, `<body style="margin:0"><table style="border-collapse:collapse"><tr>`+cell+`</tr><tr style="height:20px"></tr><tr>`+cell+`</tr></table>`, 60, 120)
	last := 0
	for y := 0; y < 120; y++ {
		if !isWhite(img, 3, y) {
			last = y
		}
	}
	for y := 0; y <= last; y++ {
		if isWhite(img, 3, y) {
			t.Fatalf("white gap at y=%d inside a table whose border ends at y=%d", y, last)
		}
	}
}

func TestCollapsedBordersMirrorInARightToLeftTable(t *testing.T) {
	// CSS 2.2 section 17.6.2: a row group's border applies on its physical
	// sides, so a mirrored table paints the mirror image.
	page := func(dir string) *image.NRGBA {
		return renderPx(t, `<body style="margin:0"><style>table,td{border:4px solid #00f}table{border-collapse:collapse}</style><table style="direction:`+dir+`"><tbody style="border:20px solid #000"><tr><td></td><td></td></tr></tbody></table>`, 80, 60)
	}
	l, r := page("ltr"), page("rtl")
	// Both tables are symmetrical about their centre line: compare pixels
	// with the rtl image flipped over the table's width.
	tw := 0
	for x := 0; x < 80; x++ {
		if !isWhite(l, x, 30) {
			tw = x + 1
		}
	}
	for y := 0; y < 60; y++ {
		for x := 0; x < tw; x++ {
			if l.NRGBAAt(x, y) != r.NRGBAAt(tw-1-x, y) {
				t.Fatalf("pixel (%d,%d) differs from its mirror", x, y)
			}
		}
	}
}

func TestCollapsedBordersPaintOverBlockDescendants(t *testing.T) {
	// The collapsed borders of a table paint in front of its blocks' borders.
	img := renderPx(t, `<body style="margin:0"><table style="border-collapse:collapse"><td style="border:20px solid #0a0;padding:0"><div style="border:20px solid #f00;margin:-20px;width:20px;height:20px"></div></td></table>`, 100, 100)
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			if c := img.NRGBAAt(x, y); c.R == 255 && c.G == 0 {
				t.Fatalf("red at (%d,%d)", x, y)
			}
		}
	}
}

func TestFlexItemsPaintLikeInlineBlocks(t *testing.T) {
	// CSS Flexbox 1 section 4.2: a flex item paints as an inline block, in the
	// phase after the block backgrounds and borders of the container's
	// siblings, so it covers the border of the block that follows.
	img := renderPx(t, `<body style="margin:0"><div style="display:flex;height:20px"><div style="width:20px;height:30px;background:#f00"></div></div><div style="border-top:5px solid #00f;height:10px"></div>`, 40, 40)
	if c := img.NRGBAAt(5, 22); c.R != 255 || c.B != 0 {
		t.Errorf("pixel over the next block's border is %v, want red", c)
	}
}

func TestSVGWithDoctypeAndPercentSizeFillsItsBox(t *testing.T) {
	// An SVG image with the standard document type declaration and percentage
	// width and height has only its viewBox's ratio: it fills the width of the
	// flex container and takes its height from the ratio.
	svg := `<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd"><svg width="100%" height="100%" viewBox="0 0 20 10" xmlns="http://www.w3.org/2000/svg"><rect width="20" height="10" fill="#008000"/></svg>`
	img := renderPx(t, `<body style="margin:0"><div style="display:flex;flex-direction:column"><img src="data:image/svg+xml,`+url.PathEscape(svg)+`"></div>`, 40, 40)
	if c := img.NRGBAAt(20, 10); c.G != 128 || c.R != 0 {
		t.Errorf("pixel inside the image is %v, want green", c)
	}
	if !isWhite(img, 20, 30) {
		t.Errorf("pixel below the 40x20 image is not white")
	}
}

func TestListStyleImageShowsWithTypeNone(t *testing.T) {
	// CSS Lists 3 section 3.1: list-style-type: none does not hide a marker
	// image that list-style-image supplies.
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10" fill="#008000"/></svg>`
	img := renderPx(t, `<body style="margin:0"><ul style="margin:0;padding:0 0 0 20px;list-style:none;list-style-image:url('data:image/svg+xml,`+url.PathEscape(svg)+`')"><li>&nbsp;</li></ul>`, 40, 20)
	green := 0
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			if c := img.NRGBAAt(x, y); c.G == 128 && c.R == 0 {
				green++
			}
		}
	}
	if green == 0 {
		t.Error("no marker image painted")
	}
}
