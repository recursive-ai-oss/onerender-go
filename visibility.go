package onerender

// VisibilityOptions are the options of Page.CheckVisibility (CSSOM View 1,
// Element.checkVisibility). The zero value asks only whether the element
// has a box that is not hidden by a skipped ancestor.
type VisibilityOptions struct {
	// CheckOpacity also counts an element whose own opacity or an ancestor's
	// is 0 as not visible. The spec's opacityProperty is the same option.
	CheckOpacity bool
	// CheckVisibilityCSS also counts an element whose computed visibility is
	// not visible as not visible. The spec's visibilityProperty is the same
	// option.
	CheckVisibilityCSS bool
	// ContentVisibilityAuto also counts an element inside the skipped
	// contents of a content-visibility: auto ancestor as not visible.
	ContentVisibilityAuto bool
}

// CheckVisibility answers Element.checkVisibility(options). An element that
// is not an element of the page, has no box (display: none, display:
// contents, a skipped content-visibility: hidden subtree) is not visible
// whatever the options say.
//
// A content-visibility: auto ancestor skips its contents while its border
// box lies outside the viewport grown by half the viewport's size on every
// side (the margin browsers use) and holds neither the focus nor part of it;
// only ContentVisibilityAuto looks at that, and an element's own
// content-visibility never skips the element itself.
func (p *Page) CheckVisibility(id NodeID, opt VisibilityOptions) bool {
	p.Layout()
	if !p.tree.valid(id) || p.tree.Kind(id) != NodeElement {
		return false
	}
	if _, ok := p.BoundingClientRect(id); !ok {
		return false
	}
	if st := p.tree.Style(id); st != nil && opt.CheckVisibilityCSS && st.Visible != VisibilityVisible {
		return false
	}
	focus := p.Focused()
	vw, vh := p.Viewport()
	depth := 0
	for a := id; a != NoNode && depth < 1<<16; a = p.tree.Parent(a) {
		depth++
		st := p.tree.Style(a)
		if st == nil {
			continue
		}
		if opt.CheckOpacity && st.Opacity == 0 {
			return false
		}
		if a == id || !opt.ContentVisibilityAuto || !st.ContentAuto {
			continue
		}
		r, ok := p.BoundingClientRect(a)
		if !ok {
			continue
		}
		if r.X+r.W < -vw/2 || r.X > vw*1.5 || r.Y+r.H < -vh/2 || r.Y > vh*1.5 {
			if !p.containsNode(a, focus) {
				return false
			}
		}
	}
	return true
}

// containsNode reports whether b is a or a descendant of a.
func (p *Page) containsNode(a, b NodeID) bool {
	for n, i := b, 0; n != NoNode && i < 1<<16; n, i = p.tree.Parent(n), i+1 {
		if n == a {
			return true
		}
	}
	return false
}
