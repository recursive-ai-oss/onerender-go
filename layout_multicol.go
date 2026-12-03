package onerender

import "math"

// Multi-column layout (CSS Multi-column 1). The container's content is laid
// out as a strip at the column width, then cut into columns by the
// fragmentation engine.

// maxColumns bounds the columns of one row.
const maxColumns = 10000

// multicolApplies reports whether a box lays its content out in columns.
func multicolApplies(b *Box) bool {
	if b.Kind != BoxBlock || !b.Style.isMulticol() {
		return false
	}
	switch b.Style.Display {
	case DisplayFlex, DisplayInlineFlex, DisplayGrid, DisplayInlineGrid, DisplayTable, DisplayInlineTable:
		return false
	}
	return true
}

// colGeom is the used column count, width and spacing of a container.
type colGeom struct {
	n      int
	w      float64 // column width
	gap    float64
	stride float64 // distance between column starts, before snapping
}

// floor64 and round64 snap to 1/64 px, the unit browsers lay out in.
func floor64(v float64) float64 { return math.Floor(v*64) / 64 }
func round64(v float64) float64 { return math.Round(v*64) / 64 }

// multicolGeometry resolves the used values of column-count, column-width and
// column-gap against a container content width W (CSS Multi-column 1
// section 3.4).
func multicolGeometry(st *Style, W float64) colGeom {
	gap := st.FontSize
	if st.ColumnGap.Kind != LengthAuto {
		gap = math.Max(0, st.ColumnGap.Resolve(W))
	}
	n := 1
	switch {
	case st.ColumnCount > 0 && !st.ColumnWidthSet:
		n = st.ColumnCount
	case st.ColumnWidthSet:
		w := st.ColumnWidth
		n = 1
		if w+gap > 0 {
			n = int(math.Max(1, math.Floor((W+gap)/(w+gap)+1e-9)))
		}
		if st.ColumnCount > 0 && st.ColumnCount < n {
			n = st.ColumnCount
		}
	}
	if n > maxColumns {
		n = maxColumns
	}
	w := math.Max(0, (W-float64(n-1)*gap)/float64(n))
	g := colGeom{n: n, gap: gap, stride: w + gap}
	g.w = floor64(w)
	return g
}

// mcResult is what the container's content came to.
type mcResult struct {
	kids   []*Fragment
	height float64
	any    bool
}

