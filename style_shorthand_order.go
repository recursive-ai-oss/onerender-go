package onerender

import "recursiveai.org/go/onehtml"

// Shorthands the cascade hands over whole, with their longhands left as the
// cascade computed them. The cascade does not say which of a shorthand and a
// longhand in one rule or style attribute came last, so the declarations are
// read again in order: the later one wins (CSS Cascade 4 section 6.4).
var wholeShorthandLonghands = map[string][]string{
	"offset":       {"offset-position", "offset-path", "offset-distance", "offset-rotate", "offset-anchor"},
	"text-box":     {"text-box-trim", "text-box-edge"},
	"position-try": {"position-try-order", "position-try-fallbacks"},
}

// orderedLonghand returns the shorthand a longhand of wholeShorthandLonghands
// belongs to, or "".
func orderedShorthandOf(name string) string {
	for sh, ls := range wholeShorthandLonghands {
		if name == sh {
			return sh
		}
		for _, l := range ls {
			if l == name {
				return sh
			}
		}
	}
	return ""
}

// hasWholeShorthand reports whether the element declares one of them.
func hasWholeShorthand(get func(string) string) bool {
	return get("offset") != "" || get("text-box") != "" || get("position-try") != "" || get("text-emphasis") != ""
}

// orderedGet wraps get for an element that declares one of the shorthands:
// the declarations are replayed in order, the shorthand reads as empty, and
// each longhand a shorthand set last reads as the value the shorthand gives
// it (empty for a part it leaves out, which is the initial value). A longhand
// written after the shorthand keeps the cascade's own computed value.
// Elements that declare none of the shorthands pay one lookup each.
func orderedGet(get func(string) string, styles *onehtml.Styles, n onehtml.Node) func(string) string {
	if styles == nil || !n.Valid() || get("offset") == "" && get("text-box") == "" && get("position-try") == "" {
		return get
	}
	decls := declaredWhere(styles, n, func(x string) bool { return orderedShorthandOf(x) != "" })
	fromShorthand := map[string]string{}
	for _, d := range decls {
		ls, isShort := wholeShorthandLonghands[d.name]
		if !isShort {
			delete(fromShorthand, d.name)
			continue
		}
		for _, l := range ls {
			fromShorthand[l] = ""
		}
		if cssWideKeyword(d.value) {
			// The cascade's longhands carry what the keyword meant.
			for _, l := range ls {
				delete(fromShorthand, l)
			}
			continue
		}
		switch d.name {
		case "offset":
			for k, v := range expandOffset(d.value) {
				fromShorthand[k] = v
			}
		case "text-box":
			fromShorthand["text-box-trim"], fromShorthand["text-box-edge"] = parseTextBox(d.value)
		case "position-try":
			fromShorthand["position-try-order"], fromShorthand["position-try-fallbacks"] = splitTryShorthand(d.value)
		}
	}
	return func(name string) string {
		if _, isShort := wholeShorthandLonghands[name]; isShort {
			return ""
		}
		if v, ok := fromShorthand[name]; ok {
			return v
		}
		return get(name)
	}
}

// orderKey appends the order of the declarations of the shorthands above (and
// text-emphasis) to a style class key: the class key lists properties in the
// cascade's table order, which loses the order these need.
func orderKey(kb []byte, get func(string) string, styles *onehtml.Styles, n onehtml.Node) []byte {
	if styles == nil || !hasWholeShorthand(get) {
		return kb
	}
	for _, d := range declaredWhere(styles, n, func(x string) bool { return orderedShorthandOf(x) != "" || hasPrefix(x, "text-emphasis") }) {
		kb = append(kb, 4)
		kb = append(kb, d.name...)
	}
	return kb
}
