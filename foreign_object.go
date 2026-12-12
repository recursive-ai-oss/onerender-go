package onerender

import (
	"math"
	"strconv"
	"strings"

	"recursiveai.org/go/onehtml"
)

// foreignObject (SVG 2 section 'foreignObject'): an element of an inline svg
// that holds HTML. The svg is one replaced box, so the content of each
// foreignObject is laid out as a box of its own, hung on the svg box: a block
// formatting context root of the size the element's x, y, width and height
// give in the user space of the svg, placed through the view box,
// preserveAspectRatio and the transforms of the elements above it, and painted
// after the drawing of the svg as a stacking context.

// maxForeignObjects bounds the foreignObject elements one svg lays out; the
// ones after it draw nothing.
const maxForeignObjects = 4096

// svgForeignSkip lists the elements of an svg whose content is not drawn where
// it stands (SVG 2 section 'Rendered versus non-rendered elements'): a
// foreignObject below them draws nothing of its own.
func svgForeignSkip(tag string) bool {
	switch tag {
	case "defs", "symbol", "clippath", "mask", "marker", "pattern", "filter", "lineargradient",
		"radialgradient", "title", "desc", "metadata", "style", "script", "text", "use", "image", "foreignobject":
		return true
	}
	return false
}

// svgForeignNodes returns the foreignObject elements of the svg element root
// that draw, in document order. A foreignObject is not searched: an svg inside
// its HTML is a replaced box of its own.
func (p *Page) svgForeignNodes(root NodeID) []NodeID {
	t := p.tree
	var out []NodeID
	n := t.nodes[root].first
	for steps := 0; n != NoNode && steps < 1<<16; steps++ {
		nd := &t.nodes[n]
		descend := false
		if nd.kind == NodeElement && (nd.style == nil || nd.style.Display != DisplayNone) {
			switch {
			case nd.tag == "foreignobject":
				if nd.style != nil && len(out) < maxForeignObjects {
					out = append(out, n)
				}
			case !svgForeignSkip(nd.tag):
				descend = true
			}
		}
		if descend && nd.first != NoNode {
			n = nd.first
			continue
		}
		for n != NoNode {
			if nx := t.nodes[n].next; nx != NoNode {
				n = nx
				break
			}
			n = t.nodes[n].parent
			if n == root {
				n = NoNode
			}
		}
	}
	return out
}

// setSvgForeign makes the boxes of the foreignObject elements of the svg box
// b, keeping the ones that stood before so their layouts can be reused.
func (p *Page) setSvgForeign(b *Box) {
	t := p.tree
	var ids []NodeID
	if b.Node != NoNode && t.nodes[b.Node].tag == "svg" {
		ids = p.svgForeignNodes(b.Node)
	}
	old := b.cd().fobjs
	if len(ids) == 0 {
		if b.cold != nil {
			b.cold.fobjs = nil
		}
	} else {
		kids := make([]*Box, 0, len(ids))
		for _, id := range ids {
			fb := p.boxOf[id]
			if fb == nil || fb.Kind != BoxBlock || !fb.cd().fobj {
				fb = &Box{Kind: BoxBlock, Node: id}
				fb.cdw().fobj = true
				p.boxOf[id] = fb
			}
			fb.Style = p.foreignStyle(id)
			fb.Parent = b
			if !fb.built {
				p.queueRebuild(fb)
			} else {
				fb.markDirty()
			}
			kids = append(kids, fb)
		}
		b.cdw().fobjs = kids
	}
	for _, o := range old {
		if o.Node != NoNode && int(o.Node) < len(p.boxOf) && p.boxOf[o.Node] == o && !containsBox(b.cd().fobjs, o) {
			p.boxOf[o.Node] = nil
		}
	}
}

func containsBox(list []*Box, b *Box) bool {
	for _, x := range list {
		if x == b {
			return true
		}
	}
	return false
}

// foreignStyle derives the style a foreignObject lays its content out with:
// a block that clips its content (the user agent's overflow: hidden for these
// elements unless an author shows it), positioned only to contain absolutely
// positioned descendants and make a stacking context, with none of the box
// properties an SVG element has no use for. Its size and place come from the
// element's attributes at layout.
func (p *Page) foreignStyle(id NodeID) *Style {
	src := p.tree.nodes[id].style
	c := *src
	c.Display = DisplayBlock
	c.Float, c.Clear = FloatNone, ClearNone
	c.Position = PositionRelative
	for i := range c.Inset {
		c.Inset[i] = Length{}
	}
	c.ZIndex, c.ZIndexSet = 0, true
	for i := range c.Margin {
		c.Margin[i] = PxLength(0)
		c.Padding[i] = PxLength(0)
		c.BorderWidth[i] = 0
		c.BorderStyle[i] = BorderNone
	}
	c.MinWidth, c.MinHeight = Length{}, Length{}
	c.MaxWidth, c.MaxHeight = Length{Kind: LengthNone}, Length{Kind: LengthNone}
	c.AspectRatio, c.AspectAuto = 0, false
	c.Contain &^= containQuery
	if !c.SVGOverflowShown {
		c.OverflowX, c.OverflowY = OverflowHidden, OverflowHidden
	}
	c.TransformOrigin = [2]Length{PxLength(0), PxLength(0)}
	return &c
}

