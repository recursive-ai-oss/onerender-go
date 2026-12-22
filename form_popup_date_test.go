package onerender

import (
	"strings"
	"testing"
	"time"
)

// openDatePopup loads one date or time control, sets today and opens its popup
// from the keyboard.
func openDatePopup(t *testing.T, input string) (*Page, NodeID) {
	t.Helper()
	p := newTestPage(t, `<body style="margin:20px">`+input+`</body>`, 600, 500)
	p.SetToday(time.Date(2024, 2, 15, 0, 0, 0, 0, time.UTC))
	d := byID(t, p, "d")
	p.Focus(d, FocusOptions{FromKeyboard: true})
	key(p, "ArrowDown", ModAlt)
	if st, _ := p.State(d); !st.Open {
		t.Fatalf("Alt+Down did not open %s", input)
	}
	return p, d
}

func popupOf(t *testing.T, p *Page, id NodeID) popup {
	t.Helper()
	pu, ok := p.buildPopup(id)
	if !ok {
		t.Fatal("no popup")
	}
	return pu
}

// popupCell is the first cell with an operation and, where text is not empty,
// that text.
func popupCell(t *testing.T, p *Page, id NodeID, op popOp, text string) popCell {
	t.Helper()
	for _, c := range popupOf(t, p, id).cells {
		if c.op == op && (text == "" || c.text == text) {
			return c
		}
	}
	t.Fatalf("no cell with operation %d and text %q", op, text)
	return popCell{}
}

func clickCell(t *testing.T, p *Page, id NodeID, c popCell) {
	t.Helper()
	box := popupOf(t, p, id).box
	x, y := box.X+c.r.X+c.r.W/2, box.Y+c.r.Y+c.r.H/2
	p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y})
}

func clickPopup(t *testing.T, p *Page, id NodeID, op popOp, text string) {
	t.Helper()
	clickCell(t, p, id, popupCell(t, p, id, op, text))
}

func popupTitle(t *testing.T, p *Page, id NodeID) string {
	t.Helper()
	return popupCell(t, p, id, opTitle, "").text
}

// The popups have fixed sizes and positions whatever the control's font: these
// are the figures measured on browser pixels.
func TestDatePopupGeometry(t *testing.T) {
	type at struct {
		op   popOp
		text string
		r    Rect
	}
	for _, tc := range []struct {
		input      string
		w, h       float64
		borderless bool
		cells      []at
	}{
		{`<input id=d type=date value=2024-02-14>`, 218, 281, false, []at{
			{opPrev, "", Rect{147, 11, 28, 24}},
			{opNext, "", Rect{179, 11, 28, 24}},
			{opDay, "28", Rect{11, 74, 28, 28}}, // 28 January, the first day shown
			{opDay, "14", Rect{95, 130, 28, 28}},
		}},
		{`<input id=d type=date value=2024-02-14 style="font-size:28px">`, 218, 281, false, []at{
			{opDay, "14", Rect{95, 130, 28, 28}},
		}},
		{`<input id=d type=week value=2024-W07>`, 266, 281, false, []at{
			{opPrev, "", Rect{195, 11, 28, 24}},
			{opDay, "28", Rect{59, 74, 28, 28}},
		}},
		{`<input id=d type=month value=2024-02>`, 232, 182, false, []at{
			{opMonth, "Jan", Rect{12, 38, 48, 34}},
			{opMonth, "Feb", Rect{61, 38, 48, 34}},
			{opMonth, "Dec", Rect{158, 106, 48, 34}},
			{opPrev, "", Rect{207, 12, 24, 51}},
			{opNext, "", Rect{207, 93, 24, 51}},
		}},
		{`<input id=d type=time value="14:30">`, 172, 260, false, []at{
			{opHour, "02", Rect{4, 4, 52, 36}},
			{opMinute, "30", Rect{60, 4, 52, 36}},
			{opAMPM, "PM", Rect{116, 4, 52, 36}},
		}},
		{`<input id=d type=datetime-local value="2024-02-14T14:30">`, 392, 282, true, []at{
			{opDay, "14", Rect{95, 130, 28, 28}},
			{opHour, "02", Rect{222, 15, 52, 36}},
			{opAMPM, "PM", Rect{334, 15, 52, 36}},
		}},
	} {
		p, d := openDatePopup(t, tc.input)
		pu := popupOf(t, p, d)
		r, _ := p.BoundingClientRect(d)
		want := Rect{pu.box.X, pu.box.Y, tc.w, tc.h}
		if pu.box != want || pu.borderless != tc.borderless {
			t.Errorf("%s: box %v borderless %v, want %vx%v %v", tc.input, pu.box, pu.borderless, tc.w, tc.h, tc.borderless)
		}
		// Under the control, its corner on a whole pixel.
		if x, y := pu.box.X-r.X, pu.box.Y-(r.Y+r.H); x < -0.5 || x > 0.5 || y < -0.5 || y > 0.5 {
			t.Errorf("%s: popup at %v,%v, control %v", tc.input, pu.box.X, pu.box.Y, r)
		}
		for _, a := range tc.cells {
			if got := popupCell(t, p, d, a.op, a.text).r; got != a.r {
				t.Errorf("%s: cell %d %q at %v, want %v", tc.input, a.op, a.text, got, a.r)
			}
		}
	}
}

