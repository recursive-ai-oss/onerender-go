package onerender

import (
	"recursiveai.org/go/onehtml"
)

// @starting-style (CSS Transitions 2 section 3.3).
//
// The starting style of an element is its after-change style with the rules
// inside @starting-style applied as well. The cascade computes it; it is
// asked only for elements that have no before-change style (new elements, and
// elements that were not rendered).

// startingStyleOf is the computed starting style of the element n of the
// page's document, or nil when the page has none.
func (p *Page) startingStyleOf(n onehtml.Node) *onehtml.ComputedStyle {
	if p.styles == nil {
		return nil
	}
	return p.styles.StartingStyle(n)
}
