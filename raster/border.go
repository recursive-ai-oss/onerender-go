package raster

import (
	"image/color"
	"math"

	"recursiveai.org/go/oneimage"
	"recursiveai.org/go/onerender"
)

// bgeo is the geometry of one border: the outer edge, the widths and the
// corners the diagonals run between (CSS Backgrounds 3 section 5.3).
type bgeo struct {
	rc    onerender.Rect
	ra    onerender.Radii
	w     [4]float64 // top, right, bottom, left
	round bool
	oc    [4][2]float64 // outer corners: top-left, top-right, bottom-right, bottom-left
	ic    [4][2]float64 // inner corners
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

// at returns the point of corner c a fraction f of the way from the outer
// corner to the inner one.
func (g *bgeo) at(c int, f float64) (float64, float64) {
	o, i := g.oc[c], g.ic[c]
	return o[0] + f*(i[0]-o[0]), o[1] + f*(i[1]-o[1])
}

// inset returns the rectangle and radii pulled in by a fraction f of the
// side widths, and false when nothing is left.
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
	// Radii that no longer fit the inset box are scaled down together, as for
	// any rounded rectangle (CSS Backgrounds 3 section 5.5); otherwise the
	// inner edge of a thick border runs outside its own box.
	return r, ra.Limit(r.W, r.H), true
}

func (g *bgeo) shape(f float64) (oneimage.Path, bool) {
	r, ra, ok := g.inset(f)
	if !ok {
		return oneimage.Path{}, false
	}
	if ra.IsZero() {
		return rectPath(r), true
	}
	return rrectPath(r, ra), true
}

// ring is the area between the outlines at fractions fa and fb of the
// widths, as one even-odd path.
func (g *bgeo) ring(fa, fb float64) oneimage.Path {
	outer, _ := g.shape(fa)
	inner, ok := g.shape(fb)
	if !ok {
		return outer
	}
	var b oneimage.PathBuilder
	b.AddPath(outer)
	b.AddPath(inner)
	p, err := b.Path()
	if err != nil {
		return outer
	}
	return p
}

func poly(pts [][2]float64) oneimage.Path {
	var b oneimage.PathBuilder
	for i, p := range pts {
		if i == 0 {
			b.MoveTo(p[0], p[1])
		} else {
			b.LineTo(p[0], p[1])
		}
	}
	b.Close()
	p, err := b.Path()
	if err != nil {
		return oneimage.Path{}
	}
	return p
}

// wedge is the polygon of the sides a through b (clockwise from the top)
// between the corner diagonals. With deep set the inner points are pushed
// well past the inner edge so the whole of a rounded ring is inside.
func (g *bgeo) wedge(a, b int, fa, fb float64, deep bool) oneimage.Path {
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
	return poly(pts)
}

// region is the part of the ring between fractions fa and fb that belongs to
// the sides a through b.
func (g *bgeo) region(a, b int, fa, fb float64) oneimage.Path {
	full := (b-a+4)%4 == 3
	if full {
		return g.ring(fa, fb)
	}
	if !g.round {
		return g.wedge(a, b, fa, fb, false)
	}
	p, err := g.ring(fa, fb).Intersect(g.wedge(a, b, 0, 1, true), oneimage.WithRule(oneimage.FillEvenOdd))
	if err != nil {
		return g.wedge(a, b, fa, fb, false)
	}
	return p
}

