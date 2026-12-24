package onerender

import (
	"math"
	"strings"
)

// Touch input (Touch Events Level 2; Pointer Events 3 section 10; the
// touch-action property). A host that has a touch screen feeds the page the
// contacts of each frame the screen reports with [Page.DispatchTouch]. Each contact
// is a pointer with an ID of its own, so the page fires the pointer events of
// every finger, and the touch event lists (touches, targetTouches and
// changedTouches) that a page written for touch screens listens to. A single
// finger that moves farther than the touch slop scrolls the scroll container
// under it when the touch-action of the elements it touched allows panning
// that way, and the page tells the pointer that it was taken over for
// scrolling with a pointercancel (observed in browsers).

// touchSlop is how far, in px, a touch may travel from where it went down and
// still be a tap, and before a pan may begin (observed in browsers).
const touchSlop = 15

// TouchAction says what a [TouchInput] does. The zero value is a start.
type TouchAction uint8

// The touch actions.
const (
	// TouchStart puts the contacts of Points that are not down yet on the
	// surface; the others are told to be there already.
	TouchStart TouchAction = iota
	// TouchMove moves the contacts of Points that are not where they were.
	TouchMove
	// TouchEnd lifts the contacts of Points; with no Points it lifts all of
	// them, in the order they went down.
	TouchEnd
	// TouchCancel cancels every contact: the window system took the touch.
	TouchCancel
)

// TouchPoint is one contact on the touch surface.
type TouchPoint struct {
	// ID names the contact for as long as it is down (Touch.identifier).
	ID int
	// X and Y are the position in viewport px.
	X, Y float64
	// RadiusX and RadiusY are the radii of the contact ellipse in px, and
	// RotationAngle its angle in degrees. A zero radius is 1, the radius a
	// screen that cannot measure the contact reports.
	RadiusX, RadiusY, RotationAngle float64
	// Force is the pressure from 0 to 1; zero is 1, as for a screen that
	// cannot measure it. The contact's pointer events report it as their
	// pressure, and twice the radii as their width and height.
	Force float64
}

// TouchInput is one report of a touch surface.
type TouchInput struct {
	// Action is what the report says happened.
	Action TouchAction
	// Points are the contacts the report names: for TouchStart and TouchMove
	// every contact on the surface after the event, for TouchEnd the
	// contacts that lifted.
	Points []TouchPoint
}

// Touch is one contact as a touch event lists it (the DOM's Touch).
type Touch struct {
	// ID is the identifier the contact had in [TouchPoint].
	ID int
	// Target is the element the contact went down on; it stays the target
	// until the contact lifts, wherever the finger moves.
	Target NodeID
	// ClientX and ClientY are the position in the viewport, PageX and PageY
	// in the document.
	ClientX, ClientY, PageX, PageY float64
	// RadiusX, RadiusY, RotationAngle and Force describe the contact.
	RadiusX, RadiusY, RotationAngle, Force float64
}

// touchContact is a contact of a Touch call that is down.
type touchContact struct {
	id      int
	ptr     int // its pointerId
	target  NodeID
	x, y    float64
	rx, ry  float64
	rot     float64
	force   float64
	primary bool // the contact whose pointer events are the page's own touch pointer
}

// touchGesture is what the page has decided about the single finger on the
// surface: whether it is panning.
type touchGesture struct {
	startX, startY float64
	decided        bool // the finger has gone beyond the slop and the page has chosen
	scrolling      bool // the finger pans a scroll container
	sentMove       bool // a touchmove has been delivered
	none           bool // touch-action: none applies
	blocked        bool // touchstart was canceled: no panning and no tap
	multi          bool // a second finger came down: no tap and no long press
	allowed        int  // the pan directions touch-action allows
	lastX, lastY   float64
	dx, dy         float64 // the last move
	pdx, pdy       float64 // the move before it
}

const (
	panLeft = 1 << iota
	panRight
	panUp
	panDown
	panAll = panLeft | panRight | panUp | panDown
)

