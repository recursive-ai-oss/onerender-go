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
