package onerender

import "math"

// isInlineLevelBox reports whether a child box takes part in an inline
// formatting context of its parent.
func isInlineLevelBox(ch *Box) bool {
	if ch.OutOfFlow {
		return false
	}
	switch ch.Kind {
	case BoxInline, BoxText, BoxBreak:
		return true
	}
	return ch.Atomic || (ch.Kind == BoxReplaced && !ch.Style.IsBlockLevel())
}

// hasInlineContent reports whether b's children form an inline formatting
// context (they are all inline-level, with out-of-flow boxes mixed in).
func hasInlineContent(b *Box) bool {
	for _, ch := range b.Children {
		if isInlineLevelBox(ch) {
			return true
		}
	}
	return false
}

func (c *layoutCtx) heightSpec(b *Box, e *edgeSet, in *flowIn) (h float64, ok bool) {
	if in.autoH && !in.hasFixedH {
		return 0, false
	}
	if in.hasFixedH {
		return math.Max(0, in.fixedH-e.bpV()), true
	}
	if v, ok := c.specifiedSize(b.Style.Height, in.cbH, in.cbHDef); ok {
		return contentFromSpecified(v, b.Style, e.bpV()), true
	}
	return 0, false
}

func (c *layoutCtx) heightLimits(b *Box, e *edgeSet, in *flowIn) (min, max float64) {
	st := b.Style
	min, max = 0, math.Inf(1)
	if v, ok := c.specifiedSize(st.MaxHeight, in.cbH, in.cbHDef); ok {
		max = contentFromSpecified(v, st, e.bpV())
	}
	if v, ok := c.specifiedSize(st.MinHeight, in.cbH, in.cbHDef); ok {
		min = contentFromSpecified(v, st, e.bpV())
	}
	return
}