// What a popup paints is what it hits: the centre of every cell that does
// something picks that cell, and no cell leaves the box.
func TestDatePopupCellsAreHit(t *testing.T) {
	check := func(name string, p *Page, d NodeID) {
		t.Helper()
		pu := popupOf(t, p, d)
		n := 0
		for i, c := range pu.cells {
			if c.r.X < 0 || c.r.Y < 0 || c.r.X+c.r.W > pu.box.W || c.r.Y+c.r.H > pu.box.H {
				t.Errorf("%s: cell %d (%q) at %v leaves the box %vx%v", name, i, c.text, c.r, pu.box.W, pu.box.H)
			}
			if c.op == opNone {
				continue
			}
			n++
			_, _, _, got, inside := p.pickerCellAt(pu.box.X+c.r.X+c.r.W/2, pu.box.Y+c.r.Y+c.r.H/2)
			if !inside || got != i {
				t.Errorf("%s: the centre of cell %d (%d %q) picks cell %d", name, i, c.op, c.text, got)
			}
		}
		if n < 9 {
			t.Errorf("%s: only %d cells to press", name, n)
		}
	}
	for _, in := range []string{
		`<input id=d type=date value=2024-02-14>`,
		`<input id=d type=week value=2024-W07>`,
		`<input id=d type=month value=2024-02>`,
		`<input id=d type=time value="14:30">`,
		`<input id=d type=time value="14:30:15" step=1>`,
		`<input id=d type=datetime-local value="2024-02-14T14:30">`,
	} {
		p, d := openDatePopup(t, in)
		check(in, p, d)
		if strings.Contains(in, "type=date ") {
			clickPopup(t, p, d, opTitle, "")
			check(in+" month list", p, d)
		}
	}
}

func TestDatePopupMonthList(t *testing.T) {
	p, d := openDatePopup(t, `<input id=d type=date value=2024-02-14>`)
	clickPopup(t, p, d, opTitle, "")
	if got := popupCell(t, p, d, opMonth, "Feb"); !got.sel {
		t.Error("the month shown is not marked in the list")
	}
	clickPopup(t, p, d, opNext, "") // the arrows step years here
	if got := popupTitle(t, p, d); got != "February 2025" {
		t.Fatalf("after the next arrow the title is %q", got)
	}
	clickPopup(t, p, d, opMonth, "Jun")
	if got := popupTitle(t, p, d); got != "June 2025" {
		t.Fatalf("after picking June the title is %q", got)
	}
	if v := valueOf(t, p, "d"); v != "2024-02-14" {
		t.Fatalf("choosing a month changed the value to %q", v)
	}
	// The keyboard is on the same day of the month chosen.
	key(p, "ArrowRight")
	key(p, "Enter")
	if v := valueOf(t, p, "d"); v != "2025-06-15" {
		t.Errorf("Right then Enter gave %q", v)
	}

	// Escape only leaves the month list; another key leaves it and moves.
	p, d = openDatePopup(t, `<input id=d type=date value=2024-02-14>`)
	clickPopup(t, p, d, opTitle, "")
	key(p, "Escape")
	if st, _ := p.State(d); !st.Open || p.control(d).pop.months {
		t.Fatal("Escape closed the calendar, not only the month list")
	}
	clickPopup(t, p, d, opTitle, "")
	key(p, "ArrowDown")
	if v := valueOf(t, p, "d"); v != "2024-02-21" || p.control(d).pop.months {
		t.Errorf("Down from the month list gave %q", v)
	}
}

