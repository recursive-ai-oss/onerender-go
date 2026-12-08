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

// A float pushed to the next column does not take the content after it along:
// a block that makes its own formatting context stays in its column, beside
// nothing, while the float starts the next column (CSS Fragmentation 3
// section 3.2).
func TestMulticolPushedFloatFlowStaysInColumn(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:3;column-fill:auto;height:100px;width:900px">`+
		`<div style="width:200px"><div id=a style="width:100px;height:50px"></div>`+
		`<div id=f style="float:left;width:50px;line-height:60px"><br></div>`+
		`<div id=b style="width:100px;height:50px;display:flow-root"></div></div></div>`, 1000, 600)
	wantPieces(t, p, "b", [][]colPiece{{{50, 50}}, {}})
	wantPieces(t, p, "f", [][]colPiece{{}, {{0, 60}}})
	if r := rectOf(t, p, "b"); !near(r.X, 0) {
		t.Errorf("block x = %v, want 0: nothing is beside it in its column", r.X)
	}
}

// Content that clears a pushed float stays below it: the float then does not
// flow apart from that content, and both start the next column.
func TestMulticolPushedFloatClearedStaysAbove(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-fill:auto;column-gap:0;width:100px;height:150px">`+
		`<div style="height:100px"></div><div id=f style="float:left;break-inside:avoid;width:100%;height:100px"></div>`+
		`<div style="clear:both;display:flow-root;height:0"><div id=d style="height:40px;margin-top:-40px"></div></div></div>`, 600, 600)
	wantPieces(t, p, "f", [][]colPiece{{}, {{0, 100}}})
	wantPieces(t, p, "d", [][]colPiece{{}, {{60, 40}}})
}
