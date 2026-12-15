package onerender

import (
	"strings"

	"recursiveai.org/go/onehtml"
)

// The edits of a contenteditable host, made on the document through an
// onehtml editor so that they reach the page as a change set. Everything here
// works on document nodes by index: a node's handle belongs to one snapshot,
// and the pending snapshot is replaced by the first edit that changes
// something, so every read goes through the editor's current pending
// snapshot. Text keeps the DOM's rules: positions in text are UTF-16 offsets
// and no two text nodes are adjacent after an edit.

// dpt is a boundary point of the document: a node index and an offset, a
// UTF-16 offset into a text node or a child index of an element.
type dpt struct{ n, off int }

// ec is one editing operation in progress.
type ec struct {
	ed      *onehtml.Editor
	host    int
	touched []int // nodes whose children or data changed, for tidy
	// emptied is the inline formats whose elements an edit left empty and
	// removed: the caret stays in them for the next typed text.
	emptied typingFmt
	// keepText leaves the text nodes an edit made as they are: browsers do not
	// join them after pasting or after changing a format.
	keepText bool
	plain    bool // plaintext-only host
	// spaceAfter makes an insertion repair the white space of the text after it,
	// as the insertText command of execCommand does; typing and pasting leave it.
	spaceAfter bool
	pre        bool // white space is preserved: no rebalancing
	err        error
}

func (c *ec) fail(err error) {
	if c.err == nil {
		c.err = err
	}
}

func (c *ec) nd(i int) onehtml.Node { return c.ed.Pending().NodeAt(i) }

func (c *ec) isText(i int) bool { return c.nd(i).Kind() == onehtml.TextNode }
func (c *ec) isElem(i int) bool { return c.nd(i).Kind() == onehtml.ElementNode }
func (c *ec) tag(i int) string  { return asciiLower(c.nd(i).Name()) }
func (c *ec) data(i int) string { return c.nd(i).Data() }

func (c *ec) parent(i int) int {
	p := c.nd(i).Parent()
	if !p.Valid() {
		return -1
	}
	return p.Index()
}

func (c *ec) kids(i int) []int {
	var out []int
	for k := range c.nd(i).Children() {
		out = append(out, k.Index())
	}
	return out
}

func (c *ec) indexOf(i int) int {
	p := c.parent(i)
	if p < 0 {
		return 0
	}
	for j, k := range c.kids(p) {
		if k == i {
			return j
		}
	}
	return 0
}

func (c *ec) touch(i int) {
	if i >= 0 && len(c.touched) < 1<<16 {
		c.touched = append(c.touched, i)
	}
}

func (c *ec) setData(i int, s string) {
	if c.err == nil {
		c.touch(c.parent(i))
		if err := c.ed.ReplaceText(c.nd(i), s); err != nil {
			c.fail(err)
		}
	}
}

func (c *ec) newText(s string) int {
	if c.err != nil {
		return 0
	}
	n, err := c.ed.CreateText(s)
	if err != nil {
		c.fail(err)
		return 0
	}
	return n.Index()
}

func (c *ec) newElem(tag string) int {
	if c.err != nil {
		return 0
	}
	n, err := c.ed.CreateElement(tag, onehtml.HTML)
	if err != nil {
		c.fail(err)
		return 0
	}
	return n.Index()
}

// cloneShallow copies an element without its children and without its id, as
// a split of a block does.
func (c *ec) cloneShallow(i int) int {
	if c.err != nil {
		return 0
	}
	n, err := c.ed.Clone(c.nd(i), false)
	if err != nil {
		c.fail(err)
		return 0
	}
	if _, ok := n.Attribute("id"); ok {
		if err := c.ed.RemoveAttribute(n, "id"); err != nil {
			c.fail(err)
		}
	}
	return n.Index()
}

// insertAt places a node as child number idx of parent.
func (c *ec) insertAt(par, idx, child int) {
	if c.err != nil {
		return
	}
	c.touch(par)
	ks := c.kids(par)
	var ref onehtml.Node
	if idx >= 0 && idx < len(ks) {
		ref = c.nd(ks[idx])
	}
	if err := c.ed.InsertBefore(c.nd(par), c.nd(child), ref); err != nil {
		c.fail(err)
	}
}

func (c *ec) remove(i int) {
	if c.err == nil {
		c.touch(c.parent(i))
		if err := c.ed.Remove(c.nd(i)); err != nil {
			c.fail(err)
		}
	}
}

func (c *ec) moveAll(from, fromIdx, to int) {
	c.touch(from)
	c.touch(to)
	for _, k := range c.kids(from)[fromIdx:] {
		if c.err == nil {
			if err := c.ed.AppendChild(c.nd(to), c.nd(k)); err != nil {
				c.fail(err)
			}
		}
	}
}

