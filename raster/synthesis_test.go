package raster_test

import (
	"os"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/render"
)

// textInk renders a word in a family that has a regular face only, with the
// given extra style, and returns the total darkness and the horizontal centre
// of the ink in the top and the bottom half of the line.
func textInk(t *testing.T, style string) (ink, top, bottom float64) {
	t.Helper()
	font, err := os.ReadFile("../defaultfonts/LiberationSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	res := func(u string) ([]byte, bool) { return font, u == "/only.ttf" }
	img, err := render.HTML(`<style>@font-face{font-family:Only;src:url(/only.ttf)}body{margin:0;font:40px Only}</style><body><p style="margin:0;`+style+`">HIlI</p>`, "",
		render.Options{Width: 160, Height: 60, Resources: res, Fonts: &onerender.Fonts{}})
	if err != nil {
		t.Fatal(err)
	}
	var tw, tn, bw, bn float64
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			d := 1 - float64(img.NRGBAAt(x, y).G)/255
			ink += d
			if y < 20 {
				tw += d * float64(x)
				tn += d
			} else if y < 40 {
				bw += d * float64(x)
				bn += d
			}
		}
	}
	return ink, tw / tn, bw / bn
}

// A family with a regular face only gets bold by widening the outlines and
// italic by leaning them; font-synthesis switches each off (CSS Fonts 4
// section 5.1).
func TestSyntheticBoldAndItalic(t *testing.T) {
	plain, pt, pb := textInk(t, "")
	bold, _, _ := textInk(t, "font-weight:bold")
	if bold < plain*1.08 {
		t.Errorf("bold ink %.0f against %.0f plain: outlines were not widened", bold, plain)
	}
	if off, _, _ := textInk(t, "font-weight:bold;font-synthesis:none"); off != plain {
		t.Errorf("font-synthesis: none still changed the ink: %.0f against %.0f", off, plain)
	}
	_, it, ib := textInk(t, "font-style:italic")
	if lean, was := it-ib, pt-pb; lean < was+3 {
		t.Errorf("italic leans %.2f px between the half lines, upright %.2f: not sheared", lean, was)
	}
	if _, ot, ob := textInk(t, "font-style:italic;font-synthesis-style:none"); ot-ob != pt-pb {
		t.Errorf("font-synthesis-style: none still leaned the text")
	}
}
