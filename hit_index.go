package onerender

import "math"

// A hit query asks for the elements under one point of the viewport. Building
// the hit items of the whole page costs about the size of the page, so the
// items are kept between queries and found again by position: a grid over the
// viewport lists, per cell, the items that reach it. A query then looks at the
// items of one cell, plus the few that cover most of the viewport, in paint
// order, which is what the full scan does and why both give the same answer.

const (
	hitCell     = 32 // grid cell size in px
	hitMaxCells = 1 << 16
	// hitBigCells is how many cells an item may cover before it goes to the
	// list every query looks at, so that a few page-sized boxes do not fill
	// every cell.
	hitBigCells = 16
	// hitCullMargin is how far outside the viewport a child of a long block
	// lies before the hit walk leaves it out.
	hitCullMargin = 8
)

// hitKey is what the items depend on: the fragments (a layout that only
// recolours leaves them as they were), the scroll offsets and the viewport.
// A page that changes anything else (animations running, paged output) is
// scanned afresh by every query.
type hitKey struct {
	root          *Fragment
	scrollGen     uint64
	hitGen        uint64
	width, height float64
}

// hitIndex is the retained hit items and the grid over them.
type hitIndex struct {
	w     *hitWalk
	key   hitKey
	valid bool

	gx, gy  int // grid size in cells
	cell    float64
	x0, y0  float64 // grid origin: the viewport corner, less a pixel
	start   []int32 // cell c holds entries[start[c]:start[c+1]]
	entries []int32 // item indexes, ascending within a cell
	big     []int32 // items covering many cells, ascending
	cand    []int32 // the answer of the last query, topmost first
	cursor  []int32 // fill positions while the grid is built
	counts  []int32
}

// hitCandidates returns the walk holding the page's hit items and the indexes
// of the items that can contain the point, topmost first. The slice is only
// good until the next query.
func (p *Page) hitCandidates(x, y float64) (*hitWalk, []int32) {
	ix := &p.hitIdx
	key := hitKey{p.root, p.scrollGen, p.hitGen, p.opts.Width, p.opts.Height}
	cacheable := p.paged == nil && p.anim.idle()
	if !cacheable || !ix.valid || ix.key != key {
		ix.build(p, key, cacheable)
	}
	ix.cand = ix.cand[:0]
	if !cacheable || ix.gx == 0 {
		for i := len(ix.w.list.items) - 1; i >= 0; i-- {
			ix.cand = append(ix.cand, int32(i))
		}
		return ix.w, ix.cand
	}
	cx, cy := int(math.Floor((x-ix.x0)/ix.cell)), int(math.Floor((y-ix.y0)/ix.cell))
	var cell []int32
	if cx >= 0 && cy >= 0 && cx < ix.gx && cy < ix.gy {
		c := cy*ix.gx + cx
		cell = ix.entries[ix.start[c]:ix.start[c+1]]
	}
	// Merge the two ascending lists from the top.
	i, j := len(cell)-1, len(ix.big)-1
	for i >= 0 || j >= 0 {
		switch {
		case j < 0 || i >= 0 && cell[i] > ix.big[j]:
			ix.cand = append(ix.cand, cell[i])
			i--
		default:
			ix.cand = append(ix.cand, ix.big[j])
			j--
		}
	}
	return ix.w, ix.cand
}

// build makes the hit items of the page again and, when they will be kept,
// the grid over the part of them a query can reach.
func (ix *hitIndex) build(p *Page, key hitKey, keep bool) {
	if ix.w == nil {
		ix.w = &hitWalk{pool: &p.hit}
	}
	w := ix.w
	w.p, w.depth, w.order, w.rank = p, 0, 0, nil
	w.list.items, w.list.clips = w.list.items[:0], w.list.clips[:0]
	w.view = nil
	if p.paged == nil {
		// Queries lie in the viewport; a point within a pixel of its edge still
		// rounds into it.
		w.view = &Rect{-2, -2, math.Max(p.opts.Width, 1) + 4, math.Max(p.opts.Height, 1) + 4}
	}
	w.buildContext(p.root, 0, 0, identityAffine, nil, &w.list.items, nil)
	ix.key, ix.valid, ix.gx, ix.gy = key, keep, 0, 0
	if !keep {
		return
	}
	// Queries lie in the viewport (a point outside it has no element), so
	// only items that reach it are listed.
	ix.cell = hitCell
	vw, vh := math.Max(p.opts.Width, 1), math.Max(p.opts.Height, 1)
	for (math.Ceil((vw+2)/ix.cell))*(math.Ceil((vh+2)/ix.cell)) > hitMaxCells {
		ix.cell *= 2
	}
	ix.x0, ix.y0 = -1, -1
	ix.gx, ix.gy = int(math.Ceil((vw+2)/ix.cell)), int(math.Ceil((vh+2)/ix.cell))
	cells := ix.gx * ix.gy
	ix.counts = growInt32(ix.counts, cells+1)
	clear(ix.counts)
	ix.big = ix.big[:0]
	items := w.list.items
	for pass := 0; pass < 2; pass++ {
		if pass == 1 {
			n := int32(0)
			ix.start = growInt32(ix.start, cells+1)
			for c := 0; c < cells; c++ {
				ix.start[c] = n
				n += ix.counts[c]
			}
			ix.start[cells] = n
			ix.entries = growInt32(ix.entries, int(n))
			ix.cursor = growInt32(ix.cursor, cells)
			copy(ix.cursor, ix.start[:cells])
		}
		for i := range items {
			it := &items[i]
			if it.skip || it.node == NoNode {
				continue // the scan never returns such an item
			}
			c0, c1, r0, r1, ok := ix.span(it.bb)
			if !ok {
				continue
			}
			if (c1-c0+1)*(r1-r0+1) > hitBigCells {
				if pass == 0 {
					ix.big = append(ix.big, int32(i))
				}
				continue
			}
			for r := r0; r <= r1; r++ {
				for c := c0; c <= c1; c++ {
					cell := r*ix.gx + c
					if pass == 0 {
						ix.counts[cell]++
					} else {
						ix.entries[ix.cursor[cell]] = int32(i)
						ix.cursor[cell]++
					}
				}
			}
		}
	}
}

// span gives the cells a box reaches, clipped to the grid; ok is false when it
// reaches none (or its bounds are not numbers, which no point is inside).
func (ix *hitIndex) span(b Rect) (c0, c1, r0, r1 int, ok bool) {
	x1, y1 := b.X+b.W, b.Y+b.H
	if math.IsNaN(b.X) || math.IsNaN(b.Y) || math.IsNaN(x1) || math.IsNaN(y1) {
		return 0, 0, 0, 0, false
	}
	gw, gh := float64(ix.gx)*ix.cell+ix.x0, float64(ix.gy)*ix.cell+ix.y0
	if x1 < ix.x0 || y1 < ix.y0 || b.X > gw || b.Y > gh {
		return 0, 0, 0, 0, false
	}
	clampCell := func(v float64, n int) int {
		if v < 0 {
			return 0
		}
		if v >= float64(n) {
			return n - 1
		}
		return int(v)
	}
	return clampCell(math.Floor((b.X-ix.x0)/ix.cell), ix.gx), clampCell(math.Floor((x1-ix.x0)/ix.cell), ix.gx),
		clampCell(math.Floor((b.Y-ix.y0)/ix.cell), ix.gy), clampCell(math.Floor((y1-ix.y0)/ix.cell), ix.gy), true
}

func growInt32(s []int32, n int) []int32 {
	if cap(s) < n {
		return make([]int32, n, n+n/4)
	}
	return s[:n]
}
