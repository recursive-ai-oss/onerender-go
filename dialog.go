package onerender

import "fmt"

// Dialogs (HTML Standard section 4.11.4): showModal puts a dialog in the top
// layer and blocks the rest of the page; Escape asks it to cancel and close;
// closing gives focus back to what had it.

// ShowModal makes a dialog modal, as showModal() does: it matches :modal,
// gets a ::backdrop and enters the top layer, the rest of the page becomes
// inert (see [Page.Inert]), and focus moves into the dialog: to its first
// descendant with the autofocus attribute, else its first focusable
// descendant, else the dialog itself. An element that had focus and is now
// inert loses it. A dialog is shown by its open attribute, which the host sets
// in the same change, because the page edits no document of its own.
func (p *Page) ShowModal(id NodeID) error {
	if _, err := p.elementWithAttr(id, "", ""); err != nil {
		return err
	}
	if p.tree.Tag(id) != "dialog" {
		return fmt.Errorf("%w: the element is not a dialog", ErrInvalidArgument)
	}
	if p.topIndex(id) >= 0 {
		return fmt.Errorf("%w: the dialog is modal already", ErrInvalidArgument)
	}
	p.top = append(p.top, topEntry{id: id, modal: true, restore: p.in().focus, invoker: NoNode})
	p.in().hoverStale = true
	p.restyleInteraction()
	p.Layout()
	p.focusDelegate(id)
	p.focusFixup()
	return nil
}

// focusDelegate moves focus into a dialog or popover that was just shown, as
// the dialog focusing steps do (HTML Standard section 4.11.4): the first
// descendant with autofocus that can take focus, else for a dialog the first
// focusable descendant. A popover moves focus only for autofocus.
func (p *Page) focusDelegate(id NodeID) {
	t := p.tree
	var first NodeID
	stack := []NodeID{id}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n != id && t.nodes[n].kind == NodeElement && !t.nodes[n].synth && p.Focusable(n) {
			if t.attrBool(n, "autofocus") {
				p.Focus(n, FocusOptions{})
				return
			}
			if first == NoNode {
				first = n
			}
		}
		var kids []NodeID
		for ch := t.nodes[n].first; ch != NoNode; ch = t.nodes[ch].next {
			kids = append(kids, ch)
		}
		for i := len(kids) - 1; i >= 0; i-- {
			stack = append(stack, kids[i])
		}
	}
	if t.attrBool(id, "autofocus") && p.Focusable(id) {
		p.Focus(id, FocusOptions{})
		return
	}
	if t.nodes[id].tag == "dialog" {
		if first != NoNode {
			p.Focus(first, FocusOptions{})
		} else if p.topModal() == id {
			// With nothing to focus the modal dialog takes the focus itself
			// (the dialog focusing steps use the dialog as the control).
			p.Focus(id, FocusOptions{modalDialog: true})
		}
	}
}

// focusFixup blurs the focused element when it became inert (HTML Standard
// section 6.6.4, the focus fixup rule).
func (p *Page) focusFixup() {
	if f := p.in().focus; f != NoNode && p.Inert(f) {
		p.Blur()
	}
}

// CloseModal takes a dialog out of the top layer, as close() does for a modal
// dialog: the page gives focus back to the element that had it when the
// dialog was shown, asks the host to remove the open attribute (see
// [Page.SetAttributeEditor]) and fires close. Dialogs that are not modal are
// closed by [Page.CloseDialog].
func (p *Page) CloseModal(id NodeID) {
	if i := p.topIndex(id); i >= 0 && p.top[i].modal {
		p.CloseDialog(id, "", false)
	}
}

// CloseDialog closes a dialog, as close(returnValue) does: it leaves the top
// layer when it was modal, loses its open attribute, gives focus back to the
// element that had it when the dialog was shown, and fires close at it. With
// setReturnValue the dialog's return value becomes returnValue. A dialog that
// is not open is left alone.
func (p *Page) CloseDialog(id NodeID, returnValue string, setReturnValue bool) {
	p.closeDialog(id, returnValue, setReturnValue, false)
}

// closeDialog is CloseDialog. With lateFocusout the focus return sends
// focusout and focusin after blur and focus: browsers do so when a submission
// of a method=dialog form closes the dialog, where close() and Escape send
// blur, focusout, focus, focusin (observed in Chrome).
func (p *Page) closeDialog(id NodeID, returnValue string, setReturnValue, lateFocusout bool) {
	if !p.tree.valid(id) || p.tree.Tag(id) != "dialog" {
		return
	}
	i := p.topIndex(id)
	modal := i >= 0 && p.top[i].modal
	if !modal && !p.hasAttr(id, "open") {
		return
	}
	if setReturnValue {
		p.lay().returnValue[id] = returnValue
	}
	var restore NodeID
	if modal {
		restore = p.top[i].restore
		p.removeTop(i)
	}
	if p.hasAttr(id, "open") {
		p.editAttr(id, "open", "", true)
	}
	p.restyleInteraction()
	p.Layout()
	// HTML Standard section 4.11.4, "close the dialog": focus goes back to the
	// element that had it when the dialog was shown if it is inside the dialog
	// or the dialog was modal; moving it directly gives the blur and focus
	// events their related targets.
	inside := p.in().focus != NoNode && isAncestorOrSelf(p.tree, id, p.in().focus)
	if restore != NoNode && p.tree.valid(restore) && (inside || modal) && p.Focusable(restore) {
		p.Focus(restore, FocusOptions{focusoutLate: lateFocusout})
	}
	// close is queued as a task of its own, so it fires at the next frame, after
	// the listeners of whatever closed the dialog (HTML Standard section 4.11.4).
	p.toggleQueue = append(p.toggleQueue, toggleTask{id: id, typ: EventClose})
	if inside && !(restore != NoNode && p.tree.valid(restore) && (inside || modal) && p.Focusable(restore)) {
		// Nothing to give focus back to: the element inside the closed dialog
		// loses it at the next update, in the focus fixup after the close task
		// (observed in browsers: close, then blur).
		p.toggleQueue = append(p.toggleQueue, toggleTask{id: id, typ: "focusfixup"})
	}
}

// DialogReturnValue returns the return value of a dialog: what the last
// [Page.CloseDialog] with a return value, or a submit button of a
// method=dialog form, set; "" before.
func (p *Page) DialogReturnValue(id NodeID) string {
	if p.layer == nil {
		return ""
	}
	return p.layer.returnValue[id]
}

// closeWatcherEscape runs what Escape does to the top layer: the most
// recently shown modal dialog or auto popover is dismissed, the dialog after
// a cancelable cancel event (HTML Standard section 4.11.4, the cancel
// action; section 6.12.3, close requests). It reports whether something
// took the key.
func (p *Page) closeWatcherEscape() bool {
	for i := len(p.top) - 1; i >= 0; i-- {
		e := p.top[i]
		if e.modal {
			if p.dispatchTrusted(e.id, EventCancel, false, true, nil) {
				p.CloseDialog(e.id, "", false)
			}
			return true
		}
		if k := p.popoverKind(e.id); k == popoverAuto || k == popoverHint {
			_ = p.HidePopover(e.id)
			return true
		}
	}
	return false
}
