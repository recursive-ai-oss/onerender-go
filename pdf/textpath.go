package pdf

import (
	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onerender"
)

// drawnAsPaths reports whether a run's glyphs must be drawn as filled
// outlines instead of text in the embedded font: the embedded program holds
// the font file's default design, so a variation instance of a variable font
// and the layers of a colour glyph (each filled with its own palette colour)
// can only be shown as shapes. The run keeps its text through ActualText.
func drawnAsPaths(f *onerender.FontFace, ids []uint16) bool {
	if f.OutlineFont() != onefont.Font(f.Face) {
		return true
	}
	for _, g := range ids {
		if g != 0 && f.ColorLayers(g) != nil {
			return true
		}
	}
	return false
}

// pdfOutline writes a glyph outline to a content stream, placing font units
// at (px, py) in page space, y down, with the synthetic slant applied.
type pdfOutline struct {
	c              *content
	px, py, s, slt float64
	x, y           float64 // current point, page space
}

func (o *pdfOutline) pt(x, y float32) (float64, float64) {
	return o.px + (float64(x)+o.slt*float64(y))*o.s, o.py - float64(y)*o.s
}

func (o *pdfOutline) MoveTo(x, y float32) {
	o.x, o.y = o.pt(x, y)
	o.c.op("m", o.x, o.y)
}

func (o *pdfOutline) LineTo(x, y float32) {
	o.x, o.y = o.pt(x, y)
	o.c.op("l", o.x, o.y)
}

// QuadTo raises the quadratic curve to the cubic PDF has.
func (o *pdfOutline) QuadTo(cx, cy, x, y float32) {
	qx, qy := o.pt(cx, cy)
	ex, ey := o.pt(x, y)
	o.c.op("c", o.x+2*(qx-o.x)/3, o.y+2*(qy-o.y)/3, ex+2*(qx-ex)/3, ey+2*(qy-ey)/3, ex, ey)
	o.x, o.y = ex, ey
}

func (o *pdfOutline) CubicTo(c1x, c1y, c2x, c2y, x, y float32) {
	a, b := o.pt(c1x, c1y)
	c, d := o.pt(c2x, c2y)
	o.x, o.y = o.pt(x, y)
	o.c.op("c", a, b, c, d, o.x, o.y)
}

func (o *pdfOutline) Close() { o.c.raw("h\n") }

// textPaths draws a run as filled outlines: each glyph, or each layer of a
// colour glyph, in the run's face (variation instance included), with the
// synthetic bold and slant the raster backend draws.
func (e *emitter) textPaths(it *onerender.Item, r *onerender.RunData, ids []uint16, xs, ys []float64) {
	upem := float64(r.Face.Face.UnitsPerEm())
	if upem <= 0 {
		return
	}
	e.mark(it.Root, r.Text)
	if r.Text != "" {
		e.c.raw("/Span <</ActualText <FEFF")
		for _, u := range encodeUTF16(r.Text) {
			e.c.raw(hexWord(u))
		}
		e.c.raw(">>> BDC\n")
	}
	out := &pdfOutline{c: &e.c, s: r.Size / upem, slt: r.SynthSlant}
	font := r.Face.OutlineFont()
	paint := func(g uint16, col onerender.Color, alpha float64) {
		if !(alpha > 0) {
			return
		}
		scoped := alpha < 0.9999 || r.SynthBold
		if scoped {
			e.q()
		}
		if alpha < 0.9999 {
			e.useGS(alpha, alpha, "")
		}
		e.setFill(col)
		op := "f"
		if r.SynthBold {
			e.setStroke(col)
			e.c.op("w", synthBoldGrowth(r.Size))
			op = "B"
		}
		if err := font.Outline(onefont.GlyphID(g), out); err == nil {
			e.c.raw(op + "\n")
		} else {
			e.c.raw("n\n")
		}
		if scoped {
			e.bigQ()
		}
	}
	for k, g := range ids {
		if g == 0 {
			continue
		}
		out.px, out.py = r.Origin[0]+xs[k], r.Origin[1]+ys[k]
		layers := r.Face.ColorLayers(g)
		if layers == nil {
			paint(g, r.Color, float64(r.Color.A))
			continue
		}
		for _, ly := range layers {
			col, alpha := r.Color, float64(r.Color.A)
			if !ly.Foreground {
				pc, ok := r.Face.PaletteColor(ly.Index)
				if !ok {
					continue
				}
				col, alpha = pc, float64(pc.A)*float64(r.Color.A)
			}
			paint(ly.Glyph, col, alpha)
		}
	}
	if r.Text != "" {
		e.c.raw("EMC\n")
	}
}
