package raster_test

import (
	"fmt"
	"testing"

	"recursiveai.org/go/onerender/render"
)

// Glyphs are placed at quarter-pixel positions, so origins that differ by a
// sliver draw the same pixels, while a real quarter step moves them.
func TestGlyphOriginsSnapToQuarterPixels(t *testing.T) {
	draw := func(left float64) string {
		img, err := render.HTML(fmt.Sprintf(`<body style="margin:0;font:20px Liberation Sans"><div style="position:absolute;left:%gpx;top:2px">Hxy</div>`, left), "",
			render.Options{Width: 60, Height: 30})
		if err != nil {
			t.Fatal(err)
		}
		return string(img.Pix)
	}
	if draw(10) != draw(10.02) {
		t.Error("an origin 0.02px away draws differently")
	}
	if draw(10) == draw(10.25) {
		t.Error("an origin a quarter pixel away draws the same")
	}
}

// The baseline of horizontal text lands on a whole device pixel, so a line
// at a fractional height keeps the crisp rows of the same line on the pixel,
// as in browsers: tops 0.25px and 0.4px apart draw the same rows, a top half
// a pixel further on draws one row lower.
func TestGlyphBaselinesSnapToWholePixels(t *testing.T) {
	draw := func(top float64) string {
		img, err := render.HTML(fmt.Sprintf(`<body style="margin:0;font:20px/24px Liberation Sans"><div style="position:absolute;left:4px;top:%gpx">Hxy</div>`, top), "",
			render.Options{Width: 60, Height: 40})
		if err != nil {
			t.Fatal(err)
		}
		return string(img.Pix)
	}
	if draw(3) != draw(3.25) || draw(3) != draw(2.75) {
		t.Error("a line a quarter pixel off its row draws differently")
	}
	if draw(3) == draw(3.5+0.25) {
		t.Error("a line three quarters of a pixel further down draws the same")
	}
}
