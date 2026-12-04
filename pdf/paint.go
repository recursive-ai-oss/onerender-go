package pdf

import (
	"math"

	"recursiveai.org/go/onerender"
)

// useGS selects an extended graphics state with the given alpha and blend
// mode and registers it in the resources.
func (e *emitter) useGS(ca, CA float64, blend string) {
	name, ref := e.w.gstate(ca, CA, blend, nil)
	e.res.gs[name] = ref
	e.c.name(name)
	e.c.raw("gs\n")
}

func (e *emitter) setFill(c onerender.Color) {
	col := [3]float64{float64(c.R), float64(c.G), float64(c.B)}
	if e.fillSet && e.curFill == col {
		return
	}
	e.c.op("rg", col[0], col[1], col[2])
	e.curFill, e.fillSet = col, true
}

func (e *emitter) setStroke(c onerender.Color) {
	e.c.op("RG", float64(c.R), float64(c.G), float64(c.B))
}

// solid paints with one colour: shape writes the path, rule is "f" or "f*".
func (e *emitter) solid(c onerender.Color, shape func(), rule string) {
	if !(c.A > 0) {
		return
	}
	a := float64(c.A)
	if a < 0.9999 {
		e.q()
		e.useGS(a, a, "")
	}
	e.setFill(c)
	shape()
	e.c.op(rule)
	if a < 0.9999 {
		e.bigQ()
	}
}

// fill writes a rectangle, rounded rectangle or path fill.
func (e *emitter) fill(i int, it *onerender.Item) {
	var shape func()
	rule := "f"
	switch it.Kind {
	case onerender.ItemFillRect:
		shape = func() { e.c.rectOp(it.Rect) }
	case onerender.ItemFillRoundedRect:
		shape = func() { e.c.rrectOp(it.Rect, it.Radii) }
	default:
		p := e.l.PathOf(i)
		shape = func() { e.c.pathOps(p) }
		if it.Rule == onerender.FillEvenOdd {
			rule = "f*"
		}
	}
	e.mark(it.Root, "")
	if it.Paint.Kind == onerender.PaintSolid {
		e.solid(it.Paint.Color, shape, rule)
		return
	}
	e.gradientFill(it, shape, rule)
}

// ---- borders -----------------------------------------------------------

// bgeo is the geometry of one border (CSS Backgrounds 3 section 5.3).
type bgeo struct {
	rc    onerender.Rect
	ra    onerender.Radii
	w     [4]float64
	round bool
	oc    [4][2]float64
	ic    [4][2]float64
	deep  float64
}

