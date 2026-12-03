package onerender

import (
	"bytes"
	"image"
	"net/url"
	"strings"

	"recursiveai.org/go/oneimage"
)

// documentBase returns the address relative references resolve against: the
// document's base element when it has an href (itself resolved against
// [Options.BaseURL]), otherwise [Options.BaseURL]. HTML Standard section 2.5.3.
func (p *Page) documentBase() string {
	if p.baseDoc == p.doc && p.baseSet {
		return p.baseURL
	}
	p.baseDoc, p.baseSet = p.doc, true
	base := p.opts.BaseURL
	if p.doc != nil {
		if n, err := p.doc.SelectFirst("base[href]"); err == nil && n.Valid() {
			if h, ok := n.Get("href"); ok {
				base = resolveRef(base, strings.TrimSpace(h))
			}
		}
	}
	p.baseURL = base
	return base
}

// resolveRef resolves ref against base (RFC 3986 section 5); with no base, or
// an unparsable reference, ref is returned as written.
func resolveRef(base, ref string) string {
	if base == "" || ref == "" {
		return ref
	}
	r, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	b, err := url.Parse(base)
	if err != nil {
		return ref
	}
	return b.ResolveReference(r).String()
}

// resolveURL makes a reference found in the document absolute when a base is
// known; data: references and pages without a base stay as written.
func (p *Page) resolveURL(u string) string {
	if len(u) >= 5 && strings.EqualFold(u[:5], "data:") {
		return u
	}
	return resolveRef(p.documentBase(), u)
}

// AddImage puts decoded pixels in the page's image store under an address.
// A stored image answers for its address before the resource resolver is
// asked, so it replaces what the resolver would give, and its size is the
// image's natural size. Add images before layout; an address that was already
// looked up keeps what it found until the page is loaded again.
func (p *Page) AddImage(address string, img image.Image) {
	if img == nil || address == "" {
		return
	}
	var buf bytes.Buffer
	if err := oneimage.EncodePNG(&buf, img, nil); err != nil {
		return
	}
	if p.store == nil {
		p.store = map[string][]byte{}
	}
	p.store[address] = buf.Bytes()
	p.store[p.resolveURL(address)] = buf.Bytes()
	p.laidOut = false
}
