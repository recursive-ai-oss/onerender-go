package onerender

// Drags that start outside the page. The window system hands the host a drag
// of files, text or a link; the host feeds it to the page, which runs the
// HTML drag-and-drop processing model (HTML Standard section 6.11.5) for the
// side that receives: dragenter, dragover, dragleave and drop. A drag that
// starts inside the page has a source in the page and goes through the same
// target side; see drag_source.go for its dragstart, drag and dragend.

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
	rel     NodeID  // relatedTarget of the next event: the element the pointer came from or went to
	// internal marks a drag whose source is in the page: src is the element
	// that got dragstart and will get dragend.
	internal bool
	src      NodeID
	// text is the selected text being dragged, until it has been moved.
	text *dragText
}

// IsExternalDrag reports whether a drag is in progress, whether it began
// outside the page with [Page.BeginExternalDrag] or in it, from a draggable
// element or selected text.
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
		data = p.NewDataTransfer()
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
	if xd.internal {
		st.dragEnded = xd
	}
	if xd.outside || xd.target == NoNode || !p.tree.valid(xd.target) {
		return "none", false
	}
	if xd.op == "none" {
		if xd.internal {
			// A release where nothing takes the drag leaves the target (HTML
			// Standard section 6.11.5).
			xd.rel = NoNode
			p.fireDrag("dragleave", xd.target, xd, in, xd.data.view(dtProtected))
		}
		return "none", false
	}
	dt := xd.data.view(dtReadOnly)
	dt.dropEffect = xd.op
	t := xd.target
	// Only the default action of a drop in the page moves dragged text: a
	// listener that takes the drop decides what it means (observed in
	// browsers).
	defer func() { xd.text = nil }()
	if p.fireDrag("drop", t, xd, in, dt) {
		// The default action of a drop nobody canceled.
		if p.dropDefault(t, xd, in) {
			return xd.op, true
		}
		return "none", true
	}
	if !xd.data.allows(dt.dropEffect) {
		return "none", true
	}
	return dt.dropEffect, true
}

