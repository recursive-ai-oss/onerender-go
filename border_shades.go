package onerender

import "math"

// BorderShades returns the two shades a groove, ridge, inset or outset border
// of colour c is drawn with: light on the sides that face the light (top and
// left of an outset box) and dark on the others. The colour keeps its hue:
// the strongest channel of the dark shade falls by a third of full scale
// (to at most zero) and that of the light shade rises by a third (to at most
// full), the other channels following in proportion. A colour too dark to
// show a darker shade (relative luminance under 0.0148, black included) is
// lightened instead: the dark shade rises by a third and the light one by a
// third more of that, and pure black gives the greys 84 and 168 of 255. A
// colour so light that lightening it would show nothing (relative luminance
// from 0.83078) keeps its own colour as the light shade. The alpha of c is
// kept in both. CSS Backgrounds 3 section 3.2 leaves the shades to the user
// agent; these are the ones browsers paint, matched level for level against
// a browser's output for 1,040 colours. A backend that draws these borders
// itself calls this to match the raster and pdf packages.
func BorderShades(c Color) (light, dark Color) {
	q := func(v float32) uint8 { return uint8(math.Round(float64(unit(v)) * 255)) }
	rgb := [3]uint8{q(c.R), q(c.G), q(c.B)}
	out := func(x [3]uint8) Color {
		return Color{R: float32(x[0]) / 255, G: float32(x[1]) / 255, B: float32(x[2]) / 255, A: c.A}
	}
	lum := relLuminance(float64(rgb[0]), float64(rgb[1]), float64(rgb[2]))
	if lum < 0.0148 {
		d := shadeLighten(rgb)
		return out(shadeLighten(d)), out(d)
	}
	l := rgb
	if lum < 0.83078 {
		l = shadeLighten(rgb)
	}
	return out(l), out(shadeDarken(rgb))
}

// shadeScale is the largest float32 below 256: a channel in 0 to 1 times it,
// truncated, gives 0 to 255 with each level covering an equal span.
const shadeScale = float32(255.99998)

// shadeThird is the third of full scale by which the strongest channel moves.
const shadeThird = float32(0.33)

// shadeLighten raises the strongest channel by a third of full scale and the
// others in proportion. The arithmetic is single precision with every product
// rounded, as a browser's is: the truncation at the end makes the last level
// depend on it.
func shadeLighten(c [3]uint8) [3]uint8 {
	r, g, b := float32(c[0])/255, float32(c[1])/255, float32(c[2])/255
	v := max(r, g, b)
	if v == 0 {
		t := shadeThird
		g := uint8(float32(t * shadeScale))
		return [3]uint8{g, g, g}
	}
	m := min(1, float32(v+shadeThird)) / v
	f := func(x float32) uint8 { return uint8(min(255, float32(float32(m*x)*shadeScale))) }
	return [3]uint8{f(r), f(g), f(b)}
}

// shadeDarken lowers the strongest channel by a third of full scale, to at
// least zero, and the others in proportion.
func shadeDarken(c [3]uint8) [3]uint8 {
	r, g, b := float32(c[0])/255, float32(c[1])/255, float32(c[2])/255
	v := max(r, g, b)
	if v == 0 {
		return [3]uint8{}
	}
	m := max(0, float32(v-shadeThird)) / v
	f := func(x float32) uint8 { return uint8(float32(float32(m*x) * shadeScale)) }
	return [3]uint8{f(r), f(g), f(b)}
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
