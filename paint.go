package onerender

import (
	"context"
	"math"
	"sort"
)

// Painting turns the fragment tree into a display list in the paint order of
// CSS 2.2 Appendix E: for each stacking context, its own background and
// borders, descendant contexts with negative z-index, in-flow block
// backgrounds, floats, in-flow inline content, then z-index auto and zero
// positioned descendants and positive z-index contexts, with outlines last.
// A box that paints as if it made a context without making one (positioned
// with z-index auto, a float, an inline-block) paints atomically and hands its
// positioned and context-making descendants to the context around it.
//
// Coordinates in the list are viewport coordinates: scrolling is baked into
// the positions, so a scroll needs a repaint but no layout.

// PaintOptions configure [Page.Paint].
type PaintOptions struct {
	// Tags makes the list carry semantic tag scopes (roles from the HTML
	// element names). They never change what is drawn.
	Tags bool
	// ScrollPatch paints the content of every scroll container, and of the
	// viewport, inside a transform scope that holds its scroll offset, so
	// that [Page.PatchAnimations] can follow a scroll by replacing those
	// matrices instead of painting again. Offsets then apply in whole device
	// pixels, as a compositor scrolls. A container whose content cannot move
	// as one piece (it shows a scrollbar, holds a sticky box or a fixed or
	// local background, or an abspos box outside it) still makes
	// PatchAnimations ask for a new paint when it scrolls. The option has no
	// effect on paged output.
	ScrollPatch bool
}

// Item id parts: what an owner paints.
const (
	partBackdrop   = 1
	partShadow     = 2 // + index
	partBackground = 16
	partLayer      = 17 // + index (up to 200)
	partInset      = 220
	partBorder     = 230
	partBorderImg  = 231
	partOutline    = 232
	partText       = 240
	partTextShadow = 241
	partTextTurn   = 242
	partDeco       = 250
	partEmphasis   = 254
	partImage      = 260
	partScroll     = 270
	partScrollOff  = 271
	partClip       = 280
	partEffect     = 290
	partTag        = 300
	partSelection  = 360
	partSpelling   = 364
	partSelText    = 362
	partSelClip    = 363
	partSpellClip  = 365
	partPreedit    = 366
	partMask       = 310
	partMarker     = 320
	partColumnRule = 330
	partGapRule    = 331
)

type scopeKind uint8

const (
	scopeClip scopeKind = iota
	scopeTag
	// scopeScroll is the transform that carries a scroll container's content
	// by the negative of its scroll offsets; r.X and r.Y hold them.
	scopeScroll
)

// scopeNode is one clip or tag scope of the chain an op is painted inside;
// the chain is a linked list from the innermost scope outward.
type scopeNode struct {
	parent *scopeNode
	depth  int
	kind   scopeKind
	node   NodeID
	// clip
	r   Rect
	rad Radii
	// shape, when set, clips to a shaped padding edge instead of r and rad.
	shape *Path
	// plane is the member of a 3D rendering context whose content space the
	// clip is in (NoNode outside one).
	plane NodeID
	// tag
	role TagRole
	alt  string
	link string
	lang string
	cs   [2]int
	// elem is the element name the tag was made for; scope the scope
	// attribute of a th.
	elem  string
	scope string
	// scroll
	frag  *Fragment
	baked bool
	// bandState says whether the visible band of the scope's content is
	// known (1) or cannot be trusted (2), and bandLo and bandHi hold it, see
	// cullBand. cullM is, on a scroll scope, the margin content was left out
	// beyond (0 when none was).
	bandState      uint8
	bandLo, bandHi float64
	cullM          float64
}

type opKind uint8

const (
	opBox opKind = iota
	opInlineBox
	opText
	opReplaced
	opOutline
	opScrollbars
	opLineBG // the ::first-line background behind a first line
	opMarker
	opCollBorder   // the collapsed borders of a table cell, painted after the table's blocks
	opResizeHandle // a resize handle, above everything its stacking context paints
	opCaret        // the caret of the focused text control, over its content
)

// paintOp is one deferred piece of painting at a position in the context's
// space.
type paintOp struct {
	kind  opKind
	f     *Fragment
	x, y  float64 // border-box origin of f in the context's space
	sc    *scopeNode
	first bool // the first piece of an inline box
	last  bool
	late  bool  // opBox of a cell whose collapsed borders come in a separate op
	seg   int32 // opReplaced of an svg cut around foreignObject elements: the piece it draws
}

type scEnt struct {
	pseudo bool
	ops    []paintOp
	hp     *[]paintOp // the pooled holder of ops
	f      *Fragment
	ox, oy float64
	z      int
	order  int
	sc     *scopeNode
}

type scLists2 struct {
	neg, zero, pos []scEnt
	out            []paintOp
	// noFirst says the first op is not the context root's own decoration: the
	// lists are a later piece of a plane cut around its children.
	noFirst bool
}

type painter struct {
	// salt is mixed into every item id: the ids of a nested document differ
	// from the embedder's.
	salt ItemID
	// fadeStretch is set while the image of a cross-fade() is drawn: it fills
	// the box whatever its shape.
	fadeStretch bool
	// run is the stretch of lines being emitted, see paint_patch.go; runsOff
	// stops it being noted.
	run runNote
	// recs, when set, receives a record of every op emitted, see
	// displaylist_patch.go; recBad says an op was met that a patch cannot
	// stand in for.
	recs           *[]opRec
	recBad         bool
	recBuf         []opRec // working space of a patch
	pendRun        bool
	runsOff        bool
	skipCollBorder bool // paintBorder draws nothing: a cell's collapsed borders paint later
	p              *Page
	skipInk        map[skipKey]skipInk  // ink extent of lines, see text_skipspaces.go
	ink            map[inkKey]*glyphInk // outlines of glyphs met by skip-ink, see text_skipink.go
	l              *DisplayList
	dpr            float64
	tags           bool
	// cull is set when a paint may leave out what lies far outside the clip
	// of a long scroller, see paint_cull.go; nocull counts the open contexts
	// inside which it may not.
	cull   bool
	nocull int
	// sp is set while a list is painted with [PaintOptions.ScrollPatch].
	sp   *scrollInfo
	seen []bool
	// cuts holds the pieces of the svg boxes cut around foreignObject
	// elements, see foreign_order.go.
	cuts map[*Box]*svgCuts
	// inlineClipRef holds the clip-path reference box of the first fragment
	// of each inline box that has been cut so far, see pushClipShape.
	inlineClipRef map[NodeID]Rect
	seq           []uint16
	order         int
	depth         int
	open          []openScope
	floor         int
	// base is the scope chain open at the floor: scopes of the enclosing
	// contexts, already pushed outside any transform or group this context
	// opened, so ops inside never push them again.
	base *scopeNode
	vpW  float64
	vpH  float64
	sx   float64
	sy   float64
	used map[ItemID]struct{}
	pool *paintPool
	// bgNode is the element whose background paints on the canvas.
	canvasFrom NodeID
	// pageBox is the page being painted, nil outside paged output.
	pageBox   *PageBox
	rank      []int32
	blendIn   []bool
	blendDone bool
	sv        *selView // the document selection, resolved once per paint
	fieldMemo map[segKey][]int32
	svDone    bool
	spell     map[NodeID][][2]int // the marked ranges of text nodes, resolved once per paint
	spellDone bool
	findDone  bool
	find      *findPaint
	spellMemo map[segKey][]int32
	ell       map[*Fragment]map[*Fragment]ellCut
	// clampEll maps the last line a line-clamped container shows to the
	// ellipsis that ends it; clampLast maps it to its last text fragment.
	clampEll  map[*Fragment]string
	clampLast map[*Fragment]*Fragment
	// vcut is the ellipsis cut of the text fragment a vertical line paints in
	// its turned frame, where the fragment is a copy the cuts are not keyed
	// by; vcutSet says it applies.
	vcut    ellCut
	vcutOK  bool
	vcutSet bool
	// ctx is polled as ops are emitted; err is set once it is done and ends
	// the painting.
	ctx   context.Context
	err   error
	polls int
	// pageRoot stands for the root fragment while a page of a paginated
	// document is painted.
	pageRoot *Fragment
	// canvasInRoot says the root's own effects apply to the canvas, which the
	// root's context then paints.
	canvasInRoot bool
	// xform counts the transformed contexts being painted.
	xform int
	// rootBars holds the viewport's scrollbars while the root's effects are
	// open: they belong to the viewport, not to the root element, so opacity,
	// filters and the like leave them alone.
	rootBars []paintOp
	// canvasRoot is the root element's own box: the background positioning
	// area of the canvas background is that box, while the painting area is
	// the whole canvas (CSS Backgrounds 3 section 2.11.2).
	canvasRoot    boxGeom
	hasCanvasRoot bool
	// ctxNode is the element of the stacking context being collected, and
	// deferred holds positioned boxes found under it whose own stacking
	// context is a deeper one, until that context is collected.
	ctxNode NodeID
	// planeNode is the member of a 3D rendering context being built, and
	// chainPlanes the members while the clips that enclose a plane are opened
	// (see openPlaneChain).
	planeNode   NodeID
	chainPlanes []*plane3D
	deferred    map[NodeID][]deferredEnt
	// p3 is set while the planes of a 3D rendering context are built: the
	// stacking contexts that join it are set aside there.
	p3 *ctx3D
}

// deferredEnt is a positioned or stacking box reached through its containing
// block, which sits outside the stacking context its element belongs to.
type deferredEnt struct {
	f      *Fragment
	ox, oy float64
}

// poll reports whether painting must stop: the caller's context is done. It
// looks at the context once in 256 calls.
func (q *painter) poll() bool {
	if q.err != nil {
		return true
	}
	if q.ctx == nil {
		return false
	}
	if q.polls++; q.polls&255 != 0 {
		return false
	}
	q.err = q.ctx.Err()
	return q.err != nil
}

// rootFrag is the fragment that plays the root element.
func (q *painter) rootFrag() *Fragment {
	if q.pageRoot != nil {
		return q.pageRoot
	}
	return q.p.root
}

type openScope struct {
	n  *scopeNode
	ok bool
}

// Paint lays the page out if needed and paints it into l, which it clears
// first. The list is in viewport coordinates at the current scroll offsets.
// It returns an error only when a list limit stops the painting (the list then
// holds what fit and is valid).
func (p *Page) Paint(l *DisplayList, opts PaintOptions) error {
	return p.PaintContext(context.Background(), l, opts)
}

// PaintContext is [Page.Paint] that stops when ctx is done, returning
// ctx.Err() with l cleared. A nil ctx never cancels. Nesting that would take
// the list past [ListMaxScopeDepth] open scopes is cut off: the deeper effects
// are not painted and a [DiagLimitExceeded] diagnostic is noted.
func (p *Page) PaintContext(ctx context.Context, l *DisplayList, opts PaintOptions) error {
	err := p.paintContext(ctx, l, opts)
	if err == nil && p.paged == nil {
		// The part of the list a host looks at: pixels outside it are never
		// shown, so a scroll's copy of the old frame need not hold them.
		l.view = Rect{0, 0, p.opts.Width, p.opts.Height}
	}
	return err
}

