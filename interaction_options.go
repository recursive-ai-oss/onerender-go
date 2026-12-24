package onerender

import (
	"maps"
	"math"
	"slices"
)

// InputOptions is the input model of a page: how the host's input becomes
// events and scrolling.
type InputOptions struct {
	// DoubleClickInterval is the longest time in ms between two presses that
	// make a double click (default 500).
	DoubleClickInterval float64
	// DoubleClickDistance is the farthest the second press may be from the
	// first, on each axis, in px (default 5).
	DoubleClickDistance float64
	// LineScrollPixels is the distance of one line for line wheels and the
	// arrow keys (default 40).
	LineScrollPixels float64
	// PageScrollFraction is the share of a scroller's height that a page
	// wheel, PageUp, PageDown and Space scroll (default 0.875).
	PageScrollFraction float64
	// WrapTabNavigation makes Tab at the last focusable element move focus to
	// the first, and Shift+Tab at the first to the last, instead of leaving
	// the page (default false).
	WrapTabNavigation bool
	// ShiftTabLeavesPage makes Shift+Tab at the first focusable element take
	// focus out of the page, as Tab past the last one does. It is for a host
	// window with no controls of its own around the page. By default (false)
	// focus goes to the last element instead, as in a browser, whose own
	// controls hand it straight back. WrapTabNavigation takes precedence.
	ShiftTabLeavesPage bool
	// IdleTrimInterval, when above zero, makes a page that stays unchanged for that
	// many ms of host time call [Page.TrimMemory] by itself from Advance or
	// SetTime. A page with a running animation or transition is not idle. The
	// first change afterwards is laid out again in full. Zero (the default)
	// turns it off; [Page.NextIdleTrimTime] says when the trim is due.
	IdleTrimInterval float64
	// DragStartDistance is how far in px the pointer must move, with the
	// primary button held, from a press on a draggable element before the
	// drag starts and dragstart fires (default 4).
	DragStartDistance float64
	// LongPressDelay is how long in ms of host time a finger is held still
	// before it is a long press (default 680), for hosts that follow an
	// accessibility setting. See [Page.NextLongPressTime].
	LongPressDelay float64
}

// DefaultInputOptions returns the options a page starts with.
func DefaultInputOptions() InputOptions {
	return InputOptions{DoubleClickInterval: 500, DoubleClickDistance: 5, LineScrollPixels: 40, PageScrollFraction: 0.875, DragStartDistance: 4, LongPressDelay: longPressDelay}
}

// SetInputOptions replaces the input model. A zero or negative number takes
// its default.
func (p *Page) SetInputOptions(o InputOptions) {
	d := DefaultInputOptions()
	if o.DoubleClickInterval <= 0 {
		o.DoubleClickInterval = d.DoubleClickInterval
	}
	if o.DoubleClickDistance <= 0 {
		o.DoubleClickDistance = d.DoubleClickDistance
	}
	if o.LineScrollPixels <= 0 {
		o.LineScrollPixels = d.LineScrollPixels
	}
	if o.PageScrollFraction <= 0 {
		o.PageScrollFraction = d.PageScrollFraction
	}
	if o.DragStartDistance <= 0 || o.DragStartDistance != o.DragStartDistance {
		o.DragStartDistance = d.DragStartDistance
	}
	if !(o.LongPressDelay > 0) {
		o.LongPressDelay = d.LongPressDelay
	}
	if o.IdleTrimInterval < 0 || o.IdleTrimInterval != o.IdleTrimInterval {
		o.IdleTrimInterval = 0
	}
	in := p.in()
	in.dblInterval, in.dblDist = o.DoubleClickInterval, o.DoubleClickDistance
	in.opts = o
	p.idle = idleState{} // the wait starts over under the new option
}

// DevicePixelRatio returns the page's device pixels per CSS px.
func (p *Page) DevicePixelRatio() float64 { return p.opts.DevicePixelRatio }

