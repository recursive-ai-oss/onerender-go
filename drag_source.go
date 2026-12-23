package onerender

import (
	"math"
	"strings"
)

// A drag that starts inside the page (HTML Standard section 6.11.5, the
// drag-and-drop processing model, source side). Pressing the primary button
// on a draggable element (draggable="true", or an img or an a with an href
// that does not say false), or on selected text (drag_selection.go), and
// moving the pointer farther than [InputOptions.DragStartDistance] fires
// dragstart at it. A listener may
// cancel it, and then nothing is dragged; otherwise the page takes the
// pointer over: it fires pointercancel, and no mouse or pointer events
// follow. Each pointer move fires drag at the source and the target-side
// events (dragenter, dragover, dragleave) at the elements under the pointer,
// as for a drag from outside the page, with the data the source stored in
// the dragstart. Releasing the button drops (drop at the target when the
// operation allows) and fires dragend at the source with the effect that
// came out.

// dragCandidate is a press that may turn into a drag.
type dragCandidate struct {
	el   NodeID // the draggable element, or the element pressed on selected text
	x, y float64
	set  bool
	// text marks a press on selected text, which keeps the selection; ctl is
	// the text control that holds it, or NoNode for the document's.
	text bool
	ctl  NodeID
	// held marks a press on selected text that keeps the selection without a
	// drag: its pointerdown was canceled. canceled marks one whose dragstart
	// was canceled, or that may not be dragged.
	held, canceled bool
}

// saysDraggable reports whether an element's draggable attribute is true.
func (p *Page) saysDraggable(id NodeID) bool {
	v, ok := p.tree.Attr(id, "draggable")
	return ok && asciiLower(strings.TrimSpace(v)) == "true"
}

// isDraggable reports whether an element is draggable by default or by its
// draggable attribute (HTML Standard section 6.11.1).
func (p *Page) isDraggable(id NodeID) bool {
	t := p.tree
	if v, ok := t.Attr(id, "draggable"); ok {
		switch asciiLower(strings.TrimSpace(v)) {
		case "true":
			return true
		case "false":
			return false
		}
	}
	switch t.Tag(id) {
	case "img":
		return true
	case "a":
		_, ok := t.Attr(id, "href")
		return ok
	}
	return false
}

// dragCandidateAt records the draggable element, if any, a primary press
// landed in.
func (p *Page) dragCandidateAt(t NodeID, in PointerInput) {
	st := p.in()
	st.dragCand = dragCandidate{}
	for n, i := t, 0; n != NoNode && p.tree.valid(n) && i < 4096; n, i = p.tree.nodes[n].parent, i+1 {
		if p.tree.Kind(n) == NodeElement && !p.tree.nodes[n].synth && p.isDraggable(n) {
			st.dragCand = dragCandidate{el: n, x: in.X, y: in.Y, set: true}
			return
		}
	}
}

// dragMove handles a mouse move for the source side of a drag. It reports
// whether the move belongs to a drag and the pointer events must not fire.
func (p *Page) dragMove(in PointerInput, e ptrEvent) bool {
	st := p.in()
	if xd := st.xd; xd != nil && xd.internal {
		p.fireSourceDrag("drag", xd.src, xd, in, true)
		p.dragUpdate(in)
		return true
	}
	c := &st.dragCand
	if !c.set {
		return false
	}
	if st.buttons&1 == 0 {
		*c = dragCandidate{}
		return false
	}
	if c.held || c.canceled {
		return false
	}
	dist := st.opts.DragStartDistance
	if dist <= 0 {
		dist = DefaultInputOptions().DragStartDistance
	}
	if math.Hypot(in.X-c.x, in.Y-c.y) <= dist {
		return false
	}
	cand := *c
	*c = dragCandidate{}
	if !p.tree.valid(cand.el) {
		return false
	}
	src, dt := cand.el, p.NewDataTransfer()
	var text *dragText
	if cand.text {
		var ok bool
		if text, dt, ok = p.dragTextSource(cand.ctl); !ok {
			return false
		}
	}
	start := PointerInput{X: cand.x, Y: cand.y, Modifiers: in.Modifiers}
	xd := &extDrag{data: dt, target: NoNode, entered: NoNode, op: "none", internal: true, src: src, text: text}
	if !p.fireSourceDrag("dragstart", src, xd, start, true) || cand.text && p.isPassword(cand.ctl) {
		// Canceled, or a password, which a browser announces with its
		// bullets and then does not drag: nothing is dragged, and the release
		// places the caret where it happens (observed in browsers).
		if cand.text && st.buttons&1 != 0 {
			cand.canceled = true
			*c = cand
		}
		return false
	}
	// The page takes the pointer over for the drag.
	e.button, e.buttons = -1, 0
	e.noContact()
	p.fireMouse("pointercancel", src, e, true, false)
	st.downTarget, st.active, st.suppressMouse = NoNode, NoNode, false
	st.xd, st.dragEnded = xd, nil
	p.dragUpdate(in)
	p.restyleInteraction()
	return true
}

