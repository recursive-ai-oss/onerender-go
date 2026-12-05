package onerender

import (
	"sort"
	"strings"

	"recursiveai.org/go/onehtml"
)

// Custom properties in keyframes (CSS Properties and Values API 1 section 5,
// CSS Animations 1 section 3): a registered custom property interpolates by
// its syntax, and the properties whose declarations read it with var() are
// computed again from the animated value, because the cascade hands over
// computed values with var() already replaced. The cascade reports keyframe
// values of registered properties only, so an unregistered one (which would
// animate discretely) is not seen.

// customProxies maps each registered custom property with a single
// interpolable syntax to a property whose values interpolate the same way.
func customProxies(styles *onehtml.Styles) map[string]string {
	var out map[string]string
	for _, r := range styles.Registrations() {
		var proxy string
		switch strings.TrimSpace(r.Syntax) {
		case "<length>", "<length-percentage>", "<percentage>":
			proxy = "margin-left"
		case "<number>":
			proxy = "line-height-number"
		case "<integer>":
			proxy = "z-index"
		case "<color>":
			proxy = "background-color"
		default:
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[r.Name] = proxy
	}
	return out
}

// isCustomName reports whether a property name is a custom property.
func isCustomName(name string) bool { return len(name) > 2 && name[0] == '-' && name[1] == '-' }

// varDecls returns the declarations that decide the element's properties and
// read a custom property with var(), by property name: the winning
// declaration of each, as written. Shorthands are not followed.
func (e *animEngine) varDecls(an *animNode) map[string]string {
	if an.varDone {
		return an.varText
	}
	an.varDone = true
	if an.pseudo != "" || an.cs == nil || e.p.styles == nil {
		return nil
	}
	n := e.p.DOMNode(an.id)
	if !n.Valid() {
		return nil
	}
	for _, r := range e.p.styles.MatchedRules(n) {
		for _, d := range r.Declarations {
			if isCustomName(d.Name) || !strings.Contains(d.Value, "var(") {
				continue
			}
			if src, ok := an.cs.Source(d.Name); !ok || src.Kind != onehtml.SourceSheet || src.Selector != r.Selector || src.Sheet != r.Sheet {
				continue
			}
			if an.varText == nil {
				an.varText = map[string]string{}
			}
			an.varText[d.Name] = d.Value
		}
	}
	return an.varText
}

// customDep is the value of a property that reads an animated custom
// property, at the page time.
func (e *animEngine) customDep(an *animNode, prop string, now float64) (string, bool) {
	if !an.customAnim() {
		return "", false
	}
	text, ok := e.varDecls(an)[prop]
	if !ok {
		return "", false
	}
	used := false
	val := func(name string) (string, bool) {
		if v, ok := e.evalProp(an, name, now); ok {
			used = true
			return v, true
		}
		if v := an.cs.Get(name); v != "" {
			return v, true
		}
		return "", false
	}
	out, ok := substituteVars(text, val, 0)
	if !ok || !used {
		return "", false
	}
	var c animCtx
	if len(an.anims) > 0 {
		c = an.anims[0].ctx
	} else {
		c = e.ctxFor(an.id, an.base, an.cs)
	}
	return normalizeValue(prop, out, c), true
}

// customAnim reports whether an animation of the node sets a custom property.
func (an *animNode) customAnim() bool {
	for _, a := range an.anims {
		for _, p := range a.props {
			if isCustomName(p) {
				return true
			}
		}
	}
	return false
}

// customDeps lists the properties that read the node's custom properties, in
// name order.
func (e *animEngine) customDeps(an *animNode) []string {
	if !an.customAnim() {
		return nil
	}
	m := e.varDecls(an)
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

const (
	maxVarSubs = 64
	maxVarText = 1 << 14
)

// substituteVars replaces var(--name, fallback) in a declaration's text with
// the value of the custom property, or its fallback. It reports false when a
// reference has neither or the text is too deep or long.
func substituteVars(text string, val func(string) (string, bool), depth int) (string, bool) {
	if depth > 4 {
		return "", false
	}
	var sb strings.Builder
	subs := 0
	for {
		i := strings.Index(text, "var(")
		if i < 0 {
			sb.WriteString(text)
			break
		}
		sb.WriteString(text[:i])
		rest := text[i+4:]
		d, end, comma := 1, -1, -1
		for j := 0; j < len(rest) && end < 0; j++ {
			switch rest[j] {
			case '(':
				d++
			case ')':
				d--
				if d == 0 {
					end = j
				}
			case ',':
				if d == 1 && comma < 0 {
					comma = j
				}
			}
		}
		if end < 0 || subs >= maxVarSubs {
			return "", false
		}
		subs++
		name, fb := trimSpace(rest[:end]), ""
		hasFB := false
		if comma >= 0 {
			name, fb, hasFB = trimSpace(rest[:comma]), trimSpace(rest[comma+1:end]), true
		}
		v, ok := val(name)
		if !ok {
			if !hasFB {
				return "", false
			}
			if v, ok = substituteVars(fb, val, depth+1); !ok {
				return "", false
			}
		}
		sb.WriteString(v)
		text = rest[end+1:]
		if sb.Len() > maxVarText {
			return "", false
		}
	}
	return trimSpace(sb.String()), true
}
