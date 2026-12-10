package onerender

// Clipboard commands and composition state of an editing host.

// hostCut copies the selection of a host to the clipboard and deletes it.
func (p *Page) hostCut(host NodeID) bool {
	ra, rb := p.hostRange(host)
	if ra == rb {
		return false
	}
	s := p.SelectedText()
	if !p.dispatchTrusted(host, "cut", true, true, nil) {
		return false
	}
	p.in().clip.WriteText(s)
	return p.runEdit(host, editOp{inputType: "deleteByCut", dataNull: true, ra: ra, rb: rb, run: func(c *ec, a, b dpt) (dpt, dpt) {
		pt := c.deleteRange(a, b)
		return pt, pt
	}})
}

// hostPaste replaces the selection of a host with the clipboard's text.
func (p *Page) hostPaste(host NodeID) bool {
	if !p.dispatchTrusted(host, "paste", true, true, nil) {
		return false
	}
	return p.hostInsert(host, p.in().clip.ReadText(), "insertFromPaste", "")
}

// hostComposition describes the composition open in a host.
func (p *Page) hostComposition() *Composition {
	if p.edit == nil || p.edit.comp == nil || p.edit.comp.node < 0 {
		return nil
	}
	cm := p.edit.comp
	n := p.doc.NodeAt(cm.node)
	id := p.NodeOf(n)
	if !n.Valid() || id == NoNode {
		return nil
	}
	d := n.Data()
	lo, hi := byteOffset(d, cm.start), byteOffset(d, cm.start+cm.length)
	caret := cm.length
	if p.sel != nil && p.sel.focus.Node == id {
		caret = min(max(p.sel.focus.Offset-cm.start, 0), cm.length)
	}
	return &Composition{Start: cm.start, End: cm.start + cm.length, Text: d[min(lo, len(d)):min(hi, len(d))], Caret: caret, Node: id}
}