// svgViewportMatrix maps a view box (vx, vy, vw, vh) onto a viewport of size
// tw by th at the origin, by preserveAspectRatio par (SVG 2 section 8.8).
func svgViewportMatrix(vx, vy, vw, vh float64, par string, tw, th float64) affine {
	sx, sy := tw/vw, th/vh
	f := strings.Fields(asciiLower(par))
	if len(f) > 0 && f[0] == "defer" {
		f = f[1:]
	}
	align, slice := "xmidymid", false
	if len(f) > 0 {
		align = f[0]
	}
	if len(f) > 1 && f[1] == "slice" {
		slice = true
	}
	if align == "none" {
		return affine{sx, 0, 0, sy, float64(-vx * sx), float64(-vy * sy)}
	}
	s := math.Min(sx, sy)
	if slice {
		s = math.Max(sx, sy)
	}
	ax, ay := 0.5, 0.5
	switch {
	case strings.HasPrefix(align, "xmin"):
		ax = 0
	case strings.HasPrefix(align, "xmax"):
		ax = 1
	}
	switch {
	case strings.HasSuffix(align, "ymin"):
		ay = 0
	case strings.HasSuffix(align, "ymax"):
		ay = 1
	}
	return affine{s, 0, 0, s, float64(ax*(tw-float64(vw*s))) - float64(vx*s), float64(ay*(th-float64(vh*s))) - float64(vy*s)}
}

// svgViewBoxOf reads the viewBox attribute of an svg element.
func svgViewBoxOf(t *Tree, id NodeID) (vx, vy, vw, vh float64, ok bool) {
	v, has := t.Attr(id, "viewBox")
	if !has {
		return
	}
	n := parseNumbers(v, 4)
	if len(n) != 4 || !(n[2] > 0) || !(n[3] > 0) {
		return
	}
	return n[0], n[1], n[2], n[3], true
}

// svgUserLength reads a length attribute of an SVG element in user units:
// a number, or a length with an absolute unit, or a percentage of basis.
func svgUserLength(t *Tree, id NodeID, name string, basis float64) (float64, bool) {
	v, ok := t.Attr(id, name)
	if !ok {
		return 0, false
	}
	v = trimSpace(v)
	if k := len(v); k > 1 && v[k-1] == '%' {
		f, ok := parseNum(v[:k-1])
		return float64(f*basis) / 100, ok
	}
	return svgLengthPx(v)
}

// svgUserMatrix returns the matrix from the user space of the foreignObject fo
// to the content box of the svg box whose root element is root, and the
// nearest svg viewport (the view box, or the origin and size of a viewport
// without one) its percentages and view-box references resolve against.
// contW and contH are the content box in pixels, z the zoom of the svg.
func (c *layoutCtx) svgUserMatrix(root, fo NodeID, contW, contH, z float64) (m affine, vx, vy, vw, vh float64) {
	t := c.p.tree
	if bx, by, bw, bh, ok := svgViewBoxOf(t, root); ok {
		par, _ := t.Attr(root, "preserveAspectRatio")
		m = svgViewportMatrix(bx, by, bw, bh, par, contW, contH)
		vx, vy, vw, vh = bx, by, bw, bh
	} else {
		m = affine{z, 0, 0, z, 0, 0}
		vx, vy, vw, vh = 0, 0, contW/z, contH/z
	}
	var chain [64]NodeID
	n := 0
	for a := fo; a != NoNode && a != root && n < len(chain); a = t.nodes[a].parent {
		chain[n] = a
		n++
	}
	for i := n - 1; i >= 0; i-- {
		a := chain[i]
		nd := &t.nodes[a]
		if nd.kind != NodeElement {
			continue
		}
		if nd.tag == "svg" {
			x, _ := svgUserLength(t, a, "x", vw)
			y, _ := svgUserLength(t, a, "y", vh)
			w, hasW := svgUserLength(t, a, "width", vw)
			h, hasH := svgUserLength(t, a, "height", vh)
			if !hasW {
				w = vw
			}
			if !hasH {
				h = vh
			}
			m = m.mul(affine{1, 0, 0, 1, x, y})
			if bx, by, bw, bh, ok := svgViewBoxOf(t, a); ok {
				par, _ := t.Attr(a, "preserveAspectRatio")
				m = m.mul(svgViewportMatrix(bx, by, bw, bh, par, w, h))
				vx, vy, vw, vh = bx, by, bw, bh
			} else {
				vx, vy, vw, vh = 0, 0, w, h
			}
			continue
		}
		if tm, ok := svgElementTransform(t, a, vw, vh); ok {
			m = m.mul(tm)
		}
	}
	return m, vx, vy, vw, vh
}