// panMask reads the pan directions a touch-action value allows. The names are
// the scroll directions: panning left moves the viewport left, the finger
// right (Pointer Events 3, touch-action).
func panMask(v string) (mask int, none bool) {
	var x, y int
	any := false
	for _, t := range strings.Fields(v) {
		switch asciiLower(t) {
		case "auto", "manipulation":
			return panAll, false
		case "none":
			return 0, true
		case "pan-x":
			x, any = panLeft|panRight, true
		case "pan-left":
			x, any = x|panLeft, true
		case "pan-right":
			x, any = x|panRight, true
		case "pan-y":
			y, any = panUp|panDown, true
		case "pan-up":
			y, any = y|panUp, true
		case "pan-down":
			y, any = y|panDown, true
		}
	}
	if !any {
		return 0, false // pinch-zoom alone
	}
	return x | y, false
}

// DispatchTouch delivers one report of the touch surface. For each contact that goes
// down the page fires pointerover, pointerenter and pointerdown (with a new
// pointerId), then touchstart; a move fires pointermove and touchmove; a lift
// pointerup and touchend, then, for a tap that did not move, the mouse events
// a tap makes. A contact that stays put but changes its radii or force fires
// pointermove too, as Pointer Events 3 section 4.2.4 requires for any change
// of pressure or contact geometry; a change of the rotation angle alone, which
// no pointer event reports, fires none. DispatchTouch events carry the lists of
// the contacts on the surface: touches (all), targetTouches (those that went
// down on the event's target) and changedTouches (those the event is about). A
// contact keeps its element as target until it lifts, and its pointer is
// captured by it.
//
// The events of a move are fired once for each target among the contacts that
// moved, the target of the contact that went down last first. A touchmove is
// not delivered while the finger is within the touch slop of where it went
// down, unless its touchstart was canceled. A single finger that goes beyond it, in a direction the touch-action
// of the elements under it allows and a scroll container can still move,
// scrolls the container; then its pointer is canceled (pointercancel) and the
// touch events go on without pointer events, not cancelable. The scrolling
// continues for a few px after the finger lifts when it was still moving the
// same way. With touch-action none, the first touchmove is cancelable.
//
// touchstart and touchmove are cancelable when a listener that is not passive
// would hear them, touchstart also when one would hear touchmove; canceling
// touchstart stops the panning and the tap. A tap
// whose touchend is canceled fires no mouse events and no click, moves no focus
// and activates nothing.
// Listeners on the window, the document, the root element and the body are
// passive unless added with [ListenerOptions.Blocking].
//
// It returns what the call changed.
func (p *Page) DispatchTouch(in TouchInput) Change {
	m := p.markFrame()
	p.touch(in)
	return p.changeSince(m)
}

func (p *Page) touch(in TouchInput) {
	st := p.in()
	p.Layout()
	switch in.Action {
	case TouchStart:
		for _, pt := range in.Points {
			if st.contactIndex(pt.ID) < 0 && len(st.contacts) < maxTouchContacts {
				p.touchPress(pt)
			}
		}
	case TouchMove:
		p.touchMove(in.Points)
	case TouchEnd:
		if len(in.Points) == 0 {
			ids := make([]int, len(st.contacts))
			for i, c := range st.contacts {
				ids[i] = c.id
			}
			for _, id := range ids {
				p.touchLift(id)
			}
			return
		}
		for _, pt := range in.Points {
			p.touchLift(pt.ID)
		}
	case TouchCancel:
		p.touchCancelAll()
	}
}

// maxTouchContacts bounds the contacts a page tracks: no surface has more
// fingers than this, and a host that never lifts them must not grow the list.
const maxTouchContacts = 32

func (in *interaction) contactIndex(id int) int {
	for i, c := range in.contacts {
		if c.id == id {
			return i
		}
	}
	return -1
}

func contactTouch(p *Page, c *touchContact) Touch {
	return Touch{ID: c.id, Target: c.target, ClientX: c.x, ClientY: c.y, PageX: c.x + p.scrollX, PageY: c.y + p.scrollY,
		RadiusX: c.rx, RadiusY: c.ry, RotationAngle: c.rot, Force: c.force}
}

