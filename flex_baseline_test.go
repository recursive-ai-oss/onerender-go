package onerender

import "testing"

// A baseline outside the item's border box counts as lying on its nearest
// edge, so the line is no taller than the item (observed in browsers).
func TestFlexBaselineOutsideItemIsClamped(t *testing.T) {
	p := flexPage(t, `<div id=f style="display:flex;width:100px;align-items:baseline"><div id=a style="height:100px;min-width:100px"><div style="margin-top:200px">baseline</div></div></div>`, 800)
	wantRect(t, p, "f", 0, 0, 100, 100)
	wantRect(t, p, "a", 0, 0, 100, 100)
}
