package onerender

import "slices"

// ResourceChanged tells the page that the host now answers an address with
// something else: a picture that was replaced, or one that was missing and is
// there now. The page drops what it holds for the address, a remembered miss
// included, asks [Options].ImageSource and [Options].Resources again, and
// lays out and paints what depends on it; a style sheet or font at the address
// is read again too. Nested documents are told as well.
//
// The address is resolved against the document's base address. An address the
// page never asked for changes nothing. For an address that was only late, see
// [Page.ResourceArrived]. Pictures given in [Options].Images and data:
// addresses cannot change. It returns what changed.
func (p *Page) ResourceChanged(address string) Change {
	m := p.markFrame()
	p.resourceChanged(address, 0)
	return p.changeSince(m)
}

func (p *Page) resourceChanged(address string, depth int) bool {
	if depth > reloadFramesDepth || p.tree == nil || address == "" {
		return false
	}
	changed := false
	for _, fd := range p.frameList() {
		if fd.page != nil && fd.page.resourceChanged(address, depth+1) {
			changed = true
		}
	}
	u := p.resolveURL(address)
	if _, ok := p.extSVG[u]; ok {
		delete(p.extSVG, u)
		p.paintGen++
		p.tree.dirty = true
		changed = true
	}
	_, hosted := p.hostImgs[u]
	delete(p.hostImgs, u)
	if p.pending[u] != nil {
		return p.resourceArrived(address, depth) || changed
	}
	// Events of elements that settled before report first.
	p.scanImageEvents()
	var keys []string
	for key, h := range p.imgs.byURL {
		if p.resolveURL(p.imgs.list[h-1].url) == u {
			keys = append(keys, key)
		}
	}
	// Sorted, so that the slots are used again in the same order every run.
	slices.Sort(keys)
	for _, key := range keys {
		h := p.imgs.byURL[key]
		delete(p.imgs.byURL, key)
		if p.imgs.list[h-1].anim == nil {
			p.images.drop(p.imgs.list[h-1].pixels)
			p.imgs.list[h-1] = pageImage{}
			p.imgs.free = append(p.imgs.free, h)
		}
	}
	var use pendingUse
	if r, ok := p.fetched[u]; ok {
		delete(p.fetched, u)
		p.fetchedBytes -= len(r.data)
		if len(keys) == 0 {
			// Not a picture: a style sheet or a font.
			use = pendingSheet
		}
	}
	var nodes []NodeID
	for i := range p.tree.nodes {
		id := NodeID(i)
		if !p.tree.valid(id) || p.tree.nodes[i].kind != NodeElement || p.tree.nodes[i].cd().img == nil {
			continue
		}
		if src, _, _, _, _ := p.imageKey(id); src != "" && p.resolveURL(src) == u {
			nodes = append(nodes, id)
		}
	}
	if len(keys) == 0 && use == 0 && len(nodes) == 0 && !hosted {
		return changed
	}
	p.refreshAfterArrival(use, nodes)
	p.paintGen++
	p.tree.dirty = true
	return true
}