func (r *renderer) drawBorder(i int, it *onerender.Item) {
	d := r.l.BorderOf(i)
	var w [4]float64
	for k, s := range d.Sides {
		if s.Width > 0 && s.Style != onerender.BorderNone && s.Style != onerender.BorderHidden && s.Color.A > 0 {
			w[k] = s.Width
		}
	}
	// The ring is shaped by the widths of every side, drawn or not.
	var all [4]float64
	for k, s := range d.Sides {
		all[k] = s.Width
	}
	g := newBGeo(it.Rect, it.Radii, all)
	if !g.round && !(all[0] > 0 || all[1] > 0 || all[2] > 0 || all[3] > 0) {
		return
	}
	type solidPart struct {
		c  color.NRGBA
		ok bool
	}
	var solid [4]solidPart
	var other [4]bool
	for k, s := range d.Sides {
		if w[k] == 0 {
			continue
		}
		c := toNRGBA(s.Color)
		topleft := k == 0 || k == 3
		lt, dk := onerender.BorderShades(s.Color)
		switch s.Style {
		case onerender.BorderSolid:
			solid[k] = solidPart{c, true}
		case onerender.BorderInset:
			c = toNRGBA(lt)
			if topleft {
				c = toNRGBA(dk)
			}
			solid[k] = solidPart{c, true}
		case onerender.BorderOutset:
			c = toNRGBA(lt)
			if !topleft {
				c = toNRGBA(dk)
			}
			solid[k] = solidPart{c, true}
		case onerender.BorderDouble:
			// A double border thinner than three CSS px draws solid (observed in
			// browsers). The width in the list was floored to whole device
			// pixels, so half a device pixel brings it back to the CSS width.
			if float64(w[k]*r.dpr)+0.5 < 3*r.dpr {
				solid[k] = solidPart{c, true}
			} else {
				other[k] = true
			}
		default:
			other[k] = true
		}
	}
	// Bevelled borders share their corner pixels between two shades with no
	// background in between: the ring is laid in the colour of the first side
	// and the sides of the other shade are drawn over it, so a pixel on the
	// diagonal is the mean of the two shades (observed in browsers).
	bevel := false
	for _, s := range d.Sides {
		switch s.Style {
		case onerender.BorderInset, onerender.BorderOutset:
			bevel = true
		}
	}
	if bevel && solid[0].ok && solid[1].ok && solid[2].ok && solid[3].ok {
		r.fillBorderRegion(g, it.Rect, 0, 3, 0, 1, solid[0].c)
	}
	// Four groove or ridge sides lay each half of the ring the same way.
	grooves := w[0] > 0 && w[1] > 0 && w[2] > 0 && w[3] > 0
	for _, s := range d.Sides {
		if s.Style != onerender.BorderGroove && s.Style != onerender.BorderRidge {
			grooves = false
		}
	}
	if grooves {
		for half := 0; half < 2; half++ {
			fa := float64(half) * 0.5
			var c [4]color.NRGBA
			for k, s := range d.Sides {
				lt, dk := onerender.BorderShades(s.Color)
				outerDark := k == 0 || k == 3
				if s.Style == onerender.BorderRidge {
					outerDark = !outerDark
				}
				if outerDark == (half == 0) {
					c[k] = toNRGBA(dk)
				} else {
					c[k] = toNRGBA(lt)
				}
			}
			r.fillBorderRegion(g, it.Rect, 0, 3, fa, fa+0.5, c[0])
			for k := 0; k < 4; k++ {
				if c[k] == c[0] {
					continue
				}
				// A run of neighbouring sides in the other shade is one shape.
				if c[(k+3)%4] == c[k] {
					continue
				}
				a, b := k, k
				for n := 0; n < 3 && c[(b+1)%4] == c[k]; n++ {
					b = (b + 1) % 4
				}
				r.fillBorderRegion(g, it.Rect, a, b, fa, fa+0.5, c[k])
			}
		}
	}
	// Runs of neighbouring sides with one colour paint as one shape, so no
	// seam shows along the diagonals between them.
	var done [4]bool
	for start := 0; start < 4; start++ {
		if !solid[start].ok || done[start] {
			continue
		}
		// Begin at the first side of a run: step back while the previous
		// side joins it.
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
		r.fillBorderRegion(g, it.Rect, a, b, 0, 1, solid[a].c)
	}
	if !g.round && !bevel && solid[0].ok && solid[1].ok && solid[2].ok && solid[3].ok {
		r.partitionBorderJoins(it.Rect, w, [4]color.NRGBA{solid[0].c, solid[1].c, solid[2].c, solid[3].c})
	}
	// Four equal double sides paint as two whole rings, so no seam shows
	// along the corner diagonals.
	if r.doubleRing(d, g, it.Rect, w, other) {
		return
	}
	for k := 0; k < 4; k++ {
		if !other[k] {
			continue
		}
		s := d.Sides[k]
		c := toNRGBA(s.Color)
		topleft := k == 0 || k == 3
		lt, dk := onerender.BorderShades(s.Color)
		switch s.Style {
		case onerender.BorderDouble:
			// The two lines are whole device pixels wide (a third of the
			// width, rounded, at least one) so their edges stay crisp.
			t := 1.0 / 3
			if d := float64(w[k] * r.dpr); d >= 3 {
				t = math.Max(math.Floor(d/3+0.5), 1) / d
			}
			r.fillBorderRegion(g, it.Rect, k, k, 0, t, c)
			r.fillBorderRegion(g, it.Rect, k, k, 1-t, 1, c)
		case onerender.BorderGroove, onerender.BorderRidge:
			if grooves {
				continue
			}
			outerDark := topleft
			if s.Style == onerender.BorderRidge {
				outerDark = !outerDark
			}
			o, in := toNRGBA(lt), toNRGBA(dk)
			if outerDark {
				o, in = in, o
			}
			r.fillBorderRegion(g, it.Rect, k, k, 0, 0.5, o)
			r.fillBorderRegion(g, it.Rect, k, k, 0.5, 1, in)
		case onerender.BorderDashed, onerender.BorderDotted:
			r.strokeBorderSide(g, it.Rect, it.Radii, k, s, c, all)
		}
	}
}

