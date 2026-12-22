package onerender

import (
	"math"
	"strings"
)

// Document text selection (HTML Standard section 6.7 and the Selection API;
// CSS UI 4 section 6.2 for user-select). A selection runs from an anchor to a
// focus, each a position in a text node. Text controls keep their own
// selection ([Page.SetSelectionRange]); the two never exist together: the
// selection moves into a control when one takes a press or the focus, and
// leaves the document's text.

// TextPosition is a point in the document's text: a text node and a UTF-16
// offset into its data.
type TextPosition struct {
	Node   NodeID
	Offset int
}

// docSelection is the page's selection of document text.
type docSelection struct {
	anchor, focus TextPosition
	// dragging is true from a primary press on text until the button comes up.
	dragging bool
	// free marks a selection made with [Page.SelectBetween] and its
	// relatives: its boundary points may name any node of the document,
	// as a DOM Range's do, not only text that shows.
	free bool
}

// selItem is one stop of the document-order list a selection is read from: a
// selectable text node, or a line break.
type selItem struct {
	id NodeID
	br bool
}

// userSelectOf returns the used user-select of a node: its own value, or its
// parent's while it is auto (CSS UI 4 section 6.2).
func (p *Page) userSelectOf(id NodeID) UserSelect {
	t := p.tree
	for n, depth := id, 0; n != NoNode && t.valid(n) && depth < 4096; n, depth = t.nodes[n].parent, depth+1 {
		if st := t.nodes[n].style; st != nil && st.UserSelect != UserSelectAuto {
			return st.UserSelect
		}
	}
	return UserSelectAuto
}

// selectableItems lists, in document order, the text nodes that show text and
// may be selected, and the line breaks between them. The subtrees of hidden
// elements, form controls and the page's own parts are skipped, and so are
// text nodes under user-select: none.
func (p *Page) selectableItems() ([]selItem, map[NodeID]int) {
	t := p.tree
	var items []selItem
	order := map[NodeID]int{}
	root := t.root
	if !t.valid(root) {
		return nil, order
	}
	frags := p.fragIndex()
	n := root
	for n != NoNode {
		descend := true
		nd := &t.nodes[n]
		switch {
		case nd.removed || nd.synth:
			descend = false
		case nd.kind == NodeText:
			if int(n) < len(frags) && len(frags[n]) > 0 && nd.pseudo == PseudoNone && p.userSelectOf(nd.parent) != UserSelectNone {
				order[n] = len(items)
				items = append(items, selItem{id: n})
			}
			descend = false
		case nd.kind == NodeElement:
			if nd.style != nil && nd.style.Display == DisplayNone || p.control(n) != nil {
				descend = false
			} else if nd.tag == "br" && nd.pseudo == PseudoNone {
				order[n] = len(items)
				items = append(items, selItem{id: n, br: true})
			}
		}
		if descend && nd.first != NoNode {
			n = nd.first
			continue
		}
		for n != NoNode && n != root && t.nodes[n].next == NoNode {
			n = t.nodes[n].parent
		}
		if n == NoNode || n == root {
			break
		}
		n = t.nodes[n].next
	}
	return items, order
}

// selectionBounds returns the selection's start and end in document order and their
// item indexes; ok is false when a boundary is no longer a selectable node.
// A boundary that is not in selectable text (an element point of an editing
// host, or text the layout shows nothing of there) moves to the nearest text
// or line break inside the selection; a selection that covers no item has
// start equal to end and an empty item range.
func (p *Page) selectionBounds(order map[NodeID]int) (start, end TextPosition, si, ei int, ok bool) {
	s := p.sel
	if s == nil {
		return
	}
	t := p.tree
	a, f := s.anchor, s.focus
	for _, pt := range [2]TextPosition{a, f} {
		if !t.valid(pt.Node) || t.nodes[pt.Node].removed {
			return
		}
		_, in := order[pt.Node]
		// An element point, as a double click beside a line leaves, stands
		// between nodes: it is read as the selectable text on its side.
		if !in && !s.free && t.nodes[pt.Node].kind == NodeText && p.EditingHost(pt.Node) == NoNode {
			return
		}
	}
	if p.cmpPoints(a, f) > 0 {
		a, f = f, a
	}
	start, okS := p.snapPoint(a, order, false)
	end, okE := p.snapPoint(f, order, true)
	if !okS || !okE {
		start, end = a, a
		return start, end, 0, -1, true
	}
	si, ei = order[start.Node], order[end.Node]
	if si > ei || si == ei && start.Offset >= end.Offset {
		end = start
		ei = si - 1
	}
	return start, end, si, ei, true
}