func orOne(v float64) float64 {
	if v == 0 {
		return 1
	}
	return v
}

// touchLists builds the three lists of a touch event for a target.
func (p *Page) touchLists(target NodeID) (touches, targetTouches []Touch) {
	touches = make([]Touch, 0, len(p.in().contacts))
	targetTouches = []Touch{}
	for i := range p.in().contacts {
		c := &p.in().contacts[i]
		t := contactTouch(p, c)
		touches = append(touches, t)
		if c.target == target {
			targetTouches = append(targetTouches, t)
		}
	}
	return touches, targetTouches
}

// fireTouch dispatches a touch event. It reports whether the event was not
// canceled.
func (p *Page) fireTouch(typ string, target NodeID, changed []Touch, cancelable bool) bool {
	touches, targetTouches := p.touchLists(target)
	if !cancelable && (typ == "touchstart" || typ == "touchmove") {
		// A listener that may cancel touchmove can already cancel at
		// touchstart (observed in browsers).
		path := p.eventPath(target)
		cancelable = p.hasBlockingListener(typ, path) || typ == "touchstart" && p.hasBlockingListener("touchmove", path)
	}
	return p.dispatchTrusted(target, typ, true, cancelable, func(ev *Event) {
		ev.Touches, ev.TargetTouches, ev.ChangedTouches = touches, targetTouches, changed
		ev.Modifiers = 0
	})
}

// input is the pointer input of a contact: its pressure and its size, the
// diameters of the contact ellipse (Pointer Events 3, width and height). A
// lift leaves both out: the pointer no longer touches anything.
func (c *touchContact) input(a PointerAction) PointerInput {
	in := PointerInput{Action: a, X: c.x, Y: c.y, PointerType: PointerTouch}
	if a != PointerUp {
		in.Pressure, in.Width, in.Height = c.force, 2*c.rx, 2*c.ry
	}
	return in
}

func (p *Page) touchPointerEvent(c *touchContact, in PointerInput, button, buttons int, pressure float64) ptrEvent {
	in.PointerType = PointerTouch
	return ptrEvent{in: in, button: button, pointer: c.ptr, pressure: pressure, buttons: buttons, secondary: !c.primary}
}

func (p *Page) touchPress(pt TouchPoint) {
	st := p.in()
	t := p.hitElement(pt.X, pt.Y)
	if t == NoNode {
		return
	}
	c := touchContact{id: pt.ID, x: pt.X, y: pt.Y, rx: orOne(pt.RadiusX), ry: orOne(pt.RadiusY), rot: pt.RotationAngle, force: orOne(pt.Force), target: t}
	if len(st.contacts) == 0 && !st.touchDown {
		c.primary = true
		st.gesture = touchGesture{startX: pt.X, startY: pt.Y, lastX: pt.X, lastY: pt.Y, allowed: panAll}
		p.pointer(c.input(PointerDown))
		if !st.touchDown {
			return // a popup took the press
		}
		c.ptr = st.touchPtr
	} else {
		if st.nextTouchPtr < 2 {
			st.nextTouchPtr = 2
		}
		c.ptr = st.nextTouchPtr
		st.nextTouchPtr++
		e := p.touchPointerEvent(&c, c.input(PointerDown), 0, 1, 1)
		p.crossing(NoNode, t, e, 1)
		p.fireMouse("pointerdown", t, e, true, true)
		p.captureImplicit(c.ptr, t)
		// a second finger ends any pan the first began
		st.gesture.decided, st.gesture.scrolling = true, false
		st.gesture.multi = true
		p.longPressDrop()
	}
	st.contacts = append(st.contacts, c)
	cur := contactTouch(p, &c)
	prevented := !p.fireTouch("touchstart", t, []Touch{cur}, false)
	if prevented && c.primary {
		st.gesture.blocked = true
		p.longPressDrop()
	}
}

