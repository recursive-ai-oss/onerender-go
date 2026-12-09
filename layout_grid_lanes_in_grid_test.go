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

// A template longhand that does not parse is dropped, so the subgrid that the
// grid shorthand declared still applies: the item sits in the first track
// of the parent it shares, not in a track of its own.
func TestInvalidTemplateLonghandKeepsGridShorthand(t *testing.T) {
	p := gridPage(t, `<style>.s{display:grid;grid:auto / subgrid;grid-column:1 / span 2}</style>`+
		`<div style="display:grid;grid-template-columns:30px 30px 30px">`+
		`<div id=s class=s style="grid-template-columns:subgrid [a][a] 30px"><div id=i style="line-height:18px">x</div></div></div>`, 800)
	wantRect(t, p, "s", 0, 0, 60, 18)
	wantRect(t, p, "i", 0, 0, 30, 18)
}

// Auto-placed items of a lanes container in a grid keep stacking by lane:
// the third item goes under the shorter lane, not into a new grid row.
func TestLanesSubgridInGridKeepsLaneStackingForAutoPlacedItems(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;grid-template-columns:50px 50px">`+
		`<div style="display:grid-lanes;grid-template-columns:subgrid;grid-column:1/3">`+
		`<div style="height:10px"></div><div style="height:30px"></div><div id=c style="height:10px"></div></div></div>`, 800)
	wantRect(t, p, "c", 0, 10, 50, 10)
}
