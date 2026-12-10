package onerender

// Suggestions from a datalist (HTML Standard section 4.10.5.1.1, the list
// attribute, and section 4.10.8 for the element). A text-like or number input
// with a list attribute that names a datalist offers the datalist's options
// as suggestions: an arrow at the end of the control opens them, the arrow
// keys move through them, Enter takes the highlighted one, and typing
// narrows them to those that contain what was typed.

// dlOption is one suggestion.
type dlOption struct {
	value, label string
}

// labelIfDifferent is the label to show beside the value, "" when it adds
// nothing.
func (o dlOption) labelIfDifferent() string {
	if o.label == o.value {
		return ""
	}
	return o.label
}

// datalistTypes reports whether an input type takes suggestions from a
// datalist here: the text-like types and number. Types that hide their text
// do not.
func datalistType(typ string) bool {
	switch typ {
	case "password", "hidden", "checkbox", "radio", "file", "button", "submit", "reset", "image":
		return false
	}
	return dtKindOf(typ) == dtNone
}

// datalistOf returns the datalist element an input's list attribute names, or
// NoNode (HTML Standard 4.10.5.1.5: the first element with that id in tree
// order must be a datalist).
func (p *Page) datalistOf(id NodeID) NodeID {
	t := p.tree
	name, ok := t.Attr(id, "list")
	if !ok || name == "" || !t.valid(id) {
		return NoNode
	}
	for i := 1; i < len(t.nodes); i++ {
		n := NodeID(i)
		if t.nodes[n].removed || t.nodes[n].kind != NodeElement || t.nodes[n].synth || t.nodes[n].tag != "datalist" {
			continue
		}
		if v, _ := t.Attr(n, "id"); v == name && isAncestorOrSelf(t, t.root, n) {
			return n
		}
	}
	return NoNode
}

// datalistOptionsOf lists the options of the datalist an input names, in tree
// order, leaving out disabled options and those with no value.
func (p *Page) datalistOptionsOf(id NodeID) []dlOption {
	t := p.tree
	list := p.datalistOf(id)
	if list == NoNode {
		return nil
	}
	var out []dlOption
	stack := []NodeID{}
	for ch := t.nodes[list].last; ch != NoNode; ch = t.nodes[ch].prev {
		stack = append(stack, ch)
	}
	for len(stack) > 0 && len(out) < 1000 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if t.nodes[n].kind != NodeElement || t.nodes[n].synth {
			continue
		}
		if t.nodes[n].tag == "option" {
			if t.attrBool(n, "disabled") {
				continue
			}
			text := collapseSpaces(p.textContent(n))
			value, has := t.Attr(n, "value")
			if !has {
				value = text
			}
			if value == "" {
				continue
			}
			label := text
			if l, ok := t.Attr(n, "label"); ok && l != "" {
				label = l
			}
			if !has && label == text {
				label = value
			}
			out = append(out, dlOption{value: value, label: label})
			continue
		}
		for ch := t.nodes[n].last; ch != NoNode; ch = t.nodes[ch].prev {
			stack = append(stack, ch)
		}
	}
	return out
}

// datalistOptions are the suggestions an input can offer, none for a type
// that takes none.
func (p *Page) datalistOptions(id NodeID, c *ctl) []dlOption {
	if c == nil || c.kind != ckText || !datalistType(c.typ) {
		return nil
	}
	return p.datalistOptionsOf(id)
}

// dlContains reports whether s holds sub, ignoring the case of ASCII
// letters.
func dlContains(s, sub string) bool {
	s, sub = asciiLower(s), asciiLower(sub)
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// datalistMatches are the suggestions that contain what is in the input: the
// whole list for an empty input.
func (p *Page) datalistMatches(id NodeID, c *ctl) []dlOption {
	all := p.datalistOptions(id, c)
	if c.value == "" {
		return all
	}
	var out []dlOption
	for _, o := range all {
		if dlContains(o.value, c.value) || dlContains(o.label, c.value) {
			out = append(out, o)
		}
	}
	return out
}

// pickSuggestion puts a suggestion in the input as a user's choice does.
func (p *Page) pickSuggestion(id NodeID, c *ctl, v string) {
	v = sanitizeText(c.typ, v)
	if v == c.value {
		return
	}
	c.pushUndo("")
	c.value, c.dirty = v, true
	n := utf16Len(v)
	c.setSel(n, n)
	c.noteAfter()
	p.touchControl(id, c)
	p.dispatchTrusted(id, "input", true, false, func(e *Event) { e.InputType, e.Data = "insertReplacementText", v })
	// Choosing a suggestion commits the value at once.
	p.in().focusValue[id] = c.reported()
	p.dispatchTrusted(id, "change", true, false, nil)
}

// listKey handles a key on a text input whose suggestions may be open, and
// reports whether it used the key.
func (p *Page) listKey(id NodeID, c *ctl, k KeyInput) bool {
	in := p.in()
	if k.Modifiers&(ModControl|ModMeta) != 0 || len(p.datalistOptions(id, c)) == 0 {
		return false
	}
	if in.open != id || c.pop == nil {
		// A number input's arrows step it; they do not open its list.
		if k.Key == "ArrowDown" && k.Modifiers&ModAlt == 0 && c.typ != "number" {
			p.openPopup(id, c)
			if len(p.datalistMatches(id, c)) == 0 {
				p.closePopup()
				return false
			}
			c.pop.cur = 0
			return true
		}
		return false
	}
	matches := p.datalistMatches(id, c)
	switch k.Key {
	case "Escape":
		p.closePopup()
	case "ArrowDown":
		c.pop.cur = min(c.pop.cur+1, int64(len(matches)-1))
	case "ArrowUp":
		c.pop.cur = max(c.pop.cur-1, -1)
	case "Enter":
		if c.pop.cur < 0 || int(c.pop.cur) >= len(matches) {
			p.closePopup()
			return false
		}
		p.pickSuggestion(id, c, matches[c.pop.cur].value)
		p.closePopup()
	case "Tab":
		p.closePopup()
		return false
	default:
		return false
	}
	p.tree.mark(id, dirtyAttrs)
	return true
}

// listAfterEdit opens the suggestions while there are some that match what
// was typed, and closes them when there are none.
func (p *Page) listAfterEdit(id NodeID, c *ctl) {
	if len(p.datalistOptions(id, c)) == 0 {
		return
	}
	in := p.in()
	if len(p.datalistMatches(id, c)) == 0 {
		if in.open == id {
			p.closePopup()
		}
		return
	}
	if in.open != id || c.pop == nil {
		p.openPopup(id, c)
	}
	if c.pop != nil {
		c.pop.cur = -1
	}
}
