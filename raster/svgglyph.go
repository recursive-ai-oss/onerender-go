package raster

import (
	"bytes"
	"fmt"
	"strings"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/oneimage"
	"recursiveai.org/go/oneimage/svg"
)

// maxSVGGlyphDoc bounds a glyph document, and what a gzip stream may unpack
// to.
const maxSVGGlyphDoc = 32 << 20

// svgGlyph draws glyph g from its SVG document into pm, which holds the
// glyph's box at s pixels per font unit with the pen at (px, py) in pixels.
// The document is in font units with y down and its origin at the pen (the
// OpenType SVG table), and one document may hold many glyphs, each in an
// element with the id glyphN: the others are cut out before drawing. It
// reports whether anything was drawn.
func (r *renderer) svgGlyph(pm *oneimage.Pixmap, f *onefont.Face, g uint16, s, px, py float64, _ onefont.Rect) bool {
	doc, ok := f.SVGDocument(onefont.GlyphID(g))
	if !ok {
		return false
	}
	data := doc.Data
	if doc.Compressed {
		var ok bool
		if data, ok = gunzip(data, maxSVGGlyphDoc); !ok {
			return false
		}
	}
	w, h := pm.Rect.Dx(), pm.Rect.Dy()
	// The picture's pixels in font units.
	view := fmt.Sprintf(`viewBox="%s %s %s %s" width="%d" height="%d" preserveAspectRatio="none"`,
		num(-px/s), num(-py/s), num(float64(w)/s), num(float64(h)/s), w, h)
	one, ok := isolateGlyph(data, int(g), view)
	if !ok {
		return false
	}
	parsed, err := svg.Parse(one)
	if err != nil {
		return false
	}
	out, err := parsed.Render(w, h)
	if err != nil || out == nil || out.Format != oneimage.NRGBA8 || out.Rect.Dx() != w || out.Rect.Dy() != h {
		return false
	}
	for y := 0; y < h; y++ {
		copy(pm.Pix8[y*pm.Stride:y*pm.Stride+w*4], out.Pix8[y*out.Stride:y*out.Stride+w*4])
	}
	return true
}

// isolateGlyph returns the document with every top-level element whose id is
// glyph<N> for another N cut out, and the root's size and view box replaced
// by view. It reports false when the document has no element for glyph n at
// its top level or is not well formed enough to tell.
func isolateGlyph(doc []byte, n int, view string) ([]byte, bool) {
	want := fmt.Sprintf("glyph%d", n)
	i := 0
	rootStart, rootEnd := -1, -1
	depth := 0
	var cut []span
	found := false
	childStart := -1
	var childID string
	for i < len(doc) {
		a, b, kind := nextMarkup(doc, i)
		if kind == markEOF {
			break
		}
		i = b
		switch kind {
		case markOpen, markEmpty:
			if depth == 0 && rootStart < 0 {
				if !bytes.HasPrefix(doc[a:], []byte("<svg")) {
					return nil, false
				}
				rootStart, rootEnd = a, b
				if kind == markEmpty {
					return nil, false
				}
				depth = 1
				continue
			}
			if depth == 1 {
				childStart, childID = a, attrValue(doc[a:b], "id")
				if kind == markEmpty {
					found, cut = classify(childID, want, found, cut, a, b)
					childStart = -1
				}
			}
			if kind == markOpen {
				depth++
			}
		case markClose:
			depth--
			if depth == 1 && childStart >= 0 {
				found, cut = classify(childID, want, found, cut, childStart, b)
				childStart = -1
			}
			if depth == 0 {
				var out bytes.Buffer
				out.WriteString(rewriteRootTag(doc[rootStart:rootEnd], view))
				at := rootEnd
				for _, c := range cut {
					out.Write(doc[at:c.a])
					at = c.b
				}
				out.Write(doc[at:a])
				out.WriteString("</svg>")
				return out.Bytes(), found
			}
		}
		if depth < 0 || depth > 512 {
			return nil, false
		}
	}
	return nil, false
}

type span struct{ a, b int }

