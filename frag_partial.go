package onerender

// A query about one control (where its caret stands, how far its text is
// scrolled) needs only the fragments of that control, but the index of every
// node's fragments costs about the size of the page and is thrown away by each
// layout. So the fragments of a control and of its inner text are found by
// walking only the part of the fragment tree that can hold them: a fragment
// lies inside the fragments of its element's ancestors (its containing block is
// always one), so the walk skips every sibling that is not an ancestor.

// partIndex keeps the answers found for the current fragment tree.
type partIndex struct {
	ids   [4]NodeID
	frs   [4][]fragRect
	next  int
	steps int      // fragments the walks looked at since the index was dropped
	mark  []uint32 // per node: the stamp of the walk whose chain holds it
	stamp uint32
}

// dropIndex forgets the fragment index and everything found beside it: the
// fragments or their positions have changed.
func (p *Page) dropIndex() {
	p.indexed = false
	p.part.ids, p.part.frs, p.part.steps = [4]NodeID{}, [4][]fragRect{}, 0
}

// fragsOf returns the fragments of one node as fragIndex lists them. For the
// node of a form control, or its inner text, it does not build the index of the
// whole page.
func (p *Page) fragsOf(id NodeID) []fragRect {
	if p.indexed {
		if id < 0 || int(id) >= len(p.nodeFrags) {
			return nil
		}
		return p.nodeFrags[id]
	}
	if id <= 0 || int(id) >= len(p.tree.nodes) || p.root == nil || !(p.control(id) != nil || p.tree.nodes[id].synth) {
		if fi := p.fragIndex(); id >= 0 && int(id) < len(fi) {
			return fi[id]
		}
		return nil
	}
	pt := &p.part
	for i, k := range pt.ids {
		if k == id && pt.frs[i] != nil {
			return pt.frs[i]
		}
	}
	return p.remember(id, p.walkFor(id))
}

// walkFor makes the fragment list of a node the way indexFragments does,
// descending only into fragments of the node's ancestors and of no node.
func (p *Page) walkFor(id NodeID) []fragRect {
	t := p.tree
	n := len(t.nodes)
	pt := &p.part
	if len(pt.mark) < n {
		pt.mark = make([]uint32, n+n/4)
		pt.stamp = 0
	}
	pt.stamp++
	if pt.stamp == 0 {
		clear(pt.mark)
		pt.stamp = 1
	}
	for a, d := id, 0; a > 0 && int(a) < n && d <= n; a, d = t.nodes[a].parent, d+1 {
		pt.mark[a] = pt.stamp
	}
	var out []fragRect
	stack := append(p.idxStack[:0], idxFrame{p.root, 0, 0, identityAffine, 0, 0, 0})
	defer func() { clear(stack[:cap(stack)]); p.idxStack = stack[:0] }()
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		f := cur.f
		pt.steps += 1 + len(f.Children)
		x, y := cur.ox+f.X, cur.oy+f.Y
		mat := cur.mat
		if f.Box != nil && f.Kind == FragBox && f.Box.Style.Transform != "" {
			mat = mat.mul(boxTransform(f, x, y))
		}
		if f.Node == id {
			r := Rect{x, y, f.W, f.H}
			if f.Box != nil && f.Box.Kind == BoxBreak {
				r.X -= cur.cdx
			}
			out = append(out, fragRect{f: f, r: r, b: mat.bounds(r), text: f.Kind == FragText})
		}
		for i := len(f.Children) - 1; i >= 0; i-- {
			ch := f.Children[i]
			if ch.Node != NoNode && (int(ch.Node) >= n || pt.mark[ch.Node] != pt.stamp) {
				continue
			}
			p.linkFrag(f, ch)
			cdx := cur.cdx
			if ch.Kind == FragColumn {
				cdx += ch.X - f.Children[0].X
			}
			stack = append(stack, idxFrame{ch, x, y, mat, x + f.padL, f.contW, cdx})
		}
	}
	return out
}

// fragsOwn returns the fragments whose node is id, the ones fragIndex lists
// first for it, without the rectangles of the anonymous blocks around an inline
// box. A paint that asks about a few boxes of a large page does not build the
// index of all of it.
// Once the walks of a layout have looked at more fragments than the page has
// nodes, the index of the whole page is built instead and serves the rest.
func (p *Page) fragsOwn(id NodeID) []fragRect {
	if p.indexed || id <= 0 || int(id) >= len(p.tree.nodes) || p.root == nil || p.part.steps > len(p.tree.nodes) {
		if fi := p.fragIndex(); id >= 0 && int(id) < len(fi) {
			return fi[id]
		}
		return nil
	}
	pt := &p.part
	for i, k := range pt.ids {
		if k == id && pt.frs[i] != nil {
			return pt.frs[i]
		}
	}
	return p.remember(id, p.walkFor(id))
}

func (p *Page) remember(id NodeID, out []fragRect) []fragRect {
	pt := &p.part
	if out == nil {
		out = []fragRect{}
	}
	i := pt.next
	pt.next = (i + 1) % len(pt.ids)
	pt.ids[i], pt.frs[i] = id, out
	return out
}
