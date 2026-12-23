package onerender

import (
	"unicode"

	"recursiveai.org/go/onehtml"
)

// Find in page: the search a browser's find bar does, without the bar. The
// host owns the bar and the keys; the page owns the search, the highlights
// and the scrolling.

// Limits of one search: the characters of text looked through, the longest
// query, and the matches kept.
const (
	maxFindText    = 4000000
	maxFindQuery   = 4096
	maxFindMatches = 10000
)

// FindOptions are the options of [Page.FindText].
type FindOptions struct {
	// MatchCase makes the search case sensitive; by default case is ignored
	// (letters compare by their simple case folding, accents are not folded).
	MatchCase bool
	// WholeWord rejects a match that touches a letter or a digit.
	WholeWord bool
	// Backwards makes the first match the one nearest the end of the
	// viewport, and [Page.FindNext] go towards the start of the page.
	Backwards bool
	// NoWrap stops [Page.FindNext] and [Page.FindPrevious] at the last (or
	// first) match instead of going on from the other end.
	NoWrap bool
}

// FindMatch is one match of a search.
type FindMatch struct {
	// Start and End are the ends of the match, in UTF-16 units of the text
	// nodes' data; for a match in a text control Node is the control and the
	// offsets index its value.
	Start, End TextPosition
	// InControl is set for a match in the value of a textarea or an input, a
	// button input's label included.
	InControl bool
	// Text is the matched text as the page shows it: a run of white space is
	// one space.
	Text string
	// Rects are the boxes of the match in viewport px at the current scroll
	// offsets, one per run of glyphs on a line; empty for text with no box (in
	// a closed details element or hidden=until-found content).
	Rects []Rect

	pieces []findPiece
}

type findPiece struct {
	node   NodeID // the text node, or the control's synthetic text node
	lo, hi int
}

type findState struct {
	query   string
	opts    FindOptions
	matches []FindMatch
	active  int
	layouts int  // the layout the matches were found against
	valid   bool // matches are filled in
	gen     uint64
}

// FindText searches the page for query and highlights every match: the text
// nodes that have boxes (the labels of button elements among them), in tree
// order, the values of text inputs and textareas (not password fields) and
// the labels of button, submit and reset inputs. A match may span inline elements
// ("hel<b>lo</b>") but not blocks, buttons or a br. A run of white space in the page
// or in the query matches one space. Text in a closed details element and in
// hidden=until-found content is found too, and shown when a match there
// becomes the active one. At most 10,000 matches are kept, in 4,000,000
// characters of text. The active match is the first at or below the top of
// the viewport (the last above its bottom with Backwards), else the first
// (the last); it becomes the document selection, except in a control, and is
// scrolled to the middle of the viewport unless it is inside it. FindText
// returns the number of matches; an empty query clears the search.
//
// Highlights are part of the paint: a yellow fill for every match and an
// orange one for the active match, under black text, as the reference
// browser draws them. The host paints again after each call.
func (p *Page) FindText(query string, opts FindOptions) int {
	if query == "" {
		p.ClearFind()
		return 0
	}
	p.Layout()
	l := p.lay()
	gen := uint64(1)
	if l.find != nil {
		gen = l.find.gen + 1
	}
	l.find = &findState{query: query, opts: opts, active: -1, gen: gen}
	p.findRefresh()
	f := l.find
	if len(f.matches) == 0 {
		return 0
	}
	i := p.firstMatchInView(f)
	p.activate(i)
	return len(f.matches)
}

// firstMatchInView picks the match a new search starts at.
func (p *Page) firstMatchInView(f *findState) int {
	if f.opts.Backwards {
		for i := len(f.matches) - 1; i >= 0; i-- {
			if rs := p.matchRects(&f.matches[i]); len(rs) > 0 && rs[0].Y < p.opts.Height {
				return i
			}
		}
		return len(f.matches) - 1
	}
	for i := range f.matches {
		if rs := p.matchRects(&f.matches[i]); len(rs) > 0 && rs[0].Y >= 0 {
			return i
		}
	}
	return 0
}

