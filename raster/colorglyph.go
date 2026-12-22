package raster

import (
	"image"
	"image/color"
	"math"
	"slices"
	"sync/atomic"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/oneimage"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/internal/facecache"
)

// Limits of one colour glyph, matching what onefont enforces on a paint graph.
const (
	colrMaxDepth = 24
	colrMaxNodes = 4096
	// maxColorPicPixels bounds one glyph picture, whatever size the page asks.
	maxColorPicPixels = 1 << 22
	// maxColorCache is how many pictures a face keeps before it starts over.
	maxColorCache = 4096
)

// colorPic is a colour glyph made into pixels.
//
// An exact picture was drawn for one size and one quarter-pixel phase of the
// pen, and is copied to the device pixels it was made for: its top left
// corner lies (ox, oy) device pixels from the whole pixel the pen is in. A
// sprite is a bitmap from a strike, scaled to the size asked for; em holds
// its left edge, its top above the baseline, its width and its height in ems.
type colorPic struct {
	t      *tex
	ox, oy int
	sprite bool
	em     [4]float64
}

// exactKey names an exact picture in a face's cache.
type exactKey struct {
	g     uint16
	size  int32 // device pixels per em times 64
	phase uint8 // quarter pixels the pen sits right of a pixel edge
	fg    uint32
	kind  uint8
}

// spriteKey names a sprite: the strike is chosen by the size in whole pixels.
type spriteKey struct {
	g     uint16
	ppem  int32
	alpha uint8
}

type cacheCount struct{}

// faceColor tells which colour formats of the face the renderer must try.
type faceColor struct {
	any, paint, svg, bitmap bool
}

func (r *renderer) colorOf(f *onerender.FontFace) faceColor {
	if c, ok := r.faceCol[f]; ok {
		return c
	}
	var c faceColor
	if ff := f.Face; ff != nil {
		c.paint = ff.HasTable(onefont.TagCOLR)
		c.svg = ff.HasTable(onefont.TagSVG)
		c.bitmap = ff.HasTable(onefont.TagSbix) || ff.HasTable(onefont.TagCBDT) && ff.HasTable(onefont.TagCBLC)
		c.any = c.paint || c.svg || c.bitmap
	}
	if r.faceCol == nil {
		r.faceCol = map[*onerender.FontFace]faceColor{}
	}
	r.faceCol[f] = c
	return c
}

// remember stores a picture in the face's cache. A face that has made too
// many forgets them all, which a page with one fixed set of sizes never
// reaches.
func remember(f *onerender.FontFace, key any, pic *colorPic) {
	m := facecache.Map(f)
	v, _ := m.LoadOrStore(cacheCount{}, new(atomic.Int64))
	if n := v.(*atomic.Int64); n.Add(1) > maxColorCache {
		m.Range(func(k, _ any) bool {
			if _, isCount := k.(cacheCount); !isCount {
				m.Delete(k)
			}
			return true
		})
		n.Store(1)
	}
	m.Store(key, pic)
}

// drawColorPaint draws glyph g from the COLR paint graph of the face, and
// reports whether the glyph has one.
func (r *renderer) drawColorPaint(rd *onerender.RunData, g uint16, px, py float64) bool {
	c := rd.Face.Face.Colors()
	if c == nil || !c.HasPaint(onefont.GlyphID(g)) {
		return false
	}
	return r.drawExact(rd, g, px, py, 1)
}

// drawColorRaster draws glyph g from a bitmap strike of the face or, failing
// that, from its SVG document, and reports whether it had one.
func (r *renderer) drawColorRaster(rd *onerender.RunData, g uint16, px, py float64, fc faceColor) bool {
	if fc.bitmap {
		if pic := r.spriteFor(rd, g); pic != nil {
			r.drawSprite(pic, px, py, rd.Size, rd.SynthSlant)
			return true
		}
	}
	if fc.svg {
		if _, ok := rd.Face.Face.SVGDocument(onefont.GlyphID(g)); ok {
			return r.drawExact(rd, g, px, py, 2)
		}
	}
	return false
}

