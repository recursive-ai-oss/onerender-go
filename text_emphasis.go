package onerender

import (
	"math"
	"unicode"
	"unicode/utf8"

	"recursiveai.org/go/onehtml"
)

// Emphasis marks (CSS Text Decoration 3 section 3): a small mark drawn next
// to every typographic character of the text, over it (or under it) in
// horizontal text, right or left of it in vertical text.

// EmphasisSkip is the set of characters text-emphasis-skip leaves unmarked.
type EmphasisSkip uint8

// The characters text-emphasis-skip can leave unmarked.
const (
	// EmphasisSkipSpaces leaves spaces, separators and control characters
	// unmarked.
	EmphasisSkipSpaces EmphasisSkip = 1 << iota
	// EmphasisSkipPunctuation leaves punctuation unmarked.
	EmphasisSkipPunctuation
	// EmphasisSkipSymbols leaves symbols unmarked.
	EmphasisSkipSymbols
	// EmphasisSkipNarrow leaves characters unmarked that are not fullwidth.
	EmphasisSkipNarrow
)

// EmphasisSpec is the computed text-emphasis of an element. The zero value
// draws no marks.
type EmphasisSpec struct {
	// Mark is the text of the mark drawn beside each character: the shape
	// keyword's character, or the string the style gave. Empty means
	// text-emphasis-style: none.
	Mark string
	// Color is text-emphasis-color; HasColor false means currentcolor, the
	// element's own text colour.
	Color    Color
	HasColor bool
	// Under puts the marks under the text instead of over it; Left puts them
	// left of vertical text instead of right of it.
	Under, Left bool
	// Skip is text-emphasis-skip, which characters get no mark. Its zero
	// value skips nothing; the computed default is spaces and punctuation.
	Skip EmphasisSkip
}

// emphasisShapes are the marks of the shape keywords in horizontal text
// (filled, open) as CSS Text Decoration 3 section 3.1 lists them.
var emphasisShapes = map[string][2]string{
	"dot":           {"\u2022", "\u25E6"},
	"circle":        {"\u25CF", "\u25CB"},
	"double-circle": {"\u25C9", "\u25CE"},
	"triangle":      {"\u25B2", "\u25B3"},
	"sesame":        {"\uFE45", "\uFE46"},
}

// parseEmphasisStyle reads text-emphasis-style: none, a fill and shape
// keyword in either order, or a string. A fill alone means a circle, in
// vertical text a sesame; a shape alone means filled. ok is false for a
// value that is none or invalid.
func parseEmphasisStyle(v string, vertical bool) (mark string, ok bool) {
	v = trimSpace(v)
	if v == "" || asciiLower(v) == "none" {
		return "", false
	}
	if v[0] == '"' || v[0] == '\'' {
		s, n, good := readCSSString(v)
		if !good || trimSpace(v[n:]) != "" || s == "" {
			return "", false
		}
		return s, true
	}
	fill, shape := "", ""
	for _, w := range splitSpaces(v) {
		switch w = asciiLower(w); w {
		case "filled", "open":
			if fill != "" {
				return "", false
			}
			fill = w
		default:
			if _, known := emphasisShapes[w]; !known || shape != "" {
				return "", false
			}
			shape = w
		}
	}
	if fill == "" && shape == "" {
		return "", false
	}
	if shape == "" {
		shape = "circle"
		if vertical {
			shape = "sesame"
		}
	}
	m := emphasisShapes[shape]
	if fill == "open" {
		return m[1], true
	}
	return m[0], true
}

// parseEmphasisPosition reads text-emphasis-position: over or under with
// right or left, in either order (the horizontal pair decides nothing in
// vertical text and the vertical one nothing in horizontal text).
func parseEmphasisPosition(v string) (under, left bool) {
	var sawVert bool
	for _, w := range splitSpaces(v) {
		switch asciiLower(w) {
		case "over":
			sawVert = true
		case "under":
			under, sawVert = true, true
		case "left":
			left = true
		}
	}
	if !sawVert {
		// left or right alone is not a valid position; the default stays
		// (observed in browsers).
		return false, false
	}
	return
}

