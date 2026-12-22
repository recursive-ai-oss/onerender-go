package onerender

import (
	"math"
	"slices"
)

// Patching a painted list for a block that was laid out alone.
//
// A layout of one block (an editor gaining a line, a text area scrolling its
// text) leaves the rest of the page as it was, or moves the siblings after it
// by the change of its height (see outer_relayout.go). The list painted before
// is then brought up to date by painting only what the layout touched:
//
//   - the ops of the block and of everything in it, whose items are replaced
//     where they stand (a block that paints as a unit, such as a control, is
//     one stretch; a plain block makes two, its blocks and its lines);
//   - the boxes above it that took another size, painted again;
//   - the siblings after it that moved, whose items are shifted;
//   - the canvas and the tail (popups, caret).
//
// The patch is taken only where it provably gives the list a full paint would:
// the block holds plain content (or is painted as one unit with nothing that
// paints elsewhere), nothing that moved sits inside a clip or a transform, and
// the shift is a whole number of device pixels. Anything else paints in full.

// maxEditBoxes bounds the boxes of the subtree a patch follows.
const maxEditBoxes = 2048

// maxMovedRepaints is how many moved ops a patch may paint again instead of
// shifting their items.
const maxMovedRepaints = 64

const movedBit = 1 << 31

// editNote is what the layouts of one block alone say about the next paint.
type editNote struct {
	// set says a block was laid out alone since the list was painted; bad says
	// more happened than one patch follows; n counts those layouts and from is
	// the count the list was painted at.
	set, bad bool
	n, from  int
	// seq numbers the stretch of layouts of a block alone since the list was
	// painted; the siblings they moved are stamped with it.
	seq uint32
	// f is the block's fragment, kept in place by the layout; atom says it is
	// painted as one unit.
	f    *Fragment
	atom bool
	// anc are the fragments above the block that took another size, innermost
	// first; shifted says some sibling moved.
	anc     []*Fragment
	shifted bool
	boxes   []*Box
	stack   []*Box
	// old holds the fragments of the block as the list was painted from them,
	// first the earliest of them that paints in the line phase of its context.
	old map[*Fragment]uint8
	// outBox gives the box of each of those fragments that has an outline, which
	// the layout frees along with the fragment.
	outBox  map[*Fragment]*Box
	first   *Fragment
	snapBad bool
	fstack  []snapEnt
}

// reset forgets the edit: a full paint has made the list what the page is.
func (e *editNote) reset() {
	e.seq = (e.seq + 1) & (movedBit - 1)
	if e.seq == 0 {
		e.seq = 1
	}
	e.set, e.bad, e.n, e.f, e.shifted = false, false, 0, nil, false
	clear(e.anc)
	e.anc = e.anc[:0]
	clear(e.boxes)
	e.boxes = e.boxes[:0]
}

// noteEdit records that the block was laid out alone and the page now stands
// as a layout of the whole page would leave it; lv are the boxes above it
// that took another size.
func (p *Page) noteEdit(f *Fragment, atom bool, lv []outerLevel) {
	e := &p.pedit
	p.editLayouts++
	p.restampCarried()
	if !e.set {
		e.set, e.from = true, p.editLayouts-1
	} else if e.f != f || e.atom != atom || len(e.anc) != len(lv) {
		e.bad = true // another block since the list was painted
	}
	e.n++
	e.f, e.atom = f, atom
	for i := range lv {
		if i < len(e.anc) && e.anc[i] != lv[i].f {
			e.bad = true
		}
		if i >= len(e.anc) {
			e.anc = append(e.anc, lv[i].f)
		}
		if lv[i].shift != 0 {
			e.shifted = true
		}
	}
}

// stampMoved marks the siblings after index idx of fragment f as moved by dy.
func (p *Page) stampMoved(f *Fragment, idx int, dy float64) {
	if dy == 0 {
		return
	}
	mark := p.pedit.seq | movedBit
	for _, k := range f.Children[idx+1:] {
		if k.pmark == mark {
			k.pdy += float32(dy)
		} else {
			k.pmark, k.pdy = mark, float32(dy)
		}
	}
}

