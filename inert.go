package onerender

// Inertness (HTML Standard section 6.6.1): an element with the inert
// attribute and everything below it, and everything outside the topmost modal
// dialog while one is shown, takes no pointer hits, no focus and no text
// selection.

// Inert reports whether an element is inert: it or an ancestor has the inert
// attribute, or a modal dialog is shown and the element is not inside it. A
// generated box follows its element.
func (p *Page) Inert(id NodeID) bool {
	t := p.tree
	if !t.valid(id) {
		return false
	}
	for d := 0; t.nodes[id].pseudo != PseudoNone && t.nodes[id].owner != NoNode && t.valid(t.nodes[id].owner) && d < 4; d++ {
		id = t.nodes[id].owner
	}
	modal := p.topModal()
	inside := modal == NoNode
	for n, d := id, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		if n == modal {
			inside = true
		}
		if t.nodes[n].kind == NodeElement {
			if _, ok := t.Attr(n, "inert"); ok {
				return true
			}
		}
	}
	return !inside
}
