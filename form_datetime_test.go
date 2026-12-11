package onerender

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

func TestCivilDays(t *testing.T) {
	for _, d := range []int64{-800000, -719162, -1, 0, 1, 59, 11016, 20000, 2932896, 100000000} {
		y, m, dd := civilFromDays(d)
		if got := daysFromCivil(y, m, dd); got != d {
			t.Fatalf("day %d -> %d-%d-%d -> %d", d, y, m, dd, got)
		}
	}
	if y, m, d := civilFromDays(0); y != 1970 || m != 1 || d != 1 {
		t.Errorf("epoch is %d-%d-%d", y, m, d)
	}
	if w := weekdayOf(0); w != 4 {
		t.Errorf("1970-01-01 is weekday %d, want Thursday (4)", w)
	}
	if n := daysFromCivil(2000, 3, 1) - daysFromCivil(2000, 2, 28); n != 2 {
		t.Errorf("2000 is a leap year: Feb 28 to Mar 1 is %d days", n)
	}
}

// HTML Standard section 2.3.5.8: a week-year has 53 weeks when it starts on a
// Thursday, or is a leap year starting on a Wednesday.
func TestWeeksInYear(t *testing.T) {
	for y, want := range map[int]int{2015: 53, 2020: 53, 2021: 52, 2026: 53, 2024: 52, 2004: 53, 2016: 52} {
		if got := weeksInYear(y); got != want {
			t.Errorf("weeksInYear(%d) = %d, want %d", y, got, want)
		}
	}
	if _, ok := parseWeekString("2020-W53"); !ok {
		t.Error("2020-W53 is a valid week")
	}
	if _, ok := parseWeekString("2021-W53"); ok {
		t.Error("2021-W53 is not a valid week")
	}
	if y, w := weekOfDay(daysFromCivil(2021, 1, 3)); y != 2020 || w != 53 {
		t.Errorf("2021-01-03 is in %d-W%d, want 2020-W53", y, w)
	}
	if y, w := weekOfDay(daysFromCivil(2018, 12, 31)); y != 2019 || w != 1 {
		t.Errorf("2018-12-31 is in %d-W%d, want 2019-W01", y, w)
	}
}

func TestSanitizeDateTime(t *testing.T) {
	for _, c := range []struct {
		k       dtKind
		in, out string
	}{
		{dtDate, "2024-02-29", "2024-02-29"},
		{dtDate, "2023-02-29", ""},
		{dtDate, "2024-2-9", ""},
		{dtDate, "0000-01-01", ""},
		{dtDate, "12345-06-07", "12345-06-07"},
		{dtDate, " 2024-01-01", ""},
		{dtMonth, "2024-12", "2024-12"},
		{dtMonth, "2024-13", ""},
		{dtWeek, "2020-W53", "2020-W53"},
		{dtWeek, "2020-W54", ""},
		{dtWeek, "2020-w10", ""},
		{dtTime, "13:05", "13:05"},
		{dtTime, "13:05:09.5", "13:05:09.5"},
		{dtTime, "24:00", ""},
		{dtTime, "1:05", ""},
		{dtTime, "13:05:09.1234", ""},
		{dtLocal, "2024-05-06T07:08", "2024-05-06T07:08"},
		{dtLocal, "2024-05-06 07:08:00", "2024-05-06T07:08"},
		{dtLocal, "2024-05-06T07:08:09.120", "2024-05-06T07:08:09.12"},
		{dtLocal, "2024-05-06", ""},
		{dtLocal, "2024-05-06T", ""},
	} {
		if got := sanitizeDateTime(c.k, c.in); got != c.out {
			t.Errorf("sanitize(%d, %q) = %q, want %q", c.k, c.in, got, c.out)
		}
	}
}

func TestDateTimeRoundTrip(t *testing.T) {
	for _, c := range []struct {
		k dtKind
		s string
	}{{dtDate, "1969-12-31"}, {dtDate, "0001-01-01"}, {dtMonth, "1969-12"}, {dtMonth, "2026-07"}, {dtWeek, "1970-W01"}, {dtWeek, "1969-W52"},
		{dtTime, "00:00"}, {dtTime, "23:59:59.999"}, {dtLocal, "1969-12-31T23:59"}} {
		n, ok := dtParse(c.k, c.s)
		if !ok {
			t.Fatalf("%q does not parse", c.s)
		}
		if got := dtFormat(c.k, n); got != c.s {
			t.Errorf("%q -> %d -> %q", c.s, n, got)
		}
	}
}

