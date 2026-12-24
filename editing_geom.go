package onerender

import (
	"math"
	"sort"

	"recursiveai.org/go/onehtml"
)

// Editing hosts and caret geometry (HTML Standard section 6.8, contenteditable;
// CSSOM View for the caret rectangle). Positions are selection points: in a
// text node an offset in UTF-16 units of its data, in an element an index into
// its children, as the boundary points of a DOM Range are (DOM Standard
// section 5.3).

// editMode is what a contenteditable attribute asks for.
type editMode uint8

const (
	editNone  editMode = iota // no valid attribute
	editOn                    // "", "true"
	editPlain                 // "plaintext-only"
	editOff                   // "false"
)

// ceMode reads the value of a contenteditable attribute; ok is false for a
// value that is not one of the keywords (it then behaves as inherit).
func ceMode(v string) (editMode, bool) {
	switch asciiLower(v) {
	case "", "true":
		return editOn, true
	case "plaintext-only":
		return editPlain, true
	case "false":
		return editOff, true
	}
	return editNone, false
}

// ownEditMode returns the mode the element's own attribute asks for.
func (p *Page) ownEditMode(id NodeID) editMode {
	t := p.tree
	if !t.valid(id) || t.nodes[id].kind != NodeElement || t.nodes[id].pseudo != PseudoNone {
		return editNone
	}
	if p.design && id == t.root {
		return editOn
	}
	if v, ok := t.Attr(id, "contenteditable"); ok {
		if m, ok := ceMode(v); ok {
			return m
		}
	}
	return editNone
}

// editModeOf returns the editing mode in effect for a node: the one the
// nearest ancestor-or-self with a valid contenteditable attribute asks for.
func (p *Page) editModeOf(id NodeID) editMode {
	t := p.tree
	for n, d := id, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		if m := p.ownEditMode(n); m != editNone {
			return m
		}
	}
	return editNone
}

// EditingHost returns the editing host of a node: the element whose
// contenteditable attribute makes the node's content editable, the topmost one
// when editable elements nest. It returns NoNode for a node that is not
// editable: outside any contenteditable element, inside a contenteditable
// false island, or inside a form control.
func (p *Page) EditingHost(id NodeID) NodeID {
	t := p.tree
	if !t.valid(id) {
		return NoNode
	}
	if p.design && !t.nodes[id].removed && !t.nodes[id].synth && p.control(id) == nil {
		// Under designMode the whole document is one host, a
		// contenteditable=false island included (observed in browsers).
		return t.root
	}
	if m := p.editModeOf(id); m != editOn && m != editPlain {
		return NoNode
	}
	host := NoNode
	for n, d := id, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		if t.nodes[n].synth || p.control(n) != nil && n != id {
			return NoNode
		}
		switch p.ownEditMode(n) {
		case editOn, editPlain:
			host = n
		case editOff:
			return host
		}
	}
	return host
}

// Editable reports whether a node's content is editable: it lies in an
// editing host and not in a contenteditable false island.
func (p *Page) Editable(id NodeID) bool { return p.EditingHost(id) != NoNode }

// hostPlain reports whether the host takes plain text only.
func (p *Page) hostPlain(host NodeID) bool { return p.ownEditMode(host) == editPlain }

// focusedHost returns the editing host that holds the focus, or NoNode.
func (p *Page) focusedHost() NodeID {
	if p.forms == nil || p.forms.in == nil || p.focusedFrame() != nil {
		return NoNode
	}
	f := p.forms.in.focus
	if f == NoNode || p.control(f) != nil {
		return NoNode
	}
	return p.EditingHost(f)
}

// isIsland reports whether an element is a contenteditable false island in an
// editable parent: the caret moves around it, never into it.
func (p *Page) isIsland(id NodeID) bool {
	t := p.tree
	if p.ownEditMode(id) != editOff {
		return false
	}
	par := t.nodes[id].parent
	return par != NoNode && p.EditingHost(par) != NoNode
}

// leafKind classifies the leaves caret stops are made from.
type leafKind uint8

const (
	leafNone  leafKind = iota
	leafText           // a text node that shows text
	leafBreak          // a <br>
	leafEmpty          // a block with no children
	leafAtom           // an island, a control, an image: the caret goes around it
)

