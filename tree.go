package onerender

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
	removed                         bool
	synth                           bool // made by the page for a control's inner content, not by the document

	// pseudo is set on the node of a generated pseudo-element; owner links
	// back to the element it belongs to. pb, pa and pm are the generated
	// children of an element: ::before, ::after and ::marker.
	pseudo     Pseudo
	owner      NodeID
	pb, pa, pm NodeID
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
}

// Tree is the styled-node tree: the input of box generation. Two front ends
// fill it: the HTML front end (see [Page.LoadDocument]) copies a document and
// its computed styles into it, and a Go program can build one directly with
// the methods below. Both feed the same box generation and layout, so a tree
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
	dirty bool
}

func newTree() *Tree {
	t := &Tree{nodes: make([]node, 1, 64)}
	return t
}

func (t *Tree) alloc(n node) NodeID {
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
func (t *Tree) NewElement(tag string, style *Style) NodeID {
	if style == nil {
		style = NewStyle()
	}
	id := t.alloc(node{kind: NodeElement, tag: tag, style: style})
	t.markDirty(id)
	return id
}

// NewText creates a detached text node. Its style is that of its parent when
// it is attached.
func (t *Tree) NewText(s string) NodeID {
	id := t.alloc(node{kind: NodeText, text: s})
	t.markDirty(id)
	return id
}

// SetRoot makes id the root element of the tree.
func (t *Tree) SetRoot(id NodeID) {
	t.root = id
	t.markDirty(id)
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
func (t *Tree) SetAttr(id NodeID, name, value string) {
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
			t.mark(id, dirtyAttrs)
			return
		}
	}
	n.attrs = append(n.attrs, Attr{name, value})
	t.mark(id, dirtyAttrs)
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
			return
		}
	}
	n.attrs = append(n.attrs, Attr{name, value})
	if !quiet {
		t.mark(id, dirtyAttrs)
	}
}

func (t *Tree) removeAttr(id NodeID, name string, quiet bool) {
	if !t.valid(id) || t.nodes[id].kind != NodeElement {
		return
	}
	n := &t.nodes[id]
	for i := range n.attrs {
		if n.attrs[i].Name == name {
			n.attrs = append(n.attrs[:i], n.attrs[i+1:]...)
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
	if old := t.nodes[id].style; old == st || (old != nil && styleEqual(old, st)) {
		return
	}
	t.nodes[id].style = st
	t.mark(id, dirtyStyle)
}

// SetText replaces a text node's data.
func (t *Tree) SetText(id NodeID, s string) {
	if !t.valid(id) || t.nodes[id].kind != NodeText || t.nodes[id].text == s {
		return
	}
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
	for a := parent; a != NoNode; a = t.nodes[a].parent {
		if a == child {
			return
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
	t.detach(child)
	c := &t.nodes[child]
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
		t.nodes[n] = node{removed: true}
		t.free = append(t.free, n)
	}
}

func (t *Tree) markDirty(id NodeID) { t.mark(id, 0) }

func (t *Tree) mark(id NodeID, bits uint8) {
	t.dirty = true
	t.gen++
	t.nodes[id].flags |= bits
	for p := t.nodes[id].parent; p != NoNode; p = t.nodes[p].parent {
		if t.nodes[p].flags&dirtySub != 0 {
			break
		}
		t.nodes[p].flags |= dirtySub
	}
}

func styleEqual(a, b *Style) bool { return styleEq(a, b) }
