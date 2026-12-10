package onerender

import (
	"math"

	"recursiveai.org/go/onehtml"
)

// Scroll-driven animations (Scroll-driven Animations 1): an animation whose
// animation-timeline is a scroll or view progress timeline takes its progress
// from a scroll offset of the page instead of from the clock. The engine keeps
// the animation's time as a point inside the animation-range of the timeline
// and scales it onto the animation's own timing, so delays, iterations,
// directions, fills and easing apply as they do for a clock.

type tlKind uint8

const (
	tlAuto tlKind = iota // the document timeline: the host's clock
	tlNone               // no timeline: the animation never applies
	tlScroll
	tlView
	tlNamed
)

// tlInset is one side of view-timeline-inset.
type tlInset struct {
	auto bool
	v    lp
}

// tlSpec is one animation-timeline value.
type tlSpec struct {
	kind     tlKind
	name     string // a named timeline
	scroller uint8  // scroll(): 0 nearest, 1 root, 2 self
	axis     uint8  // 0 block, 1 inline, 2 x, 3 y
	inset    [2]tlInset
}

const (
	axBlock uint8 = iota
	axInline
	axX
	axY
)

func parseAxis(s string) (uint8, bool) {
	switch asciiLower(s) {
	case "block":
		return axBlock, true
	case "inline":
		return axInline, true
	case "x":
		return axX, true
	case "y":
		return axY, true
	}
	return 0, false
}

// parseInsets reads one or two <length-percentage> | auto values; the second
// side takes the first when it is missing (CSS Scroll-driven Animations 1
// section 3.4).
func parseInsets(toks []string, u unitCtx) ([2]tlInset, bool) {
	var out [2]tlInset
	if len(toks) == 0 || len(toks) > 2 {
		return out, false
	}
	for i, t := range toks {
		if asciiLower(t) == "auto" {
			out[i] = tlInset{auto: true}
			continue
		}
		v, ok := parseLP(t, u)
		if !ok {
			return out, false
		}
		out[i] = tlInset{v: v}
	}
	if len(toks) == 1 {
		out[1] = out[0]
	}
	return out, true
}

// parseTimeline reads one animation-timeline value. Anything it cannot read
// is auto, as an invalid declaration would leave the initial value.
func parseTimeline(s string, u unitCtx) tlSpec {
	s = trimSpace(s)
	l := asciiLower(s)
	switch {
	case l == "" || l == "auto":
		return tlSpec{}
	case l == "none":
		return tlSpec{kind: tlNone}
	case hasPrefixFold(s, "scroll(") && s[len(s)-1] == ')':
		sp := tlSpec{kind: tlScroll}
		sawScroller, sawAxis := false, false
		for _, t := range animSplit(s[7:len(s)-1], ' ') {
			switch asciiLower(t) {
			case "nearest":
				sp.scroller, sawScroller = 0, true
			case "root":
				sp.scroller, sawScroller = 1, true
			case "self":
				sp.scroller, sawScroller = 2, true
			default:
				ax, ok := parseAxis(t)
				if !ok || sawAxis {
					return tlSpec{}
				}
				sp.axis, sawAxis = ax, true
			}
		}
		_ = sawScroller
		return sp
	case hasPrefixFold(s, "view(") && s[len(s)-1] == ')':
		sp := tlSpec{kind: tlView}
		var rest []string
		sawAxis := false
		for _, t := range animSplit(s[5:len(s)-1], ' ') {
			if ax, ok := parseAxis(t); ok {
				if sawAxis {
					return tlSpec{}
				}
				sp.axis, sawAxis = ax, true
				continue
			}
			rest = append(rest, t)
		}
		if len(rest) > 0 {
			in, ok := parseInsets(rest, u)
			if !ok {
				return tlSpec{}
			}
			sp.inset = in
		} else {
			sp.inset = [2]tlInset{{auto: true}, {auto: true}}
		}
		return sp
	case len(s) > 2 && s[0] == '-' && s[1] == '-':
		return tlSpec{kind: tlNamed, name: s}
	}
	return tlSpec{}
}

// ---- animation-range ----

type rangeName uint8

