package onerender

import (
	"math"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ---- editing commands on text controls -------------------------------------

func (p *Page) editable(c *ctl, id NodeID) bool {
	return c != nil && c.isTextEditable() && !p.Disabled(id) && !p.tree.attrBool(id, "readonly")
}

func (p *Page) maxLength(id NodeID) int {
	if v, ok := p.tree.Attr(id, "maxlength"); ok {
		if n, ok := hintNonNeg(v); ok {
			return n
		}
	}
	return -1
}

// replaceRange puts text in place of [a,b) of the value and fires the input
// events (UI Events: beforeinput, then input). kind groups edits for undo;
// the caret ends after the inserted text. It reports whether the value
// changed.
func (p *Page) replaceRange(id NodeID, c *ctl, a, b int, text, inputType, kind string) bool {
	text = c.filterInsert(text)
	if c.kind == ckText && c.typ == "number" && text != "" {
		// keep only the characters that leave a number-shaped text
		cur := c.value[:byteOffset(c.value, a)]
		tail := c.value[byteOffset(c.value, b):]
		kept := make([]rune, 0, len(text))
		for _, r := range text {
			if numberPrefixValid(cur + string(kept) + string(r) + tail) {
				kept = append(kept, r)
			}
		}
		text = string(kept)
	}
	typed := utf16Len(text)
	if ml := p.maxLength(id); ml >= 0 && text != "" {
		room := ml - (utf16Len(c.value) - (b - a))
		if room < 0 {
			room = 0
		}
		text = truncateUnits(text, room)
	}
	if text == "" && a == b {
		return false
	}
	dataNull := text == "" || inputType == "insertLineBreak"
	if !p.dispatchTrusted(id, "beforeinput", true, true, func(e *Event) { e.InputType, e.Data, e.DataNull = inputType, text, dataNull }) {
		return false
	}
	c.pushUndo(kind)
	ba, bb := byteOffset(c.value, a), byteOffset(c.value, b)
	c.value = c.value[:ba] + text + c.value[bb:]
	c.dirty = true
	pos := a + utf16Len(text)
	if typed > utf16Len(text) {
		// After an insertion cut short by maxlength the caret still lands
		// after everything that was typed, as far as the value reaches
		// (observed in browsers).
		pos = min(a+typed, utf16Len(c.value))
	}
	c.setSel(pos, pos)
	c.noteAfter()
	p.touchControl(id, c)
	p.dispatchTrusted(id, "input", true, false, func(e *Event) { e.InputType, e.Data, e.DataNull = inputType, text, dataNull })
	return true
}

// touchControl brings a control's drawn content and caret up to date after
// its value or selection changed.
func (p *Page) touchControl(id NodeID, c *ctl) {
	p.dismissBubble()
	p.in().caretT = p.in().now
	t := p.tree
	// When nothing but this control changed since the last layout, what the
	// control makes of its own content is the only change of shape the pass
	// need know of: the other controls and the generated content stand as
	// they were and are not looked at again.
	clean := p.laidOut && p.paged == nil && !t.touchedAll && t.shapeGen == p.lastShape && len(t.touched) < maxTouched
	p.refreshControl(id, c)
	if clean && !t.touchedAll {
		p.lastShape = t.shapeGen
		t.touched = append(t.touched, id)
	}
	if p.noteValueState(id, c) {
		p.restyleInteraction()
	}
	t.quiet = true
	t.mark(id, dirtyAttrs)
	t.quiet = false
	p.Layout()
	p.keepCaretVisible(id, c)
}

// InsertText inserts text into the focused text control as an input method
// or a paste would, with no key events.
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) InsertText(s string) Change {
	m := p.markFrame()
	p.insertText(s)
	return p.changeSince(m)
}

func (p *Page) insertText(s string) {
	if c := p.focusedFrame(); c != nil {
		p.routeToChild(c, func() { c.insertText(s) })
		return
	}
	if st := p.in(); st.textAfterKey != 0 {
		// The text of a key marked TextFollows: dropped when the page
		// cancelled the key.
		drop := st.textAfterKey < 0
		st.textAfterKey = 0
		if drop {
			return
		}
	}
	if h := p.focusedHost(); h != NoNode {
		p.hostInsert(h, s, "insertText", "")
		return
	}
	id := p.in().focus
	c := p.control(id)
	if !p.editable(c, id) {
		return
	}
	if c.comp != nil {
		p.compositionEnd(id, c, "", false)
	}
	a, b := c.selRange()
	if c.kind == ckText {
		// Text handed to a single-line field by an input method has its line
		// breaks turned into spaces (observed in browsers).
		s = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(s)
	}
	p.replaceRange(id, c, a, b, s, "insertText", "typing")
}

