package onerender

import (
	"fmt"
	"iter"
)

// NodeID names a node of a [Tree]. The zero value is no node.
type NodeID int32

// NoNode is the zero NodeID.
const NoNode NodeID = 0

// NodeKind says whether a styled node is an element or text.
type NodeKind uint8

// The node kinds.
const (
	NodeInvalid NodeKind = iota
	NodeElement
	NodeText
)

// Attr is one attribute of a styled element.
type Attr struct{ Name, Value string }

// dirty bits of a styled node
const (
	dirtyStyle    uint8 = 1 << iota // the node's own style changed
	dirtyChildren                   // the child list changed
	dirtyText                       // the text changed
	dirtyAttrs                      // an attribute that boxes read changed
	dirtySub                        // something below is dirty
	dirtyNew                        // never laid out
)

type node struct {
	kind                            NodeKind
	parent, first, last, next, prev NodeID
	tag                             string
	text                            string
	style                           *Style
	attrs                           []Attr
	flags                           uint8
	domIndex                        int32 // index of the onehtml node, -1 for none
	depth                           int32 // nesting below the topmost ancestor, kept for the depth limit
	removed                         bool
	synth                           bool // made by the page for a control's inner content, not by the document

	// pseudo is set on the node of a generated pseudo-element; owner links
	// back to the element it belongs to; raw is its cascaded style before
	// the root element's principal writing mode is applied to it.
	pseudo Pseudo
	owner  NodeID
	raw    *Style

	// cold holds the fields that few nodes use, kept apart so the common one
	// stays small; nil when none is set. Read it through cd, write it through cdw.
	cold *nodeCold
}

// Tree is the styled-node tree: the input of box generation. The HTML
// front end (see [Page.LoadDocument]) copies a document and its computed
// styles into it, and a Go program can build one directly with the methods
// below (a [Builder] is a friendlier way to do that, with CSS declarations). Both feed the same box generation and layout, so a tree
// built by hand lays out exactly like the HTML it would correspond to.
//
// Every change marks the node dirty and its ancestors as having dirty
// descendants; [Page.Layout] relays out only what is marked. A Tree belongs to
// one [Page] and is not safe for concurrent use.
type Tree struct {
	nodes []node
	root  NodeID
	free  []NodeID
	gen   uint64
	// textGen counts the marks that only changed a text node's text.
	textGen uint64
	// shapeGen counts the marks that can change what controls and generated
	// content are made of: every mark except a style change that only moves
	// colours, outlines, borders or opacity (see genStyleSame). touched lists
	// the elements whose style changed since the page last took the list, and
	// touchedAll says the list overflowed. quiet is set while such a style
	// change marks the tree.
	shapeGen uint64
	// imgTouched lists the elements whose picture may have changed since the
	// page last looked for load and error events.
	imgTouched []NodeID
	touched    []NodeID
	touchedAll bool
	quiet      bool
	dirty      bool

	// lim holds the tree limits; note records a cut in the owning page's
	// diagnostics. live and textBytes are what the limits count.
	lim  Limits
	note func(DiagnosticKind, string)
	// opened, when set, is told that a details element gained or lost its
	// open attribute.
	opened func(NodeID, bool)
	// joined, when set, is told that a details element with a name arrived in
	// the tree or took a new name. named is set by the first such element.
	joined    func(NodeID)
	named     bool
	live      int
	textBytes int
	// walkBudget bounds the work of walking subtrees to keep their depths:
	// moving a subtree that has children costs its size, so a program that
	// builds a deep tree from the bottom up cannot make the depth limit cost
	// more than a fixed amount in all.
	walkBudget int
}

func newTree(lim Limits, note func(DiagnosticKind, string)) *Tree {
	lim.fill()
	return &Tree{nodes: make([]node, 1, 16), lim: lim, note: note, walkBudget: 16 * lim.MaxTreeNodes}
}

func (t *Tree) noteLimit(msg string) {
	if t.note != nil {
		t.note(DiagLimitExceeded, "limit reached: "+msg)
	}
}

