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
