package onerender

import (
	"math"
	"reflect"
	"sort"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onehtml/css"
)

// The animation engine: CSS Transitions 1 and CSS Animations 1 on the host's
// clock. It works on computed-value text (see anim_value.go), so one path
// serves every property; the values it computes become the typed style the
// layout reads, and a transform or opacity that is all an element animates is
// patched into the display list without restyle or layout (anim_comp.go).

type animEngine struct {
	p      *Page
	nodes  map[NodeID]*animNode
	list   []*animNode
	events []animEvent
	// lastTick is the page time of the step before the current one.
	lastTick float64
	// holds counts the scroll-driven effects waiting for the next frame.
	holds int
	// prevStyles and prevDoc are the style and document the page had before the
	// update being synchronised: the before-change style of CSS Transitions 1
	// section 3.
	prevStyles *onehtml.Styles
	prevDoc    *onehtml.Document
	custom     map[string]string // registered custom properties by interpolation proxy
	all        []string          // animatable property names, sorted
	allDisc    []string
	busy       int // effects that are still running, at the last tick
	// tlAny is set once an animation has a scroll or view timeline; tlGen and
	// tlLayouts are the scroll generation and layout count the timelines were
	// last read at, and tlDirty asks for a read anyway.
	tlAny     bool
	tlGen     uint64
	padCache  scrollPadCache
	txtBuf    []byte
	tlLayouts int
	tlDirty   bool
	// What the last Paint saw, for PatchAnimations.
	painted      bool
	paintLayouts int
	paintScroll  uint64
}

type animNode struct {
	id    NodeID
	cs    *onehtml.ComputedStyle
	base  *Style
	base0 *Style
	trans []*effect
	anims []*effect
	// scripts are the effects of script animations on the element, in
	// creation order (anim_script.go).
	scripts []*effect
	stale   bool
	// listStale is set when the display list no longer shows the element at
	// the page time (stale is the same for the typed style).
	listStale bool
	// instOK is set while the style in the tree is the base style with at
	// most transform and opacity changed (what the compositor path edits in
	// place).
	instOK bool
	// hidden is set while the element has display: none.
	hidden bool
	// wasUnder is set while an ancestor has display: none, so the element
	// has no box and no before-change style; it starts from its starting
	// style when the ancestor shows (CSS Transitions 2 section 3.3).
	wasUnder bool
	comp     *compNode
	// pseudo is the name ("before" or "after") when the node is a generated
	// pseudo-element; its transitions follow the owner's DOM node.
	pseudo string
	// varText holds the declarations that read custom properties, once
	// found (varDone).
	varText map[string]string
	varDone bool
	// inhVals, inhNames and inhKids are the animated values of inherited
	// properties that descendants take, and the descendants that hold them
	// (anim_inherit.go).
	inhVals  map[string]string
	inhNames []string
	inhKids  map[NodeID]*inhState
}

func newAnimEngine(p *Page) *animEngine {
	e := &animEngine{p: p, nodes: map[NodeID]*animNode{}}
	for k := range valKinds {
		e.all = append(e.all, k)
	}
	sort.Strings(e.all)
	e.allDisc = append(append([]string{}, e.all...), discreteProps...)
	sort.Strings(e.allDisc)
	return e
}

// idle reports whether the engine holds nothing that moves with the clock: no
// element has an animation or transition, and no scroll or view timeline
// waits. A page whose engine is idle paints as one without an engine.
func (e *animEngine) idle() bool {
	return e == nil || len(e.list) == 0 && e.holds == 0 && !e.tlAny && e.busy == 0 && len(e.events) == 0
}

func (p *Page) animEng() *animEngine {
	if p.anim == nil {
		p.anim = newAnimEngine(p)
	}
	return p.anim
}

func (e *animEngine) add(id NodeID) *animNode {
	an := &animNode{id: id}
	e.nodes[id] = an
	e.list = append(e.list, an)
	return an
}

// drop forgets an element's animation state without events, for a node slot
// that a new element takes over.
func (e *animEngine) drop(an *animNode) {
	delete(e.nodes, an.id)
	for i, o := range e.list {
		if o == an {
			e.list = append(e.list[:i], e.list[i+1:]...)
			break
		}
	}
	e.tlDirty = true
}

func csList(cs *onehtml.ComputedStyle, name string) []string {
	v := trimSpace(cs.Get(name))
	if v == "" {
		return nil
	}
	return animSplit(v, ',')
}

// animHasMotion is the quick test for whether an element's style can start a
// transition or animation at all.
func animHasMotion(cs *onehtml.ComputedStyle) bool {
	if n := cs.Get("animation-name"); n != "" && n != "none" {
		return true
	}
	if d := cs.Get("transition-duration"); d != "" && d != "0s" {
		return cs.Get("transition-property") != "none"
	}
	if d := cs.Get("transition-delay"); d != "" && d != "0s" {
		return cs.Get("transition-property") != "none"
	}
	return false
}

func (e *animEngine) ctxFor(id NodeID, base *Style, cs *onehtml.ComputedStyle) animCtx {
	p := e.p
	rfs := 16.0
	if root := p.tree.Style(p.tree.root); root != nil && id != p.tree.root {
		rfs = root.FontSize
	}
	u := unitCtx{fs: base.FontSize, rootFs: rfs, vw: p.opts.Width, vh: p.opts.Height}
	// ex, ch and lh depend on the element's font.
	if p.fonts != nil {
		m := p.fonts.resolve(base).metrics(base.FontSize)
		u.ex, u.ch = m.xHeight, m.zeroAdvance
		if base.LineHeightNormal {
			u.lh = m.ascent + m.descent + m.lineGap
		} else {
			u.lh = base.LineHeight
		}
	}
	if e.custom == nil {
		e.custom = customProxies(p.styles)
		if e.custom == nil {
			e.custom = map[string]string{}
		}
	}
	return animCtx{u: u, cur: cs.Get("color"), custom: e.custom}
}

