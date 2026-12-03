package onerender

import (
	"errors"
	"image"
	"math"

	"recursiveai.org/go/onehtml"
)

// Options configure a [Page].
type Options struct {
	// Width and Height are the viewport in CSS px (default 1280 by 720).
	Width, Height float64
	// DevicePixelRatio is device pixels per CSS px (default 1). Border widths
	// snap down to whole device pixels (minimum one) and boxes snap to device
	// pixels when painted.
	DevicePixelRatio float64
	// Fonts supplies the faces text is shaped with. Nothing is read from the
	// system; a nil Fonts means no font, and text then takes no room.
	Fonts *Fonts
	// Resources returns the bytes a url names (images, style sheets). The
	// library never fetches; a nil Resources resolves only data: URLs.
	// @font-face fonts load synchronously through it too; font-display is
	// recorded but never delays or swaps text, so a font that loads always
	// applies, optional included.
	Resources func(url string) ([]byte, bool)
	// Print evaluates media queries for print instead of screen.
	Print bool
	// DarkScheme, ReducedMotion select the matching media preferences.
	DarkScheme, ReducedMotion bool
	// NoUserAgentStyles lays the document out without the user-agent style
	// sheet.
	NoUserAgentStyles bool
	// Limits bound the work done on hostile input.
	Limits Limits
	// keepFormLook keeps the default look of form controls when the user-agent
	// style sheet is off: a builder's tree spells out everything else.
	keepFormLook bool
	// BaseURL is the address of the document, against which relative
	// references to images, style sheets and fonts resolve before the
	// resolver is asked (a base element with an href changes it). Empty
	// means references go to the resolver as written.
	BaseURL string
	// Images are decoded images by address. They answer for their address
	// before Resources is asked, so they replace what it would give, and their
	// size is the image's natural size.
	Images map[string]image.Image
	// Scrollbars chooses whether scrollbars take room in layout (default
	// [ScrollbarsHidden]).
	Scrollbars ScrollbarMode
}

// Rect is a rectangle in CSS px.
type Rect struct{ X, Y, W, H float64 }

// Page is a document being laid out: a styled-node tree, the box tree built
// from it, and the fragment tree of the last layout. Edit the tree (or load
// a new document version), call [Page.Layout], and query geometry.
//
// A Page is not safe for concurrent use.
type Page struct {
	opts     Options
	tree     *Tree
	rootBox  *Box
	boxOf    []*Box
	rebuilds []*Box
	limits   Limits
	fonts    *fontSet
	ts       *textState
	root     *Fragment
	diag     []string
	// work counts the box layouts and intrinsic measurements of the last
	// Layout call that were not served from a cache; tests bound it.
	work int

	doc    *onehtml.Document
	exch   bool        // the document writes lengths in ex or ch somewhere
	paged  *pagedState // set while the document is paginated
	styles *onehtml.Styles
	// styleOpts are the options the cascade was built with, for building it
	// again under another viewport.
	styleOpts []onehtml.StyleOption
	domNode   []NodeID // onehtml node index -> NodeID
	nodeDOM   []int32  // NodeID -> onehtml node index

	forms            *formsState
	evt              *eventTable
	nodeFrags        [][]fragRect
	laidOut          bool
	scrollX, scrollY float64 // the viewport offsets, also in scrolls
	scrolls          [][2]float64
	scrollGen        uint64
	clickFrom        *ptrEvent             // the pointer click being delivered, for a click a label forwards
	scrollQueue      []NodeID              // scrollers whose offsets changed since the last frame
	scrollSeen       map[NodeID][2]float64 // the offsets each scroller had at its last scroll event
	vpBars           barSet
	imgs             imageTable
	store            map[string][]byte
	baseDoc          *onehtml.Document
	baseSet          bool
	baseURL          string
	anim             *animEngine // transitions and animations; nil until the page has any
	layouts          int         // how many times Layout did work
	docW             float64
	docH             float64
}

type fragRect struct {
	f *Fragment
	r Rect // the layout border box in document coordinates
	// b is r after the transforms of the fragment and its ancestors.
	b    Rect
	text bool
}

// NewPage returns an empty page.
func NewPage(opts Options) *Page {
	if opts.Width <= 0 {
		opts.Width = 1280
	}
	if opts.Height <= 0 {
		opts.Height = 720
	}
	if opts.DevicePixelRatio <= 0 {
		opts.DevicePixelRatio = 1
	}
	opts.Limits.fill()
	p := &Page{opts: opts, tree: newTree(), limits: opts.Limits, ts: newTextState()}
	p.storeImages()
	p.collectFontFaces()
	return p
}

