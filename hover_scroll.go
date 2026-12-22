package onerender

// hoverScrolled notes that a scroll moved content under the pointer. The next
// frame hit-tests again where the pointer is; a page the pointer is not in
// does nothing.
func (p *Page) hoverScrolled() {
	if p.forms != nil && p.forms.in != nil && p.forms.in.ptrKnown {
		p.forms.in.scrolled = true
	}
}

// refreshFrameHover carries a pointer that has not moved into the nested
// document now under it, or out of the one it was in, after the content of
// this page moved.
func (p *Page) refreshFrameHover() {
	st := p.in()
	if st.pframe == NoNode && !p.hasFrameElements() {
		return
	}
	child, el, cx, cy := p.frameUnder(st.ptrX, st.ptrY)
	if st.pframe != NoNode && (child == nil || el != st.pframe) {
		if fd := p.frames[st.pframe]; fd != nil && fd.page != nil {
			old := fd.page
			p.routeToChild(old, func() { old.pointer(PointerInput{Action: PointerLeave}) })
		}
		st.pframe = NoNode
	}
	if child != nil {
		st.pframe = el
		c := child.in()
		c.ptrX, c.ptrY, c.ptrKnown, c.hoverStale = cx, cy, true, true
	}
}
