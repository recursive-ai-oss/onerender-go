package onerender

import (
	"math"
	"strconv"
	"strings"

	"recursiveai.org/go/oneimage"
)

// svgCamelTags restores the case HTML parsing folds away from SVG element
// names, which are case sensitive.
var svgCamelTags = map[string]string{
	"clippath": "clipPath", "lineargradient": "linearGradient", "radialgradient": "radialGradient",
	"textpath": "textPath", "foreignobject": "foreignObject", "femerge": "feMerge", "femergenode": "feMergeNode",
	"fegaussianblur": "feGaussianBlur", "fecolormatrix": "feColorMatrix", "feoffset": "feOffset",
	"feblend": "feBlend", "fecomposite": "feComposite", "feflood": "feFlood", "femorphology": "feMorphology",
	"feturbulence": "feTurbulence", "fedropshadow": "feDropShadow", "feimage": "feImage", "fetile": "feTile",
	"fecomponenttransfer": "feComponentTransfer", "feconvolvematrix": "feConvolveMatrix",
	"fediffuselighting": "feDiffuseLighting", "fespecularlighting": "feSpecularLighting",
	"fedisplacementmap": "feDisplacementMap", "fefunca": "feFuncA", "fefuncr": "feFuncR",
	"fefuncg": "feFuncG", "fefuncb": "feFuncB", "animatetransform": "animateTransform",
	"animatemotion": "animateMotion", "fedistantlight": "feDistantLight", "fepointlight": "fePointLight",
	"fespotlight": "feSpotLight", "altglyph": "altGlyph",
}

// svgMarkup serialises the SVG element id and its descendants as markup for
// the display list's SVG item, restoring tag case and declaring the SVG
// namespace on the root. ok is false when the subtree is too large.
func svgMarkup(t *Tree, id NodeID) (string, bool) {
	var b strings.Builder
	type frame struct {
		n     NodeID
		close bool
	}
	stack := []frame{{id, false}}
	count := 0
	for len(stack) > 0 {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := &t.nodes[fr.n]
		if fr.close {
			b.WriteString("</")
			b.WriteString(svgTagName(n.tag))
			b.WriteByte('>')
			continue
		}
		if count++; count > 1<<16 || b.Len() > maxSVGMarkup {
			return "", false
		}
		switch n.kind {
		case NodeText:
			svgEscape(&b, n.text, false)
			continue
		case NodeElement:
		default:
			continue
		}
		b.WriteByte('<')
		b.WriteString(svgTagName(n.tag))
		if fr.n == id {
			b.WriteString(` xmlns="http://www.w3.org/2000/svg"`)
		}
		for _, a := range n.attrs {
			if a.Name == "xmlns" && fr.n == id {
				continue
			}
			b.WriteByte(' ')
			b.WriteString(a.Name)
			b.WriteString(`="`)
			svgEscape(&b, a.Value, true)
			b.WriteByte('"')
		}
		b.WriteByte('>')
		stack = append(stack, frame{fr.n, true})
		var kids []NodeID
		for c := n.first; c != NoNode; c = t.nodes[c].next {
			kids = append(kids, c)
		}
		for i := len(kids) - 1; i >= 0; i-- {
			stack = append(stack, frame{kids[i], false})
		}
	}
	return b.String(), true
}

func svgTagName(tag string) string {
	if c, ok := svgCamelTags[tag]; ok {
		return c
	}
	return tag
}

func svgEscape(b *strings.Builder, s string, attr bool) {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '&':
			b.WriteString("&amp;")
		case c == '<':
			b.WriteString("&lt;")
		case c == '>':
			b.WriteString("&gt;")
		case c == '"' && attr:
			b.WriteString("&quot;")
		default:
			b.WriteByte(c)
		}
	}
}

// paintSVG draws an inline svg element as one SVG item over its content box,
// with the element's color as currentColor.
func (q *painter) paintSVG(f *Fragment, op *paintOp) {
	st := f.Box.Style
	g := q.geomOf(f, op.x, op.y)
	if !(g.cb.W > 0 && g.cb.H > 0) {
		return
	}
	markup, ok := svgMarkup(q.p.tree, f.Node)
	if !ok {
		return
	}
	q.l.SetNode(f.Node)
	q.l.DrawSVG(q.uid(f.Node, partImage, 1), g.cb, st.Color, markup)
}

type svgClip struct {
	path Path
	rule FillRule
}

