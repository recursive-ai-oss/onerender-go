package onerender

// TextControlOffset returns the UTF-16 offset into the value of a text input
// or textarea that the point (x, y), in viewport px, falls on: the character
// boundary nearest the point, 0 before the text and the value's length after
// it (observed in browsers for a press beside the text). ok is false when id
// is not a text control. A host uses it to place a caret for its own drop or
// context menu; the page's presses use the same rule.
func (p *Page) TextControlOffset(id NodeID, x, y float64) (offset int, ok bool) {
	p.refreshControls()
	c := p.control(id)
	if c == nil || !c.isTextEditable() {
		return 0, false
	}
	return p.offsetAtPoint(id, c, x, y), true
}

// SetNavigationStart sets the sequential focus navigation starting point (HTML
// Standard section 6.6.3): while nothing has focus, Tab continues from this
// node instead of from the start of the document. A press sets it to the node
// pressed; a host that scrolls to a fragment calls this with the target so
// that Tab continues from there. NoNode clears it, and so does any focus
// change or Tab. It matters only while nothing is focused.
func (p *Page) SetNavigationStart(id NodeID) {
	in := p.in()
	if id == NoNode || !p.tree.valid(id) {
		in.hasNav = false
		return
	}
	in.navStart, in.hasNav = id, true
}