// movedBy returns how far the layout moved the fragment: the shift of the
// sibling it lies in.
func movedBy(f *Fragment, mark uint32) (float64, bool) {
	for g := f; g != nil; g = g.parent {
		if g.pmark == mark {
			return float64(g.pdy), true
		}
	}
	return 0, false
}

// wholePixels reports whether d is a whole number of device pixels.
func wholePixels(d, dpr float64) bool {
	v := d * dpr
	return v == math.Trunc(v) && math.Abs(v) < 1<<20
}

// is64th reports whether v is a multiple of 1/64, for which sums with whole
// numbers are exact.
func is64th(v float64) bool {
	w := v * 64
	return w == math.Trunc(w) && math.Abs(v) < 1<<24
}

// snapEdit notes the fragments of the block about to be laid out alone, while
// they are still the ones the list was painted from: the layout may free them,
// and the records that hold them are found again by them.
func (p *Page) snapEdit(f *Fragment) {
	e := &p.pedit
	if e.set {
		return // the list shows the fragments of the first layout
	}
	if e.old == nil {
		e.old = map[*Fragment]uint8{}
	}
	clear(e.old)
	if e.outBox == nil {
		e.outBox = map[*Fragment]*Box{}
	}
	clear(e.outBox)
	e.first, e.snapBad = nil, false
	stack := append(e.fstack[:0], snapEnt{f: f})
	for n := 0; len(stack) > 0; n++ {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n >= maxEditBoxes {
			e.snapBad = true
			break
		}
		g := x.f
		inl := x.inl || g != f && g.Kind != FragBox
		if g != f && g.Kind == FragBox && g.Box != nil && (g.Box.Atomic || g.Box.Kind != BoxBlock) {
			inl = true // painted as a unit in the line phase
		}
		if g.Box != nil && g.Box.Style != nil && hasOutline(g.Box.Style) {
			e.outBox[g] = g.Box
		}
		if inl {
			e.old[g] = 2
			if e.first == nil && (g.Kind == FragText || g.Kind == FragInline || g.Kind == FragLine && g.cd().firstBG.A > 0 || g.Kind == FragBox) {
				e.first = g
			}
		} else {
			e.old[g] = 1
		}
		for i := len(g.Children) - 1; i >= 0; i-- {
			stack = append(stack, snapEnt{g.Children[i], inl})
		}
	}
	clear(stack[:cap(stack)])
	e.fstack = stack[:0]
}

// editBoxOK reports whether a box in the subtree of the block laid out alone
// paints in the places a patch follows. For a block painted as a unit
// (atom) the content may clip; a plain block holds blocks, lines, text and
// inline boxes and nothing else.
func editBoxOK(b *Box, atom bool) bool {
	st := b.Style
	if st == nil || b.OutOfFlow || st.Position != PositionStatic || st.Float != FloatNone || st.Transform != "" || st.Opacity != 1 ||
		st.Paint.Clip != nil || boxEstablishesStackingContext(b) {
		return false
	}
	switch b.Kind {
	case BoxText:
		return true
	case BoxInline:
		return atom || st.Display == DisplayInline && !b.rubyCol && !b.firstWrap
	case BoxBlock:
		if atom {
			return true
		}
		return !b.Atomic && (st.Display == DisplayBlock || st.Display == DisplayFlowRoot) && st.OverflowX == OverflowVisible &&
			st.OverflowY == OverflowVisible && st.Contain == 0 && !b.control && !b.rubyCol && !b.fieldset && b.bars == (barSet{})
	}
	return b.Kind == BoxBreak || atom && b.Kind == BoxReplaced
}

// markEditBoxes marks the boxes of the subtree of b with the layout's number
// and reports whether they all paint in the places a patch follows.
func (p *Page) markEditBoxes(b *Box, atom bool) bool {
	e := &p.pedit
	e.boxes = e.boxes[:0]
	stack := append(e.stack[:0], b)
	ok := true
	for len(stack) > 0 && ok {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if len(e.boxes) >= maxEditBoxes || x == b && !editTopOK(x, atom) || x != b && !editBoxOK(x, atom || inAtom(x, b)) {
			ok = false
			break
		}
		x.emark = e.seq
		e.boxes = append(e.boxes, x)
		stack = append(stack, x.Children...)
	}
	e.stack = stack[:0]
	return ok
}