const (
	rnNone rangeName = iota
	rnCover
	rnContain
	rnEntry
	rnExit
	rnEntryCrossing
	rnExitCrossing
)

func parseRangeName(s string) rangeName {
	switch asciiLower(s) {
	case "cover":
		return rnCover
	case "contain":
		return rnContain
	case "entry":
		return rnEntry
	case "exit":
		return rnExit
	case "entry-crossing":
		return rnEntryCrossing
	case "exit-crossing":
		return rnExitCrossing
	}
	return rnNone
}

// rangeBound is one end of an animation-range: normal, a position along the
// timeline's whole range, or a position along a named range of a view
// timeline.
type rangeBound struct {
	normal bool
	name   rangeName
	v      lp
	hasV   bool
}

// consumeBound reads one bound from the front of toks.
func consumeBound(toks []string, u unitCtx) (rangeBound, []string) {
	if len(toks) == 0 {
		return rangeBound{normal: true}, toks
	}
	if asciiLower(toks[0]) == "normal" {
		return rangeBound{normal: true}, toks[1:]
	}
	b := rangeBound{}
	if n := parseRangeName(toks[0]); n != rnNone {
		b.name = n
		toks = toks[1:]
	}
	if len(toks) > 0 {
		if v, ok := parseLP(toks[0], u); ok {
			b.v, b.hasV = v, true
			toks = toks[1:]
		}
	}
	if b.name == rnNone && !b.hasV {
		return rangeBound{normal: true}, toks[min(len(toks), 1):]
	}
	return b, toks
}

// parseRangeBound reads animation-range-start or -end.
func parseRangeBound(s string, u unitCtx) rangeBound {
	b, _ := consumeBound(animSplit(trimSpace(s), ' '), u)
	return b
}

// parseRangePair reads the animation-range shorthand: a start, and an end
// that is the start's range name at 100% when only a name was given, else
// normal (Scroll-driven Animations 1 section 4.4).
func parseRangePair(s string, u unitCtx) (rangeBound, rangeBound) {
	toks := animSplit(trimSpace(s), ' ')
	start, rest := consumeBound(toks, u)
	if len(rest) == 0 {
		if start.name != rnNone && !start.hasV {
			return start, rangeBound{name: start.name, v: lp{pct: 100, hp: true}, hasV: true}
		}
		return start, rangeBound{normal: true}
	}
	end, _ := consumeBound(rest, u)
	return start, end
}

// tlBinding is the timeline side of an effect.
type tlBinding struct {
	spec       tlSpec
	start, end rangeBound
	// total is the animation's whole timing, delay plus active duration, in
	// the milliseconds the effect's timing is written in; the range maps onto it.
	total  float64
	active bool // the timeline exists and has a range
	closed bool // the range ends where the timeline does, so 100% is still active
	// A named timeline nothing defines leaves the animation on the document
	// timeline: with an auto duration it is over at once.
	doc, autoDur bool
	t            float64 // the effect's local time
}

// ---- finding the timeline's scroll container ----

// scrollBox returns the scroll container fragment of an element, or nil when
// it is not one. The root element answers for the viewport.
func (p *Page) scrollBox(id NodeID) *Fragment {
	if f := p.boxFragment(id); f != nil && f.scr != nil {
		return f
	}
	return nil
}

// nearestScroller is the nearest ancestor of id that scrolls, or the root for
// the viewport.
func (p *Page) nearestScroller(id NodeID) NodeID {
	for a := p.tree.Parent(id); a != NoNode; a = p.tree.Parent(a) {
		if a != p.tree.root && p.scrollBox(a) != nil {
			return a
		}
	}
	return p.tree.root
}

// computedOf is the cascade's computed style of an element, nil for nodes
// without one.
func (p *Page) computedOf(id NodeID) *onehtml.ComputedStyle {
	if int(id) >= len(p.nodeDOM) {
		return nil
	}
	idx := p.nodeDOM[id]
	if idx < 0 || int(idx) >= len(p.csOf) {
		return nil
	}
	return p.csOf[idx]
}

