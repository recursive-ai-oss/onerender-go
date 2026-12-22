package onerender

import "testing"

// A point on what a control draws inside itself is a point on the control.
func TestHitTestAnswersControlNotItsParts(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans">
<input id=ph style="width:200px;height:30px" placeholder="Select framework"><br>
<input id=v value="hello"><input type=submit id=sb value="Send"><input type=date id=d value="2026-03-04"><br>
<input type=range id=r><input type=file id=f><br>
<textarea id=ta placeholder="notes"></textarea><select id=s><option>one</select>`, 500, 300)
	ph := byID(t, p, "ph")
	if got := p.ElementFromPoint(100, 16); got != ph {
		t.Errorf("ElementFromPoint over a placeholder = %d, want the input %d", got, ph)
	}
	for y := 1.0; y < 120; y += 3 {
		for x := 1.0; x < 500; x += 3 {
			all := p.ElementsFromPoint(x, y)
			seen := map[NodeID]bool{}
			for _, id := range all {
				if p.tree.nodes[id].synth || !p.DOMNode(id).Valid() || seen[id] {
					t.Fatalf("(%v,%v): ElementsFromPoint = %v: %d is a control's part or repeated", x, y, all, id)
				}
				seen[id] = true
			}
			h, ok := p.HitTest(x, y)
			if !ok || !p.DOMNode(h.Element).Valid() || h.IsText && !p.DOMNode(h.Text).Valid() {
				t.Fatalf("(%v,%v): HitTest = %+v", x, y, h)
			}
			c, ok := p.CaretFromPoint(x, y)
			if !ok || !p.DOMNode(c.Element).Valid() || c.InText && !p.DOMNode(c.Text).Valid() {
				t.Fatalf("(%v,%v): CaretFromPoint = %+v", x, y, c)
			}
		}
	}
	v := byID(t, p, "v")
	r, _ := p.BoundingClientRect(v)
	if c, _ := p.CaretFromPoint(r.X+r.W-3, r.Y+r.H/2); c.Element != v || c.InText || c.Offset != 5 {
		t.Errorf("caret past the value = %+v, want the input %d at offset 5", c, v)
	}
	var target NodeID
	p.AddEventListener(ph, "pointerdown", func(e *Event) { target = e.Target }, ListenerOptions{})
	p.Pointer(PointerInput{Action: PointerDown, X: 10, Y: 16})
	if target != ph {
		t.Errorf("pointerdown on a placeholder targets %d, want %d", target, ph)
	}
}

// A caret over the label of an input button is in what holds the button, and a
// click on a slider's thumb changes nothing.
func TestCaretOnInputButtonAndStillSliderClick(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><div id=w><input type=submit value="Send now" style="width:200px;height:30px"></div><input type=range id=r style="width:200px;margin:0">`, 400, 200)
	if c, _ := p.CaretFromPoint(100, 15); c.Element != byID(t, p, "w") || c.InText {
		t.Errorf("caret over a button label = %+v, want the div %d", c, byID(t, p, "w"))
	}
	r := byID(t, p, "r")
	changes := 0
	p.AddEventListener(r, "change", func(*Event) { changes++ }, ListenerOptions{})
	b, _ := p.BoundingClientRect(r)
	for i, x := range []float64{b.X + b.W/2, b.X + b.W - 2} {
		p.Pointer(PointerInput{Action: PointerDown, X: x, Y: b.Y + b.H/2})
		p.Pointer(PointerInput{Action: PointerUp, X: x, Y: b.Y + b.H/2})
		if changes != i {
			t.Errorf("after click %d: %d change events, want %d", i, changes, i)
		}
	}
}
