package onerender

// AnimatedValue returns the value an animation or transition gives a property
// of an element at the page time, written as [Page.ResolvedValue] writes it,
// and true; or "" and false when no effect is changing the property. An
// element takes the value of an animation on an ancestor for an inherited
// property it does not set itself. An effect that has ended without filling
// forwards, and one that was cancelled, no longer count. The name is a
// longhand or shorthand property name, ASCII case-insensitive; an unknown
// name has no animated value.
func (p *Page) AnimatedValue(id NodeID, name string) (string, bool) {
	p.Layout()
	if p.anim == nil || p.tree == nil || p.tree.Kind(id) != NodeElement {
		return "", false
	}
	if !(len(name) > 2 && name[:2] == "--") {
		name = asciiLower(name)
	}
	v, ok := p.animOverride(id, name)
	if !ok && inheritedAnimProps[name] && p.styles != nil {
		if n := p.DOMNode(id); n.Valid() {
			if cs := p.styles.ComputedStyle(n); cs != nil {
				v, ok = p.inheritedAnimValue(id, n, cs, name)
			}
		}
	}
	if !ok {
		return "", false
	}
	return p.cssomValue(id, "", name, v), true
}
