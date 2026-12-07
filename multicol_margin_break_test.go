package onerender

import "testing"

// A margin that meets the end of a column is truncated: the block it
// belongs to starts the next column (CSS Fragmentation 3 section 5.2), even
// when the block above holds overflow that carries on there.
func TestMulticolMarginTruncatedAtBreak(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div style="height:70px"><div style="height:150px"></div></div>`+
		`<div id=b style="margin-top:60px;height:40px"></div></div>`, 600, 600)
	wantPieces(t, p, "b", [][]colPiece{nil, {{0, 40}}})
}
