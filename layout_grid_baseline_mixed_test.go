package onerender

import "testing"

const mixedBaselineCSS = `<style>
.b{float:left;margin:5px;background:grey;text-orientation:sideways;font-family:Ahem;line-height:1;
  display:grid;grid-auto-flow:row;align-content:start;justify-content:start;align-items:baseline;justify-items:baseline}
.i{border-width:2px 5px 3px 4px;border-style:solid;padding:6px 3px 7px 8px;margin:10px 6px 4px 12px}
.b>:nth-child(1){font-size:24px}.b>:nth-child(2){font-size:32px}
.b>:nth-child(3){font-size:48px}.b>:nth-child(4){font-size:64px}
.lr{writing-mode:vertical-lr}.tb{writing-mode:horizontal-tb}
</style>`

// Boxes of the container's own writing mode share the baseline group of the
// boxes whose blocks stack rightward in a column: they hang on it by the
// end of their margin box, and their own start margin takes no room.
func TestGridJustifyBaselineJoinsParallelBoxesToOrthogonalGroup(t *testing.T) {
	p := newTestPage(t, "<!doctype html><meta charset=utf-8><body style='margin:0'>"+mixedBaselineCSS+
		`<div class=b id=g><div class=i id=a>É</div><div class="i lr" id=b>É</div><div class=i id=c>É</div><div class="i lr" id=d>É</div></div>`, 800, 600)
	wantRect(t, p, "g", 5, 5, 139.2, 296)
	wantRect(t, p, "a", 29, 15, 44, 42)
	wantRect(t, p, "b", 60.6, 71, 52, 50)
	wantRect(t, p, "c", 5, 135, 68, 66)
	wantRect(t, p, "d", 54.2, 215, 84, 82)
}

// In a vertical grid the boxes of the horizontal writing mode share a
// baseline along the grid's inline axis, the alphabetic baseline of their
// first line, so their text lines up down the page.
func TestGridJustifyBaselineHorizontalBoxesInVerticalGrid(t *testing.T) {
	p := newTestPage(t, "<!doctype html><meta charset=utf-8><body style='margin:0'>"+mixedBaselineCSS+
		`<div class="b lr" id=g style="width:350px"><div class="i tb" id=a>É</div><div class="i tb" id=b>É</div><div class="i tb" id=c>É</div><div class="i tb" id=d>É</div></div>`, 800, 600)
	wantRect(t, p, "a", 17, 47, 44, 42)
	wantRect(t, p, "b", 79, 40.6, 52, 50)
	wantRect(t, p, "c", 149, 27.8, 68, 66)
	wantRect(t, p, "d", 235, 15, 84, 82)
}
