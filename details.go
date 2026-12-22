package onerender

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
	p.Activate(id)
}

// summaryActivation returns the details element a click on target toggles,
// or NoNode. Interactive content inside a summary keeps its click to itself
// (HTML Standard section 4.11.2, the summary activation behaviour).
func (p *Page) summaryActivation(target NodeID) NodeID {
	t := p.tree
	if !t.valid(target) {
		return NoNode
	}
	if p.lacksSummary(target) && (p.defaultSummary == target || p.clickFrom != nil && p.onDefaultSummary(target, p.clickFrom.in.X, p.clickFrom.in.Y)) {
		return target
	}
	for a := target; a != NoNode && t.valid(a); a = t.nodes[a].parent {
		switch t.nodes[a].tag {
		case "summary":
			if d := p.detailsOfSummary(a); d != NoNode {
				return d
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
		case "button", "select", "textarea", "label", "details", "iframe", "embed", "object":
			return NoNode
		}
	}
	return NoNode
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
	p.editAttr(id, "open", "", p.hasAttr(id, "open"))
	p.settleDetails()
}

// noteOpen is told when a details element gains or loses its open attribute,
// whoever changed it. It queues the toggle event: a task still waiting for
// the element is replaced by one that keeps its old state (HTML Standard
// section 4.11.1, the details notification task steps).
func (p *Page) noteOpen(id NodeID, open bool) {
	from, to := "closed", "open"
	if !open {
		from, to = to, from
	} else {
		p.opened = append(p.opened, id)
	}
	i, ok := p.detailsTask[id]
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

// settleDetails closes the other open members of the name group of each
// details element opened since it last ran; of several opened in one group,
// the last stays open.
func (p *Page) settleDetails() {
	if len(p.opened) == 0 {
		return
	}
	t := p.tree
	var keep map[string]NodeID
	for i := len(p.opened) - 1; i >= 0; i-- {
		id := p.opened[i]
		if !t.valid(id) || t.nodes[id].tag != "details" || !p.hasAttr(id, "open") {
			continue
		}
		if name, _ := t.Attr(id, "name"); name != "" {
			if _, ok := keep[name]; !ok {
				if keep == nil {
					keep = map[string]NodeID{}
				}
				keep[name] = id
			}
		}
	}
	p.opened = p.opened[:0]
	if keep == nil {
		return
	}
	var others []NodeID
	stack := []NodeID{t.root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !t.valid(n) {
			continue
		}
		if t.nodes[n].tag == "details" && p.hasAttr(n, "open") {
			name, _ := t.Attr(n, "name")
			if k, ok := keep[name]; ok && k != n {
				others = append(others, n)
			}
		}
		for c := t.nodes[n].last; c != NoNode; c = t.nodes[c].prev {
			stack = append(stack, c)
		}
	}
	for _, n := range others {
		p.editAttr(n, "open", "", true)
	}
}