// parentFont is the font size font-size keyframes resolve em against.
func (e *animEngine) parentFont(id NodeID) float64 {
	if par := e.p.tree.Parent(id); par != NoNode {
		if s := e.p.tree.Style(par); s != nil {
			return s.FontSize
		}
	}
	return 16
}

// baseText is a property's computed value in the form the engine mixes, for
// the given computed and typed style (without running effects).
func (e *animEngine) baseText(id NodeID, prop string, cs *onehtml.ComputedStyle, st *Style, c animCtx) string {
	pseudo := ""
	if nd := &e.p.tree.nodes[id]; nd.pseudo != PseudoNone {
		id, pseudo = nd.owner, pseudoTags[nd.pseudo][2:]
	}
	v, ok := e.p.resolvedValue(id, pseudo, prop, cs, st, false)
	if !ok {
		v = cs.Get(prop)
	}
	if prop == "caret-color" || prop == "accent-color" {
		if cs.Get(prop) == "auto" {
			// auto stays a keyword, also when inherited (it follows color).
			return "auto"
		}
	}
	if currentColorProps[prop] {
		// With nothing written, the computed value is the keyword, which
		// follows color as it animates (CSS Color 4 section 4.4).
		if src, ok := cs.Source(prop); ok && src.Initial {
			return "currentcolor"
		}
	}
	return normalizeValue(prop, v, c)
}

// ---- the hook the style synchronisation calls ----

// animStyle is called when the style of an element has been recomputed: it
// starts and cancels transitions against the style before the change, and
// brings animations in line with the new animation properties.
func (p *Page) animStyle(id NodeID, n onehtml.Node, cs *onehtml.ComputedStyle, st, oldSt *Style) {
	e := p.anim
	var an *animNode
	if e != nil {
		an = e.nodes[id]
		if an != nil && oldSt == nil {
			// A new element on the slot of a freed one starts afresh.
			e.drop(an)
			an = nil
		}
	}
	if an == nil && !animHasMotion(cs) {
		return
	}
	if e == nil {
		e = p.animEng()
	}
	if an == nil {
		an = e.add(id)
	}
	e.restyle(an, id, n, cs, st, oldSt)
	if oldSt != nil && (oldSt.Display == DisplayNone) != (st.Display == DisplayNone) {
		e.displayFlipped(id)
	}
}

// underHidden reports whether an ancestor of the node has display: none.
func (e *animEngine) underHidden(n onehtml.Node) bool {
	p := e.p
	for a, d := n.Parent(), 0; a.Valid() && d < 1<<16; a, d = a.Parent(), d+1 {
		idx := a.Index()
		if idx >= len(p.domNode) || p.domNode[idx] == NoNode {
			continue
		}
		if st := p.tree.nodes[p.domNode[idx]].style; st != nil && st.Display == DisplayNone {
			return true
		}
	}
	return false
}

// displayFlipped brings the animated descendants of an element whose display
// changed between none and a box in line: those below a hidden element lose
// their effects, and those below an element that was shown start from their
// starting style, as an element that was not rendered before does (CSS
// Transitions 2 section 3.3).
func (e *animEngine) displayFlipped(root NodeID) {
	t := e.p.tree
	stack := []NodeID{root}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for c := t.nodes[x].first; c != NoNode; c = t.nodes[c].next {
			stack = append(stack, c)
			an := e.nodes[c]
			if an == nil || an.pseudo != "" || an.cs == nil || an.base == nil || !t.valid(c) {
				continue
			}
			n := e.p.DOMNode(c)
			if !n.Valid() {
				continue
			}
			if e.underHidden(n) {
				e.restyleHidden(an)
				continue
			}
			if !an.wasUnder {
				continue
			}
			e.restyle(an, c, n, an.cs, t.nodes[c].style, an.base)
		}
	}
}

// restyleHidden drops the effects of an element with no box because an
// ancestor has display: none.
func (e *animEngine) restyleHidden(an *animNode) {
	now := e.p.Time()
	for _, a := range an.anims {
		e.cancel(an, a, now)
	}
	for _, x := range an.trans {
		e.cancel(an, x, now)
	}
	an.anims, an.trans = nil, nil
	an.wasUnder, an.hidden = true, true
	an.comp = nil
	an.stale, an.listStale = true, true
}

// animPseudoStyle is animStyle for the generated ::before or ::after box pid
// of the element owner (DOM node n): CSS Transitions 1 section 2 applies
// transitions and CSS Animations 1 section 3 keyframe animations to
// pseudo-elements as to elements.
func (p *Page) animPseudoStyle(pid NodeID, name string, n onehtml.Node, cs *onehtml.ComputedStyle, st, oldSt *Style) {
	e := p.anim
	var an *animNode
	if e != nil {
		an = e.nodes[pid]
	}
	if an == nil && !animHasMotion(cs) {
		return
	}
	if e == nil {
		e = p.animEng()
	}
	if an == nil {
		an = e.add(pid)
		an.pseudo = name
	}
	e.restyle(an, pid, n, cs, st, oldSt)
}

