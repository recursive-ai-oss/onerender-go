package onerender

import "testing"

// A listener may dispatch another event and add or remove listeners while
// its own dispatch goes on; the copies of the listener lists must not mix.
func TestDispatchNestedAndMutatingListeners(t *testing.T) {
	p := newTestPage(t, `<div id=a><span id=b></span></div>`, 200, 100)
	a, b := byID(t, p, "a"), byID(t, p, "b")
	var log []string
	var lateID ListenerID
	p.AddEventListener(b, "x", func(e *Event) {
		log = append(log, "b1")
		// nested dispatch grows the shared stack
		p.DispatchEvent(a, &Event{Type: "y"})
		lateID = p.AddEventListener(b, "x", func(*Event) { log = append(log, "late") }, ListenerOptions{})
	}, ListenerOptions{})
	p.AddEventListener(b, "x", func(*Event) { log = append(log, "b2") }, ListenerOptions{})
	for _, n := range []NodeID{a, b} {
		p.AddEventListener(n, "y", func(*Event) { log = append(log, "y") }, ListenerOptions{})
	}
	p.DispatchEvent(b, &Event{Type: "x", Bubbles: true})
	want := "b1 y b2"
	if got := join(log); got != want {
		t.Fatalf("first dispatch ran %q, want %q", got, want)
	}
	log = nil
	p.RemoveEventListener(lateID)
	p.DispatchEvent(b, &Event{Type: "x"})
	if got := join(log); got != "b1 y b2" {
		t.Fatalf("second dispatch ran %q", got)
	}
}

func join(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += " "
		}
		out += v
	}
	return out
}
