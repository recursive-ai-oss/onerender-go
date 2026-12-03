package raster

import (
	"image"
	"image/color"
	"math"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/oneimage"
	"recursiveai.org/go/onerender"
)

type glyphKey struct {
	face *onerender.FontFace
	g    uint16
}

// glyphOutline is a glyph's outline in font units, y up.
type glyphOutline struct {
	segs []onefont.PathSegment
}

func (r *renderer) outlineOf(f *onerender.FontFace, g uint16) *glyphOutline {
	k := glyphKey{f, g}
	if o, ok := r.glyphs[k]; ok {
		return o
	}
	if r.glyphs == nil {
		r.glyphs = map[glyphKey]*glyphOutline{}
	}
	var p onefont.Path
	o := &glyphOutline{}
	if err := f.Face.Outline(onefont.GlyphID(g), &p); err == nil {
		o.segs = append(o.segs, p.Segments...)
	}
	r.glyphs[k] = o
	return o
}

// drawRun draws a glyph run: outlines filled non-zero, or colour bitmaps where
// the face has them. A run with Blur above zero is a text shadow.
func (r *renderer) drawRun(i int, it *onerender.Item) {
	rd := r.l.RunOf(i)
	if rd.Face == nil || rd.Face.Face == nil || !(rd.Size > 0) {
		return
	}
	ids, xs, ys, _ := r.l.GlyphsOf(i)
	if len(ids) == 0 {
		return
	}
	upem := float64(rd.Face.Face.UnitsPerEm())
	if upem <= 0 {
		return
	}
	s := rd.Size / upem
	c := toNRGBA(rd.Color)
	bm := r.bitmapsOf(rd.Face)
	var b oneimage.PathBuilder
	any := false
	for gi, g := range ids {
		if g == 0 {
			continue
		}
		px, py := rd.Origin[0]+xs[gi], rd.Origin[1]+ys[gi]
		if bm != nil {
			if bg := bm.glyph(r, g); bg != nil {
				r.drawBitmapGlyph(bg, px, py, rd.Size)
				continue
			}
		}
		o := r.outlineOf(rd.Face, g)
		if len(o.segs) == 0 {
			continue
		}
		any = true
		for _, sg := range o.segs {
			p := sg.Pts
			switch sg.Kind {
			case onefont.PathMove:
				b.MoveTo(px+float64(p[0].X)*s, py-float64(p[0].Y)*s)
			case onefont.PathLine:
				b.LineTo(px+float64(p[0].X)*s, py-float64(p[0].Y)*s)
			case onefont.PathQuad:
				b.QuadTo(px+float64(p[0].X)*s, py-float64(p[0].Y)*s, px+float64(p[1].X)*s, py-float64(p[1].Y)*s)
			case onefont.PathCubic:
				b.CubicTo(px+float64(p[0].X)*s, py-float64(p[0].Y)*s, px+float64(p[1].X)*s, py-float64(p[1].Y)*s, px+float64(p[2].X)*s, py-float64(p[2].Y)*s)
			case onefont.PathClose:
				b.Close()
			}
		}
	}
	if !any || c.A == 0 {
		return
	}
	path, err := b.Path()
	if err != nil {
		return
	}
	if rd.Blur > 0 {
		r.blurredPath(path, it.Rect, rd.Blur, c)
		return
	}
	r.fill(path, onerender.FillNonZero, oneimage.SolidBrush(c), it.Rect, nil)
}

// blurredPath draws a shape blurred by a Gaussian of deviation blur/2 CSS px.
func (r *renderer) blurredPath(p oneimage.Path, bounds onerender.Rect, blur float64, c color.NRGBA) {
	sx, sy := r.scales()
	sigx, sigy := blur/2*sx, blur/2*sy
	mx, my := int(math.Ceil(3*sigx))+1, int(math.Ceil(3*sigy))+1
	vis := r.st.clip.rect.Intersect(r.cur.rect())
	painted := vis.Intersect(inflate(r.localBounds(bounds), 0))
	if painted.Empty() {
		return
	}
	reg := image.Rect(painted.Min.X-mx, painted.Min.Y-my, painted.Max.X+mx, painted.Max.Y+my)
	if reg.Dx()*reg.Dy() > r.maxLive {
		r.fail(errLayer)
		return
	}
	plane := r.coverage(p, onerender.FillNonZero, reg)
	blurPlane(plane, reg.Dx(), reg.Dy(), 1, sigx, sigy, false)
	r.paintMask(plane, reg, c)
}
