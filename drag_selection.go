package onerender

import (
	"sort"
	"strings"

	"recursiveai.org/go/onehtml"
)

// Dragging selected text (HTML Standard section 6.11.5). A primary press
// without Shift on text that is already selected keeps the selection: moving
// past the drag distance drags the text, and a release without a drag puts
// the caret where the pointer is, as a click does.

// maxDragMarkupDepth bounds the element depth the markup of a dragged
// selection follows.
const maxDragMarkupDepth = 256

// dragText is the selected text a drag was started from.
type dragText struct {
	ctl      NodeID // the text control, or NoNode for the document's selection
	a, b     int    // the range of the control's value
	host     NodeID // the editing host that holds the selection, or NoNode
	from, to TextPosition
	text     string
}

// selectedTextAt reports whether a point in viewport px lies on highlighted
// text of the element the press hit. ctl is the text control whose selection
// it is, or NoNode for the document's.
func (p *Page) selectedTextAt(t NodeID, x, y float64) (ctl NodeID, ok bool) {
	p.Layout()
	if id := p.controlOf(t); p.control(id) != nil {
		c := p.control(id)
		if p.Disabled(id) {
			return NoNode, false
		}
		lo, hi, sel := p.fieldSelection(c.kidText)
		if !sel {
			return NoNode, false
		}
		memo := map[segKey][]int32{}
		for _, fr := range p.fragIndex()[c.kidText] {
			if p.pointOnSpans(fr, p.fragSpans(fr.f, lo, hi, memo), x, y) {
				return id, true
			}
		}
		return NoNode, false
	}
	v := p.selView()
	if v == nil {
		return NoNode, false
	}
	for i := v.si; i <= v.ei; i++ {
		it := v.items[i]
		// Only text of the element the press hit: something painted over the
		// selection takes the press itself.
		if it.br || p.tree.Parent(it.id) != t {
			continue
		}
		for _, fr := range p.fragIndex()[it.id] {
			if p.pointOnSpans(fr, v.spans(p, fr.f, it.id), x, y) {
				return NoNode, true
			}
		}
	}
	return NoNode, false
}

// pointOnSpans reports whether a point lies on one of the spans of a text
// fragment, measured along its line.
func (p *Page) pointOnSpans(fr fragRect, spans [][2]float64, x, y float64) bool {
	r := p.shifted(fr)
	if x < r.X || x >= r.X+r.W || y < r.Y || y >= r.Y+r.H {
		return false
	}
	at := textAlong(fr.f, x-r.X, y-r.Y)
	for _, s := range spans {
		if at >= s[0] && at < s[1] {
			return true
		}
	}
	return false
}

// dragTextSource reads the selection a drag starts from and the data of the
// drag. It reports false when the selection is gone.
func (p *Page) dragTextSource(ctl NodeID) (src *dragText, dt *DataTransfer, ok bool) {
	dt = p.NewDataTransfer()
	if ctl != NoNode {
		c := p.control(ctl)
		if c == nil || !p.tree.valid(ctl) || c.selA == c.selF {
			return nil, nil, false
		}
		a, b := c.selRange()
		s := &dragText{ctl: ctl, a: a, b: b, host: NoNode, text: c.value[byteOffset(c.value, a):byteOffset(c.value, b)]}
		if c.typ == "password" {
			// Never the value itself.
			s.text = strings.Repeat("\u2022", b-a)
		}
		dt.SetData("text/plain", s.text)
		dt.preferMove = p.editable(c, ctl)
		return s, dt, true
	}
	v := p.selView()
	if v == nil {
		return nil, nil, false
	}
	s := &dragText{ctl: NoNode, host: NoNode, from: v.start, to: v.end, text: p.SelectedText()}
	if h := p.EditingHost(v.start.Node); h != NoNode && p.EditingHost(v.end.Node) == h {
		s.host = h
	}
	if s.text == "" {
		return nil, nil, false
	}
	dt.SetData("text/plain", s.text)
	if m := p.selectionMarkup(v.start, v.end); m != "" {
		dt.SetData("text/html", m)
	}
	dt.preferMove = s.host != NoNode
	return s, dt, true
}

// releaseOnSelection is the default action of the release of a press that
// kept the selection and did not become a drag: what the press would have
// done to the selection, without a drag to extend it.
func (p *Page) releaseOnSelection(c dragCandidate, in PointerInput) {
	if !p.tree.valid(c.el) {
		return
	}
	at := in
	at.Modifiers = 0
	if !c.canceled {
		at.X, at.Y = c.x, c.y
	}
	if c.ctl != NoNode {
		if k := p.control(c.ctl); k != nil {
			p.trackSelection(c.ctl, k, func() { p.pressText(c.ctl, k, at, 1) })
			p.in().drag = NoNode
		}
		return
	}
	p.pressDocument(c.el, at, 1)
	if p.sel != nil {
		p.sel.dragging = false
	}
}

