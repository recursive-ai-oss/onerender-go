package onerender

import "testing"

const svg20x50 = `data:image/svg+xml,%3Csvg%20xmlns='http://www.w3.org/2000/svg'%20width='20'%20height='50'%3E%3Crect%20width='20'%20height='50'%20fill='green'/%3E%3C/svg%3E`

// A declared ratio relates border boxes under box-sizing: border-box, so the
// padding is taken out of the converted size (CSS Sizing 4 section 5.1).
func TestReplacedRatioBorderBox(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><img id=a src="`+svg20x50+`" style="aspect-ratio:1;padding-right:80px;padding-bottom:50px;box-sizing:border-box"
><img id=b src="`+svg20x50+`" style="width:25px;aspect-ratio:1/4;box-sizing:border-box;border-left:15px solid green"
><img id=c src="`+svg20x50+`" style="width:10px;aspect-ratio:1/10;border-left:15px solid green"></body>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 100, 100)
	wantRect(t, p, "b", 100, 0, 25, 100)
	wantRect(t, p, "c", 125, 0, 25, 100)
}

// The first source of a picture that applies supplies the image of its img.
func TestPictureSource(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><picture><source srcset="`+svg20x50+`"><img id=a style="width:100px"></picture></body>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 100, 250)
}

// A content keyword on the minimum or maximum height of a grid or flex
// container names the height its items give (CSS Sizing 3 section 5.1).
func TestContentKeywordHeightOfGridAndFlex(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=a style="display:grid;grid-template-rows:100px;width:50px;min-height:max-content;height:0"></div>
<div id=b style="display:grid;grid-template-rows:100px;width:50px;max-height:max-content;height:300px"></div>
<div id=c style="display:flex;width:50px;max-height:min-content;height:300px"><div style="height:70px"></div></div></body>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 50, 100)
	wantRect(t, p, "b", 0, 100, 50, 100)
	wantRect(t, p, "c", 0, 200, 50, 70)
}

// The max-content size is never below the min-content size, even when a
// negative margin shrinks the widest line.
func TestMaxContentNotBelowMinContent(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font-size:0"><div id=a style="width:max-content"><span style="display:inline-block;width:100px;height:10px"></span> <span style="display:inline-block;margin-right:-50px;height:10px"></span></div></body>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 100, 10)
}

// A space after an atomic inline that overflows the line hangs there and
// does not make a line of its own.
func TestSpaceAfterOverflowingAtomic(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><div id=a style="width:20px"><span style="display:inline-block;width:100px;height:40px;vertical-align:top"></span> <span id=b style="display:inline-block;width:100px;height:60px;vertical-align:top"></span></div></body>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 20, 100)
	wantRect(t, p, "b", 0, 40, 100, 60)
}

// Percentage heights of a replaced element resolve in the intrinsic width
// through definite heights: an absolutely positioned box with both offsets, a
// box with a ratio and a width, and a percentage padding with a fixed basis.
func TestDefiniteHeightsForIntrinsicWidth(t *testing.T) {
	const img = `<canvas width=10 height=10 style="height:100%"></canvas>`
	p := newScriptPage(t, `<body style="margin:0"><div style="position:relative;height:200px"><div id=a style="position:absolute;top:0;bottom:100px;background:green">`+img+`</div></div>
<div style="width:200px;aspect-ratio:2/1"><div id=b style="width:min-content;height:100%"><div style="height:100%">`+img+`</div></div></div>
<div style="width:25px;height:50px"><div id=c style="box-sizing:border-box;width:max-content;height:100%;padding-top:100%">`+img+`</div></div></body>`, 800, 600)
	if r := rectOf(t, p, "a"); !near(r.W, 100) {
		t.Errorf("#a = %v, want width 100", r)
	}
	if r := rectOf(t, p, "b"); !near(r.W, 100) {
		t.Errorf("#b = %v, want width 100", r)
	}
	if r := rectOf(t, p, "c"); !near(r.W, 25) {
		t.Errorf("#c = %v, want width 25", r)
	}
}

