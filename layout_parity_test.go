package onerender

import "testing"

// Clearance is measured from the position the box would have with the top
// margins of its first children collapsed into its own; when it applies, the
// box and that child both sit at the float's bottom (CSS 2.2 sections 8.3.1
// and 9.5.2, observed in browsers).
func TestClearanceCountsCollapsedChildMargins(t *testing.T) {
	p := regressPage(t, `<div id=o style="width:200px;height:200px"><div id=f style="float:left;width:200px;height:100px"></div>`+
		`<div id=c style="clear:left;margin-top:100px"><div id=k style="height:100px;margin-top:-1000px"></div></div></div>`, 400, 400)
	wantRect(t, p, "f", 0, 0, 200, 100)
	wantRect(t, p, "c", 0, 100, 200, 100)
	wantRect(t, p, "k", 0, 100, 200, 100)
}

func TestClearanceForcedByNestedNegativeMargin(t *testing.T) {
	p := regressPage(t, `<div style="overflow:hidden;width:100px"><div style="float:left;height:50px;width:50px"></div><div style="height:40px"></div>`+
		`<div id=c style="margin-top:15px;clear:both"><div id=k style="margin-top:-10px;height:30px"></div></div></div>`, 400, 400)
	wantRect(t, p, "c", 0, 50, 100, 30)
	wantRect(t, p, "k", 0, 50, 100, 30)
}
