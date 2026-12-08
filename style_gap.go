package onerender

import (
	"sort"
	"strconv"
	"strings"

	"recursiveai.org/go/onehtml"
)

// CSS Gap Decorations 1: the column-rule-* and row-rule-* properties, their
// shorthands and the rule-break, rule-inset, rule-visibility-items and
// rule-overlap properties. The cascade keeps the row-* longhands and the
// shorthands as written text, and drops lists of values for the column-*
// longhands (it knows only the multi-column single-value grammar), so the
// declarations are read again from the style sheets and the style attribute
// and cascaded here: by importance, specificity and source order.

// Gap decoration axes: columns first, as the grid axes.
const (
	gapCol = 0
	gapRow = 1
)

// Break behaviours (rule-break) and item visibility (rule-visibility-items).
const (
	gapBreakNormal uint8 = iota
	gapBreakNone
	gapBreakIntersection
)

const (
	gapVisNormal uint8 = iota
	gapVisAll
	gapVisAround
	gapVisBetween
)

// maxGapList bounds how many values a repeat() may expand to; a longer
// expansion is cut there.
const maxGapList = 4096

// gapList is a list of values assigned to a container's gaps (CSS Gap
// Decorations 1 section 4.6): values before an auto repeater, the repeated
// values, and values after it. A list without an auto repeater keeps all its
// values in lead and cycles through them.
type gapList[T any] struct {
	lead, rep, trail []T
	auto             bool
}

// at returns the value for gap i of n gaps, or def when the list is empty.
func (l *gapList[T]) at(i, n int, def T) T {
	if !l.auto {
		if len(l.lead) == 0 {
			return def
		}
		return l.lead[i%len(l.lead)]
	}
	if i < len(l.lead) {
		return l.lead[i]
	}
	t := n - len(l.trail)
	if t < len(l.lead) {
		t = len(l.lead)
	}
	if i >= t {
		if k := i - t; k < len(l.trail) {
			return l.trail[k]
		}
		return def
	}
	if len(l.rep) == 0 {
		return def
	}
	return l.rep[(i-len(l.lead))%len(l.rep)]
}

// gapInset is one rule-inset value: a length or percentage of the crossing
// gap width, or overlap-join.
type gapInset struct {
	l    Length
	join bool
}

// Indexes into gapAxis.inset.
const (
	insetCapStart = iota
	insetCapEnd
	insetJunctionStart
	insetJunctionEnd
)

// gapAxis is the decoration of the gaps of one axis.
type gapAxis struct {
	width     gapList[float64]
	style     gapList[BorderStyle]
	color     gapList[Color]
	brk       uint8
	vis       uint8
	inset     [4]gapInset
	curColor  Color
	hasInsets bool
}

// gapStyle is the computed gap decoration of a grid, flex or multi-column
// container. A nil pointer on a Style means the container sets none of the
// properties.
type gapStyle struct {
	axis          [2]gapAxis
	columnOverRow bool
}

// widthAt, styleAt and colorAt give the width, style and colour of gap i of n.
func (a *gapAxis) widthAt(i, n int) float64 { return a.width.at(i, n, 3) }
func (a *gapAxis) styleAt(i, n int) BorderStyle {
	return a.style.at(i, n, BorderNone)
}
func (a *gapAxis) colorAt(i, n int) Color { return a.color.at(i, n, a.curColor) }

// visible reports whether any gap of the axis can paint: some style is not
// none or hidden and some width is positive.
func (a *gapAxis) visible() bool {
	any := func(l *gapList[BorderStyle]) bool {
		for _, s := range l.lead {
			if s != BorderNone && s != BorderHidden {
				return true
			}
		}
		for _, s := range l.rep {
			if s != BorderNone && s != BorderHidden {
				return true
			}
		}
		for _, s := range l.trail {
			if s != BorderNone && s != BorderHidden {
				return true
			}
		}
		return false
	}
	return any(&a.style)
}

func gapListEqual[T comparable](a, b *gapList[T]) bool {
	eq := func(x, y []T) bool {
		if len(x) != len(y) {
			return false
		}
		for i := range x {
			if x[i] != y[i] {
				return false
			}
		}
		return true
	}
	return a.auto == b.auto && eq(a.lead, b.lead) && eq(a.rep, b.rep) && eq(a.trail, b.trail)
}

