package onerender

import (
	"math"
	"strconv"
	"strings"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onehtml/css"
)

// The SVG renderer is handed markup and reads the plain grammar of SVG
// attributes: it knows nothing of custom properties or math functions, and of
// colours only hex, names, rgb() and hsl(). What the page's cascade computed
// is written in that grammar here.

// svgPresentationAttr reports whether an attribute stands for the CSS property
// of the same name (SVG 2 section 6.6). The transform attribute has a grammar
// of its own and is handled with the transform property.
func svgPresentationAttr(name string) bool {
	switch name {
	case "alignment-baseline", "baseline-shift", "clip-path", "clip-rule", "color", "direction", "display",
		"dominant-baseline", "fill", "fill-opacity", "fill-rule", "filter", "flood-color", "flood-opacity",
		"font-family", "font-size", "font-stretch", "font-style", "font-variant", "font-weight",
		"letter-spacing", "lighting-color", "marker-end", "marker-mid", "marker-start", "mask", "opacity",
		"overflow", "paint-order", "stop-color", "stop-opacity", "stroke", "stroke-dasharray",
		"stroke-dashoffset", "stroke-linecap", "stroke-linejoin", "stroke-miterlimit", "stroke-opacity",
		"stroke-width", "text-anchor", "text-decoration", "unicode-bidi", "vector-effect", "visibility",
		"white-space", "word-spacing", "writing-mode":
		return true
	}
	return false
}

// svgColorProp reports whether a property's value is a colour or a paint.
func svgColorProp(name string) bool {
	switch name {
	case "fill", "stroke", "color", "stop-color", "flood-color", "lighting-color":
		return true
	}
	return false
}

// svgNeedsCascade reports whether an attribute value says something only CSS
// can read: a var() reference, a math function or, for a colour, a colour
// function or a system colour the SVG renderer does not have.
func svgNeedsCascade(name, v string) bool {
	if strings.IndexByte(v, '(') < 0 {
		return svgColorProp(name) && svgSystemColor(asciiLower(trimSpace(v)))
	}
	l := asciiLower(v)
	if strings.Contains(l, "var(") || hasMathFunc(l) {
		return true
	}
	return svgColorProp(name) && svgModernColor(l)
}

func hasMathFunc(v string) bool {
	return strings.Contains(v, "calc(") || strings.Contains(v, "min(") || strings.Contains(v, "max(") || strings.Contains(v, "clamp(")
}

// svgModernColor reports whether a lower-cased colour value uses a function
// the SVG renderer cannot read.
func svgModernColor(v string) bool {
	for _, f := range [...]string{"oklch(", "oklab(", "lab(", "lch(", "hwb(", "color(", "color-mix(", "light-dark(", "contrast-color(", "device-cmyk(", "(from ", "none", "calc("} {
		if strings.Contains(v, f) {
			return strings.IndexByte(v, '(') >= 0
		}
	}
	return false
}

// svgSystemColor reports whether a lower-cased value is a system colour
// keyword, current or deprecated (CSS Color 4 section 6.2 and appendix A).
func svgSystemColor(v string) bool {
	if _, ok := forcedPalette[v]; ok {
		return true
	}
	switch v {
	case "mark", "marktext", "activeborder", "activecaption", "appworkspace", "background", "buttonhighlight", "buttonshadow",
		"captiontext", "inactiveborder", "inactivecaption", "inactivecaptiontext", "infobackground", "infotext",
		"menu", "menutext", "scrollbar", "threeddarkshadow", "threedface", "threedhighlight", "threedlightshadow",
		"threedshadow", "window", "windowframe", "windowtext":
		return true
	}
	return false
}

// svgMixesCurrentColor reports whether a colour is computed from currentcolor
// inside a function. Such a value is inherited as written and resolved against
// the colour of the element that uses it (CSS Color 5 section 3), which the
// renderer cannot do.
func svgMixesCurrentColor(v string) bool {
	return strings.IndexByte(v, '(') >= 0 && strings.Contains(asciiLower(v), "currentcolor") && !hasPrefix(asciiLower(v), "url(")
}

