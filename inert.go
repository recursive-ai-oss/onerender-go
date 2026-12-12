package onerender

// Inertness (HTML Standard section 6.6.1): an element with the inert
// attribute and everything below it, and everything outside the topmost modal
// dialog while one is shown, takes no pointer hits, no focus and no text
// selection. What was added to the top layer after that dialog (a popover
// shown inside it or after it, a dialog opened from it) lies above it and is
// not blocked; the backdrop of the modal dialog stands in for the rest.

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
	modalAt := -1
	if !inside {
		modalAt = p.topIndex(modal)
	}
	for n, d := id, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		if !inside && (n == modal || p.topIndex(n) > modalAt) {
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
