package onerender

import (
	"errors"
	"sort"
	"strings"

	"recursiveai.org/go/onehtml"
)

// Same-document view transitions (CSS View Transitions 1).
//
// StartViewTransition captures the elements that carry a view-transition-name,
// lets the host change the page, captures them again and then runs the
// transition on the host's clock: every captured name gets a group that moves
// and resizes from its old border box to its new one, holding an old and a new
// image that cross-fade. The ::view-transition tree has no DOM nodes; its
// boxes and animations are read through [Page.ResolvedValue] with the
// pseudo-element's name, such as "view-transition-group(hero)", on any
// element. Style sheets restyle the tree with rules whose selector ends in one
// of the ::view-transition pseudo-elements (animation-* properties and the
// static properties opacity, mix-blend-mode and isolation are read).

// ViewTransitionState is where a view transition is in its life.
type ViewTransitionState uint8

// The states of a view transition.
const (
	// ViewTransitionRunning means the animations of the transition are
	// playing on the page's clock.
	ViewTransitionRunning ViewTransitionState = iota
	// ViewTransitionFinished means the animations ended and the transition
	// tree is gone.
	ViewTransitionFinished
	// ViewTransitionSkipped means the transition never ran its animations, or
	// was cut short: Err says why when it was an error.
	ViewTransitionSkipped
)

// String returns "running", "finished" or "skipped".
func (s ViewTransitionState) String() string {
	switch s {
	case ViewTransitionRunning:
		return "running"
	case ViewTransitionFinished:
		return "finished"
	}
	return "skipped"
}

// Errors of view transitions; test with errors.Is.
var (
	// ErrViewTransitionDuplicateName reports two rendered elements with the
	// same view-transition-name in one state of the page (CSS View
	// Transitions 1 section 3.1: the transition is skipped).
	ErrViewTransitionDuplicateName = errors.New("onerender: two elements have the same view-transition-name")
	// ErrViewTransitionSkipped is the error of a transition skipped by the
	// host or replaced by a newer one.
	ErrViewTransitionSkipped = errors.New("onerender: view transition skipped")
)

// ViewTransitionOptions configures [Page.StartViewTransition]. The zero value
// is a transition with no types.
type ViewTransitionOptions struct {
	// Types are the transition's types, matched by the pseudo-class
	// :active-view-transition-type() in style rules (CSS View Transitions 2
	// section 2.2).
	Types []string
}

// A ViewTransition is one running or finished view transition of a page. It
// is not safe for concurrent use; it belongs to the page that made it.
type ViewTransition struct {
	p     *Page
	state ViewTransitionState
	err   error
	types []string
	start float64
	names []*vtName
	sheet []vtRule
}

type vtRect struct{ x, y, w, h float64 }

// vtName is one captured name: an old and a new state, either of which may
// be missing.
type vtName struct {
	name       string
	classes    []string
	old, new   *vtRect
	oldClasses []string
	// effects by pseudo-element kind: group, image-pair, old, new.
	eff [4][]*effect
	// decls are the static declarations the style sheets give each kind.
	decls [4]map[string]string
}

const (
	vtGroup = iota
	vtPair
	vtOld
	vtNew
)

const vtDefaultDur = 250 // ms, the user-agent style sheet's duration

// State returns where the transition is. A running transition finishes when
// the page's clock passes the end of its last animation.
func (vt *ViewTransition) State() ViewTransitionState {
	vt.p.vtAdvance()
	return vt.state
}

// Err returns why the transition was skipped: the error the update function
// returned, [ErrViewTransitionDuplicateName], or [ErrViewTransitionSkipped].
// It is nil for a transition that ran.
func (vt *ViewTransition) Err() error { return vt.err }

// Types returns the transition's types.
func (vt *ViewTransition) Types() []string { return append([]string(nil), vt.types...) }

// Names returns the view-transition-names the transition animates, root
// first and then in document order of the new state (old-only names last).
func (vt *ViewTransition) Names() []string {
	out := make([]string, len(vt.names))
	for i, n := range vt.names {
		out[i] = n.name
	}
	return out
}

