package onerender

import "testing"

const anchorPage = `<body style="margin:0;font:16px/1 Ahem"><div style="position:relative;width:400px;height:300px">`

// anchor() in an inset resolves to the named anchor's edge in the containing
// block's coordinates (CSS Anchor Positioning 1 section 3).
func TestAnchorFunctionInsets(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:50px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;left:anchor(right);top:anchor(--a bottom);width:10px;height:10px"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 140, 70, 10, 10)
}

// A percentage in anchor() is a fraction of the anchor's size along the
// axis, and a fallback applies only when no anchor is found.
func TestAnchorFunctionPercentAndFallback(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:50px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;left:anchor(--a 25%);top:anchor(--none top, 7px);width:10px;height:10px"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 110, 7, 10, 10)
}

// anchor-size() sizes a box from its anchor, including inside calc().
func TestAnchorSizeFunction(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:50px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;left:0;top:0;position-anchor:--a;width:anchor-size(width);height:calc(anchor-size(height) * 2)"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 0, 0, 40, 40)
}

// position-area places the box in the grid cell of its anchor, here the cell
// above it centred on its column (section 2.2).
func TestPositionAreaTopCenter(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:100px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;position-area:top center;width:10px;height:10px"></div></div></body>`, 500, 400)
	// Column of the anchor is x 100..140; the row above ends at y=100.
	wantRect(t, p, "t", 115, 90, 10, 10)
}

// All three tracks selected align the box on the anchor in that axis (section 4.1).
func TestPositionAreaBottomSpanAll(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:100px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;position-area:bottom span-all;width:10px;height:10px"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 115, 120, 10, 10)
}

// A box that overflows its containing block tries the next fallback
// (section 5): flip-block moves it from above the anchor to below.
func TestPositionTryFlipBlock(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:10px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;bottom:anchor(top);left:anchor(left);width:10px;height:30px;position-try-fallbacks:flip-block"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 100, 30, 10, 30)
}

// A named @position-try rule supplies the fallback's insets.
func TestPositionTryNamedRule(t *testing.T) {
	p := newTestPage(t, `<style>@position-try --f{top:anchor(bottom);bottom:auto}</style>`+anchorPage+`<div style="position:absolute;left:100px;top:10px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;bottom:anchor(top);left:0;width:10px;height:30px;position-try-fallbacks:--f"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 0, 30, 10, 30)
}

// anchor-center centres the box on the anchor along the axis.
func TestAnchorCenter(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:100px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;left:0;right:0;top:0;bottom:0;justify-self:anchor-center;align-self:anchor-center;width:10px;height:6px"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 115, 107, 10, 6)
}
