package pdf

import (
	"math"
	"sort"
	"strings"

	"recursiveai.org/go/onerender"
)

// clusterTexts returns, for each glyph, the source text its cluster stands
// for: the whole cluster for the first glyph of it, empty for the others.
func clusterTexts(text string, cl []int32, n int) []string {
	out := make([]string, n)
	if n == 0 {
		return out
	}
	starts := make([]int, 0, n)
	seen := map[int]bool{}
	for i := 0; i < n; i++ {
		c := 0
		if cl != nil && i < len(cl) {
			c = int(cl[i])
		}
		if c < 0 || c > len(text) {
			c = 0
		}
		if !seen[c] {
			seen[c] = true
			starts = append(starts, c)
		}
	}
	sort.Ints(starts)
	end := map[int]int{}
	for k, s := range starts {
		if k+1 < len(starts) {
			end[s] = starts[k+1]
		} else {
			end[s] = len(text)
		}
	}
	given := map[int]bool{}
	for i := 0; i < n; i++ {
		c := 0
		if cl != nil && i < len(cl) {
			c = int(cl[i])
		}
		if c < 0 || c > len(text) {
			c = 0
		}
		if given[c] {
			continue
		}
		given[c] = true
		out[i] = text[c:end[c]]
	}
	return out
}

// text writes a glyph run as text in the document's font, wrapped in a span
// whose ActualText is the run's source text so that extraction returns the
// text as written (ISO 32000-1 14.9.4), ligatures and bidirectional runs
// included.
func (e *emitter) text(i int, it *onerender.Item) {
	r := e.l.RunOf(i)
	if r == nil || r.Face == nil || r.Face.Face == nil {
		return
	}
	if r.Blur > 0 {
		e.islandLeaf(i, it)
		return
	}
	ids, xs, ys, cl := e.l.GlyphsOf(i)
	if len(ids) == 0 || !(r.Size > 0) {
		return
	}
	if r.Color.A <= 0 {
		return
	}
	f := r.Face
	texts := clusterTexts(r.Text, cl, len(ids))
	hasY := false
	for _, y := range ys {
		if y != 0 {
			hasY = true
			break
		}
	}
	shown := 0
	for _, g := range ids {
		if g != 0 {
			shown++
		}
	}
	if shown < len(ids) {
		e.w.diag(onerender.DiagMissingGlyph, "a character has no glyph in any font; its advance is kept and nothing is drawn")
	}
	e.mark(it.Root, r.Text)
	name := e.w.fontName(f)
	e.res.fonts[name] = true
	a := float64(r.Color.A)
	if a < 0.9999 {
		e.q()
		e.useGS(a, a, "")
	}
	e.setFill(r.Color)
	// The font's ToUnicode map already gives the run's text when every glyph
	// carries its own non-empty cluster, in reading order, and the map agrees
	// with each of them; only other runs (ligatures, reordered or dropped
	// glyphs) need ActualText.
	actual := r.Text != ""
	if actual && shown == len(ids) {
		var joined strings.Builder
		same := true
		for k, g := range ids {
			e.w.fonts.code(f, g, texts[k])
			if texts[k] == "" || !e.w.fonts.agrees(f, g, texts[k]) {
				same = false
				break
			}
			joined.WriteString(texts[k])
		}
		actual = !same || joined.String() != r.Text
	}
	if actual {
		e.c.raw("/Span <</ActualText <FEFF")
		for _, u := range encodeUTF16(r.Text) {
			e.c.raw(hexWord(u))
		}
		e.c.raw(">>> BDC\n")
	}
	e.c.raw("BT\n")
	e.c.name(name)
	e.c.num(r.Size)
	e.c.raw("Tf\n")
	size := r.Size
	ox, oy := r.Origin[0], r.Origin[1]
	if hasY {
		for k, g := range ids {
			if g == 0 {
				continue
			}
			e.c.op("Tm", 1, 0, 0, -1, ox+xs[k], oy+ys[k])
			e.c.hexString([]byte{byte(e.w.fonts.code(f, g, texts[k]) >> 8), byte(e.w.fonts.code(f, g, texts[k]))})
			e.c.raw(" Tj\n")
		}
	} else {
		e.c.op("Tm", 1, 0, 0, -1, ox+xs[0], oy)
		cur := xs[0]
		e.c.raw("[")
		open := false
		var buf []byte
		flush := func() {
			if len(buf) > 0 {
				e.c.hexString(buf)
				buf = buf[:0]
			}
		}
		for k, g := range ids {
			if g == 0 {
				continue
			}
			d := cur - xs[k]
			if adj := float64(d*1000) / size; math.Abs(adj) >= 0.05 && (k > 0 || open) {
				flush()
				e.c.num(adj)
				cur = xs[k]
			}
			code := e.w.fonts.code(f, g, texts[k])
			buf = append(buf, byte(code>>8), byte(code))
			open = true
			cur += float64(e.w.fonts.width(f, g)*size) / 1000
		}
		flush()
		e.c.raw("] TJ\n")
	}
	e.c.raw("ET\n")
	if actual {
		e.c.raw("EMC\n")
	}
	if a < 0.9999 {
		e.bigQ()
	}
}

func hexWord(u uint16) string {
	const h = "0123456789ABCDEF"
	return string([]byte{h[u>>12], h[(u>>8)&15], h[(u>>4)&15], h[u&15]})
}
