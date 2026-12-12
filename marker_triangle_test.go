package onerender

import (
	"math"
	"testing"
)

// A disclosure triangle is 0.655 em across its base and 0.573 em deep and
// starts at the edge of its box, with the same top as a bullet (observed in
// browsers), in both directions.
func TestDisclosureTriangleSizeFollowsFont(t *testing.T) {
	const css = `<style>body{margin:0;font:16px/20px "Liberation Sans"}details{margin:4px 8px}</style>`
	box := func(html string) (x0, y0, x1, y1 float64) {
		p := newTestPage(t, css+html, 200, 40)
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		x0, y0, x1, y1 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		found := false
		for i, it := range l.All() {
			if it.Kind != ItemFillPath {
				continue
			}
			found = true
			c := l.PathOf(i).Coords
			for k := 0; k+1 < len(c); k += 2 {
				x0, x1 = math.Min(x0, c[k]), math.Max(x1, c[k])
				y0, y1 = math.Min(y0, c[k+1]), math.Max(y1, c[k+1])
			}
		}
		if !found {
			t.Fatal("no triangle painted")
		}
		return
	}
	near := func(what string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.01 {
			t.Errorf("%s = %.3f, want %.3f", what, got, want)
		}
	}
	base, depth := 0.655*16, 0.573*16
	x0, y0, x1, y1 := box(`<body dir="ltr"><details><summary>Summary</summary>Body</details></body>`)
	near("closed ltr: start edge", x0, 8)
	near("closed ltr: depth", x1-x0, depth)
	near("closed ltr: base", y1-y0, base)
	near("closed ltr: top", y0, 8.5)
	x0, y0, x1, y1 = box(`<body dir="rtl"><details><summary>Summary</summary>Body</details></body>`)
	near("closed rtl: start edge", x1, 192)
	near("closed rtl: depth", x1-x0, depth)
	near("closed rtl: base", y1-y0, base)
	x0, y0, x1, y1 = box(`<body dir="ltr"><details open><summary>Summary</summary></details></body>`)
	near("open: start edge", x0, 8)
	near("open: base", x1-x0, base)
	near("open: depth", y1-y0, depth)
}
