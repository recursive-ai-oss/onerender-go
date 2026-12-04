package onerender

import (
	"math"
	"strconv"
)

// hasAttr reports whether an element has an attribute.
func (p *Page) hasAttr(id NodeID, name string) bool {
	_, ok := p.tree.Attr(id, name)
	return ok
}

// isReplacedNode reports whether an element makes a replaced box (HTML
// Standard section 15.4: embedded content). A broken image that shows its
// alternative text or nothing is not replaced.
func (p *Page) isReplacedNode(id NodeID) bool {
	t := p.tree
	n := &t.nodes[id]
	if n.pseudo != PseudoNone && n.tag != "img" {
		return false
	}
	switch n.tag {
	case "img":
		return !n.altMode
	case "svg", "video", "iframe", "object":
		return true
	case "audio":
		return p.hasAttr(id, "controls")
	case "input":
		return p.isLeafControl(id)
	case "progress", "meter":
		return true
	}
	_, _, ok := p.elementContentImage(id)
	return ok
}

// imageInfo returns the natural size of the image an img element names,
// read once for each src.
func (p *Page) imageInfo(id NodeID) *replacedInfo {
	t := p.tree
	n := &t.nodes[id]
	src, density := p.imgSource(id)
	stored := n.style != nil && n.style.ImageOrientationNone
	key := src
	if density != 1 {
		key += "\x00" + strconv.FormatFloat(density, 'g', -1, 64)
	}
	if stored {
		key += "\x00stored"
	}
	if n.img != nil && n.imgSrc == key {
		return n.img
	}
	info := &replacedInfo{}
	n.img, n.imgSrc = info, key
	// A natural size a builder gave stands in for content that cannot be read:
	// the image's own size wins when it loads.
	natural := func() *replacedInfo {
		info.broken = false
		info.w, info.h = n.natW, n.natH
		info.hasW, info.hasH, info.ratio = true, true, n.natW/n.natH
		return info
	}
	if src == "" {
		info.broken = true
		if n.hasNat {
			return natural()
		}
		return info
	}
	if hi, found := p.hostImage(src); found {
		info.w, info.h = hi.w, hi.h
		info.hasW, info.hasH, info.ratio = true, true, hi.w/hi.h
		return info
	}
	data, mime, ok := p.resource(src)
	if !ok {
		p.noteMissing(src)
		info.broken = true
		if n.hasNat {
			return natural()
		}
		return info
	}
	w, h, ok := imageSize(data, mime, stored)
	if ok && (mime == "image/svg+xml" || svgLike(data)) && n.parent != NoNode {
		// An svg with no width, height or viewBox has no natural size. As a
		// marker image it is one em square, like a gradient (observed in
		// browsers).
		if _, _, sized := svgSize(data); !sized {
			if pn := &t.nodes[n.parent]; pn.pseudo == PseudoMarker && pn.style != nil {
				w, h = pn.style.FontSize, pn.style.FontSize
			}
		}
	}
	if !ok {
		p.noteUnreadableImage(src)
		info.broken = true
		if n.hasNat {
			return natural()
		}
		return info
	}
	info.ratio = 0
	if w > 0 && h > 0 {
		info.ratio = w / h
	}
	if r, only := svgRatioOnly(data); only && (mime == "image/svg+xml" || svgLike(data)) {
		// A ratio and no natural size: the used size comes from the box the
		// image sits in (CSS 2.2 section 10.3.2).
		info.w, info.h, info.ratio = 0, 0, r
		info.hasW, info.hasH = false, false
		return info
	}
	// An image chosen for a density is that many image pixels per CSS px
	// (HTML Standard, section 4.8.4.3.1).
	info.w, info.h = w/density, h/density
	info.hasW, info.hasH = w > 0, h > 0
	return info
}

// replacedInfoOf returns the natural size of a replaced element: an image's
// from its data, an inline svg's from its width, height and viewBox, and the
// default object size of other embedded content (CSS Images 3 section 5.1,
// HTML Standard section 15.4).
func (p *Page) replacedInfoOf(id NodeID) *replacedInfo {
	t := p.tree
	switch t.nodes[id].tag {
	case "img":
		return p.imageInfo(id)
	case "svg":
		return p.svgInfo(id)
	case "audio":
		return &replacedInfo{w: 300, h: 54, hasW: true, hasH: true}
	case "input", "progress", "meter":
		// A control's natural size (HTML Standard section 15.5, form
		// controls; observed in browsers).
		if c := p.control(id); c != nil {
			return &replacedInfo{w: c.w, h: c.h, hasW: true, hasH: true}
		}
		return &replacedInfo{w: 129, h: 16, hasW: true, hasH: true}
	}
	switch t.nodes[id].tag {
	case "video", "iframe", "object":
	default:
		// An element replaced by its content image has that image's size.
		if _, _, ok := p.elementContentImage(id); ok {
			return p.imageInfo(id)
		}
	}
	// video, iframe and object without content: 300 by 150. Only video
	// keeps that shape when one side is set; frames and objects have no
	// intrinsic ratio (observed in browsers).
	info := &replacedInfo{w: 300, h: 150, hasW: true, hasH: true}
	if t.nodes[id].tag == "video" {
		info.ratio = 2
	}
	return info
}

