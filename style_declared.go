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

// fixDeclared re-reads the declarations whose computed text loses
// information: calc() sizes that mix a percentage with px, and the hanging
// and each-line keywords of text-indent.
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
	if exch && parent != nil && fonts != nil {
		// font-size in ex or ch is relative to the parent's font (CSS Values 4
		// section 6.1.1), which the cascade can only estimate.
		if text, ok := declaredValue(styles, n, cs, "font-size"); ok && hasExChUnit(text) {
			pm := fonts.resolve(parent).metrics(parent.FontSize)
			pu := unitCtx{fs: parent.FontSize, rootFs: rootSize, ex: pm.xHeight, ch: pm.zeroAdvance}
			fillFontUnits(&pu, fonts, parent, false)
			fillFontUnits(&pu, fonts, rootSt, true)
			if l, ok := ParseLength(pxify(text, pu, true)); ok && l.Kind == LengthPx && l.Px >= 0 {
				st.FontSize = l.Px
			}
		}
	}
	u := unitCtx{fs: st.FontSize, rootFs: rootSize, vw: vw, vh: vh}
	if exch {
		// ex, ch, cap, ic and lh need the font, and the root-prefixed forms the
		// root element's: the cascade only estimates them.
		fillFontUnits(&u, fonts, st, false)
		fillFontUnits(&u, fonts, rootSt, true)
		reResolveLengths(st, cs, styles, n, u, hasExChUnit)
		fixBackgroundExCh(st, cs, u)
	}
	fixVarEdges(st, cs, styles, n, u)
	fixVarBorders(st, cs, styles, n, u, dpr)
	parseGridStyle(st, cs, styles, n, u)
	for _, f := range [...]struct {
		name string
		dst  *Length
	}{{"width", &st.Width}, {"height", &st.Height}, {"min-width", &st.MinWidth}, {"min-height", &st.MinHeight}, {"max-width", &st.MaxWidth}, {"max-height", &st.MaxHeight}} {
		if v := cs.Get(f.name); len(v) < 5 || v[:5] != "calc(" {
			continue
		}
		if text, ok := declaredValue(styles, n, cs, f.name); ok {
			if l, ok := ParseLength(pxify(text, u, true)); ok {
				*f.dst = l
			}
		}
	}
	for i, e := range [...]string{"top", "right", "bottom", "left"} {
		// An inherited width is the parent's specified width, which the
		// cascade has already zeroed when the parent has no border style.
		if st.BorderWidth[i] == 0 && st.BorderStyle[i] != BorderNone && st.BorderStyle[i] != BorderHidden {
			if src, ok := cs.Source("border-" + e + "-width"); ok && src.Inherited {
				st.BorderWidth[i] = snapBorder(inheritedBorderWidth(styles, n.Parent(), e, u), dpr)
			}
		}
	}
	if cs.Get("word-spacing") == "normal" {
		if pct, ok := declaredPercent(styles, n, "word-spacing"); ok && fonts != nil {
			// CSS Text 3 section 8.2: a percentage is of the width of the
			// space character in the element's font.
			f, _ := strconv.ParseFloat(pct[:len(pct)-1], 64)
			m := fonts.resolve(st).metrics(st.FontSize)
			st.WordSpacing = float64(f*m.spaceAdvance) / 100
		}
	}
	src, ok := cs.Source("text-indent")
	if !ok {
		return
	}
	// The cascade drops a text-indent it cannot represent (the hanging and
	// each-line keywords), leaving the inherited value, so the style attribute
	// is read directly as well.
	text, found := "", false
	if at, has := n.Attribute("style"); has {
		for _, d := range splitDeclarations(at.Value()) {
			if d.name == "text-indent" {
				text, found = stripImportant(d.value), true
			}
		}
	}
	if !found && !src.Initial && !src.Inherited {
		text, found = declaredValue(styles, n, cs, "text-indent")
	}
	switch {
	case found:
		st.TextIndentHanging, st.TextIndentEachLine = false, false
		for _, w := range splitTokens(text) {
			switch asciiLower(w) {
			case "hanging":
				st.TextIndentHanging = true
			case "each-line":
				st.TextIndentEachLine = true
			default:
				if l, ok := ParseLength(pxify(w, u, true)); ok {
					st.TextIndent = l
				}
			}
		}
	case src.Inherited && parent != nil:
		st.TextIndentHanging, st.TextIndentEachLine = parent.TextIndentHanging, parent.TextIndentEachLine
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
