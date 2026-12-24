package onerender

import "math"

// KeyInput is a key event from the host.
type KeyInput struct {
	// Key is the KeyboardEvent.key value, Code the key's code.
	Key, Code string
	// Modifiers are the modifier keys held.
	Modifiers Modifiers
	// Repeat marks an auto-repeated press; Location is the key's location
	// (UI Events section 3.7.3: 0 standard, 1 left, 2 right, 3 numpad).
	Repeat   bool
	Location int
	// TextFollows marks a key whose character the host sends next as a
	// separate text event ([Page.InsertText]), as Win32, Wayland and X11 do
	// for a typed letter. The key fires keydown and keypress with isComposing
	// false and honours the page's preventDefault, but edits nothing itself;
	// the InsertText that follows inserts the character with one beforeinput
	// and one input, or does nothing when the page cancelled the key (UI Events
	// section 3.7, keyboard event order). A host need not report ordinary
	// typing as a composition.
	TextFollows bool
}

// keyTarget is where key events go: the focused element, else the body (or
// the root element of a document with none).
func (p *Page) keyTarget() NodeID {
	if f := p.in().focus; f != NoNode {
		return f
	}
	t := p.tree
	if t.valid(t.root) {
		for ch := t.nodes[t.root].first; ch != NoNode; ch = t.nodes[ch].next {
			if t.nodes[ch].tag == "body" && !t.nodes[ch].synth {
				return ch
			}
		}
	}
	if t.valid(t.root) {
		return t.root
	}
	return NodeDocument
}

// KeyDown delivers a key press. The page dispatches keydown at the focused
// element (or the body) and, unless a listener cancels it, keypress for a key
// that makes a character and then does what the key does: moves focus on Tab,
// edits text, toggles a checkbox or radio button, steps a slider, changes a
// select's selection, scrolls the page, and so on (UI Events section 3.7).
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) KeyDown(k KeyInput) Change {
	m := p.markFrame()
	p.keyDown(k)
	return p.changeSince(m)
}

func (p *Page) keyDown(k KeyInput) {
	if c := p.focusedFrame(); c != nil {
		// Keys go to the document that holds focus.
		p.routeToChild(c, func() { c.keyDown(k) })
		return
	}
	st := p.in()
	st.lastKey = true
	if xd := st.xd; xd != nil && xd.internal && k.Key == "Escape" {
		// The drag takes the key, its release too.
		p.abortDrag(xd)
		st.dropUp = true
		return
	}
	if k.Key != "Escape" {
		st.activation = true
		st.groupActivation = true
	}
	st.textAfterKey = 0
	p.dismissBubble()
	// A release the host never sent does not hold back the next press.
	st.dropUp = false
	if st.chgPending {
		st.chgPending = false
		p.dispatchTrusted(st.chgID, "change", true, false, nil)
	}
	if k.Code == "" {
		k.Code = defaultCode(k.Key)
	}
	if oc := p.control(st.open); oc != nil && st.open != st.focus && oc.pop != nil && (oc.dt != nil || oc.kind == ckColor) && k.Key != "Tab" {
		// A picker a host opened has the keys while the focus is elsewhere;
		// its release reaches the page.
		p.pickerKey(st.open, oc, k)
		p.restyleInteraction()
		return
	}
	if g := p.popupGrab(k); g != grabNone {
		// A popup that is open (or opens on this key) takes the key before
		// the page sees it.
		p.keyDefault(k)
		// A popup that stays open keeps the release too; one the key closed
		// lets it through.
		st.dropUp = g == grabBoth || st.open == st.focus && st.open != NoNode
		p.restyleInteraction()
		return
	}
	target := p.keyTarget()
	fill := func(e *Event) {
		e.Key, e.Code, e.Modifiers, e.Repeat, e.Location = k.Key, k.Code, k.Modifiers, k.Repeat, k.Location
		e.IsComposing = !k.TextFollows && p.composing(st.focus)
	}
	cancelable := true
	if c := p.control(st.focus); c != nil && k.Key == "Enter" && st.open == st.focus && c.kind == ckText && c.dt == nil && c.pop != nil && c.pop.cur >= 0 {
		// The native suggestion list takes the Enter that picks from it:
		// the page sees it, but it cannot cancel the pick.
		cancelable, st.upPlain = false, true
	}
	focused := st.focus
	ok := p.dispatchTrusted(target, "keydown", true, cancelable, fill)
	p.syncAfterListeners()
	if k.Key == " " && !k.Repeat {
		// Space activates on release, and only where it went down.
		st.spaceOn = NoNode
		if ok {
			st.spaceOn = focused
		}
	}
	p.restyleInteraction()
	if k.TextFollows {
		// The host sends the character as text next; this key only tells the
		// page about the press.
		st.textAfterKey = 1
		if !ok || makesCharacter(k) && !p.dispatchTrusted(target, "keypress", true, true, fill) {
			st.textAfterKey = -1
		}
		return
	}
	if !ok {
		return
	}
	if c := p.control(st.focus); c != nil && c.comp != nil || p.docComposing() && !p.movesCaret(k) {
		return // keys during a composition belong to the input method
	}
	if makesCharacter(k) && !p.dispatchTrusted(target, "keypress", true, true, fill) {
		return
	}
	p.syncAfterListeners()
	wasOpen := st.open
	p.keyDefault(k)
	if st.open != wasOpen {
		p.restyleInteraction() // :open follows the drop-down or picker
	}
	if st.open != wasOpen && st.open == st.focus && st.open != NoNode {
		// A picker or list a key opened keeps the matching key release.
		if c := p.control(st.open); c != nil && (c.dt != nil || c.kind == ckColor || c.kind == ckSelectMenu) {
			st.dropUp = true
		}
	}
}

