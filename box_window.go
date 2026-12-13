package onerender

// Boxes of a long block container are made again only where the children
// changed. The children before the first change and after the last keep
// their boxes, because making them again would find each box with the style
// it already had and leave it as it was.

// minWindowKids is the number of boxes a container needs before its boxes are
// made again by window; a short container is cheaper made again whole.
const minWindowKids = 64

// childWindow is the part of a container's children that has to be made
// again: the nodes from start up to, not including, stop. Boxes before it and
// after it are kept.
type childWindow struct {
	start, stop NodeID
	// front and back are the numbers of boxes kept before and after.
	front, back int
}

// splice puts the boxes made for the window between the kept ones. Where the
// old list has room the boxes after the window move in place.
func (w *childWindow) splice(old, made []*Box) []*Box {
	lo, hi := w.front, len(old)-w.back
	n := len(old) - (hi - lo) + len(made)
	if n <= cap(old) {
		out := old[:n]
		copy(out[lo+len(made):], old[hi:hi+w.back])
		copy(out[lo:], made)
		for i := n; i < len(old); i++ {
			old[i] = nil
		}
		return out
	}
	out := make([]*Box, n, n+n/8+8)
	copy(out, old[:lo])
	copy(out[lo:], made)
	copy(out[lo+len(made):], old[hi:])
	return out
}

// windowReplacedTag reports whether an element of this kind may make a
// replaced box, which the build decides afresh from the page's resources.
func windowReplacedTag(tag string) bool {
	switch tag {
	case "img", "svg", "video", "iframe", "object", "canvas", "embed", "audio", "input", "progress", "meter",
		"br", "select", "details", "summary", "fieldset", "textarea", "button", "legend":
		return true
	}
	return false
}

// keptBox reports whether the block box ch stands for node id exactly as a
// build would make it again: the same style, nothing marked, a plain block.
func (p *Page) keptBox(ch *Box, id NodeID) bool {
	cn := &p.tree.nodes[id]
	st := cn.style
	if st == nil || ch.Node != id || ch.Style != st || ch.dirty || ch.sub || ch.queued || !ch.built || ch.Kind != BoxBlock ||
		ch.Atomic || ch.OutOfFlow || ch.Anonymous || ch.Continuation || ch.cold != nil && (ch.cold.around != nil || len(ch.cold.runIns) != 0) ||
		cn.pseudo != PseudoNone || p.boxOf[id] != ch || windowReplacedTag(cn.tag) || st.RunIn || st.rubySpan {
		return false
	}
	return st.Display == DisplayBlock || st.Display == DisplayListItem
}

// childWindow finds what a rebuild of the children of a needs to make again,
// or nil when it has to make them all.
func (p *Page) childWindow(a *Box) *childWindow {
	t := p.tree
	n := len(a.Children)
	if n < minWindowKids || !a.built || a.Kind != BoxBlock || a.Anonymous || a.Node == NoNode || a.Style == nil || p.runInSeen ||
		a.cold != nil && (a.cold.marker != nil || len(a.cold.runIns) != 0) {
		return nil
	}
	an := &t.nodes[a.Node]
	switch a.Style.Display {
	case DisplayBlock, DisplayFlowRoot, DisplayListItem:
	default:
		return nil
	}
	if an.pseudo != PseudoNone || an.tag == "details" || an.tag == "select" || an.tag == "fieldset" || an.tag == "svg" || a.Style.ContentHidden ||
		windowReplacedTag(an.tag) && an.tag != "fieldset" {
		return nil
	}
	// A node that makes no box is skipped as the build skips it: white space
	// alone between blocks, and an element with no style.
	skippable := func(id NodeID) bool {
		cn := &t.nodes[id]
		if cn.kind == NodeText {
			if cn.text == "" {
				return true
			}
			if !isBlankText(cn.text) {
				return false
			}
			c := t.nodes[p.styleOwner(id)].style.Collapse
			return c != WhiteSpaceCollapsePreserve && c != WhiteSpaceCollapseBreakSpaces
		}
		return cn.style == nil
	}
	// From the front: nodes and boxes that agree.
	front := 0
	start := an.first
	for start != NoNode {
		cn := &t.nodes[start]
		if cn.kind == NodeText || cn.style == nil {
			if !skippable(start) {
				break
			}
		} else {
			if front >= n || !p.keptBox(a.Children[front], start) {
				break
			}
			front++
		}
		start = cn.next
	}
	if front == 0 {
		return nil
	}
	// From the back, never into the boxes the front kept.
	back := 0
	stop := NoNode
	for id := an.last; id != NoNode; id = t.nodes[id].prev {
		cn := &t.nodes[id]
		if cn.kind == NodeText || cn.style == nil {
			if !skippable(id) {
				break
			}
			continue
		}
		bi := n - 1 - back
		if bi < front || !p.keptBox(a.Children[bi], id) {
			break
		}
		back++
		stop = id
	}
	return &childWindow{start: start, stop: stop, front: front, back: back}
}
