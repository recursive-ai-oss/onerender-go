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
	c.ring(bb, 0, 1, edge)
	sw := Rect{bb.X + 4, bb.Y + 5, bb.W - 8, bb.H - 10}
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
	c.rrect(sw, 0, col)
	c.ring(sw, 0, 1, rgb8(119, 119, 119))
}

// dateIndicator paints the picker button at the end of a date or time input: a
// calendar, or a clock for a time.
func (c *faceCtx) dateIndicator(ctl *ctl, bb Rect) {
	col := rgb8(97, 97, 97)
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
	right := bb.X + bb.W - float64(c.st.BorderWidth[EdgeRight]) - 3
	cy := bb.Y + bb.H/2
	box := Rect{right - 13, math.Round(cy - 6.5), 13, 13}
	if ctl.dt.kind == dtTime {
		c.ring(box, 6.5, 1.3, col)
		mx, my := box.X+6.5, box.Y+6.5
		c.stroke([][2]float64{{mx, my - 4}, {mx, my}, {mx + 3, my + 1.8}}, 1.2, col)
		return
	}
	c.ring(box, 1.5, 1.3, col)
	c.rrect(Rect{box.X, box.Y, box.W, 4}, 0, col)
	for i := 0; i < 3; i++ {
		c.rrect(Rect{box.X + 2.5 + float64(i)*3.5, box.Y + 6.5, 2, 2}, 0, col)
	}
	c.rrect(Rect{box.X + 2.5, box.Y + 9.5, 2, 2}, 0, col)
	c.rrect(Rect{box.X + 6, box.Y + 9.5, 2, 2}, 0, col)
}

// listArrow paints the arrow that opens the suggestions of an input.
func (c *faceCtx) listArrow(bb Rect) {
	col := rgb8(97, 97, 97)
	if c.off {
		col = rgb8(165, 165, 165)
	}
	if c.dark {
		col = rgb8(0xeb, 0xeb, 0xeb)
	}
	r := bb.X + bb.W - float64(c.st.BorderWidth[EdgeRight]) - 3
	cy := bb.Y + bb.H/2
	c.stroke([][2]float64{{r - 11, cy - 2.2}, {r - 7.5, cy + 1.4}, {r - 4, cy - 2.2}}, 1.6, col)
}
