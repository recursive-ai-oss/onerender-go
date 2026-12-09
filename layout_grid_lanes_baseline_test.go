package onerender

import "testing"

const lanesBaselineCSS = `<style>
.c{display:flex;align-items:first baseline;font:16px/1 Ahem}
.l{display:grid-lanes;grid-template-columns:100px 100px 100px}
.l>div{background:#ccc}
</style>`

// The first baseline of a grid lanes container comes from the first item that
// has a line of text: an empty first item only has a synthesized one.
func TestLanesFirstBaselineSkipsEmptyFirstItem(t *testing.T) {
	p := newTestPage(t, "<!doctype html><body style='margin:0'>"+lanesBaselineCSS+
		`<div class=c><div id=t>XX</div><div class=l id=l><div style="height:20px"></div><div style="height:40px">XX</div></div></div>`, 800, 600)
	wantRect(t, p, "t", 0, 0, 32, 16)
}

// An item that spans several lanes does not take part in baseline sharing, so
// the container takes its first baseline from the first single-lane item.
func TestLanesFirstBaselineIgnoresSpanningItem(t *testing.T) {
	p := newTestPage(t, "<!doctype html><body style='margin:0'>"+lanesBaselineCSS+
		`<div class=c><div id=t>XX</div><div class=l id=l><div style="grid-column:1/3;font-size:32px;height:60px">XX</div><div style="grid-column:3;height:40px">XX</div></div></div>`, 800, 600)
	wantRect(t, p, "t", 0, 0, 32, 16)
}
