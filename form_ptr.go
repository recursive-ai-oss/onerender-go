package onerender

import (
	"math"
	"slices"
	"sort"
	"strings"
)

func isAncestorOrSelf(t *Tree, anc, n NodeID) bool {
	for a := n; a != NoNode && t.valid(a); a = t.nodes[a].parent {
		if a == anc {
			return true
		}
	}
	return false
}

// Hovered, Active and FocusVisible report the interaction pseudo-classes of
// an element.
//
// The chain of a hovered or active element ends at the first top-layer box
// above it: the document ancestors of a showing popover or modal dialog are
// not hovered with it (observed in browsers).
func (p *Page) Hovered(id NodeID) bool {
	return p.inStateChain(id, p.in().hover)
}

// inStateChain reports whether id is the element from or one of the ancestors
// the chain of :hover or :active reaches.
func (p *Page) inStateChain(id, from NodeID) bool {
	t := p.tree
	for n, d := from, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		if n == id {
			return true
		}
		if len(p.top) > 0 && p.topIndex(n) >= 0 {
			return false
		}
	}
	return false
}

// Active reports whether :active matches an element.
func (p *Page) Active(id NodeID) bool {
	return p.inStateChain(id, p.in().active)
}

// FocusVisible reports whether :focus-visible matches an element.
func (p *Page) FocusVisible(id NodeID) bool {
	in := p.in()
	if in.focus != id || id == NoNode {
		return false
	}
	if in.focusKeyboard {
		return true
	}
	// A press focuses a text field or a listbox with the ring visible:
	// they take keyboard input (observed in browsers).
	c := p.control(id)
	if c == nil {
		// an editing host takes keyboard input too
		return p.EditingHost(id) == id
	}
	return c.isTextEditable() || c.dt != nil || c.kind == ckSelectList
}

// interactiveContent reports whether an element is interactive content (HTML
// Standard section 3.2.5.2.7).
func (p *Page) interactiveContent(id NodeID) bool {
	t := p.tree
	switch tag := t.nodes[id].tag; tag {
	case "a":
		return attrHas(t, id, "href")
	case "audio", "video":
		return attrHas(t, id, "controls")
	case "img":
		return attrHas(t, id, "usemap")
	case "input":
		return inputType(t, id) != "hidden"
	case "button", "details", "label", "select", "textarea":
		return true
	default:
		return isFrameTag(tag)
	}
}

// labelControl returns the control a label labels: its for attribute's
// target, else its first labelable descendant.
func (p *Page) labelControl(label NodeID) NodeID {
	t := p.tree
	labelable := func(n NodeID) bool {
		switch t.nodes[n].tag {
		case "input":
			return inputType(t, n) != "hidden"
		case "button", "select", "textarea", "meter", "progress":
			return true
		}
		return false
	}
	if v, ok := t.Attr(label, "for"); ok {
		for i := 1; i < len(t.nodes); i++ {
			n := NodeID(i)
			if !t.nodes[n].removed && t.nodes[n].kind == NodeElement && !t.nodes[n].synth {
				if id, _ := t.Attr(n, "id"); id == v && isAncestorOrSelf(t, t.root, n) {
					if labelable(n) {
						return n
					}
					return NoNode
				}
			}
		}
		return NoNode
	}
	stack := []NodeID{}
	for ch := t.nodes[label].last; ch != NoNode; ch = t.nodes[ch].prev {
		stack = append(stack, ch)
	}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if t.nodes[n].kind == NodeElement && labelable(n) {
			return n
		}
		for ch := t.nodes[n].last; ch != NoNode; ch = t.nodes[ch].prev {
			stack = append(stack, ch)
		}
	}
	return NoNode
}

// buttonType is what a button does in a form: "submit", "reset" or "button".
// An image button submits.
func (p *Page) buttonType(id NodeID, c *ctl) string {
	switch c.kind {
	case ckImage:
		return "submit"
	case ckInputButton:
		return c.typ
	}
	if v, ok := p.tree.Attr(id, "type"); ok {
		switch asciiLower(trimHTMLSpace(v)) {
		case "button":
			return "button"
		case "reset":
			return "reset"
		}
	}
	return "submit"
}

// isSubmitButton reports whether an element submits its form (HTML Standard
// section 4.10.2). A button element with a command and no type does not
// (observed in browsers).
func (p *Page) isSubmitButton(id NodeID) bool {
	c := p.control(id)
	if c == nil || c.kind != ckButton && c.kind != ckInputButton && c.kind != ckImage || p.buttonType(id, c) != "submit" {
		return false
	}
	return c.kind != ckButton || !p.hasAttr(id, "command") && !p.isCommandButton(id)
}