// svgElementTransform is the matrix of an SVG element's own transform: the
// transform a rule gives, else the transform attribute (SVG 2 section 8.5),
// about the origin of the user space unless a rule set transform-origin.
func svgElementTransform(t *Tree, id NodeID, vw, vh float64) (affine, bool) {
	nd := &t.nodes[id]
	var m affine
	ok := false
	if nd.style != nil {
		if xf := trimSpace(nd.style.Transform); xf != "" && xf != "none" {
			if m, ok = svgAttrTransformMatrix(xf); !ok {
				m, ok = parseTransform(xf, vw, vh)
			}
		}
	}
	if !ok {
		if v, has := t.Attr(id, "transform"); has {
			m, ok = svgAttrTransformMatrix(v)
		}
	}
	if !ok || m == identityAffine {
		return identityAffine, false
	}
	if nd.style != nil {
		ox := nd.style.TransformOrigin[0].Resolve(vw)
		oy := nd.style.TransformOrigin[1].Resolve(vh)
		if o := nd.style.TransformOrigin; o[0].Kind == LengthPercent && o[0].Pct == 50 && o[1].Kind == LengthPercent && o[1].Pct == 50 {
			// the initial origin of an HTML element; an SVG element without a
			// CSS layout box starts at the origin of the user space
			ox, oy = 0, 0
		}
		if ox != 0 || oy != 0 {
			m = affine{1, 0, 0, 1, ox, oy}.mul(m).mul(affine{1, 0, 0, 1, -ox, -oy})
		}
	}
	return m, true
}

// svgAttrTransformMatrix multiplies out a transform attribute value: the six
// functions of SVG 2 section 8.5, with plain numbers (degrees for angles).
func svgAttrTransformMatrix(v string) (affine, bool) {
	if !validTransformAttr(v) {
		return identityAffine, false
	}
	m := identityAffine
	v = trimSpace(v)
	for i := 0; i < len(v); {
		for i < len(v) && (isSpaceByte(v[i]) || v[i] == ',') {
			i++
		}
		if i >= len(v) {
			break
		}
		j := strings.IndexByte(v[i:], '(')
		k := strings.IndexByte(v[i:], ')')
		if j < 0 || k < j {
			return identityAffine, false
		}
		name := trimSpace(v[i : i+j])
		var a []float64
		for _, f := range strings.FieldsFunc(v[i+j+1:i+k], func(r rune) bool { return r == ',' || isSpaceByte(byte(r)) }) {
			x, err := strconv.ParseFloat(f, 64)
			if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
				return identityAffine, false
			}
			a = append(a, x)
		}
		var f affine
		switch name {
		case "matrix":
			f = affine{a[0], a[1], a[2], a[3], a[4], a[5]}
		case "translate":
			f = affine{1, 0, 0, 1, a[0], 0}
			if len(a) > 1 {
				f[5] = a[1]
			}
		case "scale":
			f = affine{a[0], 0, 0, a[0], 0, 0}
			if len(a) > 1 {
				f[3] = a[1]
			}
		case "rotate":
			rad := a[0] * math.Pi / 180
			sn, cs := math.Sincos(rad)
			f = affine{cs, sn, -sn, cs, 0, 0}
			if len(a) == 3 {
				f = affine{1, 0, 0, 1, a[1], a[2]}.mul(f).mul(affine{1, 0, 0, 1, -a[1], -a[2]})
			}
		case "skewX":
			f = affine{1, 0, math.Tan(a[0] * math.Pi / 180), 1, 0, 0}
		case "skewY":
			f = affine{1, math.Tan(a[0] * math.Pi / 180), 0, 1, 0, 0}
		default:
			return identityAffine, false
		}
		m = m.mul(f)
		i += k + 1
	}
	return m, true
}

