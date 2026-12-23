package onerender

import (
	"math"
	"sort"

	"recursiveai.org/go/onehtml"
)

// Column scroll markers (CSS Multicol 2 section 4.8, ::column::scroll-marker):
// a multi-column scroll container that has a scroll marker group gets one
// marker for each column fragment, overflow columns included, after the
// markers of the elements inside it. A marker scrolls its column to the start
// of the scrollport, and the marker of the current column matches
// :target-current.
//
// Only layout knows how many columns there are, so the page is laid out with
// the count it measured last (none the first time) and laid out again when
// the count differs, as the container queries settle. The markers are
// pseudo-element nodes owned by the container.

// colMarkSet is the column markers of one container.
type colMarkSet struct {
	// nodes are the markers in column order.
	nodes []NodeID
	// normal and current are the one style every column marker shares and
	// the style of the current column's marker (the cascade has a single
	// ::column::scroll-marker style per container, so :target-current is
	// answered by styling it once more with the container counted as the
	// current target).
	normal, current *Style
}

// colActive is the column a marker activation brought to the start, kept only
// while the container stays at the offsets that scroll left it at.
type colActive struct {
	index int
	x, y  float64
}

// scrollMarkerStyle makes the style of a ::scroll-marker from its cascaded
// style; nil when its content is none, which generates no marker.
func (p *Page) scrollMarkerStyle(pcs *onehtml.ComputedStyle) *Style {
	if pcs == nil {
		return nil
	}
	ms := ComputedFrom(pcs, p.opts.DevicePixelRatio)
	parseGridStyle(ms, pcs, nil, onehtml.Node{}, unitCtx{fs: ms.FontSize, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height})
	if c := trimSpace(ms.Content); c == "none" || c == "normal" || c == "" {
		return nil
	}
	if ms.Display == DisplayInline {
		ms.Display = DisplayInlineBlock
	}
	return ms
}

// syncColumnMarkerStyles reads the ::column::scroll-marker style of a
// container that has a scroll marker group; made says it has one.
func (p *Page) syncColumnMarkerStyles(id NodeID, n onehtml.Node, ost *Style, made bool) {
	if !made || ost == nil || !ost.isMulticol() {
		p.dropColumnMarkers(id)
		return
	}
	normal := p.scrollMarkerStyle(p.styles.PseudoStyle(n, "column::scroll-marker"))
	if normal == nil {
		p.dropColumnMarkers(id)
		return
	}
	ctx := p.styleContext()
	l := styleLists(&ctx)
	l.TargetCurrent = append(l.TargetCurrent, n)
	current := normal
	if alt := p.styles.WithContext(ctx, p.styleOpts...); alt != nil {
		if s := p.scrollMarkerStyle(alt.PseudoStyle(n, "column::scroll-marker")); s != nil {
			current = s
		}
	}
	set := p.colMarks[id]
	if set == nil {
		if p.colMarks == nil {
			p.colMarks = map[NodeID]*colMarkSet{}
		}
		set = &colMarkSet{}
		p.colMarks[id] = set
	}
	set.normal, set.current = normal, current
	cur := p.scrollUI.colCur[id]
	for i, m := range set.nodes {
		if i == cur {
			p.tree.SetStyle(m, current)
		} else {
			p.tree.SetStyle(m, normal)
		}
	}
}

// dropColumnMarkers frees the column markers of a container.
func (p *Page) dropColumnMarkers(id NodeID) {
	set := p.colMarks[id]
	if set == nil {
		return
	}
	delete(p.colMarks, id)
	delete(p.scrollUI.colCur, id)
	delete(p.scrollUI.colActive, id)
	for _, m := range set.nodes {
		if p.tree.valid(m) {
			p.tree.detach(m)
			p.tree.Free(m)
		}
	}
}

// columnMarkerOf finds the container and the column of a column marker.
func (p *Page) columnMarkerOf(m NodeID) (cont NodeID, index int, ok bool) {
	t := p.tree
	if !t.valid(m) || t.nodes[m].pseudo != PseudoScrollMarker {
		return NoNode, 0, false
	}
	cont = t.nodes[m].owner
	if t.valid(cont) && t.nodes[cont].cd().psm == m {
		return NoNode, 0, false
	}
	if set := p.colMarks[cont]; set != nil {
		for i, c := range set.nodes {
			if c == m {
				return cont, i, true
			}
		}
	}
	return NoNode, 0, false
}

