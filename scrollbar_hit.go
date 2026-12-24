package onerender

import "math"

// IsOverScrollbar reports whether a point in viewport coordinates is on a
// classic scroll bar: the thumb, the track, an arrow button or the corner
// where two bars meet, of the viewport or of the scroll container under the
// point, at the current scroll offsets and transforms. A host that starts a
// text selection on a primary press asks it first, so that a press on a bar
// leaves the selection alone.
//
// It is false for a page laid out with [ScrollbarsHidden] (overlay bars take
// no room), for a box whose scrollbar-width is none, for a point outside the
// viewport, and for a NaN point. A point inside an iframe is answered by the
// frame's own document.
func (p *Page) IsOverScrollbar(x, y float64) bool {
	if math.IsNaN(x) || math.IsNaN(y) || p.opts.Scrollbars != ScrollbarsClassic {
		return false
	}
	p.Layout()
	if p.root == nil || x < 0 || y < 0 || math.Round(x) >= p.opts.Width || math.Round(y) >= p.opts.Height {
		return false
	}
	// The viewport's bars lie over everything else at the window's edge.
	if p.root.scr != nil && p.root.Box != nil && inBars(p.root.scr, p.rootBarStyle(), p.opts.Scrollbars, x, y) {
		return true
	}
	res, ok := p.hitLocal(x, y)
	if !ok || res.Element == NoNode || !p.tree.valid(res.Element) {
		return false
	}
	if child, _, cx, cy := p.frameUnder(x, y); child != nil {
		return child.IsOverScrollbar(cx, cy)
	}
	// A bar sits in the scroller's padding box edge, outside its scroll port,
	// so no content covers it and the scroller itself is what a point on its
	// bar hits. res.LocalX and LocalY are that point with the box's transforms undone.
	f := p.boxFragment(res.Element)
	if f == nil || f == p.root || f.scr == nil || f.Box == nil {
		return false
	}
	return inBars(f.scr, f.Box.Style, p.opts.Scrollbars, res.LocalX, res.LocalY)
}

// rootBarStyle is the style whose scrollbar-width the viewport's bars follow.
func (p *Page) rootBarStyle() *Style {
	if p.root.Box != nil && p.root.Box.Style != nil {
		return p.root.Box.Style
	}
	return NewStyle()
}

// inBars reports whether a point, in the space of the box's border box
// (viewport space for the viewport), is on one of the box's bars or on the
// corner between them. A bar of a box whose inline-end side is the left (a
// right-to-left box) lies in the room the box keeps on that side.
func inBars(sd *scrollData, st *Style, mode ScrollbarMode, x, y float64) bool {
	v, h := barWidths(st, mode)
	if v <= 0 && h <= 0 || sd.bars == (barSet{}) {
		return false
	}
	barX := sd.barX(v)
	in := func(rx, ry, rw, rh float64) bool {
		return x >= rx && x < rx+rw && y >= ry && y < ry+rh
	}
	switch {
	case sd.bars.v && in(barX, sd.cy, v, sd.ch):
		return true
	case sd.bars.h && in(sd.cx, sd.cy+sd.ch, sd.cw, h):
		return true
	case sd.bars.v && sd.bars.h && in(barX, sd.cy+sd.ch, v, h):
		return true
	}
	return false
}

// barX is where the vertical bar starts across, in the space of the box's
// children: against the scrollport's right edge, or its left edge when the
// bar lies on the left (a right-to-left box).
func (s *scrollData) barX(thick float64) float64 {
	if s.barLeft {
		return s.cx - thick
	}
	return s.cx + s.cw
}