// gapStyleEqual compares two gap decorations by value.
func gapStyleEqual(a, b *gapStyle) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.columnOverRow != b.columnOverRow {
		return false
	}
	for i := range a.axis {
		x, y := &a.axis[i], &b.axis[i]
		if x.brk != y.brk || x.vis != y.vis || x.inset != y.inset || x.curColor != y.curColor ||
			!gapListEqual(&x.width, &y.width) || !gapListEqual(&x.style, &y.style) || !gapListEqual(&x.color, &y.color) {
			return false
		}
	}
	return true
}

// gapRawDecl is a declaration of a gap decoration property as written.
type gapRawDecl struct {
	name, value string
	important   bool
	// order sorts equal specificities: source position.
	spec  onehtml.Specificity
	order int
}

// gapRule is a style rule of a sheet that declares a gap decoration
// property.
type gapRule struct {
	sel   *onehtml.Selector
	spec  onehtml.Specificity
	order int
	decls []gapRawDecl
}

// isGapProp reports whether a property name belongs to CSS Gap Decorations 1.
func isGapProp(name string) bool {
	n := asciiLower(name)
	if n == "rule" {
		return true
	}
	if strings.HasPrefix(n, "rule-") {
		return n != "rule-"
	}
	if strings.HasPrefix(n, "column-rule") || strings.HasPrefix(n, "row-rule") {
		return true
	}
	return false
}

// maxGapRules bounds how many rules of a document are scanned for gap
// decorations.
const maxGapRules = 8192

// collectGapRules lists the style rules of the document's sheets that declare
// a gap decoration property, in sheet and source order. Rules inside
// conditional at-rules and nested rules are not read.
func collectGapRules(doc *onehtml.Document) []gapRule {
	var out []gapRule
	order := 0
	for _, sh := range doc.Stylesheets() {
		for r := range sh.Rules() {
			order++
			if len(r.AtRules()) != 0 || strings.HasPrefix(r.Selector(), "@") {
				continue
			}
			var ds []gapRawDecl
			for d := range r.Declarations() {
				if isGapProp(d.Name) {
					ds = append(ds, gapRawDecl{name: asciiLower(d.Name), value: d.Value, important: d.Important})
				}
			}
			if len(ds) == 0 || len(out) >= maxGapRules {
				continue
			}
			sel, err := onehtml.CompileSelector(r.Selector())
			if err != nil {
				continue
			}
			// One entry per complex selector of the list would need the
			// specificity of the one that matched; take the highest.
			spec := onehtml.Specificity{}
			for i := 0; ; i++ {
				s := sel.Specificity(i)
				if i > 0 && s == (onehtml.Specificity{}) {
					break
				}
				if s.Compare(spec) > 0 {
					spec = s
				}
				if i > 64 {
					break
				}
			}
			out = append(out, gapRule{sel: sel, spec: spec, order: order, decls: ds})
		}
	}
	return out
}

// attrHasGap reports whether a style attribute of the subtree declares a
// gap decoration property.
func attrHasGap(s string) bool {
	if !strings.Contains(s, "rule") {
		return false
	}
	for _, d := range splitDeclarations(s) {
		if isGapProp(d.name) {
			return true
		}
	}
	return false
}

// gapDeclsOf gathers the gap decoration declarations that apply to the
// element in cascade order: weakest first, with !important ones after the
// others.
func gapDeclsOf(rules []gapRule, n onehtml.Node) []gapRawDecl {
	var ds []gapRawDecl
	for i := range rules {
		r := &rules[i]
		if !r.sel.Matches(n) {
			continue
		}
		for _, d := range r.decls {
			d.spec, d.order = r.spec, r.order
			ds = append(ds, d)
		}
	}
	sort.SliceStable(ds, func(i, j int) bool {
		a, b := ds[i], ds[j]
		if a.important != b.important {
			return !a.important
		}
		if c := a.spec.Compare(b.spec); c != 0 {
			return c < 0
		}
		return a.order < b.order
	})
	if a, ok := n.Attribute("style"); ok && strings.Contains(a.Value(), "rule") {
		var normal, imp []gapRawDecl
		for _, d := range splitDeclarations(a.Value()) {
			if !isGapProp(d.name) {
				continue
			}
			v := d.value
			g := gapRawDecl{name: asciiLower(d.name), value: stripImportant(v), important: stripImportant(v) != trimSpace(v)}
			if g.important {
				imp = append(imp, g)
			} else {
				normal = append(normal, g)
			}
		}
		// The style attribute outranks the sheets within each importance.
		if len(normal) > 0 {
			k := 0
			for k < len(ds) && !ds[k].important {
				k++
			}
			ds = append(ds[:k:k], append(normal, ds[k:]...)...)
		}
		ds = append(ds, imp...)
	}
	return ds
}

