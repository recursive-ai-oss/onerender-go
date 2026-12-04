package onerender

import "testing"

// A float that starts in a column but reaches past its end does not fit in
// the room left, so it moves to the next column and the columns balance to
// a height where it fits (CSS Fragmentation 3 section 3.2).
func TestMulticolFloatAtColumnEndBalances(t *testing.T) {
	p := regressPage(t, `<div id=m style="width:300px;column-count:3;column-gap:10px;font:16px/20px 'Liberation Sans'">`+
		`<p id=a style="margin:0">Lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor Lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor</p>`+
		`<div id=f style="float:left;width:30px;height:30px"></div>`+
		`<p id=b style="margin:10px 0">Lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor</p></div>`, 400, 600)
	if r := rectOf(t, p, "m"); !near(r.H, 180) {
		t.Errorf("columns height = %v, want 180", r.H)
	}
	if r := rectOf(t, p, "f"); !near(r.Y, 140) {
		t.Errorf("float y = %v, want 140", r.Y)
	}
}