func TestDateConstraints(t *testing.T) {
	p := newTestPage(t, `<body><input id=a type=date min=2024-01-10 max=2024-01-20 step=2 value=2024-01-13>
<input id=b type=time min=22:00 max=02:00 value=12:00><input id=c type=time step=0.5 value=10:00:00.5>
<input id=d type=week min=2024-W02 value=2024-W01><input id=e type=month step=3 min=2024-01 value=2024-03>
<input id=f type=date value=2024-01-01 required><input id=g type=date required></body>`, 500, 300)
	for _, c := range []struct {
		id   string
		want ValidityFlags
	}{
		{"a", ValidityStepMismatch}, {"b", ValidityRangeUnderflow | ValidityRangeOverflow}, {"c", 0},
		{"d", ValidityRangeUnderflow}, {"e", ValidityStepMismatch}, {"f", 0}, {"g", ValidityValueMissing},
	} {
		if _, got := p.Validity(byID(t, p, c.id)); got != c.want {
			t.Errorf("#%s validity = %v, want %v", c.id, got, c.want)
		}
	}
	if st, _ := p.State(byID(t, p, "c")); st.Value != "10:00:00.5" {
		t.Errorf("time with milliseconds reads %q", st.Value)
	}
}

// listen counts the input and change events of an element.
func listen(p *Page, id NodeID) *[2]int {
	n := &[2]int{}
	p.AddEventListener(id, "input", func(*Event) { n[0]++ }, ListenerOptions{})
	p.AddEventListener(id, "change", func(*Event) { n[1]++ }, ListenerOptions{})
	return n
}

func typeKeys(p *Page, s string) {
	for _, r := range s {
		p.KeyDown(KeyInput{Key: string(r)})
		p.KeyUp(KeyInput{Key: string(r)})
	}
}

func key(p *Page, k string, mods ...Modifiers) {
	var m Modifiers
	for _, x := range mods {
		m |= x
	}
	p.KeyDown(KeyInput{Key: k, Modifiers: m})
	p.KeyUp(KeyInput{Key: k, Modifiers: m})
}

func valueOf(t *testing.T, p *Page, id string) string {
	t.Helper()
	st, ok := p.State(byID(t, p, id))
	if !ok {
		t.Fatalf("#%s is not a control", id)
	}
	return st.Value
}

func TestDateFieldTyping(t *testing.T) {
	p := newTestPage(t, `<body><input id=d type=date><input id=n></body>`, 500, 300)
	d := byID(t, p, "d")
	ev := listen(p, d)
	if !p.Focus(d, FocusOptions{FromKeyboard: true}) {
		t.Fatal("a date input takes focus")
	}
	if got := p.control(d).dt.text(); got != "mm/dd/yyyy" {
		t.Errorf("empty face %q", got)
	}
	typeKeys(p, "12252024")
	if v := valueOf(t, p, "d"); v != "2024-12-25" {
		t.Fatalf("value %q after typing 12/25/2024", v)
	}
	// the value is valid from the first digit of the year and changes with each
	if *ev != [2]int{4, 4} {
		t.Errorf("events while typing the year: input %d, change %d, want 4 each", ev[0], ev[1])
	}
	if got := p.control(d).dt.text(); got != "12/25/2024" {
		t.Errorf("face %q", got)
	}
	// Up steps the current field (the year, where typing left off) and wraps.
	key(p, "ArrowUp")
	if v := valueOf(t, p, "d"); v != "2025-12-25" {
		t.Errorf("after Up on the year: %q", v)
	}
	key(p, "ArrowLeft")
	for i := 0; i < 7; i++ {
		key(p, "ArrowUp")
	}
	if v := valueOf(t, p, "d"); v != "2025-12-01" {
		t.Errorf("the day wraps from 31 to 1: %q", v)
	}
	key(p, "Backspace")
	if v := valueOf(t, p, "d"); v != "" {
		t.Errorf("clearing a field empties the value, got %q", v)
	}
	if got := p.control(d).dt.text(); got != "12/dd/2025" {
		t.Errorf("face after clearing the day %q", got)
	}
	if _, f := p.Validity(d); f != ValidityBadInput {
		t.Errorf("partly typed date: %v, want badInput", f)
	}
	// A day past the end of the month is cut back when the month changes.
	p.SetValue(d, "2024-02-29")
	p.control(d).dt.cur = 2
	key(p, "ArrowDown")
	if v := valueOf(t, p, "d"); v != "2023-02-28" {
		t.Errorf("Down on the year of 2024-02-29: %q", v)
	}
	p.SetValue(d, "2024-02-31")
	if v := valueOf(t, p, "d"); v != "" {
		t.Errorf("script value 2024-02-31 reads %q", v)
	}
}