// CancelDrag ends a drag in progress without a drop and without further
// events (a host that wants a dragleave moves the pointer out of the page
// first with a [PointerLeave] action). It does nothing when no drag is in
// progress.
func (p *Page) CancelDrag() { p.in().xd = nil }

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
		if xd.internal {
			// The button that drags is still down, at the drop too (observed
			// in browsers).
			e.Buttons = buttonMask(0)
		}
		e.DataTransfer = dt
		e.RelatedTarget = NoNode
		if typ == "dragleave" {
			dt.dropEffect = "none"
		}
		if typ == "dragenter" || typ == "dragleave" {
			e.RelatedTarget = xd.rel
		}
		if dt.effectAllowed == "uninitialized" {
			dt.effectAllowed = "all" // what a page reads from a drag it did not start
		}
		e.ScreenX, e.ScreenY = in.X, in.Y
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
		dt.dropEffect = dragDefaultEffect(xd.data, in.Modifiers)
		return dt
	}
	if under == NoNode {
		if !xd.outside && xd.target != NoNode && p.tree.valid(xd.target) {
			xd.rel = NoNode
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
		// The element under the pointer is the target whatever its dragenter
		// did (Chrome fires dragover at it either way); canceling dragenter or
		// a control that takes the data sets the operation until dragover
		// decides.
		target, op := under, "none"
		dt := prot()
		xd.rel = NoNode
		if prev != NoNode && p.tree.valid(prev) {
			xd.rel = prev
		}
		if !p.fireDrag("dragenter", under, xd, in, dt) {
			op = dt.dropEffect
			if !xd.data.allows(op) {
				op = "none"
			}
		} else if p.dragAccepts(under, xd.data) {
			op = p.dragAcceptEffect(under, xd, in)
		}
		if prev != NoNode && prev != target && p.tree.valid(prev) {
			xd.rel = under
			p.fireDrag("dragleave", prev, xd, in, prot())
			xd.rel = NoNode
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
	dt.dropEffect = dragDefaultEffect(xd.data, in.Modifiers)
	xd.overAt = p.in().now
	if !p.fireDrag("dragover", xd.target, xd, in, dt) {
		if xd.data.allows(dt.dropEffect) {
			xd.op = dt.dropEffect
		} else {
			xd.op = "none"
		}
		return
	}
	if p.dragAccepts(xd.target, xd.data) {
		xd.op = p.dragAcceptEffect(xd.target, xd, in)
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
// reports whether the drop was taken. Text dragged from this page and dropped
// with "move" is deleted where it came from before it is inserted, and ends
// up selected; a drop inside the dragged text itself changes nothing.
func (p *Page) dropDefault(t NodeID, xd *extDrag, in PointerInput) bool {
	d, from := xd.data, xd.text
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
			if from.inDragField(cid, off) {
				return false
			}
			moved := false
			if p.movesDragText(from, xd.op) {
				xd.text = nil
				moved = p.deleteDragText(from)
				if moved && from.ctl == cid && off >= from.b {
					off -= from.b - from.a
				}
			}
			p.Focus(cid, FocusOptions{})
			off = min(off, utf16Len(c.value))
			c.setSel(off, off)
			if !p.replaceRange(cid, c, off, off, text, "insertFromDrop", "") {
				return false
			}
			if moved && from.ctl == cid && len(c.undo) > 1 {
				// A move within a field is one step to undo.
				c.undo = c.undo[:len(c.undo)-1]
				c.lastEdit = ""
			}
			if from != nil {
				p.trackSelection(cid, c, func() { c.setSel(off, c.selF) })
				if moved && from.ctl == cid {
					c.noteAfter()
				}
				p.touchControl(cid, c)
			}
			return true
		}
		return false
	}
	h := p.EditingHost(t)
	if h == NoNode {
		return false
	}
	text := d.Data("text/plain")
	if text == "" {
		return false
	}
	pt, ok := p.hostPointAt(h, in.X, in.Y)
	if ok && from != nil && from.host == h && p.inDragHost(from, pt) {
		return false
	}
	moved := false
	if p.movesDragText(from, xd.op) {
		xd.text = nil
		if ok && from.host == h {
			// The deletion renames and joins text nodes: the point is found
			// again by the text before it.
			off, total := p.hostTextOffset(h, pt)
			after := p.cmpPoints(pt, from.to) >= 0
			atStart := pt.Offset == 0
			moved = p.deleteDragText(from)
			if moved && after {
				_, left := p.hostTextOffset(h, TextPosition{Node: h})
				off = max(off-(total-left), 0)
			}
			pt, ok = p.hostAtTextOffset(h, off, atStart)
		} else {
			moved = p.deleteDragText(from)
		}
	}
	if !p.tree.valid(h) || p.EditingHost(h) != h {
		return false
	}
	if ok && p.tree.valid(pt.Node) {
		p.Focus(h, FocusOptions{})
		p.setHostSel(h, pt, false)
	}
	start, _ := p.hostRange(h)
	at, _ := p.hostTextOffset(h, start)
	var rich *DataTransfer
	if !p.hostPlain(h) {
		// A rich host is told of a drop through a data transfer (Input
		// Events section 5.1.2).
		rich = d.view(dtReadOnly)
	}
	if !p.hostInsertData(h, text, "insertFromDrop", "", rich) {
		return false
	}
	if moved && from.host == h {
		// A move within a host is one step to undo.
		if es := p.hostEdit(); len(es.undo) > 1 {
			es.undo = es.undo[:len(es.undo)-1]
		}
	}
	if from != nil && p.sel != nil {
		if s, found := p.hostAtTextOffset(h, at, true); found {
			p.setDocSelection(s, p.sel.focus, false)
		}
	}
	return true
}

// DragCaret returns the caret rectangle a drag in progress shows: where the
// dragged text would be inserted if it were dropped now, in viewport
// coordinates, one px wide. It reports false when no drag is in progress, the
// drag has no text/plain data, or the element under the pointer takes no text
// (a text control or editing host that is enabled and writable). A host
// draws the bar over the page while the drag lasts, as browsers do, and
// removes it when the drag ends.
func (p *Page) DragCaret() (Rect, bool) {
	xd := p.in().xd
	if xd == nil || xd.outside || xd.target == NoNode || !p.tree.valid(xd.target) || xd.op == "none" || !xd.data.hasFormat("text/plain") {
		return Rect{}, false
	}
	p.Layout()
	t := xd.target
	if cid := p.controlOf(t); cid != NoNode {
		c := p.control(cid)
		if c == nil || p.Disabled(cid) || !p.editable(c, cid) {
			return Rect{}, false
		}
		off := p.offsetAtPoint(cid, c, xd.x, xd.y)
		if r, ok := p.verticalCaret(cid, c, off); ok {
			return r, true
		}
		q := p.caretAt(cid, c, off)
		if !q.ok {
			return Rect{}, false
		}
		return Rect{q.x + p.scrollX, q.y + p.scrollY, 1, q.h}, true
	}
	if h := p.EditingHost(t); h != NoNode {
		if pt, ok := p.hostPointAt(h, xd.x, xd.y); ok {
			return p.caretRect(pt)
		}
	}
	return Rect{}, false
}
