package onerender

import (
	"math"
	"slices"
	"sort"

	"recursiveai.org/go/onehtml"
)

// Scroll controls at work (CSS Overflow 5 section 3). The boxes of scroll
// buttons and scroll markers are made by scrollbutton.go and scrollmarker.go;
// this file keeps what depends on the scroll position: which buttons cannot
// scroll their container (:disabled, section 3.2), which marker of each group
// is the active one (:target-current, section 3.1.5), and what activating a
// button or a marker does (sections 3.1.6 and 3.2). The cascade learns both
// states through the style context, and the elements concerned restyle when
// they change.

// scrollBtnKey names one scroll button: its owner and its index in
// scrollButtonDirs.
type scrollBtnKey struct {
	owner NodeID
	dir   int
}

// scrollActive is a scroll container's current scroll target (CSS Overflow 5
// section 2.1): the element a marker last scrolled to, kept only while the
// container stays at the offsets that scroll left it at.
type scrollActive struct {
	target NodeID
	x, y   float64
}

type scrollUIState struct {
	gen      uint64
	layouts  int
	dirty    bool
	disabled []scrollBtnKey
	current  []NodeID // elements whose marker is the active one, in group order
	markers  []NodeID // the active markers themselves, one per group
	active   map[NodeID]scrollActive
	// colCur is the current column of each container with column markers
	// (-1 for none), colActive the one a marker activation chose.
	colCur    map[NodeID]int
	colActive map[NodeID]colActive
}

// scrollUIEps is the distance below which two scroll positions are the same.
const scrollUIEps = 0.01

// settleScrollUI runs after a layout pass: it works out the scroll button and
// scroll marker states from the layout and the scroll offsets and, when they
// changed, styles the page again. It reports whether the page needs another
// layout pass.
func (p *Page) settleScrollUI() bool {
	s := &p.scrollUI
	if p.doc == nil || p.styles == nil || len(p.buttonOwners) == 0 && len(p.scrollGroups) == 0 && len(p.targetGroups) == 0 {
		if len(s.disabled) == 0 && len(s.current) == 0 {
			return false
		}
		// The last button or group is gone: its states go with it.
		s.disabled, s.current, s.markers = nil, nil, nil
		return p.restyleScrollUI(nil, nil, nil, nil)
	}
	if !s.dirty && s.gen == p.scrollGen && s.layouts == p.layouts {
		return false
	}
	s.dirty, s.gen, s.layouts = false, p.scrollGen, p.layouts
	disabled := p.computeDisabledButtons()
	current, markers := p.computeActiveMarkers()
	current = append(current, p.computeActiveLinks()...)
	columns := p.settleColumnMarkers()
	sameD := len(disabled) == len(s.disabled)
	for i := 0; sameD && i < len(disabled); i++ {
		sameD = disabled[i] == s.disabled[i]
	}
	sameC := len(current) == len(s.current)
	for i := 0; sameC && i < len(current); i++ {
		sameC = current[i] == s.current[i]
	}
	s.markers = markers
	if sameD && sameC {
		return columns
	}
	oldD, oldC := s.disabled, s.current
	s.disabled, s.current = disabled, current
	return p.restyleScrollUI(oldD, disabled, oldC, current) || columns
}

// restyleScrollUI styles the elements whose scroll button or target-current
// state changed, and reports whether that left the page needing a layout.
func (p *Page) restyleScrollUI(oldD, newD []scrollBtnKey, oldC, newC []NodeID) bool {
	ns := p.styles.WithContext(p.styleContext(), p.styleOpts...)
	if ns == nil {
		return false
	}
	p.styles = ns
	extra := map[int]bool{}
	mark := func(id NodeID) {
		if n := p.DOMNode(id); n.Valid() {
			extra[n.Index()] = true
		}
	}
	for _, k := range symDiffButtons(oldD, newD) {
		mark(k.owner)
	}
	for _, id := range symDiffNodes(oldC, newC) {
		mark(id)
	}
	// Only the owner of a button and the element of a marker see these states,
	// so only they are styled again.
	p.restyleChangedIn(false, extra, true)
	return p.tree.dirty
}

