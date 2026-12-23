package render_test

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/render"
)

// Every case puts red content in a box that clips it, on 240 by 200 px
// pages, and says where on the pages stacked one under another red may show:
// the rows from top up to bottom, between left and right. Scroll containers
// and clamped boxes are not cut: the whole box moves to the second page.
func TestClippedBoxPiecesEndWhereTheBoxDoes(t *testing.T) {
	const red = `<div style="background:#f00;height:900px"></div>`
	box := func(lead, height, style, content string) string {
		return `<div style="height:` + lead + `"></div><div style="height:` + height + `;` + style + `">` + content + `</div>`
	}
	lines := `<div style="color:#f00;font:20px/40px monospace">M<br>M<br>M<br>M<br>M<br>M<br>M<br>M</div>`
	for _, c := range []struct {
		name, body               string
		left, top, right, bottom int
		// gap is a band of rows, the borders at a cut, without red.
		gap [2]int
	}{
		{"hidden", box("150px", "100px", "overflow:hidden", red), 0, 150, 240, 250, [2]int{}},
		{"auto", box("150px", "100px", "overflow:auto", red), 0, 200, 240, 300, [2]int{}},
		{"scroll", box("150px", "100px", "overflow:scroll", red), 0, 200, 240, 300, [2]int{}},
		{"hidden three pages", box("150px", "300px", "overflow:hidden", red), 0, 150, 240, 450, [2]int{}},
		{"clip three pages", box("150px", "300px", "overflow:clip", red), 0, 150, 240, 450, [2]int{}},
		{"contain paint three pages", box("150px", "300px", "contain:paint", red), 0, 150, 240, 450, [2]int{}},
		{"clip path three pages", box("150px", "300px", "clip-path:inset(0)", red), 0, 150, 240, 450, [2]int{}},
		{"outline", box("150px", "100px", "overflow:hidden", `<div style="height:90px"></div><div style="outline:900px solid #f00;height:5px"></div>`), 0, 150, 240, 250, [2]int{}},
		{"shadow", box("150px", "100px", "overflow:hidden", `<div style="height:90px"></div><div style="box-shadow:0 0 0 900px #f00;height:5px"></div>`), 0, 150, 240, 250, [2]int{}},
		{"cloned borders", box("150px", "100px", "overflow:clip;box-decoration-break:clone;border:5px solid #00f", red), 5, 155, 235, 265, [2]int{195, 205}},
		{"cloned borders hidden", box("150px", "100px", "overflow:hidden;box-decoration-break:clone;border:5px solid #00f", red), 5, 155, 235, 265, [2]int{195, 205}},
		{"fixed in paint containment", box("20px", "100px", "contain:paint", `<div style="position:fixed;top:0;left:0;width:50px;height:700px;background:#f00"></div>`) + `<div style="height:600px"></div>`, 0, 20, 240, 120, [2]int{}},
		{"fixed in clip path", box("20px", "100px", "clip-path:inset(0)", `<div style="position:fixed;top:0;left:0;width:50px;height:700px;background:#f00"></div>`) + `<div style="height:600px"></div>`, 0, 20, 240, 120, [2]int{}},
		{"fixed in a transformed box in a clipping one", `<div style="height:20px"></div><div style="overflow:hidden;height:100px"><div style="transform:translateX(0);height:100px"><div style="position:fixed;top:0;left:0;width:50px;height:700px;background:#f00"></div></div></div><div style="height:600px"></div>`, 0, 20, 240, 120, [2]int{}},
		{"fixed in a clipping transformed box", box("20px", "100px", "overflow:hidden;transform:translateZ(0)", `<div style="position:fixed;left:0;top:0;width:50px;height:700px;background:#f00"></div>`) + `<div style="height:600px"></div>`, 0, 20, 240, 120, [2]int{}},
		{"fixed in a clipping box with layout containment", box("20px", "100px", "overflow:hidden;contain:size layout", `<div style="position:fixed;left:0;top:0;width:50px;height:700px;background:#f00"></div>`) + `<div style="height:600px"></div>`, 0, 20, 240, 120, [2]int{}},
		{"line clamp", box("150px", "300px", "overflow:hidden;display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:3", lines), 0, 200, 240, 320, [2]int{}},
		// The first column holds rows 0 to 170; the box ends 80 rows down the
		// second, which starts at 130 px.
		{"absolute box in paint containment in columns", `<div style="columns:3;column-gap:20px;column-fill:auto;height:170px">` + box("0", "250px", "contain:paint", `<div style="position:absolute;left:0;top:200px;width:100%;height:800px;background:#f00"></div>`) + `</div>`, 86, 30, 154, 80, [2]int{}},
		{"absolute box in a box no break cuts, in columns", `<div style="columns:2;column-gap:20px;column-fill:auto;height:170px">` + box("0", "250px", "contain:strict", `<div style="position:absolute;left:0;top:0;width:100%;height:800px;background:#f00"></div>`) + `</div>`, 0, 0, 110, 250, [2]int{}},
		// The box ends 160 px along the block axis; its border and padding are
		// not part of the content box the clip margin starts from.
		{"clip margin from the content box, vertical", `<html style="writing-mode:vertical-lr"><body><div style="width:199px"></div><div style="width:150px;overflow:clip;border:4px solid #00f;overflow-clip-margin:content-box"><div style="width:900px;height:100%;background:#f00"></div></div>`, 0, 0, 0, 0, [2]int{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			pages, err := render.Pages(`<!doctype html><style>body{margin:0}</style>`+c.body, "@page{size:240px 200px;margin:0}", render.Options{}, onerender.PagedOptions{Width: 240, Height: 200})
			if err != nil {
				t.Fatal(err)
			}
			n, inside := 0, 0
			for p, im := range pages {
				for y := range 200 {
					for x := range 240 {
						if q := im.NRGBAAt(x, y); !(q.R > 200 && q.G < 60 && q.B < 60) {
							continue
						}
						in := x >= c.left && x < c.right && p*200+y >= c.top && p*200+y < c.bottom && (p*200+y < c.gap[0] || p*200+y >= c.gap[1])
						if c.right == 0 {
							// Pages of a vertical-lr document follow each
							// other along x: content from 203 to 353.
							d := p*240 + x
							in = d >= 203 && d < 353
						}
						if in {
							inside++
						} else {
							n++
						}
					}
				}
			}
			if n != 0 || inside == 0 {
				t.Errorf("%d red pixels outside the box, %d inside, %d pages", n, inside, len(pages))
			}
		})
	}
}