func newBGeo(rc onerender.Rect, ra onerender.Radii, w [4]float64) *bgeo {
	g := &bgeo{rc: rc, ra: ra, w: w, round: !ra.IsZero()}
	x0, y0, x1, y1 := rc.X, rc.Y, rc.X+rc.W, rc.Y+rc.H
	g.oc = [4][2]float64{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
	ix0, ix1 := x0+w[3], x1-w[1]
	iy0, iy1 := y0+w[0], y1-w[2]
	if ix0 > ix1 {
		s := w[3] + w[1]
		ix0 = x0 + rc.W*w[3]/s
		ix1 = ix0
	}
	if iy0 > iy1 {
		s := w[0] + w[2]
		iy0 = y0 + rc.H*w[0]/s
		iy1 = iy0
	}
	g.ic = [4][2]float64{{ix0, iy0}, {ix1, iy0}, {ix1, iy1}, {ix0, iy1}}
	for _, v := range ra {
		g.deep = math.Max(g.deep, v)
	}
	g.deep = g.deep*1.5 + 2
	return g
}

func (g *bgeo) at(c int, f float64) (float64, float64) {
	o, i := g.oc[c], g.ic[c]
	return o[0] + f*(i[0]-o[0]), o[1] + f*(i[1]-o[1])
}

// inset returns the rectangle and radii pulled in by a fraction f of the side
// widths.
func (g *bgeo) inset(f float64) (onerender.Rect, onerender.Radii, bool) {
	r := onerender.Rect{X: g.rc.X + f*g.w[3], Y: g.rc.Y + f*g.w[0], W: g.rc.W - f*(g.w[3]+g.w[1]), H: g.rc.H - f*(g.w[0]+g.w[2])}
	if !(r.W > 0 && r.H > 0) {
		return r, onerender.Radii{}, false
	}
	sub := func(v, d float64) float64 { return math.Max(0, v-f*d) }
	ra := onerender.Radii{
		sub(g.ra[0], g.w[3]), sub(g.ra[1], g.w[0]),
		sub(g.ra[2], g.w[1]), sub(g.ra[3], g.w[0]),
		sub(g.ra[4], g.w[1]), sub(g.ra[5], g.w[2]),
		sub(g.ra[6], g.w[3]), sub(g.ra[7], g.w[2]),
	}
	return r, ra, true
}

// shapeOp writes the outline at fraction f of the widths.
func (g *bgeo) shapeOp(c *content, f float64) bool {
	r, ra, ok := g.inset(f)
	if !ok {
		return false
	}
	c.rrectOp(r, ra)
	return true
}

// ringOp writes the area between fractions fa and fb as an even-odd path.
func (g *bgeo) ringOp(c *content, fa, fb float64) {
	g.shapeOp(c, fa)
	g.shapeOp(c, fb)
}

// wedgePts is the polygon of sides a through b between the corner diagonals.
func (g *bgeo) wedgePts(a, b int, fa, fb float64, deep bool) [][2]float64 {
	n := (b-a+4)%4 + 1
	var pts [][2]float64
	oa := func(c int) [2]float64 { x, y := g.at(c%4, fa); return [2]float64{x, y} }
	ib := func(c int) [2]float64 {
		x, y := g.at(c%4, fb)
		if deep {
			o, i := g.oc[c%4], g.ic[c%4]
			dx, dy := i[0]-o[0], i[1]-o[1]
			l := math.Hypot(dx, dy)
			if l > 0 {
				x, y = i[0]+dx/l*g.deep, i[1]+dy/l*g.deep
			} else {
				x, y = i[0], i[1]
			}
		}
		return [2]float64{x, y}
	}
	pts = append(pts, oa(a))
	for k := 0; k <= n; k++ {
		pts = append(pts, ib(a+k))
	}
	for k := n; k >= 1; k-- {
		pts = append(pts, oa(a+k))
	}
	return pts
}

func darken(c onerender.Color) onerender.Color {
	f := func(v float32) float32 { return float32(math.Floor(float64(v)*255*2/3+0.5) / 255) }
	return onerender.Color{R: f(c.R), G: f(c.G), B: f(c.B), A: c.A}
}

// fillRegion fills the part of the ring between fractions fa and fb that
// belongs to sides a through b.
func (e *emitter) fillRegion(g *bgeo, a, b int, fa, fb float64, col onerender.Color) {
	if !(col.A > 0) {
		return
	}
	full := (b-a+4)%4 == 3
	alpha := float64(col.A)
	if alpha < 0.9999 {
		e.q()
		e.useGS(alpha, alpha, "")
	}
	e.setFill(col)
	switch {
	case full:
		g.ringOp(&e.c, fa, fb)
		e.c.op("f*")
	case !g.round:
		e.c.polyOp(g.wedgePts(a, b, fa, fb, false))
		e.c.op("f")
	default:
		e.q()
		e.c.polyOp(g.wedgePts(a, b, 0, 1, true))
		e.c.op("W")
		e.c.op("n")
		g.ringOp(&e.c, fa, fb)
		e.c.op("f*")
		e.bigQ()
	}
	if alpha < 0.9999 {
		e.bigQ()
	}
}

func (e *emitter) border(i int, it *onerender.Item) {
	d := e.l.BorderOf(i)
	if d == nil {
		return
	}
	var w [4]float64
	var all [4]float64
	for k, s := range d.Sides {
		all[k] = s.Width
		if s.Width > 0 && s.Style != onerender.BorderNone && s.Style != onerender.BorderHidden && s.Color.A > 0 {
			w[k] = s.Width
		}
	}
	g := newBGeo(it.Rect, it.Radii, all)
	if !g.round && !(all[0] > 0 || all[1] > 0 || all[2] > 0 || all[3] > 0) {
		return
	}
	e.mark(it.Root, "")
	type solidPart struct {
		c  onerender.Color
		ok bool
	}
	var solid [4]solidPart
	var other [4]bool
	for k, s := range d.Sides {
		if w[k] == 0 {
			continue
		}
		c := s.Color
		topleft := k == 0 || k == 3
		switch s.Style {
		case onerender.BorderSolid:
			solid[k] = solidPart{c, true}
		case onerender.BorderInset:
			if topleft {
				c = darken(c)
			}
			solid[k] = solidPart{c, true}
		case onerender.BorderOutset:
			if !topleft {
				c = darken(c)
			}
			solid[k] = solidPart{c, true}
		case onerender.BorderDouble:
			// A double border thinner than three device pixels draws solid
			// (observed in browsers).
			if w[k] < 3 {
				solid[k] = solidPart{c, true}
			} else {
				other[k] = true
			}
		default:
			other[k] = true
		}
	}
	var done [4]bool
	for start := 0; start < 4; start++ {
		if !solid[start].ok || done[start] {
			continue
		}
		a := start
		for k := 0; k < 3; k++ {
			p := (a + 3) % 4
			if solid[p].ok && solid[p].c == solid[start].c && !done[p] {
				a = p
			} else {
				break
			}
		}
		b := a
		done[a] = true
		for k := 0; k < 3; k++ {
			nx := (b + 1) % 4
			if solid[nx].ok && solid[nx].c == solid[a].c && !done[nx] {
				b = nx
				done[nx] = true
			} else {
				break
			}
		}
		e.fillRegion(g, a, b, 0, 1, solid[a].c)
	}
	for k := 0; k < 4; k++ {
		if !other[k] {
			continue
		}
		s := d.Sides[k]
		c := s.Color
		topleft := k == 0 || k == 3
		switch s.Style {
		case onerender.BorderDouble:
			t := 1.0 / 3
			e.fillRegion(g, k, k, 0, t, c)
			e.fillRegion(g, k, k, 1-t, 1, c)
		case onerender.BorderGroove, onerender.BorderRidge:
			outerDark := topleft
			if s.Style == onerender.BorderRidge {
				outerDark = !outerDark
			}
			o, in := c, darken(c)
			if outerDark {
				o, in = in, o
			}
			e.fillRegion(g, k, k, 0, 0.5, o)
			e.fillRegion(g, k, k, 0.5, 1, in)
		case onerender.BorderDashed, onerender.BorderDotted:
			e.strokeSide(g, it, k, s)
		}
	}
}

// strokeSide draws a dashed or dotted side as a stroke along the middle of
// the ring, cut to the side's part of it.
func (e *emitter) strokeSide(g *bgeo, it *onerender.Item, k int, s onerender.BorderSide) {
	w := s.Width
	ug := newBGeo(it.Rect, it.Radii, [4]float64{w, w, w, w})
	mid, mra, ok := ug.inset(0.5)
	if !ok {
		return
	}
	e.q()
	e.c.polyOp(g.wedgePts(k, k, 0, 1, true))
	e.c.op("W")
	e.c.op("n")
	a := float64(s.Color.A)
	if a < 0.9999 {
		e.useGS(a, a, "")
	}
	e.setStroke(s.Color)
	e.c.op("w", w)
	if s.Style == onerender.BorderDotted {
		e.c.op("J", 1)
		e.c.raw("[0 ")
		e.c.num(2 * w)
		e.c.raw("] 0 d\n")
	} else {
		e.c.raw("[")
		e.c.num(2 * w)
		e.c.num(w)
		e.c.raw("] 0 d\n")
	}
	e.c.rrectOp(mid, mra)
	e.c.op("S")
	e.bigQ()
}

// ---- box shadows -------------------------------------------------------

func growRadii(ra onerender.Radii, d float64) onerender.Radii {
	for i := range ra {
		if ra[i] > 0 {
			ra[i] = math.Max(0, ra[i]+d)
		}
	}
	return ra
}

func (e *emitter) shadow(i int, it *onerender.Item) {
	d := e.l.ShadowOf(i)
	if d == nil || !(d.Color.A > 0) {
		return
	}
	if d.Blur > 0 {
		e.islandLeaf(i, it)
		return
	}
	e.mark(it.Root, "")
	if !d.Inset {
		r := onerender.Rect{X: it.Rect.X + d.Offset[0] - d.Spread, Y: it.Rect.Y + d.Offset[1] - d.Spread, W: it.Rect.W + 2*d.Spread, H: it.Rect.H + 2*d.Spread}
		if !(r.W > 0 && r.H > 0) {
			return
		}
		ra := growRadii(it.Radii, d.Spread)
		e.q()
		// Everything but the border box.
		e.c.rectOp(grow(unionR(r, it.Rect), 4))
		e.c.rrectOp(it.Rect, it.Radii)
		e.c.op("W*")
		e.c.op("n")
		e.solid(d.Color, func() { e.c.rrectOp(r, ra) }, "f")
		e.bigQ()
		return
	}
	hole := onerender.Rect{X: it.Rect.X + d.Offset[0] + d.Spread, Y: it.Rect.Y + d.Offset[1] + d.Spread, W: it.Rect.W - 2*d.Spread, H: it.Rect.H - 2*d.Spread}
	e.q()
	e.c.rrectOp(it.Rect, it.Radii)
	e.c.op("W")
	e.c.op("n")
	e.solid(d.Color, func() {
		e.c.rectOp(grow(it.Rect, 1))
		if hole.W > 0 && hole.H > 0 {
			e.c.rrectOp(hole, growRadii(it.Radii, -d.Spread))
		}
	}, "f*")
	e.bigQ()
}