// drawExact draws a glyph from a picture made for the device pixels it covers.
func (r *renderer) drawExact(rd *onerender.RunData, g uint16, px, py float64, kind uint8) bool {
	pic, ipx, ipy, pen, kd := r.exactFor(rd, g, px, py, kind, rd.Color)
	if pic == nil {
		return false
	}
	// The picture's corner in local space: its device pixel less the pen's.
	x0 := px + (ipx+float64(pic.ox)-pen.X)*kd
	y0 := py + (ipy+float64(pic.oy)-pen.Y)*kd
	dst := onerender.Rect{X: x0, Y: y0, W: float64(pic.t.w) * kd, H: float64(pic.t.h) * kd}
	r.drawTexture(pic.t, onerender.Rect{W: float64(pic.t.w), H: float64(pic.t.h)}, dst, true, nil)
	return true
}

// exactFor finds the exact picture of glyph g for the pen at (px, py), made
// with fg as the text colour: the picture, the whole device pixel its corner
// offsets count from, the pen in layer pixels and the size of a device pixel
// in local units. The picture is nil when the glyph cannot be drawn.
func (r *renderer) exactFor(rd *onerender.RunData, g uint16, px, py float64, kind uint8, fg onerender.Color) (pic *colorPic, ipx, ipy float64, pen oneimage.Vec2, kd float64) {
	upem := float64(rd.Face.Face.UnitsPerEm())
	sx, _ := r.scales()
	k := sx / r.dpr // the scale of the matrix alone
	pen = r.devM().Apply(oneimage.Vec2{X: px, Y: py})
	ipx = math.Floor(pen.X)
	phase := int(math.Floor((pen.X-ipx)*4 + 0.5))
	if phase >= 4 {
		phase, ipx = 0, ipx+1
	}
	// The baseline sits on a whole device pixel, as text is placed in browsers.
	ipy = math.Floor(pen.Y + 0.5)
	size := rd.Size * sx
	if !(size > 0) || !(upem > 0) || size > 4096 {
		return nil, 0, 0, pen, 0
	}
	key := exactKey{g: g, size: int32(math.Round(size * 64)), phase: uint8(phase), fg: packColor(fg), kind: kind}
	if v, ok := facecache.Map(rd.Face).Load(key); ok {
		pic = v.(*colorPic)
	} else {
		pic = r.makeExact(rd.Face, g, size/upem, float64(phase)/4, fg, kind)
		remember(rd.Face, key, pic)
	}
	if pic.t == nil {
		return nil, 0, 0, pen, 0
	}
	return pic, ipx, ipy, pen, 1 / (r.dpr * k)
}

// silhouette collects the shapes of the colour glyphs of one run, in
// coverage over a device region, so a text shadow can blur them once and
// fill them with the shadow colour: browsers shadow an emoji by its outline,
// not by its colours.
type silhouette struct {
	reg   image.Rectangle // surface pixels
	plane []float32
}

// newSilhouette opens a silhouette over the device pixels the run's bounds
// and a blur of the given size can reach, or nil when none is visible.
func (r *renderer) newSilhouette(bounds onerender.Rect, blur float64) *silhouette {
	sx, sy := r.scales()
	mx, my := int(math.Ceil(3*blur/2*sx))+1, int(math.Ceil(3*blur/2*sy))+1
	vis := r.st.clip.rect.Intersect(r.cur.rect())
	painted := vis.Intersect(r.localBounds(bounds))
	if painted.Empty() {
		return nil
	}
	reg := image.Rect(painted.Min.X-mx, painted.Min.Y-my, painted.Max.X+mx, painted.Max.Y+my)
	if reg.Dx()*reg.Dy() > r.maxLive {
		r.fail(errLayer)
		return nil
	}
	return &silhouette{reg: reg, plane: make([]float32, reg.Dx()*reg.Dy())}
}

// stamp adds the alpha of t, whose top left pixel lies at surface pixel
// (x, y), to the shape.
func (s *silhouette) stamp(t *tex, x, y int) {
	w := s.reg.Dx()
	for ty := 0; ty < t.h; ty++ {
		py := y + ty - s.reg.Min.Y
		if py < 0 || py >= s.reg.Dy() {
			continue
		}
		for tx := 0; tx < t.w; tx++ {
			px := x + tx - s.reg.Min.X
			if px < 0 || px >= w {
				continue
			}
			a := float32(t.pix[4*(ty*t.w+tx)+3]) / 255
			o := &s.plane[py*w+px]
			*o = *o + a - *o*a
		}
	}
}

