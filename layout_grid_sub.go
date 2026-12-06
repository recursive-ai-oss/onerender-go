package onerender

import "math"

// Subgrids (CSS Grid 2 section 9). A grid item that is a grid container with
// `subgrid` in an axis shares the tracks of its parent in that axis instead
// of making its own. While the parent sizes its tracks, the subgrid's items
// take part as if they were the parent's own items, with the subgrid's
// margin, border and padding (and any difference in gap) added at the edges
// they touch. Once the tracks are final, the subgrid is laid out with the
// slice of them it spans, shrunk by those same edge amounts.

// maxSubgridNest bounds how many subgrids may nest inside one grid being
// sized; deeper ones are sized as ordinary grid items.
const maxSubgridNest = 32

// subAxis is what a parent grid imposes on a subgrid along one axis: the
// sizes and offsets of the tracks it spans (relative to the subgrid's
// content edge) and the gap between them.
type subAxis struct {
	on         bool
	sizes, pos []float64
	gap        float64
	// endLine is the position of the last line, see gridAxis.endLine.
	endLine    float64
	hasEndLine bool
}

// subLink ties a run that is only measuring a subgrid to the grid whose
// tracks it shares.
type subLink struct {
	// root is the run that owns the tracks; off the first of them the
	// subgrid spans and span how many it spans.
	root      *gridRun
	off, span int
	// rev is set when the subgrid's lines run against the root's: its start
	// edge is where the root's tracks end (CSS Grid 2 section 9, a subgrid in
	// the opposite writing direction).
	rev bool
	// mbp0 and mbp1 are the subgrid's own margin, border and padding at its
	// start and end edges.
	mbp0, mbp1 float64
	// es and ee are the extra space at the start and end edges including
	// what the subgrids around it add; gapX is half the gap difference at
	// an inner line; gap the gap between the subgrid's tracks.
	es, ee, gapX, gap float64
}

// imposed reports whether the run's tracks in an axis come from a parent.
func (g *gridRun) imposed(a int) bool { return g.link[a] != nil || g.fixed[a] != nil }

// spanOf returns the number of tracks a run shares in an imposed axis.
func (g *gridRun) spanOf(a int) int {
	if l := g.link[a]; l != nil {
		return l.span
	}
	if f := g.fixed[a]; f != nil {
		return len(f.sizes)
	}
	return 0
}

// rootOf returns the run that owns the tracks the run uses in an axis.
func (g *gridRun) rootOf(a int) *gridRun {
	if l := g.link[a]; l != nil {
		return l.root
	}
	return g
}

// rootIdx maps a track index of the run to the root's track index.
func (g *gridRun) rootIdx(a, p int) int { return g.rootLo(a, p, 1) }

// rootLo maps the span of tracks starting at p of the run to the lowest root
// track index it covers.
func (g *gridRun) rootLo(a, p, span int) int {
	if l := g.link[a]; l != nil {
		q := p - g.ax[a].offset
		if l.rev {
			return l.off + l.span - (q + span)
		}
		return l.off + q
	}
	return p
}

// reversed reports whether the run's lines run against its root's in an axis.
func (g *gridRun) reversed(a int) bool {
	l := g.link[a]
	return l != nil && l.rev
}

// expandSub gives an imposed axis its explicit grid: one track per spanned
// parent track, with the line names the subgrid declares.
func (ax *gridAxis) expandSub(tpl *GridTemplate, span int) {
	ax.names = map[string][]int{}
	ax.autoFit = false
	ax.autoStart, ax.autoLen = 0, 0
	if span > maxGridTracks {
		span = maxGridTracks
	}
	ax.tpl = make([]GridTrackSize, span)
	ax.tplLen, ax.explicit = span, span
	lines := span + 1
	var names [][]string
	if tpl.Subgrid {
		names = tpl.SubNames
		if tpl.hasSubAuto && len(tpl.SubAuto) > 0 && tpl.SubAutoAt >= 0 && tpl.SubAutoAt <= len(tpl.SubNames) {
			reps := (lines - len(tpl.SubNames)) / len(tpl.SubAuto)
			names = append(names[:tpl.SubAutoAt:tpl.SubAutoAt], make([][]string, 0, lines)...)
			for r := 0; r < reps; r++ {
				names = append(names, tpl.SubAuto...)
			}
			names = append(names, tpl.SubNames[tpl.SubAutoAt:]...)
		}
	}
	for i, list := range names {
		if i >= lines {
			break
		}
		for _, n := range list {
			l := ax.names[n]
			if len(l) == 0 || l[len(l)-1] != i+1 {
				ax.names[n] = append(l, i+1)
			}
		}
	}
}

