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

// The time popup opens with the chosen hour and minute at the head of their
// lists, which go round, and a wheel turn or a finger drag over a list reaches
// every row.
func TestTimePopupScrollsToEveryRow(t *testing.T) {
	p := newTestPage(t, `<body style="margin:20px"><input id=t type=time value="09:41"></body>`, 500, 400)
	tm := byID(t, p, "t")
	p.Focus(tm, FocusOptions{FromKeyboard: true})
	key(p, "ArrowDown", ModAlt)
	if got, want := timeListTexts(t, p, tm, opHour), "09 10 11 12 01 02 03"; got != want {
		t.Fatalf("hours %q, want %q", got, want)
	}
	if got, want := timeListTexts(t, p, tm, opMinute), "41 42 43 44 45 46 47"; got != want {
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
	const row = timeCellH
	before := timeListTexts(t, p, tm, opMinute)
	p.Wheel(WheelInput{X: minX, Y: y, DY: row})
	if got := timeListTexts(t, p, tm, opMinute); got != "42 43 44 45 46 47 48" {
		t.Fatalf("after a wheel turn %q (was %q)", got, before)
	}
	if _, ok := p.in(), true; p.scrollY != 0 || !ok {
		t.Fatal("the page scrolled")
	}
	// Sixty lines on, a list is where it began.
	seen := map[string]bool{}
	for range 60 {
		for _, v := range strings.Fields(timeListTexts(t, p, tm, opMinute)) {
			seen[v] = true
		}
		p.Wheel(WheelInput{X: minX, Y: y, DY: 1, Mode: WheelLine})
	}
	if got := timeListTexts(t, p, tm, opMinute); got != "42 43 44 45 46 47 48" || len(seen) != 60 {
		t.Fatalf("after a whole turn %q, %d rows seen", got, len(seen))
	}
	p.Wheel(WheelInput{X: minX, Y: y, DY: -43, Mode: WheelLine})
	if got := timeListTexts(t, p, tm, opMinute); got != "59 00 01 02 03 04 05" {
		t.Fatalf("back past the start %q", got)
	}
	if v := valueOf(t, p, "t"); v != "09:41" {
		t.Fatalf("scrolling changed the value to %q", v)
	}
	// A finger drag up by two rows shows later rows and picks nothing.
	p.Pointer(PointerInput{Action: PointerDown, X: minX, Y: y, PointerType: PointerTouch})
	p.Pointer(PointerInput{Action: PointerMove, X: minX, Y: y - 2*row - 1, PointerType: PointerTouch})
	p.Pointer(PointerInput{Action: PointerUp, X: minX, Y: y - 2*row - 1, PointerType: PointerTouch})
	if got := timeListTexts(t, p, tm, opMinute); got != "01 02 03 04 05 06 07" {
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
