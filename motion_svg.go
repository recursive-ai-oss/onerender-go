package onerender

import (
	"math"
	"strconv"
	"strings"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/oneimage"
)

// svgMotionMatrix writes the offset transform (CSS Motion Path 1 section 2)
// of an SVG element a rule gave an offset-path of path() as a matrix() in its
// user space, "" when it has none. The matrix is conjugated for the
// transform origin the way a box's is: the renderer wraps the whole transform
// list in the origin shift. Other path kinds are left to boxes.
func (p *Page) svgMotionMatrix(id NodeID, cs *onehtml.ComputedStyle) string {
	if src, ok := cs.Source("offset-path"); !ok || src.Initial || src.Inherited {
		return ""
	}
	get := func(n string) string { return cs.Get(n) }
	var st Style
	if parseMotionStyle(&st, get, get) == "" || st.motion == nil {
		return ""
	}
	m := st.motion
	if m.kind != motionShape || m.shape == nil || m.shape.Kind != ClipShapePath {
		return ""
	}
	t := p.tree
	// The reference box of the origin and the anchor: the fill box, else the
	// view box (CSS Transforms 1 section 6).
	var rx, ry, rw, rh float64
	if tb := trimSpace(cs.Get("transform-box")); tb == "fill-box" || tb == "stroke-box" || tb == "content-box" {
		b, ok := svgFillBox(t, id)
		if !ok {
			return ""
		}
		rx, ry, rw, rh = b[0], b[1], b[2], b[3]
	} else if x, y, w, h, ok := svgViewBox(t, id); ok {
		rx, ry, rw, rh = x, y, w, h
	}
	ox, oy := rx, ry // the initial origin of an SVG element is its reference box's corner
	if src, ok := cs.Source("transform-origin"); ok && !src.Initial && !src.Inherited {
		x, y := parsePosPair(fieldsTop(trimSpace(cs.Get("transform-origin"))))
		ox, oy = rx+x.Resolve(rw), ry+y.Resolve(rh)
	}
	ax, ay := ox, oy
	if !m.anchorAuto {
		ax, ay = rx+m.anchorX.Resolve(rw), ry+m.anchorY.Resolve(rh)
	}
	var pb PathBuilder
	if !clipShapePath(&pb, m.shape, Rect{}) {
		return ""
	}
	subs := motionFlatten(pb.P, nil)
	if len(subs) == 0 || len(subs[0].pts) == 0 {
		return ""
	}
	total := polyLength(subs)
	dist := m.dist.Resolve(total)
	if n := len(pb.P.Verbs); n > 0 && pb.P.Verbs[n-1] == VerbClose {
		if total > 0 {
			dist = math.Mod(dist, total)
			if dist < 0 {
				dist += total
			}
		} else {
			dist = 0
		}
	} else {
		dist = math.Min(math.Max(dist, 0), total)
	}
	pt, dir := motionPoint(subs, dist, true)
	ang := m.rotDeg
	if m.rotAuto {
		ang += math.Atan2(dir.y, dir.x) * 180 / math.Pi
		if m.rotReverse {
			ang += 180
		}
	}
	r := ang * math.Pi / 180
	rot := affine{math.Cos(r), math.Sin(r), -math.Sin(r), math.Cos(r), 0, 0}
	tr := func(x, y float64) affine { return affine{1, 0, 0, 1, x, y} }
	a := tr(pt.x-ax, pt.y-ay).mul(tr(ax-ox, ay-oy)).mul(rot).mul(tr(ox-ax, oy-ay))
	var b strings.Builder
	b.WriteString("matrix(")
	for k, v := range a {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			v = 0
		}
		if k > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(v, 'g', -1, 64))
	}
	b.WriteByte(')')
	return b.String()
}

// svgFillBox is the fill bounding box of an SVG element: that of its shape, or
// the union of those of the shapes below a container, taken in the container's
// user space without the transforms of the shapes inside it.
func svgFillBox(t *Tree, id NodeID) (box [4]float64, ok bool) {
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	stack := []NodeID{id}
	for n := 0; len(stack) > 0 && n < 1<<12; n++ {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if d := svgShapePathIn(t, cur, 0, 0); d != "" {
			if op, err := oneimage.ParsePath(d); err == nil {
				if b, has := op.Bounds(); has {
					minX, minY = math.Min(minX, float64(b.Min.X)), math.Min(minY, float64(b.Min.Y))
					maxX, maxY = math.Max(maxX, float64(b.Max.X)), math.Max(maxY, float64(b.Max.Y))
				}
			}
			continue
		}
		for c := t.FirstChild(cur); c != NoNode; c = t.NextSibling(c) {
			if t.Kind(c) == NodeElement {
				stack = append(stack, c)
			}
		}
	}
	if minX > maxX {
		return box, false
	}
	return [4]float64{minX, minY, maxX - minX, maxY - minY}, true
}
