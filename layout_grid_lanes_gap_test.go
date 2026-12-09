package onerender

import "testing"

// A nested auto-placed subgrid asks its outermost tracks for the edge space
// plus half the gap that faces the sibling track inside it: the start track
// needs 10+50 and the end track 20+25+50, and every track of the container
// takes the larger, 95px.
func TestLanesNestedSubgridEdgeTrackFacesInnerGap(t *testing.T) {
	p := gridPage(t, `<div id=g style="display:inline-grid-lanes;grid-template-columns:auto auto auto auto;border:1px solid">`+
		`<div style="display:grid;grid-template-columns:subgrid;min-height:30px;margin-left:10px;column-gap:50px;grid-column:span 3">`+
		`<div style="display:grid;grid-template-columns:subgrid;margin-right:20px;column-gap:100px;grid-column:span 2"></div></div></div>`, 800)
	wantRect(t, p, "g", 0, 0, 382, 32)
}
