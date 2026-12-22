package onerender

import "context"

// windowLoad fires the window's load event once the document waits for nothing
// more (HTML Standard section 13.2.7, the end): its style sheets, web fonts
// and pictures, those of nested documents included, but, when
// [Options].Scripting is set, not a picture or frame marked loading=lazy: with
// scripting disabled nothing is lazy (HTML Standard section 2.5.7, "will lazy
// load element steps"). A host that refuses an address for good answers it, so
// only what [Options].Pending reports as late can hold the event back.
func (p *Page) windowLoad() {
	if p.loadFired || p.doc == nil || p.tree == nil || p.opts.NoWindowLoad {
		return
	}
	// A listener of this frame may have changed a source: its picture is asked
	// for now, and its events come before the window's.
	p.scanImageEvents()
	if len(p.imageQueue) > 0 || p.loadDelayed(0) {
		return
	}
	p.loadFired = true
	p.dispatchTrusted(NodeWindow, EventLoad, false, false, func(e *Event) { e.Composed, e.ofDocument = false, true })
}

// askUnpainted asks for what only painting would otherwise ask for, so that
// what is late is known of before the load event: the background and border
// images of boxes, and nested documents.
func (p *Page) askUnpainted() {
	if p.loadFired || p.doc == nil || p.tree == nil || p.opts.NoWindowLoad || p.opts.Pending == nil {
		return
	}
	// Only a changed tree can ask for anything new.
	if p.askedGen == p.tree.gen+1 {
		return
	}
	p.askedGen = p.tree.gen + 1
	for _, b := range p.boxOf {
		if b == nil || b.Node == NoNode || !p.tree.valid(b.Node) {
			continue
		}
		st := p.tree.nodes[b.Node].style
		if st == nil {
			continue
		}
		if isFrameTag(p.tree.nodes[b.Node].tag) {
			p.frameDocOf(p.boxFragment(b.Node), context.Background())
		}
		ask := func(im *BgImage) {
			if im.URL != "" && im.URL[0] != '#' {
				p.imageNamed(im.URL, st.ImageOrientationNone)
			}
		}
		for i := range st.Paint.Layers {
			ask(&st.Paint.Layers[i].Image)
			if f := st.Paint.Layers[i].Image.Fade; f != nil {
				for j := range f.Images {
					ask(&f.Images[j])
				}
			}
		}
		if bi := st.Paint.BorderImage; bi != nil {
			ask(&bi.Source)
		}
	}
}

// loadDelayed reports whether something this document or a nested one asked
// for still holds its load event back.
func (p *Page) loadDelayed(depth int) bool {
	if p.tree == nil || depth > reloadFramesDepth {
		return false
	}
	for u, r := range p.pending {
		if p.delaysLoad(u, r) {
			return true
		}
	}
	for _, fd := range p.frameList() {
		if fd.page.loadDelayed(depth + 1) {
			return true
		}
	}
	return false
}

func (p *Page) delaysLoad(u string, r *pendingResource) bool {
	if r.use != 0 || len(r.nodes) == 0 {
		return true
	}
	// An element that has since turned to another source, or that loads its
	// picture lazily, is not waited for. The order of the map does not show:
	// any one element is enough.
	t := p.tree
	for id := range r.nodes {
		if !t.valid(id) || t.nodes[id].kind != NodeElement {
			continue
		}
		if v, _ := t.Attr(id, "loading"); asciiLower(v) == "lazy" && p.opts.Scripting && (t.nodes[id].tag == "img" || t.nodes[id].tag == "iframe") {
			continue
		}
		if t.nodes[id].tag == "link" {
			if p.linkedSheet(id) == u {
				return true
			}
			continue
		}
		if src, _, _ := p.imgAttrSource(id); src != "" && p.resolveURL(src) == u {
			return true
		}
	}
	return false
}
