package onerender

import (
	"strings"
	"testing"
)

const capHTML = `<body style="margin:0;font:16px Liberation Sans">
<div id=a style="width:100px;height:50px;background:#ccc">a</div>
<div id=b style="width:100px;height:50px;background:#aaa">b</div>
<div id=drag draggable=true style="width:100px;height:40px">d</div>
<div id=none style="width:100px;height:40px;touch-action:none">n</div>
<input id=t style="width:150px;display:block"><input id=n type=number min=5 style="display:block">
<details id=det><summary>s</summary><p id=inner>x</p></details>
<select id=sel><option id=o1 value=1>one<option id=o2 value=2>two</select>`

func logEvents(p *Page, id NodeID, types ...string) *[]string {
	var log []string
	for _, typ := range types {
		typ := typ
		p.AddEventListener(id, typ, func(e *Event) { log = append(log, e.Type) }, ListenerOptions{})
	}
	return &log
}

// A captured mouse sends its moves to the capturing element, preceded by
// gotpointercapture and ended by lostpointercapture (Pointer Events 3
// section 9).
func TestPointerCaptureRetargetsMoves(t *testing.T) {
	p := newTestPage(t, capHTML, 400, 400)
	a, b := byID(t, p, "a"), byID(t, p, "b")
	loga := logEvents(p, a, EventPointerMove, "gotpointercapture", "lostpointercapture")
	logb := logEvents(p, b, EventPointerMove)
	if ok, err := p.SetPointerCapture(a, 99); ok || err == nil {
		t.Fatalf("capture of an unknown pointer: %v %v", ok, err)
	}
	p.Pointer(PointerInput{Action: PointerMove, X: 10, Y: 10})
	p.Pointer(PointerInput{Action: PointerDown, X: 10, Y: 10})
	if ok, err := p.SetPointerCapture(a, MousePointerID); !ok || err != nil {
		t.Fatalf("capture: %v %v", ok, err)
	}
	if !p.HasPointerCapture(a, MousePointerID) || p.HasPointerCapture(b, MousePointerID) {
		t.Fatal("capture target wrong")
	}
	*loga = nil
	p.Pointer(PointerInput{Action: PointerMove, X: 20, Y: 70}) // over b
	if got := strings.Join(*loga, " "); got != "gotpointercapture pointermove" || len(*logb) != 0 {
		t.Fatalf("a saw %q, b saw %v", got, *logb)
	}
	if ok, _ := p.ReleasePointerCapture(a, MousePointerID); !ok {
		t.Fatal("release failed")
	}
	if p.HasPointerCapture(a, MousePointerID) {
		t.Fatal("still captured after release")
	}
	// lostpointercapture comes before the pointer's next event, which is
	// then an ordinary one for the element under the pointer.
	*loga = nil
	p.Pointer(PointerInput{Action: PointerMove, X: 21, Y: 70})
	if got := strings.Join(*loga, " "); got != "lostpointercapture" {
		t.Fatalf("after release: %q", got)
	}
	if len(*logb) != 1 {
		t.Fatalf("b missed the move after release: %v", *logb)
	}
}

// A touch contact captures its target implicitly: gotpointercapture follows
// pointerdown, lostpointercapture follows pointerup.
func TestTouchImplicitCaptureAndLists(t *testing.T) {
	p := newTestPage(t, capHTML, 400, 400)
	a := byID(t, p, "a")
	var got []string
	for _, typ := range []string{"touchstart", "touchmove", "touchend", EventPointerDown, "gotpointercapture", "lostpointercapture", EventPointerUp} {
		p.AddEventListener(a, typ, func(e *Event) {
			s := e.Type
			if strings.HasPrefix(e.Type, "touch") {
				s += ":" + touchCount(len(e.Touches)) + "/" + touchCount(len(e.TargetTouches)) + "/" + touchCount(len(e.ChangedTouches))
			}
			got = append(got, s)
		}, ListenerOptions{})
	}
	p.DispatchTouch(TouchInput{Action: TouchStart, Points: []TouchPoint{{ID: 1, X: 10, Y: 10}}})
	p.DispatchTouch(TouchInput{Action: TouchStart, Points: []TouchPoint{{ID: 1, X: 10, Y: 10}, {ID: 2, X: 30, Y: 10}}})
	p.DispatchTouch(TouchInput{Action: TouchEnd, Points: []TouchPoint{{ID: 2, X: 30, Y: 10}}})
	p.DispatchTouch(TouchInput{Action: TouchEnd, Points: []TouchPoint{{ID: 1, X: 10, Y: 10}}})
	// The capture of a pointer takes hold before the next event of that
	// pointer, so gotpointercapture follows the touch events of the press.
	want := "pointerdown touchstart:1/1/1 pointerdown touchstart:2/2/1 gotpointercapture " +
		"pointerup lostpointercapture touchend:1/1/1 gotpointercapture pointerup lostpointercapture touchend:0/0/1"
	if g := strings.Join(got, " "); g != want {
		t.Fatalf("events\n got %s\nwant %s", g, want)
	}
}

func touchCount(n int) string { return string(rune(48 + n)) }

// touch-action: none keeps a finger from panning; touchmove still arrives.
func TestTouchActionNoneLeavesNoPointerCancel(t *testing.T) {
	p := newTestPage(t, capHTML, 400, 400)
	n := byID(t, p, "none")
	log := logEvents(p, n, EventPointerCancel, "touchmove")
	y := 50.0 + 50 + 40 + 10
	p.DispatchTouch(TouchInput{Action: TouchStart, Points: []TouchPoint{{ID: 1, X: 10, Y: y}}})
	p.DispatchTouch(TouchInput{Action: TouchMove, Points: []TouchPoint{{ID: 1, X: 10, Y: y + 40}}})
	if got := strings.Join(*log, " "); got != "touchmove" {
		t.Fatalf("got %q", got)
	}
	p.DispatchTouch(TouchInput{Action: TouchCancel})
}

