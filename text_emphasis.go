package onerender

import (
	"math"
	"unicode"
	"unicode/utf8"

	"recursiveai.org/go/onefont"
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
	// auto is text-emphasis-position: auto, which resolveAuto settles once
	// the element's language is known.
	auto bool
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

// emphasisFromLonghands reads the text-emphasis properties of one style. get
// reads a computed value by name; the cascade expands the text-emphasis
// shorthand and inherits the longhands, so inherit and initial need no care
// here.
func emphasisFromLonghands(get func(string) string, vertical bool) EmphasisSpec {
	var e EmphasisSpec
	if m, ok := parseEmphasisStyle(get("text-emphasis-style"), vertical); ok {
		e.Mark = m
	}
	if c := trimSpace(get("text-emphasis-color")); c != "" && asciiLower(c) != "currentcolor" {
		if col, ok := cssColor(c, Color{}); ok {
			e.Color, e.HasColor = col, true
		}
	}
	pos := get("text-emphasis-position")
	e.Under, e.Left = parseEmphasisPosition(pos)
	e.auto = hasWord(asciiLower(pos), "auto")
	e.Skip = parseEmphasisSkip(get("text-emphasis-skip"))
	return e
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

// emphasisReach is how far a style's marks reach beyond the inline box on the
// side they are drawn, for text whose font has metrics m: what an annotation
// of the same text at half the size would reach (CSS Text Decoration 3
// section 3.3). Over the text it reaches into the box by as much as a ruby
// annotation does, and a content area taller than the em leaves part of its
// height free; under the text it reaches into the box by a pixel when the
// base's content area is taller than its em.
func (c *layoutCtx) emphasisReach(st *Style, m fontMetrics, under bool) float64 {
	if st.Emph.Mark == "" {
		return 0
	}
	mm := c.p.fonts.resolve(st).metrics(st.FontSize / 2)
	ho := mm.ascent + mm.descent
	if under {
		ho -= underMarkOverlap(m, st, mm.ascent)
		return math.Max(0, ho)
	}
	overlap := overMarkOverlap(st, m)
	if c.frame.flow() == flowVLR && m.ascent+m.descent <= st.FontSize+0.01 {
		// Marks on the left of vertical-lr text reach into no part of the
		// box of a font whose content area is no taller than its em (observed in
		// browsers).
		overlap = 0
	}
	free := 0.0
	if d := ho - st.FontSize/2; d > 1 {
		free = d + 2
	}
	return math.Max(0, ho-overlap-free)
}

// underMarkOverlap is how far marks under the text reach into its font's
// content area when that area is taller than the em: a pixel, and for a font
// whose ascent is beyond the em (the CJK faces) as far as an annotation of
// that font reaches, what its ascent holds above 0.8em (observed in
// browsers). markAscent is the ascent of the marks' own half-size font.
func underMarkOverlap(m fontMetrics, st *Style, markAscent float64) float64 {
	if m.ascent+m.descent <= st.FontSize+0.01 {
		return 0
	}
	if m.ascent > st.FontSize+0.01 && !m.under || m.descent > st.FontSize+0.01 && m.under {
		if d := markAscent - 0.8*st.FontSize/2; d > 0.01 {
			return math.Ceil(d - 0.01)
		}
	}
	return 1
}

// emphasisFitsNormalLeading reports whether the marks of an inline box add
// nothing to its line: with line-height normal the box is as tall as the
// font's own ascent, descent and gap, and browsers draw its horizontal marks
// beyond the line box, where they never push the text. The block's own text
// (the root inline box) still makes room for its marks (observed in
// browsers; CSS Text Decoration 3 section 3.3 leaves the line height to the
// user agent).
func emphasisFitsNormalLeading(st *Style) bool {
	return st.LineHeightNormal && !st.WritingMode.Vertical()
}

// overMarkOverlap is how far marks over the text reach into its font's content
// area: what the ascent holds above 0.8em, and at least a pixel. Hung from the
// content area of a line with half-leading to spare they reach in by that
// alone, which is nothing for a font whose ascent is 0.8em (observed in
// browsers).
func overMarkOverlap(st *Style, m fontMetrics) float64 {
	o := math.Round(m.ascent - 0.8*st.FontSize)
	if a, _ := leadingAD(m, lineHeightOf(st, m)); !st.LineHeightNormal && halfLeadingRoom(a-m.ascent) > 0 {
		return math.Max(0, o)
	}
	return math.Max(1, o)
}

// halfLeadingRoom is the whole pixels of half-leading beside a font's content
// area that hold marks or annotations: the half-leading rounded down, as the
// annotations of a ruby take it, and nothing for a line shorter than the area.
//
// A half-leading of a single pixel holds nothing: only from two pixels on do
// marks and annotations hang from the content area (observed in browsers: a
// 24px line of 20px text grows by the whole annotation, a 24px line of 20px
// Ahem text by what the leading does not hold).
func halfLeadingRoom(h float64) float64 {
	if h = math.Floor(h + 1e-6); h >= 2 {
		return h
	}
	return 0
}

// emphasisRoom grows an inline box's leaded ascent a (or descent d, for marks
// under the text) to hold its marks. They sit outside the inline box with its
// half-leading, where a ruby annotation would. A box whose font's
// content area is taller than its leaded box also keeps room for the marks
// beyond that content area (CSS Text Decoration 3 section 3.3). With a
// line-height of its own, absorb lets the half-leading around the content
// area hold the marks first: they hang from that area (observed in browsers).
func emphasisRoom(a, d float64, m fontMetrics, under bool, extent, outside float64, absorb bool) (float64, float64) {
	if under {
		if absorb && halfLeadingRoom(d-m.descent) > 0 {
			return a, d + math.Max(0, extent-halfLeadingRoom(d-m.descent))
		}
		return a, math.Max(d+extent, m.descent+outside)
	}
	if absorb && halfLeadingRoom(a-m.ascent) > 0 {
		return a + math.Max(0, extent-halfLeadingRoom(a-m.ascent)), d
	}
	return math.Max(a+extent, m.ascent+outside), d
}

// emphasisOutside is how far marks reach beyond the font's content area, for
// boxes whose leading is smaller than that area: one pixel less than the
// marks' height over the text of the block itself, and one more in vertical
// text (heights observed in browsers).
func (c *layoutCtx) emphasisOutside(st *Style, under bool) float64 {
	if st.Emph.Mark == "" {
		return 0
	}
	mm := c.p.fonts.resolve(st).metrics(st.FontSize / 2)
	ext := mm.ascent + mm.descent
	if (!under || c.frame.Vertical()) && ext >= 1 {
		ext--
	}
	if c.frame.Vertical() && ext >= 1 {
		ext--
	}
	return ext
}

// paintEmphasis draws the emphasis marks of a text fragment whose line runs
// left to right: one mark centred on each typographic character, outside
// the font's content area, over it or under it (CSS Text Decoration 3
// section 3.2). textColor is the colour the text itself is drawn in, which
// marks without a colour of their own take.
func (q *painter) paintEmphasis(op *paintOp, base float64, met fontMetrics, textColor Color, keepLo, keepHi float64) {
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
	// CSS Text Decoration 3 section 3.2: marks are placed as ruby
	// annotations would be, outside the inline box with its half-leading, and
	// reaching into it as far as an annotation does.
	lead, trail := leadingAD(met, lineHeightOf(st, met))
	// Marks hang from the font's content area, not from the leading around
	// it: a line taller than that area has room for them in its half-leading
	// (observed in browsers).
	if !st.LineHeightNormal {
		lead, trail = lead-halfLeadingRoom(lead-met.ascent), trail-halfLeadingRoom(trail-met.descent)
	}
	overlap := overMarkOverlap(st, met)
	vertLine := st.WritingMode == WritingModeVerticalRl || st.WritingMode == WritingModeVerticalLr
	// A vertical line with no half-leading to spare hangs its marks from the
	// content area (observed in browsers).
	tight := false
	if vertLine {
		a, _ := leadingAD(met, lineHeightOf(st, met))
		tight = st.LineHeightNormal || halfLeadingRoom(a-met.ascent) == 0
	}
	if tight {
		// What the ascent holds above 0.8em moves the marks outward here,
		// where it makes them overlap the text in a horizontal line.
		overlap = 1 - math.Round(met.ascent-0.8*st.FontSize)
	}
	baseline := base - lead + overlap - mm.descent
	underOverlap := underMarkOverlap(met, st, mm.ascent)
	if e.Under {
		baseline = base + trail - underOverlap + mm.ascent
	}
	// Ruby annotations on the side the marks are on sit nearer the base: the
	// marks go outside them (CSS Text Decoration 3 section 3.2).
	if st.WritingMode == WritingModeHorizontalTb {
		if e.Under {
			if ext := rubyAnnotationExtent(f, true); ext > 0 {
				baseline += math.Max(0, ext-underOverlap)
			}
		} else {
			if ext := rubyAnnotationExtent(f, false); ext > 0 {
				// The annotation reaches into the base by the overlap.
				baseline -= math.Max(0, ext-overlap)
			}
		}
	}
	col := textColor
	if e.HasColor {
		col = e.Color
	}
	node := f.Node
	l := q.l
	vertical := st.WritingMode.Vertical() && !(st.WritingMode.flow() == flowSLR) && emphasisUpright(e.Mark, st.TextOrientation)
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
			// Characters that text-overflow cut away carry no marks, and the
			// string that replaces them none either.
			cut := x < keepLo-1e-6 || x+w > keepHi+1e-6
			x += w
			c := r.Clusters[i]
			i = j
			if cut || w <= 0 || c < 0 || c >= len(f.Text) || !canTakeEmphasis(f.Text[c:], e.Skip) {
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
			// Marks in a horizontal line are text, so their baseline sits on a
			// whole device pixel like the rest of the line's.
			markBase := baseline
			if !vertical {
				markBase = q.snap(baseline)
			}
			turned := false
			gx, gw := ox, markW
			if vertical {
				// The mark's advance runs along the line. Across it the mark is
				// centred by its glyphs' horizontal advances, and a fallback face
				// by its own ascent and descent, as upright text is, so a mark
				// lands where a ruby annotation of the same character does.
				gw = 0
				for k, g := range mr.Glyphs {
					a := mr.Advances[k]
					if mr.Face.Face != nil {
						if h := float64(mr.Face.Face.Advance(onefont.GlyphID(g))) * mr.Face.scale(mr.Size); h > 0 {
							a = h
						}
					}
					xs[k] = gw
					gw += a
				}
				gx = ox + (markW-gw)/2 + q.uprightFaceShift(mr, &ms, mm)
				// The line is turned, so each upright mark is turned back about
				// the middle of its em box.
				turned = l.PushTransform(q.uid(node, partTextTurn, 1<<24+n), uprightMatrix(ox+markW/2, baseline-(mm.ascent-mm.descent)/2)) == nil
			}
			l.DrawGlyphRun(q.uid(node, partEmphasis, n), GlyphRunSpec{
				Face: q.p.runFace(mr.Face, &ms), Size: mr.Face.drawSize(mr.Size), Origin: [2]float64{gx, markBase}, Color: col,
				Glyphs: mr.Glyphs, X: xs, Clusters: cl, Text: e.Mark,
				Bounds: Rect{gx, baseline - mm.ascent, gw, mm.ascent + mm.descent},
			})
			if turned {
				_ = l.PopTransform()
			}
			n++
		}
		pen += x
	}
}

// emphasisUpright reports whether the marks of a vertical line stand upright.
// Marks do not turn with the line (CSS Text Decoration 4 section 3.2), and a
// string a style gives never does. With text-orientation: sideways the shape
// keywords' characters turn as the text beside them does, which is what the
// web platform's reference tests draw.
func emphasisUpright(mark string, o TextOrientation) bool {
	if o != TextOrientationSideways {
		return true
	}
	for _, shapes := range emphasisShapes {
		for _, m := range shapes {
			if m == mark {
				return false
			}
		}
	}
	return true
}

// resolveAuto settles text-emphasis-position: auto for an element of the given
// language: marks go under the line in Chinese and over it elsewhere, on the
// right in vertical text (CSS Text Decoration 4 section 3.2).
func (e *EmphasisSpec) resolveAuto(lang string) {
	if !e.auto {
		return
	}
	e.Left = false
	e.Under = len(lang) >= 2 && asciiLower(lang[:2]) == "zh" && (len(lang) == 2 || lang[2] == '-')
}

// rubyAnnotationExtent returns the height of the annotations drawn over (or
// under) the ruby base that holds the text fragment f, 0 when it is in none.
func rubyAnnotationExtent(f *Fragment, under bool) float64 {
	col := f.parent
	for depth := 0; col != nil && depth < 8; col, depth = col.parent, depth+1 {
		if col.Box != nil && col.Box.rubyCol {
			break
		}
	}
	if col == nil || col.Box == nil || !col.Box.rubyCol {
		return 0
	}
	// Annotations over the base come before it in the column and those under
	// it after; a hugging annotation can lie below the base box's top, so
	// the order, not the position, tells the side.
	baseAt := -1
	for i, k := range col.Children {
		if k.Box != nil && k.Box.Style.Display != DisplayRubyText {
			baseAt = i
			break
		}
	}
	sum := 0.0
	for i, k := range col.Children {
		if k.Box == nil || k.Box.Style.Display != DisplayRubyText {
			continue
		}
		if (baseAt >= 0 && i > baseAt) == under {
			sum += k.H
		}
	}
	return sum
}