// Live returns the number of nodes in use: made and not yet freed.
func (t *Tree) Live() int { return t.live }

func (t *Tree) alloc(n node) NodeID {
	t.live++
	t.textBytes += len(n.text)
	n.domIndex = -1
	n.flags = dirtyNew | dirtyStyle | dirtyChildren
	if k := len(t.free); k > 0 {
		id := t.free[k-1]
		t.free = t.free[:k-1]
		t.nodes[id] = n
		return id
	}
	t.nodes = append(t.nodes, n)
	return NodeID(len(t.nodes) - 1)
}

// Len returns the number of node slots in use plus the unused zero slot.
func (t *Tree) Len() int { return len(t.nodes) }

// NewElement creates a detached element with the given lower-case tag name
// and a style (nil gives the initial values).
//
// When the tree already holds [Limits].MaxTreeNodes nodes the element is
// refused: NewElement notes a [DiagLimitExceeded] diagnostic and returns
// [NoNode], which every method of Tree accepts and ignores.
func (t *Tree) NewElement(tag string, style *Style) NodeID {
	if t.live >= t.lim.MaxTreeNodes {
		t.noteLimit(fmt.Sprintf("tree nodes (%d)", t.lim.MaxTreeNodes))
		return NoNode
	}
	return t.newElem(tag, style)
}

// newElem is NewElement without the node limit, for the nodes the page makes
// itself (document nodes, generated content, form controls).
func (t *Tree) newElem(tag string, style *Style) NodeID {
	if style == nil {
		style = NewStyle()
	}
	id := t.alloc(node{kind: NodeElement, tag: tag, style: style})
	t.markDirty(id)
	switch tag {
	case "img", "input", "link", "object", "embed":
		t.touchImage(id)
	}
	return id
}

// NewText creates a detached text node. Its style is that of its parent when
// it is attached.
//
// A text node that would take the tree past [Limits].MaxTreeNodes nodes or
// MaxTreeText bytes of text is refused like an element: the result is
// [NoNode].
func (t *Tree) NewText(s string) NodeID {
	if t.live >= t.lim.MaxTreeNodes {
		t.noteLimit(fmt.Sprintf("tree nodes (%d)", t.lim.MaxTreeNodes))
		return NoNode
	}
	if t.textBytes+len(s) > t.lim.MaxTreeText {
		t.noteLimit(fmt.Sprintf("tree text (%d bytes)", t.lim.MaxTreeText))
		return NoNode
	}
	return t.newTxt(s)
}

// newTxt is NewText without the limits.
func (t *Tree) newTxt(s string) NodeID {
	id := t.alloc(node{kind: NodeText, text: s})
	t.markDirty(id)
	return id
}

// SetRoot makes id the root element of the tree.
func (t *Tree) SetRoot(id NodeID) {
	t.root = id
	t.markDirty(id)
}

// Children returns the children of id in order, for a range loop. The tree
// must not be changed during the loop. A node without children and an invalid
// id yield nothing.
func (t *Tree) Children(id NodeID) iter.Seq[NodeID] {
	return func(yield func(NodeID) bool) {
		for c := t.FirstChild(id); c != NoNode; c = t.NextSibling(c) {
			if !yield(c) {
				return
			}
		}
	}
}

// Root returns the root element, or NoNode.
func (t *Tree) Root() NodeID { return t.root }

func (t *Tree) valid(id NodeID) bool {
	return id > 0 && int(id) < len(t.nodes) && t.nodes[id].kind != NodeInvalid && !t.nodes[id].removed
}

// Kind returns the kind of a node.
func (t *Tree) Kind(id NodeID) NodeKind {
	if !t.valid(id) {
		return NodeInvalid
	}
	return t.nodes[id].kind
}

// Tag returns an element's lower-case tag name.
func (t *Tree) Tag(id NodeID) string {
	if !t.valid(id) {
		return ""
	}
	return t.nodes[id].tag
}

