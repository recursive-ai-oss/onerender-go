package raster_test

import (
	"image/color"
	"testing"

	"recursiveai.org/go/onerender/render"
)

// A control character other than a tab or a line break is drawn with the
// face's missing-glyph shape, so that it shows (CSS Text 3 section 4.1.3).
func TestControlCharacterIsVisible(t *testing.T) {
	ink := func(body string) int {
		img, err := render.HTML(`<body style="margin:0;font:40px sans-serif">`+body, "", render.Options{Width: 120, Height: 80})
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
	if n := ink("<style>p::after{content:'\\0001'}</style><p>"); n == 0 {
		t.Error("U+0001 draws nothing")
	}
	if n := ink("<style>p::after{content:'\\0085'}</style><p>"); n == 0 {
		t.Error("U+0085 draws nothing")
	}
	if n := ink("&#x0D;"); n != 0 {
		t.Errorf("a carriage return draws %d pixels, want a space", n)
	}
}