// applyFixed copies the tracks a parent imposed on the laid-out subgrid into
// the run.
func (g *gridRun) applyFixed() {
	for a := 0; a < 2; a++ {
		d := g.fixed[a]
		if d == nil {
			continue
		}
		ax := &g.ax[a]
		ax.gap = d.gap
		ax.endLine, ax.hasEndLine = d.endLine, d.hasEndLine
		for j := range ax.tracks {
			t := &ax.tracks[j]
			i := j - ax.offset
			if i < 0 || i >= len(d.sizes) {
				t.base, t.size = 0, 0
				if i >= len(d.sizes) && len(d.sizes) > 0 {
					t.pos = d.pos[len(d.sizes)-1] + d.sizes[len(d.sizes)-1]
				}
				continue
			}
			t.base, t.size, t.pos = d.sizes[i], d.sizes[i], d.pos[i]
		}
		g.ready[a] = true
	}
}

// fixedExtent returns where the imposed tracks of an axis end.
func (g *gridRun) fixedExtent(a int) float64 {
	end := 0.0
	for i := range g.ax[a].tracks {
		t := &g.ax[a].tracks[i]
		end = math.Max(end, t.pos+t.size)
	}
	return end
}

// setupSubs creates the runs of the items that are subgrids. A subgrid in
// the columns is set up at once; one in the rows only waits for the column
// sizes, since its own columns depend on them.
func (g *gridRun) setupSubs() {
	if g.nest >= maxSubgridNest {
		return
	}
	for _, it := range g.items {
		st := it.st
		if it.box.Kind != BoxBlock || !st.IsGridContainer() {
			continue
		}
		cs, rs := st.Grid.Columns.Subgrid, st.Grid.Rows.Subgrid
		if !cs && !rs {
			continue
		}
		it.subAx = [2]bool{cs, rs}
		sr := g.c.newGridRun(it.box)
		sr.nest = g.nest + 1
		sr.in = g.in
		it.sub = sr
		e := edgeSetNoPercent(st)
		for a := 0; a < 2; a++ {
			if !it.subAx[a] {
				continue
			}
			m0, m1 := e.ml+e.bl+e.pl, e.mr+e.br+e.pr
			if a == gRow {
				m0, m1 = e.mt+e.bt+e.pt, e.mb+e.bb+e.pb
			}
			rev := g.reversed(a)
			if a == gCol && st.Direction != g.st.Direction {
				rev = !rev
			}
			sr.link[a] = &subLink{root: g.rootOf(a), off: g.rootLo(a, it.pos[a], it.span[a]), span: it.span[a], rev: rev, mbp0: m0, mbp1: m1}
		}
		if cs {
			sr.setup(availInfo{}, availInfo{})
		} else {
			it.late = true
		}
	}
}

// lateSetups sets up the subgrids that only share rows now that the column
// sizes are known: their own columns are sized for the width the item takes.
func (g *gridRun) lateSetups() {
	for _, it := range g.items {
		if !it.late || it.sub == nil {
			continue
		}
		it.late = false
		if !g.measureAllowed() {
			it.subAx, it.sub = [2]bool{}, nil
			continue
		}
		aw := g.areaSize(it, gCol)
		out := g.layoutItemPlain(it, aw)
		cw := math.Max(0, out.frag.W-resolveEdges(it.st, aw).bpH())
		sr := it.sub
		sr.colW = cw
		sr.setup(availFor(true, cw, 0, math.Inf(1)), availInfo{})
		sr.sizeColumns(cw, true, sizeDefinite)
		sr.positionAxis(gCol, cw, true)
		sr.afterCols()
	}
}

