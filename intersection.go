package onerender

import (
	"math"
	"sort"
	"strconv"
)

// IntersectionOptions are the options of an observer as [Page.Intersection]
// reads them (Intersection Observer 1, IntersectionObserverInit).
type IntersectionOptions struct {
	// Root is the element the target is measured against, which must be an
	// ancestor of the target; NoNode, the zero value, is the viewport.
	Root NodeID
	// RootMargin grows (or, negative, shrinks) the root's rectangle as a CSS
	// margin does: one to four lengths in px or percent, percentages of the
	// root's width for left and right and of its height for top and bottom.
	// The empty string is "0px".
	RootMargin string
	// Thresholds are the ratios the observer reports crossings of. They are
	// sorted on use; none means {0}. A value outside 0..1 is an error.
	Thresholds []float64
}

// Intersection is what an observer reports about a target.
type Intersection struct {
	// IsIntersecting is true when the target's box and the root's rectangle
	// share an area or touch (a zero-sized overlap counts).
	IsIntersecting bool
	// Ratio is the intersection area over the target's area: 1 for a target
	// with no area that intersects, 0 when it does not.
	Ratio float64
	// ThresholdIndex is the index of the first threshold above Ratio, or the
	// number of thresholds when none is.
	ThresholdIndex int
	// IntersectionRect is the target's box cut by the clipping boxes between
	// it and the root and by the root's rectangle, in viewport px; it is zero
	// when nothing intersects.
	IntersectionRect Rect
	// TargetRect is the target's border box (getBoundingClientRect).
	TargetRect Rect
	// RootBounds is the root's rectangle with RootMargin applied: the
	// viewport or the root element's content area.
	RootBounds Rect
}

// ErrRootMargin is returned for a RootMargin that is not one to four lengths
// in px or percent.
var ErrRootMargin error = argError("onerender: invalid rootMargin")

// ErrThreshold is returned for a threshold outside 0..1 or not a number.
var ErrThreshold error = argError("onerender: threshold outside 0..1")

// Intersection computes what an IntersectionObserver with the options would
// report first about target (Intersection Observer 1, section 3.2.7): the
// target's box is cut by every ancestor that clips it, innermost first, and
// then by the root's rectangle. The page's current layout and scroll offsets
// are used. A target that is not an element with a box, or a Root that is not
// an ancestor of it, reports no intersection and zero rectangles besides
// RootBounds.
func (p *Page) Intersection(target NodeID, o IntersectionOptions) (Intersection, error) {
	var out Intersection
	th := []float64{0}
	if len(o.Thresholds) > 0 {
		th = append([]float64(nil), o.Thresholds...)
		for _, t := range th {
			if !(t >= 0 && t <= 1) {
				return out, ErrThreshold
			}
		}
		sort.Float64s(th)
	}
	var m [4]rootMargin
	if o.RootMargin != "" {
		var ok bool
		if m, ok = parseRootMargin(o.RootMargin); !ok {
			return out, ErrRootMargin
		}
	}
	p.Layout()
	rootRect, hasRoot := p.rootRectangle(o.Root)
	if hasRoot {
		out.RootBounds = growRect(rootRect, m)
	}
	tr, ok := Rect{}, false
	if p.tree.valid(target) && p.tree.Kind(target) == NodeElement {
		tr, ok = p.BoundingClientRect(target)
	}
	out.TargetRect = tr
	out.ThresholdIndex = sort.Search(len(th), func(i int) bool { return th[i] > 0 })
	if !ok || !hasRoot {
		return out, nil
	}
	ir, hit := p.clipToRoot(target, tr, o.Root, out.RootBounds)
	if hit {
		out.IsIntersecting = true
		out.IntersectionRect = ir
		area := tr.W * tr.H
		switch {
		case area > 0:
			out.Ratio = ir.W * ir.H / area
		default:
			out.Ratio = 1
		}
	}
	out.ThresholdIndex = sort.Search(len(th), func(i int) bool { return th[i] > out.Ratio })
	return out, nil
}

// rootRectangle is the rectangle the root offers before the margin: the
// viewport (less classic scroll bars) or an element's content area.
func (p *Page) rootRectangle(root NodeID) (Rect, bool) {
	if root == NoNode || root == p.tree.root {
		if f := p.boxFragment(p.tree.root); f != nil && f.scr != nil {
			return Rect{f.scr.cx, f.scr.cy, f.scr.cw, f.scr.ch}, true
		}
		w, h := p.Viewport()
		return Rect{0, 0, w, h}, true
	}
	if !p.tree.valid(root) || p.tree.Kind(root) != NodeElement {
		return Rect{}, false
	}
	r, ok := p.BoundingClientRect(root)
	if !ok {
		return Rect{}, false
	}
	return p.contentArea(root, r), true
}

// contentArea is the content box of an element whose border box is r.
func (p *Page) contentArea(id NodeID, r Rect) Rect {
	port := p.paddingBox(id, r)
	st := p.tree.Style(id)
	if st == nil {
		return port
	}
	// Padding as px of the box's own width (percentages resolve against it).
	px := func(l Length) float64 { return l.Resolve(port.W) }
	t, rt, b, l := px(st.Padding[0]), px(st.Padding[1]), px(st.Padding[2]), px(st.Padding[3])
	return Rect{port.X + l, port.Y + t, math.Max(0, port.W-l-rt), math.Max(0, port.H-t-b)}
}

