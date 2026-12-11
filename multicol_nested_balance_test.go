package onerender

import "testing"

// A balanced container nested in the columns of a column-fill: auto container
// is limited by the space its outer column has left, and a forced break in a
// box that overflows its fixed height does not push what follows the box
// (CSS Multi-column 1 section 7; CSS Fragmentation 3 section 4.1).
func TestMulticolNestedBalanceForcedBreakInOverflow(t *testing.T) {
	p := regressPage(t, `<div id=o style="columns:2; gap:0; column-fill:auto; width:80px; border-right:20px solid green; height:100px; background:red;">`+
		`<div id=n style="columns:2; gap:0;">`+
		`<div id=a style="height:40px; background:green;"></div>`+
		`<div id=b style="height:10px; background:red;">`+
		`<div id=c style="margin-left:auto; width:50%; height:180px; background:green;">`+
		`<div id=d style="height:10px; width:100%; margin-left:-100%; background:green;"></div></div>`+
		`<div id=e style="break-before:column; height:10px; background:red;"></div></div>`+
		`<div id=f style="width:50%; height:250px;">`+
		`<div id=g style="height:170px; background:green;"></div>`+
		`<div id=h style="width:200%; height:80px; background:green;"></div></div>`+
		`<div id=i style="height:100px; background:green;"></div></div></div>`, 400, 300)
	// Four inner columns of 100px fill the two outer columns exactly.
	wantPieces(t, p, "h", [][]colPiece{{}, {{20, 80}}})
	wantPieces(t, p, "i", [][]colPiece{{}, {{0, 100}}})
}
