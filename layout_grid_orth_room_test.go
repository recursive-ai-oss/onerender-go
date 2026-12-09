package onerender

import "testing"

// A grid whose height the style sheet fixes gives its one automatic row that
// height, so a box of another writing mode in it is measured against it: two
// 100px-tall inline blocks wrap into two columns, and the grid's minimum
// width is 100px, which a flex container then respects.
func TestGridOrthogonalChildMeasuredAgainstDefiniteHeight(t *testing.T) {
	p := gridPage(t, `<div style="display:flex;width:100px;overflow:hidden">`+
		`<div id=g style="display:grid;height:100px"><div style="writing-mode:vertical-rl;line-height:0">`+
		`<span style="display:inline-block;width:50px;height:100px"></span>`+
		`<span style="display:inline-block;width:50px;height:100px"></span></div></div>`+
		`<div id=t>text</div></div>`, 800)
	wantRect(t, p, "g", 0, 0, 100, 100)
	if r := rectOf(t, p, "t"); r.X < 100-0.01 {
		t.Errorf("text box starts at %v, want 100", r.X)
	}
}
