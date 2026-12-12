package onerender

import "math"

// The idle trim: a page that has not changed for [InputOptions.IdleTrimInterval] of
// host time gives back what only quickens its next update. The page reads no
// clock; idleness is measured on the time the host passes.

// idleState is what the idle trim remembers between calls.
type idleState struct {
	// seen says sig and since describe the page; before the first look there
	// is nothing to compare.
	seen bool
	sig  idleSig
	// since is the host time the page was last seen to change.
	since float64
	// trimmed is set once the page has been trimmed since it last changed.
	trimmed bool
}

// idleSig is what changing a page moves: layouts, scrolls, pictures arriving
// and every input or update call.
type idleSig struct {
	layouts int
	scroll  uint64
	images  int
	marks   uint64
	pending bool
}

func (p *Page) idleSignature() idleSig {
	return idleSig{p.layouts, p.scrollGen, p.imageGen(), p.marks, p.layoutPending()}
}

// idleTrim trims the page when it has been unchanged long enough. It runs at
// the end of every clock step.
func (p *Page) idleTrim() {
	limit := p.in().opts.IdleTrimInterval
	if limit <= 0 || p.inLayout {
		return
	}
	now := p.in().now
	sig := p.idleSignature()
	id := &p.idle
	if !id.seen || sig != id.sig || p.Animating() {
		*id = idleState{seen: true, sig: sig, since: now}
		return
	}
	if id.trimmed || now-id.since < limit {
		return
	}
	p.TrimMemory()
	// Trimming changes no layout, but later calls compare against what the
	// page looks like now.
	id.trimmed = true
	id.sig = p.idleSignature()
}

// NextIdleTrimTime returns the host time, at or after now, when the idle trim
// is due, so a host can sleep until then. It returns +Inf when the trim is off
// ([InputOptions.IdleTrimInterval] is zero), has run since the page last changed, or
// cannot be due because an animation or transition is running. The time moves
// later whenever the page changes.
func (p *Page) NextIdleTrimTime(now float64) float64 {
	limit := p.in().opts.IdleTrimInterval
	id := &p.idle
	if limit <= 0 || id.trimmed || p.Animating() {
		return math.Inf(1)
	}
	since := id.since
	if !id.seen || id.sig != p.idleSignature() {
		// A change not yet seen by a clock step counts from now.
		since = math.Max(now, p.in().now)
	}
	return math.Max(since+limit, now)
}
