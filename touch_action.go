package onerender

// touchActionText returns the resolved form of a touch-action value (Pointer
// Events 3, the touch-action property): auto | none | manipulation, or
// pan-x/pan-left/pan-right, pan-y/pan-up/pan-down and pinch-zoom in that
// order, each group at most once. A value that does not fit the grammar is a
// dropped declaration, so the initial auto stands; the component order of a
// valid one is made canonical, as browsers serialize it.
func touchActionText(v string) string {
	toks := splitTokens(v)
	if len(toks) == 0 || len(toks) > 3 {
		return "auto"
	}
	if len(toks) == 1 {
		switch t := asciiLower(toks[0]); t {
		case "auto", "none", "manipulation":
			return t
		}
	}
	var x, y string
	pinch := false
	for _, t := range toks {
		switch t = asciiLower(t); t {
		case "pan-x", "pan-left", "pan-right":
			if x != "" {
				return "auto"
			}
			x = t
		case "pan-y", "pan-up", "pan-down":
			if y != "" {
				return "auto"
			}
			y = t
		case "pinch-zoom":
			if pinch {
				return "auto"
			}
			pinch = true
		default:
			return "auto"
		}
	}
	out := x
	if y != "" {
		if out != "" {
			out += " "
		}
		out += y
	}
	if pinch {
		if out != "" {
			out += " "
		}
		out += "pinch-zoom"
	}
	return out
}
