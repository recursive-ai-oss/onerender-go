package onerender

import "testing"

// Filter Effects 2 section 3.1: isolation does not make a backdrop root, so
// no group but the filtered box's own may separate a backdrop-filter from what lies behind its isolating
// ancestor.
func TestIsolationIsNotBackdropRoot(t *testing.T) {
	_, l := paintPage(t, `<!doctype html><body style="margin:0"><div style="position:absolute;width:100px;height:100px;background:green"><div style="isolation:isolate"><div style="width:50px;height:50px;backdrop-filter:invert(1)"></div></div></div></body>`)
	if n := listKinds(l, ItemPushGroup); n != 1 {
		t.Fatalf("%d groups, want only the backdrop-filter box's own", n)
	}
}
