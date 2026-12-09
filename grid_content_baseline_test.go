package onerender

import "testing"

// An item whose own align-content is a baseline shares the baselines of its
// row, but it moves its content and keeps its box where align-self puts it.
func TestGridItemContentBaselineMovesContentNotBox(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:300px;grid-template-columns:100px 100px">`+
		`<div id=a style="align-self:baseline;font-size:30px;line-height:1">A</div>`+
		`<div id=b style="align-self:start;align-content:baseline;font-size:10px;line-height:1">B</div></div>`, 800)
	// The first item's baseline lies 24 px below its top (Liberation Sans
	// ascent 0.905 of 30 px, centred in the 30 px line); the second item's
	// text is shorter, so its content gets the difference as padding at its
	// start while its box stays at the top of the row.
	a := rectOf(t, p, "a")
	b := rectOf(t, p, "b")
	if b.Y != a.Y {
		t.Errorf("box moved: a at %v, b at %v", a.Y, b.Y)
	}
	if b.H < 20 {
		t.Errorf("b is %v tall, want its content pushed down by padding", b.H)
	}
}

// The items of a subgrid that shares its parent's rows join the baseline
// groups of those rows: here the subgrid's item and the parent's item sit on
// one baseline, so the item with the smaller font moves down.
func TestGridSubgridItemsShareParentBaselines(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:300px;grid-template-columns:auto auto;grid-template-rows:auto auto;align-items:baseline;justify-items:start">`+
		`<div id=a style="font-size:48px;line-height:1;grid-row:2">A</div>`+
		`<div style="display:grid;grid-template-rows:subgrid;grid-row:1/3;grid-column:2;align-items:inherit">`+
		`<div id=b style="font-size:16px;line-height:1;grid-row:2">A</div></div></div>`, 800)
	a := rectOf(t, p, "a")
	b := rectOf(t, p, "b")
	if !(b.Y > a.Y+10) {
		t.Errorf("b at %v does not hang on a's baseline (a at %v)", b.Y, a.Y)
	}
}
