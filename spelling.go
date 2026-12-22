package onerender

import (
	"math"
	"slices"
	"unicode"
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

// Spell checking of editable text. The page has no dictionary: the host
// brings one through a [SpellingHost] and answers on the page's thread, now
// or later, with [Page.CompleteSpellCheck]. Without a host nothing is
// requested, kept or drawn.
//
// What is checked follows the HTML Standard section 6.8.3 (the spellcheck
// attribute): the nearest element, self included, with a valid spellcheck
// attribute decides. A text control or editing host is read when it gets
// focus, and after each change to its text again, for only the paragraphs
// whose text changed.

// TextRange is a half-open range [Start, End) of byte offsets into a string.
type TextRange struct{ Start, End int }

// SpellCheckRequest asks the host to check the spelling of one paragraph: the
// text of one block of an editing host (a line break, an image or a control,
// or an element with spellcheck=false also ends one), one line of a textarea,
// or the value of a single-line field.
type SpellCheckRequest struct {
	// ID names the request; hand the request back unchanged to
	// [Page.CompleteSpellCheck].
	ID uint64
	// Node is the text control or editing host the paragraph belongs to.
	Node NodeID
	// Text is the paragraph.
	Text string
	// Language is the language tag of the text from the lang attribute, "en"
	// when the document names none.
	Language string
	// Words are the byte ranges of the words of Text by the word boundaries
	// of Unicode Standard Annex 29: the segments that hold a letter and no
	// digit. Han, kana and bopomofo characters do not count as letters,
	// because those scripts are cut at every character and no segment of
	// them is a word. A host that segments for itself can ignore them.
	Words []TextRange
}

// SpellingHost checks the spelling of editable text for a page. Both methods
// run on the page's thread.
type SpellingHost interface {
	// RequestCheck takes the request and answers it, now or later, by calling
	// [Page.CompleteSpellCheck], and returns true. It returns false to
	// decline: the paragraph is not asked about again until its text changes
	// or [Page.InvalidateSpelling] is called.
	RequestCheck(req SpellCheckRequest) bool
	// RequestSuggestions asks for replacements of a misspelled word and
	// returns true when it will call done with them, now or later. It
	// returns false when it has none to offer.
	RequestSuggestions(m Misspelling, done func(suggestions []string)) bool
}

// Misspelling is a range a host reported as misspelled.
type Misspelling struct {
	// Node is the text control or editing host that holds the word.
	Node NodeID
	// Paragraph is the index of its paragraph among those of Node; Start and
	// End are byte offsets into that paragraph, and Text is the word.
	Paragraph  int
	Start, End int
	Text       string
	// Language is the language of the paragraph.
	Language string
}

// Limits that keep hostile documents cheap: how many fields and hosts are
// kept, how many paragraphs and bytes of text one of them is read for.
const (
	maxSpellContainers = 64
	maxSpellParagraphs = 1 << 16
	maxSpellBytes      = 1 << 22
)

// spellSeg is the part of a node's text one paragraph is made of: n bytes of
// the node's text from start, at byte offset at of the paragraph.
type spellSeg struct {
	node         NodeID
	text         string
	start, n, at int
}

// spellSrc is a paragraph as the document holds it now.
type spellSrc struct {
	text, lang string
	segs       []spellSeg
}

// spellPara is a paragraph the page keeps marks for.
type spellPara struct {
	spellSrc
	marks    []TextRange
	req      uint64 // the request awaiting an answer, 0 for none
	need     bool   // the paragraph has to be asked about
	declined bool   // the host declined; wait for a change
	held     TextRange
	hasHeld  bool // a word the caret was in when the answer came, left unmarked
}

type spellCont struct {
	id    NodeID
	host  bool
	paras []spellPara
}

type spellState struct {
	host    SpellingHost
	conts   []*spellCont // in the order they were first read
	next    uint64
	treeGen uint64 // the tree's generation the paragraphs were read at
	focus   NodeID
	all     bool // everything has to be read again
	busy    bool
	held    int // paragraphs with a held word
	hint    int // where the search for an answered paragraph starts
	probes  int // paragraphs looked at while matching answers, for tests of the work bound
}

// SetSpellingHost sets the host that checks spelling, or removes it with nil.
// Removing it clears every mark. A field or host that has the focus is read
// at once.
func (p *Page) SetSpellingHost(h SpellingHost) {
	if h == nil {
		if p.spell != nil {
			p.spell = nil
			p.markSpellChanged()
		}
		return
	}
	if p.spell == nil {
		p.spell = &spellState{}
	}
	p.spell.host = h
	p.spell.all = true
	p.spellSync()
}

// markSpellChanged tells the paint cache that the marks changed.
func (p *Page) markSpellChanged() {
	p.spellGen++
}

// InvalidateSpelling has the page check everything again, for when the
// host's dictionary changed (a word was added or ignored). Paragraphs a host
// declined are asked about again.
func (p *Page) InvalidateSpelling() {
	if p.spell == nil {
		return
	}
	p.spell.all = true
	p.spellSync()
}

// spellcheckAttr reports the value of a valid spellcheck attribute: ok is
// false when the attribute is missing or invalid (HTML Standard section 6.8.3).
func (p *Page) spellcheckAttr(id NodeID) (on, ok bool) {
	v, has := p.tree.Attr(id, "spellcheck")
	if !has {
		return false, false
	}
	switch {
	case v == "" || asciiEqualFold(v, "true"):
		return true, true
	case asciiEqualFold(v, "false"):
		return false, true
	}
	return false, false
}

func asciiEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if 'A' <= x && x <= 'Z' {
			x += 'a' - 'A'
		}
		if 'A' <= y && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

// spellcheckOf resolves the spellcheck attribute of an element: its own or
// the nearest ancestor's valid one.
func (p *Page) spellcheckOf(id NodeID) (on, ok bool) {
	t := p.tree
	for n, d := id, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		if t.nodes[n].kind != NodeElement {
			continue
		}
		if on, ok := p.spellcheckAttr(n); ok {
			return on, true
		}
	}
	return false, false
}

