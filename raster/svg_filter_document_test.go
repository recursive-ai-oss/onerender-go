package raster_test

import (
	"image/color"
	"strings"
	"testing"

	"recursiveai.org/go/onerender/render"
)

const flipFilter = `<svg xmlns="http://www.w3.org/2000/svg"><filter id="b" x="0" y="0" width="1" height="1" color-interpolation-filters="sRGB"><feColorMatrix values="0 0 0 0 0, 0 0 0 0 0, 1 0 0 0 0, 0 0 0 1 0"/></filter></svg>`

// filter: url() names a filter in another SVG document, here a data: address
// and a file the host supplies; the filter runs over the element's pixels
// like one in the page. A document that has no such filter leaves the
// element as it is (Filter Effects 1 section 4.2).
func TestFilterURLOfAnotherDocument(t *testing.T) {
	res := func(u string) ([]byte, bool) {
		if u == "https://example.test/f.svg" {
			return []byte(flipFilter), true
		}
		return nil, false
	}
	img, err := render.HTML(`<body style="margin:0">
<div style="position:absolute;left:0;top:0;width:20px;height:20px;background:red;filter:url(&quot;data:image/svg+xml;utf8,`+strings.ReplaceAll(flipFilter, `"`, "'")+`#b&quot;)"></div>
<div style="position:absolute;left:30px;top:0;width:20px;height:20px;background:red;filter:url(f.svg#b)"></div>
<div style="position:absolute;left:60px;top:0;width:20px;height:20px;background:red;filter:url(f.svg#nothing)"></div>
<div style="position:absolute;left:90px;top:0;width:20px;height:20px;background:red;filter:url(missing.svg#b)"></div>`,
		"", render.Options{Width: 120, Height: 30, BaseURL: "https://example.test/", Resources: res})
	if err != nil {
		t.Fatal(err)
	}
	blue, redc := color.NRGBA{0, 0, 255, 255}, color.NRGBA{255, 0, 0, 255}
	for _, c := range []struct {
		x    int
		want color.NRGBA
	}{{10, blue}, {40, blue}, {70, redc}, {100, redc}} {
		if got := px(img, c.x, 10); got != c.want {
			t.Errorf("pixel at x=%d = %v, want %v", c.x, got, c.want)
		}
	}
}
