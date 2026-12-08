package raster_test

import (
	"encoding/binary"
	"os"
	"sort"
	"testing"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/render"
)

// colorFont returns a copy of a plain font with colour tables added: the
// glyph of H is drawn by one layer filled with palette entry 0. Palette 0
// has red there; palette 1, flagged for dark backgrounds, has green.
func colorFont(t *testing.T) []byte {
	t.Helper()
	src, err := os.ReadFile("../defaultfonts/LiberationSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	f, err := onefont.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	h := uint16(f.GlyphIndex('H'))
	be := binary.BigEndian
	colr := make([]byte, 14+6+4)
	be.PutUint16(colr[2:], 1)
	be.PutUint32(colr[4:], 14)
	be.PutUint32(colr[8:], 20)
	be.PutUint16(colr[12:], 1)
	be.PutUint16(colr[14:], h)
	be.PutUint16(colr[18:], 1)
	be.PutUint16(colr[20:], h)
	// CPAL version 1: two palettes of one entry each, records at 28, the
	// palette types at 36.
	cpal := make([]byte, 44)
	be.PutUint16(cpal[0:], 1)
	be.PutUint16(cpal[2:], 1)
	be.PutUint16(cpal[4:], 2)
	be.PutUint16(cpal[6:], 2)
	be.PutUint32(cpal[8:], 28)
	be.PutUint16(cpal[12:], 0)
	be.PutUint16(cpal[14:], 1)
	be.PutUint32(cpal[16:], 36)
	copy(cpal[28:], []byte{0, 0, 255, 255, 0, 255, 0, 255}) // BGRA: red, green
	be.PutUint32(cpal[40:], 2)                              // palette 1 suits dark backgrounds
	return addTables(t, src, map[string][]byte{"COLR": colr, "CPAL": cpal})
}

func addTables(t *testing.T, src []byte, add map[string][]byte) []byte {
	t.Helper()
	be := binary.BigEndian
	n := int(be.Uint16(src[4:]))
	type rec struct {
		tag  string
		data []byte
	}
	var recs []rec
	for i := 0; i < n; i++ {
		e := src[12+16*i:]
		off, l := int(be.Uint32(e[8:])), int(be.Uint32(e[12:]))
		recs = append(recs, rec{string(e[:4]), src[off : off+l]})
	}
	for k, v := range add {
		recs = append(recs, rec{k, v})
	}
	sort.Slice(recs, func(i, j int) bool { return recs[i].tag < recs[j].tag })
	out := make([]byte, 12+16*len(recs))
	copy(out, src[:12])
	be.PutUint16(out[4:], uint16(len(recs)))
	for i, r := range recs {
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		e := out[12+16*i:]
		copy(e, r.tag)
		be.PutUint32(e[8:], uint32(len(out)))
		be.PutUint32(e[12:], uint32(len(r.data)))
		out = append(out, r.data...)
	}
	return out
}

func paletteInk(t *testing.T, font []byte, css string) (red, green, blue int) {
	t.Helper()
	res := func(u string) ([]byte, bool) { return font, u == "/c.ttf" }
	img, err := render.HTML(`<style>@font-face{font-family:C;src:url(/c.ttf)}`+css+`body{margin:0;font:60px C}</style><body><p style="margin:0">H</p>`, "",
		render.Options{Width: 80, Height: 80, Resources: res, Fonts: &onerender.Fonts{}})
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			switch {
			case c.R > 200 && c.G < 60 && c.B < 60:
				red++
			case c.G > 200 && c.R < 60 && c.B < 60:
				green++
			case c.B > 200 && c.R < 60 && c.G < 60:
				blue++
			}
		}
	}
	return
}

// A colour glyph draws its layers in the font's first palette; font-palette
// and @font-palette-values pick another palette or replace single entries
// (CSS Fonts 4 section 9).
func TestFontPalette(t *testing.T) {
	font := colorFont(t)
	if r, g, b := paletteInk(t, font, ""); r < 100 || g != 0 || b != 0 {
		t.Errorf("default palette: red %d green %d blue %d", r, g, b)
	}
	if r, g, _ := paletteInk(t, font, "p{font-palette:dark}"); g < 100 || r != 0 {
		t.Errorf("font-palette: dark: red %d green %d", r, g)
	}
	if r, g, _ := paletteInk(t, font, "p{font-palette:light}"); r < 100 || g != 0 {
		t.Errorf("font-palette: light, no palette marked: red %d green %d", r, g)
	}
	rule := "@font-palette-values --P{font-family:C;base-palette:1}p{font-palette:--P}"
	if r, g, _ := paletteInk(t, font, rule); g < 100 || r != 0 {
		t.Errorf("base-palette: 1: red %d green %d", r, g)
	}
	rule = "@font-palette-values --P{font-family:C;override-colors:0 blue}p{font-palette:--P}"
	if _, _, b := paletteInk(t, font, rule); b < 100 {
		t.Errorf("override-colors: blue %d", b)
	}
	rule = "@font-palette-values --P{base-palette:1}p{font-palette:--P}"
	if r, _, _ := paletteInk(t, font, rule); r < 100 {
		t.Errorf("a rule without a family applied: red %d", r)
	}
}
