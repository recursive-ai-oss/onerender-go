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
	p := q.p
	host := p.focusedHost()
	if host == NoNode || p.sel == nil || p.sel.anchor != p.sel.focus || p.docComposing() || !p.CaretVisible() {
		return
	}
	r, ok := p.caretRect(p.sel.focus)
	if !ok {
		return
	}
	owner := p.sel.focus.Node
	if p.tree.Kind(owner) == NodeText {
		owner = p.tree.Parent(owner)
	}
	if owner == NoNode {
		owner = host
	}
	q.l.SetNode(host)
	q.l.FillRect(q.uid(host, partCaret, 0), Rect{r.X, r.Y, 1, r.H}, SolidPaint(p.caretColorOf(owner)))
}