// editTopOK reports whether the block itself paints in a place a patch
// follows: a plain block is in the flow and clips nothing, a block painted as
// a unit is in the flow of its line.
func editTopOK(b *Box, atom bool) bool {
	st := b.Style
	if st == nil || b.OutOfFlow || st.Position != PositionStatic || st.Float != FloatNone || st.Transform != "" || st.Opacity != 1 ||
		st.Paint.Clip != nil || boxEstablishesStackingContext(b) || st.Paint.Clip != nil {
		return false
	}
	if atom {
		return b.Atomic
	}
	// A box that clips or scrolls what it holds paints its content in a scope
	// of its own and its scroll bars after it; both are made again with the
	// block's other ops, so the bars follow the scroll range the edit changed.
	return !b.Atomic && st.Contain == 0 && (st.Display == DisplayBlock || st.Display == DisplayFlowRoot)
}

// translateRecord shifts the items of record r down by dy where they stand,
// giving the items a paint of the op at its new place makes. It reports false,
// changing nothing, when an item is of a kind it does not follow or its
// numbers would not add exactly.
func (l *DisplayList) translateRecord(r *opRec, dy float64) bool {
	if r.parent != -1 {
		return false
	}
	for i := r.start; i < r.end; i++ {
		it := &l.items[i]
		if it.Paint.Kind != PaintSolid || it.ID == 0 {
			return false
		}
		switch it.Kind {
		case ItemFillRect, ItemFillRoundedRect:
			if !is64th(it.Rect.Y) || !is64th(it.Rect.H) {
				return false
			}
		case ItemGlyphRun:
			run := &l.runs[it.aux]
			if !run.fixed || run.Blur != 0 || run.SynthBold || run.SynthSlant != 0 || run.Shadow || !is64th(it.Rect.Y) || !is64th(run.Origin[1]) {
				return false
			}
		default:
			return false
		}
	}
	base := scope{idx: -1, m: identityAffine, proj: -1, layerM: identityAffine}
	for i := r.start; i < r.end; i++ {
		it := &l.items[i]
		it.Rect.Y += dy
		it.Local = it.Rect
		it.Root, it.Layer = l.rootBounds(it.Local, &base)
		switch it.Kind {
		case ItemFillRect:
			h := newHasher(ItemFillRect)
			h.rect(it.Rect)
			l.paintHash(&h, it.Paint)
			it.Content = uint64(h)
		case ItemFillRoundedRect:
			h := newHasher(ItemFillRoundedRect)
			h.rect(it.Rect)
			h.radii(it.Radii)
			if it.Bleed > 0 {
				h.f(it.Bleed)
			}
			l.paintHash(&h, it.Paint)
			it.Content = uint64(h)
		case ItemGlyphRun:
			run := &l.runs[it.aux]
			run.Origin[1] += dy
			h := hasher(run.pre)
			h.f(run.Origin[0])
			h.f(run.Origin[1])
			it.Content = uint64(h)
		}
	}
	l.stamp++
	return true
}

// descends reports whether sc is base or lies inside it.
func descends(sc, base *scopeNode) bool {
	for n := 0; sc != nil && n < ListMaxScopeDepth+8; sc, n = sc.parent, n+1 {
		if sc == base {
			return true
		}
	}
	return base == nil
}

// runRange returns the stretch of items that records a..b-1 made, with the
// scope items between and straight after them that close what they opened,
// and the push the stretch lies in. ok is false when the stretch does not
// open and close its scopes within itself.
func (l *DisplayList) runRange(a, b int) (start, end, parent int32, ok bool) {
	recs := l.os.recs
	start, end, parent = recs[a].start, recs[b-1].end, recs[a].parent
	for i := a + 1; i < b; i++ {
		if recs[i].parent != parent && recs[i].parent < start {
			return 0, 0, 0, false
		}
	}
	for int(end) < len(l.items) && l.items[end].Kind.IsPop() && l.items[end].Match >= start && l.items[end].Match < end {
		end++
	}
	for i := start; i < end; i++ {
		it := &l.items[i]
		switch {
		case it.Kind.IsPop():
			if it.Match < start || it.Match >= i {
				return 0, 0, 0, false
			}
		case it.Match >= 0:
			if it.Match <= i || it.Match >= end {
				return 0, 0, 0, false
			}
		case it.Parent >= 0 && it.Parent < start && it.Parent != parent:
			// an item of the stretch sits in a scope that is not the stretch's
			return 0, 0, 0, false
		}
	}
	return start, end, parent, true
}