// fireSourceDrag fires a drag event at the source of a drag. The store a
// dragstart listener sees is the writable one; later events see it protected.
func (p *Page) fireSourceDrag(typ string, target NodeID, xd *extDrag, in PointerInput, cancelable bool) bool {
	var dt *DataTransfer
	switch typ {
	case "dragstart":
		dt = xd.data
	default:
		dt = xd.data.view(dtProtected)
		dt.dropEffect = xd.op
	}
	return p.dispatchTrusted(target, typ, true, cancelable, func(ev *Event) {
		ev.ClientX, ev.ClientY = in.X, in.Y
		ev.PageX, ev.PageY = in.X+p.scrollX, in.Y+p.scrollY
		ev.ScreenX, ev.ScreenY = in.X, in.Y
		ev.Modifiers = in.Modifiers
		ev.Buttons = p.in().buttons
		ev.DataTransfer = dt
		ev.RelatedTarget = NoNode
	})
}

// dragUp ends a drag at the release of the button: the drop, then dragend at
// the source. It reports whether a drag was in progress.
func (p *Page) dragUp(in PointerInput) bool {
	st := p.in()
	c := &st.dragCand
	if xd := st.xd; xd == nil || !xd.internal {
		*c = dragCandidate{}
		return false
	}
	xd := st.xd
	effect, _ := p.DropExternalDrag(in)
	st.dragEnded = nil
	p.endDrag(xd, effect, in)
	return true
}

// endDrag fires dragend at the source of a drag with the effect that came
// out.
func (p *Page) endDrag(xd *extDrag, effect string, in PointerInput) {
	st := p.in()
	xd.op = effect
	if p.tree.valid(xd.src) {
		p.fireSourceDrag("dragend", xd.src, xd, in, false)
	}
	st.downTarget, st.active = NoNode, NoNode
	p.restyleInteraction()
}

// FinishDrag ends a drag that started in the page and that the host handed to
// the system, with the effect the system reports: "none", "copy", "link" or
// "move". It fires dragend at the source, and a "move" of text dragged from a
// text field or an editing host deletes that text (beforeinput and input of
// type deleteByDrag), unless a drop inside the page has deleted it already.
// Call it once the system's drag is over, also after [Page.DropExternalDrag]
// took the drop in this page; it takes the primary button as released. It
// reports false, and does nothing, when no drag from this page is open. An
// effect the drag's source does not allow, and any other string, counts as
// "none".
func (p *Page) FinishDrag(effect string) bool {
	st := p.in()
	xd := st.xd
	if xd == nil || !xd.internal {
		xd = st.dragEnded
	}
	if xd == nil {
		return false
	}
	if st.xd == xd {
		st.xd = nil
	}
	st.dragEnded = nil
	st.buttons &^= buttonMask(0)
	if effect != "copy" && effect != "link" && effect != "move" || !xd.data.allows(effect) {
		effect = "none"
	}
	if p.movesDragText(xd.text, effect) {
		p.deleteDragText(xd.text)
	}
	xd.text = nil
	p.endDrag(xd, effect, PointerInput{X: xd.x, Y: xd.y, Modifiers: xd.mods})
	return true
}

// abortDrag ends a drag from this page that the user gave up: dragleave at the
// current target, then dragend with no effect.
func (p *Page) abortDrag(xd *extDrag) {
	in := PointerInput{X: xd.x, Y: xd.y, Modifiers: xd.mods}
	p.dragUpdate(PointerInput{Action: PointerLeave, X: xd.x, Y: xd.y, Modifiers: xd.mods})
	if p.in().xd == xd {
		p.in().xd = nil
	}
	p.endDrag(xd, "none", in)
}

// isPassword reports whether a node is a password field.
func (p *Page) isPassword(id NodeID) bool {
	if id == NoNode {
		return false
	}
	c := p.control(id)
	return c != nil && c.typ == "password"
}
