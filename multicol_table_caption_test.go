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