func symDiffButtons(a, b []scrollBtnKey) []scrollBtnKey {
	in := map[scrollBtnKey]int{}
	for _, k := range a {
		in[k]++
	}
	for _, k := range b {
		in[k]--
	}
	var out []scrollBtnKey
	for _, k := range a {
		if in[k] != 0 {
			out = append(out, k)
		}
	}
	for _, k := range b {
		if in[k] != 0 {
			out = append(out, k)
		}
	}
	return out
}

func symDiffNodes(a, b []NodeID) []NodeID {
	in := map[NodeID]int{}
	for _, k := range a {
		in[k]++
	}
	for _, k := range b {
		in[k]--
	}
	var out []NodeID
	for _, k := range a {
		if in[k] != 0 {
			out = append(out, k)
		}
	}
	for _, k := range b {
		if in[k] != 0 {
			out = append(out, k)
		}
	}
	return out
}

// styleScrollUI adds the scroll button and target-current states to a style
// context.
func (p *Page) styleScrollUI(ctx *onehtml.StyleContext) {
	s := &p.scrollUI
	for _, k := range s.disabled {
		if n := p.DOMNode(k.owner); n.Valid() {
			l := styleLists(ctx)
			l.DisabledScrollButtons = append(l.DisabledScrollButtons, onehtml.ScrollButton{Element: n, Direction: scrollButtonDirs[k.dir]})
		}
	}
	for _, id := range s.current {
		if n := p.DOMNode(id); n.Valid() {
			l := styleLists(ctx)
			l.TargetCurrent = append(l.TargetCurrent, n)
		}
	}
}

// scrollButtonDisabled reports whether the scroll button at index dir of
// owner cannot scroll its container.
func (p *Page) scrollButtonDisabled(owner NodeID, dir int) bool {
	for _, k := range p.scrollUI.disabled {
		if k.owner == owner && k.dir == dir {
			return true
		}
	}
	return false
}

// physicalScrollDir says which way a flow-relative direction (an index into
// scrollButtonDirs: block-start, inline-start, inline-end, block-end) scrolls
// in physical terms: along the x axis or not, and toward smaller offsets or
// not (CSS Writing Modes 4 section 6).
func physicalScrollDir(wm WritingMode, rtl bool, dir int) (horizontal, toSmaller bool) {
	block := dir == 0 || dir == 3
	start := dir == 0 || dir == 1
	switch wm.flow() {
	case flowHorizontal:
		if block {
			return false, start
		}
		return true, start != rtl
	case flowVRL:
		if block {
			return true, !start
		}
		return false, start != rtl
	case flowVLR:
		if block {
			return true, start
		}
		return false, start != rtl
	default: // sideways-lr: lines run upward
		if block {
			return true, start
		}
		return false, start == rtl
	}
}

// computeDisabledButtons lists the scroll buttons whose container cannot
// scroll in their direction, in owner and direction order.
func (p *Page) computeDisabledButtons() []scrollBtnKey {
	t := p.tree
	var out []scrollBtnKey
	owners := append([]NodeID(nil), p.buttonOwners...)
	sort.Slice(owners, func(i, j int) bool { return owners[i] < owners[j] })
	for _, o := range owners {
		if !t.valid(o) {
			continue
		}
		st := t.nodes[o].style
		f := p.boxFragment(o)
		for dir := 0; dir < 4; dir++ {
			if b := t.nodes[o].cd().psb[dir]; b == NoNode || !t.valid(b) {
				continue
			}
			can := false
			if f != nil && f.scr != nil && st != nil {
				sd := f.scr
				x, y := p.scrollOf(o, sd)
				horiz, small := physicalScrollDir(st.WritingMode, st.Direction == DirectionRTL, dir)
				switch {
				case horiz && small:
					can = x > sd.loX+scrollUIEps
				case horiz:
					can = x < sd.hiX-scrollUIEps
				case small:
					can = y > sd.loY+scrollUIEps
				default:
					can = y < sd.hiY-scrollUIEps
				}
			}
			if !can {
				out = append(out, scrollBtnKey{o, dir})
			}
		}
	}
	return out
}

