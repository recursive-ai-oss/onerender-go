package onerender

import (
	"math"
	"slices"
)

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

// cellHeightIsLength reports whether the height of a table part makes a
// child's percentage height count as 0 while the rows are sized: the cell's
// height in lengths or that of another cell of its row, or any height at all
// on its row, row group or table (a
// percentage included, which has no basis of its own but marks the table as
// one with a height to distribute). With only auto heights, or a percentage
// on the cell alone, the child is as tall as its content (observed in
// browsers).
func cellHeightIsLength(cell *Box) bool {
	for a, n := cell, 0; a != nil && n < 4; a, n = a.Parent, n+1 {
		if a.Style == nil {
			continue
		}
		k := a.Style.Height.Kind
		if a == cell && k == LengthPx || a != cell && k != LengthAuto {
			return true
		}
		if a.Style.Display == DisplayTable || a.Style.Display == DisplayInlineTable {
			break
		}
	}
	// A sibling cell with a height in lengths sizes the row just the same.
	if cell != nil && cell.Parent != nil {
		for i, sib := range cell.Parent.Children {
			if i >= 256 {
				break
			}
			if sib != cell && sib.Style != nil && sib.Style.Display == DisplayTableCell && sib.Style.Height.Kind == LengthPx {
				return true
			}
		}
	}
	return false
}

func (c *layoutCtx) heightSpec(b *Box, e *edgeSet, in *flowIn) (h float64, ok bool) {
	if in.autoH && !in.hasFixedH {
		// Measuring the content size: a control's content is its own height
		// (HTML Standard section 15.5).
		if h := c.p.ctlAutoH(b); h > 0 {
			return h, true
		}
		return 0, false
	}
	if in.hasFixedH {
		// The second layout of a table cell hands it the height its row
		// gave it (CSS Tables 3 section 3.10.6).
		return math.Max(0, in.fixedH-e.bpV()), true
	}
	if b.Style.Display == DisplayTableCell {
		return 0, false // a cell's height is a minimum for its row
	}
	if b.Style.Height.Kind == LengthStretch && in.cbHDef && b.Kind != BoxReplaced {
		// stretch fills the containing block's height; the margins on the
		// block axis are left out, as browsers do (CSS Sizing 4 section 4.1).
		return math.Max(0, in.cbH-e.bpV()), true
	}
	if v, ok := c.specifiedSize(b.Style.Height, in.cbH, in.cbHDef); ok {
		return contentFromSpecified(v, b.Style, e.bpV()), true
	}
	if in.cbCell && !in.cbHDef && b.Style.Height.HasPercent() && b.Kind != BoxReplaced && cellHeightIsLength(b.Parent) &&
		(b.Style.OverflowX == OverflowScroll || b.Style.OverflowX == OverflowAuto || b.Style.OverflowY == OverflowScroll || b.Style.OverflowY == OverflowAuto) {
		// CSS Tables 3 section 3.10.2: while the rows are sized, a child of a
		// cell whose percentage height has no basis yet counts as 0px, unless
		// its overflow is visible, clip or hidden; the second layout of the
		// cell resolves it.
		c.zeroPct++
		return 0, true
	}
	if b.Style.Height.HasPercent() && !in.cbHDef {
		// The percentage has no basis yet: a table cell with a height of its
		// own lays out again once its row gives it a height (CSS Tables 3
		// section 3.10.6).
		c.softPct++
	}
	if h := c.p.ctlAutoH(b); h > 0 && b.Style.Height.Kind == LengthAuto {
		return h, true // a control's own content height (HTML Standard section 15.5)
	}
	return 0, false
}

func (c *layoutCtx) heightLimits(b *Box, e *edgeSet, in *flowIn) (min, max float64) {
	st := b.Style
	min, max = 0, math.Inf(1)
	if st.Display == DisplayTableCell {
		return
	}
	if st.MaxHeight.Kind == LengthStretch && in.cbHDef {
		max = math.Max(0, in.cbH-e.bpV())
	} else if v, ok := c.specifiedSize(st.MaxHeight, in.cbH, in.cbHDef); ok {
		max = contentFromSpecified(v, st, e.bpV())
	}
	if st.MinHeight.Kind == LengthStretch && in.cbHDef {
		min = math.Max(0, in.cbH-e.bpV())
	} else if v, ok := c.specifiedSize(st.MinHeight, in.cbH, in.cbHDef); ok {
		min = contentFromSpecified(v, st, e.bpV())
	} else if st.MinHeight.Kind == LengthCalc {
		// CSS 2.2 section 10.7: a percentage min-height against a height
		// that depends on the content counts as 0; inside calc() only the
		// percentage part does, so the length part still applies.
		min = contentFromSpecified(st.MinHeight.Resolve(0), st, e.bpV())
	}
	return
}

// layoutBlock lays out one block-level or atomic box (CSS 2.2 chapters 8
// to 10). It is the entry for every box that takes part in a block flow.
//
// With classic scrollbars a scroll container shows the bars its content
// needs, and the bars narrow the content that decides whether they are
// needed; the layout is repeated until the bars agree with the content.
func (c *layoutCtx) layoutBlock(b *Box, in flowIn) blockOut {
	c.noteContained(b, in)
	if c.p.opts.Scrollbars != ScrollbarsClassic || b.Kind == BoxReplaced || b.ovProp {
		return c.layoutBlockBox(b, in)
	}
	ox, oy := b.Style.OverflowX, b.Style.OverflowY
	if c.sizeContainedListbox(b) {
		ox, oy = OverflowClip, OverflowClip
	}
	forced, auto := forcedBars(ox, oy)
	if (forced == barSet{}) && (auto == barSet{}) {
		b.bars = barSet{}
		return c.layoutBlockBox(b, in)
	}
	// The search for the bars starts from the forced ones whatever the box
	// showed last, so a box laid out again reaches the bars a first layout
	// reaches. While it runs, the box's intrinsic sizes follow the bars being
	// tried.
	entry := b.bars
	bars := forced
	if b.clean() && b.cache != nil && b.cache.valid {
		// Nothing changed in the box: its last layout is the answer if the
		// constraints are the same, and it was reached the same way.
		bars = barSet{v: forced.v || auto.v && entry.v, h: forced.h || auto.h && entry.h}
	}
	var out blockOut
	// A repeat starts from the state the first pass started from: the boxes
	// the earlier pass left pending for outer containing blocks, and the
	// floats it queued, are made again by the new pass.
	pendLens := make([]int, len(c.pend))
	for i := range c.pend {
		pendLens[i] = len(c.pend[i])
	}
	fqLen := len(c.fq)
	for iter := 0; ; iter++ {
		if iter > 0 {
			for i, n := range pendLens {
				c.pend[i] = c.pend[i][:n]
			}
			if len(c.fq) > fqLen {
				c.fq = c.fq[:fqLen]
			}
		}
		if b.bars != bars {
			b.bars = bars
			b.intr.valid = false
		}
		c.barBox, c.barSt = b, bars
		out = c.layoutBlockBox(b, in)
		c.barBox = nil
		sd := out.frag.scr
		if sd == nil {
			break
		}
		want := barSet{v: forced.v || auto.v && sd.needV, h: forced.h || auto.h && sd.needH}
		if want == bars || iter >= 3 {
			break
		}
		bars = want
	}
	if bars != b.bars {
		b.bars = bars
		b.intr.valid = false
	}
	if bars != entry {
		c.p.flipped = append(c.p.flipped, b)
		// A box with a bar is wider in intrinsic sizes too.
		for a := b; a != nil; a = a.Parent {
			a.intr.valid = false
		}
	}
	return out
}

// layoutBlockBox lays out a block with the scrollbars the caller chose and
// keeps track of where the last line before the next sibling ends.
func (c *layoutCtx) layoutBlockBox(b *Box, in flowIn) blockOut {
	saved, savedOK := c.lastLine, c.hasLastLine
	c.hasLastLine = false
	out := c.layoutBlockBox0(b, in)
	if b.stepped() {
		out = c.applyBlockStep(b, in, out)
	}
	if out.frag != nil && b.Style.Contain&ContainLayout != 0 {
		// A layout containment box has no baseline: the parent synthesizes
		// one from its border box (CSS Containment 2 section 3.3).
		out.frag.hasBase = false
	}
	switch out.endKind {
	case endLine:
		c.lastLine, c.hasLastLine = out.endY, true
	case endPass:
		c.lastLine, c.hasLastLine = saved, savedOK
	default:
		c.hasLastLine = false
	}
	return out
}

// layoutBlockBox0 lays out a block. A line-clamp container whose last shown
// line takes the block overflow ellipsis lays out a second time with the
// line told to make room for it (CSS Overflow 4 section 4.2).
func (c *layoutCtx) layoutBlockBox0(b *Box, in flowIn) blockOut {
	if !b.Style.Clamp {
		return c.layoutBlockBox1(b, in)
	}
	saved := c.ell
	pend, fq := c.pendLens(), len(c.fq)
	outer := c.clamped == 0
	c.ellAsk = ellDirective{}
	if outer {
		c.balSeen = false
	}
	out := c.layoutBlockBox1(b, in)
	rewind := func() {
		for i, n := range pend {
			if i < len(c.pend) && len(c.pend[i]) > n {
				c.pend[i] = c.pend[i][:n]
			}
		}
		if len(c.fq) > fq {
			c.fq = c.fq[:fq]
		}
	}
	if outer && c.balSeen {
		// A balanced paragraph inside: its lines depend on where the clamp
		// cuts, so the container lays out again with balancing on, and the
		// clamp point is looked for in the balanced lines.
		c.balSeen = false
		first := c.ellAsk
		rewind()
		c.ellAsk = ellDirective{}
		c.balOn, c.balMemo, c.balOwner, c.balLines = true, nil, nil, 0
		if first.cont == b && first.box != nil && !first.start {
			c.balOwner, c.balLines = first.box, first.ord+1
		}
		defer func() { c.balOn, c.balMemo, c.balOwner = false, nil, nil }()
		out = c.layoutBlockBox1(b, in)
	}
	if ask := c.ellAsk; ask.cont == b && out.frag != nil {
		c.ellAsk = ellDirective{}
		// The container lays out again, this time ending where the first
		// pass found its clamp point: what follows is never laid out, so the
		// blocks around the point close there with their own padding and
		// borders (CSS Overflow 4 section 5.3.1).
		rewind()
		ask.reached = ask.start
		c.ell = &ask
		out = c.layoutBlockBox1(b, in)
		if !ask.reached {
			// The point was not met: keep the first pass's way of cutting.
			rewind()
			c.ell = &ellDirective{cont: b, off: true}
			out = c.layoutBlockBox1(b, in)
			if out.frag != nil && out.frag.cd().clampSet {
				out.frag.cdw().clampText = ask.text
			}
		}
		c.ell = saved
	}
	return out
}

