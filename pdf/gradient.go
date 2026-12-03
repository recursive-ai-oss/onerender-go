package pdf

import (
	"fmt"
	"math"
	"strings"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
)

// seg is one linear piece of a colour ramp.
type seg struct {
	t0, t1 float64
	c0, c1 [4]float64 // r g b a
}

func stopRGBA(c onerender.Color) [4]float64 {
	return [4]float64{float64(c.R), float64(c.G), float64(c.B), float64(c.A)}
}

func lerp4(a, b [4]float64, f float64) [4]float64 {
	var o [4]float64
	for i := range o {
		o[i] = a[i] + float64(f*(b[i]-a[i]))
	}
	return o
}

// ramp turns stops into segments over their own range; offsets are assumed
// not to decrease.
func ramp(stops []onerender.GradientStop) []seg {
	var out []seg
	for i := 0; i+1 < len(stops); i++ {
		a, b := stops[i], stops[i+1]
		if !(b.Offset > a.Offset) {
			continue
		}
		out = append(out, seg{a.Offset, b.Offset, stopRGBA(a.Color), stopRGBA(b.Color)})
	}
	return out
}

// colorAt returns the colour of the ramp at t (the end colours hold outside).
func colorAt(stops []onerender.GradientStop, t float64) [4]float64 {
	if t <= stops[0].Offset {
		return stopRGBA(stops[0].Color)
	}
	for i := 0; i+1 < len(stops); i++ {
		a, b := stops[i], stops[i+1]
		if t <= b.Offset {
			if !(b.Offset > a.Offset) {
				return stopRGBA(b.Color)
			}
			return lerp4(stopRGBA(a.Color), stopRGBA(b.Color), (t-a.Offset)/(b.Offset-a.Offset))
		}
	}
	return stopRGBA(stops[len(stops)-1].Color)
}

// clipSegs keeps the part of the segments inside [lo, hi].
func clipSegs(in []seg, lo, hi float64) []seg {
	var out []seg
	for _, s := range in {
		if s.t1 <= lo || s.t0 >= hi {
			continue
		}
		if s.t0 < lo {
			f := (lo - s.t0) / (s.t1 - s.t0)
			s.c0 = lerp4(s.c0, s.c1, f)
			s.t0 = lo
		}
		if s.t1 > hi {
			f := (hi - s.t0) / (s.t1 - s.t0)
			s.c1 = lerp4(s.c0, s.c1, f)
			s.t1 = hi
		}
		out = append(out, s)
	}
	return out
}

const maxRampSegs = 4096

// funcObj writes the colour (alpha false) or opacity (alpha true) function of
// the segments over [d0, d1] as a stitching function and returns it. The
// first and last colours extend the ramp to the whole domain.
func (e *emitter) funcObj(segs []seg, d0, d1 float64, alpha bool) (onepdf.Object, error) {
	comp := func(c [4]float64) *onepdf.Array {
		if alpha {
			return onepdf.NewArray(onepdf.Real(c[3]))
		}
		return onepdf.NewArray(onepdf.Real(c[0]), onepdf.Real(c[1]), onepdf.Real(c[2]))
	}
	var fns, bounds, enc []onepdf.Object
	add := func(t0, t1 float64, c0, c1 [4]float64) {
		f := onepdf.NewDict()
		f.Set("FunctionType", onepdf.Int(2))
		f.Set("Domain", onepdf.NewArray(onepdf.Int(0), onepdf.Int(1)))
		f.Set("C0", comp(c0))
		f.Set("C1", comp(c1))
		f.Set("N", onepdf.Int(1))
		if len(fns) > 0 {
			bounds = append(bounds, onepdf.Real(t0))
		}
		fns = append(fns, f)
		enc = append(enc, onepdf.Int(0), onepdf.Int(1))
	}
	last := d0
	var lastC [4]float64
	if len(segs) == 0 {
		return nil, fmt.Errorf("no segments")
	}
	if segs[0].t0 > d0 {
		add(d0, segs[0].t0, segs[0].c0, segs[0].c0)
		last = segs[0].t0
	}
	for _, s := range segs {
		if s.t0 > last {
			add(last, s.t0, lastC, lastC)
		}
		add(s.t0, s.t1, s.c0, s.c1)
		last, lastC = s.t1, s.c1
	}
	if last < d1 {
		add(last, d1, lastC, lastC)
	}
	st := onepdf.NewDict()
	st.Set("FunctionType", onepdf.Int(3))
	st.Set("Domain", onepdf.NewArray(onepdf.Real(d0), onepdf.Real(d1)))
	st.Set("Functions", onepdf.NewArray(fns...))
	st.Set("Bounds", onepdf.NewArray(bounds...))
	st.Set("Encode", onepdf.NewArray(enc...))
	return st, nil
}

