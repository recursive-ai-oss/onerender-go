package onerender

import (
	"encoding/base64"
	"math"
	"strconv"

	"recursiveai.org/go/oneimage"
)

// loadReplaced reads the natural size of a replaced element (CSS Images 3
// section 5; HTML Standard section 4.8.4 img).
func (c *layoutCtx) replacedInfo(b *Box) *replacedInfo {
	info := c.replacedInfoRaw(b)
	if b.Style.Contain&ContainSize == 0 {
		return info
	}
	// Size containment on a replaced element suppresses its natural size and
	// aspect ratio: the natural size is zero, or what contain-intrinsic-size
	// gives (CSS Containment 2 section 3.1).
	w, h := b.Style.ContainIntrinsicW, b.Style.ContainIntrinsicH
	if c.frame.Vertical() {
		w, h = h, w
	}
	if b.replacedC == nil || b.replacedCSrc != info || b.replacedC.w != w || b.replacedC.h != h {
		// The width and height attributes of an image still give it an
		// aspect ratio (HTML Standard section 15.4.3).
		ratio := 0.0
		if b.Node != NoNode && c.p.tree.nodes[b.Node].tag == "img" {
			aw, okw := c.p.tree.Attr(b.Node, "width")
			ah, okh := c.p.tree.Attr(b.Node, "height")
			if okw && okh {
				fw, errw := strconv.ParseFloat(trimSpace(aw), 64)
				fh, errh := strconv.ParseFloat(trimSpace(ah), 64)
				if errw == nil && errh == nil && fw > 0 && fh > 0 && !math.IsInf(fw/fh, 0) {
					ratio = fw / fh
					if c.frame.Vertical() {
						ratio = 1 / ratio
					}
				}
			}
		}
		b.replacedC = &replacedInfo{w: w, h: h, hasW: true, hasH: true, ratio: ratio}
		b.replacedCSrc = info
	}
	return b.replacedC
}

func (c *layoutCtx) replacedInfoRaw(b *Box) *replacedInfo {
	if b.replaced == nil {
		b.replaced = c.p.replacedInfoOf(b.Node)
	}
	if !c.frame.Vertical() {
		return b.replaced
	}
	// A picture is not turned by a vertical writing mode, so in the logical
	// frame its natural width is its natural height.
	if b.replacedV == nil || b.replacedVSrc != b.replaced {
		src := b.replaced
		v := *src
		v.w, v.h = src.h, src.w
		v.hasW, v.hasH = src.hasH, src.hasW
		if src.ratio > 0 {
			v.ratio = 1 / src.ratio
		}
		b.replacedV, b.replacedVSrc = &v, src
	}
	return b.replacedV
}

// resource returns the bytes a url names: data: URLs are decoded in place,
// anything else asks the host.
func (p *Page) resource(u string) (data []byte, mime string, ok bool) {
	if d, found := p.store[u]; found {
		return d, "image/png", true
	}
	if !(len(u) > 5 && u[:5] == "data:") {
		u = p.resolveURL(u)
		if d, found := p.store[u]; found {
			return d, "image/png", true
		}
	}
	if len(u) > 5 && u[:5] == "data:" {
		rest := u[5:]
		comma := -1
		for i := 0; i < len(rest); i++ {
			if rest[i] == ',' {
				comma = i
				break
			}
		}
		if comma < 0 {
			return nil, "", false
		}
		meta, body := rest[:comma], rest[comma+1:]
		isB64 := false
		if len(meta) >= 7 && meta[len(meta)-7:] == ";base64" {
			isB64 = true
			meta = meta[:len(meta)-7]
		}
		mime = meta
		for i := 0; i < len(mime); i++ {
			if mime[i] == ';' {
				mime = mime[:i]
				break
			}
		}
		if isB64 {
			raw := percentDecode(body)
			d, err := base64.StdEncoding.DecodeString(raw)
			if err != nil {
				d, err = base64.RawStdEncoding.DecodeString(raw)
				if err != nil {
					return nil, "", false
				}
			}
			return d, mime, true
		}
		return []byte(percentDecode(body)), mime, true
	}
	if d, ok := p.fetch(u); ok {
		return d, "", true
	}
	return nil, "", false
}

// imageNatural returns the natural dimensions of an image file in CSS px.
func imageNatural(data []byte, mime string, stored bool) (naturalDims, bool) {
	if len(data) > 0 && (mime == "image/svg+xml" || svgLike(data)) {
		return svgNatural(data), true
	}
	info, err := oneimage.IdentifyBytes(data)
	if err != nil || info.Width <= 0 || info.Height <= 0 {
		return naturalDims{}, false
	}
	w, h := float64(info.Width), float64(info.Height)
	// The natural size is the upright one unless image-orientation: none
	// asks for the stored pixels (CSS Images 3 section 5.2): the Exif
	// orientations 5 to 8 turn the image a quarter.
	if o := info.Metadata.EffectiveOrientation(); !stored && o >= 5 && o <= 8 {
		w, h = h, w
	}
	return rasterNatural(w, h), true
}

