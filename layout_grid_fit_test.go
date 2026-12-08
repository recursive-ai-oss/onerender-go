package onerender

import "testing"

// A fit-content() track is not grown past its limit by an item that spans it
// and a track of a fixed size.
func TestGridFitContentLimitHoldsForSpanningItem(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:100px;justify-content:start;grid-template-columns:fit-content(20px) 50%;column-gap:5px;font:10px/1 Ahem">`+
		`<div style="grid-column:2;grid-row:1">XXXXX</div><div id=a style="grid-column:1/-1;grid-row:2">XXX XX XXX</div></div>`, 800)
	// The item spans both columns: 20 + 5 + 50.
	wantRect(t, p, "a", 0, 10, 75, 20)
}
