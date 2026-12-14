package onerender

// ScrollingElement returns the element that scrolls the viewport when script
// sets scrollTop on it, as document.scrollingElement does (CSSOM View
// section 6): in standards mode the root element; in quirks mode the body
// element, unless the body is itself a scroll container, when there is none
// and the result is NoNode. A body is a scroll container when it has a box
// and, in at least one axis, neither it nor the root element has overflow
// visible (clip on the root counts as hidden here, and clip on the body does
// not count as scrolling). A document without a root element has none.
func (p *Page) ScrollingElement() NodeID {
	p.Layout()
	t := p.tree
	if t == nil || !t.valid(t.root) {
		return NoNode
	}
	if !p.quirks {
		return t.root
	}
	body := NoNode
	for c := t.nodes[t.root].first; c != NoNode; c = t.nodes[c].next {
		if t.nodes[c].kind == NodeElement && t.nodes[c].tag == "body" && t.nodes[c].pseudo == PseudoNone && !t.nodes[c].synth {
			body = c
			break
		}
	}
	if body == NoNode {
		return NoNode
	}
	rs, bs := t.nodes[t.root].style, t.nodes[body].style
	if rs != nil && bs != nil && p.boxFragment(body) != nil {
		scrollable := func(root, own Overflow) bool {
			return root != OverflowVisible && own != OverflowVisible && own != OverflowClip
		}
		if scrollable(rs.OverflowX, bs.OverflowX) || scrollable(rs.OverflowY, bs.OverflowY) {
			return NoNode
		}
	}
	return body
}
