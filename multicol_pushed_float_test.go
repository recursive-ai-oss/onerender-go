package onerender

import "testing"

// A float that does not fit in the room left in a column starts the next
// column, while the in-flow content before it stays where it is (CSS
// Fragmentation 3 section 3.2). A float after it that clears nothing lands
// below the pushed one.
func TestMulticolPushedFloatsKeepFlowInPlace(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-fill:auto;column-gap:0;width:100px;height:150px">`+
		`<div id=a style="height:100px"></div>`+
		`<div id=f style="float:left;break-inside:avoid;width:100%;height:100px"><div id=c style="height:60px"></div></div>`+
		`<div id=g style="float:left;width:100%;height:0"><div id=d style="height:40px;margin-top:-40px"></div></div></div>`, 600, 600)
	wantPieces(t, p, "a", [][]colPiece{{{0, 100}}, {}})
	wantPieces(t, p, "f", [][]colPiece{{}, {{0, 100}}})
	wantPieces(t, p, "d", [][]colPiece{{}, {{60, 40}}})
}
