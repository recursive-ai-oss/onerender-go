package onerender

import "slices"

// Every click, whatever made it (mouse, tap, key, label, Activate or a mouse
// event a host dispatches again), takes one route: DispatchEvent. What the
// click activates is chosen before the listeners run, and what that element
// then does is read after them (DOM Standard section 2.9, dispatch: the
// activation target; HTML Standard section 4.10, activation behaviors).

type actKind uint8

const (
	actNone actKind = iota
	actControl
	actLabel
	actSummary
	actScrollPseudo
)

type clickAct struct {
	kind actKind
	el   NodeID // the control, the label, or the summary (or details for its default one)
	on   NodeID // the click's target
	pre  *activation
	// checkable says the control was a checkbox or radio button when the
	// click reached it: one that a listener turns into either does nothing.
	checkable bool
	// below holds, for a label, the nodes the click passed on its way up to it.
	below []NodeID
}

// activation is what legacy-pre-activation changed, to put back when a
// listener cancels the click.
type activation struct {
	checked, indet bool
	prev           NodeID // the radio button that was checked, or NoNode
}

// isClick reports whether an event runs activation behavior: a click that is a
// mouse event. An event a host builds itself is a plain Event and runs none,
// as with new Event("click") in browsers.
func isClick(ev *Event) bool {
	return ev.Type == EventClick && (ev.iface == "PointerEvent" || ev.iface == "MouseEvent")
}

// syncAfterListeners brings the form controls in line with what listeners
// changed since it last ran. It costs nothing while no listener runs.
func (p *Page) syncAfterListeners() {
	if t := p.evt; t != nil && t.ran != t.synced {
		t.synced = t.ran
		p.refreshControlsCurrent()
	}
}

// activationTarget returns what a click on target activates.
func (p *Page) activationTarget(target NodeID, ev *Event) clickAct {
	t := p.tree
	a := clickAct{on: target}
	if !t.valid(target) {
		return a
	}
	if p.isScrollPseudo(target) {
		a.kind, a.el = actScrollPseudo, target
		return a
	}
	if s := p.summaryActivation(target, ev); s != NoNode {
		a.kind, a.el = actSummary, s
		return a
	}
	inside := false // in interactive content below what is looked at
	for n, depth := target, 0; n != NoNode && t.valid(n) && depth < 1<<16; n, depth = t.nodes[n].parent, depth+1 {
		if depth > 0 && !ev.Bubbles {
			break
		}
		if t.nodes[n].synth {
			continue
		}
		if inside {
			// Only a label looks past interactive content, and asks again after
			// the listeners whether it still is.
			if t.nodes[n].tag == "label" {
				a.kind, a.el, a.below = actLabel, n, p.pathBelow(target, n)
				return a
			}
			continue
		}
		if c := p.control(n); c != nil {
			switch c.kind {
			case ckOption, ckOptgroup, ckFieldset, ckMeter, ckProgress:
				// no activation behavior: an ancestor's applies
			default:
				a.kind, a.el = actControl, n
				a.checkable = c.kind == ckCheckbox || c.kind == ckRadio
				return a
			}
		}
		switch t.nodes[n].tag {
		case "a", "area":
			// Following the link is the host's; the click stays the link's.
			if attrHas(t, n, "href") {
				inside = true
			}
			continue
		case "label":
			a.kind, a.el, a.below = actLabel, n, p.pathBelow(target, n)
			return a
		case "meter", "progress":
			continue
		}
		if p.interactiveContent(n) {
			inside = true
		}
	}
	return a
}

// pathBelow returns the nodes from target up to, and without, its ancestor el.
func (p *Page) pathBelow(target, el NodeID) []NodeID {
	var path []NodeID
	for n := target; n != el && n != NoNode; n = p.tree.nodes[n].parent {
		path = append(path, n)
	}
	return path
}

// dispatchClick dispatches a click and runs the activation behavior around it.
func (p *Page) dispatchClick(target NodeID, ev *Event) bool {
	p.syncAfterListeners()
	a := p.activationTarget(target, ev)
	if a.kind == actControl {
		a.pre = p.preActivate(a.el)
		if a.pre != nil && p.evt != nil {
			p.restyleInteraction() // listeners see :checked as it now is
		}
	}
	ok := p.dispatch(target, ev)
	p.syncAfterListeners()
	switch {
	case a.kind == actNone:
	case ok:
		p.runActivation(a, ev)
	case a.pre != nil:
		p.cancelActivation(a)
	}
	return ok
}

// preActivate runs the legacy-pre-activation behavior: a checkbox or radio
// button changes before click listeners run (HTML Standard section 4.10.5.1.15).
func (p *Page) preActivate(id NodeID) *activation {
	c := p.control(id)
	if c == nil || (c.kind != ckCheckbox && c.kind != ckRadio) || p.Disabled(id) {
		return nil
	}
	a := &activation{checked: c.checked, indet: c.indet, prev: NoNode}
	switch c.kind {
	case ckCheckbox:
		c.checked = !c.checked
		c.indet = false
		c.indetDirty = true
		c.checkedDirty = true
	case ckRadio:
		group := p.radioGroup(id)
		for _, m := range group {
			if a.prev == NoNode && p.control(m).checked {
				a.prev = m
			}
		}
		for _, m := range group {
			mc := p.control(m)
			mc.checked = m == id
			mc.checkedDirty = true
		}
	}
	return a
}

