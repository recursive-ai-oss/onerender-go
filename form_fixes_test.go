package onerender

import (
	"math"
	"testing"
)

// A control's built-in size scales with the zoom of the element, as the
// lengths an author writes do (CSS Viewport zoom).
func TestBuiltInControlSizesFollowZoom(t *testing.T) {
	for _, tag := range []string{
		`<input id=x type=color>`, `<input id=x type=checkbox>`, `<input id=x type=radio>`, `<input id=x type=range>`,
		`<select id=x><option>a</select>`, `<input id=x type=file>`, `<input id=x type=date>`, `<input id=x type=time>`,
		`<input id=x type=range list=dl><datalist id=dl><option value=1></datalist>`, `<input id=x type=number min=0 max=1000>`,
		`<input id=x type=datetime-local>`,
	} {
		var r [2]Rect
		for i, z := range []string{"1", "2"} {
			p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><div style="zoom:`+z+`">`+tag+`</div>`, 800, 400)
			r[i] = p.Rects(byID(t, p, "x"))[0]
		}
		if math.Abs(r[1].W-2*r[0].W) > 3 || math.Abs(r[1].H-2*r[0].H) > 3 {
			t.Errorf("%s: %vx%v at zoom 1 but %vx%v at zoom 2", tag, r[0].W, r[0].H, r[1].W, r[1].H)
		}
	}
}

// Shift+Tab in a page with one tab stop leaves the page: handing focus back
// would put it on the control just left.
func TestShiftTabLeavesPageWithOneStop(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><input id=one>`, 400, 300)
	one := byID(t, p, "one")
	p.Focus(one, FocusOptions{FromKeyboard: true})
	p.KeyDown(KeyInput{Key: "Tab", Modifiers: ModShift})
	p.KeyUp(KeyInput{Key: "Tab", Modifiers: ModShift})
	if p.Focused() != NoNode {
		t.Fatalf("focus is on %v, want the page left", p.Focused())
	}
	keys(p, "Tab")
	if p.Focused() != one {
		t.Fatalf("Tab did not come back to the only stop")
	}
}

// A disabled control gets pointer events but no mouse or click events, and an
// input inside a datalist reports its validity flags.
func TestDisabledControlPointerAndDatalistValidity(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><button id=b disabled>x</button><datalist><input id=v required></datalist><input id=c type=color value=red>`, 400, 300)
	var ev []string
	for _, ty := range []string{"pointerdown", "mousedown", "mouseup", "click", "pointerup"} {
		p.AddEventListener(NodeDocument, ty, func(e *Event) { ev = append(ev, e.Type) }, ListenerOptions{Capture: true})
	}
	r := p.Rects(byID(t, p, "b"))[0]
	p.Pointer(PointerInput{Action: PointerDown, X: r.X + 2, Y: r.Y + 2})
	p.Pointer(PointerInput{Action: PointerUp, X: r.X + 2, Y: r.Y + 2})
	if len(ev) != 2 || ev[0] != "pointerdown" || ev[1] != "pointerup" {
		t.Fatalf("events %v", ev)
	}
	if _, f := p.Validity(byID(t, p, "v")); f&ValidityValueMissing == 0 {
		t.Fatalf("validity flags %v", f)
	}
	if s, _ := p.State(byID(t, p, "c")); s.Value != "#ff0000" {
		t.Fatalf("colour value %q", s.Value)
	}
}

// A click in the padding of a text area lands in the line nearest to it.
func TestTextareaPaddingClickLandsInNearestLine(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><textarea id=ta rows=3 cols=20 style="padding:10px">line one
line two
line three</textarea>`, 400, 300)
	ta := byID(t, p, "ta")
	r := p.Rects(ta)[0]
	p.Pointer(PointerInput{Action: PointerDown, X: r.X + 5, Y: r.Y + 3})
	p.Pointer(PointerInput{Action: PointerUp, X: r.X + 5, Y: r.Y + 3})
	if s, _ := p.State(ta); s.SelectionStart != 0 {
		t.Fatalf("top padding caret %d", s.SelectionStart)
	}
	p.Pointer(PointerInput{Action: PointerDown, X: r.X + 5, Y: r.Y + 11 + 15 + 5})
	p.Pointer(PointerInput{Action: PointerUp, X: r.X + 5, Y: r.Y + 11 + 15 + 5})
	if s, _ := p.State(ta); s.SelectionStart != 9 {
		t.Fatalf("left padding beside line two: caret %d, want 9", s.SelectionStart)
	}
}

// Default ignorable characters take no room.
func TestDefaultIgnorableCharactersTakeNoRoom(t *testing.T) {
	width := func(s string) float64 {
		p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><span id=x>`+s+`</span>`, 400, 100)
		return p.Rects(byID(t, p, "x"))[0].W
	}
	if a, b := width("ab"), width("a&#xFE0F;&#x200D;&#x2060;&#xAD;b"); math.Abs(a-b) > 0.01 {
		t.Fatalf("ab is %v wide, with ignorables %v", a, b)
	}
}