// buttonActivation is what a click does to a button, read from the element as
// the click listeners left it: a disabled button does nothing.
func (p *Page) buttonActivation(id NodeID, c *ctl, ev *Event) {
	if p.Disabled(id) {
		return
	}
	typ := p.buttonType(id, c)
	form := p.formOwner(id)
	if form == NoNode || typ == "button" {
		if p.isCommandButton(id) {
			p.commandInvoke(id)
			return
		}
		p.popoverInvoke(id)
		return
	}
	if typ == "submit" && !p.isSubmitButton(id) {
		// A submit button in a form with command or commandfor neither
		// submits nor runs a command (observed in browsers).
		return
	}
	switch typ {
	case "submit":
		if c.kind == ckImage {
			// The selected coordinate (HTML Standard section 4.10.5.1.19): where
			// a pointer clicked the image, and 0,0 for a click without one.
			c.imageX, c.imageY = 0, 0
			if r, ok := p.BoundingClientRect(id); ok && ev.fromPointer {
				// Browsers measure from the padding edge and round, so a click
				// on the border gives a negative coordinate.
				r = p.paddingBox(id, r)
				c.imageX, c.imageY = imageCoordinate(ev.ptrX-r.X), imageCoordinate(ev.ptrY-r.Y)
			}
		}
		p.requestSubmit(form, id)
	case "reset":
		if p.dispatchTrusted(form, "reset", true, true, nil) {
			p.syncAfterListeners()
			p.resetForm(form)
		}
	}
}

// imageCoordinate is a distance in px as an image button submits it: the
// nearest integer, within a range every platform's int holds, 0 for a distance
// that is not a number.
func imageCoordinate(v float64) int {
	if math.IsNaN(v) {
		return 0
	}
	return int(math.Round(min(max(v, -1<<30), 1<<30)))
}

// requestSubmit validates a form and submits it, submitter being the button
// used or NoNode. A form outside the document, or one whose submission is
// already firing events, does nothing (HTML Standard section 4.10.21.3).
func (p *Page) requestSubmit(form, submitter NodeID) {
	if !p.tree.attached(form) || slices.Contains(p.submitting, form) {
		return
	}
	n := len(p.submitting)
	p.submitting = append(p.submitting, form)
	defer func() { p.submitting = p.submitting[:n] }()
	p.markFormInteracted(form)
	if !p.tree.attrBool(form, "novalidate") && (submitter == NoNode || !p.tree.attrBool(submitter, "formnovalidate")) {
		var bad []NodeID
		for _, f := range p.formControls(form) {
			if v, _ := p.Validity(f); !v {
				bad = append(bad, f)
			}
		}
		if len(bad) > 0 {
			for _, f := range bad {
				p.dispatchTrusted(f, "invalid", false, true, nil)
			}
			p.syncAfterListeners()
			// interactive validation focuses the first field that failed
			// (HTML Standard section 4.10.21.3.2)
			for _, f := range p.formControls(form) {
				if v, _ := p.Validity(f); !v {
					p.showValidationBubble(f)
					break
				}
			}
			return
		}
	}
	p.submitForm(form, submitter)
}

// formControls returns the controls a form owns, in tree order.
func (p *Page) formControls(form NodeID) []NodeID {
	t := p.tree
	var out []NodeID
	stack := []NodeID{t.root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if p.control(n) != nil && !t.nodes[n].synth && p.formOwner(n) == form {
			out = append(out, n)
		}
		for ch := t.nodes[n].last; ch != NoNode; ch = t.nodes[ch].prev {
			stack = append(stack, ch)
		}
	}
	return out
}

// resetForm restores the default state of a form's controls.
func (p *Page) resetForm(form NodeID) {
	p.dismissBubble()
	for i := 1; i < len(p.tree.nodes); i++ {
		n := NodeID(i)
		c := p.control(n)
		if p.tree.nodes[n].removed || c == nil || p.formOwner(n) != form {
			continue
		}
		if p.forms.in != nil && p.forms.in.open == n {
			p.closePopup()
		}
		fresh := &ctl{kind: c.kind, typ: c.typ, custom: c.custom, selIndex: -1, kidText: c.kidText, kidPH: c.kidPH, kidPHT: c.kidPHT, parts: c.parts}
		p.forms.ctls[n] = fresh
		p.initControl(n, fresh)
	}
	p.refreshControls()
	p.restyleInteraction()
}

// ---- text pressing and dragging --------------------------------------------

func (p *Page) offsetAtPoint(id NodeID, c *ctl, x, y float64) int {
	if cr, ok := p.contentRect(id); ok && (x < cr.X || x >= cr.X+cr.W || y < cr.Y || y >= cr.Y+cr.H) {
		// In the padding the caret goes to the nearest line shown, which a
		// scrolled control does not start at the top of the value.
		if o, ok := p.offsetNearText(id, c, x, y); ok {
			return o
		}
	}
	cp, ok := p.caretFromPoint(x, y)
	if ok && cp.InText && cp.Text == c.kidText {
		return cp.Offset
	}
	if o, ok := p.offsetNearText(id, c, x, y); ok {
		return o
	}
	// beside the text: before it or after it
	r, ok := p.BoundingClientRect(id)
	if ok && c.value != "" {
		if x > r.X+r.W/2 || c.kind == ckTextarea && y > r.Y+r.H/2 {
			return utf16Len(c.value)
		}
	}
	return 0
}