// stampColorGlyph adds the shape of glyph g to s and reports whether the
// glyph is a colour picture.
func (r *renderer) stampColorGlyph(s *silhouette, rd *onerender.RunData, g uint16, px, py float64, fc faceColor) bool {
	opaque := onerender.Color{A: 1}
	kind := uint8(0)
	if c := rd.Face.Face.Colors(); fc.paint && c != nil && c.HasPaint(onefont.GlyphID(g)) {
		kind = 1
	} else if rd.Face.ColorLayers(g) != nil {
		return false
	} else if fc.bitmap && r.spriteFor(rd, g) != nil {
		pic := r.spriteFor(rd, g)
		if s == nil {
			return true
		}
		sx, sy := r.scales()
		dw, dh := int(math.Round(pic.em[2]*rd.Size*sx)), int(math.Round(pic.em[3]*rd.Size*sy))
		if dw < 1 || dh < 1 || dw > 4096 || dh > 4096 {
			return true
		}
		at := r.devM().Apply(oneimage.Vec2{X: px + pic.em[0]*rd.Size, Y: py - pic.em[1]*rd.Size})
		s.stamp(fitAlpha(pic.t, dw, dh), int(math.Round(at.X))+r.cur.x0, int(math.Round(at.Y))+r.cur.y0)
		return true
	} else if fc.svg {
		if _, ok := rd.Face.Face.SVGDocument(onefont.GlyphID(g)); !ok {
			return false
		}
		kind = 2
	} else {
		return false
	}
	if s == nil {
		return true
	}
	pic, ipx, ipy, _, _ := r.exactFor(rd, g, px, py, kind, opaque)
	if pic != nil {
		s.stamp(pic.t, int(ipx)+pic.ox+r.cur.x0, int(ipy)+pic.oy+r.cur.y0)
	}
	return true
}

// fitAlpha scales the alpha of t to w by h pixels, averaging the source pixels
// each result pixel covers.
func fitAlpha(t *tex, w, h int) *tex {
	out := &tex{w: w, h: h, pix: make([]uint8, w*h*4)}
	for y := 0; y < h; y++ {
		y0, y1 := y*t.h/h, max((y+1)*t.h/h, y*t.h/h+1)
		for x := 0; x < w; x++ {
			x0, x1 := x*t.w/w, max((x+1)*t.w/w, x*t.w/w+1)
			sum, n := 0, 0
			for sy := y0; sy < y1 && sy < t.h; sy++ {
				for sx := x0; sx < x1 && sx < t.w; sx++ {
					sum += int(t.pix[4*(sy*t.w+sx)+3])
					n++
				}
			}
			if n > 0 {
				out.pix[4*(y*w+x)+3] = uint8(sum / n)
			}
		}
	}
	return out
}

func packColor(c onerender.Color) uint32 {
	n := toNRGBA(c)
	return uint32(n.R)<<24 | uint32(n.G)<<16 | uint32(n.B)<<8 | uint32(n.A)
}