func TestDateFieldTabAndLeave(t *testing.T) {
	p := newTestPage(t, `<body><input id=a><input id=d type=datetime-local><input id=z></body>`, 600, 300)
	d := byID(t, p, "d")
	p.Focus(byID(t, p, "a"), FocusOptions{})
	key(p, "Tab")
	if p.Focused() != d {
		t.Fatalf("Tab went to %v, want the date input", p.Focused())
	}
	for i := 0; i < 5; i++ {
		key(p, "Tab")
		if p.Focused() != d {
			t.Fatalf("Tab %d left the control early", i)
		}
	}
	if got := p.control(d).dt.cur; got != 5 {
		t.Errorf("current field %d, want 5 (the AM/PM)", got)
	}
	key(p, "Tab") // the picker button after the last field
	if p.Focused() != d {
		t.Fatalf("Tab from the last field left the control for %v, want the picker button", p.Focused())
	}
	key(p, "Tab")
	if p.Focused() != byID(t, p, "z") {
		t.Errorf("Tab from the last field went to %v", p.Focused())
	}
	key(p, "Tab", ModShift)
	if p.Focused() != d || p.control(d).dt.cur == 0 && false {
		t.Errorf("Shift+Tab came back to %v", p.Focused())
	}
}

func TestTimeFieldTyping(t *testing.T) {
	p := newTestPage(t, `<body><input id=t type=time><input id=s type=time step=1></body>`, 500, 300)
	tm := byID(t, p, "t")
	p.Focus(tm, FocusOptions{FromKeyboard: true})
	typeKeys(p, "0130P")
	if v := valueOf(t, p, "t"); v != "13:30" {
		t.Errorf("01:30 PM is %q", v)
	}
	key(p, "ArrowUp") // PM -> AM
	if v := valueOf(t, p, "t"); v != "01:30" {
		t.Errorf("Up on AM/PM: %q", v)
	}
	// 12 AM is midnight.
	p.SetValue(tm, "00:05")
	if got := p.control(tm).dt.text(); got != "12:05 AM" {
		t.Errorf("face %q", got)
	}
	// A step of a second shows seconds.
	if got := p.control(byID(t, p, "s")).dt.text(); got != "--:--:-- --" {
		t.Errorf("seconds face %q", got)
	}
}

func TestMonthAndWeekFields(t *testing.T) {
	p := newTestPage(t, `<body><input id=m type=month><input id=w type=week></body>`, 500, 300)
	m, w := byID(t, p, "m"), byID(t, p, "w")
	p.Focus(m, FocusOptions{FromKeyboard: true})
	typeKeys(p, "mar")
	key(p, "ArrowRight") // the month field of a month input does not move on by itself
	typeKeys(p, "2026")
	if v := valueOf(t, p, "m"); v != "2026-03" {
		t.Errorf("March 2026 is %q", v)
	}
	if got := p.control(m).dt.text(); got != "March 2026" {
		t.Errorf("face %q", got)
	}
	p.Focus(w, FocusOptions{FromKeyboard: true})
	typeKeys(p, "532020")
	if v := valueOf(t, p, "w"); v != "2020-W53" {
		t.Errorf("week 53 of 2020 is %q", v)
	}
	key(p, "ArrowLeft")
	key(p, "ArrowLeft") // the week field does not go before itself
	typeKeys(p, "53")
	p.control(w).dt.cur = 1
	key(p, "ArrowUp")
	if v := valueOf(t, p, "w"); v != "2021-W52" {
		t.Errorf("2021 has 52 weeks, so week 53 of 2020 stepped to year 2021 reads %q", v)
	}
}

