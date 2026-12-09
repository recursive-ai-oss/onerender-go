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

// A cell holding a block-level table aligns on that table's first row, like
// any other cell content with a baseline.
func TestCellWithBlockTableAlignsOnItsFirstRow(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/20px sans-serif"><div style="display:table"><div style="display:table-row"><div style="display:table-cell"><div id=t style="display:table"><div style="display:table-row"><div style="display:table-cell">x</div></div></div></div><div style="display:table-cell;padding-top:10px">y</div></div></div></body>`, 400, 200)
	if r := rectOf(t, p, "t"); r.Y != 10 {
		t.Fatalf("inner table at y=%v, want 10 (the other cell's top padding)", r.Y)
	}
}