func (p *Page) pressText(id NodeID, c *ctl, in PointerInput, count int) {
	st := p.in()
	if c.comp != nil {
		p.compositionEnd(id, c, "", false)
	}
	off := p.offsetAtPoint(id, c, in.X, in.Y)
	n := utf16Len(c.value)
	c.lastEdit = ""
	switch {
	case in.Modifiers&ModShift != 0 && count == 1:
		c.setSel(c.selA, off)
	case count == 2:
		c.setSel(p.fieldWord(c, off, in.X, in.Y))
	case count >= 3:
		if c.kind == ckTextarea {
			// A triple click selects the paragraph with its line break, as
			// browsers do.
			a, b := lineBounds(c.value, off)
			if b < n {
				b++
			}
			c.setSel(a, b)
		} else {
			c.setSel(0, n)
		}
	default:
		c.setSel(off, off)
	}
	st.caretT = st.now
	st.drag = id
	if c.kind != ckTextarea {
		// A press in a textarea puts the caret where it is shown; only
		// dragging past the edge scrolls.
		p.keepCaretVisible(id, c)
	}
}

// fieldWord returns what a double click selects in a field's value: right of
// a line that no newline ends, its last word.
func (p *Page) fieldWord(c *ctl, off int, x, y float64) (int, int) {
	if n := utf16Len(c.value); n > 0 && !strings.HasPrefix(c.value[byteAt(c.value, off):], "\n") {
		if off >= n {
			if !strings.HasSuffix(c.value, "\n") {
				return lastWordBefore(c.value, n, false)
			}
		} else if f := p.fragmentNear(c.kidText, x, y); f != nil && p.atLineEnd(f, off) {
			return lastWordBefore(c.value, off, true)
		}
	}
	return wordAt(c.value, off)
}

func (p *Page) dragSelect(in PointerInput) {
	st := p.in()
	id := st.drag
	c := p.control(id)
	if c == nil {
		return
	}
	off := p.offsetAtPoint(id, c, in.X, in.Y)
	c.setSel(c.selA, off)
	p.keepCaretVisible(id, c)
}

// ---- range -----------------------------------------------------------------

func (p *Page) rangeFromPointer(id NodeID, x float64, input bool) {
	c := p.control(id)
	r, ok := p.BoundingClientRect(id)
	if c == nil || !ok || p.Disabled(id) {
		return
	}
	min, max, _, _ := rangeBounds(p.tree, id)
	th := 16.0
	frac := clamp((x-r.X-th/2)/math.Max(r.W-th, 1), 0, 1)
	if p.styleDirRTL(id) {
		frac = 1 - frac
	}
	v := min + frac*(max-min)
	p.setRangeValue(id, c, sanitizeRange(p.tree, id, formatFloat(v), true), true)
}

func (p *Page) styleDirRTL(id NodeID) bool {
	st := p.tree.nodes[id].style
	return st != nil && st.Direction == DirectionRTL
}

func (p *Page) setRangeValue(id NodeID, c *ctl, v string, fire bool) {
	if v == c.value {
		return
	}
	c.value = v
	c.dirty = true
	if fire {
		p.dispatchTrusted(id, "input", true, false, nil)
	}
	p.tree.mark(id, dirtyAttrs)
	if p.noteValueState(id, c) {
		p.restyleInteraction()
	}
}

// ---- select ----------------------------------------------------------------

// chooseOption selects option i of a select as a user does and fires input
// and change when the selection changed.
func (p *Page) chooseOption(sel NodeID, i int) {
	c := p.control(sel)
	if c == nil {
		return
	}
	opts := p.selectOptions(sel)
	if i < 0 || i >= len(opts) || p.Disabled(opts[i]) {
		return
	}
	if len(c.selSet) == 1 && c.selSet[0] == i {
		return
	}
	c.selSet = []int{i}
	c.selIndex = i
	c.selDirty = true
	p.in().lineAnchor[sel] = i
	p.afterSelect(sel, c, true)
}

func (p *Page) afterSelect(sel NodeID, c *ctl, fire bool) {
	p.refreshControl(sel, c)
	p.tree.mark(sel, dirtyAttrs)
	if fire {
		p.dispatchTrusted(sel, "input", true, false, nil)
		p.dispatchTrusted(sel, "change", true, false, nil)
	}
	p.restyleInteraction()
}

