package onerender

import "testing"

// A row group's specified height is a minimum for the rows it holds.
func TestTableRowGroupHeightIsAMinimum(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><table style="border-spacing:0"><tbody id=g style="height:170px"><tr><td>x</td></tr></tbody></table>`, 600, 600)
	if h := rectOf(t, p, "g").H; h != 170 {
		t.Errorf("row group height %v, want 170", h)
	}
}

// overflow does not apply to a table row, so a row with overflow: scroll
// breaks across columns like any other (CSS 2.2 section 11.1.1).
func TestTableRowOverflowDoesNotMakeItMonolithic(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div style="display:table;width:100%"><div id=r style="display:table-row;overflow:scroll;height:150px"><br></div></div></div>`, 600, 600)
	wantPieces(t, p, "r", [][]colPiece{{{0, 100}}, {{0, 50}}})
}