func (r *renderer) fillBorderRegion(g *bgeo, rc onerender.Rect, a, b int, fa, fb float64, c color.NRGBA) {
	if c.A == 0 {
		return
	}
	p := g.region(a, b, fa, fb)
	rule := onerender.FillEvenOdd
	if (b-a+4)%4 != 3 {
		rule = onerender.FillNonZero
	}
	if g.round && (b-a+4)%4 != 3 {
		rule = onerender.FillEvenOdd
	}
	r.fill(p, rule, oneimage.SolidBrush(c), onerender.Rect{X: rc.X - 1, Y: rc.Y - 1, W: rc.W + 2, H: rc.H + 2}, nil)
}

// strokeBorderSide draws a dashed or dotted side as a stroke along the middle
// of the ring, cut to the side's part of it.
func (r *renderer) strokeBorderSide(g *bgeo, rc onerender.Rect, ra onerender.Radii, k int, s onerender.BorderSide, c color.NRGBA, all [4]float64) {
	w := s.Width
	if ra.IsZero() && all[(k+1)%4] == 0 && all[(k+2)%4] == 0 && all[(k+3)%4] == 0 {
		r.strokeLoneSide(rc, k, s, c)
		return
	}
	ug := newBGeo(rc, ra, [4]float64{w, w, w, w})
	mid, mra, ok := ug.inset(0.5)
	if !ok {
		mid = onerender.Rect{X: rc.X + rc.W/2, Y: rc.Y + rc.H/2}
	}
	var path oneimage.Path
	if mra.IsZero() {
		path = rectPath(mid)
	} else {
		path = rrectPath(mid, mra)
	}
	pen := oneimage.SolidPen(c, w)
	if s.Style == onerender.BorderDotted {
		pen = pen.WithCap(oneimage.CapRound).WithDash([]float64{0.001, 2 * w}, 0)
	} else {
		pen = pen.WithDash([]float64{2 * w, w}, 0)
	}
	wedge := g.wedge(k, k, 0, 1, true).Transform(r.devM())
	db := r.localBounds(onerender.Rect{X: rc.X - 1, Y: rc.Y - 1, W: rc.W + 2, H: rc.H + 2})
	co, ok2 := r.clipFor(db, &wedge)
	if !ok2 {
		return
	}
	opts := append(co, oneimage.WithTransform(r.devM()))
	if err := r.cur.pm.StrokePath(pen, path, opts...); err != nil {
		r.fail(err)
	}
}

