package onerender

import "math"

// PointerAction says what a [PointerInput] does. The zero value is a move.
type PointerAction uint8

// The pointer actions.
const (
	// PointerMove moves the pointer; with a button held it drags.
	PointerMove PointerAction = iota
	// PointerDown presses a button.
	PointerDown
	// PointerUp releases a button.
	PointerUp
	// PointerCancel cancels the touch or pen in progress.
	PointerCancel
	// PointerLeave means the pointer left the window.
	PointerLeave
)

// PointerType is the kind of device a pointer is. The zero value is a mouse.
type PointerType uint8

// The pointer types, as the PointerEvent pointerType attribute names them.
const (
	PointerMouse PointerType = iota
	PointerTouch
	PointerPen
)

// PointerInput is one pointer event from the host. The zero value is a mouse
// move to (0, 0).
type PointerInput struct {
	// Action is what the pointer does.
	Action PointerAction
	// X and Y are the position in viewport px.
	X, Y float64
	// Button is the DOM button number (0 primary, 1 auxiliary, 2 secondary,
	// 3 back, 4 forward).
	Button int
	// Modifiers are the modifier keys held.
	Modifiers Modifiers
	// ClickCount, when not zero, is the click count of a "down"; zero
	// counts by the double-click interval and distance.
	ClickCount int
	// PointerType is the device kind; the zero value is a mouse.
	PointerType PointerType

	// The rest describes a pen or a contact, and pointer events report it in
	// the [Event] fields of the same names (Pointer Events 3). Values outside
	// a range are brought into it; a NaN reads as zero.

	// Pressure is the normal pressure from 0 to 1. Zero means the host does
	// not give one: events report 0.5 while a button is down (1 for a touch
	// contact) and 0 otherwise. It counts only while a button is
	// down: events of a hover, a release or a "cancel" report 0 whatever
	// is given (observed in browsers).
	Pressure float64
	// TangentialPressure is the barrel pressure from -1 to 1; zero is none.
	TangentialPressure float64
	// TiltX and TiltY are the angles in degrees from -90 to 90 between the
	// pen and the vertical, towards the right and towards the user; events
	// report them in whole degrees. Zero is upright.
	TiltX, TiltY float64
	// Twist is the clockwise rotation of the pen about its own axis in
	// degrees; events report it in whole degrees from 0 to 359, an angle
	// outside that turned into it. Zero is none.
	Twist float64
	// Width and Height are the size of the contact in CSS px. Zero, a
	// negative or a non-finite value means 1, as for a device that cannot
	// measure the contact.
	Width, Height float64
}

// buttonMask is the bit of MouseEvent.buttons a button sets (UI Events
// section 3.5.1): the middle and secondary buttons swap places against
// the button numbers.
func buttonMask(b int) int {
	switch b {
	case 0:
		return 1
	case 1:
		return 4
	case 2:
		return 2
	case 3:
		return 8
	case 4:
		return 16
	}
	return 0
}

// ptrEvent describes the pointer event being made: the fields the page
// fills the same way for every pointer and mouse event of one input.
type ptrEvent struct {
	in       PointerInput
	button   int // MouseEvent.button for pointer events: -1 for a move
	detail   int
	related  NodeID
	pointer  int     // pointerId
	pressure float64 // pressure while the pointer is down
	buttons  int
	// secondary marks a pointer that is not the primary one of its type: a
	// second finger.
	secondary bool
}

func (p *Page) hitElement(x, y float64) NodeID {
	p.Layout()
	if x < 0 || y < 0 || x >= p.opts.Width || y >= p.opts.Height {
		return NoNode
	}
	return p.ElementFromPoint(x, y)
}

func orBody(p *Page, id NodeID) NodeID {
	if id != NoNode {
		return id
	}
	return NodeDocument
}

