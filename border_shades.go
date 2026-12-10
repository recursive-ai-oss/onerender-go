package onerender

import "math"

// BorderShades returns the two shades a groove, ridge, inset or outset border
// of colour c is drawn with: light on the sides that face the light (top and
// left of an outset box) and dark on the others. The colour keeps its hue:
// the strongest channel of the light shade rises by a third of full scale
// (to at most full) and that of the dark shade falls by a third, the other
// channels following in proportion. A colour too dark to show a darker shade
// (relative luminance under 0.0148, black included) is lightened instead: the
// dark shade rises by a third and the light one by two thirds, and pure black
// gives the greys 84 and 168 of 255. The alpha of c is kept in both. CSS
// Backgrounds 3 section 3.2 leaves the shades to the user agent; these are
// the ones browsers paint, read from their output. A backend that draws these
// borders itself calls this to match the raster and pdf packages.
func BorderShades(c Color) (light, dark Color) {
	q := func(v float32) float64 { return math.Round(float64(unit(v)) * 255) }
	r, g, b := q(c.R), q(c.G), q(c.B)
	mx := math.Max(r, math.Max(g, b))
	// lift scales the strongest channel up by a fraction of full scale, the
	// others in proportion; black has none, so it becomes a grey.
	lift := func(by float64) (float64, float64, float64) {
		if mx == 0 {
			return math.Round(by * 255), math.Round(by * 255), math.Round(by * 255)
		}
		m := math.Min(1, mx/255+by) * 255 / mx
		return math.Min(255, math.Round(r*m)), math.Min(255, math.Round(g*m)), math.Min(255, math.Round(b*m))
	}
	f := func(r, g, b float64) Color {
		return Color{R: float32(r / 255), G: float32(g / 255), B: float32(b / 255), A: c.A}
	}
	if relLuminance(r, g, b) < 0.0148 {
		dr, dg, db := lift(0.33)
		d := f(dr, dg, db)
		lr, lg, lb := dr, dg, db
		// The light shade lifts the dark one again.
		mx2 := math.Max(lr, math.Max(lg, lb))
		m := math.Min(1, mx2/255+0.33) * 255 / mx2
		return f(math.Min(255, math.Round(lr*m)), math.Min(255, math.Round(lg*m)), math.Min(255, math.Round(lb*m))), d
	}
	lr, lg, lb := lift(0.33)
	v := mx / 255
	dm := math.Max(0, (v-0.33)/v)
	dk := func(x float64) float64 { return math.Round(x * dm) }
	return f(lr, lg, lb), f(dk(r), dk(g), dk(b))
}

// relLuminance is the WCAG relative luminance of an sRGB colour given in
// 0 to 255 per channel.
func relLuminance(r, g, b float64) float64 {
	lin := func(v float64) float64 {
		v /= 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}
