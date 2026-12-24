package onerender

import (
	"fmt"

	"recursiveai.org/go/onehtml"
)

// checkDocumentSize refuses a document with more elements and text nodes than
// [Limits].MaxTreeNodes, shadow trees included. It runs before anything is
// styled or laid out: each node of a page costs kilobytes by the time it is
// shown, so a document over the limit must cost no more than its parse.
func (p *Page) checkDocumentSize(doc *onehtml.Document) error {
	max := p.limits.MaxTreeNodes
	if doc == nil || doc.Len() <= max {
		return nil // the whole document, comments and all, fits
	}
	shadows := doc.HasShadowRoots()
	var pending []onehtml.Node // shadow roots still to walk
	count := 0
	root := doc.DocumentElement()
	for root.Valid() {
		for n := root; n.Valid(); {
			if k := n.Kind(); k == onehtml.ElementNode || k == onehtml.TextNode {
				if count++; count > max {
					p.limitHit(fmt.Sprintf("tree nodes (%d)", max))
					return fmt.Errorf("%w: the document has more than %d elements and text nodes", ErrLimit, max)
				}
			}
			if shadows {
				if s := n.ShadowRoot(); s.Valid() {
					pending = append(pending, s)
				}
			}
			// The next node in document order, without a stack.
			next := n.FirstChild()
			for !next.Valid() && n != root {
				if next = n.NextSibling(); !next.Valid() {
					n = n.Parent()
				}
			}
			n = next
		}
		root = onehtml.Node{}
		if k := len(pending); k > 0 {
			root, pending = pending[k-1], pending[:k-1]
		}
	}
	return nil
}
