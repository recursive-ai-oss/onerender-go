package accessibility

import (
	"recursiveai.org/go/onehtml"
	onehtmla11y "recursiveai.org/go/onehtml/accessibility"
)

// liveFacts fills the live region facts of every element: the region it
// belongs to (WAI-ARIA 1.2 section 6.6.3) and whether its content is busy.
// The document is scanned first for anything that can make a region, so a page
// without one pays no more than that scan.
func (b *builder) liveFacts() {
	doc := b.p.Document()
	if doc == nil || !mayHaveLive(doc) {
		return
	}
	tree := b.ax
	if tree == nil {
		var err error
		tree, err = onehtmla11y.Tree(doc)
		if err != nil || tree == nil {
			return
		}
	}
	for i := range b.nodes {
		n := &b.nodes[i]
		if n.Kind != KindElement {
			continue
		}
		dn := b.p.DOMNode(n.ID)
		if !dn.Valid() {
			continue
		}
		ax, ok := tree.NodeFor(dn)
		if !ok {
			continue
		}
		n.Busy = ax.ContainerBusy()
		if lr, ok := ax.LiveRegion(); ok {
			n.Live = lr.Live
			n.LiveAtomic = lr.Atomic
			n.LiveRelevant = lr.Relevant
			n.LiveRoot = lr.Root.DOM().Index() == dn.Index()
		}
	}
}

// mayHaveLive reports whether some element states aria-live or aria-busy, has
// a role that is live by default (alert, log, status), or is an output
// element, whose implicit role is status.
func mayHaveLive(doc *onehtml.Document) bool {
	for idx := 1; idx <= doc.Len(); idx++ {
		n := doc.NodeAt(idx)
		if !n.Valid() || n.Kind() != onehtml.ElementNode {
			continue
		}
		if n.Name() == "output" {
			return true
		}
		if _, ok := n.Get("aria-live"); ok {
			return true
		}
		if _, ok := n.Get("aria-busy"); ok {
			return true
		}
		if r, ok := n.Get("role"); ok && roleMayBeLive(r) {
			return true
		}
	}
	return false
}

func roleMayBeLive(r string) bool {
	for _, w := range fieldsASCII(r) {
		switch w {
		case "alert", "log", "status":
			return true
		}
	}
	return false
}

// fieldsASCII splits s at ASCII white space and lower-cases ASCII letters.
func fieldsASCII(s string) []string {
	var out []string
	start := -1
	for i := 0; i <= len(s); i++ {
		sp := i == len(s) || s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == '\f'
		if sp {
			if start >= 0 {
				w := []byte(s[start:i])
				for j, c := range w {
					if c >= 'A' && c <= 'Z' {
						w[j] = c + 'a' - 'A'
					}
				}
				out = append(out, string(w))
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	return out
}
