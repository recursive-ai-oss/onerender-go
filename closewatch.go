package onerender

// Close requests (HTML Standard section 6.12.3 and the close watcher rules of
// section 4.11.4): modal dialogs, dialogs opened with ShowDialog and auto and
// hint popovers form one stack in the order they opened. A close request (the
// Escape key, or a host's back gesture through [Page.RequestClose]) closes
// the newest entry that takes one.

// watchEntry is an open non-modal dialog on the close-watcher stack.
type watchEntry struct {
	id  NodeID
	seq uint64
}

type closedByState uint8

const (
	closedByAuto closedByState = iota
	closedByAny
	closedByCloseRequest
	closedByNone
)

// nextWatchSeq numbers an entry for the close-watcher order.
func (p *Page) nextWatchSeq() uint64 {
	l := p.lay()
	l.seq++
	return l.seq
}

func (p *Page) hasPlainWatchers() bool { return p.layer != nil && len(p.layer.plain) > 0 }

// dropPlainWatcher removes a dialog from the non-modal part of the stack.
func (p *Page) dropPlainWatcher(id NodeID) {
	l := p.layer
	if l == nil {
		return
	}
	for i, w := range l.plain {
		if w.id == id {
			l.plain = append(l.plain[:i], l.plain[i+1:]...)
			return
		}
	}
}

// dialogClosedBy reads the closedby attribute: any, closerequest and none;
// a missing or unknown value is the auto state.
func (p *Page) dialogClosedBy(id NodeID) closedByState {
	v, ok := p.tree.Attr(id, "closedby")
	if !ok {
		return closedByAuto
	}
	switch asciiLower(v) {
	case "any":
		return closedByAny
	case "closerequest":
		return closedByCloseRequest
	case "none":
		return closedByNone
	}
	return closedByAuto
}

// dialogTakesCloseRequest says whether a dialog closes on a close request:
// closedby=any and closedby=closerequest do, none does not, and the auto
// state does for a modal dialog only.
func (p *Page) dialogTakesCloseRequest(id NodeID, modal bool) bool {
	switch p.dialogClosedBy(id) {
	case closedByAny, closedByCloseRequest:
		return true
	case closedByNone:
		return false
	}
	return modal
}

// closeWatchers returns the nodes on the close-watcher stack, newest first.
// Stale entries (removed, or closed behind the page's back) are left out.
func (p *Page) closeWatchers() []watchEntry {
	var out []watchEntry
	for _, e := range p.top {
		if p.tree.valid(e.id) {
			out = append(out, watchEntry{e.id, e.seq})
		}
	}
	if l := p.layer; l != nil {
		for _, w := range l.plain {
			if p.tree.valid(w.id) && p.tree.Tag(w.id) == "dialog" && p.hasAttr(w.id, "open") && p.topIndex(w.id) < 0 {
				out = append(out, w)
			}
		}
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].seq > out[j-1].seq; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// closeTaker returns the newest entry that takes a close request, and
// whether it is a dialog.
func (p *Page) closeTaker() (id NodeID, dialog bool) {
	for _, w := range p.closeWatchers() {
		if p.tree.Tag(w.id) == "dialog" {
			i := p.topIndex(w.id)
			if p.dialogTakesCloseRequest(w.id, i >= 0 && p.top[i].modal) {
				return w.id, true
			}
			continue
		}
		if k := p.popoverKind(w.id); k == popoverAuto || k == popoverHint {
			return w.id, false
		}
	}
	return NoNode, false
}

// HasCloseWatcher reports whether a close request would close something: a
// modal dialog without closedby=none, a dialog opened with [Page.ShowDialog]
// whose closedby is closerequest or any, or a showing auto or hint popover.
// A host with a back button asks it before sending [Page.RequestClose].
func (p *Page) HasCloseWatcher() bool {
	id, _ := p.closeTaker()
	return id != NoNode
}

// RequestClose sends a close request, as the Escape key does: the newest
// entry of the stack that takes one closes (see [Page.HasCloseWatcher]). A
// dialog gets a cancel event first and stays open when a listener cancels
// it; a popover hides. It reports whether an entry took the request, a
// canceled one included. The cancel event is cancelable only when the user
// pressed a key or button since a close request last used that (observed in
// Chrome; HTML Standard close watchers, history-action activation).
func (p *Page) RequestClose() bool {
	id, dialog := p.closeTaker()
	if id == NoNode {
		return false
	}
	if !dialog {
		_ = p.HidePopover(id)
		return true
	}
	cancelable := p.in().activation
	p.in().activation = false
	if p.dispatchTrusted(id, EventCancel, false, cancelable, nil) {
		p.closeDialog(id, "", false, closeEscape)
	}
	return true
}

// hideOpenPopoversFor hides the showing auto and hint popovers that are not
// ancestors of a dialog that just opened (HTML Standard section 4.11.4, the
// show steps); manual popovers stay.
func (p *Page) hideOpenPopoversFor(dialog NodeID) {
	p.hidePopoversAbove(p.popoverAncestor(dialog, NoNode, true), false)
}

// lightDismissDialog asks the newest closedby=any dialog to close when a
// press and its release both landed outside it (HTML Standard, light dismiss
// of a dialog). A modal dialog's backdrop belongs to the dialog, so a hit on
// the dialog itself is outside when the point is outside its box.
func (p *Page) lightDismissDialog(down NodeID, dx, dy float64, up NodeID, ux, uy float64) {
	for _, w := range p.closeWatchers() {
		if p.tree.Tag(w.id) != "dialog" || p.dialogClosedBy(w.id) != closedByAny {
			continue
		}
		if p.outsideDialog(w.id, down, dx, dy) && p.outsideDialog(w.id, up, ux, uy) {
			cancelable := p.in().activation
			p.in().activation = false
			if p.dispatchTrusted(w.id, EventCancel, false, cancelable, nil) {
				p.closeDialog(w.id, "", false, closeEscape)
			}
		}
		return
	}
}

// outsideDialog says whether a pointer position that hit an element is
// outside a dialog.
func (p *Page) outsideDialog(dialog, hit NodeID, x, y float64) bool {
	if hit == NoNode || !p.tree.valid(hit) || !isAncestorOrSelf(p.tree, dialog, hit) {
		return true
	}
	if hit != dialog {
		return false
	}
	if i := p.topIndex(dialog); i < 0 || !p.top[i].modal {
		return false
	}
	sx, sy := 0.0, 0.0
	if p.root != nil {
		sx, sy = p.ScrollOffset(p.root.Node)
	}
	for _, r := range p.Rects(dialog) {
		if x+sx >= r.X && x+sx < r.X+r.W && y+sy >= r.Y && y+sy < r.Y+r.H {
			return false
		}
	}
	return true
}
