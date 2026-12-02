package onerender

import (
	"math"
	"sort"
)

// hit testing (CSS 2.2 section 9.9.1 and Appendix E; CSS UI 4 pointer-events;
// CSS Transforms 1 section 4).

type affine [6]float64 // a b c d e f: x' = a*x + c*y + e, y' = b*x + d*y + f

var identityAffine = affine{1, 0, 0, 1, 0, 0}

func (m affine) mul(n affine) affine { // m * n: apply n first, then m
	return affine{
		m[0]*n[0] + m[2]*n[1], m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3], m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4], m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

func (m affine) invert() (affine, bool) {
	det := m[0]*m[3] - m[1]*m[2]
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return affine{}, false
	}
	id := 1 / det
	return affine{
		m[3] * id, -m[1] * id, -m[2] * id, m[0] * id,
		(m[2]*m[5] - m[3]*m[4]) * id, (m[1]*m[4] - m[0]*m[5]) * id,
	}, true
}

func (m affine) apply(x, y float64) (float64, float64) {
	return m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5]
}

type hitClip struct {
	r   Rect
	rad [4][2]float64
	inv affine // from the page to the space r lives in
}

type hitItem struct {
	node  NodeID
	r     Rect
	rad   [4][2]float64
	inv   affine
	clips []int // indexes into hitList.clips
	skip  bool
}

type hitList struct {
	items []hitItem
	clips []hitClip
}

type scEntry struct {
	f      *Fragment
	ox, oy float64 // abs origin of f's parent in the context's local space
	z      int
	order  int
	clips  []int
}

// hitWalk carries state of one traversal.
type hitWalk struct {
	p     *Page
	list  hitList
	depth int
}

// SetScroll sets the viewport's scroll offset used by hit testing. Fixed
// positioned boxes stay where the viewport shows them.
func (p *Page) SetScroll(x, y float64) { p.scrollX, p.scrollY = x, y }

// ElementFromPoint returns the element under a point given in viewport
// coordinates, as document.elementFromPoint does: the topmost box in paint
// order that covers the point (CSS 2.2 section 9.9.1), honouring
// pointer-events, visibility, overflow clips, transforms and rounded
// corners. A point over the canvas that no box covers answers the root
// element. It returns NoNode for points outside the viewport.
func (p *Page) ElementFromPoint(x, y float64) NodeID {
	ids := p.ElementsFromPoint(x, y)
	if len(ids) == 0 {
		return NoNode
	}
	return ids[0]
}

// ElementsFromPoint returns every element under a point in viewport
// coordinates, topmost first, ending with the root element.
func (p *Page) ElementsFromPoint(x, y float64) []NodeID {
	if p.root == nil || x < 0 || y < 0 || x >= p.opts.Width || y >= p.opts.Height {
		return nil
	}
	w := &hitWalk{p: p}
	w.buildContext(p.root, 0, 0, identityAffine, nil, &w.list.items)
	gx, gy := x+p.scrollX, y+p.scrollY
	var out []NodeID
	seen := map[NodeID]bool{}
	for i := len(w.list.items) - 1; i >= 0; i-- {
		it := &w.list.items[i]
		if it.skip || seen[it.node] || it.node == NoNode {
			continue
		}
		if w.hits(it, gx, gy) {
			seen[it.node] = true
			out = append(out, it.node)
		}
	}
	if root := p.tree.root; root != NoNode && !seen[root] {
		out = append(out, root)
	}
	return out
}

// Tag returns the lower-case tag name of an element node.
func (p *Page) Tag(id NodeID) string { return p.tree.Tag(id) }

func (w *hitWalk) hits(it *hitItem, x, y float64) bool {
	for _, ci := range it.clips {
		c := &w.list.clips[ci]
		lx, ly := c.inv.apply(x, y)
		if !inRoundedRect(c.r, c.rad, lx, ly) {
			return false
		}
	}
	lx, ly := it.inv.apply(x, y)
	return inRoundedRect(it.r, it.rad, lx, ly)
}

func inRoundedRect(r Rect, rad [4][2]float64, x, y float64) bool {
	if x < r.X || y < r.Y || x >= r.X+r.W || y >= r.Y+r.H {
		return false
	}
	// corners: tl, tr, br, bl
	type corner struct {
		cx, cy, rx, ry float64
		in             bool
	}
	cs := [4]corner{
		{r.X + rad[0][0], r.Y + rad[0][1], rad[0][0], rad[0][1], x < r.X+rad[0][0] && y < r.Y+rad[0][1]},
		{r.X + r.W - rad[1][0], r.Y + rad[1][1], rad[1][0], rad[1][1], x > r.X+r.W-rad[1][0] && y < r.Y+rad[1][1]},
		{r.X + r.W - rad[2][0], r.Y + r.H - rad[2][1], rad[2][0], rad[2][1], x > r.X+r.W-rad[2][0] && y > r.Y+r.H-rad[2][1]},
		{r.X + rad[3][0], r.Y + r.H - rad[3][1], rad[3][0], rad[3][1], x < r.X+rad[3][0] && y > r.Y+r.H-rad[3][1]},
	}
	for _, c := range cs {
		if c.in && c.rx > 0 && c.ry > 0 {
			dx, dy := (x-c.cx)/c.rx, (y-c.cy)/c.ry
			if dx*dx+dy*dy > 1 {
				return false
			}
		}
	}
	return true
}

