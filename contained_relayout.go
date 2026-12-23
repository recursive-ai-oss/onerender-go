package onerender

import "context"

// Contained relayout. An edit inside a box whose outer size its content cannot
// change (a block with a width and a height of its own that is an independent
// formatting context: it clips its overflow or has layout, paint or size
// containment, CSS Containment 2 sections 3.1 to 3.3, CSS Display 3 section
// 2.1) leaves everything outside the box as it was. The page is then laid out
// on that box alone and the new fragments are written over the old ones in
// place, so the cost does not grow with the rest of the page. Whenever the
// box comes out differently from before in anything its surroundings read,
// the ordinary layout of the whole page runs instead and gives the same
// answer a fresh page would.

// containedRec is what a contained relayout needs of the last layout of a box
// that may qualify: the flow it was laid out in and the layout state around
// it. set is false for a box that does not qualify or was laid out in a state
// the replay cannot rebuild.
type containedRec struct {
	set   bool
	in    flowIn
	depth int
	npend int
}

// containedPlain reports whether the layout state is the one a layout of the
// whole page starts a plain block in, which a contained relayout can rebuild.
func (c *layoutCtx) containedPlain() bool {
	return c.flexContent == 0 && c.atomCB == nil && c.aidx == nil && c.clamped == 0 && c.ell == nil &&
		c.inClamp == 0 && !c.balSeen && !c.balOn && c.basisBox == nil && !c.hasIslandRoom &&
		len(c.rowArea) == 0 && c.beside == 0 && c.inCols == 0 && len(c.pieceBoxes) == 0 &&
		len(c.splitDist) == 0 && len(c.sub) == 0 && len(c.subShim) == 0 && len(c.fq) == 0 &&
		len(c.pulls) == 0 && c.barBox == nil && c.indef == 0 && c.hUse == 0 && c.zeroPct == 0 &&
		c.softPct == 0 && c.gridWork == 0 && c.frame == WritingModeHorizontalTb &&
		len(c.parFloats) == 0 && !c.hlSub && len(c.hints) == 0
}

// containedBox reports whether b is a block a contained relayout may handle:
// a block of a fixed size that is an independent formatting context, in the
// plain flow of a block.
func (c *layoutCtx) containedBox(b *Box, in *flowIn) bool {
	st := b.Style
	par := b.Parent
	if c.p.paged != nil || b.Kind != BoxBlock || b.Node == NoNode || b.Anonymous || b.Atomic || b.OutOfFlow ||
		par == nil || par.Kind != BoxBlock || b == c.p.rootBox {
		return false
	}
	if st.Display != DisplayBlock || st.Position != PositionStatic || st.Float != FloatNone || st.Clamp ||
		st.Transform != "" || st.WritingMode != WritingModeHorizontalTb || st.isMulticol() || b.stepped() {
		return false
	}
	if st.Width.Kind != LengthPx || st.Height.Kind != LengthPx {
		return false
	}
	ps := par.Style
	if ps.IsFlexContainer() || ps.IsGridContainer() || ps.Display != DisplayBlock && ps.Display != DisplayFlowRoot && ps.Display != DisplayListItem ||
		ps.WritingMode != WritingModeHorizontalTb || ps.isMulticol() {
		return false
	}
	if !isBFCRoot(b, false) {
		return false
	}
	if in.shrink || in.cbWIndef || in.hasPct || in.absPct || in.autoH || in.autoW || in.semiStretch || len(in.split) != 0 ||
		in.hasPctEdge || in.ratioFromH || in.ratioFromW || in.fixedHIndef || in.fixedHGrid || in.cbCell {
		return false
	}
	return c.containedPlain()
}

// noteContained records the flow of a block that may qualify for a contained
// relayout, as the layout of the block begins.
func (c *layoutCtx) noteContained(b *Box, in flowIn) {
	if b.cold != nil {
		b.cold.styleChanged = false
	}
	if c.containedBox(b, &in) {
		r := &b.cdw().rep
		*r = containedRec{set: true, in: in, depth: c.depth, npend: len(c.pend)}
		return
	}
	if b.cold != nil {
		b.cold.rep.set = false
	}
}

