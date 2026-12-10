package onerender

import "testing"

// A table in the collapsing borders model has no padding, also when it has no
// cells (CSS 2.2 section 17.6.2).
func TestEmptyCollapsedTableHasNoPadding(t *testing.T) {
	p := flexPage(t, `<table id=a style="border-collapse:collapse;box-sizing:border-box;width:100px;height:100px;padding:100px"></table>`+
		`<table id=b style="border-collapse:collapse;width:100px;height:100px;padding:100px"></table>`, 800)
	wantRect(t, p, "a", 0, 0, 100, 100)
	wantRect(t, p, "b", 0, 100, 100, 100)
}
