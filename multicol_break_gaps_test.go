package onerender

import "testing"

// A float taller than the columns that hangs out of the end of the flow breaks
// across the columns that follow, like any box (CSS Fragmentation 3 section
// 3.2).
func TestMulticolTallFloatPastFlowEndContinuesInColumns(t *testing.T) {
	p := regressPage(t, `<div style="columns:4;column-fill:auto;gap:0;width:100px;height:100px">`+
		`<div style="height:40px;border:solid;border-width:40px 0">`+
		`<div id=f style="float:left;width:100%;height:280px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "f", [][]colPiece{{{40, 60}}, {{0, 100}}, {{0, 100}}, {{0, 20}}})
}

// A cloned border takes room at the top of each column the box resumes in,
// so a float that continues there has less of the column (CSS Fragmentation 3
// section 5.3).
func TestMulticolClonedBorderLeavesFloatLessRoom(t *testing.T) {
	p := regressPage(t, `<div style="columns:4;column-fill:auto;gap:0;width:100px;height:100px">`+
		`<div style="box-decoration-break:clone;border:solid;border-width:40px 0;height:40px">`+
		`<div id=f style="float:left;width:100%;height:280px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "f", [][]colPiece{{{40, 20}}, {{40, 60}}, {{0, 100}}, {{0, 100}}})
}

// A float that is the first content of a box that starts the column is not
// pushed to the next one: that would leave the box empty and make no
// progress.
func TestMulticolFirstFloatOfBoxAtColumnStartStays(t *testing.T) {
	p := regressPage(t, `<div style="columns:1;column-fill:auto;gap:0;width:100px;height:100px">`+
		`<div style="display:flow-root;box-decoration-break:clone;border:20px solid">`+
		`<div id=f style="contain:size;float:left;width:100%;height:100px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "f", [][]colPiece{{{20, 100}}})
}

// The legend of a fieldset is drawn once: the top edge a cloned fieldset
// repeats in the columns after the first holds its border and padding only
// (HTML Standard section 15.5.12).
func TestMulticolClonedFieldsetDoesNotRepeatLegend(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;columns:4;gap:0;column-fill:auto;height:100px">`+
		`<fieldset style="margin:0;padding:2px;border:5px solid;box-decoration-break:clone">`+
		`<legend><div style="width:5px;height:55px"></div></legend>`+
		`<div id=in style="height:294px"></div></fieldset></div>`, 400, 300)
	got := columnPieces(t, p, "in")
	if len(got) != 4 {
		t.Fatalf("%d columns, want 4", len(got))
	}
	if len(got[1]) != 1 || !near(got[1][0].y, 7) || !near(got[1][0].h, 86) {
		t.Errorf("second column holds %v, want one piece at 7 that is 86 tall", got[1])
	}
}

// Rows sit in a table's fragment list after its row groups, but break in the
// order they lie in: a row that fits a column whole is not cut short by a
// break found between the wrong neighbours (CSS Tables 3 section 3.2).
func TestMulticolTableRowsBreakInVisualOrder(t *testing.T) {
	p := regressPage(t, `<div style="columns:4;gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div style="display:table;width:100%;border-spacing:0 10px">`+
		`<div style="display:table-row"><div style="height:85px"></div></div>`+
		`<div id=r2 style="display:table-row"><div style="width:25px;height:100px">`+
		`<div style="height:10px"></div><div style="height:85px"></div><div style="height:5px"></div></div></div>`+
		`<div style="display:table-row-group"><div style="height:200px"></div></div></div></div>`, 400, 300)
	wantPieces(t, p, "r2", [][]colPiece{{}, {{0, 100}}, {}})
}

// A block in a relatively positioned inline box takes the offsets of both
// inside columns, and a repeated table header keeps them (CSS 2.2 section
// 9.4.3).
func TestMulticolBlockInRelativeInlineKeepsBothOffsets(t *testing.T) {
	p := regressPage(t, `<div style="columns:2;column-fill:auto;gap:0;width:100px;height:100px">`+
		`<div style="display:table"><div style="position:relative;top:5px;left:5px;display:table-header-group;break-inside:avoid">`+
		`<span style="position:relative;left:5px;top:5px"><div id=b style="position:relative;left:-10px;top:-10px;height:20px"></div></span></div>`+
		`<div style="width:25px;height:120px"></div></div></div>`, 400, 300)
	got := columnPieces(t, p, "b")
	if len(got) < 2 || len(got[0]) != 1 || len(got[1]) != 1 {
		t.Fatalf("pieces %v, want one in each of two columns", got)
	}
	for i := range got[:2] {
		if !near(got[i][0].y, 0) {
			t.Errorf("column %d: block piece at %v, want 0 (header +5, inline box +5, block -10)", i, got[i][0].y)
		}
	}
}

// The containing block of a positioned box inside a block in a positioned
// inline box starts where that inline box does, also in columns (CSS 2.2
// section 10.1).
func TestMulticolAbsoluteBoxInBlockInInlineContainingBlock(t *testing.T) {
	p := regressPage(t, `<div style="columns:1;column-fill:auto;height:100px;width:100px">`+
		`<div style="height:100px"><div style="height:50px"></div>`+
		`<span style="position:relative;height:50px"><div style="height:25px"></div>`+
		`<div id=ab style="position:absolute;top:0;width:100px;height:25px"></div></span></div></div>`, 400, 300)
	if r := rectOf(t, p, "ab"); !near(r.Y, 50) {
		t.Errorf("box top = %v, want 50", r.Y)
	}
}
