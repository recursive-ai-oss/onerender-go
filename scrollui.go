package onerender

import (
	"math"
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
}

// scrollUIEps is the distance below which two scroll positions are the same.
const scrollUIEps = 0.01

// settleScrollUI runs after a layout pass: it works out the scroll button and
// scroll marker states from the layout and the scroll offsets and, when they
// changed, styles the page again. It reports whether the page needs another
// layout pass.
func (p *Page) settleScrollUI() bool {
	s := &p.scrollUI
	if p.doc == nil || p.styles == nil || len(p.buttonOwners) == 0 && len(p.scrollGroups) == 0 {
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
		return false
	}
	oldD, oldC := s.disabled, s.current
	s.disabled, s.current = disabled, current
	return p.restyleScrollUI(oldD, disabled, oldC, current)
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
	p.restyleChanged(false, extra)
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
			ctx.DisabledScrollButtons = append(ctx.DisabledScrollButtons, onehtml.ScrollButton{Element: n, Direction: scrollButtonDirs[k.dir]})
		}
	}
	for _, id := range s.current {
		if n := p.DOMNode(id); n.Valid() {
			ctx.TargetCurrent = append(ctx.TargetCurrent, n)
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
			if b := t.nodes[o].psb[dir]; b == NoNode || !t.valid(b) {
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
			best := NoNode
			for i, tg := range targets {
				if tg <= a.target {
					best = ms[i]
				}
			}
			if best != NoNode {
				return best
			}
			return ms[0]
		}
	}
	cr, ok := p.BoundingClientRect(cont)
	if !ok {
		return ms[0]
	}
	st := t.nodes[cont].style
	port := Rect{cr.X + sd.cx, cr.Y + sd.cy, sd.cw, sd.ch}
	// The offset that puts a target's start edge at the scrollport's start
	// edge, per axis: the target's scroll-into-view position.
	type pos struct{ x, y float64 }
	ps := make([]pos, len(targets))
	rtl := st != nil && st.Direction == DirectionRTL
	leftward := st != nil && st.WritingMode.blocksLeftward()
	for i, tg := range targets {
		er, ok := p.BoundingClientRect(tg)
		if !ok {
			ps[i] = pos{math.NaN(), math.NaN()}
			continue
		}
		mt, mr, mb, ml := p.scrollEdges(tg, "scroll-margin", 0)
		pt, pr, pb, pl := p.scrollEdges(cont, "scroll-padding", port.W)
		_, _ = mb, pb
		ps[i].y = oy + (er.Y - mt) - (port.Y + pt)
		if rtl != leftward {
			ps[i].x = ox + (er.X + er.W + mr) - (port.X + port.W - pr)
		} else {
			ps[i].x = ox + (er.X - ml) - (port.X + pl)
		}
	}
	cand := make([]int, 0, len(targets))
	for i := range targets {
		if !math.IsNaN(ps[i].y) {
			cand = append(cand, i)
		}
	}
	if len(cand) == 0 {
		return ms[0]
	}
	vertical := st != nil && st.WritingMode.Vertical()
	axes := [2]bool{vertical, !vertical} // true: the x axis; the block axis first
	for _, horiz := range axes {
		var (
			vals           = make([]float64, len(ps))
			position, size float64
			lo, hi         float64
		)
		for i := range ps {
			if horiz {
				vals[i] = ps[i].x
			} else {
				vals[i] = ps[i].y
			}
		}
		if horiz {
			position, size, lo, hi = ox, sd.cw, sd.loX, sd.hiX
		} else {
			position, size, lo, hi = oy, sd.ch, sd.loY, sd.hiY
		}
		// Positions are measured from the start of the scroll range.
		position -= lo
		for _, i := range cand {
			vals[i] -= lo
		}
		cand = selectScrollPosition(cand, vals, position, size, hi-lo)
		if len(cand) == 0 {
			return ms[0]
		}
	}
	return pick(targets[cand[0]])
}

// selectScrollPosition narrows cand, the targets still in the running, to those
// at the selected position along one axis: unreachable positions near the
// ends of the range are spread over the first and last eighth of the
// scrollport, then the target at or just before the scroll position wins
// (CSS Overflow 5 section 3.1.5).
func selectScrollPosition(cand []int, vals []float64, position, size, rng float64) []int {
	adj := make(map[int]float64, len(cand))
	for _, i := range cand {
		adj[i] = vals[i]
	}
	if rng > scrollUIEps {
		dist := math.Min(size/8, rng/2)
		var before, after []int
		minPos, maxPos := math.Inf(1), math.Inf(-1)
		for _, i := range cand {
			if vals[i] < dist {
				before = append(before, i)
				minPos = math.Min(minPos, vals[i])
			}
			if vals[i] > rng-dist {
				after = append(after, i)
				maxPos = math.Max(maxPos, vals[i])
			}
		}
		if dist-minPos > scrollUIEps {
			for _, i := range before {
				adj[i] = (vals[i] - minPos) / (dist - minPos) * dist
			}
		}
		if maxPos-(rng-dist) > scrollUIEps {
			for _, i := range after {
				adj[i] = (vals[i]-(rng-dist))/(maxPos-(rng-dist))*dist + (rng - dist)
			}
		}
	}
	ps := make([]float64, 0, len(cand))
	for _, i := range cand {
		ps = append(ps, adj[i])
	}
	sort.Float64s(ps)
	selected, found := ps[0], false
	for k, v := range ps {
		if k > 0 && v-ps[k-1] < scrollUIEps {
			continue // the same position as the one before
		}
		prev := math.Inf(-1)
		for j := k - 1; j >= 0; j-- {
			if ps[j] < v-scrollUIEps {
				prev = ps[j]
				break
			}
		}
		if v <= position+scrollUIEps || prev < position-size/2 && v < position+size/2 {
			selected, found = v, true
		}
	}
	if !found {
		selected = ps[0]
	}
	var out []int
	for _, i := range cand {
		if math.Abs(adj[i]-selected) < scrollUIEps {
			out = append(out, i)
		}
	}
	return out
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

// scrollMarkerIsStop reports whether a scroll marker is the tab stop of its
// group: the active marker, or the first when none is active (CSS Overflow 5
// section 3.1.4).
func (p *Page) scrollMarkerIsStop(id NodeID) bool {
	t := p.tree
	grp := t.nodes[id].parent
	if !t.valid(grp) {
		return false
	}
	for _, m := range p.scrollUI.markers {
		if t.valid(m) && t.nodes[m].parent == grp {
			return m == id
		}
	}
	for m := t.nodes[grp].first; m != NoNode; m = t.nodes[m].next {
		if t.nodes[m].pseudo == PseudoScrollMarker {
			return m == id
		}
	}
	return false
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
		p.Activate(id)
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
