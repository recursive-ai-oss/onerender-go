package onerender

import "math"

// The faces of the date, time, colour and suggestion controls: the swatch
// button of a colour input and the buttons at the end of the others.

// colorFace paints the button of a colour input and the swatch in it.
func (c *faceCtx) colorFace(ctl *ctl, bb Rect) {
	face, edge := rgb8(239, 239, 239), rgb8(118, 118, 118)
	if c.off {
		face, edge = rgba8(239, 239, 239, 0.3), rgba8(118, 118, 118, 0.3)
	}
	if c.dark {
		face, edge = darkButton, darkButton
	}
	if c.forced {
		face, edge = c.sys("buttonface"), c.sys("buttonborder")
		if c.off {
			edge = c.sys("graytext")
		}
	}
	c.rrect(bb, 0, face)
	// the face is zoomed with the control
	z := float64(c.st.effZoom())
	c.ring(bb, 0, z, edge)
	if !c.styledSwatch(ctl) {
		c.swatch(ctl, Rect{bb.X + 4*z, bb.Y + 5*z, bb.W - 8*z, bb.H - 10*z})
	}
}

// swatch paints the colour of a colour input in its swatch box, with the thin
// grey outline browsers give it.
func (c *faceCtx) swatch(ctl *ctl, sw Rect, disc ...bool) {
	if !(sw.W > 0 && sw.H > 0) {
		return
	}
	col, ok := cssColor(ctl.value, Color{})
	if !ok {
		return
	}
	if c.off {
		col.A *= 0.4
	}
	if len(disc) > 0 && disc[0] {
		c.rrect(sw, sw.W/2, col)
		return
	}
	c.rrect(sw, 0, col)
	c.ring(sw, 0, float64(c.st.effZoom()), rgb8(119, 119, 119))
}

// dateIndicator paints the picker button at the end of a date or time input: a
// calendar, or a clock for a time.
func (c *faceCtx) dateIndicator(ctl *ctl, bb Rect) {
	if ctl.dt.ios {
		// Safari on iOS opens its picker from the pill itself.
		return
	}
	col := c.st.Color
	if c.off {
		col = rgb8(165, 165, 165)
	}
	if c.dark {
		col = rgb8(0xeb, 0xeb, 0xeb)
	}
	if c.forced {
		col = c.sys("fieldtext")
		if c.off {
			col = c.sys("graytext")
		}
	}
	if ctl.dt.onBtn && c.q.p.in().focus == c.node && !c.off {
		// The focused picker button carries the focus ring: a square two px
		// ring around the button's box (observed in browsers).
		ir, ok := c.q.p.facePart(c.node, ctl, ControlPartPickerIndicator)
		br, ok2 := c.q.p.BoundingClientRect(c.node)
		if ok && ok2 {
			c.ring(Rect{bb.X + (ir.X - br.X), bb.Y + (ir.Y - br.Y), ir.W, ir.H}, 0, 2, rgb8(16, 16, 16))
		}
	}
	right := bb.X + bb.W - float64(c.st.BorderWidth[EdgeRight]) - 3
	cy := bb.Y + bb.H/2
	top := math.Round(cy - 6.5)
	// The shapes are Chrome's, measured on its pixels at 16px text: a clock
	// 14px across with a 1.4px ring, and a calendar 12.5px square with a 1.25px
	// outline, a solid header and two binding tabs.
	if ctl.dt.kind == dtTime {
		cx := right - 8.5
		if c.st.Direction == DirectionRTL {
			// The clock of a right-to-left field sits a pixel further in
			// (observed in browsers; the calendar does not).
			cx--
		}
		c.ring(Rect{cx - 7, top - 0.5 + 0, 14, 14}, 7, 1.4, col)
		my := top + 6.5
		c.stroke([][2]float64{{cx - 0.2, my - 3.5}, {cx - 0.2, my + 0.5}, {cx + 3.1, my + 2.8}}, 1.1, col)
		return
	}
	bx := right - 7 - 6.25
	c.ring(Rect{bx, top, 12.5, 12.5}, 1.5, 1.25, col)
	c.rrect(Rect{bx, top, 12.5, 3}, 0, col)
	c.rrect(Rect{bx + 1.87, top - 1.8, 1.25, 2}, 0.6, col)
	c.rrect(Rect{bx + 9.38, top - 1.8, 1.25, 2}, 0.6, col)
}

// listArrow paints the arrow that opens the suggestions of an input: a solid
// triangle that browsers show while the input has the focus or the pointer
// over it, and nothing otherwise (observed in browsers).
func (c *faceCtx) listArrow(bb Rect) {
	if c.off || (c.q.p.in().focus != c.node && !c.q.p.Hovered(c.node)) {
		return
	}
	col := rgb8(0, 0, 0)
	if c.dark {
		col = rgb8(0xeb, 0xeb, 0xeb)
	}
	if c.forced {
		col = c.sys("fieldtext")
	}
	// Measured on Chrome's pixels at 16px text: ten and a half px across the
	// top, eight and a half px high, centred fifteen px from the right edge.
	cx := bb.X + bb.W - float64(c.st.BorderWidth[EdgeRight]) - 13
	cy := bb.Y + bb.H/2
	var b PathBuilder
	b.MoveTo(cx-5.2, cy-3.75)
	b.LineTo(cx+5.2, cy-3.75)
	b.LineTo(cx, cy+4.8)
	b.Close()
	c.q.l.SetNode(c.node)
	c.q.l.FillPath(c.q.uid(c.node, partControl, c.idx), b.P, FillNonZero, SolidPaint(col))
	c.idx++
}
