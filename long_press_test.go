package onerender

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

const longPressHTML = `<style>body{margin:0;font:16px/20px sans-serif}div,input,button{display:block;margin:0;width:200px;height:40px}</style>
<div id=t>alpha bravo charlie</div><input id=f value="hello world"><button id=b>b</button>`

// longPressPage returns a page that records the events a finger makes.
func longPressPage(t *testing.T) (*Page, *[]string) {
	p := newTestPage(t, longPressHTML, 400, 400)
	var got []string
	for _, typ := range []string{"contextmenu", "touchend", "mousedown", "click"} {
		p.AddEventListener(NodeWindow, typ, func(e *Event) { got = append(got, e.Type) }, ListenerOptions{})
	}
	return p, &got
}

func finger(p *Page, a TouchAction, id int, x, y float64) {
	p.DispatchTouch(TouchInput{Action: a, Points: []TouchPoint{{ID: id, X: x, Y: y}}})
}

func TestLongPress(t *testing.T) {
	p, got := longPressPage(t)
	if !math.IsInf(p.NextLongPressTime(0), 1) {
		t.Error("a long press is pending with no finger down")
	}
	p.SetTime(1000)
	finger(p, TouchStart, 1, 10, 10)
	if next := p.NextLongPressTime(1000); next != 1680 {
		t.Fatalf("next = %v", next)
	}
	if c := p.Advance(679); c != ChangeNone || len(*got) != 0 {
		t.Fatalf("early: change %v, events %v", c, *got)
	}
	if c := p.Advance(1); c == ChangeNone {
		t.Error("the selection made no change")
	}
	if s := p.SelectedText(); strings.TrimSpace(s) != "alpha" {
		t.Errorf("selected %q", s)
	}
	if !math.IsInf(p.NextLongPressTime(1680), 1) {
		t.Error("still pending after it happened")
	}
	p.Advance(5000)
	finger(p, TouchEnd, 1, 10, 10)
	if g := strings.Join(*got, " "); g != "contextmenu touchend" {
		t.Errorf("events %q", g)
	}
}

func TestLongPressInField(t *testing.T) {
	p, _ := longPressPage(t)
	f := byID(t, p, "f")
	finger(p, TouchStart, 1, 10, 60)
	p.Advance(700)
	if p.Focused() != f {
		t.Fatal("field not focused")
	}
	if st, _ := p.State(f); st.SelectionStart != 0 || st.SelectionEnd < 5 {
		t.Errorf("selection %d-%d", st.SelectionStart, st.SelectionEnd)
	}
}

// What ends a long press before it is due.
func TestLongPressNotMade(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(p *Page)
		want string
	}{
		{"moved away", func(p *Page) { finger(p, TouchMove, 1, 60, 130); p.Advance(700); finger(p, TouchEnd, 1, 60, 130) }, "touchend"},
		{"lifted early", func(p *Page) { p.Advance(400); finger(p, TouchEnd, 1, 10, 100); p.Advance(700) }, "touchend mousedown click"},
		{"touch canceled", func(p *Page) { p.Advance(400); p.DispatchTouch(TouchInput{Action: TouchCancel}); p.Advance(700) }, ""},
		{"second finger", func(p *Page) {
			finger(p, TouchStart, 2, 100, 100)
			p.Advance(700)
			p.DispatchTouch(TouchInput{Action: TouchEnd})
		}, "touchend touchend"},
		{"time never advanced", func(p *Page) { finger(p, TouchEnd, 1, 10, 100) }, "touchend mousedown click"},
	} {
		p, got := longPressPage(t)
		finger(p, TouchStart, 1, 10, 100) // the button
		c.do(p)
		if g := strings.Join(*got, " "); g != c.want {
			t.Errorf("%s: events %q, want %q", c.name, g, c.want)
		}
		if !math.IsInf(p.NextLongPressTime(0), 1) {
			t.Errorf("%s: still pending", c.name)
		}
	}
}

// Canceling the touchstart keeps the press from happening; canceling its
// contextmenu or pointerdown undoes nothing.
func TestLongPressCanceledEvents(t *testing.T) {
	for _, typ := range []string{"touchstart", "contextmenu", "pointerdown"} {
		p, got := longPressPage(t)
		p.AddEventListener(byID(t, p, "t"), typ, func(e *Event) { e.PreventDefault() }, ListenerOptions{Blocking: true})
		finger(p, TouchStart, 1, 10, 10)
		p.Advance(700)
		made := typ != "touchstart"
		if s := p.SelectedText(); (s != "") != made {
			t.Errorf("%s canceled: selected %q", typ, s)
		}
		if n := strings.Count(strings.Join(*got, " "), "contextmenu"); (n == 1) != made {
			t.Errorf("%s canceled: events %v", typ, *got)
		}
	}
}