// establishesStackingContext reports whether an element makes a stacking
// context (CSS 2.2 section 9.9.1; Compositing 1; Transforms 1).
func establishesStackingContext(st *Style, isRoot bool) bool {
	if isRoot {
		return true
	}
	if st.Position == PositionFixed || st.Position == PositionSticky {
		return true
	}
	if st.Position != PositionStatic && st.ZIndexSet {
		return true
	}
	if st.Opacity < 1 || st.Transform != "" || st.Isolation || st.ClipPath != "" {
		return true
	}
	return false
}

func (w *hitWalk) radii(f *Fragment) [4][2]float64 {
	var rad [4][2]float64
	st := f.Box.Style
	any := false
	for i := range rad {
		rx := st.BorderRadius[i][0].Resolve(f.W)
		ry := st.BorderRadius[i][1].Resolve(f.H)
		if rx > 0 && ry > 0 {
			rad[i] = [2]float64{rx, ry}
			any = true
		}
	}
	if !any {
		return rad
	}
	// scale down when adjacent radii overflow (CSS Backgrounds 3 section 5.5)
	fscale := 1.0
	sum := func(a, b, l float64) {
		if a+b > l && a+b > 0 {
			if s := l / (a + b); s < fscale {
				fscale = s
			}
		}
	}
	sum(rad[0][0], rad[1][0], f.W)
	sum(rad[3][0], rad[2][0], f.W)
	sum(rad[0][1], rad[3][1], f.H)
	sum(rad[1][1], rad[2][1], f.H)
	if fscale < 1 {
		for i := range rad {
			rad[i][0] *= fscale
			rad[i][1] *= fscale
		}
	}
	return rad
}

// buildContext appends to dst the hit items of the stacking context rooted
// at f in paint order (CSS 2.2 Appendix E): the box itself, negative z-index
// contexts, in-flow blocks, floats, inline content, then z-index 0/auto and
// positive contexts. (ox, oy) is the origin of f's parent in the space
// mat maps to the page.
func (w *hitWalk) buildContext(f *Fragment, ox, oy float64, mat affine, clips []int, dst *[]hitItem) {
	if w.depth > 256 {
		return
	}
	w.depth++
	defer func() { w.depth-- }()
	x, y := ox+f.X, oy+f.Y
	isRoot := f == w.p.root
	if f.Box != nil && f.Kind == FragBox && f.Box.Style.Position == PositionFixed && !isRoot {
		// a fixed box sits where the viewport shows it, whatever the scroll
		mat = mat.mul(affine{1, 0, 0, 1, w.p.scrollX, w.p.scrollY})
	}
	if f.Box != nil && f.Kind == FragBox && f.Box.Style.Transform != "" && !isRoot {
		mat = mat.mul(w.transformFor(f, x, y))
	}
	inv, ok := mat.invert()
	if !ok {
		return // a singular transform has no hit area
	}
	var neg, zero, pos []scEntry
	var blocks, floats, inlines []hitItem
	order := 0
	mk := func(node NodeID, r Rect, rad [4][2]float64, cl []int, skip bool) hitItem {
		return hitItem{node: node, r: r, rad: rad, inv: inv, clips: cl, skip: skip}
	}
	skipOf := func(st *Style) bool { return st.Pointer == PointerNone || st.Visible != VisibilityVisible }
	*dst = append(*dst, mk(f.Node, Rect{x, y, f.W, f.H}, w.radii(f), clips, f.Box != nil && skipOf(f.Box.Style)))
	ownClips := clips
	if f.Box != nil && clipsContent(f.Box.Style) && !isRoot {
		ownClips = w.addClip(f, x, y, inv, clips)
	}
	type frame struct {
		f     *Fragment
		x, y  float64
		clips []int
	}
	var stack []frame
	push := func(p *Fragment, px, py float64, cl []int) {
		for i := len(p.Children) - 1; i >= 0; i-- {
			stack = append(stack, frame{p.Children[i], px, py, cl})
		}
	}
	push(f, x, y, ownClips)
	for len(stack) > 0 {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		c := fr.f
		cx, cy := fr.x+c.X, fr.y+c.Y
		order++
		switch c.Kind {
		case FragLine:
			push(c, cx, cy, fr.clips)
			continue
		case FragText:
			if par := w.p.tree.Parent(c.Node); par != NoNode {
				skip := false
				if st := w.p.tree.Style(par); st != nil {
					skip = skipOf(st)
				}
				inlines = append(inlines, mk(par, Rect{cx, cy, c.W, c.H}, [4][2]float64{}, fr.clips, skip))
			}
			continue
		}
		cb := c.Box
		if cb == nil {
			continue
		}
		st := cb.Style
		sc := establishesStackingContext(st, false)
		if sc || st.Position != PositionStatic {
			e := scEntry{f: c, ox: fr.x, oy: fr.y, z: st.ZIndex, order: order, clips: fr.clips}
			if !st.ZIndexSet || !sc {
				e.z = 0
			}
			switch {
			case e.z < 0:
				neg = append(neg, e)
			case e.z > 0:
				pos = append(pos, e)
			default:
				zero = append(zero, e)
			}
			continue
		}
		if c.Kind == FragBox && (cb.Style.Float != FloatNone || cb.Atomic) {
			var sub []hitItem
			w.buildContext(c, fr.x, fr.y, mat, fr.clips, &sub)
			if cb.Atomic {
				inlines = append(inlines, sub...)
			} else {
				floats = append(floats, sub...)
			}
			continue
		}
		if c.Kind == FragInline {
			inlines = append(inlines, mk(c.Node, Rect{cx, cy, c.W, c.H}, [4][2]float64{}, fr.clips, skipOf(st)))
			push(c, cx, cy, fr.clips)
			continue
		}
		blocks = append(blocks, mk(c.Node, Rect{cx, cy, c.W, c.H}, w.radii(c), fr.clips, skipOf(st)))
		cc := fr.clips
		if clipsContent(st) {
			cc = w.addClip(c, cx, cy, inv, fr.clips)
		}
		push(c, cx, cy, cc)
	}
	sortSC := func(a []scEntry) {
		sort.SliceStable(a, func(i, j int) bool {
			if a[i].z != a[j].z {
				return a[i].z < a[j].z
			}
			return a[i].order < a[j].order
		})
	}
	sortSC(neg)
	sortSC(zero)
	sortSC(pos)
	for _, e := range neg {
		w.buildContext(e.f, e.ox, e.oy, mat, e.clips, dst)
	}
	*dst = append(*dst, blocks...)
	*dst = append(*dst, floats...)
	*dst = append(*dst, inlines...)
	for _, e := range zero {
		w.buildContext(e.f, e.ox, e.oy, mat, e.clips, dst)
	}
	for _, e := range pos {
		w.buildContext(e.f, e.ox, e.oy, mat, e.clips, dst)
	}
}

