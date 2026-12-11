package onerender

import "math"

// The resize handle (CSS UI 4 section 5.1): a scroll container whose resize
// property is not none shows a 15 px square in the corner at the end of its
// padding box, and dragging it sets the size of the box. The corner is the
// bottom right one, and the bottom left one for a right-to-left box, where
// a leftward drag widens the box (observed in browsers).

const (
	resizeHandleSize = 15 // the square a mouse press must land in
	// resizeTouchSize is the square a touch contact grabs the handle from,
	// larger than a mouse's because a finger is (observed in browsers on a
	// phone).
	resizeTouchSize = 31
	resizeMinSize   = 15 // a box never shrinks below the handle
)

// resizeSize is the border box size a drag gave an element; an axis a drag
// never touched keeps the author's size. The extras are the border, padding
// and scrollbar room of the box the drag measured, which turn a border box
// size into a content box size.
type resizeSize struct {
	w, h           float64
	hasW, hasH     bool
	extraW, extraH float64
}

// resizeDrag is a drag of a handle in progress.
type resizeDrag struct {
	id          NodeID
	x0, y0      float64 // the pointer when the drag began
	bbW, bbH    float64 // the border box when it began
	extraW      float64 // border, padding and scrollbar width: border box minus content box
	extraH      float64
	horiz, vert bool
	rtl         bool
	active      bool
}

// resizeAxes says which axes of an element a drag may change; both are false
// when the element has no handle: its resize is none, it is not a scroll
// container (its overflow is visible or clip in both axes), it has no box, or
// the host has no fine pointer (any-pointer is coarse or none), where browsers
// on phones draw no handle and start no drag. The computed resize stays as
// written.
func (p *Page) resizeAxes(id NodeID) (horiz, vert bool) {
	if k := p.opts.mediaOf().AnyPointer; k == PointerCoarse || k == PointerNone {
		return
	}
	t := p.tree
	if !t.valid(id) || t.nodes[id].kind != NodeElement || t.nodes[id].pseudo != PseudoNone {
		return
	}
	st := t.nodes[id].style
	if st == nil || st.Display == DisplayNone || st.Display == DisplayInline {
		return
	}
	if (st.OverflowX == OverflowVisible || st.OverflowX == OverflowClip) && (st.OverflowY == OverflowVisible || st.OverflowY == OverflowClip) {
		return
	}
	v, ok := p.computedValue(id, "", "resize")
	if !ok {
		return
	}
	switch v {
	case "both":
		return true, true
	case "horizontal":
		return true, false
	case "vertical":
		return false, true
	case "inline", "block":
		// Logical keywords follow the writing mode (CSS UI 4 section 5.1).
		inline := v == "inline"
		if st.WritingMode != WritingModeHorizontalTb {
			inline = !inline
		}
		return inline, !inline
	}
	return
}

// handleRect returns the square in which a press drags the handle of an
// element, in viewport coordinates, with whether the corner is the left one.
func (p *Page) handleRect(id NodeID) (r Rect, left, ok bool) {
	return p.handleRectSized(id, resizeHandleSize)
}

// handleRectSized is handleRect with the side of the square given, which is
// larger for a touch contact.
func (p *Page) handleRectSized(id NodeID, side float64) (r Rect, left, ok bool) {
	h, v := p.resizeAxes(id)
	if !h && !v {
		return Rect{}, false, false
	}
	bb, okb := p.BoundingClientRect(id)
	f := p.boxFragment(id)
	if !okb || f == nil || f.Box == nil || bb.W <= 0 || bb.H <= 0 {
		return Rect{}, false, false
	}
	left = p.styleDirRTL(id) && f.Box.Style.WritingMode == WritingModeHorizontalTb
	// The padding box: inside the borders.
	bl, br, bt, bbot := f.Box.Style.BorderWidth[3], f.Box.Style.BorderWidth[1], f.Box.Style.BorderWidth[0], f.Box.Style.BorderWidth[2]
	pad := Rect{bb.X + bl, bb.Y + bt, bb.W - bl - br, bb.H - bt - bbot}
	s := side
	if left {
		return Rect{pad.X, pad.Y + pad.H - s, s, s}, true, true
	}
	return Rect{pad.X + pad.W - s, pad.Y + pad.H - s, s, s}, false, true
}

// resizeTarget finds the element whose handle a point is on: the element
// under the point or the nearest ancestor with a handle there.
func (p *Page) resizeTarget(x, y float64, side float64) NodeID {
	if p.root == nil {
		return NoNode
	}
	t := p.hitElement(x, y)
	for n, d := t, 0; n != NoNode && p.tree.valid(n) && d < 1<<16; n, d = p.tree.nodes[n].parent, d+1 {
		if r, _, ok := p.handleRectSized(n, side); ok && x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
			return n
		}
	}
	return NoNode
}

