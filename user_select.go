package onerender

// UsedUserSelect returns the used value of user-select for an element, or
// for a text node through its parent (CSS UI 4 section 6.2). It is never
// [UserSelectAuto]: a host that implements selection and copy reads it per
// element.
//
// A written value other than auto is used as written. For auto: generated
// content (::before, ::after) is none; an editing host and an enabled,
// writable text control are contain; otherwise the parent's used value when
// that is all or none, else text. A node the page does not show gives none.
func (p *Page) UsedUserSelect(id NodeID) UserSelect {
	t := p.tree
	if !t.valid(id) || t.nodes[id].removed || p.Inert(id) {
		return UserSelectNone
	}
	if t.nodes[id].kind == NodeText {
		if par := t.nodes[id].parent; par != NoNode && t.valid(par) {
			return p.UsedUserSelect(par)
		}
		return UserSelectNone
	}
	for n, d := id, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		nd := &t.nodes[n]
		v := UserSelectAuto
		if nd.style != nil {
			v = nd.style.UserSelect
		}
		switch {
		case n == id && v != UserSelectAuto:
			return v
		case n == id && nd.pseudo != PseudoNone:
			return UserSelectNone
		case n == id && p.userSelectEditable(n):
			return UserSelectContain
		case n == id:
			// auto: the parent decides when it is all or none
		case v == UserSelectAll || v == UserSelectNone:
			return v
		case v != UserSelectAuto || p.userSelectEditable(n):
			return UserSelectText
		case nd.pseudo != PseudoNone:
			return UserSelectNone
		}
	}
	return UserSelectText
}

// userSelectEditable reports whether auto makes an element contain: an
// editing host, or a text control that is neither disabled nor read-only.
func (p *Page) userSelectEditable(n NodeID) bool {
	if c := p.control(n); c != nil && c.isTextEditable() {
		return p.editable(c, n)
	}
	return p.EditingHost(n) == n
}

// selectionLimit returns the element a selection that starts at node cannot
// leave: the nearest ancestor whose used user-select is contain, or NoNode.
func (p *Page) selectionLimit(node NodeID) NodeID {
	t := p.tree
	for n, d := node, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		if nd := &t.nodes[n]; nd.kind == NodeElement && nd.style != nil && nd.style.UserSelect == UserSelectContain {
			return n
		}
	}
	return NoNode
}

// selectionAll returns the outermost element above node whose written
// user-select is all: a selection that reaches into it takes all of it.
func (p *Page) selectionAll(node NodeID) NodeID {
	t := p.tree
	found := NoNode
	for n, d := node, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		if nd := &t.nodes[n]; nd.kind == NodeElement && nd.style != nil {
			switch nd.style.UserSelect {
			case UserSelectAll:
				found = n
			case UserSelectNone, UserSelectText, UserSelectContain:
				return found
			}
		}
	}
	return found
}

// confineSelection moves a position a drag reached so that the selection
// honours user-select: it stays inside a contain element that holds the
// anchor, and a position inside an all element becomes that element's edge
// on the side the drag came from (CSS UI 4 section 6.2).
func (p *Page) confineSelection(anchor, pos TextPosition) TextPosition {
	items, order := p.selectableItems()
	bounds := func(el NodeID) (first, last TextPosition, ok bool) {
		fi, li := -1, -1
		for i, it := range items {
			if it.br || !p.within(it.id, el) {
				continue
			}
			if fi < 0 {
				fi = i
			}
			li = i
		}
		if fi < 0 {
			return
		}
		return TextPosition{items[fi].id, 0}, TextPosition{items[li].id, utf16Len(p.tree.Text(items[li].id))}, true
	}
	if lim := p.selectionLimit(anchor.Node); lim != NoNode && !p.within(pos.Node, lim) {
		if first, last, ok := bounds(lim); ok {
			if order[pos.Node] < order[anchor.Node] {
				return first
			}
			return last
		}
	}
	if all := p.selectionAll(pos.Node); all != NoNode && !p.within(anchor.Node, all) {
		if first, last, ok := bounds(all); ok {
			if order[pos.Node] < order[anchor.Node] {
				return first
			}
			return last
		}
	}
	return pos
}
