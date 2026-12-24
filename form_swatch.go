package onerender

import (
	"math"
	"strings"

	"recursiveai.org/go/onehtml"
)

// swatchLook is how the author's ::-webkit-color-swatch-wrapper and
// ::-webkit-color-swatch rules shape the inside of a colour input. The wrapper
// fills the content box; the swatch is a flex item of it that stretches to the
// room left inside the wrapper's padding unless it has a size of its own
// (observed in browsers).
type swatchLook struct {
	pad    [4]float64 // the wrapper's padding
	sw     *Style     // the swatch's style, nil when no rule styles it
	border [4]BorderSide
	zoom   float64
	w, h   float64 // the swatch's own border-box size, negative when it stretches
}

// swatchLookOf returns the look of a colour input's parts, or false when no
// author rule styles either of them.
func (p *Page) swatchLookOf(id NodeID) (swatchLook, bool) {
	parent := p.tree.nodes[id].style
	n := p.DOMNode(id)
	if parent == nil || !n.Valid() || p.styles == nil {
		return swatchLook{}, false
	}
	part := func(name string) *onehtml.ComputedStyle {
		if cs := p.styles.PseudoStyle(n, name); cs != nil && hasAuthorDecl(cs) {
			return cs
		}
		return nil
	}
	wrap, swatch := part(ControlPartColorSwatchWrapper), part(ControlPartColorSwatch)
	if wrap == nil && swatch == nil {
		return swatchLook{}, false
	}
	z := float64(parent.effZoom())
	zoomed := func(cs *onehtml.ComputedStyle) *Style {
		st := ComputedFrom(cs, p.opts.DevicePixelRatio)
		applyZoom(st, float64(zoomOf(cs.Get("zoom")))*z, p.opts.DevicePixelRatio)
		return st
	}
	declared := func(cs *onehtml.ComputedStyle, match func(string) bool) bool {
		for _, d := range cs.DeclaredProperties() {
			if match(d) {
				if src, ok := cs.Source(d); ok && src.Origin == onehtml.OriginAuthor {
					return true
				}
			}
		}
		return false
	}
	look := swatchLook{pad: [4]float64{4 * z, 2 * z, 4 * z, 2 * z}, zoom: z, w: -1, h: -1}
	side := BorderSide{Style: BorderSolid, Width: z, Color: rgb8(119, 119, 119)}
	look.border = [4]BorderSide{side, side, side, side}
	if wrap != nil {
		st := zoomed(wrap)
		for i, name := range [4]string{"padding-top", "padding-right", "padding-bottom", "padding-left"} {
			if declared(wrap, func(d string) bool { return d == name }) {
				look.pad[i] = math.Max(0, st.Padding[i].Resolve(0))
			}
		}
	}
	if swatch != nil {
		st := zoomed(swatch)
		look.sw = st
		if declared(swatch, func(d string) bool { return hasPrefix(d, "border") && !strings.HasSuffix(d, "-radius") }) {
			for i := range look.border {
				look.border[i] = BorderSide{Style: st.BorderStyle[i], Width: borderUsed(st, Edge(i)), Color: st.BorderColor[i]}
			}
		}
		if st.Width.Kind == LengthPx {
			look.w = contentBorderBox(st.Width.Px, st, look.border[1].Width+look.border[3].Width)
		}
		if st.Height.Kind == LengthPx {
			look.h = contentBorderBox(st.Height.Px, st, look.border[0].Width+look.border[2].Width)
		}
	}
	return look, true
}

// contentBorderBox is the border-box size of a part given a size in the units
// of its box-sizing and the borders along that axis.
func contentBorderBox(size float64, st *Style, borders float64) float64 {
	if st.BoxSizing == BoxSizingBorder {
		return math.Max(size, borders)
	}
	return size + borders
}

// height is the content height the parts ask of an input of automatic height.
func (l swatchLook) height() float64 {
	h := l.h
	if h < 0 {
		h = l.border[0].Width + l.border[2].Width
	}
	return l.pad[0] + h + l.pad[2]
}

// swatch is the swatch's border box inside the wrapper's.
func (l swatchLook) swatch(wrapper Rect) Rect {
	r := Rect{wrapper.X + l.pad[3], wrapper.Y + l.pad[0], math.Max(0, wrapper.W-l.pad[1]-l.pad[3]), math.Max(0, wrapper.H-l.pad[0]-l.pad[2])}
	if l.w >= 0 {
		r.W = l.w
	}
	if l.h >= 0 {
		r.H = l.h
	}
	return r
}

// styledSwatch paints the swatch of a colour input whose parts the author
// styles, and reports whether there was one to paint.
func (c *faceCtx) styledSwatch(ctl *ctl) bool {
	look, ok := c.q.p.swatchLookOf(c.node)
	if !ok {
		return false
	}
	r, ok := c.q.p.facePart(c.node, ctl, ControlPartColorSwatch)
	if !ok || !(r.W > 0 && r.H > 0) {
		return true
	}
	// The part's rectangle is in page coordinates; the painter's boxes may be
	// offset from them by scrolling, so it is placed from the content box.
	if cr, ok := c.q.p.contentRect(c.node); ok {
		r.X, r.Y = r.X-cr.X+c.g.cb.X, r.Y-cr.Y+c.g.cb.Y
	}
	r = c.q.snapRect(r.X, r.Y, r.W, r.H)
	var rad Radii
	if look.sw != nil {
		rad = outerRadii(look.sw, r.W, r.H)
	}
	if col, ok := cssColor(ctl.value, Color{}); ok {
		if c.off {
			col.A *= 0.4
		}
		c.q.fillBox(c.node, partControl, 61, r, rad, SolidPaint(col))
	}
	if look.border != ([4]BorderSide{}) {
		c.q.l.SetNode(c.node)
		c.q.l.DrawBorder(c.q.uid(c.node, partControl, 62), r, rad, look.border)
	}
	return true
}
