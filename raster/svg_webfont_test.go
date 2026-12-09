package raster_test

import (
	"os"
	"testing"

	"recursiveai.org/go/onerender/render"
)

// The text of an inline svg can use the page's @font-face fonts (by the family the file itself names), which no
// HTML text asked for (CSS Fonts 4 section 4).
func TestSVGTextUsesWebFont(t *testing.T) {
	font, err := os.ReadFile("../testdata/fonts/Ahem.ttf")
	if err != nil {
		t.Fatal(err)
	}
	res := func(u string) ([]byte, bool) { return font, u == "/ahem.ttf" }
	img, err := render.HTML(`<body style="margin:0"><style>@font-face{font-family:Ahem;src:url(/ahem.ttf)}</style>
<svg width="60" height="60"><text x="0" y="50" style="font-family:Ahem;font-size:40px">X</text></svg>`, "", render.Options{Width: 60, Height: 60, Resources: res})
	if err != nil {
		t.Fatal(err)
	}
	// Ahem's X fills the em square: 40 px of black from y=18 to y=58 (ascent 0.8, descent 0.2).
	// The corners are dark only in a square glyph: an ordinary X leaves them white.
	for _, at := range [][2]int{{2, 20}, {37, 20}, {2, 55}, {37, 55}} {
		if c := px(img, at[0], at[1]); c.R > 40 {
			t.Errorf("pixel %v = %v, want black", at, c)
		}
	}
}
