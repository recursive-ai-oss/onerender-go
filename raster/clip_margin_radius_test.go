package raster_test

import (
	"testing"

	"recursiveai.org/go/onerender/render"
)

// overflow-clip-margin moves the clip edge from the chosen box, and each
// curved corner takes the border edge's radius moved in by the inset to that
// edge (CSS Borders 4 section 3 and section 3.9.4): a 40px radius around a
// 20px border and 20px padding leaves a square corner at the content box and a
// 10px one when the margin is 10px.
func TestOverflowClipMarginRadiusFromBorderEdge(t *testing.T) {
	const head = `<body style="margin:0"><style>
.a{display:inline-block;font-size:10px;width:2em;height:2em;padding:2em;border:2em solid transparent;margin:1em;border-radius:4em;overflow:clip}
.a::before{content:"";display:block;height:18em;width:18em;margin:-8em 0 0 -8em;background:#000}
.r{display:inline-block;font-size:10px;background:#000}
</style>`
	for _, c := range []struct{ name, clip, ref string }{
		{"content-box 0", "content-box 0em", "width:2em;height:2em;margin:5em;border-radius:0"},
		{"content-box 1em", "content-box 1em", "width:4em;height:4em;margin:4em;border-radius:1em"},
		{"padding-box 1em", "padding-box 1em", "width:8em;height:8em;margin:2em;border-radius:3em"},
		{"border-box 0", "border-box 0em", "width:10em;height:10em;margin:1em;border-radius:4em"},
	} {
		got, err := render.HTML(head+`<div class=a style="overflow-clip-margin:`+c.clip+`"></div>`, "", render.Options{Width: 200, Height: 140})
		if err != nil {
			t.Fatal(err)
		}
		want, err := render.HTML(head+`<div class=r style="`+c.ref+`"></div>`, "", render.Options{Width: 200, Height: 140})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for y := 0; y < 140; y++ {
			for x := 0; x < 200; x++ {
				if px(got, x, y) != px(want, x, y) {
					n++
				}
			}
		}
		if n > 7 {
			t.Errorf("%s: %d pixels differ from the plain rounded box", c.name, n)
		}
	}
}
