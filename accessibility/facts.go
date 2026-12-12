package accessibility

import (
	"context"
	"fmt"
	"image/color"
	onehtmla11y "recursiveai.org/go/onehtml/accessibility"
	"strconv"
	"strings"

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

// Options tune what [FromPage], [FromLayout] and [FromHTML] collect. They are
// passed by value and the zero value is valid: no computed styles, default
// limits.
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
	// Page holds the page options [FromHTML] creates its page with: the
	// viewport, fonts, resolver, base address, media preferences and limits.
	// The zero value is a 1280 by 720 viewport with every registered font
	// package. The other functions take a page you made and ignore it.
	Page onerender.Options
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

// FormatRGB serializes the colour as a browser does, ignoring alpha:
// rgb(r, g, b).
func FormatRGB(c color.NRGBA) string {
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
	Background    color.NRGBA

	// Styles are the serialized computed values requested in [Options], by
	// property name. Iterating a map has no fixed order; for a stable one
	// walk [Options].Styles (or [StandardStyles]) and look each name up.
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

	// Editable is true on an element or text node whose content the user can
	// edit: inside a contenteditable host and outside a contenteditable
	// false island. EditingHost is true on the host itself.
	Editable    bool
	EditingHost bool

	// Live is the live region setting of an element inside a live region, or
	// the region's own: "polite" or "assertive", from aria-live or the
	// implicit setting of the alert, log and status roles (WAI-ARIA 1.2
	// section 6.6.3, container-live). It is empty outside every region and
	// under aria-live="off". LiveRoot is true on the element that is the
	// region; LiveAtomic and LiveRelevant are the region's container-atomic
	// and container-relevant as seen from this element (relevant is a
	// space-separated list, "additions text" by default). Busy is
	// container-busy: the element or an ancestor states aria-busy="true".
	Live         string
	LiveRoot     bool
	LiveAtomic   bool
	LiveRelevant string
	Busy         bool
	// HasCaret is true on the one node that holds the focus end of the
	// selection of a focused editing host: a text node (CaretOffset is a
	// UTF-16 offset into Text) or an element (CaretOffset is a child index).
	// When the selection is not collapsed HasSelectionAnchor is set on the
	// same node, with the anchor's node and offset.
	HasCaret            bool
	CaretOffset         int
	HasSelectionAnchor  bool
	SelectionAnchorNode onerender.NodeID
	SelectionAnchor     int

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

	byID map[onerender.NodeID]int
}

func (f *Facts) index() {
	f.byID = make(map[onerender.NodeID]int, len(f.Nodes))
	for i := range f.Nodes {
		if n := &f.Nodes[i]; n.Kind != KindPseudo {
			f.byID[n.ID] = i
		}
	}
}

// Node returns the facts of the element or text node with the given id, or
// false when the page has no such node. A pseudo-element has no id of its own
// (it carries its host's); find those in [Facts.Nodes]. The pointer is valid
// as long as the Facts value is, and the lookup is safe for concurrent use.
func (f *Facts) Node(id onerender.NodeID) (*Node, bool) {
	i, ok := f.byID[id]
	if !ok {
		return nil, false
	}
	return &f.Nodes[i], true
}

// FromPage lays the page out if needed, paints it, and returns its facts.
// It is the whole happy path: load a document into a page, then call this.
// The page's scroll offsets and interactive state (hover, focus, form
// values) show in the facts. The page is not changed apart from laying out:
// the painting it does goes to a list of its own, and the page's diagnostics
// are not touched.
func FromPage(p *onerender.Page, o Options) (*Facts, error) {
	return FromPageContext(context.Background(), p, o)
}

// FromPageContext is [FromPage] that stops when ctx is done and returns the
// context's error. Layout and painting poll the context; collecting the facts
// checks it between steps. A nil ctx never cancels.
func FromPageContext(ctx context.Context, p *onerender.Page, o Options) (*Facts, error) {
	if err := p.LayoutContext(ctx); err != nil {
		return nil, err
	}
	l := onerender.NewDisplayList()
	if err := p.PaintContext(ctx, l, onerender.PaintOptions{}); err != nil {
		return nil, fmt.Errorf("accessibility: paint: %w", err)
	}
	return fromLayout(ctx, p, l, o, nil)
}

// FromLayout returns the facts of a page that the host already laid out and
// painted into l (with [onerender.Page.Paint] at the page's present scroll
// offsets, no clipping to anything but the viewport). It reads the page and
// the list and changes neither.
func FromLayout(p *onerender.Page, l *onerender.DisplayList, o Options) (*Facts, error) {
	return fromLayout(context.Background(), p, l, o, nil)
}

// fromLayout collects the facts. tree, when not nil, is the accessibility
// tree of the page's document, which the live region facts read instead of
// building one.
func fromLayout(ctx context.Context, p *onerender.Page, l *onerender.DisplayList, opt Options, tree *onehtmla11y.AXTree) (*Facts, error) {
	if opt.MaxNodes <= 0 {
		opt.MaxNodes = DefaultMaxNodes
	}
	if opt.BackgroundScanLimit <= 0 {
		opt.BackgroundScanLimit = DefaultBackgroundScanLimit
	}
	if err := ctxErr(ctx); err != nil {
		return nil, err
	}
	p.Layout()
	b := &builder{p: p, t: p.Tree(), l: l, o: &opt, ax: tree}
	if err := b.collect(); err != nil {
		return nil, err
	}
	steps := []func(){b.paintFacts, b.textFacts, b.styles, b.caret, b.liveFacts}
	for _, step := range steps {
		if err := ctxErr(ctx); err != nil {
			return nil, err
		}
		step()
	}
	f := &Facts{Nodes: b.nodes}
	f.index()
	return f, nil
}

func ctxErr(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

// FromHTML parses an HTML document with the extra author style sheet css
// (either may be empty), loads it into a new page made with [Options].Page and
// returns the facts of the laid-out result. Strings and options match the
// one-call render in package render. html is a Go string, so it is read as
// UTF-8 whatever a <meta charset> says. A caller who wants to query the page
// further loads the document into a page and calls [FromPage].
func FromHTML(html, css string, o Options) (*Facts, error) {
	return FromHTMLContext(context.Background(), html, css, o)
}

// FromHTMLContext is [FromHTML] that stops when ctx is done. Loading the
// document is bounded by the page's limits and does not poll ctx.
func FromHTMLContext(ctx context.Context, html, css string, o Options) (*Facts, error) {
	if css != "" {
		html += "<style>" + strings.ReplaceAll(css, "</", `<\/`) + "</style>"
	}
	doc, err := onehtml.ParseBytes([]byte(html), onehtml.WithEncoding("utf-8"))
	if err != nil {
		return nil, fmt.Errorf("accessibility: parse: %w", err)
	}
	po := o.Page
	p := onerender.NewPage(po)
	if err := p.LoadDocument(doc); err != nil {
		return nil, fmt.Errorf("accessibility: load: %w", err)
	}
	return FromPageContext(ctx, p, o)
}
