package onerender

import "math"

// paintResizeHandle draws the resize handle of a box above its content, in
// the corner of its padding box (CSS UI 4 section 5.1). Two diagonal strokes
// of 7 and 3 whole device pixels end the handle, each followed by a lighter
// one a pixel to the side; a right-to-left box mirrors them into the bottom
// left corner, one pixel lower (observed in browsers).
func (q *painter) paintResizeHandle(op *paintOp) {
	f := op.f
	if !q.p.drawsResizeHandle(f) || skipVisible(f.Box.Style) {
		return
	}
	st := f.Box.Style
	x, y := op.x, op.y
	bl, br, bt, bb := st.BorderWidth[3], st.BorderWidth[1], st.BorderWidth[0], st.BorderWidth[2]
	// Edges snap to device pixels as the box does, so the strokes land on
	// whole pixels wherever a flex or fractional offset put the box.
	R, B := q.snap(x+f.W)-br, q.snap(y+f.H)-bb
	L := q.snap(x) + bl
	_ = bt
	left := q.p.styleDirRTL(f.Node) && st.WritingMode == WritingModeHorizontalTb
	dark := usedDarkScheme(st.ColorScheme, q.p.opts.DarkScheme)
	darkCol, lightCol := rgb8(102, 102, 102), rgb8(255, 255, 255)
	if dark {
		darkCol = rgb8(0xa5, 0xa5, 0xa5)
	}
	// Each stroke runs through pixel centres, from (ax, ay) to (bx, by); u is
	// the length of one pixel step: a CSS pixel for the desktop handle, whose
	// strokes scale with the page, and a device pixel for the phone mark.
	type seg struct{ ax, ay, bx, by float64 }
	var segs [2]seg
	dx, u := 0.0, 1.0
	touch := q.p.opts.mediaOf().AnyPointer != PointerFine
	if touch {
		// Phone browsers draw a smaller mark: two touching strokes of four
		// device pixels, each followed by one lighter pixel, whatever the
		// device pixel ratio (observed in Chrome for Android).
		u = 1 / q.dpr
		sx, ex := 1.0, R
		if left {
			sx, ex = -1, L
		}
		cx, cy := ex-sx*2.5*u, B-5.5*u
		segs = [2]seg{
			{cx, cy, cx - sx*3*u, cy + 3*u},
			{cx - sx*u, cy - u, cx - sx*4*u, cy + 2*u},
		}
		dx = sx * u
	} else if left {
		segs = [2]seg{{L + 2.5, B - 7.5, L + 8.5, B - 1.5}, {L + 2.5, B - 3.5, L + 4.5, B - 1.5}}
		dx = -1
	} else {
		segs = [2]seg{{R - 2.5, B - 8.5, R - 8.5, B - 2.5}, {R - 2.5, B - 4.5, R - 4.5, B - 2.5}}
		dx = 1
	}
	l := q.l
	l.SetNode(f.Node)
	idx := 200
	draw := func(s seg, ox float64, col Color) {
		var b PathBuilder
		// A one pixel wide stroke along the diagonal, as a quad of half-width 0.5.
		dxs, dys := s.bx-s.ax, s.by-s.ay
		d := math.Hypot(dxs, dys)
		nx, ny := -dys/d*0.5*u, dxs/d*0.5*u
		b.MoveTo(s.ax+ox+nx, s.ay+ny)
		b.LineTo(s.bx+ox+nx, s.by+ny)
		b.LineTo(s.bx+ox-nx, s.by-ny)
		b.LineTo(s.ax+ox-nx, s.ay-ny)
		b.Close()
		l.FillPath(q.uid(f.Node, partControl, idx), b.P, FillNonZero, SolidPaint(col))
		idx++
	}
	for _, s := range segs {
		if !dark {
			if touch {
				// The phone mark's lighter pixel is one pixel beside the
				// stroke's first, not a copy of the whole stroke.
				var b PathBuilder
				cx, cy := s.ax+dx, s.ay
				b.MoveTo(cx-u/2, cy-u/2)
				b.LineTo(cx+u/2, cy-u/2)
				b.LineTo(cx+u/2, cy+u/2)
				b.LineTo(cx-u/2, cy+u/2)
				b.Close()
				l.FillPath(q.uid(f.Node, partControl, idx), b.P, FillNonZero, SolidPaint(lightCol))
				idx++
			} else {
				draw(s, dx, lightCol)
			}
		}
		draw(s, 0, darkCol)
	}
}
