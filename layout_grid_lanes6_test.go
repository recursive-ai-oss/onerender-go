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
	wantRect(t, p, "c", 0, 30, 17.015625, 20)
}

// The last baseline of a grid lanes container comes from the item placed last
// in the last lane; when that item has no baseline of its own the nearest
// earlier lane's last item with one gives it (CSS Grid 3 section 6.5, as
// browsers resolve it).
func TestLanesLastBaselineSkipsItemsWithoutOne(t *testing.T) {
	p := gridPage(t, `<div style="display:flex;align-items:last baseline;font:10px/10px monospace;width:600px">`+
		`<div id=r>Ref</div>`+
		`<div style="display:grid-lanes;grid-template-columns:repeat(2,100px)">`+
		`<div style="grid-column:1;height:20px">a</div>`+
		`<div style="grid-column:2;height:40px"></div>`+
		`</div></div>`, 800)
	// The text of the first item is the baseline, so the reference text sits at
	// the top; the empty item would have put it by the bottom edge.
	wantRect(t, p, "r", 0, 0, 18.015625, 10)
}

// A box stretched into a grid lanes track of no width keeps its natural height
// along the stacking axis instead of following its ratio down to nothing.
func TestLanesStretchedImageKeepsNaturalHeight(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;grid-template-columns:0px;width:50px">`+
		`<img id=c src="`+svgHeightVB+`" style="align-self:stretch;justify-self:stretch"></div>`, 800)
	wantRect(t, p, "c", 0, 0, 0, 30)
}
