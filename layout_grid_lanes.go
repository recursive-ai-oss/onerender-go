package onerender

import (
	"math"
	"sort"
)

// Grid lanes layout (CSS Grid 3). A grid lanes container is a grid container
// whose tracks lie along one axis, the grid axis; items stack one after the
// other in the other, the stacking axis. The run reuses the grid track
// sizing for the grid axis and replaces item placement.

// lanesRun is the state of a grid lanes container being laid out.
type lanesRun struct {
	a, s  int // the grid axis and the stacking axis (gCol or gRow)
	trev  bool
	frev  bool
	dense bool
	// availW is the width items are laid out against when the grid axis is
	// the block axis: the content width, or what a min-content or
	// max-content measurement of the container uses instead.
	availW float64
	// auto counts the items without a definite grid axis position.
	auto int
}

// lanesFor returns the lanes state for a container, or nil when it is an
// ordinary grid.
func lanesFor(st *Style) *lanesRun {
	gs := &st.Grid
	if !gs.Lanes {
		return nil
	}
	l := &lanesRun{a: gCol, s: gRow, trev: gs.TrackReverse, frev: gs.FillReverse, dense: gs.LanesDense}
	switch gs.LanesAxis {
	case 1:
		l.a, l.s = gRow, gCol
	case 2:
	default:
		// With no explicit orientation, rows make the lanes when only the
		// row template is given (CSS Grid 3 section 2.3).
		if len(gs.Columns.Parts) == 0 && !gs.Columns.Subgrid && (len(gs.Rows.Parts) > 0 || gs.Rows.Subgrid) {
			l.a, l.s = gRow, gCol
		}
	}
	return l
}

// setupLanes expands the template of the grid axis, resolves the explicit
// placement of the items in it and builds the tracks. Items without a
// definite position keep def false; the stacking pass places them.
func (g *gridRun) setupLanes(cols, rows availInfo) {
	L := g.lanes
	gs := &g.st.Grid
	a := L.a
	g.ax[gCol].gapL, g.ax[gRow].gapL = gs.ColumnGap, gs.RowGap
	ax := &g.ax[a]
	av := cols
	if a == gCol {
		ax.auto = gs.AutoColumns
		ax.expandTemplate(&gs.Columns, gs.Areas.Cols, av)
	} else {
		av = rows
		ax.auto = gs.AutoRows
		ax.expandTemplate(&gs.Rows, gs.Areas.Rows, av)
	}
	for _, ar := range gs.Areas.Areas {
		if a == gCol {
			addAreaName(ax, ar.Name, ar.Col0+1, ar.Col1+1)
		} else {
			addAreaName(ax, ar.Name, ar.Row0+1, ar.Row1+1)
		}
	}
	items := g.items
	minLine := 1
	for _, it := range items {
		s, e := it.st.Grid.ColStart, it.st.Grid.ColEnd
		if a == gRow {
			s, e = it.st.Grid.RowStart, it.st.Grid.RowEnd
		}
		l, sp, d := ax.resolvePlacement(s, e)
		if sp < 1 {
			sp = 1
		}
		if sp > maxGridTracks {
			sp = maxGridTracks
		}
		it.pos[a], it.span[a], it.def[a] = l, sp, d
		it.pos[L.s], it.span[L.s], it.def[L.s] = 0, 1, true
		if d && l < minLine {
			minLine = l
		}
	}
	if minLine < 1-maxGridTracks {
		minLine = 1 - maxGridTracks
	}
	ax.offset = 1 - minLine
	n := ax.offset + ax.explicit
	L.auto = 0
	for _, it := range items {
		if it.def[a] {
			it.pos[a] = max(it.pos[a]-minLine, 0)
			n = max(n, it.pos[a]+it.span[a])
		} else {
			it.pos[a] = 0
			L.auto++
			n = max(n, it.span[a])
		}
	}
	n = min(n, maxGridTracks)
	ax.tracks = make([]gTrack, n)
	for _, it := range items {
		if it.span[a] > n {
			it.span[a] = n
		}
		if it.def[a] && it.pos[a]+it.span[a] > n {
			it.pos[a] = n - it.span[a]
		}
	}
	fit := ax.autoFit
	ax.autoFit = false
	g.buildTracks(nil)
	ax.autoFit = fit
	if fit && ax.autoLen > 0 {
		// An auto-fit track counts as occupied when an explicit item lies in
		// it, or when it is among the first unoccupied tracks as many as the
		// spans of the auto-placed items add up to (CSS Grid 3 section 3.3.1).
		used := make([]bool, n)
		sum := 0
		for _, it := range items {
			if it.def[a] {
				for t := it.pos[a]; t < it.pos[a]+it.span[a]; t++ {
					used[t] = true
				}
			} else {
				sum += it.span[a]
			}
		}
		for t := 0; t < n && sum > 0; t++ {
			if !used[t] {
				used[t] = true
				sum--
			}
		}
		for i := 0; i < ax.autoLen; i++ {
			t := ax.offset + ax.autoStart + i
			if t < n && !used[t] {
				ax.tracks[t].collapsed = true
				ax.tracks[t].min = GridBreadth{Kind: GridLength, Len: PxLength(0)}
				ax.tracks[t].max = ax.tracks[t].min
			}
		}
	}
}

