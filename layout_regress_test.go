package onerender

import "testing"

const regressCSS = `body{margin:0;font:16px/1.2 "Liberation Sans"}`

func regressPage(t *testing.T, body string, w, h float64) *Page {
	t.Helper()
	return newTestPage(t, "<!doctype html><style>"+regressCSS+"</style><body>"+body+"</body>", w, h)
}

// Spaces after the last word of a float hang; they must not shrink the
// shrink-to-fit width to nothing (CSS Text 3 section 4.1.3).
func TestFloatWidthIgnoresTrailingSpace(t *testing.T) {
	a := regressPage(t, `<div id=f style="float:left"><span>There should be</span></div>`, 400, 200)
	b := regressPage(t, `<div id=f style="float:left"><span>There should be</span> </div>`, 400, 200)
	if ra, rb := rectOf(t, a, "f"), rectOf(t, b, "f"); !near(ra.W, rb.W) || ra.W < 50 {
		t.Errorf("float widths %v and %v, want equal and wide", ra.W, rb.W)
	}
}

// A float's margin box in a right-to-left paragraph is its own size, so it
// fits on the line it was written on.
func TestFloatInRightToLeftParagraphStaysOnItsLine(t *testing.T) {
	p := regressPage(t, `<p dir=rtl style="margin:0;width:400px">Hello<span><span id=f style="float:left;width:50px;height:50px"></span>Kitty</span></p>`, 500, 200)
	if r := rectOf(t, p, "f"); !near(r.Y, 0) {
		t.Errorf("float top = %v, want 0", r.Y)
	}
}

// A box beside floats keeps the percentage width of its containing block and
// moves below the float when that does not fit (CSS 2.2 section 9.5).
func TestPercentWidthBesideFloatMovesDown(t *testing.T) {
	p := regressPage(t, `<div style="width:300px"><div style="float:left;width:200px;height:20px"></div><div id=b style="overflow:hidden;width:50%;height:20px"></div></div>`, 400, 200)
	wantRect(t, p, "b", 0, 20, 150, 20)
}

// An empty list item still has one line for its outside marker.
func TestEmptyListItemHasALine(t *testing.T) {
	p := regressPage(t, `<ul style="margin:0;padding:0"><li id=i></li></ul>`, 300, 200)
	if r := rectOf(t, p, "i"); r.H < 17 {
		t.Errorf("empty list item is %v tall, want one line", r.H)
	}
}

// Non-zero inline-axis margins keep a line from being a phantom line box, so
// the block's margins do not collapse through it (CSS 2.2 section 8.3.1).
func TestInlineEdgesKeepLineFromBeingPhantom(t *testing.T) {
	p := regressPage(t, `<div id=a style="line-height:0"><span style="margin-left:-1px"></span><div style="margin-top:20px;height:5px"></div></div>`, 300, 200)
	wantRect(t, p, "a", 0, 0, 300, 25)
}

// overflow-wrap does nothing where white-space forbids wrapping.
func TestOverflowWrapNeedsWrapping(t *testing.T) {
	p := regressPage(t, `<p id=t style="margin:0;width:100px;white-space:nowrap;overflow-wrap:break-word">FillerTextFillerTextFillerText</p>`, 400, 200)
	if r := rectOf(t, p, "t"); r.H > 20 {
		t.Errorf("nowrap paragraph is %v tall, want one line", r.H)
	}
}

// A percentage that sums to nothing still needs a basis: with an auto-height
// container the whole max-height is ignored.
func TestZeroPercentCalcStillNeedsBasis(t *testing.T) {
	p := regressPage(t, `<div style="float:left"><div id=m style="max-height:calc(40px + 10% - 5%*2)"><div style="height:300px"></div></div></div>`, 400, 400)
	if r := rectOf(t, p, "m"); r.H != 300 {
		t.Errorf("height = %v, want 300", r.H)
	}
}

// A relative offset given as a percentage of an unspecified height is
// auto (CSS 2.2 section 9.3.2).
func TestRelativeTopPercentOfAutoHeightIsAuto(t *testing.T) {
	p := regressPage(t, `<div><div id=r style="position:relative;top:calc(25px + 50%);height:10px"></div></div>`, 300, 200)
	wantRect(t, p, "r", 0, 0, 300, 10)
}

// A button with both insets set stretches across its containing block.
func TestAbsoluteButtonStretches(t *testing.T) {
	p := regressPage(t, `<div style="position:relative;width:150px;height:100px"><button id=b style="position:absolute;left:3px;right:3px;top:3px;bottom:3px;margin:0">x</button></div>`, 300, 200)
	wantRect(t, p, "b", 3, 3, 144, 94)
}

// A percentage height inside a table cell with a specified height resolves
// against it.
func TestCellChildPercentHeight(t *testing.T) {
	p := regressPage(t, `<table style="border-spacing:0"><tr><td style="height:100px;padding:0"><div id=c style="height:100%;overflow:auto"><div style="height:200px"></div></div></td></tr></table>`, 300, 400)
	if r := rectOf(t, p, "c"); !near(r.H, 100) {
		t.Errorf("height = %v, want 100", r.H)
	}
}

// A block-level absolutely positioned box that follows text sits below it.
func TestBlockAbsoluteAfterTextSitsBelowTheLine(t *testing.T) {
	p := regressPage(t, `<div style="position:relative">some text<div id=a style="position:absolute;width:10px;height:10px"></div></div>`, 300, 200)
	if r := rectOf(t, p, "a"); r.Y < 17 || r.X != 0 {
		t.Errorf("box at %v, want x 0 below the first line", r)
	}
}

// Spaces after a preserved line break start the next line and collapse.
func TestSpaceAfterPreservedBreakCollapses(t *testing.T) {
	p := regressPage(t, `<div id=d style="float:left"><span style="white-space:pre-wrap">AB
</span><span> CD</span></div>`, 400, 200)
	a := regressPage(t, `<div id=d style="float:left"><span style="white-space:pre-wrap">AB
</span><span>CD</span></div>`, 400, 200)
	if x, y := rectOf(t, p, "d"), rectOf(t, a, "d"); !near(x.W, y.W) {
		t.Errorf("width with the space %v, without %v", x.W, y.W)
	}
}

// A line-height smaller than the font gives the line a negative half-leading;
// the sizing for display: contents text must not clamp it to zero when the
// line has no such text (CSS 2.2 section 10.8.1).
func TestNegativeHalfLeadingKept(t *testing.T) {
	p := regressPage(t, `<div id=a style="font:20px/0 'Liberation Sans'">x</div><div id=b style="font:20px/10px 'Liberation Sans'">x</div>`, 300, 200)
	wantRect(t, p, "a", 0, 0, 300, 0)
	wantRect(t, p, "b", 0, 0, 300, 10)
}
