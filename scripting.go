package onerender

// SetScripting changes [Options].Scripting on a loaded page and in its nested
// documents: noscript elements, canvas fallback content and the scripting
// media feature follow at the next layout. It reports whether the setting
// changed.
func (p *Page) SetScripting(on bool) bool {
	if p.opts.Scripting == on {
		return false
	}
	p.opts.Scripting, p.scriptingSet = on, true
	for _, fd := range p.frameList() {
		if fd.page.SetScripting(on) {
			p.tree.dirty = true
		}
	}
	if p.doc == nil || p.styles == nil {
		return true
	}
	clear(p.classes)
	p.styles = p.styles.WithContext(p.styleContext(), p.styleOpts...)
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
