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
