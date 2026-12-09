package raster_test

import "testing"

// A corner radius written in any length unit rounds the corner the same way
// as its px equivalent (CSS Backgrounds 3 section 5.1; CSS Values 4 section
// 6.1): the pixel at the corner is the page's white, and the centre is the
// box's colour.
func TestBorderRadiusRelativeUnits(t *testing.T) {
	for name, r := range map[string]string{
		"px":    "10px",
		"em":    "0.625em",
		"rem":   "0.5rem", // the root font is 20px below
		"vw":    "5vw",    // the viewport is 200px wide
		"calc":  "calc(0.25rem + 5px)",
		"var":   "var(--r)",
		"slash": "10px / 0.5rem",
	} {
		at := shot(t, `<style>html{font-size:20px}</style><div style="--r:0.5rem;width:60px;height:60px;font-size:16px;background:#00f;border-radius:`+r+`"></div>`)
		if got := at(0, 0); got != white {
			t.Errorf("%s: corner pixel = %v, want white", name, got)
		}
		if got := at(30, 30); got != blueC {
			t.Errorf("%s: centre pixel = %v, want blue", name, got)
		}
	}
}

// The clip shape of inset() takes relative units in its round part too (CSS
// Shapes 1 section 3.1).
func TestClipPathInsetRoundRelativeUnits(t *testing.T) {
	at := shot(t, `<style>html{font-size:20px}</style><div style="width:60px;height:60px;background:#00f;clip-path:inset(0 round 0.5rem)"></div>`)
	if got := at(0, 0); got != white {
		t.Errorf("corner pixel = %v, want white", got)
	}
	if got := at(30, 30); got != blueC {
		t.Errorf("centre pixel = %v, want blue", got)
	}
}

// Colour stops of a gradient written in font-relative units sit where the
// same lengths in px put them (CSS Images 3 section 3.4): the stop at 4em is
// the box's end here, so the box is all green, with the red stop clamped to it.
func TestGradientStopRelativeUnits(t *testing.T) {
	for _, pos := range []string{"100px, red 75px", "4em, red 3em", "2rem, red 1.5rem"} {
		at := shot(t, `<style>html{font-size:50px}</style><div style="font:25px/1 sans-serif;width:100px;height:20px;background:linear-gradient(to right, green `+pos+`)"></div>`)
		for _, x := range []int{10, 50, 90} {
			if got := at(x, 10); got.G != 128 || got.R != 0 {
				t.Errorf("stops %q: pixel at %d = %v, want green", pos, x, got)
			}
		}
	}
}
