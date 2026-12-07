package onerender

import "testing"

func TestAbsoluteTableWidthStaysInsideContainingBlock(t *testing.T) {
	// The available width of an absolutely positioned table never exceeds its
	// containing block's, even when a negative inset leaves more room.
	p := newTestPage(t, `<style>body{margin:0} #c{position:relative;width:100px;height:100px;margin-left:100px}
table{position:absolute;left:-100px;border-spacing:0}</style>
<div id=c><table id=t><td>X X X X X X X X X X X X</td></table></div>`, 800, 600)
	if r := rectOf(t, p, "t"); r.W > 100.01 {
		t.Errorf("absolute table is %v wide, want at most 100", r.W)
	}
}

func TestTablePartsInsideAnInlineFormAnInlineTable(t *testing.T) {
	// CSS 2.2 section 17.2.1: the anonymous table around table parts met in an
	// inline element is an inline-table, so the line is not broken around it.
	one := newTestPage(t, `<style>body{margin:0;font:10px/10px Liberation Sans}</style><div id=d><span>a<span style="display:table-cell">b</span><span style="display:table-cell">c</span> d</span></div>`, 800, 600)
	ref := newTestPage(t, `<style>body{margin:0;font:10px/10px Liberation Sans}</style><div id=d>a bc d</div>`, 800, 600)
	if got, want := rectOf(t, one, "d"), rectOf(t, ref, "d"); !near(got.H, want.H) {
		t.Errorf("height %v, want the single line's %v", got.H, want.H)
	}
}

func TestPercentHeightSkipsAnonymousBlocks(t *testing.T) {
	// CSS 2.2 section 10.5: an anonymous block is ignored when a percentage
	// height resolves, so the inline-block counts against the div.
	p := newTestPage(t, `<style>body{margin:0}</style><div style="height:200px">x <span id=s style="display:inline-block;width:10px;height:50%"></span><p>more</p></div>`, 800, 600)
	if r := rectOf(t, p, "s"); !near(r.H, 100) {
		t.Errorf("height %v, want 100", r.H)
	}
}

