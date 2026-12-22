package onerender

import (
	"slices"

	"recursiveai.org/go/onehtml"
)

// PendingFunc is [Options.Pending]: it reports whether the answer for an
// address is still on its way. It must not call methods of the page.
type PendingFunc func(address string) bool

// pendingUse says what asked for an address that has no answer yet, which
// decides how much of the page is brought up to date when it arrives.
type pendingUse uint8

const (
	pendingSheet pendingUse = 1 << iota
	pendingFont
)

// pendingResource is one address the host answered "not yet" for.
type pendingResource struct {
	use pendingUse
	// nodes are the elements whose own picture is at the address; their boxes
	// depend on its size.
	nodes map[NodeID]bool
}

// askPending asks the host, after it refused an address, whether the answer
// is only late, and remembers that until [Page.ResourceArrived].
func (p *Page) askPending(u string) bool {
	if p.opts.Pending == nil {
		return false
	}
	if p.pending[u] != nil {
		return true
	}
	if p.hostGone() || !p.opts.Pending(u) {
		return false
	}
	if len(p.pending) >= p.limits.MaxPendingResources {
		p.limitHit("pending resources")
		return false
	}
	if p.pending == nil {
		p.pending = map[string]*pendingResource{}
	}
	p.pending[u] = &pendingResource{}
	return true
}

// awaiting returns the record of a reference that has no answer yet, or nil.
func (p *Page) awaiting(ref string) *pendingResource {
	if len(p.pending) == 0 || ref == "" {
		return nil
	}
	return p.pending[p.resolveURL(ref)]
}

// fetchSheet is the resolver the cascade reads linked and imported style
// sheets through.
func (p *Page) fetchSheet(u string) ([]byte, bool) {
	d, ok := p.fetch(u)
	if !ok {
		if r := p.awaiting(u); r != nil {
			r.use |= pendingSheet
		}
	}
	return d, ok
}

// ResourceArrived tells the page that an address [Options.Pending] reported as
// late now has an answer, good or bad. The page asks [Options].ImageSource and
// [Options].Resources about it again, and restyles, lays out and paints what
// depends on it, so that the result is the page it would have been had the
// answer been there from the start; a late style sheet starts no transition.
// If Pending still reports the address as late, the page goes on waiting.
//
// The address is the one the host was asked for; a relative one is resolved
// against the document's base address. The empty string means every address
// the page is waiting for. An address the page is not waiting for is ignored,
// so a host need not know whether the page still uses what it fetched. Nested
// documents that wait for the address are brought up to date too.
//
// The call asks the host's functions before it returns, and queues the load
// or error events of the elements that show the address for the next
// [Page.Frame]. It returns what changed.
func (p *Page) ResourceArrived(address string) Change {
	m := p.markFrame()
	p.resourceArrived(address, 0)
	return p.changeSince(m)
}

func (p *Page) resourceArrived(address string, depth int) bool {
	if depth > reloadFramesDepth || p.tree == nil {
		return false
	}
	changed := false
	// Nested documents first: what they show is part of this page's paint.
	for _, fd := range p.frameList() {
		if fd.page != nil && fd.page.resourceArrived(address, depth+1) {
			changed = true
		}
	}
	var addrs []string
	if address == "" {
		for u := range p.pending {
			addrs = append(addrs, u)
		}
		slices.Sort(addrs)
	} else if u := p.resolveURL(address); p.pending[u] != nil {
		addrs = []string{u}
	}
	if len(addrs) > 0 {
		changed = true
		// Elements settled before this answer report first.
		p.scanImageEvents()
		var use pendingUse
		var nodes []NodeID
		for _, u := range addrs {
			r := p.pending[u]
			delete(p.pending, u)
			use |= r.use
			for id := range r.nodes {
				nodes = append(nodes, id)
			}
			p.forgetImage(u)
		}
		// Document order, the order their events fire in.
		order := p.tree.documentOrder(nodes)
		slices.SortFunc(nodes, func(a, b NodeID) int { return slices.Compare(order[a], order[b]) })
		p.refreshAfterArrival(use, slices.Compact(nodes))
	}
	if changed {
		p.paintGen++
		p.tree.dirty = true
	}
	return changed
}

// forgetImage drops what the page's image table holds for an address that
// could not be read when it was asked for.
func (p *Page) forgetImage(u string) {
	for key, h := range p.imgs.byURL {
		im := &p.imgs.list[h-1]
		if !im.loaded && p.resolveURL(im.url) == u {
			delete(p.imgs.byURL, key)
		}
	}
}

func (p *Page) refreshAfterArrival(use pendingUse, nodes []NodeID) {
	t := p.tree
	// Outlines of shapes, marker images and generated pictures are decided
	// from pictures that may be among these.
	p.shapeRows = nil
	t.shapeGen++
	for _, id := range nodes {
		if !t.valid(id) || t.nodes[id].kind != NodeElement {
			continue
		}
		cd := t.nodes[id].cdw()
		cd.img, cd.imgSrc = nil, ""
		t.mark(id, dirtyAttrs)
		// An object, video or embed changes between a picture and its
		// fallback, so the boxes around it are made again.
		if parent := t.nodes[id].parent; parent != NoNode && t.nodes[id].tag != "img" {
			t.mark(parent, dirtyChildren)
		}
	}
	if use&(pendingSheet|pendingFont) != 0 && p.doc != nil && p.styles != nil {
		p.recascade()
	}
	p.scanImageEvents()
}

// recascade builds the cascade again, asking for style sheets anew, and
// restyles the elements it styles differently.
func (p *Page) recascade() {
	p.finals = nil
	opts := append(p.styleOpts[:len(p.styleOpts):len(p.styleOpts)], onehtml.WithStyleContext(p.styleContext()))
	p.styles = p.doc.Style(opts...)
	p.fonts = nil
	p.refreshFontFaces()
	all := make(map[int]bool, len(p.domNode))
	for idx := 1; idx < len(p.domNode); idx++ {
		all[idx] = true
	}
	p.lateStyle = true
	p.restyleChanged(false, all)
	p.lateStyle = false
}