func (c *layoutCtx) layoutBlockBox1(b *Box, in flowIn) blockOut {
	if b.Style.Clamp {
		c.clamped++
		defer func() { c.clamped-- }()
	}
	var bars barSet
	if c.barBox == b {
		bars = c.barSt
		c.barBox = nil
	}
	if b.Kind == BoxReplaced {
		return c.layoutReplacedBlock(b, in)
	}
	if c.isIsland(b) {
		return c.layoutIsland(b, in)
	}
	if isTableBox(b) {
		return c.layoutTable(b, in)
	}
	st := b.Style
	isRoot := b == c.p.rootBox
	bfcRoot := isBFCRoot(b, isRoot) || in.forceNewBFC
	e := resolveEdges(st, in.pctE())
	c.tableCellEdges(b, &e)
	if in.mtrim&sideTop != 0 {
		e.mt = 0
	}
	if in.mtrim&sideBottom != 0 {
		e.mb = 0
	}
	if in.mtrim&sideLeft != 0 {
		e.ml = 0
	}
	if in.mtrim&sideRight != 0 {
		e.mr = 0
	}
	qfill, quirkFill := c.quirksFill(b, &e, in)

	key := cacheKey{cbW: in.cbW, cbH: in.cbH, cbHDef: in.cbHDef, fixedW: in.fixedW, fixedH: in.fixedH, hasFixedW: in.hasFixedW, hasFixedH: in.hasFixedH, fixedHIndef: in.hasFixedH && in.fixedHIndef, fixedHGrid: in.hasFixedH && in.fixedHGrid, shrink: in.shrink, indef: in.cbWIndef, strut: in.strut, dir: in.dir, pctW: in.pct(), pctE: in.pctE(), bars: bars, autoH: in.autoH, first: in.first, mkA: in.mkA, mkD: in.mkD, trim: in.trim, mtrim: in.mtrim, sub: c.subSig(b), wa: parentWebkit(b), hg: c.hintGen, qfill: qfill, fl: c.frame.flow(), isl: c.islBox == b}
	key.newBFC, key.cbCell, key.semiStretch, key.hasPct, key.absPct, key.autoW = in.forceNewBFC, in.cbCell, in.semiStretch, in.hasPct, in.absPct, in.autoW
	key.absorbTop, key.adjFloats, key.ratioFromH, key.ratioFromW = in.absorbTop, in.adjFloats, in.ratioFromH, in.ratioFromW
	if in.hasPrevLine {
		key.hasPrev, key.prevRel = true, in.y-in.prevLine
	}
	// text-box-trim reaches the first and last lines of this box when it is
	// set here, or when an ancestor's reaches it and no border or padding of
	// this box lies between (CSS Inline 3 section 6.1). A box's own border
	// and padding never stop its own trim.
	lineTrim := st.TextBoxTrim
	if in.trim&TextBoxTrimStart != 0 && e.bt == 0 && e.pt == 0 {
		lineTrim |= TextBoxTrimStart
	}
	if in.trim&TextBoxTrimEnd != 0 && e.bb == 0 && e.pb == 0 {
		lineTrim |= TextBoxTrimEnd
	}
	wasClean := b.clean()
	if wasClean && c.inClamp == 0 && !c.balOn && (c.ell == nil || c.ell.cont != b) && (bfcRoot || len(in.bfc.floats) == 0) && st.Clear == ClearNone && len(c.fq) == 0 {
		for _, ca := range [2]*layoutCache{b.cache, b.cache2} {
			if ca != nil && ca.valid && ca.key == key {
				return c.replay(b, ca, in)
			}
		}
		for _, ca := range [2]*layoutCache{b.cache, b.cache2} {
			if ca != nil && ca.valid && c.heightReusable(b, ca, key, &in) {
				return c.replay(b, ca, in)
			}
		}
	}
	if st.Clamp {
		// What a clamp container holds is laid out again with an ellipsis, so
		// results cached for one layout do not serve the other.
		c.inClamp++
		defer func() { c.inClamp-- }()
	}
	if c.depth >= c.lim.MaxBoxDepth {
		c.p.limitHit("depth")
		return c.emptyBlock(b, in, &e)
	}
	c.work++
	if c.halt() {
		return c.emptyBlock(b, in, &e)
	}
	c.depth++
	defer func() { c.depth-- }()
	indefBefore, hUseBefore, zeroBefore, softBefore := c.indef, c.hUse, c.zeroPct, c.softPct
	var endY float64
	var endKind uint8
	// rowsPlain holds while every child is a block in flow with a fragment of
	// its own, which a later layout can carry over (see layout_rows.go).
	rowsPlain := false
	floatClip := false

	floatsBefore := len(in.bfc.floats)
	fqBefore, pullsBefore := len(c.fq), len(c.pulls)
	// Absolutely positioned boxes that this block leaves pending for an outer
	// containing block are recorded in its cache, so that reusing the cache
	// registers them again. They join one of three open levels: the innermost
	// (absolute boxes), the innermost that contains fixed boxes, or the
	// outermost (backdrops). A box that is itself a containing block still
	// lets fixed boxes through to those.
	outFrom := c.pendMark()
	cbForAbs := isRoot || isAbsContainingBlock(st)
	if cbForAbs {
		c.pend = append(c.pend, nil)
		c.pendFix = append(c.pendFix, isRoot || isFixedContainingBlock(st))
		defer func(prev *Box) { c.atomCB = prev }(c.atomCB)
		c.atomCB = nil
	}

	// Inline size.
	bw, ml, _ := c.resolveInlineSize(b, &e, &in, in.shrink)
	if !in.shrink && !in.forceNewBFC && !in.hasFixedW && !isRoot && !b.OutOfFlow && !e.mlAuto && !e.mrAuto {
		ml += justifySelfShift(st, in.cbW-bw-e.ml-e.mr, in.dir)
	}
	bx := in.cbX + ml
	if isRoot {
		bx = c.vl + ml
	}

	// Margins and position of the top border edge.
	mt := e.mt
	if in.absorbTop {
		mt = 0
	}
	s0 := in.strut.add(mt)
	topAdjoin := !bfcRoot && e.bt == 0 && e.pt == 0
	var cleared, clearRule, absorb, negClear bool
	var clearFy float64
	// What clearance on an ancestor absorbed includes the margins of the
	// first children that collapse with the ancestor's.
	absorbIn := in.absorbTop && topAdjoin
	by := 0.0
	byKnown := false
	var deferFlush bool
	trick := 0.0
	var deferAt float64
	if st.Clear != ClearNone {
		// Floats waiting for the top margin must be in place before the
		// clearance is measured.
		flushAt := in.y + s0.sum()
		// A float still waiting for its top edge is adjoining this block's
		// margin. Collapsing that margin must not pull the float down, so the
		// float stays where the margin chain starts and clearance, which may
		// be negative, puts this box just below it (CSS 2.2 section 8.3.1,
		// clearance; observed in browsers).
		adjFloat := false
		for _, q := range c.fq {
			if sd := q.box.Style.Float; sd == FloatLeft && (st.Clear == ClearLeft || st.Clear == ClearBoth) || sd == FloatRight && (st.Clear == ClearRight || st.Clear == ClearBoth) {
				adjFloat = true
				break
			}
		}
		if adjFloat {
			flushAt = in.y + in.strut.sum()
		} else if in.adjFloats && !math.IsInf(in.bfc.clearY(st.Clear), -1) {
			adjFloat = true
		} else if len(c.fq) > 0 && topAdjoin {
			// Waiting floats sit where the box's margin chain starts when the
			// box is then moved by clearance rather than by that margin.
			if p1 := in.y + in.strut.sum(); in.y+c.chainStrut(b, s0, bw-e.bpH(), in.bfc, in.y).sum() <= p1 {
				flushAt = p1
			}
		}
		// Floats this box does not clear need not be placed before the
		// clearance is measured; they wait to learn whether clearance keeps
		// the margins from collapsing with the container's.
		deferFlush, deferAt = !adjFloat && !in.adjFloats && len(c.fq) > 0, flushAt
		if !deferFlush {
			c.flushFloats(flushAt)
		}
		if fy := in.bfc.clearY(st.Clear); !math.IsInf(fy, -1) {
			clearRule = true
			clearFy = fy
			hyp := in.y + s0.sum()
			if topAdjoin {
				// The margins of first children that collapse with this one
				// count toward the position clearance is measured from.
				hyp = in.y + c.chainStrut(b, s0, bw-e.bpH(), in.bfc, in.y).sum()
			}
			if adjFloat && fy > in.y+in.strut.sum()-1e-9 {
				// Clearance absorbs the margin whatever its size.
				negClear = true
				hyp = math.Min(hyp, fy-1e-9)
			}
			if fy > hyp || e.mt != 0 || true {
				// Clearance makes the margin not collapse with the content
				// (CSS 2.2 section 8.3.1); the box goes below the floats.
				if fy > hyp {
					by = fy
					absorb = topAdjoin
					byKnown, cleared, topAdjoin = true, true, false
				} else if len(in.bfc.floats) > 0 && len(b.Children) == 0 {
					// An empty box with floats on its side does not let the margin
					// before it collapse with the one after it, even when clearance
					// is not needed (observed in browsers).
					topAdjoin = false
				}
			}
		}
	}
	if deferFlush {
		// Clearance puts the margin chain's end below the floats and the
		// margins no longer collapse with the container's, so floats waiting
		// for the chain's start sit there (CSS 2.2 section 8.3.1).
		if cleared {
			c.flushFloats(in.y + in.strut.sum())
		} else {
			c.flushFloats(deferAt)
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
	ovx, ovy := st.OverflowX, st.OverflowY
	if b.ovProp {
		ovx, ovy = OverflowVisible, OverflowVisible
	}
	if c.sizeContainedListbox(b) {
		// A listbox with size containment is sized and scrolls as if it had
		// no options (CSS Containment 2 section 3.1), so its options are
		// clipped and give it no scrollbars.
		ovx, ovy = OverflowClip, OverflowClip
	}
	if st.Contain&ContainPaint != 0 {
		// CSS Containment 2 section 3.3: the contents of a box with paint
		// containment are clipped to its overflow clip edge, as with
		// overflow: clip.
		if ovx == OverflowVisible {
			ovx = OverflowClip
		}
		if ovy == OverflowVisible {
			ovy = OverflowClip
		}
	}
	room := barRoomFor(st, ovy, bars, c.p.opts.Scrollbars)
	if cc := c.p.control(b.Node); cc != nil && cc.kind == ckSelectMenu && b.Kind == BoxBlock && !c.p.appearanceNone(b.Node) {
		// The label of a drop-down sits in an inner block with four pixels of
		// padding before it (observed in browsers); the arrow takes the room
		// on the other side.
		if st.Direction == DirectionRTL {
			room.r += selectLabelInset
		} else {
			room.l += selectLabelInset
		}
	}
	contentW := math.Max(0, bw-e.bpH()-room.l-room.r)
	// The rendered legend of a fieldset sits in the block-start border and
	// pushes the content down when it is taller than the border (HTML
	// Standard section 15.5.12, the fieldset and legend elements).
	var legend *Box
	var legendFrag *Fragment
	var legendX, legendY, legendOver, legendExtra float64
	if c.p.tree.Tag(b.Node) == "fieldset" {
		if legend = renderedLegend(b, c.p.tree); legend != nil {
			le := resolveEdges(legend.Style, contentW)
			lo := c.layoutBlock(legend, flowIn{bfc: &bfcState{}, cbX: 0, cbW: contentW, cbH: 0, shrink: true, dir: st.Direction})
			legendFrag = lo.frag
			// The legend's block-start margin does not move it: browsers
			// seat its border box at the top of the fieldset and count only
			// the margin below it.
			lh := legendFrag.H + le.mb
			if st.Direction == DirectionRTL {
				legendX = contentW - legendFrag.W - le.mr
			} else {
				legendX = le.ml
			}
			// The align attribute sets the legend's inline position (HTML
			// Standard section 15.3.13, legend[align]).
			if a, _ := c.p.tree.Attr(legend.Node, "align"); a != "" {
				switch asciiLower(a) {
				case "left":
					legendX = le.ml
				case "right":
					legendX = contentW - legendFrag.W - le.mr
				case "center":
					legendX = (contentW-legendFrag.W-le.ml-le.mr)/2 + le.ml
				}
			}
			legendY = 0
			if lh < e.bt {
				legendY += (e.bt - lh) / 2
			} else {
				if _, cih := c.containIntrinsic(b); st.Contain&ContainSize != 0 && cih == 0 && (e.bt == 0 || st.Height.IsAuto() || st.Height.Kind == LengthPx && st.Height.Px < lh-e.bt) {
					// Under size containment the legend still pushes the
					// content down, but adds nothing to the size: the fieldset
					// is sized as if it had no contents (CSS Containment 2
					// section 3.1). Observed behaviour: a fieldset that has a
					// block-start border and a height of its own keeps the
					// legend inside that border, as it would without containment, unless that height is smaller than
					// what the legend adds.
					legendOver = lh - e.bt
				}
				legendExtra = lh - e.bt
				e.bt = lh
			}
		}
	}
	// The laid out box of an outside marker, made once when the first line or
	// the marker itself needs it.
	var mkBox *Fragment
	mkDone := false
	if bfcRoot {
		cbfc = c.p.fpool.getBFC()
		originX, originY = -(e.bl + e.pl), -(e.bt + e.pt)
		cx0, cy = room.l, 0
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
	strutInit := strut
	// margin-trim: the box's own value trims its first and last in-flow
	// children whatever lies between; one passed down from an ancestor
	// reaches only the children whose margins collapse with this box's own
	// (CSS Box 4 section 3.3.1).
	ownTrim := st.MarginTrim.sides(st)
	trimTop := ownTrim&sideTop != 0 || in.mtrim&sideTop != 0 && topAdjoin
	trimBottom := ownTrim&sideBottom != 0 || in.mtrim&sideBottom != 0 && !bfcRoot && e.bb == 0 && e.pb == 0

	hSpec, hDef := c.heightSpec(b, &e, &in)
	if !hDef && st.Contain&ContainSize != 0 && b.Kind != BoxReplaced && !isTableBox(b) {
		// An automatic height under size containment is the height of an empty
		// box (CSS Containment 2 section 3.1), or contain-intrinsic-height
		// when one is set (CSS Sizing 4 section 5.2).
		// The scrollbar gutters of a scroll container are part of the empty
		// box (CSS Overflow 3 section 3.4).
		_, cih := c.containIntrinsic(b)
		hSpec, hDef = cih+room.bottom, true
		if cih == 0 && st.IsGridContainer() && b.Kind == BoxBlock && !c.frame.Vertical() {
			hSpec += c.emptyGridHeight(b, contentW)
		}
	}
	aspectH, aspectCalcMin := false, false
	measuring := in.autoH && !in.hasFixedH
	if !hDef && st.AspectRatio > 0 && (st.Height.Kind == LengthAuto || st.Height.Kind == LengthCalcSize || st.Height.HasPercent() || st.Height.Kind == LengthMinContent || st.Height.Kind == LengthMaxContent || st.Height.Kind == LengthFitContent || in.autoH) && !in.hasFixedH {
		// aspect-ratio supplies the height when the width is definite (CSS
		// Sizing 4 section 5.1).
		// The ratio relates the box with its scrollbar gutters, which are
		// part of the content box (CSS Overflow 3 section 3.4).
		hSpec, hDef = contentFromAspect(st, contentW+room.l+room.r, &e), true
		if st.Height.Kind == LengthCalcSize && st.Height.basis != nil {
			// The ratio gives the automatic height calc-size() starts from.
			size := hSpec
			if st.BoxSizing == BoxSizingBorder {
				size += e.bpV()
			}
			hSpec = contentFromSpecified(st.Height.calcSizeValue(size, in.cbH), st, e.bpV())
		}
		aspectH = st.MinHeight.Kind == LengthAuto && ovx == OverflowVisible && ovy == OverflowVisible
		aspectCalcMin = isCalcSizeAuto(st.MinHeight) && ovx == OverflowVisible && ovy == OverflowVisible
	}
	minH, maxH := c.heightLimits(b, &e, &in)
	minH0 := minH
	if quirkFill && !hDef {
		minH = math.Max(minH, qfill-e.bpV())
	}
	if measuring {
		// A flex base size ignores the minimum and maximum heights (CSS
		// Flexbox 1 section 9.2 step 3).
		minH, maxH = 0, math.Inf(1)
	}
	// A box with a preferred ratio takes the block size its ratio gives for a
	// content keyword on the minimum height (CSS Sizing 4 section 5.1).
	minContentH := (st.MinHeight.Kind == LengthMinContent || st.MinHeight.Kind == LengthMaxContent || st.MinHeight.Kind == LengthFitContent) && st.AspectRatio == 0
	maxContentH := st.MaxHeight.Kind == LengthMinContent || st.MaxHeight.Kind == LengthMaxContent || st.MaxHeight.Kind == LengthFitContent

	// Containing block of the children for percentage heights.
	childCBH, childCBHDef := 0.0, false
	if hDef {
		childCBH, childCBHDef = math.Max(0, clampSize(hSpec, minH, maxH)-room.bottom), true
	} else if st.Display == DisplayTableCell && st.Height.Kind == LengthPx && c.inCols == 0 {
		// Percentage heights inside a cell with a specified height resolve
		// against it, though the cell may still grow (observed in browsers).
		// A cell cut into columns does not give them that basis: the pieces
		// keep the cell's own height.
		childCBH, childCBHDef = math.Max(0, contentFromSpecified(st.Height.Px, st, e.bpV())-room.bottom), true
	} else if b.Anonymous && st.Display == DisplayBlock && !b.Atomic && !isRoot {
		// Anonymous blocks are ignored when resolving percentages: the
		// closest non-anonymous ancestor's height is used (CSS 2.2 section
		// 10.5 and the containing-block rules of section 10.1).
		childCBH, childCBHDef = in.cbH, in.cbHDef
	} else if c.p.quirks && !isRoot && !b.OutOfFlow || c.p.quirks && b.OutOfFlow && st.Float != FloatNone {
		// Quirks mode: a percentage height looks past block containers whose
		// height is auto to the nearest one that has a height, so the
		// offer of the parent is passed on (Quirks Mode Standard section
		// 3.5). Cells, flex and grid containers and positioned boxes keep
		// their own answer.
		switch st.Display {
		case DisplayBlock, DisplayFlowRoot, DisplayListItem, DisplayInlineBlock:
			// A child of a table cell does not pass the cell's height on.
			if st.Position != PositionAbsolute && st.Position != PositionFixed && !in.cbCell {
				childCBH, childCBHDef = in.cbH, in.cbHDef
			}
		}
	} else if isRoot {
		childCBH, childCBHDef = c.vh-e.bpV(), false
	}
	if isRoot && !hDef || in.hasFixedH && in.fixedHIndef {
		childCBHDef = false
	}
	if quirkFill && !hDef {
		// In quirks mode the automatic height of html and body is definite:
		// they fill the viewport (HTML Standard section 15.3.1, "the html
		// and body elements fill the viewport", and the Quirks Mode
		// Standard's percentage height calculation).
		childCBH, childCBHDef = math.Max(0, qfill-e.bpV()), true
	}

	hasContent := false
	var firstBase, lastBase, inlBase float64
	haveInl := false
	haveBase := false
	cursor := cy
	var startOfFlow float64 = cy

	boxFrag := c.p.fpool.newFrag()
	boxFrag.Kind, boxFrag.Node, boxFrag.Box = FragBox, b.Node, b
	c.p.fpool.reserveKids(boxFrag, len(b.Children))
	holderPend := func(pb *Box, x, y float64, fixed bool) {
		list := c.pend
		idx := c.pendIndex(fixed)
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
		rtl    bool
		cb     *Box
		sx, sy staticAlign
		ga     *gridAbs
	}
	var deferred []deferredPos
	var splits []splitPt // inline boxes the blocks laid out so far split
	splitUsed := false
	var unplaced []int // deferred boxes whose static position waits for this box's top edge

	childDir := st.Direction
	if cc := c.p.control(b.Node); cc != nil && cc.dt != nil {
		// The fields of a date or time face run left to right from the start
		// of the editing area, whatever the control's direction (observed in
		// browsers).
		childDir = DirectionLTR
	}
	inlineMode := hasInlineContent(b) && !st.IsGridContainer()

	if multicolApplies(b) {
		avail := math.Inf(1)
		if hDef {
			avail = clampSize(hSpec, minH, maxH)
		} else if !math.IsInf(maxH, 1) {
			avail = maxH
		}
		res := c.layoutMulticol(b, boxFrag, &e, contentW, avail, hDef, childDir, cy)
		c.p.fpool.addKids(boxFrag, res.kids)
		cursor = cy + res.height
		hasContent = res.any
		// The baseline of the container is that of the first column with a
		// line, the last baseline that of the last such column (CSS Align 3
		// section 9.1, applied to fragmentation containers; observed in
		// browsers).
		first, last, ok := multicolBaselines(res.kids)
		if !ok && res.hasBase {
			first, last, ok = res.base0, res.base1, true
		}
		if ok {
			firstBase, lastBase, haveBase = first+(cy-originY), last+(cy-originY), true
		}
	} else if inlineMode {
		// Lines resolve the strut: the first line starts at the collapsed
		// margin position.
		top := cursor + strut.sum()
		wasUnknown, cursor0, strut0 := !byKnown, cursor, strut
		nfl := len(cbfc.floats)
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
		if !mkDone {
			mkDone, mkBox = true, c.layoutMarkerBox(b)
		}
		mkA, mkD := c.markerLineExtent(b, mkBox)
		mkA, mkD = math.Max(mkA, in.mkA), math.Max(mkD, in.mkD)
		absorb := 0.0
		if wasUnknown && e.bt+e.pt == 0 {
			absorb = strut.sum()
			// Annotations and marks over the first line may also reach into the
			// space between the last line above and this block, one pixel past
			// it (observed in browsers; CSS Ruby 1 section 4.1 leaves it open).
			if in.hasPrevLine && top-in.prevLine >= 0 {
				absorb = math.Max(absorb, top-in.prevLine+1)
			}
		}
		strut = marginStrut{}
		kids0 := len(boxFrag.Children)
		res := c.layoutInline(b, inlineIn{absorb: absorb, bfc: cbfc, x: cx0, w: contentW, y: top, dir: childDir, cbH: childCBH, cbHDef: childCBHDef, holder: boxFrag, originX: originX, originY: originY, pendIdx: len(c.pend) - 1, first: firstOf(st, in.first), trim: lineTrim, markerA: mkA, markerD: mkD})
		// Floats and out-of-flow boxes make no line, so a box with only a
		// line of no height and such boxes still collapses through (CSS 2.2
		// section 8.3.1).
		nLines := 0
		for _, k := range res.lines {
			if k.Kind == FragBox && k.Box != nil && k.Box.OutOfFlow {
				continue
			}
			nLines++
		}
		c.p.fpool.addKids(boxFrag, res.lines)
		c.p.fpool.putKids(res.lines)
		cursor = top + res.height
		// Lines of no height (an empty inline box alone) leave the block empty
		// for margin collapsing (CSS 2.2 section 8.3.1).
		// A box holding nothing but several floats still keeps its margins
		// from collapsing through it (observed in browsers).
		onlyFloats := nLines == 0 && len(res.lines) > 1
		if nLines > 0 && (res.height > 0 || nLines > 1 || res.edges || res.text) || onlyFloats {
			hasContent = true
			endY, endKind = cursor, endLine
			if res.hasBase {
				firstBase, lastBase, haveBase = res.firstBase+(top-originY), res.lastBase+(top-originY), true
			}
		}
		for _, p := range res.abs {
			dp := deferredPos{box: p.box, x: p.x, y: p.y, fixed: p.fixed, rtl: p.rtl, cb: p.cb}
			if p.box.Parent == b {
				dp.ga = blockStaticAlign(st, p.box)
			}
			deferred = append(deferred, dp)
		}
		if wasUnknown && !hasContent && topAdjoin && !bfcRoot {
			// An empty line leaves the block empty: its margins stay open
			// to collapse through it, as for a block without inline content.
			byKnown, strut, cursor = false, strut0, cursor0
			cy = in.y
			if len(cbfc.floats) > nfl && !c.frame.Vertical() {
				// A box that makes a formatting context may still pull these
				// floats along with its own margin (see pullShifted).
				rec := pullRec{holder: boxFrag, bfc: cbfc, k0: nfl, k1: len(cbfc.floats)}
				for _, k := range boxFrag.Children[kids0:] {
					if k.Kind == FragBox && k.Box != nil && k.Box.OutOfFlow && k.Box.Style.Float != FloatNone {
						rec.kids = append(rec.kids, k)
					}
				}
				c.pulls = append(c.pulls, rec)
			}
			if end := in.y + strut0.add(e.mb).sum(); end > by && len(cbfc.floats) > nfl && !c.frame.Vertical() {
				// Floats that were set while the first line was assumed sit
				// where the collapsed margin ends, as when they are queued
				// (CSS 2.2 section 8.3.1; observed in browsers).
				d := end - by
				for k := nfl; k < len(cbfc.floats); k++ {
					cbfc.floats[k].move(0, d)
				}
				for _, k := range boxFrag.Children {
					if k.Kind == FragBox && k.Box != nil && k.Box.OutOfFlow && k.Box.Style.Float != FloatNone {
						k.absY += d
					}
				}
			}
		}
	} else if st.IsFlexContainer() {
		if aspectH && hDef {
			// The automatic minimum height of a box with a ratio is its
			// content height, which a flex container only knows by laying
			// its items out at an automatic height (CSS Sizing 4 section 5.1).
			if !c.flexAxesOf(st).row && st.Flex.Wrap != FlexWrapNowrap {
				// A multi-line column container can break into as many
				// columns as it needs, so its minimum block size is the
				// tallest of them, which is how far the items reach when
				// laid out at the height the ratio gives (CSS Flexbox 1
				// section 9.9.1).
				probe := c.layoutFlex(b, flexIn{contentW: contentW, hDef: true, h: hSpec, minH: minH, maxH: maxH, cbH: childCBH, cbHDef: childCBHDef, dir: childDir})
				for _, k := range probe.kids {
					hSpec = math.Max(hSpec, k.Y+k.H)
				}
			} else {
				probe := c.layoutFlex(b, flexIn{contentW: contentW, minH: minH, maxH: maxH, cbH: childCBH, cbHDef: childCBHDef, dir: childDir})
				hSpec = math.Max(hSpec, probe.height)
			}
		}
		if (minContentH || maxContentH) && hDef {
			// A content keyword on the minimum or maximum height names the
			// height the items give at an automatic height (CSS Sizing 3
			// section 5.1).
			probe := c.layoutFlex(b, flexIn{contentW: contentW, minH: minH, maxH: maxH, cbH: childCBH, cbHDef: childCBHDef, dir: childDir})
			if minContentH {
				hSpec = math.Max(hSpec, probe.height)
			}
			if maxContentH {
				hSpec = math.Min(hSpec, probe.height)
			}
		}
		calcFlexH := false
		if !hDef && !b.OutOfFlow && st.Height.Kind == LengthCalcSize && st.Height.basis != nil && !c.flexAxesOf(st).row {
			switch st.Height.basis.Kind {
			case LengthAuto, LengthMinContent, LengthMaxContent, LengthFitContent:
				// The lines are collected as if the height were indefinite, then
				// the height calc-size() gives from the content is the main size
				// the items flex in (CSS Flexbox 1 section 9.2, CSS Values 5
				// section 10.1).
				probe := c.layoutFlex(b, flexIn{contentW: contentW, minH: minH, maxH: maxH, cbH: childCBH, cbHDef: childCBHDef, dir: childDir})
				size := probe.height
				if st.BoxSizing == BoxSizingBorder {
					size += e.bpV()
				}
				hSpec, hDef = contentFromSpecified(st.Height.calcSizeValue(size, in.cbH), st, e.bpV()), true
				calcFlexH = true
			}
		}
		// A horizontal scrollbar takes its room from the padding box, so the
		// items flex in what is left (CSS Overflow 3 section 3.4).
		fh, fminH, fmaxH := clampSize(hSpec, minH, maxH), minH, maxH
		if room.bottom > 0 {
			fh, fminH, fmaxH = math.Max(0, fh-room.bottom), math.Max(0, fminH-room.bottom), math.Max(0, fmaxH-room.bottom)
		}
		fo := c.layoutFlex(b, flexIn{contentW: contentW, hDef: hDef, h: fh, minH: fminH, maxH: fmaxH,
			cbH: childCBH, cbHDef: childCBHDef, dir: childDir, linesIndef: calcFlexH})
		c.p.fpool.addKids(boxFrag, fo.kids)
		cursor = cy + fo.height
		hasContent = len(fo.kids) > 0 || fo.height > 0
		if fo.hasBase {
			firstBase, lastBase, haveBase = fo.first-originY, fo.last-originY, true
		}
		for _, a := range fo.abs {
			deferred = append(deferred, deferredPos{box: a.box, x: cx0 + a.x, y: cy + a.y, fixed: a.box.Style.Position == PositionFixed, sx: a.sx, sy: a.sy})
		}
	} else if st.IsGridContainer() {
		if !byKnown {
			by = cursor + strut.sum()
			byKnown = true
			c.flushFloats(by)
			originY = by
			cy = by + e.bt + e.pt
			cursor = cy
		}
		strut = marginStrut{}
		gh, ghDef := 0.0, hDef
		gminH, gmaxH := minH, maxH
		if hDef {
			// A horizontal scrollbar takes room from the tracks' height.
			gh = math.Max(0, clampSize(hSpec, minH, maxH)-room.bottom)
			gminH, gmaxH = math.Max(0, minH-room.bottom), maxH-room.bottom
		}
		if aspectH && hDef {
			probe := c.layoutGrid(b, gridIn{contentW: contentW, minH: gminH, maxH: gmaxH, dir: childDir})
			gh = math.Max(gh, probe.height)
		}
		if (minContentH || maxContentH) && hDef {
			// As for flex containers: the keyword names the content height.
			probe := c.layoutGrid(b, gridIn{contentW: contentW, minH: gminH, maxH: gmaxH, dir: childDir})
			if minContentH {
				gh = math.Max(gh, probe.height)
			}
			if maxContentH {
				gh = math.Min(gh, probe.height)
			}
		}
		go_ := c.layoutGrid(b, gridIn{contentW: contentW, hDef: ghDef, h: gh, minH: gminH, maxH: gmaxH, dir: childDir})
		if room.l != 0 {
			// A scrollbar on the left (right-to-left) pushes the tracks right.
			for _, k := range go_.kids {
				k.absX += room.l
			}
		}
		c.p.fpool.addKids(boxFrag, go_.kids)
		cursor = cy + go_.height
		if aspectH {
			// The automatic minimum height of a box with a ratio is its
			// content height, which for a grid is where its tracks end.
			cursor = math.Max(cursor, cy+b.cd().gridSpan[gRow])
		}
		hasContent = true
		if go_.hasBase {
			firstBase, lastBase, haveBase = go_.first+(cy-originY), go_.last+(cy-originY), true
			if go_.hasInl {
				inlBase, haveInl = go_.inl+(cy-originY), true
			}
		}
		for i := range go_.abs {
			a := &go_.abs[i]
			deferred = append(deferred, deferredPos{box: a.box, x: cx0, y: cy, fixed: a.box.Style.Position == PositionFixed, rtl: childDir == DirectionRTL, ga: a})
		}
	} else {
		blockFirst := firstOf(st, in.first)
		firstGiven := blockFirst == (firstStyles{})
		fin := floatIn{bfc: cbfc, cbL: cx0, cbR: cx0 + contentW, cbW: contentW, dir: childDir, cbH: childCBH, cbHDef: childCBHDef}
		firstFlow, lastFlow := -1, -1
		tailFrom, beforeTail := len(b.Children), -1
		if lineTrim != 0 || trimTop || trimBottom {
			for k, ch := range b.Children {
				if ch.Style.Display != DisplayNone && ch != legend && !ch.OutOfFlow && !blankBlock(ch, 0) {
					if firstFlow < 0 {
						firstFlow = k
					}
					lastFlow = k
				}
			}
		}
		if trimBottom && lastFlow >= 0 {
			// The last children that collapse through themselves share their
			// margins with the last box that has a height, and all go.
			tailFrom = lastFlow + 1
			for k := lastFlow; k >= 0; k-- {
				ch := b.Children[k]
				if ch.Style.Display == DisplayNone || ch == legend || ch.OutOfFlow || blankBlock(ch, 0) {
					continue
				}
				if !c.collapsesThrough(ch) {
					beforeTail = k
					break
				}
				tailFrom = k
			}
		}
		breaksAfter := false
		var prevFlow *Box
		adjFl := false
		pl0 := len(c.pulls)
		var rp, rp0 *rowPlan
		rowsPlain = len(b.Children) >= minWindowKids
		if rowsPlain && firstGiven && c.p.paged == nil && lineTrim == 0 && !trimTop && !trimBottom && legend == nil && c.ell == nil && !st.Clamp &&
			len(cbfc.floats) == 0 && len(c.fq) == 0 && len(c.pulls) == 0 && b.cd().marker == nil {
			rp = c.planRows(b, &key, &in)
			rp0 = rp
		}
		for ci := 0; ci < len(b.Children); ci++ {
			ch := b.Children[ci]
			if rp != nil {
				if ci == 1 && rp.skipTo > 1 {
					if c.carryPrefix(rp, b, boxFrag, originY, byKnown && hasContent && haveBase && len(deferred) == 0 && len(unplaced) == 0 && len(cbfc.floats) == 0, &cursor, &strut, &lastBase, &prevFlow) {
						ci = rp.skipTo
						if ci >= len(b.Children) {
							break
						}
						ch = b.Children[ci]
					} else {
						rp = nil
					}
				}
			}
			if rp != nil && rp.tail < len(b.Children) {
				if ci == rp.tail && !rp.have {
					if !rp.begin(ch) {
						rp = nil
					}
				} else if ci == rp.tail+1 && rp.have {
					if c.carryTail(rp, b, boxFrag, originY, hasContent, &cursor, &strut, &lastBase) {
						break
					}
					rp = nil
				}
			}
			if ch.Style.Display == DisplayNone || ch == legend {
				rowsPlain = false
				continue
			}
			if d := c.ell; d != nil && d.reached && !(ch.OutOfFlow && ch.Style.Float == FloatNone) {
				rowsPlain = false
				// Past a line-clamp container's clamp point nothing in flow is
				// laid out. A positioned box inside it whose containing block lies
				// outside stays, as it is not visually suppressed with the
				// content (CSS Overflow 4 section 5.3.1).
				for _, ab := range clampedAbs(ch, nil) {
					deferred = append(deferred, deferredPos{box: ab, x: cx0, y: cursor + strut.sum(), fixed: ab.Style.Position == PositionFixed, rtl: childDir == DirectionRTL})
				}
				continue
			}
			if ch.OutOfFlow {
				rowsPlain = false
				if ch.Style.Float != FloatNone {
					// A float before the first resolved position waits for the
					// collapsed margin there; later floats sit at the current
					// position, margins not resolved (CSS 2.2 section 9.5.1).
					if !byKnown {
						c.fq = append(c.fq, queuedFloat{box: ch, in: fin, holder: boxFrag})
					} else {
						c.placeFloat(boxFrag, ch, fin, cursor+strut.sum())
					}
				} else {
					// The static position starts at the containing block's
					// inline-start edge (CSS 2.2 section 10.3.7).
					sx := cx0
					if childDir == DirectionRTL {
						sx = cx0 + contentW
					}
					{
						if ch.Style.OriginalInline || ch.Style.Display.IsInlineLevel() {
							// Written as an inline box, its static position is
							// where an empty line puts it.
							// Floats beside that line narrow it (CSS 2.2 section 9.5).
							l, r := cx0, cx0+contentW
							if len(cbfc.floats) > 0 {
								ay := cursor + strut.sum()
								l, r = cbfc.edges(l, r, ay, ay+math.Max(lineHeightOf(st, c.metricsFor(st)), 1))
							}
							sx = emptyLineAlignX(st, childDir == DirectionRTL, l, r-l)
						}
					}
					dp := deferredPos{box: ch, x: sx, y: cursor + strut.sum(), fixed: ch.Style.Position == PositionFixed, rtl: childDir == DirectionRTL, ga: blockStaticAlign(st, ch)}
					deferred = append(deferred, dp)
					if !byKnown && !ch.Style.OriginalInline && !ch.Style.Display.IsInlineLevel() {
						// The margins still open above it settle later: its
						// static position follows the top edge they give this box
						// (CSS 2.2 section 10.6.4).
						unplaced = append(unplaced, len(deferred)-1)
					}
				}
				continue
			}
			if c.p.paged != nil && hasContent && (breaksAfter || isForcedBreak(ch.Style.BreakBefore, FragmentPages) ||
				prevFlow != nil && c.p.paged.pageName != nil && c.p.paged.pageName(prevFlow) != c.p.paged.pageName(ch)) {
				// A forced page break ends the page its floats are on: they do
				// not push what starts the next page aside (CSS Fragmentation 3
				// section 3.2; observed in browsers).
				if len(c.fq) > 0 {
					c.flushFloats(cursor + strut.sum())
				}
				cbfc.floats = cbfc.floats[:0]
			}
			breaksAfter, prevFlow = isForcedBreak(ch.Style.BreakAfter, FragmentPages), ch
			sa := cursor
			pushed := false
			var pushedAt float64
			// A block that makes a formatting context beside floats must
			// not overlap them (CSS 2.2 section 9.5).
			cin := flowIn{bfc: cbfc, cbX: cx0, cbW: contentW, cbH: childCBH, cbHDef: childCBHDef, cbCell: st.Display == DisplayTableCell, y: sa, strut: strut, dir: childDir, prevLine: c.lastLine, hasPrevLine: c.hasLastLine}
			if !haveBase {
				// The first line below this item is the one an outside
				// marker sits in, and it takes the marker's extent.
				cin.mkA, cin.mkD = in.mkA, in.mkD
				if b.cd().marker != nil {
					if !mkDone {
						mkDone, mkBox = true, c.layoutMarkerBox(b)
					}
					// Only the part above the baseline reaches into a line of
					// a block child: the marker sits on that baseline and
					// does not stretch the line below it.
					a, _ := c.markerLineExtent(b, mkBox)
					cin.mkA = math.Max(a, cin.mkA)
				}
			}
			if (absorb || absorbIn && resolveEdges(ch.Style, contentW).mt >= 0) && !hasContent {
				// Clearance placed this box; the first child's top margin that
				// would have collapsed with it was already counted.
				cin.absorbTop = true
			}
			if !firstGiven && !c.holdsOnlyMarker(ch) {
				// A form control's text is not part of the formatted lines
				// ::first-line and ::first-letter look at, so they go no
				// further than the control.
				if !c.isFormControl(ch) {
					cin.first = blockFirst
				}
				firstGiven = true
			}
			// Children before the first one that has a height collapse their
			// margins with it, so they lose theirs too.
			if trimTop && !hasContent && ci >= firstFlow {
				cin.mtrim |= sideTop
			}
			if trimBottom && (ci == lastFlow || ci == beforeTail) {
				cin.mtrim |= sideBottom
			}
			if trimBottom && ci >= tailFrom {
				cin.mtrim |= sideTop | sideBottom
			}
			if lineTrim != 0 {
				if ci == firstFlow {
					cin.trim |= lineTrim & TextBoxTrimStart
				}
				if ci == lastFlow {
					cin.trim |= lineTrim & TextBoxTrimEnd
				}
			}
			if (isBFCRoot(ch, false) || ch.Kind == BoxReplaced || c.isIsland(ch)) && !ch.OutOfFlow {
				if len(c.pulls) > pl0 && ch.Style.Clear == ClearNone {
					c.pullShifted(ch, cin, cursor+strut.add(resolveEdges(ch.Style, contentW).mt).sum(), pl0)
				}
				if len(c.fq) > 0 {
					ce := resolveEdges(ch.Style, contentW)
					at := cursor + strut.add(ce.mt).sum()
					for _, q := range c.fq {
						if sd := q.box.Style.Float; sd == FloatLeft && (ch.Style.Clear == ClearLeft || ch.Style.Clear == ClearBoth) || sd == FloatRight && (ch.Style.Clear == ClearRight || ch.Style.Clear == ClearBoth) {
							// A float this box clears stays where the margin chain
							// starts rather than moving with this box's margin.
							at = cursor + strut.sum()
							adjFl = true
							break
						}
					}
					pulled := false
					if !adjFl {
						pulled = c.pullFloatsBeside(ch, cin, at)
					}
					if !pulled {
						c.flushFloats(at)
					}
				}
				if len(cbfc.floats) > 0 {
					moved := c.avoidFloats(ch, cin)
					if moved.y != cin.y && ch.Style.Clear == ClearNone {
						// Floats push the box down, not its margins, so the
						// edge it shares with this box stays where they put it
						// (CSS 2.2 section 9.5).
						pushedAt = cursor + strut.add(resolveEdges(ch.Style, contentW).mt).sum()
						pushed = true
					}
					cin = moved
				}
			}
			candidateBy := cursor + strut.sum()
			cin.adjFloats = adjFl
			nfl0 := len(cbfc.floats)
			cin.split = splits
			out := c.layoutBlock(ch, cin)
			if rp != nil && ci == rp.tail {
				rp.out = out
			}
			if rowsPlain && !c.rowCarriable(ch, &out) {
				rowsPlain = false
			}
			for _, n := range ch.cd().around {
				seen := false
				for _, sp := range splits {
					seen = seen || sp.node == n
				}
				if !seen && len(splits) < 64 {
					splits = append(splits, splitPt{n, out.x, out.topY})
				}
			}
			if d := c.ell; d != nil && d.leaf == ch {
				d.reached = true
			}
			adjFl = out.through && (adjFl || len(cbfc.floats) > nfl0)
			trick = 0
			if out.cleared && !out.through && out.topY > out.botY {
				// An empty cleared child reports the top margin edge as its
				// bottom (see below); how far that is above its border edge.
				trick = out.topY - out.botY
			}
			if !out.through && len(c.pulls) > pl0 {
				c.pulls = c.pulls[:pl0]
			}
			out.frag.absX, out.frag.absY = out.x, out.topY
			if rel := ch.Style.Position; rel == PositionRelative || rel == PositionSticky {
				// applied when converting offsets below
			}
			c.p.fpool.addKid(boxFrag, out.frag)
			if out.through {
				strut = out.endStrut
				if trimTop && !hasContent && ci >= firstFlow {
					strut = strutInit
				}
				continue
			}
			if !byKnown {
				if out.cleared {
					by = candidateBy
				} else if pushed {
					by = pushedAt
				} else {
					by = out.topY
				}
				byKnown = true
				for _, di := range unplaced {
					deferred[di].y = by
				}
				unplaced = nil
				originY = by
				if !bfcRoot {
					cy = by + e.bt + e.pt
				}
			}
			hasContent = true
			cursor = out.botY
			strut = out.endStrut
			// A box of the other writing mode has no baseline in this axis
			// to offer its container (CSS Writing Modes 4 section 4.1; CSS
			// Align 3 section 9.1).
			if fb := out.frag; fb.hasBase && !c.isIsland(ch) {
				if !haveBase {
					firstBase = out.topY - originY + fb.baseline
					haveBase = true
				}
				lastBase = out.topY - originY + fb.lastBase
			}
			_ = sa
		}
		if rp0 != nil {
			c.putRowPlan(rp0)
		}
	}
	if trimBottom {
		// What collapsed with the last child's bottom margin goes with it;
		// the margins that were open above all content stay (they belong to
		// the box itself).
		if hasContent {
			strut = marginStrut{}
		} else {
			strut = strutInit
		}
	}
	if trick > 0 && hasContent {
		// As the last child it ends the box at its own border edge; only the
		// margin beyond its top margin goes on to collapse with the box's
		// bottom margin.
		cursor += trick
		strut = marginStrut{}.add(math.Max(strut.sum()-trick, 0))
	}
	if st.Clamp && !inlineModeVertical(st) && c.clampable(b) && !multicolApplies(b) {
		second := c.ell != nil && c.ell.cont == b
		if second && !c.ell.off {
			// Laid out up to the clamp point already. Floats that reach past the
			// content edge are clipped to it (CSS Overflow 4 section 5.3.1).
			boxFrag.cdw().clampSet = len(cbfc.floats) > 0
			if lineTrim&TextBoxTrimEnd != 0 {
				// The last line shown ends the block, so it is where the end is
				// trimmed even in a nested block that is not the last child (CSS
				// Inline 3 section 6.1). A line the trim already reached leaves the
				// content end above the line's bottom, and nothing more is cut.
				if d, ok := st.TextBoxEdge.under(c.metricsFor(st)); ok {
					ctop := cy
					if bfcRoot {
						ctop = 0
					}
					pts := c.clampPoints(boxFrag, b, ctop, c.clampBuf[:0])
					c.clampBuf = pts[:0]
					for i := len(pts) - 1; i >= 0; i-- {
						if ln := pts[i].line; ln != nil {
							if math.Abs(cursor+strut.sum()-pts[i].y) < 1e-6 {
								cursor -= ln.H - ln.baseline - d
							}
							break
						}
					}
				}
			}
		} else {
			ctop := cy
			if bfcRoot {
				ctop = 0
			}
			limit := math.Inf(1)
			if hDef {
				limit = clampSize(hSpec, minH, maxH)
			} else if !math.IsInf(maxH, 1) {
				limit = math.Max(maxH, minH)
			}
			pts := c.clampPoints(boxFrag, b, ctop, c.clampBuf[:0])
			c.clampBuf = pts[:0]
			trimUnder, trimEnd := 0.0, false
			if lineTrim&TextBoxTrimEnd != 0 {
				trimUnder, trimEnd = st.TextBoxEdge.under(c.metricsFor(st))
			}
			pt, ok := chooseClamp(pts, st.LineClamp, st.LineClampAuto, ctop+limit, cursor+strut.sum(), trimEnd, trimUnder)
			if !ok && !second && !math.IsInf(limit, 1) && len(cbfc.floats) > 0 {
				// Nothing to cut, but floats still hang past a limited
				// block-end content edge and are clipped to it.
				boxFrag.cdw().clampSet, floatClip = true, true
			}
			if ok {
				cursor, strut, hasContent = pt.y, marginStrut{}, true
				text := ""
				if pt.line != nil && pt.owner != nil {
					text = st.LineClampEllipsis
					if pt.owner.Style.LineClampEllipsis != "" {
						text = pt.owner.Style.LineClampEllipsis
					}
					if text != "" {
						boxFrag.cdw().clampLine, boxFrag.cdw().clampText = pt.line, text
					}
				}
				if !second {
					c.ellAsk = ellDirective{cont: b, box: pt.owner, ord: pt.ord, leaf: pt.leaf, start: pt.start, text: text}
				}
				boxFrag.cdw().clampY = pt.y - originY
				boxFrag.cdw().clampSet = true
				if ln := pt.line; ln != nil && lineTrim&TextBoxTrimEnd != 0 {
					// The clamped line is the last one, so it is where the end of
					// the block is trimmed (CSS Inline 3 section 6.1).
					if d, ok := st.TextBoxEdge.under(c.metricsFor(st)); ok {
						cursor -= ln.H - ln.baseline - d
					}
				}
			}
		}
	}
	if bfcRoot || byKnown {
		// Floats left waiting by a collapsed-through child go where it put them.
		c.flushFloats(cursor + strut.sum())
	}

	if legendFrag != nil {
		legendFrag.absX, legendFrag.absY = cx0+legendX, originY+legendY
		c.p.fpool.addKid(boxFrag, legendFrag)
	}
	emptyLine := false
	if b.cd().marker != nil && !hasContent && !haveBase && !hDef && onlyEmptyLines(boxFrag) && b.cd().marker.Style.Display != DisplayNone {
		emptyLine = true
		// An empty list item still gets one line, which the outside marker
		// sits on (observed in browsers).
		m := c.metricsFor(st)
		lh := math.Max(lineHeightOf(st, m), 1)
		if !byKnown {
			by = cursor + strut.sum()
			byKnown = true
			c.flushFloats(by)
			originY = by
			if !bfcRoot {
				cy = by + e.bt + e.pt
			}
			cursor = cy
		} else {
			cursor += strut.sum()
		}
		strut = marginStrut{}
		// The line's baseline is placed as in a line with text: the upper
		// half of the leading is rounded down.
		base, below := leadingAD(m, lh)
		if !mkDone {
			mkDone, mkBox = true, c.layoutMarkerBox(b)
		}
		if mkA, mkD := c.markerLineExtent(b, mkBox); mkA > 0 || mkD > 0 {
			base, below = math.Max(base, mkA), math.Max(below, mkD)
			lh = base + below
		}
		firstBase, lastBase, haveBase = cursor+base-originY, cursor+base-originY, true
		cursor += lh
		hasContent = true
	}
	if b.cd().marker != nil {
		// The marker sits before the first line's text, so a text indent
		// moves it along with the text.
		indent := 0.0
		if inlineMode && !st.TextIndentHanging && st.TextIndent.IsLengthPercentage() {
			// A negative indent pulls the first line outwards without taking
			// the marker along: it stays at the content edge, under the line.
			indent = math.Max(st.TextIndent.Resolve(contentW), 0)
		}
		mx, mw := cx0, contentW
		if !inlineMode && !startsWithLine(b) || inlineMode && !emptyLine && !haveBase && onlyEmptyLines(boxFrag) {
			// With block children, or text that collapsed away, there is no
			// first line to follow, so the
			// marker stays fixed against the border edge of the list item
			// (CSS Lists 3 section 3.1, marker box of an outside marker).
			mx, mw = cx0-(e.bl+e.pl), contentW+e.bpH()
		}
		if (inlineMode || emptyLine) && len(cbfc.floats) > 0 {
			// The marker belongs to the first line, which floats beside the
			// item shorten (CSS 2.2 section 9.5), so it hangs off the line's
			// start edge, not the item's.
			if l, r := cbfc.edges(cx0, cx0+contentW, cy, cy+math.Max(lineHeightOf(st, c.metricsFor(st)), 1)); r >= l {
				mx, mw = l, r-l
			}
		}
		if !mkDone {
			mkDone, mkBox = true, c.layoutMarkerBox(b)
		}
		// A marker with no line to follow sits at the top of the content box,
		// where the pending margin puts it (not at the cursor before the
		// margin, which moves with how the margin was split between the box
		// and what came before).
		mtop := cy
		if !byKnown && !bfcRoot {
			mtop = cursor + strut.sum() + e.bt + e.pt
		}
		if mf := c.placeOutsideMarker(b, mkBox, mx, mw, indent, mtop, originY+firstBase, haveBase); mf != nil {
			c.p.fpool.addKidFirst(boxFrag, mf)
		}
	}

	// Height.
	heightAuto := !hDef
	// A zero height collapses through like auto (CSS 2.2 section 8.3.1). A
	// non-zero min-height stops the last child's bottom margin from collapsing
	// only when the box's own top margin collapsed with it, that is, when no
	// in-flow content fixed the top edge (section 8.3.1, change c).
	bottomAdjoin := !bfcRoot && e.bb == 0 && e.pb == 0 && (heightAuto || (hSpec == 0 && maxH >= 0)) && (minH <= 0 || byKnown)
	through := false
	var endStrut marginStrut
	var contentBottom float64
	// naturalBottom is where the content ends when the height is automatic,
	// floats of a formatting context root included.
	naturalBottom, haveNatural := 0.0, false
	if !byKnown {
		// Nothing in flow resolved the top edge.
		if bottomAdjoin && topAdjoin && !hasContent {
			through = true
			by = in.y + s0.sum()
			// Floats queued inside land at the collapsed margin position,
			// which includes the margins of the children that collapsed
			// through.
			// A box that makes a formatting context and fits beside them may
			// still pull them down with its own margin (CSS 2.2 section 9.5),
			// so they stay queued with this position.
			at := math.Max(by, in.y+strut.add(e.mb).sum())
			for i := range c.fq {
				if !c.fq[i].stamped {
					c.fq[i].y, c.fq[i].stamped, c.fq[i].closed = at, true, true
				}
			}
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
			if end := in.y + endStrut.sum(); end > by && !c.frame.Vertical() && hasPositionedKids(b) {
				// The fragment sits where the collapsed margin ends (below),
				// so the children measure from there.
				originY = end
			}
		}
	}
	contentTop := cy
	if bfcRoot {
		contentTop = 0
	}
	if hDef && !(through && hSpec == 0) {
		if minContentH && hasContent {
			// min-height: min-content, max-content and fit-content name the
			// content height in the block axis (CSS Sizing 3 section 5.1).
			hSpec = math.Max(hSpec, cursor+strut.sum()-contentTop)
		}
		if k := st.MaxHeight.Kind; k == LengthMinContent || k == LengthMaxContent || k == LengthFitContent {
			// max-height: min-content, max-content and fit-content cap the
			// height at the content height, which also limits a stretched
			// position: absolute box (CSS Sizing 3 section 5.1).
			ch := 0.0
			if hasContent {
				ch = cursor + strut.sum() - contentTop
			}
			hSpec = math.Min(hSpec, ch)
		}
		if aspectH && hasContent {
			// The automatic minimum height of a box with a preferred aspect
			// ratio is its content height (CSS Sizing 4 section 5.1).
			hSpec = math.Max(hSpec, cursor+strut.sum()-contentTop)
		}
		if aspectCalcMin && hasContent {
			// calc-size(auto, ...) as a minimum starts from that same content
			// height (CSS Values 5 section 10.1).
			size := cursor + strut.sum() - contentTop
			if st.BoxSizing == BoxSizingBorder {
				size += e.bpV()
			}
			hSpec = math.Max(hSpec, contentFromSpecified(st.MinHeight.calcSizeValue(size, in.cbH), st, e.bpV()))
		}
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
			if !hasContent && strut.sum() != 0 && !(bfcRoot && !isRoot && !in.forceNewBFC) && !((e.bb != 0 || e.pb != 0) && (e.bt != 0 || e.pt != 0)) {
				// The margin of an empty child that collapsed through itself is
				// contained only between a border or padding at the start and
				// one at the end, and in a block formatting context root; there
				// the height runs to the bottom margin edge of the last child
				// (CSS 2.2 section 10.6.3). Otherwise it joins the box's own
				// margins.
				contentBottom = contentTop
			}
			endStrut = marginStrut{}.add(e.mb)
		}
		if bfcRoot && !(st.Clamp && c.clampable(b)) {
			// A line-clamp container does not grow to hold its floats (CSS
			// Overflow 4 section 5.3.1).
			for i := range cbfc.floats {
				if y1 := cbfc.floats[i].y1; y1 > contentBottom {
					contentBottom = y1
				}
			}
		}
		naturalBottom, haveNatural = contentBottom, true
		if st.Height.Kind == LengthCalcSize && st.Height.basis != nil && !b.OutOfFlow {
			// calc-size() on an automatic-height box: the content height is
			// what size stands for (CSS Values 5 section 10.1).
			switch st.Height.basis.Kind {
			case LengthAuto, LengthMinContent, LengthMaxContent, LengthFitContent:
				size := contentBottom - contentTop
				if st.BoxSizing == BoxSizingBorder {
					size += e.bpV()
				}
				v := contentFromSpecified(st.Height.calcSizeValue(size, in.cbH), st, e.bpV())
				contentBottom = contentTop + clampSize(v, minH, maxH)
				endStrut = marginStrut{}.add(e.mb)
			}
		}
		if quirkFill && !isRoot && byKnown {
			// A margin of the first child that collapsed into the body's
			// own pushes it down, and the fill leaves room for it.
			if extra := (by - in.y) - e.mt; extra > 0 {
				minH = math.Max(minH0, qfill-e.bpV()-extra)
			}
		}
		natural := contentBottom - contentTop + room.bottom
		if room.bottom > 0 && (st.Height.Kind == LengthMaxContent || st.Height.Kind == LengthMinContent || st.Height.Kind == LengthFitContent) {
			// A text area sized by a content keyword is as tall as its text;
			// the bar a long line brings sits inside that height and makes the
			// text scroll (observed in browsers).
			if cc := c.p.control(b.Node); cc != nil && cc.kind == ckTextarea {
				natural -= room.bottom
			}
		}
		h := clampSize(natural, minH, maxH)
		contentBottom = contentTop + h
		if h < natural-1e-9 {
			// A max-height that cuts the content short leaves the last child's
			// bottom margin outside the box's own, as the child overflows
			// (observed in browsers).
			endStrut = marginStrut{}.add(e.mb)
		}
		if h > natural+1e-9 {
			// A min-height that makes the box taller keeps the last child's
			// bottom margin inside it (CSS 2.2 section 8.3.1, change c).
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
	if b.rubyCol {
		contentBottom -= c.placeRubyColumn(boxFrag, contentBottom)
	}
	bh := contentBottom - contentTop + e.bpV() - legendOver
	if through {
		bh = 0
	}

	// Convert child offsets and finish the fragment.
	boxFrag.W, boxFrag.H = bw, bh
	if boxFrag.cd().clampSet && (floatClip || c.ell != nil && c.ell.cont == b && !c.ell.off) {
		boxFrag.cdw().clampY = bh - e.bb - e.pb - room.bottom
	}
	boxFrag.padL, boxFrag.padT = e.bl+e.pl+room.l, e.bt+e.pt
	if legendExtra != 0 || boxFrag.cold != nil {
		boxFrag.cdw().legendExtra = legendExtra
	}
	boxFrag.contW, boxFrag.contH = contentW, math.Max(0, bh-e.bpV()-room.bottom)
	boxFrag.clipX, boxFrag.clipY = ovx != OverflowVisible, ovy != OverflowVisible
	boxFrag.contHDef = hDef
	centerDY := 0.0
	if cc := c.p.control(b.Node); cc != nil && cc.center && b.Kind == BoxBlock {
		// A control's content sits in the middle of a box taller (or
		// shorter) than it (observed in browsers).
		used := cc.autoH - cc.innerPad
		if used == 0 {
			used = cursor + strut.sum() - contentTop
			if inlineMode {
				used = cursor - contentTop
			}
		}
		if cc.dt != nil && cc.autoH > 0 {
			// The editing area of a date or time face is two pixels taller
			// than its line and the line sits in the middle of it (observed
			// in browsers), so the text starts a pixel below the area's top.
			used = cc.dt.editH - float64(2*b.Style.effZoom())
		}
		if len(boxFrag.Children) > 0 || cc.autoH > 0 {
			centerDY = ((contentBottom - contentTop) - room.bottom - used) / 2
			if cc.kind == ckButton && centerDY < 0 {
				// The content of a button that is too tall for it overflows
				// at the bottom only (observed in browsers).
				centerDY = 0
			}
		}
		if cc.autoH > 0 {
			line, m, _ := c.p.lineBox(st)
			bl := (line-(m.ascent+m.descent))/2 + m.ascent
			if !haveBase {
				firstBase, lastBase, haveBase = e.bt+e.pt+bl, e.bt+e.pt+bl+0, true
				firstBase += centerDY
				lastBase += centerDY
			} else {
				firstBase += centerDY
				lastBase += centerDY
			}
		} else if haveBase {
			firstBase += centerDY
			lastBase += centerDY
		}
	}
	if centerDY == 0 && !through && !b.rubyCol && c.inCols == 0 && c.p.control(b.Node) == nil {
		// align-content places the in-flow content of a block container in
		// the free space of its block size (CSS Box Alignment 3 section 5).
		// Inside columns the content is left unaligned: how alignment splits
		// across fragments is undefined (section 5.3).
		if al := st.Flex.AlignContent; blockAlignContentApplies(st, al) {
			used := cursor + strut.sum() - contentTop
			if inlineMode {
				used = cursor - contentTop
			}
			if haveNatural {
				used = math.Max(used, naturalBottom-contentTop-room.bottom)
			}
			free := (contentBottom - contentTop) - room.bottom - used
			if free < 0 && (al.Safe || ovy != OverflowVisible) {
				free = 0
			}
			switch al.Kind {
			case AlignCenter:
				centerDY = free / 2
			default:
				centerDY = free
			}
			if haveBase {
				firstBase += centerDY
				lastBase += centerDY
				if haveInl {
					inlBase += centerDY
				}
			}
		}
	}
	for i, k := range boxFrag.Children {
		x, y := k.absX-originX, relativeY(k.absY, originY, centerDY)
		// A child laid out before and reused may stand elsewhere now than in
		// an earlier layout of this box that is still cached.
		if wasClean && k.parent != nil && k.parent != boxFrag {
			for _, ca := range [2]*layoutCache{b.cache, b.cache2} {
				if ca != nil && ca.valid {
					ca.keep(i, k, x, y)
				}
			}
		}
		k.parent = boxFrag
		k.X, k.Y = x, y
		// A fragment kept from an earlier layout may still hold an offset
		// that was never settled; the offsets are applied afresh below.
		if k.cold != nil {
			k.cdw().relDX, k.cdw().relDY = 0, 0
		}
		c.applyRelative(k, contentW)
		if k.Kind == FragBox && k.Box != nil {
			// A block inside inline boxes moves with each relatively
			// positioned one (CSS 2.2 section 9.4.3).
			for _, id := range k.Box.cd().around {
				if ist := c.p.tree.nodes[id].style; ist != nil && ist.Position == PositionRelative {
					c.applyRelativeStyle(k, ist, contentW, c.relCBH(k))
				}
			}
		}
	}
	if haveBase {
		boxFrag.hasBase, boxFrag.baseline, boxFrag.lastBase = true, firstBase, lastBase
		if haveInl || boxFrag.cold != nil {
			boxFrag.cdw().hasInl, boxFrag.cdw().inlBase = haveInl, inlBase
		}
	}
	if (st.Display == DisplayRuby || st.Display == DisplayRubyText) && !st.WritingMode.Vertical() {
		// A ruby container or annotation is an inline box: its box is the content area of
		// its font, not the line height around it (CSS Ruby 1 section 3.1;
		// observed in browsers: 22 high for 20px text at line-height 1.2).
		// With line-height: normal the lines already hold the content areas
		// of every font the text used, which may be taller than the first's.
		m := c.metricsFor(st)
		// Under annotations: a normal line height is the content area plus
		// the font's line gap rounded up (observed in browsers), and that
		// leading does not make the container taller than its content area.
		normalLH, normalSlack := 0.0, 0.0
		if st.RubyUnder && st.LineHeightNormal {
			normalLH = math.Ceil(lineHeightOf(st, m) - 0.01)
			// The line holding the column comes out a pixel taller than the
			// font's own line when the annotation reaches into the base.
			normalSlack = 1
		}
		if ca := m.ascent + m.descent; math.Abs(boxFrag.H-ca) > 0.01 && e.bpV() == 0 && !holdsAtomicInline(boxFrag) && !rubyColTaller(boxFrag, ca, st, normalLH) && !(st.Display == DisplayRuby && st.LineHeightNormal && boxFrag.H > math.Max(ca, normalLH)+normalSlack+0.01) {
			// Half-leading rounds down (22px content area in a 23px line
			// starts at the line's top).
			hl := math.Floor((boxFrag.H - ca) / 2)
			if normalLH > 0 && boxFrag.H > normalLH {
				hl = math.Floor((normalLH - ca) / 2)
			}
			for _, k := range boxFrag.Children {
				k.Y -= hl
			}
			boxFrag.H = ca
			if boxFrag.hasBase {
				boxFrag.baseline -= hl
				boxFrag.lastBase -= hl
			}
		}
	}
	if st.Display == DisplayRuby {
		rubyReach(boxFrag)
	}
	if b.rubyCol {
		// A column sits on its base's baseline, not an annotation's.
		for _, k := range boxFrag.Children {
			if k.Box != nil && k.Box.Style.Display != DisplayRubyText && k.hasBase {
				boxFrag.hasBase, boxFrag.baseline, boxFrag.lastBase = true, k.Y+k.baseline, k.Y+k.lastBase
				break
			}
		}
	}

	// Deferred absolutely positioned boxes: remember them relative to this
	// box; they resolve when their containing block completes.
	if len(deferred) > 0 && len(c.pend) > 0 {
		inlineCBs := map[*Box]Rect{}
		for _, d := range deferred {
			pd := pendingPos{box: d.box, holder: boxFrag, relX: d.x - originX, relY: d.y - originY + centerDY, fixed: d.fixed, rtl: d.rtl, sx: d.sx, sy: d.sy, grid: d.ga}
			if !d.fixed {
				pd.inl = c.atomCB
			}
			if d.cb != nil && (d.cb.Continuation || d.cb.splitAfter) {
				// The inline box is split around a block: its other pieces
				// are in sibling blocks, so the box waits for the block that
				// holds them all.
				pd.inl = d.cb
			} else if d.cb != nil {
				// The containing block is a positioned inline box: its
				// fragments are all in this block's lines, so the box can
				// be placed now.
				r, ok := inlineCBs[d.cb]
				if !ok {
					var first *Rect
					if d.cb.Continuation {
						for _, sp := range in.split {
							if sp.node == d.cb.Node {
								first = &Rect{sp.x - originX, sp.y - originY, 0, 0}
								splitUsed = true
								break
							}
						}
					}
					r, ok = inlineCBRect(boxFrag, d.cb, first)
					if ok {
						inlineCBs[d.cb] = r
					}
				}
				if ok {
					c.placeAbs(pd, boxFrag, r, d.cb.Style.Direction)
					continue
				}
			}
			idx := c.pendIndex(d.fixed)
			if c.isBackdrop(pd) {
				// A backdrop belongs to the viewport whatever its element's
				// ancestors do: the top layer sits outside them (CSS Positioned
				// Layout 4 section 3.1).
				idx = 0
			}
			c.pend[idx] = append(c.pend[idx], pd)
		}
	}
	if cbForAbs {
		cb := Rect{e.bl + room.l, e.bt, math.Max(0, bw-e.bl-e.br-room.l-room.r), math.Max(0, bh-e.bt-e.bb-room.bottom)}
		if isRoot {
			cb = Rect{c.vl - bx, -by, c.vw, c.vh}
			if c.frame.Vertical() {
				// The root is laid out in the frame of its writing mode, whose
				// lines run along the viewport's height (section 8.1).
				cb = Rect{-bx, -by, c.vh, c.vw}
			}
		}
		// The level stays on the stack while its boxes are placed: a fixed
		// box inside one of them belongs to the nearest level that contains
		// fixed boxes, which may be this one, and is placed in the next
		// round (CSS Positioned Layout 3 section 3.2).
		top := len(c.pend) - 1
		// A positioned root is the containing block of its absolutely
		// positioned descendants through its padding box, not the initial
		// containing block; fixed boxes keep the viewport (CSS 2.2 section
		// 10.1).
		padCB := Rect{e.bl + room.l, e.bt, math.Max(0, bw-e.bl-e.br-room.l-room.r), math.Max(0, bh-e.bt-e.bb-room.bottom)}
		// The root's own style is forced static for painting, so the
		// declared position is read from the tree.
		rootPadded := false
		if isRoot {
			if rs := c.p.tree.nodes[b.Node].style; rs != nil {
				rootPadded = rs.Position != PositionStatic && !isFixedContainingBlock(rs)
			}
		}
		for len(c.pend[top]) > 0 {
			list := c.pend[top]
			c.pend[top] = nil
			if rootPadded {
				var abs, fix []pendingPos
				for _, pd := range list {
					if pd.fixed {
						fix = append(fix, pd)
					} else {
						abs = append(abs, pd)
					}
				}
				c.resolveAbs(abs, b, boxFrag, padCB)
				c.resolveAbs(fix, b, boxFrag, cb)
				continue
			}
			c.resolveAbs(list, b, boxFrag, cb)
		}
		c.pend = c.pend[:top]
		c.pendFix = c.pendFix[:top]
	}
	if scrollsAxis(ovx) || scrollsAxis(ovy) {
		boxFrag.scr = makeScrollData(&c.p.fpool, boxFrag, &e, room, bars, ovx, ovy)
		c.p.noteSnapper(b.Node)
	}

	topY := by
	if through && !c.frame.Vertical() && hasPositionedKids(b) {
		// A box whose margins all collapse through it and that holds out-of-flow
		// or floated boxes sits where the collapsed margin ends, so they start
		// where the next sibling will (observed in browsers); an empty one
		// sits at its own top margin edge.
		if end := in.y + endStrut.sum(); end > topY {
			topY = end
		}
	}
	boxFrag.absX, boxFrag.absY = bx, topY
	out := blockOut{frag: boxFrag, x: bx, topY: topY, botY: by + bh, endStrut: endStrut, through: through, cleared: cleared}
	if !inlineMode && c.hasLastLine {
		endY, endKind = c.lastLine, endLine
	} else if !inlineMode && len(boxFrag.Children) == 0 && bh > 0 && !through {
		endKind = endPass
	}
	if bfcRoot || through || e.bpV() != 0 || b.OutOfFlow {
		endKind = 0
	}
	out.endKind, out.endY = endKind, endY
	if clearRule && !negClear && !hasContent && bh == 0 && !through {
		// An empty block that clears floats keeps its margins out of the
		// collapse: what follows starts from its top margin edge, so
		// next.y = y - margin-top + max(margin-top, margin-bottom, next margin)
		// (observed in browsers; CSS 2.2 section 8.3.1 leaves it open).
		out.botY = by - e.mt
		out.endStrut = marginStrut{}.add(e.mt).add(e.mb)
	}
	if clearRule && negClear && !hasContent && bh == 0 && !through && clearFy > in.y {
		// Clearance absorbs the top margin of an empty block, whose bottom
		// margin then collapses with what follows; the next box sits at the
		// larger of the floats' bottom edge and that margin (CSS 2.2 section
		// 8.3.1; observed in browsers).
		out.botY = in.y
		out.endStrut = in.strut.add(e.mb).add(clearFy - in.y)
	}
	if isRoot {
		out.x = c.vl + ml
	}
	_ = startOfFlow
	escaped := c.pendSince(outFrom)
	nc := layoutCache{valid: true, key: key, frag: boxFrag, dx: bx - in.cbX, dTop: topY - in.y, dBot: by + bh - in.y, endStrut: endStrut, through: through, cleared: cleared, endKind: out.endKind, dEnd: out.endY - in.y, hFree: !hDef, hSpec: hDef && st.AspectRatio == 0, pctDep: c.indef != indefBefore, hUse: c.hUse != hUseBefore, zeroPct: c.zeroPct != zeroBefore, softPct: c.softPct != softBefore, pending: escaped, plainIn: in.plainFlow() && c.containedPlain() && c.p.paged == nil, plainAtom: b.Atomic && in.plainAtomFlow() && c.containedPlain() && c.p.paged == nil,
		rows: rowsPlain && len(boxFrag.Children) == len(b.Children), style: st, x0: in.cbX, y0: in.y}
	if len(escaped) > 0 && c.p.paged == nil {
		links, ok := holderLinks(boxFrag, escaped)
		nc.links, nc.walk = links, !ok
	}
	if c.p.pp.tracking {
		c.p.pp.note(b, &nc, inlineMode, floatsBefore == 0 && len(in.bfc.floats) == 0 && len(c.fq) == fqBefore && len(c.pulls) == pullsBefore && !splitUsed, isRoot)
	}

	// Cache. Floats a block adds to a shared context are replayed.
	// The new entry takes the record list of the entry that goes, so that a
	// box laid out two ways over and over allocates none.
	var spare []childAt
	if b.cache != nil && b.cache.valid && wasClean {
		// The layout before this one stays: a flex or grid item is laid out
		// to measure and again to place, and both answers get asked for again.
		// Only a layout of unchanged content stays; once something below
		// changed, the older answer is wrong for every key.
		if b.cache2 == nil {
			b.cache2 = new(layoutCache)
		}
		spare = b.cache2.moved
		*b.cache2 = *b.cache
	} else {
		if b.cache2 != nil {
			b.cache2.valid = false
		}
		if b.cache != nil {
			spare = b.cache.moved
		}
	}
	clear(spare)
	nc.moved = spare[:0]
	if b.cache == nil {
		b.cache = new(layoutCache)
	}
	defer func() {
		if splitUsed && b.cache != nil {
			// The containing block reaches out of this box to blocks before it.
			b.cache.valid = false
		}
	}()
	*b.cache = nc
	if nc.rows {
		n := len(b.Children)
		kw := &b.cdw().kw
		*kw = kidWindow{valid: true, kver: b.kver, front: n, back: n, marked: kw.marked[:0]}
	} else if b.cold != nil {
		b.cold.kw.valid = false
	}
	if !bfcRoot {
		if floatsBefore == 0 && len(in.bfc.floats) > 0 {
			b.cache.floats = append([]floatRec(nil), in.bfc.floats...)
			for i := range b.cache.floats {
				b.cache.floats[i].move(-in.cbX, -in.y)
			}
		} else if floatsBefore > 0 {
			b.cache.valid = false
		}
	}
	if fqBefore > 0 && floatsBefore == 0 && len(in.bfc.floats) > 0 {
		// Floats queued by earlier boxes may have been placed while this one
		// was laid out; they are not its own and must not be replayed.
		b.cache.valid = false
	}
	if len(c.pulls) > pullsBefore {
		// Floats this block set may yet be moved by a later sibling, which a
		// replay would not repeat.
		b.cache.valid = false
	}
	if len(c.fq) > fqBefore {
		// A float of this block is still waiting for a top edge that a later
		// sibling settles; replaying the cache would not queue it again.
		b.cache.valid = false
	}
	b.dirty, b.sub = false, false
	if bfcRoot {
		c.p.fpool.putBFC(cbfc)
	}
	return out
}

func originYOrNaN(oy float64, known bool) float64 { return oy }

// isAbsContainingBlock reports whether a box is the containing block of its
// absolutely positioned descendants (CSS 2.2 section 10.1; CSS Transforms 1
// section 2).
func isAbsContainingBlock(st *Style) bool {
	return st.Position != PositionStatic || st.WillChangePos || isFixedContainingBlock(st)
}

// keepLastPending drops, among the entries of a waiting list from index from
// on, every one that a later entry for the same box supersedes. resolveAbs
// places only the last entry of a box, in the order of those last entries, so
// the result of placing the list does not change.
func keepLastPending(list []pendingPos, from int) []pendingPos {
	added := list[from:]
	if len(added) < 2 {
		return list
	}
	var seen map[*Box]bool
	if len(added) > 16 {
		seen = make(map[*Box]bool, len(added))
	}
	// Walk back from the end, gathering the entries to keep at the end.
	w := len(added)
	for i := len(added) - 1; i >= 0; i-- {
		box := added[i].box
		if seen != nil {
			if seen[box] {
				continue
			}
			seen[box] = true
		} else if slices.ContainsFunc(added[w:], func(q pendingPos) bool { return q.box == box }) {
			continue
		}
		w--
		added[w] = added[i]
	}
	if w == 0 {
		return list
	}
	n := copy(added, added[w:])
	clear(added[n:])
	return list[:from+n]
}

// pendMarks remembers how long the open lists were that a subtree can leave
// boxes pending in.
type pendMarks struct {
	level, n [3]int
	count    int
}

func (c *layoutCtx) pendMark() (m pendMarks) {
	if len(c.pend) == 0 {
		return m
	}
	for _, i := range [3]int{len(c.pend) - 1, c.pendIndex(true), 0} {
		if m.count == 0 || i < m.level[m.count-1] {
			m.level[m.count], m.n[m.count] = i, len(c.pend[i])
			m.count++
		}
	}
	return m
}

// pendSince returns the boxes left pending since the mark was taken. Flex and
// grid lay an item out more than once, and each time its positioned boxes wait
// again: the superseded entries are dropped here, which keeps the lists from
// multiplying with each level of nesting.
func (c *layoutCtx) pendSince(m pendMarks) (out []pendingPos) {
	for k := 0; k < m.count; k++ {
		if l := c.pend[m.level[k]]; len(l) > m.n[k] {
			l = keepLastPending(l, m.n[k])
			c.pend[m.level[k]] = l
			out = append(out, l[m.n[k]:]...)
		}
	}
	return out
}

func (c *layoutCtx) isBackdrop(pd pendingPos) bool {
	return pd.fixed && pd.box.Node != NoNode && c.p.tree.nodes[pd.box.Node].pseudo == PseudoBackdrop
}

// pendIndex returns the pending list a deferred box joins: the innermost
// containing block for an absolutely positioned box, the innermost box that
// contains fixed boxes (the root at least) for a fixed one.
func (c *layoutCtx) pendIndex(fixed bool) int {
	i := len(c.pend) - 1
	if fixed {
		for i > 0 && !c.pendFix[i] {
			i--
		}
	}
	return i
}

// ratioDefiniteHeight returns the content height of a box with a preferred
// aspect ratio whose height is specified, which then fixes its automatic
// width.
func (c *layoutCtx) ratioDefiniteHeight(b *Box, e *edgeSet, in *flowIn) (float64, bool) {
	if b.Style.AspectRatio <= 0 || in.hasFixedH {
		return 0, false
	}
	if b.Style.Height.Kind == LengthAuto {
		return 0, false
	}
	return c.heightSpec(b, e, in)
}

// ratioInBorderBox reports whether a preferred aspect ratio applies to the
// border box. A plain ratio follows box-sizing; one written with the auto
// keyword on a box that has no natural ratio of its own applies to the
// content box (CSS Sizing 4 section 5.1; observed in browsers).
func (st *Style) ratioInBorderBox() bool {
	return st.BoxSizing == BoxSizingBorder && !st.AspectAuto
}

// aspectWidth converts a content height to the content width the
// preferred aspect ratio gives.
func aspectWidth(st *Style, contentH float64, e *edgeSet) float64 {
	if st.ratioInBorderBox() {
		return math.Max(0, (contentH+e.bpV())*st.AspectRatio-e.bpH())
	}
	return contentH * st.AspectRatio
}

func contentFromAspect(st *Style, contentW float64, e *edgeSet) float64 {
	if st.ratioInBorderBox() {
		return math.Max(0, (contentW+e.bpH())/st.AspectRatio-e.bpV())
	}
	return contentW / st.AspectRatio
}

// heightReusable reports whether the cached layout of b answers a request
// that differs from the cached one only in how the height is asked for. A
// flex or grid item is laid out once to measure it (height auto) and again to
// place it (height fixed to what the measure gave, or stretched to the same
// size); when the two sizes agree the second layout is the first. Nesting
// those containers would otherwise double the work at every level.
func (c *layoutCtx) heightReusable(b *Box, ca *layoutCache, key cacheKey, in *flowIn) bool {
	if ca.frag == nil || ca.key.hasFixedH {
		return false
	}
	if ca.hSpec {
		// The height came from the style; fixing it to the same size asks the
		// same question.
		k := ca.key
		k.hasFixedH, k.fixedH, k.autoH = key.hasFixedH, key.fixedH, key.autoH
		if !ca.hUse {
			k.cbH, k.cbHDef = key.cbH, key.cbHDef
		}
		return key.hasFixedH && in.fixedH == ca.frag.H && k == key
	}
	if !ca.hFree || ca.pctDep {
		return false
	}
	k := ca.key
	if k.hasFixedH || k.hasFixedH == key.hasFixedH && k.autoH == key.autoH {
		return false
	}
	k.hasFixedH, k.fixedH, k.autoH = key.hasFixedH, key.fixedH, key.autoH
	if !ca.hUse {
		k.cbH, k.cbHDef = key.cbH, key.cbHDef
	}
	if k != key {
		return false
	}
	st := b.Style
	if in.hasFixedH {
		return in.fixedH == ca.frag.H
	}
	// Without a fixed height the box's own height decides, so it must be auto.
	return st.Height.Kind == LengthAuto && st.AspectRatio == 0 && c.p.ctlAutoH(b) == 0
}

// keep records where child k, the i-th of the cached fragment, stands before
// it is moved to (x, y). The first record of a child is the one that holds.
func (ca *layoutCache) keep(i int, k *Fragment, x, y float64) {
	if ca.frag == nil || i >= len(ca.frag.Children) || ca.frag.Children[i] != k || i < len(ca.moved) && ca.moved[i].f == k {
		return
	}
	at := childAt{f: k, x: k.X, y: k.Y}
	if k.cold != nil {
		at.relX, at.relY = k.cold.relDX, k.cold.relDY
	}
	if at.x-at.relX == x && at.y-at.relY == y {
		return
	}
	if n := len(ca.frag.Children); len(ca.moved) < n {
		ca.moved = append(ca.moved, make([]childAt, n-len(ca.moved))...)
	}
	ca.moved[i] = at
}

// replay is fromCache for an entry of box b, putting the children back where
// that layout had them.
func (c *layoutCtx) replay(b *Box, ca *layoutCache, in flowIn) blockOut {
	if len(ca.moved) > 0 {
		other := b.cache
		if other == ca {
			other = b.cache2
		}
		if other != nil && (!other.valid || other.frag == ca.frag) {
			other = nil
		}
		for i, at := range ca.moved {
			if at.f == nil || i >= len(ca.frag.Children) || ca.frag.Children[i] != at.f {
				continue
			}
			if other != nil {
				other.keep(i, at.f, at.x-at.relX, at.y-at.relY)
			}
			at.f.X, at.f.Y = at.x, at.y
			if at.f.cold != nil {
				at.f.cdw().relDX, at.f.cdw().relDY = at.relX, at.relY
			}
		}
		clear(ca.moved)
		ca.moved = ca.moved[:0]
	}
	return c.fromCache(ca, in)
}

// fromCache replays a cached block at a new flow position.
func (c *layoutCtx) fromCache(ca *layoutCache, in flowIn) blockOut {
	if ca.pctDep {
		c.indef++
	}
	if ca.hUse {
		c.hUse++
	}
	if ca.zeroPct {
		c.zeroPct++
	}
	if ca.softPct {
		c.softPct++
	}
	out := blockOut{frag: ca.frag, x: in.cbX + ca.dx, topY: in.y + ca.dTop, botY: in.y + ca.dBot, endStrut: ca.endStrut, through: ca.through, cleared: ca.cleared, endKind: ca.endKind, endY: in.y + ca.dEnd}
	out.frag.absX, out.frag.absY = out.x, out.topY
	// A pending box is placed by walking up from its holder, so those links
	// have to be this layout's again: a later layout that was not kept may
	// have taken them.
	if ca.walk {
		c.relink(ca.frag)
	}
	for _, l := range ca.links {
		c.p.linkFrag(l.holder, l.ch)
	}
	for _, pd := range ca.pending {
		if len(c.pend) == 0 {
			break
		}
		idx := c.pendIndex(pd.fixed)
		if c.isBackdrop(pd) {
			idx = 0
		}
		c.pend[idx] = append(c.pend[idx], pd)
	}
	if len(ca.floats) > 0 {
		c.p.sawFloat = true
	}
	for _, f := range ca.floats {
		f.move(in.cbX, in.y)
		in.bfc.add(f)
	}
	return out
}

// holderLinks lists the steps from the holder of each pending box up to
// frag, and reports false when one of them does not lead there.
func holderLinks(frag *Fragment, pending []pendingPos) (links []fragLink, ok bool) {
	for i, pd := range pending {
		// Boxes left by one holder stand next to each other.
		if i > 0 && pd.holder == pending[i-1].holder {
			continue
		}
		for f := pd.holder; f != frag; f = f.parent {
			if f == nil || f.parent == nil {
				return nil, false
			}
			links = append(links, fragLink{f, f.parent})
		}
	}
	return links, true
}

// relink makes every fragment below root a child of the fragment that holds
// it.
func (c *layoutCtx) relink(root *Fragment) {
	st := append(c.p.fpool.links[:0], root)
	for len(st) > 0 {
		f := st[len(st)-1]
		st = st[:len(st)-1]
		for _, ch := range f.Children {
			if ch != nil {
				c.p.linkFrag(f, ch)
				st = append(st, ch)
			}
		}
	}
	c.p.fpool.links = st[:0]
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
	cbH := c.relCBH(f)
	c.applyRelativeH(f, cbW, cbH)
}

// applyRelativeH is applyRelative with the percentage basis for the vertical
// offsets given (negative when the containing block's height is not
// specified, which makes a percentage offset behave as auto, CSS 2.2 section
// 9.3.2).
func (c *layoutCtx) applyRelativeH(f *Fragment, cbW, cbH float64) {
	if f.Box == nil || f.Box.Style.Position != PositionRelative || (f.Kind != FragBox && f.Kind != FragInline) {
		return
	}
	c.applyRelativeStyle(f, f.Box.Style, cbW, cbH)
}

// applyRelativeStyle shifts a fragment by the relative offsets of st, which
// is its own style or that of an inline box the fragment sits inside.
func (c *layoutCtx) applyRelativeStyle(f *Fragment, st *Style, cbW, cbH float64) {
	// The containing block's direction is the parent's.
	rtl := false
	for a := f.parent; a != nil; a = a.parent {
		if a.Kind == FragBox && a.Box != nil {
			rtl = a.Box.Style.Direction == DirectionRTL
			break
		}
	}
	dx, dy := c.relativeOffset(st, cbW, cbH, rtl)
	if c.inCols > 0 && f.Kind == FragBox {
		// Inside column strips the offset waits until the strip is cut. A
		// block inside a relatively positioned inline box has that box's
		// offset as well as its own.
		f.cdw().relDX += dx
		f.cdw().relDY += dy
		return
	}
	f.X += dx
	f.Y += dy
	f.cdw().relShiftX, f.cdw().relShiftY = dx, dy
}

// relativeOffset is the shift position: relative gives a box with style st
// inside a containing block of width cbW and height cbH.
func (c *layoutCtx) relativeOffset(st *Style, cbW, cbH float64, rtl bool) (dx, dy float64) {
	l, r, t, bt := st.Inset[EdgeLeft], st.Inset[EdgeRight], st.Inset[EdgeTop], st.Inset[EdgeBottom]
	// When both offsets are given, the start side wins: left in a
	// left-to-right containing block, right in a right-to-left one (CSS 2.2
	// section 9.4.3).
	switch {
	case !l.IsAuto() && !r.IsAuto():
		if rtl {
			dx = -r.Resolve(cbW)
		} else {
			dx = l.Resolve(cbW)
		}
	case !l.IsAuto():
		dx = l.Resolve(cbW)
	case !r.IsAuto():
		dx = -r.Resolve(cbW)
	}
	if t.HasPercent() && !t.IsAuto() || bt.HasPercent() && !bt.IsAuto() {
		// A percentage offset depends on the containing block's height, which
		// a cached layout of the parent must know.
		c.hUse++
		if cbH < 0 {
			c.indef++
		}
	}
	switch {
	case !t.IsAuto():
		if !t.HasPercent() {
			dy = t.Resolve(0)
		} else if cbH >= 0 {
			dy = t.Resolve(cbH)
		}
	case !bt.IsAuto():
		if !bt.HasPercent() {
			dy = -bt.Resolve(0)
		} else if cbH >= 0 {
			dy = -bt.Resolve(cbH)
		}
	}
	return dx, dy
}

// relCBH is the height percentage offsets of a relatively positioned
// fragment resolve against: the content height of the nearest block
// container, when that height is specified (CSS 2.2 section 9.3.2).
func (c *layoutCtx) relCBH(f *Fragment) float64 {
	for p := f.parent; p != nil; p = p.parent {
		if p.Kind == FragBox {
			if p.contHDef {
				return p.contH
			}
			return -1
		}
	}
	return -1
}

// avoidFloats narrows the space of a block that makes its own formatting
// context so that it sits beside floats, or below them when it does not fit.
func (c *layoutCtx) avoidFloats(ch *Box, in flowIn) flowIn {
	st := ch.Style
	e := resolveEdges(st, in.cbW)
	if in.mtrim&sideTop != 0 {
		e.mt = 0
	}
	if in.mtrim&sideBottom != 0 {
		e.mb = 0
	}
	y := in.y + in.strut.add(e.mt).sum()
	if st.Clear != ClearNone {
		// A box that clears floats sits below them, so only the floats it
		// still has to avoid matter.
		if fy := in.bfc.clearY(st.Clear); !math.IsInf(fy, -1) && fy > y {
			y = fy
		}
	}
	cbL, cbR := in.cbX, in.cbX+in.cbW
	// A box of a specified height must clear the floats over all of it, not
	// only at its top edge (CSS 2.2 section 9.5).
	span := 0.0
	if st.Height.Kind == LengthPx {
		span = contentFromSpecified(st.Height.Px, st, e.bpV()) + e.bpV()
	}
	// A box whose height follows from its width through a ratio has to find
	// room for the whole box: the height it would get at the width left
	// beside the floats decides which floats it must clear.
	ratioBox := st.AspectRatio > 0 && ch.Kind != BoxReplaced && st.Width.Kind == LengthAuto && st.Height.Kind == LengthAuto && !isTableBox(ch)
	for iter := 0; iter < 64; iter++ {
		l, r := in.bfc.edges(cbL, cbR, y, y+span)
		if l == cbL && r == cbR {
			return in
		}
		if ratioBox {
			room := r - l - e.ml - e.mr - e.bpH()
			if room <= 0 {
				nb := in.bfc.nextBottom(y)
				if math.IsInf(nb, 1) {
					return in
				}
				y, span = nb, 0
				in.y = y - e.mt
				in.strut = marginStrut{}
				continue
			}
			if h := contentFromAspect(st, room, &e) + e.bpV(); h > span+1e-6 {
				span = h
				continue
			}
		}
		test := in
		// Margins are measured from the containing block's edges, so a float
		// that intrudes further than the margin absorbs it: the border box
		// starts at the float's edge, not a margin beyond it.
		ml, mr := 0.0, 0.0
		if !e.mlAuto {
			ml = math.Min(math.Max(e.ml, 0), l-cbL)
		}
		if !e.mrAuto {
			mr = math.Min(math.Max(e.mr, 0), cbR-r)
		}
		test.cbX, test.cbW = l-ml, r-l+ml+mr
		// Percentages still resolve against the containing block, not the
		// room the floats leave (CSS 2.2 section 10.2).
		test.pctW, test.hasPct = in.pct(), true
		// width the box needs: its specified or shrink-to-fit width
		bw, ml, mr := c.resolveInlineSize(ch, &e, &test, false)
		// A margin on a side with no float beside the box does not take room
		// from the border box next to the floats (observed in browsers).
		// A negative margin always shrinks the margin box that has to fit.
		need := bw + math.Min(ml, 0) + math.Min(mr, 0)
		if l > cbL {
			need += math.Max(ml, 0)
		}
		if r < cbR {
			need += math.Max(mr, 0)
		}
		if st.Width.Kind == LengthAuto || st.Width.Kind == LengthStretch {
			if st.Display == DisplayTable && c.narrowTableBesideFloats(ch, &test, y, in) {
				return test
			}
			if st.Display == DisplayTable {
				// even its minimum width does not fit beside the floats
				// over its height: it sits below them
				nb := in.bfc.nextBottom(y)
				if math.IsInf(nb, 1) {
					return test
				}
				y = nb
				in.y = y - e.mt
				in.strut = marginStrut{}
				continue
			}
			if ch.Kind != BoxReplaced && c.beside < 3 && !ch.OutOfFlow {
				if c.fitBesideFloats(ch, &test, &e, y, in, -1) {
					return test
				}
				nb := in.bfc.nextBottom(y)
				if math.IsInf(nb, 1) {
					return test
				}
				y = nb
				in.y = y - e.mt
				in.strut = marginStrut{}
				continue
			}
			return test // auto width fills the space beside the floats
		}
		if need <= test.cbW+1e-9 {
			if ch.Kind != BoxReplaced && !ch.OutOfFlow && st.Display != DisplayTable && c.beside < 3 && (isBFCRoot(ch, false) || c.isIsland(ch)) {
				if c.fitBesideFloats(ch, &test, &e, y, in, need) {
					return test
				}
			} else {
				return test
			}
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

// pullFloatsBeside places the queued floats that sit where a collapsed-through
// block left them at y, the border edge of ch, when ch still fits beside them
// there: a float adjoining a box that makes a formatting context follows the
// margin of that box (CSS 2.2 section 9.5). It reports whether it did; when
// the box would not fit it leaves everything as it found it.
func (c *layoutCtx) pullFloatsBeside(ch *Box, in flowIn, y float64) bool {
	any := false
	for i := range c.fq {
		if c.fq[i].stamped && c.fq[i].y != y {
			any = true
			break
		}
	}
	if !any {
		return false
	}
	q := append([]queuedFloat(nil), c.fq...)
	nf, held := len(in.bfc.floats), make([]int, len(q))
	for i := range q {
		held[i] = len(q[i].holder.Children)
	}
	for i := range c.fq {
		c.fq[i].stamped = false
	}
	c.flushFloats(y)
	res := c.avoidFloats(ch, in)
	if res.y == in.y && res.strut == in.strut {
		return true
	}
	// Below the floats after all: put them back where they were.
	in.bfc.floats = in.bfc.floats[:nf]
	for i := range q {
		q[i].holder.Children = q[i].holder.Children[:held[i]]
	}
	c.fq = append(c.fq[:0], q...)
	return false
}

// pullShifted moves the floats that collapsed-through blocks set since pl0 to
// y, the border edge of ch, when ch fits beside them there; otherwise it
// leaves them where they were (CSS 2.2 section 9.5).
func (c *layoutCtx) pullShifted(ch *Box, in flowIn, y float64, pl0 int) {
	recs := c.pulls[pl0:]
	var moved []float64
	for i := range recs {
		d := 0.0
		if r := &recs[i]; r.k0 < len(r.bfc.floats) {
			d = y - r.bfc.floats[r.k0].y0
		}
		moved = append(moved, d)
		recs[i].shift(d)
	}
	res := c.avoidFloats(ch, in)
	if res.y == in.y && res.strut == in.strut {
		c.pulls = c.pulls[:pl0]
		return
	}
	for i := range recs {
		recs[i].shift(-moved[i])
	}
}

// fitBesideFloats settles where a box that makes a formatting context sits
// beside floats when its height decides which floats it meets. The box first
// takes the room at its top edge; if, at the height that gives it, it would
// overlap a float that starts lower, it is laid out again in the room left
// over its whole height (CSS 2.2 section 9.5: the border box must not
// overlap the margin box of any float in the same formatting context). A
// box of auto width shrinks to that room; a box of another width needs room
// for its margin box, given as need. It reports false when the box has no
// room beside the floats at y, so it belongs below them.
func (c *layoutCtx) fitBesideFloats(ch *Box, test *flowIn, e *edgeSet, y float64, in flowIn, need float64) bool {
	cbL, cbR := in.cbX, in.cbX+in.cbW
	l, r := in.bfc.edges(cbL, cbR, y, y)
	if l2, r2 := in.bfc.edges(cbL, cbR, y, math.Inf(1)); l2 == l && r2 == r {
		return true
	}
	c.beside++
	defer func() { c.beside-- }()
	for iter := 0; iter < 8; iter++ {
		out := c.layoutBlock(ch, *test)
		l2, r2 := in.bfc.edges(cbL, cbR, y, y+out.frag.H)
		if l2 <= l && r2 >= r {
			return true
		}
		if need < 0 && r2-l2 <= 0 {
			return false
		}
		l, r = math.Max(l, l2), math.Min(r, r2)
		ml, mr := 0.0, 0.0
		if !e.mlAuto {
			ml = math.Min(math.Max(e.ml, 0), l-cbL)
		}
		if !e.mrAuto {
			mr = math.Min(math.Max(e.mr, 0), cbR-r)
		}
		test.cbX, test.cbW = l-ml, r-l+ml+mr
		if need >= 0 && need > test.cbW+1e-9 {
			return false
		}
	}
	return true
}

// narrowTableBesideFloats narrows an auto-width table to the room that the
// floats leave over the table's whole height, not only at its top edge, as
// long as the table stays at least as wide as its minimum content width
// (CSS 2.2 section 9.5: the border box of a table must not overlap floats).
// It reports false when the table cannot fit beside the floats at y.
func (c *layoutCtx) narrowTableBesideFloats(ch *Box, test *flowIn, y float64, in flowIn) bool {
	e := resolveEdges(ch.Style, in.cbW)
	for iter := 0; iter < 8; iter++ {
		out := c.layoutBlock(ch, *test)
		h := out.frag.H + e.mt + e.mb
		w := out.frag.W + math.Max(e.ml, 0) + math.Max(e.mr, 0)
		l, r := in.bfc.edges(in.cbX, in.cbX+in.cbW, y, y+h)
		if w > r-l+1e-9 {
			if r-l >= test.cbW-1e-9 {
				return false
			}
			// narrower room over the whole height: try the table at that width
			test.cbX, test.cbW = l, r-l
			continue
		}
		if r-l >= test.cbW-1e-9 && l <= test.cbX+1e-9 {
			return true
		}
		test.cbX, test.cbW = l, r-l
	}
	return false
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
	c.p.sawFloat = true
	st := b.Style
	e := resolveEdges(st, in.cbW)
	fb := c.p.fpool.getBFC()
	fin := flowIn{bfc: fb, cbX: 0, cbW: in.cbW, cbH: in.cbH, cbHDef: in.cbHDef, shrink: true, dir: in.dir}
	var out blockOut
	if b.Kind == BoxReplaced {
		out = c.layoutReplacedBlock(b, fin)
	} else {
		out = c.layoutBlock(b, fin)
	}
	c.p.fpool.putBFC(fb)
	f := out.frag
	mw := f.W + e.ml + e.mr
	mh := f.H + e.mt + e.mb
	y := in.y
	if st.Clear != ClearNone {
		if cy := in.bfc.clearY(st.Clear); !math.IsInf(cy, -1) && cy > y {
			y = cy
		}
	}
	if !b.cd().initialLetter {
		// A float does not sit beside an initial letter on its own side: it
		// moves below the letter's exclusion (CSS Inline 3 section 7.9.3).
		for i := range in.bfc.floats {
			if r := &in.bfc.floats[i]; r.initial && r.side == st.Float && y < r.y1 && y+mh > r.y0 {
				y = r.y1
			}
		}
	}
	lastTop, hasLast := in.bfc.lastTop, in.bfc.hasLastTop
	if b.cd().initialLetter {
		in.bfc.hasLastTop = false
	}
	anchor := c.parFloats[b]
	var x, py float64
	if anchor != nil {
		// A float that flows apart from the content stacks only with the
		// floats of its own group, which start the column it is pushed to.
		if anchor == b || in.bfc.aside == nil {
			in.bfc.aside = &bfcState{}
		}
		x, py = in.bfc.aside.place(st.Float, mw, mh, y, in.cbL, in.cbR)
	} else {
		x, py = in.bfc.place(st.Float, mw, mh, y, in.cbL, in.cbR)
	}
	rec := floatRec{side: st.Float, x0: x, x1: x + mw, y0: py, y1: py + mh, initial: b.cd().initialLetter}
	if st.ShapeOutside != "" && in.bfc.shapeSegs < maxBFCShapeSegments {
		// CSS Shapes 1 section 6.1: line boxes wrap by the float area.
		if sh := c.buildFloatShape(b, &e, Rect{x, py, mw, mh}, Rect{x + e.ml, py + e.mt, f.W, f.H}, in.cbW); sh != nil {
			rec.shape = sh
		}
	}
	if anchor != nil {
		in.bfc.aside.add(rec)
	} else {
		in.bfc.add(rec)
	}
	if b.cd().initialLetter {
		in.bfc.lastTop, in.bfc.hasLastTop = lastTop, hasLast
	}
	f.absX, f.absY = x+e.ml, py+e.mt
	// the float's own fragment offsets are relative already
	return f
}

// layoutReplacedBlock sizes a replaced element that is block-level or
// floated.
func (c *layoutCtx) layoutReplacedBlock(b *Box, in flowIn) blockOut {
	st := b.Style
	// Percentages resolve against the containing block's width, which an
	// absolutely positioned box's available width (between its insets) is not
	// (CSS 2.2 section 10.3.8). A width that stretches fills that available
	// width.
	pw := in.cbW
	if in.hasPct && in.absPct && st.Width.Kind != LengthStretch {
		pw = in.pctW
	}
	e := resolveEdges(st, pw)
	if in.mtrim&sideTop != 0 {
		e.mt = 0
	}
	if in.mtrim&sideBottom != 0 {
		e.mb = 0
	}
	cw, ch := c.replacedSize(b, &e, pw, in.cbH, in.cbHDef)
	if in.cbCell && !in.cbHDef && st.Height.HasPercent() {
		// Sized as auto for now; the cell lays out again at its final height
		// (CSS Tables 3 section 3.10.2).
		c.zeroPct++
	}
	if b.control || in.semiStretch {
		// A grid stretches a form control in its area like a non-replaced
		// box (CSS Grid 2 section 6.2, as browsers do for controls).
		if in.hasFixedW {
			cw = math.Max(0, in.fixedW-e.bpH())
		}
		if in.hasFixedH {
			ch = math.Max(0, in.fixedH-e.bpV())
		}
	}
	sw, sh := st.Width, st.Height
	if b.Node != NoNode && c.p.tree.nodes[b.Node].tag == "canvas" {
		// The size attributes of a canvas are not CSS sizes.
		sw, sh = c.p.replacedSpecified(b, false)
	}
	if in.ratioFromH && in.hasFixedH && !b.control && sh.Kind == LengthAuto && sw.Kind == LengthAuto {
		// Without a ratio the other axis keeps its own size.
		ch = math.Max(0, in.fixedH-e.bpV())
		if r := c.replacedInfo(b).ratio; r > 0 {
			cw = ch * r
		}
	}
	if in.ratioFromW && in.hasFixedW && !b.control && sh.Kind == LengthAuto && sw.Kind == LengthAuto {
		cw = math.Max(0, in.fixedW-e.bpH())
		if r := c.replacedInfo(b).ratio; r > 0 {
			ch = cw / r
		}
	}
	if !b.control && !b.OutOfFlow && b.Parent != nil && b.Parent.Style != nil && b.Parent.Style.IsGridContainer() && sh.Kind == LengthAuto && sw.Kind == LengthAuto {
		// An axis the grid stretches without the ratio following takes the
		// area's size: stretching in both axes ignores the ratio (CSS Grid 2
		// section 6.2).
		if in.hasFixedW && !in.ratioFromW {
			cw = math.Max(0, in.fixedW-e.bpH())
		}
		if in.hasFixedH && !in.ratioFromH {
			ch = math.Max(0, in.fixedH-e.bpV())
		}
	}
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
	case !in.shrink && !e.mlAuto && !e.mrAuto:
		ml += webkitShift(b.Parent, &e, free)
	}
	_ = mr
	s0 := in.strut.add(e.mt)
	by := in.y + s0.sum()
	if st.Clear != ClearNone && st.Float == FloatNone && !b.OutOfFlow && in.bfc != nil {
		// A block-level replaced box that clears floats goes below them; the
		// clearance replaces its top margin (CSS 2.2 section 9.5.2).
		c.flushFloats(by)
		if fy := in.bfc.clearY(st.Clear); !math.IsInf(fy, -1) && fy > by {
			by = fy
		}
	}
	f := &Fragment{Kind: FragBox, Node: b.Node, Box: b, W: bw, H: ch + e.bpV()}
	f.padL, f.padT = e.bl+e.pl, e.bt+e.pt
	f.contW, f.contH = cw, ch
	f.hasBase, f.baseline, f.lastBase = true, f.H, f.H
	if t := c.p.tree; b.Node != NoNode && t.nodes[b.Node].tag == "svg" {
		c.svgShapes(b, f)
		c.svgForeign(b, f)
	}
	bx := in.cbX + ml
	f.absX, f.absY = bx, by
	b.dirty, b.sub = false, false
	return blockOut{frag: f, x: bx, topY: by, botY: by + f.H, endStrut: marginStrut{}.add(e.mb)}
}

// boxEncloses reports whether outer is box or one of its ancestors. The walk
// is bounded so a corrupt parent chain cannot loop.
func boxEncloses(outer, box *Box) bool {
	for i := 0; box != nil && i < 1<<12; i++ {
		if box == outer {
			return true
		}
		box = box.Parent
	}
	return false
}

// inlinePieces finds the first and last fragments of the inline box under
// holder, in holder's coordinates: the first is the topmost then leftmost, the
// last the lowest then rightmost.
func inlinePieces(holder *Fragment, box *Box) (first, last *Rect) {
	type fr struct {
		f      *Fragment
		ox, oy float64
	}
	stack := []fr{{holder, 0, 0}}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, ch := range cur.f.Children {
			x, y := cur.ox+ch.X, cur.oy+ch.Y
			if ch.Kind == FragInline && ch.Box != nil && ch.Box.Node == box.Node && ch.Box.Node != NoNode {
				r := Rect{x, y, ch.W, ch.H}
				if first == nil || y < first.Y || y == first.Y && x < first.X {
					rr := r
					first = &rr
				}
				if last == nil || y > last.Y || y == last.Y && x > last.X {
					rr := r
					last = &rr
				}
			}
			if ch.Kind == FragLine || ch.Kind == FragInline || ch.Kind == FragColumn || ch.Kind == FragBox && ch.Box != nil && (ch.Box.Anonymous && ch.Box.Kind == BoxBlock || boxEncloses(ch.Box, box)) {
				// The anonymous blocks a block inside the inline box makes
				// hold the other pieces of the inline box.
				stack = append(stack, fr{ch, x, y})
			}
		}
	}
	return first, last
}

// inlineCBRect returns the containing block an inline box makes for
// absolutely positioned descendants, in the coordinates of the block
// fragment holding its lines: from the padding-box top-left corner of its
// first fragment to the bottom-right corner of its last (CSS 2.2 section
// 10.1, item 4, for a left-to-right inline box; mirrored for right-to-left).
//
// An inline box split around a block has a first piece before the block
// that may hold no line; firstAt, when set, is where that piece starts.
func inlineCBRect(holder *Fragment, box *Box, firstAt *Rect) (Rect, bool) {
	first, last := inlinePieces(holder, box)
	if first == nil {
		return Rect{}, false
	}
	if firstAt != nil {
		first = firstAt
	}
	st := box.Style
	bl, bt := borderUsed(st, EdgeLeft), borderUsed(st, EdgeTop)
	br, bb := borderUsed(st, EdgeRight), borderUsed(st, EdgeBottom)
	x0, y0 := first.X+bl, first.Y+bt
	x1, y1 := last.X+last.W-br, last.Y+last.H-bb
	if holder.Box != nil && holder.Box.Style.Direction == DirectionRTL {
		x0, x1 = first.X+first.W-br, last.X+bl
	}
	// When the last fragment ends before the first starts, the corners swap
	// (observed in browsers).
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}, true
}

// chainStrut adds to s the top margins of the first in-flow children that
// collapse with the top margin of b: a chain of blocks with no border or
// padding at the top and no clearance of their own (CSS 2.2 section 8.3.1).
// The walk is iterative and stops at the first box that ends the chain.
func (c *layoutCtx) chainStrut(b *Box, s marginStrut, w float64, bfc *bfcState, y float64) marginStrut {
	cur := b
	// A box with clearance does not collapse with the chain, but one the
	// floats do not reach has none: it joins when the whole chain's margins
	// carry it past the floats it clears (CSS 2.2 section 8.3.1).
	var clearing []Clear
	var before marginStrut
	hasBefore := false
	for steps := 0; steps < 64; steps++ {
		var next *Box
		for _, ch := range cur.Children {
			if ch.Style.Display == DisplayNone || ch.OutOfFlow {
				continue
			}
			next = ch
			break
		}
		if next == nil || isInlineLevelBox(next) || next.Style.Display != DisplayBlock || isBFCRoot(next, false) {
			break
		}
		if next.Style.Clear != ClearNone {
			if bfc == nil {
				break
			}
			if !hasBefore {
				before, hasBefore = s, true
			}
			clearing = append(clearing, next.Style.Clear)
		}
		ne := resolveEdges(next.Style, w)
		s = s.add(ne.mt)
		if ne.bt != 0 || ne.pt != 0 {
			break
		}
		cur = next
	}
	for _, cl := range clearing {
		if fy := bfc.clearY(cl); !math.IsInf(fy, -1) && y+s.sum() < fy {
			// Clearance happens after all, which ends the chain at the first
			// box that clears.
			return before
		}
	}
	return s
}

// placeRubyColumn takes the annotation boxes (ruby-text) of a ruby column out
// of its flow: the ones over the base sit above it, the ones under it below,
// and none adds to the column's height, which is the base's (CSS Ruby 1
// section 3.2; the annotation over the base reaches one pixel into it, as
// browsers show). It records how far the annotations reach and returns the
// height they took in the stacked flow, so the caller can remove it; end is
// where the column's flow ends.
func (c *layoutCtx) placeRubyColumn(f *Fragment, end float64) float64 {
	isRT := func(k *Fragment) bool { return k.Box != nil && k.Box.Style.Display == DisplayRubyText }
	var ho, hu float64
	nOver := 0
	for nOver < len(f.Children) && isRT(f.Children[nOver]) {
		ho += f.Children[nOver].H
		nOver++
	}
	baseSeen := false
	// Annotations under the base reach into it when the base's content
	// area is taller than its em (observed in browsers: 1px for Liberation
	// Sans, none for Ahem whose content area is exactly 1em).
	underOverlap, underLead := 0.0, 0.0
	underDrop, underReach, haveDrop := 0.0, -1.0, false
	underShift := 0.0
	// The column stacks each annotation by the height its line gave it, which
	// is taller or shorter than its content-area box when its line height is.
	advance := func(i int) float64 {
		if i+1 < len(f.Children) {
			return f.Children[i+1].absY - f.Children[i].absY
		}
		return end - f.Children[i].absY
	}
	huAdv := 0.0
	for i := nOver; i < len(f.Children); i++ {
		k := f.Children[i]
		if !isRT(k) {
			if !baseSeen && k.Box != nil && !holdsAtomicInline(k) {
				if bm := c.metricsFor(k.Box.Style); bm.ascent+bm.descent > k.Box.Style.FontSize+0.01 {
					underOverlap = 1
				}
				if bm := c.metricsFor(k.Box.Style); !holdsRuby(k) && (!k.Box.Style.WritingMode.Vertical() && k.Box.Style.Emph.Mark == "" || !k.Box.Style.LineHeightNormal && halfLeadingRoom((k.H-bm.ascent-bm.descent)/2) > 0) {
					// The annotation hangs from the base's content area, which
					// sits in the line's leading with the half-leading rounded
					// down; the base's box is the line height.
					ca := bm.ascent + bm.descent
					hl := math.Floor((k.H - ca) / 2)
					underDrop, haveDrop = k.H-hl-ca, true
					if hl < 0 {
						// A line shorter than the content area leaves the
						// box above the line's top in browsers; here the box
						// stays on it, so the annotation sits that much
						// further up to land where it does there.
						underDrop -= hl
					}
				}
				if holdsRuby(k) {
					// The base holds a ruby: the outer annotation under it
					// stands outside the inner ones.
					if bot, ok := innerRubyBottom(k); ok {
						underDrop, haveDrop = -bot, true
					}
				}
				// A last line takes the annotation as far as it reaches beyond
				// the leading a line-height taller than the em leaves below the
				// base's text (observed in browsers: 2px for a 24px line of
				// 20px text, in either font).
				if lead := math.Floor((k.H-k.Box.Style.FontSize)/2 + 0.01); lead > underLead && !k.Box.Style.WritingMode.Vertical() && !holdsRuby(k) {
					underLead = lead
				}
			}
			baseSeen = true
		} else if baseSeen {
			hu += k.H
			huAdv += advance(i)
			if haveDrop && underReach < 0 && k.Box != nil && k.Box.Style != nil {
				underReach = c.rubyUnderReach(k.Box.Style)
			}
		}
	}
	if !baseSeen {
		return 0
	}
	if haveDrop && underReach >= 0 {
		// Annotation boxes under a base reach up into its content area by
		// what their own font holds above 0.8em (observed in browsers: 2px
		// for 20px Liberation Sans text at any line height, 1px for 10px,
		// none for Ahem), wherever the line's leading puts the base.
		underShift = underDrop + underReach
		if underShift >= hu && underDrop <= 0 {
			// A line with no room below the base's content area leaves the
			// annotation hanging from the line's bottom, lifted only by the
			// base's content area being taller than its em.
			underShift = underOverlap
		}
	} else {
		if underLead >= hu {
			underLead = 0
		}
		underShift = math.Max(underOverlap, underLead)
	}
	for _, k := range f.Children[nOver:] {
		if isRT(k) {
			k.absY -= underShift
		}
	}
	for _, k := range f.Children[nOver:] {
		k.absY -= ho
	}
	if last := f.Children[len(f.Children)-1]; isRT(last) && len(f.Children) > nOver+1 {
		baseBot := math.Inf(-1)
		for _, k := range f.Children[nOver:] {
			if !isRT(k) {
				baseBot = math.Max(baseBot, k.absY+k.H)
			}
		}
		f.cdw().rubyBotRel, f.cdw().rubyHasUnder = last.absY+last.H-baseBot, true
	}
	// The annotation's baseline-side edge reaches into the base by what the
	// base's content area holds above 0.8em (observed in browsers: 2px at
	// 20px Liberation Sans, none for Ahem whose ascent is 0.8em, and 1px at
	// 16px; fonts differ by a pixel or two at large sizes).
	overlap := 1.0
	if bm := c.metricsFor(f.Children[nOver].Box.Style); f.Children[nOver].Box != nil {
		overlap = math.Max(1, math.Round(bm.ascent-0.8*f.Children[nOver].Box.Style.FontSize))
	}
	for _, k := range f.Children[:nOver] {
		if holdsAtomicInline(k) {
			// An annotation made of boxes sits right on top of the base.
			overlap = 0
		}
	}
	// A base on a line taller than its content area holds the annotation
	// against that area: the half-leading takes room the annotation would
	// otherwise add to the line (observed in browsers).
	overHL := 0.0
	if b := f.Children[nOver]; b.Box != nil && b.Box.Style != nil && !holdsAtomicInline(b) && !b.Box.Style.LineHeightNormal {
		if !holdsRuby(b) {
			bm := c.metricsFor(b.Box.Style)
			overHL = halfLeadingRoom((b.H - bm.ascent - bm.descent) / 2)
		} else if top, ok := innerRubyTop(b); ok {
			// The base holds a ruby: the outer annotation stands outside the
			// inner ones, which hang from the inner base's content area.
			overHL = top
		}
	}
	if overHL > 0 {
		// Hung from the content area, the annotation reaches into the base by
		// what its font holds above 0.8em and no more (observed in browsers:
		// none for Ahem).
		overlap = math.Max(0, math.Round(c.metricsFor(f.Children[nOver].Box.Style).ascent-0.8*f.Children[nOver].Box.Style.FontSize))
		for _, k := range f.Children[:nOver] {
			if holdsAtomicInline(k) {
				overlap = 0
			}
		}
	}
	cur := f.Children[nOver].absY + overlap + overHL
	for i := nOver - 1; i >= 0; i-- {
		cur -= f.Children[i].H
		f.Children[i].absY = cur
	}
	if nOver > 0 {
		f.cdw().rubyTopRel = f.Children[0].absY - f.Children[nOver].absY
		if overHL > 0 {
			f.cdw().rubyHung, f.cdw().rubyOverlap = true, overlap
		}
	}
	grows := true
	for _, k := range f.Children[:nOver] {
		// An annotation written straight in a base container sits in a ruby
		// of its own inside that base, where it does not grow the line
		// (observed in browsers).
		if k.Box.cd().rtImproper {
			grows = false
		}
	}
	if ho > 0 && grows {
		// The line is grown by the annotation's em height, not its content
		// area, when the font's content area is more than a pixel taller
		// than the em (observed in browsers: 17px of growth for 20px
		// annotations over 20px text, with 22px high annotations, and 37px for
		// 40px ones, 44px high).
		free := 0.0
		for _, k := range f.Children[:nOver] {
			if d := k.H - k.Box.Style.FontSize; d > 1 && !holdsAtomicInline(k) {
				free += d + 2
			}
		}
		f.cdw().rubyOver = ho - overlap - free
	}
	flowH := ho + huAdv
	if hu > 0 {
		hu -= underShift
	}
	f.cdw().rubyUnder = hu
	if hu > 0 && !rubyHoldsAtomic(f) && !f.Children[nOver].Box.Style.WritingMode.Vertical() {
		em := 0.0
		if b := f.Children[nOver]; b.Box != nil && b.Box.Style != nil {
			em = b.Box.Style.FontSize
		}
		rt := 0.0
		for _, k := range f.Children[nOver:] {
			if isRT(k) && k.Box != nil && k.Box.Style != nil {
				rt += k.Box.Style.FontSize
			}
		}
		f.cdw().rubyUnderEm = em + rt
	}
	// Emphasis marks on the base stand outside its annotations, as one more
	// annotation on that side would (CSS Text Decoration 3 section 3.2): the
	// line grows by their reach beyond the annotations.
	if bs := f.Children[nOver].Box.Style; bs != nil && bs.Emph.Mark != "" && !bs.WritingMode.Vertical() {
		mm := c.p.fonts.resolve(bs).metrics(bs.FontSize / 2)
		// Observed in browsers: the line grows by a mark, and by another
		// annotation height less the overlap, beyond the annotations.
		reach := 2*(mm.ascent+mm.descent) - overlap
		if c.emphasisUnder(bs) {
			if hu > 0 {
				f.cdw().rubyUnder += reach
			}
		} else if ho > 0 {
			f.cdw().rubyOver += reach
		}
	}
	if overHL > 0 && f.cd().rubyOver > 0 {
		f.cdw().rubyOver = math.Max(0, f.cd().rubyOver-overHL)
	}
	return flowH
}

// rubyReach finds how far the annotations of a ruby container's columns reach
// beyond its box, for the line the container sits in.
func rubyReach(f *Fragment) {
	if f.cold != nil {
		f.cdw().rubyOver, f.cdw().rubyUnder, f.cdw().rubyUnderEm = 0, 0, 0
		f.cdw().rubyHung = false
	}
	for _, l := range f.Children {
		for _, g := range l.Children {
			if g.cd().rubyOver > 0 {
				f.cdw().rubyOver = math.Max(f.cd().rubyOver, g.cd().rubyOver-(l.Y+g.Y))
			}
			if g.cd().rubyHung {
				f.cdw().rubyHung, f.cdw().rubyOverlap = true, g.cd().rubyOverlap
			}
			if g.cd().rubyUnder > 0 {
				f.cdw().rubyUnder = math.Max(f.cd().rubyUnder, g.cd().rubyUnder-(f.H-(l.Y+g.Y+g.H)))
				f.cdw().rubyUnderEm = math.Max(f.cd().rubyUnderEm, g.cd().rubyUnderEm)
			}
		}
	}
}

// multicolBaselines finds the baselines of the first and the last child
// fragment of the columns (and spanners) that has one, in the coordinates of
// the container's content box. The first baseline is that of the first
// column that opens with a box that has one, so a column that starts with an
// empty box does not hide the lines that open the next column; when no column
// opens with one, the first box with a baseline in the first column that has
// any.
func multicolBaselines(kids []*Fragment) (first, last float64, ok bool) {
	found := false
	for _, k := range kids {
		y := k.absY
		if k.Kind != FragColumn {
			// a spanner: its own baseline
			if k.hasBase {
				if !found {
					first, found = k.absY+k.baseline, true
				}
				last, ok = k.absY+k.lastBase, true
			}
			continue
		}
		if !found && len(k.Children) > 0 && k.Children[0].hasBase {
			first, found = y+k.Children[0].Y+k.Children[0].baseline, true
		}
		for _, c := range k.Children {
			if c.hasBase {
				last, ok = y+c.Y+c.lastBase, true
			}
		}
	}
	if found {
		return first, last, true
	}
	// No column opens with a box that has a baseline.
	ok = false
	for _, k := range kids {
		y := k.absY
		if k.Kind != FragColumn {
			continue
		}
		for _, c := range k.Children {
			if c.hasBase {
				if !ok {
					first = y + c.Y + c.baseline
				}
				ok = true
				break
			}
		}
		if ok {
			break
		}
	}
	return first, last, ok
}

// quirksFill returns the border-box height html or body takes in quirks mode
// when its height is auto: what the viewport leaves after the margins,
// borders and padding around it. The second result is false for any other
// box and outside quirks mode.
func (c *layoutCtx) quirksFill(b *Box, e *edgeSet, in flowIn) (float64, bool) {
	if !c.p.quirks || b.Node == NoNode || b.Style.Height.Kind != LengthAuto || in.hasFixedH || c.frame.Vertical() {
		return 0, false
	}
	switch {
	case b == c.p.rootBox:
		return math.Max(0, c.vh-e.mt-e.mb), true
	case b.Parent == c.p.rootBox && c.p.tree.nodes[b.Node].tag == "body" && b.Parent.Style != nil:
		pe := edgeSetNoPercent(b.Parent.Style)
		return math.Max(0, c.vh-pe.mt-pe.mb-pe.bpV()-e.mt-e.mb), true
	}
	return 0, false
}

// blockStaticAlign gives the alignment of an out-of-flow child of a block
// container: the self-alignment of a box without insets places it in the
// content box of its container (CSS Position 3 section 4.1). It is nil when
// the container is a flex or grid container, which place their own children,
// or when no axis moves the box off its flow position.
func blockStaticAlign(cst *Style, ch *Box) *gridAbs {
	gs := ch.Style.Grid
	// At its static position a box has no anchor to centre on: anchor-center
	// behaves as center (CSS Anchor Positioning 1 section 4.2).
	gs.AlignSelf = demoteAnchorCenter(gs.AlignSelf)
	js := demoteAnchorCenter(gs.JustifySelf)
	if js.Kind == AlignAuto {
		// The container's justify-items gives the inline axis its default;
		// align-items does not reach the block axis of a block container.
		js = cst.Grid.JustifyItems
	}
	if cst.IsFlexContainer() || cst.IsGridContainer() || !js.activeStatic() && !gs.AlignSelf.activeStatic() {
		return nil
	}
	return &gridAbs{sx: js, sy: gs.AlignSelf, flow: true}
}

// hasPositionedKids reports whether a box has a floated or out-of-flow child.
func hasPositionedKids(b *Box) bool {
	for _, ch := range b.Children {
		if ch.OutOfFlow || ch.Style.Float != FloatNone {
			return true
		}
	}
	return false
}

// blockAlignContentApplies reports whether align-content moves the content
// of a block container: it must be centred or end-aligned, and the box must
// not be a multi-column container.
func blockAlignContentApplies(st *Style, al Alignment) bool {
	switch al.Kind {
	case AlignCenter, AlignEnd, AlignFlexEnd, AlignFlowEnd:
	default:
		return false
	}
	return st.ColumnCount == 0 && !st.ColumnWidthSet
}

// sizeContainedListbox reports whether b is a listbox select under size
// containment.
func (c *layoutCtx) sizeContainedListbox(b *Box) bool {
	if b.Style.Contain&ContainSize == 0 || b.Node == NoNode {
		return false
	}
	cc := c.p.control(b.Node)
	return cc != nil && cc.kind == ckSelectList
}

// holdsAtomicInline reports whether a line of f holds an atomic inline-level
// box such as an inline-block: the box then is as tall as its lines, which
// those boxes make taller than the font's content area (CSS Ruby 1 section
// 3.1).
func holdsAtomicInline(f *Fragment) bool {
	for _, l := range f.Children {
		if l.Kind != FragLine {
			continue
		}
		for _, k := range l.Children {
			if k.Kind == FragBox && k.Box != nil && k.Box.Atomic && !k.Box.rubyCol && k.Box.Style.Display != DisplayRuby && k.H > 0 {
				return true
			}
		}
	}
	return false
}

// collapsesThrough reports whether a block's own margins and those of its
// descendants all collapse through it: no border, padding, height or inline
// content, and no box that makes a formatting context (CSS 2.2 section 8.3.1).
// The walk is bounded in depth; a deeper tree counts as not collapsing.
func (c *layoutCtx) collapsesThrough(b *Box) bool {
	var stack [32]*Box
	n := 1
	stack[0] = b
	for n > 0 {
		n--
		x := stack[n]
		st := x.Style
		if x.Kind == BoxReplaced || st.Display != DisplayBlock || isBFCRoot(x, false) || st.Clear != ClearNone {
			return false
		}
		if e := resolveEdges(st, 0); e.bt != 0 || e.pt != 0 || e.bb != 0 || e.pb != 0 {
			return false
		}
		if st.Height.Kind != LengthAuto && !(st.Height.Kind == LengthPx && st.Height.Px == 0) {
			return false
		}
		if st.MinHeight.Kind != LengthAuto && !(st.MinHeight.Kind == LengthPx && st.MinHeight.Px == 0) {
			return false
		}
		for _, ch := range x.Children {
			if ch.Style.Display == DisplayNone || ch.OutOfFlow || blankBlock(ch, 0) {
				continue
			}
			if isInlineLevelBox(ch) || n >= len(stack) {
				return false
			}
			stack[n] = ch
			n++
		}
	}
	return true
}

// rubyColTaller reports whether a column of a ruby container is taller than
// h, which the container's own font would make it: a base set in a larger font
// makes the container as tall as its column.
func rubyColTaller(f *Fragment, h float64, st *Style, normalLH float64) bool {
	// A base as tall as the container's own line is leading, not content.
	if !st.LineHeightNormal && st.LineHeight > h {
		h = st.LineHeight
	}
	if normalLH > h {
		h = normalLH
	}
	for _, l := range f.Children {
		for _, k := range l.Children {
			if k.Box == nil || !k.Box.rubyCol {
				continue
			}
			// Annotations hang off the column; only its bases set its height.
			for _, g := range k.Children {
				if g.Box != nil && g.Box.Style.Display != DisplayRubyText && g.H > h+0.01 {
					return true
				}
			}
		}
	}
	return false
}

// onlyEmptyLines reports whether a box holds nothing but lines of no height,
// such as the line of an empty inline box.
func onlyEmptyLines(f *Fragment) bool {
	for _, ch := range f.Children {
		if ch.Kind != FragLine || ch.H != 0 {
			return false
		}
	}
	return true
}

// relativeY is the offset of a child from the top of its parent, from the
// absolute positions layout works in. Subtracting two positions leaves a few
// units in the last place that depend on how far down the document the parent
// sits, so the same parent laid out at two heights, as a relayout and a fresh
// layout do, would not agree to the last bit. The offset is cut to a billionth
// of a pixel so it is the same at every height.
func relativeY(absY, originY, shift float64) float64 {
	r := math.Round(float64((absY-originY)+shift)*1e9) / 1e9
	if r == 0 {
		return 0 // not -0
	}
	return r
}

// startsWithLine reports whether the first in-flow child of a list item is
// inline content in an anonymous block, as in "B" followed by a block: the
// outside marker then belongs to that first line and follows its start edge
// (CSS Lists 3 section 3.1) instead of staying at the border edge.
func startsWithLine(b *Box) bool {
	for _, ch := range b.Children {
		if ch.OutOfFlow {
			continue
		}
		return ch.Anonymous && ch.Kind == BoxBlock && !ch.Atomic && hasInlineContent(ch)
	}
	return false
}

// rubyHoldsAtomic reports whether a base or an annotation of the column is
// made of boxes (an inline-block, an image) rather than text.
func rubyHoldsAtomic(f *Fragment) bool {
	for _, k := range f.Children {
		if holdsAtomicInline(k) {
			return true
		}
	}
	return false
}

// holdsRuby reports whether a base box has a ruby container of its own in it
// (nested ruby). The leading below text is what an annotation reaches into;
// the base of a nested ruby has the inner annotations there instead.
func holdsRuby(f *Fragment) bool {
	for _, k := range f.Children {
		if (k.Box != nil && k.Box.Style != nil && k.Box.Style.Display == DisplayRubyText) || holdsRuby(k) {
			return true
		}
	}
	return false
}

// innerRubyBottom is innerRubyTop for annotations under the base: how far the
// bottom of the inner ruby's lowest annotation lies below the bottom of b.
func innerRubyBottom(b *Fragment) (float64, bool) {
	type ent struct {
		f     *Fragment
		off   float64
		depth int
	}
	stack := []ent{{b, 0, 0}}
	for len(stack) > 0 {
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, k := range e.f.Children {
			if k.Box != nil && k.Box.rubyCol && k.cold != nil && k.cold.rubyHasUnder {
				for _, g := range k.Children {
					if g.Box != nil && g.Box.Style.Display != DisplayRubyText {
						return e.off + k.Y + g.Y + g.H + k.cold.rubyBotRel - b.H, true
					}
				}
			}
			if e.depth < 8 {
				stack = append(stack, ent{k, e.off + k.Y, e.depth + 1})
			}
		}
	}
	return 0, false
}

// innerRubyTop finds the first ruby column inside the base fragment b that has
// annotations over its base and returns how far the top of those annotations
// lies below the top of b, less the overlap the outer annotation will add
// back: where the outer annotation's lower edge should stand. The walk is
// bounded in depth.
func innerRubyTop(b *Fragment) (float64, bool) {
	type ent struct {
		f     *Fragment
		off   float64
		depth int
	}
	stack := []ent{{b, 0, 0}}
	for len(stack) > 0 {
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, k := range e.f.Children {
			if k.Box != nil && k.Box.rubyCol && k.cold != nil {
				for _, g := range k.Children {
					if g.Box != nil && g.Box.Style.Display != DisplayRubyText {
						return e.off + k.Y + g.Y + k.cold.rubyTopRel, true
					}
				}
			}
			if e.depth < 8 {
				stack = append(stack, ent{k, e.off + k.Y, e.depth + 1})
			}
		}
	}
	return 0, false
}
