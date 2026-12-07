package onerender

import "testing"

// A float whose border box fits a column but whose bottom margin does not
// starts the next column: the margin box has to fit (CSS Fragmentation 3
// section 3.2).
func TestMulticolFloatMarginBoxMustFitColumn(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:200px">`+
		`<div style="height:100px"></div><div id=f style="float:left;margin-bottom:1px;width:100%;height:100px"></div></div>`, 600, 600)
	wantPieces(t, p, "f", [][]colPiece{nil, {{0, 100}}})
}

// Balanced columns keep ignoring the margin below a float, which only has to
// leave room for the float itself.
func TestMulticolBalancedFloatMarginStaysInOneColumn(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div id=m style="columns:2;column-gap:0;width:100px">`+
		`<div id=f style="float:left;width:100%;height:20px;margin:40px 0"></div></div>`, 600, 600)
	if r := rectOf(t, p, "m"); !near(r.H, 100) {
		t.Errorf("columns height = %v, want 100", r.H)
	}
}

// Grid items in a row break together even when the source order is not the
// order on the block axis: the item pushed down by its margin starts the next
// column and the one in the row stays in the first.
func TestMulticolGridItemsOutOfSourceOrder(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-gap:0;width:100px;height:100px">`+
		`<div style="display:grid;grid-template:100px 100px/50px;grid-template-areas:'a' 'b'">`+
		`<div id=a style="grid-area:a;margin-top:100px;height:100px"></div>`+
		`<div id=b style="grid-area:a;height:100px"></div></div></div>`, 600, 600)
	wantPieces(t, p, "b", [][]colPiece{{{0, 100}}})
	wantPieces(t, p, "a", [][]colPiece{nil, {{0, 100}}})
}

// A forced break on one item of a grid row is a break before the row: the
// items that share it stay together (CSS Grid 2 section 4.1; CSS
// Fragmentation 3 section 3.1).
func TestMulticolGridRowForcedBreakMovesWholeRow(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div style="display:grid;grid-template-columns:25px 25px;grid-template-rows:50px 100px">`+
		`<div style="grid-column:1/span 2"></div><div id=b style="break-before:avoid"></div>`+
		`<div id=c style="break-before:column"></div></div></div>`, 600, 600)
	wantPieces(t, p, "b", [][]colPiece{nil, {{0, 100}}})
	wantPieces(t, p, "c", [][]colPiece{nil, {{0, 100}}})
}

// A forced break inside an item of a row flex line is a break before the
// line, so the items beside it move to the next column with it.
func TestMulticolRowFlexLineForcedBreakMovesWholeLine(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div style="display:flex;flex-wrap:wrap"><div id=a style="width:50px;height:80px"></div>`+
		`<div id=b style="width:25px"></div><div id=c style="width:25px;height:100px"><div><div style="break-before:column"></div></div></div></div></div>`, 600, 600)
	wantPieces(t, p, "a", [][]colPiece{{{0, 80}}})
	wantPieces(t, p, "b", [][]colPiece{nil, {{0, 100}}})
	wantPieces(t, p, "c", [][]colPiece{nil, {{0, 100}}})
}
