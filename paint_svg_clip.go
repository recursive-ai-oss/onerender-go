package onerender

import (
	"strconv"
	"strings"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/oneimage"
)

// The SVG renderer clips with clipPath elements and does not read a basic
// shape written in clip-path (CSS Masking 1 section 5.1). When the markup of
// an inline svg is built, the shape on a graphics element is turned into a
// clipPath element of its own, drawn in the element's user space against its
// reference box, and the element refers to it by url().

// svgClipDefs returns, for a basic shape element of an inline svg whose
// clip-path is a basic shape, the clipPath element that stands for it and the
// url() reference to put on the element. Both are empty for any other
// element or value.
func (p *Page) svgClipDefs(id NodeID) (defs, ref string) {
	t := p.tree
	if int(id) >= len(t.nodes) || t.nodes[id].kind != NodeElement {
		return "", ""
	}
	d := svgShapePath(t, id)
	if d == "" {
		return "", ""
	}
	n := &t.nodes[id]
	v, declared := "", false
	var cs *onehtml.ComputedStyle
	if n.domIndex >= 0 && int(n.domIndex) < len(p.csOf) && p.csOf[n.domIndex] != nil {
		c := p.csOf[n.domIndex]
		cs = c
		if src, ok := c.Source("clip-path"); ok && !src.Initial && !src.Inherited {
			v, declared = c.Get("clip-path"), true
		}
	}
	if !declared {
		// A presentation attribute is part of the cascade only through the
		// element's own value here.
		v, _ = t.Attr(id, "clip-path")
	}
	sh := parseClipPath(v)
	if sh == nil || sh.Kind == ClipShapeURL || sh.Kind == ClipShapeNone {
		return "", ""
	}
	op, err := oneimage.ParsePath(d)
	if err != nil {
		return "", ""
	}
	bb, ok := op.Bounds()
	if !ok {
		return "", ""
	}
	box := Rect{bb.Min.X, bb.Min.Y, bb.Width(), bb.Height()}
	// SVG elements have no CSS boxes: content-box and padding-box stand for
	// the fill box, border-box and margin-box for the stroke box, which is
	// also the default (CSS Masking 1 section 5.1.1).
	if sh.Box != AreaContent && sh.Box != AreaPadding {
		if sw := svgStrokeWidth(t, id, cs); sw > 0 {
			box = Rect{box.X - sw/2, box.Y - sw/2, box.W + sw, box.H + sw}
		}
	}
	var pb PathBuilder
	if !clipShapePath(&pb, sh, box) || len(pb.P.Verbs) == 0 {
		return "", ""
	}
	var b strings.Builder
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	k := 0
	for _, vb := range pb.P.Verbs {
		if k > 0 {
			b.WriteByte(' ')
		}
		c := pb.P.Coords[k:]
		switch vb {
		case VerbMove:
			b.WriteString("M " + f(c[0]) + " " + f(c[1]))
		case VerbLine:
			b.WriteString("L " + f(c[0]) + " " + f(c[1]))
		case VerbQuad:
			b.WriteString("Q " + f(c[0]) + " " + f(c[1]) + " " + f(c[2]) + " " + f(c[3]))
		case VerbCubic:
			b.WriteString("C " + f(c[0]) + " " + f(c[1]) + " " + f(c[2]) + " " + f(c[3]) + " " + f(c[4]) + " " + f(c[5]))
		case VerbClose:
			b.WriteString("Z")
		}
		k += vb.Coords()
	}
	name := "_orclip" + strconv.Itoa(int(id))
	rule := ""
	if sh.EvenOdd {
		rule = ` clip-rule="evenodd"`
	}
	return `<clipPath id="` + name + `"><path d="` + b.String() + `"` + rule + `/></clipPath>`, "url(#" + name + ")"
}

// svgStrokeWidth is the width of the stroke an element draws, zero when it
// has none; the stroke and its width come from a rule or the element's
// presentation attributes.
func svgStrokeWidth(t *Tree, id NodeID, cs *onehtml.ComputedStyle) float64 {
	get := func(name string) string {
		if cs != nil {
			if src, ok := cs.Source(name); ok && !src.Initial && !src.Inherited {
				return cs.Get(name)
			}
		}
		v, _ := t.Attr(id, name)
		return v
	}
	if s := trimSpace(get("stroke")); s == "" || s == "none" {
		return 0
	}
	w := trimSpace(get("stroke-width"))
	if w == "" {
		return 1
	}
	if l, ok := ParseLength(w); ok && l.Kind == LengthPx && l.Px >= 0 {
		return l.Px
	}
	return 1
}

// withoutDecl returns the text of a style attribute without the declarations
// of one property.
func withoutDecl(style, name string) string {
	var b strings.Builder
	for _, d := range splitDeclarations(style) {
		if d.name == name {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(';')
		}
		b.WriteString(d.name + ":" + d.value)
	}
	return b.String()
}

// paintEmptyFilter draws what a filter element makes of an element that paints
// nothing, such as a box with no size: with filterUnits="userSpaceOnUse" and
// a region in numbers, the filter still produces output there, with the
// element's border box origin as the origin of user space (Filter Effects 1
// section 4.3). A filter on an element that does paint needs the filter run
// over its pixels, which the display list has no operation for.
func (q *painter) paintEmptyFilter(f *Fragment, id string, x, y float64) {
	t := q.p.tree
	fe := NoNode
	for i := range t.nodes {
		n := &t.nodes[i]
		if n.removed || n.kind != NodeElement || n.tag != "filter" {
			continue
		}
		if v, ok := t.Attr(NodeID(i), "id"); ok && v == id {
			fe = NodeID(i)
			break
		}
	}
	if fe == NoNode {
		return
	}
	if v, _ := t.Attr(fe, "filterUnits"); v != "userSpaceOnUse" {
		return
	}
	var r [4]float64
	for i, name := range [...]string{"x", "y", "width", "height"} {
		v, ok := t.Attr(fe, name)
		if !ok {
			return
		}
		n, ok := parseNum(trimSpace(v))
		if !ok {
			return
		}
		r[i] = n
	}
	if !(r[2] > 0 && r[3] > 0) || r[2] > 16384 || r[3] > 16384 {
		return
	}
	body, ok := svgMarkupStyled(t, fe, q.p.svgCascade, nil)
	if !ok {
		return
	}
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + num(r[2]) + `" height="` + num(r[3]) + `" viewBox="` + num(r[0]) + ` ` + num(r[1]) + ` ` + num(r[2]) + ` ` + num(r[3]) + `"><defs>`)
	b.WriteString(body)
	b.WriteString(`</defs><g filter="url(#`)
	svgEscape(&b, id, true)
	b.WriteString(`)"/></svg>`)
	q.l.SetNode(f.Node)
	q.l.DrawSVG(q.uid(f.Node, partImage, 2), Rect{x + r[0], y + r[1], r[2], r[3]}, Color{}, b.String())
}
