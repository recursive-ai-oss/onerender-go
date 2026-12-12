package raster_test

import (
	"testing"

	"recursiveai.org/go/onerender/render"
)

// An audio element with controls and no resource is drawn as a browser draws
// it: the disabled timeline track is a cool grey of 192, 194, 195 on the
// light pill, and the time label lies on a faint white glow that lifts the
// pill's 241 by a level or two around the glyphs.
func TestAudioControlsWithoutResource(t *testing.T) {
	img, err := render.HTML(`<body style="margin:8px;font:12px 'Liberation Sans'"><audio controls></audio>`,
		"", render.Options{Width: 340, Height: 70})
	if err != nil {
		t.Fatal(err)
	}
	if got := px(img, 150, 33); got.R != 192 || got.G != 194 || got.B != 195 {
		t.Errorf("track pixel %v, want 192, 194, 195", got)
	}
	pill := px(img, 150, 20)
	if pill.R != 241 || pill.G != 243 || pill.B != 244 {
		t.Fatalf("pill pixel %v, want 241, 243, 244", pill)
	}
	// Beside the glyphs, inside the glow, the pill is lighter.
	lifted := 0
	for y := 26; y < 46; y++ {
		for x := 96; x < 124; x++ {
			if c := px(img, x, y); c.R > 241 && c.R < 250 {
				lifted++
			}
		}
	}
	if lifted < 100 {
		t.Errorf("%d pixels lifted by the glow around the label, want a halo of at least 100", lifted)
	}
}
