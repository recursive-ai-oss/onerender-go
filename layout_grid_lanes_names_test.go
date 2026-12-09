package onerender

import "testing"

// A subgrid that a grid lanes container places itself takes no line names
// from the container, so a line a name would have found is not there and the
// item spans the whole subgrid (CSS Grid 3 section 6.5).
func TestLanesAutoPlacedSubgridInheritsNoLineNames(t *testing.T) {
	p := gridPage(t, `<div style="display:inline-grid-lanes;grid-template-columns:repeat(10,10px) repeat(10,[a] 10px) [a];padding:20px 10px">`+
		`<div style="display:grid;grid:50px / subgrid;grid-column:auto / span 10"><x id=x style="display:block;grid-column:span a / a 8"></x></div></div>`, 800)
	wantRect(t, p, "x", 10, 20, 100, 50)
}

// An empty inline-block in a vertical-lr line with a strut of some height
// is centred on the line, so the line is as wide as the box.
func TestVerticalLrEmptyInlineBlockLineIsAsWideAsBox(t *testing.T) {
	p := gridPage(t, `<div id=i style="writing-mode:vertical-lr;height:100px"><span style="display:inline-block;inline-size:100px;block-size:50px"></span><span style="display:inline-block;inline-size:100px;block-size:50px"></span></div>`, 800)
	wantRect(t, p, "i", 0, 0, 100, 100)
}

// The last baseline of a grid lanes container comes from the item that ends
// lowest, even when it spans every lane (CSS Grid 3 section 6.5).
func TestLanesLastBaselineFromLowestSpanningItem(t *testing.T) {
	p := gridPage(t, `<div style="display:flex;align-items:last baseline;font:16px/1 monospace"><div id=r>Ref</div>`+
		`<div id=g style="display:grid-lanes;grid-template-columns:repeat(2,50px);font:16px/1 monospace">`+
		`<div style="grid-column:1;height:20px">a</div><div style="grid-column:2;height:20px">b</div>`+
		`<div style="grid-column:1/3;height:40px">c</div></div></div>`, 800)
	wantRect(t, p, "g", 28.8046875, 0, 100, 60)
	wantRect(t, p, "r", 0, 20, 28.8046875, 16)
}

// A box of the other writing mode that is alone in its column with a
// justify-self baseline lies against the side its blocks start at, so
// leftward blocks sit on the right and rightward blocks on the left, whatever
// the direction of the container (CSS Box Alignment 3 section 9.3).
func TestJustifyBaselineAloneFallsBackToBlockStartSide(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:100px;grid-auto-rows:50px;direction:rtl;justify-items:baseline;font:10px/1 Ahem">`+
		`<div id=a style="writing-mode:vertical-rl">ab</div><div id=b style="writing-mode:vertical-lr">ab</div></div>`, 800)
	wantRect(t, p, "a", 90, 0, 10, 50)
	wantRect(t, p, "b", 0, 50, 10, 50)
}

// In lanes whose tracks are rows, a box of the other writing mode with an
// automatic width is as wide as its text needs when the lane's height does
// not limit it, so a line that does not fit the lane wraps past the box.
func TestRowLanesOrthogonalItemWidthIgnoresLaneHeight(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;grid-template-rows:100px;font:16px/1 Ahem">`+
		`<div id=a style="writing-mode:vertical-rl">This is some text</div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 16, 100)
}

// After an item that spans every lane, the items that start together form a
// row, and the last baseline comes from the first of them, not from the item
// in the last lane (CSS Grid 3 section 6.5).
func TestLanesLastBaselineFromFirstItemOfLastRow(t *testing.T) {
	p := gridPage(t, `<div style="display:flex;align-items:last baseline;font:16px/1 monospace"><div id=r>Ref</div>`+
		`<div style="display:grid-lanes;grid-template-columns:repeat(2,50px);font:16px/1 monospace">`+
		`<div style="grid-column:1/3;height:20px">s</div><div style="grid-column:1;height:20px">a</div><div style="grid-column:2;height:40px;padding-top:10px">b</div></div></div>`, 800)
	wantRect(t, p, "r", 0, 20, 28.8046875, 16)
}

// In a vertical grid, a box of the other writing mode that shares a first
// baseline hangs on the baseline by its end margin edge, and the text of a
// box of the grid's own mode sits on its alphabetic baseline there (sideways
// text), so the two line up (CSS Box Alignment 3 section 9).
func TestVerticalGridBaselineGroupWithOrthogonalBox(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;writing-mode:vertical-lr;text-orientation:sideways;grid-template-rows:150px;grid-template-columns:60px 75px;align-items:baseline;justify-items:start;align-content:start;font:24px/1 Ahem">`+
		`<div id=a style="margin:10px 6px 4px 12px">E</div>`+
		`<div id=b style="writing-mode:horizontal-tb;margin:10px 6px 4px 12px">E</div></div>`, 800)
	wantRect(t, p, "a", 25.2, 10, 24, 24)
	wantRect(t, p, "b", 0, 70, 24, 24)
}
