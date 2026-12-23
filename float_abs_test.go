package onerender

import "testing"

// A float in an empty box stays where the box is when an absolutely positioned
// sibling is laid out against that box (CSS 2.2 section 9.5.1).
func TestFloatBesideAbsoluteInEmptyContainingBlock(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="height:100px"></div><div style="position:relative"><div id=a style="float:left;width:5px;height:5px"></div><div style="position:absolute"></div></div>`, 480, 360)
	if r := rectOf(t, p, "a"); r.Y != 100 {
		t.Errorf("float at y %v, want 100", r.Y)
	}
}

// A float that waits for its place is laid out from inside a block after it,
// whose positioned descendants the boxes in the float are not.
func TestPositionedInWaitingFloat(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div><div style="float:left"><div id=a style="position:absolute">a</div></div><div style="position:relative;top:10px">b</div></div>`, 300, 200)
	if r := rectOf(t, p, "a"); r.Y != 0 {
		t.Errorf("positioned box at y %v, want 0", r.Y)
	}
}
