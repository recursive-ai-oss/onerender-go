package raster

import (
	"image"
	"image/color"
	"math"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onerender"
)

// MaxColorGlyphPixelsPerEm bounds the size [RasterizeColorGlyph] draws at.
const MaxColorGlyphPixelsPerEm = 1024

// ColorGlyph is a colour glyph as pixels, made by [RasterizeColorGlyph].
//
// Image holds the glyph with straight (non-premultiplied) alpha, cropped to
// the pixels the glyph painted. Its box in ems, measured from the glyph's pen
// position, is (LeftEm, TopEm, WidthEm, HeightEm): LeftEm to the right of the
// pen and TopEm above the baseline. Draw Image in that box scaled by the font
// size, as the text was laid out at.
type ColorGlyph struct {
	Image                            *image.NRGBA
	LeftEm, TopEm, WidthEm, HeightEm float64
}

// RasterizeColorGlyph draws one colour glyph of face at pixelsPerEm device
// pixels per em, for a host that draws on its own surface (a GPU texture, a
// canvas) and needs the pixels of the emoji the display list refers to by
// glyph. Every colour storage is covered: COLR layers (version 0) and paint
// graphs (version 1), sbix, CBDT and SVG glyphs. The glyph goes through the
// code that paints page text, so its pixels are those the page draws at the
// same size with the pen on a whole pixel.
//
// foreground is the text colour used by layers and paints that ask for it; its
// alpha fades the whole glyph, as the text colour's does on a page. palette
// chooses the CPAL palette and wins over the palette of a face made with
// [onerender.FontFace.WithPalette]; the first one is used when it is out of
// range.
// The picture is transparent wherever nothing is painted.
//
// It reports false when face is nil or the glyph has no colour picture in the
// face (an ordinary outline glyph, a glyph the font does not have) or when
// pixelsPerEm is not above 0 and at most [MaxColorGlyphPixelsPerEm]. Pictures
// are not cached: keep them per face, glyph and size.
func RasterizeColorGlyph(face *onerender.FontFace, glyph uint16, pixelsPerEm float64, foreground onerender.Color, palette int) (*ColorGlyph, bool) {
	if face == nil || face.Face == nil || !(pixelsPerEm > 0) || pixelsPerEm > MaxColorGlyphPixelsPerEm {
		return nil, false
	}
	r := &renderer{}
	fc := r.colorOf(face)
	if !fc.any || face.Face.UnitsPerEm() <= 0 {
		return nil, false
	}
	face = face.WithPalette(palette)
	isColor := false
	if c := face.Face.Colors(); c != nil && c.HasPaint(onefont.GlyphID(glyph)) {
		isColor = true
	}
	isColor = isColor || face.ColorLayers(glyph) != nil
	if !isColor && fc.bitmap {
		isColor = r.hasSprite(face, glyph)
	}
	if !isColor && fc.svg {
		_, isColor = face.Face.SVGDocument(onefont.GlyphID(glyph))
	}
	if !isColor {
		return nil, false
	}
	// The pen sits on whole pixels with two ems above it and one below, which
	// holds every glyph a font draws within its own bounds.
	em := math.Ceil(pixelsPerEm)
	w, h := int(3*em), int(3*em)
	penX, penY := em, 2*em
	l := onerender.NewDisplayList()
	err := l.DrawGlyphRun(1, onerender.GlyphRunSpec{
		Face: face, Size: pixelsPerEm, Origin: [2]float64{penX, penY}, Color: foreground,
		Glyphs: []uint16{glyph}, X: []float64{0},
		Bounds: onerender.Rect{W: float64(w), H: float64(h)},
	})
	if err != nil {
		return nil, false
	}
	img, err := Render(l, w, h, Options{Background: color.Transparent})
	if err != nil {
		return nil, false
	}
	b := alphaBounds(img)
	if b.Empty() {
		return &ColorGlyph{Image: image.NewNRGBA(image.Rect(0, 0, 1, 1))}, true
	}
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		copy(out.Pix[y*out.Stride:y*out.Stride+b.Dx()*4], img.Pix[(b.Min.Y+y)*img.Stride+b.Min.X*4:])
	}
	return &ColorGlyph{
		Image:  out,
		LeftEm: (float64(b.Min.X) - penX) / pixelsPerEm, TopEm: (penY - float64(b.Min.Y)) / pixelsPerEm,
		WidthEm: float64(b.Dx()) / pixelsPerEm, HeightEm: float64(b.Dy()) / pixelsPerEm,
	}, true
}

// alphaBounds returns the smallest rectangle holding every pixel with alpha.
func alphaBounds(img *image.NRGBA) image.Rectangle {
	var b image.Rectangle
	for y := 0; y < img.Rect.Dy(); y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+img.Rect.Dx()*4]
		for x := 0; x < len(row); x += 4 {
			if row[x+3] != 0 {
				b = b.Union(image.Rect(x/4, y, x/4+1, y+1))
			}
		}
	}
	return b
}

// hasSprite reports whether a bitmap strike of the face holds glyph g.
func (r *renderer) hasSprite(face *onerender.FontFace, g uint16) bool {
	_, ok := face.Face.BestBitmap(onefont.GlyphID(g), 64)
	return ok
}