// makeExact draws one glyph at s device pixels per font unit with the pen a
// fraction fx of a pixel right of a pixel edge. The result is never nil;
// its t is nil when the glyph cannot be drawn.
func (r *renderer) makeExact(face *onerender.FontFace, g uint16, s, fx float64, fg onerender.Color, kind uint8) *colorPic {
	none := &colorPic{}
	f := face.Face
	var box onefont.Rect
	upem := float64(f.UnitsPerEm())
	if kind == 1 {
		cols := f.Colors()
		b, ok := cols.ClipBox(onefont.GlyphID(g))
		if !ok {
			b = onefont.Rect{MinX: float32(-0.25 * upem), MinY: float32(-0.4 * upem), MaxX: float32(1.5 * upem), MaxY: float32(1.2 * upem)}
		}
		box = b
	} else {
		m := f.Metrics()
		adv := float64(f.Advance(onefont.GlyphID(g)))
		box = onefont.Rect{MinX: float32(-0.25 * upem), MinY: float32(-float64(m.Descender) - 0.1*upem), MaxX: float32(adv + 0.25*upem), MaxY: float32(float64(m.Ascender) + 0.1*upem)}
	}
	if !(box.MaxX > box.MinX && box.MaxY > box.MinY) {
		return none
	}
	// y is down in the picture: font y maps to fy - y*s, with the pen at
	// the picture's row of whole pixels.
	x0 := int(math.Floor(fx + float64(box.MinX)*s))
	x1 := int(math.Ceil(fx + float64(box.MaxX)*s))
	y0 := int(math.Floor(-float64(box.MaxY) * s))
	y1 := int(math.Ceil(-float64(box.MinY) * s))
	w, h := x1-x0, y1-y0
	if w < 1 || h < 1 || w > 8192 || h > 8192 || w*h > maxColorPicPixels {
		return none
	}
	pm := oneimage.NewPixmap(image.Rect(0, 0, w, h), oneimage.NRGBA8)
	m := m32{s, 0, 0, -s, fx - float64(x0), -float64(y0)}
	switch kind {
	case 1:
		cp := &colrPainter{r: r, face: face, cols: f.Colors(), w: w, h: h}
		cp.fg = color.NRGBA{R: toNRGBA(fg).R, G: toNRGBA(fg).G, B: toNRGBA(fg).B, A: 255}
		root, ok := cp.cols.Root(onefont.GlyphID(g))
		if !ok {
			return none
		}
		cp.paint(pm, root, m, 0)
	default:
		if !r.svgGlyph(pm, f, g, s, fx-float64(x0), -float64(y0), box) {
			return none
		}
	}
	t := pixmapTex(pm)
	if t == nil {
		return none
	}
	// The text colour's own transparency fades the whole glyph.
	if a := toNRGBA(fg).A; a < 255 {
		for i := 3; i < len(t.pix); i += 4 {
			t.pix[i] = uint8((int(t.pix[i])*int(a) + 127) / 255)
		}
	}
	return &colorPic{t: t, ox: x0, oy: y0}
}

// colrPainter draws one COLR paint graph onto pixmaps of one size.
type colrPainter struct {
	r     *renderer
	face  *onerender.FontFace
	cols  *onefont.Colors
	fg    color.NRGBA
	w, h  int
	nodes int
	stops []onefont.ColorStop
}

func affineM(a onefont.Affine) m32 {
	return m32{float64(a.A), float64(a.B), float64(a.C), float64(a.D), float64(a.E), float64(a.F)}
}

// colour returns a palette entry at an alpha; entry 0xFFFF is the text colour.
func (cp *colrPainter) colour(idx uint16, alpha float32) (color.NRGBA, bool) {
	var c color.NRGBA
	if idx == onefont.ForegroundColor {
		c = cp.fg
	} else {
		pc, ok := cp.face.PaletteColor(idx)
		if !ok {
			return c, false
		}
		c = toNRGBA(pc)
	}
	if alpha < 1 {
		c.A = uint8(math.Floor(float64(c.A)*math.Max(0, float64(alpha)) + 0.5))
	}
	return c, true
}

// paint draws the paint ref names onto dst, with font units mapped to the
// pixmap by m.
func (cp *colrPainter) paint(dst *oneimage.Pixmap, ref onefont.PaintRef, m m32, depth int) {
	if depth > colrMaxDepth || cp.nodes >= colrMaxNodes {
		return
	}
	cp.nodes++
	p, err := cp.cols.Paint(ref)
	if err != nil {
		return
	}
	switch p.Kind {
	case onefont.PaintColrLayers:
		for i := 0; i < p.NumLayers && cp.nodes < colrMaxNodes; i++ {
			lr, err := cp.cols.Layer(p.FirstLayer + i)
			if err != nil {
				return
			}
			cp.paint(dst, lr, m, depth+1)
		}
	case onefont.PaintGlyph:
		if path, ok := cp.outline(uint16(p.Glyph), m); ok {
			cp.fillWith(dst, path, p.Child, m, depth+1)
		}
	case onefont.PaintColrGlyph:
		if root, ok := cp.cols.Root(p.Glyph); ok {
			cp.paint(dst, root, m, depth+1)
		}
	case onefont.PaintTransform:
		cp.paint(dst, p.Child, affineM(p.Matrix).Mul(m), depth+1)
	case onefont.PaintComposite:
		back := oneimage.NewPixmap(dst.Rect, oneimage.NRGBA8)
		cp.paint(back, p.Backdrop, m, depth+1)
		src := oneimage.NewPixmap(dst.Rect, oneimage.NRGBA8)
		cp.paint(src, p.Source, m, depth+1)
		cp.blend(back, src, p.Mode)
		cp.blend(dst, back, onefont.CompositeSrcOver)
	default:
		// A fill with no glyph to cut it fills the whole picture.
		if br := cp.brush(&p, m); br != nil {
			_ = dst.FillPath(br, rectPathPx(image.Rect(0, 0, cp.w, cp.h)))
		}
	}
}