// strokeLoneSide draws a dashed or dotted side that has no neighbours as a
// straight line along its middle, from its start (top to bottom, or left to
// right), so the pattern does not depend on which side of a box carries it
// and a box as thin as its border still shows the line.
func (r *renderer) strokeLoneSide(rc onerender.Rect, k int, s onerender.BorderSide, c color.NRGBA) {
	w := s.Width
	var x0, y0, x1, y1 float64
	switch k {
	case 0:
		x0, y0, x1, y1 = rc.X, rc.Y+w/2, rc.X+rc.W, rc.Y+w/2
	case 1:
		x0, y0, x1, y1 = rc.X+rc.W-w/2, rc.Y, rc.X+rc.W-w/2, rc.Y+rc.H
	case 2:
		x0, y0, x1, y1 = rc.X, rc.Y+rc.H-w/2, rc.X+rc.W, rc.Y+rc.H-w/2
	default:
		x0, y0, x1, y1 = rc.X+w/2, rc.Y, rc.X+w/2, rc.Y+rc.H
	}
	var pb oneimage.PathBuilder
	pb.MoveTo(x0, y0)
	pb.LineTo(x1, y1)
	pen := oneimage.SolidPen(c, w)
	if s.Style == onerender.BorderDotted {
		pen = pen.WithCap(oneimage.CapRound).WithDash([]float64{0.001, 2 * w}, 0)
	} else {
		pen = pen.WithDash([]float64{2 * w, w}, 0)
	}
	db := r.localBounds(onerender.Rect{X: rc.X - 1, Y: rc.Y - 1, W: rc.W + 2, H: rc.H + 2})
	co, ok := r.clipFor(db, nil)
	if !ok {
		return
	}
	opts := append(co, oneimage.WithTransform(r.devM()))
	path, err := pb.Path()
	if err != nil {
		return
	}
	if err := r.cur.pm.StrokePath(pen, path, opts...); err != nil {
		r.fail(err)
	}
}

// doubleRing paints a border whose four sides are the same double line as
// two rings and reports true, or reports false when the sides differ.
func (r *renderer) doubleRing(d *onerender.BorderData, g *bgeo, rc onerender.Rect, w [4]float64, other [4]bool) bool {
	for k := 0; k < 4; k++ {
		if !other[k] || d.Sides[k].Style != onerender.BorderDouble || d.Sides[k].Color != d.Sides[0].Color || w[k] != w[0] {
			return false
		}
	}
	t := 1.0 / 3
	if dw := float64(w[0] * r.dpr); dw >= 3 {
		t = math.Max(math.Floor(dw/3+0.5), 1) / dw
	}
	c := toNRGBA(d.Sides[0].Color)
	r.fillBorderRegion(g, rc, 0, 3, 0, t, c)
	r.fillBorderRegion(g, rc, 0, 3, 1-t, 1, c)
	return true
}