func clipsContent(st *Style) bool {
	return st.OverflowX != OverflowVisible || st.OverflowY != OverflowVisible
}

// addClip adds the padding box of a clipping box (overflow other than
// visible) to the clip list and returns the extended chain.
func (w *hitWalk) addClip(f *Fragment, x, y float64, inv affine, chain []int) []int {
	st := f.Box.Style
	r := Rect{x + borderUsed(st, Left), y + borderUsed(st, Top), f.W - borderUsed(st, Left) - borderUsed(st, Right), f.H - borderUsed(st, Top) - borderUsed(st, Bottom)}
	if st.OverflowX == OverflowVisible {
		r.X, r.W = -1e9, 2e9
	}
	if st.OverflowY == OverflowVisible {
		r.Y, r.H = -1e9, 2e9
	}
	w.list.clips = append(w.list.clips, hitClip{r: r, rad: w.radii(f), inv: inv})
	out := make([]int, len(chain)+1)
	copy(out, chain)
	out[len(chain)] = len(w.list.clips) - 1
	return out
}

// transformFor returns the matrix of a box's transform about its
// transform-origin, in the space of the box's context.
func (w *hitWalk) transformFor(f *Fragment, x, y float64) affine {
	st := f.Box.Style
	m, ok := parseTransform(st.Transform, f.W, f.H)
	if !ok {
		return identityAffine
	}
	ox := st.TransformOrigin[0].Resolve(f.W)
	oy := st.TransformOrigin[1].Resolve(f.H)
	t1 := affine{1, 0, 0, 1, x + ox, y + oy}
	t2 := affine{1, 0, 0, 1, -(x + ox), -(y + oy)}
	return t1.mul(m).mul(t2)
}

// Caret is a caret position: a point in a text node, or just an element.
type Caret struct {
	// Element is the element the position is in (the text node's parent for
	// InText).
	Element NodeID
	// InText is true when the position is inside a text node.
	InText bool
	// Text is the text node and Offset the UTF-16 offset into its data.
	Text   NodeID
	Offset int
}

// CaretFromPoint is document.caretPositionFromPoint for a point in viewport
// coordinates. ok is false for a point outside the viewport.
func (p *Page) CaretFromPoint(x, y float64) (Caret, bool) {
	el := p.ElementFromPoint(x, y)
	if el == NoNode {
		return Caret{}, false
	}
	return Caret{Element: el}, true
}