// inDragField reports whether an offset of a control falls inside the text
// being dragged; inDragHost is the same for a point of a host.
func (s *dragText) inDragField(ctl NodeID, off int) bool {
	return s != nil && s.ctl == ctl && ctl != NoNode && off >= s.a && off <= s.b
}

func (p *Page) inDragHost(s *dragText, pt TextPosition) bool {
	return s != nil && s.ctl == NoNode && p.tree.valid(s.from.Node) && p.tree.valid(s.to.Node) &&
		p.cmpPoints(pt, s.from) >= 0 && p.cmpPoints(pt, s.to) <= 0
}

// movesDragText reports whether a drop with this effect takes the text away
// from where it was dragged from.
func (p *Page) movesDragText(s *dragText, effect string) bool {
	if s == nil || effect != "move" {
		return false
	}
	if s.ctl != NoNode {
		c := p.control(s.ctl)
		return c != nil && p.tree.valid(s.ctl) && p.editable(c, s.ctl) && s.b <= utf16Len(c.value) &&
			c.value[byteOffset(c.value, s.a):byteOffset(c.value, s.b)] == s.text
	}
	return s.host != NoNode && p.tree.valid(s.host) && p.tree.valid(s.from.Node) && p.tree.valid(s.to.Node) &&
		p.EditingHost(s.from.Node) == s.host && p.EditingHost(s.to.Node) == s.host
}

// deleteDragText deletes the text a move took away, with beforeinput and
// input of type deleteByDrag (Input Events section 5.1.2).
func (p *Page) deleteDragText(s *dragText) bool {
	if !p.movesDragText(s, "move") {
		return false
	}
	if s.ctl != NoNode {
		return p.replaceRange(s.ctl, p.control(s.ctl), s.a, s.b, "", "deleteByDrag", "")
	}
	return p.runEdit(s.host, editOp{inputType: "deleteByDrag", dataNull: true, ra: s.from, rb: s.to, run: func(c *ec, a, b dpt) (dpt, dpt) {
		pt := c.deleteRange(a, b)
		return pt, pt
	}})
}

// hostTexts lists the text nodes of a host in document order.
func (p *Page) hostTexts(host NodeID) []NodeID {
	t := p.tree
	var out []NodeID
	for n := host; n != NoNode; {
		nd := &t.nodes[n]
		if nd.kind == NodeText && !nd.synth {
			out = append(out, n)
		}
		if !nd.removed && !nd.synth && nd.first != NoNode {
			n = nd.first
			continue
		}
		for n != NoNode && n != host && t.nodes[n].next == NoNode {
			n = t.nodes[n].parent
		}
		if n == NoNode || n == host {
			break
		}
		n = t.nodes[n].next
	}
	return out
}

// hostTextOffset counts the UTF-16 units of a host's text before a point, so
// that the point can be found again after text elsewhere was deleted.
func (p *Page) hostTextOffset(host NodeID, pt TextPosition) (off, total int) {
	texts := p.hostTexts(host)
	// The first text node at or after the point: a search, because comparing
	// every node with it would be quadratic in a long host.
	at := sort.Search(len(texts), func(i int) bool {
		return texts[i] == pt.Node || p.cmpPoints(TextPosition{texts[i], 0}, pt) >= 0
	})
	for i, n := range texts {
		if i == at {
			off = total
			if n == pt.Node {
				off += min(pt.Offset, utf16Len(p.tree.Text(n)))
			}
		}
		total += utf16Len(p.tree.Text(n))
	}
	if at == len(texts) {
		off = total
	}
	return off, total
}

// hostAtTextOffset is the point after off units of a host's text. next picks
// the start of the following node where the point lies between two.
func (p *Page) hostAtTextOffset(host NodeID, off int, next bool) (TextPosition, bool) {
	texts := p.hostTexts(host)
	acc := 0
	for i, n := range texts {
		l := utf16Len(p.tree.Text(n))
		if off < acc+l || off == acc+l && (!next || i == len(texts)-1) {
			return TextPosition{n, off - acc}, true
		}
		acc += l
	}
	return TextPosition{}, false
}

