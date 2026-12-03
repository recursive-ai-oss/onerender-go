package pdf

import (
	"fmt"
	"image/color"
	"math"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// islandLeaf rasterizes one item PDF cannot express and places the picture.
func (e *emitter) islandLeaf(i int, it *onerender.Item) {
	e.island(i, i, it.Root)
}

// islandRange rasterizes a whole scope (push through pop) and returns the
// index of its pop.
func (e *emitter) islandRange(from, match int) int {
	if match <= from {
		match = len(e.l.Items()) - 1
	}
	var area onerender.Rect
	items := e.l.Items()
	for k := from; k <= match && k < len(items); k++ {
		if it := &items[k]; !it.Kind.IsPush() && !it.Kind.IsPop() {
			area = unionR(area, it.Layer)
		}
	}
	e.island(from, match, area)
	return match
}

// island draws items from..to (inclusive, a whole scope or one leaf) into a
// picture at the writer's raster resolution and places it where the items
// were. The picture covers the items' extent in the current local space.
func (e *emitter) island(from, to int, rootArea onerender.Rect) {
	if !(rootArea.W > 0 && rootArea.H > 0) {
		return
	}
	// The picture is made in the current local space, so enclosing
	// transforms and clips of the page content still apply to it.
	inv, ok := e.ctm.invert()
	if !ok {
		return
	}
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range [4][2]float64{{rootArea.X, rootArea.Y}, {rootArea.X + rootArea.W, rootArea.Y}, {rootArea.X + rootArea.W, rootArea.Y + rootArea.H}, {rootArea.X, rootArea.Y + rootArea.H}} {
		x, y := inv.apply(p[0], p[1])
		x0, x1 = math.Min(x0, x), math.Max(x1, x)
		y0, y1 = math.Min(y0, y), math.Max(y1, y)
	}
	// Only what the page shows is worth drawing.
	loc := e.localPage()
	x0, y0 = math.Max(x0, loc.X), math.Max(y0, loc.Y)
	x1, y1 = math.Min(x1, loc.X+loc.W), math.Min(y1, loc.Y+loc.H)
	b := onerender.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	if !(b.W > 0 && b.H > 0) {
		return
	}
	dpr := e.w.opt.dpi() / 96
	if shadowOnly(e.l, from, to) {
		// A blur has no detail finer than its deviation, so a shadow needs
		// far fewer samples than the text or boxes around it.
		dpr = math.Min(dpr, 1)
	}
	pw, ph := math.Ceil(float64(b.W*dpr)), math.Ceil(float64(b.H*dpr))
	if px := float64(pw * ph); px > MaxIslandPixels {
		f := math.Sqrt(MaxIslandPixels / px)
		dpr = float64(dpr * f)
		pw, ph = math.Ceil(float64(b.W*dpr)), math.Ceil(float64(b.H*dpr))
		e.w.diag(onerender.DiagLimitExceeded, fmt.Sprintf("a rasterized island is too large; it is drawn at %.0f dpi", dpr*96))
	}
	if e.w.islandPx+int64(pw*ph) > MaxDocumentIslandPixels {
		e.w.diag(onerender.DiagLimitExceeded, "the file has too many rasterized pixels; an island was left out")
		return
	}
	e.w.islandPx += int64(pw * ph)
	sub := onerender.NewDisplayList()
	if err := sub.PushTransform(onerender.MakeItemID(0xFFFFFFFE, 1, 1), onerender.Matrix{1, 0, 0, 1, -b.X, -b.Y}); err != nil {
		e.fail(err)
		return
	}
	if err := copyItems(sub, e.l, from, to); err != nil {
		e.w.diag(onerender.DiagUnsupported, "an island could not be copied: "+err.Error())
		return
	}
	if err := sub.CloseScopes(); err != nil {
		e.fail(err)
		return
	}
	img, err := raster.RenderContext(e.ctx, sub, int(pw), int(ph), raster.Options{
		DevicePixelRatio: dpr, Background: color.NRGBA{}, Images: e.w.opt.Images,
		Diagnose: func(d onerender.Diagnostic) { e.w.diags = append(e.w.diags, d) },
	})
	if err != nil {
		e.fail(err)
		return
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	rgb := make([]byte, w*h*3)
	alpha := make([]byte, w*h)
	opaque := true
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride:]
		for x := 0; x < w; x++ {
			p := y*w + x
			rgb[3*p], rgb[3*p+1], rgb[3*p+2], alpha[p] = row[4*x], row[4*x+1], row[4*x+2], row[4*x+3]
			if alpha[p] != 255 {
				opaque = false
			}
		}
	}
	d := onepdf.NewDict()
	d.Set("Type", onepdf.Name("XObject"))
	d.Set("Subtype", onepdf.Name("Image"))
	d.Set("Width", onepdf.Int(w))
	d.Set("Height", onepdf.Int(h))
	d.Set("ColorSpace", onepdf.Name("DeviceRGB"))
	d.Set("BitsPerComponent", onepdf.Int(8))
	d.Set("Interpolate", onepdf.Bool(true))
	if !opaque {
		md := onepdf.NewDict()
		md.Set("Type", onepdf.Name("XObject"))
		md.Set("Subtype", onepdf.Name("Image"))
		md.Set("Width", onepdf.Int(w))
		md.Set("Height", onepdf.Int(h))
		md.Set("ColorSpace", onepdf.Name("DeviceGray"))
		md.Set("BitsPerComponent", onepdf.Int(8))
		ms := onepdf.NewStream(md, nil)
		if err := ms.SetData(alpha, !e.w.opt.Uncompressed); err != nil {
			e.fail(err)
			return
		}
		mref, err := e.w.doc.AddObject(ms)
		if err != nil {
			e.fail(err)
			return
		}
		d.Set("SMask", mref)
	}
	st := onepdf.NewStream(d, nil)
	if err := st.SetData(rgb, !e.w.opt.Uncompressed); err != nil {
		e.fail(err)
		return
	}
	ref, err := e.w.doc.AddObject(st)
	if err != nil {
		e.fail(err)
		return
	}
	name := e.w.nextName("Im")
	e.res.xobj[name] = ref
	e.w.diag(onerender.DiagUnsupported, fmt.Sprintf("rasterized an island of %d by %d pixels at %.0f dpi", w, h, dpr*96))
	e.mark(rootArea, "")
	e.q()
	e.c.op("cm", b.W, 0, 0, -b.H, b.X, b.Y+b.H)
	e.c.name(name)
	e.c.raw("Do\n")
	e.bigQ()
}

