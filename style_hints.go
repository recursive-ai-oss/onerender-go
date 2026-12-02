package onerender

import (
	"recursiveai.org/go/onehtml"
)

// Presentational attributes that HTML maps to style (HTML Standard section
// 15, "Rendering"): cellspacing, cellpadding and border on tables, height on
// rows, width on columns, margins on body, and hspace, vspace and border on
// images. The cascade leaves these out, so they are applied to the computed
// style here, below anything the author's style sheets declare: a hint
// applies only when no author rule or style attribute sets the property.

// hintNonNeg parses an HTML non-negative integer: digits, optionally
// followed by anything that is not a digit (the legacy rules are lenient).
func hintNonNeg(s string) (int, bool) {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\f' || s[i] == '\r') {
		i++
	}
	n, digits := 0, 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		if n < 1<<24 {
			n = n*10 + int(s[i]-'0')
		}
		digits++
		i++
	}
	if digits == 0 {
		return 0, false
	}
	return n, true
}

// hintLength parses a legacy dimension: digits with an optional fraction;
// ok is false for anything else, percentages included (isPct reports those).
func hintDimension(s string) (v float64, isPct, ok bool) {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\f' || s[i] == '\r') {
		i++
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		v = v*10 + float64(s[i]-'0')
		i++
	}
	if i == start {
		return 0, false, false
	}
	if i < len(s) && s[i] == '.' {
		i++
		f := 0.1
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			v += f * float64(s[i]-'0')
			f /= 10
			i++
		}
	}
	return v, i < len(s) && s[i] == '%', true
}

// authorSets reports whether an author rule or the style attribute declares
// any property for which match returns true.
func authorSets(styles *onehtml.Styles, n onehtml.Node, match func(prop string) bool) bool {
	for _, r := range styles.MatchedRules(n) {
		if r.Origin == onehtml.OriginUserAgent {
			continue
		}
		for _, d := range r.Declarations {
			if match(asciiLower(d.Name)) {
				return true
			}
		}
	}
	if a, has := n.Attribute("style"); has {
		for _, d := range splitDeclarations(a.Value()) {
			if match(d.name) {
				return true
			}
		}
	}
	return false
}

func propIs(names ...string) func(string) bool {
	return func(p string) bool {
		for _, n := range names {
			if p == n {
				return true
			}
		}
		return false
	}
}

func propPrefix(prefix string, except ...string) func(string) bool {
	return func(p string) bool {
		if !hasPrefix(p, prefix) {
			return false
		}
		for _, e := range except {
			if p == e {
				return false
			}
		}
		return true
	}
}

var hintGray = Color{128.0 / 255, 128.0 / 255, 128.0 / 255, 1}

func setBorderAll(st *Style, w float64, style BorderStyle, c *Color) {
	for i := 0; i < 4; i++ {
		st.BorderWidth[i] = w
		st.BorderStyle[i] = style
		if c != nil {
			st.BorderColor[i] = *c
		}
	}
}

// tableAncestor returns the table element a cell, row or group belongs to.
func tableAncestor(n onehtml.Node) (onehtml.Node, bool) {
	p := n.Parent()
	for i := 0; i < 4 && p.Valid(); i++ {
		if p.Is("table") {
			return p, true
		}
		p = p.Parent()
	}
	return onehtml.Node{}, false
}

// hintBorderAttr reads a table's border attribute: whether it sets a border
// and its width in px. An empty or malformed value means 1 (observed in
// browsers).
func hintBorderAttr(t onehtml.Node) (w int, present bool) {
	v, has := t.Get("border")
	if !has {
		return 0, false
	}
	if n, ok := hintNonNeg(v); ok {
		return n, true
	}
	return 1, true
}

// applyHints applies the presentational attributes of an element.
func applyHints(st *Style, n onehtml.Node, styles *onehtml.Styles, dpr float64) {
	switch name := n.Name(); name {
	case "table":
		if v, ok := n.Get("cellspacing"); ok {
			if px, isPct, ok := hintDimension(v); ok && !isPct && !authorSets(styles, n, propIs("border-spacing")) {
				st.Table.SpacingH, st.Table.SpacingV = px, px
			}
		}
		if w, ok := hintBorderAttr(n); ok && !authorSets(styles, n, propPrefix("border", "border-spacing", "border-collapse", "border-image")) {
			setBorderAll(st, snapBorder(float64(w), dpr), BorderOutset, &hintGray)
		}
	case "td", "th":
		t, ok := tableAncestor(n)
		if !ok {
			return
		}
		if v, ok := t.Get("cellpadding"); ok {
			if px, isPct, ok := hintDimension(v); ok && !authorSets(styles, n, propPrefix("padding")) {
				l := PxLength(px)
				if isPct {
					l = PercentLength(px)
				}
				for i := range st.Padding {
					st.Padding[i] = l
				}
			}
		}
		if w, ok := hintBorderAttr(t); ok && !authorSets(styles, n, propPrefix("border", "border-spacing", "border-collapse", "border-image")) {
			if w == 0 {
				setBorderAll(st, 0, BorderNone, nil)
			} else {
				setBorderAll(st, snapBorder(1, dpr), BorderInset, &hintGray)
			}
		}
	case "tr", "tbody", "thead", "tfoot":
		if v, ok := n.Get("height"); ok && !authorSets(styles, n, propIs("height")) {
			if px, isPct, ok := hintDimension(v); ok {
				st.Height = PxLength(px)
				if isPct {
					st.Height = PercentLength(px)
				}
			}
		}
	case "col", "colgroup":
		if v, ok := n.Get("width"); ok && !authorSets(styles, n, propIs("width")) {
			if px, isPct, ok := hintDimension(v); ok {
				st.Width = PxLength(px)
				if isPct {
					st.Width = PercentLength(px)
				}
			}
		}
	case "body":
		if authorSets(styles, n, propPrefix("margin")) {
			return
		}
		for a := range n.Attrs() {
			v, ok := hintNonNeg(a.Value())
			if !ok {
				continue
			}
			px := PxLength(float64(v))
			switch asciiLower(a.Name()) {
			case "leftmargin":
				st.Margin[Left] = px
			case "rightmargin":
				st.Margin[Right] = px
			case "topmargin":
				st.Margin[Top] = px
			case "bottommargin":
				st.Margin[Bottom] = px
			case "marginwidth":
				st.Margin[Left], st.Margin[Right] = px, px
			case "marginheight":
				st.Margin[Top], st.Margin[Bottom] = px, px
			}
		}
	case "img":
		if v, ok := n.Get("hspace"); ok && !authorSets(styles, n, propPrefix("margin")) {
			if px, _, ok := hintDimension(v); ok {
				st.Margin[Left], st.Margin[Right] = PxLength(px), PxLength(px)
			}
		}
		if v, ok := n.Get("vspace"); ok && !authorSets(styles, n, propPrefix("margin")) {
			if px, _, ok := hintDimension(v); ok {
				st.Margin[Top], st.Margin[Bottom] = PxLength(px), PxLength(px)
			}
		}
		if v, ok := n.Get("border"); ok && !authorSets(styles, n, propPrefix("border")) {
			if b, ok := hintNonNeg(v); ok && b > 0 {
				setBorderAll(st, snapBorder(float64(b), dpr), BorderSolid, &st.Color)
			}
		}
	}
}
