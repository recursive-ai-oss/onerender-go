package onerender

import (
	"math"
	"sort"
)

// Breaks inside an absolutely positioned box that columns cut.
//
// A strip places an absolutely positioned box in the column space of the
// columns its containing block breaks across and cuts it by the column
// edges. The box is a fragmentation context of its own, though: its content
// breaks where its own break rules say, which can leave room unused at the
// end of a column (a child that avoids breaking inside moves whole to the
// next one) and so makes the box taller than the unbroken content (CSS
// Fragmentation 3 section 5.1; CSS Positioning 3 section 5.1). growBrokenAbs
// lays that room into the box before the strip is cut, so the cut by column
// edges falls where the box's own breaks do.

// growBrokenAbs returns root with every absolutely positioned box that
// crosses a column edge and breaks with room left over made as tall as its
// own breaks need. It returns root itself when no box changes.
func (c *layoutCtx) growBrokenAbs(root *Fragment, cuts []Cut, size func(int) float64) *Fragment {
	if len(cuts) < 2 {
		return root
	}
	cs := newColSpace(cuts, size)
	if !cs.hasAbs(root, c.lim.MaxBoxDepth) {
		return root
	}
	return growAbsIn(root, 0, cs, size, 0, c.lim.MaxBoxDepth)
}

// growAbsIn walks the in-flow boxes under f, which starts at strip offset
// top, for absolutely positioned children to grow.
func growAbsIn(f *Fragment, top float64, cs *colSpace, size func(int) float64, depth, maxDepth int) *Fragment {
	if depth >= maxDepth {
		return f
	}
	var kids []*Fragment
	for i, ch := range f.Children {
		if ch.Kind != FragBox || ch.Box == nil {
			continue
		}
		nc := ch
		if absLike(ch.Box.Style) {
			nc = growAbsBox(ch, f.H, top, cs, size, maxDepth-depth)
		} else if cs.hasAbs(ch, maxDepth-depth-1) {
			nc = growAbsIn(ch, top+ch.Y, cs, size, depth+1, maxDepth)
		}
		if nc != ch {
			if kids == nil {
				kids = append([]*Fragment(nil), f.Children...)
			}
			kids[i] = nc
		}
	}
	if kids == nil {
		return f
	}
	p := shallowCopy(f)
	p.Children = kids
	return p
}

// shallowCopy makes a copy of f that may be given other children.
func shallowCopy(f *Fragment) *Fragment {
	p := new(Fragment)
	*p = *f
	f.shared = true
	p.kids, p.ownKids, p.pooled, p.ovfOK = nil, false, false, false
	if p.cold != nil {
		p.cdw().reachOK = false
	}
	return p
}

// growAbsBox grows the absolutely positioned box a, a child of a box that
// is parentH tall and starts at strip offset top.
func growAbsBox(a *Fragment, parentH, top float64, cs *colSpace, size func(int) float64, maxDepth int) *Fragment {
	if a.H <= 0 {
		return a
	}
	at, end := absSpan(a, parentH, top, cs, false)
	n := len(cs.cuts)
	if at < -fragEps || at >= cs.base[n]-fragEps {
		return a
	}
	j := sort.Search(n, func(i int) bool { return cs.base[i+1] > at+fragEps })
	if j >= n || end <= cs.base[j+1]+fragEps {
		return a
	}
	fr := CollectBreaks(a, FragmentColumns, maxDepth)
	if len(fr.points) == 0 {
		return a
	}
	first := cs.base[j+1] - at
	room := func(k int) float64 {
		if k == 0 {
			return first
		}
		return size(j + k)
	}
	acuts := fr.Slice(room, maxColumns)
	if len(acuts) < 2 {
		return a
	}
	// gap[k] is how far the content of piece k moves down from where the box
	// laid it out: the column it starts in begins gap[k] below where the
	// unbroken content would have it.
	gap := make([]float64, len(acuts))
	pos, any := 0.0, false
	for k := range acuts {
		gap[k] = pos - acuts[k].Start
		if gap[k] > fragEps {
			any = true
		}
		pos += math.Max(room(k), 1)
	}
	if !any {
		return a
	}
	shift := func(y, eps float64) float64 {
		k := sort.Search(len(acuts), func(i int) bool { return acuts[i].Start > y+eps }) - 1
		if k < 0 {
			k = 0
		}
		return gap[k]
	}
	return growFragment(a, 0, 0, true, shift, maxDepth, 0)
}

