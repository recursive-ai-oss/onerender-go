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

// imageSize returns the natural size of an image file in CSS px.
func imageSize(data []byte, mime string, stored bool) (w, h float64, ok bool) {
	if len(data) > 0 && (mime == "image/svg+xml" || svgLike(data)) {
		if w, h, ok = svgSize(data); !ok {
			// With no width, height or viewBox the image takes the default
			// object size (CSS Images 3 section 5.1).
			return 300, 150, true
		}
		return w, h, true
	}
	info, err := oneimage.IdentifyBytes(data)
	if err != nil || info.Width <= 0 || info.Height <= 0 {
		return 0, 0, false
	}
	w, h = float64(info.Width), float64(info.Height)
	// The natural size is the upright one unless image-orientation: none
	// asks for the stored pixels (CSS Images 3 section 5.2): the Exif
	// orientations 5 to 8 turn the image a quarter.
	if o := info.Metadata.EffectiveOrientation(); !stored && o >= 5 && o <= 8 {
		w, h = h, w
	}
	return w, h, true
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

// svgSize reads width, height and viewBox of the root svg element.
func svgSize(d []byte) (w, h float64, ok bool) {
	w, h, _, ok = svgDims(d)
	return
}

// svgRatioOnly reports whether an svg document has no natural size, only the
// ratio of its viewBox: its width and height are percentages, which are not a
// natural size (CSS Images 3 section 5.1; SVG 2 section 8.2).
func svgRatioOnly(d []byte) (ratio float64, ok bool) {
	w, h, pct, _ := svgDims(d)
	if !pct || w <= 0 || h <= 0 {
		return 0, false
	}
	return w / h, true
}

// svgDims reads the root svg element's size. With no absolute width or
// height, w and h are the viewBox's and pct says a percentage was given.
func svgDims(d []byte) (w, h float64, pct, ok bool) {
	s := string(d)
	i := indexOf(s, "<svg")
	if i < 0 {
		return 0, 0, false, false
	}
	j := i
	for j < len(s) && s[j] != '>' {
		j++
	}
	tag := s[i:j]
	attr := func(name string) (string, bool) {
		k := 0
		for {
			p := indexOf(tag[k:], name)
			if p < 0 {
				return "", false
			}
			p += k
			k = p + len(name)
			if p > 0 && tag[p-1] != ' ' && tag[p-1] != '\n' && tag[p-1] != '\t' {
				continue
			}
			q := k
			for q < len(tag) && (tag[q] == ' ') {
				q++
			}
			if q >= len(tag) || tag[q] != '=' {
				continue
			}
			q++
			for q < len(tag) && tag[q] == ' ' {
				q++
			}
			if q >= len(tag) || (tag[q] != '"' && tag[q] != '\'') {
				continue
			}
			quote := tag[q]
			q++
			e := q
			for e < len(tag) && tag[e] != quote {
				e++
			}
			return tag[q:e], true
		}
	}
	num := func(v string) (float64, bool) {
		l, ok := ParseLength(v)
		if ok && l.Kind == LengthPx {
			return l.Px, true
		}
		f, err := strconv.ParseFloat(trimSpace(v), 64)
		return f, err == nil
	}
	var vw, vh float64
	if vb, ok := attr("viewBox"); ok {
		var nums [4]float64
		n := 0
		cur := ""
		for _, r := range vb + " " {
			if r == ' ' || r == ',' {
				if cur != "" && n < 4 {
					nums[n], _ = strconv.ParseFloat(cur, 64)
					n++
				}
				cur = ""
				continue
			}
			cur += string(r)
		}
		if n == 4 {
			vw, vh = nums[2], nums[3]
		}
	}
	if ws, ok := attr("width"); ok {
		if ws != "" && ws[len(ws)-1] == '%' {
			pct = true
		} else if v, ok := num(ws); ok {
			w = v
		}
	}
	if hs, ok := attr("height"); ok {
		if hs != "" && hs[len(hs)-1] == '%' {
			pct = true
		} else if v, ok := num(hs); ok {
			h = v
		}
	}
	if w != 0 || h != 0 {
		pct = false
	}
	if w == 0 && h == 0 {
		w, h = vw, vh
	} else if w == 0 && vw > 0 && vh > 0 {
		w = h * vw / vh
	} else if h == 0 && vw > 0 && vh > 0 {
		h = w * vh / vw
	}
	return w, h, pct, w > 0 || h > 0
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
	if st.Width.Kind == LengthPx {
		return contentFromSpecified(st.Width.Px, st, edgeSetNoPercent(st).bpH())
	}
	if info.hasW {
		return info.w
	}
	if st.Height.Kind == LengthPx && info.ratio > 0 {
		return contentFromSpecified(st.Height.Px, st, edgeSetNoPercent(st).bpV()) * info.ratio
	}
	return 0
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
		default:
			w, h = 0, 0
			if ratio > 0 && !info.broken {
				// No natural size but a ratio: as wide as the containing block
				// (CSS 2.2 section 10.3.2).
				w = math.Max(cbW-bpH, 0)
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
	if v, ok := c.specifiedSize(st.MinHeight, cbH, cbHDef); ok {
		minH = contentFromSpecified(v, st, bpV)
	}
	if v, ok := c.specifiedSize(st.MaxHeight, cbH, cbHDef); ok {
		maxH = contentFromSpecified(v, st, bpV)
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