// replaceRun paints ops where the records a..b-1 were and replaces their
// items and records with the result. With a == b the ops go in front of record
// a, which must follow the previous record directly. sc0 is the scope chain
// the ops sit in; boxes are those whose line runs the ops note again.
func (q *painter) replaceRun(a, b int, ops []paintOp, sc0 *scopeNode) bool {
	l := q.l
	o := &l.os
	var start, end, parent int32
	if b > a {
		var ok bool
		if start, end, parent, ok = l.runRange(a, b); !ok {
			return false
		}
	} else {
		if a >= len(o.recs) {
			return false
		}
		start, parent = o.recs[a].start, o.recs[a].parent
		if a > 0 && (o.recs[a-1].end != start || o.recs[a-1].parent != parent) || o.recs[a].op.sc != sc0 {
			return false
		}
		end = start
	}
	// A run that lies inside a scope the box opens (the content of a box that
	// clips or scrolls) is painted from that scope, whose push the items
	// around the run already hold.
	base := sc0
	if b > a && parent >= 0 && len(ops) > 0 {
		var ok bool
		if base, ok = rebaseScope(o.recs[a].op.sc, sc0, ops[0].sc); !ok {
			return false
		}
	}
	for i := range ops {
		if !descends(ops[i].sc, base) {
			return false
		}
	}
	oldLen := l.beginEdit(start, end, parent)
	q.recBuf = q.recBuf[:0]
	q.recs = &q.recBuf // not a local: its address would put the record buffer on the heap
	q.recBad = false
	q.base, q.floor, q.open = base, 0, q.open[:0]
	q.emitOps(ops)
	q.setChain(base)
	q.recs = nil
	buf := q.recBuf
	if q.err != nil || q.recBad {
		return false
	}
	delta, ok := l.endEdit(oldLen, start, end, parent)
	if !ok {
		return false
	}
	rebase := start - oldLen
	for i := range buf {
		r := &buf[i]
		r.start += rebase
		r.end += rebase
		if r.parent >= oldLen {
			r.parent += rebase
		}
	}
	l.shiftRecords(b, start, end, delta)
	o.recs = slices.Replace(o.recs, a, b, buf...)
	// the runs of lines the ops noted lie where the new items were painted
	for _, bx := range q.p.pedit.boxes {
		if r, found := l.lineRuns[bx]; found && r.start >= oldLen {
			r.start += rebase
			r.end += rebase
			if r.hasTop && r.top.idx >= oldLen {
				r.top.idx += rebase
			}
			l.lineRuns[bx] = r
		}
	}
	return true
}

// outlineRecord finds the record of the outline of box bx among those that lie
// outside the runs [a,b) and [c,d), the ones painted again where they stand,
// or -1. Boxes whose outline lies inside a run are painted with it.
func outlineRecord(recs []opRec, e *editNote, F *Fragment, bx *Box, a, b, c, d int) int {
	if bx == nil {
		return -1
	}
	for i := range recs {
		r := &recs[i]
		if r.op.kind == opOutline && r.op.f != F && e.outBox[r.op.f] == bx && e.old[r.op.f] != 0 && (i < a || i >= b && i < c || i >= d) {
			return i
		}
	}
	return -1
}

// rebaseScope finds the scope a new op lies in that stands where the old
// record's scope did, counted in steps below sc0, the scope the box was painted
// in.
func rebaseScope(old, sc0, nw *scopeNode) (*scopeNode, bool) {
	d := 0
	for s := old; s != sc0; s = s.parent {
		if s == nil || d > ListMaxScopeDepth {
			return nil, false
		}
		d++
	}
	dn := 0
	for s := nw; s != sc0; s = s.parent {
		if s == nil || dn > ListMaxScopeDepth {
			return nil, false
		}
		dn++
	}
	if dn < d {
		return nil, false
	}
	for ; dn > d; dn-- {
		nw = nw.parent
	}
	return nw, true
}

