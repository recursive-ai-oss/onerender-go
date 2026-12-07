package onerender

import "testing"

func TestStaticPositionFollowsCollapsedMargins(t *testing.T) {
	// CSS 2.2 section 10.6.4: an absolutely positioned first child sits where
	// it would in flow. Margins that collapse through the box above it settle
	// the box's top edge, and the static position goes with that edge.
	p := newTestPage(t, `<style>body{margin:8px}div{position:relative;width:2in}#a{position:absolute;width:100%;height:3px}
#b{margin-bottom:50%}#c{height:3px;margin-top:-1in}</style><p>x</p><div id=w><div id=a></div><div id=b></div><div id=c></div></div>`, 800, 600)
	if a, c := rectOf(t, p, "a"), rectOf(t, p, "c"); a.Y != c.Y {
		t.Errorf("positioned box at y=%v, want the in-flow box's y=%v", a.Y, c.Y)
	}
}