// A percentage height under a table cell with a percentage height resolves
// against the height the row gives the cell, and sizing ignores it.
func TestCellPercentHeightRelayout(t *testing.T) {
	p := newScriptPage(t, `<body style="margin:0"><div style="display:table;width:min-content;height:100px"><div style="display:table-cell;height:100%"><div id=a style="height:40%;width:50px"></div><canvas id=b width=10 height=4 style="height:60%"></canvas></div></div></body>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 50, 40)
	if r := rectOf(t, p, "b"); !near(r.H, 60) {
		t.Errorf("#b = %v, want height 60", r)
	}
}

// A maximum height limits a replaced element's width contribution through
// its ratio.
func TestReplacedMaxHeightLimitsContribution(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=a style="display:inline-block"><img src="`+svg20x50+`" style="max-height:25px"></div></body>`, 800, 600)
	if r := rectOf(t, p, "a"); !near(r.W, 10) {
		t.Errorf("#a = %v, want width 10", r)
	}
}

// With scripting off a canvas is not replaced: it is an inline box around its
// fallback content, and with scripting on it takes its 300 by 150 bitmap.
func TestCanvasNeedsScripting(t *testing.T) {
	const src = `<body style="margin:0"><canvas id=c></canvas></body>`
	if r := rectOf(t, newTestPage(t, src, 800, 600), "c"); r.W != 0 {
		t.Errorf("scripting off: #c = %v, want an empty inline box", r)
	}
	if r := rectOf(t, newScriptPage(t, src, 800, 600), "c"); !near(r.W, 300) || !near(r.H, 150) {
		t.Errorf("scripting on: #c = %v, want 300 by 150", r)
	}
}

// A transferred maximum width does not clamp the automatic minimum width,
// which is the content's.
func TestTransferredMaxKeepsContentMinimum(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=a style="height:200px;aspect-ratio:1/2;max-height:100px"><div style="width:100px;height:1px"></div></div></body>`, 800, 600)
	if r := rectOf(t, p, "a"); !near(r.W, 100) || !near(r.H, 100) {
		t.Errorf("#a = %v, want 100 by 100", r)
	}
}

// A multi-line column flex container with a ratio keeps the height the ratio
// gives when its items fit in that height by wrapping.
func TestColumnWrapFlexRatioHeight(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=a style="display:flex;flex-flow:column wrap;width:100px;aspect-ratio:1"><div style="width:50px;height:100px"></div><div style="width:50px;height:100px"></div></div></body>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 100, 100)
}

// A flex item with a ratio takes the width its stretched height gives, and its
// content can only widen it.
func TestFlexRatioItemTransfersStretchedHeight(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="display:flex;width:0;height:100px"><div id=a style="aspect-ratio:1"></div><div id=b style="aspect-ratio:1/2"><div style="width:130px"></div></div></div></body>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 100, 100)
	if r := rectOf(t, p, "b"); !near(r.W, 130) {
		t.Errorf("#b = %v, want width 130", r)
	}
}

// aspect-ratio does not apply to table cells but does to the table box.
func TestRatioOnTables(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><table style="border-collapse:collapse"><tr><td id=c style="width:30px;height:20px;padding:0;aspect-ratio:4"></td></tr></table><table id=t style="width:100px;aspect-ratio:2/1"></table></body>`, 800, 600)
	wantRect(t, p, "c", 0, 0, 30, 20)
	wantRect(t, p, "t", 0, 20, 100, 50)
}