// parseEmphasisSkip reads text-emphasis-skip (CSS Text Decoration 4 section
// 3.1): none, or any of spaces, punctuation, symbols and narrow.
func parseEmphasisSkip(v string) EmphasisSkip {
	var s EmphasisSkip
	for _, w := range splitSpaces(v) {
		switch asciiLower(w) {
		case "spaces":
			s |= EmphasisSkipSpaces
		case "punctuation":
			s |= EmphasisSkipPunctuation
		case "symbols":
			s |= EmphasisSkipSymbols
		case "narrow":
			s |= EmphasisSkipNarrow
		}
	}
	return s
}

// emphasisFromLonghands reads the text-emphasis properties of one style.
// get reads a computed value by name. The text-emphasis shorthand reaches us
// unexpanded, so its style and colour fill in the longhands that are still
// at their initial values (an explicit longhand wins; the cascade does not
// tell us which of the two came last).
func emphasisFromLonghands(get func(string) string, vertical bool) EmphasisSpec {
	var e EmphasisSpec
	styleV, colorV := get("text-emphasis-style"), get("text-emphasis-color")
	if sh := trimSpace(get("text-emphasis")); sh != "" {
		var sty, col string
		for _, w := range fieldsTop(sh) {
			if isEmphasisStyleWord(w) {
				if sty != "" {
					sty += " "
				}
				sty += w
			} else if col == "" {
				col = w
			}
		}
		if trimSpace(styleV) == "none" || styleV == "" {
			styleV = sty
		}
		if trimSpace(colorV) == "currentcolor" || colorV == "" {
			if col != "" {
				colorV = col
			}
		}
	}
	if m, ok := parseEmphasisStyle(styleV, vertical); ok {
		e.Mark = m
	}
	if c := trimSpace(colorV); c != "" && asciiLower(c) != "currentcolor" {
		// The shorthand's colour is written text (a name, a hex colour);
		// the longhand's is the computed form. cssColor reads both.
		if col, ok := cssColor(c, Color{}); ok {
			e.Color, e.HasColor = col, true
		}
	}
	e.Under, e.Left = parseEmphasisPosition(get("text-emphasis-position"))
	e.Skip = parseEmphasisSkip(get("text-emphasis-skip"))
	return e
}

// emphasisOf computes an element's emphasis. The text-emphasis shorthand
// reaches us unexpanded and only on the element that wrote it, so an element
// that declares neither the shorthand nor a longhand takes its parent's
// style and colour here instead of the longhands' inherited initial values.
func emphasisOf(cs *onehtml.ComputedStyle, parent *Style, vertical bool) EmphasisSpec {
	e := emphasisFromLonghands(cs.Get, vertical)
	if parent == nil || trimSpace(cs.Get("text-emphasis")) != "" {
		return e
	}
	declared := func(name string) bool {
		src, ok := cs.Source(name)
		return ok && !src.Initial && !src.Inherited
	}
	if !declared("text-emphasis-style") {
		e.Mark = parent.Emph.Mark
	}
	if !declared("text-emphasis-color") {
		e.Color, e.HasColor = parent.Emph.Color, parent.Emph.HasColor
	}
	return e
}

func isEmphasisStyleWord(w string) bool {
	if w == "" {
		return false
	}
	if w[0] == '"' || w[0] == '\'' {
		return true
	}
	switch w = asciiLower(w); w {
	case "none", "filled", "open":
		return true
	}
	_, ok := emphasisShapes[w]
	return ok
}