// classify records an element for cutting when its id names another glyph.
func classify(id, want string, found bool, cut []span, a, b int) (bool, []span) {
	switch {
	case id == want:
		return true, cut
	case strings.HasPrefix(id, "glyph") && len(id) > 5 && allDigits(id[5:]):
		cut = append(cut, span{a, b})
	}
	return found, cut
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

type markupKind uint8

const (
	markEOF markupKind = iota
	markOpen
	markEmpty
	markClose
	markOther // text, comment, declaration, processing instruction, CDATA
)

// nextMarkup finds the next piece of markup from i: a start tag, an empty
// tag, an end tag, or something else that opens or closes no element. Text
// between tags is skipped.
func nextMarkup(d []byte, i int) (a, b int, kind markupKind) {
	for i < len(d) && d[i] != '<' {
		i++
	}
	if i >= len(d) {
		return 0, 0, markEOF
	}
	a = i
	switch {
	case bytes.HasPrefix(d[i:], []byte("<!--")):
		if e := bytes.Index(d[i+4:], []byte("-->")); e >= 0 {
			return a, i + 4 + e + 3, markOther
		}
		return a, len(d), markOther
	case bytes.HasPrefix(d[i:], []byte("<![CDATA[")):
		if e := bytes.Index(d[i+9:], []byte("]]>")); e >= 0 {
			return a, i + 9 + e + 3, markOther
		}
		return a, len(d), markOther
	}
	var q byte
	for j := i + 1; j < len(d); j++ {
		c := d[j]
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '>':
			switch {
			case d[i+1] == '/':
				return a, j + 1, markClose
			case d[i+1] == '?' || d[i+1] == '!':
				return a, j + 1, markOther
			case d[j-1] == '/':
				return a, j + 1, markEmpty
			}
			return a, j + 1, markOpen
		}
	}
	return a, len(d), markOther
}

// attrValue reads an attribute of a start tag; "" when it has none.
func attrValue(tag []byte, name string) string {
	s := string(tag)
	for at := 0; at < len(s); {
		k := strings.Index(s[at:], name)
		if k < 0 {
			return ""
		}
		k += at
		at = k + len(name)
		if k == 0 || !(s[k-1] == ' ' || s[k-1] == '\t' || s[k-1] == '\n' || s[k-1] == '\r') {
			continue
		}
		j := at
		for j < len(s) && (s[j] == ' ' || s[j] == '=') {
			j++
		}
		if j < len(s) && (s[j] == '"' || s[j] == '\'') && strings.IndexByte(s[at:j], '=') >= 0 {
			if e := strings.IndexByte(s[j+1:], s[j]); e >= 0 {
				return s[j+1 : j+1+e]
			}
		}
	}
	return ""
}

// rewriteRootTag keeps the attributes of the root start tag (namespaces
// above all) except those that fix its size and view, which view replaces.
func rewriteRootTag(tag []byte, view string) string {
	s := string(tag[:len(tag)-1])
	var b strings.Builder
	b.WriteString("<svg")
	i := 4
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
			i++
		}
		j := i
		for j < len(s) && s[j] != '=' && s[j] != ' ' && s[j] != '/' {
			j++
		}
		name := s[i:j]
		for j < len(s) && s[j] == ' ' {
			j++
		}
		if j >= len(s) || s[j] != '=' {
			i = j + 1
			continue
		}
		j++
		for j < len(s) && s[j] == ' ' {
			j++
		}
		if j >= len(s) || s[j] != '"' && s[j] != '\'' {
			break
		}
		e := strings.IndexByte(s[j+1:], s[j])
		if e < 0 {
			break
		}
		end := j + 1 + e + 1
		switch name {
		case "width", "height", "viewBox", "x", "y", "preserveAspectRatio", "":
		default:
			b.WriteByte(' ')
			b.WriteString(s[i:end])
		}
		i = end
	}
	if !strings.Contains(b.String(), "xmlns=") {
		b.WriteString(` xmlns="http://www.w3.org/2000/svg"`)
	}
	b.WriteByte(' ')
	b.WriteString(view)
	b.WriteByte('>')
	return b.String()
}

// ---- gzip ----

// gunzip unpacks a gzip stream to at most limit bytes (RFC 1952 with a
// DEFLATE body, RFC 1951). The library takes no compress packages, and a
// glyph document is the only thing here that needs it.
func gunzip(src []byte, limit int) ([]byte, bool) {
	if len(src) < 18 || src[0] != 0x1f || src[1] != 0x8b || src[2] != 8 {
		return nil, false
	}
	flg := src[3]
	p := 10
	if flg&4 != 0 {
		if p+2 > len(src) {
			return nil, false
		}
		p += 2 + (int(src[p]) | int(src[p+1])<<8)
	}
	for _, bit := range []byte{8, 16} {
		if flg&bit != 0 {
			for p < len(src) && src[p] != 0 {
				p++
			}
			p++
		}
	}
	if flg&2 != 0 {
		p += 2
	}
	if p >= len(src) {
		return nil, false
	}
	return inflateStream(src[p:], limit)
}

type bitReader struct {
	d    []byte
	pos  int
	bits uint32
	n    uint
	bad  bool
}

func (b *bitReader) need(n uint) uint32 {
	for b.n < n {
		if b.pos >= len(b.d) {
			b.bad = true
			return 0
		}
		b.bits |= uint32(b.d[b.pos]) << b.n
		b.pos++
		b.n += 8
	}
	v := b.bits & (1<<n - 1)
	b.bits >>= n
	b.n -= n
	return v
}

// huffman is a canonical code: how many codes have each length and the
// symbols in code order.
type huffman struct {
	count  [16]uint16
	symbol []uint16
}

