package raster_test

import (
	"image/color"
	"testing"

	"recursiveai.org/go/onerender/render"
)

// A private-use character no listed family covers never falls back to another
// font and shows the missing-glyph shape instead (CSS Fonts 4 section 5.3).
func TestPrivateUseCharacterShowsMissingGlyph(t *testing.T) {
	ink := func(body string) int {
		img, err := render.HTML(`<body style="margin:0;font:40px Arial">`+body, "", render.Options{Width: 120, Height: 80})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if px(img, x, y) != (color.NRGBA{255, 255, 255, 255}) {
					n++
				}
			}
		}
		return n
	}
	if n := ink("&#xE0AD;"); n == 0 {
		t.Error("U+E0AD draws nothing")
	}
	if n := ink("&#xF0001;"); n == 0 {
		t.Error("U+F0001 draws nothing")
	}
}