// tlSource is a timeline resolved to the boxes it reads.
type tlSource struct {
	scroller NodeID
	subject  NodeID // a view timeline's subject, else NoNode
	axis     uint8
	inset    [2]tlInset
}

// tlDefinition is one timeline an element declares with a name.
type tlDefinition struct {
	view  bool
	axis  uint8
	inset [2]tlInset
}

// definedTimeline reads the timeline element id declares under name.
func (p *Page) definedTimeline(id NodeID, name string, u unitCtx) (tlDefinition, bool) {
	cs := p.computedOf(id)
	if cs == nil {
		return tlDefinition{}, false
	}
	find := func(nameProp, axisProp, short string, view bool) (tlDefinition, bool) {
		names, axes := csList(cs, nameProp), csList(cs, axisProp)
		var insets []string
		if view {
			insets = csList(cs, "view-timeline-inset")
		}
		if len(names) == 0 || len(names) == 1 && asciiLower(names[0]) == "none" {
			// The shorthand is read when its longhands were left alone.
			sh := csList(cs, short)
			names, axes, insets = nil, nil, nil
			for _, item := range sh {
				toks := animSplit(item, ' ')
				if len(toks) == 0 || asciiLower(toks[0]) == "none" {
					names = append(names, "none")
					axes = append(axes, "block")
					insets = append(insets, "auto")
					continue
				}
				names = append(names, toks[0])
				ax, in := "block", "auto"
				for _, t := range toks[1:] {
					if _, ok := parseAxis(t); ok {
						ax = t
					} else {
						if in == "auto" {
							in = t
						} else {
							in += " " + t
						}
					}
				}
				axes = append(axes, ax)
				insets = append(insets, in)
			}
		}
		for i, n := range names {
			if n != name {
				continue
			}
			d := tlDefinition{view: view}
			d.axis, _ = parseAxis(animListAt(axes, i, "block"))
			if view {
				in, ok := parseInsets(animSplit(animListAt(insets, i, "auto"), ' '), u)
				if !ok {
					in = [2]tlInset{{auto: true}, {auto: true}}
				}
				d.inset = in
			}
			return d, true
		}
		return tlDefinition{}, false
	}
	if d, ok := find("scroll-timeline-name", "scroll-timeline-axis", "scroll-timeline", false); ok {
		return d, true
	}
	return find("view-timeline-name", "view-timeline-axis", "view-timeline", true)
}

// scopesName reports whether an element's timeline-scope lets descendants
// share name (Scroll-driven Animations 1 section 4.2).
func (p *Page) scopesName(id NodeID, name string) bool {
	cs := p.computedOf(id)
	if cs == nil {
		return false
	}
	for _, s := range csList(cs, "timeline-scope") {
		// Chrome's captures leave "all" without effect, so it does here.
		if s == name {
			return true
		}
	}
	return false
}

// lookupTimeline finds the timeline name that an animation on element id sees:
// declared by the element or an ancestor, or by a descendant of an ancestor
// whose timeline-scope names it.
func (p *Page) lookupTimeline(id NodeID, name string, u unitCtx) (tlSource, bool) {
	mk := func(owner NodeID, d tlDefinition) tlSource {
		if d.view {
			return tlSource{scroller: p.nearestScroller(owner), subject: owner, axis: d.axis, inset: d.inset}
		}
		sc := owner
		if sc == p.tree.root || p.scrollBox(sc) == nil {
			// A scroll timeline on a box that does not scroll has no range;
			// the root element stands for the viewport.
			if sc != p.tree.root {
				return tlSource{scroller: NoNode, subject: NoNode}
			}
		}
		return tlSource{scroller: sc, subject: NoNode, axis: d.axis}
	}
	for a := id; a != NoNode; a = p.tree.Parent(a) {
		if d, ok := p.definedTimeline(a, name, u); ok {
			return mk(a, d), true
		}
		if p.scopesName(a, name) {
			// The first descendant in tree order that declares it.
			stack := []NodeID{}
			for c := p.tree.FirstChild(a); c != NoNode; c = p.tree.NextSibling(c) {
				stack = append(stack, c)
			}
			// Pop in document order: reverse the pushed order.
			for i, j := 0, len(stack)-1; i < j; i, j = i+1, j-1 {
				stack[i], stack[j] = stack[j], stack[i]
			}
			steps := 0
			for len(stack) > 0 && steps < 1<<20 {
				n := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				steps++
				if p.tree.Kind(n) != NodeElement {
					continue
				}
				if d, ok := p.definedTimeline(n, name, u); ok {
					return mk(n, d), true
				}
				var kids []NodeID
				for c := p.tree.FirstChild(n); c != NoNode; c = p.tree.NextSibling(c) {
					kids = append(kids, c)
				}
				for i := len(kids) - 1; i >= 0; i-- {
					stack = append(stack, kids[i])
				}
			}
		}
	}
	return tlSource{}, false
}