// Text returns a text node's data.
func (t *Tree) Text(id NodeID) string {
	if !t.valid(id) {
		return ""
	}
	return t.nodes[id].text
}

// styleOr returns over when it is set, else the node's style.
func (t *Tree) styleOr(id NodeID, over *Style) *Style {
	if over != nil {
		return over
	}
	return t.Style(id)
}

// Style returns the style of an element (nil for other nodes).
func (t *Tree) Style(id NodeID) *Style {
	if !t.valid(id) {
		return nil
	}
	return t.nodes[id].style
}

// Parent, FirstChild, LastChild, NextSibling and PrevSibling navigate the
// tree; they return NoNode at the ends.
func (t *Tree) Parent(id NodeID) NodeID {
	if !t.valid(id) {
		return NoNode
	}
	return t.nodes[id].parent
}

// FirstChild returns the first child.
func (t *Tree) FirstChild(id NodeID) NodeID {
	if !t.valid(id) {
		return NoNode
	}
	return t.nodes[id].first
}

// LastChild returns the last child.
func (t *Tree) LastChild(id NodeID) NodeID {
	if !t.valid(id) {
		return NoNode
	}
	return t.nodes[id].last
}

// NextSibling returns the next sibling.
func (t *Tree) NextSibling(id NodeID) NodeID {
	if !t.valid(id) {
		return NoNode
	}
	return t.nodes[id].next
}

// PrevSibling returns the previous sibling.
func (t *Tree) PrevSibling(id NodeID) NodeID {
	if !t.valid(id) {
		return NoNode
	}
	return t.nodes[id].prev
}

// Attr returns an attribute of an element.
func (t *Tree) Attr(id NodeID, name string) (string, bool) {
	if !t.valid(id) {
		return "", false
	}
	for _, a := range t.nodes[id].attrs {
		if a.Name == name {
			return a.Value, true
		}
	}
	return "", false
}

// SetAttr sets an attribute. Attributes carry no style; layout reads only a
// few of them (such as src, width and height of images, and the type of
// controls).
//
// Setting an attribute to the value it has changes nothing, except that one
// naming a picture loads it again (see [ImageState]).
func (t *Tree) SetAttr(id NodeID, name, value string) {
	if !t.valid(id) || t.nodes[id].kind != NodeElement {
		return
	}
	n := &t.nodes[id]
	for i := range n.attrs {
		if n.attrs[i].Name == name {
			if n.attrs[i].Value == value {
				t.reloadImage(id, name)
				return
			}
			n.attrs[i].Value = value
			t.mark(id, dirtyAttrs)
			t.noteName(id, name)
			return
		}
	}
	n.attrs = append(n.attrs, Attr{name, value})
	t.mark(id, dirtyAttrs)
	t.noteOpen(id, name, true)
	t.noteName(id, name)
}

// RemoveAttr removes an attribute. It does nothing when the element has no
// such attribute.
func (t *Tree) RemoveAttr(id NodeID, name string) { t.removeAttr(id, name, false) }

// setAttr sets an attribute; quiet leaves the node unmarked, for attributes
// no layout code reads.
func (t *Tree) setAttr(id NodeID, name, value string, quiet bool) {
	if !t.valid(id) || t.nodes[id].kind != NodeElement {
		return
	}
	n := &t.nodes[id]
	for i := range n.attrs {
		if n.attrs[i].Name == name {
			if n.attrs[i].Value == value {
				return
			}
			n.attrs[i].Value = value
			if !quiet {
				t.mark(id, dirtyAttrs)
			}
			t.noteName(id, name)
			return
		}
	}
	n.attrs = append(n.attrs, Attr{name, value})
	if !quiet {
		t.mark(id, dirtyAttrs)
	}
	t.noteOpen(id, name, true)
	t.noteName(id, name)
}

