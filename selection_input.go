package onerender

import "math"

// pressDocument is the default action of a primary press that landed on page
// text rather than on a form control: it places the caret, selects a word or
// a paragraph on a double or triple click, extends with Shift, and begins a
// drag (UI Events section 3.6 mousedown; selectstart per HTML Standard
// section 6.7). A press on user-select: none text leaves the selection alone.
func (p *Page) pressDocument(t NodeID, in PointerInput, count int) {
	if p.UsedUserSelect(t) == UserSelectNone {
		return
	}
	if h := p.EditingHost(t); h != NoNode {
		p.pressHost(h, in, count)
		return
	}
	x, y := in.X, in.Y
	if count == 2 {
		x, y = p.outsideAllText(x, y)
	}
	pos, frag, ok := p.nearestTextFragment(x, y)
	// A press outside a host cannot put the selection into one (the editing
	// boundary of the press).
	if !ok || p.EditingHost(pos.Node) != NoNode {
		p.ClearSelection()
		return
	}
	shift := in.Modifiers&ModShift != 0 && count == 1 && p.sel != nil
	if !shift {
		parent := p.tree.Parent(pos.Node)
		if parent == NoNode || !p.dispatchTrusted(parent, "selectstart", true, true, nil) {
			return
		}
	}
	// user-select: all makes the nearest element that asks for it select as
	// one piece (CSS UI 4 section 6.2).
	for n, d := t, 0; n != NoNode && p.tree.valid(n) && d < 1<<16; n, d = p.tree.nodes[n].parent, d+1 {
		if st := p.tree.nodes[n].style; st != nil && st.UserSelect == UserSelectAll {
			if p.SelectNodeContents(n) {
				return
			}
			break
		}
	}
	switch {
	case shift:
		p.setDocSelection(p.sel.anchor, pos, true)
	case count == 2:
		a, b := p.doubleClickWord(pos, frag, in.X)
		p.setDocSelection(a, b, false)
	case count >= 3:
		p.selectParagraph(pos.Node)
	default:
		p.setDocSelection(pos, pos, true)
	}
}

// selectParagraph selects the text of the block that holds a text node.
func (p *Page) selectParagraph(node NodeID) {
	block := p.blockOf(node)
	items, _ := p.selectableItems()
	first, last := NoNode, NoNode
	for _, it := range items {
		if it.br || block != NoNode && !p.within(it.id, block) {
			continue
		}
		if first == NoNode {
			first = it.id
		}
		last = it.id
	}
	if first == NoNode {
		return
	}
	p.setDocSelection(TextPosition{first, 0}, TextPosition{last, utf16Len(p.tree.Text(last))}, false)
}

// dragDocSelection moves the focus of the selection being dragged to the text
// nearest the pointer.
func (p *Page) dragDocSelection(in PointerInput) {
	if h := p.EditingHost(p.sel.anchor.Node); h != NoNode {
		p.dragHost(h, in)
		return
	}
	if pos, ok := p.nearestTextPosition(in.X, in.Y); ok {
		p.setDocSelection(p.sel.anchor, p.confineSelection(p.sel.anchor, pos), true)
	}
}

// nearestTextPosition returns the caret position in selectable text nearest
// to a point in viewport px: the text under it, else the closest line, as a
// browser places a caret for a press beside or between lines.
func (p *Page) nearestTextPosition(x, y float64) (TextPosition, bool) {
	pos, _, ok := p.nearestTextFragment(x, y)
	return pos, ok
}

// nearestTextFragment is nearestTextPosition with the fragment it chose.
func (p *Page) nearestTextFragment(x, y float64) (TextPosition, *Fragment, bool) {
	items, _ := p.selectableItems()
	var best *Fragment
	var bestLeft, bestTop float64
	bdy, bdx := math.Inf(1), math.Inf(1)
	for _, it := range items {
		if it.br {
			continue
		}
		for _, fr := range p.fragIndex()[it.id] {
			r, dy, dx := p.fragDistance(fr, x, y)
			if dy < bdy || dy == bdy && dx < bdx {
				best, bestLeft, bestTop, bdy, bdx = fr.f, r.X, r.Y, dy, dx
			}
		}
	}
	if best == nil {
		return TextPosition{}, nil, false
	}
	c := p.caretInText(best, textAlong(best, x-bestLeft, y-bestTop))
	if !c.InText {
		return TextPosition{}, nil, false
	}
	return TextPosition{c.Text, c.Offset}, best, true
}

// doubleClickWord returns what a double click selects when the caret nearest
// to it is pos, in the fragment f; x is where the pointer was, in viewport px.
func (p *Page) doubleClickWord(pos TextPosition, f *Fragment, x float64) (TextPosition, TextPosition) {
	if p.atLineEnd(f, pos.Offset) {
		return p.lineEndWord(pos, f, x)
	}
	run := p.textRunAround(pos.Node)
	return run.span(wordAt(run.text, run.offset(pos)))
}

// fragDistance returns where a fragment shows and how far a point is from it,
// across lines and along them.
func (p *Page) fragDistance(fr fragRect, x, y float64) (r Rect, dy, dx float64) {
	r = p.shifted(fr)
	if y < r.Y {
		dy = r.Y - y
	} else if y >= r.Y+r.H {
		dy = y - (r.Y + r.H)
	}
	if x < r.X {
		dx = r.X - x
	} else if x > r.X+r.W {
		dx = x - (r.X + r.W)
	}
	if fr.f.Box != nil && fr.f.Box.Style.WritingMode.Vertical() {
		dx, dy = dy, dx
	}
	return r, dy, dx
}
