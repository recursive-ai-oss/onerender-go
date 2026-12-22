package onerender

import "math"

// ImageState is what a script reads from an img element (HTML Standard,
// section 4.8.3).
type ImageState struct {
	// Complete says nothing more is expected: the element has no source, or
	// its picture is there, or cannot be had.
	Complete bool
	// NaturalWidth and NaturalHeight are the picture's size in CSS px after
	// its density; zero while it is pending and when it cannot be read.
	NaturalWidth, NaturalHeight int
	// CurrentSrc is the address chosen from src, srcset and picture, absolute
	// when a base address is known; empty without one.
	CurrentSrc string
}

// ImageState returns the state of an img element. ok is false for any other
// node. It asks the host for the picture if the page has not yet.
func (p *Page) ImageState(id NodeID) (ImageState, bool) {
	t := p.tree
	if !t.valid(id) || t.nodes[id].kind != NodeElement || t.nodes[id].tag != "img" {
		return ImageState{}, false
	}
	key, addr, ok := p.imageSourceKey(id)
	if !ok {
		return ImageState{Complete: true}, true
	}
	s := ImageState{CurrentSrc: addr}
	w, h, state := p.imageLoad(id, key)
	s.Complete = state != imageWaiting
	if state == imageLoaded {
		s.NaturalWidth, s.NaturalHeight = int(math.Round(w)), int(math.Round(h))
	}
	return s, true
}

// imageSourceKey names what an image element shows: a key that changes when
// its source does, and the source's address. ok is false for an element with
// no source at all.
func (p *Page) imageSourceKey(id NodeID) (key, addr string, ok bool) {
	t := p.tree
	src, has := t.Attr(id, "src")
	if t.nodes[id].tag == "img" {
		u, _ := p.imgAttrSource(id)
		if u != "" {
			addr = p.resolveURL(u)
			return addr, addr, true
		}
		if !has {
			if _, set := t.Attr(id, "srcset"); !set {
				return "", "", false
			}
		}
		return "\x00none", "", true
	}
	if !has {
		return "", "", false
	}
	if src == "" {
		return "\x00none", "", true
	}
	addr = p.resolveURL(src)
	return addr, addr, true
}

type imageLoadState uint8

const (
	imageWaiting imageLoadState = iota
	imageLoaded
	imageBroken
)

// imageLoad says how far the picture of an image element's source has come,
// and its natural size.
func (p *Page) imageLoad(id NodeID, key string) (w, h float64, state imageLoadState) {
	if key == "\x00none" {
		return 0, 0, imageBroken
	}
	src, density := p.imgAttrSource(id)
	if _, _, replaced := p.elementContentImage(id); replaced {
		// The content property draws something else; the element's own source
		// still loads.
		_, nat, ok := p.imageNamed(src, false)
		switch {
		case ok:
			return nat.w / density, nat.h / density, imageLoaded
		case p.awaiting(src) != nil:
			return 0, 0, imageWaiting
		}
		return 0, 0, imageBroken
	}
	info := p.imageInfo(id)
	switch {
	case info.pending:
		return 0, 0, imageWaiting
	case info.broken:
		return 0, 0, imageBroken
	}
	return info.w, info.h, imageLoaded
}

// imageTaskQueued is a load or error event waiting for the next frame.
type imageTaskQueued struct {
	id   NodeID
	key  string
	fail bool
}

// scanImageEvents queues the load or error event of every image element
// whose source has an answer it has not reported.
func (p *Page) scanImageEvents() {
	t := p.tree
	if t.gen == p.imgScanGen {
		return
	}
	p.imgScanGen = t.gen
	if !t.valid(t.root) {
		return
	}
	// Document order, without recursion.
	for id := t.root; id != NoNode; id = t.following(id, t.root) {
		n := &t.nodes[id]
		if n.kind != NodeElement {
			continue
		}
		switch n.tag {
		case "img":
		case "input":
			if v, _ := t.Attr(id, "type"); asciiLower(v) != "image" {
				continue
			}
		default:
			continue
		}
		key, _, ok := p.imageSourceKey(id)
		if !ok {
			if n.cd().loadKey != "" {
				n.cdw().loadKey, n.cdw().loadDone = "", false
			}
			continue
		}
		if n.cd().loadKey != key {
			n.cdw().loadKey, n.cdw().loadDone = key, false
		}
		if n.cd().loadDone {
			continue
		}
		_, _, state := p.imageLoad(id, key)
		if state == imageWaiting {
			continue
		}
		n.cdw().loadDone = true
		p.imageQueue = append(p.imageQueue, imageTaskQueued{id, key, state == imageBroken})
	}
}

// runImageTasks fires the queued load and error events in order.
func (p *Page) runImageTasks() {
	p.scanImageEvents()
	for len(p.imageQueue) > 0 {
		q := p.imageQueue
		p.imageQueue = nil
		for _, task := range q {
			if !p.tree.valid(task.id) || p.tree.nodes[task.id].cd().loadKey != task.key {
				continue
			}
			// A source changed by an earlier listener reports for the new
			// address only.
			if key, _, ok := p.imageSourceKey(task.id); !ok || key != task.key {
				continue
			}
			typ := EventLoad
			if task.fail {
				typ = EventError
			}
			p.dispatchTrusted(task.id, typ, false, false, func(e *Event) { e.Composed = false })
		}
	}
}

// following returns the node after id in document order within root's
// subtree, or NoNode.
func (t *Tree) following(id, root NodeID) NodeID {
	if first := t.nodes[id].first; first != NoNode {
		return first
	}
	for ; id != NoNode && id != root; id = t.nodes[id].parent {
		if next := t.nodes[id].next; next != NoNode {
			return next
		}
	}
	return NoNode
}
