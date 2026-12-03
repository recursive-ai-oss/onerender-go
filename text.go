package onerender

import (
	"math"
	"sort"
	"unicode"
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

// textState holds the reusable text machinery of a layout: the shaper,
// segmenter and bidi resolver. Not safe for concurrent use.
type textState struct {
	shaper *onefont.Shaper
	seg    onefont.Segmenter
	bidi   onefont.Bidi
	breaks []onefont.LineBreak
	graphs []int
}

func newTextState() *textState { return &textState{shaper: onefont.NewShaper()} }

// piece is a run of shaped text: one font, one direction, one text item.
type piece struct {
	s, e   int // byte range in the paragraph string
	level  uint8
	face   *FontFace
	size   float64
	glyphs []uint16
	adv    []float64 // per glyph, visual order
	offX   []float64 // per glyph position offsets in px (nil when all zero)
	offY   []float64
	cl     []int32 // per glyph cluster, paragraph byte offsets
	cuts   []cut   // logical cumulative advances, ascending offsets
	width  float64
	rtl    bool
	// order is 1 when the glyphs' clusters never decrease, -1 when they never
	// increase and 0 otherwise; it lets a line find its glyphs by search.
	order int8
}

type cut struct {
	off int32
	x   float64
}

// xAt returns the cumulative advance at paragraph offset o, snapped to the
// cluster boundary at or before it.
func (p *piece) xAt(o int) float64 {
	i := sort.Search(len(p.cuts), func(i int) bool { return int(p.cuts[i].off) > o }) - 1
	if i < 0 {
		return 0
	}
	return p.cuts[i].x
}

// asciiLower folds ASCII upper case only, as CSS keyword matching does.
func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if b[j] >= 'A' && b[j] <= 'Z' {
					b[j] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

// applyTransform applies text-transform (CSS Text 3 section 2.1); every
// output byte range maps back to its source character by the caller only
// through the transformed string.
func applyTransform(s string, t TextTransform, prevLetter *bool) string {
	return applyTransformMap(s, t, prevLetter, nil)
}

// applyTransformMap is applyTransform that also appends, for every output
// byte, the byte offset in s of the character it came from.
func applyTransformMap(s string, t TextTransform, prevLetter *bool, m *[]int32) string {
	if t == TransformNone {
		if len(s) > 0 {
			r, _ := utf8.DecodeLastRuneInString(s)
			*prevLetter = isWordChar(r)
		}
		if m != nil {
			for i := 0; i < len(s); i++ {
				*m = append(*m, int32(i))
			}
		}
		return s
	}
	out := make([]byte, 0, len(s)+4)
	for si, r := range s {
		before := len(out)
		switch t {
		case TransformUppercase:
			if r == 'ß' {
				out = append(out, 'S', 'S')
			} else {
				out = utf8.AppendRune(out, unicode.ToUpper(r))
			}
			*prevLetter = isWordChar(r)
		case TransformLowercase:
			out = utf8.AppendRune(out, unicode.ToLower(r))
			*prevLetter = isWordChar(r)
		case TransformCapitalize:
			if !*prevLetter && unicode.IsLetter(r) {
				out = utf8.AppendRune(out, unicode.ToTitle(r))
			} else {
				out = utf8.AppendRune(out, r)
			}
			*prevLetter = isWordChar(r) || (*prevLetter && (r == '\'' || r == '’'))
		default:
			out = utf8.AppendRune(out, r)
			*prevLetter = isWordChar(r)
		}
		if m != nil {
			for k := before; k < len(out); k++ {
				*m = append(*m, int32(si))
			}
		}
	}
	return string(out)
}

func isWordChar(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) }

// collapseText applies white-space-collapse (CSS Text 3 section 4.1.1) to one
// text node's data and appends the result to dst. prevSpace says whether the
// text before ended in a collapsible space (or a line start).
func collapseText(dst []byte, s string, mode WhiteSpaceCollapse, prevSpace *bool) []byte {
	return collapseTextMap(dst, s, mode, prevSpace, nil)
}

// collapseTextMap is collapseText that also appends to m, for every output
// byte, the byte offset in s it came from (a collapsed run of spaces maps to
// its first character). m holds entries for what dst already held only when
// the caller kept the two in step.
func collapseTextMap(dst []byte, s string, mode WhiteSpaceCollapse, prevSpace *bool, m *[]int32) []byte {
	put := func(c byte, i int) {
		dst = append(dst, c)
		if m != nil {
			*m = append(*m, int32(i))
		}
	}
	unput := func() {
		dst = dst[:len(dst)-1]
		if m != nil {
			*m = (*m)[:len(*m)-1]
		}
	}
	switch mode {
	case CollapsePreserve, CollapseBreakSpaces:
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c == '\r' {
				if i+1 < len(s) && s[i+1] == '\n' {
					continue
				}
				c = '\n'
			}
			put(c, i)
		}
		if len(s) > 0 {
			// A preserved line break starts a line, where collapsible spaces
			// that follow are removed (CSS Text 3 section 4.1.2).
			last := s[len(s)-1]
			*prevSpace = last == '\n' || last == '\r'
		}
		return dst
	case CollapsePreserveBreaks:
		for i := 0; i < len(s); i++ {
			c := s[i]
			switch c {
			case '\r':
				if i+1 < len(s) && s[i+1] == '\n' {
					continue
				}
				fallthrough
			case '\n':
				for len(dst) > 0 && dst[len(dst)-1] == ' ' && !*prevSpace {
					unput()
				}
				put('\n', i)
				*prevSpace = true
			case ' ', '\t', '\f':
				if !*prevSpace {
					put(' ', i)
					*prevSpace = true
				}
			default:
				put(c, i)
				*prevSpace = false
			}
		}
		return dst
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case ' ', '\t', '\n', '\r', '\f':
			if !*prevSpace {
				put(' ', i)
				*prevSpace = true
			}
		default:
			put(c, i)
			*prevSpace = false
		}
	}
	return dst
}