func (p *Page) deleteSel(id NodeID, c *ctl, inputType string) bool {
	a, b := c.selRange()
	if a == b {
		return false
	}
	return p.replaceRange(id, c, a, b, "", inputType, "")
}

// moveCaret sets the caret or extends the selection to f.
func (c *ctl) moveCaret(f int, extend bool) {
	c.lastEdit = ""
	if extend {
		c.setSel(c.selA, f)
	} else {
		c.setSel(f, f)
	}
}

// textKey handles a key in a text control; it reports whether it did.
func (p *Page) textKey(id NodeID, c *ctl, key string, mods Modifiers) bool {
	ctrl := mods&(ModControl|ModMeta) != 0
	alt := mods&ModAlt != 0
	shift := mods&ModShift != 0
	edit := p.editable(c, id)
	n := utf16Len(c.value)
	a, b := c.selRange()
	multi := c.kind == ckTextarea
	if st := p.tree.nodes[id].style; st != nil {
		key = logicalKey(st.WritingMode, key)
	}
	switch {
	case ctrl && !alt && (key == "a" || key == "A"):
		c.lastEdit = ""
		c.setSel(0, n)
		return true
	case ctrl && !alt && (key == "c" || key == "C" || key == "x" || key == "X"):
		p.copyCut(id, c, key == "x" || key == "X")
		return true
	case ctrl && !alt && (key == "v" || key == "V") && !shift:
		p.pasteInto(id, c)
		return true
	case ctrl && !alt && (key == "z" || key == "Z") && !shift, ctrl && !alt && (key == "y" || key == "Y"), ctrl && shift && (key == "z" || key == "Z"):
		if !edit {
			return true
		}
		redo := key == "y" || key == "Y" || shift
		p.undoRedo(id, c, redo)
		return true
	case key == "ArrowLeft" || key == "ArrowRight":
		left := key == "ArrowLeft"
		f := c.selF
		if ctrl || alt {
			if left {
				f = wordLeft(c.value, f)
			} else {
				f = wordRight(c.value, f)
			}
			c.moveCaret(f, shift)
			return true
		}
		if !shift && a != b {
			if left {
				f = a
			} else {
				f = b
			}
		} else if left {
			f, _ = graphemeNeighbours(c.value, f, n)
		} else {
			_, f = graphemeNeighbours(c.value, f, n)
		}
		c.moveCaret(f, shift)
		return true
	case key == "Home" || key == "End":
		home := key == "Home"
		f := c.selF
		switch {
		case ctrl || !multi:
			if home {
				f = 0
			} else {
				f = n
			}
		default:
			ls, le := p.visualLine(id, c, f)
			if home {
				f = ls
			} else {
				f = le
			}
		}
		c.moveCaret(f, shift)
		return true
	case key == "ArrowUp" || key == "ArrowDown":
		if !multi {
			f := 0
			if key == "ArrowDown" {
				f = n
			}
			if !shift && a != b {
				if key == "ArrowUp" {
					f = a
				} else {
					f = b
				}
			}
			c.moveCaret(f, shift)
			return true
		}
		c.moveCaret(p.verticalMove(id, c, key == "ArrowDown"), shift)
		return true
	case key == "PageUp" || key == "PageDown":
		if multi {
			c.moveCaret(p.pageMove(id, c, key == "PageDown"), shift)
		} else {
			c.moveCaret(map[bool]int{true: n, false: 0}[key == "PageDown"], shift)
		}
		return true
	case key == "Backspace" && edit:
		if a != b {
			p.deleteSel(id, c, "deleteContentBackward")
			return true
		}
		if a == 0 {
			// Input Events: the request fires even when it changes nothing
			p.dispatchTrusted(id, "beforeinput", true, true, func(e *Event) { e.InputType = "deleteContentBackward" })
			return true
		}
		from, _ := graphemeNeighbours(c.value, a, n)
		if r := lastRuneBefore(c.value, a); from < a-1 && isCombiningMark(r) {
			// Backspace takes a combining mark off its base letter one code
			// point at a time (observed in browsers).
			from = a - utf16Len(string(r))
		}
		if ctrl || alt {
			from = wordLeft(c.value, a)
		}
		p.replaceRange(id, c, from, a, "", "deleteContentBackward", "deleting")
		return true
	case key == "Delete" && edit:
		if a != b {
			p.deleteSel(id, c, "deleteContentForward")
			return true
		}
		if a == n {
			p.dispatchTrusted(id, "beforeinput", true, true, func(e *Event) { e.InputType = "deleteContentForward" })
			return true
		}
		_, to := graphemeNeighbours(c.value, a, n)
		if ctrl || alt {
			to = wordRight(c.value, a)
		}
		p.replaceRange(id, c, a, to, "", "deleteContentForward", "deleting")
		return true
	case key == "Enter":
		if multi && edit {
			p.replaceRange(id, c, a, b, "\n", "insertLineBreak", "typing")
		} else if !multi {
			if !p.dispatchTrusted(id, "beforeinput", true, true, func(e *Event) { e.InputType = "insertLineBreak" }) {
				return true
			}
			if edit && p.in().focusValue[id] != c.reported() {
				// the value is committed, as a change event reports
				p.dispatchTrusted(id, "change", true, false, nil)
				p.in().focusValue[id] = c.reported()
			}
			p.implicitSubmit(id)
		}
		return true
	}
	if !ctrl && !alt && len([]rune(key)) == 1 && edit {
		p.replaceRange(id, c, a, b, key, "insertText", "typing")
		return true
	}
	return false
}

