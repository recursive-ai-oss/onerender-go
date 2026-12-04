package onerender

import "testing"

func TestEmptyTableTakesItsSpecifiedHeight(t *testing.T) {
	// CSS Tables 3 section 3.1: the grid of a table with no rows is empty, the
	// table box is not.
	p := newTestPage(t, `<style>body{margin:0}</style><table id=t style="width:100px;height:100px"></table>`, 800, 600)
	wantRect(t, p, "t", 0, 0, 100, 100)
}

func TestFixedTablePercentWidthCellAddsItsPadding(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0} table{border-spacing:0;table-layout:fixed;width:100px} td{padding:50px 25px}</style>
<table><tr><td id=a></td><td id=b style="width:50%"></td><td id=c></td></tr></table>`, 800, 600)
	// 50% of 100 plus the cell's 50px of padding leaves the other columns nothing.
	wantRect(t, p, "b", 0, 0, 100, 100)
	wantRect(t, p, "c", 100, 0, 0, 100)
}

func TestRelativeRowAndGroupMoveWithTheirCells(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0} td{padding:0} td>div{width:50px;height:50px}</style>
<table style="border-collapse:collapse"><tbody><tr id=r style="position:relative;left:100px"><td id=a><div></div></td></tr></tbody></table>
<table style="border-collapse:collapse"><thead id=g style="position:relative;top:50px"><tr><td id=b><div></div></td></tr></thead></table>`, 800, 600)
	if r := rectOf(t, p, "a"); !near(r.X, 100) {
		t.Errorf("cell of a relative row at x=%v, want 100", r.X)
	}
	if r := rectOf(t, p, "b"); !near(r.Y, 50+50) {
		t.Errorf("cell of a relative row group at y=%v, want 100", r.Y)
	}
}

func TestRowGroupIsContainingBlockOfAbsoluteCells(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0} td{padding:0}</style>
<div style="height:20px"></div><table style="border-spacing:0"><tbody id=g style="position:relative;top:30px"><tr><td><div id=x style="position:absolute;top:5px;left:0;width:10px;height:10px"></div></td></tr></tbody></table>`, 800, 600)
	// The group sits at y=20+30 after its shift; top:5px counts from there.
	if r := rectOf(t, p, "x"); !near(r.Y, 20+30+5) {
		t.Errorf("abs box at y=%v, want 55", r.Y)
	}
}

func TestFixedTableColSpanStaysInsideTheColumns(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0} table{table-layout:fixed;border-spacing:0} td{padding:0;height:10px} col{width:50px}</style>
<table id=t><col><col><col><td id=a colspan=4></td></table>
<table id=u><col><col><col><td id=b colspan=1></td></table>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 150, 10)
	// Columns past the last cell take no part.
	if r := rectOf(t, p, "u"); !near(r.W, 50) {
		t.Errorf("table with one used column is %v wide, want 50", r.W)
	}
}

func TestMaxHeightFitContentLimitsStretchedAbsoluteBox(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}</style><div style="position:relative;width:100px;height:200px"><div id=x style="position:absolute;top:0;bottom:0;left:0;right:0;max-height:fit-content"><div style="height:100px"></div></div></div>`, 800, 600)
	wantRect(t, p, "x", 0, 0, 100, 100)
}

func TestStickyBoxOutsideItsContainingBlockStays(t *testing.T) {
	// CSS Position 3 section 3.4: the containing block limits the shift the
	// insets cause; a box that starts below it is not pulled up into it.
	p := newTestPage(t, `<style>body{margin:0}</style><div style="overflow:hidden;width:100px;height:100px"><div style="height:100px;margin-top:-100px"><div style="height:100px"></div><div id=s style="position:sticky;bottom:0;height:100px"></div></div></div>`, 800, 600)
	wantRect(t, p, "s", 0, 0, 100, 100)
}

func TestCaptionLiesOutsideTheTableBackground(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><table id=t style="background:#00f;border-spacing:0"><caption style="height:20px"></caption><tr><td style="width:50px;height:30px;padding:0"></td></tr></table>`)
	bg := itemsOf(p, l, "t", ItemFillRect)
	if len(bg) == 0 {
		t.Fatal("the table paints no background")
	}
	if r := l.Item(bg[0]).Rect; !near(r.Y, 20) || !near(r.H, 30) {
		t.Errorf("table background at y=%v height %v, want 20 and 30", r.Y, r.H)
	}
}

func TestAbsoluteBoxBelowAnAbsoluteBoxReachesItsPage(t *testing.T) {
	// An absolutely positioned box far below the box that holds it belongs on
	// the page it reaches, though its parent ended pages before.
	_, pd := paginateHTML(t, `<style>body{margin:0}</style><div style="height:100vh">a</div><div style="position:absolute;top:100vh">b<div id=n style="position:absolute;top:200vh">c</div></div>`, 480, 288, [4]float64{48, 48, 48, 48})
	if len(pd.Pages) != 4 {
		t.Fatalf("%d pages, want 4", len(pd.Pages))
	}
	last := pd.Pages[3].Content
	found := false
	var walk func(f *Fragment, d int)
	walk = func(f *Fragment, d int) {
		if f.Kind == FragText && f.Text == "c" {
			found = true
		}
		if d < 20 {
			for _, c := range f.Children {
				walk(c, d+1)
			}
		}
	}
	walk(last, 0)
	if !found {
		t.Error("the nested absolute box is not on the fourth page")
	}
}

func TestCounterResetBelowAnOuterCounterStaysWithItsElement(t *testing.T) {
	// CSS Lists 3 section 4.4.1: a following sibling takes the previous
	// sibling's counters only under names it does not have from its parent, so
	// the reset on the third span does not reach the fourth.
	p := newTestPage(t, `<style>#t{counter-reset:c} #t span{counter-increment:c} #t span::before{content:counter(c) " "}</style>
<div id=t><span></span><span></span><span style="counter-reset:c 98"></span><span></span></div>`, 400, 300)
	if got, want := pageText(p), "1 2 99 3"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestAbsoluteGridItemInGridWithoutTracks(t *testing.T) {
	// CSS Grid 2 section 9.4: with no tracks the grid has one line, at the
	// start of the content box, so 1 / 1 / auto / auto starts there and
	// auto / auto / 1 / 1 ends there.
	p := newTestPage(t, `<style>body{margin:0} #g{display:grid;width:100px;height:100px;position:relative;padding:5px}
.a{position:absolute;top:0;bottom:0;left:0;right:0;width:100%;height:100%}</style>
<div id=g><div class=a id=s style="grid-area:1/1/auto/auto"></div><div class=a id=e style="grid-area:auto/auto/1/1"></div></div>`, 800, 600)
	wantRect(t, p, "s", 5, 5, 105, 105)
	wantRect(t, p, "e", 0, 0, 5, 5)
}

func TestInfiniteFlexGrowTakesTheFreeSpace(t *testing.T) {
	// CSS Values 4 section 10.9: calc(infinity) is the largest number.
	p := newTestPage(t, `<style>body{margin:0}</style><div style="display:flex;width:100px;height:10px"><div id=a style="flex-grow:calc(infinity);flex-basis:0"></div><div id=b style="flex-grow:1;flex-basis:0"></div></div>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 100, 10)
	wantRect(t, p, "b", 100, 0, 0, 10)
}