// repaintCanvas paints the canvas background again over the items it made.
func (q *painter) repaintCanvas() bool {
	l := q.l
	o := &l.os
	start, end := o.canvas[0], o.canvas[1]
	oldLen := l.beginEdit(start, end, -1)
	q.paintCanvas()
	delta, ok := l.endEdit(oldLen, start, end, -1)
	if !ok {
		return false
	}
	o.canvas[1] += delta
	l.shiftRecords(0, start, end, delta)
	return true
}

// firstOpIn returns the first fragment in the subtree of f, in tree order,
// that makes an op in the inline phase of its context; ok is false when the
// subtree holds anything a patch does not follow.
func firstOpIn(f *Fragment, last bool, budget *int) (g *Fragment, ok bool) {
	stack := []*Fragment{f}
	for len(stack) > 0 {
		c := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if *budget--; *budget < 0 || !plainFrag(c) {
			return nil, false
		}
		if yieldsInlineOp(c) {
			g = c
			if !last {
				return g, true
			}
		}
		for i := len(c.Children) - 1; i >= 0; i-- {
			stack = append(stack, c.Children[i])
		}
	}
	return g, true
}

// yieldsInlineOp reports whether a fragment of plain content makes an op of
// its own in the inline phase of a context.
func yieldsInlineOp(f *Fragment) bool {
	switch f.Kind {
	case FragText, FragInline:
		return true
	case FragLine:
		return f.cd().firstBG.A > 0
	}
	return false
}

// plainFrag reports whether a fragment makes ops in the plain places of its
// context's phases: blocks, lines, text and inline boxes.
func plainFrag(c *Fragment) bool {
	switch c.Kind {
	case FragBox:
		b := c.Box
		return b != nil && editBoxOK(b, false) && c.scr == nil
	case FragLine, FragText, FragInline:
		return true
	}
	return false
}

// childPos returns where c stands among the children of its parent, or -1.
func childPos(c *Fragment) int {
	if c.parent == nil {
		return -1
	}
	for i, k := range c.parent.Children {
		if k == c {
			return i
		}
	}
	return -1
}

// insertionPoint finds, for a block that made no op in the inline phase
// before, the index among the records at which its lines go: before the first
// op of what follows it in tree order, else after the last op of what precedes
// it.
func insertionPoint(recs []opRec, f *Fragment, from int) (int, bool) {
	budget := 512
	for cur := f; cur != nil; cur = cur.parent {
		i := childPos(cur)
		if i < 0 {
			break
		}
		par := cur.parent
		for j := i + 1; j < len(par.Children); j++ {
			g, ok := firstOpIn(par.Children[j], false, &budget)
			if !ok {
				return 0, false
			}
			if g != nil {
				for k := from; k < len(recs); k++ {
					if recs[k].op.f == g {
						return k, true
					}
				}
				return 0, false
			}
		}
	}
	for cur := f; cur != nil; cur = cur.parent {
		i := childPos(cur)
		if i < 0 {
			break
		}
		par := cur.parent
		for j := i - 1; j >= 0; j-- {
			g, ok := firstOpIn(par.Children[j], true, &budget)
			if !ok {
				return 0, false
			}
			if g != nil {
				for k := from; k < len(recs); k++ {
					if recs[k].op.f == g {
						return k + 1, true
					}
				}
				return 0, false
			}
		}
	}
	return 0, false
}

func (e *editNote) isAnc(f *Fragment) bool {
	for _, a := range e.anc {
		if a == f {
			return true
		}
	}
	return false
}

