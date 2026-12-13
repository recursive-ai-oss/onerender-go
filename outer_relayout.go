package onerender

import "math"

// Outer-size relayout. A block laid out alone may come out another size: an
// editor that gains a line, a box whose width changes and so wraps its text
// differently. While the blocks around it are plain block flow, nothing but
// the siblings after it and the figures of the boxes above it depend on that
// size, and each of those follows from the size by a rule:
//
//   - the siblings after it move by the change of its height (CSS 2.2
//     section 9.4.1: blocks stack in the order of the tree, each below the
//     margin edge of the one before);
//   - a box above with an auto height grows by the same amount (section
//     10.6.3), one with a height of its own stays as it was;
//   - a box above takes its baselines from its first and last children with
//     one (CSS Inline 3 section 5, CSS Align 3 section 9.1), and its
//     scrollable overflow follows from its children (CSS Overflow 3 section
//     2.2).
//
// Every figure a box above takes is first worked out from the layout before
// the edit by the same rule and compared with what that layout recorded; a
// box that does not follow the rule is laid out with the page.

// outerLevel is one box above a block laid out alone.
type outerLevel struct {
	f    *Fragment
	ca   *layoutCache
	idx  int  // the child on the way down
	auto bool // the height comes from the content

	// What the level comes out with.
	h              float64
	has            bool
	base, last     float64
	endOK          bool
	oldEnd, newEnd float64
	shift          float64 // how far the children after idx move
	dh             float64 // how far the height of the level changes
}

const maxOuterChain = 96

// sizeOnlyChange reports whether b differs from a only in width, height and
// their limits, which a block takes into account when it is laid out and its
// surroundings read only from the result.
func sizeOnlyChange(a, b *Style) bool {
	if a == nil || b == nil {
		return false
	}
	x := *a
	x.Width, x.Height = b.Width, b.Height
	x.MinWidth, x.MinHeight = b.MinWidth, b.MinHeight
	x.MaxWidth, x.MaxHeight = b.MaxWidth, b.MaxHeight
	return eqStyle(&x, b)
}

// plainFlow reports whether a block's flow is the plain one an outer-size
// relayout can rebuild from the layout cache: nothing about it is fixed,
// measured, shrunk, split or waiting on floats.
func (in *flowIn) plainFlow() bool {
	return !(in.shrink || in.cbWIndef || in.hasPct || in.absPct || in.autoH || in.autoW || in.semiStretch || len(in.split) != 0 ||
		in.hasPctEdge || in.ratioFromH || in.ratioFromW || in.fixedHIndef || in.fixedHGrid || in.cbCell || in.hasFixedW || in.hasFixedH ||
		in.forceNewBFC || in.absorbTop || in.adjFloats)
}

// plainAtomFlow is plainFlow for an inline-level box laid out as a unit,
// which may be shrunk to fit or given sizes by its line.
func (in *flowIn) plainAtomFlow() bool {
	return !(in.cbWIndef || in.hasPct || in.absPct || in.autoH || in.autoW || in.semiStretch || len(in.split) != 0 ||
		in.hasPctEdge || in.ratioFromH || in.ratioFromW || in.fixedHIndef || in.fixedHGrid || in.cbCell ||
		in.absorbTop || in.adjFloats)
}

// atomBoxOK reports whether a box is an inline-level box of a given size whose
// content a layout alone may replace: it clips what it holds, so nothing
// outside it reads what comes out inside.
func (p *Page) atomBoxOK(b *Box) bool {
	st := b.Style
	return b.Kind == BoxBlock && b.Atomic && !b.OutOfFlow && b.Node != NoNode && !b.Anonymous && b.Parent != nil && b != p.rootBox && !b.rubyCol &&
		st.Width.Kind == LengthPx && st.Height.Kind == LengthPx && st.Position == PositionStatic && st.Float == FloatNone && st.Clear == ClearNone &&
		!st.Clamp && st.Transform == "" && st.WritingMode == WritingModeHorizontalTb && !st.isMulticol() && !b.stepped() && !isTableBox(b) &&
		st.OverflowX != OverflowVisible && st.OverflowY != OverflowVisible && b.bars == (barSet{}) && !b.ovProp
}

func blockFlowParent(par *Box) bool {
	ps := par.Style
	return par.Kind == BoxBlock && !par.Atomic && !par.OutOfFlow && !ps.IsFlexContainer() && !ps.IsGridContainer() &&
		(ps.Display == DisplayBlock || ps.Display == DisplayFlowRoot) && ps.WritingMode == WritingModeHorizontalTb && !ps.isMulticol() &&
		!isTableBox(par)
}

