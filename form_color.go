package onerender

import "unicode/utf8"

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
	if validSimpleColor(v) {
		return asciiLower(v)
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

// colorKey handles a key on a colour input.
func (p *Page) colorKey(id NodeID, c *ctl, k KeyInput) bool {
	if p.in().open == id && c.pop != nil {
		return p.colorPopupKey(id, c, k)
	}
	switch k.Key {
	case "Enter", " ":
		p.openPopup(id, c)
		return true
	case "F4":
		p.openPopup(id, c)
		return true
	case "ArrowDown":
		if k.Modifiers&ModAlt != 0 {
			p.openPopup(id, c)
			return true
		}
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
