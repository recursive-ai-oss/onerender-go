package onerender

import (
	"math"
	"sort"
	"strings"
)

// PointerInput is one pointer event from the host.
type PointerInput struct {
	// Action is "move", "down", "up", "cancel" or "leave".
	Action string
	// X and Y are the position in viewport px.
	X, Y float64
	// Button is the DOM button number (0 primary).
	Button int
	// Mods is the modifier bitmask (ModAlt, ModControl, ModMeta, ModShift).
	Mods int
	// ClickCount, when not zero, is the click count of a "down"; zero
	// counts by the double-click interval and distance.
	ClickCount int
	// PointerType is "mouse" (the default), "touch" or "pen".
	PointerType string
}

func (p *Page) hitElement(x, y float64) NodeID {
	p.Layout()
	id := p.ElementFromPoint(x, y)
	t := p.tree
	for id != NoNode && t.valid(id) && t.nodes[id].synth {
		id = t.nodes[id].parent
	}
	return id
}

func (p *Page) mouseEvent(typ string, target NodeID, in PointerInput, detail int, bubbles, cancelable bool) bool {
	st := p.in()
	return p.dispatchTrusted(target, typ, bubbles, cancelable, func(e *Event) {
		e.ClientX, e.ClientY = in.X, in.Y
		e.PageX, e.PageY = in.X+p.scrollX, in.Y+p.scrollY
		e.ScreenX, e.ScreenY = in.X+100, in.Y+200
		e.Button, e.Buttons, e.Detail, e.Modifiers = in.Button, st.buttons, detail, in.Mods
		e.PointerType = in.PointerType
		e.PointerID, e.IsPrimary = 1, true
		if st.buttons != 0 {
			e.Pressure = 0.5
		}
	})
}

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
func (p *Page) Hovered(id NodeID) bool {
	in := p.in()
	return in.hover != NoNode && isAncestorOrSelf(p.tree, id, in.hover)
}

// Active reports whether :active matches an element.
func (p *Page) Active(id NodeID) bool {
	in := p.in()
	return in.active != NoNode && isAncestorOrSelf(p.tree, id, in.active)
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
	return c != nil && (c.isTextEditable() || c.kind == ckSelectList)
}

// Pointer delivers a pointer event: movement, a press or a release. A press
// focuses the control under it, places the caret, changes a slider, opens a
// drop-down or selects a listbox row; the release that follows on the same
// element is a click, which activates checkboxes, radio buttons and
// buttons.
func (p *Page) Pointer(in PointerInput) {
	st := p.in()
	if in.PointerType == "" {
		in.PointerType = "mouse"
	}
	st.lastKey = false
	switch in.Action {
	case "leave", "cancel":
		if st.hover != NoNode {
			st.hover = NoNode
			p.restyleInteraction()
		}
		st.active = NoNode
		return
	case "move":
		if popup, ok := p.popupAt(in.X, in.Y); ok {
			st.hi = popup
			return
		}
		t := p.hitElement(in.X, in.Y)
		if t != st.hover {
			st.hover = t
			p.restyleInteraction()
		}
		p.dispatchTrusted(orBody(p, t), "pointermove", true, false, func(e *Event) { e.ClientX, e.ClientY, e.PointerType = in.X, in.Y, in.PointerType })
		p.mouseEvent("mousemove", orBody(p, t), in, 0, true, true)
		if st.drag != NoNode {
			p.dragSelect(in)
		}
		if st.dragRange != NoNode {
			p.rangeFromPointer(st.dragRange, in.X, true)
		}
	case "down":
		p.pointerDown(in)
	case "up":
		p.pointerUp(in)
	}
}

func orBody(p *Page, id NodeID) NodeID {
	if id != NoNode {
		return id
	}
	return NodeDocument
}