// FindNext moves the active match to the next one, towards the end of the
// page (the start with Backwards), going on from the other end unless NoWrap
// is set. It reports whether the active match moved.
func (p *Page) FindNext() bool {
	if p.layer == nil || p.layer.find == nil {
		return false
	}
	return p.findStep(!p.layer.find.opts.Backwards)
}

// FindPrevious is FindNext in the other direction.
func (p *Page) FindPrevious() bool {
	if p.layer == nil || p.layer.find == nil {
		return false
	}
	return p.findStep(p.layer.find.opts.Backwards)
}

func (p *Page) findStep(forward bool) bool {
	p.findRefresh()
	f := p.layer.find
	n := len(f.matches)
	if n == 0 {
		return false
	}
	i := f.active
	switch {
	case i < 0 && forward:
		i = 0
	case i < 0:
		i = n - 1
	case forward:
		i++
	default:
		i--
	}
	if i < 0 || i >= n {
		if f.opts.NoWrap {
			return false
		}
		i = (i + n) % n
	}
	p.activate(i)
	return true
}

// FindCount returns the number of matches of the search, found again if the
// document changed since.
func (p *Page) FindCount() int {
	if p.layer == nil || p.layer.find == nil {
		return 0
	}
	p.findRefresh()
	return len(p.layer.find.matches)
}

// FindActive returns the index of the active match, or -1 when there is none.
func (p *Page) FindActive() int {
	if p.layer == nil || p.layer.find == nil {
		return -1
	}
	p.findRefresh()
	return p.layer.find.active
}

// FindMatches returns the matches in document order, with their boxes at the
// current scroll offsets.
func (p *Page) FindMatches() []FindMatch {
	if p.layer == nil || p.layer.find == nil {
		return nil
	}
	p.findRefresh()
	f := p.layer.find
	out := make([]FindMatch, len(f.matches))
	for i := range f.matches {
		out[i] = f.matches[i]
		out[i].Rects = p.matchRects(&f.matches[i])
		out[i].pieces = nil
	}
	return out
}

// ClearFind removes the highlights. The selection the active match made
// stays.
func (p *Page) ClearFind() {
	if p.layer != nil && p.layer.find != nil {
		p.layer.find = nil
		p.layer.findGen++
	}
}

// findRefresh searches again when the layout changed since the matches were
// found, keeping the active match when it is still there.
func (p *Page) findRefresh() {
	f := p.layer.find
	if f == nil {
		return
	}
	p.Layout()
	if f.valid && f.layouts == p.layouts {
		return
	}
	var keep *FindMatch
	if f.active >= 0 && f.active < len(f.matches) {
		m := f.matches[f.active]
		keep = &m
	}
	f.matches = p.findAll(f.query, f.opts)
	f.layouts, f.valid = p.layouts, true
	f.active = -1
	if keep != nil {
		for i := range f.matches {
			if f.matches[i].Start == keep.Start && f.matches[i].End == keep.End {
				f.active = i
				break
			}
		}
	}
	p.layer.findGen++
}

// activate makes match i the active one: it is revealed, selected, and
// scrolled into view.
func (p *Page) activate(i int) {
	f := p.layer.find
	if i < 0 || i >= len(f.matches) {
		return
	}
	f.active = i
	p.layer.findGen++
	m := f.matches[i]
	if p.revealMatch(&m) {
		// Showing the content changed the layout: find the same match again.
		p.findRefresh()
		f = p.layer.find
		f.active = -1
		for j := range f.matches {
			if f.matches[j].Start == m.Start && f.matches[j].End == m.End {
				f.active = j
				break
			}
		}
		if f.active < 0 {
			return
		}
		m = f.matches[f.active]
	}
	if !m.InControl {
		p.setDocSelection(m.Start, m.End, false)
	}
	p.scrollMatchIntoView(&m)
}

// ---- the search ------------------------------------------------------------

func findSpace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\f', '\r', 0xA0:
		return true
	}
	return false
}

func findWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func utf16Units(r rune) int {
	if r >= 0x10000 {
		return 2
	}
	return 1
}

