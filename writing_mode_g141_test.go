package onerender

import "testing"

// An empty inline-block has no baseline of its own, so in a vertical line of
// upright-capable text it is centred on the central baseline and adds nothing
// to the line's thickness when it is as thick as the line (CSS Writing Modes 4
// section 4.1).
func TestVerticalEmptyInlineBlockCentral(t *testing.T) {
	for _, side := range []string{"right", "left"} {
		p := newTestPage(t, `<body style="margin:0;font:50px/1 Ahem"><div id=d style="writing-mode:vertical-rl;height:200px"><span id=s style="display:inline-block;height:50px;border-`+side+`:50px solid green"></span>TL</div></body>`, 400, 300)
		if r := rectOf(t, p, "d"); r.W != 50 {
			t.Errorf("%s: line thickness %v, want 50", side, r.W)
		}
	}
}

// An inline box whose writing mode runs along the other axis than its
// parent's is an atomic inline with columns of its own, not text rotated in
// place.
func TestOrthogonalInlineIsAtomic(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/1 Ahem"><div id=d style="width:60px;height:60px;white-space:pre"><span id=s style="writing-mode:vertical-rl">123
 56
7  </span></div></body>`, 400, 300)
	wantRect(t, p, "s", 0, 0, 60, 60)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var m []Matrix
	for _, it := range l.Items() {
		if it.Kind == ItemPushTransform {
			m = append(m, it.Matrix)
		}
	}
	want := []Matrix{{0, 1, -1, 0, 60, 0}, {0, 1, -1, 0, 40, 0}, {0, 1, -1, 0, 20, 0}}
	if len(m) != 3 || m[0] != want[0] || m[1] != want[1] || m[2] != want[2] {
		t.Fatalf("line transforms %v, want %v", m, want)
	}
}

// A cell that spans several columns takes the background of the column it
// starts in, which in a sideways-lr table is counted from the bottom, where
// the inline axis begins.
func TestSidewaysLrColumnBackground(t *testing.T) {
	p := newTestPage(t, `<style>table{writing-mode:sideways-lr;border-spacing:0;margin:0}td{padding:0;width:20px;height:20px}</style><body style="margin:0"><table><col style="background:#0f0"><col style="background:#f00"><col style="background:#00f"><tr><td colspan=2 style="height:40px"><td></table>`, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	// The last fill over a point is the colour shown there.
	var c Color
	for _, it := range l.Items() {
		if it.Kind == ItemFillRect && it.Rect.Y <= 55 && 55 < it.Rect.Y+it.Rect.H {
			c = it.Paint.Color
		}
	}
	if c.G != 1 || c.R != 0 || c.B != 0 {
		t.Errorf("spanning cell shows %+v, want the first column's green", c)
	}
}