// growFragment returns f with the gaps of shift laid into it: y0 is the offset
// of its top in the unbroken box, newTop where that lands. Boxes that a gap
// falls inside grow by it, what lies below a gap moves down, and lines and
// other boxes outside the flow move as a whole.
func growFragment(f *Fragment, y0, newTop float64, root bool, shift func(y, eps float64) float64, maxDepth, depth int) *Fragment {
	p := shallowCopy(f)
	oldH := f.H
	p.H = y0 + f.H + shift(y0+f.H, -fragEps) - newTop
	if f.H <= 0 {
		p.H = f.H
	}
	if p.H < 0 {
		p.H = 0
	}
	p.contH = math.Max(0, f.contH+p.H-oldH)
	if depth >= maxDepth {
		return p
	}
	p.Children = make([]*Fragment, len(f.Children))
	for i, ch := range f.Children {
		ytop := y0 + ch.Y
		nt := ytop + shift(ytop, fragEps)
		var nc *Fragment
		switch {
		case ch.Kind == FragBox && ch.Box != nil && !absLike(ch.Box.Style):
			nc = growFragment(ch, ytop, nt, false, shift, maxDepth, depth+1)
		default:
			nc = ch
			if d := nt - newTop - ch.Y; math.Abs(d) > fragEps {
				nc = shallowCopy(ch)
			}
		}
		if nc != ch {
			nc.Y = nt - newTop
			nc.parent = p
		}
		p.Children[i] = nc
	}
	return p
}

// balanceAround gives the column height for a balanced strip with
// absolutely positioned boxes. The columns balance for the in-flow content
// first; when a box then starts past the last column, where no column exists
// for it, the columns grow by the room it lacks and balance again until the
// box fits (CSS Multi-column 1 section 5.1: positioned boxes are fragmented
// with the columns; browsers lengthen balanced columns by the shortage
// rather than let such a box make a column of its own). Other strips keep
// the height h, found with the boxes counted as content. The search is
// bounded by the whole in-flow content in one column and by limit.
func (c *layoutCtx) balanceAround(fr *Fragmenter, root *Fragment, n int, h, limit float64) float64 {
	if n < 2 || h <= 0 || !new(colSpace).hasAbs(root, c.lim.MaxBoxDepth) {
		return h
	}
	flow := flowReachAbs(root, c.lim.MaxBoxDepth, false)
	if flow <= 0 || flow >= fr.length-fragEps {
		return h
	}
	saved := fr.length
	fr.length = flow
	defer func() { fr.length = saved }()
	h0 := fr.Balance(n, limit)
	if h0 <= 0 {
		return h
	}
	probe := func(hh float64) (reach, start float64, ok bool) {
		cuts := fr.sliceFrom(0, func(int) float64 { return hh }, n+1)
		if len(cuts) > n {
			return 0, 0, false
		}
		reach, start = absExtent(root, newColSpace(cuts, func(int) float64 { return hh }), c.lim.MaxBoxDepth)
		return reach, start, true
	}
	reach, start, ok := probe(h0)
	if !ok || start < float64(n)*h0-fragEps {
		return h
	}
	for range 32 {
		if reach <= float64(n)*h0+fragEps {
			return h0
		}
		next := math.Min(h0+reach-float64(n)*h0, math.Min(flow, limit))
		if next <= h0+fragEps {
			break
		}
		h0 = next
		if reach, _, ok = probe(h0); !ok {
			break
		}
	}
	return h
}
