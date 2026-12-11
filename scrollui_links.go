package onerender

import (
	"slices"

	"recursiveai.org/go/onehtml"
)

// Scroll target groups (CSS Overflow 5 section 3.1.1): an element with
// scroll-target-group: auto makes the links below it into scroll markers. Each
// a or area whose href is #id of an element of the page stands for that
// element and matches :target-current when the element is the current scroll
// target of the container that scrolls it. The link makes no box of its own.

// noteTargetGroup remembers an element whose scroll-target-group is auto.
func (p *Page) noteTargetGroup(id NodeID, cs *onehtml.ComputedStyle) {
	if cs.Get("scroll-target-group") != "auto" || slices.Contains(p.targetGroups, id) {
		return
	}
	p.targetGroups = append(p.targetGroups, id)
}

// computeActiveLinks returns the links that match :target-current, one per
// scroll container, in group and then document order.
func (p *Page) computeActiveLinks() []NodeID {
	t := p.tree
	// Forget groups that left the tree or lost the property.
	live := p.targetGroups[:0]
	for _, g := range p.targetGroups {
		if !t.valid(g) || t.nodes[g].kind != NodeElement {
			continue
		}
		if n := p.DOMNode(g); !n.Valid() || n.Index() >= len(p.csOf) || p.csOf[n.Index()] == nil || p.csOf[n.Index()].Get("scroll-target-group") != "auto" {
			continue
		}
		live = append(live, g)
	}
	p.targetGroups = live
	if len(live) == 0 {
		return nil
	}
	byID := map[string]NodeID{}
	for i := 1; i < len(t.nodes); i++ {
		n := NodeID(i)
		if t.nodes[n].removed || t.nodes[n].kind != NodeElement || t.nodes[n].synth {
			continue
		}
		if v, ok := t.Attr(n, "id"); ok && v != "" {
			if _, dup := byID[v]; !dup && isAncestorOrSelf(t, t.root, n) {
				byID[v] = n
			}
		}
	}
	type link struct{ a, target NodeID }
	var order []NodeID // containers in first-seen order
	by := map[NodeID][]link{}
	seen := map[NodeID]bool{}
	maxDepth := p.limits.MaxBoxDepth
	for _, g := range live {
		stack := []NodeID{t.nodes[g].first}
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			c := *top
			if c == NoNode {
				stack = stack[:len(stack)-1]
				continue
			}
			*top = t.nodes[c].next
			cn := &t.nodes[c]
			if cn.kind != NodeElement || cn.pseudo != PseudoNone {
				continue
			}
			if cn.tag == "a" || cn.tag == "area" {
				if href, ok := t.Attr(c, "href"); ok && len(href) > 1 && href[0] == '#' && !seen[c] {
					if e, ok := byID[href[1:]]; ok {
						seen[c] = true
						if cont := p.scrollerOf(e); cont != NoNode {
							if _, have := by[cont]; !have {
								order = append(order, cont)
							}
							by[cont] = append(by[cont], link{c, e})
						}
					}
				}
			}
			if len(stack) < maxDepth {
				stack = append(stack, cn.first)
			}
		}
	}
	var out []NodeID
	for _, cont := range order {
		ls := by[cont]
		targets := make([]NodeID, len(ls))
		for i, l := range ls {
			targets[i] = l.target
		}
		i := p.currentTargetIndex(cont, targets)
		if i < 0 {
			i = 0
		}
		out = append(out, ls[i].a)
	}
	return out
}

// scrollerOf returns the nearest scroll container above an element, or NoNode.
func (p *Page) scrollerOf(id NodeID) NodeID {
	t := p.tree
	for a, d := t.nodes[id].parent, 0; a != NoNode && t.valid(a) && d < 1<<16; a, d = t.nodes[a].parent, d+1 {
		if f := p.boxFragment(a); f != nil && f.scr != nil {
			return a
		}
	}
	return NoNode
}
