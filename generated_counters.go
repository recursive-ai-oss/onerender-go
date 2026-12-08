package onerender

import "strconv"

// Counter styles (CSS Counter Styles 3): the predefined styles list markers
// and counter() use. Most are defined by @counter-style rules in
// generated_predefined.go; the bullets and disclosure marks are written
// here.

type additiveTerm struct {
	w int
	s string
}

// symbolStyleText is what counter() writes for the bullet styles; markers in
// these styles are drawn as shapes by the painter.
func isSymbolStyle(name string) bool {
	switch name {
	case "disc", "circle", "square", "disclosure-open", "disclosure-closed":
		return true
	}
	return false
}

// counterValueText writes a counter value in a predefined style, falling back
// to decimal outside the style's range or for unknown styles (CSS Counter
// Styles 3 section 2: fallback). ok is false for the style none. Styles the
// document defines with @counter-style go through [counterStyleSet.text].
func counterValueText(n int, style string) (text string, ok bool) {
	style = asciiLower(style)
	if style == "none" {
		return "", false
	}
	if t, ok := symbolRepr(n, style); ok && isSymbolStyle(style) {
		return t, true
	}
	if b := builtinCounterStyles(); b.lookup(style) != nil {
		return b.textDepth(n, style, 0)
	}
	return decimalText(n), true
}

// symbolRepr writes n in the bullet styles, and in decimal, which a style
// extending a cycle or an unknown name ends in. ok is false for any other
// style.
func symbolRepr(n int, style string) (text string, ok bool) {
	switch style {
	case "disc":
		return "\u2022", true
	case "circle":
		return "\u25E6", true
	case "square":
		return "\u25AA", true
	case "disclosure-open":
		return "\u25BE", true
	case "disclosure-closed":
		return "\u25B8", true
	case "decimal":
		return decimalText(n), true
	}
	return "", false
}

func decimalText(n int) string { return strconv.Itoa(n) }

// markerSuffix is what follows the counter in a list marker of a style that
// sets no suffix of its own.
func markerSuffix(style string) string {
	if isSymbolStyle(style) {
		// Bullets and disclosure triangles are followed by one space (CSS
		// Counter Styles 3 section 6.3).
		return " "
	}
	return ". "
}