func TestLongPressDelayOption(t *testing.T) {
	p, got := longPressPage(t)
	o := DefaultInputOptions()
	o.LongPressDelay = 1000
	p.SetInputOptions(o)
	finger(p, TouchStart, 1, 10, 10)
	p.Advance(999)
	if len(*got) != 0 {
		t.Fatalf("early: %v", *got)
	}
	p.SetTime(1000)
	if g := strings.Join(*got, " "); g != "contextmenu" {
		t.Errorf("events %q", g)
	}
}

// A tap with two fingers is not a click, whichever lifts first.
func TestTwoFingerTapDoesNotClick(t *testing.T) {
	for _, first := range []int{1, 2} {
		p, got := longPressPage(t)
		finger(p, TouchStart, 1, 10, 100)
		finger(p, TouchStart, 2, 300, 300)
		finger(p, TouchEnd, first, 10, 100)
		p.DispatchTouch(TouchInput{Action: TouchEnd})
		if g := strings.Join(*got, " "); g != "touchend touchend" {
			t.Errorf("finger %d first: events %q", first, g)
		}
		// The next single tap clicks again.
		*got = nil
		finger(p, TouchStart, 3, 10, 100)
		finger(p, TouchEnd, 3, 10, 100)
		if g := strings.Join(*got, " "); g != "touchend mousedown click" {
			t.Errorf("tap after: events %q", g)
		}
	}
}

// A held finger activates no control, and a tap activates one exactly once.
func TestLongPressDoesNotActivate(t *testing.T) {
	const html = `<style>body{margin:0}*{display:block;margin:0;padding:0;width:200px;height:40px}head,style{display:none}input{appearance:auto;width:40px}</style>
<button id=b>b</button><a id=a href="#x">link</a><input id=c type=checkbox><label id=l for=c>label</label>`
	for i, id := range []string{"b", "a", "c", "l"} {
		p := newTestPage(t, html, 400, 400)
		clicks := 0
		p.AddEventListener(byID(t, p, id), "click", func(*Event) { clicks++ }, ListenerOptions{})
		y := float64(i*40 + 10)
		finger(p, TouchStart, 1, 10, y)
		p.Advance(700)
		finger(p, TouchEnd, 1, 10, y)
		checked := func() bool { st, _ := p.State(byID(t, p, "c")); return st.Checked }
		if clicks != 0 || checked() {
			t.Errorf("%s held: %d clicks, checked %v", id, clicks, checked())
		}
		finger(p, TouchStart, 2, 10, y)
		finger(p, TouchEnd, 2, 10, y)
		if want := id == "c" || id == "l"; clicks != 1 || checked() != want {
			t.Errorf("%s tapped: %d clicks, checked %v", id, clicks, checked())
		}
	}
}

// The press selects and focuses before its contextmenu, which says it has no
// button and is not primary.
func TestLongPressContextMenuEvent(t *testing.T) {
	p, _ := longPressPage(t)
	var got []string
	p.AddEventListener(NodeWindow, "contextmenu", func(e *Event) {
		got = append(got, fmt.Sprintf("%d %d %v %s %q", e.Button, e.Buttons, e.IsPrimary, e.PointerType, strings.TrimSpace(p.SelectedText())))
	}, ListenerOptions{})
	finger(p, TouchStart, 1, 10, 10)
	p.Advance(700)
	if g := strings.Join(got, "; "); g != `-1 0 false touch "alpha"` {
		t.Errorf("contextmenu %s", g)
	}
}