func (t *Tree) removeAttr(id NodeID, name string, quiet bool) {
	if !t.valid(id) || t.nodes[id].kind != NodeElement {
		return
	}
	n := &t.nodes[id]
	for i := range n.attrs {
		if n.attrs[i].Name == name {
			n.attrs = append(n.attrs[:i], n.attrs[i+1:]...)
			defer t.noteOpen(id, name, false)
			if !quiet {
				t.mark(id, dirtyAttrs)
			}
			return
		}
	}
}

// SetStyle replaces the style of an element. When the new style equals the
// old one nothing is marked.
func (t *Tree) SetStyle(id NodeID, st *Style) {
	if !t.valid(id) || t.nodes[id].kind != NodeElement || st == nil {
		return
	}
	old := t.nodes[id].style
	if old == st || (old != nil && styleEqual(old, st)) {
		return
	}
	t.nodes[id].style = st
	if len(t.touched) < maxTouched {
		t.touched = append(t.touched, id)
	} else {
		t.touchedAll = true
	}
	t.quiet = old != nil && genStyleSame(old, st)
	t.mark(id, dirtyStyle)
	t.quiet = false
}

// maxTouched bounds the list of restyled elements a page keeps between two
// layouts; past it the page looks at every control and generated box again.
const maxTouched = 256

// genStyleSame reports whether b differs from a only in properties that
// neither form controls nor generated content read: the background colour,
// the outline, the opacity and the borders (CSS Lists 3 and CSS Content 3
// take counters, markers and pseudo-element content from the display,
// counter, quote, content, list and font properties and the text colour).
func genStyleSame(a, b *Style) bool {
	x := *a
	x.BackgroundColor = b.BackgroundColor
	x.Paint.Outline = b.Paint.Outline
	x.Opacity = b.Opacity
	x.BorderWidth, x.BorderStyle, x.BorderColor = b.BorderWidth, b.BorderStyle, b.BorderColor
	return eqStyle(&x, b)
}

// SetText replaces a text node's data.
func (t *Tree) SetText(id NodeID, s string) {
	if !t.valid(id) || t.nodes[id].kind != NodeText || t.nodes[id].text == s {
		return
	}
	if d := len(s) - len(t.nodes[id].text); d > 0 && t.textBytes+d > t.lim.MaxTreeText {
		t.noteLimit(fmt.Sprintf("tree text (%d bytes)", t.lim.MaxTreeText))
		return
	}
	t.textBytes += len(s) - len(t.nodes[id].text)
	t.nodes[id].text = s
	t.mark(id, dirtyText)
}

// AppendChild adds child as the last child of parent, detaching it first.
func (t *Tree) AppendChild(parent, child NodeID) { t.InsertBefore(parent, child, NoNode) }

// InsertBefore adds child to parent before ref (at the end when ref is
// NoNode), detaching it from its old place first. It ignores a request that
// would make a node its own ancestor.
func (t *Tree) InsertBefore(parent, child, ref NodeID) {
	if !t.valid(parent) || !t.valid(child) || t.nodes[parent].kind != NodeElement || parent == child {
		return
	}
	// Only a node with children can be an ancestor of parent, so appending a
	// leaf (the common case when a deep tree is built) skips the walk up.
	if t.nodes[child].first != NoNode {
		for a := parent; a != NoNode; a = t.nodes[a].parent {
			if a == child {
				return
			}
		}
	}
	if ref != NoNode && (!t.valid(ref) || t.nodes[ref].parent != parent) {
		return
	}
	if ref == child {
		// DOM Standard section 4.2.3: inserting a node before itself uses its
		// next sibling as the reference, so the node stays where it is.
		ref = t.nodes[child].next
	}
	if !t.fitDepth(parent, child) {
		return
	}
	t.detach(child)
	c := &t.nodes[child]
	t.setDepths(child, t.nodes[parent].depth+1)
	c.parent = parent
	p := &t.nodes[parent]
	if ref == NoNode {
		c.prev = p.last
		c.next = NoNode
		if p.last != NoNode {
			t.nodes[p.last].next = child
		} else {
			p.first = child
		}
		p.last = child
	} else {
		r := &t.nodes[ref]
		c.next = ref
		c.prev = r.prev
		if r.prev != NoNode {
			t.nodes[r.prev].next = child
		} else {
			p.first = child
		}
		r.prev = child
	}
	t.mark(parent, dirtyChildren)
	t.mark(child, dirtyStyle)
	if t.named {
		t.noteJoined(child)
	}
}

