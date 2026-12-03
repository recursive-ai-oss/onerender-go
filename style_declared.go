package onerender

import (
	"strconv"

	"recursiveai.org/go/onehtml"
)

// The cascade reports computed values only, and a few of them lose
// information the layout needs (a calc() that mixes a percentage with px, a
// length in em once the element's font size is adjusted). declaredValue finds
// the text of the declaration that won the cascade for a longhand so those
// values can be parsed again.

// shorthandOf names the shorthand that sets the box-edge longhand and the
// index of the longhand among its top, right, bottom and left values.
func shorthandOf(longhand string) (short string, idx int) {
	edges := [4]string{"top", "right", "bottom", "left"}
	for _, pre := range [...]string{"margin-", "padding-"} {
		if len(longhand) > len(pre) && longhand[:len(pre)] == pre {
			for i, e := range edges {
				if longhand[len(pre):] == e {
					return pre[:len(pre)-1], i
				}
			}
		}
	}
	for i, e := range edges {
		if longhand == e {
			return "inset", i
		}
	}
	return "", 0
}

// expandEdges expands a one to four value edge shorthand.
func expandEdges(v string) ([4]string, bool) {
	f := splitTokens(v)
	switch len(f) {
	case 1:
		return [4]string{f[0], f[0], f[0], f[0]}, true
	case 2:
		return [4]string{f[0], f[1], f[0], f[1]}, true
	case 3:
		return [4]string{f[0], f[1], f[2], f[1]}, true
	case 4:
		return [4]string{f[0], f[1], f[2], f[3]}, true
	}
	return [4]string{}, false
}

// logicalEdges maps a logical edge shorthand or longhand of the box-edge
// properties to the physical edges it sets (horizontal writing mode).
func logicalEdges(name string, rtl bool) (prop string, edges []int, ok bool) {
	for _, pre := range [...]string{"margin", "padding", "inset"} {
		if len(name) < len(pre) || name[:len(pre)] != pre {
			continue
		}
		rest := name[len(pre):]
		if pre == "inset" && rest == "" {
			return "", nil, false
		}
		start, end := 3, 1 // inline-start, inline-end: left, right
		if rtl {
			start, end = 1, 3
		}
		switch rest {
		case "-block":
			return pre, []int{0, 2}, true
		case "-inline":
			return pre, []int{start, end}, true
		case "-block-start":
			return pre, []int{0}, true
		case "-block-end":
			return pre, []int{2}, true
		case "-inline-start":
			return pre, []int{start}, true
		case "-inline-end":
			return pre, []int{end}, true
		}
	}
	return "", nil, false
}

func declValueFor(name, value, longhand string, rtl bool) (string, bool) {
	if name == longhand {
		return value, true
	}
	if name == "font" && longhand == "font-size" {
		return fontShorthandSize(value)
	}
	if name == "font" && longhand == "line-height" {
		return fontShorthandLineHeight(value)
	}
	if pre, edges, ok := logicalEdges(name, rtl); ok {
		short, idx := shorthandOf(longhand)
		if short == "" || short != pre {
			return "", false
		}
		f := splitTokens(value)
		for k, e := range edges {
			if e == idx && len(f) > 0 {
				if k < len(f) {
					return f[k], true
				}
				return f[0], true
			}
		}
		return "", false
	}
	if name == "gap" && (longhand == "row-gap" || longhand == "column-gap") {
		f := splitTokens(value)
		switch {
		case len(f) == 0:
		case len(f) == 1 || longhand == "row-gap":
			return f[0], true
		default:
			return f[1], true
		}
	}
	if short, idx := shorthandOf(longhand); short != "" && name == short {
		if e, ok := expandEdges(value); ok {
			return e[idx], true
		}
	}
	return "", false
}

// stripImportant removes a trailing !important.
func stripImportant(v string) string {
	v = trimSpace(v)
	if n := len(v); n > 10 && asciiLower(v[n-10:]) == "!important" {
		v = trimSpace(v[:n-10])
	}
	return v
}

// declaredValue returns the specified text of the winning declaration of a
// longhand for an element, looking through the element's style attribute and
// the matched rules. ok is false when nothing declared it (inherited or
// initial) or when the declaration cannot be found.
func declaredValue(styles *onehtml.Styles, n onehtml.Node, cs *onehtml.ComputedStyle, longhand string) (string, bool) {
	src, ok := cs.Source(longhand)
	if !ok || src.Initial || src.Inherited {
		return "", false
	}
	rtl := cs.Get("direction") == "rtl"
	switch src.Kind {
	case onehtml.SourceInline:
		a, has := n.Attribute("style")
		if !has {
			return "", false
		}
		found := ""
		okf := false
		for _, d := range splitDeclarations(a.Value()) {
			if v, ok := declValueFor(d.name, d.value, longhand, rtl); ok {
				found, okf = stripImportant(v), true
			}
		}
		return found, okf
	case onehtml.SourceSheet:
		found := ""
		okf := false
		for _, r := range styles.MatchedRules(n) {
			if r.Origin != src.Origin || r.Sheet != src.Sheet || r.Selector != src.Selector || r.Layer != src.Layer {
				continue
			}
			for _, d := range r.Declarations {
				if d.Important != src.Important {
					continue
				}
				if v, ok := declValueFor(d.Name, d.Value, longhand, rtl); ok {
					found, okf = v, true
				}
			}
		}
		return found, okf
	}
	return "", false
}

type declaration struct{ name, value string }