// Tree returns the styled-node tree, the second front end: build or edit it
// directly with Go calls, then call [Page.Layout].
func (p *Page) Tree() *Tree { return p.tree }

// Viewport returns the viewport size.
func (p *Page) Viewport() (w, h float64) { return p.opts.Width, p.opts.Height }

// SetViewport changes the viewport. A document loaded from HTML is restyled
// on the next [Page.LoadDocument]; media queries are not re-evaluated here.
func (p *Page) SetViewport(w, h float64) {
	if w <= 0 || h <= 0 || (w == p.opts.Width && h == p.opts.Height) {
		return
	}
	p.opts.Width, p.opts.Height = w, h
	if p.rootBox != nil {
		p.rootBox.markDirty()
	}
	p.tree.dirty = true
}

// Diagnostics returns the notes recorded about limits hit while building and
// laying out, in order.
func (p *Page) Diagnostics() []string { return p.diag }

func (p *Page) limitHit(what string) {
	for _, d := range p.diag {
		if d == what {
			return
		}
	}
	if len(p.diag) < 64 {
		p.diag = append(p.diag, "limit reached: "+what)
	}
}

// ErrNoRoot is returned by operations that need a loaded document.
var ErrNoRoot = errors.New("onerender: the page has no root element")

func (p *Page) styleContext() onehtml.StyleContext {
	ctx := onehtml.StyleContext{
		Print: p.opts.Print, ViewportWidth: p.opts.Width, ViewportHeight: p.opts.Height,
		DarkScheme: p.opts.DarkScheme, ReducedMotion: p.opts.ReducedMotion, DevicePixelRatio: p.opts.DevicePixelRatio,
	}
	p.styleInteraction(&ctx)
	return ctx
}

// LoadDocument builds the styled tree from a parsed document: it computes
// the cascade under the page's viewport and media preferences and copies
// each element's computed style into a typed [Style]. Loading replaces the
// tree; use [Page.Update] to follow an edited document.
func (p *Page) LoadDocument(doc *onehtml.Document, opts ...onehtml.StyleOption) error {
	if doc == nil {
		return ErrNoRoot
	}
	oldForms, oldDOM, oldDoc := p.forms, p.nodeDOM, p.doc
	p.tree = newTree()
	p.rootBox, p.boxOf, p.rebuilds = nil, nil, nil
	p.anim = nil
	p.doc = doc
	p.exch = docUsesExCh(doc)
	so := []onehtml.StyleOption{onehtml.WithStyleContext(p.styleContext())}
	if p.opts.NoUserAgentStyles {
		so = append(so, onehtml.WithUserAgentStylesheet(false))
		if p.opts.keepFormLook {
			// Without the user-agent sheet appearance computes to none for
			// every element; a control keeps its native look unless the
			// author says otherwise.
			so = append(so, onehtml.WithUserStylesheet(formSheet), onehtml.WithUserStylesheet(`input, textarea, select, button, progress, meter { appearance: auto }`))
		}
	} else {
		so = append(so, onehtml.WithUserStylesheet(formSheet))
	}
	if css := registeredInitials(doc); css != "" {
		so = append(so, onehtml.WithUserStylesheet(css))
	}
	so = append(so, opts...)
	p.styleOpts = so
	now := p.Time() // the host clock outlives a document
	p.forms = nil
	p.in().now = now
	p.styles = doc.Style(so...)
	p.domNode = make([]NodeID, doc.Len()+1)
	p.nodeDOM = make([]int32, 1, doc.Len()+1)
	p.nodeDOM[0] = -1
	root := doc.DocumentElement()
	if !root.Valid() {
		return ErrNoRoot
	}
	p.collectFontFaces()
	p.syncNodes(root, true)
	p.tree.SetRoot(p.domNode[root.Index()])
	if oldDoc == doc {
		p.carryForms(oldForms, oldDOM)
	}
	p.laidOut = false
	return nil
}

