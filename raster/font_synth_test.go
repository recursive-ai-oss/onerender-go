package raster_test

import (
	"bytes"
	"os"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/render"
)

func renderWith(t *testing.T, html string, res func(string) ([]byte, bool)) []byte {
	t.Helper()
	img, err := render.HTML(html, "", render.Options{Width: 160, Height: 60, Resources: res, Fonts: &onerender.Fonts{}})
	if err != nil {
		t.Fatal(err)
	}
	return img.Pix
}

// A web font whose file is already bold is not emboldened again by a bold
// request, whatever its @font-face rule says about weight (CSS Fonts 4
// section 5.1, font-synthesis-weight).
func TestBoldFileIsNotEmboldenedAgain(t *testing.T) {
	font, err := os.ReadFile("../defaultfonts/LiberationSans-Bold.ttf")
	if err != nil {
		t.Fatal(err)
	}
	res := func(u string) ([]byte, bool) { return font, u == "/b.ttf" }
	page := func(w string) string {
		return `<style>@font-face{font-family:B;src:url(/b.ttf)}body{margin:0;font:40px B;font-weight:` + w + `}</style><body>Hag`
	}
	if !bytes.Equal(renderWith(t, page("400"), res), renderWith(t, page("700"), res)) {
		t.Error("a bold file was emboldened for a bold request")
	}
}

// The line and paragraph separators show as a space, not as a glyph the font
// may carry for them, and they take the width of a space.
func TestSeparatorsShowAsSpaces(t *testing.T) {
	font, err := os.ReadFile("../defaultfonts/LiberationSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	res := func(u string) ([]byte, bool) { return font, u == "/s.ttf" }
	page := func(sep string) string {
		return `<style>@font-face{font-family:S;src:url(/s.ttf)}body{margin:0;font:40px S}</style><body>V` + sep + `O`
	}
	space := renderWith(t, page(" "), res)
	for _, sep := range []string{"\u2028", "\u2029"} {
		if !bytes.Equal(space, renderWith(t, page(sep), res)) {
			t.Errorf("U+%04X does not draw like a space", []rune(sep)[0])
		}
	}
}
