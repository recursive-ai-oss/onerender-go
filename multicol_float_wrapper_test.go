package onerender

import "testing"

// A float that hangs out of a wrapper block, below the point where a full
// column ends, starts the next column like one that is a child of the
// container (CSS Fragmentation 3 section 3.2).
func TestMulticolFloatInWrapperAfterFullColumnStartsNextColumn(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:50px">`+
		`<div><div style="height:50px"></div><div id=f style="float:left;width:20px;height:50px"></div></div></div>`, 600, 600)
	wantPieces(t, p, "f", [][]colPiece{nil, {{0, 50}}})
}