// layoutBlock lays out one block-level or atomic box (CSS 2.2 chapters 8
// to 10). It is the entry for every box that takes part in a block flow.
func (c *layoutCtx) layoutBlock(b *Box, in flowIn) blockOut {
	if b.Kind == BoxReplaced {
		return c.layoutReplacedBlock(b, in)
	}
	st := b.Style
	isRoot := b == c.p.rootBox
	bfcRoot := isBFCRoot(b, isRoot) || in.forceNewBFC
	e := resolveEdges(st, in.pct())

	key := cacheKey{cbW: in.cbW, cbH: in.cbH, cbHDef: in.cbHDef, fixedW: in.fixedW, fixedH: in.fixedH, hasFixedW: in.hasFixedW, hasFixedH: in.hasFixedH, shrink: in.shrink, indef: in.cbWIndef, strut: in.strut, dir: in.dir, pctW: in.pct(), autoH: in.autoH}
	if b.cache.valid && b.clean() && b.cache.key == key && (bfcRoot || len(in.bfc.floats) == 0) && st.Clear == ClearNone && len(c.fq) == 0 {
		return c.fromCache(b, in)
	}
	if c.depth >= c.lim.MaxDepth {
		return c.emptyBlock(b, in, &e)
	}
	c.depth++
	defer func() { c.depth-- }()

	floatsBefore := len(in.bfc.floats)
	pendBefore := 0
	if len(c.pend) > 0 {
		pendBefore = len(c.pend[len(c.pend)-1])
	}
	cbForAbs := isRoot || isAbsContainingBlock(st)
	if cbForAbs {
		c.pend = append(c.pend, nil)
	}

	// Inline size.
	bw, ml, mr := c.resolveInlineSize(b, &e, &in, in.shrink)
	if !in.shrink && !in.forceNewBFC && !in.hasFixedW && !isRoot && !b.OutOfFlow && !e.mlAuto && !e.mrAuto {
		ml += justifySelfShift(st, in.cbW-bw-ml-mr, in.dir)
	}
	bx := in.cbX + ml
	if isRoot {
		bx = ml
	}

	// Margins and position of the top border edge.
	mt := e.mt
	s0 := in.strut.add(mt)
	topAdjoin := !bfcRoot && e.bt == 0 && e.pt == 0
	var cleared, clearRule bool
	by := 0.0
	byKnown := false
	if st.Clear != ClearNone {
		// Floats waiting for the top margin must be in place before the
		// clearance is measured.
		c.flushFloats(in.y + s0.sum())
		if fy := in.bfc.clearY(st.Clear); !math.IsInf(fy, -1) {
			clearRule = true
			hyp := in.y + s0.sum()
			if fy > hyp || e.mt != 0 || true {
				// Clearance makes the margin not collapse with the content
				// (CSS 2.2 section 8.3.1); the box goes below the floats.
				if fy > hyp {
					by = fy
					byKnown, cleared, topAdjoin = true, true, false
				} else if len(in.bfc.floats) > 0 {
					// Chrome applies no-collapse when floats are on that side
					// even when not reached (observed in browsers).
					topAdjoin = false
				}
			}
		}
	}
	if !topAdjoin && !byKnown {
		by = in.y + s0.sum()
		byKnown = true
	}

	// Child coordinate space.
	var cbfc *bfcState
	var originX, originY float64 // bfc coordinates of this box's border-box origin as children see them
	var cx0, cy float64
	contentW := math.Max(0, bw-e.bpH())
	// The rendered legend of a fieldset sits in the block-start border and
	// pushes the content down when it is taller than the border (HTML
	// Standard section 15.5.12, the fieldset and legend elements).
	var legend *Box
	var legendFrag *Fragment
	var legendX, legendY float64
	if c.p.tree.Tag(b.Node) == "fieldset" {
		if legend = renderedLegend(b, c.p.tree); legend != nil {
			le := resolveEdges(legend.Style, contentW)
			lo := c.layoutBlock(legend, flowIn{bfc: &bfcState{}, cbX: 0, cbW: contentW, cbH: 0, shrink: true, dir: st.Direction})
			legendFrag = lo.frag
			lh := legendFrag.H + le.mt + le.mb
			legendX = le.ml + lo.x - le.ml
			if st.Direction == DirectionRTL {
				legendX = contentW - legendFrag.W - le.mr
			} else {
				legendX = le.ml
			}
			legendY = le.mt
			if lh < e.bt {
				legendY += (e.bt - lh) / 2
			} else {
				e.bt = lh
			}
		}
	}
	if bfcRoot {
		cbfc = &bfcState{}
		originX, originY = -(e.bl + e.pl), -(e.bt + e.pt)
		cx0, cy = 0, 0
	} else {
		cbfc = in.bfc
		originX = bx
		cx0 = bx + e.bl + e.pl
		cy = in.y
	}
	if byKnown && !bfcRoot {
		originY = by
		cy = by + e.bt + e.pt
	}
	if byKnown {
		// This box's top edge is settled: floats that came before it in the
		// parent's flow land here (CSS 2.2 section 9.5.1 rule 6).
		c.flushFloats(by)
	}
	var strut marginStrut
	if !byKnown {
		strut = s0
	}

	hSpec, hDef := c.heightSpec(b, &e, &in)
	if !hDef && st.AspectRatio > 0 && st.Height.Kind == LengthAuto && !in.hasFixedH && !in.autoH {
		// aspect-ratio supplies the height when the width is definite (CSS
		// Sizing 4 section 5.1).
		hSpec, hDef = contentFromAspect(st, contentW, &e), true
	}
	minH, maxH := c.heightLimits(b, &e, &in)

	// Containing block of the children for percentage heights.
	childCBH, childCBHDef := 0.0, false
	if hDef {
		childCBH, childCBHDef = clampSize(hSpec, minH, maxH), true
	} else if isRoot {
		childCBH, childCBHDef = c.vh-e.bpV(), false
	}
	if isRoot && !hDef {
		childCBHDef = false
	}

	var kids []*Fragment
	hasContent := false
	var firstBase, lastBase float64
	haveBase := false
	cursor := cy
	var startOfFlow float64 = cy

	boxFrag := &Fragment{Kind: FragBox, Node: b.Node, Box: b}
	holderPend := func(pb *Box, x, y float64, fixed bool) {
		list := c.pend
		idx := len(list) - 1
		if fixed {
			idx = 0
		}
		if idx < 0 {
			return
		}
		list[idx] = append(list[idx], pendingPos{box: pb, holder: boxFrag, relX: x - originX, relY: y - originYOrNaN(originY, byKnown), fixed: fixed})
	}
	_ = holderPend
	type deferredPos struct {
		box    *Box
		x, y   float64
		fixed  bool
		yRel   bool // y relative to by (unresolved at record time)
		yOff   float64
		sx, sy staticAlign
	}
	var deferred []deferredPos

	childDir := st.Direction
	inlineMode := hasInlineContent(b)

	if inlineMode {
		// Lines resolve the strut: the first line starts at the collapsed
		// margin position.
		top := cursor + strut.sum()
		if !byKnown {
			// nothing before the first line: the box's top edge is here
			by = top
			byKnown = true
			c.flushFloats(by)
			originY = by
			cy = by + e.bt + e.pt
			top = cy
			if !bfcRoot {
				// the first line starts at the content top, strut included
			}
		} else {
			top = cursor + strut.sum()
		}
		strut = marginStrut{}
		res := c.layoutInline(b, inlineIn{bfc: cbfc, x: cx0, w: contentW, y: top, dir: childDir, cbH: childCBH, cbHDef: childCBHDef, holder: boxFrag, originX: originX, originY: originY, pendIdx: len(c.pend) - 1})
		kids = append(kids, res.lines...)
		cursor = top + res.height
		if len(res.lines) > 0 {
			hasContent = true
			if res.hasBase {
				firstBase, lastBase, haveBase = res.firstBase+(top-originY), res.lastBase+(top-originY), true
			}
		}
		for _, p := range res.abs {
			deferred = append(deferred, deferredPos{box: p.box, x: p.x, y: p.y, fixed: p.fixed})
		}
	} else if st.IsFlexContainer() {
		fo := c.layoutFlex(b, flexIn{contentW: contentW, hDef: hDef, h: clampSize(hSpec, minH, maxH), minH: minH, maxH: maxH,
			cbH: childCBH, cbHDef: childCBHDef, dir: childDir})
		kids = append(kids, fo.kids...)
		cursor = cy + fo.height
		hasContent = len(fo.kids) > 0 || fo.height > 0
		if fo.hasBase {
			firstBase, lastBase, haveBase = fo.first-originY, fo.last-originY, true
		}
		for _, a := range fo.abs {
			deferred = append(deferred, deferredPos{box: a.box, x: cx0 + a.x, y: cy + a.y, fixed: a.box.Style.Position == PositionFixed, sx: a.sx, sy: a.sy})
		}
	} else {
		placeFloat := func(fb *Box, fy float64) {
			fo := c.layoutFloat(fb, floatIn{bfc: cbfc, cbL: cx0, cbR: cx0 + contentW, y: fy, cbW: contentW, dir: childDir, cbH: childCBH, cbHDef: childCBHDef})
			kids = append(kids, fo)
		}
		for _, ch := range b.Children {
			if ch.Style.Display == DisplayNone || ch == legend {
				continue
			}
			if ch.OutOfFlow {
				if ch.Style.Float != FloatNone {
					// A float before the first resolved position waits for the
					// collapsed margin there; later floats sit at the current
					// position, margins not resolved (CSS 2.2 section 9.5.1).
					if !byKnown {
						fb := ch
						c.fq = append(c.fq, func(y float64) { placeFloat(fb, y) })
					} else {
						placeFloat(ch, cursor+strut.sum())
					}
				} else {
					deferred = append(deferred, deferredPos{box: ch, x: cx0, y: cursor + strut.sum(), fixed: ch.Style.Position == PositionFixed})
				}
				continue
			}
			sa := cursor
			// A block that makes a formatting context beside floats must
			// not overlap them (CSS 2.2 section 9.5).
			cin := flowIn{bfc: cbfc, cbX: cx0, cbW: contentW, cbH: childCBH, cbHDef: childCBHDef, y: sa, strut: strut, dir: childDir}
			if isBFCRoot(ch, false) && ch.Kind != BoxReplaced && !ch.OutOfFlow {
				if len(c.fq) > 0 {
					ce := resolveEdges(ch.Style, contentW)
					c.flushFloats(cursor + strut.add(ce.mt).sum())
				}
				if len(cbfc.floats) > 0 {
					cin = c.avoidFloats(ch, cin)
				}
			}
			candidateBy := cursor + strut.sum()
			out := c.layoutBlock(ch, cin)
			out.frag.absX, out.frag.absY = out.x, out.topY
			if rel := ch.Style.Position; rel == PositionRelative || rel == PositionSticky {
				// applied when converting offsets below
			}
			kids = append(kids, out.frag)
			if out.through {
				strut = out.endStrut
				continue
			}
			if !byKnown {
				if out.cleared {
					by = candidateBy
				} else {
					by = out.topY
				}
				byKnown = true
				originY = by
				if !bfcRoot {
					cy = by + e.bt + e.pt
				}
			}
			hasContent = true
			cursor = out.botY
			strut = out.endStrut
			if fb := out.frag; fb.hasBase {
				if !haveBase {
					firstBase = out.topY - originY + fb.baseline
					haveBase = true
				}
				lastBase = out.topY - originY + fb.lastBase
			}
			_ = sa
		}
	}
	if bfcRoot {
		c.flushFloats(cursor + strut.sum())
	}

	if legendFrag != nil {
		legendFrag.absX, legendFrag.absY = cx0+legendX, originY+legendY
		kids = append(kids, legendFrag)
	}

	// Height.
	heightAuto := !hDef
	// A zero height collapses through like auto (CSS 2.2 section 8.3.1).
	bottomAdjoin := !bfcRoot && e.bb == 0 && e.pb == 0 && (heightAuto || (hSpec == 0 && maxH >= 0)) && minH <= 0
	through := false
	var endStrut marginStrut
	var contentBottom float64
	if !byKnown {
		// Nothing in flow resolved the top edge.
		if bottomAdjoin && topAdjoin && !hasContent {
			through = true
			by = in.y + s0.sum()
		} else {
			by = cursor + strut.sum()
			c.flushFloats(by)
		}
		byKnown = true
		originY = by
		if !bfcRoot {
			cy = by + e.bt + e.pt
		}
		if through {
			endStrut = strut.add(e.mb)
		}
	}
	contentTop := cy
	if bfcRoot {
		contentTop = 0
	}
	if hDef && !(through && hSpec == 0) {
		contentBottom = contentTop + clampSize(hSpec, minH, maxH)
		endStrut = marginStrut{}.add(e.mb)
	} else if through {
		contentBottom = contentTop
		if minH > 0 {
			contentBottom = contentTop + minH
		}
	} else {
		if bottomAdjoin && hasContent {
			contentBottom = cursor
			endStrut = strut.add(e.mb)
		} else {
			contentBottom = cursor + strut.sum()
			if !hasContent {
				contentBottom = contentTop
			}
			endStrut = marginStrut{}.add(e.mb)
		}
		if bfcRoot {
			for i := range cbfc.floats {
				if y1 := cbfc.floats[i].y1; y1 > contentBottom {
					contentBottom = y1
				}
			}
		}
		h := clampSize(contentBottom-contentTop, minH, maxH)
		contentBottom = contentTop + h
		if h > contentBottom-contentTop {
			endStrut = marginStrut{}.add(e.mb)
		}
	}
	if through && minH > 0 {
		through = false
		endStrut = marginStrut{}.add(e.mb)
	}
	if hDef && bfcRoot {
		// floats do not extend a box with a specified height
	}
	if bfcRoot && hDef {
		_ = cbfc
	}
	bh := contentBottom - contentTop + e.bpV()
	if through {
		bh = 0
	}

	// Convert child offsets and finish the fragment.
	boxFrag.W, boxFrag.H = bw, bh
	boxFrag.padL, boxFrag.padT = e.bl+e.pl, e.bt+e.pt
	boxFrag.contW, boxFrag.contH = contentW, math.Max(0, bh-e.bpV())
	boxFrag.Children = kids
	for _, k := range kids {
		k.parent = boxFrag
		k.X = k.absX - originX
		k.Y = k.absY - originY
		c.applyRelative(k, contentW)
	}
	if haveBase {
		boxFrag.hasBase, boxFrag.baseline, boxFrag.lastBase = true, firstBase, lastBase
	}

	// Deferred absolutely positioned boxes: remember them relative to this
	// box; they resolve when their containing block completes.
	if len(deferred) > 0 && len(c.pend) > 0 {
		for _, d := range deferred {
			idx := len(c.pend) - 1
			if d.fixed {
				idx = 0
			}
			c.pend[idx] = append(c.pend[idx], pendingPos{box: d.box, holder: boxFrag, relX: d.x - originX, relY: d.y - originY, fixed: d.fixed, sx: d.sx, sy: d.sy})
		}
	}
	if cbForAbs {
		list := c.pend[len(c.pend)-1]
		c.pend = c.pend[:len(c.pend)-1]
		cb := Rect{e.bl, e.bt, math.Max(0, bw-e.bl-e.br), math.Max(0, bh-e.bt-e.bb)}
		if isRoot {
			cb = Rect{-bx, -by, c.vw, c.vh}
		}
		c.resolveAbs(list, b, boxFrag, cb)
	}

	boxFrag.absX, boxFrag.absY = bx, by
	out := blockOut{frag: boxFrag, x: bx, topY: by, botY: by + bh, endStrut: endStrut, through: through, cleared: cleared}
	if clearRule && !hasContent && bh == 0 && !through {
		// An empty block that clears floats keeps its margins out of the
		// collapse: what follows starts from its top margin edge, so
		// next.y = y - margin-top + max(margin-top, margin-bottom, next margin)
		// (observed in browsers; CSS 2.2 section 8.3.1 leaves it open).
		out.botY = by - e.mt
		out.endStrut = marginStrut{}.add(e.mt).add(e.mb)
	}
	if isRoot {
		out.x = ml
	}
	_ = startOfFlow
	_ = pendBefore

	// Cache. Floats a block adds to a shared context are replayed.
	b.cache = layoutCache{valid: true, key: key, frag: boxFrag, dx: bx - in.cbX, dTop: by - in.y, dBot: by + bh - in.y, endStrut: endStrut, through: through, cleared: cleared}
	if !bfcRoot {
		if floatsBefore == 0 && len(in.bfc.floats) > 0 {
			b.cache.floats = append([]floatRec(nil), in.bfc.floats...)
			for i := range b.cache.floats {
				b.cache.floats[i].x0 -= in.cbX
				b.cache.floats[i].x1 -= in.cbX
				b.cache.floats[i].y0 -= in.y
				b.cache.floats[i].y1 -= in.y
			}
		} else if floatsBefore > 0 {
			b.cache.valid = false
		}
	}
	b.dirty, b.sub = false, false
	return out
}

