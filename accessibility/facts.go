package accessibility

import (
	"fmt"
	"strconv"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// ErrLimit is wrapped by the error returned when a page has more nodes than
// [Options.MaxNodes] allows. It is [onerender.ErrLimit], the one value every
// limit error of the module matches.
var ErrLimit = onerender.ErrLimit

// Defaults of [Options].
const (
	// DefaultMaxNodes is the node bound used when [Options.MaxNodes] is zero.
	DefaultMaxNodes = 1 << 20
	// DefaultBackgroundScanLimit is the display item bound used when
	// [Options.BackgroundScanLimit] is zero.
	DefaultBackgroundScanLimit = 16384
)

// Options tune what [FromPage], [FromLayout] and [FromHTML] collect. The zero
// value is valid: no computed styles, default limits.
type Options struct {
	// Styles lists the computed properties to serialize on every element
	// that has a box (see [StandardStyles]). A property the page does not
	// know is left out of that element's Styles. Nil collects none.
	Styles []string
	// MaxNodes bounds the nodes of the facts, pseudo-elements and text
	// nodes included; a page with more fails with [ErrLimit]. Zero means
	// [DefaultMaxNodes].
	MaxNodes int
	// BackgroundScanLimit bounds how many display items are examined,
	// walking back from a piece of text, to find the colour behind it. When
	// the bound is reached first the colour is left out. Zero means
	// [DefaultBackgroundScanLimit].
	BackgroundScanLimit int
}

// Kind says what a [Node] is.
type Kind uint8

// The node kinds.
const (
	// KindElement is an element of the document.
	KindElement Kind = iota + 1
	// KindText is a text node.
	KindText
	// KindPseudo is a generated ::before, ::after or ::marker.
	KindPseudo
)

// RGB is an opaque colour.
type RGB struct{ R, G, B uint8 }

// String serializes the colour as a browser does: rgb(r, g, b).
func (c RGB) String() string {
	return "rgb(" + strconv.Itoa(int(c.R)) + ", " + strconv.Itoa(int(c.G)) + ", " + strconv.Itoa(int(c.B)) + ")"
}

// Node holds the facts of one node of the page. Facts that do not apply to a
// node stay at their zero value, and the Has fields say which are set.
type Node struct {
	// ID is the styled node of the page the facts are about.
	ID onerender.NodeID
	// Kind says whether this is an element, a text node or a pseudo-element.
	Kind Kind
	// Parent is the index in [Facts].Nodes of the parent node, -1 for the
	// root element.
	Parent int
	// Tag is the lower-case tag name of an element, or "::before",
	// "::after" or "::marker" for a pseudo-element. Text nodes have none.
	Tag string

	// HasBox is true when the node generates a box (display: none and
	// display: contents do not; visibility: hidden and opacity: 0 keep
	// theirs). Box is the union of the node's fragments' border boxes in
	// document coordinates, in CSS px, with transforms applied as
	// getBoundingClientRect does.
	HasBox bool
	Box    onerender.Rect
	// PaintOrder is the paint order of the node's box: boxes painted
	// together share a value, and a larger value paints later. Stacking is
	// true when the box begins a stacking context. Both are set with HasBox.
	// The root element is 1. A positioned box, stacking context or clipping
	// box is a layer numbered in the order its first item is painted; a
	// layer that paints nothing shares its parent layer's number.
	PaintOrder int
	Stacking   bool

	// HasText is true on an element with no element children and some
	// non-blank direct text that was painted; the two facts below are about
	// that text. TextOpacity is the product of the opacities of the groups
	// enclosing the text. HasBackground is true when one colour can stand
	// for what lies behind the text, composited over white; it is false
	// when an image, inline SVG, backdrop filter, filter, mask or blend
	// mode lies in the way, or the scan limit was reached.
	HasText       bool
	TextOpacity   float32
	HasBackground bool
	Background    RGB

	// Styles are the serialized computed values requested in [Options].
	Styles map[string]string

	// InputValue is the value of an input element (set with
	// HasInputValue); TextValue the text of a textarea (HasTextValue).
	// Checked is the state of a checkbox or radio button and Selected that
	// of an option.
	InputValue    string
	HasInputValue bool
	TextValue     string
	HasTextValue  bool
	Checked       bool
	Selected      bool

	// Text is the data of a text node, and for a pseudo-element the text it
	// generates.
	Text string
	// TextBoxes are the laid-out pieces of a text node, in layout order.
	TextBoxes []onerender.TextBox
}

// Facts are the rendered facts of a page: its nodes in document order,
// generated pseudo-elements in the place they sit among their host's
// children, text nodes included.
type Facts struct {
	Nodes []Node
}

// FromPage lays the page out if needed, paints it, and returns its facts.
// It is the whole happy path: load a document into a page, then call this.
// The page's scroll offsets and interactive state (hover, focus, form
// values) show in the facts. The page is not changed apart from laying out.
func FromPage(p *onerender.Page, o *Options) (*Facts, error) {
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
		return nil, fmt.Errorf("accessibility: paint: %w", err)
	}
	return FromLayout(p, l, o)
}

// FromLayout returns the facts of a page that the host already laid out and
// painted into l (with [onerender.Page.Paint] at the page's present scroll
// offsets, no clipping to anything but the viewport). It reads the page and
// the list and changes neither.
func FromLayout(p *onerender.Page, l *onerender.DisplayList, o *Options) (*Facts, error) {
	var opt Options
	if o != nil {
		opt = *o
	}
	if opt.MaxNodes <= 0 {
		opt.MaxNodes = DefaultMaxNodes
	}
	if opt.BackgroundScanLimit <= 0 {
		opt.BackgroundScanLimit = DefaultBackgroundScanLimit
	}
	p.Layout()
	b := &builder{p: p, t: p.Tree(), l: l, o: &opt}
	if err := b.collect(); err != nil {
		return nil, err
	}
	b.paintFacts()
	b.textFacts()
	b.styles()
	return &Facts{Nodes: b.nodes}, nil
}

// FromHTML parses an HTML document, loads it into a new page with the page
// options po and returns the facts of the laid-out result together with the
// page, so the caller can query it further.
func FromHTML(html []byte, po onerender.Options, o *Options) (*Facts, *onerender.Page, error) {
	doc, err := onehtml.ParseBytes(html)
	if err != nil {
		return nil, nil, fmt.Errorf("accessibility: parse: %w", err)
	}
	p := onerender.NewPage(po)
	if err := p.LoadDocument(doc); err != nil {
		return nil, nil, fmt.Errorf("accessibility: load: %w", err)
	}
	f, err := FromPage(p, o)
	return f, p, err
}