// attrPx reads a length attribute as px; percentages and other units give
// ok false.
func attrPx(v string) (float64, bool) {
	l, ok := ParseLength(trimSpace(v))
	if !ok || l.Kind != LengthPx || l.Px < 0 {
		if f, err := strconv.ParseFloat(trimSpace(v), 64); err == nil && f >= 0 {
			return f, true
		}
		return 0, false
	}
	return l.Px, true
}

func (p *Page) svgInfo(id NodeID) *replacedInfo {
	t := p.tree
	info := &replacedInfo{}
	if v, ok := t.Attr(id, "width"); ok {
		info.w, info.hasW = attrPx(v)
	}
	if v, ok := t.Attr(id, "height"); ok {
		info.h, info.hasH = attrPx(v)
	}
	if vb, ok := t.Attr(id, "viewBox"); ok {
		if n := parseNumbers(vb, 4); len(n) == 4 && n[2] > 0 && n[3] > 0 {
			info.ratio = n[2] / n[3]
		}
	}
	if info.ratio == 0 && info.hasW && info.hasH && info.h > 0 {
		info.ratio = info.w / info.h
	}
	return info
}

// parseNumbers reads up to max numbers separated by spaces or commas.
func parseNumbers(s string, max int) []float64 {
	var out []float64
	start := -1
	flush := func(end int) {
		if start >= 0 && len(out) < max {
			if f, err := strconv.ParseFloat(s[start:end], 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
				out = append(out, f)
			}
		}
		start = -1
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', ',', '\t', '\n', '\r':
			flush(i)
		default:
			if start < 0 {
				start = i
			}
		}
	}
	flush(len(s))
	return out
}

// replacedSpecified returns the width and height that size a replaced
// element: its style's, or for an svg without them its width and height
// attributes, which are presentation attributes for the svg root (SVG 2
// section 8.2), percentages included.
func (p *Page) replacedSpecified(b *Box, vertical bool) (w, h Length) {
	st := b.Style
	w, h = st.Width, st.Height
	if b.Node != NoNode {
		if cc := p.control(b.Node); cc != nil && cc.kind == ckImage {
			// The width and height attributes of an image input are
			// presentational hints, so box-sizing applies to them like
			// to a declared size (HTML Standard section 15.5.3).
			if w.Kind == LengthAuto && cc.w > 0 {
				w = PxLength(cc.w)
			}
			if h.Kind == LengthAuto && cc.h > 0 {
				h = PxLength(cc.h)
			}
			return
		}
	}
	if b.Node == NoNode || p.tree.nodes[b.Node].tag != "svg" {
		return
	}
	attr := func(name string) Length {
		if v, ok := p.tree.Attr(b.Node, name); ok {
			if l, ok := ParseLength(trimSpace(v)); ok && (l.Kind == LengthPx || l.Kind == LengthPercent) && (l.Px >= 0 && l.Pct >= 0) {
				return l
			}
			if f, err := strconv.ParseFloat(trimSpace(v), 64); err == nil && f >= 0 {
				return PxLength(f)
			}
		}
		return Length{}
	}
	wa, ha := "width", "height"
	if vertical {
		// the lengths are those of the logical frame
		wa, ha = ha, wa
	}
	if w.Kind == LengthAuto {
		w = attr(wa)
	}
	if h.Kind == LengthAuto {
		h = attr(ha)
	}
	return
}

// syncImageFallback decides how an image element that cannot be shown
// appears (HTML Standard section 15.4.4, the img element: alternative text).
// With non-empty alt text it is an inline element holding an icon and the
// text; with none, it is an empty inline element unless both its width and
// height are given, in which case it keeps its box.
func (p *Page) syncImageFallback(id NodeID) {
	t := p.tree
	n := &t.nodes[id]
	info := p.imageInfo(id)
	alt, _ := t.Attr(id, "alt")
	mode, empty := false, false
	if info.broken {
		st := n.style
		mode = alt != ""
		empty = !mode && !(st.Width.Kind != LengthAuto && st.Height.Kind != LengthAuto)
	}
	if mode != n.altMode || empty != n.emptyImg {
		n.altMode, n.emptyImg = mode, empty
		t.mark(id, dirtyAttrs)
	}
	var want []genPart
	if mode && alt != "" {
		want = []genPart{{image: "icon"}, {text: alt}}
	}
	sig := ""
	for _, g := range want {
		if g.image != "" {
			sig += "i"
		} else {
			sig += "t"
		}
	}
	if n.gen.set && n.gen.sig == sig {
		if len(want) == 2 {
			t.SetText(n.last, alt)
		}
		return
	}
	for c := n.first; c != NoNode; {
		nx := t.nodes[c].next
		t.Remove(c)
		t.Free(c)
		c = nx
	}
	n.gen.sig, n.gen.set = sig, true
	if len(want) == 0 {
		return
	}
	ist := NewStyle()
	ist.InheritFrom(n.style)
	ist.Display = DisplayInlineBlock
	ist.Width, ist.Height = PxLength(16), PxLength(16)
	ist.VerticalAlign = VerticalAlign{Kind: VerticalAlignMiddle}
	icon := t.newElem("::icon", ist)
	t.AppendChild(id, icon)
	t.AppendChild(id, t.newTxt(alt))
}

