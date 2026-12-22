package onerender

import (
	"math"
	"slices"

	"recursiveai.org/go/onehtml"
)

// ImageState is what a script reads from an img element (HTML Standard,
// section 4.8.3).
//
// An img element, and an input of type image, also reports each source it
// shows with one [EventLoad] or [EventError] at the element, neither bubbling
// nor cancelable (a load event does not reach the window at all; an error
// event passes it in the capture phase): error for a picture that cannot be had or read and for an
// empty source; nothing for an element with no source. The events fire from
// [Page.Frame], never inside the call that loads or changes the document;
// those of one frame in document order, data: addresses and empty sources
// first. Changing the source before its answer reports only the new one, and
// an edit that does not set the source reports nothing.
//
// Setting src to the address it already has loads the picture again, as does
// setting srcset or sizes of an img, or srcset, sizes, media or type of a
// picture's source element, so the event fires once more (the picture itself
// is not asked for again). [Tree.SetAttr] does this. A change set cannot say
// that an attribute was set to the value it had, so a host that edits a
// document and calls [Page.Update] also calls
// p.Tree().SetAttr(p.NodeOf(node), name, value) for such a write.
// [Page.LoadDocument] is a new document. The image element of
// inline SVG and the video element report nothing.
//
// An object or embed element that shows a picture reports [EventLoad] the same
// way once it has it, and nothing otherwise. A link element with a style sheet
// reports [EventLoad] or [EventError] when its own address has been answered,
// without waiting for sheets that sheet imports; it reports nothing when
// disabled, or when the page has neither [Options.Resources] nor
// [Options.Pending] to ask.
//
// loading=lazy does not delay a picture, except that of an img whose sizes
// attribute is auto: it is chosen by the width of the img's box, so it is
// asked for after a layout has measured one, and an img with no box waits.
type ImageState struct {
	// Complete says nothing more is expected: the element has no source, or
	// its picture is there, or cannot be had.
	Complete bool
	// NaturalWidth and NaturalHeight are the picture's size in CSS px after
	// its density; zero while it is pending and when it cannot be read.
	NaturalWidth, NaturalHeight int
	// CurrentSrc is the address chosen from src, srcset and picture, absolute
	// when a base address is known; empty without one and, as in browsers,
	// until the picture has answered.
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
	if !s.Complete {
		// Browsers name no current source until the picture has answered.
		s.CurrentSrc = ""
	}
	if state == imageLoaded {
		// Whole pixels, cut off as browsers do.
		s.NaturalWidth, s.NaturalHeight = int(math.Floor(w+1e-6)), int(math.Floor(h+1e-6))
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
		u, _, wait := p.imgAttrSource(id)
		if wait {
			return "\x00wait", "", true
		}
		if trimSpace(u) != "" {
			addr = p.resolveURL(u)
			return addr, addr, true
		}
		if !has {
			// An empty srcset alone names no picture and reports nothing.
			if v, _ := t.Attr(id, "srcset"); trimSpace(v) == "" && p.pictureSrcset(id) == "" {
				return "", "", false
			}
		}
		return "\x00none", "", true
	}
	if !has {
		return "", "", false
	}
	if trimSpace(src) == "" {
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
	if key == "\x00wait" {
		return 0, 0, imageWaiting
	}
	src, density, _ := p.imgAttrSource(id)
	if _, _, replaced := p.elementContentImage(id); replaced {
		// The content property draws something else; the element's own source
		// still loads.
		_, nat, ok := p.imageNamed(src, false)
		switch {
		case ok:
			return densityPx(nat.w, density), densityPx(nat.h, density), imageLoaded
		case p.awaiting(src) != nil:
			r := p.awaiting(src)
			if r.nodes == nil {
				r.nodes = map[NodeID]bool{}
			}
			r.nodes[id] = true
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
	gen  uint32 // the element's loadGen when queued; a later load outdates it
}

// reloadImage notes that an attribute naming a picture was set to the value it
// had: the elements that show it load it again and report it again (HTML
// Standard section 4.8.4.3, relevant mutations).
func (t *Tree) reloadImage(id NodeID, name string) {
	n := &t.nodes[id]
	switch {
	case n.tag == "img" && (name == "src" || name == "srcset" || name == "sizes"),
		n.tag == "input" && name == "src":
		t.reportAgain(id)
	case n.tag == "source" && (name == "srcset" || name == "sizes" || name == "media" || name == "type"):
		if par := n.parent; par != NoNode && t.nodes[par].tag == "picture" {
			for c := n.next; c != NoNode; c = t.nodes[c].next {
				if t.nodes[c].tag == "img" {
					t.reportAgain(c)
				}
			}
		}
	}
}

func (t *Tree) reportAgain(id NodeID) {
	if c := t.nodes[id].cold; c != nil && c.loadDone {
		c.loadDone = false
		c.loadGen++
		t.touchImage(id)
	}
}

// touchImage notes that the picture an element shows may have changed, for
// the next look at load and error events.
func (t *Tree) touchImage(id NodeID) {
	// Handles of freed nodes are used again, so without a look at the events
	// (no [Page.Frame]) the list could repeat them without end.
	if len(t.imgTouched) >= 2*len(t.nodes)+16 {
		slices.Sort(t.imgTouched)
		t.imgTouched = slices.Compact(t.imgTouched)
	}
	if c := t.nodes[id].cdw(); !c.imgListed {
		c.imgListed = true
		t.imgTouched = append(t.imgTouched, id)
	}
}

// scanImageEvents queues the load or error event of the image elements that
// changed since the last call and have an answer they have not reported. Its
// cost is that of what changed, not of the document.
func (p *Page) scanImageEvents() {
	t := p.tree
	if t == nil || len(t.imgTouched) == 0 {
		return
	}
	first := len(p.imageQueue)
	// The list grows while a picture is walked.
	for i := 0; i < len(t.imgTouched); i++ {
		id := t.imgTouched[i]
		if !t.valid(id) || t.nodes[id].kind != NodeElement {
			continue
		}
		n := &t.nodes[id]
		if n.cold != nil {
			n.cold.imgListed = false
		}
		switch n.tag {
		case "source":
			if par := n.parent; par != NoNode && t.nodes[par].tag == "picture" {
				t.touchImage(par)
			}
		case "picture":
			for c := n.first; c != NoNode; c = t.nodes[c].next {
				if t.nodes[c].tag == "img" {
					t.touchImage(c)
				}
			}
		case "img", "input":
			p.checkImageEvent(id)
		case "link", "object", "embed":
			p.checkElementLoad(id)
		}
	}
	t.imgTouched = t.imgTouched[:0]
	if batch := p.imageQueue[first:]; len(batch) > 1 {
		ids := make([]NodeID, len(batch))
		for i, q := range batch {
			ids[i] = q.id
		}
		order := t.documentOrder(ids)
		// What needs no fetching answers before what does, each in document
		// order (observed in browsers).
		slices.SortStableFunc(batch, func(a, b imageTaskQueued) int {
			if al, bl := localSource(a.key), localSource(b.key); al != bl {
				if al {
					return -1
				}
				return 1
			}
			return slices.Compare(order[a.id], order[b.id])
		})
	}
}

func localSource(key string) bool {
	return key == "\x00none" || len(key) > 5 && key[:5] == "data:"
}

func (p *Page) checkImageEvent(id NodeID) {
	t := p.tree
	n := &t.nodes[id]
	// The pictures of generated content and of alternative text are the
	// page's own, not elements of the document.
	if par := n.parent; n.pseudo != PseudoNone || par != NoNode && (t.nodes[par].pseudo != PseudoNone || t.nodes[par].tag == "img") {
		return
	}
	p.imgChecks++
	if n.tag == "input" {
		if v, _ := t.Attr(id, "type"); asciiLower(v) != "image" {
			if n.cd().loadKey != "" {
				n.cdw().loadKey, n.cdw().loadDone = "", false
			}
			return
		}
	}
	key, _, ok := p.imageSourceKey(id)
	if !ok {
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
	_, _, state := p.imageLoad(id, key)
	if state == imageWaiting {
		return
	}
	n.cdw().loadDone = true
	p.imageQueue = append(p.imageQueue, imageTaskQueued{id, key, state == imageBroken, n.cd().loadGen})
}

// imageEventsCarried is what a document loaded afresh by [Page.Update] keeps
// of the events already reported, by DOM node index.
type imageEventCarried struct {
	index int
	key   string
}

func (p *Page) reportedImages() []imageEventCarried {
	if p.tree == nil {
		return nil
	}
	p.scanImageEvents()
	t := p.tree
	var out []imageEventCarried
	for i := range t.nodes {
		if c := t.nodes[i].cold; c != nil && c.loadDone && t.nodes[i].domIndex > 0 {
			out = append(out, imageEventCarried{int(t.nodes[i].domIndex), c.loadKey})
		}
	}
	return out
}

// carryImageEvents keeps an element of the new tree from reporting a source
// it already reported, and moves the events still queued to the new handles.
func (p *Page) carryImageEvents(reported []imageEventCarried, queued []imageTaskQueued, queuedIndex []int) {
	node := func(index int) NodeID {
		if index > 0 && index < len(p.domNode) {
			return p.domNode[index]
		}
		return NoNode
	}
	for _, r := range reported {
		if id := node(r.index); id != NoNode {
			c := p.tree.nodes[id].cdw()
			c.loadKey, c.loadDone = r.key, true
		}
	}
	p.imageQueue = p.imageQueue[:0]
	for i, q := range queued {
		if q.id, q.gen = node(queuedIndex[i]), 0; q.id != NoNode {
			p.imageQueue = append(p.imageQueue, q)
		}
	}
}

// reloadKeepingImages loads a later snapshot of the document afresh without
// reporting its pictures again.
func (p *Page) reloadKeepingImages(doc *onehtml.Document) error {
	reported := p.reportedImages()
	queued := slices.Clone(p.imageQueue)
	index := make([]int, len(queued))
	for i, q := range queued {
		// The new tree counts loads afresh; an outdated task stays behind.
		if p.tree.valid(q.id) && p.tree.nodes[q.id].cd().loadGen == q.gen {
			index[i] = int(p.tree.nodes[q.id].domIndex)
		}
	}
	fired := p.loadFired
	if err := p.loadDocument(doc, p.userOpts()...); err != nil {
		return err
	}
	p.loadFired = fired
	p.carryImageEvents(reported, queued, index)
	return nil
}

// runImageTasks fires the queued load and error events in order.
func (p *Page) runImageTasks() {
	p.scanImageEvents()
	for len(p.imageQueue) > 0 {
		q := p.imageQueue
		p.imageQueue = nil
		for _, task := range q {
			if !p.tree.valid(task.id) {
				continue
			}
			if c := p.tree.nodes[task.id].cd(); c.loadKey != task.key || c.loadGen != task.gen {
				continue
			}
			// A source changed by an earlier listener reports for the new
			// address only.
			if key, ok := p.loadKeyOf(task.id); !ok || key != task.key {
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

// documentOrder returns for each node its place in the document as the child
// indexes down to it, so that slices.Compare orders them; detached nodes sort
// by their own trees' roots. Each parent's children are counted once.
func (t *Tree) documentOrder(ids []NodeID) map[NodeID][]int {
	index := map[NodeID]int{}
	out := make(map[NodeID][]int, len(ids))
	for _, id := range ids {
		if !t.valid(id) {
			continue
		}
		var path []int
		a := id
		for par := t.nodes[a].parent; par != NoNode; a, par = par, t.nodes[par].parent {
			if _, ok := index[a]; !ok {
				i := 0
				for c := t.nodes[par].first; c != NoNode; c = t.nodes[c].next {
					index[c] = i
					i++
				}
			}
			path = append(path, index[a])
		}
		path = append(path, int(a))
		slices.Reverse(path)
		out[id] = path
	}
	return out
}
