package onerender

import "strings"

// Scroll control roles, as an accessibility tree names them. Which roles a
// marker group and its markers take depends on the container's
// scroll-marker-group mode (CSS Overflow 5 section 4.1): links, the default,
// or tabs.
const (
	// ScrollRoleButton is a ::scroll-button().
	ScrollRoleButton = "button"
	// ScrollRoleNavigation is a ::scroll-marker-group in links mode.
	ScrollRoleNavigation = "navigation"
	// ScrollRoleLink is a ::scroll-marker in links mode. No marker is
	// selected: [ScrollControl].Current still says which is current.
	ScrollRoleLink = "link"
	// ScrollRoleTabList is a ::scroll-marker-group in tabs mode.
	ScrollRoleTabList = "tablist"
	// ScrollRoleTab is a ::scroll-marker in tabs mode. The current marker is
	// the selected tab ([ScrollControl].Current).
	ScrollRoleTab = "tab"
	// ScrollRoleTabPanel is the role of the element a tab marks
	// ([ScrollControl].ElementRole).
	ScrollRoleTabPanel = "tabpanel"
)

// ScrollControl is one scroll button, scroll marker group or scroll marker of
// a scroll container, as an accessibility tree sees it (CSS Overflow 5
// section 3): buttons are buttons; in links mode the group is a navigation
// and its markers are links; in tabs mode the group is a tab list, its
// markers are tabs (the current one selected) and the elements they mark are
// tab panels.
type ScrollControl struct {
	// Node is the pseudo-element's node. It takes focus and activation like
	// any element: pass it to [Page.PerformScrollControl].
	Node NodeID
	// Role is [ScrollRoleButton], [ScrollRoleNavigation], [ScrollRoleLink],
	// [ScrollRoleTabList] or [ScrollRoleTab].
	Role string
	// ElementRole is [ScrollRoleTabPanel] on a marker of an element in tabs
	// mode, the role the marked element takes, and empty otherwise.
	ElementRole string
	// ElementHidden is set with ElementRole for a panel that is not current:
	// browsers leave those out of the accessibility tree.
	ElementHidden bool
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
		if role != ScrollRoleTabList && role != ScrollRoleNavigation {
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
		tabs := t.nodes[container].cd().grpTabs
		groupRole, markerRole := ScrollRoleNavigation, ScrollRoleLink
		if tabs {
			groupRole, markerRole = ScrollRoleTabList, ScrollRoleTab
		}
		add(g, groupRole)
		cur := p.activeMarker(g)
		for m := t.nodes[g].first; m != NoNode; m = t.nodes[m].next {
			if t.nodes[m].pseudo == PseudoScrollMarker {
				c := add(m, markerRole)
				c.Current = m == cur
				if cont, i, ok := p.columnMarkerOf(m); ok {
					c.Current = p.scrollUI.colCur[cont] == i
				} else if tabs {
					c.ElementRole = ScrollRoleTabPanel
					c.ElementHidden = !c.Current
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
