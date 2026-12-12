package accessibility_test

import (
	"math"
	"testing"
)

// The elements of a foreignObject report the box the drawing shows: placed
// through the view box and the transforms above the object, not at its own
// unscaled position.
func TestForeignObjectFactsFollowTheDrawing(t *testing.T) {
	f, p := facts(t, `<!doctype html><body style="margin:0"><svg width=200 height=100 viewBox="0 0 100 50" style="display:block"><g transform="translate(10 5)"><foreignObject x=5 y=5 width=40 height=20><div id=d style="height:10px;background:red">hi</div></foreignObject></g></svg>`, nil)
	n := byID(t, f, p, "d")
	if math.Abs(n.Box.X-30) > 0.01 || math.Abs(n.Box.Y-20) > 0.01 || math.Abs(n.Box.W-80) > 0.01 || math.Abs(n.Box.H-20) > 0.01 {
		t.Errorf("box = %v, want 30,20 80x20", n.Box)
	}
}
