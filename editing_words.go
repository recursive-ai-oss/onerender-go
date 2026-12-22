package onerender

// pastWrapSpace moves an End that stopped before the space a line wrapped at
// to the position after it, which browsers show at the start of the next line.
func (p *Page) pastWrapSpace(to TextPosition, cur Rect) TextPosition {
	t := p.tree
	if !t.valid(to.Node) || t.Kind(to.Node) != NodeText {
		return to
	}
	d := t.Text(to.Node)
	rs := utf16Runes(d)
	i := runeIndexAt(rs, to.Offset)
	if i >= len(rs) || rs[i].r != ' ' {
		return to
	}
	nx := TextPosition{to.Node, rs.offsetOf(i + 1)}
	if r, ok := p.caretRect(nx); ok && r.Y > cur.Y+cur.H/2 {
		return nx
	}
	return to
}
