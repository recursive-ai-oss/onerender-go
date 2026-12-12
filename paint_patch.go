package onerender

// Typing patches.
//
// A letter typed into one paragraph of a large editing host changes the text
// of that paragraph and nothing else: the paragraph keeps its box, and so do
// all the others. Painting the whole page again for it costs time in
// proportion to the page. Instead a full paint notes, for every block that
// holds only lines of text, which items its lines made, and a layout that
// changed nothing but the lines of such blocks says so; the next paint then
// paints those lines alone and overwrites their items where they stand.
//
// The patch is only taken when it provably gives the list a full paint would:
// the layout moved no box, changed no scroll extent, and each repainted run
// has the same number of items with the same ids as before. Anything else
// paints in full.

// maxPatchFrags bounds the line fragments one patch counts; a larger edit is
// painted in full.
const maxPatchFrags = 4096

// maxPatchBlocks is how many blocks one patch may repaint.
const maxPatchBlocks = 64

// maxPatchItems is how many items one patch may rewrite.
const maxPatchItems = 4096

// maxPatches is how many patches a list takes before a full paint tidies the
// glyph and text storage the patches left behind.
const maxPatches = 512

// lineRun is the stretch of a list that holds the items of one block's lines.
type lineRun struct {
	start, end int32
	// bad marks a block that made more than one stretch.
	bad bool
	// top is the innermost open scope the items were added in.
	top    scope
	hasTop bool
	// bx, by is the origin the block's children were painted from.
	bx, by float64
}

// patchState is what the layouts since the last paint say about what a paint
// must redo.
type patchState struct {
	// tracking is set while a layout pass is under way or was cut short.
	tracking bool
	// full says some layout since the last paint changed more than the lines
	// of plain blocks, so the next paint is made in full.
	full bool
	// expect is the number of fragments the pass made that are accounted for.
	expect int
	// patches counts the patches since the last full paint.
	patches int
	cands   []patchCand
	rootScr scrollData
	hasRoot bool
}

// patchCand is a block whose lines were laid out again.
type patchCand struct {
	box  *Box
	frag *Fragment
}

// reset forgets what the list held; a full paint calls it.
func (pp *patchState) reset() {
	pp.full, pp.patches, pp.tracking = false, 0, false
	clear(pp.cands)
	pp.cands = pp.cands[:0]
}

// patchPassStart begins a layout pass.
func (p *Page) patchPassStart(textOnly bool) {
	pp := &p.pp
	pp.expect = 0
	pp.tracking = p.focusedHost() != NoNode && textOnly && p.paged == nil && (p.anim.idle() || p.animSteady())
	pp.hasRoot = p.root != nil && p.root.scr != nil
	if pp.hasRoot {
		pp.rootScr = *p.root.scr
	}
	if !pp.tracking {
		pp.full = true
	}
}

// patchPassEnd ends a layout pass that ran to the end.
func (p *Page) patchPassEnd() {
	pp := &p.pp
	if !pp.tracking {
		return
	}
	pp.tracking = false
	if p.fpool.off || p.fpool.made-p.fpool.passStart != pp.expect {
		pp.full = true
	}
	if pp.hasRoot != (p.root != nil && p.root.scr != nil) || pp.hasRoot && pp.rootScr != *p.root.scr {
		pp.full = true
	}
}

// note records a block laid out again by the pass: whether it came out where
// and as large as it was, and when it holds lines, that they need painting.
func (pp *patchState) note(b *Box, nc *layoutCache, inline, plain, isRoot bool) {
	if pp.full {
		return
	}
	old := b.cache
	st := b.Style
	if !plain || old == nil || !old.valid || old.frag == nil || nc.frag == nil || b.cache2 != nil && b.cache2.valid ||
		len(nc.pending) != 0 || len(old.pending) != 0 || len(old.floats) != 0 ||
		st.Position != PositionStatic || b.OutOfFlow || st.Float != FloatNone {
		pp.full = true
		return
	}
	of, nf := old.frag, nc.frag
	if old.key != nc.key || old.dx != nc.dx || old.dTop != nc.dTop || old.dBot != nc.dBot || old.dEnd != nc.dEnd ||
		old.endKind != nc.endKind || old.endStrut != nc.endStrut || old.through != nc.through || old.cleared != nc.cleared ||
		of.W != nf.W || of.H != nf.H || of.Kind != nf.Kind || of.baseline != nf.baseline || of.hasBase != nf.hasBase ||
		!isRoot && ((of.scr == nil) != (nf.scr == nil) || of.scr != nil && *of.scr != *nf.scr) {
		pp.full = true
		return
	}
	n := 1
	if inline {
		// An ancestor's auto outline rings what overflows it. Lines that stay
		// inside their block add nothing the block's own box does not, and
		// lines that overflow the same way as before leave the ring as it was.
		eo, en := outlineExtent(of), outlineExtent(nf)
		inside := func(e rectSet) bool { return !e.ok || e.x0 >= 0 && e.y0 >= 0 && e.x1 <= nf.W && e.y1 <= nf.H }
		if eo != en && !(inside(eo) && inside(en)) {
			pp.full = true
			return
		}
		var work []*Fragment
		for _, ch := range nf.Children {
			if ch.Kind != FragLine {
				pp.full = true
				return
			}
			work = append(work[:0], ch)
			for len(work) > 0 {
				f := work[len(work)-1]
				work = work[:len(work)-1]
				if n++; n > maxPatchFrags {
					pp.full = true
					return
				}
				for _, k := range f.Children {
					if k.Kind == FragBox {
						pp.full = true
						return
					}
					work = append(work, k)
				}
			}
		}
		if len(pp.cands) >= maxPatchBlocks {
			pp.full = true
			return
		}
		found := false
		for i := range pp.cands {
			if pp.cands[i].box == b {
				pp.cands[i].frag = nf
				found = true
			}
		}
		if !found {
			pp.cands = append(pp.cands, patchCand{b, nf})
		}
	}
	pp.expect += n
}