// snapPoint maps a selection point to a position in the selectable items: the
// point itself in selectable text, else the start of the first item after it
// (end false) or the end of the last item before it (end true). A line break
// counts as one unit long.
func (p *Page) snapPoint(pt TextPosition, order map[NodeID]int, end bool) (TextPosition, bool) {
	t := p.tree
	if _, in := order[pt.Node]; in && t.nodes[pt.Node].kind == NodeText {
		pt.Offset = min(max(pt.Offset, 0), utf16Len(t.Text(pt.Node)))
		return pt, true
	}
	par, idx := pt.Node, pt.Offset
	if t.nodes[pt.Node].kind == NodeText || t.nodes[pt.Node].tag == "br" {
		par, idx = t.nodes[pt.Node].parent, p.indexInParent(pt.Node)
		if end || pt.Offset > 0 {
			idx++
		}
	}
	if par == NoNode {
		return pt, false
	}
	idx = min(max(idx, 0), p.childCount(par))
	if !end {
		n := p.childAt(par, idx)
		if n == NoNode {
			n = p.preAfter(par)
		}
		for steps := 0; n != NoNode && steps < 1<<20; steps++ {
			if _, in := order[n]; in {
				return TextPosition{n, 0}, true
			}
			n = p.preNext(n)
		}
		return pt, false
	}
	// An end just inside a block takes the break before the block with it: it
	// stands before the block's first text.
	if idx == 0 && pt.Node == par {
		for n, steps := p.preNext(par), 0; n != NoNode && steps < 1<<20 && p.within(n, par); n, steps = p.preNext(n), steps+1 {
			if _, in := order[n]; in {
				if p.blockOf(n) == par {
					return TextPosition{n, 0}, true
				}
				break
			}
		}
	}
	n := par
	if idx > 0 {
		n = p.deepLast(p.childAt(par, idx-1))
	}
	for steps := 0; n != NoNode && steps < 1<<20; steps++ {
		if _, in := order[n]; in {
			if t.nodes[n].kind == NodeText {
				return TextPosition{n, utf16Len(t.Text(n))}, true
			}
			return TextPosition{n, 1}, true
		}
		n = p.prePrev(n)
	}
	return pt, false
}

// preNext is the node after n in document order.
func (p *Page) preNext(n NodeID) NodeID {
	if f := p.tree.nodes[n].first; f != NoNode {
		return f
	}
	return p.preAfter(n)
}

// preAfter is the first node after the subtree of n.
func (p *Page) preAfter(n NodeID) NodeID {
	t := p.tree
	for d := 0; n != NoNode && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		if nx := t.nodes[n].next; nx != NoNode {
			return nx
		}
	}
	return NoNode
}

// deepLast is the last node of the subtree of n in document order.
func (p *Page) deepLast(n NodeID) NodeID {
	t := p.tree
	for d := 0; n != NoNode && t.nodes[n].last != NoNode && d < 1<<16; d++ {
		n = t.nodes[n].last
	}
	return n
}

// prePrev is the node before n in document order.
func (p *Page) prePrev(n NodeID) NodeID {
	if pv := p.tree.nodes[n].prev; pv != NoNode {
		return p.deepLast(pv)
	}
	return p.tree.nodes[n].parent
}

// Selection returns the anchor and focus of the document's text selection. ok
// is false when the document has none, or when the selected text is gone. A
// collapsed selection (a click that placed a caret in text, anchor equal to
// focus) still reports ok.
func (p *Page) Selection() (anchor, focus TextPosition, ok bool) {
	if p.sel == nil {
		return TextPosition{}, TextPosition{}, false
	}
	p.Layout()
	_, order := p.selectableItems()
	if _, _, _, _, good := p.selectionBounds(order); !good {
		p.sel = nil
		return TextPosition{}, TextPosition{}, false
	}
	return p.sel.anchor, p.sel.focus, true
}

