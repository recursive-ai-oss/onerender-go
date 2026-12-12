package onerender

import "maps"

// Environment returns a copy of the host's environment values, the ones set
// with [Options.Environment] or [Page.SetEnvironment] (not the user agent
// defaults they lie over). It is nil when none were set.
func (p *Page) Environment() map[string]string { return maps.Clone(p.opts.Environment) }

// SetEnvironment replaces the values env() reads (see [Options.Environment]),
// as a host does when a notch rotates away or an on-screen keyboard opens.
// Only the elements whose style read a variable whose value changed are
// styled again, with what inherits from them (a custom property that holds
// env() reaches the elements that use it through var()); the document,
// listeners, focus, hover, form state, scroll positions and node identities
// stay. A page that writes no env(), or equal values, changes nothing and
// lays out and paints nothing again. Nested documents take the values too.
// The result equals a page made with the same values in [Options.Environment].
//
// It reports whether some element's style changed, so the page needs a new
// layout and paint. The values are kept either way. Media queries and
// container queries never read them, as in browsers, and neither do
// @keyframes values.
func (p *Page) SetEnvironment(values map[string]string) bool {
	if maps.Equal(values, p.opts.Environment) {
		return false
	}
	p.opts.Environment = maps.Clone(values)
	// What controls and generated content read from the options changed with them.
	p.tree.shapeGen++
	frameChanged := false
	for _, fd := range p.frameList() {
		if fd.page.SetEnvironment(values) {
			frameChanged = true
		}
	}
	if frameChanged {
		// The embedder paints its frames' items, so it paints again.
		p.tree.dirty = true
	}
	if p.doc == nil || p.styles == nil {
		return frameChanged
	}
	ns, changed := p.styles.WithEnvironment(p.opts.Environment)
	if ns == nil {
		return frameChanged
	}
	p.styles = ns
	if len(changed) == 0 && !p.pseudoRules {
		return frameChanged
	}
	p.finals = nil
	if p.pseudoRules {
		// A pseudo-element's style is not cached, so the owner's style does not
		// say whether it read env(): every element is asked again, and one
		// whose result is the same changes nothing.
		extra := make(map[int]bool, len(p.domNode))
		for idx := 1; idx < len(p.domNode); idx++ {
			extra[idx] = true
		}
		before := p.tree.dirty
		p.restyleChanged(false, extra)
		return frameChanged || len(changed) > 0 || (p.tree.dirty && !before)
	}
	extra := make(map[int]bool, len(changed))
	for _, n := range changed {
		extra[n.Index()] = true
	}
	p.restyleChangedIn(false, extra, true)
	return true
}
