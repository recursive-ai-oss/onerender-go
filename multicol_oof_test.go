package onerender

import "testing"

// An absolutely positioned box at the very end of the flow starts in the
// column the flow ended in, not the one after it, and carries on in the next
// (CSS Position 3 section 3.1 in a fragmented context).
func TestMulticolAbsoluteBoxAtEndOfFlowStartsInLastColumn(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:40px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="height:20px"></div><div style="position:relative">`+
		`<div id=o style="position:absolute;width:40px;height:30px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "o", [][]colPiece{{{20, 20}}, {{0, 10}}})
}

// A fixed box whose containing block is the viewport has the static position
// of the same point in an absolutely positioned box that the columns
// fragment: the end of the box's last piece when it falls past it.
func TestMulticolFixedStaticPositionInFragmentedAbsolute(t *testing.T) {
	p := regressPage(t, `<div style="width:50px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="position:relative"><div style="height:400px"></div>`+
		`<div style="position:absolute;width:25px;height:400px"><div style="height:400px"></div>`+
		`<div id=f style="position:fixed;width:10px;height:10px"></div></div></div></div>`, 400, 300)
	m := p.Rects(byID(t, p, "f"))
	if len(m) != 1 || !near(m[0].X, 175) {
		t.Fatalf("fixed box = %v, want one at the last column (x = 175)", m)
	}
	if !near(m[0].Y, 100) {
		t.Errorf("fixed box y = %v, want the column's end (100)", m[0].Y)
	}
}

// A strip holding only a positioned box still gives it the static position
// of the column it would have started in.
func TestMulticolOnlyPositionedChildKeepsStaticPosition(t *testing.T) {
	p := regressPage(t, `<div style="height:30px"></div><div style="columns:2;width:100px;height:100px">`+
		`<div style="position:absolute"><div style="columns:2"><div id=g style="position:absolute;width:20px;height:20px"></div></div></div></div>`, 400, 300)
	m := p.Rects(byID(t, p, "g"))
	if len(m) != 1 || !near(m[0].Y, 30) {
		t.Fatalf("box = %v, want it at y = 30 where the columns start", m)
	}
}

// A positioned box whose parent lies below the column it shows in is placed
// from the column's end, so a box above its parent reaches into it.
func TestMulticolAbsoluteBoxAboveParentBelowColumn(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="height:200px;width:50px"></div><span style="position:relative">`+
		`<div id=o style="position:absolute;top:-200px;height:200px;width:50px"></div></span></div>`, 400, 300)
	wantPieces(t, p, "o", [][]colPiece{{{0, 100}}, {{0, 100}}})
}