// copyCut is the copy or cut command on a text control: the event fires even
// with nothing selected, and a cancelled one leaves the clipboard as it was.
// A password field never gives its text away.
func (p *Page) copyCut(id NodeID, c *ctl, cut bool) bool {
	typ := "copy"
	if cut {
		typ = "cut"
	}
	a, b := c.selRange()
	s := c.value[byteOffset(c.value, a):byteOffset(c.value, b)]
	written, def := p.clipboardOut(id, typ, s, c.typ != "password")
	if cut && written && p.editable(c, id) && def {
		p.deleteSel(id, c, "deleteByCut")
	}
	return written
}

// pasteInto is the paste command on an editable text control.
func (p *Page) pasteInto(id NodeID, c *ctl) bool {
	if !p.editable(c, id) {
		return false
	}
	text, def := p.clipboardIn(id)
	if !def {
		return false
	}
	a, b := c.selRange()
	return p.replaceRange(id, c, a, b, text, "insertFromPaste", "")
}

func (p *Page) undoRedo(id NodeID, c *ctl, redo bool) {
	from, to := &c.undo, &c.redo
	if redo {
		from, to = &c.redo, &c.undo
	}
	if len(*from) == 0 {
		return
	}
	e := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	if redo {
		// the entry being redone becomes undoable again, and undoing it
		// leaves the selection the redo restores
		*to = append(*to, editState{value: c.value, selA: c.selA, selF: c.selF, afterA: e.selA, afterF: e.selF, hasAfter: true})
	} else {
		// the redo entry returns to the selection the edit left
		a, f := c.selA, c.selF
		if e.hasAfter {
			a, f = e.afterA, e.afterF
		}
		*to = append(*to, editState{value: c.value, selA: a, selF: f})
	}
	typ := "historyUndo"
	if redo {
		typ = "historyRedo"
	}
	if !p.dispatchTrusted(id, "beforeinput", true, true, func(ev *Event) { ev.InputType = typ }) {
		return
	}
	c.value = e.value
	c.dirty = true
	c.lastEdit = ""
	c.setSel(e.selA, e.selF)
	p.touchControl(id, c)
	p.dispatchTrusted(id, "input", true, false, func(ev *Event) { ev.InputType = typ })
}

// implicitSubmit is Enter in a field (HTML Standard section 4.10.21.2): it
// clicks the form's default button, the first submit button in tree order,
// unless that is disabled. A form without one submits itself when it has no
// more than one field that blocks implicit submission.
func (p *Page) implicitSubmit(id NodeID) {
	p.syncAfterListeners()
	form := p.formOwner(id)
	if form == NoNode {
		return
	}
	fields := 0
	for _, n := range p.formControls(form) {
		if p.isSubmitButton(n) {
			if !p.Disabled(n) {
				p.userActivate(n)
			}
			return
		}
		if p.blocksImplicitSubmission(n) {
			fields++
		}
	}
	// without a button only Enter in such a field submits (observed in
	// browsers)
	if fields <= 1 && p.blocksImplicitSubmission(id) {
		p.requestSubmit(form, NoNode)
	}
}

// blocksImplicitSubmission reports whether a control is one of the fields that
// stop a form with no submit button from submitting on Enter when it has two.
func (p *Page) blocksImplicitSubmission(id NodeID) bool {
	c := p.control(id)
	if c == nil || c.kind != ckText {
		return false
	}
	switch c.typ {
	case "checkbox", "radio":
		return false
	}
	return true
}

