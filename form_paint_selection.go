package onerender

// fieldSelection returns the focused text control that draws the text node,
// and the range of its value that is selected, in UTF-16 units. A field
// without the focus shows no selection, and neither does one in the middle of
// a composition.
func (p *Page) fieldSelection(node NodeID) (lo, hi int, ok bool) {
	if p.forms == nil || p.forms.in == nil || !p.tree.nodes[node].synth {
		return 0, 0, false
	}
	id := p.tree.Parent(node)
	if id != p.forms.in.focus {
		return 0, 0, false
	}
	c := p.control(id)
	if c == nil || !c.isTextEditable() || c.kidText != node || c.selA == c.selF || c.comp != nil {
		return 0, 0, false
	}
	return min(c.selA, c.selF), max(c.selA, c.selF), true
}

// paintFieldSelection is paintSelection for the text of a form control. The
// selection of a text control is its own, apart from the document's (HTML
// Standard section 4.10.20).
func (q *painter) paintFieldSelection(op *paintOp, node NodeID) []selSpan {
	lo, hi, ok := q.p.fieldSelection(node)
	if !ok {
		return nil
	}
	if q.fieldMemo == nil {
		q.fieldMemo = map[segKey][]int32{}
	}
	f := op.f
	spans := q.p.fragSpans(f, lo, hi, q.fieldMemo)
	if n := len(spans); n > 0 && spans[n-1][1] <= spans[n-1][0] {
		spans = spans[:n-1] // the line break's own glyph has no width
	}
	if n := len(f.Text); n > 0 && f.Text[n-1] == '\n' {
		// A selected line break shows as the width of a space past the end of
		// its line, on the left in a right-to-left field.
		if m := q.p.sourceMap(f); len(m) > 0 {
			if at := int(m[min(f.psOff+n-1, len(m)-1)]); at >= lo && at < hi {
				w := q.p.measureString(f.Box.Style, " ")
				if f.Box.Style.Direction == DirectionRTL {
					spans = append(spans, [2]float64{-w, 0})
				} else {
					spans = append(spans, [2]float64{f.W, f.W + w})
				}
			}
		}
	}
	if len(spans) == 0 {
		return nil
	}
	return q.fillSelection(op, node, spans)
}

// paintPreedit underlines the composition text in a text control: one px
// under each of its characters, two under the clause being converted.
func (q *painter) paintPreedit(op *paintOp, node NodeID, col Color) {
	if q.p.forms == nil || q.p.forms.in == nil {
		return
	}
	id := q.p.tree.Parent(node)
	if id != q.p.forms.in.focus {
		return
	}
	c := q.p.control(id)
	if c == nil || c.comp == nil || c.kidText != node || c.typ == "password" {
		return
	}
	at := c.comp.at
	q.underlineRange(op, node, at, at+utf16Len(c.comp.text), 1, col, 0)
	q.underlineRange(op, node, at+c.comp.targetStart, at+c.comp.targetEnd, 2, col, 1)
}

// underlineRange draws a line of the given thickness along the bottom of the
// part of a text fragment that holds the UTF-16 range [lo, hi).
func (q *painter) underlineRange(op *paintOp, node NodeID, lo, hi int, thick float64, col Color, sub int) {
	if lo >= hi {
		return
	}
	if q.fieldMemo == nil {
		q.fieldMemo = map[segKey][]int32{}
	}
	for _, sp := range q.p.fragSpans(op.f, lo, hi, q.fieldMemo) {
		if sp[1] > sp[0] {
			r := q.snapRect(op.x+sp[0], op.y+op.f.H-thick, sp[1]-sp[0], thick)
			q.l.FillRect(q.uid(node, partPreedit, sub), r, SolidPaint(col))
		}
	}
}

// paintHostPreedit underlines the composition text of an editing host, one px
// under each of its characters, as in a text control.
func (q *painter) paintHostPreedit(op *paintOp, node NodeID, col Color) {
	cm := q.p.hostEdit().comp
	if n := q.p.DOMNode(node); !n.Valid() || n.Index() != cm.node {
		return
	}
	q.underlineRange(op, node, cm.start, cm.start+cm.length, 1, col, 0)
}
