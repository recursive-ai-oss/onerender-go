package onerender

import (
	"recursiveai.org/go/onehtml"
)

// Visited links (CSS Selectors 4 section 6.1 and 8.2). The host knows the
// browsing history; the page only learns which addresses were visited. A link
// whose resolved address is in that set matches :visited instead of :link, and
// its style is read from the visited pass of the cascade. To keep history from
// leaking, only colours may differ: the visited style supplies the colour
// properties and every other property, and every computed-style query, keeps
// the ordinary style.

// visitedState is the page's record of visited addresses and the elements
// they select in the current document.
type visitedState struct {
	urls   map[string]struct{}
	doc    *onehtml.Document // the document nodes and inside were computed for
	gen    uint64            // bumped when urls changes
	nodeG  uint64            // the gen nodes and inside belong to
	nodes  []onehtml.Node    // the visited links, in document order
	inside []bool            // by DOM index: the element is, or is below, a visited link
}

// SetVisitedURLs tells the page which addresses the user has visited. Links
// (a and area elements with an href) whose address, resolved against the
// document's base, equals one of urls match :visited and not :link; a nil or
// empty list makes every link unvisited, which is the default. Addresses
// compare as whole strings (fragment included) after resolution, so list
// absolute addresses; relative entries resolve against the document base too.
//
// Only the colour properties of a visited link and of the elements inside it
// follow the :visited rules, as CSS Selectors 4 section 8.2 requires; layout
// never changes and [Page.ComputedStyle] reports the unvisited style. Only
// the links whose state changed, and what is inside them, restyle. It does
// nothing for a page without a loaded document.
func (p *Page) SetVisitedURLs(urls []string) {
	var set map[string]struct{}
	if len(urls) > 0 {
		set = make(map[string]struct{}, len(urls))
		for _, u := range urls {
			set[p.resolveURL(u)] = struct{}{}
		}
	}
	if p.doc == nil || p.styles == nil {
		p.visited.urls = set
		p.visited.gen++
		return
	}
	old := p.visitedNodes()
	oldIdx := make(map[int]struct{}, len(old))
	for _, n := range old {
		oldIdx[n.Index()] = struct{}{}
	}
	p.visited.urls = set
	p.visited.gen++
	cur := p.visitedNodes()
	changed := map[int]bool{}
	for _, n := range cur {
		if _, ok := oldIdx[n.Index()]; ok {
			delete(oldIdx, n.Index())
		} else {
			changed[n.Index()] = true
		}
	}
	for idx := range oldIdx {
		changed[idx] = true
	}
	if len(changed) == 0 {
		return
	}
	ns := p.styles.WithContext(p.styleContext(), p.styleOpts...)
	if ns == nil {
		return
	}
	p.styles = ns
	// What is inside a link inherits its colours, so the whole subtree
	// restyles.
	extra := make(map[int]bool, len(changed))
	for idx := 1; idx < len(p.domNode); idx++ {
		if changed[idx] {
			extra[idx] = true
			continue
		}
		n := p.doc.NodeAt(idx)
		d := 0
		for a := n.Parent(); a.Valid() && d < 100000; a = a.Parent() {
			if changed[a.Index()] {
				extra[idx] = true
				break
			}
			d++
		}
	}
	p.restyleChanged(false, extra)
}

// visitedNodes returns the visited links of the current document.
func (p *Page) visitedNodes() []onehtml.Node {
	v := &p.visited
	if v.doc == p.doc && v.nodeG == v.gen && v.inside != nil {
		return v.nodes
	}
	v.doc, v.nodeG = p.doc, v.gen
	v.nodes = v.nodes[:0]
	v.inside = nil
	if p.doc == nil || len(v.urls) == 0 {
		return v.nodes
	}
	inside := make([]bool, p.doc.Len()+1)
	for idx := 1; idx <= p.doc.Len(); idx++ {
		n := p.doc.NodeAt(idx)
		if !n.Valid() || n.Kind() != onehtml.ElementNode {
			continue
		}
		if pn := n.Parent(); pn.Valid() && pn.Index() < len(inside) && inside[pn.Index()] {
			inside[idx] = true
		}
		if nm := n.Name(); nm != "a" && nm != "area" {
			continue
		}
		href, ok := n.Get("href")
		if !ok {
			continue
		}
		if _, seen := v.urls[p.resolveURL(trimSpace(href))]; seen {
			v.nodes = append(v.nodes, n)
			inside[idx] = true
		}
	}
	v.inside = inside
	return v.nodes
}

// insideVisited reports whether DOM node idx is a visited link or below one.
func (p *Page) insideVisited(idx int) bool {
	if len(p.visited.urls) == 0 {
		return false
	}
	p.visitedNodes()
	return idx >= 0 && idx < len(p.visited.inside) && p.visited.inside[idx]
}

// paintVisited gives st the colours of the visited pass: the properties
// onehtml.VisitedColorProperties names, and nothing else.
func (p *Page) paintVisited(n onehtml.Node, st *Style) {
	vcs := p.styles.VisitedStyle(n)
	if vcs == nil {
		return
	}
	v := ComputedFrom(vcs, p.opts.DevicePixelRatio)
	st.Color = v.Color
	st.TextFill, st.HasTextFill = v.TextFill, v.HasTextFill
	st.BackgroundColor = v.BackgroundColor
	st.BorderColor = v.BorderColor
	st.ColumnRuleColor = v.ColumnRuleColor
	st.Paint.Outline.Color = v.Paint.Outline.Color
	st.Paint.Deco.Color = v.Paint.Deco.Color
	st.Emph.Color, st.Emph.HasColor = v.Emph.Color, v.Emph.HasColor
}

// paintVisitedPseudo gives a generated box of a visited link, or of an element
// inside one, the visited colours it inherits: a ::before or ::after takes its
// text colour from its originating element, and the colours that follow
// currentcolor follow it (CSS Selectors 4 section 8.2). A colour the box's own
// rules set stays as the ordinary pass gave it, since the cascade offers no
// visited pass for pseudo-elements.
func (p *Page) paintVisitedPseudo(n onehtml.Node, cs *onehtml.ComputedStyle, st *Style) {
	vcs := p.styles.VisitedStyle(n)
	if vcs == nil {
		return
	}
	v := ComputedFrom(vcs, p.opts.DevicePixelRatio)
	old := st.Color
	if src, ok := cs.Source("color"); ok && src.Inherited {
		st.Color = v.Color
	}
	if src, ok := cs.Source("-webkit-text-fill-color"); ok && src.Inherited {
		st.TextFill, st.HasTextFill = v.TextFill, v.HasTextFill
	}
	if st.Color == old {
		return
	}
	// Colours that were currentcolor were resolved against the old text colour.
	for i := range st.BorderColor {
		if st.BorderColor[i] == old {
			st.BorderColor[i] = st.Color
		}
	}
	if st.BackgroundColor == old {
		st.BackgroundColor = st.Color
	}
	if st.Paint.Deco.Color == old {
		st.Paint.Deco.Color = st.Color
	}
	if st.Paint.Outline.Color == old {
		st.Paint.Outline.Color = st.Color
	}
	if st.ColumnRuleColor == old {
		st.ColumnRuleColor = st.Color
	}
}
