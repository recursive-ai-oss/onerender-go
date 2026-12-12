package onerender

import "math"

// Scroll patching: a list painted with [PaintOptions.ScrollPatch] keeps each
// scroll container's content inside one transform scope, so a scroll moves
// the content by replacing that scope's matrix.

// scrollRec is one scroll scope of a list: the id of its transform item, the
// container it carries, and the offset it applies.
type scrollRec struct {
	id    ItemID
	f     *Fragment
	x, y  float64
	baked bool
	// y0 is the vertical offset the content was painted at, and scope holds
	// how far beyond it the list reaches (see paint_cull.go).
	y0    float64
	scope *scopeNode
}

// scrollInfo is what a scroll-patchable list remembers of its paint.
type scrollInfo struct {
	p       *Page
	layouts int
	// all is set when something in the list sits at a position that depends
	// on a scroll offset in a way a translation does not follow: any scroll
	// then needs a new paint.
	all  bool
	recs []scrollRec
}

// scrollDevice is a scroll offset rounded to a whole device pixel, so the
// content keeps the pixel grid it was snapped to.
func scrollDevice(v, dpr float64) float64 {
	return math.Floor(v*dpr+0.5) / dpr
}

// scrollable reports whether a container's content has a range to scroll in.
func (s *scrollData) scrollable() bool {
	return s.hiX > s.loX || s.hiY > s.loY
}

// beginScrollPatch starts the record of a paint that may be patched.
func (l *DisplayList) beginScrollPatch(p *Page) *scrollInfo {
	if l.sp == nil {
		l.sp = &scrollInfo{}
	}
	l.sp.p, l.sp.layouts, l.sp.all = p, p.layouts, false
	l.sp.recs = l.sp.recs[:0]
	return l.sp
}

// scrollScope returns the scope that carries the content of the scroll
// container f inside cl, or cl when f has nothing to scroll.
func (q *painter) scrollScope(f *Fragment, cl *scopeNode) *scopeNode {
	if q.sp == nil || f.scr == nil || f.Node == NoNode || !f.scr.scrollable() {
		return cl
	}
	dx, dy := q.p.scrollShift(f)
	n := &scopeNode{parent: cl, kind: scopeScroll, node: f.Node, plane: NoNode, frag: f,
		r: Rect{X: scrollDevice(dx, q.dpr), Y: scrollDevice(dy, q.dpr)}, baked: f.scr.bars != (barSet{}) && barThickness(f.Box.Style, q.p.opts.Scrollbars) > 0}
	n.depth = 1
	if cl != nil {
		n.depth = cl.depth + 1
	}
	if q.p3 != nil {
		q.sp.all = true
	}
	return n
}

// hasScrollScope reports whether sc has a scroll scope among its ancestors.
func hasScrollScope(sc *scopeNode) bool {
	for ; sc != nil; sc = sc.parent {
		if sc.kind == scopeScroll {
			return true
		}
	}
	return false
}

// patchScroll follows the scrolls made since l was painted. It reports
// false when l has to be painted again.
func (p *Page) patchScroll(l *DisplayList, d *DamageRegion) (ok bool) {
	sp := l.sp
	if sp == nil || sp.p != p || sp.layouts != p.layouts || p.tree.dirty || !p.laidOut || l.frames {
		return false
	}
	for i := range sp.recs {
		r := &sp.recs[i]
		dx, dy := p.scrollShift(r.f)
		dx, dy = scrollDevice(dx, p.opts.DevicePixelRatio), scrollDevice(dy, p.opts.DevicePixelRatio)
		if dx == r.x && dy == r.y {
			continue
		}
		if sp.all || r.baked {
			return false
		}
		if m := r.scope.cullM; m > 0 && math.Abs(dy-r.y0) > m {
			return false // the band has moved past what was painted
		}
		if l.PatchTransform(r.id, Matrix{1, 0, 0, 1, dx, dy}, d) != nil {
			return false
		}
		r.x, r.y = dx, dy
	}
	// Offsets that moved with nothing in the list to carry them (the
	// viewport of a page that painted no scope, say) are not seen here; a
	// scope exists for every container with a range.
	return true
}