func (p *Page) paintContext(ctx context.Context, l *DisplayList, opts PaintOptions) error {
	if err := p.LayoutContext(ctx); err != nil {
		l.Clear()
		return err
	}
	mk, ok := p.paintMarkFor(l, opts)
	steady := false
	if !ok {
		// Animations that only turn and fade run beside the page: a list
		// painted in their company is kept in step by patching them, so a
		// change of something else is still patched in place (a caret
		// blinking in a field beside a spinner).
		if am, aok := p.animMarkFor(l, opts); aok {
			mk, ok, steady = am, true, true
		}
	}
	if ok && l.paintedBy == p && len(l.nested) > 0 && !nestedUnchanged(ctx, l, opts) {
		ok = false // a nested document has moved on; nothing patches its items
	}
	if ok && l.paintedBy == p && l.animMarked != steady {
		ok = false // the list was painted for the other kind of page
	}
	if ok && l.paintedBy == p && l.mark == mk {
		// Nothing a paint reads has moved since this list was painted, and
		// nobody has touched the list: it is what a paint would make.
		if !steady {
			return nil
		}
		if !p.PatchAnimations(l, nil) {
			if mk, ok := p.animMarkFor(l, opts); ok {
				l.mark = mk
			}
			return nil
		}
	} else if ok && l.paintedBy == p && l.mark.layouts != mk.layouts && l.mark.withLayouts(mk.layouts).withCaret(mk.caret) == mk && p.patchLines(l, opts) {
		// Only lines of plain blocks changed, and they are painted over the
		// items they made; the caret, if it moved, follows.
		if l.mark.caret != mk.caret && !p.patchCaret(l) {
			l.paintedBy = nil
		} else if steady {
			if p.PatchAnimations(l, nil) {
				l.paintedBy = nil
			} else if mk, ok := p.animMarkFor(l, opts); ok {
				l.mark = mk
			}
		} else if mk, ok := p.paintMarkFor(l, opts); ok {
			l.mark = mk
		}
		if l.paintedBy == p {
			return nil
		}
	} else if ok && !steady && l.paintedBy == p && l.mark.recol != mk.recol && l.mark.withRecol(mk.recol) == mk && p.patchRecolour(l, opts) {
		// Only colours changed, in boxes whose layout did not: their ops are
		// painted again where their items stand.
		if mk, ok := p.paintMarkFor(l, opts); ok {
			l.mark = mk
		}
		return nil
	} else if ok && !steady && l.paintedBy == p && l.mark.edit != mk.edit && l.mark.withEdit(mk.edit).withCaret(mk.caret).withCtls(mk.ctls) == mk && p.patchEdit(l, opts, mk) {
		// A block was laid out alone: the items of what it holds are painted
		// again where they stand and the boxes it moved are shifted.
		if mk, ok := p.paintMarkFor(l, opts); ok {
			l.mark = mk
		} else {
			l.paintedBy = nil
		}
		if l.paintedBy == p {
			return nil
		}
	} else if ok && l.paintedBy == p && l.mark.caret != mk.caret && l.mark.withCaret(mk.caret) == mk && p.patchCaret(l) {
		// Only the blink of an editing host's caret has moved: the caret is
		// the last item, so it comes off or goes on and nothing is painted
		// again, however large the page.
		if !steady {
			if mk, ok := p.paintMarkFor(l, opts); ok {
				l.mark = mk
			}
			return nil
		}
		if !p.PatchAnimations(l, nil) {
			if mk, ok := p.animMarkFor(l, opts); ok {
				l.mark = mk
			}
			return nil
		}
	}
	if done, err := p.paintViewTransition(ctx, l, opts); done {
		return err
	}
	l.Clear()
	p.fullPaints++
	p.pp.reset()
	p.pedit.reset()
	if p.anim != nil {
		p.anim.beginPaint()
	}
	if p.ppool == nil {
		p.ppool = &paintPool{}
	}
	q := &painter{p: p, l: l, dpr: p.opts.DevicePixelRatio, tags: opts.Tags, pool: p.ppool, ctx: ctx}
	q.runsOff = p.focusedHost() == NoNode || p.paged != nil
	if p.paged == nil && !opts.Tags && !opts.ScrollPatch {
		q.recs = &l.os.recs
	}
	q.cull = p.cullAllowed(opts, q.runsOff)
	if q.dpr <= 0 {
		q.dpr = 1
	}
	if opts.ScrollPatch && p.paged == nil {
		q.sp = l.beginScrollPatch(p)
	}
	if p.root == nil || p.root.Box == nil {
		return nil
	}
	p.paintBody(q, true)
	if q.recs != nil {
		o := &l.os
		o.ok = !q.recBad && !q.canvasInRoot && !l.frames && l.err == nil
		o.canvasFrom = q.canvasFrom
		o.cull = q.cull
		p.captureCtls(l)
	}
	p.mediaPainted()
	if p.anim != nil {
		p.anim.endPaint()
	}
	if q.err != nil {
		l.Clear()
		return q.err
	}
	err := l.settleErr()
	p.scanImageVisibility(l)
	for i := range l.nested {
		n := &l.nested[i]
		n.mark, n.ok = n.page.paintMarkFor(l, opts)
	}
	if mk, ok := p.paintMarkFor(l, opts); ok && err == nil {
		l.paintedBy, l.mark, l.animMarked = p, mk, false
	} else if mk, ok := p.animMarkFor(l, opts); ok && err == nil {
		l.paintedBy, l.mark, l.animMarked = p, mk, true
	}
	return err
}

// nestedMark is the state of one nested document a list was painted with; ok
// is false when a mark cannot cover it (see [Page.paintMarkFor]).
type nestedMark struct {
	page *Page
	mark paintMark
	ok   bool
}

// nestedUnchanged reports whether every nested document drawn into l would
// paint as it did. A nested document is scrolled, edited, hovered and animated
// on its own, which the state of the embedding page does not show. Work a
// nested page has not done yet is done first, as the embedding page's is.
func nestedUnchanged(ctx context.Context, l *DisplayList, opts PaintOptions) bool {
	for i := range l.nested {
		n := &l.nested[i]
		if !n.ok || n.page.LayoutContext(ctx) != nil {
			return false
		}
		if mk, ok := n.page.paintMarkFor(l, opts); !ok || mk != n.mark {
			return false
		}
	}
	return true
}

// paintBody paints the page's canvas and stacking contexts through q into
// q's list. The top-level paint and a nested document's both come here.
func (p *Page) paintBody(q *painter, popup bool) {
	n := p.tree.Len() + 1
	q.pool.begin(q, n)
	q.vpW, q.vpH = p.opts.Width, p.opts.Height
	q.sx, q.sy = p.scrollX, p.scrollY
	// The root element's opacity, filter, clip and mask apply to the canvas background
	// too (Compositing 1 section 3.1, page backdrop), so the canvas is then
	// painted inside the root's effect scopes.
	rs := p.root.Box.Style
	q.canvasInRoot = rs.Opacity < 1 || len(rs.Paint.Filter) > 0 || rs.Paint.Clip != nil || len(rs.Paint.Masks) > 0
	if !q.canvasInRoot {
		q.paintCanvas()
	}
	if q.recs != nil {
		q.l.os.canvas = [2]int32{0, int32(len(q.l.items))}
	}
	q.paintContext(p.root, 0, 0, nil)
	for len(q.open) > 0 {
		q.popOpen()
	}
	if q.recs != nil {
		q.l.os.bodyEnd = int32(len(q.l.items))
	}
	if popup {
		q.paintMediaMenu()
		q.paintPopup()
		q.paintBubble()
		q.paintCaret()
	}
}

// paintMark is what a paint reads besides the fragment tree and the list.
type paintMark struct {
	layouts int
	pgen    int
	// recol counts the recolourings the page made in place.
	recol int
	// edit counts the layouts of one block alone, which a patch follows.
	edit    int
	scroll  uint64
	fonts   int
	stamp   uint64
	tags    bool
	dpr     float64
	vw, vh  float64
	ctl     uint64 // the signature of interaction state
	ctls    uint64 // the sum of what each control paints from
	images  int
	scrollP bool
	caret   caretMark
}

// caretMark is the state of an editing host's caret as a paint reads it: the
// blink phase and the place it stands at. A change of it alone is patched into
// a list rather than painted again.
type caretMark struct {
	on  bool
	pos uint64
}

// caretMark returns the state of the caret of the focused editing host or
// text control: zero when there is none or the selection is a range.
func (p *Page) caretMark() caretMark {
	if p.focusedHost() == NoNode || p.sel == nil || p.sel.anchor != p.sel.focus {
		if id, c := p.caretField(); c != nil {
			return caretMark{p.CaretVisible(), uint64(sigOffset.u(uint64(c.caretOffset())).u(uint64(id)))}
		}
		return caretMark{}
	}
	f := p.sel.focus
	return caretMark{p.CaretVisible(), uint64(sigOffset.u(uint64(f.Node)).u(uint64(f.Offset)).u(uint64(p.focusedHost())))}
}

// withLayouts is m with its layout count set to n.
func (m paintMark) withLayouts(n int) paintMark {
	m.layouts = n
	return m
}

// withRecol is m with its recolour count set to n.
func (m paintMark) withRecol(n int) paintMark {
	m.recol = n
	return m
}

// withEdit is m with its count of layouts of one block alone set to n.
func (m paintMark) withEdit(n int) paintMark {
	m.edit = n
	return m
}

// withCtls is m with the sum of what its controls paint from set to n.
func (m paintMark) withCtls(n uint64) paintMark {
	m.ctls = n
	return m
}

// withCaret is m with its caret state set to c.
func (m paintMark) withCaret(c caretMark) paintMark {
	m.caret = c
	return m
}

// paintMarkFor returns the mark of the page as a paint into l would see it;
// ok is false when the page has state a mark does not cover (animations,
// which move with the clock; paged output), so every paint is made afresh.
func (p *Page) paintMarkFor(l *DisplayList, opts PaintOptions) (paintMark, bool) {
	if !p.anim.idle() || p.paged != nil || p.tree.dirty {
		return paintMark{}, false
	}
	return p.markOf(l, opts), true
}

// animMarkFor is paintMarkFor for a page whose animations are all running
// ones the engine can keep a list in step with ([Page.PatchAnimations]): none
// is driven by a timeline, held after its end or waiting to report an event.
func (p *Page) animMarkFor(l *DisplayList, opts PaintOptions) (paintMark, bool) {
	if p.paged != nil || p.tree.dirty || !p.animSteady() {
		return paintMark{}, false
	}
	return p.markOf(l, opts), true
}

// animSteady reports whether the page has running animations and nothing
// else of the engine's: none is driven by a timeline, held after its end or
// waiting to report an event, and no view transition runs.
func (p *Page) animSteady() bool {
	e := p.anim
	return e != nil && p.vt == nil && len(e.list) > 0 && e.holds == 0 && !e.tlAny && len(e.events) == 0
}