// resolveTimeline gives the boxes the effect's timeline reads, or false when
// there is none (the timeline is inactive).
func (e *animEngine) resolveTimeline(an *animNode, x *effect) (tlSource, bool) {
	p := e.p
	sp := &x.tl.spec
	switch sp.kind {
	case tlScroll:
		var sc NodeID
		switch sp.scroller {
		case 1:
			sc = p.tree.root
		case 2:
			sc = an.id
			if sc != p.tree.root && p.scrollBox(sc) == nil {
				return tlSource{}, false
			}
		default:
			sc = p.nearestScroller(an.id)
		}
		return tlSource{scroller: sc, subject: NoNode, axis: sp.axis}, true
	case tlView:
		return tlSource{scroller: p.nearestScroller(an.id), subject: an.id, axis: sp.axis, inset: sp.inset}, true
	case tlNamed:
		src, ok := p.lookupTimeline(an.id, sp.name, x.ctx.u)
		if !ok || src.scroller == NoNode {
			return tlSource{}, false
		}
		return src, true
	}
	return tlSource{}, false
}

// ---- geometry ----

// tlAxis is a scroller's axis a timeline measures.
type tlAxis struct {
	f       *Fragment
	sd      *scrollData
	horiz   bool
	flipped bool    // offsets run negative: the axis starts at the far side
	pos     float64 // the scroll position along the axis, from its start
	length  float64 // the scrollable distance
	port    float64 // the scrollport's extent
	// org is where the scrollport starts, in layout coordinates.
	orgX, orgY float64
}

func (e *animEngine) axisOf(sc NodeID, axis uint8) (tlAxis, bool) {
	p := e.p
	f := p.scrollBox(sc)
	if f == nil || f.Box == nil {
		return tlAxis{}, false
	}
	var a tlAxis
	a.f, a.sd = f, f.scr
	vert := f.Box.Style.WritingMode.Vertical()
	switch axis {
	case axX:
		a.horiz = true
	case axY:
		a.horiz = false
	case axInline:
		a.horiz = !vert
	default:
		a.horiz = vert
	}
	ox, oy := p.scrollOf(sc, f.scr)
	var lo, hi, off float64
	if a.horiz {
		lo, hi, off, a.port = f.scr.loX, f.scr.hiX, ox, f.scr.cw
	} else {
		lo, hi, off, a.port = f.scr.loY, f.scr.hiY, oy, f.scr.ch
	}
	if lo < 0 {
		a.flipped, a.pos, a.length = true, -off, -lo
	} else {
		a.pos, a.length = off-lo, hi-lo
	}
	if frs := p.fragIndex(); int(sc) < len(frs) {
		for _, fr := range frs[sc] {
			if !fr.text && fr.f == f {
				a.orgX, a.orgY = fr.r.X+f.scr.cx, fr.r.Y+f.scr.cy
				break
			}
		}
	}
	return a, true
}

// tlRanges gives the named ranges and the current position of a timeline, in
// scroll positions along its axis: the whole range first.
type tlRanges struct {
	cur        float64
	full       [2]float64
	named      [7][2]float64
	view       bool
	timelineLo float64
	timelineHi float64
}

const tlEps = 1e-9

