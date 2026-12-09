package onerender

import "testing"

// A table's background and borders surround its grid, not its captions, in
// every column the table is cut into: where a caption fills the first
// column, the grid starts in the next one below the rest of the caption (CSS
// 2.2 section 17.4; CSS Fragmentation 3 section 5.3).
func TestMulticolTableBackgroundSkipsCaptionPieces(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="display:table;background:#00f;width:100%">`+
		`<div style="display:table-caption"><div style="height:150px"></div></div>`+
		`<div><div style="height:40px"></div></div></div></div>`, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var got []Rect
	for _, it := range l.Items() {
		if it.Kind == ItemFillRect && it.Paint.Color == (Color{0, 0, 1, 1}) {
			got = append(got, it.Rect)
		}
	}
	if len(got) != 1 || !near(got[0].X, 50) || !near(got[0].Y, 50) || !near(got[0].H, 40) {
		t.Errorf("table background = %v, want one rect 40 tall below the rest of the caption in the second column (50, 50)", got)
	}
}

// A percentage height below a table cell with a height of its own is not
// resolved against that height in a column strip, so the cell keeps its own
// height and the columns do not multiply (observed in browsers).
func TestMulticolCellPercentChildKeepsCellHeight(t *testing.T) {
	p := regressPage(t, `<div id="mc" style="columns:2;column-gap:0;column-fill:auto;height:100px;width:100px">`+
		`<div style="display:table-cell;background:#0f0;height:200px">`+
		`<div style="width:50px;height:200%"></div></div></div>`, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var right float64
	for _, it := range l.Items() {
		if it.Kind == ItemFillRect && it.Paint.Color == (Color{0, 1, 0, 1}) && it.Rect.X+it.Rect.W > right {
			right = it.Rect.X + it.Rect.W
		}
	}
	if !near(right, 100) {
		t.Errorf("green reaches x=%v, want 100: two 50px columns", right)
	}
}

// A margin taller than a column fills the first one and is cut off at the
// break, so the box starts the second column (CSS Fragmentation 3 section 5.2).
func TestMulticolTallMarginStartsNextColumn(t *testing.T) {
	p := regressPage(t, `<div style="column-count:4;column-gap:0;height:100px;width:100px">`+
		`<div style="background:#0f0;display:flex;height:400px;margin-top:200px;width:25px"></div></div>`, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var got []Rect
	for _, it := range l.Items() {
		if it.Kind == ItemFillRect && it.Paint.Color == (Color{0, 1, 0, 1}) {
			got = append(got, it.Rect)
		}
	}
	if len(got) != 4 || !near(got[0].X, 25) || !near(got[0].H, 100) {
		t.Errorf("pieces = %v, want four 100px pieces starting in the second column", got)
	}
}

// A table whose set height leaves its grid empty above a bottom caption breaks
// through that empty grid, as through any box with room of its own (CSS 2.2
// section 17.4; CSS Fragmentation 3 section 4.1).
func TestMulticolEmptyTableGridAboveCaptionFragments(t *testing.T) {
	p := regressPage(t, `<div style="columns:4;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div id=t style="display:table;height:300px;width:100%"><div style="display:table-caption;caption-side:bottom;height:100px"></div></div></div>`, 400, 300)
	if m := p.Rects(byID(t, p, "t")); len(m) != 4 {
		t.Errorf("table has %d pieces, want 4 columns", len(m))
	}
}
