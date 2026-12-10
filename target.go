package onerender

// Fragment navigation (HTML Standard section 7.4.2.3.3): the fragment of the
// document's address picks the target element, which :target and
// :target-within match and the page scrolls to.

// NavigateToFragment makes the fragment of the address the page's target, as
// following a link to "#fragment" does: the element whose id equals it (else
// an a element whose name does) matches :target, and its ancestors match
// :target-within. The page scrolls to the element, and reports whether one
// was found. An empty fragment clears the target; the fragment is taken as
// written, without percent-decoding.
func (p *Page) NavigateToFragment(fragment string) bool {
	if fragment == "" && (p.layer == nil || p.layer.targetFrag == "") {
		return false
	}
	p.lay().targetFrag = fragment
	p.restyleInteraction()
	if fragment == "" {
		return false
	}
	p.Layout()
	t := p.tree
	found := NoNode
	for i := 1; i < len(t.nodes) && found == NoNode; i++ {
		n := NodeID(i)
		if t.nodes[n].removed || t.nodes[n].kind != NodeElement || t.nodes[n].synth || t.nodes[n].pseudo != PseudoNone {
			continue
		}
		if v, ok := t.Attr(n, "id"); ok && v == fragment {
			found = n
		}
	}
	for i := 1; i < len(t.nodes) && found == NoNode; i++ {
		n := NodeID(i)
		if !t.nodes[n].removed && t.nodes[n].tag == "a" {
			if v, ok := t.Attr(n, "name"); ok && v == fragment {
				found = n
			}
		}
	}
	if found == NoNode {
		return false
	}
	p.scrollToFragment(found)
	p.SetNavigationStart(found)
	return true
}

// markFormInteracted marks every control of a form as one the user has
// interacted with, as an attempt to submit the form does.
func (p *Page) markFormInteracted(form NodeID) {
	for i := 1; i < len(p.tree.nodes); i++ {
		n := NodeID(i)
		if p.tree.nodes[n].removed {
			continue
		}
		if c := p.control(n); c != nil && p.formOwner(n) == form {
			c.userInter = true
		}
	}
	p.restyleInteraction()
}
