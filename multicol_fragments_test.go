package onerender

import "testing"

// A box placed from the bottom edge of a fragmented containing block whose
// content a break pushes down grows by the pushed space and keeps its top, so
// its children stay inside it (CSS Fragmentation 3 section 5.1).
func TestMulticolBottomAnchoredBoxGrowsWithPushedChild(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="position:relative;height:190px;width:50px">`+
		`<div id=o style="position:absolute;bottom:0;width:50px"><div style="height:90px"></div>`+
		`<div style="height:50px;break-inside:avoid"></div><div style="height:50px"></div></div></div></div>`, 400, 300)
	wantPieces(t, p, "o", [][]colPiece{{{0, 100}}, {{0, 100}}})
}

// A positioned box in a nested container reaches past the columns its flow
// fills: it carries on in the columns of the rows the container has in its
// outer columns (CSS Multi-column 1 section 5.1).
func TestMulticolNestedAbsoluteBoxFillsRowsOfColumns(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="width:100%;height:200px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="position:relative;width:100%;height:50px"><div id=o style="position:absolute;top:0;left:0;width:100%;height:400px"></div></div></div></div>`, 400, 300)
	m := p.Rects(byID(t, p, "o"))
	if len(m) != 4 {
		t.Fatalf("pieces = %v, want four", m)
	}
	for i, r := range m {
		if !near(r.X, float64(25*i)) || !near(r.Y, 0) || !near(r.W, 25) || !near(r.H, 100) {
			t.Errorf("piece %d = %v, want 25x100 at x=%d", i, r, 25*i)
		}
	}
}

// A margin that meets the end of a column inside a formatting context root is
// truncated with the root, which does not carry on in the next column: a
// forced break there starts nothing new (CSS Fragmentation 3 section 5.2).
func TestMulticolTrailingMarginInRootEndsWithColumn(t *testing.T) {
	for _, box := range []string{`<div style="display:flow-root;background:green">`, `<fieldset style="margin:0;border:none;padding:0">`} {
		end := "</div>"
		if box[1] == 'f' {
			end = "</fieldset>"
		}
		p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+box+
			`<div style="height:70px;margin-bottom:50px"></div>`+end+`<div id=n style="break-before:column;height:100px"></div></div>`, 400, 300)
		wantPieces(t, p, "n", [][]colPiece{{}, {{0, 100}}})
		if got := columnPieces(t, p, "n"); len(got) != 2 {
			t.Errorf("%s: %d columns, want 2", box, len(got))
		}
	}
}

// A background of a box that columns cut is laid out against the whole box:
// each piece shows its own slice of it, so a gradient carries on from one
// column to the next (CSS Fragmentation 3 section 5.3).
func TestMulticolBackgroundContinuesAcrossColumns(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div style="height:200px;background:linear-gradient(red,blue)"></div></div>`)
	var from [][2]float64
	for _, it := range l.All() {
		if it.Kind == ItemFillRect {
			g, _ := l.GradientOf(it.Paint.Gradient)
			from = append(from, [2]float64{g.From[1], g.To[1]})
		}
	}
	if len(from) != 2 || !near(from[0][0], 0) || !near(from[0][1], 200) || !near(from[1][0], -100) || !near(from[1][1], 100) {
		t.Errorf("gradient lines (y from, y to) = %v, want [0 200] then [-100 100]", from)
	}
}