// spellControlEligible reports whether a text control is checked: a textarea
// or an input of type text or search is, unless disabled or read-only; an
// explicit spellcheck=true also takes a read-only field and an input of any
// type but password.
func (p *Page) spellControlEligible(id NodeID) bool {
	c := p.control(id)
	if c == nil || !c.isTextEditable() {
		return false
	}
	on, ok := p.spellcheckOf(id)
	if ok {
		return on && c.typ != "password"
	}
	if c.typ == "password" || p.Disabled(id) || p.tree.attrBool(id, "readonly") {
		return false
	}
	return c.kind == ckTextarea || c.typ == "text" || c.typ == "search" || c.typ == ""
}

func (p *Page) spellHostEligible(id NodeID) bool {
	t := p.tree
	if !t.valid(id) || t.nodes[id].removed || p.ownEditMode(id) == editNone || p.EditingHost(id) != id {
		return false
	}
	on, ok := p.spellcheckOf(id)
	return !ok || on
}

// spellEligible reports whether a container is still checked.
func (p *Page) spellEligible(c *spellCont) bool {
	if !p.tree.valid(c.id) || p.tree.nodes[c.id].removed {
		return false
	}
	if c.host {
		return p.spellHostEligible(c.id)
	}
	return p.spellControlEligible(c.id)
}

// spellSources reads the paragraphs of a container from the document.
func (p *Page) spellSources(c *spellCont) []spellSrc {
	if c.host {
		return p.spellHostSources(c.id)
	}
	cl := p.control(c.id)
	if cl == nil {
		return nil
	}
	lang := p.langOf(c.id)
	val := cl.value
	if len(val) > maxSpellBytes {
		val = val[:maxSpellBytes]
	}
	kid := cl.kidText
	shown := kid != NoNode && p.tree.valid(kid) && cl.comp == nil && p.tree.Text(kid) == cl.value
	var out []spellSrc
	start := 0
	for start <= len(val) && len(out) < maxSpellParagraphs {
		end := start
		for end < len(val) && val[end] != '\n' {
			end++
		}
		src := spellSrc{text: val[start:end], lang: lang}
		if shown {
			src.segs = []spellSeg{{node: kid, text: cl.value, start: start, n: end - start}}
		}
		out = append(out, src)
		if cl.kind != ckTextarea {
			break
		}
		start = end + 1
	}
	return out
}

