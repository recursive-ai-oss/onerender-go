package onerender

import "testing"

// The room above a row flex item that its alignment pushed down is free to
// cut, so the item starts the next column (CSS Flexbox 1 section 12).
func TestMulticolRowFlexItemAlignedPastColumnEnd(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="width:100px;height:100px;columns:2;column-fill:auto;column-gap:0">`+
		`<div style="display:flex;height:200px;align-items:flex-end"><div id=i style="width:50px;height:100px;flex:none"></div></div></div>`, 600, 600)
	wantPieces(t, p, "i", [][]colPiece{{}, {{0, 100}}})
}

// Room beside a box that cannot break is no place to cut: the cut falls
// between the two boxes of the second item instead.
func TestMulticolFlexRoomBesideMonolithNotCut(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="width:100px;columns:2;column-gap:0">`+
		`<div style="display:flex"><div style="width:25px"></div><div style="width:25px">`+
		`<div style="contain:size;width:10px;height:70px"></div><div id=b style="contain:size;width:10px;height:100px"></div></div></div></div>`, 600, 600)
	wantPieces(t, p, "b", [][]colPiece{{}, {{0, 100}}})
}

// A box placed at the end of a flex container stays at the end of the
// container's pieces in the columns, not at the offset it has in the strip.
func TestMulticolAbsAtFlexEnd(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`#flex{display:flex;position:relative;align-items:flex-end;width:50px}#flex>div{width:50px;flex:none}</style>`+
		`<div style="width:100px;height:100px;columns:2;column-fill:auto;column-gap:0"><div style="height:40px"></div><div id=flex>`+
		`<div id=abs style="position:absolute;height:100px"></div><div><div style="contain:size;height:40px"></div><div style="contain:size;height:100px"></div></div></div></div>`, 600, 600)
	wantPieces(t, p, "abs", [][]colPiece{{}, {{0, 100}}})
}