// computeActiveMarkers finds the active marker of every scroll marker group
// (CSS Overflow 5 section 3.1.5) and returns the elements and the markers.
func (p *Page) computeActiveMarkers() (elems, markers []NodeID) {
	t := p.tree
	groups := append([]NodeID(nil), p.scrollGroups...)
	sort.Slice(groups, func(i, j int) bool { return groups[i] < groups[j] })
	for _, g := range groups {
		if !t.valid(g) || t.nodes[g].pseudo != PseudoScrollMarkerGroup {
			continue
		}
		if m := p.activeMarker(g); m != NoNode {
			markers = append(markers, m)
			elems = append(elems, t.nodes[m].owner)
		}
	}
	return elems, markers
}

// activeMarker returns the marker of group g that matches :target-current, or
// NoNode when the group has none or its container does not scroll.
func (p *Page) activeMarker(g NodeID) NodeID {
	t := p.tree
	cont := t.nodes[g].owner
	if !t.valid(cont) {
		return NoNode
	}
	var ms, targets []NodeID
	for m := t.nodes[g].first; m != NoNode; m = t.nodes[m].next {
		if _, _, col := p.columnMarkerOf(m); col {
			continue // the columns have their own current marker
		}
		if t.nodes[m].pseudo == PseudoScrollMarker && t.valid(t.nodes[m].owner) {
			ms = append(ms, m)
			targets = append(targets, t.nodes[m].owner)
		}
	}
	if len(ms) == 0 {
		return NoNode
	}
	pick := func(target NodeID) NodeID {
		for i, tg := range targets {
			if tg == target {
				return ms[i]
			}
		}
		return NoNode
	}
	f := p.boxFragment(cont)
	if f == nil || f.scr == nil {
		return ms[0]
	}
	sd := f.scr
	ox, oy := p.scrollOf(cont, sd)
	// A marker the user activated stays current while nothing scrolled the
	// container since; the nearest target at or before it in tree order
	// stands in when it has no marker of its own.
	if a, ok := p.scrollUI.active[cont]; ok {
		if !t.valid(a.target) || math.Abs(a.x-ox) > scrollUIEps || math.Abs(a.y-oy) > scrollUIEps {
			delete(p.scrollUI.active, cont)
		} else {
			if m := pick(a.target); m != NoNode {
				return m
			}
			order := t.documentOrder(append(slices.Clone(targets), a.target))
			best, at := NoNode, []int(nil)
			for i, tg := range targets {
				if o := order[tg]; slices.Compare(o, order[a.target]) <= 0 && slices.Compare(o, at) > 0 {
					best, at = ms[i], o
				}
			}
			if best != NoNode {
				return best
			}
			return ms[0]
		}
	}
	i := p.currentTargetIndex(cont, targets)
	if i < 0 {
		return ms[0]
	}
	return ms[i]
}