func newHuffman(lengths []uint8) *huffman {
	h := &huffman{symbol: make([]uint16, len(lengths))}
	for _, l := range lengths {
		h.count[l]++
	}
	var offs [16]uint16
	for l := 1; l < 15; l++ {
		offs[l+1] = offs[l] + h.count[l]
	}
	for s, l := range lengths {
		if l != 0 {
			h.symbol[offs[l]] = uint16(s)
			offs[l]++
		}
	}
	return h
}

func (b *bitReader) decode(h *huffman) int {
	code, first, index := 0, 0, 0
	for l := 1; l < 16; l++ {
		code |= int(b.need(1))
		if b.bad {
			return -1
		}
		c := int(h.count[l])
		if code-c < first {
			return int(h.symbol[index+(code-first)])
		}
		index += c
		first += c
		first <<= 1
		code <<= 1
	}
	return -1
}

var (
	lenBase  = [29]uint16{3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 15, 17, 19, 23, 27, 31, 35, 43, 51, 59, 67, 83, 99, 115, 131, 163, 195, 227, 258}
	lenExtra = [29]uint8{0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 0}
	disBase  = [30]uint16{1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97, 129, 193, 257, 385, 513, 769, 1025, 1537, 2049, 3073, 4097, 6145, 8193, 12289, 16385, 24577}
	disExtra = [30]uint8{0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13}
)

// inflateStream unpacks a raw DEFLATE stream, giving up past limit bytes.
func inflateStream(src []byte, limit int) ([]byte, bool) {
	br := &bitReader{d: src}
	var out []byte
	var fixedL, fixedD *huffman
	for {
		final := br.need(1)
		typ := br.need(2)
		if br.bad {
			return nil, false
		}
		switch typ {
		case 0:
			br.bits, br.n = 0, 0
			if br.pos+4 > len(src) {
				return nil, false
			}
			n := int(src[br.pos]) | int(src[br.pos+1])<<8
			if n != int(^(uint16(src[br.pos+2])|uint16(src[br.pos+3])<<8)) || br.pos+4+n > len(src) || len(out)+n > limit {
				return nil, false
			}
			out = append(out, src[br.pos+4:br.pos+4+n]...)
			br.pos += 4 + n
		case 1, 2:
			var lit, dist *huffman
			if typ == 1 {
				if fixedL == nil {
					var l [288]uint8
					for i := range l {
						switch {
						case i < 144:
							l[i] = 8
						case i < 256:
							l[i] = 9
						case i < 280:
							l[i] = 7
						default:
							l[i] = 8
						}
					}
					var d [30]uint8
					for i := range d {
						d[i] = 5
					}
					fixedL, fixedD = newHuffman(l[:]), newHuffman(d[:])
				}
				lit, dist = fixedL, fixedD
			} else {
				nlen, ndist, ncode := int(br.need(5))+257, int(br.need(5))+1, int(br.need(4))+4
				if br.bad || nlen > 286 || ndist > 30 {
					return nil, false
				}
				order := [19]int{16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15}
				var cl [19]uint8
				for i := 0; i < ncode; i++ {
					cl[order[i]] = uint8(br.need(3))
				}
				ch := newHuffman(cl[:])
				lens := make([]uint8, nlen+ndist)
				for i := 0; i < len(lens); {
					s := br.decode(ch)
					if s < 0 {
						return nil, false
					}
					if s < 16 {
						lens[i] = uint8(s)
						i++
						continue
					}
					var rep int
					var v uint8
					switch s {
					case 16:
						if i == 0 {
							return nil, false
						}
						v, rep = lens[i-1], 3+int(br.need(2))
					case 17:
						rep = 3 + int(br.need(3))
					default:
						rep = 11 + int(br.need(7))
					}
					if br.bad || i+rep > len(lens) {
						return nil, false
					}
					for ; rep > 0; rep-- {
						lens[i] = v
						i++
					}
				}
				lit, dist = newHuffman(lens[:nlen]), newHuffman(lens[nlen:])
			}
			for {
				s := br.decode(lit)
				if s < 0 {
					return nil, false
				}
				if s < 256 {
					if len(out) >= limit {
						return nil, false
					}
					out = append(out, byte(s))
					continue
				}
				if s == 256 {
					break
				}
				s -= 257
				if s >= 29 {
					return nil, false
				}
				n := int(lenBase[s]) + int(br.need(uint(lenExtra[s])))
				ds := br.decode(dist)
				if ds < 0 || ds >= 30 {
					return nil, false
				}
				d := int(disBase[ds]) + int(br.need(uint(disExtra[ds])))
				if br.bad || d > len(out) || len(out)+n > limit {
					return nil, false
				}
				for ; n > 0; n-- {
					out = append(out, out[len(out)-d])
				}
			}
		default:
			return nil, false
		}
		if final == 1 {
			return out, true
		}
	}
}