// The ways an open popup takes a key.
const (
	grabNone = iota
	// grabDown: the key press goes to the popup, the release reaches the page.
	grabDown
	// grabBoth: neither the press nor the release reaches the page.
	grabBoth
)

// popupGrab says whether a popup takes a key press instead of the page, as a
// native popup window does: a date or colour picker takes every key but Tab,
// and a suggestion list takes the arrows that move in it and Escape.
func (p *Page) popupGrab(k KeyInput) int {
	st := p.in()
	c := p.control(st.focus)
	if c == nil || k.Key == "Tab" || p.Disabled(st.focus) {
		return grabNone
	}
	if st.open == st.focus && c.pop != nil {
		switch {
		case c.dt != nil || c.kind == ckColor:
			return grabDown
		case c.kind == ckText:
			switch k.Key {
			case "Escape", "ArrowDown", "ArrowUp":
				return grabBoth
			}
		}
		return grabNone
	}
	if c.kind == ckText && c.dt == nil && k.Key == "ArrowDown" && k.Modifiers&(ModControl|ModAlt|ModMeta) == 0 && c.typ != "number" &&
		c.value != "" && len(p.datalistMatches(st.focus, c)) > 0 {
		return grabBoth
	}
	return grabNone
}

// makesCharacter reports whether a key press produces a character, and so a
// keypress event: a one-character key without Control, Alt or Meta, and
// Enter.
func makesCharacter(k KeyInput) bool {
	if k.Modifiers&(ModControl|ModAlt|ModMeta) != 0 {
		return false
	}
	return k.Key == "Enter" || len([]rune(k.Key)) == 1
}

func (p *Page) composing(id NodeID) bool {
	c := p.control(id)
	return c != nil && c.comp != nil || p.docComposing()
}

// KeyUp delivers a key release (and the activation a Space or Enter key
// performs on release).
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) KeyUp(k KeyInput) Change {
	m := p.markFrame()
	p.keyUp(k)
	return p.changeSince(m)
}

func (p *Page) keyUp(k KeyInput) {
	if c := p.focusedFrame(); c != nil {
		p.routeToChild(c, func() { c.keyUp(k) })
		return
	}
	st := p.in()
	if st.dropUp {
		st.dropUp = false
		return
	}
	if k.Code == "" {
		k.Code = defaultCode(k.Key)
	}
	cancelable := !st.upPlain
	st.upPlain = false
	ok := p.dispatchTrusted(p.keyTarget(), "keyup", true, cancelable, func(e *Event) {
		e.Key, e.Code, e.Modifiers, e.Location = k.Key, k.Code, k.Modifiers, k.Location
		e.IsComposing = p.composing(st.focus)
	})
	if st.chgPending {
		st.chgPending = false
		p.dispatchTrusted(st.chgID, "change", true, false, nil)
	}
	p.syncAfterListeners()
	if !ok || st.focus == NoNode {
		return
	}
	if k.Key == " " {
		on := st.spaceOn
		st.spaceOn = NoNode
		if on != st.focus {
			return
		}
	}
	if k.Key == " " && k.Modifiers&(ModControl|ModAlt|ModMeta) == 0 && p.takesSummaryKeys(st.focus) {
		p.activateSummary(st.focus)
		return
	}
	c := p.control(st.focus)
	if c == nil || k.Modifiers&(ModControl|ModAlt|ModMeta) != 0 {
		return
	}
	if k.Key == " " {
		switch c.kind {
		case ckCheckbox, ckRadio, ckButton, ckInputButton, ckImage, ckFile, ckColor:
			if !(c.kind == ckRadio && c.checked) {
				p.userActivate(st.focus)
			}
		}
	}
}