func (p *Page) pointerDown(in PointerInput) {
	st := p.in()
	// an open drop-down takes the press first
	if st.open != NoNode {
		if row, ok := p.popupAt(in.X, in.Y); ok {
			sel := st.open
			p.chooseOption(sel, row)
			st.open = NoNode
			return
		}
		st.open = NoNode
	}
	t := p.hitElement(in.X, in.Y)
	if t != st.hover {
		st.hover = t
	}
	count := in.ClickCount
	if count == 0 {
		if st.clicks > 0 && in.Button == st.downBtn && st.now-st.downT <= st.dblInterval && math.Abs(in.X-st.downX) <= st.dblDist && math.Abs(in.Y-st.downY) <= st.dblDist {
			count = st.clicks + 1
		} else {
			count = 1
		}
	}
	st.clicks, st.downT, st.downX, st.downY, st.downBtn = count, st.now, in.X, in.Y, in.Button
	st.buttons |= 1 << uint(in.Button)
	st.downTarget = t
	st.active = t
	target := orBody(p, t)
	p.dispatchTrusted(target, "pointerdown", true, true, func(e *Event) { e.ClientX, e.ClientY, e.PointerType = in.X, in.Y, in.PointerType })
	allowed := p.mouseEvent("mousedown", target, in, count, true, true)
	p.restyleInteraction()
	if !allowed || in.Button != 0 {
		return
	}
	// default action: focus the nearest focusable element, then the control's
	// own press behaviour
	var f NodeID
	for n := t; n != NoNode && p.tree.valid(n); n = p.tree.nodes[n].parent {
		if p.Focusable(n) {
			f = n
			break
		}
	}
	if f == NoNode {
		p.Blur()
	} else if st.focus != f {
		p.Focus(f, FocusOptions{FromPointer: true})
	}
	ctl := p.controlOf(t)
	c := p.control(ctl)
	if c == nil || p.IsDisabled(ctl) {
		return
	}
	switch c.kind {
	case ckText, ckTextarea:
		p.pressText(ctl, c, in, count)
	case ckRange:
		st.dragRange = ctl
		p.rangeFromPointer(ctl, in.X, false)
	case ckSelectMenu:
		if st.open == ctl {
			st.open = NoNode
		} else {
			st.open = ctl
			st.hi = c.selIndex
			if st.hi < 0 {
				st.hi = 0
			}
		}
	case ckSelectList:
		p.pressListbox(ctl, c, t, in)
	}
}

func (p *Page) pointerUp(in PointerInput) {
	st := p.in()
	t := p.hitElement(in.X, in.Y)
	target := orBody(p, t)
	st.buttons &^= 1 << uint(in.Button)
	p.dispatchTrusted(target, "pointerup", true, true, func(e *Event) { e.ClientX, e.ClientY, e.PointerType = in.X, in.Y, in.PointerType })
	p.mouseEvent("mouseup", target, in, st.clicks, true, true)
	drag, rg := st.drag, st.dragRange
	st.drag, st.dragRange = NoNode, NoNode
	st.active = NoNode
	if rg != NoNode {
		p.dispatchTrusted(rg, "change", true, false, nil)
	}
	_ = drag
	down := st.downTarget
	st.downTarget = NoNode
	if in.Button == 0 && t != NoNode && down != NoNode {
		// the click goes to the nearest common ancestor of press and release
		ct := t
		if down != t {
			ct = NoNode
			for a := down; a != NoNode && p.tree.valid(a); a = p.tree.nodes[a].parent {
				if isAncestorOrSelf(p.tree, a, t) {
					ct = a
					break
				}
			}
		}
		if ct != NoNode {
			p.clickAt(ct, in, st.clicks)
		}
	}
	p.restyleInteraction()
}

// clickAt dispatches a click (and dblclick) and runs the default action.
func (p *Page) clickAt(target NodeID, in PointerInput, count int) {
	ctl := p.controlOf(target)
	if c := p.control(ctl); c != nil && p.IsDisabled(ctl) && c.kind != ckOption {
		return
	}
	if !p.mouseEvent("click", target, in, count, true, true) {
		return
	}
	p.clickDefault(target, true)
	if count == 2 {
		p.mouseEvent("dblclick", target, in, 2, true, true)
	}
}

// Activate does what element.click() does: it dispatches a click with no
// pointer events and runs the element's activation behaviour.
func (p *Page) Activate(id NodeID) {
	p.refreshControls()
	if !p.tree.valid(id) {
		return
	}
	ctl := p.controlOf(id)
	if c := p.control(ctl); c != nil && p.IsDisabled(ctl) {
		return
	}
	pre := p.preActivate(ctl)
	ok := p.dispatchTrusted(id, "click", true, true, func(e *Event) { e.Trusted = false })
	p.postActivate(ctl, pre, ok)
	if ok {
		p.clickDefault(id, false)
	}
}

type activation struct {
	checked, indet bool
	group          []NodeID
	prev           []bool
	kind           ctlKind
}

