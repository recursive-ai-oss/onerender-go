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

// maxSpannerScan bounds the boxes one container looks at for spanners nested
// in plain blocks, and maxSpannerDepth how deep it looks.
const (
	maxSpannerScan  = 4096
	maxSpannerDepth = 16
)

// isSpanner reports whether a box is a column spanner: an in-flow block-level
// box with column-span: all (CSS Multi-column 1 section 6.1).
func isSpanner(ch *Box) bool {
	return ch.Style.ColumnSpanAll && !ch.OutOfFlow && !ch.Atomic && (ch.Kind == BoxBlock || ch.Kind == BoxReplaced && ch.Style.IsBlockLevel())
}

// splittable reports whether a column spanner inside the box still belongs to
// the columns: the box is a plain block that does not make a formatting
// context of its own, is not floated and does not itself lay out in columns.
func splittable(b *Box) bool {
	return b.Kind == BoxBlock && b.Style.Display != DisplayNone && b.Style.Float == FloatNone && !isBFCRoot(b, false) && !b.Style.isMulticol()
}

// hasNestedSpanner reports whether a spanner lies inside b through plain
// blocks only, looking at no more than the budget of boxes.
func hasNestedSpanner(b *Box, depth int, budget *int) bool {
	if depth >= maxSpannerDepth || !splittable(b) {
		return false
	}
	for _, ch := range b.Children {
		if *budget--; *budget < 0 {
			return false
		}
		if ch.Style.Display == DisplayNone {
			continue
		}
		if isSpanner(ch) || hasNestedSpanner(ch, depth+1, budget) {
			return true
		}
	}
	return false
}

// splitAroundSpanners cuts a plain block that contains spanners into the
// spanners and the pieces of the block between them. A piece is a box of its
// own for the same element: the first keeps the block's top margin, border and
// padding, the last its bottom ones, as when a box breaks across fragmentainers
// (CSS Fragmentation 3 section 5.1, box-decoration-break: slice).
func (c *layoutCtx) splitAroundSpanners(b *Box, depth int) []*Box {
	var out []*Box
	var run []*Box
	var pieces []int // indexes in out of the pieces of b
	flush := func(force bool) {
		if len(run) == 0 && !force {
			return
		}
		pieces = append(pieces, len(out))
		out = append(out, &Box{Kind: b.Kind, Node: b.Node, Style: b.Style, Parent: b.Parent, Children: run, Anonymous: b.Anonymous, built: true, Continuation: len(pieces) > 1})
		run = nil
	}
	// The block's own start and end edges belong to pieces even when a
	// spanner is its first or last content.
	started := false
	for _, ch := range b.Children {
		if !started && ch.Style.Display != DisplayNone {
			started = true
			if isSpanner(ch) {
				flush(true)
			}
		}
		switch {
		case ch.Style.Display == DisplayNone:
			run = append(run, ch)
		case isSpanner(ch):
			flush(false)
			out = append(out, ch)
		case depth+1 < maxSpannerDepth && splittable(ch) && containsSpanner(ch, depth+1):
			sub := c.splitAroundSpanners(ch, depth+1)
			for k, pc := range sub {
				if isSpanner(pc) {
					flush(k == 0 && len(run) == 0 && len(pieces) == 0)
					out = append(out, pc)
				} else {
					run = append(run, pc)
				}
			}
		default:
			run = append(run, ch)
		}
	}
	if len(out) > 0 && isSpanner(out[len(out)-1]) {
		flush(true)
	} else {
		flush(false)
	}
	for k, i := range pieces {
		st := *b.Style
		clearEdge := func(st *Style, e Edge) {
			st.Margin[e], st.Padding[e] = PxLength(0), PxLength(0)
			st.BorderWidth[e], st.BorderStyle[e] = 0, BorderNone
		}
		var ph *Style
		if b.phys != nil {
			// The style is a view of the computed one in a logical frame:
			// the computed copy loses the same edges, on their physical
			// sides, and takes over when the layout is done.
			p := *b.phys
			ph = &p
		}
		ps, pe := blockEdges(c.frame)
		if k > 0 {
			clearEdge(&st, EdgeTop)
			if ph != nil {
				clearEdge(ph, ps)
			}
		}
		if k < len(pieces)-1 {
			clearEdge(&st, EdgeBottom)
			if ph != nil {
				clearEdge(ph, pe)
			}
		}
		st.Height, st.MinHeight = Length{Kind: LengthAuto}, Length{Kind: LengthAuto}
		out[i].Style, out[i].phys = &st, ph
		if ph != nil {
			ph.Height, ph.MinHeight = st.Height, st.MinHeight
			c.pieceBoxes = append(c.pieceBoxes, out[i])
		}
	}
	// The pieces stand in for the block, which is never laid out itself. Its
	// marks are consumed here: left set, they would stop later changes below
	// it from marking the boxes above it, and those would be reused stale.
	b.dirty, b.sub = false, false
	return out
}

func containsSpanner(b *Box, depth int) bool {
	budget := maxSpannerScan
	return hasNestedSpanner(b, depth, &budget)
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
	mark := len(c.pieceBoxes)
	defer func() {
		for _, pb := range c.pieceBoxes[mark:] {
			pb.Style, pb.phys = pb.phys, nil
		}
		c.pieceBoxes = c.pieceBoxes[:mark]
	}()
	var res mcResult
	// Split the children into rows separated by spanners (CSS Multi-column 1
	// section 6.1: a block-level in-flow child with column-span: all).
	type row struct {
		kids    []*Box
		spanner *Box
	}
	var rows []row
	cur := row{}
	budget := maxSpannerScan
	kids := b.Children
	for _, ch := range kids {
		if ch.Style.Display == DisplayNone {
			continue
		}
		if isSpanner(ch) {
			rows = append(rows, cur, row{spanner: ch})
			cur = row{}
			continue
		}
		if budget > 0 && ch.Kind == BoxBlock && hasNestedSpanner(ch, 0, &budget) {
			// A spanner inside plain blocks still spans: the blocks are
			// split around it (CSS Multi-column 1 section 6.1).
			for _, pc := range c.splitAroundSpanners(ch, 0) {
				if isSpanner(pc) {
					rows = append(rows, cur, row{spanner: pc})
					cur = row{}
				} else {
					cur.kids = append(cur.kids, pc)
				}
			}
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
		fr.collectFloats(root, c.lim.MaxBoxDepth)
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