func isVoidTag(tag string) bool {
	switch tag {
	case "br", "img", "hr", "input", "wbr", "embed", "source", "track", "area", "col", "base", "link", "meta", "param":
		return true
	}
	return false
}

// leafOf says what kind of leaf a node is, and whether the walk must not go
// below it.
func (p *Page) leafOf(n NodeID, frags [][]fragRect) leafKind {
	t := p.tree
	nd := &t.nodes[n]
	if nd.removed || nd.synth || nd.pseudo != PseudoNone {
		return leafNone
	}
	switch nd.kind {
	case NodeText:
		if int(n) < len(frags) && len(frags[n]) > 0 {
			return leafText
		}
	case NodeElement:
		switch {
		case nd.tag == "br":
			return leafBreak
		case p.control(n) != nil, p.isIsland(n), isVoidTag(nd.tag), nd.tag == "svg", nd.tag == "canvas", nd.tag == "video", nd.tag == "audio", nd.tag == "iframe", nd.tag == "object":
			return leafAtom
		case nd.first == NoNode && nd.style != nil && !nd.style.Display.IsInlineLevel():
			return leafEmpty
		}
	}
	return leafNone
}

// hostLeaves lists, in document order, the leaves of an editing host that
// carry caret stops.
func (p *Page) hostLeaves(host NodeID) []NodeID {
	p.Layout()
	t := p.tree
	frags := p.fragIndex()
	var out []NodeID
	stack := []NodeID{host}
	for len(stack) > 0 && len(out) < 1<<20 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		nd := &t.nodes[n]
		if n != host {
			if k := p.leafOf(n, frags); k != leafNone {
				out = append(out, n)
				continue
			}
		}
		if nd.kind != NodeElement || nd.removed || nd.synth || nd.style != nil && nd.style.Display == DisplayNone {
			continue
		}
		start := len(stack)
		for c := nd.first; c != NoNode; c = t.nodes[c].next {
			stack = append(stack, c)
		}
		for i, j := start, len(stack)-1; i < j; i, j = i+1, j-1 {
			stack[i], stack[j] = stack[j], stack[i]
		}
		if n == host && nd.first == NoNode {
			out = append(out, n) // an empty host is its own leaf
		}
	}
	return out
}

// indexInParent returns the child index of a node.
func (p *Page) indexInParent(n NodeID) int {
	t := p.tree
	par := t.nodes[n].parent
	if par == NoNode {
		return 0
	}
	i := 0
	for c := t.nodes[par].first; c != NoNode && c != n; c = t.nodes[c].next {
		if !t.nodes[c].synth && t.nodes[c].pseudo == PseudoNone {
			i++
		}
	}
	return i
}

// childAt returns the child at index i of an element, NoNode past the last.
func (p *Page) childAt(e NodeID, i int) NodeID {
	t := p.tree
	for c := t.nodes[e].first; c != NoNode; c = t.nodes[c].next {
		if t.nodes[c].synth || t.nodes[c].pseudo != PseudoNone {
			continue
		}
		if i == 0 {
			return c
		}
		i--
	}
	return NoNode
}

// childCount returns the number of children of an element that belong to the
// document.
func (p *Page) childCount(e NodeID) int {
	n := 0
	for c := p.tree.nodes[e].first; c != NoNode; c = p.tree.nodes[c].next {
		if !p.tree.nodes[c].synth && p.tree.nodes[c].pseudo == PseudoNone {
			n++
		}
	}
	return n
}

// ancestorsOf returns a node and its ancestors, nearest first.
func (p *Page) ancestorsOf(n NodeID) []NodeID {
	var out []NodeID
	for ; n != NoNode && p.tree.valid(n) && len(out) < 1<<16; n = p.tree.nodes[n].parent {
		out = append(out, n)
	}
	return out
}

// cmpPoints orders two selection points in document order (DOM Standard
// section 5.3, position of a boundary point): -1, 0 or 1.
func (p *Page) cmpPoints(a, b TextPosition) int {
	if a.Node == b.Node {
		switch {
		case a.Offset < b.Offset:
			return -1
		case a.Offset > b.Offset:
			return 1
		}
		return 0
	}
	aa, bb := p.ancestorsOf(a.Node), p.ancestorsOf(b.Node)
	// strip the common tail: the last common entries are shared ancestors
	i, j := len(aa)-1, len(bb)-1
	for i >= 0 && j >= 0 && aa[i] == bb[j] {
		i--
		j--
	}
	switch {
	case i < 0 || j < 0:
		// one node holds the other
		if i < 0 { // a.Node is an ancestor of b.Node
			c := bb[j] // child of a.Node on the way to b
			if p.indexInParent(c) < a.Offset {
				return 1
			}
			return -1
		}
		c := aa[i]
		if p.indexInParent(c) < b.Offset {
			return -1
		}
		return 1
	}
	if p.indexInParent(aa[i]) < p.indexInParent(bb[j]) {
		return -1
	}
	return 1
}

