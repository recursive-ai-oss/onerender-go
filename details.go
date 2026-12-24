package onerender

import "slices"

// Details elements (HTML Standard section 4.11.1): a click on the summary
// opens and closes one, its toggle event follows as a task, and those that
// share a name are exclusive.

// detailsOfSummary returns the details element a summary opens and closes:
// its parent, when the summary is that element's first summary child.
func (p *Page) detailsOfSummary(id NodeID) NodeID {
	t := p.tree
	n := &t.nodes[id]
	d := n.parent
	if n.kind != NodeElement || n.tag != "summary" || n.pseudo != PseudoNone || d == NoNode || t.nodes[d].tag != "details" {
		return NoNode
	}
	for k := t.nodes[d].first; k != NoNode; k = t.nodes[k].next {
		if t.nodes[k].kind == NodeElement && t.nodes[k].tag == "summary" {
			if k == id {
				return d
			}
			break
		}
	}
	return NoNode
}

// takesSummaryKeys reports whether Enter and Space on an element open and
// close a details element: its summary, or a details element that shows the
// default one.
func (p *Page) takesSummaryKeys(id NodeID) bool {
	return p.tree.valid(id) && (p.detailsOfSummary(id) != NoNode || p.lacksSummary(id))
}

// summaryKey handles a key press on a focused summary: Enter activates it at
// once, and Space does so on release, so neither scrolls.
func (p *Page) summaryKey(k KeyInput) bool {
	id := p.in().focus
	if k.Key != "Enter" && k.Key != " " || k.Modifiers&(ModControl|ModAlt|ModMeta) != 0 || !p.takesSummaryKeys(id) {
		return false
	}
	if k.Key == "Enter" {
		p.activateSummary(id)
	}
	return true
}

// activateSummary is a key activating a focused summary, or the details
// element that stands for its default summary.
func (p *Page) activateSummary(id NodeID) {
	if p.lacksSummary(id) {
		p.defaultSummary = id
		defer func() { p.defaultSummary = NoNode }()
	}
	p.userActivate(id)
}

// summaryActivation returns what a click on target activates to open or close
// a details element: its summary, the details element itself for the default
// summary, or NoNode. Interactive content inside a summary keeps its click to itself
// (HTML Standard section 4.11.2, the summary activation behaviour).
func (p *Page) summaryActivation(target NodeID, ev *Event) NodeID {
	t := p.tree
	if !t.valid(target) {
		return NoNode
	}
	if p.lacksSummary(target) && (p.defaultSummary == target || ev.fromPointer && p.onDefaultSummary(target, ev.ClientX, ev.ClientY)) {
		return target
	}
	later := NoNode
	for a := target; a != NoNode && t.valid(a); a = t.nodes[a].parent {
		switch t.nodes[a].tag {
		case "summary":
			if p.detailsOfSummary(a) != NoNode {
				return a
			}
			// A summary that is not one yet may be once the listeners have run.
			if later == NoNode {
				later = a
			}
		case "a", "area":
			if attrHas(t, a, "href") {
				return NoNode
			}
		case "input":
			if inputType(t, a) != "hidden" {
				return NoNode
			}
		case "audio", "video":
			if attrHas(t, a, "controls") {
				return NoNode
			}
		case "details":
			return later
		case "button", "select", "textarea", "label", "iframe", "embed", "object":
			return NoNode
		}
	}
	return later
}

// summaryActivate is the summary activation behaviour (HTML Standard section
// 4.11.2). Whether the element is still the summary for its parent details is
// asked now, after the click listeners, which may have removed or moved it.
func (p *Page) summaryActivate(el NodeID) {
	if !p.tree.valid(el) {
		return
	}
	if d := p.detailsOfSummary(el); d != NoNode {
		p.toggleDetails(d)
	} else if p.lacksSummary(el) {
		p.toggleDetails(el)
	}
}

// onDefaultSummary reports whether a point in viewport px lies on the default
// summary a details element without one shows: the rest of the element's own
// box is not part of it.
func (p *Page) onDefaultSummary(details NodeID, x, y float64) bool {
	hit, ok := p.hitLocal(x, y)
	return ok && hit.Element == details && p.inDefaultSummary(details, hit.LocalX, hit.LocalY)
}

// inDefaultSummary reports whether a point of a details element's border box
// is in the line of its default summary.
func (p *Page) inDefaultSummary(details NodeID, x, y float64) bool {
	for _, fr := range p.fragsOf(details) {
		if !fr.text {
			continue
		}
		// The summary is the anonymous block that holds the label.
		f := fr.f
		for f.parent != nil && !(f.Box != nil && f.Box.Anonymous && f.Box.Parent != nil && f.Box.Parent.Node == details) {
			f = f.parent
		}
		ox, oy := 0.0, 0.0
		for g := f; g.parent != nil && g.Node != details; g = g.parent {
			ox, oy = ox+g.X, oy+g.Y
		}
		return x >= ox && x < ox+f.W && y >= oy && y < oy+f.H
	}
	return false
}

