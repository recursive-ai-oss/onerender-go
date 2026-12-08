package onerender

import "testing"

// An image that cannot be shown, with no alt attribute, keeps the box its
// width and height attributes give, and a width in percent with an automatic
// height follows their ratio (HTML Standard section 15.4.3).
func TestBrokenImageKeepsAttributeRatio(t *testing.T) {
	p := gridPage(t, `<div style="width:400px"><img id=i width="400" height="200" style="width:100%;height:auto;display:block"></div>`, 800)
	wantRect(t, p, "i", 0, 0, 400, 200)
}

// An item that spans several tracks, one of them flexible, has an automatic
// minimum size of zero, so a tall child does not grow the tracks (CSS Grid 2
// section 6.6).
func TestGridSpanOverFlexibleTrackHasZeroAutoMinimum(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;grid-template-rows:repeat(4,1fr);height:100px;width:100px">`+
		`<div id=a style="grid-row:1/span 2;width:100px"><div style="height:500px"></div></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 100, 50)
}

// The width of a grid lanes container whose lanes run down the page counts
// the rows an auto-fill repeat makes from the container's own maximum height.
func TestLanesAutoFillRowsUseMaxHeightWhenMeasuringWidth(t *testing.T) {
	p := gridPage(t, `<div id=l style="display:inline-grid-lanes;grid-template-rows:repeat(auto-fill,20px);max-height:50px;flow-tolerance:0">`+
		`<div style="width:30px"></div><div style="width:30px"></div><div style="width:30px"></div></div>`, 800)
	// Two rows fit, so three 30px items make two lanes of the item widths.
	wantRect(t, p, "l", 0, 0, 60, 40)
}