// ---- caret geometry --------------------------------------------------------

type caretPos struct {
	x, y, h float64
	ok      bool
}

// textFrags returns the text fragments of the control's drawn text, in
// order, with their viewport positions.
func (p *Page) textFrags(c *ctl) []fragRect {
	if c.kidText == NoNode {
		return nil
	}
	var out []fragRect
	for _, fr := range p.fragsOf(c.kidText) {
		if fr.text {
			s := fr
			sh := p.shifted(fr)
			s.r = sh
			out = append(out, s)
		}
	}
	return out
}

// caretAt returns the position of the caret at UTF-16 offset off of the
// control's drawn text: x, the top and the height of its line, in viewport
// px. In a vertical writing mode these are along and across the lines: x runs
// down the line and y grows from one line to the next.
func (p *Page) caretAt(id NodeID, c *ctl, off int) caretPos {
	p.Layout()
	if pos, ok := p.caretAtNear(c, off); ok {
		return pos
	}
	frags := p.textFrags(c)
	st := p.tree.nodes[id].style
	if len(frags) == 0 {
		r, ok := p.BoundingClientRect(id)
		if !ok {
			return caretPos{}
		}
		f := p.boxFragment(id)
		pl, pt := 0.0, 0.0
		if f != nil {
			pl, pt = f.padL, f.padT
		}
		line, _, _ := p.lineBox(st)
		y := r.Y + pt
		if f != nil && c.kind == ckText {
			y += (f.contH - line) / 2
		}
		return caretPos{r.X + pl, y, line, true}
	}
	// find the fragment that holds off; at a soft wrap the caret belongs to
	// the start of the next line
	for i, fr := range frags {
		f := fr.f
		m := p.sourceMap(f)
		lo := int(m[min(f.psOff, len(m)-1)])
		hi := int(m[min(f.psOff+len(f.Text), len(m)-1)])
		if off < lo || off > hi || (off == hi && i < len(frags)-1 && hi > lo) {
			continue
		}
		k := 0
		for k < len(f.Text) && int(m[min(f.psOff+k, len(m)-1)]) < off {
			k++
		}
		w := p.measureString(f.Box.Style, f.Text[:k])
		y, h := fr.r.Y, fr.r.H
		if f.parent != nil && f.parent.Kind == FragLine {
			y, h = fr.r.Y-f.Y, f.parent.H
		}
		if v, ok := verticalPos(f, fr.r, w); ok {
			return v
		}
		return caretPos{fr.r.X + w, y, h, true}
	}
	last := frags[len(frags)-1]
	f := last.f
	w := p.measureString(f.Box.Style, strings.TrimSuffix(f.Text, "\n"))
	y, h := last.r.Y, last.r.H
	if f.parent != nil && f.parent.Kind == FragLine {
		y, h = last.r.Y-f.Y, f.parent.H
	}
	if v, ok := verticalPos(f, last.r, w); ok {
		if strings.HasSuffix(c.visibleText(), "\n") && off >= utf16Len(c.visibleText()) {
			v.x, v.y = v.x-w, v.y+v.h
		}
		return v
	}
	if strings.HasSuffix(c.visibleText(), "\n") && off >= utf16Len(c.visibleText()) {
		return caretPos{frags[0].r.X - (frags[0].f.X), y + h, h, true}
	}
	return caretPos{last.r.X + w, y, h, true}
}

// verticalPos is the caret position w along the text fragment f, which shows
// at r, when its lines are vertical.
func verticalPos(f *Fragment, r Rect, w float64) (caretPos, bool) {
	if f.Box == nil || f.Box.Style == nil || !f.Box.Style.WritingMode.Vertical() {
		return caretPos{}, false
	}
	switch f.Box.Style.WritingMode.flow() {
	case flowSLR:
		// The line runs up the field and the lines follow to the right.
		return caretPos{r.H - w - r.Y, r.X, r.W, true}, true
	case flowVLR:
		return caretPos{r.Y + w, r.X, r.W, true}, true
	}
	return caretPos{r.Y + w, -r.X - r.W, r.W, true}, true
}

// logicalKey turns an arrow key pressed in a field with vertical lines into
// the one that moves the same way in horizontal text: along the line, or to
// the line before or after.
func logicalKey(mode WritingMode, key string) string {
	if !mode.Vertical() {
		return key
	}
	prev, next := "ArrowUp", "ArrowDown" // the keys along the line
	if mode.flow() == flowSLR {
		prev, next = next, prev
	}
	before, after := "ArrowLeft", "ArrowRight" // the keys across the lines
	if f := mode.flow(); f != flowVLR && f != flowSLR {
		before, after = after, before
	}
	switch key {
	case prev:
		return "ArrowLeft"
	case next:
		return "ArrowRight"
	case before:
		return "ArrowUp"
	case after:
		return "ArrowDown"
	}
	return key
}