// syncNodes copies the DOM subtree at root into the styled tree, creating
// nodes for new DOM nodes and updating styles of existing ones. When fresh is
// false the existing nodes are reconciled in place.
func (p *Page) syncNodes(root onehtml.Node, fresh bool) {
	t := p.tree
	type frame struct {
		dom    onehtml.Node
		parent NodeID
	}
	stack := []frame{{root, NoNode}}
	depth := 0
	_ = depth
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := f.dom
		idx := n.Index()
		for len(p.domNode) <= idx {
			p.domNode = append(p.domNode, NoNode)
		}
		id := p.domNode[idx]
		// A styled node counts only while it is still bound to this document
		// node: ids of removed nodes are reused for page-made nodes.
		isNew := id == NoNode || !t.valid(id) || t.nodes[id].domIndex != int32(idx)
		switch n.Kind() {
		case onehtml.ElementNode:
			var st *Style
			var animCS *onehtml.ComputedStyle
			if cs := p.styles.ComputedStyle(n); cs != nil {
				animCS = cs
				st = ComputedFrom(cs, p.opts.DevicePixelRatio)
				if v, ok := uaBidi(cs, n); ok {
					st.Bidi = unicodeBidiOf(v)
				}
				fixMonospaceSize(st, cs, p.parentStyle(f.parent), p.styles, n)
				fixDeclared(st, cs, p.parentStyle(f.parent), p.styles, n, p.fonts, p.exch, p.opts.DevicePixelRatio, p.opts.Width, p.opts.Height)
				fixFlexBasis(st, cs, p.opts.Width, p.opts.Height)
				applyHints(st, n, p.styles, p.opts.DevicePixelRatio)
				applyNative(st, cs, n, p.styles)
				fixWebkitAlign(st, cs, p.parentStyle(f.parent), p.styles, n)
				p.attachFirstStyles(st, n)
			} else {
				st = NewStyle()
			}
			if p.opts.NoUserAgentStyles && n.Is("head") {
				// The document head makes no box even without the user-agent
				// sheet (HTML Standard section 15.3.1, hidden elements).
				st.Display = DisplayNone
			}
			var animOld *Style
			if isNew {
				id = t.NewElement(asciiLower(n.Name()), st)
				t.nodes[id].attrs = domAttrs(n)
				p.bind(id, n)
			} else {
				animOld = t.nodes[id].style
				if old := t.nodes[id].style; old != nil && old.Display != DisplayNone && st.Display == DisplayNone {
					// What a subtree generated while it showed does not
					// exist once it has no boxes, as in a first layout.
					p.clearGenerated(id)
				}
				t.SetStyle(id, st)
				p.syncAttrs(id, n)
			}
			if animCS != nil {
				p.animStyle(id, n, animCS, st, animOld)
			}
			p.syncPseudos(id, n)
		case onehtml.TextNode:
			if isNew {
				id = t.NewText(n.Data())
				p.bind(id, n)
			} else {
				t.SetText(id, n.Data())
			}
		default:
			if n.Kind() == onehtml.DocumentNode {
				// descend into the document's children
				var kids []onehtml.Node
				for c := range n.Children() {
					kids = append(kids, c)
				}
				for i := len(kids) - 1; i >= 0; i-- {
					stack = append(stack, frame{kids[i], NoNode})
				}
			}
			continue
		}
		if f.parent != NoNode && (isNew || t.nodes[id].parent != f.parent) {
			// position among siblings is fixed below by the parent's pass
		}
		if n.Kind() == onehtml.ElementNode {
			var kids []onehtml.Node
			for c := range n.Children() {
				if c.Kind() == onehtml.ElementNode || c.Kind() == onehtml.TextNode {
					kids = append(kids, c)
				}
			}
			for i := len(kids) - 1; i >= 0; i-- {
				stack = append(stack, frame{kids[i], id})
			}
			p.reconcileChildren(id, kids)
		}
	}
}

func (p *Page) bind(id NodeID, n onehtml.Node) {
	idx := n.Index()
	for len(p.domNode) <= idx {
		p.domNode = append(p.domNode, NoNode)
	}
	p.domNode[idx] = id
	for len(p.nodeDOM) <= int(id) {
		p.nodeDOM = append(p.nodeDOM, -1)
	}
	p.nodeDOM[id] = int32(idx)
	p.tree.nodes[id].domIndex = int32(idx)
}

