package onerender

import "fmt"

// Popovers (HTML Standard section 6.12): the popover attribute makes an
// element hidden until it is shown into the top layer, by the page's methods
// or by a button's popovertarget. An auto popover closes on Escape and when
// a press begins and ends outside it; showing one closes the others that
// are not its ancestors.

type popoverState uint8

const (
	popoverNone popoverState = iota
	popoverAuto
	popoverHint
	popoverManual
)

// popoverKind reads the popover attribute: empty and auto are auto, hint is
// hint, and manual and every other value are manual (HTML Standard section
// 6.12.1); an element without the attribute is no popover.
func (p *Page) popoverKind(id NodeID) popoverState {
	v, ok := p.tree.Attr(id, "popover")
	if !ok {
		return popoverNone
	}
	switch asciiLower(v) {
	case "", "auto":
		return popoverAuto
	case "hint":
		return popoverHint
	}
	return popoverManual
}

// toggleEvent dispatches beforetoggle or toggle for a popover.
func (p *Page) toggleEvent(id NodeID, typ string, cancelable bool, from, to string) bool {
	return p.dispatchTrusted(id, typ, false, cancelable, func(e *Event) { e.OldState, e.NewState = from, to })
}

// ShowPopover puts a popover in the showing state, as showPopover() does: a
// cancelable beforetoggle fires, then it matches :popover-open and enters the
// top layer, and toggle fires. Showing an auto popover closes the auto
// popovers that are not its ancestors. Focus moves to a descendant with
// autofocus. The element must have a popover attribute and not be showing
// already; a beforetoggle listener that cancels the event keeps it hidden.
func (p *Page) ShowPopover(id NodeID) error { return p.showPopover(id, NoNode) }

func (p *Page) showPopover(id, invoker NodeID) error {
	if _, err := p.elementWithAttr(id, "popover", "the element has no popover attribute"); err != nil {
		return err
	}
	if p.topIndex(id) >= 0 {
		return fmt.Errorf("%w: the popover is showing", ErrInvalidArgument)
	}
	kind := p.popoverKind(id)
	if !p.toggleEvent(id, EventBeforeToggle, true, "closed", "open") {
		return nil
	}
	if p.topIndex(id) >= 0 || !p.tree.valid(id) {
		return nil // a listener showed it
	}
	switch kind {
	case popoverAuto:
		p.hidePopoversAbove(p.popoverAncestor(id, invoker, false), false)
	case popoverHint:
		p.hidePopoversAbove(p.popoverAncestor(id, invoker, true), true)
	}
	if p.topIndex(id) >= 0 {
		return nil
	}
	p.top = append(p.top, topEntry{id: id, restore: p.in().focus, invoker: invoker})
	p.restyleInteraction()
	p.Layout()
	p.focusDelegate(id)
	p.toggleEvent(id, EventToggle, false, "closed", "open")
	return nil
}

// HidePopover takes a popover out of the showing state, as hidePopover()
// does: the popovers shown above it hide first, beforetoggle fires, it leaves
// the top layer, focus returns to what had it when the popover was shown if
// it was inside, and toggle fires. A popover that is not showing is left
// alone.
func (p *Page) HidePopover(id NodeID) error {
	if _, err := p.elementWithAttr(id, "popover", "the element has no popover attribute"); err != nil {
		return err
	}
	i := p.topIndex(id)
	if i < 0 || p.top[i].modal {
		return nil
	}
	p.hidePopoversAbove(id, false)
	p.hideOne(id)
	return nil
}

// hideOne hides one showing popover.
func (p *Page) hideOne(id NodeID) {
	i := p.topIndex(id)
	if i < 0 || p.top[i].modal {
		return
	}
	p.toggleEvent(id, EventBeforeToggle, false, "open", "closed")
	i = p.topIndex(id)
	if i < 0 {
		return
	}
	restore := p.top[i].restore
	p.removeTop(i)
	p.restyleInteraction()
	p.Layout()
	if f := p.in().focus; f != NoNode && isAncestorOrSelf(p.tree, id, f) {
		p.Blur()
		if restore != NoNode && p.tree.valid(restore) && p.Focusable(restore) {
			p.Focus(restore, FocusOptions{})
		}
	}
	p.toggleEvent(id, EventToggle, false, "open", "closed")
}

// hidePopoversAbove hides the showing popovers shown after until, latest
// first, or all of them when until is NoNode (HTML Standard section 6.12.3,
// "hide all popovers until"). With hintsOnly only hint popovers hide.
func (p *Page) hidePopoversAbove(until NodeID, hintsOnly bool) {
	for guard := 0; guard < 1<<16; guard++ {
		var victim NodeID
		for i := len(p.top) - 1; i >= 0; i-- {
			e := p.top[i]
			if e.id == until {
				break
			}
			k := p.popoverKind(e.id)
			if e.modal || k == popoverManual || k == popoverNone || hintsOnly && k != popoverHint {
				continue
			}
			victim = e.id
			break
		}
		if victim == NoNode {
			return
		}
		n := len(p.top)
		p.hideOne(victim)
		if len(p.top) >= n {
			return // a listener put it back: stop rather than loop
		}
	}
}