func isBlockTag(tag string) bool {
	switch tag {
	case "address", "article", "aside", "blockquote", "center", "dd", "details", "dialog", "div", "dl", "dt",
		"fieldset", "figcaption", "figure", "footer", "form", "h1", "h2", "h3", "h4", "h5", "h6", "header",
		"hgroup", "hr", "li", "main", "nav", "ol", "p", "pre", "section", "summary", "table", "tbody", "td",
		"tfoot", "th", "thead", "tr", "ul", "caption":
		return true
	}
	return false
}

func (c *ec) isBlock(i int) bool {
	return i == c.host || c.isElem(i) && isBlockTag(c.tag(i))
}

// atomic reports whether an element is a leaf the caret goes around: a void
// element, or a contenteditable false island.
func (c *ec) atomic(i int) bool {
	if !c.isElem(i) {
		return false
	}
	t := c.tag(i)
	if isVoidTag(t) || t == "svg" || t == "iframe" || t == "canvas" || t == "video" || t == "audio" || t == "object" {
		return true
	}
	if a, ok := c.nd(i).Attribute("contenteditable"); ok {
		if m, ok := ceMode(a.Value()); ok && m == editOff {
			return true
		}
	}
	return false
}

// blockOf returns the nearest block that holds a node (the node itself when
// it is a block).
func (c *ec) blockOf(i int) int {
	for d := 0; i >= 0 && d < 1<<12; d, i = d+1, c.parent(i) {
		if c.isBlock(i) {
			return i
		}
	}
	return c.host
}

// attached reports whether a node is still inside the host.
func (c *ec) attached(i int) bool {
	for d := 0; i >= 0 && d < 1<<12; d, i = d+1, c.parent(i) {
		if i == c.host {
			return true
		}
	}
	return false
}

// norm moves a point to the text next to it when there is one, preferring the
// text before it, so typing goes where the caret was seen.
func (c *ec) norm(pt dpt) dpt {
	if c.isText(pt.n) {
		return pt
	}
	for d := 0; d < 64; d++ {
		ks := c.kids(pt.n)
		if pt.off > 0 && pt.off <= len(ks) {
			prev := ks[pt.off-1]
			if c.isText(prev) {
				return dpt{prev, utf16Len(c.data(prev))}
			}
			if c.inlineBox(prev) {
				pt = dpt{prev, len(c.kids(prev))}
				continue
			}
		}
		if pt.off >= 0 && pt.off < len(ks) {
			nx := ks[pt.off]
			if c.isText(nx) {
				return dpt{nx, 0}
			}
			if c.inlineBox(nx) {
				pt = dpt{nx, 0}
				continue
			}
		}
		break
	}
	return pt
}

// inlineBox reports whether an element is an inline container with content.
func (c *ec) inlineBox(i int) bool {
	return c.isElem(i) && !c.isBlock(i) && !c.atomic(i) && len(c.kids(i)) > 0
}

// boundary turns a point into a place between two children, splitting a text
// node when the point is inside it.
func (c *ec) boundary(pt dpt) (par, idx int) {
	if !c.isText(pt.n) {
		return pt.n, pt.off
	}
	par, idx = c.parent(pt.n), c.indexOf(pt.n)
	d := c.data(pt.n)
	bo := byteOffset(d, pt.off)
	switch {
	case pt.off <= 0 || d == "":
		return par, idx
	case bo >= len(d):
		return par, idx + 1
	}
	tail := c.newText(d[bo:])
	c.setData(pt.n, d[:bo])
	c.insertAt(par, idx+1, tail)
	return par, idx + 1
}

// splitAt splits the element anc at a point inside it: what comes before the
// point stays, what comes after moves to a copy of anc placed next to it.
// Inner elements the point is in are split the same way. When always is set a
// copy is made even if nothing follows (or precedes) the point. It returns the
// boundary between the two halves in anc's parent.
func (c *ec) splitAt(pt dpt, anc int, always bool) (par, idx int) {
	par, idx = c.boundary(pt)
	for d := 0; d < 1<<12 && c.err == nil; d++ {
		gp, pi := c.parent(par), c.indexOf(par)
		if gp < 0 || par == c.host {
			return par, idx
		}
		n := len(c.kids(par))
		last := par == anc
		switch {
		case (idx <= 0 || idx >= n) && !(last && always):
			if idx <= 0 {
				par, idx = gp, pi
			} else {
				par, idx = gp, pi+1
			}
		case idx <= 0:
			// an empty half before: a copy goes before, the content stays after
			cl := c.cloneShallow(par)
			c.insertAt(gp, pi, cl)
			par, idx = gp, pi+1
		default:
			cl := c.cloneShallow(par)
			c.moveAll(par, idx, cl)
			c.insertAt(gp, pi+1, cl)
			par, idx = gp, pi+1
		}
		if last {
			return par, idx
		}
	}
	return par, idx
}

// renders reports whether a node shows anything: text with characters, or an
// element that is a leaf or holds something that shows.
func (c *ec) renders(i int) bool {
	if c.isText(i) {
		return c.data(i) != ""
	}
	if !c.isElem(i) {
		return false
	}
	if c.atomic(i) {
		return c.tag(i) != "br"
	}
	for _, k := range c.kids(i) {
		if c.renders(k) {
			return true
		}
	}
	return false
}

