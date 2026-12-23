package onerender

import (
	"image"
	"image/color"
	"math"

	"recursiveai.org/go/oneimage"
)

// Animated images. A GIF, APNG or animated WebP shows one frame at a time; each
// frame has an image handle of its own, so a frame change is a repaint that
// puts another handle in the display list and never a relayout (the image
// keeps its size). oneimage composites every frame to the full canvas, so
// this file only keeps time.

const (
	// maxAnimFrames and maxAnimPixels bound the decoded frames a page keeps
	// for one image; a longer or larger animation shows its first frame.
	maxAnimFrames = 4096
	maxAnimPixels = 1 << 26
	// minFrameDelay is what browsers show a frame that asks for no more than
	// 20 ms for (observed in browsers: 0, 10 and 20 ms all change every
	// 100 ms).
	minFrameDelay   = 100
	shortFrameDelay = 20
)

// imgAnim is the playing state of one animated image.
type imgAnim struct {
	dec    *oneimage.Image
	delays []float64 // ms each frame shows, after the minimum rule
	cycle  float64   // the sum of delays
	loops  int       // plays in all, 0 for forever
	frames []ImageHandle
	idx    int
	acc    float64 // ms spent on the current frame
	plays  int     // complete plays so far
	done   bool    // rests on the last frame
	// seen is set while a paint scans the list; visible is the result of
	// the last scan: the image is drawn and meets the viewport.
	seen, visible bool
}

// imageAnimState is the page's animated images and their clock.
type imageAnimState struct {
	list   []*imgAnim
	gen    int     // counts frame changes, for repaint decisions
	last   float64 // the page time of the last advance
	paused bool
}

// initAnim looks at a freshly loaded raster image and, when it is a GIF, PNG
// or WebP with several frames, decodes them and sets up its playback. An
// APNG's frames come composed as its dispose and blend operations say, and its
// num_plays is the play count (PNG Specification, third edition, section
// 11.3.6).
func initAnim(data []byte) *imgAnim {
	info, err := oneimage.IdentifyBytes(data)
	if err != nil || info.NumFrames < 2 || info.NumFrames > maxAnimFrames {
		return nil
	}
	if info.Format != "gif" && info.Format != "webp" && info.Format != "png" {
		return nil
	}
	if info.Width <= 0 || info.Height <= 0 || info.Width*info.Height*info.NumFrames > maxAnimPixels {
		return nil
	}
	dec, err := oneimage.DecodeBytes(data, oneimage.WithAutoOrient(false))
	if err != nil || len(dec.Frames) < 2 || len(dec.Frames) > maxAnimFrames {
		return nil
	}
	a := &imgAnim{dec: dec, loops: dec.LoopCount, delays: make([]float64, len(dec.Frames)), frames: make([]ImageHandle, len(dec.Frames))}
	for i, f := range dec.Frames {
		d := float64(f.Delay) / 1e6
		if !(d > shortFrameDelay) {
			d = minFrameDelay
		}
		a.delays[i] = d
		a.cycle += d
	}
	if a.loops < 0 {
		a.loops = 0
	}
	return a
}

// advance moves the animation dt ms and reports whether the frame changed.
func (a *imgAnim) advance(dt float64) bool {
	if a.done || !(dt > 0) {
		return false
	}
	before := a.idx
	a.acc += dt
	if whole := math.Floor(a.acc / a.cycle); whole >= 1 {
		if a.loops != 0 && float64(a.plays)+whole >= float64(a.loops) {
			a.finish()
			return a.idx != before
		}
		a.plays += int(whole)
		a.acc -= whole * a.cycle
	}
	for a.acc >= a.delays[a.idx] {
		a.acc -= a.delays[a.idx]
		a.idx++
		if a.idx == len(a.delays) {
			a.plays++
			if a.loops != 0 && a.plays >= a.loops {
				a.finish()
				return a.idx != before
			}
			a.idx = 0
		}
	}
	return a.idx != before
}

func (a *imgAnim) finish() {
	a.idx, a.acc, a.done = len(a.delays)-1, 0, true
}

// current returns the handle that shows the animation's current frame, made
// the first time the frame is drawn; base is the handle the image always had.
func (p *Page) animFrameHandle(base ImageHandle, a *imgAnim) ImageHandle {
	if a.frames[0] == 0 {
		a.frames[0] = base
	}
	if h := a.frames[a.idx]; h != 0 {
		return h
	}
	if len(p.imgs.list) >= maxPageImages {
		return base
	}
	fr := p.imgs.list[base-1]
	fr.frame = a.idx
	fr.pixels, fr.failed = nil, false
	fr.data = nil
	p.imgs.list = append(p.imgs.list, fr)
	h := ImageHandle(len(p.imgs.list))
	a.frames[a.idx] = h
	return h
}