// svgShapes adds a fragment for each basic shape inside an inline svg, its
// box the shape's bounding box mapped through the viewBox (SVG 2 section
// 8.2: the default preserveAspectRatio, xMidYMid meet). Transforms and
// strokes are not applied.
func (c *layoutCtx) svgShapes(b *Box, f *Fragment) {
	t := c.p.tree
	vx, vy, vw, vh := 0.0, 0.0, f.contW, f.contH
	if v, ok := t.Attr(b.Node, "viewBox"); ok {
		if n := parseNumbers(v, 4); len(n) == 4 && n[2] > 0 && n[3] > 0 {
			vx, vy, vw, vh = n[0], n[1], n[2], n[3]
		}
	}
	if vw <= 0 || vh <= 0 {
		return
	}
	s := math.Min(f.contW/vw, f.contH/vh)
	ox, oy := (f.contW-vw*s)/2, (f.contH-vh*s)/2
	num := func(id NodeID, name string) float64 {
		v, _ := t.Attr(id, name)
		f, _ := strconv.ParseFloat(trimSpace(v), 64)
		return f
	}
	var visit func(id NodeID, depth int) (x0, y0, x1, y1 float64, ok bool)
	visit = func(id NodeID, depth int) (x0, y0, x1, y1 float64, ok bool) {
		n := &t.nodes[id]
		switch n.tag {
		case "rect":
			x0, y0 = num(id, "x"), num(id, "y")
			x1, y1 = x0+num(id, "width"), y0+num(id, "height")
			ok = true
		case "circle":
			cx, cy, r := num(id, "cx"), num(id, "cy"), num(id, "r")
			x0, y0, x1, y1, ok = cx-r, cy-r, cx+r, cy+r, true
		case "ellipse":
			cx, cy, rx, ry := num(id, "cx"), num(id, "cy"), num(id, "rx"), num(id, "ry")
			x0, y0, x1, y1, ok = cx-rx, cy-ry, cx+rx, cy+ry, true
		case "line":
			a, b2, c2, d := num(id, "x1"), num(id, "y1"), num(id, "x2"), num(id, "y2")
			x0, y0, x1, y1, ok = math.Min(a, c2), math.Min(b2, d), math.Max(a, c2), math.Max(b2, d), true
		case "polygon", "polyline":
			v, _ := t.Attr(id, "points")
			pts := parseNumbers(v, 4096)
			for i := 0; i+1 < len(pts); i += 2 {
				if !ok {
					x0, y0, x1, y1, ok = pts[i], pts[i+1], pts[i], pts[i+1], true
				}
				x0, y0 = math.Min(x0, pts[i]), math.Min(y0, pts[i+1])
				x1, y1 = math.Max(x1, pts[i]), math.Max(y1, pts[i+1])
			}
		}
		if n.kind != NodeElement || n.style == nil {
			return
		}
		var kids []*Fragment
		for ch := n.first; ch != NoNode && depth < c.lim.MaxBoxDepth; ch = t.nodes[ch].next {
			if t.nodes[ch].kind != NodeElement {
				continue
			}
			a0, b0, a1, b1, cok := visit(ch, depth+1)
			if cok {
				if !ok {
					x0, y0, x1, y1, ok = a0, b0, a1, b1, true
				}
				x0, y0, x1, y1 = math.Min(x0, a0), math.Min(y0, b0), math.Max(x1, a1), math.Max(y1, b1)
			}
			_ = kids
		}
		if ok && depth > 0 || ok && n.tag != "svg" {
			fr := &Fragment{Kind: FragBox, Node: id, Box: &Box{Kind: BoxBlock, Node: id, Style: n.style, Anonymous: false}, parent: f}
			fr.X = f.padL + (x0-vx)*s + ox
			fr.Y = f.padT + (y0-vy)*s + oy
			fr.W, fr.H = (x1-x0)*s, (y1-y0)*s
			f.Children = append(f.Children, fr)
		}
		return
	}
	for ch := t.nodes[b.Node].first; ch != NoNode; ch = t.nodes[ch].next {
		if t.nodes[ch].kind == NodeElement {
			visit(ch, 1)
		}
	}
}
