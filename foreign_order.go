package onerender

// The HTML of a foreignObject paints in the document order of the svg's
// shapes (SVG 2 section 'Painting order'). The drawing of the svg is one
// item, so it is cut where foreignObject elements stand: into pieces that
// each hold some of the svg's children, drawn before and after the objects in
// between. The cut is made at the svg's own children, so an object inside a
// group is above the other shapes of that group, and a shape in a later child
// is above the object.

// svgCuts says in which piece of a cut svg every child of the root lies.
type svgCuts struct {
	// piece maps a child of the svg element to its piece, counted from 0.
	piece map[NodeID]int32
	// pieces is the number of pieces, one more than there are children that
	// hold a foreignObject.
	pieces int32
	// object maps a foreignObject element to the piece drawn just before it.
	object map[NodeID]int32
	// used says whether a piece holds anything to draw.
	used []bool
	// lead maps the first foreignObject of each child that holds some to
	// the piece to draw just ahead of it (pieces 1 and up; piece 0 is drawn
	// by the svg's own paint op).
	lead map[NodeID]int32
	// last is the last foreignObject, after which the last piece is drawn
	// when it has anything to draw (zero when it has not).
	last NodeID
	tail int32
}

// svgCutsOf computes the pieces of the svg element whose box is b. It returns
// nil when the svg has no foreignObject to draw.
func (p *Page) svgCutsOf(b *Box) *svgCuts {
	fobjs := b.cd().fobjs
	if len(fobjs) == 0 || b.Node == NoNode {
		return nil
	}
	t := p.tree
	svg := b.Node
	topOf := func(n NodeID) NodeID {
		for i := 0; n != NoNode && i < 1<<12; i++ {
			par := t.nodes[n].parent
			if par == svg {
				return n
			}
			n = par
		}
		return NoNode
	}
	holds := make(map[NodeID]bool, len(fobjs))
	for _, fb := range fobjs {
		if fb.Node != NoNode && t.valid(fb.Node) {
			if top := topOf(fb.Node); top != NoNode {
				holds[top] = true
			}
		}
	}
	if len(holds) == 0 {
		return nil
	}
	c := &svgCuts{piece: map[NodeID]int32{}, object: make(map[NodeID]int32, len(fobjs)), lead: map[NodeID]int32{}}
	var cur int32
	for n, k := t.nodes[svg].first, 0; n != NoNode && k < 1<<16; n, k = t.nodes[n].next, k+1 {
		c.piece[n] = cur
		if holds[n] {
			cur++
		}
	}
	c.pieces = cur + 1
	c.used = make([]bool, c.pieces)
	for n, pc := range c.piece {
		if t.nodes[n].kind == NodeElement && !svgCutAlways(t.nodes[n].tag) && t.nodes[n].tag != "foreignobject" {
			c.used[pc] = true
		}
	}
	seen := make(map[NodeID]bool, len(holds))
	for _, fb := range fobjs {
		if fb.Node != NoNode && t.valid(fb.Node) {
			if top := topOf(fb.Node); top != NoNode {
				k := c.piece[top]
				c.object[fb.Node] = k
				if !seen[top] && k >= 1 && c.used[k] {
					c.lead[fb.Node] = k
				}
				seen[top] = true
				c.last = fb.Node
			}
		}
	}
	c.tail = -1
	if c.pieces >= 2 && c.used[c.pieces-1] {
		c.tail = c.pieces - 1
	}
	return c
}

// svgCutAlways lists the elements that draw nothing themselves but that the
// others refer to; every piece of a cut drawing carries them.
func svgCutAlways(tag string) bool {
	switch tag {
	case "defs", "symbol", "clippath", "mask", "marker", "pattern", "filter", "lineargradient",
		"radialgradient", "title", "desc", "metadata", "style", "script":
		return true
	}
	return false
}

// keepPiece returns the filter of svgMarkupKept for piece k.
func (c *svgCuts) keepPiece(t *Tree, k int32) func(NodeID) bool {
	return func(top NodeID) bool {
		if t.nodes[top].kind != NodeElement || svgCutAlways(t.nodes[top].tag) {
			return true
		}
		return c.piece[top] == k
	}
}

// pieceOf returns the piece of the svg element svg that holds node n, which
// lies below it; -1 when n does not.
func (c *svgCuts) pieceOf(t *Tree, svg, n NodeID) int32 {
	for i := 0; n != NoNode && i < 1<<12; i++ {
		par := t.nodes[n].parent
		if par == svg {
			if k, ok := c.piece[n]; ok {
				return k
			}
			return -1
		}
		n = par
	}
	return -1
}

// afterObject reports whether the fragment c of a shape of an svg box holding
// foreignObject elements lies in a piece that is drawn after one of them, so
// that it is above the object for the pointer.
func (w *hitWalk) afterObject(c *Fragment) bool {
	par := c.parent
	if c.Kind != FragBox || par == nil || par.Box == nil || c.Box == nil || c.Box.cd().fobj || len(par.Box.cd().fobjs) == 0 {
		return false
	}
	cuts, ok := w.cuts[par.Box]
	if !ok {
		if w.cuts == nil {
			w.cuts = map[*Box]*svgCuts{}
		}
		cuts = w.p.svgCutsOf(par.Box)
		w.cuts[par.Box] = cuts
	}
	return cuts != nil && c.Node != NoNode && w.p.tree.valid(c.Node) && cuts.pieceOf(w.p.tree, par.Node, c.Node) >= 1
}