func (e *animEngine) restyle(an *animNode, id NodeID, n onehtml.Node, cs *onehtml.ComputedStyle, st, oldSt *Style) {
	p := e.p
	now := p.Time()
	prevBase := an.base
	if prevBase == nil {
		prevBase = oldSt
	}
	var prevCS *onehtml.ComputedStyle
	if an.cs != nil && an.base != nil {
		prevCS = an.cs
	} else if e.prevStyles != nil && oldSt != nil {
		if idx := p.nodeDOM; int(id) < len(idx) && idx[id] >= 0 && e.prevDoc != nil {
			if pn := e.prevDoc.NodeAt(int(idx[id])); pn.Valid() {
				prevCS = e.prevStyles.ComputedStyle(pn)
			}
		} else if an.pseudo != "" && e.prevDoc != nil {
			if owner := p.tree.nodes[id].owner; owner != NoNode && int(owner) < len(idx) && idx[owner] >= 0 {
				if pn := e.prevDoc.NodeAt(int(idx[owner])); pn.Valid() {
					prevCS = e.prevStyles.PseudoStyle(pn, an.pseudo)
				}
			}
		}
	}
	base := new(Style)
	*base = *st
	ctx := e.ctxFor(id, base, cs)
	pctx := ctx
	if prevBase != nil && prevCS != nil {
		pctx = e.ctxFor(id, prevBase, prevCS)
	}
	// The before-change value of a property: its previous computed value with
	// the effects that were running applied.
	// An element with no before-change style (new, or not rendered before)
	// starts from its starting style (CSS Transitions 2 section 3.3).
	var startCS *onehtml.ComputedStyle
	under := an.pseudo == "" && e.underHidden(n)
	wasHidden := an.wasUnder || prevCS != nil && prevBase != nil && prevBase.Display == DisplayNone && !an.keptShown()
	if !under && (prevCS == nil || wasHidden) {
		startCS = e.startingFor(an, id, n)
	}
	an.wasUnder = under
	beforeOf := func(prop string) (string, bool) {
		if startCS != nil && !(wasHidden && prop == "display") {
			// A starting style that gives the property its ordinary value
			// is no starting style for it.
			if sv := e.baseText(id, prop, startCS, base, ctx); sv != e.baseText(id, prop, cs, base, ctx) {
				return sv, true
			}
			return "", false
		}
		if prevCS == nil || prevBase == nil || wasHidden && startCS == nil {
			// An element that was not rendered has no before-change style.
			return "", false
		}
		v := e.baseText(id, prop, prevCS, prevBase, pctx)
		for _, t := range an.trans {
			if t.name == prop && !t.removed {
				if x, ok := t.valueAt(prop, now, pctx); ok {
					v = x
				}
			}
		}
		for _, a := range an.anims {
			if x, ok := a.valueAt(prop, now, pctx); ok && !a.removed {
				v = x
			}
		}
		return v, true
	}
	an.cs, an.base, an.base0 = cs, base, nil
	an.varText, an.varDone = nil, false
	an.instOK = true
	an.hidden = base.Display == DisplayNone
	if under && !an.hidden {
		// Below a hidden element nothing runs and nothing is observable.
		e.restyleHidden(an)
		an.wasUnder = true
		return
	}
	if an.hidden {
		// An element with no box runs no animation and starts no transition
		// but one of display, which keeps it shown until it ends (CSS
		// Transitions 2 section 4); nothing it does is observable as events.
		for _, a := range an.anims {
			e.cancel(an, a, now)
		}
		an.anims = nil
		e.reconcileTransitions(an, id, cs, base, ctx, now, beforeOf)
		shown := false
		for _, t := range an.trans {
			if t.name == "display" && !t.removed {
				shown = true
			}
		}
		if shown {
			// While a display transition keeps the box, the element's other
			// properties transition with it, so a box fades out before it
			// goes (CSS Transitions 2 section 4).
			an.hidden = false
			e.reconcileTransitions(an, id, cs, base, ctx, now, beforeOf)
		} else {
			var keep []*effect
			for _, t := range an.trans {
				if t.name == "display" {
					keep = append(keep, t)
				} else {
					e.cancel(an, t, now)
				}
			}
			an.trans = keep
		}
		an.comp = nil
		an.stale = true
		an.listStale = true
		return
	}
	e.reconcileAnims(an, id, n, cs, base, ctx, now)
	e.reconcileTransitions(an, id, cs, base, ctx, now, beforeOf)
	an.comp = nil
	an.stale = true
	an.listStale = true
}

// keptShown reports whether a running display transition keeps the box of an
// element with display: none, which makes it rendered still, so its
// before-change style is the one it shows (CSS Transitions 2 section 4).
func (an *animNode) keptShown() bool {
	for _, t := range an.trans {
		if t.name == "display" && !t.removed {
			return true
		}
	}
	return false
}

func (e *animEngine) cancel(an *animNode, x *effect, now float64) {
	if x.removed {
		return
	}
	x.removed = true
	if x.phase != phaseIdle {
		x.emit(&e.events, an.id, "cancel", x.elapsedSec(x.localTime(now)), now)
	}
}

// ---- animations ----

func parseIterCount(s string) float64 {
	s = asciiLower(trimSpace(s))
	if s == "infinite" {
		return math.Inf(1)
	}
	if v, ok := parseNum(s); ok && v >= 0 {
		return v
	}
	return 1
}

func parseDirection(s string) int {
	switch asciiLower(trimSpace(s)) {
	case "reverse":
		return dirReverse
	case "alternate":
		return dirAlternate
	case "alternate-reverse":
		return dirAlternateReverse
	}
	return dirNormal
}

func parseFill(s string) int {
	switch asciiLower(trimSpace(s)) {
	case "forwards":
		return fillForwards
	case "backwards":
		return fillBackwards
	case "both":
		return fillForwards | fillBackwards
	}
	return 0
}

