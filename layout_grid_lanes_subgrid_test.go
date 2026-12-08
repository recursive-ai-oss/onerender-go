package onerender

import "testing"

// A grid lanes container that is a subgrid shares the tracks of the lanes
// container it sits in, so its auto-placed items fall into different lanes.
func TestLanesSubgridInLanesSharesTracks(t *testing.T) {
	for _, axis := range []string{"column", "row"} {
		tpl, place, a, b := "grid-template-columns", "grid-column", "height:10px", "height:10px"
		if axis == "row" {
			tpl, place = "grid-template-rows", "grid-row"
			a, b = "width:10px", "width:10px"
		}
		p := gridPage(t, `<div style="display:grid-lanes;`+tpl+`:50px 80px 40px;gap:4px;width:300px;height:300px">`+
			`<div style="`+place+`:2/span 2;display:grid-lanes;`+tpl+`:subgrid;gap:4px">`+
			`<div id=a style="`+a+`"></div><div id=b style="`+b+`"></div></div></div>`, 800)
		if axis == "column" {
			// The first item takes the first lane of the subgrid, the second
			// the next one.
			wantRect(t, p, "a", 54, 0, 80, 10)
			wantRect(t, p, "b", 138, 0, 40, 10)
		} else {
			wantRect(t, p, "a", 0, 54, 10, 80)
			wantRect(t, p, "b", 0, 138, 10, 40)
		}
	}
}

// Lines outside a lanes subgrid put an item in the nearest track it shares
// rather than in an implicit one.
func TestLanesSubgridClampsLines(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;grid-template-columns:40px 60px 100px 40px;gap:4px;width:300px">`+
		`<div style="grid-column:2/span 2;display:grid-lanes;grid-template-columns:subgrid;gap:4px">`+
		`<div id=a style="height:10px;grid-column:3"></div><div id=b style="height:10px;grid-column:-5"></div></div></div>`, 800)
	wantRect(t, p, "a", 108, 0, 100, 10)
	wantRect(t, p, "b", 44, 0, 60, 10)
}

// A width that comes from text is rounded up to 1/64 px in a row of items
// stacked along the inline axis of a lanes container.
func TestLanesStackedAutoWidthRoundsUp(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;grid-template-rows:20px;gap:10px;width:300px">`+
		`<div id=a style="font:16px/1 monospace">A</div><div id=b>B</div></div>`, 800)
	r := rectOf(t, p, "a")
	if r.W*64 != float64(int64(r.W*64)) {
		t.Errorf("width %v is not a multiple of 1/64", r.W)
	}
}