// currentTargetIndex returns which of the targets, scrolled by container cont,
// is its current scroll target by position (CSS Overflow 5 section 3.1.5), or
// -1 when the container does not scroll or shows no box to judge by.
func (p *Page) currentTargetIndex(cont NodeID, targets []NodeID) int {
	t := p.tree
	f := p.boxFragment(cont)
	if f == nil || f.scr == nil {
		return -1
	}
	sd := f.scr
	cr, ok := p.BoundingClientRect(cont)
	if !ok {
		return -1
	}
	st := t.nodes[cont].style
	port := Rect{cr.X + sd.cx, cr.Y + sd.cy, sd.cw, sd.ch}
	rects := make([]Rect, len(targets))
	have := make([]bool, len(targets))
	for i, tg := range targets {
		rects[i], have[i] = p.BoundingClientRect(tg)
	}
	// Axes the container scrolls along; a container that scrolls neither way
	// has no scrolling to follow and keeps its first target.
	vertical := st != nil && st.WritingMode.Vertical()
	scrollsX, scrollsY := sd.hiX-sd.loX > scrollUIEps, sd.hiY-sd.loY > scrollUIEps
	if !scrollsX && !scrollsY {
		return 0
	}
	primaryX := scrollsX && (vertical || !scrollsY)
	blockX := vertical
	flip := st != nil && st.WritingMode.blocksLeftward()
	// pickCurrentTarget answers with the node it is given; hand it indexes.
	idx := make([]NodeID, len(targets))
	for i := range idx {
		idx[i] = NodeID(i + 1)
	}
	return int(pickCurrentTarget(idx, rects, have, port, scrollsX, scrollsY, primaryX, blockX, flip)) - 1
}

// pickCurrentTarget chooses the marker that matches :target-current: the first
// target in tree order of which at least half of the smaller of its own size
// and the scrollport shows along every axis the container scrolls; failing
// that the most visible one. Browsers' choice, observed in Chrome: it flips
// when half of an 80px target is left in a 100px port, which the position
// based selection of CSS Overflow 5 section 3.1.5 does not.
func pickCurrentTarget(ms []NodeID, rects []Rect, have []bool, port Rect, x, y, primaryX, blockX, flip bool) NodeID {
	shown := func(lo, size, plo, psize float64) (vis, need float64) {
		vis = math.Min(lo+size, plo+psize) - math.Max(lo, plo)
		if vis < 0 {
			vis = 0
		}
		return vis, math.Min(size, psize) / 2
	}
	best, bestVis, first := -1, -1.0, -1
	for i, r := range rects {
		if !have[i] {
			continue
		}
		vx, nx := shown(r.X, r.W, port.X, port.W)
		vy, ny := shown(r.Y, r.H, port.Y, port.H)
		enough := (!x || vx >= nx-scrollUIEps) && (!y || vy >= ny-scrollUIEps)
		if enough {
			if !(x && y) {
				return ms[i]
			}
			// A container that scrolls both ways selects along the block
			// axis first, then the inline axis (CSS Overflow 5 section
			// 3.1.5): the earliest target there, not the first in tree order.
			if first < 0 || scrollBefore(r, rects[first], blockX, flip) {
				first = i
			}
			continue
		}
		v := vy
		if primaryX {
			v = vx
		}
		if v > bestVis+scrollUIEps {
			best, bestVis = i, v
		}
	}
	if first >= 0 {
		return ms[first]
	}
	if best < 0 {
		return ms[0]
	}
	return ms[best]
}

// scrollBefore reports whether box a comes before b in scroll order: along the
// block axis (x for vertical writing, flipped when blocks run leftward), then
// along the inline axis.
func scrollBefore(a, b Rect, blockX, flip bool) bool {
	block := func(r Rect) float64 {
		if blockX {
			if flip {
				return -(r.X + r.W)
			}
			return r.X
		}
		return r.Y
	}
	inline := func(r Rect) float64 {
		if blockX {
			return r.Y
		}
		return r.X
	}
	if ba, bb := block(a), block(b); ba != bb {
		return ba < bb
	}
	return inline(a) < inline(b)
}

// isScrollPseudo reports whether id is a scroll button or a scroll marker.
func (p *Page) isScrollPseudo(id NodeID) bool {
	t := p.tree
	if !t.valid(id) {
		return false
	}
	ps := t.nodes[id].pseudo
	return ps.isScrollButton() || ps == PseudoScrollMarker
}

