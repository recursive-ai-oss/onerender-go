package onerender

import (
	"math"

	"recursiveai.org/go/onehtml"
)

// squiggle is the user agent's mark under a misspelled word: a red line at
// three quarters opacity, one device pixel thick, that steps through three
// rows over six pixel columns (observed in browsers).
var (
	squiggleRows  = [6]int{0, 1, 2, 2, 1, 0}
	squiggleColor = Color{R: 1, G: 0, B: 0, A: 0.75}
)

// paintSpelling draws the marks of a text fragment: the author's
// ::spelling-error highlight, else the default squiggle. Text that runs
// vertically is not marked (this path only draws horizontal lines).
func (q *painter) paintSpelling(op *paintOp, node NodeID, base float64, met fontMetrics) {
	if q.p.spell == nil {
		return
	}
	if !q.spellDone {
		q.spellDone = true
		q.spell = q.p.spellMarks()
		q.spellMemo = map[segKey][]int32{}
	}
	ranges := q.spell[node]
	if len(ranges) == 0 {
		return
	}
	var style *spellStyle
	for _, r := range ranges {
		spans := q.p.fragSpans(op.f, r[0], r[1], q.spellMemo)
		if len(spans) == 0 {
			continue
		}
		if style == nil {
			style = q.p.spellStyleOf(node)
		}
		for _, sp := range spans {
			q.spellSpan(op, node, sp, base, met, style)
		}
	}
}

// spellStyle is what a ::spelling-error rule changes (CSS Pseudo-Elements 4
// section 3): the fill behind the glyphs and the decoration drawn instead of
// the squiggle.
type spellStyle struct {
	bg   Color
	deco *DecorationSpec
}

// spellStyleOf reads the highlight rule of the element a text node is in;
// nil when the author sets neither a background nor a decoration.
func (p *Page) spellStyleOf(node NodeID) *spellStyle {
	if p.styles == nil {
		return nil
	}
	n := p.DOMNode(p.tree.Parent(node))
	if !n.Valid() || n.Kind() != onehtml.ElementNode {
		return nil
	}
	cs := p.styles.PseudoStyle(n, "spelling-error")
	if cs == nil {
		return nil
	}
	st := ComputedFrom(cs, p.opts.DevicePixelRatio)
	declared := func(name string) bool {
		src, ok := cs.Source(name)
		return ok && src.Kind != 0
	}
	out := &spellStyle{}
	if declared("background-color") && st.BackgroundColor.A > 0 {
		out.bg = st.BackgroundColor
	}
	if declared("text-decoration-line") && st.Paint.Deco.Lines != 0 {
		d := st.Paint.Deco
		out.deco = &d
	}
	if out.bg.A == 0 && out.deco == nil {
		return nil
	}
	return out
}

func (q *painter) spellSpan(op *paintOp, node NodeID, sp [2]float64, base float64, met fontMetrics, st *spellStyle) {
	x0, x1 := op.x+sp[0], op.x+sp[1]
	if st != nil && st.bg.A > 0 {
		top, h := op.y, op.f.H
		r := q.snapRect(x0, top, x1-x0, h)
		q.l.FillRect(q.uid(node, partSpelling, 0), r, SolidPaint(st.bg))
	}
	if st == nil {
		q.squiggle(node, x0, x1, base)
		return
	}
	if st.deco == nil {
		return
	}
	d := st.deco
	fs := op.f.Box.Style.FontSize
	thick := d.Thickness
	if thick <= 0 {
		thick = math.Floor(fs/10*q.dpr) / q.dpr
	}
	thick = math.Max(thick, 1/q.dpr)
	col := d.Color
	if col.A <= 0 {
		return
	}
	if d.Lines&DecoUnderline != 0 {
		q.decoLine(node, d, 1, x0, math.Floor(base)+math.Round(fs/14), x1-x0, thick, col, 0, false)
	}
	if d.Lines&DecoOverline != 0 {
		q.decoLine(node, d, 2, x0, math.Floor(op.y)-thick, x1-x0, thick, col, 0, false)
	}
	if d.Lines&DecoLineThrough != 0 {
		q.decoLine(node, d, 3, x0, math.Floor(base)-fs*0.3-thick/2, x1-x0, thick, col, 0, false)
	}
}

// squiggle draws the default mark from the first device pixel of the word,
// its top row two pixels under the baseline.
func (q *painter) squiggle(node NodeID, x0, x1, base float64) {
	px := 1 / q.dpr
	left := q.snap(x0)
	cols := int(math.Round((q.snap(x1) - left) * q.dpr))
	if cols <= 0 {
		return
	}
	top := q.snap(base) + 2*px
	var pb PathBuilder
	for c := 0; c < cols; {
		row := squiggleRows[c%len(squiggleRows)]
		e := c + 1
		for e < cols && squiggleRows[e%len(squiggleRows)] == row {
			e++
		}
		x, y := left+float64(c)*px, top+float64(row)*px
		w := float64(e-c) * px
		pb.MoveTo(x, y)
		pb.LineTo(x+w, y)
		pb.LineTo(x+w, y+px)
		pb.LineTo(x, y+px)
		pb.Close()
		c = e
	}
	q.l.SetNode(node)
	q.l.FillPath(q.uid(node, partSpelling, 1), pb.P, FillNonZero, SolidPaint(squiggleColor))
}