// spellHostSources walks an editing host in document order, cutting
// paragraphs at block boundaries, line breaks, replaced content, controls and
// elements that turn spell checking off. The walk keeps its own stack, so
// depth costs nothing.
func (p *Page) spellHostSources(host NodeID) []spellSrc {
	t := p.tree
	var out []spellSrc
	var cur spellSrc
	total := 0
	flush := func() {
		if len(cur.segs) > 0 && hasLetter(cur.text) && len(out) < maxSpellParagraphs {
			cur.lang = p.langOf(cur.segs[0].node)
			out = append(out, cur)
		}
		cur = spellSrc{}
	}
	type frame struct {
		id   NodeID
		exit bool
	}
	stack := []frame{{host, false}}
	for steps := 0; len(stack) > 0 && steps < 1<<22; steps++ {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.exit {
			flush()
			continue
		}
		id := f.id
		if !t.valid(id) {
			continue
		}
		n := &t.nodes[id]
		switch n.kind {
		case NodeText:
			if n.synth || total > maxSpellBytes {
				continue
			}
			txt := n.text
			cur.segs = append(cur.segs, spellSeg{node: id, text: txt, start: 0, n: len(txt), at: len(cur.text)})
			cur.text += txt
			total += len(txt)
		case NodeElement:
			if n.pseudo != PseudoNone || n.removed {
				continue
			}
			st := n.style
			if st != nil && st.Display == DisplayNone {
				continue
			}
			if id != host {
				if off, ok := p.spellcheckAttr(id); ok && !off {
					flush()
					continue
				}
				if n.tag == "br" || p.control(id) != nil || p.isIsland(id) || isReplacedTag(n.tag) {
					flush()
					continue
				}
			}
			block := st == nil || (!st.Display.IsInlineLevel() && st.Display != DisplayContents)
			if block {
				flush()
				stack = append(stack, frame{id, true})
			}
			for ch := t.LastChild(id); ch != NoNode; ch = t.PrevSibling(ch) {
				stack = append(stack, frame{ch, false})
			}
		}
	}
	flush()
	return out
}

func isReplacedTag(tag string) bool {
	switch tag {
	case "img", "svg", "video", "audio", "canvas", "iframe", "object", "embed", "picture":
		return true
	}
	return false
}

// spellLetter reports whether r is a letter of a script whose words a
// dictionary checks. UAX #29 cuts Han, kana and bopomofo at every character,
// so no segment of them is a word and the host is never offered one.
func spellLetter(r rune) bool {
	return unicode.IsLetter(r) && !unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Bopomofo)
}

func hasLetter(s string) bool {
	for _, r := range s {
		if spellLetter(r) {
			return true
		}
	}
	return false
}

// spellWords returns the words of text: the segments between word boundaries
// that hold a letter and no digit.
func spellWords(text string) []TextRange {
	var out []TextRange
	at := 0
	for w := range onefont.Words(text) {
		letter, digit := false, false
		for _, r := range w {
			if spellLetter(r) {
				letter = true
			} else if unicode.IsDigit(r) {
				digit = true
			}
		}
		if letter && !digit {
			out = append(out, TextRange{at, at + len(w)})
		}
		at += len(w)
	}
	return out
}

// changedSpan returns how many bytes two strings share at their start and at
// their end, cut to whole characters.
func changedSpan(a, b string) (pre, suf int) {
	n := min(len(a), len(b))
	for pre < n && a[pre] == b[pre] {
		pre++
	}
	for pre > 0 && (pre < len(a) && !utf8.RuneStart(a[pre]) || pre < len(b) && !utf8.RuneStart(b[pre])) {
		pre--
	}
	for suf < n-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	for suf > 0 && (!utf8.RuneStart(a[len(a)-suf]) || !utf8.RuneStart(b[len(b)-suf])) {
		suf--
	}
	return pre, suf
}

