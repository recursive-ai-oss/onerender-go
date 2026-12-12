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

// A filter in user space measures from the element's border box corner, and
// a document that only holds filters needs no size of its own.
func TestFilterURLOfAnotherDocumentUserSpace(t *testing.T) {
	doc := `<svg xmlns="http://www.w3.org/2000/svg"><filter id="u" filterUnits="userSpaceOnUse" x="0" y="0" width="10" height="10"><feFlood flood-color="#00f"/></filter></svg>`
	res := func(u string) ([]byte, bool) { return []byte(doc), u == "https://example.test/u.svg" }
	img, err := render.HTML(`<body style="margin:0"><div style="position:absolute;left:30px;top:8px;width:20px;height:20px;background:red;box-shadow:-10px 0 0 #0f0;filter:url(u.svg#u)"></div>`,
		"", render.Options{Width: 80, Height: 40, BaseURL: "https://example.test/", Resources: res})
	if err != nil {
		t.Fatal(err)
	}
	blue, none := color.NRGBA{0, 0, 255, 255}, color.NRGBA{255, 255, 255, 255}
	for _, c := range []struct {
		x, y int
		want color.NRGBA
	}{{35, 13, blue}, {45, 13, none}, {35, 25, none}, {5, 13, none}} {
		if got := px(img, c.x, c.y); got != c.want {
			t.Errorf("pixel at (%d,%d) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

// A wrapped inline box is one box for the filter: the region around it is
// measured on all its lines, so a blur at the edge of one line is not cut at
// that line's height, and the result is the page's blur() of the same size.
func TestFilterURLOnWrappedInlineMatchesBlur(t *testing.T) {
	doc := `<svg xmlns="http://www.w3.org/2000/svg"><filter id="b" x="-50%" y="-50%" width="200%" height="200%"><feGaussianBlur stdDeviation="4"/></filter></svg>`
	page := func(filter string) string {
		return `<body style="margin:0"><p style="width:60px;margin:30px"><span style="filter:` + filter + `">aaa bbb ccc ddd eee fff ggg hhh</span></p>`
	}
	res := func(u string) ([]byte, bool) { return []byte(doc), u == "https://example.test/b.svg" }
	o := render.Options{Width: 130, Height: 140, BaseURL: "https://example.test/", Resources: res}
	a, err := render.HTML(page("url(b.svg#b)"), "", o)
	if err != nil {
		t.Fatal(err)
	}
	b, err := render.HTML(page("blur(4px)"), "", o)
	if err != nil {
		t.Fatal(err)
	}
	worst := 0
	for i := range a.Pix {
		d := int(a.Pix[i]) - int(b.Pix[i])
		if d < 0 {
			d = -d
		}
		worst = max(worst, d)
	}
	if worst > 1 {
		t.Fatalf("url() blur differs from blur() by up to %d levels", worst)
	}
}
