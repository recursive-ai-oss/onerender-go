package raster

import (
	"recursiveai.org/go/onefont"
	"recursiveai.org/go/oneimage"
	"recursiveai.org/go/onerender"
)

// colorTablesOf returns the colour glyph tables of a face, or nil when it
// has none; they are read once per render.
func (r *renderer) colorTablesOf(f *onerender.FontFace) *onerender.ColorTables {
	if f == nil || f.Face == nil {
		return nil
	}
	if t, ok := r.ctabs[f.Face]; ok {
		return t
	}
	if r.ctabs == nil {
		r.ctabs = map[*onefont.Face]*onerender.ColorTables{}
	}
	t := onerender.ParseColorTables(f.Face)
	r.ctabs[f.Face] = t
	return t
}

// drawColorGlyph fills the layers of a colour glyph bottom to top, each with
// its palette colour (the run's colour for the foreground entry).
func (r *renderer) drawColorGlyph(rd *onerender.RunData, ct *onerender.ColorTables, layers []onerender.ColorLayer, px, py, s float64, bounds onerender.Rect) {
	pal := rd.Face.PaletteColors()
	if pal == nil {
		pal = ct.Palette(0)
	}
	slant := rd.SynthSlant
	for _, ly := range layers {
		c := toNRGBA(rd.Color)
		if !ly.Foreground {
			if int(ly.Index) >= len(pal) {
				continue
			}
			pc := pal[ly.Index]
			pc.A *= rd.Color.A
			c = toNRGBA(pc)
		}
		if c.A == 0 {
			continue
		}
		o := r.outlineOf(rd.Face, ly.Glyph)
		if len(o.segs) == 0 {
			continue
		}
		var b oneimage.PathBuilder
		pt := func(q onefont.Point) (float64, float64) {
			return px + (float64(q.X)+slant*float64(q.Y))*s, py - float64(q.Y)*s
		}
		for _, sg := range o.segs {
			p := sg.Pts
			switch sg.Kind {
			case onefont.PathMove:
				b.MoveTo(pt(p[0]))
			case onefont.PathLine:
				b.LineTo(pt(p[0]))
			case onefont.PathQuad:
				x1, y1 := pt(p[0])
				x2, y2 := pt(p[1])
				b.QuadTo(x1, y1, x2, y2)
			case onefont.PathCubic:
				x1, y1 := pt(p[0])
				x2, y2 := pt(p[1])
				x3, y3 := pt(p[2])
				b.CubicTo(x1, y1, x2, y2, x3, y3)
			case onefont.PathClose:
				b.Close()
			}
		}
		path, err := b.Path()
		if err != nil {
			continue
		}
		if rd.SynthBold {
			path = embolden(path, rd.Size)
		}
		r.fill(path, onerender.FillNonZero, oneimage.SolidBrush(c), bounds, nil)
	}
}