// popoverAncestor returns the topmost showing popover among the ancestors of
// an element (a popover being shown, or any element the press reached) and of
// its invoker, or NoNode: the one that stays open when another shows or is
// pressed (HTML Standard section 6.12.3, "topmost popover ancestor").
// Manual popovers never count, and hint popovers count only when hints is
// set.
func (p *Page) popoverAncestor(id, invoker NodeID, hints bool) NodeID {
	t := p.tree
	best, bestAt := NoNode, -1
	consider := func(from NodeID) {
		for n, d := from, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
			if i := p.topIndex(n); i >= 0 && !p.top[i].modal && i > bestAt {
				switch p.popoverKind(n) {
				case popoverAuto:
				case popoverHint:
					if !hints {
						continue
					}
				default:
					continue
				}
				best, bestAt = n, i
			}
		}
	}
	if id != NoNode && t.valid(id) {
		consider(t.nodes[id].parent)
	}
	if invoker != NoNode {
		consider(invoker)
	}
	return best
}

// pressedPopover returns the popover a press on an element belongs to: the
// topmost showing popover that contains it, or that it invokes.
func (p *Page) pressedPopover(id NodeID) NodeID {
	t := p.tree
	best := p.popoverAncestor(NoNode, id, true)
	for n, d := id, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		for i := len(p.top) - 1; i >= 0; i-- {
			if p.top[i].invoker == n && (best == NoNode || p.topIndex(best) < i) {
				best = p.top[i].id
			}
		}
	}
	return best
}

// popoverPress notes where a primary press began, for light dismiss.
func (p *Page) popoverPress(t NodeID) {
	if len(p.top) == 0 {
		return
	}
	l := p.lay()
	l.popDown, l.popDownSet = p.pressedPopover(t), true
}

// popoverRelease light dismisses (HTML Standard section 6.12.3): a press that
// began and ended in the same popover, or outside every popover, closes the
// auto popovers shown above that one.
func (p *Page) popoverRelease(t NodeID) {
	l := p.layer
	if l == nil || !l.popDownSet {
		return
	}
	down := l.popDown
	l.popDown, l.popDownSet = NoNode, false
	if len(p.top) == 0 {
		return
	}
	if up := p.pressedPopover(t); up == down {
		p.hidePopoversAbove(down, false)
	}
}

// popoverTarget returns the popover a button invokes with popovertarget, or
// NoNode: the target must be an element of the document with the popover
// attribute, and a button that submits or resets a form invokes nothing
// (HTML Standard section 6.12.4).
func (p *Page) popoverTarget(id NodeID) NodeID {
	t := p.tree
	name, ok := t.Attr(id, "popovertarget")
	if !ok || p.Disabled(id) {
		return NoNode
	}
	c := p.control(id)
	if c == nil || c.kind != ckButton && c.kind != ckInputButton {
		return NoNode
	}
	if p.formOwner(id) != NoNode {
		typ := c.typ
		if c.kind == ckButton {
			typ = "submit"
			if v, ok := t.Attr(id, "type"); ok {
				switch asciiLower(trimHTMLSpace(v)) {
				case "button":
					typ = "button"
				case "reset":
					typ = "reset"
				}
			}
		}
		if typ == "submit" || typ == "reset" {
			return NoNode
		}
	}
	for i := 1; i < len(t.nodes); i++ {
		n := NodeID(i)
		if t.nodes[n].removed || t.nodes[n].kind != NodeElement || t.nodes[n].synth {
			continue
		}
		if v, _ := t.Attr(n, "id"); v == name && isAncestorOrSelf(t, t.root, n) {
			if p.popoverKind(n) != popoverNone {
				return n
			}
			return NoNode
		}
	}
	return NoNode
}

// popoverInvoke runs the activation of a button with popovertarget: the
// popovertargetaction attribute says show, hide or toggle (the default).
func (p *Page) popoverInvoke(id NodeID) {
	target := p.popoverTarget(id)
	if target == NoNode {
		return
	}
	action := "toggle"
	if v, ok := p.tree.Attr(id, "popovertargetaction"); ok {
		switch a := asciiLower(v); a {
		case "show", "hide":
			action = a
		}
	}
	showing := p.topIndex(target) >= 0
	switch {
	case showing && action != "show":
		_ = p.HidePopover(target)
	case !showing && action != "hide":
		_ = p.showPopover(target, id)
	}
}