// preActivate runs the legacy-pre-activation behaviour: a checkbox or radio
// button changes before click listeners run and is put back when one
// cancels the click (HTML Standard section 4.10.5.1.15).
func (p *Page) preActivate(id NodeID) *activation {
	c := p.control(id)
	if c == nil || (c.kind != ckCheckbox && c.kind != ckRadio) {
		return nil
	}
	a := &activation{checked: c.checked, indet: c.indet, kind: c.kind}
	switch c.kind {
	case ckCheckbox:
		c.checked = !c.checked
		c.indet = false
		c.indetDirty = true
		c.checkedDirty = true
	case ckRadio:
		a.group = p.radioGroup(id)
		for _, m := range a.group {
			a.prev = append(a.prev, p.control(m).checked)
		}
		for _, m := range a.group {
			mc := p.control(m)
			mc.checked = m == id
			mc.checkedDirty = true
		}
	}
	return a
}

func (p *Page) postActivate(id NodeID, a *activation, ok bool) {
	if a == nil {
		return
	}
	c := p.control(id)
	if !ok {
		c.checked, c.indet = a.checked, a.indet
		for i, m := range a.group {
			p.control(m).checked = a.prev[i]
		}
	} else {
		changed := a.kind == ckCheckbox || !a.checked
		if changed {
			p.dispatchTrusted(id, "input", true, false, nil)
			p.dispatchTrusted(id, "change", true, false, nil)
		}
	}
	p.restyleInteraction()
}