func (p *Page) keyDefault(k KeyInput) {
	if k.Key == "Escape" && k.Modifiers&(ModControl|ModAlt|ModMeta|ModShift) == 0 && p.in().open == NoNode && p.RequestClose() {
		return
	}
	if k.Key == "Tab" && k.Modifiers&(ModControl|ModAlt|ModMeta) == 0 {
		if p.mediaTab(k.Modifiers&ModShift != 0) {
			return
		}
		if p.fieldTab(k.Modifiers&ModShift != 0) {
			return
		}
		p.closePopupOf(p.in().focus)
		p.tabFocus(k.Modifiers&ModShift != 0)
		return
	}
	if p.mediaKey(k) || p.scrollNavKey(k) || p.summaryKey(k) {
		return
	}
	if p.editKey(k) {
		return
	}
	if p.controlKey(k) {
		return
	}
	if k.Modifiers&(ModControl|ModMeta) != 0 && k.Modifiers&(ModAlt|ModShift) == 0 {
		switch k.Key {
		case "a", "A":
			p.SelectAll()
			return
		case "c", "C":
			p.Copy()
			return
		}
	}
	p.keyScroll(k)
}

// pageStep is the distance a page key scrolls a scroller whose scrollport is
// ch tall: the page fraction of it, cut down to whole device pixels so the
// content stays on the pixel grid it was painted on (CSSOM View section 6.1
// leaves the amount to the user agent; observed in browsers).
func (p *Page) pageStep(frac, ch float64) float64 {
	dpr := p.opts.DevicePixelRatio
	if dpr <= 0 {
		dpr = 1
	}
	return math.Floor(float64(frac*ch)*dpr) / dpr
}

// keyScroll scrolls with a key the focused element did not use: the arrows by
// one line, PageUp, PageDown and Space by a page, Home and End to the ends.
// With nothing focused it starts at the node last pressed or set as the
// navigation starting point. The nearest scroll container there that can move
// scrolls, then its ancestors, then the viewport; in a nested document what
// nothing can scroll passes on from the frame element.
func (p *Page) keyScroll(k KeyInput) {
	if k.Modifiers&(ModControl|ModAlt|ModMeta) != 0 {
		return
	}
	var dxLine, dyLine, dyPage float64
	toEnd := 0
	switch k.Key {
	case "ArrowDown":
		dyLine = 1
	case "ArrowUp":
		dyLine = -1
	case "ArrowRight":
		dxLine = 1
	case "ArrowLeft":
		dxLine = -1
	case "PageDown":
		dyPage = 1
	case "PageUp":
		dyPage = -1
	case " ":
		dyPage = 1
		if k.Modifiers&ModShift != 0 {
			dyPage = -1
		}
	case "Home":
		toEnd = -1
	case "End":
		toEnd = 1
	default:
		return
	}
	if (k.Key == "Home" || k.Key == "End") && k.Modifiers&ModShift != 0 {
		return
	}
	n := p.keyScrollStart()
	for depth := 0; depth <= maxFrameDepth; depth++ {
		for ; n != NoNode && p.tree.valid(n); n = p.tree.nodes[n].parent {
			if n != p.tree.root && p.keyScrollBy(n, dxLine, dyLine, dyPage, toEnd) {
				return
			}
		}
		if p.keyScrollBy(p.tree.root, dxLine, dyLine, dyPage, toEnd) || p.host == nil {
			return
		}
		p, n = p.host.parent, p.host.el
	}
}

// keyScrollStart is where a scrolling key begins to look for a scroller: the
// focused element, else the sequential focus navigation starting point (HTML
// Standard section 6.6.3), which a press on plain content sets (observed in
// browsers).
func (p *Page) keyScrollStart() NodeID {
	st := p.in()
	if st.focus == NoNode && st.hasNav && p.tree.valid(st.navStart) && !p.tree.nodes[st.navStart].removed {
		return st.navStart
	}
	return p.keyTarget()
}