func (e *animEngine) reconcileAnims(an *animNode, id NodeID, n onehtml.Node, cs *onehtml.ComputedStyle, base *Style, ctx animCtx, now float64) {
	p := e.p
	var rks []*onehtml.ResolvedKeyframes
	if cs.Get("animation-name") != "none" {
		if an.pseudo == "" {
			rks = p.styles.ResolveAnimations(n)
		} else {
			// The cascade resolves the animation list of elements; a
			// generated box looks its names up in the scope of its owner.
			for _, nm := range csList(cs, "animation-name") {
				var rk *onehtml.ResolvedKeyframes
				if nm != "none" {
					if r, ok := p.styles.ResolveKeyframes(n, nm); ok {
						rk = r
					}
				}
				rks = append(rks, rk)
			}
		}
	}
	durs, delays := csList(cs, "animation-duration"), csList(cs, "animation-delay-start")
	iters, dirs := csList(cs, "animation-iteration-count"), csList(cs, "animation-direction")
	fills, states := csList(cs, "animation-fill-mode"), csList(cs, "animation-play-state")
	timing := csList(cs, "animation-timing-function")
	var desired []*effect
	for i, rk := range rks {
		if rk == nil {
			continue
		}
		x := &effect{name: rk.Name, phase: phaseIdle, ctx: ctx}
		x.dur, _ = parseTimeMs(animListAt(durs, i, "0s"))
		x.delay, _ = parseTimeMs(animListAt(delays, i, "0s"))
		x.iters = parseIterCount(animListAt(iters, i, "1"))
		x.dir = parseDirection(animListAt(dirs, i, "normal"))
		x.fill = parseFill(animListAt(fills, i, "none"))
		x.paused = asciiLower(animListAt(states, i, "running")) == "paused"
		x.ease = Ease
		if en, ok := ParseEasing(animListAt(timing, i, "ease")); ok {
			x.ease = en
		}
		e.buildFrames(x, rk, id, cs, base, ctx)
		e.bindTimeline(x, cs, i, ctx)
		desired = append(desired, x)
	}
	used := make([]bool, len(an.anims))
	out := make([]*effect, 0, len(desired))
	for _, d := range desired {
		j := -1
		for k, old := range an.anims {
			if !used[k] && !old.removed && old.name == d.name {
				j = k
				break
			}
		}
		if j < 0 {
			d.start = now
			if d.paused {
				d.pausedAt = 0
			}
			out = append(out, d)
			continue
		}
		used[j] = true
		old := an.anims[j]
		old.delay, old.dur, old.iters, old.dir, old.fill = d.delay, d.dur, d.iters, d.dir, d.fill
		old.ease, old.props, old.frames, old.ctx = d.ease, d.props, d.frames, d.ctx
		if d.tl != nil && old.tl != nil {
			d.tl.t, d.tl.active, d.tl.closed = old.tl.t, old.tl.active, old.tl.closed
		}
		old.tl = d.tl
		switch {
		case d.paused && !old.paused:
			old.pausedAt, old.paused = now-old.start, true
		case !d.paused && old.paused:
			old.start, old.paused = now-old.pausedAt, false
			if d.tl != nil {
				old.tlHold = true
				e.holds++
			}
		}
		out = append(out, old)
	}
	for k, old := range an.anims {
		if !used[k] {
			e.cancel(an, old, now)
		}
	}
	an.anims = out
}

// buildFrames reads the keyframes of a resolved @keyframes rule into per
// property frame lists, with values in the form the engine mixes.
func (e *animEngine) buildFrames(x *effect, rk *onehtml.ResolvedKeyframes, id NodeID, cs *onehtml.ComputedStyle, base *Style, ctx animCtx) {
	x.frames = map[string][]kframe{}
	for _, k := range rk.Keyframes {
		en := x.ease
		if v, ok := ParseEasing(k.TimingFunction); ok {
			en = v
		}
		for _, v := range k.Values {
			if v.Invalid {
				continue
			}
			pn := v.Property
			if pn == "font-width" {
				// The cascade's name for font-stretch.
				pn = "font-stretch"
			}
			if pn == "contain" {
				// Containment is not animatable: it changes what the box is,
				// not how it looks (CSS Containment 2 lists no animation).
				continue
			}
			c := ctx
			if v.Property == "font-size" {
				c.u.fs = e.parentFont(id)
			}
			raw := trimSpace(v.Value)
			var val string
			if (k.Implicit || k.Offset == 0 || k.Offset == 1) && raw == cs.Get(v.Property) {
				// The underlying value of the element (CSS Animations 1
				// section 3.2).
				val = e.baseText(id, pn, cs, base, ctx)
			} else {
				val = normalizeValue(pn, raw, c)
			}
			x.frames[pn] = append(x.frames[pn], kframe{off: k.Offset, val: val, ease: en})
		}
	}
	e.rawFrames(x, rk, id, cs, base, ctx)
	e.unregisteredFrames(x, rk.Name, cs)
	for prop := range x.frames {
		// An important declaration of the element beats an animation (CSS
		// Cascade 5 section 6.1).
		if src, ok := cs.Source(prop); ok && src.Important {
			delete(x.frames, prop)
			continue
		}
		x.props = append(x.props, prop)
	}
	sort.Strings(x.props)
}

// ---- transitions ----

type transInfo struct {
	dur, delay float64
	ease       Easing
	discrete   bool
}

func (e *animEngine) expandProp(name string, add func(string), depth int) {
	if depth > 4 {
		return
	}
	if pr, ok := css.LookupProperty(name); ok && pr.IsShorthand() {
		for _, l := range pr.Longhands {
			e.expandProp(l, add, depth+1)
		}
		return
	}
	add(name)
}