func (p *Page) touchMove(points []TouchPoint) {
	st := p.in()
	var moved []int
	var turned []bool // per moved contact: only its rotation angle changed
	for _, pt := range points {
		i := st.contactIndex(pt.ID)
		if i < 0 {
			continue
		}
		c := &st.contacts[i]
		nx, ny, nrx, nry, nrot, nf := pt.X, pt.Y, orOne(pt.RadiusX), orOne(pt.RadiusY), pt.RotationAngle, orOne(pt.Force)
		if nx == c.x && ny == c.y && nrx == c.rx && nry == c.ry && nrot == c.rot && nf == c.force {
			continue
		}
		turned = append(turned, nx == c.x && ny == c.y && nrx == c.rx && nry == c.ry && nf == c.force)
		c.rx, c.ry, c.rot, c.force = nrx, nry, nrot, nf
		moved = append(moved, i)
	}
	if len(moved) == 0 {
		return
	}
	g := &st.gesture
	for k, i := range moved {
		c := &st.contacts[i]
		var pt TouchPoint
		for _, q := range points {
			if q.ID == c.id {
				pt = q
			}
		}
		c.x, c.y = pt.X, pt.Y
		if turned[k] {
			continue // no pointer event property changed
		}
		if c.primary && st.touchDown {
			p.pointer(c.input(PointerMove))
		} else if !c.primary {
			e := p.touchPointerEvent(c, c.input(PointerMove), -1, 1, 1)
			target := c.target
			if ct, ok := p.captureTarget(c.ptr); ok {
				target = ct
			}
			p.captureGot(c.ptr, e)
			p.fireMouse("pointermove", target, e, true, true)
		}
	}
	// the single finger's pan
	single := len(st.contacts) == 1 && st.contacts[0].primary
	var dist float64
	if single {
		c := &st.contacts[0]
		dist = math.Hypot(c.x-g.startX, c.y-g.startY)
		g.pdx, g.pdy = g.dx, g.dy
		g.dx, g.dy = c.x-g.lastX, c.y-g.lastY
		g.lastX, g.lastY = c.x, c.y
	}
	if g.scrolling && single {
		p.touchPanBy(-g.dx, -g.dy)
		p.fireTouchMove(moved, false)
		return
	}
	// A canceled touchstart leaves no tap to protect and no pan to begin, so
	// its moves are delivered from the first one (observed in browsers).
	if !single || (!g.decided && dist <= touchSlop) {
		if !single || g.decided || g.blocked {
			p.fireTouchMove(moved, false)
		}
		return
	}
	if !g.decided && !g.blocked {
		c := &st.contacts[0]
		g.decided = true
		dx, dy := c.x-g.startX, c.y-g.startY
		// scroll directions are the opposite of the finger's
		sx, sy := -dx, -dy
		if math.Abs(dx) >= math.Abs(dy) {
			sy = 0
		} else {
			sx = 0
		}
		if scroller, mask, none := p.touchPanTarget(c.target, sx, sy); scroller {
			g.allowed, g.none = mask, none
		} else {
			g.allowed, g.none = 0, none
		}
		if g.allowed != 0 {
			cancelable := false
			prevented := !p.fireTouchMoveCancelable(moved, cancelable)
			g.sentMove = true
			if !prevented {
				g.scrolling = true
				// the part of the travel beyond the slop is the first scroll
				f := (dist - touchSlop) / dist
				p.touchPanBy(-dx*f, -dy*f)
				p.cancelPanPointer()
				return
			}
			return
		}
	}
	if !g.sentMove && g.none {
		p.fireTouchMove(moved, true)
		return
	}
	p.fireTouchMove(moved, false)
}

// fireTouchMove delivers the touchmove events of the contacts that moved:
// one per target, the contact that went down last first. firstCancelable
// makes the first one of the sequence cancelable (touch-action: none).
func (p *Page) fireTouchMove(moved []int, noneFirst bool) {
	st := p.in()
	cancelable := noneFirst && !st.gesture.sentMove
	st.gesture.sentMove = true
	p.fireTouchMoveCancelable(moved, cancelable)
}

