package onerender

import "math"

// A long press: a single finger that stays where it went down. The page has
// no timer of its own, so the press is due at a host time, and it happens in
// the SetTime or Advance call that reaches that time (Pointer Events 3 leaves
// the gesture to the user agent).

// What browsers decide about a long press is here.
const (
	// longPressDelay is how long, in ms of host time, a finger is held
	// before the press is a long one, unless [InputOptions] says otherwise.
	longPressDelay = 500.0
	// The button and buttons of the contextmenu event of a long press.
	longPressButton  = 0
	longPressButtons = 0
	// longPressClickCount is what the press selects, as a press of that
	// click count does: 2 is the word under the finger.
	longPressClickCount = 2
	// longPressLiftTaps says whether lifting after a long press still makes
	// the mouse events and the click of a tap.
	longPressLiftTaps = false
)

// longPress is the long press a finger that is down may become.
type longPress struct {
	armed bool    // the finger is down and the press has not happened
	fired bool    // the press happened; its lift is not a tap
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

// longPressAdvance makes the long press that is due: contextmenu at what is
// under the finger, then, unless a listener canceled it, the default action.
func (p *Page) longPressAdvance() {
	st := p.in()
	if !st.longPressPending() || st.now < st.press.at {
		return
	}
	st.press.armed, st.press.fired = false, true
	p.Layout()
	x, y := st.touchStartX, st.touchStartY
	t := p.hitElement(x, y)
	if t == NoNode {
		return
	}
	in := PointerInput{X: x, Y: y, PointerType: PointerTouch}
	e := ptrEvent{in: in, button: longPressButton, buttons: longPressButtons, pointer: st.touchPtr}
	if !p.fireMouse("contextmenu", t, e, true, true) || !p.tree.valid(t) {
		return
	}
	p.longPressDefault(t, in)
}

// longPressDefault selects the word under the finger in page text, a text
// field or an editing host, giving a field or host the focus. Other controls
// do nothing: a held finger must not move a slider or open a list.
func (p *Page) longPressDefault(t NodeID, in PointerInput) {
	st := p.in()
	if c := p.control(p.controlOf(t)); c != nil && (c.kind != ckText && c.kind != ckTextarea || c.dt != nil) {
		return
	}
	in.ClickCount = longPressClickCount
	p.pressDefault(t, in, longPressClickCount)
	st.pressSelections++
	// The finger that moves on does not extend the selection.
	st.drag = NoNode
	if p.sel != nil {
		p.sel.dragging = false
	}
}
