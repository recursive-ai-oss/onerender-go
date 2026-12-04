package onerender

// TextBoxTrim is the computed text-box-trim (CSS Inline 3 section 6.1): which
// sides of a block container's first and last formatted lines are trimmed to
// the text-box-edge. The zero value is none.
type TextBoxTrim uint8

// The text-box-trim values; the two sides combine as flags.
const (
	TextBoxTrimStart TextBoxTrim = 1 << iota
	TextBoxTrimEnd
	TextBoxTrimBoth = TextBoxTrimStart | TextBoxTrimEnd
)

// TextBoxMetric names a font metric text-box-edge trims to (CSS Inline 3
// section 6.2).
type TextBoxMetric uint8

// The text-box-edge metrics. TextBoxText, the zero value, is the font's
// ascent or descent; auto behaves as text on a block container, as browsers
// do.
const (
	TextBoxText TextBoxMetric = iota
	TextBoxCap
	TextBoxEx
	TextBoxAlphabetic
	TextBoxLeading
)

// TextBoxEdge is the computed text-box-edge: the metric on the over side and
// on the under side of the line.
type TextBoxEdge struct {
	Over, Under TextBoxMetric
}

// parseTextBox reads the text-box shorthand's trim and edge words; either may
// be absent. A value of normal is trim none and edge auto.
func parseTextBox(v string) (trim string, edge string) {
	var buf [8]string
	f := appendSpaces(buf[:0], asciiLower(v))
	for _, w := range f {
		switch w {
		case "none", "trim-start", "trim-end", "trim-both":
			trim = w
		case "normal", "auto":
			edge = ""
		default:
			if edge != "" {
				edge += " "
			}
			edge += w
		}
	}
	return trim, edge
}

func parseTextBoxTrim(v string) TextBoxTrim {
	switch asciiLower(trimSpace(v)) {
	case "trim-start":
		return TextBoxTrimStart
	case "trim-end":
		return TextBoxTrimEnd
	case "trim-both":
		return TextBoxTrimBoth
	}
	return 0
}

// parseTextBoxEdge reads text-box-edge: auto | leading | [ text | cap | ex ]
// [ text | alphabetic ]?. A lone cap or ex pairs with alphabetic; a lone text
// is text on both sides. Anything else is auto.
func parseTextBoxEdge(v string) TextBoxEdge {
	var buf [4]string
	f := appendSpaces(buf[:0], asciiLower(v))
	metric := func(w string) (TextBoxMetric, bool) {
		switch w {
		case "text":
			return TextBoxText, true
		case "cap":
			return TextBoxCap, true
		case "ex":
			return TextBoxEx, true
		case "alphabetic":
			return TextBoxAlphabetic, true
		case "leading":
			return TextBoxLeading, true
		}
		return 0, false
	}
	switch len(f) {
	case 1:
		m, ok := metric(f[0])
		if !ok || m == TextBoxAlphabetic {
			return TextBoxEdge{}
		}
		if m == TextBoxCap || m == TextBoxEx {
			return TextBoxEdge{m, TextBoxAlphabetic}
		}
		return TextBoxEdge{m, m}
	case 2:
		o, ok1 := metric(f[0])
		u, ok2 := metric(f[1])
		if ok1 && ok2 && o != TextBoxAlphabetic && o != TextBoxLeading && (u == TextBoxText || u == TextBoxAlphabetic) {
			return TextBoxEdge{o, u}
		}
	}
	return TextBoxEdge{}
}

// over gives the distance from the baseline up to the trimmed edge of a line
// whose block container has metrics m. ok is false for the leading edge,
// which keeps the line box's own edge.
func (e TextBoxEdge) over(m fontMetrics) (d float64, ok bool) {
	switch e.Over {
	case TextBoxCap:
		return m.capHeight, true
	case TextBoxEx:
		return m.xHeight, true
	case TextBoxLeading:
		return 0, false
	}
	return m.ascent, true
}

// under gives the distance from the baseline down to the trimmed edge.
func (e TextBoxEdge) under(m fontMetrics) (d float64, ok bool) {
	switch e.Under {
	case TextBoxAlphabetic:
		return 0, true
	case TextBoxLeading:
		return 0, false
	}
	return m.descent, true
}

// hasBoxEdges reports whether a box has a border, padding or margin on any
// side, which keeps even an empty inline box from being nothing at all.
func hasBoxEdges(st *Style) bool {
	for i := range st.BorderWidth {
		if st.BorderWidth[i] != 0 {
			return true
		}
	}
	for i := range st.Padding {
		if p, m := st.Padding[i], st.Margin[i]; p.Kind != LengthPx || p.Px != 0 || m.Kind != LengthPx && m.Kind != LengthAuto || m.Px != 0 {
			return true
		}
	}
	return false
}

// blankBlock reports whether an anonymous block holds nothing but collapsible
// white space, so that it makes no line and text-box-trim passes it by to the
// block before or after it.
func blankBlock(b *Box, depth int) bool {
	if !b.Anonymous || depth > 8 {
		return false
	}
	for _, ch := range b.Children {
		switch ch.Kind {
		case BoxText:
			if ch.Style.Collapse != WhiteSpaceCollapseCollapse || trimSpace(ch.Text) != "" {
				return false
			}
		case BoxInline:
			if ch.OutOfFlow || ch.Atomic || hasBoxEdges(ch.Style) {
				return false
			}
			for _, g := range ch.Children {
				if g.Kind != BoxText || g.Style.Collapse != WhiteSpaceCollapseCollapse || trimSpace(g.Text) != "" {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}
