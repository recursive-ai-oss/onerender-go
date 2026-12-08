package onerender

import (
	"encoding/binary"
	"strings"
	"testing"
)

// miniColorTables builds a COLR version 0 table with one base glyph of two
// layers and a CPAL table with two palettes of two entries.
func miniColorTables() (colr, cpal []byte) {
	be := binary.BigEndian
	colr = make([]byte, 14+6+8)
	be.PutUint16(colr[2:], 1)  // base records
	be.PutUint32(colr[4:], 14) // base offset
	be.PutUint32(colr[8:], 20) // layer offset
	be.PutUint16(colr[12:], 2) // layer records
	be.PutUint16(colr[14:], 5) // glyph 5
	be.PutUint16(colr[16:], 0) // first layer
	be.PutUint16(colr[18:], 2) // layers
	be.PutUint16(colr[20:], 6)
	be.PutUint16(colr[22:], 0)
	be.PutUint16(colr[24:], 7)
	be.PutUint16(colr[26:], 0xFFFF)
	cpal = make([]byte, 12+4+16)
	be.PutUint16(cpal[2:], 2) // entries per palette
	be.PutUint16(cpal[4:], 2) // palettes
	be.PutUint16(cpal[6:], 4) // records
	be.PutUint32(cpal[8:], 16)
	be.PutUint16(cpal[12:], 0)
	be.PutUint16(cpal[14:], 2)
	copy(cpal[16:], []byte{1, 2, 3, 255, 4, 5, 6, 255, 7, 8, 9, 255, 10, 11, 12, 255})
	return colr, cpal
}

func exerciseColorTables(t *testing.T, ct *colorTables) {
	t.Helper()
	if ct == nil {
		return
	}
	n := ct.numPalettes()
	for i := -1; i <= n && i < 8; i++ {
		for _, c := range ct.palette(i) {
			if c.R < 0 || c.R > 1 || c.A < 0 || c.A > 1 {
				t.Fatalf("palette %d colour %v out of range", i, c)
			}
		}
	}
	ct.lightPalette()
	ct.darkPalette()
	for g := 0; g < 1<<16; g += 7 {
		if l := ct.layers(uint16(g)); len(l) > maxColorLayers {
			t.Fatalf("glyph %d has %d layers", g, len(l))
		}
	}
	for g := 0; g < 16; g++ {
		ct.layers(uint16(g))
	}
}

// FuzzColorTables reads damaged COLR and CPAL tables: no panic, palette
// colours inside [0,1], layer counts under the limit.
func FuzzColorTables(f *testing.F) {
	colr, cpal := miniColorTables()
	f.Add(colr, cpal)
	f.Add(colr[:20], cpal)
	f.Add(colr, cpal[:20])
	f.Add([]byte{}, []byte{})
	big := append([]byte(nil), cpal...)
	binary.BigEndian.PutUint16(big[2:], 0xFFFF)
	binary.BigEndian.PutUint16(big[4:], 0xFFFF)
	f.Add(colr, big)
	f.Fuzz(func(t *testing.T, colr, cpal []byte) {
		if len(colr) > 1<<16 || len(cpal) > 1<<16 {
			return
		}
		exerciseColorTables(t, parseColorTableBytes(colr, cpal))
	})
}

// TestColorTablesDamagedCounts pins the table that claims 65535 palettes of
// 65535 entries: parsing must not decode them all.
func TestColorTablesDamagedCounts(t *testing.T) {
	colr, cpal := miniColorTables()
	binary.BigEndian.PutUint16(cpal[2:], 0xFFFF)
	binary.BigEndian.PutUint16(cpal[4:], 2)
	ct := parseColorTableBytes(colr, cpal)
	if ct == nil {
		t.Fatal("tables rejected")
	}
	if got := len(ct.palette(1)); got != 0xFFFF {
		t.Fatalf("palette 1 has %d entries", got)
	}
	exerciseColorTables(t, ct)
	if l := ct.layers(5); len(l) != 2 || !l[1].Foreground || l[0].Glyph != 6 {
		t.Fatalf("layers = %+v", l)
	}
	if ct.palette(0)[1].R != float32(6)/255 {
		t.Fatalf("palette 0 entry 1 = %+v", ct.palette(0)[1])
	}
}

// FuzzFontPaletteAndAlternates drives @font-palette-values,
// @font-feature-values, font-variant-alternates and font-language-override
// through a page: no panic, finite geometry, a stable second layout.
func FuzzFontPaletteAndAlternates(f *testing.F) {
	f.Add(`@font-palette-values --p{font-family:"Liberation Sans";base-palette:1;override-colors:0 red,calc(1+1) #123}`,
		`@font-feature-values "Liberation Sans"{@styleset{a:1 2;b:3}@character-variant{c:1 2}@swash{s:1}}`,
		`font-palette:--p;font-variant-alternates:styleset(a,b) swash(s) historical-forms;font-language-override:"TRK"`)
	f.Add(`@font-palette-values --p{override-colors:1 currentcolor,x}`, `@font-feature-values x{@annotation{a:1}@font-feature-values{b}}`,
		`font-variant:stylistic(a) character-variant(c, d);font-palette:dark;font-language-override:'\\0'`)
	f.Add(`@font-palette-values --p{font-family:a,b;base-palette:-1}`, `@font-feature-values a{@ornaments{o:99999999999}@styleset{s:21 0}}`,
		`font-variant-alternates:styleset(s,s,s,s) stylistic();font-palette:--p`)
	f.Fuzz(func(t *testing.T, pal, ffv, decl string) {
		if len(pal)+len(ffv)+len(decl) > 2000 {
			return
		}
		cl := func(s string) string { return strings.ReplaceAll(s, "</", "<\\/") }
		src := "<style>" + cl(pal) + cl(ffv) + "</style><p style=\"" + strings.ReplaceAll(cl(decl), "\"", "'") + "\">Hello <b>wor</b>ld</p>"
		run := func() string {
			p := fuzzPage(t, src, 300, 200)
			if p == nil {
				return ""
			}
			p.Layout()
			checkGeometry(t, p)
			first := dumpGeometry(p)
			p.Layout()
			if dumpGeometry(p) != first {
				t.Fatal("a second Layout changed the geometry")
			}
			_ = p.Paint(NewDisplayList(), PaintOptions{})
			return first
		}
		if a, b := run(), run(); a != b {
			t.Fatal("two pages from the same input differ")
		}
		var fs fontSet
		fs.alternateFeatures(decl, "x")
		parseLangOverride(decl)
	})
}
