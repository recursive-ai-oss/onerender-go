package onerender

import "math"

// A long press: a single finger that stays where it went down. The page has
// no timer of its own, so the press is due at a host time, and it happens in
// the SetTime or Advance call that reaches that time (Pointer Events 3 leaves
// the gesture to the user agent).

// What browsers do at a long press is here.
const (
	// longPressDelay is how long, in ms of host time, a finger is held
	// before the press is a long one, unless [InputOptions] says otherwise
	// (observed in browsers).
	longPressDelay = 680.0
	// longPressClickCount is what the press selects, as a press of that
	// click count does: 2 is the word under the finger.
	longPressClickCount = 2
)

// longPress is the long press a finger that is down may become.
type longPress struct {
	armed bool // the finger is down and the press has not happened
	fired bool // the press happened; its lift is not a tap
	menu  bool // the press found something to drag: the menu comes at the lift
	// still keeps the focus where it is at that lift: the pointerdown was
	// canceled.
	still bool
	at    float64 // the host time the press is due
}

// longPressArm starts the wait at a touch press.
func (p *Page) longPressArm() {
	st := p.in()
	st.press = longPress{armed: true, at: st.now + st.opts.LongPressDelay}
}

// longPressDrop ends the wait: the gesture is no longer a single finger held
// still, or the page refused it.
func (p *Page) longPressDrop() { p.in().press.armed = false }

// longPressPending reports whether the finger that is down can still become a
// long press. A lift, a cancel, a pan or a move beyond the slop ends that.
func (in *interaction) longPressPending() bool {
	return in.press.armed && in.touchDown && !in.touchMoved
}

// NextLongPressTime returns the host time, at or after now, when the finger
// that is down becomes a long press, so a host can sleep until then and call
// [Page.SetTime] or [Page.Advance]. It returns +Inf when no long press is
// pending. A host that never moves the time on gets no long press; its taps
// are not affected.
func (p *Page) NextLongPressTime(now float64) float64 {
	in := p.in()
	if !in.longPressPending() {
		return math.Inf(1)
	}
	return math.Max(in.press.at, now)
}

// longPressAdvance makes the long press that is due. What it does depends on
// what is under the finger (observed in browsers):
//
//   - Something that can be dragged (a link, an image, an element with
//     draggable set, selected text) is picked up: dragstart, then
//     pointercancel, and the context menu when the finger lifts. A canceled
//     dragstart leaves the pointer alone and still puts off the menu.
//   - Anything else takes the default action of a press there, selecting the
//     word in text, and then gets contextmenu. Canceling contextmenu undoes
//     neither.
//
// A finger cannot carry what it picked up to a drop: a finger that then moves
// drags nothing.
func (p *Page) longPressAdvance() {
	st := p.in()
	if !st.longPressPending() || st.now < st.press.at {
		return
	}
	st.press.armed, st.press.fired = false, true
	// A tap that follows is a first click.
	st.clicks = 0
	st.pressSelections++
	p.Layout()
	x, y := st.touchStartX, st.touchStartY
	t := p.hitElement(x, y)
	if t == NoNode {
		return
	}
	in := PointerInput{X: x, Y: y, PointerType: PointerTouch}
	if p.longPressDrag(t, in) {
		return
	}
	if !p.tree.valid(t) {
		return
	}
	p.longPressDefault(t, in)
	if p.tree.valid(t) {
		p.longPressMenu(t, in)
	}
	p.restyleInteraction()
}

// longPressDrag picks up what is under the finger, if it can be dragged, and
// reports whether it can.
func (p *Page) longPressDrag(t NodeID, in PointerInput) bool {
	st := p.in()
	p.dragCandidateAt(t, in)
	c := st.dragCand
	st.dragCand = dragCandidate{}
	dt := p.NewDataTransfer()
	src, text := c.el, (*dragText)(nil)
	if !c.set || !p.saysDraggable(c.el) {
		// selected text wins over a link
		if ctl, ok := p.selectedTextAt(t, in.X, in.Y); ok && !p.isPassword(ctl) {
			if s, d, ok := p.dragTextSource(ctl); ok {
				src, text, dt = t, s, d
				c.set = true
			}
		}
	}
	if !c.set || !p.tree.valid(src) {
		return false
	}
	xd := &extDrag{data: dt, target: NoNode, entered: NoNode, op: "none", internal: true, src: src, text: text}
	st.press.menu = true
	if !p.fireSourceDrag("dragstart", src, xd, in, true) {
		return true
	}
	// The finger now holds what it picked up and pans nothing.
	p.cancelPanPointer()
	st.gesture.decided, st.gesture.scrolling = true, false
	return true
}

// longPressMenu makes the events of a context menu asked for by a finger: the
// mouse arrives where it was, then contextmenu.
func (p *Page) longPressMenu(t NodeID, in PointerInput) {
	st := p.in()
	e := ptrEvent{in: in, button: -1, pointer: MousePointerID}
	e.in.PointerType = PointerMouse
	old := st.hover
	st.hover, st.hoverChain = t, p.ancestors(t)
	p.crossing(old, t, e, 2)
	p.fireMouse("mousemove", t, e, true, true)
	if !p.tree.valid(t) {
		return
	}
	// A PointerEvent of the finger, with no button and not marked primary
	// (observed in browsers).
	p.dispatchTrusted(t, EventContextMenu, true, true, func(ev *Event) {
		ev.ClientX, ev.ClientY = math.Trunc(in.X), math.Trunc(in.Y)
		ev.PageX, ev.PageY = ev.ClientX+p.scrollX, ev.ClientY+p.scrollY
		ev.RelatedTarget = NoNode
		ev.Button, ev.PointerID, ev.PointerType = -1, st.touchPtr, PointerTouch.String()
	})
}

// longPressLift is the lift of a finger held on something that can be
// dragged: the focus moves there and the context menu opens.
func (p *Page) longPressLift() {
	st := p.in()
	if !st.press.menu {
		return
	}
	st.press.menu = false
	in := PointerInput{X: st.touchStartX, Y: st.touchStartY, PointerType: PointerTouch}
	if t := p.hitElement(in.X, in.Y); t != NoNode {
		if !st.press.still {
			p.pressFocus(t, in)
		}
		if p.tree.valid(t) {
			p.longPressMenu(t, in)
		}
	}
}

// longPressDefault does what a press does at what is under the finger, without
// its mouse events: the focus moves there, and the word under the finger is
// selected. No control is operated: a held finger must not move a slider or
// open a list.
func (p *Page) longPressDefault(t NodeID, in PointerInput) {
	st := p.in()
	in.ClickCount = longPressClickCount
	ctl := p.controlOf(t)
	switch c := p.control(ctl); {
	case c == nil:
		p.pressDefault(t, in, longPressClickCount)
	case (c.kind == ckText || c.kind == ckTextarea) && c.dt == nil:
		p.pressDefault(t, in, longPressClickCount)
	case p.Disabled(ctl):
	default:
		p.pressFocus(t, in)
	}
	// The finger that moves on does not extend the selection.
	st.drag = NoNode
	if p.sel != nil {
		p.sel.dragging = false
	}
}
