package onerender

import "testing"

// A negative margin that takes back all of a box's start border still leaves
// the border in the box's extent: it is painted where it lies, over what came
// before (CSS 2.2 sections 8.3 and 10.3).
func TestInlineBoxKeepsStartBorderUnderNegativeMargin(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/20px Ahem"><div style="padding-left:40px;width:300px"><span id=s style="margin-left:-8px;border:8px solid red">X</span></div></body>`, 400, 100)
	r := rectOf(t, p, "s")
	if !near(r.X, 32) || !near(r.W, 36) {
		t.Errorf("span border box = x %v w %v, want x 32 w 36", r.X, r.W)
	}
}

// CSS Borders 4: a radius under its positive margin grows by
// m * (1 + (r/m - 1)^3), here 10 + 50*(1+(10/50-1)^3) = 34.4.
func TestMarginBoxRadiusGrowsLessThanMarginForSmallRadius(t *testing.T) {
	if got := marginBoxRadius(10, 50); got < 34.39 || got > 34.41 {
		t.Errorf("marginBoxRadius(10, 50) = %v, want 34.4", got)
	}
	if got := marginBoxRadius(60, 50); got != 110 {
		t.Errorf("marginBoxRadius(60, 50) = %v, want 110", got)
	}
}