// gapCtx carries what resolving the values needs.
type gapCtx struct {
	u   unitCtx
	cur Color
	dpr float64
}

// gapLineStyle reads a line style keyword.
func gapLineStyle(s string) (BorderStyle, bool) {
	switch asciiLower(s) {
	case "none":
		return BorderNone, true
	case "hidden":
		return BorderHidden, true
	case "solid":
		return BorderSolid, true
	case "dotted":
		return BorderDotted, true
	case "dashed":
		return BorderDashed, true
	case "double":
		return BorderDouble, true
	case "groove":
		return BorderGroove, true
	case "ridge":
		return BorderRidge, true
	case "inset":
		return BorderInset, true
	case "outset":
		return BorderOutset, true
	}
	return BorderNone, false
}

// gapLineWidth reads a line width: a keyword or a non-negative length, snapped
// as a border width.
func (c *gapCtx) lineWidth(s string) (float64, bool) {
	switch asciiLower(s) {
	case "thin":
		return snapBorder(1, c.dpr), true
	case "medium":
		return snapBorder(3, c.dpr), true
	case "thick":
		return snapBorder(5, c.dpr), true
	}
	l, ok := ParseLength(pxify(s, c.u, true))
	if !ok || l.Kind != LengthPx || l.Px < 0 {
		return 0, false
	}
	return snapBorder(l.Px, c.dpr), true
}

func (c *gapCtx) lineColor(s string) (Color, bool) {
	if asciiLower(s) == "currentcolor" {
		return c.cur, true
	}
	return cssColor(s, c.cur)
}

// gapRuleTriple is one <gap-rule>: width, style and colour.
type gapRuleTriple struct {
	w   float64
	s   BorderStyle
	col Color
}

// parseRuleTriple reads <line-width> || <line-style> || <color>.
func (c *gapCtx) parseRuleTriple(s string) (gapRuleTriple, bool) {
	t := gapRuleTriple{w: snapBorder(3, c.dpr), s: BorderNone, col: c.cur}
	var hw, hs, hc bool
	toks := fieldsTop(s)
	if len(toks) == 0 || len(toks) > 3 {
		return t, false
	}
	for _, tok := range toks {
		if st, ok := gapLineStyle(tok); ok && !hs {
			t.s, hs = st, true
		} else if w, ok := c.lineWidth(tok); ok && !hw {
			t.w, hw = w, true
		} else if col, ok := c.lineColor(tok); ok && !hc {
			t.col, hc = col, true
		} else {
			return t, false
		}
	}
	return t, true
}

// parseGapList reads a comma-separated list whose items are single values or
// repeat() notations, with one parse function per value. A repeat() holds its
// own comma-separated values; one is allowed to be an auto repeater.
func parseGapList[T any](text string, one func(string) (T, bool)) (gapList[T], bool) {
	var out gapList[T]
	text = trimSpace(text)
	if text == "" {
		return out, false
	}
	var cur *[]T = &out.lead
	for _, item := range splitTopCommas(text) {
		item = trimSpace(item)
		if item == "" {
			return gapList[T]{}, false
		}
		if len(item) > 7 && asciiLower(item[:7]) == "repeat(" && item[len(item)-1] == ')' {
			args := splitTopCommas(item[7 : len(item)-1])
			if len(args) < 2 {
				return gapList[T]{}, false
			}
			count := trimSpace(args[0])
			var vals []T
			for _, a := range args[1:] {
				v, ok := one(trimSpace(a))
				if !ok {
					return gapList[T]{}, false
				}
				vals = append(vals, v)
			}
			if asciiLower(count) == "auto" {
				if out.auto {
					return gapList[T]{}, false
				}
				out.auto = true
				out.rep = vals
				cur = &out.trail
				continue
			}
			n, err := strconv.Atoi(count)
			if err != nil || n < 1 {
				return gapList[T]{}, false
			}
			for k := 0; k < n && len(*cur) < maxGapList; k++ {
				*cur = append(*cur, vals...)
			}
			continue
		}
		if strings.Contains(item, "repeat(") {
			return gapList[T]{}, false
		}
		v, ok := one(item)
		if !ok {
			return gapList[T]{}, false
		}
		*cur = append(*cur, v)
	}
	return out, true
}