// containedRoot returns the box the pending changes of the page lie in
// entirely, when it may be laid out alone; nil otherwise.
func (p *Page) containedRoot() *Box {
	x := p.rootBox
	for depth := 0; x != nil && depth < 1<<12; depth++ {
		if x.Kind == BoxInline {
			// an inline box never settles its marks, so they say nothing
			return nil
		}
		if x != p.rootBox && x.cd().rep.set {
			if x.dirty {
				return nil
			}
			return x
		}
		if x.dirty || !x.sub || x.dkMulti || x.dk == nil || x.dk.Parent != x {
			return nil
		}
		x = x.dk
	}
	return nil
}

// relayoutContained lays out the box that holds all the changes alone and
// writes the result over its old fragments. It reports false, with the page's
// fragments untouched or in a state the ordinary layout of the page repairs,
// when the changes do not qualify or the box came out differently in a way
// its surroundings cannot follow (see outer_relayout.go).
func (p *Page) relayoutContained(ctx context.Context) bool {
	if p.paged != nil || !p.lcOK || p.root == nil || p.rootBox.dirty || len(p.rebuilds) != 0 {
		return false
	}
	var (
		r            *Box
		old          *layoutCache
		in           flowIn
		depth, npend int
		outer, atom  bool
		lv           []outerLevel
	)
	if r = p.containedRoot(); r != nil {
		rec := r.cd().rep
		in, depth, npend, old = rec.in, rec.depth, rec.npend, r.cache
	} else if r, old = p.outerRoot(); r != nil {
		atom = r.Atomic
		in, depth, npend, outer = flowOf(old, atom), len(p.outerLv), 1, true
		if atom {
			depth = 0
			for a := r.Parent; a != nil; a = a.Parent {
				depth++
			}
		}
	} else {
		return false
	}
	if old == nil || old.frag == nil || len(old.pending) != 0 || len(old.floats) != 0 {
		return false
	}
	of := old.frag
	p.snapEdit(of)
	oldKey, oldBars := old.key, r.bars
	oldCache := *old
	c := p.lctx
	if c == nil {
		return false
	}
	*c = layoutCtx{p: p, fonts: p.fonts, vw: p.lcEnv[0], vh: p.lcEnv[1], vl: p.lcEnv[2], ts: p.ts, lim: p.limits,
		rpFree: c.rpFree, pend: c.pend[:0], pendFix: c.pendFix[:0], fq: c.fq[:0], fqAlt: c.fqAlt[:0], depth: depth, ctx: ctx}
	for i := 0; i < npend; i++ {
		c.pend = append(c.pend, nil)
		c.pendFix = append(c.pendFix, outer && i == 0)
	}
	p.flipped = p.flipped[:0]
	bb := p.fpool.getBFC()
	in.bfc = bb
	out := c.layoutBlock(r, in)
	p.fpool.putBFC(bb)
	nc := r.cache
	// from here the box's own marks are consumed, so the ordinary layout
	// finds the new result in its cache when the checks below fail
	if c.err != nil || nc == nil || nc.frag == nil || out.frag == nil {
		return p.abandonContained()
	}
	nf := nc.frag
	if len(nc.pending) != 0 || len(nc.floats) != 0 || nc.key != oldKey || r.bars != oldBars ||
		nc.dx != oldCache.dx || nc.dTop != oldCache.dTop || nc.endKind != oldCache.endKind || nc.endStrut != oldCache.endStrut ||
		nc.through != oldCache.through || nc.cleared != oldCache.cleared ||
		nf.Kind != of.Kind || nf.clipX != of.clipX || nf.clipY != of.clipY || (nf.scr == nil) != (of.scr == nil) ||
		len(p.flipped) != 0 {
		return p.abandonContained()
	}
	same := nc.dBot == oldCache.dBot && (nc.endKind == 0 || nc.dEnd == oldCache.dEnd) && nf.W == of.W && nf.H == of.H &&
		nf.hasBase == of.hasBase && nf.baseline == of.baseline && nf.lastBase == of.lastBase
	if atom && !same && nc.dBot == oldCache.dBot && nf.W == of.W && nf.H == of.H && nf.hasBase == of.hasBase && nf.baseline == of.baseline &&
		of.clipX && of.clipY {
		// A box that clips is placed in its line by its first baseline or
		// its bottom edge (CSS 2.2 section 10.8.1), never by its last
		// baseline, which may change.
		same = true
	}
	if atom && (!same || !of.clipX || !of.clipY) {
		// Whatever is outside a box laid out as a unit reads its size and
		// baseline, and what overflows it.
		return p.abandonContained()
	}
	if outer && !atom || !same {
		// The box came out another size, or has boxes above that read what
		// it does: they follow it by their rules, or the page is laid out.
		if nc.through || (of.scr != nil || of.clipX || of.clipY) && !same && (nf.W != of.W || nf.H != of.H || nc.dBot != oldCache.dBot) {
			return p.abandonContained()
		}
		if !outer && !p.outerChain(of) {
			return p.abandonContained()
		}
		if !p.outerApply(of, nf, &oldCache, nc) {
			return p.abandonContained()
		}
		lv = p.outerLv
		p.clampScrolls()
	} else {
		// Write the new fragment over the old one, which the parent's
		// fragment and the caches of the boxes above point at, keeping what
		// is the old one's own: its place, its pool bookkeeping and its
		// parent.
		keep := *of
		*of = *nf
		if keep.ownKids && !keep.shared {
			// The child list the old fragment held is nobody's now.
			p.fpool.putKids(keep.Children)
		}
		of.X, of.Y, of.absX, of.absY, of.parent = keep.X, keep.Y, keep.absX, keep.absY, keep.parent
		of.pooled, of.shared, of.mk, of.spareRuns, of.seq = keep.pooled, keep.shared, keep.mk, keep.spareRuns, keep.seq
		for _, ch := range of.Children {
			if ch != nil {
				ch.parent = of
			}
		}
		// nf no longer owns what it handed over.
		nf.Children, nf.scr, nf.kids, nf.cold, nf.ownKids, nf.Runs = nil, nil, nil, nil, false, nil
		nc.frag = of
	}
	if nc2 := r.cache2; nc2 != nil {
		*nc2 = layoutCache{}
	}
	// The boxes above keep their fragments and caches, which stay right; only
	// their marks are cleared.
	for a := r.Parent; a != nil; a = a.Parent {
		a.sub = false
		a.dkMulti = false
		a.dk = nil
	}
	p.work = c.work
	p.contained++
	// The fragments the old layout of the box held are garbage now; taking them
	// back in time keeps repeated edits from making new ones.
	p.sweepFrags()
	p.hitGen++
	p.dropIndex()
	tracked := outer && !atom && p.pp.tracking && !r.Anonymous
	if tracked {
		// A change of lines alone is painted over the items they made when
		// the box kept its size; the pass says so as an ordinary one does.
		p.patchPassEnd()
	}
	if !tracked || p.pp.full {
		// Otherwise the paint follows the block's own ops and what the
		// layout moved (see paint_edit.go).
		p.pp.full, p.pp.tracking = true, false
		p.noteEdit(of, atom, lv)
		if r.Anonymous {
			// Its items belong to no element of their own; the list is
			// painted in full.
			p.pedit.bad = true
		}
	}
	return true
}

// abandonContained is the exit of a contained relayout that found the box
// came out differently: the marks above the box stay, so the ordinary layout
// of the page runs and takes the box's new layout from its cache.
func (p *Page) abandonContained() bool { return false }