// carryMarks keeps the marks of an edited paragraph that lie outside the
// changed part of its text, moved to where they now are, while the new
// answer is awaited.
func carryMarks(old, cur string, marks []TextRange) []TextRange {
	pre, suf := changedSpan(old, cur)
	var out []TextRange
	delta := len(cur) - len(old)
	for _, m := range marks {
		switch {
		case m.End <= pre:
			out = append(out, m)
		case m.Start >= len(old)-suf:
			out = append(out, TextRange{m.Start + delta, m.End + delta})
		}
	}
	return out
}

// spellSync brings the page's spell checking up to date: it adds the
// focused field or host, reads the paragraphs of every container whose text
// may have changed, and asks the host about those that did.
func (p *Page) spellSync() {
	s := p.spell
	if s == nil || s.host == nil || s.busy {
		return
	}
	foc := NoNode
	fHost := false
	if p.forms != nil && p.forms.in != nil {
		foc = p.forms.in.focus
	}
	if foc != NoNode {
		if p.control(foc) != nil {
			fHost = false
		} else if h := p.focusedHost(); h != NoNode {
			foc, fHost = h, true
		} else {
			foc = NoNode
		}
	}
	if s.focus == foc && p.tree.gen == s.treeGen && !s.all && s.held == 0 {
		return
	}
	s.busy = true
	defer func() { s.busy = false }()
	if foc != NoNode && !s.has(foc) && len(s.conts) < maxSpellContainers {
		c := &spellCont{id: foc, host: fHost}
		if p.spellEligible(c) {
			s.conts = append(s.conts, c)
		}
	}
	s.focus = foc
	s.treeGen = p.tree.gen
	all := s.all
	s.all = false
	var asks []spellAsk
	for i := 0; i < len(s.conts); i++ {
		c := s.conts[i]
		if !p.spellEligible(c) {
			if len(c.paras) > 0 {
				p.markSpellChanged()
			}
			s.conts = slices.Delete(s.conts, i, i+1)
			i--
			continue
		}
		p.spellReconcile(c, p.spellSources(c), all)
		p.spellRelease(c, foc)
		for j := range c.paras {
			if c.paras[j].need {
				c.paras[j].need = false
				asks = append(asks, spellAsk{c, j})
			}
		}
	}
	s.held = 0
	for _, c := range s.conts {
		for _, pa := range c.paras {
			if pa.hasHeld {
				s.held++
			}
		}
	}
	for _, a := range asks {
		p.spellAsk(a.c, a.i)
	}
}

type spellAsk struct {
	c *spellCont
	i int
}

func (s *spellState) has(id NodeID) bool {
	for _, c := range s.conts {
		if c.id == id {
			return true
		}
	}
	return false
}

// spellReconcile replaces a container's paragraphs by those the document
// holds now. Paragraphs whose text did not change keep their marks and their
// pending request; changed ones are asked about again, keeping the marks the
// edit left alone.
func (p *Page) spellReconcile(c *spellCont, src []spellSrc, all bool) {
	old := c.paras
	cur := make([]spellPara, len(src))
	same := func(o *spellPara, s *spellSrc) bool { return o.text == s.text && o.lang == s.lang }
	k := 0
	for k < len(old) && k < len(src) && same(&old[k], &src[k]) {
		cur[k] = old[k]
		cur[k].spellSrc = src[k]
		k++
	}
	j := 0
	for j < len(old)-k && j < len(src)-k && same(&old[len(old)-1-j], &src[len(src)-1-j]) {
		cur[len(src)-1-j] = old[len(old)-1-j]
		cur[len(src)-1-j].spellSrc = src[len(src)-1-j]
		j++
	}
	om, nm := old[k:len(old)-j], cur[k:len(src)-j]
	changed := len(om) > 0 || len(nm) > 0
	for i := range nm {
		nm[i].spellSrc = src[k+i]
		nm[i].need = true
		if len(om) == len(nm) {
			nm[i].marks = carryMarks(om[i].text, nm[i].text, om[i].marks)
		}
	}
	if all {
		for i := range cur {
			cur[i].need, cur[i].declined, cur[i].req = true, false, 0
		}
		changed = true
	}
	for i := range cur {
		if cur[i].text == "" || !hasLetter(cur[i].text) {
			if len(cur[i].marks) > 0 {
				changed = true
			}
			cur[i].marks, cur[i].need = nil, false
		}
	}
	c.paras = cur
	if changed {
		p.markSpellChanged()
	}
}

