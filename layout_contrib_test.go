package onerender

import "testing"

func TestFixedTablePercentageWidthFlexItemsShareTheContainer(t *testing.T) {
	// Observed in browsers: the max-content size of a table-layout: fixed
	// table with a percentage width is unbounded, so flex items that wrap
	// such tables start from a huge base size and shrink to equal shares
	// of the container, where an auto-layout table collapses to its borders.
	p := flexPage(t, `<style>.t{display:table;width:100%;height:30px;box-sizing:border-box;border:1px solid}.f{table-layout:fixed}</style>
<div style="display:flex;width:300px"><div id=a><div class="t f"></div></div><div id=b><div class="t f"></div></div></div>
<div style="display:flex;width:300px"><div id=c><div class=t></div></div><div id=d><div class=t></div></div></div>
<div style="display:flex;width:300px"><div id=e><div class="t f" style="width:50%"></div></div><div id=g><div style="width:100px;height:30px"></div></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 150, 30)
	wantRect(t, p, "b", 150, 0, 150, 30)
	if r := rectOf(t, p, "c"); !near(r.W, 2) {
		t.Errorf("auto-layout wrapper is %v wide, want 2", r.W)
	}
	// The sibling cannot shrink below its content, so the wrapper takes the rest.
	wantRect(t, p, "e", 0, 60, 200, 30)
	wantRect(t, p, "g", 200, 60, 100, 30)
}