func TestBlockOfSpecifiedHeightAvoidsFloatsOverAllOfIt(t *testing.T) {
	// CSS 2.2 section 9.5: the border box of a block that makes its own
	// formatting context must not overlap any float, anywhere along its height.
	p := newTestPage(t, `<style>body{margin:0;width:400px}
span{display:block;overflow:hidden;width:100px;height:50px}</style>
<div style="float:right;width:250px;height:75px"></div><div style="float:left;width:250px;height:75px"></div>
<span id=a></span><span id=b></span>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 100, 50)
	// At y=50 the left float starts at 75 and the right one ends there, so no
	// column of 100px is free over 50px until y=75, beside the left float.
	wantRect(t, p, "b", 250, 75, 100, 50)
}

func TestLineBreakStaysInTheAnonymousFlexItem(t *testing.T) {
	// A br inside a flex container breaks the line of the anonymous item that
	// holds the text around it: it is not an item of its own.
	p := newTestPage(t, `<style>body{margin:0;font:10px/10px Liberation Sans}</style><div id=f style="display:inline-flex">two<br>lines</div>`, 800, 600)
	if r := rectOf(t, p, "f"); !near(r.H, 20) {
		t.Errorf("height %v, want two lines of 10", r.H)
	}
}

func TestGridStretchInOneAxisKeepsTheReplacedRatio(t *testing.T) {
	// CSS Grid 2 section 6.2: stretching a replaced item in both axes ignores
	// its ratio, but an auto margin stops the inline stretch, and the block
	// stretch then keeps the ratio.
	p := newTestPage(t, `<style>body{margin:0}</style><div style="display:grid;grid-template:100px/500px;width:100px;height:100px">
<img id=i src="data:image/svg+xml,%3Csvg%20xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%20width%3D%2250%22%20height%3D%2250%22%2F%3E" style="align-self:stretch;justify-self:stretch;margin-right:auto"></div>`, 800, 600)
	wantRect(t, p, "i", 0, 0, 100, 100)
}

func TestImageAlignBottomSitsOnTheBaseline(t *testing.T) {
	// HTML Standard section 15.4.3: align=bottom on an image maps to
	// vertical-align: baseline; only absbottom aligns it to the line's bottom.
	p := newTestPage(t, `<body style="margin:0;font:16px/20px Liberation Sans"><p>a<img id=a width=30 height=30>b<img id=b width=30 height=30 align=bottom>c</p>`, 800, 600)
	if a, b := rectOf(t, p, "a"), rectOf(t, p, "b"); !near(a.Y, b.Y) {
		t.Errorf("align=bottom image at y=%v, the baseline one at %v", b.Y, a.Y)
	}
}

func TestPreservedWhiteSpaceBetweenTablePartsMakesNoBox(t *testing.T) {
	// CSS 2.2 section 17.2.1: white space alone inside a table part is not
	// rendered, even where white-space preserves it.
	const rows = "\n  <div style=\"display:table-row\"><div style=\"display:table-cell\">x</div></div>\n"
	plain := newTestPage(t, `<style>body{margin:0;font:10px/10px Liberation Sans}</style><div id=t style="display:table">`+rows+`</div>`, 800, 600)
	pre := newTestPage(t, `<style>body{margin:0;font:10px/10px Liberation Sans}</style><div id=t style="display:table;white-space:break-spaces">`+rows+`</div>`, 800, 600)
	if a, b := rectOf(t, plain, "t"), rectOf(t, pre, "t"); !near(a.W, b.W) || !near(a.H, b.H) {
		t.Errorf("table with preserved white space is %v, want %v", b, a)
	}
}

func TestTableShrinksToAvoidFloatsOverItsWholeHeight(t *testing.T) {
	// CSS 2.2 section 9.5: a table beside floats takes the room left over its
	// whole height, down to its minimum width. The second float leaves 50px
	// below the first, so the 100px-wide cell yields to it.
	p := newTestPage(t, `<style>body{margin:0}
.f{float:right;height:50px;background:blue}
table{border-spacing:0}td{width:100px;height:100px;padding:0}</style>
<div style="width:250px"><div class=f style="width:50px"></div><div class=f style="width:200px;clear:right"></div>
<table id=t><td></td></table></div>`, 800, 600)
	wantRect(t, p, "t", 0, 0, 50, 100)
}

func TestCellChildPercentHeightResolvesInTheSecondLayout(t *testing.T) {
	// CSS Tables 3 sections 3.10.2 and 3.10.6: a scroll container whose
	// percentage height has no basis counts as 0px while the rows are sized,
	// then resolves against the cell's used height. The table's height is a
	// length, so the percentage applies.
	p := newTestPage(t, `<style>body{margin:0}table{height:100px;border-spacing:0}td{padding:0}
#d{height:100%;overflow:scroll;width:50px}</style>
<table><td><div id=d><div style="height:300px"></div></div></td></table>`, 800, 600)
	if r := rectOf(t, p, "d"); !near(r.H, 100) {
		t.Errorf("height %v, want the cell's 100", r.H)
	}
}

func TestBrokenImageWithOnlyAWidthHasNoHeight(t *testing.T) {
	// A broken image has no natural size, so a specified width alone leaves
	// it with no height (HTML Standard section 15.4.4).
	p := newTestPage(t, `<!DOCTYPE html>`+`<style>body{margin:0}</style><img id=i style="display:block;width:100px;height:50%">`, 800, 600)
	if r := rectOf(t, p, "i"); !near(r.H, 0) {
		t.Errorf("height %v, want 0", r.H)
	}
}

func TestCellChildPercentHeightOfVisibleOverflowStaysAuto(t *testing.T) {
	// CSS Tables 3 section 3.10.2: a child whose percentage height has no
	// basis counts as auto when its overflow is visible, and is not laid out
	// again against the cell.
	p := newTestPage(t, `<!DOCTYPE html>`+`<style>body{margin:0}table{height:100%;border-spacing:0}td{padding:0}</style>
<table><td><div id=d style="height:50%"><div style="height:100px"></div></div></td></table>`, 800, 600)
	if r := rectOf(t, p, "d"); !near(r.H, 100) {
		t.Errorf("height %v, want 100", r.H)
	}
}

func TestCellImagePercentHeightResolvesInTheSecondLayout(t *testing.T) {
	// CSS Tables 3 section 3.10.6: a replaced child whose percentage height
	// had no basis takes its percentage of the cell's used height, here the
	// table's 100px less the cell's own padding.
	p := newTestPage(t, `<style>body{margin:0}.t{display:table;width:100px;height:100px;border-spacing:0}
.c{display:table-cell;padding:5px 0 5px 0}img{display:block;width:100%;height:100%}</style>
<div class=t><div class=c><img id=i></div></div>`, 800, 600)
	if r := rectOf(t, p, "i"); !near(r.H, 90) {
		t.Errorf("image height %v, want 90", r.H)
	}
}
