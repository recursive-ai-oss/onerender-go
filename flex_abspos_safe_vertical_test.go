package onerender

import "testing"

// A safe alignment of an absolutely positioned child of a column flex
// container in a vertical writing mode keeps the centred position along the
// horizontal axis, as the unsafe keyword does (CSS Box Alignment 3 section 4.4).
func TestFlexAbsSafeCenterInVerticalColumn(t *testing.T) {
	x := func(al string) float64 {
		p := newTestPage(t, `<style>body{margin:0}.container{border:3px solid blue;position:relative;width:200px;margin:50px}
.flex{display:flex;height:50px;width:50px;border:3px solid black;margin-left:125px;flex-direction:column;writing-mode:vertical-rl}
.child{border:2px dotted purple;width:60px;height:40px;align-self:`+al+`;position:absolute}</style>
<div class=container><div class=flex><div class=child id=d></div></div></div>`, 800, 600)
		return p.Rects(byID(t, p, "d"))[0].X
	}
	if s, u := x("safe center"), x("center"); s != u {
		t.Errorf("safe center at x=%v, center at x=%v; want equal", s, u)
	}
}

// Where the flex container is the containing block and the box overflows it,
// the safe keyword still falls back to the start edge.
func TestFlexAbsSafeCenterOverflowingOwnBlock(t *testing.T) {
	x := func(al string) float64 {
		p := newTestPage(t, `<style>body{margin:0}.flex{display:flex;height:50px;width:50px;border:3px solid black;margin:20px;position:relative;flex-direction:column;writing-mode:vertical-rl}
.child{border:2px dotted purple;width:65px;height:65px;align-self:`+al+`;position:absolute}</style>
<div class=flex><div class=child id=d></div></div>`, 800, 600)
		return p.Rects(byID(t, p, "d"))[0].X
	}
	if s, u := x("safe center"), x("start"); s != u {
		t.Errorf("safe center at x=%v, start at x=%v; want equal", s, u)
	}
}
