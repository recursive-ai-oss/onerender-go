package onerender

import (
	"math"
	"unicode/utf8"
)

// The colour input (HTML Standard section 4.10.5.1.16). It shows its colour
// as a swatch on a button, and a click or the keyboard opens a popup with a
// palette and a hex entry. The value is always a valid simple colour: a
// number sign and six lower-case hexadecimal digits.

func isHexDigit(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

// validSimpleColor reports whether s is "#" and six hexadecimal digits.
func validSimpleColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		if !isHexDigit(s[i]) {
			return false
		}
	}
	return true
}

// sanitizeColor applies the value sanitization algorithm of a colour input: a
// valid simple colour is lower-cased, anything else becomes black.
func sanitizeColor(v string) string {
	v = trimHTMLSpace(v)
	if validSimpleColor(v) {
		return asciiLower(v)
	}
	// Browsers read any opaque CSS colour (a name, a short hex, rgb()) and
	// write it as lower-case #rrggbb.
	if c, ok := cssColor(v, Color{A: 1}); ok && c.A >= 1 {
		const hex = "0123456789abcdef"
		b := []byte{'#', 0, 0, 0, 0, 0, 0}
		for i, f := range [3]float32{c.R, c.G, c.B} {
			n := int(math.Round(float64(unit(f)) * 255))
			b[1+2*i], b[2+2*i] = hex[n>>4], hex[n&15]
		}
		return string(b)
	}
	return "#000000"
}

// parseHexEntry reads what was typed into the popup's entry: six or three
// hexadecimal digits, with or without the number sign.
func parseHexEntry(s string) (string, bool) {
	if len(s) > 0 && s[0] == '#' {
		s = s[1:]
	}
	for i := 0; i < len(s); i++ {
		if !isHexDigit(s[i]) {
			return "", false
		}
	}
	switch len(s) {
	case 6:
		return "#" + asciiLower(s), true
	case 3:
		return "#" + asciiLower(string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})), true
	}
	return "", false
}

// setColorUser makes v the colour as a user's choice does: the value
// changes, and input and change events say so.
func (p *Page) setColorUser(id NodeID, c *ctl, v string) {
	v = sanitizeColor(v)
	if v == c.value {
		return
	}
	c.value, c.dirty = v, true
	p.tree.mark(id, dirtyAttrs)
	p.touchControl(id, c)
	p.dispatchTrusted(id, "input", true, false, nil)
	p.dispatchTrusted(id, "change", true, false, nil)
}

// ChooseColor gives a colour input the colour a host's own picker returned,
// as the library's picker would: the value is sanitized to lower-case
// "#rrggbb" (three digits are doubled, an invalid colour becomes "#000000")
// and input then change fire, even for the colour the input already holds. It
// returns false, and does nothing, for other elements or a disabled input.
func (p *Page) ChooseColor(id NodeID, v string) bool {
	p.refreshControls()
	c := p.control(id)
	if c == nil || c.kind != ckColor || p.Disabled(id) {
		return false
	}
	if h, ok := parseHexEntry(v); ok {
		v = h
	}
	c.value, c.dirty = sanitizeColor(v), true
	p.tree.mark(id, dirtyAttrs)
	p.touchControl(id, c)
	// A choice fires its events even when it names the colour already held.
	p.dispatchTrusted(id, "input", true, false, nil)
	p.dispatchTrusted(id, "change", true, false, nil)
	return true
}

// InputColor gives a colour input the colour a host's own picker shows right
// now, while it is still open: the value is sanitized as ChooseColor does and
// an input event fires, but no change event (HTML Standard section 4.10.5.1.16:
// input fires as the user picks, change when the picker closes with a new
// colour). Nothing fires when the colour is the one already held. It returns
// false, and does nothing, for other elements or a disabled input, and true
// otherwise (also when the colour was already held); ChooseColor is the
// commit.
func (p *Page) InputColor(id NodeID, v string) bool {
	p.refreshControls()
	c := p.control(id)
	if c == nil || c.kind != ckColor || p.Disabled(id) {
		return false
	}
	if h, ok := parseHexEntry(v); ok {
		v = h
	}
	v = sanitizeColor(v)
	if v == c.value {
		return true
	}
	c.value, c.dirty = v, true
	p.tree.mark(id, dirtyAttrs)
	p.touchControl(id, c)
	p.dispatchTrusted(id, "input", true, false, nil)
	return true
}

// colorKey handles a key on a colour input.
func (p *Page) colorKey(id NodeID, c *ctl, k KeyInput) bool {
	if p.in().open == id && c.pop != nil {
		return p.colorPopupKey(id, c, k)
	}
	switch k.Key {
	case "Enter":
		// Enter clicks the swatch button on key down, Space on key up, as
		// for a button; the click opens the popup.
		p.userActivate(id)
		return true
	case " ":
		return true
	}
	return false
}

// hexEntry is the colour an entry yields when Enter is pressed, "" when it is
// not a colour.
func hexEntry(s string) string {
	if v, ok := parseHexEntry(s); ok {
		return v
	}
	return ""
}

func lastRuneSize(s string) int {
	_, n := utf8.DecodeLastRuneInString(s)
	return n
}
