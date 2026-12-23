package onerender

import (
	"math"
	"strings"

	"recursiveai.org/go/onehtml"
)

// Editing in a contenteditable host (HTML Standard section 6.8; Input Events
// Level 2; UI Events composition events). The page edits the document it was
// loaded from through an onehtml editor and takes each edit back as a change
// set, so restyle, relayout and repaint stay incremental. Pages a Builder
// drives have no document of their own to edit and refuse these commands.

// StaticRange is a range of the document as a beforeinput event reports the
// part of it the edit will change (Input Events section 5.1.2): boundary
// points like those of a DOM Range.
type StaticRange struct {
	StartContainer NodeID
	StartOffset    int
	EndContainer   NodeID
	EndOffset      int
}

// editEntry is one step of the history: the document as it was, and where the
// selection stood.
type editEntry struct {
	doc  *onehtml.Document
	host int
	sel  selPaths
}

// selPaths is a selection as paths from the host through child indexes.
type selPaths struct{ a, f selPath }

type selPath struct {
	path []int
	off  int
}

// docComp is a composition in progress in a host: the text it occupies is in
// the document, in a text node, from start for length UTF-16 units.
type docComp struct {
	node          int // document index of the text node
	start, length int
	host          NodeID
	started       bool // the first text has been put in
}

// hostEditState is the editing state of a page.
type hostEditState struct {
	ed     *onehtml.Editor
	doc    *onehtml.Document // the snapshot the editor and the history are for
	undo   []editEntry
	redo   []editEntry
	group  string       // history group of the last edit
	after  TextPosition // where that edit left the caret
	goalX  float64      // the x a run of up and down moves keeps
	goalOK bool
	// upAt is a caret that End left at the start of the next line, where a
	// line wrapped at a space: it still belongs to the line it came from for
	// Home, End, Up and Down, which then start from upRect (observed in
	// browsers; a caret rectangle of the position itself is on the next line).
	upAt   TextPosition
	upRect Rect
	upOK   bool
	typing typingFmt
	typeAt TextPosition // the caret the typing format was set at
	comp   *docComp
	// forceGroup is the history group every edit joins while it is set: the
	// typing commands of ExecCommand undo together, as in browsers.
	forceGroup string
}

const maxEditHistory = 200

func (p *Page) hostEdit() *hostEditState {
	if p.edit == nil {
		p.edit = &hostEditState{}
	}
	return p.edit
}

// editor returns the onehtml editor for the page's current document. A page
// whose document was replaced by the host starts over with an empty history.
func (es *hostEditState) editor(p *Page) *onehtml.Editor {
	if es.ed == nil || es.doc != p.doc || es.ed.Document() != p.doc {
		es.ed = p.doc.Edit(onehtml.WithEditorLimits(onehtml.EditorLimits{MaxNodes: -1}))
		es.doc = p.doc
		es.undo, es.redo, es.group = nil, nil, ""
	}
	return es.ed
}

// docComposing reports whether a composition is open in an editing host.
func (p *Page) docComposing() bool { return p.edit != nil && p.edit.comp != nil }

// ---- points ----------------------------------------------------------------

// domPoint converts a selection point of the styled tree to a document point.
func (p *Page) domPoint(pt TextPosition) (dpt, bool) {
	n := p.DOMNode(pt.Node)
	if !n.Valid() {
		return dpt{}, false
	}
	if p.tree.Kind(pt.Node) == NodeText {
		return dpt{n.Index(), pt.Offset}, true
	}
	if ch := p.childAt(pt.Node, pt.Offset); ch != NoNode {
		if cn := p.DOMNode(ch); cn.Valid() {
			i := 0
			for s := cn.PrevSibling(); s.Valid(); s = s.PrevSibling() {
				i++
			}
			return dpt{n.Index(), i}, true
		}
	}
	return dpt{n.Index(), countKids(n)}, true
}

func countKids(n onehtml.Node) int {
	i := 0
	for range n.Children() {
		i++
	}
	return i
}

// treePoint converts a document point of the current document to a selection
// point of the styled tree.
func (p *Page) treePoint(d dpt) (TextPosition, bool) {
	n := p.doc.NodeAt(d.n)
	if !n.Valid() {
		return TextPosition{}, false
	}
	id := p.NodeOf(n)
	if id == NoNode {
		return TextPosition{}, false
	}
	if n.Kind() == onehtml.TextNode {
		return TextPosition{id, d.off}, true
	}
	i, seen := 0, 0
	for ch := range n.Children() {
		if seen == d.off {
			break
		}
		seen++
		if p.NodeOf(ch) != NoNode {
			i++
		}
	}
	return TextPosition{id, i}, true
}

// hostSel returns the selection inside a host; when the document's selection
// lies elsewhere the caret is at the start of the host.
func (p *Page) hostSel(host NodeID) (a, f TextPosition) {
	if s := p.sel; s != nil {
		if p.EditingHost(s.anchor.Node) == host && p.EditingHost(s.focus.Node) == host {
			return s.anchor, s.focus
		}
	}
	st := p.hostStart(host)
	return st, st
}

// hostStart is the first caret stop of a host.
func (p *Page) hostStart(host NodeID) TextPosition {
	for _, l := range p.hostLeaves(host) {
		if stops := p.leafStops(l); len(stops) > 0 {
			return stops[0]
		}
	}
	return TextPosition{host, 0}
}

