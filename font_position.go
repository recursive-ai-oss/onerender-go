package onerender

import (
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

var (
	tagSubs = onefont.MakeTag("subs")
	tagSups = onefont.MakeTag("sups")
)

// positionFeature returns the feature font-variant-position turned on in
// feats (subs or sups), or zero.
func positionFeature(feats []onefont.Feature) onefont.Tag {
	for _, f := range feats {
		if (f.Tag == tagSubs || f.Tag == tagSups) && f.Value != 0 {
			return f.Tag
		}
	}
	return 0
}

type positionKey struct {
	face *FontFace
	r    rune
	tag  onefont.Tag
}

// positionCovered reports whether the font substitutes its own subscript or
// superscript form for r: shaping r with the feature must give another glyph
// than shaping it without.
func (c *layoutCtx) positionCovered(chain *fontChain, r rune, tag onefont.Tag, feats []onefont.Feature) bool {
	face := chain.primary
	k := positionKey{face, r, tag}
	fs := c.fonts
	if v, ok := fs.posCover[k]; ok {
		return v
	}
	var plain []onefont.Feature
	for _, f := range feats {
		if f.Tag != tagSubs && f.Tag != tagSups {
			plain = append(plain, f)
		}
	}
	shape := func(fe []onefont.Feature) (ids []uint16) {
		c.shapeChain(chain, -1, chain.chain, string(r), false, fe, nil, func(_, _, _ int, gl []onefont.GlyphInfo) {
			for _, g := range gl {
				ids = append(ids, uint16(g.Glyph))
			}
		})
		return ids
	}
	with, without := shape(feats), shape(plain)
	covered := len(with) != len(without)
	for i := 0; !covered && i < len(with); i++ {
		covered = with[i] != without[i]
	}
	if fs.posCover == nil || len(fs.posCover) > 8192 {
		fs.posCover = map[positionKey]bool{}
	}
	fs.posCover[k] = covered
	return covered
}

// syntheticPosition returns the size factor and the baseline shift (a
// fraction of the font size, down positive) of synthesised subscript or
// superscript glyphs, taken from the OS/2 table's recommended sizes and
// offsets when the font has them. CSS Fonts 4 (font-variant-position) has browsers
// synthesise the glyphs a font lacks.
func syntheticPosition(f *FontFace, sub bool) (scale, shift float64) {
	scale, shift = 0.65, -0.4
	if sub {
		shift = 0.14
	}
	os2 := f.Face.Table(onefont.MakeTag("OS/2"))
	upem := float64(f.Face.UnitsPerEm())
	if len(os2) < 26 || upem <= 0 {
		return
	}
	o := 18
	if sub {
		o = 10
	}
	ys := float64(int16(be16(os2, o+2))) / upem
	yo := float64(int16(be16(os2, o+6))) / upem
	if ys >= 0.3 && ys <= 1 {
		scale = ys
	}
	if sub {
		if yo >= 0 && yo <= 1 {
			shift = yo
		}
	} else if yo >= 0 && yo <= 1 {
		shift = -yo
	}
	return
}

// A font that lists the feature keeps its own glyphs for the characters it
// covers; the rest are synthesised, as browsers do.
//
// shapePositioned shapes text[x:y] of the paragraph with font-variant-position
// on: when the font has a subscript or superscript form for every character
// its own glyphs are used, otherwise the whole run is set smaller and shifted.
func (c *layoutCtx) shapePositioned(out []*piece, chain *fontChain, ps []byte, x, y int, size float64, feats []onefont.Feature, st *Style, lv onefont.BidiLevel, tag onefont.Tag) []*piece {
	var plain []onefont.Feature
	for _, f := range feats {
		if f.Tag != tagSubs && f.Tag != tagSups {
			plain = append(plain, f)
		}
	}
	// One character without a form of its own makes the whole run synthesised
	// (CSS Fonts 4, font-variant-position): the font's glyphs and the
	// synthesised ones would otherwise sit at different sizes and heights.
	covered := true
	for a := x; a < y && covered; {
		r, n := utf8.DecodeRune(ps[a:y])
		covered = c.positionCovered(chain, r, tag, feats)
		a += n
	}
	if covered {
		return c.shapeSpanRaw(out, chain, ps, x, y, string(ps[x:y]), nil, size, feats, st, lv)
	}
	scale, shift := syntheticPosition(chain.primary, tag == tagSubs)
	n0 := len(out)
	out = c.shapeSpanRaw(out, chain, ps, x, y, string(ps[x:y]), nil, size*scale, plain, st, lv)
	for _, p := range out[n0:] {
		if p.offY == nil {
			p.offX, p.offY = make([]float64, len(p.glyphs)), make([]float64, len(p.glyphs))
		}
		for i := range p.offY {
			p.offY[i] += shift * size
		}
	}
	return out
}