// Remove detaches a node and its subtree. The nodes stay valid and can be
// inserted again; call [Tree.Free] to release them.
func (t *Tree) Remove(id NodeID) {
	if !t.valid(id) {
		return
	}
	t.detach(id)
}

func (t *Tree) detach(id NodeID) {
	c := &t.nodes[id]
	p := c.parent
	if p == NoNode {
		return
	}
	// Out of a picture an img chooses its source without it.
	if c.tag == "img" && t.nodes[p].tag == "picture" {
		t.touchImage(id)
	}
	if c.prev != NoNode {
		t.nodes[c.prev].next = c.next
	} else {
		t.nodes[p].first = c.next
	}
	if c.next != NoNode {
		t.nodes[c.next].prev = c.prev
	} else {
		t.nodes[p].last = c.prev
	}
	c.parent, c.prev, c.next = NoNode, NoNode, NoNode
	t.mark(p, dirtyChildren)
}

// Free releases a detached subtree for reuse. Handles into it become
// invalid.
func (t *Tree) Free(id NodeID) {
	if !t.valid(id) || t.nodes[id].parent != NoNode || id == t.root {
		return
	}
	stack := []NodeID{id}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for c := t.nodes[n].first; c != NoNode; c = t.nodes[c].next {
			stack = append(stack, c)
		}
		t.live--
		t.textBytes -= len(t.nodes[n].text)
		t.nodes[n] = node{removed: true}
		t.free = append(t.free, n)
	}
}

func (t *Tree) markDirty(id NodeID) { t.mark(id, 0) }

func (t *Tree) mark(id NodeID, bits uint8) {
	t.dirty = true
	t.gen++
	if !t.quiet {
		t.shapeGen++
	}
	if bits == dirtyText {
		t.textGen++
	}
	if bits&(dirtyAttrs|dirtyChildren) != 0 && t.nodes[id].kind == NodeElement {
		switch t.nodes[id].tag {
		case "img", "input", "source", "picture", "link", "object", "embed":
			t.touchImage(id)
		}
	}
	t.nodes[id].flags |= bits
	for p := t.nodes[id].parent; p != NoNode; p = t.nodes[p].parent {
		if t.nodes[p].flags&dirtySub != 0 {
			break
		}
		t.nodes[p].flags |= dirtySub
	}
}

func styleEqual(a, b *Style) bool { return styleEq(a, b) }

// fitDepth reports whether child, with everything below it, may sit under
// parent without passing [Limits].MaxTreeDepth, and notes the refusal when it
// may not.
func (t *Tree) fitDepth(parent, child NodeID) bool {
	at := int64(t.nodes[parent].depth) + 1
	if t.nodes[child].first == NoNode {
		if at > int64(t.lim.MaxTreeDepth) {
			t.noteLimit(fmt.Sprintf("tree depth (%d)", t.lim.MaxTreeDepth))
			return false
		}
		return true
	}
	// The height of the subtree: one pass over it, charged to the budget.
	height := int64(0)
	type frame struct {
		id NodeID
		d  int64
	}
	stack := []frame{{child, 0}}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if t.walkBudget--; t.walkBudget < 0 {
			t.noteLimit("tree restructuring work")
			return false
		}
		if f.d > height {
			height = f.d
		}
		for c := t.nodes[f.id].first; c != NoNode; c = t.nodes[c].next {
			stack = append(stack, frame{c, f.d + 1})
		}
	}
	if at+height > int64(t.lim.MaxTreeDepth) {
		t.noteLimit(fmt.Sprintf("tree depth (%d)", t.lim.MaxTreeDepth))
		return false
	}
	return true
}