// paddingBox is the padding box of an element (the scrollport of a scroll
// container, without its classic bars) whose border box is r.
func (p *Page) paddingBox(id NodeID, r Rect) Rect {
	if f := p.boxFragment(id); f != nil && f.scr != nil {
		return Rect{r.X + f.scr.cx, r.Y + f.scr.cy, f.scr.cw, f.scr.ch}
	}
	if st := p.tree.Style(id); st != nil {
		bt, br, bb, bl := st.BorderWidth[0], st.BorderWidth[1], st.BorderWidth[2], st.BorderWidth[3]
		return Rect{r.X + bl, r.Y + bt, math.Max(0, r.W-bl-br), math.Max(0, r.H-bt-bb)}
	}
	return r
}

// clipToRoot cuts the target rectangle by the clipping ancestors up to the
// root and by the root bounds; it reports whether anything, a touching edge
// included, is left.
func (p *Page) clipToRoot(target NodeID, tr Rect, root NodeID, bounds Rect) (Rect, bool) {
	var f *Fragment
	if frs := p.fragIndex(); int(target) < len(frs) && len(frs[target]) > 0 {
		f = frs[target][0].f
	}
	cur := tr
	reached := root == NoNode || root == p.tree.root
	for depth := 0; f != nil && depth < 1<<16; depth, f = depth+1, f.parent {
		a := f.parent
		if a == nil || a.Node == NoNode || a.Node == p.tree.root || a.Kind != FragBox {
			continue
		}
		if a.Node == root {
			reached = true
			break
		}
		if !a.clipX && !a.clipY {
			continue
		}
		ab, ok := p.BoundingClientRect(a.Node)
		if !ok {
			continue
		}
		port := p.paddingBox(a.Node, ab)
		var ok2 bool
		if cur, ok2 = intersectAxes(cur, port, a.clipX, a.clipY); !ok2 {
			return Rect{}, false
		}
	}
	if !reached {
		return Rect{}, false
	}
	return intersectAxes(cur, bounds, true, true)
}

// intersectAxes intersects a with b on the axes asked; edges that only touch
// leave an empty rectangle and still count. Positions are sums of many
// lengths, so two edges meant to touch can miss each other in their last
// digits, and by more or less according to how far the sum was carried; within
// a millionth of a pixel they touch.
func intersectAxes(a, b Rect, x, y bool) (Rect, bool) {
	x0, y0, x1, y1 := a.X, a.Y, a.X+a.W, a.Y+a.H
	if x {
		x0, x1 = math.Max(x0, b.X), math.Min(x1, b.X+b.W)
		if x0 > x1+touchSlack {
			return Rect{}, false
		}
		x1 = math.Max(x0, x1)
	}
	if y {
		y0, y1 = math.Max(y0, b.Y), math.Min(y1, b.Y+b.H)
		if y0 > y1+touchSlack {
			return Rect{}, false
		}
		y1 = math.Max(y0, y1)
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}, true
}

// touchSlack is how far apart two edges may be and still count as touching.
const touchSlack = 1e-6

// rootMargin is one length of a rootMargin: px, or a percentage when pct.
type rootMargin struct {
	v   float64
	pct bool
}

// parseRootMargin reads one to four lengths and expands them to top, right,
// bottom, left.
func parseRootMargin(s string) ([4]rootMargin, bool) {
	var out [4]rootMargin
	var vals []rootMargin
	for _, w := range splitSpaces(s) {
		var m rootMargin
		var num string
		switch {
		case len(w) > 2 && w[len(w)-2:] == "px":
			num = w[:len(w)-2]
		case len(w) > 1 && w[len(w)-1] == '%':
			num, m.pct = w[:len(w)-1], true
		case w == "0":
			num = w
		default:
			return out, false
		}
		v, ok := parseFloatStrict(num)
		if !ok {
			return out, false
		}
		m.v = v
		vals = append(vals, m)
	}
	switch len(vals) {
	case 1:
		out = [4]rootMargin{vals[0], vals[0], vals[0], vals[0]}
	case 2:
		out = [4]rootMargin{vals[0], vals[1], vals[0], vals[1]}
	case 3:
		out = [4]rootMargin{vals[0], vals[1], vals[2], vals[1]}
	case 4:
		copy(out[:], vals)
	default:
		return out, false
	}
	return out, true
}

// growRect applies a margin to a rectangle.
func growRect(r Rect, m [4]rootMargin) Rect {
	ln := func(i int, basis float64) float64 {
		if m[i].pct {
			return m[i].v / 100 * basis
		}
		return m[i].v
	}
	t, rt, b, l := ln(0, r.H), ln(1, r.W), ln(2, r.H), ln(3, r.W)
	return Rect{r.X - l, r.Y - t, r.W + l + rt, r.H + t + b}
}

func parseFloatStrict(s string) (float64, bool) {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}