// keyScrollBy scrolls one scroller by a key's amount when it can move that
// way, and reports whether it did.
func (p *Page) keyScrollBy(id NodeID, dxLine, dyLine, dyPage float64, toEnd int) bool {
	f := p.boxFragment(id)
	if f == nil || f.scr == nil {
		return false
	}
	opt := p.in().opts
	sd := f.scr
	ox, oy := p.scrollOf(id, sd)
	nx, ny := ox, oy
	switch {
	case toEnd != 0 && sd.userY:
		if toEnd < 0 {
			ny = sd.loY
		} else {
			ny = sd.hiY
		}
	case dyPage != 0 && sd.userY:
		ny = oy + dyPage*p.pageStep(opt.PageScrollFraction, sd.ch)
	case dyLine != 0 && sd.userY:
		ny = oy + dyLine*opt.LineScrollPixels
	case dxLine != 0 && sd.userX:
		nx = ox + dxLine*opt.LineScrollPixels
	}
	ny, nx = sd.clampY(ny), sd.clampX(nx)
	if nx == ox && ny == oy {
		return false
	}
	p.scrollToRaw(id, nx, ny)
	p.snapAfterScroll(id, nx-ox, ny-oy, true)
	p.in().keyScrolled = true
	return true
}

// tabFocus moves sequential focus (HTML Standard section 6.6.3). Leaving the
// first or last stop takes focus out of the page, which the window sees as a
// blur; the next Tab comes back in. With InputOptions.WrapTabNavigation the
// ends wrap round instead, and with InputOptions.ShiftTabLeavesPage focus
// stays out backwards too.
func (p *Page) tabFocus(back bool) { p.tabStepFrom(p.in().focus, back) }

// tabStepFrom moves focus to the next stop after an element (or the previous
// one when back is set), going through the nested documents of frame elements
// on the way. A nested document that runs out of stops hands the step to its
// embedder.
func (p *Page) tabStepFrom(from NodeID, back bool) {
	st := p.in()
	order := p.tabOrder(true)
	if len(order) == 0 {
		if p.host != nil {
			p.exitToEmbedder(back)
		}
		return
	}
	cur := -1
	for i, n := range order {
		if n == from {
			cur = i
		}
	}
	if from == NoNode && st.hasNav && p.tree.valid(st.navStart) && !p.tree.nodes[st.navStart].removed {
		// Nothing has focus: continue from the starting point, the node last
		// pressed or set by the host (HTML Standard section 6.6.3).
		cur = p.insertionIndex(order, st.navStart, back)
	}
	st.hasNav = false
	if cur < 0 && from != NoNode {
		// a focus outside the order (a radio group member): continue from its
		// position in tree order
		cur = p.insertionIndex(order, from, back)
	}
	for steps := 0; steps <= len(order); steps++ {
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
			if st.opts.WrapTabNavigation {
				next = (next + len(order)) % len(order)
			} else {
				if p.host != nil {
					p.exitToEmbedder(back)
					return
				}
				p.leavePage()
				if !back || st.opts.ShiftTabLeavesPage || len(order) == 1 && order[0] == from {
					// With one stop only, handing focus back would put it on
					// the control that was just left: the page stays left.
					return
				}
				// Backwards, the browser's own controls hand focus straight back
				// to the last stop (observed in headless browsers).
				next = len(order) - 1
			}
		}
		p.enterPage()
		if p.focusStop(order[next], back) {
			return
		}
		// A frame with nothing to focus is passed over.
		cur = next
	}
}

// leavePage takes focus out of the page: the focused element blurs and the
// window loses focus.
func (p *Page) leavePage() {
	st := p.in()
	p.Blur()
	if !st.pageBlurred {
		st.pageBlurred = true
		p.dispatchTrusted(NodeWindow, "blur", false, false, nil)
	}
}

// enterPage gives the window focus back when the page had lost it.
func (p *Page) enterPage() {
	st := p.in()
	if st.pageBlurred {
		st.pageBlurred = false
		p.dispatchTrusted(NodeWindow, "focus", false, false, nil)
	}
}

// trackSelection runs an operation on a text control's selection and, when
// the selection changed, dispatches the events that follow: select for a
// non-empty selection and selectionchange (UI Events; HTML Standard section
// 4.10.5.5).
func (p *Page) trackSelection(id NodeID, c *ctl, op func()) {
	a0, f0 := c.selA, c.selF
	op()
	if c.selA == a0 && c.selF == f0 {
		return
	}
	if c.selA != c.selF {
		p.dispatchTrusted(id, "select", true, false, nil)
	}
	p.dispatchTrusted(id, "selectionchange", true, false, nil)
}