// setDepths gives id the depth d and its descendants the depths that follow,
// walking only when something below id exists.
func (t *Tree) setDepths(id NodeID, d int32) {
	t.nodes[id].depth = d
	if t.nodes[id].first == NoNode {
		return
	}
	type frame struct {
		id NodeID
		d  int32
	}
	stack := []frame{{id, d}}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		t.walkBudget--
		for c := t.nodes[f.id].first; c != NoNode; c = t.nodes[c].next {
			t.nodes[c].depth = f.d + 1
			stack = append(stack, frame{c, f.d + 1})
		}
	}
}

// nodeCold is the part of a node that few use.
type nodeCold struct {
	// pb, pa and pm are the generated children of an element: ::before,
	// ::after and ::marker.
	pb, pa, pm NodeID
	// psg and psm are the scroll marker group and the scroll marker of an
	// element; they live outside the element's own children (see
	// scrollmarker.go). grpAfter is set on a group that follows its scroll
	// container.
	psg, psm NodeID
	// psb are the ::scroll-button() boxes in the order block-start,
	// inline-start, inline-end, block-end; they follow the element.
	psb [4]NodeID
	// pbd is the ::backdrop of an element in the top layer; it sits before
	// the element in its parent (see backdrop.go).
	pbd      NodeID
	grpAfter bool
	// grpTabs is set on a container whose scroll-marker-group is in tabs mode.
	grpTabs bool
	// gen holds what the generated-content pass last made for a pseudo node.
	gen genState
	// img caches the natural size of an image element for the src it was
	// read from; altMode marks a broken image that shows as inline content.
	img      *replacedInfo
	imgSrc   string
	altMode  bool
	emptyImg bool
	// natW and natH, when hasNat is set, are a natural size a builder gave
	// the element in place of what its content would say.
	natW, natH float64
	hasNat     bool
	// loadKey names the image source the load or error event is about;
	// loadDone says it was queued.
	loadKey  string
	loadDone bool
	// loadGen counts the times the same source was loaded again.
	loadGen uint32
	// imgListed says the node is in the tree's imgTouched list.
	imgListed bool
	// slot is the width an img of sizes=auto was last measured at.
	slot      float64
	slotKnown bool
	// picStyle is the style of an img sized by a source element's attributes,
	// picBase the one the cascade computed, and picSig the attributes.
	picStyle, picBase *Style
	picSig            string
	// canvas is the image table entry of a canvas element's bitmap.
	canvas ImageHandle
}

// zeroNodeCold is what a node with no cold part reads; nothing writes it.
var zeroNodeCold nodeCold

// cd returns the cold part of n for reading.
func (n *node) cd() *nodeCold {
	if n.cold == nil {
		return &zeroNodeCold
	}
	return n.cold
}

// cdw returns the cold part of n for writing, making it when there is none.
func (n *node) cdw() *nodeCold {
	if n.cold == nil {
		n.cold = &nodeCold{}
	}
	return n.cold
}

// noteOpen reports a change of the presence of a details element's open
// attribute.
func (t *Tree) noteOpen(id NodeID, name string, open bool) {
	if name == "open" && t.opened != nil && t.nodes[id].tag == "details" {
		t.opened(id, open)
	}
}

// noteName reports a details element that was given a name.
func (t *Tree) noteName(id NodeID, name string) {
	if name == "name" && t.joined != nil && t.nodes[id].tag == "details" {
		t.named = true
		t.joined(id)
	}
}

// noteJoined reports the named details elements of an inserted subtree.
func (t *Tree) noteJoined(root NodeID) {
	if t.joined == nil {
		return
	}
	for n := root; ; {
		if t.nodes[n].tag == "details" {
			if v, _ := t.Attr(n, "name"); v != "" {
				t.joined(n)
			}
		}
		if c := t.nodes[n].first; c != NoNode {
			n = c
			continue
		}
		for n != root && t.nodes[n].next == NoNode {
			n = t.nodes[n].parent
		}
		if n == root {
			return
		}
		n = t.nodes[n].next
	}
}
