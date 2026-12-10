package onerender

import "recursiveai.org/go/onehtml"

// Document returns the document the page shows: the one given to
// [Page.LoadDocument] or [Page.Update], or, once the user has edited an
// editing host, the snapshot that holds the edits. Read the edited markup from
// it ([onehtml.Node.InnerHTML] of the host). A host that edits the document
// itself must start its editor from this snapshot, not from the one it loaded.
// It is nil for a page a [Builder] drives and for an empty page.
func (p *Page) Document() *onehtml.Document {
	if p.owned {
		return nil
	}
	return p.doc
}
