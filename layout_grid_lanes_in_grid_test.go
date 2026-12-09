package onerender

import "testing"

// A grid lanes container that takes the columns of a regular grid parent
// lays its items out in implicit rows that stretch, as a grid would: the
// item fills the subgrid's height instead of collapsing to its content.
func TestLanesSubgridInGridStretchesItems(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;grid-template-columns:0px 100px;height:100px">`+
		`<div id=s style="display:grid-lanes;grid-template-columns:subgrid;grid-column:1/3;background:red">`+
		`<div id=i style="grid-column:2"></div></div></div>`, 800)
	wantRect(t, p, "s", 0, 0, 100, 100)
	wantRect(t, p, "i", 0, 0, 100, 100)
}

// A lanes container that cannot be a subgrid because it contains its layout
// still lays out as a grid when its parent is one.
func TestLanesInGridWithContainmentStretchesItems(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;grid-template-columns:0px 100px;height:100px">`+
		`<div id=s style="display:grid-lanes;grid-template-columns:subgrid;grid-column:1/3;contain:layout;background:red">`+
		`<div id=i style="grid-column:1"></div></div></div>`, 800)
	wantRect(t, p, "i", 0, 0, 100, 100)
}

// A lanes container outside a grid keeps stacking: its items keep their
// content height.
func TestLanesInLanesKeepsStacking(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;grid-template-columns:0px 100px;height:100px">`+
		`<div id=s style="display:grid-lanes;grid-template-columns:subgrid;grid-column:1/3;background:red">`+
		`<div id=i style="grid-column:2"></div></div></div>`, 800)
	wantRect(t, p, "i", 0, 0, 100, 0)
}