// reconcileChildren makes the children of styled element id match the DOM
// children kids, reusing styled nodes bound to the same DOM nodes. Children
// that are new are created by the walk when it reaches them, so they are
// created here first.
func (p *Page) reconcileChildren(id NodeID, kids []onehtml.Node) {
	t := p.tree
	want := make([]NodeID, 0, len(kids))
	for _, k := range kids {
		idx := k.Index()
		for len(p.domNode) <= idx {
			p.domNode = append(p.domNode, NoNode)
		}
		cid := p.domNode[idx]
		if cid == NoNode || !t.valid(cid) || t.nodes[cid].domIndex != int32(idx) {
			switch k.Kind() {
			case onehtml.ElementNode:
				st := NewStyle()
				if cs := p.styles.ComputedStyle(k); cs != nil {
					st = ComputedFrom(cs, p.opts.DevicePixelRatio)
					if v, ok := uaBidi(cs, k); ok {
						st.Bidi = unicodeBidiOf(v)
					}
					fixMonospaceSize(st, cs, p.parentStyle(id), p.styles, k)
					fixDeclared(st, cs, p.parentStyle(id), p.styles, k, p.fonts, p.exch, p.opts.DevicePixelRatio, p.opts.Width, p.opts.Height)
					fixFlexBasis(st, cs, p.opts.Width, p.opts.Height)
					applyHints(st, k, p.styles, p.opts.DevicePixelRatio)
					applyNative(st, cs, k, p.styles)
					fixWebkitAlign(st, cs, p.parentStyle(id), p.styles, k)
				}
				cid = t.NewElement(asciiLower(k.Name()), st)
				t.nodes[cid].attrs = domAttrs(k)
			default:
				cid = t.NewText(k.Data())
			}
			p.bind(cid, k)
		}
		want = append(want, cid)
	}
	want = p.withSynth(id, want)
	want = t.wantWithPseudos(id, want)
	// compare with the current child list
	same := true
	i := 0
	for c := t.nodes[id].first; c != NoNode; c = t.nodes[c].next {
		if i >= len(want) || want[i] != c {
			same = false
			break
		}
		i++
	}
	if same && i == len(want) {
		return
	}
	for c := t.nodes[id].first; c != NoNode; {
		nx := t.nodes[c].next
		t.detach(c)
		c = nx
	}
	for _, c := range want {
		t.AppendChild(id, c)
	}
}

// Update brings the styled tree to a new snapshot of the document after an
// edit: cs is the change set that produced newDoc from the loaded document.
// Only elements the cascade recomputed are restyled; styled nodes whose
// computed style is unchanged are left untouched, so [Page.Layout] relays out
// only what the edit reached.
func (p *Page) Update(newDoc *onehtml.Document, cs *onehtml.ChangeSet) error {
	if p.doc == nil || p.styles == nil {
		return p.LoadDocument(newDoc)
	}
	// Restyle keeps the sheets and settings the document was styled with
	// (the form look, no user-agent sheet); options given to it would replace them.
	ns, err := p.styles.Restyle(cs)
	if err != nil {
		return p.LoadDocument(newDoc)
	}
	ae := p.animEng()
	ae.prevStyles, ae.prevDoc = p.styles, p.doc
	p.doc, p.styles = newDoc, ns
	root := newDoc.DocumentElement()
	if !root.Valid() {
		return ErrNoRoot
	}
	old := p.tree
	_ = old
	p.syncNodes(root, false)
	rid := p.domNode[root.Index()]
	if p.tree.root != rid {
		p.tree.SetRoot(rid)
	}
	ae.prevStyles, ae.prevDoc = nil, nil
	p.animAdvance()
	return nil
}

// restyleForViewport computes the cascade again under the current viewport
// size, for viewport-relative lengths and media queries, and brings the styled
// tree to it. Only a page loaded from a document has anything to do.
func (p *Page) restyleForViewport() {
	if p.doc == nil || p.styles == nil {
		return
	}
	ns := p.styles.WithContext(p.styleContext(), p.styleOpts...)
	if ns == nil {
		return
	}
	p.styles = ns
	if root := p.doc.DocumentElement(); root.Valid() {
		p.syncNodes(root, false)
	}
}

// DOMNode returns the document node a styled node was made from (the zero
// Node for nodes built by hand).
func (p *Page) DOMNode(id NodeID) onehtml.Node {
	if p.doc == nil || int(id) >= len(p.nodeDOM) || p.nodeDOM[id] < 0 {
		return onehtml.Node{}
	}
	return p.doc.NodeAt(int(p.nodeDOM[id]))
}