// spellRelease asks again about a paragraph whose held word the caret has
// left: the word was left unmarked while it was being typed.
func (p *Page) spellRelease(c *spellCont, foc NodeID) {
	pi, off, ok := -1, 0, false
	if c.id == foc {
		pi, off, ok = p.spellCaret(c)
	}
	for i := range c.paras {
		pa := &c.paras[i]
		if !pa.hasHeld {
			continue
		}
		if ok && i == pi && off > pa.held.Start && off <= pa.held.End {
			continue
		}
		pa.hasHeld = false
		pa.need = true
	}
}

// spellCaret returns the paragraph and offset of a collapsed caret in a
// container.
func (p *Page) spellCaret(c *spellCont) (para, off int, ok bool) {
	if !c.host {
		cl := p.control(c.id)
		if cl == nil || cl.selA != cl.selF {
			return 0, 0, false
		}
		return p.spellValueOffset(c, byteOffset(cl.value, cl.selA))
	}
	a, f, has := p.Selection()
	if !has || a != f {
		return 0, 0, false
	}
	for i := range c.paras {
		for _, s := range c.paras[i].segs {
			if s.node == f.Node {
				return i, s.at + byteOffset(s.text, f.Offset), true
			}
		}
	}
	return 0, 0, false
}

// spellCaretIn returns the offset of a collapsed caret in paragraph i of a
// container, looking at that paragraph alone so that answering a long text
// does not walk all of it for each answer.
func (p *Page) spellCaretIn(c *spellCont, i int) (off int, ok bool) {
	if !c.host {
		pi, off, ok := p.spellCaret(c)
		return off, ok && pi == i
	}
	// The stored selection is read as it is: Selection() resolves it against
	// the whole document, which would make each answer cost the page. A
	// selection whose text is gone matches no segment of the paragraph.
	if p.sel == nil || p.sel.anchor != p.sel.focus {
		return 0, false
	}
	f := p.sel.focus
	for _, s := range c.paras[i].segs {
		if s.node == f.Node {
			return s.at + byteOffset(s.text, f.Offset), true
		}
	}
	return 0, false
}

// spellAsk sends one paragraph to the host.
func (p *Page) spellAsk(c *spellCont, i int) {
	s := p.spell
	if s == nil || s.host == nil || i >= len(c.paras) {
		return
	}
	pa := &c.paras[i]
	s.next++
	pa.req = s.next
	req := SpellCheckRequest{ID: pa.req, Node: c.id, Text: pa.text, Language: pa.lang, Words: spellWords(pa.text)}
	if len(req.Words) == 0 {
		pa.req = 0
		if len(pa.marks) > 0 {
			pa.marks = nil
			p.markSpellChanged()
		}
		return
	}
	if !s.host.RequestCheck(req) {
		// The paragraph may have been answered or replaced from inside the
		// call; only a paragraph still awaiting this request is declined.
		if i < len(c.paras) && c.paras[i].req == req.ID {
			c.paras[i].req = 0
			c.paras[i].declined = true
		}
	}
}