func originYOrNaN(oy float64, known bool) float64 { return oy }

func isAbsContainingBlock(st *Style) bool {
	return st.Position != PositionStatic || st.Transform != ""
}

func contentFromAspect(st *Style, contentW float64, e *edgeSet) float64 {
	if st.BoxSizing == BoxSizingBorder {
		return math.Max(0, (contentW+e.bpH())/st.AspectRatio-e.bpV())
	}
	return contentW / st.AspectRatio
}

// fromCache replays a cached block at a new flow position.
func (c *layoutCtx) fromCache(b *Box, in flowIn) blockOut {
	ca := &b.cache
	out := blockOut{frag: ca.frag, x: in.cbX + ca.dx, topY: in.y + ca.dTop, botY: in.y + ca.dBot, endStrut: ca.endStrut, through: ca.through, cleared: ca.cleared}
	out.frag.absX, out.frag.absY = out.x, out.topY
	for _, f := range ca.floats {
		f.x0 += in.cbX
		f.x1 += in.cbX
		f.y0 += in.y
		f.y1 += in.y
		in.bfc.add(f)
	}
	return out
}

func (c *layoutCtx) emptyBlock(b *Box, in flowIn, e *edgeSet) blockOut {
	f := &Fragment{Kind: FragBox, Node: b.Node, Box: b}
	bw, ml, _ := c.resolveInlineSize(b, e, &in, in.shrink)
	by := in.y + in.strut.add(e.mt).sum()
	f.W, f.H = bw, e.bpV()
	f.absX, f.absY = in.cbX+ml, by
	return blockOut{frag: f, x: in.cbX + ml, topY: by, botY: by + f.H, endStrut: marginStrut{}.add(e.mb)}
}

