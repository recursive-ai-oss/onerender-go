package onerender

import "math"

// ScrollBehavior says whether a programmatic scroll jumps or animates
// (CSSOM View 1, ScrollBehavior).
type ScrollBehavior uint8

const (
	// ScrollBehaviorAuto follows the scroll-behavior property of the box being
	// scrolled (the root element's for the viewport). It is the zero value.
	ScrollBehaviorAuto ScrollBehavior = iota
	// ScrollBehaviorInstant moves at once.
	ScrollBehaviorInstant
	// ScrollBehaviorSmooth animates on the host clock: it takes
	// clamp(25*sqrt(distance), 100, 750) ms along a smoothstep curve, starting
	// at the host time of the call, and moves as [Page.SetTime] and
	// [Page.Advance] pass time.
	ScrollBehaviorSmooth
)

// ScrollAlign is where an element lands along one axis of a scrollport when
// it is scrolled into view (CSSOM View 1, ScrollLogicalPosition).
type ScrollAlign uint8

const (
	// ScrollAlignDefault is the zero value: start for the block axis, nearest for
	// the inline axis, as Element.scrollIntoView does.
	ScrollAlignDefault ScrollAlign = iota
	// ScrollAlignStart puts the element's start edge (with its scroll-margin) at the
	// start of the scrollport (with its scroll-padding).
	ScrollAlignStart
	// ScrollAlignCenter centres the element.
	ScrollAlignCenter
	// ScrollAlignEnd puts the element's end edge at the end of the scrollport.
	ScrollAlignEnd
	// ScrollAlignNearest scrolls as little as possible: not at all when the element
	// fits, otherwise it aligns the edge that was out of view.
	ScrollAlignNearest
)

// ScrollContainer chooses which scroll containers a scroll into view moves
// (CSSOM View 1, ScrollIntoViewContainer).
type ScrollContainer uint8

const (
	// ScrollContainerAll scrolls every scroll container above the element and
	// the viewport. It is the zero value.
	ScrollContainerAll ScrollContainer = iota
	// ScrollContainerNearest scrolls only the nearest scroll container.
	ScrollContainerNearest
)

// ScrollOptions are the options of [Page.ScrollToWith] and [Page.ScrollByWith].
type ScrollOptions struct {
	Behavior ScrollBehavior
}

// ScrollIntoViewOptions are the options of [Page.ScrollIntoViewWith]. The zero
// value is what Element.scrollIntoView() does: block start, inline nearest,
// every container, behavior auto.
type ScrollIntoViewOptions struct {
	Behavior ScrollBehavior
	// Block and Inline place the element along the block (vertical) and inline
	// (horizontal) axes of each scrollport. Only horizontal writing is
	// considered: block is vertical, inline horizontal.
	Block, Inline ScrollAlign
	Container     ScrollContainer
	// OnlyIfNeeded scrolls no more than it has to, as scrollIntoViewIfNeeded
	// does, on each axis of each scrollport on its own: an element wholly in
	// sight stays, one partly in sight moves to the nearest edge, and Block and
	// Inline say where one out of sight goes.
	OnlyIfNeeded bool
}

// smoothScroll is a scroll animation of one scroller.
type smoothScroll struct {
	id             NodeID
	fx, fy, tx, ty float64
	start, dur     float64
}

// ScrollToWith is [Page.ScrollTo] with options: a smooth scroll (asked for, or
// by scroll-behavior with behavior auto) animates to the clamped target as
// the host clock advances and reports whether there is somewhere to go. A
// scroll of an element that is already animating starts again from where it
// has got to.
func (p *Page) ScrollToWith(id NodeID, x, y float64, o ScrollOptions) bool {
	if !p.wantsSmooth(id, o.Behavior) {
		p.cancelSmooth(id)
		return p.ScrollTo(id, x, y)
	}
	p.Layout()
	f := p.boxFragment(id)
	if f == nil || f.scr == nil {
		return false
	}
	ox, oy := p.scrollOf(id, f.scr)
	tx, ty := ox, oy
	if !math.IsNaN(x) {
		tx = f.scr.clampX(x)
	}
	if !math.IsNaN(y) {
		ty = f.scr.clampY(y)
	}
	p.cancelSmooth(id)
	if tx == ox && ty == oy {
		return false
	}
	p.startSmooth(id, ox, oy, tx, ty)
	return true
}

// ScrollByWith is [Page.ScrollBy] with options (see [Page.ScrollToWith]).
func (p *Page) ScrollByWith(id NodeID, dx, dy float64, o ScrollOptions) bool {
	x, y := p.ScrollOffset(id)
	return p.ScrollToWith(id, x+dx, y+dy, o)
}

// ScrollAnimating reports whether a smooth scroll is still moving.
func (p *Page) ScrollAnimating() bool { return len(p.smooth) > 0 }

// CancelScrollAnimations stops every smooth scroll where it has got to.
func (p *Page) CancelScrollAnimations() { p.smooth = p.smooth[:0] }

