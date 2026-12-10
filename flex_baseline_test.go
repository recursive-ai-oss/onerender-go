package onerender

import "testing"

// A baseline outside the item border box makes one distance negative, and
// the line is still the sum of the largest of each (observed in browsers).
func TestFlexBaselineOutsideItemKeepsLineHeight(t *testing.T) {
	p := flexPage(t, `<div id=f style="display:flex;width:100px;align-items:baseline"><div id=a style="height:100px;min-width:100px"><div style="margin-top:200px">baseline</div></div></div>`, 800)
	wantRect(t, p, "f", 0, 0, 100, 100)
	wantRect(t, p, "a", 0, 0, 100, 100)
}
