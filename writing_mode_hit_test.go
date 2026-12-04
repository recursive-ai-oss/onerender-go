package onerender

import "testing"

// A point finds the box of a vertical page where it is drawn: blocks stack
// from the right edge in vertical-rl.
func TestVerticalHitTest(t *testing.T) {
	p := newTestPage(t, `<html style="writing-mode:vertical-rl"><body style="margin:0"><div id=a style="width:30px;height:100px"></div><div id=b style="width:20px;height:80px"></div></body></html>`, 400, 300)
	a, b := byID(t, p, "a"), byID(t, p, "b")
	for _, tc := range []struct {
		x, y   float64
		want   NodeID
		lx, ly float64
	}{
		{380, 50, a, 10, 50},
		{360, 50, b, 10, 50},
		{360, 90, p.tree.root, 0, 0}, // below b's 80px: the body or root answers
	} {
		r, ok := p.HitTest(tc.x, tc.y)
		if !ok {
			t.Fatalf("(%v, %v) is outside the page", tc.x, tc.y)
		}
		if tc.want == p.tree.root {
			if r.Element == a || r.Element == b {
				t.Errorf("(%v, %v) hit %v, want neither box", tc.x, tc.y, r.Element)
			}
			continue
		}
		if r.Element != tc.want || !near(r.LocalX, tc.lx) || !near(r.LocalY, tc.ly) {
			t.Errorf("(%v, %v): element %v local (%v, %v), want %v local (%v, %v)", tc.x, tc.y, r.Element, r.LocalX, r.LocalY, tc.want, tc.lx, tc.ly)
		}
	}
}

// The caret position of a point in vertical text follows the line downward, in
// both vertical modes and in sideways-lr, where the line runs upward.
func TestVerticalHitTextOffset(t *testing.T) {
	for _, mode := range []string{"vertical-rl", "vertical-lr", "sideways-lr"} {
		p := newTestPage(t, `<body style="margin:0"><p id=p style="writing-mode:`+mode+`;margin:0;font:20px/20px Liberation Sans;width:40px;height:200px">abcdefghij</p></body>`, 400, 300)
		box := rectOf(t, p, "p")
		// Points a fixed way along the line from its start.
		at := func(along float64) float64 {
			if mode == "sideways-lr" {
				return box.Y + box.H - along
			}
			return box.Y + along
		}
		x := box.X + box.W/2
		r1, ok1 := p.HitTest(x, at(5))
		r2, ok2 := p.HitTest(x, at(55))
		if !ok1 || !ok2 || r1.Text == NoNode {
			t.Fatalf("%s: no text under the points", mode)
		}
		if r1.TextOffset != 0 || r2.TextOffset <= r1.TextOffset || r2.TextOffset > 8 {
			t.Errorf("%s: offsets %d and %d, want 0 and a later one", mode, r1.TextOffset, r2.TextOffset)
		}
	}
}

// The scroll range of a vertical box lies along the block axis horizontally:
// content that stacks leftward in vertical-rl starts at the right and scrolls
// toward negative offsets (CSS Overflow 3 section 2.2).
func TestVerticalScrollRange(t *testing.T) {
	for _, tc := range []struct {
		mode string
		negX bool // the offsets run from -(range) to 0
	}{{"vertical-rl", true}, {"vertical-lr", false}} {
		p := newTestPage(t, `<body style="margin:0"><div id=s style="writing-mode:`+tc.mode+`;overflow:auto;width:100px;height:100px"><div style="width:300px;height:50px"></div></div></body>`, 400, 300)
		m, ok := p.ScrollMetrics(byID(t, p, "s"))
		if !ok || m.ScrollWidth < 300 {
			t.Fatalf("%s: metrics %+v", tc.mode, m)
		}
		if tc.negX && !(m.MinScrollLeft < 0 && m.MaxScrollLeft == 0) {
			t.Errorf("%s: scroll left runs %v to %v, want a negative range", tc.mode, m.MinScrollLeft, m.MaxScrollLeft)
		}
		if !tc.negX && !(m.MinScrollLeft == 0 && m.MaxScrollLeft > 0) {
			t.Errorf("%s: scroll left runs %v to %v, want a positive range", tc.mode, m.MinScrollLeft, m.MaxScrollLeft)
		}
		if !p.ScrollTo(byID(t, p, "s"), m.MinScrollLeft+m.MaxScrollLeft-m.ScrollLeft+50*sign(tc.negX), 0) {
			t.Errorf("%s: scrolling along the block axis did not move", tc.mode)
		}
	}
}

func sign(neg bool) float64 {
	if neg {
		return -1
	}
	return 1
}