// leafFirstPoint and leafLastPoint are the first and last stop positions of
// a leaf.
func (p *Page) leafStops(leaf NodeID) []TextPosition {
	t := p.tree
	nd := &t.nodes[leaf]
	switch {
	case nd.kind == NodeText:
		return p.textStops(leaf)
	case nd.tag == "br":
		return []TextPosition{{nd.parent, p.indexInParent(leaf)}}
	}
	switch p.leafOf(leaf, p.fragIndex()) {
	case leafEmpty:
		return []TextPosition{{leaf, 0}}
	case leafAtom:
		i := p.indexInParent(leaf)
		return []TextPosition{{nd.parent, i}, {nd.parent, i + 1}}
	}
	return nil
}

// textStops lists the offsets of a text node a caret can stand at: grapheme
// boundaries of the characters that show, which skips white space the layout
// collapsed.
func (p *Page) textStops(n NodeID) []TextPosition {
	data := p.tree.Text(n)
	gb := graphemeBounds(data)
	ok := map[int]bool{}
	for _, fr := range p.fragIndex()[n] {
		f := fr.f
		if f.Box == nil || f.Box.Style == nil {
			continue
		}
		m := p.sourceMap(f)
		if len(m) == 0 {
			continue
		}
		for j := range f.Text {
			if i := f.psOff + j; i < len(m) {
				ok[int(m[i])] = true
			}
		}
		if i := f.psOff + len(f.Text); i < len(m) {
			ok[int(m[i])] = true
		} else {
			ok[int(m[len(m)-1])] = true
		}
	}
	var out []TextPosition
	end := utf16Len(data)
	for _, g := range gb {
		if ok[g] || g == 0 && len(ok) == 0 {
			out = append(out, TextPosition{n, g})
		}
	}
	if len(out) == 0 || out[len(out)-1].Offset != end && ok[end] {
		out = append(out, TextPosition{n, end})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Offset < out[j].Offset })
	return out
}

// caretRect returns the caret rectangle of a selection point in viewport px:
// one px wide and a line high.
func (p *Page) caretRect(pt TextPosition) (Rect, bool) {
	p.Layout()
	t := p.tree
	if !t.valid(pt.Node) {
		return Rect{}, false
	}
	if t.nodes[pt.Node].kind == NodeText {
		return p.textCaretRect(pt.Node, pt.Offset)
	}
	e := pt.Node
	if next := p.childAt(e, pt.Offset); next != NoNode {
		if r, ok := p.leafEdgeRect(next, false); ok {
			return r, true
		}
	}
	if pt.Offset > 0 {
		if prev := p.childAt(e, pt.Offset-1); prev != NoNode {
			if r, ok := p.leafEdgeRect(prev, true); ok {
				return r, true
			}
		}
	}
	r, ok := p.emptyCaretRect(e)
	if ok && p.tree.nodes[e].first != NoNode {
		// Beside content that carries no caret stops (an empty inline box)
		// the caret is as tall as the line's font, centred in the line.
		if st := p.tree.nodes[e].style; st != nil {
			line, m, _ := p.lineBox(st)
			h := math.Round(m.ascent) + math.Round(m.descent)
			if h < line {
				r.Y, r.H = r.Y+math.Round((line-h)/2), h
			}
		}
	}
	return r, ok
}

