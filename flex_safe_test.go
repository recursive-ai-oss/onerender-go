package onerender

import "testing"

// A safe position that overflows falls back to start, the container's start
// edge, not to flex-start: in a reversed axis the two are opposite sides
// (CSS Box Alignment 3 section 5.4).
func TestFlexSafeOverflowFallsBackToStartEdge(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;flex-flow:row-reverse;width:90px;height:90px;justify-content:safe flex-start"><div id=a style="flex:0 0 100px;height:10px"></div></div>`+
		`<div style="display:flex;flex-wrap:wrap-reverse;width:90px;height:90px;align-content:safe flex-start"><div id=b style="flex:0 0 100px;height:100px"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 100, 10)
	wantRect(t, p, "b", 0, 90, 100, 100)
}

const flexSquareImg = `data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='16' height='16'%3E%3Crect width='16' height='16'/%3E%3C/svg%3E`

// The automatic minimum size of a replaced flex item with a ratio comes from
// its content size suggestion, which a larger specified width does not raise:
// it follows the definite height, or the cross-size minimum, through the ratio
// (CSS Flexbox 1 section 4.5).
func TestFlexReplacedAutoMinimumUsesContentSuggestion(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;width:0"><img id=a style="width:100px;height:30px" src="`+flexSquareImg+`"></div>`+
		`<div style="display:flex;width:0"><img id=b style="width:100px;max-height:30px;height:60px" src="`+flexSquareImg+`"></div>`+
		`<div style="display:flex;width:0"><img id=c style="width:100px;min-height:30px" src="`+flexSquareImg+`"></div>`, 800)
	wantRect(t, p, "a", 0, 0, 30, 30)
	wantRect(t, p, "b", 0, 30, 30, 30)
	wantRect(t, p, "c", 0, 60, 30, 30)
}

// The flex base size of a replaced item is its content size, which the limits
// on the main axis do not change: min-width only clamps the hypothetical size
// afterwards (CSS Flexbox 1 section 9.2).
func TestFlexReplacedBaseSizeIgnoresMainLimits(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;width:120px"><img id=a style="min-width:100px;flex:1 0 auto" src="`+flexSquareImg+`"><div id=b style="flex:1 0 1px"></div></div>`+
		`<div style="display:flex;flex-direction:column;height:120px;width:50px"><img id=c style="min-height:100px;flex:1 0 auto" src="`+flexSquareImg+`"><div id=d style="flex:1 0 1px"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 100, 100)
	wantRect(t, p, "b", 100, 0, 20, 100)
	wantRect(t, p, "c", 0, 100, 50, 100)
	wantRect(t, p, "d", 0, 200, 50, 20)
}