// Skip ends the transition at once: the page shows its new state, as it does
// when a transition finishes. Skipping a finished transition does nothing.
func (vt *ViewTransition) Skip() {
	if vt.state == ViewTransitionRunning {
		vt.end(ViewTransitionSkipped, ErrViewTransitionSkipped)
	}
}

func (vt *ViewTransition) end(s ViewTransitionState, err error) {
	vt.state, vt.err = s, err
	vt.names = nil
	if vt.p.vt == vt {
		vt.p.vt = nil
	}
}

// ViewTransition returns the page's running view transition, or nil.
func (p *Page) ViewTransition() *ViewTransition {
	p.vtAdvance()
	return p.vt
}

// StartViewTransition runs update inside a view transition (CSS View
// Transitions 1 section 3.3). It lays the page out and captures every element
// with a view-transition-name, calls update, which changes the page the way
// the host changes it (for example [Page.Update]), captures again, and starts
// the animations at the page's current time. The page already shows its new
// state while they run.
//
// A transition that is skipped still calls update, as the specification
// requires, and the page ends up in its new state. update may be nil. The
// transition is skipped, with the error in [ViewTransition.Err], when update
// fails, when two elements share a name in either state, or when it is
// replaced by a newer transition. The root element takes the name "root"
// unless it names itself. It never returns nil.
func (p *Page) StartViewTransition(update func() error, opts ViewTransitionOptions) *ViewTransition {
	if prev := p.vt; prev != nil {
		prev.end(ViewTransitionSkipped, ErrViewTransitionSkipped)
	}
	vt := &ViewTransition{p: p, types: append([]string(nil), opts.Types...), start: p.Time()}
	old, oerr := p.vtCapture()
	if update != nil {
		if err := update(); err != nil {
			vt.state, vt.err = ViewTransitionSkipped, err
			return vt
		}
	}
	if oerr != nil {
		vt.state, vt.err = ViewTransitionSkipped, oerr
		return vt
	}
	cur, nerr := p.vtCapture()
	if nerr != nil {
		vt.state, vt.err = ViewTransitionSkipped, nerr
		return vt
	}
	vt.pair(old, cur)
	if len(vt.names) == 0 {
		vt.state = ViewTransitionSkipped
		return vt
	}
	vt.sheet = p.vtSheetRules()
	p.vt = vt
	vt.build()
	return vt
}

// vtCapt is the captured state of one name.
type vtCapt struct {
	name    string
	classes []string
	r       vtRect
}

// vtCapture lists the named elements of the page as it is laid out now, root
// first and then in tree order.
func (p *Page) vtCapture() ([]vtCapt, error) {
	p.Layout()
	var out []vtCapt
	seen := map[string]bool{}
	var dup error
	add := func(id NodeID, root bool) {
		cs := p.computedOf(id)
		if cs == nil {
			return
		}
		name := trimSpace(cs.Get("view-transition-name"))
		if name == "" || asciiLower(name) == "none" {
			if !root {
				return
			}
			name = "root"
		}
		if asciiLower(name) == "auto" || asciiLower(name) == "match-element" {
			// auto is the element's identity in the full specification; a name
			// from the element's identity is not supported here.
			return
		}
		st := p.tree.Style(id)
		if st == nil || st.Display == DisplayNone || st.Display == DisplayContents {
			return
		}
		var r vtRect
		if root {
			r = vtRect{0, 0, p.opts.Width, p.opts.Height}
		} else {
			b, ok := p.BoundingClientRect(id)
			if !ok {
				return
			}
			r = vtRect{b.X, b.Y, b.W, b.H}
		}
		if seen[name] {
			dup = ErrViewTransitionDuplicateName
			return
		}
		seen[name] = true
		var classes []string
		if c := trimSpace(cs.Get("view-transition-class")); c != "" && asciiLower(c) != "none" {
			classes = strings.Fields(c)
		}
		out = append(out, vtCapt{name: name, classes: classes, r: r})
	}
	if p.tree.root == NoNode {
		return nil, nil
	}
	add(p.tree.root, true)
	// Tree order with an explicit stack; the walk is bounded by the tree.
	stack := []NodeID{}
	push := func(id NodeID) {
		var kids []NodeID
		for c := p.tree.FirstChild(id); c != NoNode; c = p.tree.NextSibling(c) {
			kids = append(kids, c)
		}
		for i := len(kids) - 1; i >= 0; i-- {
			stack = append(stack, kids[i])
		}
	}
	push(p.tree.root)
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if p.tree.Kind(id) != NodeElement {
			continue
		}
		add(id, false)
		push(id)
	}
	return out, dup
}

