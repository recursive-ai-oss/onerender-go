package onerender

import (
	"errors"
	"strings"
)

// Pointer capture (Pointer Events 3, sections 9 and 10.1). An element that
// holds the capture of a pointer is the target of every event of that pointer
// until the capture is released, wherever the pointer is. Setting or
// releasing a capture only records a pending target; the page applies it
// before the pointer's next event, firing gotpointercapture and
// lostpointercapture (process pending pointer capture). The capture ends by
// itself after the pointerup or pointercancel of the pointer.

// ErrNoSuchPointer is returned by [Page.SetPointerCapture] and
// [Page.ReleasePointerCapture] for a pointer ID that names no active pointer:
// the DOM's NotFoundError. A mouse is always active with ID 1; a touch is
// active from its first pointer event to its pointerup or pointercancel.
var ErrNoSuchPointer = errors.New("onerender: no active pointer has that ID")

// ErrNotConnected is returned by [Page.SetPointerCapture] for an element that
// is not in the document: the DOM's InvalidStateError.
var ErrNotConnected = errors.New("onerender: the element is not in the document")

// MousePointerID is the pointerId of the mouse. Touch contacts and pens take
// the IDs from 2 up, one each, in the order they arrive; a pen keeps its ID
// until it leaves the window.
const MousePointerID = 1

// pointerCaps is the capture state of the pointers.
type pointerCaps struct {
	list []ptrCap
}

// ptrCap is one pointer's capture: pending is the target override the next
// event will apply, active the one gotpointercapture has announced.
type ptrCap struct {
	id              int
	pending, active NodeID
	hasPend, hasAct bool
}

func (c *pointerCaps) get(id int) *ptrCap {
	for i := range c.list {
		if c.list[i].id == id {
			return &c.list[i]
		}
	}
	return nil
}

func (c *pointerCaps) at(id int) *ptrCap {
	if x := c.get(id); x != nil {
		return x
	}
	if len(c.list) >= 64 {
		// Only a few pointers are ever active; a long run of dead contacts
		// would otherwise pile up here.
		keep := c.list[:0]
		for _, x := range c.list {
			if x.hasPend || x.hasAct {
				keep = append(keep, x)
			}
		}
		c.list = keep
	}
	c.list = append(c.list, ptrCap{id: id})
	return &c.list[len(c.list)-1]
}

// pointerActive reports whether a pointer ID names an active pointer.
func (p *Page) pointerActive(id int) bool {
	if id == MousePointerID {
		return true
	}
	st := p.in()
	if st.penPtr != 0 && id == st.penPtr {
		return true
	}
	if st.touchDown && id == st.touchPtr {
		return true
	}
	for _, c := range st.contacts {
		if c.ptr == id {
			return true
		}
	}
	return false
}

// pointerButtonsDown reports whether a pointer is in the active buttons
// state: a mouse with a button held, a touch in contact.
func (p *Page) pointerButtonsDown(id int) bool {
	if id == MousePointerID || p.in().penPtr != 0 && id == p.in().penPtr {
		return p.in().buttons != 0
	}
	return true
}

// SetPointerCapture makes the element the capture target of a pointer, as
// Element.setPointerCapture does. The capture takes hold before the
// pointer's next event, which then goes to the element together with the
// boundary events that moving the pointer onto it needs, after a
// gotpointercapture.
//
// It reports whether the capture was set. A pointer that is not in the active
// buttons state (a mouse with no button held) cannot be captured: the call
// returns false with a nil error. A pointer ID that names no active pointer
// gives [ErrNoSuchPointer]; an element that is not in the document gives
// [ErrNotConnected]. A touch is captured by the element it went down on until
// it lifts, unless a call moves the capture elsewhere.
func (p *Page) SetPointerCapture(id NodeID, pointerID int) (bool, error) {
	if !p.pointerActive(pointerID) {
		return false, ErrNoSuchPointer
	}
	if id < 0 || !p.tree.valid(id) || !p.connected(id) {
		return false, ErrNotConnected
	}
	if !p.pointerButtonsDown(pointerID) {
		return false, nil
	}
	c := p.in().caps.at(pointerID)
	c.pending, c.hasPend = id, true
	return true, nil
}

