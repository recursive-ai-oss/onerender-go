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
