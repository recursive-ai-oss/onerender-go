package onerender

import "math"

// HitResult is what [Page.HitTest] finds under a point.
type HitResult struct {
	// Element is the topmost element under the point, as
	// [Page.ElementFromPoint] answers it.
	Element NodeID
	// LocalX and LocalY are the point in the element's border-box space: the
	// distance from the box's top-left corner, after undoing the transforms
	// of the box and its ancestors. For a box split over lines or pages they
	// are relative to the piece under the point.
	LocalX, LocalY float64
	// Text is the text node whose text is nearest the point inside the
	// element, or NoNode when the element has no text of its own.
	Text NodeID
	// IsText is true when the point lies over the glyphs' line box of Text;
	// a point beside or past the end of a line has the nearest position in
	// TextOffset with IsText false.
	IsText bool
	// TextOffset is the caret position nearest the point, in UTF-16 units of
	// Text's data. It is meaningful when Text is not NoNode.
	TextOffset int
}

// HitTest finds what is under a point in viewport coordinates: the element
// with the point in its own box space, and the text position when there is
// text. ok is false for a point outside the viewport.
func (p *Page) HitTest(x, y float64) (HitResult, bool) {
	p.Layout()
	if p.root == nil || x < 0 || y < 0 || math.Round(x) >= p.opts.Width || math.Round(y) >= p.opts.Height {
		return HitResult{}, false
	}
	w := p.hit.get(p)
	defer p.hit.put(w)
	w.buildContext(p.root, 0, 0, identityAffine, nil, &w.list.items, nil)
	res := HitResult{Element: NoNode, Text: NoNode, LocalX: x, LocalY: y}
	for i := len(w.list.items) - 1; i >= 0; i-- {
		it := &w.list.items[i]
		if it.skip || it.node == NoNode || !w.hits(it, x, y) {
			continue
		}
		res.Element = it.node
		lx, ly := it.inv.apply(x, y)
		res.LocalX, res.LocalY = lx-it.r.X, ly-it.r.Y
		break
	}
	if res.Element != NoNode {
		// The item found may be a line of the element's own text; the local
		// point is measured in the element's border box, so find the item of
		// that box.
		var boxes []*Fragment
		if int(res.Element) < len(p.fragIndex()) {
			for _, fr := range p.fragIndex()[res.Element] {
				boxes = append(boxes, fr.f)
			}
		}
	items:
		for i := len(w.list.items) - 1; i >= 0; i-- {
			it := &w.list.items[i]
			if it.node != res.Element || it.skip || !w.hits(it, x, y) {
				continue
			}
			for _, f := range boxes {
				if f.Kind != FragText && math.Abs(f.W-it.r.W) < 1e-6 && math.Abs(f.H-it.r.H) < 1e-6 {
					lx, ly := it.inv.apply(x, y)
					res.LocalX, res.LocalY = lx-it.r.X, ly-it.r.Y
					break items
				}
			}
		}
	}
	if res.Element == NoNode {
		res.Element = p.tree.root
	}
	if res.Element == NoNode {
		return HitResult{}, false
	}
	if c, ok := p.CaretFromPoint(x, y); ok && c.InText {
		res.Text, res.TextOffset = c.Text, c.Offset
		for _, r := range p.TextRects(c.Text) {
			if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
				res.IsText = true
				break
			}
		}
	}
	return res, true
}
