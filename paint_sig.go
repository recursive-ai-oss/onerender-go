package onerender

import "math"

// A signature of the state a paint reads that no layout or tree change
// records: what the user has done to controls and the interaction state
// around them. Two paints of a page whose layout, scrolls and signature agree
// make the same list.

type sigHash uint64

const (
	sigOffset sigHash = 14695981039346656037
	sigPrime  sigHash = 1099511628211
)

// u mixes a whole word at a time: a page with thousands of controls hashes
// them all on every paint.
func (h sigHash) u(v uint64) sigHash {
	h = (h ^ sigHash(v)) * 0x9e3779b97f4a7c15
	return h ^ h>>29
}

func (h sigHash) f(v float64) sigHash { return h.u(math.Float64bits(v)) }

func (h sigHash) b(v bool) sigHash {
	if v {
		return h.u(1)
	}
	return h.u(0)
}

func (h sigHash) s(v string) sigHash {
	h = h.u(uint64(len(v)))
	for i := 0; i < len(v); i++ {
		h = (h ^ sigHash(v[i])) * sigPrime
	}
	return h
}

// controlSig returns the signature of the controls and the interaction state
// of the page. It is the same for the same state however the controls are
// ordered in memory.
func (p *Page) controlSig() uint64 {
	base, sum := p.controlSigParts()
	return base ^ sum*0x9e3779b97f4a7c15
}

// controlSigParts is controlSig in two parts: the interaction state, and the
// sum of what each control paints from.
func (p *Page) controlSigParts() (base, sum uint64) {
	h := sigOffset.u(p.spellGen)
	if l := p.layer; l != nil {
		h = h.u(l.findGen)
	}
	if ms := p.media; ms != nil {
		// video frames and the state of the media controls
		h = h.u(ms.uiGen).u(ms.frameGn)
	}
	if s := p.sel; s != nil {
		// the highlight of the selected document text
		// A collapsed selection paints nothing of its own: the caret of an
		// editing host is the paint mark's, and a caret that moves is
		// patched into the list.
		if s.anchor == s.focus {
			h = h.u(1).b(s.dragging)
		} else {
			h = h.u(uint64(s.anchor.Node)).u(uint64(s.anchor.Offset)).u(uint64(s.focus.Node)).u(uint64(s.focus.Offset)).b(s.dragging)
		}
	}
	f := p.forms
	if f == nil {
		return uint64(h), 0
	}
	if b := f.bubble; b != nil {
		h = h.u(uint64(b.node)).s(b.msg)
	}
	if in := f.in; in != nil {
		h = h.u(uint64(in.focus)).b(in.focusKeyboard).u(uint64(p.sigControl(in.hover))).u(uint64(p.sigControl(in.active))).
			u(uint64(in.open)).u(uint64(in.hi)).b(in.pageBlurred).u(uint64(p.sigControl(in.drag))).u(uint64(in.dragRange))
	}
	for id, c := range f.ctls {
		sum += ctlSigOf(id, c) // order-free: map iteration order must not matter
	}
	return uint64(h), sum
}

// ctlSigOf is what a control contributes to the signature of the page.
func ctlSigOf(id NodeID, c *ctl) uint64 {
	x := sigOffset.u(uint64(id)).u(uint64(c.kind)).s(c.typ).f(c.w).f(c.h).f(c.autoW).f(c.autoH).
		s(c.value).b(c.checked).b(c.indet)
	// The caret of a text control is the host's to draw (CaretRect), so a
	// collapsed selection paints nothing and moving it needs no new list.
	if c.selA == c.selF {
		x = x.u(1)
	} else {
		x = x.u(uint64(c.selA)).u(uint64(c.selF))
	}
	x = x.f(c.scrollL).u(uint64(c.selIndex)).s(c.shown)
	for _, i := range c.selSet {
		x = x.u(uint64(i))
	}
	if d := c.dt; d != nil {
		x = x.u(uint64(d.cur)).s(d.buf).b(d.onBtn)
		for _, v := range d.v {
			x = x.u(uint64(v + 1))
		}
	}
	if pp := c.pop; pp != nil {
		x = x.u(uint64(pp.view)).u(uint64(pp.cur)).u(uint64(pp.col)).u(uint64(pp.hot + 1)).s(pp.hex)
	}
	for _, f := range c.files {
		x = x.s(f.Name).u(uint64(f.Size))
	}
	if c.comp != nil {
		x = x.u(1).u(uint64(c.comp.at)).s(c.comp.text).u(uint64(c.comp.caret))
	}
	return uint64(x)
}

// sigControl is n when it is a control whose look follows a press or a drag
// on it, and NoNode otherwise: a text field's selection is hashed by itself,
// and any other node paints the same pressed or not.
func (p *Page) sigControl(n NodeID) NodeID {
	if n == NoNode {
		return NoNode
	}
	if c := p.control(n); c != nil && !c.isTextEditable() {
		return n
	}
	return NoNode
}