// IsOverResizeHandle reports whether a viewport point is on the resize
// handle of an element, where a host shows a resize cursor.
func (p *Page) IsOverResizeHandle(x, y float64) bool {
	if p.in().xd != nil || math.IsNaN(x) || math.IsNaN(y) {
		return false
	}
	p.Layout()
	return p.resizeTarget(x, y, resizeHandleSize) != NoNode
}

// resizePointer takes the pointer input a handle drag consumes: the press on
// a handle, the moves while it is held and the release. The page fires no
// event for any of them (observed in browsers). It reports whether the
// input was taken.
func (p *Page) resizePointer(in PointerInput) bool {
	l := p.layer
	switch in.Action {
	case PointerDown:
		if in.Button != 0 {
			return false
		}
		p.Layout()
		side := float64(resizeHandleSize)
		if in.PointerType != PointerMouse {
			side = resizeTouchSize
		}
		id := p.resizeTarget(in.X, in.Y, side)
		if id == NoNode {
			return false
		}
		f := p.boxFragment(id)
		h, v := p.resizeAxes(id)
		_, left, _ := p.handleRect(id)
		d := resizeDrag{id: id, x0: in.X, y0: in.Y, bbW: f.W, bbH: f.H, horiz: h, vert: v, rtl: left, active: true}
		d.extraW, d.extraH = f.W-f.contW, f.H-f.contH
		if f.scr != nil {
			// The scrollbars sit inside the content width and height.
			d.extraW -= f.scr.room.l + f.scr.room.r
			d.extraH -= f.scr.room.bottom
		}
		p.lay().resizing = d
		return true
	case PointerMove:
		if l == nil || !l.resizing.active {
			return false
		}
		p.resizeTo(in.X, in.Y)
		return true
	case PointerUp:
		if l == nil || !l.resizing.active {
			return false
		}
		p.resizeTo(in.X, in.Y)
		l.resizing = resizeDrag{}
		return true
	case PointerCancel, PointerLeave:
		if l != nil && l.resizing.active && in.Action == PointerCancel {
			l.resizing = resizeDrag{}
			return true
		}
	}
	return false
}

// resizeTo applies a drag to the pointer position: the box grows by the
// pointer's travel, mirrored for a right-to-left box, and never below the
// handle's size.
func (p *Page) resizeTo(x, y float64) {
	d := &p.lay().resizing
	if !p.tree.valid(d.id) {
		*d = resizeDrag{}
		return
	}
	dx, dy := x-d.x0, y-d.y0
	if d.rtl {
		dx = -dx
	}
	nw, nh := math.Max(resizeMinSize, d.bbW+dx), math.Max(resizeMinSize, d.bbH+dy)
	l := p.lay()
	if l.sizes == nil {
		l.sizes = map[NodeID]resizeSize{}
	}
	s := l.sizes[d.id]
	s.extraW, s.extraH = d.extraW, d.extraH
	if d.horiz {
		s.w, s.hasW = nw, true
	}
	if d.vert {
		s.h, s.hasH = nh, true
	}
	l.sizes[d.id] = s
	p.applySize(d.id)
}

// applySize puts the size a drag gave an element on its style, so layout
// reads it like an author's width and height.
func (p *Page) applySize(id NodeID) {
	t := p.tree
	if !t.valid(id) || t.nodes[id].style == nil || p.layer == nil {
		return
	}
	if _, ok := p.layer.sizes[id]; !ok {
		return
	}
	st := p.withSize(id, t.nodes[id].style)
	t.SetStyle(id, st)
}

// withSize returns the style with the size a drag gave the element, or st
// itself when it has none. The size is the content box size, converted to the
// border box where the element's box-sizing says so; the element's own min and
// max sizes still cap it.
func (p *Page) withSize(id NodeID, st *Style) *Style {
	if p.layer == nil || st == nil {
		return st
	}
	s, ok := p.layer.sizes[id]
	if !ok {
		return st
	}
	c := *st
	if s.hasW {
		v := s.w
		if st.BoxSizing != BoxSizingBorder {
			v -= s.extraW
		}
		c.Width = PxLength(math.Max(0, v))
	}
	if s.hasH {
		v := s.h
		if st.BoxSizing != BoxSizingBorder {
			v -= s.extraH
		}
		c.Height = PxLength(math.Max(0, v))
	}
	return &c
}

// drawsResizeHandle reports whether a fragment's box shows a resize handle.
func (p *Page) drawsResizeHandle(f *Fragment) bool {
	if f == nil || f.Node == NoNode || f.Kind != FragBox || f.scr == nil {
		return false
	}
	if f.Box != nil && f.Box.Style != nil && f.Box.Style.nat.base {
		// A control with the basic appearance draws no native handle; its
		// resizer is a part the author styles.
		return false
	}
	h, v := p.resizeAxes(f.Node)
	return h || v
}
