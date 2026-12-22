package onerender

import (
	"math"
	"strings"
)

// caretField returns the focused text control when it draws a caret: it can
// be edited, and its selection is collapsed or a composition is under way. A
// read-only field shows none (observed in browsers).
func (p *Page) caretField() (NodeID, *ctl) {
	if p.forms == nil || p.forms.in == nil {
		return NoNode, nil
	}
	id := p.forms.in.focus
	c := p.control(id)
	if c == nil || !c.isTextEditable() || c.comp == nil && c.selA != c.selF || !p.editable(c, id) {
		return NoNode, nil
	}
	return id, c
}

// caretOffset is where the caret of a text control stands in the text it
// draws, in UTF-16 units.
func (c *ctl) caretOffset() int {
	if c.comp != nil {
		return c.comp.at + c.comp.caret
	}
	return c.selF
}

// lineStartX is where a line with no text puts the caret, from the left edge
// of the field's border box: the start of the line as text-align and
// direction place it.
func lineStartX(f *Fragment) float64 {
	st := f.Box.Style
	rtl := st.Direction == DirectionRTL
	switch a := st.TextAlign; {
	case a == TextAlignCenter:
		// The middle of an odd width is half a px, which the paint rounds up.
		return f.padL + f.contW/2
	case a == TextAlignRight, a == TextAlignEnd && !rtl, a == TextAlignStart && rtl:
		return f.padL + f.contW - 1
	}
	return f.padL
}

// caretStop is where along its line a caret within text stands: the whole px
// at or before its place (observed in browsers). The bias keeps a sum of
// advances that should be whole from dropping a px.
func caretStop(v float64) float64 { return math.Floor(v + 1.0/256) }

// fieldCaretRect returns the caret of a text control whose fragment is f,
// from the left top corner of its border box: a bar one px thick, as tall as
// the font of the text it stands in.
func (p *Page) fieldCaretRect(f *Fragment, c *ctl) Rect {
	return p.fieldCaretRectAt(f, c, c.caretOffset())
}

// fieldCaretRectAt is fieldCaretRect for a caret at the UTF-16 offset off of
// the text the control draws.
func (p *Page) fieldCaretRectAt(f *Fragment, c *ctl, off int) Rect {
	st := f.Box.Style
	var frs []fragRect
	if c.kidText != NoNode && c.shown != "" {
		frs = p.fragsOf(c.kidText)
	}
	nextLine := len(frs) > 0 && off >= utf16Len(c.shown) && strings.HasSuffix(c.shown, "\n")
	if nextLine {
		off = utf16Len(c.shown) - 1 // placed by the line break's own line
	}
	fr, k, ok := p.caretPick(frs, off)
	if !ok {
		line, m, _ := p.lineBox(st)
		h := math.Min(line, math.Round(m.ascent)+math.Round(m.descent))
		y := f.padT + math.Floor((line-h)/2)
		if c.kind == ckText {
			y += (f.contH - line) / 2
		}
		if st.WritingMode.Vertical() {
			return Rect{f.padL + math.Floor((f.contW-h)/2), f.padT, h, 1}
		}
		return Rect{lineStartX(f), y, 1, h}
	}
	t := fr.f
	var x, y float64
	for g := t; g != nil && g != f; g = g.parent {
		x, y = x+g.X, y+g.Y
		if g.parent != nil {
			sx, sy := p.scrollShift(g.parent)
			x, y = x+sx, y+sy
		}
	}
	adv, bidi := bidiCaretX(t, k)
	if !bidi {
		adv = p.measureString(t.Box.Style, trimNL(t.Text[:min(k, len(t.Text))]))
	}
	if v := st.WritingMode; v.Vertical() {
		if v.flow() == flowSLR {
			adv = t.H - adv
		}
		y = caretStop(y + adv)
		if edge := f.padT + f.contH; y > edge-1 && y <= edge {
			y = edge - 1
		}
		return Rect{x, y, t.W, 1}
	}
	if nextLine {
		h := t.H
		if ln, _ := lineAbove(t); ln != nil {
			h = ln.H
		}
		return Rect{lineStartX(f), y + h, 1, t.H}
	}
	x = caretStop(x + adv)
	// A caret on the far edge of the content box, as at the end of a field
	// scrolled to its end, is drawn inside it (observed in browsers).
	if edge := f.padL + f.contW; x > edge-1 && x <= edge {
		x = edge - 1
	}
	return Rect{x, y, 1, t.H}
}

// verticalCaret is the caret at off of a control with vertical lines, in page
// px.
func (p *Page) verticalCaret(id NodeID, c *ctl, off int) (Rect, bool) {
	br, ok := p.BoundingClientRect(id)
	f := p.boxFragment(id)
	if !ok || f == nil || f.Box == nil || f.Box.Style == nil || !f.Box.Style.WritingMode.Vertical() {
		return Rect{}, false
	}
	r := p.fieldCaretRectAt(f, c, off)
	return Rect{br.X + r.X + p.scrollX, br.Y + r.Y + p.scrollY, r.W, r.H}, true
}

// paintFieldCaret draws the caret of the focused text control over its text,
// inside the clips of the field. Like the caret of an editing host it stays in
// the list, transparent, while the blink has it off.
func (q *painter) paintFieldCaret(op *paintOp) {
	id, c := q.p.caretField()
	if c == nil || id != op.f.Node || skipVisible(op.f.Box.Style) {
		return
	}
	var col Color
	if q.p.CaretVisible() {
		col = q.p.caretColorOf(id)
	}
	q.l.SetNode(id)
	q.l.FillRect(q.uid(id, partCaret, 0), q.fieldCaretSnap(op, c), SolidPaint(col))
}

func (q *painter) fieldCaretSnap(op *paintOp, c *ctl) Rect {
	r := q.p.fieldCaretRect(op.f, c)
	return q.snapRect(op.x+r.X, op.y+r.Y, r.W, r.H)
}

// patchFieldCaret is patchCaret for the caret of a text control: its item
// stays inside the field's scopes, so a blink or a move rewrites it where it
// stands.
func (p *Page) patchFieldCaret(l *DisplayList) bool {
	id, c := p.caretField()
	if c == nil {
		return false
	}
	i, found := l.ids[MakeItemID(uint32(id), partCaret, 0)]
	if !found || int(i) >= len(l.items) || l.items[i].Kind != ItemFillRect {
		return false
	}
	r := l.items[i].Rect
	if p.caretMark().pos != l.mark.caret.pos {
		// The caret moved: place it again from the record of its op.
		rec := -1
		for j := range l.os.recs {
			if op := &l.os.recs[j].op; op.kind == opCaret && op.f.Node == id {
				rec = j
				break
			}
		}
		if rec < 0 || !l.os.ok {
			return false
		}
		q := painter{p: p, dpr: p.opts.DevicePixelRatio}
		if q.dpr <= 0 {
			q.dpr = 1
		}
		r = q.fieldCaretSnap(&l.os.recs[rec].op, c)
	}
	var col Color
	if p.CaretVisible() {
		col = p.caretColorOf(id)
	}
	if r == l.items[i].Rect {
		l.rewriteFill(int(i), r, SolidPaint(col))
		return true
	}
	// A new place has new bounds under the scopes around the item, so it is
	// added again inside them.
	item, parent := l.items[i].ID, l.items[i].Parent
	old := l.beginEdit(i, i+1, parent)
	l.SetNode(id)
	err := l.FillRect(item, r, SolidPaint(col))
	_, ok := l.endEdit(old, i, i+1, parent)
	return err == nil && ok
}