// scrollPseudoActivate runs the activation behaviour of a scroll button (one
// page toward its direction, as PageUp and PageDown scroll, CSS Overflow 5
// section 3.2) or a scroll marker (scroll to its element and make it the
// container's current scroll target, section 3.1.6).
func (p *Page) scrollPseudoActivate(id NodeID) {
	t := p.tree
	if !p.isScrollPseudo(id) {
		return
	}
	owner := t.nodes[id].owner
	if !t.valid(owner) {
		return
	}
	p.Layout()
	if ps := t.nodes[id].pseudo; ps.isScrollButton() {
		dir := int(ps - PseudoScrollButtonBlockStart)
		if p.scrollButtonDisabled(owner, dir) {
			return
		}
		f := p.boxFragment(owner)
		st := t.nodes[owner].style
		if f == nil || f.scr == nil || st == nil {
			return
		}
		sd := f.scr
		frac := p.in().opts.PageScrollFraction
		x, y := p.scrollOf(owner, sd)
		horiz, small := physicalScrollDir(st.WritingMode, st.Direction == DirectionRTL, dir)
		step := math.Floor(frac * sd.ch)
		if horiz {
			step = math.Floor(frac * sd.cw)
		}
		if small {
			step = -step
		}
		if horiz {
			p.ScrollTo(owner, x+step, math.NaN())
		} else {
			p.ScrollTo(owner, math.NaN(), y+step)
		}
		return
	}
	// A marker: its group's container scrolls to the marker's element.
	grp := t.nodes[id].parent
	if !t.valid(grp) || t.nodes[grp].pseudo != PseudoScrollMarkerGroup {
		return
	}
	if cont, i, ok := p.columnMarkerOf(id); ok {
		p.columnMarkerActivate(cont, i)
		return
	}
	cont := t.nodes[grp].owner
	p.scrollToFragment(owner)
	if f := p.boxFragment(cont); f != nil && f.scr != nil && t.valid(cont) {
		x, y := p.scrollOf(cont, f.scr)
		if p.scrollUI.active == nil {
			p.scrollUI.active = map[NodeID]scrollActive{}
		}
		p.scrollUI.active[cont] = scrollActive{owner, x, y}
	}
	p.scrollUI.dirty = true
	p.Layout()
}

// scrollNavKey handles the keys a focused scroll button or marker uses:
// Enter and Space activate it, and the arrow keys move between the markers of
// a group (the group is a focus group, CSS Overflow 5 section 3.1.4).
func (p *Page) scrollNavKey(k KeyInput) bool {
	id := p.in().focus
	if !p.isScrollPseudo(id) || k.Modifiers&(ModControl|ModAlt|ModMeta) != 0 {
		return false
	}
	t := p.tree
	switch k.Key {
	case "Enter", " ":
		p.userActivate(id)
		return true
	case "ArrowRight", "ArrowDown", "ArrowLeft", "ArrowUp":
		if t.nodes[id].pseudo != PseudoScrollMarker {
			return false
		}
		back := k.Key == "ArrowLeft" || k.Key == "ArrowUp"
		next := t.nodes[id].next
		if back {
			next = t.nodes[id].prev
		}
		for next != NoNode {
			if t.nodes[next].pseudo == PseudoScrollMarker && p.Focusable(next) {
				p.Focus(next, FocusOptions{FromKeyboard: true})
				break
			}
			if back {
				next = t.nodes[next].prev
			} else {
				next = t.nodes[next].next
			}
		}
		return true
	}
	return false
}

// hasScrollControls reports whether a scroll container has scroll buttons or a
// scroll marker group: such a container takes keyboard focus, after its
// buttons in sequential order (observed in Chrome, where every marker, each
// enabled button and the container are separate stops).
func (p *Page) hasScrollControls(id NodeID) bool {
	t := p.tree
	if !t.valid(id) || t.nodes[id].pseudo != PseudoNone {
		return false
	}
	n := &t.nodes[id]
	if n.cd().psg != NoNode && t.valid(n.cd().psg) {
		return true
	}
	for _, b := range n.cd().psb {
		if b != NoNode && t.valid(b) {
			return true
		}
	}
	return false
}