// findBuf is the text of one run being searched: its characters folded for
// comparison, with where each came from.
type findBuf struct {
	chars   []rune
	orig    []rune
	pos     []findPiece // per character: node and UTF-16 range
	control bool
}

func (b *findBuf) add(r rune, node NodeID, lo, hi int, matchCase bool) {
	if findSpace(r) {
		if n := len(b.chars); n > 0 && b.chars[n-1] == ' ' {
			if b.pos[n-1].node == node {
				b.pos[n-1].hi = hi
			}
			return
		}
		b.chars = append(b.chars, ' ')
		b.orig = append(b.orig, ' ')
		b.pos = append(b.pos, findPiece{node, lo, hi})
		return
	}
	c := r
	if !matchCase {
		c = unicode.ToLower(r)
	}
	b.chars = append(b.chars, c)
	b.orig = append(b.orig, r)
	b.pos = append(b.pos, findPiece{node, lo, hi})
}

// findAll searches the whole page.
func (p *Page) findAll(query string, opts FindOptions) []FindMatch {
	// The query: white space runs are one space, case folds unless asked not to.
	var q []rune
	for _, r := range query {
		if len(q) >= maxFindQuery {
			break
		}
		if findSpace(r) {
			if n := len(q); n > 0 && q[n-1] == ' ' {
				continue
			}
			q = append(q, ' ')
			continue
		}
		if !opts.MatchCase {
			r = unicode.ToLower(r)
		}
		q = append(q, r)
	}
	if len(q) == 0 {
		return nil
	}
	fail := kmpTable(q)
	var out []FindMatch
	total := 0
	var cur findBuf
	flush := func() {
		if len(cur.chars) > 0 && len(out) < maxFindMatches {
			p.searchBuf(&cur, q, fail, opts, &out)
		}
		cur = findBuf{}
	}
	t := p.tree
	root := t.root
	if !t.valid(root) {
		return nil
	}
	frags := p.fragIndex()
	var curBlock NodeID
	n := root
	for n != NoNode && total < maxFindText && len(out) < maxFindMatches {
		descend := true
		nd := &t.nodes[n]
		switch {
		case nd.removed || nd.synth || nd.pseudo != PseudoNone:
			descend = false
		case nd.kind == NodeText:
			descend = false
			if !p.findable(n, frags) {
				break
			}
			block := p.findBlock(nd.parent)
			if block != curBlock {
				flush()
				curBlock = block
			}
			lo := 0
			for _, r := range nd.text {
				w := utf16Units(r)
				cur.add(r, n, lo, lo+w, opts.MatchCase)
				lo += w
				total++
			}
		case nd.kind == NodeElement:
			switch nd.tag {
			case "script", "style", "template", "noscript", "head", "select", "option", "title":
				descend = false
			case "br":
				flush()
			}
			// A button's label is ordinary content of the element; the other
			// controls hold a value or a label of their own, or nothing to search.
			if c := p.control(n); c != nil && descend && nd.tag != "button" {
				descend = false
				text, search := "", false
				switch {
				case c.kind == ckText && c.dt == nil && c.typ != "password", c.kind == ckTextarea:
					text, search = c.reported(), true
				case c.kind == ckInputButton:
					// The label the button shows, the default one included.
					text, search = c.shown, true
				}
				if search && p.visibleBox(n) {
					flush()
					cur.control = true
					lo := 0
					for _, r := range text {
						w := utf16Units(r)
						if r == '\n' || r == '\r' {
							// a line break of a textarea ends a match like a br
							flush()
							cur.control = true
							lo += w
							continue
						}
						cur.add(r, n, lo, lo+w, opts.MatchCase)
						lo += w
						total++
					}
					flush()
					curBlock = NoNode
				}
			}
		}
		if descend && nd.first != NoNode {
			n = nd.first
			continue
		}
		for n != NoNode && n != root && t.nodes[n].next == NoNode {
			n = t.nodes[n].parent
		}
		if n == NoNode || n == root {
			break
		}
		n = t.nodes[n].next
	}
	flush()
	return out
}