// transTable reads transition-property and its companions into the property
// list (in order of first mention) and what each property transitions with
// (CSS Transitions 1 section 2: the last mention wins).
func (e *animEngine) transTable(cs *onehtml.ComputedStyle) ([]string, map[string]transInfo) {
	tp := csList(cs, "transition-property")
	if len(tp) == 0 || len(tp) == 1 && asciiLower(tp[0]) == "none" {
		return nil, nil
	}
	durs, delays := csList(cs, "transition-duration"), csList(cs, "transition-delay")
	timing, beh := csList(cs, "transition-timing-function"), csList(cs, "transition-behavior")
	info := map[string]transInfo{}
	var props []string
	for i, name := range tp {
		name = asciiLower(name)
		var inf transInfo
		inf.dur, _ = parseTimeMs(animListAt(durs, i, "0s"))
		inf.delay, _ = parseTimeMs(animListAt(delays, i, "0s"))
		inf.ease = Ease
		if en, ok := ParseEasing(animListAt(timing, i, "ease")); ok {
			inf.ease = en
		}
		inf.discrete = asciiLower(animListAt(beh, i, "normal")) == "allow-discrete"
		set := func(pr string) {
			if _, ok := info[pr]; !ok {
				props = append(props, pr)
			}
			info[pr] = inf
		}
		switch name {
		case "none":
		case "all":
			list := e.all
			if inf.discrete {
				list = e.allDisc
			}
			for _, pr := range list {
				set(pr)
			}
		default:
			e.expandProp(name, set, 0)
		}
		if len(props) > 2048 {
			break
		}
	}
	return props, info
}

func (e *animEngine) reconcileTransitions(an *animNode, id NodeID, cs *onehtml.ComputedStyle, base *Style, ctx animCtx, now float64, beforeOf func(string) (string, bool)) {
	props, info := e.transTable(cs)
	// The display and overlay transitions are decided before the rest: they
	// say whether the box stays, and browsers report them first (observed in
	// Chrome).
	props = displayFirst(props)
	// A transition whose property is no longer listed is cancelled.
	var keep []*effect
	for _, t := range an.trans {
		if t.removed {
			continue
		}
		if _, ok := info[t.name]; !ok {
			e.cancel(an, t, now)
			continue
		}
		keep = append(keep, t)
	}
	an.trans = keep
	if len(props) == 0 || e.p.lateStyle {
		return
	}
	for _, prop := range props {
		if an.hidden && prop != "display" {
			continue
		}
		inf := info[prop]
		after := e.baseText(id, prop, cs, base, ctx)
		// Animations are part of the after-change style.
		animated := false
		for _, a := range an.anims {
			if v, ok := a.valueAt(prop, now, ctx); ok {
				after, animated = v, true
			}
		}
		var running *effect
		for _, t := range an.trans {
			if t.name == prop && !t.removed {
				running = t
			}
		}
		if animated {
			// No transition starts on a property a CSS animation is applying,
			// and a running one is cancelled (CSS Transitions 1 section 3).
			if running != nil {
				e.cancel(an, running, now)
				an.trans = removeEffect(an.trans, running)
			}
			continue
		}
		if running != nil && running.to == after {
			continue
		}
		before, ok := beforeOf(prop)
		if !ok {
			continue
		}
		combined := math.Max(inf.dur, 0) + inf.delay
		can := func(from string) bool {
			if combined <= 0 || from == after {
				return false
			}
			return inf.discrete || canMix(prop, from, after, ctx)
		}
		if running == nil {
			if can(before) {
				e.startTransition(an, id, prop, before, after, before, 1, inf, ctx, now)
			}
			continue
		}
		cur, _ := running.valueAt(prop, now, ctx)
		e.cancel(an, running, now)
		an.trans = removeEffect(an.trans, running)
		if cur == after || !can(cur) {
			continue
		}
		revStart, factor := cur, 1.0
		if running.revStart == after {
			_, _, p, _ := running.progressAt(running.localTime(now))
			ph := running.phaseAt(running.localTime(now))
			eff := p
			switch ph {
			case phaseBefore:
				eff = 0
			case phaseAfter:
				eff = 1
			default:
				eff = running.ease.At(p, false)
			}
			factor = math.Max(0, math.Min(1, math.Abs(float64(eff*running.revFactor)+(1-running.revFactor))))
			revStart = running.to
		}
		e.startTransition(an, id, prop, cur, after, revStart, factor, inf, ctx, now)
	}
}

// displayFirst returns the properties with display and then overlay at the
// front, the others keeping their order.
func displayFirst(props []string) []string {
	out := make([]string, 0, len(props))
	for _, first := range [...]string{"display", "overlay"} {
		for _, p := range props {
			if p == first {
				out = append(out, p)
			}
		}
	}
	for _, p := range props {
		if p != "display" && p != "overlay" {
			out = append(out, p)
		}
	}
	return out
}

func removeEffect(l []*effect, x *effect) []*effect {
	for i, v := range l {
		if v == x {
			return append(l[:i:i], l[i+1:]...)
		}
	}
	return l
}

func (e *animEngine) startTransition(an *animNode, id NodeID, prop, from, to, revStart string, factor float64, inf transInfo, ctx animCtx, now float64) {
	dur, delay := inf.dur*factor, inf.delay
	if delay < 0 {
		delay *= factor
	}
	t := &effect{trans: true, name: prop, from: from, to: to, revStart: revStart, revFactor: factor,
		start: now, delay: delay, dur: dur, iters: 1, fill: fillBackwards, ease: inf.ease, ctx: ctx, phase: phaseIdle}
	an.trans = append(an.trans, t)
	t.emit(&e.events, id, "run", t.intervalStart(), now)
	t.step(now, id, &e.events)
}

