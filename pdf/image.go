package pdf

import (
	"math"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
)

// maxTiles bounds the tiles one tiled image writes; more are drawn as a
// raster island.
const maxTiles = 4096

type imgRes struct {
	name   string
	ref    onepdf.Ref
	w, h   int
	failed bool
}

// imageXObject returns the image behind a handle as an XObject: RGB samples
// with a separate soft mask when any pixel is not opaque.
func (w *Writer) imageXObject(h onerender.ImageHandle) (*imgRes, error) {
	if r, ok := w.images[h]; ok {
		if r.failed {
			return nil, nil
		}
		return r, nil
	}
	fail := func() (*imgRes, error) {
		w.images[h] = &imgRes{failed: true}
		return nil, nil
	}
	if w.opt.Images == nil {
		return fail()
	}
	iw, ih, rgba, ok := w.opt.Images.ImagePixels(h)
	if !ok || iw <= 0 || ih <= 0 || len(rgba) < iw*ih*4 {
		return fail()
	}
	rgb := make([]byte, iw*ih*3)
	alpha := make([]byte, iw*ih)
	opaque := true
	for p := 0; p < iw*ih; p++ {
		rgb[3*p], rgb[3*p+1], rgb[3*p+2] = rgba[4*p], rgba[4*p+1], rgba[4*p+2]
		alpha[p] = rgba[4*p+3]
		if alpha[p] != 255 {
			opaque = false
		}
	}
	d := onepdf.NewDict()
	d.Set("Type", onepdf.Name("XObject"))
	d.Set("Subtype", onepdf.Name("Image"))
	d.Set("Width", onepdf.Int(iw))
	d.Set("Height", onepdf.Int(ih))
	d.Set("ColorSpace", onepdf.Name("DeviceRGB"))
	d.Set("BitsPerComponent", onepdf.Int(8))
	if !opaque {
		md := onepdf.NewDict()
		md.Set("Type", onepdf.Name("XObject"))
		md.Set("Subtype", onepdf.Name("Image"))
		md.Set("Width", onepdf.Int(iw))
		md.Set("Height", onepdf.Int(ih))
		md.Set("ColorSpace", onepdf.Name("DeviceGray"))
		md.Set("BitsPerComponent", onepdf.Int(8))
		ms := onepdf.NewStream(md, nil)
		if err := ms.SetData(alpha, !w.opt.Uncompressed); err != nil {
			return nil, err
		}
		mref, err := w.doc.AddObject(ms)
		if err != nil {
			return nil, err
		}
		d.Set("SMask", mref)
	}
	st := onepdf.NewStream(d, nil)
	if err := st.SetData(rgb, !w.opt.Uncompressed); err != nil {
		return nil, err
	}
	ref, err := w.doc.AddObject(st)
	if err != nil {
		return nil, err
	}
	r := &imgRes{name: w.nextName("Im"), ref: ref, w: iw, h: ih}
	w.images[h] = r
	return r, nil
}

// image writes an image item: the source rectangle scaled to fill the item's
// rectangle, or tiled across the tile area.
func (e *emitter) image(i int, it *onerender.Item) {
	d := e.l.ImageOf(i)
	if d == nil || !(it.Rect.W > 0 && it.Rect.H > 0) {
		return
	}
	im, err := e.w.imageXObject(d.Image)
	if err != nil {
		e.fail(err)
		return
	}
	if im == nil {
		// Not a bitmap: an SVG document, drawn as an island at its size.
		e.islandLeaf(i, it)
		return
	}
	src := d.Src
	if !(src.W > 0 && src.H > 0) {
		src = onerender.Rect{W: float64(im.w), H: float64(im.h)}
	}
	e.mark(it.Root, "")
	e.res.xobj[im.name] = im.ref
	place := func(dst onerender.Rect, clip bool) {
		sx, sy := dst.W/src.W, dst.H/src.H
		wf, hf := float64(float64(im.w)*sx), float64(float64(im.h)*sy)
		x := dst.X - float64(src.X*sx)
		y := dst.Y - float64(src.Y*sy)
		e.q()
		if clip || src.X != 0 || src.Y != 0 || src.W != float64(im.w) || src.H != float64(im.h) {
			e.c.rectOp(dst)
			e.c.op("W")
			e.c.op("n")
		}
		e.c.op("cm", wf, 0, 0, -hf, x, y+hf)
		e.c.name(im.name)
		e.c.raw("Do\n")
		e.bigQ()
	}
	if !d.Tiled {
		place(it.Rect, false)
		return
	}
	ta := d.TileArea
	sw, sh := it.Rect.W+d.Gap[0], it.Rect.H+d.Gap[1]
	if !(sw > 0 && sh > 0) || !(ta.W > 0 && ta.H > 0) {
		return
	}
	i0 := math.Floor((ta.X - it.Rect.X - it.Rect.W) / sw)
	i1 := math.Ceil((ta.X + ta.W - it.Rect.X) / sw)
	j0 := math.Floor((ta.Y - it.Rect.Y - it.Rect.H) / sh)
	j1 := math.Ceil((ta.Y + ta.H - it.Rect.Y) / sh)
	if (i1-i0)*(j1-j0) > maxTiles {
		e.w.diag(onerender.DiagLimitExceeded, "an image repeats too often; it is drawn once")
		place(it.Rect, true)
		return
	}
	e.q()
	e.c.rectOp(ta)
	e.c.op("W")
	e.c.op("n")
	for j := j0; j <= j1; j++ {
		for ii := i0; ii <= i1; ii++ {
			r := onerender.Rect{X: it.Rect.X + float64(ii*sw), Y: it.Rect.Y + float64(j*sh), W: it.Rect.W, H: it.Rect.H}
			if r.X+r.W <= ta.X || r.Y+r.H <= ta.Y || r.X >= ta.X+ta.W || r.Y >= ta.Y+ta.H {
				continue
			}
			place(r, false)
		}
	}
	e.bigQ()
}