// fill gives a block with nothing to show a line break, so it keeps a line
// (a placeholder, as browsers leave in an empty paragraph).
func (c *ec) fill(b int) {
	if c.err != nil || !c.isElem(b) {
		return
	}
	for _, k := range c.kids(b) {
		if c.renders(k) || c.isElem(k) && c.tag(k) == "br" {
			return
		}
		if c.isElem(k) && isBlockTag(c.tag(k)) {
			return
		}
	}
	for _, k := range c.kids(b) {
		c.remove(k) // empty text and empty inline elements
	}
	c.insertAt(b, 0, c.newElem("br"))
}

// mergeText joins adjacent text nodes among the children of an element and
// maps the points given along with them.
func (c *ec) mergeText(par int, pts ...*dpt) {
	ks := c.kids(par)
	for i := 0; i+1 < len(ks) && c.err == nil; {
		a, b := ks[i], ks[i+1]
		if !c.isText(a) || !c.isText(b) {
			i++
			continue
		}
		la := utf16Len(c.data(a))
		for _, p := range pts {
			if p.n == b {
				p.n, p.off = a, p.off+la
			} else if p.n == par && p.off == i+1 {
				// between the two: the end of the first
				p.n, p.off = a, la
			} else if p.n == par && p.off > i+1 {
				p.off--
			}
		}
		c.setData(a, c.data(a)+c.data(b))
		c.remove(b)
		ks = append(ks[:i+1], ks[i+2:]...)
	}
}

// pruneEmpty removes an empty text node or empty inline element, and the
// empty inline elements above it, and returns the boundary where it stood.
func (c *ec) pruneEmpty(i int) (par, idx int, removed bool) {
	for d := 0; d < 1<<12 && i >= 0 && i != c.host && c.attached(i); d++ {
		empty := c.isText(i) && c.data(i) == "" || c.isElem(i) && !c.isBlock(i) && !c.atomic(i) && len(c.kids(i)) == 0
		if !empty {
			break
		}
		par, idx, removed = c.parent(i), c.indexOf(i), true
		if c.isElem(i) {
			switch c.tag(i) {
			case "b", "strong":
				c.emptied.bold = 1
			case "i", "em":
				c.emptied.italic = 1
			case "u":
				c.emptied.underline = 1
			}
		}
		c.remove(i)
		i = par
	}
	return
}

// lineEdge reports whether nothing that shows lies before (or after) a text
// node on its line.
func (c *ec) lineEdge(i int, end bool) bool {
	for d := 0; d < 1<<12 && i >= 0; d++ {
		par := c.parent(i)
		if par < 0 {
			return true
		}
		ks := c.kids(par)
		pos := c.indexOf(i)
		var sib int
		if end {
			if pos+1 >= len(ks) {
				if c.isBlock(par) {
					return true
				}
				i = par
				continue
			}
			sib = ks[pos+1]
		} else {
			if pos == 0 {
				if c.isBlock(par) {
					return true
				}
				i = par
				continue
			}
			sib = ks[pos-1]
		}
		if c.isElem(sib) && (c.tag(sib) == "br" || c.isBlock(sib)) {
			return true
		}
		return false
	}
	return true
}

// beforeBreak reports whether a <br> follows a node on its line: a space
// before it stays a plain one, as in browsers.
func (c *ec) beforeBreak(i int) bool {
	for d := 0; d < 1<<12 && i >= 0; d++ {
		par := c.parent(i)
		if par < 0 || c.isBlock(par) && c.indexOf(i)+1 >= len(c.kids(par)) {
			return false
		}
		ks := c.kids(par)
		if pos := c.indexOf(i); pos+1 < len(ks) {
			sib := ks[pos+1]
			return c.isElem(sib) && c.tag(sib) == "br"
		}
		i = par
	}
	return false
}

// fixSpaces rewrites the white space of a text node so that every space the
// user typed shows: at the edges of a line and next to another space it is
// a no-break space (observed in browsers).
func (c *ec) fixSpaces(i int) {
	if c.pre || c.err != nil || !c.isText(i) {
		return
	}
	d := c.data(i)
	rs := []rune(d)
	atStart, atEnd := c.lineEdge(i, false), c.lineEdge(i, true) && !c.beforeBreak(i)
	changed := false
	for s := 0; s < len(rs); {
		if rs[s] != ' ' && rs[s] != '\u00a0' {
			s++
			continue
		}
		e := s
		for e < len(rs) && (rs[e] == ' ' || rs[e] == '\u00a0') {
			e++
		}
		start, end := s == 0 && atStart, e == len(rs) && atEnd
		for k := s; k < e; k++ {
			want := ' '
			switch {
			case end:
				want = '\u00a0'
			case start:
				if (k-s)%2 == 0 {
					want = '\u00a0'
				}
			case e-s > 1 && (k-s)%2 == 0:
				want = '\u00a0'
			}
			if rs[k] != want {
				rs[k], changed = want, true
			}
		}
		s = e
	}
	if changed {
		c.setData(i, string(rs))
	}
}