// applyRelative shifts a fragment for position: relative (CSS 2.2 section
// 9.4.3); the shift never changes the flow.
func (c *layoutCtx) applyRelative(f *Fragment, cbW float64) {
	if f.Box == nil || f.Box.Style.Position != PositionRelative || (f.Kind != FragBox && f.Kind != FragInline) {
		return
	}
	st := f.Box.Style
	dx, dy := 0.0, 0.0
	l, r, t, bt := st.Inset[Left], st.Inset[Right], st.Inset[Top], st.Inset[Bottom]
	if !l.IsAuto() {
		dx = l.Resolve(cbW)
	} else if !r.IsAuto() {
		dx = -r.Resolve(cbW)
	}
	if !t.IsAuto() {
		dy = t.Resolve(0)
		if t.HasPercent() {
			dy = t.Resolve(c.relCBH(f))
		}
	} else if !bt.IsAuto() {
		dy = -bt.Resolve(0)
		if bt.HasPercent() {
			dy = -bt.Resolve(c.relCBH(f))
		}
	}
	if st.Direction == DirectionRTL && l.IsAuto() && !r.IsAuto() {
		dx = -r.Resolve(cbW)
	}
	f.X += dx
	f.Y += dy
}

func (c *layoutCtx) relCBH(f *Fragment) float64 {
	if f.parent != nil && f.parent.contH > 0 {
		return f.parent.contH
	}
	return 0
}

