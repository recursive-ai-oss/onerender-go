package onerender

import (
	"math"
	"reflect"
	"testing"
)

var (
	growGlyphs = []uint16{1, 2, 3, 4, 5, 6, 7, 8}
	growX      = []float64{0, 7, 14, 21, 28, 35, 42, 49}
)

// growCells adds n cells to the list, each a clip, a fill, a run of eight
// glyphs and the pop: four items and eight glyphs.
func growCells(tb testing.TB, l *DisplayList, n int, text bool) {
	black := SolidPaint(Color{A: 1})
	for i := range n {
		owner := uint32(l.Len() + 1)
		r := Rect{Y: float64(i) * 20, W: 100, H: 20}
		l.PushClipRect(MakeItemID(owner, 1, 0), r)
		l.FillRect(MakeItemID(owner, 2, 0), r, black)
		if text {
			l.DrawGlyphRun(MakeItemID(owner, 3, 0), GlyphRunSpec{Size: 14, Origin: [2]float64{2, r.Y + 15}, Color: Color{A: 1}, Glyphs: growGlyphs, X: growX, Text: "abcdefgh"})
		}
		l.PopClip()
	}
	if err := l.Validate(); err != nil {
		tb.Fatal(err)
	}
}

func TestDisplayListGrowReservesOnce(t *testing.T) {
	const cells = 700
	l := NewDisplayList()
	l.Grow(4*cells, 8*cells)
	items, glyphs := cap(l.items), [4]int{cap(l.glyphs), cap(l.gx), cap(l.gy), cap(l.clusters)}
	if items < 4*cells || glyphs[0] < 8*cells {
		t.Fatalf("room for %d items and %d glyphs", items, glyphs[0])
	}
	growCells(t, l, cells, true)
	if l.Len() != 4*cells {
		t.Fatalf("%d items", l.Len())
	}
	if cap(l.items) != items || [4]int{cap(l.glyphs), cap(l.gx), cap(l.gy), cap(l.clusters)} != glyphs {
		t.Errorf("the reserved storage grew again: items %d to %d", items, cap(l.items))
	}

	// The index by id is reserved too: filling a reserved list with items that
	// have no other payload allocates nothing.
	reserve := func() *DisplayList {
		l := NewDisplayList()
		l.Grow(3*cells, 0)
		l.stack = make([]scope, 0, 4)
		return l
	}
	bare := testing.AllocsPerRun(10, func() { reserve() })
	filled := testing.AllocsPerRun(10, func() { growCells(t, reserve(), cells, false) })
	if filled != bare {
		t.Errorf("filling a reserved list allocates %v times", filled-bare)
	}
}

// Room asked for on a list that holds items keeps them findable, and a
// cleared list that already has the room is not given it again.
func TestDisplayListGrowKeepsItems(t *testing.T) {
	l := NewDisplayList()
	growCells(t, l, 3, true)
	l.Grow(1000, 1000)
	growCells(t, l, 100, true)
	for i, it := range l.All() {
		if it.ID != 0 && l.Find(it.ID) != i {
			t.Fatalf("item %d found at %d", i, l.Find(it.ID))
		}
	}
	l.Clear()
	if n := testing.AllocsPerRun(10, func() { l.Grow(400, 800) }); n != 0 {
		t.Errorf("growing a cleared list that has the room allocates %v times", n)
	}
}

func TestDisplayListGrowCounts(t *testing.T) {
	var l DisplayList // the zero list
	l.Grow(0, 0)
	l.Grow(-1, math.MinInt)
	if cap(l.items) != 0 || cap(l.glyphs) != 0 || l.ids != nil {
		t.Error("asking for nothing reserved something")
	}
	if testing.Short() {
		return // a full list is hundreds of megabytes
	}
	l.Grow(math.MaxInt, math.MaxInt)
	if c := cap(l.items); c < ListMaxItems || c > ListMaxItems+ListMaxItems/4 {
		t.Errorf("a huge count reserved %d items", c)
	}
	if c := cap(l.glyphs); c < ListMaxGlyphs || c > ListMaxGlyphs+ListMaxGlyphs/4 {
		t.Errorf("a huge count reserved %d glyphs", c)
	}
}

// The pages of a workbook or report built by hand: a new list each time, with
// and without asking for its room first.
func BenchmarkDisplayListBuild(b *testing.B) {
	for _, c := range []struct {
		name  string
		cells int
	}{{"500 cells", 500}, {"10000 cells", 10000}} {
		for _, grow := range []bool{false, true} {
			name := c.name
			if grow {
				name += " grown"
			}
			b.Run(name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					l := NewDisplayList()
					if grow {
						l.Grow(4*c.cells, 8*c.cells)
					}
					growCells(b, l, c.cells, true)
				}
			})
		}
	}
	b.Logf("Item is %d bytes", reflect.TypeOf(Item{}).Size())
}