// fixSpacesAfter repairs the white space of the text that follows node i on
// its line: it may have been made a line start by a deletion that the
// insertion since filled, and then its leading space is a plain one.
func (c *ec) fixSpacesAfter(i int) {
	for d := 0; d < 1<<12 && i >= 0; d++ {
		par := c.parent(i)
		if par < 0 {
			return
		}
		ks := c.kids(par)
		pos := c.indexOf(i)
		if pos+1 >= len(ks) {
			if c.isBlock(par) {
				return
			}
			i = par
			continue
		}
		n := ks[pos+1]
		for e := 0; e < 1<<12 && c.isElem(n) && !c.isBlock(n) && c.tag(n) != "br"; e++ {
			k := c.kids(n)
			if len(k) == 0 {
				return
			}
			n = k[0]
		}
		if c.isText(n) {
			c.fixSpaces(n)
		}
		return
	}
}

// typingFmt is the inline formatting for text typed at a collapsed caret: 1
// asks for it, -1 for none.
type typingFmt struct{ bold, italic, underline int8 }

func (t typingFmt) zero() bool { return t == typingFmt{} }

// Format is an inline format a host can toggle.
type Format uint8

// The inline formats [Page.ToggleFormat] knows. FormatBold, FormatItalic and FormatUnderline are
// what the Ctrl+B, Ctrl+I and Ctrl+U shortcuts toggle; they also set how the
// next text typed at a collapsed caret looks. FormatStrikeThrough, FormatSuperscript and
// FormatSubscript only format a selection. FormatSuperscript and FormatSubscript exclude each
// other: putting one on takes the other off.
const (
	FormatBold Format = iota
	FormatItalic
	FormatUnderline
	FormatStrikeThrough
	FormatSuperscript
	FormatSubscript
)

func (f Format) tags() (string, string) {
	switch f {
	case FormatItalic:
		return "i", "em"
	case FormatUnderline:
		return "u", "u"
	case FormatStrikeThrough:
		return "strike", "s"
	case FormatSuperscript:
		return "sup", "sup"
	case FormatSubscript:
		return "sub", "sub"
	}
	return "b", "strong"
}

// insideFormat finds the ancestor of a node, below the block, that makes the
// format; -1 for none.
func (c *ec) insideFormat(i int, f Format) int {
	t1, t2 := f.tags()
	for d := 0; i >= 0 && !c.isBlock(i) && d < 1<<12; d, i = d+1, c.parent(i) {
		if c.isElem(i) {
			if t := c.tag(i); t == t1 || t == t2 {
				return i
			}
		}
	}
	return -1
}

// insertText puts text at a point and returns the caret after it. With a
// typing format the text is wrapped in (or taken out of) the format's element.
func (c *ec) insertText(pt dpt, s string, tf typingFmt) dpt {
	if s == "" {
		return pt
	}
	pt = c.norm(pt)
	if tf.zero() {
		if c.isText(pt.n) && c.keepText && pt.off >= utf16Len(c.data(pt.n)) && !c.isBlock(c.parent(pt.n)) {
			// pasted text at the end of a run inside an inline element is a
			// text node of its own (observed in browsers)
			par := c.parent(pt.n)
			t := c.newText(s)
			c.insertAt(par, c.indexOf(pt.n)+1, t)
			c.fixSpaces(t)
			if c.spaceAfter {
				c.fixSpacesAfter(t)
			}
			return dpt{t, utf16Len(s)}
		}
		if c.isText(pt.n) {
			d := c.data(pt.n)
			bo := byteOffset(d, pt.off)
			c.setData(pt.n, d[:bo]+s+d[bo:])
			c.fixSpaces(pt.n)
			if c.spaceAfter {
				c.fixSpacesAfter(pt.n)
			}
			return dpt{pt.n, pt.off + utf16Len(s)}
		}
		e, k := pt.n, pt.off
		if ks := c.kids(e); len(ks) == 1 && c.isElem(ks[0]) && c.tag(ks[0]) == "br" {
			c.remove(ks[0]) // the placeholder line gives way to the text
			k = 0
		}
		t := c.newText(s)
		c.insertAt(e, k, t)
		c.fixSpaces(t)
		if c.spaceAfter {
			c.fixSpacesAfter(t)
		}
		return dpt{t, utf16Len(s)}
	}
	par, idx := c.boundary(pt)
	fm := [3]int8{tf.bold, tf.italic, tf.underline}
	for f := Format(0); f < 3; f++ {
		if fm[f] < 0 {
			if a := c.insideFormat(par, f); a >= 0 {
				par, idx = c.splitAt(dpt{par, idx}, a, false)
			}
		}
	}
	t := c.newText(s)
	node := t
	for f := Format(0); f < 3; f++ {
		if fm[f] > 0 && c.insideFormat(par, f) < 0 {
			tg, _ := f.tags()
			w := c.newElem(tg)
			c.insertAt(w, 0, node)
			node = w
		}
	}
	c.insertAt(par, idx, node)
	c.fixSpaces(t)
	if c.spaceAfter {
		c.fixSpacesAfter(t)
	}
	return dpt{t, utf16Len(s)}
}