// shadowOnly reports whether the items are one blurred box shadow.
func shadowOnly(l *onerender.DisplayList, from, to int) bool {
	if from != to {
		return false
	}
	it := l.Item(from)
	if it.Kind != onerender.ItemBoxShadow {
		return false
	}
	d := l.ShadowOf(from)
	return d != nil && d.Blur > 0
}

// copyItems adds items from..to of src to dst, leaving out tag and host
// scopes, which draw nothing.
func copyItems(dst, src *onerender.DisplayList, from, to int) error {
	items := src.Items()
	var skip []bool
	for k := from; k <= to && k < len(items); k++ {
		it := &items[k]
		var err error
		switch it.Kind {
		case onerender.ItemFillRect, onerender.ItemFillRoundedRect, onerender.ItemFillPath:
			p := it.Paint
			if p.Kind != onerender.PaintSolid {
				g, stops := src.GradientOf(p.Gradient)
				if g == nil {
					continue
				}
				if p, err = dst.AddGradient(*g, stops); err != nil {
					return err
				}
			}
			switch it.Kind {
			case onerender.ItemFillRect:
				err = dst.FillRect(it.ID, it.Rect, p)
			case onerender.ItemFillRoundedRect:
				err = dst.FillRoundedRect(it.ID, it.Rect, it.Radii, p)
			default:
				err = dst.FillPath(it.ID, src.PathOf(k), it.Rule, p)
			}
		case onerender.ItemBorder:
			if d := src.BorderOf(k); d != nil {
				err = dst.DrawBorder(it.ID, it.Rect, it.Radii, d.Sides)
			}
		case onerender.ItemBoxShadow:
			if d := src.ShadowOf(k); d != nil {
				err = dst.DrawShadow(it.ID, it.Rect, it.Radii, *d)
			}
		case onerender.ItemImage:
			if d := src.ImageOf(k); d != nil {
				err = dst.DrawImage(it.ID, *d, it.Rect)
			}
		case onerender.ItemGlyphRun:
			if r := src.RunOf(k); r != nil {
				ids, xs, ys, cl := src.GlyphsOf(k)
				err = dst.DrawGlyphRun(it.ID, onerender.GlyphRunSpec{Face: r.Face, Size: r.Size, Origin: r.Origin, Color: r.Color,
					Glyphs: ids, X: xs, Y: ys, Clusters: cl, Text: r.Text, RTL: r.RTL, Blur: r.Blur})
			}
		case onerender.ItemSVG:
			if d := src.SVGOf(k); d != nil {
				err = dst.DrawSVG(it.ID, it.Rect, d.Color, d.Markup)
			}
		case onerender.ItemBackdropFilter:
			err = dst.DrawBackdropFilter(it.ID, it.Rect, it.Radii, src.FilterOf(k))
		case onerender.ItemPushClipRect:
			err = dst.PushClipRect(it.ID, it.Rect)
			skip = append(skip, false)
		case onerender.ItemPushClipRRect:
			err = dst.PushClipRoundedRect(it.ID, it.Rect, it.Radii)
			skip = append(skip, false)
		case onerender.ItemPushClipPath:
			err = dst.PushClipPath(it.ID, src.PathOf(k), it.Rule)
			skip = append(skip, false)
		case onerender.ItemPushTransform:
			err = dst.PushTransform(it.ID, it.Matrix)
			skip = append(skip, false)
		case onerender.ItemPushTransform3D:
			if m := src.Matrix3D(k); m != nil {
				err = dst.PushTransform3D(it.ID, *m)
			}
			skip = append(skip, false)
		case onerender.ItemPushGroup:
			err = dst.PushGroup(it.ID, it.Opacity, it.Blend)
			skip = append(skip, false)
		case onerender.ItemPushFilter:
			err = dst.PushFilter(it.ID, src.FilterOf(k))
			skip = append(skip, false)
		case onerender.ItemPushMask:
			err = dst.PushMask(it.ID)
			skip = append(skip, false)
		case onerender.ItemPushMaskLayer:
			err = dst.PushMaskLayer(it.ID, it.Mode, it.Composite)
			skip = append(skip, false)
		case onerender.ItemBeginTag, onerender.ItemPushHost:
			skip = append(skip, true)
		default:
			if it.Kind.IsPop() {
				if len(skip) == 0 {
					continue
				}
				s := skip[len(skip)-1]
				skip = skip[:len(skip)-1]
				if s {
					continue
				}
				switch it.Kind {
				case onerender.ItemPopClip:
					err = dst.PopClip()
				case onerender.ItemPopTransform:
					err = dst.PopTransform()
				case onerender.ItemPopGroup:
					err = dst.PopGroup()
				case onerender.ItemPopFilter:
					err = dst.PopFilter()
				case onerender.ItemPopMask:
					err = dst.PopMask()
				case onerender.ItemPopMaskLayer:
					err = dst.PopMaskLayer()
				}
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}
