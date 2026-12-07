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

// A spanner inside a box that contains fixed boxes (a transform) is not a
// spanner: the box stays in the columns (CSS Multi-column 2 section 6.1).
func TestMulticolSpannerInsideTransformStaysInColumns(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div style="transform:scale(1)"><div id=s style="column-span:all;width:50px;height:200px"></div></div></div>`, 600, 600)
	wantPieces(t, p, "s", [][]colPiece{{{0, 100}}, {{0, 100}}})
}

// What hangs out above a segment of no height after a spanner is kept.
func TestMulticolZeroHeightSegmentKeepsOverflow(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-gap:0;width:100px">`+
		`<div style="height:100px"></div><div style="column-span:all;height:50px"></div>`+
		`<div style="display:flow-root;height:0"><div id=g style="width:100px;height:100px;margin-top:-100px"></div></div></div>`, 600, 600)
	if got := columnPieces(t, p, "g"); len(got) == 0 {
		t.Fatal("the box hanging above the empty segment is gone")
	}
	found := false
	for _, c := range columnPieces(t, p, "g") {
		for _, pc := range c {
			found = found || pc.h == 100
		}
	}
	if !found {
		t.Error("no 100px piece of the overflowing box")
	}
}

// The margins of two spanners with nothing between them collapse; a segment
// between them, even an empty box, keeps them apart (CSS Multi-column 1
// section 6.1).
func TestMulticolSpannerMargins(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div id=m style="columns:3;width:300px"><div>`+
		`<div style="column-span:all;height:10px;margin-bottom:50px"></div>`+
		`<div style="column-span:all;height:10px;margin-top:80px"></div></div></div>`+
		`<div id=n style="columns:3;width:300px"><div style="column-span:all;height:10px;margin-bottom:50px"></div>`+
		`<div style="background:#000"><div style="column-span:all;height:10px;margin-top:80px"></div></div></div>`, 600, 600)
	if h := rectOf(t, p, "m").H; h != 100 {
		t.Errorf("adjacent spanners: height %v, want 100", h)
	}
	if h := rectOf(t, p, "n").H; h != 150 {
		t.Errorf("spanners with a box between them: height %v, want 150", h)
	}
}

// A relative offset applies after the box has been cut into columns: each
// piece moves, and the box still fills both columns.
func TestMulticolRelativeOffsetAfterFragmentation(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div id=r style="position:relative;top:50px;height:200px"><div id=a style="position:absolute;top:0;left:0;width:100%;height:200px"></div></div></div>`, 600, 600)
	wantPieces(t, p, "r", [][]colPiece{{{50, 100}}, {{50, 100}}})
	wantPieces(t, p, "a", [][]colPiece{{{50, 100}}, {{50, 100}}})
}

// An absolutely positioned box that starts above the first column is not cut
// at that column's top.
func TestMulticolAbsAboveFirstColumn(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div style="position:relative;top:25px;height:75px"><div id=a style="position:absolute;top:-25px;width:100%;height:100px"></div></div></div>`, 600, 600)
	wantPieces(t, p, "a", [][]colPiece{{{0, 100}}})
}

// A column does not break between the last line and the bottom padding of
// its box: the last line moves on with the padding.
func TestMulticolNoBreakBeforeBottomPadding(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px;orphans:1;widows:1">`+
		`<div id=b style="padding-bottom:70px"><div style="height:30px"></div><div style="height:30px"></div><div id=l style="height:30px"></div></div></div>`, 600, 600)
	wantPieces(t, p, "l", [][]colPiece{nil, {{0, 30}}})
}

// A break after an empty box at the very start of the columns still ends the
// first column; a break before the first box does not.
func TestMulticolForcedBreakAtStart(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:1;column-fill:auto;width:100px;height:100px">`+
		`<div style="break-after:column"></div><div id=a style="height:40px"></div></div>`, 600, 600)
	wantPieces(t, p, "a", [][]colPiece{nil, {{0, 40}}})
	p = newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:1;column-fill:auto;width:100px;height:100px">`+
		`<div id=b style="break-before:column;height:40px"></div></div>`, 600, 600)
	wantPieces(t, p, "b", [][]colPiece{{{0, 40}}})
}

// A forced break before a cell of the first row is a break before the table,
// and one after a cell of the last row a break after it (CSS Fragmentation 3
// section 3.1); the cells of a row make no break between them.
func TestMulticolTableCellBreakPropagates(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-fill:auto;column-gap:0;width:100px;height:200px"><div style="height:100px"></div>`+
		`<div id=t style="display:table;width:100%;height:100px"><div style="display:table-cell"></div><div style="display:table-cell;break-before:column"></div></div></div>`, 600, 600)
	got := columnPieces(t, p, "t")
	if len(got) != 2 || len(got[0]) != 0 || len(got[1]) != 1 {
		t.Errorf("table pieces per column = %v, want none in the first of two columns", got)
	}
}

// Balanced columns are no shorter than a box that asks not to be broken.
func TestMulticolBalanceKeepsAvoidInsideWhole(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div id=m style="columns:2;column-gap:0;width:100px"><div style="height:50px"><div style="height:100px"></div></div>`+
		`<div style="height:100px;break-inside:avoid"></div></div>`, 600, 600)
	if h := rectOf(t, p, "m").H; h != 100 {
		t.Errorf("balanced height %v, want 100", h)
	}
}

// With a wrapping column height, the content after a spanner starts on the
// next row the spanner has not reached into (CSS Multi-column 2 section 4).
func TestMulticolRowsSnapAfterSpanner(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-height:40px;column-wrap:wrap;column-gap:0;row-gap:20px;width:100px">`+
		`<div style="column-span:all;height:50px"></div><div id=a style="height:80px"></div></div>`, 600, 600)
	cols := columnPieces(t, p, "a")
	if len(cols) == 0 || len(cols[0]) == 0 {
		t.Fatalf("pieces = %v", cols)
	}
	if y := rectOf(t, p, "a").Y; y != 60 {
		t.Errorf("content starts at y=%v, want 60", y)
	}
}

// Balanced columns are no shorter than a float that cannot or should not be
// broken.
func TestMulticolBalanceKeepsFloatWhole(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div id=m style="columns:2;column-gap:0;width:100px"><div style="float:left;width:100%;height:100px;break-inside:avoid"></div></div>`, 600, 600)
	if h := rectOf(t, p, "m").H; h != 100 {
		t.Errorf("balanced height %v, want 100", h)
	}
}

// With column-fill: auto every column has the container's height, so a box
// that a forced break cuts still fills its column.
func TestMulticolFillAutoForcedBreakFillsColumn(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-gap:0;column-fill:auto;width:100px"><div id=w>`+
		`<div style="height:10px"></div><div style="break-before:column;height:60px"></div></div></div>`, 600, 600)
	wantPieces(t, p, "w", [][]colPiece{{{0, 60}}, {{0, 60}}})
}