// lineBlockOf returns the block fragment whose line holds f, or nil.
func lineBlockOf(f *Fragment) *Fragment {
	for g := f; g != nil; g = g.parent {
		if g.Kind == FragLine {
			if b := g.parent; b != nil && b.Kind == FragBox && b.Box != nil {
				return b
			}
			return nil
		}
		if g.Kind != FragText && g.Kind != FragInline {
			return nil
		}
	}
	return nil
}

// runNote notes which stretch of the list the lines of one block make as the
// ops of an emit loop run, so a later patch can find it again.
type runNote struct {
	blk    *Fragment
	sc     *scopeNode
	start  int32
	bx, by float64
	top    scope
	hasTop bool
}

// noteRunOp opens a run for op if it is a line of a block, and closes the one
// under way when op belongs elsewhere.
func (q *painter) noteRunOp(op *paintOp) {
	if q.runsOff {
		return
	}
	blk := lineBlockOf(op.f)
	n := &q.run
	if n.blk != nil && (blk != n.blk || op.sc != n.sc) {
		q.closeRun()
	}
	if blk == nil {
		return
	}
	if n.blk == nil {
		// The scope chain is opened before the item of the op is added, so
		// the run is noted once the caller has set it.
		q.pendRun = true
		*n = runNote{blk: blk, sc: op.sc}
		x, y := op.x, op.y
		for g := op.f; g != blk; g = g.parent {
			x -= g.X
			y -= g.Y
		}
		n.bx, n.by = x, y
	}
}

// startRun fixes where the run begins, after the scope chain is set.
func (q *painter) startRun() {
	if !q.pendRun {
		return
	}
	q.pendRun = false
	l := q.l
	n := &q.run
	n.start = int32(len(l.items))
	if t := l.top(); t != nil {
		n.top, n.hasTop = *t, true
	}
}

// closeRun ends the run under way and files it in the list.
func (q *painter) closeRun() {
	n := &q.run
	if n.blk == nil {
		return
	}
	q.pendRun = false
	l := q.l
	if b := n.blk.Box; b != nil && len(l.items) > int(n.start) {
		if l.lineRuns == nil {
			l.lineRuns = map[*Box]lineRun{}
		}
		if prev, dup := l.lineRuns[b]; dup {
			prev.bad = true
			l.lineRuns[b] = prev
		} else {
			l.lineRuns[b] = lineRun{start: n.start, end: int32(len(l.items)), top: n.top, hasTop: n.hasTop, bx: n.bx, by: n.by}
		}
	}
	*n = runNote{}
}

// patchLines repaints the lines of the blocks the layouts changed into the
// list where they stand. It reports false, leaving the list unfit to keep,
// when the list is not in a shape that allows it; the caller then paints in
// full.
func (p *Page) patchLines(l *DisplayList, opts PaintOptions) bool {
	pp := &p.pp
	if pp.full || pp.tracking || pp.patches >= maxPatches || len(pp.cands) == 0 || l.frames || l.sp != nil || len(l.stack) != 0 || l.lineRuns == nil || opts.ScrollPatch {
		return false
	}
	if p.ppool == nil {
		return false
	}
	steady := !p.anim.idle()
	if steady && p.animationsTouch(pp.cands) {
		return false
	}
	q := &painter{p: p, l: l, dpr: p.opts.DevicePixelRatio, tags: opts.Tags, pool: p.ppool, runsOff: true}
	if q.dpr <= 0 {
		q.dpr = 1
	}
	q.pool.begin(q, p.tree.Len()+1)
	if p.ppool.patchUsed == nil {
		p.ppool.patchUsed = map[ItemID]struct{}{}
	}
	clear(p.ppool.patchUsed)
	q.used = p.ppool.patchUsed
	q.vpW, q.vpH = p.opts.Width, p.opts.Height
	q.sx, q.sy = p.scrollX, p.scrollY
	whole := l.items
	total := 0
	var ids []ItemID
	ok := true
	for _, c := range pp.cands {
		r, found := l.lineRuns[c.box]
		if !found || r.bad || int(r.end) > len(whole) || r.start >= r.end {
			ok = false
			break
		}
		if total += int(r.end - r.start); total > maxPatchItems {
			ok = false
			break
		}
		ids = ids[:0]
		for i := r.start; i < r.end; i++ {
			ids = append(ids, whole[i].ID)
		}
		if !q.repaintRun(c.frag, &r, ids) {
			ok = false
			break
		}
	}
	l.items = whole
	l.stack = l.stack[:0]
	if !ok {
		return false
	}
	pp.cands = pp.cands[:0]
	pp.patches++
	if steady {
		// The animated boxes were not laid out again, so what the engine
		// recorded of them is still what is on the page.
		p.anim.paintLayouts = p.layouts
	}
	return true
}