// layoutMulticol lays out the children of a multi-column container b whose
// content box is contentW wide. Fragments are placed in the content box's
// own coordinates (absX, absY). avail is the block size the container may
// fill (+Inf when unconstrained); definite says the height is specified, so
// the last row fills exactly that.
func (c *layoutCtx) layoutMulticol(b *Box, boxFrag *Fragment, e *edgeSet, contentW, avail float64, definite bool, dir Direction) mcResult {
	st := b.Style
	g := multicolGeometry(st, contentW)
	var res mcResult
	// Split the children into rows separated by spanners (CSS Multi-column 1
	// section 6.1: a block-level in-flow child with column-span: all).
	type row struct {
		kids    []*Box
		spanner *Box
	}
	var rows []row
	cur := row{}
	for _, ch := range b.Children {
		if ch.Style.Display == DisplayNone {
			continue
		}
		if ch.Style.ColumnSpanAll && !ch.OutOfFlow && !ch.Atomic && (ch.Kind == BoxBlock || ch.Kind == BoxReplaced && ch.Style.IsBlockLevel()) {
			rows = append(rows, cur, row{spanner: ch})
			cur = row{}
			continue
		}
		cur.kids = append(cur.kids, ch)
	}
	rows = append(rows, cur)
	lastStrip := -1
	for i, r := range rows {
		if r.spanner == nil && len(r.kids) > 0 {
			lastStrip = i
		}
	}

	y := 0.0
	segStyle := anonStyle(st, DisplayBlock)
	for i, r := range rows {
		if r.spanner != nil {
			out := c.layoutBlock(r.spanner, flowIn{bfc: &bfcState{}, cbX: 0, cbW: contentW, cbH: 0, y: y, dir: dir})
			out.frag.absX, out.frag.absY = out.x, out.topY
			res.kids = append(res.kids, out.frag)
			res.any = true
			y = out.botY + out.endStrut.sum()
			continue
		}
		if len(r.kids) == 0 {
			continue
		}
		seg := &Box{Kind: BoxBlock, Anonymous: true, Style: segStyle, Children: r.kids, built: true}
		before := c.pendLens()
		out := c.layoutBlock(seg, flowIn{bfc: &bfcState{}, cbX: 0, cbW: g.w, cbH: 0, hasFixedW: true, fixedW: g.w, dir: dir, forceNewBFC: true})
		root := out.frag
		if len(root.Children) == 0 || root.H <= 0 && !hasAbsEntries(c, before) {
			continue
		}
		fr := CollectBreaks(root, FragmentColumns, c.lim.MaxBoxDepth)
		// The margin below the last child sits at the end of the last column,
		// where a margin next to a fragmentainer edge is truncated (CSS
		// Fragmentation 3 section 5.2; observed in browsers), so it does not
		// count toward the height the columns balance to.
		bottom := 0.0
		for _, ch := range root.Children {
			v := ch.Y + ch.H
			if ch.Box != nil && ch.Box.Style.Float != FloatNone {
				// A float's margin is not a margin of the flow and keeps
				// its room at the column end.
				v += resolveEdges(ch.Box.Style, g.w).mb
			}
			bottom = math.Max(bottom, v)
		}
		if trail := root.H - bottom; trail > 0 && bottom > 0 && trail < fr.length {
			fr.length -= trail
			fr.trail = trail
		}
		final := i == lastStrip
		limit := math.Inf(1)
		if final {
			limit = math.Max(avail-y, 0)
		}
		var h float64
		if final && st.ColumnFill == ColumnFillAuto {
			if definite {
				h = limit
			} else {
				cuts := fr.Slice(func(int) float64 { return math.Inf(1) }, 1<<20)
				for _, ct := range cuts {
					h = math.Max(h, ct.End-ct.Start)
				}
				h = math.Min(h, limit)
			}
		} else {
			h = fr.Balance(g.n, limit)
		}
		if h < 1 {
			h = math.Min(math.Max(root.H, 0), limit)
		}
		cuts := fr.Slice(func(int) float64 { return h }, maxColumns)
		pieces := ApplyCuts(root, cuts, func(int) float64 { return h }, c.lim.MaxBoxDepth)
		c.retargetPending(before, root, boxFrag, cuts, g, e, contentW, y, dir)
		for k := range cuts {
			col := &Fragment{Kind: FragColumn, Box: b, Node: NoNode, W: g.w, H: h}
			col.Children = pieces[k]
			for _, ch := range col.Children {
				ch.parent = col
			}
			off := round64(float64(k) * g.stride)
			if dir == DirectionRTL {
				col.absX = contentW - g.w - off
			} else {
				col.absX = off
			}
			col.absY = y
			col.contW, col.contH = g.w, h
			res.kids = append(res.kids, col)
		}
		res.any = true
		y += h
	}
	res.height = y
	return res
}

// pendLens records how many absolutely positioned boxes wait in each open
// containing block's list.
func (c *layoutCtx) pendLens() []int {
	l := make([]int, len(c.pend))
	for i := range c.pend {
		l[i] = len(c.pend[i])
	}
	return l
}

func hasAbsEntries(c *layoutCtx, before []int) bool {
	for i := range c.pend {
		if i < len(before) && len(c.pend[i]) > before[i] {
			return true
		}
	}
	return false
}

// retargetPending moves the absolutely positioned boxes the strip left
// waiting for a containing block outside the container onto the container:
// their static position becomes the place in the column their strip offset
// falls in.
func (c *layoutCtx) retargetPending(before []int, root, holder *Fragment, cuts []Cut, g colGeom, e *edgeSet, contentW, rowY float64, dir Direction) {
	for li := range c.pend {
		if li >= len(before) {
			continue
		}
		list := c.pend[li]
		for k := before[li]; k < len(list); k++ {
			pd := &list[k]
			hx, hy := fragOffsetWithin(pd.holder, root)
			sx, sy := hx+pd.relX, hy+pd.relY
			ci := 0
			for j := range cuts {
				if sy >= cuts[j].Start-fragEps {
					ci = j
				}
			}
			off := round64(float64(ci) * g.stride)
			colX := off
			if dir == DirectionRTL {
				colX = contentW - g.w - off
			}
			pd.relX = colX + sx + e.bl + e.pl
			pd.relY = rowY + (sy - cuts[ci].Start) + e.bt + e.pt
			pd.holder = holder
		}
	}
}