// parseInset reads an <inset-value>.
func (c *gapCtx) parseInset(s string) (gapInset, bool) {
	s = trimSpace(s)
	if asciiLower(s) == "overlap-join" {
		return gapInset{join: true}, true
	}
	l, ok := ParseLength(pxify(s, c.u, true))
	if !ok || !l.IsLengthPercentage() {
		return gapInset{}, false
	}
	return gapInset{l: l}, true
}

// newGapStyle returns the initial gap decoration.
func newGapStyle(cur Color) *gapStyle {
	g := &gapStyle{}
	for i := range g.axis {
		g.axis[i].curColor = cur
	}
	return g
}

// axesOf names the axes a property name applies to and the rest of the name
// after the axis prefix.
func gapAxesOf(name string) (axes []int, rest string, ok bool) {
	switch {
	case strings.HasPrefix(name, "column-rule"):
		return []int{gapCol}, name[len("column-rule"):], true
	case strings.HasPrefix(name, "row-rule"):
		return []int{gapRow}, name[len("row-rule"):], true
	case name == "rule" || strings.HasPrefix(name, "rule-"):
		return []int{gapCol, gapRow}, name[len("rule"):], true
	}
	return nil, "", false
}

var gapInitial = map[string]string{
	"": "medium none currentcolor", "-width": "medium", "-style": "none", "-color": "currentcolor",
	"-break": "normal", "-visibility-items": "normal", "-overlap": "row-over-column", "-inset": "0",
	"-inset-cap": "0", "-inset-junction": "0", "-inset-start": "0", "-inset-end": "0",
	"-inset-cap-start": "0", "-inset-cap-end": "0", "-inset-junction-start": "0", "-inset-junction-end": "0",
}

// apply sets the properties one declaration names; an invalid value leaves
// the style as it was.
func (g *gapStyle) apply(c *gapCtx, name, value string) {
	axes, rest, ok := gapAxesOf(name)
	if !ok {
		return
	}
	value = trimSpace(value)
	switch asciiLower(value) {
	case "initial", "unset", "revert", "revert-layer":
		init, ok := gapInitial[rest]
		if !ok {
			return
		}
		value = init
	case "inherit":
		return
	}
	switch rest {
	case "":
		list, ok := parseGapList(value, c.parseRuleTriple)
		if !ok {
			return
		}
		for _, a := range axes {
			ax := &g.axis[a]
			ax.width, ax.style, ax.color = splitTriples(list)
		}
	case "-width":
		l, ok := parseGapList(value, c.lineWidth)
		if !ok {
			return
		}
		for _, a := range axes {
			g.axis[a].width = l
		}
	case "-style":
		l, ok := parseGapList(value, func(s string) (BorderStyle, bool) { return gapLineStyle(s) })
		if !ok {
			return
		}
		for _, a := range axes {
			g.axis[a].style = l
		}
	case "-color":
		l, ok := parseGapList(value, c.lineColor)
		if !ok {
			return
		}
		for _, a := range axes {
			g.axis[a].color = l
		}
	case "-break":
		var v uint8
		switch asciiLower(value) {
		case "normal":
			v = gapBreakNormal
		case "none":
			v = gapBreakNone
		case "intersection":
			v = gapBreakIntersection
		default:
			return
		}
		for _, a := range axes {
			g.axis[a].brk = v
		}
	case "-visibility-items":
		var v uint8
		switch asciiLower(value) {
		case "normal":
			v = gapVisNormal
		case "all":
			v = gapVisAll
		case "around":
			v = gapVisAround
		case "between":
			v = gapVisBetween
		default:
			return
		}
		for _, a := range axes {
			g.axis[a].vis = v
		}
	case "-overlap":
		switch asciiLower(value) {
		case "row-over-column":
			g.columnOverRow = false
		case "column-over-row":
			g.columnOverRow = true
		}
	default:
		g.applyInset(c, axes, rest, value)
	}
}

// splitTriples turns a list of <gap-rule> values into the width, style and
// colour lists the longhands hold.
func splitTriples(l gapList[gapRuleTriple]) (gapList[float64], gapList[BorderStyle], gapList[Color]) {
	var w gapList[float64]
	var s gapList[BorderStyle]
	var c gapList[Color]
	w.auto, s.auto, c.auto = l.auto, l.auto, l.auto
	for _, t := range l.lead {
		w.lead, s.lead, c.lead = append(w.lead, t.w), append(s.lead, t.s), append(c.lead, t.col)
	}
	for _, t := range l.rep {
		w.rep, s.rep, c.rep = append(w.rep, t.w), append(s.rep, t.s), append(c.rep, t.col)
	}
	for _, t := range l.trail {
		w.trail, s.trail, c.trail = append(w.trail, t.w), append(s.trail, t.s), append(c.trail, t.col)
	}
	return w, s, c
}

