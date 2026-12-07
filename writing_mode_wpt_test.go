package onerender

import "testing"

// A replaced box in a vertical line has no baseline of its own, so it is
// centred on the central baseline and the strut adds nothing to the line's
// thickness when the box is thicker.
func TestVerticalLineImageThickness(t *testing.T) {
	p := newTestPage(t, `<html style="writing-mode:vertical-lr"><body style="margin:0"><p id=p style="margin:0"><img width=246 height=36></p></body></html>`, 800, 600)
	if r := rectOf(t, p, "p"); r.W != 246 {
		t.Fatalf("paragraph thickness %v, want 246", r.W)
	}
}

// An out-of-flow box at the end of a right-to-left vertical line takes the
// direction of the paragraph (UAX #9, N1 and N2 for a neutral), so its static
// position is measured from the end of the line the digits left free.
func TestVerticalRTLStaticPosition(t *testing.T) {
	p := newTestPage(t, `<html style="writing-mode:vertical-lr"><body style="margin:0"><div id=d style="direction:rtl;font:80px/1 Ahem;height:320px;width:320px;position:relative">1 2 34<span id=s style="position:absolute">X</span></div></body></html>`, 800, 600)
	if r := rectOf(t, p, "s"); r.X != 80 || r.Y != 80 {
		t.Fatalf("span at %v,%v, want 80,80", r.X, r.Y)
	}
}

// The principal writing mode is the body's, whatever the root element says
// (Writing Modes 4 section 8), and it follows a change of the body's style.
func TestBodyWritingModePropagates(t *testing.T) {
	for _, root := range []string{"", "html{writing-mode:horizontal-tb}", "html{writing-mode:vertical-lr}"} {
		p := newTestPage(t, `<style>`+root+`body{margin:0;writing-mode:vertical-rl}div{width:100px;height:100px}</style><body><div id=a></div>`, 800, 600)
		if r := rectOf(t, p, "a"); r.X != 700 || r.Y != 0 {
			t.Errorf("%q: block at %v,%v, want 700,0", root, r.X, r.Y)
		}
	}
}

// Boxes positioned against the initial containing block of a vertical
// document are placed in the viewport's physical edges, not the frame's.
func TestVerticalRootAbsoluteInViewport(t *testing.T) {
	p := newTestPage(t, `<html style="writing-mode:vertical-rl"><body style="margin:0"><p id=a style="position:absolute;left:8px;top:100px;writing-mode:horizontal-tb;margin:0">Hi</p><div id=b style="position:absolute;right:10px;bottom:20px;width:30px;height:40px"></div></body></html>`, 800, 600)
	if r := rectOf(t, p, "a"); r.X != 8 || r.Y != 100 {
		t.Errorf("a at %v,%v, want 8,100", r.X, r.Y)
	}
	if r := rectOf(t, p, "b"); r.X != 760 || r.Y != 540 {
		t.Errorf("b at %v,%v, want 760,540", r.X, r.Y)
	}
}

// A positioned box of the other writing mode stretches between its left and
// right insets although its own block size is empty.
func TestOrthogonalAbsoluteStretchesBetweenInsets(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="position:relative;width:320px;height:320px"><span id=a style="position:absolute;left:160px;right:80px;width:auto;height:80px;writing-mode:vertical-lr"></span></div></body>`, 800, 600)
	if r := rectOf(t, p, "a"); r.X != 160 || r.W != 80 || r.H != 80 {
		t.Errorf("a at %v,%v size %vx%v, want x 160 and 80x80", r.X, r.Y, r.W, r.H)
	}
}

// The percentage margins of a box of the other writing mode resolve against
// the container's inline size, and the room left for its inline size is the
// container's height less those margins.
func TestOrthogonalPercentageMargins(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="width:500px;height:200px"><div id=a style="font:25px/1 Ahem;margin:10%;writing-mode:vertical-lr">XX X X X XX X X XX X XX</div></div></body>`, 800, 600)
	if r := rectOf(t, p, "a"); r.X != 50 || r.Y != 50 || r.H != 100 {
		t.Errorf("a at %v,%v height %v, want 50,50 and 100", r.X, r.Y, r.H)
	}
}