// fireMouse dispatches a mouse event, or a pointer event for a type that
// starts with "pointer".
func (p *Page) fireMouse(typ string, target NodeID, e ptrEvent, bubbles, cancelable bool) bool {
	isPtr := isPointerEventType(typ)
	if typ == "mousedown" || typ == "mouseup" {
		// A disabled form control gets no mouse button events; the pointer
		// events still reach it (observed in browsers).
		if ctl := p.controlOf(target); ctl != NoNode {
			if c := p.control(ctl); c != nil && c.kind != ckOption && p.Disabled(ctl) {
				return true
			}
		}
	}
	return p.dispatchTrusted(target, typ, bubbles, cancelable, func(ev *Event) {
		in := e.in
		ev.ClientX, ev.ClientY = in.X, in.Y
		if !isPtr {
			// Browsers give the legacy mouse events whole-pixel coordinates;
			// pointer events keep the fraction (observed in browsers).
			ev.ClientX, ev.ClientY = math.Trunc(in.X), math.Trunc(in.Y)
		}
		ev.PageX, ev.PageY = ev.ClientX+p.scrollX, ev.ClientY+p.scrollY
		ev.Buttons, ev.Modifiers = e.buttons, in.Modifiers
		ev.RelatedTarget = e.related
		if ev.RelatedTarget == 0 {
			ev.RelatedTarget = NoNode
		}
		if isPtr {
			ev.Button = e.button
			ev.PointerID, ev.IsPrimary, ev.PointerType = e.pointer, !e.secondary, in.PointerType.String()
			ev.fillPointer(&in, e.pressure)
			return
		}
		ev.Button = 0
		if e.button >= 0 {
			ev.Button = e.button
		}
		ev.Detail = e.detail
		ev.fromPointer = typ == EventClick
		ev.ptrX, ev.ptrY = in.X, in.Y
	})
}

// ancestors returns an element and its ancestors, innermost first.
func (p *Page) ancestors(id NodeID) []NodeID {
	var out []NodeID
	t := p.tree
	for n := id; n != NoNode && t.valid(n) && len(out) < 4096; n = t.nodes[n].parent {
		if t.nodes[n].synth {
			continue
		}
		out = append(out, n)
	}
	if id != NoNode {
		// The document is the outermost ancestor: it gets enter and leave
		// events too, though browsers' recorders usually skip them.
		out = append(out, NodeDocument)
	}
	return out
}

// crossing dispatches the events of the pointer moving from one element to
// another (UI Events section 3.6, mouse event order; Pointer Events section
// 9.1): out and leave at the old element and the ancestors the new one is not
// inside, then over and enter at the new element and its ancestors the old one
// was not inside. kinds is 1 for pointer events, 2 for mouse events, 3 for both. The pointer events of each pair come before the mouse events
// (observed in browsers). A moving pointer ends with a move event.
func (p *Page) crossing(from, to NodeID, e ptrEvent, kinds int) {
	p.crossingFrom(from, p.ancestors(from), to, e, kinds)
}

// crossingFrom is crossing with the chain of elements the pointer was in given:
// when the element it was over is gone, the chain holds those of its ancestors
// that are left, and no out event is sent.
func (p *Page) crossingFrom(from NodeID, oldChain []NodeID, to NodeID, e ptrEvent, kinds int) {
	if from == to {
		return
	}
	newChain := p.ancestors(to)
	inNew := map[NodeID]bool{}
	for _, n := range newChain {
		inNew[n] = true
	}
	inOld := map[NodeID]bool{}
	for _, n := range oldChain {
		inOld[n] = true
	}
	var leaves, enters []NodeID
	for _, n := range oldChain {
		if !inNew[n] {
			leaves = append(leaves, n)
		}
	}
	for i := len(newChain) - 1; i >= 0; i-- {
		if !inOld[newChain[i]] {
			enters = append(enters, newChain[i])
		}
	}
	for pass := 0; pass < 2; pass++ {
		if kinds&(1<<pass) == 0 {
			continue
		}
		pre, outT, leaveT, overT, enterT := "pointer", "pointerout", "pointerleave", "pointerover", "pointerenter"
		if pass == 1 {
			pre, outT, leaveT, overT, enterT = "mouse", "mouseout", "mouseleave", "mouseover", "mouseenter"
		}
		_ = pre
		if from != NoNode {
			ev := e
			ev.related = to
			if p.rooted(from) {
				p.fireMouse(outT, from, ev, true, true)
			}
			for _, n := range leaves {
				p.fireMouse(leaveT, n, ev, false, false)
			}
		}
		if to != NoNode {
			ev := e
			ev.related = from
			if from != NoNode && !p.rooted(from) && len(oldChain) > 0 {
				// the element is gone; browsers name its nearest ancestor that is left
				ev.related = oldChain[0]
			}
			p.fireMouse(overT, to, ev, true, true)
			for _, n := range enters {
				p.fireMouse(enterT, n, ev, false, false)
			}
		}
	}
}