// avoidFloats narrows the space of a block that makes its own formatting
// context so that it sits beside floats, or below them when it does not fit.
func (c *layoutCtx) avoidFloats(ch *Box, in flowIn) flowIn {
	st := ch.Style
	e := resolveEdges(st, in.cbW)
	y := in.y + in.strut.add(e.mt).sum()
	if st.Clear != ClearNone {
		// A box that clears floats sits below them, so only the floats it
		// still has to avoid matter.
		if fy := in.bfc.clearY(st.Clear); !math.IsInf(fy, -1) && fy > y {
			y = fy
		}
	}
	cbL, cbR := in.cbX, in.cbX+in.cbW
	for iter := 0; iter < 64; iter++ {
		l, r := in.bfc.edges(cbL, cbR, y, y)
		if l == cbL && r == cbR {
			return in
		}
		test := in
		test.cbX, test.cbW = l, r-l
		// width the box needs: its specified or shrink-to-fit width
		bw, ml, mr := c.resolveInlineSize(ch, &e, &test, false)
		need := bw + math.Max(ml, 0) + math.Max(mr, 0)
		if st.Width.Kind == LengthAuto || st.Width.Kind == LengthStretch {
			return test // auto width fills the space beside the floats
		}
		if need <= r-l+1e-9 {
			return test
		}
		nb := in.bfc.nextBottom(y)
		if math.IsInf(nb, 1) {
			return test
		}
		y = nb
		// restart from below the float: the strut no longer applies
		in.y = y - e.mt
		in.strut = marginStrut{}
	}
	return in
}

