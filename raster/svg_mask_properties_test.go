package raster_test

import (
	"image/color"
	"testing"

	"recursiveai.org/go/onerender/render"
)

// mask-image on an SVG element reaches the SVG renderer: a gradient layer
// and a picture the host supplies (handed on as a data: URL) mask the shape,
// and a picture that cannot be decoded leaves it unmasked (CSS Masking 1
// section 7).
func TestSVGMaskImageFromRules(t *testing.T) {
	maskSVG := `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><rect width="10" height="20" fill="white"/></svg>`
	res := func(u string) ([]byte, bool) {
		switch u {
		case "https://example.test/half.svg":
			return []byte(maskSVG), true
		case "https://example.test/broken.png":
			return []byte("\x89PNG\r\n\x1a\ntruncated"), true
		}
		return nil, false
	}
	img, err := render.HTML(`<body style="margin:0"><style>
rect { fill: blue; width: 20px; height: 20px; y: 0 }
#g { x: 0; mask-image: linear-gradient(to right, white 0 50%, black 50% 100%); mask-mode: luminance; mask-size: 20px 20px }
#f { x: 30px; mask-image: url(half.svg); mask-size: 20px 20px }
#b { x: 60px; mask-image: url(broken.png) }
</style><svg width="90" height="20"><rect id="g"/><rect id="f"/><rect id="b"/></svg>`,
		"", render.Options{Width: 90, Height: 20, BaseURL: "https://example.test/", Resources: res})
	if err != nil {
		t.Fatal(err)
	}
	blue, white := color.NRGBA{0, 0, 255, 255}, color.NRGBA{255, 255, 255, 255}
	for _, c := range []struct {
		x    int
		want color.NRGBA
	}{{5, blue}, {15, white}, {35, blue}, {45, white}, {65, blue}, {75, blue}} {
		if got := px(img, c.x, 10); got != c.want {
			t.Errorf("pixel at x=%d = %v, want %v", c.x, got, c.want)
		}
	}
}

// translate, rotate and scale on SVG elements apply before transform and take
// their percentages from the transform-box (CSS Transforms 2).
func TestSVGIndividualTransformsAgainstViewBox(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0"><style>
rect { transform-box: view-box; fill: blue }
#a { translate: 50% 0 }
</style><svg width="100" height="20"><rect id="a" width="20" height="20"/></svg>`,
		"", render.Options{Width: 100, Height: 20})
	if err != nil {
		t.Fatal(err)
	}
	blue, white := color.NRGBA{0, 0, 255, 255}, color.NRGBA{255, 255, 255, 255}
	if a, b := px(img, 10, 10), px(img, 60, 10); a != white || b != blue {
		t.Errorf("pixels at x=10 and x=60 = %v and %v, want white and blue: the rect moves half the view box", a, b)
	}
}