// Pointer delivers a pointer event: movement, a press or a release. The page
// dispatches the pointer events and then the compatibility mouse events (UI
// Events section 3.6; Pointer Events section 9). A press focuses the control
// under it, places the caret, changes a slider, opens a drop-down or selects
// a listbox row; the release that follows on the same element is a click,
// which activates checkboxes, radio buttons and buttons. A touch pointer
// makes its mouse events when it lifts; a pen hovers and makes its mouse
// events as they happen, as a mouse does, with a pointerId of its own.
//
// Input over an iframe, object or embed that shows a document belongs to that
// document (see [Page.FrameDocument]): its elements get the events with
// coordinates in its own viewport and a press focuses it. The embedder sees
// the pointer enter, leave and hover the frame element, and no other pointer
// event for input inside the frame, as in the DOM an event does not propagate
// out of its document. A press that began inside a frame stays with it until
// the buttons are released.
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) Pointer(in PointerInput) Change {
	m := p.markFrame()
	p.pointer(in)
	return p.changeSince(m)
}

func (p *Page) pointer(in PointerInput) {
	if p.pointerFrames(in) {
		return
	}
	if p.resizePointer(in) {
		return
	}
	st := p.in()
	st.lastKey = false
	st.removedOnRelease = 0
	if in.Action == PointerUp && in.PointerType == PointerMouse {
		defer func() {
			if st.hover != NoNode && !p.rooted(st.hover) {
				st.removedOnRelease = in.Button + 1
			}
		}()
	}
	// A pen hovers and clicks as a mouse does; only a finger is a touch.
	touch := in.PointerType == PointerTouch
	e := ptrEvent{in: in, button: -1, pointer: MousePointerID, buttons: st.buttons}
	if in.PointerType == PointerPen {
		e.pointer = st.penPointer()
	}
	if touch {
		e.pointer = st.touchPtr
		if e.pointer == 0 {
			e.pointer = 2
		}
	} else if st.buttons != 0 {
		e.pressure = 0.5
	}
	switch in.Action {
	case PointerLeave, PointerCancel:
		if touch {
			if in.Action == PointerCancel && st.touchDown {
				t := st.touchTarget
				st.touchDown, st.buttons, e.buttons = false, 0, 0
				e.in.X, e.in.Y = st.touchX, st.touchY
				e.noContact()
				p.fireMouse("pointercancel", t, e, true, false)
				p.captureEnd(e.pointer, e)
				p.touchLeave(t, e)
			}
			st.active = NoNode
			return
		}
		if in.Action == PointerCancel {
			e.noContact()
		}
		if in.Action == PointerCancel && in.PointerType == PointerPen && st.buttons != 0 {
			p.cancelPen(e)
			return
		}
		// the pointer leaves the window: browsers report it at (-1, -1)
		e.in.X, e.in.Y = -1, -1
		from, old := p.boundaryFrom(e.pointer), st.hover
		st.hover, st.hoverPtr = NoNode, 0
		if in.PointerType == PointerPen {
			st.penPtr = 0
		}
		p.crossing(from, NoNode, e, 1)
		p.crossing(old, NoNode, e, 2)
		if old != NoNode {
			p.restyleInteraction()
		}
		st.active = NoNode
		st.inPage, st.ptrKnown = false, false
		p.mediaPointerLeave()
	case PointerMove:
		if touch && st.open != NoNode && p.pickerTouch(PointerMove, in.X, in.Y) {
			return
		}
		if p.pickerHover(in.X, in.Y) {
			return
		}
		if popup, ok := p.popupAt(in.X, in.Y); ok {
			st.hi = popup
			return
		}
		t := p.hitElement(in.X, in.Y)
		real := t
		if touch {
			if st.touchDown {
				e.pressure = 1
				target := p.touchEventTarget(e.pointer)
				if math.Hypot(in.X-st.touchStartX, in.Y-st.touchStartY) > touchSlop {
					st.touchMoved = true
				}
				p.captureGot(e.pointer, e)
				p.fireMouse("pointermove", target, e, true, true)
			}
			return
		}
		if p.dragMove(in, e) {
			return
		}
		// A captured pointer's events go to the capture target wherever the
		// pointer is, after the capture that changed has been announced.
		p.captureLost(e.pointer, e)
		if ct, ok := p.captureTarget(e.pointer); ok {
			t = ct
		}
		from, old := p.boundaryFrom(e.pointer), st.hover
		st.hover, st.hoverChain = t, p.ancestors(t)
		p.crossing(from, t, e, 1)
		p.captureGot(e.pointer, e)
		if t != old {
			p.crossing(old, t, e, 2)
			st.hoverChain = p.ancestors(t)
			p.restyleInteraction()
		}
		st.inPage = real != NoNode
		st.ptrX, st.ptrY, st.ptrKnown = in.X, in.Y, true
		p.mediaPointerMove(t, in)
		if t == NoNode {
			return
		}
		p.fireMouse("pointermove", t, e, true, true)
		if !st.suppressMouse {
			p.fireMouse("mousemove", t, e, true, true)
		}
		if p.sel != nil && p.sel.dragging {
			if st.buttons&1 == 0 {
				p.sel.dragging = false
			} else {
				p.dragDocSelection(in)
			}
		}
		if st.drag != NoNode {
			if c := p.control(st.drag); c != nil {
				p.trackSelection(st.drag, c, func() { p.dragSelect(in) })
			}
		}
		if st.dragRange != NoNode {
			p.rangeFromPointer(st.dragRange, in.X, true)
		}
	case PointerDown:
		st.activation = true
		st.groupActivation = true
		p.pointerDown(in, e, touch)
	case PointerUp:
		p.pointerUp(in, e, touch)
	}
}

