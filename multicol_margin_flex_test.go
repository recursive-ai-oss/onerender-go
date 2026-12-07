package onerender

import "testing"

// Items with vertical margins in a wrapping row flex container break on their
// own: a margin that meets a column end is truncated and the item starts the
// next column, and a forced break before an item starts a column for it
// (CSS Fragmentation 3 sections 3.1 and 5.2; CSS Flexbox 1 section 12).
func TestMulticolRowFlexItemsWithMarginsBreakIndividually(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:5;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div style="display:flex;flex-wrap:wrap"><div style="width:10px;margin-top:50px;height:100px"></div>`+
		`<div style="width:10px;margin-top:100px;height:50px;break-after:avoid"></div>`+
		`<div id=c style="width:10px;margin-top:50px;height:250px"></div>`+
		`<div id=d style="width:10px;margin-top:100px;height:200px;break-before:column"></div></div></div>`, 600, 600)
	wantPieces(t, p, "d", [][]colPiece{nil, nil, nil, {{0, 100}}, {{0, 100}}})
}
