package onerender

import "testing"

func TestOrthogonalSubgridColumnsShareTheParentsRows(t *testing.T) {
	// CSS Grid 2 section 9 and Writing Modes 4 section 7.3: the columns of a
	// vertical subgrid run down the page, so they are the rows of its
	// horizontal parent.
	p := gridPage(t, `<div style="display:grid;grid-template-rows:30px 40px;width:100px">`+
		`<div style="display:grid;writing-mode:vertical-lr;grid-row:1/3;grid-template-columns:subgrid">`+
		`<i id=a style="grid-column:1;width:10px"></i><i id=b style="grid-column:2;width:10px"></i></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 10, 30)
	wantRect(t, p, "b", 0, 30, 10, 40)
}

func TestOrthogonalSubgridRowsSizeTheParentsColumns(t *testing.T) {
	// The rows of a vertical subgrid are its parent's columns: the item's
	// width (its block size in the vertical mode) makes the column 20px wide.
	p := gridPage(t, `<div id=g style="display:grid;width:max-content;grid-template-columns:auto auto">`+
		`<div style="display:grid;writing-mode:vertical-rl;grid-column:1/3;grid-template-rows:subgrid">`+
		`<i id=a style="grid-row:1;width:20px;height:5px"></i><i id=b style="grid-row:2;width:30px;height:5px"></i></div></div>`, 800)
	if r := rectOf(t, p, "g"); !near(r.W, 50) {
		t.Errorf("grid width = %v, want 50", r.W)
	}
	// vertical-rl stacks blocks from the right: row 1 is the rightmost.
	wantRect(t, p, "a", 30, 0, 20, 5)
	wantRect(t, p, "b", 0, 0, 30, 5)
}

func TestSubgridEdgeExtraSpaceLandsOnTheEdgeTracks(t *testing.T) {
	// The border and padding at the ends of a subgrid add to the tracks at
	// those ends even when no item lies in them.
	p := gridPage(t, `<div id=g style="display:grid;grid-template-rows:auto auto auto;width:100px">`+
		`<div style="display:grid;grid-row:1/4;grid-template-rows:subgrid;padding:7px 0 9px">`+
		`<i id=a style="grid-row:2;height:20px"></i></div></div>`, 800)
	// Rows: 7 (padding at the start edge), 20 (the item), 9 (the end edge).
	wantRect(t, p, "a", 0, 7, 100, 20)
	if r := rectOf(t, p, "g"); !near(r.H, 36) {
		t.Errorf("grid height = %v, want 36", r.H)
	}
}

func TestSubgridItemsOutsideTheSharedTracksTakeTheNearestOne(t *testing.T) {
	// A subgrid has no tracks of its own past the ones it shares: items on
	// lines outside them go to the first or last track, before auto-placement.
	p := gridPage(t, `<div style="display:grid;width:90px;grid-template-columns:30px 30px 30px">`+
		`<div style="display:grid;grid-template-columns:subgrid;grid-column:1/4;grid-auto-flow:row">`+
		`<i id=a style="grid-column:7;height:4px"></i><i id=b style="grid-column:-9;height:4px"></i></div></div>`, 800)
	wantRect(t, p, "a", 60, 0, 30, 4)
	wantRect(t, p, "b", 0, 4, 30, 4)
}

func TestSubgridWithOnlyRowsSharedPlacesItsItemsForTheRowsItSpans(t *testing.T) {
	// A grid item with min-width: min-content that shares only the rows of its
	// parent lays its column-flowing items out in the two rows it spans, so
	// they take one column.
	p := gridPage(t, `<div id=g style="display:grid;width:max-content">`+
		`<div style="display:grid;grid-row:span 2;min-width:min-content;grid-auto-flow:column;grid-template-rows:subgrid">`+
		`<i style="height:50px;width:100px"></i><i style="height:50px;width:100px"></i></div></div>`, 800)
	if r := rectOf(t, p, "g"); !near(r.W, 100) || !near(r.H, 100) {
		t.Errorf("grid = %vx%v, want 100x100", r.W, r.H)
	}
}

func TestAbsoluteChildOfVerticalGridUsesItsOwnStartForSelfStart(t *testing.T) {
	// The container is not the containing block, so the child is placed after
	// the container's frame is mapped. In a vertical-rl grid the block axis
	// runs leftward, so start is the right side, while self-start of a
	// horizontal child is its left side.
	html := func(al string) string {
		return `<div id=c style="display:grid;writing-mode:vertical-rl;width:30px;height:22px;grid:2px 20px 2px/3px 14px 3px">` +
			`<div id=k style="position:absolute;writing-mode:horizontal-tb;grid-area:2/2;width:6px;height:8px;align-self:` + al + `"></div></div>`
	}
	cases := []struct {
		al string
		x  float64
	}{{"start", 24}, {"end", 0}, {"self-start", 0}, {"self-end", 24}}
	for _, tc := range cases {
		p := gridPage(t, html(tc.al), 800)
		if r := rectOf(t, p, "k"); !near(r.X, tc.x) {
			t.Errorf("align-self:%s: x = %v, want %v", tc.al, r.X, tc.x)
		}
	}
}

func TestOrthogonalItemMeasuresAgainstTheRowsItLiesIn(t *testing.T) {
	// A box of the other writing mode contributes its width, which depends on
	// how many lines its text takes in the room along the rows. With four
	// rows of 25px in a 100px grid, each Ahem word is on a line of its own
	// (CSS Grid 2 section 9, standalone axis), so the min-content grid is 100px
	// wide, also when the subgrids pass the rows down.
	for _, inner := range []string{
		`<div style="display:grid;grid-template-columns:subgrid;height:100px;grid-template-rows:repeat(4,1fr)"><div style="writing-mode:vertical-lr">X X X X</div></div>`,
		`<div style="display:grid;grid-template-columns:subgrid;height:100px;grid-template-rows:repeat(4,1fr)">` +
			`<div style="display:grid;grid-template-columns:subgrid;grid-template-rows:subgrid"><div style="writing-mode:vertical-lr">X X X X</div></div></div>`,
		`<div style="display:grid;grid-template-columns:subgrid;height:100px;grid-template-rows:100px">` +
			`<div style="display:grid;grid-template-columns:subgrid;grid-template-rows:repeat(4,1fr)"><div style="writing-mode:vertical-lr">X X X X</div></div></div>`,
	} {
		p := newTestPage(t, `<style>body{margin:0;font:25px/1 Ahem}</style><div id=g style="display:grid;width:min-content">`+inner+`</div>`, 800, 600)
		if r := rectOf(t, p, "g"); !near(r.W, 100) {
			t.Errorf("grid width = %v, want 100 for %s", r.W, inner)
		}
	}
}

func TestOrthogonalItemWrapsToRowsSizedFromItsContent(t *testing.T) {
	// The row is fit-content(40px) of an item whose inline axis runs down the
	// page, so its text is 42px long and wraps in 40px. The column is sized
	// again once the row is known, and fits the two lines (CSS Grid 2 section
	// 12.7; Writing Modes 4 section 7.3.1).
	p := gridPage(t, `<div style="display:grid;width:40px;height:100px;justify-content:start;align-content:start;grid-template-rows:fit-content(40px)">`+
		`<div id=i style="writing-mode:vertical-lr;font:10px/1 monospace;padding-left:2px">XXX XXX</div></div>`, 800)
	wantRect(t, p, "i", 0, 0, 22, 40)
}

func TestJustifyBaselineAlignsOrthogonalItemsByTheirAlphabeticBaseline(t *testing.T) {
	// Along the row axis of a horizontal grid the items of a column line up
	// on the alphabetic baseline of their first lines, which vertical text
	// keeps at the descent from the side a left-to-right line starts at. The
	// 10px line puts it 2px in and the 20px line 4px in: the first item moves
	// 2px right, and its column grows to hold it (CSS Box Alignment 3 section
	// 9; CSS Grid 2 section 6.6; a grid's baseline type follows its own mode).
	p := gridPage(t, `<div style="display:grid;width:100px;grid-auto-rows:50px;justify-items:baseline;justify-content:start;font:10px/1 Ahem">`+
		`<div id=a style="writing-mode:vertical-lr;grid-row:1;grid-column:1">XX XXXX XX</div>`+
		`<div id=b style="writing-mode:vertical-lr;grid-row:2;grid-column:1;font-size:20px">X</div>`+
		`<div id=c style="writing-mode:vertical-lr;grid-row:1;grid-column:2">XX X</div></div>`, 800)
	wantRect(t, p, "a", 2, 0, 30, 50)
	wantRect(t, p, "b", 0, 50, 20, 50)
	wantRect(t, p, "c", 32, 0, 10, 50)
}

func TestJustifyBaselineAlignsLeftwardBlocksFromTheRight(t *testing.T) {
	// The first baseline of a box whose blocks stack leftward is measured from
	// its right side, where the ascent lies, and the group lies against the
	// right of the column.
	p := gridPage(t, `<div style="display:grid;width:100px;grid-auto-rows:50px;justify-items:baseline;justify-content:start;font:10px/1 Ahem">`+
		`<div id=a style="writing-mode:vertical-rl;grid-row:1">XX XXXX XX</div>`+
		`<div id=b style="writing-mode:vertical-rl;grid-row:2;font-size:20px">X</div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 30, 50)
	wantRect(t, p, "b", 18, 50, 20, 50)
}

// An item of the other writing mode whose own align-content is a baseline
// keeps the width of its area while its content lines up with the other
// items of the column, and the column grows to hold the farthest baseline.
func TestContentBaselineAlignsOrthogonalItemsAlongTheColumn(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:100px;grid-auto-rows:50px;justify-content:start;font:10px/1 Ahem">`+
		`<div id=a style="writing-mode:vertical-rl;align-content:baseline;grid-row:1">XX XXXX XX</div>`+
		`<div id=b style="writing-mode:vertical-rl;align-content:baseline;grid-row:2;font-size:20px">X</div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 38, 50)
	wantRect(t, p, "b", 0, 50, 38, 50)
}
