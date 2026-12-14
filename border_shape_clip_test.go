package onerender

import "testing"

// Content of a box whose border-shape is one rounded shape is clipped to the
// inner edge of the border, the same rounded rectangle the border is drawn
// from (CSS Borders 4 section 7.5.3), so no sliver of the page shows between
// the content and the border along the curve.
func TestBorderShapeStrokeClipsContentToBorderInnerEdge(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;padding:20px"><div style="width:100px;height:100px;border:10px solid black;border-shape:circle(50%);overflow:hidden"><div style="height:100%;background:lime"></div></div></body>`, 400, 300)
	var l DisplayList
	if err := p.Paint(&l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range l.Items() {
		if it.Kind == ItemPushClipRRect && it.Rect == (Rect{30, 30, 100, 100}) && it.Radii[0] == 50 {
			found = true
		}
	}
	if !found {
		t.Fatal("no rounded clip at the inner edge of the border (30,30 100x100, radius 50)")
	}
}
