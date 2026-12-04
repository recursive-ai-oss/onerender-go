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
