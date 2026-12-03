package onerender

import (
	"slices"
	"testing"
)

// Glyphs of one cluster that are not next to each other (reordered marks)
// add up in that cluster, and the cuts stay in ascending offset order.
func TestBuildCutsOutOfOrderClusters(t *testing.T) {
	p := &piece{s: 0, e: 6, glyphs: make([]uint16, 5), adv: []float64{1, 2, 4, 8, 16}, cl: []int32{0, 3, 0, 5, 3}}
	buildCuts(p)
	want := []cut{{0, 0}, {3, 5}, {5, 23}, {6, 31}}
	if len(p.cuts) != len(want) {
		t.Fatalf("cuts = %v, want %v", p.cuts, want)
	}
	for i := range want {
		if p.cuts[i] != want[i] {
			t.Fatalf("cuts = %v, want %v", p.cuts, want)
		}
	}
}

// A long run of ascending clusters is linear: a shaped word of millions of
// glyphs must not look each offset up in all the ones before it.
func TestBuildCutsLongRun(t *testing.T) {
	const n = 200000
	p := &piece{s: 0, e: n, glyphs: make([]uint16, n), adv: make([]float64, n), cl: make([]int32, n)}
	for i := range p.cl {
		p.cl[i], p.adv[i] = int32(i), 1
	}
	buildCuts(p)
	if len(p.cuts) != n+1 || p.width != n {
		t.Fatalf("got %d cuts, width %v", len(p.cuts), p.width)
	}
}

func TestClusterOrder(t *testing.T) {
	for _, c := range []struct {
		cl   []int32
		want int8
	}{{nil, 1}, {[]int32{0, 0, 3, 5}, 1}, {[]int32{5, 3, 3, 0}, -1}, {[]int32{0, 5, 3}, 0}, {[]int32{4, 4}, 1}} {
		if got := clusterOrder(c.cl); got != c.want {
			t.Errorf("clusterOrder(%v) = %d, want %d", c.cl, got, c.want)
		}
	}
}

// Slicing a piece by searching its sorted clusters gives what looking at every
// glyph gives, for ascending and descending runs, with and without a cluster
// of several glyphs straddling a cut.
func TestSlicePieceSearchMatchesScan(t *testing.T) {
	build := func(desc bool, multi int) *piece {
		p := &piece{s: 0, e: 40}
		for c := 0; c < 40; c++ {
			k := 1
			if c == multi {
				k = 2
			}
			for j := 0; j < k; j++ {
				p.glyphs = append(p.glyphs, uint16(c+1))
				p.adv = append(p.adv, float64(c+1))
				p.cl = append(p.cl, int32(c))
			}
		}
		if desc {
			p.rtl = true
			slices.Reverse(p.glyphs)
			slices.Reverse(p.adv)
			slices.Reverse(p.cl)
		}
		buildCuts(p)
		return p
	}
	for _, desc := range []bool{false, true} {
		for _, multi := range []int{-1, 7} {
			for a := 0; a < 40; a += 3 {
				for b := a + 1; b <= 40; b += 5 {
					fast, slow := build(desc, multi), build(desc, multi)
					slow.order = 0
					f, s := slicePiece(fast, a, b), slicePiece(slow, a, b)
					if (f == nil) != (s == nil) {
						t.Fatalf("desc=%v multi=%d [%d,%d): nil differs", desc, multi, a, b)
					}
					if f != nil && (!slices.Equal(f.glyphs, s.glyphs) || !slices.Equal(f.cl, s.cl) || f.width != s.width) {
						t.Fatalf("desc=%v multi=%d [%d,%d): %v vs %v", desc, multi, a, b, f.glyphs, s.glyphs)
					}
				}
			}
		}
	}
}