// patchEdit brings a list in line with the layout of one block alone since it
// was painted. It reports false, leaving the list unfit to keep, when the
// list or the edit is not in a shape that allows it.
func (p *Page) patchEdit(l *DisplayList, opts PaintOptions, mk paintMark) bool {
	e := &p.pedit
	o := &l.os
	if !e.set || e.bad || e.snapBad || e.f == nil || e.from != l.mark.edit || mk.edit != e.from+e.n ||
		!p.patchOK(l, opts) || !p.anim.idle() || p.fdepth != 0 {
		return false
	}
	if o.cull && e.shifted {
		return false // what a cull leaves out depends on where boxes lie
	}
	F := e.f
	if F.Box == nil || !p.markEditBoxes(F.Box, e.atom) {
		return false
	}
	if l.mark.ctls != mk.ctls && !p.onlyEditedCtls(l) {
		return false
	}
	recs := o.recs
	a := -1
	for i := range recs {
		if recs[i].op.f == F && recs[i].op.kind == opBox {
			a = i
			break
		}
	}
	if a < 0 && o.cull && e.atom && !e.shifted && p.farFromViewport(F) {
		// A paint left the box out: it lies far outside the viewport and
		// stays there, so the list is what a paint would make.
		p.captureCtls(l)
		p.pp.full = false
		p.pp.cands = p.pp.cands[:0]
		e.reset()
		return true
	}
	if a < 0 || o.cull && recs[a].parent != -1 {
		return false
	}
	// The block's own scroll bars and resize handle are painted after its
	// lines.
	cls := func(i int) uint8 {
		c := e.old[recs[i].op.f]
		if c == 1 && recs[i].op.f == F && (recs[i].op.kind == opScrollbars || recs[i].op.kind == opResizeHandle) {
			return 2
		}
		return c
	}
	b := a + 1
	for b < len(recs) && (e.atom && cls(b) != 0 || !e.atom && cls(b) == 1) {
		b++
	}
	c, d := b, b
	if !e.atom {
		// the lines of the block come after the blocks of its context
		c = -1
		if e.first != nil {
			for i := b; i < len(recs); i++ {
				if recs[i].op.f == e.first {
					c = i
					break
				}
			}
		}
		if c >= 0 {
			d = c + 1
			for d < len(recs) && cls(d) == 2 {
				d++
			}
		} else {
			var ok bool
			if c, ok = insertionPoint(recs, F, b); !ok {
				return false
			}
			d = c
		}
	}
	q := p.patchPainter(l, opts)
	if q == nil {
		return false
	}
	q.runsOff = p.focusedHost() == NoNode
	q.cull = o.cull
	// the ops of the block as a paint would now make them
	first := recs[a].op
	pl := q.pool
	ls := pl.getLists()
	hold := pl.getHolder()
	q.pseudoOps(F, first.x-F.X, first.y-F.Y, first.sc, hold, ls)
	dst := *hold
	if !e.atom && len(dst) > 0 && dst[len(dst)-1].kind == opOutline && dst[len(dst)-1].f == F {
		// the block's own outline belongs to the end of its context
		dst = dst[:len(dst)-1]
	}
	// The outlines of the boxes inside the block are painted with the outlines
	// of the stacking context, long after the block's own ops; they are made
	// again where their records stand.
	var outNew []paintOp
	var outAt []int
	if !e.atom {
		keep := dst[:0:0]
		for _, op := range dst {
			if op.kind == opOutline && op.f != F {
				if i := outlineRecord(recs, e, F, op.f.Box, a, b, c, d); i >= 0 {
					outNew, outAt = append(outNew, op), append(outAt, i)
					continue
				}
			}
			keep = append(keep, op)
		}
		dst = keep
	}
	clean := len(ls.neg)+len(ls.zero)+len(ls.pos)+len(ls.out) == 0 && len(q.deferred) == 0
	pl.putLists(ls)
	defer pl.putHolder(hold)
	if !clean || len(dst) == 0 || dst[0].f != F || dst[0].kind != opBox {
		return false
	}
	var blocksNew, inlinesNew []paintOp
	if e.atom {
		blocksNew = dst
	} else {
		nb := 0
		for nb < len(dst) && dst[nb].kind == opBox && !dst[nb].f.Box.Atomic {
			nb++
		}
		blocksNew, inlinesNew = dst[:nb], dst[nb:]
		for i := range inlinesNew {
			switch inlinesNew[i].kind {
			case opText, opLineBG, opInlineBox, opBox, opReplaced, opScrollbars, opResizeHandle, opOutline, opCollBorder, opCaret:
			default:
				return false
			}
		}
	}
	for i := range blocksNew {
		if blocksNew[i].late {
			return false
		}
	}
	sc0 := first.sc
	moved := 0
	// the boxes after the runs: those above the edit are painted again, the
	// siblings that moved are shifted
	tail := func(from, to int) bool {
		for i := to - 1; i >= from; i-- {
			r := &o.recs[i]
			if e.isAnc(r.op.f) || r.op.f == F && r.op.kind == opOutline {
				if !q.repaintRecord(i) {
					return false
				}
				continue
			}
			if !e.shifted {
				continue
			}
			dy, ok := movedBy(r.op.f, e.seq|movedBit)
			if !ok {
				continue
			}
			if r.op.f.Box != nil && r.op.f.Box.Style.Position == PositionSticky {
				return false
			}
			if !wholePixels(dy, q.dpr) {
				return false
			}
			r.op.y += dy
			if !l.translateRecord(r, dy) {
				if r.op.kind == opText || r.op.kind == opInlineBox || r.op.kind == opLineBG || moved >= maxMovedRepaints {
					return false
				}
				moved++
				if !q.repaintRecord(i) {
					return false
				}
			}
		}
		return true
	}
	for _, bx := range e.boxes {
		delete(l.lineRuns, bx)
	}
	if !e.atom {
		// Every outline record outside the runs has its op again, and the
		// other way round (a ring that appears or goes is painted in full).
		for i := range recs {
			if r := &recs[i]; r.op.kind == opOutline && r.op.f != F && e.old[r.op.f] != 0 && (i < a || i >= b && i < c || i >= d) && !slices.Contains(outAt, i) {
				return false
			}
		}
		for k := len(outAt) - 1; k >= 0; k-- {
			if !q.replaceRun(outAt[k], outAt[k]+1, outNew[k:k+1], sc0) {
				return false
			}
		}
	}
	if !tail(d, len(o.recs)) {
		return false
	}
	if !e.atom && (len(inlinesNew) > 0 || d > c) {
		if !q.replaceRun(c, d, inlinesNew, sc0) {
			return false
		}
	}
	if !tail(b, c) {
		return false
	}
	if !q.replaceRun(a, b, blocksNew, sc0) {
		return false
	}
	if !tail(0, a) {
		return false
	}
	if !q.repaintCanvas() || !q.repaintTail() {
		return false
	}
	p.captureCtls(l)
	p.pp.patches++
	p.pp.full = false
	p.pp.cands = p.pp.cands[:0]
	e.reset()
	return true
}