// caretAtNear is caretAt for a control whose text is many fragments (a long
// textarea): it finds the fragment that holds off by bisection, since the
// fragments run in the order of the text, and answers as caretAt does. It
// reports false when the text is short or the caret is not inside the
// fragments it looked at, and caretAt then goes through them all.
func (p *Page) caretAtNear(c *ctl, off int) (caretPos, bool) {
	if c.kidText == NoNode {
		return caretPos{}, false
	}
	raw := p.fragsOf(c.kidText)
	if len(raw) < 32 {
		return caretPos{}, false
	}
	bounds := func(f *Fragment) (lo, hi int, ok bool) {
		m := p.sourceMap(f)
		if len(m) == 0 {
			return 0, 0, false
		}
		return int(m[min(f.psOff, len(m)-1)]), int(m[min(f.psOff+len(f.Text), len(m)-1)]), true
	}
	i0 := sort.Search(len(raw), func(i int) bool {
		if !raw[i].text {
			return true
		}
		_, hi, ok := bounds(raw[i].f)
		return !ok || hi >= off
	})
	for i := i0; i < len(raw) && i < i0+8; i++ {
		fr := raw[i]
		if !fr.text {
			return caretPos{}, false
		}
		f := fr.f
		lo, hi, ok := bounds(f)
		if !ok {
			return caretPos{}, false
		}
		if off < lo || off > hi || (off == hi && i < len(raw)-1 && hi > lo) {
			continue
		}
		m := p.sourceMap(f)
		k := 0
		for k < len(f.Text) && int(m[min(f.psOff+k, len(m)-1)]) < off {
			k++
		}
		w := p.measureString(f.Box.Style, f.Text[:k])
		r := p.shifted(fr)
		y, h := r.Y, r.H
		if f.parent != nil && f.parent.Kind == FragLine {
			y, h = r.Y-f.Y, f.parent.H
		}
		if v, ok := verticalPos(f, r, w); ok {
			return v, true
		}
		return caretPos{r.X + w, y, h, true}, true
	}
	return caretPos{}, false
}

// visualLine returns the offsets of the start and end of the visual line
// holding off.
func (p *Page) visualLine(id NodeID, c *ctl, off int) (int, int) {
	pos := p.caretAt(id, c, off)
	if !pos.ok {
		return lineBounds(c.value, off)
	}
	n := utf16Len(c.value)
	start, end := off, off
	for start > 0 {
		q := p.caretAt(id, c, start-1)
		if math.Abs(q.y-pos.y) > 0.5 {
			break
		}
		start--
	}
	for end < n {
		q := p.caretAt(id, c, end+1)
		if math.Abs(q.y-pos.y) > 0.5 {
			break
		}
		end++
	}
	return start, end
}

// verticalMove moves the caret one visual line, keeping the horizontal
// position.
func (p *Page) verticalMove(id NodeID, c *ctl, down bool) int {
	pos := p.caretAt(id, c, c.selF)
	n := utf16Len(c.value)
	if !pos.ok {
		return c.selF
	}
	targetY := pos.y - pos.h/2
	if down {
		targetY = pos.y + pos.h*1.5
	}
	best, bestD := c.selF, math.Inf(1)
	for o := 0; o <= n; o++ {
		q := p.caretAt(id, c, o)
		if math.Abs(q.y-(targetY-pos.h/2)) > pos.h/2 {
			continue
		}
		if d := math.Abs(q.x - pos.x); d < bestD {
			best, bestD = o, d
		}
	}
	if bestD == math.Inf(1) {
		if down {
			return n
		}
		return 0
	}
	return best
}