// applyInset handles the -inset longhands and shorthands (CSS Gap Decorations
// 1 section 3.3). rest starts with "-inset".
func (g *gapStyle) applyInset(c *gapCtx, axes []int, rest, value string) {
	if !strings.HasPrefix(rest, "-inset") {
		return
	}
	kind := rest[len("-inset"):]
	vals := func(max int) ([]gapInset, bool) {
		toks := fieldsTop(value)
		if len(toks) == 0 || len(toks) > max {
			return nil, false
		}
		out := make([]gapInset, len(toks))
		for i, t := range toks {
			v, ok := c.parseInset(t)
			if !ok {
				return nil, false
			}
			out[i] = v
		}
		return out, true
	}
	set := func(idx ...int) func(v gapInset) {
		return func(v gapInset) {
			for _, a := range axes {
				for _, i := range idx {
					g.axis[a].inset[i] = v
				}
			}
		}
	}
	switch kind {
	case "-cap-start":
		if v, ok := vals(1); ok {
			set(insetCapStart)(v[0])
		}
	case "-cap-end":
		if v, ok := vals(1); ok {
			set(insetCapEnd)(v[0])
		}
	case "-junction-start":
		if v, ok := vals(1); ok {
			set(insetJunctionStart)(v[0])
		}
	case "-junction-end":
		if v, ok := vals(1); ok {
			set(insetJunctionEnd)(v[0])
		}
	case "-start":
		if v, ok := vals(1); ok {
			set(insetCapStart, insetJunctionStart)(v[0])
		}
	case "-end":
		if v, ok := vals(1); ok {
			set(insetCapEnd, insetJunctionEnd)(v[0])
		}
	case "-cap", "-junction":
		v, ok := vals(2)
		if !ok {
			return
		}
		s, e := insetCapStart, insetCapEnd
		if kind == "-junction" {
			s, e = insetJunctionStart, insetJunctionEnd
		}
		set(s)(v[0])
		if len(v) == 2 {
			set(e)(v[1])
		} else {
			set(e)(v[0])
		}
	case "":
		// cap-start cap-end? [/ junction-start junction-end?]?
		capText, juncText := value, ""
		hasJunc := false
		if k := strings.IndexByte(value, '/'); k >= 0 {
			capText, juncText, hasJunc = value[:k], value[k+1:], true
		}
		parse := func(t string) ([]gapInset, bool) {
			toks := fieldsTop(trimSpace(t))
			if len(toks) == 0 || len(toks) > 2 {
				return nil, false
			}
			out := make([]gapInset, len(toks))
			for i, tk := range toks {
				v, ok := c.parseInset(tk)
				if !ok {
					return nil, false
				}
				out[i] = v
			}
			return out, true
		}
		cv, ok := parse(capText)
		if !ok {
			return
		}
		jv := cv
		if hasJunc {
			if jv, ok = parse(juncText); !ok {
				return
			}
		}
		end := func(v []gapInset) gapInset {
			if len(v) == 2 {
				return v[1]
			}
			return v[0]
		}
		set(insetCapStart)(cv[0])
		set(insetCapEnd)(end(cv))
		set(insetJunctionStart)(jv[0])
		set(insetJunctionEnd)(end(jv))
	}
}

// fixGapDecorations reads the gap decoration properties of the element into
// its style (CSS Gap Decorations 1). The style keeps no decoration when the
// element declares none.
func fixGapDecorations(st *Style, rules []gapRule, n onehtml.Node, u unitCtx, dpr float64) {
	st.gap = nil
	ds := gapDeclsOf(rules, n)
	if len(ds) == 0 {
		return
	}
	c := &gapCtx{u: u, cur: st.Color, dpr: dpr}
	g := newGapStyle(st.Color)
	for _, d := range ds {
		g.apply(c, d.name, stripImportant(d.value))
	}
	for i := range g.axis {
		a := &g.axis[i]
		a.hasInsets = false
		for _, in := range a.inset {
			if in.join || in.l.Kind != LengthPx || in.l.Px != 0 {
				a.hasInsets = true
			}
		}
	}
	if g.axis[gapCol].visible() || g.axis[gapRow].visible() {
		st.gap = g
	}
}