// NodeOf returns the styled node of a document node, or NoNode.
func (p *Page) NodeOf(n onehtml.Node) NodeID {
	if !n.Valid() || n.Index() >= len(p.domNode) {
		return NoNode
	}
	return p.domNode[n.Index()]
}

// Layout brings boxes and fragments up to date with the styled tree. It is
// a no-op when nothing changed since the last call. Only boxes whose
// styled nodes or constraints changed are laid out again.
func (p *Page) Layout() {
	p.animSync()
	if p.laidOut && !p.tree.dirty && p.rootBox != nil && !p.rootBox.dirty && !p.rootBox.sub {
		return
	}
	p.layouts++
	p.refreshControls()
	p.resolveGenerated()
	p.ensureBoxes()
	if p.rootBox == nil {
		p.root = nil
		return
	}
	vst := p.rootBox.Style
	ox, oy := p.propagateOverflow()
	forced, auto := forcedBars(ox, oy)
	bars := barSet{v: forced.v || auto.v && p.vpBars.v, h: forced.h || auto.h && p.vpBars.h}
	var f *Fragment
	for iter := 0; ; iter++ {
		// The viewport's scrollbars narrow the initial containing block, and
		// what the layout then needs decides which bars show.
		room := barRoomFor(vst, oy, bars, p.opts.Scrollbars)
		c := &layoutCtx{p: p, fonts: p.fonts, vw: p.opts.Width - room.l - room.r, vh: p.opts.Height - room.bottom, vl: room.l, ts: p.ts, lim: p.limits}
		in := flowIn{bfc: &bfcState{}, cbX: 0, cbW: c.vw, cbH: c.vh, cbHDef: true, y: 0}
		out := c.layoutBlock(p.rootBox, in)
		p.work = c.work
		f = out.frag
		f.X, f.Y = out.x, out.topY
		f.parent = nil
		f.scr = p.viewportScroll(f, room, bars, ox, oy)
		want := barSet{v: forced.v || auto.v && f.scr.needV, h: forced.h || auto.h && f.scr.needH}
		if want == bars || iter >= 3 {
			break
		}
		bars = want
	}
	p.vpBars = bars
	p.root = f
	p.laidOut = true
	p.indexFragments()
	p.clampScrolls()
	p.applyAutofocus()
}

// propagateOverflow decides whose overflow the viewport uses: the root
// element's when it is not visible on both axes, else the body's (CSS
// Overflow 3 section 3.3). The element whose value moves to the viewport
// behaves as overflow: visible itself. clip counts as hidden.
func (p *Page) propagateOverflow() (ox, oy Overflow) {
	root := p.rootBox
	var body *Box
	for _, ch := range root.Children {
		if ch.Node != NoNode && ch.Kind == BoxBlock && p.tree.Tag(ch.Node) == "body" {
			body = ch
			break
		}
	}
	rs := root.Style
	rootProp := rs.OverflowX != OverflowVisible || rs.OverflowY != OverflowVisible
	bodyProp := !rootProp && body != nil && (body.Style.OverflowX != OverflowVisible || body.Style.OverflowY != OverflowVisible)
	if root.ovProp != rootProp {
		root.ovProp = rootProp
		root.markDirty()
	}
	if body != nil && body.ovProp != bodyProp {
		body.ovProp = bodyProp
		body.markDirty()
	}
	src := rs
	if bodyProp {
		src = body.Style
	}
	ox, oy = src.OverflowX, src.OverflowY
	if ox == OverflowClip {
		ox = OverflowHidden
	}
	if oy == OverflowClip {
		oy = OverflowHidden
	}
	if ox == OverflowVisible {
		ox = OverflowAuto
	}
	if oy == OverflowVisible {
		oy = OverflowAuto
	}
	return
}

