package onerender

import (
	"fmt"
	"testing"
)

// An absolutely positioned box may name a line of the implicit grid; the
// last line of a lanes grid past the explicit tracks sits after the gap.
func TestLanesAbsNamesImplicitLine(t *testing.T) {
	for _, d := range []string{"grid-lanes", "grid"} {
		p := gridPage(t, `<div style="display:`+d+`;position:relative;width:300px;grid-template-columns:50px;grid-auto-columns:30px;gap:10px">`+
			`<div style="height:10px;grid-column:2"></div><div style="height:10px;grid-column:3"></div>`+
			`<div id=o style="position:absolute;grid-column:3;top:0;bottom:0;left:0;right:0"></div></div>`, 800)
		wantRect(t, p, "o", 100, 0, 200, 10)
	}
}

// track-reverse changes where auto-placement looks first, not where the
// explicit lines are.
func TestLanesTrackReverseKeepsExplicitLines(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;width:200px;grid-template-columns:50px 20px;gap:10px;grid-lanes-direction:column track-reverse">`+
		`<div id=a style="height:10px;grid-column:1"></div><div id=b style="height:10px"></div><div id=c style="height:10px"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 50, 10)
	// Auto items start in the last lane.
	wantRect(t, p, "b", 60, 0, 20, 10)
}

// A box whose margin box has a negative size adds nothing to its lane.
func TestLanesNegativeMarginBoxAddsNothing(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;width:100px;grid-template-columns:100px;gap:10px">`+
		`<div style="height:10px"></div><div style="height:10px;margin-top:-30px"></div><div id=n style="height:10px"></div></div>`, 800)
	// The second box ends 20px above where it starts and the lane stays at 20.
	wantRect(t, p, "n", 0, 20, 100, 10)
}

// With fill-reverse an absolutely positioned box sits at the end edge.
func TestLanesFillReverseAbsStaticPosition(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;position:relative;width:100px;grid-template-columns:100px;grid-lanes-direction:column fill-reverse">`+
		`<div style="height:40px"></div><div id=o style="position:absolute;width:10px;height:10px"></div></div>`, 800)
	wantRect(t, p, "o", 0, 30, 10, 10)
}

// flex-start follows the flow direction in a lanes container.
func TestLanesFlexStartFollowsFlow(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;width:100px;height:100px;grid-template-columns:100px;grid-lanes-direction:column fill-reverse;align-content:flex-start">`+
		`<div id=a style="height:20px"></div></div>`, 800)
	wantRect(t, p, "a", 0, 80, 100, 20)
}

// A block container places its content with align-content, and an inline
// level lanes container sits on the highest first baseline of its tracks.
func TestBlockAlignContentCentersContent(t *testing.T) {
	p := gridPage(t, `<div style="height:100px;align-content:center"><div id=a style="height:20px"></div></div>`, 800)
	wantRect(t, p, "a", 0, 40, 800, 20)
	p = gridPage(t, `<div style="height:100px;align-content:safe end"><div id=a style="height:200px"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 800, 200)
}

func TestInlineLanesBaselineIsHighestFirst(t *testing.T) {
	item := func(pad int) string { return fmt.Sprintf(`<div style="padding-top:%dpx">x</div>`, pad) }
	p := gridPage(t, `<div style="display:inline-grid-lanes;grid-template-columns:20px 20px" id=g1>`+item(30)+item(0)+`</div>`+
		`<div style="display:inline-grid-lanes;grid-template-columns:20px 20px" id=g2>`+item(0)+item(30)+`</div>`, 800)
	// Both sit on the baseline of their unpadded item, so their tops agree.
	if a, b := rectOf(t, p, "g1"), rectOf(t, p, "g2"); !near(a.Y, b.Y) {
		t.Errorf("tops %v and %v differ", a.Y, b.Y)
	}
}

// Dense packing may append to an earlier lane whose end is within the flow
// tolerance of the highest opening.
func TestLanesDenseAppendsToEarlierLane(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;width:100px;grid-template-columns:repeat(4,20px);gap:0;flow-tolerance:20px;grid-lanes-pack:dense">`+
		`<div style="height:30px;grid-column:1"></div><div style="height:90px;grid-column:2"></div><div style="height:20px;grid-column:3"></div><div style="height:10px;grid-column:4"></div><div id=n style="height:10px"></div></div>`, 800)
	wantRect(t, p, "n", 0, 30, 20, 10)
}

// A subgrid in lanes whose tracks are not known yet must not index past them.
func TestLanesNestedSubgridNoPanic(t *testing.T) {
	gridPage(t, `<div style="display:inline-grid-lanes;grid-template-rows:100px auto;gap:20px"><div style="display:grid;grid-template-rows:subgrid;gap:100px;grid-row:span 2">`+
		`<div style="display:grid;grid-template-rows:subgrid;gap:100px;grid-row:span 2"><span>a</span><span>b</span></div><span style="grid-area:2/2">c</span></div></div>`, 800)
}