// layoutItemPlain lays an item out as an ordinary item, to learn the width
// it takes.
func (g *gridRun) layoutItemPlain(it *gItem, aw float64) blockOut {
	saved := it.subAx
	it.subAx = [2]bool{}
	defer func() { it.subAx = saved }()
	if g.c.sub != nil {
		delete(g.c.sub, it.box)
	}
	return g.layoutItem(it, aw, 0, false, false)
}

// afterCols runs once the column tracks of the run are positioned: the
// subgrids sharing them take their slice, and the ones that need the column
// sizes are set up.
func (g *gridRun) afterCols() {
	g.imposeSubs(gCol)
	g.lateSetups()
}

// colContribsAll computes the column contributions of the items, descending
// into subgrids that share the columns.
func (g *gridRun) colContribsAll() {
	for _, it := range g.items {
		if it.sub != nil && it.subAx[gCol] {
			it.sub.colContribsAll()
			continue
		}
		g.colContribs(it)
	}
}

// resolveLinks works out the edge extras of every subgrid below the run in
// an axis. es and ee are the extras at the run's own edges, gapUsed its gap
// and rootGap the gap of the grid that owns the tracks.
func (g *gridRun) resolveLinks(a int, es, ee, gapUsed, rootGap, basis float64, def bool) {
	if g.nest >= maxSubgridNest {
		return
	}
	gapX := (gapUsed - rootGap) / 2
	n := len(g.ax[a].tracks)
	for _, it := range g.items {
		if it.sub == nil || !it.subAx[a] {
			continue
		}
		l := it.sub.link[a]
		j0 := it.pos[a] - g.ax[a].offset
		j1 := j0 + it.span[a]
		// es and ee lie at the root's start and end; the run's own start is
		// the root's end when it runs against it.
		gs, ge := es, ee
		if g.reversed(a) {
			gs, ge = ee, es
		}
		sx, ex := gapX, gapX
		if j0 <= 0 {
			sx = gs
		}
		if j1 >= n {
			ex = ge
		}
		l.es, l.ee = sx+l.mbp0, ex+l.mbp1
		if l.rev {
			l.es, l.ee = l.ee, l.es
		}
		gl := it.st.Grid.ColumnGap
		if a == gRow {
			gl = it.st.Grid.RowGap
		}
		l.gap = gapUsed
		if gl.Kind != LengthAuto && gl.Kind != LengthNone {
			l.gap = gridGapPx(gl, basis, def)
		}
		l.gapX = (l.gap - rootGap) / 2
		it.sub.resolveLinks(a, l.es, l.ee, l.gap, rootGap, basis, def)
	}
}

// collectSizes lists the items that size the tracks of an axis: the run's own
// items and, for subgrids sharing the axis, their items with the edge extras
// added.
func (g *gridRun) collectSizes(a int, out *[]sizeItem) {
	l := g.link[a]
	for _, it := range g.items {
		s := g.rootLo(a, it.pos[a], it.span[a])
		e := s + it.span[a]
		if l != nil {
			// CSS Grid 2 section 9: a subgrid has only the tracks it spans.
			// An item placed in an implicit track before or after them
			// shares no parent track, so it adds nothing to the parent's
			// sizes; one that straddles an edge counts for the part inside.
			s, e = max(s, l.off), min(e, l.off+l.span)
			if s >= e {
				if it.sub != nil && it.subAx[a] {
					it.sub.collectSizes(a, out)
				}
				continue
			}
		}
		if it.sub != nil && it.subAx[a] {
			sl := it.sub.link[a]
			x := sl.es + sl.ee
			*out = append(*out, sizeItem{s: s, e: e, minC: x, minContent: x, maxContent: x})
			it.sub.collectSizes(a, out)
			continue
		}
		x := 0.0
		if l != nil {
			if s == l.off {
				x += l.es
			} else {
				x += l.gapX
			}
			if e == l.off+l.span {
				x += l.ee
			} else {
				x += l.gapX
			}
		}
		*out = append(*out, sizeItem{s: s, e: e, autoMin: it.autoMin[a], minC: it.minC[a] + x, minContent: it.minContent[a] + x, maxContent: it.maxContent[a] + x})
	}
}

