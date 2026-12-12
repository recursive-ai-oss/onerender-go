package onerender

import "strings"

// Scroll control roles, as an accessibility tree names them.
const (
	// ScrollRoleButton is a ::scroll-button().
	ScrollRoleButton = "button"
	// ScrollRoleTabList is a ::scroll-marker-group, as browsers expose it.
	ScrollRoleTabList = "tablist"
	// ScrollRoleTab is a ::scroll-marker. The current marker is the selected
	// tab ([ScrollControl].Current).
	ScrollRoleTab = "tab"
	// ScrollRoleNavigation is the name this package gave the marker group
	// before browsers exposed it as a tab list.
	//
	// Deprecated: a marker group has role [ScrollRoleTabList]; this is that
	// role, so code that compares against it keeps working.
	ScrollRoleNavigation = ScrollRoleTabList
	// ScrollRoleLink is the name this package gave a marker before browsers
	// exposed it as a tab.
	//
	// Deprecated: a marker has role [ScrollRoleTab]; this is that role.
	ScrollRoleLink = ScrollRoleTab
)

// ScrollControl is one scroll button, scroll marker group or scroll marker of
// a scroll container, as an accessibility tree sees it (CSS Overflow 5
// section 3): buttons are buttons, the group is a tab list and its markers
// are tabs, the current one selected.
type ScrollControl struct {
	// Node is the pseudo-element's node. It takes focus and activation like
	// any element: pass it to [Page.PerformScrollControl].
	Node NodeID
	// Role is [ScrollRoleButton], [ScrollRoleTabList] or [ScrollRoleTab].
	Role string
	// Name is the text of the part's generated content.
	Name string
	// Disabled is set for a button whose container cannot scroll that way
	// (the :disabled state).
	Disabled bool
	// Current is set for the marker of the container's current scroll target
	// (the :target-current state); an accessibility tree exposes that tab as
	// selected.
	Current bool
	// Focused is set for the part that has keyboard focus.
	Focused bool
	// Bounds is the part's border box in viewport coordinates.
	Bounds Rect
}

// ScrollControls lists the parts a scroll container generates in the order
// browsers list them, which is the order of their boxes: the marker group and
// its markers (in document order) before the scroll buttons when
// scroll-marker-group is before, after them when it is after; the buttons run
// block-start, inline-start, inline-end, block-end. A part whose
// content is none generates no box and is not listed. The list is empty for
// an element with no such parts.
func (p *Page) ScrollControls(container NodeID) []ScrollControl {
	t := p.tree
	if !t.valid(container) || t.nodes[container].kind != NodeElement || t.nodes[container].pseudo != PseudoNone {
		return nil
	}
	p.Layout()
	var out []ScrollControl
	add := func(id NodeID, role string) *ScrollControl {
		c := ScrollControl{Node: id, Role: role, Focused: p.in().focus == id}
		if role != ScrollRoleTabList {
			// The group's own content is none; its boxes are the markers.
			c.Name = p.generatedName(id)
		}
		c.Bounds, _ = p.BoundingClientRect(id)
		out = append(out, c)
		return &out[len(out)-1]
	}
	buttons := func() {
		for dir, b := range t.nodes[container].cd().psb {
			if b == NoNode || !t.valid(b) {
				continue
			}
			add(b, ScrollRoleButton).Disabled = p.scrollButtonDisabled(container, dir)
		}
	}
	group := func() {
		g := t.nodes[container].cd().psg
		if g == NoNode || !t.valid(g) {
			return
		}
		add(g, ScrollRoleTabList)
		cur := p.activeMarker(g)
		for m := t.nodes[g].first; m != NoNode; m = t.nodes[m].next {
			if t.nodes[m].pseudo == PseudoScrollMarker {
				c := add(m, ScrollRoleTab)
				c.Current = m == cur
				if cont, i, ok := p.columnMarkerOf(m); ok {
					c.Current = p.scrollUI.colCur[cont] == i
				}
			}
		}
	}
	if t.nodes[container].cd().grpAfter {
		buttons()
		group()
	} else {
		group()
		buttons()
	}
	return out
}

// PerformScrollControl presses a scroll control: the click a pointer or
// [Page.Activate] makes. A button scrolls its container one page toward it and
// a marker brings its element to the start of the container. It reports
// whether the node is an enabled scroll button or a scroll marker.
func (p *Page) PerformScrollControl(id NodeID) bool {
	if !p.isScrollPseudo(id) || p.Disabled(id) {
		return false
	}
	p.Layout()
	if ps := p.tree.nodes[id].pseudo; ps.isScrollButton() {
		if o := p.tree.nodes[id].owner; p.scrollButtonDisabled(o, int(ps-PseudoScrollButtonBlockStart)) {
			return false
		}
	}
	p.Activate(id)
	return true
}

// generatedName joins the text of a generated box's fragments.
func (p *Page) generatedName(id NodeID) string {
	f := p.boxFragment(id)
	if f == nil {
		return ""
	}
	var sb strings.Builder
	stack := []*Fragment{f}
	for len(stack) > 0 && sb.Len() < 1<<16 {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if top.Text != "" {
			sb.WriteString(top.Text)
		}
		for i := len(top.Children) - 1; i >= 0; i-- {
			stack = append(stack, top.Children[i])
		}
	}
	return strings.TrimSpace(sb.String())
}

// IsTargetCurrent reports whether an element matches :target-current: it is
// the current scroll target of its container and has a scroll marker, or it
// is the link of a scroll target group for such a target. The states are up to
// date after every scroll call.
func (p *Page) IsTargetCurrent(id NodeID) bool {
	p.Layout()
	for _, c := range p.scrollUI.current {
		if c == id {
			return true
		}
	}
	return false
}
