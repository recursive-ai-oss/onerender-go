package onerender

import (
	"sort"

	"recursiveai.org/go/onefont"
)

// maxColorLayers bounds the layers one glyph draws, whatever a damaged font
// claims.
const maxColorLayers = 256

// ColorLayer is one layer of a colour glyph: an outline filled with a colour
// of the font's palette, or with the text colour when Foreground is set.
type ColorLayer struct {
	// Glyph is the glyph whose outline is filled.
	Glyph uint16
	// Index is the palette entry; Foreground is true for the entry 0xFFFF,
	// which stands for the text colour.
	Index      uint16
	Foreground bool
}

// ColorTables are the layered colour glyphs of a font (COLR version 0
// records) and its colour palettes (CPAL). A font with newer paint graphs
// still shows its version 0 layers.
type ColorTables struct {
	colr     []byte
	baseOff  int
	nBase    int
	layerOff int
	nLayer   int

	palettes [][]Color
	flags    []uint32
}

func be32i(b []byte, i int) int { return int(be32(b, i)) }

// ParseColorTables reads the COLR and CPAL tables of f. It returns nil when
// the font has no colour layers or no palette, and never fails otherwise:
// damaged records are left out.
func ParseColorTables(f *onefont.Face) *ColorTables {
	if f == nil {
		return nil
	}
	colr, cpal := f.Table(onefont.MakeTag("COLR")), f.Table(onefont.MakeTag("CPAL"))
	if len(colr) < 14 || len(cpal) < 12 {
		return nil
	}
	t := &ColorTables{colr: colr}
	t.nBase, t.baseOff = be16(colr, 2), be32i(colr, 4)
	t.layerOff, t.nLayer = be32i(colr, 8), be16(colr, 12)
	if t.baseOff < 0 || t.baseOff+6*t.nBase > len(colr) || t.layerOff < 0 || t.layerOff+4*t.nLayer > len(colr) {
		t.nBase, t.nLayer = 0, 0
	}
	version := be16(cpal, 0)
	nEntries, nPal, nRec := be16(cpal, 2), be16(cpal, 4), be16(cpal, 6)
	recOff := be32i(cpal, 8)
	if len(cpal) < 12+2*nPal || recOff < 0 || recOff+4*nRec > len(cpal) {
		return nil
	}
	for p := 0; p < nPal; p++ {
		first := be16(cpal, 12+2*p)
		pal := make([]Color, nEntries)
		for e := 0; e < nEntries; e++ {
			if first+e >= nRec {
				break
			}
			o := recOff + 4*(first+e)
			pal[e] = Color{R: float32(cpal[o+2]) / 255, G: float32(cpal[o+1]) / 255, B: float32(cpal[o]) / 255, A: float32(cpal[o+3]) / 255}
		}
		t.palettes = append(t.palettes, pal)
	}
	t.flags = make([]uint32, nPal)
	if version >= 1 && len(cpal) >= 12+2*nPal+12 {
		if off := be32i(cpal, 12+2*nPal); off > 0 && off+4*nPal <= len(cpal) {
			for p := 0; p < nPal; p++ {
				t.flags[p] = uint32(be32i(cpal, off+4*p))
			}
		}
	}
	return t
}

// NumPalettes returns the number of palettes the font has.
func (t *ColorTables) NumPalettes() int {
	if t == nil {
		return 0
	}
	return len(t.palettes)
}

// Palette returns the colours of palette i, or nil when there is none. The
// slice belongs to t.
func (t *ColorTables) Palette(i int) []Color {
	if t == nil || i < 0 || i >= len(t.palettes) {
		return nil
	}
	return t.palettes[i]
}

// LightPalette returns the first palette marked as usable on a light
// background and DarkPalette the first marked for a dark one (CSS Fonts 4
// section 9.2, font-palette); both are -1 when the font marks none.
func (t *ColorTables) LightPalette() int { return t.firstWith(1) }

// DarkPalette is the first palette marked as usable on a dark background.
func (t *ColorTables) DarkPalette() int { return t.firstWith(2) }

func (t *ColorTables) firstWith(flag uint32) int {
	if t == nil {
		return -1
	}
	for i, f := range t.flags {
		if f&flag != 0 {
			return i
		}
	}
	return -1
}

// Layers returns the layers of glyph g, bottom first, or nil when g is not a
// colour glyph.
func (t *ColorTables) Layers(g uint16) []ColorLayer {
	if t == nil || t.nBase == 0 {
		return nil
	}
	i := sort.Search(t.nBase, func(i int) bool { return be16(t.colr, t.baseOff+6*i) >= int(g) })
	if i >= t.nBase || be16(t.colr, t.baseOff+6*i) != int(g) {
		return nil
	}
	first, n := be16(t.colr, t.baseOff+6*i+2), be16(t.colr, t.baseOff+6*i+4)
	if n > maxColorLayers {
		n = maxColorLayers
	}
	if first+n > t.nLayer {
		n = t.nLayer - first
	}
	if n <= 0 {
		return nil
	}
	out := make([]ColorLayer, n)
	for k := range out {
		o := t.layerOff + 4*(first+k)
		idx := uint16(be16(t.colr, o+2))
		out[k] = ColorLayer{Glyph: uint16(be16(t.colr, o)), Index: idx, Foreground: idx == 0xFFFF}
	}
	return out
}

// OutlineFont returns the font whose outlines the face draws: the variation
// instance a run selected, or the font file itself.
func (f *FontFace) OutlineFont() onefont.Font {
	if f.inst != nil {
		return f.inst
	}
	return f.Face
}

// PaletteColors returns the palette this face draws colour glyphs with, or
// nil for the font's first palette.
func (f *FontFace) PaletteColors() []Color { return f.palette }