// Resize changes the viewport and the device pixel ratio together and
// restyles the document for the new media features (width, height,
// resolution). A size or ratio that is not positive or is NaN keeps its value;
// one outside the documented range is brought to the nearest value in it
// (see [CheckViewport]).
//
// The page keeps what it holds: listeners, focus, hover, form state
// (values, checkedness, selection, caret, an input method's composition),
// scroll positions, open media query watches ([Page.MatchMedia]; the ones
// whose answer flips are called) and an open drop-down. A ratio change lays every box out
// again at the new ratio, so the result equals a page made at the final size
// and ratio.
//
// The [EventResize] event is not dispatched here: the next [Page.Frame] fires
// it at [NodeWindow], once, if the width or height then differ from what
// listeners last saw, before the frame's scroll events. A size that changes
// and changes back between two frames fires nothing, as does a change of the
// ratio alone (observed in browsers), or a resize before the page is first
// laid out.
func (p *Page) Resize(w, h, dpr float64) {
	if w <= 0 || math.IsNaN(w) {
		w = p.opts.Width
	}
	if h <= 0 || math.IsNaN(h) {
		h = p.opts.Height
	}
	if dpr <= 0 || math.IsNaN(dpr) {
		dpr = p.opts.DevicePixelRatio
	}
	w, h, dpr = clampViewport(w, p.opts.Width), clampViewport(h, p.opts.Height), clampDPR(dpr)
	if w == p.opts.Width && h == p.opts.Height && dpr == p.opts.DevicePixelRatio {
		return
	}
	ratioChanged := dpr != p.opts.DevicePixelRatio
	p.opts.Width, p.opts.Height, p.opts.DevicePixelRatio = w, h, dpr
	// Open media query watches answer for the new size and ratio.
	defer p.evalWatches()
	// What controls and generated content read from the options changed with them.
	p.tree.shapeGen++
	if p.fonts != nil {
		p.fonts.dpr = dpr
	}
	if p.rootBox != nil {
		p.rootBox.markDirty()
	}
	p.tree.dirty = true
	if ratioChanged {
		// Computed lengths depend on the ratio (borders floor to whole device
		// pixels, font sizes round to it), so every element's style is
		// derived again even where the cascade's answer is the same.
		p.restyleAll()
		// Text is measured in device pixels, so cached layouts keep the old
		// ratio's line heights; every box lays out again. Form, scroll and
		// focus state live outside the boxes and carry over.
		p.dirtyAllBoxes()
		// srcset may choose another picture at the new ratio.
		for id := range p.tree.nodes {
			if p.tree.nodes[id].tag == "img" {
				p.tree.touchImage(NodeID(id))
			}
		}
	} else {
		p.restyleInteraction()
	}
	p.reselectPictures()
	// A new size can clamp any scroller, inner ones before the viewport
	// (observed in browsers); the frame sends events for those that moved.
	for _, id := range slices.Sorted(maps.Keys(p.scrollSeen)) {
		if id != p.tree.root {
			p.queueScroll(id)
		}
	}
	p.queueScroll(p.tree.root)
}

// dirtyAllBoxes marks every box for layout again, children included. A box
// whose own style did not change keeps its cached layout otherwise, and text
// laid out under another device pixel ratio has other line heights.
func (p *Page) dirtyAllBoxes() {
	for _, b := range p.boxOf {
		if b == nil {
			continue
		}
		b.ver++
		b.kver++
		b.dirty, b.sub = true, true
		b.intr.valid = false
		if b.cold != nil {
			b.cold.iintr.valid = false
		}
		b.dropCaches()
	}
}

// queueScroll notes that an element's scroll offsets may have changed; the
// scroll event follows at the next [Page.Frame].
func (p *Page) queueScroll(id NodeID) {
	for _, q := range p.scrollQueue {
		if q == id {
			return
		}
	}
	p.scrollQueue = append(p.scrollQueue, id)
}

// Frame runs what a browser does when it updates the rendering: the
// [EventResize] event is dispatched at the window if the viewport size changed
// (see [Page.Resize]), then scroll events are dispatched for every scroller whose offsets changed since the
// last frame (DOM-wise at the element, not bubbling; at the document for the
// viewport, bubbling), then the toggle events of popovers shown or hidden
// since the last frame fire. Content that a scroll or an edit moved under a
// still pointer is hovered, with its boundary events. The documents of frame
// elements update with the page. A host calls it once per frame.
func (p *Page) Frame() {
	p.animFrame()
	p.settleDetails()
	p.Layout()
	p.focusFixup()
	// A smooth scroll still running keeps the hover target until it ends.
	late := false
	if st := p.in(); st.scrolled && !p.ScrollAnimating() {
		st.hoverStale, late = true, st.keyScrolled
		st.scrolled, st.keyScrolled = false, false
	}
	// No change set tells of a [Tree.Remove]. A node an edit freed is left to
	// the edit, which says itself whether the hover is found again.
	if st := p.in(); st.hover != NoNode && !p.rooted(st.hover) && (p.tree.valid(st.hover) || st.removedOnRelease > 0) {
		st.hoverStale = true
	}
	if !late {
		p.refreshHover()
	}
	if size := [2]float64{p.opts.Width, p.opts.Height}; p.viewSeen != ([2]float64{}) && p.viewSeen != size {
		// CSSOM View, run the resize steps; they come before the scroll steps.
		p.viewSeen = size
		p.dispatchTrusted(NodeWindow, EventResize, false, false, nil)
		p.Layout() // a listener may have changed the page
	}
	for len(p.scrollQueue) > 0 {
		q := p.scrollQueue
		p.scrollQueue = nil
		for _, id := range q {
			if !p.tree.valid(id) {
				continue
			}
			x, y := p.ScrollOffset(id)
			if p.scrollSeen == nil {
				p.scrollSeen = map[NodeID][2]float64{}
			}
			if last, ok := p.scrollSeen[id]; ok && last == [2]float64{x, y} {
				continue
			}
			if _, ok := p.scrollSeen[id]; !ok && x == 0 && y == 0 {
				continue
			}
			p.scrollSeen[id] = [2]float64{x, y}
			if id == p.tree.root {
				p.dispatchTrusted(NodeDocument, "scroll", true, false, nil)
			} else {
				p.dispatchTrusted(id, "scroll", false, false, nil)
			}
		}
	}
	if late {
		p.Layout()
		p.refreshHover()
	}
	p.runToggleTasks()
	p.runImageTasks()
	p.askUnpainted()
	// The nested documents update their rendering with this one.
	for _, fd := range p.frameList() {
		p.routeToChild(fd.page, fd.page.Frame)
	}
	p.windowLoad()
}