// markOf reads the state a paint reads.
func (p *Page) markOf(l *DisplayList, opts PaintOptions) paintMark {
	gen := 0
	if p.fonts != nil && p.fonts.host != nil {
		gen = p.fonts.host.gen
	}
	ctlBase, ctlSum := p.controlSigParts()
	return paintMark{p.layouts - p.recolLayouts - p.editLayouts, p.imageGen(), p.paintGen, p.editLayouts, p.scrollGen, gen, l.stamp, opts.Tags, p.opts.DevicePixelRatio, p.opts.Width, p.opts.Height, ctlBase, ctlSum, len(p.imgs.list), opts.ScrollPatch, p.caretMark()}
}

// uid makes an item id for an owner and part, bumping the sub-index when the
// id is taken so an id is never used twice in a list.
func (q *painter) uid(owner NodeID, part int, sub int) ItemID {
	id := MakeItemID(uint32(owner), uint16(part), uint16(sub)) ^ q.salt
	for {
		if _, dup := q.used[id]; !dup && !(q.l.frames && q.l.Find(id) >= 0) {
			q.used[id] = struct{}{}
			return id
		}
		sub++
		id = MakeItemID(uint32(owner), uint16(part), uint16(sub)) ^ q.salt
	}
}

// layoutUnit is v as a browser's layout stores it: a multiple of 1/64 device
// pixel, cut toward zero. A box that ends at 60.5 as floating point sums
// (40.2 + 20.3) ends at 60.48 in layout units and so snaps to 60, not 61. The
// small bias keeps sums that are meant to be exact from falling a unit short.
func layoutUnit(v, dpr float64) float64 {
	const bias = 1e-6
	d := float64(v * dpr)
	if d < 0 {
		return -math.Floor(float64(-d*64)+bias) / 64 / dpr
	}
	return math.Floor(float64(d*64)+bias) / 64 / dpr
}

// snap moves a coordinate to the nearest device pixel, halves rounding up.
func (q *painter) snap(v float64) float64 {
	return math.Floor(float64(layoutUnit(v, q.dpr)*q.dpr)+0.5) / q.dpr
}