// splitDeclarations splits the text of a style attribute into declarations.
func splitDeclarations(s string) []declaration {
	var out []declaration
	depth, start := 0, 0
	var quote byte
	flush := func(end int) {
		part := s[start:end]
		for i := 0; i < len(part); i++ {
			if part[i] == ':' {
				out = append(out, declaration{asciiLower(trimSpace(part[:i])), trimSpace(part[i+1:])})
				break
			}
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == ';' && depth <= 0:
			flush(i)
			start = i + 1
		}
	}
	flush(len(s))
	return out
}

// fixDeclared fills in what the cascade's computed text cannot give the typed
// style: whether an out-of-flow box was written inline-level, lengths in lh
// and in the font units of properties the cascade leaves as written (flex
// basis, grid tracks, background sizes), and a word-spacing percentage.
func fixDeclared(st *Style, cs *onehtml.ComputedStyle, parent *Style, styles *onehtml.Styles, n onehtml.Node, fonts *fontSet, exch bool, dpr, vw, vh float64) {
	fixOriginalDisplay(st, cs, styles, n)
	rootSt, rootSize := st, st.FontSize
	if parent != nil && fonts != nil && fonts.root != nil {
		rootSt, rootSize = fonts.root, fonts.root.FontSize
	} else if parent != nil {
		rootSt, rootSize = nil, 16
	}
	if parent == nil && fonts != nil {
		fonts.root = st
	}
	if st.FontSizeAdjust.FromFont && fonts != nil {
		// Observed in browsers: from-font is read from the first available
		// font of the element that declares it, and descendants inherit the
		// number that gave, whatever their own fonts are.
		if src, ok := cs.Source("font-size-adjust"); ok && src.Inherited && parent != nil && !parent.FontSizeAdjust.FromFont {
			st.FontSizeAdjust = parent.FontSizeAdjust
		} else if pf := fonts.resolve(st).primary; pf != nil && pf.aspect(st.FontSizeAdjust.Metric) > 0 {
			st.FontSizeAdjust = FontSizeAdjust{Metric: st.FontSizeAdjust.Metric, Value: pf.aspect(st.FontSizeAdjust.Metric)}
		} else {
			st.FontSizeAdjust = FontSizeAdjust{}
		}
	}
	u := unitCtx{fs: st.FontSize, rootFs: rootSize, vw: vw, vh: vh}
	if exch {
		// lh needs the element's line height, and the root-prefixed forms the
		// root element's; the other font units come from the page's font
		// metrics in the cascade, except where a property is left as written.
		fillFontUnits(&u, fonts, st, false)
		fillFontUnits(&u, fonts, rootSt, true)
		reResolveLengths(st, cs, styles, n, u, hasExChUnit)
		fixBackgroundExCh(st, cs, u)
	}
	parseGridStyle(st, cs, styles, n, u)
	fixObjectPosition(st, cs, styles, n)
	if v := cs.Get("word-spacing"); fonts != nil && len(v) > 1 && v[len(v)-1] == '%' {
		// CSS Text 3 section 8.2: a percentage is of the width of the space
		// character in the element's font.
		if f, err := strconv.ParseFloat(v[:len(v)-1], 64); err == nil {
			m := fonts.resolve(st).metrics(st.FontSize)
			st.WordSpacing = float64(f*m.spaceAdvance) / 100
		}
	}
}

// fixBackgroundExCh reads background sizes and positions written in ex or ch
// again with the element's font, since the cascade leaves them in their own
// units (CSS Values 4 section 6.1.1).
func fixBackgroundExCh(st *Style, cs *onehtml.ComputedStyle, u unitCtx) {
	found := false
	for _, name := range [...]string{"background-size", "background-position-x", "background-position-y"} {
		if hasExChUnit(cs.Get(name)) {
			found = true
		}
	}
	if !found {
		return
	}
	get := func(name string) string {
		v := cs.Get(name)
		if hasExChUnit(v) {
			return pxify(v, u, true)
		}
		return v
	}
	st.Paint.Layers = st.Paint.Layers[:0:0]
	parseBackgrounds(&st.Paint, get, st.Color)
}

// fixLineHeightNumber records the unitless factor of a line-height given as a
// number: the cascade reports such a value as the length it multiplies out to
// under the element's own font size (descendants still inherit the number), so
// the factor is read from the declaration, or from the parent when inherited.
// It lets the line height follow a font size corrected after the cascade.
func fixLineHeightNumber(st *Style, cs *onehtml.ComputedStyle, parent *Style, styles *onehtml.Styles, n onehtml.Node) {
	st.LineHeightNumber = 0
	if st.LineHeightNormal {
		return
	}
	src, ok := cs.Source("line-height")
	if !ok || src.Initial {
		return
	}
	if src.Inherited {
		if parent != nil {
			st.LineHeightNumber = parent.LineHeightNumber
		}
		return
	}
	if text, ok := declaredValue(styles, n, cs, "line-height"); ok {
		if v, err := strconv.ParseFloat(trimSpace(text), 64); err == nil && v >= 0 {
			st.LineHeightNumber = v
		}
	}
}

// fixObjectPosition reads an object-position again from its declaration when
// the cascade refused it as written: its four-value form takes no unitless
// zero offset ("top 0 right 1px"), which CSS Values 4 section 5.1.1 allows
// for a length, and the property then reads as its initial value.
func fixObjectPosition(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node) {
	if cs.Get("object-position") != "50% 50%" {
		return
	}
	// The declaration was dropped, so only the matched rules and the style
	// attribute still hold its text; the last one in source order is used.
	decls := declaredWhere(styles, n, propIs("object-position"))
	if len(decls) == 0 {
		return
	}
	text := decls[len(decls)-1].value
	if f := fieldsTop(text); len(f) == 4 {
		st.Paint.ObjectPos[0], st.Paint.ObjectPos[1] = parsePosition(f)
	}
}
