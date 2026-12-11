package onerender

import (
	"strings"

	"recursiveai.org/go/onehtml"
)

// Pseudo-element styles are shared the way final element styles are: the
// style of a generated box follows from its originating element's style, the
// kind of box and the declarations that won for it, so the markers of a
// thousand list items are one read-only Style. Nothing writes to a node's
// Style after it is set.

// pseudoShareMax bounds the number of shared pseudo-element styles a page
// keeps.
const pseudoShareMax = 4096

// pseudoKey names one shared pseudo-element style: the originating style by
// identity, the box and the winning declarations.
type pseudoKey struct {
	ost   *Style
	which Pseudo
	name  string
	decls string
}

// pseudoShareKey builds the key of the style cs gives the pseudo-element name
// of n, and reports whether such a style may be shared: it must not depend on
// the element beyond its style (a link visited, an anchor), and the originating
// style must be one of its own that other elements share.
func (p *Page) pseudoShareKey(cs *onehtml.ComputedStyle, ost *Style, which Pseudo, name string, n onehtml.Node) (pseudoKey, bool) {
	if ost == nil || p.anchorDep || p.insideVisited(n.Index()) || p.dropDep || p.opts.DevicePixelRatio != 1 {
		return pseudoKey{}, false
	}
	if p.pseudoShareOf != p.styles {
		// a new cascade: what was shared came from the old one
		clear(p.pseudoShare)
		p.pseudoShareOf = p.styles
	}
	var b strings.Builder
	for _, d := range cs.DeclaredProperties() {
		v := cs.Get(d)
		if strings.Contains(v, "url(") || strings.Contains(v, "attr(") {
			return pseudoKey{}, false
		}
		b.WriteString(d)
		b.WriteByte(1)
		b.WriteString(v)
		b.WriteByte(0)
	}
	return pseudoKey{ost, which, name, b.String()}, true
}

// storePseudoShare keeps ps for the elements that share the key. Only styles
// made for an originating style that already has more than one element
// pay off, but the map is bounded either way.
func (p *Page) storePseudoShare(key pseudoKey, ps *Style) {
	if p.pseudoShare == nil {
		p.pseudoShare = map[pseudoKey]*Style{}
	}
	if len(p.pseudoShare) < pseudoShareMax {
		p.pseudoShare[key] = ps
	}
}