// outerBoxOK reports whether a box is a block an outer-size relayout may lay
// out alone.
func (p *Page) outerBoxOK(b *Box) bool {
	st := b.Style
	par := b.Parent
	// An anonymous block holding inline content between blocks (CSS 2.2
	// section 9.2.1.1) is laid out like any block in the flow: it has no node
	// of its own but takes its style from its parent.
	if b.Kind != BoxBlock || b.Node == NoNode && !b.Anonymous || b.Atomic || b.OutOfFlow || par == nil || b == p.rootBox || b.control || b.fieldset || b.rubyCol {
		return false
	}
	if (st.Display != DisplayBlock && st.Display != DisplayFlowRoot) || st.Position != PositionStatic || st.Float != FloatNone || st.Clear != ClearNone ||
		st.Clamp || st.Transform != "" || st.WritingMode != WritingModeHorizontalTb || st.isMulticol() || b.stepped() || st.Contain != 0 ||
		st.OverflowX != OverflowVisible || st.OverflowY != OverflowVisible || st.IsFlexContainer() || st.IsGridContainer() || isTableBox(b) ||
		st.TextBoxTrim != 0 || st.AspectRatio != 0 || b.ovProp || b.bars != (barSet{}) || b.Node != NoNode && p.control(b.Node) != nil {
		return false
	}
	return blockFlowParent(par)
}

func cacheOf(b *Box, f *Fragment) *layoutCache {
	if c := b.cache; c != nil && c.frag == f {
		return c
	}
	if c := b.cache2; c != nil && c.frag == f {
		return c
	}
	return nil
}

// outerAncestor reports whether a box above the relaid-out block follows the
// rules of an outer-size relayout, and returns its layout cache.
func (p *Page) outerAncestor(a *Box, fa *Fragment) (*layoutCache, bool) {
	if a == nil || a.Kind != BoxBlock || a.Atomic || a.OutOfFlow || a.Anonymous || a.control || a.fieldset || a.rubyCol || a.ovProp || fa.Box != a {
		return nil, false
	}
	isRoot := a == p.rootBox
	if isRoot != (fa == p.root) {
		return nil, false
	}
	st := a.Style
	if st.Display != DisplayBlock && st.Display != DisplayFlowRoot || st.Float != FloatNone || st.Position != PositionStatic && !isRoot ||
		isAbsContainingBlock(st) && !isRoot || st.WritingMode != WritingModeHorizontalTb || st.isMulticol() || st.IsFlexContainer() || st.IsGridContainer() ||
		st.Clamp || st.AspectRatio != 0 || st.TextBoxTrim != 0 || a.stepped() || isTableBox(a) || st.Clear != ClearNone ||
		blockAlignContentApplies(st, st.Flex.AlignContent) || p.control(a.Node) != nil {
		return nil, false
	}
	if !isRoot {
		if st.OverflowX != OverflowVisible || st.OverflowY != OverflowVisible || fa.scr != nil || fa.clipX || fa.clipY || st.Contain != 0 || !blockFlowParent(a.Parent) {
			return nil, false
		}
	}
	if st.Height.Kind != LengthAuto && st.Height.Kind != LengthPx {
		return nil, false
	}
	if st.Height.Kind == LengthAuto {
		if mh := st.MinHeight; mh.Kind != LengthAuto && !(mh.Kind == LengthPx && mh.Px == 0) || st.MaxHeight.Kind != LengthNone {
			return nil, false
		}
	}
	ca := cacheOf(a, fa)
	if ca == nil || !ca.valid || ca.pctDep || ca.hUse || ca.zeroPct || ca.softPct || len(ca.pending) != 0 || len(ca.floats) != 0 || ca.through || ca.cleared ||
		ca.key.bars != (barSet{}) || a.bars != (barSet{}) {
		return nil, false
	}
	for _, k := range fa.Children {
		if k.Kind != FragBox || k.Box == nil || k.Box.OutOfFlow {
			return nil, false
		}
	}
	return ca, true
}

// outerChain checks every box above a block's fragment and records the way
// down in p.outerLv, innermost first. It changes nothing.
func (p *Page) outerChain(rf *Fragment) bool {
	if p.sawFloat || rf.parent == nil {
		return false
	}
	p.outerLv = p.outerLv[:0]
	cur := rf
	for fa := rf.parent; fa != nil; fa = fa.parent {
		if len(p.outerLv) >= maxOuterChain {
			return false
		}
		ca, ok := p.outerAncestor(fa.Box, fa)
		if !ok {
			return false
		}
		idx := -1
		for i, k := range fa.Children {
			if k == cur {
				idx = i
				break
			}
		}
		if idx < 0 {
			return false
		}
		st := fa.Box.Style
		p.outerLv = append(p.outerLv, outerLevel{f: fa, ca: ca, idx: idx, auto: st.Height.Kind == LengthAuto})
		if fa == p.root {
			return true
		}
		cur = fa
	}
	return false
}