// CompleteSpellCheck gives the page the host's answer to a request: the byte
// ranges of the request's text that are misspelled. Ranges outside the text,
// empty or overlapping an earlier one are dropped; a range that cuts a
// character is dropped too. An answer for a paragraph whose text has changed
// since, or that was answered already, is ignored and false is returned; the
// page has asked again about the changed text. Call it on the page's thread,
// from inside RequestCheck or later.
func (p *Page) CompleteSpellCheck(req SpellCheckRequest, ranges []TextRange) bool {
	s := p.spell
	if s == nil || req.ID == 0 {
		return false
	}
	for _, c := range s.conts {
		if c.id != req.Node {
			continue
		}
		// Answers mostly come in the order the paragraphs were asked, so the
		// search starts after the paragraph answered last: a long text costs
		// one step per answer, not a walk over all its paragraphs.
		n := len(c.paras)
		for k := 0; k < n; k++ {
			i := (k + s.hint) % n
			pa := &c.paras[i]
			s.probes++
			if pa.req != req.ID || pa.text != req.Text {
				continue
			}
			s.hint = i + 1
			pa.req = 0
			pa.declined = false
			marks := cleanRanges(pa.text, ranges)
			pa.hasHeld = false
			if c.id == s.focus {
				if off, ok := p.spellCaretIn(c, i); ok {
					// The word being typed stays unmarked until the caret
					// leaves it.
					for k, m := range marks {
						if off > m.Start && off <= m.End {
							pa.held, pa.hasHeld = m, true
							marks = slices.Delete(marks, k, k+1)
							break
						}
					}
				}
			}
			if !slices.Equal(pa.marks, marks) {
				pa.marks = marks
				p.markSpellChanged()
			}
			if pa.hasHeld {
				s.held++
			}
			return true
		}
	}
	return false
}

// cleanRanges sorts a host's answer and drops what cannot be drawn.
func cleanRanges(text string, in []TextRange) []TextRange {
	out := make([]TextRange, 0, len(in))
	for _, r := range in {
		if r.Start < 0 || r.End > len(text) || r.Start >= r.End {
			continue
		}
		if r.Start < len(text) && !utf8.RuneStart(text[r.Start]) || r.End < len(text) && !utf8.RuneStart(text[r.End]) {
			continue
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b TextRange) int { return a.Start - b.Start })
	res := out[:0]
	end := 0
	for _, r := range out {
		if r.Start < end {
			continue
		}
		res = append(res, r)
		end = r.End
	}
	return res
}

// Misspellings returns the ranges the host reported misspelled in a text
// control or editing host, in document order.
func (p *Page) Misspellings(id NodeID) []Misspelling {
	s := p.spell
	if s == nil {
		return nil
	}
	var out []Misspelling
	for _, c := range s.conts {
		if c.id != id {
			continue
		}
		for i, pa := range c.paras {
			for _, m := range pa.marks {
				out = append(out, Misspelling{c.id, i, m.Start, m.End, pa.text[m.Start:m.End], pa.lang})
			}
		}
	}
	return out
}

// MisspellingAt finds the marked word under a point of the viewport in px,
// for a context menu (use the contextmenu event's client coordinates).
func (p *Page) MisspellingAt(x, y float64) (Misspelling, bool) {
	s := p.spell
	if s == nil {
		return Misspelling{}, false
	}
	p.spellSync()
	for _, c := range s.conts {
		var para, off int
		var ok bool
		if c.host {
			pos, hit := p.CaretFromPoint(x, y)
			if !hit || !pos.InText || p.EditingHost(pos.Text) != c.id {
				continue
			}
			para, off, ok = p.spellParaOf(c, TextPosition{pos.Text, pos.Offset})
		} else {
			o, hit := p.TextControlOffset(c.id, x, y)
			if !hit || !pointIn(p.Rects(c.id), x, y) {
				continue
			}
			para, off, ok = p.spellValueOffset(c, byteOffset(p.control(c.id).value, o))
		}
		if !ok {
			continue
		}
		for _, m := range c.paras[para].marks {
			if off >= m.Start && off <= m.End {
				pa := &c.paras[para]
				return Misspelling{c.id, para, m.Start, m.End, pa.text[m.Start:m.End], pa.lang}, true
			}
		}
	}
	return Misspelling{}, false
}

