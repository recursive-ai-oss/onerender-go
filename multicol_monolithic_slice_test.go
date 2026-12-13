package onerender

import "testing"

// A monolithic box taller than the columns of a container with a set height
// is cut by the column edges: one slice in each column it reaches (CSS
// Fragmentation 3 section 4.1).
func TestMonolithicBoxTallerThanColumnsIsSliced(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="columns:3 40px;column-gap:0;width:120px;height:100px"><div id=t style="contain:size;height:200px"></div></div>`, 500, 400)
	rs := p.Rects(byID(t, p, "t"))
	want := []Rect{{0, 0, 40, 100}, {40, 0, 40, 100}}
	if len(rs) != len(want) {
		t.Fatalf("rects = %v, want %v", rs, want)
	}
	for i := range want {
		if rs[i] != want[i] {
			t.Errorf("slice %d = %v, want %v", i, rs[i], want[i])
		}
	}
}