// captureCtls notes what each control of the page paints from, for the next
// patch to tell which controls changed.
func (p *Page) captureCtls(l *DisplayList) {
	o := &l.os
	clear(o.ctls)
	if p.forms == nil || len(p.forms.ctls) == 0 {
		return
	}
	if o.ctls == nil {
		o.ctls = map[NodeID]uint64{}
	}
	for id, c := range p.forms.ctls {
		o.ctls[id] = ctlSigOf(id, c)
	}
}

// onlyEditedCtls reports whether the controls that changed since the list was
// painted all lie in the block that was laid out alone.
func (p *Page) onlyEditedCtls(l *DisplayList) bool {
	o := &l.os
	f := p.forms
	if f == nil || o.ctls == nil && len(f.ctls) != 0 {
		return false
	}
	if len(o.ctls) != len(f.ctls) {
		return false
	}
	for id, c := range f.ctls {
		old, ok := o.ctls[id]
		if !ok {
			return false
		}
		if old == ctlSigOf(id, c) {
			continue
		}
		if int(id) >= len(p.boxOf) || p.boxOf[id] == nil || p.boxOf[id].emark != p.pedit.seq {
			return false
		}
	}
	return true
}

// snapEnt is a fragment of the block to be laid out alone with whether it
// paints in the line phase of its context.
type snapEnt struct {
	f   *Fragment
	inl bool
}

// inAtom reports whether x lies inside an inline-level box painted as a unit
// below the block top.
func inAtom(x, top *Box) bool {
	for a := x; a != nil && a != top; a = a.Parent {
		if a.Atomic {
			return true
		}
	}
	return false
}

// farFromViewport reports whether the box of f, with room for its ink, lies
// beyond what a paint that leaves out distant boxes keeps (see paint_cull.go).
func (p *Page) farFromViewport(f *Fragment) bool {
	for g := f.parent; g != nil; g = g.parent {
		if g.scr != nil && g != p.root || clipsContent(g) && g != p.root {
			return false
		}
	}
	m := 2 * (math.Max(cullMinMargin, p.opts.Height) + cullMaxReach)
	top := f.absY - p.scrollY
	return top > p.opts.Height+m || top+f.H < -m
}
