package onerender

import "testing"

// An auto repeat next to an intrinsic track is not a valid track list (CSS
// Grid 2 section 7.2.3.2), so the list falls back to none and the items stay
// in one implicit column.
func TestLanesAutoRepeatNeedsFixedNeighbours(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;width:300px;grid-template-columns:auto repeat(auto-fill,auto) auto">`+
		`<div id=a style="width:100px;height:50px"></div><div id=b style="width:100px;height:50px"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 100, 50)
	wantRect(t, p, "b", 0, 50, 100, 50)
	// With fixed neighbours the list holds, and the repetitions fill the width.
	p = gridPage(t, `<div style="display:grid-lanes;width:300px;grid-template-columns:repeat(auto-fill,auto)">`+
		`<div id=a style="width:100px;height:50px"></div><div id=b style="width:100px;height:50px"></div></div>`, 800)
	wantRect(t, p, "b", 100, 0, 100, 50)
}

// The first tracks, as many as the auto-placed items span in all, count as
// occupied for auto-fit; the other empty ones collapse (CSS Grid 3 section
// 3.3.1). One auto-placed item keeps track 1 and leaves track 2 empty.
func TestLanesAutoFitCollapsesEmptyTracks(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;width:300px;flow-tolerance:0;grid-template-columns:repeat(auto-fit,auto)">`+
		`<div id=a style="width:100px;height:100px"></div>`+
		`<div id=b style="width:100px;height:100px;grid-column:3"></div>`+
		`<div id=c style="width:100px;height:100px;grid-column:1"></div></div>`, 800)
	// Track 2 collapses, so the two others share the 300px.
	wantRect(t, p, "a", 0, 0, 100, 100)
	wantRect(t, p, "b", 150, 0, 100, 100)
	wantRect(t, p, "c", 0, 100, 100, 100)
}

// An empty auto-fit track still counts while the others are sized, because
// items without a position could land in it; it collapses afterwards.
func TestLanesCollapsedTrackSizedBeforeCollapsing(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;width:500px;height:200px;gap:10px;flow-tolerance:0;grid-template-columns:repeat(auto-fit,auto)">`+
		`<div style="grid-column:span 4;width:200px;height:100px"></div>`+
		`<div style="grid-column:4/span 2;width:100px;height:100px"></div>`+
		`<div id=c style="grid-column:9/span 2;width:100px;height:100px"></div>`+
		`<div id=d style="grid-column:7;width:50px;height:100px"></div>`+
		`<div style="grid-column:span 2;width:100px;height:100px"></div>`+
		`<div style="width:50px;height:100px"></div></div>`, 800)
	// Track 7 holds an item, track 8 is empty and collapses: the item in
	// tracks 9 and 10 starts one gap after track 7, not after track 8.
	wantRect(t, p, "d", 360, 0, 50, 100)
	wantRect(t, p, "c", 420, 0, 100, 100)
}

// A minimum height reaches the width through the ratio, and it is the least
// room the repetitions of an auto-fill are counted in.
func TestLanesAutoFillCountsMinimumThroughRatio(t *testing.T) {
	p := gridPage(t, `<div id=g style="display:inline-grid-lanes;aspect-ratio:1/1;min-height:60px;grid-template-columns:repeat(auto-fill,auto)">`+
		`<div style="height:1px;width:50px"></div></div>`, 800)
	if r := rectOf(t, p, "g"); !near(r.W, 100) || !near(r.H, 100) {
		t.Errorf("#g = %v, want 100 x 100", r)
	}
}

// Rows of fixed length in a subgrid that shares only the columns are known
// before the columns are sized, so an item of the other writing mode gets
// them as its inline room.
func TestLanesSubgridStandaloneRowsSizeOrthogonalItem(t *testing.T) {
	p := gridPage(t, `<div id=g style="display:grid-lanes;grid-lanes-direction:column;width:min-content;height:100px;font:25px/1 Ahem">`+
		`<div style="display:grid;grid-template-rows:25px;grid-template-columns:subgrid">`+
		`<div style="writing-mode:vertical-lr">X X X X</div></div></div>`, 800)
	wantRect(t, p, "g", 0, 0, 100, 100)
}

// An auto-placed subgrid has to fit the extra space at its edges in every
// track it could land on: here the start side asks 50px and the end side
// 40px, so all four tracks take 50px.
func TestLanesAutoPlacedSubgridExtraMarginEveryTrack(t *testing.T) {
	p := gridPage(t, `<div id=g style="display:inline-grid-lanes;grid-template-columns:repeat(4,auto)">`+
		`<div style="width:10px;height:40px"></div><div style="width:10px;height:40px"></div>`+
		`<div style="width:10px;height:40px"></div><div style="width:10px;height:40px"></div>`+
		`<div style="display:grid;grid:auto/subgrid;grid-column:span 2;padding:0 40px 0 50px"></div></div>`, 800)
	wantRect(t, p, "g", 0, 0, 200, 40)
}

// A width given as a length is a layout unit of 1/64 px rounded down, so a
// track sized to it is not wider than the length.
func TestLanesTrackFromSpecifiedWidthRoundsDown(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;width:100px;justify-content:start;grid-template-columns:auto 20px">`+
		`<div style="width:18.004px;height:10px"></div><div id=b style="height:10px"></div></div>`, 800)
	wantRect(t, p, "b", 18, 0, 20, 10)
}

// A spanning item crossing a max-content track raises that track's base size
// by what it needs beyond the base sizes of the tracks it spans; a neighbour
// track with a fixed minimum takes none of it, even where the max-content
// track has no room left under its own growth limit.
func TestGridSpanningItemRaisesOnlyContentMinimumTracks(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:100px;font:10px/1 Ahem;grid-template-columns:minmax(15px,min-content) max-content auto">`+
		`<div style="grid-column:1">XXX XXX</div><div id=s style="grid-column:1/3">X XX X</div>`+
		`<div style="grid-column:2;width:100%;height:1em"></div></div>`, 800)
	wantRect(t, p, "s", 0, 20, 75, 10)
}