// toggleDetails opens a closed details element and closes an open one, as
// the other default actions change attributes (see [Page.SetAttributeEditor]).
func (p *Page) toggleDetails(id NodeID) {
	p.settleDetails() // what the document brought comes before the click
	p.editAttr(id, "open", "", p.hasAttr(id, "open"))
	p.settleDetails()
}

// noteOpen is told when a details element gains or loses its open attribute,
// whoever changed it. It queues the toggle event: a task still waiting for
// the element is replaced by one that keeps its old state (HTML Standard
// section 4.11.1, the details notification task steps).
func (p *Page) noteOpen(id NodeID, open bool) {
	from, to := "closed", "open"
	i, ok := p.detailsTask[id]
	if !open && p.unannounced[id] {
		// Closed for joining a group: an element that nothing was told had
		// opened sends no event for closing again.
		delete(p.unannounced, id)
		if !ok {
			return
		}
	}
	if !open {
		from, to = to, from
	} else {
		p.opened = append(p.opened, id)
	}
	if ok && (i >= len(p.toggleQueue) || p.toggleQueue[i].id != id || p.toggleQueue[i].typ != EventToggle) {
		ok = false
		for j, t := range p.toggleQueue {
			if t.id == id && t.typ == EventToggle {
				i, ok = j, true
				break
			}
		}
	}
	if ok {
		from = p.toggleQueue[i].from
		p.toggleQueue[i].typ = "" // the task is dropped
	}
	if p.detailsTask == nil {
		p.detailsTask = map[NodeID]int{}
	}
	p.detailsTask[id] = len(p.toggleQueue)
	p.toggleQueue = append(p.toggleQueue, toggleTask{id, EventToggle, from, to})
}

// noteJoinedGroup is told that a details element with a name arrived in the
// tree or was renamed. If its group already has an open member, it is the one
// that closes (HTML Standard section 4.11.1, ensuring details exclusivity by
// closing the given element).
func (p *Page) noteJoinedGroup(id NodeID) {
	if p.joinedGroup == nil {
		p.joinedGroup = map[NodeID]bool{}
	}
	p.joinedGroup[id] = true
}

// settleDetails leaves at most one details element of each name group open,
// after elements were opened or joined a group since it last ran. An element
// that was opened closes the others (of several opened, the last stays open);
// one that joined a group with an open member closes itself, and of members
// that all joined together, as when a document loads, the first stays open.
func (p *Page) settleDetails() {
	if len(p.opened) == 0 && len(p.joinedGroup) == 0 {
		return
	}
	t := p.tree
	joined := p.joinedGroup
	p.joinedGroup = nil
	keep := map[string]NodeID{}
	for i := len(p.opened) - 1; i >= 0; i-- {
		id := p.opened[i]
		if joined[id] || !p.openDetails(id) || !t.attached(id) {
			continue
		}
		if name, _ := t.Attr(id, "name"); name != "" {
			if _, ok := keep[name]; !ok {
				keep[name] = id
			}
		}
	}
	p.opened = p.opened[:0]
	if len(keep) == 0 && len(joined) == 0 {
		return
	}
	// The open members of each name, in tree order.
	var names []string
	groups := map[string][]NodeID{}
	stack := []NodeID{t.root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !t.valid(n) {
			continue
		}
		if p.openDetails(n) {
			if name, _ := t.Attr(n, "name"); name != "" {
				if groups[name] == nil {
					names = append(names, name)
				}
				groups[name] = append(groups[name], n)
			}
		}
		for c := t.nodes[n].last; c != NoNode; c = t.nodes[c].prev {
			stack = append(stack, c)
		}
	}
	var closing []NodeID
	if p.unannounced == nil && len(joined) > 0 {
		p.unannounced = map[NodeID]bool{}
	}
	for _, name := range names {
		g := groups[name]
		if k, ok := keep[name]; ok {
			for _, n := range g {
				if n != k {
					closing = append(closing, n)
				}
			}
			continue
		}
		// Without an opening, only a member that just joined gives way.
		stay := g[0]
		if i := slices.IndexFunc(g, func(n NodeID) bool { return !joined[n] }); i >= 0 {
			stay = g[i]
		}
		for _, n := range g {
			if n != stay && joined[n] {
				closing = append(closing, n)
			}
		}
	}
	for _, n := range closing {
		if joined[n] {
			p.unannounced[n] = true
		}
		p.editAttr(n, "open", "", true)
	}
}

func (p *Page) openDetails(id NodeID) bool {
	return p.tree.valid(id) && p.tree.nodes[id].tag == "details" && p.hasAttr(id, "open")
}

// attached reports whether a node is part of the tree under the root.
func (t *Tree) attached(id NodeID) bool {
	for t.nodes[id].parent != NoNode {
		id = t.nodes[id].parent
	}
	return id == t.root
}

// rooted reports whether a node exists and hangs under the root: false for a
// freed node, for one taken out with [Tree.Remove] and for NoNode.
func (p *Page) rooted(id NodeID) bool {
	return p.tree.valid(id) && p.tree.attached(id)
}