func TestMonthPopupYears(t *testing.T) {
	p, d := openDatePopup(t, `<input id=d type=month value=2024-02>`)
	year := func() string { return popupOf(t, p, d).cells[0].text }
	clickPopup(t, p, d, opNext, "") // the track below the thumb
	clickPopup(t, p, d, opNext, "")
	clickPopup(t, p, d, opPrev, "") // the track above it
	if got := year(); got != "2025" {
		t.Fatalf("year %q after the scroll track", got)
	}
	box := popupOf(t, p, d).box
	x, y := box.X+box.W/2, box.Y+box.H/2
	p.Wheel(WheelInput{X: x, Y: y, DY: 100})
	p.Wheel(WheelInput{X: x, Y: y, DY: -3, Mode: WheelLine})
	p.Wheel(WheelInput{X: x, Y: y, DY: -200})
	if got := year(); got != "2023" {
		t.Fatalf("year %q after the wheel", got)
	}
	if v := valueOf(t, p, "d"); v != "2024-02" || p.scrollY != 0 {
		t.Fatalf("scrolling the years gave value %q and page offset %v", v, p.scrollY)
	}
	clickPopup(t, p, d, opMonth, "Nov")
	if v := valueOf(t, p, "d"); v != "2023-11" {
		t.Errorf("picked %q", v)
	}
}

func TestWeekNumberCells(t *testing.T) {
	p, d := openDatePopup(t, `<input id=d type=week value=2024-W07>`)
	var numbers []string
	for _, c := range popupOf(t, p, d).cells {
		if c.op == opDay && c.r.X == 11 {
			if want := (Rect{11, float64(74 + 28*len(numbers)), 47, 28}); c.r != want {
				t.Errorf("week number %s at %v, want %v", c.text, c.r, want)
			}
			numbers = append(numbers, c.text)
		}
	}
	if got := strings.Join(numbers, " "); got != "5 6 7 8 9 10" {
		t.Fatalf("week numbers %q", got)
	}
	// The days of the same text come first, so find the number by its column.
	for _, c := range popupOf(t, p, d).cells {
		if c.op == opDay && c.r.X == 11 && c.text == "9" {
			clickCell(t, p, d, c)
			break
		}
	}
	if v := valueOf(t, p, "d"); v != "2024-W09" {
		t.Errorf("week number 9 picked %q", v)
	}
	if st, _ := p.State(d); st.Open {
		t.Error("choosing a week leaves the calendar open")
	}
}

func TestDatePopupDisabledArrowsAndToday(t *testing.T) {
	// Today is 2024-02-15: outside the range, so Today and both arrows are off.
	p, d := openDatePopup(t, `<input id=d type=date value=2024-05-14 min=2024-05-10 max=2024-05-20>`)
	for _, op := range []popOp{opPrev, opNext, opToday} {
		if !popupCell(t, p, d, op, "").dis {
			t.Errorf("operation %d is not disabled", op)
		}
		clickPopup(t, p, d, op, "")
	}
	if v, got := valueOf(t, p, "d"), popupTitle(t, p, d); v != "2024-05-14" || got != "May 2024" {
		t.Errorf("disabled buttons gave value %q, month %q", v, got)
	}
	p, d = openDatePopup(t, `<input id=d type=date value=2024-03-14 min=2024-02-10 max=2024-03-20>`)
	if popupCell(t, p, d, opPrev, "").dis || !popupCell(t, p, d, opNext, "").dis || popupCell(t, p, d, opToday, "").dis {
		t.Error("in the range's last month only the next arrow is off")
	}
	clickPopup(t, p, d, opToday, "")
	if v := valueOf(t, p, "d"); v != "2024-02-15" {
		t.Errorf("Today gave %q", v)
	}
	p, d = openDatePopup(t, `<input id=d type=month value=2024-05 min=2024-05>`)
	if !popupCell(t, p, d, opToday, "This month").dis {
		t.Error("This month before min is not disabled")
	}
}

