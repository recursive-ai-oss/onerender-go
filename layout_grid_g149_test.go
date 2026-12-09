package onerender

import "testing"

// A subgrid that a grid lanes container places itself takes no line names
// from the container, so a line a name would have found is not there and the
// item spans the whole subgrid (CSS Grid 3 section 6.5).
func TestLanesAutoPlacedSubgridInheritsNoLineNames(t *testing.T) {
	p := gridPage(t, `<div style="display:inline-grid-lanes;grid-template-columns:repeat(10,10px) repeat(10,[a] 10px) [a];padding:20px 10px">`+
		`<div style="display:grid;grid:50px / subgrid;grid-column:auto / span 10"><x id=x style="display:block;grid-column:span a / a 8"></x></div></div>`, 800)
	wantRect(t, p, "x", 10, 20, 100, 50)
}

// An empty inline-block in a vertical-lr line with a strut of some height
// is centred on the line, so the line is as wide as the box.
func TestVerticalLrEmptyInlineBlockLineIsAsWideAsBox(t *testing.T) {
	p := gridPage(t, `<div id=i style="writing-mode:vertical-lr;height:100px"><span style="display:inline-block;inline-size:100px;block-size:50px"></span><span style="display:inline-block;inline-size:100px;block-size:50px"></span></div>`, 800)
	wantRect(t, p, "i", 0, 0, 100, 100)
}