// selectionMarkup is the markup of the selected part of the document, from
// one text position to a later one, as the contents of a DOM Range
// serialize: the elements that hold part of it are kept around that part. It
// is empty for a page without a document of its own.
func (p *Page) selectionMarkup(from, to TextPosition) string {
	a, b := p.DOMNode(from.Node), p.DOMNode(to.Node)
	if !a.Valid() || !b.Valid() {
		return ""
	}
	var up []onehtml.Node
	seen := map[int]bool{}
	for n := a; n.Valid() && len(up) < 1<<16; n = n.Parent() {
		up = append(up, n)
		seen[n.Index()] = true
	}
	root := b
	for d := 0; root.Valid() && !seen[root.Index()] && d < 1<<16; d++ {
		root = root.Parent()
	}
	if root.Valid() && (root.Index() == a.Index() || root.Index() == b.Index()) && root.Kind() == onehtml.TextNode {
		root = root.Parent()
	}
	if !root.Valid() {
		return ""
	}
	w := markupWalk{p: p, a: a, b: b, lo: from.Offset, hi: to.Offset}
	for c := range root.Children() {
		if !w.node(c, 0) {
			break
		}
	}
	return string(w.out)
}

type markupWalk struct {
	p      *Page
	a, b   onehtml.Node
	lo, hi int
	open   bool // the start has been passed
	out    []byte
}

// node writes the selected part of n and reports whether the range goes on
// after it.
func (w *markupWalk) node(n onehtml.Node, depth int) bool {
	start, end := n.Index() == w.a.Index(), n.Index() == w.b.Index()
	if n.Kind() == onehtml.TextNode {
		if start {
			w.open = true
		}
		if w.open && w.shows(n) {
			s := n.Data()
			hi := len(s)
			if end {
				hi = byteOffset(s, w.hi)
			}
			lo := 0
			if start {
				lo = byteOffset(s, w.lo)
			}
			if lo < hi {
				w.out = appendMarkupText(w.out, s[lo:hi])
			}
		}
		return !end
	}
	if n.Kind() != onehtml.ElementNode {
		return true
	}
	if depth >= maxDragMarkupDepth {
		// The end may lie below: stop here instead of writing past it.
		return false
	}
	// A selected <br> is one of the range's ends or lies between them.
	if start {
		w.open = true
	}
	mark, wasOpen := len(w.out), w.open
	shown := w.shows(n)
	if shown {
		w.out = append(append(w.out, '<'), n.Name()...)
		for at := range n.Attrs() {
			w.out = append(append(append(w.out, ' '), at.Name()...), '=', '"')
			w.out = appendMarkupText(w.out, at.Value())
			w.out = append(w.out, '"')
		}
		w.out = append(w.out, '>')
	}
	body, more := len(w.out), !end
	for c := range n.Children() {
		if !w.node(c, depth+1) {
			more = false
			break
		}
	}
	switch {
	case !shown:
	case !wasOpen && len(w.out) == body:
		// nothing of this element is selected
		w.out = w.out[:mark]
	case !isVoidTag(n.Name()):
		w.out = append(append(append(w.out, "</"...), n.Name()...), '>')
	}
	return more
}

// shows reports whether a node is rendered and may be selected: what the
// selection's text leaves out is left out of its markup too.
func (w *markupWalk) shows(n onehtml.Node) bool {
	if n.Kind() == onehtml.TextNode {
		n = n.Parent()
	}
	id := w.p.NodeOf(n)
	if id == NoNode {
		return false
	}
	st := w.p.tree.nodes[id].style
	return (st == nil || st.Display != DisplayNone) && w.p.userSelectOf(id) != UserSelectNone
}

func appendMarkupText(dst []byte, s string) []byte {
	for {
		i := strings.IndexAny(s, "&<>\"")
		if i < 0 {
			return append(dst, s...)
		}
		dst = append(dst, s[:i]...)
		switch s[i] {
		case '&':
			dst = append(dst, "&amp;"...)
		case '<':
			dst = append(dst, "&lt;"...)
		case '>':
			dst = append(dst, "&gt;"...)
		default:
			dst = append(dst, "&quot;"...)
		}
		s = s[i+1:]
	}
}

// dragAcceptEffect is the operation a drag starts with over an element that
// takes a drop by default: "none" over the dragged text itself, and "move"
// for editable text unless a modifier key asks for something else (observed
// in browsers).
func (p *Page) dragAcceptEffect(t NodeID, xd *extDrag, in PointerInput) string {
	if from := xd.text; from != nil {
		if cid := p.controlOf(t); p.control(cid) != nil {
			if from.ctl == cid && from.inDragField(cid, p.offsetAtPoint(cid, p.control(cid), in.X, in.Y)) {
				return "none"
			}
		} else if h := p.EditingHost(t); h != NoNode && from.host == h {
			if pt, ok := p.hostPointAt(h, in.X, in.Y); ok && p.inDragHost(from, pt) {
				return "none"
			}
		}
		if xd.data.preferMove && in.Modifiers&(ModControl|ModShift|ModAlt) == 0 && xd.data.allows("move") {
			return "move"
		}
	}
	return dragDefaultEffect(xd.data, in.Modifiers)
}
