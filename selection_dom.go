package onerender

import "fmt"

// The selection as the DOM's Selection and Range describe it (DOM Standard
// section 5, Selection API). A boundary point is a [TextPosition]: a node and
// an offset, UTF-16 units into the data of a text node and a child index for
// any other node. Unlike [Page.SetSelection] these calls take any node of the
// document, so a selection can run between elements, over a table or across
// content that shows no text; painting and [Page.SelectedText] read only the
// visible text between the two points.

// pointLength is the largest offset a boundary point in node may have: the
// UTF-16 length of a text node's data, the number of children of anything else.
func (p *Page) pointLength(id NodeID) int {
	t := p.tree
	if t.nodes[id].kind == NodeText {
		return utf16Len(t.Text(id))
	}
	return p.childCount(id)
}

// ErrNoSelection is returned by [Page.ExtendSelection] when the document has
// no selection to extend. It matches [ErrInvalidArgument].
var ErrNoSelection error = argError("onerender: the document has no selection")

// checkPoint returns nil when pt names a node of the document and an offset
// within it, [ErrNotConnected] for a node that is not in the document, and an
// error matching [ErrInvalidArgument] for an offset outside the node.
func (p *Page) checkPoint(pt TextPosition) error {
	t := p.tree
	if t == nil || !t.valid(pt.Node) || t.nodes[pt.Node].removed || t.nodes[pt.Node].synth || t.nodes[pt.Node].pseudo != PseudoNone {
		return ErrNotConnected
	}
	if pt.Offset < 0 || pt.Offset > p.pointLength(pt.Node) {
		return fmt.Errorf("%w: offset %d is outside the node", ErrInvalidArgument, pt.Offset)
	}
	return nil
}

// SelectBetween makes the selection run from anchor to focus, as
// Selection.setBaseAndExtent does. Either point may name any node of the
// document; the selection keeps the points as given, so its focus may come
// before its anchor. It returns [ErrNotConnected] when a node is not in the
// document and an error matching [ErrInvalidArgument] when an offset is beyond
// its node, and leaves the selection as it was. A change fires
// selectionchange at the document, and any selection in a text control is
// cleared.
func (p *Page) SelectBetween(anchor, focus TextPosition) error {
	p.Layout()
	if err := p.checkPoint(anchor); err != nil {
		return err
	}
	if err := p.checkPoint(focus); err != nil {
		return err
	}
	p.setFreeSelection(anchor, focus)
	return nil
}

// setFreeSelection stores a selection whose points are any boundary points.
func (p *Page) setFreeSelection(a, f TextPosition) {
	p.setDocSelection(a, f, false)
	p.sel.free = true
}

// CollapseSelection puts a caret at pos, as Selection.collapse does. It
// returns the errors of [Page.SelectBetween], leaving the selection as it was,
// when pos is not a point of the document.
func (p *Page) CollapseSelection(pos TextPosition) error {
	return p.SelectBetween(pos, pos)
}

// ExtendSelection moves the focus to pos and keeps the anchor, as
// Selection.extend does. It returns [ErrNoSelection] when the document has no
// selection, and the errors of [Page.SelectBetween] when pos is not a point of
// the document.
func (p *Page) ExtendSelection(pos TextPosition) error {
	a, _, ok := p.selectionPoints()
	if !ok {
		return ErrNoSelection
	}
	return p.SelectBetween(a, pos)
}

// SelectAllChildren selects everything inside id, from before its first child
// to after its last, as Selection.selectAllChildren does. It returns
// [ErrNotConnected] when id is not a node of the document.
func (p *Page) SelectAllChildren(id NodeID) error {
	p.Layout()
	if p.tree == nil || !p.tree.valid(id) {
		return ErrNotConnected
	}
	return p.SelectBetween(TextPosition{id, 0}, TextPosition{id, p.pointLength(id)})
}

// selectionPoints is the stored anchor and focus of the selection, without
// the check that its text is still there.
func (p *Page) selectionPoints() (anchor, focus TextPosition, ok bool) {
	if p.sel == nil {
		return TextPosition{}, TextPosition{}, false
	}
	return p.sel.anchor, p.sel.focus, true
}

// SelectionRange returns the selection as the Range it holds: the boundary
// point that comes first in tree order and the one that comes last, whichever
// way the selection was made. ok is false when the document has no selection.
// Selection reports the same points as anchor and focus, in the order the
// selection was made.
func (p *Page) SelectionRange() (start, end TextPosition, ok bool) {
	a, f, ok := p.Selection()
	if !ok {
		return TextPosition{}, TextPosition{}, false
	}
	if p.cmpPoints(a, f) > 0 {
		a, f = f, a
	}
	return a, f, true
}