// pageMove returns the offset a page up or page down takes the caret of a
// textarea to: the caret's line moved by the visible height less one line,
// at the nearest column. Past the first or last line it is the start or the
// end of the text.
func (p *Page) pageMove(id NodeID, c *ctl, down bool) int {
	pos := p.caretAt(id, c, c.selF)
	n := utf16Len(c.value)
	r, ok := p.BoundingClientRect(id)
	if !pos.ok || !ok {
		if down {
			return n
		}
		return 0
	}
	size := r.H
	if st := p.tree.nodes[id].style; st != nil && st.WritingMode.Vertical() {
		size = r.W
	}
	page := math.Max(size-pos.h, pos.h)
	targetY := pos.y - page
	if down {
		targetY = pos.y + page
	}
	best, bestD, bestDX := -1, math.Inf(1), math.Inf(1)
	lastY, firstY := math.Inf(-1), math.Inf(1)
	for o := 0; o <= n; o++ {
		q := p.caretAt(id, c, o)
		if !q.ok {
			continue
		}
		lastY, firstY = math.Max(lastY, q.y), math.Min(firstY, q.y)
		dy, dx := math.Abs(q.y-targetY), math.Abs(q.x-pos.x)
		if dy < bestD-0.01 || math.Abs(dy-bestD) <= 0.01 && dx < bestDX {
			best, bestD, bestDX = o, dy, dx
		}
	}
	switch {
	case down && targetY > lastY+pos.h/2:
		return n
	case !down && targetY < firstY-pos.h/2:
		return 0
	case best < 0:
		return c.selF
	}
	return best
}

// CaretRect returns the caret rectangle of the focused text control or
// editing host in page px (one px wide, one line high), and whether there is
// one. With no such focus, a collapsed selection in document text has one too.
func (p *Page) CaretRect() (Rect, bool) {
	if p.focusedHost() != NoNode {
		return p.hostCaretRect()
	}
	id := p.in().focus
	c := p.control(id)
	if c == nil || !c.isTextEditable() {
		if p.sel != nil && p.sel.anchor == p.sel.focus && p.tree.valid(p.sel.focus.Node) && p.tree.Kind(p.sel.focus.Node) == NodeText {
			return p.caretRect(p.sel.focus)
		}
		return Rect{}, false
	}
	off := c.selF
	if c.comp != nil {
		off = c.comp.at + c.comp.caret
	}
	q := p.caretAt(id, c, off)
	if !q.ok {
		return Rect{}, false
	}
	r := Rect{q.x + p.scrollX, q.y + p.scrollY, 1, q.h}
	br, ok := p.BoundingClientRect(id)
	if f := p.boxFragment(id); ok && f != nil {
		// Where the measure of the text before the caret does not say where it
		// stands (an empty aligned line, right-to-left text, vertical lines),
		// the rectangle follows the painted caret.
		switch pc := p.fieldCaretRect(f, c); {
		case f.Box.Style.WritingMode.Vertical():
			return Rect{br.X + pc.X + p.scrollX, br.Y + pc.Y + p.scrollY, pc.W, pc.H}, true
		case c.shown == "" || c.kidText == NoNode || p.fieldHasRTL(c):
			r.X = br.X + pc.X + p.scrollX
		}
	}
	return r, true
}

// fieldHasRTL reports whether any of the text a control draws runs right to
// left.
func (p *Page) fieldHasRTL(c *ctl) bool {
	return slices.ContainsFunc(p.textFrags(c), func(fr fragRect) bool { return fragHasRTL(fr.f) })
}

// CaretVisible reports whether the caret is drawn now: the focused text
// control or editing host blinks with a half period of 500 ms from the last
// edit or caret move (HTML rendering, observed in browsers). A control with a
// range selected, or one that is read-only, has none.
func (p *Page) CaretVisible() bool {
	in := p.in()
	if p.focusedHost() == NoNode {
		if _, c := p.caretField(); c == nil {
			return false
		}
	}
	return math.Mod(in.now-in.caretT, 1000) < 500
}

// keepCaretVisible scrolls a text control so its caret shows. A textarea
// scrolls as the scroll container it is, on both axes; a single-line field
// has no scroll container, so its text shifts by the control's own offset,
// down the field in a vertical writing mode.
func (p *Page) keepCaretVisible(id NodeID, c *ctl) {
	// The rectangle first: it lays the page out, which may reuse fragments.
	r, ok := p.BoundingClientRect(id)
	f := p.boxFragment(id)
	if f == nil || !ok || !c.isTextEditable() {
		return
	}
	if f.Box.Style.WritingMode.Vertical() {
		p.keepVerticalCaretVisible(id, c, r, f)
		return
	}
	off := c.selF
	if c.comp != nil {
		off = c.comp.at + c.comp.caret
	}
	q := p.caretAt(id, c, off)
	if !q.ok {
		return
	}
	cx := r.X + f.padL
	cw := f.contW
	if c.kind == ckTextarea && f.scr != nil {
		// The caret rectangle moves the least that brings it inside the
		// scrollport (the padding box), flush with the edge it was past.
		sd := f.scr
		ox, oy := p.ScrollOffset(id)
		ny, nx := oy, ox
		// A caret is as high as the font (rounded ascent plus descent), not
		// as the line it sits in, which may be a pixel more.
		qh := q.h
		if _, m, _ := p.lineBox(p.tree.nodes[id].style); m.ascent > 0 {
			qh = math.Min(qh, math.Round(m.ascent)+math.Round(m.descent))
		}
		if rel := q.y - (r.Y + sd.cy); rel < 0 {
			ny = oy + rel
		} else if rel+qh > sd.ch {
			ny = oy + rel + qh - sd.ch
		}
		if rel := q.x - (r.X + sd.cx); rel < 0 {
			nx = ox + rel
		} else if rel+1 > sd.cw {
			nx = ox + math.Floor(rel+1-sd.cw)
		}
		p.scrollToRaw(id, nx, ny)
		return
	}
	p.hitGen++ // the field's text moves with the offset
	rel := q.x - cx + c.scrollL
	if rel < c.scrollL {
		c.scrollL = rel
	} else if rel > c.scrollL+cw {
		// The caret may overhang the content edge into the padding: browsers
		// scroll to the text's end and snap the offset down to a whole pixel
		// (observed in browsers).
		c.scrollL = math.Floor(rel - cw)
	}
	if c.scrollL < 0 {
		c.scrollL = 0
	}
}

