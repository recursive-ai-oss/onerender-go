package raster

import (
	"bytes"
	"encoding/base64"
	"image"
	"math"
	"strconv"

	"recursiveai.org/go/oneimage"
	"recursiveai.org/go/oneimage/svg"
	"recursiveai.org/go/onerender"
)

// applySVGFilter runs an SVG filter element over a layer (Filter Effects 1
// section 4). The layer's pixels become an image inside a group that carries
// the filter, so the SVG renderer resolves regions, units and primitives; the
// group's reference box is the element's border box. Only scale and
// translation reach this far: under a rotation or skew the layer is left as it
// is.
func (r *renderer) applySVGFilter(ly *layer, op onerender.FilterOp) {
	m := r.st.m
	if m[1] != 0 || m[2] != 0 || !(m[0] > 0) || !(m[3] > 0) || ly.w < 1 || ly.h < 1 || ly.w > 8192 || ly.h > 8192 || ly.w*ly.h > r.maxLive/4 {
		return
	}
	sx, sy := m[0]*r.dpr, m[3]*r.dpr
	if op.Doc != "" {
		r.applyFilterDocument(ly, op, sx, sy)
		return
	}
	// Local coordinates of the layer's pixel edges.
	lx := func(d int) float64 { return (float64(d)/r.dpr - m[4]) / m[0] }
	ly0 := func(d int) float64 { return (float64(d)/r.dpr - m[5]) / m[3] }
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

	// The part of the layer that lies in the border box is the source.
	box := op.Box
	x0 := int(math.Round((box.X*m[0] + m[4]) * r.dpr))
	y0 := int(math.Round((box.Y*m[3] + m[5]) * r.dpr))
	x1 := int(math.Round(((box.X+box.W)*m[0] + m[4]) * r.dpr))
	y1 := int(math.Round(((box.Y+box.H)*m[3] + m[5]) * r.dpr))
	boxRect := image.Rect(x0, y0, x1, y1)
	crop := boxRect.Intersect(ly.rect())
	// Content that reaches outside the border box, such as a transformed
	// child, belongs to the element's reference box too, so the source is the
	// box and what spills out of it.
	//
	// A box edge that falls between device pixels leaves an anti-aliased
	// fringe one pixel beyond it, which is not content; an edge on a pixel
	// boundary leaves none, so a glyph's descender one pixel past the box
	// still counts.
	fringe := func(v float64) int {
		if math.Abs(v-math.Round(v)) < 1e-6 {
			return 0
		}
		return 1
	}
	fx0, fy0 := (box.X*m[0]+m[4])*r.dpr, (box.Y*m[3]+m[5])*r.dpr
	fx1, fy1 := ((box.X+box.W)*m[0]+m[4])*r.dpr, ((box.Y+box.H)*m[3]+m[5])*r.dpr
	slack := image.Rect(boxRect.Min.X-fringe(fx0), boxRect.Min.Y-fringe(fy0), boxRect.Max.X+fringe(fx1), boxRect.Max.Y+fringe(fy1))
	if ink := inkBounds(ly); !ink.Empty() && !ink.In(slack) {
		crop = ink.Union(crop)
	}

	var b bytes.Buffer
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + strconv.Itoa(ly.w) + `" height="` + strconv.Itoa(ly.h) + `" viewBox="` +
		num(lx(ly.x0)) + ` ` + num(ly0(ly.y0)) + ` ` + num(float64(ly.w)/sx) + ` ` + num(float64(ly.h)/sy) + `"><defs>`)
	b.WriteString(op.Defs)
	b.WriteString(`</defs><g transform="translate(` + num(box.X) + ` ` + num(box.Y) + `)" filter="url(#`)
	b.WriteString(op.Ref)
	b.WriteString(`)"><rect width="` + num(box.W) + `" height="` + num(box.H) + `" fill="none"/>`)
	if !crop.Empty() {
		img := image.NewNRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		for y := 0; y < crop.Dy(); y++ {
			src := ly.pm.Pix8[(crop.Min.Y-ly.y0+y)*ly.pm.Stride+(crop.Min.X-ly.x0)*4:]
			copy(img.Pix[y*img.Stride:y*img.Stride+crop.Dx()*4], src)
		}
		var png bytes.Buffer
		if oneimage.EncodePNG(&png, img, nil) != nil {
			return
		}
		b.WriteString(`<image x="` + num(lx(crop.Min.X)-box.X) + `" y="` + num(ly0(crop.Min.Y)-box.Y) +
			`" width="` + num(float64(crop.Dx())/sx) + `" height="` + num(float64(crop.Dy())/sy) +
			`" preserveAspectRatio="none" href="data:image/png;base64,`)
		b.WriteString(base64.StdEncoding.EncodeToString(png.Bytes()))
		b.WriteString(`"/>`)
	}
	b.WriteString(`</g></svg>`)

	doc, err := svg.Parse(b.Bytes())
	var pm *oneimage.Pixmap
	if err == nil {
		pm, err = doc.Render(ly.w, ly.h)
	}
	if err != nil || pm == nil || pm.Format != oneimage.NRGBA8 || pm.Rect.Dx() != ly.w || pm.Rect.Dy() != ly.h {
		if err != nil && r.opt != nil && r.opt.Diagnose != nil {
			r.opt.Diagnose(onerender.Diagnostic{Kind: onerender.DiagUnsupported, Message: "SVG filter not applied: " + err.Error()})
		}
		return
	}
	for y := 0; y < ly.h; y++ {
		copy(ly.pm.Pix8[y*ly.pm.Stride:y*ly.pm.Stride+ly.w*4], pm.Pix8[y*pm.Stride:y*pm.Stride+ly.w*4])
	}
}