func hasAlpha(stops []onerender.GradientStop) bool {
	for _, s := range stops {
		if s.Color.A < 0.9999 {
			return true
		}
	}
	return false
}

func avgColor(stops []onerender.GradientStop) onerender.Color {
	var s [4]float64
	for _, st := range stops {
		c := stopRGBA(st.Color)
		for i := range s {
			s[i] += c[i]
		}
	}
	n := float64(len(stops))
	return onerender.Color{R: float32(s[0] / n), G: float32(s[1] / n), B: float32(s[2] / n), A: float32(s[3] / n)}
}

// gradientFill paints the shape with a gradient: the shape clips, and a
// shading fills it.
func (e *emitter) gradientFill(it *onerender.Item, shape func(), rule string) {
	g, stops := e.l.GradientOf(it.Paint.Gradient)
	if g == nil || len(stops) == 0 {
		return
	}
	clipOp := "W"
	if rule == "f*" {
		clipOp = "W*"
	}
	bounds := it.Rect
	if len(stops) == 1 || (g.Kind != onerender.PaintConic && !(stops[len(stops)-1].Offset > stops[0].Offset) && !g.Repeating) {
		e.solid(stops[len(stops)-1].Color, shape, rule)
		return
	}
	if g.Kind == onerender.PaintConic {
		e.conicFill(it, g, stops, shape, clipOp)
		return
	}
	corners := [4][2]float64{{bounds.X, bounds.Y}, {bounds.X + bounds.W, bounds.Y}, {bounds.X + bounds.W, bounds.Y + bounds.H}, {bounds.X, bounds.Y + bounds.H}}
	first, lastO := stops[0].Offset, stops[len(stops)-1].Offset
	period := lastO - first
	var tmin, tmax float64
	var ellipse float64 // y scale of a radial gradient, 0 when none
	cx, cy := g.From[0], g.From[1]
	rx, ry := g.To[0], g.To[1]
	switch g.Kind {
	case onerender.PaintLinear:
		dx, dy := g.To[0]-g.From[0], g.To[1]-g.From[1]
		l2 := float64(dx*dx) + float64(dy*dy)
		if !(l2 > 0) {
			e.solid(stops[len(stops)-1].Color, shape, rule)
			return
		}
		tmin, tmax = math.Inf(1), math.Inf(-1)
		for _, p := range corners {
			t := (float64((p[0]-g.From[0])*dx) + float64((p[1]-g.From[1])*dy)) / l2
			tmin, tmax = math.Min(tmin, t), math.Max(tmax, t)
		}
	default:
		if !(rx > 0 && ry > 0) {
			e.solid(stops[len(stops)-1].Color, shape, rule)
			return
		}
		ellipse = ry / rx
		tmin, tmax = 0, 0
		for _, p := range corners {
			t := math.Hypot((p[0]-cx)/rx, (p[1]-cy)/ry)
			tmax = math.Max(tmax, t)
		}
	}
	var segs []seg
	var d0, d1 float64
	if g.Repeating && period > 0 {
		k0 := math.Floor((tmin - first) / period)
		k1 := math.Ceil((tmax - first) / period)
		if k1 <= k0 {
			k1 = k0 + 1
		}
		base := ramp(stops)
		if k1-k0 > 4096 || float64(len(base))*(k1-k0) > maxRampSegs {
			e.solid(avgColor(stops), shape, rule)
			return
		}
		for k := k0; k < k1; k++ {
			for _, s := range base {
				s.t0 += float64(k * period)
				s.t1 += float64(k * period)
				segs = append(segs, s)
			}
		}
		d0, d1 = first+float64(k0*period), first+float64(k1*period)
	} else {
		segs = ramp(stops)
		d0, d1 = first, lastO
	}
	if g.Kind == onerender.PaintRadial && d0 < 0 {
		d0 = 0
		segs = clipSegs(segs, 0, d1)
	}
	if len(segs) == 0 || !(d1 > d0) {
		e.solid(stops[len(stops)-1].Color, shape, rule)
		return
	}
	fn, err := e.funcObj(segs, d0, d1, false)
	if err != nil {
		return
	}
	sh := onepdf.NewDict()
	sh.Set("ColorSpace", onepdf.Name("DeviceRGB"))
	sh.Set("Extend", onepdf.NewArray(onepdf.Bool(true), onepdf.Bool(true)))
	var coords *onepdf.Array
	if g.Kind == onerender.PaintLinear {
		dx, dy := g.To[0]-g.From[0], g.To[1]-g.From[1]
		coords = onepdf.NewArray(onepdf.Real(g.From[0]+float64(d0*dx)), onepdf.Real(g.From[1]+float64(d0*dy)), onepdf.Real(g.From[0]+float64(d1*dx)), onepdf.Real(g.From[1]+float64(d1*dy)))
		sh.Set("ShadingType", onepdf.Int(2))
	} else {
		coords = onepdf.NewArray(onepdf.Real(cx), onepdf.Real(cy), onepdf.Real(float64(d0*rx)), onepdf.Real(cx), onepdf.Real(cy), onepdf.Real(float64(d1*rx)))
		sh.Set("ShadingType", onepdf.Int(3))
	}
	sh.Set("Coords", coords)
	sh.Set("Function", fn)
	var mask *onepdf.Dict
	if hasAlpha(stops) {
		afn, err := e.funcObj(segs, d0, d1, true)
		if err == nil {
			ash := onepdf.NewDict()
			ash.Set("ShadingType", sh.Get("ShadingType"))
			ash.Set("ColorSpace", onepdf.Name("DeviceGray"))
			ash.Set("Extend", onepdf.NewArray(onepdf.Bool(true), onepdf.Bool(true)))
			ash.Set("Coords", coords)
			ash.Set("Function", afn)
			mask = ash
		}
	}
	shRef, err := e.w.doc.AddObject(sh)
	if err != nil {
		e.fail(err)
		return
	}
	shName := e.w.nextName("Sh")
	e.res.sh[shName] = shRef
	e.q()
	shape()
	e.c.op(clipOp)
	e.c.op("n")
	if ellipse > 0 && ellipse != 1 {
		e.c.op("cm", 1, 0, 0, ellipse, 0, float64(cy*(1-ellipse)))
	}
	if mask != nil {
		e.softMaskShading(mask, onerender.Rect{X: bounds.X - 1, Y: bounds.Y - 1, W: bounds.W + 2, H: bounds.H + 2}, ellipse)
	}
	e.c.name(shName)
	e.c.raw("sh\n")
	e.bigQ()
}