// viewportScroll measures the viewport: the scrollport is the page without
// scrollbars, the extent is the root's scrollable overflow in document
// coordinates (fixed boxes aside).
func (p *Page) viewportScroll(f *Fragment, room barRoom, bars barSet, ox, oy Overflow) *scrollData {
	sd := &scrollData{bars: bars, room: room, canX: ox != OverflowVisible, canY: oy != OverflowVisible, userX: userScrolls(ox), userY: userScrolls(oy)}
	sd.cx, sd.cy = room.l, 0
	sd.cw = math.Max(0, p.opts.Width-room.l-room.r)
	sd.ch = math.Max(0, p.opts.Height-room.bottom)
	ovf := fragOverflow(f)
	right, left := f.X+ovf.X+ovf.W, f.X+ovf.X
	bottom := f.Y + ovf.Y + ovf.H
	if f.Box != nil && f.Box.Style.Direction == DirectionRTL {
		sd.sw = math.Max(sd.cw, sd.cx+sd.cw-left)
		sd.loX = -math.Max(0, sd.sw-sd.cw)
	} else {
		sd.sw = math.Max(sd.cw, right-sd.cx)
		sd.hiX = math.Max(0, sd.sw-sd.cw)
	}
	sd.sh = math.Max(sd.ch, bottom-sd.cy)
	sd.hiY = math.Max(0, sd.sh-sd.ch)
	sd.needV = sd.sh > sd.ch+scrollEps
	sd.needH = sd.sw > sd.cw+scrollEps
	return sd
}

// Root returns the fragment of the root element after [Page.Layout].
func (p *Page) Root() *Fragment { return p.root }

func (p *Page) indexFragments() {
	n := len(p.tree.nodes)
	if cap(p.nodeFrags) >= n {
		p.nodeFrags = p.nodeFrags[:n]
		for i := range p.nodeFrags {
			p.nodeFrags[i] = p.nodeFrags[i][:0]
		}
	} else {
		p.nodeFrags = make([][]fragRect, n)
	}
	if p.root == nil {
		return
	}
	type fr struct {
		f      *Fragment
		ox, oy float64
		mat    affine
		cx, cw float64 // the parent's content box left and width
		cdx    float64 // how far right of the first column the fragment's column lies
	}
	stack := []fr{{p.root, 0, 0, identityAffine, 0, 0, 0}}
	maxX, maxY := 0.0, 0.0
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		f := cur.f
		x, y := cur.ox+f.X, cur.oy+f.Y
		mat := cur.mat
		if f.Box != nil && f.Kind == FragBox && f != p.root && f.Box.Style.Transform != "" {
			mat = mat.mul(boxTransform(f, x, y))
		}
		if f.Node != NoNode && int(f.Node) < n {
			r := Rect{x, y, f.W, f.H}
			if f.Box != nil && f.Box.Kind == BoxBreak {
				// A line break in a later column is reported at the place it
				// would have in the first column (observed in browsers).
				r.X -= cur.cdx
			}
			p.nodeFrags[f.Node] = append(p.nodeFrags[f.Node], fragRect{f: f, r: r, b: mat.bounds(r), text: f.Kind == FragText})
		}
		if f.Box != nil && len(f.Box.around) > 0 && f.Kind == FragBox {
			// An inline box that contains a block reports the anonymous
			// block around it as one of its rectangles.
			r := Rect{cur.cx, y, cur.cw, f.H}
			for _, a := range f.Box.around {
				if int(a) < n {
					p.nodeFrags[a] = append(p.nodeFrags[a], fragRect{f: f, r: r, b: mat.bounds(r)})
				}
			}
		}
		if f.Kind == FragBox || f.Kind == FragInline {
			maxX = math.Max(maxX, x+f.W)
			maxY = math.Max(maxY, y+f.H)
		}
		for i := len(f.Children) - 1; i >= 0; i-- {
			ch := f.Children[i]
			cdx := cur.cdx
			if ch.Kind == FragColumn {
				cdx += ch.X - f.Children[0].X
			}
			stack = append(stack, fr{ch, x, y, mat, x + f.padL, f.contW, cdx})
		}
	}
	p.docW, p.docH = maxX, maxY
}

// Rects returns the border box of every fragment of an element in document
// coordinates, in tree order (CSSOM View getClientRects). An element
// without a box has none. A box under a transform is reported as the
// bounding box of its transformed corners, as browsers do.
func (p *Page) Rects(id NodeID) []Rect {
	if p.tree.Kind(id) != NodeElement || int(id) >= len(p.nodeFrags) {
		return nil
	}
	var out []Rect
	for _, fr := range p.nodeFrags[id] {
		if fr.text {
			continue
		}
		out = append(out, p.shifted(fr))
	}
	return out
}

// shifted returns the rectangle of a fragment at the current scroll offsets:
// scrolled and sticky boxes sit where they are shown.
func (p *Page) shifted(fr fragRect) Rect {
	dx, dy := p.fragShift(fr.f)
	r := fr.b
	r.X += dx
	r.Y += dy
	return r
}