// A scroll container has no content-based minimum, so a grid track does not
// grow to the width its ratio transfers.
func TestScrollContainerRatioContributesNoMinimum(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=g style="display:grid;grid-auto-flow:column;width:min-content"><div style="height:100px;aspect-ratio:2;overflow:auto"></div><div style="height:100px;min-width:60px;overflow:auto"></div></div></body>`, 800, 600)
	wantRect(t, p, "g", 0, 0, 60, 100)
}

// A percentage height of a positioned box refers to the padding box of its
// containing block, so a replaced box under it has a definite height while the
// widths are sized.
func TestAbsolutePercentHeightIsDefiniteForIntrinsicWidth(t *testing.T) {
	p := newScriptPage(t, `<!DOCTYPE html><body style="margin:0"><div style="width:100px"><div style="position:relative;height:0;padding-top:50%;box-sizing:border-box"><div style="position:absolute;top:0;left:0;width:100%;height:100%"><div id=w style="display:inline-block;height:100%"><canvas width=10 height=10 style="height:100%"></canvas></div></div></div></div></body>`, 800, 600)
	if r := rectOf(t, p, "w"); !near(r.W, 50) {
		t.Errorf("#w = %v, want width 50", r)
	}
}

// Both sizes of a block with a text indent move by the indent, and a
// negative indent can make it narrower than its content.
func TestIndentedBlockWidths(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0;font-size:0"><div id=a style="float:left;text-indent:50px"><span style="display:inline-block;width:10px"></span></div><div id=b style="clear:both;float:left;text-indent:-3px"><span style="display:inline-block;width:10px"></span></div></body>`, 800, 600)
	if r := rectOf(t, p, "a"); !near(r.W, 60) {
		t.Errorf("#a = %v, want width 60", r)
	}
	if r := rectOf(t, p, "b"); !near(r.W, 7) {
		t.Errorf("#b = %v, want width 7", r)
	}
}

// A block-level replaced box that clears a float goes below it.
func TestClearOnReplaced(t *testing.T) {
	p := newScriptPage(t, `<!DOCTYPE html><body style="margin:0"><div style="border:1px solid"><div style="float:left;height:20px;width:5px"></div><canvas id=c width=10 height=10 style="display:block;clear:both;margin:10px 0"></canvas></div></body>`, 800, 600)
	wantRect(t, p, "c", 1, 21, 10, 10)
}

// In quirks mode a child of a table cell does not pass the cell's height on
// to a percentage height below it.
func TestQuirksCellChildPercent(t *testing.T) {
	p := newTestPage(t, `<div style="display:table-cell;height:100px"><div style="width:100px"><div id=a style="height:100%"></div></div></div>`, 800, 600)
	wantRect(t, p, "a", 8, 8, 100, 0)
}

// A space that ends the paragraph after an atomic inline that overflowed the
// line does not hang: it wraps to a line of its own.
func TestTrailingSpaceAfterOverflowingAtomicWraps(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0;font:16px Liberation Sans"><div id=a style="width:200px;text-indent:200px;text-align:right"><div style="display:inline-block;width:50px;height:20px"></div>
</div></body>`, 800, 600)
	if r := rectOf(t, p, "a"); r.H <= 30 {
		t.Errorf("#a = %v, want a second line for the space", r)
	}
}

// The root element's percentage height is a share of the viewport, so a
// replaced box with a percentage height below it has a definite height while
// the widths are sized.
func TestRootPercentHeightIsDefiniteForIntrinsicWidth(t *testing.T) {
	p := newScriptPage(t, `<!DOCTYPE html><html style="height:100%"><body style="margin:0;height:100%;position:relative"><div id=a style="position:absolute;height:50%;box-sizing:border-box;border:3px solid"><canvas width=10 height=10 style="height:100%"></canvas></div></body>`, 800, 600)
	if r := rectOf(t, p, "a"); !near(r.W, 300) || !near(r.H, 300) {
		t.Errorf("#a = %v, want 300 by 300", r)
	}
}

// A flex item with a specified width and a smaller flex basis contributes the
// basis to the container's max-content width: its automatic minimum is its
// content, not the width it was given.
func TestFlexMaxContentWithBasisAndWidth(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0;font:16px Liberation Sans"><div id=a style="display:flex;width:max-content"><div style="flex-basis:100px">b</div><div style="flex-basis:50px;width:300px">c</div></div></body>`, 800, 600)
	if r := rectOf(t, p, "a"); r.W > 60 {
		t.Errorf("#a = %v, want a width near 59", r)
	}
}