// ---- time ----

// tick moves every effect to the page time and queues the events that
// causes. It allocates nothing when no event is due.
func (e *animEngine) tick(now float64) {
	busy := 0
	for _, an := range e.list {
		if !e.p.tree.valid(an.id) {
			continue
		}
		active := false
		e.displayExit(an, now)
		for _, t := range an.trans {
			t.step(now, an.id, &e.events)
			if t.ended {
				t.removed = true
				an.comp = nil
			} else {
				busy++
			}
			active = true
		}
		for _, a := range an.anims {
			was := a.phase
			a.step(now, an.id, &e.events)
			if a.phase != phaseAfter && a.phase != phaseBefore || a.phase != was {
				active = true
			}
			if (a.phase != phaseAfter) && !a.paused && a.tl == nil {
				busy++
			}
		}
		if len(an.trans) > 0 {
			k := an.trans[:0]
			for _, t := range an.trans {
				if !t.removed {
					k = append(k, t)
				}
			}
			an.trans = k
		}
		if active {
			an.stale = true
			an.listStale = true
		}
	}
	busy += e.p.scriptTick()
	e.busy = busy
	e.lastTick = now
}

// displayExit handles the end of a display transition that takes an element
// out of rendering. The element then has no box, so what still runs on it is
// cancelled, each at the elapsed time it last reached, the display transition
// itself at its duration plus half a millisecond; the display transition then
// runs, starts and ends in one go (observed in Chrome: cancel events for
// display and the other properties, then run, start and end of display).
func (e *animEngine) displayExit(an *animNode, now float64) {
	if an.base == nil || an.base.Display != DisplayNone || an.hidden && !an.keptShown() {
		return
	}
	var d *effect
	for _, t := range an.trans {
		if t.name == "display" && !t.removed && t.phase != phaseAfter && t.phaseAt(t.localTime(now)) == phaseAfter {
			d = t
		}
	}
	if d == nil {
		return
	}
	dur := d.activeDur() / 1000
	out := &e.events
	d.emit(out, an.id, "cancel", dur+0.0005, now)
	for _, t := range an.trans {
		if t == d || t.removed {
			continue
		}
		last := math.Min(e.lastTick, now)
		t.emit(out, an.id, "cancel", t.elapsedSec(last-t.start), now)
		t.removed, t.ended, t.phase = true, true, phaseAfter
	}
	d.emit(out, an.id, "run", 0, now)
	d.emit(out, an.id, "start", 0, now)
	d.emit(out, an.id, "end", dur, now)
	d.phase, d.ended, d.removed = phaseAfter, true, true
	an.comp = nil
}

// flush delivers the queued events through the page's event model.
func (e *animEngine) flush() {
	if len(e.events) == 0 {
		return
	}
	q := e.events
	e.events = nil
	for _, a := range q {
		if !e.p.tree.valid(a.node) {
			continue
		}
		if an := e.nodes[a.node]; an != nil && an.hidden && a.typ[len(a.typ)-6:] != "cancel" {
			continue
		}
		target, pseudo := a.node, ""
		if nd := &e.p.tree.nodes[a.node]; nd.pseudo != PseudoNone {
			target, pseudo = nd.owner, pseudoTags[nd.pseudo]
		}
		ev := &Event{Type: a.typ, Target: target, PseudoElement: pseudo, Bubbles: true, Time: a.time, Trusted: true, ElapsedTime: a.elapsed}
		if len(a.typ) > 10 && a.typ[:10] == "transition" {
			ev.PropertyName = a.name
		} else {
			ev.AnimationName = a.name
		}
		e.p.DispatchEvent(target, ev)
	}
}

// releaseHolds lets the scroll-driven effects that were set running again
// follow their timelines: a frame has come.
func (e *animEngine) releaseHolds() {
	if e.holds == 0 {
		return
	}
	e.holds = 0
	for _, an := range e.list {
		for _, x := range an.anims {
			if x.tlHold {
				x.tlHold = false
				e.tlDirty = true
			}
		}
	}
}

// animFrame marks the start of a frame: the scroll-driven animations that
// were set running again follow their timelines from here.
func (p *Page) animFrame() {
	if p.anim != nil {
		p.anim.releaseHolds()
	}
	p.flushAnimationEvents()
}

// animAdvance is what moving the clock does: step the effects and deliver
// events.
func (p *Page) animAdvance() {
	if p.anim == nil {
		return
	}
	p.anim.tick(p.Time())
	p.anim.flush()
	p.flushAnimationEvents()
}

// Animating reports whether a transition or animation is still running (not
// paused, not finished), so a host knows to keep advancing the clock.
func (p *Page) Animating() bool {
	return p.anim != nil && p.anim.busy > 0 || p.vt != nil && p.vtAnimating()
}

// ---- values on the typed style ----

// evalNode returns the animated value of every property that has one, at the
// page time.
func (e *animEngine) evalNode(an *animNode, now float64) map[string]string {
	e.refreshScripts(an)
	var props []string
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			props = append(props, p)
		}
	}
	for _, t := range an.trans {
		add(t.name)
	}
	for _, a := range an.anims {
		for _, p := range a.props {
			add(p)
		}
	}
	for _, a := range an.scripts {
		for _, p := range a.props {
			add(p)
		}
	}
	if len(props) == 0 {
		return nil
	}
	sort.Strings(props)
	out := map[string]string{}
	for _, p := range props {
		if v, ok := e.evalProp(an, p, now); ok {
			out[p] = v
		}
	}
	for _, p := range e.customDeps(an) {
		if _, has := out[p]; !has {
			if v, ok := e.customDep(an, p, now); ok {
				out[p] = v
			}
		}
	}
	return out
}