// cmp orders two points of the document.
func (c *ec) cmp(a, b dpt) int {
	if a.n == b.n {
		switch {
		case a.off < b.off:
			return -1
		case a.off > b.off:
			return 1
		}
		return 0
	}
	chain := func(i int) []int {
		var out []int
		for ; i >= 0 && len(out) < 1<<12; i = c.parent(i) {
			out = append(out, i)
		}
		return out
	}
	aa, bb := chain(a.n), chain(b.n)
	i, j := len(aa)-1, len(bb)-1
	for i >= 0 && j >= 0 && aa[i] == bb[j] {
		i--
		j--
	}
	switch {
	case i < 0:
		if c.indexOf(bb[j]) < a.off {
			return 1
		}
		return -1
	case j < 0:
		if c.indexOf(aa[i]) < b.off {
			return -1
		}
		return 1
	}
	if c.indexOf(aa[i]) < c.indexOf(bb[j]) {
		return -1
	}
	return 1
}

// deleteRange removes the content between two points (a not after b) and
// returns the caret where it stood. Blocks the range spans are joined.
func (c *ec) deleteRange(a, b dpt) dpt {
	if c.cmp(a, b) > 0 {
		a, b = b, a
	}
	if a == b {
		return a
	}
	if a.n == b.n && c.isText(a.n) {
		d := c.data(a.n)
		c.setData(a.n, d[:byteOffset(d, a.off)]+d[byteOffset(d, b.off):])
		out := dpt{a.n, a.off}
		c.afterDelete(&out, a.n)
		return out
	}
	blkA, blkB := c.blockOf(a.n), c.blockOf(b.n)
	// the common ancestor and the children of it that hold the two ends
	chainA := []int{}
	for i := a.n; i >= 0 && len(chainA) < 1<<12; i = c.parent(i) {
		chainA = append(chainA, i)
	}
	inA := map[int]bool{}
	for _, i := range chainA {
		inA[i] = true
	}
	ca := -1
	for i := b.n; i >= 0; i = c.parent(i) {
		if inA[i] {
			ca = i
			break
		}
	}
	if ca < 0 {
		return a
	}
	childOn := func(from int) int {
		if from == ca {
			return -1
		}
		for i := from; i >= 0; i = c.parent(i) {
			if c.parent(i) == ca {
				return i
			}
		}
		return -1
	}
	sc, ec_ := childOn(a.n), childOn(b.n)
	ks := c.kids(ca)
	sIdx, eIdx := a.off, b.off
	if sc >= 0 {
		sIdx = c.indexOf(sc) + 1
	}
	if ec_ >= 0 {
		eIdx = c.indexOf(ec_)
	}
	var drop []int
	if sIdx < eIdx && eIdx <= len(ks) {
		drop = append(drop, ks[sIdx:eIdx]...)
	}
	// start side: trim the container, drop what follows on the way up
	trimTail := func(i, off int) {
		if c.isText(i) {
			d := c.data(i)
			c.setData(i, d[:byteOffset(d, off)])
		} else {
			drop = append(drop, c.kids(i)[min(off, len(c.kids(i))):]...)
		}
	}
	trimHead := func(i, off int) {
		if c.isText(i) {
			d := c.data(i)
			c.setData(i, d[byteOffset(d, off):])
		} else {
			drop = append(drop, c.kids(i)[:min(off, len(c.kids(i)))]...)
		}
	}
	if sc >= 0 {
		trimTail(a.n, a.off)
		for i := a.n; i != sc && i >= 0; i = c.parent(i) {
			pk := c.kids(c.parent(i))
			drop = append(drop, pk[c.indexOf(i)+1:]...)
		}
	}
	if ec_ >= 0 {
		trimHead(b.n, b.off)
		for i := b.n; i != ec_ && i >= 0; i = c.parent(i) {
			pk := c.kids(c.parent(i))
			drop = append(drop, pk[:c.indexOf(i)]...)
		}
	}
	for _, i := range drop {
		c.remove(i)
	}
	out := a
	if c.isElem(a.n) && c.attached(a.n) {
		out = c.norm(a)
	}
	// join the blocks: what is left of the last one moves into the first
	if blkA != blkB && c.attached(blkB) && c.attached(blkA) && !c.within(blkA, blkB) {
		moved := c.kids(blkB)
		if len(moved) == 1 && c.isElem(moved[0]) && c.tag(moved[0]) == "br" {
			c.remove(moved[0]) // a placeholder joins nothing
		} else {
			if ks := c.kids(blkA); len(ks) == 1 && c.isElem(ks[0]) && c.tag(ks[0]) == "br" {
				c.remove(ks[0])
				out = dpt{blkA, 0}
			}
			c.moveAll(blkB, 0, blkA)
		}
		// drop the emptied block and the empty blocks above it
		for i, d := blkB, 0; i >= 0 && i != c.host && d < 1<<12; d++ {
			if len(c.kids(i)) > 0 || c.within(blkA, i) {
				break
			}
			par := c.parent(i)
			c.remove(i)
			i = par
		}
	}
	c.afterDelete(&out, a.n)
	return out
}