// touchLeave dispatches the out and leave events of a touch pointer that is
// removed: the pointer leaves the whole page, so every ancestor gets a leave
// event.
func (p *Page) touchLeave(from NodeID, e ptrEvent) {
	e.related = NoNode
	p.fireMouse("pointerout", from, e, true, true)
	for _, n := range p.ancestors(from) {
		p.fireMouse("pointerleave", n, e, false, false)
	}
}

func (p *Page) pointerDown(in PointerInput, e ptrEvent, touch bool) {
	st := p.in()
	// an open popup takes the press first
	st.justClosed = NoNode
	if p.mediaMenuPress(in) {
		return
	}
	if touch && st.open != NoNode && p.pickerTouch(PointerDown, in.X, in.Y) {
		// A touch on a time list waits to see whether it is a drag.
		return
	}
	if st.open != NoNode && p.pickerPress(in.X, in.Y) {
		return
	}
	if st.open != NoNode {
		st.justClosed = st.open
	}
	if st.open != NoNode && p.control(st.open) != nil && p.control(st.open).kind != ckSelectMenu {
		st.open = NoNode
	}
	if st.open != NoNode && !touch {
		if row, ok := p.popupAt(in.X, in.Y); ok {
			sel := st.open
			p.chooseOption(sel, row)
			st.open = NoNode
			return
		}
		st.open = NoNode
	}
	t := p.hitElement(in.X, in.Y)
	if in.Button == 0 {
		p.popoverPress(t, in.X, in.Y)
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
	st.buttons |= buttonMask(in.Button)
	e.buttons = st.buttons
	e.button = in.Button
	e.pressure = 0.5
	if touch {
		e.pressure = 1
	}
	if t == NoNode {
		st.downTarget = NoNode
		return
	}
	if touch {
		// A touch pointer appears under the finger: over and enter, then down.
		// Each contact has a pointerId of its own, from 2 up.
		if st.nextTouchPtr < 2 {
			st.nextTouchPtr = 2
		}
		st.touchPtr = st.nextTouchPtr
		st.nextTouchPtr++
		e.pointer = st.touchPtr
		st.touchDown, st.touchTarget, st.touchX, st.touchY = true, t, in.X, in.Y
		st.touchStartX, st.touchStartY, st.touchMoved = in.X, in.Y, false
		p.crossing(NoNode, t, e, 1)
		st.downTarget, st.active = t, t
		p.longPressArm()
		if !p.fireMouse("pointerdown", t, e, true, true) {
			st.press.still = true
		}
		// A touch is captured by the element it went down on (Pointer Events 3
		// section 10.1); the capture is announced before its next event.
		p.captureImplicit(e.pointer, t)
		p.restyleInteraction()
		return
	}
	from, old := p.boundaryFrom(e.pointer), st.hover
	st.hover, st.hoverChain = t, p.ancestors(t)
	p.crossing(from, t, e, 1)
	p.crossing(old, t, e, 2)
	st.inPage = true
	st.ptrX, st.ptrY, st.ptrKnown = in.X, in.Y, true
	st.downTarget = t
	st.navStart, st.hasNav = t, true
	st.active = t
	st.suppressMouse = false
	if !p.fireMouse("pointerdown", t, e, true, true) {
		// a canceled pointerdown keeps the compatibility mouse events away
		// until the button is released (Pointer Events section 9.1)
		st.suppressMouse = true
	}
	e.detail = count
	allowed := true
	if !st.suppressMouse {
		allowed = p.fireMouse("mousedown", t, e, true, true)
	}
	if in.Button == 2 {
		e.detail = 0
		p.fireMouse("contextmenu", t, e, true, true)
		e.detail = count
	}
	if allowed {
		// A press outside every frame takes focus back from a nested
		// document, as part of the default action of mousedown.
		p.blurFrames()
	}
	p.restyleInteraction()
	if !allowed || in.Button != 0 {
		return
	}
	p.dragCandidateAt(t, in)
	// An element that says it is draggable is dragged whole, whatever text of
	// it is selected; selected text wins over a link.
	if count == 1 && in.Modifiers&ModShift == 0 && !(st.dragCand.set && p.saysDraggable(st.dragCand.el)) {
		// Whether the text was already selected is read before the press moves
		// the focus.
		if ctl, ok := p.selectedTextAt(t, in.X, in.Y); ok {
			st.dragCand = dragCandidate{el: t, ctl: ctl, x: in.X, y: in.Y, set: true, text: true, held: st.suppressMouse}
		}
	}
	p.pressDefault(t, in, count)
}

// pressFocus moves the focus as a press on an element does: to the nearest
// focusable element, or away from whatever had it.
func (p *Page) pressFocus(t NodeID, in PointerInput) {
	st := p.in()
	var f NodeID
	for n := t; n != NoNode && p.tree.valid(n); n = p.tree.nodes[n].parent {
		if p.Focusable(n) {
			if p.lacksSummary(n) && !p.hasAttr(n, "tabindex") && !p.onDefaultSummary(n, in.X, in.Y) {
				continue // only its default summary takes focus
			}
			f = n
			break
		}
	}
	if f == NoNode {
		// A press the backdrop of a modal dialog or the plain content of an
		// open dialog, modal or not, takes focuses the dialog itself
		// (observed in browsers).
		for n := t; n != NoNode && p.tree.valid(n); n = p.tree.nodes[n].parent {
			if i := p.topIndex(n); i >= 0 && p.top[i].modal || p.tree.Tag(n) == "dialog" && p.hasAttr(n, "open") {
				f = n
				break
			}
		}
	}
	if f == NoNode {
		p.Blur()
	} else if st.focus != f {
		p.Focus(f, FocusOptions{FromPointer: true, modalDialog: true})
	}
}

// pressDefault runs the default action of a primary press (UI Events
// section 3.6, mousedown): focus the nearest focusable element, then the
// control's own press behaviour.
func (p *Page) pressDefault(t NodeID, in PointerInput, count int) {
	st := p.in()
	p.pressFocus(t, in)
	if m := p.mediaWithControls(t); m != nil {
		p.mediaPress(m, in)
		return
	}
	if st.dragCand.set && st.dragCand.text {
		// A press on selected text keeps it, to be dragged.
		return
	}
	ctl := p.controlOf(t)
	c := p.control(ctl)
	if c == nil {
		p.pressDocument(t, in, count)
		return
	}
	if c.isTextEditable() {
		p.sel = nil
	}
	if p.Disabled(ctl) {
		return
	}
	switch c.kind {
	case ckText, ckTextarea:
		if c.dt != nil {
			p.pressDate(ctl, c, t, in)
			return
		}
		if c.kind == ckText && p.pressList(ctl, c, in) {
			return
		}
		p.trackSelection(ctl, c, func() { p.pressText(ctl, c, in, count) })
	case ckColor:
		if st.justClosed != ctl {
			p.openPopup(ctl, c)
		}
	case ckRange:
		st.dragRange, st.rangeFrom = ctl, c.value
		p.rangeFromPointer(ctl, in.X, false)
	case ckSelectMenu:
		if st.open == ctl {
			st.open = NoNode
		} else if p.hostPicksSelect(ctl, c) {
			return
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

func (p *Page) pointerUp(in PointerInput, e ptrEvent, touch bool) {
	st := p.in()
	defer p.mediaRelease(in)
	t := p.hitElement(in.X, in.Y)
	st.buttons &^= buttonMask(in.Button)
	e.buttons = st.buttons
	e.button = in.Button
	e.pressure = 0
	kept := st.dragCand
	if !touch && p.dragUp(in) {
		return
	}
	down := st.downTarget
	st.downTarget = NoNode
	hit := t
	if touch {
		if st.open != NoNode && p.pickerTouch(PointerUp, in.X, in.Y) {
			st.touchDown, st.active = false, NoNode
			return
		}
		if in.Button == 0 {
			p.popoverRelease(hit, in.X, in.Y)
		}
		// A long press that picked something up ended this pointer already.
		if !st.press.menu || st.touchDown {
			p.touchUp(in, e, t, down)
		}
		// [Page.DispatchTouch] opens the menu after its touchend instead.
		if !st.deferTap {
			p.longPressLift()
		}
		return
	}
	real := t
	p.captureLost(e.pointer, e)
	ct, captured := p.captureTarget(e.pointer)
	if captured {
		t = ct
	}
	if t != NoNode {
		from, old := p.boundaryFrom(e.pointer), st.hover
		st.hover, st.hoverChain = t, p.ancestors(t)
		p.crossing(from, t, e, 1)
		p.captureGot(e.pointer, e)
		p.crossing(old, t, e, 2)
	} else {
		p.captureGot(e.pointer, e)
	}
	if t == NoNode {
		t = down
	}
	target := orBody(p, t)
	p.fireMouse("pointerup", target, e, true, true)
	e.detail = st.clicks
	if !st.suppressMouse {
		p.fireMouse("mouseup", target, e, true, true)
	}
	// The capture ends with the release, after the mouse events of it.
	p.captureEnd(e.pointer, e)
	if st.dragCand.canceled {
		kept = st.dragCand
	}
	if in.Button == 0 {
		st.dragCand = dragCandidate{}
	}
	if kept.set && kept.text && !kept.held && in.Button == 0 {
		p.releaseOnSelection(kept, in)
	}
	if p.sel != nil {
		p.sel.dragging = false
	}
	// Light dismiss happens after the mouse events of the release and before
	// the click (observed in browsers).
	if in.Button == 0 {
		p.popoverRelease(hit, in.X, in.Y)
	}
	drag, rg := st.drag, st.dragRange
	st.drag, st.dragRange = NoNode, NoNode
	st.active = NoNode
	// a press and release that leave a slider's value alone change nothing
	if c := p.control(rg); c != nil && c.value != st.rangeFrom {
		p.dispatchTrusted(rg, "change", true, false, nil)
	}
	_ = drag
	if !st.suppressMouse && t != NoNode && down != NoNode {
		if captured {
			// the click of a captured pointer goes to the capture target
			p.clickTarget(in, e, t, t)
		} else {
			p.clickTarget(in, e, t, down)
		}
	}
	if captured && real != st.hover {
		// the pointer is where it is, now that nothing holds it
		old := st.hover
		st.hover = real
		e.detail = 0
		p.crossing(old, real, e, 3)
		st.hoverChain = p.ancestors(real)
	}
	st.suppressMouse = false
	p.restyleInteraction()
}

// clickTarget sends the click of a press and release: to the nearest common
// ancestor of the two elements (UI Events section 3.6, click).
func (p *Page) clickTarget(in PointerInput, e ptrEvent, t, down NodeID) {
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
	if ct == NoNode {
		return
	}
	st := p.in()
	if in.Button == 0 {
		p.clickAt(ct, in, e, st.clicks)
	} else {
		e.detail = st.clicks
		p.fireMouse("auxclick", ct, e, true, true)
		if in.Button == 1 {
			// On Linux a middle click pastes the primary selection, so the page
			// sees a paste event (observed in browsers).
			p.dispatchTrusted(ct, "paste", true, true, nil)
		}
	}
}

// touchUp ends a touch: pointerup, the pointer's removal, then the mouse
// events a tap makes (Pointer Events section 9.1; observed in browsers).
func (p *Page) touchUp(in PointerInput, e ptrEvent, t, down NodeID) {
	st := p.in()
	target := p.touchEventTarget(e.pointer)
	if target == NoNode {
		target = orBody(p, t)
	}
	st.touchDown = false
	p.captureGot(e.pointer, e)
	p.fireMouse("pointerup", target, e, true, true)
	p.captureEnd(e.pointer, e)
	p.touchLeave(target, e)
	st.active = NoNode
	if t == NoNode || down == NoNode || st.touchMoved || st.press.fired {
		// a touch that moved is a pan, and one that was held a long press, not
		// a tap: neither makes mouse events
		return
	}
	// A tap is where the finger went down, not where it lifted within the
	// slop (observed in browsers).
	if in.X != st.touchStartX || in.Y != st.touchStartY {
		in.X, in.Y = st.touchStartX, st.touchStartY
		e.in.X, e.in.Y = in.X, in.Y
		if at := p.hitElement(in.X, in.Y); at != NoNode {
			t = at
		}
	}
	if st.deferTap {
		// a touch event of the same lift comes first
		st.pendingTap = &tapInfo{in, e, t, down}
		return
	}
	p.touchTapMouse(in, e, t, down)
}

// flushTap makes the mouse events of a tap whose lift was deferred.
func (p *Page) flushTap() {
	st := p.in()
	if tp := st.pendingTap; tp != nil {
		st.pendingTap = nil
		p.touchTapMouse(tp.in, tp.e, tp.t, tp.down)
	}
}

// touchTapMouse makes the compatibility mouse events of a tap: the mouse
// arrives, moves, presses and releases, then the click.
func (p *Page) touchTapMouse(in PointerInput, e ptrEvent, t, down NodeID) {
	st := p.in()
	st.navStart, st.hasNav = t, true
	m := e
	m.pointer, m.button, m.pressure = 1, 0, 0
	m.in.PointerType = PointerMouse
	m.buttons = 0
	old := st.hover
	st.hover, st.hoverChain = t, p.ancestors(t)
	p.crossing(old, t, m, 2)
	p.fireMouse("mousemove", t, m, true, true)
	m.buttons = buttonMask(0)
	m.detail = st.clicks
	if m.detail == 0 {
		m.detail = 1
	}
	allowed := p.fireMouse("mousedown", t, m, true, true)
	if allowed {
		// Quick taps count up as clicks do, but select no page text: only a
		// text field or an editing host takes them for a double or triple
		// click (observed in browsers).
		count := m.detail
		if c := p.control(p.controlOf(t)); (c == nil || !c.isTextEditable()) && p.EditingHost(t) == NoNode {
			count = 1
		}
		p.pressDefault(t, PointerInput{Action: PointerDown, X: in.X, Y: in.Y, ClickCount: count}, count)
	}
	m.buttons = 0
	p.fireMouse("mouseup", t, m, true, true)
	p.drag0()
	ct := t
	if down != t {
		ct = down
	}
	p.clickAt(ct, in, m, m.detail)
	p.restyleInteraction()
}

func (p *Page) drag0() {
	st := p.in()
	st.drag, st.dragRange = NoNode, NoNode
}

// clickAt dispatches a click (and dblclick) and runs the default action.
func (p *Page) clickAt(target NodeID, in PointerInput, e ptrEvent, count int) {
	ctl := p.controlOf(target)
	if c := p.control(ctl); c != nil && p.Disabled(ctl) && c.kind != ckOption {
		return
	}
	e.detail = count
	if !p.fireMouse("click", target, e, true, true) {
		return
	}
	if count == 2 {
		p.fireMouse("dblclick", target, e, true, true)
	}
}