// findable says whether a text node takes part: it has a box and is visible,
// or it is inside content a match can show (a closed details element or
// hidden=until-found).
func (p *Page) findable(n NodeID, frags [][]fragRect) bool {
	t := p.tree
	if t.nodes[n].text == "" {
		return false
	}
	parent := t.nodes[n].parent
	if int(n) < len(frags) && len(frags[n]) > 0 {
		if st := t.nodes[parent].style; st != nil && skipVisible(st) {
			return false
		}
		return true
	}
	_, ok := p.findReveals(n)
	return ok
}

// findReveals returns the elements that must change for text with no box to
// show, outermost first, and whether it can show at all: a display:none
// ancestor that is not one of them hides the text for good.
func (p *Page) findReveals(n NodeID) (chain []NodeID, ok bool) {
	t := p.tree
	prev := n
	for a, d := t.nodes[n].parent, 0; a != NoNode && t.valid(a) && d < 1<<16; prev, a, d = a, t.nodes[a].parent, d+1 {
		if t.nodes[a].kind != NodeElement {
			continue
		}
		switch {
		case t.nodes[a].tag == "details" && !t.attrBool(a, "open") && !p.inFirstSummary(a, prev):
			chain = append(chain, a)
		case p.untilFound(a):
			chain = append(chain, a)
		case t.nodes[a].style != nil && t.nodes[a].style.Display == DisplayNone:
			return nil, false
		}
	}
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain, len(chain) > 0
}

// untilFound reports whether an element has hidden=until-found.
func (p *Page) untilFound(a NodeID) bool {
	v, ok := p.tree.Attr(a, "hidden")
	return ok && asciiLower(trimHTMLSpace(v)) == "until-found"
}

// inFirstSummary reports whether child is the first summary child of a
// details element: the part that shows while it is closed.
func (p *Page) inFirstSummary(details, child NodeID) bool {
	t := p.tree
	for c := t.nodes[details].first; c != NoNode; c = t.nodes[c].next {
		if t.nodes[c].kind == NodeElement && t.nodes[c].tag == "summary" {
			return c == child
		}
	}
	return false
}

// findBlock returns the nearest ancestor that is not inline level, or is a
// button: a match does not cross from one to another.
func (p *Page) findBlock(n NodeID) NodeID {
	t := p.tree
	for d := 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		st := t.nodes[n].style
		// A button keeps its label to itself, however it is displayed (observed
		// in browsers).
		if st == nil || t.nodes[n].tag == "button" {
			return n
		}
		switch st.Display {
		case DisplayInline, DisplayInlineBlock, DisplayInlineFlex, DisplayInlineGrid, DisplayInlineTable, DisplayContents, DisplayInlineListItem:
			continue
		}
		return n
	}
	return NoNode
}

func kmpTable(q []rune) []int {
	f := make([]int, len(q))
	k := 0
	for i := 1; i < len(q); i++ {
		for k > 0 && q[i] != q[k] {
			k = f[k-1]
		}
		if q[i] == q[k] {
			k++
		}
		f[i] = k
	}
	return f
}

// searchBuf appends the matches in one run: the occurrences of q, left to
// right without overlap, that pass the whole-word test.
func (p *Page) searchBuf(b *findBuf, q []rune, fail []int, opts FindOptions, out *[]FindMatch) {
	k := 0
	next := 0 // the first character a match may start at
	for i, c := range b.chars {
		for k > 0 && (k == len(q) || c != q[k]) {
			k = fail[k-1]
		}
		if c == q[k] {
			k++
		}
		if k < len(q) {
			continue
		}
		start, end := i+1-len(q), i+1
		if start < next {
			continue
		}
		if opts.WholeWord {
			if start > 0 && findWordRune(b.orig[start-1]) || end < len(b.orig) && findWordRune(b.orig[end]) {
				continue
			}
		}
		next = end
		m := FindMatch{InControl: b.control, Text: string(b.orig[start:end])}
		for j := start; j < end; j++ {
			ps := b.pos[j]
			if n := len(m.pieces); n > 0 && m.pieces[n-1].node == ps.node {
				m.pieces[n-1].hi = ps.hi
			} else {
				m.pieces = append(m.pieces, ps)
			}
		}
		m.Start = TextPosition{m.pieces[0].node, m.pieces[0].lo}
		last := m.pieces[len(m.pieces)-1]
		m.End = TextPosition{last.node, last.hi}
		*out = append(*out, m)
		if len(*out) >= maxFindMatches {
			return
		}
	}
}

