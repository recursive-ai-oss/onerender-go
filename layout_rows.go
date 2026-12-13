package onerender

// Rows of a long block carried over from its last layout.
//
// A block of many rows that gained or lost a few lays out only those rows
// again. The rows before the first change keep the places the last layout gave
// them, and the rows after the last change keep their shapes and move together
// by the distance the change moved the first of them: a block's children sit
// one after the other, and a row that came out as it did before ends where
// it did relative to where it began (CSS 2.2 section 8.3.1 for the margins
// between them, which depend only on the row before). The layout of the
// rows that changed, and of the first row after them, is the ordinary one.

// kidWindow says how much of a box's child list was kept when it was built
// again since the last layout: the first front boxes and the last back boxes
// are the ones it had.
type kidWindow struct {
	valid       bool
	over        bool
	kver        uint64
	front, back int
	// marked are the children marked since the last layout, which that layout
	// has to see again; over says there were too many to list.
	marked []*Box
}

// maxMarkedKids bounds the marked children a window lists.
const maxMarkedKids = 32

// note records a child that was marked.
func (w *kidWindow) note(c *Box) {
	if w.over {
		return
	}
	if n := len(w.marked); n > 0 && w.marked[n-1] == c {
		return
	}
	if len(w.marked) >= maxMarkedKids {
		w.over = true
		return
	}
	w.marked = append(w.marked, c)
}

// rowPlan is the part of a block's children that are carried over.
type rowPlan struct {
	old []*Fragment // the children of the last fragment
	// Children [1, skipTo) of the new list are the old ones [1, skipTo).
	skipTo int
	// Child tail of the new list and old tail of the old one are the first
	// child after the changed ones; the rest follow it.
	tail, oldTail int
	// The old layout's numbers for the child at tail, taken before it is laid
	// out again.
	oldBot  float64
	oldEnd  marginStrut
	oldKind uint8
	oldDEnd float64
	oldDBot float64
	have    bool
	out     blockOut
}

// rowCarriable reports whether the layout just made for ch is one a later
// layout of its container can carry over as it stands: a plain block in flow
// whose result depends on nothing outside it but the row before.
func (c *layoutCtx) rowCarriable(ch *Box, out *blockOut) bool {
	ca := ch.cache
	if ch.Kind != BoxBlock || ch.OutOfFlow || ch.Atomic || out.through || out.cleared || out.endKind == endPass || out.frag == nil ||
		ca == nil || !ca.valid || ca.frag != out.frag || len(ca.pending) != 0 || len(ca.floats) != 0 || ca.pctDep || ca.hUse || ca.zeroPct || ca.softPct {
		return false
	}
	st := ch.Style
	if st.Display == DisplayNone || st.Clear != ClearNone || st.Position != PositionStatic && st.Position != PositionRelative ||
		st.WritingMode != WritingModeHorizontalTb || st.BreakBefore != BreakAuto || st.BreakAfter != BreakAuto || st.Clamp || ch.stepped() {
		return false
	}
	if ch.cold != nil && ch.cold.around != nil {
		return false
	}
	return !c.isIsland(ch)
}

// planRows decides which rows of the block b the layout about to run can
// carry over from the last one, or returns nil. key and in are the block's
// own, as the layout computed them.
func (c *layoutCtx) planRows(b *Box, key *cacheKey, in *flowIn) *rowPlan {
	n := len(b.Children)
	old := b.cache
	if n < minWindowKids || old == nil || !old.rows || old.frag == nil || old.key != *key || old.style != b.Style ||
		old.x0 != in.cbX || old.y0 != in.y || b.cold == nil {
		return nil
	}
	kw := &b.cold.kw
	if !kw.valid || kw.kver != b.kver {
		return nil
	}
	if kw.over {
		return nil
	}
	oldKids := old.frag.Children
	no := len(oldKids)
	front, back := min(kw.front, n, no), min(kw.back, n, no)
	// A child marked since the last layout is laid out again whatever the
	// rebuild said.
	for _, m := range kw.marked {
		for k, ch := range b.Children {
			if ch == m {
				front, back = min(front, k), min(back, n-1-k)
				break
			}
		}
	}
	i := max(front, 1)
	j := min(back, n-i, no-i)
	rp := c.getRowPlan()
	*rp = rowPlan{old: oldKids, skipTo: i}
	// The first child of the tail is laid out in the ordinary way and the
	// ones after it move with it.
	if j >= 2 {
		rp.tail, rp.oldTail = n-j, no-j
	} else {
		rp.tail, rp.oldTail = n, no
	}
	if rp.skipTo < 3 && rp.tail >= n {
		c.putRowPlan(rp)
		return nil
	}
	return rp
}

// restorePrefix gives the state the loop over the children is in after child
// skipTo-1 when it was carried over: where its flow stands. ok is false when
// the old layout does not say.
type rowState struct {
	cursor   float64
	strut    marginStrut
	lastBase float64
	hasBase  bool
	line     float64
	hasLine  bool
}

// stateAfter returns the state after child idx, laid out as the old fragment
// old[oi] says, with originY the block's own origin.
func (c *layoutCtx) stateAfter(ch *Box, f *Fragment, originY float64) (rowState, bool) {
	ca := ch.cache
	if ca == nil || !ca.valid || ca.frag != f {
		return rowState{}, false
	}
	inY := f.absY - ca.dTop
	var s rowState
	s.cursor = inY + ca.dBot
	s.strut = ca.endStrut
	switch ca.endKind {
	case endLine:
		s.line, s.hasLine = inY+ca.dEnd, true
	case 0:
	default:
		return s, false
	}
	if f.hasBase && !c.isIsland(ch) {
		s.lastBase, s.hasBase = f.absY-originY+f.lastBase, true
	}
	return s, true
}