// The clip of a piece is in the display list, which is also what the PDF
// writer draws from.
func TestClippedBoxPieceClipInDisplayList(t *testing.T) {
	p := onerender.NewPage(onerender.Options{Width: 240, Height: 200, Print: true})
	doc, err := onehtml.ParseBytes([]byte(`<style>body{margin:0}</style><div style="height:150px"></div><div style="height:100px;overflow:hidden"><div style="height:900px;background:red"></div></div>`))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	d := p.Paginate(onerender.PagedOptions{Width: 240, Height: 200})
	var l onerender.DisplayList
	if err := d.PaintPage(&l, len(d.Pages)-1, onerender.PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var clips []onerender.Rect
	for i := range l.Len() {
		if it := l.Item(i); it.Kind == onerender.ItemPushClipRect && it.Node != 0 {
			clips = append(clips, it.Rect)
		}
	}
	if want := (onerender.Rect{X: 0, Y: 0, W: 240, H: 50}); len(clips) != 1 || clips[0] != want {
		t.Errorf("clips of the last page = %v, want [%v]", clips, want)
	}
}

// A box as a host wraps a document it does not trust to stay put, of a height
// its content gives it: whatever that content does, the pages look the same
// outside the box's background as they do with the content hidden.
func TestContainedBoxOfAutoHeightAcrossPages(t *testing.T) {
	four := strings.Repeat(`<div style="background:#f00;height:300px">X</div>`, 4)
	const small = `<div style="background:#f00;height:20px">X</div>`
	for name, content := range map[string]string{
		"sup":          `<sup style="font-size:900px;color:#f00">&#9608;</sup><ruby>a<rt style="font-size:500px;color:#f00">&#9608;</rt></ruby>`,
		"footer group": `<div style="display:table"><div style="display:table-footer-group"><div style="margin-bottom:-400px;background:#f00;height:450px">h</div></div>` + four + `</div>`,
		"white shadow": `<div style="box-shadow:0 0 0 2000px #fff;outline:2000px solid #fff;height:20px;background:#f00">x</div>`,
		"huge table":   `<table width="3000" height="3000" bgcolor="#ff0000" style="margin:-1000px"><tr><td>x</td></tr></table>`,
		"first letter": `<style>p::first-letter{font-size:900px;float:left;color:#f00;line-height:.2;margin-top:-300px}</style><p>&#9608; text</p>`,
		"white after":  small + `<div style="margin-bottom:-1800px;height:1800px;background:#fff;display:flow-root">x</div>`,
		"marker":       `<style>li::marker{color:#f00;font-size:700px}</style><ul><li>x</li></ul>`,
	} {
		for _, lead := range []string{"0", "150px"} {
			pages := func(hide string) []*image.NRGBA {
				p, err := render.Pages(`<!doctype html><style>body{margin:0;background:#ddd}.b{display:block;position:relative;overflow:hidden;contain:paint;isolation:isolate;background:#0f0}`+hide+`</style>`+
					`<div style="height:`+lead+`"></div><div class=b>`+content+`</div><div style="height:20px;background:#00f"></div>`, "@page{size:240px 200px;margin:0}", render.Options{}, onerender.PagedOptions{Width: 240, Height: 200})
				if err != nil {
					t.Fatal(err)
				}
				return p
			}
			with, without := pages(""), pages(`.b *,.b *::first-letter{visibility:hidden}`)
			if len(with) != len(without) {
				t.Errorf("%s at %s: %d pages, %d with the content hidden", name, lead, len(with), len(without))
				continue
			}
			n := 0
			for i, a := range with {
				for y := range 200 {
					for x := range 240 {
						if g := without[i].NRGBAAt(x, y); g != (color.NRGBA{0, 255, 0, 255}) && a.NRGBAAt(x, y) != g {
							n++
						}
					}
				}
			}
			if n != 0 {
				t.Errorf("%s at %s: %d pixels outside the box changed", name, lead, n)
			}
		}
	}
}