// fillWith fills the outline (in picture pixels) with what the child paint
// draws: a colour or gradient directly, anything else through a picture of
// its own.
func (cp *colrPainter) fillWith(dst *oneimage.Pixmap, outline oneimage.Path, child onefont.PaintRef, m m32, depth int) {
	if depth > colrMaxDepth || cp.nodes >= colrMaxNodes {
		return
	}
	cp.nodes++
	p, err := cp.cols.Paint(child)
	if err != nil {
		return
	}
	switch p.Kind {
	case onefont.PaintSolid, onefont.PaintLinearGradient, onefont.PaintRadialGradient, onefont.PaintSweepGradient:
		if br := cp.brush(&p, m); br != nil {
			_ = dst.FillPath(br, outline)
		}
	case onefont.PaintTransform:
		cp.fillWith(dst, outline, p.Child, affineM(p.Matrix).Mul(m), depth+1)
	default:
		layer := oneimage.NewPixmap(dst.Rect, oneimage.NRGBA8)
		cp.paint(layer, child, m, depth)
		_ = dst.FillPath(&layerBrush{pm: layer, w: cp.w, h: cp.h}, outline)
	}
}

// outline builds the outline of glyph g in picture pixels.
func (cp *colrPainter) outline(g uint16, m m32) (oneimage.Path, bool) {
	o := cp.r.outlineOf(cp.face, g)
	if len(o.segs) == 0 {
		return oneimage.Path{}, false
	}
	var b oneimage.PathBuilder
	pt := func(q onefont.Point) (float64, float64) {
		v := m.Apply(oneimage.Vec2{X: float64(q.X), Y: float64(q.Y)})
		return v.X, v.Y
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
	return path, err == nil
}

// blend draws src over dst with a PaintComposite mode (COLR version 1,
// compositing modes: Porter-Duff operators and the CSS blend modes).
func (cp *colrPainter) blend(dst, src *oneimage.Pixmap, mode onefont.CompositeMode) {
	var opts []oneimage.DrawOption
	switch mode {
	case onefont.CompositeClear:
		opts = append(opts, oneimage.WithDrawComposition(oneimage.CompClear))
	case onefont.CompositeSrc:
		opts = append(opts, oneimage.WithDrawComposition(oneimage.CompSrc))
	case onefont.CompositeDest:
		return
	case onefont.CompositeSrcOver:
	case onefont.CompositeDestOver:
		opts = append(opts, oneimage.WithDrawComposition(oneimage.CompDestOver))
	case onefont.CompositeSrcIn:
		opts = append(opts, oneimage.WithDrawComposition(oneimage.CompSrcIn))
	case onefont.CompositeDestIn:
		opts = append(opts, oneimage.WithDrawComposition(oneimage.CompDestIn))
	case onefont.CompositeSrcOut:
		opts = append(opts, oneimage.WithDrawComposition(oneimage.CompSrcOut))
	case onefont.CompositeDestOut:
		opts = append(opts, oneimage.WithDrawComposition(oneimage.CompDestOut))
	case onefont.CompositeSrcAtop:
		opts = append(opts, oneimage.WithDrawComposition(oneimage.CompSrcAtop))
	case onefont.CompositeDestAtop:
		opts = append(opts, oneimage.WithDrawComposition(oneimage.CompDestAtop))
	case onefont.CompositeXor:
		opts = append(opts, oneimage.WithDrawComposition(oneimage.CompXor))
	case onefont.CompositePlus:
		opts = append(opts, oneimage.WithDrawComposition(oneimage.CompPlus))
	default:
		bm, ok := compositeBlend[mode]
		if !ok {
			return
		}
		opts = append(opts, oneimage.WithDrawBlend(bm))
	}
	_ = dst.FillPath(&layerBrush{pm: src, w: cp.w, h: cp.h}, rectPathPx(image.Rect(0, 0, cp.w, cp.h)), opts...)
}

var compositeBlend = map[onefont.CompositeMode]oneimage.BlendMode{
	onefont.CompositeScreen:     oneimage.BlendScreen,
	onefont.CompositeOverlay:    oneimage.BlendOverlay,
	onefont.CompositeDarken:     oneimage.BlendDarken,
	onefont.CompositeLighten:    oneimage.BlendLighten,
	onefont.CompositeColorDodge: oneimage.BlendColorDodge,
	onefont.CompositeColorBurn:  oneimage.BlendColorBurn,
	onefont.CompositeHardLight:  oneimage.BlendHardLight,
	onefont.CompositeSoftLight:  oneimage.BlendSoftLight,
	onefont.CompositeDifference: oneimage.BlendDifference,
	onefont.CompositeExclusion:  oneimage.BlendExclusion,
	onefont.CompositeMultiply:   oneimage.BlendMultiply,
	onefont.CompositeHue:        oneimage.BlendHue,
	onefont.CompositeSaturation: oneimage.BlendSaturation,
	onefont.CompositeColor:      oneimage.BlendColor,
	onefont.CompositeLuminosity: oneimage.BlendLuminosity,
}

// colourLine reads the stops of a gradient's colour line, sorted by offset,
// and the range they span. ok is false when the line draws nothing.
func (cp *colrPainter) colourLine(p *onefont.Paint) (stops []oneimage.Stop, lo, hi float64, ok bool) {
	cp.stops = cp.cols.AppendStops(cp.stops[:0], p)
	ss := cp.stops
	if len(ss) > 256 {
		ss = ss[:256]
	}
	if len(ss) == 0 {
		return nil, 0, 0, false
	}
	slices.SortStableFunc(ss, func(a, b onefont.ColorStop) int {
		switch {
		case a.Offset < b.Offset:
			return -1
		case a.Offset > b.Offset:
			return 1
		}
		return 0
	})
	lo, hi = float64(ss[0].Offset), float64(ss[len(ss)-1].Offset)
	if len(ss) == 1 {
		c, ok := cp.colour(ss[0].PaletteIndex, ss[0].Alpha)
		return []oneimage.Stop{{Position: 0, Color: c}, {Position: 1, Color: c}}, lo, lo + 1, ok
	}
	if !(hi > lo) {
		return nil, 0, 0, false
	}
	out := make([]oneimage.Stop, 0, len(ss))
	for _, s := range ss {
		c, ok := cp.colour(s.PaletteIndex, s.Alpha)
		if !ok {
			continue
		}
		out = append(out, oneimage.Stop{Position: (float64(s.Offset) - lo) / (hi - lo), Color: c})
	}
	return out, lo, hi, len(out) > 0
}

func repetition(e onefont.Extend) oneimage.Repetition {
	switch e {
	case onefont.ExtendRepeat:
		return oneimage.GradientRepeat
	case onefont.ExtendReflect:
		return oneimage.GradientReflect
	}
	return oneimage.GradientClamp
}

// brush makes the brush of a solid or gradient paint; m maps its font units
// to the picture. nil means it draws nothing.
func (cp *colrPainter) brush(p *onefont.Paint, m m32) oneimage.Brush {
	switch p.Kind {
	case onefont.PaintSolid:
		c, ok := cp.colour(p.PaletteIndex, p.Alpha)
		if !ok {
			return nil
		}
		return oneimage.SolidBrush(c)
	case onefont.PaintLinearGradient:
		stops, lo, hi, ok := cp.colourLine(p)
		if !ok {
			return nil
		}
		// The colour line runs from p0 along the normal of p0p2, to where
		// p1 projects onto it (COLR version 1, PaintLinearGradient).
		x0, y0 := float64(p.X0), float64(p.Y0)
		vx, vy := float64(p.X2)-x0, float64(p.Y2)-y0
		n := math.Hypot(vx, vy)
		if n == 0 {
			return nil
		}
		nx, ny := -vy/n, vx/n
		dx, dy := float64(p.X1)-x0, float64(p.Y1)-y0
		d := dx*nx + dy*ny
		ex, ey := nx*d, ny*d
		if ex == 0 && ey == 0 {
			return nil
		}
		s := oneimage.Vec2{X: x0 + ex*lo, Y: y0 + ey*lo}
		e := oneimage.Vec2{X: x0 + ex*hi, Y: y0 + ey*hi}
		br, err := oneimage.LinearGradientBrush(s, e, stops, oneimage.WithBrushTransform(m), oneimage.WithRepetition(repetition(p.Extend)))
		if err != nil {
			return nil
		}
		return br
	case onefont.PaintRadialGradient:
		stops, lo, hi, ok := cp.colourLine(p)
		if !ok {
			return nil
		}
		at := func(t float64) (x, y, r float64) {
			return float64(p.X0) + float64(p.X1-p.X0)*t, float64(p.Y0) + float64(p.Y1-p.Y0)*t, float64(p.R0) + float64(p.R1-p.R0)*t
		}
		ax, ay, ar := at(lo)
		bx, by, brad := at(hi)
		if ar < 0 || brad < 0 {
			return nil
		}
		if brad == 0 {
			if ar == 0 {
				return nil
			}
			// The outer circle must have a radius: swap the ends.
			ax, ay, ar, bx, by, brad = bx, by, brad, ax, ay, ar
			stops = reverseStops(stops)
		}
		br, err := oneimage.RadialGradientBrush(oneimage.Vec2{X: bx, Y: by}, brad, stops, oneimage.WithBrushTransform(m),
			oneimage.WithFocal(oneimage.Vec2{X: ax, Y: ay}, ar), oneimage.WithRepetition(repetition(p.Extend)))
		if err != nil {
			return nil
		}
		return br
	case onefont.PaintSweepGradient:
		stops, lo, hi, ok := cp.colourLine(p)
		if !ok {
			return nil
		}
		inv, ok := m.Invert()
		if !ok {
			return nil
		}
		a0, a1 := float64(p.StartAngle), float64(p.EndAngle)
		return newSweepBrush(float64(p.X0), float64(p.Y0), a0+(a1-a0)*lo, a0+(a1-a0)*hi, stops, p.Extend, inv)
	}
	return nil
}

func reverseStops(s []oneimage.Stop) []oneimage.Stop {
	out := make([]oneimage.Stop, len(s))
	for i, st := range s {
		out[len(s)-1-i] = oneimage.Stop{Position: 1 - st.Position, Color: st.Color}
	}
	return out
}

// sweepBrush paints the angle around a centre, counter-clockwise from the
// positive x axis of font space (y up), through the colour stops.
type sweepBrush struct {
	cx, cy, a0, span float64
	stops            []oneimage.Stop
	ext              onefont.Extend
	inv              m32 // picture pixels to font units
}

func newSweepBrush(cx, cy, a0, a1 float64, stops []oneimage.Stop, ext onefont.Extend, inv m32) oneimage.Brush {
	if a1 == a0 {
		return nil
	}
	return &sweepBrush{cx: cx, cy: cy, a0: a0, span: a1 - a0, stops: stops, ext: ext, inv: inv}
}

func (b *sweepBrush) FillRow(x, y int, rgba []float32) {
	for i := 0; i < len(rgba)/4; i++ {
		q := b.inv.Apply(oneimage.Vec2{X: float64(x+i) + 0.5, Y: float64(y) + 0.5})
		deg := math.Atan2(q.Y-b.cy, q.X-b.cx) * 180 / math.Pi
		t := (deg - b.a0) / b.span
		t -= math.Floor((deg-b.a0)/360) * 360 / b.span // the angle's turn nearest the start
		switch b.ext {
		case onefont.ExtendRepeat:
			t -= math.Floor(t)
		case onefont.ExtendReflect:
			t = math.Mod(t, 2)
			if t < 0 {
				t += 2
			}
			if t > 1 {
				t = 2 - t
			}
		}
		c := b.colourAt(t)
		rgba[4*i], rgba[4*i+1], rgba[4*i+2], rgba[4*i+3] = c[0], c[1], c[2], c[3]
	}
}

// colourAt interpolates the stops at t on premultiplied colour, clamping
// outside the first and last stop.
func (b *sweepBrush) colourAt(t float64) [4]float32 {
	s := b.stops
	pre := func(c color.NRGBA) [4]float64 {
		a := float64(c.A) / 255
		return [4]float64{float64(c.R) / 255 * a, float64(c.G) / 255 * a, float64(c.B) / 255 * a, a}
	}
	var c [4]float64
	switch {
	case t <= s[0].Position:
		c = pre(s[0].Color)
	case t >= s[len(s)-1].Position:
		c = pre(s[len(s)-1].Color)
	default:
		i := 1
		for i < len(s)-1 && s[i].Position < t {
			i++
		}
		lo, hi := s[i-1], s[i]
		f := 0.0
		if hi.Position > lo.Position {
			f = (t - lo.Position) / (hi.Position - lo.Position)
		}
		p, q := pre(lo.Color), pre(hi.Color)
		for k := range c {
			c[k] = p[k] + (q[k]-p[k])*f
		}
	}
	if c[3] <= 0 {
		return [4]float32{}
	}
	return [4]float32{float32(c[0] / c[3]), float32(c[1] / c[3]), float32(c[2] / c[3]), float32(c[3])}
}

// ---- bitmaps ----

// spriteFor returns the bitmap picture of glyph g for the size of the run,
// from the smallest strike that is at least as large as the size drawn, or
// the largest when none is.
func (r *renderer) spriteFor(rd *onerender.RunData, g uint16) *colorPic {
	sx, _ := r.scales()
	ppem := int32(math.Ceil(rd.Size * sx))
	if ppem < 1 {
		ppem = 1
	}
	alpha := toNRGBA(rd.Color).A
	key := spriteKey{g: g, ppem: ppem, alpha: alpha}
	if v, ok := facecache.Map(rd.Face).Load(key); ok {
		if pic := v.(*colorPic); pic.t != nil {
			return pic
		}
		return nil
	}
	pic := makeSprite(rd.Face.Face, g, int(ppem))
	if pic == nil {
		pic = &colorPic{}
	} else if alpha < 255 {
		// The text colour's transparency fades the whole glyph.
		faded := *pic.t
		faded.pix = slices.Clone(pic.t.pix)
		for i := 3; i < len(faded.pix); i += 4 {
			faded.pix[i] = uint8((int(faded.pix[i])*int(alpha) + 127) / 255)
		}
		c := *pic
		c.t = &faded
		pic = &c
	}
	remember(rd.Face, key, pic)
	if pic.t == nil {
		return nil
	}
	return pic
}

func makeSprite(f *onefont.Face, g uint16, ppem int) *colorPic {
	bm, ok := f.BestBitmap(onefont.GlyphID(g), ppem)
	if !ok || len(bm.Data) == 0 || bm.PpemY <= 0 {
		return nil
	}
	dec, err := oneimage.DecodeBytes(bm.Data)
	if err != nil || len(dec.Frames) == 0 || dec.Frames[0].Image == nil {
		return nil
	}
	t := imageTex(dec.Frames[0].Image)
	if t == nil {
		return nil
	}
	// The bitmap's size comes from its pixels: a strike may be scaled.
	k := float64(bm.PpemY)
	w, h := float64(t.w), float64(t.h)
	return &colorPic{t: t, sprite: true, em: [4]float64{float64(bm.X) / k, (float64(bm.Y) + h) / k, w / k, h / k}}
}

// drawSprite draws a bitmap glyph at the pen position (px, py) for a font
// size in CSS px. A face synthesised as italic shears the bitmap about the
// baseline by slant; a synthesised bold leaves a bitmap alone, as in browsers.
func (r *renderer) drawSprite(pic *colorPic, px, py, size, slant float64) {
	dst := onerender.Rect{X: px + pic.em[0]*size, Y: py - pic.em[1]*size, W: pic.em[2] * size, H: pic.em[3] * size}
	if slant != 0 {
		saved := r.st.m
		r.st.m = oneimage.Matrix3x2{1, 0, -slant, 1, slant * py, 0}.Mul(saved)
		r.devValid = false
		defer func() { r.st.m, r.devValid = saved, false }()
	}
	r.drawTexture(pic.t, onerender.Rect{W: float64(pic.t.w), H: float64(pic.t.h)}, dst, true, nil)
}
