package accessibility

import (
	"fmt"
	onehtmla11y "recursiveai.org/go/onehtml/accessibility"

	"recursiveai.org/go/onerender"
)

type builder struct {
	p     *onerender.Page
	t     *onerender.Tree
	l     *onerender.DisplayList
	o     *Options
	nodes []Node
	// index maps a styled node to its index in nodes plus one.
	index []int32
	// ax is the accessibility tree of the page's document when the caller
	// keeps one; the live region facts build their own when it is nil.
	ax *onehtmla11y.AXTree
}

// collect walks the styled tree in document order with an explicit stack, so
// a deep document costs no recursion.
func (b *builder) collect() error {
	root := b.t.Root()
	if b.t.Kind(root) != onerender.NodeElement {
		return nil
	}
	b.index = make([]int32, b.t.Len()+1)
	type frame struct {
		id     onerender.NodeID
		parent int
	}
	stack := []frame{{root, -1}}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if b.t.IsSynthetic(f.id) {
			continue
		}
		if len(b.nodes) >= b.o.MaxNodes {
			return fmt.Errorf("%w: more than %d nodes", ErrLimit, b.o.MaxNodes)
		}
		n := Node{ID: f.id, Parent: f.parent}
		switch b.t.Kind(f.id) {
		case onerender.NodeText:
			n.Kind = KindText
			n.Text = b.t.Text(f.id)
		case onerender.NodeElement:
			n.Kind = KindElement
			n.Tag = b.t.Tag(f.id)
			if b.t.PseudoKind(f.id) != onerender.PseudoNone {
				n.Kind = KindPseudo
			}
		default:
			continue
		}
		idx := len(b.nodes)
		if int(f.id) < len(b.index) {
			b.index[f.id] = int32(idx + 1)
		}
		if n.Kind != KindText {
			if r, ok := b.p.BoundingClientRect(f.id); ok {
				n.HasBox, n.Box = true, r
			}
		}
		if n.Kind != KindPseudo {
			n.Editable = b.p.Editable(f.id)
			n.EditingHost = n.Editable && b.p.EditingHost(f.id) == f.id
		}
		b.nodes = append(b.nodes, n)
		for c := b.t.LastChild(f.id); c != onerender.NoNode; c = b.t.PrevSibling(c) {
			stack = append(stack, frame{c, idx})
		}
	}
	return nil
}

// ownerIndex returns the index of the facts node a styled node belongs to:
// itself, or the nearest ancestor that has one. -1 when none does.
func (b *builder) ownerIndex(id onerender.NodeID) int {
	for hops := 0; id != onerender.NoNode && hops < 64; hops++ {
		if int(id) < len(b.index) && b.index[id] > 0 {
			return int(b.index[id]) - 1
		}
		id = b.t.Parent(id)
	}
	return -1
}

// styles serializes the requested computed properties of every node with a
// box.
func (b *builder) styles() {
	if len(b.o.Styles) == 0 {
		return
	}
	for i := range b.nodes {
		n := &b.nodes[i]
		if n.Kind != KindElement || !n.HasBox {
			continue
		}
		n.Styles = make(map[string]string, len(b.o.Styles))
		for _, name := range b.o.Styles {
			if v, ok := b.p.ResolvedValue(n.ID, "", name); ok {
				n.Styles[name] = v
			}
		}
	}
}

// caret marks the node that holds the focus end of the selection of a focused
// editing host, and the anchor of a selection that is not collapsed.
func (b *builder) caret() {
	if !b.p.Editable(b.p.Focused()) {
		return
	}
	a, f, ok := b.p.Selection()
	if !ok || !b.p.Editable(f.Node) {
		return
	}
	i := b.ownerIndex(f.Node)
	if i < 0 || b.nodes[i].ID != f.Node {
		return
	}
	n := &b.nodes[i]
	n.HasCaret, n.CaretOffset = true, f.Offset
	if a != f {
		n.HasSelectionAnchor, n.SelectionAnchorNode, n.SelectionAnchor = true, a.Node, a.Offset
	}
}