// scrollVertical reports whether the control's own text offset runs down the
// field whose fragment is f.
func (c *ctl) scrollVertical(f *Fragment) bool {
	return f.Box != nil && f.Box.Style != nil && f.Box.Style.WritingMode.Vertical()
}

// keepVerticalCaretVisible is keepCaretVisible for a control with vertical
// lines, whose caret is a horizontal bar. r is the control's box in viewport
// px and f its fragment.
func (p *Page) keepVerticalCaretVisible(id NodeID, c *ctl, r Rect, f *Fragment) {
	cr := p.fieldCaretRect(f, c)
	if c.kind == ckTextarea && f.scr != nil {
		sd := f.scr
		nx, ny := p.ScrollOffset(id)
		if rel := cr.Y - sd.cy; rel < 0 {
			ny += rel
		} else if rel+1 > sd.ch {
			ny += math.Floor(rel + 1 - sd.ch)
		}
		if rel := cr.X - sd.cx; rel < 0 {
			nx += rel
		} else if rel+cr.W > sd.cw {
			nx += rel + cr.W - sd.cw
		}
		p.scrollToRaw(id, nx, ny)
		return
	}
	p.hitGen++ // the field's text moves with the offset
	// Where the caret is in the text, the offset taken out.
	rel := cr.Y - f.padT + c.scrollL
	if rel < c.scrollL {
		c.scrollL = rel
	} else if rel > c.scrollL+f.contH {
		c.scrollL = math.Floor(rel - f.contH)
	}
	c.scrollL = max(c.scrollL, 0)
}

// ---- composition -----------------------------------------------------------

// CompositionUpdate sets the input-method composition of the focused text
// control: text is the preedit string and caret the caret's offset in it.
// The first call opens the composition at the selection, replacing the
// selected text.
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) CompositionUpdate(text string, caret int) Change {
	m := p.markFrame()
	p.compositionUpdate(text, caret)
	return p.changeSince(m)
}

func (p *Page) compositionUpdate(text string, caret int) {
	if c := p.focusedFrame(); c != nil {
		p.routeToChild(c, func() { c.compositionUpdate(text, caret) })
		return
	}
	if h := p.focusedHost(); h != NoNode {
		p.hostCompUpdate(h, text, caret)
		return
	}
	id := p.in().focus
	c := p.control(id)
	if !p.editable(c, id) {
		return
	}
	start := false
	if c.comp == nil {
		p.openComposition(id, c)
		start = true
	}
	c.comp.text = c.filterInsert(text)
	c.comp.targetStart, c.comp.targetEnd = 0, 0
	c.comp.caret = caret
	if c.comp.caret < 0 || c.comp.caret > utf16Len(c.comp.text) {
		c.comp.caret = utf16Len(c.comp.text)
	}
	_ = start
	p.dispatchTrusted(id, "compositionupdate", true, true, func(e *Event) { e.Data = text })
	p.dispatchTrusted(id, "beforeinput", true, false, func(e *Event) { e.InputType, e.Data, e.IsComposing = "insertCompositionText", text, true })
	p.touchControl(id, c)
	p.dispatchTrusted(id, "input", true, false, func(e *Event) { e.InputType, e.Data, e.IsComposing = "insertCompositionText", text, true })
}

