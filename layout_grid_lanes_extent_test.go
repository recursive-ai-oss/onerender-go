package onerender

import (
	"math"
	"testing"
)

// Items auto-placed in the only track of a grid lanes container share a
// baseline, as items of one row of a grid do (CSS Grid 3 section 6.5: baseline
// alignment in the grid axis works as in a regular grid).
func TestGridLanesSingleTrackItemsShareBaseline(t *testing.T) {
	p := newTestPage(t, `<!doctype html><meta charset=utf-8><body style="margin:0">`+
		`<div style="display:grid-lanes;grid-template-rows:auto;align-items:baseline;font-family:Ahem;line-height:1">`+
		`<div id=a style="font-size:10px">X</div><div id=b style="font-size:20px">X</div><div id=c style="font-size:30px">X</div></div>`, 800, 600)
	// Ahem puts the alphabetic baseline 0.8em below the top of its line.
	ba := rectOf(t, p, "a").Y + 8
	bb := rectOf(t, p, "b").Y + 16
	bc := rectOf(t, p, "c").Y + 24
	if !near(ba, bb) || !near(bb, bc) {
		t.Errorf("baselines at %v, %v, %v; want one line", ba, bb, bc)
	}
}

// A grid lanes container sized by its stacking range along a vertical inline
// axis is as long as that range rounded up to a layout unit, 1/64 px, as a
// grid whose track holds the same text is.
func TestGridLanesIntrinsicExtentRoundsUpToLayoutUnit(t *testing.T) {
	p := newTestPage(t, `<!doctype html><meta charset=utf-8><body style="margin:0;font:15px/1 monospace">`+
		`<div id=g style="display:inline grid-lanes;grid-template-rows:repeat(2,20px);writing-mode:vertical-rl;width:100px">`+
		`<div>1</div><div>2</div></div>`, 800, 600)
	h := rectOf(t, p, "g").H
	if u := h * 64; math.Abs(u-math.Round(u)) > 1e-9 {
		t.Errorf("height %v is not a whole number of 1/64 px", h)
	}
}