// outerRoot finds the deepest block holding all the pending changes that may
// be laid out alone, with the layout cache of its fragment in the tree.
func (p *Page) outerRoot() (*Box, *layoutCache) {
	var cand *Box
	x := p.rootBox
	for depth := 0; x != nil && depth < 1<<12; depth++ {
		if x.Kind == BoxInline {
			break
		}
		if x != p.rootBox && (!x.dirty || x.cd().sizeOnly || !x.cd().styleChanged) && (p.outerBoxOK(x) || p.atomBoxOK(x)) {
			cand = x
		}
		if x.dirty || !x.sub || x.dkMulti || x.dk == nil || x.dk.Parent != x {
			break
		}
		x = x.dk
	}
	for ; cand != nil; cand = nil {
		for _, ca := range [2]*layoutCache{cand.cache, cand.cache2} {
			if cand.Atomic {
				if ca != nil && ca.frag != nil && ca.plainAtom && ca.frag.Box == cand && ca.frag.parent != nil && ca.key.qfill == 0 && ca.key.bars == (barSet{}) &&
					len(ca.pending) == 0 && len(ca.floats) == 0 && !ca.through && !ca.cleared {
					p.outerLv = p.outerLv[:0]
					return cand, ca
				}
				continue
			}
			if ca != nil && ca.frag != nil && ca.plainIn && ca.frag.Box == cand && ca.key.qfill == 0 && ca.key.bars == (barSet{}) &&
				len(ca.pending) == 0 && len(ca.floats) == 0 && !ca.through && !ca.cleared {
				if p.outerChain(ca.frag) {
					return cand, ca
				}
			}
		}
	}
	return nil, nil
}

// flowOf rebuilds the flow a block was laid out in from its layout cache and
// the place of its fragment.
func flowOf(ca *layoutCache, atom bool) flowIn {
	f := ca.frag
	y := f.absY - ca.dTop
	k := &ca.key
	in := flowIn{cbX: f.absX - ca.dx, cbW: k.cbW, cbH: k.cbH, cbHDef: k.cbHDef, y: y, strut: k.strut, dir: k.dir,
		first: k.first, mkA: k.mkA, mkD: k.mkD, trim: k.trim, mtrim: k.mtrim}
	if k.hasPrev {
		in.hasPrevLine, in.prevLine = true, y-k.prevRel
	}
	if atom {
		in.shrink, in.hasFixedW, in.fixedW, in.hasFixedH, in.fixedH = k.shrink, k.hasFixedW, k.fixedW, k.hasFixedH, k.fixedH
		in.forceNewBFC = true
	}
	return in
}

const outerEps = 1e-7

func outerNear(a, b float64) bool { return math.Abs(a-b) <= outerEps }

// baseRule gives the baselines a block takes from its children: the first
// and the last child that has one, with the children after index idx moved by
// shift and the child at idx as given.
func baseRule(kids []*Fragment, idx int, has bool, base, last, shift float64) (bool, float64, float64) {
	var h bool
	var first, lastB float64
	for i, k := range kids {
		y, hb, b, l := k.Y, k.hasBase, k.baseline, k.lastBase
		if i == idx {
			hb, b, l = has, base, last
		} else if i > idx {
			y += shift
		}
		if hb {
			if !h {
				first, h = y+b, true
			}
			lastB = y + l
		}
	}
	return h, first, lastB
}

