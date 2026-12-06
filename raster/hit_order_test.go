package raster_test

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// Hit testing follows paint order (CSS 2.2 Appendix E): wherever boxes
// overlap, the element a point hits is the one whose colour is painted there.
// Every box has an id and an opaque colour taken from the table below.
var hitOrderColours = map[string]color.NRGBA{
	"a": {255, 0, 0, 255}, "b": {0, 0, 255, 255}, "c": {0, 160, 0, 255},
	"d": {255, 160, 0, 255}, "e": {160, 0, 160, 255}, "f": {0, 160, 160, 255},
}

func TestHitOrderEqualsPaintOrder(t *testing.T) {
	const box = "width:150px;height:150px;"
	css := func(id string, extra string) string {
		c := hitOrderColours[id]
		return fmt.Sprintf("#%s{%sbackground:rgb(%d,%d,%d);%s}", id, box, c.R, c.G, c.B, extra)
	}
	cases := []struct{ name, html string }{
		{"absolute then relative siblings (z-index auto)", `<style>` + css("a", "position:absolute;left:0;top:0") + css("b", "position:relative;left:50px;top:20px") + `</style><div id=a></div><div id=b></div>`},
		{"backdrop then relative panel in a fixed context", `<style>.r{position:fixed;inset:0}` + css("a", "position:absolute;left:0;top:0;width:400px;height:300px") + css("b", "position:relative;left:100px;top:60px") + `</style><div class=r><div id=a></div><div id=b><div id=c style="width:60px;height:60px;background:rgb(0,160,0)"></div></div></div>`},
		{"relative then absolute siblings", `<style>` + css("a", "position:relative") + css("b", "position:absolute;left:60px;top:40px") + `</style><div id=a></div><div id=b></div>`},
		{"positioned over static", `<style>` + css("a", "position:absolute;left:0;top:0") + css("b", "margin-top:-100px;margin-left:40px") + `</style><div id=a></div><div id=b></div>`},
		{"z-index 0 and auto keep tree order", `<style>` + css("a", "position:relative;z-index:0") + css("b", "position:absolute;left:40px;top:30px") + css("c", "position:relative;left:80px;top:-100px;z-index:0") + `</style><div id=a></div><div id=b></div><div id=c></div>`},
		{"z-index 1 over later auto", `<style>` + css("a", "position:absolute;left:0;top:0;z-index:1") + css("b", "position:relative;left:50px;top:20px") + `</style><div id=a></div><div id=b></div>`},
		{"negative z-index under a static block", `<style>` + css("a", "position:absolute;left:0;top:0;z-index:-1") + css("b", "margin-left:50px;margin-top:20px") + `</style><div id=a></div><div id=b></div>`},
		{"negative z-index inside a context", `<style>.r{position:relative;z-index:0;height:300px}` + css("a", "position:absolute;left:0;top:0;z-index:-1") + css("b", "position:absolute;left:50px;top:20px") + `</style><div class=r><div id=a></div><div id=b></div></div>`},
		{"float over a block, under an inline-block", `<style>` + css("a", "") + css("b", "float:left;margin-top:-100px;margin-left:30px") + css("c", "display:inline-block;margin-left:-100px;margin-top:-60px") + `</style><div id=a></div><div id=b></div><span id=c></span>`},
		{"nested positioned with auto", `<style>` + css("a", "position:absolute;left:0;top:0") + css("b", "position:relative;left:60px;top:30px") + css("c", "position:absolute;left:30px;top:30px;width:200px;height:50px") + `</style><div id=a></div><div id=b><div id=c></div></div>`},
		{"isolated context between positioned boxes", `<style>` + css("a", "position:absolute;left:0;top:0") + css("b", "isolation:isolate;margin-left:70px;margin-top:10px") + css("c", "position:relative;left:100px;top:-60px") + `</style><div id=a></div><div id=b></div><div id=c></div>`},
	}
	for _, c := range cases {
		doc, err := onehtml.Parse(strings.NewReader(`<body style="margin:0">` + c.html))
		if err != nil {
			t.Fatal(err)
		}
		p := onerender.NewPage(onerender.Options{Width: 400, Height: 300})
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		l := onerender.NewDisplayList()
		if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		img, err := raster.Render(l, 400, 300, raster.Options{})
		if err != nil {
			t.Fatal(err)
		}
		bad := 0
		for y := 2; y < 300; y += 7 {
			for x := 2; x < 400; x += 7 {
				id := ""
				if n := p.ElementFromPoint(float64(x), float64(y)); n != onerender.NoNode {
					id, _ = p.Tree().Attr(n, "id")
				}
				want, ok := hitOrderColours[id]
				if !ok {
					// A box with no colour of its own (the page, the body) hits
					// above a negative z-index box it does not show through.
					continue
				}
				if got := px(img, x, y); got != want && bad < 3 {
					bad++
					t.Errorf("%s: at (%d,%d) the hit is #%q (%v) but paint shows %v", c.name, x, y, id, want, got)
				}
			}
		}
	}
}
