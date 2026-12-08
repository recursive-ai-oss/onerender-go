package onerender

import "testing"

// A negative end margin on an inline box does not make room: the box has to
// fit on the line before the margin pulls what follows closer (observed in
// browsers), while the width of the content still counts the margin.
func TestNegativeEndMarginDoesNotMakeRoomOnTheLine(t *testing.T) {
	// X, a space and X are 6px each; the margin makes the content 17px wide,
	// and the last X must still fit before the margin applies.
	p := gridPage(t, `<div id=a style="font:10px/10px monospace;width:17px">X <span style="margin-right:-1px">X</span></div>`+
		`<div id=b style="font:10px/10px monospace;width:19px">X <span style="margin-right:-1px">X</span></div>`+
		`<div id=c style="font:10px/10px monospace;width:max-content">X <span style="margin-right:-1px">X</span></div>`, 800)
	wantRect(t, p, "a", 0, 0, 17, 20)
	wantRect(t, p, "b", 0, 20, 19, 10)
	wantRect(t, p, "c", 0, 30, 17.003, 20)
}

// The last baseline of a grid lanes container comes from the item placed last
// in a lane that has a single-lane item with a baseline of its own, the lowest
// of those; an item spanning several lanes does not take part while a
// single-lane one does (CSS Grid 3 section 6.5, as browsers resolve it).
func TestLanesLastBaselineSkipsSpanningItems(t *testing.T) {
	p := gridPage(t, `<div style="display:flex;align-items:last baseline;font:10px/10px monospace;width:600px">`+
		`<div id=r>Ref</div>`+
		`<div style="display:grid-lanes;grid-template-columns:repeat(3,100px)">`+
		`<div style="grid-column:1/3;height:45px">1</div>`+
		`<div style="grid-column:3;height:30px">2</div>`+
		`<div style="grid-column:1/4;height:50px">3</div>`+
		`<div style="grid-column:1;height:20px">4</div>`+
		`<div style="grid-column:2/4;height:100px;display:flex;align-items:end">5</div>`+
		`</div></div>`, 800)
	// Item 4 starts at 95 and carries the baseline; item 5, which spans two
	// lanes and has its text at the bottom, would put the reference text at 187.
	wantRect(t, p, "r", 0, 95, 18, 10)
}

// A box stretched into a grid lanes track of no width keeps its natural height
// along the stacking axis instead of following its ratio down to nothing.
func TestLanesStretchedImageKeepsNaturalHeight(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;grid-template-columns:0px;width:50px">`+
		`<img id=c src="`+svgHeightVB+`" style="align-self:stretch;justify-self:stretch"></div>`, 800)
	wantRect(t, p, "c", 0, 0, 0, 30)
}