// SetSelection selects the text from anchor to focus, as Selection.setBaseAndExtent
// does. A position names a text node that shows text; offsets are UTF-16
// units into its data and are clamped. It returns false, and leaves the
// selection as it was, when either node is not selectable text (hidden, in a
// form control, or under user-select: none). A change fires selectionchange
// at the document. Any selection in a text control is cleared.
func (p *Page) SetSelection(anchor, focus TextPosition) bool {
	p.Layout()
	_, order := p.selectableItems()
	for _, tp := range []TextPosition{anchor, focus} {
		if _, ok := order[tp.Node]; ok && p.tree.Kind(tp.Node) == NodeText {
			continue
		}
		// a point of an editing host may also name an element and a child index
		if p.tree.valid(tp.Node) && p.EditingHost(tp.Node) != NoNode {
			continue
		}
		return false
	}
	p.setDocSelection(anchor, focus, false)
	return true
}

// setDocSelection stores a selection, collapsing a control's own, and fires
// selectionchange when it changed.
func (p *Page) setDocSelection(a, f TextPosition, dragging bool) {
	prev := p.sel
	changed := prev == nil || prev.anchor != a || prev.focus != f
	p.sel = &docSelection{anchor: a, focus: f, dragging: dragging}
	if changed {
		p.dispatchTrusted(NodeDocument, "selectionchange", false, false, nil)
	}
}

// ClearSelection removes the document's text selection.
func (p *Page) ClearSelection() {
	if p.sel == nil {
		return
	}
	p.sel = nil
	p.dispatchTrusted(NodeDocument, "selectionchange", false, false, nil)
}

// selectAllText selects all the text of the document.
func (p *Page) selectAllText() {
	p.Layout()
	items, _ := p.selectableItems()
	var first, last NodeID = NoNode, NoNode
	for _, it := range items {
		if !it.br {
			if first == NoNode {
				first = it.id
			}
			last = it.id
		}
	}
	if first == NoNode {
		p.ClearSelection()
		return
	}
	p.setDocSelection(TextPosition{first, 0}, TextPosition{last, utf16Len(p.tree.Text(last))}, false)
}

// SelectNodeContents selects all the text inside an element, as
// Range.selectNodeContents followed by addRange does. It returns false when
// the element holds no selectable text.
func (p *Page) SelectNodeContents(id NodeID) bool {
	p.Layout()
	items, _ := p.selectableItems()
	var first, last NodeID = NoNode, NoNode
	for _, it := range items {
		if it.br || !p.within(it.id, id) {
			continue
		}
		if first == NoNode {
			first = it.id
		}
		last = it.id
	}
	if first == NoNode {
		return false
	}
	p.setDocSelection(TextPosition{first, 0}, TextPosition{last, utf16Len(p.tree.Text(last))}, false)
	return true
}

// within reports whether node is anc or a descendant of it.
func (p *Page) within(node, anc NodeID) bool {
	t := p.tree
	for n, d := node, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		if n == anc {
			return true
		}
	}
	return false
}

// SelectedText returns the text of the selection as a browser copies it:
// collapsed white space, a space where a line wrapped, a line break where
// a block ends or <br> stands, a blank line between paragraphs and a tab
// between table cells. Text hidden by visibility is left out. It is empty
// when nothing is selected.
func (p *Page) SelectedText() string {
	if p.sel == nil {
		return ""
	}
	p.Layout()
	items, order := p.selectableItems()
	start, end, si, ei, ok := p.selectionBounds(order)
	if !ok || start == end {
		return ""
	}
	var out strings.Builder
	var prev *selSeg
	memo := map[segKey][]int32{}
	for i := si; i <= ei; i++ {
		it := items[i]
		if it.br {
			if prev != nil {
				// a line break that starts a new block is still after the break between the blocks
				if cur := (&selSeg{node: it.id, block: p.blockOf(it.id)}); cur.block != prev.block {
					p.writeSeparator(&out, prev, cur, 0)
				}
			}
			// A selection of nothing but the break is that line break.
			if prev != nil || out.Len() > 0 || start.Node == it.id && end.Node == it.id {
				out.WriteByte('\n')
			}
			prev = nil
			continue
		}
		lo, hi := 0, math.MaxInt32
		if it.id == start.Node {
			lo = start.Offset
		}
		if it.id == end.Node {
			hi = end.Offset
		}
		for _, fr := range p.fragIndex()[it.id] {
			f := fr.f
			if f.Box == nil || f.Box.Style == nil || f.Box.Style.Visible != VisibilityVisible {
				continue
			}
			b0, b1, d0, d1 := p.fragSegment(f, lo, hi, memo)
			if b0 >= b1 {
				continue
			}
			cur := &selSeg{node: it.id, frag: f, dEnd: d1, block: p.blockOf(it.id)}
			if prev != nil {
				p.writeSeparator(&out, prev, cur, d0)
			}
			out.WriteString(f.Text[b0:b1])
			prev = cur
		}
	}
	// From the end of one block to the start of the next there is no text,
	// only the break between them.
	if out.Len() == 0 && si < ei && p.blockOf(start.Node) != p.blockOf(end.Node) {
		return "\n"
	}
	return out.String()
}

