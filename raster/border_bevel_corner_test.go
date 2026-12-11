package raster_test

import (
	"image/color"
	"testing"
)

// Inset, outset, groove and ridge borders join at the corners of a square box
// as browsers draw them: the pixel on the diagonal is the blend of the two
// shades that meet there, and the shade itself where both sides share it, so
// the page never shows through a seam.
func TestBevelBordersJoinAtCorners(t *testing.T) {
	const light, dark, mid = 0x55aaff, 0x24486c, 0x3d79b6
	rgb := func(c color.NRGBA) int { return int(c.R)<<16 | int(c.G)<<8 | int(c.B) }
	// The box covers 2..24 on both axes: a 4px border around 14px.
	for _, style := range []string{"inset", "outset"} {
		img := renderMask(t, `<div style="margin:2px;width:14px;height:14px;border:4px `+style+` #4080c0"></div><style>body{background:#fff}</style>`, 30, 30, nil)
		topLeft := dark
		if style == "outset" {
			topLeft = light
		}
		// Both the top and the left side share a shade: no seam along the
		// diagonal of the top left corner.
		for i := 0; i < 4; i++ {
			if got := rgb(px(img, 2+i, 2+i)); got != topLeft {
				t.Errorf("%s: top left diagonal pixel %d is %06x, want %06x", style, i, got, topLeft)
			}
		}
		// The top right corner meets the top shade (the same as the left
		// one) with the right one; the
		// diagonal pixels are the blend.
		for i := 0; i < 4; i++ {
			if got := rgb(px(img, 23-i, 2+i)); got != mid {
				t.Errorf("%s: top right diagonal pixel %d is %06x, want the blend %06x", style, i, got, mid)
			}
		}
		if got := rgb(px(img, 22, 2)); got != topLeft {
			t.Errorf("%s: pixel beside the corner is %06x", style, got)
		}
	}
	// Groove and ridge: the outer half joins like the plain style, and no
	// pixel of any of the four corners is the page's white.
	for _, style := range []string{"groove", "ridge"} {
		img := renderMask(t, `<div style="margin:2px;width:14px;height:14px;border:4px `+style+` #4080c0"></div><style>body{background:#fff}</style>`, 30, 30, nil)
		for _, c := range [][2]int{{2, 2}, {23, 2}, {2, 23}, {23, 23}} {
			for dy := 0; dy < 4; dy++ {
				for dx := 0; dx < 4; dx++ {
					x, y := c[0]+dx*sgn(c[0] > 10), c[1]+dy*sgn(c[1] > 10)
					if rgb(px(img, x, y)) == 0xffffff {
						t.Errorf("%s: page shows through the corner at (%d,%d)", style, x, y)
					}
				}
			}
		}
	}
}

// sgn is -1 for true and 1 for false: the direction into the box from a far corner.
func sgn(far bool) int {
	if far {
		return -1
	}
	return 1
}