func TestTimePopupSeconds(t *testing.T) {
	column := func(p *Page, d NodeID) string {
		var out []string
		for _, c := range popupOf(t, p, d).cells {
			if c.op == opSecond {
				out = append(out, c.text)
			}
		}
		return strings.Join(out, " ")
	}
	// With a step of a minute the value's seconds are the only choice.
	p, d := openDatePopup(t, `<input id=d type=time value="10:15:30">`)
	if pu := popupOf(t, p, d); pu.box.W != 228 || column(p, d) != "30" {
		t.Fatalf("width %v, seconds %q", pu.box.W, column(p, d))
	}
	p, d = openDatePopup(t, `<input id=d type=time value="10:15:30" step=1>`)
	if got := column(p, d); got != "30 31 32 33 34 35 36" {
		t.Fatalf("seconds %q", got)
	}
	key(p, "ArrowRight")
	key(p, "ArrowRight")
	key(p, "ArrowDown")
	if v := valueOf(t, p, "d"); v != "10:15:31" {
		t.Errorf("Down in the seconds gave %q", v)
	}
	clickPopup(t, p, d, opSecond, "34")
	if v := valueOf(t, p, "d"); v != "10:15:34" {
		t.Errorf("clicking a second gave %q", v)
	}
}

// The columns of a time list go round under the arrow keys, and scroll only
// as far as needed to show the choice.
func TestTimePopupArrowsWrap(t *testing.T) {
	p, d := openDatePopup(t, `<input id=d type=time value="11:59">`)
	shown := func(op popOp) string {
		var out []string
		for _, c := range popupOf(t, p, d).cells {
			if c.op == op {
				out = append(out, c.text)
			}
		}
		return strings.Join(out, " ")
	}
	press := func(k, want string) {
		t.Helper()
		key(p, k)
		if v := valueOf(t, p, "d"); v != want {
			t.Fatalf("%s gave %q, want %q", k, v, want)
		}
	}
	press("ArrowDown", "00:59") // hour 11 -> 12
	press("ArrowDown", "01:59") // 12 -> 1
	press("ArrowUp", "00:59")
	key(p, "ArrowRight")
	press("ArrowDown", "00:00") // minute 59 -> 00
	press("ArrowUp", "00:59")
	if got := shown(opMinute); got != "59 00 01 02 03 04 05" {
		t.Errorf("a choice in view scrolled the list: %q", got)
	}
	press("ArrowUp", "00:58")
	if got := shown(opMinute); got != "58 59 00 01 02 03 04" {
		t.Errorf("Up past the top shows %q", got)
	}
	for i := 1; i <= 7; i++ {
		press("ArrowDown", "00:"+pad((58+i)%60, 2))
	}
	if got := shown(opMinute); got != "59 00 01 02 03 04 05" {
		t.Errorf("Down past the bottom shows %q", got)
	}
	key(p, "ArrowRight")
	press("ArrowDown", "12:05")
	press("ArrowDown", "00:05")
	if got := shown(opAMPM); got != "AM PM" {
		t.Errorf("AM/PM shows %q", got)
	}
}

// The segment the keyboard is in is highlighted, in light blue under black in
// a dark control.
func TestDateFieldHighlight(t *testing.T) {
	for _, tc := range []struct {
		style  string
		bg, fg Color
	}{
		{"", selectionFill, rgb8(255, 255, 255)},
		{"color-scheme:dark", rgb8(0x99, 0xc8, 0xff), rgb8(0, 0, 0)},
	} {
		p := newTestPage(t, `<input id=d type=date value=2024-02-14 style="`+tc.style+`">`, 400, 200)
		d := byID(t, p, "d")
		p.Focus(d, FocusOptions{FromKeyboard: true})
		p.Layout()
		st := p.Tree().Style(p.control(d).parts[0])
		if st.BackgroundColor != tc.bg || st.Color != tc.fg {
			t.Errorf("%q: field %v on %v, want %v on %v", tc.style, st.Color, st.BackgroundColor, tc.fg, tc.bg)
		}
	}
}