// A draggable element fires dragstart, drag and dragend; a canceled
// dragstart drags nothing (HTML Standard section 6.11.5).
func TestDragSourceInsidePage(t *testing.T) {
	p := newTestPage(t, capHTML, 400, 400)
	d := byID(t, p, "drag")
	log := logEvents(p, d, EventDragStart, EventDrag, EventDragEnd)
	y := 50.0 + 50 + 10
	p.Pointer(PointerInput{Action: PointerMove, X: 10, Y: y})
	p.Pointer(PointerInput{Action: PointerDown, X: 10, Y: y})
	p.Pointer(PointerInput{Action: PointerMove, X: 12, Y: y}) // inside the start distance
	if len(*log) != 0 {
		t.Fatalf("dragstart too early: %v", *log)
	}
	p.Pointer(PointerInput{Action: PointerMove, X: 30, Y: y})
	p.Pointer(PointerInput{Action: PointerMove, X: 40, Y: y})
	p.Pointer(PointerInput{Action: PointerUp, X: 40, Y: y})
	if got := strings.Join(*log, " "); !strings.HasPrefix(got, "dragstart drag") || !strings.HasSuffix(got, "dragend") {
		t.Fatalf("events %q", got)
	}
	// Canceled: no drag and no dragend.
	*log = nil
	p.AddEventListener(d, EventDragStart, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	p.Pointer(PointerInput{Action: PointerDown, X: 10, Y: y})
	p.Pointer(PointerInput{Action: PointerMove, X: 40, Y: y})
	p.Pointer(PointerInput{Action: PointerUp, X: 40, Y: y})
	if got := strings.Join(*log, " "); got != "dragstart" {
		t.Fatalf("canceled drag: %q", got)
	}
}

func TestCustomValidityAndUserInteracted(t *testing.T) {
	p := newTestPage(t, capHTML, 400, 400)
	n := byID(t, p, "n")
	p.SetCustomValidity(n, "nope")
	if p.CustomValidity(n) != "nope" || p.ValidationMessage(n) != "nope" {
		t.Fatalf("custom %q message %q", p.CustomValidity(n), p.ValidationMessage(n))
	}
	if ok, fl := p.Validity(n); ok || fl&ValidityCustomError == 0 {
		t.Fatalf("validity %v %v", ok, fl)
	}
	p.SetCustomValidity(n, "")
	p.SetUserInteracted(n)
	if !p.UserInteracted(n) {
		t.Fatal("not marked")
	}
	p.SetValue(n, "3")
	if got := p.ValidationMessage(n); got != "Value must be greater than or equal to 5." {
		t.Fatalf("message %q", got)
	}
}

func TestRevealAncestorsOpensDetails(t *testing.T) {
	p := newTestPage(t, capHTML, 400, 400)
	in := byID(t, p, "inner")
	// A page made from a document asks its host to edit attributes.
	var edits []AttributeEdit
	p.SetAttributeEditor(func(e AttributeEdit) { edits = append(edits, e) })
	if !p.RevealAncestors(in) {
		t.Fatal("nothing revealed")
	}
	if len(edits) != 1 || edits[0].Node != byID(t, p, "det") || edits[0].Name != "open" || edits[0].Remove {
		t.Fatalf("edits %+v", edits)
	}
	if p.RevealAncestors(in) != true {
		t.Fatal("a host that has not applied the edit still sees a closed details")
	}
}

func TestSetOptionSelectedAndPickers(t *testing.T) {
	p := newTestPage(t, capHTML, 400, 400)
	o2 := byID(t, p, "o2")
	p.SetOptionSelected(o2, true)
	if st, _ := p.State(byID(t, p, "sel")); st.Value != "2" {
		t.Fatalf("select value %q", st.Value)
	}
	p.SetOptionSelected(o2, false)
	if st, _ := p.State(byID(t, p, "sel")); st.Value != "1" {
		t.Fatalf("select value after deselect %q", st.Value)
	}
	if p.ShowPicker(byID(t, p, "a")) {
		t.Fatal("a div has no picker")
	}
	p.ClosePicker()
}

func TestCompositionQueries(t *testing.T) {
	p := newTestPage(t, capHTML, 400, 400)
	tx := byID(t, p, "t")
	if p.IsComposing(tx) {
		t.Fatal("composing at rest")
	}
	if _, _, ok := p.PreeditRange(tx); ok {
		t.Fatal("preedit at rest")
	}
	p.Focus(tx, FocusOptions{})
	p.SetValue(tx, "ab")
	if p.CommittedValue(tx) != "ab" {
		t.Fatalf("committed %q", p.CommittedValue(tx))
	}
}

// Touch input from hostile hosts: any report is survivable.
func FuzzTouchInput(f *testing.F) {
	f.Add(uint8(0), 1, 10.0, 10.0, uint8(1), 2, 1e300, -1e300)
	f.Fuzz(func(t *testing.T, a uint8, id int, x, y float64, b uint8, id2 int, x2, y2 float64) {
		p := newTestPage(t, capHTML, 400, 400)
		pt := func(i int, x, y float64) []TouchPoint { return []TouchPoint{{ID: i, X: x, Y: y, Force: x}} }
		p.DispatchTouch(TouchInput{Action: TouchAction(a % 5), Points: pt(id, x, y)})
		p.DispatchTouch(TouchInput{Action: TouchAction(b % 5), Points: append(pt(id, x2, y2), pt(id2, y, x2)...)})
		p.DispatchTouch(TouchInput{Action: TouchEnd})
	})
}