// leafEdgeRect is the caret rectangle at the start (end false) or the end of
// the content of a node.
func (p *Page) leafEdgeRect(n NodeID, end bool) (Rect, bool) {
	t := p.tree
	nd := &t.nodes[n]
	switch nd.kind {
	case NodeText:
		if p.leafOf(n, p.fragIndex()) != leafText {
			return Rect{}, false
		}
		stops := p.textStops(n)
		if len(stops) == 0 {
			return Rect{}, false
		}
		s := stops[0]
		if end {
			s = stops[len(stops)-1]
		}
		return p.textCaretRect(n, s.Offset)
	case NodeElement:
		switch k := p.leafOf(n, p.fragIndex()); k {
		case leafBreak:
			r, ok := p.BoundingClientRect(n)
			if !ok {
				return Rect{}, false
			}
			if end {
				// after a break is the start of the next line
				if par := nd.parent; par != NoNode {
					if pr, ok := p.emptyCaretRect(par); ok {
						return Rect{pr.X, r.Y + r.H, 1, r.H}, true
					}
				}
				return Rect{r.X, r.Y + r.H, 1, r.H}, true
			}
			return Rect{r.X, r.Y, 1, r.H}, true
		case leafAtom:
			r, ok := p.BoundingClientRect(n)
			if !ok {
				return Rect{}, false
			}
			x := r.X
			if end {
				x = r.X + r.W
			}
			return Rect{x, r.Y, 1, r.H}, true
		case leafEmpty:
			return p.emptyCaretRect(n)
		}
		// an inline element or a block: the edge leaf inside it
		c := nd.first
		if end {
			c = nd.last
		}
		for c != NoNode {
			if r, ok := p.leafEdgeRect(c, end); ok {
				return r, true
			}
			if end {
				c = t.nodes[c].prev
			} else {
				c = t.nodes[c].next
			}
		}
	}
	return Rect{}, false
}

// emptyCaretRect is the caret rectangle in an element with no content: the
// top start corner of its content box, a line high.
func (p *Page) emptyCaretRect(e NodeID) (Rect, bool) {
	r, ok := p.BoundingClientRect(e)
	if !ok {
		return Rect{}, false
	}
	st := p.tree.nodes[e].style
	if st == nil {
		return Rect{}, false
	}
	line, _, _ := p.lineBox(st)
	pl, pt := 0.0, 0.0
	if f := p.boxFragment(e); f != nil {
		pl, pt = f.padL, f.padT
	}
	return Rect{r.X + pl, r.Y + pt, 1, line}, true
}

// textCaretRect is the caret rectangle at a UTF-16 offset of a text node. At
// a soft wrap the caret belongs to the start of the next line.
func (p *Page) textCaretRect(n NodeID, off int) (Rect, bool) {
	frs := p.fragIndex()
	if int(n) >= len(frs) {
		return Rect{}, false
	}
	fr, pickK, ok := p.caretPick(frs[n], off)
	if !ok {
		return Rect{}, false
	}
	f := fr.f
	r := p.shifted(fr)
	if x, ok := bidiCaretX(f, pickK); ok {
		return Rect{r.X + x, r.Y, 1, r.H}, true
	}
	w := p.measureString(f.Box.Style, trimNL(f.Text[:min(pickK, len(f.Text))]))
	return Rect{r.X + w, r.Y, 1, r.H}, true
}

// caretPick chooses the fragment of a text node, among its fragments list,
// that holds the caret at UTF-16 offset off, and the byte offset of the caret
// in the fragment's text.
func (p *Page) caretPick(list []fragRect, off int) (fragRect, int, bool) {
	pick, pickEnd := -1, -1
	var pickK int
	for i, fr := range list {
		f := fr.f
		if f.Box == nil || f.Box.Style == nil {
			continue
		}
		m := p.sourceMap(f)
		if len(m) == 0 {
			continue
		}
		lo := int(m[min(f.psOff, len(m)-1)])
		hi := int(m[min(f.psOff+len(f.Text), len(m)-1)])
		k := 0
		for k < len(f.Text) && int(m[min(f.psOff+k, len(m)-1)]) < off {
			k++
		}
		switch {
		case off >= lo && off < hi:
			pick, pickK = i, k
		case off == hi || off > hi && i == len(list)-1 && pickEnd < 0:
			if pickEnd < 0 || off == hi {
				pickEnd = i
				if pick < 0 {
					pickK = len(f.Text)
				}
			}
		}
		if pick >= 0 {
			break
		}
	}
	if pick > 0 && pickK == 0 {
		// Where a run of one direction meets a run of the other on a line, the
		// caret stays at the end of the run before it in the text (observed in
		// browsers), not at the start of the one it is about to enter.
		prev, cur := list[pick-1], list[pick]
		if pf := prev.f; pf.Box != nil && pf.Box.Style != nil && fragHasRTL(pf) != fragHasRTL(cur.f) && sameLine(p.shifted(prev), p.shifted(cur)) {
			if m := p.sourceMap(pf); len(m) > 0 && int(m[min(pf.psOff+len(pf.Text), len(m)-1)]) == off {
				pick, pickK, pickEnd = pick-1, len(pf.Text), pick-1
			}
		}
	}
	if pick < 0 {
		pick = pickEnd
		if pick < 0 && len(list) > 0 {
			pick, pickK = 0, 0
		}
	}
	if pick < 0 {
		return fragRect{}, 0, false
	}
	if pick == pickEnd && pickK > len(list[pick].f.Text) {
		pickK = len(list[pick].f.Text)
	}
	return list[pick], pickK, true
}

