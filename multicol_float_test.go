package onerender

import "testing"

// A float that starts in a column but reaches past its end does not fit in
// the room left, so it moves to the next column and the columns balance to
// a height where it fits (CSS Fragmentation 3 section 3.2).
func TestMulticolFloatAtColumnEndBalances(t *testing.T) {
	p := regressPage(t, `<div id=m style="width:300px;column-count:3;column-gap:10px;font:16px/20px 'Liberation Sans'">`+
		`<p id=a style="margin:0">Lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor Lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor</p>`+
		`<div id=f style="float:left;width:30px;height:30px"></div>`+
		`<p id=b style="margin:10px 0">Lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor</p></div>`, 400, 600)
	if r := rectOf(t, p, "m"); !near(r.H, 180) {
		t.Errorf("columns height = %v, want 180", r.H)
	}
	if r := rectOf(t, p, "f"); !near(r.Y, 140) {
		t.Errorf("float y = %v, want 140", r.Y)
	}
}

// A float that starts where the flow of a full column ends gets the next
// column, not room below the first one (CSS Fragmentation 3 section 3.2).
func TestMulticolFloatAfterFullColumnStartsNextColumn(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:50px">`+
		`<div style="height:50px"></div><div id=f style="float:right;width:20px;height:20px"></div></div>`, 600, 600)
	wantPieces(t, p, "f", [][]colPiece{nil, {{0, 20}}})
}

// Balancing never makes a column shorter than the tallest line of a float:
// a line does not break, so the float is not cut through the middle.
func TestMulticolBalanceKeepsLineOfFloatWhole(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div id=a style="columns:2;column-gap:10px;width:110px;font:20px/20px sans-serif">`+
		`<span id=f style="display:block;width:110px;float:right">Pinkk</span><span style="display:block;column-span:all">b</span></div>`, 600, 600)
	wantPieces(t, p, "f", [][]colPiece{{{0, 20}}})
}