// pair matches old and new captures by name into the transition's names, new
// state first.
func (vt *ViewTransition) pair(old, cur []vtCapt) {
	byName := map[string]*vtName{}
	for _, c := range cur {
		r := c.r
		n := &vtName{name: c.name, classes: c.classes, new: &r}
		byName[c.name] = n
		vt.names = append(vt.names, n)
	}
	for _, c := range old {
		r := c.r
		if n := byName[c.name]; n != nil {
			n.old, n.oldClasses = &r, c.classes
			continue
		}
		n := &vtName{name: c.name, classes: c.classes, old: &r, oldClasses: c.classes}
		vt.names = append(vt.names, n)
	}
}

// ---- style sheet rules ----

type vtRule struct {
	kind   int // vtGroup... or -1 for the ::view-transition root
	name   string
	all    bool // the name is *
	class  []string
	types  []string
	order  int
	weight int
	decls  string
}

// vtSheetRules reads the rules of the page's style sheets whose selector ends
// in a view transition pseudo-element.
func (p *Page) vtSheetRules() []vtRule {
	var texts []string
	if p.doc != nil {
		for n := range p.doc.Nodes() {
			if n.Kind() == onehtml.ElementNode && n.Name() == "style" {
				texts = append(texts, n.TextContent())
			}
		}
	}
	keys := make([]string, 0, len(p.fetched))
	for k, r := range p.fetched {
		if r.ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		texts = append(texts, string(p.fetched[k].data))
	}
	var out []vtRule
	for _, t := range texts {
		if !containsFold(t, "view-transition") {
			continue
		}
		out = scanVTRules(t, out)
	}
	return out
}

// scanVTRules appends the view transition rules of one sheet's text. Only
// top-level style rules are read; at-rule blocks are skipped whole.
func scanVTRules(css string, out []vtRule) []vtRule {
	i, n := 0, len(css)
	for i < n {
		// Skip whitespace and comments.
		for i < n {
			if css[i] == ' ' || css[i] == '\n' || css[i] == '\t' || css[i] == '\r' || css[i] == '\f' {
				i++
			} else if i+1 < n && css[i] == '/' && css[i+1] == '*' {
				j := i + 2
				for j+1 < n && !(css[j] == '*' && css[j+1] == '/') {
					j++
				}
				i = j + 2
			} else {
				break
			}
		}
		if i >= n {
			break
		}
		start := i
		for i < n && css[i] != '{' && css[i] != ';' {
			if css[i] == '"' || css[i] == '\'' {
				i = skipCSSString(css, i)
				continue
			}
			i++
		}
		if i >= n {
			break
		}
		if css[i] == ';' {
			i++
			continue
		}
		prelude := css[start:i]
		end := matchCSSBlock(css, i)
		body := css[i+1 : min(end, n)]
		i = min(end+1, n)
		if strings.HasPrefix(trimSpace(prelude), "@") {
			continue
		}
		for _, sel := range animSplit(prelude, ',') {
			if r, ok := parseVTSelector(sel); ok {
				r.decls = body
				r.order = len(out)
				out = append(out, r)
			}
		}
	}
	return out
}