// lastBaseOf finds the last baseline among the children from..to-1 (the
// nearest to the end first) the way the loop over children takes it: a block
// that has one and is not of another writing mode gives its last baseline, at
// the place the old layout put it. It looks at a few boxes only.
func (c *layoutCtx) lastBaseOf(kids []*Box, frags []*Fragment, from, to int, originY float64) (float64, bool) {
	for k := to - 1; k >= from && k >= to-8; k-- {
		if f := frags[k]; f.hasBase && !c.isIsland(kids[k]) {
			return f.absY - originY + f.lastBase, true
		}
	}
	return 0, false
}

// carryPrefix takes children 1 to rp.skipTo-1 of b over from the last layout
// and sets the loop's state to what it is after them. It reports false, having
// changed nothing, when it cannot.
func (c *layoutCtx) carryPrefix(rp *rowPlan, b *Box, boxFrag *Fragment, originY float64, settled bool, cursor *float64, strut *marginStrut, lastBase *float64, prevFlow **Box) bool {
	last := rp.skipTo - 1
	if !settled {
		return false
	}
	s, ok := c.stateAfter(b.Children[last], rp.old[last], originY)
	if !ok {
		return false
	}
	lb, ok := s.lastBase, s.hasBase
	if !ok {
		lb, ok = c.lastBaseOf(b.Children, rp.old, 1, last, originY)
		if !ok {
			return false
		}
	}
	c.p.fpool.addKids(boxFrag, rp.old[1:rp.skipTo])
	*cursor, *strut, *lastBase = s.cursor, s.strut, lb
	c.lastLine, c.hasLastLine = s.line, s.hasLine
	*prevFlow = b.Children[last]
	return true
}

// begin notes what the last layout of the first child of the tail was, before
// the child is laid out again.
func (rp *rowPlan) begin(ch *Box) bool {
	ca := ch.cache
	if ca == nil || !ca.valid || ca.frag != rp.old[rp.oldTail] {
		return false
	}
	inY := rp.old[rp.oldTail].absY - ca.dTop
	rp.oldBot = inY + ca.dBot
	rp.oldEnd, rp.oldKind, rp.oldDEnd, rp.oldDBot = ca.endStrut, ca.endKind, ca.dEnd, ca.dBot
	rp.have = true
	return true
}

// carryTail takes the children after the tail's first over, moved by the
// distance that child's end moved. It reports false, having changed nothing,
// when the child came out differently from before or the shift is not exact.
func (c *layoutCtx) carryTail(rp *rowPlan, b *Box, boxFrag *Fragment, originY float64, hasContent bool, cursor *float64, strut *marginStrut, lastBase *float64) bool {
	n := len(b.Children)
	tc := b.Children[rp.tail].cache
	o := rp.out
	if !hasContent || o.through || o.cleared || tc == nil || !tc.valid || tc.through || tc.cleared || tc.endStrut != rp.oldEnd || tc.endKind != rp.oldKind ||
		tc.dEnd != rp.oldDEnd || tc.dBot != rp.oldDBot || *cursor != o.botY || *strut != o.endStrut {
		return false
	}
	delta := o.botY - rp.oldBot
	if !is64th(delta) || !is64th(rp.oldBot) {
		return false
	}
	moved := rp.old[rp.oldTail+1:]
	lastK := n - 1
	lc := b.Children[lastK].cache
	lf := moved[len(moved)-1]
	if lc == nil || !lc.valid || lc.frag != lf {
		return false
	}
	inY := lf.absY + delta - lc.dTop
	var line float64
	var hasLine bool
	switch lc.endKind {
	case endLine:
		line, hasLine = inY+lc.dEnd, true
	case 0:
	default:
		return false
	}
	// The last baseline is the last one among the moved children that has
	// one, else the one the tail's first child gave.
	lb, haveLB := 0.0, false
	for k := lastK; k > rp.tail && k > lastK-8; k-- {
		if f := moved[k-rp.tail-1]; f.hasBase && !c.isIsland(b.Children[k]) {
			lb, haveLB = f.absY+delta-originY+f.lastBase, true
			break
		}
	}
	if !haveLB {
		if of := rp.out.frag; of != nil && of.hasBase && !c.isIsland(b.Children[rp.tail]) {
			// the loop already holds the tail child's own value
			lb, haveLB = *lastBase, true
		}
		if !haveLB {
			return false
		}
	}
	if delta != 0 {
		for _, f := range moved {
			f.absY += delta
			if ch := f.Box; ch != nil && ch.cold != nil && ch.cold.rep.set {
				// What a layout of the row alone starts from moves with it.
				r := &ch.cold.rep.in
				r.y += delta
				if r.hasPrevLine {
					r.prevLine += delta
				}
			}
		}
	}
	c.p.fpool.addKids(boxFrag, moved)
	c.p.rowsCarried++
	*cursor, *strut, *lastBase = inY+lc.dBot, lc.endStrut, lb
	c.lastLine, c.hasLastLine = line, hasLine
	return true
}

// getRowPlan and putRowPlan keep plans for reuse: plans nest, as a row that is
// itself a long block makes one while its container's is in use.
func (c *layoutCtx) getRowPlan() *rowPlan {
	if n := len(c.rpFree); n > 0 {
		rp := c.rpFree[n-1]
		c.rpFree = c.rpFree[:n-1]
		return rp
	}
	return new(rowPlan)
}

func (c *layoutCtx) putRowPlan(rp *rowPlan) {
	*rp = rowPlan{}
	c.rpFree = append(c.rpFree, rp)
}