// softMaskShading selects a luminosity soft mask whose group paints the gray
// shading, in the current coordinate system.
func (e *emitter) softMaskShading(ash *onepdf.Dict, area onerender.Rect, ellipse float64) {
	ashRef, err := e.w.doc.AddObject(ash)
	if err != nil {
		e.fail(err)
		return
	}
	name := e.w.nextName("Sh")
	// The group's coordinates are those in force when the state is set, so
	// the shading is drawn at the same place as the colour.
	form := onepdf.NewDict()
	form.Set("Type", onepdf.Name("XObject"))
	form.Set("Subtype", onepdf.Name("Form"))
	inv := identity
	bb := area
	if ellipse > 0 && ellipse != 1 {
		// Cover the stretched coordinates generously.
		bb = onerender.Rect{X: area.X - 1e4, Y: area.Y - 1e4, W: area.W + 2e4, H: area.H + 2e4}
	}
	_ = inv
	form.Set("BBox", onepdf.NewArray(onepdf.Real(bb.X), onepdf.Real(bb.Y), onepdf.Real(bb.X+bb.W), onepdf.Real(bb.Y+bb.H)))
	grp := onepdf.NewDict()
	grp.Set("S", onepdf.Name("Transparency"))
	grp.Set("CS", onepdf.Name("DeviceGray"))
	form.Set("Group", grp)
	shs := onepdf.NewDict()
	shs.Set(name, ashRef)
	r := onepdf.NewDict()
	r.Set("Shading", shs)
	form.Set("Resources", r)
	st := onepdf.NewStream(form, nil)
	_ = st.SetData([]byte("/"+name+" sh\n"), !e.w.opt.Uncompressed)
	fref, err := e.w.doc.AddObject(st)
	if err != nil {
		e.fail(err)
		return
	}
	sm := onepdf.NewDict()
	sm.Set("Type", onepdf.Name("Mask"))
	sm.Set("S", onepdf.Name("Luminosity"))
	sm.Set("G", fref)
	name2, ref := e.w.gstate(1, 1, "", sm)
	e.res.gs[name2] = ref
	e.c.name(name2)
	e.c.raw("gs\n")
}

