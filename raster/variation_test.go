package raster_test

import (
	"encoding/binary"
	"math"
	"os"
	"testing"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/render"
)

// variableFont returns a copy of a plain font that has a weight axis from 100
// to 900: at the top of the axis the glyph of H moves right by 120 font
// units. Nothing else varies, so a render shows the axis only if the outlines
// are drawn at the selected instance.
func variableFont(t *testing.T, src []byte) []byte {
	t.Helper()
	f, err := onefont.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	h := int(f.GlyphIndex('H'))
	n := f.NumGlyphs()
	be := binary.BigEndian
	fixed := func(v float64) uint32 { return uint32(int32(v * 65536)) }

	fvar := make([]byte, 16+20)
	be.PutUint16(fvar[0:], 1)
	be.PutUint16(fvar[4:], 16)
	be.PutUint16(fvar[6:], 2)
	be.PutUint16(fvar[8:], 1)
	be.PutUint16(fvar[10:], 20)
	be.PutUint16(fvar[14:], 8)
	copy(fvar[16:], "wght")
	be.PutUint32(fvar[20:], fixed(100))
	be.PutUint32(fvar[24:], fixed(400))
	be.PutUint32(fvar[28:], fixed(900))
	be.PutUint16(fvar[34:], 256)

	// gvar: one shared tuple (the top of the axis), one glyph with a private
	// point list holding point 0 and an x delta of 120.
	offsets := 20
	shared := offsets + 2*(n+1)
	data := shared + 2
	glyph := []byte{
		0, 1, 0, 8, // one tuple, serialized data at 8
		0, 7, 0x20, 0, // data size 7, private points, shared tuple 0
		1, 0, 0, // one point: index 0
		0, 120, // x deltas: one byte value
		0, 0, // y deltas
		0, // padding to an even size
	}
	gvar := make([]byte, data+len(glyph))
	be.PutUint16(gvar[0:], 1)
	be.PutUint16(gvar[4:], 1)
	be.PutUint16(gvar[6:], 1)
	be.PutUint32(gvar[8:], uint32(shared))
	be.PutUint16(gvar[12:], uint16(n))
	be.PutUint32(gvar[16:], uint32(data))
	for g := 0; g <= n; g++ {
		off := 0
		if g > h {
			off = len(glyph)
		}
		be.PutUint16(gvar[offsets+2*g:], uint16(off/2))
	}
	be.PutUint16(gvar[shared:], 0x4000)
	copy(gvar[data:], glyph)
	return addTables(t, src, map[string][]byte{"fvar": fvar, "gvar": gvar})
}

func inkCentre(t *testing.T, font []byte, css string) float64 {
	t.Helper()
	res := func(u string) ([]byte, bool) { return font, u == "/v.ttf" }
	img, err := render.HTML(`<style>@font-face{font-family:V;src:url(/v.ttf)}body{margin:0;font:100px V}</style><body><p style="margin:0;`+css+`">H</p>`, "",
		render.Options{Width: 140, Height: 140, Resources: res, Fonts: &onerender.Fonts{}})
	if err != nil {
		t.Fatal(err)
	}
	var sum, w float64
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			d := 1 - float64(img.NRGBAAt(x, y).G)/255
			sum += d * float64(x)
			w += d
		}
	}
	return sum / w
}

// Outlines are drawn at the variation instance the style selects, from the
// font-weight that the axis range of the face allows or from
// font-variation-settings, and an @font-face descriptor sets the default
// settings (CSS Fonts 4 section 7).
func TestVariableOutlinesFollowTheInstance(t *testing.T) {
	src, err := os.ReadFile("../defaultfonts/LiberationSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	font := variableFont(t, src)
	base := inkCentre(t, font, "font-weight:400")
	if top := inkCentre(t, font, "font-weight:900"); math.Abs((top-base)-120.0/2048*100) > 0.5 {
		t.Errorf("weight 900 moved the glyph by %.2f px, want 5.86", top-base)
	}
	if got := inkCentre(t, font, "font-variation-settings:'wght' 900"); math.Abs((got-base)-120.0/2048*100) > 0.5 {
		t.Errorf("variation settings moved the glyph by %.2f px, want 5.86", got-base)
	}
	if got := inkCentre(t, font, "font-weight:1000"); math.Abs((got-base)-120.0/2048*100) > 0.5 {
		t.Errorf("a weight past the axis moved the glyph by %.2f px, want the top of the axis", got-base)
	}
}