// outerApply writes the result of laying a block out alone, which came out
// another size, into the page: the block's fragment is replaced in place, the
// siblings after each box on the way up move, and each of those boxes takes
// its new height, baselines and overflow. It reports false when a figure of a
// box above does not follow its rule, with the boxes above untouched except
// for what the ordinary layout repairs.
func (p *Page) outerApply(of, nf *Fragment, old, nc *layoutCache) bool {
	lv := p.outerLv
	if len(lv) == 0 || of.parent != lv[0].f {
		return false
	}
	dh := nc.dBot - old.dBot
	if !outerNear(dh, nf.H-of.H) {
		return false
	}
	if old.endKind == endLine && !outerNear(nc.dEnd-old.dEnd, dh) {
		return false
	}
	rIn := of.absY - old.dTop
	curHas, curBase, curLast := nf.hasBase, nf.baseline, nf.lastBase
	oldHas, oldBase, oldLast := of.hasBase, of.baseline, of.lastBase
	endOK := old.endKind == endLine && nc.endKind == endLine
	oldEnd, newEnd := rIn+old.dEnd, rIn+nc.dEnd
	shift := dh
	for i := range lv {
		l := &lv[i]
		kids := l.f.Children
		h0, b0, s0 := baseRule(kids, l.idx, oldHas, oldBase, oldLast, 0)
		if h0 != l.f.hasBase || h0 && (!outerNear(b0, l.f.baseline) || !outerNear(s0, l.f.lastBase)) {
			return false
		}
		l.shift = shift
		l.has, l.base, l.last = baseRule(kids, l.idx, curHas, curBase, curLast, shift)
		l.h = l.f.H
		if l.auto {
			l.h += shift
			if fill := l.ca.key.qfill; fill != 0 {
				// In quirks mode html and body are at least as tall as the
				// viewport leaves them (HTML Standard section 15.3.1), so the
				// height is the content's or the fill, whichever is larger.
				// A box that stood at the fill has a content height this
				// layout did not record: it stays at the fill only while the
				// content does not grow.
				switch {
				case l.f.H > fill+outerEps:
					l.h = math.Max(l.f.H+shift, fill)
				case shift <= 0:
					l.h = l.f.H
				default:
					return false
				}
			}
		}
		l.dh = l.h - l.f.H
		l.endOK = false
		if l.ca.endKind == endLine {
			if l.idx == len(kids)-1 && !endOK {
				return false
			}
			top := l.f.absY - l.ca.dTop
			last := kids[len(kids)-1]
			var lo, ln float64
			if l.idx == len(kids)-1 {
				lo, ln = oldEnd, newEnd
			} else {
				lc := cacheOf(last.Box, last)
				if lc == nil || lc.endKind != endLine {
					return false
				}
				lo = last.absY - lc.dTop + lc.dEnd
				ln = lo + shift
			}
			if !outerNear(top+l.ca.dEnd, lo) {
				return false
			}
			l.endOK, l.oldEnd, l.newEnd = true, top+l.ca.dEnd, ln
		}
		endOK, oldEnd, newEnd = l.endOK, l.oldEnd, l.newEnd
		oldHas, oldBase, oldLast = l.f.hasBase, l.f.baseline, l.f.lastBase
		curHas, curBase, curLast = l.has, l.base, l.last
		shift = l.h - l.f.H
	}
	// The figures hold; write them.
	keep := *of
	*of = *nf
	of.X, of.Y, of.absX, of.absY, of.parent = keep.X, keep.Y, keep.absX, keep.absY, keep.parent
	of.pooled, of.shared, of.mk, of.spareRuns, of.seq = keep.pooled, keep.shared, keep.mk, keep.spareRuns, keep.seq
	for _, ch := range of.Children {
		if ch != nil {
			ch.parent = of
		}
	}
	nf.Children, nf.scr, nf.kids, nf.cold, nf.ownKids, nf.Runs = nil, nil, nil, nil, false, nil
	nc.frag = of
	for i := range lv {
		l := &lv[i]
		f := l.f
		if l.shift != 0 {
			for _, k := range f.Children[l.idx+1:] {
				k.Y += l.shift
				k.absY += l.shift
			}
			p.stampMoved(f, l.idx, l.shift)
		}
		f.kids = nil
		f.ovfOK = false
		f.H = l.h
		f.hasBase, f.baseline, f.lastBase = l.has, l.base, l.last
		if l.auto {
			l.ca.dBot += l.dh
		}
		if l.endOK {
			l.ca.dEnd = l.newEnd - (f.absY - l.ca.dTop)
		}
		if c2 := f.Box.cache2; c2 != nil && c2 != l.ca {
			c2.valid = false
		}
		f.Box.sub, f.Box.dkMulti, f.Box.dk = false, false, nil
	}
	root := p.root
	if sd := root.scr; sd != nil {
		ox, oy := p.propagateOverflow()
		forced, auto := forcedBars(ox, oy)
		bars := p.vpBars
		root.scr = p.viewportScroll(root, sd.room, bars, ox, oy)
		want := barSet{v: forced.v || auto.v && root.scr.needV, h: forced.h || auto.h && root.scr.needH}
		if want != bars {
			p.rootBox.markDirty()
			return false
		}
	}
	return true
}