// What can be dragged is picked up by a long press, and opens its menu when
// the finger lifts.
func TestLongPressPicksUp(t *testing.T) {
	const html = `<style>body{margin:0;font:16px/20px sans-serif}*{display:block;margin:0;width:200px;height:40px}head,style{display:none}</style>
<a id=a href="#x">link</a><div id=d draggable=true>drag</div><div id=s>alpha bravo</div>`
	for _, c := range []struct {
		name   string
		y      float64
		cancel string
		want   string
	}{
		{"link", 10, "", "dragstart pointercancel | touchend contextmenu"},
		{"draggable", 50, "", "dragstart pointercancel | touchend contextmenu"},
		{"selected text", 90, "", "dragstart pointercancel | touchend contextmenu"},
		{"dragstart canceled", 50, "dragstart", "dragstart | touchend contextmenu"},
		{"pointerdown canceled", 10, "pointerdown", "dragstart pointercancel | touchend contextmenu"},
		{"touchend canceled", 10, "touchend", "dragstart pointercancel | touchend"},
	} {
		p := newTestPage(t, html, 400, 400)
		if c.name == "selected text" {
			finger(p, TouchStart, 9, 10, c.y)
			p.Advance(700)
			finger(p, TouchEnd, 9, 10, c.y)
		}
		var got []string
		for _, typ := range []string{"pointerdown", "dragstart", "pointercancel", "touchend", "contextmenu", "click"} {
			p.AddEventListener(NodeWindow, typ, func(e *Event) {
				if e.Type != "pointerdown" {
					got = append(got, e.Type)
				}
				if e.Type == c.cancel {
					e.PreventDefault()
				}
			}, ListenerOptions{Blocking: true})
		}
		finger(p, TouchStart, 1, 10, c.y)
		p.Advance(700)
		got = append(got, "|")
		finger(p, TouchEnd, 1, 10, c.y)
		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%s: events %q, want %q", c.name, g, c.want)
		}
		if focused := p.Focused() == byID(t, p, "a"); c.y == 10 && focused != (c.cancel == "") {
			t.Errorf("%s: link focused %v", c.name, focused)
		}
	}
}

// Quick taps count as clicks do and select no page text; in a field they
// select.
func TestQuickTapsSelectOnlyInFields(t *testing.T) {
	p, _ := longPressPage(t)
	var details []int
	p.AddEventListener(NodeWindow, "click", func(e *Event) { details = append(details, e.Detail) }, ListenerOptions{})
	for range 3 {
		finger(p, TouchStart, 1, 10, 10)
		finger(p, TouchEnd, 1, 10, 10)
	}
	if s := p.SelectedText(); s != "" || fmt.Sprint(details) != "[1 2 3]" {
		t.Errorf("selected %q, details %v", s, details)
	}
	for range 2 {
		finger(p, TouchStart, 1, 10, 60)
		finger(p, TouchEnd, 1, 10, 60)
	}
	if st, _ := p.State(byID(t, p, "f")); st.SelectionEnd-st.SelectionStart < 5 {
		t.Errorf("field selection %d-%d", st.SelectionStart, st.SelectionEnd)
	}
}

// The first finger's touchend cannot be canceled while another is down.
func TestFirstFingerTouchendWithAnotherDown(t *testing.T) {
	p := newTestPage(t, longPressHTML, 400, 400)
	var got []bool
	p.AddEventListener(NodeWindow, "touchend", func(e *Event) { got = append(got, e.Cancelable) }, ListenerOptions{Passive: true})
	// A listener that may cancel, off the path: without it none is cancelable.
	p.AddEventListener(byID(t, p, "f"), "touchend", func(*Event) {}, ListenerOptions{Blocking: true})
	finger(p, TouchStart, 1, 10, 100)
	finger(p, TouchStart, 2, 300, 300)
	finger(p, TouchEnd, 1, 10, 100)
	finger(p, TouchEnd, 2, 300, 300)
	if fmt.Sprint(got) != "[false true]" {
		t.Errorf("cancelable %v", got)
	}
}

// A host may report a finger as a touch pointer: the long press and its lift
// are the same.
func TestLongPressByPointer(t *testing.T) {
	for _, c := range []struct{ html, want string }{
		{`<a href="#x" style="display:block;height:40px">link</a>`, "pointerdown dragstart pointercancel contextmenu"},
		{`<a href="#x" style="display:block;height:40px" ondrag>link</a>`, "pointerdown dragstart pointerup contextmenu"},
		{`<div style="height:40px">word</div>`, "pointerdown contextmenu pointerup"},
	} {
		p := newTestPage(t, c.html, 400, 400)
		var got []string
		for _, typ := range []string{"pointerdown", "dragstart", "pointercancel", "pointerup", "contextmenu", "click"} {
			p.AddEventListener(NodeWindow, typ, func(e *Event) {
				got = append(got, e.Type)
				if e.Type == "dragstart" && strings.Contains(c.html, "ondrag") {
					e.PreventDefault()
				}
			}, ListenerOptions{})
		}
		in := PointerInput{Action: PointerDown, X: 20, Y: 20, PointerType: PointerTouch}
		p.Pointer(in)
		p.Advance(700)
		in.Action = PointerUp
		p.Pointer(in)
		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%s: events %q, want %q", c.html, g, c.want)
		}
	}
}
