package onerender

import "strings"

// ReloadFrames makes iframe, object and embed elements ask the host's
// [DocumentResolver] again. With an address it reloads the frames that show
// that address (after resolving it against [Options.BaseURL], without its
// fragment); with the empty string it reloads every frame. A host that
// fetches documents asynchronously calls it when a document arrives, so the
// frame shows it without the element changing. Nested documents are reloaded
// the same way. Frames whose document is unchanged keep their scroll and
// focus state.
func (p *Page) ReloadFrames(address string) {
	p.reloadFrames(address, 0)
}

// reloadFramesDepth bounds the walk into nested documents.
const reloadFramesDepth = 32

func (p *Page) reloadFrames(address string, depth int) {
	if depth > reloadFramesDepth || p.tree == nil {
		return
	}
	if address != "" {
		if i := strings.IndexByte(address, '#'); i >= 0 && !hasPrefixFold(address, "data:") {
			address = address[:i]
		}
		address = p.resolveURL(address)
		delete(p.docAnswers, address)
	} else {
		p.docAnswers = nil
	}
	for i := 1; i < len(p.tree.nodes); i++ {
		n := NodeID(i)
		if p.tree.nodes[n].removed || !isFrameTag(p.tree.nodes[n].tag) {
			continue
		}
		if address != "" && p.frameAttrAddress(n) != address {
			continue
		}
		p.tree.mark(n, dirtyAttrs)
	}
	for _, fd := range p.frameList() {
		if fd.page != nil {
			fd.page.reloadFrames(address, depth+1)
		}
	}
}

// frameAttrAddress is the absolute address a frame element names, whether or
// not the host has a document for it.
func (p *Page) frameAttrAddress(n NodeID) string {
	name := "src"
	if p.tree.nodes[n].tag == "object" {
		name = "data"
	}
	v, _ := p.tree.Attr(n, name)
	v = trimSpace(v)
	if i := strings.IndexByte(v, '#'); i >= 0 && !hasPrefixFold(v, "data:") {
		v = v[:i]
	}
	if v == "" {
		return ""
	}
	return p.resolveURL(v)
}
