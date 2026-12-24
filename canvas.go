package onerender

// SetCanvasImage gives a canvas element the picture it shows, as a script
// drawing on it would, and replaces the picture given before. The drawing
// itself belongs to the host: the page has no 2D context.
//
// The bitmap's size is the element's natural size (HTML Standard section
// 4.12.5) in place of its width and height attributes, so CSS sizes,
// object-fit, borders, clipping and transforms apply to it as to any replaced
// element. info is read as an answer of [Options].ImageSource is: a host that
// draws the display list itself gives the size and a Handle, one that has the
// pixels sets Pixels. Pixels is read when a backend asks for it, not copied
// here; call [Page.InvalidateCanvas] after changing it in place.
//
// A canvas with a bitmap shows it whether or not [Options].Scripting is set,
// in place of its fallback content. The same size again repaints only the
// element, with no layout.
//
// The bitmap belongs to the element: it stays while the element is out of the
// document and goes when the element does, or with the next load. It returns
// false, changing nothing, for a node that is not a canvas element, for an
// info with no usable size, and when the page already holds as many images as
// it can (4096, canvases and pictures together).
func (p *Page) SetCanvasImage(id NodeID, info ImageInfo) bool {
	if !p.isCanvas(id) {
		return false
	}
	return p.setBitmap(id, info)
}

// SetVideoFrame gives a video element the picture it shows, for a host that
// decodes the video itself and has no [MediaHost]: it is drawn in place of the
// poster, object-fit and object-position apply to it, and its size is the
// video's natural size. info is read as [Page.SetCanvasImage] reads it. To
// show the next frame call it again; a frame of the same size repaints only
// the element, with no layout. A host that changes the pixels in place calls
// it again too.
//
// It returns false, changing nothing, for a node that is not a video element,
// for an info with no usable size and when the page holds as many images as it
// can.
func (p *Page) SetVideoFrame(id NodeID, info ImageInfo) bool {
	if !p.isVideo(id) {
		return false
	}
	return p.setBitmap(id, info)
}

func (p *Page) isVideo(id NodeID) bool {
	t := p.tree
	return t != nil && t.valid(id) && t.nodes[id].kind == NodeElement && t.nodes[id].tag == "video"
}

// setBitmap stores the picture a host gives an element.
func (p *Page) setBitmap(id NodeID, info ImageInfo) bool {
	hi, ok := checkImageInfo(info)
	if !ok {
		return false
	}
	h := p.tree.nodes[id].cd().canvas
	if h == 0 {
		if h = p.newCanvasSlot(id); h == 0 {
			p.limitHit("images")
			return false
		}
	}
	p.changeCanvas(id, func() {
		p.tree.nodes[id].cdw().canvas = h
		p.images.drop(p.imgs.list[h-1].pixels)
		p.imgs.list[h-1] = pageImage{host: hi, nat: rasterNatural(hi.w, hi.h), w: hi.w, h: hi.h, loaded: true, version: p.canvasGen}
	})
	return true
}

// ClearCanvasImage takes a canvas element's bitmap away: it is again the
// blank canvas of its width and height attributes, or with
// [Options].Scripting off its fallback content. It returns false for a node
// that is not a canvas element or has no bitmap.
func (p *Page) ClearCanvasImage(id NodeID) bool {
	if !p.isCanvas(id) || p.tree.nodes[id].cd().canvas == 0 {
		return false
	}
	h := p.tree.nodes[id].cd().canvas
	p.changeCanvas(id, func() {
		p.tree.nodes[id].cdw().canvas = 0
		p.images.drop(p.imgs.list[h-1].pixels)
		p.imgs.list[h-1] = pageImage{}
	})
	return true
}

// InvalidateCanvas says that the pixels of a canvas element's bitmap, or what
// its Handle stands for, changed with the size unchanged: the element is
// painted again, with no layout, and its image item counts as damaged. A new
// size goes through [Page.SetCanvasImage]. It returns false for a node that
// is not a canvas element or has no bitmap.
func (p *Page) InvalidateCanvas(id NodeID) bool {
	if !p.isCanvas(id) || p.tree.nodes[id].cd().canvas == 0 {
		return false
	}
	p.canvasGen++
	im := &p.imgs.list[p.tree.nodes[id].cd().canvas-1]
	p.images.drop(im.pixels)
	im.version, im.pixels, im.failed = p.canvasGen, nil, false
	return true
}

func (p *Page) isCanvas(id NodeID) bool {
	t := p.tree
	return t != nil && t.valid(id) && t.nodes[id].kind == NodeElement && t.nodes[id].tag == "canvas"
}

// canvasShape is what layout depends on in a canvas element.
type canvasShape struct {
	replaced bool
	w, h     float64
}

func (p *Page) canvasShapeOf(id NodeID) canvasShape {
	info := p.replacedInfoOf(id)
	return canvasShape{p.isReplacedNode(id), info.w, info.h}
}

// changeCanvas applies a change of a canvas element's bitmap, and marks its
// boxes to be made again when the change can move anything.
func (p *Page) changeCanvas(id NodeID, change func()) {
	t := p.tree
	before := p.canvasShapeOf(id)
	p.canvasGen++
	change()
	if p.canvasShapeOf(id) == before {
		return
	}
	t.mark(id, dirtyAttrs)
	if parent := t.nodes[id].parent; parent != NoNode {
		t.mark(parent, dirtyChildren)
	}
}

// canvasSlot is the image table entry of one canvas element.
type canvasSlot struct {
	h    ImageHandle
	node NodeID
}

// newCanvasSlot returns an entry of the image table for the bitmap of a
// canvas element, or zero when the table is full. An entry whose element is
// gone is emptied and used again, so a host that makes and drops canvases does
// not fill the table.
func (p *Page) newCanvasSlot(id NodeID) ImageHandle {
	t := p.tree
	free := -1
	for i, s := range p.canvasSlots {
		if !t.valid(s.node) || t.nodes[s.node].cd().canvas != s.h {
			p.images.drop(p.imgs.list[s.h-1].pixels)
			p.imgs.list[s.h-1] = pageImage{}
			if free < 0 {
				free = i
			}
		}
	}
	if free >= 0 {
		p.canvasSlots[free].node = id
		return p.canvasSlots[free].h
	}
	if len(p.imgs.list) >= maxPageImages {
		return 0
	}
	p.imgs.list = append(p.imgs.list, pageImage{})
	h := ImageHandle(len(p.imgs.list))
	p.canvasSlots = append(p.canvasSlots, canvasSlot{h, id})
	return h
}