func TestDatePickerByKeyboard(t *testing.T) {
	p := newTestPage(t, `<body style="margin:20px"><input id=d type=date value=2024-02-28 min=2024-02-01 max=2024-03-10></body>`, 500, 400)
	d := byID(t, p, "d")
	ev := listen(p, d)
	p.Focus(d, FocusOptions{FromKeyboard: true})
	key(p, "ArrowDown", ModAlt)
	if st, _ := p.State(d); !st.Open {
		t.Fatal("Alt+Down opens the calendar")
	}
	pu, ok := p.buildPopup(d)
	if !ok {
		t.Fatal("no popup")
	}
	if pu.box.Y < 20 || pu.box.W < 200 {
		t.Errorf("popup box %v is not under the input", pu.box)
	}
	key(p, "ArrowRight")
	key(p, "ArrowRight")
	key(p, "ArrowRight") // 2024-02-28 + 3 days = 03-02 (leap year)
	key(p, "Enter")
	if v := valueOf(t, p, "d"); v != "2024-03-02" {
		t.Errorf("picked %q", v)
	}
	if st, _ := p.State(d); st.Open {
		t.Error("choosing a day closes the calendar")
	}
	if *ev != [2]int{3, 1} { // one input per arrow, one change for the choice
		t.Errorf("events: %v", *ev)
	}
	// Days outside min and max are disabled and cannot be chosen.
	key(p, "ArrowDown", ModAlt)
	for i := 0; i < 8; i++ {
		key(p, "ArrowDown")
	}
	key(p, "Enter")
	if v := valueOf(t, p, "d"); v != "2024-03-09" {
		t.Errorf("the keyboard stops at the last day allowed: %q", v)
	}
	key(p, "Escape")
	if st, _ := p.State(d); st.Open {
		t.Error("Escape closes the calendar")
	}
}

func TestDatePickerByPointer(t *testing.T) {
	p := newTestPage(t, `<body style="margin:10px"><input id=d type=date value=2024-02-14><div id=o style="height:300px"></div></body>`, 500, 500)
	d := byID(t, p, "d")
	r, _ := p.BoundingClientRect(d)
	click := func(x, y float64) {
		p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
		p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
		p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y})
	}
	click(r.X+r.W-8, r.Y+r.H/2) // the button
	if st, _ := p.State(d); !st.Open {
		t.Fatal("the picker button opens the calendar")
	}
	cellAt := func(op popOp, arg int64) (float64, float64) {
		pu, _ := p.buildPopup(d)
		for _, c := range pu.cells {
			if c.op == op && c.arg == arg {
				return pu.box.X + c.r.X + c.r.W/2, pu.box.Y + c.r.Y + c.r.H/2
			}
		}
		t.Fatalf("no cell %d/%d", op, arg)
		return 0, 0
	}
	x, y := cellAt(opNext, 0)
	click(x, y)
	x, y = cellAt(opDay, daysFromCivil(2024, 3, 9))
	p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
	if c := p.control(d); c.pop.hot < 0 {
		t.Error("hovering a day highlights it")
	}
	click(x, y)
	if v := valueOf(t, p, "d"); v != "2024-03-09" {
		t.Errorf("clicked day gave %q", v)
	}
	if st, _ := p.State(d); st.Open {
		t.Error("the calendar closes after a day is chosen")
	}
	// A press elsewhere closes an open popup and does not choose.
	click(r.X+r.W-8, r.Y+r.H/2)
	click(400, 450)
	if st, _ := p.State(d); st.Open {
		t.Error("a press outside closes the calendar")
	}
	// Clear empties the value.
	click(r.X+r.W-8, r.Y+r.H/2)
	x, y = cellAt(opClear, 0)
	click(x, y)
	if v := valueOf(t, p, "d"); v != "" {
		t.Errorf("Clear left %q", v)
	}
	// A second press on the button leaves the calendar open.
	click(r.X+r.W-8, r.Y+r.H/2)
	click(r.X+r.W-8, r.Y+r.H/2)
	if st, _ := p.State(d); !st.Open {
		t.Error("a press on the button keeps an open calendar open")
	}
}