// ---- boxes, reveal and scrolling -----------------------------------------

// pieceNode is the text node a piece's boxes are in: the synthetic text of a
// control, or the text node itself.
func (p *Page) pieceNode(m *FindMatch, ps findPiece) NodeID {
	if m.InControl {
		if c := p.control(ps.node); c != nil {
			return c.kidText
		}
		return NoNode
	}
	return ps.node
}

// matchRects returns the boxes of a match in viewport px.
func (p *Page) matchRects(m *FindMatch) []Rect {
	var out []Rect
	frags := p.fragIndex()
	memo := map[segKey][]int32{}
	for _, ps := range m.pieces {
		n := p.pieceNode(m, ps)
		if n == NoNode || int(n) >= len(frags) {
			continue
		}
		for _, fr := range frags[n] {
			r := p.shifted(fr)
			for _, sp := range p.fragSpans(fr.f, ps.lo, ps.hi, memo) {
				out = append(out, Rect{r.X + sp[0], r.Y, sp[1] - sp[0], r.H})
			}
		}
	}
	return out
}

// revealMatch shows the content a match is in (HTML Standard section 6.1,
// the ancestor revealing algorithm): from the outermost, a hidden=until-found
// element gets beforematch and loses the attribute, and a closed details
// element opens. It reports whether anything changed.
func (p *Page) revealMatch(m *FindMatch) bool {
	if m.InControl {
		return false
	}
	return p.revealFrom(m.Start.Node)
}

// RevealAncestors shows the content an element is in, as find in page does
// for a match: from the outermost, a hidden=until-found ancestor gets a
// beforematch event and loses the attribute, and a closed details ancestor
// opens (its toggle event follows with the page's other tasks). It reports
// whether anything changed. This is the ancestor revealing algorithm of the
// HTML Standard (section 6.1), which a script also runs for scrollIntoView
// with hidden content and for fragment navigation.
func (p *Page) RevealAncestors(id NodeID) bool {
	if !p.tree.valid(id) {
		return false
	}
	return p.revealFrom(id)
}

func (p *Page) revealFrom(node NodeID) bool {
	chain, ok := p.findReveals(node)
	if !ok {
		return false
	}
	changed := false
	t := p.tree
	for _, a := range chain {
		if !t.valid(a) {
			continue
		}
		switch {
		case p.untilFound(a):
			p.dispatchTrusted(a, EventBeforeMatch, true, false, nil)
			p.editAttr(a, "hidden", "", true)
			changed = true
		case t.nodes[a].tag == "details" && !t.attrBool(a, "open"):
			p.editAttr(a, "open", "", false)
			changed = true
		}
	}
	if changed {
		p.settleDetails()
		p.Layout()
	}
	return changed
}

// scrollMatchIntoView scrolls every scroll container above a match so the
// match is in the middle of its scrollport, unless it is inside it already.
func (p *Page) scrollMatchIntoView(m *FindMatch) {
	var el NodeID
	if len(m.pieces) > 0 {
		el = p.tree.nodes[m.pieces[0].node].parent
		if m.InControl {
			el = m.pieces[0].node
		}
	}
	p.Layout()
	for n, d := el, 0; n != NoNode && p.tree.valid(n) && d < 4096; n, d = p.tree.nodes[n].parent, d+1 {
		p.Layout()
		f := p.boxFragment(n)
		if f == nil || f.scr == nil {
			continue
		}
		rs := p.matchRects(m)
		if len(rs) == 0 {
			return
		}
		r := rs[0]
		sd := f.scr
		var port Rect
		if n == p.tree.root {
			port = Rect{sd.cx, sd.cy, sd.cw, sd.ch}
		} else {
			cr, ok := p.BoundingClientRect(n)
			if !ok {
				continue
			}
			port = Rect{cr.X + sd.cx, cr.Y + sd.cy, sd.cw, sd.ch}
		}
		ox, oy := p.scrollOf(n, sd)
		nx, ny := ox, oy
		if r.Y < port.Y || r.Y+r.H > port.Y+port.H {
			ny = oy + (r.Y + r.H/2) - (port.Y + port.H/2)
		}
		if r.X < port.X || r.X+r.W > port.X+port.W {
			nx = ox + (r.X + r.W/2) - (port.X + port.W/2)
		}
		if nx != ox || ny != oy {
			p.ScrollTo(n, nx, ny)
		}
	}
}

