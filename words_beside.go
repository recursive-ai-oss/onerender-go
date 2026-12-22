package onerender

import "math"

// Double click beside or outside the text, as browsers answer it (observed;
// no specification covers it): above all the text picks the first word and
// below it the last; right of a line picks the last word of a soft-wrapped or
// final line, the line break of a line that a newline or <br> ends, and the
// break between two blocks when more text follows.

// outsideAllText moves a point above or below all the selectable text to the
// start of its first line or the end of its last one.
func (p *Page) outsideAllText(x, y float64) (float64, float64) {
	items, _ := p.selectableItems()
	top, bottom := math.Inf(1), math.Inf(-1)
	var topMid, bottomMid float64
	for _, it := range items {
		if it.br {
			continue
		}
		for _, fr := range p.fragIndex()[it.id] {
			if fr.f.Box != nil && fr.f.Box.Style.WritingMode.Vertical() {
				return x, y
			}
			r := p.shifted(fr)
			if r.Y < top {
				top, topMid = r.Y, r.Y+r.H/2
			}
			if r.Y+r.H >= bottom {
				bottom, bottomMid = r.Y+r.H, r.Y+r.H/2
			}
		}
	}
	const far = 1e9
	switch {
	case top > bottom:
	case y < top:
		return -far, topMid
	case y >= bottom:
		return far, bottomMid
	}
	return x, y
}

// atLineEnd reports whether a caret at off, put there by a point nearest to
// the text fragment f, is after the last character of a line.
func (p *Page) atLineEnd(f *Fragment, off int) bool {
	m := p.sourceMap(f)
	if len(m) == 0 || !endsLine(f) {
		return false
	}
	return off >= int(m[min(f.psOff+len(f.Text), len(m)-1)])
}

// endsLine reports whether no content follows a text fragment on its line. A
// <br> that ends the line is not content.
func endsLine(f *Fragment) bool {
	for g := f; g.parent != nil; g = g.parent {
		k := g.parent.Children
		i := len(k) - 1
		for i >= 0 && k[i] != g && k[i].Box != nil && k[i].Box.Kind == BoxBreak {
			i--
		}
		if i < 0 || k[i] != g {
			return false
		}
		if g.parent.Kind == FragLine {
			return true
		}
	}
	return false
}

// lineEndWord returns what a double click at the end of a line selects, with
// the caret at pos in the fragment f.
func (p *Page) lineEndWord(pos TextPosition, f *Fragment) (TextPosition, TextPosition) {
	run := p.textRunAround(pos.Node)
	data, off := run.text, run.offset(pos)
	collapse := f.Box.Style.Collapse
	preserved := collapse == WhiteSpaceCollapsePreserve || collapse == WhiteSpaceCollapseBreakSpaces
	rest, _ := unitToByte(data, off)
	// A preserved newline ends the line: it is what gets selected.
	if preserved || collapse == WhiteSpaceCollapsePreserveBreaks {
		for i := rest; i < len(data); i++ {
			if data[i] == '\n' {
				at := off + utf16Len(data[rest:i])
				return run.span(at, at+1)
			}
			if !isCollapsibleSpace(data[i]) {
				break
			}
		}
	}
	more := false // the run goes on, on a later line
	for i := rest; i < len(data) && !more; i++ {
		more = !isCollapsibleSpace(data[i])
	}
	if !more {
		node := run.nodes[len(run.nodes)-1]
		next, br := p.contentAfter(node)
		block := p.blockOf(node)
		switch cell := p.enclosingCell(node); {
		case br:
			at := p.beforeNode(next)
			return at, TextPosition{at.Node, at.Offset + 1}
		case cell != NoNode && next == NoNode:
			// Right of a table with nothing after it, the last word is
			// picked and the selection runs on past the table.
			if table := p.enclosingTable(cell); table != NoNode {
				from, _ := run.span(lastWordBefore(data, off, !preserved))
				at := p.beforeNode(table)
				return from, TextPosition{at.Node, at.Offset + 1}
			}
			return pos, pos
		case cell != NoNode && !p.within(next, cell):
			// Right of a table row there is nothing to select.
			return pos, pos
		case next != NoNode && p.blockOf(next) != block:
			// The break between the blocks: up to before the text that
			// follows, or into the button that does.
			switch {
			case p.tree.Kind(next) == NodeText:
				return run.point(run.length, true), p.beforeNode(next)
			case p.tree.nodes[next].tag == "button":
				return run.point(run.length, true), TextPosition{next, 0}
			}
			return pos, pos
		}
	}
	return run.span(lastWordBefore(data, off, !preserved || more))
}

