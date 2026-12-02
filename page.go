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
	// csOf is the computed style last applied to each element, by onehtml
	// node index; styleOpts are the options the cascade was built with.
	csOf      []*onehtml.ComputedStyle
	styleOpts []onehtml.StyleOption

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