func TestDateTimeLocalPicker(t *testing.T) {
	p := newTestPage(t, `<body><input id=d type=datetime-local></body>`, 600, 400)
	d := byID(t, p, "d")
	p.SetToday(time.Date(2026, 5, 6, 0, 0, 0, 0, time.UTC))
	p.Focus(d, FocusOptions{FromKeyboard: true})
	key(p, " ")
	key(p, "Enter") // today
	if v := valueOf(t, p, "d"); v != "2026-05-06T00:00" {
		t.Fatalf("choosing a day with no time takes 12:00 AM: %q", v)
	}
	if st, _ := p.State(d); !st.Open {
		t.Fatal("the calendar of a date and time stays open for the time")
	}
	key(p, "ArrowRight", ModControl) // into the time list
	key(p, "ArrowDown")              // hour 12 -> 1
	if v := valueOf(t, p, "d"); v != "2026-05-06T01:00" {
		t.Errorf("hour list Down: %q", v)
	}
	key(p, "ArrowRight")
	key(p, "ArrowDown")
	key(p, "ArrowRight")
	key(p, "ArrowDown")
	if v := valueOf(t, p, "d"); v != "2026-05-06T13:01" {
		t.Errorf("minute and AM/PM lists: %q", v)
	}
}

func TestColorInput(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><input id=a type=color value="#ABCDEF"><input id=b type=color value="red"><input id=c type=color></body>`, 500, 300)
	for id, want := range map[string]string{"a": "#abcdef", "b": "#ff0000", "c": "#000000"} {
		if v := valueOf(t, p, id); v != want {
			t.Errorf("#%s value %q, want %q", id, v, want)
		}
	}
	a := byID(t, p, "a")
	if r, _ := p.BoundingClientRect(a); r.W != 50 || r.H != 27 {
		t.Errorf("colour input is %vx%v, want 50x27", r.W, r.H)
	}
	ev := listen(p, a)
	r, _ := p.BoundingClientRect(a)
	p.Pointer(PointerInput{Action: PointerDown, X: r.X + 10, Y: r.Y + 10})
	p.Pointer(PointerInput{Action: PointerUp, X: r.X + 10, Y: r.Y + 10})
	if st, _ := p.State(a); !st.Open {
		t.Fatal("a press opens the palette")
	}
	pu, _ := p.buildPopup(a)
	var sw popCell
	for _, c := range pu.cells {
		if c.op == opSwatch && c.arg == 12 {
			sw = c
		}
	}
	if sw.op != opSwatch {
		t.Fatal("no swatch 12 in the palette")
	}
	x, y := pu.box.X+sw.r.X+5, pu.box.Y+sw.r.Y+5
	p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y})
	if v := valueOf(t, p, "a"); v != paletteColors[12] {
		t.Errorf("swatch gave %q", v)
	}
	if *ev != [2]int{1, 1} {
		t.Errorf("events %v", *ev)
	}
	// hex entry from the keyboard
	p.Focus(a, FocusOptions{FromKeyboard: true})
	key(p, "Enter")
	typeKeys(p, "0f8")
	key(p, "Enter")
	if v := valueOf(t, p, "a"); v != "#00ff88" {
		t.Errorf("hex entry gave %q", v)
	}
	if st, _ := p.State(a); st.Open {
		t.Error("Enter on a valid entry closes the palette")
	}
	p.SetValue(a, "nonsense")
	if v := valueOf(t, p, "a"); v != "#000000" {
		t.Errorf("script value of nonsense: %q", v)
	}
}

func TestFileInput(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><input id=f type=file accept=".PNG, image/*"><input id=m type=file multiple required><label id=l for=f>pick</label></body>`, 600, 300)
	f, m := byID(t, p, "f"), byID(t, p, "m")
	ev := listen(p, f)
	var req FileRequest
	var answer []File
	var err error
	p.SetFileChooser(func(r FileRequest) ([]File, error) { req = r; return answer, err })
	if _, bad := p.Validity(m); bad != ValidityValueMissing {
		t.Errorf("required file input with no file: %v", bad)
	}
	canceled := 0
	p.AddEventListener(f, "cancel", func(*Event) { canceled++ }, ListenerOptions{})
	// canceled choice
	p.Activate(f)
	if canceled != 1 || len(p.Files(f)) != 0 {
		t.Errorf("cancel events %d, files %v", canceled, p.Files(f))
	}
	if req.Input != f || req.Multiple || len(req.Accept) != 2 || req.Accept[0] != ".png" || req.Accept[1] != "image/*" {
		t.Errorf("request %+v", req)
	}
	err = errors.New("dialog closed")
	p.Activate(f)
	if canceled != 2 {
		t.Error("an error is a cancel")
	}
	err = nil
	answer = []File{{Name: "a.png", Size: 10, Type: "image/png"}, {Name: "b.png", Size: 20}}
	p.Activate(f)
	if got := p.Files(f); len(got) != 1 || got[0].Name != "a.png" {
		t.Errorf("a single input keeps one file: %v", got)
	}
	if *ev != [2]int{1, 1} {
		t.Errorf("events %v", *ev)
	}
	if v := valueOf(t, p, "f"); v != `C:\fakepath\a.png` {
		t.Errorf("value %q", v)
	}
	if got := p.control(f).fileLabel(); got != "a.png" {
		t.Errorf("label %q", got)
	}
	// the same choice again fires nothing
	p.Activate(f)
	if *ev != [2]int{1, 1} {
		t.Errorf("same files fired events: %v", *ev)
	}
	p.Activate(m)
	if got := p.Files(m); len(got) != 2 {
		t.Errorf("multiple keeps both: %v", got)
	}
	if got := p.control(m).fileLabel(); got != "2 files" {
		t.Errorf("label %q", got)
	}
	if _, bad := p.Validity(m); bad != 0 {
		t.Errorf("required file input with files: %v", bad)
	}
	// a label's click opens the chooser of its control, and keys do too
	req = FileRequest{}
	p.Activate(byID(t, p, "l"))
	if req.Input != f {
		t.Error("a label click did not reach the file input")
	}
	req = FileRequest{}
	p.Focus(m, FocusOptions{FromKeyboard: true})
	key(p, "Enter")
	if req.Input != m || !req.Multiple {
		t.Errorf("Enter on a file input asked for %+v", req)
	}
	p.SetValue(m, "")
	if len(p.Files(m)) != 0 {
		t.Error("script clears a file input with an empty value")
	}
	// the face: a button and the label, sized by their text
	if r, _ := p.BoundingClientRect(f); r.W < 100 || r.H < 15 {
		t.Errorf("file input box %v", r)
	}
	if !strings.Contains(p.control(f).fileLabel(), ".png") {
		t.Error("label")
	}
}

