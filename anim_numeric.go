package onerender

import "strconv"

// applyNumeric is applyCompositorOnly for an element on the compositor path,
// worked out from its numeric tracks without making text of values to parse
// and mix again: the transform text is the only thing allocated, and only
// when it changed. It reports false when the general path has to run, in the
// cases applyCompositorOnly names and when a translation holds a percentage,
// which the text must keep for a box that is resized.
func (e *animEngine) applyNumeric(an *animNode, now float64) bool {
	if an.comp == nil {
		e.compile(an)
	}
	c := an.comp
	if !c.ok || an.cs == nil || an.base == nil || !an.instOK {
		return false
	}
	p := e.p
	cur := p.tree.Style(an.id)
	b := an.base
	if cur == nil || b.effZoom() != 1 || indexOf(b.Transform, motionToken) >= 0 {
		return false
	}
	if v := an.cs.Get("offset-path"); v != "" && v != "none" {
		return false
	}
	buf := e.txtBuf[:0]
	n := 0
	num := func(v float64, unit string) {
		buf = strconv.AppendFloat(buf, v, 'f', -1, 64)
		buf = append(buf, unit...)
	}
	// translate, rotate and scale come before the transform list
	// (CSS Transforms 2 section 3).
	for _, pi := range [...]int{cpTranslate, cpRotate, cpScale, cpTransform} {
		l := c.value(pi, now)
		for i := 0; i < l.n; i++ {
			f := &l.f[i]
			if n > 0 {
				buf = append(buf, ' ')
			}
			n++
			switch f.k {
			case cfTranslate:
				if f.v[1] != 0 || f.v[3] != 0 {
					return false
				}
				buf = append(buf, "translate("...)
				num(f.v[0], "px,")
				num(f.v[2], "px)")
			case cfScale:
				buf = append(buf, "scale("...)
				num(f.v[0], ",")
				num(f.v[1], ")")
			case cfRotate:
				buf = append(buf, "rotate("...)
				num(f.v[0], "deg)")
			case cfSkew:
				buf = append(buf, "skew("...)
				num(f.v[0], "deg,")
				num(f.v[1], "deg)")
			default:
				return false
			}
		}
	}
	e.txtBuf = buf
	if (cur.Transform != "") != (n > 0) || cur.Paint.Perspective != b.Paint.Perspective {
		return false
	}
	op := c.opacityAt(now)
	if cur.Opacity != op || cur.Transform != string(buf) {
		tr := cur.Transform
		if tr != string(buf) {
			tr = string(buf)
		}
		cur.Transform, cur.Opacity = tr, op
		if bx := p.boxOfNode(an.id); bx != nil && bx.Style != cur {
			bx.Style.Transform, bx.Style.Opacity = tr, op
		}
	}
	return true
}
