package onerender

import "testing"

// An avoid on the start of one item of a flex line keeps the whole line from
// being broken away from the line before it, so balanced columns grow to hold
// both lines rather than cut through the second one (CSS Fragmentation 3
// section 3.1; CSS Flexbox 1 section 12).
func TestBalancedColumnsKeepFlexLineWithAvoidItem(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`#f{display:flex;flex-wrap:wrap}#f>div{width:50px}</style>`+
		`<div id=m style="width:100px;columns:2;column-gap:0"><div id=f>`+
		`<div style="height:25px"></div><div style="height:50px"></div>`+
		`<div style="height:5px;width:25px"></div><div style="height:25px;width:25px;break-before:avoid"></div>`+
		`<div style="height:50px"></div></div></div>`, 400, 300)
	r, _ := p.BoundingClientRect(byID(t, p, "m"))
	if !near(r.H, 100) {
		t.Errorf("balanced columns are %v tall, want 100", r.H)
	}
}

// A break value on the first child of a table cell, here inside the anonymous
// row a table wraps its block children in, applies before the table (CSS
// Fragmentation 3 section 3.1), so an avoid there pulls the grid row above it
// into the next column too.
func TestAvoidInsideTableMovesGridRowWithIt(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="width:100px;columns:2;column-gap:0;column-fill:auto;height:150px">`+
		`<div style="display:grid"><div style="height:100px"></div>`+
		`<div id=b><div style="contain:size;height:40px"></div></div>`+
		`<div><div style="display:table;width:100%"><div style="break-before:avoid;contain:size;height:60px"></div></div></div>`+
		`</div></div>`, 400, 300)
	wantPieces(t, p, "b", [][]colPiece{nil, {{0, 40}}})
}

// A box a grid container aligns to its end sits at the end of the whole
// container, which can lie in a later column (CSS Grid 2 section 9.4).
func TestGridAbsEndAlignedLandsInLastColumn(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="position:relative;columns:4;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div style="display:grid;height:400px;align-items:end">`+
		`<div id=a style="position:absolute;width:25px;height:100px"></div>`+
		`<div style="height:100px"></div><div style="height:100px"></div>`+
		`<div style="height:100px"></div><div style="height:100px"></div></div></div>`, 400, 300)
	r, _ := p.BoundingClientRect(byID(t, p, "a"))
	if !near(r.X, 75) || !near(r.Y, 0) {
		t.Errorf("box at (%v, %v), want the fourth column (75, 0)", r.X, r.Y)
	}
}

// A column flex container with a set height carries on through the columns
// the space between its items spans, and an item that holds nothing but its
// own size breaks across a column end like an empty box (CSS Flexbox 1
// section 12; CSS Fragmentation 3 section 4.1).
func TestColumnFlexSpaceBetweenItemsSpansColumns(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:4;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div style="height:50px"></div>`+
		`<div id=fx style="display:flex;flex-direction:column;height:280px;justify-content:space-between;border:5px solid">`+
		`<div style="contain:size;width:15px;height:40px"></div><div style="contain:size;width:15px;height:40px"></div></div>`+
		`<div style="height:60px"></div></div>`, 400, 300)
	wantPieces(t, p, "fx", [][]colPiece{{{50, 50}}, {{0, 100}}, {{0, 100}}, {{0, 40}}})
}