// ReleasePointerCapture gives up the capture of a pointer, as
// Element.releasePointerCapture does: lostpointercapture fires before the
// pointer's next event. It reports whether the element held the capture; an
// element that does not hold it changes nothing. A pointer ID that names no
// active pointer gives [ErrNoSuchPointer].
func (p *Page) ReleasePointerCapture(id NodeID, pointerID int) (bool, error) {
	if !p.pointerActive(pointerID) {
		return false, ErrNoSuchPointer
	}
	c := p.in().caps.get(pointerID)
	if c == nil || !c.hasPend || c.pending != id {
		return false, nil
	}
	c.hasPend = false
	return true, nil
}

// HasPointerCapture reports whether the element is the capture target of a
// pointer, counting a capture that has been set and not yet applied.
func (p *Page) HasPointerCapture(id NodeID, pointerID int) bool {
	c := p.in().caps.get(pointerID)
	return c != nil && c.hasPend && c.pending == id
}

// connected reports whether an element is in the document tree.
func (p *Page) connected(id NodeID) bool {
	t := p.tree
	for n, i := id, 0; n != NoNode && t.valid(n) && i < 1<<16; i++ {
		if t.nodes[n].removed {
			return false
		}
		if n == t.root {
			return true
		}
		n = t.nodes[n].parent
	}
	return false
}

// captureTarget returns the element a pointer's events go to while it is
// captured, counting a capture waiting to be applied.
func (p *Page) captureTarget(pointerID int) (NodeID, bool) {
	c := p.in().caps.get(pointerID)
	if c == nil || !c.hasPend {
		return NoNode, false
	}
	if !p.tree.valid(c.pending) || !p.connected(c.pending) {
		return NoNode, false
	}
	return c.pending, true
}

// captureLost fires lostpointercapture for a capture that was released or
// replaced, before the pointer's next event (Pointer Events 3, process
// pending pointer capture). An element that left the document gets it at the
// document.
func (p *Page) captureLost(pointerID int, e ptrEvent) {
	c := p.in().caps.get(pointerID)
	if c == nil || !c.hasAct {
		return
	}
	if c.hasPend && c.pending == c.active && p.tree.valid(c.pending) && p.connected(c.pending) {
		return
	}
	target := c.active
	c.hasAct = false
	if !p.tree.valid(target) || !p.connected(target) {
		target = NodeDocument
	}
	e.pointer = pointerID
	p.fireMouse("lostpointercapture", target, e, true, false)
}

// captureGot fires gotpointercapture for a capture set since the last
// pointer event.
func (p *Page) captureGot(pointerID int, e ptrEvent) {
	c := p.in().caps.get(pointerID)
	if c == nil || !c.hasPend || (c.hasAct && c.active == c.pending) {
		return
	}
	if !p.tree.valid(c.pending) || !p.connected(c.pending) {
		c.hasPend = false
		return
	}
	c.active, c.hasAct = c.pending, true
	e.pointer = pointerID
	p.fireMouse("gotpointercapture", c.active, e, true, false)
}

// captureEnd ends a pointer's capture for good, as the page does after its
// pointerup and pointercancel (Pointer Events 3, implicit release): the
// override is cleared and lostpointercapture fires if the capture was
// announced.
func (p *Page) captureEnd(pointerID int, e ptrEvent) {
	c := p.in().caps.get(pointerID)
	if c == nil {
		return
	}
	c.hasPend = false
	p.captureLost(pointerID, e)
}

// captureImplicit sets the capture a touch gets when it goes down: the
// element under the finger (Pointer Events 3, section 10.1).
func (p *Page) captureImplicit(pointerID int, target NodeID) {
	c := p.in().caps.at(pointerID)
	c.pending, c.hasPend = target, true
	c.hasAct = false
}

// touchEventTarget is the element the events of a touch pointer go to: its
// capture target, which is the element it went down on unless a call moved
// the capture.
func (p *Page) touchEventTarget(pointerID int) NodeID {
	if ct, ok := p.captureTarget(pointerID); ok {
		return ct
	}
	return p.in().touchTarget
}

// isPointerEventType reports whether a type is one of the PointerEvent types:
// pointerdown and the rest, and the two capture events.
func isPointerEventType(typ string) bool {
	return strings.HasPrefix(typ, "pointer") || typ == "gotpointercapture" || typ == "lostpointercapture"
}
