package onerender

import (
	"math/rand"
	"slices"
	"testing"
)

// The run of children the search finds is the set the child-by-child test
// keeps, for any band, margin and offset.
func TestCullRangeMatchesCulled(t *testing.T) {
	p := newTestPage(t, scrollerPage(400), 800, 600)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	q := &painter{p: p, pool: &paintPool{}}
	var parent *Fragment
	var find func(f *Fragment)
	find = func(f *Fragment) {
		if parent == nil && len(f.Children) >= 300 {
			parent = f
		}
		for _, c := range f.Children {
			if parent == nil && c.Kind == FragBox {
				find(c)
			}
		}
	}
	find(p.root)
	if parent == nil || !searchableKids(parent).ok {
		t.Fatal("no searchable long parent")
	}
	rng := rand.New(rand.NewSource(1))
	for range 500 {
		py := float64(rng.Intn(4000) - 2000)
		lo := float64(rng.Intn(6000) - 3000)
		hi := lo + float64(rng.Intn(800))
		m := float64(256 + rng.Intn(300))
		a, b, keep, ok := q.cullRange(parent, py, 0, lo, hi, m)
		if !ok {
			t.Fatal("range refused")
		}
		for i, ch := range parent.Children {
			if clipsContent(ch) {
				continue // its content is clipped to the box, so the box decides
			}
			want := !q.culled(ch, py+ch.Y, lo, hi, m)
			if got := i >= a && i < b || slices.Contains(keep, int32(i)); got != want {
				t.Fatalf("child %d kept=%v by search, %v by test (py %v band %v..%v margin %v)", i, got, want, py, lo, hi, m)
			}
		}
	}
}