// ScrollIntoViewWith scrolls the scroll containers above an element, the
// viewport last, so its border box (grown by its scroll-margin) lands in each
// scrollport (shrunk by the container's scroll-padding) as the options say
// (CSSOM View 1, Element.scrollIntoView). Containers are planned from the
// innermost out, each against the place the element will have after the
// inner ones moved, so a smooth scroll moves them all together. An element
// with no box is left alone.
func (p *Page) ScrollIntoViewWith(id NodeID, o ScrollIntoViewOptions) {
	p.Layout()
	if !p.tree.valid(id) || p.tree.Kind(id) != NodeElement {
		return
	}
	er, ok := p.BoundingClientRect(id)
	if !ok {
		return
	}
	type plan struct {
		n      NodeID
		x, y   float64
		smooth bool
	}
	var plans []plan
	mt, mr, mb, ml := p.scrollEdges(id, "scroll-margin", 0)
	shiftX, shiftY := 0.0, 0.0
	n := p.tree.nodes[id].parent
	for depth := 0; n != NoNode && p.tree.valid(n) && depth < 4096; n, depth = p.tree.nodes[n].parent, depth+1 {
		f := p.boxFragment(n)
		if f == nil || f.scr == nil {
			continue
		}
		sd := f.scr
		var port Rect
		if n == p.tree.root {
			port = Rect{sd.cx, sd.cy, sd.cw, sd.ch}
		} else {
			cr, ok := p.BoundingClientRect(n)
			if !ok {
				continue
			}
			port = Rect{cr.X + sd.cx, cr.Y + sd.cy, sd.cw, sd.ch}
		}
		pt, pr, pb, pl := p.scrollEdges(n, "scroll-padding", port.W)
		ox, oy := p.scrollOf(n, sd)
		top, bottom := er.Y-shiftY-mt, er.Y-shiftY+er.H+mb
		left, right := er.X-shiftX-ml, er.X-shiftX+er.W+mr
		ny, nx := oy, ox
		block, inline := o.Block, o.Inline
		if o.OnlyIfNeeded {
			block = alignIfNeeded(block, top, bottom, port.Y+pt, port.Y+port.H-pb)
			inline = alignIfNeeded(inline, left, right, port.X+pl, port.X+port.W-pr)
		}
		ny += alignDelta(block, ScrollAlignStart, top, bottom, port.Y+pt, port.Y+port.H-pb)
		nx += alignDelta(inline, ScrollAlignNearest, left, right, port.X+pl, port.X+port.W-pr)
		nx, ny = sd.clampX(nx), sd.clampY(ny)
		plans = append(plans, plan{n, nx, ny, p.wantsSmooth(n, o.Behavior)})
		shiftX += nx - ox
		shiftY += ny - oy
		if o.Container == ScrollContainerNearest {
			break
		}
	}
	for _, pl := range plans {
		if pl.smooth {
			p.ScrollToWith(pl.n, pl.x, pl.y, ScrollOptions{Behavior: ScrollBehaviorSmooth})
		} else {
			p.cancelSmooth(pl.n)
			p.ScrollTo(pl.n, pl.x, pl.y)
		}
	}
	if h := p.host; h != nil && p.fdepth <= maxFrameDepth && o.Container == ScrollContainerAll {
		h.parent.ScrollIntoViewWith(h.el, o)
	}
}

// alignIfNeeded is where an element goes under
// [ScrollIntoViewOptions].OnlyIfNeeded: one partly in sight moves to the
// nearest edge, which leaves one wholly in sight where it is, and only one out
// of sight goes to align (observed in browsers).
func alignIfNeeded(align ScrollAlign, start, end, portS, portE float64) ScrollAlign {
	if end > portS && start < portE {
		return ScrollAlignNearest
	}
	return align
}

// alignDelta is how far a scrollport has to move so an element spanning
// [start, end] lands at align in the port [portS, portE] (CSSOM View 1,
// scroll an element into view); def stands for ScrollAlignDefault.
func alignDelta(align, def ScrollAlign, start, end, portS, portE float64) float64 {
	if align == ScrollAlignDefault {
		align = def
	}
	switch align {
	case ScrollAlignCenter:
		return (start+end)/2 - (portS+portE)/2
	case ScrollAlignEnd:
		return end - portE
	case ScrollAlignNearest:
		size, portSize := end-start, portE-portS
		switch {
		case start < portS && end > portE, start >= portS && end <= portE:
			return 0
		case start < portS && size < portSize, end > portE && size > portSize:
			return start - portS
		default:
			return end - portE
		}
	}
	return start - portS
}

// wantsSmooth resolves a behavior against scroll-behavior.
func (p *Page) wantsSmooth(id NodeID, b ScrollBehavior) bool {
	switch b {
	case ScrollBehaviorSmooth:
		return true
	case ScrollBehaviorAuto:
		v, _ := p.computedValue(id, "", "scroll-behavior")
		return v == "smooth"
	}
	return false
}

func (p *Page) cancelSmooth(id NodeID) {
	for i, s := range p.smooth {
		if s.id == id {
			p.smooth = append(p.smooth[:i], p.smooth[i+1:]...)
			return
		}
	}
}

func (p *Page) startSmooth(id NodeID, fx, fy, tx, ty float64) {
	d := math.Hypot(tx-fx, ty-fy)
	dur := math.Min(math.Max(25*math.Sqrt(d), 100), 750)
	p.smooth = append(p.smooth, smoothScroll{id: id, fx: fx, fy: fy, tx: tx, ty: ty, start: p.in().now, dur: dur})
}

// smoothAdvance moves the smooth scrolls to the host time.
func (p *Page) smoothAdvance() {
	if len(p.smooth) == 0 {
		return
	}
	now := p.in().now
	live := p.smooth
	p.smooth = nil
	var keep []smoothScroll
	for _, s := range live {
		if !p.tree.valid(s.id) {
			continue
		}
		t := (now - s.start) / s.dur
		if t >= 1 {
			p.scrollToRaw(s.id, s.tx, s.ty)
			p.snapAfterScroll(s.id, 0, 0, false)
			continue
		}
		if t < 0 {
			t = 0
		}
		e := t * t * (3 - 2*t)
		p.scrollToRaw(s.id, s.fx+float64((s.tx-s.fx)*e), s.fy+float64((s.ty-s.fy)*e))
		keep = append(keep, s)
	}
	p.smooth = append(keep, p.smooth...)
}