// svgClipPath builds the clip shape of the clipPath element with the given id
// (SVG 2 section 14.3, CSS Masking 1 section 5.1): the union of its shape
// children, in the user space of box's origin, or in fractions of box with
// clipPathUnits="objectBoundingBox". ok is false when the element is missing
// or holds no usable shape.
func (q *painter) svgClipPath(id string, box Rect) (svgClip, bool) {
	t := q.p.tree
	var cp NodeID = NoNode
	for i := range t.nodes {
		n := &t.nodes[i]
		if n.removed || n.kind != NodeElement || n.tag != "clippath" {
			continue
		}
		if v, ok := t.Attr(NodeID(i), "id"); ok && v == id {
			cp = NodeID(i)
			break
		}
	}
	if cp == NoNode {
		return svgClip{}, false
	}
	bbox := false
	if v, ok := t.Attr(cp, "clipPathUnits"); ok && v == "objectBoundingBox" {
		bbox = true
	}
	var pb PathBuilder
	rule := FillNonZero
	shapes := 0
	for c := t.FirstChild(cp); c != NoNode && shapes < 4096; c = t.NextSibling(c) {
		if t.Kind(c) != NodeElement {
			continue
		}
		d := svgShapePath(t, c)
		if d == "" {
			continue
		}
		op, err := oneimage.ParsePath(d)
		if err != nil {
			continue
		}
		if bbox {
			op = op.Scale(box.W, box.H)
		}
		op = op.Translate(box.X, box.Y)
		if !parseSVGPath(op.SVG(), 0, 0, &pb) {
			continue
		}
		if v, _ := t.Attr(c, "clip-rule"); v == "evenodd" && shapes == 0 {
			rule = FillEvenOdd
		}
		shapes++
	}
	if shapes == 0 {
		return svgClip{}, false
	}
	return svgClip{pb.P, rule}, true
}

// svgShapePath returns path data for a basic shape element, "" for anything
// else (including zero-sized shapes, which have no area to clip to).
func svgShapePath(t *Tree, n NodeID) string {
	num := func(name string) float64 {
		v, _ := t.Attr(n, name)
		f, err := strconv.ParseFloat(trimSpace(v), 64)
		if err != nil {
			return 0
		}
		return f
	}
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	switch t.Tag(n) {
	case "rect":
		x, y, w, h := num("x"), num("y"), num("width"), num("height")
		if !(w > 0 && h > 0) {
			return ""
		}
		rx, ry := num("rx"), num("ry")
		if rx <= 0 && ry > 0 {
			rx = ry
		}
		if ry <= 0 && rx > 0 {
			ry = rx
		}
		rx, ry = math.Min(rx, w/2), math.Min(ry, h/2)
		if rx <= 0 || ry <= 0 {
			return "M " + f(x) + " " + f(y) + " L " + f(x+w) + " " + f(y) + " L " + f(x+w) + " " + f(y+h) + " L " + f(x) + " " + f(y+h) + " Z"
		}
		return "M " + f(x+rx) + " " + f(y) + " L " + f(x+w-rx) + " " + f(y) + " A " + f(rx) + " " + f(ry) + " 0 0 1 " + f(x+w) + " " + f(y+ry) +
			" L " + f(x+w) + " " + f(y+h-ry) + " A " + f(rx) + " " + f(ry) + " 0 0 1 " + f(x+w-rx) + " " + f(y+h) +
			" L " + f(x+rx) + " " + f(y+h) + " A " + f(rx) + " " + f(ry) + " 0 0 1 " + f(x) + " " + f(y+h-ry) +
			" L " + f(x) + " " + f(y+ry) + " A " + f(rx) + " " + f(ry) + " 0 0 1 " + f(x+rx) + " " + f(y) + " Z"
	case "circle", "ellipse":
		cx, cy, rx, ry := num("cx"), num("cy"), num("r"), num("r")
		if t.Tag(n) == "ellipse" {
			rx, ry = num("rx"), num("ry")
		}
		if !(rx > 0 && ry > 0) {
			return ""
		}
		return "M " + f(cx-rx) + " " + f(cy) + " A " + f(rx) + " " + f(ry) + " 0 1 0 " + f(cx+rx) + " " + f(cy) + " A " + f(rx) + " " + f(ry) + " 0 1 0 " + f(cx-rx) + " " + f(cy) + " Z"
	case "polygon", "polyline":
		v, _ := t.Attr(n, "points")
		fs := splitSpaces(strings.NewReplacer(",", " ").Replace(v))
		if len(fs) < 4 {
			return ""
		}
		var b strings.Builder
		for i := 0; i+1 < len(fs); i += 2 {
			if i == 0 {
				b.WriteString("M ")
			} else {
				b.WriteString(" L ")
			}
			b.WriteString(fs[i] + " " + fs[i+1])
		}
		b.WriteString(" Z")
		return b.String()
	case "path":
		v, _ := t.Attr(n, "d")
		return v
	}
	return ""
}
