package onerender

// SetScripting changes [Options].Scripting on a loaded page and in its nested
// documents: noscript elements and canvas fallback content follow at the next
// layout. It reports whether the setting changed.
//
// The scripting media feature does not follow; it is decided by how the
// document was parsed (see [Options].Scripting).
func (p *Page) SetScripting(on bool) bool {
	if p.opts.Scripting == on {
		return false
	}
	p.opts.Scripting = on
	for _, fd := range p.frameList() {
		if fd.page.SetScripting(on) {
			p.tree.dirty = true
		}
	}
	if p.doc == nil || p.styles == nil {
		return true
	}
	clear(p.classes)
	p.restyleAll()
	// A canvas turns into its fallback content and back without its style
	// changing, so each one is told apart from the old setting.
	for i := range p.tree.nodes {
		if id := NodeID(i); p.isCanvas(id) {
			p.opts.Scripting = !on
			p.changeCanvas(id, func() { p.opts.Scripting = on })
		}
	}
	return true
}
