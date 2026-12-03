package onerender

import (
	"math"
	"strconv"
)

// Metrics a font-size-adjust value can be measured in (CSS Fonts 4 section
// 2.5.3).
const (
	adjustNone uint8 = iota
	adjustEx
	adjustCap
	adjustCh
	adjustIcWidth
	adjustIcHeight
)

// FontSizeAdjust is the computed font-size-adjust: a metric and either a
// number or the first available font's own value of it (from-font). The zero
// value is none.
type FontSizeAdjust struct {
	Metric   uint8
	FromFont bool
	Value    float64
}

// parseSizeAdjust reads a computed font-size-adjust. Anything that is not
// none, a non-negative number, from-font or a metric keyword with one of
// those is none, as an invalid declaration would leave it.
func parseSizeAdjust(v string) FontSizeAdjust {
	f := splitSpaces(asciiLower(trimSpace(v)))
	if len(f) == 0 || len(f) > 2 {
		return FontSizeAdjust{}
	}
	metric := adjustEx
	if len(f) == 2 {
		switch f[0] {
		case "ex-height":
			metric = adjustEx
		case "cap-height":
			metric = adjustCap
		case "ch-width":
			metric = adjustCh
		case "ic-width":
			metric = adjustIcWidth
		case "ic-height":
			metric = adjustIcHeight
		default:
			return FontSizeAdjust{}
		}
		f = f[1:]
	}
	if f[0] == "from-font" {
		return FontSizeAdjust{Metric: metric, FromFont: true}
	}
	// A CSS number has digits, a point, a sign and an exponent only; Go's parser
	// would also take inf, nan, hexadecimal and underscores.
	for i := 0; i < len(f[0]); i++ {
		if c := f[0][i]; c >= 'a' && c != 'e' || c == '_' || c == 'x' {
			return FontSizeAdjust{}
		}
	}
	n, err := strconv.ParseFloat(f[0], 64)
	if err != nil || n < 0 || n != n {
		return FontSizeAdjust{}
	}
	return FontSizeAdjust{Metric: metric, Value: n}
}

// key is the adjust's contribution to a font chain's cache key.
func (a FontSizeAdjust) key() string {
	if a.Metric == adjustNone {
		return ""
	}
	if a.FromFont {
		return "|a" + strconv.Itoa(int(a.Metric)) + "f"
	}
	return "|a" + strconv.Itoa(int(a.Metric)) + ":" + strconv.FormatFloat(a.Value, 'f', -1, 64)
}

// aspect returns the face's value of a metric as a fraction of the font size
// (with the face's size-adjust descriptor applied), or 0 when the face has no
// such value. Measured values are cached on the face.
func (ff *FontFace) aspect(metric uint8) float64 {
	if metric == adjustNone || int(metric) >= len(ff.aspects) {
		return 0
	}
	if v := ff.aspects[metric]; v != 0 {
		return v - 1 // stored offset by one so that 0 means not yet measured
	}
	v := ff.measureAspect(metric)
	ff.aspects[metric] = v + 1
	return v
}

func (ff *FontFace) measureAspect(metric uint8) float64 {
	em := ff.upem
	if em <= 0 {
		return 0
	}
	var units float64
	switch metric {
	case adjustEx:
		units = float64(ff.m.XHeight)
		if units == 0 {
			units = ff.glyphTop('x')
		}
	case adjustCap:
		units = float64(ff.m.CapHeight)
		if units == 0 {
			units = ff.glyphTop('H')
		}
	case adjustCh:
		if g := ff.Face.GlyphIndex('0'); g != 0 {
			units = float64(ff.Face.Advance(g))
		}
	case adjustIcWidth:
		if g := ff.Face.GlyphIndex(0x6C34); g != 0 {
			units = float64(ff.Face.Advance(g))
		}
	case adjustIcHeight:
		if ff.Face.GlyphIndex(0x6C34) != 0 {
			units = em
		}
	}
	if units <= 0 {
		return 0
	}
	return units / em * ff.over.sizeAdjust
}

// glyphTop returns the top of a character's outline in font units, or 0.
func (ff *FontFace) glyphTop(r rune) float64 {
	g := ff.Face.GlyphIndex(r)
	if g == 0 {
		return 0
	}
	tight, _, err := ff.Face.GlyphBounds(g)
	if err != nil || tight.MaxY <= 0 {
		return 0
	}
	return float64(tight.MaxY)
}

// sizeFor returns the size to draw a face at when the chain's font-size-adjust
// applies: the font size scaled so the face's chosen metric equals the
// adjust value times the font size. A face without the metric keeps the font
// size.
func (c *fontChain) sizeFor(ff *FontFace, size float64) float64 {
	a := c.adj
	if a.Metric == adjustNone || ff == nil {
		return size
	}
	want := a.Value
	if a.FromFont {
		if c.primary == nil {
			return size
		}
		want = c.primary.aspect(a.Metric)
		if want == 0 {
			return size
		}
	}
	if want == 0 {
		return 0
	}
	have := ff.aspect(a.Metric)
	if have == 0 {
		return size
	}
	// Observed in browsers: the adjusted size is cut to 1/64 px, which
	// decides rounding of ascent and descent at the boundary.
	return math.Floor(float64(size*want)/have*64) / 64
}
