package onerender

import (
	"strconv"
	"strings"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onehtml/css"
)

// The cascade leaves a few properties unexpanded or unchecked: the grid line
// and columns shorthands do not set their longhands, some values browsers
// reject are accepted, and a few serializations differ. fixupResolved gives
// the value getComputedStyle reports for those properties.

type fixCtx struct {
	styles *onehtml.Styles
	n      onehtml.Node
	cs     *onehtml.ComputedStyle
	u      unitCtx
	// used is set for a value a script would read, not one an animation
	// interpolates from (currentcolor stays a keyword there).
	used bool
}

// fixupResolved returns the resolved value of name given the cascade's value v.
func fixupResolved(name, v string, c fixCtx) string {
	if r, ok := fixupMore(name, v, c); ok {
		return r
	}
	switch name {
	case "column-count", "column-width":
		if short := c.cs.Get("columns"); short != "" {
			if src, ok := c.cs.Source(name); !ok || src.Initial || src.Inherited {
				if count, width, ok := parseColumns(short, c.u); ok {
					if name == "column-count" {
						return count
					}
					return width
				}
			}
		}
	case "grid-row-start", "grid-row-end", "grid-column-start", "grid-column-end":
		if src, ok := c.cs.Source(name); !ok || src.Initial || src.Inherited {
			if s, ok := gridLineFromShorthand(c.cs, name); ok {
				return s
			}
		}
	case "accent-color", "caret-color":
		// The computed value of a colour is the colour itself: currentcolor
		// resolves against the element's colour, and an automatic caret
		// takes it too (CSS UI 4 section 6.2). An automatic accent colour
		// stays a keyword.
		if v == "auto" && name == "caret-color" || asciiLower(v) == "currentcolor" {
			return c.cs.Get("color")
		}
		if v != "auto" {
			if col, err := css.ParseColor(v); err == nil {
				return col.String()
			}
		}
	case "page":
		if !validPageName(v) {
			return "auto"
		}
	case "text-transform":
		if hasWord(v, "full-width") || hasWord(v, "full-size-kana") {
			// Browsers reject these values: the declaration is dropped and the
			// inherited value stands.
			if p := c.n.Parent(); p.Valid() && p.Kind() == onehtml.ElementNode {
				if pcs := c.styles.ComputedStyle(p); pcs != nil {
					return fixupResolved(name, pcs.Get(name), fixCtx{c.styles, p, pcs, c.u, c.used})
				}
			}
			return "none"
		}
	case "align-items":
		if v == "anchor-center" {
			return "normal"
		}
	case "word-spacing":
		if pct, ok := declaredPercent(c.styles, c.n, name); ok && (v == "normal" || v == "0px") {
			return pct
		}
	case "transition-timing-function", "animation-timing-function":
		return timingListText(v)
	}
	return v
}

// validPageName reports whether v is auto or a custom identifier (CSS Page 3
// section 7.1: the page property takes <custom-ident> | auto).
func validPageName(v string) bool {
	if v == "" || v[0] == '"' || v[0] == '\'' || strings.ContainsAny(v, " \t(") {
		return false
	}
	return true
}

