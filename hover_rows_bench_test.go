package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// hoverRowsPage is n rows of one line of text; a row under the pointer takes a
// background. With base set every row has a background of its own, so hover
// only changes its colour; without it the background appears and goes.
func hoverRowsPage(n int, base bool) string { return hoverRowsPageWith(n, base, "") }

func hoverRowsPageWith(n int, base bool, head string) string {
	var sb strings.Builder
	sb.WriteString(`<!doctype html><body style="margin:0"><style>.r{height:20px;margin:0}`)
	if base {
		sb.WriteString(`.r{background:#fafafa}`)
	}
	sb.WriteString(`.r:hover{background:#cde}</style>`)
	sb.WriteString(head)
	for i := range n {
		fmt.Fprintf(&sb, `<div class=r>row %d</div>`, i)
	}
	return sb.String()
}

// BenchmarkHoverBackgroundRows moves the pointer between two rows of a long
// page, each with a hover background, and runs the whole frame: restyle,
// layout and paint.
func BenchmarkHoverBackgroundRows(b *testing.B) {
	for _, n := range []int{1000, 20000, 100000} {
		for _, base := range []bool{false, true} {
			name := fmt.Sprintf("rows=%d/appear", n)
			if base {
				name = fmt.Sprintf("rows=%d/recolour", n)
			}
			b.Run(name, func(b *testing.B) {
				p := newTestPage(b, hoverRowsPage(n, base), 800, 600)
				ys := [2]float64{10, 10 + 20*7}
				l := NewDisplayList()
				move := func(i int) {
					p.Pointer(PointerInput{Action: PointerMove, X: 30, Y: ys[i&1]})
					p.Layout()
					paintFrame(b, p, l)
				}
				move(0)
				move(1)
				b.ReportAllocs()
				i := 0
				fp := p.fullPaints
				for b.Loop() {
					i++
					move(i)
				}
				b.ReportMetric(float64(p.fullPaints-fp)/float64(max(i, 1)), "fullpaints/op")
			})
		}
	}
}

// BenchmarkHoverRowsFocusedField is BenchmarkHoverBackgroundRows with a text
// field that holds focus, so that the page also has a caret and a selection.
func BenchmarkHoverRowsFocusedField(b *testing.B) {
	for _, n := range []int{1000, 20000} {
		b.Run(fmt.Sprintf("rows=%d", n), func(b *testing.B) {
			p := newTestPage(b, hoverRowsPageWith(n, true, `<input id=t value="hello">`), 800, 600)
			p.Focus(byID(b, p, "t"), FocusOptions{FromKeyboard: true})
			ys := [2]float64{50, 50 + 20*7}
			l := NewDisplayList()
			move := func(i int) {
				p.Pointer(PointerInput{Action: PointerMove, X: 30, Y: ys[i&1]})
				p.Layout()
				paintFrame(b, p, l)
			}
			move(0)
			move(1)
			b.ReportAllocs()
			i := 0
			fp := p.fullPaints
			for b.Loop() {
				i++
				move(i)
			}
			b.ReportMetric(float64(p.fullPaints-fp)/float64(max(i, 1)), "fullpaints/op")
		})
	}
}
