package onerender

import "recursiveai.org/go/onehtml"

// The width and height attributes of the source element a picture chose size
// its img in place of the img's own (HTML Standard sections 4.8.3 and 15.4.3,
// the dimension attribute source).

// dimensionSource returns the source element whose width and height attributes
// size an img, or NoNode when the img's own attributes do: the chosen source
// has neither, or no source is chosen.
func (p *Page) dimensionSource(id NodeID) NodeID {
	s := p.pictureSource(id)
	if s != NoNode && (p.hasAttr(s, "width") || p.hasAttr(s, "height")) {
		return s
	}
	return NoNode
}

// hintedSize is the length a dimension attribute stands for, auto when it is
// missing or not a number.
func (p *Page) hintedSize(id NodeID, name string) Length {
	v, _ := p.tree.Attr(id, name)
	px, isPct, ok := hintDimension(v)
	switch {
	case !ok:
		return Length{}
	case isPct:
		return PercentLength(px)
	}
	return PxLength(px)
}

// sizedBySource returns the style of an img given the style the cascade
// computed: where that holds what the img's own attribute says, or nothing,
// the attribute of the dimension source takes its place. It remembers the
// computed style, so the change can be taken back.
func (p *Page) sizedBySource(id NodeID, base *Style) *Style {
	n := &p.tree.nodes[id]
	if n.tag != "img" || base == nil {
		return base
	}
	src := p.dimensionSource(id)
	if src == NoNode {
		if n.cd().picStyle != nil {
			n.cdw().picStyle, n.cdw().picBase = nil, nil
		}
		return base
	}
	// An author's declaration wins over the attributes, auto included. A tree
	// with no document has none to ask, and there a size equal to the img's
	// own attribute cannot be told from it.
	var node onehtml.Node
	if p.doc != nil && p.styles != nil && n.domIndex >= 0 {
		node = p.doc.NodeAt(int(n.domIndex))
	}
	take := func(l *Length, name, logical string) {
		if node.Valid() && authorSets(p.styles, node, func(prop string) bool { return prop == name || prop == logical }) {
			return
		}
		if own := p.hintedSize(id, name); l.Kind == own.Kind && l.Px == own.Px && l.Pct == own.Pct {
			*l = p.hintedSize(src, name)
		}
	}
	c := *base
	take(&c.Width, "width", "inline-size")
	take(&c.Height, "height", "block-size")
	st := base
	if !styleEq(&c, base) {
		st = &c
	}
	n.cdw().picStyle, n.cdw().picBase = st, base
	return st
}

// syncPictureSize brings an img's size up to date with the source its picture
// now chooses, after an edit or a change of what media queries read.
func (p *Page) syncPictureSize(id NodeID) {
	t := p.tree
	n := &t.nodes[id]
	sig := ""
	if src := p.dimensionSource(id); src != NoNode {
		w, _ := t.Attr(src, "width")
		h, _ := t.Attr(src, "height")
		sig = w + "\x00" + h
	}
	if sig == "" && n.cd().picStyle == nil && n.cd().picSig == "" {
		return
	}
	base := n.style
	// SetStyle keeps the old value when an equal one comes, so equality, not
	// identity, says that the style is the one made here.
	if made := n.cd().picStyle; made != nil && (made == n.style || styleEqual(made, n.style)) {
		base = n.cd().picBase
	}
	if st := p.sizedBySource(id, base); st != n.style && !styleEq(st, n.style) {
		t.SetStyle(id, st)
	}
	// The attributes give the box its aspect ratio too.
	if sig != n.cd().picSig {
		n.cdw().picSig = sig
		t.mark(id, dirtyAttrs)
	}
}
