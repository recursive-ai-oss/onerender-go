package onerender

import (
	"errors"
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
	fonts    *Fonts
	ts       *textState
	root     *Fragment
	diag     []string

	doc     *onehtml.Document
	exch    bool // the document writes lengths in ex or ch somewhere
	styles  *onehtml.Styles
	domNode []NodeID // onehtml node index -> NodeID
	nodeDOM []int32  // NodeID -> onehtml node index

	nodeFrags        [][]fragRect
	laidOut          bool
	scrollX, scrollY float64
	docW             float64
	docH             float64
}

type fragRect struct {
	f    *Fragment
	r    Rect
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
	p := &Page{opts: opts, tree: newTree(), limits: opts.Limits, fonts: opts.Fonts, ts: newTextState()}
	if p.fonts == nil {
		p.fonts = &Fonts{}
	}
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
	return onehtml.StyleContext{
		Print: p.opts.Print, ViewportWidth: p.opts.Width, ViewportHeight: p.opts.Height,
		DarkScheme: p.opts.DarkScheme, ReducedMotion: p.opts.ReducedMotion, DevicePixelRatio: p.opts.DevicePixelRatio,
	}
}

// LoadDocument builds the styled tree from a parsed document: it computes
// the cascade under the page's viewport and media preferences and copies
// each element's computed style into a typed [Style]. Loading replaces the
// tree; use [Page.Update] to follow an edited document.
func (p *Page) LoadDocument(doc *onehtml.Document, opts ...onehtml.StyleOption) error {
	if doc == nil {
		return ErrNoRoot
	}
	p.tree = newTree()
	p.rootBox, p.boxOf, p.rebuilds = nil, nil, nil
	p.doc = doc
	p.exch = docUsesExCh(doc)
	so := []onehtml.StyleOption{onehtml.WithStyleContext(p.styleContext())}
	if p.opts.NoUserAgentStyles {
		so = append(so, onehtml.WithUserAgentStylesheet(false))
	}
	so = append(so, opts...)
	p.styles = doc.Style(so...)
	p.domNode = make([]NodeID, doc.Len()+1)
	p.nodeDOM = make([]int32, 1, doc.Len()+1)
	p.nodeDOM[0] = -1
	root := doc.DocumentElement()
	if !root.Valid() {
		return ErrNoRoot
	}
	p.syncNodes(root, true)
	p.tree.SetRoot(p.domNode[root.Index()])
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
		isNew := id == NoNode || !t.valid(id)
		switch n.Kind() {
		case onehtml.ElementNode:
			var st *Style
			if cs := p.styles.ComputedStyle(n); cs != nil {
				st = ComputedFrom(cs, p.opts.DevicePixelRatio)
				if v, ok := uaBidi(cs, n); ok {
					st.Bidi = unicodeBidiOf(v)
				}
				fixMonospaceSize(st, cs, p.parentStyle(f.parent), p.styles, n)
				fixDeclared(st, cs, p.parentStyle(f.parent), p.styles, n, p.fonts, p.exch, p.opts.DevicePixelRatio)
			} else {
				st = NewStyle()
			}
			if isNew {
				id = t.NewElement(asciiLower(n.Name()), st)
				for a := range n.Attrs() {
					t.nodes[id].attrs = append(t.nodes[id].attrs, Attr{Name: a.Name(), Value: a.Value()})
				}
				p.bind(id, n)
			} else {
				t.SetStyle(id, st)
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
		if cid == NoNode || !t.valid(cid) {
			switch k.Kind() {
			case onehtml.ElementNode:
				st := NewStyle()
				if cs := p.styles.ComputedStyle(k); cs != nil {
					st = ComputedFrom(cs, p.opts.DevicePixelRatio)
					if v, ok := uaBidi(cs, k); ok {
						st.Bidi = unicodeBidiOf(v)
					}
					fixMonospaceSize(st, cs, p.parentStyle(id), p.styles, k)
					fixDeclared(st, cs, p.parentStyle(id), p.styles, k, p.fonts, p.exch, p.opts.DevicePixelRatio)
				}
				cid = t.NewElement(asciiLower(k.Name()), st)
				for a := range k.Attrs() {
					t.nodes[cid].attrs = append(t.nodes[cid].attrs, Attr{Name: a.Name(), Value: a.Value()})
				}
			default:
				cid = t.NewText(k.Data())
			}
			p.bind(cid, k)
		}
		want = append(want, cid)
	}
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
	ns, err := p.styles.Restyle(cs, onehtml.WithStyleContext(p.styleContext()))
	if err != nil {
		return p.LoadDocument(newDoc)
	}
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
	return nil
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
	if p.laidOut && !p.tree.dirty && p.rootBox != nil && !p.rootBox.dirty && !p.rootBox.sub {
		return
	}
	p.resolveGenerated()
	p.ensureBoxes()
	if p.rootBox == nil {
		p.root = nil
		return
	}
	c := &layoutCtx{p: p, fonts: p.fonts, vw: p.opts.Width, vh: p.opts.Height, ts: p.ts, lim: p.limits}
	in := flowIn{bfc: &bfcState{}, cbX: 0, cbW: c.vw, cbH: c.vh, cbHDef: true, y: 0}
	out := c.layoutBlock(p.rootBox, in)
	f := out.frag
	f.X, f.Y = out.x, out.topY
	f.parent = nil
	p.root = f
	p.laidOut = true
	p.indexFragments()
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
	}
	stack := []fr{{p.root, 0, 0}}
	maxX, maxY := 0.0, 0.0
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		f := cur.f
		x, y := cur.ox+f.X, cur.oy+f.Y
		if f.Node != NoNode && int(f.Node) < n {
			p.nodeFrags[f.Node] = append(p.nodeFrags[f.Node], fragRect{f: f, r: Rect{x, y, f.W, f.H}, text: f.Kind == FragText})
		}
		if f.Kind == FragBox || f.Kind == FragInline {
			maxX = math.Max(maxX, x+f.W)
			maxY = math.Max(maxY, y+f.H)
		}
		for i := len(f.Children) - 1; i >= 0; i-- {
			stack = append(stack, fr{f.Children[i], x, y})
		}
	}
	p.docW, p.docH = maxX, maxY
}

// Rects returns the border box of every fragment of an element in document
// coordinates, in tree order (CSSOM View getClientRects). An element
// without a box has none. A box under a transform is reported untransformed.
func (p *Page) Rects(id NodeID) []Rect {
	if p.tree.Kind(id) != NodeElement || int(id) >= len(p.nodeFrags) {
		return nil
	}
	var out []Rect
	for _, fr := range p.nodeFrags[id] {
		if fr.text {
			continue
		}
		out = append(out, fr.r)
	}
	return out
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
		out = append(out, fr.r)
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
			continue // the pass decides about markers
		}
		t.SetPseudo(id, k.which, ps)
	}
}
