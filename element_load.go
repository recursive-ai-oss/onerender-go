package onerender

import "strings"

// checkElementLoad queues the load or error event of an element that is not an
// image but loads something: a style sheet link, and an object or embed that
// shows a picture. Unlike an image, one outside the document loads nothing.
func (p *Page) checkElementLoad(id NodeID) {
	t := p.tree
	n := &t.nodes[id]
	key, state := "", imageWaiting
	if p.connected(id) {
		if n.tag == "link" {
			key = p.linkedSheet(id)
		} else {
			key = p.embeddedPicture(id)
		}
	}
	if key == "" {
		if n.cd().loadKey != "" {
			n.cdw().loadKey, n.cdw().loadDone = "", false
		}
		return
	}
	if n.cd().loadKey != key {
		n.cdw().loadKey, n.cdw().loadDone = key, false
	}
	if n.cd().loadDone {
		return
	}
	if n.tag == "link" {
		state = p.sheetLoad(id, key)
	} else {
		_, _, state = p.imageLoad(id, key)
	}
	if state == imageWaiting {
		return
	}
	n.cdw().loadDone = true
	// Data that is not a picture may be a document or media, which the library
	// does not show: that is not known to be a failure.
	if state == imageBroken && n.tag != "link" {
		return
	}
	p.imageQueue = append(p.imageQueue, imageTaskQueued{id, key, state == imageBroken, n.cd().loadGen})
}

// loadKeyOf names what a queued event was about; ok is false when the element
// no longer loads anything.
func (p *Page) loadKeyOf(id NodeID) (key string, ok bool) {
	switch p.tree.nodes[id].tag {
	case "link":
		key = p.linkedSheet(id)
	case "object", "embed":
		key = p.embeddedPicture(id)
	default:
		key, _, ok = p.imageSourceKey(id)
		return key, ok
	}
	return key, key != ""
}

// linkedSheet is the address of the style sheet a link element loads, or ""
// when it loads none (HTML Standard, the stylesheet link type). A sheet whose
// media does not match and an alternate one load too; a disabled one does not.
func (p *Page) linkedSheet(id NodeID) string {
	t := p.tree
	rel, _ := t.Attr(id, "rel")
	if !hasHTMLToken(rel, "stylesheet") {
		return ""
	}
	if _, off := t.Attr(id, "disabled"); off {
		return ""
	}
	if ty, _ := t.Attr(id, "type"); trimSpace(ty) != "" && asciiLower(trimSpace(ty)) != "text/css" {
		return ""
	}
	href, _ := t.Attr(id, "href")
	if trimSpace(href) == "" {
		return ""
	}
	u := p.resolveURL(href)
	// Without Options.Resources the sheets come by some other way, a resolver
	// given to the cascade, and the page cannot tell how they fared.
	if p.opts.Resources == nil && p.opts.Pending == nil && !hasPrefixFold(u, "data:") {
		return ""
	}
	return u
}

// sheetLoad says whether the sheet at u has arrived, asking for it if the
// cascade did not, and notes a link that waits.
func (p *Page) sheetLoad(id NodeID, u string) imageLoadState {
	_, ok := p.fetch(u)
	switch r := p.pending[u]; {
	case ok:
		return imageLoaded
	case r == nil:
		return imageBroken
	default:
		if r.nodes == nil {
			r.nodes = map[NodeID]bool{}
		}
		r.nodes[id] = true
		return imageWaiting
	}
}

// embeddedPicture is the address an object or embed element loads a picture
// from, or "": one that shows a nested document, and one in the fallback of an
// object that shows something, report nothing.
func (p *Page) embeddedPicture(id NodeID) string {
	t := p.tree
	attr := "src"
	if t.nodes[id].tag == "object" {
		attr = "data"
	}
	v, _ := t.Attr(id, attr)
	if trimSpace(v) == "" || p.hasFrameDoc(id) {
		return ""
	}
	for a := t.nodes[id].parent; a != NoNode; a = t.nodes[a].parent {
		if t.nodes[a].tag == "object" && p.embeddedImage(a) {
			return ""
		}
	}
	return p.resolveURL(v)
}

// hasHTMLToken reports whether the space-separated list s holds the lower-case
// token want, in any case.
func hasHTMLToken(s, want string) bool {
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r < 128 && isHTMLSpace(byte(r)) }) {
		if asciiLower(f) == want {
			return true
		}
	}
	return false
}