// ranges computes the timeline's positions, or false when it is inactive: its
// range is empty (Scroll-driven Animations 1 sections 2.1 and 3.2).
func (e *animEngine) ranges(an *animNode, x *effect, src tlSource) (tlRanges, bool) {
	var r tlRanges
	ax, ok := e.axisOf(src.scroller, src.axis)
	if !ok {
		return r, false
	}
	r.cur = ax.pos
	if src.subject == NoNode {
		if ax.length <= tlEps {
			return r, false
		}
		r.full = [2]float64{0, ax.length}
		r.timelineLo, r.timelineHi = 0, ax.length
		return r, true
	}
	p := e.p
	var fr *fragRect
	if frs := p.fragIndex(); int(src.subject) < len(frs) {
		for i := range frs[src.subject] {
			if !frs[src.subject][i].text {
				fr = &frs[src.subject][i]
				break
			}
		}
	}
	if fr == nil {
		return r, false
	}
	var s0, ln float64
	if ax.horiz {
		s0, ln = fr.r.X-ax.orgX, fr.r.W
		if ax.flipped {
			s0 = ax.port - (s0 + ln)
		}
	} else {
		s0, ln = fr.r.Y-ax.orgY, fr.r.H
	}
	s1 := s0 + ln
	var a, b float64
	inset := func(i int) float64 {
		in := src.inset[i]
		if in.auto {
			// auto reads the scroller's scroll-padding on that side.
			pt, pr, pb, pl := p.scrollEdges(src.scroller, "scroll-padding", ax.port)
			st, en := pt, pb
			if ax.horiz {
				st, en = pl, pr
				if ax.flipped {
					st, en = pr, pl
				}
			}
			if i == 0 {
				return st
			}
			return en
		}
		return in.v.px + float64(in.v.pct*ax.port)/100
	}
	a, b = inset(0), inset(1)
	cs, ce := s0-(ax.port-b), s1-a
	if math.Abs(ce-cs) <= tlEps {
		return r, false
	}
	cLo, cHi := math.Min(s0-a, s1-(ax.port-b)), math.Max(s0-a, s1-(ax.port-b))
	r.view = true
	r.full = [2]float64{cs, ce}
	r.timelineLo, r.timelineHi = cs, ce
	r.named[rnCover] = [2]float64{cs, ce}
	r.named[rnContain] = [2]float64{cLo, cHi}
	r.named[rnEntry] = [2]float64{cs, cLo}
	r.named[rnExit] = [2]float64{cHi, ce}
	r.named[rnEntryCrossing] = [2]float64{cs, s1 - (ax.port - b)}
	r.named[rnExitCrossing] = [2]float64{s0 - a, ce}
	return r, true
}

// at is the scroll position a range bound stands for; end says which side of
// a bare range name or normal it takes.
func (r *tlRanges) at(b rangeBound, end bool) float64 {
	switch {
	case b.normal:
		if end {
			return r.full[1]
		}
		return r.full[0]
	case b.name == rnNone || !r.view:
		// A position along the whole range; a name on a scroll timeline has
		// nothing to name, so the whole range stands.
		lo, hi := r.full[0], r.full[1]
		if !b.hasV {
			if end {
				return hi
			}
			return lo
		}
		return lo + float64(b.v.pct*(hi-lo))/100 + b.v.px
	}
	nr := r.named[b.name]
	if !b.hasV {
		if end {
			return nr[1]
		}
		return nr[0]
	}
	return nr[0] + float64(b.v.pct*(nr[1]-nr[0]))/100 + b.v.px
}

// timelineTime computes the effect's local time from the page's scroll
// positions, and whether the timeline applies at all.
func (e *animEngine) timelineTime(an *animNode, x *effect) (float64, bool, bool) {
	tl := x.tl
	if tl.spec.kind == tlNone || tl.spec.kind == tlAuto {
		return 0, false, false
	}
	src, ok := e.resolveTimeline(an, x)
	if !ok {
		if tl.spec.kind == tlNamed {
			if _, found := e.p.lookupTimeline(an.id, tl.spec.name, x.ctx.u); !found {
				tl.doc = true
				if tl.autoDur {
					return 2 * tl.total, true, false
				}
				return 0, true, false
			}
		}
		tl.doc = false
		return 0, false, false
	}
	tl.doc = false
	r, ok := e.ranges(an, x, src)
	if !ok {
		return 0, false, false
	}
	s, en := r.at(tl.start, false), r.at(tl.end, true)
	var prog float64
	switch {
	case en-s > tlEps:
		prog = (r.cur - s) / (en - s)
	case r.cur < s:
		prog = -1
	default:
		prog = 2
	}
	closed := math.Abs(en-r.timelineHi) <= tlEps*math.Max(1, math.Abs(en))
	return float64(prog * tl.total), true, closed
}