func (p *Page) fireTouchMoveCancelable(moved []int, cancelable bool) bool {
	st := p.in()
	changed := make([]Touch, 0, len(moved))
	var targets []NodeID
	for _, i := range moved {
		c := &st.contacts[i]
		changed = append(changed, contactTouch(p, c))
		dup := false
		for _, t := range targets {
			if t == c.target {
				dup = true
			}
		}
		if !dup {
			targets = append(targets, c.target)
		}
	}
	ok := true
	for k := len(targets) - 1; k >= 0; k-- {
		if !p.fireTouch("touchmove", targets[k], changed, cancelable) {
			ok = false
		}
	}
	return ok
}

// touchPanTarget finds what a pan of the scroll direction (sx, sy) would
// scroll and what touch-action allows on the way: whether some scroll
// container can still move that way and the touch-action of the elements up
// to it lets the finger pan in that direction.
func (p *Page) touchPanTarget(t NodeID, sx, sy float64) (ok bool, allowed int, none bool) {
	mask := panAll
	var chainEnd NodeID = p.tree.root
	found := false
	for n := t; n != NoNode && p.tree.valid(n); n = p.tree.nodes[n].parent {
		if p.scrollCan(n, sx, sy) {
			chainEnd, found = n, true
			break
		}
	}
	if !found && p.scrollCan(p.tree.root, sx, sy) {
		found = true
	}
	for n := t; n != NoNode && p.tree.valid(n); n = p.tree.nodes[n].parent {
		if p.tree.Kind(n) == NodeElement {
			if v, vok := p.ResolvedValue(n, "", "touch-action"); vok {
				m, nn := panMask(v)
				mask &= m
				none = none || nn
			}
		}
		if n == chainEnd {
			break
		}
	}
	dir := 0
	switch {
	case sx < 0:
		dir = panLeft
	case sx > 0:
		dir = panRight
	case sy < 0:
		dir = panUp
	case sy > 0:
		dir = panDown
	}
	if !found || mask&dir == 0 {
		return false, 0, none
	}
	return true, mask, none
}

// scrollCan reports whether a scroll container can move by a delta.
func (p *Page) scrollCan(id NodeID, dx, dy float64) bool {
	f := p.boxFragment(id)
	if f == nil || f.scr == nil {
		return false
	}
	sd := f.scr
	ox, oy := p.scrollOf(id, sd)
	canX := sd.userX && dx != 0 && (dx > 0 && ox < sd.hiX || dx < 0 && ox > sd.loX)
	canY := sd.userY && dy != 0 && (dy > 0 && oy < sd.hiY || dy < 0 && oy > sd.loY)
	return canX || canY
}

// touchPanBy scrolls from the element the single finger is on by a scroll
// delta, on the axes touch-action allows.
func (p *Page) touchPanBy(dx, dy float64) {
	st := p.in()
	g := &st.gesture
	// Once a pan has begun it follows the finger on every axis touch-action
	// allows at all, back as well as forth (observed in browsers).
	if g.allowed&(panLeft|panRight) == 0 {
		dx = 0
	}
	if g.allowed&(panUp|panDown) == 0 {
		dy = 0
	}
	if dx == 0 && dy == 0 || len(st.contacts) == 0 {
		return
	}
	p.wheelChain(st.contacts[0].target, dx, dy, WheelPixel)
}

// cancelPanPointer ends the pointer of a finger that has become a pan: the
// page fires pointercancel, with position (0, 0) as browsers do.
func (p *Page) cancelPanPointer() {
	st := p.in()
	if !st.touchDown {
		return
	}
	t := st.touchTarget
	in := PointerInput{PointerType: PointerTouch}
	if len(st.contacts) > 0 {
		in.Width, in.Height = 2*st.contacts[0].rx, 2*st.contacts[0].ry
	}
	e := ptrEvent{in: in, pointer: st.touchPtr}
	st.touchDown, st.buttons = false, 0
	p.fireMouse("pointercancel", t, e, true, false)
	p.captureEnd(e.pointer, e)
	p.touchLeave(t, e)
	st.active = NoNode
}

