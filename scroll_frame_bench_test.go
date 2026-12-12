package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// scrollerPage is a page with a fixed-height scroll container of n rows
// followed by n rows of page content.
func scrollerPage(n int) string {
	var sb strings.Builder
	sb.WriteString(`<!doctype html><body style="margin:0"><style>.r{height:20px;margin:0;background:#fafafa}#s{height:400px;overflow:auto;width:600px}</style><div id=s>`)
	for i := range n {
		fmt.Fprintf(&sb, `<div class=r>row %d</div>`, i)
	}
	sb.WriteString(`</div>`)
	for i := range n {
		fmt.Fprintf(&sb, `<div class=r>page %d</div>`, i)
	}
	return sb.String()
}

// BenchmarkScrollContainerFrame scrolls one container of a large page by a
// few rows and paints; it reports the damaged area of each frame next to the
// time.
func BenchmarkScrollContainerFrame(b *testing.B) {
	for _, n := range []int{1000, 20000} {
		b.Run(fmt.Sprintf("rows=%d", n), func(b *testing.B) {
			p := newTestPage(b, scrollerPage(n), 800, 600)
			s := byID(b, p, "s")
			prev, cur := NewDisplayList(), NewDisplayList()
			paintFrame(b, p, prev)
			y := 0.0
			step := func() float64 {
				y += 60
				if y > 100000 {
					y = 0
				}
				p.ScrollTo(s, 0, y)
				p.Layout()
				paintFrame(b, p, cur)
				var d DamageRegion
				ComputeDamage(prev, cur, &d)
				prev, cur = cur, prev
				a := 0.0
				for _, r := range d.Residual() {
					a += r.W * r.H
				}
				return a
			}
			step()
			b.ReportAllocs()
			area, n := 0.0, 0
			for b.Loop() {
				area += step()
				n++
			}
			b.ReportMetric(area/float64(max(n, 1)), "redrawpx2/op")
		})
	}
}