// selSeg is the last piece of text written while reading a selection.
type selSeg struct {
	node  NodeID
	frag  *Fragment
	dEnd  int // data offset where the piece ends
	block NodeID
}

type segKey struct {
	box   *Box
	flags uint8
}

// fragSegment finds the part of a text fragment whose characters lie in the
// UTF-16 data range [lo, hi) of its text node: the byte range in f.Text and
// the data offsets of its two ends.
func (p *Page) fragSegment(f *Fragment, lo, hi int, memo map[segKey][]int32) (b0, b1, d0, d1 int) {
	if f.Box == nil || f.Box.Style == nil {
		return 0, 0, 0, 0
	}
	m := p.sourceMap(f)
	b0, b1 = -1, -1
	for j, r := range f.Text {
		i := f.psOff + j
		if i >= len(m) {
			break
		}
		off := int(m[i])
		if off >= lo && off < hi {
			if b0 < 0 {
				b0, d0 = j, off
			}
			b1 = j + len(string(r))
			if i2 := f.psOff + b1; i2 < len(m) {
				d1 = int(m[i2])
			} else {
				d1 = off + 1
			}
		}
	}
	if b0 < 0 {
		return 0, 0, 0, 0
	}
	return b0, b1, d0, d1
}

// blockOf returns the nearest ancestor of a node that makes a block-level
// box: text in different blocks is separated by line breaks.
func (p *Page) blockOf(id NodeID) NodeID {
	t := p.tree
	for n, d := t.nodes[id].parent, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		st := t.nodes[n].style
		if st != nil && st.Display != DisplayContents && !st.Display.IsInlineLevel() {
			return n
		}
	}
	return NoNode
}

// writeSeparator writes what a copy puts between two pieces of text: a tab
// between table cells, line breaks between blocks, and at a wrapped line the
// white space the wrap consumed.
func (p *Page) writeSeparator(out *strings.Builder, prev, cur *selSeg, d0 int) {
	t := p.tree
	if prev.block != cur.block {
		want := 1
		pb, cb := &t.nodes[prev.block], &t.nodes[cur.block]
		if prev.block != NoNode && cur.block != NoNode {
			if pb.style != nil && cb.style != nil && pb.style.Display == DisplayTableCell && cb.style.Display == DisplayTableCell && pb.parent == cb.parent {
				out.WriteByte('\t')
				return
			}
			if pb.tag == "p" || cb.tag == "p" {
				want = 2
			}
		}
		s := out.String()
		have := 0
		for i := len(s) - 1; i >= 0 && s[i] == '\n' && have < want; i-- {
			have++
		}
		for ; have < want; have++ {
			out.WriteByte('\n')
		}
		return
	}
	if lineOfFragment(prev.frag) == lineOfFragment(cur.frag) {
		return
	}
	// The pieces are on different lines of one block: white space between
	// them in the source was consumed by the wrap, or is a preserved break.
	pd, cd := t.Text(prev.node), t.Text(cur.node)
	var gap strings.Builder
	if prev.node == cur.node {
		if d0 > prev.dEnd {
			bs, be := byteOffset(pd, prev.dEnd), byteOffset(pd, d0)
			gap.WriteString(pd[bs:be])
		}
	} else {
		bs := byteOffset(pd, prev.dEnd)
		for i := bs; i < len(pd) && isSelSpace(pd[i]); i++ {
			gap.WriteByte(pd[i])
		}
		be := byteOffset(cd, d0)
		i := be
		for i > 0 && isSelSpace(cd[i-1]) {
			i--
		}
		gap.WriteString(cd[i:be])
	}
	g := gap.String()
	if g == "" {
		return
	}
	if strings.ContainsRune(g, '\n') && (preservesBreaks(prev.frag) || preservesBreaks(cur.frag)) {
		out.WriteByte('\n')
		return
	}
	out.WriteByte(' ')
}

func isSelSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' }

func preservesBreaks(f *Fragment) bool {
	if f == nil || f.Box == nil || f.Box.Style == nil {
		return false
	}
	switch f.Box.Style.Collapse {
	case WhiteSpaceCollapsePreserve, WhiteSpaceCollapsePreserveBreaks, WhiteSpaceCollapseBreakSpaces:
		return true
	}
	return false
}

func lineOfFragment(f *Fragment) *Fragment {
	l, _ := lineAbove(f)
	return l
}

// SelectionRects returns the rectangles the selection covers, in viewport
// px at the current scroll offsets: one per run of selected glyphs on a
// line. They are what the page paints as the selection highlight.
func (p *Page) SelectionRects() []Rect {
	v := p.selView()
	if v == nil {
		return nil
	}
	var out []Rect
	for i := v.si; i <= v.ei; i++ {
		it := v.items[i]
		if it.br {
			continue
		}
		for _, fr := range p.fragIndex()[it.id] {
			r := p.shifted(fr)
			for _, sp := range v.spans(p, fr.f, it.id) {
				out = append(out, Rect{r.X + sp[0], r.Y, sp[1] - sp[0], r.H})
			}
		}
	}
	return out
}

// selView is a selection resolved against the current layout, for painting.
type selView struct {
	items      []selItem
	order      map[NodeID]int
	start, end TextPosition
	si, ei     int
	memo       map[segKey][]int32
}

// selView resolves the selection; nil when there is none or it is collapsed.
func (p *Page) selView() *selView {
	if p.sel == nil || !p.laidOut || p.sel.anchor == p.sel.focus {
		return nil
	}
	items, order := p.selectableItems()
	start, end, si, ei, ok := p.selectionBounds(order)
	if !ok || start == end || si > ei {
		return nil
	}
	return &selView{items: items, order: order, start: start, end: end, si: si, ei: ei, memo: map[segKey][]int32{}}
}

// spans returns the horizontal extents, from the fragment's left edge, of the
// glyphs of a text fragment that the selection covers.
func (v *selView) spans(p *Page, f *Fragment, node NodeID) [][2]float64 {
	idx, ok := v.order[node]
	if !ok || idx < v.si || idx > v.ei {
		return nil
	}
	lo, hi := 0, math.MaxInt32
	if node == v.start.Node {
		lo = v.start.Offset
	}
	if node == v.end.Node {
		hi = v.end.Offset
	}
	return p.fragSpans(f, lo, hi, v.memo)
}

// continuesPast reports whether the selection goes on after the end of a text
// fragment: into a later text node, or later in the same node (a node that
// wraps over several lines).
func (v *selView) continuesPast(p *Page, f *Fragment, node NodeID) bool {
	idx, ok := v.order[node]
	if !ok {
		return false
	}
	if idx < v.ei {
		return true
	}
	if node != v.end.Node {
		return false
	}
	m := p.sourceMap(f)
	if len(m) == 0 {
		return false
	}
	return v.end.Offset > int(m[min(f.psOff+len(f.Text), len(m)-1)])
}

// fragSpans returns the horizontal extents, from the fragment's left edge, of
// the glyphs of a text fragment whose text lies in the UTF-16 range [lo, hi)
// of its node.
func (p *Page) fragSpans(f *Fragment, lo, hi int, memo map[segKey][]int32) [][2]float64 {
	b0, b1, _, _ := p.fragSegment(f, lo, hi, memo)
	if b0 >= b1 {
		return nil
	}
	var out [][2]float64
	x := 0.0
	for _, r := range f.Runs {
		for i, adv := range r.Advances {
			c0 := int(r.Clusters[i])
			if c0 >= b0 && c0 < b1 {
				if n := len(out); n > 0 && math.Abs(out[n-1][1]-x) < 1e-6 {
					out[n-1][1] = x + adv
				} else {
					out = append(out, [2]float64{x, x + adv})
				}
			}
			x += adv
		}
	}
	return out
}
