package onerender

import (
	"strings"
	"testing"
)

const touchEndHTML = `<style>body{margin:0}*{margin:0}input,button{display:block;width:200px;height:40px}
button:active{width:100px}</style>
<input id=f value=hello><button id=b>b</button><input id=c type=checkbox>`

// A canceled touchend gives a tap no mouse events: no focus change, no
// activation and no click.
func TestCanceledTouchEndGivesNoClick(t *testing.T) {
	for _, typ := range []string{"touchend", "touchstart"} {
		p := newTestPage(t, touchEndHTML, 400, 400)
		f, b, c := byID(t, p, "f"), byID(t, p, "b"), byID(t, p, "c")
		tap := func(y float64) {
			p.DispatchTouch(TouchInput{Action: TouchStart, Points: []TouchPoint{{ID: 1, X: 10, Y: y}}})
			p.DispatchTouch(TouchInput{Action: TouchEnd})
		}
		tap(20)
		var got []string
		for _, id := range []NodeID{b, c} {
			for _, ty := range []string{"mousedown", "mouseup", "click", "change", "pointerup"} {
				p.AddEventListener(id, ty, func(e *Event) { got = append(got, e.Type) }, ListenerOptions{})
			}
			p.AddEventListener(id, typ, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
		}
		tap(60)
		tap(100)
		if g := strings.Join(got, " "); g != "pointerup pointerup" {
			t.Errorf("%s canceled: events %q", typ, g)
		}
		if p.Focused() != f {
			t.Errorf("%s canceled: focus moved", typ)
		}
		if st, _ := p.State(c); st.Checked {
			t.Errorf("%s canceled: checkbox checked", typ)
		}
		if r, _ := p.BoundingClientRect(b); r.W != 200 {
			t.Errorf("%s canceled: button still styled :active, width %v", typ, r.W)
		}
	}
}

// A listener that cannot cancel touchend leaves the tap its click.
func TestUncancelableTouchEndStillClicks(t *testing.T) {
	p := newTestPage(t, touchEndHTML, 400, 400)
	b := byID(t, p, "b")
	clicks := 0
	p.AddEventListener(b, "click", func(*Event) { clicks++ }, ListenerOptions{})
	p.AddEventListener(b, "touchend", func(e *Event) { e.PreventDefault() }, ListenerOptions{Passive: true})
	p.DispatchTouch(TouchInput{Action: TouchStart, Points: []TouchPoint{{ID: 1, X: 10, Y: 60}}})
	p.DispatchTouch(TouchInput{Action: TouchEnd})
	if clicks != 1 {
		t.Fatalf("%d clicks", clicks)
	}
}

// After a canceled touchstart every move is delivered, however short.
func TestCanceledTouchStartDeliversShortMoves(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		p := newTestPage(t, touchEndHTML, 400, 400)
		b := byID(t, p, "b")
		moves := 0
		p.AddEventListener(b, "touchmove", func(*Event) { moves++ }, ListenerOptions{})
		if cancel {
			p.AddEventListener(b, "touchstart", func(e *Event) { e.PreventDefault() }, ListenerOptions{})
		}
		p.DispatchTouch(TouchInput{Action: TouchStart, Points: []TouchPoint{{ID: 1, X: 10, Y: 60}}})
		p.DispatchTouch(TouchInput{Action: TouchMove, Points: []TouchPoint{{ID: 1, X: 15, Y: 60}}})
		p.DispatchTouch(TouchInput{Action: TouchEnd})
		want := 0
		if cancel {
			want = 1
		}
		if moves != want {
			t.Errorf("canceled %v: %d touchmove events, want %d", cancel, moves, want)
		}
	}
}

// Who may cancel decides what a listener reads in cancelable.
func TestTouchCancelableFlag(t *testing.T) {
	p := newTestPage(t, touchEndHTML, 400, 400)
	f, b := byID(t, p, "f"), byID(t, p, "b")
	var got []string
	for _, typ := range []string{"touchstart", "touchend"} {
		p.AddEventListener(NodeWindow, typ, func(e *Event) {
			got = append(got, e.Type+map[bool]string{true: "+", false: "-"}[e.Cancelable])
		}, ListenerOptions{Passive: true})
	}
	tap := func(y float64) {
		p.DispatchTouch(TouchInput{Action: TouchStart, Points: []TouchPoint{{ID: 1, X: 10, Y: y}}})
		p.DispatchTouch(TouchInput{Action: TouchEnd})
	}
	tap(20)
	p.AddEventListener(b, "touchmove", func(*Event) {}, ListenerOptions{})
	tap(60)
	p.AddEventListener(f, "touchend", func(*Event) {}, ListenerOptions{})
	tap(100)
	want := "touchstart- touchend- touchstart+ touchend+ touchstart- touchend+"
	if g := strings.Join(got, " "); g != want {
		t.Errorf("got %q, want %q", g, want)
	}
}

// A tap's mouse events are where the finger went down.
func TestTapAtTouchStartPosition(t *testing.T) {
	p := newTestPage(t, touchEndHTML, 400, 400)
	var x float64
	p.AddEventListener(byID(t, p, "b"), "click", func(e *Event) { x = e.ClientX }, ListenerOptions{})
	p.DispatchTouch(TouchInput{Action: TouchStart, Points: []TouchPoint{{ID: 1, X: 10, Y: 60}}})
	p.DispatchTouch(TouchInput{Action: TouchMove, Points: []TouchPoint{{ID: 1, X: 15, Y: 60}}})
	p.DispatchTouch(TouchInput{Action: TouchEnd})
	if x != 10 {
		t.Fatalf("click at %v, want 10", x)
	}
}