// When the container of a box of the other writing mode has no height of its
// own, the maximum height of the scroll container above it limits the room
// along the box's inline axis, so its text wraps into columns.
func TestOrthogonalRoomFromScrollerMaxHeight(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html>`+`<body style="margin:0"><div style="max-height:160px;overflow:hidden;font:20px/1 Ahem"><div><div id=a style="writing-mode:vertical-rl">0 0 0 0 0 0 0 0</div></div></div></body>`, 800, 600)
	if r := rectOf(t, p, "a"); r.H > 160 || r.H < 100 {
		t.Errorf("a height %v, want it wrapped within 160", r.H)
	}
}

// A percentage inline size of a box of the other writing mode in a block
// container of auto height resolves against the initial containing block's
// size, the fallback of Writing Modes 4 section 7.3.1.
func TestOrthogonalPercentageInlineSizeFallsBackToViewport(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div><div id=a style="writing-mode:vertical-lr;height:50%;border:5px solid">0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0</div></div></body>`, 800, 600)
	if r := rectOf(t, p, "a"); r.H != 310 {
		t.Errorf("a height %v, want 310 (half of the 600px viewport plus the borders)", r.H)
	}
}

// In a vertical line with mixed orientation the dominant baseline is central:
// an inline box of another font size, and the last line of an inline-block,
// are centred on the line, not lined up by their alphabetic baselines.
func TestVerticalLineCentralBaseline(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=d style="font:60px/1 Ahem;writing-mode:vertical-rl">A<span id=s style="font-size:30px">O</span><div id=ib style="display:inline-block;font-size:120px"><span style="display:block">F</span><span id=l style="display:block">L</span></div><span id=s2 style="font-size:30px">O</span></div></body>`, 800, 600)
	centre := func(id string) float64 { r := rectOf(t, p, id); return r.X + r.W/2 }
	if a, b := centre("s"), centre("l"); a != b {
		t.Errorf("small inline box centre %v, last line of the inline-block %v: want equal", a, b)
	}
	if a, b := centre("s2"), centre("l"); a != b {
		t.Errorf("small inline box after the inline-block centre %v, last line %v: want equal", a, b)
	}
}

// Containment on the body or the root element keeps the body's writing mode
// from becoming the document's (CSS Containment 2, the contain property).
func TestContainmentStopsBodyWritingModePropagation(t *testing.T) {
	for _, css := range []string{"body{contain:layout}", "body{contain:style}", "html{contain:size}", "html{contain:paint}"} {
		p := newTestPage(t, `<style>`+css+`body{margin:0;writing-mode:vertical-rl}div{width:100px;height:100px}</style><body><div id=a></div>`, 800, 600)
		if r := rectOf(t, p, "a"); r.Y != 0 || r.X == 700 {
			t.Errorf("%s: block at %v,%v: the body's mode must not reach the viewport", css, r.X, r.Y)
		}
	}
}

// A grid item of the other writing mode stretches across its area, as a
// positioned one does between its insets.
func TestOrthogonalGridItemStretches(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="display:grid;grid:100px/200px;width:200px"><div id=a style="writing-mode:vertical-lr">x</div></div></body>`, 800, 600)
	if r := rectOf(t, p, "a"); r.W != 200 {
		t.Errorf("a width %v, want the 200px area", r.W)
	}
}

// An item of the other writing mode whose size comes from an aspect ratio is
// not stretched across its area.
func TestOrthogonalGridItemWithRatioKeepsRatio(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="display:grid;grid-template-columns:200px"><div id=a style="height:100px;aspect-ratio:1/1;writing-mode:vertical-lr"></div></div></body>`, 800, 600)
	if r := rectOf(t, p, "a"); r.W != 100 || r.H != 100 {
		t.Errorf("a is %vx%v, want 100x100", r.W, r.H)
	}
}
