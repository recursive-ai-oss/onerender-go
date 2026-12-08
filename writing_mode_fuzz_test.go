package onerender

import (
	"math"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// FuzzWritingModes lays out, paints, hit-tests and paginates documents whose
// boxes mix the writing modes: nothing may panic, a second layout must change
// nothing, and the same input must give the same page.
func FuzzWritingModes(f *testing.F) {
	f.Add(`html{writing-mode:vertical-rl}`, `<div style="width:80px;height:140px">ab cd<br>ef</div><p style="writing-mode:horizontal-tb">x</p>`, 300.0, 200.0)
	f.Add(`div{writing-mode:vertical-lr;text-orientation:upright}`, `<div>abc <span style="writing-mode:sideways-lr">def</span><div style="display:inline-block;writing-mode:vertical-rl">g</div></div>`, 120.0, 90.0)
	f.Add(`*{writing-mode:sideways-rl;columns:2}`, `<table><tr><td>a<td>b</table><ul><li>x<li>y</ul>`, 50.0, 1e9)
	f.Add(`p{writing-mode:vertical-rl;position:absolute;width:1e9px;float:left}`, `<p>a</p><p style="writing-mode:vertical-lr;inline-size:50%;block-size:calc(1px/0)">b</p>`, 0.5, 0.5)
	f.Add(`html{writing-mode:vertical-rl;text-combine-upright:all}`, `<p>20<span style="text-combine-upright:digits 2">24</span>12345 <i>ab</i>c</p><p style="text-combine-upright:digits 4">1<b>2</b>34</p>`, 200.0, 150.0)
	f.Add(`html{writing-mode:vertical-lr;text-orientation:upright}`, `<form><input value=abc><button>go</button><progress value=1></progress><meter value=1></meter><input type=range><select><option>one</select><textarea>t</textarea></form>`, 300.0, 200.0)
	f.Add(`p{width:30px;height:60px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}`, `<p style="writing-mode:vertical-rl">a long line of text</p><p style="writing-mode:sideways-lr">another long line</p>`, 200.0, 150.0)
	f.Add(`div{columns:2;column-gap:0;height:50px}`, `<div style="writing-mode:vertical-rl"><section style="border:1px solid"><p>a</p><p style="column-span:all">s</p><section><p style="column-span:all">t</p></section><p style="position:absolute">z</p></section></div><div><section><p style="column-span:all">s</p></section></div>`, 200.0, 150.0)
	f.Add(`.r{position:relative;writing-mode:horizontal-tb}`, `<div class=r><div style="writing-mode:vertical-rl;height:90px">ab<span style="position:absolute">c</span>d<span style="position:fixed;right:1px">e</span></div></div>`, 200.0, 150.0)
	f.Add(`.g{display:grid;padding:5px}.s{grid-template:subgrid/subgrid}.v{writing-mode:vertical-rl}`, `<div class=g><div class="g s"><div class=v>1234</div></div></div><div class="g v"><div class="g s"><div>1234</div></div></div>`, 300.0, 200.0)
	f.Fuzz(func(t *testing.T, css, body string, w, h float64) {
		if len(css)+len(body) > 4000 || math.IsNaN(w) || math.IsNaN(h) || math.IsInf(w, 0) || math.IsInf(h, 0) {
			return
		}
		src := "<style>" + strings.ReplaceAll(css, "</", "<\\/") + "</style>" + body
		run := func() (string, *Page) {
			p := fuzzPage(t, src, w, h)
			if p == nil {
				return "", nil
			}
			p.Layout()
			checkGeometry(t, p)
			first := dumpGeometry(p)
			p.Layout()
			if dumpGeometry(p) != first {
				t.Fatal("a second Layout changed the geometry")
			}
			l := NewDisplayList()
			_ = p.Paint(l, PaintOptions{Tags: true})
			p.ElementFromPoint(w/2, h/2)
			p.CaretFromPoint(1, 1)
			p.SetViewport(math.Max(w/2, 1), math.Max(h*2, 1))
			p.Layout()
			return first, p
		}
		a, p := run()
		if p == nil {
			return
		}
		if b, _ := run(); a != b {
			t.Fatal("two pages from the same input differ")
		}
		doc, err := onehtml.ParseBytes([]byte(src))
		if err != nil {
			return
		}
		q := NewPage(Options{Width: 260, Height: 160, Print: true, Fonts: loadTestFonts(t), Limits: Limits{MaxBoxes: 5000}})
		if q.LoadDocument(doc) != nil {
			return
		}
		q.Layout()
		d := q.Paginate(PagedOptions{Width: 300, Height: 200, MaxPages: 30})
		l := NewDisplayList()
		for i := range d.Pages {
			_ = d.PaintPage(l, i, PaintOptions{})
		}
	})
}
