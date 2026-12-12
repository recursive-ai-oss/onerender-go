package onerender

import (
	"strings"
	"testing"
)

func timeListTexts(t *testing.T, p *Page, id NodeID, op popOp) string {
	t.Helper()
	pu, ok := p.buildPopup(id)
	if !ok {
		t.Fatal("no popup")
	}
	var out []string
	for _, c := range pu.cells {
		if c.op == op {
			out = append(out, c.text)
		}
	}
	return strings.Join(out, " ")
}

// The time popup opens with the chosen hour and minute in view, and a wheel
// turn or a finger drag over a list reaches every row.
func TestTimePopupScrollsToEveryRow(t *testing.T) {
	p := newTestPage(t, `<body style="margin:20px"><input id=t type=time value="09:41"></body>`, 500, 400)
	tm := byID(t, p, "t")
	p.Focus(tm, FocusOptions{FromKeyboard: true})
	key(p, "ArrowDown", ModAlt)
	if got, want := timeListTexts(t, p, tm, opHour), "05 06 07 08 09 10 11"; got != want {
		t.Fatalf("hours %q, want %q", got, want)
	}
	if got, want := timeListTexts(t, p, tm, opMinute), "38 39 40 41 42 43 44"; got != want {
		t.Fatalf("minutes %q, want %q", got, want)
	}
	pu, _ := p.buildPopup(tm)
	var minX, y float64
	for _, c := range pu.cells {
		if c.op == opMinute {
			minX, y = pu.box.X+c.r.X+c.r.W/2, pu.box.Y+c.r.Y+c.r.H/2
			break
		}
	}
	row := p.popMetricsOf(p.tree.nodes[tm].style).row
	before := timeListTexts(t, p, tm, opMinute)
	p.Wheel(WheelInput{X: minX, Y: y, DY: row})
	if got := timeListTexts(t, p, tm, opMinute); got != "39 40 41 42 43 44 45" {
		t.Fatalf("after a wheel turn %q (was %q)", got, before)
	}
	if _, ok := p.in(), true; p.scrollY != 0 || !ok {
		t.Fatal("the page scrolled")
	}
	for i := 0; i < 20; i++ {
		p.Wheel(WheelInput{X: minX, Y: y, DY: 5, Mode: WheelLine})
	}
	if got := timeListTexts(t, p, tm, opMinute); got != "53 54 55 56 57 58 59" {
		t.Fatalf("at the end %q", got)
	}
	for i := 0; i < 20; i++ {
		p.Wheel(WheelInput{X: minX, Y: y, DY: -5, Mode: WheelLine})
	}
	if got := timeListTexts(t, p, tm, opMinute); got != "00 01 02 03 04 05 06" {
		t.Fatalf("at the start %q", got)
	}
	if v := valueOf(t, p, "t"); v != "09:41" {
		t.Fatalf("scrolling changed the value to %q", v)
	}
	// A finger drag up by two rows shows later rows and picks nothing.
	p.Pointer(PointerInput{Action: PointerDown, X: minX, Y: y, PointerType: PointerTouch})
	p.Pointer(PointerInput{Action: PointerMove, X: minX, Y: y - 2*row - 1, PointerType: PointerTouch})
	p.Pointer(PointerInput{Action: PointerUp, X: minX, Y: y - 2*row - 1, PointerType: PointerTouch})
	if got := timeListTexts(t, p, tm, opMinute); got != "02 03 04 05 06 07 08" {
		t.Fatalf("after a drag %q", got)
	}
	if v := valueOf(t, p, "t"); v != "09:41" {
		t.Fatalf("a drag changed the value to %q", v)
	}
	// A tap still picks a row.
	p.Pointer(PointerInput{Action: PointerDown, X: minX, Y: y, PointerType: PointerTouch})
	p.Pointer(PointerInput{Action: PointerUp, X: minX, Y: y, PointerType: PointerTouch})
	if v := valueOf(t, p, "t"); v == "09:41" {
		t.Fatal("a tap picked nothing")
	}
}
