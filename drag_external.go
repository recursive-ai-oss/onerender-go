package onerender

// Drags that start outside the page. The window system hands the host a drag
// of files, text or a link; the host feeds it to the page, which runs the
// HTML drag-and-drop processing model (HTML Standard section 6.11.5) for the
// side that receives: dragenter, dragover, dragleave and drop. A drag that
// starts inside the page has a source in the page; there is no dragstart and
// no dragend here.

// dragOverInterval is how often dragover repeats while the pointer rests, in
// ms (HTML Standard section 6.11.5.2 asks for 350 ms, plus or minus 200).
const dragOverInterval = 350

type extDrag struct {
	data    *DataTransfer
	target  NodeID  // the current target element, NoNode when none accepts
	entered NodeID  // the element the pointer was last over
	op      string  // the current drag operation
	x, y    float64 // where the pointer last was
	mods    Modifiers
	overAt  float64 // host time of the last dragover
	outside bool    // the pointer is outside the page
}

// IsExternalDrag reports whether a drag begun with [Page.BeginExternalDrag]
// is in progress.
func (p *Page) IsExternalDrag() bool { return p.in().xd != nil }

// DragOperation returns the current drag operation of a drag in progress:
// "none", "copy", "link" or "move", the cursor the host shows between events.
// It is "none" when no drag is in progress.
func (p *Page) DragOperation() string {
	if xd := p.in().xd; xd != nil {
		return xd.op
	}
	return "none"
}

// BeginExternalDrag starts a drag that began outside the page, with the
// pointer at in.X, in.Y. The data holds what the source offers; the page uses
// its EffectAllowed ("uninitialized" allows every effect) and never changes
// its formats. It fires dragenter at the element under the pointer (the
// first [Page.MoveExternalDrag] fires dragover, as an operating system's
// enter and over notifications do) and returns the drag operation the host
// reports to the system. A
// drag already in progress is canceled first. A nil data is an empty store.
func (p *Page) BeginExternalDrag(data *DataTransfer, in PointerInput) string {
	p.CancelDrag()
	if data == nil {
		data = NewDataTransfer()
	}
	st := p.in()
	st.xd = &extDrag{data: data, target: NoNode, entered: NoNode, op: "none", outside: true}
	return p.dragUpdate(in)
}

// MoveExternalDrag moves the pointer of a drag in progress. It fires dragenter
// and dragleave when the element under the pointer changes and, when it does
// not, dragover at the current target, and returns the drag operation. A
// PointerLeave action means the pointer left the window: the target gets
// dragleave and the operation is "none". It returns "none" when no drag is in
// progress.
func (p *Page) MoveExternalDrag(in PointerInput) string {
	if p.in().xd == nil {
		return "none"
	}
	return p.dragUpdate(in)
}

// DropExternalDrag ends the drag with a drop at the pointer position. It
// fires the drop event at the current target when the operation is not
// "none", with the data readable, then runs the default action of an
// uncanceled drop: text/plain is inserted into a text control or editing
// host at the pointer, and files are given to a file input. It returns the
// drop effect for the host to report to the system ("none" when the drop was
// refused) and whether a drop happened. With no drag in progress it returns
// "none" and false.
func (p *Page) DropExternalDrag(in PointerInput) (effect string, dropped bool) {
	st := p.in()
	xd := st.xd
	if xd == nil {
		return "none", false
	}
	p.dragUpdate(in)
	st.xd = nil
	if xd.outside || xd.target == NoNode || xd.op == "none" || !p.tree.valid(xd.target) {
		if xd.target != NoNode && p.tree.valid(xd.target) {
			p.fireDrag("dragleave", xd.target, xd, in, xd.data.view(dtProtected))
		}
		return "none", false
	}
	dt := xd.data.view(dtReadOnly)
	dt.DropEffect = xd.op
	t := xd.target
	if p.fireDrag("drop", t, xd, in, dt) {
		// The default action of a drop nobody canceled.
		if p.dropDefault(t, xd.data, in) {
			return xd.op, true
		}
		return "none", true
	}
	if !xd.data.allows(dt.DropEffect) {
		return "none", true
	}
	return dt.DropEffect, true
}

