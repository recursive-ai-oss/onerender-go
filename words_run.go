package onerender

import "strings"

// A word can run over the edges of inline elements ("te<b>xt</b>"), so words
// in the document are found in the text of the whole inline run around a text
// node, not in the node alone.

// textRun is the text of adjacent text nodes that read as one, and where each
// node's text starts in it, in UTF-16 units.
type textRun struct {
	text   string
	nodes  []NodeID
	starts []int
	length int
}

// textRunAround returns the run that holds a text node. It ends at a block,
// a <br>, a replaced element or control, and at the edge of an editing host or
// of unselectable text.
func (p *Page) textRunAround(node NodeID) textRun {
	t := p.tree
	top := t.nodes[node].parent
	for d := 0; top != NoNode && d < 1<<16 && p.inlineWrapper(top); d, top = d+1, t.nodes[top].parent {
	}
	var run textRun
	var text strings.Builder
	found := false
	host, selectable := p.EditingHost(node), p.userSelectOf(t.nodes[node].parent) != UserSelectNone
	// cut ends the run so far; it reports whether that run is the one wanted.
	cut := func() bool {
		if !found {
			run.nodes, run.starts, run.length = run.nodes[:0], run.starts[:0], 0
			text.Reset()
		}
		return found
	}
	if top != NoNode {
		for n := t.nodes[top].first; n != NoNode && n != top; {
			nd := &t.nodes[n]
			descend := false
			switch {
			case nd.removed || nd.synth || nd.pseudo != PseudoNone:
			case nd.kind == NodeText:
				if p.EditingHost(n) != host || (p.userSelectOf(nd.parent) != UserSelectNone) != selectable {
					if cut() {
						n = top
						continue
					}
					break
				}
				found = found || n == node
				run.nodes, run.starts = append(run.nodes, n), append(run.starts, run.length)
				s := t.Text(n)
				text.WriteString(s)
				run.length += utf16Len(s)
			case nd.kind != NodeElement || nd.style != nil && nd.style.Display == DisplayNone:
			case p.inlineWrapper(n):
				descend = true
			default:
				if cut() {
					n = top
					continue
				}
			}
			if descend && nd.first != NoNode {
				n = nd.first
				continue
			}
			for n != top && t.nodes[n].next == NoNode {
				n = t.nodes[n].parent
			}
			if n != top {
				n = t.nodes[n].next
			}
		}
	}
	if !found {
		s := t.Text(node)
		return textRun{s, []NodeID{node}, []int{0}, utf16Len(s)}
	}
	run.text = text.String()
	return run
}

// inlineWrapper reports whether an element is a plain inline box, whose text
// reads as part of the text around it.
func (p *Page) inlineWrapper(n NodeID) bool {
	nd := &p.tree.nodes[n]
	if nd.kind != NodeElement || nd.style == nil || nd.tag == "br" || p.control(n) != nil || p.isReplacedNode(n) {
		return false
	}
	return nd.style.Display == DisplayInline || nd.style.Display == DisplayContents
}

// offset returns where a position of one of the run's nodes lies in the run.
func (r textRun) offset(at TextPosition) int {
	for i, n := range r.nodes {
		if n == at.Node {
			return r.starts[i] + at.Offset
		}
	}
	return at.Offset
}

// point returns the position at off. Between two nodes, the end of a range
// stays in the earlier one and a start goes to the later one.
func (r textRun) point(off int, end bool) TextPosition {
	i := 0
	for i+1 < len(r.nodes) && (r.starts[i+1] < off || !end && r.starts[i+1] == off) {
		i++
	}
	return TextPosition{r.nodes[i], off - r.starts[i]}
}

// span returns the positions of the range [a, b) of the run.
func (r textRun) span(a, b int) (TextPosition, TextPosition) {
	if a == b {
		at := r.point(a, true)
		return at, at
	}
	return r.point(a, false), r.point(b, true)
}

// wordStop returns the stop by word before or after a position of the run, and
// whether there is one inside it.
func (r textRun) wordStop(at TextPosition, fwd bool) (TextPosition, bool) {
	off := r.offset(at)
	to := wordLeft(r.text, off)
	if fwd {
		to = wordRight(r.text, off)
	}
	return r.point(to, fwd), to != off
}
