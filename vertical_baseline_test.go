package onerender

import "testing"

func TestVerticalLrFlexBaselineOfAnEmptyInlineBlock(t *testing.T) {
	// A flex item with no baseline takes its line-under edge, and a line holding
	// only an empty inline-block under a zero line height hangs it from the same
	// edge, so the two items line up and the container is as wide as one item
	// (CSS Box Alignment 3 section 9.1).
	p := newTestPage(t, `<style>body{margin:0}</style><div id=f style="display:flex;align-items:baseline;writing-mode:vertical-lr">
<div id=a style="height:50px;width:100px"></div>
<div id=b style="height:50px;width:100px;line-height:0"><span style="width:100px;height:10px;display:inline-block"></span></div></div>`, 800, 600)
	if a, b := rectOf(t, p, "a"), rectOf(t, p, "b"); a.X != b.X || rectOf(t, p, "f").W != 100 {
		t.Errorf("items at x=%v and x=%v in a container %v wide, want one square 100 wide", a.X, b.X, rectOf(t, p, "f").W)
	}
}

func TestVerticalLrEmptyInlineBlocksHangFromTheLeftUnderZeroLineHeight(t *testing.T) {
	// Boxes of different widths in one zero-height line share their left edge.
	p := newTestPage(t, `<style>body{margin:0}</style><div style="line-height:0;writing-mode:vertical-lr;height:200px"><span id=a style="display:inline-block;width:12px;height:20px"></span><span id=b style="display:inline-block;width:30px;height:20px"></span></div>`, 800, 600)
	if a, b := rectOf(t, p, "a"), rectOf(t, p, "b"); a.X != b.X {
		t.Errorf("left edges %v and %v differ", a.X, b.X)
	}
}