func (p *Page) pressListbox(sel NodeID, c *ctl, hit NodeID, in PointerInput) {
	if p.tree.attrBool(sel, "multiple") && in.Modifiers&(ModShift|ModControl|ModMeta) == 0 && p.hostPicksSelect(sel, c) {
		return
	}
	opts := p.selectOptions(sel)
	idx := -1
	for i, o := range opts {
		if isAncestorOrSelf(p.tree, o, hit) {
			idx = i
		}
	}
	if idx < 0 || p.Disabled(opts[idx]) {
		return
	}
	multi := p.tree.attrBool(sel, "multiple")
	anchor, has := p.in().lineAnchor[sel]
	if !has {
		anchor = idx
	}
	var set []int
	switch {
	case multi && in.Modifiers&ModShift != 0:
		a, b := anchor, idx
		if a > b {
			a, b = b, a
		}
		for i := a; i <= b; i++ {
			if !p.Disabled(opts[i]) {
				set = append(set, i)
			}
		}
	case multi && in.Modifiers&(ModControl|ModMeta) != 0:
		on := false
		for _, s := range c.selSet {
			if s == idx {
				on = true
			} else {
				set = append(set, s)
			}
		}
		if !on {
			set = append(set, idx)
		}
		sort.Ints(set)
		p.in().lineAnchor[sel] = idx
	default:
		set = []int{idx}
		p.in().lineAnchor[sel] = idx
	}
	if equalInts(set, c.selSet) {
		return
	}
	c.selSet = set
	c.selDirty = true
	c.selIndex = -1
	if len(set) > 0 {
		c.selIndex = set[0]
	}
	p.afterSelect(sel, c, true)
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// popupGeometry returns the open drop-down's box and the options it shows,
// top to bottom: under the select and as wide as it, above it when there is
// no room below, inside the viewport (HTML Standard section 4.10.7 leaves the
// popup to the user agent).
func (p *Page) popupGeometry(sel NodeID) (Rect, []int, bool) {
	r, ok := p.BoundingClientRect(sel)
	c := p.control(sel)
	if !ok || c == nil {
		return Rect{}, nil, false
	}
	opts := p.selectOptions(sel)
	line, _, _ := p.lineBox(p.tree.nodes[sel].style)
	rowH := line + 4
	vw, vh := p.Viewport()
	n := len(opts)
	full := float64(n)*rowH + 2
	below := vh - (r.Y + r.H)
	above := r.Y
	h := full
	y := r.Y + r.H
	if full > below && above > below {
		y = r.Y - math.Min(full, above)
		h = math.Min(full, above)
	} else if full > below {
		h = below
	}
	rows := int(math.Max(0, math.Floor((h-2)/rowH)))
	if rows > n {
		rows = n
	}
	h = float64(rows)*rowH + 2
	if y+h > vh && y > 0 {
		y = math.Max(0, vh-h)
	}
	w := r.W
	x := math.Min(r.X, math.Max(0, vw-w))
	var idx []int
	for i := 0; i < rows; i++ {
		idx = append(idx, i)
	}
	return Rect{x, y, w, h}, idx, true
}

// SelectPopup returns the drop-down of an open select: its box and the
// indexes of the options it shows, top to bottom.
func (p *Page) SelectPopup(sel NodeID) (Rect, []int, bool) {
	if p.in().open != sel || sel == NoNode {
		return Rect{}, nil, false
	}
	p.Layout()
	return p.popupGeometry(sel)
}

// popupAt returns the option row of the open drop-down at a point.
func (p *Page) popupAt(x, y float64) (int, bool) {
	in := p.in()
	if in.open == NoNode {
		return 0, false
	}
	if c := p.control(in.open); c != nil && c.kind != ckSelectMenu {
		_, _, _, _, inside := p.pickerCellAt(x, y)
		return 0, inside
	}
	r, idx, ok := p.popupGeometry(in.open)
	if !ok || x < r.X || x >= r.X+r.W || y < r.Y || y >= r.Y+r.H {
		return 0, false
	}
	line, _, _ := p.lineBox(p.tree.nodes[in.open].style)
	row := int((y - r.Y - 1) / (line + 4))
	if row < 0 || row >= len(idx) {
		return 0, false
	}
	return idx[row], true
}

// selectKey handles a key on a select; it reports whether it did.
func (p *Page) selectKey(id NodeID, c *ctl, key string, mods Modifiers) bool {
	in := p.in()
	opts := p.selectOptions(id)
	n := len(opts)
	if n == 0 {
		return false
	}
	enabled := func(i int) bool { return i >= 0 && i < n && !p.Disabled(opts[i]) }
	step := func(from, d int) int {
		for i := from + d; i >= 0 && i < n; i += d {
			if enabled(i) {
				return i
			}
		}
		return from
	}
	cur := c.selIndex
	if in.open == id {
		cur = in.hi
	}
	var target int
	moved := true
	switch key {
	case "ArrowDown":
		if cur < 0 {
			target = step(-1, 1)
		} else {
			target = step(cur, 1)
		}
	case "ArrowUp":
		if cur < 0 {
			target = step(-1, 1)
		} else {
			target = step(cur, -1)
		}
	case "ArrowLeft", "ArrowRight":
		// A closed drop-down takes these as it takes Up and Down (observed
		// in browsers); a list box and an open list leave them alone.
		switch {
		case c.kind != ckSelectMenu || in.open == id || mods&(ModControl|ModAlt|ModMeta) != 0:
			moved = false
		case key == "ArrowRight" && cur >= 0:
			target = step(cur, 1)
		case cur >= 0:
			target = step(cur, -1)
		default:
			target = step(-1, 1)
		}
	case "Home", "PageUp":
		target = step(-1, 1)
	case "End", "PageDown":
		target = step(n, -1)
	default:
		moved = false
	}
	if p.tree.nodes[id].tag == "select" && c.kind == ckSelectMenu {
		if in.open == id {
			switch key {
			case "Escape":
				in.open = NoNode
				return true
			case "Enter", " ":
				p.chooseOption(id, in.hi)
				in.open = NoNode
				return true
			case "Tab":
				in.open = NoNode
				return false
			}
		} else if opensSelect(key, mods) {
			if p.hostPicksSelect(id, c) {
				return true
			}
			in.open, in.hi = id, max(c.selIndex, 0)
			return true
		}
		if moved {
			in.hi = target
			p.chooseOption(id, target)
			return true
		}
		if len([]rune(key)) == 1 && mods&(ModControl|ModAlt|ModMeta) == 0 {
			return p.typeahead(id, c, key, opts)
		}
		return false
	}
	// listbox
	multi := p.tree.attrBool(id, "multiple")
	if multi && mods&ModControl != 0 && (key == "a" || key == "A") {
		var set []int
		for i := range opts {
			if enabled(i) {
				set = append(set, i)
			}
		}
		c.selSet, c.selDirty = set, true
		c.selIndex = -1
		if len(set) > 0 {
			c.selIndex = set[0]
		}
		p.afterSelect(id, c, true)
		return true
	}
	if moved {
		anchor, has := in.lineAnchor[id]
		if !has {
			anchor = max(cur, 0)
		}
		var set []int
		if multi && mods&ModShift != 0 {
			if !has && cur < 0 {
				anchor = target
			}
			a, b := anchor, target
			if a > b {
				a, b = b, a
			}
			for i := a; i <= b; i++ {
				if enabled(i) {
					set = append(set, i)
				}
			}
		} else {
			set = []int{target}
			in.lineAnchor[id] = target
		}
		if !equalInts(set, c.selSet) {
			c.selSet, c.selDirty = set, true
			c.selIndex = -1
			if len(set) > 0 {
				c.selIndex = set[0]
				if !multi {
					c.selIndex = set[len(set)-1]
				}
			}
			p.afterSelect(id, c, true)
		}
		return true
	}
	if len([]rune(key)) == 1 && mods&(ModControl|ModAlt|ModMeta) == 0 {
		return p.typeahead(id, c, key, opts)
	}
	return false
}

// typeahead moves the selection to the next option whose label starts with
// the characters typed in the last second.
func (p *Page) typeahead(id NodeID, c *ctl, key string, opts []NodeID) bool {
	in := p.in()
	if in.now-in.typeT > 1000 {
		in.typeBuf = ""
	}
	in.typeT = in.now
	in.typeBuf += asciiLower(key)
	start := c.selIndex + 1
	if len([]rune(in.typeBuf)) > 1 {
		start = max(c.selIndex, 0)
	}
	n := len(opts)
	for k := 0; k < n; k++ {
		i := (start + k) % n
		if p.Disabled(opts[i]) {
			continue
		}
		if strings.HasPrefix(asciiLower(p.optionLabel(opts[i])), in.typeBuf) {
			if c.kind == ckSelectMenu && in.open == id {
				in.hi = i
			}
			p.chooseOption(id, i)
			return true
		}
	}
	return true
}

// ---- keyboard ---------------------------------------------------------------

func defaultCode(key string) string {
	if len([]rune(key)) == 1 {
		r := []rune(key)[0]
		switch {
		case r >= 'a' && r <= 'z':
			return "Key" + asciiUpper(key)
		case r >= 'A' && r <= 'Z':
			return "Key" + key
		case r >= '0' && r <= '9':
			return "Digit" + key
		case r == ' ':
			return "Space"
		}
		return ""
	}
	return key
}

// opensSelect reports whether a key opens a closed drop-down: Space, Enter,
// F4, and Alt with Up or Down (observed in browsers on Linux).
func opensSelect(key string, mods Modifiers) bool {
	switch key {
	case " ":
		return true
	case "Enter":
		return mods&(ModControl|ModAlt|ModMeta) == 0
	case "F4":
		return mods&(ModControl|ModAlt|ModMeta) == 0
	case "ArrowDown", "ArrowUp":
		return mods&ModAlt != 0 && mods&(ModControl|ModMeta) == 0
	}
	return false
}

// controlKey runs a key's default action on the focused form control and
// reports whether the control used the key, so the page does not scroll
// with it.
func (p *Page) controlKey(k KeyInput) bool {
	st := p.in()
	id := st.focus
	c := p.control(id)
	if c == nil {
		// Enter follows a focused link: it clicks it.
		if k.Key == "Enter" && p.isLink(id) {
			p.userActivate(id)
			return true
		}
		return false
	}
	if p.Disabled(id) {
		return false
	}
	switch c.kind {
	case ckText, ckTextarea:
		if c.dt != nil {
			return p.dateKey(id, c, k)
		}
		if c.kind == ckText && p.listKey(id, c, k) {
			return true
		}
		if c.kind == ckText && c.typ == "number" && p.numberKey(id, c, k) {
			return true
		}
		p.trackSelection(id, c, func() {
			p.textKey(id, c, k.Key, k.Modifiers)
			p.touchControl(id, c)
		})
		if c.kind == ckText {
			p.listAfterEdit(id, c)
		}
		st.caretT = st.now
		return true
	case ckColor:
		return p.colorKey(id, c, k)
	case ckFile:
		if k.Key == "Enter" {
			p.userActivate(id)
		}
		return k.Key == " " || k.Key == "Enter"
	case ckCheckbox:
		if k.Key == "Enter" {
			p.implicitSubmit(id)
		}
		return k.Key == " "
	case ckRadio:
		var d int
		switch k.Key {
		case "Enter":
			p.implicitSubmit(id)
		case "ArrowDown", "ArrowRight":
			d = 1
		case "ArrowUp", "ArrowLeft":
			d = -1
		}
		if d != 0 {
			g := p.radioGroup(id)
			for i, m := range g {
				if m == id {
					for j := 1; j <= len(g); j++ {
						n := g[((i+d*j)%len(g)+len(g))%len(g)]
						if !p.Disabled(n) && p.visibleBox(n) {
							p.Focus(n, FocusOptions{FromKeyboard: true})
							p.userActivate(n)
							return true
						}
					}
				}
			}
			return true
		}
		return k.Key == " "
	case ckButton, ckInputButton, ckImage:
		if k.Key == "Enter" {
			p.userActivate(id)
		}
		return k.Key == " " || k.Key == "Enter"
	case ckRange:
		if k.Key == "Enter" {
			p.implicitSubmit(id)
			return true
		}
		p.rangeKey(id, c, k)
		switch k.Key {
		case "ArrowRight", "ArrowUp", "ArrowLeft", "ArrowDown", "PageUp", "PageDown", "Home", "End":
			return true
		}
	case ckSelectMenu, ckSelectList:
		// a list box submits the form on Enter; a drop-down keeps the key
		if k.Key == "Enter" && c.kind == ckSelectList {
			p.implicitSubmit(id)
			return true
		}
		used := p.selectKey(id, c, k.Key, k.Modifiers)
		switch k.Key {
		case "ArrowDown", "ArrowUp", "Home", "End", "PageUp", "PageDown", " ":
			return true
		case "Enter", "F4", "ArrowLeft", "ArrowRight":
			return used
		}
	}
	return false
}

// isLink reports whether an element is a hyperlink.
func (p *Page) isLink(id NodeID) bool {
	t := p.tree
	return t.valid(id) && (t.nodes[id].tag == "a" || t.nodes[id].tag == "area") && attrHas(t, id, "href")
}

func (p *Page) rangeKey(id NodeID, c *ctl, k KeyInput) {
	min, max, step, any := rangeBounds(p.tree, id)
	if any {
		step = 1
	}
	cur, _ := parseValidFloat(c.value)
	v := cur
	switch k.Key {
	case "ArrowRight", "ArrowUp":
		v = cur + step
	case "ArrowLeft", "ArrowDown":
		v = cur - step
	case "PageUp":
		v = cur + math.Max(step, (max-min)/10)
	case "PageDown":
		v = cur - math.Max(step, (max-min)/10)
	case "Home":
		v = min
	case "End":
		v = max
	default:
		return
	}
	nv := sanitizeRange(p.tree, id, formatFloat(v), true)
	if nv != c.value {
		p.setRangeValue(id, c, nv, true)
		p.dispatchTrusted(id, "change", true, false, nil)
	}
}

// insertionIndex returns where a node that is not a stop of its own stands in
// the focus order: the index of the stop that a step starts from, forwards or
// back. Node handles say nothing about where a node is, so stops are compared
// by their place in the tree. Stops with a positive tab index come first in
// the order and are not placed by the tree: a step goes on among the others.
func (p *Page) insertionIndex(order []NodeID, id NodeID, back bool) int {
	at := slices.Index(order, id)
	if at < 0 {
		t := p.tree
		z := 0
		for z < len(order) && tabIndexOf(t, order[z]) > 0 {
			z++
		}
		pos := t.documentOrder(append(slices.Clone(order[z:]), id))
		at = z - 1
		for i := z; i < len(order); i++ {
			if slices.Compare(pos[order[i]], pos[id]) < 0 {
				at = i
			}
		}
	}
	if back {
		return at + 1
	}
	return at
}

// ---- script-style setters ---------------------------------------------------

// SetValue sets a control's value as script does: the caret moves to the end
// and no events fire.
func (p *Page) SetValue(id NodeID, v string) {
	p.refreshControls()
	c := p.control(id)
	if c == nil {
		return
	}
	switch c.kind {
	case ckText:
		if c.dt != nil {
			c.value = sanitizeDateTime(c.dt.kind, v)
			c.dt.load(c.value)
			c.dirty = true
			p.touchControl(id, c)
			return
		}
		c.value = sanitizeText(c.typ, v)
	case ckColor:
		c.value = sanitizeColor(v)
		c.dirty = true
		p.touchControl(id, c)
		return
	case ckFile:
		// Script may only clear a file input (HTML Standard section
		// 4.10.5.1.18, value mode "filename").
		if v == "" && len(c.files) > 0 {
			c.files = nil
			p.fileChanged(id, c)
		}
		return
	case ckTextarea:
		c.value = normalizeNewlines(v)
	case ckRange:
		c.value = sanitizeRange(p.tree, id, v, true)
	case ckSelectMenu, ckSelectList:
		for i, o := range p.selectOptions(id) {
			if p.optionValue(o) == v {
				c.selSet, c.selIndex, c.selDirty = []int{i}, i, true
				p.afterSelect(id, c, false)
				return
			}
		}
		c.selSet, c.selIndex, c.selDirty = nil, -1, true
		p.afterSelect(id, c, false)
		return
	default:
		return
	}
	c.dirty = true
	c.lastEdit = ""
	n := utf16Len(c.value)
	c.selA, c.selF = n, n
	p.touchControl(id, c)
}

// SetChecked sets the checkedness of a checkbox or radio button as script
// does.
func (p *Page) SetChecked(id NodeID, v bool) {
	p.refreshControls()
	c := p.control(id)
	if c == nil || (c.kind != ckCheckbox && c.kind != ckRadio) {
		return
	}
	if c.kind == ckRadio && v {
		for _, m := range p.radioGroup(id) {
			mc := p.control(m)
			mc.checked, mc.checkedDirty = m == id, true
		}
	} else {
		c.checked, c.checkedDirty = v, true
	}
	p.restyleInteraction()
}

// SetIndeterminate sets the indeterminate state of a checkbox.
func (p *Page) SetIndeterminate(id NodeID, v bool) {
	p.refreshControls()
	if c := p.control(id); c != nil && c.kind == ckCheckbox {
		c.indet, c.indetDirty = v, true
		p.restyleInteraction()
	}
}

// SetSelectedIndex selects one option of a select as script does.
func (p *Page) SetSelectedIndex(id NodeID, i int) {
	p.refreshControls()
	c := p.control(id)
	if c == nil || (c.kind != ckSelectMenu && c.kind != ckSelectList) {
		return
	}
	opts := p.selectOptions(id)
	if i < 0 || i >= len(opts) {
		c.selSet, c.selIndex = nil, -1
	} else {
		c.selSet, c.selIndex = []int{i}, i
	}
	c.selDirty = true
	p.afterSelect(id, c, false)
}

// SetSelectionRange sets the selection of a text control as
// setSelectionRange does; backward puts the anchor at the end. Offsets are
// clamped to the value. A node that is not an editable text control in the
// document is left alone. The field does not scroll to the new selection, as in
// browsers; the next key or edit scrolls it to the caret.
func (p *Page) SetSelectionRange(id NodeID, start, end int, backward bool) {
	p.SetSelectionRangeWith(id, start, end, SelectionRangeOptions{Backward: backward})
}

// SelectionRangeOptions are the options of [Page.SetSelectionRangeWith]. The
// zero value selects forwards and fires select when the selection changed.
type SelectionRangeOptions struct {
	// Backward puts the focus, where the caret is, at the start of the range.
	Backward bool
	// NoSelectEvent fires no select event, for a host that fires its own.
	NoSelectEvent bool
}

// SetSelectionRangeWith is [Page.SetSelectionRange] with options.
func (p *Page) SetSelectionRangeWith(id NodeID, start, end int, o SelectionRangeOptions) {
	defer p.spellSync()
	p.refreshControls()
	c := p.control(id)
	if c == nil || !c.isTextEditable() {
		return
	}
	if end < start {
		start = end
	}
	n := utf16Len(c.value)
	start, end = min(max(start, 0), n), min(max(end, 0), n)
	oa, of := c.selA, c.selF
	if o.Backward {
		c.setSel(end, start)
	} else {
		c.setSel(start, end)
	}
	c.lastEdit = ""
	p.in().caretT = p.in().now
	p.hitGen++
	if !o.NoSelectEvent && (c.selA != oa || c.selF != of) {
		// setSelectionRange queues a select event (HTML Standard section
		// 4.10.18.? set the selection range).
		p.toggleQueue = append(p.toggleQueue, toggleTask{id: id, typ: "selectset"})
	}
}

// ---- validity ----------------------------------------------------------------

// ValidityFlags is the set of ValidityState flags that are true for a control
// (HTML Standard section 4.10.20). The zero value is none: the control is
// valid.
type ValidityFlags uint16

// The ValidityState flags, in the alphabetical order of their DOM names.
const (
	ValidityBadInput ValidityFlags = 1 << iota
	ValidityPatternMismatch
	ValidityRangeOverflow
	ValidityRangeUnderflow
	ValidityStepMismatch
	ValidityTooLong
	ValidityTooShort
	ValidityTypeMismatch
	ValidityValueMissing
)

var validityNames = [...]string{"badInput", "patternMismatch", "rangeOverflow", "rangeUnderflow", "stepMismatch", "tooLong", "tooShort", "typeMismatch", "valueMissing", "customError"}

// Has reports whether every flag in f2 is set.
func (f ValidityFlags) Has(f2 ValidityFlags) bool { return f&f2 == f2 }

// Names returns the DOM names of the flags that are set, sorted: "badInput",
// "patternMismatch", "rangeOverflow", "rangeUnderflow", "stepMismatch",
// "tooLong", "tooShort", "typeMismatch" and "valueMissing".
func (f ValidityFlags) Names() []string {
	var out []string
	for i, n := range validityNames {
		if f&(1<<uint(i)) != 0 {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// String returns the names of the flags set, joined by commas; "valid" for
// none.
func (f ValidityFlags) String() string {
	if f == 0 {
		return "valid"
	}
	return strings.Join(f.Names(), ",")
}

// WillValidate reports whether a control takes part in constraint validation:
// it is not disabled, is not a read-only text field and has no datalist
// element among its ancestors (HTML Standard section 4.10.18.3). The flags
// [Page.Validity] reports do not depend on it.
func (p *Page) WillValidate(id NodeID) bool {
	p.refreshControls()
	c := p.control(id)
	t := p.tree
	if c == nil || p.Disabled(id) || t.attrBool(id, "readonly") && c.isTextEditable() {
		return false
	}
	for a, n := t.nodes[id].parent, 0; a != NoNode && n < 10000; a, n = t.nodes[a].parent, n+1 {
		if t.nodes[a].tag == "datalist" {
			return false
		}
	}
	return true
}

// Validity returns whether a control satisfies its constraints and the
// ValidityState flags that are true (HTML Standard section 4.10.20). valid is
// true exactly when flags is zero. A control that is disabled, read-only or
// not a constrained kind is valid.
func (p *Page) Validity(id NodeID) (valid bool, flags ValidityFlags) {
	_, flags = p.validityBase(id)
	if c := p.control(id); c != nil && c.custom != "" && !p.Disabled(id) {
		flags |= ValidityCustomError
	}
	return flags == 0, flags
}

func (p *Page) validityBase(id NodeID) (valid bool, flags ValidityFlags) {
	p.refreshControlsCurrent()
	c := p.control(id)
	t := p.tree
	if c == nil {
		return true, 0
	}
	if p.Disabled(id) || t.attrBool(id, "readonly") && c.isTextEditable() {
		return true, 0
	}
	add := func(f ValidityFlags) { flags |= f }
	required := t.attrBool(id, "required")
	switch c.kind {
	case ckFile:
		if required && len(c.files) == 0 {
			add(ValidityValueMissing)
		}
	case ckText:
		v := c.value
		if required && v == "" {
			add(ValidityValueMissing)
		}
		if c.dt != nil {
			p.dateValidity(id, c, add)
			break
		}
		if v != "" {
			switch c.typ {
			case "email":
				if !validEmail(v) {
					add(ValidityTypeMismatch)
				}
			case "url":
				if !validURL(v) {
					add(ValidityTypeMismatch)
				}
			case "number":
				f, ok := parseValidFloat(v)
				if !ok {
					add(ValidityBadInput)
				} else {
					if mn, ok := t.numAttr(id, "min"); ok && f < mn {
						add(ValidityRangeUnderflow)
					}
					if mx, ok := t.numAttr(id, "max"); ok && f > mx {
						add(ValidityRangeOverflow)
					}
					if sv, ok := t.Attr(id, "step"); !ok || asciiLower(sv) != "any" {
						step := 1.0
						if ok {
							if f2, ok := parseValidFloat(sv); ok && f2 > 0 {
								step = f2
							}
						}
						base, _ := t.numAttr(id, "min")
						if r := math.Mod(f-base, step); math.Abs(r) > 1e-9 && math.Abs(r-step) > 1e-9 {
							add(ValidityStepMismatch)
						}
					}
				}
			}
			if pat, ok := t.Attr(id, "pattern"); ok && c.typ != "number" {
				if !p.formsOf().patternMatches(pat, v) {
					add(ValidityPatternMismatch)
				}
			}
			if c.dirty {
				if ml := p.maxLength(id); ml >= 0 && utf16Len(v) > ml {
					add(ValidityTooLong)
				}
				if v2, ok := t.Attr(id, "minlength"); ok {
					if mn, ok := hintNonNeg(v2); ok && utf16Len(v) < mn {
						add(ValidityTooShort)
					}
				}
			}
		}
	case ckTextarea:
		if required && c.value == "" {
			add(ValidityValueMissing)
		}
	case ckCheckbox:
		if required && !c.checked {
			add(ValidityValueMissing)
		}
	case ckRadio:
		if required {
			any := false
			for _, m := range p.radioGroup(id) {
				if p.control(m).checked {
					any = true
				}
			}
			if !any {
				add(ValidityValueMissing)
			}
		}
	case ckSelectMenu, ckSelectList:
		if required {
			opts := p.selectOptions(id)
			missing := true
			for _, i := range c.selSet {
				if i < len(opts) && p.optionValue(opts[i]) != "" {
					missing = false
				}
			}
			if c.kind == ckSelectMenu && c.selIndex >= 0 && c.selIndex < len(opts) {
				// a placeholder label option is the first option with an
				// empty value
				if p.optionValue(opts[c.selIndex]) == "" && c.selIndex == 0 {
					missing = true
				}
			}
			if missing {
				add(ValidityValueMissing)
			}
		}
	case ckRange:
		// the value is always sanitized into range
	default:
		return true, 0
	}
	return flags == 0, flags
}

func validEmail(v string) bool {
	at := strings.IndexByte(v, '@')
	if at <= 0 || at != strings.LastIndexByte(v, '@') || at == len(v)-1 {
		return false
	}
	domain := v[at+1:]
	return !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".") && !strings.ContainsAny(v, " ,")
}

func validURL(v string) bool {
	i := strings.Index(v, ":")
	if i <= 0 {
		return false
	}
	for k := 0; k < i; k++ {
		ch := v[k]
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || k > 0 && (ch >= '0' && ch <= '9' || ch == '+' || ch == '-' || ch == '.')) {
			return false
		}
	}
	return !strings.ContainsAny(v, " ")
}

// attrHas reports whether an element has an attribute, whatever its value.
func attrHas(t *Tree, id NodeID, name string) bool {
	_, ok := t.Attr(id, name)
	return ok
}

// offsetNearText finds the caret offset for a press in a text control's
// padding: it lands where a press at the nearest edge of the content box
// would, so a scrolled control puts the caret in the line shown there, not at
// an end of the value.
func (p *Page) offsetNearText(id NodeID, c *ctl, x, y float64) (int, bool) {
	cr, ok := p.contentRect(id)
	if !ok || cr.W <= 0 || cr.H <= 0 {
		return 0, false
	}
	px := math.Min(math.Max(x, cr.X), cr.X+cr.W-1)
	py := math.Min(math.Max(y, cr.Y), cr.Y+cr.H-1)
	cp, ok := p.caretFromPoint(px, py)
	if ok && cp.InText && cp.Text == c.kidText {
		return cp.Offset, true
	}
	return 0, false
}