// ---- paint -----------------------------------------------------------------

// Chrome's find highlights: yellow for a match, orange for the active one,
// with black text.
var (
	findFill       = rgb8(0xff, 0xff, 0x00)
	findActiveFill = rgb8(0xff, 0x96, 0x32)
)

// findPaint is the matches of a paint, by the text node they draw in.
type findPaint struct {
	by   map[NodeID][]findSpanRef
	memo map[segKey][]int32
}

type findSpanRef struct {
	lo, hi int
	active bool
}

// findView resolves the search for painting; nil when there is none.
func (p *Page) findView() *findPaint {
	if p.layer == nil || p.layer.find == nil || !p.laidOut {
		return nil
	}
	f := p.layer.find
	if !f.valid || f.layouts != p.layouts {
		p.findRefresh()
		f = p.layer.find
	}
	fp := &findPaint{by: map[NodeID][]findSpanRef{}, memo: map[segKey][]int32{}}
	for i := range f.matches {
		m := &f.matches[i]
		for _, ps := range m.pieces {
			if n := p.pieceNode(m, ps); n != NoNode {
				fp.by[n] = append(fp.by[n], findSpanRef{ps.lo, ps.hi, i == f.active})
			}
		}
	}
	return fp
}

// paintFind fills the matches of a text fragment under its glyphs and returns
// the spans so the text is drawn again over them in black.
func (q *painter) paintFind(op *paintOp, node NodeID) []selSpan {
	if !q.findDone {
		q.findDone = true
		q.find = q.p.findView()
	}
	if q.find == nil {
		return nil
	}
	refs := q.find.by[node]
	if len(refs) == 0 {
		return nil
	}
	top, h := op.y, op.f.H
	if ln, off := lineAbove(op.f); ln != nil && ln.H > h {
		top, h = op.y-off, ln.H
	}
	var out []selSpan
	for _, ref := range refs {
		fill, fg, ok := q.p.findColors(node, ref.active)
		if !ok {
			continue
		}
		for _, sp := range q.p.fragSpans(op.f, ref.lo, ref.hi, q.find.memo) {
			r := q.snapRect(op.x+sp[0], top, sp[1]-sp[0], h)
			q.l.FillRect(q.uid(node, partSelection, 1<<20+len(out)), r, SolidPaint(fill))
			out = append(out, selSpan{r, fg})
		}
	}
	return out
}

// findColors returns the background and text colour of a match in a text
// node: the ::search-text style of the node's parent element, or its
// ::search-text:current style for the active match (CSS Pseudo-Elements 4
// section 3.3; the user agent sheet gives the colours browsers use). ok is
// false when the author made the background transparent: the match then
// shows no highlight.
func (p *Page) findColors(node NodeID, active bool) (bg, fg Color, ok bool) {
	bg, fg = findFill, rgb8(0, 0, 0)
	if active {
		bg = findActiveFill
	}
	if p.styles == nil {
		return bg, fg, true
	}
	n := p.DOMNode(p.tree.Parent(node))
	if !n.Valid() || n.Kind() != onehtml.ElementNode {
		return bg, fg, true
	}
	kind := "search-text"
	if active {
		kind = "search-text:current"
	}
	cs := p.styles.PseudoStyle(n, kind)
	if cs == nil {
		return bg, fg, true
	}
	st := ComputedFrom(cs, p.opts.DevicePixelRatio)
	return st.BackgroundColor, st.Color, st.BackgroundColor.A > 0
}