// sizeItems returns the items that size the grid axis: explicitly placed
// items count for the tracks they lie in, and an item without a position
// counts for every position it could take (CSS Grid 3 section 3.4). Items
// of the same span are folded into one that carries their largest
// contributions (section 3.4.2).
func (g *gridRun) lanesSizeItems() []sizeItem {
	L := g.lanes
	a := L.a
	n := len(g.ax[a].tracks)
	out := make([]sizeItem, 0, len(g.items))
	type grp struct {
		span int
		it   sizeItem
	}
	var groups []grp
	idx := map[int]int{}
	for _, it := range g.items {
		si := sizeItem{autoMin: it.autoMin[a], minC: it.minC[a], minContent: it.minContent[a], maxContent: it.maxContent[a]}
		if it.def[a] {
			si.s, si.e = it.pos[a], it.pos[a]+it.span[a]
			out = append(out, si)
			continue
		}
		k, ok := idx[it.span[a]]
		if !ok {
			idx[it.span[a]] = len(groups)
			groups = append(groups, grp{span: it.span[a], it: si})
			continue
		}
		o := &groups[k].it
		o.minC = math.Max(o.minC, si.minC)
		o.minContent = math.Max(o.minContent, si.minContent)
		o.maxContent = math.Max(o.maxContent, si.maxContent)
		o.autoMin = o.autoMin || si.autoMin
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].span < groups[j].span })
	// Bound the copies so a hostile track count cannot make this quadratic.
	budget := 200000
	for _, gr := range groups {
		for s := 0; s+gr.span <= n && budget > 0; s++ {
			si := gr.it
			si.s, si.e = s, s+gr.span
			out = append(out, si)
			budget--
		}
	}
	return out
}

// lanesTolerance resolves flow-tolerance against the grid axis size.
func (g *gridRun) lanesTolerance(basis float64, def bool) (tol float64, inf bool) {
	gs := &g.st.Grid
	if gs.FlowInfinite {
		return 0, true
	}
	if gs.FlowTolerance.Kind == LengthAuto {
		return g.st.FontSize, false
	}
	v, ok := lengthPx(gs.FlowTolerance, basis, def)
	if !ok {
		return 0, false
	}
	return math.Max(v, 0), false
}

// laneStack is the outcome of the stacking pass.
type laneStack struct {
	extent float64
}

