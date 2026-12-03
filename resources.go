package onerender

import (
	"bytes"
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

// storeImages encodes the decoded images of [Options.Images] so they answer
// for their addresses before the resolver is asked.
func (p *Page) storeImages() {
	for addr, img := range p.opts.Images {
		if img == nil || addr == "" {
			continue
		}
		var buf bytes.Buffer
		if err := oneimage.EncodePNG(&buf, img, nil); err != nil {
			continue
		}
		if p.store == nil {
			p.store = map[string][]byte{}
		}
		p.store[addr] = buf.Bytes()
	}
}