// adjustBreaks changes UAX 14 opportunities where browsers differ (observed
// in browsers): a hyphen after a letter or digit breaks even before a digit,
// and a slash, bar or exclamation mark followed by a letter or digit does not.
func adjustBreaks(ps []byte, brk []uint8) {
	for o := 1; o < len(ps); o++ {
		if brk[o]&1 == 0 && brk[o]&2 == 0 && ps[o-1] == '-' && o >= 2 {
			p, _ := utf8.DecodeLastRune(ps[:o-1])
			n, _ := utf8.DecodeRune(ps[o:])
			if (unicode.IsLetter(p) || unicode.IsDigit(p)) && unicode.IsDigit(n) {
				brk[o] |= 1
			}
		}
		if brk[o]&1 != 0 && brk[o]&2 == 0 {
			switch ps[o-1] {
			case '/', '|', '!':
				n, _ := utf8.DecodeRune(ps[o:])
				if ps[o-1] == '/' && (unicode.IsLetter(n) || unicode.IsDigit(n) || n == '/') || ps[o-1] != '/' && (unicode.IsLetter(n) || unicode.IsDigit(n)) {
					brk[o] &^= 1
				}
			}
		}
	}
}

// shapeText shapes text[s:e] of the paragraph as pieces: split by bidi level
// and by font. The returned pieces are in logical order.
func (c *layoutCtx) shapePieces(ps []byte, s, e int, st *Style, levels []onefont.BidiLevel, runeAt func(int) int, out []*piece) []*piece {
	ts := c.ts
	chain := c.fonts.resolve(st)
	if len(chain.faces) == 0 {
		return out
	}
	size := st.FontSize
	if size <= 0 {
		size = 0.001
	}
	feats := fontFeatures(st)
	// split by bidi level
	for a := s; a < e; {
		lv := levels[runeAt(a)]
		b := a
		for b < e {
			_, n := utf8.DecodeRune(ps[b:e])
			if levels[runeAt(b)] != lv {
				break
			}
			b += n
		}
		rtl := lv&1 == 1
		dir := onefont.DirectionLTR
		if rtl {
			dir = onefont.DirectionRTL
		}
		sub := string(ps[a:b])
		opts := []onefont.ShapeOption{onefont.WithDirection(dir)}
		if len(feats) > 0 {
			opts = append(opts, onefont.WithFeatures(feats...))
		}
		for run, err := range chain.chain.ShapeRuns(ts.shaper, sub, opts...) {
			if err != nil || run.Run == nil {
				break
			}
			face := chain.faces[run.Font]
			k := face.scale(size)
			p := &piece{s: a + run.Start, e: a + run.End, level: uint8(lv), face: face, size: size, rtl: rtl}
			n := run.Run.Len()
			p.glyphs = make([]uint16, n)
			p.adv = make([]float64, n)
			p.cl = make([]int32, n)
			for i := 0; i < n; i++ {
				g := run.Run.At(i)
				p.glyphs[i] = uint16(g.Glyph)
				p.adv[i] = float64(g.AdvanceX) * k
				p.cl[i] = int32(a + g.Cluster)
				// Pair kerning and mark placement move a glyph without
				// changing the pen (GPOS), so they travel beside the advances.
				if g.OffsetX != 0 || g.OffsetY != 0 {
					if p.offX == nil {
						p.offX, p.offY = make([]float64, n), make([]float64, n)
					}
					p.offX[i] = float64(g.OffsetX) * k
					p.offY[i] = -float64(g.OffsetY) * k
				}
			}
			c.spacePiece(p, ps, st)
			buildCuts(p)
			out = append(out, p)
		}
		a = b
	}
	return out
}