// within reports whether node i is anc or lies below it.
func (c *ec) within(i, anc int) bool {
	for d := 0; i >= 0 && d < 1<<12; d, i = d+1, c.parent(i) {
		if i == anc {
			return true
		}
	}
	return false
}

// afterDelete tidies the place an edit left: empty text and inline elements
// go, a block with nothing to show gets its placeholder, and neighbouring
// text joins. The caret is mapped along.
func (c *ec) afterDelete(out *dpt, start int) {
	if c.err != nil {
		return
	}
	if c.attached(out.n) {
		if par, idx, rem := c.pruneEmpty(out.n); rem {
			*out = dpt{par, idx}
		}
	}
	if !c.attached(out.n) {
		out.n, out.off = c.host, 0
	}
	if par := out.n; c.isElem(par) {
		c.mergeText(par, out)
	} else {
		c.mergeText(c.parent(par), out)
	}
	blk := c.blockOf(out.n)
	c.fill(blk)
	if !c.attached(out.n) {
		*out = dpt{blk, 0}
	}
	if c.isText(out.n) {
		c.fixSpaces(out.n)
	} else {
		*out = c.norm(*out)
		// the text the caret came to may have a space at the start of its line
		// now, which has to show
		if c.isText(out.n) {
			c.fixSpaces(out.n)
		}
	}
}

// insertBreak puts a <br> at a point and returns the caret after it.
func (c *ec) insertBreak(pt dpt) dpt {
	pt = c.norm(pt)
	if c.plain {
		// a plaintext-only host keeps its line breaks in the text
		if !c.isText(pt.n) {
			return c.insertText(pt, "\n", typingFmt{})
		}
		d := c.data(pt.n)
		bo := byteOffset(d, pt.off)
		before, after := d[:bo], d[bo:]
		par, at := c.parent(pt.n), c.indexOf(pt.n)
		c.setData(pt.n, before)
		nl := c.newText("\n")
		c.insertAt(par, at+1, nl)
		if after == "" {
			return dpt{nl, 1}
		}
		rest := c.newText(after)
		c.insertAt(par, at+2, rest)
		return dpt{rest, 0}
	}
	par, idx := c.boundary(pt)
	br := c.newElem("br")
	c.insertAt(par, idx, br)
	// a break at the end of a block needs one more to show the new line
	after := c.kids(par)
	tail := false
	if idx+1 >= len(after) {
		tail = true
		if !c.isBlock(par) {
			tail = c.lineEdge(br, true)
		}
	} else if nx := after[idx+1]; c.isElem(nx) && isBlockTag(c.tag(nx)) {
		tail = true
	}
	if tail {
		c.insertAt(par, idx+1, c.newElem("br"))
	}
	if c.isText(pt.n) && c.attached(pt.n) {
		c.fixSpaces(pt.n)
	}
	out := dpt{par, idx + 1}
	if !tail {
		out = c.norm(out)
		if c.isText(out.n) {
			c.fixSpaces(out.n)
		}
	}
	return out
}

// splitBlock starts a new paragraph at a point (Enter) and returns the caret
// at its start. Text outside any block of the host is wrapped in a div, as
// browsers do.
func (c *ec) splitBlock(pt dpt) dpt {
	if c.plain {
		return c.insertBreak(pt)
	}
	pt = c.norm(pt)
	blk := c.blockOf(pt.n)
	if out, ok := c.exitList(blk); ok {
		return out
	}
	if blk == c.host {
		// the inline run directly in the host
		top := pt.n
		for top >= 0 && c.parent(top) != c.host && c.parent(top) >= 0 {
			top = c.parent(top)
		}
		idx := pt.off
		if pt.n != c.host {
			par, at := c.boundary(pt)
			idx = at
			if par != c.host {
				_, idx = c.splitAt(dpt{par, at}, top, false)
			}
		}
		// what the run holds before and after the point, bounded by blocks
		s := idx
		for s > 0 && !c.blockLike(c.kids(c.host)[s-1]) {
			s--
		}
		e := idx
		for e < len(c.kids(c.host)) && !c.blockLike(c.kids(c.host)[e]) {
			e++
		}
		if s == idx && e > idx {
			// Nothing before the point on this line: an empty line goes in
			// front and the text stays as it is.
			before := c.newElem("div")
			c.insertAt(c.host, idx, before)
			c.fill(before)
			return c.norm(dpt{c.host, idx + 1})
		}
		nb := c.newElem("div")
		all := c.kids(c.host)
		for _, k := range all[idx:e] {
			if c.err == nil {
				if err := c.ed.AppendChild(c.nd(nb), c.nd(k)); err != nil {
					c.fail(err)
				}
			}
		}
		c.insertAt(c.host, idx, nb)
		c.fill(nb)
		if idx > 0 {
			c.fixEdge(c.kids(c.host)[idx-1], true)
		}
		c.fixEdge(nb, false)
		if s == idx {
			// nothing before the point on this line: it stays as an empty line
			before := c.newElem("div")
			c.insertAt(c.host, idx, before)
			c.fill(before)
		}
		return c.norm(dpt{nb, 0})
	}
	par, idx := c.splitAt(pt, blk, true)
	ks := c.kids(par)
	if idx <= 0 || idx >= len(ks) {
		return pt
	}
	left, right := ks[idx-1], ks[idx]
	c.fill(left)
	c.fill(right)
	c.fixEdge(left, true)
	c.fixEdge(right, false)
	if t := c.tag(blk); len(t) == 2 && t[0] == 'h' && t[1] >= '1' && t[1] <= '6' {
		// the line after a heading is body text
		if kk := c.kids(right); len(kk) == 1 && c.isElem(kk[0]) && c.tag(kk[0]) == "br" {
			nb := c.newElem("div")
			c.insertAt(nb, 0, c.newElem("br"))
			c.insertAt(par, idx, nb)
			c.remove(right)
			right = nb
		}
	}
	return c.norm(dpt{right, 0})
}

