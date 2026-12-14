package onerender

import "testing"

// The overflow of an absolutely positioned box carries on in the columns that
// follow, overflow columns included (CSS Fragmentation 3 section 4.1).
func TestMulticolAbsOverflowCarriesOn(t *testing.T) {
	p := regressPage(t, `<div style="width:50px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="position:relative;width:30px"><div style="position:absolute;top:0;width:5px;height:10px">`+
		`<div id=o style="width:25px;height:400px"></div></div></div>`+
		`<div style="width:20px;height:140px"></div></div>`, 400, 300)
	wantPieces(t, p, "o", [][]colPiece{{{0, 100}}, {{0, 100}}, {{0, 100}}, {{0, 100}}})
}

// Spanners of a multi-column container inside a column break across the outer
// columns like blocks do (CSS Multi-column 1 section 8).
func TestMulticolNestedSpannersBreakAcrossOuterColumns(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="columns:2;column-gap:0"><div id=a style="column-span:all;height:60px"></div>`+
		`<div id=b style="column-span:all;height:60px"></div><div id=c style="column-span:all;height:80px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "a", [][]colPiece{{{0, 60}}, {}})
	wantPieces(t, p, "b", [][]colPiece{{{60, 40}}, {{0, 20}}})
	wantPieces(t, p, "c", [][]colPiece{{}, {{20, 80}}})
}

// A nested container whose content cannot break and does not fit what its
// outer column has left starts the next outer column, where it fits.
func TestMulticolNestedUnbreakableStartsNextColumn(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;columns:2;column-gap:0;column-fill:auto;height:120px">`+
		`<div style="height:100px"></div>`+
		`<div style="columns:2;column-gap:0;column-fill:auto;height:100px">`+
		`<div id=u style="break-inside:avoid;width:200%;height:100px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "u", [][]colPiece{{}, {{0, 100}}})
}

// A nested container that asks to stay with what precedes it breaks inside
// instead of moving to the next column.
func TestMulticolNestedAvoidBreakBeforeStays(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;columns:2;column-gap:0;column-fill:auto;height:120px">`+
		`<div style="height:100px"></div>`+
		`<div style="break-before:avoid;columns:2;column-gap:0;column-fill:auto;height:100px">`+
		`<div id=u style="break-inside:avoid;width:200%;height:100px"></div></div></div>`, 400, 300)
	if got := columnPieces(t, p, "u"); len(got) < 1 || len(got[0]) == 0 {
		t.Errorf("u has no piece in the first column: %v", got)
	}
}

// Columns before a spanner balance even when column-fill is auto (CSS
// Multi-column 1 section 7.1).
func TestMulticolFillAutoBalancesBeforeSpanner(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div id=a style="height:200px"></div><div style="column-span:all"></div></div>`, 400, 300)
	wantPieces(t, p, "a", [][]colPiece{{{0, 100}}, {{0, 100}}})
}

// Rows that may wrap make one row when nothing limits their height.
func TestMulticolWrapWithoutConstraintsIsOneRow(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;columns:2;column-gap:0;column-wrap:wrap">`+
		`<div id=a style="height:200px"></div></div>`, 400, 300)
	wantPieces(t, p, "a", [][]colPiece{{{0, 100}}, {{0, 100}}})
}

// Percentage heights inside columns resolve against the container's height
// when it has one (CSS Multi-column 1 section 4).
func TestMulticolPercentHeightUsesContainerHeight(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:200px;columns:2;column-gap:0">`+
		`<div id=a style="height:50%"></div></div>`, 400, 300)
	wantPieces(t, p, "a", [][]colPiece{{{0, 50}}, {{0, 50}}})
}

// The margin after a forced column break is kept: the next column starts
// with it (CSS Fragmentation 3 section 5.2).
func TestMulticolForcedBreakKeepsMarginAfter(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="break-after:column;height:50px"></div>`+
		`<div id=b style="display:flow-root;margin-top:30px;height:70px"></div></div>`, 400, 300)
	wantPieces(t, p, "b", [][]colPiece{{}, {{30, 70}}})
}

// A multi-column container whose text sits straight in it has the baseline
// of its first line, so a flex item aligned to it by baseline lines up
// (CSS Align 3 section 9.1).
func TestMulticolBaselineOfDirectText(t *testing.T) {
	p := regressPage(t, `<div style="display:flex;align-items:baseline"><div id=a>PA</div>`+
		`<div id=m style="columns:2;column-fill:auto;height:80px">SS</div></div>`, 400, 300)
	ra, rm := rectOf(t, p, "a"), rectOf(t, p, "m")
	if !near(ra.Y, rm.Y) {
		t.Errorf("item top %v, columns top %v, want equal", ra.Y, rm.Y)
	}
}

// Space above the first item of a column flex container (an auto margin)
// is free to cut: the item that sits below it starts the next column.
func TestMulticolFlexColumnBreaksInSpaceAboveFirstItem(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0">`+
		`<div style="display:flex;flex-direction:column;width:50px;height:200px">`+
		`<div id=a style="height:100px;margin-top:auto"></div></div></div>`, 400, 300)
	wantPieces(t, p, "a", [][]colPiece{{}, {{0, 100}}})
}

// A forced break on a spanner at the start of a nested multi-column box moves
// the whole box to the next column, borders and all (CSS Fragmentation 3
// section 3.1), and one on a spanner that is followed by columns breaks
// between them.
func TestNestedSpannerBreaksPropagate(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-fill:auto;column-gap:0;width:100px;height:300px">`+
		`<div style="height:100px"></div><div id=n style="columns:2;border:20px solid"><div style="column-span:all;break-before:column;height:60px"></div></div></div>`, 600, 600)
	wantPieces(t, p, "n", [][]colPiece{nil, {{0, 100}}})
	q := newTestPage(t, `<style>`+mcCSS+`</style><div style="columns:2;column-fill:auto;column-gap:0;width:100px;height:300px">`+
		`<div style="height:50px"></div><div id=m style="columns:2;column-gap:0"><div id=s style="column-span:all;break-after:column;height:50px"></div><div style="height:200px"></div></div></div>`, 600, 600)
	wantPieces(t, q, "s", [][]colPiece{{{50, 50}}})
}

// An atomic inline taller than the room an inner column has in its first row,
// but no taller than the rows after it, starts the next row, outer
// fragmentainer included: the second inner column of the first row stays empty
// rather than letting the box stick out (CSS Fragmentation 3 section 4.4).
func TestNestedColumnsPushTallAtomicToNextRow(t *testing.T) {
	p := regressPage(t, `<div style="width:50px;columns:1;column-fill:auto;column-gap:0;height:100px;orphans:1;widows:1">`+
		`<div style="height:5px"></div><div style="columns:2;width:11px;column-gap:0;column-fill:auto">`+
		`<span style="position:relative">&nbsp;<div id=b style="display:inline-block;width:50px;height:100px"></div></span></div></div>`, 400, 300)
	rs := p.Rects(byID(t, p, "b"))
	if len(rs) == 0 || !near(rs[len(rs)-1].X, 50) || !near(rs[len(rs)-1].Y, 0) {
		t.Fatalf("inline-block = %v, want it at the top of the second outer column (50, 0)", rs)
	}
}