func (p *Page) hostEnd(host NodeID) TextPosition {
	leaves := p.hostLeaves(host)
	for i := len(leaves) - 1; i >= 0; i-- {
		if stops := p.leafStops(leaves[i]); len(stops) > 0 {
			return stops[len(stops)-1]
		}
	}
	return TextPosition{host, 0}
}

// ---- history paths -----------------------------------------------------------

func pathOf(host onehtml.Node, n onehtml.Node, off int) selPath {
	var rev []int
	for c := n; c.Valid() && c.Index() != host.Index() && len(rev) < 1<<12; c = c.Parent() {
		i := 0
		for s := c.PrevSibling(); s.Valid(); s = s.PrevSibling() {
			i++
		}
		rev = append(rev, i)
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return selPath{rev, off}
}

func (sp selPath) resolve(host onehtml.Node) (dpt, bool) {
	n := host
	for _, i := range sp.path {
		c := n.FirstChild()
		for ; i > 0 && c.Valid(); i-- {
			c = c.NextSibling()
		}
		if !c.Valid() {
			return dpt{host.Index(), 0}, false
		}
		n = c
	}
	return dpt{n.Index(), sp.off}, true
}

func (p *Page) pathsOf(host NodeID, a, f TextPosition) (selPaths, bool) {
	hn := p.DOMNode(host)
	da, ok1 := p.domPoint(a)
	df, ok2 := p.domPoint(f)
	if !hn.Valid() || !ok1 || !ok2 {
		return selPaths{}, false
	}
	return selPaths{pathOf(hn, p.doc.NodeAt(da.n), da.off), pathOf(hn, p.doc.NodeAt(df.n), df.off)}, true
}

// ---- the edit runner ---------------------------------------------------------

// editOp is one edit of a host: what to tell listeners, the range it acts on
// and what it does to the document.
type editOp struct {
	inputType string
	data      string
	dataNull  bool
	group     string // edits of one group that follow each other undo as one
	// ra and rb are the range the edit acts on, in tree points; run makes the
	// change and returns the selection that results.
	ra, rb TextPosition
	run    func(c *ec, a, b dpt) (anchor, focus dpt)
	// composing marks the events of a composition.
	composing bool
	// transfer delivers data as a data transfer, not as data (a paste into a
	// rich-text host).
	transfer bool
	// xfer, when set, is the data transfer beforeinput and input carry in
	// place of data.
	xfer *DataTransfer
	// noHistory keeps the edit out of the history (the rest of a composition).
	noHistory bool
	// target is the element beforeinput goes to when it is not the host.
	target   NodeID
	retarget bool
	// replacesHover marks an edit that browsers carry out by replacing the
	// inline element a still pointer is over, when the edit starts inside it.
	replacesHover bool
}

func (p *Page) newEC(host NodeID, es *hostEditState) (*ec, bool) {
	hn := p.DOMNode(host)
	if !hn.Valid() || p.owned || p.doc == nil {
		return nil, false
	}
	c := &ec{ed: es.editor(p), host: hn.Index(), plain: p.hostPlain(host), spaceAfter: es.forceGroup != ""}
	if st := p.tree.nodes[host].style; st != nil && st.Collapse != WhiteSpaceCollapseCollapse {
		c.pre = true
	}
	return c, true
}

// runEdit makes an edit in a host: beforeinput, the change through the
// editor, the update of the page, the new selection, the history entry and
// input. It reports whether the document changed.
func (p *Page) runEdit(host NodeID, op editOp) bool {
	if p.owned || p.doc == nil || !p.tree.valid(host) {
		return false
	}
	es := p.hostEdit()
	if es.forceGroup != "" {
		op.group = es.forceGroup
	}
	p.Layout()
	ev := func(e *Event) {
		e.InputType, e.Data, e.DataNull, e.IsComposing = op.inputType, op.data, op.dataNull, op.composing
		if op.transfer {
			dt := p.NewDataTransfer()
			dt.SetData("text/plain", op.data)
			e.Data, e.DataNull, e.DataTransfer = "", true, dt.view(dtReadOnly)
		}
		if op.xfer != nil {
			e.Data, e.DataNull, e.DataTransfer = "", true, op.xfer
		}
		if !p.hostPlain(host) {
			// a plaintext-only host reports no target range
			e.TargetRanges = []StaticRange{{op.ra.Node, op.ra.Offset, op.rb.Node, op.rb.Offset}}
		}
	}
	// The events of a composition cannot be canceled (Input Events section 5.1.2).
	tgt := host
	if op.retarget && p.tree.valid(op.target) {
		tgt = op.target
	}
	if !p.dispatchTrusted(tgt, "beforeinput", true, !op.composing, ev) {
		return false
	}
	if !p.tree.valid(host) || !p.DOMNode(host).Valid() {
		return false
	}
	c, ok := p.newEC(host, es)
	if !ok {
		return false
	}
	da, ok1 := p.domPoint(op.ra)
	db, ok2 := p.domPoint(op.rb)
	if !ok1 || !ok2 {
		return false
	}
	if c.cmp(da, db) > 0 {
		da, db = db, da
	}
	if op.replacesHover {
		p.noteHoverReplaced(host, op.ra)
	}
	selA, selF := p.hostSel(host)
	before, haveBefore := p.pathsOf(host, selA, selF)
	prevDoc, hostIdx := p.doc, c.host
	na, nf := op.run(c, da, db)
	c.tidy(&na, &nf)
	if c.err != nil {
		c.ed.Discard()
		return false
	}
	cs := c.ed.Commit()
	switch {
	case !cs.Empty():
		if err := p.update(c.ed.Document(), cs); err != nil {
			return false
		}
	case !op.composing:
		return false
	}
	// (a composition step that leaves the text as it was still happened)
	es.doc = p.doc
	if !p.finishEdit(host, es, op, prevDoc, hostIdx, before, haveBefore, na, nf) {
		return false
	}
	p.dispatchTrusted(host, "input", true, false, ev2(op))
	return true
}

func ev2(op editOp) func(*Event) {
	return func(e *Event) {
		e.InputType, e.Data, e.DataNull, e.IsComposing = op.inputType, op.data, op.dataNull || op.transfer || op.composing && op.data == "", op.composing
		if op.transfer {
			e.Data = ""
		}
		if op.xfer != nil {
			e.Data, e.DataNull, e.DataTransfer = "", true, op.xfer
		}
	}
}

// finishEdit moves the selection after an edit and records the history.
func (p *Page) finishEdit(host NodeID, es *hostEditState, op editOp, prevDoc *onehtml.Document, hostIdx int, before selPaths, haveBefore bool, na, nf dpt) bool {
	ta, ok1 := p.treePoint(na)
	tf, ok2 := p.treePoint(nf)
	if !ok1 || !ok2 {
		ta = p.hostStart(host)
		tf = ta
	}
	if !op.noHistory && haveBefore {
		merge := op.group != "" && op.group == es.group && p.sel != nil && p.sel.anchor == p.sel.focus && p.sel.focus == es.after && len(es.undo) > 0
		if !merge {
			es.undo = append(es.undo, editEntry{doc: prevDoc, host: hostIdx, sel: before})
			if len(es.undo) > maxEditHistory {
				es.undo = es.undo[len(es.undo)-maxEditHistory:]
			}
		}
		es.redo = nil
		es.group = op.group
	}
	es.goalOK, es.upOK = false, false
	es.typing = typingFmt{}
	p.setDocSelection(ta, tf, false)
	es.after = tf
	p.in().caretT = p.in().now
	p.Layout()
	p.keepHostCaretVisible(host)
	return true
}

// keepHostCaretVisible scrolls the page so the caret shows.
func (p *Page) keepHostCaretVisible(host NodeID) {
	if p.sel == nil {
		return
	}
	n := p.sel.focus.Node
	if p.tree.Kind(n) == NodeText {
		n = p.tree.Parent(n)
	}
	if n != NoNode {
		// only as far as the caret needs: a host taller than the viewport
		// does not jump to its top
		p.scrollRectIntoView(n, func() (Rect, bool) {
			if p.sel == nil {
				return Rect{}, false
			}
			return p.caretRect(p.sel.focus)
		})
	}
}

// ---- commands ----------------------------------------------------------------

// selRange returns the host's selection ordered from start to end.
func (p *Page) hostRange(host NodeID) (a, b TextPosition) {
	a, b = p.hostSel(host)
	if p.cmpPoints(a, b) > 0 {
		a, b = b, a
	}
	return
}

func (p *Page) hostInsert(host NodeID, s, inputType string, group string) bool {
	return p.hostInsertData(host, s, inputType, group, nil)
}

// hostInsertData is hostInsert with the data transfer the input events carry
// in place of the text; data may be nil.
func (p *Page) hostInsertData(host NodeID, s, inputType, group string, data *DataTransfer) bool {
	if s == "" {
		return false
	}
	es := p.hostEdit()
	ra, rb := p.hostRange(host)
	plain := p.hostPlain(host)
	tf := typingFmt{}
	if es.typing != (typingFmt{}) && es.typeAt == rb && ra == rb {
		tf = es.typing
	}
	lines := textLines(s)
	op := editOp{inputType: inputType, data: s, ra: ra, rb: rb, group: group, transfer: inputType == "insertFromPaste" && !plain, replacesHover: inputType == "insertFromPaste", xfer: data}
	if inputType == "insertFromPaste" {
		op.target, op.retarget = p.selTarget(host, ra), true
	}
	if len(lines) > 1 && inputType == "insertText" {
		op.data = s
	}
	op.run = func(c *ec, a, b dpt) (dpt, dpt) {
		c.keepText = inputType == "insertFromPaste" && !plain
		pt := a
		if inputType == "insertReplacementText" && a.n == b.n && a.off < b.off && c.isText(a.n) && len(lines) == 1 {
			// A word replaced inside one text node keeps the formatting around
			// it, even when it is the whole of a bold or italic run.
			d := c.data(a.n)
			c.setData(a.n, d[:byteOffset(d, a.off)]+s+d[byteOffset(d, b.off):])
			pt = dpt{a.n, a.off + utf16Len(s)}
			return pt, pt
		}
		if a != b {
			pt = c.deleteRange(a, b)
			if tf.zero() {
				// text that replaces a whole bold (italic, underlined) run
				// stays in that format
				tf = c.emptied
			}
		}
		for i, ln := range lines {
			if i > 0 {
				if plain || c.plain {
					pt = c.insertBreak(pt)
				} else {
					pt = c.splitBlock(pt)
				}
			}
			if ln != "" {
				pt = c.insertText(pt, ln, tf)
				tf = typingFmt{}
			}
		}
		pt = c.norm(pt)
		return pt, pt
	}
	return p.runEdit(host, op)
}

func (p *Page) hostBreak(host NodeID, paragraph bool) bool {
	ra, rb := p.hostRange(host)
	typ, plain := "insertLineBreak", p.hostPlain(host)
	if paragraph && !plain {
		typ = "insertParagraph"
	}
	return p.runEdit(host, editOp{inputType: typ, dataNull: true, ra: ra, rb: rb, replacesHover: typ == "insertParagraph", run: func(c *ec, a, b dpt) (dpt, dpt) {
		pt := a
		if a != b {
			pt = c.deleteRange(a, b)
		}
		if typ == "insertParagraph" {
			pt = c.splitBlock(pt)
		} else {
			pt = c.insertBreak(pt)
		}
		return pt, pt
	}})
}

// hostDelete deletes the selection, or the unit the caret is next to.
func (p *Page) hostDelete(host NodeID, fwd, word bool) bool {
	ra, rb := p.hostRange(host)
	typ := "deleteContentBackward"
	switch {
	case ra == rb && fwd && word:
		typ = "deleteWordForward"
	case ra == rb && word:
		typ = "deleteWordBackward"
	case fwd:
		typ = "deleteContentForward"
	}
	if ra == rb {
		to, ok := p.deleteTarget(host, ra, fwd, word)
		if !ok {
			// nothing to delete: listeners still hear about the attempt
			p.dispatchTrusted(host, "beforeinput", true, true, func(e *Event) {
				e.InputType, e.DataNull = typ, true
				if !p.hostPlain(host) {
					e.TargetRanges = []StaticRange{{ra.Node, ra.Offset, ra.Node, ra.Offset}}
				}
			})
			return false
		}
		if fwd {
			rb = to
		} else {
			ra = to
		}
		ra, rb = p.deleteReport(host, ra, rb)
	}
	group := ""
	if !word && ra != rb {
		// repeated Backspace (or Delete) undoes as one step
		group = typ
	}
	var emptied typingFmt
	done := p.runEdit(host, editOp{inputType: typ, dataNull: true, ra: ra, rb: rb, group: group, run: func(c *ec, a, b dpt) (dpt, dpt) {
		pt := c.deleteRange(a, b)
		emptied = c.emptied
		return pt, pt
	}})
	if done && !emptied.zero() && p.sel != nil && p.sel.anchor == p.sel.focus {
		// A delete that empties a bold, italic or underline element leaves the
		// caret in that format: the next text typed there has it (observed in
		// browsers).
		es := p.hostEdit()
		es.typing, es.typeAt = emptied, p.sel.focus
	}
	return done
}

// deleteReport puts the ends of a range a delete is about to remove into the
// form browsers report them in: the end after a line break or at the start of
// a block is a point of the element, the start after text is the end of that
// text.
func (p *Page) deleteReport(host NodeID, ra, rb TextPosition) (TextPosition, TextPosition) {
	t := p.tree
	if t.valid(rb.Node) && t.Kind(rb.Node) == NodeText && rb.Offset == 0 && t.valid(ra.Node) && ra.Node != rb.Node {
		par := t.Parent(rb.Node)
		prev := t.nodes[rb.Node].prev
		for prev != NoNode && (t.nodes[prev].synth || t.nodes[prev].pseudo != PseudoNone) {
			prev = t.nodes[prev].prev
		}
		if prev != NoNode {
			if t.nodes[prev].tag == "br" && par != NoNode {
				rb = TextPosition{par, p.indexInParent(rb.Node)}
			}
		} else if par != NoNode && par != host && p.blockLevel(par) && p.blockOfPos(ra) != par {
			rb = TextPosition{par, 0}
		}
	}
	if t.valid(ra.Node) && t.Kind(ra.Node) != NodeText && ra.Offset > 0 {
		prev := p.childAt(ra.Node, ra.Offset-1)
		next := p.childAt(ra.Node, ra.Offset)
		if prev != NoNode && t.Kind(prev) == NodeText && !(next != NoNode && t.nodes[next].tag == "br") {
			ra = TextPosition{prev, utf16Len(t.Text(prev))}
		}
	}
	return ra, rb
}

// blockOfPos is the nearest block-level element holding a position.
func (p *Page) blockOfPos(pt TextPosition) NodeID {
	n := pt.Node
	if p.tree.valid(n) && p.tree.Kind(n) == NodeText {
		n = p.tree.Parent(n)
	}
	for d := 0; n != NoNode && d < 1<<16; d, n = d+1, p.tree.Parent(n) {
		if p.blockLevel(n) {
			return n
		}
	}
	return NoNode
}

// blockLevel reports whether an element lays out as a block.
func (p *Page) blockLevel(n NodeID) bool {
	st := p.tree.nodes[n].style
	return st != nil && (st.Display == DisplayBlock || st.Display == DisplayListItem)
}

// deleteTarget finds the other end of what Backspace or Delete removes from a
// caret.
func (p *Page) deleteTarget(host NodeID, at TextPosition, fwd, word bool) (TextPosition, bool) {
	if word && p.tree.Kind(at.Node) == NodeText {
		if to, ok := p.textRunAround(at.Node).wordStop(at, fwd); ok {
			return to, true
		}
	}
	return p.stepStop(host, at, fwd)
}

// hostFormat toggles an inline format on the selection, or for the text typed
// next at a collapsed caret.
func (p *Page) hostFormat(host NodeID, f Format) bool {
	ra, rb := p.hostRange(host)
	es := p.hostEdit()
	if ra == rb && f > FormatUnderline {
		return false // only bold, italic and underline have a typing state
	}
	if ra == rb {
		// A collapsed caret only decides what the next typed text looks like.
		if !p.dispatchTrusted(host, "beforeinput", true, true, func(e *Event) {
			e.InputType, e.DataNull = formatInputType(f, true), true
			if !p.hostPlain(host) {
				e.TargetRanges = []StaticRange{{ra.Node, ra.Offset, ra.Node, ra.Offset}}
			}
		}) {
			return false
		}
		want := int8(1)
		if pend := es.typingFor(f, es.typeAt == ra); pend != 0 {
			want = -pend
		} else if c, ok := p.newEC(host, es); ok {
			if d, ok := p.domPoint(ra); ok && c.insideFormat(c.norm(d).n, f) >= 0 {
				want = -1
			}
		}
		if es.typeAt != ra {
			es.typing = typingFmt{}
		}
		es.typeAt = ra
		switch f {
		case FormatBold:
			es.typing.bold = want
		case FormatItalic:
			es.typing.italic = want
		default:
			es.typing.underline = want
		}
		return true
	}
	removed := false
	selA, selF := p.hostSel(host)
	backward := p.cmpPoints(selA, selF) > 0
	done := p.runEdit(host, editOp{inputType: formatInputType(f, true), dataNull: true, ra: ra, rb: rb, run: func(c *ec, a, b dpt) (dpt, dpt) {
		c.keepText = true
		nodes := c.textNodesBetween(a, b)
		if len(nodes) == 0 {
			return a, b
		}
		on := !c.allFormatted(nodes, f)
		removed = !on
		switch {
		case on && f == FormatSuperscript:
			c.setFormat(nodes, FormatSubscript, false) // the two exclude each other
		case on && f == FormatSubscript:
			c.setFormat(nodes, FormatSuperscript, false)
		}
		c.setFormat(nodes, f, on)
		first, last := nodes[0], nodes[len(nodes)-1]
		start, end := dpt{first, 0}, dpt{last, utf16Len(c.data(last))}
		if backward {
			// the selection keeps its direction
			return end, start
		}
		return start, end
	}})
	if done && removed {
		// Taking a format off leaves the elements the pointer is over where they
		// are, so a still pointer is not sent over or out events (observed in
		// browsers); putting one on makes new elements, which it is.
		p.in().hoverStale = false
	}
	return done
}

func (es *hostEditState) typingFor(f Format, same bool) int8 {
	if !same {
		return 0
	}
	switch f {
	case FormatBold:
		return es.typing.bold
	case FormatItalic:
		return es.typing.italic
	}
	return es.typing.underline
}

func formatInputType(f Format, _ bool) string {
	switch f {
	case FormatItalic:
		return "formatItalic"
	case FormatUnderline:
		return "formatUnderline"
	case FormatStrikeThrough:
		return "formatStrikeThrough"
	case FormatSuperscript:
		return "formatSuperscript"
	case FormatSubscript:
		return "formatSubscript"
	}
	return "formatBold"
}

// historyStep undoes or redoes the last edit of the host.
func (p *Page) historyStep(host NodeID, redo bool) bool {
	es := p.hostEdit()
	if p.owned || p.doc == nil || es.doc != p.doc {
		return false
	}
	stack := &es.undo
	other := &es.redo
	typ := "historyUndo"
	if redo {
		stack, other, typ = &es.redo, &es.undo, "historyRedo"
	}
	if len(*stack) == 0 {
		return false
	}
	e := (*stack)[len(*stack)-1]
	hn := p.DOMNode(host)
	if !hn.Valid() || hn.Index() != e.host {
		return false
	}
	a, f := p.hostSel(host)
	// An undo or redo reports the selection as its target range.
	ev := func(x *Event) {
		x.InputType, x.DataNull = typ, true
		x.TargetRanges = []StaticRange{{a.Node, a.Offset, f.Node, f.Offset}}
	}
	if !p.dispatchTrusted(host, "beforeinput", true, true, ev) {
		return false
	}
	c, ok := p.newEC(host, es)
	if !ok {
		return false
	}
	cur, haveCur := p.pathsOf(host, a, f)
	curDoc := p.doc
	html := e.doc.NodeAt(e.host).InnerHTML()
	if err := c.ed.SetInnerHTML(c.nd(c.host), html); err != nil {
		c.ed.Discard()
		return false
	}
	cs := c.ed.Commit()
	if !cs.Empty() {
		if err := p.update(c.ed.Document(), cs); err != nil {
			return false
		}
	}
	es.doc = p.doc
	*stack = (*stack)[:len(*stack)-1]
	if haveCur {
		*other = append(*other, editEntry{doc: curDoc, host: e.host, sel: cur})
	}
	hn = p.doc.NodeAt(e.host)
	da, _ := e.sel.a.resolve(hn)
	df, _ := e.sel.f.resolve(hn)
	ta, ok1 := p.treePoint(da)
	tf, ok2 := p.treePoint(df)
	if !ok1 || !ok2 {
		ta = p.hostStart(host)
		tf = ta
	}
	es.group, es.goalOK, es.upOK, es.typing = "", false, false, typingFmt{}
	p.setDocSelection(ta, tf, false)
	es.after = tf
	p.in().caretT = p.in().now
	p.Layout()
	p.keepHostCaretVisible(host)
	p.dispatchTrusted(host, "input", true, false, func(x *Event) { x.InputType, x.DataNull = typ, true })
	return true
}

// ---- moving the caret --------------------------------------------------------

// setHostSel moves the selection of a host; extend keeps the anchor.
func (p *Page) setHostSel(host NodeID, to TextPosition, extend bool) {
	to = p.textForm(to)
	a, _ := p.hostSel(host)
	if !extend {
		a = to
	}
	p.setDocSelection(a, to, false)
	p.in().caretT = p.in().now
	p.keepHostCaretVisible(host)
}

// textForm writes a point at an element boundary as a point in the text next
// to it when there is one: the end of the text before it, else the start of
// the text after it, as browsers report a caret that moved past a break or a
// non-editable element.
func (p *Page) textForm(pt TextPosition) TextPosition {
	t := p.tree
	if !t.valid(pt.Node) || t.Kind(pt.Node) == NodeText {
		return pt
	}
	if pt.Offset > 0 {
		if prev := p.childAt(pt.Node, pt.Offset-1); prev != NoNode && t.Kind(prev) == NodeText {
			return TextPosition{prev, utf16Len(t.Text(prev))}
		}
	}
	if next := p.childAt(pt.Node, pt.Offset); next != NoNode && t.Kind(next) == NodeText {
		return TextPosition{next, 0}
	}
	return pt
}

// hostMove handles the keys that move the caret or extend the selection.
func (p *Page) hostMove(host NodeID, k KeyInput) bool {
	ctrl := k.Modifiers&(ModControl|ModMeta) != 0
	alt := k.Modifiers&ModAlt != 0
	shift := k.Modifiers&ModShift != 0
	es := p.hostEdit()
	a, f := p.hostSel(host)
	lo, hi := a, f
	if p.cmpPoints(lo, hi) > 0 {
		lo, hi = hi, lo
	}
	vertical := false
	var to TextPosition
	ok := true
	// the caret's rectangle as the line it belongs to has it
	lineRect := func(pt TextPosition) (Rect, bool) {
		if es.upOK && a == f && es.upAt == pt {
			return es.upRect, true
		}
		return p.caretRect(pt)
	}
	keepUp := false
	switch k.Key {
	case "ArrowLeft", "ArrowRight":
		fwd := k.Key == "ArrowRight"
		switch {
		case !shift && a != f && !ctrl && !alt:
			to = lo
			if fwd {
				to = hi
			}
		case ctrl || alt:
			to, ok = p.wordStop(host, f, fwd)
		default:
			to, ok = p.stepStop(host, f, fwd)
		}
		if !ok {
			to, ok = f, true
		}
	case "ArrowUp", "ArrowDown":
		vertical = true
		to = p.verticalStop(host, f, k.Key == "ArrowDown", lineRect)
	case "PageUp", "PageDown":
		vertical = true
		cur, okr := lineRect(f)
		if !okr {
			return true
		}
		if !es.goalOK {
			es.goalX, es.goalOK = cur.X, true
		}
		_, vh := p.Viewport()
		y := cur.Y + cur.H/2 + vh
		if k.Key == "PageUp" {
			y = cur.Y + cur.H/2 - vh
		}
		to, ok = p.hostPointAt(host, es.goalX, y)
		if !ok {
			to = f
		}
		if k.Key == "PageDown" && y >= p.hostBottom(host) {
			// a page past the last line is the end of the content
			to = p.hostEnd(host)
		} else if k.Key == "PageUp" && y < p.hostTop(host) {
			to = p.hostStart(host)
		}
	case "Home", "End":
		if ctrl {
			to = p.hostStart(host)
			if k.Key == "End" {
				to = p.hostEnd(host)
			}
			break
		}
		cur, okr := lineRect(f)
		if !okr {
			return true
		}
		x := -1e7
		if k.Key == "End" {
			x = 1e7
		}
		to, ok = p.hostPointAt(host, x, cur.Y+cur.H/2)
		if !ok {
			to = f
		}
		if k.Key == "End" {
			if past := p.pastWrapSpace(to, cur); past != to {
				to, keepUp = past, true
				es.upAt, es.upRect = past, cur
			}
		}
	default:
		return false
	}
	if !vertical {
		es.goalOK = false
	}
	es.upOK = keepUp && !shift
	p.setHostSel(host, to, shift)
	return true
}

// wordStop finds the next word boundary from a point.
func (p *Page) wordStop(host NodeID, at TextPosition, fwd bool) (TextPosition, bool) {
	cur := at
	for i := 0; i < 4; i++ {
		if p.tree.Kind(cur.Node) == NodeText {
			if to, ok := p.textRunAround(cur.Node).wordStop(cur, fwd); ok {
				return to, true
			}
		}
		nx, ok := p.stepStop(host, cur, fwd)
		if !ok {
			return cur, i > 0
		}
		cur = nx
		if p.tree.Kind(cur.Node) != NodeText {
			return cur, true
		}
	}
	return cur, true
}

// verticalStop moves a point one line up or down, keeping the x a run of such
// moves started at.
func (p *Page) verticalStop(host NodeID, f TextPosition, down bool, rect func(TextPosition) (Rect, bool)) TextPosition {
	es := p.hostEdit()
	cur, ok := rect(f)
	if !ok {
		return f
	}
	if !es.goalOK {
		es.goalX, es.goalOK = cur.X, true
	}
	ty, found := p.hostLineNear(host, cur, down)
	if !found {
		// on the first or last line a move goes to the end of the text
		if down {
			return p.hostEnd(host)
		}
		return p.hostStart(host)
	}
	if to, ok := p.hostPointAt(host, es.goalX, ty); ok {
		return to
	}
	return f
}

// ---- keys --------------------------------------------------------------------

// editKey runs the default action of a key press in a focused editing host
// and reports whether it did something with the key.
func (p *Page) editKey(k KeyInput) bool {
	host := p.focusedHost()
	if host == NoNode {
		return false
	}
	ctrl := k.Modifiers&(ModControl|ModMeta) != 0
	alt := k.Modifiers&ModAlt != 0
	shift := k.Modifiers&ModShift != 0
	p.in().caretT = p.in().now
	if alt {
		// Alt does nothing in a host (the Linux model: Control moves by word)
		return false
	}
	if ctrl && !alt {
		switch k.Key {
		case "a", "A":
			p.SelectAll()
			return true
		case "c", "C":
			p.Copy()
			return true
		case "x", "X":
			p.Cut()
			return true
		case "v", "V":
			// Ctrl+Shift+V pastes plain text, which is all this clipboard holds.
			p.Paste()
			return true
		case "z", "Z":
			p.historyStep(host, shift)
			return true
		case "y", "Y":
			p.historyStep(host, true)
			return true
		case "b", "B":
			p.ToggleFormat(FormatBold)
			return true
		case "i", "I":
			p.ToggleFormat(FormatItalic)
			return true
		case "u", "U":
			p.ToggleFormat(FormatUnderline)
			return true
		}
	}
	switch k.Key {
	case "Enter":
		if ctrl || alt {
			return false
		}
		p.hostBreak(host, !shift)
		return true
	case "Backspace":
		p.hostDelete(host, false, ctrl || alt)
		return true
	case "Delete":
		p.hostDelete(host, true, ctrl || alt)
		return true
	case "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End", "PageUp", "PageDown":
		return p.hostMove(host, k)
	}
	if !ctrl && !alt && len([]rune(k.Key)) == 1 {
		group := "typing"
		if k.Key == " " {
			group = "typing"
		}
		p.hostInsert(host, k.Key, "insertText", group)
		return true
	}
	return false
}

// ---- pointer ----------------------------------------------------------------

// pressHost places the caret for a primary press in an editing host.
func (p *Page) pressHost(host NodeID, in PointerInput, count int) {
	pos, ok := p.hostPointAt(host, in.X, in.Y)
	if !ok {
		return
	}
	if p.tree.Kind(pos.Node) == NodeText || count == 1 {
		if par := p.tree.Parent(pos.Node); par != NoNode && p.tree.Kind(pos.Node) == NodeText {
			if !(in.Modifiers&ModShift != 0 && p.sel != nil) && !p.dispatchTrusted(par, "selectstart", true, true, nil) {
				return
			}
		}
	}
	p.hostEdit().goalOK, p.hostEdit().upOK = false, false
	p.in().caretT = p.in().now
	switch {
	case in.Modifiers&ModShift != 0 && count == 1 && p.sel != nil && p.EditingHost(p.sel.anchor.Node) == host:
		p.setDocSelection(p.sel.anchor, pos, true)
	case count == 2 && p.tree.Kind(pos.Node) == NodeText:
		run := p.textRunAround(pos.Node)
		d, off := run.text, run.offset(pos)
		a, b := wordAt(d, off)
		if f := p.fragmentNear(pos.Node, in.X, in.Y); f != nil && p.atLineEnd(f, pos.Offset) && (a == b || a == off && !strings.HasPrefix(d[byteAt(d, a):], "\n")) {
			a, b = lastWordBefore(d, off, true)
		}
		from, to := run.span(a, b)
		p.setDocSelection(from, to, false)
	case count >= 3:
		p.selectHostBlock(host, pos)
	default:
		p.setDocSelection(pos, pos, true)
	}
}

// selectHostBlock selects the block that holds a point, up to the host.
func (p *Page) selectHostBlock(host NodeID, pos TextPosition) {
	n := pos.Node
	if p.tree.Kind(n) == NodeText {
		n = p.blockOf(n)
	}
	for n != NoNode && n != host && p.tree.nodes[n].style != nil && p.tree.nodes[n].style.Display.IsInlineLevel() {
		n = p.tree.Parent(n)
	}
	if n == NoNode {
		n = host
	}
	first, last := p.hostStart(n), p.hostEnd(n)
	if p.tree.Kind(first.Node) == NodeText || p.tree.Kind(last.Node) == NodeText {
		p.setDocSelection(first, last, false)
		return
	}
	p.setDocSelection(TextPosition{n, 0}, TextPosition{n, p.childCount(n)}, false)
}

// dragHost moves the focus of a selection being dragged inside a host.
func (p *Page) dragHost(host NodeID, in PointerInput) {
	if pos, ok := p.hostPointAt(host, in.X, in.Y); ok {
		p.setDocSelection(p.sel.anchor, pos, true)
	}
}

// ---- composition ------------------------------------------------------------

func (p *Page) hostCompStart(host NodeID) {
	es := p.hostEdit()
	es.comp = &docComp{node: -1, host: host}
	// the data of compositionstart is the text the composition replaces
	sel := p.selectedHostText(host)
	p.dispatchTrusted(host, "compositionstart", true, true, func(e *Event) { e.Data = sel })
}

func (p *Page) hostCompUpdate(host NodeID, text string, caret int) {
	es := p.hostEdit()
	if es.comp == nil {
		p.hostCompStart(host)
	}
	first := !es.comp.started
	es.comp.started = true
	es.compReplace(p, host, text, caret, first)
}

// compReplace puts the composition text into the document in place of the
// previous one (or of the selection for the first).
func (es *hostEditState) compReplace(p *Page, host NodeID, text string, caret int, first bool) {
	cm := es.comp
	p.dispatchTrusted(host, "compositionupdate", true, true, func(e *Event) { e.Data = text })
	var ra, rb TextPosition
	if first {
		ra, rb = p.hostRange(host)
	} else {
		id := p.NodeOf(p.doc.NodeAt(cm.node))
		ra, rb = TextPosition{id, cm.start}, TextPosition{id, cm.start + cm.length}
	}
	n16 := utf16Len(text)
	if caret < 0 || caret > n16 {
		caret = n16
	}
	op := editOp{inputType: "insertCompositionText", data: text, ra: ra, rb: rb, composing: true, noHistory: !first}
	op.run = func(c *ec, a, b dpt) (dpt, dpt) {
		pt := a
		if a != b {
			pt = c.deleteRange(a, b)
		}
		end := pt
		if text != "" {
			end = c.insertText(pt, text, typingFmt{})
		}
		if c.isText(end.n) {
			cm.node, cm.start, cm.length = end.n, end.off-n16, n16
			at := dpt{end.n, end.off - n16 + caret}
			return at, at
		}
		cm.node, cm.start, cm.length = -1, 0, 0
		return end, end
	}
	if !p.runEdit(host, op) && first {
		// a canceled first update leaves no composition behind
		es.comp = nil
		p.dispatchTrusted(host, "compositionend", true, true, func(e *Event) { e.Data = "" })
	}
}

func (p *Page) hostCompCommit(host NodeID, text string) {
	es := p.hostEdit()
	cm := es.comp
	if cm == nil {
		return
	}
	// Commit always runs the last update again with the final text, even when
	// it is the text already in place: listeners see the same beforeinput and
	// input as for any update, and the caret leaves the composition.
	switch {
	case cm.node >= 0:
		es.compReplace(p, host, text, utf16Len(text), false)
	case text != "":
		cm.started = true
		es.compReplace(p, host, text, utf16Len(text), true)
	}
	es.comp = nil
	p.dispatchTrusted(host, "compositionend", true, true, func(e *Event) { e.Data = text })
	es.after = p.selFocus()
}

func (p *Page) selFocus() TextPosition {
	if p.sel == nil {
		return TextPosition{}
	}
	return p.sel.focus
}

// hostCompositionRect is the rectangle of the composition text.
func (p *Page) hostCompositionRect() (Rect, bool) {
	cm := p.hostEdit().comp
	if cm == nil {
		return Rect{}, false
	}
	if cm.node < 0 {
		return p.hostCaretRect()
	}
	id := p.NodeOf(p.doc.NodeAt(cm.node))
	a, ok1 := p.caretRect(TextPosition{id, cm.start})
	b, ok2 := p.caretRect(TextPosition{id, cm.start + cm.length})
	if !ok1 || !ok2 {
		return Rect{}, false
	}
	if math.Abs(a.Y-b.Y) > 0.5 {
		return Rect{math.Min(a.X, b.X), a.Y, math.Max(math.Abs(b.X-a.X), 1), b.Y + b.H - a.Y}, true
	}
	return Rect{a.X, a.Y, math.Max(b.X-a.X, 1), a.H}, true
}

// hostCaretRect is the caret rectangle of the focused editing host.
func (p *Page) hostCaretRect() (Rect, bool) {
	host := p.focusedHost()
	if host == NoNode {
		return Rect{}, false
	}
	_, f := p.hostSel(host)
	return p.caretRect(f)
}

// selectedHostText is the text the selection of a host covers, empty for a
// caret: it is what a composition that starts there replaces.
func (p *Page) selectedHostText(host NodeID) string {
	if a, f := p.hostSel(host); a == f {
		return ""
	}
	return p.SelectedText()
}

// movesCaret reports whether a key only moves the caret of an editing host.
// Those keys still work while a composition is open in a host (observed in
// browsers): the caret moves inside the composition text and the composition
// stays open.
func (p *Page) movesCaret(k KeyInput) bool {
	if p.focusedHost() == NoNode || k.Modifiers&ModAlt != 0 {
		return false
	}
	switch k.Key {
	case "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End":
		return true
	}
	return false
}

// noteHoverReplaced records, before an edit that browsers make by replacing
// the inline element under a still pointer, which element the pointer will be
// taken to come from: the parent of that element. It does nothing when the
// pointer is not over an inline element that holds the start of the edit.
func (p *Page) noteHoverReplaced(host NodeID, at TextPosition) {
	st := p.in()
	h := st.hover
	if !st.ptrKnown || st.buttons != 0 || h == NoNode || h == host || !p.tree.valid(h) || !p.tree.valid(at.Node) {
		return
	}
	if s := p.tree.nodes[h].style; s == nil || !s.Display.IsInlineLevel() || !p.within(at.Node, h) || !p.within(h, host) {
		return
	}
	if par := p.tree.Parent(h); par != NoNode {
		st.hoverReplaced = par
	}
}

// byteAt is the byte offset of the UTF-16 offset off in s.
func byteAt(s string, off int) int {
	b, _ := unitToByte(s, off)
	return b
}