// lastWordBefore returns the segment of s that ends a line at off. With
// wrapped it passes over the white space a wrap consumed.
func lastWordBefore(s string, off int, wrapped bool) (int, int) {
	if wrapped {
		b, _ := unitToByte(s, off)
		for ; off > 0 && b > 0 && isCollapsibleSpace(s[b-1]); b-- {
			off--
		}
	}
	if off == 0 {
		return 0, 0
	}
	return wordAt(s, off-1)
}

// fragmentNear returns the fragment of a text node nearest a point, or nil.
func (p *Page) fragmentNear(node NodeID, x, y float64) *Fragment {
	frags := p.fragIndex()
	if int(node) >= len(frags) {
		return nil
	}
	var best *Fragment
	bdy, bdx := math.Inf(1), math.Inf(1)
	for _, fr := range frags[node] {
		if _, dy, dx := p.fragDistance(fr, x, y); dy < bdy || dy == bdy && dx < bdx {
			best, bdy, bdx = fr.f, dy, dx
		}
	}
	return best
}

func isCollapsibleSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

// contentAfter finds what shows next after a text node: a text node, a
// control or replaced element, or NoNode. br is true when it is a line break
// with more content of its own block after it; a break that ends a block is
// passed over. Hidden, empty and unselectable content is passed over too.
func (p *Page) contentAfter(node NodeID) (next NodeID, br bool) {
	t := p.tree
	frags := p.fragIndex()
	pending := NoNode // a <br> with nothing seen after it yet
	for n, steps := p.preAfter(node), 0; n != NoNode && steps < 1<<20; steps++ {
		nd := &t.nodes[n]
		shown := int(n) < len(frags) && len(frags[n]) > 0
		switch {
		case nd.removed || nd.synth || nd.kind == NodeElement && nd.style != nil && nd.style.Display == DisplayNone:
			n = p.preAfter(n)
			continue
		case nd.kind == NodeElement && nd.tag == "br":
			if pending == NoNode {
				pending = n
			}
		case nd.kind == NodeText && shown && nd.pseudo == PseudoNone && p.userSelectOf(nd.parent) != UserSelectNone,
			nd.kind == NodeElement && shown && (p.control(n) != nil || p.isReplacedNode(n)):
			if pending != NoNode && p.blockOf(n) == p.blockOf(pending) {
				return pending, true
			}
			return n, false
		case nd.kind == NodeElement && p.control(n) != nil:
			n = p.preAfter(n)
			continue
		}
		n = p.preNext(n)
	}
	return NoNode, false
}

// beforeNode is the position in n's parent just before n.
func (p *Page) beforeNode(n NodeID) TextPosition {
	return TextPosition{p.tree.nodes[n].parent, p.indexInParent(n)}
}

// enclosingTable returns the table a cell is in, or NoNode.
func (p *Page) enclosingTable(n NodeID) NodeID {
	t := p.tree
	for d := 0; n != NoNode && t.valid(n) && d < 1<<16; d, n = d+1, t.nodes[n].parent {
		if st := t.nodes[n].style; t.nodes[n].kind == NodeElement && st != nil && (st.Display == DisplayTable || st.Display == DisplayInlineTable) {
			return n
		}
	}
	return NoNode
}

// enclosingCell returns the table cell a node is in, or NoNode.
func (p *Page) enclosingCell(n NodeID) NodeID {
	t := p.tree
	for d := 0; n != NoNode && t.valid(n) && d < 1<<16; d, n = d+1, t.nodes[n].parent {
		if st := t.nodes[n].style; t.nodes[n].kind == NodeElement && st != nil && st.Display == DisplayTableCell {
			return n
		}
	}
	return NoNode
}
