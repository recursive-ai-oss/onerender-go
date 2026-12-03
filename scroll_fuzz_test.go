package onerender

import (
	"math"
	"testing"
)

// FuzzScroll builds a box tree from the input, lays it out with and without
// classic scrollbars and scrolls every scroll container, checking that
// nothing panics, offsets stay in range and a second run gives the same
// geometry.
func FuzzScroll(f *testing.F) {
	f.Add(uint64(1), uint8(0), uint8(3))
	f.Add(uint64(0xdeadbeef), uint8(1), uint8(4))
	f.Fuzz(func(t *testing.T, seed uint64, mode uint8, depth uint8) {
		r := prng(seed | 1)
		spec := genScrollSpec(&r, int(depth%5))
		run := func() string {
			p := newScrollPage(ScrollbarMode(mode % 2))
			spec.build(p.Tree(), NoNode)
			p.Layout()
			var all []*scrollSpec
			spec.all(&all)
			for _, n := range all {
				m, ok := p.ScrollMetrics(n.id)
				if !ok {
					continue
				}
				p.ScrollTo(n.id, 1e9, -1e9)
				x, y := p.ScrollOffset(n.id)
				if x > m.MaxScrollLeft || x < m.MinScrollLeft || y > m.MaxScrollTop || y < m.MinScrollTop || math.IsNaN(x) || math.IsNaN(y) {
					t.Fatalf("offset %v, %v outside [%v,%v] x [%v,%v]", x, y, m.MinScrollLeft, m.MaxScrollLeft, m.MinScrollTop, m.MaxScrollTop)
				}
				p.BoundingClientRect(n.id)
				p.ElementFromPoint(x+1, y+1)
			}
			return pageDump(p)
		}
		if a, b := run(), run(); a != b {
			t.Fatal("layout is not deterministic")
		}
	})
}

// BenchmarkScroll scrolls a box in a tree of about a thousand boxes and
// reads back the geometry of a box inside it: no layout happens.
func BenchmarkScroll(b *testing.B) {
	p := newScrollPage(ScrollbarsClassic)
	tr := p.Tree()
	rs := NewStyle()
	rs.Display = DisplayBlock
	root := tr.NewElement("html", rs)
	tr.SetRoot(root)
	bs := NewStyle()
	bs.Display = DisplayBlock
	bs.Width, bs.Height = PxLength(400), PxLength(300)
	bs.OverflowY = OverflowAuto
	box := tr.NewElement("div", bs)
	tr.AppendChild(root, box)
	var leaf NodeID
	for i := 0; i < 1000; i++ {
		st := NewStyle()
		st.Display = DisplayBlock
		st.Height = PxLength(20)
		if i%50 == 0 {
			st.Position = PositionSticky
			st.Inset[EdgeTop] = PxLength(0)
		}
		leaf = tr.NewElement("div", st)
		tr.AppendChild(box, leaf)
	}
	p.Layout()
	root0 := p.Root()
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i++
		p.ScrollTo(box, 0, float64(i%5000))
		p.BoundingClientRect(leaf)
	}
	if p.Root() != root0 {
		b.Fatal("scrolling laid out again")
	}
}