// spacePiece adds letter-spacing and word-spacing (CSS Text 3 section 8).
func (c *layoutCtx) spacePiece(p *piece, ps []byte, st *Style) {
	if st.LetterSpacing == 0 && st.WordSpacing == 0 {
		return
	}
	seen := map[int32]bool{}
	for i := range p.adv {
		cl := p.cl[i]
		first := !seen[cl]
		seen[cl] = true
		if st.LetterSpacing != 0 && first {
			p.adv[i] += st.LetterSpacing
		}
		if st.WordSpacing != 0 && first && int(cl) < len(ps) && (ps[cl] == ' ' || ps[cl] == 0xC2 && int(cl)+1 < len(ps) && ps[cl+1] == 0xA0) {
			p.adv[i] += st.WordSpacing
		}
	}
}

// buildCuts computes the logical cumulative advance at every cluster start.
func buildCuts(p *piece) {
	type ca struct {
		off int32
		w   float64
	}
	n := len(p.glyphs)
	p.order = clusterOrder(p.cl[:min(n, len(p.cl))])
	cl := make([]ca, 0, n)
	// While the offsets only grow, a new offset is never one seen before. The
	// first one that goes back builds an index, so a long run of glyphs whose
	// clusters are out of order is still linear.
	var idx map[int32]int
	add := func(off int32, w float64) {
		if k := len(cl); k > 0 && cl[k-1].off == off {
			cl[k-1].w += w
			return
		} else if k == 0 || (idx == nil && off > cl[k-1].off) {
			cl = append(cl, ca{off, w})
			return
		}
		if idx == nil {
			idx = make(map[int32]int, len(cl)*2)
			for i, c := range cl {
				idx[c.off] = i
			}
		}
		if i, ok := idx[off]; ok {
			cl[i].w += w
			return
		}
		idx[off] = len(cl)
		cl = append(cl, ca{off, w})
	}
	if p.rtl {
		for i := n - 1; i >= 0; i-- {
			add(p.cl[i], p.adv[i])
		}
	} else {
		for i := 0; i < n; i++ {
			add(p.cl[i], p.adv[i])
		}
	}
	sort.SliceStable(cl, func(i, j int) bool { return cl[i].off < cl[j].off })
	x := 0.0
	p.cuts = make([]cut, 0, len(cl)+2)
	for _, c := range cl {
		p.cuts = append(p.cuts, cut{c.off, x})
		x += c.w
	}
	p.cuts = append(p.cuts, cut{int32(p.e), x})
	p.width = x
	if len(p.cuts) > 1 && p.cuts[0].off > int32(p.s) {
		p.cuts[0].off = int32(p.s)
	}
	if len(p.cuts) == 1 {
		p.cuts = []cut{{int32(p.s), 0}, {int32(p.e), x}}
	}
}

