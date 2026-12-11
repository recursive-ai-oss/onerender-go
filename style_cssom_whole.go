package onerender

// The cascade hands text-box, position-try, offset and mask-border over as
// whole shorthands and leaves their longhands at the initial values, so
// reading a longhand through the CSSOM (CSSOM section 9: the resolved value is
// the computed value) expands the shorthand that was declared last.

// wholeInitial is the computed value of each longhand a whole shorthand sets.
var wholeInitial = map[string]string{
	"text-box-trim": "none", "text-box-edge": "auto",
	"position-try-order": "normal", "position-try-fallbacks": "none",
	"offset-position": "normal", "offset-path": "none", "offset-distance": "0", "offset-rotate": "auto", "offset-anchor": "auto",
	"mask-border-source": "none", "mask-border-slice": "0", "mask-border-width": "auto", "mask-border-outset": "0",
	"mask-border-repeat": "stretch", "mask-border-mode": "alpha",
}

// wholeShorthandOfLonghand names the shorthand declared whole that sets a
// longhand, or "".
func wholeShorthandOfLonghand(name string) string {
	switch {
	case hasPrefix(name, "mask-border-"):
		if _, ok := wholeInitial[name]; ok {
			return "mask-border"
		}
		return ""
	}
	if _, ok := wholeInitial[name]; !ok {
		return ""
	}
	return orderedShorthandOf(name)
}

// expandMaskBorder splits the mask-border shorthand (CSS Masking 1 section
// 7.1): <source> || <slice> [/ <width>? [/ <outset>]?]? || <repeat> || <mode>.
// A malformed value names no longhand.
func expandMaskBorder(v string) map[string]string {
	out := map[string]string{}
	// Slashes are tokens of their own outside parentheses and quotes.
	var toks []string
	for _, w := range fieldsTop(trimSpace(v)) {
		for len(w) > 0 {
			i := -1
			depth := 0
			for j := 0; j < len(w); j++ {
				switch w[j] {
				case '(':
					depth++
				case ')':
					depth--
				case '/':
					if depth == 0 && i < 0 {
						i = j
					}
				}
			}
			if i < 0 {
				toks = append(toks, w)
				break
			}
			if i > 0 {
				toks = append(toks, w[:i])
			}
			toks = append(toks, "/")
			w = w[i+1:]
		}
	}
	var slice, width, outset, repeat []string
	phase := 0
	for _, t := range toks {
		lt := asciiLower(t)
		switch {
		case t == "/":
			phase++
			if phase > 2 {
				return map[string]string{}
			}
		case lt == "luminance" || lt == "alpha":
			out["mask-border-mode"] = lt
		case lt == "stretch" || lt == "repeat" || lt == "round" || lt == "space":
			repeat = append(repeat, lt)
		case lt == "none" || indexOf(t, "(") > 0 && !hasPrefix(lt, "calc(") && !hasPrefix(lt, "min(") && !hasPrefix(lt, "max(") && !hasPrefix(lt, "clamp("):
			out["mask-border-source"] = t
		case phase == 0:
			slice = append(slice, lt)
		case phase == 1:
			width = append(width, lt)
		default:
			outset = append(outset, lt)
		}
	}
	if len(slice) > 0 {
		out["mask-border-slice"] = joinSpace(slice)
	}
	if len(width) > 0 {
		out["mask-border-width"] = joinSpace(width)
	}
	if len(outset) > 0 {
		out["mask-border-outset"] = joinSpace(outset)
	}
	if len(repeat) > 0 {
		out["mask-border-repeat"] = joinSpace(repeat)
	}
	return out
}

// wholeLonghand returns the value a whole shorthand declared on n gives the
// longhand name, replaying the declarations in order so that a longhand
// written after the shorthand keeps the cascade's value (ok false). A
// longhand the shorthand leaves out gets its initial value.
func (p *Page) wholeLonghand(id NodeID, name string) (string, bool) {
	sh := wholeShorthandOfLonghand(name)
	if sh == "" || p.styles == nil {
		return "", false
	}
	n := p.DOMNode(id)
	if !n.Valid() {
		return "", false
	}
	var set bool
	var val string
	for _, d := range declaredWhere(p.styles, n, func(x string) bool { return x == sh || x == name }) {
		if d.name == name {
			set = false
			continue
		}
		if cssWideKeyword(d.value) {
			set = false // the cascade's longhands carry what the keyword meant
			continue
		}
		var m map[string]string
		switch sh {
		case "offset":
			m = expandOffset(d.value)
		case "text-box":
			m = map[string]string{}
			m["text-box-trim"], m["text-box-edge"] = parseTextBox(d.value)
		case "position-try":
			m = map[string]string{}
			m["position-try-order"], m["position-try-fallbacks"] = splitTryShorthand(d.value)
		case "mask-border":
			m = expandMaskBorder(d.value)
		}
		if sh == "offset" && len(m) == 0 {
			continue // a malformed value is dropped
		}
		set = true
		val = m[name]
		if val == "" {
			val = wholeInitial[name]
		}
	}
	return val, set
}