// fixEdge rewrites the white space of the text at the end (or start) of a
// node, which a split just made a line edge.
func (c *ec) fixEdge(i int, end bool) {
	for d := 0; d < 1<<12 && i >= 0 && !c.isText(i); d++ {
		ks := c.kids(i)
		if len(ks) == 0 {
			return
		}
		if end {
			i = ks[len(ks)-1]
		} else {
			i = ks[0]
		}
	}
	if i >= 0 && c.isText(i) {
		c.fixSpaces(i)
	}
}

// exitList handles Enter in an empty list item: the item leaves the list and
// becomes an ordinary line, splitting the list around it.
func (c *ec) exitList(blk int) (dpt, bool) {
	if blk < 0 || !c.isElem(blk) || c.tag(blk) != "li" {
		return dpt{}, false
	}
	ul := c.parent(blk)
	if ul < 0 || !c.isElem(ul) || (c.tag(ul) != "ul" && c.tag(ul) != "ol") || ul == c.host {
		return dpt{}, false
	}
	for _, k := range c.kids(blk) {
		if !(c.isElem(k) && c.tag(k) == "br") && c.renders(k) {
			return dpt{}, false
		}
	}
	par, idx := c.splitAt(dpt{ul, c.indexOf(blk)}, ul, false)
	ks := c.kids(par)
	if idx < len(ks) && c.isElem(ks[idx]) && c.tag(ks[idx]) == c.tag(ul) {
		ul2 := ks[idx]
		if k2 := c.kids(ul2); len(k2) > 0 {
			c.remove(k2[0])
		}
		if len(c.kids(ul2)) == 0 {
			c.remove(ul2)
		}
	}
	nb := c.newElem("div")
	c.insertAt(par, idx, nb)
	c.fill(nb)
	return dpt{nb, 0}, true
}

// blockLike reports whether a child of the host ends an inline run.
func (c *ec) blockLike(i int) bool { return c.isElem(i) && isBlockTag(c.tag(i)) }

// textNodesBetween lists the text nodes of the editable content between two
// points, in order. The texts at the two ends are split first so that the
// range covers whole nodes.
func (c *ec) textNodesBetween(a, b dpt) []int {
	if c.cmp(a, b) > 0 {
		a, b = b, a
	}
	// The far end is split first. Nodes, not indexes, are remembered across
	// the second split: it can shift the indexes of the first.
	endPar, endIdx := c.boundary(b)
	eAfter := -1
	if ks := c.kids(endPar); endIdx < len(ks) {
		eAfter = ks[endIdx]
	}
	startPar, startIdx := c.boundary(a)
	sBefore := -1
	if ks := c.kids(startPar); startIdx > 0 && startIdx <= len(ks) {
		sBefore = ks[startIdx-1]
	}
	start := dpt{startPar, 0}
	if sBefore >= 0 {
		start.off = c.indexOf(sBefore) + 1
	}
	end := dpt{endPar, len(c.kids(endPar))}
	if eAfter >= 0 {
		end.off = c.indexOf(eAfter)
	}
	var all []int
	stack := []int{c.host}
	for len(stack) > 0 && len(all) < 1<<20 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if c.isText(i) {
			all = append(all, i)
			continue
		}
		if c.atomic(i) {
			continue
		}
		ks := c.kids(i)
		for k := len(ks) - 1; k >= 0; k-- {
			stack = append(stack, ks[k])
		}
	}
	var out []int
	for _, t := range all {
		if c.data(t) != "" && c.cmp(dpt{t, 0}, start) >= 0 && c.cmp(dpt{t, utf16Len(c.data(t))}, end) <= 0 {
			out = append(out, t)
		}
	}
	return out
}