// framePixels converts a decoded frame to straight-alpha RGBA.
func framePixels(img image.Image) (w, h int, px []byte) {
	b := img.Bounds()
	w, h = b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || w*h > maxAnimPixels {
		return 0, 0, nil
	}
	px = make([]byte, 0, w*h*4)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			px = append(px, c.R, c.G, c.B, c.A)
		}
	}
	return w, h, px
}

// registerAnim adds a to the page's playing images once.
func (p *Page) registerAnim(a *imgAnim) {
	p.ia.list = append(p.ia.list, a)
	for _, f := range a.dec.Frames {
		if f.Image != nil {
			b := f.Image.Bounds()
			p.animBytes += b.Dx() * b.Dy() * 4
		}
	}
}

// imageAdvance moves the animated images that are on screen to the page
// time. An image nothing draws, or outside the viewport, waits where it is
// and picks up from that frame without catching up.
func (p *Page) imageAdvance() {
	now := p.Time()
	dt := now - p.ia.last
	if now > p.ia.last {
		p.ia.last = now
	}
	if p.ia.paused || !(dt > 0) {
		return
	}
	for _, a := range p.ia.list {
		if a.visible && a.advance(dt) {
			p.ia.gen++
		}
	}
}

// noteImageSeen records that a paint drew the image behind handle h and
// whether it meets the viewport.
func (p *Page) noteImageSeen(h ImageHandle, inView bool) {
	if h > 0xffff {
		if np, nh := p.frameHandle(h); np != p {
			np.noteImageSeen(nh, inView)
		}
		return
	}
	if h < 1 || int(h) > len(p.imgs.list) {
		return
	}
	if a := p.imgs.list[h-1].anim; a != nil && inView {
		a.seen = true
	}
}

// scanImageVisibility reads the list a paint made: an animated image shows
// time passing only while an item draws it inside the viewport after the
// enclosing clips (an image an ancestor's clip hides is out of view).
func (p *Page) scanImageVisibility(l *DisplayList) {
	if !p.hasAnims() {
		return
	}
	p.clearSeen()
	vp := Rect{0, 0, p.opts.Width, p.opts.Height}
	for i := range l.items {
		it := &l.items[i]
		if it.Kind != ItemImage {
			continue
		}
		d := l.ImageOf(i)
		if d == nil || d.Image == 0 {
			continue
		}
		in := it.Root.W > 0 && it.Root.H > 0 && intersectRect(it.Root, vp).W > 0
		p.noteImageSeen(d.Image, in)
	}
	p.commitSeen()
}

func (p *Page) hasAnims() bool {
	if len(p.ia.list) > 0 {
		return true
	}
	for _, fd := range p.frameList() {
		if fd.page.hasAnims() {
			return true
		}
	}
	return false
}

func (p *Page) clearSeen() {
	for _, a := range p.ia.list {
		a.seen = false
	}
	for _, fd := range p.frameList() {
		fd.page.clearSeen()
	}
}

func (p *Page) commitSeen() {
	for _, a := range p.ia.list {
		a.visible = a.seen
	}
	for _, fd := range p.frameList() {
		fd.page.commitSeen()
	}
}

// imageGen counts the frame changes of this page's images and of its nested
// documents', for [Page.Advance]'s change report.
func (p *Page) imageGen() int {
	n := p.ia.gen + int(p.canvasGen)
	// A sum needs no order, and every paint reads it, so it takes no list.
	for _, fd := range p.frames {
		if fd.page != nil {
			n += fd.page.imageGen()
		}
	}
	return n
}

// SetAnimationsPaused holds every animated image where it is while true, for
// a host that shows nothing (a hidden or minimized window). Time that passes
// meanwhile is not made up. Transitions, animations and media are not
// affected. prefers-reduced-motion does not stop images: browsers leave
// image animation alone for that setting, and so does the page.
func (p *Page) SetAnimationsPaused(paused bool) {
	if paused == p.ia.paused {
		return
	}
	p.ia.paused = paused
	p.ia.last = p.Time()
}

// ImagesAnimating reports whether an animated image that is on screen has
// frames left to show, so a host knows to keep advancing the clock. A
// finished animation, an invisible one and a paused page are not animating.
func (p *Page) ImagesAnimating() bool {
	return !math.IsInf(p.NextImageFrameTime(), 1)
}

// NextImageFrameTime returns the page time, in ms, at which an animated image
// that is on screen next changes its frame, or +Inf when none will, for a
// host that sleeps between frames instead of ticking every refresh.
func (p *Page) NextImageFrameTime() float64 {
	next := math.Inf(1)
	if !p.ia.paused {
		for _, a := range p.ia.list {
			if a.visible && !a.done {
				next = math.Min(next, p.ia.last+a.delays[a.idx]-a.acc)
			}
		}
	}
	for _, fd := range p.frameList() {
		next = math.Min(next, fd.page.NextImageFrameTime())
	}
	return next
}