// parseVTSelector reads "[:root | html] [:active-view-transition-type(..)]
// ::view-transition[-kind][(name.class)]".
func parseVTSelector(sel string) (vtRule, bool) {
	s := trimSpace(sel)
	r := vtRule{kind: -1}
	for {
		l := asciiLower(s)
		switch {
		case strings.HasPrefix(l, ":root"):
			s = s[5:]
			continue
		case strings.HasPrefix(l, "html"):
			s = s[4:]
			continue
		case strings.HasPrefix(l, ":active-view-transition-type("):
			j := strings.IndexByte(s, ')')
			if j < 0 {
				return r, false
			}
			for _, t := range strings.Split(s[len(":active-view-transition-type("):j], ",") {
				r.types = append(r.types, trimSpace(t))
			}
			r.weight += 10
			s = s[j+1:]
			continue
		case strings.HasPrefix(l, ":active-view-transition"):
			r.weight += 10
			s = s[len(":active-view-transition"):]
			continue
		}
		break
	}
	l := asciiLower(s)
	if !strings.HasPrefix(l, "::view-transition") {
		return r, false
	}
	s = s[len("::view-transition"):]
	l = asciiLower(s)
	for _, k := range []struct {
		suffix string
		kind   int
	}{{"-image-pair", vtPair}, {"-group", vtGroup}, {"-old", vtOld}, {"-new", vtNew}} {
		if strings.HasPrefix(l, k.suffix) {
			r.kind = k.kind
			s = s[len(k.suffix):]
			break
		}
	}
	if r.kind >= 0 {
		if !strings.HasPrefix(s, "(") || !strings.HasSuffix(s, ")") {
			return r, false
		}
		arg := trimSpace(s[1 : len(s)-1])
		parts := strings.Split(arg, ".")
		if parts[0] == "*" || parts[0] == "" {
			r.all = true
		} else {
			r.name = parts[0]
			r.weight += 100
		}
		for _, c := range parts[1:] {
			r.class = append(r.class, c)
			r.weight += 10
		}
		s = ""
	}
	return r, trimSpace(s) == ""
}