// stack places the items along the stacking axis (CSS Grid 3 section 4.4)
// and fills in the fragments' positions. w is the content width; h and hDef
// the content height when definite. It returns the stacking range.
func (g *gridRun) lanesStack(w float64, hDef bool, h float64) float64 {
	L := g.lanes
	a, s := L.a, L.s
	ax := &g.ax[a]
	n := len(ax.tracks)
	gapS := 0.0
	if s == gRow {
		gapS = gridGapPx(g.ax[gRow].gapL, h, hDef)
	} else {
		gapS = gridGapPx(g.ax[gCol].gapL, w, true)
	}
	basis, bdef := w, true
	if a == gRow {
		basis, bdef = h, hDef
	}
	tol, inf := g.lanesTolerance(basis, bdef)
	rp := make([]float64, n)
	has := make([]bool, n)
	type placed struct {
		it         *gItem
		pos, outer float64
		x, y       float64 // grid axis offset of the border box
	}
	var done []placed
	cursor := 0
	work := 0
	win := make([]float64, 0)
	var dq []int
	for _, it := range g.items {
		span := min(it.span[a], max(n, 1))
		start := it.pos[a]
		if !it.def[a] {
			// Find the line that puts the item as high as possible, with
			// those within the tie threshold counted as equal.
			cnt := n - span + 1
			if cnt < 1 {
				cnt = 1
			}
			work += n
			if work > 60_000_000 || n == 0 {
				start = min(cursor, max(n-span, 0))
			} else {
				win = win[:0]
				dq = dq[:0]
				for i := 0; i < n; i++ {
					for len(dq) > 0 && rp[dq[len(dq)-1]] <= rp[i] {
						dq = dq[:len(dq)-1]
					}
					dq = append(dq, i)
					if dq[0] <= i-span {
						dq = dq[1:]
					}
					if i >= span-1 {
						win = append(win, rp[dq[0]])
					}
				}
				best := math.Inf(1)
				for l := 0; l < cnt && l < len(win); l++ {
					if g.laneBlocked(l, span) {
						continue
					}
					best = math.Min(best, win[l])
				}
				first, firstAfter := -1, -1
				for l := 0; l < cnt && l < len(win); l++ {
					if g.laneBlocked(l, span) {
						continue
					}
					if inf || win[l] <= best+tol+1e-6 {
						if first < 0 {
							first = l
						}
						if l >= cursor && firstAfter < 0 {
							firstAfter = l
						}
					}
				}
				switch {
				case firstAfter >= 0:
					start = firstAfter
				case first >= 0:
					start = first
				default:
					start = 0
				}
			}
			it.pos[a] = start
			cursor = start + span
		}
		it.span[a] = span
		pos0 := 0.0
		for t := start; t < start+span && t < n; t++ {
			pos0 = math.Max(pos0, rp[t])
		}
		// Lay the item out in its area and measure it along the stacking
		// axis.
		var outer float64
		pd := placed{it: it, pos: pos0}
		if a == gCol {
			aw := g.areaSize(it, gCol)
			out := g.layoutItem(it, aw, h, hDef, false)
			f := out.frag
			e0 := resolveEdges(it.st, aw)
			outer = f.H + e0.mt + e0.mb
			it.frag = f
			g.lanesPlaceGridX(it, f, out, e0, aw)
			pd.y = e0.mt
		} else {
			ah := g.areaSize(it, gRow)
			out := g.layoutItem(it, L.availW, ah, true, true)
			f := out.frag
			e0 := resolveEdges(it.st, L.availW)
			outer = f.W + e0.ml + e0.mr
			it.frag = f
			g.lanesPlaceGridY(it, f, e0, ah)
			pd.x = e0.ml
		}
		pd.outer = outer
		done = append(done, pd)
		np := pos0 + math.Max(outer, 0) + gapS
		for t := start; t < start+span && t < n; t++ {
			rp[t] = np
			has[t] = true
		}
	}
	extent := 0.0
	for t := 0; t < n; t++ {
		if has[t] {
			extent = math.Max(extent, rp[t]-gapS)
		}
	}
	// Position along the stacking axis once the range is known.
	size := extent
	if s == gRow && hDef {
		size = h
	} else if s == gCol {
		size = w
	}
	shift := g.lanesContentShift(size - extent)
	for _, p := range done {
		f := p.it.frag
		off := p.pos
		if L.frev {
			off = extent - p.pos - p.outer
		}
		off += shift
		if s == gRow {
			f.absY = off + p.y
		} else if g.rtl {
			f.absX = w - off - p.outer + p.x
		} else {
			f.absX = off + p.x
		}
	}
	return extent
}