// svgValue writes the computed value v of a property of an SVG element in the
// grammar the SVG renderer reads.
func (p *Page) svgValue(cs *onehtml.ComputedStyle, name, v string) string {
	if !svgColorProp(name) {
		return p.svgResolveMath(cs, v)
	}
	// A paint may name a paint server and then a fallback colour (SVG 2
	// section 13.2).
	server := ""
	if len(v) > 4 && asciiLower(v[:4]) == "url(" {
		i := strings.IndexByte(v, ')')
		if i < 0 || i+1 == len(v) {
			return v
		}
		server, v = v[:i+1]+" ", trimSpace(v[i+1:])
	}
	if l := asciiLower(v); !svgModernColor(l) && !svgSystemColor(l) {
		return server + v
	}
	if svgMixesCurrentColor(v) {
		// The colour parser reads currentcolor only where it is the whole value.
		if color := trimSpace(cs.Get("color")); color != "" {
			for i := strings.Index(asciiLower(v), "currentcolor"); i >= 0 && len(v) < 4096; i = strings.Index(asciiLower(v), "currentcolor") {
				v = v[:i] + color + v[i+len("currentcolor"):]
			}
		}
	}
	c, ok := cssColor(v, parseColor(cs.Get("color")))
	if !ok {
		return server + v
	}
	byt := func(x float32) string { return strconv.Itoa(int(math.Round(float64(max(0, min(1, x))) * 255))) }
	return server + "rgba(" + byt(c.R) + "," + byt(c.G) + "," + byt(c.B) + "," + strconv.FormatFloat(float64(max(0, min(1, c.A))), 'g', 4, 32) + ")"
}

// svgSubstitute replaces the var() references of an attribute value with the
// element's custom properties; "" when one cannot be replaced.
func svgSubstitute(cs *onehtml.ComputedStyle, v string) string {
	if !strings.Contains(asciiLower(v), "var(") {
		return v
	}
	custom := map[string]string{}
	// Only the properties the value names: computed custom properties have
	// no references left in them.
	for i := 0; i+2 < len(v) && len(custom) < 64; i++ {
		if v[i] != '-' || v[i+1] != '-' {
			continue
		}
		j := i + 2
		for j < len(v) && v[j] != ')' && v[j] != ',' && !isSpaceByte(v[j]) {
			j++
		}
		if s := cs.Get(v[i:j]); s != "" {
			custom[v[i:j]] = s
		}
		i = j - 1
	}
	s, err := css.SubstituteVars(v, custom)
	if err != nil {
		return ""
	}
	return s
}

// svgGeometryValue resolves a geometry attribute that uses var() or a math
// function to what the SVG renderer reads; "" when it is invalid, which
// leaves the element as if the attribute were absent. A number without a unit
// that var() substituted is invalid, as in browsers.
func (p *Page) svgGeometryValue(id NodeID, cs *onehtml.ComputedStyle, name, v string, u unitCtx) string {
	v = svgSubstitute(cs, v)
	v = trimSpace(v)
	if hasMathFunc(asciiLower(v)) {
		// Percentages are of the nearest viewport (SVG 2 section 8.9).
		basis := 0.0
		_, _, vw, vh, ok := svgViewBox(p.tree, id)
		if ok {
			switch name {
			case "x", "width", "cx", "rx":
				basis = vw
			case "y", "height", "cy", "ry":
				basis = vh
			default:
				basis = math.Sqrt((float64(vw*vw) + float64(vh*vh)) / 2)
			}
		}
		m, ok := evalMathPct(v, u, basis, ok)
		if !ok || m.dim != dimLength {
			return ""
		}
		return strconv.FormatFloat(m.v, 'g', -1, 64)
	}
	if n, ok := parseNum(v); ok && n != 0 {
		return ""
	}
	return pxify(v, u, false)
}
