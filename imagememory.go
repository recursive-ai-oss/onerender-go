package onerender

import (
	"container/list"
	"sync"

	"recursiveai.org/go/oneimage"
)

// defaultMaxImageBytes is the default of [Limits].MaxImageBytes. The image
// files of a heavy web page (the 90th percentile of home pages in the HTTP
// Archive's 2024 almanac, 6.5 MB at about 2 bits per pixel) decode to around
// 100 MB, and the largest single image a page decodes takes 256 MiB.
const defaultMaxImageBytes = 512 << 20

// imageMemory bounds the decoded pixels that a page and the pages of its
// nested documents keep between them.
type imageMemory struct {
	// mu is held by ImagePixels: hosts that draw tiles in parallel ask for
	// pixels from several goroutines, and even a hit reorders kept.
	mu   sync.Mutex
	root *Page
	max  int
	used int       // bytes of the pixels in kept
	kept list.List // of *imagePixels, least recently asked for first
}

// imagePixels are the decoded pixels of one image handle. It refers to no
// page, so that keeping it keeps no discarded nested document alive.
type imagePixels struct {
	w, h int
	px   []byte // nil once dropped
	el   *list.Element
}

// room drops pixels, the least recently asked for first, until need more
// bytes fit. It reports false, dropping nothing, when they cannot.
func (m *imageMemory) room(need int) bool {
	free := m.max - m.root.animationBytes()
	if need > free {
		m.root.limitHit("image memory")
		return false
	}
	for m.used > free-need && m.kept.Len() > 0 {
		m.root.limitHit("image memory")
		m.drop(m.kept.Front().Value.(*imagePixels))
	}
	return true
}

func (m *imageMemory) keep(d *imagePixels) {
	d.el = m.kept.PushBack(d)
	m.used += len(d.px)
}

// drop releases pixels; nil and already dropped ones are ignored.
func (m *imageMemory) drop(d *imagePixels) {
	if d == nil || d.el == nil {
		return
	}
	m.kept.Remove(d.el)
	m.used -= len(d.px)
	d.px, d.el = nil, nil
}

// animationBytes is what the decoded frames of the animated images of p and
// its nested documents take. They are needed for playing and are not dropped.
func (p *Page) animationBytes() int {
	n := p.animBytes
	for _, fd := range p.frames {
		if fd.page != nil {
			n += fd.page.animationBytes()
		}
	}
	return n
}

// animationFits reports whether the frames of an animated image may be kept
// decoded: all animations together take at most half the image memory, so that
// still images keep the other half. An image that does not fit shows as a
// still one.
func (p *Page) animationFits(data []byte) bool {
	info, err := oneimage.IdentifyBytes(data)
	if err != nil || info.NumFrames < 2 || info.Width <= 0 || info.Height <= 0 || info.Width > maxAnimPixels/info.Height {
		return true // not an animation that would be decoded
	}
	m := p.images
	// Divide rather than multiply, so a hostile frame count cannot overflow.
	if info.NumFrames > (m.max/2-m.root.animationBytes())/(info.Width*info.Height*4) {
		m.root.limitHit("image memory")
		return false
	}
	return true
}
