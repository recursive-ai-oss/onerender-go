package onerender

import (
	"fmt"
	"testing"
)

// The gap above an item that a column break leaves only the start of carries
// no rule when the first line of the item does not fit in the column: the item
// has nothing there for the gap to separate it from (observed in browsers).
// An item with no text, or a line that fits, keeps its gap.
func TestFlexGapNeedsFirstLineOfNextItemToFit(t *testing.T) {
	page := func(colH int, text string) *Page {
		return newTestPage(t, fmt.Sprintf(`<body style="margin:0"><div style="columns:3;height:%dpx;column-width:110px;width:330px">
<div style="border:2px solid gray;display:flex;column-gap:10px;row-gap:10px;width:110px;flex-wrap:wrap;height:110px;flex-direction:column;column-rule:10px solid blue;row-rule:10px solid gold;row-rule-break:intersection;row-rule-inset:0">
<div style="width:50px;height:25px"></div><div style="width:50px;height:50px">%s</div><div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div>
</div></div></body>`, colH, text), 400, 300)
	}
	hasFirst := func(p *Page) bool {
		for _, r := range listRects(t, p, 1, 215.0/255, 0) {
			if r == "2,27,50,10" {
				return true
			}
		}
		return false
	}
	if hasFirst(page(47, "Two")) {
		t.Error("gap above an item whose first line does not fit in the column has a rule")
	}
	if !hasFirst(page(57, "Two")) {
		t.Error("gap above an item whose first line fits has no rule")
	}
	if !hasFirst(page(40, "")) {
		t.Error("gap above an item with no text has no rule")
	}
}

// A forced break pushes the rows of a grid on, so a piece of the grid ends at
// its fragmentainer with the rest of the rows hanging below. The decorations
// stop at the end of that fragmentainer and carry on in the next one (CSS Gap
// Decorations 1 section 3; CSS Fragmentation 3 section 5.2), where the rest
// of the grid is drawn although no piece of the grid has height there.
func TestGapRulesCarryOnWhereForcedBreakPushedRows(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="columns:2;column-fill:auto;width:280px;height:72px;column-gap:0">
<div style="display:grid;grid-template-columns:repeat(5,1fr);grid-template-rows:repeat(5,1fr);gap:10px;height:140px;column-rule:skyblue solid 10px;row-rule:cornflowerblue solid 10px;column-rule-break:none;row-rule-break:none">
<i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i>
<div style="display:grid;grid-template-columns:subgrid;grid-template-rows:subgrid;grid-column:2/-2;grid-row:2/-2;break-before:column"><i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i></div>
</div></div></body>`, 800, 600)
	col := listRects(t, p, 135.0/255, 206.0/255, 235.0/255)
	row := listRects(t, p, 100.0/255, 149.0/255, 237.0/255)
	want := []string{"20,0,10,72", "50,0,10,72", "80,0,10,72", "110,0,10,72",
		"160,0,10,72", "190,0,10,72", "220,0,10,72", "250,0,10,72",
		"300,0,10,38", "330,0,10,38", "360,0,10,38", "390,0,10,38"}
	if fmt.Sprint(col) != fmt.Sprint(want) {
		t.Errorf("column rules = %v, want %v", col, want)
	}
	if want := "[140,20,140,10 140,50,140,10 280,8,140,10]"; fmt.Sprint(row) != want {
		t.Errorf("row rules = %v, want %v", row, want)
	}
}