// CancelDrag ends a drag in progress without a drop: the current target gets
// dragleave. It does nothing when no drag is in progress.
func (p *Page) CancelDrag() {
	st := p.in()
	xd := st.xd
	if xd == nil {
		return
	}
	st.xd = nil
	if xd.target != NoNode && p.tree.valid(xd.target) && !xd.outside {
		p.fireDrag("dragleave", xd.target, xd, PointerInput{X: xd.x, Y: xd.y, Modifiers: xd.mods}, xd.data.view(dtProtected))
	}
}

// dragBody is the element a drag target falls back to: the body, or the root.
func (p *Page) dragBody() NodeID {
	if b := p.rootBodyChild(); b != NoNode {
		return b
	}
	return p.tree.root
}

// dragDefaultEffect is the effect a drag starts with: the first of copy,
// move and link the source allows, changed by the modifier keys when they
// name an allowed effect (HTML Standard section 6.11.5.2; the keys are the
// ones desktop systems use).
func dragDefaultEffect(d *DataTransfer, m Modifiers) string {
	want := ""
	switch {
	case m&ModControl != 0 && m&ModShift != 0:
		want = "link"
	case m&ModControl != 0 || m&ModAlt != 0:
		want = "copy"
	case m&ModShift != 0:
		want = "move"
	}
	if want != "" && d.allows(want) {
		return want
	}
	for _, op := range [...]string{"copy", "move", "link"} {
		if d.allows(op) {
			return op
		}
	}
	return "none"
}

// fireDrag dispatches a drag event at target and returns false when a
// listener canceled it. dt is the store the listeners see.
func (p *Page) fireDrag(typ string, target NodeID, xd *extDrag, in PointerInput, dt *DataTransfer) bool {
	cancelable := typ != "dragleave"
	return p.dispatchTrusted(target, typ, true, cancelable, func(e *Event) {
		e.ClientX, e.ClientY = in.X, in.Y
		e.PageX, e.PageY = in.X+p.scrollX, in.Y+p.scrollY
		e.Modifiers = in.Modifiers
		e.DataTransfer = dt
		e.RelatedTarget = NoNode
		e.Buttons = 1
	})
}

// dragAccepts reports whether an element takes a drop by default: an enabled
// text control, an editing host or a file input, for data that suits it.
func (p *Page) dragAccepts(id NodeID, d *DataTransfer) bool {
	if cid := p.controlOf(id); cid != NoNode {
		if c := p.control(cid); c != nil {
			if p.Disabled(cid) {
				return false
			}
			if c.kind == ckFile {
				return len(d.files) > 0
			}
			if p.editable(c, cid) {
				return d.Data("text/plain") != "" || d.hasFormat("text/plain")
			}
			return false
		}
	}
	return p.EditingHost(id) != NoNode && d.hasFormat("text/plain")
}

func (d *DataTransfer) hasFormat(f string) bool {
	for _, it := range d.items {
		if it.format == f {
			return true
		}
	}
	return false
}

