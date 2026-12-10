package onerender

import (
	"context"
	"strings"
)

// Painting a view transition (CSS View Transitions 1 section 3.6). While one
// runs, the page's own painting is replaced by the ::view-transition tree:
// for each captured name a group, holding an image pair of the old state
// (frozen at the start) and the new state (live), placed by the group's
// animated transform and size. The old and new images are the items the page
// painted for the name's element and its descendants; the root's images are
// everything that no other name claims.

// vtSnapshot is a painted page and the name each item belongs to.
type vtSnapshot struct {
	list  *DisplayList
	owner []int32 // per item: index into names, 0 for the root and unclaimed items
	names map[string]int32
}

// Item id parts of the transition's own scopes.
const (
	partVTGroup = 400
	partVTPair  = 401
	partVTImage = 402
	partVTClip  = 403
)

// vtPlain paints the page as a page without a transition would.
func (p *Page) vtPlain(ctx context.Context, l *DisplayList, opts PaintOptions) error {
	p.vtBypass = true
	err := p.PaintContext(ctx, l, opts)
	p.vtBypass = false
	return err
}

// vtOwners names, for each item of l, the capture it belongs to: the
// innermost named element at or above the element the item was painted for.
func (p *Page) vtOwners(l *DisplayList, claim map[NodeID]int32) []int32 {
	out := make([]int32, l.Len())
	memo := make(map[NodeID]int32, len(claim)+8)
	for i := range out {
		n := l.items[i].Node
		var path [64]NodeID
		np := 0
		got := int32(0)
		for cur := n; cur != NoNode; cur = p.tree.Parent(cur) {
			if v, ok := memo[cur]; ok {
				got = v
				break
			}
			if v, ok := claim[cur]; ok {
				got = v
				memo[cur] = v
				break
			}
			if np == len(path) {
				break
			}
			path[np] = cur
			np++
		}
		for _, c := range path[:np] {
			memo[c] = got
		}
		out[i] = got
	}
	return out
}

// vtTakeSnapshot paints the page and records which name each item belongs to.
func (p *Page) vtTakeSnapshot(caps []vtCapt) *vtSnapshot {
	s := &vtSnapshot{list: NewDisplayList(), names: map[string]int32{}}
	claim := map[NodeID]int32{}
	for i, c := range caps {
		s.names[c.name] = int32(i)
		if i > 0 || c.id != p.tree.root {
			claim[c.id] = int32(i)
		}
	}
	if p.vtPlain(context.Background(), s.list, PaintOptions{}) != nil {
		return nil
	}
	delete(claim, p.tree.root)
	s.owner = p.vtOwners(s.list, claim)
	return s
}

// paintViewTransition paints the running transition into l. It reports false
// when no transition runs and the page paints itself.
func (p *Page) paintViewTransition(ctx context.Context, l *DisplayList, opts PaintOptions) (bool, error) {
	if p.vtBypass || p.vt == nil {
		return false, nil
	}
	p.vtAdvance()
	vt := p.vt
	if vt == nil || vt.state != ViewTransitionRunning {
		return false, nil
	}
	now := NewDisplayList()
	if err := p.vtPlain(ctx, now, opts); err != nil {
		l.Clear()
		return true, err
	}
	claim := map[NodeID]int32{}
	idx := map[string]int32{}
	for i, n := range vt.names {
		idx[n.name] = int32(i)
		if n.new != nil && n.newID != p.tree.root {
			claim[n.newID] = int32(i)
		}
	}
	newOwner := p.vtOwners(now, claim)
	l.Clear()
	keep := make([]bool, 0)
	for i, n := range vt.names {
		gx, gy, gw, _ := vt.groupGeom(n)
		sid := func(part uint16, sub int) ItemID { return MakeItemID(uint32(i)+1, part, uint16(sub)) }
		if l.PushTransform(sid(partVTGroup, 0), Matrix{1, 0, 0, 1, gx, gy}) != nil {
			break
		}
		_ = l.PushGroup(sid(partVTPair, 0), 1, BlendNormal)
		for k, st := range [2]struct {
			kind int
			r    *vtRect
		}{{vtOld, n.old}, {vtNew, n.new}} {
			if st.r == nil {
				continue
			}
			var src *DisplayList
			var owner []int32
			var want int32
			if st.kind == vtOld {
				if vt.snap == nil {
					continue
				}
				src, owner = vt.snap.list, vt.snap.owner
				w, ok := vt.snap.names[n.name]
				if !ok {
					continue
				}
				want = w
			} else {
				src, owner, want = now, newOwner, int32(i)
			}
			keep = keep[:0]
			for j := range owner {
				// The root claims every item no other name does.
				keep = append(keep, owner[j] == want)
			}
			op := 1.0
			if v, ok := vt.value(n, st.kind, "opacity"); ok {
				op, _ = parseNum(v)
			}
			blend := BlendNormal
			if v, ok := vt.value(n, st.kind, "mix-blend-mode"); ok && strings.HasPrefix(v, "plus") {
				blend = BlendPlusLighter
			}
			_ = l.PushGroup(sid(partVTImage, k*2), op, blend)
			sc := 1.0
			if st.r.w > 0 && gw > 0 {
				sc = gw / st.r.w
			}
			_ = l.PushTransform(sid(partVTImage, k*2+1), Matrix{sc, 0, 0, sc, -st.r.x * sc, -st.r.y * sc})
			l.replaySubset(src, keep, ItemID(uint64(i+1)<<48|uint64(k+1)<<44))
			_ = l.PopTransform()
			_ = l.PopGroup()
		}
		_ = l.PopGroup()
		_ = l.PopTransform()
	}
	return true, l.settleErr()
}

// groupGeom is the position and size of a name's group at the page time.
func (vt *ViewTransition) groupGeom(n *vtName) (x, y, w, h float64) {
	cur := n.new
	if cur == nil {
		cur = n.old
	}
	x, y, w, h = cur.x, cur.y, cur.w, cur.h
	if v, ok := vt.groupValue(n, "transform"); ok {
		if f := matrixNums(v); len(f) == 6 {
			x, y = f[4], f[5]
		}
	}
	if v, ok := vt.groupValue(n, "width"); ok {
		w, _ = parseLenPx(v)
	}
	if v, ok := vt.groupValue(n, "height"); ok {
		h, _ = parseLenPx(v)
	}
	return
}

// matrixNums reads the six numbers of "matrix(a, b, c, d, e, f)".
func matrixNums(s string) []float64 {
	s = trimSpace(s)
	if !strings.HasPrefix(s, "matrix(") || !strings.HasSuffix(s, ")") {
		return nil
	}
	var out []float64
	for _, f := range strings.Split(s[len("matrix("):len(s)-1], ",") {
		v, ok := parseNum(trimSpace(f))
		if !ok {
			return nil
		}
		out = append(out, v)
	}
	return out
}