func svgLike(d []byte) bool {
	for i := 0; i+4 <= len(d) && i < 512; i++ {
		if d[i] == '<' && (d[i+1] == 's' || d[i+1] == '?' || d[i+1] == '!') {
			if d[i+1] == 's' && d[i+2] == 'v' && d[i+3] == 'g' {
				return true
			}
			if d[i+1] == '?' || d[i+1] == '!' {
				continue
			}
		}
	}
	return false
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func (c *layoutCtx) replacedIntrinsicWidth(b *Box) float64 {
	info := c.replacedInfo(b)
	st := b.Style
	w, h := c.p.replacedSpecified(b, c.frame.Vertical())
	if w.Kind == LengthPx {
		return contentFromSpecified(w.Px, st, edgeSetNoPercent(st).bpH())
	}
	if info.hasW {
		return info.w
	}
	ratio := info.ratio
	if st.AspectRatio > 0 && (ratio == 0 || !st.AspectAuto) {
		ratio = st.AspectRatio
	}
	switch {
	case h.Kind == LengthPx && ratio > 0:
		return contentFromSpecified(h.Px, st, edgeSetNoPercent(st).bpV()) * ratio
	case info.hasH && ratio > 0:
		return info.h * ratio
	case ratio > 0:
		// A ratio and no natural width contributes nothing, unless a
		// percentage width stands in for it: then the default object width
		// does (CSS Sizing 3 section 5.2.2).
		if w.HasPercent() {
			return 300
		}
		return 0
	case !info.broken:
		// No natural width and no ratio: the default object size (CSS 2.2
		// section 10.3.2).
		return 300
	}
	return 0
}

// hidesSVGOverflow reports whether the box is an inline svg element that has
// the default hidden overflow: no author rule left an axis visible.
func (c *layoutCtx) hidesSVGOverflow(b *Box) bool {
	return b.Node != NoNode && c.p.tree.nodes[b.Node].tag == "svg" && !b.Style.SVGOverflowShown
}

func (c *layoutCtx) replacedWidth(b *Box, e *edgeSet, in *flowIn) float64 {
	w, _ := c.replacedSize(b, e, in.cbW, in.cbH, in.cbHDef)
	return w
}

// replacedSize returns the used content size of a replaced box (CSS 2.2
// sections 10.3.2, 10.6.2 and the min/max table of section 10.4).
func (c *layoutCtx) replacedSize(b *Box, e *edgeSet, cbW, cbH float64, cbHDef bool) (w, h float64) {
	st := b.Style
	info := c.replacedInfo(b)
	if b.Node != NoNode && c.p.tree.nodes[b.Node].emptyImg {
		return 0, 0
	}
	bpH, bpV := e.bpH(), e.bpV()
	var sw, sh float64
	hasW, hasH := false, false
	swl, shl := c.p.replacedSpecified(b, c.frame.Vertical())
	if v, ok := c.specifiedSizeW(swl, cbW, cbW >= 0); ok {
		sw, hasW = contentFromSpecified(v, st, bpH), true
	}
	if v, ok := c.specifiedSize(shl, cbH, cbHDef); ok {
		sh, hasH = contentFromSpecified(v, st, bpV), true
	}
	ratio := info.ratio
	if st.AspectRatio > 0 && (ratio == 0 || !st.AspectAuto) {
		ratio = st.AspectRatio
	}
	nw, nh := info.w, info.h
	switch {
	case hasW && hasH:
		w, h = sw, sh
	case hasW:
		w = sw
		if ratio > 0 {
			h = w / ratio
		} else if info.hasH {
			h = nh
		} else if info.broken {
			h = 0 // a broken image has no natural size
		} else {
			h = 150
		}
	case hasH:
		h = sh
		if ratio > 0 {
			w = h * ratio
		} else if info.hasW {
			w = nw
		} else if info.broken {
			w = 0
		} else {
			w = 300
		}
	default:
		switch {
		case info.hasW && info.hasH && ratio > 0 && info.ratio > 0 && ratio != info.ratio:
			// A declared ratio replaces the natural one; the natural width
			// stays (CSS Sizing 4 section 5.1).
			w, h = nw, nw/ratio
		case info.hasW && info.hasH:
			w, h = nw, nh
		case info.hasW && ratio > 0:
			w, h = nw, nw/ratio
		case info.hasH && ratio > 0:
			w, h = nh*ratio, nh
		case info.hasW:
			w, h = nw, 150
		case info.hasH:
			w, h = 300, nh
		case info.pctW > 0 && ratio == 0 && !info.broken && cbW >= 0:
			// An embedded document asking for a percentage of the containing
			// block's width, with no ratio to derive a height from, gets that
			// width and the default object height (CSS 2.2 section 10.3.2).
			w, h = math.Max((cbW-e.ml-e.mr)*info.pctW/100, 0), 150
		default:
			w, h = 0, 0
			if ratio > 0 && !info.broken {
				// No natural size but a ratio: as wide as the containing block
				// leaves room for, margins included (CSS 2.2 section 10.3.3).
				w = math.Max(cbW-bpH-e.ml-e.mr, 0)
				h = w / ratio
			} else if !info.broken {
				w, h = 300, 150
			}
		}
	}
	// min and max with the aspect ratio preserved (CSS 2.2 section 10.4).
	minW, maxW := 0.0, math.Inf(1)
	minH, maxH := 0.0, math.Inf(1)
	if v, ok := c.specifiedSizeW(st.MinWidth, cbW, true); ok {
		minW = contentFromSpecified(v, st, bpH)
	}
	if v, ok := c.specifiedSizeW(st.MaxWidth, cbW, true); ok {
		maxW = contentFromSpecified(v, st, bpH)
	}
	// A content keyword on a replaced element's height is its natural
	// height (CSS Sizing 3 section 5.1: the intrinsic size of a replaced
	// element is its natural size).
	natH := func(l Length) (float64, bool) {
		switch l.Kind {
		case LengthMinContent, LengthMaxContent, LengthFitContent:
			if info.hasH {
				return info.h, true
			}
			if ratio > 0 && w > 0 {
				return w / ratio, true
			}
		}
		return 0, false
	}
	if v, ok := c.specifiedSize(st.MinHeight, cbH, cbHDef); ok {
		minH = contentFromSpecified(v, st, bpV)
	} else if v, ok := natH(st.MinHeight); ok {
		minH = v
	}
	if v, ok := c.specifiedSize(st.MaxHeight, cbH, cbHDef); ok {
		maxH = contentFromSpecified(v, st, bpV)
	} else if v, ok := natH(st.MaxHeight); ok {
		maxH = v
	}
	if maxW < minW {
		maxW = minW
	}
	if maxH < minH {
		maxH = minH
	}
	if !(hasW && hasH) && ratio > 0 && (!hasW && !hasH || hasW != hasH) {
		w0, h0 := w, h
		switch {
		case w0 > maxW && h0 > maxH:
			if maxW/w0 <= maxH/h0 {
				w, h = maxW, math.Max(minH, maxW*h0/w0)
			} else {
				w, h = math.Max(minW, maxH*w0/h0), maxH
			}
		case w0 < minW && h0 < minH:
			if minW/w0 <= minH/h0 {
				w, h = math.Min(maxW, minH*w0/h0), minH
			} else {
				w, h = minW, math.Min(maxH, minW*h0/w0)
			}
		case w0 > maxW:
			w, h = maxW, math.Max(maxW*h0/w0, minH)
		case w0 < minW:
			w, h = minW, math.Min(minW*h0/w0, maxH)
		case h0 > maxH:
			w, h = math.Max(maxH*w0/h0, minW), maxH
		case h0 < minH:
			w, h = math.Min(minH*w0/h0, maxW), minH
		}
	} else {
		w, h = clampSize(w, minW, maxW), clampSize(h, minH, maxH)
	}
	if w < 0 || math.IsNaN(w) || math.IsInf(w, 0) {
		w = 0
	}
	if h < 0 || math.IsNaN(h) || math.IsInf(h, 0) {
		h = 0
	}
	return w, h
}

// percentDecode decodes %XX escapes; a malformed escape stays as written.
func percentDecode(s string) string {
	hasPct := false
	for i := 0; i < len(s); i++ {
		if s[i] == '%' {
			hasPct = true
			break
		}
	}
	if !hasPct {
		return s
	}
	hex := func(c byte) int {
		switch {
		case c >= '0' && c <= '9':
			return int(c - '0')
		case c >= 'a' && c <= 'f':
			return int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			return int(c-'A') + 10
		}
		return -1
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && hex(s[i+1]) >= 0 && hex(s[i+2]) >= 0 {
			out = append(out, byte(hex(s[i+1])<<4|hex(s[i+2])))
			i += 2
			continue
		}
		out = append(out, s[i])
	}
	return string(out)
}