// clickDefault runs what a click does to the element it reached.
func (p *Page) clickDefault(target NodeID, fromPointer bool) {
	t := p.tree
	ctl := p.controlOf(target)
	c := p.control(ctl)
	if fromPointer && c != nil {
		switch c.kind {
		case ckCheckbox, ckRadio:
			pre := p.preActivate(ctl)
			// the click already ran; apply the activation after it, as the
			// listeners could not see the change (pointer clicks run
			// pre-activation before dispatch in browsers, so this path is
			// only taken for synthesized ordering)
			p.postActivate(ctl, pre, true)
			return
		}
	}
	if c != nil {
		switch c.kind {
		case ckButton, ckInputButton:
			p.buttonActivation(ctl, c)
			return
		}
	}
	// a label forwards the click to its control
	for a := target; a != NoNode && t.valid(a); a = t.nodes[a].parent {
		if t.nodes[a].tag == "label" {
			if lc := p.labelControl(a); lc != NoNode && lc != ctl && !isAncestorOrSelf(t, lc, target) {
				if p.Focusable(lc) {
					p.Focus(lc, FocusOptions{FromPointer: fromPointer})
				}
				p.Activate(lc)
			}
			return
		}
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

func (p *Page) buttonActivation(id NodeID, c *ctl) {
	typ := "submit"
	if c.kind == ckButton {
		if v, ok := p.tree.Attr(id, "type"); ok {
			switch asciiLower(trimHTMLSpace(v)) {
			case "button":
				typ = "button"
			case "reset":
				typ = "reset"
			}
		}
	} else {
		typ = c.typ
	}
	form := p.formOwner(id)
	if form == NoNode {
		return
	}
	switch typ {
	case "submit":
		if !p.tree.attrBool(form, "novalidate") && !p.tree.attrBool(id, "formnovalidate") {
			bad := false
			for i := 1; i < len(p.tree.nodes); i++ {
				n := NodeID(i)
				if p.tree.nodes[n].removed || p.control(n) == nil || p.formOwner(n) != form {
					continue
				}
				if v, _ := p.Validity(n); !v {
					bad = true
					p.dispatchTrusted(n, "invalid", false, true, nil)
				}
			}
			if bad {
				return
			}
		}
		p.dispatchTrusted(form, "submit", true, true, func(e *Event) { e.Submitter = id })
	case "reset":
		if p.dispatchTrusted(form, "reset", true, true, nil) {
			p.resetForm(form)
		}
	}
}

// resetForm restores the default state of a form's controls.
func (p *Page) resetForm(form NodeID) {
	for i := 1; i < len(p.tree.nodes); i++ {
		n := NodeID(i)
		c := p.control(n)
		if p.tree.nodes[n].removed || c == nil || p.formOwner(n) != form {
			continue
		}
		fresh := &ctl{kind: c.kind, typ: c.typ, selIndex: -1, kidText: c.kidText, kidPH: c.kidPH, kidPHT: c.kidPHT}
		p.forms.ctls[n] = fresh
		p.initControl(n, fresh)
	}
	p.refreshControls()
	p.restyleInteraction()
}

// ---- text pressing and dragging --------------------------------------------

func (p *Page) offsetAtPoint(id NodeID, c *ctl, x, y float64) int {
	cp, ok := p.CaretFromPoint(x, y)
	if ok && cp.InText && cp.Text == c.kidText {
		return cp.Offset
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
	case in.Mods&ModShift != 0 && count == 1:
		c.setSel(c.selA, off)
	case count == 2:
		a, b := wordAt(c.value, off)
		c.setSel(a, b)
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
	p.keepCaretVisible(id, c)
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
	if c == nil || !ok || p.IsDisabled(id) {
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
	if i < 0 || i >= len(opts) || p.IsDisabled(opts[i]) {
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
	opts := p.selectOptions(sel)
	idx := -1
	for i, o := range opts {
		if isAncestorOrSelf(p.tree, o, hit) {
			idx = i
		}
	}
	if idx < 0 || p.IsDisabled(opts[idx]) {
		return
	}
	multi := p.tree.attrBool(sel, "multiple")
	anchor, has := p.in().lineAnchor[sel]
	if !has {
		anchor = idx
	}
	var set []int
	switch {
	case multi && in.Mods&ModShift != 0:
		a, b := anchor, idx
		if a > b {
			a, b = b, a
		}
		for i := a; i <= b; i++ {
			if !p.IsDisabled(opts[i]) {
				set = append(set, i)
			}
		}
	case multi && in.Mods&(ModControl|ModMeta) != 0:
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
func (p *Page) selectKey(id NodeID, c *ctl, key string, mods int) bool {
	in := p.in()
	opts := p.selectOptions(id)
	n := len(opts)
	if n == 0 {
		return false
	}
	enabled := func(i int) bool { return i >= 0 && i < n && !p.IsDisabled(opts[i]) }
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
		} else if key == " " {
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
		if p.IsDisabled(opts[i]) {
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

// KeyInput is a key event from the host.
type KeyInput struct {
	// Key is the KeyboardEvent.key value, Code the key's code.
	Key, Code string
	// Mods is the modifier bitmask.
	Mods int
	// Repeat marks an auto-repeated press; Location is the key's location.
	Repeat   bool
	Location int
}

// KeyDown delivers a key press. The page dispatches keydown at the focused
// element (or the document) and, unless a listener cancels it, does what the
// key does: moves focus on Tab, edits text, toggles a checkbox or radio
// button, steps a slider, changes a select's selection, and so on.
func (p *Page) KeyDown(k KeyInput) {
	st := p.in()
	st.lastKey = true
	target := st.focus
	if target == NoNode {
		target = NodeDocument
	}
	if k.Code == "" {
		k.Code = defaultCode(k.Key)
	}
	ok := p.dispatchTrusted(target, "keydown", true, true, func(e *Event) {
		e.Key, e.Code, e.Modifiers, e.Repeat, e.Location = k.Key, k.Code, k.Mods, k.Repeat, k.Location
		e.IsComposing = p.composing(st.focus)
	})
	p.restyleInteraction()
	if !ok || st.focus == NoNode && k.Key != "Tab" {
		return
	}
	if c := p.control(st.focus); c != nil && c.comp != nil {
		return // keys during a composition belong to the input method
	}
	p.keyDefault(k)
}

func (p *Page) composing(id NodeID) bool {
	c := p.control(id)
	return c != nil && c.comp != nil
}

// KeyUp delivers a key release (and the activation a Space or Enter key
// performs on release).
func (p *Page) KeyUp(k KeyInput) {
	st := p.in()
	target := st.focus
	if target == NoNode {
		target = NodeDocument
	}
	if k.Code == "" {
		k.Code = defaultCode(k.Key)
	}
	ok := p.dispatchTrusted(target, "keyup", true, true, func(e *Event) {
		e.Key, e.Code, e.Modifiers, e.Location = k.Key, k.Code, k.Mods, k.Location
	})
	if !ok || st.focus == NoNode {
		return
	}
	c := p.control(st.focus)
	if c == nil || k.Mods&(ModControl|ModAlt|ModMeta) != 0 {
		return
	}
	if k.Key == " " {
		switch c.kind {
		case ckCheckbox, ckRadio, ckButton, ckInputButton:
			if !(c.kind == ckRadio && c.checked) {
				p.Activate(st.focus)
			}
		}
	}
}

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

func (p *Page) keyDefault(k KeyInput) {
	st := p.in()
	if k.Key == "Tab" && k.Mods&(ModControl|ModAlt|ModMeta) == 0 {
		p.tabFocus(k.Mods&ModShift != 0)
		return
	}
	id := st.focus
	c := p.control(id)
	if c == nil {
		return
	}
	if p.IsDisabled(id) {
		return
	}
	switch c.kind {
	case ckText, ckTextarea:
		p.textKey(id, c, k.Key, k.Mods)
		p.touchControl(id, c)
		st.caretT = st.now
	case ckCheckbox:
	case ckRadio:
		var d int
		switch k.Key {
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
						if !p.IsDisabled(n) && p.visibleBox(n) {
							p.Focus(n, FocusOptions{FromKeyboard: true})
							p.Activate(n)
							return
						}
					}
				}
			}
		}
	case ckButton, ckInputButton:
		if k.Key == "Enter" {
			p.Activate(id)
		}
	case ckRange:
		p.rangeKey(id, c, k)
	case ckSelectMenu, ckSelectList:
		p.selectKey(id, c, k.Key, k.Mods)
	}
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

func (p *Page) tabFocus(back bool) {
	st := p.in()
	order := p.TabOrder()
	if len(order) == 0 {
		return
	}
	cur := -1
	for i, n := range order {
		if n == st.focus {
			cur = i
		}
	}
	if cur < 0 && st.focus != NoNode {
		// a focus outside the order (a radio group member): continue from its
		// position in tree order
		cur = p.insertionIndex(order, st.focus, back)
	}
	var next int
	switch {
	case cur < 0 && !back:
		next = 0
	case cur < 0:
		next = len(order) - 1
	case back:
		next = cur - 1
	default:
		next = cur + 1
	}
	if next < 0 || next >= len(order) {
		p.Blur() // focus leaves the page
		return
	}
	n := order[next]
	sel := false
	if c := p.control(n); c != nil && c.kind == ckText {
		sel = true
	}
	p.Focus(n, FocusOptions{FromKeyboard: true, SelectAll: sel})
}

func (p *Page) insertionIndex(order []NodeID, id NodeID, back bool) int {
	pos := func(n NodeID) int { return int(n) }
	best := -1
	for i, n := range order {
		if pos(n) <= pos(id) {
			best = i
		}
	}
	if back {
		return best + 1
	}
	return best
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
		c.value = sanitizeText(c.typ, v)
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
// setSelectionRange does; backward puts the anchor at the end.
func (p *Page) SetSelectionRange(id NodeID, start, end int, backward bool) {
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
	if backward {
		c.setSel(end, start)
	} else {
		c.setSel(start, end)
	}
	c.lastEdit = ""
	p.in().caretT = p.in().now
	p.keepCaretVisible(id, c)
}

// ---- validity ----------------------------------------------------------------

// Validity returns whether a control satisfies its constraints and the names
// of the ValidityState flags that are true, sorted (HTML Standard section
// 4.10.20).
func (p *Page) Validity(id NodeID) (valid bool, flags []string) {
	p.refreshControls()
	c := p.control(id)
	t := p.tree
	if c == nil {
		return true, nil
	}
	if p.IsDisabled(id) || t.attrBool(id, "readonly") && c.isTextEditable() {
		return true, nil
	}
	add := func(f string) { flags = append(flags, f) }
	required := t.attrBool(id, "required")
	switch c.kind {
	case ckText:
		v := c.value
		if required && v == "" {
			add("valueMissing")
		}
		if v != "" {
			switch c.typ {
			case "email":
				if !validEmail(v) {
					add("typeMismatch")
				}
			case "url":
				if !validURL(v) {
					add("typeMismatch")
				}
			case "number":
				f, ok := parseValidFloat(v)
				if !ok {
					add("badInput")
				} else {
					if mn, ok := t.numAttr(id, "min"); ok && f < mn {
						add("rangeUnderflow")
					}
					if mx, ok := t.numAttr(id, "max"); ok && f > mx {
						add("rangeOverflow")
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
							add("stepMismatch")
						}
					}
				}
			}
			if pat, ok := t.Attr(id, "pattern"); ok && c.typ != "number" {
				if !p.formsOf().patternMatches(pat, v) {
					add("patternMismatch")
				}
			}
			if c.dirty {
				if ml := p.maxLength(id); ml >= 0 && utf16Len(v) > ml {
					add("tooLong")
				}
				if v2, ok := t.Attr(id, "minlength"); ok {
					if mn, ok := hintNonNeg(v2); ok && utf16Len(v) < mn {
						add("tooShort")
					}
				}
			}
		}
	case ckTextarea:
		if required && c.value == "" {
			add("valueMissing")
		}
	case ckCheckbox:
		if required && !c.checked {
			add("valueMissing")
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
				add("valueMissing")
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
				add("valueMissing")
			}
		}
	case ckRange:
		// the value is always sanitized into range
	default:
		return true, nil
	}
	sort.Strings(flags)
	return len(flags) == 0, flags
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