// imposeSubs hands the positioned tracks of an axis down to the subgrids
// that share them.
func (g *gridRun) imposeSubs(a int) {
	if g.nest >= maxSubgridNest {
		return
	}
	for _, it := range g.items {
		if it.sub == nil || !it.subAx[a] {
			continue
		}
		it.sub.imposeFrom(a)
		it.sub.imposeSubs(a)
		if a == gCol {
			it.sub.lateSetups()
		}
	}
}

// imposeFrom fills the run's tracks in an axis from the root's positioned
// tracks: each spans the root track less the edge extras, and positions are
// measured from the subgrid's content edge.
func (g *gridRun) imposeFrom(a int) {
	l := g.link[a]
	if l == nil {
		return
	}
	T := l.root.ax[a].tracks
	ax := &g.ax[a]
	// The content edges in the root's coordinates; positions count from the
	// subgrid's own start edge, which is the root's end when it runs against
	// it.
	x0, x1 := 0.0, 0.0
	if l.off < len(T) {
		x0 = T[l.off].pos + l.es
	}
	if k := l.off + l.span - 1; k >= 0 && k < len(T) {
		x1 = T[k].pos + T[k].size - l.ee
	}
	ax.gap = l.gap
	for j := range ax.tracks {
		t := &ax.tracks[j]
		i := j - ax.offset
		if i < 0 || i >= l.span || l.off+i >= len(T) {
			t.base, t.size = 0, 0
			continue
		}
		ri := i
		if l.rev {
			ri = l.span - 1 - i
		}
		rt := &T[l.off+ri]
		start, end := rt.pos, rt.pos+rt.size
		if ri == 0 {
			start += l.es
		} else {
			start += l.gapX
		}
		if ri == l.span-1 {
			end -= l.ee
		} else {
			end -= l.gapX
		}
		size := math.Max(0, end-start)
		pos := start - x0
		if l.rev {
			pos = x1 - end
		}
		t.base, t.size, t.pos, t.collapsed = size, size, pos, rt.collapsed
		if i == l.span-1 {
			// The last line can lie before the start of the last track when
			// the edge extras are larger than it.
			ax.endLine, ax.hasEndLine = pos+(end-start), true
		}
	}
	g.ready[a] = true
}

// subData returns the tracks to impose on an item that is a subgrid, for the
// axes whose tracks are known.
func (g *gridRun) subData(it *gItem) *[2]subAxis {
	if it.sub == nil {
		return nil
	}
	var d [2]subAxis
	any := false
	for a := 0; a < 2; a++ {
		if !it.subAx[a] || !it.sub.ready[a] {
			continue
		}
		ax := &it.sub.ax[a]
		sizes := make([]float64, 0, len(ax.tracks))
		pos := make([]float64, 0, len(ax.tracks))
		for j := range ax.tracks {
			if j < ax.offset {
				continue
			}
			sizes = append(sizes, ax.tracks[j].size)
			pos = append(pos, ax.tracks[j].pos)
		}
		d[a] = subAxis{on: true, sizes: sizes, pos: pos, gap: ax.gap, endLine: ax.endLine, hasEndLine: ax.hasEndLine}
		any = true
	}
	if !any {
		return nil
	}
	return &d
}

// subSig hashes the tracks imposed on a box, for the layout cache key.
func (c *layoutCtx) subSig(b *Box) uint64 {
	d := c.sub[b]
	if d == nil {
		return 0
	}
	h := uint64(14695981039346656037)
	mix := func(v float64) {
		h ^= math.Float64bits(v)
		h *= 1099511628211
	}
	for a := range d {
		if !d[a].on {
			mix(-1)
			continue
		}
		mix(d[a].gap)
		for i := range d[a].sizes {
			mix(d[a].sizes[i])
			mix(d[a].pos[i])
		}
	}
	return h | 1
}