// metricsFor returns the line-relevant metrics of a style's primary font.
func (c *layoutCtx) metricsFor(st *Style) fontMetrics {
	chain := c.fonts.resolve(st)
	return chain.metrics(st.FontSize)
}

// lineHeightOf returns the used line-height of a style given its metrics.
func lineHeightOf(st *Style, m fontMetrics) float64 {
	if st.LineHeightNormal {
		return m.ascent + m.descent + m.lineGap
	}
	// Used line heights are cut to 1/64 px (observed in browsers). The
	// cascade serializes a unitless line-height to six digits, so a product
	// that is a whole number of 64ths in exact arithmetic may land a hair
	// below it; the small allowance puts it back.
	return math.Floor(st.LineHeight*64+0.02) / 64
}

// textFlags packs the state recorded before a text item (see textSourceMap).
func textFlags(prevLetter, prevSpace bool) uint8 {
	var f uint8
	if prevLetter {
		f |= 1
	}
	if prevSpace {
		f |= 2
	}
	return f
}

// textSourceMap maps each byte of the collapsed, transformed string of one
// text node to the UTF-16 offset in the node's data of the character it came
// from. flags is the state recorded when the paragraph was built.
func textSourceMap(data string, st *Style, flags uint8) []int32 {
	prevLetter, prevSpace := flags&1 != 0, flags&2 != 0
	var tm []int32
	tx := applyTransformMap(data, st.TextTransform, &prevLetter, &tm)
	var cm []int32
	collapseTextMap(nil, tx, st.Collapse, &prevSpace, &cm)
	// UTF-16 offset of every byte offset of data
	u16 := make([]int32, len(data)+1)
	n := int32(0)
	for i, r := range data {
		u16[i] = n
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	u16[len(data)] = n
	out := make([]int32, len(cm)+1)
	for i, c := range cm {
		out[i] = u16[tm[c]]
	}
	out[len(cm)] = n
	return out
}

// fontFeatures returns the shaping features of a style: its feature list with
// later settings of a tag replacing earlier ones, and common ligatures off
// while letter-spacing is not zero (CSS Text 3 section 8.2).
func fontFeatures(st *Style) []onefont.Feature {
	if len(st.FontFeatures) == 0 && st.LetterSpacing == 0 && !st.FontNoKerning && !st.FontNoLigatures {
		return nil
	}
	var feats []onefont.Feature
	set := func(tag string, v uint32) {
		t := onefont.MakeTag(tag)
		for i := range feats {
			if feats[i].Tag == t {
				feats[i].Value = v
				return
			}
		}
		feats = append(feats, onefont.Feature{Tag: t, Value: v})
	}
	if st.FontNoKerning {
		set("kern", 0)
	}
	if st.LetterSpacing != 0 || st.FontNoLigatures {
		set("liga", 0)
		set("clig", 0)
	}
	for _, f := range st.FontFeatures {
		set(f.Tag, f.Value)
	}
	return feats
}

// clusterOrder reports whether cl is sorted ascending (1), descending (-1) or
// neither (0). A run of equal values counts as both; it reports 1.
func clusterOrder(cl []int32) int8 {
	asc, desc := true, true
	for i := 1; i < len(cl) && (asc || desc); i++ {
		if cl[i] < cl[i-1] {
			asc = false
		} else if cl[i] > cl[i-1] {
			desc = false
		}
	}
	switch {
	case asc:
		return 1
	case desc:
		return -1
	}
	return 0
}