func TestDatalistSuggestions(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><input id=a list=dl><input id=n type=number list=dl><input id=p type=password list=dl>
<datalist id=dl><option value=apple><option value=banana label=Yellow><option value=Apricot><option value="" label=skip><option disabled value=avocado></datalist></body>`, 500, 300)
	a := byID(t, p, "a")
	ev := listen(p, a)
	if got := len(p.datalistOptions(a, p.control(a))); got != 3 {
		t.Errorf("%d options, want 3 (empty and disabled ones left out)", got)
	}
	if got := len(p.datalistOptions(byID(t, p, "p"), p.control(byID(t, p, "p")))); got != 0 {
		t.Error("a password input takes no suggestions")
	}
	p.Focus(a, FocusOptions{FromKeyboard: true})
	key(p, "ArrowDown")
	if st, _ := p.State(a); !st.Open {
		t.Fatal("Down opens the suggestions")
	}
	key(p, "ArrowDown")
	key(p, "Enter")
	if v := valueOf(t, p, "a"); v != "banana" {
		t.Errorf("second suggestion gave %q", v)
	}
	if ev[0] != 1 {
		t.Errorf("input events %d, want 1", ev[0])
	}
	if st, _ := p.State(a); st.Open {
		t.Error("choosing closes the list")
	}
	// typing narrows the list and opens it
	p.SetValue(a, "")
	typeKeys(p, "ap")
	if st, _ := p.State(a); !st.Open {
		t.Fatal("typing opens the suggestions")
	}
	if m := p.datalistMatches(a, p.control(a)); len(m) != 2 || m[0].value != "apple" || m[1].value != "Apricot" {
		t.Errorf("matches %v", m)
	}
	typeKeys(p, "x")
	if st, _ := p.State(a); st.Open {
		t.Error("no match closes the list")
	}
	// Enter with nothing highlighted is not taken by the list
	key(p, "Backspace")
	key(p, "Enter")
	if v := valueOf(t, p, "a"); v != "ap" {
		t.Errorf("Enter without a highlight changed the value to %q", v)
	}
}

// A page shows popups in the top layer after everything else.
func TestPickerPaintsInTopLayer(t *testing.T) {
	p, l := paintPage(t, `<body><input id=d type=date value=2024-02-14><p>text</p></body>`)
	d := byID(t, p, "d")
	p.Focus(d, FocusOptions{FromKeyboard: true})
	key(p, " ")
	l2 := NewDisplayList()
	if err := p.Paint(l2, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := l2.Validate(); err != nil {
		t.Fatal(err)
	}
	if l2.Len() <= l.Len() {
		t.Errorf("the open calendar added no items (%d vs %d)", l2.Len(), l.Len())
	}
	last := l2.Item(l2.Len() - 1)
	if last.Node != d {
		t.Errorf("the last item belongs to %v, want the date input's popup", last.Node)
	}
}

// The widths are the ones Chrome gives these faces at 16px Liberation Sans
// (the year field is as wide as the longest year the maximum allows).
func TestDateTimeFaceWidths(t *testing.T) {
	for _, c := range []struct {
		attrs string
		w     float64
	}{
		{`type=date`, 138}, {`type=date value=2026-06-15`, 138},
		{`type=date min=2026-03-10 max=2026-09-20`, 120},
		{`type=date min=bad max=bad`, 138},
		{`type=datetime-local`, 220}, {`type=datetime-local step=1`, 245},
		{`type=datetime-local step=0.001`, 278},
		{`type=datetime-local max=2026-03-10T17:00`, 203},
		{`type=month`, 166}, {`type=month max=2026-09`, 148},
		{`type=week`, 155}, {`type=week max=2026-W40`, 137},
		{`type=time`, 109.7969}, {`type=time step=1`, 133.7969},
		{`type=time step=0.001`, 166.7969},
	} {
		p := newTestPage(t, `<body style="margin:0"><input style="font:16px Liberation Sans" id=d `+c.attrs+`></body>`, 600, 400)
		r, _ := p.BoundingClientRect(byID(t, p, "d"))
		if math.Abs(r.W-c.w) > 0.02 {
			t.Errorf("%s: width %v, Chrome %v", c.attrs, r.W, c.w)
		}
	}
}

// The widths Chrome gives time and datetime-local inputs in their default
// (monospaced) font from 10 to 32px: the room the fields need grows with the
// font size.
func TestDateTimeFaceWidthsByFontSize(t *testing.T) {
	sizes := []string{"10px", "12px", "13.3333px", "14px", "15px", "16px", "18px", "20px", "24px", "32px"}
	want := map[string][]float64{
		"time":           {81.5, 92.5938, 98.9844, 103.6875, 108.75, 114.7969, 125.8906, 137, 159.1875, 203.5938},
		"datetime-local": {161, 188, 206.3281, 216, 230, 244, 272, 300, 355, 466},
	}
	for _, ty := range []string{"time", "datetime-local"} {
		for i, fs := range sizes {
			p := newTestPage(t, `<body style="margin:0"><input id=d type=`+ty+` style="display:block;margin:0;font-size:`+fs+`"></body>`, 600, 400)
			r, _ := p.BoundingClientRect(byID(t, p, "d"))
			if tol := max(1, 0.005*want[ty][i]); math.Abs(r.W-want[ty][i]) > tol {
				t.Errorf("%s at %s: width %v, Chrome %v", ty, fs, r.W, want[ty][i])
			}
		}
	}
}