// spellParaOf maps a text position to a paragraph and a byte offset in it.
func (p *Page) spellParaOf(c *spellCont, pos TextPosition) (int, int, bool) {
	for i := range c.paras {
		for _, s := range c.paras[i].segs {
			if s.node == pos.Node {
				return i, s.at + byteOffset(s.text, pos.Offset), true
			}
		}
	}
	return 0, 0, false
}

// spellValueOffset maps a byte offset of a control's value to a paragraph.
func (p *Page) spellValueOffset(c *spellCont, b int) (int, int, bool) {
	cl := p.control(c.id)
	if cl == nil {
		return 0, 0, false
	}
	start := 0
	for i := range c.paras {
		end := start + len(c.paras[i].text)
		if b >= start && b <= end {
			return i, b - start, true
		}
		start = end + 1
	}
	return 0, 0, false
}

// SpellingSuggestions asks the host for replacements of a misspelled word.
// It returns false when the page has no host, the word is no longer marked
// or the host has none to offer; otherwise done is called, now or later.
func (p *Page) SpellingSuggestions(m Misspelling, done func(suggestions []string)) bool {
	s := p.spell
	if s == nil || s.host == nil || !p.spellCurrent(m) {
		return false
	}
	return s.host.RequestSuggestions(m, done)
}

// spellCurrent reports whether m still names marked text.
func (p *Page) spellCurrent(m Misspelling) bool {
	s := p.spell
	if s == nil {
		return false
	}
	for _, c := range s.conts {
		if c.id != m.Node || m.Paragraph < 0 || m.Paragraph >= len(c.paras) {
			continue
		}
		pa := &c.paras[m.Paragraph]
		if m.Start < 0 || m.End > len(pa.text) || m.Start >= m.End || pa.text[m.Start:m.End] != m.Text {
			return false
		}
		return slices.Contains(pa.marks, TextRange{m.Start, m.End})
	}
	return false
}

// ReplaceMisspelling puts text in place of a misspelled word through the
// editing path: beforeinput and input fire with the input type
// insertReplacementText, and the replacement is one undo step. It returns
// false when the word is no longer there, the field is read-only or an
// event listener cancelled the edit.
func (p *Page) ReplaceMisspelling(m Misspelling, text string) bool {
	if !p.spellCurrent(m) {
		return false
	}
	var c *spellCont
	for _, x := range p.spell.conts {
		if x.id == m.Node {
			c = x
		}
	}
	pa := &c.paras[m.Paragraph]
	if !c.host {
		cl := p.control(c.id)
		if cl == nil || !p.editable(cl, c.id) {
			return false
		}
		base := 0
		for _, q := range c.paras[:m.Paragraph] {
			base += len(q.text) + 1
		}
		a := utf16Len(cl.value[:base+m.Start])
		b := utf16Len(cl.value[:base+m.End])
		ok := p.replaceRange(c.id, cl, a, b, text, "insertReplacementText", "")
		p.spellSync()
		return ok
	}
	from, ok1 := spellPoint(pa, m.Start, true)
	to, ok2 := spellPoint(pa, m.End, false)
	if !ok1 || !ok2 || text == "" {
		return false
	}
	if !p.SetSelection(from, to) {
		return false
	}
	ok := p.hostInsert(c.id, text, "insertReplacementText", "")
	p.Layout()
	p.spellSync()
	return ok
}

// spellPoint maps a paragraph byte offset to a text position; a range start
// takes the segment that begins there, a range end the one that finishes
// there.
func spellPoint(pa *spellPara, off int, start bool) (TextPosition, bool) {
	for _, sg := range pa.segs {
		lo, hi := sg.at, sg.at+sg.n
		if start && off >= lo && off < hi || !start && off > lo && off <= hi {
			return TextPosition{sg.node, utf16Len(sg.text[:sg.start+off-sg.at])}, true
		}
	}
	return TextPosition{}, false
}

// ---- drawing -----------------------------------------------------------