// touchLift lifts one contact.
func (p *Page) touchLift(id int) {
	st := p.in()
	i := st.contactIndex(id)
	if i < 0 {
		return
	}
	c := st.contacts[i]
	g := &st.gesture
	single := len(st.contacts) == 1
	// the pointer first
	if c.primary && st.touchDown {
		st.deferTap = true
		p.pointer(c.input(PointerUp))
		st.deferTap = false
	} else if !c.primary {
		e := p.touchPointerEvent(&c, c.input(PointerUp), 0, 0, 0)
		target := c.target
		if ct, ok := p.captureTarget(c.ptr); ok {
			target = ct
		}
		p.captureGot(c.ptr, e)
		p.fireMouse("pointerup", target, e, true, true)
		p.captureEnd(c.ptr, e)
		p.touchLeave(target, e)
	}
	// a pan goes on a little after the finger has lifted
	if g.scrolling && single && c.primary {
		var fx, fy float64
		if g.dx != 0 && g.dx*g.pdx > 0 {
			fx = g.dx
		}
		if g.dy != 0 && g.dy*g.pdy > 0 {
			fy = g.dy
		}
		p.touchPanBy(-fx, -fy)
	}
	st.contacts = append(st.contacts[:i], st.contacts[i+1:]...)
	changed := []Touch{contactTouch(p, &c)}
	// A touchend is not cancelable while the finger pans a container. A page
	// that has never had a touch listener that may cancel also gets an
	// uncancelable one when it listens for touchstart, or when
	// touch-action: none had its touchmoves delivered (observed in browsers).
	cancelable := !g.scrolling && (p.events().blockingTouch || !(g.none && g.sentMove) && !p.listensOnPath("touchstart", c.target))
	// Nor is that of the first finger while another is still down (observed in
	// browsers).
	if c.primary && len(st.contacts) > 0 {
		cancelable = false
	}
	if !cancelable {
		cancelable = p.hasBlockingListener("touchend", p.eventPath(c.target))
	}
	allowed := p.fireTouch("touchend", c.target, changed, cancelable)
	if c.primary && allowed && !g.multi {
		p.longPressLift()
	}
	if c.primary {
		// A canceled touchstart or touchend leaves a tap without its mouse
		// events, and so without focus, activation and click (Touch Events,
		// "Interaction with Mouse Events").
		if allowed && !g.blocked && !g.multi && st.pendingTap != nil {
			p.flushTap()
		} else {
			st.pendingTap = nil
			p.restyleInteraction() // the lifted finger leaves nothing :active
		}
	}
	if len(st.contacts) == 0 {
		g.scrolling = false
	}
}

// touchCancelAll cancels every contact: pointercancel for each, then
// touchcancel for each target with the whole list as changedTouches.
func (p *Page) touchCancelAll() {
	st := p.in()
	if len(st.contacts) == 0 {
		return
	}
	var changed []Touch
	var targets []NodeID
	all := append([]touchContact(nil), st.contacts...)
	for i := range all {
		c := &all[i]
		changed = append(changed, contactTouch(p, c))
		dup := false
		for _, t := range targets {
			if t == c.target {
				dup = true
			}
		}
		if !dup {
			targets = append(targets, c.target)
		}
		if c.primary && st.touchDown {
			p.pointer(c.input(PointerCancel))
		} else if !c.primary {
			e := p.touchPointerEvent(c, c.input(PointerCancel), -1, 0, 0)
			p.fireMouse("pointercancel", c.target, e, true, false)
			p.captureEnd(c.ptr, e)
			p.touchLeave(c.target, e)
		}
	}
	st.contacts = st.contacts[:0]
	st.gesture.scrolling = false
	for k := len(targets) - 1; k >= 0; k-- {
		p.fireTouch("touchcancel", targets[k], changed, false)
	}
}

// tapInfo is a tap's lift held back until its touchend has been delivered.
type tapInfo struct {
	in   PointerInput
	e    ptrEvent
	t    NodeID
	down NodeID
}

// listensOnPath reports whether any node on the path of a target has a
// listener for an event type.
func (p *Page) listensOnPath(typ string, target NodeID) bool {
	for _, n := range p.eventPath(target) {
		if p.HasListeners(n, typ) {
			return true
		}
	}
	return false
}