// animationsTouch reports whether an animated element is, or lies inside or
// around, one of the blocks a patch would repaint: its recorded box may be
// one the layout made again.
func (p *Page) animationsTouch(cands []patchCand) bool {
	t := p.tree
	for _, c := range cands {
		for _, an := range p.anim.list {
			if isAncestorOrSelf(t, an.id, c.box.Node) || isAncestorOrSelf(t, c.box.Node, an.id) {
				return true
			}
		}
	}
	return false
}

// repaintRun paints the lines of the block fragment b over the items of run
// r, which held the ids given. It reports false when the new items are not
// the same in number and ids.
func (q *painter) repaintRun(b *Fragment, r *lineRun, ids []ItemID) bool {
	box := b.Box
	st := box.Style
	if b.Kind != FragBox || st.WritingMode.Vertical() || st.Clamp || st.Paint.TextOverflow != "" || b.cd().clampSet {
		return false
	}
	ops, ok := q.lineOps(b, r.bx, r.by)
	if !ok {
		return false
	}
	l := q.l
	// The stretch is painted where it stands: the items before it stay, and
	// the ones the ops add take its place, in the state of the scope the old
	// ones were added in.
	for _, id := range ids {
		delete(l.ids, id)
	}
	l.items = l.items[:r.start]
	l.stack = l.stack[:0]
	if r.hasTop {
		l.stack = append(l.stack, r.top)
	}
	for i := range ops {
		switch op := &ops[i]; op.kind {
		case opText:
			q.paintText(op)
		case opInlineBox:
			q.paintInlineBox(op)
		case opLineBG:
			q.paintLineBG(op)
		}
	}
	if len(l.items) != int(r.end) || l.err != nil {
		return false
	}
	for i, id := range ids {
		if l.items[int(r.start)+i].ID != id {
			return false
		}
	}
	l.stamp++
	return true
}

// lineOps returns the ops that paint the lines of block fragment b from the
// origin (bx, by) of its children, in the order a full paint makes them. ok
// is false when a line holds anything but text and plain inline boxes.
func (q *painter) lineOps(b *Fragment, bx, by float64) (ops []paintOp, ok bool) {
	pl := q.pool
	stack := pl.getFrames()
	defer func() { pl.putFrames(stack) }()
	for i := len(b.Children) - 1; i >= 0; i-- {
		stack = append(stack, paintStackFrame{f: b.Children[i], x: bx, y: by})
	}
	for len(stack) > 0 {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		c := fr.f
		cx, cy := fr.x+c.X, fr.y+c.Y
		switch c.Kind {
		case FragLine:
			if c.cd().firstBG.A > 0 {
				ops = append(ops, paintOp{kind: opLineBG, f: c, x: cx, y: cy})
			}
		case FragText:
			ops = append(ops, paintOp{kind: opText, f: c, x: cx, y: cy})
			continue
		case FragInline:
			cb := c.Box
			if cb == nil || c.Resumed || cb.Style.Position != PositionStatic || boxEstablishesStackingContext(cb) ||
				cb.Style.Paint.Outline.Style != BorderNone && cb.Style.Paint.Outline.Width > 0 || !inlineInside(cb, b.Box) {
				return nil, false
			}
			first := !q.seen[c.Node]
			q.seen[c.Node] = true
			ops = append(ops, paintOp{kind: opInlineBox, f: c, x: cx, y: cy, first: first, last: !c.Continued})
		default:
			return nil, false
		}
		for i := len(c.Children) - 1; i >= 0; i-- {
			stack = append(stack, paintStackFrame{f: c.Children[i], x: cx, y: cy})
		}
	}
	return ops, true
}

// inlineInside reports whether the inline box in has the block box blk as
// the box it flows in, with nothing but inline boxes between.
func inlineInside(in, blk *Box) bool {
	for a := in.Parent; a != nil; a = a.Parent {
		if a == blk {
			return true
		}
		if a.Kind != BoxInline {
			return false
		}
	}
	return false
}