// cancelActivation is the legacy-canceled-activation behavior. It acts on what
// the element is now: a checkbox gets its state back, and a radio button gives
// the check back to the one that had it. When that one has left the group the
// clicked button stays checked (observed in browsers).
func (p *Page) cancelActivation(a clickAct) {
	c := p.control(a.el)
	if c == nil {
		return
	}
	switch c.kind {
	case ckCheckbox:
		c.checked, c.indet = a.pre.checked, a.pre.indet
		p.noteValueState(a.el, c)
	case ckRadio:
		group := p.radioGroup(a.el)
		switch {
		case a.pre.prev == NoNode:
			c.checked = false
		case slices.Contains(group, a.pre.prev):
			for _, m := range group {
				p.control(m).checked = m == a.pre.prev
			}
		}
		for _, m := range group {
			p.noteValueState(m, p.control(m))
		}
	default:
		return
	}
	p.restyleInteraction()
}

// runActivation runs the activation behavior of what the click reached.
func (p *Page) runActivation(a clickAct, ev *Event) {
	t := p.tree
	switch a.kind {
	case actScrollPseudo:
		p.scrollPseudoActivate(a.el)
	case actSummary:
		if p.clickStayed(a.el, a.on) {
			p.summaryActivate(a.el)
		}
	case actLabel:
		p.labelActivation(a, ev)
	case actControl:
		c := p.control(a.el)
		if c == nil {
			return
		}
		switch c.kind {
		case ckCheckbox, ckRadio:
			if a.checkable {
				p.checkedActivation(a, c)
			}
		case ckButton, ckInputButton, ckImage:
			if p.clickStayed(a.el, a.on) {
				p.buttonActivation(a.el, c, ev)
			}
		case ckFile:
			if t.attached(a.el) && !p.Disabled(a.el) {
				p.chooseFiles(a.el, c)
			}
		case ckColor:
			// a press on the swatch has opened the picker itself
			if !ev.fromPointer && p.in().open != a.el && t.attached(a.el) && !p.Disabled(a.el) {
				p.openPopup(a.el, c)
			}
		}
	}
}

// checkedActivation fires input and change on a checkbox or radio button that
// is still in the document.
func (p *Page) checkedActivation(a clickAct, c *ctl) {
	// A radio button has changed only if the click checked it and no listener
	// unchecked it again (observed in browsers).
	if p.tree.attached(a.el) && (c.kind == ckCheckbox || c.checked && (a.pre == nil || !a.pre.checked)) && (a.pre != nil || !p.Disabled(a.el)) {
		p.dispatchTrusted(a.el, "input", true, false, nil)
		p.dispatchTrusted(a.el, "change", true, false, nil)
		p.syncAfterListeners()
	}
	if c := p.control(a.el); c != nil {
		if c.kind == ckRadio {
			for _, m := range p.radioGroup(a.el) {
				p.noteValueState(m, p.control(m))
			}
		}
		p.noteValueState(a.el, c)
	}
	p.restyleInteraction()
}

// clickStayed reports whether a button or summary still has the click that
// reached it: the listeners may have moved the clicked node elsewhere in the
// document, or under interactive content, and then nothing happens. A clicked
// node they removed altogether changes nothing (observed in browsers).
func (p *Page) clickStayed(el, on NodeID) bool {
	return !p.rooted(on) || p.reaches(on, el)
}

// reaches reports whether el is on or an ancestor of it, with no interactive
// content on the way.
func (p *Page) reaches(on, el NodeID) bool {
	for n := on; n != NoNode; n = p.tree.nodes[n].parent {
		if n == el {
			return true
		}
		if p.interactiveContent(n) {
			break
		}
	}
	return false
}

// labelActivation forwards a label's click to its control, unless interactive
// content stands between the target and the label: that click is its own
// (HTML Standard sections 4.10.4 and 3.2.5.2.7). It is asked after the
// listeners, of the nodes the click passed on its way to the label: one that
// they moved still counts as it did, and one that has become or stopped being
// interactive content counts as it is now (observed in browsers).
func (p *Page) labelActivation(a clickAct, ev *Event) {
	// a label a listener took out of the document forwards nothing
	// (observed in browsers)
	if !p.tree.attached(a.el) {
		return
	}
	for _, n := range a.below {
		if p.tree.valid(n) && p.interactiveContent(n) {
			return
		}
	}
	lc := p.labelControl(a.el)
	if lc == NoNode || lc == a.on || isAncestorOrSelf(p.tree, lc, a.on) {
		return
	}
	if p.Focusable(lc) {
		p.Focus(lc, FocusOptions{FromPointer: ev.fromPointer})
		p.syncAfterListeners()
	}
	p.syntheticClick(lc, ev, ev.Trusted)
}

// Activate does what element.click() does: it dispatches a click that has no
// pointer behind it and runs the element's activation behavior. A click
// listener that calls it again for the same element does nothing.
func (p *Page) Activate(id NodeID) {
	p.syntheticClick(id, nil, false)
}

// userActivate is the click a key makes: like Activate, but trusted.
func (p *Page) userActivate(id NodeID) {
	p.syntheticClick(id, nil, true)
}

// syntheticClick dispatches a click at id. from, when set, is the click that
// caused it (a label's), whose position and modifiers it keeps.
func (p *Page) syntheticClick(id NodeID, from *Event, trusted bool) {
	p.refreshControls()
	if !p.tree.valid(id) || slices.Contains(p.clicking, id) {
		return
	}
	// only the element itself: what is inside a disabled button still takes
	// the click, and the button then does nothing (observed in browsers)
	if p.control(id) != nil && p.Disabled(id) {
		return
	}
	n := len(p.clicking)
	p.clicking = append(p.clicking, id)
	defer func() { p.clicking = p.clicking[:n] }()
	p.dispatchTrusted(id, EventClick, true, true, func(e *Event) {
		e.Trusted = trusted
		if from != nil {
			e.ClientX, e.ClientY = from.ClientX, from.ClientY
			e.PageX, e.PageY = from.PageX, from.PageY
			e.Modifiers = from.Modifiers
			e.Detail = from.Detail
		}
	})
}