// conicFill approximates a conic gradient with wedges, as PDF has no conic
// shading.
func (e *emitter) conicFill(it *onerender.Item, g *onerender.Gradient, stops []onerender.GradientStop, shape func(), clipOp string) {
	const n = 180
	cx, cy := g.From[0], g.From[1]
	b := it.Rect
	far := 0.0
	for _, p := range [4][2]float64{{b.X, b.Y}, {b.X + b.W, b.Y}, {b.X + b.W, b.Y + b.H}, {b.X, b.Y + b.H}} {
		far = math.Max(far, math.Hypot(p[0]-cx, p[1]-cy))
	}
	far = far*1.5 + 2
	first, lastO := stops[0].Offset, stops[len(stops)-1].Offset
	e.q()
	shape()
	e.c.op(clipOp)
	e.c.op("n")
	for k := 0; k < n; k++ {
		t0, t1 := float64(k)/n, float64(k+1)/n
		tm := (t0 + t1) / 2
		var col [4]float64
		if g.Repeating && lastO > first {
			u := math.Mod(tm-first, lastO-first)
			if u < 0 {
				u += lastO - first
			}
			col = colorAt(stops, first+u)
		} else {
			col = colorAt(stops, tm)
		}
		if !(col[3] > 0) {
			continue
		}
		a0 := g.Angle + float64(t0*2*math.Pi)
		a1 := g.Angle + float64(t1*2*math.Pi) + 0.01
		// Angles run clockwise from up.
		p0 := [2]float64{cx + float64(far*math.Sin(a0)), cy - float64(far*math.Cos(a0))}
		p1 := [2]float64{cx + float64(far*math.Sin(a1)), cy - float64(far*math.Cos(a1))}
		if col[3] < 0.9999 {
			e.q()
			e.useGS(col[3], col[3], "")
		}
		e.c.op("rg", col[0], col[1], col[2])
		e.fillSet = false
		e.c.polyOp([][2]float64{{cx, cy}, p0, p1})
		e.c.op("f")
		if col[3] < 0.9999 {
			e.bigQ()
		}
	}
	e.bigQ()
}

var _ = strings.TrimSpace