// bidiCaretX is the distance from a fragment's left edge of the caret at byte
// offset k of its text, for a fragment with a right-to-left run: the caret
// stands where the clusters around it are drawn, not where the text before it
// would end. Where the offset joins two runs it takes the end of the run that
// comes first in the text (observed in browsers). ok is false for a fragment
// that is all left-to-right, whose caret is the width of the text before it.
func bidiCaretX(f *Fragment, k int) (float64, bool) {
	if !fragHasRTL(f) {
		return 0, false
	}
	found, x, atEnd := false, 0.0, false
	for _, b := range textBounds(f) {
		if b.off != k || found && (atEnd || !b.end) {
			continue
		}
		found, x, atEnd = true, b.x, b.end
	}
	return x, found
}

func trimNL(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

// sameCaret reports whether two caret rectangles stand at one place.
func sameCaret(a, b Rect) bool {
	return math.Abs(a.X-b.X) < 0.5 && math.Abs(a.Y-b.Y) < 0.5
}

// leafIndexAt returns the index in leaves of the first leaf that starts at or
// after a point, and whether a text point sits in a leaf.
func (p *Page) leafIndexAt(leaves []NodeID, pt TextPosition) int {
	t := p.tree
	if t.valid(pt.Node) && t.nodes[pt.Node].kind == NodeText {
		for i, l := range leaves {
			if l == pt.Node {
				return i
			}
		}
	}
	for i, l := range leaves {
		stops := p.leafStops(l)
		if len(stops) > 0 && p.cmpPoints(stops[0], pt) >= 0 {
			return i
		}
	}
	return len(leaves)
}

// stepStop finds the next caret stop from pt in one direction whose caret
// stands somewhere else than pt's.
func (p *Page) stepStop(host NodeID, pt TextPosition, fwd bool) (TextPosition, bool) {
	leaves := p.hostLeaves(host)
	cur, _ := p.caretRect(pt)
	li := p.leafIndexAt(leaves, pt)
	step := 1
	i := li
	if !fwd {
		step = -1
		if li >= len(leaves) || !(p.tree.nodes[pt.Node].kind == NodeText && leaves[li] == pt.Node) {
			i = li - 1
		}
	}
	for ; i >= 0 && i < len(leaves); i += step {
		stops := p.leafStops(leaves[i])
		for k := range stops {
			s := stops[k]
			if !fwd {
				s = stops[len(stops)-1-k]
			}
			c := p.cmpPoints(s, pt)
			if fwd && c <= 0 || !fwd && c >= 0 {
				continue
			}
			if r, ok := p.caretRect(s); ok && sameCaret(r, cur) {
				continue
			}
			return s, true
		}
	}
	return TextPosition{}, false
}

// hostCand is a place in a host a point can land on: a rectangle, and the
// selection point a viewport point over or near it maps to.
type hostCand struct {
	r  Rect
	at func(x, y float64) TextPosition
	// island marks a block-level contenteditable false island: no caret stands
	// in it, so a move up or down passes over its line.
	island bool
}

// hostCands lists the places of a host in document order.
func (p *Page) hostCands(host NodeID) []hostCand {
	leaves := p.hostLeaves(host)
	frs := p.fragIndex()
	var out []hostCand
	for _, l := range leaves {
		l := l
		nd := &p.tree.nodes[l]
		switch p.leafOf(l, frs) {
		case leafText:
			for _, fr := range frs[l] {
				f, r := fr.f, p.shifted(fr)
				out = append(out, hostCand{r, func(x, y float64) TextPosition {
					c := p.caretInText(f, textAlong(f, x-r.X, y-r.Y))
					if !c.InText {
						return TextPosition{l, 0}
					}
					return TextPosition{c.Text, c.Offset}
				}, false})
			}
		case leafBreak, leafAtom:
			r, ok := p.BoundingClientRect(l)
			if !ok {
				continue
			}
			i := p.indexInParent(l)
			isBr := nd.tag == "br"
			isl := p.isIsland(l) && nd.style != nil && !nd.style.Display.IsInlineLevel()
			out = append(out, hostCand{r, func(x, y float64) TextPosition {
				if !isBr && x > r.X+r.W/2 {
					return TextPosition{nd.parent, i + 1}
				}
				return TextPosition{nd.parent, i}
			}, isl})
		case leafEmpty:
			if r, ok := p.emptyCaretRect(l); ok {
				r.W = 1e6
				out = append(out, hostCand{r, func(x, y float64) TextPosition { return TextPosition{l, 0} }, false})
			}
		default:
			if l == host {
				if r, ok := p.emptyCaretRect(l); ok {
					r.W = 1e6
					out = append(out, hostCand{r, func(x, y float64) TextPosition { return TextPosition{l, 0} }, false})
				}
			}
		}
	}
	return out
}

// hostPointAt returns the selection point of the editing host nearest to a
// point in viewport px: the text under it, else on the closest line.
func (p *Page) hostPointAt(host NodeID, x, y float64) (TextPosition, bool) {
	var best TextPosition
	found := false
	bdy, bdx := math.Inf(1), math.Inf(1)
	cands := p.hostCands(host)
	// Below the last line the point is the end of the content, above the
	// first line its start.
	if len(cands) > 0 {
		top, bottom := math.Inf(1), math.Inf(-1)
		var first, last hostCand
		for _, c := range cands {
			if c.r.Y < top {
				top, first = c.r.Y, c
			}
			if c.r.Y+c.r.H >= bottom {
				bottom, last = c.r.Y+c.r.H, c
			}
		}
		if y >= bottom {
			return last.at(1e9, y), true
		}
		if y < top {
			return first.at(-1e9, y), true
		}
	}
	for _, c := range cands {
		r := c.r
		dy, dx := 0.0, 0.0
		if y < r.Y {
			dy = r.Y - y
		} else if y >= r.Y+r.H {
			dy = y - (r.Y + r.H)
		}
		if x < r.X {
			dx = r.X - x
		} else if x > r.X+r.W {
			dx = x - (r.X + r.W)
		}
		if dy < bdy || dy == bdy && dx < bdx {
			bdy, bdx, best, found = dy, dx, c.at(x, y), true
		}
	}
	if !found {
		// A host with no text to point at: the start of its content.
		return TextPosition{Node: host}, true
	}
	return best, found
}

// hostLineNear finds the line of a host next above or below a caret rectangle
// and returns a y inside it.
func (p *Page) hostLineNear(host NodeID, cur Rect, down bool) (float64, bool) {
	best, found := 0.0, false
	for _, c := range p.hostCands(host) {
		if c.island {
			continue
		}
		r := c.r
		mid := r.Y + r.H/2
		switch {
		case down && r.Y > cur.Y+0.5 && mid > cur.Y+cur.H-0.5:
			if !found || mid < best {
				best, found = mid, true
			}
		case !down && r.Y < cur.Y-0.5 && mid < cur.Y+0.5:
			if !found || mid > best {
				best, found = mid, true
			}
		}
	}
	return best, found
}

// plaintextEditableStyle gives a plaintext-only host the white-space
// handling browsers' default style sheets give it: line breaks and spaces
// stay as typed and long words wrap, unless the page says otherwise.
func (p *Page) plaintextEditableStyle(n onehtml.Node, cs *onehtml.ComputedStyle, st *Style) {
	if cs == nil {
		return
	}
	v, ok := n.Get("contenteditable")
	if !ok {
		return
	}
	if m, _ := ceMode(v); m != editPlain {
		return
	}
	if src, ok := cs.Source("white-space-collapse"); ok && (src.Initial || src.Inherited) && st.Collapse == WhiteSpaceCollapseCollapse {
		st.Collapse = WhiteSpaceCollapsePreserve
	}
	if src, ok := cs.Source("overflow-wrap"); ok && (src.Initial || src.Inherited) && st.OverflowWrap == OverflowWrapNormal {
		st.OverflowWrap = OverflowWrapBreakWord
	}
}

// refreshHover finds the element under a mouse pointer that has not moved
// after the document changed, and sends the boundary events if it is a
// different one, as browsers do after a layout (UI Events: the pointer
// is where it was, the content under it is not).
func (p *Page) refreshHover() {
	st := p.in()
	if !st.hoverStale {
		return
	}
	st.hoverStale = false
	if !st.ptrKnown || st.buttons != 0 {
		return
	}
	if _, popup := p.popupAt(st.ptrX, st.ptrY); popup {
		return
	}
	p.refreshFrameHover()
	t := p.hitElement(st.ptrX, st.ptrY)
	if rel := st.hoverReplaced; rel != NoNode {
		// The element under the pointer was replaced by an edit. Browsers send
		// the over events for what is there now, with the replaced element's
		// parent as the one the pointer came from, and nothing is sent for the
		// element that is gone (observed in Chrome).
		st.hoverReplaced = NoNode
		if p.tree.valid(rel) && t != NoNode {
			e := st.hoverEvent()
			ev := e
			ev.related = rel
			for _, typ := range [2]string{"pointerover", "mouseover"} {
				p.fireMouse(typ, t, ev, true, true)
			}
			st.hover, st.inPage = t, true
			st.hoverChain = p.ancestors(t)
			p.restyleInteraction()
			return
		}
	}
	if t == st.hover {
		return
	}
	old := st.hover
	if st.removedOnRelease > 0 && old != NoNode && !p.rooted(old) {
		// A click removed the element. The pointer is first over what is left
		// of where it was, with that as where it came from, and from there
		// moves to what is under it now (observed in Chrome).
		old = p.overLeftBehind()
		if t = p.hitElement(st.ptrX, st.ptrY); t == old {
			p.restyleInteraction()
			return
		}
	}
	chain := st.hoverChain
	if old != NoNode && !p.rooted(old) {
		// Removed some other way: no events for it, leave events for those
		// of its ancestors that are left and no longer hold the pointer.
		var keep []NodeID
		for _, n := range chain {
			if n == NodeDocument || p.rooted(n) {
				keep = append(keep, n)
			}
		}
		chain = keep
	} else if p.tree.valid(old) {
		chain = p.ancestors(old)
	}
	st.hover = t
	st.inPage = t != NoNode
	p.crossingFrom(old, chain, t, st.hoverEvent(), 3)
	st.hoverChain = p.ancestors(t)
	p.restyleInteraction()
}

// overLeftBehind moves the hover from a removed element to its nearest
// ancestor that is left, sends the over events there and returns it, or NoNode.
func (p *Page) overLeftBehind() NodeID {
	st := p.in()
	button := st.removedOnRelease - 1
	st.removedOnRelease = 0
	to := NoNode
	for _, n := range st.hoverChain {
		if n != NodeDocument && p.rooted(n) {
			to = n
			break
		}
	}
	st.hover, st.inPage = to, to != NoNode
	st.hoverChain = p.ancestors(to)
	if to != NoNode {
		e := st.hoverEvent()
		e.related = to
		// The pointer event carries the button of the release (observed in
		// Chrome).
		e.button = button
		for _, typ := range [2]string{"pointerover", "mouseover"} {
			p.fireMouse(typ, to, e, true, true)
		}
	}
	return to
}

// hostTop and hostBottom are the top of the first line and the bottom of the
// last line of a host, in viewport px.
func (p *Page) hostTop(host NodeID) float64 {
	top := math.Inf(1)
	for _, c := range p.hostCands(host) {
		top = math.Min(top, c.r.Y)
	}
	return top
}

func (p *Page) hostBottom(host NodeID) float64 {
	bottom := math.Inf(-1)
	for _, c := range p.hostCands(host) {
		bottom = math.Max(bottom, c.r.Y+c.r.H)
	}
	return bottom
}

// fragHasRTL reports whether a text fragment holds a right-to-left run.
func fragHasRTL(f *Fragment) bool {
	for _, r := range f.Runs {
		if r.RTL {
			return true
		}
	}
	return false
}

// sameLine reports whether two rectangles are on one line of text.
func sameLine(a, b Rect) bool { return math.Abs(a.Y-b.Y) < 0.5 && math.Abs(a.H-b.H) < 0.5 }