// dragUpdate is the drag-and-drop processing model's update step: it finds
// the element under the pointer, fires dragenter and dragleave where the
// target changes, and fires dragover at the current target.
func (p *Page) dragUpdate(in PointerInput) string {
	st := p.in()
	xd := st.xd
	xd.x, xd.y, xd.mods = in.X, in.Y, in.Modifiers
	p.Layout()
	under := NoNode
	if in.Action != PointerLeave {
		under = p.hitElement(in.X, in.Y)
	}
	prot := func() *DataTransfer {
		dt := xd.data.view(dtProtected)
		dt.DropEffect = dragDefaultEffect(xd.data, in.Modifiers)
		return dt
	}
	if under == NoNode {
		if !xd.outside && xd.target != NoNode && p.tree.valid(xd.target) {
			p.fireDrag("dragleave", xd.target, xd, in, prot())
		}
		xd.outside, xd.target, xd.entered, xd.op = true, NoNode, NoNode, "none"
		return "none"
	}
	xd.outside = false
	if xd.target != NoNode && !p.tree.valid(xd.target) {
		xd.target = NoNode
	}
	entering := under != xd.entered
	if entering {
		prev := xd.target
		xd.entered = under
		target, op := NoNode, "none"
		dt := prot()
		if !p.fireDrag("dragenter", under, xd, in, dt) {
			target, op = under, dt.DropEffect
			if !xd.data.allows(op) {
				op = "none"
			}
		} else if p.dragAccepts(under, xd.data) {
			target, op = under, dragDefaultEffect(xd.data, in.Modifiers)
		} else if body := p.dragBody(); body != under {
			// Nothing took the drag: the body is the target, and it
			// accepts only by canceling its own dragenter.
			dt = prot()
			if !p.fireDrag("dragenter", body, xd, in, dt) {
				target, op = body, dt.DropEffect
			}
		}
		if prev != NoNode && prev != target && p.tree.valid(prev) {
			p.fireDrag("dragleave", prev, xd, in, prot())
		}
		xd.target, xd.op = target, op
		xd.overAt = st.now // dragover follows with the next update
	}
	if xd.target != NoNode {
		// An update that entered a new element fires dragenter and dragleave
		// only; the next update fires dragover, as Chrome's drag controller
		// does for the OS's enter and over notifications.
		if !entering {
			p.dragOver(xd, in)
		}
	} else {
		xd.op = "none"
	}
	return xd.op
}

// dragOver fires dragover at the current target and settles the operation.
func (p *Page) dragOver(xd *extDrag, in PointerInput) {
	dt := xd.data.view(dtProtected)
	dt.DropEffect = dragDefaultEffect(xd.data, in.Modifiers)
	xd.overAt = p.in().now
	if !p.fireDrag("dragover", xd.target, xd, in, dt) {
		if xd.data.allows(dt.DropEffect) {
			xd.op = dt.DropEffect
		} else {
			xd.op = "none"
		}
		return
	}
	if p.dragAccepts(xd.target, xd.data) {
		xd.op = dragDefaultEffect(xd.data, in.Modifiers)
		return
	}
	xd.op = "none"
}

// dragRepeat repeats dragover while the pointer rests (HTML Standard
// section 6.11.5.2); Advance calls it.
func (p *Page) dragRepeat() {
	st := p.in()
	xd := st.xd
	if xd == nil || xd.outside || xd.target == NoNode || !p.tree.valid(xd.target) || st.now-xd.overAt < dragOverInterval {
		return
	}
	p.dragOver(xd, PointerInput{X: xd.x, Y: xd.y, Modifiers: xd.mods})
}

// dropDefault is the default action of a drop that no listener canceled. It
// reports whether the drop was taken.
func (p *Page) dropDefault(t NodeID, d *DataTransfer, in PointerInput) bool {
	if cid := p.controlOf(t); cid != NoNode && p.control(cid) != nil {
		c := p.control(cid)
		if p.Disabled(cid) {
			return false
		}
		switch {
		case c.kind == ckFile && len(d.files) > 0:
			p.chooseFilesFrom(cid, c, d.files)
			return true
		case p.editable(c, cid):
			text := d.Data("text/plain")
			if text == "" {
				return false
			}
			off := p.offsetAtPoint(cid, c, in.X, in.Y)
			p.Focus(cid, FocusOptions{})
			c.setSel(off, off)
			return p.replaceRange(cid, c, off, off, text, "insertFromDrop", "")
		}
		return false
	}
	if h := p.EditingHost(t); h != NoNode {
		text := d.Data("text/plain")
		if text == "" {
			return false
		}
		if pt, ok := p.hostPointAt(h, in.X, in.Y); ok {
			p.Focus(h, FocusOptions{})
			p.setHostSel(h, pt, false)
		}
		return p.hostInsert(h, text, "insertFromDrop", "")
	}
	return false
}