// applyFilterDocument runs the filter element of an SVG document of its own,
// the one filter: url(file.svg#id) names, over the layer through the SVG
// renderer's filter API. The layer is the filter's source picture, and the
// element's border box is the box that objectBoundingBox units refer to.
// A document the renderer cannot parse, one with no such filter and a scale
// that differs between the axes leave the layer as it is.
func (r *renderer) applyFilterDocument(ly *layer, op onerender.FilterOp, sx, sy float64) {
	if math.Abs(sx-sy) > 1e-9*sx {
		return
	}
	diag := func(err error) {
		if r.opt != nil && r.opt.Diagnose != nil {
			r.opt.Diagnose(onerender.Diagnostic{Kind: onerender.DiagUnsupported, Message: "SVG filter not applied: " + err.Error()})
		}
	}
	doc, err := svg.Parse(stripPlainDoctype([]byte(op.Doc)))
	if err != nil {
		diag(err)
		return
	}
	m := r.st.m
	src := &image.NRGBA{Pix: ly.pm.Pix8, Stride: ly.pm.Stride, Rect: image.Rect(0, 0, ly.w, ly.h)}
	// The user space of the filter has its origin at the border box's top
	// left corner (Filter Effects 1 section 6), which lies at (ox, oy) in
	// the picture, in user units of the filter.
	ox := ((op.Box.X*m[0]+m[4])*r.dpr - float64(ly.x0)) / sx
	oy := ((op.Box.Y*m[3]+m[5])*r.dpr - float64(ly.y0)) / sx
	pm, err := doc.ApplyFilter(op.Ref, src, svg.WithFilterScale(sx), svg.WithFilterOrigin(ox, oy), svg.WithFilterBox(0, 0, op.Box.W, op.Box.H))
	if err != nil || pm == nil || pm.Format != oneimage.NRGBA8 || pm.Rect.Dx() != ly.w || pm.Rect.Dy() != ly.h {
		if err != nil {
			diag(err)
		}
		return
	}
	for y := 0; y < ly.h; y++ {
		copy(ly.pm.Pix8[y*ly.pm.Stride:y*ly.pm.Stride+ly.w*4], pm.Pix8[y*pm.Stride:y*pm.Stride+ly.w*4])
	}
}

// inkBounds is the device rectangle of the layer's pixels that are not
// transparent.
func inkBounds(ly *layer) image.Rectangle {
	minX, minY, maxX, maxY := ly.w, ly.h, -1, -1
	for y := 0; y < ly.h; y++ {
		row := ly.pm.Pix8[y*ly.pm.Stride:]
		for x := 0; x < ly.w; x++ {
			if row[4*x+3] != 0 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				maxY = y
			}
		}
	}
	if maxX < 0 {
		return image.Rectangle{}
	}
	return image.Rect(ly.x0+minX, ly.y0+minY, ly.x0+maxX+1, ly.y0+maxY+1)
}