// parseColumns reads the columns shorthand (CSS Multicol 1 section 3.3):
// one or two of auto, a <length> and an integer.
func parseColumns(s string, u unitCtx) (count, width string, ok bool) {
	count, width = "auto", "auto"
	setCount, setWidth := false, false
	toks := splitTokens(s)
	if len(toks) == 0 || len(toks) > 2 {
		return "", "", false
	}
	autos := 0
	for _, t := range toks {
		switch {
		case asciiLower(t) == "auto":
			autos++
		case isUnsignedInt(t):
			if setCount || t == "0" {
				return "", "", false
			}
			count, setCount = t, true
		default:
			l := lengthText(t, u)
			if setWidth || !strings.HasSuffix(l, "px") || strings.HasPrefix(l, "-") {
				return "", "", false
			}
			width, setWidth = l, true
		}
	}
	if autos > 2-btoi(setCount)-btoi(setWidth) {
		return "", "", false
	}
	return count, width, true
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func isUnsignedInt(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// gridLineFromShorthand expands grid-area, grid-row and grid-column to one
// of the four line longhands (CSS Grid 2 section 8.4 and 8.5).
func gridLineFromShorthand(cs *onehtml.ComputedStyle, longhand string) (string, bool) {
	axis := "row"
	if strings.HasPrefix(longhand, "grid-column") {
		axis = "column"
	}
	end := strings.HasSuffix(longhand, "-end")
	if area := cs.Get("grid-area"); area != "" {
		parts := splitSlash(area)
		if len(parts) > 0 && len(parts) <= 4 {
			// Order: row-start, column-start, row-end, column-end. A missing
			// value copies the one it pairs with when that is an identifier.
			var v [4]string
			copy(v[:], parts)
			if len(parts) < 2 {
				v[1] = copyIdent(v[0])
			}
			if len(parts) < 3 {
				v[2] = copyIdent(v[0])
			}
			if len(parts) < 4 {
				v[3] = copyIdent(v[1])
			}
			idx := map[string]int{"grid-row-start": 0, "grid-column-start": 1, "grid-row-end": 2, "grid-column-end": 3}[longhand]
			return normLine(v[idx]), true
		}
	}
	if sh := cs.Get("grid-" + axis); sh != "" {
		parts := splitSlash(sh)
		if len(parts) == 0 || len(parts) > 2 {
			return "", false
		}
		if !end {
			return normLine(parts[0]), true
		}
		if len(parts) == 2 {
			return normLine(parts[1]), true
		}
		return normLine(copyIdent(parts[0])), true
	}
	return "", false
}

// copyIdent gives the value an omitted grid line takes: the line before it
// when that is a custom identifier, otherwise auto.
func copyIdent(prev string) string {
	if isGridIdent(prev) {
		return prev
	}
	return "auto"
}

func isGridIdent(s string) bool {
	s = trimSpace(s)
	if s == "" || s == "auto" || strings.Contains(s, " ") {
		return false
	}
	c := s[0]
	if c == '-' && len(s) > 1 && (s[1] >= '0' && s[1] <= '9' || s[1] == '.') {
		return false
	}
	return c == '_' || c == '-' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func normLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// splitSlash splits on slashes outside parentheses.
func splitSlash(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case '/':
			if depth <= 0 {
				out = append(out, trimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	return append(out, trimSpace(s[start:]))
}

// rawDeclarations lists the declarations of name that apply to the element
// in source order: those of the matched rules, then the style attribute.
// The cascade drops declarations it cannot represent, so this is the only
// place their text survives. Cascade order between rules is not applied.
func rawDeclarations(styles *onehtml.Styles, n onehtml.Node, name string) []string {
	var out []string
	for _, r := range styles.MatchedRules(n) {
		for _, d := range r.Declarations {
			if asciiLower(d.Name) == name {
				out = append(out, stripImportant(d.Value))
			}
		}
	}
	if a, has := n.Attribute("style"); has {
		for _, d := range splitDeclarations(a.Value()) {
			if d.name == name {
				out = append(out, stripImportant(d.value))
			}
		}
	}
	return out
}

// declaredPercent returns the last declared value of name when it is a
// percentage (word-spacing takes one, which the cascade drops).
func declaredPercent(styles *onehtml.Styles, n onehtml.Node, name string) (string, bool) {
	d := rawDeclarations(styles, n, name)
	if len(d) == 0 {
		return "", false
	}
	last := d[len(d)-1]
	if !strings.HasSuffix(last, "%") {
		return "", false
	}
	f, err := strconv.ParseFloat(last[:len(last)-1], 64)
	if err != nil {
		return "", false
	}
	return strconv.FormatFloat(f, 'g', 6, 64) + "%", true
}

// timingListText serializes each easing function of a list.
func timingListText(v string) string {
	if !strings.Contains(v, "(") && !strings.Contains(v, "step-") {
		return v
	}
	parts := splitTopCommas(v)
	for i, p := range parts {
		parts[i] = timingText(linearText(trimSpace(p)))
	}
	return strings.Join(parts, ", ")
}

// splitTopCommas splits on commas outside parentheses.
func splitTopCommas(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth <= 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

// linearText writes linear(...) with every stop's input progress explicit
// (CSS Easing 2 section 2.2): the first stop defaults to 0%, the last to
// 100%, inputs never decrease, runs of stops without input are spaced
// evenly, and a stop with two percentages becomes two stops.
func linearText(v string) string {
	if !strings.HasPrefix(v, "linear(") || !strings.HasSuffix(v, ")") {
		return v
	}
	type stop struct {
		out   float64
		in    float64
		hasIn bool
	}
	var stops []stop
	for _, item := range splitTopCommas(v[len("linear(") : len(v)-1]) {
		f := strings.Fields(item)
		if len(f) == 0 || len(f) > 3 {
			return v
		}
		out, err := strconv.ParseFloat(f[0], 64)
		if err != nil {
			return v
		}
		ins := []float64{}
		for _, p := range f[1:] {
			if !strings.HasSuffix(p, "%") {
				return v
			}
			x, err := strconv.ParseFloat(p[:len(p)-1], 64)
			if err != nil {
				return v
			}
			ins = append(ins, x)
		}
		if len(ins) == 0 {
			stops = append(stops, stop{out: out})
		}
		for _, x := range ins {
			stops = append(stops, stop{out, x, true})
		}
	}
	if len(stops) == 0 {
		return v
	}
	if !stops[0].hasIn {
		stops[0].in, stops[0].hasIn = 0, true
	}
	if last := &stops[len(stops)-1]; !last.hasIn {
		last.in, last.hasIn = 100, true
	}
	maxIn := stops[0].in
	for i := range stops {
		if stops[i].hasIn {
			if stops[i].in < maxIn {
				stops[i].in = maxIn
			}
			maxIn = stops[i].in
		}
	}
	for i := 0; i < len(stops); {
		if stops[i].hasIn {
			i++
			continue
		}
		j := i
		for !stops[j].hasIn {
			j++
		}
		a, b := stops[i-1].in, stops[j].in
		for k := i; k < j; k++ {
			stops[k].in = a + float64(b-a)*float64(k-i+1)/float64(j-i+1)
			stops[k].hasIn = true
		}
		i = j
	}
	items := make([]string, len(stops))
	for i, s := range stops {
		items[i] = strconv.FormatFloat(s.out, 'g', 6, 64) + " " + strconv.FormatFloat(s.in, 'g', 6, 64) + "%"
	}
	return "linear(" + strings.Join(items, ", ") + ")"
}

// inheritedBorderWidth finds the width an element takes with
// border-*-width: inherit when its parent's style makes the computed width
// zero. Browsers copy the parent's specified width, so the inheriting
// element shows it once its own style is not none.
func inheritedBorderWidth(styles *onehtml.Styles, n onehtml.Node, edge string, u unitCtx) float64 {
	name := "border-" + edge + "-width"
	for depth := 0; depth < 64 && n.Valid() && n.Kind() == onehtml.ElementNode; depth++ {
		cs := styles.ComputedStyle(n)
		if cs == nil {
			break
		}
		src, ok := cs.Source(name)
		if !ok || src.Initial {
			return 3
		}
		if src.Inherited {
			n = n.Parent()
			continue
		}
		text, found := declaredValue(styles, n, cs, name)
		if !found {
			return pxOr(cs.Get(name), 3)
		}
		switch asciiLower(text) {
		case "thin":
			return 1
		case "medium":
			return 3
		case "thick":
			return 5
		}
		if l, ok := ParseLength(pxify(text, u, true)); ok && l.Kind == LengthPx {
			return l.Px
		}
		return 3
	}
	return 3
}

// substVars replaces var() references in a declaration's text with the
// element's custom property values (CSS Variables 1 section 3), using the
// fallback when a property is unset. Nesting is bounded.
func substVars(text string, cs *onehtml.ComputedStyle, depth int) (string, bool) {
	for round := 0; round < 8; round++ {
		i := indexFold(text, "var(")
		if i < 0 {
			return text, true
		}
		j, lvl := i+4, 1
		for ; j < len(text) && lvl > 0; j++ {
			switch text[j] {
			case '(':
				lvl++
			case ')':
				lvl--
			}
		}
		if lvl > 0 {
			return "", false
		}
		inner := text[i+4 : j-1]
		name, fallback, hasFB := inner, "", false
		for k := 0; k < len(inner); k++ {
			if inner[k] == ',' {
				name, fallback, hasFB = inner[:k], trimSpace(inner[k+1:]), true
				break
			}
		}
		val := trimSpace(cs.Get(trimSpace(name)))
		if val == "" {
			if !hasFB {
				return "", false
			}
			val = fallback
		}
		text = text[:i] + val + text[j:]
	}
	return "", false
}

func indexFold(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if asciiLower(s[i:i+len(sub)]) == sub {
			return i
		}
	}
	return -1
}

// fixVarEdges re-reads the margin, padding and inset longhands that came from
// a logical shorthand (padding-inline, margin-block, inset-inline and so on)
// written with var(): the cascade leaves such a shorthand unresolved and the
// edges at zero.
func fixVarEdges(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node, u unitCtx) {
	redo := func(name string, dst *Length) {
		if dst.Kind != LengthPx || dst.Px != 0 {
			return
		}
		if src, ok := cs.Source(name); !ok || src.Initial || src.Inherited {
			return
		}
		text, ok := declaredValue(styles, n, cs, name)
		if !ok || indexFold(text, "var(") < 0 {
			return
		}
		text, ok = substVars(text, cs, 0)
		if !ok {
			return
		}
		if l, ok := ParseLength(pxify(text, u, true)); ok && l.IsLengthPercentage() {
			*dst = l
		}
	}
	for i, e := range [4]string{"top", "right", "bottom", "left"} {
		redo("margin-"+e, &st.Margin[i])
		redo("padding-"+e, &st.Padding[i])
		redo(e, &st.Inset[i])
	}
}

// borderSides maps the border shorthands to the sides they set (horizontal
// writing mode; start and end follow the direction).
func borderSides(name string, rtl bool) ([]int, bool) {
	start, end := 3, 1
	if rtl {
		start, end = 1, 3
	}
	switch name {
	case "border":
		return []int{0, 1, 2, 3}, true
	case "border-top":
		return []int{0}, true
	case "border-right":
		return []int{1}, true
	case "border-bottom":
		return []int{2}, true
	case "border-left":
		return []int{3}, true
	case "border-block":
		return []int{0, 2}, true
	case "border-inline":
		return []int{start, end}, true
	case "border-block-start":
		return []int{0}, true
	case "border-block-end":
		return []int{2}, true
	case "border-inline-start":
		return []int{start}, true
	case "border-inline-end":
		return []int{end}, true
	}
	return nil, false
}

// fixVarBorders applies the border shorthands written with var(), which the
// cascade leaves unresolved (so the border stays absent): the declarations of
// the element in order, with the custom properties put in.
func fixVarBorders(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node, u unitCtx, dpr float64) {
	decls := declaredWhere(styles, n, func(name string) bool { _, ok := borderSides(name, false); return ok })
	if len(decls) == 0 {
		return
	}
	rtl := cs.Get("direction") == "rtl"
	for _, d := range decls {
		if indexFold(d.value, "var(") < 0 {
			continue
		}
		sides, _ := borderSides(d.name, rtl)
		text, ok := substVars(d.value, cs, 0)
		if !ok {
			continue
		}
		w, style, color := 3.0, BorderNone, st.Color
		hasColor := false
		for _, tk := range splitTokens(text) {
			switch lw := asciiLower(tk); lw {
			case "thin":
				w = 1
			case "medium":
				w = 3
			case "thick":
				w = 5
			case "none", "hidden", "solid", "dotted", "dashed", "double", "groove", "ridge", "inset", "outset":
				style = BorderStyle(enumIndex(lw, "none", "hidden", "solid", "dotted", "dashed", "double", "groove", "ridge", "inset", "outset"))
			default:
				if l, ok := ParseLength(pxify(tk, u, true)); ok && l.Kind == LengthPx {
					w = l.Px
				} else if c, ok := cssColor(tk, st.Color); ok {
					color, hasColor = c, true
				}
			}
		}
		for _, i := range sides {
			st.BorderStyle[i] = style
			st.BorderWidth[i] = 0
			if style != BorderNone && style != BorderHidden {
				st.BorderWidth[i] = snapBorder(w, dpr)
			}
			if hasColor {
				st.BorderColor[i] = color
			} else {
				st.BorderColor[i] = st.Color
			}
		}
	}
}