// floatIn is the space a float is placed in.
type floatIn struct {
	bfc      *bfcState
	cbL, cbR float64
	y        float64
	cbW      float64
	cbH      float64
	cbHDef   bool
	dir      Direction
	lineTop  float64
}

// layoutFloat lays out and places a float; the fragment is positioned in
// bfc coordinates through absX and absY.
func (c *layoutCtx) layoutFloat(b *Box, in floatIn) *Fragment {
	st := b.Style
	e := resolveEdges(st, in.cbW)
	fin := flowIn{bfc: &bfcState{}, cbX: 0, cbW: in.cbW, cbH: in.cbH, cbHDef: in.cbHDef, shrink: true, dir: in.dir}
	var out blockOut
	if b.Kind == BoxReplaced {
		out = c.layoutReplacedBlock(b, fin)
	} else {
		out = c.layoutBlock(b, fin)
	}
	f := out.frag
	mw := f.W + e.ml + e.mr
	mh := f.H + e.mt + e.mb
	y := in.y
	if st.Clear != ClearNone {
		if cy := in.bfc.clearY(st.Clear); !math.IsInf(cy, -1) && cy > y {
			y = cy
		}
	}
	x, py := in.bfc.place(st.Float, mw, mh, y, in.cbL, in.cbR)
	in.bfc.add(floatRec{side: st.Float, x0: x, x1: x + mw, y0: py, y1: py + mh})
	f.absX, f.absY = x+e.ml, py+e.mt
	// the float's own fragment offsets are relative already
	return f
}

// layoutReplacedBlock sizes a replaced element that is block-level or
// floated.
func (c *layoutCtx) layoutReplacedBlock(b *Box, in flowIn) blockOut {
	st := b.Style
	e := resolveEdges(st, in.cbW)
	cw, ch := c.replacedSize(b, &e, in.cbW, in.cbH, in.cbHDef)
	bw := cw + e.bpH()
	ml, mr := e.ml, e.mr
	free := in.cbW - bw - ml - mr
	switch {
	case e.mlAuto && e.mrAuto && !in.shrink:
		if free > 0 {
			ml, mr = free/2, free/2
		}
	case e.mlAuto && !in.shrink:
		ml = math.Max(free, 0)
	}
	_ = mr
	s0 := in.strut.add(e.mt)
	by := in.y + s0.sum()
	f := &Fragment{Kind: FragBox, Node: b.Node, Box: b, W: bw, H: ch + e.bpV()}
	f.padL, f.padT = e.bl+e.pl, e.bt+e.pt
	f.contW, f.contH = cw, ch
	f.hasBase, f.baseline, f.lastBase = true, f.H, f.H
	bx := in.cbX + ml
	f.absX, f.absY = bx, by
	b.dirty, b.sub = false, false
	return blockOut{frag: f, x: bx, topY: by, botY: by + f.H, endStrut: marginStrut{}.add(e.mb)}
}