// setFormat makes the text nodes show (on) or not show (off) a format, by
// wrapping them in its element or taking them out of the elements that make
// it. It returns the first and last of the nodes.
func (c *ec) setFormat(nodes []int, f Format, on bool) {
	tg, _ := f.tags()
	for _, t := range nodes {
		if c.err != nil {
			return
		}
		a := c.insideFormat(t, f)
		switch {
		case on && a < 0:
			w := c.newElem(tg)
			par, idx := c.parent(t), c.indexOf(t)
			c.insertAt(par, idx, w)
			if err := c.ed.AppendChild(c.nd(w), c.nd(t)); err != nil {
				c.fail(err)
			}
			// join a neighbour of the same kind
			if idx > 0 {
				if prev := c.kids(par)[idx-1]; c.isElem(prev) && c.tag(prev) == tg && c.nd(prev).AttrCount() == 0 {
					c.moveAll(w, 0, prev)
					c.remove(w)
				}
			}
		case !on && a >= 0:
			// isolate the node inside the element, then take the element away
			for _, side := range [2]bool{false, true} {
				off := 0
				if side {
					off = 1
				}
				if a2 := c.insideFormat(t, f); a2 >= 0 {
					par, idx := c.parent(t), c.indexOf(t)
					c.splitAt(dpt{par, idx + off}, a2, false)
				}
			}
			if a2 := c.insideFormat(t, f); a2 >= 0 {
				if err := c.ed.Unwrap(c.nd(a2)); err != nil {
					c.fail(err)
				}
			}
		}
	}
}

// allFormatted reports whether every text node shows the format.
func (c *ec) allFormatted(nodes []int, f Format) bool {
	for _, t := range nodes {
		if c.insideFormat(t, f) < 0 {
			return false
		}
	}
	return len(nodes) > 0
}

// textLines splits pasted text into lines at any newline convention.
func textLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Split(s, "\n")
}

// mergeableInline reports whether an element is plain inline formatting that
// two neighbours of the same kind can share.
func (c *ec) mergeableInline(i int) bool {
	if !c.isElem(i) || c.nd(i).AttrCount() != 0 {
		return false
	}
	switch c.tag(i) {
	case "b", "i", "u", "em", "strong", "s", "strike", "span", "font", "code", "small", "sub", "sup":
		return true
	}
	return false
}

// shiftPoints adjusts points in parent e after the child at idx went away.
func shiftPoints(pts []*dpt, e, idx int) {
	for _, p := range pts {
		if p.n == e && p.off > idx {
			p.off--
		}
	}
}

// tidy puts the blocks an edit touched in a normal form: no empty text or
// empty inline elements, no two text nodes side by side, and neighbouring
// inline elements of one kind joined. Points are carried along.
func (c *ec) tidy(pts ...*dpt) {
	seen := map[int]bool{}
	for _, t := range c.touched {
		if c.err != nil {
			return
		}
		if t < 0 || !c.attached(t) {
			continue
		}
		b := c.blockOf(t)
		if seen[b] {
			continue
		}
		seen[b] = true
		c.tidyBlock(b, pts)
	}
	c.touched = c.touched[:0]
}

func (c *ec) tidyBlock(b int, pts []*dpt) {
	stack := []int{b}
	for len(stack) > 0 && c.err == nil {
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for again, rounds := true, 0; again && rounds < 1<<12 && c.err == nil; rounds++ {
			again = false
			ks := c.kids(e)
			for j := 0; j < len(ks); j++ {
				k := ks[j]
				switch {
				case c.isText(k) && c.data(k) == "":
					for _, p := range pts {
						if p.n == k {
							*p = dpt{e, j}
						}
					}
					c.remove(k)
					shiftPoints(pts, e, j)
					again = true
				case c.isElem(k) && !c.isBlock(k) && !c.atomic(k) && len(c.kids(k)) == 0:
					for _, p := range pts {
						if p.n == k {
							*p = dpt{e, j}
						}
					}
					c.remove(k)
					shiftPoints(pts, e, j)
					again = true
				case !c.keepText && j+1 < len(ks) && c.isText(k) && c.isText(ks[j+1]) && !(c.plain && (c.data(k) == "\n" || c.data(ks[j+1]) == "\n")):
					nx := ks[j+1]
					la := utf16Len(c.data(k))
					for _, p := range pts {
						if p.n == nx {
							p.n, p.off = k, p.off+la
						}
					}
					c.setData(k, c.data(k)+c.data(nx))
					c.remove(nx)
					shiftPoints(pts, e, j+1)
					again = true
				case j+1 < len(ks) && c.mergeableInline(k) && c.mergeableInline(ks[j+1]) && c.tag(k) == c.tag(ks[j+1]):
					nx := ks[j+1]
					base := len(c.kids(k))
					for _, p := range pts {
						if p.n == nx {
							p.n, p.off = k, p.off+base
						}
					}
					c.moveAll(nx, 0, k)
					c.remove(nx)
					shiftPoints(pts, e, j+1)
					again = true
				}
				if again {
					break
				}
			}
		}
		for _, k := range c.kids(e) {
			if c.isElem(k) && !c.atomic(k) {
				stack = append(stack, k)
			}
		}
	}
}
