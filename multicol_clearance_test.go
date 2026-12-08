package onerender

import "testing"

// A box that clears a float starts below it with a gap the float fills, and
// the end of the float is a class C break point: the float stays in its
// column and the box that does not fit beside it starts the next (CSS
// Fragmentation 3 section 4.1).
func TestMulticolBreakAfterFloatBeforeClearingBox(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="height:50px"></div><div>`+
		`<div id=f style="float:left;width:100%;height:50px"></div>`+
		`<div id=c style="clear:left;break-inside:avoid;height:100px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "f", [][]colPiece{{{50, 50}}})
	wantPieces(t, p, "c", [][]colPiece{nil, {{0, 100}}})
}

// The same holds when the clearing box is the one that holds the float's
// follower: the break falls inside it, between its float and its child.
func TestMulticolBreakAfterFloatInsideClearingBox(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="height:50px"></div><div style="clear:both">`+
		`<div id=f style="float:left;width:10px;height:50px"></div>`+
		`<div id=c style="clear:both;display:flow-root;break-inside:avoid;height:100px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "f", [][]colPiece{{{50, 50}}})
	wantPieces(t, p, "c", [][]colPiece{nil, {{0, 100}}})
}

// The gap clearance leaves above a box can be cut like any room: a box
// that holds only a long float and an empty box clearing it continues in
// the next column (CSS Fragmentation 3 section 4.1).
func TestMulticolClearanceGapBreaksAcrossColumns(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="height:20px"></div><div id=b>`+
		`<div style="float:left;width:10px;height:180px"></div><div style="clear:both"></div></div></div>`, 400, 300)
	wantPieces(t, p, "b", [][]colPiece{{{20, 80}}, {{0, 100}}})
}

// A float taller than a column would not fit the next one either, so it does
// not push the content after it away from the column it started in
// (CSS Fragmentation 3 section 3.2).
func TestMulticolFloatTallerThanColumnIsNotPushed(t *testing.T) {
	p := regressPage(t, `<div style="width:180px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="height:30px"></div><div>`+
		`<div id=f style="float:left;width:10px;height:170px"></div><div id=n style="height:30px"></div></div><div id=m style="height:40px"></div><div style="height:100px"></div></div>`, 400, 300)
	wantPieces(t, p, "f", [][]colPiece{{{30, 70}}, {{0, 100}}})
	wantPieces(t, p, "n", [][]colPiece{{{30, 30}}})
	wantPieces(t, p, "m", [][]colPiece{{{60, 40}}})
}

// A float that does not fit what is left of a column starts the next one,
// and the floats after it follow it there, stacked below it, while the
// content that comes later still fills the column the float left (CSS
// Fragmentation 3 section 3.2; CSS 2.2 section 9.5.1 rule 5).
func TestMulticolPushedFloatsStayTogether(t *testing.T) {
	p := regressPage(t, `<div style="width:150px;height:100px;columns:3;column-gap:0;column-fill:auto"><div>`+
		`<div style="width:50px;height:50px"></div>`+
		`<div id=a style="float:left;width:50px;height:70px"></div>`+
		`<div id=b style="float:left;width:50px;height:30px"></div>`+
		`<div id=r style="width:50px;height:50px;display:flow-root"></div></div></div>`, 400, 300)
	wantPieces(t, p, "r", [][]colPiece{{{50, 50}}})
	wantPieces(t, p, "a", [][]colPiece{nil, {{0, 70}}})
	wantPieces(t, p, "b", [][]colPiece{nil, {{70, 30}}})
}
