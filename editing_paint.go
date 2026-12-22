package onerender

// partCaret is the display list part of the caret of an editing host.
const partCaret = 361

// caretColorOf returns the colour of the caret in an element: caret-color, or
// the text colour while it is auto (CSS UI 4 section 6.2).
func (p *Page) caretColorOf(id NodeID) Color {
	cur := Color{0, 0, 0, 1}
	if st := p.tree.nodes[id].style; st != nil {
		cur = st.Color
	}
	if p.styles == nil {
		return cur
	}
	n := p.DOMNode(id)
	if !n.Valid() {
		return cur
	}
	cs := p.styles.ComputedStyle(n)
	if p.insideVisited(n.Index()) {
		// The caret colour is one of the colours a visited link may change
		// (CSS Selectors 4 section 8.2).
		if vcs := p.styles.VisitedStyle(n); vcs != nil {
			cs = vcs
		}
	}
	if cs == nil {
		return cur
	}
	v := asciiLower(trimSpace(cs.Get("caret-color")))
	if v == "" || v == "auto" || v == "currentcolor" {
		return cur
	}
	if c, ok := cssColor(v, cur); ok {
		return c
	}
	return cur
}

// paintCaret draws the caret of the focused editing host while it blinks on:
// a collapsed selection shows as a one px bar the height of its line, over
// everything else (observed in browsers; the HTML Standard leaves the look of
// the caret to the user agent).
func (q *painter) paintCaret() {
	if host, r, c, on, ok := q.p.hostCaret(); ok {
		if !on {
			c = Color{}
		}
		q.l.SetNode(host)
		q.l.FillRect(q.uid(host, partCaret, 0), r, SolidPaint(c))
	}
}

// hostCaret returns what the caret of the focused editing host draws: its
// host, rectangle and colour, and whether the blink has it on. ok is false
// when there is no caret to draw (the selection is not collapsed, or a
// composition is under way). While the selection is collapsed the caret is
// always an item of the list, transparent in the off phase, so a blink changes
// one item in place and the shape of the list stays the same.
func (p *Page) hostCaret() (host NodeID, r Rect, c Color, on, ok bool) {
	host = p.focusedHost()
	if host == NoNode || p.sel == nil || p.sel.anchor != p.sel.focus || p.docComposing() {
		return NoNode, Rect{}, Color{}, false, false
	}
	r, ok = p.caretRect(p.sel.focus)
	if !ok {
		return NoNode, Rect{}, Color{}, false, false
	}
	owner := p.sel.focus.Node
	if p.tree.Kind(owner) == NodeText {
		owner = p.tree.Parent(owner)
	}
	if owner == NoNode {
		owner = host
	}
	return host, Rect{r.X, r.Y, 1, r.H}, p.caretColorOf(owner), p.CaretVisible(), true
}

// patchCaret brings the caret item of a list painted with the caret in another
// blink phase or place in line with the page, without painting anything else.
// The caret is the last item of a list, so a move takes it off and puts it on
// again; a blink with the caret where it was rewrites its colour in place. It
// reports false when the list is not in a shape that allows it.
func (p *Page) patchCaret(l *DisplayList) bool {
	if l.frames || len(l.stack) != 0 {
		return false
	}
	host, r, c, on, ok := p.hostCaret()
	if !ok {
		return p.patchFieldCaret(l)
	}
	id := MakeItemID(uint32(host), partCaret, 0)
	if !on {
		c = Color{}
	}
	i, found := l.ids[id]
	switch {
	case !found:
		return false
	case int(i) >= len(l.items) || l.items[i].Kind != ItemFillRect:
		return false
	case l.items[i].Rect != r:
		if int(i) != len(l.items)-1 {
			return false
		}
		l.items[i] = Item{}
		l.items = l.items[:i]
		delete(l.ids, id)
		l.stamp++
		l.SetNode(host)
		return l.FillRect(id, r, SolidPaint(c)) == nil
	}
	l.rewriteFill(int(i), r, SolidPaint(c))
	return true
}

// rewriteFill replaces the paint of the filled rectangle r at i, which keeps
// its place and its id.
func (l *DisplayList) rewriteFill(i int, r Rect, pt Paint) {
	h := newHasher(ItemFillRect)
	h.rect(r)
	l.paintHash(&h, pt)
	l.stamp++
	l.items[i].Paint, l.items[i].Content = pt, uint64(h)
}