// columnFragments returns the column fragments of a container, in order.
func (p *Page) columnFragments(cont NodeID) []*Fragment {
	f := p.boxFragment(cont)
	if f == nil {
		return nil
	}
	var cols []*Fragment
	for _, c := range f.Children {
		if c.Kind == FragColumn {
			cols = append(cols, c)
		}
	}
	return cols
}

// settleColumnMarkers makes each container's markers as many as its columns
// and gives the current column's marker the :target-current style. It
// reports whether the page needs another layout pass.
func (p *Page) settleColumnMarkers() bool {
	if len(p.colMarks) == 0 {
		return false
	}
	t := p.tree
	conts := make([]NodeID, 0, len(p.colMarks))
	for c := range p.colMarks {
		conts = append(conts, c)
	}
	sort.Slice(conts, func(i, j int) bool { return conts[i] < conts[j] })
	changed := false
	for _, c := range conts {
		set := p.colMarks[c]
		if !t.valid(c) || t.nodes[c].cd().psg == NoNode || !t.valid(t.nodes[c].cd().psg) {
			continue
		}
		cols := p.columnFragments(c)
		if len(cols) > maxColumnMarkers {
			cols = cols[:maxColumnMarkers]
		}
		for len(set.nodes) < len(cols) {
			id := t.alloc(node{kind: NodeElement, tag: pseudoTags[PseudoScrollMarker], style: set.normal, raw: set.normal, pseudo: PseudoScrollMarker, owner: c})
			set.nodes = append(set.nodes, id)
			t.dirty = true
			changed = true
		}
		if len(set.nodes) > len(cols) {
			// The group's next gather detaches and frees the surplus.
			set.nodes = set.nodes[:len(cols)]
			t.dirty = true
			changed = true
		}
		cur := -1
		if len(cols) > 0 {
			cur = p.currentColumn(c, cols)
		}
		if p.scrollUI.colCur == nil {
			p.scrollUI.colCur = map[NodeID]int{}
		}
		p.scrollUI.colCur[c] = cur
		for i, m := range set.nodes {
			want := set.normal
			if i == cur {
				want = set.current
			}
			if cur := t.nodes[m].style; cur != want && !(cur != nil && styleEqual(cur, want)) {
				t.SetStyle(m, want)
				changed = true
			}
		}
	}
	return changed
}

// maxColumnMarkers bounds the markers one container makes, whatever its
// content does to the column count.
const maxColumnMarkers = 4096

// columnPositions returns, for one axis, the scroll offset that brings the
// start of each column to the start of the scrollport.
func columnPositions(cols []*Fragment, sd *scrollData, horizontal, rtl bool) []float64 {
	out := make([]float64, len(cols))
	for i, c := range cols {
		switch {
		case horizontal && rtl:
			out[i] = c.X + c.W - (sd.cx + sd.cw)
		case horizontal:
			out[i] = c.X - sd.cx
		default:
			out[i] = c.Y - sd.cy
		}
	}
	return out
}

