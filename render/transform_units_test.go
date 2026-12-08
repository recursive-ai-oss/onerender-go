package render

import "testing"

func TestTransformLengthsMayUseViewportUnits(t *testing.T) {
	// CSS Transforms 1 section 2: translate() takes any length, and so does
	// the translate property.
	for _, tr := range []string{"transform:translate(50vw,50vh)", "transform:translate(calc(50vw),50vw)", "translate:50vw 50vh"} {
		doc := `<style>body{margin:0}#o{position:absolute;top:0;left:0;width:100px;height:100px;background:green;` + tr + `}</style><div id=o></div>`
		img := renderOpts(t, doc, Options{Width: 400, Height: 400})
		if got := px(img, 250, 250); got != [3]uint8{0, 128, 0} {
			t.Errorf("%s: pixel (250,250) = %v, want green", tr, got)
		}
		if got := px(img, 50, 50); got != [3]uint8{255, 255, 255} {
			t.Errorf("%s: the box stayed at the origin", tr)
		}
	}
}
