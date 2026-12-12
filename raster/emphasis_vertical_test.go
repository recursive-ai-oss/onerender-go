package raster_test

import (
	"testing"

	"recursiveai.org/go/onerender/render"
)

// In upright vertical text the marks move the text 1.5 px toward the right
// of the line box (observed in browsers).
func TestVerticalEmphasisMovesText(t *testing.T) {
	left := func(extra string) int {
		img, err := render.HTML(`<body style="margin:0;font:20px/1 Liberation Sans"><div style="position:absolute;left:10px;top:10px;height:100px;writing-mode:vertical-rl;text-orientation:upright;`+extra+`">ab</div>`, "", render.Options{Width: 80, Height: 120})
		if err != nil {
			t.Fatal(err)
		}
		b := img.Bounds()
		for x := b.Min.X; x < b.Max.X; x++ {
			for y := b.Min.Y; y < b.Max.Y; y++ {
				if c := px(img, x, y); c.R < 100 && c.G < 100 && c.B < 100 {
					return x
				}
			}
		}
		return -1
	}
	plain := left("")
	marked := left("text-emphasis:filled circle red;text-emphasis-position:over left")
	if marked-plain < 11 {
		t.Errorf("text starts at x=%d with marks on the left, %d without: want it right of the marks band plus the 1.5px shift", marked, plain)
	}
}
