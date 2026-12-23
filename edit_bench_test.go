package onerender

import (
	"strings"
	"testing"
)

// benchSibling alternates the height of #s and lays the page out again. It
// checks that the node last laid out is where a page that size puts it.
func benchSibling(b *testing.B, p *Page, check func() bool) {
	b.Helper()
	s := byID(b, p, "s")
	tr := p.Tree()
	shortSt := *tr.Style(s)
	tallSt := shortSt
	shortSt.Height, tallSt.Height = PxLength(30000), PxLength(31000)
	styles := [2]*Style{&shortSt, &tallSt}
	i := 0
	for range warmEdits {
		i ^= 1
		tr.SetStyle(s, styles[i])
		p.Layout()
		if !check() {
			b.Fatal("the layout is wrong after the edit")
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		i ^= 1
		tr.SetStyle(s, styles[i])
		p.Layout()
	}
}

// BenchmarkFlexItemTwoSizes relays out a flex item of 10,000 children that is
// measured at its content height and placed at its sibling's, which moves
// every child from where the measure had it.
func BenchmarkFlexItemTwoSizes(b *testing.B) {
	p := newTestPage(b, `<div style="display:flex"><div style="display:flex;flex-direction:column;justify-content:center;width:200px"><div id=a style="height:2px"></div>`+
		strings.Repeat(`<div style="height:2px"></div>`, 9999)+`</div><div id=s style="height:30000px;width:10px"></div></div>`, 1280, 800)
	a := byID(b, p, "a")
	benchSibling(b, p, func() bool {
		r, _ := p.BoundingClientRect(a)
		return r.Y > 4000
	})
}

// BenchmarkTableRowsBesideAbsolute edits a block beside 10,000 table rows that
// share a wrapper with an absolutely positioned box.
func BenchmarkTableRowsBesideAbsolute(b *testing.B) {
	p := newTestPage(b, `<div id=s style="height:30000px"></div><div><table>`+
		strings.Repeat(`<tr><td>one</td><td>two</td></tr>`, 10000)+`</table><div id=a style="position:absolute">x</div></div>`, 1280, 800)
	a := byID(b, p, "a")
	benchSibling(b, p, func() bool {
		r, _ := p.BoundingClientRect(a)
		return r.Y > 30000
	})
}