// refreshTimelines brings every scroll-driven effect to the page's scroll
// positions, queues the events the phase changes cause, and reports whether
// any effect's time changed (the elements are then marked to be styled
// again).
func (e *animEngine) refreshTimelines() bool {
	if !e.tlAny {
		return false
	}
	p := e.p
	now := p.Time()
	changed := false
	for _, an := range e.list {
		if len(an.anims) == 0 || !p.tree.valid(an.id) || an.hidden {
			continue
		}
		for _, x := range an.anims {
			if x.tl == nil || x.removed || x.paused {
				continue
			}
			t, act, closed := e.timelineTime(an, x)
			if t == x.tl.t && act == x.tl.active && closed == x.tl.closed {
				continue
			}
			x.tl.t, x.tl.active, x.tl.closed = t, act, closed
			x.step(now, an.id, &e.events)
			an.stale, an.listStale = true, true
			changed = true
		}
	}
	e.tlGen, e.tlLayouts = p.scrollGen, p.layouts
	return changed
}

// settleTimelines runs after a layout pass: it reports whether the scroll
// positions or the geometry changed what a scroll-driven animation shows, so
// the page must be styled and laid out once more.
func (p *Page) settleTimelines() bool {
	e := p.anim
	if e == nil || !e.tlAny {
		return false
	}
	if e.tlGen == p.scrollGen && e.tlLayouts == p.layouts && !e.tlDirty {
		return false
	}
	e.tlDirty = false
	return e.refreshTimelines()
}

// bindTimeline gives a new effect the timeline and range its animation
// properties name, for the animation at index i of the lists.
func (e *animEngine) bindTimeline(x *effect, cs *onehtml.ComputedStyle, i int, ctx animCtx) {
	spec := parseTimeline(animListAt(csList(cs, "animation-timeline"), i, "auto"), ctx.u)
	if spec.kind == tlAuto || spec.kind == tlNone {
		// No timeline behaves as the document timeline, which with an auto
		// duration ends the animation at once.
		return
	}
	tl := &tlBinding{spec: spec, autoDur: x.dur <= 0}
	start := parseRangeBound(animListAt(csList(cs, "animation-range-start"), i, "normal"), ctx.u)
	end := parseRangeBound(animListAt(csList(cs, "animation-range-end"), i, "normal"), ctx.u)
	if start.normal && end.normal {
		// The cascade leaves the animation-range shorthand unexpanded; it
		// counts when neither longhand was written.
		if sh := animListAt(csList(cs, "animation-range"), i, "normal"); asciiLower(sh) != "normal" {
			start, end = parseRangePair(sh, ctx.u)
		}
	}
	tl.start, tl.end = start, end
	// Timing is scaled onto the range: an auto duration takes the whole range
	// (Scroll-driven Animations 1 section 4.1, CSS Animations 2 section 3.3).
	if x.dur <= 0 {
		x.delay = 0
		x.dur = 1000
		if x.iters > 0 && !math.IsInf(x.iters, 1) {
			x.dur = 1000 / x.iters
		}
	}
	iters := x.iters
	if math.IsInf(iters, 1) || iters <= 0 {
		iters = 1
	}
	tl.total = x.delay + float64(x.dur*iters)
	x.tl = tl
	e.tlAny, e.tlDirty = true, true
}

// animScrollEvents delivers the events that scroll-driven animations queued
// while the page was laid out, once the layout is over.
func (p *Page) animScrollEvents() {
	if p.anim != nil && len(p.anim.events) > 0 && !p.inLayout {
		p.anim.flush()
	}
}