// evalProp applies transitions and then animations, in order, so a later
// effect of the same property wins (CSS Transitions 1 section 3).
func (e *animEngine) evalProp(an *animNode, prop string, now float64) (string, bool) {
	var val string
	got := false
	cur := ""
	if valKinds[prop] == vkColor && prop != "color" {
		// currentcolor follows the colour as it animates.
		cur, _ = e.evalProp(an, "color", now)
	}
	for _, t := range an.trans {
		if t.name == prop && !t.removed {
			c := t.ctx
			if cur != "" {
				c.cur = cur
			}
			if v, ok := t.valueAt(prop, now, c); ok {
				val, got = v, true
			}
		}
	}
	for _, a := range an.anims {
		if a.removed {
			continue
		}
		c := a.ctx
		if cur != "" {
			c.cur = cur
		}
		if v, ok := a.valueAt(prop, now, c); ok {
			val, got = v, true
		}
	}
	for _, a := range an.scripts {
		c := a.ctx
		if cur != "" {
			c.cur = cur
		}
		if v, ok := a.valueAt(prop, now, c); ok {
			val, got = v, true
		}
	}
	if !got && !isCustomName(prop) {
		if v, ok := e.customDep(an, prop, now); ok {
			return v, true
		}
	}
	if got && valKinds[prop] == vkColor && asciiLower(val) == "currentcolor" {
		c := an.base0ctxCur(e)
		if cur != "" {
			c = cur
		}
		val = c
	}
	return val, got
}

func (an *animNode) base0ctxCur(e *animEngine) string {
	if an.cs == nil {
		return "rgb(0, 0, 0)"
	}
	return an.cs.Get("color")
}

// animOverride is the value an effect gives a property of an element now.
func (p *Page) animOverride(id NodeID, name string) (string, bool) {
	if p.anim == nil {
		return "", false
	}
	an := p.anim.nodes[id]
	if an == nil || len(an.trans)+len(an.anims)+len(an.scripts) == 0 {
		return "", false
	}
	v, ok := p.anim.evalProp(an, name, p.Time())
	if !ok && currentColorProps[name] && an.cs != nil {
		// currentcolor follows the colour as it animates.
		if src, has := an.cs.Source(name); has && src.Initial {
			v, ok = p.anim.evalProp(an, "color", p.Time())
		}
	}
	if ok && len(name) > 12 && name[:7] == "border-" && name[len(name)-6:] == "-width" {
		// Border widths compute to whole device pixels (observed in browsers).
		if l, okl := parseLP(v, unitCtx{}); okl && l.pct == 0 {
			v = formatPx(snapBorder(l.px, p.opts.DevicePixelRatio))
		}
	}
	if parts, sh := shorthandParts[name]; sh && !ok {
		return p.anim.shorthandOverride(id, an, name, parts, p.Time())
	}
	if ok && (name == "transform-origin" || name == "perspective-origin") {
		// These resolve to px of the box.
		p.Layout()
		w, h := p.boxSizeOf(id)
		f := animSplit(v, ' ')
		for i := range f {
			if l, okl := parseLP(f[i], unitCtx{}); okl {
				ref := w
				if i == 1 {
					ref = h
				}
				f[i] = lp{px: l.px + float64(l.pct*ref)/100}.String()
			}
		}
		v = joinSpaceStrings(f)
	}
	if ok && name == "transform" {
		// The computed transform is the matrix of the list at the box.
		p.Layout()
		w, h := p.boxSizeOf(id)
		if m, okm := parseTransform4(v, w, h); okm {
			v = matrixText(m)
		}
	}
	return v, ok
}

// animSync brings the typed style of every animated element to the page
// time. Layout calls it first.
func (p *Page) animSync() {
	e := p.anim
	if e == nil {
		return
	}
	now := p.Time()
	for _, an := range e.list {
		if !p.tree.valid(an.id) {
			continue
		}
		if !an.stale {
			// A page sync may have styled the descendants anew.
			if len(an.inhKids) > 0 {
				e.inheritInto(an, an.inhVals)
			}
			continue
		}
		an.stale = false
		e.apply(an, now)
	}
}

// apply sets an element's style to its base style with the effects' values on
// top.
func (e *animEngine) apply(an *animNode, now float64) {
	if an.base == nil {
		return
	}
	if e.applyNumeric(an, now) {
		return
	}
	vals := e.evalNode(an, now)
	if e.applyCompositorOnly(an, vals) {
		return
	}
	if len(vals) == 0 {
		// The tree never holds the base style itself: the compositor path
		// changes the tree's style in place.
		d := new(Style)
		*d = *an.base
		e.installStyle(an, d)
		e.inheritInto(an, nil)
		return
	}
	e.installStyle(an, e.derive(an, vals))
	e.inheritInto(an, vals)
}

