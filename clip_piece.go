package onerender

import "math"

// A break cuts a box into pieces that are copies of the whole box, so what
// was measured on the whole box (its scrollport) does not describe a piece
// along the axis the break cut. These helpers give the clip of a piece.

// dropCutBorders zeroes the border widths a piece does not draw: a box cut by
// a break has no border at the cut (CSS Fragmentation 3 section 5.3), so its
// clip reaches the cut, unless it repeats its decorations on every piece
// (box-decoration-break: clone, section 5.4).
func dropCutBorders(f *Fragment, bw *[4]float64) {
	st := f.Box.Style
	if st.BoxDecorationClone && !f.cd().carried {
		return
	}
	bs, be := blockEdges(st.WritingMode)
	if f.Resumed && f.cd().capT == 0 {
		bw[bs] = 0
	}
	if f.Continued && f.cd().capB == 0 {
		bw[be] = 0
	}
}

// trimEndEdge ends the content box of the last piece of a box cut by a break
// before the bottom border and padding of the whole box, which the piece's
// content extent includes. The end lies at the left in vertical-rl.
func trimEndEdge(f *Fragment, x, y float64, box Rect) Rect {
	e := f.cd().endEdge
	switch wm := f.Box.Style.WritingMode; {
	case !wm.Vertical():
		box.H = math.Max(0, f.H-f.padT-e)
	case wm.flow() == flowVRL:
		x0 := math.Max(box.X, x+e)
		box.X, box.W = x0, math.Max(0, box.X+box.W-x0)
	default:
		box.W = math.Max(0, math.Min(box.W, x+f.W-e-box.X))
	}
	return box
}

// cutsOffColumnAbs reports whether a box's end also ends what the absolutely
// positioned boxes below it show in the columns that follow.
func cutsOffColumnAbs(st *Style) bool {
	return st.OverflowY != OverflowVisible || st.Contain&ContainPaint != 0
}

// holdsItsAbs reports whether f is a box that no break cuts, clips, and is the
// containing block of the absolutely positioned boxes in it, which therefore
// show only where f itself does.
func holdsItsAbs(f *Fragment, kind FragmentationKind) bool {
	return cutsOffColumnAbs(f.Box.Style) && isAbsContainingBlock(f.Box.Style) && isMonolithicIn(f, kind)
}

// fixedIsClipped reports whether a box that clips holds the fixed box b: its
// containing block or one above that. Such a box shows inside that clip and is
// not repeated on every page.
func fixedIsClipped(b *Box) bool {
	held := false
	// The root clips nothing: its overflow is the page's.
	for a, depth := b.Parent, 0; a != nil && a.Parent != nil && depth < 4096; a, depth = a.Parent, depth+1 {
		st := a.Style
		if st == nil {
			continue
		}
		held = held || inlineIsContainingBlock(a, true)
		// Neither overflow nor paint containment applies to a non-atomic
		// inline box.
		if held && a.Kind != BoxInline && (st.OverflowX != OverflowVisible || st.OverflowY != OverflowVisible || st.Contain&ContainPaint != 0) {
			return true
		}
	}
	return false
}

// clipsNothing reports whether f only stands in for a box that has no piece
// in this fragmentainer and clips the axis the pages or columns run along:
// nothing the box holds shows there, not even within an
// overflow-clip-margin.
func clipsNothing(f *Fragment) bool {
	if !f.cd().ghost {
		return false
	}
	if f.Box.Style.WritingMode.Vertical() {
		return f.clipX
	}
	return f.clipY
}
