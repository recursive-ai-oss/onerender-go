package raster_test

import (
	"math"
	"testing"
)

// The inner edge of a thick border whose radius is larger than the padding
// box is scaled to fit that box like any rounded rectangle, so the border
// covers the background under it (CSS Backgrounds 3 section 5.5). Without
// that the inner path ran outside its box and the background showed through
// the border along the outer curve.
func TestThickBorderCoversBackgroundUnderLargeRadius(t *testing.T) {
	img := renderMask(t, `<div style="width:100px;height:100px;border:50px solid white;border-top-left-radius:100%;background:black"></div>`, 220, 220, nil)
	// Everything below the padding box is border, white, up to the edge of the
	// box; the background must not show anywhere along it.
	for y := 162; y < 205; y++ {
		for x := 12; x < 190; x++ {
			if c := px(img, x, y); c.R < 250 {
				t.Fatalf("pixel (%d,%d) = %v shows the background through the border", x, y, c)
			}
		}
	}
}

// With a border that hides it, the padding-box background reaches under the
// border, so a rounded padding edge leaves no seam where two anti-aliased
// shapes would meet.
func TestPaddingBoxBackgroundLeavesNoSeamUnderBorder(t *testing.T) {
	img := renderMask(t, `<div style="width:20px;height:20px;padding:20px;border:20px solid black;border-radius:100% 0 0 0;background:black;background-clip:padding-box"></div>`, 120, 120, nil)
	for y := 0; y < 120; y++ {
		for x := 0; x < 120; x++ {
			c := px(img, x, y)
			// Inside the quarter disc of the outer curve (radius 100 centred
			// at 100,100) every pixel is solid black.
			dx, dy := float64(x)-100, float64(y)-100
			if dx*dx+dy*dy < 97*97 && x < 100 && y < 100 && c.R > 4 {
				t.Fatalf("pixel (%d,%d) = %v is not solid black", x, y, c)
			}
		}
	}
}

// A clip-path on an inline box split over lines is resolved against the
// reference box of its first fragment, so a polygon that covers that box
// leaves the later lines clipped away.
func TestClipPathOnSplitInlineUsesFirstFragment(t *testing.T) {
	img := renderMask(t, `<div style="width:50px;font:20px/20px Liberation Sans"><span style="background:green;color:green;clip-path:polygon(0 0,100% 0,100% 100%,0 100%)">mm mm</span></div>`, 100, 100, nil)
	if c := px(img, 20, 18); c.G < 100 || c.R > 20 {
		t.Errorf("first line pixel = %v, want green", c)
	}
	if c := px(img, 20, 38); c.R < 250 || c.G < 250 {
		t.Errorf("second line pixel = %v, want it clipped away", c)
	}
}

// The pieces of an inline box split over lines share one background: a
// gradient runs across all of them as if they stood end to end (CSS
// Backgrounds 3 section 7.2, box-decoration-break: slice).
func TestSplitInlineBackgroundRunsAcrossPieces(t *testing.T) {
	img := renderMask(t, `<div style="width:50px;font:20px/20px Liberation Sans"><span style="color:transparent;background:linear-gradient(to right,green 50%,red 50%)">mmmm mmmm</span></div>`, 100, 100, nil)
	if c := px(img, 40, 18); c.G < 100 || c.R > 20 {
		t.Errorf("first line pixel = %v, want green", c)
	}
	if c := px(img, 10, 38); c.R < 200 || c.G > 40 {
		t.Errorf("second line pixel = %v, want red", c)
	}
}

// A mask clipped to the content box hides the border even when the padding
// is empty and the border is opaque: only backgrounds may reach under it.
func TestMaskClipContentBoxHidesOpaqueBorder(t *testing.T) {
	img := renderMask(t, `<div style="width:40px;height:40px;border:10px solid black;background:purple;mask-image:linear-gradient(black,black);mask-clip:content-box"></div>`, 100, 100, nil)
	if c := px(img, 4, 30); c.A != 0 && (c.R < 250 || c.G < 250) {
		t.Errorf("border pixel = %v, want it masked away", c)
	}
	if c := px(img, 30, 30); c.R < 100 || c.G > 20 {
		t.Errorf("content pixel = %v, want purple", c)
	}
}

// Where two solid sides of different colours meet along a diagonal, the
// pixels it crosses split between the two colours by area, with none of the
// background showing between them (observed in browsers).
func TestBorderJoinSplitsPixelsByArea(t *testing.T) {
	img := renderMask(t, `<div style="width:20px;height:10px;border:solid;border-width:1px 1px 1px 4px;border-color:#c00 #0a0 #00c #888"></div>`, 40, 30, nil)
	// The join of the 1px top side and the 4px left side runs from the corner
	// along a quarter slope: the corner pixel is an eighth red, the rest grey.
	for _, tc := range []struct {
		x, y    int
		r, g, b float64
	}{
		{0, 0, 204*0.125 + 136*0.875, 136 * 0.875, 136 * 0.875},
		{1, 0, 204*0.375 + 136*0.625, 136 * 0.625, 136 * 0.625},
	} {
		c := px(img, tc.x, tc.y)
		if math.Abs(float64(c.R)-tc.r) > 1.5 || math.Abs(float64(c.G)-tc.g) > 1.5 || math.Abs(float64(c.B)-tc.b) > 1.5 {
			t.Errorf("join pixel (%d,%d) = %v, want about %.0f,%.0f,%.0f", tc.x, tc.y, c, tc.r, tc.g, tc.b)
		}
	}
}
