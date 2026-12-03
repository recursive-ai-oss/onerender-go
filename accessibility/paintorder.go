package accessibility

import (
	"sort"

	"recursiveai.org/go/onerender"
)

// establishesStackingContext follows CSS 2.2 section 9.9.1 with the triggers
// of CSS Transforms 1, Compositing 1, Filter Effects 1 and Masking 1, and
// the rule that a flex or grid item with a z-index makes one (CSS Flexbox 1
// section 4.3, CSS Grid 1 section 6.2).
func establishesStackingContext(st, parent *onerender.Style, root bool) bool {
	if st == nil {
		return false
	}
	if root || st.Position == onerender.PositionFixed || st.Position == onerender.PositionSticky {
		return true
	}
	if st.ZIndexSet && (st.Position != onerender.PositionStatic ||
		parent != nil && (parent.Display == onerender.DisplayFlex || parent.Display == onerender.DisplayInlineFlex ||
			parent.Display == onerender.DisplayGrid || parent.Display == onerender.DisplayInlineGrid)) {
		return true
	}
	if st.Opacity < 1 || st.Transform != "" || st.Isolation || st.ClipPath != "" || st.ContainsFixed {
		return true
	}
	p := &st.Paint
	return len(p.Filter) > 0 || len(p.Backdrop) > 0 || len(p.Masks) > 0 || p.Blend != onerender.BlendNormal
}

// forms a layer: a positioned box, a stacking context, or a box that clips.
func formsLayer(st *onerender.Style, sc bool) bool {
	return sc || st.Position != onerender.PositionStatic ||
		st.OverflowX != onerender.OverflowVisible || st.OverflowY != onerender.OverflowVisible
}

// paintFacts sets PaintOrder and Stacking.
//
// A layer is any positioned box, stacking context, or box that clips. Boxes
// of one layer paint together and share a number; layers are numbered from 2
// in the order the painter first paints something of theirs, and the root
// element's layer is 1. A layer that paints nothing shares its parent
// layer's number.
func (b *builder) paintFacts() {
	n := len(b.nodes)
	if n == 0 {
		return
	}
	layer := make([]int, n)
	for i := range b.nodes {
		nd := &b.nodes[i]
		layer[i] = 0
		if i > 0 {
			layer[i] = layer[nd.Parent]
		}
		if nd.Kind == KindText {
			continue
		}
		st := b.t.Style(nd.ID)
		if st == nil {
			continue
		}
		var parent *onerender.Style
		if nd.Parent >= 0 {
			parent = b.t.Style(b.nodes[nd.Parent].ID)
		}
		sc := establishesStackingContext(st, parent, i == 0)
		nd.Stacking = sc && nd.HasBox
		if i > 0 && formsLayer(st, sc) {
			layer[i] = i
		}
	}
	first := make([]int, n)
	for i := range first {
		first[i] = -1
	}
	items := b.l.Items()
	for k := range items {
		it := &items[k]
		if it.Kind.IsPop() || it.Node == onerender.NoNode {
			continue
		}
		o := b.ownerIndex(it.Node)
		if o < 0 {
			continue
		}
		if ly := layer[o]; first[ly] < 0 {
			first[ly] = k
		}
	}
	var ranked []int
	for i := 1; i < n; i++ {
		if layer[i] == i && first[i] >= 0 {
			ranked = append(ranked, i)
		}
	}
	sort.Slice(ranked, func(x, y int) bool { return first[ranked[x]] < first[ranked[y]] })
	number := make([]int, n)
	number[0] = 1
	for r, ly := range ranked {
		number[ly] = r + 2
	}
	for i := 1; i < n; i++ {
		if layer[i] == i && first[i] < 0 {
			number[i] = number[layer[b.nodes[i].Parent]]
		}
	}
	for i := range b.nodes {
		nd := &b.nodes[i]
		if nd.HasBox {
			nd.PaintOrder = number[layer[i]]
		}
	}
}
