package pdf

import (
	"math"
	"slices"
	"strings"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onerender"
)

// clusterScratch is working memory for clusterTexts, kept between runs.
type clusterScratch struct {
	out    []string
	starts []int
	given  []bool
}

// clusterTexts returns, for each glyph, the source text its cluster stands
// for: the whole cluster for the first glyph of it, empty for the others. The
// result is valid until the next call with the same scratch.
func (sc *clusterScratch) clusterTexts(text string, cl []int32, n int) []string {
	if cap(sc.out) < n {
		sc.out = make([]string, n)
	}
	out := sc.out[:n]
	clear(out)
	if n == 0 {
		return out
	}
	at := func(i int) int {
		c := 0
		if i < len(cl) {
			c = int(cl[i])
		}
		if c < 0 || c > len(text) {
			c = 0
		}
		return c
	}
	starts := sc.starts[:0]
	for i := 0; i < n; i++ {
		starts = append(starts, at(i))
	}
	slices.Sort(starts)
	starts = slices.Compact(starts)
	sc.starts = starts
	if cap(sc.given) < len(starts) {
		sc.given = make([]bool, len(starts))
	}
	given := sc.given[:len(starts)]
	clear(given)
	for i := 0; i < n; i++ {
		c := at(i)
		k, _ := slices.BinarySearch(starts, c)
		if given[k] {
			continue
		}
		given[k] = true
		end := len(text)
		if k+1 < len(starts) {
			end = starts[k+1]
		}
		out[i] = text[c:end]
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
	if hasColorPictures(f, ids) {
		e.colorRun(i, it, r)
		return
	}
	if drawnAsPaths(f, ids) {
		e.textPaths(it, r, ids, xs, ys)
		return
	}
	texts := e.w.clusters.clusterTexts(r.Text, cl, len(ids))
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
	// A face synthesised as bold is filled and stroked in the text colour, the
	// stroke as wide as the outline grows; one synthesised as italic leans
	// right about the baseline through the text matrix (the same synthesis the
	// raster backend draws).
	if r.SynthBold {
		e.q()
		e.setStroke(r.Color)
		e.c.op("w", synthBoldGrowth(r.Size))
		e.c.op("Tr", 2)
	}
	slant := r.SynthSlant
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
			e.c.op("Tm", 1, 0, slant, -1, ox+xs[k], oy+ys[k])
			e.c.hexString([]byte{byte(e.w.fonts.code(f, g, texts[k]) >> 8), byte(e.w.fonts.code(f, g, texts[k]))})
			e.c.raw(" Tj\n")
		}
	} else {
		e.c.op("Tm", 1, 0, slant, -1, ox+xs[0], oy)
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
	if r.SynthBold {
		e.bigQ()
	}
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

// synthBoldGrowth is the total a synthesised bold adds to the width of a
// stroke at a font size: a twenty-fourth of the size at 9 and below, a
// thirty-second at 36 and above, between them in proportion.
func synthBoldGrowth(size float64) float64 {
	t := math.Min(1, math.Max(0, (size-9)/27))
	return size * (1.0/24 + t*(1.0/32-1.0/24))
}

// hasColorPictures reports whether a glyph of the run is drawn from a COLR
// version 1 paint graph, a bitmap strike or an SVG document of its face.
// PDF has no such glyphs: version 1 graphs would need shading patterns and
// soft masks for every gradient and composite mode, and bitmaps and SVG
// documents are pictures to begin with, so the run is placed as a picture
// made by the raster backend at the writer's resolution. Layered (version 0)
// glyphs stay vector, filled layer by layer.
func hasColorPictures(f *onerender.FontFace, ids []uint16) bool {
	if f.Face == nil {
		return false
	}
	if !f.Face.HasTable(onefont.TagCOLR) && !f.Face.HasTable(onefont.TagSbix) && !f.Face.HasTable(onefont.TagCBDT) && !f.Face.HasTable(onefont.TagSVG) {
		return false
	}
	for _, g := range ids {
		if g == 0 {
			continue
		}
		fm := f.Face.ColorFormats(onefont.GlyphID(g))
		if fm&onefont.ColorPaint != 0 || fm&(onefont.ColorBitmap|onefont.ColorSVG) != 0 && f.ColorLayers(g) == nil {
			return true
		}
	}
	return false
}

// colorRun places a run of colour pictures. The run's text rides along as
// ActualText on the picture, so extraction still returns it.
func (e *emitter) colorRun(i int, it *onerender.Item, r *onerender.RunData) {
	e.mark(it.Root, r.Text)
	if r.Text != "" {
		e.c.raw("/Span <</ActualText <FEFF")
		for _, u := range encodeUTF16(r.Text) {
			e.c.raw(hexWord(u))
		}
		e.c.raw(">>> BDC\n")
	}
	e.islandLeaf(i, it)
	if r.Text != "" {
		e.c.raw("EMC\n")
	}
}