// partitionBorderJoins gives the pixels along the diagonal where two solid
// sides of different opaque colours meet the exact share of each colour: the
// sides split the pixel by the area of the diagonal's two parts, with nothing of
// the background between them (observed in browsers). Drawing each side with
// anti-aliased edges would let the background show through, since the second
// edge blends over a pixel the first covers only in part. rc is the border box
// in CSS px and w the side widths; sides are top, right, bottom, left.
func (r *renderer) partitionBorderJoins(rc onerender.Rect, w [4]float64, cols [4]color.NRGBA) {
	x0, y0 := rc.X*r.dpr, rc.Y*r.dpr
	x1, y1 := (rc.X+rc.W)*r.dpr, (rc.Y+rc.H)*r.dpr
	wt, wr, wb, wl := w[0]*r.dpr, w[1]*r.dpr, w[2]*r.dpr, w[3]*r.dpr
	whole := func(v float64) bool { return math.Abs(v-math.Round(v)) < 1e-6 }
	for _, v := range [...]float64{x0, y0, x1, y1, wt, wr, wb, wl} {
		if !whole(v) {
			return
		}
	}
	// Each corner: its outer and inner points, the sides that meet there and a
	// point on the first side's outer edge, which tells the first side's half
	// of the diagonal from the other's.
	type corner struct {
		ox, oy, ix, iy float64
		a, b           int
		rx, ry         float64
	}
	corners := [4]corner{
		{x0, y0, x0 + wl, y0 + wt, 0, 3, x0 + wl, y0},
		{x1, y0, x1 - wr, y0 + wt, 0, 1, x1 - wr, y0},
		{x1, y1, x1 - wr, y1 - wb, 2, 1, x1 - wr, y1},
		{x0, y1, x0 + wl, y1 - wb, 2, 3, x0 + wl, y1},
	}
	for _, c := range corners {
		ca, cb := cols[c.a], cols[c.b]
		if ca == cb || ca.A != 255 || cb.A != 255 {
			continue
		}
		dx, dy := c.ix-c.ox, c.iy-c.oy
		cross := func(px, py float64) float64 { return dx*(py-c.oy) - dy*(px-c.ox) }
		sign := 1.0
		if cross(c.rx, c.ry) < 0 {
			sign = -1
		}
		lox, hix := math.Min(c.ox, c.ix), math.Max(c.ox, c.ix)
		loy, hiy := math.Min(c.oy, c.iy), math.Max(c.oy, c.iy)
		for py := int(loy); float64(py) < hiy; py++ {
			for px := int(lox); float64(px) < hix; px++ {
				// The share of the pixel on the first side's half of the diagonal.
				fa := halfPlaneShare(float64(px), float64(py), func(x, y float64) float64 { return sign * cross(x, y) })
				// Whole 1/1024ths, so a border and its mirror image add the same
				// exact fractions in either order.
				fa = math.Round(fa*1024) / 1024
				col := color.NRGBA{A: 255}
				col.R = uint8(math.Floor(fa*float64(ca.R) + (1-fa)*float64(cb.R) + 0.5))
				col.G = uint8(math.Floor(fa*float64(ca.G) + (1-fa)*float64(cb.G) + 0.5))
				col.B = uint8(math.Floor(fa*float64(ca.B) + (1-fa)*float64(cb.B) + 0.5))
				pr := onerender.Rect{X: float64(px) / r.dpr, Y: float64(py) / r.dpr, W: 1 / r.dpr, H: 1 / r.dpr}
				r.fill(rectPath(pr), onerender.FillNonZero, oneimage.SolidBrush(col), onerender.Rect{X: pr.X - 1, Y: pr.Y - 1, W: pr.W + 2, H: pr.H + 2}, nil)
			}
		}
	}
}

// halfPlaneShare is the area of the unit square at (x, y) where f, which is
// linear, is not negative.
func halfPlaneShare(x, y float64, f func(x, y float64) float64) float64 {
	pts := [4][2]float64{{x, y}, {x + 1, y}, {x + 1, y + 1}, {x, y + 1}}
	var poly [8][2]float64
	n := 0
	for i := 0; i < 4; i++ {
		p, q := pts[i], pts[(i+1)%4]
		fp, fq := f(p[0], p[1]), f(q[0], q[1])
		if fp >= 0 {
			poly[n] = p
			n++
		}
		if (fp >= 0) != (fq >= 0) {
			t := fp / (fp - fq)
			poly[n] = [2]float64{p[0] + t*(q[0]-p[0]), p[1] + t*(q[1]-p[1])}
			n++
		}
	}
	area := 0.0
	for i := 0; i < n; i++ {
		p, q := poly[i], poly[(i+1)%n]
		area += p[0]*q[1] - q[0]*p[1]
	}
	return math.Abs(area) / 2
}
