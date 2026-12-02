package onerender

// Pseudo names a generated pseudo-element of an element.
type Pseudo uint8

// The pseudo-elements that generate boxes.
const (
	// PseudoNone is an ordinary node.
	PseudoNone Pseudo = iota
	// PseudoBefore is ::before, the first child of its element after the
	// marker.
	PseudoBefore
	// PseudoAfter is ::after, the last child of its element.
	PseudoAfter
	// PseudoMarker is ::marker of a list item, the first child.
	PseudoMarker
)

var pseudoTags = [...]string{"", "::before", "::after", "::marker"}

// SetPseudo gives an element a generated pseudo-element with the given
// style, or removes it when style is nil. The pseudo-element's boxes come
// from the style's Content (for ::before and ::after, the value none or
// normal makes no box) and, for ::marker, from the list item's counter.
// Node ids of pseudo-elements are stable while they stay.
func (t *Tree) SetPseudo(owner NodeID, which Pseudo, style *Style) {
	if !t.valid(owner) || t.nodes[owner].kind != NodeElement || which == PseudoNone || int(which) >= len(pseudoTags) {
		return
	}
	if t.nodes[owner].pseudo != PseudoNone {
		return // pseudo-elements have none of their own
	}
	slot := t.pseudoSlot(owner, which)
	cur := *slot
	if style == nil {
		if cur != NoNode {
			*slot = NoNode
			t.Remove(cur)
			t.Free(cur)
		}
		return
	}
	if cur != NoNode && t.valid(cur) {
		t.SetStyle(cur, style)
		return
	}
	id := t.alloc(node{kind: NodeElement, tag: pseudoTags[which], style: style, pseudo: which, owner: owner})
	// alloc may have grown the node slice, so the slot is looked up again.
	*t.pseudoSlot(owner, which) = id
	switch which {
	case PseudoMarker:
		t.InsertBefore(owner, id, t.nodes[owner].first)
	case PseudoBefore:
		ref := t.nodes[owner].first
		if m := t.nodes[owner].pm; m != NoNode && ref == m {
			ref = t.nodes[m].next
		}
		t.InsertBefore(owner, id, ref)
	default:
		t.InsertBefore(owner, id, NoNode)
	}
}

func (t *Tree) pseudoSlot(owner NodeID, which Pseudo) *NodeID {
	n := &t.nodes[owner]
	switch which {
	case PseudoBefore:
		return &n.pb
	case PseudoAfter:
		return &n.pa
	}
	return &n.pm
}

// PseudoNode returns the pseudo-element node of an element, or NoNode.
func (t *Tree) PseudoNode(owner NodeID, which Pseudo) NodeID {
	if !t.valid(owner) || which == PseudoNone || int(which) >= len(pseudoTags) {
		return NoNode
	}
	return *t.pseudoSlot(owner, which)
}

// PseudoOf reports whether a node is a generated pseudo-element, or a node
// generated inside one, and returns the element it belongs to.
func (t *Tree) PseudoOf(id NodeID) (owner NodeID, which Pseudo) {
	for n := id; t.valid(n); n = t.nodes[n].parent {
		if t.nodes[n].pseudo != PseudoNone {
			return t.nodes[n].owner, t.nodes[n].pseudo
		}
		if t.nodes[n].parent == NoNode {
			break
		}
	}
	return NoNode, PseudoNone
}

// childrenWithPseudos lists the children a DOM-backed element should have:
// its marker and ::before, then kids, then ::after.
func (t *Tree) wantWithPseudos(owner NodeID, kids []NodeID) []NodeID {
	n := &t.nodes[owner]
	out := make([]NodeID, 0, len(kids)+3)
	if n.pm != NoNode && t.valid(n.pm) {
		out = append(out, n.pm)
	}
	if n.pb != NoNode && t.valid(n.pb) {
		out = append(out, n.pb)
	}
	out = append(out, kids...)
	if n.pa != NoNode && t.valid(n.pa) {
		out = append(out, n.pa)
	}
	return out
}