// currentColumn picks the current column of a container: the one marked by
// the last activation while the container stands where that left it, else the
// column whose scroll-into-view position is nearest the scroll position,
// after the positions near either end of the scroll range are spread over the
// margin the end leaves (CSS Overflow 5 section 3.1.5, "redistribute
// unreachable target positions"), so the last column is current at the end.
// The nearest position, not the last one before the scroll position, is what
// Chrome 155 does for columns (observed: the switch from one column to the
// next comes half a column step in).
func (p *Page) currentColumn(cont NodeID, cols []*Fragment) int {
	f := p.boxFragment(cont)
	if f == nil || f.scr == nil || len(cols) == 0 {
		return 0
	}
	sd := f.scr
	ox, oy := p.scrollOf(cont, sd)
	if a, ok := p.scrollUI.colActive[cont]; ok {
		if math.Abs(a.x-ox) > scrollUIEps || math.Abs(a.y-oy) > scrollUIEps {
			delete(p.scrollUI.colActive, cont)
		} else if a.index < len(cols) {
			return a.index
		}
	}
	st := p.tree.nodes[cont].style
	rtl := st != nil && st.Direction == DirectionRTL
	vertical := st != nil && st.WritingMode.Vertical()
	type axis struct {
		horizontal bool
		pos        float64
		port       float64
		lo, rng    float64
	}
	axes := []axis{{false, oy, sd.ch, sd.loY, sd.hiY - sd.loY}, {true, ox, sd.cw, sd.loX, sd.hiX - sd.loX}}
	if vertical {
		axes[0], axes[1] = axes[1], axes[0]
	}
	cand := make([]int, len(cols))
	for i := range cand {
		cand[i] = i
	}
	for _, ax := range axes {
		if ax.rng <= scrollUIEps {
			continue
		}
		all := columnPositions(cols, sd, ax.horizontal, rtl)
		spreadEnds(all, ax.port, ax.lo, ax.rng)
		// Distinct positions of the candidates that stay.
		best := math.Inf(1)
		bestPos := 0.0
		for _, i := range cand {
			if d := math.Abs(all[i] - ax.pos); d < best-scrollUIEps {
				best, bestPos = d, all[i]
			}
		}
		next := cand[:0:0]
		for _, i := range cand {
			if math.Abs(all[i]-bestPos) <= scrollUIEps {
				next = append(next, i)
			}
		}
		cand = next
	}
	return cand[0]
}

// spreadEnds redistributes the target positions that lie within the
// distribute range of either end of the scroll range, over that range, as
// CSS Overflow 5 section 3.1.5 does, so that targets the scroll range cannot
// reach one by one each stay selectable. lo is the lowest scroll offset (below
// zero for a container that scrolls toward smaller offsets) and rng the scroll
// range; the positions are offsets.
func spreadEnds(pos []float64, port, lo, rng float64) {
	if len(pos) == 0 || rng <= 0 {
		return
	}
	d := math.Min(port/8, rng/2)
	var before, after []int
	for i := range pos {
		pos[i] -= lo
		if pos[i] < d {
			before = append(before, i)
		}
		if pos[i] > rng-d {
			after = append(after, i)
		}
	}
	if len(before) > 0 {
		m := math.Inf(1)
		for _, i := range before {
			m = math.Min(m, pos[i])
		}
		if d-m > scrollUIEps {
			for _, i := range before {
				pos[i] = (pos[i] - m) / (d - m) * d
			}
		}
	}
	if len(after) > 0 {
		m := math.Inf(-1)
		for _, i := range after {
			m = math.Max(m, pos[i])
		}
		if m-(rng-d) > scrollUIEps {
			for _, i := range after {
				pos[i] = (pos[i]-(rng-d))/(m-(rng-d))*d + (rng - d)
			}
		}
	}
	for i := range pos {
		pos[i] += lo
	}
}

// columnMarkerActivate scrolls a container to the start of the column a
// marker stands for, and makes that column the current one until the
// container is scrolled any other way (CSS Overflow 5 section 3.1.6).
func (p *Page) columnMarkerActivate(cont NodeID, index int) {
	cols := p.columnFragments(cont)
	f := p.boxFragment(cont)
	if f == nil || f.scr == nil || index >= len(cols) {
		return
	}
	sd := f.scr
	st := p.tree.nodes[cont].style
	rtl := st != nil && st.Direction == DirectionRTL
	x, y := math.NaN(), math.NaN()
	if sd.hiX-sd.loX > scrollUIEps {
		x = columnPositions(cols, sd, true, rtl)[index]
	}
	if sd.hiY-sd.loY > scrollUIEps {
		y = columnPositions(cols, sd, false, rtl)[index]
	}
	p.ScrollTo(cont, x, y)
	if f = p.boxFragment(cont); f != nil && f.scr != nil {
		ox, oy := p.scrollOf(cont, f.scr)
		if p.scrollUI.colActive == nil {
			p.scrollUI.colActive = map[NodeID]colActive{}
		}
		p.scrollUI.colActive[cont] = colActive{index, ox, oy}
	}
	p.scrollUI.dirty = true
	p.Layout()
}
