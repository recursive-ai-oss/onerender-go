package onerender

import "testing"

// Lines past the clamp are not shown, so they add no scrollable overflow,
// even when they sit in a block nested in the clamped container.
func TestLineClampHidesNestedOverflow(t *testing.T) {
	p := regressPage(t, `<div id=w><div style="line-clamp:3;line-height:20px;white-space:pre">1
2<div>3
4</div>5</div></div>`, 300, 400)
	m, ok := p.ScrollMetrics(byID(t, p, "w"))
	if !ok {
		t.Fatal("no metrics for w")
	}
	if m.ScrollHeight != m.ClientHeight || m.ClientHeight != 60 {
		t.Errorf("scroll height %d, client height %d, want both 60", m.ScrollHeight, m.ClientHeight)
	}
}
