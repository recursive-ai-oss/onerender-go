package onerender

import "errors"

// ErrNoSuchPage is returned by [PagedDocument.PaintPage] for a page index
// outside the document.
var ErrNoSuchPage = errors.New("onerender: no such page")

// PaintPage paints page i of the paginated document into l, which it clears
// first. The list is in the page's own coordinates (origin at the page box's
// top-left corner, margins included), CSS px, and covers the page box's
// background, the background the root element or body propagates to the
// canvas, the margin boxes and the page's share of the content, in that
// order (CSS Paged Media 3 section 3.3, CSS Backgrounds 3 section 2.11.2).
// It returns an error when i is out of range or a list limit stops the
// painting (the list then holds what fit and is valid). Blank pages paint
// only their own and the margin boxes' backgrounds and text.
func (d *PagedDocument) PaintPage(l *DisplayList, i int, opts PaintOptions) error {
	l.Clear()
	if d == nil || d.p == nil || i < 0 || i >= len(d.Pages) {
		return ErrNoSuchPage
	}
	p := d.p
	pb := d.Pages[i]
	if p.root == nil || p.root.Box == nil {
		return nil
	}
	q := &painter{p: p, l: l, dpr: p.opts.DevicePixelRatio, tags: opts.Tags}
	if q.dpr <= 0 {
		q.dpr = 1
	}
	n := p.tree.Len() + 1
	q.seen = make([]bool, n)
	q.seq = make([]uint16, n)
	q.used = map[ItemID]struct{}{}
	q.vpW, q.vpH = pb.Size[0], pb.Size[1]
	q.pageRoot = pb.Content
	box := Rect{0, 0, pb.Size[0], pb.Size[1]}
	if pb.Background.A > 0 {
		l.SetNode(NoNode)
		l.FillRect(q.uid(NoNode, partBackdrop, i), box, SolidPaint(pb.Background))
	}
	if !pb.Blank {
		q.paintCanvasIn(box)
	}
	for k := range pb.MarginBoxes {
		mb := &pb.MarginBoxes[k]
		if mb.Background.A > 0 && mb.Rect.W > 0 && mb.Rect.H > 0 {
			l.SetNode(NoNode)
			l.FillRect(q.uid(NoNode, partBackground, k), mb.Rect, SolidPaint(mb.Background))
		}
		if mb.Content != nil && mb.Content.Box != nil {
			q.pageRoot = nil
			q.paintContext(mb.Content, mb.Rect.X, mb.Rect.Y, nil)
			q.settle()
		}
	}
	q.pageRoot = pb.Content
	if pb.Content != nil && pb.Content.Box != nil {
		// The content is clipped to the page area, as in print.
		l.PushClipRect(q.uid(NoNode, partClip, i), pb.Area)
		q.paintContext(pb.Content, pb.Area.X, pb.Area.Y, nil)
		q.settle()
		l.PopClip()
	}
	return l.Validate()
}

// settle closes the scopes a painted context left open.
func (q *painter) settle() {
	for len(q.open) > 0 {
		q.popOpen()
	}
}