// derive makes the style that results from putting values over the base
// style: the typed fields they change are read from the computed text with
// the values substituted, and copied over the base style's.
func (e *animEngine) derive(an *animNode, vals map[string]string) *Style {
	dpr := e.p.opts.DevicePixelRatio
	if an.base0 == nil {
		an.base0 = NewStyle()
		parseComputedWith(an.base0, an.cs, sheetRelative(an.cs), dpr)
		// Both reads are scaled by the element's effective zoom so that only
		// the animated values differ between them.
		applyZoom(an.base0, an.base.effZoom(), dpr)
	}
	over := NewStyle()
	rel := sheetRelative(an.cs)
	parseComputedWith(over, an.cs, func(name string) string {
		if v, ok := vals[name]; ok {
			return v
		}
		return rel(name)
	}, dpr)
	applyZoom(over, an.base.effZoom(), dpr)
	d := new(Style)
	*d = *an.base
	e.p.animAnchor(d, an.cs, vals)
	dv, ov, bv := reflect.ValueOf(d).Elem(), reflect.ValueOf(over).Elem(), reflect.ValueOf(an.base0).Elem()
	for i := 0; i < dv.NumField(); i++ {
		if !dv.Field(i).CanSet() {
			continue
		}
		if !reflect.DeepEqual(ov.Field(i).Interface(), bv.Field(i).Interface()) {
			dv.Field(i).Set(ov.Field(i))
		}
	}
	// The offset path's spec is unexported, so the field walk cannot see it.
	if !reflect.DeepEqual(over.motion, an.base0.motion) {
		d.motion = over.motion
	}
	return d
}

// rawFrames adds the properties the resolved keyframes split into pieces the
// engine cannot mix back together (box-shadow's list of shadows) from the
// declarations as written in the rule.
func (e *animEngine) rawFrames(x *effect, rk *onehtml.ResolvedKeyframes, id NodeID, cs *onehtml.ComputedStyle, base *Style, ctx animCtx) {
	for p := range x.frames {
		if len(p) > 11 && p[:11] == "box-shadow-" {
			delete(x.frames, p)
		}
	}
	rule, ok := e.p.styles.KeyframesFor(e.p.DOMNode(id), rk.Name)
	if !ok {
		return
	}
	type fv struct {
		off float64
		val string
		en  Easing
	}
	var got []fv
	for _, b := range rule.Blocks {
		for _, d := range b.Declarations {
			if d.Property != "box-shadow" || d.UsesVar {
				continue
			}
			en := x.ease
			if v, ok := ParseEasing(b.TimingFunction); ok {
				en = v
			}
			replaced := false
			for i := range got {
				if got[i].off == b.Offset {
					got[i].val, got[i].en, replaced = d.Value, en, true
				}
			}
			if !replaced {
				got = append(got, fv{b.Offset, d.Value, en})
			}
		}
	}
	if len(got) == 0 {
		return
	}
	sort.SliceStable(got, func(i, j int) bool { return got[i].off < got[j].off })
	var fr []kframe
	for _, g := range got {
		fr = append(fr, kframe{off: g.off, val: normalizeValue("box-shadow", g.val, ctx), ease: g.en})
	}
	under := e.baseText(id, "box-shadow", cs, base, ctx)
	if fr[0].off != 0 {
		fr = append([]kframe{{off: 0, val: under, ease: x.ease}}, fr...)
	}
	if fr[len(fr)-1].off != 1 {
		fr = append(fr, kframe{off: 1, val: under, ease: x.ease})
	}
	x.frames["box-shadow"] = fr
}

// shorthandParts are shorthands whose animated values are those of their
// longhands.
var shorthandParts = map[string][]string{
	"background-position": {"background-position-x", "background-position-y"},
	"mask-position":       {"mask-position-x", "mask-position-y"},
	"white-space":         {"white-space-collapse", "text-wrap-mode"},
}

var whiteSpaceNames = map[[2]string]string{
	{"collapse", "wrap"}: "normal", {"collapse", "nowrap"}: "nowrap", {"preserve", "nowrap"}: "pre",
	{"preserve", "wrap"}: "pre-wrap", {"preserve-breaks", "wrap"}: "pre-line", {"break-spaces", "wrap"}: "break-spaces",
}

// shorthandOverride answers a shorthand from its longhands' running values.
func (e *animEngine) shorthandOverride(id NodeID, an *animNode, name string, parts []string, now float64) (string, bool) {
	vals := make([]string, len(parts))
	any := false
	for i, pt := range parts {
		if v, ok := e.evalProp(an, pt, now); ok {
			vals[i], any = v, true
		} else if v, ok := e.p.resolvedValue(id, "", pt, nil, nil, false); ok {
			vals[i] = v
		}
	}
	if !any {
		return "", false
	}
	if name == "white-space" {
		v, ok := whiteSpaceNames[[2]string{vals[0], vals[1]}]
		return v, ok
	}
	return vals[0] + " " + vals[1], true
}

// boxSizeOf is the border box of an element after the last layout.
func (p *Page) boxSizeOf(id NodeID) (w, h float64) {
	if int(id) < len(p.fragIndex()) && len(p.fragIndex()[id]) > 0 {
		return p.fragIndex()[id][0].r.W, p.fragIndex()[id][0].r.H
	}
	return 0, 0
}

func joinSpaceStrings(a []string) string { return joinSpace(a) }

// currentColorProps are the colour properties whose initial value is
// currentcolor.
var currentColorProps = map[string]bool{
	"border-top-color": true, "border-right-color": true, "border-bottom-color": true, "border-left-color": true,
	"outline-color": true, "text-decoration-color": true, "column-rule-color": true, "text-emphasis-color": true,
	"-webkit-text-stroke-color": true, "-webkit-text-fill-color": true,
}

// startingFor is the starting style of the element or, for a generated box,
// of the pseudo-element of its owner n.
func (e *animEngine) startingFor(an *animNode, id NodeID, n onehtml.Node) *onehtml.ComputedStyle {
	if an.pseudo != "" {
		if e.p.styles == nil {
			return nil
		}
		return e.p.styles.StartingPseudoStyle(n, an.pseudo)
	}
	return e.p.startingStyleOf(n)
}