// matches reports whether the rule applies to the name's pseudo-element of
// kind k.
func (r *vtRule) matches(vt *ViewTransition, n *vtName, k int) bool {
	if r.kind != k {
		return false
	}
	if !r.all && r.name != n.name {
		return false
	}
	for _, c := range r.class {
		found := false
		for _, have := range n.classes {
			if have == c {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	if len(r.types) > 0 {
		ok := false
		for _, t := range r.types {
			for _, have := range vt.types {
				if t == have {
					ok = true
				}
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// authored collects the declarations of the rules that apply, lowest
// precedence first so later ones overwrite.
func (vt *ViewTransition) authored(n *vtName, k int) map[string]string {
	var rs []*vtRule
	for i := range vt.sheet {
		if vt.sheet[i].matches(vt, n, k) {
			rs = append(rs, &vt.sheet[i])
		}
	}
	if len(rs) == 0 {
		return nil
	}
	sort.SliceStable(rs, func(i, j int) bool {
		if rs[i].weight != rs[j].weight {
			return rs[i].weight < rs[j].weight
		}
		return rs[i].order < rs[j].order
	})
	out := map[string]string{}
	for _, r := range rs {
		for _, d := range splitDecls(r.decls) {
			c := strings.IndexByte(d, ':')
			if c <= 0 {
				continue
			}
			prop := asciiLower(trimSpace(d[:c]))
			val := trimSpace(strings.TrimSuffix(trimSpace(d[c+1:]), "!important"))
			if prop == "animation" {
				expandAnimationShorthand(val, out)
				continue
			}
			out[prop] = val
		}
	}
	return out
}

// expandAnimationShorthand reads the first animation of a shorthand value
// into longhands (CSS Animations 1 section 3.9).
func expandAnimationShorthand(v string, out map[string]string) {
	first := animSplit(v, ',')[0]
	out["animation-name"] = "none"
	times := 0
	for _, t := range animSplit(first, ' ') {
		l := asciiLower(t)
		if _, ok := parseTimeMs(l); ok && strings.HasSuffix(l, "s") {
			if times == 0 {
				out["animation-duration"] = t
			} else {
				out["animation-delay"] = t
			}
			times++
			continue
		}
		if _, ok := ParseEasing(t); ok {
			out["animation-timing-function"] = t
			continue
		}
		switch l {
		case "infinite":
			out["animation-iteration-count"] = l
		case "normal", "reverse", "alternate", "alternate-reverse":
			out["animation-direction"] = l
		case "none", "forwards", "backwards", "both":
			if l == "none" && out["animation-name"] == "none" {
				out["animation-name"] = "none"
			} else if l != "none" {
				out["animation-fill-mode"] = l
			}
		case "running", "paused":
			out["animation-play-state"] = l
		default:
			if _, ok := parseNum(l); ok {
				out["animation-iteration-count"] = l
			} else {
				out["animation-name"] = t
			}
		}
	}
}

// ---- building the animations ----

func vtMatrix(x, y float64) string {
	return "matrix(1, 0, 0, 1, " + fmtNum(x) + ", " + fmtNum(y) + ")"
}

// build makes the effects of every name: the user agent's defaults, or the
// animations the style sheets name instead.
func (vt *ViewTransition) build() {
	p := vt.p
	e := p.animEng()
	root := p.tree.root
	var cs *onehtml.ComputedStyle
	if n := p.DOMNode(root); n.Valid() && p.styles != nil {
		cs = p.styles.ComputedStyle(n)
	}
	var base *Style
	if st := p.tree.Style(root); st != nil {
		base = st
	} else {
		base = NewStyle()
	}
	ctx := animCtx{u: unitCtx{fs: base.FontSize, rootFs: base.FontSize, vw: p.opts.Width, vh: p.opts.Height}, cur: "rgb(0, 0, 0)"}
	if cs != nil {
		ctx = e.ctxFor(root, base, cs)
	}
	for _, n := range vt.names {
		for k := vtGroup; k <= vtNew; k++ {
			n.decls[k] = vt.authored(n, k)
			var x *effect
			d := n.decls[k]
			if name, ok := d["animation-name"]; ok {
				if asciiLower(name) != "none" {
					x = vt.authoredEffect(e, name, d, ctx, cs, base)
				}
			} else {
				x = vt.defaultEffect(n, k, d, ctx)
			}
			if x != nil {
				n.eff[k] = append(n.eff[k], x)
			}
		}
	}
}

func (vt *ViewTransition) timing(d map[string]string, x *effect) {
	x.dur, x.delay, x.iters, x.dir, x.fill = vtDefaultDur, 0, 1, dirNormal, fillBackwards|fillForwards
	x.ease = Ease
	if v, ok := d["animation-duration"]; ok {
		x.dur, _ = parseTimeMs(v)
	}
	if v, ok := d["animation-delay"]; ok {
		x.delay, _ = parseTimeMs(v)
	}
	if v, ok := d["animation-timing-function"]; ok {
		if en, ok := ParseEasing(v); ok {
			x.ease = en
		}
	}
	if v, ok := d["animation-iteration-count"]; ok {
		x.iters = parseIterCount(v)
	}
	if v, ok := d["animation-direction"]; ok {
		x.dir = parseDirection(v)
	}
	if v, ok := d["animation-fill-mode"]; ok {
		x.fill = parseFill(v)
	}
	x.start = vt.start
}

// defaultEffect is the user agent's animation of one pseudo-element (CSS View
// Transitions 1 section 3.6.1): the group moves and resizes, the old image
// fades out and the new one fades in.
func (vt *ViewTransition) defaultEffect(n *vtName, k int, d map[string]string, ctx animCtx) *effect {
	x := &effect{name: "-ua-view-transition", phase: phaseIdle, ctx: ctx, frames: map[string][]kframe{}}
	vt.timing(d, x)
	x.ease = Ease
	if v, ok := d["animation-timing-function"]; ok {
		if en, ok := ParseEasing(v); ok {
			x.ease = en
		}
	}
	switch k {
	case vtGroup:
		if n.old == nil || n.new == nil {
			return nil
		}
		o, w := n.old, n.new
		x.frames["transform"] = []kframe{{0, vtMatrix(o.x, o.y), x.ease}, {1, vtMatrix(w.x, w.y), x.ease}}
		x.frames["width"] = []kframe{{0, formatPx(o.w), x.ease}, {1, formatPx(w.w), x.ease}}
		x.frames["height"] = []kframe{{0, formatPx(o.h), x.ease}, {1, formatPx(w.h), x.ease}}
	case vtOld:
		if n.old == nil {
			return nil
		}
		x.frames["opacity"] = []kframe{{0, "1", x.ease}, {1, "0", x.ease}}
	case vtNew:
		if n.new == nil {
			return nil
		}
		x.frames["opacity"] = []kframe{{0, "0", x.ease}, {1, "1", x.ease}}
	default:
		return nil
	}
	for pr := range x.frames {
		x.props = append(x.props, pr)
	}
	sort.Strings(x.props)
	return x
}

// authoredEffect builds an effect from the @keyframes rule a style sheet names.
func (vt *ViewTransition) authoredEffect(e *animEngine, name string, d map[string]string, ctx animCtx, cs *onehtml.ComputedStyle, base *Style) *effect {
	p := vt.p
	if cs == nil {
		return nil
	}
	rk, ok := p.styles.ResolveKeyframes(p.DOMNode(p.tree.root), name)
	if !ok || rk == nil {
		return nil
	}
	x := &effect{name: name, phase: phaseIdle, ctx: ctx}
	vt.timing(d, x)
	if _, set := d["animation-fill-mode"]; !set {
		x.fill = 0
	}
	if _, set := d["animation-duration"]; !set {
		x.dur = 0
	}
	e.buildFrames(x, rk, p.tree.root, cs, base, ctx)
	// The keyframes carry the root element's timing function; the pseudo-
	// element's own animation-timing-function governs.
	for _, fr := range x.frames {
		for i := range fr {
			fr[i].ease = x.ease
		}
	}
	return x
}

// ---- time and values ----

// vtAdvance ends the transition once every animation has finished.
func (p *Page) vtAdvance() {
	vt := p.vt
	if vt == nil || vt.state != ViewTransitionRunning {
		return
	}
	now := p.Time()
	for _, n := range vt.names {
		for k := range n.eff {
			for _, x := range n.eff[k] {
				if x.phaseAt(x.localTime(now)) != phaseAfter {
					return
				}
			}
		}
	}
	vt.end(ViewTransitionFinished, nil)
}

// vtBox is the box of a pseudo-element at the page time.
func (vt *ViewTransition) value(n *vtName, k int, prop string) (string, bool) {
	p := vt.p
	now := p.Time()
	if k == vtOld && n.old == nil || k == vtNew && n.new == nil {
		return "", false
	}
	var cur *vtRect
	if n.new != nil {
		cur = n.new
	} else {
		cur = n.old
	}
	eff := func(pr string) (string, bool) {
		var v string
		got := false
		for _, x := range n.eff[k] {
			if s, ok := x.valueAt(pr, now, x.ctx); ok {
				v, got = s, true
			}
		}
		return v, got
	}
	// A group's own size and position come from its effect; its descendants
	// follow the group.
	size := func() (float64, float64) {
		w, h := cur.w, cur.h
		if v, ok := vt.groupValue(n, "width"); ok {
			w, _ = parseLenPx(v)
		}
		if v, ok := vt.groupValue(n, "height"); ok {
			h, _ = parseLenPx(v)
		}
		return w, h
	}
	if v, ok := n.decls[k][prop]; ok && !strings.HasPrefix(prop, "animation") {
		if _, anim := eff(prop); !anim {
			return v, true
		}
	}
	switch prop {
	case "position":
		if k == vtGroup || k == vtPair || k == vtOld || k == vtNew {
			return "absolute", true
		}
	case "display":
		return "block", true
	case "animation-name":
		both := n.old != nil && n.new != nil
		switch k {
		case vtGroup:
			if both || n.new != nil || n.old != nil {
				return "-ua-view-transition-group-anim-" + n.name, true
			}
		case vtOld, vtNew:
			nm := "-ua-view-transition-fade-out"
			if k == vtNew {
				nm = "-ua-view-transition-fade-in"
			}
			if both {
				nm += ", -ua-mix-blend-mode-plus-lighter"
			}
			return nm, true
		}
		return "none", true
	case "animation-duration":
		if k == vtPair {
			return "0s", true
		}
		return "0.25s", true
	case "top", "left":
		return "0px", true
	case "right", "bottom":
		if k == vtPair {
			return "0px", true
		}
		return "auto", true
	case "isolation":
		if k == vtPair {
			return "isolate", true
		}
		return "auto", true
	case "mix-blend-mode":
		if (k == vtOld || k == vtNew) && n.old != nil && n.new != nil {
			return "plus-lighter", true
		}
		return "normal", true
	case "transform":
		if k == vtGroup {
			if v, ok := eff("transform"); ok {
				return v, true
			}
			return vtMatrix(cur.x, cur.y), true
		}
		if v, ok := eff("transform"); ok {
			return v, true
		}
		return "none", true
	case "opacity":
		if v, ok := eff("opacity"); ok {
			return v, true
		}
		return "1", true
	case "width":
		w, _ := size()
		return formatPx(w), true
	case "height":
		w, h := size()
		if k == vtOld || k == vtNew {
			// The image keeps its own aspect ratio inside the group's width.
			r := n.new
			if k == vtOld {
				r = n.old
			}
			if r == nil || r.w <= 0 {
				return formatPx(h), true
			}
			return formatPx(float64(w*r.h) / r.w), true
		}
		return formatPx(h), true
	}
	return "", false
}

// groupValue is a property of the name's group at the page time.
func (vt *ViewTransition) groupValue(n *vtName, prop string) (string, bool) {
	now := vt.p.Time()
	var v string
	got := false
	for _, x := range n.eff[vtGroup] {
		if s, ok := x.valueAt(prop, now, x.ctx); ok {
			v, got = s, true
		}
	}
	return v, got
}

func parseLenPx(s string) (float64, bool) {
	s = trimSpace(s)
	if strings.HasSuffix(s, "px") {
		return parseNum(s[:len(s)-2])
	}
	return parseNum(s)
}

// vtResolved answers ResolvedValue for a ::view-transition pseudo-element:
// pseudo is "view-transition", "view-transition-group(name)",
// "view-transition-image-pair(name)", "view-transition-old(name)" or
// "view-transition-new(name)", with or without leading colons.
func (p *Page) vtResolved(pseudo, prop string) (string, bool) {
	vt := p.vt
	if vt == nil {
		return "", false
	}
	p.vtAdvance()
	vt = p.vt
	if vt == nil {
		return "", false
	}
	s := strings.TrimLeft(pseudo, ":")
	kind, name := -1, ""
	if j := strings.IndexByte(s, '('); j > 0 && strings.HasSuffix(s, ")") {
		name = trimSpace(s[j+1 : len(s)-1])
		s = s[:j]
	}
	switch asciiLower(s) {
	case "view-transition":
	case "view-transition-group":
		kind = vtGroup
	case "view-transition-image-pair":
		kind = vtPair
	case "view-transition-old":
		kind = vtOld
	case "view-transition-new":
		kind = vtNew
	default:
		return "", false
	}
	prop = asciiLower(prop)
	if kind < 0 {
		switch prop {
		case "position":
			return "absolute", true
		case "top", "left", "right", "bottom", "inset":
			return "0px", true
		case "opacity":
			return "1", true
		case "width":
			return formatPx(p.opts.Width), true
		case "height":
			return formatPx(p.opts.Height), true
		case "display":
			return "block", true
		}
		return "", false
	}
	for _, n := range vt.names {
		if n.name == name {
			return vt.value(n, kind, prop)
		}
	}
	return "", false
}

// vtAnimating reports whether a view transition has animations left.
func (p *Page) vtAnimating() bool {
	p.vtAdvance()
	return p.vt != nil && p.vt.state == ViewTransitionRunning
}

// splitDecls splits a declaration block on the semicolons outside brackets and
// strings.
func splitDecls(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case '"', '\'':
			i = skipCSSString(s, i) - 1
		case ';':
			if depth <= 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}