// laneBlocked reports whether a collapsed track lies in the span: items
// without a position do not go into those.
func (g *gridRun) laneBlocked(start, span int) bool {
	tr := g.ax[g.lanes.a].tracks
	for t := start; t < start+span && t < len(tr); t++ {
		if tr[t].collapsed {
			return true
		}
	}
	return false
}

// lanesContentShift is the offset of the stacking range inside the free
// space of the container: align-content (or justify-content) places it as a
// whole (CSS Grid 3 section 6.3).
func (g *gridRun) lanesContentShift(free float64) float64 {
	al := g.st.Grid.AlignContent
	if g.lanes.s == gCol {
		al = g.st.Grid.JustifyContent
	}
	end := false
	switch al.Kind {
	case AlignEnd:
		end = true
	case AlignCenter:
		if al.Safe && free < 0 {
			return 0
		}
		return free / 2
	case AlignLeft:
		end = g.lanes.s == gCol && g.rtl
	case AlignRight:
		end = !(g.lanes.s == gCol && g.rtl)
	}
	if end {
		if al.Safe && free < 0 {
			return 0
		}
		return free
	}
	return 0
}

// lanesPlaceGridX gives a column-lane item its x: its area in the grid axis
// and its justify-self alignment inside it.
func (g *gridRun) lanesPlaceGridX(it *gItem, f *Fragment, out blockOut, e0 edgeSet, aw float64) {
	cols := g.ax[gCol].tracks
	cs, ce := it.pos[gCol], it.pos[gCol]+it.span[gCol]-1
	lx := unit64(cols[cs].pos)
	lw := unit64(cols[ce].pos+cols[ce].size) - lx
	x := lx
	if g.rtl {
		x = g.colW - (lx + lw)
	}
	alX := g.itemAlign(it, gCol)
	var px float64
	if (e0.mlAuto || e0.mrAuto) && aw-f.W-math.Max(e0.ml, 0)-math.Max(e0.mr, 0) >= 0 {
		px = x + out.x
	} else if e0.mlAuto || e0.mrAuto {
		px = x + alignShift(Alignment{Kind: AlignStart}, aw-f.W, g.rtl, false, true)
	} else {
		free := aw - f.W - e0.ml - e0.mr
		px = x + e0.ml + alignShift(alX, free, g.rtl, it.st.Direction == DirectionRTL, true)
	}
	f.absX = px
}

// lanesPlaceGridY gives a row-lane item its y inside the area of its rows.
func (g *gridRun) lanesPlaceGridY(it *gItem, f *Fragment, e0 edgeSet, ah float64) {
	rows := g.ax[gRow].tracks
	rs := it.pos[gRow]
	y := rows[rs].pos
	alY := g.itemAlign(it, gRow)
	free := ah - f.H - e0.mt - e0.mb
	var py float64
	switch {
	case e0.mtAuto && e0.mbAuto:
		py = y + math.Max(free, 0)/2
	case e0.mtAuto:
		py = y + math.Max(free, 0)
	case e0.mbAuto:
		py = y + e0.mt
	default:
		py = y + e0.mt + alignShift(alY, free, false, false, false)
	}
	f.absY = py
}