// svgForeign lays out the foreignObject boxes of the svg box b, whose fragment
// is f, and hangs their fragments on f.
func (c *layoutCtx) svgForeign(b *Box, f *Fragment) {
	t := c.p.tree
	for _, fb := range b.cd().fobjs {
		if fb.Node == NoNode || !t.valid(fb.Node) {
			continue
		}
		st := fb.Style
		z := st.effZoom()
		m, vx, vy, vw, vh := c.svgUserMatrix(b.Node, fb.Node, f.contW, f.contH, z)
		// The size: a width or height property wins over the attribute, and
		// an auto one is the attribute, which is zero when absent (SVG 2
		// section 'foreignObject').
		size := func(l Length, name string, basis float64) float64 {
			if l.IsLengthPercentage() {
				return math.Max(0, l.Resolve(float64(basis*z)))
			}
			if v, ok := svgUserLength(t, fb.Node, name, basis); ok {
				return math.Max(0, float64(v*z))
			}
			return 0
		}
		w := size(st.Width, "width", vw)
		h := size(st.Height, "height", vh)
		ux, _ := c.p.svgGeomLength(fb.Node, "x", vw)
		uy, _ := c.p.svgGeomLength(fb.Node, "y", vh)
		// The box is laid out in pixels of its own; the part of the user
		// space mapping that zoom does not already make is a transform about
		// its corner.
		lin := affine{float64(m[0] / z), float64(m[1] / z), float64(m[2] / z), float64(m[3] / z), 0, 0}
		xf := ""
		if lin != identityAffine {
			xf = "matrix(" + strconv.FormatFloat(lin[0], 'g', -1, 64) + "," + strconv.FormatFloat(lin[1], 'g', -1, 64) + "," +
				strconv.FormatFloat(lin[2], 'g', -1, 64) + "," + strconv.FormatFloat(lin[3], 'g', -1, 64) + ",0,0)"
		}
		if st.Transform != xf {
			st.Transform = xf
		}
		fb.cdw().fobjUser = [2]float64{float64(-ux * z), float64(-uy * z)}
		fb.cdw().fobjView = [4]float64{vx, vy, vw, vh}
		px := float64(m[0]*ux) + float64(m[2]*uy) + m[4]
		py := float64(m[1]*ux) + float64(m[3]*uy) + m[5]
		bb := c.p.fpool.getBFC()
		in := flowIn{bfc: bb, cbX: 0, cbW: w, cbH: h, cbHDef: true, dir: st.Direction,
			fixedW: w, hasFixedW: true, fixedH: h, hasFixedH: true, forceNewBFC: true}
		out := c.layoutBlock(fb, in)
		c.p.fpool.putBFC(bb)
		fr := out.frag
		if fr == nil {
			continue
		}
		fr.X, fr.Y = f.padL+px, f.padT+py
		fr.parent = f
		f.Children = append(f.Children, fr)
	}
}

// foreignBox returns the box of node when it is a foreignObject's, else nil.
func (q *painter) foreignBox(node NodeID) *Box {
	if node == NoNode || int(node) >= len(q.p.boxOf) {
		return nil
	}
	if b := q.p.boxOf[node]; b != nil && b.cd().fobj {
		return b
	}
	return nil
}

// userOrigin is the point of the svg user space a clip path or mask in user
// units starts from: the box's own corner, except for a foreignObject, whose
// box stands at the element's x and y in that space.
func (q *painter) userOrigin(node NodeID, box Rect) (x, y float64) {
	if fb := q.foreignBox(node); fb != nil {
		return box.X + fb.cd().fobjUser[0], box.Y + fb.cd().fobjUser[1]
	}
	return box.X, box.Y
}

// filterUserOrigin is where the user space origin lies relative to the corner
// of f's box, for the region of a userSpaceOnUse filter: zero except for a
// foreignObject (see userOrigin).
func (q *painter) filterUserOrigin(f *Fragment) [2]float64 {
	if f.Box != nil && f.Box.cd().fobj {
		return f.Box.cd().fobjUser
	}
	return [2]float64{}
}

// svgGeomLength reads a geometry of a foreignObject in user units: the
// property a rule gave (SVG 2 section 4.2: x and y are properties that
// override the attribute), else the attribute.
func (p *Page) svgGeomLength(id NodeID, name string, basis float64) (float64, bool) {
	if d := p.tree.nodes[id].domIndex; d >= 0 && int(d) < len(p.csOf) && p.csOf[d] != nil {
		cs := p.csOf[d]
		if src, ok := cs.Source(name); ok && (src.Kind == onehtml.SourceSheet || src.Kind == onehtml.SourceInline) {
			v := trimSpace(cs.Get(name))
			if k := len(v); k > 1 && v[k-1] == '%' {
				if f, ok := parseNum(v[:k-1]); ok {
					return float64(f*basis) / 100, true
				}
			} else if f, ok := svgLengthPx(v); ok {
				return f, true
			}
		}
	}
	return svgUserLength(p.tree, id, name, basis)
}