// BoundingClientRect returns the union of an element's fragment rectangles
// (CSSOM View getBoundingClientRect) and whether the element has a box.
func (p *Page) BoundingClientRect(id NodeID) (Rect, bool) {
	rs := p.Rects(id)
	if len(rs) == 0 {
		return Rect{}, false
	}
	x0, y0, x1, y1 := rs[0].X, rs[0].Y, rs[0].X+rs[0].W, rs[0].Y+rs[0].H
	for _, r := range rs[1:] {
		x0, y0 = math.Min(x0, r.X), math.Min(y0, r.Y)
		x1, y1 = math.Max(x1, r.X+r.W), math.Max(y1, r.Y+r.H)
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}, true
}

// TextRects returns the rectangles of the text fragments of a text node, one
// per line piece (Range.getClientRects over the node).
func (p *Page) TextRects(id NodeID) []Rect {
	if p.tree.Kind(id) != NodeText || int(id) >= len(p.nodeFrags) {
		return nil
	}
	var out []Rect
	for _, fr := range p.nodeFrags[id] {
		out = append(out, p.shifted(fr))
	}
	return out
}

func (p *Page) parentStyle(id NodeID) *Style {
	if id == NoNode || !p.tree.valid(id) {
		return nil
	}
	return p.tree.nodes[id].style
}

// docUsesExCh scans the style attributes and style elements for lengths in ex
// or ch, so the lookup of declared text, which is not free, runs only for
// documents that need the font to resolve them.
func docUsesExCh(doc *onehtml.Document) bool {
	root := doc.DocumentElement()
	if !root.Valid() {
		return false
	}
	for n := range root.Descendants() {
		if n.Kind() != onehtml.ElementNode {
			continue
		}
		if a, ok := n.Attribute("style"); ok && hasExChUnit(a.Value()) {
			return true
		}
		if n.Is("style") {
			for c := range n.Children() {
				if c.Kind() == onehtml.TextNode && hasExChUnit(c.Data()) {
					return true
				}
			}
		}
	}
	return false
}

// syncPseudos brings the generated pseudo-elements of an element in line
// with the cascade: ::before and ::after exist while their content makes a
// box, ::marker while the element is a list item (the generated-content
// pass makes the marker of items the cascade gives none).
func (p *Page) syncPseudos(id NodeID, n onehtml.Node) {
	t := p.tree
	ost := t.nodes[id].style
	for _, k := range [...]struct {
		which Pseudo
		name  string
	}{{PseudoMarker, "marker"}, {PseudoBefore, "before"}, {PseudoAfter, "after"}} {
		var ps *Style
		if cs := p.styles.PseudoStyle(n, k.name); cs != nil {
			ps = ComputedFrom(cs, p.opts.DevicePixelRatio)
			// A generated box can be a grid container or a grid item; the
			// cascade's text for it has no matched rules to re-read, so only
			// the computed values are used.
			parseGridStyle(ps, cs, nil, onehtml.Node{}, unitCtx{fs: ps.FontSize, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height})
			switch k.which {
			case PseudoMarker:
				ps.Collapse, ps.NoWrap = CollapsePreserve, true
				if ost == nil || (ost.Display != DisplayListItem && ost.Display != DisplayInlineListItem) {
					ps = nil
				}
			default:
				if c := trimSpace(ps.Content); c == "none" || c == "normal" || c == "" {
					ps = nil
				}
			}
		}
		if ps == nil && k.which == PseudoMarker {
			// Without a cascaded marker style the generated-content pass
			// supplies one; here only the item/non-item change is applied,
			// so a box that stopped being a list item loses its marker
			// even inside a subtree the pass never enters.
			p.syncMarker(id)
			continue
		}
		t.SetPseudo(id, k.which, ps)
	}
}

// syncAttrs brings the attributes of a styled element in line with its
// document node, so generated content that reads them (attr()) follows an
// edit.
func (p *Page) syncAttrs(id NodeID, n onehtml.Node) {
	t := p.tree
	cur := t.nodes[id].attrs
	attrs := domAttrs(n)
	if len(attrs) == len(cur) {
		same := true
		for i := range attrs {
			if attrs[i] != cur[i] {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	t.nodes[id].attrs = attrs
	t.mark(id, dirtyAttrs)
}
