package onerender

import "math"

// Resize observation (Resize Observer 1). A [ResizeObserver] remembers, for
// each element and box it watches, the size it last reported; [ResizeObserver.Poll]
// reports the elements whose size differs now and records it. The page has no
// event loop, so the host decides when an observation happens, as a browser
// does after layout.

// ResizeBox names the box a [ResizeObserver] measures (ResizeObserverBoxOptions).
type ResizeBox uint8

// The boxes an observation can measure.
const (
	// ResizeContentBox is the content box, the default.
	ResizeContentBox ResizeBox = iota
	// ResizeBorderBox is the border box.
	ResizeBorderBox
	// ResizeDevicePixelContentBox is the content box in device pixels.
	ResizeDevicePixelContentBox
)

// ResizeEntry is the size of an observed element, as a ResizeObserverEntry
// gives it. Sizes ignore transforms. An element with no box (display:none, or
// an inline box that is not replaced) has every member zero.
type ResizeEntry struct {
	// Target is the observed element.
	Target NodeID
	// Box is the box the observation measures.
	Box ResizeBox
	// Width and Height are the size of Box, in CSS px (device pixels for
	// ResizeDevicePixelContentBox).
	Width, Height float64
	// ContentLeft and ContentTop are the padding on the start sides: the
	// origin of the content box within the padding box (the left and top of
	// the entry's contentRect).
	ContentLeft, ContentTop float64
}

// ResizeSize measures target's Box now, as the entry of a ResizeObserver
// would report it. ok is false when target is not an element of the document.
func (p *Page) ResizeSize(target NodeID, box ResizeBox) (e ResizeEntry, ok bool) {
	e = ResizeEntry{Target: target, Box: box}
	if p.tree == nil || !p.tree.valid(target) || p.tree.Kind(target) != NodeElement {
		return e, false
	}
	bw, bh, has := p.borderBoxSize(target, "")
	if !has {
		return e, true
	}
	if st := p.tree.Style(target); st != nil && st.Display == DisplayInline && p.tree.Tag(target) != "img" {
		return e, true
	}
	px := func(name string) float64 {
		v, _ := p.ResolvedValue(target, "", name)
		if l, good := ParseLength(v); good && l.Kind == LengthPx {
			return l.Px
		}
		return 0
	}
	st := p.tree.Style(target)
	var bl, br, bt, bb float64
	if st != nil {
		bl, br = borderUsed(st, EdgeLeft), borderUsed(st, EdgeRight)
		bt, bb = borderUsed(st, EdgeTop), borderUsed(st, EdgeBottom)
	}
	pl, pr, pt, pb := px("padding-left"), px("padding-right"), px("padding-top"), px("padding-bottom")
	// A scroll container's bars take room from the content box.
	var barX, barY float64
	if f := p.boxFragment(target); f != nil && f.scr != nil {
		barX = math.Max(0, bw-bl-br-f.scr.cw)
		barY = math.Max(0, bh-bt-bb-f.scr.ch)
	}
	cw := math.Max(0, bw-bl-br-pl-pr-barX)
	ch := math.Max(0, bh-bt-bb-pt-pb-barY)
	switch box {
	case ResizeBorderBox:
		e.Width, e.Height = bw, bh
	case ResizeDevicePixelContentBox:
		d := p.DevicePixelRatio()
		if d <= 0 {
			d = 1
		}
		e.Width, e.Height = math.Round(cw*d), math.Round(ch*d)
		e.ContentLeft, e.ContentTop = pl, pt
	default:
		e.Width, e.Height = cw, ch
		e.ContentLeft, e.ContentTop = pl, pt
	}
	return e, true
}

// ResizeObserver watches elements of one page for changes of size. The zero
// value is not usable; make one with [Page.NewResizeObserver].
type ResizeObserver struct {
	p   *Page
	obs []resizeWatch
}

type resizeWatch struct {
	target NodeID
	box    ResizeBox
	// w, h are the last reported size; a new observation starts at 0 by 0, so
	// an element that is not empty reports at once (Resize Observer 1
	// section 3.1: lastReportedSizes starts at 0, 0).
	w, h float64
}

// NewResizeObserver returns an observer with nothing watched.
func (p *Page) NewResizeObserver() *ResizeObserver { return &ResizeObserver{p: p} }

// Observe starts watching target's box. Watching the same element and box
// twice changes nothing; the same element with another box is a second
// observation. A node that is not an element is ignored.
func (o *ResizeObserver) Observe(target NodeID, box ResizeBox) {
	if o.p.tree == nil || !o.p.tree.valid(target) || o.p.tree.Kind(target) != NodeElement {
		return
	}
	for _, w := range o.obs {
		if w.target == target && w.box == box {
			return
		}
	}
	o.obs = append(o.obs, resizeWatch{target: target, box: box})
}

// Unobserve stops watching target's box; other boxes of the element stay
// watched.
func (o *ResizeObserver) Unobserve(target NodeID, box ResizeBox) {
	kept := o.obs[:0]
	for _, w := range o.obs {
		if w.target == target && w.box == box {
			continue
		}
		kept = append(kept, w)
	}
	o.obs = kept
}

// Disconnect stops watching everything.
func (o *ResizeObserver) Disconnect() { o.obs = o.obs[:0] }

// Poll lays the page out, then returns one entry for each watched element
// whose box size is not the size last reported, in the order they were
// observed, and records the new sizes. Only the width and height of the
// watched box count: a change of padding alone reports nothing for a content
// box of the same size. Elements removed from the document are dropped.
func (o *ResizeObserver) Poll() []ResizeEntry {
	o.p.Layout()
	var out []ResizeEntry
	kept := o.obs[:0]
	for _, w := range o.obs {
		if !o.p.tree.valid(w.target) || o.p.tree.nodes[w.target].removed {
			continue
		}
		e, _ := o.p.ResizeSize(w.target, w.box)
		if e.Width != w.w || e.Height != w.h {
			w.w, w.h = e.Width, e.Height
			out = append(out, e)
		}
		kept = append(kept, w)
	}
	o.obs = kept
	return out
}
