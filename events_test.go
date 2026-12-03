package onerender

import (
	"fmt"
	"strings"
	"testing"
)

func eventLog(p *Page, typ string, targets ...NodeID) *[]string {
	var log []string
	for _, id := range targets {
		for _, capture := range []bool{true, false} {
			id, capture := id, capture
			p.AddEventListener(id, typ, func(e *Event) {
				log = append(log, fmt.Sprintf("%d:%d:%v", id, e.Phase, capture))
			}, ListenerOptions{Capture: capture})
		}
	}
	return &log
}

func TestDispatchOrderCaptureTargetBubble(t *testing.T) {
	p := newTestPage(t, `<body><div id=a><div id=b><input id=c></div></div>`, 300, 100)
	a, b, c := byID(t, p, "a"), byID(t, p, "b"), byID(t, p, "c")
	log := eventLog(p, "ping", a, b, c)
	p.DispatchEvent(c, &Event{Type: "ping", Bubbles: true})
	want := fmt.Sprintf("%d:1:true %d:1:true %d:2:true %d:2:false %d:3:false %d:3:false", a, b, c, c, b, a)
	if got := strings.Join(*log, " "); got != want {
		t.Errorf("order\n got %s\nwant %s", got, want)
	}
	*log = (*log)[:0]
	p.DispatchEvent(c, &Event{Type: "ping"}) // no bubbling
	if len(*log) != 4 {
		t.Errorf("non-bubbling event ran %d listeners, want capture on a and b plus both at the target", len(*log))
	}
}

func TestStopPropagationAndOnceAndPassive(t *testing.T) {
	p := newTestPage(t, `<body><div id=a><input id=c></div>`, 300, 100)
	a, c := byID(t, p, "a"), byID(t, p, "c")
	var n []string
	p.AddEventListener(c, "x", func(e *Event) { n = append(n, "c1"); e.StopPropagation() }, ListenerOptions{})
	p.AddEventListener(c, "x", func(e *Event) { n = append(n, "c2") }, ListenerOptions{})
	p.AddEventListener(a, "x", func(e *Event) { n = append(n, "a") }, ListenerOptions{})
	p.DispatchEvent(c, &Event{Type: "x", Bubbles: true})
	if strings.Join(n, ",") != "c1,c2" {
		t.Errorf("stopPropagation: %v (listeners on the same node still run)", n)
	}
	n = n[:0]
	p.AddEventListener(a, "y", func(e *Event) { n = append(n, "once") }, ListenerOptions{Once: true})
	p.DispatchEvent(a, &Event{Type: "y"})
	p.DispatchEvent(a, &Event{Type: "y"})
	if len(n) != 1 {
		t.Errorf("once ran %d times", len(n))
	}
	p.AddEventListener(a, "z", func(e *Event) { e.PreventDefault() }, ListenerOptions{Passive: true})
	if !p.DispatchEvent(a, &Event{Type: "z", Cancelable: true}) {
		t.Error("a passive listener cancelled the event")
	}
	id := p.AddEventListener(a, "w", func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	if p.DispatchEvent(a, &Event{Type: "w", Cancelable: true}) {
		t.Error("preventDefault on a cancelable event not reported")
	}
	p.RemoveEventListener(id)
	if !p.DispatchEvent(a, &Event{Type: "w", Cancelable: true}) {
		t.Error("a removed listener still ran")
	}
}

func TestListenerPanicDoesNotStopDispatch(t *testing.T) {
	p := newTestPage(t, `<body><input id=c>`, 300, 100)
	c := byID(t, p, "c")
	ran := false
	p.AddEventListener(c, "x", func(e *Event) { panic("boom") }, ListenerOptions{})
	p.AddEventListener(c, "x", func(e *Event) { ran = true }, ListenerOptions{})
	p.DispatchEvent(c, &Event{Type: "x"})
	if !ran {
		t.Error("the listener after a panicking one did not run")
	}
}

func TestClickOnCheckboxEventStream(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><input id=c type=checkbox>`, 300, 100)
	c := byID(t, p, "c")
	var types []string
	p.SetEventObserver(func(e *Event) { types = append(types, e.Type) })
	box, _ := p.BoundingClientRect(c)
	x, y := box.X+5, box.Y+5
	p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y})
	want := "pointerdown mousedown focus focusin pointerup mouseup click input change"
	got := strings.Join(types, " ")
	for _, tp := range strings.Fields(want) {
		if !strings.Contains(" "+got+" ", " "+tp+" ") {
			t.Errorf("missing %s in %s", tp, got)
		}
	}
	if st, _ := p.State(c); !st.Checked {
		t.Error("click did not check the box")
	}
}

func TestDispatchDeepTreeIsBounded(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("<body>")
	for i := 0; i < 3500; i++ {
		sb.WriteString("<div>")
	}
	sb.WriteString("<input id=c>")
	p := NewPage(Options{Width: 300, Height: 100, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, sb.String())); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	c := byID(t, p, "c")
	n := 0
	p.AddEventListener(NodeWindow, "x", func(e *Event) { n++ }, ListenerOptions{})
	p.DispatchEvent(c, &Event{Type: "x", Bubbles: true})
	if n == 0 {
		t.Error("no listener ran on a deep tree")
	}
}