// canTakeEmphasis reports whether the character at the start of s gets a
// mark under skip (CSS Text Decoration 3 section 3.2 and CSS Text Decoration 4 section
// 3.1: control characters never do; spaces, punctuation and the rest only
// when text-emphasis-skip does not leave them out).
func canTakeEmphasis(s string, skip EmphasisSkip) bool {
	r, _ := utf8.DecodeRuneInString(s)
	switch {
	case unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError:
		return false
	case unicode.Is(unicode.Z, r):
		return skip&EmphasisSkipSpaces == 0
	case unicode.Is(unicode.P, r):
		return skip&EmphasisSkipPunctuation == 0
	case unicode.Is(unicode.S, r):
		return skip&EmphasisSkipSymbols == 0
	}
	if skip&EmphasisSkipNarrow != 0 && r < 0x2E80 {
		return false
	}
	return true
}

// emphasisExtent is how far a style's marks reach beyond the text's content
// area on the side they are drawn: the height of the mark's line at half the
// font size (CSS Text Decoration 3 section 3.3: marks take the space a ruby
// annotation would).
func (p *Page) emphasisExtent(st *Style) float64 {
	if st.Emph.Mark == "" {
		return 0
	}
	m := p.fonts.resolve(st).metrics(st.FontSize / 2)
	return m.ascent + m.descent
}

// emphasisRoom grows an inline box's ascent a (or descent d, for marks under
// the text) to hold its marks: they sit outside the font's content area and
// take the line's leading first, so only what the leading cannot hold makes
// the line taller (CSS Text Decoration 3 section 3.3).
func emphasisRoom(a, d float64, m fontMetrics, under bool, extent float64) (float64, float64) {
	if under {
		return a, math.Max(d, m.descent+extent)
	}
	return math.Max(a, m.ascent+extent), d
}

// paintEmphasis draws the emphasis marks of a text fragment whose line runs
// left to right: one mark centred on each typographic character, outside
// the font's content area, over it or under it (CSS Text Decoration 3
// section 3.2). textColor is the colour the text itself is drawn in, which
// marks without a colour of their own take.
func (q *painter) paintEmphasis(op *paintOp, base float64, met fontMetrics, textColor Color) {
	f := op.f
	st := f.Box.Style
	e := &st.Emph
	ms := *st
	ms.FontSize = st.FontSize / 2
	mr := q.shapeEllipsis(e.Mark, &ms)
	if mr == nil || len(mr.Glyphs) == 0 {
		return
	}
	mm := q.p.fonts.resolve(&ms).metrics(ms.FontSize)
	var markW float64
	for _, a := range mr.Advances {
		markW += a
	}
	baseline := base - met.ascent - mm.descent
	if e.Under {
		baseline = base + met.descent + mm.ascent
	}
	col := textColor
	if e.HasColor {
		col = e.Color
	}
	node := f.Node
	l := q.l
	n := 0
	pen := op.x
	for _, r := range f.Runs {
		x := 0.0
		for i := 0; i < len(r.Glyphs); {
			j, w := i, 0.0
			for j < len(r.Glyphs) && r.Clusters[j] == r.Clusters[i] {
				w += r.Advances[j]
				j++
			}
			at := x
			if r.OffsetX != nil {
				at += r.OffsetX[i]
			}
			x += w
			c := r.Clusters[i]
			i = j
			if w <= 0 || c < 0 || c >= len(f.Text) || !canTakeEmphasis(f.Text[c:], e.Skip) {
				continue
			}
			xs, cl := q.pool.glyphBufs(len(mr.Glyphs))
			mx := 0.0
			for k := range mr.Glyphs {
				xs[k] = mx
				mx += mr.Advances[k]
				cl[k] = int32(mr.Clusters[k])
			}
			ox := pen + at + w/2 - markW/2
			l.DrawGlyphRun(q.uid(node, partEmphasis, n), GlyphRunSpec{
				Face: mr.Face, Size: mr.Face.drawSize(mr.Size), Origin: [2]float64{ox, baseline}, Color: col,
				Glyphs: mr.Glyphs, X: xs, Clusters: cl, Text: e.Mark,
				Bounds: Rect{ox, baseline - mm.ascent, markW, mm.ascent + mm.descent},
			})
			n++
		}
		pen += x
	}
}