// spellMarks returns the marked ranges of every text node, as UTF-16 offsets
// into the node's text, for the painter.
func (p *Page) spellMarks() map[NodeID][][2]int {
	s := p.spell
	if s == nil {
		return nil
	}
	var out map[NodeID][][2]int
	for _, c := range s.conts {
		for i := range c.paras {
			pa := &c.paras[i]
			for _, m := range pa.marks {
				for _, sg := range pa.segs {
					lo, hi := max(m.Start, sg.at), min(m.End, sg.at+sg.n)
					if lo >= hi {
						continue
					}
					if out == nil {
						out = map[NodeID][][2]int{}
					}
					u0 := utf16Len(sg.text[:sg.start+lo-sg.at])
					u1 := utf16Len(sg.text[:sg.start+hi-sg.at])
					out[sg.node] = append(out[sg.node], [2]int{u0, u1})
				}
			}
		}
	}
	return out
}

// pointIn reports whether a point lies in one of the rectangles.
func pointIn(rs []Rect, x, y float64) bool {
	for _, r := range rs {
		if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
			return true
		}
	}
	return false
}

// MisspellingRects returns where a misspelled word is shown, for a host that
// places a menu or a mark of its own at it: one rectangle for each line box
// the word has glyphs on, in text order, in viewport px at the current scroll
// offsets like [Page.SelectionRects]. Parts of a word in different elements
// of one line are one rectangle. Text scrolled out of a field is not clipped
// away. ok is false when m is no longer marked, and when its text is not
// shown: not laid out, or a field in the middle of a composition.
func (p *Page) MisspellingRects(m Misspelling) (rects []Rect, ok bool) {
	if p.spell == nil {
		return nil, false
	}
	p.Layout()
	p.spellSync()
	if !p.spellCurrent(m) {
		return nil, false
	}
	frags := p.fragIndex()
	memo := map[segKey][]int32{}
	for _, c := range p.spell.conts {
		if c.id != m.Node {
			continue
		}
		for _, sg := range c.paras[m.Paragraph].segs {
			lo, hi := max(m.Start, sg.at), min(m.End, sg.at+sg.n)
			if lo >= hi || int(sg.node) >= len(frags) {
				continue
			}
			u0 := utf16Len(sg.text[:sg.start+lo-sg.at])
			u1 := utf16Len(sg.text[:sg.start+hi-sg.at])
			for _, fr := range frags[sg.node] {
				for _, sp := range p.fragSpans(fr.f, u0, u1, memo) {
					rects = addLineRect(rects, spanRect(p.shifted(fr), fr.f, sp))
				}
			}
		}
		break
	}
	return rects, len(rects) > 0
}

// spanRect cuts the stretch sp of a text fragment's inline axis out of its
// rectangle r, which a scale transform may have resized.
func spanRect(r Rect, f *Fragment, sp [2]float64) Rect {
	if f.Box != nil && f.Box.Style.WritingMode.Vertical() {
		k := 1.0
		if f.H > 0 {
			k = r.H / f.H
		}
		return Rect{r.X, r.Y + float64(sp[0]*k), r.W, float64((sp[1] - sp[0]) * k)}
	}
	k := 1.0
	if f.W > 0 {
		k = r.W / f.W
	}
	return Rect{r.X + float64(sp[0]*k), r.Y, float64((sp[1] - sp[0]) * k), r.H}
}

// addLineRect adds r to the rectangles of a word, growing the last one when r
// is the same line carried on: it overlaps it vertically by more than half
// and is no further from it than a line is high.
func addLineRect(rs []Rect, r Rect) []Rect {
	if n := len(rs); n > 0 {
		l := &rs[n-1]
		h := math.Min(l.H, r.H)
		overlap := math.Min(l.Y+l.H, r.Y+r.H) - math.Max(l.Y, r.Y)
		gap := math.Max(l.X, r.X) - math.Min(l.X+l.W, r.X+r.W)
		if overlap > h/2 && gap <= h {
			x0, y0 := math.Min(l.X, r.X), math.Min(l.Y, r.Y)
			x1, y1 := math.Max(l.X+l.W, r.X+r.W), math.Max(l.Y+l.H, r.Y+r.H)
			*l = Rect{x0, y0, x1 - x0, y1 - y0}
			return rs
		}
	}
	return append(rs, r)
}
