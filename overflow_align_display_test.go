package onerender

import "testing"

// A cell that spans a collapsed row takes the height of the rows that stay
// and lets its content overflow (observed in browsers).
func TestTableCellSpanningCollapsedRowKeepsRowHeight(t *testing.T) {
	p := newTestPage(t, `<table id=t cellspacing=0 cellpadding=0 style="border-collapse:separate"><tr style="height:30px"><td rowspan=2><div style="height:60px;width:10px"></div></td></tr><tr style="visibility:collapse"></tr></table>`, 400, 300)
	if r := rectOf(t, p, "t"); !near(r.H, 30) {
		t.Errorf("table height = %v, want 30", r.H)
	}
}

// A button, fieldset or textarea written display: inline is an atomic
// inline-level box, so its width applies (CSS Display 3 section 2.2).
func TestInlineFieldsetIsAtomic(t *testing.T) {
	p := newTestPage(t, `<div><fieldset id=f style="display:inline;width:40px;height:20px;margin:0;padding:0;border:0"></fieldset></div>`, 400, 300)
	if r := rectOf(t, p, "f"); !near(r.W, 40) || !near(r.H, 20) {
		t.Errorf("fieldset box = %vx%v, want 40x20", r.W, r.H)
	}
}

// display: flow-root list-item is block level and a formatting context root.
func TestFlowRootListItemIsBlock(t *testing.T) {
	p := newTestPage(t, `<div style="width:200px"><span id=s style="display:flow-root list-item">x</span></div>`, 400, 300)
	if r := rectOf(t, p, "s"); !near(r.W, 200) {
		t.Errorf("width = %v, want 200", r.W)
	}
}

// align-content: end moves the static position of an out-of-flow box when it
// is the only content (CSS Box Alignment 3 section 5).
func TestAlignContentEndMovesStaticPositionOfAbsolute(t *testing.T) {
	p := newTestPage(t, `<div style="position:relative;width:100px;height:100px;align-content:end"><div id=a style="position:absolute;width:50px;height:50px"></div></div>`, 400, 300)
	base := rectOf(t, p, "a")
	if !near(base.Y, 108) {
		t.Errorf("abs y = %v, want 108 (container at 8, box at its end)", base.Y)
	}
}
