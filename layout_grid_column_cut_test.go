package onerender

import "testing"

// A grid container that a column break cuts between its rows ends with the
// row before the break; it does not fill the column the way a block that
// carries on does. A break through an item still fills it.
func TestGridCutBetweenRowsEndsAtTheRow(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}</style><div style="columns:2;column-gap:0;column-fill:auto;width:200px;height:120px;font:20px/1 Ahem"><div id=g style="display:grid;grid-template-rows:100px 100px;grid-template-columns:50px"><div>A<br>B</div><div style="grid-row:2">A<br>B</div></div></div>`, 800, 600)
	fr := p.fragIndex()[byID(t, p, "g")]
	if len(fr) != 2 {
		t.Fatalf("pieces %d, want 2", len(fr))
	}
	if !near(fr[0].f.H, 100) {
		t.Errorf("first piece %v tall, want 100 (the row)", fr[0].f.H)
	}
}

func TestGridCutThroughAnItemFillsTheColumn(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}</style><div style="columns:2;column-gap:0;column-fill:auto;width:200px;height:120px"><div id=g style="display:grid;grid-template-columns:50px"><div><div style="height:100px"></div><div style="height:100px"></div></div></div></div>`, 800, 600)
	fr := p.fragIndex()[byID(t, p, "g")]
	if len(fr) != 2 || !near(fr[0].f.H, 120) {
		t.Errorf("pieces %d, first %v, want 2 and 120", len(fr), fr[0].f.H)
	}
}