// SetCompositionTarget names the clause of the open composition that the
// input method is converting, as UTF-16 offsets inside the preedit string: a
// text control underlines it thicker than the rest. Offsets are clamped to the
// string, an empty range names no clause, and the next [Page.CompositionUpdate]
// forgets it. It does nothing when no text control is composing; editing hosts
// do not draw it.
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) SetCompositionTarget(start, end int) Change {
	m := p.markFrame()
	changed := p.setCompositionTarget(start, end)
	c := p.changeSince(m)
	if changed && c < ChangeRepaint {
		c = ChangeRepaint
	}
	return c
}

func (p *Page) setCompositionTarget(start, end int) (changed bool) {
	if c := p.focusedFrame(); c != nil {
		p.routeToChild(c, func() { changed = c.setCompositionTarget(start, end) })
		return changed
	}
	c := p.control(p.in().focus)
	if c == nil || c.comp == nil {
		return false
	}
	n := utf16Len(c.comp.text)
	a := min(max(start, 0), n)
	b := min(max(end, a), n)
	changed = a != c.comp.targetStart || b != c.comp.targetEnd
	c.comp.targetStart, c.comp.targetEnd = a, b
	return changed
}

// CompositionCommit ends the composition, inserting text (an empty string
// cancels it).
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) CompositionCommit(text string) Change {
	m := p.markFrame()
	p.compositionCommit(text)
	return p.changeSince(m)
}

func (p *Page) compositionCommit(text string) {
	if c := p.focusedFrame(); c != nil {
		p.routeToChild(c, func() { c.compositionCommit(text) })
		return
	}
	if h := p.focusedHost(); h != NoNode {
		p.hostCompCommit(h, text)
		return
	}
	id := p.in().focus
	c := p.control(id)
	if c == nil || c.comp == nil {
		return
	}
	p.compositionEnd(id, c, text, true)
}

func (p *Page) compositionEnd(id NodeID, c *ctl, text string, commit bool) {
	comp := c.comp
	if comp == nil {
		return
	}
	text = c.filterInsert(text)
	if commit {
		// the input method's last update names the final text (UI Events
		// section 5.7; observed in browsers)
		p.dispatchTrusted(id, "compositionupdate", true, true, func(e *Event) { e.Data = text })
		p.dispatchTrusted(id, "beforeinput", true, false, func(e *Event) { e.InputType, e.Data, e.IsComposing = "insertCompositionText", text, true })
	}
	c.comp = nil
	c.setSel(comp.at, comp.at)
	if ml := p.maxLength(id); ml >= 0 {
		text = truncateUnits(text, ml-utf16Len(c.value))
	}
	if text != "" {
		c.pushUndo("")
		bo := byteOffset(c.value, comp.at)
		c.value = c.value[:bo] + text + c.value[bo:]
		c.dirty = true
		pos := comp.at + utf16Len(text)
		c.setSel(pos, pos)
		c.noteAfter()
	}
	p.touchControl(id, c)
	if (text != "" || commit) && !p.in().compQuiet {
		p.dispatchTrusted(id, "input", true, false, func(e *Event) {
			e.InputType, e.Data, e.DataNull, e.IsComposing = "insertCompositionText", text, text == "", commit
		})
	}
	p.dispatchTrusted(id, "compositionend", true, true, func(e *Event) { e.Data = text })
}

// lastRuneBefore returns the code point that ends at UTF-16 offset u of s.
func lastRuneBefore(s string, u int) rune {
	bo := byteOffset(s, u)
	r, _ := utf8.DecodeLastRuneInString(s[:bo])
	return r
}

// isCombiningMark reports whether r is a nonspacing or enclosing mark other
// than a variation selector, which belongs to the character before it.
func isCombiningMark(r rune) bool {
	if r >= 0xFE00 && r <= 0xFE0F || r >= 0xE0100 && r <= 0xE01EF {
		return false
	}
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r)
}

// numberKey steps a number input with the arrow keys: the value changes at
// once, with beforeinput, input and change events, as a spin button press
// would. It reports whether it used the key.
func (p *Page) numberKey(id NodeID, c *ctl, k KeyInput) bool {
	if k.Key != "ArrowUp" && k.Key != "ArrowDown" || k.Modifiers&(ModControl|ModMeta|ModAlt|ModShift) != 0 {
		return false
	}
	if !p.editable(c, id) {
		return true
	}
	d := 1
	if k.Key == "ArrowDown" {
		d = -1
	}
	nv, ok := numberStep(p.tree, id, c.value, d)
	if !ok {
		return true
	}
	if p.replaceRange(id, c, 0, utf16Len(c.value), nv, "insertText", "") {
		p.dispatchTrusted(id, "change", true, false, nil)
		p.in().focusValue[id] = c.reported()
	}
	return true
}