// snapRect snaps each edge of a rectangle on its own; the far edge is the sum
// of the origin and the size in layout units.
func (q *painter) snapRect(x, y, w, h float64) Rect {
	x, y, w, h = layoutUnit(x, q.dpr), layoutUnit(y, q.dpr), layoutUnit(w, q.dpr), layoutUnit(h, q.dpr)
	x0, y0 := q.snap(x), q.snap(y)
	x1, y1 := q.snap(x+w), q.snap(y+h)
	// A box with some size never snaps away: browsers paint at least one
	// pixel of it.
	if w > 0 && x1 <= x0 {
		x1 = x0 + 1/q.dpr
	}
	if h > 0 && y1 <= y0 {
		y1 = y0 + 1/q.dpr
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

// ---- scope chain ----

func (q *painter) setChain(target *scopeNode) {
	var buf [ListMaxScopeDepth + 2]*scopeNode
	n := 0
	for t := target; t != nil && t != q.base && n < len(buf); t = t.parent {
		buf[n] = t
		n++
	}
	// buf[n-1] is the outermost
	k := 0
	for k < n && q.floor+k < len(q.open) && q.open[q.floor+k].n == buf[n-1-k] {
		k++
	}
	for len(q.open) > q.floor+k {
		q.popOpen()
	}
	for i := k; i < n; i++ {
		q.pushScope(buf[n-1-i])
	}
}

func (q *painter) pushScope(s *scopeNode) {
	l := q.l
	ok := false
	if len(l.stack) < ListMaxScopeDepth-12 {
		l.SetNode(s.node)
		switch s.kind {
		case scopeClip:
			id := q.uid(s.node, partClip, 0)
			if q.chainPlanes != nil && s.plane != NoNode {
				if m := q.planeClip(s); m != nil {
					s = m
				}
			}
			if s.shape != nil {
				ok = l.PushClipPath(id, *s.shape, FillNonZero) == nil
			} else if s.rad.IsZero() {
				ok = l.PushClipRect(id, s.r) == nil
			} else {
				ok = l.PushClipRoundedRect(id, s.r, s.rad) == nil
			}
		case scopeScroll:
			id := q.uid(s.node, partScrollOff, 0)
			if ok = l.PushTransform(id, Matrix{1, 0, 0, 1, s.r.X, s.r.Y}) == nil; ok && q.sp != nil {
				q.sp.recs = append(q.sp.recs, scrollRec{id: id, f: s.frag, x: s.r.X, y: s.r.Y, y0: s.r.Y, baked: s.baked, scope: s})
			}
		case scopeTag:
			if q.tags {
				ok = l.BeginTag(q.uid(s.node, partTag, 0), TagData{Role: s.role, Element: s.elem, Alt: s.alt, Link: s.link, Lang: s.lang, Scope: s.scope, ColSpan: s.cs[0], RowSpan: s.cs[1]}) == nil
			}
		}
	} else {
		// Deeper scopes are not opened; what they would hold is painted
		// unclipped, and the cut is noted (the list holds ListMaxScopeDepth).
		if s.kind == scopeClip || s.kind == scopeScroll || q.tags {
			q.p.limitHit("paint nesting")
		}
	}
	if !ok && s.kind == scopeScroll && q.sp != nil {
		q.sp.all = true
	}
	q.open = append(q.open, openScope{s, ok})
}

func (q *painter) popOpen() {
	o := q.open[len(q.open)-1]
	q.open = q.open[:len(q.open)-1]
	if !o.ok {
		return
	}
	switch o.n.kind {
	case scopeClip:
		q.l.PopClip()
	case scopeTag:
		q.l.EndTag()
	case scopeScroll:
		q.l.PopTransform()
	}
}

// ---- canvas ----

func (q *painter) paintCanvas() {
	w, h := q.canvasExtent()
	if q.sp != nil {
		// A canvas with a plain colour covers the same pixels wherever the
		// viewport has scrolled to; paintCanvasIn moves it with the scroll when
		// it has images.
		q.paintCanvasIn(Rect{0, 0, w, h})
		return
	}
	q.paintCanvasIn(Rect{-q.sx, -q.sy, w, h})
}

// canvasExtent is how far the canvas background reaches: the viewport, or the
// document when it is larger. The document's extent is the scrollable
// overflow of the root unless the fragment index (built by queries) knows
// better.
func (q *painter) canvasExtent() (w, h float64) {
	w, h = math.Max(q.vpW, q.p.docW), math.Max(q.vpH, q.p.docH)
	if r := q.p.root; r != nil && r.scr != nil {
		w, h = math.Max(w, r.scr.sw), math.Max(h, r.scr.sh)
	}
	return w, h
}

// paintCanvasIn paints the background propagated to the canvas over area.
func (q *painter) paintCanvasIn(area Rect) {
	p := q.p
	root := p.root
	rn := root.Node
	src := rn
	st := root.Box.Style
	if st.Display == DisplayNone {
		// A root that generates no box propagates nothing.
		return
	}
	if !hasBackground(st) && root.Box.Kind != BoxReplaced {
		// The body's background paints on the canvas when the root has none
		// (CSS Backgrounds 3 section 2.11.2); a root replaced by its content
		// makes no body box to take it from (CSS Generated Content 3 section 2).
		for c := p.tree.FirstChild(rn); c != NoNode; c = p.tree.NextSibling(c) {
			if p.tree.Kind(c) == NodeElement && p.tree.Tag(c) == "body" {
				// Containment on the root or the body disables this
				// (CSS Containment 2 section 2).
				if bs := p.tree.Style(c); bs != nil && hasBackground(bs) && bs.Display != DisplayNone && bs.Display != DisplayContents && !stopsBodyPropagation(st) && !stopsBodyPropagation(bs) {
					src = c
				}
				break
			}
		}
	}
	q.canvasFrom = NoNode
	// A nested document whose scheme is the one of its embedding element
	// leaves the canvas transparent (CSS Color Adjust 1 section 2.2).
	forcedCanvas := p.forcedOn(st) && !hasBackground(st) && p.fdepth == 0
	dark := usedDarkScheme(st.ColorScheme, p.opts.DarkScheme)
	if (dark || forcedCanvas) && !hasBackground(st) && !(p.fdepth > 0 && p.opts.DarkScheme) {
		// A dark root with no background of its own paints the dark canvas
		// colour over the whole canvas (CSS Color Adjust 1 section 2.2;
		// Canvas is #121212 in the browser's dark scheme).
		cw, ch := q.canvasExtent()
		area := Rect{-q.sx, -q.sy, cw, ch}
		if q.sp != nil {
			area.X, area.Y = 0, 0
		}
		q.l.SetNode(rn)
		canvas := Color{R: 18.0 / 255, G: 18.0 / 255, B: 18.0 / 255, A: 1}
		if p.opts.FormTheme == FormThemeIOS {
			// Safari on iOS paints the dark scheme on black, unless the host
			// names its own Canvas.
			canvas = rgb8(0, 0, 0)
			for k := range p.opts.mediaOf().SystemColors {
				if asciiLower(k) == "canvas" {
					canvas = p.systemColor("canvas", true)
				}
			}
		}
		if forcedCanvas {
			// Forced colors mode: the canvas is the Canvas system colour.
			canvas = p.systemColor("canvas", dark)
		}
		q.l.FillRect(q.uid(rn, partBackground, 900), area, SolidPaint(canvas))
	}
	if src == NoNode {
		return
	}
	cst := p.tree.Style(src)
	if cst == nil || !hasBackground(cst) {
		return
	}
	q.canvasFrom = src
	q.l.SetNode(src)
	if q.sp != nil && len(cst.Paint.Layers) > 0 {
		// Images are placed against the scrolled root.
		area.X, area.Y = area.X-q.sx, area.Y-q.sy
		q.sp.all = true
	}
	if p.paged == nil && root.scr != nil {
		// The viewport's scrollbar gutters stay clear of the canvas
		// background (observed in browsers); a bar that shows is drawn over
		// them anyway.
		if rm := root.scr.room; rm.l > 0 || rm.r > 0 {
			if root.scr.bars.v {
				// A shown bar may be transparent, so the canvas stays under
				// it; only the mirrored gutter of both-edges is left clear.
				if st.WritingMode.Vertical() {
					rm = barRoom{}
				} else if st.Direction == DirectionRTL {
					rm.l = 0
				} else {
					rm.r = 0
				}
			}
			x0, x1 := math.Max(area.X, rm.l), math.Min(area.X+area.W, q.vpW-rm.r)
			area.X, area.W = x0, math.Max(0, x1-x0)
		}
	}
	g := boxGeom{bb: area, pb: area, cb: area}
	q.hasCanvasRoot = p.paged == nil
	if q.pageBox != nil && q.pageBox.hasCanvasBox {
		cb := q.pageBox.canvasBox
		cp := *root
		cp.W, cp.H = cb.W, cb.H
		q.hasCanvasRoot = true
		q.canvasRoot = q.geomOf(&cp, cb.X, cb.Y)
	} else if q.hasCanvasRoot {
		cp := *root
		if root.scr != nil {
			// A root with no extent on an axis positions the canvas
			// background against the scrollport on it, which keeps an image
			// from vanishing (observed in browsers).
			if cp.W <= 0 {
				cp.W = root.scr.cw
			}
			if cp.H <= 0 {
				cp.H = root.scr.ch
			}
		}
		q.canvasRoot = q.geomOf(&cp, root.X-q.sx, root.Y-q.sy)
	}
	q.paintBackground(src, cst, &g, true)
}

func hasBackground(st *Style) bool {
	return st.BackgroundColor.A > 0 || len(st.Paint.Layers) > 0
}

// ---- stacking contexts ----

// paintContext paints the stacking context rooted at f whose parent's
// border-box origin is (ox, oy) in the current space.
func (q *painter) paintContext(f *Fragment, ox, oy float64, sc *scopeNode) {
	q.paintCtx(f, ox, oy, sc, nil, nil)
}

// paintCtx paints a context. A plane of a 3D rendering context arrives with
// its content already built and its accumulated matrix; cut, when it is not
// empty, is the part of the plane to paint, in the plane's own space.
func (q *painter) paintCtx(f *Fragment, ox, oy float64, sc *scopeNode, pl *plane3D, cut []vert3) {
	if q.poll() {
		return
	}
	if q.depth > 60 || len(q.l.stack) > ListMaxScopeDepth-24 {
		q.p.limitHit("paint nesting")
		return
	}
	q.depth++
	defer func() { q.depth-- }()
	x, y := ox+f.X, oy+f.Y
	st := f.Box.Style
	isRoot := f == q.rootFrag()
	if st.Transform != "" || st.WillChangeFixed {
		// background-attachment: fixed does not hold inside a transformed
		// box (CSS Transforms 1 section 2): it paints as scroll.
		q.xform++
		defer func() { q.xform-- }()
	}
	if q.cull && (pl != nil || !isRoot && (st.Transform != "" || st.WillChangeFixed || len(st.Paint.Filter) > 0 || st.Paint.FilterRef != "" || len(st.Paint.Masks) > 0 || len(st.Paint.Backdrop) > 0 || st.Paint.Clip != nil)) {
		// Inside these the coordinates of the clips are not those of the
		// page, or ink reaches beyond the box in ways a margin does not bound.
		q.nocull++
		defer func() { q.nocull-- }()
	}
	if pl == nil && q.p3 == nil && !isRoot && f.Kind == FragBox && preserves3D(st) {
		q.recBad = true // the planes of a 3D context are made apart
		q.paint3D(f, ox, oy, sc)
		return
	}
	saveFloor, saveBase := q.floor, q.base
	// Scopes of the element's own effects, outermost first (CSS Transforms
	// 1, Compositing 1, Masking 1, Filter Effects 1).
	type eff struct {
		kind ItemKind
		ok   bool
	}
	var effs [8]eff
	ne := 0
	push := func(kind ItemKind, ok bool) {
		if ok && ne < len(effs) {
			effs[ne] = eff{kind, ok}
			ne++
		}
	}
	// Close the clip chain of the parent context stays open: it was pushed in
	// the parent's space and encloses this context.
	q.floor, q.base = len(q.open), sc
	l := q.l
	l.SetNode(f.Node)
	var cHasT, cPlain bool
	cPlain = !isRoot
	if pl != nil {
		cPlain = false
	}
	if q.p.anim != nil && !isRoot && pl == nil {
		persp := perspectiveParent(f) != nil
		cPlain = !persp && !uses3D(st.Transform) && !st.Paint.BackfaceHidden
	}
	if pl != nil {
		if pl.m != identity4 {
			if aff, flat := pl.m.flat(); flat {
				push(ItemPushTransform, l.PushTransform(q.uid(f.Node, partEffect, 0), Matrix(aff)) == nil)
			} else {
				push(ItemPushTransform3D, l.PushTransform3D(q.uid(f.Node, partEffect, 0), Matrix3D(pl.m)) == nil)
			}
		}
		if len(cut) >= 3 {
			push(ItemPushClipPath, l.PushClipPath(q.uid(f.Node, partEffect, 4), clipPolygon(cut), FillNonZero) == nil)
		}
	} else if st.Transform != "" {
		if q.paintHiddenBack(f, x, y) {
			q.floor, q.base = saveFloor, saveBase
			return
		}
		if m4, ok := q.matrix3D(f, x, y); ok {
			if aff, flat := m4.flat(); flat {
				push(ItemPushTransform, l.PushTransform(q.uid(f.Node, partEffect, 0), Matrix(aff)) == nil)
			} else {
				push(ItemPushTransform3D, l.PushTransform3D(q.uid(f.Node, partEffect, 0), Matrix3D(m4)) == nil)
			}
		} else {
			m := boxTransform(f, x, y)
			cHasT = l.PushTransform(q.uid(f.Node, partEffect, 0), Matrix(m)) == nil
			push(ItemPushTransform, cHasT)
		}
	}
	ps := &st.Paint
	// isolation: isolate only matters to blending inside, which blendsInside
	// finds below. It is not a backdrop root (Filter Effects 2 section 3.1), so
	// it must not open a group a backdrop-filter inside would stop at.
	gOther := ps.Blend != BlendNormal || hostScopeIsNew(f)
	// Filter Effects 2 section 3.1: clip-path, mask and backdrop-filter, like
	// opacity and filter, make the element a backdrop root, so what it contains
	// does not see the page behind it.
	formsRoot := !isRoot && (st.BackdropRoot || ps.Clip != nil && clipPathStacks(st.ClipPath) || len(ps.Masks) > 0 || len(ps.Backdrop) > 0)
	// A list that follows scrolls keeps the group of an element that animates
	// opacity whatever its value, so the value can pass through 1 in a patch.
	keepG := q.sp != nil && !isRoot && q.p.anim != nil && q.p.anim.animatesOpacity(f.Node)
	needGroup := st.Opacity < 1 || gOther || keepG || formsRoot || (!isRoot && q.blendsInside(f.Node))
	if q.p.anim != nil {
		q.p.anim.recordPaint(f, x, y, cPlain, cHasT, needGroup, gOther || keepG)
	}
	if needGroup {
		op := math.Min(math.Max(st.Opacity, 0), 1)
		push(ItemPushGroup, l.PushGroup(q.uid(f.Node, partEffect, 1), op, ps.Blend) == nil)
	}
	border := q.snapRect(x, y, f.W, f.H)
	maskOpen := false
	if len(ps.Masks) > 0 {
		maskOpen = q.openMask(f, st, x, y)
		push(ItemPushMask, maskOpen)
	}
	if ps.Clip != nil {
		// With a z-index the clip property sits in the box's own context, after
		// its filter (CSS Masking 1 section 5.2); without one it is a scope of
		// the box's content instead (see cssClipScope).
		if ok := q.pushClipShape(f, st, x, y); ok {
			push(ItemPushClipPath, true)
		}
	}
	if ps.FilterRef != "" && ps.FilterDoc == "" && len(ps.Filter) == 0 && (f.W > 0 && f.H > 0 || len(f.Children) > 0) && (!q.p.tree.insideSVG(f.Node) || f.Box != nil && f.Box.cd().fobj) {
		if op, ok := q.svgFilterOp(ps.FilterRef, q.filterReferenceBox(f, border), q.filterUserOrigin(f)); ok {
			push(ItemPushFilter, l.PushFilter(q.uid(f.Node, partEffect, 2), []FilterOp{op}) == nil)
		}
	}
	if ps.FilterRef != "" && ps.FilterDoc != "" && len(ps.Filter) == 0 && (f.W > 0 && f.H > 0 || len(f.Children) > 0) && (!q.p.tree.insideSVG(f.Node) || f.Box != nil && f.Box.cd().fobj) {
		if op, ok := q.externalFilterOp(ps.FilterDoc, ps.FilterRef, q.filterReferenceBox(f, border)); ok {
			push(ItemPushFilter, l.PushFilter(q.uid(f.Node, partEffect, 2), []FilterOp{op}) == nil)
		}
	}
	if len(ps.Filter) > 0 {
		push(ItemPushFilter, l.PushFilter(q.uid(f.Node, partEffect, 2), ps.Filter) == nil)
	}
	if ps.FilterRef != "" && ps.FilterDoc == "" && len(ps.Filter) == 0 && (f.W == 0 || f.H == 0) && len(f.Children) == 0 && !q.emptySVGShape(f.Node) {
		q.paintEmptyFilter(f, ps.FilterRef, x, y)
	}
	if hostScopeIsNew(f) {
		push(ItemPushHost, l.PushHost(q.uid(f.Node, partEffect, 3), ps.HostScope) == nil)
	}
	_ = border
	if isRoot && q.canvasInRoot {
		q.paintCanvas()
	}

	if pl != nil {
		q.emitContext(pl.ops, pl.own)
	} else {
		own := q.pool.getLists()
		ops := q.pool.getOps()
		saveCtx := q.ctxNode
		q.ctxNode = f.Node
		q.buildContext(f, ox, oy, sc, &ops, nil, own, true)
		q.ctxNode = saveCtx
		q.emitContext(ops, own)
		q.pool.putOps(ops)
		q.pool.putLists(own)
	}
	q.setChain(nil)
	q.floor, q.base = saveFloor, saveBase
	for i := ne - 1; i >= 0; i-- {
		switch effs[i].kind {
		case ItemPushTransform:
			l.PopTransform()
		case ItemPushTransform3D:
			l.PopTransform()
		case ItemPushGroup:
			l.PopGroup()
		case ItemPushMask:
			l.PopMask()
		case ItemPushClipPath:
			l.PopClip()
		case ItemPushFilter:
			l.PopFilter()
		case ItemPushHost:
			l.PopHost()
		}
	}
	if isRoot && len(q.rootBars) > 0 {
		for i := range q.rootBars {
			q.paintScrollbars(&q.rootBars[i])
		}
		q.rootBars = q.rootBars[:0]
	}
}

// entKey ranks a node in document order as sortEnts does, falling back to the
// order the box was met in.
func (q *painter) entKey(n NodeID, order int) int {
	if rank := q.treeRank(); n > 0 && int(n) < len(rank) && rank[n] > 0 {
		return int(rank[n])
	}
	return order
}

// sortEnts orders the contexts and positioned boxes of one tier by z-index and
// then by tree order of their elements (CSS 2.2 Appendix E, steps 3, 8 and
// 9). The fragment tree does not follow tree order: an absolutely positioned
// box sits with its containing block, after the in-flow siblings that come
// after it in the document.
func (q *painter) sortEnts(a []scEnt) {
	if len(a) < 2 {
		return
	}
	rank := q.treeRank()
	key := func(e *scEnt) int {
		if n := e.f.Node; n > 0 && int(n) < len(rank) && rank[n] > 0 {
			return int(rank[n])
		}
		return e.order
	}
	sort.SliceStable(a, func(i, j int) bool {
		if a[i].z != a[j].z {
			return a[i].z < a[j].z
		}
		return key(&a[i]) < key(&a[j])
	})
}

// blendsInside reports whether a descendant of the stacking context node
// has a blend mode and no closer stacking context lies between them. Such a
// context is an isolated group (Compositing 1 section 3.1), so the blend
// sees only what is painted inside the context, not the page behind it.
func (q *painter) blendsInside(n NodeID) bool {
	if !q.blendDone {
		q.blendDone = true
		t := q.p.tree
		q.blendIn = q.blendIn[:0]
		for i := range t.nodes {
			nd := &t.nodes[i]
			if nd.removed || nd.kind != NodeElement || nd.style == nil || nd.style.Paint.Blend == BlendNormal {
				continue
			}
			if q.blendIn == nil || len(q.blendIn) != len(t.nodes) {
				q.blendIn = q.pool.blendBuf(len(t.nodes))
			}
			for a := nd.parent; a != NoNode && t.valid(a); a = t.nodes[a].parent {
				as := t.nodes[a].style
				if as != nil && establishesStackingContext(as, a == t.root) {
					q.blendIn[a] = true
					break
				}
			}
		}
	}
	return int(n) < len(q.blendIn) && n > 0 && q.blendIn[n]
}

// treeRank numbers the nodes of the styled tree in document order (1 for the
// first), once per paint. The children of a flex or grid container come in
// order-modified document order, the order its items paint in (CSS Flexbox 1
// section 4.1, CSS Grid 2 section 6.2 on order).
func (q *painter) treeRank() []int32 {
	if q.rank != nil {
		return q.rank
	}
	t := q.p.tree
	q.rank = q.pool.rankBuf(t.Len() + 1)
	var next int32
	var kids []NodeID
	stack := []NodeID{t.root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !t.valid(n) {
			continue
		}
		next++
		q.rank[n] = next
		if kids = q.orderedKids(n, kids[:0]); kids != nil {
			for i := len(kids) - 1; i >= 0; i-- {
				stack = append(stack, kids[i])
			}
			continue
		}
		for c := t.LastChild(n); c != NoNode; c = t.PrevSibling(c) {
			stack = append(stack, c)
		}
	}
	return q.rank
}

// orderedKids returns the children of a flex or grid container sorted by their
// order property, or nil when the node is neither or no child has an order.
func (q *painter) orderedKids(n NodeID, buf []NodeID) []NodeID {
	t := q.p.tree
	st := t.nodes[n].style
	if st == nil || !st.IsFlexContainer() && !st.IsGridContainer() {
		return nil
	}
	ordOf := func(c NodeID) int {
		cs := t.nodes[c].style
		if cs == nil {
			return 0
		}
		if st.IsFlexContainer() {
			return cs.Flex.Order
		}
		return cs.Grid.Order
	}
	// Absolutely positioned children are not items: order does not move them,
	// so only the items are permuted among their own places.
	item := func(c NodeID) bool {
		cs := t.nodes[c].style
		return cs == nil || cs.Position != PositionAbsolute && cs.Position != PositionFixed
	}
	any := false
	var slots []int
	for c := t.FirstChild(n); c != NoNode; c = t.NextSibling(c) {
		if item(c) {
			slots = append(slots, len(buf))
			any = any || ordOf(c) != 0
		}
		buf = append(buf, c)
	}
	if !any {
		return nil
	}
	items := make([]NodeID, len(slots))
	for i, s := range slots {
		items[i] = buf[s]
	}
	sort.SliceStable(items, func(i, j int) bool { return ordOf(items[i]) < ordOf(items[j]) })
	for i, s := range slots {
		buf[s] = items[i]
	}
	return buf
}

// emitContext paints the lists of a real context in Appendix E order.
func (q *painter) emitContext(ops []paintOp, ls *scLists2) {
	q.sortEnts(ls.neg)
	q.sortEnts(ls.zero)
	q.sortEnts(ls.pos)
	// The first op is the context root's own decoration; negative contexts
	// follow it, then the rest.
	first := 0
	if !ls.noFirst && len(ops) > 0 && ops[0].kind == opBox {
		first = 1
		q.emitOps(ops[:1])
	}
	for i := range ls.neg {
		q.emitEnt(&ls.neg[i])
	}
	q.emitOps(ops[first:])
	for i := range ls.zero {
		q.emitEnt(&ls.zero[i])
	}
	for i := range ls.pos {
		q.emitEnt(&ls.pos[i])
	}
	q.emitOps(ls.out)
}

func (q *painter) emitEnt(e *scEnt) {
	if e.pseudo {
		q.emitOps(e.ops)
		return
	}
	q.setChain(e.sc)
	q.paintContext(e.f, e.ox, e.oy, e.sc)
}

func (q *painter) emitOps(ops []paintOp) {
	for i := range ops {
		if q.poll() {
			q.closeRun()
			return
		}
		op := &ops[i]
		if op.kind == opText || op.kind == opInlineBox || op.kind == opLineBG {
			q.noteRunOp(op)
		} else if q.run.blk != nil {
			q.closeRun()
		}
		q.setChain(op.sc)
		q.startRun()
		start, depth := int32(len(q.l.items)), len(q.l.stack)
		if !q.paintOne(op) {
			continue
		}
		q.noteRec(op, start, depth)
	}
	q.closeRun()
}

// paintOne paints the items of one op into the list as its scope chain stands.
// It reports false when the op's items are held back: the scroll bars of the
// viewport paint inside the root's effects, after its content.
func (q *painter) paintOne(op *paintOp) bool {
	switch op.kind {
	case opBox:
		q.paintBoxOp(op)
	case opInlineBox:
		q.paintInlineBox(op)
	case opText:
		q.paintText(op)
	case opLineBG:
		q.paintLineBG(op)
	case opReplaced:
		q.paintReplaced(op)
	case opOutline:
		q.paintOutline(op)
	case opScrollbars:
		if q.canvasInRoot && op.f == q.rootFrag() {
			q.rootBars = append(q.rootBars, *op)
			return false
		}
		q.paintScrollbars(op)
	case opCollBorder:
		q.paintCollBorderOp(op)
	case opResizeHandle:
		q.paintResizeHandle(op)
	case opCaret:
		q.paintFieldCaret(op)
	}
	return true
}

func skipVisible(st *Style) bool { return st.Visible != VisibilityVisible }

// roleOf maps an HTML element name to a structure role; "" means no tag.
func roleOf(tag string) TagRole {
	switch tag {
	case "html":
		return TagDocument
	case "body":
		return TagDocument
	case "section", "article", "main", "aside", "nav":
		return TagSect
	case "div", "header", "footer":
		return TagDiv
	case "p":
		return TagP
	case "span", "b", "i", "em", "strong", "small", "u", "s", "mark", "sub", "sup", "abbr", "cite", "q", "time", "label":
		return TagSpan
	case "h1":
		return "H1"
	case "h2":
		return "H2"
	case "h3":
		return "H3"
	case "h4":
		return "H4"
	case "h5":
		return "H5"
	case "h6":
		return "H6"
	case "ul", "ol", "dl", "menu":
		return TagL
	case "li", "dt", "dd":
		return TagLI
	case "table":
		return TagTable
	case "thead":
		return TagTHead
	case "tbody":
		return TagTBody
	case "tfoot":
		return TagTFoot
	case "tr":
		return TagTR
	case "th":
		return TagTH
	case "td":
		return TagTD
	case "img", "svg", "figure", "picture":
		return TagFigure
	case "figcaption", "caption":
		return TagCaption
	case "a":
		return TagLink
	case "blockquote":
		return TagBlockQuote
	case "code", "pre", "kbd", "samp":
		return TagCode
	case "form", "fieldset":
		return TagForm
	}
	return ""
}

// tagScope makes the tag scope of an element box, chained after parent, or
// returns parent when the element has no role.
func (q *painter) tagScope(f *Fragment, parent *scopeNode) *scopeNode {
	if !q.tags || f.Node == NoNode || f.Box == nil {
		return parent
	}
	t := q.p.tree
	// A list marker's text is the label of its item (ISO 32000-1 14.8.4.3.3).
	if owner, which := t.PseudoOf(f.Node); which == PseudoMarker && f.Node == t.PseudoNode(owner, PseudoMarker) {
		n := &scopeNode{parent: parent, kind: scopeTag, node: f.Node, role: TagLbl, elem: "::marker", depth: 1}
		if parent != nil {
			n.depth = parent.depth + 1
		}
		return n
	}
	if t.Kind(f.Node) != NodeElement {
		return parent
	}
	tag := t.Tag(f.Node)
	role := roleOf(tag)
	if role == "" {
		return parent
	}
	n := &scopeNode{parent: parent, kind: scopeTag, node: f.Node, role: role, elem: tag}
	n.depth = 1
	if parent != nil {
		n.depth = parent.depth + 1
	}
	switch tag {
	case "img":
		n.alt, _ = t.Attr(f.Node, "alt")
		if r, _ := t.Attr(f.Node, "role"); n.alt == "" || r == "presentation" || r == "none" {
			// An image with no description is decoration, not content.
			n.role, n.alt = TagArtifact, ""
		}
	case "a":
		n.link, _ = t.Attr(f.Node, "href")
		n.alt, _ = t.Attr(f.Node, "aria-label")
	case "svg":
		n.alt, _ = t.Attr(f.Node, "aria-label")
	case "th":
		n.scope, _ = t.Attr(f.Node, "scope")
		n.scope = asciiLower(n.scope)
	}
	if l, ok := t.Attr(f.Node, "lang"); ok {
		n.lang = l
	}
	if role == TagTH || role == TagTD {
		n.cs = [2]int{attrInt(t, f.Node, "colspan"), attrInt(t, f.Node, "rowspan")}
	}
	return n
}

func attrInt(t *Tree, id NodeID, name string) int {
	v, ok := t.Attr(id, name)
	if !ok {
		return 1
	}
	n := 0
	for i := 0; i < len(v) && i < 6; i++ {
		if v[i] < '0' || v[i] > '9' {
			break
		}
		n = n*10 + int(v[i]-'0')
	}
	if n < 1 {
		return 1
	}
	return n
}

// clipsLikeClip reports whether an axis with overflow value o has the clip
// edge of overflow: clip, which paint containment gives a visible axis.
func clipsLikeClip(st *Style, o Overflow) bool {
	return o == OverflowClip || o == OverflowVisible && st.Contain&ContainPaint != 0
}

func (q *painter) clipScope(parent *scopeNode, f *Fragment, x, y float64) *scopeNode {
	st := f.Box.Style
	var bw [4]float64
	for e := range bw {
		bw[e] = borderUsed(st, Edge(e))
	}
	// A box cut by a break has no border at the cut (CSS Fragmentation 3
	// section 5.3), so the clip reaches the cut.
	bs, be := blockEdges(st.WritingMode)
	if f.Resumed && f.cd().capT == 0 {
		bw[bs] = 0
	}
	if f.Continued && f.cd().capB == 0 {
		bw[be] = 0
	}
	top, height := y, f.H
	if (f.cd().capT != 0 || f.cd().capB != 0) && st.Contain&ContainPaint == 0 {
		// A table's overflow clips at the edge of the table box that holds
		// the grid, not the wrapper that also holds the captions (observed
		// in browsers; CSS Tables 3 section 3). Paint containment clips the
		// whole principal box, captions included (CSS Containment 2
		// section 3.4).
		top, height = y+f.cd().capT, math.Max(0, f.H-f.cd().capT-f.cd().capB)
	}
	r := Rect{x + bw[EdgeLeft], top + bw[EdgeTop], f.W - bw[EdgeLeft] - bw[EdgeRight], height - bw[EdgeTop] - bw[EdgeBottom]}
	if f.scr != nil {
		if f.clipX {
			r.X, r.W = x+f.scr.cx, f.scr.cw
		}
		if f.clipY {
			r.Y, r.H = y+f.scr.cy, f.scr.ch
		}
	}
	if !f.clipX {
		r.X, r.W = -ListMaxCoordinate/2, ListMaxCoordinate
	}
	if !f.clipY {
		r.Y, r.H = -ListMaxCoordinate/2, ListMaxCoordinate
	}
	if f.cd().clampSet {
		if f.cd().clampLine != nil && f.cd().clampText != "" {
			if q.clampEll == nil {
				q.clampEll, q.clampLast = map[*Fragment]string{}, map[*Fragment]*Fragment{}
			}
			q.clampEll[f.cd().clampLine] = f.cd().clampText
			q.clampLast[f.cd().clampLine] = lastTextLeaf(f.cd().clampLine)
		}
		// A line-clamped container shows nothing below its last line (CSS
		// Overflow 4 section 3.1), even where its own box is shorter.
		if b := y + f.cd().clampY; r.Y+r.H > b {
			r.H = b - r.Y
		}
	}
	rad := q.paddingRadii(f)
	// Paint containment clips an overflow: visible axis like overflow: clip, and
	// overflow-clip-margin applies to that edge too (CSS Overflow 4 section
	// 3.2).
	cx, cy := clipsLikeClip(st, st.OverflowX) || st.OverflowX == OverflowHidden, clipsLikeClip(st, st.OverflowY) || st.OverflowY == OverflowHidden
	if ps := &st.Paint; (ps.ClipMargin != 0 || ps.ClipMarginBox != AreaPadding) && (cx || cy) {
		// overflow-clip-margin moves the clip edge out from the chosen box,
		// on the axes that clip (CSS Overflow 4 section 3.2).
		pb := r
		var box Rect
		switch ps.ClipMarginBox {
		case AreaBorder:
			box = Rect{x, y, f.W, f.H}
		case AreaContent:
			box = Rect{x + f.padL, y + f.padT, f.contW, f.contH}
			if f.cd().endEdge > 0 && !f.Continued {
				// The last piece of a box cut by a break ends with its bottom
				// border and padding, which the content box leaves out.
				box.H = math.Max(0, f.H-f.padT-f.cd().endEdge)
			}
		default:
			box = pb
		}
		m := ps.ClipMargin
		// On overflow: hidden the edge can only move in from the padding box
		// (observed behaviour): a border-box origin is ignored with its
		// offset, and an outset is dropped.
		hidden := !clipsLikeClip(st, st.OverflowX) || !clipsLikeClip(st, st.OverflowY)
		if hidden {
			if ps.ClipMarginBox == AreaBorder {
				box, m = pb, 0
			} else {
				m = math.Min(m, 0)
			}
		}
		if cx && f.clipX {
			r.X, r.W = box.X-m, box.W+2*m
		}
		if cy && f.clipY {
			r.Y, r.H = box.Y-m, box.H+2*m
		}
		// Each curved corner takes the border edge's radius moved in by the
		// inset from the border edge to the clip edge: smaller, or the
		// outset-adjusted radius where the clip edge lies outside the border
		// edge. A square corner stays square (CSS Borders 4 section 3 and
		// section 3.9.4).
		if rb := outerRadii(st, f.W, f.H); !rb.IsZero() {
			bT, bR, bB, bL := borderUsed(st, EdgeTop), borderUsed(st, EdgeRight), borderUsed(st, EdgeBottom), borderUsed(st, EdgeLeft)
			var in [4]float64 // top, right, bottom, left insets of the chosen box
			switch ps.ClipMarginBox {
			case AreaBorder:
			case AreaContent:
				// padL and padT run from the border edge to the content edge.
				in = [4]float64{f.padT, f.W - f.padL - f.contW, f.H - f.padT - f.contH, f.padL}
			default:
				in = [4]float64{bT, bR, bB, bL}
			}
			// Per corner (top-left, top-right, bottom-right, bottom-left): the
			// side the horizontal radius sits on, and the one the vertical does.
			sides := [4][2]int{{3, 0}, {1, 0}, {1, 2}, {3, 2}}
			for i, sd := range sides {
				rw, rh := rb[2*i], rb[2*i+1]
				rad[2*i], rad[2*i+1] = 0, 0
				if !(rw > 0 && rh > 0) {
					continue
				}
				// The clip edge is inside the border edge on this axis: the
				// radius is just smaller. Outside it, the radius of the chosen
				// box grows by the outset-adjusted rule.
				bw, bh := math.Max(rw-in[sd[0]], 0), math.Max(rh-in[sd[1]], 0)
				aw, ah := bw, bh
				if bw > 0 && bh > 0 && m > 0 {
					aw, ah = outsetAdjustedRadius(box.W, box.H, bw, bh, m, m)
				}
				if ih := in[sd[0]] - m; ih >= 0 {
					aw = math.Max(rw-ih, 0)
				}
				if iv := in[sd[1]] - m; iv >= 0 {
					ah = math.Max(rh-iv, 0)
				}
				rad[2*i], rad[2*i+1] = aw, ah
			}
		}
	}
	if !(r.W > 0 && r.H > 0) {
		r = Rect{}
	}
	if f.clipX && f.clipY {
		r = q.snapRect(r.X, r.Y, r.W, r.H)
	}
	n := &scopeNode{parent: parent, kind: scopeClip, node: f.Node, r: r, rad: rad, plane: NoNode}
	if q.p3 != nil {
		n.plane = q.planeNode
	}
	if f.clipX && f.clipY && shapedBox(st) {
		if g := q.geomOf(f, x, y); g.shp != nil {
			if ir, irad, ok := g.shp.rrectEdge(true); ok && g.shp.stroke {
				// The inner edge of a stroked rounded border: clip to the
				// rounded rectangle the border is drawn from.
				n.r, n.rad = ir, irad
			} else {
				p := g.shp.clipPath(true)
				if ps := &st.Paint; g.shp.corners && (ps.ClipMargin != 0 || ps.ClipMarginBox != AreaPadding) && st.OverflowX == OverflowClip && st.OverflowY == OverflowClip {
					// overflow-clip-margin: the clip edge is the contour at the
					// inset from the border edge to the clip edge (CSS Borders 4
					// section 3.9.4).
					var ins [4]float64
					switch ps.ClipMarginBox {
					case AreaBorder:
					case AreaContent:
						for i := range ins {
							ins[i] = g.bw[i] + g.pad[i]
						}
					default:
						ins = g.bw
					}
					for i := range ins {
						ins[i] -= ps.ClipMargin
					}
					var pb PathBuilder
					shapeContour(&pb, g.bb, g.shp.rad, g.shp.ks, ins)
					p = pb.P
				}
				n.shape = &p
			}
		}
	}
	n.depth = 1
	if parent != nil {
		n.depth = parent.depth + 1
	}
	return n
}

// buildContext collects the ops of the context rooted at f into dst in the
// order of Appendix E steps 4 to 7 (steps 3, 8 and 9 go to the lists), the
// first being the root's own decoration.
func (q *painter) buildContext(f *Fragment, ox, oy float64, sc *scopeNode, dst *[]paintOp, _ any, own *scLists2, real bool) {
	x, y := ox+f.X, oy+f.Y
	pl := q.pool
	blocks, floats, inlines := pl.getOps(), pl.getOps(), pl.getOps()
	late := pl.getOps()
	ls := own
	// CSS 2.2 Appendix E: outlines paint last in their stacking context. A
	// positioned box that makes no context of its own paints as if it did
	// (a pseudo context), so its outlines follow its own content and later
	// siblings can cover them.
	var outs []paintOp
	if real {
		outs = ls.out
	}
	frameTag := q.tagScope(f, sc)
	if !real {
		if cs := q.cssClipScope(frameTag, f, x, y); cs != nil {
			frameTag = cs
		}
	}
	if f.Box != nil && f.Kind == FragBox {
		*dst = append(*dst, paintOp{kind: opBox, f: f, x: x, y: y, sc: frameTag})
	}
	if f.Box != nil && f.Kind == FragInline {
		// A positioned inline box paints as its own context: its background
		// and borders come before its content.
		first := !q.seen[f.Node]
		q.seen[f.Node] = true
		*dst = append(*dst, paintOp{kind: opInlineBox, f: f, x: x, y: y, sc: frameTag, first: first, last: !f.Continued})
	}
	if f.Box != nil && f.Box.Kind == BoxReplaced && f.Kind == FragBox {
		inlines = append(inlines, paintOp{kind: opReplaced, f: f, x: x, y: y, sc: frameTag})
	}
	ownScope := frameTag
	if f.Box != nil && (clipsContent(f) || f.cd().clampSet) && f != q.rootFrag() {
		ownScope = q.clipScope(frameTag, f, x, y)
	}
	stack := pl.getFrames()
	pushKids := func(p *Fragment, px, py float64, cl *scopeNode) {
		sx, sy := q.p.scrollShift(p)
		scl := cl
		if q.sp != nil {
			if scl = q.scrollScope(p, cl); scl != cl {
				sx, sy = 0, 0
			}
		}
		// A drop-down shows only its label: its options paint in the popup.
		menu := p.Kind == FragBox && p.Node != NoNode && q.p.tree.nodes[p.Node].tag == "select" && q.p.isMenuSelect(p.Node)
		var clo, chi, cm float64
		cullOn, noted := false, false
		if q.cull && q.nocull == 0 && q.p3 == nil && len(p.Children) >= cullMinKids && (p.Kind == FragBox || p.Kind == FragColumn) {
			if clo, chi, cullOn = q.cullBand(scl); cullOn {
				cm = math.Max(cullMinMargin, chi-clo)
			}
		}
		first, last := 0, len(p.Children)
		var keep []int32
		if cullOn && !menu {
			if a, b, kp, ok := q.cullRange(p, py, sy, clo, chi, cm); ok {
				first, last, keep = a, b, kp
				if a > 0 || b < len(p.Children) {
					q.noteCull(scl, cm)
					noted = true
				}
			}
		}
		emit := func(i int) {
			ch := p.Children[i]
			q.p.linkFrag(p, ch)
			if menu && ch.Kind == FragBox && ch.Node != NoNode {
				if tag := q.p.tree.nodes[ch.Node].tag; tag == "option" || tag == "optgroup" {
					return
				}
			}
			dx, dy := sx, sy
			kcl := scl
			if cullOn && (ch.Kind == FragBox || ch.Kind == FragLine) && q.culled(ch, py+dy+ch.Y, clo, chi, cm) {
				if !noted {
					q.noteCull(scl, cm)
					noted = true
				}
				return
			}
			if p.parent == nil && ch.Kind == FragBox && ch.Box != nil && ch.Box.Style.Position == PositionFixed {
				// A fixed box stays put in the viewport: it is outside the
				// scroll scope.
				dx, dy = 0, 0
				kcl = cl
			}
			if ch.Kind == FragBox && ch.Box != nil && ch.Box.Style.Position == PositionSticky {
				ssx, ssy := q.p.stickyShift(ch)
				dx += ssx
				dy += ssy
				if q.sp != nil {
					q.sp.all = true
				}
			}
			stack = append(stack, paintStackFrame{f: ch, x: px + dx, y: py + dy, sc: kcl})
		}
		if p.Box != nil && p.Box.rubyCol && len(keep) == 0 {
			// An annotation over its base comes before it in the column but is
			// painted after it, in tree order, so that where the two touch the
			// annotation lies on top. The stack pops the last pushed first, so
			// the annotations go on it first.
			over := min(overAnnotations(p), last)
			for i := over - 1; i >= first; i-- {
				emit(i)
			}
			for i := last - 1; i >= max(first, over); i-- {
				emit(i)
			}
			return
		}
		for k := len(keep) - 1; k >= 0 && int(keep[k]) >= last; k-- {
			emit(int(keep[k]))
		}
		for i := last - 1; i >= first; i-- {
			emit(i)
		}
		for k := len(keep) - 1; k >= 0; k-- {
			if int(keep[k]) < first {
				emit(int(keep[k]))
			}
		}
	}
	// the context root's scrollbars and outline come after its content
	if f.Box != nil {
		if f.scr != nil && f.scr.bars != (barSet{}) {
			stack = append(stack, paintStackFrame{f: f, x: ox, y: oy, sc: sc, post: 1})
		}
		if f.scr != nil && q.p.drawsResizeHandle(f) {
			outs = append(outs, paintOp{kind: opResizeHandle, f: f, x: ox + f.X, y: oy + f.Y, sc: sc})
		}
	}
	if f.Box != nil && f.Kind == FragBox && f.Box.cd().collapsedTable {
		stack = append(stack, paintStackFrame{f: f, post: 2})
	}
	if q.isCaretField(f) {
		stack = append(stack, paintStackFrame{f: f, x: x, y: y, sc: ownScope, post: 3})
	}
	pushKids(f, x, y, ownScope)
	if f.Box != nil && f.Box.Style.Paint.Outline.Style != BorderNone && f.Box.Style.Paint.Outline.Width > 0 {
		outs = append(outs, paintOp{kind: opOutline, f: f, x: x, y: y, sc: sc})
	}
	for len(stack) > 0 {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		c := fr.f
		if fr.post == 2 {
			// CSS Tables 3 section 17.6.2.1: the collapsed borders paint over
			// the table's block descendants (observed in browsers).
			blocks = append(blocks, late[fr.late:]...)
			late = late[:fr.late]
			continue
		}
		if fr.post == 3 {
			inlines = append(inlines, paintOp{kind: opCaret, f: c, x: fr.x, y: fr.y, sc: fr.sc})
			continue
		}
		if fr.post == 1 {
			inlines = append(inlines, paintOp{kind: opScrollbars, f: c, x: fr.x + c.X, y: fr.y + c.Y, sc: fr.sc})
			continue
		}
		cx, cy := fr.x+c.X, fr.y+c.Y
		q.order++
		switch c.Kind {
		case FragLine:
			if c.cd().firstBG.A > 0 {
				inlines = append(inlines, paintOp{kind: opLineBG, f: c, x: cx, y: cy, sc: fr.sc})
			}
			pushKids(c, cx, cy, fr.sc)
			continue
		case FragText:
			inlines = append(inlines, paintOp{kind: opText, f: c, x: cx, y: cy, sc: fr.sc})
			continue
		}
		cb := c.Box
		if cb == nil {
			continue
		}
		st := cb.Style
		if (cb.Atomic || cb.Kind == BoxReplaced) && c.Kind == FragBox {
			if cut, ok := q.ellipsisCut(c); ok && cut.hide {
				continue // hidden to make room for the text-overflow string
			}
		}
		isSC := boxEstablishesStackingContext(cb)
		// A column fragment shares its container's box, so a positioned
		// container does not make each of its columns a context of its own
		// (CSS Multi-column 1 section 3: columns are not boxes).
		if (isSC || st.Position != PositionStatic) && c.Kind != FragColumn {
			if w := q.deeperContext(cb); w != NoNode {
				if q.deferred == nil {
					q.deferred = map[NodeID][]deferredEnt{}
				}
				if q.sp != nil && hasScrollScope(fr.sc) {
					// Filed under another context, the box would not move with
					// the scroll scope it was reached through.
					q.sp.all = true
				}
				q.deferred[w] = append(q.deferred[w], deferredEnt{c, fr.x, fr.y})
				continue
			}
			q.addEnt(c, fr.x, fr.y, fr.sc, ls)
			continue
		}
		// Flex and grid items paint exactly as inline blocks do (CSS Flexbox 1
		// section 4.2, CSS Grid 2 section 6.2).
		item := c.Kind == FragBox && c.parent != nil && c.parent.Box != nil && c.parent.Kind == FragBox && (c.parent.Box.Style.IsFlexContainer() || c.parent.Box.Style.IsGridContainer())
		if c.Kind == FragBox && (st.Float != FloatNone || cb.Atomic || item) {
			sp := pl.getHolder()
			q.pseudoOps(c, fr.x, fr.y, fr.sc, sp, ls)
			if cb.Atomic || item {
				inlines = append(inlines, *sp...)
			} else {
				floats = append(floats, *sp...)
			}
			pl.putHolder(sp)
			continue
		}
		tg := q.tagScope(c, fr.sc)
		if c.Kind == FragInline {
			first := !q.seen[c.Node]
			q.seen[c.Node] = true
			inlines = append(inlines, paintOp{kind: opInlineBox, f: c, x: cx, y: cy, sc: tg, first: first, last: !c.Continued})
			if c.Box != nil && st.Paint.Outline.Style != BorderNone && st.Paint.Outline.Width > 0 {
				// An inline box's outline rings each of its fragments, after
				// the content of the context (CSS UI 4 section 3.1).
				outs = append(outs, paintOp{kind: opOutline, f: c, x: cx, y: cy, sc: tg})
			}
			pushKids(c, cx, cy, tg)
			continue
		}
		if cb.cd().collB != nil {
			blocks = append(blocks, paintOp{kind: opBox, f: c, x: cx, y: cy, sc: tg, late: true})
			late = append(late, paintOp{kind: opCollBorder, f: c, x: cx, y: cy, sc: tg})
		} else {
			blocks = append(blocks, paintOp{kind: opBox, f: c, x: cx, y: cy, sc: tg})
		}
		if cb.cd().collapsedTable && c.Kind == FragBox {
			stack = append(stack, paintStackFrame{f: c, post: 2, late: len(late)})
		}
		if cb.Kind == BoxReplaced {
			inlines = append(inlines, paintOp{kind: opReplaced, f: c, x: cx, y: cy, sc: tg})
		}
		cc := tg
		if clipsContent(c) || c.cd().clampSet {
			cc = q.clipScope(tg, c, cx, cy)
		}
		if c.scr != nil && c.scr.bars != (barSet{}) {
			stack = append(stack, paintStackFrame{f: c, x: fr.x, y: fr.y, sc: tg, post: 1})
		}
		if c.scr != nil && q.p.drawsResizeHandle(c) {
			// Like an outline, a handle is not hidden by a stacking context
			// inside its own box.
			outs = append(outs, paintOp{kind: opResizeHandle, f: c, x: cx, y: cy, sc: tg})
		}
		if st.Paint.Outline.Style != BorderNone && st.Paint.Outline.Width > 0 && c.Kind != FragColumn {
			// A column shares its container's box but has no outline of its own.
			outs = append(outs, paintOp{kind: opOutline, f: c, x: cx, y: cy, sc: tg})
		}
		if q.isCaretField(c) {
			stack = append(stack, paintStackFrame{f: c, x: cx, y: cy, sc: cc, post: 3})
		}
		pushKids(c, cx, cy, cc)
	}
	// The borders of cells whose table lies outside this context (a positioned
	// row or row group roots its own) still paint over its blocks.
	blocks = append(blocks, late...)
	*dst = append(*dst, blocks...)
	*dst = append(*dst, floats...)
	*dst = append(*dst, inlines...)
	if real {
		ls.out = outs
	} else {
		*dst = append(*dst, outs...)
	}
	pl.putOps(blocks)
	pl.putOps(floats)
	pl.putOps(inlines)
	pl.putOps(late)
	pl.putFrames(stack)
	if real {
		// CSS 2.2 section 9.9.1: a positioned box belongs to the nearest
		// stacking context among its element's ancestors, whatever its
		// containing block is. Those reached earlier through their containing
		// block join this context now; the clips of the containing block are
		// already open around it.
		if ds := q.deferred[f.Node]; len(ds) > 0 {
			delete(q.deferred, f.Node)
			for _, d := range ds {
				q.order++
				q.addEnt(d.f, d.ox, d.oy, frameTag, ls)
			}
		}
	}
}

// deeperContext returns the element of the stacking context box b belongs to
// when that is a descendant of the context being collected, or NoNode when b
// belongs to the context itself.
func (q *painter) deeperContext(b *Box) NodeID {
	for a := b.Parent; a != nil; a = a.Parent {
		if a.Node == NoNode || a.Node == q.ctxNode {
			if a.Node == q.ctxNode {
				return NoNode
			}
			continue
		}
		if a.Style != nil && boxEstablishesStackingContext(a) {
			return a.Node
		}
	}
	return NoNode
}

// addEnt files a positioned or stacking box of the context being collected
// into the lists of its z-index tier (CSS 2.2 Appendix E steps 3, 8 and 9).
func (q *painter) addEnt(c *Fragment, px, py float64, sc *scopeNode, ls *scLists2) {
	if c.cd().anchorHidden {
		// position-visibility hid the box and everything in it.
		return
	}
	st := c.Box.Style
	isSC := boxEstablishesStackingContext(c.Box)
	// backface-visibility: hidden makes a box that joins a 3D rendering
	// context a stacking context of its own (CSS Transforms 2 section 3D
	// rendering contexts), so it is a plane that can be culled when it faces
	// away.
	if !isSC && q.p3 != nil && st.Paint.BackfaceHidden && c.Box.Style.Position != PositionStatic && q.participant(c) {
		isSC = true
	}
	if p3 := q.p3; p3 != nil && isSC && p3.count < maxPlanes3D && q.participant(c) {
		p3.count++
		z := st.ZIndex
		if !st.ZIndexSet || !zIndexApplies(c.Box) {
			z = 0
		}
		if len(q.p.top) > 0 {
			z = q.p.topLayerZ(c.Node, z)
		}
		p3.kids = append(p3.kids, kid3D{c, px, py, sc, z, q.order})
		return
	}
	if st.Position == PositionFixed {
		sc = q.fixedClipScopes(c, sc)
	}
	var after *scEnt
	if c.Box.cd().fobj && c.parent != nil && c.parent.Box != nil {
		// The drawing of the svg is cut at its foreignObject elements: the
		// pieces around this one paint with it, in document order.
		if cuts := q.cutsOf(c.parent.Box); cuts != nil {
			seg := func(k int32) scEnt {
				op := paintOp{kind: opReplaced, f: c.parent, x: px, y: py, sc: sc, seg: k}
				return scEnt{f: c, ox: px, oy: py, order: q.order, sc: sc, pseudo: true, ops: []paintOp{op}}
			}
			if k, ok := cuts.lead[c.Node]; ok {
				e := seg(k)
				ls.zero = append(ls.zero, e)
			}
			if cuts.tail >= 1 && cuts.last == c.Node {
				e := seg(cuts.tail)
				after = &e
			}
		}
	}
	e := scEnt{f: c, ox: px, oy: py, z: st.ZIndex, order: q.order, sc: sc, pseudo: !isSC}
	if !st.ZIndexSet || !isSC || !zIndexApplies(c.Box) {
		e.z = 0
	}
	if len(q.p.top) > 0 && isSC {
		e.z = q.p.topLayerZ(c.Node, e.z)
	}
	if !isSC {
		op := q.pool.getHolder()
		q.pseudoOps(c, px, py, sc, op, ls)
		e.ops, e.hp = *op, op
	}
	switch {
	case e.z < 0:
		ls.neg = append(ls.neg, e)
	case e.z > 0:
		ls.pos = append(ls.pos, e)
	default:
		ls.zero = append(ls.zero, e)
	}
	if after != nil && e.z == 0 {
		ls.zero = append(ls.zero, *after)
	}
}

// cutsOf returns the pieces of the svg box b, or nil when it is not cut.
func (q *painter) cutsOf(b *Box) *svgCuts {
	if len(b.cd().fobjs) == 0 {
		return nil
	}
	if c, ok := q.cuts[b]; ok {
		return c
	}
	if q.cuts == nil {
		q.cuts = map[*Box]*svgCuts{}
	}
	c := q.p.svgCutsOf(b)
	q.cuts[b] = c
	return c
}

// fixedClipScopes adds to sc the clip property of the ancestors of a fixed
// box. The fragment of a fixed box hangs from the root, so the scopes its
// ancestors opened do not reach it, yet clip also cuts the descendants whose
// containing block lies outside the clipped element (CSS Masking 1 section
// 5.2, observed behaviour).
func (q *painter) fixedClipScopes(c *Fragment, sc *scopeNode) *scopeNode {
	var anc [8]*Box
	n := 0
	for a, k := c.Box.Parent, 0; a != nil && k < 256; a, k = a.Parent, k+1 {
		if a.Style != nil && a.Style.Paint.Clip != nil && !clipPathStacks(a.Style.ClipPath) && n < len(anc) {
			anc[n] = a
			n++
		}
	}
	for i := n - 1; i >= 0; i-- {
		a := anc[i]
		idx := q.p.fragIndex()
		if int(a.Node) < 0 || int(a.Node) >= len(idx) {
			continue
		}
		for _, fr := range idx[a.Node] {
			if !fr.text && fr.f != nil && fr.f.Box == a {
				if cs := q.cssClipScope(sc, fr.f, fr.r.X-q.sx, fr.r.Y-q.sy); cs != nil {
					sc = cs
					if q.sp != nil {
						q.sp.all = true
					}
				}
				break
			}
		}
	}
	return sc
}

// pseudoOps builds the ops of a box that paints atomically as if it made a
// context: its own decoration, then its blocks, floats and inline content.
func (q *painter) pseudoOps(c *Fragment, ox, oy float64, sc *scopeNode, dst *[]paintOp, outer *scLists2) {
	q.buildContext(c, ox, oy, sc, dst, nil, outer, false)
}

// hostScopeIsNew reports whether the element sets a host scope of its own: the
// custom property inherits, so a scope opens only where the value differs
// from the nearest ancestor's.
func hostScopeIsNew(f *Fragment) bool {
	ps := &f.Box.Style.Paint
	if !ps.HasHostScope {
		return false
	}
	for b := f.Box.Parent; b != nil; b = b.Parent {
		if b.Style != nil && b.Style.Paint.HasHostScope {
			return b.Style.Paint.HostScope != ps.HostScope
		}
	}
	return true
}

// matrix3D returns the full matrix of a box that uses 3D functions or sits
// under a perspective; ok is false for plain 2D transforms, which take the
// flat path.
func (q *painter) matrix3D(f *Fragment, x, y float64) (mat4, bool) {
	st := f.Box.Style
	persp := perspectiveParent(f) != nil
	if !uses3D(st.Transform) && !persp {
		return identity4, false
	}
	return boxMatrix(f, x, y)
}

// paintHiddenBack reports whether a box with backface-visibility: hidden
// shows its back, in which case it and its descendants are not painted.
func (q *painter) paintHiddenBack(f *Fragment, x, y float64) bool {
	if !f.Box.Style.Paint.BackfaceHidden {
		return false
	}
	m, ok := boxMatrix(f, x, y)
	return ok && backFacing(m, x, y, f.W, f.H)
}

// paintStackFrame is one pending fragment of a context walk.
type paintStackFrame struct {
	f    *Fragment
	x, y float64 // origin of f's parent
	sc   *scopeNode
	post uint8 // 1 scrollbars, 2 end of a collapsed-borders table, 3 caret
	late int   // post 2: where the table's deferred border ops start
}

// paintPool keeps the working memory of painting between paints, so a repaint
// of an unchanged-size page allocates nothing of its own.
type paintPool struct {
	ops    [][]paintOp
	frames [][]paintStackFrame
	lists  []*scLists2
	used   map[ItemID]struct{}
	// patchUsed is the id set of a typing patch, which paints a few lines.
	patchUsed map[ItemID]struct{}
	seen      []bool
	seq       []uint16
	rank      []int32
	blendIn   []bool
	xs        []float64
	cl        []int32
	decos     []decoRef
	hold      []*[]paintOp
}

// getHolder returns a pointer to an empty pooled op slice for a nested build
// to append to; a pointer that lives in the pool costs no allocation.
func (pp *paintPool) getHolder() *[]paintOp {
	if n := len(pp.hold); n > 0 {
		h := pp.hold[n-1]
		pp.hold = pp.hold[:n-1]
		*h = (*h)[:0]
		return h
	}
	return new([]paintOp)
}

func (pp *paintPool) putHolder(h *[]paintOp) { pp.hold = append(pp.hold, h) }

// begin prepares the pool for a paint of a tree with n nodes.
func (pp *paintPool) begin(q *painter, n int) {
	if cap(pp.seen) < n {
		pp.seen = make([]bool, n, n+n/4)
		pp.seq = make([]uint16, n, n+n/4)
	} else {
		pp.seen, pp.seq = pp.seen[:n], pp.seq[:n]
		clear(pp.seen)
		clear(pp.seq)
	}
	if pp.used == nil {
		pp.used = map[ItemID]struct{}{}
	} else {
		clear(pp.used)
	}
	q.seen, q.seq, q.used = pp.seen, pp.seq, pp.used
}

func (pp *paintPool) blendBuf(n int) []bool {
	if cap(pp.blendIn) < n {
		pp.blendIn = make([]bool, n, n+n/4)
	} else {
		pp.blendIn = pp.blendIn[:n]
		clear(pp.blendIn)
	}
	return pp.blendIn
}

func (pp *paintPool) rankBuf(n int) []int32 {
	if cap(pp.rank) < n {
		pp.rank = make([]int32, n, n+n/4)
	} else {
		pp.rank = pp.rank[:n]
		clear(pp.rank)
	}
	return pp.rank
}

func (pp *paintPool) getOps() []paintOp {
	if n := len(pp.ops); n > 0 {
		s := pp.ops[n-1]
		pp.ops = pp.ops[:n-1]
		return s[:0]
	}
	return nil
}

func (pp *paintPool) putOps(s []paintOp) {
	if cap(s) > 0 {
		pp.ops = append(pp.ops, s[:0])
	}
}

func (pp *paintPool) getFrames() []paintStackFrame {
	if n := len(pp.frames); n > 0 {
		s := pp.frames[n-1]
		pp.frames = pp.frames[:n-1]
		return s[:0]
	}
	return nil
}

func (pp *paintPool) putFrames(s []paintStackFrame) {
	if cap(s) > 0 {
		pp.frames = append(pp.frames, s[:0])
	}
}

func (pp *paintPool) getLists() *scLists2 {
	if n := len(pp.lists); n > 0 {
		l := pp.lists[n-1]
		pp.lists = pp.lists[:n-1]
		l.out = pp.getOps()
		return l
	}
	return &scLists2{}
}

// putLists takes back a context's lists once they are painted: the ops of
// the pseudo entries return to the pool too.
func (pp *paintPool) putLists(l *scLists2) {
	for _, tier := range [3][]scEnt{l.neg, l.zero, l.pos} {
		for i := range tier {
			if h := tier[i].hp; h != nil {
				pp.putHolder(h)
			}
			tier[i] = scEnt{}
		}
	}
	pp.putOps(l.out)
	l.neg, l.zero, l.pos, l.out = l.neg[:0], l.zero[:0], l.pos[:0], nil
	pp.lists = append(pp.lists, l)
}

// glyphBufs returns scratch arrays for n glyph positions and clusters; the
// display list copies them, so the next run may reuse them.
func (pp *paintPool) glyphBufs(n int) ([]float64, []int32) {
	if cap(pp.xs) < n {
		pp.xs = make([]float64, n, n+n/2+8)
		pp.cl = make([]int32, n, n+n/2+8)
	}
	return pp.xs[:n], pp.cl[:n]
}

// overAnnotations counts the annotations at the start of a ruby column: those
// over its base.
func overAnnotations(p *Fragment) int {
	n := 0
	for n < len(p.Children) && p.Children[n].Box != nil && p.Children[n].Box.Style.Display == DisplayRubyText {
		n++
	}
	return n
}

// isCaretField reports whether f is the box of the text control that draws
// the caret.
func (q *painter) isCaretField(f *Fragment) bool {
	if f.Kind != FragBox || f.Box == nil {
		return false
	}
	id, c := q.p.caretField()
	return c != nil && id == f.Node
}
