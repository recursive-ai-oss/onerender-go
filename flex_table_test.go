package onerender

import "testing"

// A height a flex container gives a table item is the height of the wrapper
// box, so the captions come out of it; the table's own height still sizes the
// grid with the captions on top (CSS Tables 3 section 3.1; observed in
// browsers).
func TestFlexTableItemHeightIncludesCaptions(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;flex-direction:column;width:100px;height:100px"><table id=a style="border-spacing:0;flex-grow:1">`+
		`<caption style="height:10px"></caption><caption style="height:20px;caption-side:bottom"></caption><td></td></table></div>`+
		`<div id=f style="display:flex;flex-direction:column;width:100px"><div id=b style="display:table;height:80px">`+
		`<div style="display:table-caption"><div style="float:left;height:10px;width:75px"></div><div style="float:left;height:10px;width:75px"></div></div>`+
		`<div style="display:table-cell"><div style="height:10px;width:10px"></div></div></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 100, 100)
	wantRect(t, p, "b", 0, 100, 100, 100)
	wantRect(t, p, "f", 0, 100, 100, 100)
}

// A table item does not shrink below what its content needs, whatever minimum
// size the style gives it (CSS Tables 3 section 3.1; observed in browsers).
func TestFlexTableItemKeepsContentSize(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;flex-direction:column;height:0;width:100px"><div id=a style="display:table;height:0;width:100px"><div style="display:table-cell"><div style="height:50px"></div></div></div><div id=b style="flex:0 0 50px"></div></div>`+
		`<div style="display:flex;width:100px"><div id=c style="display:table;min-width:50px"><div style="display:table-cell"><div style="width:100px;height:10px"></div></div></div><div id=d style="flex-basis:100px;min-width:0"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 100, 50)
	wantRect(t, p, "b", 0, 50, 100, 50)
	wantRect(t, p, "c", 0, 0, 100, 10)
	wantRect(t, p, "d", 100, 0, 0, 10)
}

// A flex basis on a table in a column container sizes its grid, with the
// captions on top, and a table shrinks no narrower than its min-content width
// whatever min-width it has (CSS Tables 3 section 3.1; observed in browsers).
func TestFlexTableItemBasisSizesGridAndMinContentHolds(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;flex-direction:column"><div id=a style="display:table;border:10px solid;width:80px;flex:0 0 50px"><div style="display:table-caption;height:10px;border:10px solid"></div></div></div>`+
		`<div style="display:flex;width:50px"><table id=b style="border-spacing:0;border:10px solid;min-width:0"><tr><td style="padding:0"><div style="width:100px;height:20px"></div></td></tr></table></div>`, 800)
	wantRect(t, p, "a", 0, 0, 100, 100)
	wantRect(t, p, "b", 0, 100, 120, 40)
}