// lanesReverseTracks mirrors the positions of the tracks of the grid axis
// inside the container (grid-lanes-direction: track-reverse).
func (g *gridRun) lanesReverseTracks(inner float64) {
	if !g.lanes.trev {
		return
	}
	for i := range g.ax[g.lanes.a].tracks {
		t := &g.ax[g.lanes.a].tracks[i]
		t.pos = inner - t.pos - t.size
	}
}

// layoutLanes lays out the items of a grid lanes container.
func (c *layoutCtx) layoutLanes(g *gridRun, in gridIn) gridOut {
	L := g.lanes
	g.setup(availFor(true, in.contentW, 0, math.Inf(1)), availFor(in.hDef, in.h, in.minH, in.maxH))
	L.availW = in.contentW
	var height float64
	if L.a == gCol {
		g.sizeColumns(in.contentW, true, sizeDefinite)
		g.positionAxis(gCol, in.contentW, true)
		g.lanesReverseTracks(in.contentW)
		ext := g.lanesStack(in.contentW, in.hDef, in.h)
		height = clampSize(ext, in.minH, in.maxH)
		if in.hDef {
			height = in.h
		}
	} else {
		height = g.sizeRows(in)
		g.positionAxis(gRow, height, true)
		g.lanesReverseTracks(height)
		g.lanesStack(in.contentW, true, height)
	}
	var out gridOut
	for _, it := range g.items {
		out.kids = append(out.kids, it.frag)
	}
	out.height = height
	g.lanesBaselines(&out)
	g.collectAbs(&out)
	g.recordTracks(g.b)
	return out
}

// lanesBaselines sets the baselines of the container: the first baseline set
// comes from the highest baseline among the items placed first in each
// track, the last from the lowest among those placed last (CSS Grid 3
// section 6.5). With the grid axis along the block axis only the first (last)
// row that has items counts.
func (g *gridRun) lanesBaselines(out *gridOut) {
	a := g.lanes.a
	n := len(g.ax[a].tracks)
	first := make([]*gItem, n)
	last := make([]*gItem, n)
	for _, it := range g.items {
		if it.frag == nil {
			continue
		}
		for t := it.pos[a]; t < it.pos[a]+it.span[a] && t < n; t++ {
			if first[t] == nil {
				first[t] = it
			}
			last[t] = it
		}
	}
	fb := func(it *gItem) float64 {
		if it.frag.hasBase {
			return it.frag.absY + it.frag.baseline
		}
		return it.frag.absY + it.frag.H
	}
	lb := func(it *gItem) float64 {
		if it.frag.hasBase {
			return it.frag.absY + it.frag.lastBase
		}
		return it.frag.absY + it.frag.H
	}
	have := false
	var f, l float64
	for t := 0; t < n; t++ {
		if first[t] == nil {
			continue
		}
		if have && a == gRow {
			break
		}
		if !have || fb(first[t]) < f {
			f = fb(first[t])
		}
		have = true
	}
	if !have {
		return
	}
	lastSeen := false
	for t := n - 1; t >= 0; t-- {
		if last[t] == nil {
			continue
		}
		if lastSeen && a == gRow {
			break
		}
		if !lastSeen || lb(last[t]) > l {
			l = lb(last[t])
		}
		lastSeen = true
	}
	out.hasBase, out.first, out.last = true, f, l
}

// lanesInlineExtent measures a container whose grid axis is the block axis
// under a min-content or max-content constraint: the stacking range of its
// lanes when every item is as narrow or as wide as its content allows
// (CSS Grid 3 section 5).
func (g *gridRun) lanesInlineExtent(mode int) float64 {
	L := g.lanes
	if mode == sizeMinContent {
		L.availW = 0
	} else {
		L.availW = 1e7
	}
	in := gridIn{contentW: L.availW, minH: 0, maxH: math.Inf(1)}
	h := g.sizeRows(in)
	g.positionAxis(gRow, h, true)
	g.colW = L.availW
	ext := g.lanesStack(L.availW, true, h)
	return ext
}
